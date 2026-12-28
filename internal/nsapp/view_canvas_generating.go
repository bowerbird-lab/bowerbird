package nsapp

import (
	"fmt"
	"hash/fnv"
	"image"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	aiASCIIPalette           = " .,:;-=+*x#%@"
	aiASCIIScrambleChars     = ".:;-=+*x#%/\\^~"
	aiASCIISampleCols        = 56
	aiASCIISampleRows        = 56
	aiASCIIFrameInterval     = 66 * time.Millisecond
	aiASCIIFieldCacheMaxSize = 32
)

var bayer4x4 = [4][4]float32{
	{0.0 / 16.0, 8.0 / 16.0, 2.0 / 16.0, 10.0 / 16.0},
	{12.0 / 16.0, 4.0 / 16.0, 14.0 / 16.0, 6.0 / 16.0},
	{3.0 / 16.0, 11.0 / 16.0, 1.0 / 16.0, 9.0 / 16.0},
	{15.0 / 16.0, 7.0 / 16.0, 13.0 / 16.0, 5.0 / 16.0},
}

func generatingOperationLabel(tr *i18n.Bundle, op string) string {
	switch op {
	case core.AIImageOpUpscale:
		return tr.T("canvas.opUpscale")
	case core.AIImageOpOutpaint:
		return tr.T("canvas.opOutpaint")
	case core.AIImageOpCutout:
		return tr.T("canvas.opCutout")
	case core.AIImageOpEdit:
		return tr.T("canvas.opEdit")
	case core.AIImageOpVideo:
		return tr.T("canvas.opVideo")
	default:
		return tr.T("canvas.aiGenerate")
	}
}

func formatGeneratingNodeTitle(tr *i18n.Bundle, n core.CanvasNode) string {
	status := tr.T("canvas.aiGenerating")
	opLabel := generatingOperationLabel(tr, n.Operation)
	prompt := strings.TrimSpace(n.Prompt)
	if prompt != "" && prompt != opLabel {
		return fmt.Sprintf("%s · %s · %s", status, opLabel, prompt)
	}
	return fmt.Sprintf("%s · %s", status, opLabel)
}

type asciiDensityField struct {
	cols      int
	rows      int
	srcAspect float64
	values    []float32
}

func asciiClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (f *asciiDensityField) sampleCover(u, v, targetAspect float64) float32 {
	if f == nil {
		return 0
	}
	if f.srcAspect > 0 && targetAspect > 0 {
		if f.srcAspect > targetAspect {
			u = 0.5 + (u-0.5)*(targetAspect/f.srcAspect)
		} else if f.srcAspect < targetAspect {
			v = 0.5 + (v-0.5)*(f.srcAspect/targetAspect)
		}
	}
	return f.sample(u, v)
}

func (f *asciiDensityField) sample(u, v float64) float32 {
	if f == nil || f.cols <= 0 || f.rows <= 0 || len(f.values) < f.cols*f.rows {
		return 0
	}
	cu := asciiClamp(u, 0, 1) * float64(f.cols-1)
	cv := asciiClamp(v, 0, 1) * float64(f.rows-1)
	x0 := int(math.Floor(cu))
	y0 := int(math.Floor(cv))
	x1 := min(x0+1, f.cols-1)
	y1 := min(y0+1, f.rows-1)
	fx := float32(cu - float64(x0))
	fy := float32(cv - float64(y0))
	v00 := f.values[y0*f.cols+x0]
	v10 := f.values[y0*f.cols+x1]
	v01 := f.values[y1*f.cols+x0]
	v11 := f.values[y1*f.cols+x1]
	top := v00*(1-fx) + v10*fx
	bot := v01*(1-fx) + v11*fx
	return top*(1-fy) + bot*fy
}

var (
	asciiFieldCacheMu sync.Mutex
	asciiFieldCache   = map[string]*asciiDensityField{}
)

