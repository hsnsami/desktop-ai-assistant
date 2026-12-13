//go:build windows

package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"image"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
	"unsafe"
)

const (
	idProvider = 101
	idModel    = 102
	idEffort   = 103
	idNew      = 104
	idSettings = 105
	idAnswer   = 106
	idInput    = 107
	idSend     = 108
	idStatus   = 109

	timerRender = 1
	freshCopy   = 10 * time.Minute // 60 sn kısaydı (F-063)
	maxHistory  = 20000
	maxSource   = 150000
)

// App: arayüzün bütün durumu. Yalnızca arayüz iş parçacığında değiştirilir.
type App struct {
	settings Settings
	catalogs map[string][]Model
	accounts []Account
	checked  bool // ilk hesap denetimi geldi
	fatal    string

	panel                                    uintptr
	provider, model, effort, newButton, gear uintptr
	answer, input, send, status              uintptr
	font, bold                               uintptr
	dpi                                      int32

	conv        string
	entries     []Entry
	source      string // ilk sorudaki içerik (sayfa/metin)
	image       string // base64
	sourceLabel string
	addText     string // açık sohbete sonradan eklenen
	addImages   []string
	notice      string

	busy       bool
	requestID  string
	sentAt     time.Time
	firstAt    time.Time
	dirty      bool
	followUp   bool
	openedAt   time.Time
	clipSeq    uintptr
	clipAt     time.Time
	selfEvents chan Event

	settingsWindow *settingsUI
	focus          uintptr // panel yeniden etkinleşince odaklanacak denetim
}

var app *App

func newApp() *App {
	a := &App{settings: loadSettings(), catalogs: map[string][]Model{}}
	for _, key := range providerOrder {
		a.catalogs[key] = readCatalog(key)
	}
	if a.settings.Provider == "" {
		a.settings.Provider = "claude"
	}
	seq, _, _ := pGetClipboardSequenceNumber.Call()
	a.clipSeq = seq
	return a
}

func newID() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (a *App) s(v int32) int32 { return v * a.dpi / 96 }

// ---------------------------------------------------------------- panel penceresi

var subclassed = map[uintptr]uintptr{}

func (a *App) createPanel() {
	a.dpi = dpiOf(0)
	area := workAreaAtCursor()
	w, h := a.s(560), a.s(620)
	a.panel = createWindow(WS_EX_TOPMOST|WS_EX_CONTROLPARENT, panelClass, "AI’a Sor",
		WS_CAPTION|WS_SYSMENU|WS_THICKFRAME|WS_CLIPCHILDREN,
		area.Left+(area.Right-area.Left-w)/2, area.Top+(area.Bottom-area.Top-h)/2, w, h, 0, 0)
	a.dpi = dpiOf(a.panel)
	combo := uint32(WS_CHILD | WS_VISIBLE | WS_TABSTOP | WS_VSCROLL | CBS_DROPDOWNLIST)
	a.provider = createWindow(0, "COMBOBOX", "", combo, 0, 0, 10, 300, a.panel, idProvider)
	a.model = createWindow(0, "COMBOBOX", "", combo, 0, 0, 10, 300, a.panel, idModel)
	a.effort = createWindow(0, "COMBOBOX", "", combo, 0, 0, 10, 300, a.panel, idEffort)
	button := uint32(WS_CHILD | WS_VISIBLE | WS_TABSTOP | BS_PUSHBUTTON)
	a.newButton = createWindow(0, "BUTTON", "Yeni", button, 0, 0, 10, 10, a.panel, idNew)
	a.gear = createWindow(0, "BUTTON", "Ayarlar", button, 0, 0, 10, 10, a.panel, idSettings)
	a.answer = createWindow(0, "RICHEDIT50W", "", WS_CHILD|WS_VISIBLE|WS_VSCROLL|WS_TABSTOP|ES_MULTILINE|ES_READONLY|
		ES_AUTOVSCROLL|ES_NOHIDESEL, 0, 0, 10, 10, a.panel, idAnswer)
	a.status = createWindow(0, "STATIC", "", WS_CHILD|WS_VISIBLE|SS_LEFT|SS_NOPREFIX|SS_ENDELLIPSIS, 0, 0, 10, 10, a.panel, idStatus)
	a.input = createWindow(WS_EX_CLIENTEDGE, "EDIT", "", WS_CHILD|WS_VISIBLE|WS_TABSTOP|WS_VSCROLL|ES_MULTILINE|
		ES_AUTOVSCROLL|ES_WANTRETURN, 0, 0, 10, 10, a.panel, idInput)
	a.send = createWindow(0, "BUTTON", "Sor", WS_CHILD|WS_VISIBLE|WS_TABSTOP|BS_DEFPUSHBUTTON, 0, 0, 10, 10, a.panel, idSend)
	sendMessage(a.answer, EM_EXLIMITTEXT, 0, 0x7FFFFFFE) // varsayılan 32K sınırı RTF'e de uygulanır
	sendMessage(a.answer, EM_SETEVENTMASK, 0, ENM_LINK)
	sendMessage(a.answer, EM_AUTOURLDETECT, 0, 0)
	sendMessage(a.answer, EM_SETBKGNDCOLOR, 0, 0x00FFFFFF)
	sendMessage(a.input, EM_SETLIMITTEXT, 20000, 0)
	for _, control := range []uintptr{a.input, a.answer} {
		old, _, _ := pSetWindowLongPtrW.Call(control, ^uintptr(3) /*GWLP_WNDPROC*/, keysCallback)
		subclassed[control] = old
	}
	for _, key := range providerOrder {
		sendMessage(a.provider, CB_ADDSTRING, 0, wptr(providerNames[key]))
	}
	a.applyFonts()
	a.layout()
	a.fillProvider()
	a.render()
	pSetTimer.Call(a.panel, timerRender, 40, 0)
}

