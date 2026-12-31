package core

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"bowerbird/pkg/mcpserver"
	"bowerbird/skills"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type mcpRecordingHost struct {
	mu     sync.Mutex
	events []string
}

func (h *mcpRecordingHost) Emit(name string, _ any) {
	h.mu.Lock()
	h.events = append(h.events, name)
	h.mu.Unlock()
}
func (h *mcpRecordingHost) OpenWindow(WindowSpec) error           { return nil }
func (h *mcpRecordingHost) FocusWindow(string) bool               { return false }
func (h *mcpRecordingHost) CloseWindow(string)                    {}
func (h *mcpRecordingHost) FocusMainWindow()                      {}
func (h *mcpRecordingHost) ToggleMainWindow()                     {}
func (h *mcpRecordingHost) CloseMainWindow()                      {}
func (h *mcpRecordingHost) OpenMainWindow()                       {}
func (h *mcpRecordingHost) OpenNewMainWindow(string)              {}
func (h *mcpRecordingHost) OpenDirectory(string) (string, error)  { return "", nil }
func (h *mcpRecordingHost) ShowAbout()                            {}
func (h *mcpRecordingHost) Quit()                                 {}
func (h *mcpRecordingHost) RunOnMain(fn func())                   { if fn != nil { fn() } }
func (h *mcpRecordingHost) NativeWindowHandle() uintptr           { return 0 }
func (h *mcpRecordingHost) WriteFilesToClipboard([]string) error  { return nil }
func (h *mcpRecordingHost) WriteTextToClipboard(string) error     { return nil }
func (h *mcpRecordingHost) ApplyTheme(string)                     {}
func (h *mcpRecordingHost) ApplyVibrancy(bool)                    {}
func (h *mcpRecordingHost) EnterLightweightMode()                 {}
func (h *mcpRecordingHost) CancelLightweightIdle()                {}

func (h *mcpRecordingHost) hasEvent(name string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Contains(h.events, name)
}

