package account

import (
	"strings"
	"testing"
)

func TestLoginScriptQuotesTool(t *testing.T) {
	script := LoginScript("claude", "/tmp/a b/it's/claude", false)
	if !strings.Contains(script, `'/tmp/a b/it'\''s/claude' 'auth' 'login' '--claudeai'`) {
		t.Fatalf("alıntı yanlış:\n%s", script)
	}
	if !strings.HasPrefix(script, "#!/bin/zsh\n") {
		t.Fatal("kabuk satırı yok")
	}
}

func TestLoginRejectsUnknown(t *testing.T) {
	if err := Login("baska; rm -rf /", false); err == nil {
		t.Fatal("bilinmeyen sağlayıcı kabul edildi")
	}
}

func TestInstallScript(t *testing.T) {
	script := InstallScript("claude")
	for _, want := range []string{"'https://claude.ai/install.sh' | /bin/bash", `"$HOME/.local/bin/claude" 'auth' 'login' '--claudeai'`, "--proto '=https'"} {
		if !strings.Contains(script, want) {
			t.Fatalf("betikte yok: %s\n%s", want, script)
		}
	}
	if !strings.Contains(InstallScript("gemini"), "https://antigravity.google/cli/install.sh") {
		t.Fatal("gemini kurulum adresi yok")
	}
}

func TestPowerShellScript(t *testing.T) {
	install := PowerShellScript("chatgpt", "", false)
	for _, want := range []string{"\uFEFF", "irm https://chatgpt.com/codex/install.ps1 | iex", `$tool = "$env:LOCALAPPDATA\Programs\OpenAI\Codex\bin\codex.exe"`,
		"& $tool 'login'", "Test-Path -LiteralPath $tool"} {
		if !strings.Contains(install, want) {
			t.Fatalf("betikte yok: %s\n%s", want, install)
		}
	}
	login := PowerShellScript("claude", `C:\Users\o'neil\.local\bin\claude.exe`, false)
	if !strings.Contains(login, `$tool = 'C:\Users\o''neil\.local\bin\claude.exe'`) || strings.Contains(login, "irm ") {
		t.Fatalf("giriş betiği yanlış:\n%s", login)
	}
	if !strings.Contains(login, "& $tool 'auth' 'login' '--claudeai'") {
		t.Fatalf("giriş komutu yok:\n%s", login)
	}
	if !strings.Contains(PowerShellScript("gemini", "", false), "https://antigravity.google/cli/install.ps1") {
		t.Fatal("gemini kurulum adresi yok")
	}
}

func TestSwitchLogsOutFirst(t *testing.T) {
	ps := PowerShellScript("chatgpt", `C:\x\codex.exe`, true)
	out, in := strings.Index(ps, "& $tool 'logout'"), strings.Index(ps, "& $tool 'login'")
	if out < 0 || in < 0 || out > in {
		t.Fatalf("çıkış girişten önce olmalı:\n%s", ps)
	}
	sh := LoginScript("claude", "/x/claude", true)
	if !strings.Contains(sh, "'/x/claude' 'auth' 'logout'") || strings.Index(sh, "logout") > strings.Index(sh, "'login'") {
		t.Fatalf("Mac betiğinde çıkış yok:\n%s", sh)
	}
	if strings.Contains(LoginScript("claude", "/x/claude", false), "logout") {
		t.Fatal("normal girişte çıkış olmamalı")
	}
}