func loadASCIIFieldFromImage(path string) (*asciiDensityField, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, os.ErrNotExist
	}
	asciiFieldCacheMu.Lock()
	if cached, ok := asciiFieldCache[path]; ok {
		asciiFieldCacheMu.Unlock()
		return cached, nil
	}
	asciiFieldCacheMu.Unlock()

	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	field := buildASCIIFieldFromImage(src, aiASCIISampleCols, aiASCIISampleRows)
	if field == nil {
		return nil, os.ErrInvalid
	}

	asciiFieldCacheMu.Lock()
	if len(asciiFieldCache) >= aiASCIIFieldCacheMaxSize {
		clear(asciiFieldCache)
	}
	asciiFieldCache[path] = field
	asciiFieldCacheMu.Unlock()
	return field, nil
}

func buildASCIIFieldFromImage(src image.Image, cols, rows int) *asciiDensityField {
	if src == nil || cols <= 0 || rows <= 0 {
		return nil
	}
	b := src.Bounds()
	bw, bh := b.Dx(), b.Dy()
	if bw <= 0 || bh <= 0 {
		return nil
	}

	raw := make([]float32, cols*rows)
	for r := 0; r < rows; r++ {
		y0 := b.Min.Y + (r*bh)/rows
		y1 := b.Min.Y + ((r+1)*bh)/rows
		if y1 <= y0 {
			y1 = min(y0+1, b.Max.Y)
		}
		for c := 0; c < cols; c++ {
			x0 := b.Min.X + (c*bw)/cols
			x1 := b.Min.X + ((c+1)*bw)/cols
			if x1 <= x0 {
				x1 = min(x0+1, b.Max.X)
			}
			var sumLum float64
			var count int
			stepY := max(1, (y1-y0)/3)
			stepX := max(1, (x1-x0)/3)
			for y := y0; y < y1; y += stepY {
				for x := x0; x < x1; x += stepX {
					cr, cg, cb, ca := src.At(x, y).RGBA()
					alpha := float64(ca) / 65535.0
					lum := (0.299*float64(cr) + 0.587*float64(cg) + 0.114*float64(cb)) / 65535.0
					lum = lum*alpha + (1.0 - alpha)
					sumLum += lum
					count++
				}
			}
			if count == 0 {
				raw[r*cols+c] = 0
				continue
			}
			avgLum := sumLum / float64(count)
			raw[r*cols+c] = float32(asciiClamp(1.0-avgLum, 0, 1))
		}
	}

	sorted := slices.Clone(raw)
	slices.Sort(sorted)
	lo := sorted[len(sorted)/20]
	hi := sorted[(len(sorted)*19)/20]
	span := hi - lo
	if span > 0.08 {
		for i, v := range raw {
			norm := (v - lo) / span
			if norm < 0 {
				norm = 0
			} else if norm > 1 {
				norm = 1
			}
			raw[i] = float32(math.Pow(float64(norm), 0.92))
		}
	}

	return &asciiDensityField{
		cols:      cols,
		rows:      rows,
		srcAspect: float64(bw) / float64(bh),
		values:    raw,
	}
}

func resolveFirstGeneratingRefItemID(engine *CanvasEngine, n core.CanvasNode) string {
	refNodeIDs := n.RefNodeIDs
	if len(refNodeIDs) == 0 && n.RefNodeID != "" {
		refNodeIDs = []string{n.RefNodeID}
	}
	if engine != nil {
		for _, rid := range refNodeIDs {
			rn, ok := engine.NodeByID(rid)
			if !ok {
				continue
			}
			if rn.Kind == core.CanvasNodeKindSubject && len(rn.SubjectItemIDs) > 0 {
				for _, sid := range rn.SubjectItemIDs {
					if strings.TrimSpace(sid) != "" {
						return strings.TrimSpace(sid)
					}
				}
			}
			if rn.ItemID != "" && (rn.MediaType == "" || rn.MediaType == "image") {
				return rn.ItemID
			}
		}
	}
	for _, itemID := range n.RefItemIDs {
		if strings.TrimSpace(itemID) != "" {
			return strings.TrimSpace(itemID)
		}
	}
	return ""
}

func resolveGeneratingRefImagePath(ws *Workspace, itemID string) string {
	if ws == nil || strings.TrimSpace(itemID) == "" {
		return ""
	}
	it, ok := ws.CanvasItemByID(itemID)
	if !ok {
		return ""
	}
	if thumb := strings.TrimSpace(ws.ItemImagePathCached(it)); thumb != "" {
		if _, err := os.Stat(thumb); err == nil {
			return thumb
		}
	}
	orig := strings.TrimSpace(it.FilePath)
	if orig == "" && it.ItemPath != "" && it.Filename != "" {
		orig = filepath.Join(it.ItemPath, it.Filename)
	}
	return orig
}

