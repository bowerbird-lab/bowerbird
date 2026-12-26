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
