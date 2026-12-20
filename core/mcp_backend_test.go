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
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"bowerbird/pkg/mcpserver"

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
		Name:      "create_folder",
		Arguments: map[string]any{"name": "Design"},
	})
	if err != nil || parentRes.IsError {
		t.Fatalf("create_folder parent failed: err=%v res=%+v", err, parentRes)
	}
	var parentFolder mcpserver.FolderInfo
	_ = json.Unmarshal([]byte(parentRes.Content[0].(*mcp.TextContent).Text), &parentFolder)

	childRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "create_folder",
		Arguments: map[string]any{"name": "Posters", "parent_id": parentFolder.ID},
	})
	if err != nil || childRes.IsError {
		t.Fatalf("create_folder child failed: err=%v res=%+v", err, childRes)
	}
	var childFolder mcpserver.FolderInfo
	_ = json.Unmarshal([]byte(childRes.Content[0].(*mcp.TextContent).Text), &childFolder)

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
		Name: "update_item_metadata",
		Arguments: map[string]any{
			"item_id":  itemA.ID,
			"rating":   5,
			"favorite": true,
		},
	}); err != nil || res.IsError {
		t.Fatalf("update_item_metadata failed: err=%v res=%+v", err, res)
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
		Name:      "get_item_image",
		Arguments: map[string]any{"item_id": itemA.ID, "kind": "thumbnail"},
	})
	if err != nil || imgRes.IsError || len(imgRes.Content) != 2 {
		t.Fatalf("get_item_image failed: err=%v res=%+v", err, imgRes)
	}
	imgContent, ok := imgRes.Content[1].(*mcp.ImageContent)
	if !ok || !strings.HasPrefix(imgContent.MIMEType, "image/") || len(imgContent.Data) == 0 {
		t.Fatalf("unexpected image content: %#v", imgRes.Content[1])
	}

	if res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "link_variants",
		Arguments: map[string]any{"parent_id": itemA.ID, "variant_ids": []string{itemB.ID}},
	}); err != nil || res.IsError {
		t.Fatalf("link_variants failed: err=%v res=%+v", err, res)
	}

	vgRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_variant_group",
		Arguments: map[string]any{"item_id": itemB.ID},
	})
	if err != nil || vgRes.IsError {
		t.Fatalf("get_variant_group failed: err=%v res=%+v", err, vgRes)
	}
	var vg mcpserver.VariantGroup
	_ = json.Unmarshal([]byte(vgRes.Content[0].(*mcp.TextContent).Text), &vg)
	if vg.Primary == nil || vg.Primary.ID != itemA.ID || len(vg.Variants) != 1 || vg.Variants[0].ID != itemB.ID {
		t.Fatalf("unexpected variant group: %+v", vg)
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
