//go:build windows

// Ekran, pencere ve pano okuma. Görseller PNG/JPEG olarak çekirdeğe base64 gider; diske yazılmaz.
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/jpeg"
	"image/png"
	"syscall"
	"time"
	"unsafe"
)

const maxImageBytes = 6 * 1024 * 1024 // çekirdeğin sınırı 8 MB; pay bırakılır

// screenDIB: ekranın bir dikdörtgenini 32 bit DIB'e kopyalar. bits: BGRA, yukarıdan aşağı.
type screenDIB struct {
	bitmap uintptr
	bits   []byte
	w, h   int32
}

func newDIB(w, h int32) *screenDIB {
	header := BITMAPINFOHEADER{BiSize: uint32(unsafe.Sizeof(BITMAPINFOHEADER{})), BiWidth: w, BiHeight: -h,
		BiPlanes: 1, BiBitCount: 32, BiCompression: BI_RGB}
	var pointer uintptr
	bitmap, _, _ := pCreateDIBSection.Call(0, uintptr(unsafe.Pointer(&header)), DIB_RGB_COLORS,
		uintptr(unsafe.Pointer(&pointer)), 0, 0)
	if bitmap == 0 || pointer == 0 {
		return nil
	}
	return &screenDIB{bitmap: bitmap, bits: unsafe.Slice((*byte)(unsafe.Pointer(pointer)), int(w)*int(h)*4), w: w, h: h}
}

func (d *screenDIB) free() {
	if d != nil && d.bitmap != 0 { // nil üzerinde de güvenli
		pDeleteObject.Call(d.bitmap)
		d.bitmap, d.bits = 0, nil
	}
}

func captureScreen(x, y, w, h int32) *screenDIB {
	if w <= 0 || h <= 0 {
		return nil
	}
	dib := newDIB(w, h)
	if dib == nil {
		return nil
	}
	screen, _, _ := pGetDC.Call(0)
	memory, _, _ := pCreateCompatibleDC.Call(screen)
	old, _, _ := pSelectObject.Call(memory, dib.bitmap)
	pBitBlt.Call(memory, 0, 0, uintptr(w), uintptr(h), screen, uintptr(x), uintptr(y), SRCCOPY)
	pGdiFlush.Call()
	pSelectObject.Call(memory, old)
	pDeleteDC.Call(memory)
	pReleaseDC.Call(0, screen)
	return dib
}

// rgba: DIB'in (x, y, w, h) parçası Go görüntüsü olarak.
func (d *screenDIB) rgba(x, y, w, h int32) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
	for row := int32(0); row < h; row++ {
		source := d.bits[(int(y+row)*int(d.w)+int(x))*4:]
		target := img.Pix[int(row)*img.Stride:]
		for col := 0; col < int(w); col++ {
			target[col*4] = source[col*4+2]
			target[col*4+1] = source[col*4+1]
			target[col*4+2] = source[col*4]
			target[col*4+3] = 255
		}
	}
	return img
}

// shrink: uzun kenar en çok maxSide olacak biçimde kutu ortalamasıyla küçültür.
func shrink(img *image.RGBA, maxSide int) *image.RGBA {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	factor := 1
	for (w+factor-1)/factor > maxSide || (h+factor-1)/factor > maxSide {
		factor++
	}
	if factor == 1 {
		return img
	}
	nw, nh := w/factor, h/factor
	out := image.NewRGBA(image.Rect(0, 0, nw, nh))
	area := factor * factor
	for y := 0; y < nh; y++ {
		for x := 0; x < nw; x++ {
			var r, g, b int
			for dy := 0; dy < factor; dy++ {
				line := img.Pix[(y*factor+dy)*img.Stride+x*factor*4:]
				for dx := 0; dx < factor; dx++ {
					r += int(line[dx*4])
					g += int(line[dx*4+1])
					b += int(line[dx*4+2])
				}
			}
			at := y*out.Stride + x*4
			out.Pix[at], out.Pix[at+1], out.Pix[at+2], out.Pix[at+3] = uint8(r/area), uint8(g/area), uint8(b/area), 255
		}
	}
	return out
}

