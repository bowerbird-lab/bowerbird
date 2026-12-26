package nsapp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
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
		Prompt:    "test prompt",
		Size:      "1024x1024",
		RefItemID: it.ID,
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

func TestCanvasController_GesturesSelectionDragResizeBrushAndEraser(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CanvasInteractionTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	var ctrl *canvasController
	app := nsgotest.Start(t, nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		ctrl = newCanvasController(cx, ws)
		cx.Cleanup(ctrl.Dispose)
		return nsgocore.View{TestID: "test-root"}
	}), nsgotest.Size(1000, 700))
	_ = app

	ws.CreateAndOpenCanvas("Interaction Board")
	ws.MutateActiveCanvas(func(d *core.CanvasData) {
		d.Camera = core.CanvasCamera{X: 0, Y: 0, Zoom: 1}
		d.Nodes = []core.CanvasNode{
			{ID: "n1", Kind: core.CanvasNodeKindItem, X: 100, Y: 100, W: 200, H: 100, ZOrder: 1},
			{ID: "n2", Kind: core.CanvasNodeKindItem, X: 400, Y: 100, W: 160, H: 120, ZOrder: 2},
		}
	}, true)
	ctrl.syncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())

	ctrl.HandleWheel(nsgocore.WheelEvent{
		Position: nsgocore.Point{X: 500, Y: 350},
		Delta:    nsgocore.Point{X: 40, Y: -25},
		Touchpad: true,
	})
	cam := ctrl.cameraSig.GetUntracked()
	if cam.X != -40 || cam.Y != 25 {
		t.Fatalf("expected natural trackpad pan cam=(-40,25), got (%v,%v)", cam.X, cam.Y)
	}

	ctrl.cameraSig.Set(core.CanvasCamera{X: 0, Y: 0, Zoom: 1})
	ctrl.HandlePinch(nsgocore.GestureEvent{
		Phase:    nsgocore.GestureBegan,
		Position: nsgocore.Point{X: 200, Y: 150},
		Value:    1.0,
	})
	ctrl.HandlePinch(nsgocore.GestureEvent{
		Phase:    nsgocore.GestureChanged,
		Position: nsgocore.Point{X: 200, Y: 150},
		Value:    2.0,
	})
	ctrl.HandlePinch(nsgocore.GestureEvent{
		Phase:    nsgocore.GestureEnded,
		Position: nsgocore.Point{X: 200, Y: 150},
		Value:    2.0,
	})
	cam = ctrl.cameraSig.GetUntracked()
	if math.Abs(cam.Zoom-2.0) > 1e-4 || math.Abs(cam.X-100) > 1e-4 || math.Abs(cam.Y-75) > 1e-4 {
		t.Fatalf("expected pinch zoom 2x around (200,150) => cam(100,75,2), got %+v", cam)
	}

	ctrl.cameraSig.Set(core.CanvasCamera{X: 0, Y: 0, Zoom: 1})

	ctrl.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 150, Y: 150},
		Clicks:   1,
	})
	ctrl.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: 210, Y: 180},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	ctrl.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: 350, Y: 300},
		PressedButton: nsgocore.MouseButtonNone,
	})
	if ctrl.mode != canvasModeIdle {
		t.Fatalf("expected drag to finish when mouse button is no longer held, mode=%v", ctrl.mode)
	}
	n1, _, ok := findCanvasNode(ctrl.nodesSig.GetUntracked(), "n1")
	if !ok || n1.X != 160 || n1.Y != 130 {
		t.Fatalf("expected n1 to stop at (160,130) after button release, got (%v,%v)", n1.X, n1.Y)
	}

	ctrl.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 360, Y: 230},
		Clicks:   1,
	})
	if ctrl.mode != canvasModeResizeNode || ctrl.resizeHandle != resizeHandleSE {
		t.Fatalf("expected SE resize handle hit, mode=%v handle=%v", ctrl.mode, ctrl.resizeHandle)
	}
	ctrl.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: 460, Y: 280},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	ctrl.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 460, Y: 280},
		Clicks:   1,
	})
	n1, _, _ = findCanvasNode(ctrl.nodesSig.GetUntracked(), "n1")
	if n1.W != 300 || n1.H != 150 {
		t.Fatalf("expected resized n1=(300x150), got (%vx%v)", n1.W, n1.H)
	}

	ctrl.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 10, Y: 10},
		Clicks:   1,
	})
	ctrl.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: 600, Y: 300},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	ctrl.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 600, Y: 300},
		Clicks:   1,
	})
	if got := ctrl.selectedIDs.GetUntracked(); len(got) != 2 {
		t.Fatalf("expected marquee to select 2 nodes, got %v", got)
	}

	ctrl.SetTool(canvasToolBrush)
	ctrl.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 50, Y: 400},
		Clicks:   1,
	})
	ctrl.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: 250, Y: 400},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	ctrl.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 250, Y: 400},
		Clicks:   1,
	})
	if len(ctrl.strokes) != 1 || len(ctrl.strokes[0].Points) < 2 {
		t.Fatalf("expected 1 committed brush stroke, got %d", len(ctrl.strokes))
	}

	ctrl.SetTool(canvasToolEraser)
	ctrl.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 150, Y: 340},
		Clicks:   1,
	})
	ctrl.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: 150, Y: 460},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	ctrl.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 150, Y: 460},
		Clicks:   1,
	})
	if len(ctrl.strokes) != 0 {
		t.Fatalf("expected fast vertical swipe eraser to erase horizontal stroke, remaining=%d", len(ctrl.strokes))
	}

	ctrl.Undo()
	if len(ctrl.strokes) != 1 {
		t.Fatalf("expected undo to restore erased stroke, got %d", len(ctrl.strokes))
	}

	ctrl.SetTool(canvasToolBrush)
	ctrl.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 60, Y: 500},
		Clicks:   1,
	})
	ctrl.SetTool(canvasToolSelect)
	if ctrl.tool.GetUntracked() != canvasToolSelect || ctrl.mode != canvasModeIdle {
		t.Fatalf("expected SetTool mid-drag to switch cleanly, tool=%s mode=%v", ctrl.tool.GetUntracked(), ctrl.mode)
	}
}

