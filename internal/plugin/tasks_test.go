package plugin

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"bowerbird/core"
)

type gatedAIBridge struct {
	gate   chan struct{}
	itemID string
	model  string
}

func (b *gatedAIBridge) ListProviders() []core.AIProviderSummary { return nil }
func (b *gatedAIBridge) ListModels(capability, providerID string) core.AIModelsListResponse {
	return core.AIModelsListResponse{}
}
func (b *gatedAIBridge) Chat(ctx context.Context, req core.AIChatRequest) (*core.AIChatResponse, error) {
	select {
	case <-b.gate:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return &core.AIChatResponse{Text: "done", ProviderID: "stub", Model: b.model}, nil
}
func (b *gatedAIBridge) GenerateImage(ctx context.Context, req core.AIProviderImageRequest) (*core.AIProviderImageResponse, error) {
	select {
	case <-b.gate:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return &core.AIProviderImageResponse{
		ProviderID: "stub",
		Model:      b.model,
		MIMEType:   "image/png",
		Base64:     base64.StdEncoding.EncodeToString([]byte("png")),
		ItemID:     b.itemID,
	}, nil
}
func (b *gatedAIBridge) GenerateVideo(ctx context.Context, req core.AIProviderVideoRequest) (*core.AIProviderVideoResponse, error) {
	return nil, context.Canceled
}
func (b *gatedAIBridge) ProxyRequest(ctx context.Context, req core.AIProxyRequest) (*core.AIProxyResponse, error) {
	return &core.AIProxyResponse{Status: 200}, nil
}

func TestBackgroundTaskHeadlessCompletionAndLiveRestore(t *testing.T) {
	baseDir := t.TempDir()
	pluginDir := filepath.Join(baseDir, "test.bg-tasks")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	manifest := `{
  "id": "test.bg-tasks",
  "name": "BG Tasks",
  "version": "1.0.0",
  "kind": "action",
  "main": "index.js",
  "hooks": ["service", "taskCompleted"],
  "permissions": {
    "assets": ["read", "write"],
    "fs": ["read", "write"],
    "ai": true
  }
}`
	script := `
export function service({ method, arguments: args }) {
  if (method === "startImg") {
    return host.tasks.start({
      kind: "ai.generateImage",
      label: "Gen BG",
      args: { prompt: "aurora", saveToLibrary: true },
      meta: { canvasId: "c1", x: 50, y: 60 },
      onCompleteHook: "taskCompleted"
    });
  }
  return host.tasks.list({});
}
export function taskCompleted({ task }) {
  host.fs.writeText("completed.txt", task.id + ":" + task.result.itemId + ":" + task.meta.x);
  return { applied: true, ack: false };
}
`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "index.js"), []byte(script), 0o644); err != nil {
		t.Fatalf("write index.js: %v", err)
	}

	gate := make(chan struct{})
	h := NewHost(baseDir)
	h.SetAIBridge(&gatedAIBridge{gate: gate, itemID: "item-bg-1", model: "gpt-image-1"})
	h.SetEnabled("test.bg-tasks", true)

	startedRaw, err := h.CallPluginService(context.Background(), "test.bg-tasks", "startImg", nil)
	if err != nil {
		t.Fatalf("startImg: %v", err)
	}
	started, _ := startedRaw.(map[string]any)
	taskID, _ := started["id"].(string)
	if taskID == "" || started["status"] != TaskStatusRunning {
		t.Fatalf("expected running task, got %+v", started)
	}

	if _, ok := h.UpdatePluginTaskMeta("test.bg-tasks", taskID, map[string]any{"x": 222}); !ok {
		t.Fatalf("UpdatePluginTaskMeta failed")
	}

	close(gate)

	deadline := time.Now().Add(4 * time.Second)
	var finalTask PluginTask
	for time.Now().Before(deadline) {
		tk, ok := h.GetPluginTask("test.bg-tasks", taskID)
		if ok && tk.Status == TaskStatusCompleted && tk.Applied {
			finalTask = tk
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if finalTask.Status != TaskStatusCompleted || !finalTask.Applied {
		t.Fatalf("expected headless taskCompleted hook to apply task, got %+v", finalTask)
	}

	pl, _ := h.Get("test.bg-tasks")
	outPath, err := h.resolvePluginFSPath(pl, "completed.txt", false)
	if err != nil {
		t.Fatalf("resolvePluginFSPath: %v", err)
	}
	content, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read completed.txt: %v", err)
	}
	if string(content) != taskID+":item-bg-1:222" {
		t.Fatalf("unexpected headless write-back content: %q", string(content))
	}

	unacked := h.ListPluginTasks("test.bg-tasks", "", false)
	if len(unacked) != 1 || unacked[0].ID != taskID {
		t.Fatalf("expected 1 unacked completed task for UI restore, got %+v", unacked)
	}
	h.AckPluginTask("test.bg-tasks", taskID)
	if afterAck := h.ListPluginTasks("test.bg-tasks", "", false); len(afterAck) != 0 {
		t.Fatalf("expected 0 unacked tasks after ack, got %+v", afterAck)
	}
}

func TestInfiniteCanvasWasm_HeadlessTaskCompletedWritesNodeToCanvas(t *testing.T) {
	pluginsRoot := filepath.Join("..", "..", "plugins")
	wasmPath := filepath.Join(pluginsRoot, "infinite-canvas", "plugin.wasm")
	if _, err := os.Stat(wasmPath); err != nil {
		t.Skipf("infinite-canvas plugin.wasm not present: %v", err)
	}

	var mu sync.Mutex
	bridge := &noLegacyRenderLibraryBridge{
		canvas: &core.Canvas{
			ID:   "c1",
			Name: "Background Gen Canvas",
			Data: core.CanvasData{
				Nodes: []core.CanvasNode{
					{ID: "n_src", Kind: "item", ItemID: "item-ref-1", X: 20, Y: 40, W: 200, H: 200},
				},
			},
		},
	}

	gate := make(chan struct{})
	h := NewHost(t.TempDir())
	h.SetLocalDirs(pluginsRoot)
	h.SetLibraryBridge(bridge)
	h.SetAIBridge(&gatedAIBridge{gate: gate, itemID: "item-gen-42", model: "gpt-image-1"})
	h.SetEnabled("official.infinite-canvas", true)

	pl, ok := h.Get("official.infinite-canvas")
	if !ok {
		t.Fatal("official.infinite-canvas not loaded")
	}

	task, err := h.StartPluginTask(pl, TaskStartRequest{
		Kind:           "ai.generateImage",
		Label:          "Generating · Image",
		OnCompleteHook: "taskCompleted",
		Args: map[string]any{
			"prompt":        "cyberpunk garden",
			"saveToLibrary": true,
		},
		Meta: map[string]any{
			"canvasId":     "c1",
			"nodeId":       "gen_bg_1",
			"x":            280.0,
			"y":            40.0,
			"w":            320.0,
			"h":            240.0,
			"prompt":       "cyberpunk garden",
			"sourceNodeId": "n_src",
		},
	})
	if err != nil {
		t.Fatalf("StartPluginTask: %v", err)
	}

	close(gate)

	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		tk, exists := h.GetPluginTask("official.infinite-canvas", task.ID)
		if exists && tk.Status == TaskStatusCompleted && tk.Applied {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}

	mu.Lock()
	defer mu.Unlock()
	tk, _ := h.GetPluginTask("official.infinite-canvas", task.ID)
	if tk.Status != TaskStatusCompleted || !tk.Applied {
		t.Fatalf("expected infinite-canvas headless taskCompleted to apply, got %+v", tk)
	}
	foundNode := false
	for _, n := range bridge.canvas.Data.Nodes {
		if n.ID == "gen_bg_1" && n.Kind == "item" && n.ItemID == "item-gen-42" && n.X == 280 && n.W == 320 {
			foundNode = true
			break
		}
	}
	if !foundNode {
		t.Fatalf("expected generated item node persisted to canvas data headlessly, got nodes=%+v", bridge.canvas.Data.Nodes)
	}
	foundEdge := false
	for _, e := range bridge.canvas.Data.Edges {
		if e.FromNodeID == "n_src" && e.ToNodeID == "gen_bg_1" {
			foundEdge = true
			break
		}
	}
	if !foundEdge {
		t.Fatalf("expected connecting edge n_src -> gen_bg_1 persisted headlessly, got edges=%+v", bridge.canvas.Data.Edges)
	}
}
