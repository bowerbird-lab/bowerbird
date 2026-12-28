package nsapp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

func TestWorkspace_CanvasesNavigationAndAIGeneration(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 50, G: 120, B: 220, A: 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	b64 := base64.StdEncoding.EncodeToString(buf.Bytes())

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]string{{"b64_json": b64}},
		})
	}))
	defer srv.Close()

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CanvasUITest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	if err := svc.SetAIImageSettings(core.AIImageSettings{
		BaseURL:     srv.URL + "/v1",
		APIKey:      "k",
		Model:       "m",
		DefaultSize: "1024x1024",
	}); err != nil {
		t.Fatalf("SetAIImageSettings: %v", err)
	}
	it, err := svc.ImportFromBase64("seed.png", b64)
	if err != nil {
		t.Fatalf("ImportFromBase64: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 800))
	ws.RefreshAll()

	app.Press("id:rail-nav-canvases")
	app.Find("id:canvas-sidebar")
	app.Find("id:canvas-empty-selection")
	assertNoRawI18nKeys(t, "CanvasSidebarEmpty", app.Texts())

	app.Press("id:canvas-empty-create")
	app.Type("id:create-canvas-name", "Concept Board")
	app.Press("id:create-canvas-submit")
	cur := ws.activeCanvas.Get()
	if cur == nil || cur.Name != "Concept Board" {
		t.Fatalf("unexpected active canvas: %+v", cur)
	}
	app.Find("id:canvas-stage")
	app.Find("id:canvas-world-overlay-layer")
	app.Find("id:canvas-tools-layer")
	app.Find("id:canvas-toolbar")
	if app.Exists("id:canvas-header-ai-settings") || app.Exists("id:canvas-sidebar-ai-settings") {
		t.Fatal("expected AI API settings removed from canvas chrome and moved to Settings")
	}
	app.Press("id:canvas-empty-add-assets")
	app.Find("id:canvas-asset-picker")
	app.Find("id:canvas-picker-item-" + it.ID)
	if app.Exists("id:canvas-picker-add") {
		t.Fatal("expected picker to use direct drag-and-drop without select/add footer button")
	}
	ws.AddItemsToCanvasAt(cur.ID, []string{it.ID}, 300, 260)
	ws.AddItemsToCanvasAt(cur.ID, []string{it.ID}, 520, 260)
	cur = ws.activeCanvas.Get()
	if len(cur.Data.Nodes) != 2 {
		t.Fatalf("expected 2 nodes on canvas after dropping same item twice, got %d", len(cur.Data.Nodes))
	}
	ws.canvasSelectedNodeIDs.Set([]string{cur.Data.Nodes[0].ID})
	mcpState := ws.snapshotCanvasMCPState("main")
	if mcpState == nil || len(mcpState.SelectedNodes) != 1 || mcpState.SelectedNodes[0].ItemID != it.ID {
		t.Fatalf("expected MCP canvas state to report selected node, got %+v", mcpState)
	}
	app.Press("id:canvas-picker-close")
	app.Press("id:canvas-ai-toggle")
	app.Find("id:canvas-ai-bar")
	if app.Exists("id:canvas-ai-bar-settings") {
		t.Fatal("expected AI API settings button removed from canvas AI bar")
	}
	app.Press("id:canvas-dock-add-board")
	app.Press("id:canvas-edit-node-btn")
	app.Find("id:canvas-draw-overlay")
	app.Find("id:canvas-brush-subbar")
	assertNoRawI18nKeys(t, "CanvasDrawOverlay", app.Texts())
	app.Press("id:canvas-draw-done")
	if app.Exists("id:canvas-draw-overlay") {
		t.Fatal("expected draw overlay to close after clicking Done")
	}
	assertNoRawI18nKeys(t, "CanvasEditor", app.Texts())

	ws.MutateActiveCanvas(func(d *core.CanvasData) {
		d.Strokes = append(d.Strokes, core.CanvasStroke{
			ID:           "s1",
			Tool:         core.CanvasStrokeToolBrush,
			Color:        "#EF4444",
			Width:        6,
			TargetItemID: d.Nodes[0].ID,
			Points:       []core.CanvasStrokePoint{{X: 0.2, Y: 0.2}, {X: 0.7, Y: 0.7}},
		})
	}, true)
	ws.FlushCanvasSave()

	aiNodeID := "ai-test-node"
	ws.MutateActiveCanvas(func(d *core.CanvasData) {
		d.Nodes = append(d.Nodes, core.CanvasNode{
			ID:        aiNodeID,
			Kind:      core.CanvasNodeKindAI,
			X:         450,
			Y:         80,
			W:         300,
			H:         300,
			Prompt:    "test prompt",
			Size:      "1024x1024",
			Status:    core.CanvasNodeStatusGenerating,
			RefNodeID: d.Nodes[0].ID,
		})
	}, true)
	ws.RunCanvasAIGeneration(cur.ID, aiNodeID, core.AIImageGenerateRequest{
		Prompt:     "test prompt",
		Size:       "1024x1024",
		RefItemID:  it.ID,
		RefStrokes: ws.activeCanvas.Get().Data.Strokes,
	})

	after := ws.activeCanvas.Get()
	var foundDone bool
	for _, n := range after.Data.Nodes {
		if n.ID == aiNodeID && n.Status == core.CanvasNodeStatusDone && n.ItemID != "" {
			foundDone = true
		}
	}
	if !foundDone {
		t.Fatalf("expected AI node to finish with generated item ID, got %+v", after.Data.Nodes)
	}
}

func TestCanvasEngine_GesturesSelectionDragResizeBrushAndEraser(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CanvasInteractionTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	var eng *CanvasEngine
	app := nsgotest.Start(t, nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		eng = NewCanvasEngine(cx, ws)
		cx.Cleanup(eng.Dispose)
		return nsgocore.View{TestID: "test-root"}
	}), nsgotest.Size(1000, 700))
	_ = app

	ws.CreateAndOpenCanvas("Interaction Board")
	ws.MutateActiveCanvas(func(d *core.CanvasData) {
		d.Camera = core.CanvasCamera{X: 0, Y: 0, Zoom: 1}
		d.Nodes = []core.CanvasNode{
			{ID: "n1", Kind: core.CanvasNodeKindBoard, X: 100, Y: 100, W: 200, H: 100, ZOrder: 1},
			{ID: "n2", Kind: core.CanvasNodeKindItem, X: 400, Y: 100, W: 160, H: 120, ZOrder: 2},
		}
	}, true)
	eng.SyncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())

	eng.HandleWheel(nsgocore.WheelEvent{
		Position: nsgocore.Point{X: 500, Y: 350},
		Delta:    nsgocore.Point{X: 40, Y: -25},
		Touchpad: true,
	})
	cam := eng.Camera()
	if cam.X != -40 || cam.Y != 25 {
		t.Fatalf("expected natural trackpad pan cam=(-40,25), got (%v,%v)", cam.X, cam.Y)
	}

	eng.setCamera(core.CanvasCamera{X: 0, Y: 0, Zoom: 1})
	eng.HandleWheel(nsgocore.WheelEvent{
		Position: nsgocore.Point{X: 500, Y: 350},
		Delta:    nsgocore.Point{Y: -60},
	})
	cam = eng.Camera()
	if cam.Zoom != 1 || cam.Y != 60 {
		t.Fatalf("expected plain mouse wheel to pan vertically without zooming, got %+v", cam)
	}
	eng.HandleWheel(nsgocore.WheelEvent{
		Position:  nsgocore.Point{X: 500, Y: 350},
		Delta:     nsgocore.Point{Y: -45},
		Modifiers: nsgocore.Modifiers{Shift: true},
	})
	cam = eng.Camera()
	if cam.Zoom != 1 || cam.X != 45 {
		t.Fatalf("expected shift+wheel to pan horizontally without zooming, got %+v", cam)
	}
	eng.HandleWheel(nsgocore.WheelEvent{
		Position:  nsgocore.Point{X: 500, Y: 350},
		Delta:     nsgocore.Point{Y: 120},
		Modifiers: nsgocore.Modifiers{Control: true},
	})
	cam = eng.Camera()
	if cam.Zoom <= 1 {
		t.Fatalf("expected ctrl+wheel to zoom in, got %+v", cam)
	}

	eng.setCamera(core.CanvasCamera{X: 0, Y: 0, Zoom: 1})
	eng.HandlePinch(nsgocore.GestureEvent{
		Phase:    nsgocore.GestureBegan,
		Position: nsgocore.Point{X: 200, Y: 150},
		Value:    1.0,
	})
	eng.HandlePinch(nsgocore.GestureEvent{
		Phase:    nsgocore.GestureChanged,
		Position: nsgocore.Point{X: 200, Y: 150},
		Value:    2.0,
	})
	eng.HandlePinch(nsgocore.GestureEvent{
		Phase:    nsgocore.GestureEnded,
		Position: nsgocore.Point{X: 200, Y: 150},
		Value:    2.0,
	})
	cam = eng.Camera()
	if math.Abs(cam.Zoom-2.0) > 1e-4 || math.Abs(cam.X-100) > 1e-4 || math.Abs(cam.Y-75) > 1e-4 {
		t.Fatalf("expected pinch zoom 2x around (200,150) => cam(100,75,2), got %+v", cam)
	}

	eng.setCamera(core.CanvasCamera{X: 0, Y: 0, Zoom: 1})

	eng.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 150, Y: 150},
		Clicks:   1,
	})
	eng.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: 210, Y: 180},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	eng.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: 350, Y: 300},
		PressedButton: nsgocore.MouseButtonNone,
	})
	if eng.mode != canvasModeIdle {
		t.Fatalf("expected drag to finish when mouse button is no longer held, mode=%v", eng.mode)
	}
	n1, ok := eng.NodeByID("n1")
	if !ok || n1.X != 160 || n1.Y != 130 {
		t.Fatalf("expected n1 to stop at (160,130) after button release, got (%v,%v)", n1.X, n1.Y)
	}

	eng.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 360, Y: 230},
		Clicks:   1,
	})
	if eng.mode != canvasModeResizeNode || eng.resizeHandle != resizeHandleSE {
		t.Fatalf("expected SE resize handle hit, mode=%v handle=%v", eng.mode, eng.resizeHandle)
	}
	eng.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: 460, Y: 280},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	eng.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 460, Y: 280},
		Clicks:   1,
	})
	n1, _ = eng.NodeByID("n1")
	if n1.W != 300 || n1.H != 150 {
		t.Fatalf("expected resized n1=(300x150), got (%vx%v)", n1.W, n1.H)
	}

	eng.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 10, Y: 10},
		Clicks:   1,
	})
	eng.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: 600, Y: 300},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	eng.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 600, Y: 300},
		Clicks:   1,
	})
	if len(eng.selectedIDs) != 2 {
		t.Fatalf("expected marquee to select 2 nodes, got %v", eng.selectedIDs)
	}

	eng.SetTool(canvasToolBrush)
	eng.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 50, Y: 400},
		Clicks:   1,
	})
	eng.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: 250, Y: 400},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	eng.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 250, Y: 400},
		Clicks:   1,
	})
	if len(eng.strokes) != 1 || len(eng.strokes[0].stroke.Points) < 2 {
		t.Fatalf("expected 1 committed brush stroke, got %d", len(eng.strokes))
	}

	eng.SetTool(canvasToolEraser)
	eng.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 150, Y: 340},
		Clicks:   1,
	})
	eng.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: 150, Y: 460},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	eng.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 150, Y: 460},
		Clicks:   1,
	})
	if len(eng.strokes) != 0 {
		t.Fatalf("expected fast vertical swipe eraser to erase horizontal stroke, remaining=%d", len(eng.strokes))
	}

	eng.Undo()
	if len(eng.strokes) != 1 {
		t.Fatalf("expected undo to restore erased stroke, got %d", len(eng.strokes))
	}

	eng.SetTool(canvasToolBrush)
	eng.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 60, Y: 500},
		Clicks:   1,
	})
	eng.SetTool(canvasToolSelect)
	if eng.tool != canvasToolSelect || eng.mode != canvasModeIdle {
		t.Fatalf("expected SetTool mid-drag to switch cleanly, tool=%s mode=%v", eng.tool, eng.mode)
	}
}

