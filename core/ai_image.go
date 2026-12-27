package core

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "golang.org/x/image/bmp"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
	_ "golang.org/x/image/webp"
)

const (
	AIImageOpGenerate = "generate"
	AIImageOpEdit     = "edit"
	AIImageOpOutpaint = "outpaint"
	AIImageOpUpscale  = "upscale"
	AIImageOpCutout   = "cutout"
)

type AIImageSettings struct {
	BaseURL     string   `json:"baseUrl"`
	APIKey      string   `json:"apiKey"`
	Model       string   `json:"model"`
	Models      []string `json:"models,omitempty"`
	DefaultSize string   `json:"defaultSize"`
	UseProxy    bool     `json:"useProxy"`
}

func DefaultAIImageSettings() AIImageSettings {
	return AIImageSettings{
		DefaultSize: "1024x1024",
	}
}

func NormalizeAIImageSettings(s AIImageSettings) AIImageSettings {
	s.BaseURL = strings.TrimRight(strings.TrimSpace(s.BaseURL), "/")
	s.APIKey = strings.TrimSpace(s.APIKey)
	s.Model = strings.TrimSpace(s.Model)
	s.DefaultSize = strings.TrimSpace(s.DefaultSize)
	if s.DefaultSize == "" {
		s.DefaultSize = "1024x1024"
	}
	seen := make(map[string]bool, len(s.Models)+1)
	models := make([]string, 0, len(s.Models)+1)
	for _, m := range s.Models {
		m = strings.TrimSpace(m)
		if m == "" || seen[m] {
			continue
		}
		seen[m] = true
		models = append(models, m)
	}
	if s.Model != "" && !seen[s.Model] {
		models = append([]string{s.Model}, models...)
	}
	if s.Model == "" && len(models) > 0 {
		s.Model = models[0]
	}
	s.Models = models
	return s
}

func (s AIImageSettings) AvailableModels() []string {
	norm := NormalizeAIImageSettings(s)
	return norm.Models
}

func (s AIImageSettings) Configured() bool {
	return s.BaseURL != "" && s.APIKey != "" && (s.Model != "" || len(s.Models) > 0)
}

type AIImageReference struct {
	Name        string         `json:"name,omitempty"`
	Description string         `json:"description,omitempty"`
	ItemID      string         `json:"itemId,omitempty"`
	ItemIDs     []string       `json:"itemIds,omitempty"`
	Strokes     []CanvasStroke `json:"strokes,omitempty"`
	Width       float64        `json:"width,omitempty"`
	Height      float64        `json:"height,omitempty"`
}

type AIImageGenerateRequest struct {
	Prompt         string             `json:"prompt"`
	Size           string             `json:"size,omitempty"`
	Model          string             `json:"model,omitempty"`
	Operation      string             `json:"operation,omitempty"`
	OutpaintScale  float64            `json:"outpaintScale,omitempty"`
	OutpaintAspect string             `json:"outpaintAspect,omitempty"`
	RefItemID      string             `json:"refItemId,omitempty"`
	RefStrokes     []CanvasStroke     `json:"refStrokes,omitempty"`
	RefWidth       float64            `json:"refWidth,omitempty"`
	RefHeight      float64            `json:"refHeight,omitempty"`
	References     []AIImageReference `json:"references,omitempty"`
}

type AIImageGenerateResult struct {
	Item   *Item  `json:"item"`
	Model  string `json:"model"`
	Size   string `json:"size"`
	Prompt string `json:"prompt"`
}

