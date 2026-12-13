// Package account: sağlayıcı hesap durumu. Yalnızca yerel komutlarla bakılır; yapay zekâya istek gitmez.
package account

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"aiasor/core/protocol"
	"aiasor/core/provider"
)

// CheckTimeout: her denetim için süre sınırı.
const CheckTimeout = 3 * time.Second

var installURLs = map[string]string{
	"chatgpt": "https://chatgpt.com/download",
	"claude":  "https://claude.com/product/claude-code",
	"gemini":  "https://antigravity.google/download",
}

// Check: üç sağlayıcı paralel denetlenir. loggedIn: true/false; bilinmiyorsa null.
func Check() []protocol.Obj {
	keys := []string{"chatgpt", "claude", "gemini"}
	out := make([]protocol.Obj, len(keys))
	var wg sync.WaitGroup
	for i, key := range keys {
		wg.Add(1)
		go func(i int, key string) {
			defer wg.Done()
			installed, loggedIn := check(key)
			out[i] = protocol.Obj{{"provider", key}, {"installed", installed}, {"loggedIn", loggedIn},
				{"installUrl", installURLs[key]}, {"installable", Installable(key)}}
		}(i, key)
	}
	wg.Wait()
	return out
}

func check(key string) (bool, any) {
	switch key {
	case "claude":
		executable := provider.ClaudeExecutable()
		if executable == "" {
			return false, false
		}
		ctx, cancel := context.WithTimeout(context.Background(), CheckTimeout)
		defer cancel()
		auth, err := provider.ClaudeAuth(ctx, executable, os.TempDir())
		if err != nil {
			return true, nil
		}
		loggedIn, ok := auth["loggedIn"].(bool)
		if !ok {
			return true, nil
		}
		return true, loggedIn
	case "chatgpt":
		executable := provider.CodexExecutable()
		if executable == "" {
			return false, false
		}
		ctx, cancel := context.WithTimeout(context.Background(), CheckTimeout)
		defer cancel()
		command := exec.CommandContext(ctx, executable, "login", "status")
		provider.Prepare(command)
		command.Env = provider.Env
		command.Dir = os.TempDir()
		output, err := command.CombinedOutput()
		if ctx.Err() != nil {
			return true, nil
		}
		text := string(output)
		if strings.Contains(text, "Not logged in") {
			return true, false
		}
		if err == nil && strings.Contains(text, "Logged in") {
			return true, true
		}
		if err != nil {
			if _, exit := err.(*exec.ExitError); !exit {
				return true, nil
			}
		}
		return true, false
	default: // Antigravity: yapay zekâ isteği olmadan ucuzca bilinemiyor
		executable := provider.AgyExecutable()
		return executable != "", nil
	}
}