func TestCanvasGPU_RenderingStylusPressureAndIncrementalCapsules(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 220, G: 80, B: 60, A: 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	b64 := base64.StdEncoding.EncodeToString(buf.Bytes())

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CanvasGPUTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	it, err := svc.ImportFromBase64("gpu_seed.png", b64)
	if err != nil {
		t.Fatalf("ImportFromBase64: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 800), nsgotest.ManualFrames())
	ws.RefreshAll()
	ws.CreateAndOpenCanvas("GPU Board", it.ID)
	ws.MutateActiveCanvas(func(d *core.CanvasData) {
		d.Strokes = append(d.Strokes, core.CanvasStroke{
			ID:      "gpu_s1",
			Tool:    core.CanvasStrokeToolBrush,
			Color:   "#EF4444",
			Width:   10,
			Opacity: 1,
			Points: []core.CanvasStrokePoint{
				{X: 120, Y: 120, P: 0.25},
				{X: 220, Y: 160, P: 0.9},
				{X: 340, Y: 140, P: 0.4},
			},
		})
	}, true)
	app.Advance(16 * time.Millisecond)

	app.Find("id:canvas-gpu-surface")
	app.Advance(16 * time.Millisecond)

	frames := app.GPUFrames()
	if len(frames) == 0 {
		t.Fatalf("expected GPU frames submitted for canvas")
	}
	var totalDraws int
	for _, fr := range frames {
		totalDraws += fr.DrawsCount
	}
	if totalDraws < 3 {
		t.Fatalf("expected grid + card + instanced capsule stroke GPU draw calls (>=3), got %d", totalDraws)
	}

	recordStylusSample(0.25, true, false)
	s := newStrokeSmoother(false)
	p0 := s.Sample(10, 10, 0.25, true, 0.0)
	p1 := s.Sample(40, 20, 0.85, true, 0.016)
	if p0.P >= p1.P {
		t.Fatalf("expected tablet pressure to increase smoothly, got p0=%v p1=%v", p0.P, p1.P)
	}

	sub := subdivideCatmullRom([]core.CanvasStrokePoint{
		{X: 0, Y: 0, P: 0.2},
		{X: 40, Y: 30, P: 0.9},
		{X: 90, Y: 10, P: 0.3},
	}, 4.0)
	if len(sub) < 12 {
		t.Fatalf("expected Catmull-Rom subdivision to produce smooth intermediate points, got %d", len(sub))
	}

	stream := newLiveStrokeStream(core.CanvasStroke{
		ID:      "live1",
		Tool:    core.CanvasStrokeToolBrush,
		Color:   "#EF4444",
		Width:   12,
		Opacity: 1,
		Points:  []core.CanvasStrokePoint{{X: 0, Y: 0, P: 0.5}},
	}, false)
	for i := 1; i <= 50; i++ {
		prevBaked := len(stream.bakedBytes)
		stream.AppendPoint(core.CanvasStrokePoint{X: float64(i * 12), Y: math.Sin(float64(i)*0.2) * 40, P: 0.5 + 0.4*math.Sin(float64(i)*0.1)})
		if i >= 4 && len(stream.bakedBytes) <= prevBaked {
			t.Fatalf("expected incremental baked capsule bytes to grow at point %d", i)
		}
	}
	if len(stream.bakedBytes)%gpuCapsuleInstanceStride != 0 || len(stream.tailBytes)%gpuCapsuleInstanceStride != 0 {
		t.Fatalf("expected aligned GPU capsule instance buffers")
	}

	recordStylusSample(0, false, false)
}

func TestCanvasEngine_UIAndRenderLayerDecoupledOnHotPath(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CanvasDecoupleTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	var eng *CanvasEngine
	app := nsgotest.Start(t, nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		eng = NewCanvasEngine(cx, ws)
		cx.Cleanup(eng.Dispose)
		return nsgocore.View{TestID: "decouple-root"}
	}), nsgotest.Size(1200, 800))
	_ = app

	ws.CreateAndOpenCanvas("Pure GPU Canvas")
	ws.MutateActiveCanvas(func(d *core.CanvasData) {
		d.Nodes = []core.CanvasNode{
			{ID: "img1", Kind: core.CanvasNodeKindItem, MediaType: "image", X: 100, Y: 100, W: 300, H: 200, ZOrder: 1},
			{ID: "brd1", Kind: core.CanvasNodeKindBoard, MediaType: "board", X: 460, Y: 100, W: 480, H: 480, ZOrder: 2},
		}
	}, true)
	eng.SyncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())

	overlayRevBefore := eng.HUD().OverlayTransformRev.GetUntracked()
	zoomPctBefore := eng.HUD().ZoomPercent.GetUntracked()
	renderGenBefore := eng.RenderGen()

	for i := 0; i < 60; i++ {
		eng.HandleWheel(nsgocore.WheelEvent{
			Position: nsgocore.Point{X: 400, Y: 300},
			Delta:    nsgocore.Point{X: 12, Y: -8},
			Touchpad: true,
		})
	}

	if eng.HUD().OverlayTransformRev.GetUntracked() != overlayRevBefore {
		t.Fatalf("expected 0 overlay UI invalidations when panning pure GPU canvas")
	}
	if eng.HUD().ZoomPercent.GetUntracked() != zoomPctBefore {
		t.Fatalf("expected zoom percent UI signal untouched during pan")
	}
	if eng.RenderGen() <= renderGenBefore {
		t.Fatalf("expected GPU renderGen to advance on pan")
	}

	eng.SetTool(canvasToolBrush)
	eng.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 50, Y: 50},
		Clicks:   1,
	})
	overlayRevBefore = eng.HUD().OverlayTransformRev.GetUntracked()
	for i := 1; i <= 120; i++ {
		eng.HandleMouseMove(nsgocore.MouseEvent{
			Position:      nsgocore.Point{X: nsgocore.Points(50 + i*4), Y: nsgocore.Points(50 + i*2)},
			PressedButton: nsgocore.MouseButtonLeft,
		})
	}
	if eng.HUD().OverlayTransformRev.GetUntracked() != overlayRevBefore {
		t.Fatalf("expected 0 overlay UI invalidations while drawing 120-point brush stroke")
	}
	eng.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 530, Y: 290},
		Clicks:   1,
	})
	if !eng.strokesAppend {
		t.Fatalf("expected committing a world brush stroke to use append-only GPU path")
	}
}

func TestCanvasNodesAndChains_MultiModalAndMCP(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CanvasChainTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	var eng *CanvasEngine
	app := nsgotest.Start(t, nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		eng = NewCanvasEngine(cx, ws)
		cx.Cleanup(eng.Dispose)
		return nsgocore.View{TestID: "chain-test-root"}
	}), nsgotest.Size(1200, 800))
	_ = app

	ws.CreateAndOpenCanvas("Story Chain")
	eng.SyncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())

	txtNode := eng.AddTextNode("Text", "Prompt for scene 1", "")
	eng.UpdateNodeText(txtNode.ID, "Golden sunflowers in Van Gogh style")

	ws.MutateActiveCanvas(func(d *core.CanvasData) {
		d.Nodes = append(d.Nodes,
			core.CanvasNode{ID: "img1", Kind: core.CanvasNodeKindItem, MediaType: "image", Label: "sunflowers.jpg", X: 420, Y: 180, W: 200, H: 200, ZOrder: 2},
			core.CanvasNode{ID: "vid1", Kind: core.CanvasNodeKindItem, MediaType: "video", Label: "cut.mp4", X: 760, Y: 180, W: 220, H: 160, ZOrder: 3},
		)
	}, true)
	eng.SyncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())

	txt, ok := eng.NodeByID(txtNode.ID)
	if !ok {
		t.Fatalf("text node missing")
	}
	eng.setSelectedIDs([]string{txt.ID})
	rx, ry := eng.nodePortScreenPos(txt, portSideRight)
	eng.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: nsgocore.Points(rx), Y: nsgocore.Points(ry)},
		Clicks:   1,
	})
	if eng.mode != canvasModeLink {
		t.Fatalf("expected port drag to enter canvasModeLink, got %v", eng.mode)
	}
	eng.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: 500, Y: 260},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	eng.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 500, Y: 260},
		Clicks:   1,
	})
	if !eng.AddEdge("img1", "vid1") {
		t.Fatalf("expected img1 -> vid1 edge creation to succeed")
	}

	edges := eng.Edges()
	if len(edges) != 2 {
		t.Fatalf("expected 2 edges forming chain, got %d", len(edges))
	}

	mcpState := ws.snapshotCanvasMCPState("main")
	if mcpState == nil || mcpState.EdgeCount != 2 || len(mcpState.Edges) != 2 {
		t.Fatalf("expected MCP state to include 2 edges, got %+v", mcpState)
	}
	if len(mcpState.Chains) != 1 || len(mcpState.Chains[0]) != 3 ||
		mcpState.Chains[0][0] != txtNode.ID || mcpState.Chains[0][1] != "img1" || mcpState.Chains[0][2] != "vid1" {
		t.Fatalf("expected MCP chain [%s -> img1 -> vid1], got %+v", txtNode.ID, mcpState.Chains)
	}

	var foundText, foundVideo bool
	for _, n := range mcpState.Nodes {
		if n.ID == txtNode.ID && n.Kind == core.CanvasNodeKindText && n.Text == "Golden sunflowers in Van Gogh style" && len(n.OutgoingNodeIDs) == 1 {
			foundText = true
		}
		if n.ID == "vid1" && n.MediaType == "video" && len(n.IncomingNodeIDs) == 1 && n.IncomingNodeIDs[0] == "img1" {
			foundVideo = true
		}
	}
	if !foundText || !foundVideo {
		t.Fatalf("expected text and video nodes with link metadata in MCP state, foundText=%v foundVideo=%v", foundText, foundVideo)
	}

	eng.RemoveEdge(edges[1].ID)
	if len(eng.Edges()) != 1 {
		t.Fatalf("expected 1 edge after removing edge, got %d", len(eng.Edges()))
	}
	eng.Undo()
	if len(eng.Edges()) != 2 {
		t.Fatalf("expected undo to restore removed edge, got %d", len(eng.Edges()))
	}
}