func parseHexColorRGBA(hexStr string) color.NRGBA {
	s := strings.TrimPrefix(strings.TrimSpace(hexStr), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 && len(s) != 8 {
		return color.NRGBA{R: 255, G: 59, B: 48, A: 255}
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return color.NRGBA{R: 255, G: 59, B: 48, A: 255}
	}
	if len(s) == 6 {
		return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
	}
	return color.NRGBA{R: uint8(v >> 24), G: uint8(v >> 16), B: uint8(v >> 8), A: uint8(v)}
}

func distToSegment(px, py, ax, ay, bx, by float64) float64 {
	dx := bx - ax
	dy := by - ay
	lenSq := dx*dx + dy*dy
	if lenSq <= 1e-6 {
		return math.Hypot(px-ax, py-ay)
	}
	t := ((px-ax)*dx + (py-ay)*dy) / lenSq
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return math.Hypot(px-(ax+t*dx), py-(ay+t*dy))
}

func drawThickSegment(dst *image.NRGBA, x0, y0, x1, y1, radius float64, c color.NRGBA, erase bool) {
	if radius < 0.5 {
		radius = 0.5
	}
	b := dst.Bounds()
	minX := max(b.Min.X, int(math.Floor(min(x0, x1)-radius-1)))
	maxX := min(b.Max.X-1, int(math.Ceil(max(x0, x1)+radius+1)))
	minY := max(b.Min.Y, int(math.Floor(min(y0, y1)-radius-1)))
	maxY := min(b.Max.Y-1, int(math.Ceil(max(y0, y1)+radius+1)))
	srcA := float64(c.A) / 255.0

	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			d := distToSegment(px, py, x0, y0, x1, y1)
			if d > radius+0.75 {
				continue
			}
			cov := 1.0
			if d > radius-0.75 {
				cov = (radius + 0.75 - d) / 1.5
			}
			if cov <= 0 {
				continue
			}
			idx := dst.PixOffset(x, y)
			if erase {
				keep := 1.0 - cov
				dst.Pix[idx+3] = uint8(float64(dst.Pix[idx+3]) * keep)
				continue
			}
			sa := srcA * cov
			da := float64(dst.Pix[idx+3]) / 255.0
			oa := sa + da*(1-sa)
			if oa <= 1e-6 {
				continue
			}
			dst.Pix[idx+0] = uint8((float64(c.R)*sa + float64(dst.Pix[idx+0])*da*(1-sa)) / oa)
			dst.Pix[idx+1] = uint8((float64(c.G)*sa + float64(dst.Pix[idx+1])*da*(1-sa)) / oa)
			dst.Pix[idx+2] = uint8((float64(c.B)*sa + float64(dst.Pix[idx+2])*da*(1-sa)) / oa)
			dst.Pix[idx+3] = uint8(oa * 255.0)
		}
	}
}

func drawScaledLabel(dst *image.NRGBA, text string, cx, cy float64, scale int, col color.NRGBA) {
	if text == "" {
		return
	}
	if scale < 1 {
		scale = 1
	}
	face := basicfont.Face7x13
	tw := font.MeasureString(face, text).Ceil()
	th := 13
	if tw <= 0 {
		return
	}
	tmp := image.NewAlpha(image.Rect(0, 0, tw+2, th+2))
	d := &font.Drawer{
		Dst:  tmp,
		Src:  image.Opaque,
		Face: face,
		Dot:  fixed.P(1, 11),
	}
	d.DrawString(text)
	b := dst.Bounds()
	startX := int(math.Round(cx - float64(tw*scale)*0.5))
	startY := int(math.Round(cy - float64(th*scale)*0.5))
	for y := 0; y < th+2; y++ {
		for x := 0; x < tw+2; x++ {
			a := tmp.AlphaAt(x, y).A
			if a == 0 {
				continue
			}
			for sy := 0; sy < scale; sy++ {
				dy := startY + y*scale + sy
				if dy < b.Min.Y || dy >= b.Max.Y {
					continue
				}
				for sx := 0; sx < scale; sx++ {
					dx := startX + x*scale + sx
					if dx < b.Min.X || dx >= b.Max.X {
						continue
					}
					idx := dst.PixOffset(dx, dy)
					dst.Pix[idx+0] = col.R
					dst.Pix[idx+1] = col.G
					dst.Pix[idx+2] = col.B
					dst.Pix[idx+3] = col.A
				}
			}
		}
	}
}