func makeTestPNGBase64(t *testing.T, w, h int, c color.RGBA) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestMCPHTTPIntegrationAndAtomicTools(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", filepath.Join(tmp, "userdata"))
	t.Setenv("BOWERBIRD_API_PORT", "0")

	mgr := NewLibraryManager()
	t.Cleanup(func() {
		if mgr.assetServer != nil {
			_ = mgr.assetServer.Stop()
		}
		if mgr.mobileServer != nil {
			_ = mgr.mobileServer.Stop()
		}
		_ = mgr.CloseLibrary()
	})

	host := &mcpRecordingHost{}
	svc := NewService(mgr)
	AttachManager(svc, mgr)
	AttachHost(svc, host)

	if _, err := svc.CreateLibrary(tmp, "MCPTest"); err != nil {
		t.Fatalf("create library: %v", err)
	}

	if _, err := os.Stat(BundledSkillPath()); err != nil {
		t.Fatalf("expected bundled skill synced to %s: %v", BundledSkillPath(), err)
	}

	pngA := makeTestPNGBase64(t, 64, 48, color.RGBA{R: 220, G: 40, B: 40, A: 255})
	pngB := makeTestPNGBase64(t, 48, 64, color.RGBA{R: 40, G: 120, B: 220, A: 255})
	itemA, err := svc.ImportFromBase64WithOptions("poster.png", pngA, ImportItemOptions{
		Name:   "Red Poster",
		Note:   "initial note",
		URL:    "https://example.com/poster",
		Rating: 3,
		Prompt: "red brutalist poster",
	})
	if err != nil {
		t.Fatalf("import itemA: %v", err)
	}
	itemB, err := svc.ImportFromBase64WithOptions("portrait.png", pngB, ImportItemOptions{
		Name: "Blue Portrait",
	})
	if err != nil {
		t.Fatalf("import itemB: %v", err)
	}

	status := svc.GetMCPStatus()
	endpoint := fmt.Sprintf("http://127.0.0.1:%d/mcp", status.Port)

	client := mcp.NewClient(&mcp.Implementation{Name: "core-test", Version: "1.0.0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: endpoint,
	}, nil)
	if err != nil {
		t.Fatalf("connect to %s: %v", endpoint, err)
	}
	defer session.Close()

	ctx := context.Background()

	parentRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "create_folders",
		Arguments: map[string]any{"folders": []map[string]any{{"name": "Design"}}},
	})
	if err != nil || parentRes.IsError {
		t.Fatalf("create_folders parent failed: err=%v res=%+v", err, parentRes)
	}
	var parentBatch mcpserver.FolderBatchResult
	_ = json.Unmarshal([]byte(parentRes.Content[0].(*mcp.TextContent).Text), &parentBatch)
	if parentBatch.Success != 1 || parentBatch.Results[0].Folder == nil {
		t.Fatalf("unexpected parent folder batch: %+v", parentBatch)
	}
	parentFolder := *parentBatch.Results[0].Folder

	childRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "create_folders",
		Arguments: map[string]any{"folders": []map[string]any{{"name": "Posters", "parent_id": parentFolder.ID}}},
	})
	if err != nil || childRes.IsError {
		t.Fatalf("create_folders child failed: err=%v res=%+v", err, childRes)
	}
	var childBatch mcpserver.FolderBatchResult
	_ = json.Unmarshal([]byte(childRes.Content[0].(*mcp.TextContent).Text), &childBatch)
	if childBatch.Success != 1 || childBatch.Results[0].Folder == nil {
		t.Fatalf("unexpected child folder batch: %+v", childBatch)
	}
	childFolder := *childBatch.Results[0].Folder

	if _, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "update_item_folders",
		Arguments: map[string]any{
			"item_ids":   []string{itemA.ID},
			"mode":       "add",
			"folder_ids": []string{childFolder.ID},
		},
	}); err != nil {
		t.Fatalf("update_item_folders: %v", err)
	}

	searchSubRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "search_items",
		Arguments: map[string]any{
			"folder_id":          parentFolder.ID,
			"include_subfolders": true,
		},
	})
	if err != nil || searchSubRes.IsError {
		t.Fatalf("search_items subfolder failed: err=%v res=%+v", err, searchSubRes)
	}
	var sr mcpserver.SearchResult
	_ = json.Unmarshal([]byte(searchSubRes.Content[0].(*mcp.TextContent).Text), &sr)
	if sr.Total != 1 || len(sr.Items) != 1 || sr.Items[0].ID != itemA.ID {
		t.Fatalf("expected 1 item in subfolder search, got %+v", sr)
	}

	if res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "update_items",
		Arguments: map[string]any{
			"updates": []map[string]any{{
				"item_id":  itemA.ID,
				"rating":   5,
				"favorite": true,
			}},
		},
	}); err != nil || res.IsError {
		t.Fatalf("update_items failed: err=%v res=%+v", err, res)
	}

	reloaded, err := svc.GetItem(itemA.ID)
	if err != nil {
		t.Fatalf("reload itemA: %v", err)
	}
	if reloaded.Rating != 5 || reloaded.Note != "initial note" || reloaded.URL != "https://example.com/poster" || reloaded.Prompt != "red brutalist poster" {
		t.Fatalf("partial patch did not preserve untouched fields: %+v", reloaded)
	}
	if !slices.Contains(reloaded.Tags, FavoriteTagName) {
		t.Fatalf("expected favorite tag %q in %v", FavoriteTagName, reloaded.Tags)
	}

	imgRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_item_images",
		Arguments: map[string]any{"item_ids": []string{itemA.ID, itemB.ID}, "kind": "thumbnail"},
	})
	if err != nil || imgRes.IsError || len(imgRes.Content) != 4 {
		t.Fatalf("get_item_images failed: err=%v res=%+v", err, imgRes)
	}
	imgContent, ok := imgRes.Content[1].(*mcp.ImageContent)
	if !ok || !strings.HasPrefix(imgContent.MIMEType, "image/") || len(imgContent.Data) == 0 {
		t.Fatalf("unexpected image content: %#v", imgRes.Content[1])
	}

	if res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "update_variant_groups",
		Arguments: map[string]any{
			"operations": []map[string]any{{
				"action":      "link",
				"parent_id":   itemA.ID,
				"variant_ids": []string{itemB.ID},
			}},
		},
	}); err != nil || res.IsError {
		t.Fatalf("update_variant_groups(link) failed: err=%v res=%+v", err, res)
	}

	vgRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_variant_groups",
		Arguments: map[string]any{"item_ids": []string{itemB.ID}},
	})
	if err != nil || vgRes.IsError {
		t.Fatalf("get_variant_groups failed: err=%v res=%+v", err, vgRes)
	}
	var vgOut struct {
		Groups []mcpserver.VariantGroupEntry `json:"groups"`
	}
	_ = json.Unmarshal([]byte(vgRes.Content[0].(*mcp.TextContent).Text), &vgOut)
	if len(vgOut.Groups) != 1 || vgOut.Groups[0].Group == nil || vgOut.Groups[0].Group.Primary == nil || vgOut.Groups[0].Group.Primary.ID != itemA.ID || len(vgOut.Groups[0].Group.Variants) != 1 || vgOut.Groups[0].Group.Variants[0].ID != itemB.ID {
		t.Fatalf("unexpected variant groups: %+v", vgOut)
	}

	if res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "trash_items",
		Arguments: map[string]any{"item_ids": []string{itemB.ID}},
	}); err != nil || !res.IsError {
		t.Fatalf("expected trash_items to be blocked before AllowTrash is enabled: err=%v res=%+v", err, res)
	}

	cfg := svc.GetMCPSettings()
	cfg.AllowTrash = true
	if err := svc.SetMCPSettings(cfg); err != nil {
		t.Fatalf("enable AllowTrash: %v", err)
	}

	if res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "trash_items",
		Arguments: map[string]any{"item_ids": []string{itemB.ID}},
	}); err != nil || res.IsError {
		t.Fatalf("trash_items failed: err=%v res=%+v", err, res)
	}

	trashSearch, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "search_items",
		Arguments: map[string]any{"in_trash": true},
	})
	if err != nil || trashSearch.IsError {
		t.Fatalf("trash search failed: err=%v res=%+v", err, trashSearch)
	}
	var tsr mcpserver.SearchResult
	_ = json.Unmarshal([]byte(trashSearch.Content[0].(*mcp.TextContent).Text), &tsr)
	if tsr.Total != 1 || tsr.Items[0].ID != itemB.ID {
		t.Fatalf("expected itemB in trash, got %+v", tsr)
	}

	if res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "restore_items",
		Arguments: map[string]any{"item_ids": []string{itemB.ID}},
	}); err != nil || res.IsError {
		t.Fatalf("restore_items failed: err=%v res=%+v", err, res)
	}

	if !host.hasEvent("items-updated") || !host.hasEvent("folders-updated") {
		t.Fatalf("expected UI refresh events, got %v", host.events)
	}
}

