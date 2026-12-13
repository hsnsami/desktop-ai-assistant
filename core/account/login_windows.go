package account

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

const (
	createNewConsole       = 0x00000010
	createBreakawayFromJob = 0x01000000
)

// openWindow: betiği yeni, görünür bir PowerShell konsolunda açar. Pencere, AI’a Sor kapansa da açık
// kalsın diye arayüzün iş nesnesinden ayrılmayı dener; izin yoksa normal açılır.
func openWindow(script string) error {
	shell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	if _, err := os.Stat(shell); err != nil {
		shell = "powershell.exe"
	}
	for _, flags := range []uint32{createNewConsole | createBreakawayFromJob, createNewConsole} {
		command := exec.Command(shell, "-NoLogo", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", script)
		command.Dir = os.Getenv("USERPROFILE")
		command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags}
		if err := command.Start(); err == nil {
			go func() { _ = command.Wait() }()
			return nil
		}
	}
	return errors.New("PowerShell açılamadı.")
}
