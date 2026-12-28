package plugin

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bowerbird/core"
	"bowerbird/pkg/mcpserver"
)

type stubAIBridge struct {
	providers []core.AIProviderSummary
	models    core.AIModelsListResponse
	chatReply string
}

func (s *stubAIBridge) ListProviders() []core.AIProviderSummary { return s.providers }
func (s *stubAIBridge) ListModels(capability, providerID string) core.AIModelsListResponse {
	return s.models
}
func (s *stubAIBridge) Chat(_ context.Context, req core.AIChatRequest) (*core.AIChatResponse, error) {
	return &core.AIChatResponse{
		Text:       s.chatReply,
		ProviderID: "stub",
		Model:      req.Model,
	}, nil
}
func (s *stubAIBridge) GenerateImage(_ context.Context, req core.AIProviderImageRequest) (*core.AIProviderImageResponse, error) {
	return &core.AIProviderImageResponse{
		ProviderID: "stub",
		Model:      req.Model,
		MIMEType:   "image/png",
		Base64:     base64.StdEncoding.EncodeToString([]byte("png-stub")),
	}, nil
}
func (s *stubAIBridge) GenerateVideo(_ context.Context, req core.AIProviderVideoRequest) (*core.AIProviderVideoResponse, error) {
	return &core.AIProviderVideoResponse{
		ProviderID: "stub",
		Model:      req.Model,
		MIMEType:   "video/mp4",
	}, nil
}
func (s *stubAIBridge) ProxyRequest(_ context.Context, _ core.AIProxyRequest) (*core.AIProxyResponse, error) {
	return &core.AIProxyResponse{Status: 200, Body: `{"ok":true}`}, nil
}

func TestPluginAIAndRender2DAPIs(t *testing.T) {
	baseDir := t.TempDir()
	pluginDir := filepath.Join(baseDir, "test.ai-render")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	manifest := `{
  "id": "test.ai-render",
  "name": "Test AI & Render",
  "version": "1.0.0",
  "kind": "action",
  "main": "index.js",
  "hooks": ["service"],
  "permissions": {
    "assets": ["read"],
    "ai": true
  }
}`
	script := `
export async function service({ method }) {
  if (method === "checkAI") {
    const models = host.ai.listModels({ capability: "chat" });
    const chat = await host.ai.chat({ model: "gpt-4o", messages: [{ role: "user", content: "hi" }] });
    return { modelCount: models.models.length, reply: chat.text };
  }
  if (method === "checkRender") {
    const res = host.render.render2D({
      width: 160,
      height: 120,
      background: "#111827",
      commands: [
        { type: "roundRect", x: 16, y: 16, w: 128, h: 88, radius: 10, fill: "#3b82f6" },
        { type: "badge", x: 24, y: 24, text: "#1", bg: "#000000cc", fg: "#ffffff" }
      ]
    });
    return { width: res.width, height: res.height, mimeType: res.mimeType, hasB64: res.base64.length > 20 };
  }
  throw new Error("unknown");
}
`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "index.js"), []byte(script), 0o644); err != nil {
		t.Fatalf("write index.js: %v", err)
	}

	h := NewHost(baseDir)
	h.SetAIBridge(&stubAIBridge{
		models: core.AIModelsListResponse{
			Models: []core.AIModelSummary{
				{Ref: "stub/gpt-4o", ProviderID: "stub", ModelID: "gpt-4o", Name: "GPT-4o", Capabilities: []string{"chat"}},
			},
		},
		chatReply: "pong-from-stub",
	})
	h.SetEnabled("test.ai-render", true)

	aiOut, err := h.CallPluginService(context.Background(), "test.ai-render", "checkAI", nil)
	if err != nil {
		t.Fatalf("checkAI: %v", err)
	}
	m, _ := aiOut.(map[string]any)
	if m["reply"] != "pong-from-stub" {
		t.Fatalf("unexpected AI response: %+v", m)
	}

	renOut, err := h.CallPluginService(context.Background(), "test.ai-render", "checkRender", nil)
	if err != nil {
		t.Fatalf("checkRender: %v", err)
	}
	rm, _ := renOut.(map[string]any)
	if rm["mimeType"] != "image/png" || rm["hasB64"] != true {
		t.Fatalf("unexpected render2D response: %+v", rm)
	}
}

type noLegacyRenderLibraryBridge struct {
	canvas *core.Canvas
}

