// Package drag provides cross-platform native OS file drag-out and file
// clipboard operations without requiring cgo on Linux, macOS, or Windows.
package drag

import (
	"os"
	"path/filepath"
	"sync"
)

// Options configures a native OS file drag session.
type Options struct {
	// PreviewPNG is an optional PNG-encoded drag preview image.
	PreviewPNG []byte
	// HotspotX and HotspotY specify the cursor hotspot inside PreviewPNG in
	// logical pixels.
	HotspotX, HotspotY float64
	// OnEnd is invoked when the drag session finishes, cancels, or fails to
	// start.
	OnEnd func()
}

var (
	tracerMu sync.RWMutex
	tracerFn func(phase, detail string)
)

// SetTracer registers an optional diagnostic trace callback (phase, detail).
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

// ValidatePaths filters paths to existing regular (non-directory) files,
// returning their cleaned paths.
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
