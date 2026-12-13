package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"aiasor/core/protocol"
)

// AgyExecutable: AIA_SOR_AGY, PATH'teki agy ya da resmî kurulumun koyduğu yer (Windows).
func AgyExecutable() string {
	if override := os.Getenv("AIA_SOR_AGY"); override != "" {
		return override
	}
	if tool := Which("agy"); tool != "" {
		return tool
	}
	return firstTool(appTools("agy", Home))
}

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Janitor: AI’a Sor'un açtığı Antigravity konuşmalarını diskten siler (geçici sohbet).
// Yalnızca kimlikler dosyaya yazılır (içerik yok); kullanıcının kendi konuşmalarına dokunulmaz.
type Janitor struct {
	mu sync.Mutex
}

var JanitorInstance = &Janitor{}

func janitorPath() string { return filepath.Join(Cache, "gemini-silinecek.txt") }

func (j *Janitor) read() []string {
	data, err := os.ReadFile(janitorPath())
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, line := range strings.Fields(string(data)) {
		if !seen[line] && uuidRe.MatchString(line) {
			seen[line] = true
			out = append(out, line)
		}
	}
	return out
}

func (j *Janitor) write(ids []string) {
	var b strings.Builder
	for _, id := range ids {
		b.WriteString(id + "\n")
	}
	target := janitorPath()
	_ = writeFileAtomic(target, strings.TrimSuffix(target, ".txt")+".tmp", []byte(b.String()))
}

func (j *Janitor) Remember(id string) {
	if !uuidRe.MatchString(id) {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	ids := j.read()
	for _, existing := range ids {
		if existing == id {
			return
		}
	}
	j.write(append(ids, id))
}

// Delete: eşzamanlı siler; başarılı olanları listeden çıkarır.
func (j *Janitor) Delete(ids []string) bool {
	seen := map[string]bool{}
	var valid []string
	for _, id := range ids {
		if !seen[id] && uuidRe.MatchString(id) {
			seen[id] = true
			valid = append(valid, id)
		}
	}
	executable := AgyExecutable()
	if len(valid) == 0 || executable == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, executable, append([]string{"conversations", "clean", "-y"}, valid...)...)
	Prepare(command)
	command.Env = Env
	command.Dir = os.TempDir() // ev klasöründe çalışırsa macOS Belgeler/İndirilenler izni sorabilir
	var stderr strings.Builder
	command.Stderr = &stderr
	err := command.Run()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok && ctx.Err() == nil {
			tail := stderr.String()
			if len(tail) > 300 {
				tail = tail[len(tail)-300:]
			}
			fmt.Fprintf(os.Stderr, "janitor: clean %d %q\n", exit.ExitCode(), tail)
		} else {
			fmt.Fprintf(os.Stderr, "janitor: %v\n", err)
		}
		return false
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	var rest []string
	for _, id := range j.read() {
		if !seen[id] {
			rest = append(rest, id)
		}
	}
	j.write(rest)
	return true
}

// Forget: kapanan oturumları arka planda siler (agy'nin kaydı bitirmesi için kısa bekleme).
func (j *Janitor) Forget(ids []string) {
	var valid []string
	for _, id := range ids {
		if id != "" {
			valid = append(valid, id)
		}
	}
	if len(valid) == 0 {
		return
	}
	go func() {
		time.Sleep(3 * time.Second)
		j.Delete(valid)
	}()
}

func (j *Janitor) Pending() []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.read()
}

// Flush: listede kalan tüm kimlikleri siler (açılışta ve kapanışta).
func (j *Janitor) Flush() { j.Delete(j.read()) }

// geminiSession: ACP oturumu.
type geminiSession struct {
	ID     string
	Config []any // configOptions
	Model  string
	Effort string
}

// Gemini: Google üyeliği (Antigravity CLI, ACP).
type Gemini struct {
	Base
	rpc    *Rpc
	images bool
	mu     sync.Mutex
	turns  map[string]*Turn
	spare  *geminiSession
}

func NewGemini() *Gemini {
	return &Gemini{Base: newBase("gemini", hintGemini),
		turns: map[string]*Turn{}}
}

func (g *Gemini) Restart() {
	rpc, spare := g.rpc, g.spare
	g.rpc, g.spare = nil, nil
	g.mu.Lock()
	g.turns = map[string]*Turn{}
	g.mu.Unlock()
	if rpc != nil {
		rpc.Stop()
	}
	if spare != nil {
		JanitorInstance.Forget([]string{spare.ID})
	}
}

