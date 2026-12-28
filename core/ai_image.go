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
	AIImageOpVideo    = "video"

	AIAPIFormatAuto   = "auto"
	AIAPIFormatOpenAI = "openai"
	AIAPIFormatGemini = "gemini"

	AIImageSettingsChangedEvent = "ai-image-settings-changed"
)

type AIImageSettings struct {
	BaseURL            string   `json:"baseUrl"`
	APIKey             string   `json:"apiKey"`
	APIFormat          string   `json:"apiFormat,omitempty"`
	Model              string   `json:"model"`
	Models             []string `json:"models,omitempty"`
	DefaultSize        string   `json:"defaultSize"`
	DefaultAspectRatio string   `json:"defaultAspectRatio,omitempty"`
	DefaultResolution  string   `json:"defaultResolution,omitempty"`
	Quality            string   `json:"quality,omitempty"`
	Background         string   `json:"background,omitempty"`
	OutputFormat       string   `json:"outputFormat,omitempty"`
	InputFidelity      string   `json:"inputFidelity,omitempty"`
	Moderation         string   `json:"moderation,omitempty"`
	TimeoutSeconds     int      `json:"timeoutSeconds,omitempty"`
	UseProxy           bool     `json:"useProxy"`

	VideoBaseURL       string   `json:"videoBaseUrl,omitempty"`
	VideoAPIKey        string   `json:"videoApiKey,omitempty"`
	VideoAPIFormat     string   `json:"videoApiFormat,omitempty"`
	VideoModel         string   `json:"videoModel,omitempty"`
	VideoModels        []string `json:"videoModels,omitempty"`
	VideoAspectRatio   string   `json:"videoAspectRatio,omitempty"`
	VideoResolution    string   `json:"videoResolution,omitempty"`
	VideoDuration      int      `json:"videoDuration,omitempty"`
	VideoGenerateAudio *bool    `json:"videoGenerateAudio,omitempty"`
}

func boolPtr(v bool) *bool { return &v }

func DefaultAIImageSettings() AIImageSettings {
	return AIImageSettings{
		APIFormat:          AIAPIFormatAuto,
		DefaultSize:        "1024x1024",
		DefaultAspectRatio: "1:1",
		DefaultResolution:  "1K",
		Quality:            "auto",
		Background:         "auto",
		OutputFormat:       "png",
		InputFidelity:      "auto",
		Moderation:         "auto",
		TimeoutSeconds:     180,
		VideoAPIFormat:     AIAPIFormatAuto,
		VideoAspectRatio:   "16:9",
		VideoResolution:    "720p",
		VideoDuration:      8,
		VideoGenerateAudio: boolPtr(true),
	}
}

func normalizeAIAPIFormat(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case AIAPIFormatOpenAI:
		return AIAPIFormatOpenAI
	case AIAPIFormatGemini:
		return AIAPIFormatGemini
	default:
		return AIAPIFormatAuto
	}
}

func normalizeAspectRatio(v string) string {
	switch strings.TrimSpace(v) {
	case "1:1", "16:9", "9:16", "4:3", "3:4", "3:2", "2:3", "21:9", "4:5", "5:4":
		return strings.TrimSpace(v)
	default:
		return ""
	}
}

func normalizeImageResolution(v string) string {
	switch strings.ToUpper(strings.TrimSpace(v)) {
	case "1K", "2K", "4K":
		return strings.ToUpper(strings.TrimSpace(v))
	default:
		return "1K"
	}
}

func inferAspectAndResFromSize(size string) (string, string) {
	s := strings.TrimSpace(size)
	if ar := normalizeAspectRatio(s); ar != "" {
		return ar, "1K"
	}
	parts := strings.Split(strings.ToLower(s), "x")
	if len(parts) != 2 {
		return "1:1", "1K"
	}
	w, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	h, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || w <= 0 || h <= 0 {
		return "1:1", "1K"
	}
	res := "1K"
	maxDim := max(w, h)
	if maxDim >= 3000 {
		res = "4K"
	} else if maxDim >= 1800 {
		res = "2K"
	}
	ratio := float64(w) / float64(h)
	type cand struct {
		name string
		val  float64
	}
	cands := []cand{
		{"1:1", 1.0},
		{"16:9", 16.0 / 9.0},
		{"9:16", 9.0 / 16.0},
		{"4:3", 4.0 / 3.0},
		{"3:4", 3.0 / 4.0},
		{"3:2", 3.0 / 2.0},
		{"2:3", 2.0 / 3.0},
		{"21:9", 21.0 / 9.0},
	}
	best := "1:1"
	bestDiff := math.MaxFloat64
	for _, c := range cands {
		if d := math.Abs(ratio - c.val); d < bestDiff {
			bestDiff = d
			best = c.name
		}
	}
	return best, res
}

