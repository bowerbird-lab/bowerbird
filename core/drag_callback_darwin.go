//go:build darwin && !ios && cgo

package core

import "C"
import "sync"

var (
	nativeDragEndMu sync.Mutex
	nativeDragEndFn func()
)

func setActiveDragEndCallback(fn func()) {
	nativeDragEndMu.Lock()
	nativeDragEndFn = fn
	nativeDragEndMu.Unlock()
}

//export bowerbirdOnNativeDragEnded
func bowerbirdOnNativeDragEnded() {
	nativeDragEndMu.Lock()
	fn := nativeDragEndFn
	nativeDragEndFn = nil
	nativeDragEndMu.Unlock()
	if fn != nil {
		fn()
	}
}
