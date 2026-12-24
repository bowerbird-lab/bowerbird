//go:build darwin && !ios && cgo

package drag

/*
#include <stdlib.h>
*/
import "C"
import (
	"sync"
	"unsafe"
)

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

//export bowerbirdTakePendingOutboundPaths
func bowerbirdTakePendingOutboundPaths(outPaths ***C.char) C.int {
	paths := TakePendingOutboundFiles()
	if len(paths) == 0 {
		if outPaths != nil {
			*outPaths = nil
		}
		return 0
	}
	arr := C.malloc(C.size_t(len(paths)) * C.size_t(unsafe.Sizeof((*C.char)(nil))))
	if arr == nil {
		if outPaths != nil {
			*outPaths = nil
		}
		return 0
	}
	slice := (*[1 << 20]*C.char)(arr)[:len(paths):len(paths)]
	for i, p := range paths {
		slice[i] = C.CString(p)
	}
	if outPaths != nil {
		*outPaths = (**C.char)(arr)
	}
	return C.int(len(paths))
}