func normalizeModelList(primary string, list []string) (string, []string) {
	primary = strings.TrimSpace(primary)
	seen := make(map[string]bool, len(list)+1)
	models := make([]string, 0, len(list)+1)
	for _, m := range list {
		m = strings.TrimSpace(m)
		if m == "" || seen[m] {
			continue
		}
		seen[m] = true
		models = append(models, m)
	}
	if primary != "" && !seen[primary] {
		models = append([]string{primary}, models...)
	}
	if primary == "" && len(models) > 0 {
		primary = models[0]
	}
	return primary, models
}

func NormalizeAIImageSettings(s AIImageSettings) AIImageSettings {
	s.BaseURL = strings.TrimRight(strings.TrimSpace(s.BaseURL), "/")
	s.APIKey = strings.TrimSpace(s.APIKey)
	s.APIFormat = normalizeAIAPIFormat(s.APIFormat)
	s.Model, s.Models = normalizeModelList(s.Model, s.Models)

	s.DefaultSize = strings.TrimSpace(s.DefaultSize)
	if s.DefaultSize == "" {
		s.DefaultSize = "1024x1024"
	}
	if ar := normalizeAspectRatio(s.DefaultAspectRatio); ar != "" {
		s.DefaultAspectRatio = ar
	} else {
		infAR, infRes := inferAspectAndResFromSize(s.DefaultSize)
		s.DefaultAspectRatio = infAR
		if strings.TrimSpace(s.DefaultResolution) == "" {
			s.DefaultResolution = infRes
		}
	}
	s.DefaultResolution = normalizeImageResolution(s.DefaultResolution)

	switch strings.ToLower(strings.TrimSpace(s.Quality)) {
	case "low", "medium", "high":
		s.Quality = strings.ToLower(strings.TrimSpace(s.Quality))
	default:
		s.Quality = "auto"
	}
	switch strings.ToLower(strings.TrimSpace(s.Background)) {
	case "transparent", "opaque":
		s.Background = strings.ToLower(strings.TrimSpace(s.Background))
	default:
		s.Background = "auto"
	}
	switch strings.ToLower(strings.TrimSpace(s.OutputFormat)) {
	case "jpeg", "webp":
		s.OutputFormat = strings.ToLower(strings.TrimSpace(s.OutputFormat))
	default:
		s.OutputFormat = "png"
	}
	switch strings.ToLower(strings.TrimSpace(s.InputFidelity)) {
	case "low", "high":
		s.InputFidelity = strings.ToLower(strings.TrimSpace(s.InputFidelity))
	default:
		s.InputFidelity = "auto"
	}
	switch strings.ToLower(strings.TrimSpace(s.Moderation)) {
	case "low":
		s.Moderation = "low"
	default:
		s.Moderation = "auto"
	}
	if s.TimeoutSeconds <= 0 {
		s.TimeoutSeconds = 180
	} else if s.TimeoutSeconds < 30 {
		s.TimeoutSeconds = 30
	} else if s.TimeoutSeconds > 900 {
		s.TimeoutSeconds = 900
	}

	s.VideoBaseURL = strings.TrimRight(strings.TrimSpace(s.VideoBaseURL), "/")
	s.VideoAPIKey = strings.TrimSpace(s.VideoAPIKey)
	s.VideoAPIFormat = normalizeAIAPIFormat(s.VideoAPIFormat)
	s.VideoModel, s.VideoModels = normalizeModelList(s.VideoModel, s.VideoModels)
	switch strings.TrimSpace(s.VideoAspectRatio) {
	case "16:9", "9:16", "1:1":
		s.VideoAspectRatio = strings.TrimSpace(s.VideoAspectRatio)
	default:
		s.VideoAspectRatio = "16:9"
	}
	switch strings.ToLower(strings.TrimSpace(s.VideoResolution)) {
	case "1080p":
		s.VideoResolution = "1080p"
	default:
		s.VideoResolution = "720p"
	}
	switch s.VideoDuration {
	case 4, 5, 6, 8, 10, 12, 16, 20:
	default:
		s.VideoDuration = 8
	}
	if s.VideoGenerateAudio == nil {
		s.VideoGenerateAudio = boolPtr(true)
	}
	return s
}

