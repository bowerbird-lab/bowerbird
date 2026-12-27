package canvas

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func writeSolidPNG(t *testing.T, dir, name string, w, h int, col color.RGBA) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, col)
		}
	}
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
	return path
}

func TestRenderSceneNodesStrokesEdgesAndFlowRule(t *testing.T) {
	dir := t.TempDir()
	redPath := writeSolidPNG(t, dir, "red.png", 120, 80, color.RGBA{R: 220, G: 40, B: 40, A: 255})

	scene := Scene{
		Groups: []Group{{ID: "g1", Label: "Group 1"}},
		Nodes: []RenderNode{
			{ID: "n1", Kind: "item", GroupID: "g1", X: 0, Y: 0, W: 200, H: 160, ZOrder: 1, ImagePath: redPath, Selected: true},
			{ID: "n2", Kind: "board", GroupID: "g1", X: 340, Y: 0, W: 200, H: 160, ZOrder: 2, Selected: true},
			{ID: "n3", Kind: "text", X: 620, Y: 0, W: 180, H: 120, ZOrder: 3, Text: "Hello Canvas"},
		},
		Edges: []Edge{
			{ID: "e1", FromNodeID: "n1", ToNodeID: "n2"},
			{ID: "e2", FromNodeID: "n2", ToNodeID: "n3"},
		},
		Strokes: []Stroke{
			{
				ID:           "s-node",
				Tool:         "brush",
				Color:        "#00DD44",
				Width:        10,
				TargetNodeID: "n2",
				Points:       []StrokePoint{{X: 0.2, Y: 0.5, P: 1}, {X: 0.8, Y: 0.5, P: 1}},
			},
			{
				ID:     "s-world",
				Tool:   "arrow",
				Color:  "#FF2244",
				Width:  8,
				Points: []StrokePoint{{X: 40, Y: 220, P: 1}, {X: 260, Y: 220, P: 1}},
			},
		},
		SelectedEdgeID: "e1",
	}

	res, err := RenderScene(scene, RenderOptions{
		MaxWidth:      960,
		MaxHeight:     600,
		Format:        "png",
		Dark:          true,
		ShowGrid:      true,
		ShowSelection: true,
		ShowLabels:    true,
	})
	if err != nil {
		t.Fatalf("RenderScene png: %v", err)
	}
	if res.MimeType != "image/png" || len(res.Data) == 0 || len(res.Placements) != 3 {
		t.Fatalf("unexpected render result: mime=%s bytes=%d placements=%d", res.MimeType, len(res.Data), len(res.Placements))
	}
	if !res.Placements[0].ImageLoaded || res.Placements[1].ImageLoaded || res.Placements[2].ImageLoaded {
		t.Fatalf("unexpected ImageLoaded flags: %+v", res.Placements)
	}

	decoded, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatalf("decode png: %v", err)
	}

	p0 := res.Placements[0]
	r, g, b, a := decoded.At(p0.RenderX+p0.RenderW/2, p0.RenderY+p0.RenderH/2).RGBA()
	if a>>8 != 255 || r>>8 < 180 || g>>8 > 90 || b>>8 > 90 {
		t.Fatalf("expected red pixel on item node, got rgba=(%d,%d,%d,%d)", r>>8, g>>8, b>>8, a>>8)
	}

	p1 := res.Placements[1]
	r, g, b, a = decoded.At(p1.RenderX+p1.RenderW/2, p1.RenderY+p1.RenderH/2).RGBA()
	if a>>8 != 255 || g>>8 < 160 || r>>8 > 80 {
		t.Fatalf("expected green brush stroke on board center, got rgba=(%d,%d,%d,%d)", r>>8, g>>8, b>>8, a>>8)
	}

	if ShouldEdgeFlow("n1", "n2", nil) {
		t.Fatal("expected no flow with empty selection")
	}
	if !ShouldEdgeFlow("n1", "n2", map[string]bool{"n1": true}) {
		t.Fatal("expected flow for single selected endpoint")
	}
	if !ShouldEdgeFlow("n1", "n2", map[string]bool{"n1": true, "n2": true}) {
		t.Fatal("expected flow between selected nodes")
	}
	if ShouldEdgeFlow("n2", "n3", map[string]bool{"n1": true, "n2": true}) {
		t.Fatal("expected non-selected target edge not to flow under multi-selection")
	}

	jpegRes, err := RenderScene(scene, RenderOptions{
		WorldRect:  Rect{X: -10, Y: -10, W: 220, H: 180},
		MaxWidth:   400,
		MaxHeight:  400,
		Format:     "jpeg",
		ShowGrid:   false,
		ShowLabels: false,
	})
	if err != nil || jpegRes.MimeType != "image/jpeg" || len(jpegRes.Placements) != 1 {
		t.Fatalf("unexpected cropped jpeg render: err=%v res=%+v", err, jpegRes)
	}
}