func drawFilledRect(dst *image.NRGBA, x0, y0, x1, y1 int, col color.NRGBA) {
	b := dst.Bounds()
	x0 = max(b.Min.X, x0)
	y0 = max(b.Min.Y, y0)
	x1 = min(b.Max.X, x1)
	y1 = min(b.Max.Y, y1)
	srcA := float64(col.A) / 255.0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			idx := dst.PixOffset(x, y)
			da := float64(dst.Pix[idx+3]) / 255.0
			oa := srcA + da*(1-srcA)
			if oa <= 1e-6 {
				continue
			}
			dst.Pix[idx+0] = uint8((float64(col.R)*srcA + float64(dst.Pix[idx+0])*da*(1-srcA)) / oa)
			dst.Pix[idx+1] = uint8((float64(col.G)*srcA + float64(dst.Pix[idx+1])*da*(1-srcA)) / oa)
			dst.Pix[idx+2] = uint8((float64(col.B)*srcA + float64(dst.Pix[idx+2])*da*(1-srcA)) / oa)
			dst.Pix[idx+3] = uint8(oa * 255.0)
		}
	}
}

func renderStrokesOnNRGBA(out *image.NRGBA, strokes []CanvasStroke) {
	if len(strokes) == 0 {
		return
	}
	w := out.Bounds().Dx()
	h := out.Bounds().Dy()
	layer := image.NewNRGBA(image.Rect(0, 0, w, h))
	scale := math.Min(float64(w), float64(h)) / 320.0
	if scale < 0.5 {
		scale = 0.5
	}
	pressureScale := func(p float64) float64 {
		if p <= 0 {
			return 1.0
		}
		if p > 1 {
			p = 1
		}
		return 0.18 + 0.82*math.Pow(p, 0.85)
	}
	for _, s := range strokes {
		if len(s.Points) == 0 {
			continue
		}
		col := parseHexColorRGBA(s.Color)
		if s.Opacity > 0 && s.Opacity < 1 {
			col.A = uint8(float64(col.A) * s.Opacity)
		}
		sw := s.Width
		if sw <= 0 {
			sw = 4
		}
		radius := (sw * scale) * 0.5

		switch s.Tool {
		case CanvasStrokeToolPin:
			px := s.Points[0].X * float64(w)
			py := s.Points[0].Y * float64(h)
			pinR := max(10.0, 11.0*scale)
			drawThickSegment(layer, px, py, px, py, pinR+max(1.5, 2.0*scale), color.NRGBA{R: 255, G: 255, B: 255, A: 255}, false)
			drawThickSegment(layer, px, py, px, py, pinR, col, false)
			label := strconv.Itoa(s.Index)
			if s.Index <= 0 {
				label = "•"
			}
			txtScale := max(1, int(math.Round(scale*1.2)))
			drawScaledLabel(layer, label, px, py, txtScale, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			continue
		case CanvasStrokeToolArrow:
			x0 := s.Points[0].X * float64(w)
			y0 := s.Points[0].Y * float64(h)
			last := s.Points[len(s.Points)-1]
			x1 := last.X * float64(w)
			y1 := last.Y * float64(h)
			drawThickSegment(layer, x0, y0, x1, y1, radius, col, false)
			dx := x1 - x0
			dy := y1 - y0
			segLen := math.Hypot(dx, dy)
			if segLen > 1 {
				ux, uy := dx/segLen, dy/segLen
				headLen := max(radius*4.5, min(segLen*0.35, 18.0*scale))
				wing := headLen * 0.58
				bx := x1 - ux*headLen
				by := y1 - uy*headLen
				px, py := -uy, ux
				drawThickSegment(layer, x1, y1, bx+px*wing, by+py*wing, radius, col, false)
				drawThickSegment(layer, x1, y1, bx-px*wing, by-py*wing, radius, col, false)
			}
			continue
		case CanvasStrokeToolText:
			px := s.Points[0].X * float64(w)
			py := s.Points[0].Y * float64(h)
			txt := strings.TrimSpace(s.Text)
			if txt == "" {
				continue
			}
			txtScale := max(1, int(math.Round(scale*1.2)))
			tw := font.MeasureString(basicfont.Face7x13, txt).Ceil() * txtScale
			th := 13 * txtScale
			padX := int(math.Round(6 * scale))
			padY := int(math.Round(4 * scale))
			drawFilledRect(layer, int(px)-padX, int(py)-th/2-padY, int(px)+tw+padX, int(py)+th/2+padY, color.NRGBA{R: 18, G: 18, B: 22, A: 215})
			drawScaledLabel(layer, txt, px+float64(tw)*0.5, py, txtScale, col)
			continue
		}

		erase := s.Tool == CanvasStrokeToolEraser
		if len(s.Points) == 1 {
			px := s.Points[0].X * float64(w)
			py := s.Points[0].Y * float64(h)
			drawThickSegment(layer, px, py, px, py, radius*pressureScale(s.Points[0].P), col, erase)
			continue
		}
		for i := 1; i < len(s.Points); i++ {
			x0 := s.Points[i-1].X * float64(w)
			y0 := s.Points[i-1].Y * float64(h)
			x1 := s.Points[i].X * float64(w)
			y1 := s.Points[i].Y * float64(h)
			pAvg := 0.5 * (pressureScale(s.Points[i-1].P) + pressureScale(s.Points[i].P))
			drawThickSegment(layer, x0, y0, x1, y1, radius*pAvg, col, erase)
		}
	}
	draw.Draw(out, out.Bounds(), layer, image.Point{}, draw.Over)
}

func CompositeWhiteboardImage(boardW, boardH float64, strokes []CanvasStroke) ([]byte, error) {
	if boardW <= 0 {
		boardW = 512
	}
	if boardH <= 0 {
		boardH = 512
	}
	maxSide := 1024.0
	scale := maxSide / math.Max(boardW, boardH)
	w := max(64, int(math.Round(boardW*scale)))
	h := max(64, int(math.Round(boardH*scale)))
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Bounds(), &image.Uniform{C: color.NRGBA{R: 255, G: 255, B: 255, A: 255}}, image.Point{}, draw.Src)
	renderStrokesOnNRGBA(out, strokes)
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func CompositeOriginalAndAnnotatedImages(imagePath string, strokes []CanvasStroke) ([]byte, []byte, error) {
	f, err := os.Open(imagePath)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		return nil, nil, err
	}
	bounds := src.Bounds()
	w := bounds.Dx()
	h := bounds.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Bounds(), src, bounds.Min, draw.Src)

	var origBuf bytes.Buffer
	if err := png.Encode(&origBuf, out); err != nil {
		return nil, nil, err
	}
	if len(strokes) == 0 {
		return origBuf.Bytes(), nil, nil
	}

	renderStrokesOnNRGBA(out, strokes)
	var annBuf bytes.Buffer
	if err := png.Encode(&annBuf, out); err != nil {
		return nil, nil, err
	}
	return origBuf.Bytes(), annBuf.Bytes(), nil
}

