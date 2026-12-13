//go:build windows

// Win32 bağlamaları: yalnızca standart kütüphane (syscall), cgo ve dış paket yok.
package main

import (
	"sync"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")

	pRegisterClassExW              = user32.NewProc("RegisterClassExW")
	pCreateWindowExW               = user32.NewProc("CreateWindowExW")
	pDefWindowProcW                = user32.NewProc("DefWindowProcW")
	pGetMessageW                   = user32.NewProc("GetMessageW")
	pTranslateMessage              = user32.NewProc("TranslateMessage")
	pDispatchMessageW              = user32.NewProc("DispatchMessageW")
	pIsDialogMessageW              = user32.NewProc("IsDialogMessageW")
	pPostMessageW                  = user32.NewProc("PostMessageW")
	pSendMessageW                  = user32.NewProc("SendMessageW")
	pPostQuitMessage               = user32.NewProc("PostQuitMessage")
	pShowWindow                    = user32.NewProc("ShowWindow")
	pUpdateWindow                  = user32.NewProc("UpdateWindow")
	pRedrawWindow                  = user32.NewProc("RedrawWindow")
	pDestroyWindow                 = user32.NewProc("DestroyWindow")
	pSetForegroundWindow           = user32.NewProc("SetForegroundWindow")
	pGetForegroundWindow           = user32.NewProc("GetForegroundWindow")
	pSetFocus                      = user32.NewProc("SetFocus")
	pRegisterHotKey                = user32.NewProc("RegisterHotKey")
	pUnregisterHotKey              = user32.NewProc("UnregisterHotKey")
	pLoadImageW                    = user32.NewProc("LoadImageW")
	pLoadCursorW                   = user32.NewProc("LoadCursorW")
	pSetCursor                     = user32.NewProc("SetCursor")
	pSetWindowPos                  = user32.NewProc("SetWindowPos")
	pMoveWindow                    = user32.NewProc("MoveWindow")
	pGetCursorPos                  = user32.NewProc("GetCursorPos")
	pMonitorFromPoint              = user32.NewProc("MonitorFromPoint")
	pMonitorFromWindow             = user32.NewProc("MonitorFromWindow")
	pGetMonitorInfoW               = user32.NewProc("GetMonitorInfoW")
	pGetWindowTextW                = user32.NewProc("GetWindowTextW")
	pGetWindowTextLengthW          = user32.NewProc("GetWindowTextLengthW")
	pSetWindowTextW                = user32.NewProc("SetWindowTextW")
	pGetWindowRect                 = user32.NewProc("GetWindowRect")
	pGetClientRect                 = user32.NewProc("GetClientRect")
	pIsWindowVisible               = user32.NewProc("IsWindowVisible")
	pEnableWindow                  = user32.NewProc("EnableWindow")
	pCreatePopupMenu               = user32.NewProc("CreatePopupMenu")
	pAppendMenuW                   = user32.NewProc("AppendMenuW")
	pTrackPopupMenu                = user32.NewProc("TrackPopupMenu")
	pDestroyMenu                   = user32.NewProc("DestroyMenu")
	pGetDpiForWindow               = user32.NewProc("GetDpiForWindow")
	pGetDpiForSystem               = user32.NewProc("GetDpiForSystem")
	pSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	pOpenClipboard                 = user32.NewProc("OpenClipboard")
	pCloseClipboard                = user32.NewProc("CloseClipboard")
	pGetClipboardData              = user32.NewProc("GetClipboardData")
	pIsClipboardFormatAvailable    = user32.NewProc("IsClipboardFormatAvailable")
	pAddClipboardFormatListener    = user32.NewProc("AddClipboardFormatListener")
	pGetClipboardSequenceNumber    = user32.NewProc("GetClipboardSequenceNumber")
	pGetSystemMetrics              = user32.NewProc("GetSystemMetrics")
	pGetDC                         = user32.NewProc("GetDC")
	pReleaseDC                     = user32.NewProc("ReleaseDC")
	pInvalidateRect                = user32.NewProc("InvalidateRect")
	pBeginPaint                    = user32.NewProc("BeginPaint")
	pEndPaint                      = user32.NewProc("EndPaint")
	pFillRect                      = user32.NewProc("FillRect")
	pFrameRect                     = user32.NewProc("FrameRect")
	pSetCapture                    = user32.NewProc("SetCapture")
	pReleaseCapture                = user32.NewProc("ReleaseCapture")
	pSetTimer                      = user32.NewProc("SetTimer")
	pKillTimer                     = user32.NewProc("KillTimer")
	pMessageBoxW                   = user32.NewProc("MessageBoxW")
	pIsIconic                      = user32.NewProc("IsIconic")
	pSetWindowLongPtrW             = user32.NewProc("SetWindowLongPtrW")
	pCallWindowProcW               = user32.NewProc("CallWindowProcW")
	pGetKeyState                   = user32.NewProc("GetKeyState")
	pPrintWindow                   = user32.NewProc("PrintWindow")
	pFindWindowW                   = user32.NewProc("FindWindowW")
	pGetSysColorBrush              = user32.NewProc("GetSysColorBrush")
	pGetSysColor                   = user32.NewProc("GetSysColor")
	pGetAncestor                   = user32.NewProc("GetAncestor")
	pGetWindowThreadProcessId      = user32.NewProc("GetWindowThreadProcessId")
	pSystemParametersInfoW         = user32.NewProc("SystemParametersInfoW")
	pDrawTextW                     = user32.NewProc("DrawTextW")
	pAllowSetForegroundWindow      = user32.NewProc("AllowSetForegroundWindow")
	pGetFocus                      = user32.NewProc("GetFocus")
	pGetScrollInfo                 = user32.NewProc("GetScrollInfo")

	pCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	pCreateDIBSection       = gdi32.NewProc("CreateDIBSection")
	pSelectObject           = gdi32.NewProc("SelectObject")
	pBitBlt                 = gdi32.NewProc("BitBlt")
	pDeleteDC               = gdi32.NewProc("DeleteDC")
	pDeleteObject           = gdi32.NewProc("DeleteObject")
	pCreateFontW            = gdi32.NewProc("CreateFontW")
	pSetBkMode              = gdi32.NewProc("SetBkMode")
	pSetBkColor             = gdi32.NewProc("SetBkColor")
	pSetTextColor           = gdi32.NewProc("SetTextColor")
	pCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	pGdiFlush               = gdi32.NewProc("GdiFlush")
	pAlphaBlend             = syscall.NewLazyDLL("msimg32.dll").NewProc("AlphaBlend")

	pGetModuleHandleW         = kernel32.NewProc("GetModuleHandleW")
	pCreateMutexW             = kernel32.NewProc("CreateMutexW")
	pGlobalLock               = kernel32.NewProc("GlobalLock")
	pGlobalUnlock             = kernel32.NewProc("GlobalUnlock")
	pGlobalSize               = kernel32.NewProc("GlobalSize")
	pCreateJobObjectW         = kernel32.NewProc("CreateJobObjectW")
	pSetInformationJobObject  = kernel32.NewProc("SetInformationJobObject")
	pAssignProcessToJobObject = kernel32.NewProc("AssignProcessToJobObject")
	pOpenProcess              = kernel32.NewProc("OpenProcess")
	pGetCurrentProcess        = kernel32.NewProc("GetCurrentProcess")
	pK32GetProcessMemoryInfo  = kernel32.NewProc("K32GetProcessMemoryInfo")
	pLoadLibraryW             = kernel32.NewProc("LoadLibraryW")
	pAttachConsole            = kernel32.NewProc("AttachConsole")

	pShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")
	pShellExecuteW    = shell32.NewProc("ShellExecuteW")

	pInitCommonControlsEx = comctl32.NewProc("InitCommonControlsEx")

	pRegCreateKeyExW  = advapi32.NewProc("RegCreateKeyExW")
	pRegSetValueExW   = advapi32.NewProc("RegSetValueExW")
	pRegQueryValueExW = advapi32.NewProc("RegQueryValueExW")
	pRegDeleteValueW  = advapi32.NewProc("RegDeleteValueW")
	pRegCloseKey      = advapi32.NewProc("RegCloseKey")

	pDwmGetWindowAttribute = dwmapi.NewProc("DwmGetWindowAttribute")
)

