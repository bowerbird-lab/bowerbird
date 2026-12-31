package drag

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type Options struct {
	PreviewPNG         []byte
	HotspotX, HotspotY float64
	ValueMIME          string
	ValueData          []byte
	OnEnd              func()
}

var (
	tracerMu sync.RWMutex
	tracerFn func(phase, detail string)

	pendingOutboundMu    sync.Mutex
	pendingOutboundPaths []string
)

func SetTracer(fn func(phase, detail string)) {
	tracerMu.Lock()
	tracerFn = fn
	tracerMu.Unlock()
}

func trace(phase, detail string) {
	tracerMu.RLock()
	fn := tracerFn
	tracerMu.RUnlock()
	if fn != nil {
		fn(phase, detail)
	}
}

func ValidatePaths(paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, raw := range paths {
		if raw == "" {
			continue
		}
		clean := filepath.Clean(raw)
		info, err := os.Stat(clean)
		if err != nil || info.IsDir() {
			continue
		}
		if abs, err := filepath.Abs(clean); err == nil {
			clean = abs
		}
		out = append(out, clean)
	}
	return out
}

func ValidateExistingPaths(paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	out := make([]string, 0, len(paths))
	seen := make(map[string]bool, len(paths))
	for _, raw := range paths {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		clean := filepath.Clean(trimmed)
		if abs, err := filepath.Abs(clean); err == nil {
			clean = abs
		}
		if seen[clean] {
			continue
		}
		if _, err := os.Stat(clean); err != nil {
			continue
		}
		seen[clean] = true
		out = append(out, clean)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func SetPendingOutboundFiles(paths []string) {
	valid := ValidateExistingPaths(paths)
	pendingOutboundMu.Lock()
	pendingOutboundPaths = valid
	pendingOutboundMu.Unlock()
}

func TakePendingOutboundFiles() []string {
	pendingOutboundMu.Lock()
	out := pendingOutboundPaths
	pendingOutboundPaths = nil
	pendingOutboundMu.Unlock()
	return out
}

func ClearPendingOutboundFiles() {
	pendingOutboundMu.Lock()
	pendingOutboundPaths = nil
	pendingOutboundMu.Unlock()
}

func callOnEnd(fn func()) {
	if fn != nil {
		fn()
	}
}
