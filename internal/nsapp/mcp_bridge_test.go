package nsapp

import (
	"context"
	"encoding/json"
	"fmt"
	"image/color"
	"net"
	"strings"
	"testing"
	"time"

	"bowerbird/core"
	"bowerbird/pkg/mcpserver"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestHostWorkspaceMCPBridge(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "BridgeLib"); err != nil {
		t.Fatalf("create library: %v", err)
	}
	folder, err := svc.CreateFolder("UI Kit", "")
	if err != nil {
		t.Fatalf("create folder: %v", err)
	}
	sampleDir := t.TempDir()
	imgPath := writeTestPNG(t, sampleDir, "sample.png", 64, 64, color.RGBA{R: 80, G: 140, B: 220, A: 255})
	imported, err := svc.ImportFiles([]string{imgPath})
	if err != nil || len(imported) != 1 {
		t.Fatalf("import sample: %v", err)
	}
	item := imported[0]
	if err := svc.AddItemToFolder(item.ID, folder.ID); err != nil {
		t.Fatalf("add item to folder: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)

	ws := NewWorkspace(host, svc)
	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 820))
	ws.RefreshAll()
	app.Settle()

	ws.SetSelection([]string{item.ID})
	app.Settle()

	ctxSnap, err := host.GetWorkspaceContext(true)
	if err != nil {
		t.Fatalf("GetWorkspaceContext: %v", err)
	}
	if ctxSnap.Library == nil || ctxSnap.Library.Name != "BridgeLib" {
		t.Fatalf("unexpected library in context: %+v", ctxSnap.Library)
	}
	if len(ctxSnap.SelectedIDs) != 1 || ctxSnap.SelectedIDs[0] != item.ID {
		t.Fatalf("unexpected selectedIDs: %v", ctxSnap.SelectedIDs)
	}
	if len(ctxSnap.SelectedItems) != 1 || ctxSnap.SelectedItems[0].ID != item.ID {
		t.Fatalf("expected included selected item summary, got %+v", ctxSnap.SelectedItems)
	}

	q := "sample"
	updated, err := host.SetWorkspaceView(mcpserver.WorkspaceViewUpdate{
		FolderID:      folder.ID,
		SearchQuery:   &q,
		SelectItemIDs: []string{item.ID},
	})
	app.Settle()
	if err != nil {
		t.Fatalf("SetWorkspaceView: %v", err)
	}
	if updated.Nav != NavFolder || updated.FolderID != folder.ID || updated.FolderName != "UI Kit" {
		t.Fatalf("expected folder navigation, got %+v", updated)
	}
	if updated.SearchQuery != "sample" {
		t.Fatalf("expected search query 'sample', got %q", updated.SearchQuery)
	}
	if len(updated.SelectedIDs) != 1 || updated.SelectedIDs[0] != item.ID {
		t.Fatalf("expected selected item %s, got %v", item.ID, updated.SelectedIDs)
	}

	settingsApp := nsgotest.Start(t, SettingsView(host, ws), nsgotest.Size(960, 720))
	settingsApp.Settle()

	settingsApp.Press("id:settings-nav-mcp")
	settingsApp.Settle()
	if len(settingsApp.Query("id:settings-mcp-snippet-main-http")) != 0 {
		t.Fatalf("expected HTTP JSON snippet collapsed by default")
	}
	settingsApp.Find("id:settings-mcp-snippet-toggle-main-http")
	settingsApp.Find("id:settings-mcp-copy-main-http")
	settingsApp.Press("id:settings-mcp-snippet-toggle-main-http")
	settingsApp.Settle()
	settingsApp.Find("id:settings-mcp-snippet-main-http")
	settingsApp.Find("id:settings-mcp-agent-other")

	settingsApp.Press("id:settings-mcp-tab-stdio")
	settingsApp.Settle()
	if len(settingsApp.Query("id:settings-mcp-snippet-main-stdio")) != 0 {
		t.Fatalf("expected Stdio JSON snippet collapsed by default")
	}
	settingsApp.Find("id:settings-mcp-snippet-toggle-main-stdio")
	settingsApp.Press("id:settings-mcp-snippet-toggle-main-stdio")
	settingsApp.Settle()
	settingsApp.Find("id:settings-mcp-snippet-main-stdio")

	settingsApp.Press("id:settings-mcp-agent-other")
	settingsApp.Settle()
	settingsApp.Find("id:settings-mcp-agent-back")
	if len(settingsApp.Query("id:settings-mcp-snippet-agent-other-http")) != 0 {
		t.Fatalf("expected agent HTTP JSON snippet collapsed by default")
	}
	if len(settingsApp.Query("id:settings-mcp-snippet-agent-other-stdio")) != 0 {
		t.Fatalf("expected agent Stdio JSON snippet collapsed by default")
	}
	settingsApp.Press("id:settings-mcp-snippet-toggle-agent-other-http")
	settingsApp.Press("id:settings-mcp-snippet-toggle-agent-other-stdio")
	settingsApp.Settle()
	settingsApp.Find("id:settings-mcp-snippet-agent-other-http")
	settingsApp.Find("id:settings-mcp-snippet-agent-other-stdio")
	settingsApp.Find("id:settings-mcp-copy-prompt-1")

	settingsApp.Press("id:settings-mcp-agent-back")
	settingsApp.Settle()
	settingsApp.Find("id:settings-mcp-agent-claude-code")
	settingsApp.Find("id:settings-mcp-port-input")
	settingsApp.Find("id:settings-mcp-port-apply")

	if svc.GetMCPStatus().AllowTrash {
		t.Fatalf("expected AllowTrash to default to false")
	}
	settingsApp.Press("id:settings-mcp-allow-trash")
	settingsApp.Settle()
	if svc.GetMCPStatus().AllowTrash {
		t.Fatalf("expected AllowTrash to remain false until warning dialog is confirmed")
	}
	settingsApp.Find("id:settings-mcp-trash-confirm-dialog")
	settingsApp.Press("id:settings-mcp-trash-confirm-enable")
	settingsApp.Settle()
	if !svc.GetMCPStatus().AllowTrash {
		t.Fatalf("expected AllowTrash to become true after confirming warning dialog")
	}

	wins, err := host.ListWindows()
	if err != nil {
		t.Fatalf("ListWindows: %v", err)
	}
	if len(wins) != 1 || wins[0].WindowKey != "main" || wins[0].Library == nil || wins[0].Library.Name != "BridgeLib" {
		t.Fatalf("unexpected ListWindows result: %+v", wins)
	}
	if got := ws.ItemCopyID(item.ID); got != item.ID {
		t.Fatalf("expected plain ID with 1 window, got %q", got)
	}

	ws2 := NewWorkspace(host, svc)
	app2 := nsgotest.Start(t, MainView(host, ws2), nsgotest.Size(1024, 720))
	ws2.RefreshAll()
	app2.Settle()
	host.mu.Lock()
	host.workspaces["main-1"] = ws2
	host.mu.Unlock()
	t.Cleanup(func() {
		host.mu.Lock()
		delete(host.workspaces, "main-1")
		host.mu.Unlock()
	})
	wins2, err := host.ListWindows()
	if err != nil {
		t.Fatalf("ListWindows (2): %v", err)
	}
	if len(wins2) != 2 || wins2[1].WindowKey != "main-1" {
		t.Fatalf("expected 2 open windows, got %+v", wins2)
	}
	wantQualified := mcpserver.FormatQualifiedID(ctxSnap.Library.ID, item.ID)
	if got := ws.ItemCopyID(item.ID); got != wantQualified {
		t.Fatalf("expected qualified ID %q with 2 windows, got %q", wantQualified, got)
	}

	menu := itemContextMenu(ws, host.Translator(), item)
	foundCopyID := false
	for _, entry := range menu {
		if entry.Label == host.Translator().T("contextMenu.copyId") {
			foundCopyID = true
			break
		}
	}
	if !foundCopyID {
		t.Fatalf("expected Copy ID entry in item context menu")
	}
	app.Find("id:inspector-item-id")
	app.Find("id:inspector-copy-id")
}