func (g *Gemini) Running() bool { return g.rpc != nil || g.spare != nil }

func (g *Gemini) StopAll() {
	if g.rpc != nil {
		g.rpc.Stop()
	}
}

func (g *Gemini) command() ([]string, error) {
	executable := AgyExecutable()
	if executable == "" {
		return nil, newFail("Gemini için Google Antigravity CLI’ı kur ve Google hesabınla giriş yap.")
	}
	settings := M{}
	if data, err := os.ReadFile(filepath.Join(Home, ".gemini/antigravity-cli/settings.json")); err == nil {
		if json.Unmarshal(data, &settings) != nil || settings == nil {
			settings = M{}
		}
	}
	if protocol.Truthy(settings["useG1Credits"]) {
		return nil, newFail("Antigravity’de Use AI Credits ayarını kapat. AI’a Sor üyelik kotasını kullanır.")
	}
	if provider, ok := settings["modelProvider"]; ok && provider != nil && provider != "" && provider != "antigravity" {
		return nil, newFail("Antigravity’de Google üyeliğiyle giriş yöntemini seç.")
	}
	mode, permission := settings["agentMode"], settings["toolPermission"]
	if protocol.Truthy(settings["allow"]) || mode == "auto" || mode == "accept-edits" ||
		permission == "always-proceed" || permission == "proceed-in-sandbox" {
		return nil, newFail("Antigravity’de otomatik araç izinlerini kapatıp modeli yeniden yükle.")
	}
	return []string{executable, "acp", "--sandbox", "--include-default-customizations=false", "--disable-telemetry"}, nil
}

func (g *Gemini) Ensure() error {
	g.Lock.Lock()
	defer g.Lock.Unlock()
	if g.rpc != nil && g.rpc.Alive() {
		return nil
	}
	g.spare = nil
	args, err := g.command()
	if err != nil {
		return err
	}
	rpc, err := StartRpc(args, Env, g.Workdir, true, g.notify, g.request)
	if err != nil {
		return newFail("Antigravity CLI başlatılamadı.")
	}
	init, err := rpc.Call("initialize", Obj{{"protocolVersion", 1}, {"clientCapabilities", Obj{}}}, 25)
	if err != nil {
		rpc.Stop()
		return newFail(protocol.Failure(err.Error(), g.LoginHint))
	}
	g.images = protocol.Truthy(protocol.GetM(protocol.GetM(init, "agentCapabilities"), "promptCapabilities")["image"])
	g.rpc = rpc
	return nil
}

func (g *Gemini) EnsureCatalog() error { return nil } // model seçimi oturumun kendi listesinden yapılır

// request: izin istekleri iptal edilir; diğerleri hata alır.
func (g *Gemini) request(message M) (any, error) {
	if protocol.GetS(message, "method") == "session/request_permission" {
		return Obj{{"outcome", Obj{{"outcome", "cancelled"}}}}, nil
	}
	return nil, errUnavailable
}

func (g *Gemini) notify(message M) {
	if protocol.GetS(message, "method") != "session/update" {
		return
	}
	params := protocol.GetM(message, "params")
	g.mu.Lock()
	turn := g.turns[protocol.GetS(params, "sessionId")]
	g.mu.Unlock()
	update := protocol.GetM(params, "update")
	chunk := protocol.GetM(update, "content")
	kind := protocol.GetS(update, "kind")
	if turn != nil && protocol.GetS(update, "sessionUpdate") == "agent_message_chunk" && protocol.GetS(chunk, "type") == "text" {
		turn.Delta(protocol.GetS(chunk, "text"))
	} else if turn != nil && protocol.GetS(update, "sessionUpdate") == "tool_call" && (kind == "search" || kind == "fetch") {
		turn.Activity(protocol.SearchStatus(protocol.GetM(update, "rawInput")["query"]))
	}
}

func option(config []any, category string) M {
	for _, value := range config {
		if o, ok := value.(map[string]any); ok && protocol.GetS(o, "category") == category && protocol.GetS(o, "type") == "select" {
			return o
		}
	}
	return M{}
}

