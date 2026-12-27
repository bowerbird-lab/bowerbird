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
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeTestPNG(w, h int, fill color.NRGBA) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, fill)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestCompositeAnnotatedImage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "base.png")
	if err := os.WriteFile(path, makeTestPNG(64, 64, color.NRGBA{R: 255, G: 255, B: 255, A: 255}), 0644); err != nil {
		t.Fatalf("write png: %v", err)
	}

	out, err := CompositeAnnotatedImage(path, []CanvasStroke{
		{
			Tool:    CanvasStrokeToolBrush,
			Color:   "#FF0000",
			Width:   12,
			Opacity: 1,
			Points:  []CanvasStrokePoint{{X: 0.2, Y: 0.5}, {X: 0.8, Y: 0.5}},
		},
	})
	if err != nil {
		t.Fatalf("CompositeAnnotatedImage: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("decode composite: %v", err)
	}
	r, g, b, _ := decoded.At(32, 32).RGBA()
	if r < 0xC000 || g > 0x4000 || b > 0x4000 {
		t.Fatalf("expected red stroke pixel at center, got r=%d g=%d b=%d", r, g, b)
	}
}

func TestGenerateAIImageGenerationAndEdit(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")
	generatedPNG := makeTestPNG(32, 32, color.NRGBA{R: 30, G: 144, B: 255, A: 255})
	b64 := base64.StdEncoding.EncodeToString(generatedPNG)

	var lastPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastPath = r.URL.Path
		if r.Header.Get("Authorization") != "Bearer test-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]string{{"b64_json": b64}},
		})
	}))
	defer srv.Close()

	mgr := NewLibraryManager()
	t.Cleanup(func() { _ = mgr.CloseLibrary() })
	if _, err := mgr.CreateLibrary(t.TempDir(), "AIImageTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	if err := mgr.userData.SetAIImageSettings(AIImageSettings{
		BaseURL:     srv.URL + "/v1",
		APIKey:      "test-key",
		Model:       "test-model",
		DefaultSize: "1024x1024",
	}); err != nil {
		t.Fatalf("SetAIImageSettings: %v", err)
	}

	res, err := mgr.GenerateAIImage(context.Background(), AIImageGenerateRequest{
		Prompt: "blue ocean minimalist poster",
	})
	if err != nil {
		t.Fatalf("GenerateAIImage text-to-image: %v", err)
	}
	if lastPath != "/v1/images/generations" || res.Item == nil || res.Item.Prompt != "blue ocean minimalist poster" {
		t.Fatalf("unexpected text-to-image result: path=%s res=%+v", lastPath, res)
	}

	editRes, err := mgr.GenerateAIImage(context.Background(), AIImageGenerateRequest{
		Prompt:    "add bright sun",
		RefItemID: res.Item.ID,
		RefStrokes: []CanvasStroke{
			{
				Tool:   CanvasStrokeToolBrush,
				Color:  "#FFFF00",
				Width:  8,
				Points: []CanvasStrokePoint{{X: 0.5, Y: 0.2}, {X: 0.55, Y: 0.25}},
			},
		},
	})
	if err != nil {
		t.Fatalf("GenerateAIImage edit: %v", err)
	}
	if lastPath != "/v1/images/edits" || editRes.Item == nil {
		t.Fatalf("unexpected edit result: path=%s res=%+v", lastPath, editRes)
	}
}

func TestFetchAIImageModelsAndNormalization(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer sk-list" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]string{
				{"id": "seedream-5.5"},
				{"id": "gpt-image-1"},
				{"id": "seedream-5.5"},
			},
		})
	}))
	defer srv.Close()

	mgr := NewLibraryManager()
	t.Cleanup(func() { _ = mgr.CloseLibrary() })
	models, err := mgr.FetchAIImageModels(context.Background(), srv.URL+"/v1", "sk-list", false)
	if err != nil {
		t.Fatalf("FetchAIImageModels: %v", err)
	}
	if len(models) != 2 || models[0] != "gpt-image-1" || models[1] != "seedream-5.5" {
		t.Fatalf("unexpected models: %v", models)
	}

	norm := NormalizeAIImageSettings(AIImageSettings{
		BaseURL: srv.URL + "/v1/",
		APIKey:  "sk-list",
		Model:   "flux-pro",
		Models:  []string{"gpt-image-1", "seedream-5.5", "gpt-image-1"},
	})
	if len(norm.Models) != 3 || norm.Models[0] != "flux-pro" {
		t.Fatalf("unexpected normalized models: %+v", norm)
	}
}

