package nsapp

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/internal/plugin"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPluginAssetSaveAndInspectorActions(t *testing.T) {
	dir := t.TempDir()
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
	if app.Exists("id:plugin-card-uninstall-builtin.video") {
		t.Fatalf("builtin plugin must not expose uninstall button")
	}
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

	app.Find("id:plugins-empty")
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
