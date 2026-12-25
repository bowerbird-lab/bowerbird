package drag

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"
	"sync"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

const (
	FileIconPreviewWidth  = 108
	FileIconPreviewHeight = 128
)

var (
	previewBoldFontOnce sync.Once
	previewBoldFont     *opentype.Font
)

func loadPreviewBoldFont() *opentype.Font {
	previewBoldFontOnce.Do(func() {
		previewBoldFont, _ = opentype.Parse(gobold.TTF)
	})
	return previewBoldFont
}

func normalizeFileIconLabel(label string) string {
	s := strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(label), "."))
	if s == "" {
		return ""
	}
	runes := []rune(s)
	if len(runes) > 6 {
		return string(runes[:5]) + "…"
	}
	return s
}

func RenderFileIconPreview(label string, accent color.NRGBA) image.Image {
	if accent.A == 0 {
		accent = color.NRGBA{R: 0x6B, G: 0x72, B: 0x80, A: 0xFF}
	}
	label = normalizeFileIconLabel(label)

	const scale = 2
	cw := FileIconPreviewWidth * scale
	ch := FileIconPreviewHeight * scale
	dst := image.NewRGBA(image.Rect(0, 0, cw, ch))

	docX := 24.0
	docY := 14.0
	docW := 168.0
	docH := 200.0
	radius := 24.0
	fold := 48.0

	drawRoundedFoldedShadow(dst, docX, docY+10.0, docW, docH, radius, fold)
	drawRoundedFoldedBody(dst, docX, docY, docW, docH, radius, fold, accent)
	drawFoldCreaseAndEar(dst, docX, docY, docW, fold)

	lineCol := color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x52}
	lineX := docX + 26
	lineH := 10.0
	if label == "" {
		fillRoundedRect(dst, lineX, docY+74, 88, lineH, lineH/2, lineCol)
		fillRoundedRect(dst, lineX, docY+102, 114, lineH, lineH/2, lineCol)
		fillRoundedRect(dst, lineX, docY+130, 76, lineH, lineH/2, lineCol)
	} else {
		fillRoundedRect(dst, lineX, docY+66, 72, lineH, lineH/2, lineCol)
		fillRoundedRect(dst, lineX, docY+90, 100, lineH, lineH/2, lineCol)
		drawCenteredBoldText(dst, label, docX+docW/2, docY+docH*0.74, docW*0.80, 18, 46, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF})
	}

	out := image.NewRGBA(image.Rect(0, 0, FileIconPreviewWidth, FileIconPreviewHeight))
	xdraw.CatmullRom.Scale(out, out.Bounds(), dst, dst.Bounds(), draw.Src, nil)
	return out
}

func foldedDocSignedDistance(px, py, x, y, w, h, r, fold float64) float64 {
	d := roundedRectDistance(px-x, py-y, w, h, r)
	clip := ((px - (x + w - fold)) - (py - y)) * math.Sqrt2 * 0.5
	if clip > d {
		return clip
	}
	return d
}

func drawRoundedFoldedShadow(dst *image.RGBA, x, y, w, h, r, fold float64) {
	b := dst.Bounds()
	const spread = 16.0
	minX := max(b.Min.X, int(math.Floor(x-spread)))
	maxX := min(b.Max.X, int(math.Ceil(x+w+spread)))
	minY := max(b.Min.Y, int(math.Floor(y-spread)))
	maxY := min(b.Max.Y, int(math.Ceil(y+h+spread)))
	mask := image.NewAlpha(image.Rect(minX, minY, maxX, maxY))
	for py := minY; py < maxY; py++ {
		for px := minX; px < maxX; px++ {
			sd := foldedDocSignedDistance(float64(px)+0.5, float64(py)+0.5, x, y, w, h, r, fold)
			if sd >= spread {
				continue
			}
			var a float64
			if sd <= 0 {
				a = 0.22
			} else {
				t := 1.0 - sd/spread
				a = 0.22 * t * t
			}
			mask.SetAlpha(px, py, color.Alpha{A: uint8(math.Round(a * 255))})
		}
	}
	draw.DrawMask(dst, mask.Bounds(), image.NewUniform(color.NRGBA{0, 0, 0, 255}), image.Point{}, mask, mask.Bounds().Min, draw.Over)
}

func drawRoundedFoldedBody(dst *image.RGBA, x, y, w, h, r, fold float64, accent color.NRGBA) {
	b := dst.Bounds()
	minX := max(b.Min.X, int(math.Floor(x-2)))
	maxX := min(b.Max.X, int(math.Ceil(x+w+2)))
	minY := max(b.Min.Y, int(math.Floor(y-2)))
	maxY := min(b.Max.Y, int(math.Ceil(y+h+2)))
	rect := image.Rect(minX, minY, maxX, maxY)
	fillMask := image.NewAlpha(rect)
	rimMask := image.NewAlpha(rect)
	for py := minY; py < maxY; py++ {
		for px := minX; px < maxX; px++ {
			sd := foldedDocSignedDistance(float64(px)+0.5, float64(py)+0.5, x, y, w, h, r, fold)
			cover := clampUnit(0.5 - sd)
			if cover == 0 {
				continue
			}
			fillMask.SetAlpha(px, py, color.Alpha{A: uint8(math.Round(cover * 255))})
			edge := cover * (1.0 - clampUnit(0.5-(sd+2.0)))
			if edge > 0 {
				rimMask.SetAlpha(px, py, color.Alpha{A: uint8(math.Round(edge * 44))})
			}
		}
	}
	draw.DrawMask(dst, rect, image.NewUniform(accent), image.Point{}, fillMask, rect.Min, draw.Over)
	draw.DrawMask(dst, rect, image.NewUniform(color.NRGBA{255, 255, 255, 255}), image.Point{}, rimMask, rect.Min, draw.Over)
}