func TestGenerateAIImageMultiReferenceAndOperations(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	generatedPNG := makeTestPNG(32, 32, color.NRGBA{R: 120, G: 200, B: 80, A: 255})
	b64 := base64.StdEncoding.EncodeToString(generatedPNG)

	var lastImageCount int
	var lastModel string
	var lastPrompt string
	var lastDecodedImages []image.Image
	var lastDecodedW, lastDecodedH int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/images/edits" {
			if err := r.ParseMultipartForm(16 << 20); err == nil {
				lastModel = r.FormValue("model")
				lastPrompt = r.FormValue("prompt")
				files := r.MultipartForm.File["image[]"]
				if len(files) == 0 {
					files = r.MultipartForm.File["image"]
				}
				lastImageCount = len(files)
				lastDecodedImages = nil
				for i, fh := range files {
					if f, err := fh.Open(); err == nil {
						if img, _, err := image.Decode(f); err == nil {
							lastDecodedImages = append(lastDecodedImages, img)
							if i == 0 {
								lastDecodedW = img.Bounds().Dx()
								lastDecodedH = img.Bounds().Dy()
							}
						}
						_ = f.Close()
					}
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]string{{"b64_json": b64}},
		})
	}))
	defer srv.Close()

	mgr := NewLibraryManager()
	t.Cleanup(func() { _ = mgr.CloseLibrary() })
	if _, err := mgr.CreateLibrary(t.TempDir(), "AIImageMultiRefTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	if err := mgr.userData.SetAIImageSettings(AIImageSettings{
		BaseURL:     srv.URL + "/v1",
		APIKey:      "k",
		Model:       "model-a",
		Models:      []string{"model-a", "model-b"},
		DefaultSize: "1024x1024",
	}); err != nil {
		t.Fatalf("SetAIImageSettings: %v", err)
	}

	it1, err := mgr.ImportFromBase64("ref1.png", base64.StdEncoding.EncodeToString(makeTestPNG(40, 40, color.NRGBA{R: 255, G: 0, B: 0, A: 255})))
	if err != nil {
		t.Fatalf("ImportFromBase64 1: %v", err)
	}
	it2, err := mgr.ImportFromBase64("ref2.png", base64.StdEncoding.EncodeToString(makeTestPNG(40, 40, color.NRGBA{R: 0, G: 0, B: 255, A: 255})))
	if err != nil {
		t.Fatalf("ImportFromBase64 2: %v", err)
	}

	res, err := mgr.GenerateAIImage(context.Background(), AIImageGenerateRequest{
		Prompt: "combine both subjects",
		Model:  "model-b",
		References: []AIImageReference{
			{
				ItemID: it1.ID,
				Strokes: []CanvasStroke{
					{Tool: CanvasStrokeToolPin, Color: "#EF4444", Index: 1, Points: []CanvasStrokePoint{{X: 0.5, Y: 0.5}}},
					{Tool: CanvasStrokeToolArrow, Color: "#22C55E", Width: 6, Points: []CanvasStrokePoint{{X: 0.2, Y: 0.2}, {X: 0.8, Y: 0.8}}},
					{Tool: CanvasStrokeToolText, Color: "#FFFFFF", Text: "Sun", Points: []CanvasStrokePoint{{X: 0.3, Y: 0.3}}},
				},
			},
			{ItemID: it2.ID},
		},
	})
	if err != nil {
		t.Fatalf("GenerateAIImage multi-ref: %v", err)
	}
	if res.Model != "model-b" || lastModel != "model-b" || lastImageCount != 3 {
		t.Fatalf("expected model-b and 3 images (original + annotated + ref2), got res.Model=%s lastModel=%s count=%d", res.Model, lastModel, lastImageCount)
	}
	if res.Prompt != "combine both subjects" {
		t.Fatalf("expected preserved user prompt, got %q", res.Prompt)
	}
	if !strings.Contains(lastPrompt, "Image 1 is the clean original image and Image 2 is the same image with user-drawn edit annotations/sketches") {
		t.Fatalf("expected API prompt to include original+annotated reference guide, got %q", lastPrompt)
	}
	if len(lastDecodedImages) != 3 {
		t.Fatalf("expected 3 decoded images, got %d", len(lastDecodedImages))
	}
	origR, origG, origB, _ := lastDecodedImages[0].At(20, 20).RGBA()
	if origR>>8 < 250 || origG>>8 > 5 || origB>>8 > 5 {
		t.Fatalf("expected Image 1 to be clean original red image, got rgb=(%d,%d,%d)", origR>>8, origG>>8, origB>>8)
	}
	annHasDiff := false
	for y := 0; y < 40 && !annHasDiff; y++ {
		for x := 0; x < 40; x++ {
			r1, g1, b1, _ := lastDecodedImages[0].At(x, y).RGBA()
			r2, g2, b2, _ := lastDecodedImages[1].At(x, y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 {
				annHasDiff = true
				break
			}
		}
	}
	if !annHasDiff {
		t.Fatal("expected Image 2 to contain drawn annotations differing from clean original Image 1")
	}

	outRes, err := mgr.GenerateAIImage(context.Background(), AIImageGenerateRequest{
		Operation:      AIImageOpOutpaint,
		OutpaintScale:  1.5,
		OutpaintAspect: "expand",
		RefItemID:      it1.ID,
	})
	if err != nil {
		t.Fatalf("GenerateAIImage outpaint: %v", err)
	}
	if outRes.Item == nil || lastDecodedW != 60 || lastDecodedH != 60 {
		t.Fatalf("expected 60x60 expanded outpaint canvas, got %dx%d", lastDecodedW, lastDecodedH)
	}

	if _, err := mgr.GenerateAIImage(context.Background(), AIImageGenerateRequest{
		Operation: AIImageOpUpscale,
		RefItemID: it1.ID,
	}); err != nil {
		t.Fatalf("GenerateAIImage upscale: %v", err)
	}
	if _, err := mgr.GenerateAIImage(context.Background(), AIImageGenerateRequest{
		Operation: AIImageOpCutout,
		RefItemID: it1.ID,
	}); err != nil {
		t.Fatalf("GenerateAIImage cutout: %v", err)
	}
}

