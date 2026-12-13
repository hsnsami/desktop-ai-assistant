package provider

import (
	"os"
	"os/exec"
	"syscall"
	"unsafe"
)

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procCreateJobObjectW   = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJob  = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJob = kernel32.NewProc("AssignProcessToJobObject")
	procOpenProcess        = kernel32.NewProc("OpenProcess")
)

const createNoWindow = 0x08000000

// Prepare: alt süreç konsol penceresi açmasın (arayüz çekirdeği zaten pencere olmadan başlatır).
func Prepare(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// terminate: Windows'ta yumuşak sonlandırma yok; doğrudan kapatılır.
func terminate(process *os.Process) { _ = process.Kill() }

// jobLimits: JOBOBJECT_EXTENDED_LIMIT_INFORMATION (yalnızca LimitFlags kullanılır).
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

// adopt: süreci "kapanınca hepsini öldür" işine (job object) koyar. Sağlayıcı aracının kendi açtığı
// alt süreçler de işe girer; release ile hepsi birlikte kapanır (Windows'ta süreç ağacı sinyalle kapanmaz).
func adopt(pid int) uintptr {
	job, _, _ := procCreateJobObjectW.Call(0, 0)
	if job == 0 {
		return 0
	}
	var limits jobLimits
	limits.LimitFlags = 0x2000 // JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	procSetInformationJob.Call(job, 9, uintptr(unsafe.Pointer(&limits)), unsafe.Sizeof(limits))
	handle, _, _ := procOpenProcess.Call(0x0100|0x0001 /*SET_QUOTA|TERMINATE*/, 0, uintptr(pid))
	if handle == 0 {
		syscall.CloseHandle(syscall.Handle(job))
		return 0
	}
	ok, _, _ := procAssignProcessToJob.Call(job, handle)
	syscall.CloseHandle(syscall.Handle(handle))
	if ok == 0 {
		syscall.CloseHandle(syscall.Handle(job))
		return 0
	}
	return job
}

func release(job uintptr) {
	if job != 0 {
		syscall.CloseHandle(syscall.Handle(job))
	}
}
