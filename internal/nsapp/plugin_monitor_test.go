package nsapp

import (
	"os"
	"path/filepath"
	"testing"

	"bowerbird/core"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPluginMonitorViewAndImmediatePageTeardownOnDisable(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "userdata")
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)
	t.Setenv("BOWERBIRD_API_PORT", "0")

	pluginsDir := filepath.Join(dir, "local-plugins")
	pDir := filepath.Join(pluginsDir, "demo-page")
	if err := os.MkdirAll(pDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
		"id": "test.demo-page",
		"name": "Demo Page",
		"version": "1.0.0",
		"kind": "action",
		"ui": {
			"pages": [{"id": "main", "title": "Demo", "nativeEntry": "page.js"}],
			"rail": [{"id": "open", "title": "Demo", "type": "page", "page": "main"}]
		}
	}`
	if err := os.WriteFile(filepath.Join(pDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pDir, "page.js"), []byte(`export function mount(ctx) { ctx.setStatus("ok"); return {}; }`), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := core.NewLibraryManager()
	svc := core.NewService(mgr)
	host := NewTestHost(svc, dataDir)
	host.pluginHost.SetLocalDirs(pluginsDir)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, PluginMonitorView(host, svc), nsgotest.Size(1024, 700))
	app.Settle()

	if !app.Exists("id:plugin-monitor-view") {
		t.Fatal("plugin-monitor-view did not mount")
	}
	if !app.Exists("id:plugin-monitor-summary") {
		t.Fatal("plugin-monitor-summary did not mount")
	}
	if !app.Exists("id:plugin-monitor-row-test.demo-page") {
		t.Fatal("plugin-monitor-row-test.demo-page did not render")
	}

	mainApp := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1024, 700))
	mainApp.Settle()
	host.mu.Lock()
	host.mainWS = ws
	host.mu.Unlock()

	ws.Navigate(pluginPageNav("test.demo-page", "main"), "")
	mainApp.Settle()
	if ws.nav.Get() != pluginPageNav("test.demo-page", "main") {
		t.Fatalf("expected plugin page nav, got %q", ws.nav.Get())
	}

	snap := host.PluginMonitorSnapshot()
	if snap.TotalActivePages != 1 {
		t.Fatalf("expected 1 active plugin page in snapshot, got %d", snap.TotalActivePages)
	}

	host.pluginHost.SetEnabled("test.demo-page", false)
	host.exitDisabledPluginPages()
	mainApp.Settle()
	if ws.nav.Get() != NavAll {
		t.Fatalf("expected disabling plugin to exit plugin page to NavAll, got %q", ws.nav.Get())
	}
	after := host.PluginMonitorSnapshot()
	if after.TotalActivePages != 0 || after.StalePlugins != 0 {
		t.Fatalf("expected 0 active pages and 0 stale plugins after disable, got %+v", after)
	}
}
