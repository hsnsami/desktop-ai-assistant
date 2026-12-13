//go:build windows

package main

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const wmCoreEvent = WM_APP + 1

// Core: aiasor-core.exe süreci. Olaylar okuma goroutine'inden kuyruğa girer, arayüz iş parçacığı
// PostMessage ile uyandırılır (Win32 pencereleri yalnızca kendi iş parçacığından değiştirilir).
type Core struct {
	mu      sync.Mutex
	cmd     *exec.Cmd
	stdin   io.WriteCloser // yalnızca yazıcı goroutine kullanır
	queue   []Event
	notify  uintptr // olay gelince uyandırılacak pencere
	job     uintptr
	started time.Time
	readyAt time.Time
	pid     int
	out     chan []byte // sırayla yazılır (ask'tan sonra cancel gibi)
}

var core = &Core{}

func corePath() string {
	exe, err := os.Executable()
	if err != nil {
		return "aiasor-core.exe"
	}
	return filepath.Join(filepath.Dir(exe), "aiasor-core.exe")
}

// killOnCloseJob: arayüz kapanınca (çökse bile) çekirdek ve onun açtığı sağlayıcı süreçleri de kapanır.
func killOnCloseJob() uintptr {
	job, _, _ := pCreateJobObjectW.Call(0, 0)
	if job == 0 {
		return 0
	}
	var limits jobLimits
	// KILL_ON_JOB_CLOSE | BREAKAWAY_OK: giriş için açılan PowerShell penceresi işten ayrılıp açık kalabilsin.
	limits.LimitFlags = 0x2000 | 0x0800
	pSetInformationJobObject.Call(job, 9 /*JobObjectExtendedLimitInformation*/, uintptr(unsafe.Pointer(&limits)),
		unsafe.Sizeof(limits))
	return job
}

func (c *Core) Start(notify uintptr) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cmd != nil {
		return nil
	}
	c.notify = notify
	cmd := exec.Command(corePath())
	cmd.Dir = filepath.Dir(corePath())
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: CREATE_NO_WINDOW}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	c.started = time.Now()
	if err := cmd.Start(); err != nil {
		return err
	}
	if c.job == 0 {
		c.job = killOnCloseJob()
	}
	if c.job != 0 {
		if handle, _, _ := pOpenProcess.Call(PROCESS_SET_QUOTA|PROCESS_TERMINATE, 0, uintptr(cmd.Process.Pid)); handle != 0 {
			pAssignProcessToJobObject.Call(c.job, handle)
			syscall.CloseHandle(syscall.Handle(handle))
		}
	}
	c.cmd, c.stdin, c.pid = cmd, stdin, cmd.Process.Pid
	c.out = make(chan []byte, 256)
	go c.read(cmd, stdout)
	go func(out chan []byte, stdin io.WriteCloser) { // büyük istekler (görsel) arayüzü bekletmesin
		for data := range out {
			if _, err := stdin.Write(data); err != nil {
				return
			}
		}
		_ = stdin.Close()
	}(c.out, stdin)
	return nil
}

func (c *Core) read(cmd *exec.Cmd, stdout io.Reader) {
	reader := bufio.NewReaderSize(stdout, 1<<20)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 1 {
			var event Event
			if json.Unmarshal(line, &event) == nil && event.Type != "" {
				c.push(event)
			}
		}
		if err != nil {
			break
		}
	}
	_ = cmd.Wait()
	c.mu.Lock()
	if c.cmd == cmd {
		c.cmd, c.stdin = nil, nil
		if c.out != nil {
			close(c.out)
			c.out = nil
		}
	}
	c.mu.Unlock()
	c.push(Event{Type: "exit"})
}

func (c *Core) push(event Event) {
	c.mu.Lock()
	if event.Type == "ready" && c.readyAt.IsZero() {
		c.readyAt = time.Now()
	}
	c.queue = append(c.queue, event)
	notify := c.notify
	c.mu.Unlock()
	postMessage(notify, wmCoreEvent, 0, 0)
}

// Drain: arayüz iş parçacığında bekleyen olaylar.
func (c *Core) Drain() []Event {
	c.mu.Lock()
	defer c.mu.Unlock()
	events := c.queue
	c.queue = nil
	return events
}

// Send: tek satır JSON istek. Çekirdek kapandıysa yeniden başlatılır.
func (c *Core) Send(request map[string]string) {
	data, err := json.Marshal(request)
	if err != nil {
		return
	}
	c.mu.Lock()
	running := c.cmd != nil
	notify := c.notify
	c.mu.Unlock()
	if !running {
		if c.Start(notify) != nil {
			c.push(Event{Type: "fatal", Message: "Uygulamanın yardımcı dosyası (aiasor-core.exe) başlatılamadı. AI’a Sor’u yeniden kur."})
			return
		}
	}
	c.mu.Lock()
	out := c.out
	c.mu.Unlock()
	if out == nil {
		return
	}
	defer func() { _ = recover() }() // süreç tam bu sırada kapandıysa kanal kapanmış olabilir
	select {
	case out <- append(data, '\n'):
	default: // çekirdek takıldı: isteği düşür, arayüz donmasın
	}
}

// Stop: stdin kapanınca çekirdek oturumları kapatıp çıkar (en çok 3 sn beklenir).
func (c *Core) Stop() {
	c.mu.Lock()
	out := c.out
	c.out = nil
	c.mu.Unlock()
	if out == nil {
		return
	}
	close(out)
	for i := 0; i < 30; i++ {
		c.mu.Lock()
		gone := c.cmd == nil
		c.mu.Unlock()
		if gone {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (c *Core) Pid() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pid
}
