package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"aiasor/core/protocol"
)

// Tek araç: sunucu tarafı web araması (Anthropic'te çalışır; bu bilgisayarda dosya, komut ya da
// yerel ağ erişimi yok).
var claudeFlags = []string{"-p", "--safe-mode", "--setting-sources", "", "--tools", "WebSearch", "--allowedTools", "WebSearch",
	"--strict-mcp-config", "--mcp-config", `{"mcpServers":{}}`,
	"--no-chrome", "--disable-slash-commands", "--no-session-persistence",
	"--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
	"--include-partial-messages"}

func claudeEnv() []string { return envWith("CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1") }

// ClaudeProcess: tek konuşmalık sıcak Claude Code süreci (çok turlu stream-json).
type ClaudeProcess struct {
	Model, Effort string
	loginHint     string
	child         *Child
	mu            sync.Mutex
	turn          *Turn
	readyOnce     sync.Once
	ready         chan struct{}
	readyModels   []any
}

func newClaudeProcess(executable, workdir, model, effort, hint string) (*ClaudeProcess, error) {
	p := &ClaudeProcess{Model: model, Effort: effort, loginHint: hint, ready: make(chan struct{})}
	args := append([]string{executable}, claudeFlags...)
	args = append(args, "--system-prompt", Rule)
	if model != "" {
		args = append(args, "--model", model)
	}
	if effort != "" {
		args = append(args, "--effort", effort)
	}
	child, err := StartChild(args, claudeEnv(), workdir, p.message, p.closed)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	p.child = child
	p.mu.Unlock()
	if err := child.Write(Obj{{"type", "control_request"}, {"request_id", "init"},
		{"request", Obj{{"subtype", "initialize"}}}}); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *ClaudeProcess) Alive() bool { return p.child.Alive() }

func (p *ClaudeProcess) setReady(models []any) {
	p.readyOnce.Do(func() {
		p.readyModels = models
		close(p.ready)
	})
}

// Models: başlatma yanıtındaki model listesi.
func (p *ClaudeProcess) Models() ([]any, error) {
	select {
	case <-p.ready:
		return p.readyModels, nil
	case <-time.After(20 * time.Second):
		return nil, newFail("Claude Code zamanında başlamadı. Tekrar dene.")
	}
}

func (p *ClaudeProcess) write(message any) error {
	p.mu.Lock()
	child := p.child
	p.mu.Unlock()
	if child == nil {
		return newFail("Sağlayıcının bağlantısı kapandı. Tekrar dene.")
	}
	return child.Write(message)
}

func (p *ClaudeProcess) message(message M) {
	kind := protocol.GetS(message, "type")
	if kind == "control_response" {
		response := protocol.GetM(message, "response")
		if protocol.GetS(response, "request_id") == "init" {
			p.setReady(protocol.GetL(protocol.GetM(response, "response"), "models"))
		}
		return
	}
	if kind == "control_request" {
		// Araç izni istekleri reddedilir.
		_ = p.write(Obj{{"type", "control_response"}, {"response", Obj{
			{"subtype", "success"}, {"request_id", message["request_id"]},
			{"response", Obj{{"behavior", "deny"}, {"message", "AI’a Sor araç kullanmaz."}}}}}})
		return
	}
	p.mu.Lock()
	turn := p.turn
	p.mu.Unlock()
	if turn == nil {
		return
	}
	switch kind {
	case "stream_event":
		event := protocol.GetM(message, "event")
		delta := protocol.GetM(event, "delta")
		if protocol.GetS(event, "type") == "content_block_delta" && protocol.GetS(delta, "type") == "text_delta" {
			turn.Delta(protocol.GetS(delta, "text"))
		} else if protocol.GetS(event, "type") == "content_block_start" &&
			protocol.GetS(protocol.GetM(event, "content_block"), "type") == "tool_use" {
			turn.Activity(protocol.SearchStatus(""))
		}
	case "assistant":
		for _, value := range protocol.GetL(protocol.GetM(message, "message"), "content") {
			if block, ok := value.(map[string]any); ok && protocol.GetS(block, "type") == "tool_use" {
				turn.Activity(protocol.SearchStatus(protocol.GetM(block, "input")["query"]))
			}
		}
	case "result":
		p.mu.Lock()
		p.turn = nil
		p.mu.Unlock()
		subtype, hasSubtype := message["subtype"]
		okSubtype := !hasSubtype || subtype == nil || subtype == "success"
		if protocol.Truthy(message["is_error"]) || !okSubtype {
			turn.Error(protocol.Failure(protocol.MustMarshal(message), p.loginHint))
		} else if result, ok := message["result"].(string); ok {
			turn.Done(&result)
		} else {
			turn.Done(nil)
		}
	}
}