func TestCanvasWhiteboard_SketchEraseAndComposite(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CanvasBoardTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	var eng *CanvasEngine
	app := nsgotest.Start(t, nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		eng = NewCanvasEngine(cx, ws)
		cx.Cleanup(eng.Dispose)
		return nsgocore.View{TestID: "board-test-root"}
	}), nsgotest.Size(1200, 800))
	_ = app

	ws.CreateAndOpenCanvas("Character Sketch")
	eng.SyncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())

	board := eng.AddBoardNode("Board", "")
	if board.Kind != core.CanvasNodeKindBoard || board.W != 480 || board.H != 480 {
		t.Fatalf("unexpected board node: %+v", board)
	}

	eng.ReplaceNodeStrokes(board.ID, []core.CanvasStroke{
		{
			ID:           "board_s1",
			Tool:         core.CanvasStrokeToolBrush,
			Color:        "#EF4444",
			Width:        6,
			Opacity:      1,
			TargetItemID: board.ID,
			Points:       []core.CanvasStrokePoint{{X: 0.25, Y: 0.25}, {X: 0.65, Y: 0.65}},
		},
	})

	boardStrokes := eng.strokesForNode(board.ID)
	if len(boardStrokes) != 1 {
		t.Fatalf("expected 1 stroke bound to whiteboard, got %d", len(boardStrokes))
	}

	pngBytes, err := core.CompositeWhiteboardImage(board.W, board.H, boardStrokes)
	if err != nil || len(pngBytes) < 100 {
		t.Fatalf("CompositeWhiteboardImage failed: err=%v len=%d", err, len(pngBytes))
	}

	eng.SetTool(canvasToolEraser)
	mx, my := eng.WorldToScreen(board.X+board.W*0.45, board.Y+board.H*0.45)
	eng.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: nsgocore.Points(mx - 40), Y: nsgocore.Points(my + 40)},
		Clicks:   1,
	})
	eng.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: nsgocore.Points(mx + 40), Y: nsgocore.Points(my - 40)},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	eng.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: nsgocore.Points(mx + 40), Y: nsgocore.Points(my - 40)},
		Clicks:   1,
	})
	if len(eng.strokesForNode(board.ID)) != 0 {
		t.Fatalf("expected eraser to remove whiteboard stroke")
	}
}

func TestCanvasEngine_BrushDrawToConnect(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CanvasDrawConnectTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	var eng *CanvasEngine
	app := nsgotest.Start(t, nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		eng = NewCanvasEngine(cx, ws)
		cx.Cleanup(eng.Dispose)
		return nsgocore.View{TestID: "draw-connect-root"}
	}), nsgotest.Size(1200, 800))
	_ = app

	ws.CreateAndOpenCanvas("Connect Flow")
	ws.MutateActiveCanvas(func(d *core.CanvasData) {
		d.Camera = core.CanvasCamera{X: 0, Y: 0, Zoom: 1}
		d.Nodes = []core.CanvasNode{
			{ID: "itemA", Kind: core.CanvasNodeKindItem, ItemID: "it_a", MediaType: "image", X: 100, Y: 100, W: 160, H: 140, ZOrder: 1},
			{ID: "itemB", Kind: core.CanvasNodeKindItem, ItemID: "it_b", MediaType: "image", X: 420, Y: 100, W: 160, H: 140, ZOrder: 2},
			{ID: "itemC", Kind: core.CanvasNodeKindBoard, MediaType: "board", X: 740, Y: 100, W: 160, H: 140, ZOrder: 3},
		}
	}, true)
	eng.SyncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())

	eng.setSelectedIDs([]string{"itemA"})
	eng.SetTool(canvasToolBrush)
	eng.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 130, Y: 130},
		Clicks:   1,
	})
	eng.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: 200, Y: 180},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	eng.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 200, Y: 180},
		Clicks:   1,
	})
	if len(eng.strokesForNode("itemA")) != 0 {
		t.Fatalf("expected direct canvas brush stroke not to bind inside selected item")
	}
	if len(eng.strokes) != 1 || eng.strokes[0].stroke.TargetItemID != "" {
		t.Fatalf("expected normal world stroke when staying within one node, got %d", len(eng.strokes))
	}
	eng.ClearAllStrokes()

	eng.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 220, Y: 170},
		Clicks:   1,
	})
	for x := 250; x <= 460; x += 30 {
		eng.HandleMouseMove(nsgocore.MouseEvent{
			Position:      nsgocore.Point{X: nsgocore.Points(x), Y: 170},
			PressedButton: nsgocore.MouseButtonLeft,
		})
	}
	if eng.brushLinkFromID != "itemA" || eng.brushLinkToID != "itemB" {
		t.Fatalf("expected live brush link preview itemA -> itemB, got %q -> %q", eng.brushLinkFromID, eng.brushLinkToID)
	}
	eng.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 460, Y: 170},
		Clicks:   1,
	})
	if len(eng.edges) != 1 || eng.edges[0].FromNodeID != "itemA" || eng.edges[0].ToNodeID != "itemB" {
		t.Fatalf("expected auto-created edge itemA -> itemB, got %+v", eng.edges)
	}
	if len(eng.strokes) != 0 {
		t.Fatalf("expected connecting stroke not to be left on canvas, got %d strokes", len(eng.strokes))
	}
	if eng.brushLinkFromID != "" || eng.brushLinkToID != "" {
		t.Fatalf("expected live link preview cleared after release")
	}

	eng.Undo()
	if len(eng.edges) != 0 {
		t.Fatalf("expected undo to remove auto-connected edge, got %d", len(eng.edges))
	}

	eng.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 272, Y: 170},
		Clicks:   1,
	})
	for x := 300; x <= 390; x += 22 {
		eng.HandleMouseMove(nsgocore.MouseEvent{
			Position:      nsgocore.Point{X: nsgocore.Points(x), Y: 170},
			PressedButton: nsgocore.MouseButtonLeft,
		})
	}
	eng.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 390, Y: 170},
		Clicks:   1,
	})
	if len(eng.edges) != 1 || eng.edges[0].FromNodeID != "itemA" || eng.edges[0].ToNodeID != "itemB" {
		t.Fatalf("expected ray-pointing stroke near itemA -> itemB to auto-connect, got %+v", eng.edges)
	}

	eng.SetTool(canvasToolSelect)
	recordStylusSample(0.6, true, false)
	defer recordStylusSample(0, false, false)

	eng.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 540, Y: 170},
		Clicks:   1,
	})
	for x := 570; x <= 770; x += 35 {
		eng.HandleMouseMove(nsgocore.MouseEvent{
			Position:      nsgocore.Point{X: nsgocore.Points(x), Y: 170},
			PressedButton: nsgocore.MouseButtonLeft,
		})
	}
	eng.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 770, Y: 170},
		Clicks:   1,
	})
	if len(eng.edges) != 2 || eng.edges[1].FromNodeID != "itemB" || eng.edges[1].ToNodeID != "itemC" {
		t.Fatalf("expected stylus draw-to-connect in select mode itemB -> itemC, got %+v", eng.edges)
	}
}

func TestCanvasToolPersistenceAndTextZoomLOD(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CanvasPrefsTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	var eng *CanvasEngine
	app := nsgotest.Start(t, nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		eng = NewCanvasEngine(cx, ws)
		cx.Cleanup(eng.Dispose)
		return nsgocore.View{TestID: "prefs-test-root"}
	}), nsgotest.Size(1200, 800))
	_ = app

	ws.CreateAndOpenCanvas("Board A")
	eng.SyncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())
	canvasAID := ws.activeCanvas.Get().ID

	eng.SetTool(canvasToolBrush)
	eng.SetBrushColor("#3B82F6")
	eng.SetBrushWidth(16)
	ws.FlushCanvasSave()

	ws.CreateAndOpenCanvas("Board B")
	eng.SyncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())
	if eng.tool != canvasToolSelect || eng.brushColor != defaultBrushColor || eng.brushWidth != defaultBrushWidth {
		t.Fatalf("expected new canvas to use default tool state, got tool=%s color=%s width=%v",
			eng.tool, eng.brushColor, eng.brushWidth)
	}

	ws.OpenCanvas(canvasAID)
	eng.SyncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())
	if eng.tool != canvasToolBrush || eng.brushColor != "#3B82F6" || eng.brushWidth != 16 {
		t.Fatalf("expected reopened Board A to restore tool state, got tool=%s color=%s width=%v",
			eng.tool, eng.brushColor, eng.brushWidth)
	}

	eng.SetTool(canvasToolEraser)
	eng.SetBrushWidth(28)
	ws.FlushCanvasSave()
	ws.CreateAndOpenCanvas("Board C")
	eng.SyncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())
	ws.OpenCanvas(canvasAID)
	eng.SyncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())
	if eng.tool != canvasToolEraser || eng.brushWidth != 28 {
		t.Fatalf("expected updated Board A tool state to persist, got tool=%s width=%v",
			eng.tool, eng.brushWidth)
	}

	eng.SetTool(canvasToolSelect)
	txt := eng.AddTextNode("Text", "Body content", "")
	if eng.HUD().EditingTextNodeID.GetUntracked() != txt.ID {
		t.Fatalf("expected newly added text node to enter edit mode")
	}
	eng.HandleKeyDown(nsgocore.KeyEvent{Key: "escape"})
	if eng.HUD().EditingTextNodeID.GetUntracked() != "" {
		t.Fatalf("expected Escape to exit text edit mode")
	}
}

