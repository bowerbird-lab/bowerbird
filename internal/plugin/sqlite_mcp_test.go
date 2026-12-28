package plugin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"bowerbird/core"
	"bowerbird/pkg/mcpserver"
)

type testMemLibraryBridge struct {
	canvases map[string]*core.Canvas
	nextID   int
}

func (b *testMemLibraryBridge) ActiveLibraryPath() string { return "" }
func (b *testMemLibraryBridge) ListItems(limit, offset int, query string) ([]core.Item, int, error) {
	return nil, 0, nil
}
func (b *testMemLibraryBridge) GetItem(id string) (*core.Item, error) { return nil, os.ErrNotExist }
func (b *testMemLibraryBridge) ImportItem(req LibraryImportRequest) (*core.Item, error) {
	return nil, os.ErrInvalid
}
func (b *testMemLibraryBridge) ListCanvases() ([]core.CanvasSummary, error) {
	out := make([]core.CanvasSummary, 0, len(b.canvases))
	for _, c := range b.canvases {
		out = append(out, core.CanvasSummary{ID: c.ID, Name: c.Name, ItemCount: len(c.Data.Nodes)})
	}
	return out, nil
}
func (b *testMemLibraryBridge) GetCanvas(id string) (*core.Canvas, error) {
	c, ok := b.canvases[id]
	if !ok {
		return nil, os.ErrNotExist
	}
	return c, nil
}
func (b *testMemLibraryBridge) CreateCanvas(name string, itemIDs []string) (*core.Canvas, error) {
	b.nextID++
	id := "c_" + string(rune('0'+b.nextID))
	c := &core.Canvas{ID: id, Name: name}
	b.canvases[id] = c
	return c, nil
}
func (b *testMemLibraryBridge) SaveCanvasData(id string, data core.CanvasData) (*core.Canvas, error) {
	c, ok := b.canvases[id]
	if !ok {
		return nil, os.ErrNotExist
	}
	c.Data = data
	c.ItemCount = len(data.Nodes)
	return c, nil
}
func (b *testMemLibraryBridge) DeleteCanvas(id string) error {
	delete(b.canvases, id)
	return nil
}
func (b *testMemLibraryBridge) RenderCanvasHeadless(ctx context.Context, args map[string]any) (*mcpserver.DynamicToolResult, error) {
	return &mcpserver.DynamicToolResult{Content: []mcpserver.DynamicContentBlock{{Type: "text", Text: "{}"}}}, nil
}
func (b *testMemLibraryBridge) GetLegacyAIImageSettings() core.AIImageSettings {
	return core.AIImageSettings{}
}

func TestPluginSQLiteVecFSAndMCPTool(t *testing.T) {
	baseDir := t.TempDir()
	pluginDir := filepath.Join(baseDir, "test-vec-plugin")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
		"id": "test.vec-mcp",
		"name": "Test Vec MCP",
		"version": "1.0.0",
		"main": "index.js",
		"hooks": ["mcpTool"],
		"permissions": {
			"sqlite": true,
			"fs": ["read", "write"],
			"mcp": true
		},
		"mcp": {
			"tools": [
				{
					"name": "vec_knn",
					"title": "Vector KNN",
					"description": "Insert and query sqlite-vec vectors",
					"readOnly": true
				}
			]
		}
	}`
	code := `