var keysCallback = syscall.NewCallback(keysProc)

// keysProc: yazı kutusunda Enter gönderir (Shift+Enter yeni satır), Esc paneli gizler, Ctrl+A hepsini seçer.
func keysProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case WM_KEYDOWN:
		switch {
		case wParam == VK_RETURN && hwnd == app.input && !keyDown(VK_SHIFT):
			app.submit()
			return 0
		case wParam == VK_ESCAPE:
			app.hidePanel()
			return 0
		case wParam == 'A' && keyDown(VK_CONTROL):
			sendMessage(hwnd, EM_SETSEL, 0, ^uintptr(0))
			return 0
		}
	case WM_CHAR:
		if (wParam == '\r' && hwnd == app.input && !keyDown(VK_SHIFT)) || wParam == 27 || wParam == 1 {
			return 0 // bip sesi olmasın
		}
	case 0x0087: // WM_GETDLGCODE: Enter ve Esc bize gelsin; Tab denetimler arasında gezsin
		r, _, _ := pCallWindowProcW.Call(subclassed[hwnd], hwnd, uintptr(msg), wParam, lParam)
		if lParam != 0 {
			if m := (*MSG)(unsafe.Pointer(lParam)); m.Message == WM_KEYDOWN && (m.WParam == VK_RETURN || m.WParam == VK_ESCAPE) {
				return r | 0x0004 /*DLGC_WANTALLKEYS*/
			}
		}
		return r &^ (0x0004 | 0x0002 /*DLGC_WANTTAB*/)
	}
	r, _, _ := pCallWindowProcW.Call(subclassed[hwnd], hwnd, uintptr(msg), wParam, lParam)
	return r
}

func (a *App) applyFonts() {
	if a.font != 0 {
		pDeleteObject.Call(a.font)
	}
	a.font = makeFont(9, a.dpi, 400, "Segoe UI")
	for _, control := range []uintptr{a.provider, a.model, a.effort, a.newButton, a.gear, a.status, a.input, a.send} {
		setFont(control, a.font)
	}
	margin := uintptr(a.s(10))
	sendMessage(a.answer, EM_SETMARGINS, EC_LEFTMARGIN|EC_RIGHTMARGIN, margin|margin<<16)
}

