package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bowerbird/skills"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type fakeBridge struct {
	ctx     WorkspaceContext
	windows []WindowInfo
	lastUpd WorkspaceViewUpdate
}

func (f *fakeBridge) ListWindows() ([]WindowInfo, error) {
	if len(f.windows) > 0 {
		out := make([]WindowInfo, len(f.windows))
		copy(out, f.windows)
		return out, nil
	}
	return []WindowInfo{{
		WindowKey:     f.ctx.WindowKey,
		Focused:       true,
		Visible:       true,
		Library:       f.ctx.Library,
		Nav:           f.ctx.Nav,
		SelectedCount: len(f.ctx.SelectedIDs),
		SelectedIDs:   f.ctx.SelectedIDs,
	}}, nil
}

func (f *fakeBridge) GetWorkspaceContext(includeItems bool) (*WorkspaceContext, error) {
	return f.GetWindowContext("", includeItems)
}

func (f *fakeBridge) GetCanvasState(string) (*CanvasState, error) {
	return f.ctx.CanvasState, nil
}

func (f *fakeBridge) RefreshActiveCanvas(string) {}

func (f *fakeBridge) GetWindowContext(windowKey string, includeItems bool) (*WorkspaceContext, error) {
	if windowKey != "" && windowKey != f.ctx.WindowKey {
		for _, w := range f.windows {
			if w.WindowKey == windowKey {
				return &WorkspaceContext{
					WindowKey:   w.WindowKey,
					Library:     w.Library,
					Nav:         w.Nav,
					SelectedIDs: w.SelectedIDs,
				}, nil
			}
		}
		return nil, ErrWindowNotFound
	}
	cp := f.ctx
	if includeItems && len(cp.SelectedIDs) > 0 {
		cp.SelectedItems = []ItemSummary{{ID: cp.SelectedIDs[0], Name: "Hero"}}
	}
	return &cp, nil
}

func (f *fakeBridge) SetWorkspaceView(update WorkspaceViewUpdate) (*WorkspaceContext, error) {
	f.lastUpd = update
	if update.Nav != "" {
		f.ctx.Nav = update.Nav
	}
	if update.FolderID != "" {
		f.ctx.Nav = "folder"
		f.ctx.FolderID = update.FolderID
	}
	if update.SearchQuery != nil {
		f.ctx.SearchQuery = *update.SearchQuery
	}
	if len(update.SelectItemIDs) > 0 {
		f.ctx.SelectedIDs = update.SelectItemIDs
	}
	return f.GetWorkspaceContext(true)
}

type fakeBackend struct {
	settings        Settings
	bridge          *fakeBridge
	lastTagMode     string
	lastPatch       MetadataPatch
	lastImport      ImportItemParams
	lastBatchImport BatchImportParams
	lastBatchUpdate BatchUpdateItemsParams
	lastReorder     []string
	lastSetGroup    []string
	lastSetCover    string
	lastSetRepl     bool
}

func (f *fakeBackend) GetSettings() Settings { return f.settings }

func (f *fakeBackend) ListLibraries(context.Context) ([]LibraryInfo, error) {
	return []LibraryInfo{{ID: "lib1", Name: "Main", Path: "/tmp/main.library", IsActive: true}}, nil
}

func (f *fakeBackend) GetLibraryStats(context.Context, string) (*LibraryStats, error) {
	return &LibraryStats{Total: 12, UntaggedCount: 3, UncategorizedCount: 4, TrashCount: 1, TopColors: []string{"#FF0000"}}, nil
}

func (f *fakeBackend) ListFolders(context.Context, string) ([]FolderInfo, error) {
	return []FolderInfo{{ID: "f1", Name: "Inspo", ItemCount: 5}}, nil
}

func (f *fakeBackend) ListTags(_ context.Context, _ string, query string) ([]TagInfo, error) {
	all := []TagInfo{{Name: "ui", ItemCount: 3}, {Name: "poster", ItemCount: 2}}
	if query == "" {
		return all, nil
	}
	var out []TagInfo
	for _, t := range all {
		if strings.Contains(t.Name, strings.ToLower(query)) {
			out = append(out, t)
		}
	}
	return out, nil
}

