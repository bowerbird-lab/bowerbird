package gallery

import (
	"container/list"
	"math"
	"strings"
	"sync"
	"time"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

const (
	scrollIdle = 0
	scrollSlow = 1
	scrollFast = 2
	scrollJump = 3

	scrollFastEnterSpeed = 2400.0
	scrollFastExitSpeed  = 1100.0
	scrollFastSpikeSpeed = 4200.0
	scrollFastConfirmDur = 48 * time.Millisecond
	scrollFastConfirmCnt = 3
	scrollFastSpikeCnt   = 2
	scrollJumpMinPx      = 600.0
	scrollJumpVpFrac     = 0.90
	scrollJumpAPIFrac    = 0.85
	scrollSettleDelay    = 100 * time.Millisecond
	scrollSpeedEMARate       = 18.0
	scrollLoadedCacheCap     = 4096
	dominantPlaceholderAlpha = 0.5
)

type scrollMotion struct {
	mu            sync.Mutex
	state         int
	throttled     bool
	scrubbing     bool
	smoothedSpeed float64
	fastAccum     time.Duration
	fastSamples   int
	spikeSamples  int
	settleGen     uint64
	settleTimer   *time.Timer
	settleArmed   bool
	lastUpdateAt  time.Time
	viewGen       uint64
	postUI        func(func())
	onSettle      func(gen uint64)
	disposed      bool
}

func newScrollMotion(postUI func(func()), onSettle func(gen uint64)) *scrollMotion {
	if postUI == nil {
		postUI = func(fn func()) {
			if fn != nil {
				fn()
			}
		}
	}
	return &scrollMotion{
		postUI:   postUI,
		onSettle: onSettle,
	}
}

func (m *scrollMotion) State() int {
	if m == nil {
		return scrollIdle
	}
	m.mu.Lock()
	st := m.state
	m.mu.Unlock()
	return st
}

func (m *scrollMotion) Throttled() bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	th := m.throttled
	m.mu.Unlock()
	return th
}

func (m *scrollMotion) ViewGen() uint64 {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	vg := m.viewGen
	m.mu.Unlock()
	return vg
}

func (m *scrollMotion) IsJumpDelta(deltaPx, vpH float64) bool {
	return deltaPx > max(vpH*scrollJumpVpFrac, scrollJumpMinPx)
}

func (m *scrollMotion) IsAPIJumpDelta(deltaPx, vpH float64) bool {
	return deltaPx > max(vpH*scrollJumpAPIFrac, scrollJumpMinPx*0.7)
}

func (m *scrollMotion) stopSettleLocked() {
	m.settleGen++
	m.settleArmed = false
	if m.settleTimer != nil {
		m.settleTimer.Stop()
		m.settleTimer = nil
	}
}

func (m *scrollMotion) armSettle() {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.armSettleLocked()
}

func (m *scrollMotion) armSettleLocked() {
	if m.disposed || m.scrubbing || m.settleArmed {
		return
	}
	m.rearmSettleLocked()
}

func (m *scrollMotion) rearmSettleLocked() {
	if m.disposed || m.scrubbing {
		return
	}
	m.stopSettleLocked()
	gen := m.settleGen
	postUI := m.postUI
	onSettle := m.onSettle
	m.settleArmed = true
	m.settleTimer = time.AfterFunc(scrollSettleDelay, func() {
		postUI(func() {
			if m.CompleteSettle(gen) && onSettle != nil {
				onSettle(gen)
			}
		})
	})
}

func (m *scrollMotion) CompleteSettle(gen uint64) bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.disposed || gen != m.settleGen || !m.throttled || m.scrubbing {
		return false
	}
	m.settleArmed = false
	m.settleTimer = nil
	m.throttled = false
	m.state = scrollIdle
	m.smoothedSpeed = 0
	m.fastAccum = 0
	m.fastSamples = 0
	m.spikeSamples = 0
	m.viewGen++
	return true
}

func (m *scrollMotion) ForceSettle() bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.throttled {
		return false
	}
	m.stopSettleLocked()
	m.throttled = false
	m.state = scrollIdle
	m.smoothedSpeed = 0
	m.fastAccum = 0
	m.fastSamples = 0
	m.spikeSamples = 0
	m.viewGen++
	return true
}

