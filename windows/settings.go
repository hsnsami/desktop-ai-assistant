//go:build windows

package main

import (
	"os"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	idAccountButton = 300 // + sıra
	idStartup       = 320
	idRefresh       = 321
	idClose         = 322
	idHelp          = 323
	timerPoll       = 2
	runKey          = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue        = "AIaSor"
)

type settingsUI struct {
	hwnd      uintptr
	dpi       int32
	font      uintptr
	bold      uintptr
	names     [3]uintptr
	statuses  [3]uintptr
	buttons   [3]uintptr
	startup   uintptr
	message   uintptr
	labels    []uintptr // kalın başlıklar
	gray      map[uintptr]bool
	pending   map[string]bool
	downloads map[string]bool
	switching map[string]bool // hesap değiştirme: önce çıkışın görülmesi beklenir
	pollUntil time.Time
	polling   bool
}

func (a *App) anyReady() bool {
	for _, key := range providerOrder {
		if a.providerReady(key) {
			return true
		}
	}
	return false
}

// providerReady: kurulu ve girişli. Gemini'nin girişi yerelden bilinemez; kuruluysa sayılır (Mac ile aynı).
func (a *App) providerReady(key string) bool {
	for _, account := range a.accounts {
		if account.Provider == key {
			return account.Installed && ((account.LoggedIn != nil && *account.LoggedIn) || (account.LoggedIn == nil && key == "gemini"))
		}
	}
	return false
}

func (a *App) openSettings() {
	if a.settingsWindow == nil {
		a.settingsWindow = newSettings()
	}
	ui := a.settingsWindow
	ui.update()
	ui.refreshStartup()
	if iconic, _, _ := pIsIconic.Call(ui.hwnd); iconic != 0 {
		showWindow(ui.hwnd, 9 /*SW_RESTORE*/) // küçültülmüşse SW_SHOW geri açmaz
	}
	showWindow(ui.hwnd, SW_SHOW)
	pSetForegroundWindow.Call(ui.hwnd)
	core.Send(map[string]string{"op": "accounts"})
}