func TestMCPImportSourcesCollectionsAndFixedPort(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", filepath.Join(tmp, "userdata"))
	t.Setenv("BOWERBIRD_API_PORT", "0")

	probeLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("allocate free port: %v", err)
	}
	fixedPort := probeLn.Addr().(*net.TCPAddr).Port
	_ = probeLn.Close()

	t.Setenv("BOWERBIRD_MCP_PORT", fmt.Sprintf("%d", fixedPort))

	mgr := NewLibraryManager()
	t.Cleanup(func() {
		if mgr.assetServer != nil {
			_ = mgr.assetServer.Stop()
		}
		if mgr.mobileServer != nil {
			_ = mgr.mobileServer.Stop()
		}
		_ = mgr.CloseLibrary()
	})

	svc := NewService(mgr)
	AttachManager(svc, mgr)
	if _, err := svc.CreateLibrary(tmp, "MCPImportLib"); err != nil {
		t.Fatalf("create library: %v", err)
	}

	st := svc.GetMCPStatus()
	if !st.Running || st.Port != fixedPort {
		t.Fatalf("expected MCP server running on fixed port %d, got %+v", fixedPort, st)
	}

	folder, err := svc.CreateFolder("AI Renders", "")
	if err != nil {
		t.Fatalf("create folder: %v", err)
	}

	client := mcp.NewClient(&mcp.Implementation{Name: "import-test", Version: "1.0.0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: st.EndpointURL,
	}, nil)
	if err != nil {
		t.Fatalf("connect to %s: %v", st.EndpointURL, err)
	}
	defer session.Close()

	ctx := context.Background()

	pngB64 := makeTestPNGBase64(t, 40, 40, color.RGBA{R: 250, G: 180, B: 40, A: 255})
	b64Res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "import_items",
		Arguments: map[string]any{
			"items": []map[string]any{{
				"base64":     "data:image/png;base64," + pngB64,
				"filename":   "gemini_cover.png",
				"name":       "Gemini Cover",
				"prompt":     "golden sunrise over mountains",
				"note":       "generated via Gemini",
				"rating":     4,
				"favorite":   true,
				"tags":       []string{"ai", "gemini"},
				"folder_ids": []string{folder.ID},
			}},
		},
	})
	if err != nil || b64Res.IsError {
		t.Fatalf("import_items base64 failed: err=%v res=%+v", err, b64Res)
	}
	var b64Batch mcpserver.BatchImportResult
	_ = json.Unmarshal([]byte(b64Res.Content[0].(*mcp.TextContent).Text), &b64Batch)
	if b64Batch.Success != 1 || b64Batch.Results[0].Item == nil {
		t.Fatalf("unexpected base64 batch import result: %+v", b64Batch)
	}
	item1 := *b64Batch.Results[0].Item
	if item1.ID == "" || item1.Name != "Gemini Cover" || item1.Prompt != "golden sunrise over mountains" || item1.Rating != 4 {
		t.Fatalf("unexpected base64 imported item: %+v", item1)
	}
	if !slices.Contains(item1.Tags, FavoriteTagName) || !slices.Contains(item1.Tags, "gemini") {
		t.Fatalf("expected favorite and gemini tags, got %v", item1.Tags)
	}
	if !slices.Contains(item1.Folders, folder.ID) {
		t.Fatalf("expected folder %s, got %v", folder.ID, item1.Folders)
	}

	if err := svc.SetImportMode(ImportModeMove); err != nil {
		t.Fatalf("set move mode: %v", err)
	}
	localFile := filepath.Join(tmp, "local_page.png")
	localPNG, _ := base64.StdEncoding.DecodeString(makeTestPNGBase64(t, 50, 30, color.RGBA{R: 30, G: 180, B: 90, A: 255}))
	if err := os.WriteFile(localFile, localPNG, 0o644); err != nil {
		t.Fatalf("write local file: %v", err)
	}

	fileRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "import_items",
		Arguments: map[string]any{
			"items": []map[string]any{{
				"file_path": localFile,
				"name":      "Local Page",
				"prompt":    "green forest",
				"parent_id": item1.ID,
			}},
		},
	})
	if err != nil || fileRes.IsError {
		t.Fatalf("import_items file_path failed: err=%v res=%+v", err, fileRes)
	}
	if _, err := os.Stat(localFile); err != nil {
		t.Fatalf("expected MCP file import to preserve source file even in move mode: %v", err)
	}
	var fileBatch mcpserver.BatchImportResult
	_ = json.Unmarshal([]byte(fileRes.Content[0].(*mcp.TextContent).Text), &fileBatch)
	item2 := *fileBatch.Results[0].Item
	if item2.VariantOf != item1.ID {
		t.Fatalf("expected item2 linked under item1 (%s), got variantOf=%q", item1.ID, item2.VariantOf)
	}

	urlPNG, _ := base64.StdEncoding.DecodeString(makeTestPNGBase64(t, 32, 32, color.RGBA{R: 70, G: 90, B: 240, A: 255}))
	imgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(urlPNG)
	}))
	defer imgSrv.Close()

	urlRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "import_items",
		Arguments: map[string]any{
			"items": []map[string]any{{
				"url":  imgSrv.URL + "/remote_page.png",
				"name": "Remote Page",
			}},
		},
	})
	if err != nil || urlRes.IsError {
		t.Fatalf("import_items url failed: err=%v res=%+v", err, urlRes)
	}
	var urlBatch mcpserver.BatchImportResult
	_ = json.Unmarshal([]byte(urlRes.Content[0].(*mcp.TextContent).Text), &urlBatch)
	item3 := *urlBatch.Results[0].Item
	if item3.ID == "" || item3.Name != "Remote Page" {
		t.Fatalf("unexpected url imported item: %+v", item3)
	}

	setGroupRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "update_variant_groups",
		Arguments: map[string]any{
			"operations": []map[string]any{{
				"action":   "set",
				"item_ids": []string{item1.ID, item2.ID, item3.ID},
				"cover_id": item3.ID,
				"replace":  true,
			}},
		},
	})
	if err != nil || setGroupRes.IsError {
		t.Fatalf("update_variant_groups(set) failed: err=%v res=%+v", err, setGroupRes)
	}
	var vgBatch mcpserver.BatchVariantResult
	_ = json.Unmarshal([]byte(setGroupRes.Content[0].(*mcp.TextContent).Text), &vgBatch)
	vg := vgBatch.Results[0].Group
	if vg == nil || vg.Primary == nil || vg.Primary.ID != item3.ID || len(vg.Variants) != 2 || vg.Variants[0].ID != item1.ID || vg.Variants[1].ID != item2.ID {
		t.Fatalf("unexpected variant group after set: %+v", vgBatch)
	}

	reorderRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "update_variant_groups",
		Arguments: map[string]any{
			"operations": []map[string]any{{
				"action":      "reorder",
				"item_id":     item1.ID,
				"ordered_ids": []string{item2.ID, item3.ID, item1.ID},
			}},
		},
	})
	if err != nil || reorderRes.IsError {
		t.Fatalf("update_variant_groups(reorder) failed: err=%v res=%+v", err, reorderRes)
	}
	var reorderBatch mcpserver.BatchVariantResult
	_ = json.Unmarshal([]byte(reorderRes.Content[0].(*mcp.TextContent).Text), &reorderBatch)
	reordered := reorderBatch.Results[0].Group
	if reordered == nil || reordered.Primary == nil || reordered.Primary.ID != item2.ID || len(reordered.Variants) != 2 || reordered.Variants[0].ID != item3.ID || reordered.Variants[1].ID != item1.ID {
		t.Fatalf("unexpected variant group after reorder: %+v", reorderBatch)
	}

	trimRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "update_variant_groups",
		Arguments: map[string]any{
			"operations": []map[string]any{{
				"action":   "set",
				"item_ids": []string{item2.ID, item1.ID},
				"replace":  true,
			}},
		},
	})
	if err != nil || trimRes.IsError {
		t.Fatalf("update_variant_groups(set replace) failed: err=%v res=%+v", err, trimRes)
	}
	var trimBatch mcpserver.BatchVariantResult
	_ = json.Unmarshal([]byte(trimRes.Content[0].(*mcp.TextContent).Text), &trimBatch)
	trimmed := trimBatch.Results[0].Group
	if trimmed == nil || trimmed.Primary == nil || trimmed.Primary.ID != item2.ID || len(trimmed.Variants) != 1 || trimmed.Variants[0].ID != item1.ID {
		t.Fatalf("unexpected variant group after replace: %+v", trimBatch)
	}
	reloadedItem3, err := svc.GetItem(item3.ID)
	if err != nil || reloadedItem3.VariantOf != "" {
		t.Fatalf("expected item3 unlinked after replace, got %+v err=%v", reloadedItem3, err)
	}

	_ = os.Unsetenv("BOWERBIRD_MCP_PORT")
	_ = os.Unsetenv("BOWERBIRD_API_PORT")
	if err := svc.SetMCPPort(fixedPort); err != nil {
		t.Fatalf("persist fixed port %d: %v", fixedPort, err)
	}
	busyLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen busy port: %v", err)
	}
	defer busyLn.Close()
	busyPort := busyLn.Addr().(*net.TCPAddr).Port

	if err := svc.SetMCPPort(busyPort); err == nil {
		t.Fatalf("expected SetMCPPort to fail when port %d is occupied", busyPort)
	}
	if got := svc.GetMCPStatus(); !got.Running || got.Port != fixedPort {
		t.Fatalf("expected rollback to running fixed port %d after conflict, got %+v", fixedPort, got)
	}

	conflictInfo := svc.InspectMCPPort(busyPort)
	if conflictInfo.Available || conflictInfo.Port != busyPort {
		t.Fatalf("expected busyPort %d unavailable, got %+v", busyPort, conflictInfo)
	}
	if conflictInfo.SuggestedPort <= 0 || conflictInfo.SuggestedPort == busyPort {
		t.Fatalf("expected valid suggested port different from %d, got %+v", busyPort, conflictInfo)
	}
	if conflictInfo.Occupant == nil || conflictInfo.Occupant.PID != os.Getpid() {
		t.Fatalf("expected occupant PID %d, got %+v", os.Getpid(), conflictInfo.Occupant)
	}

	if err := svc.SetMCPPort(conflictInfo.SuggestedPort); err != nil {
		t.Fatalf("switch to suggested port %d: %v", conflictInfo.SuggestedPort, err)
	}
	if got := svc.GetMCPStatus(); !got.Running || got.Port != conflictInfo.SuggestedPort {
		t.Fatalf("expected MCP running on suggested port %d, got %+v", conflictInfo.SuggestedPort, got)
	}

	_ = busyLn.Close()
	if afterClose := svc.InspectMCPPort(busyPort); !afterClose.Available {
		t.Fatalf("expected port %d available after closing listener, got %+v", busyPort, afterClose)
	}
}

