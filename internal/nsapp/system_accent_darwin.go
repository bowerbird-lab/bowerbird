//go:build darwin && !ios

package nsapp

import (
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	nsgocore "github.com/nsgo-dev/nsgo/core"
)

const macAccentUTF8Encoding uint = 4

var (
	macAccentInitOnce sync.Once
	macAccentReady    bool

	macAccentPoolPush func() uintptr
	macAccentPoolPop  func(uintptr)

	macAccentClsNSUserDefaults objc.Class
	macAccentClsNSString       objc.Class
	macAccentClsNSColor        objc.Class
	macAccentClsNSColorSpace   objc.Class

	macAccentSelStandardUserDefaults objc.SEL
	macAccentSelObjectForKey         objc.SEL
	macAccentSelAlloc                objc.SEL
	macAccentSelInitWithBytesLenEnc  objc.SEL
	macAccentSelAutorelease          objc.SEL
	macAccentSelControlAccentColor   objc.SEL
	macAccentSelSRGBColorSpace       objc.SEL
	macAccentSelColorUsingColorSpace objc.SEL
	macAccentSelRedComponent         objc.SEL
	macAccentSelGreenComponent       objc.SEL
	macAccentSelBlueComponent        objc.SEL
	macAccentSelRespondsToSelector   objc.SEL
	macAccentSelIntegerValue         objc.SEL
)

func initMacAccentRuntime() bool {
	macAccentInitOnce.Do(func() {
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

		purego.RegisterLibFunc(&macAccentPoolPush, objcLib, "objc_autoreleasePoolPush")
		purego.RegisterLibFunc(&macAccentPoolPop, objcLib, "objc_autoreleasePoolPop")

		macAccentClsNSUserDefaults = objc.GetClass("NSUserDefaults")
		macAccentClsNSString = objc.GetClass("NSString")
		macAccentClsNSColor = objc.GetClass("NSColor")
		macAccentClsNSColorSpace = objc.GetClass("NSColorSpace")
		if macAccentClsNSUserDefaults == 0 || macAccentClsNSString == 0 || macAccentClsNSColor == 0 || macAccentClsNSColorSpace == 0 {
			return
		}

		macAccentSelStandardUserDefaults = objc.RegisterName("standardUserDefaults")
		macAccentSelObjectForKey = objc.RegisterName("objectForKey:")
		macAccentSelAlloc = objc.RegisterName("alloc")
		macAccentSelInitWithBytesLenEnc = objc.RegisterName("initWithBytes:length:encoding:")
		macAccentSelAutorelease = objc.RegisterName("autorelease")
		macAccentSelControlAccentColor = objc.RegisterName("controlAccentColor")
		macAccentSelSRGBColorSpace = objc.RegisterName("sRGBColorSpace")
		macAccentSelColorUsingColorSpace = objc.RegisterName("colorUsingColorSpace:")
		macAccentSelRedComponent = objc.RegisterName("redComponent")
		macAccentSelGreenComponent = objc.RegisterName("greenComponent")
		macAccentSelBlueComponent = objc.RegisterName("blueComponent")
		macAccentSelRespondsToSelector = objc.RegisterName("respondsToSelector:")
		macAccentSelIntegerValue = objc.RegisterName("integerValue")
		macAccentReady = true
	})
	return macAccentReady
}

func macAccentNSString(s string) objc.ID {
	raw := objc.ID(macAccentClsNSString).Send(macAccentSelAlloc)
	if raw == 0 {
		return 0
	}
	var ptr uintptr
	if len(s) > 0 {
		ptr = uintptr(unsafe.Pointer(unsafe.StringData(s)))
	}
	ns := raw.Send(macAccentSelInitWithBytesLenEnc, ptr, uintptr(len(s)), macAccentUTF8Encoding)
	runtime.KeepAlive(s)
	if ns == 0 {
		return 0
	}
	return ns.Send(macAccentSelAutorelease)
}

func platformSystemAccent() nsgocore.Color {
	if !initMacAccentRuntime() {
		return 0
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := macAccentPoolPush()
	defer macAccentPoolPop(pool)

	defaults := objc.ID(macAccentClsNSUserDefaults).Send(macAccentSelStandardUserDefaults)
	if defaults == 0 {
		return 0
	}
	// macOS leaves AppleAccentColor unset for Multicolor; returning 0 avoids feeding NSApplication._setAccentColor: back in.
	key := macAccentNSString("AppleAccentColor")
	if key == 0 {
		return 0
	}
	val := defaults.Send(macAccentSelObjectForKey, key)
	if val == 0 {
		return 0
	}

	if objc.Send[bool](objc.ID(macAccentClsNSColor), macAccentSelRespondsToSelector, macAccentSelControlAccentColor) {
		accent := objc.ID(macAccentClsNSColor).Send(macAccentSelControlAccentColor)
		if accent != 0 {
			srgb := objc.ID(macAccentClsNSColorSpace).Send(macAccentSelSRGBColorSpace)
			if srgb != 0 {
				converted := accent.Send(macAccentSelColorUsingColorSpace, srgb)
				if converted != 0 {
					r := objc.Send[float64](converted, macAccentSelRedComponent)
					g := objc.Send[float64](converted, macAccentSelGreenComponent)
					b := objc.Send[float64](converted, macAccentSelBlueComponent)
					if c := packAccentSRGB(r, g, b); c != 0 {
						return c
					}
				}
			}
		}
	}

	if objc.Send[bool](val, macAccentSelRespondsToSelector, macAccentSelIntegerValue) {
		code := objc.Send[int64](val, macAccentSelIntegerValue)
		return macOSAccentColorForCode(int(code))
	}
	return 0
}