func (a *App) layout() {
	r := clientRect(a.panel)
	w, h := r.Right, r.Bottom
	pad, row := a.s(10), a.s(26)
	x := pad
	move(a.provider, x, pad, a.s(100), a.s(300))
	x += a.s(106)
	move(a.model, x, pad, a.s(170), a.s(300))
	x += a.s(176)
	move(a.effort, x, pad, a.s(100), a.s(300))
	move(a.gear, w-pad-a.s(70), pad, a.s(70), row)
	move(a.newButton, w-pad-a.s(70)-a.s(6)-a.s(56), pad, a.s(56), row)
	top := pad + row + a.s(8)
	inputH := a.s(62)
	bottom := h - pad - inputH
	move(a.status, pad, bottom-a.s(24), w-2*pad, a.s(20))
	move(a.answer, 0, top, w, bottom-a.s(28)-top)
	move(a.input, pad, bottom, w-3*pad-a.s(72), inputH)
	move(a.send, w-pad-a.s(72), bottom, a.s(72), inputH)
	a.dirty = true // sürükleyerek boyutlandırmada her adımda değil, zamanlayıcıyla çizilir
}

func (a *App) fillProvider() {
	for i, key := range providerOrder {
		if key == a.settings.Provider {
			sendMessage(a.provider, CB_SETCURSEL, uintptr(i), 0)
		}
	}
	a.fillModels()
}

func (a *App) currentModel() *Model {
	choice := a.settings.Choices[a.settings.Provider]
	for i, model := range a.catalogs[a.settings.Provider] {
		if model.ID == choice.Model {
			return &a.catalogs[a.settings.Provider][i]
		}
	}
	return nil
}

func (a *App) fillModels() {
	sendMessage(a.model, CB_RESETCONTENT, 0, 0)
	sendMessage(a.model, CB_ADDSTRING, 0, wptr("Otomatik (hızlı)"))
	selected := 0
	choice := a.settings.Choices[a.settings.Provider]
	for i, model := range a.catalogs[a.settings.Provider] {
		sendMessage(a.model, CB_ADDSTRING, 0, wptr(model.Name))
		if model.ID == choice.Model {
			selected = i + 1
		}
	}
	sendMessage(a.model, CB_SETCURSEL, uintptr(selected), 0)
	a.fillEfforts()
}

func (a *App) fillEfforts() {
	sendMessage(a.effort, CB_RESETCONTENT, 0, 0)
	model := a.currentModel()
	if model == nil || len(model.Efforts) == 0 {
		sendMessage(a.effort, CB_ADDSTRING, 0, wptr("Düşünme: otomatik"))
		sendMessage(a.effort, CB_SETCURSEL, 0, 0)
		enable(a.effort, false)
		return
	}
	enable(a.effort, true)
	choice := a.settings.Choices[a.settings.Provider]
	selected := -1
	for i, effort := range model.Efforts {
		sendMessage(a.effort, CB_ADDSTRING, 0, wptr(effort.Name))
		if effort.ID == choice.Effort {
			selected = i
		}
	}
	if selected < 0 {
		for i, effort := range model.Efforts {
			if effort.ID == model.FastEffort {
				selected = i
			}
		}
	}
	sendMessage(a.effort, CB_SETCURSEL, uintptr(max(selected, 0)), 0)
}

func (a *App) selectionChanged(control uintptr) {
	index := int(sendMessage(control, CB_GETCURSEL, 0, 0))
	switch control {
	case a.provider:
		if index >= 0 && index < len(providerOrder) {
			a.settings.Provider = providerOrder[index]
			a.fillModels()
			if len(a.catalogs[a.settings.Provider]) == 0 {
				core.Send(map[string]string{"op": "catalog", "provider": a.settings.Provider})
			}
			a.warmSelected()
		}
	case a.model:
		choice := Choice{}
		models := a.catalogs[a.settings.Provider]
		if index >= 1 && index <= len(models) {
			choice.Model = models[index-1].ID
			choice.Effort = models[index-1].FastEffort
		}
		a.settings.Choices[a.settings.Provider] = choice
		a.fillEfforts()
		a.warmSelected()
	case a.effort:
		model := a.currentModel()
		if model != nil && index >= 0 && index < len(model.Efforts) {
			choice := a.settings.Choices[a.settings.Provider]
			choice.Effort = model.Efforts[index].ID
			a.settings.Choices[a.settings.Provider] = choice
			a.warmSelected()
		}
	}
	saveSettings(a.settings)
}