func TestCanvasDrawModal_FocusedSketchAndSync(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CanvasDrawModalTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	var eng *CanvasEngine
	var modalSt *DrawModalEngine
	app := nsgotest.Start(t, nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		eng = NewCanvasEngine(cx, ws)
		cx.Cleanup(eng.Dispose)
		return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
			if id := eng.HUD().EditingDrawNodeID.Get(); id != "" {
				modalSt = NewDrawModalEngine(cx, ws, eng, id)
			}
			return nsgocore.View{TestID: "draw-modal-test-root"}
		})
	}), nsgotest.Size(1200, 800))
	_ = app

	ws.CreateAndOpenCanvas("Focused Draw")
	eng.SyncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())
	board := eng.AddBoardNode("Board", "")
	eng.OpenDrawEditor(board.ID)
	if modalSt == nil {
		t.Fatalf("expected draw modal engine to initialize")
	}
	modalSt.HandleLayout(nsgocore.Bounds{Size: nsgocore.Size{Width: 1200, Height: 800}})
	nx, ny, nw, nh := modalSt.NodeRectOnScreen(board)
	modalSt.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: nsgocore.Points(nx + nw*0.25), Y: nsgocore.Points(ny + nh*0.25)},
		Clicks:   1,
	})
	modalSt.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: nsgocore.Points(nx + nw*0.75), Y: nsgocore.Points(ny + nh*0.75)},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	modalSt.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: nsgocore.Points(nx + nw*0.75), Y: nsgocore.Points(ny + nh*0.75)},
		Clicks:   1,
	})
	if len(eng.strokesForNode(board.ID)) != 1 {
		t.Fatalf("expected draw modal stroke to sync back to canvas board node")
	}
	modalSt.Undo()
	if len(eng.strokesForNode(board.ID)) != 0 {
		t.Fatalf("expected draw modal undo to clear synced stroke")
	}
	modalSt.Redo()
	if len(eng.strokesForNode(board.ID)) != 1 {
		t.Fatalf("expected draw modal redo to restore synced stroke")
	}
	eng.CloseDrawEditor()
	if eng.HUD().EditingDrawNodeID.GetUntracked() != "" {
		t.Fatalf("expected draw editor to close")
	}

	eng.SetTool(canvasToolSelect)
	recordStylusSample(0.6, true, false)
	defer recordStylusSample(0, false, false)
	eng.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 80, Y: 80},
		Clicks:   1,
	})
	eng.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: 180, Y: 120},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	eng.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 180, Y: 120},
		Clicks:   1,
	})
	if len(eng.strokes) < 2 {
		t.Fatalf("expected stylus pen in select tool to draw directly, strokes=%d", len(eng.strokes))
	}

	recordStylusSample(0.7, true, true)
	eng.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 80, Y: 60},
		Clicks:   1,
	})
	eng.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: 120, Y: 140},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	eng.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 120, Y: 140},
		Clicks:   1,
	})
	if len(eng.strokes) != 1 {
		t.Fatalf("expected stylus eraser tip in select tool to erase directly, strokes=%d", len(eng.strokes))
	}
}

func TestCanvasTextNode_SkeletonOnZoomOut(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CanvasTextSkeletonTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)
	tr := i18n.New("en")

	var eng *CanvasEngine
	var nodeID string
	app := nsgotest.Start(t, nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		eng = NewCanvasEngine(cx, ws)
		cx.Cleanup(eng.Dispose)
		colors := ui.ColorsOf(cx)
		item := func() core.CanvasNode {
			n, _ := eng.NodeByID(nodeID)
			return n
		}
		key := canvasNodeContentKey{id: "txt_skel", kind: core.CanvasNodeKindText, label: "Text 1"}
		nodeID = key.id
		eng.setNodes([]core.CanvasNode{{
			ID:        key.id,
			Kind:      core.CanvasNodeKindText,
			MediaType: "text",
			Label:     key.label,
			Text:      "Sample body",
			X:         0,
			Y:         0,
			W:         240,
			H:         220,
			Status:    core.CanvasNodeStatusDone,
		}})
		return renderCanvasOverlayNodeInner(cx, eng, nil, ws, tr, colors, key, item)
	}), nsgotest.Size(400, 400))

	app.Find("id:canvas-text-preview-txt_skel")
	if app.Exists("id:canvas-text-skeleton-txt_skel") {
		t.Fatalf("expected normal zoom to show preview, not skeleton")
	}

	eng.setCamera(core.CanvasCamera{Zoom: 0.3})
	app.Advance(16 * time.Millisecond)
	app.Find("id:canvas-text-skeleton-txt_skel")
	if app.Exists("id:canvas-text-preview-txt_skel") {
		t.Fatalf("expected zoomed-out text node to render skeleton instead of preview")
	}

	eng.setNodes([]core.CanvasNode{{
		ID:        "txt_skel",
		Kind:      core.CanvasNodeKindText,
		MediaType: "text",
		Label:     "Text 1",
		Text:      "Sample body",
		X:         0,
		Y:         0,
		W:         900,
		H:         800,
		Status:    core.CanvasNodeStatusDone,
	}})
	app.Advance(16 * time.Millisecond)
	app.Find("id:canvas-text-skeleton-txt_skel")
	if app.Exists("id:canvas-text-preview-txt_skel") {
		t.Fatalf("expected resizing a text node while zoomed out to keep skeleton mode")
	}

	eng.HUD().EditingTextNodeID.Set("txt_skel")
	app.Advance(16 * time.Millisecond)
	app.Find("id:canvas-text-input-txt_skel")
	if app.Exists("id:canvas-text-skeleton-txt_skel") {
		t.Fatalf("expected active edit mode to bypass skeleton")
	}

	eng.HUD().EditingTextNodeID.Set("")
	app.Advance(16 * time.Millisecond)
	app.Find("id:canvas-text-skeleton-txt_skel")

	eng.setCamera(core.CanvasCamera{Zoom: 0.5})
	app.Advance(16 * time.Millisecond)
	app.Find("id:canvas-text-preview-txt_skel")
	if app.Exists("id:canvas-text-skeleton-txt_skel") {
		t.Fatalf("expected zooming back in to restore preview")
	}
}

func TestCanvasLinkDrag_EmptySpaceOpensAddMenu(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CanvasLinkMenuTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	var eng *CanvasEngine
	app := nsgotest.Start(t, nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		eng = NewCanvasEngine(cx, ws)
		cx.Cleanup(eng.Dispose)
		return nsgocore.View{TestID: "link-menu-test-root"}
	}), nsgotest.Size(1200, 800))
	_ = app

	ws.CreateAndOpenCanvas("Link Menu Board")
	eng.SyncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())

	src := eng.AddTextNode("Text", "Source", "")
	eng.HUD().EditingTextNodeID.Set("")
	eng.setSelectedIDs([]string{src.ID})

	rx, ry := eng.nodePortScreenPos(src, portSideRight)
	eng.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: nsgocore.Points(rx), Y: nsgocore.Points(ry)},
		Clicks:   1,
	})
	eng.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: nsgocore.Points(rx + 180), Y: nsgocore.Points(ry + 40)},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	eng.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: nsgocore.Points(rx + 180), Y: nsgocore.Points(ry + 40)},
		Clicks:   1,
	})

	pm := eng.HUD().PendingLinkMenu.GetUntracked()
	if pm == nil || pm.FromNodeID != src.ID || pm.FromSide != portSideRight {
		t.Fatalf("expected pendingLinkMenu from right port, got %+v", pm)
	}

	added := eng.AddTextNodeAt("Text", "Next", pm.FromNodeID, pm.FromSide, pm.WorldX, pm.WorldY)
	if eng.HUD().PendingLinkMenu.GetUntracked() != nil {
		t.Fatalf("expected pendingLinkMenu to clear after creating node")
	}
	edges := eng.Edges()
	if len(edges) != 1 || edges[0].FromNodeID != src.ID || edges[0].ToNodeID != added.ID {
		t.Fatalf("expected edge %s -> %s, got %+v", src.ID, added.ID, edges)
	}

	eng.setSelectedIDs([]string{src.ID})
	lx, ly := eng.nodePortScreenPos(src, portSideLeft)
	eng.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: nsgocore.Points(lx), Y: nsgocore.Points(ly)},
		Clicks:   1,
	})
	eng.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: nsgocore.Points(lx - 140), Y: nsgocore.Points(ly)},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	eng.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: nsgocore.Points(lx - 140), Y: nsgocore.Points(ly)},
		Clicks:   1,
	})
	pm = eng.HUD().PendingLinkMenu.GetUntracked()
	if pm == nil || pm.FromNodeID != src.ID || pm.FromSide != portSideLeft {
		t.Fatalf("expected pendingLinkMenu from left port, got %+v", pm)
	}
	board := eng.AddBoardNodeAt("Board", pm.FromNodeID, pm.FromSide, pm.WorldX, pm.WorldY)
	edges = eng.Edges()
	if len(edges) != 2 || edges[1].FromNodeID != board.ID || edges[1].ToNodeID != src.ID {
		t.Fatalf("expected edge %s -> %s, got %+v", board.ID, src.ID, edges)
	}

	eng.HUD().PendingLinkMenu.Set(&canvasPendingLinkMenu{FromNodeID: src.ID, FromSide: portSideRight})
	eng.HandleKeyDown(nsgocore.KeyEvent{Key: "escape"})
	if eng.HUD().PendingLinkMenu.GetUntracked() != nil {
		t.Fatalf("expected Escape to dismiss pendingLinkMenu")
	}
}

