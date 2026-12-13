//go:build !windows

package provider

import (
	"os"
	"os/exec"
	"syscall"
)

// Prepare: Windows'ta konsol penceresini gizler; burada bir şey yapmaz.
func Prepare(*exec.Cmd) {}

// terminate: SIGTERM (Python Popen.terminate).
func terminate(process *os.Process) { _ = process.Signal(syscall.SIGTERM) }

func adopt(int) uintptr { return 0 }

func release(uintptr) {}