func (a *App) warmSelected() {
	choice := a.settings.Choices[a.settings.Provider]
	core.Send(map[string]string{"op": "warm", "provider": a.settings.Provider, "model": choice.Model, "effort": choice.Effort})
}

// ---------------------------------------------------------------- açma ve içerik

func (a *App) hasContent() bool {
	return len(a.entries) > 0 || a.source != "" || a.image != ""
}

func (a *App) resetChat() {
	if a.conv != "" {
		if a.busy {
			core.Send(map[string]string{"op": "cancel", "id": a.requestID})
		}
		core.Send(map[string]string{"op": "close", "conv": a.conv})
	}
	a.conv = newID()
	a.entries, a.source, a.image, a.sourceLabel = nil, "", "", ""
	a.addText, a.addImages, a.notice = "", nil, ""
	a.busy, a.followUp = false, false
	setText(a.send, "Sor")
	setText(a.input, "")
	a.dirty = true
}

// reveal: paneli imlecin olduğu ekranda gösterir ve yazı kutusuna odaklanır. Süre ölçülür.
func (a *App) reveal(pressed time.Time) {
	if !isVisible(a.panel) {
		area := workAreaAtCursor()
		r := windowRect(a.panel)
		w, h := r.Right-r.Left, r.Bottom-r.Top
		if r.Left < area.Left || r.Right > area.Right || r.Top < area.Top || r.Bottom > area.Bottom {
			pSetWindowPos.Call(a.panel, 0, uintptr(area.Left+(area.Right-area.Left-w)/2),
				uintptr(area.Top+(area.Bottom-area.Top-h)/2), 0, 0, SWP_NOSIZE|SWP_NOZORDER)
		}
	}
	a.render()
	a.updateStatus()
	showWindow(a.panel, SW_SHOW)
	pSetForegroundWindow.Call(a.panel)
	a.focus = a.input
	pSetFocus.Call(a.input)
	// Açılış süresi çizim dahil ölçülsün: panel ve bütün denetimler şimdi çizilir.
	pRedrawWindow.Call(a.panel, 0, 0, 0x0001|0x0100|0x0080 /*INVALIDATE|UPDATENOW|ALLCHILDREN*/)
	elapsed := time.Since(pressed)
	a.openedAt = time.Now()
	logMeasure("panel_ms=%d", elapsed.Milliseconds())
	if a.fatal != "" {
		a.notice = a.fatal
	}
}

func (a *App) hidePanel() { showWindow(a.panel, SW_HIDE) }

// openPanel: tepsiden açılış; sohbet varsa olduğu gibi kalır.
func (a *App) openPanel(pressed time.Time) {
	if a.conv == "" {
		a.resetChat()
	}
	if !a.hasContent() {
		a.notice = "Bir metni kopyala (Ctrl+C) ve Ctrl+Alt+A’ya bas ya da doğrudan sor. Ekrandan alan için Ctrl+Alt+S."
	}
	a.reveal(pressed)
}

func (a *App) clipboardChanged() {
	seq, _, _ := pGetClipboardSequenceNumber.Call()
	if seq == a.clipSeq {
		return
	}
	a.clipSeq = seq
	foreground, _, _ := pGetForegroundWindow.Call()
	if foreground == a.panel || (a.settingsWindow != nil && foreground == a.settingsWindow.hwnd) {
		a.clipAt = time.Time{} // panelin içinden kopyalama yeni içerik sayılmaz
		return
	}
	a.clipAt = time.Now()
}

