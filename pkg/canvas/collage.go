package canvas

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	xdraw "golang.org/x/image/draw"
)

const (
	DefaultCollageMaxDim  = 2048
	DefaultCollageGap     = 16
	DefaultCollagePadding = 24
)

type CollageInput struct {
	ID        string
	Kind      string
	ImagePath string
	Label     string
	Rect      Rect
	Strokes   []Stroke
}

type CollageOptions struct {
	Layout       string
	Columns      int
	Gap          int
	Padding      int
	Background   string
	MaxWidth     int
	MaxHeight    int
	Format       string
	JPEGQuality  int
	MaxBytes     int
	ShowLabels   bool
	CornerRadius int
}

type CollagePlacement struct {
	Index  int    `json:"index"`
	ID     string `json:"id,omitempty"`
	Label  string `json:"label,omitempty"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type CollageResult struct {
	Data       []byte
	MimeType   string
	Width      int
	Height     int
	Layout     string
	Placements []CollagePlacement
}

type decodedCollageTile struct {
	input CollageInput
	img   image.Image
	natW  float64
	natH  float64
}

func RenderCollage(inputs []CollageInput, opts CollageOptions) (*CollageResult, error) {
	if len(inputs) == 0 {
		return nil, errors.New("at least one image or board is required for collage")
	}

	tiles := make([]decodedCollageTile, 0, len(inputs))
	for _, in := range inputs {
		tile := decodedCollageTile{input: in}
		if strings.TrimSpace(in.ImagePath) != "" {
			img, err := decodeImageFile(in.ImagePath)
			if err != nil {
				return nil, fmt.Errorf("decode collage image %q: %w", in.ImagePath, err)
			}
			b := img.Bounds()
			if b.Dx() > 0 && b.Dy() > 0 {
				tile.img = img
				tile.natW = float64(b.Dx())
				tile.natH = float64(b.Dy())
			}
		}
		if tile.natW <= 0 || tile.natH <= 0 {
			if !in.Rect.Empty() {
				tile.natW = in.Rect.W
				tile.natH = in.Rect.H
			} else {
				tile.natW = 600
				tile.natH = 450
			}
		}
		tiles = append(tiles, tile)
	}

	layout := normalizeCollageLayout(opts.Layout, tiles)
	maxW := clampInt(opts.MaxWidth, MinRenderDim, MaxRenderDim, DefaultCollageMaxDim)
	maxH := clampInt(opts.MaxHeight, MinRenderDim, MaxRenderDim, DefaultCollageMaxDim)
	gap := max(0, opts.Gap)
	padding := max(0, opts.Padding)

	format := strings.ToLower(strings.TrimSpace(opts.Format))
	if format == "jpg" {
		format = "jpeg"
	}
	if format != "jpeg" {
		format = "png"
	}
	jpegQuality := clampInt(opts.JPEGQuality, 50, 98, 90)
	maxBytes := opts.MaxBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxRenderBytes
	}

	bgCol, transparentBg := parseCollageBackground(opts.Background)
	if format == "jpeg" && transparentBg {
		bgCol = color.RGBA{R: 255, G: 255, B: 255, A: 255}
		transparentBg = false
	}

	rects, contentW, contentH := computeCollageLayout(tiles, layout, opts.Columns, float64(gap))
	if contentW <= 0 || contentH <= 0 {
		return nil, errors.New("computed collage dimensions are empty")
	}

	availW := float64(max(64, maxW-padding*2))
	availH := float64(max(64, maxH-padding*2))
	scale := min(availW/contentW, availH/contentH)
	if scale > 1.0 && layout != "board" {
		scale = 1.0
	}
	if scale <= 0 {
		scale = 1.0
	}
	if layout == "board" {
		maxBoardScale := 3.0
		if scale > maxBoardScale {
			scale = maxBoardScale
		}
	}

	outW := max(1, int(math.Round(contentW*scale))+padding*2)
	outH := max(1, int(math.Round(contentH*scale))+padding*2)
	if outW > maxW {
		outW = maxW
	}
	if outH > maxH {
		outH = maxH
	}

	dst := image.NewRGBA(image.Rect(0, 0, outW, outH))
	if !transparentBg {
		fillSolid(dst, bgCol)
	}

	offX := (float64(outW) - contentW*scale) / 2
	offY := (float64(outH) - contentH*scale) / 2

	pal := paletteForTheme(isDarkColor(bgCol) && !transparentBg)
	placements := make([]CollagePlacement, 0, len(tiles))
	boardTileBg := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	strokeFallback := color.RGBA{R: 24, G: 28, B: 38, A: 255}

	for i, tile := range tiles {
		r := rects[i]
		dx := int(math.Round(offX + r.X*scale))
		dy := int(math.Round(offY + r.Y*scale))
		dw := max(1, int(math.Round(r.W*scale)))
		dh := max(1, int(math.Round(r.H*scale)))

		if tile.img != nil {
			drawContainImage(dst, tile.img, dx, dy, dw, dh)
		} else {
			fillRectSolid(dst, dx, dy, dw, dh, boardTileBg)
			strokeRoundedRect(dst, float64(dx), float64(dy), float64(dw), float64(dh), 0, 1, pal.border)
		}

		if len(tile.input.Strokes) > 0 {
			clip := Rect{X: float64(dx), Y: float64(dy), W: float64(dw), H: float64(dh)}
			strokeScale := scale
			if layout != "board" && tile.natW > 0 {
				strokeScale = float64(dw) / tile.natW
			}
			for _, st := range tile.input.Strokes {
				drawNodeStroke(dst, st, float64(dx), float64(dy), float64(dw), float64(dh), strokeScale, clip, strokeFallback, boardTileBg)
			}
		}

		if opts.ShowLabels {
			badge := fmt.Sprintf("#%d", i+1)
			if lbl := strings.TrimSpace(tile.input.Label); lbl != "" {
				badge = fmt.Sprintf("#%d %s", i+1, truncateCollageLabel(lbl, 18))
			}
			drawLabelBadge(dst, dx, dy, dw, dh, badge, false, pal)
		}

		placements = append(placements, CollagePlacement{
			Index:  i + 1,
			ID:     tile.input.ID,
			Label:  tile.input.Label,
			X:      dx,
			Y:      dy,
			Width:  dw,
			Height: dh,
		})
	}

	data, mimeType, finalW, finalH, err := encodeWithinBudget(dst, format, jpegQuality, maxBytes)
	if err != nil {
		return nil, err
	}
	if finalW != outW || finalH != outH {
		sx := float64(finalW) / float64(outW)
		sy := float64(finalH) / float64(outH)
		for i := range placements {
			placements[i].X = int(math.Round(float64(placements[i].X) * sx))
			placements[i].Y = int(math.Round(float64(placements[i].Y) * sy))
			placements[i].Width = max(1, int(math.Round(float64(placements[i].Width)*sx)))
			placements[i].Height = max(1, int(math.Round(float64(placements[i].Height)*sy)))
		}
	}

	return &CollageResult{
		Data:       data,
		MimeType:   mimeType,
		Width:      finalW,
		Height:     finalH,
		Layout:     layout,
		Placements: placements,
	}, nil
}

func normalizeCollageLayout(raw string, tiles []decodedCollageTile) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "horizontal", "row", "h":
		return "horizontal"
	case "vertical", "column", "col", "v":
		return "vertical"
	case "grid":
		return "grid"
	case "board", "canvas", "freeform":
		hasRect := true
		for _, t := range tiles {
			if t.input.Rect.Empty() {
				hasRect = false
				break
			}
		}
		if hasRect {
			return "board"
		}
		if len(tiles) <= 2 {
			return "horizontal"
		}
		return "grid"
	default:
		if len(tiles) <= 2 {
			return "horizontal"
		}
		return "grid"
	}
}

func computeCollageLayout(tiles []decodedCollageTile, layout string, columns int, gap float64) ([]Rect, float64, float64) {
	n := len(tiles)
	rects := make([]Rect, n)
	switch layout {
	case "board":
		var bounds Rect
		for _, t := range tiles {
			bounds = bounds.Union(t.input.Rect)
		}
		for i, t := range tiles {
			rects[i] = Rect{
				X: t.input.Rect.X - bounds.X,
				Y: t.input.Rect.Y - bounds.Y,
				W: t.input.Rect.W,
				H: t.input.Rect.H,
			}
		}
		return rects, bounds.W, bounds.H

	case "horizontal":
		targetH := 0.0
		for _, t := range tiles {
			if t.natH > targetH {
				targetH = t.natH
			}
		}
		if targetH <= 0 {
			targetH = 800
		}
		curX := 0.0
		for i, t := range tiles {
			aspect := t.natW / max(1.0, t.natH)
			w := targetH * aspect
			rects[i] = Rect{X: curX, Y: 0, W: w, H: targetH}
			curX += w
			if i < n-1 {
				curX += gap
			}
		}
		return rects, curX, targetH

	case "vertical":
		targetW := 0.0
		for _, t := range tiles {
			if t.natW > targetW {
				targetW = t.natW
			}
		}
		if targetW <= 0 {
			targetW = 800
		}
		curY := 0.0
		for i, t := range tiles {
			aspect := t.natH / max(1.0, t.natW)
			h := targetW * aspect
			rects[i] = Rect{X: 0, Y: curY, W: targetW, H: h}
			curY += h
			if i < n-1 {
				curY += gap
			}
		}
		return rects, targetW, curY

	default:
		cols := columns
		if cols <= 0 {
			cols = int(math.Ceil(math.Sqrt(float64(n))))
		}
		if cols > n {
			cols = n
		}
		if cols < 1 {
			cols = 1
		}
		rows := (n + cols - 1) / cols
		cellW := 0.0
		cellH := 0.0
		for _, t := range tiles {
			if t.natW > cellW {
				cellW = t.natW
			}
			if t.natH > cellH {
				cellH = t.natH
			}
		}
		if cellW <= 0 {
			cellW = 600
		}
		if cellH <= 0 {
			cellH = 600
		}
		for i, t := range tiles {
			row := i / cols
			col := i % cols
			cx := float64(col) * (cellW + gap)
			cy := float64(row) * (cellH + gap)
			fitScale := min(cellW/max(1.0, t.natW), cellH/max(1.0, t.natH))
			fw := t.natW * fitScale
			fh := t.natH * fitScale
			rects[i] = Rect{
				X: cx + (cellW-fw)/2,
				Y: cy + (cellH-fh)/2,
				W: fw,
				H: fh,
			}
		}
		totalW := float64(cols)*cellW + float64(max(0, cols-1))*gap
		totalH := float64(rows)*cellH + float64(max(0, rows-1))*gap
		return rects, totalW, totalH
	}
}

func drawContainImage(dst *image.RGBA, src image.Image, dx, dy, dw, dh int) {
	if src == nil || dw <= 0 || dh <= 0 {
		return
	}
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 {
		return
	}
	scale := min(float64(dw)/float64(sw), float64(dh)/float64(sh))
	rw := max(1, int(math.Round(float64(sw)*scale)))
	rh := max(1, int(math.Round(float64(sh)*scale)))
	rx := dx + (dw-rw)/2
	ry := dy + (dh-rh)/2
	targetRect := image.Rect(rx, ry, rx+rw, ry+rh).Intersect(dst.Bounds())
	if targetRect.Empty() {
		return
	}
	xdraw.CatmullRom.Scale(dst, targetRect, src, sb, xdraw.Over, nil)
}

func fillRectSolid(dst *image.RGBA, x, y, w, h int, col color.RGBA) {
	rect := image.Rect(x, y, x+w, y+h).Intersect(dst.Bounds())
	if rect.Empty() {
		return
	}
	for py := rect.Min.Y; py < rect.Max.Y; py++ {
		off := dst.PixOffset(rect.Min.X, py)
		for px := rect.Min.X; px < rect.Max.X; px++ {
			dst.Pix[off] = col.R
			dst.Pix[off+1] = col.G
			dst.Pix[off+2] = col.B
			dst.Pix[off+3] = col.A
			off += 4
		}
	}
}

func parseCollageBackground(raw string) (color.RGBA, bool) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	switch trimmed {
	case "", "white":
		return color.RGBA{R: 255, G: 255, B: 255, A: 255}, false
	case "black":
		return color.RGBA{R: 18, G: 18, B: 22, A: 255}, false
	case "transparent", "none":
		return color.RGBA{}, true
	}
	if col, ok := parseHexColor(trimmed); ok {
		return col, false
	}
	return color.RGBA{R: 255, G: 255, B: 255, A: 255}, false
}

func isDarkColor(col color.RGBA) bool {
	lum := 0.299*float64(col.R) + 0.587*float64(col.G) + 0.114*float64(col.B)
	return lum < 128
}

func truncateCollageLabel(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
}
