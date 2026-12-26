package nsapp

import (
	"encoding/binary"
	"math"

	"bowerbird/core"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

const (
	gpuCapsuleInstanceStride = 28
	gpuFlatVertexStride      = 24
)

type strokeBounds struct {
	minX float64
	minY float64
	maxX float64
	maxY float64
	ok   bool
}

func (b strokeBounds) intersects(minX, minY, maxX, maxY, pad float64) bool {
	if !b.ok {
		return false
	}
	return b.maxX+pad >= minX && b.minX-pad <= maxX && b.maxY+pad >= minY && b.minY-pad <= maxY
}

func computeStrokeBounds(pts []core.CanvasStrokePoint) strokeBounds {
	if len(pts) == 0 {
		return strokeBounds{}
	}
	b := strokeBounds{
		minX: pts[0].X,
		minY: pts[0].Y,
		maxX: pts[0].X,
		maxY: pts[0].Y,
		ok:   true,
	}
	for i := 1; i < len(pts); i++ {
		p := pts[i]
		if p.X < b.minX {
			b.minX = p.X
		}
		if p.X > b.maxX {
			b.maxX = p.X
		}
		if p.Y < b.minY {
			b.minY = p.Y
		}
		if p.Y > b.maxY {
			b.maxY = p.Y
		}
	}
	return b
}

func packColorRGBA8(c nsgocore.Color) [4]byte {
	u := uint32(c)
	return [4]byte{
		byte((u >> 24) & 0xFF),
		byte((u >> 16) & 0xFF),
		byte((u >> 8) & 0xFF),
		byte(u & 0xFF),
	}
}

func packColorRGBA8f(r, g, b, a float32) [4]byte {
	clampByte := func(v float32) byte {
		if v <= 0 {
			return 0
		}
		if v >= 1 {
			return 255
		}
		return byte(v*255.0 + 0.5)
	}
	return [4]byte{clampByte(r), clampByte(g), clampByte(b), clampByte(a)}
}

func appendCapsuleInstance(buf *[]byte, x0, y0, x1, y1, r0, r1 float32, rgba [4]byte) {
	n := len(*buf)
	if cap(*buf)-n < gpuCapsuleInstanceStride {
		newCap := max(cap(*buf)*2, n+gpuCapsuleInstanceStride*32)
		grown := make([]byte, n, newCap)
		copy(grown, *buf)
		*buf = grown
	}
	*buf = (*buf)[:n+gpuCapsuleInstanceStride]
	dst := (*buf)[n:]
	binary.LittleEndian.PutUint32(dst[0:], math.Float32bits(x0))
	binary.LittleEndian.PutUint32(dst[4:], math.Float32bits(y0))
	binary.LittleEndian.PutUint32(dst[8:], math.Float32bits(x1))
	binary.LittleEndian.PutUint32(dst[12:], math.Float32bits(y1))
	binary.LittleEndian.PutUint32(dst[16:], math.Float32bits(r0))
	binary.LittleEndian.PutUint32(dst[20:], math.Float32bits(r1))
	dst[24] = rgba[0]
	dst[25] = rgba[1]
	dst[26] = rgba[2]
	dst[27] = rgba[3]
}

func appendCapsuleDisc(buf *[]byte, cx, cy, rad float32, rgba [4]byte) {
	appendCapsuleInstance(buf, cx, cy, cx, cy, rad, rad, rgba)
}

func appendCapsuleRing(buf *[]byte, cx, cy, rad, thickness float32, rgba [4]byte) {
	halfT := max(float32(0.5), thickness*0.5)
	appendCapsuleInstance(buf, cx, cy, cx, cy, rad, -halfT, rgba)
}

func appendCapsuleRectOutline(buf *[]byte, x, y, w, h, thickness float32, rgba [4]byte) {
	halfT := max(float32(0.5), thickness*0.5)
	appendCapsuleInstance(buf, x, y, x+w, y, halfT, halfT, rgba)
	appendCapsuleInstance(buf, x+w, y, x+w, y+h, halfT, halfT, rgba)
	appendCapsuleInstance(buf, x+w, y+h, x, y+h, halfT, halfT, rgba)
	appendCapsuleInstance(buf, x, y+h, x, y, halfT, halfT, rgba)
}

func appendFlatVertex(buf *[]byte, x, y, r, g, b, a float32) {
	n := len(*buf)
	if cap(*buf)-n < gpuFlatVertexStride {
		newCap := max(cap(*buf)*2, n+gpuFlatVertexStride*24)
		grown := make([]byte, n, newCap)
		copy(grown, *buf)
		*buf = grown
	}
	*buf = (*buf)[:n+gpuFlatVertexStride]
	dst := (*buf)[n:]
	binary.LittleEndian.PutUint32(dst[0:], math.Float32bits(x))
	binary.LittleEndian.PutUint32(dst[4:], math.Float32bits(y))
	binary.LittleEndian.PutUint32(dst[8:], math.Float32bits(r))
	binary.LittleEndian.PutUint32(dst[12:], math.Float32bits(g))
	binary.LittleEndian.PutUint32(dst[16:], math.Float32bits(b))
	binary.LittleEndian.PutUint32(dst[20:], math.Float32bits(a))
}

func appendFlatRect(buf *[]byte, x, y, w, h, r, g, b, a float32) {
	appendFlatVertex(buf, x, y, r, g, b, a)
	appendFlatVertex(buf, x+w, y, r, g, b, a)
	appendFlatVertex(buf, x+w, y+h, r, g, b, a)
	appendFlatVertex(buf, x, y, r, g, b, a)
	appendFlatVertex(buf, x+w, y+h, r, g, b, a)
	appendFlatVertex(buf, x, y+h, r, g, b, a)
}

func appendFlatTriangle(buf *[]byte, x0, y0, x1, y1, x2, y2, r, g, b, a float32) {
	appendFlatVertex(buf, x0, y0, r, g, b, a)
	appendFlatVertex(buf, x1, y1, r, g, b, a)
	appendFlatVertex(buf, x2, y2, r, g, b, a)
}

type oneEuro1D struct {
	minCutoff float64
	beta      float64
	dCutoff   float64
	xPrev     float64
	dxPrev    float64
	tPrev     float64
	ready     bool
}

func newOneEuro1D(minCutoff, beta, dCutoff float64) oneEuro1D {
	return oneEuro1D{
		minCutoff: minCutoff,
		beta:      beta,
		dCutoff:   dCutoff,
	}
}

func oneEuroAlpha(dt, cutoff float64) float64 {
	tau := 1.0 / (2.0 * math.Pi * cutoff)
	return 1.0 / (1.0 + tau/dt)
}

func (f *oneEuro1D) Filter(x, tSec float64) float64 {
	if !f.ready {
		f.ready = true
		f.xPrev = x
		f.dxPrev = 0
		f.tPrev = tSec
		return x
	}
	dt := tSec - f.tPrev
	if dt <= 1e-4 {
		dt = 1.0 / 240.0
	} else if dt > 0.15 {
		dt = 0.15
	}
	f.tPrev = tSec
	dx := (x - f.xPrev) / dt
	aD := oneEuroAlpha(dt, f.dCutoff)
	dxHat := aD*dx + (1.0-aD)*f.dxPrev
	f.dxPrev = dxHat
	cutoff := f.minCutoff + f.beta*math.Abs(dxHat)
	aX := oneEuroAlpha(dt, cutoff)
	xHat := aX*x + (1.0-aX)*f.xPrev
	f.xPrev = xHat
	return xHat
}

type strokeSmoother struct {
	fx         oneEuro1D
	fy         oneEuro1D
	fp         oneEuro1D
	lastRawX   float64
	lastRawY   float64
	lastTimeS  float64
	hasLast    bool
	norm       bool
	strength   float64
	ropeRadius float64
	ropeX      float64
	ropeY      float64
	hasRope    bool
	emaX       float64
	emaY       float64
	hasEMA     bool
	coordScale float64
}

func newStrokeSmoother(normalized bool) *strokeSmoother {
	return newStrokeSmootherWithSettings(normalized, 1.0, core.DefaultCanvasBrushSettings())
}

func newStrokeSmootherWithSettings(normalized bool, pixelsPerUnit float64, cfg core.CanvasBrushSettings) *strokeSmoother {
	if pixelsPerUnit <= 1e-4 {
		pixelsPerUnit = 1.0
	}
	s := 0.0
	if cfg.StabilizationEnabled && cfg.StabilizationStrength > 0 {
		s = min(1.0, max(0.0, float64(cfg.StabilizationStrength)/100.0))
	}
	minCutoff := 3.6 - 2.8*s
	if minCutoff < 0.65 {
		minCutoff = 0.65
	}
	ropePx := 0.0
	if s > 0 {
		ropePx = s*s*10.5 + s*2.5
	}
	ropeUnits := ropePx / pixelsPerUnit
	if normalized {
		beta := 18.0 * (1.0 - 0.65*s)
		return &strokeSmoother{
			fx:         newOneEuro1D(minCutoff, beta, 1.0),
			fy:         newOneEuro1D(minCutoff, beta, 1.0),
			fp:         newOneEuro1D(4.0, 1.0, 1.2),
			norm:       true,
			strength:   s,
			ropeRadius: ropeUnits,
			coordScale: pixelsPerUnit,
		}
	}
	beta := 0.022 * (1.0 - 0.65*s)
	return &strokeSmoother{
		fx:         newOneEuro1D(minCutoff, beta, 1.0),
		fy:         newOneEuro1D(minCutoff, beta, 1.0),
		fp:         newOneEuro1D(4.0, 1.0, 1.2),
		strength:   s,
		ropeRadius: ropeUnits,
		coordScale: pixelsPerUnit,
	}
}

func (s *strokeSmoother) Sample(rawX, rawY, rawPressure float64, hasTablet bool, tSec float64) core.CanvasStrokePoint {
	p := rawPressure
	dt := 1.0 / 240.0
	speedPx := 0.0
	if s.hasLast {
		dt = tSec - s.lastTimeS
		if dt <= 1e-4 {
			dt = 1.0 / 240.0
		} else if dt > 0.15 {
			dt = 0.15
		}
		dist := math.Hypot(rawX-s.lastRawX, rawY-s.lastRawY)
		speedPx = (dist * s.coordScale) / dt
	}
	if !hasTablet {
		p = 0.88
		if s.hasLast {
			p = max(0.50, min(1.0, 1.0-speedPx*0.00016))
		}
	} else {
		if p < 0.04 {
			p = 0.04
		} else if p > 1.0 {
			p = 1.0
		}
	}

	s.lastRawX = rawX
	s.lastRawY = rawY
	s.lastTimeS = tSec
	s.hasLast = true

	sp := s.fp.Filter(p, tSec)
	if sp < 0.04 {
		sp = 0.04
	} else if sp > 1.0 {
		sp = 1.0
	}

	if s.strength <= 0 {
		s.fx.xPrev = rawX
		s.fy.xPrev = rawY
		return core.CanvasStrokePoint{X: rawX, Y: rawY, P: sp}
	}

	targetX, targetY := rawX, rawY
	if s.ropeRadius > 0 {
		if !s.hasRope {
			s.ropeX = rawX
			s.ropeY = rawY
			s.hasRope = true
		} else {
			dx := rawX - s.ropeX
			dy := rawY - s.ropeY
			dist := math.Hypot(dx, dy)
			if dist > s.ropeRadius {
				pull := (dist - s.ropeRadius) / dist
				s.ropeX += dx * pull
				s.ropeY += dy * pull
			}
		}
		targetX, targetY = s.ropeX, s.ropeY
	}

	sx := s.fx.Filter(targetX, tSec)
	sy := s.fy.Filter(targetY, tSec)

	if !s.hasEMA {
		s.emaX = sx
		s.emaY = sy
		s.hasEMA = true
	} else {
		tau := 0.008 + 0.060*s.strength*s.strength
		speedFactor := 1.0 + min(2.0, speedPx/1000.0)
		alpha := 1.0 - math.Exp(-(dt*speedFactor)/tau)
		alpha = max(0.05, min(1.0, alpha))
		s.emaX += (sx - s.emaX) * alpha
		s.emaY += (sy - s.emaY) * alpha
	}
	return core.CanvasStrokePoint{X: s.emaX, Y: s.emaY, P: sp}
}

func (s *strokeSmoother) CatchUpPoint() (core.CanvasStrokePoint, bool) {
	if !s.hasLast {
		return core.CanvasStrokePoint{}, false
	}
	curX, curY := s.fx.xPrev, s.fy.xPrev
	if s.hasEMA {
		curX, curY = s.emaX, s.emaY
	}
	dx := s.lastRawX - curX
	dy := s.lastRawY - curY
	dist := math.Hypot(dx, dy)
	minDist := 0.5 / max(1e-4, s.coordScale)
	if dist < minDist {
		return core.CanvasStrokePoint{}, false
	}
	blend := 1.0
	if s.strength > 0 {
		blend = max(0.35, 1.0-0.55*s.strength)
	}
	p := s.fp.xPrev
	if p < 0.04 {
		p = 0.04
	} else if p > 1.0 {
		p = 1.0
	}
	return core.CanvasStrokePoint{
		X: curX + dx*blend,
		Y: curY + dy*blend,
		P: p,
	}, true
}

func smoothStrokePostProcess(pts []core.CanvasStrokePoint, cfg core.CanvasBrushSettings) []core.CanvasStrokePoint {
	n := len(pts)
	if n <= 3 || !cfg.StabilizationEnabled || cfg.StabilizationStrength <= 0 {
		return pts
	}
	s := min(1.0, max(0.0, float64(cfg.StabilizationStrength)/100.0))
	passes := 1
	if s >= 0.4 {
		passes = 2
	}
	if s >= 0.75 {
		passes = 3
	}
	weight := 0.22 + 0.28*s

	pinned := make([]bool, n)
	pinned[0] = true
	pinned[n-1] = true
	if cfg.PreserveCorners {
		for i := 1; i < n-1; i++ {
			prevIdx := max(0, i-2)
			nextIdx := min(n-1, i+2)
			v1x := pts[i].X - pts[prevIdx].X
			v1y := pts[i].Y - pts[prevIdx].Y
			v2x := pts[nextIdx].X - pts[i].X
			v2y := pts[nextIdx].Y - pts[i].Y
			l1 := math.Hypot(v1x, v1y)
			l2 := math.Hypot(v2x, v2y)
			if l1 > 1e-6 && l2 > 1e-6 {
				cosA := (v1x*v2x + v1y*v2y) / (l1 * l2)
				if cosA < 0.55 {
					pinned[i] = true
				}
			}
		}
	}

	cur := make([]core.CanvasStrokePoint, n)
	copy(cur, pts)
	next := make([]core.CanvasStrokePoint, n)
	for pass := 0; pass < passes; pass++ {
		next[0] = cur[0]
		next[n-1] = cur[n-1]
		for i := 1; i < n-1; i++ {
			if pinned[i] {
				next[i] = cur[i]
				continue
			}
			avgX := 0.25*cur[i-1].X + 0.5*cur[i].X + 0.25*cur[i+1].X
			avgY := 0.25*cur[i-1].Y + 0.5*cur[i].Y + 0.25*cur[i+1].Y
			avgP := 0.25*cur[i-1].P + 0.5*cur[i].P + 0.25*cur[i+1].P
			next[i] = core.CanvasStrokePoint{
				X: cur[i].X + (avgX-cur[i].X)*weight,
				Y: cur[i].Y + (avgY-cur[i].Y)*weight,
				P: cur[i].P + (avgP-cur[i].P)*weight,
			}
		}
		cur, next = next, cur
	}
	return cur
}

func pressureRadiusFactor(p float64) float64 {
	if p <= 0 {
		return 1.0
	}
	if p > 1.0 {
		p = 1.0
	}
	return 0.14 + 0.86*math.Pow(p, 0.78)
}

func catmullRomEval(p0, p1, p2, p3 core.CanvasStrokePoint, u float64) core.CanvasStrokePoint {
	knotStep := func(a, b core.CanvasStrokePoint) float64 {
		d := math.Hypot(b.X-a.X, b.Y-a.Y)
		if d < 1e-6 {
			return 1e-3
		}
		return math.Sqrt(d)
	}
	t0 := 0.0
	t1 := t0 + knotStep(p0, p1)
	t2 := t1 + knotStep(p1, p2)
	t3 := t2 + knotStep(p2, p3)
	t := t1 + (t2-t1)*u

	lerpPt := func(a, b core.CanvasStrokePoint, ta, tb float64) core.CanvasStrokePoint {
		den := tb - ta
		if math.Abs(den) < 1e-9 {
			return a
		}
		w := (t - ta) / den
		return core.CanvasStrokePoint{
			X: a.X + (b.X-a.X)*w,
			Y: a.Y + (b.Y-a.Y)*w,
			P: a.P + (b.P-a.P)*w,
		}
	}
	a1 := lerpPt(p0, p1, t0, t1)
	a2 := lerpPt(p1, p2, t1, t2)
	a3 := lerpPt(p2, p3, t2, t3)
	b1 := lerpPt(a1, a2, t0, t2)
	b2 := lerpPt(a2, a3, t1, t3)
	c := lerpPt(b1, b2, t1, t2)
	if c.P < 0.04 {
		c.P = 0.04
	} else if c.P > 1.0 {
		c.P = 1.0
	}
	return c
}

func subdivideCatmullRom(pts []core.CanvasStrokePoint, targetSegLen float64) []core.CanvasStrokePoint {
	n := len(pts)
	if n <= 2 {
		return pts
	}
	if targetSegLen <= 1e-4 {
		targetSegLen = 0.005
	}
	out := make([]core.CanvasStrokePoint, 0, n*2)
	out = append(out, pts[0])
	for i := 0; i < n-1; i++ {
		p0 := pts[max(0, i-1)]
		p1 := pts[i]
		p2 := pts[i+1]
		p3 := pts[min(n-1, i+2)]
		segLen := math.Hypot(p2.X-p1.X, p2.Y-p1.Y)
		steps := int(math.Ceil(segLen / targetSegLen))
		if steps < 1 {
			steps = 1
		} else if steps > 6 {
			steps = 6
		}
		for s := 1; s <= steps; s++ {
			t := float64(s) / float64(steps)
			out = append(out, catmullRomEval(p0, p1, p2, p3, t))
		}
	}
	return out
}

func appendCatmullRomSpanCapsules(buf *[]byte, p0, p1, p2, p3 core.CanvasStrokePoint, baseRadius, targetSegLen float64, rgba [4]byte) {
	if targetSegLen <= 1e-4 {
		targetSegLen = 0.005
	}
	segLen := math.Hypot(p2.X-p1.X, p2.Y-p1.Y)
	steps := int(math.Ceil(segLen / targetSegLen))
	if steps < 1 {
		steps = 1
	} else if steps > 6 {
		steps = 6
	}
	prev := p1
	prevR := float32(max(0.35, baseRadius*pressureRadiusFactor(prev.P)))
	for s := 1; s <= steps; s++ {
		var cur core.CanvasStrokePoint
		if s == steps {
			cur = p2
		} else {
			cur = catmullRomEval(p0, p1, p2, p3, float64(s)/float64(steps))
		}
		curR := float32(max(0.35, baseRadius*pressureRadiusFactor(cur.P)))
		appendCapsuleInstance(buf, float32(prev.X), float32(prev.Y), float32(cur.X), float32(cur.Y), prevR, curR, rgba)
		prev = cur
		prevR = curR
	}
}

func encodeStrokeCapsules(buf *[]byte, pts []core.CanvasStrokePoint, baseRadius, targetSegLen float64, rgba [4]byte) {
	n := len(pts)
	if n == 0 {
		return
	}
	if baseRadius < 0.35 {
		baseRadius = 0.35
	}
	if n == 1 {
		rad := float32(max(0.35, baseRadius*pressureRadiusFactor(pts[0].P)))
		appendCapsuleDisc(buf, float32(pts[0].X), float32(pts[0].Y), rad, rgba)
		return
	}
	for i := 0; i < n-1; i++ {
		p0 := pts[max(0, i-1)]
		p1 := pts[i]
		p2 := pts[i+1]
		p3 := pts[min(n-1, i+2)]
		appendCatmullRomSpanCapsules(buf, p0, p1, p2, p3, baseRadius, targetSegLen, rgba)
	}
}

func simplifyStrokePoints(pts []core.CanvasStrokePoint, eps float64) []core.CanvasStrokePoint {
	n := len(pts)
	if n <= 2 || eps <= 0 {
		return pts
	}
	keep := make([]bool, n)
	keep[0] = true
	keep[n-1] = true

	var recurse func(a, b int)
	recurse = func(a, b int) {
		if b <= a+1 {
			return
		}
		maxDist := -1.0
		idx := -1
		pa, pb := pts[a], pts[b]
		for i := a + 1; i < b; i++ {
			d := distPointToSeg(pts[i].X, pts[i].Y, pa.X, pa.Y, pb.X, pb.Y)
			pLerp := pa.P + (pb.P-pa.P)*float64(i-a)/float64(b-a)
			pDiff := math.Abs(pts[i].P-pLerp) * eps * 4.0
			score := max(d, pDiff)
			if score > maxDist {
				maxDist = score
				idx = i
			}
		}
		if maxDist > eps && idx >= 0 {
			keep[idx] = true
			recurse(a, idx)
			recurse(idx, b)
		}
	}
	recurse(0, n-1)

	out := make([]core.CanvasStrokePoint, 0, n)
	for i := 0; i < n; i++ {
		if keep[i] {
			out = append(out, pts[i])
		}
	}
	return out
}

type strokeEntry struct {
	stroke       core.CanvasStroke
	bounds       strokeBounds
	capsuleBytes []byte
}

func encodeArrowCapsules(buf *[]byte, pts []core.CanvasStrokePoint, radius float64, normalized bool, rgba [4]byte) {
	if len(pts) < 2 {
		if len(pts) == 1 {
			r := float32(max(0.5, radius))
			appendCapsuleDisc(buf, float32(pts[0].X), float32(pts[0].Y), r, rgba)
		}
		return
	}
	p0 := pts[0]
	p1 := pts[len(pts)-1]
	r := float32(max(0.5, radius))
	appendCapsuleInstance(buf, float32(p0.X), float32(p0.Y), float32(p1.X), float32(p1.Y), r, r, rgba)
	dx := p1.X - p0.X
	dy := p1.Y - p0.Y
	segLen := math.Hypot(dx, dy)
	if segLen <= 1e-5 {
		return
	}
	ux, uy := dx/segLen, dy/segLen
	headLen := min(segLen*0.38, 0.06)
	if !normalized {
		headLen = min(segLen*0.38, max(radius*4.5, 18.0))
	}
	wing := headLen * 0.58
	bx := p1.X - ux*headLen
	by := p1.Y - uy*headLen
	nx, ny := -uy, ux
	appendCapsuleInstance(buf, float32(p1.X), float32(p1.Y), float32(bx+nx*wing), float32(by+ny*wing), r, r, rgba)
	appendCapsuleInstance(buf, float32(p1.X), float32(p1.Y), float32(bx-nx*wing), float32(by-ny*wing), r, r, rgba)
}

func newStrokeEntry(sk core.CanvasStroke) strokeEntry {
	normalized := sk.TargetItemID != ""
	targetSeg := 8.0
	if normalized {
		targetSeg = 0.016
	}
	rgba := packColorRGBA8(parseCanvasColor(sk.Color, sk.Opacity))
	est := max(1, len(sk.Points)*2) * gpuCapsuleInstanceStride
	buf := make([]byte, 0, est)
	switch sk.Tool {
	case core.CanvasStrokeToolPin:
		if len(sk.Points) > 0 {
			white := [4]byte{255, 255, 255, 255}
			appendCapsuleDisc(&buf, float32(sk.Points[0].X), float32(sk.Points[0].Y), 11.5, white)
			appendCapsuleDisc(&buf, float32(sk.Points[0].X), float32(sk.Points[0].Y), 9.5, rgba)
		}
	case core.CanvasStrokeToolArrow:
		encodeArrowCapsules(&buf, sk.Points, sk.Width*0.5, normalized, rgba)
	case core.CanvasStrokeToolText:
	default:
		encodeStrokeCapsules(&buf, sk.Points, sk.Width*0.5, targetSeg, rgba)
	}
	return strokeEntry{
		stroke:       sk,
		bounds:       computeStrokeBounds(sk.Points),
		capsuleBytes: buf,
	}
}

type liveStrokeStream struct {
	stroke        core.CanvasStroke
	rgba          [4]byte
	baseRadius    float64
	targetSegLen  float64
	bakedBytes    []byte
	tailBytes     []byte
	bakedSpanCnt  int
	uploadedBaked int
	tailDirty     bool
	generation    uint64
}

func newLiveStrokeStream(sk core.CanvasStroke, normalized bool) *liveStrokeStream {
	targetSeg := 8.0
	if normalized {
		targetSeg = 0.016
	}
	rgba := packColorRGBA8(parseCanvasColor(sk.Color, sk.Opacity))
	s := &liveStrokeStream{
		stroke:       sk,
		rgba:         rgba,
		baseRadius:   max(0.35, sk.Width*0.5),
		targetSegLen: targetSeg,
		bakedBytes:   make([]byte, 0, 256*gpuCapsuleInstanceStride),
		tailBytes:    make([]byte, 0, 16*gpuCapsuleInstanceStride),
		tailDirty:    true,
		generation:   1,
	}
	s.rebuildTail()
	return s
}

func (s *liveStrokeStream) AppendPoint(pt core.CanvasStrokePoint) {
	s.stroke.Points = append(s.stroke.Points, pt)
	n := len(s.stroke.Points)
	for s.bakedSpanCnt < n-3 {
		i := s.bakedSpanCnt
		p0 := s.stroke.Points[max(0, i-1)]
		p1 := s.stroke.Points[i]
		p2 := s.stroke.Points[i+1]
		p3 := s.stroke.Points[i+2]
		appendCatmullRomSpanCapsules(&s.bakedBytes, p0, p1, p2, p3, s.baseRadius, s.targetSegLen, s.rgba)
		s.bakedSpanCnt++
	}
	s.rebuildTail()
	s.generation++
}

func (s *liveStrokeStream) rebuildTail() {
	s.tailBytes = s.tailBytes[:0]
	pts := s.stroke.Points
	n := len(pts)
	if n == 0 {
		s.tailDirty = true
		return
	}
	if n == 1 {
		rad := float32(max(0.35, s.baseRadius*pressureRadiusFactor(pts[0].P)))
		appendCapsuleDisc(&s.tailBytes, float32(pts[0].X), float32(pts[0].Y), rad, s.rgba)
		s.tailDirty = true
		return
	}
	for i := s.bakedSpanCnt; i < n-1; i++ {
		p0 := pts[max(0, i-1)]
		p1 := pts[i]
		p2 := pts[i+1]
		p3 := pts[min(n-1, i+2)]
		appendCatmullRomSpanCapsules(&s.tailBytes, p0, p1, p2, p3, s.baseRadius, s.targetSegLen, s.rgba)
	}
	s.tailDirty = true
}

func (s *liveStrokeStream) BakedInstanceCount() uint32 {
	return uint32(len(s.bakedBytes) / gpuCapsuleInstanceStride)
}

func (s *liveStrokeStream) TailInstanceCount() uint32 {
	return uint32(len(s.tailBytes) / gpuCapsuleInstanceStride)
}

func cubicBezierPoint(x0, y0, cx1, cy1, cx2, cy2, x1, y1, t float64) (float64, float64) {
	u := 1.0 - t
	u2 := u * u
	u3 := u2 * u
	t2 := t * t
	t3 := t2 * t
	x := u3*x0 + 3*u2*t*cx1 + 3*u*t2*cx2 + t3*x1
	y := u3*y0 + 3*u2*t*cy1 + 3*u*t2*cy2 + t3*y1
	return x, y
}

func edgeBezierControls(x0, y0, x1, y1 float64) (cx1, cy1, cx2, cy2 float64) {
	span := math.Abs(x1 - x0)
	handle := max(44.0, min(180.0, span*0.45))
	return x0 + handle, y0, x1 - handle, y1
}

func hitTestEdgeBezier(px, py, x0, y0, x1, y1, threshold float64) bool {
	cx1, cy1, cx2, cy2 := edgeBezierControls(x0, y0, x1, y1)
	const steps = 20
	ax, ay := x0, y0
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		bx, by := cubicBezierPoint(x0, y0, cx1, cy1, cx2, cy2, x1, y1, t)
		if distPointToSeg(px, py, ax, ay, bx, by) <= threshold {
			return true
		}
		ax, ay = bx, by
	}
	return false
}

