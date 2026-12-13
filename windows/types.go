// Çekirdekle konuşulan veri türleri (protokol: core/server/server.go).
package main

// Event: çekirdekten gelen tek olay (JSON satırı). Mac'teki HelperEvent ile aynı alanlar.
type Event struct {
	Type      string    `json:"type"`
	ID        string    `json:"id"`
	Provider  string    `json:"provider"`
	Text      string    `json:"text"`
	Message   string    `json:"message"`
	Model     string    `json:"model"`
	ModelName string    `json:"modelName"`
	Effort    string    `json:"effort"`
	OK        *bool     `json:"ok"`
	Error     string    `json:"error"`
	Models    []Model   `json:"models"`
	FastModel string    `json:"fastModel"`
	FirstMs   int64     `json:"firstMs"`
	TotalMs   int64     `json:"totalMs"`
	Accounts  []Account `json:"accounts"`
	Pid       int       `json:"pid"`
}

type Effort struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Model struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Efforts       []Effort `json:"efforts"`
	DefaultEffort string   `json:"defaultEffort"`
	FastEffort    string   `json:"fastEffort"`
	Image         bool     `json:"image"`
}

// Account: `accounts` cevabındaki tek sağlayıcı. LoggedIn nil: yerelden bilinemiyor (Gemini).
type Account struct {
	Provider    string `json:"provider"`
	Installed   bool   `json:"installed"`
	LoggedIn    *bool  `json:"loggedIn"`
	InstallURL  string `json:"installUrl"`
	Installable bool   `json:"installable"`
}

// version: derlemede -ldflags "-X main.version=…" ile verilir.
var version = "0.1.0-gelistirme"
