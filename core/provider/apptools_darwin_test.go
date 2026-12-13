package provider

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Claude uygulamasının indirdiği Claude Code: doğrulanmış en yeni sürüm seçilir.
func TestClaudeFromDesktopApp(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "Library/Application Support/Claude/claude-code")
	add := func(version, hash string, verified bool) {
		dir := filepath.Join(root, version, hash)
		tool := filepath.Join(dir, "claude.app/Contents/MacOS/claude")
		if err := os.MkdirAll(filepath.Dir(tool), 0o700); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(tool, []byte("#!/bin/sh\n"), 0o700)
		if verified {
			_ = os.WriteFile(filepath.Join(dir, ".verified"), nil, 0o600)
		}
	}
	add("2.1.9", "a", true)
	add("2.1.10", "b", true)
	add("2.1.99", "c", false) // yarım indirme: atlanır
	got := firstTool(appTools("claude", home))
	if !strings.Contains(got, "/2.1.10/b/") {
		t.Fatalf("beklenen 2.1.10, bulunan %q", got)
	}
}
