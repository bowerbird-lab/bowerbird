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

	// Inspector action should match .png and skip .glb
	pngActions := host.InspectorPluginActions(baseItem)
	if len(pngActions) != 1 || pngActions[0].WindowID != "studio" {
		t.Fatalf("unexpected png inspector actions: %+v", pngActions)
	}
	if glbActions := host.InspectorPluginActions(core.Item{Extension: "glb"}); len(glbActions) != 0 {
		t.Fatalf("expected no actions for .glb, got %+v", glbActions)
	}

	// POST /_api/asset/save must be denied without assets.write grant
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

	// Grant assets.write and test create + page + replace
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

	// Place an external plugin in <UserDataDir>/plugins before startup.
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
	// Pre-seed stale native-plugins.json with enabled=true while installed.json marks it disabled.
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

	// Newly discovered plugin defaults to disabled in installed.json and must not appear.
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

	// Enabling via service emits plugin:changed -> Host syncs -> UI updates reactively.
	if err := svc.SetPluginEnabled("test.retouch", true); err != nil {
		t.Fatalf("SetPluginEnabled(true): %v", err)
	}
	app.Settle()
	app.Find("id:inspector-plugin-test.retouch-edit")

	// Disabling via service emits plugin:changed -> Host syncs -> button disappears immediately.
	if err := svc.SetPluginEnabled("test.retouch", false); err != nil {
		t.Fatalf("SetPluginEnabled(false): %v", err)
	}
	app.Settle()
	app.Find("id:no-plugin-actions")
	if app.Exists("id:inspector-plugin-test.retouch-edit") {
		t.Fatalf("disabled plugin button must disappear immediately after disabling")
	}
}
