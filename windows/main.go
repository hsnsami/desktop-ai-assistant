//go:build windows

// AI’a Sor (Windows): tepsi simgesi, genel kısayollar, panel ve Ayarlar. Yerel Win32 denetimleri;
// cevap RichEdit'te çizilir. Sağlayıcı köprüsü yanındaki aiasor-core.exe (JSON satırları).
package main

import (
	"os"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	mainClass     = "AIaSorMain"
	panelClass    = "AIaSorPanel"
	settingsClass = "AIaSorSettings"
	regionClass   = "AIaSorRegion"

	wmTray   = WM_APP + 2
	wmInvoke = WM_APP + 3
	wmShow   = WM_APP + 4 // ikinci kopya açılınca: Ayarlar'ı göster

	hotkeyAsk    = 1
	hotkeyRegion = 2

	menuAsk      = 1001
	menuRegion   = 1002
	menuSettings = 1003
	menuQuit     = 1004
)

var (
	hInstance   uintptr
	mainHwnd    uintptr
	trayIcon    uintptr
	bigIcon     uintptr
	taskbarMsg  uint32
	launchedAt  = time.Now()
	background  bool // --arka-plan: Windows açılışında başlatıldı
	hotkeyIssue []string

	invokeMu    sync.Mutex
	invokeQueue []func()
)

// onUI: başka bir goroutine'den arayüz iş parçacığında çalıştırır.
func onUI(f func()) {
	invokeMu.Lock()
	invokeQueue = append(invokeQueue, f)
	invokeMu.Unlock()
	postMessage(mainHwnd, wmInvoke, 0, 0)
}

func registerClass(name string, proc uintptr, background uintptr, cursor uintptr) {
	class := WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(WNDCLASSEXW{})),
		Style:         0x0003, // CS_HREDRAW | CS_VREDRAW
		LpfnWndProc:   proc,
		HInstance:     hInstance,
		HIcon:         bigIcon,
		HCursor:       cursor,
		HbrBackground: background,
		LpszClassName: wstr(name),
		HIconSm:       trayIcon,
	}
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&class)))
}

func loadIcon(size int32) uintptr {
	icon, _, _ := pLoadImageW.Call(hInstance, 1, IMAGE_ICON, uintptr(size), uintptr(size), 0)
	if icon == 0 { // kaynak yoksa (geliştirme derlemesi) yanındaki .ico
		exe, _ := os.Executable()
		path := strings.TrimSuffix(exe, ".exe") + ".ico"
		icon, _, _ = pLoadImageW.Call(0, wptr(path), IMAGE_ICON, uintptr(size), uintptr(size), LR_LOADFROMFILE)
	}
	return icon
}