// Pencere iletileri ve sabitler.
const (
	WM_CREATE          = 0x0001
	WM_DESTROY         = 0x0002
	WM_MOVE            = 0x0003
	WM_SIZE            = 0x0005
	WM_ACTIVATE        = 0x0006
	WM_SETFOCUS        = 0x0007
	WM_SETREDRAW       = 0x000B
	WM_SETTEXT         = 0x000C
	WM_PAINT           = 0x000F
	WM_CLOSE           = 0x0010
	WM_ERASEBKGND      = 0x0014
	WM_SETCURSOR       = 0x0020
	WM_GETMINMAXINFO   = 0x0024
	WM_SETFONT         = 0x0030
	WM_NOTIFY          = 0x004E
	WM_KEYDOWN         = 0x0100
	WM_CHAR            = 0x0102
	WM_COMMAND         = 0x0111
	WM_TIMER           = 0x0113
	WM_VSCROLL         = 0x0115
	WM_CTLCOLOREDIT    = 0x0133
	WM_CTLCOLORBTN     = 0x0135
	WM_CTLCOLORSTATIC  = 0x0138
	WM_MOUSEMOVE       = 0x0200
	WM_LBUTTONDOWN     = 0x0201
	WM_LBUTTONUP       = 0x0202
	WM_LBUTTONDBLCLK   = 0x0203
	WM_RBUTTONUP       = 0x0205
	WM_HOTKEY          = 0x0312
	WM_CLIPBOARDUPDATE = 0x031D
	WM_DPICHANGED      = 0x02E0
	WM_USER            = 0x0400
	WM_APP             = 0x8000

	WS_OVERLAPPED       = 0x00000000
	WS_POPUP            = 0x80000000
	WS_CHILD            = 0x40000000
	WS_VISIBLE          = 0x10000000
	WS_CAPTION          = 0x00C00000
	WS_BORDER           = 0x00800000
	WS_SYSMENU          = 0x00080000
	WS_THICKFRAME       = 0x00040000
	WS_MINIMIZEBOX      = 0x00020000
	WS_VSCROLL          = 0x00200000
	WS_TABSTOP          = 0x00010000
	WS_GROUP            = 0x00020000
	WS_CLIPCHILDREN     = 0x02000000
	WS_EX_TOPMOST       = 0x00000008
	WS_EX_TOOLWINDOW    = 0x00000080
	WS_EX_CLIENTEDGE    = 0x00000200
	WS_EX_CONTROLPARENT = 0x00010000
	WS_EX_NOACTIVATE    = 0x08000000
	WS_EX_APPWINDOW     = 0x00040000

	ES_MULTILINE   = 0x0004
	ES_AUTOVSCROLL = 0x0040
	ES_READONLY    = 0x0800
	ES_WANTRETURN  = 0x1000
	ES_NOHIDESEL   = 0x0100

	BS_PUSHBUTTON    = 0x0000
	BS_DEFPUSHBUTTON = 0x0001
	BS_AUTOCHECKBOX  = 0x0003
	BM_GETCHECK      = 0x00F0
	BM_SETCHECK      = 0x00F1
	BST_CHECKED      = 1
	BN_CLICKED       = 0

	CBS_DROPDOWNLIST = 0x0003
	CB_ADDSTRING     = 0x0143
	CB_GETCURSEL     = 0x0147
	CB_RESETCONTENT  = 0x014B
	CB_SETCURSEL     = 0x014E
	CB_SETMINVISIBLE = 0x1701
	CBN_SELCHANGE    = 1

	SS_LEFT        = 0x0000
	SS_NOPREFIX    = 0x0080
	SS_ENDELLIPSIS = 0x4000

	SW_HIDE           = 0
	SW_SHOWNORMAL     = 1
	SW_SHOW           = 5
	SW_SHOWNOACTIVATE = 4

	SWP_NOSIZE     = 0x0001
	SWP_NOMOVE     = 0x0002
	SWP_NOZORDER   = 0x0004
	SWP_NOACTIVATE = 0x0010
	SWP_SHOWWINDOW = 0x0040

	MOD_ALT      = 0x0001
	MOD_CONTROL  = 0x0002
	MOD_NOREPEAT = 0x4000

	VK_RETURN  = 0x0D
	VK_SHIFT   = 0x10
	VK_CONTROL = 0x11
	VK_ESCAPE  = 0x1B

	IDOK     = 1
	IDCANCEL = 2

	IMAGE_ICON      = 1
	LR_DEFAULTSIZE  = 0x0040
	LR_LOADFROMFILE = 0x0010
	LR_SHARED       = 0x8000

	IDC_ARROW = 32512
	IDC_CROSS = 32515
	IDC_HAND  = 32649

	SM_CXSMICON        = 49
	SM_CYSMICON        = 50
	SM_XVIRTUALSCREEN  = 76
	SM_YVIRTUALSCREEN  = 77
	SM_CXVIRTUALSCREEN = 78
	SM_CYVIRTUALSCREEN = 79

	MONITOR_DEFAULTTONEAREST = 2

	NIM_ADD        = 0
	NIM_MODIFY     = 1
	NIM_DELETE     = 2
	NIM_SETVERSION = 4
	NIF_MESSAGE    = 0x01
	NIF_ICON       = 0x02
	NIF_TIP        = 0x04
	NIF_INFO       = 0x10
	NIF_SHOWTIP    = 0x80
	NIIF_INFO      = 0x01
	NOTIFYICON_V4  = 4
	NIN_SELECT     = WM_USER + 0
	NIN_KEYSELECT  = WM_USER + 1
	WM_CONTEXTMENU = 0x007B

	MF_STRING        = 0x0000
	MF_SEPARATOR     = 0x0800
	TPM_RIGHTBUTTON  = 0x0002
	TPM_RETURNCMD    = 0x0100
	TPM_BOTTOMALIGN  = 0x0020
	TPM_NONOTIFY     = 0x0080
	CF_UNICODETEXT   = 13
	CF_DIB           = 8
	SRCCOPY          = 0x00CC0020
	CAPTUREBLT       = 0x40000000
	TRANSPARENT      = 1
	COLOR_WINDOW     = 5
	COLOR_BTNFACE    = 15
	COLOR_GRAYTEXT   = 17
	COLOR_WINDOWTEXT = 8
	DIB_RGB_COLORS   = 0
	BI_RGB           = 0
	BI_BITFIELDS     = 3
	PW_RENDERFULL    = 2
	GA_ROOT          = 2

	DWMWA_EXTENDED_FRAME_BOUNDS = 9

	// RichEdit
	EM_SETSEL          = 0x00B1
	EM_REPLACESEL      = 0x00C2
	EM_SETLIMITTEXT    = 0x00C5
	EM_SETBKGNDCOLOR   = WM_USER + 67
	EM_SETEVENTMASK    = WM_USER + 69
	EM_GETTEXTRANGE    = WM_USER + 75
	EM_AUTOURLDETECT   = WM_USER + 91
	EM_SETTEXTEX       = WM_USER + 97
	EM_SETTARGETDEVICE = WM_USER + 72
	EM_SETMARGINS      = 0x00D3
	EM_SETRECT         = 0x00B3
	EM_GETFIRSTVISIBLE = 0x00CE
	EM_SETCUEBANNER    = 0x1501
	EM_EXGETSEL        = WM_USER + 52
	EM_EXLIMITTEXT     = WM_USER + 53
	EM_EXSETSEL        = WM_USER + 55
	EM_GETSCROLLPOS    = WM_USER + 221
	EM_SETSCROLLPOS    = WM_USER + 222
	ENM_LINK           = 0x04000000
	EN_LINK            = 0x070B
	SB_BOTTOM          = 7
	EC_LEFTMARGIN      = 1
	EC_RIGHTMARGIN     = 2

	CREATE_NO_WINDOW    = 0x08000000
	ERROR_ALREADY_EXIST = 183

	PROCESS_SET_QUOTA         = 0x0100
	PROCESS_TERMINATE         = 0x0001
	PROCESS_QUERY_INFORMATION = 0x0400
	PROCESS_VM_READ           = 0x0010
)

