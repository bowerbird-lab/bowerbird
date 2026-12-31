package wasmplugin

import (
	"encoding/binary"
	"math"
	"strconv"
	"strings"
)

const CapsuleStride = 28

type BrushPoint struct {
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Pressure float64 `json:"p"`
}

type BrushStroke struct {
	Color   string       `json:"color"`
	Width   float64      `json:"width"`
	Opacity float64      `json:"opacity"`
	Points  []BrushPoint `json:"points"`
}

type BrushEngine struct {
	Color                 string
	Width                 float64
	Opacity               float64
	StabilizationEnabled  bool
	StabilizationStrength float64
	PreserveCorners       bool

	strokes   []BrushStroke
	active    *BrushStroke
	undoStack [][]BrushStroke
	redoStack [][]BrushStroke
	smoothX   float64
	smoothY   float64
	hasSmooth bool
}

func NewBrushEngine() *BrushEngine {
	return &BrushEngine{
		Color:                 "#EF4444",
		Width:                 6.0,
		Opacity:               1.0,
		StabilizationEnabled:  true,
		StabilizationStrength: 45,
		PreserveCorners:       true,
	}
}

func cloneStrokes(src []BrushStroke) []BrushStroke {
	out := make([]BrushStroke, len(src))
	for i, s := range src {
		pts := make([]BrushPoint, len(s.Points))
		copy(pts, s.Points)
		s.Points = pts
		out[i] = s
	}
	return out
}

func (e *BrushEngine) pushUndo() {
	e.undoStack = append(e.undoStack, cloneStrokes(e.strokes))
	if len(e.undoStack) > 64 {
		e.undoStack = e.undoStack[len(e.undoStack)-64:]
	}
	e.redoStack = nil
}

func (e *BrushEngine) BeginStroke(wx, wy, pressure float64) {
	if pressure <= 0 {
		pressure = 0.5
	}
	e.smoothX = wx
	e.smoothY = wy
	e.hasSmooth = true
	e.active = &BrushStroke{
		Color:   e.Color,
		Width:   e.Width,
		Opacity: e.Opacity,
		Points:  []BrushPoint{{X: wx, Y: wy, Pressure: pressure}},
	}
}

func (e *BrushEngine) AppendPoint(wx, wy, pressure float64) bool {
	if e.active == nil {
		return false
	}
	if pressure <= 0 {
		pressure = 0.5
	}
	nx, ny := wx, wy
	if e.StabilizationEnabled && e.hasSmooth && e.StabilizationStrength > 0 {
		strength := math.Max(0, math.Min(100, e.StabilizationStrength)) / 100.0
		alpha := 1.0 - strength*0.82
		if e.PreserveCorners && len(e.active.Points) >= 2 {
			prev := e.active.Points[len(e.active.Points)-1]
			prev2 := e.active.Points[len(e.active.Points)-2]
			v1x, v1y := prev.X-prev2.X, prev.Y-prev2.Y
			v2x, v2y := wx-prev.X, wy-prev.Y
			l1, l2 := math.Hypot(v1x, v1y), math.Hypot(v2x, v2y)
			if l1 > 1 && l2 > 1 {
				cos := (v1x*v2x + v1y*v2y) / (l1 * l2)
				if cos < 0.25 {
					alpha = math.Min(1.0, alpha+0.45)
				}
			}
		}
		e.smoothX = e.smoothX + (wx-e.smoothX)*alpha
		e.smoothY = e.smoothY + (wy-e.smoothY)*alpha
		nx, ny = e.smoothX, e.smoothY
	}
	last := e.active.Points[len(e.active.Points)-1]
	if math.Hypot(nx-last.X, ny-last.Y) < 0.75 {
		return false
	}
	e.active.Points = append(e.active.Points, BrushPoint{X: nx, Y: ny, Pressure: pressure})
	return true
}

func (e *BrushEngine) BeginStrokeCapsule(wx, wy, pressure float64) [CapsuleStride]byte {
	e.BeginStroke(wx, wy, pressure)
	var out [CapsuleStride]byte
	rgba := parseHexRGBA(e.Color, e.Opacity)
	p := e.active.Points[0]
	r := float32(math.Max(0.5, e.Width*0.5) * pressureRadiusScale(p.Pressure))
	writeCapsuleBytes(out[:], float32(p.X), float32(p.Y), float32(p.X), float32(p.Y), r, r, rgba)
	return out
}

func (e *BrushEngine) AppendPointCapsule(wx, wy, pressure float64) ([CapsuleStride]byte, bool) {
	var out [CapsuleStride]byte
	if !e.AppendPoint(wx, wy, pressure) || e.active == nil {
		return out, false
	}
	pts := e.active.Points
	n := len(pts)
	if n < 2 {
		return out, false
	}
	a := pts[n-2]
	b := pts[n-1]
	rgba := parseHexRGBA(e.active.Color, e.active.Opacity)
	halfW := math.Max(0.5, e.active.Width*0.5)
	r0 := float32(halfW * pressureRadiusScale(a.Pressure))
	r1 := float32(halfW * pressureRadiusScale(b.Pressure))
	writeCapsuleBytes(out[:], float32(a.X), float32(a.Y), float32(b.X), float32(b.Y), r0, r1, rgba)
	return out, true
}

func (e *BrushEngine) EndStrokeCapsules() ([]byte, bool) {
	if e.active == nil {
		return nil, false
	}
	finished := *e.active
	if !e.EndStroke() {
		return nil, false
	}
	var buf []byte
	appendStrokeCapsules(&buf, finished)
	return buf, true
}

