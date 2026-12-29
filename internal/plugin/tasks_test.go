package plugin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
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

	bridge := &noLegacyRenderLibraryBridge{libPath: t.TempDir()}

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

	createRes, err := h.CallMCPTool(context.Background(), "official.infinite-canvas", "canvas_create", map[string]any{
		"name":     "Background Gen Canvas",
		"item_ids": []any{"item-ref-1"},
	})
	if err != nil || createRes == nil || createRes.IsError || len(createRes.Content) == 0 {
		t.Fatalf("canvas_create failed: err=%v res=%+v", err, createRes)
	}
	var created struct {
		ID   string `json:"id"`
		Data struct {
			Nodes []struct {
				ID string `json:"id"`
			} `json:"nodes"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(createRes.Content[0].Text), &created); err != nil || created.ID == "" || len(created.Data.Nodes) == 0 {
		t.Fatalf("unexpected canvas_create output: %s", createRes.Content[0].Text)
	}
	srcNodeID := created.Data.Nodes[0].ID

	task, err := h.StartPluginTask(pl, TaskStartRequest{
		Kind:           "ai.generateImage",
		Label:          "Generating · Image",
		OnCompleteHook: "taskCompleted",
		Args: map[string]any{
			"prompt":        "cyberpunk garden",
			"saveToLibrary": true,
		},
		Meta: map[string]any{
			"canvasId":     created.ID,
			"nodeId":       "gen_bg_1",
			"x":            280.0,
			"y":            40.0,
			"w":            320.0,
			"h":            240.0,
			"prompt":       "cyberpunk garden",
			"sourceNodeId": srcNodeID,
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

	tk, _ := h.GetPluginTask("official.infinite-canvas", task.ID)
	if tk.Status != TaskStatusCompleted || !tk.Applied {
		t.Fatalf("expected infinite-canvas headless taskCompleted to apply, got %+v", tk)
	}
	getRes, err := h.CallMCPTool(context.Background(), "official.infinite-canvas", "canvas_get", map[string]any{
		"canvas_id": created.ID,
	})
	if err != nil || getRes == nil || getRes.IsError || len(getRes.Content) == 0 {
		t.Fatalf("canvas_get failed: err=%v res=%+v", err, getRes)
	}
	var got struct {
		Data struct {
			Nodes []struct {
				ID     string  `json:"id"`
				Kind   string  `json:"kind"`
				ItemID string  `json:"itemId"`
				X      float64 `json:"x"`
				W      float64 `json:"w"`
			} `json:"nodes"`
			Edges []struct {
				FromNodeID string `json:"fromNodeId"`
				ToNodeID   string `json:"toNodeId"`
			} `json:"edges"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(getRes.Content[0].Text), &got); err != nil {
		t.Fatalf("unmarshal canvas_get: %v", err)
	}
	foundNode := false
	for _, n := range got.Data.Nodes {
		if n.ID == "gen_bg_1" && n.Kind == "item" && n.ItemID == "item-gen-42" && n.X == 280 && n.W == 320 {
			foundNode = true
			break
		}
	}
	if !foundNode {
		t.Fatalf("expected generated item node persisted to canvas data headlessly, got nodes=%+v", got.Data.Nodes)
	}
	foundEdge := false
	for _, e := range got.Data.Edges {
		if e.FromNodeID == srcNodeID && e.ToNodeID == "gen_bg_1" {
			foundEdge = true
			break
		}
	}
	if !foundEdge {
		t.Fatalf("expected connecting edge %s -> gen_bg_1 persisted headlessly, got edges=%+v", srcNodeID, got.Data.Edges)
	}
}
