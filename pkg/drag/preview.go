package drag

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
	"os"

	_ "golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
	_ "golang.org/x/image/webp"
)

const (
	PreviewSingleEdge  = 160
	PreviewStackEdge   = 92
	PreviewStackCanvas = 132
	PreviewStackSlots  = 4

	previewCorner      = 8.0
	previewBorderAlpha = 42
	previewCacheLimit  = 12
	previewMaxPixels   = 24 << 20
)

type Preview struct {
	Image   image.Image
	PNG     []byte
	Hotspot image.Point
}

type PreviewOptions struct {
	TotalCount     int
	ShowCountBadge bool
}

type PreviewCache struct {
	entries map[string]*Preview
	order   []string
	limit   int
}

func NewPreviewCache() *PreviewCache {
	return &PreviewCache{
		entries: make(map[string]*Preview),
		limit:   previewCacheLimit,
	}
}

func (c *PreviewCache) GetOrBuild(key string, count int, load func(index int) image.Image) *Preview {
	return c.GetOrBuildWithOptions(key, count, load, PreviewOptions{})
}

func (c *PreviewCache) GetOrBuildWithOptions(key string, count int, load func(index int) image.Image, opts PreviewOptions) *Preview {
	if c == nil {
		return BuildPreviewWithOptions(count, load, opts)
	}
	if p, ok := c.entries[key]; ok {
		return p
	}
	p := BuildPreviewWithOptions(count, load, opts)
	if c.entries == nil {
		c.entries = make(map[string]*Preview)
	}
	limit := c.limit
	if limit <= 0 {
		limit = previewCacheLimit
	}
	c.entries[key] = p
	c.order = append(c.order, key)
	for len(c.order) > limit {
		delete(c.entries, c.order[0])
		c.order = c.order[1:]
	}
	return p
}

func BuildPreview(count int, load func(index int) image.Image) *Preview {
	return BuildPreviewWithOptions(count, load, PreviewOptions{})
}

func BuildPreviewWithOptions(count int, load func(index int) image.Image, opts PreviewOptions) *Preview {
	if count <= 0 || load == nil {
		return nil
	}
	var img image.Image
	var hotspot image.Point
	if count == 1 {
		src := load(0)
		if src == nil {
			return nil
		}
		img = roundPreviewLayer(scaleImageToFit(src, PreviewSingleEdge, PreviewSingleEdge))
		b := img.Bounds()
		hotspot = image.Pt(b.Dx()/2, b.Dy()/2)
	} else {
		start := 0
		if count > PreviewStackSlots {
			start = count - PreviewStackSlots
		}
		img, hotspot = buildStackedPreview(count-start, func(i int) image.Image {
			return load(start + i)
		})
	}
	if img == nil {
		return nil
	}
	badgeCount := opts.TotalCount
	if badgeCount <= 0 {
		badgeCount = count
	}
	if opts.ShowCountBadge && badgeCount > 1 {
		var rgba *image.RGBA
		if existing, ok := img.(*image.RGBA); ok {
			rgba = existing
		} else {
			b := img.Bounds()
			rgba = image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
			draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
		}
		drawCountBadge(rgba, badgeCount)
		img = rgba
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return &Preview{Image: img, Hotspot: hotspot}
	}
	return &Preview{Image: img, PNG: buf.Bytes(), Hotspot: hotspot}
}

func buildStackedPreview(count int, load func(index int) image.Image) (image.Image, image.Point) {
	if count > PreviewStackSlots {
		count = PreviewStackSlots
	}
	presets := [...]struct {
		angle, dx, dy float64
	}{
		{0, 0, 0},
		{-5, -7, 4},
		{6, 6, 6},
		{-8, -10, 10},
	}
	canvas := float64(PreviewStackCanvas)
	dst := image.NewRGBA(image.Rect(0, 0, PreviewStackCanvas, PreviewStackCanvas))
	drawn := false
	for i := 0; i < count; i++ {
		src := load(i)
		if src == nil {
			continue
		}
		p := presets[(count-1-i)%len(presets)]
		img := rotateImage(roundPreviewLayer(scaleImageToFit(src, PreviewStackEdge, PreviewStackEdge)), p.angle)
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
	return dst, image.Pt(PreviewStackCanvas/2, PreviewStackCanvas/2)
}

func DecodeImageFile(path string) image.Image {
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
	if int64(cfg.Width)*int64(cfg.Height) > previewMaxPixels {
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
	r := math.Min(previewCorner, math.Min(float64(w), float64(h))/2)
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
				_, _, _, srcA := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
				if srcA > 0 {
					ring.SetAlpha(x, y, color.Alpha{A: uint8(math.Round(edge * (float64(srcA) / 65535.0) * previewBorderAlpha))})
				}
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
