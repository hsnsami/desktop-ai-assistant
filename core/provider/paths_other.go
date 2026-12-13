//go:build !darwin && !windows

package provider

import (
	"io/fs"
	"path/filepath"
)

var envKeys = []string{"HOME", "USER", "LOGNAME", "TMPDIR", "LANG", "SHELL"}

// Sağlayıcı yönergeleri (Mac: resmî komut Terminal'de).
const (
	hintClaude      = "Terminal’de claude auth login çalıştırıp Claude üyeliğinle giriş yap."
	hintCodex       = "ChatGPT hesabını doğrulamak için Terminal’de codex login çalıştır."
	hintGemini      = "Terminal’de agy acp --login çalıştırıp Google hesabınla giriş yap."
	msgCodexMissing = "Mac’te ChatGPT uygulamasını kur ve hesabınla giriş yap."
	msgCodexStart   = "Mac’te ChatGPT’nin Codex aracı başlatılamadı."
)

// appTools: bu sistemde uygulama içi araç aranmaz (Windows: Aşama 8).
func appTools(string, string) []string { return nil }

func defaultCache(home string) string { return filepath.Join(home, ".cache/aia-sor") }

func defaultPath(home string) string {
	return home + "/.local/bin:/usr/local/bin:/usr/bin:/bin"
}

func executableNames(path string) []string { return []string{path} }

func executable(info fs.FileInfo) bool { return info.Mode().Perm()&0o111 != 0 }
