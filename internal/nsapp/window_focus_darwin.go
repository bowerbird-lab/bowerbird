//go:build darwin && !ios

package nsapp

import (
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/desktop"
)

var (
	macWinFocusInitOnce sync.Once
	macWinFocusReady    bool

	macWinFocusMainMu    sync.Mutex
	macWinFocusMainQueue []func()

	macWinFocusDispatchAsyncF func(queue, context, work uintptr)
	macWinFocusMainQ          uintptr
	macWinFocusMainWork       uintptr
	macWinFocusPoolPush       func() uintptr
	macWinFocusPoolPop        func(uintptr)

	wfClsNSApplication objc.Class

	wfSelSharedApplication         objc.SEL
	wfSelWindows                   objc.SEL
	wfSelContainsObject            objc.SEL
	wfSelUnhide                    objc.SEL
	wfSelRespondsToSelector        objc.SEL
	wfSelActivateIgnoringOtherApps objc.SEL
	wfSelActivate                  objc.SEL
	wfSelIsMiniaturized            objc.SEL
	wfSelDeminiaturize             objc.SEL
	wfSelMakeKeyAndOrderFront      objc.SEL
)

func initMacWinFocusRuntime() bool {
	macWinFocusInitOnce.Do(func() {
		sysLib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
		if err != nil {
			return
		}
		objcLib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
		if err != nil {
			return
		}
		if _, err := purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", purego.RTLD_GLOBAL|purego.RTLD_LAZY); err != nil {
			return
		}
		if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_GLOBAL|purego.RTLD_LAZY); err != nil {
			return
		}

		purego.RegisterLibFunc(&macWinFocusDispatchAsyncF, sysLib, "dispatch_async_f")
		mainQ, err := purego.Dlsym(sysLib, "_dispatch_main_q")
		if err != nil {
			return
		}
		macWinFocusMainQ = mainQ
		macWinFocusMainWork = purego.NewCallback(func(uintptr) { runMacWinFocusMainQueue() })

		purego.RegisterLibFunc(&macWinFocusPoolPush, objcLib, "objc_autoreleasePoolPush")
		purego.RegisterLibFunc(&macWinFocusPoolPop, objcLib, "objc_autoreleasePoolPop")

		wfClsNSApplication = objc.GetClass("NSApplication")
		if wfClsNSApplication == 0 {
			return
		}

		wfSelSharedApplication = objc.RegisterName("sharedApplication")
		wfSelWindows = objc.RegisterName("windows")
		wfSelContainsObject = objc.RegisterName("containsObject:")
		wfSelUnhide = objc.RegisterName("unhide:")
		wfSelRespondsToSelector = objc.RegisterName("respondsToSelector:")
		wfSelActivateIgnoringOtherApps = objc.RegisterName("activateIgnoringOtherApps:")
		wfSelActivate = objc.RegisterName("activate")
		wfSelIsMiniaturized = objc.RegisterName("isMiniaturized")
		wfSelDeminiaturize = objc.RegisterName("deminiaturize:")
		wfSelMakeKeyAndOrderFront = objc.RegisterName("makeKeyAndOrderFront:")

		macWinFocusReady = true
	})
	return macWinFocusReady
}

func runMacWinFocusMainQueue() {
	for {
		macWinFocusMainMu.Lock()
		if len(macWinFocusMainQueue) == 0 {
			macWinFocusMainMu.Unlock()
			return
		}
		fn := macWinFocusMainQueue[0]
		macWinFocusMainQueue = macWinFocusMainQueue[1:]
		macWinFocusMainMu.Unlock()
		if fn != nil {
			pool := macWinFocusPoolPush()
			fn()
			macWinFocusPoolPop(pool)
		}
	}
}

// nsgo runs WindowOrderFront inside an open CATransaction with disabled actions, so deminiaturize: must run on a separate main-queue turn to avoid warping an uncommitted layer.
func deminiaturizeMacWindow(winPtr uintptr) bool {
	if winPtr == 0 || !initMacWinFocusRuntime() {
		return false
	}
	macWinFocusMainMu.Lock()
	macWinFocusMainQueue = append(macWinFocusMainQueue, func() {
		app := objc.ID(wfClsNSApplication).Send(wfSelSharedApplication)
		if app == 0 {
			return
		}
		win := objc.ID(winPtr)
		windows := app.Send(wfSelWindows)
		if windows == 0 || !objc.Send[bool](windows, wfSelContainsObject, win) {
			return
		}
		app.Send(wfSelUnhide, objc.ID(0))
		if objc.Send[bool](app, wfSelRespondsToSelector, wfSelActivateIgnoringOtherApps) {
			app.Send(wfSelActivateIgnoringOtherApps, true)
		} else {
			app.Send(wfSelActivate)
		}
		if objc.Send[bool](win, wfSelIsMiniaturized) {
			win.Send(wfSelDeminiaturize, objc.ID(0))
		} else {
			win.Send(wfSelMakeKeyAndOrderFront, objc.ID(0))
		}
	})
	macWinFocusMainMu.Unlock()
	macWinFocusDispatchAsyncF(macWinFocusMainQ, 0, macWinFocusMainWork)
	return true
}

func isWindowMinimized(w *desktop.Window) bool {
	return w != nil && !w.Closed() && w.Scope() != nil && desktop.Minimized(w.Scope())
}

func focusDesktopWindow(w *desktop.Window) {
	if w == nil || w.Closed() {
		return
	}
	if isWindowMinimized(w) {
		if nh, ok := w.NativeHandle(); ok && nh.Kind == desktop.NativeHandleAppKit && nh.Object != 0 {
			if deminiaturizeMacWindow(uintptr(nh.Object)) {
				return
			}
		}
	}
	w.Focus()
}
