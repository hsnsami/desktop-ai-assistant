//go:build windows

// Öz sınama: Windows'ta (GitHub Actions ya da kullanıcının bilgisayarı) panel açılış süresini, belleği,
// çekirdeğin hazır olma süresini ve hesap durumunu ölçer; istenirse gerçek bir soru sorar.
//
//	AIaSor.exe --selftest sonuc.json [--snapshot panel.png] [--saglayici claude --soru "2+2 kaç?"]
package main

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"sort"
	"syscall"
	"time"
	"unsafe"
)

const demoAnswer = "Ohm yasasına göre akım gerilimle doğru, dirençle ters orantılıdır: $$V = I \\cdot R$$\n" +
	"- **Gerilim** $V$ (volt)\n- **Akım** $I$ (amper)\n- **Direnç** $R$ (ohm, $\\Omega$)\n\n" +
	"| Büyüklük | Birim | Simge |\n|---|---|:-:|\n| Gerilim | volt | V |\n| Akım | amper | A |\n| Direnç | ohm | Ω |\n\n" +
	"Ayrıntı: [Ohm yasası](https://tr.wikipedia.org/wiki/Ohm_yasas%C4%B1). Kesir: $\\frac{a+b}{2}$, kök: $\\sqrt{x^2+1}$."

// ui: f'yi arayüz iş parçacığında çalıştırıp bitmesini bekler.
func ui(f func()) {
	done := make(chan struct{})
	onUI(func() {
		defer close(done)
		f()
	})
	<-done
}

func waitFor(events chan Event, timeout time.Duration, match func(Event) bool) (Event, bool) {
	deadline := time.After(timeout)
	for {
		select {
		case event := <-events:
			if match(event) {
				return event, true
			}
		case <-deadline:
			return Event{}, false
		}
	}
}

func millis(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func snapshot(hwnd uintptr, path string) error {
	r := windowRect(hwnd)
	w, h := r.Right-r.Left, r.Bottom-r.Top
	dib := newDIB(w, h)
	if dib == nil {
		return syscall.EINVAL
	}
	defer dib.free()
	screen, _, _ := pGetDC.Call(0)
	memory, _, _ := pCreateCompatibleDC.Call(screen)
	old, _, _ := pSelectObject.Call(memory, dib.bitmap)
	pPrintWindow.Call(hwnd, memory, PW_RENDERFULL)
	pGdiFlush.Call()
	pSelectObject.Call(memory, old)
	pDeleteDC.Call(memory)
	pReleaseDC.Call(0, screen)
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, dib.rgba(0, 0, w, h)); err != nil {
		return err
	}
	return os.WriteFile(path, buffer.Bytes(), 0o644)
}

func processMemory(pid int) (uint64, uint64) {
	if pid == 0 {
		process, _, _ := pGetCurrentProcess.Call()
		return memoryOf(process)
	}
	handle, _, _ := pOpenProcess.Call(0x1000 /*QUERY_LIMITED_INFORMATION*/ |PROCESS_VM_READ, 0, uintptr(pid))
	if handle == 0 {
		return 0, 0
	}
	defer syscall.CloseHandle(syscall.Handle(handle))
	return memoryOf(handle)
}

func runSelfTest(o options) {
	result := map[string]any{"surum": version}
	events := make(chan Event, 1024)
	ui(func() { app.selfEvents = events })
	readyAt := func() time.Time {
		core.mu.Lock()
		defer core.mu.Unlock()
		return core.readyAt
	}
	ready := !readyAt().IsZero() // olay, dinlemeye başlamadan gelmiş olabilir
	if !ready {
		_, ready = waitFor(events, 15*time.Second, func(e Event) bool { return e.Type == "ready" })
	}
	if ready {
		core.mu.Lock()
		result["cekirdek_hazir_ms"] = millis(core.readyAt.Sub(core.started))
		core.mu.Unlock()
	} else {
		result["cekirdek_hazir_ms"] = nil
		result["hata"] = "çekirdek 15 sn içinde hazır olmadı"
	}

	started := time.Now()
	ui(func() { core.Send(map[string]string{"op": "accounts"}) })
	if event, ok := waitFor(events, 20*time.Second, func(e Event) bool { return e.Type == "accounts" }); ok {
		result["hesaplar_ms"] = millis(time.Since(started))
		result["hesaplar"] = event.Accounts
	}

	// Panel açılışı: kısayoldan pencerenin tamamen çizilmesine kadar (5 kez; ilki soğuk).
	var opens []float64
	for i := 0; i < 5; i++ {
		var elapsed time.Duration
		ui(func() {
			app.hidePanel()
			pressed := time.Now()
			app.openPanel(pressed)
			elapsed = time.Since(pressed)
		})
		opens = append(opens, millis(elapsed))
		time.Sleep(150 * time.Millisecond)
	}
	result["panel_acilis_ms"] = opens
	sorted := append([]float64(nil), opens...)
	sort.Float64s(sorted)
	result["panel_acilis_ms_orta"] = sorted[len(sorted)/2]

	// Cevap biçimi: madde, tablo, formül, bağlantı.
	ui(func() {
		app.resetChat()
		app.entries = []Entry{{Question: "Ohm yasası nedir?", Config: "Claude · Haiku · Düşük", Answer: demoAnswer}}
		begin := time.Now()
		app.render()
		result["cizim_ms"] = millis(time.Since(begin))
	})
	time.Sleep(300 * time.Millisecond)
	if o.snapshot != "" {
		ui(func() {
			if err := snapshot(app.panel, o.snapshot); err != nil {
				result["goruntu_hatasi"] = err.Error()
			}
		})
	}

	if o.question != "" {
		var id string
		ui(func() {
			if o.provider != "" {
				app.settings.Provider = o.provider
				app.fillProvider()
			}
			app.resetChat()
			setText(app.input, o.question)
			app.submit()
			id = app.requestID
		})
		begin := time.Now()
		answer := map[string]any{"saglayici": o.provider}
		var first time.Duration
		for {
			event, ok := waitFor(events, 120*time.Second, func(e Event) bool { return e.ID == id })
			if !ok {
				answer["hata"] = "120 sn içinde cevap gelmedi"
				break
			}
			if event.Type == "delta" && first == 0 {
				first = time.Since(begin)
			}
			if event.Type == "done" {
				answer["ilk_kelime_ms"] = event.FirstMs
				answer["toplam_ms"] = event.TotalMs
				answer["panelde_ilk_kelime_ms"] = millis(first)
				answer["cevap"] = event.Text
				break
			}
			if event.Type == "error" {
				answer["hata"] = event.Message
				break
			}
		}
		result["soru"] = answer
		time.Sleep(300 * time.Millisecond)
	}

	uiSet, uiPrivate := processMemory(0)
	coreSet, corePrivate := processMemory(core.Pid())
	mb := func(v uint64) float64 { return float64(v*10/1048576) / 10 }
	result["bellek_mb"] = map[string]float64{"arayuz_calisma": mb(uiSet), "arayuz_ozel": mb(uiPrivate),
		"cekirdek_calisma": mb(coreSet), "cekirdek_ozel": mb(corePrivate)}

	data, _ := json.MarshalIndent(result, "", "  ")
	if o.output != "" {
		_ = os.WriteFile(o.output, data, 0o644)
	} else {
		os.Stdout.Write(data)
	}
	ui(func() { pDestroyWindow.Call(mainHwnd) })
	_ = unsafe.Pointer(nil)
}
