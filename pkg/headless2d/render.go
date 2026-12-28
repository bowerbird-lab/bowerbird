package headless2d

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"strconv"
	"strings"

	_ "golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	DefaultMaxDim   = 1600
	MinDim          = 64
	MaxDim          = 4096
	DefaultMaxBytes = 8 * 1024 * 1024
	MaxCommands     = 4096
	MaxDecodedImgs  = 256
)

type Rect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

func (r Rect) Empty() bool {
	return r.W <= 0 || r.H <= 0
}

type StrokePoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	P float64 `json:"p,omitempty"`
}

type Command struct {
	Type         string        `json:"type"`
	X            float64       `json:"x,omitempty"`
	Y            float64       `json:"y,omitempty"`
	W            float64       `json:"w,omitempty"`
	H            float64       `json:"h,omitempty"`
	CX           float64       `json:"cx,omitempty"`
	CY           float64       `json:"cy,omitempty"`
	R            float64       `json:"r,omitempty"`
	X0           float64       `json:"x0,omitempty"`
	Y0           float64       `json:"y0,omitempty"`
	CX0          float64       `json:"cx0,omitempty"`
	CY0          float64       `json:"cy0,omitempty"`
	CX1          float64       `json:"cx1,omitempty"`
	CY1          float64       `json:"cy1,omitempty"`
	X1           float64       `json:"x1,omitempty"`
	Y1           float64       `json:"y1,omitempty"`
	Radius       float64       `json:"radius,omitempty"`
	Spacing      float64       `json:"spacing,omitempty"`
	Fill         string        `json:"fill,omitempty"`
	FallbackFill string        `json:"fallbackFill,omitempty"`
	Stroke       string        `json:"stroke,omitempty"`
	StrokeWidth  float64       `json:"strokeWidth,omitempty"`
	Color        string        `json:"color,omitempty"`
	BG           string        `json:"bg,omitempty"`
	FG           string        `json:"fg,omitempty"`
	Width        float64       `json:"width,omitempty"`
	Opacity      float64       `json:"opacity,omitempty"`
	Scale        int           `json:"scale,omitempty"`
	Text         string        `json:"text,omitempty"`
	Align        string        `json:"align,omitempty"`
	Wrap         bool          `json:"wrap,omitempty"`
	MaxW         float64       `json:"maxW,omitempty"`
	MaxH         float64       `json:"maxH,omitempty"`
	ItemID       string        `json:"itemId,omitempty"`
	Quality      string        `json:"quality,omitempty"`
	Path         string        `json:"path,omitempty"`
	Base64       string        `json:"base64,omitempty"`
	Fit          string        `json:"fit,omitempty"`
	ArrowEnd     bool          `json:"arrowEnd,omitempty"`
	Dashed       bool          `json:"dashed,omitempty"`
	Points       []StrokePoint `json:"points,omitempty"`
	ClipRect     *Rect         `json:"clipRect,omitempty"`
	ScreenSpace  bool          `json:"screenSpace,omitempty"`
}

type SceneSpec struct {
	Width       int       `json:"width,omitempty"`
	Height      int       `json:"height,omitempty"`
	WorldRect   *Rect     `json:"worldRect,omitempty"`
	MaxWidth    int       `json:"maxWidth,omitempty"`
	MaxHeight   int       `json:"maxHeight,omitempty"`
	MaxScale    float64   `json:"maxScale,omitempty"`
	Background  string    `json:"background,omitempty"`
	Format      string    `json:"format,omitempty"`
	JPEGQuality int       `json:"jpegQuality,omitempty"`
	MaxBytes    int       `json:"maxBytes,omitempty"`
	Commands    []Command `json:"commands"`
}

type Resolvers struct {
	ResolveItemImage func(itemID, quality string) (string, error)
	ResolveFilePath  func(path string) (string, error)
}

