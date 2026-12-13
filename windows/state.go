// Kalıcı ayarlar ve yerel ölçüm günlüğü. Konuşma içeriği diske yazılmaz; günlükte yalnızca sayılar var.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

var providerOrder = []string{"chatgpt", "claude", "gemini"}

var providerNames = map[string]string{"chatgpt": "ChatGPT", "claude": "Claude", "gemini": "Gemini"}

type Choice struct {
	Model  string `json:"model"`
	Effort string `json:"effort"`
}

type Settings struct {
	Provider string            `json:"provider"`
	Choices  map[string]Choice `json:"choices"`
}

func cacheDir() string {
	if dir := os.Getenv("AIA_SOR_CACHE"); dir != "" {
		return dir
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		return filepath.Join(local, "aia-sor")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "AppData", "Local", "aia-sor")
}

func loadSettings() Settings {
	settings := Settings{Choices: map[string]Choice{}}
	if data, err := os.ReadFile(filepath.Join(cacheDir(), "ayarlar.json")); err == nil {
		_ = json.Unmarshal(data, &settings)
	}
	if settings.Choices == nil {
		settings.Choices = map[string]Choice{}
	}
	if providerNames[settings.Provider] == "" {
		settings.Provider = ""
	}
	return settings
}

func saveSettings(settings Settings) {
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return
	}
	dir := cacheDir()
	if os.MkdirAll(dir, 0o700) != nil {
		return
	}
	temporary := filepath.Join(dir, "ayarlar.tmp")
	if os.WriteFile(temporary, data, 0o600) == nil {
		_ = os.Rename(temporary, filepath.Join(dir, "ayarlar.json"))
	}
}

// readCatalog: çekirdeğin yazdığı catalog-<sağlayıcı>.json (açılışta menüler beklemeden dolsun).
func readCatalog(provider string) []Model {
	data, err := os.ReadFile(filepath.Join(cacheDir(), "catalog-"+provider+".json"))
	if err != nil {
		return nil
	}
	var catalog struct {
		Models []Model `json:"models"`
	}
	if json.Unmarshal(data, &catalog) != nil {
		return nil
	}
	return catalog.Models
}

// logMeasure: olcum.log'a tek satır; içerik değil, yalnızca sayılar ve sağlayıcı adı.
func logMeasure(format string, args ...any) {
	dir := cacheDir()
	if os.MkdirAll(dir, 0o700) != nil {
		return
	}
	file, err := os.OpenFile(filepath.Join(dir, "olcum.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer file.Close()
	fmt.Fprintf(file, "%s %s\n", time.Now().Format("2006-01-02T15:04:05"), fmt.Sprintf(format, args...))
}
