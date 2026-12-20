package drag

import (
	"os"
	"path/filepath"
	"sync"
)

type Options struct {
	PreviewPNG         []byte
	HotspotX, HotspotY float64
	OnEnd              func()
}

var (
	tracerMu sync.RWMutex
	tracerFn func(phase, detail string)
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

func callOnEnd(fn func()) {
	if fn != nil {
		fn()
	}
}