func (m *scrollMotion) NotifyJump(armSettle bool) bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.disposed {
		return false
	}
	was := m.throttled
	m.state = scrollJump
	m.throttled = true
	m.fastAccum = scrollFastConfirmDur
	m.fastSamples = scrollFastConfirmCnt
	m.viewGen++
	if !m.scrubbing && armSettle {
		m.rearmSettleLocked()
	} else {
		m.stopSettleLocked()
	}
	return !was
}

func (m *scrollMotion) SetScrubbing(active bool) (entered, armedSettle bool) {
	if m == nil {
		return false, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.disposed {
		return false, false
	}
	if active {
		m.scrubbing = true
		was := m.throttled
		m.state = scrollJump
		m.throttled = true
		m.fastAccum = scrollFastConfirmDur
		m.fastSamples = scrollFastConfirmCnt
		m.viewGen++
		m.stopSettleLocked()
		return !was, false
	}
	if !m.scrubbing {
		return false, false
	}
	m.scrubbing = false
	if m.throttled {
		m.rearmSettleLocked()
		return false, true
	}
	return false, false
}

func (m *scrollMotion) Observe(deltaPx, dtSec, vpH float64, now time.Time) (enteredThrottle bool) {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.disposed {
		return false
	}
	if dtSec <= 0 {
		if !m.lastUpdateAt.IsZero() && now.After(m.lastUpdateAt) {
			dtSec = now.Sub(m.lastUpdateAt).Seconds()
		} else {
			dtSec = 1.0 / 60.0
		}
	}
	if dtSec > 0.25 {
		m.smoothedSpeed = 0
		m.fastAccum = 0
		m.fastSamples = 0
		m.spikeSamples = 0
		dtSec = 1.0 / 60.0
	}
	m.lastUpdateAt = now

	speedDt := dtSec
	if speedDt < 1.0/120.0 {
		speedDt = 1.0 / 120.0
	} else if speedDt > 0.05 {
		speedDt = 0.05
	}

	instSpeed := 0.0
	if deltaPx > 0 {
		instSpeed = deltaPx / speedDt
	}

	if m.scrubbing {
		was := m.throttled
		m.state = scrollJump
		m.throttled = true
		m.stopSettleLocked()
		if instSpeed > m.smoothedSpeed {
			m.smoothedSpeed = instSpeed
		}
		if !was {
			m.viewGen++
			return true
		}
		return false
	}

	if m.IsJumpDelta(deltaPx, vpH) {
		was := m.throttled
		m.state = scrollJump
		m.throttled = true
		m.smoothedSpeed = max(m.smoothedSpeed, instSpeed)
		m.fastAccum = scrollFastConfirmDur
		m.fastSamples = scrollFastConfirmCnt
		m.viewGen++
		m.rearmSettleLocked()
		return !was
	}

	alpha := 1.0 - math.Exp(-scrollSpeedEMARate*speedDt)
	m.smoothedSpeed += (instSpeed - m.smoothedSpeed) * alpha
	if m.smoothedSpeed < 1.0 {
		m.smoothedSpeed = 0
	}

	if deltaPx <= 0.5 {
		m.fastAccum = 0
		m.fastSamples = 0
		m.spikeSamples = 0
		if m.throttled {
			m.armSettleLocked()
		} else {
			m.state = scrollIdle
		}
		return false
	}

	if m.throttled {
		if m.smoothedSpeed <= scrollFastExitSpeed {
			m.armSettleLocked()
		} else {
			m.state = scrollFast
			m.stopSettleLocked()
		}
		return false
	}

	if m.smoothedSpeed >= scrollFastEnterSpeed {
		m.fastAccum += time.Duration(speedDt * float64(time.Second))
		m.fastSamples++
	} else {
		m.fastAccum = 0
		m.fastSamples = 0
	}
	if instSpeed >= scrollFastSpikeSpeed {
		m.spikeSamples++
	} else {
		m.spikeSamples = 0
	}
	if (m.fastAccum >= scrollFastConfirmDur && m.fastSamples >= scrollFastConfirmCnt) || m.spikeSamples >= scrollFastSpikeCnt {
		m.state = scrollFast
		m.throttled = true
		m.viewGen++
		m.stopSettleLocked()
		return true
	}
	m.state = scrollSlow
	return false
}

func (m *scrollMotion) setPostUI(postUI func(func())) {
	if m == nil || postUI == nil {
		return
	}
	m.mu.Lock()
	m.postUI = postUI
	m.mu.Unlock()
}

func (m *scrollMotion) Dispose() {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.disposed = true
	m.stopSettleLocked()
	m.mu.Unlock()
}

type loadedPathLRU struct {
	cap   int
	order *list.List
	index map[string]*list.Element
}

func newLoadedPathLRU(capacity int) *loadedPathLRU {
	if capacity <= 0 {
		capacity = scrollLoadedCacheCap
	}
	return &loadedPathLRU{
		cap:   capacity,
		order: list.New(),
		index: make(map[string]*list.Element, min(capacity, 256)),
	}
}

func (c *loadedPathLRU) Has(path string) bool {
	if c == nil || path == "" {
		return false
	}
	el, ok := c.index[path]
	if !ok {
		return false
	}
	c.order.MoveToFront(el)
	return true
}

func (c *loadedPathLRU) Add(path string) {
	if c == nil || path == "" {
		return
	}
	if el, ok := c.index[path]; ok {
		c.order.MoveToFront(el)
		return
	}
	el := c.order.PushFront(path)
	c.index[path] = el
	for c.order.Len() > c.cap {
		back := c.order.Back()
		if back == nil {
			break
		}
		c.order.Remove(back)
		delete(c.index, back.Value.(string))
	}
}

func (c *loadedPathLRU) Clear() {
	if c == nil {
		return
	}
	c.order.Init()
	clear(c.index)
}

func hexNibble(b byte) (byte, bool) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', true
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, true
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, true
	default:
		return 0, false
	}
}

