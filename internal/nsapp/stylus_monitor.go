package nsapp

import (
	"math"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

type stylusSnapshot struct {
	Pressure  float64
	HasTablet bool
	IsEraser  bool
}

func stylusSnapshotFromPointer(ps nsgocore.PointerState) stylusSnapshot {
	if ps.Pointer != nsgocore.PointerPen {
		return stylusSnapshot{}
	}
	p := float64(ps.Pressure)
	if math.IsNaN(p) || math.IsInf(p, 0) || p < 0 {
		p = 0
	} else if p > 1 {
		p = 1
	}
	return stylusSnapshot{
		Pressure:  p,
		HasTablet: true,
		IsEraser:  ps.Eraser,
	}
}
