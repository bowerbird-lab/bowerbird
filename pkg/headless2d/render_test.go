package headless2d

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestRenderWorldSceneAndCommands(t *testing.T) {
	tmp := t.TempDir()
	imgPath := filepath.Join(tmp, "sample.png")
	src := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 64; x++ {
			src.Set(x, y, color.RGBA{R: 40, G: 180, B: 220, A: 255})
		}
	}
	f, err := os.Create(imgPath)
	if err != nil {
		t.Fatalf("create sample png: %v", err)
	}
	if err := png.Encode(f, src); err != nil {
		t.Fatalf("encode sample png: %v", err)
	}
	_ = f.Close()

	res, err := Render(SceneSpec{
		WorldRect:  &Rect{X: -100, Y: -100, W: 600, H: 400},
		MaxWidth:   600,
		MaxHeight:  400,
		Background: "#16161a",
		Format:     "png",
		Commands: []Command{
			{Type: "dotGrid", Spacing: 40, Radius: 1.2, Color: "#ffffff22"},
			{Type: "roundRect", X: -20, Y: -20, W: 260, H: 180, Radius: 12, Fill: "#24242b", Stroke: "#475569", StrokeWidth: 1.5},
			{Type: "image", X: 0, Y: 0, W: 200, H: 140, Radius: 10, ItemID: "item-1", Fit: "cover", Stroke: "#f97316", StrokeWidth: 2},
			{Type: "roundRect", X: 260, Y: 20, W: 180, H: 120, Radius: 10, Fill: "#26231d", Stroke: "#444452", StrokeWidth: 1},
			{Type: "text", X: 272, Y: 34, MaxW: 156, MaxH: 96, Text: "HELLO HEADLESS 2D", Color: "#eceff6", Scale: 1, Wrap: true},
			{Type: "bezier", X0: 200, Y0: 70, CX0: 230, CY0: 70, CX1: 230, CY1: 80, X1: 260, Y1: 80, Color: "#3b82f6", Width: 2, ArrowEnd: true},
			{Type: "stroke", Color: "#ef4444", Width: 5, Opacity: 0.9, Points: []StrokePoint{{X: 10, Y: 200, P: 0.6}, {X: 120, Y: 240, P: 1.0}}},
			{Type: "badge", X: 8, Y: 8, Text: "#1", BG: "#0f172ae0", FG: "#ffffff", Scale: 1},
		},
	}, Resolvers{
		ResolveItemImage: func(itemID, quality string) (string, error) {
			if itemID == "item-1" {
				return imgPath, nil
			}
			return "", os.ErrNotExist
		},
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if res.MimeType != "image/png" || res.Width != 600 || res.Height != 400 {
		t.Fatalf("unexpected render result metadata: mime=%s %dx%d", res.MimeType, res.Width, res.Height)
	}
	decoded, err := base64.StdEncoding.DecodeString(res.Base64)
	if err != nil {
		t.Fatalf("decode base64: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(decoded))
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}
	if img.Bounds().Dx() != 600 || img.Bounds().Dy() != 400 {
		t.Fatalf("unexpected decoded png bounds: %v", img.Bounds())
	}

	jpegRes, err := Render(SceneSpec{
		Width:      240,
		Height:     160,
		Background: "#f7f7f9",
		Format:     "jpeg",
		Commands: []Command{
			{Type: "circle", CX: 120, CY: 80, R: 40, Fill: "#3b82f6", Stroke: "#1d4ed8", StrokeWidth: 2},
		},
	}, Resolvers{})
	if err != nil {
		t.Fatalf("Render jpeg: %v", err)
	}
	if jpegRes.MimeType != "image/jpeg" {
		t.Fatalf("expected image/jpeg, got %s", jpegRes.MimeType)
	}
	if _, err := jpeg.Decode(bytes.NewReader(jpegRes.Data)); err != nil {
		t.Fatalf("decode jpeg: %v", err)
	}
}