export function mcpTool({ name, arguments: args }) {
	if (name !== "vec_knn") {
		return { isError: true, error: "unknown tool: " + name };
	}
	const db = host.sqlite.open("vectors.db", { scope: "global" });
	db.exec("CREATE VIRTUAL TABLE IF NOT EXISTS items_vec USING vec0(embedding float[4])");
	db.exec("CREATE TABLE IF NOT EXISTS items_meta (rowid INTEGER PRIMARY KEY, label TEXT)");
	const v1 = host.sqlite.float32ToBlob([1, 0, 0, 0]);
	const v2 = host.sqlite.float32ToBlob([0, 1, 0, 0]);
	const existing = db.queryOne("SELECT COUNT(*) AS cnt FROM items_meta");
	if (!existing || existing.cnt === 0) {
		const r1 = db.exec("INSERT INTO items_vec(embedding) VALUES (?)", [v1]);
		db.exec("INSERT INTO items_meta(rowid, label) VALUES (?, ?)", [r1.lastInsertId, "red"]);
		const r2 = db.exec("INSERT INTO items_vec(embedding) VALUES (?)", [v2]);
		db.exec("INSERT INTO items_meta(rowid, label) VALUES (?, ?)", [r2.lastInsertId, "blue"]);
	}
	const q = host.sqlite.float32ToBlob(args.query || [0.9, 0.1, 0, 0]);
	const rows = db.query(
		"SELECT m.label, v.distance FROM items_vec v JOIN items_meta m ON m.rowid = v.rowid WHERE v.embedding MATCH ? AND k = 2 ORDER BY v.distance",
		[q]
	);
	host.fs.writeText("last_query.txt", rows[0].label);
	const saved = host.fs.readText("last_query.txt");
	return {
		content: [{ type: "text", text: JSON.stringify({ top: rows[0].label, saved, count: rows.length }) }]
	};
}
`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "index.js"), []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}

	h := NewHost(baseDir)
	regs := h.BuildMCPRegistrations()
	if len(regs) != 1 || len(regs[0].Tools) != 1 || regs[0].Tools[0].Name != "vec_knn" {
		t.Fatalf("unexpected MCP registrations: %#v", regs)
	}
	res, err := regs[0].Tools[0].Handler(context.Background(), map[string]any{
		"query": []float64{0.95, 0.05, 0, 0},
	})
	if err != nil {
		t.Fatalf("CallMCPTool failed: %v", err)
	}
	if res.IsError || len(res.Content) != 1 {
		t.Fatalf("unexpected tool result: %#v", res)
	}
	var out struct {
		Top   string `json:"top"`
		Saved string `json:"saved"`
		Count int    `json:"count"`
	}
	if err := json.Unmarshal([]byte(res.Content[0].Text), &out); err != nil {
		t.Fatalf("decode output: %v (raw=%s)", err, res.Content[0].Text)
	}
	if out.Top != "red" || out.Saved != "red" || out.Count != 2 {
		t.Fatalf("unexpected knn output: %#v", out)
	}
}

func TestInstallableCanvasAndAISearchPluginsLoadAndRouteMCP(t *testing.T) {
	pluginsRoot := filepath.Join("..", "..", "..", "bowerbird-plugins", ".build", "plugins")
	if _, err := os.Stat(filepath.Join(pluginsRoot, "infinite-canvas", "plugin.json")); err != nil {
		t.Skipf("bowerbird-plugins build output not present at %s", pluginsRoot)
	}

	h := NewHost(t.TempDir())
	h.SetLibraryBridge(&testMemLibraryBridge{canvases: map[string]*core.Canvas{}})
	h.SetAIBridge(&stubAIBridge{
		models: core.AIModelsListResponse{
			Models: []core.AIModelSummary{
				{Ref: "openai/gpt-image-1", ProviderID: "openai", ProviderName: "OpenAI", Protocol: "openai", ModelID: "gpt-image-1", Name: "GPT Image 1", Capabilities: []string{"image"}, IsDefault: true},
			},
			Defaults: core.AIDefaultModels{Image: "openai/gpt-image-1"},
		},
	})
	h.SetLocalDirs(pluginsRoot)

	regs := h.BuildMCPRegistrations()
	toolMap := map[string]func(context.Context, map[string]any) (string, error){}
	for _, r := range regs {
		for _, tool := range r.Tools {
			tl := tool
			toolMap[tl.Name] = func(ctx context.Context, args map[string]any) (string, error) {
				res, err := tl.Handler(ctx, args)
				if err != nil {
					return "", err
				}
				if res.IsError {
					return "", os.ErrInvalid
				}
				return res.Content[0].Text, nil
			}
		}
	}

	for _, expected := range []string{"ai_search", "ai_index_library", "ai_search_status", "ai_generate_image", "ai_image_config", "canvas_list", "canvas_get", "canvas_create", "canvas_add_nodes", "canvas_generate_node", "canvas_render"} {
		if _, ok := toolMap[expected]; !ok {
			t.Fatalf("expected dynamic MCP tool %q to be registered", expected)
		}
	}

	svcRes, err := h.CallPluginService(context.Background(), "ai-generate", "getConfig", nil)
	if err != nil {
		t.Fatalf("CallPluginService(ai-generate, getConfig) failed: %v", err)
	}
	cfgMap, ok := svcRes.(map[string]any)
	if !ok || cfgMap["model"] == nil {
		t.Fatalf("unexpected ai-generate getConfig response: %#v", svcRes)
	}

	createdRaw, err := toolMap["canvas_create"](context.Background(), map[string]any{"name": "Board A"})
	if err != nil {
		t.Fatalf("canvas_create failed: %v", err)
	}
	var created struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(createdRaw), &created); err != nil || created.ID == "" || created.Name != "Board A" {
		t.Fatalf("unexpected canvas_create output: %s", createdRaw)
	}

	if _, err := toolMap["canvas_add_nodes"](context.Background(), map[string]any{
		"canvas_id": created.ID,
		"text":      "Hello from dynamic MCP",
	}); err != nil {
		t.Fatalf("canvas_add_nodes failed: %v", err)
	}

	gotRaw, err := toolMap["canvas_get"](context.Background(), map[string]any{"canvas_id": created.ID})
	if err != nil {
		t.Fatalf("canvas_get failed: %v", err)
	}
	var got struct {
		ID   string `json:"id"`
		Data struct {
			Nodes []struct {
				Text string `json:"text"`
			} `json:"nodes"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(gotRaw), &got); err != nil || len(got.Data.Nodes) != 1 || got.Data.Nodes[0].Text != "Hello from dynamic MCP" {
		t.Fatalf("unexpected canvas_get output: %s", gotRaw)
	}
}

func TestAllPluginsCanBeUninstalledAndPersistRemoval(t *testing.T) {
	for _, m := range OfficialManifests() {
		if m.ID == "builtin.ai-search" {
			t.Fatalf("builtin.ai-search should no longer be a built-in manifest")
		}
	}

	dir := t.TempDir()
	h := NewHost(dir)
	h.RegisterBuiltin(OfficialManifests()...)

	for _, m := range OfficialManifests() {
		if !h.CanUninstall(m.ID) {
			t.Fatalf("expected %s to be uninstallable", m.ID)
		}
		if err := h.Uninstall(m.ID); err != nil {
			t.Fatalf("Uninstall(%s) failed: %v", m.ID, err)
		}
		if _, ok := h.Get(m.ID); ok {
			t.Fatalf("expected %s to be removed after Uninstall", m.ID)
		}
	}

	reloaded := NewHost(dir)
	reloaded.RegisterBuiltin(OfficialManifests()...)
	for _, m := range OfficialManifests() {
		if _, ok := reloaded.Get(m.ID); ok {
			t.Fatalf("expected uninstalled plugin %s to remain uninstalled after restart", m.ID)
		}
	}
}