// encodeImage: PNG (yazı net kalır); çok büyükse JPEG.
func encodeImage(img *image.RGBA, preferJPEG bool) string {
	var buffer bytes.Buffer
	if !preferJPEG {
		encoder := png.Encoder{CompressionLevel: png.BestSpeed}
		if encoder.Encode(&buffer, img) == nil && buffer.Len() <= maxImageBytes {
			return base64.StdEncoding.EncodeToString(buffer.Bytes())
		}
		buffer.Reset()
	}
	for _, quality := range []int{88, 75, 60} {
		buffer.Reset()
		if jpeg.Encode(&buffer, img, &jpeg.Options{Quality: quality}) == nil && buffer.Len() <= maxImageBytes {
			return base64.StdEncoding.EncodeToString(buffer.Bytes())
		}
	}
	return ""
}

// captureWindow: öndeki pencerenin ekrandaki görüntüsü (Chrome/Edge gibi GPU ile çizenlerde de çalışır).
func captureWindow(hwnd uintptr) (string, string) {
	if hwnd == 0 {
		return "", ""
	}
	root, _, _ := pGetAncestor.Call(hwnd, GA_ROOT)
	if root != 0 {
		hwnd = root
	}
	var rect RECT
	if r, _, _ := pDwmGetWindowAttribute.Call(hwnd, DWMWA_EXTENDED_FRAME_BOUNDS, uintptr(unsafe.Pointer(&rect)),
		unsafe.Sizeof(rect)); r != 0 {
		rect = windowRect(hwnd)
	}
	vx, vy := systemMetric(SM_XVIRTUALSCREEN), systemMetric(SM_YVIRTUALSCREEN)
	vw, vh := systemMetric(SM_CXVIRTUALSCREEN), systemMetric(SM_CYVIRTUALSCREEN)
	rect.Left, rect.Top = max(rect.Left, vx), max(rect.Top, vy)
	rect.Right, rect.Bottom = min(rect.Right, vx+vw), min(rect.Bottom, vy+vh)
	w, h := rect.Right-rect.Left, rect.Bottom-rect.Top
	if w < 40 || h < 40 {
		return "", ""
	}
	// Önce pencerenin kendisi çizdirilir (üstündeki pencereler, ör. panel, görüntüye girmez);
	// boş (siyah) gelirse ekrandaki görüntüsü alınır.
	dib := printWindow(hwnd, w, h)
	if dib == nil || dib.blank() {
		dib.free()
		dib = captureScreen(rect.Left, rect.Top, w, h)
	}
	if dib == nil {
		return "", ""
	}
	defer dib.free()
	img := shrink(dib.rgba(0, 0, w, h), 1600)
	return encodeImage(img, true), windowText(hwnd)
}

// printWindow: PW_RENDERFULLCONTENT ile pencerenin kendi çizimi (Chrome/Edge gibi GPU kullananlarda da).
// Pencere çerçevesinin gölgesi yüzünden boyut ekrandakinden biraz büyük olabilir; sol üstten kırpılır.
func printWindow(hwnd uintptr, w, h int32) *screenDIB {
	full := windowRect(hwnd)
	fw, fh := full.Right-full.Left, full.Bottom-full.Top
	if fw < w || fh < h || fw > 16384 || fh > 16384 {
		return nil
	}
	whole := newDIB(fw, fh)
	if whole == nil {
		return nil
	}
	screen, _, _ := pGetDC.Call(0)
	memory, _, _ := pCreateCompatibleDC.Call(screen)
	old, _, _ := pSelectObject.Call(memory, whole.bitmap)
	ok, _, _ := pPrintWindow.Call(hwnd, memory, PW_RENDERFULL)
	pGdiFlush.Call()
	pSelectObject.Call(memory, old)
	pDeleteDC.Call(memory)
	pReleaseDC.Call(0, screen)
	if ok == 0 {
		whole.free()
		return nil
	}
	// Görünür çerçeve (DWM sınırları) penceredeki yerine göre kırpılır.
	var bounds RECT
	pDwmGetWindowAttribute.Call(hwnd, DWMWA_EXTENDED_FRAME_BOUNDS, uintptr(unsafe.Pointer(&bounds)), unsafe.Sizeof(bounds))
	dx, dy := max(bounds.Left-full.Left, 0), max(bounds.Top-full.Top, 0)
	if dx+w > fw || dy+h > fh {
		dx, dy = 0, 0
	}
	if dx == 0 && dy == 0 && w == fw && h == fh {
		return whole
	}
	part := newDIB(w, h)
	if part != nil {
		for row := int32(0); row < h; row++ {
			copy(part.bits[int(row)*int(w)*4:int(row+1)*int(w)*4], whole.bits[(int(row+dy)*int(fw)+int(dx))*4:])
		}
	}
	whole.free()
	return part
}