func appendEdgeBezierCapsules(capBuf *[]byte, flatBuf *[]byte, x0, y0, x1, y1, width float32, r, g, b, a float32, withArrow bool) {
	cx1, cy1, cx2, cy2 := edgeBezierControls(float64(x0), float64(y0), float64(x1), float64(y1))
	halfW := max(float32(0.75), width*0.5)
	rgba := packColorRGBA8f(r, g, b, a)
	const steps = 20
	ax, ay := float64(x0), float64(y0)
	var prevX, prevY float64
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		bx, by := cubicBezierPoint(float64(x0), float64(y0), cx1, cy1, cx2, cy2, float64(x1), float64(y1), t)
		appendCapsuleInstance(capBuf, float32(ax), float32(ay), float32(bx), float32(by), halfW, halfW, rgba)
		if i == steps {
			prevX, prevY = ax, ay
		}
		ax, ay = bx, by
	}
	if withArrow {
		dx := float64(x1) - prevX
		dy := float64(y1) - prevY
		d := math.Hypot(dx, dy)
		if d < 1e-4 {
			dx, dy, d = 1, 0, 1
		}
		ux, uy := dx/d, dy/d
		nx, ny := -uy, ux
		arrowLen := max(8.0, float64(width)*3.8)
		arrowHalf := max(4.2, float64(width)*2.1)
		tipX, tipY := float64(x1), float64(y1)
		baseX, baseY := tipX-ux*arrowLen, tipY-uy*arrowLen
		lX, lY := baseX+nx*arrowHalf, baseY+ny*arrowHalf
		rX, rY := baseX-nx*arrowHalf, baseY-ny*arrowHalf
		appendFlatTriangle(flatBuf, float32(tipX), float32(tipY), float32(lX), float32(lY), float32(rX), float32(rY), r, g, b, a)
	}
}