func values(o M) []Effort {
	out := []Effort{}
	for _, value := range protocol.GetL(o, "options") {
		entry, ok := value.(map[string]any)
		if !ok {
			continue
		}
		inner := []any{entry}
		if list, ok := entry["options"]; ok {
			inner, _ = list.([]any)
		}
		for _, item := range inner {
			v, ok := item.(map[string]any)
			if !ok {
				continue
			}
			id, ok1 := v["value"].(string)
			name, ok2 := v["name"].(string)
			if ok1 && ok2 {
				out = append(out, Effort{id, name})
			}
		}
	}
	return out
}

func (g *Gemini) call(method string, params any) (M, error) {
	rpc := g.rpc
	if rpc == nil {
		return nil, newFail("Sağlayıcının bağlantısı kapandı. Tekrar dene.")
	}
	result, err := rpc.Call(method, params, 25)
	if rpcErr, ok := err.(*RpcError); ok {
		if strings.Contains(strings.ToLower(rpcErr.Error()), "auth") {
			return nil, newFail(g.LoginHint)
		}
		return nil, newFail("Sağlayıcı işlemi kabul etmedi. Oturumu veya model seçimini kontrol et.")
	}
	return result, err
}

func (g *Gemini) selectOption(s *geminiSession, category, value string) error {
	o := option(s.Config, category)
	if value == "" || len(o) == 0 || value == protocol.GetS(o, "currentValue") {
		return nil
	}
	found := false
	for _, item := range values(o) {
		if item.ID == value {
			found = true
		}
	}
	if !found {
		return nil
	}
	result, err := g.call("session/set_config_option", Obj{{"sessionId", s.ID}, {"configId", o["id"]}, {"value", value}})
	if err != nil {
		return err
	}
	if config := protocol.GetL(result, "configOptions"); len(config) > 0 {
		s.Config = config
	}
	return nil
}

func (g *Gemini) newSession() (*geminiSession, error) {
	result, err := g.call("session/new", Obj{{"cwd", g.Workdir}, {"mcpServers", []any{}}})
	if err != nil {
		return nil, err
	}
	s := &geminiSession{ID: protocol.GetS(result, "sessionId"), Config: protocol.GetL(result, "configOptions")}
	JanitorInstance.Remember(s.ID)
	return s, nil
}

func (g *Gemini) configure(s *geminiSession, model, effort string) error {
	var models []Model
	for _, v := range values(option(s.Config, "model")) {
		models = append(models, Model{ID: v.ID, Name: v.Name, Image: g.images})
	}
	if model == "" && len(models) > 0 {
		model = PickFast(models, false).ID
	}
	if err := g.selectOption(s, "model", model); err != nil {
		return err
	}
	levels := values(option(s.Config, "thought_level"))
	found := false
	for _, e := range levels {
		if e.ID == effort {
			found = true
		}
	}
	if effort == "" || !found {
		effort = LowestEffort(levels)
	}
	if err := g.selectOption(s, "thought_level", effort); err != nil {
		return err
	}
	s.Model, s.Effort = model, effort
	return nil
}

func (g *Gemini) Catalog() ([]Model, error) {
	if err := g.Ensure(); err != nil {
		return nil, err
	}
	s, err := g.newSession()
	if err != nil {
		return nil, err
	}
	var models []Model
	current := protocol.GetS(option(s.Config, "model"), "currentValue")
	for _, model := range values(option(s.Config, "model")) {
		if err := g.selectOption(s, "model", model.ID); err != nil {
			return nil, err
		}
		level := option(s.Config, "thought_level")
		models = append(models, modelInfo(model.ID, model.Name, values(level), protocol.GetS(level, "currentValue"), g.images, ""))
	}
	if err := g.selectOption(s, "model", current); err != nil {
		return nil, err
	}
	notes := map[string]any{}
	hydrogen := []string{}
	for _, m := range models {
		if strings.Contains(strings.ToLower(m.Name), "hydrogen") {
			hydrogen = append(hydrogen, m.Name)
			if _, set := notes["hydrogenLow"]; !set {
				low := false
				for _, e := range m.Efforts {
					if strings.ToLower(e.ID) == "low" || strings.ToLower(e.Name) == "low" {
						low = true
					}
				}
				notes["hydrogenLow"] = low
			}
		}
	}
	notes["hydrogen"] = hydrogen
	if rpc := g.rpc; rpc != nil {
		_ = rpc.StartCall("session/close", Obj{{"sessionId", s.ID}}, func(M) {})
	}
	JanitorInstance.Forget([]string{s.ID})
	g.noteCatalog(models, notes)
	return models, nil
}