func asciiSeedHash(s string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))
	v := h.Sum64()
	if v == 0 {
		v = 0x9e3779b97f4a7c15
	}
	return v
}

func asciiCellHash(seed uint64, col, row, step uint64) uint64 {
	x := seed ^ (col * 0x9e3779b97f4a7c15) ^ (row * 0xbf58476d1ce4e5b9) ^ (step * 0x94d049bb133111eb)
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return x
}

func smoothNoise2D(seed uint64, x, y float64) float64 {
	xi := int64(math.Floor(x))
	yi := int64(math.Floor(y))
	fx := x - float64(xi)
	fy := y - float64(yi)
	ux := fx * fx * (3.0 - 2.0*fx)
	uy := fy * fy * (3.0 - 2.0*fy)

	hashCorner := func(cx, cy int64) float64 {
		h := asciiCellHash(seed, uint64(cx), uint64(cy), 1)
		return float64(h&0xffff) / 65535.0
	}
	v00 := hashCorner(xi, yi)
	v10 := hashCorner(xi+1, yi)
	v01 := hashCorner(xi, yi+1)
	v11 := hashCorner(xi+1, yi+1)

	top := v00*(1-ux) + v10*ux
	bot := v01*(1-ux) + v11*ux
	return top*(1-uy) + bot*uy
}

func evalProceduralASCIIDensity(seed uint64, u, v, t float64) float64 {
	phaseA := float64(seed&0xff) * 0.04
	phaseB := float64((seed>>8)&0xff) * 0.04
	driftX := t * 0.28
	driftY := -t * 0.36

	n1 := smoothNoise2D(seed, u*3.1+driftX+phaseA, v*3.1+driftY+phaseB)
	n2 := smoothNoise2D(seed^0x517cc1b727220a95, u*6.2-driftX*1.25+phaseB, v*6.2+driftY*1.15+phaseA)
	ridge := 0.5 + 0.5*math.Sin((u*0.85+v*1.45)*math.Pi*1.45-t*1.45+phaseA)

	base := n1*0.56 + n2*0.26 + ridge*0.24
	val := (base - 0.28) * 1.55
	return asciiClamp(val, 0, 1)
}

