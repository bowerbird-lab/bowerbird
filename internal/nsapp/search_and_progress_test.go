package nsapp

import (
	"os"
	"path/filepath"
	"testing"

	"bowerbird/core"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestSearchBarPluginActionsAndBottomProgress(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "SearchProgressLib"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	pluginDir := filepath.Join(dataDir, "plugins", "test.search-ext")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "page.js"), []byte(`export default function() {}`), 0o644); err != nil {
		t.Fatalf("write page.js: %v", err)
	}
	manifest := `{
		"id": "test.search-ext",
		"name": "Search Ext",
		"version": "1.0.0",
		"kind": "action",
		"capabilities": ["search"],
		"ui": {
			"pages": [
				{"id": "main", "title": "Search Page", "nativeEntry": "page.js"}
			],
			"search": [
				{"id": "ai", "type": "aiSearch", "title": "AI"},
				{"id": "open-page", "type": "page", "title": "Page", "page": "main"}
			]
		}
	}`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin.json: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	host.pluginHost.Scan()
	host.pluginHost.SetEnabled("test.search-ext", true)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 820))
	ws.RefreshAll()
	app.Settle()

	if app.Exists("id:header-ai-search-toggle") {
		t.Fatal("expected fallback AI toggle hidden when plugin registers aiSearch button")
	}
	app.Find("id:header-search-plugin-test.search-ext-ai")
	app.Find("id:header-search-plugin-test.search-ext-open-page")

	app.Press("id:header-search-plugin-test.search-ext-ai")
	app.Settle()
	if app.Exists("id:ai-search-status-strip") {
		t.Fatal("expected AI status strip removed from top filter bar")
	}
	app.Find("id:ai-progress-bar")

	app.Post(func() {
		ws.SetBottomProgress(BottomProgressItem{
			ID:           "custom-task",
			TestIDPrefix: "custom-task",
			Title:        "Syncing",
			ShowProgress: true,
			Percent:      50,
			CountText:    "1/2 · 50%",
		})
	})
	app.Settle()
	app.Find("id:custom-task-bar")
	if got := app.Find("id:custom-task-count").Text; got != "1/2 · 50%" {
		t.Fatalf("custom task count = %q, want %q", got, "1/2 · 50%")
	}

	app.Post(func() {
		ws.ClearBottomProgress("custom-task")
	})
	app.Settle()
	if app.Exists("id:custom-task-bar") {
		t.Fatal("expected custom progress bar hidden after ClearBottomProgress")
	}
}
