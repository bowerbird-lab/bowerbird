package gallery

import (
	"math"
	"sort"
	"time"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

type ShuffleMode string

const (
	ShuffleModeAuto     ShuffleMode = "auto"
	ShuffleModeConveyor ShuffleMode = "conveyor"
	ShuffleModeSlots    ShuffleMode = "slots"
	ShuffleModeVortex   ShuffleMode = "vortex"
)

type ShuffleRequest struct {
	ID   uint64
	Mode ShuffleMode
}

type shuffleCard struct {
	id      string
	imgPath string
	x, y    float32
	w, h    float32
	rowIdx  int
	dir     float64
	wrapW   float64
}

type shuffleRow struct {
	rowIdx int
	y, h   float32
	dir    float64
	wraps  float64
	speed  float64
	wrapW  float64
	stopAt float64
	cards  []shuffleCard
}

type shuffleSnapshot struct {
	reqID     uint64
	mode      ShuffleMode
	duration  time.Duration
	timeline  shuffleTimeline
	viewportW float64
	viewportH float64
	padX      float64
	gap       float64
	offsetY   float64
	totalH    float64
	rows      []shuffleRow
	cards     []shuffleCard
}

func resolveConcreteShuffleMode(mode ShuffleMode, seq uint64) ShuffleMode {
	switch mode {
	case ShuffleModeConveyor, ShuffleModeSlots, ShuffleModeVortex:
		return mode
	default:
		cycle := []ShuffleMode{ShuffleModeSlots, ShuffleModeVortex, ShuffleModeConveyor}
		return cycle[int((seq-1)%uint64(len(cycle)))]
	}
}

const ShuffleEdge = 800 * time.Millisecond

func shuffleDurationForMode(mode ShuffleMode) time.Duration {
	switch mode {
	case ShuffleModeSlots:
		return 2600 * time.Millisecond
	case ShuffleModeVortex:
		return 2500 * time.Millisecond
	default:
		return 2400 * time.Millisecond
	}
}

func ShuffleDuration(mode ShuffleMode, reqID uint64) time.Duration {
	return shuffleDurationForMode(resolveConcreteShuffleMode(mode, reqID))
}

type ShuffleTick struct {
	At    time.Duration
	Speed float64
}

func ShuffleTicks(total time.Duration, perSecond float64) []ShuffleTick {
	tl := newShuffleTimeline(total)
	secs := total.Seconds()
	area := 1.0 - 0.25*tl.enter - 0.5*tl.exit
	n := int(math.Round(perSecond * secs * area))
	if n < 1 {
		return nil
	}
	out := make([]ShuffleTick, 0, n)
	for i := range n {
		target := float64(i) / float64(n)
		lo, hi := 0.0, 1.0
		for range 40 {
			mid := (lo + hi) * 0.5
			if pos, _ := tl.at(mid); pos < target {
				lo = mid
			} else {
				hi = mid
			}
		}
		_, vel := tl.at(hi)
		out = append(out, ShuffleTick{At: time.Duration(hi * float64(total)), Speed: vel})
	}
	return out
}

type shuffleTimeline struct {
	enter, exit float64
}

func newShuffleTimeline(total time.Duration) shuffleTimeline {
	f := min(0.5, ShuffleEdge.Seconds()/max(total.Seconds(), 0.001))
	return shuffleTimeline{enter: f, exit: f}
}

func (tl shuffleTimeline) at(p float64) (pos, vel float64) {
	p = min(1.0, max(0.0, p))
	a, b := tl.enter, tl.exit
	total := 1.0 - 0.25*a - 0.5*b
	upArea := 0.75 * a
	switch {
	case p < a:
		inv := 1.0 - p/a
		inv3 := inv * inv * inv
		return (p - a*(1.0-inv3*inv)*0.25) / total, 1.0 - inv3
	case p < 1.0-b:
		return (upArea + p - a) / total, 1.0
	}
	y := (p - (1.0 - b)) / b
	y2 := y * y
	inv := 1.0 - y
	down := b * (y - y2*y + y2*y2*0.5)
	return (upArea + 1.0 - a - b + down) / total, inv * inv * (1.0 + 2.0*y)
}

func detHash(seed uint64) float64 {
	x := seed + 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	x = x ^ (x >> 31)
	return float64(x&0xffffffff) / float64(0xffffffff)
}

func wrapOffset(x, span float64) float64 {
	if span <= 0 {
		return x
	}
	m := math.Mod(x, span)
	if m < 0 {
		m += span
	}
	return m
}

func buildShuffleSnapshot(
	req ShuffleRequest,
	ps planState,
	scrollY, vpH, canvasHeaderH float64,
	idAt func(int) string,
	imagePathAt func(int) string,
) *shuffleSnapshot {
	if len(ps.plan.Slots) == 0 || ps.itemCount == 0 {
		return nil
	}
	mode := resolveConcreteShuffleMode(req.Mode, req.ID)
	cw := float64(ps.cw)
	if cw <= 0 {
		cw = 840
	}
	if vpH <= 0 {
		vpH = defaultViewportH
	}
	bandTop := float32(max(0.0, scrollY-canvasHeaderH-float64(ps.padY)))
	bandBot := float32(max(0.0, scrollY+vpH-canvasHeaderH-float64(ps.padY)))
	firstSlot, lastSlot, ok := ps.plan.VisibleSlotRange(bandTop, bandBot)
	if !ok || lastSlot <= firstSlot {
		return nil
	}

	raw := make([]shuffleCard, 0, lastSlot-firstSlot)
	for i := firstSlot; i < lastSlot; i++ {
		s := ps.plan.Slots[i]
		if s.Index < 0 || s.Index >= ps.itemCount {
			continue
		}
		var id, imgPath string
		if idAt != nil {
			id = idAt(s.Index)
		}
		if imagePathAt != nil {
			imgPath = imagePathAt(s.Index)
		}
		vy := float32(canvasHeaderH + float64(ps.padY+s.Y) - scrollY)
		raw = append(raw, shuffleCard{
			id:      id,
			imgPath: imgPath,
			x:       ps.padX + s.X,
			y:       vy,
			w:       s.W,
			h:       s.H,
		})
	}
	if len(raw) == 0 {
		return nil
	}

	sort.SliceStable(raw, func(i, j int) bool {
		if math.Abs(float64(raw[i].y-raw[j].y)) > 8 {
			return raw[i].y < raw[j].y
		}
		return raw[i].x < raw[j].x
	})

	rows := make([]shuffleRow, 0, 8)
	curRowY := raw[0].y
	curRowIdx := 0
	for i := range raw {
		if i > 0 && math.Abs(float64(raw[i].y-curRowY)) > 10 {
			curRowIdx++
			curRowY = raw[i].y
		}
		raw[i].rowIdx = curRowIdx
		for len(rows) <= curRowIdx {
			rows = append(rows, shuffleRow{
				rowIdx: len(rows),
				y:      raw[i].y,
				h:      raw[i].h,
			})
		}
		if raw[i].h > rows[curRowIdx].h {
			rows[curRowIdx].h = raw[i].h
		}
		rows[curRowIdx].cards = append(rows[curRowIdx].cards, raw[i])
	}

	gap := 8.0
	for _, r := range rows {
		if len(r.cards) >= 2 {
			g := float64(r.cards[1].x - (r.cards[0].x + r.cards[0].w))
			if g > 0 && g < 64 {
				gap = g
				break
			}
		}
	}

	rowCount := len(rows)
	for ri := range rows {
		r := &rows[ri]
		dir := 1.0
		if ri%2 == 1 {
			dir = -1.0
		}
		r.dir = dir
		seed := req.ID*131 + uint64(ri)*977
		r.speed = 0.85 + detHash(seed)*0.45
		if mode == ShuffleModeSlots {
			r.wraps = float64(5 + int(detHash(seed+11)*3))
		} else {
			r.wraps = float64(2 + int(detHash(seed+11)*2))
		}
		maxRight := cw
		for _, c := range r.cards {
			if right := float64(c.x + c.w); right > maxRight {
				maxRight = right
			}
		}
		wrapW := maxRight + 160
		r.wrapW = wrapW
		if rowCount > 1 {
			r.stopAt = 0.86 + 0.14*(float64(ri)/float64(rowCount-1))
		} else {
			r.stopAt = 1.0
		}
		for ci := range r.cards {
			r.cards[ci].dir = dir
			r.cards[ci].wrapW = wrapW
		}
	}

	return &shuffleSnapshot{
		reqID:     req.ID,
		mode:      mode,
		duration:  shuffleDurationForMode(mode),
		timeline:  newShuffleTimeline(shuffleDurationForMode(mode)),
		viewportW: cw,
		viewportH: vpH,
		padX:      float64(ps.padX),
		gap:       gap,
		offsetY:   max(0.0, scrollY-canvasHeaderH),
		totalH:    float64(ps.padY*2 + ps.plan.TotalHeight),
		rows:      rows,
		cards:     raw,
	}
}

func buildShuffleTargetSlots(
	ps planState,
	scrollY, vpH, canvasHeaderH float64,
	idAt func(int) string,
	imagePathAt func(int) string,
) []shuffleTargetSlot {
	if len(ps.plan.Slots) == 0 || ps.itemCount == 0 {
		return nil
	}
	if vpH <= 0 {
		vpH = defaultViewportH
	}
	bandTop := float32(max(0.0, scrollY-canvasHeaderH-float64(ps.padY)))
	bandBot := float32(max(0.0, scrollY+vpH-canvasHeaderH-float64(ps.padY)))
	firstSlot, lastSlot, ok := ps.plan.VisibleSlotRange(bandTop, bandBot)
	if !ok || lastSlot <= firstSlot {
		return nil
	}
	out := make([]shuffleTargetSlot, 0, lastSlot-firstSlot)
	for i := firstSlot; i < lastSlot; i++ {
		s := ps.plan.Slots[i]
		if s.Index < 0 || s.Index >= ps.itemCount {
			continue
		}
		var id, imgPath string
		if idAt != nil {
			id = idAt(s.Index)
		}
		if imagePathAt != nil {
			imgPath = imagePathAt(s.Index)
		}
		x := float64(ps.padX + s.X)
		y := canvasHeaderH + float64(ps.padY+s.Y) - scrollY
		w := float64(s.W)
		h := float64(s.H)
		out = append(out, shuffleTargetSlot{
			id:      id,
			imgPath: imgPath,
			x:       x,
			y:       y,
			w:       w,
			h:       h,
			cx:      x + w*0.5,
			cy:      y + h*0.5,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if math.Abs(out[i].y-out[j].y) > 8 {
			return out[i].y < out[j].y
		}
		return out[i].x < out[j].x
	})
	if len(out) > 0 {
		curY := out[0].y
		rowIdx := 0
		colIdx := 0
		for i := range out {
			if i > 0 && math.Abs(out[i].y-curY) > 10 {
				rowIdx++
				colIdx = 0
				curY = out[i].y
			}
			out[i].row = rowIdx
			out[i].col = colIdx
			colIdx++
		}
	}
	return out
}

func renderShuffleOverlay(
	cx *nsgocore.Scope,
	snap *shuffleSnapshot,
	onMidpoint func() []shuffleTargetSlot,
	onFinish func(),
) nsgocore.Node {
	if snap == nil {
		return nil
	}
	return renderShuffleGPUOverlay(cx, snap, onMidpoint, onFinish)
}