func TestGenerateAIImageSubjectAndNamedReferences(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	generatedPNG := makeTestPNG(32, 32, color.NRGBA{R: 120, G: 200, B: 80, A: 255})
	b64 := base64.StdEncoding.EncodeToString(generatedPNG)

	var lastImageCount int
	var lastPrompt string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/images/edits" {
			if err := r.ParseMultipartForm(16 << 20); err == nil {
				lastPrompt = r.FormValue("prompt")
				files := r.MultipartForm.File["image[]"]
				if len(files) == 0 {
					files = r.MultipartForm.File["image"]
				}
				lastImageCount = len(files)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]string{{"b64_json": b64}},
		})
	}))
	defer srv.Close()

	mgr := NewLibraryManager()
	t.Cleanup(func() { _ = mgr.CloseLibrary() })
	if _, err := mgr.CreateLibrary(t.TempDir(), "AIImageSubjectRefTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	if err := mgr.userData.SetAIImageSettings(AIImageSettings{
		BaseURL:     srv.URL + "/v1",
		APIKey:      "k",
		Model:       "model-a",
		DefaultSize: "1024x1024",
	}); err != nil {
		t.Fatalf("SetAIImageSettings: %v", err)
	}

	bg, err := mgr.ImportFromBase64("bg.png", base64.StdEncoding.EncodeToString(makeTestPNG(32, 32, color.NRGBA{R: 10, G: 20, B: 30, A: 255})))
	if err != nil {
		t.Fatalf("Import bg: %v", err)
	}
	front, err := mgr.ImportFromBase64("front.png", base64.StdEncoding.EncodeToString(makeTestPNG(32, 32, color.NRGBA{R: 200, G: 10, B: 10, A: 255})))
	if err != nil {
		t.Fatalf("Import front: %v", err)
	}
	side, err := mgr.ImportFromBase64("side.png", base64.StdEncoding.EncodeToString(makeTestPNG(32, 32, color.NRGBA{R: 10, G: 200, B: 10, A: 255})))
	if err != nil {
		t.Fatalf("Import side: %v", err)
	}

	res, err := mgr.GenerateAIImage(context.Background(), AIImageGenerateRequest{
		Prompt: "让 @主体 1 站在 @场景 中",
		References: []AIImageReference{
			{Name: "场景", ItemID: bg.ID},
			{Name: "主体 1", Description: "银发机甲少女三视图", ItemIDs: []string{front.ID, side.ID}},
		},
	})
	if err != nil {
		t.Fatalf("GenerateAIImage subject: %v", err)
	}
	if lastImageCount != 3 {
		t.Fatalf("expected 3 uploaded images (1 scene + 2 subject views), got %d", lastImageCount)
	}
	if res.Prompt != "让 @主体 1 站在 @场景 中" {
		t.Fatalf("expected user prompt preserved, got %q", res.Prompt)
	}
	if !strings.Contains(lastPrompt, `Image 1 is "@场景"`) {
		t.Fatalf("expected named image mapping in prompt, got %q", lastPrompt)
	}
	if !strings.Contains(lastPrompt, `Images 2-3 represent subject "@主体 1" (银发机甲少女三视图)`) {
		t.Fatalf("expected subject multi-image mapping in prompt, got %q", lastPrompt)
	}
}