func parseHexColorRGB(raw string) (r, g, b float32, ok bool) {
	s := strings.TrimSpace(raw)
	if len(s) > 0 && s[0] == '#' {
		s = s[1:]
	}
	switch len(s) {
	case 3:
		rn, ok1 := hexNibble(s[0])
		gn, ok2 := hexNibble(s[1])
		bn, ok3 := hexNibble(s[2])
		if !ok1 || !ok2 || !ok3 {
			return 0, 0, 0, false
		}
		return float32(rn*17) / 255.0, float32(gn*17) / 255.0, float32(bn*17) / 255.0, true
	case 6:
		r1, ok1 := hexNibble(s[0])
		r2, ok2 := hexNibble(s[1])
		g1, ok3 := hexNibble(s[2])
		g2, ok4 := hexNibble(s[3])
		b1, ok5 := hexNibble(s[4])
		b2, ok6 := hexNibble(s[5])
		if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 {
			return 0, 0, 0, false
		}
		return float32(r1<<4|r2) / 255.0, float32(g1<<4|g2) / 255.0, float32(b1<<4|b2) / 255.0, true
	default:
		return 0, 0, 0, false
	}
}

func parseDominantColor(raw string) (nsgocore.Color, bool) {
	r, g, b, ok := parseHexColorRGB(raw)
	if !ok {
		return 0, false
	}
	hex := (uint32(math.Round(float64(r)*255)) << 16) |
		(uint32(math.Round(float64(g)*255)) << 8) |
		uint32(math.Round(float64(b)*255))
	return nsgocore.RGB(hex), true
}

func blendRGB(fgR, fgG, fgB, bgR, bgG, bgB, alpha float32) (r, g, b float32) {
	inv := 1.0 - alpha
	return fgR*alpha + bgR*inv, fgG*alpha + bgG*inv, fgB*alpha + bgB*inv
}

func blendColor(fg, bg nsgocore.Color, alpha float32) nsgocore.Color {
	fr, fgC, fb := colorRGBFloat(fg)
	br, bgC, bb := colorRGBFloat(bg)
	r, g, b := blendRGB(fr, fgC, fb, br, bgC, bb, alpha)
	hex := (uint32(math.Round(float64(r)*255)) << 16) |
		(uint32(math.Round(float64(g)*255)) << 8) |
		uint32(math.Round(float64(b)*255))
	return nsgocore.RGB(hex)
}