func TestCanvasResize_FreeForTextAndBoardLockedForMedia(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CanvasResizePolicyTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	var eng *CanvasEngine
	app := nsgotest.Start(t, nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		eng = NewCanvasEngine(cx, ws)
		cx.Cleanup(eng.Dispose)
		return nsgocore.View{TestID: "resize-policy-test-root"}
	}), nsgotest.Size(1200, 800))
	_ = app

	ws.CreateAndOpenCanvas("Resize Policy")
	eng.SyncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())

	eng.setNodes([]core.CanvasNode{
		{ID: "txt1", Kind: core.CanvasNodeKindText, MediaType: "text", X: 100, Y: 100, W: 200, H: 200},
		{ID: "brd1", Kind: core.CanvasNodeKindBoard, MediaType: "board", X: 400, Y: 100, W: 200, H: 200},
		{ID: "img1", Kind: core.CanvasNodeKindItem, MediaType: "image", X: 700, Y: 100, W: 300, H: 200},
	})
	eng.setCamera(core.CanvasCamera{Zoom: 1})

	dragSE := func(nodeID string, dx, dy float64) core.CanvasNode {
		eng.setSelectedIDs([]string{nodeID})
		n, ok := eng.NodeByID(nodeID)
		if !ok {
			t.Fatalf("node %s missing", nodeID)
		}
		sx, sy := eng.WorldToScreen(n.X+n.W, n.Y+n.H)
		eng.HandleMouseDown(nsgocore.MouseButtonEvent{
			Button:   nsgocore.MouseButtonLeft,
			Position: nsgocore.Point{X: nsgocore.Points(sx), Y: nsgocore.Points(sy)},
			Clicks:   1,
		})
		eng.HandleMouseMove(nsgocore.MouseEvent{
			Position:      nsgocore.Point{X: nsgocore.Points(sx + dx), Y: nsgocore.Points(sy + dy)},
			PressedButton: nsgocore.MouseButtonLeft,
		})
		eng.HandleMouseUp(nsgocore.MouseButtonEvent{
			Button:   nsgocore.MouseButtonLeft,
			Position: nsgocore.Point{X: nsgocore.Points(sx + dx), Y: nsgocore.Points(sy + dy)},
			Clicks:   1,
		})
		updated, _ := eng.NodeByID(nodeID)
		return updated
	}

	txt := dragSE("txt1", 120, 20)
	if txt.W != 320 || txt.H != 220 {
		t.Fatalf("expected text node free resize to 320x220, got %vx%v", txt.W, txt.H)
	}
	brd := dragSE("brd1", 40, 140)
	if brd.W != 240 || brd.H != 340 {
		t.Fatalf("expected board node free resize to 240x340, got %vx%v", brd.W, brd.H)
	}
	img := dragSE("img1", 150, 10)
	if img.W != 300 || img.H != 200 {
		t.Fatalf("expected image node to disallow resizing and stay 300x200, got %vx%v", img.W, img.H)
	}
	eng.setSelectedIDs([]string{"img1"})
	sx, sy := eng.WorldToScreen(img.X+img.W, img.Y+img.H)
	if _, h := eng.hitTestResizeHandle(sx, sy); h != resizeHandleNone {
		t.Fatalf("expected no resize handle on image node, got %v", h)
	}
}

func TestCanvasBrushStabilization_JitterReductionCornerPreservationAndSettings(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	_, svc, _ := setupIsolatedService(t)
	def := svc.GetCanvasBrushSettings()
	if !def.StabilizationEnabled || def.StabilizationStrength != 45 || !def.PreserveCorners {
		t.Fatalf("unexpected default brush settings: %+v", def)
	}
	if err := svc.SetCanvasBrushSettings(core.CanvasBrushSettings{
		StabilizationEnabled:  true,
		StabilizationStrength: 80,
		PreserveCorners:       true,
	}); err != nil {
		t.Fatalf("SetCanvasBrushSettings: %v", err)
	}
	got := svc.GetCanvasBrushSettings()
	if !got.StabilizationEnabled || got.StabilizationStrength != 80 || !got.PreserveCorners {
		t.Fatalf("unexpected persisted brush settings: %+v", got)
	}

	rawJitter := func(cfg core.CanvasBrushSettings) float64 {
		sm := newStrokeSmootherWithSettings(false, 1.0, cfg)
		pts := make([]core.CanvasStrokePoint, 0, 64)
		for i := 0; i < 64; i++ {
			x := float64(i) * 5.0
			jitter := 3.5
			if i%2 == 0 {
				jitter = -3.5
			}
			y := 100.0 + jitter
			pts = append(pts, sm.Sample(x, y, 0.7, true, float64(i)*0.008))
		}
		pts = smoothStrokePostProcess(pts, cfg)
		var sumDev float64
		for _, p := range pts[4 : len(pts)-4] {
			sumDev += math.Abs(p.Y - 100.0)
		}
		return sumDev / float64(len(pts)-8)
	}

	devOff := rawJitter(core.CanvasBrushSettings{StabilizationEnabled: false, StabilizationStrength: 0})
	devHigh := rawJitter(core.CanvasBrushSettings{StabilizationEnabled: true, StabilizationStrength: 80, PreserveCorners: true})
	if devHigh >= devOff*0.35 {
		t.Fatalf("expected stabilization to cut hand jitter by >65%%, devOff=%.3f devHigh=%.3f", devOff, devHigh)
	}

	cornerPts := []core.CanvasStrokePoint{
		{X: 0, Y: 0, P: 0.8},
		{X: 30, Y: 0, P: 0.8},
		{X: 60, Y: 0, P: 0.8},
		{X: 60, Y: 30, P: 0.8},
		{X: 60, Y: 60, P: 0.8},
	}
	preserved := smoothStrokePostProcess(cornerPts, core.CanvasBrushSettings{
		StabilizationEnabled:  true,
		StabilizationStrength: 90,
		PreserveCorners:       true,
	})
	if math.Hypot(preserved[2].X-60, preserved[2].Y-0) > 1e-6 {
		t.Fatalf("expected sharp 90-degree corner to be pinned, got (%v,%v)", preserved[2].X, preserved[2].Y)
	}
}