func (f *fakeBackend) SearchItems(_ context.Context, p SearchParams) (*SearchResult, error) {
	return &SearchResult{
		Total:  1,
		Offset: p.Offset,
		Limit:  p.Limit,
		Items:  []ItemSummary{{ID: "item1", Name: "Hero", Tags: []string{"ui"}, Folders: []string{"f1"}}},
	}, nil
}

func (f *fakeBackend) GetRandomItems(_ context.Context, p RandomItemsParams) (*RandomItemsResult, error) {
	return &RandomItemsResult{
		LibraryID:       p.Library,
		TotalCandidates: 1,
		Items:           []ItemDetail{{ID: "item1", Name: "Hero", Tags: []string{"ui"}, Folders: []string{"f1"}}},
	}, nil
}

func (f *fakeBackend) GetItems(_ context.Context, _ string, ids []string) ([]ItemDetail, []string, error) {
	var items []ItemDetail
	var missing []string
	for _, id := range ids {
		if id == "item1" {
			items = append(items, ItemDetail{ID: "item1", Name: "Hero", Note: "keep me", Tags: []string{"ui"}, Folders: []string{"f1"}})
		} else {
			missing = append(missing, id)
		}
	}
	return items, missing, nil
}

func (f *fakeBackend) GetItemImage(_ context.Context, _ string, itemID string, kind string) (*ItemImage, error) {
	return &ItemImage{
		Data:     []byte{0x89, 0x50, 0x4E, 0x47},
		MimeType: "image/png",
		Kind:     kind,
		Width:    100,
		Height:   100,
		Filename: itemID + ".png",
	}, nil
}

func (f *fakeBackend) GetVariantGroup(_ context.Context, _ string, itemID string) (*VariantGroup, error) {
	return &VariantGroup{
		Primary:  &ItemSummary{ID: itemID, Name: "Hero"},
		Variants: []ItemSummary{{ID: "v1", Name: "Hero Alt"}},
	}, nil
}

func (f *fakeBackend) CreateTag(_ context.Context, _ string, name string) (*TagInfo, error) {
	return &TagInfo{Name: name}, nil
}

func (f *fakeBackend) DeleteTag(context.Context, string, string) error { return nil }

func (f *fakeBackend) UpdateItemTags(_ context.Context, _ string, ids []string, mode string, _ []string) (int, error) {
	f.lastTagMode = mode
	return len(ids), nil
}

func (f *fakeBackend) CreateFolder(_ context.Context, _ string, name, parentID string) (*FolderInfo, error) {
	return &FolderInfo{ID: "f_new", Name: name, ParentID: parentID}, nil
}

func (f *fakeBackend) RenameFolder(context.Context, string, string, string) error { return nil }
func (f *fakeBackend) MoveFolder(context.Context, string, string, string) error   { return nil }
func (f *fakeBackend) DeleteFolder(context.Context, string, string) error         { return nil }

func (f *fakeBackend) UpdateItemFolders(_ context.Context, _ string, ids []string, _ string, _ []string, _, _ string) (int, error) {
	return len(ids), nil
}

func (f *fakeBackend) RenameItem(_ context.Context, _ string, id, name string) (*ItemSummary, error) {
	return &ItemSummary{ID: id, Name: name}, nil
}

func (f *fakeBackend) UpdateItemMetadata(_ context.Context, _ string, id string, patch MetadataPatch) (*ItemDetail, error) {
	f.lastPatch = patch
	rating := 0
	if patch.Rating != nil {
		rating = *patch.Rating
	}
	return &ItemDetail{ID: id, Rating: rating}, nil
}

func (f *fakeBackend) ImportItem(_ context.Context, params ImportItemParams) (*ItemDetail, error) {
	f.lastImport = params
	return &ItemDetail{
		ID:     "imp1",
		Name:   params.Name,
		Prompt: params.Prompt,
		Tags:   params.Tags,
	}, nil
}