func (b *noLegacyRenderLibraryBridge) ActiveLibraryPath() string { return "" }
func (b *noLegacyRenderLibraryBridge) ListItems(limit, offset int, query string) ([]core.Item, int, error) {
	return nil, 0, nil
}
func (b *noLegacyRenderLibraryBridge) GetItem(id string) (*core.Item, error) { return nil, nil }
func (b *noLegacyRenderLibraryBridge) ImportItem(req LibraryImportRequest) (*core.Item, error) {
	return nil, errors.New("not implemented")
}
func (b *noLegacyRenderLibraryBridge) ListCanvases() ([]core.CanvasSummary, error) {
	return []core.CanvasSummary{{ID: b.canvas.ID, Name: b.canvas.Name}}, nil
}
func (b *noLegacyRenderLibraryBridge) GetCanvas(id string) (*core.Canvas, error) {
	return b.canvas, nil
}
func (b *noLegacyRenderLibraryBridge) CreateCanvas(name string, itemIDs []string) (*core.Canvas, error) {
	return b.canvas, nil
}
func (b *noLegacyRenderLibraryBridge) SaveCanvasData(id string, data core.CanvasData) (*core.Canvas, error) {
	b.canvas.Data = data
	return b.canvas, nil
}
func (b *noLegacyRenderLibraryBridge) DeleteCanvas(id string) error { return nil }
func (b *noLegacyRenderLibraryBridge) RenderCanvasHeadless(ctx context.Context, args map[string]any) (*mcpserver.DynamicToolResult, error) {
	return nil, errors.New("legacy host RenderCanvasHeadless must NOT be called")
}
func (b *noLegacyRenderLibraryBridge) GetLegacyAIImageSettings() core.AIImageSettings {
	return core.DefaultAIImageSettings()
}

func TestInfiniteCanvasSelfOwnedHeadlessRender(t *testing.T) {
	pluginsRoot := filepath.Join("..", "..", "plugins")
	wasmPath := filepath.Join(pluginsRoot, "infinite-canvas", "plugin.wasm")
	if _, err := os.Stat(wasmPath); err != nil {
		t.Skipf("infinite-canvas plugin.wasm not present: %v", err)
	}

	h := NewHost(t.TempDir())
	h.SetLocalDirs(pluginsRoot)
	h.SetLibraryBridge(&noLegacyRenderLibraryBridge{
		canvas: &core.Canvas{
			ID:   "c1",
			Name: "Plugin Headless Demo",
			Data: core.CanvasData{
				Nodes: []core.CanvasNode{
					{ID: "n1", Kind: "text", Label: "Idea", Text: "Hello from Wasm Render2D", X: 20, Y: 20, W: 220, H: 140},
					{ID: "n2", Kind: "board", Label: "Sketch Board", X: 300, Y: 40, W: 240, H: 180},
				},
				Edges: []core.CanvasEdge{
					{ID: "e1", FromNodeID: "n1", ToNodeID: "n2"},
				},
				Strokes: []core.CanvasStroke{
					{
						ID: "s1", Tool: "brush", Color: "#ef4444", Width: 6, Opacity: 1,
						Points: []core.CanvasStrokePoint{{X: 40, Y: 200, P: 0.7}, {X: 260, Y: 250, P: 1.0}},
					},
				},
			},
		},
	})
	h.SetEnabled("official.infinite-canvas", true)

	res, err := h.CallMCPTool(context.Background(), "official.infinite-canvas", "canvas_render", map[string]any{
		"canvas_id": "c1",
		"target":    "all",
		"max_width": 640,
		"theme":     "dark",
	})
	if err != nil {
		t.Fatalf("canvas_render MCP call failed: %v", err)
	}
	if res == nil || res.IsError {
		t.Fatalf("canvas_render returned error: %+v", res)
	}
	var manifest map[string]any
	var imgBytes []byte
	for _, blk := range res.Content {
		if blk.Type == "text" {
			_ = json.Unmarshal([]byte(blk.Text), &manifest)
		} else if blk.Type == "image" && blk.Data != "" {
			if raw, decErr := base64.StdEncoding.DecodeString(blk.Data); decErr == nil {
				imgBytes = raw
			}
		}
	}
	if got, _ := manifest["renderedBy"].(string); !strings.Contains(got, "render.render2D") {
		t.Fatalf("expected plugin-owned render.render2D manifest, got %+v", manifest)
	}
	if len(imgBytes) == 0 {
		t.Fatalf("expected non-empty rendered PNG image block")
	}
	if _, err := png.Decode(bytes.NewReader(imgBytes)); err != nil {
		t.Fatalf("decoded image is not valid PNG: %v", err)
	}
}
