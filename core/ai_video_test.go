package core

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testTinyPNGBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 60, G: 130, B: 220, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestResolveImageAspectAndSize_16x9AndProviders(t *testing.T) {
	ar, sz := ResolveImageAspectAndSize("16:9", "1K", "", "flux-pro")
	if ar != "16:9" || sz != "1344x768" {
		t.Fatalf("flux 16:9 1K = (%q, %q), want (16:9, 1344x768)", ar, sz)
	}
	ar, sz = ResolveImageAspectAndSize("16:9", "2K", "", "gemini-3-pro-image-preview")
	if ar != "16:9" || sz != "2048x1152" {
		t.Fatalf("gemini 16:9 2K = (%q, %q), want (16:9, 2048x1152)", ar, sz)
	}
	ar, sz = ResolveImageAspectAndSize("9:16", "1K", "", "gpt-image-1.5")
	if ar != "9:16" || sz != "1024x1536" {
		t.Fatalf("gpt-image-1.5 9:16 = (%q, %q), want (9:16, 1024x1536)", ar, sz)
	}
	ar, sz = ResolveImageAspectAndSize("16:9", "1K", "", "gpt-image-1")
	if ar != "16:9" || sz != "1536x1024" {
		t.Fatalf("gpt-image-1 16:9 = (%q, %q), want (16:9, 1536x1024)", ar, sz)
	}
}

func TestGenerateAIImage_Sends16x9AspectAndGeminiImageConfig(t *testing.T) {
	pngBytes := testTinyPNGBytes(t, 16, 9)
	b64PNG := base64.StdEncoding.EncodeToString(pngBytes)

	var openAIGot map[string]any
	openAISrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/images/generations" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&openAIGot)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{{"b64_json": b64PNG}},
		})
	}))
	defer openAISrv.Close()

	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")
	mgr := NewLibraryManager()
	t.Cleanup(func() { _ = mgr.CloseLibrary() })
	if _, err := mgr.CreateLibrary(t.TempDir(), "AILib"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	if err := mgr.userData.SetAIImageSettings(AIImageSettings{
		BaseURL:            openAISrv.URL,
		APIKey:             "test-key",
		APIFormat:          AIAPIFormatOpenAI,
		Model:              "flux-pro",
		DefaultAspectRatio: "16:9",
		DefaultResolution:  "2K",
		Quality:            "high",
	}); err != nil {
		t.Fatalf("SetAIImageSettings: %v", err)
	}

	if _, err := mgr.GenerateAIImage(context.Background(), AIImageGenerateRequest{
		Prompt:      "wide mountain vista",
		AspectRatio: "16:9",
		Resolution:  "2K",
	}); err != nil {
		t.Fatalf("GenerateAIImage OpenAI-compat: %v", err)
	}
	if openAIGot["aspect_ratio"] != "16:9" {
		t.Fatalf("expected aspect_ratio=16:9, got %#v", openAIGot["aspect_ratio"])
	}
	if openAIGot["size"] != "2048x1152" {
		t.Fatalf("expected size=2048x1152, got %#v", openAIGot["size"])
	}
	if openAIGot["quality"] != "high" {
		t.Fatalf("expected quality=high, got %#v", openAIGot["quality"])
	}

	var geminiGot map[string]any
	var geminiPath string
	geminiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		geminiPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&geminiGot)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"candidates": []map[string]any{
				{
					"content": map[string]any{
						"parts": []map[string]any{
							{
								"inlineData": map[string]any{
									"mimeType": "image/png",
									"data":     b64PNG,
								},
							},
						},
					},
				},
			},
		})
	}))
	defer geminiSrv.Close()

	if err := mgr.userData.SetAIImageSettings(AIImageSettings{
		BaseURL:            geminiSrv.URL,
		APIKey:             "gem-key",
		APIFormat:          AIAPIFormatGemini,
		Model:              "gemini-3-pro-image-preview",
		DefaultAspectRatio: "16:9",
		DefaultResolution:  "2K",
	}); err != nil {
		t.Fatalf("SetAIImageSettings gemini: %v", err)
	}
	if _, err := mgr.GenerateAIImage(context.Background(), AIImageGenerateRequest{
		Prompt:      "cinematic neon street",
		AspectRatio: "16:9",
		Resolution:  "2K",
	}); err != nil {
		t.Fatalf("GenerateAIImage Gemini: %v", err)
	}
	if geminiPath != "/models/gemini-3-pro-image-preview:generateContent" {
		t.Fatalf("gemini path = %q", geminiPath)
	}
	genCfg, _ := geminiGot["generationConfig"].(map[string]any)
	imgCfg, _ := genCfg["imageConfig"].(map[string]any)
	if imgCfg["aspectRatio"] != "16:9" || imgCfg["imageSize"] != "2K" {
		t.Fatalf("expected Gemini imageConfig 16:9/2K, got %#v", imgCfg)
	}
}