func (f *fakeBackend) ImportItems(_ context.Context, params BatchImportParams) (*BatchImportResult, error) {
	f.lastBatchImport = params
	results := make([]BatchImportItemResult, len(params.Items))
	for i, it := range params.Items {
		results[i] = BatchImportItemResult{
			Index: i,
			OK:    true,
			Item: &ItemDetail{
				ID:     "imp_batch",
				Name:   it.Name,
				Prompt: it.Prompt,
				Tags:   append(params.Defaults.Tags, it.Tags...),
			},
		}
	}
	return &BatchImportResult{
		Total:   len(params.Items),
		Success: len(params.Items),
		Results: results,
	}, nil
}

func (f *fakeBackend) BatchUpdateItems(_ context.Context, params BatchUpdateItemsParams) (*BatchUpdateItemsResult, error) {
	f.lastBatchUpdate = params
	results := make([]BatchUpdateItemResult, len(params.Updates))
	for i, u := range params.Updates {
		results[i] = BatchUpdateItemResult{
			Index:  i,
			ItemID: u.ItemID,
			OK:     true,
			Item:   &ItemDetail{ID: u.ItemID},
		}
	}
	return &BatchUpdateItemsResult{
		Total:   len(params.Updates),
		Success: len(params.Updates),
		Results: results,
	}, nil
}

func (f *fakeBackend) LinkVariants(_ context.Context, _ string, parentID string, variants []string) (*ItemDetail, error) {
	return &ItemDetail{ID: parentID, Variants: variants}, nil
}

func (f *fakeBackend) UnlinkVariant(_ context.Context, _ string, parentID, _ string) (*ItemDetail, error) {
	return &ItemDetail{ID: parentID}, nil
}

func (f *fakeBackend) SetPrimaryVariant(_ context.Context, _ string, _, newPrimaryID string) (*ItemDetail, error) {
	return &ItemDetail{ID: newPrimaryID}, nil
}

func (f *fakeBackend) ReorderVariants(_ context.Context, _ string, _ string, orderedIDs []string) (*VariantGroup, error) {
	f.lastReorder = orderedIDs
	primary := ItemSummary{ID: orderedIDs[0]}
	variants := make([]ItemSummary, 0, len(orderedIDs)-1)
	for _, id := range orderedIDs[1:] {
		variants = append(variants, ItemSummary{ID: id})
	}
	return &VariantGroup{Primary: &primary, Variants: variants}, nil
}

func (f *fakeBackend) SetVariantGroup(_ context.Context, _ string, itemIDs []string, coverID string, replace bool) (*VariantGroup, error) {
	f.lastSetGroup = itemIDs
	f.lastSetCover = coverID
	f.lastSetRepl = replace
	cover := itemIDs[0]
	if coverID != "" {
		cover = coverID
	}
	primary := ItemSummary{ID: cover}
	var variants []ItemSummary
	for _, id := range itemIDs {
		if id != cover {
			variants = append(variants, ItemSummary{ID: id})
		}
	}
	return &VariantGroup{Primary: &primary, Variants: variants}, nil
}

func (f *fakeBackend) TrashItems(_ context.Context, _ string, ids []string) (int, error) {
	return len(ids), nil
}

func (f *fakeBackend) RestoreItems(_ context.Context, _ string, ids []string) (int, error) {
	return len(ids), nil
}

func (f *fakeBackend) ListCanvases(_ context.Context, _ string) ([]CanvasSummary, error) {
	return []CanvasSummary{{ID: "cv1", Name: "Board", ItemCount: 1}}, nil
}

func (f *fakeBackend) CreateCanvas(_ context.Context, _ string, name string, itemIDs []string) (*CanvasState, error) {
	return &CanvasState{CanvasID: "cv-new", CanvasName: name, NodeCount: len(itemIDs)}, nil
}

func (f *fakeBackend) GetCanvas(_ context.Context, _ string, canvasID string) (*CanvasState, error) {
	return &CanvasState{CanvasID: canvasID, CanvasName: "Board", NodeCount: 1}, nil
}

