package nsapp

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"bowerbird/core"

	_ "golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
	_ "golang.org/x/image/webp"
)

const (
	dragPreviewSingleEdge  = 160
	dragPreviewStackEdge   = 92
	dragPreviewStackCanvas = 132
	dragPreviewStackSlots  = 4
	dragPreviewCorner      = 8.0
	dragPreviewBorderAlpha = 42
	dragPreviewCacheLimit  = 12
	dragPreviewMaxPixels   = 24 << 20
)

type dragPreview struct {
	png     []byte
	hotspot image.Point
}

func (w *Workspace) dragPreviewFor(items []core.Item) *dragPreview {
	if len(items) == 0 {
		return nil
	}
	if len(items) > dragPreviewStackSlots {
		items = items[len(items)-dragPreviewStackSlots:]
	}
	key := dragPreviewKey(items)
	if p, ok := w.dragPreviews[key]; ok {
		return p
	}
	p := buildDragPreview(w.dragPreviewSource, items)
	if w.dragPreviews == nil {
		w.dragPreviews = make(map[string]*dragPreview)
	}
	w.dragPreviews[key] = p
	w.dragPreviewOrder = append(w.dragPreviewOrder, key)
	for len(w.dragPreviewOrder) > dragPreviewCacheLimit {
		delete(w.dragPreviews, w.dragPreviewOrder[0])
		w.dragPreviewOrder = w.dragPreviewOrder[1:]
	}
	return p
}

func dragPreviewKey(items []core.Item) string {
	var b strings.Builder
	for _, it := range items {
		fmt.Fprintf(&b, "%s\x00%d\x00%t\x00", it.ID, it.UpdatedAt, it.HasThumbnail)
	}
	return b.String()
}

func buildDragPreview(load func(core.Item) image.Image, items []core.Item) *dragPreview {
	if len(items) == 0 {
		return nil
	}
	var img image.Image
	var hotspot image.Point
	if len(items) == 1 {
		src := load(items[0])
		if src == nil {
			return nil
		}
		img = scaleImageToFit(src, dragPreviewSingleEdge, dragPreviewSingleEdge)
		b := img.Bounds()
		hotspot = image.Pt(b.Dx()/2, b.Dy()/2)
	} else {
		img, hotspot = buildStackedDragPreview(load, items)
	}
	if img == nil {
		return nil
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return &dragPreview{png: buf.Bytes(), hotspot: hotspot}
}

func buildStackedDragPreview(load func(core.Item) image.Image, items []core.Item) (image.Image, image.Point) {
	if len(items) > dragPreviewStackSlots {
		items = items[len(items)-dragPreviewStackSlots:]
	}
	presets := [...]struct {
		angle, dx, dy float64
	}{
		{0, 0, 0},
		{-5, -7, 4},
		{6, 6, 6},
		{-8, -10, 10},
	}
	canvas := float64(dragPreviewStackCanvas)
	dst := image.NewRGBA(image.Rect(0, 0, dragPreviewStackCanvas, dragPreviewStackCanvas))
	drawn := false
	for i, it := range items {
		src := load(it)
		if src == nil {
			continue
		}
		p := presets[(len(items)-1-i)%len(presets)]
		img := rotateImage(roundPreviewLayer(scaleImageToFit(src, dragPreviewStackEdge, dragPreviewStackEdge)), p.angle)
		if img == nil {
			continue
		}
		b := img.Bounds()
		x := math.Round((canvas-float64(b.Dx()))/2 + p.dx)
		y := math.Round((canvas-float64(b.Dy()))/2 + p.dy)
		rect := image.Rect(int(x), int(y), int(x)+b.Dx(), int(y)+b.Dy())
		draw.Draw(dst, rect, img, b.Min, draw.Over)
		drawn = true
	}
	if !drawn {
		return nil, image.Point{}
	}
	return dst, image.Pt(dragPreviewStackCanvas/2, dragPreviewStackCanvas/2)
}

func (w *Workspace) dragPreviewSource(item core.Item) image.Image {
	if item.FilePath == "" && w.svc != nil {
		if full, err := w.svc.GetItem(item.ID); err == nil && full != nil {
			item = *full
		}
	}
	var paths []string
	if item.HasThumbnail && item.ItemPath != "" {
		paths = append(paths, core.ResolveThumbnailPath(item.ItemPath))
	}
	if MediaKind(item) == "image" && item.FilePath != "" {
		paths = append(paths, item.FilePath)
	}
	for _, path := range paths {
		if img := decodeDragImage(path); img != nil {
			return img
		}
	}
	if item.FilePath != "" {
		if data := core.GetSystemFileIconPNG(item.Extension, item.FilePath); len(data) > 0 {
			if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
				return img
			}
		}
	}
	return nil
}

