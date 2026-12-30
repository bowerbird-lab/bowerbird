//go:build !linux

package nsapp

func readProcessMemory() (rssBytes, hwmBytes uint64) {
	return 0, 0
}

func readProcessCPUPercent() float64 {
	return 0
}