func (f *fakeBackend) AddItemsToCanvas(_ context.Context, _ string, canvasID string, itemIDs []string) (*CanvasAddResult, error) {
	return &CanvasAddResult{Canvas: &CanvasState{CanvasID: canvasID, CanvasName: "Board", NodeCount: len(itemIDs)}}, nil
}

func (f *fakeBackend) ImportItemToCanvas(_ context.Context, params CanvasImportParams) (*CanvasAddResult, error) {
	return &CanvasAddResult{
		Canvas:     &CanvasState{CanvasID: params.CanvasID, CanvasName: "Board", NodeCount: 1},
		AddedItems: []ItemDetail{{ID: "imp1", Name: params.Name}},
	}, nil
}

func (f *fakeBackend) CreateCanvasItemVersion(_ context.Context, params CanvasVersionParams) (*CanvasVersionResult, error) {
	return &CanvasVersionResult{
		PrimaryItem: &ItemDetail{ID: params.TargetID},
		NewItem:     &ItemDetail{ID: "ver2", Name: params.Name},
	}, nil
}

func (f *fakeBackend) GetAnnotatedNodeImage(_ context.Context, _ string, _ string, _ string) (*ItemImage, error) {
	return &ItemImage{MimeType: "image/png", Data: []byte("png"), Kind: "annotated"}, nil
}

func (f *fakeBackend) RenderCanvas(_ context.Context, params RenderCanvasParams) (*RenderCanvasResult, error) {
	return &RenderCanvasResult{
		Data:     []byte("fake-png"),
		MimeType: "image/png",
		Manifest: RenderCanvasManifest{
			Target:            params.Target,
			CanvasID:          params.CanvasID,
			ImageWidth:        640,
			ImageHeight:       480,
			MimeType:          "image/png",
			Bytes:             8,
			Scale:             1.0,
			TotalNodes:        2,
			RenderedNodeCount: 1,
		},
	}, nil
}

func (f *fakeBackend) CreateCollage(_ context.Context, params CreateCollageParams) (*CreateCollageResult, error) {
	layout := params.Layout
	if layout == "" || layout == "auto" {
		layout = "horizontal"
	}
	return &CreateCollageResult{
		Data:     []byte("fake-collage-png"),
		MimeType: "image/png",
		Manifest: CreateCollageManifest{
			CanvasID:    params.CanvasID,
			Layout:      layout,
			ImageWidth:  800,
			ImageHeight: 400,
			MimeType:    "image/png",
			Bytes:       16,
			Saved:       params.SaveToLibrary,
		},
	}, nil
}

func (f *fakeBackend) WorkspaceBridge() WorkspaceBridge { return f.bridge }

