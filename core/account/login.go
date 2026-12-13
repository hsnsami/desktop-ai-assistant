package account

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"aiasor/core/provider"
)

// LoginCleanup: giriş betiğinin silinmesinden önceki süre (Terminal'in dosyayı açması için yeter).
const LoginCleanup = 10 * time.Minute

// loginArguments: sağlayıcının resmî giriş komutu. Yalnızca abonelikle giriş (API anahtarı değil).
var loginArguments = map[string][]string{
	"claude":  {"auth", "login", "--claudeai"},
	"chatgpt": {"login"},
	"gemini":  {"acp", "--login"},
}

// logoutArguments: hesap değiştirirken önce çalışan resmî çıkış komutu (2026-12-13'te araçların
// yardım çıktısından doğrulandı: claude auth logout, codex logout, agy logout).
var logoutArguments = map[string][]string{
	"claude":  {"auth", "logout"},
	"chatgpt": {"logout"},
	"gemini":  {"logout"},
}

// installers: araç kurulu değilse resmî tek satırlık kurulum betiği.
// Mac: ~/.local/bin'e kurulur (Terminal'de curl | bash). Windows: resmî PowerShell betikleri (irm | iex);
// adresler ve kurulum yerleri 2026-12-13'te betiklerin kendisinden okundu (provider/paths_windows.go).
var installers = map[string]struct{ name, url, binary string }{
	"claude": {"Claude Code", "https://claude.ai/install.sh", "claude"},
	"gemini": {"Antigravity", "https://antigravity.google/cli/install.sh", "agy"},
}

var windowsInstallers = map[string]struct{ name, url, tool string }{
	"claude":  {"Claude Code", "https://claude.ai/install.ps1", `$env:USERPROFILE\.local\bin\claude.exe`},
	"chatgpt": {"Codex", "https://chatgpt.com/codex/install.ps1", `$env:LOCALAPPDATA\Programs\OpenAI\Codex\bin\codex.exe`},
	"gemini":  {"Antigravity", "https://antigravity.google/cli/install.ps1", `$env:LOCALAPPDATA\agy\bin\agy.exe`},
}

// Installable: AI’a Sor bu aracı kendisi (görünür bir pencerede, resmî betikle) kurabilir mi.
func Installable(key string) bool {
	switch runtime.GOOS {
	case "darwin":
		_, ok := installers[key]
		return ok
	case "windows":
		_, ok := windowsInstallers[key]
		return ok
	}
	return false
}

func executable(key string) string {
	switch key {
	case "claude":
		return provider.ClaudeExecutable()
	case "chatgpt":
		return provider.CodexExecutable()
	case "gemini":
		return provider.AgyExecutable()
	}
	return ""
}

// shellQuote: tek tırnakla güvenli kabuk alıntısı.
func shellQuote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}

// InstallScript: önce resmî kurulum, sonra aynı pencerede giriş. Adresler sabit, yalnızca HTTPS.
func InstallScript(key string) string {
	installer := installers[key]
	command := []string{`"$HOME/.local/bin/` + installer.binary + `"`}
	for _, argument := range loginArguments[key] {
		command = append(command, shellQuote(argument))
	}
	return "#!/bin/zsh\n" +
		"clear\n" +
		"echo " + shellQuote("AI’a Sor: "+installer.name+" resmî kurulum betiğiyle kuruluyor ("+installer.url+").") + "\n" +
		"echo\n" +
		"if ! /usr/bin/curl -fsSL --proto '=https' --tlsv1.2 " + shellQuote(installer.url) + " | /bin/bash; then\n" +
		"  echo\n" +
		"  echo 'Kurulum tamamlanamadı. İnternet bağlantını denetleyip AI’a Sor ayarlarından yeniden dene.'\n" +
		"  exit 1\n" +
		"fi\n" +
		"echo\n" +
		"echo 'AI’a Sor: tarayıcı açılınca hesabınla giriş yap.'\n" +
		"echo\n" +
		strings.Join(command, " ") + "\n" +
		"echo\n" +
		"echo 'Bitti. Bu pencereyi kapatıp AI’a Sor’a dönebilirsin.'\n"
}

// LoginScript: Terminal'de çalışacak betik. İçerik sabit; yalnızca bizim bulduğumuz araç yolu girer.
func LoginScript(key, tool string, switching bool) string {
	logout := ""
	if switching {
		parts := []string{shellQuote(tool)}
		for _, argument := range logoutArguments[key] {
			parts = append(parts, shellQuote(argument))
		}
		logout = "echo 'AI’a Sor: önce şimdiki hesaptan çıkılıyor.'\n" + strings.Join(parts, " ") +
			" || echo 'Uyarı: çıkış doğrulanamadı. Tarayıcıda yeni hesabı seçtiğinden emin ol.'\necho\n"
	}
	var command []string
	command = append(command, shellQuote(tool))
	for _, argument := range loginArguments[key] {
		command = append(command, shellQuote(argument))
	}
	return "#!/bin/zsh\n" +
		"clear\n" + logout +
		"echo 'AI’a Sor: tarayıcı açılınca hesabınla giriş yap.'\n" +
		"echo\n" +
		strings.Join(command, " ") + "\n" +
		"echo\n" +
		"echo 'Bitti. Bu pencereyi kapatıp AI’a Sor’a dönebilirsin.'\n"
}

// Login: resmî giriş akışını (araç yoksa ve kurulabiliyorsa önce kurulumu) görünür bir pencerede başlatır:
// Mac'te Terminal, Windows'ta PowerShell. Tarayıcı oradan açılır. Giriş komutları etkileşimli olabildiği
// için arka planda değil, kullanıcının göreceği yerde çalışır.
// switching true ise (hesap değiştir) giriş öncesinde resmî çıkış komutu çalışır.
func Login(key string, switching bool) error {
	if _, ok := loginArguments[key]; !ok {
		return errors.New("Bilinmeyen sağlayıcı.")
	}
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		return errors.New("Bu sistemde giriş henüz desteklenmiyor.")
	}
	tool := executable(key)
	if tool == "" && !Installable(key) {
		return errors.New("Önce aracı kur.")
	}
	content, name := "", "giris-"+key+".command"
	switch {
	case runtime.GOOS == "windows":
		content, name = PowerShellScript(key, tool, switching && tool != ""), "giris-"+key+".ps1"
	case tool != "":
		content = LoginScript(key, tool, switching)
	default:
		content = InstallScript(key)
	}
	removeStale()
	directory, err := os.MkdirTemp("", "aia-sor-giris-")
	if err != nil {
		return errors.New("Giriş başlatılamadı.")
	}
	_ = os.Chmod(directory, 0o700)
	script := filepath.Join(directory, name)
	if err := os.WriteFile(script, []byte(content), 0o700); err != nil {
		_ = os.RemoveAll(directory)
		return errors.New("Giriş başlatılamadı.")
	}
	if err := openWindow(script); err != nil {
		_ = os.RemoveAll(directory)
		return err
	}
	time.AfterFunc(LoginCleanup, func() { _ = os.RemoveAll(directory) })
	return nil
}

// removeStale: çekirdek erken kapandıysa önceki girişlerden kalan betik klasörlerini siler.
func removeStale() {
	matches, _ := filepath.Glob(filepath.Join(os.TempDir(), "aia-sor-giris-*"))
	for _, match := range matches {
		if info, err := os.Stat(match); err == nil && time.Since(info.ModTime()) > LoginCleanup {
			_ = os.RemoveAll(match)
		}
	}
}
