package nsapp

import (
	"encoding/base64"
	"encoding/json"
	"image/color"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/internal/plugin"
	appui "bowerbird/pkg/ui"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPluginAssetSaveAndInspectorActions(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", filepath.Join(dir, "userdata"))
	t.Setenv("BOWERBIRD_API_PORT", "0")
	mgr := core.NewLibraryManager()
	t.Cleanup(func() { _ = mgr.CloseLibrary() })
	svc := core.NewService(mgr)
	core.AttachManager(svc, mgr)
	if _, err := svc.CreateLibrary(filepath.Join(dir, "lib"), "Test"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	srcFile := filepath.Join(dir, "sample.png")
	if err := os.WriteFile(srcFile, []byte("fake-png-bytes"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	imported, err := svc.ImportFiles([]string{srcFile})
	if err != nil || len(imported) != 1 {
		t.Fatalf("ImportFiles: %v len=%d", err, len(imported))
	}
	baseItem := imported[0]

	pluginsDir := filepath.Join(dir, "plugins")
	pDir := filepath.Join(pluginsDir, "editor")
	if err := os.MkdirAll(filepath.Join(pDir, "ui"), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	manifestJSON := `{
		"id": "test.image-editor",
		"name": "Image Editor",
		"version": "1.0.0",
		"kind": "action",
		"extensions": ["png"],
		"permissions": { "assets": ["read", "write"] },
		"ui": {
			"windows": [{ "id": "studio", "title": "Studio", "entry": "ui/index.html" }],
			"inspector": [{ "id": "edit", "type": "window", "title": "Edit in Studio", "window": "studio" }]
		}
	}`
	if err := os.WriteFile(filepath.Join(pDir, "plugin.json"), []byte(manifestJSON), 0o644); err != nil {
		t.Fatalf("WriteFile plugin.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pDir, "ui", "index.html"), []byte("<h1>studio</h1>"), 0o644); err != nil {
		t.Fatalf("WriteFile index.html: %v", err)
	}

	ph := plugin.NewHost(pluginsDir)
	ph.SetEnabled("test.image-editor", true)
	pl, ok := ph.Get("test.image-editor")
	if !ok {
		t.Fatalf("expected plugin to load")
	}
	host := &Host{svc: svc, pluginHost: ph}

	pngActions := host.InspectorPluginActions(baseItem)
	if len(pngActions) != 1 || pngActions[0].WindowID != "studio" {
		t.Fatalf("unexpected png inspector actions: %+v", pngActions)
	}
	if glbActions := host.InspectorPluginActions(core.Item{Extension: "glb"}); len(glbActions) != 0 {
		t.Fatalf("expected no actions for .glb, got %+v", glbActions)
	}

	savePayload, _ := json.Marshal(map[string]string{
		"mode":       "create",
		"filename":   "out.png",
		"bodyBase64": base64.StdEncoding.EncodeToString([]byte("new-image-data")),
		"prompt":     "edited prompt",
	})
	resp := servePluginHTTPRequest(host, pl, baseItem, http.MethodPost, "bowerplugin://localhost/_api/asset/save", map[string]string{"Content-Type": "application/json"}, savePayload)
	if resp == nil || resp.Status != http.StatusForbidden {
		t.Fatalf("expected 403 without grant, got %+v", resp)
	}

	if !ph.SetUIGrant("test.image-editor", "assets.write", true) {
		t.Fatalf("SetUIGrant failed")
	}
	for _, mode := range []string{"create", "page", "replace"} {
		body, _ := json.Marshal(map[string]string{
			"mode":       mode,
			"filename":   "out-" + mode + ".png",
			"bodyBase64": base64.StdEncoding.EncodeToString([]byte("data-" + mode)),
			"prompt":     "prompt-" + mode,
		})
		r := servePluginHTTPRequest(host, pl, baseItem, http.MethodPost, "bowerplugin://localhost/_api/asset/save", map[string]string{"Content-Type": "application/json"}, body)
		if r == nil || r.Status != http.StatusOK {
			t.Fatalf("mode %s failed: %+v", mode, r)
		}
		var savedResp struct {
			OK   bool       `json:"ok"`
			ID   string     `json:"id"`
			Item *core.Item `json:"item"`
		}
		if err := json.Unmarshal(r.Body, &savedResp); err != nil {
			t.Fatalf("mode %s decode response: %v", mode, err)
		}
		if !savedResp.OK || savedResp.ID == "" || savedResp.Item == nil || savedResp.Item.ID != savedResp.ID {
			t.Fatalf("mode %s unexpected save response: %+v", mode, savedResp)
		}
	}
}

func TestPluginSettingsAndGrantsUI(t *testing.T) {
	pluginsDir := filepath.Join(t.TempDir(), "plugins")
	pDir := filepath.Join(pluginsDir, "sample")
	if err := os.MkdirAll(filepath.Join(pDir, "ui"), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	manifestJSON := `{
		"id": "test.config-plugin",
		"name": "Config Plugin",
		"version": "1.0.0",
		"kind": "action",
		"permissions": {
			"network": ["api.example.com"],
			"assets": ["read", "write"]
		},
		"settings": [
			{ "key": "apiKey", "label": "API Key", "placeholder": "sk-...", "secret": true },
			{ "key": "mode", "label": "Mode", "type": "select", "default": "fast", "options": [{"value": "fast", "label": "Fast"}, {"value": "hq", "label": "HQ"}] }
		],
		"ui": {
			"windows": [{ "id": "main", "title": "Open", "entry": "ui/index.html" }]
		}
	}`
	if err := os.WriteFile(filepath.Join(pDir, "plugin.json"), []byte(manifestJSON), 0o644); err != nil {
		t.Fatalf("WriteFile plugin.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pDir, "ui", "index.html"), []byte("<h1>ok</h1>"), 0o644); err != nil {
		t.Fatalf("WriteFile index.html: %v", err)
	}

	ph := plugin.NewHost(pluginsDir)
	ph.SetEnabled("test.config-plugin", true)
	pl, ok := ph.Get("test.config-plugin")
	if !ok {
		t.Fatalf("expected plugin to load")
	}
	host := &Host{pluginHost: ph}
	tr := i18n.New("en")

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		tick := nsgocore.NewSignal(cx, 0)
		return renderPluginConfigPanel(cx, host, tr, pl, tick)
	}, nsgotest.Size(640, 480))

	app.Find("id:plugin-config-test.config-plugin")
	app.Type("id:plugin-setting-test.config-plugin-apiKey", "sk-secret-value")
	if got := ph.GetSetting("test.config-plugin", "apiKey"); got != "sk-secret-value" {
		t.Fatalf("GetSetting(apiKey) = %q, want sk-secret-value", got)
	}

	for _, capName := range []string{"network", "assets.read", "assets.write"} {
		if ph.UIGranted("test.config-plugin", capName) {
			t.Fatalf("expected %s to start ungranted", capName)
		}
		app.Press("id:plugin-grant-test.config-plugin-" + capName)
		if !ph.UIGranted("test.config-plugin", capName) {
			t.Fatalf("expected %s to be granted after pressing checkbox", capName)
		}
	}
}

func TestDisabledPluginHidesInspectorButtonAndReactsToToggle(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)

	pDir := filepath.Join(dataDir, "plugins", "test.retouch")
	if err := os.MkdirAll(filepath.Join(pDir, "ui"), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	manifestJSON := `{
		"id": "test.retouch",
		"name": "Retouch Plugin",
		"version": "1.0.0",
		"author": "Test",
		"kind": "action",
		"extensions": ["png"],
		"ui": {
			"windows": [{ "id": "studio", "title": "Retouch Studio", "entry": "ui/index.html" }],
			"inspector": [{ "id": "edit", "type": "window", "title": "Retouch Image", "window": "studio" }]
		}
	}`
	if err := os.WriteFile(filepath.Join(pDir, "plugin.json"), []byte(manifestJSON), 0o644); err != nil {
		t.Fatalf("WriteFile plugin.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pDir, "ui", "index.html"), []byte("<h1>retouch</h1>"), 0o644); err != nil {
		t.Fatalf("WriteFile index.html: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "plugins", "native-plugins.json"), []byte(`{"test.retouch":{"enabled":true}}`), 0o644); err != nil {
		t.Fatalf("WriteFile native-plugins.json: %v", err)
	}

	mgr := core.NewLibraryManager()
	t.Cleanup(func() { _ = mgr.CloseLibrary() })
	svc := core.NewService(mgr)
	core.AttachManager(svc, mgr)
	if _, err := svc.CreateLibrary(filepath.Join(dataDir, "lib"), "Test"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	srcFile := filepath.Join(dataDir, "sample.png")
	if err := os.WriteFile(srcFile, []byte("fake-png-bytes"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	imported, err := svc.ImportFiles([]string{srcFile})
	if err != nil || len(imported) != 1 {
		t.Fatalf("ImportFiles: %v len=%d", err, len(imported))
	}
	item := imported[0]

	host := NewTestHost(svc, dataDir)
	mgr.SetHost(host)

	if actions := host.InspectorPluginActions(item); len(actions) != 0 {
		t.Fatalf("expected 0 inspector actions when plugin is disabled, got %+v", actions)
	}

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		host.BindScope(cx)
		return nsgocore.Dynamic(func(_ *nsgocore.Scope) nsgocore.Node {
			_ = host.PluginVersion()
			actions := host.InspectorPluginActions(item)
			if len(actions) == 0 {
				return nsgocore.View{TestID: "no-plugin-actions", Style: nsgocore.Style{Height: nsgocore.Pt(24)}}
			}
			return nsgocore.View{TestID: "inspector-plugin-" + actions[0].PluginID + "-" + actions[0].ActionID, Style: nsgocore.Style{Height: nsgocore.Pt(24)}}
		})
	}, nsgotest.Size(400, 200))

	app.Find("id:no-plugin-actions")
	if app.Exists("id:inspector-plugin-test.retouch-edit") {
		t.Fatalf("disabled plugin button must not render in inspector")
	}

	if err := svc.SetPluginEnabled("test.retouch", true); err != nil {
		t.Fatalf("SetPluginEnabled(true): %v", err)
	}
	app.Settle()
	app.Find("id:inspector-plugin-test.retouch-edit")

	if err := svc.SetPluginEnabled("test.retouch", false); err != nil {
		t.Fatalf("SetPluginEnabled(false): %v", err)
	}
	app.Settle()
	app.Find("id:no-plugin-actions")
	if app.Exists("id:inspector-plugin-test.retouch-edit") {
		t.Fatalf("disabled plugin button must disappear immediately after disabling")
	}
}

func TestPluginGridDetailPermissionsAndUninstall(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)

	pDir := filepath.Join(dataDir, "plugins", "test.config-plugin")
	if err := os.MkdirAll(filepath.Join(pDir, "ui"), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	manifestJSON := `{
		"id": "test.config-plugin",
		"name": "Config Plugin",
		"version": "1.2.3",
		"author": "Bowerbird",
		"description": "Configurable plugin with permissions.",
		"kind": "action",
		"permissions": {
			"network": ["api.example.com"],
			"assets": ["read", "write"]
		},
		"settings": [
			{ "key": "apiKey", "label": "API Key", "placeholder": "sk-..." }
		],
		"ui": {
			"windows": [{ "id": "main", "title": "Open", "entry": "ui/index.html" }]
		}
	}`
	if err := os.WriteFile(filepath.Join(pDir, "plugin.json"), []byte(manifestJSON), 0o644); err != nil {
		t.Fatalf("WriteFile plugin.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pDir, "ui", "index.html"), []byte("<h1>ok</h1>"), 0o644); err != nil {
		t.Fatalf("WriteFile index.html: %v", err)
	}

	mgr := core.NewLibraryManager()
	t.Cleanup(func() { _ = mgr.CloseLibrary() })
	svc := core.NewService(mgr)
	core.AttachManager(svc, mgr)
	if _, err := svc.CreateLibrary(filepath.Join(dataDir, "lib"), "Test"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	mgr.SetHost(host)
	host.pluginHost.RegisterBuiltin(plugin.Manifest{
		ID:      "builtin.video",
		Name:    "Video Player",
		Version: "2.0.0",
		Kind:    "preview",
		Native:  "video",
		Builtin: true,
	})
	tr := i18n.New("en")

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		pluginsSig := nsgocore.NewSignalFunc(cx, []core.InstalledPlugin{
			{
				ID:          "builtin.video",
				Name:        "Video Player",
				Version:     "2.0.0",
				Description: "Built-in video player",
				Enabled:     true,
			},
		}, nil)
		if list, err := svc.ListInstalledPlugins(); err == nil {
			pluginsSig.Set(append(pluginsSig.Get(), list...))
		}
		stateTick := nsgocore.NewSignal(cx, 0)
		selectedPluginID := nsgocore.NewSignal(cx, "")
		uninstallTarget := nsgocore.NewSignalFunc[*core.InstalledPlugin](cx, nil, nil)
		dropStatus := nsgocore.NewSignal(cx, pluginDropStatus{})

		return nsgocore.View{
			Style: nsgocore.Style{Padding: nsgocore.All(16), Gap: 12},
			Children: []nsgocore.Node{
				nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
					return renderPluginsSection(cx, host, svc, tr, pluginsSig, selectedPluginID, uninstallTarget, dropStatus, stateTick)
				}),
				renderPluginUninstallDialog(cx, host, svc, tr, pluginsSig, selectedPluginID, uninstallTarget, stateTick),
			},
		}
	}, nsgotest.Size(800, 1200))

	app.Find("id:plugins-grid")
	app.Find("id:plugins-tab-discover")
	app.Find("id:plugins-tab-installed")
	app.Find("id:plugins-tab-builtin")
	app.Find("id:settings-rescan-plugins")
	app.Find("id:plugins-custom-btn")
	app.Find("id:plugin-card-builtin.video")
	app.Find("id:plugin-card-test.config-plugin")
	app.Press("id:plugin-card-more-builtin.video")
	app.Settle()
	app.Find("id:plugin-card-uninstall-builtin.video")
	app.Press("id:plugin-card-more-builtin.video")
	app.Settle()
	app.Press("id:plugin-card-more-test.config-plugin")
	app.Settle()
	app.Find("id:plugin-card-uninstall-test.config-plugin")
	app.Press("id:plugin-card-more-test.config-plugin")
	app.Settle()
	if app.Exists("id:plugin-grant-test.config-plugin-network") {
		t.Fatalf("permissions must not be rendered inline in plugin grid")
	}
	if app.Exists("id:plugin-setting-test.config-plugin-apiKey") {
		t.Fatalf("settings must not be rendered inline in plugin grid")
	}

	app.Press("id:plugins-tab-discover")
	app.Settle()
	app.Find("id:plugins-discover-empty")
	app.Press("id:plugins-tab-builtin")
	app.Settle()
	app.Find("id:plugin-card-builtin.video")
	if app.Exists("id:plugin-card-test.config-plugin") {
		t.Fatalf("non-builtin plugin must not appear in builtin tab")
	}
	app.Press("id:plugins-tab-installed")
	app.Settle()

	app.Press("id:plugins-custom-btn")
	app.Settle()
	app.Find("id:custom-plugin-dialog")
	app.Find("id:custom-plugin-open-dir")
	app.Find("id:custom-plugin-refresh")
	app.Press("id:custom-plugin-tab-url")
	app.Settle()
	app.Find("id:custom-plugin-url-input")
	app.Press("id:custom-plugin-close")
	app.Settle()

	app.Press("id:plugin-card-test.config-plugin")
	app.Find("id:plugin-detail-view")
	app.Find("id:plugin-detail-test.config-plugin")
	app.Find("id:plugin-detail-permissions-test.config-plugin")
	app.Find("id:plugin-detail-settings-test.config-plugin")

	for _, capName := range []string{"network", "assets.read", "assets.write"} {
		if host.pluginHost.HasUIGrant("test.config-plugin", capName) {
			t.Fatalf("expected %s to start ungranted", capName)
		}
		app.Press("id:plugin-grant-test.config-plugin-" + capName)
		if !host.pluginHost.HasUIGrant("test.config-plugin", capName) {
			t.Fatalf("expected %s to be granted after pressing checkbox in detail view", capName)
		}
	}

	app.Press("id:plugin-detail-toggle-test.config-plugin")
	for _, capName := range []string{"network", "assets.read", "assets.write"} {
		if !host.pluginHost.UIGranted("test.config-plugin", capName) {
			t.Fatalf("expected %s UIGranted to be true once enabled", capName)
		}
	}

	app.Type("id:plugin-setting-test.config-plugin-apiKey", "sk-detail-secret")
	if got := host.pluginHost.GetSetting("test.config-plugin", "apiKey"); got != "sk-detail-secret" {
		t.Fatalf("GetSetting(apiKey) = %q, want sk-detail-secret", got)
	}

	app.Press("id:plugin-detail-back")
	app.Find("id:plugins-grid")

	app.Press("id:plugin-card-test.config-plugin")
	app.Find("id:plugin-detail-view")
	app.Press("id:plugin-detail-uninstall-test.config-plugin")
	app.Find("id:plugin-uninstall-dialog")
	app.Press("id:plugin-uninstall-confirm")

	if app.Exists("id:plugin-detail-view") {
		t.Fatalf("expected detail view to close after uninstalling active plugin")
	}
	if app.Exists("id:plugin-card-test.config-plugin") {
		t.Fatalf("uninstalled plugin card should be removed from grid")
	}
	if _, ok := host.pluginHost.Get("test.config-plugin"); ok {
		t.Fatalf("uninstalled plugin should be removed from pluginHost")
	}
	if _, err := os.Stat(pDir); !os.IsNotExist(err) {
		t.Fatalf("expected plugin directory %s to be deleted, stat err=%v", pDir, err)
	}

	app.Press("id:plugin-card-more-builtin.video")
	app.Settle()
	app.Press("id:plugin-card-uninstall-builtin.video")
	app.Find("id:plugin-uninstall-dialog")
	app.Press("id:plugin-uninstall-confirm")
	if app.Exists("id:plugin-card-builtin.video") {
		t.Fatalf("uninstalled builtin plugin card should be removed from grid")
	}
	if _, ok := host.pluginHost.Get("builtin.video"); ok {
		t.Fatalf("uninstalled builtin plugin should be removed from pluginHost")
	}
}

func TestDropFolderInstallsPlugin(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)

	mgr := core.NewLibraryManager()
	t.Cleanup(func() { _ = mgr.CloseLibrary() })
	svc := core.NewService(mgr)
	core.AttachManager(svc, mgr)
	if _, err := svc.CreateLibrary(filepath.Join(dataDir, "lib"), "Test"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	mgr.SetHost(host)
	host.pluginHost.RegisterBuiltin(plugin.Manifest{
		ID:      "builtin.video",
		Name:    "Video Player",
		Version: "2.0.0",
		Kind:    "preview",
		Native:  "video",
		Builtin: true,
	})
	tr := i18n.New("en")

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		pluginsSig := nsgocore.NewSignalFunc[[]core.InstalledPlugin](cx, nil, nil)
		if list, err := svc.ListInstalledPlugins(); err == nil {
			pluginsSig.Set(list)
		}
		stateTick := nsgocore.NewSignal(cx, 0)
		selectedPluginID := nsgocore.NewSignal(cx, "")
		uninstallTarget := nsgocore.NewSignalFunc[*core.InstalledPlugin](cx, nil, nil)
		dropStatus := nsgocore.NewSignal(cx, pluginDropStatus{})

		return nsgocore.View{
			Style: nsgocore.Style{Padding: nsgocore.All(16), Gap: 12},
			Children: []nsgocore.Node{
				nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
					return renderPluginsSection(cx, host, svc, tr, pluginsSig, selectedPluginID, uninstallTarget, dropStatus, stateTick)
				}),
			},
		}
	}, nsgotest.Size(800, 800))

	devDir := filepath.Join(t.TempDir(), "my-dev-plugin")
	if err := os.MkdirAll(filepath.Join(devDir, "ui"), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	manifestJSON := `{
		"id": "dev.local-plugin",
		"name": "Dev Local Plugin",
		"version": "0.1.0",
		"author": "Dev",
		"kind": "action",
		"ui": {
			"windows": [{ "id": "main", "title": "Dev Tool", "entry": "ui/index.html" }]
		}
	}`
	if err := os.WriteFile(filepath.Join(devDir, "plugin.json"), []byte(manifestJSON), 0o644); err != nil {
		t.Fatalf("WriteFile plugin.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(devDir, "ui", "index.html"), []byte("<h1>dev</h1>"), 0o644); err != nil {
		t.Fatalf("WriteFile index.html: %v", err)
	}

	app.DropFiles("id:plugins-drop-zone", "file://"+devDir)

	app.Find("id:plugins-drop-status")
	app.Find("id:plugin-card-dev.local-plugin")

	pl, ok := host.pluginHost.Get("dev.local-plugin")
	if !ok {
		t.Fatalf("expected dropped plugin to be loaded in pluginHost")
	}
	if !pl.Enabled {
		t.Fatalf("expected dropped dev plugin to be enabled by default")
	}

	badDir := filepath.Join(t.TempDir(), "not-a-plugin")
	if err := os.MkdirAll(badDir, 0o755); err != nil {
		t.Fatalf("MkdirAll badDir: %v", err)
	}
	app.DropFiles("id:plugins-drop-zone", badDir)
	app.Find("id:plugins-drop-status")
}

func TestPluginRefreshUsesToastInSettingsView(t *testing.T) {
	mgr, svc, dataDir := setupIsolatedService(t)
	if _, err := mgr.CreateLibrary(filepath.Join(dataDir, "lib"), "Test"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	mgr.SetHost(host)
	ws := NewWorkspace(host, svc)
	ws.DismissWelcome()

	settingsApp := nsgotest.Start(t, SettingsView(host, ws), nsgotest.Size(960, 680))
	settingsApp.Press("id:settings-nav-plugins")
	settingsApp.Press("id:settings-rescan-plugins")

	if settingsApp.Exists("id:plugins-drop-status") {
		t.Fatal("expected plugins-drop-status not to render inline in SettingsView")
	}
	toast := settingsApp.Find("id:toast-1")
	if toast == nil {
		t.Fatal("expected toast-1 to appear after refreshing plugins")
	}
}

func TestPluginWindowShellFollowsLayoutAndDragBar(t *testing.T) {
	mgr, svc, dataDir := setupIsolatedService(t)
	if _, err := mgr.CreateLibrary(filepath.Join(dataDir, "lib"), "Test"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	pDir := filepath.Join(dataDir, "plugins", "test.remote")
	if err := os.MkdirAll(pDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	manifestJSON := `{
		"id": "test.remote",
		"name": "Remote Collector",
		"version": "1.0.0",
		"kind": "action",
		"ui": {
			"windows": [{ "id": "browse", "title": "Browse", "url": "https://example.com/board", "interceptDownloads": true }]
		}
	}`
	if err := os.WriteFile(filepath.Join(pDir, "plugin.json"), []byte(manifestJSON), 0o644); err != nil {
		t.Fatalf("WriteFile plugin.json: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	mgr.SetHost(host)
	host.pluginHost.SetEnabled("test.remote", true)
	pl, ok := host.pluginHost.Get("test.remote")
	if !ok {
		t.Fatal("expected plugin test.remote to load")
	}

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		host.BindScope(cx)
		sess := newPluginWindowSession(cx, host, pl, pluginWindowKey(pl.Manifest.ID), pl.Manifest.UI.Windows[0], core.Item{})
		return renderPluginWindow(cx, host, pl, sess)
	}, nsgotest.Size(1040, 700))

	dragBar := app.FindMounted("id:plugin-window-drag-bar")
	if dragBar.Props.WindowDrag != nsgocore.WindowDragOn {
		t.Fatalf("drag bar WindowDrag = %v, want WindowDragOn", dragBar.Props.WindowDrag)
	}
	toggleBtn := app.FindMounted("id:plugin-window-toggle-sidebar")
	if toggleBtn.Props.WindowDrag != nsgocore.WindowDragOff {
		t.Fatalf("toggle button WindowDrag = %v, want WindowDragOff", toggleBtn.Props.WindowDrag)
	}
	app.Find("id:plugin-window-drag-bar")
	app.Find("id:plugin-window-reload")
	if app.Exists("id:plugin-window-origin-pill") {
		t.Fatal("expected origin pill removed from top bar")
	}
	if app.Exists("id:plugin-window-external") {
		t.Fatal("expected external browser button removed from top bar")
	}
	if app.Exists("id:plugin-window-action-bar") {
		t.Fatal("expected bottom action bar removed")
	}
	if app.Exists("id:plugin-window-library-chip") {
		t.Fatal("expected library chip removed with bottom action bar")
	}
	if app.Exists("id:plugin-window-intercept-toggle") {
		t.Fatal("expected intercept toggle removed from bottom bar")
	}

	if app.Exists("id:plugin-window-framed-card") {
		t.Fatal("expected no framed card in plain layout")
	}

	app.Post(func() {
		p := host.prefs.Get()
		p.ShellLayout = ShellLayoutFramed
		p.ExperimentalInsetUI = false
		host.prefs.Set(p)
	})
	app.Settle()
	app.Find("id:plugin-window-framed-card")

	app.Post(func() {
		p := host.prefs.Get()
		p.ShellLayout = ShellLayoutInset
		p.ExperimentalInsetUI = true
		host.prefs.Set(p)
	})
	app.Settle()
	if app.Exists("id:plugin-window-framed-card") {
		t.Fatal("expected no framed card in inset layout")
	}
	sheet := app.FindMounted("id:plugin-window-sheet")
	if sheet.Style.CornerRadius != pluginWindowSheetRadius {
		t.Fatalf("inset sheet CornerRadius = %v, want %v", sheet.Style.CornerRadius, pluginWindowSheetRadius)
	}
}

func TestPluginWindowMergesTabsPinsAndCollapsesRail(t *testing.T) {
	mgr, svc, dataDir := setupIsolatedService(t)
	if _, err := mgr.CreateLibrary(filepath.Join(dataDir, "lib"), "Test"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	pDir := filepath.Join(dataDir, "plugins", "test.collector")
	if err := os.MkdirAll(pDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	manifestJSON := `{
		"id": "test.collector",
		"name": "Collector",
		"version": "1.0.0",
		"kind": "action",
		"ui": {
			"windows": [
				{ "id": "home", "title": "Discover", "url": "https://example.com/discover", "interceptDownloads": true },
				{ "id": "inbox", "title": "Inbox", "url": "https://example.com/inbox", "interceptDownloads": true }
			]
		}
	}`
	if err := os.WriteFile(filepath.Join(pDir, "plugin.json"), []byte(manifestJSON), 0o644); err != nil {
		t.Fatalf("WriteFile plugin.json: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	mgr.SetHost(host)
	host.pluginHost.SetEnabled("test.collector", true)
	pl, ok := host.pluginHost.Get("test.collector")
	if !ok {
		t.Fatal("expected plugin test.collector to load")
	}

	var sess *pluginWindowSession
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		host.BindScope(cx)
		sess = newPluginWindowSession(cx, host, pl, pluginWindowKey(pl.Manifest.ID), pl.Manifest.UI.Windows[0], core.Item{})
		return renderPluginWindow(cx, host, pl, sess)
	}, nsgotest.Size(1040, 700))

	app.Find("id:plugin-window-sidebar")
	app.Find("id:plugin-tab-tab-1")
	if app.Exists("id:plugin-tabs-pinned") {
		t.Fatal("expected no pinned section initially")
	}
	if app.Exists("id:plugin-window-new-tab") {
		t.Fatal("expected new tab button removed from sidebar")
	}
	if app.Exists("id:plugin-window-settings") {
		t.Fatal("expected settings button removed from sidebar footer")
	}

	app.Post(func() { sess.addTab(sess.scope(), pl.Manifest.UI.Windows[1], core.Item{}) })
	app.Settle()
	app.Find("id:plugin-tab-tab-2")
	if got := len(sess.tabs.Get()); got != 2 {
		t.Fatalf("tabs len = %d, want 2", got)
	}
	if got := sess.activeTabID.Get(); got != "tab-2" {
		t.Fatalf("activeTabID = %q, want tab-2", got)
	}

	app.Post(func() { sess.togglePinTab("tab-1") })
	app.Settle()
	app.Find("id:plugin-tabs-pinned")

	app.Press("id:plugin-window-toggle-sidebar")
	app.Advance(appui.PanelSlideDuration)
	app.Settle()
	if got := app.Find("id:plugin-window-sidebar-slot").Bounds().Size.Width; got != pluginWindowRailWidth {
		t.Fatalf("collapsed slot width = %v, want %v", got, pluginWindowRailWidth)
	}
	for _, mode := range []struct {
		layout string
		inset  bool
	}{
		{ShellLayoutPlain, false},
		{ShellLayoutFramed, false},
		{ShellLayoutInset, true},
	} {
		m := mode
		app.Post(func() {
			p := host.prefs.Get()
			p.ShellLayout = m.layout
			p.ExperimentalInsetUI = m.inset
			host.prefs.Set(p)
		})
		app.Settle()
		row := app.Find("id:plugin-tab-tab-2")
		icon := app.Find("id:plugin-tab-icon-tab-2")
		rb := row.Bounds()
		ib := icon.Bounds()
		leftIn := ib.Origin.X - rb.Origin.X
		rightIn := (rb.Origin.X + rb.Size.Width) - (ib.Origin.X + ib.Size.Width)
		if leftIn != rightIn {
			t.Fatalf("%s collapsed icon padding asymmetric: left=%v right=%v (row=%+v icon=%+v)", m.layout, leftIn, rightIn, rb, ib)
		}
		if rb.Size.Width != rb.Size.Height {
			t.Fatalf("%s collapsed tab row not square: %+v", m.layout, rb.Size)
		}
		if m.layout == ShellLayoutInset {
			sheet := app.Find("id:plugin-window-sheet").Bounds()
			leftOut := rb.Origin.X
			rightOut := sheet.Origin.X - (rb.Origin.X + rb.Size.Width)
			if leftOut != rightOut {
				t.Fatalf("inset outer gap asymmetric: left=%v right=%v (row=%+v sheet=%+v)", leftOut, rightOut, rb, sheet)
			}
		}
	}
	app.Post(func() {
		p := host.prefs.Get()
		p.ShellLayout = ShellLayoutPlain
		p.ExperimentalInsetUI = false
		host.prefs.Set(p)
	})
	app.Settle()
	app.Find("id:plugin-tab-tab-1")
	app.Find("id:plugin-tab-icon-tab-1")
	app.Find("id:plugin-tab-tab-2")
	app.Find("id:plugin-tab-icon-tab-2")
	if app.Exists("id:plugin-rail-new-tab") {
		t.Fatal("expected new tab button removed from collapsed rail")
	}
	if app.Exists("id:plugin-window-settings") {
		t.Fatal("expected settings button removed from collapsed rail")
	}

	app.Post(func() { sess.addTab(sess.scope(), pl.Manifest.UI.Windows[0], core.Item{}) })
	app.Settle()
	app.Find("id:plugin-tab-tab-3")
	app.Find("id:plugin-tab-icon-tab-3")
	if got := len(sess.tabs.Get()); got != 3 {
		t.Fatalf("tabs len after add = %d, want 3", got)
	}

	app.Press("id:plugin-window-toggle-sidebar")
	app.Advance(appui.PanelSlideDuration)
	app.Settle()
	app.Find("id:plugin-window-sidebar")
	app.Press("id:plugin-tab-close-tab-3")
	app.Settle()
	if got := len(sess.tabs.Get()); got != 2 {
		t.Fatalf("tabs len after close = %d, want 2", got)
	}
	if got := sess.activeTabID.Get(); got != "tab-2" {
		t.Fatalf("activeTabID after closing tab-3 = %q, want tab-2", got)
	}
}

func TestPluginWindowSidebarMotionAndDragResize(t *testing.T) {
	mgr, svc, dataDir := setupIsolatedService(t)
	if _, err := mgr.CreateLibrary(filepath.Join(dataDir, "lib"), "Test"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	pDir := filepath.Join(dataDir, "plugins", "test.resize")
	if err := os.MkdirAll(pDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	manifestJSON := `{
		"id": "test.resize",
		"name": "Resize Plugin",
		"version": "1.0.0",
		"kind": "action",
		"ui": {
			"windows": [{ "id": "main", "title": "Main", "url": "https://example.com/app" }]
		}
	}`
	if err := os.WriteFile(filepath.Join(pDir, "plugin.json"), []byte(manifestJSON), 0o644); err != nil {
		t.Fatalf("WriteFile plugin.json: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	mgr.SetHost(host)
	host.pluginHost.SetEnabled("test.resize", true)
	pl, ok := host.pluginHost.Get("test.resize")
	if !ok {
		t.Fatal("expected plugin test.resize to load")
	}

	var sess *pluginWindowSession
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		host.BindScope(cx)
		sess = newPluginWindowSession(cx, host, pl, pluginWindowKey(pl.Manifest.ID), pl.Manifest.UI.Windows[0], core.Item{})
		return renderPluginWindow(cx, host, pl, sess)
	}, nsgotest.Size(1040, 700))

	handle := app.FindMounted("id:plugin-window-sidebar-resize")
	if handle.Style.Cursor != nsgocore.CursorColResize {
		t.Fatalf("resize handle cursor = %v, want CursorColResize", handle.Style.Cursor)
	}
	if got := sess.sidebarWidth.Get(); got != pluginWindowSidebarWidth {
		t.Fatalf("initial sidebarWidth = %v, want %v", got, pluginWindowSidebarWidth)
	}

	app.Post(func() {
		p := host.prefs.Get()
		p.MotionMode = MotionEnabled
		host.prefs.Set(p)
	})
	app.Settle()

	app.Press("id:plugin-window-toggle-sidebar")
	app.Advance(appui.PanelSlideDuration / 2)
	app.Settle()
	midW := app.Find("id:plugin-window-sidebar-slot").Bounds().Size.Width
	if midW <= pluginWindowRailWidth || midW >= pluginWindowSidebarWidth {
		t.Fatalf("mid-animation slot width with MotionEnabled = %v, want between %v and %v", midW, pluginWindowRailWidth, pluginWindowSidebarWidth)
	}
	app.Advance(time.Millisecond + appui.PanelSlideDuration)
	app.Settle()
	if got := app.Find("id:plugin-window-sidebar-slot").Bounds().Size.Width; got != pluginWindowRailWidth {
		t.Fatalf("collapsed slot width after MotionEnabled = %v, want %v", got, pluginWindowRailWidth)
	}

	app.Press("id:plugin-window-toggle-sidebar")
	app.Advance(time.Millisecond + appui.PanelSlideDuration)
	app.Settle()

	app.Post(func() {
		p := host.prefs.Get()
		p.MotionMode = MotionReduced
		host.prefs.Set(p)
	})
	app.Settle()

	app.Press("id:plugin-window-toggle-sidebar")
	app.Settle()
	slot := app.Find("id:plugin-window-sidebar-slot")
	if got := slot.Bounds().Size.Width; got != pluginWindowRailWidth {
		t.Fatalf("collapsed slot width with MotionReduced = %v, want %v", got, pluginWindowRailWidth)
	}

	app.Press("id:plugin-window-toggle-sidebar")
	app.Settle()
	slot = app.Find("id:plugin-window-sidebar-slot")
	if got := slot.Bounds().Size.Width; got != pluginWindowSidebarWidth {
		t.Fatalf("expanded slot width with MotionReduced = %v, want %v", got, pluginWindowSidebarWidth)
	}

	app.Post(func() {
		sess.sidebarWidth.Set(clampPluginSidebarWidth(500))
		host.UpdatePrefs(func(p *Prefs) {
			p.PluginSidebarWidth = float64(sess.sidebarWidth.Get())
		})
	})
	app.Settle()
	if got := sess.sidebarWidth.Get(); got != pluginWindowSidebarMaxWidth {
		t.Fatalf("clamped max sidebarWidth = %v, want %v", got, pluginWindowSidebarMaxWidth)
	}
	if got := host.prefs.Get().PluginSidebarWidth; got != float64(pluginWindowSidebarMaxWidth) {
		t.Fatalf("persisted PluginSidebarWidth = %v, want %v", got, pluginWindowSidebarMaxWidth)
	}

	app.Post(func() {
		sess.sidebarWidth.Set(clampPluginSidebarWidth(80))
		host.UpdatePrefs(func(p *Prefs) {
			p.PluginSidebarWidth = float64(sess.sidebarWidth.Get())
		})
	})
	app.Settle()
	if got := sess.sidebarWidth.Get(); got != pluginWindowSidebarMinWidth {
		t.Fatalf("clamped min sidebarWidth = %v, want %v", got, pluginWindowSidebarMinWidth)
	}

	app.Drag("id:plugin-window-sidebar-resize", nsgocore.Point{X: 90, Y: 0})
	app.Settle()
	if got := sess.sidebarWidth.Get(); got != pluginWindowSidebarMinWidth+90 {
		t.Fatalf("dragged sidebarWidth = %v, want %v", got, pluginWindowSidebarMinWidth+90)
	}
}

func TestPluginWindowRemoteVsLocalChromeAndActionBar(t *testing.T) {
	mgr, svc, dataDir := setupIsolatedService(t)
	if _, err := mgr.CreateLibrary(filepath.Join(dataDir, "lib"), "Test"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	pDir := filepath.Join(dataDir, "plugins", "test.local")
	if err := os.MkdirAll(filepath.Join(pDir, "ui"), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	manifestJSON := `{
		"id": "test.local",
		"name": "Local Palette",
		"version": "1.0.0",
		"kind": "action",
		"ui": {
			"windows": [{ "id": "palette", "title": "Palette", "entry": "ui/index.html" }]
		}
	}`
	if err := os.WriteFile(filepath.Join(pDir, "plugin.json"), []byte(manifestJSON), 0o644); err != nil {
		t.Fatalf("WriteFile plugin.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pDir, "ui", "index.html"), []byte("<h1>palette</h1>"), 0o644); err != nil {
		t.Fatalf("WriteFile index.html: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	mgr.SetHost(host)
	host.pluginHost.SetEnabled("test.local", true)
	pl, ok := host.pluginHost.Get("test.local")
	if !ok {
		t.Fatal("expected plugin test.local to load")
	}

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		host.BindScope(cx)
		sess := newPluginWindowSession(cx, host, pl, pluginWindowKey(pl.Manifest.ID), pl.Manifest.UI.Windows[0], core.Item{})
		return renderPluginWindow(cx, host, pl, sess)
	}, nsgotest.Size(1040, 700))

	app.Find("id:plugin-window-reload")
	if app.Exists("id:plugin-window-origin-pill") {
		t.Fatal("expected origin pill removed for local entry plugin")
	}
	if app.Exists("id:plugin-window-back") {
		t.Fatal("expected back button hidden for local entry plugin")
	}
	if app.Exists("id:plugin-window-forward") {
		t.Fatal("expected forward button hidden for local entry plugin")
	}
	if app.Exists("id:plugin-window-external") {
		t.Fatal("expected external link button hidden for local entry plugin")
	}
	if app.Exists("id:plugin-window-action-bar") {
		t.Fatal("expected bottom action bar removed")
	}
}

func TestPluginWindowWebViewNotRemountedOnUnrelatedPrefsChange(t *testing.T) {
	mgr, svc, dataDir := setupIsolatedService(t)
	if _, err := mgr.CreateLibrary(filepath.Join(dataDir, "lib"), "Test"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	pDir := filepath.Join(dataDir, "plugins", "test.remote")
	if err := os.MkdirAll(pDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	manifestJSON := `{
		"id": "test.remote",
		"name": "Remote Collector",
		"version": "1.0.0",
		"kind": "action",
		"ui": {
			"windows": [{ "id": "browse", "title": "Browse", "url": "https://example.com/board" }]
		}
	}`
	if err := os.WriteFile(filepath.Join(pDir, "plugin.json"), []byte(manifestJSON), 0o644); err != nil {
		t.Fatalf("WriteFile plugin.json: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	mgr.SetHost(host)
	host.pluginHost.SetEnabled("test.remote", true)
	pl, ok := host.pluginHost.Get("test.remote")
	if !ok {
		t.Fatal("expected plugin test.remote to load")
	}

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		host.BindScope(cx)
		sess := newPluginWindowSession(cx, host, pl, pluginWindowKey(pl.Manifest.ID), pl.Manifest.UI.Windows[0], core.Item{})
		return renderPluginWindow(cx, host, pl, sess)
	}, nsgotest.Size(1040, 700))

	initialWebID := app.FindMounted("id:plugin-window-webview").ID
	initialSheetID := app.FindMounted("id:plugin-window-sheet").ID
	initialSidebarID := app.FindMounted("id:plugin-window-sidebar").ID

	host.UpdatePrefs(func(p *Prefs) { p.SidebarOpen = !p.SidebarOpen })
	app.Settle()

	if got := app.FindMounted("id:plugin-window-webview").ID; got != initialWebID {
		t.Fatalf("plugin-window-webview remounted on SidebarOpen toggle: got node %d, want %d", got, initialWebID)
	}
	if got := app.FindMounted("id:plugin-window-sheet").ID; got != initialSheetID {
		t.Fatalf("plugin-window-sheet remounted on SidebarOpen toggle: got node %d, want %d", got, initialSheetID)
	}
	if got := app.FindMounted("id:plugin-window-sidebar").ID; got != initialSidebarID {
		t.Fatalf("plugin-window-sidebar remounted on SidebarOpen toggle: got node %d, want %d", got, initialSidebarID)
	}

	host.UpdatePrefs(func(p *Prefs) {
		p.InspectorOpen = !p.InspectorOpen
		p.SidebarWidth = 280
		p.RowHeight = 260
	})
	app.Settle()

	if got := app.FindMounted("id:plugin-window-webview").ID; got != initialWebID {
		t.Fatalf("plugin-window-webview remounted on unrelated prefs update: got node %d, want %d", got, initialWebID)
	}

	host.UpdatePrefs(func(p *Prefs) {
		p.ShellLayout = ShellLayoutInset
		p.ExperimentalInsetUI = true
	})
	app.Settle()

	if got := app.FindMounted("id:plugin-window-webview").ID; got != initialWebID {
		t.Fatalf("plugin-window-webview remounted when switching plain to inset: got node %d, want %d", got, initialWebID)
	}
}

func TestPluginWindowDownloadTargetsActiveFolder(t *testing.T) {
	mgr, svc, dataDir := setupIsolatedService(t)
	if _, err := mgr.CreateLibrary(filepath.Join(dataDir, "lib"), "Test"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	folderA, err := svc.CreateFolder("Folder A", "")
	if err != nil {
		t.Fatalf("CreateFolder A: %v", err)
	}
	folderB, err := svc.CreateFolder("Folder B", "")
	if err != nil {
		t.Fatalf("CreateFolder B: %v", err)
	}
	pDir := filepath.Join(dataDir, "plugins", "test.remote")
	if err := os.MkdirAll(pDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	manifestJSON := `{
		"id": "test.remote",
		"name": "Remote Collector",
		"version": "1.0.0",
		"kind": "action",
		"ui": {
			"windows": [{ "id": "browse", "title": "Browse", "url": "https://example.com/board", "interceptDownloads": true }]
		}
	}`
	if err := os.WriteFile(filepath.Join(pDir, "plugin.json"), []byte(manifestJSON), 0o644); err != nil {
		t.Fatalf("WriteFile plugin.json: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	mgr.SetHost(host)
	host.pluginHost.SetEnabled("test.remote", true)
	pl, ok := host.pluginHost.Get("test.remote")
	if !ok {
		t.Fatal("expected plugin test.remote to load")
	}

	ws := host.ensureMainWorkspace()
	var sess *pluginWindowSession
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		host.BindScope(cx)
		ws.Bind(cx)
		sess = newPluginWindowSession(cx, host, pl, pluginWindowKey(pl.Manifest.ID), pl.Manifest.UI.Windows[0], core.Item{})
		return nsgocore.View{}
	}, nsgotest.Size(800, 600))

	tabID := sess.activeTabID.Get()
	waitForItems := func(want int) []core.Item {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			app.Settle()
			items, err := svc.GetItems("", "newest")
			if err == nil && len(items) >= want {
				return items
			}
			time.Sleep(10 * time.Millisecond)
		}
		items, _ := svc.GetItems("", "newest")
		t.Fatalf("GetItems count = %d, want %d", len(items), want)
		return nil
	}

	imgDir := t.TempDir()
	pRoot := writeTestPNG(t, imgDir, "root-dl.png", 24, 24, color.RGBA{200, 80, 60, 255})
	pFolderA := writeTestPNG(t, imgDir, "folder-a-dl.png", 24, 24, color.RGBA{60, 180, 90, 255})
	pTrash := writeTestPNG(t, imgDir, "trash-view-dl.png", 24, 24, color.RGBA{90, 120, 220, 255})

	app.Post(func() {
		ws.Navigate(NavAll, "")
		handlePluginWindowDownload(host, sess, tabID, nsgocore.WebDownload{
			State: nsgocore.WebDownloadFinished,
			Path:  pRoot,
		})
	})
	items := waitForItems(1)
	if len(items[0].Folders) != 0 {
		t.Fatalf("root download folders = %v, want empty", items[0].Folders)
	}

	app.Post(func() {
		ws.Navigate(NavFolder, folderA.ID)
		handlePluginWindowDownload(host, sess, tabID, nsgocore.WebDownload{
			State: nsgocore.WebDownloadFinished,
			Path:  pFolderA,
		})
	})
	items = waitForItems(2)
	var itemA *core.Item
	for i := range items {
		if items[i].Name == "folder-a-dl" {
			itemA = &items[i]
			break
		}
	}
	if itemA == nil || !slices.Contains(itemA.Folders, folderA.ID) {
		t.Fatalf("folder download item = %+v, want folders containing %s", itemA, folderA.ID)
	}

	app.Post(func() {
		ws.Navigate(NavFolder, folderB.ID)
		handlePluginWindowDownload(host, sess, tabID, nsgocore.WebDownload{
			State: nsgocore.WebDownloadFinished,
			Path:  pFolderA,
		})
	})
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		app.Settle()
		full, err := svc.GetItem(itemA.ID)
		if err == nil && full != nil && slices.Contains(full.Folders, folderB.ID) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	fullA, err := svc.GetItem(itemA.ID)
	if err != nil || fullA == nil || !slices.Contains(fullA.Folders, folderA.ID) || !slices.Contains(fullA.Folders, folderB.ID) {
		t.Fatalf("duplicate download item folders = %+v, want both %s and %s", fullA, folderA.ID, folderB.ID)
	}

	app.Post(func() {
		ws.Navigate(NavTrash, "")
		handlePluginWindowDownload(host, sess, tabID, nsgocore.WebDownload{
			State: nsgocore.WebDownloadFinished,
			Path:  pTrash,
		})
	})
	items = waitForItems(3)
	var itemTrash *core.Item
	for i := range items {
		if items[i].Name == "trash-view-dl" {
			itemTrash = &items[i]
			break
		}
	}
	if itemTrash == nil || len(itemTrash.Folders) != 0 {
		t.Fatalf("download while viewing trash = %+v, want saved to root with no folders", itemTrash)
	}
}

func TestPluginRailActionShowsInSideRailAndSupportsUnpinAndDisable(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "RailPluginLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	pluginDir := filepath.Join(dataDir, "plugins", "test.google-flow")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "icon.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M4 12h16"/></svg>`), 0o644); err != nil {
		t.Fatalf("write icon.svg: %v", err)
	}
	manifest := `{
		"id": "test.google-flow",
		"name": "Google Flow",
		"version": "0.1.0",
		"kind": "action",
		"icon": "icon.svg",
		"ui": {
			"windows": [
				{"id": "flow", "title": "Google Flow", "url": "https://flow.google.com/", "interceptDownloads": true}
			],
			"rail": [
				{"id": "flow", "type": "window", "title": "Google Flow", "window": "flow", "icon": "icon.svg"}
			]
		}
	}`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin.json: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	host.pluginHost.Scan()
	host.pluginHost.SetEnabled("test.google-flow", true)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 820))
	ws.RefreshAll()
	app.Settle()

	if app.Exists("id:rail-plugin-test.google-flow-flow") {
		t.Fatal("expected newly installed plugin rail icon not to be pinned by default")
	}

	app.Press("id:rail-more-btn")
	app.Settle()
	app.Find("id:rail-item-plugin:test.google-flow:flow")
	app.Press("id:rail-pin-plugin:test.google-flow:flow")
	app.Settle()
	app.Find("id:rail-plugin-test.google-flow-flow")

	app.Press("id:rail-pin-plugin:test.google-flow:flow")
	app.Settle()
	if app.Exists("id:rail-plugin-test.google-flow-flow") {
		t.Fatal("expected plugin rail icon to hide after unpinning")
	}

	app.Press("id:rail-pin-plugin:test.google-flow:flow")
	app.Settle()
	app.Find("id:rail-plugin-test.google-flow-flow")

	app.Post(func() {
		host.pluginHost.SetEnabled("test.google-flow", false)
		host.BumpPluginVersion()
	})
	app.Settle()
	if app.Exists("id:rail-plugin-test.google-flow-flow") {
		t.Fatal("expected disabled plugin rail icon to be removed")
	}
}

func TestRailNativePluginPage_ShowsTemporarilyWhenActive(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "RailTempLib"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	pluginDir := filepath.Join(dataDir, "plugins", "test.temp-rail")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "page.js"), []byte(`export default function() {}`), 0o644); err != nil {
		t.Fatalf("write page.js: %v", err)
	}
	manifest := `{
		"id": "test.temp-rail",
		"name": "Temp Rail",
		"version": "1.0.0",
		"kind": "action",
		"ui": {
			"pages": [
				{"id": "main", "title": "Main Page", "nativeEntry": "page.js"},
				{"id": "hidden", "title": "Hidden Page", "nativeEntry": "page.js"}
			],
			"rail": [
				{"id": "main", "type": "page", "title": "Main Page", "page": "main"}
			]
		}
	}`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write plugin.json: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	host.pluginHost.Scan()
	host.pluginHost.SetEnabled("test.temp-rail", true)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 820))
	ws.RefreshAll()
	app.Settle()

	if app.Exists("id:rail-plugin-test.temp-rail-main") {
		t.Fatal("expected unpinned native page plugin not to appear in sidebar before opening")
	}

	app.Post(func() {
		ws.Navigate(pluginPageNav("test.temp-rail", "main"), "")
	})
	app.Settle()
	app.Find("id:rail-plugin-test.temp-rail-main")

	app.Post(func() {
		ws.Navigate(NavAll, "")
	})
	app.Settle()
	if app.Exists("id:rail-plugin-test.temp-rail-main") {
		t.Fatal("expected temporary native page plugin icon to disappear after navigating away")
	}

	app.Post(func() {
		ws.Navigate(pluginPageNav("test.temp-rail", "hidden"), "")
	})
	app.Settle()
	app.Find("id:rail-plugin-active-test.temp-rail-hidden")

	app.Post(func() {
		ws.Navigate(NavAll, "")
	})
	app.Settle()
	if app.Exists("id:rail-plugin-active-test.temp-rail-hidden") {
		t.Fatal("expected temporary active icon for unrailed native page to disappear after navigating away")
	}
}

func TestPluginWorkspacePage_DoesNotRemountOnSidebarOrInspectorToggle(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "PluginPageLib"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	pDir := filepath.Join(dataDir, "plugins", "test.canvas-stable")
	if err := os.MkdirAll(pDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	manifest := `{
		"id": "test.canvas-stable",
		"name": "Canvas Stable",
		"version": "1.0.0",
		"kind": "action",
		"ui": {
			"pages": [
				{"id": "board", "title": "Board", "mode": "native", "nativeEntry": "native.js", "gpu": true, "floating": true, "sidebar": "left"}
			]
		}
	}`
	nativeJS := `
		module.exports = function mount(ctx) {
			ctx.ui.renderSidebar({ type: "column", children: [{ type: "text", text: "Sidebar" }] });
			ctx.ui.render({ type: "hud", children: [{ type: "panel", position: "bottom-center", children: [{ type: "text", text: "HUD" }] }] });
			return {};
		};
	`
	if err := os.WriteFile(filepath.Join(pDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pDir, "native.js"), []byte(nativeJS), 0o644); err != nil {
		t.Fatalf("write native.js: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	host.pluginHost.Scan()
	host.pluginHost.SetEnabled("test.canvas-stable", true)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 820))
	ws.RefreshAll()
	app.Post(func() {
		ws.Navigate(pluginPageNav("test.canvas-stable", "board"), "")
	})
	app.Settle()

	initialSurfaceID := app.FindMounted("id:plugin-page-test.canvas-stable-board").ID
	initialGPUWrapID := app.FindMounted("id:plugin-page-test.canvas-stable-board-gpu-wrap").ID

	app.Post(func() { ws.ToggleSidebar() })
	app.Settle()
	if got := app.FindMounted("id:plugin-page-test.canvas-stable-board").ID; got != initialSurfaceID {
		t.Fatalf("plugin surface remounted on ToggleSidebar(close): got %d, want %d", got, initialSurfaceID)
	}
	if got := app.FindMounted("id:plugin-page-test.canvas-stable-board-gpu-wrap").ID; got != initialGPUWrapID {
		t.Fatalf("plugin GPU wrap remounted on ToggleSidebar(close): got %d, want %d", got, initialGPUWrapID)
	}

	app.Post(func() { ws.ToggleSidebar() })
	app.Settle()
	if got := app.FindMounted("id:plugin-page-test.canvas-stable-board").ID; got != initialSurfaceID {
		t.Fatalf("plugin surface remounted on ToggleSidebar(open): got %d, want %d", got, initialSurfaceID)
	}

	app.Post(func() { ws.ToggleInspector() })
	app.Settle()
	if got := app.FindMounted("id:plugin-page-test.canvas-stable-board").ID; got != initialSurfaceID {
		t.Fatalf("plugin surface remounted on ToggleInspector: got %d, want %d", got, initialSurfaceID)
	}

	if app.Exists("id:header-resource-picker-btn") {
		t.Fatal("expected header resource picker button removed from top bar")
	}
	app.Post(func() { host.OpenResourcePicker() })
	app.Settle()
	app.Find("id:floating-resource-picker")
	if got := app.FindMounted("id:plugin-page-test.canvas-stable-board").ID; got != initialSurfaceID {
		t.Fatalf("plugin surface remounted on floating resource picker open: got %d, want %d", got, initialSurfaceID)
	}

	var picked []string
	var pickedCtx string
	ws.resourcePicker.SetPickHandler(func(ids []string, ctx string) {
		picked = ids
		pickedCtx = ctx
	})
	ws.resourcePicker.context.Set("subject:s1")
	ws.resourcePicker.emitPick([]string{"item-1"})
	if len(picked) != 1 || picked[0] != "item-1" || pickedCtx != "subject:s1" {
		t.Fatalf("unexpected resource picker emit: ids=%v ctx=%q", picked, pickedCtx)
	}
}

func TestInfiniteCanvasWasmPlugin_MountsHeaderSidebarAndHUD(t *testing.T) {
	wasmSrc := filepath.Join("..", "..", "plugins", "infinite-canvas", "plugin.wasm")
	if _, err := os.Stat(wasmSrc); err != nil {
		t.Skipf("compiled infinite-canvas plugin.wasm not present: %v", err)
	}
	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "CanvasWasmMountLib"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	host.pluginHost.SetLocalDirs(filepath.Join("..", "..", "plugins"))
	host.pluginHost.Scan()
	host.pluginHost.SetEnabled("official.infinite-canvas", true)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 820))
	ws.RefreshAll()
	app.Post(func() {
		ws.Navigate(pluginPageNav("official.infinite-canvas", "canvas"), "")
	})
	app.Settle()

	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		slot := ws.PluginPageUI()
		if slot != nil && slot.Host != nil && slot.Host.HasContent() && slot.Host.HasSidebar() && slot.Host.HasHeaderContent() {
			break
		}
		time.Sleep(40 * time.Millisecond)
		app.Settle()
	}
	slot := ws.PluginPageUI()
	if slot == nil || slot.Host == nil {
		t.Fatal("expected PluginPageUI slot to be mounted")
	}
	if !slot.Host.HasContent() || !slot.Host.HasSidebar() || !slot.Host.HasHeaderContent() {
		t.Fatalf("expected infinite-canvas Wasm plugin to render HUD/sidebar/header: content=%v sidebar=%v header=%v",
			slot.Host.HasContent(), slot.Host.HasSidebar(), slot.Host.HasHeaderContent())
	}
}

func TestSettingsSplit_AIProvidersAndMCP(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, SettingsView(host, ws), nsgotest.Size(1100, 760))
	app.Settle()

	app.Press("id:settings-nav-ai-providers")
	app.Settle()
	app.Find("id:settings-ai-add-openai")

	app.Press("id:settings-ai-add-openai")
	app.Settle()
	app.Find("id:settings-ai-provider-base-url")
	app.Find("id:settings-ai-provider-api-key")

	reg := svc.GetAIProviderRegistry()
	if len(reg.Providers) != 1 || reg.Providers[0].Protocol != core.AIProtocolOpenAI {
		t.Fatalf("expected openai provider registered via Settings UI, got %+v", reg.Providers)
	}

	app.Press("id:settings-nav-mcp")
	app.Settle()
	app.Find("id:settings-mcp-snippet-mode")
}

func TestPluginUI_ASCIIRippleGeneratingOverlay(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	if _, err := svc.CreateLibrary(t.TempDir(), "RippleLib"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	pDir := filepath.Join(dataDir, "plugins", "test.ripple-canvas")
	if err := os.MkdirAll(pDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	manifest := `{
		"id": "test.ripple-canvas",
		"name": "Ripple Canvas",
		"version": "1.0.0",
		"kind": "action",
		"ui": {
			"pages": [
				{"id": "board", "title": "Board", "mode": "native", "nativeEntry": "native.js", "gpu": true, "floating": true}
			]
		}
	}`
	nativeJS := `
		export function mount(ctx) {
			ctx.ui.render({
				type: "hud",
				children: [{
					type: "overlay",
					nodeId: "gen_1",
					worldX: 40,
					worldY: 40,
					worldW: 280,
					worldH: 280,
					radius: 10,
					clip: true,
					pointerEvents: "none",
					children: [{
						type: "asciiRipple",
						nodeId: "gen_1",
						seed: "gen_1|sunset",
						nodeW: 280,
						nodeH: 280
					}]
				}]
			});
			return {};
		}
	`
	if err := os.WriteFile(filepath.Join(pDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pDir, "native.js"), []byte(nativeJS), 0o644); err != nil {
		t.Fatalf("write native.js: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	host.pluginHost.Scan()
	host.pluginHost.SetEnabled("test.ripple-canvas", true)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 820))
	ws.RefreshAll()
	app.Post(func() {
		ws.Navigate(pluginPageNav("test.ripple-canvas", "board"), "")
	})
	app.Settle()

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		slot := ws.PluginPageUI()
		if slot != nil && slot.Host != nil && slot.Host.HasContent() {
			break
		}
		time.Sleep(20 * time.Millisecond)
		app.Settle()
	}

	app.Find("id:plugin-ascii-ripple-gen_1")
	app.Find("id:plugin-ascii-ripple-gen_1-canvas")
}