func connectHTTPTestClient(t *testing.T, url string, token string) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	httpClient := &http.Client{}
	if token != "" {
		httpClient.Transport = &bearerRoundTripper{base: http.DefaultTransport, token: token}
	}
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:   url,
		HTTPClient: httpClient,
	}, nil)
	if err != nil {
		t.Fatalf("connect mcp client: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func TestMCPServerSkillToolsAndAuth(t *testing.T) {
	backend := &fakeBackend{
		settings: DefaultSettings(),
		bridge: &fakeBridge{
			ctx: WorkspaceContext{
				WindowKey:   "main",
				Nav:         "all",
				SelectedIDs: []string{"item1"},
			},
			windows: []WindowInfo{
				{WindowKey: "main", Focused: true, Visible: true, Library: &LibraryInfo{ID: "lib1", Name: "Main"}, Nav: "all", SelectedIDs: []string{"item1"}},
				{WindowKey: "main-1", Focused: false, Visible: true, Library: &LibraryInfo{ID: "lib2", Name: "Ref"}, Nav: "recent"},
			},
		},
	}
	srv := New(backend)
	ts := httptest.NewServer(srv.HTTPHandler())
	t.Cleanup(func() {
		ts.CloseClientConnections()
		ts.Close()
	})

	session := connectHTTPTestClient(t, ts.URL, "")
	ctx := context.Background()

	res, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: skills.DefaultSkillURI})
	if err != nil {
		t.Fatalf("read skill resource: %v", err)
	}
	if len(res.Contents) != 1 || !strings.Contains(res.Contents[0].Text, "Bowerbird MCP Skill") {
		t.Fatalf("unexpected skill resource contents: %+v", res.Contents)
	}

	promptRes, err := session.GetPrompt(ctx, &mcp.GetPromptParams{Name: "organize-selection", Arguments: map[string]string{"goal": "tag posters"}})
	if err != nil {
		t.Fatalf("get prompt: %v", err)
	}
	if len(promptRes.Messages) == 0 {
		t.Fatalf("expected prompt messages")
	}

	wsRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_workspace_context",
		Arguments: map[string]any{"include_items": true},
	})
	if err != nil || wsRes.IsError {
		t.Fatalf("get_workspace_context failed: err=%v res=%+v", err, wsRes)
	}
	var wsCtx WorkspaceContext
	if err := json.Unmarshal([]byte(wsRes.Content[0].(*mcp.TextContent).Text), &wsCtx); err != nil {
		t.Fatalf("unmarshal workspace context: %v", err)
	}
	if len(wsCtx.SelectedIDs) != 1 || wsCtx.SelectedIDs[0] != "item1" || len(wsCtx.SelectedItems) != 1 {
		t.Fatalf("unexpected workspace context: %+v", wsCtx)
	}

	winListRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_windows",
		Arguments: map[string]any{},
	})
	if err != nil || winListRes.IsError {
		t.Fatalf("list_windows failed: err=%v res=%+v", err, winListRes)
	}
	var winList listWindowsOutput
	if err := json.Unmarshal([]byte(winListRes.Content[0].(*mcp.TextContent).Text), &winList); err != nil {
		t.Fatalf("unmarshal list_windows: %v", err)
	}
	if len(winList.Windows) != 2 || winList.Windows[1].WindowKey != "main-1" || winList.Windows[1].Library.ID != "lib2" {
		t.Fatalf("unexpected windows list: %+v", winList)
	}

	wsWin2Res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_workspace_context",
		Arguments: map[string]any{"window_key": "main-1"},
	})
	if err != nil || wsWin2Res.IsError {
		t.Fatalf("get_workspace_context(main-1) failed: err=%v res=%+v", err, wsWin2Res)
	}
	var wsCtx2 WorkspaceContext
	_ = json.Unmarshal([]byte(wsWin2Res.Content[0].(*mcp.TextContent).Text), &wsCtx2)
	if wsCtx2.WindowKey != "main-1" || wsCtx2.Library == nil || wsCtx2.Library.ID != "lib2" {
		t.Fatalf("unexpected targeted window context: %+v", wsCtx2)
	}

	batchImpRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "import_items",
		Arguments: map[string]any{
			"tags":                []string{"batch"},
			"group_as_collection": true,
			"items": []map[string]any{
				{"file_path": "/a.png", "name": "A"},
				{"url": "https://example.com/b.png", "name": "B"},
			},
		},
	})
	if err != nil || batchImpRes.IsError || !backend.lastBatchImport.GroupAsCollection || len(backend.lastBatchImport.Items) != 2 {
		t.Fatalf("import_items failed: err=%v res=%+v last=%+v", err, batchImpRes, backend.lastBatchImport)
	}

	batchUpdRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "batch_update_items",
		Arguments: map[string]any{
			"updates": []map[string]any{
				{"item_id": "lib1:item1", "name": "Renamed", "add_tags": []string{"hero"}},
				{"item_id": "lib2:item2", "rating": 4, "note": "ref"},
			},
		},
	})
	if err != nil || batchUpdRes.IsError || len(backend.lastBatchUpdate.Updates) != 2 || backend.lastBatchUpdate.Updates[0].ItemID != "lib1:item1" {
		t.Fatalf("batch_update_items failed: err=%v res=%+v last=%+v", err, batchUpdRes, backend.lastBatchUpdate)
	}

	imgRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_item_image",
		Arguments: map[string]any{"item_id": "item1"},
	})
	if err != nil || imgRes.IsError {
		t.Fatalf("get_item_image failed: err=%v res=%+v", err, imgRes)
	}
	if len(imgRes.Content) != 2 {
		t.Fatalf("expected text + image content, got %d", len(imgRes.Content))
	}
	if img, ok := imgRes.Content[1].(*mcp.ImageContent); !ok || img.MIMEType != "image/png" || len(img.Data) != 4 {
		t.Fatalf("unexpected image content: %#v", imgRes.Content[1])
	}

	tagRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "update_item_tags",
		Arguments: map[string]any{"item_ids": []string{"item1"}, "mode": "add", "tags": []string{"featured"}},
	})
	if err != nil || tagRes.IsError || backend.lastTagMode != "add" {
		t.Fatalf("update_item_tags failed: err=%v res=%+v mode=%s", err, tagRes, backend.lastTagMode)
	}

	trashBlocked, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "trash_items",
		Arguments: map[string]any{"item_ids": []string{"item1"}},
	})
	if err != nil || !trashBlocked.IsError {
		t.Fatalf("expected trash_items to be blocked when AllowTrash=false, err=%v res=%+v", err, trashBlocked)
	}
	delTagBlocked, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "delete_tag",
		Arguments: map[string]any{"name": "hero"},
	})
	if err != nil || !delTagBlocked.IsError {
		t.Fatalf("expected delete_tag to be blocked when AllowTrash=false, err=%v res=%+v", err, delTagBlocked)
	}
	delFolderBlocked, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "delete_folder",
		Arguments: map[string]any{"folder_id": "f1"},
	})
	if err != nil || !delFolderBlocked.IsError {
		t.Fatalf("expected delete_folder to be blocked when AllowTrash=false, err=%v res=%+v", err, delFolderBlocked)
	}
	listCanvasRes, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_canvases"})
	if err != nil || listCanvasRes.IsError {
		t.Fatalf("list_canvases failed: err=%v res=%+v", err, listCanvasRes)
	}
	impCanvasRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "import_to_canvas",
		Arguments: map[string]any{"canvas_id": "cv1", "base64": "AAAA", "name": "New Art"},
	})
	if err != nil || impCanvasRes.IsError {
		t.Fatalf("import_to_canvas failed: err=%v res=%+v", err, impCanvasRes)
	}
	verCanvasRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "create_canvas_item_version",
		Arguments: map[string]any{"canvas_id": "cv1", "target_item_id": "item1", "base64": "BBBB", "name": "Art v2"},
	})
	if err != nil || verCanvasRes.IsError {
		t.Fatalf("create_canvas_item_version failed: err=%v res=%+v", err, verCanvasRes)
	}

	backend.settings.AllowTrash = true
	trashOK, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "trash_items",
		Arguments: map[string]any{"item_ids": []string{"item1"}},
	})
	if err != nil || trashOK.IsError {
		t.Fatalf("expected trash_items to succeed when AllowTrash=true, err=%v res=%+v", err, trashOK)
	}

	badImport, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "import_item",
		Arguments: map[string]any{"file_path": "/a.png", "url": "https://example.com/a.png"},
	})
	if err != nil || !badImport.IsError {
		t.Fatalf("expected import_item with multiple sources to fail, err=%v res=%+v", err, badImport)
	}

	impRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "import_item",
		Arguments: map[string]any{
			"base64":   "data:image/png;base64,iVBORw0KGgo=",
			"filename": "gemini.png",
			"name":     "Gemini Output",
			"prompt":   "minimal poster",
			"tags":     []string{"ai"},
		},
	})
	if err != nil || impRes.IsError || backend.lastImport.Filename != "gemini.png" || backend.lastImport.Prompt != "minimal poster" {
		t.Fatalf("import_item failed: err=%v res=%+v last=%+v", err, impRes, backend.lastImport)
	}

	reorderRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "reorder_variants",
		Arguments: map[string]any{"item_id": "item1", "ordered_ids": []string{"v1", "item1"}},
	})
	if err != nil || reorderRes.IsError || len(backend.lastReorder) != 2 || backend.lastReorder[0] != "v1" {
		t.Fatalf("reorder_variants failed: err=%v res=%+v last=%v", err, reorderRes, backend.lastReorder)
	}

	setGroupRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "set_variant_group",
		Arguments: map[string]any{"item_ids": []string{"a", "b", "c"}, "cover_id": "b", "replace": true},
	})
	if err != nil || setGroupRes.IsError || backend.lastSetCover != "b" || !backend.lastSetRepl {
		t.Fatalf("set_variant_group failed: err=%v res=%+v", err, setGroupRes)
	}

	backend.settings.AllowWrite = false
	roRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "update_item_tags",
		Arguments: map[string]any{"item_ids": []string{"item1"}, "mode": "add", "tags": []string{"blocked"}},
	})
	if err != nil {
		t.Fatalf("unexpected transport error in read-only mode: %v", err)
	}
	if !roRes.IsError {
		t.Fatalf("expected IsError=true when AllowWrite=false")
	}

	trashWithReadOnly, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "trash_items",
		Arguments: map[string]any{"item_ids": []string{"item1"}},
	})
	if err != nil || !trashWithReadOnly.IsError {
		t.Fatalf("expected trash_items to fail when AllowWrite=false even if AllowTrash=true")
	}

	backend.settings.RequireToken = true
	backend.settings.Token = "secret-token-123"
	resp, err := http.Post(ts.URL, "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("post without token: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", resp.StatusCode)
	}

	authedSession := connectHTTPTestClient(t, ts.URL, "secret-token-123")
	skillRes, err := authedSession.CallTool(ctx, &mcp.CallToolParams{Name: "get_skill", Arguments: map[string]any{}})
	if err != nil || skillRes.IsError {
		t.Fatalf("authed get_skill failed: err=%v res=%+v", err, skillRes)
	}

	backend.settings.Enabled = false
	resp2, err := http.Post(ts.URL, "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("post when disabled: %v", err)
	}
	_ = resp2.Body.Close()
	if resp2.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when disabled, got %d", resp2.StatusCode)
	}
}