func TestWorkspace_CanvasAssetPickerWithManyFolders(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	makePNG := func(c color.NRGBA) string {
		img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
		for y := 0; y < 16; y++ {
			for x := 0; x < 16; x++ {
				img.SetNRGBA(x, y, c)
			}
		}
		var buf bytes.Buffer
		_ = png.Encode(&buf, img)
		return base64.StdEncoding.EncodeToString(buf.Bytes())
	}
	b64A := makePNG(color.NRGBA{R: 90, G: 160, B: 230, A: 255})
	b64B := makePNG(color.NRGBA{R: 220, G: 100, B: 80, A: 255})

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CanvasPickerManyFolders"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	root, err := svc.CreateFolder("Collection", "")
	if err != nil {
		t.Fatalf("CreateFolder root: %v", err)
	}
	var targetFolderID string
	for i := 0; i < 40; i++ {
		f, err := svc.CreateFolder(fmt.Sprintf("Long Nested Category Name Number %02d (Series Edition)", i+1), root.ID)
		if err != nil {
			t.Fatalf("CreateFolder child %d: %v", i, err)
		}
		if i == 0 {
			targetFolderID = f.ID
		}
	}

	it1, err := svc.ImportFromBase64("in-folder.png", b64A)
	if err != nil {
		t.Fatalf("ImportFromBase64 it1: %v", err)
	}
	it2, err := svc.ImportFromBase64("other.png", b64B)
	if err != nil {
		t.Fatalf("ImportFromBase64 it2: %v", err)
	}
	if err := svc.AddItemToFolder(it1.ID, targetFolderID); err != nil {
		t.Fatalf("AddItemToFolder: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 800))
	ws.RefreshAll()

	app.Press("id:rail-nav-canvases")
	app.Press("id:canvas-empty-create")
	app.Type("id:create-canvas-name", "Picker Board")
	app.Press("id:create-canvas-submit")
	app.Press("id:canvas-empty-add-assets")

	pickerRect := app.Find("id:canvas-asset-picker").Bounds()
	toggleRect := app.Find("id:canvas-picker-toggle").Bounds()
	sidebarRect := app.Find("id:canvas-sidebar").Bounds()
	if pickerRect.Origin.Y+pickerRect.Size.Height > toggleRect.Origin.Y+1 {
		t.Fatalf("expected picker to float above toolbar toggle: picker=%+v toggle=%+v", pickerRect, toggleRect)
	}
	pickerCenterX := pickerRect.Origin.X + pickerRect.Size.Width*0.5
	toggleCenterX := toggleRect.Origin.X + toggleRect.Size.Width*0.5
	if math.Abs(float64(pickerCenterX-toggleCenterX)) > 60 {
		t.Fatalf("expected picker horizontally anchored to toolbar toggle: picker=%+v toggle=%+v", pickerRect, toggleRect)
	}
	if pickerRect.Origin.X < sidebarRect.Origin.X+sidebarRect.Size.Width {
		t.Fatalf("expected picker clear of floating sidebar: picker=%+v sidebar=%+v", pickerRect, sidebarRect)
	}
	scrollRect := app.Find("id:canvas-picker-scroll").Bounds()
	if scrollRect.Size.Height < 200 {
		t.Fatalf("expected picker scroll grid height >= 200 with 41 folders, got %.1f", scrollRect.Size.Height)
	}
	if scrollRect.Origin.Y+scrollRect.Size.Height > pickerRect.Origin.Y+pickerRect.Size.Height+1 {
		t.Fatalf("expected picker scroll grid to stay within picker bounds: scroll=%+v picker=%+v", scrollRect, pickerRect)
	}

	item1Rect := app.Find("id:canvas-picker-item-" + it1.ID).Bounds()
	if item1Rect.Size.Height <= 0 || item1Rect.Origin.Y >= pickerRect.Origin.Y+pickerRect.Size.Height {
		t.Fatalf("expected picker item to be visible inside picker: item=%+v picker=%+v", item1Rect, pickerRect)
	}
	app.Find("id:canvas-picker-item-" + it2.ID)

	app.Press("id:canvas-picker-folder-select")
	app.Settle()
	app.Press("id:canvas-picker-folder-" + targetFolderID)
	app.Settle()

	app.Find("id:canvas-picker-item-" + it1.ID)
	if app.Exists("id:canvas-picker-item-" + it2.ID) {
		t.Fatalf("expected other item to be filtered out after selecting folder (clearExists=%v)", app.Exists("id:canvas-picker-folder-clear"))
	}

	app.Press("id:canvas-picker-folder-clear")
	app.Settle()
	app.Find("id:canvas-picker-item-" + it1.ID)
	app.Find("id:canvas-picker-item-" + it2.ID)
}

func TestCanvasGPUShaderModulesCompile(t *testing.T) {
	gridMod, cardMod, capsuleMod, flatMod := canvasGPUShaderModules()
	if gridMod == nil || cardMod == nil || capsuleMod == nil || flatMod == nil {
		t.Fatal("expected all canvas GPU shader modules to compile")
	}
}

func BenchmarkLiveStrokeAppendPoint(b *testing.B) {
	stream := newLiveStrokeStream(core.CanvasStroke{
		ID:      "bench_live",
		Tool:    core.CanvasStrokeToolBrush,
		Color:   "#EF4444",
		Width:   10,
		Opacity: 1,
		Points:  []core.CanvasStrokePoint{{X: 0, Y: 0, P: 0.6}},
	}, false)
	for i := 1; i < 500; i++ {
		stream.AppendPoint(core.CanvasStrokePoint{X: float64(i * 4), Y: math.Sin(float64(i)*0.1) * 50, P: 0.7})
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		stream.AppendPoint(core.CanvasStrokePoint{X: float64((500 + i) * 4), Y: math.Sin(float64(i)*0.1) * 50, P: 0.7})
	}
}

func BenchmarkEraserAABB1000Strokes(b *testing.B) {
	entries := make([]strokeEntry, 1000)
	for i := 0; i < 1000; i++ {
		ox := float64((i % 50) * 120)
		oy := float64((i / 50) * 120)
		pts := make([]core.CanvasStrokePoint, 32)
		for j := range pts {
			pts[j] = core.CanvasStrokePoint{X: ox + float64(j*3), Y: oy + math.Sin(float64(j)*0.3)*20, P: 0.7}
		}
		entries[i] = newStrokeEntry(core.CanvasStroke{
			ID:     fmt.Sprintf("s_%d", i),
			Tool:   core.CanvasStrokeToolBrush,
			Color:  "#EF4444",
			Width:  8,
			Points: pts,
		})
	}
	eng := &CanvasEngine{
		camera:       core.CanvasCamera{X: 0, Y: 0, Zoom: 1},
		strokes:      entries,
		nodeIndex:    make(map[string]int),
		strokeCounts: make(map[string]int),
		brushWidth:   12,
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		eng.eraseSegment(-500, -500, -450, -450)
	}
}

func TestCanvasEngine_GroupStackLayoutSingleOpsAndSmartEdit(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	img := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 24; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 220, G: 180, B: 60, A: 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	b64 := base64.StdEncoding.EncodeToString(buf.Bytes())

	var lastReqModel string
	var lastImgCount int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]string{
					{"id": "seedream-5.5"},
					{"id": "gpt-image-1"},
				},
			})
			return
		}
		if r.URL.Path == "/v1/images/edits" {
			if err := r.ParseMultipartForm(16 << 20); err == nil {
				lastReqModel = r.FormValue("model")
				files := r.MultipartForm.File["image[]"]
				if len(files) == 0 {
					files = r.MultipartForm.File["image"]
				}
				lastImgCount = len(files)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]string{{"b64_json": b64}},
		})
	}))
	defer srv.Close()

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CanvasUpgradeTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	if err := svc.SetAIImageSettings(core.AIImageSettings{
		BaseURL:     srv.URL + "/v1",
		APIKey:      "test-key",
		Model:       "seedream-5.5",
		Models:      []string{"seedream-5.5", "gpt-image-1"},
		DefaultSize: "1024x1024",
	}); err != nil {
		t.Fatalf("SetAIImageSettings: %v", err)
	}
	it1, err := svc.ImportFromBase64("a.png", b64)
	if err != nil {
		t.Fatalf("ImportFromBase64 1: %v", err)
	}
	img2 := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 24; x++ {
			img2.SetNRGBA(x, y, color.NRGBA{R: 60, G: 140, B: 230, A: 255})
		}
	}
	var buf2 bytes.Buffer
	_ = png.Encode(&buf2, img2)
	b64_2 := base64.StdEncoding.EncodeToString(buf2.Bytes())
	it2, err := svc.ImportFromBase64("b.png", b64_2)
	if err != nil {
		t.Fatalf("ImportFromBase64 2: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	var eng *CanvasEngine
	app := nsgotest.Start(t, nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		eng = NewCanvasEngine(cx, ws)
		cx.Cleanup(eng.Dispose)
		return nsgocore.View{TestID: "test-root"}
	}), nsgotest.Size(1280, 800))
	_ = app

	ws.CreateAndOpenCanvas("Upgrade Board")
	ws.MutateActiveCanvas(func(d *core.CanvasData) {
		d.Camera = core.CanvasCamera{X: 0, Y: 0, Zoom: 1}
		d.Nodes = []core.CanvasNode{
			{ID: "n1", Kind: core.CanvasNodeKindItem, ItemID: it1.ID, MediaType: "image", X: 100, Y: 100, W: 200, H: 200, ZOrder: 1, Status: core.CanvasNodeStatusDone},
			{ID: "n2", Kind: core.CanvasNodeKindItem, ItemID: it2.ID, MediaType: "image", X: 420, Y: 140, W: 200, H: 200, ZOrder: 2, Status: core.CanvasNodeStatusDone},
			{ID: "n3", Kind: core.CanvasNodeKindText, MediaType: "text", X: 800, Y: 100, W: 200, H: 180, ZOrder: 3, Status: core.CanvasNodeStatusDone},
		}
	}, true)
	eng.SyncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())

	eng.setSelectedIDs([]string{"n1", "n2"})
	gid := eng.GroupSelected("Ref Group")
	if gid == "" || !eng.SelectionHasGroup() {
		t.Fatalf("expected group created, gid=%q", gid)
	}
	eng.setSelectedIDs(nil)
	eng.HandleMouseDown(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 150, Y: 150}})
	eng.HandleMouseUp(nsgocore.MouseButtonEvent{Button: nsgocore.MouseButtonLeft, Position: nsgocore.Point{X: 150, Y: 150}})
	if len(eng.selectedIDs) != 2 {
		t.Fatalf("expected clicking grouped node to select both members, got %v", eng.selectedIDs)
	}

	eng.StackSelected()
	n1, _ := eng.NodeByID("n1")
	n2, _ := eng.NodeByID("n2")
	if n2.X-n1.X != 16 || n2.Y-n1.Y != 12 {
		t.Fatalf("expected stacked cascade offset (16,12), got n1=(%v,%v) n2=(%v,%v)", n1.X, n1.Y, n2.X, n2.Y)
	}

	eng.Arrange("columns")
	n1, _ = eng.NodeByID("n1")
	n2, _ = eng.NodeByID("n2")
	n3, _ := eng.NodeByID("n3")
	if n1.X != n2.X || n2.Y <= n1.Y || n3.X != 800 {
		t.Fatalf("expected columns layout only on selected nodes, got n1=%+v n2=%+v n3=%+v", n1, n2, n3)
	}

	eng.UngroupSelected()
	if eng.SelectionHasGroup() {
		t.Fatal("expected selection ungrouped")
	}

	tr := host.Translator()
	eng.setSelectedIDs([]string{"n1", "n2"})
	eng.AddSelectedAsAIRefs()
	eng.hud.AIModel.Set("gpt-image-1")
	eng.hud.AIPrompt.Set("merge two styles")
	eng.TriggerAIGenerate(tr, "")
	if lastReqModel != "gpt-image-1" || lastImgCount != 2 {
		t.Fatalf("expected multi-ref AI generate with gpt-image-1 and 2 images, got model=%s count=%d", lastReqModel, lastImgCount)
	}

	if !eng.TriggerSingleImageOperation(tr, "n1", core.AIImageOpUpscale, "") {
		t.Fatal("expected upscale operation to start")
	}
	if !eng.TriggerSingleImageOperation(tr, "n1", core.AIImageOpOutpaint, "16:9") {
		t.Fatal("expected outpaint operation to start")
	}
	if !eng.TriggerSingleImageOperation(tr, "n1", core.AIImageOpCutout, "") {
		t.Fatal("expected cutout operation to start")
	}

	eng.OpenDrawEditor("n1")
	if eng.hud.EditingDrawNodeID.Get() != "n1" {
		t.Fatal("expected draw editor to open for n1")
	}
	if !eng.TriggerAIEditFromModal(tr, "n1", "change marker 1 to sunflowers", "seedream-5.5", "1536x1536") {
		t.Fatal("expected TriggerAIEditFromModal to succeed")
	}
	if eng.hud.EditingDrawNodeID.Get() != "" {
		t.Fatal("expected draw editor to close after submitting smart edit")
	}
	if lastReqModel != "seedream-5.5" || lastImgCount != 1 {
		t.Fatalf("expected modal edit with seedream-5.5 and 1 image, got model=%s count=%d", lastReqModel, lastImgCount)
	}

	eng.SetAIRefs(nil)
	eng.setSelectedIDs(nil)
	nodeCountBefore := len(eng.nodes)
	eng.AddItemIDsAsAIRefs([]string{it1.ID, it2.ID})
	if len(eng.nodes) != nodeCountBefore {
		t.Fatalf("expected direct library refs not to add canvas nodes, before=%d after=%d", nodeCountBefore, len(eng.nodes))
	}
	if len(eng.EffectiveAIRefs()) != 2 {
		t.Fatalf("expected 2 direct library refs, got %+v", eng.EffectiveAIRefs())
	}
	eng.hud.AIPrompt.Set("direct library ref synthesis")
	eng.TriggerAIGenerate(tr, "")
	if lastImgCount != 2 {
		t.Fatalf("expected 2 direct library ref images sent to AI edit API, got %d", lastImgCount)
	}
}