// Yapılar (amd64/arm64 hizalaması C ile aynı).
type POINT struct{ X, Y int32 }
type RECT struct{ Left, Top, Right, Bottom int32 }

type MSG struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      POINT
	private uint32
}

type WNDCLASSEXW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type NOTIFYICONDATAW struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     uintptr
}

type MONITORINFO struct {
	CbSize    uint32
	RcMonitor RECT
	RcWork    RECT
	DwFlags   uint32
}

type PAINTSTRUCT struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     RECT
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type BITMAPINFOHEADER struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type NMHDR struct {
	HwndFrom uintptr
	IdFrom   uintptr
	Code     uint32
}

type CHARRANGE struct{ Min, Max int32 }

type SCROLLINFO struct {
	CbSize    uint32
	FMask     uint32
	NMin      int32
	NMax      int32
	NPage     uint32
	NPos      int32
	NTrackPos int32
}

type ENLINK struct {
	Nmhdr  NMHDR
	Msg    uint32
	WParam uintptr
	LParam uintptr
	Chrg   CHARRANGE
}

type TEXTRANGEW struct {
	Chrg      CHARRANGE
	LpstrText *uint16
}

type SETTEXTEX struct {
	Flags    uint32
	Codepage uint32
}

type INITCOMMONCONTROLSEX struct {
	DwSize uint32
	DwICC  uint32
}

