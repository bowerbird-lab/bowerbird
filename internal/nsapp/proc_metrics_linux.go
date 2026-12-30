//go:build linux

package nsapp

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type cpuSampleState struct {
	mu       sync.Mutex
	lastTick uint64
	lastAt   time.Time
	lastPct  float64
}

var procCPUState cpuSampleState

func readProcessMemory() (rssBytes, hwmBytes uint64) {
	data, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0, 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			rssBytes = parseProcKB(line)
		} else if strings.HasPrefix(line, "VmHWM:") {
			hwmBytes = parseProcKB(line)
		}
	}
	return rssBytes, hwmBytes
}

func parseProcKB(line string) uint64 {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return 0
	}
	v, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		return 0
	}
	return v * 1024
}

func readProcessCPUPercent() float64 {
	data, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		return 0
	}
	s := string(data)
	end := strings.LastIndexByte(s, ')')
	if end < 0 || end+2 >= len(s) {
		return 0
	}
	fields := strings.Fields(s[end+2:])
	if len(fields) < 13 {
		return 0
	}
	utime, err1 := strconv.ParseUint(fields[11], 10, 64)
	stime, err2 := strconv.ParseUint(fields[12], 10, 64)
	if err1 != nil || err2 != nil {
		return 0
	}
	totalTicks := utime + stime
	now := time.Now()

	procCPUState.mu.Lock()
	defer procCPUState.mu.Unlock()
	if procCPUState.lastAt.IsZero() {
		procCPUState.lastTick = totalTicks
		procCPUState.lastAt = now
		return 0
	}
	dt := now.Sub(procCPUState.lastAt).Seconds()
	if dt < 0.25 {
		return procCPUState.lastPct
	}
	tickDelta := float64(0)
	if totalTicks >= procCPUState.lastTick {
		tickDelta = float64(totalTicks - procCPUState.lastTick)
	}
	const hz = 100.0
	cpus := float64(runtime.NumCPU())
	if cpus < 1 {
		cpus = 1
	}
	pct := (tickDelta / hz) / dt / cpus * 100.0
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	procCPUState.lastTick = totalTicks
	procCPUState.lastAt = now
	procCPUState.lastPct = pct
	return pct
}