func newSettings() *settingsUI {
	ui := &settingsUI{gray: map[uintptr]bool{}, pending: map[string]bool{}, downloads: map[string]bool{}, switching: map[string]bool{}}
	ui.dpi = dpiOf(0)
	s := func(v int32) int32 { return v * ui.dpi / 96 }
	area := workAreaAtCursor()
	w, h := s(500), s(500)
	// Panel her zaman üstte; Ayarlar da üstte olmalı, yoksa panelin arkasında açılır.
	ui.hwnd = createWindow(WS_EX_CONTROLPARENT|WS_EX_APPWINDOW|WS_EX_TOPMOST, settingsClass, "AI’a Sor · Ayarlar",
		WS_CAPTION|WS_SYSMENU|WS_MINIMIZEBOX|WS_CLIPCHILDREN,
		area.Left+(area.Right-area.Left-w)/2, area.Top+(area.Bottom-area.Top-h)/2, w, h, 0, 0)
	ui.dpi = dpiOf(ui.hwnd)
	label := func(text string, x, y, width, height int32) uintptr {
		return createWindow(0, "STATIC", text, WS_CHILD|WS_VISIBLE|SS_LEFT|SS_NOPREFIX, s(x), s(y), s(width), s(height), ui.hwnd, 0)
	}
	ui.font = makeFont(9, ui.dpi, 400, "Segoe UI")
	ui.bold = makeFont(10, ui.dpi, 600, "Segoe UI")
	title := label("Hesaplar", 20, 16, 200, 22)
	helpButton := createWindow(0, "BUTTON", "Nasıl bağlanır?", WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_PUSHBUTTON,
		s(330), s(12), s(140), s(28), ui.hwnd, idHelp)
	intro := label("En az birini bağlaman yeter. Mevcut üyeliğin kullanılır; API anahtarı gerekmez. "+
		"Kur ve Bağlan’a basınca bir PowerShell penceresi açılır: resmî kurulum ve giriş orada kendiliğinden "+
		"çalışır, sen yalnızca tarayıcıda hesabınla girersin.", 20, 42, 450, 66)
	ui.gray[intro] = true
	for i, key := range providerOrder {
		y := int32(116 + 52*i)
		ui.names[i] = label(providerNames[key], 20, y, 200, 20)
		ui.statuses[i] = label("Denetleniyor…", 20, y+21, 300, 20)
		ui.gray[ui.statuses[i]] = true
		ui.buttons[i] = createWindow(0, "BUTTON", "Bağlan", WS_CHILD|WS_TABSTOP|BS_PUSHBUTTON,
			s(330), s(y+6), s(140), s(30), ui.hwnd, uintptr(idAccountButton+i))
	}
	shortcuts := label("Kısayollar", 20, 282, 440, 22)
	help := label("Ctrl+Alt+A: son 10 dakikada kopyaladığın metni ya da görseli, yoksa öndeki pencereyi sorar. "+
		"Ctrl+Alt+S: ekrandan bir alan seçip sorar. Windows ek izin istemez.", 20, 306, 450, 50)
	ui.gray[help] = true
	ui.startup = createWindow(0, "BUTTON", "Windows açılınca başlat", WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_AUTOCHECKBOX,
		s(20), s(364), s(300), s(24), ui.hwnd, idStartup)
	ui.message = label("", 20, 396, 450, 40)
	refresh := createWindow(0, "BUTTON", "Yenile", WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_PUSHBUTTON,
		s(20), s(446), s(100), s(30), ui.hwnd, idRefresh)
	closeButton := createWindow(0, "BUTTON", "Kapat", WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_DEFPUSHBUTTON,
		s(370), s(446), s(100), s(30), ui.hwnd, idClose)
	ui.labels = []uintptr{title, shortcuts, ui.names[0], ui.names[1], ui.names[2]}
	for _, control := range []uintptr{intro, ui.statuses[0], ui.statuses[1], ui.statuses[2], ui.buttons[0], ui.buttons[1],
		ui.buttons[2], helpButton, help, ui.startup, ui.message, refresh, closeButton} {
		setFont(control, ui.font)
	}
	for _, control := range ui.labels {
		setFont(control, ui.bold)
	}
	// İstemci alanı 490 px olsun (başlık çubuğu yüksekliği ekrana göre değişir).
	client := clientRect(ui.hwnd)
	outer := windowRect(ui.hwnd)
	extra := (outer.Bottom - outer.Top) - client.Bottom
	pSetWindowPos.Call(ui.hwnd, 0, 0, 0, uintptr(outer.Right-outer.Left), uintptr(s(490)+extra), SWP_NOMOVE|SWP_NOZORDER)
	return ui
}

func (ui *settingsUI) account(key string) *Account {
	for i := range app.accounts {
		if app.accounts[i].Provider == key {
			return &app.accounts[i]
		}
	}
	return nil
}

func statusText(account *Account, waiting bool) string {
	if account == nil {
		return "Denetleniyor…"
	}
	if !account.Installed {
		if waiting {
			return "Kurulum bekleniyor…"
		}
		if account.Installable {
			return "Kurulu değil · tek tıkla kurulur"
		}
		return "Kurulu değil"
	}
	switch {
	case account.LoggedIn == nil:
		return "Kurulu · giriş ilk soruda denetlenir"
	case *account.LoggedIn:
		return "Hazır"
	case waiting:
		return "Giriş bekleniyor…"
	}
	return "Giriş gerekli"
}

func (ui *settingsUI) update() {
	for i, key := range providerOrder {
		account := ui.account(key)
		if account != nil && ui.pending[key] {
			done := account.Installed && (account.LoggedIn == nil || *account.LoggedIn)
			if ui.downloads[key] {
				done = account.Installed
			}
			if ui.switching[key] {
				if account.LoggedIn != nil && !*account.LoggedIn {
					delete(ui.switching, key) // çıkış görüldü; şimdi yeni girişi bekle
				}
				done = false
			}
			if done {
				delete(ui.pending, key)
				delete(ui.downloads, key)
			}
		} else if !ui.pending[key] {
			delete(ui.switching, key)
		}
		waiting := ui.pending[key]
		setText(ui.statuses[i], statusText(account, waiting))
		button := ui.buttons[i]
		switch {
		case account == nil:
			showWindow(button, SW_HIDE)
		case account.Installed && account.LoggedIn != nil && *account.LoggedIn:
			setText(button, "Hesabı değiştir") // bağlı: çıkış yapıp başka hesapla girer
			showWindow(button, SW_SHOW)
		case !account.Installed && account.Installable:
			setText(button, "Kur ve Bağlan")
			showWindow(button, SW_SHOW)
		case !account.Installed:
			setText(button, "İndir…")
			showWindow(button, SW_SHOW)
		default:
			setText(button, "Bağlan")
			showWindow(button, SW_SHOW)
		}
		enable(button, !waiting)
	}
	if len(ui.pending) == 0 {
		ui.stopPolling()
	}
}