func TestMCPSnippetBuilders(t *testing.T) {
	noToken := core.MCPStatus{
		EndpointURL: "http://127.0.0.1:41596/mcp",
	}
	wantPlain := "{\n  \"mcpServers\": {\n    \"bowerbird\": {\n      \"type\": \"http\",\n      \"url\": \"http://127.0.0.1:41596/mcp\"\n    }\n  }\n}"
	if got := buildMCPHTTPConfigJSON(noToken); got != wantPlain {
		t.Fatalf("HTTP JSON mismatch:\ngot:\n%s\nwant:\n%s", got, wantPlain)
	}

	st := core.MCPStatus{
		EndpointURL:  "http://127.0.0.1:41596/mcp",
		RequireToken: true,
		Token:        "bb_mcp_test",
	}

	full := buildMCPHTTPConfigJSON(st)
	var fullDoc map[string]any
	if err := json.Unmarshal([]byte(full), &fullDoc); err != nil {
		t.Fatalf("HTTP config is not valid JSON: %v\n%s", err, full)
	}
	if !strings.Contains(full, `"type": "http"`) || !strings.Contains(full, "Bearer bb_mcp_test") {
		t.Fatalf("unexpected HTTP config: %s", full)
	}

	stdio := buildMCPStdioConfigJSON(st)
	var stdioDoc map[string]any
	if err := json.Unmarshal([]byte(stdio), &stdioDoc); err != nil {
		t.Fatalf("stdio config is not valid JSON: %v\n%s", err, stdio)
	}
	if !strings.Contains(stdio, `"mcpServers"`) || !strings.Contains(stdio, `"--mcp-stdio"`) || !strings.Contains(stdio, `"BOWERBIRD_MCP_TOKEN"`) {
		t.Fatalf("unexpected stdio config: %s", stdio)
	}
}