type PROCESS_MEMORY_COUNTERS struct {
	Cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

type MINMAXINFO struct {
	PtReserved     POINT
	PtMaxSize      POINT
	PtMaxPosition  POINT
	PtMinTrackSize POINT
	PtMaxTrackSize POINT
}

// JOBOBJECT_EXTENDED_LIMIT_INFORMATION (yalnızca LimitFlags kullanılır).
type jobLimits struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
	IoInfo                  [6]uint64
	ProcessMemoryLimit      uintptr
	JobMemoryLimit          uintptr
	PeakProcessMemoryUsed   uintptr
	PeakJobMemoryUsed       uintptr
}

// ---------------------------------------------------------------- yardımcılar

func wstr(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil { // içinde NUL olan metin: NUL'dan sonrası atılır
		for i := 0; i < len(s); i++ {
			if s[i] == 0 {
				p, _ = syscall.UTF16PtrFromString(s[:i])
				break
			}
		}
	}
	return p
}

// wptr: Win32'ye giden UTF-16 dize. Uintptr'a çevrilen tampon çöp toplayıcıya görünmez olur; bu yüzden
// ileti döngüsünün bir sonraki turuna kadar burada tutulur (releaseStrings).
var (
	pinnedMu sync.Mutex
	pinned   []*uint16
)

