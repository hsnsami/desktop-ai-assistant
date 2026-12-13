//go:build !windows

package account

import (
	"errors"
	"os/exec"
)

// openWindow: betiği görünür bir Terminal penceresinde açar.
func openWindow(script string) error {
	if err := exec.Command("/usr/bin/open", "-a", "Terminal", script).Run(); err != nil {
		return errors.New("Terminal açılamadı.")
	}
	return nil
}