func (e *BrushEngine) EndStroke() bool {
	if e.active == nil {
		return false
	}
	e.pushUndo()
	e.strokes = append(e.strokes, *e.active)
	e.active = nil
	e.hasSmooth = false
	return true
}

func (e *BrushEngine) EraseAt(wx, wy, radius float64) bool {
	if len(e.strokes) == 0 {
		return false
	}
	if radius <= 0 {
		radius = 12
	}
	hit := false
	kept := make([]BrushStroke, 0, len(e.strokes))
	for _, s := range e.strokes {
		if strokeHitsCircle(s, wx, wy, radius+s.Width*0.5) {
			hit = true
			continue
		}
		kept = append(kept, s)
	}
	if !hit {
		return false
	}
	e.pushUndo()
	e.strokes = kept
	return true
}

func (e *BrushEngine) Clear() {
	if len(e.strokes) == 0 && e.active == nil {
		return
	}
	e.pushUndo()
	e.strokes = nil
	e.active = nil
}

func (e *BrushEngine) Undo() bool {
	if len(e.undoStack) == 0 {
		return false
	}
	e.redoStack = append(e.redoStack, cloneStrokes(e.strokes))
	e.strokes = e.undoStack[len(e.undoStack)-1]
	e.undoStack = e.undoStack[:len(e.undoStack)-1]
	return true
}

func (e *BrushEngine) Redo() bool {
	if len(e.redoStack) == 0 {
		return false
	}
	e.undoStack = append(e.undoStack, cloneStrokes(e.strokes))
	e.strokes = e.redoStack[len(e.redoStack)-1]
	e.redoStack = e.redoStack[:len(e.redoStack)-1]
	return true
}

func (e *BrushEngine) StrokeCount() int {
	n := len(e.strokes)
	if e.active != nil {
		n++
	}
	return n
}

func (e *BrushEngine) Strokes() []BrushStroke {
	return cloneStrokes(e.strokes)
}

func (e *BrushEngine) BuildCapsulesBuffer() []byte {
	var buf []byte
	for _, s := range e.strokes {
		appendStrokeCapsules(&buf, s)
	}
	if e.active != nil {
		appendStrokeCapsules(&buf, *e.active)
	}
	return buf
}

func pressureRadiusScale(p float64) float64 {
	if p <= 0 {
		return 0.65
	}
	if p > 1 {
		p = 1
	}
	return 0.28 + 0.92*math.Pow(p, 0.85)
}

func parseHexRGBA(hexStr string, opacity float64) [4]byte {
	s := strings.TrimPrefix(strings.TrimSpace(hexStr), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	var r, g, b uint8 = 239, 68, 68
	if len(s) == 6 {
		if v, err := strconv.ParseUint(s, 16, 32); err == nil {
			r = uint8(v >> 16)
			g = uint8(v >> 8)
			b = uint8(v)
		}
	}
	a := 1.0
	if opacity > 0 && opacity < 1 {
		a = opacity
	}
	return [4]byte{r, g, b, uint8(math.Round(a * 255))}
}

func writeCapsuleBytes(dst []byte, x0, y0, x1, y1, r0, r1 float32, rgba [4]byte) {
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

func appendCapsule(buf *[]byte, x0, y0, x1, y1, r0, r1 float32, rgba [4]byte) {
	n := len(*buf)
	if cap(*buf)-n < CapsuleStride {
		newCap := max(cap(*buf)*2, n+CapsuleStride*64)
		grown := make([]byte, n, newCap)
		copy(grown, *buf)
		*buf = grown
	}
	*buf = (*buf)[:n+CapsuleStride]
	writeCapsuleBytes((*buf)[n:], x0, y0, x1, y1, r0, r1, rgba)
}

func appendStrokeCapsules(buf *[]byte, s BrushStroke) {
	if len(s.Points) == 0 {
		return
	}
	rgba := parseHexRGBA(s.Color, s.Opacity)
	halfW := math.Max(0.5, s.Width*0.5)
	if len(s.Points) == 1 {
		p := s.Points[0]
		r := float32(halfW * pressureRadiusScale(p.Pressure))
		appendCapsule(buf, float32(p.X), float32(p.Y), float32(p.X), float32(p.Y), r, r, rgba)
		return
	}
	for i := 0; i < len(s.Points)-1; i++ {
		a := s.Points[i]
		b := s.Points[i+1]
		r0 := float32(halfW * pressureRadiusScale(a.Pressure))
		r1 := float32(halfW * pressureRadiusScale(b.Pressure))
		appendCapsule(buf, float32(a.X), float32(a.Y), float32(b.X), float32(b.Y), r0, r1, rgba)
	}
}

func strokeHitsCircle(s BrushStroke, cx, cy, r float64) bool {
	if len(s.Points) == 0 {
		return false
	}
	if len(s.Points) == 1 {
		return math.Hypot(cx-s.Points[0].X, cy-s.Points[0].Y) <= r
	}
	for i := 0; i < len(s.Points)-1; i++ {
		a, b := s.Points[i], s.Points[i+1]
		dx, dy := b.X-a.X, b.Y-a.Y
		l2 := dx*dx + dy*dy
		t := 0.0
		if l2 > 1e-6 {
			t = ((cx-a.X)*dx + (cy-a.Y)*dy) / l2
			if t < 0 {
				t = 0
			} else if t > 1 {
				t = 1
			}
		}
		if math.Hypot(cx-(a.X+t*dx), cy-(a.Y+t*dy)) <= r {
			return true
		}
	}
	return false
}