func TestMCPBatchImportUpdateAndQualifiedIDs(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", filepath.Join(tmp, "userdata"))
	t.Setenv("BOWERBIRD_API_PORT", "0")
	t.Setenv("BOWERBIRD_MCP_PORT", "0")

	mgr := NewLibraryManager()
	t.Cleanup(func() {
		if mgr.assetServer != nil {
			_ = mgr.assetServer.Stop()
		}
		if mgr.mobileServer != nil {
			_ = mgr.mobileServer.Stop()
		}
		_ = mgr.CloseLibrary()
	})

	host := &mcpRecordingHost{}
	svc := NewService(mgr)
	AttachManager(svc, mgr)
	AttachHost(svc, host)

	libA, err := svc.CreateLibrary(tmp, "LibAlpha")
	if err != nil {
		t.Fatalf("create LibAlpha: %v", err)
	}
	libAPath := libA.Path
	libAID := libA.ID
	alphaItem, err := svc.ImportFromBase64WithOptions("alpha.png", makeTestPNGBase64(t, 24, 24, color.RGBA{R: 255, G: 0, B: 0, A: 255}), ImportItemOptions{
		Name: "Alpha",
	})
	if err != nil {
		t.Fatalf("import alpha: %v", err)
	}

	libB, err := svc.CreateLibrary(tmp, "LibBeta")
	if err != nil {
		t.Fatalf("create LibBeta: %v", err)
	}
	libBID := libB.ID
	betaItem, err := svc.ImportFromBase64WithOptions("beta.png", makeTestPNGBase64(t, 24, 24, color.RGBA{R: 0, G: 0, B: 255, A: 255}), ImportItemOptions{
		Name: "Beta",
	})
	if err != nil {
		t.Fatalf("import beta: %v", err)
	}

	backend := newMCPBackend(mgr)
	ctx := context.Background()

	qAlpha := mcpserver.FormatQualifiedID(libAID, alphaItem.ID)
	qBeta := mcpserver.FormatQualifiedID(libBID, betaItem.ID)

	items, missing, err := backend.GetItems(ctx, "", []string{qAlpha, qBeta, "nonexistent_id"})
	if err != nil {
		t.Fatalf("GetItems cross-library: %v", err)
	}
	if len(items) != 2 || len(missing) != 1 {
		t.Fatalf("expected 2 items + 1 missing, got items=%d missing=%v", len(items), missing)
	}
	if items[0].LibraryID != libAID || items[0].QualifiedID != qAlpha {
		t.Fatalf("unexpected alpha ref: %+v", items[0])
	}
	if items[1].LibraryID != libBID || items[1].QualifiedID != qBeta {
		t.Fatalf("unexpected beta ref: %+v", items[1])
	}

	localImg := filepath.Join(tmp, "local_batch.png")
	rawPNG, _ := base64.StdEncoding.DecodeString(makeTestPNGBase64(t, 32, 32, color.RGBA{R: 20, G: 200, B: 100, A: 255}))
	if err := os.WriteFile(localImg, rawPNG, 0o644); err != nil {
		t.Fatalf("write local_batch.png: %v", err)
	}

	batchRes, err := backend.ImportItems(ctx, mcpserver.BatchImportParams{
		Defaults: mcpserver.BatchImportDefaults{
			Library: libAID,
			Tags:    []string{"batch"},
		},
		GroupAsCollection: true,
		Items: []mcpserver.ImportItemParams{
			{Base64: makeTestPNGBase64(t, 20, 20, color.RGBA{R: 200, G: 100, B: 20, A: 255}), Filename: "b1.png", Name: "Batch 1"},
			{FilePath: localImg, Name: "Batch 2"},
			{Name: "Invalid Entry"},
		},
	})
	if err != nil {
		t.Fatalf("ImportItems: %v", err)
	}
	if batchRes.Total != 3 || batchRes.Success != 2 || batchRes.Failed != 1 {
		t.Fatalf("unexpected BatchImportResult: %+v", batchRes)
	}
	if !batchRes.Results[0].OK || !batchRes.Results[1].OK || batchRes.Results[2].OK {
		t.Fatalf("unexpected per-item ok flags: %+v", batchRes.Results)
	}
	if len(batchRes.Results[0].Item.Variants) != 1 || batchRes.Results[0].Item.Variants[0] != batchRes.Results[1].Item.ID {
		t.Fatalf("expected group_as_collection to link batch items, got %+v", batchRes.Results[0].Item)
	}

	newAlphaName := "Alpha Updated"
	newNote := "cross-lib note"
	newRating := 5
	fav := true
	updRes, err := backend.BatchUpdateItems(ctx, mcpserver.BatchUpdateItemsParams{
		Updates: []mcpserver.BatchUpdateItemPatch{
			{ItemID: qAlpha, Name: &newAlphaName, Note: &newNote, AddTags: []string{"edited"}},
			{ItemID: qBeta, Rating: &newRating, Favorite: &fav},
			{ItemID: qBeta + "_missing"},
		},
	})
	if err != nil {
		t.Fatalf("BatchUpdateItems: %v", err)
	}
	if updRes.Total != 3 || updRes.Success != 2 || updRes.Failed != 1 {
		t.Fatalf("unexpected BatchUpdateItemsResult: %+v", updRes)
	}
	if updRes.Results[0].Item.Name != "Alpha Updated" || updRes.Results[0].Item.Note != "cross-lib note" || !slices.Contains(updRes.Results[0].Item.Tags, "edited") {
		t.Fatalf("unexpected updated alpha: %+v", updRes.Results[0].Item)
	}
	if updRes.Results[1].Item.Rating != 5 || !slices.Contains(updRes.Results[1].Item.Tags, FavoriteTagName) {
		t.Fatalf("unexpected updated beta: %+v", updRes.Results[1].Item)
	}

	randAlpha, err := backend.GetRandomItems(ctx, mcpserver.RandomItemsParams{
		Library: libAID,
		Count:   2,
	})
	if err != nil {
		t.Fatalf("GetRandomItems alpha: %v", err)
	}
	if randAlpha.LibraryID != libAID || randAlpha.TotalCandidates < 2 || len(randAlpha.Items) != 2 {
		t.Fatalf("unexpected randAlpha: %+v", randAlpha)
	}
	if randAlpha.Items[0].ID == randAlpha.Items[1].ID {
		t.Fatalf("expected distinct random items, got %+v", randAlpha.Items)
	}

	randFiltered, err := backend.GetRandomItems(ctx, mcpserver.RandomItemsParams{
		Library:    libAID,
		Count:      5,
		ExcludeIDs: []string{randAlpha.Items[0].QualifiedID},
	})
	if err != nil {
		t.Fatalf("GetRandomItems exclude: %v", err)
	}
	if randFiltered.TotalCandidates != randAlpha.TotalCandidates-1 {
		t.Fatalf("expected exclude to reduce candidates by 1, got %d vs %d", randFiltered.TotalCandidates, randAlpha.TotalCandidates)
	}
	for _, it := range randFiltered.Items {
		if it.ID == randAlpha.Items[0].ID {
			t.Fatalf("excluded item %s was returned", it.ID)
		}
	}

	randBeta, err := svc.GetRandomItemFromLibrary(libBID, RandomItemsOptions{})
	if err != nil || randBeta == nil || randBeta.ID != betaItem.ID {
		t.Fatalf("GetRandomItemFromLibrary beta = %+v, err=%v; want %s", randBeta, err, betaItem.ID)
	}

	if _, err := os.Stat(libAPath); err != nil {
		t.Fatalf("expected LibAlpha path to exist: %v", err)
	}

	xferRes, err := backend.TransferItems(ctx, mcpserver.CrossLibraryTransferParams{
		SourceLibrary: libAID,
		TargetLibrary: libBID,
		ItemIDs:       []string{alphaItem.ID},
		Action:        CrossLibraryActionLink,
		LinkSyncMode:  LinkSyncModeBidirectional,
	})
	if err != nil || xferRes.Transferred != 1 {
		t.Fatalf("MCP TransferItems link failed: res=%+v err=%v", xferRes, err)
	}
	linkedIDInBeta := xferRes.Items[0].TargetItemID

	imgs, err := backend.GetItemImages(ctx, libBID, []string{linkedIDInBeta, betaItem.ID}, "thumbnail")
	if err != nil || len(imgs) != 2 || imgs[0].Image == nil || imgs[1].Image == nil {
		t.Fatalf("MCP GetItemImages on linked+local items failed: imgs=%+v err=%v", imgs, err)
	}

	scanRes, err := backend.ManageLibraryLinks(ctx, mcpserver.ManageLibraryLinksParams{
		Library: libBID,
		Action:  "scan",
	})
	if err != nil || scanRes.TotalLinks != 1 || scanRes.Healthy != 1 || scanRes.Broken != 0 {
		t.Fatalf("MCP ManageLibraryLinks scan failed: res=%+v err=%v", scanRes, err)
	}

	matRes, err := backend.ManageLibraryLinks(ctx, mcpserver.ManageLibraryLinksParams{
		Library: libBID,
		Action:  "materialize",
		ItemIDs: []string{linkedIDInBeta},
	})
	if err != nil || matRes.Updated != 1 {
		t.Fatalf("MCP ManageLibraryLinks materialize failed: res=%+v err=%v", matRes, err)
	}
}