func (s AIImageSettings) AvailableModels() []string {
	norm := NormalizeAIImageSettings(s)
	return norm.Models
}

func (s AIImageSettings) AvailableVideoModels() []string {
	norm := NormalizeAIImageSettings(s)
	return norm.VideoModels
}

func (s AIImageSettings) EffectiveVideoBaseURL() string {
	if u := strings.TrimRight(strings.TrimSpace(s.VideoBaseURL), "/"); u != "" {
		return u
	}
	return strings.TrimRight(strings.TrimSpace(s.BaseURL), "/")
}

func (s AIImageSettings) EffectiveVideoAPIKey() string {
	if k := strings.TrimSpace(s.VideoAPIKey); k != "" {
		return k
	}
	return strings.TrimSpace(s.APIKey)
}

func (s AIImageSettings) EffectiveVideoAPIFormat() string {
	if f := normalizeAIAPIFormat(s.VideoAPIFormat); f != AIAPIFormatAuto {
		return f
	}
	return normalizeAIAPIFormat(s.APIFormat)
}

func (s AIImageSettings) VideoAudioEnabled() bool {
	if s.VideoGenerateAudio == nil {
		return true
	}
	return *s.VideoGenerateAudio
}

func (s AIImageSettings) Configured() bool {
	return s.BaseURL != "" && s.APIKey != "" && (s.Model != "" || len(s.Models) > 0)
}

func (s AIImageSettings) VideoConfigured() bool {
	return s.EffectiveVideoBaseURL() != "" && s.EffectiveVideoAPIKey() != "" && (strings.TrimSpace(s.VideoModel) != "" || len(s.VideoModels) > 0)
}

func ResolveImageAspectAndSize(aspectRatio, resolution, legacySize, model string) (string, string) {
	ar := normalizeAspectRatio(aspectRatio)
	res := strings.ToUpper(strings.TrimSpace(resolution))
	if ar == "" {
		infAR, infRes := inferAspectAndResFromSize(legacySize)
		ar = infAR
		if res == "" {
			res = infRes
		}
	}
	res = normalizeImageResolution(res)

	lm := strings.ToLower(strings.TrimSpace(model))
	isLandscape := ar == "16:9" || ar == "3:2" || ar == "4:3" || ar == "21:9" || ar == "5:4"
	isPortrait := ar == "9:16" || ar == "2:3" || ar == "3:4" || ar == "4:5"

	if strings.HasPrefix(lm, "gpt-image-") {
		if isLandscape {
			return ar, "1536x1024"
		}
		if isPortrait {
			return ar, "1024x1536"
		}
		return ar, "1024x1024"
	}
	if strings.Contains(lm, "dall-e-3") {
		if isLandscape {
			return ar, "1792x1024"
		}
		if isPortrait {
			return ar, "1024x1792"
		}
		return ar, "1024x1024"
	}

	type dimPair struct{ w, h int }
	table1K := map[string]dimPair{
		"1:1":  {1024, 1024},
		"16:9": {1344, 768},
		"9:16": {768, 1344},
		"4:3":  {1152, 896},
		"3:4":  {896, 1152},
		"3:2":  {1536, 1024},
		"2:3":  {1024, 1536},
		"21:9": {1536, 640},
		"5:4":  {1280, 1024},
		"4:5":  {1024, 1280},
	}
	table2K := map[string]dimPair{
		"1:1":  {2048, 2048},
		"16:9": {2048, 1152},
		"9:16": {1152, 2048},
		"4:3":  {2048, 1536},
		"3:4":  {1536, 2048},
		"3:2":  {2160, 1440},
		"2:3":  {1440, 2160},
		"21:9": {2560, 1080},
		"5:4":  {2048, 1638},
		"4:5":  {1638, 2048},
	}
	table4K := map[string]dimPair{
		"1:1":  {4096, 4096},
		"16:9": {3840, 2160},
		"9:16": {2160, 3840},
		"4:3":  {3200, 2400},
		"3:4":  {2400, 3200},
		"3:2":  {3456, 2304},
		"2:3":  {2304, 3456},
		"21:9": {3840, 1646},
		"5:4":  {3200, 2560},
		"4:5":  {2560, 3200},
	}
	var dp dimPair
	var ok bool
	switch res {
	case "4K":
		dp, ok = table4K[ar]
	case "2K":
		dp, ok = table2K[ar]
	default:
		dp, ok = table1K[ar]
	}
	if !ok {
		dp = dimPair{1024, 1024}
	}
	return ar, fmt.Sprintf("%dx%d", dp.w, dp.h)
}