func decodeDragImage(path string) image.Image {
	if path == "" {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil
	}
	if int64(cfg.Width)*int64(cfg.Height) > dragPreviewMaxPixels {
		return nil
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return nil
	}
	return img
}

func scaleImageToFit(src image.Image, maxW, maxH int) image.Image {
	if src == nil {
		return nil
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return src
	}
	scale := math.Min(float64(maxW)/float64(w), float64(maxH)/float64(h))
	if scale >= 1 {
		return src
	}
	dw := max(1, int(math.Round(float64(w)*scale)))
	dh := max(1, int(math.Round(float64(h)*scale)))
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	return dst
}

func roundPreviewLayer(src image.Image) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return src
	}
	r := math.Min(dragPreviewCorner, math.Min(float64(w), float64(h))/2)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	fill := image.NewAlpha(dst.Bounds())
	ring := image.NewAlpha(dst.Bounds())
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			sd := roundedRectDistance(float64(x)+0.5, float64(y)+0.5, float64(w), float64(h), r)
			cover := clampUnit(0.5 - sd)
			if cover == 0 {
				continue
			}
			fill.SetAlpha(x, y, color.Alpha{A: uint8(math.Round(cover * 255))})
			edge := cover * (1 - clampUnit(0.5-(sd+1)))
			if edge > 0 {
				ring.SetAlpha(x, y, color.Alpha{A: uint8(math.Round(edge * dragPreviewBorderAlpha))})
			}
		}
	}
	draw.DrawMask(dst, dst.Bounds(), src, b.Min, fill, image.Point{}, draw.Src)
	draw.DrawMask(dst, dst.Bounds(), image.NewUniform(color.NRGBA{118, 120, 126, 255}), image.Point{}, ring, image.Point{}, draw.Over)
	return dst
}

func roundedRectDistance(px, py, w, h, r float64) float64 {
	qx := math.Abs(px-w/2) - (w/2 - r)
	qy := math.Abs(py-h/2) - (h/2 - r)
	outside := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
	inside := math.Min(math.Max(qx, qy), 0)
	return outside + inside - r
}

func clampUnit(v float64) float64 {
	return math.Min(math.Max(v, 0), 1)
}

func rotateImage(src image.Image, angle float64) image.Image {
	if src == nil || angle == 0 {
		return src
	}
	b := src.Bounds()
	w, h := float64(b.Dx()), float64(b.Dy())
	if w <= 0 || h <= 0 {
		return src
	}
	rad := angle * math.Pi / 180
	cos, sin := math.Cos(rad), math.Sin(rad)
	dw := int(math.Ceil(math.Abs(w*cos) + math.Abs(h*sin)))
	dh := int(math.Ceil(math.Abs(w*sin) + math.Abs(h*cos)))
	if dw < 1 || dh < 1 {
		return src
	}
	const scale = 2
	big := image.NewRGBA(image.Rect(0, 0, dw*scale, dh*scale))
	cx, cy := float64(dw*scale)/2, float64(dh*scale)/2
	scx, scy := float64(b.Min.X)+w/2, float64(b.Min.Y)+h/2
	cos, sin = cos*scale, sin*scale
	m := f64.Aff3{
		cos, -sin, cx - cos*scx + sin*scy,
		sin, cos, cy - sin*scx - cos*scy,
	}
	xdraw.CatmullRom.Transform(big, m, src, b, draw.Src, nil)
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), big, big.Bounds(), draw.Src, nil)
	return dst
}

// _unused ensures filepath stays referenced if needed for future path helpers.
var _ = filepath.Join
