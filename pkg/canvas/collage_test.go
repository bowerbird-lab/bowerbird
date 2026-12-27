package canvas

import (
	"bytes"
	"image/color"
	"image/png"
	"testing"
)

func TestRenderCollageHorizontalVerticalGridAndBoard(t *testing.T) {
	dir := t.TempDir()
	redPath := writeSolidPNG(t, dir, "red.png", 200, 100, color.RGBA{R: 220, G: 40, B: 40, A: 255})
	bluePath := writeSolidPNG(t, dir, "blue.png", 100, 200, color.RGBA{R: 40, G: 90, B: 220, A: 255})
	greenPath := writeSolidPNG(t, dir, "green.png", 150, 150, color.RGBA{R: 40, G: 190, B: 70, A: 255})

	resH, err := RenderCollage([]CollageInput{
		{ID: "a", ImagePath: redPath, Label: "Red"},
		{ID: "b", ImagePath: bluePath, Label: "Blue"},
	}, CollageOptions{
		Layout:     "auto",
		Gap:        16,
		Padding:    20,
		Background: "#FFFFFF",
		MaxWidth:   1200,
		MaxHeight:  1200,
	})
	if err != nil {
		t.Fatalf("RenderCollage horizontal: %v", err)
	}
	if resH.Layout != "horizontal" || resH.MimeType != "image/png" || len(resH.Placements) != 2 {
		t.Fatalf("unexpected horizontal collage: layout=%s mime=%s placements=%d", resH.Layout, resH.MimeType, len(resH.Placements))
	}
	if resH.Placements[0].X >= resH.Placements[1].X {
		t.Fatalf("expected horizontal side-by-side placements, got %+v", resH.Placements)
	}
	imgH, err := png.Decode(bytes.NewReader(resH.Data))
	if err != nil {
		t.Fatalf("decode horizontal png: %v", err)
	}
	p0 := resH.Placements[0]
	r, g, b, a := imgH.At(p0.X+p0.Width/2, p0.Y+p0.Height/2).RGBA()
	if a>>8 != 255 || r>>8 < 180 || g>>8 > 80 || b>>8 > 80 {
		t.Fatalf("expected red tile in horizontal collage, got rgba=(%d,%d,%d,%d)", r>>8, g>>8, b>>8, a>>8)
	}
	p1 := resH.Placements[1]
	r, g, b, a = imgH.At(p1.X+p1.Width/2, p1.Y+p1.Height/2).RGBA()
	if a>>8 != 255 || b>>8 < 180 || r>>8 > 80 {
		t.Fatalf("expected blue tile in horizontal collage, got rgba=(%d,%d,%d,%d)", r>>8, g>>8, b>>8, a>>8)
	}
	br, bg, bb, ba := imgH.At(2, 2).RGBA()
	if ba>>8 != 255 || br>>8 < 245 || bg>>8 < 245 || bb>>8 < 245 {
		t.Fatalf("expected white board margin, got rgba=(%d,%d,%d,%d)", br>>8, bg>>8, bb>>8, ba>>8)
	}

	resV, err := RenderCollage([]CollageInput{
		{ID: "a", ImagePath: redPath},
		{ID: "b", ImagePath: bluePath},
	}, CollageOptions{
		Layout:  "vertical",
		Gap:     12,
		Padding: 12,
	})
	if err != nil {
		t.Fatalf("RenderCollage vertical: %v", err)
	}
	if resV.Layout != "vertical" || resV.Placements[0].Y >= resV.Placements[1].Y {
		t.Fatalf("expected vertical stacked placements, got %+v", resV.Placements)
	}

	resG, err := RenderCollage([]CollageInput{
		{ID: "a", ImagePath: redPath},
		{ID: "b", ImagePath: bluePath},
		{ID: "c", ImagePath: greenPath},
	}, CollageOptions{
		Layout:     "auto",
		Gap:        16,
		Padding:    16,
		ShowLabels: true,
	})
	if err != nil {
		t.Fatalf("RenderCollage grid: %v", err)
	}
	if resG.Layout != "grid" || len(resG.Placements) != 3 {
		t.Fatalf("expected auto 3-image grid layout, got layout=%s placements=%d", resG.Layout, len(resG.Placements))
	}

	resBoard, err := RenderCollage([]CollageInput{
		{
			ID:        "n1",
			Kind:      "item",
			ImagePath: redPath,
			Rect:      Rect{X: 0, Y: 0, W: 200, H: 100},
			Strokes: []Stroke{
				{
					ID:           "s1",
					Tool:         "brush",
					Color:        "#00FF00",
					Width:        12,
					TargetNodeID: "n1",
					Points:       []StrokePoint{{X: 0.2, Y: 0.5, P: 1}, {X: 0.8, Y: 0.5, P: 1}},
				},
			},
		},
		{
			ID:   "n2",
			Kind: "board",
			Rect: Rect{X: 240, Y: 40, W: 160, H: 120},
		},
	}, CollageOptions{
		Layout:  "board",
		Padding: 16,
	})
	if err != nil {
		t.Fatalf("RenderCollage board: %v", err)
	}
	if resBoard.Layout != "board" || len(resBoard.Placements) != 2 {
		t.Fatalf("expected board layout with 2 placements, got %+v", resBoard)
	}
	imgB, err := png.Decode(bytes.NewReader(resBoard.Data))
	if err != nil {
		t.Fatalf("decode board png: %v", err)
	}
	bp0 := resBoard.Placements[0]
	r, g, b, a = imgB.At(bp0.X+bp0.Width/2, bp0.Y+bp0.Height/2).RGBA()
	if a>>8 != 255 || g>>8 < 180 {
		t.Fatalf("expected baked green brush stroke on board collage tile, got rgba=(%d,%d,%d,%d)", r>>8, g>>8, b>>8, a>>8)
	}
}