func TestCanvasFluidEdgeShaderFlowRuleAndGPUReadback(t *testing.T) {
	if canvasFluidEdgeShaderModule() == nil {
		t.Fatal("canvasFluidEdgeWGSL failed to compile")
	}
	if shouldCanvasEdgeFlow("a", "b", nil) {
		t.Fatal("expected idle edge not to flow")
	}
	if !shouldCanvasEdgeFlow("a", "b", map[string]bool{"a": true}) {
		t.Fatal("expected single selected node edge to flow")
	}
	if !shouldCanvasEdgeFlow("a", "b", map[string]bool{"a": true, "b": true}) {
		t.Fatal("expected edge between selected nodes to flow")
	}
	if shouldCanvasEdgeFlow("b", "c", map[string]bool{"a": true, "b": true}) {
		t.Fatal("expected edge outside multi-selection not to flow")
	}

	var (
		edgeUB   *gpu.Buffer
		edgeVB   *gpu.Buffer
		edgeBG   *gpu.BindGroup
		edgePipe *gpu.Pipeline
		verts    []byte
	)
	verts = appendFluidCanvasEdge(
		verts, 40, 100, 360, 100,
		1.30, canvasEdgeFlowSelected, 0.1,
		0.13, 0.77, 0.37, 0.13, 0.77, 0.37,
		true,
	)

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		return gpu.View(cx, gpu.ViewProps{
			TestID: "canvas-fluid-edge-gpu",
			Style:  nsgocore.Style{Width: nsgocore.Pt(400), Height: nsgocore.Pt(200)},
			OnReady: func(dev *gpu.Device) {
				var err error
				edgeUB, err = dev.CreateBuffer(cx, gpu.BufferDesc{
					Label: "test-fluid-edge-u",
					Usage: gpu.UsageUniform | gpu.UsageCopyDst,
					Data:  make([]byte, 32),
				})
				if err != nil {
					t.Fatalf("CreateBuffer edgeUB: %v", err)
				}
				edgeVB, err = dev.CreateBuffer(cx, gpu.BufferDesc{
					Label: "test-fluid-edge-vb",
					Usage: gpu.UsageVertex | gpu.UsageCopyDst,
					Data:  verts,
				})
				if err != nil {
					t.Fatalf("CreateBuffer edgeVB: %v", err)
				}
				bgl, err := dev.CreateBindGroupLayout(cx, []gpu.BindGroupLayoutEntry{
					{Binding: 0, Visibility: gpu.StageVertex | gpu.StageFragment, Type: gpu.BindingUniform},
				})
				if err != nil {
					t.Fatalf("CreateBindGroupLayout: %v", err)
				}
				edgeBG, err = dev.CreateBindGroup(cx, bgl, []gpu.BindGroupEntry{{Binding: 0, Buffer: edgeUB}})
				if err != nil {
					t.Fatalf("CreateBindGroup: %v", err)
				}
				edgePipe, err = dev.CreatePipeline(cx, gpu.PipelineDesc{
					Label:    "test-fluid-edge-pipe",
					Vertex:   gpu.ShaderStage{Module: canvasFluidEdgeShaderModule(), EntryPoint: "vs_main"},
					Fragment: gpu.ShaderStage{Module: canvasFluidEdgeShaderModule(), EntryPoint: "fs_main"},
					Layouts:  []*gpu.BindGroupLayout{bgl},
					VertexBuffers: []gpu.VertexBufferLayout{{
						Stride:   gpuCanvasEdgeVertStride,
						StepMode: gpu.StepVertex,
						Attributes: []gpu.VertexAttribute{
							{Location: 0, Offset: 0, Format: gpu.VertexFloat32x4},
							{Location: 1, Offset: 16, Format: gpu.VertexFloat32x4},
							{Location: 2, Offset: 32, Format: gpu.VertexFloat32x4},
							{Location: 3, Offset: 48, Format: gpu.VertexFloat32x4},
						},
					}},
					Targets: []gpu.ColorTargetState{{
						Format: dev.SurfaceFormat(),
						Blend:  gpu.BlendAlpha(),
					}},
				})
				if err != nil {
					t.Fatalf("CreatePipeline: %v", err)
				}
			},
			OnFrame: func(frame *gpu.Frame) {
				if edgePipe == nil {
					return
				}
				var uBuf [32]byte
				packFloats(uBuf[:], 400, 200, 1, 0.35, 0.13, 0.77, 0.37, 1)
				frame.Device().WriteBuffer(edgeUB, 0, uBuf[:])
				pass := frame.BeginRenderPass(gpu.RenderPassDesc{})
				pass.ClearColor(nsgocore.RGB(0x16161A))
				pass.SetPipeline(edgePipe)
				pass.SetBindGroup(0, edgeBG)
				pass.SetVertexBuffer(0, edgeVB, 0)
				pass.Draw(uint32(len(verts)/gpuCanvasEdgeVertStride), 0)
				pass.End()
				frame.Submit()
			},
		})
	}, nsgotest.Size(400, 200), nsgotest.ManualFrames())

	app.Advance(16 * time.Millisecond)
	img, err := app.GPUReadPixels("id:canvas-fluid-edge-gpu")
	if err != nil {
		t.Fatalf("GPUReadPixels: %v", err)
	}
	foundPrimaryBase := false
	foundGradientPeak := false
	for x := 60; x <= 340; x += 2 {
		c := img.RGBAAt(x, 100)
		if c.A != 255 {
			continue
		}
		if c.G > 160 && c.R < 90 {
			foundPrimaryBase = true
		}
		if c.G > 200 && c.R > 120 {
			foundGradientPeak = true
		}
	}
	if !foundPrimaryBase {
		t.Fatal("expected primary-colored base pixels in GPU readback")
	}
	if !foundGradientPeak {
		t.Fatal("expected white gradient transition pixels in GPU readback")
	}
}

func TestCanvasPreviewDismissOnSingleEscapeAndBlocksCanvasShortcuts(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CanvasPreviewEscTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	imgPath := writeTestPNG(t, t.TempDir(), "sample.png", 120, 90, color.RGBA{R: 50, G: 120, B: 220, A: 255})
	imported, err := svc.ImportFiles([]string{imgPath})
	if err != nil || len(imported) != 1 {
		t.Fatalf("ImportFiles: len=%d err=%v", len(imported), err)
	}
	item := imported[0]

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 800))
	ws.RefreshAll()
	app.Press("id:rail-nav-canvases")
	app.Press("id:canvas-empty-create")
	app.Type("id:create-canvas-name", "Preview Escape Board")
	app.Press("id:create-canvas-submit")
	app.Find("id:canvas-stage")

	cur := ws.activeCanvas.Get()
	if cur == nil {
		t.Fatal("expected active canvas")
	}
	ws.AddItemsToCanvasAt(cur.ID, []string{item.ID}, 300, 240)
	cur = ws.activeCanvas.Get()
	if cur == nil || len(cur.Data.Nodes) != 1 {
		t.Fatalf("expected 1 added node, got %+v", cur)
	}
	nodeID := cur.Data.Nodes[0].ID

	eng := ws.activeCanvasEngine
	if eng == nil {
		t.Fatal("expected activeCanvasEngine to be mounted")
	}
	eng.SyncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())

	n, ok := eng.NodeByID(nodeID)
	if !ok {
		t.Fatalf("expected node %s to exist", nodeID)
	}
	sx, sy := eng.WorldToScreen(n.X+n.W*0.5, n.Y+n.H*0.5)
	eng.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: nsgocore.Points(sx), Y: nsgocore.Points(sy)},
		Clicks:   2,
	})
	app.Advance(16 * time.Millisecond)
	app.Find("id:preview-overlay")

	if !ws.previewOpen.GetUntracked() {
		t.Fatal("expected double-clicking canvas item node to open preview")
	}
	if eng.HandleKeyDown(nsgocore.KeyEvent{Key: "escape"}) {
		t.Fatal("expected CanvasEngine.HandleKeyDown to ignore Escape while preview is open")
	}
	if eng.HandleKeyDown(nsgocore.KeyEvent{Key: "space"}) {
		t.Fatal("expected CanvasEngine.HandleKeyDown to ignore Space while preview is open")
	}

	app.Key("Backspace")
	if _, stillExists := eng.NodeByID(nodeID); !stillExists {
		t.Fatal("expected Backspace while preview is open not to delete selected canvas node")
	}

	app.Key("Escape")
	if ws.previewOpen.GetUntracked() {
		t.Fatal("expected a single Escape press to close preview opened from canvas")
	}
	if len(eng.selectedIDs) != 1 || eng.selectedIDs[0] != nodeID {
		t.Fatalf("expected canvas node selection to remain intact after closing preview, got %v", eng.selectedIDs)
	}
}

func TestCanvasImageNodeDrawAndDualReferenceBadge(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CanvasImageDrawTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	imgPath := writeTestPNG(t, t.TempDir(), "base.png", 160, 120, color.RGBA{R: 40, G: 100, B: 210, A: 255})
	imported, err := svc.ImportFiles([]string{imgPath})
	if err != nil || len(imported) != 1 {
		t.Fatalf("ImportFiles: len=%d err=%v", len(imported), err)
	}
	item := imported[0]

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 800))
	ws.RefreshAll()
	app.Press("id:rail-nav-canvases")
	app.Press("id:canvas-empty-create")
	app.Type("id:create-canvas-name", "Image Draw Board")
	app.Press("id:create-canvas-submit")
	app.Find("id:canvas-stage")

	cur := ws.activeCanvas.Get()
	ws.AddItemsToCanvasAt(cur.ID, []string{item.ID}, 320, 240)
	cur = ws.activeCanvas.Get()
	nodeID := cur.Data.Nodes[0].ID

	eng := ws.activeCanvasEngine
	eng.SyncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())
	eng.setSelectedIDs([]string{nodeID})
	app.Advance(16 * time.Millisecond)

	app.Press("id:canvas-edit-node-btn")
	app.Find("id:canvas-draw-overlay")
	if eng.HUD().EditingDrawNodeID.GetUntracked() != nodeID {
		t.Fatalf("expected draw editor open for image node %s", nodeID)
	}

	eng.ReplaceNodeStrokes(nodeID, []core.CanvasStroke{
		{
			ID:           "st_img_1",
			Tool:         core.CanvasStrokeToolBrush,
			Color:        "#EF4444",
			Width:        6,
			Opacity:      1,
			TargetItemID: nodeID,
			Points:       []core.CanvasStrokePoint{{X: 0.2, Y: 0.2}, {X: 0.8, Y: 0.8}},
		},
	})
	app.Press("id:canvas-draw-done")
	if app.Exists("id:canvas-draw-overlay") {
		t.Fatal("expected draw editor to close after clicking Done")
	}

	eng.AddSelectedAsAIRefs()
	app.Advance(16 * time.Millisecond)
	refs := eng.buildAIReferencesFromCanvasRefs(eng.EffectiveAIRefs())
	if len(refs) != 1 || refs[0].ItemID != item.ID || len(refs[0].Strokes) != 1 {
		t.Fatalf("expected AI reference with both ItemID and drawn strokes, got %+v", refs)
	}
	app.Find("id:canvas-ref-annotated-" + nodeID)
}

func TestCanvasRendererPrefersOriginalImageWithThumbnailFallback(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CanvasOrigImgTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	imgPath := writeTestPNG(t, t.TempDir(), "highres.png", 640, 480, color.RGBA{R: 20, G: 180, B: 120, A: 255})
	imported, err := svc.ImportFiles([]string{imgPath})
	if err != nil || len(imported) != 1 {
		t.Fatalf("ImportFiles: len=%d err=%v", len(imported), err)
	}
	item := imported[0]

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	var renderer *CanvasRenderer
	_ = nsgotest.Start(t, nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		eng := NewCanvasEngine(cx, ws)
		cx.Cleanup(eng.Dispose)
		renderer = NewCanvasRenderer(cx, ws, eng, ui.ColorsOf(cx))
		return nsgocore.View{TestID: "canvas-orig-img-root"}
	}), nsgotest.Size(800, 600))
	ws.RefreshAll()

	paths := renderer.resolveItemImagePaths(item.ID)
	if paths.primary != item.FilePath {
		t.Fatalf("expected primary canvas image path to be original file %q, got %q", item.FilePath, paths.primary)
	}
	thumbPath := ws.ItemImagePathCached(item)
	if thumbPath != "" && thumbPath != item.FilePath && paths.fallback != thumbPath {
		t.Fatalf("expected fallback canvas image path to be thumbnail %q, got %q", thumbPath, paths.fallback)
	}
}