func TestPluginSkillSyncWritesReferencesAndCleansStale(t *testing.T) {
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "home")
	t.Setenv("HOME", homeDir)
	t.Setenv("BOWERBIRD_USER_DATA_DIR", filepath.Join(tmp, "userdata"))
	t.Cleanup(func() {
		_ = SyncPluginSkills(nil)
	})

	claudeSkillFile := filepath.Join(homeDir, ".claude", "skills", skills.DefaultSkillName, "SKILL.md")
	claudeRefsDir := filepath.Join(filepath.Dir(claudeSkillFile), skills.DefaultSkillReferencesDir)
	if err := os.MkdirAll(claudeRefsDir, 0o755); err != nil {
		t.Fatalf("mkdir claude refs: %v", err)
	}
	if err := os.WriteFile(claudeSkillFile, []byte("old"), 0o644); err != nil {
		t.Fatalf("seed claude skill: %v", err)
	}
	userCustomRef := filepath.Join(claudeRefsDir, "custom-user-note.md")
	if err := os.WriteFile(userCustomRef, []byte("keep me"), 0o644); err != nil {
		t.Fatalf("seed user custom ref: %v", err)
	}

	if err := SyncPluginSkills([]skills.SkillReference{
		{
			PluginID:    "example.alpha",
			PluginName:  "Alpha",
			Description: "Alpha helper",
			Tools:       []string{"alpha_run"},
			Content:     "# Alpha\nDetails.",
		},
		{
			PluginID:   "example.beta",
			PluginName: "Beta",
			Content:    "# Beta\nDetails.",
		},
	}); err != nil {
		t.Fatalf("SyncPluginSkills initial: %v", err)
	}

	mainData, err := os.ReadFile(BundledSkillPath())
	if err != nil {
		t.Fatalf("read bundled SKILL.md: %v", err)
	}
	if !strings.Contains(string(mainData), "references/example.alpha.md") || !strings.Contains(string(mainData), "references/example.beta.md") {
		t.Fatalf("expected bundled SKILL.md to reference plugin skills, got:\n%s", string(mainData))
	}
	if _, err := os.Stat(filepath.Join(BundledSkillReferencesDir(), "example.alpha.md")); err != nil {
		t.Fatalf("expected bundled alpha reference file: %v", err)
	}

	claudeMainData, err := os.ReadFile(claudeSkillFile)
	if err != nil || !strings.Contains(string(claudeMainData), "references/example.alpha.md") {
		t.Fatalf("expected installed target SKILL.md synced, err=%v", err)
	}

	if err := SyncPluginSkills([]skills.SkillReference{
		{
			PluginID:   "example.alpha",
			PluginName: "Alpha",
			Content:    "# Alpha\nUpdated.",
		},
	}); err != nil {
		t.Fatalf("SyncPluginSkills update: %v", err)
	}

	if _, err := os.Stat(filepath.Join(claudeRefsDir, "example.beta.md")); !os.IsNotExist(err) {
		t.Fatalf("expected stale managed beta reference removed, err=%v", err)
	}
	if _, err := os.Stat(userCustomRef); err != nil {
		t.Fatalf("expected unrelated user file preserved: %v", err)
	}
}

