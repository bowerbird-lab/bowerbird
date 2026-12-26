package nsapp

import (
	"encoding/binary"
	"math"

	"bowerbird/core"
)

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
		dt = 1.0 / 120.0
	} else if dt > 0.2 {
		dt = 0.2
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
	fx        oneEuro1D
	fy        oneEuro1D
	fp        oneEuro1D
	lastRawX  float64
	lastRawY  float64
	lastTimeS float64
	hasLast   bool
}

func newStrokeSmoother(normalized bool) *strokeSmoother {
	if normalized {
		return &strokeSmoother{
			fx: newOneEuro1D(2.2, 12.0, 1.0),
			fy: newOneEuro1D(2.2, 12.0, 1.0),
			fp: newOneEuro1D(3.0, 0.8, 1.0),
		}
	}
	return &strokeSmoother{
		fx: newOneEuro1D(2.2, 0.012, 1.0),
		fy: newOneEuro1D(2.2, 0.012, 1.0),
		fp: newOneEuro1D(3.0, 0.8, 1.0),
	}
}

func (s *strokeSmoother) Sample(rawX, rawY, rawPressure float64, hasTablet bool, tSec float64) core.CanvasStrokePoint {
	p := rawPressure
	if !hasTablet {
		p = 0.88
		if s.hasLast {
			dt := tSec - s.lastTimeS
			if dt <= 1e-4 {
				dt = 1.0 / 120.0
			}
			speed := math.Hypot(rawX-s.lastRawX, rawY-s.lastRawY) / dt
			p = max(0.55, min(1.0, 1.0-speed*0.00018))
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

	sx := s.fx.Filter(rawX, tSec)
	sy := s.fy.Filter(rawY, tSec)
	sp := s.fp.Filter(p, tSec)
	if sp < 0.04 {
		sp = 0.04
	} else if sp > 1.0 {
		sp = 1.0
	}
	return core.CanvasStrokePoint{X: sx, Y: sy, P: sp}
}

func pressureRadiusFactor(p float64) float64 {
	if p <= 0 {
		return 1.0
	}
	if p > 1.0 {
		p = 1.0
	}
	return 0.16 + 0.84*math.Pow(p, 0.82)
}

func catmullRomEval(p0, p1, p2, p3 core.CanvasStrokePoint, t float64) core.CanvasStrokePoint {
	t2 := t * t
	t3 := t2 * t
	eval := func(a, b, c, d float64) float64 {
		return 0.5 * ((2.0 * b) +
			(-a+c)*t +
			(2.0*a-5.0*b+4.0*c-d)*t2 +
			(-a+3.0*b-3.0*c+d)*t3)
	}
	p := eval(p0.P, p1.P, p2.P, p3.P)
	if p < 0.04 {
		p = 0.04
	} else if p > 1.0 {
		p = 1.0
	}
	return core.CanvasStrokePoint{
		X: eval(p0.X, p1.X, p2.X, p3.X),
		Y: eval(p0.Y, p1.Y, p2.Y, p3.Y),
		P: p,
	}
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
		} else if steps > 8 {
			steps = 8
		}
		for s := 1; s <= steps; s++ {
			t := float64(s) / float64(steps)
			out = append(out, catmullRomEval(p0, p1, p2, p3, t))
		}
	}
	return out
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

const gpuStrokeVertexStride = 8 * 4

type gpuStrokeVertex struct {
	X, Y       float32
	OffX, OffY float32
	R, G, B, A float32
}

func appendStrokeVertex(buf *[]byte, v gpuStrokeVertex) {
	var tmp [gpuStrokeVertexStride]byte
	binary.LittleEndian.PutUint32(tmp[0:], math.Float32bits(v.X))
	binary.LittleEndian.PutUint32(tmp[4:], math.Float32bits(v.Y))
	binary.LittleEndian.PutUint32(tmp[8:], math.Float32bits(v.OffX))
	binary.LittleEndian.PutUint32(tmp[12:], math.Float32bits(v.OffY))
	binary.LittleEndian.PutUint32(tmp[16:], math.Float32bits(v.R))
	binary.LittleEndian.PutUint32(tmp[20:], math.Float32bits(v.G))
	binary.LittleEndian.PutUint32(tmp[24:], math.Float32bits(v.B))
	binary.LittleEndian.PutUint32(tmp[28:], math.Float32bits(v.A))
	*buf = append(*buf, tmp[:]...)
}

func appendDisc(buf *[]byte, cx, cy, rad float32, r, g, b, a float32, segs int) {
	if segs < 8 {
		segs = 8
	}
	center := gpuStrokeVertex{X: cx, Y: cy, OffX: 0, OffY: 0, R: r, G: g, B: b, A: a}
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		v0 := gpuStrokeVertex{
			X: cx, Y: cy,
			OffX: rad * float32(math.Cos(a0)),
			OffY: rad * float32(math.Sin(a0)),
			R: r, G: g, B: b, A: a,
		}
		v1 := gpuStrokeVertex{
			X: cx, Y: cy,
			OffX: rad * float32(math.Cos(a1)),
			OffY: rad * float32(math.Sin(a1)),
			R: r, G: g, B: b, A: a,
		}
		appendStrokeVertex(buf, center)
		appendStrokeVertex(buf, v0)
		appendStrokeVertex(buf, v1)
	}
}

