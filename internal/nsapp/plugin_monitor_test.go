package nsapp

import (
	"os"
	"path/filepath"
	"testing"

	"bowerbird/core"
	"bowerbird/internal/plugin"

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

	bgDone := make(chan PluginMonitorSnapshot, 1)
	go func() {
		bgDone <- host.RecordPluginMonitorSample()
	}()
	bgSnap := <-bgDone
	if bgSnap.TotalActivePages != 1 {
		t.Fatalf("expected background sample to see 1 active plugin page, got %d", bgSnap.TotalActivePages)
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

func TestPluginMonitorDashboardSegmentsHistoryAndStopOnly(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "userdata")
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)
	t.Setenv("BOWERBIRD_API_PORT", "0")

	pluginsDir := filepath.Join(dir, "local-plugins")
	pDir := filepath.Join(pluginsDir, "demo-mem")
	if err := os.MkdirAll(pDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
		"id": "test.demo-mem",
		"name": "Demo Mem",
		"version": "1.0.0",
		"kind": "preview",
		"preview": {"mode": "native", "nativeEntry": "native.js"},
		"extensions": ["png"]
	}`
	if err := os.WriteFile(filepath.Join(pDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pDir, "native.js"), []byte(`export function mount(ctx) { return { onUnmount() {} }; }`), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := core.NewLibraryManager()
	svc := core.NewService(mgr)
	host := NewTestHost(svc, dataDir)
	host.pluginHost.SetLocalDirs(pluginsDir)

	pl, ok := host.pluginHost.Get("test.demo-mem")
	if !ok {
		t.Fatal("plugin not found")
	}
	sess, err := host.pluginHost.StartNativeSession(plugin.NativeSessionOptions{
		Plugin: pl,
		Entry:  "native.js",
		Item:   core.Item{ID: "i1", Name: "a.png", Extension: "png"},
	})
	if err != nil {
		t.Fatalf("StartNativeSession: %v", err)
	}
	defer sess.Close()

	sample := host.RecordPluginMonitorSample()
	if len(sample.App.Segments) < 10 {
		t.Fatalf("expected full app memory segments, got %d", len(sample.App.Segments))
	}
	if sample.RecordedSamples < 1 || len(sample.History) < 1 {
		t.Fatalf("expected recorded history sample, got count=%d len=%d", sample.RecordedSamples, len(sample.History))
	}
	if sample.ExportJSON() == "" {
		t.Fatal("expected non-empty JSON export")
	}

	app := nsgotest.Start(t, PluginMonitorView(host, svc), nsgotest.Size(1240, 820))
	app.Settle()

	for _, id := range []string{
		"id:plugin-monitor-view",
		"id:plugin-monitor-summary",
		"id:plugin-monitor-timeline",
		"id:plugin-monitor-tabs",
		"id:plugin-monitor-kpi",
		"id:plugin-monitor-memory-matrix",
		"id:plugin-monitor-halt-test.demo-mem",
		"id:plugin-monitor-stop-test.demo-mem",
	} {
		if !app.Exists(id) {
			t.Fatalf("expected %s to exist in dashboard", id)
		}
	}

	app.Press("id:pm-tab-segments")
	app.Settle()
	app.Press("id:pm-tab-spans")
	app.Settle()
	app.Press("id:pm-tab-raw")
	app.Settle()
	if !app.Exists("id:pm-raw-panel") || !app.Exists("id:pm-raw-list") || !app.Exists("id:pm-raw-refresh") {
		t.Fatal("expected virtualized raw panel, list, and refresh button")
	}
	app.Press("id:pm-raw-refresh")
	app.Settle()
	app.Press("id:pm-tab-plugins")
	app.Settle()
	assertNoRawI18nKeys(t, "PluginMonitorView", app.Texts())

	lines := splitMonitorRawLines(sample.ExportPreviewJSON(), 240)
	if len(lines) < 5 {
		t.Fatalf("expected multi-line raw preview, got %d lines", len(lines))
	}
	for i, line := range lines {
		if len([]rune(line)) > 241 {
			t.Fatalf("raw line %d exceeded clamp: len=%d", i, len([]rune(line)))
		}
	}
	foundNativeSeg := false
	for _, seg := range sample.App.Segments {
		if seg.ID == "native_rss" {
			foundNativeSeg = true
			break
		}
	}
	if !foundNativeSeg {
		t.Fatal("expected native_rss segment in AppMemoryBreakdown.Segments")
	}

	res := host.StopPluginSessionsOnly("test.demo-mem")
	if res.ClosedJSSessions != 1 || res.EvictedJSModules != 0 {
		t.Fatalf("expected StopPluginSessionsOnly to close 1 session and keep cache, got %+v", res)
	}
	afterHalt := host.PluginMonitorSnapshot()
	if afterHalt.TotalJSSessions != 0 || afterHalt.TotalCachedJS != 1 {
		t.Fatalf("expected 0 sessions and 1 cached module after stop-only, got sess=%d cache=%d", afterHalt.TotalJSSessions, afterHalt.TotalCachedJS)
	}
	if !host.pluginHost.IsEnabled("test.demo-mem") {
		t.Fatal("expected plugin to remain enabled after stop-only")
	}

	unloadRes := host.StopPluginRuntime("test.demo-mem")
	if unloadRes.EvictedJSModules != 1 {
		t.Fatalf("expected StopPluginRuntime to evict 1 cached module, got %+v", unloadRes)
	}
}