func TestMCPSettingsPortConflictFlow(t *testing.T) {
	busyLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen busy port: %v", err)
	}
	defer busyLn.Close()
	busyPort := busyLn.Addr().(*net.TCPAddr).Port

	dataDir := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", dataDir)
	t.Setenv("BOWERBIRD_API_PORT", "")
	t.Setenv("BOWERBIRD_MCP_PORT", "")

	store, err := core.NewUserDataStore()
	if err != nil {
		t.Fatalf("new user data store: %v", err)
	}
	cfg := mcpserver.DefaultSettings()
	cfg.Port = busyPort
	if err := store.SetMCPSettings(cfg); err != nil {
		t.Fatalf("seed busy MCP port: %v", err)
	}

	mgr := core.NewLibraryManager()
	t.Cleanup(func() {
		if mgr != nil {
			_ = mgr.CloseLibrary()
		}
	})
	svc := core.NewService(mgr)
	core.AttachManager(svc, mgr)
	t.Cleanup(func() {
		_ = svc.SetMCPSettings(mcpserver.Settings{Enabled: false, Port: busyPort})
	})

	if st := svc.GetMCPStatus(); !st.Enabled || st.Running || st.Port != busyPort {
		t.Fatalf("expected startup port conflict on %d, got %+v", busyPort, st)
	}

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	settingsApp := nsgotest.Start(t, SettingsView(host, ws), nsgotest.Size(960, 720))
	settingsApp.Settle()

	settingsApp.Press("id:settings-nav-mcp")
	settingsApp.Settle()

	settingsApp.Find("id:settings-mcp-port-error")
	settingsApp.Find("id:settings-mcp-port-conflict-pill")

	settingsApp.Press("id:settings-mcp-port-conflict-pill")
	settingsApp.Settle()

	settingsApp.Find("id:settings-mcp-port-conflict-dialog")
	settingsApp.Find("id:settings-mcp-conflict-occupant")
	settingsApp.Find("id:settings-mcp-conflict-port-input")

	settingsApp.Press("id:settings-mcp-conflict-switch")
	settingsApp.Settle()

	st := svc.GetMCPStatus()
	if !st.Running || st.Port == busyPort || st.Port <= 0 {
		t.Fatalf("expected MCP switched to available fixed port, got %+v", st)
	}
}

func TestWorkspaceRefreshCoalescesMutationBurst(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "CoalesceLib"); err != nil {
		t.Fatalf("create library: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)

	ws := NewWorkspace(host, svc)
	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1024, 720))
	ws.RefreshAll()
	app.Settle()

	var startSeq int64
	app.Post(func() {
		host.app = ws.scope
		ws.syncLoad = false
		host.syncLoad = false
		startSeq = ws.loadSeq
	})
	app.Settle()

	sampleDir := t.TempDir()
	for i := 0; i < 15; i++ {
		imgPath := writeTestPNG(t, sampleDir, fmt.Sprintf("img_%02d.png", i), 32, 32, color.RGBA{R: uint8(20 + i*10), G: 100, B: 180, A: 255})
		if _, err := svc.ImportFiles([]string{imgPath}); err != nil {
			t.Fatalf("import %d: %v", i, err)
		}
		host.Emit("items-updated", nil)
		host.Emit("tags-updated", nil)
		host.Emit("folders-updated", nil)
	}

	var gotTotal int
	var gotRefreshes int64
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		var done bool
		app.Post(func() {
			gotTotal = ws.totalCount.Get()
			gotRefreshes = ws.loadSeq - startSeq
			ws.refreshMu.Lock()
			inFlight := ws.refreshInFlight
			dirty := ws.refreshDirty
			hasTimer := ws.refreshTimer != nil
			ws.refreshMu.Unlock()
			done = gotTotal == 15 && !ws.loading.Get() && !inFlight && !dirty && !hasTimer
		})
		app.Settle()
		if done {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	app.Post(func() {
		ws.syncLoad = true
		host.syncLoad = true
		host.app = nil
	})
	app.Settle()

	if gotTotal != 15 {
		t.Fatalf("expected 15 items after coalesced burst, got %d", gotTotal)
	}
	if gotRefreshes > 5 {
		t.Fatalf("expected 45 burst mutation events to coalesce into <= 5 refreshes, got %d", gotRefreshes)
	}
}