func resolveAIAPIFormat(configuredFormat, baseURL, model string) string {
	f := normalizeAIAPIFormat(configuredFormat)
	if f != AIAPIFormatAuto {
		return f
	}
	lu := strings.ToLower(strings.TrimSpace(baseURL))
	if strings.Contains(lu, "generativelanguage.googleapis.com") || strings.Contains(lu, "aiplatform.googleapis.com") {
		return AIAPIFormatGemini
	}
	return AIAPIFormatOpenAI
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
	MediaKind      string             `json:"mediaKind,omitempty"`
	Prompt         string             `json:"prompt"`
	Size           string             `json:"size,omitempty"`
	AspectRatio    string             `json:"aspectRatio,omitempty"`
	Resolution     string             `json:"resolution,omitempty"`
	Quality        string             `json:"quality,omitempty"`
	Background     string             `json:"background,omitempty"`
	OutputFormat   string             `json:"outputFormat,omitempty"`
	InputFidelity  string             `json:"inputFidelity,omitempty"`
	Duration       int                `json:"duration,omitempty"`
	GenerateAudio  *bool              `json:"generateAudio,omitempty"`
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
	Item      *Item  `json:"item"`
	Model     string `json:"model"`
	Size      string `json:"size"`
	Prompt    string `json:"prompt"`
	MediaKind string `json:"mediaKind,omitempty"`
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
	return m.newAIHTTPClientWithTimeout(useProxy, 180*time.Second)
}

