package canvas

import (
	"bytes"
	"cmp"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"

	_ "golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	DefaultMaxRenderDim    = 1600
	MinRenderDim           = 128
	MaxRenderDim           = 4096
	DefaultMaxRenderBytes  = 8 * 1024 * 1024
	DefaultMaxDecodedNodes = 256
)

type Rect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"width"`
	H float64 `json:"height"`
}

func (r Rect) Empty() bool {
	return r.W <= 0 || r.H <= 0
}

func (r Rect) MaxX() float64 {
	return r.X + r.W
}

func (r Rect) MaxY() float64 {
	return r.Y + r.H
}

func (r Rect) Union(o Rect) Rect {
	if r.Empty() {
		return o
	}
	if o.Empty() {
		return r
	}
	minX := min(r.X, o.X)
	minY := min(r.Y, o.Y)
	maxX := max(r.MaxX(), o.MaxX())
	maxY := max(r.MaxY(), o.MaxY())
	return Rect{X: minX, Y: minY, W: maxX - minX, H: maxY - minY}
}

func (r Rect) Expand(pad float64) Rect {
	if r.Empty() {
		return r
	}
	return Rect{
		X: r.X - pad,
		Y: r.Y - pad,
		W: r.W + pad*2,
		H: r.H + pad*2,
	}
}

func (r Rect) Intersects(o Rect) bool {
	if r.Empty() || o.Empty() {
		return false
	}
	return r.X < o.MaxX() && r.MaxX() > o.X && r.Y < o.MaxY() && r.MaxY() > o.Y
}

type StrokePoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	P float64 `json:"p,omitempty"`
}

type Stroke struct {
	ID           string        `json:"id"`
	Tool         string        `json:"tool"`
	Color        string        `json:"color"`
	Width        float64       `json:"width"`
	Opacity      float64       `json:"opacity,omitempty"`
	TargetNodeID string        `json:"targetNodeId,omitempty"`
	Text         string        `json:"text,omitempty"`
	Index        int           `json:"index,omitempty"`
	Points       []StrokePoint `json:"points"`
}

type Group struct {
	ID    string `json:"id"`
	Label string `json:"label,omitempty"`
	Color string `json:"color,omitempty"`
}

type Edge struct {
	ID         string `json:"id"`
	FromNodeID string `json:"fromNodeId"`
	ToNodeID   string `json:"toNodeId"`
	Label      string `json:"label,omitempty"`
}

type RenderNode struct {
	ID            string
	Kind          string
	GroupID       string
	X             float64
	Y             float64
	W             float64
	H             float64
	ZOrder        int
	ImagePath     string
	DominantColor string
	Extension     string
	Label         string
	Text          string
	Prompt        string
	Status        string
	Selected      bool
}

func (n RenderNode) Rect() Rect {
	return Rect{X: n.X, Y: n.Y, W: n.W, H: n.H}
}

type Scene struct {
	Nodes          []RenderNode
	Groups         []Group
	Edges          []Edge
	Strokes        []Stroke
	SelectedEdgeID string
}

type RenderOptions struct {
	WorldRect       Rect
	MaxWidth        int
	MaxHeight       int
	MaxScale        float64
	Format          string
	JPEGQuality     int
	MaxBytes        int
	Dark            bool
	ShowGrid        bool
	ShowSelection   bool
	ShowLabels      bool
	MaxDecodedNodes int
}

type RenderedNodePlacement struct {
	ID          string
	LabelIndex  int
	WorldX      float64
	WorldY      float64
	WorldW      float64
	WorldH      float64
	RenderX     int
	RenderY     int
	RenderW     int
	RenderH     int
	ZOrder      int
	Selected    bool
	ImageLoaded bool
}

type RenderResult struct {
	Data       []byte
	MimeType   string
	Width      int
	Height     int
	WorldRect  Rect
	Scale      float64
	Placements []RenderedNodePlacement
}

type renderPalette struct {
	bg      color.RGBA
	surface color.RGBA
	border  color.RGBA
	dot     color.NRGBA
	accent  color.RGBA
	edgeDef color.RGBA
	badgeBg color.NRGBA
	badgeFg color.NRGBA
	textFg  color.NRGBA
	mutedFg color.NRGBA
	groupBg color.NRGBA
}

func paletteForTheme(dark bool) renderPalette {
	if dark {
		return renderPalette{
			bg:      color.RGBA{R: 22, G: 22, B: 26, A: 255},
			surface: color.RGBA{R: 36, G: 36, B: 43, A: 255},
			border:  color.RGBA{R: 68, G: 68, B: 82, A: 255},
			dot:     color.NRGBA{R: 255, G: 255, B: 255, A: 30},
			accent:  color.RGBA{R: 59, G: 130, B: 246, A: 255},
			edgeDef: color.RGBA{R: 108, G: 144, B: 206, A: 255},
			badgeBg: color.NRGBA{R: 15, G: 23, B: 42, A: 224},
			badgeFg: color.NRGBA{R: 255, G: 255, B: 255, A: 255},
			textFg:  color.NRGBA{R: 236, G: 239, B: 246, A: 255},
			mutedFg: color.NRGBA{R: 170, G: 176, B: 190, A: 255},
			groupBg: color.NRGBA{R: 255, G: 255, B: 255, A: 14},
		}
	}
	return renderPalette{
		bg:      color.RGBA{R: 247, G: 247, B: 249, A: 255},
		surface: color.RGBA{R: 236, G: 238, B: 243, A: 255},
		border:  color.RGBA{R: 200, G: 204, B: 214, A: 255},
		dot:     color.NRGBA{R: 0, G: 0, B: 0, A: 30},
		accent:  color.RGBA{R: 37, G: 99, B: 235, A: 255},
		edgeDef: color.RGBA{R: 82, G: 114, B: 174, A: 255},
		badgeBg: color.NRGBA{R: 15, G: 23, B: 42, A: 220},
		badgeFg: color.NRGBA{R: 255, G: 255, B: 255, A: 255},
		textFg:  color.NRGBA{R: 24, G: 28, B: 38, A: 255},
		mutedFg: color.NRGBA{R: 88, G: 94, B: 108, A: 255},
		groupBg: color.NRGBA{R: 0, G: 0, B: 0, A: 10},
	}
}

func StrokeWorldBounds(st Stroke) Rect {
	if st.TargetNodeID != "" || len(st.Points) == 0 {
		return Rect{}
	}
	minX := math.MaxFloat64
	minY := math.MaxFloat64
	maxX := -math.MaxFloat64
	maxY := -math.MaxFloat64
	for _, p := range st.Points {
		if p.X < minX {
			minX = p.X
		}
		if p.Y < minY {
			minY = p.Y
		}
		if p.X > maxX {
			maxX = p.X
		}
		if p.Y > maxY {
			maxY = p.Y
		}
	}
	pad := max(4.0, st.Width)
	return Rect{
		X: minX - pad,
		Y: minY - pad,
		W: max(1.0, maxX-minX) + pad*2,
		H: max(1.0, maxY-minY) + pad*2,
	}
}

func ComputeSceneBounds(scene Scene) Rect {
	var b Rect
	for _, n := range scene.Nodes {
		b = b.Union(n.Rect())
	}
	for _, st := range scene.Strokes {
		if st.TargetNodeID == "" {
			b = b.Union(StrokeWorldBounds(st))
		}
	}
	return b
}

func ShouldEdgeFlow(fromNodeID, toNodeID string, selectedSet map[string]bool) bool {
	n := len(selectedSet)
	if n == 0 {
		return false
	}
	if n == 1 {
		return selectedSet[fromNodeID] || selectedSet[toNodeID]
	}
	return selectedSet[fromNodeID] && selectedSet[toNodeID]
}

func RenderScene(scene Scene, opts RenderOptions) (*RenderResult, error) {
	world := opts.WorldRect
	if world.Empty() {
		world = ComputeSceneBounds(scene)
		if world.Empty() {
			world = Rect{X: -400, Y: -300, W: 800, H: 600}
		} else {
			world = world.Expand(48)
		}
	}

	maxW := clampInt(opts.MaxWidth, MinRenderDim, MaxRenderDim, DefaultMaxRenderDim)
	maxH := clampInt(opts.MaxHeight, MinRenderDim, MaxRenderDim, DefaultMaxRenderDim)
	maxScale := opts.MaxScale
	if maxScale <= 0 {
		maxScale = 4.0
	}
	maxBytes := opts.MaxBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxRenderBytes
	}
	maxDecoded := opts.MaxDecodedNodes
	if maxDecoded <= 0 {
		maxDecoded = DefaultMaxDecodedNodes
	}
	format := strings.ToLower(strings.TrimSpace(opts.Format))
	if format != "jpeg" && format != "jpg" {
		format = "png"
	} else {
		format = "jpeg"
	}
	jpegQuality := opts.JPEGQuality
	if jpegQuality < 30 || jpegQuality > 100 {
		jpegQuality = 88
	}

	scale := min(float64(maxW)/world.W, float64(maxH)/world.H)
	if scale > maxScale {
		scale = maxScale
	}
	if scale <= 0 {
		scale = 1.0
	}
	outW := max(1, int(math.Round(world.W*scale)))
	outH := max(1, int(math.Round(world.H*scale)))
	if outW > maxW {
		outW = maxW
	}
	if outH > maxH {
		outH = maxH
	}
	actualScale := min(float64(outW)/world.W, float64(outH)/world.H)
	offsetX := (float64(outW) - world.W*actualScale) * 0.5
	offsetY := (float64(outH) - world.H*actualScale) * 0.5

	pal := paletteForTheme(opts.Dark)
	img := image.NewRGBA(image.Rect(0, 0, outW, outH))
	fillSolid(img, pal.bg)

	if opts.ShowGrid {
		drawDotGrid(img, world, actualScale, offsetX, offsetY, pal.dot)
	}

	if len(scene.Groups) > 0 {
		drawGroups(img, scene.Nodes, scene.Groups, world, actualScale, offsetX, offsetY, pal)
	}

	nodeStrokes := make(map[string][]Stroke)
	worldStrokes := make([]Stroke, 0)
	for _, st := range scene.Strokes {
		if st.TargetNodeID != "" {
			nodeStrokes[st.TargetNodeID] = append(nodeStrokes[st.TargetNodeID], st)
		} else {
			worldStrokes = append(worldStrokes, st)
		}
	}

	visible := make([]RenderNode, 0, len(scene.Nodes))
	for _, n := range scene.Nodes {
		if n.Rect().Intersects(world) {
			visible = append(visible, n)
		}
	}
	slices.SortStableFunc(visible, func(a, b RenderNode) int {
		return cmp.Compare(a.ZOrder, b.ZOrder)
	})

	highQualityScale := len(visible) <= 24
	decodeRemaining := maxDecoded
	placements := make([]RenderedNodePlacement, 0, len(visible))

	for i, n := range visible {
		rx := (n.X-world.X)*actualScale + offsetX
		ry := (n.Y-world.Y)*actualScale + offsetY
		rw := n.W * actualScale
		rh := n.H * actualScale
		if rw < 1 || rh < 1 {
			continue
		}

		labelIdx := i + 1
		var decoded image.Image
		if n.Kind != "board" && n.Kind != "text" && n.ImagePath != "" && decodeRemaining > 0 && rw >= 10 && rh >= 10 {
			if srcImg, err := decodeImageFile(n.ImagePath); err == nil && srcImg != nil {
				decoded = srcImg
				decodeRemaining--
			}
		}

		drawCard(img, rx, ry, rw, rh, actualScale, decoded, n, pal, opts.ShowSelection, highQualityScale)

		if sts := nodeStrokes[n.ID]; len(sts) > 0 {
			clipRect := Rect{X: rx, Y: ry, W: rw, H: rh}
			offScale := max(0.4, min(n.W, n.H)/320.0) * actualScale
			eraseCol := pal.surface
			if n.Kind == "board" {
				eraseCol = color.RGBA{R: 255, G: 255, B: 255, A: 255}
			}
			for _, st := range sts {
				drawNodeStroke(img, st, rx, ry, rw, rh, offScale, clipRect, pal.accent, eraseCol)
			}
		}

		placements = append(placements, RenderedNodePlacement{
			ID:          n.ID,
			LabelIndex:  labelIdx,
			WorldX:      n.X,
			WorldY:      n.Y,
			WorldW:      n.W,
			WorldH:      n.H,
			RenderX:     int(math.Round(rx)),
			RenderY:     int(math.Round(ry)),
			RenderW:     max(1, int(math.Round(rw))),
			RenderH:     max(1, int(math.Round(rh))),
			ZOrder:      n.ZOrder,
			Selected:    n.Selected,
			ImageLoaded: decoded != nil,
		})
	}

	if len(worldStrokes) > 0 {
		for _, st := range worldStrokes {
			if !StrokeWorldBounds(st).Intersects(world) {
				continue
			}
			drawWorldStroke(img, st, world, actualScale, offsetX, offsetY, pal.accent, pal.bg)
		}
	}

	if len(scene.Edges) > 0 {
		drawEdges(img, scene.Nodes, scene.Edges, scene.SelectedEdgeID, world, actualScale, offsetX, offsetY, pal)
	}

	if opts.ShowLabels {
		for _, pl := range placements {
			if pl.RenderW < 24 || pl.RenderH < 20 {
				continue
			}
			drawLabelBadge(img, pl.RenderX, pl.RenderY, pl.RenderW, pl.RenderH, fmt.Sprintf("#%d", pl.LabelIndex), pl.Selected, pal)
		}
	}

	data, mimeType, finalW, finalH, err := encodeWithinBudget(img, format, jpegQuality, maxBytes)
	if err != nil {
		return nil, err
	}

	if finalW != outW && outW > 0 {
		ratioX := float64(finalW) / float64(outW)
		ratioY := float64(finalH) / float64(outH)
		actualScale *= ratioX
		for i := range placements {
			placements[i].RenderX = int(math.Round(float64(placements[i].RenderX) * ratioX))
			placements[i].RenderY = int(math.Round(float64(placements[i].RenderY) * ratioY))
			placements[i].RenderW = max(1, int(math.Round(float64(placements[i].RenderW)*ratioX)))
			placements[i].RenderH = max(1, int(math.Round(float64(placements[i].RenderH)*ratioY)))
		}
	}

	return &RenderResult{
		Data:       data,
		MimeType:   mimeType,
		Width:      finalW,
		Height:     finalH,
		WorldRect:  world,
		Scale:      actualScale,
		Placements: placements,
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

func drawDotGrid(dst *image.RGBA, world Rect, scale, offX, offY float64, dotCol color.NRGBA) {
	baseAlpha := float64(dotCol.A) / 255.0
	if baseAlpha <= 0 || scale <= 0 {
		return
	}
	spacing := 40.0
	if scale < 0.35 {
		spacing = 200.0
	} else if scale < 0.6 {
		spacing = 80.0
	}
	if spacing*scale < 10.0 {
		return
	}
	radiusPx := 1.25
	if scale < 0.5 {
		radiusPx = 0.95
	}
	startX := math.Floor(world.X/spacing) * spacing
	endX := world.MaxX() + spacing
	startY := math.Floor(world.Y/spacing) * spacing
	endY := world.MaxY() + spacing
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

func drawGroups(dst *image.RGBA, nodes []RenderNode, groups []Group, world Rect, scale, offX, offY float64, pal renderPalette) {
	boundsByID := make(map[string]Rect, len(groups))
	for _, n := range nodes {
		if n.GroupID == "" {
			continue
		}
		boundsByID[n.GroupID] = boundsByID[n.GroupID].Union(n.Rect())
	}
	for _, g := range groups {
		gb := boundsByID[g.ID]
		if gb.Empty() {
			continue
		}
		gb = gb.Expand(18)
		if !gb.Intersects(world) {
			continue
		}
		rx := (gb.X-world.X)*scale + offX
		ry := (gb.Y-world.Y)*scale + offY
		rw := gb.W * scale
		rh := gb.H * scale
		fillRoundedRectAlpha(dst, rx, ry, rw, rh, max(4.0, min(14.0, 14.0*scale)), pal.groupBg)
		strokeRoundedRect(dst, rx, ry, rw, rh, max(4.0, min(14.0, 14.0*scale)), 1.25, pal.border)
		if g.Label != "" && rw >= 48 {
			drawBitmapText(dst, int(math.Round(rx))+8, int(math.Round(ry))+6, g.Label, 1, pal.mutedFg)
		}
	}
}

func sdRoundBox(px, py, hx, hy, r float64) float64 {
	cr := min(r, min(hx, hy))
	qx := math.Abs(px) - hx + cr
	qy := math.Abs(py) - hy + cr
	return min(max(qx, qy), 0) + math.Hypot(max(qx, 0), max(qy, 0)) - cr
}

func drawCard(
	dst *image.RGBA,
	rx, ry, rw, rh, scale float64,
	decoded image.Image,
	node RenderNode,
	pal renderPalette,
	showSelection bool,
	highQuality bool,
) {
	radius := min(max(2.0, 8.0*scale), min(rw, rh)*0.25)
	cx := rx + rw*0.5
	cy := ry + rh*0.5
	hx := rw * 0.5
	hy := rh * 0.5

	baseFill := pal.surface
	switch node.Kind {
	case "board":
		baseFill = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	case "text":
		baseFill = pal.surface
	default:
		if parsed, ok := parseHexColor(node.DominantColor); ok {
			baseFill = parsed
		}
	}

	var scaled *image.RGBA
	dstW := max(1, int(math.Round(rw)))
	dstH := max(1, int(math.Round(rh)))
	if decoded != nil {
		scaled = resizeCover(decoded, dstW, dstH, highQuality)
	}

	ringPad := 0.0
	if showSelection && node.Selected {
		ringPad = 4.0
	}
	minX := max(0, int(math.Floor(rx-ringPad-2)))
	maxX := min(dst.Rect.Dx()-1, int(math.Ceil(rx+rw+ringPad+2)))
	minY := max(0, int(math.Floor(ry-ringPad-2)))
	maxY := min(dst.Rect.Dy()-1, int(math.Ceil(ry+rh+ringPad+2)))

	borderW := 1.0
	if node.Kind == "board" || node.Kind == "text" {
		borderW = 1.25
	}

	for py := minY; py <= maxY; py++ {
		ly := float64(py) + 0.5 - cy
		sy := int(math.Floor(float64(py) - ry))
		for px := minX; px <= maxX; px++ {
			lx := float64(px) + 0.5 - cx
			d := sdRoundBox(lx, ly, hx, hy, radius)
			if d <= 1.0 {
				cov := 1.0 - smoothstep(-0.6, 0.6, d)
				if cov > 0.002 {
					r, g, b := baseFill.R, baseFill.G, baseFill.B
					if scaled != nil {
						sx := int(math.Floor(float64(px) - rx))
						if sx >= 0 && sx < dstW && sy >= 0 && sy < dstH {
							soff := scaled.PixOffset(sx, sy)
							sa := float64(scaled.Pix[soff+3]) / 255.0
							if sa >= 0.996 {
								r = scaled.Pix[soff]
								g = scaled.Pix[soff+1]
								b = scaled.Pix[soff+2]
							} else if sa > 0.002 {
								inv := 1.0 - sa
								r = uint8(math.Round(float64(r)*inv + float64(scaled.Pix[soff])*sa))
								g = uint8(math.Round(float64(g)*inv + float64(scaled.Pix[soff+1])*sa))
								b = uint8(math.Round(float64(b)*inv + float64(scaled.Pix[soff+2])*sa))
							}
						}
					}
					if d > -borderW && (!showSelection || !node.Selected) {
						edgeK := smoothstep(-borderW-0.5, -borderW+0.5, d) * 0.65
						r = uint8(math.Round(float64(r)*(1-edgeK) + float64(pal.border.R)*edgeK))
						g = uint8(math.Round(float64(g)*(1-edgeK) + float64(pal.border.G)*edgeK))
						b = uint8(math.Round(float64(b)*(1-edgeK) + float64(pal.border.B)*edgeK))
					}
					blendPixel(dst, px, py, r, g, b, cov)
				}
			}
			if showSelection && node.Selected {
				ringW := 2.6
				ringOut := 1.0 - smoothstep(ringW*0.5-0.6, ringW*0.5+0.6, d)
				ringIn := smoothstep(-ringW*0.5-0.6, -ringW*0.5+0.6, d)
				ringMask := ringOut * ringIn
				if ringMask > 0.002 {
					blendPixel(dst, px, py, pal.accent.R, pal.accent.G, pal.accent.B, ringMask)
				}
			}
		}
	}

	if node.Kind == "text" && rw >= 36 && rh >= 24 {
		body := strings.TrimSpace(node.Text)
		if body == "" {
			body = strings.TrimSpace(node.Label)
		}
		if body != "" {
			drawWrappedText(dst, int(math.Round(rx))+10, int(math.Round(ry))+12, int(math.Round(rw))-20, int(math.Round(rh))-20, body, pal.textFg)
		}
		return
	}

	if scaled == nil && node.Kind != "board" && rw >= 36 && rh >= 24 {
		label := strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(node.Extension)), ".")
		if label == "" {
			if node.Kind == "ai_gen" {
				label = "AI"
			} else {
				label = "FILE"
			}
		}
		if len(label) > 8 {
			label = label[:8]
		}
		txtScale := 1
		if rw >= 110 && rh >= 80 {
			txtScale = 2
		}
		tw, th := measureBitmapText(label, txtScale)
		tx := int(math.Round(cx)) - tw/2
		ty := int(math.Round(cy)) - th/2
		drawBitmapText(dst, tx, ty, label, txtScale, pal.mutedFg)
	}
}

func drawWrappedText(dst *image.RGBA, x, y, maxW, maxH int, text string, col color.NRGBA) {
	if maxW < 12 || maxH < 10 {
		return
	}
	scale := 1
	charW := 6 * scale
	lineH := 10 * scale
	cols := max(1, maxW/charW)
	curY := y
	for _, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(rawLine)
		for len(line) > 0 && curY+7*scale <= y+maxH {
			runes := []rune(line)
			take := min(len(runes), cols)
			chunk := string(runes[:take])
			drawBitmapText(dst, x, curY, chunk, scale, col)
			line = strings.TrimSpace(string(runes[take:]))
			curY += lineH
		}
		if curY+7*scale > y+maxH {
			break
		}
	}
}

func drawLabelBadge(dst *image.RGBA, rx, ry, rw, rh int, text string, selected bool, pal renderPalette) {
	scale := 1
	if rw >= 140 && rh >= 90 {
		scale = 2
	}
	tw, th := measureBitmapText(text, scale)
	padX := 4 * scale
	padY := 3 * scale
	bw := tw + padX*2
	bh := th + padY*2
	bx := rx + 5
	by := ry + 5
	if bx+bw > dst.Rect.Dx() {
		bx = max(0, dst.Rect.Dx()-bw)
	}
	if by+bh > dst.Rect.Dy() {
		by = max(0, dst.Rect.Dy()-bh)
	}

	bg := pal.badgeBg
	if selected {
		bg = color.NRGBA{R: pal.accent.R, G: pal.accent.G, B: pal.accent.B, A: 235}
	}
	fillRoundedRectAlpha(dst, float64(bx), float64(by), float64(bw), float64(bh), float64(3*scale), bg)
	drawBitmapText(dst, bx+padX, by+padY, text, scale, pal.badgeFg)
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

func strokeRoundedRect(dst *image.RGBA, rx, ry, rw, rh, radius, width float64, col color.RGBA) {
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
				blendPixel(dst, px, py, col.R, col.G, col.B, cov)
			}
		}
	}
}

func strokeRGBA(st Stroke, fallback, eraseCol color.RGBA) (color.RGBA, float64) {
	if st.Tool == "eraser" {
		return eraseCol, 1.0
	}
	col := fallback
	if parsed, ok := parseHexColor(st.Color); ok {
		col = parsed
	}
	opacity := st.Opacity
	if opacity <= 0 || opacity > 1 {
		opacity = 1.0
	}
	return col, opacity
}

func drawNodeStroke(dst *image.RGBA, st Stroke, rx, ry, rw, rh, offScale float64, clip Rect, fallback, eraseCol color.RGBA) {
	if len(st.Points) == 0 {
		return
	}
	col, opacity := strokeRGBA(st, fallback, eraseCol)
	baseW := st.Width
	if baseW <= 0 {
		baseW = 4.0
	}
	pts := make([]StrokePoint, len(st.Points))
	for i, p := range st.Points {
		pts[i] = StrokePoint{
			X: rx + p.X*rw,
			Y: ry + p.Y*rh,
			P: p.P,
		}
	}
	drawScreenStroke(dst, st.Tool, st.Text, st.Index, pts, baseW*offScale, col, opacity, &clip)
}

func drawWorldStroke(dst *image.RGBA, st Stroke, world Rect, scale, offX, offY float64, fallback, eraseCol color.RGBA) {
	if len(st.Points) == 0 {
		return
	}
	col, opacity := strokeRGBA(st, fallback, eraseCol)
	baseW := st.Width
	if baseW <= 0 {
		baseW = 4.0
	}
	pts := make([]StrokePoint, len(st.Points))
	for i, p := range st.Points {
		pts[i] = StrokePoint{
			X: (p.X-world.X)*scale + offX,
			Y: (p.Y-world.Y)*scale + offY,
			P: p.P,
		}
	}
	drawScreenStroke(dst, st.Tool, st.Text, st.Index, pts, baseW*scale, col, opacity, nil)
}

func drawScreenStroke(dst *image.RGBA, tool, text string, index int, pts []StrokePoint, baseWidthPx float64, col color.RGBA, opacity float64, clip *Rect) {
	if len(pts) == 0 {
		return
	}
	if tool == "pin" {
		r := max(6.0, baseWidthPx*1.6)
		drawDisc(dst, pts[0].X, pts[0].Y, r, col, opacity, clip)
		if index > 0 {
			label := strconv.Itoa(index)
			tw, th := measureBitmapText(label, 1)
			drawBitmapText(dst, int(math.Round(pts[0].X))-tw/2, int(math.Round(pts[0].Y))-th/2, label, 1, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
		return
	}
	if tool == "text" && strings.TrimSpace(text) != "" {
		drawBitmapText(dst, int(math.Round(pts[0].X)), int(math.Round(pts[0].Y)), text, 2, color.NRGBA{R: col.R, G: col.G, B: col.B, A: 255})
		return
	}
	if len(pts) == 1 {
		rad := max(0.8, baseWidthPx*0.5)
		drawDisc(dst, pts[0].X, pts[0].Y, rad, col, opacity, clip)
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		p0 := pts[i]
		p1 := pts[i+1]
		w0 := baseWidthPx
		w1 := baseWidthPx
		if p0.P > 0 {
			w0 *= 0.35 + 0.65*min(1.5, p0.P)
		}
		if p1.P > 0 {
			w1 *= 0.35 + 0.65*min(1.5, p1.P)
		}
		drawCapsule(dst, p0.X, p0.Y, p1.X, p1.Y, max(0.6, w0*0.5), max(0.6, w1*0.5), col, opacity, clip)
	}
	if tool == "arrow" && len(pts) >= 2 {
		last := pts[len(pts)-1]
		prev := pts[len(pts)-2]
		dx := last.X - prev.X
		dy := last.Y - prev.Y
		l := math.Hypot(dx, dy)
		if l > 1e-4 {
			drawSolidArrowhead(dst, last.X, last.Y, dx/l, dy/l, max(10.0, baseWidthPx*3.2), col)
		}
	}
}

func drawDisc(dst *image.RGBA, cx, cy, rad float64, col color.RGBA, opacity float64, clip *Rect) {
	minX := max(0, int(math.Floor(cx-rad-2)))
	maxX := min(dst.Rect.Dx()-1, int(math.Ceil(cx+rad+2)))
	minY := max(0, int(math.Floor(cy-rad-2)))
	maxY := min(dst.Rect.Dy()-1, int(math.Ceil(cy+rad+2)))
	if clip != nil {
		minX = max(minX, int(math.Floor(clip.X)))
		maxX = min(maxX, int(math.Ceil(clip.MaxX())))
		minY = max(minY, int(math.Floor(clip.Y)))
		maxY = min(maxY, int(math.Ceil(clip.MaxY())))
	}
	for py := minY; py <= maxY; py++ {
		dy := float64(py) + 0.5 - cy
		for px := minX; px <= maxX; px++ {
			dx := float64(px) + 0.5 - cx
			d := math.Hypot(dx, dy) - rad
			cov := 1.0 - smoothstep(-0.65, 0.65, d)
			if cov > 0.002 {
				blendPixel(dst, px, py, col.R, col.G, col.B, cov*opacity)
			}
		}
	}
}

func drawCapsule(dst *image.RGBA, ax, ay, bx, by, r0, r1 float64, col color.RGBA, opacity float64, clip *Rect) {
	maxR := max(r0, r1)
	minX := max(0, int(math.Floor(min(ax, bx)-maxR-2)))
	maxX := min(dst.Rect.Dx()-1, int(math.Ceil(max(ax, bx)+maxR+2)))
	minY := max(0, int(math.Floor(min(ay, by)-maxR-2)))
	maxY := min(dst.Rect.Dy()-1, int(math.Ceil(max(ay, by)+maxR+2)))
	if clip != nil {
		minX = max(minX, int(math.Floor(clip.X)))
		maxX = min(maxX, int(math.Ceil(clip.MaxX())))
		minY = max(minY, int(math.Floor(clip.Y)))
		maxY = min(maxY, int(math.Ceil(clip.MaxY())))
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
				blendPixel(dst, px, py, col.R, col.G, col.B, cov*opacity)
			}
		}
	}
}

func edgeBezierControls(x0, y0, x1, y1 float64) (cx1, cy1, cx2, cy2 float64) {
	span := math.Abs(x1 - x0)
	handle := max(44.0, min(180.0, span*0.45))
	return x0 + handle, y0, x1 - handle, y1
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

func drawEdges(dst *image.RGBA, nodes []RenderNode, edges []Edge, selectedEdgeID string, world Rect, scale, offX, offY float64, pal renderPalette) {
	byID := make(map[string]RenderNode, len(nodes))
	selectedSet := make(map[string]bool)
	for _, n := range nodes {
		byID[n.ID] = n
		if n.Selected {
			selectedSet[n.ID] = true
		}
	}
	for _, e := range edges {
		fromN, ok0 := byID[e.FromNodeID]
		toN, ok1 := byID[e.ToNodeID]
		if !ok0 || !ok1 {
			continue
		}
		x0 := (fromN.X+fromN.W-world.X)*scale + offX
		y0 := (fromN.Y+fromN.H*0.5-world.Y)*scale + offY
		x1 := (toN.X-world.X)*scale + offX
		y1 := (toN.Y+toN.H*0.5-world.Y)*scale + offY
		cx1, cy1, cx2, cy2 := edgeBezierControls(x0, y0, x1, y1)

		isSel := selectedEdgeID != "" && e.ID == selectedEdgeID
		isFlow := isSel || ShouldEdgeFlow(e.FromNodeID, e.ToNodeID, selectedSet)

		col := pal.edgeDef
		widthPx := max(2.2, 2.6*scale)
		if isSel {
			col = pal.accent
			widthPx = max(3.4, 3.9*scale)
		} else if isFlow {
			col = pal.accent
			widthPx = max(2.7, 3.1*scale)
		}

		const steps = 28
		ax, ay := x0, y0
		var prevX, prevY float64
		for i := 1; i <= steps; i++ {
			t := float64(i) / float64(steps)
			bx, by := cubicBezierPoint(x0, y0, cx1, cy1, cx2, cy2, x1, y1, t)
			segCol := col
			if isFlow {
				pulse := smoothstep(0.18, 0.45, t) * (1.0 - smoothstep(0.45, 0.78, t))
				boost := 0.48
				if isSel {
					boost = 0.72
				}
				k := pulse * boost
				segCol = color.RGBA{
					R: uint8(math.Round(float64(col.R)*(1-k) + 255*k)),
					G: uint8(math.Round(float64(col.G)*(1-k) + 255*k)),
					B: uint8(math.Round(float64(col.B)*(1-k) + 255*k)),
					A: 255,
				}
			}
			drawCapsule(dst, ax, ay, bx, by, widthPx*0.5, widthPx*0.5, segCol, 1.0, nil)
			if i == steps {
				prevX, prevY = ax, ay
			}
			ax, ay = bx, by
		}
		dx := x1 - prevX
		dy := y1 - prevY
		d := math.Hypot(dx, dy)
		if d < 1e-4 {
			dx, dy, d = 1, 0, 1
		}
		arrowLen := max(9.5, 11.5*scale)
		if isSel {
			arrowLen *= 1.18
		}
		drawSolidArrowhead(dst, x1, y1, dx/d, dy/d, arrowLen, col)
	}
}

func drawSolidArrowhead(dst *image.RGBA, tipX, tipY, tx, ty, length float64, col color.RGBA) {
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
				blendPixel(dst, px, py, col.R, col.G, col.B, cov)
			}
		}
	}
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

func decodeImageFile(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	return img, nil
}

func resizeCover(src image.Image, dstW, dstH int, highQuality bool) *image.RGBA {
	sb := src.Bounds()
	sw := sb.Dx()
	sh := sb.Dy()
	if sw <= 0 || sh <= 0 || dstW <= 0 || dstH <= 0 {
		return nil
	}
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
	out := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	if highQuality {
		xdraw.CatmullRom.Scale(out, out.Bounds(), src, crop, xdraw.Over, nil)
	} else {
		xdraw.BiLinear.Scale(out, out.Bounds(), src, crop, xdraw.Over, nil)
	}
	return out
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
		nw := max(MinRenderDim, cur.Rect.Dx()*3/4)
		nh := max(MinRenderDim, cur.Rect.Dy()*3/4)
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

func parseHexColor(raw string) (color.RGBA, bool) {
	s := strings.TrimSpace(strings.TrimPrefix(raw, "#"))
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return color.RGBA{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return color.RGBA{}, false
	}
	return color.RGBA{
		R: uint8((v >> 16) & 0xff),
		G: uint8((v >> 8) & 0xff),
		B: uint8(v & 0xff),
		A: 255,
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