func TestCanvasGPU_RenderingStylusPressureAndStrokeSmoothing(t *testing.T) {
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
		t.Fatalf("expected grid + card + stroke GPU draw calls (>=3), got %d", totalDraws)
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

	var vtx []byte
	tessellateScreenStroke(&vtx, sub, 6.0, 1, 0, 0, 1)
	if len(vtx) == 0 || len(vtx)%gpuStrokeVertexStride != 0 {
		t.Fatalf("expected aligned GPU ribbon vertices, got %d bytes", len(vtx))
	}

	recordStylusSample(0, false, false)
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

	var ctrl *canvasController
	app := nsgotest.Start(t, nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		ctrl = newCanvasController(cx, ws)
		cx.Cleanup(ctrl.Dispose)
		return nsgocore.View{TestID: "chain-test-root"}
	}), nsgotest.Size(1200, 800))
	_ = app

	ws.CreateAndOpenCanvas("Story Chain")
	ctrl.syncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())

	txtNode := ctrl.AddTextNode("Text", "Prompt for scene 1", "")
	ctrl.UpdateNodeText(txtNode.ID, "Golden sunflowers in Van Gogh style")

	ws.MutateActiveCanvas(func(d *core.CanvasData) {
		d.Nodes = append(d.Nodes,
			core.CanvasNode{ID: "img1", Kind: core.CanvasNodeKindItem, MediaType: "image", Label: "sunflowers.jpg", X: 420, Y: 180, W: 200, H: 200, ZOrder: 2},
			core.CanvasNode{ID: "vid1", Kind: core.CanvasNodeKindItem, MediaType: "video", Label: "cut.mp4", X: 760, Y: 180, W: 220, H: 160, ZOrder: 3},
		)
	}, true)
	ctrl.syncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())

	txt, _, ok := findCanvasNode(ctrl.nodesSig.GetUntracked(), txtNode.ID)
	if !ok {
		t.Fatalf("text node missing")
	}
	ctrl.selectedIDs.Set([]string{txt.ID})
	rx, ry := ctrl.nodePortScreenPos(txt, portSideRight)
	ctrl.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: nsgocore.Points(rx), Y: nsgocore.Points(ry)},
		Clicks:   1,
	})
	if ctrl.mode != canvasModeLink {
		t.Fatalf("expected port drag to enter canvasModeLink, got %v", ctrl.mode)
	}
	ctrl.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: 500, Y: 260},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	ctrl.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 500, Y: 260},
		Clicks:   1,
	})
	if !ctrl.AddEdge("img1", "vid1") {
		t.Fatalf("expected img1 -> vid1 edge creation to succeed")
	}

	edges := ctrl.edgesSig.GetUntracked()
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

	ctrl.RemoveEdge(edges[1].ID)
	if len(ctrl.edgesSig.GetUntracked()) != 1 {
		t.Fatalf("expected 1 edge after removing edge, got %d", len(ctrl.edgesSig.GetUntracked()))
	}
	ctrl.Undo()
	if len(ctrl.edgesSig.GetUntracked()) != 2 {
		t.Fatalf("expected undo to restore removed edge, got %d", len(ctrl.edgesSig.GetUntracked()))
	}
}