func (p *ClaudeProcess) closed() {
	p.setReady([]any{})
	p.mu.Lock()
	turn := p.turn
	p.turn = nil
	child := p.child
	p.mu.Unlock()
	if turn != nil {
		stderr := ""
		if child != nil {
			stderr = child.StderrText()
		}
		turn.Error(protocol.Failure(stderr, p.loginHint))
	}
}

func (p *ClaudeProcess) Send(turn *Turn, content []any) error {
	p.mu.Lock()
	p.turn = turn
	p.mu.Unlock()
	if err := p.write(Obj{{"type", "user"}, {"message", Obj{{"role", "user"}, {"content", content}}}}); err != nil {
		return err
	}
	turn.SetCancel(func() {
		_ = p.write(Obj{{"type", "control_request"}, {"request_id", "stop"},
			{"request", Obj{{"subtype", "interrupt"}}}})
	})
	return nil
}

func (p *ClaudeProcess) Stop() { p.child.Stop() }

// Claude: Claude üyeliği (Claude Code).
type Claude struct {
	Base
	spare       *ClaudeProcess
	authMu      sync.Mutex
	authError   string
	authChecked time.Time
}

func NewClaude() *Claude {
	return &Claude{Base: newBase("claude", hintClaude)}
}

// ClaudeExecutable: AIA_SOR_CLAUDE, PATH'teki claude ya da Claude uygulamasının indirdiği Claude Code.
func ClaudeExecutable() string {
	if override := os.Getenv("AIA_SOR_CLAUDE"); override != "" {
		return override
	}
	if tool := Which("claude"); tool != "" {
		return tool
	}
	return firstTool(appTools("claude", Home))
}

func (c *Claude) executable() (string, error) {
	executable := ClaudeExecutable()
	if executable == "" {
		return "", newFail("Claude Code’u kur ve Claude hesabınla giriş yap.")
	}
	return executable, nil
}

// ClaudeAuth: "claude auth status" JSON çıktısı.
func ClaudeAuth(ctx context.Context, executable, dir string) (M, error) {
	command := exec.CommandContext(ctx, executable, "auth", "status")
	Prepare(command)
	command.Dir = dir
	command.Env = claudeEnv()
	output, err := command.Output()
	if ctx.Err() != nil {
		return nil, &protocol.SubprocessError{Err: ctx.Err()}
	}
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		return nil, err
	}
	var auth map[string]any
	if json.Unmarshal(output, &auth) != nil || auth == nil {
		auth = M{}
	}
	return auth, nil
}

// checkAuth: başarılı sonuç süreç boyunca, hata 20 sn önbellekte tutulur (giriş sonradan yapılabilir).
func (c *Claude) checkAuth() error {
	c.authMu.Lock()
	if !c.authChecked.IsZero() && (c.authError == "" || time.Since(c.authChecked) < 20*time.Second) {
		defer c.authMu.Unlock()
		if c.authError != "" {
			return newFail(c.authError)
		}
		return nil
	}
	c.authMu.Unlock()
	executable, err := c.executable()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	auth, err := ClaudeAuth(ctx, executable, c.Workdir)
	if err != nil {
		return err
	}
	ok := protocol.Truthy(auth["loggedIn"]) && auth["authMethod"] == "claude.ai" &&
		auth["apiProvider"] == "firstParty" && protocol.Truthy(auth["subscriptionType"])
	c.authMu.Lock()
	defer c.authMu.Unlock()
	c.authChecked = time.Now()
	c.authError = ""
	if !ok {
		c.authError = c.LoginHint
		return newFail(c.authError)
	}
	return nil
}

func (c *Claude) Restart() {
	spare := c.spare
	c.spare = nil
	if spare != nil {
		spare.Stop()
	}
}

func (c *Claude) Running() bool { return c.spare != nil }

func (c *Claude) StopAll() {
	if c.spare != nil {
		c.spare.Stop()
	}
}

func (c *Claude) spawn(model, effort string) (*ClaudeProcess, error) {
	executable, err := c.executable()
	if err != nil {
		return nil, err
	}
	return newClaudeProcess(executable, c.Workdir, model, effort, c.LoginHint)
}