func TestMCPSettingsPluginSubpage(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)

	srv := svc.MCPServer()
	if srv == nil {
		t.Fatalf("expected MCP server to be initialized")
	}
	noopHandler := func(context.Context, map[string]any) (*mcpserver.DynamicToolResult, error) {
		return &mcpserver.DynamicToolResult{}, nil
	}
	srv.RegisterPluginMCP(mcpserver.PluginMCPRegistration{
		PluginID: "alpha",
		Tools: []mcpserver.DynamicToolSpec{
			{Name: "alpha_read", Title: "Alpha Read", Description: "Read alpha", ReadOnly: true, Handler: noopHandler},
			{Name: "alpha_write", Description: "Write alpha", ReadOnly: false, Handler: noopHandler},
		},
	})
	srv.RegisterPluginMCP(mcpserver.PluginMCPRegistration{
		PluginID: "beta",
		Tools: []mcpserver.DynamicToolSpec{
			{Name: "beta_run", Description: "Run beta", ReadOnly: true, Handler: noopHandler},
		},
	})

	ws := NewWorkspace(host, svc)
	settingsApp := nsgotest.Start(t, SettingsView(host, ws), nsgotest.Size(960, 720))
	settingsApp.Settle()

	settingsApp.Press("id:settings-nav-mcp")
	settingsApp.Settle()

	settingsApp.Find("id:settings-mcp-plugin-alpha")
	settingsApp.Find("id:settings-mcp-plugin-beta")
	if len(settingsApp.Query("id:settings-mcp-plugin-tool-alpha_read")) != 0 {
		t.Fatalf("expected plugin tools not to be rendered inline on main MCP settings page")
	}

	settingsApp.Press("id:settings-mcp-plugin-alpha")
	settingsApp.Settle()

	settingsApp.Find("id:settings-mcp-plugin-back")
	settingsApp.Find("id:settings-mcp-plugin-tool-alpha_read")
	settingsApp.Find("id:settings-mcp-plugin-tool-alpha_write")
	if len(settingsApp.Query("id:settings-mcp-plugin-tool-beta_run")) != 0 {
		t.Fatalf("expected beta tools not to appear on alpha subpage")
	}

	settingsApp.Press("id:settings-mcp-plugin-back")
	settingsApp.Settle()

	settingsApp.Find("id:settings-mcp-plugin-alpha")
	settingsApp.Find("id:settings-mcp-plugin-beta")
}

func TestMCPSettingsCollapsibleSnippetAndPortLabel(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)

	ws := NewWorkspace(host, svc)
	settingsApp := nsgotest.Start(t, SettingsView(host, ws), nsgotest.Size(960, 720))
	settingsApp.Settle()

	settingsApp.Press("id:settings-nav-mcp")
	settingsApp.Settle()

	if len(settingsApp.Query("id:settings-mcp-snippet-main-http")) != 0 {
		t.Fatalf("expected HTTP JSON snippet collapsed by default")
	}
	settingsApp.Find("id:settings-mcp-copy-main-http")
	settingsApp.Find("id:settings-mcp-snippet-toggle-main-http")

	texts := settingsApp.Texts()
	for _, txt := range texts {
		if strings.Contains(txt, "固定端口") || strings.Contains(strings.ToLower(txt), "fixed port") {
			t.Fatalf("expected fixed port wording replaced with port, found %q", txt)
		}
		if strings.Contains(txt, `"mcpServers"`) {
			t.Fatalf("expected raw JSON hidden while collapsed, found %q", txt)
		}
	}

	settingsApp.Press("id:settings-mcp-copy-main-http")
	settingsApp.Settle()
	if len(settingsApp.Query("id:settings-mcp-snippet-main-http")) != 0 {
		t.Fatalf("expected pressing copy not to expand snippet")
	}

	settingsApp.Press("id:settings-mcp-snippet-toggle-main-http")
	settingsApp.Settle()
	settingsApp.Find("id:settings-mcp-snippet-main-http")

	settingsApp.Press("id:settings-mcp-snippet-toggle-main-http")
	settingsApp.Settle()
	if len(settingsApp.Query("id:settings-mcp-snippet-main-http")) != 0 {
		t.Fatalf("expected snippet to collapse on second toggle press")
	}
}