func CompositeAnnotatedImage(imagePath string, strokes []CanvasStroke) ([]byte, error) {
	origBytes, annBytes, err := CompositeOriginalAndAnnotatedImages(imagePath, strokes)
	if err != nil {
		return nil, err
	}
	if len(annBytes) > 0 {
		return annBytes, nil
	}
	return origBytes, nil
}

func CompositeOutpaintImage(imagePath string, scale float64, aspect string) ([]byte, error) {
	f, err := os.Open(imagePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	bounds := src.Bounds()
	sw := bounds.Dx()
	sh := bounds.Dy()
	if sw <= 0 || sh <= 0 {
		return nil, errors.New("invalid source image dimensions")
	}
	if scale <= 1.0 {
		scale = 1.5
	}
	if scale > 3.0 {
		scale = 3.0
	}
	dw := int(math.Round(float64(sw) * scale))
	dh := int(math.Round(float64(sh) * scale))

	switch strings.TrimSpace(aspect) {
	case "16:9":
		target := 16.0 / 9.0
		dw = max(sw, int(math.Round(float64(sh)*target)))
		dh = max(sh, int(math.Round(float64(dw)/target)))
	case "9:16":
		target := 9.0 / 16.0
		dh = max(sh, int(math.Round(float64(sw)/target)))
		dw = max(sw, int(math.Round(float64(dh)*target)))
	case "1:1":
		side := max(sw, sh)
		if side == sw && side == sh {
			side = int(math.Round(float64(side) * scale))
		}
		dw, dh = side, side
	case "4:3":
		target := 4.0 / 3.0
		dw = max(sw, int(math.Round(float64(sh)*target)))
		dh = max(sh, int(math.Round(float64(dw)/target)))
	case "3:4":
		target := 3.0 / 4.0
		dh = max(sh, int(math.Round(float64(sw)/target)))
		dw = max(sw, int(math.Round(float64(dh)*target)))
	}

	out := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	ox := (dw - sw) / 2
	oy := (dh - sh) / 2
	draw.Draw(out, image.Rect(ox, oy, ox+sw, oy+sh), src, bounds.Min, draw.Src)

	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (m *LibraryManager) newAIImageHTTPClient(useProxy bool) *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if useProxy && m.userData != nil {
		tr = CreateProxyTransport(m.userData.GetNetworkSettings())
	} else {
		tr.Proxy = nil
	}
	return &http.Client{
		Transport: tr,
		Timeout:   180 * time.Second,
	}
}

func (m *LibraryManager) FetchAIImageModels(ctx context.Context, baseURL, apiKey string, useProxy bool) ([]string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	apiKey = strings.TrimSpace(apiKey)
	if baseURL == "" {
		return nil, errors.New("base URL is required")
	}
	client := m.newAIImageHTTPClient(useProxy)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/models", nil)
	if err != nil {
		return nil, err
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("fetch models HTTP %d: %s", resp.StatusCode, strings.TrimSpace(extractAPIErrorMessage(body)))
	}
	var parsed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Models []json.RawMessage `json:"models"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("decode models response: %w", err)
	}
	seen := make(map[string]bool)
	out := make([]string, 0, len(parsed.Data)+len(parsed.Models))
	addModel := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		out = append(out, id)
	}
	for _, d := range parsed.Data {
		addModel(d.ID)
	}
	for _, raw := range parsed.Models {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			addModel(s)
			continue
		}
		var obj struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		if json.Unmarshal(raw, &obj) == nil {
			if obj.ID != "" {
				addModel(obj.ID)
			} else if obj.Name != "" {
				addModel(obj.Name)
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

func detectGeneratedImageExt(data []byte, contentType string) string {
	ct := strings.ToLower(contentType)
	switch {
	case strings.Contains(ct, "jpeg"), strings.Contains(ct, "jpg"):
		return ".jpg"
	case strings.Contains(ct, "webp"):
		return ".webp"
	case strings.Contains(ct, "png"):
		return ".png"
	}
	if len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return ".jpg"
	}
	if len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return ".webp"
	}
	return ".png"
}

func aiImageShortName(prompt string) string {
	p := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(prompt, "\n", " "), "\r", " "))
	runes := []rune(p)
	if len(runes) > 36 {
		p = string(runes[:36])
	}
	if p == "" {
		return "AI Generated"
	}
	return p
}

func defaultPromptForOperation(op string) string {
	switch op {
	case AIImageOpOutpaint:
		return "Seamlessly outpaint and expand the transparent border areas around the image, naturally extending the background, lighting, textures, and composition while keeping the original central content intact."
	case AIImageOpUpscale:
		return "Upscale and enhance this image to ultra-high definition with crisp fine details, natural textures, and clean edges while faithfully preserving the original composition, colors, and subjects."
	case AIImageOpCutout:
		return "Extract and isolate the main foreground subject cleanly and remove the entire background, returning only the subject with crisp edges on a transparent background."
	default:
		return ""
	}
}

func (m *LibraryManager) resolveItemFilePath(itemID string) (string, error) {
	item, err := m.GetItem(itemID)
	if err != nil || item == nil {
		return "", errors.New("reference item not found")
	}
	imgPath := item.FilePath
	if imgPath == "" && item.ItemPath != "" && item.Filename != "" {
		imgPath = filepath.Join(item.ItemPath, item.Filename)
	}
	if imgPath == "" {
		return "", errors.New("reference item file path unavailable")
	}
	return imgPath, nil
}

func (m *LibraryManager) GenerateAIImage(ctx context.Context, req AIImageGenerateRequest) (*AIImageGenerateResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	op := strings.TrimSpace(req.Operation)
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		prompt = defaultPromptForOperation(op)
	}
	if prompt == "" {
		return nil, errors.New("prompt is required")
	}
	if m.userData == nil {
		return nil, errors.New("user data store unavailable")
	}
	cfg := m.userData.GetAIImageSettings()
	if !cfg.Configured() {
		return nil, errors.New("AI image API is not configured (set Base URL, API Key, and Model)")
	}
	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = cfg.Model
	}
	if model == "" && len(cfg.Models) > 0 {
		model = cfg.Models[0]
	}
	size := strings.TrimSpace(req.Size)
	if size == "" {
		size = cfg.DefaultSize
	}

	client := m.newAIImageHTTPClient(cfg.UseProxy)

	refs := make([]AIImageReference, 0, len(req.References)+1)
	if len(req.References) > 0 {
		refs = append(refs, req.References...)
	} else if strings.TrimSpace(req.RefItemID) != "" || len(req.RefStrokes) > 0 {
		refs = append(refs, AIImageReference{
			ItemID:  req.RefItemID,
			Strokes: req.RefStrokes,
			Width:   req.RefWidth,
			Height:  req.RefHeight,
		})
	}

	var guideParts []string
	hasAnnotatedImage := false
	var refImages [][]byte
	for _, ref := range refs {
		refName := strings.TrimSpace(ref.Name)
		refDesc := strings.TrimSpace(ref.Description)
		if len(ref.ItemIDs) > 0 {
			startIdx := len(refImages) + 1
			addedCount := 0
			for _, subItemID := range ref.ItemIDs {
				subItemID = strings.TrimSpace(subItemID)
				if subItemID == "" {
					continue
				}
				imgPath, pathErr := m.resolveItemFilePath(subItemID)
				if pathErr != nil {
					return nil, pathErr
				}
				pngBytes, compErr := CompositeAnnotatedImage(imgPath, nil)
				if compErr != nil {
					return nil, fmt.Errorf("prepare subject reference image: %w", compErr)
				}
				refImages = append(refImages, pngBytes)
				addedCount++
			}
			if addedCount > 0 && (refName != "" || refDesc != "") {
				endIdx := startIdx + addedCount - 1
				var imgRange string
				if addedCount == 1 {
					imgRange = fmt.Sprintf("Image %d", startIdx)
				} else {
					imgRange = fmt.Sprintf("Images %d-%d", startIdx, endIdx)
				}
				label := "the subject"
				if refName != "" {
					label = fmt.Sprintf("subject \"@%s\"", refName)
				}
				entry := fmt.Sprintf("%s represent %s", imgRange, label)
				if addedCount == 1 {
					entry = fmt.Sprintf("%s represents %s", imgRange, label)
				}
				if refDesc != "" {
					entry += fmt.Sprintf(" (%s)", refDesc)
				}
				guideParts = append(guideParts, entry)
			}
			continue
		}
		if strings.TrimSpace(ref.ItemID) != "" {
			imgPath, pathErr := m.resolveItemFilePath(ref.ItemID)
			if pathErr != nil {
				return nil, pathErr
			}
			if op == AIImageOpOutpaint && len(refs) == 1 {
				pngBytes, compErr := CompositeOutpaintImage(imgPath, req.OutpaintScale, req.OutpaintAspect)
				if compErr != nil {
					return nil, fmt.Errorf("prepare reference image: %w", compErr)
				}
				refImages = append(refImages, pngBytes)
			} else if len(ref.Strokes) > 0 {
				origBytes, annBytes, compErr := CompositeOriginalAndAnnotatedImages(imgPath, ref.Strokes)
				if compErr != nil {
					return nil, fmt.Errorf("prepare reference image: %w", compErr)
				}
				origIdx := len(refImages) + 1
				annIdx := origIdx + 1
				refImages = append(refImages, origBytes, annBytes)
				hasAnnotatedImage = true
				if refName != "" {
					guideParts = append(guideParts, fmt.Sprintf("Image %d is the clean original image of \"@%s\" and Image %d is \"@%s\" with user-drawn edit annotations/sketches", origIdx, refName, annIdx, refName))
				} else {
					guideParts = append(guideParts, fmt.Sprintf("Image %d is the clean original image and Image %d is the same image with user-drawn edit annotations/sketches", origIdx, annIdx))
				}
			} else {
				pngBytes, compErr := CompositeAnnotatedImage(imgPath, nil)
				if compErr != nil {
					return nil, fmt.Errorf("prepare reference image: %w", compErr)
				}
				imgIdx := len(refImages) + 1
				refImages = append(refImages, pngBytes)
				if refName != "" {
					guideParts = append(guideParts, fmt.Sprintf("Image %d is \"@%s\"", imgIdx, refName))
				}
			}
		} else if len(ref.Strokes) > 0 {
			pngBytes, compErr := CompositeWhiteboardImage(ref.Width, ref.Height, ref.Strokes)
			if compErr != nil {
				return nil, fmt.Errorf("prepare whiteboard sketch: %w", compErr)
			}
			imgIdx := len(refImages) + 1
			refImages = append(refImages, pngBytes)
			if refName != "" {
				guideParts = append(guideParts, fmt.Sprintf("Image %d is sketch board \"@%s\"", imgIdx, refName))
			}
		}
	}

	apiPrompt := prompt
	if len(guideParts) > 0 {
		suffix := "."
		if hasAnnotatedImage {
			suffix = ". Preserve unannotated details from the original image and apply the requested changes guided by the drawn annotations."
		}
		apiPrompt = prompt + "\n\nReference guide: " + strings.Join(guideParts, "; ") + suffix
	}

	var rawBody []byte
	var err error
	if len(refImages) > 0 {
		rawBody, err = postAIImageEditMulti(ctx, client, cfg, model, apiPrompt, size, refImages)
	} else {
		rawBody, err = postAIImageGeneration(ctx, client, cfg, model, apiPrompt, size, true)
		if err != nil && strings.Contains(strings.ToLower(err.Error()), "response_format") {
			rawBody, err = postAIImageGeneration(ctx, client, cfg, model, apiPrompt, size, false)
		}
	}
	if err != nil {
		return nil, err
	}

	var parsed struct {
		Data []struct {
			B64JSON string `json:"b64_json"`
			URL     string `json:"url"`
		} `json:"data"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rawBody, &parsed); err != nil {
		return nil, fmt.Errorf("decode AI image response: %w", err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return nil, errors.New(parsed.Error.Message)
	}
	if len(parsed.Data) == 0 {
		return nil, errors.New("AI image API returned empty data")
	}

	var imgBytes []byte
	var contentType string
	first := parsed.Data[0]
	if first.B64JSON != "" {
		decoded, decErr := base64.StdEncoding.DecodeString(first.B64JSON)
		if decErr != nil {
			return nil, fmt.Errorf("decode image base64: %w", decErr)
		}
		imgBytes = decoded
	} else if first.URL != "" {
		dlReq, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, first.URL, nil)
		if reqErr != nil {
			return nil, reqErr
		}
		dlResp, dlErr := client.Do(dlReq)
		if dlErr != nil {
			return nil, fmt.Errorf("download generated image: %w", dlErr)
		}
		defer dlResp.Body.Close()
		if dlResp.StatusCode < 200 || dlResp.StatusCode >= 300 {
			return nil, fmt.Errorf("download generated image failed: HTTP %d", dlResp.StatusCode)
		}
		contentType = dlResp.Header.Get("Content-Type")
		imgBytes, err = io.ReadAll(io.LimitReader(dlResp.Body, 64<<20))
		if err != nil {
			return nil, err
		}
	} else {
		return nil, errors.New("AI image response missing image payload")
	}

	ext := detectGeneratedImageExt(imgBytes, contentType)
	filename := fmt.Sprintf("ai_%d%s", time.Now().UnixMilli(), ext)
	b64 := base64.StdEncoding.EncodeToString(imgBytes)
	item, err := m.ImportFromBase64WithOptions(filename, b64, ImportItemOptions{
		Name:   aiImageShortName(prompt),
		Prompt: prompt,
		Note:   fmt.Sprintf("Model: %s · Size: %s", model, size),
	})
	if err != nil {
		return nil, fmt.Errorf("save generated image to library: %w", err)
	}
	return &AIImageGenerateResult{
		Item:   item,
		Model:  model,
		Size:   size,
		Prompt: prompt,
	}, nil
}