// askSmart (Ctrl+Alt+A): son 10 dk'da kopyalanan metin/görsel varsa onu, yoksa öndeki pencereyi sorar.
// Panel açık ve sohbet sürüyorsa yeni sohbet açılmaz; içerik bir sonraki soruya eklenir.
func (a *App) askSmart(pressed time.Time) {
	a.clipboardChanged()
	fresh := !a.clipAt.IsZero() && time.Since(a.clipAt) < freshCopy
	if fresh {
		a.clipAt = time.Time{}
	}
	foreground, _, _ := pGetForegroundWindow.Call()
	own := foreground == a.panel || foreground == mainHwnd || (a.settingsWindow != nil && foreground == a.settingsWindow.hwnd)
	var text, img, label string
	if fresh {
		text, img = readClipboard(mainHwnd)
		label = "Kopyalanan metin"
		if img != "" {
			label = "Kopyalanan görsel"
		}
	}
	if text == "" && img == "" && !own {
		var title string
		img, title = captureWindow(foreground)
		if img != "" {
			label = "Pencere görüntüsü"
			if title != "" {
				text = "Öndeki pencere: " + title
				label += ": " + truncate(title, 40)
			}
		}
	}
	adding := isVisible(a.panel) && a.hasContent()
	if !adding {
		a.resetChat()
	}
	if text == "" && img == "" {
		if !adding {
			a.notice = "Bir metni kopyala (Ctrl+C) ve Ctrl+Alt+A’ya bas ya da doğrudan sor. Ekrandan alan için Ctrl+Alt+S."
		}
		a.reveal(pressed)
		return
	}
	a.attach(text, img, label, adding)
	a.reveal(pressed)
}

func (a *App) askRegion(pressed time.Time) {
	startRegion(func(img *image.RGBA) {
		encoded := encodeImage(img, false)
		if encoded == "" {
			return
		}
		adding := isVisible(a.panel) && a.hasContent()
		if !adding {
			a.resetChat()
		}
		a.attach("", encoded, fmt.Sprintf("Ekran alanı (%d×%d)", img.Bounds().Dx(), img.Bounds().Dy()), adding)
		a.reveal(time.Now())
	})
	_ = pressed
}

func truncate(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	return string([]rune(text)[:limit-1]) + "…"
}

func (a *App) attach(text, img, label string, adding bool) {
	if utf8.RuneCountInString(text) > maxSource {
		text = string([]rune(text)[:maxSource])
	}
	a.notice = ""
	if adding {
		if text != "" {
			if a.addText != "" {
				a.addText += "\n\n"
			}
			a.addText += text
		}
		if img != "" && len(a.addImages) < 14 {
			a.addImages = append(a.addImages, img)
		}
		a.sourceLabel = label + " eklenecek"
	} else {
		a.source, a.image, a.sourceLabel = text, img, label
	}
	a.dirty = true
}

// ---------------------------------------------------------------- soru ve olaylar