func wptr(s string) uintptr {
	p := wstr(s)
	pinnedMu.Lock()
	pinned = append(pinned, p)
	pinnedMu.Unlock()
	return uintptr(unsafe.Pointer(p))
}

func releaseStrings() {
	pinnedMu.Lock()
	pinned = pinned[:0]
	pinnedMu.Unlock()
}

func loword(v uintptr) uint32 { return uint32(v & 0xFFFF) }
func hiword(v uintptr) uint32 { return uint32((v >> 16) & 0xFFFF) }

func getXLParam(v uintptr) int32 { return int32(int16(v & 0xFFFF)) }
func getYLParam(v uintptr) int32 { return int32(int16((v >> 16) & 0xFFFF)) }

//go:uintptrescapes
func sendMessage(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
	r, _, _ := pSendMessageW.Call(hwnd, uintptr(msg), w, l)
	return r
}

//go:uintptrescapes
func postMessage(hwnd uintptr, msg uint32, w, l uintptr) {
	pPostMessageW.Call(hwnd, uintptr(msg), w, l)
}

func createWindow(exStyle uint32, class, title string, style uint32, x, y, w, h int32, parent, id uintptr) uintptr {
	hwnd, _, _ := pCreateWindowExW.Call(uintptr(exStyle), wptr(class), wptr(title), uintptr(style),
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), parent, id, hInstance, 0)
	return hwnd
}

