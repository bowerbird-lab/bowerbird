package nsapp

import (
	"os"
	"path/filepath"
	"testing"

	"bowerbird/core"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPluginPageSidebarOwnershipAndFloatingInspector(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "userdata")
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)
	t.Setenv("BOWERBIRD_API_PORT", "0")

	pluginsDir := filepath.Join(dir, "local-plugins")
	writePagePlugin := func(folder, id, sidebar string, floating bool) {
		t.Helper()
		pDir := filepath.Join(pluginsDir, folder)
		if err := os.MkdirAll(pDir, 0o755); err != nil {
			t.Fatal(err)
		}
		floatStr := "false"
		if floating {
			floatStr = "true"
		}
		manifest := `{
			"id": "` + id + `",
			"name": "` + id + `",
			"version": "1.0.0",
			"kind": "action",
			"ui": {
				"pages": [{"id": "main", "title": "Page", "mode": "native", "nativeEntry": "page.js", "sidebar": "` + sidebar + `", "floating": ` + floatStr + `}],
				"rail": [{"id": "open", "title": "Page", "type": "page", "page": "main"}]
			}
		}`
		if err := os.WriteFile(filepath.Join(pDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pDir, "page.js"), []byte(`export function mount(ctx) { ctx.setStatus("ok"); return {}; }`), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	writePagePlugin("full-page", "test.full-page", "", false)
	writePagePlugin("own-sidebar", "test.own-sidebar", "left", true)

	mgr := core.NewLibraryManager()
	svc := core.NewService(mgr)
	if _, err := svc.CreateLibrary(dir, "TestLib"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	host.pluginHost.SetLocalDirs(pluginsDir)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1200, 800))
	app.Settle()

	if !ws.IsSidebarOpen() {
		t.Fatal("expected App sidebar open on built-in gallery page")
	}
	if !ws.IsInspectorOpen() {
		t.Fatal("expected App inspector open by default on built-in gallery page")
	}
	if !app.Exists("id:sidebar-lib-header") {
		t.Fatal("expected App library sidebar header on built-in gallery page")
	}

	ws.Navigate(pluginPageNav("test.full-page", "main"), "")
	app.Settle()

	if ws.IsSidebarOpen() {
		t.Fatal("expected App sidebar closed on plugin page without custom left sidebar")
	}
	if app.Exists("id:sidebar-lib-header") {
		t.Fatal("App library directory sidebar must not render on plugin page")
	}
	if ws.IsInspectorOpen() {
		t.Fatal("expected plugin page detail inspector closed by default and independent from App gallery")
	}
	if app.Exists("id:header-plugin-floating-toggle") {
		t.Fatal("expected floating/docked toggle button removed from plugin page header")
	}

	ws.ToggleInspector()
	app.Settle()
	if !ws.IsInspectorOpen() {
		t.Fatal("expected plugin page detail inspector to open independently")
	}

	ws.ToggleSidebar()
	app.Settle()
	if ws.IsSidebarOpen() {
		t.Fatal("toggling sidebar on full-page plugin without left sidebar must keep App sidebar closed")
	}

	if ws.IsPluginPanelsFloating() {
		t.Fatal("expected default floating=false for test.full-page")
	}
	ws.TogglePluginPanelsFloating()
	app.Settle()
	if !ws.IsPluginPanelsFloating() {
		t.Fatal("expected TogglePluginPanelsFloating to switch to floating=true")
	}
	ws.TogglePluginPanelsFloating()
	app.Settle()
	if ws.IsPluginPanelsFloating() {
		t.Fatal("expected second TogglePluginPanelsFloating to switch back to docked (floating=false)")
	}

	ws.Navigate(pluginPageNav("test.own-sidebar", "main"), "")
	app.Settle()
	if !ws.IsSidebarOpen() {
		t.Fatal("expected plugin-owned left sidebar to respect SidebarOpen")
	}
	if app.Exists("id:sidebar-lib-header") {
		t.Fatal("App library directory sidebar must never render when plugin owns left sidebar")
	}

	ws.Navigate(NavAll, "")
	app.Settle()
	if !ws.IsSidebarOpen() || !ws.IsInspectorOpen() || !app.Exists("id:sidebar-lib-header") {
		t.Fatal("returning to built-in gallery must restore App sidebar and gallery inspector state")
	}
}
