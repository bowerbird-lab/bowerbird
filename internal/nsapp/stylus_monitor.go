package nsapp

import (
	"math"
	"sync/atomic"
	"time"
)

type stylusSnapshot struct {
	Pressure  float64
	HasTablet bool
	IsEraser  bool
	UpdatedAt int64
}

var (
	stylusPressureBits atomic.Uint64
	stylusFlags        atomic.Uint32
	stylusUpdatedNs    atomic.Int64
)

const (
	stylusFlagTablet uint32 = 1 << 0
	stylusFlagEraser uint32 = 1 << 1
)

func recordStylusSample(pressure float64, hasTablet, isEraser bool) {
	if math.IsNaN(pressure) || math.IsInf(pressure, 0) {
		pressure = 0
	}
	if pressure < 0 {
		pressure = 0
	} else if pressure > 1 {
		pressure = 1
	}
	var flags uint32
	if hasTablet {
		flags |= stylusFlagTablet
	}
	if isEraser {
		flags |= stylusFlagEraser
	}
	stylusPressureBits.Store(math.Float64bits(pressure))
	stylusFlags.Store(flags)
	stylusUpdatedNs.Store(time.Now().UnixNano())
}

func currentStylusSnapshot() stylusSnapshot {
	updated := stylusUpdatedNs.Load()
	if updated == 0 {
		return stylusSnapshot{}
	}
	flags := stylusFlags.Load()
	hasTablet := flags&stylusFlagTablet != 0
	if hasTablet && time.Now().UnixNano()-updated > int64(2*time.Second) {
		hasTablet = false
	}
	return stylusSnapshot{
		Pressure:  math.Float64frombits(stylusPressureBits.Load()),
		HasTablet: hasTablet,
		IsEraser:  hasTablet && flags&stylusFlagEraser != 0,
		UpdatedAt: updated,
	}
}