func drawFoldCreaseAndEar(dst *image.RGBA, x, y, w, fold float64) {
	b := dst.Bounds()
	ex := float32(x + w - fold)
	ey := float32(y)
	f := float32(fold)
	earRadius := float32(16)

	var shadow vector.Rasterizer
	shadow.Reset(b.Dx(), b.Dy())
	shadow.MoveTo(ex, ey+f)
	shadow.LineTo(ex+f, ey+f)
	shadow.LineTo(ex+f, ey+f+10)
	shadow.LineTo(ex+4, ey+f+10)
	shadow.ClosePath()
	shadow.Draw(dst, b, image.NewUniform(color.NRGBA{0, 0, 0, 36}), image.Point{})

	var ear vector.Rasterizer
	ear.Reset(b.Dx(), b.Dy())
	ear.MoveTo(ex, ey)
	ear.LineTo(ex+f, ey+f)
	ear.LineTo(ex+earRadius, ey+f)
	ear.QuadTo(ex, ey+f, ex, ey+f-earRadius)
	ear.ClosePath()
	ear.Draw(dst, b, image.NewUniform(color.NRGBA{255, 255, 255, 92}), image.Point{})
}

func fillRoundedRect(dst *image.RGBA, x, y, w, h, r float64, col color.NRGBA) {
	b := dst.Bounds()
	minX := max(b.Min.X, int(math.Floor(x-2)))
	maxX := min(b.Max.X, int(math.Ceil(x+w+2)))
	minY := max(b.Min.Y, int(math.Floor(y-2)))
	maxY := min(b.Max.Y, int(math.Ceil(y+h+2)))
	rect := image.Rect(minX, minY, maxX, maxY)
	mask := image.NewAlpha(rect)
	for py := minY; py < maxY; py++ {
		for px := minX; px < maxX; px++ {
			sd := roundedRectDistance(float64(px)+0.5-x, float64(py)+0.5-y, w, h, r)
			cover := clampUnit(0.5 - sd)
			if cover > 0 {
				mask.SetAlpha(px, py, color.Alpha{A: uint8(math.Round(cover * 255))})
			}
		}
	}
	draw.DrawMask(dst, rect, image.NewUniform(col), image.Point{}, mask, rect.Min, draw.Over)
}

func drawCenteredBoldText(dst *image.RGBA, text string, centerX, centerY, maxWidth, minSize, maxSize float64, col color.NRGBA) {
	ft := loadPreviewBoldFont()
	if ft == nil || text == "" {
		return
	}
	var chosen font.Face
	var chosenAdvance fixed.Int26_6
	for size := maxSize; size >= minSize; size -= 2 {
		face, err := opentype.NewFace(ft, &opentype.FaceOptions{
			Size:    size,
			DPI:     72,
			Hinting: font.HintingFull,
		})
		if err != nil {
			continue
		}
		adv := font.MeasureString(face, text)
		if float64(adv)/64.0 <= maxWidth || size <= minSize {
			chosen = face
			chosenAdvance = adv
			break
		}
		_ = face.Close()
	}
	if chosen == nil {
		return
	}
	defer chosen.Close()

	metrics := chosen.Metrics()
	ascent := float64(metrics.Ascent) / 64.0
	descent := float64(metrics.Descent) / 64.0
	dotX := centerX - (float64(chosenAdvance)/64.0)/2.0
	dotY := centerY + (ascent-descent)/2.0

	drawer := font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(col),
		Face: chosen,
		Dot: fixed.Point26_6{
			X: fixed.Int26_6(math.Round(dotX * 64)),
			Y: fixed.Int26_6(math.Round(dotY * 64)),
		},
	}
	drawer.DrawString(text)
}

func drawCountBadge(dst *image.RGBA, count int) {
	if dst == nil || count <= 1 {
		return
	}
	label := fmt.Sprintf("%d", count)
	if count > 99 {
		label = "99+"
	}

	b := dst.Bounds()
	const scale = 2
	cw := b.Dx() * scale
	ch := b.Dy() * scale
	overlay := image.NewRGBA(image.Rect(0, 0, cw, ch))

	bh := 44.0
	var bw float64
	switch len(label) {
	case 1:
		bw = bh
	case 2:
		bw = 54.0
	default:
		bw = 66.0
	}
	ring := 4.0
	margin := 6.0
	outerW := bw + ring*2
	outerH := bh + ring*2
	ox := float64(cw) - margin - outerW
	oy := margin

	fillRoundedRect(overlay, ox-2, oy+2, outerW+4, outerH+4, (outerH+4)/2, color.NRGBA{0, 0, 0, 48})
	fillRoundedRect(overlay, ox, oy, outerW, outerH, outerH/2, color.NRGBA{0xFF, 0xFF, 0xFF, 0xFF})
	fillRoundedRect(overlay, ox+ring, oy+ring, bw, bh, bh/2, color.NRGBA{0xEF, 0x44, 0x44, 0xFF})
	drawCenteredBoldText(overlay, label, ox+outerW/2, oy+outerH/2, bw-10, 18, 28, color.NRGBA{0xFF, 0xFF, 0xFF, 0xFF})

	scaled := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), overlay, overlay.Bounds(), draw.Src, nil)
	draw.Draw(dst, b, scaled, scaled.Bounds().Min, draw.Over)
}
