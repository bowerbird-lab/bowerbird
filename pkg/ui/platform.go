package ui

import (
	"runtime"
	"sync/atomic"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

const (
	MobileTouchTarget       nsgocore.Points = 44
	MobileButtonMinHeight   nsgocore.Points = 44
	MobileSmallButtonHeight nsgocore.Points = 36
	MobileIconButtonMinSize nsgocore.Points = 40
	MobileRowMinHeight      nsgocore.Points = 44
	MobileInputMinHeight    nsgocore.Points = 44
	MobileSelectMinHeight   nsgocore.Points = 40
	MobileSegmentedSize     nsgocore.Points = 36
	MobileChipMinHeight     nsgocore.Points = 34
	MobileSwatchSize        nsgocore.Points = 28
	MobileSliderMinHeight   nsgocore.Points = 36
)

var mobileOverride atomic.Int32

func SetMobileOverrideForTest(mobile bool) func() {
	val := int32(2)
	if mobile {
		val = 1
	}
	prev := mobileOverride.Swap(val)
	return func() {
		mobileOverride.Store(prev)
	}
}

func IsMobile() bool {
	switch mobileOverride.Load() {
	case 1:
		return true
	case 2:
		return false
	default:
		return runtime.GOOS == "android" || runtime.GOOS == "ios"
	}
}

func IsMobileScope(cx *nsgocore.Scope) bool {
	if ov := mobileOverride.Load(); ov != 0 {
		return ov == 1
	}
	if IsMobile() {
		return true
	}
	if cx == nil {
		return false
	}
	os := cx.Env().OS()
	return os == nsgocore.OSAndroid || os == nsgocore.OSIOS
}

func AdaptivePoints(cx *nsgocore.Scope, desktop, mobile nsgocore.Points) nsgocore.Points {
	if IsMobileScope(cx) {
		return mobile
	}
	return desktop
}

func MinPoints(v, floor nsgocore.Points) nsgocore.Points {
	if v < floor {
		return floor
	}
	return v
}
