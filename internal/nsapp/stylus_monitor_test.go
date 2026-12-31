package nsapp

import (
	"math"
	"testing"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

func TestStylusSnapshotFromPointer(t *testing.T) {
	if got := stylusSnapshotFromPointer(nsgocore.PointerState{Pointer: nsgocore.PointerMouse, Pressure: 0.7}); got != (stylusSnapshot{}) {
		t.Fatalf("mouse = %+v, want zero snapshot", got)
	}
	if got := stylusSnapshotFromPointer(nsgocore.PointerState{Pointer: nsgocore.PointerPen, Pressure: 0.5, Eraser: true}); got != (stylusSnapshot{Pressure: 0.5, HasTablet: true, IsEraser: true}) {
		t.Fatalf("pen = %+v, want pressure=0.5 tablet=true eraser=true", got)
	}
	if got := stylusSnapshotFromPointer(nsgocore.PointerState{Pointer: nsgocore.PointerPen, Pressure: float32(math.NaN())}); got != (stylusSnapshot{Pressure: 0, HasTablet: true}) {
		t.Fatalf("NaN pen = %+v, want pressure=0 tablet=true", got)
	}
	if got := stylusSnapshotFromPointer(nsgocore.PointerState{Pointer: nsgocore.PointerPen, Pressure: 1.8}); got != (stylusSnapshot{Pressure: 1, HasTablet: true}) {
		t.Fatalf("over-range pen = %+v, want pressure=1 tablet=true", got)
	}
}
