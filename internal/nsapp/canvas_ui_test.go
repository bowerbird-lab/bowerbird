package nsapp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"

	"bowerbird/core"

	"github.com/nsgo-dev/nsgo/nsgotest"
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
	app.Press("id:canvas-tool-brush")
	app.Find("id:canvas-brush-subbar")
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