type RenderResult struct {
	Data      []byte  `json:"-"`
	Base64    string  `json:"base64"`
	MimeType  string  `json:"mimeType"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	Scale     float64 `json:"scale"`
	OffsetX   float64 `json:"offsetX"`
	OffsetY   float64 `json:"offsetY"`
	WorldRect *Rect   `json:"worldRect,omitempty"`
}

func Render(spec SceneSpec, resolvers Resolvers) (*RenderResult, error) {
	if len(spec.Commands) > MaxCommands {
		return nil, errors.New("render2D exceeded maximum command count")
	}

	var outW, outH int
	scale := 1.0
	offsetX := 0.0
	offsetY := 0.0
	var world Rect
	useWorld := spec.WorldRect != nil && !spec.WorldRect.Empty()

	if useWorld {
		world = *spec.WorldRect
		maxW := clampInt(spec.MaxWidth, MinDim, MaxDim, DefaultMaxDim)
		maxH := clampInt(spec.MaxHeight, MinDim, MaxDim, DefaultMaxDim)
		maxScale := spec.MaxScale
		if maxScale <= 0 {
			maxScale = 4.0
		}
		s := min(float64(maxW)/world.W, float64(maxH)/world.H)
		if s > maxScale {
			s = maxScale
		}
		if s <= 0 {
			s = 1.0
		}
		outW = max(1, min(maxW, int(math.Round(world.W*s))))
		outH = max(1, min(maxH, int(math.Round(world.H*s))))
		scale = min(float64(outW)/world.W, float64(outH)/world.H)
		offsetX = (float64(outW) - world.W*scale) * 0.5
		offsetY = (float64(outH) - world.H*scale) * 0.5
	} else {
		outW = clampInt(spec.Width, MinDim, MaxDim, 800)
		outH = clampInt(spec.Height, MinDim, MaxDim, 600)
	}

	mapX := func(v float64, screen bool) float64 {
		if !useWorld || screen {
			return v
		}
		return (v-world.X)*scale + offsetX
	}
	mapY := func(v float64, screen bool) float64 {
		if !useWorld || screen {
			return v
		}
		return (v-world.Y)*scale + offsetY
	}
	mapLen := func(v float64, screen bool) float64 {
		if !useWorld || screen {
			return v
		}
		return v * scale
	}

	dst := image.NewRGBA(image.Rect(0, 0, outW, outH))
	bgStr := strings.TrimSpace(spec.Background)
	if bgStr == "" {
		bgStr = "#16161a"
	}
	if !strings.EqualFold(bgStr, "transparent") {
		if bgCol, ok := parseColor(bgStr); ok {
			fillSolid(dst, color.RGBA{R: bgCol.R, G: bgCol.G, B: bgCol.B, A: bgCol.A})
		}
	}

	decodedCount := 0
	imgCache := make(map[string]image.Image)
	loadImg := func(cmd Command) image.Image {
		if decodedCount >= MaxDecodedImgs {
			return nil
		}
		if strings.TrimSpace(cmd.Base64) != "" {
			rawStr := strings.TrimSpace(cmd.Base64)
			if idx := strings.Index(rawStr, ";base64,"); idx >= 0 {
				rawStr = rawStr[idx+len(";base64,"):]
			}
			b, err := base64.StdEncoding.DecodeString(rawStr)
			if err != nil {
				return nil
			}
			img, _, err := image.Decode(bytes.NewReader(b))
			if err != nil {
				return nil
			}
			decodedCount++
			return img
		}
		var filePath string
		var cacheKey string
		if id := strings.TrimSpace(cmd.ItemID); id != "" && resolvers.ResolveItemImage != nil {
			q := strings.ToLower(strings.TrimSpace(cmd.Quality))
			if q == "" {
				q = "thumbnail"
			}
			cacheKey = "item:" + id + ":" + q
			if cached, ok := imgCache[cacheKey]; ok {
				return cached
			}
			p, err := resolvers.ResolveItemImage(id, q)
			if err != nil || p == "" {
				return nil
			}
			filePath = p
		} else if p := strings.TrimSpace(cmd.Path); p != "" && resolvers.ResolveFilePath != nil {
			cacheKey = "path:" + p
			if cached, ok := imgCache[cacheKey]; ok {
				return cached
			}
			resolved, err := resolvers.ResolveFilePath(p)
			if err != nil || resolved == "" {
				return nil
			}
			filePath = resolved
		}
		if filePath == "" {
			return nil
		}
		f, err := os.Open(filePath)
		if err != nil {
			return nil
		}
		defer f.Close()
		img, _, err := image.Decode(f)
		if err != nil {
			return nil
		}
		decodedCount++
		if cacheKey != "" {
			imgCache[cacheKey] = img
		}
		return img
	}

	for _, cmd := range spec.Commands {
		switch strings.ToLower(strings.TrimSpace(cmd.Type)) {
		case "dotgrid":
			col, ok := parseColor(cmd.Color)
			if !ok {
				col = color.NRGBA{R: 255, G: 255, B: 255, A: 30}
			}
			spacing := cmd.Spacing
			if spacing <= 0 {
				spacing = 40
			}
			rad := cmd.Radius
			if rad <= 0 {
				rad = 1.25
			}
			if useWorld {
				drawWorldDotGrid(dst, world, scale, offsetX, offsetY, spacing, rad, col)
			} else {
				drawWorldDotGrid(dst, Rect{X: 0, Y: 0, W: float64(outW), H: float64(outH)}, 1, 0, 0, spacing, rad, col)
			}

		case "linegrid":
			col, ok := parseColor(cmd.Color)
			if !ok {
				col = color.NRGBA{R: 255, G: 255, B: 255, A: 24}
			}
			spacing := cmd.Spacing
			if spacing <= 0 {
				spacing = 40
			}
			w := cmd.Width
			if w <= 0 {
				w = 1
			}
			if useWorld {
				drawWorldLineGrid(dst, world, scale, offsetX, offsetY, spacing, w, col)
			} else {
				drawWorldLineGrid(dst, Rect{X: 0, Y: 0, W: float64(outW), H: float64(outH)}, 1, 0, 0, spacing, w, col)
			}

		case "rect", "roundrect":
			rx := mapX(cmd.X, cmd.ScreenSpace)
			ry := mapY(cmd.Y, cmd.ScreenSpace)
			rw := mapLen(cmd.W, cmd.ScreenSpace)
			rh := mapLen(cmd.H, cmd.ScreenSpace)
			if rw <= 0 || rh <= 0 {
				continue
			}
			rad := min(mapLen(cmd.Radius, cmd.ScreenSpace), min(rw, rh)*0.5)
			if col, ok := parseColor(cmd.Fill); ok {
				fillRoundedRectAlpha(dst, rx, ry, rw, rh, rad, col)
			}
			if col, ok := parseColor(cmd.Stroke); ok {
				sw := cmd.StrokeWidth
				if sw <= 0 {
					sw = 1
				}
				if !cmd.ScreenSpace && useWorld {
					sw = max(1.0, sw*scale)
				}
				strokeRoundedRectAlpha(dst, rx, ry, rw, rh, rad, sw, col)
			}

		case "image":
			rx := mapX(cmd.X, cmd.ScreenSpace)
			ry := mapY(cmd.Y, cmd.ScreenSpace)
			rw := mapLen(cmd.W, cmd.ScreenSpace)
			rh := mapLen(cmd.H, cmd.ScreenSpace)
			if rw < 1 || rh < 1 {
				continue
			}
			rad := min(mapLen(cmd.Radius, cmd.ScreenSpace), min(rw, rh)*0.5)
			fallback, hasFallback := parseColor(cmd.FallbackFill)
			if !hasFallback {
				fallback = color.NRGBA{R: 36, G: 36, B: 43, A: 255}
			}
			var src image.Image
			if rw >= 8 && rh >= 8 {
				src = loadImg(cmd)
			}
			fit := strings.ToLower(strings.TrimSpace(cmd.Fit))
			if fit == "" {
				fit = "cover"
			}
			drawRoundedImage(dst, rx, ry, rw, rh, rad, src, fit, fallback)
			if col, ok := parseColor(cmd.Stroke); ok {
				sw := cmd.StrokeWidth
				if sw <= 0 {
					sw = 1
				}
				if !cmd.ScreenSpace && useWorld {
					sw = max(1.0, sw*scale)
				}
				strokeRoundedRectAlpha(dst, rx, ry, rw, rh, rad, sw, col)
			}

		case "circle":
			cx := mapX(cmd.CX, cmd.ScreenSpace)
			cy := mapY(cmd.CY, cmd.ScreenSpace)
			r := mapLen(cmd.R, cmd.ScreenSpace)
			if r <= 0 {
				continue
			}
			if col, ok := parseColor(cmd.Fill); ok {
				drawDisc(dst, cx, cy, r, col, nil)
			}
			if col, ok := parseColor(cmd.Stroke); ok {
				sw := cmd.StrokeWidth
				if sw <= 0 {
					sw = 1
				}
				if !cmd.ScreenSpace && useWorld {
					sw = max(1.0, sw*scale)
				}
				strokeCircle(dst, cx, cy, r, sw, col)
			}

		case "line":
			col, ok := parseColor(cmd.Color)
			if !ok {
				col = color.NRGBA{R: 148, G: 163, B: 184, A: 255}
			}
			x0 := mapX(cmd.X0, cmd.ScreenSpace)
			y0 := mapY(cmd.Y0, cmd.ScreenSpace)
			x1 := mapX(cmd.X1, cmd.ScreenSpace)
			y1 := mapY(cmd.Y1, cmd.ScreenSpace)
			w := cmd.Width
			if w <= 0 {
				w = 2
			}
			if !cmd.ScreenSpace && useWorld {
				w = max(1.0, w*scale)
			}
			drawCapsule(dst, x0, y0, x1, y1, w*0.5, w*0.5, col, nil)
			if cmd.ArrowEnd {
				dx, dy := x1-x0, y1-y0
				if l := math.Hypot(dx, dy); l > 1e-4 {
					drawSolidArrowhead(dst, x1, y1, dx/l, dy/l, max(8.0, w*3.2), col)
				}
			}

		case "bezier":
			col, ok := parseColor(cmd.Color)
			if !ok {
				col = color.NRGBA{R: 148, G: 163, B: 184, A: 220}
			}
			x0 := mapX(cmd.X0, cmd.ScreenSpace)
			y0 := mapY(cmd.Y0, cmd.ScreenSpace)
			cx0 := mapX(cmd.CX0, cmd.ScreenSpace)
			cy0 := mapY(cmd.CY0, cmd.ScreenSpace)
			cx1 := mapX(cmd.CX1, cmd.ScreenSpace)
			cy1 := mapY(cmd.CY1, cmd.ScreenSpace)
			x1 := mapX(cmd.X1, cmd.ScreenSpace)
			y1 := mapY(cmd.Y1, cmd.ScreenSpace)
			w := cmd.Width
			if w <= 0 {
				w = 2
			}
			if !cmd.ScreenSpace && useWorld {
				w = max(1.2, w*scale)
			}
			const steps = 28
			ax, ay := x0, y0
			var lastDX, lastDY float64
			for i := 1; i <= steps; i++ {
				t := float64(i) / float64(steps)
				bx, by := cubicBezierPoint(x0, y0, cx0, cy0, cx1, cy1, x1, y1, t)
				if !cmd.Dashed || (i%2 == 1) {
					drawCapsule(dst, ax, ay, bx, by, w*0.5, w*0.5, col, nil)
				}
				lastDX, lastDY = bx-ax, by-ay
				ax, ay = bx, by
			}
			if cmd.ArrowEnd {
				if l := math.Hypot(lastDX, lastDY); l > 1e-4 {
					drawSolidArrowhead(dst, x1, y1, lastDX/l, lastDY/l, max(8.0, w*3.2), col)
				}
			}

		case "stroke", "polyline":
			if len(cmd.Points) == 0 {
				continue
			}
			col, ok := parseColor(cmd.Color)
			if !ok {
				col = color.NRGBA{R: 239, G: 68, B: 68, A: 255}
			}
			op := cmd.Opacity
			if op > 0 && op < 1 {
				col.A = uint8(math.Round(float64(col.A) * op))
			}
			baseW := cmd.Width
			if baseW <= 0 {
				baseW = 4
			}
			if !cmd.ScreenSpace && useWorld {
				baseW = max(1.0, baseW*scale)
			}
			var clip *Rect
			if cmd.ClipRect != nil && !cmd.ClipRect.Empty() {
				cr := Rect{
					X: mapX(cmd.ClipRect.X, cmd.ScreenSpace),
					Y: mapY(cmd.ClipRect.Y, cmd.ScreenSpace),
					W: mapLen(cmd.ClipRect.W, cmd.ScreenSpace),
					H: mapLen(cmd.ClipRect.H, cmd.ScreenSpace),
				}
				clip = &cr
			}
			if len(cmd.Points) == 1 {
				px := mapX(cmd.Points[0].X, cmd.ScreenSpace)
				py := mapY(cmd.Points[0].Y, cmd.ScreenSpace)
				drawDisc(dst, px, py, max(0.8, baseW*0.5), col, clip)
				continue
			}
			for i := 0; i < len(cmd.Points)-1; i++ {
				p0 := cmd.Points[i]
				p1 := cmd.Points[i+1]
				w0, w1 := baseW, baseW
				if p0.P > 0 {
					w0 *= 0.35 + 0.65*min(1.5, p0.P)
				}
				if p1.P > 0 {
					w1 *= 0.35 + 0.65*min(1.5, p1.P)
				}
				drawCapsule(
					dst,
					mapX(p0.X, cmd.ScreenSpace),
					mapY(p0.Y, cmd.ScreenSpace),
					mapX(p1.X, cmd.ScreenSpace),
					mapY(p1.Y, cmd.ScreenSpace),
					max(0.6, w0*0.5),
					max(0.6, w1*0.5),
					col,
					clip,
				)
			}

		case "text":
			txt := cmd.Text
			if txt == "" {
				continue
			}
			col, ok := parseColor(cmd.Color)
			if !ok {
				col = color.NRGBA{R: 236, G: 239, B: 246, A: 255}
			}
			sc := cmd.Scale
			if sc < 1 {
				sc = 1
			}
			tx := int(math.Round(mapX(cmd.X, cmd.ScreenSpace)))
			ty := int(math.Round(mapY(cmd.Y, cmd.ScreenSpace)))
			if cmd.Wrap && cmd.MaxW > 0 {
				mw := int(math.Round(mapLen(cmd.MaxW, cmd.ScreenSpace)))
				mh := int(math.Round(mapLen(cmd.MaxH, cmd.ScreenSpace)))
				if mh <= 0 {
					mh = outH - ty
				}
				drawWrappedText(dst, tx, ty, mw, mh, txt, sc, col)
			} else {
				tw, _ := measureBitmapText(txt, sc)
				switch strings.ToLower(strings.TrimSpace(cmd.Align)) {
				case "center":
					tx -= tw / 2
				case "right":
					tx -= tw
				}
				drawBitmapText(dst, tx, ty, txt, sc, col)
			}

		case "badge":
			txt := cmd.Text
			if txt == "" {
				continue
			}
			sc := cmd.Scale
			if sc < 1 {
				sc = 1
			}
			bg, ok := parseColor(cmd.BG)
			if !ok {
				bg = color.NRGBA{R: 15, G: 23, B: 42, A: 224}
			}
			fg, ok := parseColor(cmd.FG)
			if !ok {
				fg = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
			}
			tw, th := measureBitmapText(txt, sc)
			padX := 4 * sc
			padY := 3 * sc
			bw := tw + padX*2
			bh := th + padY*2
			bx := int(math.Round(mapX(cmd.X, cmd.ScreenSpace)))
			by := int(math.Round(mapY(cmd.Y, cmd.ScreenSpace)))
			if bx+bw > dst.Rect.Dx() {
				bx = max(0, dst.Rect.Dx()-bw)
			}
			if by+bh > dst.Rect.Dy() {
				by = max(0, dst.Rect.Dy()-bh)
			}
			rad := cmd.Radius
			if rad <= 0 {
				rad = float64(3 * sc)
			}
			fillRoundedRectAlpha(dst, float64(bx), float64(by), float64(bw), float64(bh), rad, bg)
			drawBitmapText(dst, bx+padX, by+padY, txt, sc, fg)
		}
	}

	format := strings.ToLower(strings.TrimSpace(spec.Format))
	if format != "jpeg" && format != "jpg" {
		format = "png"
	} else {
		format = "jpeg"
	}
	jpegQuality := spec.JPEGQuality
	if jpegQuality < 30 || jpegQuality > 100 {
		jpegQuality = 88
	}
	maxBytes := spec.MaxBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytes
	}

	encoded, mimeType, finalW, finalH, err := encodeWithinBudget(dst, format, jpegQuality, maxBytes)
	if err != nil {
		return nil, err
	}
	if finalW != outW && outW > 0 {
		scale *= float64(finalW) / float64(outW)
	}
	var outWorld *Rect
	if useWorld {
		w := world
		outWorld = &w
	}
	return &RenderResult{
		Data:      encoded,
		Base64:    base64.StdEncoding.EncodeToString(encoded),
		MimeType:  mimeType,
		Width:     finalW,
		Height:    finalH,
		Scale:     scale,
		OffsetX:   offsetX,
		OffsetY:   offsetY,
		WorldRect: outWorld,
	}, nil
}

func fillSolid(dst *image.RGBA, col color.RGBA) {
	pix := dst.Pix
	for i := 0; i < len(pix); i += 4 {
		pix[i] = col.R
		pix[i+1] = col.G
		pix[i+2] = col.B
		pix[i+3] = col.A
	}
}

func smoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := (x - edge0) / (edge1 - edge0)
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return t * t * (3 - 2*t)
}

func sdRoundBox(px, py, hx, hy, r float64) float64 {
	cr := min(r, min(hx, hy))
	qx := math.Abs(px) - hx + cr
	qy := math.Abs(py) - hy + cr
	return min(max(qx, qy), 0) + math.Hypot(max(qx, 0), max(qy, 0)) - cr
}

func blendPixel(dst *image.RGBA, x, y int, r, g, b uint8, alpha float64) {
	if alpha <= 0 || x < dst.Rect.Min.X || x >= dst.Rect.Max.X || y < dst.Rect.Min.Y || y >= dst.Rect.Max.Y {
		return
	}
	if alpha > 1 {
		alpha = 1
	}
	off := dst.PixOffset(x, y)
	if alpha >= 0.996 {
		dst.Pix[off] = r
		dst.Pix[off+1] = g
		dst.Pix[off+2] = b
		dst.Pix[off+3] = 255
		return
	}
	inv := 1.0 - alpha
	dst.Pix[off] = uint8(math.Round(float64(dst.Pix[off])*inv + float64(r)*alpha))
	dst.Pix[off+1] = uint8(math.Round(float64(dst.Pix[off+1])*inv + float64(g)*alpha))
	dst.Pix[off+2] = uint8(math.Round(float64(dst.Pix[off+2])*inv + float64(b)*alpha))
	dst.Pix[off+3] = 255
}

func drawWorldDotGrid(dst *image.RGBA, world Rect, scale, offX, offY, spacing, radiusPx float64, dotCol color.NRGBA) {
	baseAlpha := float64(dotCol.A) / 255.0
	if baseAlpha <= 0 || scale <= 0 {
		return
	}
	for spacing*scale < 12.0 {
		spacing *= 2.0
	}
	startX := math.Floor(world.X/spacing) * spacing
	endX := world.X + world.W + spacing
	startY := math.Floor(world.Y/spacing) * spacing
	endY := world.Y + world.H + spacing
	for wy := startY; wy <= endY; wy += spacing {
		py := (wy-world.Y)*scale + offY
		if py < -radiusPx-1 || py > float64(dst.Rect.Dy())+radiusPx+1 {
			continue
		}
		y0 := max(0, int(math.Floor(py-radiusPx-1)))
		y1 := min(dst.Rect.Dy()-1, int(math.Ceil(py+radiusPx+1)))
		for wx := startX; wx <= endX; wx += spacing {
			px := (wx-world.X)*scale + offX
			if px < -radiusPx-1 || px > float64(dst.Rect.Dx())+radiusPx+1 {
				continue
			}
			x0 := max(0, int(math.Floor(px-radiusPx-1)))
			x1 := min(dst.Rect.Dx()-1, int(math.Ceil(px+radiusPx+1)))
			for iy := y0; iy <= y1; iy++ {
				dy := float64(iy) + 0.5 - py
				for ix := x0; ix <= x1; ix++ {
					dx := float64(ix) + 0.5 - px
					dist := math.Hypot(dx, dy)
					cov := 1.0 - smoothstep(radiusPx-0.6, radiusPx+0.6, dist)
					if cov > 0.002 {
						blendPixel(dst, ix, iy, dotCol.R, dotCol.G, dotCol.B, baseAlpha*cov)
					}
				}
			}
		}
	}
}

func drawWorldLineGrid(dst *image.RGBA, world Rect, scale, offX, offY, spacing, widthPx float64, col color.NRGBA) {
	if col.A == 0 || scale <= 0 {
		return
	}
	for spacing*scale < 12.0 {
		spacing *= 2.0
	}
	startX := math.Floor(world.X/spacing) * spacing
	endX := world.X + world.W + spacing
	startY := math.Floor(world.Y/spacing) * spacing
	endY := world.Y + world.H + spacing
	for wx := startX; wx <= endX; wx += spacing {
		px := (wx-world.X)*scale + offX
		drawCapsule(dst, px, 0, px, float64(dst.Rect.Dy()), widthPx*0.5, widthPx*0.5, col, nil)
	}
	for wy := startY; wy <= endY; wy += spacing {
		py := (wy-world.Y)*scale + offY
		drawCapsule(dst, 0, py, float64(dst.Rect.Dx()), py, widthPx*0.5, widthPx*0.5, col, nil)
	}
}

func fillRoundedRectAlpha(dst *image.RGBA, rx, ry, rw, rh, radius float64, col color.NRGBA) {
	a := float64(col.A) / 255.0
	if a <= 0 || rw <= 0 || rh <= 0 {
		return
	}
	cx := rx + rw*0.5
	cy := ry + rh*0.5
	hx := rw * 0.5
	hy := rh * 0.5
	minX := max(0, int(math.Floor(rx-1)))
	maxX := min(dst.Rect.Dx()-1, int(math.Ceil(rx+rw+1)))
	minY := max(0, int(math.Floor(ry-1)))
	maxY := min(dst.Rect.Dy()-1, int(math.Ceil(ry+rh+1)))
	for py := minY; py <= maxY; py++ {
		ly := float64(py) + 0.5 - cy
		for px := minX; px <= maxX; px++ {
			lx := float64(px) + 0.5 - cx
			d := sdRoundBox(lx, ly, hx, hy, radius)
			cov := 1.0 - smoothstep(-0.6, 0.6, d)
			if cov > 0.002 {
				blendPixel(dst, px, py, col.R, col.G, col.B, a*cov)
			}
		}
	}
}

func strokeRoundedRectAlpha(dst *image.RGBA, rx, ry, rw, rh, radius, width float64, col color.NRGBA) {
	a := float64(col.A) / 255.0
	if a <= 0 || rw <= 0 || rh <= 0 {
		return
	}
	cx := rx + rw*0.5
	cy := ry + rh*0.5
	hx := rw * 0.5
	hy := rh * 0.5
	hw := width * 0.5
	minX := max(0, int(math.Floor(rx-hw-2)))
	maxX := min(dst.Rect.Dx()-1, int(math.Ceil(rx+rw+hw+2)))
	minY := max(0, int(math.Floor(ry-hw-2)))
	maxY := min(dst.Rect.Dy()-1, int(math.Ceil(ry+rh+hw+2)))
	for py := minY; py <= maxY; py++ {
		ly := float64(py) + 0.5 - cy
		for px := minX; px <= maxX; px++ {
			lx := float64(px) + 0.5 - cx
			d := math.Abs(sdRoundBox(lx, ly, hx, hy, radius)) - hw
			cov := 1.0 - smoothstep(-0.6, 0.6, d)
			if cov > 0.002 {
				blendPixel(dst, px, py, col.R, col.G, col.B, a*cov)
			}
		}
	}
}

func drawRoundedImage(dst *image.RGBA, rx, ry, rw, rh, radius float64, src image.Image, fit string, fallback color.NRGBA) {
	dstW := max(1, int(math.Round(rw)))
	dstH := max(1, int(math.Round(rh)))
	var scaled *image.RGBA
	if src != nil {
		scaled = resizeImage(src, dstW, dstH, fit)
	}
	cx := rx + rw*0.5
	cy := ry + rh*0.5
	hx := rw * 0.5
	hy := rh * 0.5
	minX := max(0, int(math.Floor(rx-1)))
	maxX := min(dst.Rect.Dx()-1, int(math.Ceil(rx+rw+1)))
	minY := max(0, int(math.Floor(ry-1)))
	maxY := min(dst.Rect.Dy()-1, int(math.Ceil(ry+rh+1)))
	fbA := float64(fallback.A) / 255.0

	for py := minY; py <= maxY; py++ {
		ly := float64(py) + 0.5 - cy
		sy := int(math.Floor(float64(py) - ry))
		for px := minX; px <= maxX; px++ {
			lx := float64(px) + 0.5 - cx
			d := sdRoundBox(lx, ly, hx, hy, radius)
			cov := 1.0 - smoothstep(-0.6, 0.6, d)
			if cov <= 0.002 {
				continue
			}
			r, g, b, a := fallback.R, fallback.G, fallback.B, fbA
			if scaled != nil {
				sx := int(math.Floor(float64(px) - rx))
				if sx >= 0 && sx < dstW && sy >= 0 && sy < dstH {
					soff := scaled.PixOffset(sx, sy)
					sa := float64(scaled.Pix[soff+3]) / 255.0
					if sa >= 0.996 {
						r, g, b, a = scaled.Pix[soff], scaled.Pix[soff+1], scaled.Pix[soff+2], 1.0
					} else if sa > 0.002 {
						inv := 1.0 - sa
						r = uint8(math.Round(float64(r)*inv + float64(scaled.Pix[soff])*sa))
						g = uint8(math.Round(float64(g)*inv + float64(scaled.Pix[soff+1])*sa))
						b = uint8(math.Round(float64(b)*inv + float64(scaled.Pix[soff+2])*sa))
						a = max(a, sa)
					}
				}
			}
			if a*cov > 0.002 {
				blendPixel(dst, px, py, r, g, b, a*cov)
			}
		}
	}
}

func resizeImage(src image.Image, dstW, dstH int, fit string) *image.RGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 || dstW <= 0 || dstH <= 0 {
		return nil
	}
	out := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	switch fit {
	case "fill":
		xdraw.CatmullRom.Scale(out, out.Bounds(), src, sb, xdraw.Over, nil)
		return out
	case "contain":
		s := min(float64(dstW)/float64(sw), float64(dstH)/float64(sh))
		nw := max(1, int(math.Round(float64(sw)*s)))
		nh := max(1, int(math.Round(float64(sh)*s)))
		ox := (dstW - nw) / 2
		oy := (dstH - nh) / 2
		xdraw.CatmullRom.Scale(out, image.Rect(ox, oy, ox+nw, oy+nh), src, sb, xdraw.Over, nil)
		return out
	default:
		cardAspect := float64(dstW) / float64(dstH)
		imgAspect := float64(sw) / float64(sh)
		crop := sb
		if cardAspect > imgAspect {
			newH := max(1, int(math.Round(float64(sw)/cardAspect)))
			if newH < sh {
				pad := (sh - newH) / 2
				crop = image.Rect(sb.Min.X, sb.Min.Y+pad, sb.Max.X, sb.Min.Y+pad+newH)
			}
		} else {
			newW := max(1, int(math.Round(float64(sh)*cardAspect)))
			if newW < sw {
				pad := (sw - newW) / 2
				crop = image.Rect(sb.Min.X+pad, sb.Min.Y, sb.Min.X+pad+newW, sb.Max.Y)
			}
		}
		xdraw.CatmullRom.Scale(out, out.Bounds(), src, crop, xdraw.Over, nil)
		return out
	}
}

func drawDisc(dst *image.RGBA, cx, cy, rad float64, col color.NRGBA, clip *Rect) {
	a := float64(col.A) / 255.0
	if a <= 0 {
		return
	}
	minX := max(0, int(math.Floor(cx-rad-2)))
	maxX := min(dst.Rect.Dx()-1, int(math.Ceil(cx+rad+2)))
	minY := max(0, int(math.Floor(cy-rad-2)))
	maxY := min(dst.Rect.Dy()-1, int(math.Ceil(cy+rad+2)))
	if clip != nil {
		minX = max(minX, int(math.Floor(clip.X)))
		maxX = min(maxX, int(math.Ceil(clip.X+clip.W)))
		minY = max(minY, int(math.Floor(clip.Y)))
		maxY = min(maxY, int(math.Ceil(clip.Y+clip.H)))
	}
	for py := minY; py <= maxY; py++ {
		dy := float64(py) + 0.5 - cy
		for px := minX; px <= maxX; px++ {
			dx := float64(px) + 0.5 - cx
			d := math.Hypot(dx, dy) - rad
			cov := 1.0 - smoothstep(-0.65, 0.65, d)
			if cov > 0.002 {
				blendPixel(dst, px, py, col.R, col.G, col.B, cov*a)
			}
		}
	}
}

func strokeCircle(dst *image.RGBA, cx, cy, rad, width float64, col color.NRGBA) {
	a := float64(col.A) / 255.0
	if a <= 0 {
		return
	}
	hw := width * 0.5
	minX := max(0, int(math.Floor(cx-rad-hw-2)))
	maxX := min(dst.Rect.Dx()-1, int(math.Ceil(cx+rad+hw+2)))
	minY := max(0, int(math.Floor(cy-rad-hw-2)))
	maxY := min(dst.Rect.Dy()-1, int(math.Ceil(cy+rad+hw+2)))
	for py := minY; py <= maxY; py++ {
		dy := float64(py) + 0.5 - cy
		for px := minX; px <= maxX; px++ {
			dx := float64(px) + 0.5 - cx
			d := math.Abs(math.Hypot(dx, dy)-rad) - hw
			cov := 1.0 - smoothstep(-0.65, 0.65, d)
			if cov > 0.002 {
				blendPixel(dst, px, py, col.R, col.G, col.B, cov*a)
			}
		}
	}
}

func drawCapsule(dst *image.RGBA, ax, ay, bx, by, r0, r1 float64, col color.NRGBA, clip *Rect) {
	a := float64(col.A) / 255.0
	if a <= 0 {
		return
	}
	maxR := max(r0, r1)
	minX := max(0, int(math.Floor(min(ax, bx)-maxR-2)))
	maxX := min(dst.Rect.Dx()-1, int(math.Ceil(max(ax, bx)+maxR+2)))
	minY := max(0, int(math.Floor(min(ay, by)-maxR-2)))
	maxY := min(dst.Rect.Dy()-1, int(math.Ceil(max(ay, by)+maxR+2)))
	if clip != nil {
		minX = max(minX, int(math.Floor(clip.X)))
		maxX = min(maxX, int(math.Ceil(clip.X+clip.W)))
		minY = max(minY, int(math.Floor(clip.Y)))
		maxY = min(maxY, int(math.Ceil(clip.Y+clip.H)))
	}
	abx := bx - ax
	aby := by - ay
	abLenSq := abx*abx + aby*aby
	for py := minY; py <= maxY; py++ {
		fy := float64(py) + 0.5
		for px := minX; px <= maxX; px++ {
			fx := float64(px) + 0.5
			t := 0.0
			if abLenSq > 1e-6 {
				t = ((fx-ax)*abx + (fy-ay)*aby) / abLenSq
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
			}
			cx := ax + abx*t
			cy := ay + aby*t
			rad := r0 + (r1-r0)*t
			d := math.Hypot(fx-cx, fy-cy) - rad
			cov := 1.0 - smoothstep(-0.65, 0.65, d)
			if cov > 0.002 {
				blendPixel(dst, px, py, col.R, col.G, col.B, cov*a)
			}
		}
	}
}

func cubicBezierPoint(x0, y0, cx1, cy1, cx2, cy2, x1, y1, t float64) (float64, float64) {
	u := 1.0 - t
	u2 := u * u
	u3 := u2 * u
	t2 := t * t
	t3 := t2 * t
	return u3*x0 + 3*u2*t*cx1 + 3*u*t2*cx2 + t3*x1,
		u3*y0 + 3*u2*t*cy1 + 3*u*t2*cy2 + t3*y1
}

func drawSolidArrowhead(dst *image.RGBA, tipX, tipY, tx, ty, length float64, col color.NRGBA) {
	a := float64(col.A) / 255.0
	if a <= 0 {
		return
	}
	halfSpread := length * 0.45
	baseX := tipX - tx*length
	baseY := tipY - ty*length
	nx := -ty
	ny := tx
	leftX := baseX + nx*halfSpread
	leftY := baseY + ny*halfSpread
	rightX := baseX - nx*halfSpread
	rightY := baseY - ny*halfSpread
	minX := max(0, int(math.Floor(min(tipX, min(leftX, rightX))-2)))
	maxX := min(dst.Rect.Dx()-1, int(math.Ceil(max(tipX, max(leftX, rightX))+2)))
	minY := max(0, int(math.Floor(min(tipY, min(leftY, rightY))-2)))
	maxY := min(dst.Rect.Dy()-1, int(math.Ceil(max(tipY, max(leftY, rightY))+2)))
	for py := minY; py <= maxY; py++ {
		for px := minX; px <= maxX; px++ {
			fx := float64(px) + 0.5
			fy := float64(py) + 0.5
			relX := fx - tipX
			relY := fy - tipY
			along := -(relX*tx + relY*ty)
			perp := math.Abs(relX*nx + relY*ny)
			if along < -1.0 || along > length+1.0 {
				continue
			}
			maxPerp := (along / max(length, 1.0)) * halfSpread
			if along > length*0.80 {
				notch := (along - length*0.80) / (length * 0.20)
				if perp < notch*halfSpread*0.55 {
					continue
				}
			}
			d := max(perp-maxPerp, max(-along, along-length))
			cov := 1.0 - smoothstep(-0.65, 0.65, d)
			if cov > 0.002 {
				blendPixel(dst, px, py, col.R, col.G, col.B, cov*a)
			}
		}
	}
}

func drawWrappedText(dst *image.RGBA, x, y, maxW, maxH int, text string, scale int, col color.NRGBA) {
	if maxW < 12 || maxH < 10 {
		return
	}
	if scale < 1 {
		scale = 1
	}
	charW := 6 * scale
	lineH := 10 * scale
	cols := max(1, maxW/charW)
	curY := y
	for _, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(rawLine)
		for len(line) > 0 && curY+7*scale <= y+maxH {
			runes := []rune(line)
			take := min(len(runes), cols)
			drawBitmapText(dst, x, curY, string(runes[:take]), scale, col)
			line = strings.TrimSpace(string(runes[take:]))
			curY += lineH
		}
		if curY+7*scale > y+maxH {
			break
		}
	}
}

func encodeWithinBudget(img *image.RGBA, format string, jpegQuality, maxBytes int) ([]byte, string, int, int, error) {
	cur := img
	curFmt := format
	curQuality := jpegQuality
	for attempt := 0; attempt < 5; attempt++ {
		var buf bytes.Buffer
		var mimeType string
		var err error
		if curFmt == "jpeg" {
			mimeType = "image/jpeg"
			err = jpeg.Encode(&buf, cur, &jpeg.Options{Quality: curQuality})
		} else {
			mimeType = "image/png"
			err = png.Encode(&buf, cur)
		}
		if err != nil {
			return nil, "", 0, 0, err
		}
		if buf.Len() <= maxBytes {
			return buf.Bytes(), mimeType, cur.Rect.Dx(), cur.Rect.Dy(), nil
		}
		if curFmt == "png" {
			curFmt = "jpeg"
			continue
		}
		if curQuality > 70 {
			curQuality -= 12
			continue
		}
		nw := max(MinDim, cur.Rect.Dx()*3/4)
		nh := max(MinDim, cur.Rect.Dy()*3/4)
		if nw == cur.Rect.Dx() && nh == cur.Rect.Dy() {
			return buf.Bytes(), mimeType, cur.Rect.Dx(), cur.Rect.Dy(), nil
		}
		down := image.NewRGBA(image.Rect(0, 0, nw, nh))
		xdraw.BiLinear.Scale(down, down.Bounds(), cur, cur.Bounds(), xdraw.Over, nil)
		cur = down
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, cur, &jpeg.Options{Quality: 65}); err != nil {
		return nil, "", 0, 0, err
	}
	return buf.Bytes(), "image/jpeg", cur.Rect.Dx(), cur.Rect.Dy(), nil
}

func parseColor(raw string) (color.NRGBA, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "transparent") {
		return color.NRGBA{}, false
	}
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	} else if len(s) == 4 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2], s[3], s[3]})
	}
	if len(s) != 6 && len(s) != 8 {
		return color.NRGBA{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return color.NRGBA{}, false
	}
	if len(s) == 6 {
		return color.NRGBA{
			R: uint8((v >> 16) & 0xff),
			G: uint8((v >> 8) & 0xff),
			B: uint8(v & 0xff),
			A: 255,
		}, true
	}
	return color.NRGBA{
		R: uint8((v >> 24) & 0xff),
		G: uint8((v >> 16) & 0xff),
		B: uint8((v >> 8) & 0xff),
		A: uint8(v & 0xff),
	}, true
}

func clampInt(v, lo, hi, def int) int {
	if v <= 0 {
		return def
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