func (g *Gemini) Warm(model, effort string) error {
	if err := g.Ensure(); err != nil {
		return err
	}
	if err := func() error {
		g.Lock.Lock()
		defer g.Lock.Unlock()
		if g.spare == nil {
			s, err := g.newSession()
			if err != nil {
				return err
			}
			model, effort, _ = g.Resolve(model, effort, false)
			if err := g.configure(s, model, effort); err != nil {
				return err
			}
			g.spare = s
		}
		return nil
	}(); err != nil {
		return err
	}
	if cached := ReadCatalog(g.Key); cached == nil || Now()-cached.FetchedAt > 24*3600 {
		go func() { _, _ = g.Catalog() }()
	}
	return nil
}

func (g *Gemini) Session(model, effort string) (*Session, error) {
	if err := g.Ensure(); err != nil {
		return nil, err
	}
	g.Lock.Lock()
	spare := g.spare
	g.spare = nil
	g.Lock.Unlock()
	var s *geminiSession
	if spare != nil && spare.Model == model && spare.Effort == effort {
		s = spare
	} else {
		s = spare
		if s == nil {
			var err error
			if s, err = g.newSession(); err != nil {
				return nil, err
			}
		}
		if err := g.configure(s, model, effort); err != nil {
			return nil, err
		}
	}
	go g.refill(model, effort)
	return &Session{Gemini: s, First: true}, nil
}

func (g *Gemini) refill(model, effort string) {
	g.Lock.Lock()
	defer g.Lock.Unlock()
	if g.spare == nil && g.rpc != nil && g.rpc.Alive() {
		s, err := g.newSession()
		if err != nil {
			return
		}
		if g.configure(s, model, effort) == nil {
			g.spare = s
		}
	}
}

func (g *Gemini) Run(s *Session, turn *Turn, text string, images []string, model, effort string) error {
	var pictures []string
	for _, image := range images {
		if filepath.Ext(image) != ".pdf" {
			pictures = append(pictures, image)
		}
	}
	if len(pictures) > 0 && !g.images {
		return newFail("Gemini bağlantısı görsel kabul etmiyor.")
	}
	id := s.Gemini.ID
	if s.First {
		s.First = false
		text = Rule + "\n\n" + text
	}
	content := []any{Obj{{"type", "text"}, {"text", text}}}
	for _, image := range pictures {
		data, err := os.ReadFile(image)
		if err != nil {
			return err
		}
		content = append(content, Obj{{"type", "image"}, {"mimeType", "image/" + strings.TrimPrefix(filepath.Ext(image), ".")},
			{"data", base64.StdEncoding.EncodeToString(data)}})
	}
	g.mu.Lock()
	g.turns[id] = turn
	g.mu.Unlock()
	rpc := g.rpc
	if rpc == nil {
		return newFail("Sağlayıcının bağlantısı kapandı. Tekrar dene.")
	}
	err := rpc.StartCall("session/prompt", Obj{{"sessionId", id}, {"prompt", content}}, func(message M) {
		if errValue, ok := message["error"]; ok {
			detail := strings.ToLower(protocol.MustMarshal(errValue))
			if strings.Contains(detail, "auth") {
				turn.Error(g.LoginHint)
			} else {
				turn.Error(protocol.Failure(detail, g.LoginHint))
			}
			return
		}
		switch protocol.GetS(protocol.GetM(message, "result"), "stopReason") {
		case "end_turn":
			turn.Done(nil)
		case "cancelled":
			turn.Error("İstek durduruldu.")
		default:
			turn.Error("Gemini yanıtı tamamlayamadı. Oturumu ve kullanım sınırını kontrol et.")
		}
	})
	if err != nil {
		return err
	}
	turn.SetCancel(func() { _ = rpc.Notify("session/cancel", Obj{{"sessionId", id}}) })
	return nil
}

func (g *Gemini) Release(s *Session) {
	if s.Gemini == nil {
		return
	}
	id := s.Gemini.ID
	g.mu.Lock()
	delete(g.turns, id)
	g.mu.Unlock()
	if rpc := g.rpc; rpc != nil && rpc.Alive() && id != "" {
		_ = rpc.StartCall("session/close", Obj{{"sessionId", id}}, func(M) {})
	}
	JanitorInstance.Forget([]string{id})
}