func (c *Claude) modelsFrom(process *ClaudeProcess) ([]Model, error) {
	list, err := process.Models()
	if err != nil {
		return nil, err
	}
	var options []Model
	for _, value := range list {
		model, ok := value.(map[string]any)
		if !ok || protocol.GetS(model, "value") == "" || protocol.GetS(model, "displayName") == "" {
			continue
		}
		name := protocol.Strip(protocol.GetS(model, "displayName"))
		if protocol.GetS(model, "value") == "default" && protocol.GetS(model, "resolvedModel") != "" {
			name = protocol.GetS(model, "resolvedModel")
		}
		description := strings.Split(protocol.GetS(model, "description"), "·")
		detail := ""
		if len(description) > 1 {
			detail = protocol.Strip(description[1])
		}
		options = append(options, modelInfo(protocol.GetS(model, "value"), name,
			effortsFrom(protocol.GetL(model, "supportedEffortLevels")), "", true, detail))
	}
	return options, nil
}

func (c *Claude) Ensure() error {
	c.Lock.Lock()
	defer c.Lock.Unlock()
	if c.spare == nil || !c.spare.Alive() {
		spare, err := c.spawn("", "")
		if err != nil {
			return err
		}
		c.spare = spare
	}
	return nil
}

func (c *Claude) Catalog() ([]Model, error) {
	if err := c.Ensure(); err != nil {
		return nil, err
	}
	c.Lock.Lock()
	spare := c.spare
	c.Lock.Unlock()
	models, err := c.modelsFrom(spare)
	if err != nil {
		return nil, err
	}
	c.noteCatalog(models, nil)
	return models, nil
}

func (c *Claude) EnsureCatalog() error { return ensureCatalog(c) }

func (c *Claude) Warm(model, effort string) error {
	var authError error
	if err := c.checkAuth(); err != nil {
		var fail *Fail
		var sub *protocol.SubprocessError
		switch {
		case errors.As(err, &fail):
			authError = err
		case errors.As(err, &sub):
		default:
			return err
		}
	}
	if err := func() error {
		c.Lock.Lock()
		defer c.Lock.Unlock()
		if len(c.cachedModels()) == 0 {
			probe := c.spare
			if probe == nil || !probe.Alive() {
				var err error
				if probe, err = c.spawn("", ""); err != nil {
					return err
				}
			}
			c.spare = probe
			models, err := c.modelsFrom(probe)
			if err != nil {
				return err
			}
			c.noteCatalog(models, nil)
		}
		model, effort, _ = c.Resolve(model, effort, false)
		spare := c.spare
		if spare == nil || !spare.Alive() || spare.Model != model || spare.Effort != effort {
			if spare != nil {
				spare.Stop()
			}
			c.spare = nil
			fresh, err := c.spawn(model, effort)
			if err != nil {
				return err
			}
			c.spare = fresh
		}
		return nil
	}(); err != nil {
		return err
	}
	return authError
}

func (c *Claude) Session(model, effort string) (*Session, error) {
	if err := c.checkAuth(); err != nil {
		return nil, err
	}
	c.Lock.Lock()
	spare := c.spare
	var process *ClaudeProcess
	if spare != nil && spare.Alive() && spare.Model == model && spare.Effort == effort {
		c.spare = nil
		process = spare
	} else {
		var err error
		if process, err = c.spawn(model, effort); err != nil {
			c.Lock.Unlock()
			return nil, err
		}
	}
	c.Lock.Unlock()
	go c.refill(model, effort)
	return &Session{Process: process}, nil
}

func (c *Claude) refill(model, effort string) {
	c.Lock.Lock()
	defer c.Lock.Unlock()
	if c.spare == nil || !c.spare.Alive() {
		spare, err := c.spawn(model, effort)
		if err != nil {
			c.spare = nil
			return
		}
		c.spare = spare
	}
}

func (c *Claude) Run(s *Session, turn *Turn, text string, images []string, model, effort string) error {
	content := []any{Obj{{"type", "text"}, {"text", text}}}
	for _, image := range images {
		data, err := os.ReadFile(image)
		if err != nil {
			return err
		}
		encoded := base64.StdEncoding.EncodeToString(data)
		if filepath.Ext(image) == ".pdf" { // PDF'in kendisi: görseller, tablolar ve düzen dahil
			content = append([]any{Obj{{"type", "document"}, {"source", Obj{{"type", "base64"},
				{"media_type", "application/pdf"}, {"data", encoded}}}}}, content...)
			continue
		}
		content = append(content, Obj{{"type", "image"}, {"source", Obj{{"type", "base64"},
			{"media_type", "image/" + strings.TrimPrefix(filepath.Ext(image), ".")}, {"data", encoded}}}})
	}
	return s.Process.Send(turn, content)
}

func (c *Claude) Release(s *Session) {
	if s.Process != nil {
		s.Process.Stop()
	}
}