func windowText(hwnd uintptr) string {
	n, _, _ := pGetWindowTextLengthW.Call(hwnd)
	if n == 0 {
		return ""
	}
	buf := make([]uint16, n+1)
	pGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), n+1)
	return syscall.UTF16ToString(buf)
}

func setText(hwnd uintptr, text string) { pSetWindowTextW.Call(hwnd, wptr(text)) }

func showWindow(hwnd uintptr, cmd int) { pShowWindow.Call(hwnd, uintptr(cmd)) }

func isVisible(hwnd uintptr) bool {
	r, _, _ := pIsWindowVisible.Call(hwnd)
	return hwnd != 0 && r != 0
}

func enable(hwnd uintptr, on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	pEnableWindow.Call(hwnd, v)
}

func setFont(hwnd, font uintptr) { sendMessage(hwnd, WM_SETFONT, font, 1) }

func move(hwnd uintptr, x, y, w, h int32) {
	pMoveWindow.Call(hwnd, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 1)
}

func clientRect(hwnd uintptr) RECT {
	var r RECT
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r
}

func windowRect(hwnd uintptr) RECT {
	var r RECT
	pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r
}

func dpiOf(hwnd uintptr) int32 {
	if pGetDpiForWindow.Find() == nil && hwnd != 0 {
		if d, _, _ := pGetDpiForWindow.Call(hwnd); d != 0 {
			return int32(d)
		}
	}
	if pGetDpiForSystem.Find() == nil {
		if d, _, _ := pGetDpiForSystem.Call(); d != 0 {
			return int32(d)
		}
	}
	return 96
}

func makeFont(points int32, dpi int32, weight int32, face string) uintptr {
	height := -(points*dpi + 36) / 72
	f, _, _ := pCreateFontW.Call(uintptr(height), 0, 0, 0, uintptr(weight), 0, 0, 0, 1 /*DEFAULT_CHARSET*/, 0, 0,
		5 /*CLEARTYPE_QUALITY*/, 0, wptr(face))
	return f
}

func messageBox(hwnd uintptr, text, title string, flags uint32) int {
	r, _, _ := pMessageBoxW.Call(hwnd, wptr(text), wptr(title), uintptr(flags))
	return int(r)
}

func keyDown(vk int) bool {
	r, _, _ := pGetKeyState.Call(uintptr(vk))
	return int16(r) < 0
}

// openURL: yalnızca http, https ve mailto (güvenlik tasarımı).
func openURL(link string) {
	if !safeLink(link) {
		return
	}
	pShellExecuteW.Call(0, wptr("open"), wptr(link), 0, 0, SW_SHOWNORMAL)
}

func setForeground(hwnd uintptr) {
	pShowWindow.Call(hwnd, SW_SHOW)
	pSetForegroundWindow.Call(hwnd)
}

// workArea: imlecin bulunduğu ekranın kullanılabilir alanı.
func workAreaAtCursor() RECT {
	var pt POINT
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	monitor, _, _ := pMonitorFromPoint.Call(uintptr(*(*uint64)(unsafe.Pointer(&pt))), MONITOR_DEFAULTTONEAREST)
	info := MONITORINFO{CbSize: uint32(unsafe.Sizeof(MONITORINFO{}))}
	pGetMonitorInfoW.Call(monitor, uintptr(unsafe.Pointer(&info)))
	return info.RcWork
}

func memoryOf(process uintptr) (workingSet, private uint64) {
	counters := PROCESS_MEMORY_COUNTERS{Cb: uint32(unsafe.Sizeof(PROCESS_MEMORY_COUNTERS{}))}
	if r, _, _ := pK32GetProcessMemoryInfo.Call(process, uintptr(unsafe.Pointer(&counters)), uintptr(counters.Cb)); r == 0 {
		return 0, 0
	}
	return uint64(counters.WorkingSetSize), uint64(counters.PagefileUsage)
}
