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
	settings           Settings
	bridge             *fakeBridge
	lastTagMode        string
	lastBatchImport    BatchImportParams
	lastBatchUpdate    BatchUpdateItemsParams
	lastVariantOps     []VariantOperation
	lastTransfer       CrossLibraryTransferParams
	lastManageLinks    ManageLibraryLinksParams
	lastImageIDs       []string
}

func (f *fakeBackend) GetSettings() Settings { return f.settings }

func (f *fakeBackend) ListLibraries(context.Context) ([]LibraryInfo, error) {
	return []LibraryInfo{{ID: "lib1", Name: "Main", Path: "/tmp/main.library", IsActive: true}}, nil
}

func (f *fakeBackend) GetLibraryStats(_ context.Context, libraries []string) ([]LibraryStats, error) {
	n := len(libraries)
	if n == 0 {
		n = 1
	}
	out := make([]LibraryStats, n)
	for i := range out {
		out[i] = LibraryStats{Total: 12, UntaggedCount: 3, UncategorizedCount: 4, TrashCount: 1, TopColors: []string{"#FF0000"}}
	}
	return out, nil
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

func (f *fakeBackend) GetItemImages(_ context.Context, _ string, itemIDs []string, kind string) ([]ItemImageEntry, error) {
	f.lastImageIDs = itemIDs
	out := make([]ItemImageEntry, 0, len(itemIDs))
	for _, id := range itemIDs {
		out = append(out, ItemImageEntry{
			ItemID: id,
			Image: &ItemImage{
				Data:     []byte{0x89, 0x50, 0x4E, 0x47},
				MimeType: "image/png",
				Kind:     kind,
				Width:    100,
				Height:   100,
				Filename: id + ".png",
			},
		})
	}
	return out, nil
}

func (f *fakeBackend) GetVariantGroups(_ context.Context, _ string, itemIDs []string) ([]VariantGroupEntry, error) {
	out := make([]VariantGroupEntry, 0, len(itemIDs))
	for _, id := range itemIDs {
		out = append(out, VariantGroupEntry{
			ItemID: id,
			Group: &VariantGroup{
				Primary:  &ItemSummary{ID: id, Name: "Hero"},
				Variants: []ItemSummary{{ID: "v1", Name: "Hero Alt"}},
			},
		})
	}
	return out, nil
}

func (f *fakeBackend) CreateTags(_ context.Context, _ string, names []string) (*TagBatchResult, error) {
	results := make([]TagBatchItemResult, len(names))
	for i, n := range names {
		results[i] = TagBatchItemResult{Name: n, OK: true, Tag: &TagInfo{Name: n}}
	}
	return &TagBatchResult{Total: len(names), Success: len(names), Results: results}, nil
}

func (f *fakeBackend) DeleteTags(_ context.Context, _ string, names []string) (*TagBatchResult, error) {
	results := make([]TagBatchItemResult, len(names))
	for i, n := range names {
		results[i] = TagBatchItemResult{Name: n, OK: true}
	}
	return &TagBatchResult{Total: len(names), Success: len(names), Results: results}, nil
}

func (f *fakeBackend) UpdateItemTags(_ context.Context, _ string, ids []string, mode string, _ []string) (int, error) {
	f.lastTagMode = mode
	return len(ids), nil
}

func (f *fakeBackend) CreateFolders(_ context.Context, _ string, folders []CreateFolderSpec) (*FolderBatchResult, error) {
	results := make([]FolderBatchItemResult, len(folders))
	for i, spec := range folders {
		results[i] = FolderBatchItemResult{
			Index:    i,
			FolderID: "f_new",
			Name:     spec.Name,
			OK:       true,
			Folder:   &FolderInfo{ID: "f_new", Name: spec.Name, ParentID: spec.ParentID},
		}
	}
	return &FolderBatchResult{Total: len(folders), Success: len(folders), Results: results}, nil
}

func (f *fakeBackend) UpdateFolders(_ context.Context, _ string, updates []UpdateFolderSpec) (*FolderBatchResult, error) {
	results := make([]FolderBatchItemResult, len(updates))
	for i, u := range updates {
		results[i] = FolderBatchItemResult{Index: i, FolderID: u.FolderID, OK: true}
	}
	return &FolderBatchResult{Total: len(updates), Success: len(updates), Results: results}, nil
}

func (f *fakeBackend) DeleteFolders(_ context.Context, _ string, folderIDs []string) (*FolderBatchResult, error) {
	results := make([]FolderBatchItemResult, len(folderIDs))
	for i, fid := range folderIDs {
		results[i] = FolderBatchItemResult{Index: i, FolderID: fid, OK: true}
	}
	return &FolderBatchResult{Total: len(folderIDs), Success: len(folderIDs), Results: results}, nil
}

func (f *fakeBackend) UpdateItemFolders(_ context.Context, _ string, ids []string, _ string, _ []string, _, _ string) (int, error) {
	return len(ids), nil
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

func (f *fakeBackend) UpdateVariantGroups(_ context.Context, _ string, ops []VariantOperation) (*BatchVariantResult, error) {
	f.lastVariantOps = ops
	results := make([]VariantOperationResult, len(ops))
	for i, op := range ops {
		results[i] = VariantOperationResult{
			Index:  i,
			Action: op.Action,
			OK:     true,
			Group:  &VariantGroup{Primary: &ItemSummary{ID: "a"}},
		}
	}
	return &BatchVariantResult{Total: len(ops), Success: len(ops), Results: results}, nil
}

func (f *fakeBackend) TransferItems(_ context.Context, params CrossLibraryTransferParams) (*CrossLibraryTransferResult, error) {
	f.lastTransfer = params
	items := make([]CrossLibraryTransferItemResult, len(params.ItemIDs))
	for i, id := range params.ItemIDs {
		items[i] = CrossLibraryTransferItemResult{SourceItemID: id, TargetItemID: "dst_" + id}
	}
	return &CrossLibraryTransferResult{
		Action:      params.Action,
		Transferred: len(params.ItemIDs),
		Items:       items,
	}, nil
}

func (f *fakeBackend) ManageLibraryLinks(_ context.Context, params ManageLibraryLinksParams) (*ManageLibraryLinksResult, error) {
	f.lastManageLinks = params
	return &ManageLibraryLinksResult{Action: params.Action, TotalLinks: 2, Healthy: 2}, nil
}

func (f *fakeBackend) TrashItems(_ context.Context, _ string, ids []string) (int, error) {
	return len(ids), nil
}

func (f *fakeBackend) RestoreItems(_ context.Context, _ string, ids []string) (int, error) {
	return len(ids), nil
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
		Name: "update_items",
		Arguments: map[string]any{
			"updates": []map[string]any{
				{"item_id": "lib1:item1", "name": "Renamed", "add_tags": []string{"hero"}},
				{"item_id": "lib2:item2", "rating": 4, "note": "ref"},
			},
		},
	})
	if err != nil || batchUpdRes.IsError || len(backend.lastBatchUpdate.Updates) != 2 || backend.lastBatchUpdate.Updates[0].ItemID != "lib1:item1" {
		t.Fatalf("update_items failed: err=%v res=%+v last=%+v", err, batchUpdRes, backend.lastBatchUpdate)
	}

	imgRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_item_images",
		Arguments: map[string]any{"item_ids": []string{"item1", "item2"}},
	})
	if err != nil || imgRes.IsError {
		t.Fatalf("get_item_images failed: err=%v res=%+v", err, imgRes)
	}
	if len(imgRes.Content) != 4 {
		t.Fatalf("expected 2x (text + image) content, got %d", len(imgRes.Content))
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
		Name:      "delete_tags",
		Arguments: map[string]any{"names": []string{"hero"}},
	})
	if err != nil || !delTagBlocked.IsError {
		t.Fatalf("expected delete_tags to be blocked when AllowTrash=false, err=%v res=%+v", err, delTagBlocked)
	}
	delFolderBlocked, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "delete_folders",
		Arguments: map[string]any{"folder_ids": []string{"f1"}},
	})
	if err != nil || !delFolderBlocked.IsError {
		t.Fatalf("expected delete_folders to be blocked when AllowTrash=false, err=%v res=%+v", err, delFolderBlocked)
	}

	backend.settings.AllowTrash = true
	trashOK, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "trash_items",
		Arguments: map[string]any{"item_ids": []string{"item1"}},
	})
	if err != nil || trashOK.IsError {
		t.Fatalf("expected trash_items to succeed when AllowTrash=true, err=%v res=%+v", err, trashOK)
	}

	singleImpRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "import_items",
		Arguments: map[string]any{
			"items": []map[string]any{{
				"base64":   "data:image/png;base64,iVBORw0KGgo=",
				"filename": "gemini.png",
				"name":     "Gemini Output",
				"prompt":   "minimal poster",
				"tags":     []string{"ai"},
			}},
		},
	})
	if err != nil || singleImpRes.IsError || len(backend.lastBatchImport.Items) != 1 || backend.lastBatchImport.Items[0].Filename != "gemini.png" {
		t.Fatalf("single import_items failed: err=%v res=%+v last=%+v", err, singleImpRes, backend.lastBatchImport)
	}

	varOpsRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "update_variant_groups",
		Arguments: map[string]any{
			"operations": []map[string]any{
				{"action": "set", "item_ids": []string{"a", "b", "c"}, "cover_id": "b", "replace": true},
				{"action": "reorder", "item_id": "item1", "ordered_ids": []string{"v1", "item1"}},
			},
		},
	})
	if err != nil || varOpsRes.IsError || len(backend.lastVariantOps) != 2 || backend.lastVariantOps[0].CoverID != "b" {
		t.Fatalf("update_variant_groups failed: err=%v res=%+v last=%+v", err, varOpsRes, backend.lastVariantOps)
	}

	xferRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "transfer_items",
		Arguments: map[string]any{
			"target_library": "lib2",
			"item_ids":       []string{"item1"},
			"action":         "link",
			"link_sync_mode": "bidirectional",
		},
	})
	if err != nil || xferRes.IsError || backend.lastTransfer.Action != "link" || len(backend.lastTransfer.ItemIDs) != 1 {
		t.Fatalf("transfer_items failed: err=%v res=%+v last=%+v", err, xferRes, backend.lastTransfer)
	}

	scanRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "manage_library_links",
		Arguments: map[string]any{"action": "scan"},
	})
	if err != nil || scanRes.IsError || backend.lastManageLinks.Action != "scan" {
		t.Fatalf("manage_library_links(scan) failed: err=%v res=%+v", err, scanRes)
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
