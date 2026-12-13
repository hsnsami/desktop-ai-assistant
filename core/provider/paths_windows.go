package provider

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Alt süreçlere giden ortam: yalnızca bu anahtarlar (+ PATH). Windows'ta araçlar ProgramFiles, SystemRoot
// ve kullanıcı klasörlerine bakar; Git Bash isteğe bağlı (Claude Code PowerShell'e düşer).
var envKeys = []string{"USERPROFILE", "USERNAME", "USERDOMAIN", "COMPUTERNAME", "APPDATA", "LOCALAPPDATA",
	"SYSTEMROOT", "WINDIR", "SYSTEMDRIVE", "TEMP", "TMP", "HOMEDRIVE", "HOMEPATH", "PATHEXT", "COMSPEC",
	"PROGRAMFILES", "PROGRAMFILES(X86)", "PROGRAMW6432", "PROGRAMDATA", "ALLUSERSPROFILE", "PUBLIC",
	"COMMONPROGRAMFILES", "OS", "PROCESSOR_ARCHITECTURE", "NUMBER_OF_PROCESSORS", "LANG",
	"CLAUDE_CODE_GIT_BASH_PATH", "CODEX_HOME"}

// Sağlayıcılara gösterilen yol bilgileri (Mac'teki Terminal yönergesinin Windows karşılığı).
const (
	hintClaude      = "AI’a Sor Ayarlar’ında Claude için Bağlan’a basıp Claude üyeliğinle giriş yap."
	hintCodex       = "AI’a Sor Ayarlar’ında ChatGPT için Bağlan’a basıp hesabını doğrula."
	hintGemini      = "AI’a Sor Ayarlar’ında Gemini için Bağlan’a basıp Google hesabınla giriş yap."
	msgCodexMissing = "AI’a Sor Ayarlar’ında ChatGPT için Kur ve Bağlan’a bas."
	msgCodexStart   = "ChatGPT’nin Codex aracı başlatılamadı."
)

func localAppData(home string) string {
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		return local
	}
	return filepath.Join(home, "AppData", "Local")
}

func roamingAppData(home string) string {
	if roaming := os.Getenv("APPDATA"); roaming != "" {
		return roaming
	}
	return filepath.Join(home, "AppData", "Roaming")
}

// appTools: resmî kurulum betiklerinin araçları koyduğu yerler (betikler PATH'i her zaman güncellemiyor,
// güncellese de çalışan uygulamaya yansımıyor). Kaynaklar 2026-12-13'te okundu:
//   - Claude Code (claude.ai/install.ps1): %USERPROFILE%\.local\bin\claude.exe (SearchPath'te).
//   - Codex (chatgpt.com/codex/install.ps1): %LOCALAPPDATA%\Programs\OpenAI\Codex\bin\codex.exe,
//     asıl paket %USERPROFILE%\.codex\packages\standalone\current\bin. npm kurulumunda .cmd kabuğu değil,
//     paketin içindeki codex.exe (bin/codex.js'in aradığı yer).
//   - Antigravity (antigravity.google/cli/install.ps1): %LOCALAPPDATA%\agy\bin\agy.exe.
//
// Masaüstü uygulamalarının (Claude, ChatGPT/Codex) içindeki araçların yolu belgelenmemiş; tahmin edilmez.
func appTools(name, home string) []string {
	local, roaming := localAppData(home), roamingAppData(home)
	switch name {
	case "codex":
		triple, platform := "x86_64-pc-windows-msvc", "codex-win32-x64"
		if runtime.GOARCH == "arm64" {
			triple, platform = "aarch64-pc-windows-msvc", "codex-win32-arm64"
		}
		npm := filepath.Join(roaming, "npm", "node_modules", "@openai", "codex")
		return []string{
			filepath.Join(local, "Programs", "OpenAI", "Codex", "bin", "codex.exe"),
			filepath.Join(home, ".codex", "packages", "standalone", "current", "bin", "codex.exe"),
			filepath.Join(npm, "node_modules", "@openai", platform, "vendor", triple, "bin", "codex.exe"),
			filepath.Join(roaming, "npm", "node_modules", "@openai", platform, "vendor", triple, "bin", "codex.exe"),
			filepath.Join(npm, "vendor", triple, "bin", "codex.exe"),
		}
	case "agy":
		return []string{filepath.Join(local, "agy", "bin", "agy.exe")}
	case "claude":
		return []string{filepath.Join(home, ".local", "bin", "claude.exe")}
	}
	return nil
}

func defaultCache(home string) string {
	return filepath.Join(localAppData(home), "aia-sor")
}

func defaultPath(home string) string {
	parts := []string{filepath.Join(home, ".local", "bin"),
		filepath.Join(localAppData(home), "Programs", "OpenAI", "Codex", "bin"),
		filepath.Join(localAppData(home), "agy", "bin")}
	if path := os.Getenv("PATH"); path != "" {
		parts = append(parts, path)
	}
	return strings.Join(parts, string(os.PathListSeparator))
}

// executableNames: yalnızca .exe. .cmd/.bat kabukları cmd.exe üzerinden çalışır; argümanlar (ör. cevap
// kuralı) orada bozulur ve komut enjeksiyonuna açıktır. Anthropic de yerel claude.exe'yi önerir.
func executableNames(path string) []string {
	if strings.EqualFold(filepath.Ext(path), ".exe") {
		return []string{path}
	}
	return []string{path + ".exe"}
}

func executable(info fs.FileInfo) bool { return strings.EqualFold(filepath.Ext(info.Name()), ".exe") }