func postAIImageGeneration(ctx context.Context, client *http.Client, cfg AIImageSettings, model, prompt, size string, includeResponseFormat bool) ([]byte, error) {
	payload := map[string]any{
		"model":  model,
		"prompt": prompt,
		"n":      1,
	}
	if size != "" {
		payload["size"] = size
	}
	if includeResponseFormat {
		payload["response_format"] = "b64_json"
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	endpoint := cfg.BaseURL + "/images/generations"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+cfg.APIKey)

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("AI image API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(extractAPIErrorMessage(respBody)))
	}
	return respBody, nil
}

func postAIImageEditMulti(ctx context.Context, client *http.Client, cfg AIImageSettings, model, prompt, size string, images [][]byte) ([]byte, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("model", model)
	_ = mw.WriteField("prompt", prompt)
	_ = mw.WriteField("n", "1")
	if size != "" {
		_ = mw.WriteField("size", size)
	}
	fieldName := "image"
	if len(images) > 1 {
		fieldName = "image[]"
	}
	for i, pngBytes := range images {
		name := "reference.png"
		if len(images) > 1 {
			name = fmt.Sprintf("reference_%d.png", i+1)
		}
		part, err := mw.CreateFormFile(fieldName, name)
		if err != nil {
			return nil, err
		}
		if _, err := part.Write(pngBytes); err != nil {
			return nil, err
		}
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}

	endpoint := cfg.BaseURL + "/images/edits"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", mw.FormDataContentType())
	httpReq.Header.Set("Authorization", "Bearer "+cfg.APIKey)

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("AI image edit API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(extractAPIErrorMessage(respBody)))
	}
	return respBody, nil
}

func extractAPIErrorMessage(body []byte) string {
	var obj struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &obj) == nil {
		if obj.Error.Message != "" {
			return obj.Error.Message
		}
		if obj.Message != "" {
			return obj.Message
		}
	}
	s := string(body)
	if len(s) > 240 {
		return s[:240]
	}
	return s
}