func (m *LibraryManager) newAIHTTPClientWithTimeout(useProxy bool, timeout time.Duration) *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if useProxy && m.userData != nil {
		tr = CreateProxyTransport(m.userData.GetNetworkSettings())
	} else {
		tr.Proxy = nil
	}
	if timeout <= 0 {
		timeout = 180 * time.Second
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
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
	isGemini := strings.Contains(strings.ToLower(baseURL), "generativelanguage.googleapis.com")
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/models", nil)
	if err != nil {
		return nil, err
	}
	if apiKey != "" {
		if isGemini {
			httpReq.Header.Set("x-goog-api-key", apiKey)
		} else {
			httpReq.Header.Set("Authorization", "Bearer "+apiKey)
		}
	}
	resp, err := client.Do(httpReq)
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
		id = strings.TrimPrefix(id, "models/")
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
	if strings.EqualFold(strings.TrimSpace(req.MediaKind), "video") || strings.TrimSpace(req.Operation) == AIImageOpVideo {
		return m.GenerateAIVideo(ctx, req)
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
	cfg := NormalizeAIImageSettings(m.userData.GetAIImageSettings())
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

	reqAspect := strings.TrimSpace(req.AspectRatio)
	if reqAspect == "" && op == AIImageOpOutpaint {
		reqAspect = normalizeAspectRatio(req.OutpaintAspect)
	}
	if reqAspect == "" && strings.TrimSpace(req.Size) == "" {
		reqAspect = cfg.DefaultAspectRatio
	}
	reqRes := strings.TrimSpace(req.Resolution)
	if reqRes == "" {
		reqRes = cfg.DefaultResolution
	}
	if op == AIImageOpUpscale && reqRes == "1K" {
		reqRes = "2K"
	}
	aspectRatio, size := ResolveImageAspectAndSize(reqAspect, reqRes, req.Size, model)

	quality := strings.TrimSpace(req.Quality)
	if quality == "" {
		quality = cfg.Quality
	}
	background := strings.TrimSpace(req.Background)
	if background == "" {
		background = cfg.Background
	}
	if op == AIImageOpCutout && background == "auto" {
		background = "transparent"
	}
	outputFormat := strings.TrimSpace(req.OutputFormat)
	if outputFormat == "" {
		outputFormat = cfg.OutputFormat
	}
	inputFidelity := strings.TrimSpace(req.InputFidelity)
	if inputFidelity == "" {
		inputFidelity = cfg.InputFidelity
	}

	opts := aiImageCallOptions{
		AspectRatio:   aspectRatio,
		Resolution:    normalizeImageResolution(reqRes),
		Size:          size,
		Quality:       quality,
		Background:    background,
		OutputFormat:  outputFormat,
		InputFidelity: inputFidelity,
		Moderation:    cfg.Moderation,
	}

	client := m.newAIHTTPClientWithTimeout(cfg.UseProxy, time.Duration(cfg.TimeoutSeconds)*time.Second)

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

	var imgBytes []byte
	var contentType string
	var err error

	apiFormat := resolveAIAPIFormat(cfg.APIFormat, cfg.BaseURL, model)
	if apiFormat == AIAPIFormatGemini {
		imgBytes, contentType, err = postGeminiImageGenerate(ctx, client, cfg, model, apiPrompt, opts, refImages)
		if err != nil {
			return nil, err
		}
	} else {
		var rawBody []byte
		if len(refImages) > 0 {
			rawBody, err = postAIImageEditMulti(ctx, client, cfg, model, apiPrompt, opts, refImages, true)
			if err != nil && isOptionalParamRejection(err) {
				rawBody, err = postAIImageEditMulti(ctx, client, cfg, model, apiPrompt, opts, refImages, false)
			}
		} else {
			rawBody, err = postAIImageGeneration(ctx, client, cfg, model, apiPrompt, opts, true, true)
			if err != nil && (strings.Contains(strings.ToLower(err.Error()), "response_format") || isOptionalParamRejection(err)) {
				rawBody, err = postAIImageGeneration(ctx, client, cfg, model, apiPrompt, opts, false, false)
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
		rawBody = nil
		if parsed.Error != nil && parsed.Error.Message != "" {
			return nil, errors.New(parsed.Error.Message)
		}
		if len(parsed.Data) == 0 {
			return nil, errors.New("AI image API returned empty data")
		}

		first := parsed.Data[0]
		if first.B64JSON != "" {
			decoded, decErr := base64.StdEncoding.DecodeString(first.B64JSON)
			first.B64JSON = ""
			parsed.Data[0].B64JSON = ""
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
	}

	ext := detectGeneratedImageExt(imgBytes, contentType)
	filename := fmt.Sprintf("ai_%d%s", time.Now().UnixMilli(), ext)
	item, err := m.ImportFromBytesWithOptions(filename, imgBytes, ImportItemOptions{
		Name:   aiImageShortName(prompt),
		Prompt: prompt,
		Note:   fmt.Sprintf("Model: %s · Ratio: %s · Size: %s", model, aspectRatio, size),
	})
	imgBytes = nil
	if err != nil {
		return nil, fmt.Errorf("save generated image to library: %w", err)
	}
	return &AIImageGenerateResult{
		Item:      item,
		Model:     model,
		Size:      size,
		Prompt:    prompt,
		MediaKind: "image",
	}, nil
}

type aiImageCallOptions struct {
	AspectRatio   string
	Resolution    string
	Size          string
	Quality       string
	Background    string
	OutputFormat  string
	InputFidelity string
	Moderation    string
}

func isOptionalParamRejection(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unknown parameter") ||
		strings.Contains(msg, "unrecognized") ||
		strings.Contains(msg, "extra_forbidden") ||
		strings.Contains(msg, "not permitted") ||
		strings.Contains(msg, "unsupported parameter") ||
		strings.Contains(msg, "aspect_ratio") ||
		strings.Contains(msg, "output_format") ||
		strings.Contains(msg, "input_fidelity") ||
		strings.Contains(msg, "background") ||
		strings.Contains(msg, "moderation")
}

func isStrictOpenAIImageModel(model string) bool {
	lm := strings.ToLower(strings.TrimSpace(model))
	return strings.HasPrefix(lm, "gpt-image-") || strings.Contains(lm, "dall-e-")
}

func postAIImageGeneration(ctx context.Context, client *http.Client, cfg AIImageSettings, model, prompt string, opts aiImageCallOptions, includeResponseFormat, includeExtended bool) ([]byte, error) {
	payload := map[string]any{
		"model":  model,
		"prompt": prompt,
		"n":      1,
	}
	if opts.Size != "" {
		payload["size"] = opts.Size
	}
	if includeExtended {
		if opts.AspectRatio != "" && !isStrictOpenAIImageModel(model) {
			payload["aspect_ratio"] = opts.AspectRatio
		}
		if opts.Quality != "" && opts.Quality != "auto" {
			payload["quality"] = opts.Quality
		}
		if opts.Background != "" && opts.Background != "auto" {
			payload["background"] = opts.Background
		}
		if opts.OutputFormat != "" && opts.OutputFormat != "png" {
			payload["output_format"] = opts.OutputFormat
		}
		if opts.Moderation != "" && opts.Moderation != "auto" {
			payload["moderation"] = opts.Moderation
		}
	}
	if includeResponseFormat && !strings.HasPrefix(strings.ToLower(strings.TrimSpace(model)), "gpt-image-") {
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

func postAIImageEditMulti(ctx context.Context, client *http.Client, cfg AIImageSettings, model, prompt string, opts aiImageCallOptions, images [][]byte, includeExtended bool) ([]byte, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("model", model)
	_ = mw.WriteField("prompt", prompt)
	_ = mw.WriteField("n", "1")
	if opts.Size != "" {
		_ = mw.WriteField("size", opts.Size)
	}
	if includeExtended {
		if opts.AspectRatio != "" && !isStrictOpenAIImageModel(model) {
			_ = mw.WriteField("aspect_ratio", opts.AspectRatio)
		}
		if opts.Quality != "" && opts.Quality != "auto" {
			_ = mw.WriteField("quality", opts.Quality)
		}
		if opts.Background != "" && opts.Background != "auto" {
			_ = mw.WriteField("background", opts.Background)
		}
		if opts.OutputFormat != "" && opts.OutputFormat != "png" {
			_ = mw.WriteField("output_format", opts.OutputFormat)
		}
		if opts.InputFidelity != "" && opts.InputFidelity != "auto" {
			_ = mw.WriteField("input_fidelity", opts.InputFidelity)
		}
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

func postGeminiImageGenerate(ctx context.Context, client *http.Client, cfg AIImageSettings, model, prompt string, opts aiImageCallOptions, refImages [][]byte) ([]byte, string, error) {
	parts := make([]map[string]any, 0, len(refImages)+1)
	parts = append(parts, map[string]any{"text": prompt})
	for _, img := range refImages {
		parts = append(parts, map[string]any{
			"inlineData": map[string]any{
				"mimeType": "image/png",
				"data":     base64.StdEncoding.EncodeToString(img),
			},
		})
	}
	imageConfig := map[string]any{}
	if opts.AspectRatio != "" {
		imageConfig["aspectRatio"] = opts.AspectRatio
	}
	if opts.Resolution != "" {
		imageConfig["imageSize"] = opts.Resolution
	}
	genConfig := map[string]any{
		"responseModalities": []string{"TEXT", "IMAGE"},
	}
	if len(imageConfig) > 0 {
		genConfig["imageConfig"] = imageConfig
	}
	payload := map[string]any{
		"contents": []map[string]any{
			{"parts": parts},
		},
		"generationConfig": genConfig,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, "", err
	}
	cleanModel := strings.TrimPrefix(strings.TrimSpace(model), "models/")
	endpoint := fmt.Sprintf("%s/models/%s:generateContent", cfg.BaseURL, cleanModel)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", cfg.APIKey)

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("Gemini image API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(extractAPIErrorMessage(respBody)))
	}

	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					InlineData *struct {
						MimeType string `json:"mimeType"`
						Data     string `json:"data"`
					} `json:"inlineData"`
					InlineDataSnake *struct {
						MimeType string `json:"mime_type"`
						Data     string `json:"data"`
					} `json:"inline_data"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, "", fmt.Errorf("decode Gemini image response: %w", err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return nil, "", errors.New(parsed.Error.Message)
	}
	for _, cand := range parsed.Candidates {
		for _, p := range cand.Content.Parts {
			if p.InlineData != nil && p.InlineData.Data != "" {
				raw, decErr := base64.StdEncoding.DecodeString(p.InlineData.Data)
				if decErr != nil {
					return nil, "", fmt.Errorf("decode Gemini image base64: %w", decErr)
				}
				return raw, p.InlineData.MimeType, nil
			}
			if p.InlineDataSnake != nil && p.InlineDataSnake.Data != "" {
				raw, decErr := base64.StdEncoding.DecodeString(p.InlineDataSnake.Data)
				if decErr != nil {
					return nil, "", fmt.Errorf("decode Gemini image base64: %w", decErr)
				}
				return raw, p.InlineDataSnake.MimeType, nil
			}
		}
	}
	return nil, "", errors.New("Gemini image response missing image payload")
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
