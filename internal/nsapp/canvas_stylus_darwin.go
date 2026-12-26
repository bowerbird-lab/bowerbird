//go:build darwin && !ios

package nsapp

import (
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	nsEventMaskLeftMouseDown     uint64 = 1 << 1
	nsEventMaskLeftMouseUp       uint64 = 1 << 2
	nsEventMaskLeftMouseDragged  uint64 = 1 << 6
	nsEventMaskTabletPoint       uint64 = 1 << 23
	nsEventMaskTabletProximity   uint64 = 1 << 24
	nsEventTypeTabletPoint       uint64 = 23
	nsEventTypeTabletProximity   uint64 = 24
	nsEventSubtypeTabletPoint    int16  = 1
	nsEventSubtypeTabletProx     int16  = 2
	nsPointingDeviceTypeEraser   uint64 = 3
)

var (
	macStylusOnce          sync.Once
	macStylusDispatchAsync func(queue uintptr, ctx uintptr, fn uintptr)
	macStylusMainQueue     uintptr
	macStylusMainCallback  uintptr
	macStylusPoolPush      func() uintptr
	macStylusPoolPop       func(uintptr)
	macStylusMonitorObj    objc.ID
	macStylusBlock         objc.Block
	macStylusInProximity   bool
	macStylusIsEraser      bool
)

func ensureStylusMonitor() {
	macStylusOnce.Do(func() {
		sysLib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
		if err != nil {
			return
		}
		objcLib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
		if err != nil {
			return
		}
		if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_GLOBAL|purego.RTLD_LAZY); err != nil {
			return
		}
		purego.RegisterLibFunc(&macStylusDispatchAsync, sysLib, "dispatch_async_f")
		mainQ, err := purego.Dlsym(sysLib, "_dispatch_main_q")
		if err != nil {
			return
		}
		macStylusMainQueue = mainQ
		purego.RegisterLibFunc(&macStylusPoolPush, objcLib, "objc_autoreleasePoolPush")
		purego.RegisterLibFunc(&macStylusPoolPop, objcLib, "objc_autoreleasePoolPop")
		macStylusMainCallback = purego.NewCallback(func(uintptr) {
			installMacStylusMonitorOnMain()
		})
		macStylusDispatchAsync(macStylusMainQueue, 0, macStylusMainCallback)
	})
}

func installMacStylusMonitorOnMain() {
	if macStylusMonitorObj != 0 {
		return
	}
	pool := macStylusPoolPush()
	defer macStylusPoolPop(pool)

	cls := objc.GetClass("NSEvent")
	if cls == 0 {
		return
	}
	selType := objc.RegisterName("type")
	selSubtype := objc.RegisterName("subtype")
	selPressure := objc.RegisterName("pressure")
	selIsEntering := objc.RegisterName("isEnteringProximity")
	selDeviceType := objc.RegisterName("pointingDeviceType")

	mask := nsEventMaskLeftMouseDown |
		nsEventMaskLeftMouseUp |
		nsEventMaskLeftMouseDragged |
		nsEventMaskTabletPoint |
		nsEventMaskTabletProximity

	macStylusBlock = objc.NewBlock(func(_ objc.Block, event objc.ID) objc.ID {
		if event == 0 {
			return event
		}
		evType := objc.Send[uint64](event, selType)
		if evType == nsEventTypeTabletProximity {
			entering := objc.Send[bool](event, selIsEntering)
			macStylusInProximity = entering
			if entering {
				devType := objc.Send[uint64](event, selDeviceType)
				macStylusIsEraser = devType == nsPointingDeviceTypeEraser
			} else {
				macStylusIsEraser = false
			}
			recordStylusSample(0, macStylusInProximity, macStylusIsEraser)
			return event
		}
		if evType == nsEventTypeTabletPoint {
			p := float64(objc.Send[float32](event, selPressure))
			macStylusInProximity = true
			recordStylusSample(p, true, macStylusIsEraser)
			return event
		}
		subtype := objc.Send[int16](event, selSubtype)
		if subtype == nsEventSubtypeTabletProx {
			entering := objc.Send[bool](event, selIsEntering)
			macStylusInProximity = entering
			if entering {
				devType := objc.Send[uint64](event, selDeviceType)
				macStylusIsEraser = devType == nsPointingDeviceTypeEraser
			} else {
				macStylusIsEraser = false
			}
			return event
		}
		p := float64(objc.Send[float32](event, selPressure))
		isTablet := subtype == nsEventSubtypeTabletPoint || macStylusInProximity
		if isTablet {
			recordStylusSample(p, true, macStylusIsEraser)
		} else {
			recordStylusSample(0, false, false)
		}
		return event
	})

	selAdd := objc.RegisterName("addLocalMonitorForEventsMatchingMask:handler:")
	macStylusMonitorObj = objc.ID(cls).Send(selAdd, mask, macStylusBlock)
}