func appendQuadRibbon(buf *[]byte, x0, y0, r0, x1, y1, r1 float32, cr, cg, cb, ca float32) {
	dx := x1 - x0
	dy := y1 - y0
	dist := float32(math.Hypot(float64(dx), float64(dy)))
	if dist < 1e-5 {
		return
	}
	nx := -dy / dist
	ny := dx / dist

	p0L := gpuStrokeVertex{X: x0, Y: y0, OffX: nx * r0, OffY: ny * r0, R: cr, G: cg, B: cb, A: ca}
	p0R := gpuStrokeVertex{X: x0, Y: y0, OffX: -nx * r0, OffY: -ny * r0, R: cr, G: cg, B: cb, A: ca}
	p1L := gpuStrokeVertex{X: x1, Y: y1, OffX: nx * r1, OffY: ny * r1, R: cr, G: cg, B: cb, A: ca}
	p1R := gpuStrokeVertex{X: x1, Y: y1, OffX: -nx * r1, OffY: -ny * r1, R: cr, G: cg, B: cb, A: ca}

	appendStrokeVertex(buf, p0L)
	appendStrokeVertex(buf, p0R)
	appendStrokeVertex(buf, p1L)
	appendStrokeVertex(buf, p1L)
	appendStrokeVertex(buf, p0R)
	appendStrokeVertex(buf, p1R)
}

func tessellateStroke(buf *[]byte, pts []core.CanvasStrokePoint, baseRadius float64, targetSegLen float64, r, g, b, a float32) {
	if len(pts) == 0 {
		return
	}
	if baseRadius < 0.4 {
		baseRadius = 0.4
	}
	smooth := subdivideCatmullRom(pts, targetSegLen)
	n := len(smooth)
	if n == 1 {
		rad := float32(max(0.4, baseRadius*pressureRadiusFactor(smooth[0].P)))
		appendDisc(buf, float32(smooth[0].X), float32(smooth[0].Y), rad, r, g, b, a, 12)
		return
	}

	firstRad := float32(max(0.4, baseRadius*pressureRadiusFactor(smooth[0].P)))
	appendDisc(buf, float32(smooth[0].X), float32(smooth[0].Y), firstRad, r, g, b, a, 10)

	var prevNX, prevNY float32
	hasPrevN := false
	for i := 0; i < n-1; i++ {
		p0 := smooth[i]
		p1 := smooth[i+1]
		dx := float32(p1.X - p0.X)
		dy := float32(p1.Y - p0.Y)
		dist := float32(math.Hypot(float64(dx), float64(dy)))
		if dist < 1e-5 {
			continue
		}
		nx := -dy / dist
		ny := dx / dist

		n0x, n0y := nx, ny
		if hasPrevN {
			mx := prevNX + nx
			my := prevNY + ny
			ml := float32(math.Hypot(float64(mx), float64(my)))
			if ml > 0.25 {
				n0x, n0y = mx/ml, my/ml
			}
		}

		n1x, n1y := nx, ny
		if i+2 < n {
			p2 := smooth[i+2]
			dx2 := float32(p2.X - p1.X)
			dy2 := float32(p2.Y - p1.Y)
			d2 := float32(math.Hypot(float64(dx2), float64(dy2)))
			if d2 >= 1e-5 {
				nx2 := -dy2 / d2
				ny2 := dx2 / d2
				mx := nx + nx2
				my := ny + ny2
				ml := float32(math.Hypot(float64(mx), float64(my)))
				if ml > 0.25 {
					n1x, n1y = mx/ml, my/ml
				}
			}
		}

		r0 := float32(max(0.4, baseRadius*pressureRadiusFactor(p0.P)))
		r1 := float32(max(0.4, baseRadius*pressureRadiusFactor(p1.P)))

		x0, y0 := float32(p0.X), float32(p0.Y)
		x1, y1 := float32(p1.X), float32(p1.Y)

		p0L := gpuStrokeVertex{X: x0, Y: y0, OffX: n0x * r0, OffY: n0y * r0, R: r, G: g, B: b, A: a}
		p0R := gpuStrokeVertex{X: x0, Y: y0, OffX: -n0x * r0, OffY: -n0y * r0, R: r, G: g, B: b, A: a}
		p1L := gpuStrokeVertex{X: x1, Y: y1, OffX: n1x * r1, OffY: n1y * r1, R: r, G: g, B: b, A: a}
		p1R := gpuStrokeVertex{X: x1, Y: y1, OffX: -n1x * r1, OffY: -n1y * r1, R: r, G: g, B: b, A: a}

		appendStrokeVertex(buf, p0L)
		appendStrokeVertex(buf, p0R)
		appendStrokeVertex(buf, p1L)
		appendStrokeVertex(buf, p1L)
		appendStrokeVertex(buf, p0R)
		appendStrokeVertex(buf, p1R)

		prevNX, prevNY = nx, ny
		hasPrevN = true
	}

	last := smooth[n-1]
	lastRad := float32(max(0.4, baseRadius*pressureRadiusFactor(last.P)))
	appendDisc(buf, float32(last.X), float32(last.Y), lastRad, r, g, b, a, 10)
}

