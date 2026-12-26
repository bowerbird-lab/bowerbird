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
	"strconv"
	"strings"
	"time"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

type AIImageSettings struct {
	BaseURL     string `json:"baseUrl"`
	APIKey      string `json:"apiKey"`
	Model       string `json:"model"`
	DefaultSize string `json:"defaultSize"`
	UseProxy    bool   `json:"useProxy"`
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
	return s
}

func (s AIImageSettings) Configured() bool {
	return s.BaseURL != "" && s.APIKey != "" && s.Model != ""
}

type AIImageGenerateRequest struct {
	Prompt     string         `json:"prompt"`
	Size       string         `json:"size,omitempty"`
	Model      string         `json:"model,omitempty"`
	RefItemID  string         `json:"refItemId,omitempty"`
	RefStrokes []CanvasStroke `json:"refStrokes,omitempty"`
	RefWidth   float64        `json:"refWidth,omitempty"`
	RefHeight  float64        `json:"refHeight,omitempty"`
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
		erase := s.Tool == CanvasStrokeToolEraser
		col := parseHexColorRGBA(s.Color)
		if s.Opacity > 0 && s.Opacity < 1 {
			col.A = uint8(float64(col.A) * s.Opacity)
		}
		sw := s.Width
		if sw <= 0 {
			sw = 4
		}
		radius := (sw * scale) * 0.5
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

func CompositeAnnotatedImage(imagePath string, strokes []CanvasStroke) ([]byte, error) {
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
	w := bounds.Dx()
	h := bounds.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Bounds(), src, bounds.Min, draw.Src)
	renderStrokesOnNRGBA(out, strokes)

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

func (m *LibraryManager) GenerateAIImage(ctx context.Context, req AIImageGenerateRequest) (*AIImageGenerateResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	prompt := strings.TrimSpace(req.Prompt)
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
	size := strings.TrimSpace(req.Size)
	if size == "" {
		size = cfg.DefaultSize
	}

	client := m.newAIImageHTTPClient(cfg.UseProxy)

	var rawBody []byte
	var err error
	if strings.TrimSpace(req.RefItemID) != "" {
		item, itemErr := m.GetItem(req.RefItemID)
		if itemErr != nil || item == nil {
			return nil, errors.New("reference item not found")
		}
		imgPath := item.FilePath
		if imgPath == "" && item.ItemPath != "" && item.Filename != "" {
			imgPath = filepath.Join(item.ItemPath, item.Filename)
		}
		pngBytes, compErr := CompositeAnnotatedImage(imgPath, req.RefStrokes)
		if compErr != nil {
			return nil, fmt.Errorf("prepare reference image: %w", compErr)
		}
		rawBody, err = postAIImageEdit(ctx, client, cfg, model, prompt, size, pngBytes)
	} else if len(req.RefStrokes) > 0 {
		pngBytes, compErr := CompositeWhiteboardImage(req.RefWidth, req.RefHeight, req.RefStrokes)
		if compErr != nil {
			return nil, fmt.Errorf("prepare whiteboard sketch: %w", compErr)
		}
		rawBody, err = postAIImageEdit(ctx, client, cfg, model, prompt, size, pngBytes)
	} else {
		rawBody, err = postAIImageGeneration(ctx, client, cfg, model, prompt, size, true)
		if err != nil && strings.Contains(strings.ToLower(err.Error()), "response_format") {
			rawBody, err = postAIImageGeneration(ctx, client, cfg, model, prompt, size, false)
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

func postAIImageEdit(ctx context.Context, client *http.Client, cfg AIImageSettings, model, prompt, size string, pngBytes []byte) ([]byte, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("model", model)
	_ = mw.WriteField("prompt", prompt)
	_ = mw.WriteField("n", "1")
	if size != "" {
		_ = mw.WriteField("size", size)
	}
	part, err := mw.CreateFormFile("image", "reference.png")
	if err != nil {
		return nil, err
	}
	if _, err := part.Write(pngBytes); err != nil {
		return nil, err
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
