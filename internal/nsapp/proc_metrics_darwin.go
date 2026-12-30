//go:build darwin && !ios

package nsapp

import (
	"encoding/binary"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// macOS Mach task_info ABI constants (mach/task_info.h):
// TASK_VM_INFO (22, count=93): resident_size at +16, phys_footprint at +144.
// MACH_TASK_BASIC_INFO (20, count=12): resident_size at +8, resident_size_max at +16.
const (
	darwinTaskVMInfo             = 22
	darwinTaskVMInfoCount        = 93
	darwinTaskVMResidentOffset   = 16
	darwinTaskVMFootprintOffset  = 144
	darwinMachTaskBasicInfo      = 20
	darwinMachTaskBasicInfoCount = 12
	darwinBasicResidentOffset    = 8
	darwinBasicResidentMaxOffset = 16
)

var (
	darwinMetricsOnce sync.Once
	darwinTaskSelf    func() uint32
	darwinTaskInfo    func(task uint32, flavor uint32, info unsafe.Pointer, count *uint32) int32
)

func initDarwinMetrics() {
	darwinMetricsOnce.Do(func() {
		lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		purego.RegisterLibFunc(&darwinTaskSelf, lib, "task_self_trap")
		purego.RegisterLibFunc(&darwinTaskInfo, lib, "task_info")
	})
}

func readProcessMemory() (rssBytes, hwmBytes uint64) {
	initDarwinMetrics()
	if darwinTaskSelf == nil || darwinTaskInfo == nil {
		return 0, 0
	}
	task := darwinTaskSelf()
	if task == 0 {
		return 0, 0
	}

	var vmBuf [darwinTaskVMInfoCount * 4]byte
	vmCount := uint32(darwinTaskVMInfoCount)
	if darwinTaskInfo(task, darwinTaskVMInfo, unsafe.Pointer(&vmBuf[0]), &vmCount) == 0 {
		footprint := binary.LittleEndian.Uint64(vmBuf[darwinTaskVMFootprintOffset : darwinTaskVMFootprintOffset+8])
		resident := binary.LittleEndian.Uint64(vmBuf[darwinTaskVMResidentOffset : darwinTaskVMResidentOffset+8])
		if footprint > 0 {
			rssBytes = footprint
		} else {
			rssBytes = resident
		}
	}

	var basicBuf [darwinMachTaskBasicInfoCount * 4]byte
	basicCount := uint32(darwinMachTaskBasicInfoCount)
	if darwinTaskInfo(task, darwinMachTaskBasicInfo, unsafe.Pointer(&basicBuf[0]), &basicCount) == 0 {
		resident := binary.LittleEndian.Uint64(basicBuf[darwinBasicResidentOffset : darwinBasicResidentOffset+8])
		residentMax := binary.LittleEndian.Uint64(basicBuf[darwinBasicResidentMaxOffset : darwinBasicResidentMaxOffset+8])
		if rssBytes == 0 {
			rssBytes = resident
		}
		hwmBytes = max(residentMax, rssBytes)
	} else {
		hwmBytes = rssBytes
	}
	return rssBytes, hwmBytes
}

type darwinCPUState struct {
	mu       sync.Mutex
	lastCPU  time.Duration
	lastAt   time.Time
	lastPct  float64
}

var procDarwinCPU darwinCPUState

func readProcessCPUPercent() float64 {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return 0
	}
	cpuDur := time.Duration(ru.Utime.Sec+ru.Stime.Sec)*time.Second +
		time.Duration(ru.Utime.Usec+ru.Stime.Usec)*time.Microsecond
	now := time.Now()

	procDarwinCPU.mu.Lock()
	defer procDarwinCPU.mu.Unlock()
	if procDarwinCPU.lastAt.IsZero() {
		procDarwinCPU.lastCPU = cpuDur
		procDarwinCPU.lastAt = now
		return 0
	}
	dt := now.Sub(procDarwinCPU.lastAt)
	if dt < 250*time.Millisecond {
		return procDarwinCPU.lastPct
	}
	deltaCPU := cpuDur - procDarwinCPU.lastCPU
	if deltaCPU < 0 {
		deltaCPU = 0
	}
	cpus := float64(max(1, runtime.NumCPU()))
	pct := (deltaCPU.Seconds() / dt.Seconds()) / cpus * 100.0
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	procDarwinCPU.lastCPU = cpuDur
	procDarwinCPU.lastAt = now
	procDarwinCPU.lastPct = pct
	return pct
}