func (a *App) submit() {
	if a.busy {
		core.Send(map[string]string{"op": "cancel", "id": a.requestID})
		return
	}
	question := strings.TrimSpace(windowText(a.input))
	if question == "" && !a.hasContent() && a.addText == "" && len(a.addImages) == 0 {
		return
	}
	if a.conv == "" {
		a.resetChat()
	}
	if a.source == "" && a.image == "" && len(a.entries) == 0 && a.addText == "" && len(a.addImages) == 0 {
		a.source = question // içerik paylaşılmadan doğrudan soru
		a.sourceLabel = ""
	}
	var history []string
	for _, entry := range a.entries {
		if entry.Answer != "" {
			history = append(history, "Soru: "+entry.Question+"\nYanıt: "+entry.Answer)
		}
	}
	historyText := strings.Join(history, "\n\n")
	if runes := []rune(historyText); len(runes) > maxHistory {
		historyText = string(runes[len(runes)-maxHistory:])
	}
	choice := a.settings.Choices[a.settings.Provider]
	model, effort := choice.Model, choice.Effort
	hasVisual := a.image != "" || len(a.addImages) > 0
	if current := a.currentModel(); hasVisual && current != nil && !current.Image {
		model, effort = "", ""
	}
	if model == "" {
		effort = ""
	}
	a.requestID = newID()
	attach := ""
	if len(a.entries) == 0 {
		attach = a.sourceLabel
	} else if a.addText != "" || len(a.addImages) > 0 {
		attach = strings.TrimSuffix(a.sourceLabel, " eklenecek")
	}
	core.Send(map[string]string{"op": "ask", "id": a.requestID, "conv": a.conv, "provider": a.settings.Provider,
		"model": model, "effort": effort, "source": a.source, "image": a.image, "question": question,
		"history": historyText, "addText": a.addText, "addImages": strings.Join(a.addImages, ","),
		"links": "", "addLinks": "", "pageImages": "", "pdf": "", "pdfPath": ""})
	shown := question
	if shown == "" {
		shown = "Bu ne anlama geliyor?"
		if a.image != "" && a.source == "" {
			shown = "Bu görsel ne anlatıyor?"
		}
	}
	a.followUp = len(a.entries) > 0
	a.entries = append(a.entries, Entry{Question: shown, Config: providerNames[a.settings.Provider], Attach: attach,
		Status: "Yanıt bekleniyor…"})
	a.addText, a.addImages, a.sourceLabel, a.notice = "", nil, "", ""
	setText(a.input, "")
	a.busy = true
	a.sentAt, a.firstAt = time.Now(), time.Time{}
	setText(a.send, "Durdur")
	a.dirty = true
	a.render()
	a.updateStatus()
}

func (a *App) modelNames(provider, modelID, effortID, fallbackModel string) (string, string) {
	for _, model := range a.catalogs[provider] {
		if model.ID == modelID {
			for _, effort := range model.Efforts {
				if effort.ID == effortID {
					return model.Name, effort.Name
				}
			}
			return model.Name, effortID
		}
	}
	if fallbackModel == "" {
		fallbackModel = modelID
	}
	return fallbackModel, effortID
}

func (a *App) handle(event Event) {
	if a.selfEvents != nil {
		select {
		case a.selfEvents <- event:
		default:
		}
	}
	switch event.Type {
	case "catalog":
		if len(event.Models) > 0 {
			a.catalogs[event.Provider] = event.Models
			if event.Provider == a.settings.Provider {
				a.fillModels()
			}
		}
		return
	case "accounts":
		a.accounts = event.Accounts
		first := !a.checked
		a.checked = true
		if a.settingsWindow != nil {
			a.settingsWindow.update()
		}
		if first && !a.anyReady() && a.selfEvents == nil {
			a.openSettings()
		} else if first && !a.providerReady(a.settings.Provider) {
			for _, key := range providerOrder { // seçili hesap hazır değilse hazır olana geç
				if a.providerReady(key) {
					a.settings.Provider = key
					a.fillProvider()
					a.warmSelected()
					break
				}
			}
		}
		return
	case "login":
		if a.settingsWindow != nil {
			a.settingsWindow.loginResult(event)
		}
		return
	case "fatal":
		a.fatal = event.Message
		a.notice = event.Message
		a.dirty = true
		return
	case "warm", "ready":
		if event.Type == "warm" && event.OK != nil && !*event.OK && event.Provider == a.settings.Provider &&
			isVisible(a.panel) && len(a.entries) == 0 && event.Error != "" {
			a.notice = event.Error
			a.dirty = true
		}
		return
	case "exit":
		if a.busy {
			a.finish("", "Yardımcı süreç kapandı. Tekrar dene.")
		}
		return
	}
	if event.ID != a.requestID || !a.busy || len(a.entries) == 0 {
		return
	}
	entry := &a.entries[len(a.entries)-1]
	switch event.Type {
	case "started":
		model, effort := a.modelNames(event.Provider, event.Model, event.Effort, event.ModelName)
		parts := []string{providerNames[event.Provider]}
		for _, part := range []string{model, effort} {
			if part != "" {
				parts = append(parts, part)
			}
		}
		entry.Config = strings.Join(parts, " · ")
	case "status":
		entry.Status = event.Text
		if strings.HasPrefix(event.Text, "Bağlantı") {
			entry.Opened = append(entry.Opened, event.Text)
		}
	case "delta":
		entry.Status = ""
		if a.firstAt.IsZero() {
			a.firstAt = time.Now()
		}
		entry.Answer += event.Text
	case "done":
		entry.Answer = event.Text
		entry.Status = ""
		logMeasure("saglayici=%s ilk_ms=%d toplam_ms=%d takip=%t", a.settings.Provider, event.FirstMs, event.TotalMs, a.followUp)
		a.finish("", "")
		return
	default: // error
		a.finish(event.Message, "")
		return
	}
	a.dirty = true
	a.updateStatus()
}