func smoothstepF64(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := asciiClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func asciiGridDimensions(nodeW, nodeH float64) (int, int) {
	if nodeW <= 0 {
		nodeW = 320
	}
	if nodeH <= 0 {
		nodeH = 320
	}
	cols := int(math.Round(nodeW / 5.4))
	rows := int(math.Round(nodeH / 8.8))
	cols = max(24, min(cols, 68))
	rows = max(20, min(rows, 56))
	return cols, rows
}

func evalTopDownWaterRipple(u, v, t float64) (float64, float64) {
	vCurved := v - 0.04*math.Sin(u*math.Pi)

	pos1 := math.Mod(t*0.56, 1.50) - 0.25
	dist1 := vCurved - pos1
	env1 := math.Exp(-dist1 * dist1 * 26.0)
	wave1 := math.Sin(dist1*26.0) * env1

	pos2 := math.Mod(t*0.56+0.75, 1.50) - 0.25
	dist2 := vCurved - pos2
	env2 := math.Exp(-dist2 * dist2 * 22.0)
	wave2 := math.Sin(dist2*20.0) * env2 * 0.55

	ripple := wave1 + wave2
	env := asciiClamp(env1+env2*0.55, 0, 1)
	return ripple, env
}

type asciiDrawScratch struct {
	densities  []float64
	rippleEnvs []float64
	mainBuf    []byte
	redBuf     []byte
	greenBuf   []byte
	blueBuf    []byte
	chW        float32
	hasChW     bool
}

func fillTrimmedASCIIRow(d *nsgocore.Drawing, buf []byte, baseX, y, chW float32, font nsgocore.Font) {
	start := 0
	for start < len(buf) && buf[start] == ' ' {
		start++
	}
	if start >= len(buf) {
		return
	}
	end := len(buf)
	for end > start && buf[end-1] == ' ' {
		end--
	}
	d.FillText(string(buf[start:end]), baseX+float32(start)*chW, y, font)
}

func (s *asciiDrawScratch) reset(cols, rows int) {
	total := cols * rows
	if cap(s.densities) < total {
		s.densities = make([]float64, total)
	} else {
		s.densities = s.densities[:total]
	}
	if cap(s.rippleEnvs) < total {
		s.rippleEnvs = make([]float64, total)
	} else {
		s.rippleEnvs = s.rippleEnvs[:total]
	}
	if cap(s.mainBuf) < cols {
		s.mainBuf = make([]byte, cols)
	} else {
		s.mainBuf = s.mainBuf[:cols]
	}
	if cap(s.redBuf) < cols {
		s.redBuf = make([]byte, cols)
	} else {
		s.redBuf = s.redBuf[:cols]
	}
	if cap(s.greenBuf) < cols {
		s.greenBuf = make([]byte, cols)
	} else {
		s.greenBuf = s.greenBuf[:cols]
	}
	if cap(s.blueBuf) < cols {
		s.blueBuf = make([]byte, cols)
	} else {
		s.blueBuf = s.blueBuf[:cols]
	}
}

func drawGeneratingASCIIMatrix(
	d *nsgocore.Drawing,
	sz nsgocore.Size,
	nodeW, nodeH float64,
	field *asciiDensityField,
	seed uint64,
	t float64,
	surface nsgocore.Color,
	ink nsgocore.Color,
	dark bool,
	scratch *asciiDrawScratch,
) {
	w := float64(sz.Width)
	h := float64(sz.Height)
	if w < 12 || h < 12 {
		return
	}

	d.SetFillColor(surface)
	d.FillRect(0, 0, float32(w), float32(h))

	cols, rows := asciiGridDimensions(nodeW, nodeH)

	const refFontSize = float32(12.0)
	font := nsgocore.Font{
		Family: ui.Mono,
		Size:   nsgocore.Points(refFontSize),
		Weight: ui.Medium,
	}
	d.SetTextAlign(nsgocore.TextAlignLeft)
	d.SetTextBaseline(nsgocore.BaselineTop)

	if scratch == nil {
		scratch = &asciiDrawScratch{}
	}
	chW := float32(refFontSize * 0.60)
	if scratch.hasChW {
		chW = scratch.chW
	} else {
		measured := d.MeasureText("MMMMMMMM", font)
		if measured > 0 {
			chW = measured / 8.0
			scratch.chW = chW
			scratch.hasChW = true
		}
	}
	chH := refFontSize * 0.96

	gridW := float64(cols) * float64(chW)
	gridH := float64(rows) * float64(chH)
	if gridW <= 0 || gridH <= 0 {
		return
	}

	const overscan = 1.018
	scaleX := float32((w / gridW) * overscan)
	scaleY := float32((h / gridH) * overscan)
	offX := float32((w - gridW*float64(scaleX)) * 0.5)
	offY := float32((h - gridH*float64(scaleY)) * 0.5)

	targetAspect := w / h
	if nodeW > 0 && nodeH > 0 {
		targetAspect = nodeW / nodeH
	}

	scratch.reset(cols, rows)
	densities := scratch.densities
	rippleEnvs := scratch.rippleEnvs
	for r := 0; r < rows; r++ {
		v := 0.5
		if rows > 1 {
			v = float64(r) / float64(rows-1)
		}
		for c := 0; c < cols; c++ {
			u := 0.5
			if cols > 1 {
				u = float64(c) / float64(cols-1)
			}
			ripple, rEnv := evalTopDownWaterRipple(u, v, t)
			rippleEnvs[r*cols+c] = rEnv

			var base float64
			if field != nil {
				sampleU := u + ripple*0.014*math.Sin(u*6.0+t*1.8)
				sampleV := v - ripple*0.026
				base = float64(field.sampleCover(sampleU, sampleV, targetAspect))
			} else {
				base = evalProceduralASCIIDensity(seed, u, v-ripple*0.03, t)
			}

			dither := (float64(bayer4x4[r&3][c&3]) - 0.5) * 0.14
			densities[r*cols+c] = asciiClamp(base+ripple*0.21+rEnv*0.06+dither, 0, 1)
		}
	}

	redAlpha := float32(0.46)
	greenAlpha := float32(0.36)
	blueAlpha := float32(0.46)
	inkAlpha := float32(0.90)
	if dark {
		redAlpha = 0.58
		greenAlpha = 0.46
		blueAlpha = 0.58
		inkAlpha = 0.92
	}
	redCol := ui.Alpha(nsgocore.RGB(0xFF3B5C), redAlpha)
	greenCol := ui.Alpha(nsgocore.RGB(0x16C47F), greenAlpha)
	blueCol := ui.Alpha(nsgocore.RGB(0x2B7FFF), blueAlpha)
	mainCol := ui.Alpha(ink, inkAlpha)

	baseDX := chW * 0.28
	baseDY := chH * 0.12

	paletteLen := len(aiASCIIPalette)
	scrambleLen := len(aiASCIIScrambleChars)
	stepBase := uint64(math.Floor(t * 10.0))

	mainBuf := scratch.mainBuf
	redBuf := scratch.redBuf
	greenBuf := scratch.greenBuf
	blueBuf := scratch.blueBuf

	d.Save()
	d.Translate(offX, offY)
	d.Scale(scaleX, scaleY)

	for r := 0; r < rows; r++ {
		v := 0.5
		if rows > 1 {
			v = float64(r) / float64(rows-1)
		}
		ny := v*2.0 - 1.0
		rowRipple, rowEnv := evalTopDownWaterRipple(0.5, v, t)

		hasMain := false
		hasRed := false
		hasGreen := false
		hasBlue := false

		for c := 0; c < cols; c++ {
			u := 0.5
			if cols > 1 {
				u = float64(c) / float64(cols-1)
			}
			nx := u*2.0 - 1.0

			dens := densities[r*cols+c]
			rEnv := rippleEnvs[r*cols+c]
			idx := int(math.Round(dens * float64(paletteLen-1)))
			idx = max(0, min(idx, paletteLen-1))

			cellStep := stepBase + (uint64(c*3+r*5) & 3)
			hVal := asciiCellHash(seed, uint64(c), uint64(r), cellStep)

			ch := aiASCIIPalette[idx]
			scrambleThreshold := uint64(9 + int(rEnv*14))
			if idx > 0 {
				roll := hVal % 100
				if roll < scrambleThreshold {
					shift := int((hVal>>8)%5) - 2
					nIdx := max(1, min(paletteLen-1, idx+shift))
					ch = aiASCIIPalette[nIdx]
				} else if roll < scrambleThreshold+4 {
					ch = aiASCIIScrambleChars[int((hVal>>16)%uint64(scrambleLen))]
				}
			} else if dens > 0.045 && (hVal%100) < uint64(3+int(rEnv*6)) {
				ch = '.'
			}

			mainBuf[c] = ch
			if ch != ' ' {
				hasMain = true
			}

			left := densities[r*cols+max(0, c-1)]
			right := densities[r*cols+min(cols-1, c+1)]
			up := densities[max(0, r-1)*cols+c]
			down := densities[min(rows-1, r+1)*cols+c]
			grad := math.Abs(right-left) + math.Abs(down-up)

			radial := math.Hypot(nx, ny)
			boxEdge := max(math.Abs(nx), math.Abs(ny))
			perimeter := smoothstepF64(0.46, 0.98, max(boxEdge, radial*0.86))
			dispWeight := asciiClamp(perimeter*0.82+smoothstepF64(0.24, 0.72, grad)*0.68+rEnv*0.52, 0, 1)

			redCh := byte(' ')
			greenCh := byte(' ')
			blueCh := byte(' ')
			if ch != ' ' && dispWeight > 0.24 {
				if nx <= 0.35 || grad > 0.32 || rEnv > 0.45 || ((hVal>>24)&3) == 0 {
					redCh = ch
					hasRed = true
				}
				if nx >= -0.35 || grad > 0.32 || rEnv > 0.45 || ((hVal>>26)&3) == 1 {
					blueCh = ch
					hasBlue = true
				}
				if math.Abs(ny) > 0.42 || grad > 0.44 || rEnv > 0.62 || ((hVal>>28)&7) == 0 {
					greenCh = ch
					hasGreen = true
				}
			}
			redBuf[c] = redCh
			greenBuf[c] = greenCh
			blueBuf[c] = blueCh
		}

		rowDispBoost := float32(0.85 + rowEnv*0.55)
		dx := baseDX * rowDispBoost
		dy := baseDY * rowDispBoost

		rowX := float32(rowRipple * float64(chW) * 0.42)
		rowY := float32(r)*chH + float32(rowRipple*float64(chH)*0.28)

		if hasRed {
			d.SetFillColor(redCol)
			fillTrimmedASCIIRow(d, redBuf, rowX-dx, rowY-dy, chW, font)
		}
		if hasGreen {
			d.SetFillColor(greenCol)
			fillTrimmedASCIIRow(d, greenBuf, rowX+dx*0.35, rowY+dy*1.15, chW, font)
		}
		if hasBlue {
			d.SetFillColor(blueCol)
			fillTrimmedASCIIRow(d, blueBuf, rowX+dx, rowY+dy*0.45, chW, font)
		}
		if hasMain {
			d.SetFillColor(mainCol)
			fillTrimmedASCIIRow(d, mainBuf, rowX, rowY, chW, font)
		}
	}

	d.Restore()
}

func renderCanvasGeneratingNode(
	cx *nsgocore.Scope,
	ws *Workspace,
	colors ui.Colors,
	key canvasNodeContentKey,
) nsgocore.Node {
	phase := nsgocore.NewSignal(cx, 0.0)
	refField := nsgocore.NewSignal[*asciiDensityField](cx, nil)
	seed := asciiSeedHash(key.id + "|" + key.prompt)

	disposed := false
	var stopAnim func()
	stopAnimation := func() {
		if stopAnim != nil {
			stopAnim()
			stopAnim = nil
		}
	}
	cx.Cleanup(func() {
		disposed = true
		stopAnimation()
	})

	refPath := resolveGeneratingRefImagePath(ws, key.refItemID)
	if refPath != "" {
		go func(p string) {
			field, err := loadASCIIFieldFromImage(p)
			if err != nil || field == nil {
				return
			}
			apply := func() {
				if !disposed {
					refField.Set(field)
				}
			}
			if ws != nil {
				ws.postUI(apply)
			} else {
				apply()
			}
		}(refPath)
	}

	resolveMotionMode := func() appui.MotionMode {
		if ws != nil {
			return ws.MotionMode()
		}
		return appui.MotionDefault
	}

	cx.Effect(func() {
		reduced := appui.ResolveReducedMotion(cx, resolveMotionMode, nil)
		stopAnimation()
		if reduced {
			phase.Set(0.0)
			return
		}
		var startAt time.Time
		var lastEmit time.Time
		var tick func(at time.Time)
		tick = func(at time.Time) {
			if disposed {
				stopAnim = nil
				return
			}
			if startAt.IsZero() {
				startAt = at
				lastEmit = at
			}
			if at.Sub(lastEmit) >= aiASCIIFrameInterval {
				lastEmit = at
				elapsed := at.Sub(startAt).Seconds()
				if elapsed > 3600 {
					startAt = at
					elapsed = 0
				}
				phase.Set(elapsed)
			}
			stopAnim = cx.RequestAnimationFrame(tick)
		}
		stopAnim = cx.RequestAnimationFrame(tick)
	})

	var scratch asciiDrawScratch
	return nsgocore.View{
		TestID:        "canvas-generating-" + key.id,
		PointerEvents: nsgocore.PointerEventsNone,
		Style: ui.FillRest.Merge(nsgocore.Style{
			Overflow: nsgocore.Hidden,
		}),
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{Background: colors.Surface()}
		},
		Children: []nsgocore.Node{
			nsgocore.Canvas{
				TestID: "canvas-generating-ascii-" + key.id,
				Style:  ui.FillRest,
				Draw: func(d *nsgocore.Drawing, sz nsgocore.Size) {
					t := phase.Get()
					f := refField.Get()
					drawGeneratingASCIIMatrix(d, sz, key.nodeW, key.nodeH, f, seed, t, colors.Surface(), colors.Text(), cx.Dark(), &scratch)
				},
			},
		},
	}
}
