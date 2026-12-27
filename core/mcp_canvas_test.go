package core

import (
	"bytes"
	"context"
	"encoding/base64"
	"image/color"
	"image/png"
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

type stubCanvasMCPHost struct {
	Host
	state *mcpserver.CanvasState
}

func (s *stubCanvasMCPHost) Emit(string, any)                             {}
func (s *stubCanvasMCPHost) ListWindows() ([]mcpserver.WindowInfo, error) { return nil, nil }
func (s *stubCanvasMCPHost) GetWorkspaceContext(bool) (*mcpserver.WorkspaceContext, error) {
	return nil, nil
}
func (s *stubCanvasMCPHost) GetWindowContext(string, bool) (*mcpserver.WorkspaceContext, error) {
	return nil, nil
}
func (s *stubCanvasMCPHost) SetWorkspaceView(mcpserver.WorkspaceViewUpdate) (*mcpserver.WorkspaceContext, error) {
	return nil, nil
}
func (s *stubCanvasMCPHost) GetCanvasState(string) (*mcpserver.CanvasState, error) {
	return s.state, nil
}
func (s *stubCanvasMCPHost) RefreshActiveCanvas(string) {}

func TestMCPCanvasHeadlessRenderAllTargets(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")
	mgr := NewLibraryManager()
	t.Cleanup(func() { _ = mgr.CloseLibrary() })
	if _, err := mgr.CreateLibrary(t.TempDir(), "MCPCanvasRenderTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	b := newMCPBackend(mgr)
	ctx := context.Background()
	pngBytes := base64.StdEncoding.EncodeToString(makeTestPNG(64, 64, color.NRGBA{R: 220, G: 50, B: 50, A: 255}))
	added, err := b.ImportItemToCanvas(ctx, mcpserver.CanvasImportParams{
		Base64:   pngBytes,
		Filename: "hero.png",
		Name:     "Hero",
	})
	if err != nil {
		t.Fatalf("ImportItemToCanvas: %v", err)
	}
	canvasID := added.Canvas.CanvasID
	c, err := mgr.GetCanvas(canvasID)
	if err != nil {
		t.Fatalf("GetCanvas: %v", err)
	}
	c.Data.Nodes[0].X = 0
	c.Data.Nodes[0].Y = 0
	c.Data.Nodes[0].W = 240
	c.Data.Nodes[0].H = 180
	c.Data.Nodes = append(c.Data.Nodes,
		CanvasNode{ID: "board_1", Kind: CanvasNodeKindBoard, X: 320, Y: 0, W: 240, H: 180, ZOrder: 2, Label: "Sketch"},
		CanvasNode{ID: "text_1", Kind: CanvasNodeKindText, X: 640, Y: 0, W: 200, H: 120, ZOrder: 3, Text: "Lighting notes"},
	)
	c.Data.Edges = append(c.Data.Edges, CanvasEdge{ID: "e1", FromNodeID: c.Data.Nodes[0].ID, ToNodeID: "board_1"})
	c.Data.Strokes = append(c.Data.Strokes,
		CanvasStroke{
			ID:           "st-board",
			Tool:         CanvasStrokeToolBrush,
			Color:        "#FF0000",
			Width:        8,
			TargetItemID: "board_1",
			Points:       []CanvasStrokePoint{{X: 0.2, Y: 0.5, P: 1}, {X: 0.8, Y: 0.5, P: 1}},
		},
		CanvasStroke{
			ID:     "st-world",
			Tool:   CanvasStrokeToolBrush,
			Color:  "#22CC55",
			Width:  6,
			Points: []CanvasStrokePoint{{X: 100, Y: 260, P: 1}, {X: 400, Y: 260, P: 1}},
		},
	)
	if err := mgr.SaveCanvasData(canvasID, c.Data); err != nil {
		t.Fatalf("SaveCanvasData: %v", err)
	}

	state, err := b.GetCanvas(ctx, "", canvasID)
	if err != nil {
		t.Fatalf("GetCanvas state: %v", err)
	}
	if len(state.WorldStrokes) != 1 || state.WorldBounds == nil {
		t.Fatalf("expected 1 world stroke and worldBounds, got strokes=%d bounds=%+v", len(state.WorldStrokes), state.WorldBounds)
	}

	allRes, err := b.RenderCanvas(ctx, mcpserver.RenderCanvasParams{
		CanvasID:       canvasID,
		Target:         "all",
		Format:         "png",
		Theme:          "dark",
		ShowGrid:       true,
		ShowSelection:  true,
		ShowLabels:     true,
		IncludeNodes:   true,
		IncludeStrokes: true,
		MaxWidth:       1000,
		MaxHeight:      700,
	})
	if err != nil {
		t.Fatalf("RenderCanvas all: %v", err)
	}
	if allRes.Manifest.RenderedNodeCount != 3 || allRes.Manifest.WorldStrokeCount != 1 || len(allRes.Manifest.Edges) != 1 || len(allRes.Manifest.WorldStrokes) != 1 {
		t.Fatalf("unexpected all render manifest: %+v", allRes.Manifest)
	}
	if _, err := png.Decode(bytes.NewReader(allRes.Data)); err != nil {
		t.Fatalf("decode all render png: %v", err)
	}

	nodeRes, err := b.RenderCanvas(ctx, mcpserver.RenderCanvasParams{
		CanvasID:     canvasID,
		Target:       "node",
		NodeID:       "board_1",
		Format:       "png",
		ShowLabels:   true,
		IncludeNodes: true,
		MaxWidth:     640,
		MaxHeight:    480,
	})
	if err != nil || nodeRes.Manifest.RenderedNodeCount != 1 || nodeRes.Manifest.Nodes[0].StrokeCount != 1 {
		t.Fatalf("RenderCanvas single board node failed: err=%v manifest=%+v", err, nodeRes.Manifest)
	}

	nodesRes, err := b.RenderCanvas(ctx, mcpserver.RenderCanvasParams{
		CanvasID:     canvasID,
		Target:       "nodes",
		NodeIDs:      []string{c.Data.Nodes[0].ID, "board_1"},
		Format:       "png",
		IncludeNodes: true,
		MaxWidth:     800,
		MaxHeight:    600,
	})
	if err != nil || nodesRes.Manifest.RenderedNodeCount != 2 || len(nodesRes.Manifest.Edges) != 1 {
		t.Fatalf("RenderCanvas explicit nodes failed: err=%v manifest=%+v", err, nodesRes.Manifest)
	}

	regionRes, err := b.RenderCanvas(ctx, mcpserver.RenderCanvasParams{
		CanvasID:     canvasID,
		Target:       "region",
		Region:       &mcpserver.CanvasRect{X: 600, Y: -20, Width: 280, Height: 180},
		Format:       "png",
		IncludeNodes: true,
		MaxWidth:     500,
		MaxHeight:    400,
	})
	if err != nil || regionRes.Manifest.RenderedNodeCount != 1 || regionRes.Manifest.Nodes[0].ID != "text_1" {
		t.Fatalf("RenderCanvas region failed: err=%v manifest=%+v", err, regionRes.Manifest)
	}

	mgr.SetHost(&stubCanvasMCPHost{
		state: &mcpserver.CanvasState{
			WindowKey:       "main",
			CanvasID:        canvasID,
			SelectedNodeIDs: []string{c.Data.Nodes[0].ID, "board_1"},
			SelectedEdgeID:  "e1",
			Viewport: &mcpserver.CanvasViewport{
				X:              -20,
				Y:              -20,
				Width:          600,
				Height:         260,
				ViewportWidth:  1200,
				ViewportHeight: 520,
				Zoom:           2,
				Dark:           true,
			},
		},
	})

	selRes, err := b.RenderCanvas(ctx, mcpserver.RenderCanvasParams{
		Target:        "selection",
		Format:        "png",
		ShowSelection: true,
		IncludeNodes:  true,
		MaxWidth:      800,
		MaxHeight:     600,
	})
	if err != nil || selRes.Manifest.RenderedNodeCount != 2 || selRes.Manifest.SelectedEdgeID != "e1" {
		t.Fatalf("RenderCanvas selection failed: err=%v manifest=%+v", err, selRes.Manifest)
	}

	vpRes, err := b.RenderCanvas(ctx, mcpserver.RenderCanvasParams{
		Target:       "viewport",
		Format:       "png",
		Theme:        "auto",
		IncludeNodes: true,
		MaxWidth:     800,
		MaxHeight:    600,
	})
	if err != nil || vpRes.Manifest.RenderedNodeCount != 2 || vpRes.Manifest.Viewport == nil {
		t.Fatalf("RenderCanvas viewport failed: err=%v manifest=%+v", err, vpRes.Manifest)
	}

	secondPNG := base64.StdEncoding.EncodeToString(makeTestPNG(64, 64, color.NRGBA{R: 50, G: 100, B: 220, A: 255}))
	secondItem, err := mgr.ImportFromBase64("side.png", secondPNG)
	if err != nil {
		t.Fatalf("ImportFromBase64: %v", err)
	}

	collageDry, err := b.CreateCollage(ctx, mcpserver.CreateCollageParams{
		ItemIDs:       []string{c.Data.Nodes[0].ItemID, secondItem.ID},
		Layout:        "horizontal",
		Format:        "png",
		SaveToLibrary: false,
	})
	if err != nil || collageDry.Manifest.Saved || collageDry.Manifest.Layout != "horizontal" || len(collageDry.Data) == 0 || len(collageDry.Manifest.Placements) != 2 {
		t.Fatalf("CreateCollage headless dry-run failed: err=%v manifest=%+v bytes=%d", err, collageDry.Manifest, len(collageDry.Data))
	}

	collageCanvas, err := b.CreateCollage(ctx, mcpserver.CreateCollageParams{
		CanvasID:       canvasID,
		NodeIDs:        []string{c.Data.Nodes[0].ID, "board_1"},
		Layout:         "board",
		Format:         "png",
		IncludeStrokes: true,
		SaveToLibrary:  true,
		AddToCanvas:    true,
		Name:           "Board Stitch",
	})
	if err != nil {
		t.Fatalf("CreateCollage board save+canvas failed: %v", err)
	}
	if !collageCanvas.Manifest.Saved || collageCanvas.Manifest.Item == nil || collageCanvas.Manifest.NodeID == "" || collageCanvas.Manifest.Layout != "board" {
		t.Fatalf("unexpected board collage manifest: %+v", collageCanvas.Manifest)
	}
	updatedCanvas, err := mgr.GetCanvas(canvasID)
	if err != nil {
		t.Fatalf("GetCanvas after collage: %v", err)
	}
	if len(updatedCanvas.Data.Nodes) != len(c.Data.Nodes)+1 {
		t.Fatalf("expected collage node appended to canvas, got %d nodes (was %d)", len(updatedCanvas.Data.Nodes), len(c.Data.Nodes))
	}
}
