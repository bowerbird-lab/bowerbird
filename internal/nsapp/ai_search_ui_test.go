package nsapp

import (
	"testing"

	"bowerbird/core"
	"bowerbird/internal/i18n"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestAISearchPluginSettingsAndWorkspaceControls(t *testing.T) {
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())
	mgr := core.NewLibraryManager()
	svc := core.NewService(mgr)
	libDir := t.TempDir()
	if _, err := svc.CreateLibrary(libDir, "ai-ui-test"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	defer svc.CloseLibrary()

	host := NewTestHost(svc, t.TempDir())
	host.pluginHost.RegisterBuiltin(core.PluginManifest{
		ID:           core.AISearchPluginID,
		Name:         "AI Search",
		Version:      "1.0.0",
		Kind:         "action",
		Native:       "ai-search",
		Capabilities: []string{"search"},
		Extensions:   []string{"jpg", "png"},
	})
	mgr.SetHost(host)
	ws := NewWorkspace(host, svc)

	settingsApp := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		host.OpenPluginSettings(core.AISearchPluginID)
		return SettingsView(host, ws)(cx)
	}, nsgotest.Size(960, 720))
	settingsApp.Settle()

	settingsApp.Find("id:plugin-detail-" + core.AISearchPluginID)
	settingsApp.Find("id:ai-search-plugin-panel")
	settingsApp.Find("id:ai-model-select")
	settingsApp.Find("id:ai-model-mirror-select")
	settingsApp.Find("id:ai-model-proxy-toggle")
	settingsApp.Find("id:ai-model-dir-pick")
	settingsApp.Find("id:ai-index-start")
	settingsApp.Find("id:ai-index-concurrency-select")
	assertNoRawI18nKeys(t, "AISearchPluginSettings", settingsApp.Texts())

	settingsApp.Press("id:ai-model-proxy-toggle")
	settingsApp.Settle()
	if got := svc.GetNetworkSettings().ProxyMode; got != core.ProxyModeDirect {
		t.Fatalf("expected ProxyModeDirect after toggling off, got %q", got)
	}
	settingsApp.Press("id:ai-model-proxy-toggle")
	settingsApp.Settle()
	if got := svc.GetNetworkSettings().ProxyMode; got != core.ProxyModeSystem {
		t.Fatalf("expected ProxyModeSystem after toggling on, got %q", got)
	}

	customDir := t.TempDir()
	if err := svc.SetAIModelDir(customDir); err != nil {
		t.Fatalf("SetAIModelDir: %v", err)
	}
	settingsApp.Settle()
	settingsApp.Find("id:ai-model-dir-reset")
	settingsApp.Press("id:ai-model-dir-reset")
	settingsApp.Settle()
	if settingsApp.Exists("id:ai-model-dir-reset") {
		t.Fatal("expected ai-model-dir-reset hidden after resetting to default")
	}

	filterApp := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		host.ApplyThemeToScope(cx)
		return renderFilterBar(cx, host, ws)
	}, nsgotest.Size(900, 140))
	filterApp.Settle()

	filterApp.Find("id:header-ai-search-toggle")
	if filterApp.Exists("id:ai-search-status-strip") {
		t.Fatal("expected ai-search-status-strip hidden while AI mode is off")
	}

	filterApp.Press("id:header-ai-search-toggle")
	filterApp.Settle()
	filterApp.Find("id:header-ai-strictness")
	filterApp.Find("id:header-ai-pick-image")
	filterApp.Find("id:ai-search-status-strip")
	assertNoRawI18nKeys(t, "AISearchFilterBar", filterApp.Texts())

	ws.StartAIComposedSearch(core.Item{
		ID:       "item-ref-1",
		Name:     "sunset.png",
		Filename: "sunset.png",
	})
	filterApp.Settle()
	filterApp.Find("id:header-ai-ref-chip")
	filterApp.Find("id:header-ai-ref-clear")

	filterApp.Press("id:header-ai-ref-clear")
	filterApp.Settle()
	if filterApp.Exists("id:header-ai-ref-chip") {
		t.Fatal("expected header-ai-ref-chip to clear after pressing clear")
	}

	tr := i18n.New("zh")
	if tr.T("aiSearch.findSimilarMenu") == "aiSearch.findSimilarMenu" {
		t.Fatal("missing zh translation for aiSearch.findSimilarMenu")
	}
}