func (ui *settingsUI) loginResult(event Event) {
	if event.OK != nil && !*event.OK {
		delete(ui.pending, event.Provider)
		message := event.Error
		if message == "" {
			message = "Giriş başlatılamadı."
		}
		setText(ui.message, message)
		ui.update()
	}
}

func (ui *settingsUI) press(index int) {
	key := providerOrder[index]
	account := ui.account(key)
	if account == nil {
		return
	}
	setText(ui.message, "")
	if !account.Installed && !account.Installable {
		if strings.HasPrefix(account.InstallURL, "https://") {
			openURL(account.InstallURL)
			ui.pending[key], ui.downloads[key] = true, true
			ui.startPolling()
		}
		ui.update()
		return
	}
	switching := account.Installed && (account.LoggedIn == nil || *account.LoggedIn)
	pAllowSetForegroundWindow.Call(^uintptr(0)) // ASFW_ANY: PowerShell penceresi öne gelebilsin
	request := map[string]string{"op": "login", "provider": key}
	if switching {
		request["switch"] = "true" // önce resmî çıkış, sonra yeni hesapla giriş
	}
	core.Send(request)
	if switching {
		setText(ui.message, "PowerShell penceresinde önce çıkış yapılır; sonra tarayıcıda yeni hesabınla gir.")
		if account.LoggedIn != nil {
			ui.pending[key], ui.switching[key] = true, true
			ui.startPolling()
		} else {
			setText(ui.message, "PowerShell penceresinde girişi tamamla; Gemini ilk soruda hazır olur.")
		}
		ui.update()
		return
	}
	if account.Installed && account.LoggedIn == nil { // Gemini: girişi yerelden bilinemiyor, beklenecek sonuç yok
		setText(ui.message, "PowerShell penceresinde girişi tamamla; Gemini ilk soruda hazır olur.")
		return
	}
	ui.pending[key] = true
	ui.startPolling()
	ui.update()
}

// startPolling: giriş ya da kurulum sürerken durum 4 sn'de bir, en çok 10 dk yenilenir (yalnızca yerel komutlar).
func (ui *settingsUI) startPolling() {
	ui.pollUntil = time.Now().Add(10 * time.Minute)
	if !ui.polling {
		pSetTimer.Call(ui.hwnd, timerPoll, 4000, 0)
		ui.polling = true
	}
}

func (ui *settingsUI) stopPolling() {
	if ui.polling {
		pKillTimer.Call(ui.hwnd, timerPoll)
		ui.polling = false
	}
}

// ---------------------------------------------------------------- açılışta başlatma (HKCU\…\Run)

func openRunKey() (syscall.Handle, bool) {
	var key syscall.Handle
	r, _, _ := pRegCreateKeyExW.Call(uintptr(syscall.HKEY_CURRENT_USER), wptr(runKey), 0, 0, 0,
		0x20006 /*KEY_WRITE*/ |0x20019 /*KEY_READ*/, 0, uintptr(unsafe.Pointer(&key)), 0)
	return key, r == 0
}

func startupEnabled() bool {
	key, ok := openRunKey()
	if !ok {
		return false
	}
	defer pRegCloseKey.Call(uintptr(key))
	var size uint32
	r, _, _ := pRegQueryValueExW.Call(uintptr(key), wptr(runValue), 0, 0, 0, uintptr(unsafe.Pointer(&size)))
	return r == 0 && size > 0
}