func TestInstallSkillToTargetUsesSymlinkAndMigratesLegacy(t *testing.T) {
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "home")
	t.Setenv("HOME", homeDir)
	t.Setenv("BOWERBIRD_USER_DATA_DIR", filepath.Join(tmp, "userdata"))
	t.Cleanup(func() {
		_ = SyncPluginSkills(nil)
	})

	installedPath, err := InstallSkillToTarget("claude")
	if err != nil {
		t.Fatalf("InstallSkillToTarget(claude): %v", err)
	}
	linkDir := filepath.Dir(installedPath)
	info, err := os.Lstat(linkDir)
	if err != nil {
		t.Fatalf("lstat linkDir: %v", err)
	}
	if !isDirectoryLink(info) {
		t.Fatalf("expected %s to be a symlink, got mode %v", linkDir, info.Mode())
	}
	if !isSkillDirLinkedTo(linkDir, BundledSkillDir()) {
		t.Fatalf("expected %s linked to %s", linkDir, BundledSkillDir())
	}

	var claudeTarget *SkillInstallTarget
	for _, tgt := range ListSkillInstallTargets() {
		if tgt.ID == "claude" {
			cp := tgt
			claudeTarget = &cp
			break
		}
	}
	if claudeTarget == nil || !claudeTarget.Installed || !claudeTarget.Linked {
		t.Fatalf("expected claude target installed & linked, got %+v", claudeTarget)
	}

	if err := SyncPluginSkills([]skills.SkillReference{
		{PluginID: "example.live", PluginName: "Live", Content: "# Live\nAuto synced via symlink."},
	}); err != nil {
		t.Fatalf("SyncPluginSkills live: %v", err)
	}
	refViaLink := filepath.Join(linkDir, skills.DefaultSkillReferencesDir, "example.live.md")
	data, err := os.ReadFile(refViaLink)
	if err != nil || !strings.Contains(string(data), "Auto synced via symlink.") {
		t.Fatalf("expected update visible through symlink, err=%v data=%q", err, string(data))
	}

	if err := os.Remove(linkDir); err != nil {
		t.Fatalf("remove symlink: %v", err)
	}
	if err := os.Symlink(filepath.Join(tmp, "nonexistent-target"), linkDir); err != nil {
		t.Fatalf("create broken symlink: %v", err)
	}
	if _, err := InstallSkillToTarget("claude"); err != nil {
		t.Fatalf("repair broken symlink: %v", err)
	}
	if !isSkillDirLinkedTo(linkDir, BundledSkillDir()) {
		t.Fatalf("expected broken symlink replaced with valid link to %s", BundledSkillDir())
	}

	if err := os.Remove(linkDir); err != nil {
		t.Fatalf("remove repaired symlink: %v", err)
	}
	if err := os.MkdirAll(linkDir, 0o755); err != nil {
		t.Fatalf("mkdir legacy: %v", err)
	}
	if err := os.WriteFile(filepath.Join(linkDir, "SKILL.md"), []byte("legacy"), 0o644); err != nil {
		t.Fatalf("seed legacy SKILL.md: %v", err)
	}
	if _, err := InstallSkillToTarget("claude"); err != nil {
		t.Fatalf("migrate legacy dir: %v", err)
	}
	if !isSkillDirLinkedTo(linkDir, BundledSkillDir()) {
		t.Fatalf("expected legacy dir migrated to symlink")
	}

	agentsDir := filepath.Join(homeDir, ".agents", "skills", skills.DefaultSkillName)
	customFile := filepath.Join(agentsDir, "my-custom.md")
	if err := os.MkdirAll(agentsDir, 0o755); err != nil {
		t.Fatalf("mkdir agents dir: %v", err)
	}
	if err := os.WriteFile(customFile, []byte("keep"), 0o644); err != nil {
		t.Fatalf("seed custom file: %v", err)
	}
	if _, err := InstallSkillToTarget("agents"); err != nil {
		t.Fatalf("install agents with custom file: %v", err)
	}
	if _, err := os.Stat(customFile); err != nil {
		t.Fatalf("expected custom user file preserved when falling back to copy: %v", err)
	}
}
