package provider

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"aiasor/core/protocol"
)

// Codex'te kapatılan özellikler: kabuk, uygulamalar, eklentiler, tarayıcı, bilgisayar kullanımı…
var codexDisabled = []string{"shell_tool", "apps", "plugins", "remote_plugin", "in_app_browser", "browser_use",
	"computer_use", "image_generation", "skill_mcp_dependency_install", "goals", "multi_agent"}

var (
	mcpSectionRe = regexp.MustCompile(`(?m)^\s*\[mcp_servers\.("([^"]+)"|([A-Za-z0-9_-]+))\]\s*$`)
	bareKeyRe    = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

// mcpServerNames: ~/.codex/config.toml'daki MCP sunucuları (hepsi kapatılarak başlatılır).
func mcpServerNames() []string {
	data, err := os.ReadFile(filepath.Join(Home, ".codex/config.toml"))
	if err != nil {
		return nil
	}
	set := map[string]bool{}
	for _, m := range mcpSectionRe.FindAllStringSubmatch(string(data), -1) {
		if m[2] != "" {
			set[m[2]] = true
		} else {
			set[m[3]] = true
		}
	}
	names := make([]string, 0, len(set))
	for name := range set {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// asciiJSON: Python json.dumps (ensure_ascii=True) ile aynı dize.
func asciiJSON(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r < 0x20 || (r > 0x7f && r <= 0xffff):
			b.WriteString(escapeU(r))
		case r > 0xffff:
			r -= 0x10000
			b.WriteString(escapeU(0xd800 + (r >> 10)))
			b.WriteString(escapeU(0xdc00 + (r & 0x3ff)))
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func escapeU(r rune) string {
	const hex = "0123456789abcdef"
	return `\u` + string([]byte{hex[r>>12&15], hex[r>>8&15], hex[r>>4&15], hex[r&15]})
}

// Codex: ChatGPT üyeliği (Codex app-server).
type Codex struct {
	Base
	rpc    *Rpc
	mu     sync.Mutex
	turns  map[string]*Turn  // threadId -> Turn
	finals map[string]string // threadId -> son agentMessage metni
	spare  string
}

func NewCodex() *Codex {
	return &Codex{Base: newBase("chatgpt", hintCodex),
		turns: map[string]*Turn{}, finals: map[string]string{}}
}

func (c *Codex) Restart() {
	rpc := c.rpc
	c.rpc, c.spare = nil, ""
	c.mu.Lock()
	c.turns = map[string]*Turn{}
	c.finals = map[string]string{}
	c.mu.Unlock()
	if rpc != nil {
		rpc.Stop()
	}
}

func (c *Codex) Running() bool { return c.rpc != nil || c.spare != "" }

func (c *Codex) StopAll() {
	if c.rpc != nil {
		c.rpc.Stop()
	}
}

// CodexExecutable: AIA_SOR_CODEX, ChatGPT uygulamasındaki araç ya da PATH'teki codex.
func CodexExecutable() string {
	if override := os.Getenv("AIA_SOR_CODEX"); override != "" {
		return override
	}
	if tool := firstTool(appTools("codex", Home)); tool != "" {
		return tool
	}
	return Which("codex")
}

func (c *Codex) executable() (string, error) {
	executable := CodexExecutable()
	if executable == "" {
		return "", newFail(msgCodexMissing)
	}
	return executable, nil
}

func (c *Codex) Ensure() error {
	c.Lock.Lock()
	defer c.Lock.Unlock()
	return c.ensureLocked()
}

func (c *Codex) ensureLocked() error {
	if c.rpc != nil && c.rpc.Alive() {
		return nil
	}
	c.spare = ""
	executable, err := c.executable()
	if err != nil {
		return err
	}
	args := []string{executable, "app-server",
		"-c", `forced_login_method="chatgpt"`, "-c", `model_provider="openai"`,
		"-c", `web_search="live"`} // yalnızca OpenAI'nin sunucu tarafı araması
	for _, name := range mcpServerNames() {
		key := name
		if !bareKeyRe.MatchString(name) {
			key = asciiJSON(name)
		}
		args = append(args, "-c", "mcp_servers."+key+".enabled=false")
	}
	for _, feature := range codexDisabled {
		args = append(args, "--disable", feature)
	}
	args = append(args, "--listen", "stdio://")
	rpc, err := StartRpc(args, Env, c.Workdir, false, c.notify, c.request)
	if err != nil {
		return newFail(msgCodexStart)
	}
	fail := func(err error) error {
		rpc.Stop()
		return newFail(protocol.Failure(err.Error()+rpc.Child.StderrText(), c.LoginHint))
	}
	if _, err := rpc.Call("initialize", Obj{{"clientInfo", Obj{{"name", "aia_sor"}, {"version", "5"}}}}, 25); err != nil {
		return fail(err)
	}
	if err := rpc.Notify("initialized", nil); err != nil {
		return fail(err)
	}
	result, err := rpc.Call("account/read", Obj{{"refreshToken", false}}, 20)
	if err != nil {
		return fail(err)
	}
	if protocol.GetS(protocol.GetM(result, "account"), "type") != "chatgpt" {
		rpc.Stop()
		return newFail(c.LoginHint)
	}
	c.rpc = rpc
	return nil
}

// request: sağlayıcının izin istekleri. Hepsi reddedilir; bilinmeyen istek hata alır.
func (c *Codex) request(message M) (any, error) {
	method := protocol.GetS(message, "method")
	switch method {
	case "item/commandExecution/requestApproval", "item/fileChange/requestApproval":
		return Obj{{"decision", "decline"}}, nil
	case "applyPatchApproval", "execCommandApproval":
		return Obj{{"decision", Obj{{"denied", Obj{{"rejection", "AI’a Sor araç kullanmaz."}}}}}}, nil
	case "mcpServer/elicitation/request":
		return Obj{{"action", "decline"}, {"content", nil}, {"_meta", nil}}, nil
	}
	return nil, errUnavailable
}

func (c *Codex) notify(message M) {
	method := protocol.GetS(message, "method")
	params := protocol.GetM(message, "params")
	thread := protocol.GetS(params, "threadId")
	c.mu.Lock()
	turn := c.turns[thread]
	c.mu.Unlock()
	if turn == nil {
		return
	}
	item := protocol.GetM(params, "item")
	switch {
	case method == "item/agentMessage/delta":
		turn.Delta(protocol.GetS(params, "delta"))
	case (method == "item/started" || method == "item/completed") && protocol.GetS(item, "type") == "webSearch":
		turn.Activity(protocol.SearchStatus(item["query"]))
	case method == "item/completed":
		if text, ok := item["text"].(string); ok && protocol.GetS(item, "type") == "agentMessage" {
			c.mu.Lock()
			c.finals[thread] = text
			c.mu.Unlock()
		}
	case method == "turn/completed":
		info := protocol.GetM(params, "turn")
		switch protocol.GetS(info, "status") {
		case "completed":
			c.mu.Lock()
			final, ok := c.finals[thread]
			delete(c.finals, thread)
			c.mu.Unlock()
			if ok {
				turn.Done(&final)
			} else {
				turn.Done(nil)
			}
		case "interrupted":
			turn.Error("İstek durduruldu.")
		default:
			errValue := info["error"]
			if !protocol.Truthy(errValue) {
				errValue = M{}
			}
			turn.Error(protocol.Failure(protocol.MustMarshal(errValue), c.LoginHint))
		}
	}
}

func (c *Codex) Catalog() ([]Model, error) {
	if err := c.Ensure(); err != nil {
		return nil, err
	}
	var models []Model
	var cursor any
	for {
		page, err := c.rpc.Call("model/list", Obj{{"includeHidden", false}, {"cursor", cursor}}, 20)
		if err != nil {
			return nil, err
		}
		for _, entry := range protocol.GetL(page, "data") {
			model, _ := entry.(map[string]any)
			if model == nil {
				continue
			}
			freeTier := ""
			for _, value := range protocol.GetL(model, "serviceTiers") {
				tier, _ := value.(map[string]any)
				if !strings.Contains(strings.ToLower(protocol.GetS(tier, "description")), "usage") &&
					strings.Contains(strings.ToLower(protocol.GetS(tier, "name")), "fast") {
					freeTier = protocol.GetS(tier, "id")
					break
				}
			}
			var efforts []any
			for _, value := range protocol.GetL(model, "supportedReasoningEfforts") {
				effort, _ := value.(map[string]any)
				efforts = append(efforts, protocol.GetS(effort, "reasoningEffort"))
			}
			image := false
			for _, modality := range protocol.GetL(model, "inputModalities") {
				if modality == "image" {
					image = true
				}
			}
			name := protocol.GetS(model, "displayName")
			if name == "" {
				name = protocol.GetS(model, "model")
			}
			info := modelInfo(protocol.GetS(model, "model"), name, effortsFrom(efforts),
				protocol.GetS(model, "defaultReasoningEffort"), image, protocol.GetS(model, "description"))
			tier := freeTier
			info.FastTier = &tier
			models = append(models, info)
		}
		cursor = page["nextCursor"]
		if !protocol.Truthy(cursor) {
			break
		}
	}
	c.noteCatalog(models, nil)
	return models, nil
}

func (c *Codex) EnsureCatalog() error { return ensureCatalog(c) }

func (c *Codex) newThread(model string) (string, error) {
	params := Obj{{"cwd", c.Workdir}, {"approvalPolicy", "never"}, {"sandbox", "read-only"},
		{"ephemeral", true}, {"baseInstructions", Rule}, {"config", Obj{{"web_search", "live"}}}}
	if model != "" {
		params = append(params, KV{"model", model})
	}
	rpc := c.rpc
	if rpc == nil {
		return "", newFail("Sağlayıcının bağlantısı kapandı. Tekrar dene.")
	}
	result, err := rpc.Call("thread/start", params, 25)
	if err != nil {
		return "", err
	}
	id := protocol.GetS(protocol.GetM(result, "thread"), "id")
	if id == "" {
		return "", errUnexpected
	}
	return id, nil
}

func (c *Codex) Warm(model, effort string) error {
	if err := c.Ensure(); err != nil {
		return err
	}
	if err := c.EnsureCatalog(); err != nil {
		return err
	}
	c.Lock.Lock()
	defer c.Lock.Unlock()
	if c.spare == "" {
		resolved, _, _ := c.Resolve(model, effort, false)
		thread, err := c.newThread(resolved)
		if err != nil {
			return err
		}
		c.spare = thread
	}
	return nil
}

func (c *Codex) Session(model, effort string) (*Session, error) {
	if err := c.Ensure(); err != nil {
		return nil, err
	}
	c.Lock.Lock()
	spare := c.spare
	c.spare = ""
	c.Lock.Unlock()
	thread := spare
	if thread == "" {
		var err error
		if thread, err = c.newThread(model); err != nil {
			return nil, err
		}
	}
	go c.refill(model)
	return &Session{Thread: thread}, nil
}

func (c *Codex) refill(model string) {
	c.Lock.Lock()
	defer c.Lock.Unlock()
	if c.spare == "" && c.rpc != nil && c.rpc.Alive() {
		if thread, err := c.newThread(model); err == nil {
			c.spare = thread
		}
	}
}

func (c *Codex) Run(s *Session, turn *Turn, text string, images []string, model, effort string) error {
	thread := s.Thread
	content := []any{Obj{{"type", "text"}, {"text", text}, {"text_elements", []any{}}}}
	for _, image := range images {
		if filepath.Ext(image) != ".pdf" {
			content = append(content, Obj{{"type", "localImage"}, {"path", image}})
		}
	}
	params := Obj{{"threadId", thread}, {"input", content}, {"summary", "none"}, {"approvalPolicy", "never"},
		{"sandboxPolicy", Obj{{"type", "readOnly"}, {"networkAccess", false}}}}
	if model != "" {
		params = append(params, KV{"model", model})
		for _, m := range c.models() {
			if m.ID == model {
				if m.FastTier != nil && *m.FastTier != "" {
					params = append(params, KV{"serviceTier", *m.FastTier})
				}
				break
			}
		}
	}
	if effort != "" {
		params = append(params, KV{"effort", effort})
	}
	c.mu.Lock()
	c.turns[thread] = turn
	delete(c.finals, thread)
	c.mu.Unlock()
	var holder struct {
		sync.Mutex
		turn string
	}
	rpc := c.rpc
	if rpc == nil {
		return newFail("Sağlayıcının bağlantısı kapandı. Tekrar dene.")
	}
	err := rpc.StartCall("turn/start", params, func(message M) {
		if errValue, ok := message["error"]; ok {
			turn.Error(protocol.Failure(protocol.MustMarshal(errValue), c.LoginHint))
			return
		}
		holder.Lock()
		holder.turn = protocol.GetS(protocol.GetM(protocol.GetM(message, "result"), "turn"), "id")
		holder.Unlock()
	})
	if err != nil {
		return err
	}
	turn.SetCancel(func() {
		holder.Lock()
		id := holder.turn
		holder.Unlock()
		if id != "" {
			_ = rpc.StartCall("turn/interrupt", Obj{{"threadId", thread}, {"turnId", id}}, func(M) {})
		}
	})
	return nil
}

func (c *Codex) Release(s *Session) {
	thread := s.Thread
	c.mu.Lock()
	delete(c.turns, thread)
	c.mu.Unlock()
	if rpc := c.rpc; rpc != nil && rpc.Alive() && thread != "" {
		_ = rpc.StartCall("thread/unsubscribe", Obj{{"threadId", thread}}, func(M) {})
	}
}