func TestGenerateAIVideo_OpenAIAndGeminiVeo(t *testing.T) {
	origPoll := aiVideoPollInterval
	aiVideoPollInterval = 5 * time.Millisecond
	defer func() { aiVideoPollInterval = origPoll }()

	fakeMP4 := []byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'm', 'p', '4', '2', 0x00, 0x00, 0x00, 0x00}

	var openAIVideoSize, openAIVideoSeconds string
	pollCount := 0
	openAISrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/videos":
			if err := r.ParseMultipartForm(4 << 20); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			openAIVideoSize = r.FormValue("size")
			openAIVideoSeconds = r.FormValue("seconds")
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":     "vid_123",
				"status": "in_progress",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/videos/vid_123":
			pollCount++
			status := "in_progress"
			if pollCount >= 2 {
				status = "completed"
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":     "vid_123",
				"status": status,
			})
		case r.Method == http.MethodGet && r.URL.Path == "/videos/vid_123/content":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write(fakeMP4)
		default:
			http.NotFound(w, r)
		}
	}))
	defer openAISrv.Close()

	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")
	mgr := NewLibraryManager()
	t.Cleanup(func() { _ = mgr.CloseLibrary() })
	if _, err := mgr.CreateLibrary(t.TempDir(), "VideoLib"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	if err := mgr.userData.SetAIImageSettings(AIImageSettings{
		BaseURL:          openAISrv.URL,
		APIKey:           "oa-key",
		APIFormat:        AIAPIFormatOpenAI,
		Model:            "gpt-image-1.5",
		VideoModel:       "sora-2",
		VideoAspectRatio: "16:9",
		VideoResolution:  "720p",
		VideoDuration:    8,
	}); err != nil {
		t.Fatalf("SetAIImageSettings: %v", err)
	}

	res, err := mgr.GenerateAIImage(context.Background(), AIImageGenerateRequest{
		MediaKind:   "video",
		Operation:   AIImageOpVideo,
		Prompt:      "ocean waves at sunset",
		AspectRatio: "16:9",
		Resolution:  "720p",
		Duration:    8,
	})
	if err != nil {
		t.Fatalf("GenerateAIVideo OpenAI: %v", err)
	}
	if openAIVideoSize != "1280x720" || openAIVideoSeconds != "8" {
		t.Fatalf("expected OpenAI video size=1280x720 seconds=8, got size=%q seconds=%q", openAIVideoSize, openAIVideoSeconds)
	}
	if res.MediaKind != "video" || res.Item == nil || !strings.HasSuffix(res.Item.Filename, ".mp4") {
		t.Fatalf("expected imported mp4 video item, got %+v", res)
	}

	var veoParams map[string]any
	veoPolls := 0
	var veoSrv *httptest.Server
	veoSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/models/veo-3.1-generate-preview:predictLongRunning":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			veoParams, _ = body["parameters"].(map[string]any)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"name": "models/veo-3.1-generate-preview/operations/op_999",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/models/veo-3.1-generate-preview/operations/op_999":
			veoPolls++
			if veoPolls < 2 {
				_ = json.NewEncoder(w).Encode(map[string]any{"name": "models/veo-3.1-generate-preview/operations/op_999", "done": false})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"name": "models/veo-3.1-generate-preview/operations/op_999",
				"done": true,
				"response": map[string]any{
					"generateVideoResponse": map[string]any{
						"generatedSamples": []map[string]any{
							{"video": map[string]any{"uri": veoSrv.URL + "/download/veo.mp4"}},
						},
					},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/download/veo.mp4":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write(fakeMP4)
		default:
			http.NotFound(w, r)
		}
	}))
	defer veoSrv.Close()

	if err := mgr.userData.SetAIImageSettings(AIImageSettings{
		BaseURL:            veoSrv.URL,
		APIKey:             "veo-key",
		VideoAPIFormat:     AIAPIFormatGemini,
		VideoModel:         "veo-3.1-generate-preview",
		VideoAspectRatio:   "9:16",
		VideoResolution:    "1080p",
		VideoDuration:      8,
		VideoGenerateAudio: boolPtr(true),
	}); err != nil {
		t.Fatalf("SetAIImageSettings veo: %v", err)
	}
	res2, err := mgr.GenerateAIImage(context.Background(), AIImageGenerateRequest{
		MediaKind:   "video",
		Operation:   AIImageOpVideo,
		Prompt:      "vertical drone shot",
		AspectRatio: "9:16",
		Resolution:  "1080p",
		Duration:    8,
	})
	if err != nil {
		t.Fatalf("GenerateAIVideo Gemini Veo: %v", err)
	}
	if veoParams["aspectRatio"] != "9:16" || veoParams["resolution"] != "1080p" || veoParams["generateAudio"] != true {
		t.Fatalf("unexpected Veo params: %#v", veoParams)
	}
	if res2.MediaKind != "video" || res2.Item == nil {
		t.Fatalf("expected Veo video item, got %+v", res2)
	}
}