func tessellateScreenStroke(buf *[]byte, pts []core.CanvasStrokePoint, baseRadiusPx float64, r, g, b, a float32) {
	tessellateStroke(buf, pts, baseRadiusPx, 6.0, r, g, b, a)
}

func appendRing(buf *[]byte, cx, cy, rad, thickness float32, r, g, b, a float32, segs int) {
	if segs < 16 {
		segs = 16
	}
	halfT := max(float32(0.5), thickness*0.5)
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		x0 := cx + rad*float32(math.Cos(a0))
		y0 := cy + rad*float32(math.Sin(a0))
		x1 := cx + rad*float32(math.Cos(a1))
		y1 := cy + rad*float32(math.Sin(a1))
		appendQuadRibbon(buf, x0, y0, halfT, x1, y1, halfT, r, g, b, a)
	}
}

func appendFilledRect(buf *[]byte, x, y, w, h float32, r, g, b, a float32) {
	v0 := gpuStrokeVertex{X: x, Y: y, OffX: 0, OffY: 0, R: r, G: g, B: b, A: a}
	v1 := gpuStrokeVertex{X: x + w, Y: y, OffX: 0, OffY: 0, R: r, G: g, B: b, A: a}
	v2 := gpuStrokeVertex{X: x + w, Y: y + h, OffX: 0, OffY: 0, R: r, G: g, B: b, A: a}
	v3 := gpuStrokeVertex{X: x, Y: y + h, OffX: 0, OffY: 0, R: r, G: g, B: b, A: a}
	appendStrokeVertex(buf, v0)
	appendStrokeVertex(buf, v1)
	appendStrokeVertex(buf, v2)
	appendStrokeVertex(buf, v0)
	appendStrokeVertex(buf, v2)
	appendStrokeVertex(buf, v3)
}

func appendStrokedRect(buf *[]byte, x, y, w, h, thickness float32, r, g, b, a float32) {
	halfT := max(float32(0.5), thickness*0.5)
	appendQuadRibbon(buf, x, y, halfT, x+w, y, halfT, r, g, b, a)
	appendQuadRibbon(buf, x+w, y, halfT, x+w, y+h, halfT, r, g, b, a)
	appendQuadRibbon(buf, x+w, y+h, halfT, x, y+h, halfT, r, g, b, a)
	appendQuadRibbon(buf, x, y+h, halfT, x, y, halfT, r, g, b, a)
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

func appendEdgeBezier(buf *[]byte, x0, y0, x1, y1, width float32, r, g, b, a float32, withArrow bool) {
	cx1, cy1, cx2, cy2 := edgeBezierControls(float64(x0), float64(y0), float64(x1), float64(y1))
	halfW := max(float32(0.75), width*0.5)
	const steps = 20
	ax, ay := float64(x0), float64(y0)
	var prevX, prevY float64
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		bx, by := cubicBezierPoint(float64(x0), float64(y0), cx1, cy1, cx2, cy2, float64(x1), float64(y1), t)
		appendQuadRibbon(buf, float32(ax), float32(ay), halfW, float32(bx), float32(by), halfW, r, g, b, a)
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
		appendStrokeVertex(buf, gpuStrokeVertex{X: float32(tipX), Y: float32(tipY), R: r, G: g, B: b, A: a})
		appendStrokeVertex(buf, gpuStrokeVertex{X: float32(lX), Y: float32(lY), R: r, G: g, B: b, A: a})
		appendStrokeVertex(buf, gpuStrokeVertex{X: float32(rX), Y: float32(rY), R: r, G: g, B: b, A: a})
	}
}