// blank: neredeyse tümü siyah mı (PrintWindow'un desteklemediği pencereler).
func (d *screenDIB) blank() bool {
	if d == nil || len(d.bits) == 0 {
		return true
	}
	step := len(d.bits) / 4 / 997
	if step < 1 {
		step = 1
	}
	for i := 0; i < len(d.bits)/4; i += step {
		if d.bits[i*4]|d.bits[i*4+1]|d.bits[i*4+2] > 8 {
			return false
		}
	}
	return true
}

func systemMetric(index int) int32 {
	r, _, _ := pGetSystemMetrics.Call(uintptr(index))
	return int32(r)
}

// ---------------------------------------------------------------- pano

// readClipboard: metin ya da görsel (base64 PNG). İkisi de yoksa boş.
func readClipboard(owner uintptr) (text string, imageData string) {
	opened := false
	for i := 0; i < 5 && !opened; i++ { // başka bir uygulama panoyu kısa süre tutuyor olabilir
		r, _, _ := pOpenClipboard.Call(owner)
		opened = r != 0
		if !opened {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if !opened {
		return "", ""
	}
	defer pCloseClipboard.Call()
	if r, _, _ := pIsClipboardFormatAvailable.Call(CF_UNICODETEXT); r != 0 {
		if handle, _, _ := pGetClipboardData.Call(CF_UNICODETEXT); handle != 0 {
			if pointer, _, _ := pGlobalLock.Call(handle); pointer != 0 {
				size, _, _ := pGlobalSize.Call(handle)
				units := unsafe.Slice((*uint16)(unsafe.Pointer(pointer)), size/2)
				text = syscall.UTF16ToString(units)
				pGlobalUnlock.Call(handle)
			}
		}
		if text != "" {
			return text, ""
		}
	}
	if r, _, _ := pIsClipboardFormatAvailable.Call(CF_DIB); r != 0 {
		if handle, _, _ := pGetClipboardData.Call(CF_DIB); handle != 0 {
			if pointer, _, _ := pGlobalLock.Call(handle); pointer != 0 {
				size, _, _ := pGlobalSize.Call(handle)
				data := append([]byte(nil), unsafe.Slice((*byte)(unsafe.Pointer(pointer)), size)...)
				pGlobalUnlock.Call(handle)
				if img := decodeDIB(data); img != nil {
					imageData = encodeImage(shrink(img, 2400), false)
				}
			}
		}
	}
	return "", imageData
}

// decodeDIB: panodaki CF_DIB (24/32 bit, sıkıştırmasız). Diğer biçimler yok sayılır.
func decodeDIB(data []byte) *image.RGBA {
	if len(data) < 40 {
		return nil
	}
	headerSize := binary.LittleEndian.Uint32(data)
	width := int(int32(binary.LittleEndian.Uint32(data[4:])))
	height := int(int32(binary.LittleEndian.Uint32(data[8:])))
	bits := int(binary.LittleEndian.Uint16(data[14:]))
	compression := binary.LittleEndian.Uint32(data[16:])
	if width <= 0 || width > 16384 || height == 0 || height > 16384 || height < -16384 || (bits != 24 && bits != 32) ||
		(compression != BI_RGB && compression != BI_BITFIELDS) || headerSize < 40 {
		return nil
	}
	offset := int(headerSize)
	if compression == BI_BITFIELDS && headerSize == 40 {
		offset += 12
	}
	topDown := height < 0
	if topDown {
		height = -height
	}
	stride := (width*bits/8 + 3) &^ 3
	if offset+stride*height > len(data) {
		return nil
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	step := bits / 8
	for y := 0; y < height; y++ {
		sourceRow := height - 1 - y
		if topDown {
			sourceRow = y
		}
		line := data[offset+sourceRow*stride:]
		target := img.Pix[y*img.Stride:]
		for x := 0; x < width; x++ {
			target[x*4] = line[x*step+2]
			target[x*4+1] = line[x*step+1]
			target[x*4+2] = line[x*step]
			target[x*4+3] = 255
		}
	}
	return img
}

// ---------------------------------------------------------------- alan seçimi (Ctrl+Alt+S)

type regionPicker struct {
	hwnd           uintptr
	full           *screenDIB
	dark           *screenDIB // 1×1 siyah; AlphaBlend ile gerilerek karartır (ikinci tam ekran kopyası yok)
	x, y           int32      // sanal ekranın sol üstü
	dragging       bool
	start, current POINT
	done           func(img *image.RGBA)
}

var picker *regionPicker

func startRegion(done func(img *image.RGBA)) {
	if picker != nil {
		return
	}
	x, y := systemMetric(SM_XVIRTUALSCREEN), systemMetric(SM_YVIRTUALSCREEN)
	w, h := systemMetric(SM_CXVIRTUALSCREEN), systemMetric(SM_CYVIRTUALSCREEN)
	full := captureScreen(x, y, w, h)
	if full == nil {
		return
	}
	dark := newDIB(1, 1)
	if dark == nil {
		full.free()
		return
	}
	picker = &regionPicker{full: full, dark: dark, x: x, y: y, done: done}
	picker.hwnd = createWindow(WS_EX_TOPMOST|WS_EX_TOOLWINDOW, regionClass, "AI’a Sor alan seçimi", WS_POPUP,
		x, y, w, h, 0, 0)
	showWindow(picker.hwnd, SW_SHOW)
	pSetForegroundWindow.Call(picker.hwnd)
	pSetFocus.Call(picker.hwnd)
}

func (p *regionPicker) selection() RECT {
	return RECT{min(p.start.X, p.current.X), min(p.start.Y, p.current.Y), max(p.start.X, p.current.X), max(p.start.Y, p.current.Y)}
}

func (p *regionPicker) finish(ok bool) {
	if picker != p {
		return
	}
	picker = nil
	pReleaseCapture.Call()
	var img *image.RGBA
	if ok {
		r := p.selection()
		if r.Right-r.Left >= 8 && r.Bottom-r.Top >= 8 {
			img = p.full.rgba(r.Left, r.Top, r.Right-r.Left, r.Bottom-r.Top)
		}
	}
	pDestroyWindow.Call(p.hwnd)
	p.full.free()
	p.dark.free()
	if img != nil {
		p.done(img)
	}
}

// paint: geçersiz alan önce bellekte çizilir (karartılmış ekran + seçim + çerçeve), sonra tek seferde ekrana.
func (p *regionPicker) paint(dc uintptr, area RECT) {
	w, h := area.Right-area.Left, area.Bottom-area.Top
	if w <= 0 || h <= 0 {
		return
	}
	buffer, _, _ := pCreateCompatibleDC.Call(dc)
	bitmap, _, _ := pCreateCompatibleBitmap.Call(dc, uintptr(w), uintptr(h))
	oldBitmap, _, _ := pSelectObject.Call(buffer, bitmap)
	source, _, _ := pCreateCompatibleDC.Call(dc)
	oldSource, _, _ := pSelectObject.Call(source, p.full.bitmap)
	pBitBlt.Call(buffer, 0, 0, uintptr(w), uintptr(h), source, uintptr(area.Left), uintptr(area.Top), SRCCOPY)
	pSelectObject.Call(source, p.dark.bitmap)
	blend := uintptr(0) | uintptr(0)<<8 | uintptr(130)<<16 | uintptr(0)<<24 // AC_SRC_OVER, sabit saydamlık
	pAlphaBlend.Call(buffer, 0, 0, uintptr(w), uintptr(h), source, 0, 0, 1, 1, blend)
	if p.dragging {
		r := p.selection()
		r.Left, r.Top = max(r.Left, area.Left), max(r.Top, area.Top)
		r.Right, r.Bottom = min(r.Right, area.Right), min(r.Bottom, area.Bottom)
		if r.Right > r.Left && r.Bottom > r.Top {
			pSelectObject.Call(source, p.full.bitmap)
			pBitBlt.Call(buffer, uintptr(r.Left-area.Left), uintptr(r.Top-area.Top), uintptr(r.Right-r.Left),
				uintptr(r.Bottom-r.Top), source, uintptr(r.Left), uintptr(r.Top), SRCCOPY)
		}
		frame := p.selection()
		frame.Left, frame.Right = frame.Left-area.Left, frame.Right-area.Left
		frame.Top, frame.Bottom = frame.Top-area.Top, frame.Bottom-area.Top
		if selectionBrush == 0 {
			selectionBrush, _, _ = pCreateSolidBrush.Call(0x00D47800) // mavi (BGR)
		}
		pFrameRect.Call(buffer, uintptr(unsafe.Pointer(&frame)), selectionBrush)
	}
	pBitBlt.Call(dc, uintptr(area.Left), uintptr(area.Top), uintptr(w), uintptr(h), buffer, 0, 0, SRCCOPY)
	pSelectObject.Call(source, oldSource)
	pDeleteDC.Call(source)
	pSelectObject.Call(buffer, oldBitmap)
	pDeleteObject.Call(bitmap)
	pDeleteDC.Call(buffer)
}

var selectionBrush uintptr

func regionProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	p := picker
	if p == nil || p.hwnd != hwnd {
		r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	}
	switch msg {
	case WM_ERASEBKGND:
		return 1
	case WM_SETCURSOR:
		cursor, _, _ := pLoadCursorW.Call(0, IDC_CROSS)
		pSetCursor.Call(cursor)
		return 1
	case WM_PAINT:
		var ps PAINTSTRUCT
		dc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		p.paint(dc, ps.RcPaint)
		pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case WM_LBUTTONDOWN:
		p.dragging = true
		p.start = POINT{getXLParam(lParam), getYLParam(lParam)}
		p.current = p.start
		pSetCapture.Call(hwnd)
		return 0
	case WM_MOUSEMOVE:
		if p.dragging {
			before := p.selection()
			p.current = POINT{getXLParam(lParam), getYLParam(lParam)}
			after := p.selection()
			union := RECT{min(before.Left, after.Left) - 2, min(before.Top, after.Top) - 2,
				max(before.Right, after.Right) + 2, max(before.Bottom, after.Bottom) + 2}
			pInvalidateRect.Call(hwnd, uintptr(unsafe.Pointer(&union)), 0)
		}
		return 0
	case WM_LBUTTONUP:
		if p.dragging {
			p.current = POINT{getXLParam(lParam), getYLParam(lParam)}
			p.finish(true)
		}
		return 0
	case WM_KEYDOWN:
		if wParam == VK_ESCAPE {
			p.finish(false)
		}
		return 0
	case WM_RBUTTONUP:
		p.finish(false)
		return 0
	case WM_ACTIVATE:
		if loword(wParam) == 0 { // başka pencereye geçildi: seçim iptal
			p.finish(false)
			return 0
		}
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}