func TestStdioBridgePump(t *testing.T) {
	backend := &fakeBackend{settings: DefaultSettings()}
	srv := New(backend)

	clientSide, bridgeLocal := mcp.NewInMemoryTransports()
	bridgeRemote, serverSide := mcp.NewInMemoryTransports()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	serverSession, err := srv.MCPServer().Connect(ctx, serverSide, nil)
	if err != nil {
		t.Fatalf("connect server: %v", err)
	}
	defer serverSession.Close()

	localConn, err := bridgeLocal.Connect(ctx)
	if err != nil {
		t.Fatalf("connect bridge local: %v", err)
	}
	remoteConn, err := bridgeRemote.Connect(ctx)
	if err != nil {
		t.Fatalf("connect bridge remote: %v", err)
	}
	pumpDone := make(chan error, 1)
	go func() {
		pumpDone <- pumpConnections(ctx, localConn, remoteConn)
	}()

	client := mcp.NewClient(&mcp.Implementation{Name: "stdio-client", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, clientSide, nil)
	if err != nil {
		t.Fatalf("connect stdio client: %v", err)
	}
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_libraries", Arguments: map[string]any{}})
	if err != nil || res.IsError {
		t.Fatalf("bridged list_libraries failed: err=%v res=%+v", err, res)
	}
	_ = session.Close()
	cancel()
	if err := <-pumpDone; err != nil {
		t.Fatalf("pump error: %v", err)
	}
}

func TestQualifiedIDHelpers(t *testing.T) {
	if got := FormatQualifiedID("lib_123", "abc456"); got != "lib_123:abc456" {
		t.Fatalf("FormatQualifiedID = %q", got)
	}
	if got := FormatQualifiedID("", "abc456"); got != "abc456" {
		t.Fatalf("FormatQualifiedID empty lib = %q", got)
	}

	lib, id := ParseItemRef("lib_123:abc456")
	if lib != "lib_123" || id != "abc456" {
		t.Fatalf("ParseItemRef qualified = (%q, %q)", lib, id)
	}
	lib, id = ParseItemRef("abc456")
	if lib != "" || id != "abc456" {
		t.Fatalf("ParseItemRef raw = (%q, %q)", lib, id)
	}
	lib, id = ParseItemRef("C:\\tmp\\a.png")
	if lib != "" || id != "C:\\tmp\\a.png" {
		t.Fatalf("ParseItemRef windows path = (%q, %q)", lib, id)
	}

	rLib, rID, err := ResolveItemRef("", "lib_123:abc456")
	if err != nil || rLib != "lib_123" || rID != "abc456" {
		t.Fatalf("ResolveItemRef auto-route = (%q, %q, %v)", rLib, rID, err)
	}
	if _, _, err := ResolveItemRef("lib_other", "lib_123:abc456"); err == nil {
		t.Fatalf("expected mismatch error when explicit library conflicts with qualified ID")
	}
}

func TestRenderCanvasMCPToolAndPrompt(t *testing.T) {
	if Version != "1.3.0" {
		t.Fatalf("Version = %q, want 1.3.0", Version)
	}
	backend := &fakeBackend{settings: Settings{Enabled: true, AllowWrite: true}}
	srv := New(backend)
	ts := httptest.NewServer(srv.HTTPHandler())
	defer ts.Close()

	session := connectHTTPTestClient(t, ts.URL, "")
	defer session.Close()

	ctx := context.Background()
	res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "render_canvas",
		Arguments: map[string]any{
			"canvas_id": "cv1",
			"target":    "all",
		},
	})
	if err != nil || res.IsError {
		t.Fatalf("render_canvas failed: err=%v res=%+v", err, res)
	}
	if len(res.Content) != 2 {
		t.Fatalf("expected 2 content parts (manifest text + image), got %d", len(res.Content))
	}
	textPart, ok := res.Content[0].(*mcp.TextContent)
	if !ok || !strings.Contains(textPart.Text, `"canvasId":"cv1"`) {
		t.Fatalf("unexpected manifest part: %#v", res.Content[0])
	}
	imgPart, ok := res.Content[1].(*mcp.ImageContent)
	if !ok || imgPart.MIMEType != "image/png" || len(imgPart.Data) == 0 {
		t.Fatalf("unexpected image part: %#v", res.Content[1])
	}

	promptRes, err := session.GetPrompt(ctx, &mcp.GetPromptParams{
		Name:      "inspect-canvas",
		Arguments: map[string]string{"target": "selection"},
	})
	if err != nil || len(promptRes.Messages) == 0 {
		t.Fatalf("GetPrompt inspect-canvas failed: err=%v res=%+v", err, promptRes)
	}

	collageRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_collage",
		Arguments: map[string]any{
			"item_ids":        []string{"i1", "i2"},
			"layout":          "horizontal",
			"save_to_library": true,
		},
	})
	if err != nil || collageRes.IsError {
		t.Fatalf("create_collage failed: err=%v res=%+v", err, collageRes)
	}
	if len(collageRes.Content) != 2 {
		t.Fatalf("expected 2 content parts for create_collage, got %d", len(collageRes.Content))
	}
	cText, ok := collageRes.Content[0].(*mcp.TextContent)
	if !ok || !strings.Contains(cText.Text, `"layout":"horizontal"`) || !strings.Contains(cText.Text, `"saved":true`) {
		t.Fatalf("unexpected collage manifest part: %#v", collageRes.Content[0])
	}
	cImg, ok := collageRes.Content[1].(*mcp.ImageContent)
	if !ok || cImg.MIMEType != "image/png" || len(cImg.Data) == 0 {
		t.Fatalf("unexpected collage image part: %#v", collageRes.Content[1])
	}
}