func TestCanvasNodeNamingSubjectAndMentionFlow(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CanvasMentionSubjectTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	p1 := writeTestPNG(t, t.TempDir(), "hero-origin.png", 120, 120, color.RGBA{R: 220, G: 80, B: 40, A: 255})
	p2 := writeTestPNG(t, t.TempDir(), "turn-front.png", 120, 120, color.RGBA{R: 40, G: 180, B: 80, A: 255})
	p3 := writeTestPNG(t, t.TempDir(), "turn-side.png", 120, 120, color.RGBA{R: 40, G: 80, B: 220, A: 255})
	imported, err := svc.ImportFiles([]string{p1, p2, p3})
	if err != nil || len(imported) != 3 {
		t.Fatalf("ImportFiles: len=%d err=%v", len(imported), err)
	}
	itHero, itFront, itSide := imported[0], imported[1], imported[2]

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 800))
	ws.RefreshAll()
	app.Press("id:rail-nav-canvases")
	app.Press("id:canvas-empty-create")
	app.Type("id:create-canvas-name", "Mention Board")
	app.Press("id:create-canvas-submit")
	app.Find("id:canvas-stage")

	cur := ws.activeCanvas.Get()
	ws.AddItemsToCanvasAt(cur.ID, []string{itHero.ID}, 260, 220)
	cur = ws.activeCanvas.Get()
	imgNodeID := cur.Data.Nodes[0].ID

	eng := ws.activeCanvasEngine
	eng.SyncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())
	app.Advance(16 * time.Millisecond)

	app.Find("id:canvas-node-label-" + imgNodeID)
	eng.SetNodeLabel(imgNodeID, "人物")
	if got := eng.NodeDisplayName(eng.Nodes()[0]); got != "人物" {
		t.Fatalf("expected canvas-local node name '人物', got %q", got)
	}
	libItem, err := svc.GetItem(itHero.ID)
	if err != nil || libItem.Name == "人物" {
		t.Fatalf("expected library item name to remain unchanged, got %+v err=%v", libItem, err)
	}

	app.Press("id:canvas-dock-add-subject")
	app.Advance(16 * time.Millisecond)
	var subNode core.CanvasNode
	for _, n := range eng.Nodes() {
		if n.Kind == core.CanvasNodeKindSubject {
			subNode = n
			break
		}
	}
	if subNode.ID == "" {
		t.Fatal("expected Subject node to be created from dock")
	}
	app.Find("id:canvas-subject-card-" + subNode.ID)
	eng.SetNodeLabel(subNode.ID, "机甲少女")
	eng.UpdateNodeText(subNode.ID, "三视图设定")
	eng.AddItemsToSubject(subNode.ID, []string{itFront.ID, itSide.ID})
	app.Advance(16 * time.Millisecond)
	app.Find("id:canvas-subject-item-" + subNode.ID + "-" + itFront.ID)
	app.Find("id:canvas-subject-item-" + subNode.ID + "-" + itSide.ID)

	app.Press("id:canvas-ai-toggle")
	eng.HUD().AIPrompt.Set("画一个 @")
	app.Advance(16 * time.Millisecond)
	app.Find("id:canvas-mention-popup")
	app.Find("id:canvas-mention-item-" + imgNodeID)
	app.Find("id:canvas-mention-item-" + subNode.ID)

	app.Press("id:canvas-mention-item-" + subNode.ID)
	app.Advance(16 * time.Millisecond)
	if got := eng.HUD().AIPrompt.GetUntracked(); got != "画一个 @机甲少女 " {
		t.Fatalf("expected prompt updated with mention, got %q", got)
	}

	mentioned := eng.ResolvePromptMentionNodes("让 @机甲少女 和 @人物 合影")
	if len(mentioned) != 2 || mentioned[0].ID != subNode.ID || mentioned[1].ID != imgNodeID {
		t.Fatalf("unexpected resolved mention order: %+v", mentioned)
	}

	aiRefs := eng.buildAIReferences([]string{subNode.ID, imgNodeID})
	if len(aiRefs) != 2 {
		t.Fatalf("expected 2 AI refs, got %d", len(aiRefs))
	}
	if aiRefs[0].Name != "机甲少女" || aiRefs[0].Description != "三视图设定" || len(aiRefs[0].ItemIDs) != 2 {
		t.Fatalf("unexpected subject AI ref: %+v", aiRefs[0])
	}
	if aiRefs[1].Name != "人物" || aiRefs[1].ItemID != itHero.ID {
		t.Fatalf("unexpected named image AI ref: %+v", aiRefs[1])
	}
}

func TestCanvasFloatingPanelsAndInspectorSelectionSync(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CanvasInspectorSyncTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	pA := writeTestPNG(t, t.TempDir(), "alpha.png", 120, 100, color.RGBA{R: 200, G: 60, B: 60, A: 255})
	pB := writeTestPNG(t, t.TempDir(), "beta.png", 100, 120, color.RGBA{R: 60, G: 120, B: 220, A: 255})
	imported, err := svc.ImportFiles([]string{pA, pB})
	if err != nil || len(imported) != 2 {
		t.Fatalf("ImportFiles: len=%d err=%v", len(imported), err)
	}
	itA, itB := imported[0], imported[1]

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 800))
	ws.RefreshAll()

	ws.SelectItem(itA.ID, false)
	if active := ws.activeItem.Get(); active == nil || active.ID != itA.ID {
		t.Fatalf("expected gallery activeItem to be %s, got %+v", itA.ID, active)
	}

	app.Press("id:rail-nav-canvases")
	app.Advance(16 * time.Millisecond)
	if active := ws.activeItem.Get(); active != nil {
		t.Fatalf("expected activeItem cleared when switching to canvases, got %+v", active)
	}

	app.Press("id:canvas-empty-create")
	app.Type("id:create-canvas-name", "Inspector Sync Board")
	app.Press("id:create-canvas-submit")
	app.Find("id:canvas-stage")

	stageW := app.Find("id:workspace-stage").Bounds().Size.Width
	contentW := app.Find("id:workspace-content").Bounds().Size.Width
	if contentW < stageW-2 {
		t.Fatalf("expected canvas workspace-content to span full stage under floating panels, content=%v stage=%v", contentW, stageW)
	}

	cur := ws.activeCanvas.Get()
	ws.AddItemsToCanvasAt(cur.ID, []string{itA.ID}, 220, 200)
	ws.AddItemsToCanvasAt(cur.ID, []string{itB.ID}, 520, 200)
	cur = ws.activeCanvas.Get()
	nodeA, nodeB := cur.Data.Nodes[0].ID, cur.Data.Nodes[1].ID

	eng := ws.activeCanvasEngine
	eng.SyncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())

	eng.setSelectedIDs([]string{nodeA})
	app.Advance(16 * time.Millisecond)
	if active := ws.activeItem.Get(); active == nil || active.ID != itA.ID {
		t.Fatalf("expected inspector activeItem to switch to %s, got %+v", itA.ID, active)
	}

	eng.setSelectedIDs([]string{nodeB})
	app.Advance(16 * time.Millisecond)
	if active := ws.activeItem.Get(); active == nil || active.ID != itB.ID {
		t.Fatalf("expected inspector activeItem to switch to %s, got %+v", itB.ID, active)
	}

	eng.setSelectedIDs(nil)
	app.Advance(16 * time.Millisecond)
	if active := ws.activeItem.Get(); active != nil {
		t.Fatalf("expected inspector activeItem cleared when canvas selection cleared, got %+v", active)
	}
}

func TestCanvasAndGalleryCollageFlow(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CollageUITest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	pA := writeTestPNG(t, t.TempDir(), "left.png", 160, 120, color.RGBA{R: 220, G: 50, B: 50, A: 255})
	pB := writeTestPNG(t, t.TempDir(), "right.png", 120, 160, color.RGBA{R: 50, G: 110, B: 230, A: 255})
	imported, err := svc.ImportFiles([]string{pA, pB})
	if err != nil || len(imported) != 2 {
		t.Fatalf("ImportFiles: len=%d err=%v", len(imported), err)
	}
	itA, itB := imported[0], imported[1]

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 800))
	ws.RefreshAll()

	ws.setSelectedIDs([]string{itA.ID, itB.ID})
	app.Advance(16 * time.Millisecond)
	app.Find("id:inspector-multi-collage")
	app.Press("id:inspector-multi-collage-horizontal")
	app.Advance(16 * time.Millisecond)

	galleryItems, err := svc.GetItems("", "newest")
	if err != nil || len(galleryItems) != 3 {
		t.Fatalf("expected 3 library items after gallery collage, got %d (err=%v)", len(galleryItems), err)
	}
	activeGallery := ws.activeItem.Get()
	if activeGallery == nil || activeGallery.ID == itA.ID || activeGallery.ID == itB.ID {
		t.Fatalf("expected newly created gallery collage item selected, got %+v", activeGallery)
	}

	app.Press("id:rail-nav-canvases")
	app.Press("id:canvas-empty-create")
	app.Type("id:create-canvas-name", "Collage Board")
	app.Press("id:create-canvas-submit")
	app.Find("id:canvas-stage")

	cur := ws.activeCanvas.Get()
	ws.AddItemsToCanvasAt(cur.ID, []string{itA.ID}, 120, 140)
	ws.AddItemsToCanvasAt(cur.ID, []string{itB.ID}, 460, 140)
	cur = ws.activeCanvas.Get()
	nodeA, nodeB := cur.Data.Nodes[0].ID, cur.Data.Nodes[1].ID

	eng := ws.activeCanvasEngine
	eng.SyncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())
	eng.setSelectedIDs([]string{nodeA, nodeB})
	app.Advance(16 * time.Millisecond)

	app.Press("id:canvas-sel-collage-btn")
	app.Press("id:canvas-sel-collage-board")
	app.Advance(16 * time.Millisecond)

	if len(eng.nodes) != 3 {
		t.Fatalf("expected 3 canvas nodes after board collage, got %d", len(eng.nodes))
	}
	if len(eng.selectedIDs) != 1 || eng.selectedIDs[0] == nodeA || eng.selectedIDs[0] == nodeB {
		t.Fatalf("expected newly created collage node selected, got %v", eng.selectedIDs)
	}
	afterItems, err := svc.GetItems("", "newest")
	if err != nil || len(afterItems) != 4 {
		t.Fatalf("expected 4 library items after canvas collage, got %d (err=%v)", len(afterItems), err)
	}
}