func TestCanvasWhiteboard_SketchEraseSmartTargetAndComposite(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	t.Setenv("BOWERBIRD_API_PORT", "0")

	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CanvasBoardTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	var ctrl *canvasController
	app := nsgotest.Start(t, nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		ctrl = newCanvasController(cx, ws)
		cx.Cleanup(ctrl.Dispose)
		return nsgocore.View{TestID: "board-test-root"}
	}), nsgotest.Size(1200, 800))
	_ = app

	ws.CreateAndOpenCanvas("Character Sketch")
	ctrl.syncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())

	ctrl.selectedIDs.Set(nil)
	ctrl.SetTool(canvasToolBrush)
	if ctrl.brushTarget.GetUntracked() != brushTargetCanvas {
		t.Fatalf("expected freehand canvas target when nothing selected, got %s", ctrl.brushTarget.GetUntracked())
	}

	board := ctrl.AddBoardNode("Board", "")
	if board.Kind != core.CanvasNodeKindBoard || board.W != 480 || board.H != 480 {
		t.Fatalf("unexpected board node: %+v", board)
	}

	ctrl.SetTool(canvasToolBrush)
	if ctrl.brushTarget.GetUntracked() != brushTargetCanvas {
		t.Fatalf("expected freehand canvas brush target by default, got %s", ctrl.brushTarget.GetUntracked())
	}

	cx, cy := ctrl.worldToScreen(board.X+120, board.Y+120)
	ex, ey := ctrl.worldToScreen(board.X+300, board.Y+280)
	ctrl.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: nsgocore.Points(cx), Y: nsgocore.Points(cy)},
		Clicks:   1,
	})
	ctrl.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: nsgocore.Points(ex), Y: nsgocore.Points(ey)},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	ctrl.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: nsgocore.Points(ex), Y: nsgocore.Points(ey)},
		Clicks:   1,
	})

	boardStrokes := nodeStrokes(ctrl.strokes, board.ID)
	if len(boardStrokes) != 1 {
		t.Fatalf("expected 1 stroke bound to whiteboard, got %d", len(boardStrokes))
	}

	pngBytes, err := core.CompositeWhiteboardImage(board.W, board.H, boardStrokes)
	if err != nil || len(pngBytes) < 100 {
		t.Fatalf("CompositeWhiteboardImage failed: err=%v len=%d", err, len(pngBytes))
	}

	ctrl.SetTool(canvasToolEraser)
	mx, my := ctrl.worldToScreen(board.X+210, board.Y+200)
	ctrl.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: nsgocore.Points(mx - 40), Y: nsgocore.Points(my + 40)},
		Clicks:   1,
	})
	ctrl.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: nsgocore.Points(mx + 40), Y: nsgocore.Points(my - 40)},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	ctrl.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: nsgocore.Points(mx + 40), Y: nsgocore.Points(my - 40)},
		Clicks:   1,
	})
	if len(nodeStrokes(ctrl.strokes, board.ID)) != 0 {
		t.Fatalf("expected eraser to remove whiteboard stroke")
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

	var ctrl *canvasController
	app := nsgotest.Start(t, nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		ctrl = newCanvasController(cx, ws)
		cx.Cleanup(ctrl.Dispose)
		return nsgocore.View{TestID: "prefs-test-root"}
	}), nsgotest.Size(1200, 800))
	_ = app

	ws.CreateAndOpenCanvas("Board A")
	ctrl.syncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())
	canvasAID := ws.activeCanvas.Get().ID

	ctrl.SetTool(canvasToolBrush)
	ctrl.SetBrushColor("#3B82F6")
	ctrl.SetBrushWidth(16)
	ws.FlushCanvasSave()

	ws.CreateAndOpenCanvas("Board B")
	ctrl.syncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())
	if ctrl.tool.GetUntracked() != canvasToolSelect || ctrl.brushColor.GetUntracked() != defaultBrushColor || ctrl.brushWidth.GetUntracked() != defaultBrushWidth {
		t.Fatalf("expected new canvas to use default tool state, got tool=%s color=%s width=%v",
			ctrl.tool.GetUntracked(), ctrl.brushColor.GetUntracked(), ctrl.brushWidth.GetUntracked())
	}

	ws.OpenCanvas(canvasAID)
	ctrl.syncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())
	if ctrl.tool.GetUntracked() != canvasToolBrush || ctrl.brushColor.GetUntracked() != "#3B82F6" || ctrl.brushWidth.GetUntracked() != 16 {
		t.Fatalf("expected reopened Board A to restore tool state, got tool=%s color=%s width=%v",
			ctrl.tool.GetUntracked(), ctrl.brushColor.GetUntracked(), ctrl.brushWidth.GetUntracked())
	}

	ctrl.SetTool(canvasToolEraser)
	ctrl.SetBrushWidth(28)
	ws.FlushCanvasSave()
	ws.CreateAndOpenCanvas("Board C")
	ctrl.syncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())
	ws.OpenCanvas(canvasAID)
	ctrl.syncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())
	if ctrl.tool.GetUntracked() != canvasToolEraser || ctrl.brushWidth.GetUntracked() != 28 {
		t.Fatalf("expected updated Board A tool state to persist, got tool=%s width=%v",
			ctrl.tool.GetUntracked(), ctrl.brushWidth.GetUntracked())
	}

	ctrl.SetTool(canvasToolSelect)
	txt := ctrl.AddTextNode("Text", "Body content", "")
	if ctrl.editingTextNodeID.GetUntracked() != txt.ID {
		t.Fatalf("expected newly added text node to enter edit mode")
	}
	ctrl.HandleKeyDown(nsgocore.KeyEvent{Key: "escape"})
	if ctrl.editingTextNodeID.GetUntracked() != "" {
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

	var ctrl *canvasController
	var modalSt *drawModalState
	app := nsgotest.Start(t, nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		ctrl = newCanvasController(cx, ws)
		cx.Cleanup(ctrl.Dispose)
		return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
			if id := ctrl.editingDrawNodeID.Get(); id != "" {
				modalSt = newDrawModalState(cx, ws, ctrl, id)
			}
			return nsgocore.View{TestID: "draw-modal-test-root"}
		})
	}), nsgotest.Size(1200, 800))
	_ = app

	ws.CreateAndOpenCanvas("Focused Draw")
	ctrl.syncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())
	board := ctrl.AddBoardNode("Board", "")
	ctrl.OpenDrawEditor(board.ID)
	if modalSt == nil {
		t.Fatalf("expected draw modal state to initialize")
	}
	modalSt.HandleLayout(nsgocore.Bounds{Size: nsgocore.Size{Width: 1200, Height: 800}})
	nx, ny, nw, nh := modalSt.nodeRectOnScreen(board)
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
	if len(nodeStrokes(ctrl.strokes, board.ID)) != 1 {
		t.Fatalf("expected draw modal stroke to sync back to canvas board node")
	}
	modalSt.Undo()
	if len(nodeStrokes(ctrl.strokes, board.ID)) != 0 {
		t.Fatalf("expected draw modal undo to clear synced stroke")
	}
	modalSt.Redo()
	if len(nodeStrokes(ctrl.strokes, board.ID)) != 1 {
		t.Fatalf("expected draw modal redo to restore synced stroke")
	}
	ctrl.CloseDrawEditor()
	if ctrl.editingDrawNodeID.GetUntracked() != "" {
		t.Fatalf("expected draw editor to close")
	}

	ctrl.SetTool(canvasToolSelect)
	recordStylusSample(0.6, true, false)
	defer recordStylusSample(0, false, false)
	ctrl.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 80, Y: 80},
		Clicks:   1,
	})
	ctrl.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: 180, Y: 120},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	ctrl.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 180, Y: 120},
		Clicks:   1,
	})
	if len(ctrl.strokes) < 2 {
		t.Fatalf("expected stylus pen in select tool to draw directly, strokes=%d", len(ctrl.strokes))
	}

	recordStylusSample(0.7, true, true)
	ctrl.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 80, Y: 60},
		Clicks:   1,
	})
	ctrl.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: 120, Y: 140},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	ctrl.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: 120, Y: 140},
		Clicks:   1,
	})
	if len(ctrl.strokes) != 1 {
		t.Fatalf("expected stylus eraser tip in select tool to erase directly, strokes=%d", len(ctrl.strokes))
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

	var ctrl *canvasController
	var nodeID string
	app := nsgotest.Start(t, nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		ctrl = newCanvasController(cx, ws)
		cx.Cleanup(ctrl.Dispose)
		colors := ui.ColorsOf(cx)
		item := func() core.CanvasNode {
			n, _, _ := findCanvasNode(ctrl.nodesSig.Get(), nodeID)
			return n
		}
		key := canvasNodeContentKey{id: "txt_skel", kind: core.CanvasNodeKindText, label: "Text 1"}
		nodeID = key.id
		ctrl.nodesSig.Set([]core.CanvasNode{{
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
		return renderCanvasOverlayNodeInner(cx, ctrl, tr, colors, key, item)
	}), nsgotest.Size(400, 400))

	app.Find("id:canvas-text-preview-txt_skel")
	if app.Exists("id:canvas-text-skeleton-txt_skel") {
		t.Fatalf("expected normal zoom to show preview, not skeleton")
	}

	ctrl.cameraSig.Set(core.CanvasCamera{Zoom: 0.3})
	app.Advance(16 * time.Millisecond)
	app.Find("id:canvas-text-skeleton-txt_skel")
	if app.Exists("id:canvas-text-preview-txt_skel") {
		t.Fatalf("expected zoomed-out text node to render skeleton instead of preview")
	}

	ctrl.nodesSig.Set([]core.CanvasNode{{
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

	ctrl.editingTextNodeID.Set("txt_skel")
	app.Advance(16 * time.Millisecond)
	app.Find("id:canvas-text-input-txt_skel")
	if app.Exists("id:canvas-text-skeleton-txt_skel") {
		t.Fatalf("expected active edit mode to bypass skeleton")
	}

	ctrl.editingTextNodeID.Set("")
	app.Advance(16 * time.Millisecond)
	app.Find("id:canvas-text-skeleton-txt_skel")

	ctrl.cameraSig.Set(core.CanvasCamera{Zoom: 0.5})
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

	var ctrl *canvasController
	app := nsgotest.Start(t, nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		ctrl = newCanvasController(cx, ws)
		cx.Cleanup(ctrl.Dispose)
		return nsgocore.View{TestID: "link-menu-test-root"}
	}), nsgotest.Size(1200, 800))
	_ = app

	ws.CreateAndOpenCanvas("Link Menu Board")
	ctrl.syncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())

	src := ctrl.AddTextNode("Text", "Source", "")
	ctrl.editingTextNodeID.Set("")
	ctrl.selectedIDs.Set([]string{src.ID})

	rx, ry := ctrl.nodePortScreenPos(src, portSideRight)
	ctrl.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: nsgocore.Points(rx), Y: nsgocore.Points(ry)},
		Clicks:   1,
	})
	ctrl.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: nsgocore.Points(rx + 180), Y: nsgocore.Points(ry + 40)},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	ctrl.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: nsgocore.Points(rx + 180), Y: nsgocore.Points(ry + 40)},
		Clicks:   1,
	})

	pm := ctrl.pendingLinkMenu.GetUntracked()
	if pm == nil || pm.FromNodeID != src.ID || pm.FromSide != portSideRight {
		t.Fatalf("expected pendingLinkMenu from right port, got %+v", pm)
	}

	added := ctrl.AddTextNodeAt("Text", "Next", pm.FromNodeID, pm.FromSide, pm.WorldX, pm.WorldY)
	if ctrl.pendingLinkMenu.GetUntracked() != nil {
		t.Fatalf("expected pendingLinkMenu to clear after creating node")
	}
	edges := ctrl.edgesSig.GetUntracked()
	if len(edges) != 1 || edges[0].FromNodeID != src.ID || edges[0].ToNodeID != added.ID {
		t.Fatalf("expected edge %s -> %s, got %+v", src.ID, added.ID, edges)
	}

	ctrl.selectedIDs.Set([]string{src.ID})
	lx, ly := ctrl.nodePortScreenPos(src, portSideLeft)
	ctrl.HandleMouseDown(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: nsgocore.Points(lx), Y: nsgocore.Points(ly)},
		Clicks:   1,
	})
	ctrl.HandleMouseMove(nsgocore.MouseEvent{
		Position:      nsgocore.Point{X: nsgocore.Points(lx - 140), Y: nsgocore.Points(ly)},
		PressedButton: nsgocore.MouseButtonLeft,
	})
	ctrl.HandleMouseUp(nsgocore.MouseButtonEvent{
		Button:   nsgocore.MouseButtonLeft,
		Position: nsgocore.Point{X: nsgocore.Points(lx - 140), Y: nsgocore.Points(ly)},
		Clicks:   1,
	})
	pm = ctrl.pendingLinkMenu.GetUntracked()
	if pm == nil || pm.FromNodeID != src.ID || pm.FromSide != portSideLeft {
		t.Fatalf("expected pendingLinkMenu from left port, got %+v", pm)
	}
	board := ctrl.AddBoardNodeAt("Board", pm.FromNodeID, pm.FromSide, pm.WorldX, pm.WorldY)
	edges = ctrl.edgesSig.GetUntracked()
	if len(edges) != 2 || edges[1].FromNodeID != board.ID || edges[1].ToNodeID != src.ID {
		t.Fatalf("expected edge %s -> %s, got %+v", board.ID, src.ID, edges)
	}

	ctrl.pendingLinkMenu.Set(&canvasPendingLinkMenu{FromNodeID: src.ID, FromSide: portSideRight})
	ctrl.HandleKeyDown(nsgocore.KeyEvent{Key: "escape"})
	if ctrl.pendingLinkMenu.GetUntracked() != nil {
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

	var ctrl *canvasController
	app := nsgotest.Start(t, nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		ctrl = newCanvasController(cx, ws)
		cx.Cleanup(ctrl.Dispose)
		return nsgocore.View{TestID: "resize-policy-test-root"}
	}), nsgotest.Size(1200, 800))
	_ = app

	ws.CreateAndOpenCanvas("Resize Policy")
	ctrl.syncFromActiveCanvas(ws.activeCanvas.Get(), ws.canvasRev.Get())

	ctrl.nodesSig.Set([]core.CanvasNode{
		{ID: "txt1", Kind: core.CanvasNodeKindText, MediaType: "text", X: 100, Y: 100, W: 200, H: 200},
		{ID: "brd1", Kind: core.CanvasNodeKindBoard, MediaType: "board", X: 400, Y: 100, W: 200, H: 200},
		{ID: "img1", Kind: core.CanvasNodeKindItem, MediaType: "image", X: 700, Y: 100, W: 300, H: 200},
	})
	ctrl.cameraSig.Set(core.CanvasCamera{Zoom: 1})

	dragSE := func(nodeID string, dx, dy float64) core.CanvasNode {
		ctrl.selectedIDs.Set([]string{nodeID})
		n, _, ok := findCanvasNode(ctrl.nodesSig.GetUntracked(), nodeID)
		if !ok {
			t.Fatalf("node %s missing", nodeID)
		}
		sx, sy := ctrl.worldToScreen(n.X+n.W, n.Y+n.H)
		ctrl.HandleMouseDown(nsgocore.MouseButtonEvent{
			Button:   nsgocore.MouseButtonLeft,
			Position: nsgocore.Point{X: nsgocore.Points(sx), Y: nsgocore.Points(sy)},
			Clicks:   1,
		})
		ctrl.HandleMouseMove(nsgocore.MouseEvent{
			Position:      nsgocore.Point{X: nsgocore.Points(sx + dx), Y: nsgocore.Points(sy + dy)},
			PressedButton: nsgocore.MouseButtonLeft,
		})
		ctrl.HandleMouseUp(nsgocore.MouseButtonEvent{
			Button:   nsgocore.MouseButtonLeft,
			Position: nsgocore.Point{X: nsgocore.Points(sx + dx), Y: nsgocore.Points(sy + dy)},
			Clicks:   1,
		})
		updated, _, _ := findCanvasNode(ctrl.nodesSig.GetUntracked(), nodeID)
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
	ctrl.selectedIDs.Set([]string{"img1"})
	sx, sy := ctrl.worldToScreen(img.X+img.W, img.Y+img.H)
	if _, h := ctrl.hitTestResizeHandle(sx, sy); h != resizeHandleNone {
		t.Fatalf("expected no resize handle on image node, got %v", h)
	}
}