func (a *App) finish(message, fallback string) {
	if len(a.entries) > 0 {
		entry := &a.entries[len(a.entries)-1]
		entry.Status = ""
		if message == "" {
			message = fallback
		}
		if message != "" {
			if message == "İstek durduruldu." && entry.Answer != "" {
				message = ""
			}
			entry.Error = message
		}
	}
	a.busy = false
	setText(a.send, "Sor")
	a.dirty = true
	a.render()
	a.updateStatus()
}

func (a *App) updateStatus() {
	text := ""
	switch {
	case a.busy && a.firstAt.IsZero():
		text = "Yanıt bekleniyor…"
	case a.busy:
		text = fmt.Sprintf("Yazıyor… (ilk kelime %.1f sn)", a.firstAt.Sub(a.sentAt).Seconds())
	case a.sourceLabel != "":
		text = a.sourceLabel + " · soruyu yaz, Enter’a bas (boş bırakırsan “Bu ne anlama geliyor?”)"
	case len(a.entries) > 0:
		text = "Takip sorusu yaz ya da Ctrl+Alt+A ile içerik ekle. Yeni sohbet için Yeni."
	default:
		text = "Enter: sor · Shift+Enter: yeni satır · Esc: gizle"
	}
	setText(a.status, text)
}

// render: sohbeti RichEdit'e yazar (akış sırasında en çok 25 kez/sn).
func (a *App) render() {
	if a.panel == 0 {
		return
	}
	a.dirty = false
	r := clientRect(a.answer)
	width := int((r.Right - 2*a.s(14)) * 1440 / a.dpi)
	rtf := renderTranscript(a.entries, a.notice, width)
	data := append([]byte(rtf), 0)
	setting := SETTEXTEX{Flags: 0, Codepage: 0}
	// Kullanıcı yukarı kaydırdıysa ya da metin seçtiyse akış sırasında yeri ve seçimi korunur.
	info := SCROLLINFO{CbSize: uint32(unsafe.Sizeof(SCROLLINFO{})), FMask: 0x17 /*SIF_ALL*/}
	pGetScrollInfo.Call(a.answer, 1 /*SB_VERT*/, uintptr(unsafe.Pointer(&info)))
	atBottom := info.NPage == 0 || info.NPos+int32(info.NPage) >= info.NMax-a.s(8)
	var scroll POINT
	var selection CHARRANGE
	sendMessage(a.answer, EM_GETSCROLLPOS, 0, uintptr(unsafe.Pointer(&scroll)))
	sendMessage(a.answer, EM_EXGETSEL, 0, uintptr(unsafe.Pointer(&selection)))
	sendMessage(a.answer, WM_SETREDRAW, 0, 0)
	sendMessage(a.answer, EM_SETTEXTEX, uintptr(unsafe.Pointer(&setting)), uintptr(unsafe.Pointer(&data[0])))
	if selection.Max > selection.Min {
		sendMessage(a.answer, EM_EXSETSEL, 0, uintptr(unsafe.Pointer(&selection)))
	}
	if atBottom {
		sendMessage(a.answer, WM_VSCROLL, SB_BOTTOM, 0)
	} else {
		sendMessage(a.answer, EM_SETSCROLLPOS, 0, uintptr(unsafe.Pointer(&scroll)))
	}
	sendMessage(a.answer, WM_SETREDRAW, 1, 0)
	pInvalidateRect.Call(a.answer, 0, 1)
}

