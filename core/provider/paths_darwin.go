package provider

import (
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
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

// appTools: masaüstü uygulamalarının içinde gelen resmî araçlar. Kullanıcı ayrıca bir şey kurmasın diye.
//   - ChatGPT uygulaması Codex'i paketin içinde taşır (Uygulamalar ya da ~/Uygulamalar).
//   - Claude uygulaması Claude Code'u kendi klasörüne indirir: claude-code/<sürüm>/<özet>/claude.app.
//     Yalnızca indirmesi doğrulanmış (.verified) sürümler; en yenisi önce.
func appTools(name, home string) []string {
	switch name {
	case "codex":
		inner := "ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS/codex"
		return []string{"/Applications/" + inner, filepath.Join(home, "Applications", inner)}
	case "claude":
		root := filepath.Join(home, "Library/Application Support/Claude/claude-code")
		matches, _ := filepath.Glob(filepath.Join(root, "*", "*", "claude.app/Contents/MacOS/claude"))
		var verified []string
		for _, match := range matches {
			if isFile(filepath.Join(match, "../../../../.verified")) {
				verified = append(verified, match)
			}
		}
		version := func(path string) string {
			relative, _ := filepath.Rel(root, path)
			return strings.SplitN(filepath.ToSlash(relative), "/", 2)[0]
		}
		sort.SliceStable(verified, func(i, j int) bool { return versionLess(version(verified[j]), version(verified[i])) })
		return verified
	}
	return nil
}

func defaultCache(home string) string {
	return filepath.Join(home, "Library/Caches/local.aia-sor.panel")
}

func defaultPath(home string) string {
	return home + "/.local/bin:/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin"
}

func executableNames(path string) []string { return []string{path} }

func executable(info fs.FileInfo) bool { return info.Mode().Perm()&0o111 != 0 }
