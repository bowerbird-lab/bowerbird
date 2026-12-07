package nsapp

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"bowerbird/core"
	"bowerbird/internal/plugin"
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
	}
}