// linkAt: tıklanan bağlantının adresi (RichEdit alan kodundan ya da görünen metinden).
func (a *App) linkAt(chrg CHARRANGE) string {
	if chrg.Max <= chrg.Min || chrg.Max-chrg.Min > 4096 {
		return ""
	}
	buffer := make([]uint16, chrg.Max-chrg.Min+1)
	textRange := TEXTRANGEW{Chrg: chrg, LpstrText: &buffer[0]}
	sendMessage(a.answer, EM_GETTEXTRANGE, 0, uintptr(unsafe.Pointer(&textRange)))
	text := syscall.UTF16ToString(buffer)
	if i := strings.Index(text, `HYPERLINK "`); i >= 0 {
		rest := text[i+11:]
		if j := strings.IndexByte(rest, '"'); j >= 0 {
			return rest[:j]
		}
	}
	if safeLink(text) {
		return text
	}
	for _, entry := range a.entries { // görünen ad → adres
		if link := findLink(entry.Answer, text); link != "" {
			return link
		}
	}
	return ""
}

func panelProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	a := app
	if a == nil || a.panel != hwnd {
		r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	}
	switch msg {
	case WM_SIZE:
		a.layout()
		return 0
	case WM_GETMINMAXINFO:
		info := (*MINMAXINFO)(unsafe.Pointer(lParam))
		info.PtMinTrackSize = POINT{a.s(420), a.s(360)}
		return 0
	case WM_DPICHANGED:
		a.dpi = int32(loword(wParam))
		suggested := (*RECT)(unsafe.Pointer(lParam))
		pSetWindowPos.Call(hwnd, 0, uintptr(suggested.Left), uintptr(suggested.Top),
			uintptr(suggested.Right-suggested.Left), uintptr(suggested.Bottom-suggested.Top), SWP_NOZORDER|SWP_NOACTIVATE)
		a.applyFonts()
		a.layout()
		return 0
	case WM_COMMAND:
		id, code := loword(wParam), hiword(wParam)
		switch {
		case id == IDCANCEL:
			a.hidePanel()
		case id == IDOK || (id == idSend && code == BN_CLICKED):
			a.submit()
		case id == idNew && code == BN_CLICKED:
			a.resetChat()
			a.render()
			a.updateStatus()
			pSetFocus.Call(a.input)
		case id == idSettings && code == BN_CLICKED:
			a.openSettings()
		case (id == idProvider || id == idModel || id == idEffort) && code == CBN_SELCHANGE:
			a.selectionChanged(lParam)
		}
		return 0
	case WM_NOTIFY:
		header := (*NMHDR)(unsafe.Pointer(lParam))
		if header.HwndFrom == a.answer && header.Code == EN_LINK {
			link := (*ENLINK)(unsafe.Pointer(lParam))
			if link.Msg == WM_LBUTTONUP {
				openURL(a.linkAt(link.Chrg))
			}
			if link.Msg == WM_SETCURSOR {
				hand, _, _ := pLoadCursorW.Call(0, IDC_HAND)
				pSetCursor.Call(hand)
				return 1
			}
		}
		return 0
	case WM_CTLCOLORSTATIC:
		dc := wParam
		gray, _, _ := pGetSysColor.Call(COLOR_GRAYTEXT)
		pSetTextColor.Call(dc, gray)
		pSetBkMode.Call(dc, TRANSPARENT)
		brush, _, _ := pGetSysColorBrush.Call(COLOR_WINDOW)
		return brush
	case WM_TIMER:
		if wParam == timerRender && a.dirty {
			a.render()
		}
		return 0
	case WM_ACTIVATE:
		if loword(wParam) == 0 { // WA_INACTIVE: odaktaki denetimi hatırla
			if focus, _, _ := pGetFocus.Call(); focus != 0 {
				a.focus = focus
			}
		} else {
			target := a.focus
			if target == 0 {
				target = a.input
			}
			pSetFocus.Call(target)
			return 0
		}
	case WM_CLOSE:
		a.hidePanel()
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}