func setStartup(on bool) bool {
	key, ok := openRunKey()
	if !ok {
		return false
	}
	defer pRegCloseKey.Call(uintptr(key))
	if !on {
		r, _, _ := pRegDeleteValueW.Call(uintptr(key), wptr(runValue))
		return r == 0 || r == 2 /*ERROR_FILE_NOT_FOUND*/
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	command, _ := syscall.UTF16FromString(`"` + exe + `" --arka-plan`)
	r, _, _ := pRegSetValueExW.Call(uintptr(key), wptr(runValue), 0, 1 /*REG_SZ*/, uintptr(unsafe.Pointer(&command[0])),
		uintptr(len(command)*2))
	return r == 0
}

func (ui *settingsUI) refreshStartup() {
	state := uintptr(0)
	if startupEnabled() {
		state = BST_CHECKED
	}
	sendMessage(ui.startup, BM_SETCHECK, state, 0)
}

func settingsProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	if app == nil || app.settingsWindow == nil || app.settingsWindow.hwnd != hwnd {
		r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	}
	ui := app.settingsWindow
	switch msg {
	case WM_COMMAND:
		id := int(loword(wParam))
		switch {
		case id >= idAccountButton && id < idAccountButton+3:
			ui.press(id - idAccountButton)
		case id == idStartup:
			on := sendMessage(ui.startup, BM_GETCHECK, 0, 0) == BST_CHECKED
			if !setStartup(on) {
				setText(ui.message, "Açılışta başlatma ayarı kaydedilemedi.")
			}
			ui.refreshStartup()
		case id == idRefresh:
			setText(ui.message, "")
			core.Send(map[string]string{"op": "accounts"})
		case id == idHelp:
			messageBox(hwnd, connectHelp, "Hesap nasıl bağlanır?", 0x40 /*MB_ICONINFORMATION*/)
		case id == idClose || id == IDCANCEL || id == IDOK:
			ui.hide()
		}
		return 0
	case WM_TIMER:
		if wParam == timerPoll {
			if time.Now().After(ui.pollUntil) {
				ui.pending = map[string]bool{}
				ui.stopPolling()
				ui.update()
			} else {
				core.Send(map[string]string{"op": "accounts"})
			}
		}
		return 0
	case WM_CTLCOLORSTATIC:
		dc, control := wParam, lParam
		color := uintptr(0x001C1C1C)
		if ui.gray[control] {
			color = 0x00736E6E
		}
		if control == ui.message {
			color = 0x001C1CB9 // kırmızı (BGR)
		}
		pSetTextColor.Call(dc, color)
		pSetBkMode.Call(dc, TRANSPARENT)
		brush, _, _ := pGetSysColorBrush.Call(COLOR_WINDOW)
		return brush
	case WM_CLOSE:
		ui.hide()
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

// hide: Ayarlar kapanır; panel açıksa sohbet öne gelir ve yazı kutusu odağı geri alır.
func (ui *settingsUI) hide() {
	showWindow(ui.hwnd, SW_HIDE)
	if app != nil && app.panel != 0 && isVisible(app.panel) {
		pSetForegroundWindow.Call(app.panel)
		target := app.focus
		if target == 0 {
			target = app.input
		}
		pSetFocus.Call(target)
	}
}

const connectHelp = "1. Kullandığın yapay zekânın yanındaki \"Kur ve Bağlan\" ya da \"Bağlan\" düğmesine bas.\n\n" +
	"2. Bir PowerShell penceresi açılır. Hiçbir şey yazman gerekmez; resmî kurulum kendiliğinden çalışır.\n\n" +
	"3. Tarayıcı açılınca o hizmetteki hesabınla giriş yap ve izin ver.\n\n" +
	"4. Tarayıcıda \"başarılı\" yazınca PowerShell penceresini kapatabilirsin. Burada durum birkaç saniyede \"Hazır\" olur.\n\n" +
	"Hangi üyelik? Claude: Pro ya da Max. ChatGPT: ChatGPT hesabın (Plus ve üstü önerilir). Gemini: Google hesabın. " +
	"API anahtarı gerekmez, ek ücret yok.\n\n" +
	"Başka hesaba geçmek için \"Hesabı değiştir\"e bas: önce şimdiki hesaptan çıkılır, sonra tarayıcıda yeni hesabınla girersin."
