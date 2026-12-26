package core

import (
	"context"
	"encoding/base64"
	"image/color"
	"testing"

	"bowerbird/pkg/mcpserver"
)

func TestMCPCanvasToolsAndVersionBindingWithoutDelete(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")
	mgr := NewLibraryManager()
	t.Cleanup(func() { _ = mgr.CloseLibrary() })
	if _, err := mgr.CreateLibrary(t.TempDir(), "MCPCanvasTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	b := newMCPBackend(mgr)
	ctx := context.Background()
	png1 := base64.StdEncoding.EncodeToString(makeTestPNG(32, 32, color.NRGBA{R: 20, G: 100, B: 220, A: 255}))
	png2 := base64.StdEncoding.EncodeToString(makeTestPNG(32, 32, color.NRGBA{R: 220, G: 80, B: 40, A: 255}))

	added, err := b.ImportItemToCanvas(ctx, mcpserver.CanvasImportParams{
		Base64:   png1,
		Filename: "v1.png",
		Name:     "Hero v1",
	})
	if err != nil {
		t.Fatalf("ImportItemToCanvas: %v", err)
	}
	if added.Canvas == nil || len(added.AddedItems) != 1 || added.Canvas.NodeCount != 1 {
		t.Fatalf("unexpected ImportItemToCanvas result: %+v", added)
	}
	canvasID := added.Canvas.CanvasID
	v1ID := added.AddedItems[0].ID

	verRes, err := b.CreateCanvasItemVersion(ctx, mcpserver.CanvasVersionParams{
		CanvasID:    canvasID,
		TargetID:    v1ID,
		Base64:      png2,
		Filename:    "v2.png",
		Name:        "Hero v2",
		Prompt:      "warmer lighting",
		AddToCanvas: true,
	})
	if err != nil {
		t.Fatalf("CreateCanvasItemVersion: %v", err)
	}
	if verRes.NewItem == nil || verRes.VariantGroup == nil || verRes.Canvas == nil {
		t.Fatalf("unexpected CreateCanvasItemVersion result: %+v", verRes)
	}
	if verRes.Canvas.NodeCount != 2 {
		t.Fatalf("expected 2 nodes on canvas (original + new version), got %d", verRes.Canvas.NodeCount)
	}
	if _, err := mgr.GetItem(v1ID); err != nil {
		t.Fatalf("expected original item preserved in library: %v", err)
	}
	if _, err := mgr.GetItem(verRes.NewItem.ID); err != nil {
		t.Fatalf("expected new version item stored in library: %v", err)
	}
	if len(verRes.VariantGroup.Variants) < 1 {
		t.Fatalf("expected v2 bound as variant of v1, got %+v", verRes.VariantGroup)
	}

	c, err := mgr.GetCanvas(canvasID)
	if err != nil {
		t.Fatalf("GetCanvas: %v", err)
	}
	c.Data.Strokes = append(c.Data.Strokes, CanvasStroke{
		ID:           "st1",
		Tool:         CanvasStrokeToolBrush,
		Color:        "#00FF00",
		Width:        8,
		TargetItemID: c.Data.Nodes[0].ID,
		Points:       []CanvasStrokePoint{{X: 0.2, Y: 0.5}, {X: 0.8, Y: 0.5}},
	})
	if err := mgr.SaveCanvasData(canvasID, c.Data); err != nil {
		t.Fatalf("SaveCanvasData: %v", err)
	}
	img, err := b.GetAnnotatedNodeImage(ctx, "", canvasID, c.Data.Nodes[0].ID)
	if err != nil || img == nil || len(img.Data) == 0 {
		t.Fatalf("GetAnnotatedNodeImage failed: img=%v err=%v", img, err)
	}
}