func main() {
	runtime.LockOSThread()
	options := parseOptions(os.Args[1:])
	background = options.background
	if !options.selftest {
		mutex, _, err := pCreateMutexW.Call(0, 0, wptr("Local\\AIaSor-tek-kopya"))
		if mutex != 0 && err == syscall.Errno(ERROR_ALREADY_EXIST) {
			if other, _, _ := pFindWindowW.Call(wptr(mainClass), 0); other != 0 {
				pAllowSetForegroundWindow.Call(^uintptr(0))
				postMessage(other, wmShow, 0, 0)
			}
			return
		}
	}
	if pSetProcessDpiAwarenessContext.Find() == nil {
		pSetProcessDpiAwarenessContext.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2 (-4)
	}
	controls := INITCOMMONCONTROLSEX{DwSize: 8, DwICC: 0x00004000 | 0x000000FF}
	pInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&controls)))
	pLoadLibraryW.Call(wptr("Msftedit.dll"))
	hInstance, _, _ = pGetModuleHandleW.Call(0)
	trayIcon = loadIcon(systemMetric(SM_CXSMICON))
	bigIcon = loadIcon(32)
	arrow, _, _ := pLoadCursorW.Call(0, IDC_ARROW)
	window, _, _ := pGetSysColorBrush.Call(COLOR_WINDOW)
	registerClass(mainClass, syscall.NewCallback(mainProc), 0, arrow)
	registerClass(panelClass, syscall.NewCallback(panelProc), window, arrow)
	registerClass(settingsClass, syscall.NewCallback(settingsProc), window, arrow)
	registerClass(regionClass, syscall.NewCallback(regionProc), 0, arrow)
	taskbarCreated, _, _ := user32.NewProc("RegisterWindowMessageW").Call(wptr("TaskbarCreated"))
	taskbarMsg = uint32(taskbarCreated)

	mainHwnd = createWindow(WS_EX_TOOLWINDOW, mainClass, "AI’a Sor", WS_OVERLAPPED, 0, 0, 0, 0, 0, 0)
	app = newApp()
	if err := core.Start(mainHwnd); err != nil {
		app.fatal = "Uygulamanın yardımcı dosyası (aiasor-core.exe) başlatılamadı. AI’a Sor’u yeniden kur."
	}
	app.createPanel()
	if options.selftest {
		go runSelfTest(options)
	} else {
		addTray()
		registerHotkeys()
		pAddClipboardFormatListener.Call(mainHwnd)
		core.Send(map[string]string{"op": "accounts"})
		app.warmSelected()
		if !background {
			text := "Bir metni kopyala ve Ctrl+Alt+A’ya bas; ekrandan alan için Ctrl+Alt+S."
			if len(hotkeyIssue) > 0 {
				text = strings.Join(hotkeyIssue, " ") + " başka bir uygulamada kullanılıyor. Tepsideki simgeden sorabilirsin."
			}
			balloon("AI’a Sor çalışıyor", text)
		}
	}
	var msg MSG
	for {
		releaseStrings()
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if dialog := dialogFor(msg.Hwnd); dialog != 0 {
			if handled, _, _ := pIsDialogMessageW.Call(dialog, uintptr(unsafe.Pointer(&msg))); handled != 0 {
				continue
			}
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
	removeTray()
	core.Stop()
}

// dialogFor: Tab ve Esc tuşları için iletinin ait olduğu üst pencere (panel ya da Ayarlar).
func dialogFor(hwnd uintptr) uintptr {
	if hwnd == 0 {
		return 0
	}
	root, _, _ := pGetAncestor.Call(hwnd, GA_ROOT)
	if app != nil && (root == app.panel || (app.settingsWindow != nil && root == app.settingsWindow.hwnd)) {
		return root
	}
	return 0
}

type options struct {
	background bool
	selftest   bool
	output     string
	snapshot   string
	provider   string
	question   string
}

func parseOptions(args []string) options {
	var o options
	for i := 0; i < len(args); i++ {
		next := func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		switch args[i] {
		case "--arka-plan":
			o.background = true
		case "--selftest":
			o.selftest = true
			o.output = next()
		case "--snapshot":
			o.snapshot = next()
		case "--saglayici":
			o.provider = next()
		case "--soru":
			o.question = next()
		}
	}
	return o
}

func registerHotkeys() {
	for _, key := range []struct {
		id   int
		vk   uintptr
		name string
	}{{hotkeyAsk, 'A', "Ctrl+Alt+A"}, {hotkeyRegion, 'S', "Ctrl+Alt+S"}} {
		if r, _, _ := pRegisterHotKey.Call(mainHwnd, uintptr(key.id), MOD_CONTROL|MOD_ALT|MOD_NOREPEAT, key.vk); r == 0 {
			hotkeyIssue = append(hotkeyIssue, key.name)
		}
	}
}

// ---------------------------------------------------------------- tepsi simgesi

func trayData() NOTIFYICONDATAW {
	data := NOTIFYICONDATAW{CbSize: uint32(unsafe.Sizeof(NOTIFYICONDATAW{})), HWnd: mainHwnd, UID: 1,
		UFlags: NIF_MESSAGE | NIF_ICON | NIF_TIP, UCallbackMessage: wmTray, HIcon: trayIcon}
	copy(data.SzTip[:], syscall.StringToUTF16("AI’a Sor · Ctrl+Alt+A sor · Ctrl+Alt+S alan"))
	return data
}

func addTray() {
	data := trayData()
	pShellNotifyIconW.Call(NIM_ADD, uintptr(unsafe.Pointer(&data)))
}

func removeTray() {
	data := trayData()
	pShellNotifyIconW.Call(NIM_DELETE, uintptr(unsafe.Pointer(&data)))
}

func balloon(title, text string) {
	data := trayData()
	data.UFlags = NIF_INFO
	copy(data.SzInfoTitle[:63], syscall.StringToUTF16(title))
	copy(data.SzInfo[:255], syscall.StringToUTF16(text))
	data.DwInfoFlags = NIIF_INFO
	pShellNotifyIconW.Call(NIM_MODIFY, uintptr(unsafe.Pointer(&data)))
}

func trayMenu() {
	menu, _, _ := pCreatePopupMenu.Call()
	pAppendMenuW.Call(menu, MF_STRING, menuAsk, wptr("Sor\tCtrl+Alt+A"))
	pAppendMenuW.Call(menu, MF_STRING, menuRegion, wptr("Ekrandan alan sor\tCtrl+Alt+S"))
	pAppendMenuW.Call(menu, MF_SEPARATOR, 0, 0)
	pAppendMenuW.Call(menu, MF_STRING, menuSettings, wptr("Ayarlar…"))
	pAppendMenuW.Call(menu, MF_STRING, menuQuit, wptr("Çık"))
	var pt POINT
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	pSetForegroundWindow.Call(mainHwnd)
	command, _, _ := pTrackPopupMenu.Call(menu, TPM_RIGHTBUTTON|TPM_RETURNCMD|TPM_NONOTIFY|TPM_BOTTOMALIGN,
		uintptr(pt.X), uintptr(pt.Y), 0, mainHwnd, 0)
	pDestroyMenu.Call(menu)
	postMessage(mainHwnd, 0, 0, 0) // WM_NULL: menü kapandıktan sonra odak doğru dönsün
	switch command {
	case menuAsk:
		app.openPanel(time.Now())
	case menuRegion:
		app.askRegion(time.Now())
	case menuSettings:
		app.openSettings()
	case menuQuit:
		pDestroyWindow.Call(mainHwnd)
	}
}

func mainProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case WM_HOTKEY:
		pressed := time.Now()
		switch wParam {
		case hotkeyAsk:
			app.askSmart(pressed)
		case hotkeyRegion:
			app.askRegion(pressed)
		}
		return 0
	case wmTray:
		switch uint32(lParam) {
		case WM_LBUTTONUP:
			app.openPanel(time.Now())
		case WM_RBUTTONUP:
			trayMenu()
		}
		return 0
	case wmCoreEvent:
		for _, event := range core.Drain() {
			app.handle(event)
		}
		return 0
	case wmInvoke:
		invokeMu.Lock()
		queue := invokeQueue
		invokeQueue = nil
		invokeMu.Unlock()
		for _, f := range queue {
			f()
		}
		return 0
	case wmShow:
		app.openSettings()
		return 0
	case WM_CLIPBOARDUPDATE:
		app.clipboardChanged()
		return 0
	case WM_DESTROY:
		pPostQuitMessage.Call(0)
		return 0
	}
	if taskbarMsg != 0 && msg == taskbarMsg { // Gezgin yeniden başladı: simge geri gelsin
		addTray()
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}
