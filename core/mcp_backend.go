package core

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"bowerbird/pkg/mcpserver"
)

const MCPSettingsChangedEvent = "mcp-settings-changed"
const MCPActivityChangedEvent = "mcp-activity-changed"

type MCPStatus struct {
	Enabled      bool   `json:"enabled"`
	AllowWrite   bool   `json:"allowWrite"`
	AllowTrash   bool   `json:"allowTrash"`
	Running      bool   `json:"running"`
	Error        string `json:"error,omitempty"`
	RequireToken bool   `json:"requireToken"`
	HasToken     bool   `json:"hasToken"`
	Token        string `json:"token,omitempty"`
	Port         int    `json:"port"`
	EndpointURL  string `json:"endpointUrl"`
	SkillPath    string `json:"skillPath"`
	SkillURI     string `json:"skillUri"`
}

const maxConcurrentMCPImports = 4

type mcpBackend struct {
	manager   *LibraryManager
	importSem chan struct{}
}

func newMCPBackend(manager *LibraryManager) *mcpBackend {
	return &mcpBackend{
		manager:   manager,
		importSem: make(chan struct{}, maxConcurrentMCPImports),
	}
}

func (b *mcpBackend) GetSettings() mcpserver.Settings {
	if b == nil || b.manager == nil || b.manager.userData == nil {
		return mcpserver.DefaultSettings()
	}
	return b.manager.userData.GetMCPSettings()
}

func (b *mcpBackend) WorkspaceBridge() mcpserver.WorkspaceBridge {
	if b == nil || b.manager == nil {
		return nil
	}
	h := b.manager.Host()
	if h == nil {
		return nil
	}
	if provider, ok := h.(WorkspaceStateProvider); ok {
		return provider
	}
	return nil
}

func (b *mcpBackend) resolveManager(library string) (*LibraryManager, func(), error) {
	noop := func() {}
	if b == nil || b.manager == nil {
		return nil, noop, mcpserver.ErrNoActiveLibrary
	}
	return resolveLibraryManager(b.manager, b.manager, b.WorkspaceBridge(), library)
}

func resolveLibraryManager(preferred, root *LibraryManager, bridge mcpserver.WorkspaceBridge, library string) (*LibraryManager, func(), error) {
	noop := func() {}
	if root == nil && preferred == nil {
		return nil, noop, mcpserver.ErrNoActiveLibrary
	}
	if root == nil {
		root = preferred
	}
	if preferred == nil {
		preferred = root
	}

	req := strings.TrimSpace(library)
	if req == "" {
		if bridge != nil {
			if ctxSnap, err := bridge.GetWorkspaceContext(false); err == nil && ctxSnap != nil && ctxSnap.Library != nil && ctxSnap.Library.Path != "" {
				req = ctxSnap.Library.Path
			}
		}
	}

	if req == "" {
		if preferred.GetActiveLibrary() != nil {
			return preferred, noop, nil
		}
		if root.GetActiveLibrary() != nil {
			return root, noop, nil
		}
		if pool := root.Pool(); pool != nil {
			if active := pool.AnyActive(); active != nil {
				return active, noop, nil
			}
		}
		return nil, noop, mcpserver.ErrNoActiveLibrary
	}

	cleanReq := filepath.Clean(req)
	if active := preferred.GetActiveLibrary(); active != nil {
		if active.ID == req || filepath.Clean(active.Path) == cleanReq || strings.EqualFold(active.Name, req) {
			return preferred, noop, nil
		}
	}
	if active := root.GetActiveLibrary(); active != nil {
		if active.ID == req || filepath.Clean(active.Path) == cleanReq || strings.EqualFold(active.Name, req) {
			return root, noop, nil
		}
	}

	targetPath := ""
	if info, err := os.Stat(cleanReq); err == nil && info.IsDir() {
		if _, metaErr := os.Stat(filepath.Join(cleanReq, "library.json")); metaErr == nil {
			targetPath = cleanReq
		}
	}

	if targetPath == "" {
		if bridge != nil {
			if wins, wErr := bridge.ListWindows(); wErr == nil {
				for _, w := range wins {
					if w.Library == nil || w.Library.Path == "" {
						continue
					}
					if w.Library.ID == req || filepath.Clean(w.Library.Path) == cleanReq || strings.EqualFold(w.Library.Name, req) {
						targetPath = filepath.Clean(w.Library.Path)
						break
					}
				}
			}
		}
	}

	if targetPath == "" && root.userData != nil {
		for _, p := range root.userData.GetRecentLibraries() {
			if filepath.Clean(p) == cleanReq {
				targetPath = p
				break
			}
			if meta := readLibraryManifestFile(p); meta != nil && (meta.ID == req || strings.EqualFold(meta.Name, req)) {
				targetPath = p
				break
			}
		}
	}

	if targetPath == "" {
		return nil, noop, fmt.Errorf("%w: %s", mcpserver.ErrLibraryNotFound, req)
	}

	if pool := root.Pool(); pool != nil {
		acquired, err := pool.Acquire(targetPath)
		if err != nil {
			return nil, noop, err
		}
		return acquired, func() { pool.Release(acquired) }, nil
	}

	return nil, noop, mcpserver.ErrNoActiveLibrary
}

func readLibraryManifestFile(libPath string) *LibraryInfo {
	raw, err := os.ReadFile(filepath.Join(libPath, "library.json"))
	if err != nil {
		return nil
	}
	var info LibraryInfo
	if err := json.Unmarshal(raw, &info); err != nil {
		return nil
	}
	info.Path = libPath
	return &info
}

func (b *mcpBackend) notifyMutation(mgr *LibraryManager, event string) {
	var emittedHost Host
	if mgr != nil {
		emittedHost = mgr.Host()
		mgr.emit(event, nil)
	}
	if b != nil && b.manager != nil && b.manager != mgr {
		if b.manager.Host() != emittedHost {
			b.manager.emit(event, nil)
		}
	}
}

func managerLibraryID(mgr *LibraryManager) string {
	if mgr == nil {
		return ""
	}
	if active := mgr.GetActiveLibrary(); active != nil {
		return active.ID
	}
	return ""
}

type itemRefGroup struct {
	library string
	ids     []string
}

func groupItemRefs(explicitLibrary string, rawIDs []string) ([]itemRefGroup, error) {
	groups := make([]itemRefGroup, 0, 1)
	indexByLib := make(map[string]int, 1)
	for _, raw := range rawIDs {
		lib, id, err := mcpserver.ResolveItemRef(explicitLibrary, raw)
		if err != nil {
			return nil, err
		}
		if id == "" {
			continue
		}
		if idx, ok := indexByLib[lib]; ok {
			if !slices.Contains(groups[idx].ids, id) {
				groups[idx].ids = append(groups[idx].ids, id)
			}
			continue
		}
		indexByLib[lib] = len(groups)
		groups = append(groups, itemRefGroup{library: lib, ids: []string{id}})
	}
	return groups, nil
}

func sameLibraryItemRefs(explicitLibrary string, rawIDs []string) (string, []string, error) {
	resolvedLib := strings.TrimSpace(explicitLibrary)
	ids := make([]string, 0, len(rawIDs))
	for _, raw := range rawIDs {
		refLib, id, err := mcpserver.ResolveItemRef(resolvedLib, raw)
		if err != nil {
			return "", nil, err
		}
		if id == "" {
			continue
		}
		if resolvedLib == "" {
			resolvedLib = refLib
		} else if refLib != "" && refLib != resolvedLib {
			return "", nil, fmt.Errorf("%w: %s vs %s", mcpserver.ErrLibraryMismatch, refLib, resolvedLib)
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return resolvedLib, ids, nil
}

func (b *mcpBackend) resolveItemManager(explicitLibrary string, rawItemID string) (*LibraryManager, string, func(), error) {
	noop := func() {}
	lib, id, err := mcpserver.ResolveItemRef(explicitLibrary, rawItemID)
	if err != nil {
		return nil, "", noop, err
	}
	mgr, release, err := b.resolveManager(lib)
	if err != nil {
		return nil, "", noop, err
	}
	return mgr, id, release, nil
}

func (b *mcpBackend) ListLibraries(_ context.Context) ([]mcpserver.LibraryInfo, error) {
	if b == nil || b.manager == nil {
		return []mcpserver.LibraryInfo{}, nil
	}

	activePath := ""
	var activeLib *LibraryInfo
	windowKeysByPath := make(map[string][]string)
	openLibByPath := make(map[string]*mcpserver.LibraryInfo)
	if bridge := b.WorkspaceBridge(); bridge != nil {
		if wins, err := bridge.ListWindows(); err == nil {
			for _, w := range wins {
				if w.Library == nil || w.Library.Path == "" {
					continue
				}
				clean := filepath.Clean(w.Library.Path)
				if !slices.Contains(windowKeysByPath[clean], w.WindowKey) {
					windowKeysByPath[clean] = append(windowKeysByPath[clean], w.WindowKey)
				}
				if _, ok := openLibByPath[clean]; !ok {
					cp := *w.Library
					openLibByPath[clean] = &cp
				}
				if w.Focused && activePath == "" {
					activePath = clean
				}
			}
		}
		if activePath == "" {
			if snap, err := bridge.GetWorkspaceContext(false); err == nil && snap != nil && snap.Library != nil && snap.Library.Path != "" {
				activePath = filepath.Clean(snap.Library.Path)
			}
		}
	}
	if active := b.manager.GetActiveLibrary(); active != nil {
		activeLib = active
		if activePath == "" {
			activePath = filepath.Clean(active.Path)
		}
	}

	seen := make(map[string]struct{})
	var paths []string
	addPath := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		if _, ok := seen[clean]; ok {
			return
		}
		seen[clean] = struct{}{}
		paths = append(paths, clean)
	}
	addPath(activePath)
	for p := range openLibByPath {
		addPath(p)
	}
	if activeLib != nil {
		addPath(activeLib.Path)
	}
	if b.manager.userData != nil {
		for _, p := range b.manager.userData.GetRecentLibraries() {
			addPath(p)
		}
	}

	out := make([]mcpserver.LibraryInfo, 0, len(paths))
	for _, p := range paths {
		isActive := p == activePath
		var info *LibraryInfo
		if activeLib != nil && filepath.Clean(activeLib.Path) == p {
			info = activeLib
		} else if meta := readLibraryManifestFile(p); meta != nil {
			info = meta
		} else if openLib, ok := openLibByPath[p]; ok {
			info = &LibraryInfo{
				ID:        openLib.ID,
				Name:      openLib.Name,
				Path:      p,
				Icon:      openLib.Icon,
				ItemCount: openLib.ItemCount,
			}
		} else if _, err := os.Stat(p); err == nil {
			info = &LibraryInfo{
				ID:   filepath.Base(p),
				Name: strings.TrimSuffix(filepath.Base(p), ".library"),
				Path: p,
			}
		} else {
			continue
		}
		name := info.Name
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(p), ".library")
		}
		out = append(out, mcpserver.LibraryInfo{
			ID:         info.ID,
			Name:       name,
			Path:       p,
			Icon:       info.Icon,
			ItemCount:  info.ItemCount,
			IsActive:   isActive,
			WindowKeys: windowKeysByPath[p],
		})
	}
	return out, nil
}

func (b *mcpBackend) GetLibraryStats(_ context.Context, libraries []string) ([]mcpserver.LibraryStats, error) {
	targets := libraries
	if len(targets) == 0 {
		targets = []string{""}
	}
	out := make([]mcpserver.LibraryStats, 0, len(targets))
	for _, lib := range targets {
		mgr, release, err := b.resolveManager(lib)
		if err != nil {
			return nil, err
		}
		ws, err := mgr.WorkspaceStats("desc")
		if err != nil {
			release()
			return nil, err
		}
		trash, err := mgr.GetTrashCount()
		if err != nil {
			release()
			return nil, err
		}
		topColors := ws.TopColors
		if topColors == nil {
			topColors = []string{}
		}
		var libInfo *mcpserver.LibraryInfo
		if active := mgr.GetActiveLibrary(); active != nil {
			libInfo = &mcpserver.LibraryInfo{
				ID:        active.ID,
				Name:      active.Name,
				Path:      active.Path,
				Icon:      active.Icon,
				ItemCount: int64(ws.Total),
				IsActive:  true,
			}
		}
		out = append(out, mcpserver.LibraryStats{
			Library:            libInfo,
			Total:              ws.Total,
			UntaggedCount:      ws.UntaggedCount,
			UncategorizedCount: ws.UncategorizedCount,
			TrashCount:         trash,
			TotalSize:          ws.TotalSize,
			TopColors:          topColors,
		})
		release()
	}
	return out, nil
}

func (b *mcpBackend) ListFolders(_ context.Context, library string) ([]mcpserver.FolderInfo, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()

	folders, err := mgr.GetFolders()
	if err != nil {
		return nil, err
	}
	return toMCPFolders(folders), nil
}

func (b *mcpBackend) ListTags(_ context.Context, library string, query string) ([]mcpserver.TagInfo, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()

	tags, err := mgr.GetTags()
	if err != nil {
		return nil, err
	}
	needle := strings.ToLower(strings.TrimSpace(query))
	out := make([]mcpserver.TagInfo, 0, len(tags))
	for _, t := range tags {
		if needle != "" && !strings.Contains(strings.ToLower(t.Name), needle) {
			continue
		}
		out = append(out, mcpserver.TagInfo{
			Name:      t.Name,
			CreatedAt: t.CreatedAt,
			ItemCount: t.ItemCount,
		})
	}
	return out, nil
}

func (b *mcpBackend) SearchItems(_ context.Context, params mcpserver.SearchParams) (*mcpserver.SearchResult, error) {
	mgr, release, err := b.resolveManager(params.Library)
	if err != nil {
		return nil, err
	}
	defer release()

	spec := QuerySpec{}
	if strings.TrimSpace(params.Query) != "" {
		parsed, err := ParseQuery(params.Query)
		if err != nil {
			return nil, err
		}
		spec = parsed
	}
	if err := mergeSearchParams(&spec, params); err != nil {
		return nil, err
	}

	var folderScope []string
	if fid := strings.TrimSpace(params.FolderID); fid != "" {
		if params.IncludeSubfolders {
			folders, err := mgr.GetFolders()
			if err != nil {
				return nil, err
			}
			folderScope = collectFolderSubtreeIDs(folders, fid)
		} else {
			folderScope = []string{fid}
		}
	}

	sortOrder := strings.TrimSpace(params.Sort)
	if sortOrder == "" {
		sortOrder = "desc"
	}

	libID := managerLibraryID(mgr)
	if params.InTrash {
		items, err := mgr.GetTrashItems("", sortOrder)
		if err != nil {
			return nil, err
		}
		text := strings.ToLower(strings.TrimSpace(spec.Text))
		scopeSet := make(map[string]struct{}, len(folderScope))
		for _, id := range folderScope {
			scopeSet[id] = struct{}{}
		}
		filtered := make([]Item, 0, len(items))
		var totalSize int64
		for i := range items {
			it := &items[i]
			if text != "" && !itemMatchesFreeText(it, text) {
				continue
			}
			if !spec.matches(it) {
				continue
			}
			if params.Unrated && it.Rating != 0 {
				continue
			}
			if len(scopeSet) > 0 && !itemInFolderScope(it, scopeSet) {
				continue
			}
			totalSize += it.Size
			filtered = append(filtered, *it)
		}
		total := len(filtered)
		offset := params.Offset
		limit := params.Limit
		if offset > total {
			offset = total
		}
		end := offset + limit
		if end > total {
			end = total
		}
		return &mcpserver.SearchResult{
			Total:     total,
			TotalSize: totalSize,
			Offset:    params.Offset,
			Limit:     params.Limit,
			Items:     toMCPItemSummariesWithLib(filtered[offset:end], libID),
		}, nil
	}

	page, err := mgr.QueryPage(spec, sortOrder, params.Offset, params.Limit, folderScope, params.Unrated)
	if err != nil {
		return nil, err
	}
	return &mcpserver.SearchResult{
		Total:     page.Total,
		TotalSize: page.TotalSize,
		Offset:    page.Offset,
		Limit:     page.Limit,
		Items:     toMCPItemSummariesWithLib(page.Items, libID),
	}, nil
}

func (b *mcpBackend) GetRandomItems(ctx context.Context, params mcpserver.RandomItemsParams) (*mcpserver.RandomItemsResult, error) {
	mgr, release, err := b.resolveManager(params.Library)
	if err != nil {
		return nil, err
	}
	defer release()

	res, err := mgr.RandomItemsContext(ctx, RandomItemsOptions{
		Count:             params.Count,
		Query:             params.Query,
		Text:              params.Text,
		Tags:              params.Tags,
		FolderID:          params.FolderID,
		IncludeSubfolders: params.IncludeSubfolders,
		Types:             params.Types,
		Color:             params.Color,
		Orientation:       params.Orientation,
		Size:              params.Size,
		Rating:            params.Rating,
		Unrated:           params.Unrated,
		Untagged:          params.Untagged,
		Uncategorized:     params.Uncategorized,
		Has:               params.Has,
		No:                params.No,
		InTrash:           params.InTrash,
		ExcludeIDs:        params.ExcludeIDs,
	})
	if err != nil {
		return nil, err
	}
	items := make([]mcpserver.ItemDetail, 0, len(res.Items))
	for _, it := range res.Items {
		items = append(items, toMCPItemDetailWithLib(it, res.LibraryID))
	}
	return &mcpserver.RandomItemsResult{
		LibraryID:       res.LibraryID,
		TotalCandidates: res.TotalCandidates,
		Items:           items,
	}, nil
}

func mergeSearchParams(spec *QuerySpec, params mcpserver.SearchParams) error {
	if text := strings.TrimSpace(params.Text); text != "" {
		if spec.Text == "" {
			spec.Text = text
		} else {
			spec.Text = spec.Text + " " + text
		}
	}
	for _, tag := range params.Tags {
		if t := strings.TrimSpace(tag); t != "" {
			spec.Tags = append(spec.Tags, t)
		}
	}
	for _, typ := range params.Types {
		if t := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(typ)), "."); t != "" {
			spec.Types = append(spec.Types, t)
		}
	}
	if color := strings.TrimSpace(params.Color); color != "" {
		if _, _, _, valid := parseHexRGB(color); !valid {
			return fmt.Errorf("%w: color must be a #RRGGBB value", ErrInvalidQuery)
		}
		spec.Colors = append(spec.Colors, color)
	}
	if orient := strings.ToLower(strings.TrimSpace(params.Orientation)); orient != "" {
		switch orient {
		case "landscape", "portrait", "square":
			spec.Orientations = append(spec.Orientations, orient)
		default:
			return fmt.Errorf("%w: orientation must be landscape, portrait or square", ErrInvalidQuery)
		}
	}
	if sz := strings.ToLower(strings.TrimSpace(params.Size)); sz != "" {
		switch sz {
		case "small", "medium", "large":
			spec.Sizes = append(spec.Sizes, sz)
		default:
			return fmt.Errorf("%w: size must be small, medium or large", ErrInvalidQuery)
		}
	}
	if params.Rating != nil {
		if *params.Rating < 1 || *params.Rating > 5 {
			return fmt.Errorf("%w: rating must be an integer from 1 to 5", ErrInvalidQuery)
		}
		spec.Ratings = append(spec.Ratings, *params.Rating)
	}
	for _, f := range params.Has {
		field := strings.ToLower(strings.TrimSpace(f))
		switch field {
		case "url", "note", "prompt", "tag", "folder":
			spec.Has = append(spec.Has, field)
		case "":
		default:
			return fmt.Errorf("%w: has must be url, note, prompt, tag or folder", ErrInvalidQuery)
		}
	}
	for _, f := range params.No {
		field := strings.ToLower(strings.TrimSpace(f))
		switch field {
		case "url", "note", "prompt", "tag", "folder":
			spec.No = append(spec.No, field)
		case "":
		default:
			return fmt.Errorf("%w: no must be url, note, prompt, tag or folder", ErrInvalidQuery)
		}
	}
	if params.Untagged {
		spec.Untagged = true
	}
	if params.Uncategorized {
		spec.Uncategorized = true
	}
	return nil
}

func itemMatchesFreeText(it *Item, needle string) bool {
	haystack := strings.ToLower(strings.Join([]string{
		it.Name,
		it.Filename,
		it.Note,
		it.URL,
		it.Prompt,
		strings.Join(it.Tags, " "),
	}, " "))
	return strings.Contains(haystack, needle)
}

func collectFolderSubtreeIDs(folders []Folder, targetID string) []string {
	var collect func(nodes []Folder) []string
	collect = func(nodes []Folder) []string {
		ids := make([]string, 0, len(nodes))
		for _, n := range nodes {
			ids = append(ids, n.ID)
			if len(n.Children) > 0 {
				ids = append(ids, collect(n.Children)...)
			}
		}
		return ids
	}

	var find func(nodes []Folder) []string
	find = func(nodes []Folder) []string {
		for _, n := range nodes {
			if n.ID == targetID {
				res := []string{n.ID}
				if len(n.Children) > 0 {
					res = append(res, collect(n.Children)...)
				}
				return res
			}
			if len(n.Children) > 0 {
				if found := find(n.Children); len(found) > 0 {
					return found
				}
			}
		}
		return nil
	}

	if ids := find(folders); len(ids) > 0 {
		return ids
	}
	return []string{targetID}
}

func (b *mcpBackend) GetItems(_ context.Context, library string, itemIDs []string) ([]mcpserver.ItemDetail, []string, error) {
	groups, err := groupItemRefs(library, itemIDs)
	if err != nil {
		return nil, nil, err
	}
	items := make([]mcpserver.ItemDetail, 0, len(itemIDs))
	var missing []string
	for _, grp := range groups {
		mgr, release, err := b.resolveManager(grp.library)
		if err != nil {
			return nil, nil, err
		}
		libID := managerLibraryID(mgr)
		raw := make([]Item, 0, len(grp.ids))
		for _, id := range grp.ids {
			it, err := mgr.GetItem(id)
			if err != nil || it == nil {
				if grp.library != "" {
					missing = append(missing, mcpserver.FormatQualifiedID(grp.library, id))
				} else {
					missing = append(missing, id)
				}
				continue
			}
			raw = append(raw, *it)
		}
		mgr.filterActiveVariants(raw)
		for i := range raw {
			items = append(items, toMCPItemDetailWithLib(raw[i], libID))
		}
		release()
	}
	return items, missing, nil
}

func (b *mcpBackend) GetItemImages(ctx context.Context, library string, itemIDs []string, kind string) ([]mcpserver.ItemImageEntry, error) {
	out := make([]mcpserver.ItemImageEntry, 0, len(itemIDs))
	for _, rawID := range itemIDs {
		img, err := b.loadSingleItemImage(ctx, library, rawID, kind)
		entry := mcpserver.ItemImageEntry{ItemID: rawID}
		if err != nil {
			entry.Error = err.Error()
		} else {
			entry.Image = img
		}
		out = append(out, entry)
	}
	return out, nil
}

func (b *mcpBackend) loadSingleItemImage(_ context.Context, library string, itemID string, kind string) (*mcpserver.ItemImage, error) {
	mgr, resolvedID, release, err := b.resolveItemManager(library, itemID)
	if err != nil {
		return nil, err
	}
	defer release()

	it, err := mgr.GetItem(resolvedID)
	if err != nil || it == nil {
		return nil, fmt.Errorf("%w: %s", mcpserver.ErrItemNotFound, itemID)
	}

	itemDir := it.ItemPath
	if itemDir == "" {
		itemDir = filepath.Join(mgr.GetActiveLibraryPath(), "items", it.ID)
	}

	chosenPath := ""
	resolvedKind := kind
	mimeType := ""

	if kind == "thumbnail" {
		thumbPath := ResolveThumbnailPath(itemDir)
		if info, statErr := os.Stat(thumbPath); statErr == nil && !info.IsDir() {
			chosenPath = thumbPath
			if strings.HasSuffix(strings.ToLower(thumbPath), ".png") {
				mimeType = "image/png"
			} else {
				mimeType = "image/jpeg"
			}
		}
	}

	if chosenPath == "" {
		origPath := it.FilePath
		if origPath == "" {
			origPath = filepath.Join(itemDir, it.Filename)
		}
		info, statErr := os.Stat(origPath)
		if statErr != nil || info.IsDir() {
			return nil, fmt.Errorf("image file not found for item %s", itemID)
		}
		mimeType = it.MimeType
		if mimeType == "" || mimeType == "application/octet-stream" {
			mimeType = DetectMimeType(origPath, it.Extension)
		}
		if !strings.HasPrefix(strings.ToLower(mimeType), "image/") {
			return nil, fmt.Errorf("item %s (%s) does not have a readable image thumbnail or image file", itemID, mimeType)
		}
		chosenPath = origPath
		resolvedKind = "original"
	}

	info, err := os.Stat(chosenPath)
	if err != nil {
		return nil, err
	}
	if info.Size() > mcpserver.MaxImageBytes {
		return nil, fmt.Errorf("image file is %d bytes (limit %d bytes)", info.Size(), mcpserver.MaxImageBytes)
	}
	data, err := os.ReadFile(chosenPath)
	if err != nil {
		return nil, err
	}
	return &mcpserver.ItemImage{
		Data:     data,
		MimeType: mimeType,
		Kind:     resolvedKind,
		Width:    it.Width,
		Height:   it.Height,
		Filename: it.Filename,
	}, nil
}

func (b *mcpBackend) GetVariantGroups(_ context.Context, library string, itemIDs []string) ([]mcpserver.VariantGroupEntry, error) {
	out := make([]mcpserver.VariantGroupEntry, 0, len(itemIDs))
	for _, rawID := range itemIDs {
		entry := mcpserver.VariantGroupEntry{ItemID: rawID}
		mgr, resolvedID, release, err := b.resolveItemManager(library, rawID)
		if err != nil {
			entry.Error = err.Error()
			out = append(out, entry)
			continue
		}
		primary, variants, gErr := mgr.GetVariantGroup(resolvedID)
		if gErr != nil {
			entry.Error = gErr.Error()
			release()
			out = append(out, entry)
			continue
		}
		if primary == nil {
			entry.Error = fmt.Sprintf("%s: %s", mcpserver.ErrItemNotFound.Error(), rawID)
			release()
			out = append(out, entry)
			continue
		}
		libID := managerLibraryID(mgr)
		primarySummary := toMCPItemSummaryWithLib(*primary, libID)
		entry.Group = &mcpserver.VariantGroup{
			Primary:  &primarySummary,
			Variants: toMCPItemSummariesWithLib(variants, libID),
		}
		release()
		out = append(out, entry)
	}
	return out, nil
}

func (b *mcpBackend) CreateTags(_ context.Context, library string, names []string) (*mcpserver.TagBatchResult, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()

	res := &mcpserver.TagBatchResult{
		Total:   len(names),
		Results: make([]mcpserver.TagBatchItemResult, 0, len(names)),
	}
	for _, name := range names {
		tag, cErr := mgr.CreateTag(name)
		if cErr != nil {
			res.Failed++
			res.Results = append(res.Results, mcpserver.TagBatchItemResult{Name: name, Error: cErr.Error()})
			continue
		}
		res.Success++
		res.Results = append(res.Results, mcpserver.TagBatchItemResult{
			Name: name,
			OK:   true,
			Tag: &mcpserver.TagInfo{
				Name:      tag.Name,
				CreatedAt: tag.CreatedAt,
				ItemCount: tag.ItemCount,
			},
		})
	}
	if res.Success > 0 {
		b.notifyMutation(mgr, "tags-updated")
	}
	return res, nil
}

func (b *mcpBackend) DeleteTags(_ context.Context, library string, names []string) (*mcpserver.TagBatchResult, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()

	res := &mcpserver.TagBatchResult{
		Total:   len(names),
		Results: make([]mcpserver.TagBatchItemResult, 0, len(names)),
	}
	for _, name := range names {
		if dErr := mgr.DeleteTag(name); dErr != nil {
			res.Failed++
			res.Results = append(res.Results, mcpserver.TagBatchItemResult{Name: name, Error: dErr.Error()})
			continue
		}
		res.Success++
		res.Results = append(res.Results, mcpserver.TagBatchItemResult{Name: name, OK: true})
	}
	if res.Success > 0 {
		b.notifyMutation(mgr, "tags-updated")
		b.notifyMutation(mgr, "items-updated")
	}
	return res, nil
}

func (b *mcpBackend) UpdateItemTags(_ context.Context, library string, itemIDs []string, mode string, tags []string) (int, error) {
	groups, err := groupItemRefs(library, itemIDs)
	if err != nil {
		return 0, err
	}
	updated := 0
	for _, grp := range groups {
		mgr, release, err := b.resolveManager(grp.library)
		if err != nil {
			return updated, err
		}
		for _, id := range grp.ids {
			switch mode {
			case "set":
				if err := mgr.SetItemTags(id, tags); err != nil {
					release()
					return updated, err
				}
				updated++
			case "add":
				for _, tag := range tags {
					if err := mgr.AddTagToItem(id, tag); err != nil {
						release()
						return updated, err
					}
				}
				updated++
			case "remove":
				for _, tag := range tags {
					if err := mgr.RemoveTagFromItem(id, tag); err != nil {
						release()
						return updated, err
					}
				}
				updated++
			default:
				release()
				return updated, fmt.Errorf("invalid mode: %s", mode)
			}
		}
		b.notifyMutation(mgr, "tags-updated")
		b.notifyMutation(mgr, "items-updated")
		release()
	}
	return updated, nil
}

func (b *mcpBackend) CreateFolders(_ context.Context, library string, folders []mcpserver.CreateFolderSpec) (*mcpserver.FolderBatchResult, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()

	res := &mcpserver.FolderBatchResult{
		Total:   len(folders),
		Results: make([]mcpserver.FolderBatchItemResult, 0, len(folders)),
	}
	for i, spec := range folders {
		name := strings.TrimSpace(spec.Name)
		if name == "" {
			res.Failed++
			res.Results = append(res.Results, mcpserver.FolderBatchItemResult{Index: i, Error: "name is required"})
			continue
		}
		folder, cErr := mgr.CreateFolder(name, strings.TrimSpace(spec.ParentID))
		if cErr != nil {
			res.Failed++
			res.Results = append(res.Results, mcpserver.FolderBatchItemResult{Index: i, Name: name, Error: cErr.Error()})
			continue
		}
		res.Success++
		res.Results = append(res.Results, mcpserver.FolderBatchItemResult{
			Index:    i,
			FolderID: folder.ID,
			Name:     folder.Name,
			OK:       true,
			Folder: &mcpserver.FolderInfo{
				ID:        folder.ID,
				Name:      folder.Name,
				ParentID:  folder.ParentID,
				SortOrder: folder.SortOrder,
				ItemCount: folder.ItemCount,
			},
		})
	}
	if res.Success > 0 {
		b.notifyMutation(mgr, "folders-updated")
	}
	return res, nil
}

func (b *mcpBackend) UpdateFolders(_ context.Context, library string, updates []mcpserver.UpdateFolderSpec) (*mcpserver.FolderBatchResult, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()

	res := &mcpserver.FolderBatchResult{
		Total:   len(updates),
		Results: make([]mcpserver.FolderBatchItemResult, 0, len(updates)),
	}
	for i, u := range updates {
		fid := strings.TrimSpace(u.FolderID)
		if fid == "" {
			res.Failed++
			res.Results = append(res.Results, mcpserver.FolderBatchItemResult{Index: i, Error: "folder_id is required"})
			continue
		}
		if u.Name == nil && !u.HasParentID {
			res.Failed++
			res.Results = append(res.Results, mcpserver.FolderBatchItemResult{Index: i, FolderID: fid, Error: "name or parent_id is required"})
			continue
		}
		if u.Name != nil {
			newName := strings.TrimSpace(*u.Name)
			if newName == "" {
				res.Failed++
				res.Results = append(res.Results, mcpserver.FolderBatchItemResult{Index: i, FolderID: fid, Error: "name must not be empty"})
				continue
			}
			if rErr := mgr.RenameFolder(fid, newName); rErr != nil {
				res.Failed++
				res.Results = append(res.Results, mcpserver.FolderBatchItemResult{Index: i, FolderID: fid, Error: rErr.Error()})
				continue
			}
		}
		if u.HasParentID {
			parentID := ""
			if u.ParentID != nil {
				parentID = strings.TrimSpace(*u.ParentID)
			}
			if mErr := mgr.MoveFolder(fid, parentID); mErr != nil {
				res.Failed++
				res.Results = append(res.Results, mcpserver.FolderBatchItemResult{Index: i, FolderID: fid, Error: mErr.Error()})
				continue
			}
		}
		res.Success++
		res.Results = append(res.Results, mcpserver.FolderBatchItemResult{Index: i, FolderID: fid, OK: true})
	}
	if res.Success > 0 {
		b.notifyMutation(mgr, "folders-updated")
	}
	return res, nil
}

func (b *mcpBackend) DeleteFolders(_ context.Context, library string, folderIDs []string) (*mcpserver.FolderBatchResult, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()

	res := &mcpserver.FolderBatchResult{
		Total:   len(folderIDs),
		Results: make([]mcpserver.FolderBatchItemResult, 0, len(folderIDs)),
	}
	for i, fid := range folderIDs {
		if dErr := mgr.DeleteFolder(fid); dErr != nil {
			res.Failed++
			res.Results = append(res.Results, mcpserver.FolderBatchItemResult{Index: i, FolderID: fid, Error: dErr.Error()})
			continue
		}
		res.Success++
		res.Results = append(res.Results, mcpserver.FolderBatchItemResult{Index: i, FolderID: fid, OK: true})
	}
	if res.Success > 0 {
		b.notifyMutation(mgr, "folders-updated")
	}
	return res, nil
}

func (b *mcpBackend) UpdateItemFolders(_ context.Context, library string, itemIDs []string, mode string, folderIDs []string, fromFolderID string, toFolderID string) (int, error) {
	groups, err := groupItemRefs(library, itemIDs)
	if err != nil {
		return 0, err
	}
	updated := 0
	for _, grp := range groups {
		mgr, release, err := b.resolveManager(grp.library)
		if err != nil {
			return updated, err
		}
		switch mode {
		case "remove":
			if err := mgr.BatchRemoveItemsFromFolders(grp.ids, folderIDs); err != nil {
				release()
				return updated, err
			}
			updated += len(grp.ids)
		case "set":
			for _, id := range grp.ids {
				if err := mgr.SetItemFolders(id, folderIDs); err != nil {
					release()
					return updated, err
				}
				updated++
			}
		case "add":
			for _, id := range grp.ids {
				for _, fid := range folderIDs {
					if err := mgr.AddItemToFolder(id, fid); err != nil {
						release()
						return updated, err
					}
				}
				updated++
			}
		case "move":
			for _, id := range grp.ids {
				if err := mgr.MoveItemToFolder(id, fromFolderID, toFolderID); err != nil {
					release()
					return updated, err
				}
				updated++
			}
		default:
			release()
			return updated, fmt.Errorf("invalid mode: %s", mode)
		}
		b.notifyMutation(mgr, "folders-updated")
		b.notifyMutation(mgr, "items-updated")
		release()
	}
	return updated, nil
}

type mcpMutateFlags struct {
	items   bool
	tags    bool
	folders bool
}

func (b *mcpBackend) notifyMutatedPaths(mutated map[string]mcpMutateFlags) {
	for libPath, flags := range mutated {
		mgr, release, err := b.resolveManager(libPath)
		if err != nil {
			continue
		}
		if flags.items {
			b.notifyMutation(mgr, "items-updated")
		}
		if flags.tags {
			b.notifyMutation(mgr, "tags-updated")
		}
		if flags.folders {
			b.notifyMutation(mgr, "folders-updated")
		}
		release()
	}
}

func (b *mcpBackend) BatchUpdateItems(_ context.Context, params mcpserver.BatchUpdateItemsParams) (*mcpserver.BatchUpdateItemsResult, error) {
	results := make([]mcpserver.BatchUpdateItemResult, len(params.Updates))
	type openEntry struct {
		mgr     *LibraryManager
		release func()
		libPath string
	}
	openMgrs := make(map[string]*openEntry)
	defer func() {
		for _, e := range openMgrs {
			e.release()
		}
	}()
	mutated := make(map[string]mcpMutateFlags)
	successCount := 0
	failedCount := 0

	for i, patch := range params.Updates {
		res := mcpserver.BatchUpdateItemResult{
			Index:  i,
			ItemID: patch.ItemID,
		}
		libKey, itemID, err := mcpserver.ResolveItemRef(params.Library, patch.ItemID)
		if err != nil {
			res.Error = err.Error()
			results[i] = res
			failedCount++
			continue
		}
		if itemID == "" {
			res.Error = "item_id is required"
			results[i] = res
			failedCount++
			continue
		}
		entry, ok := openMgrs[libKey]
		if !ok {
			mgr, release, rErr := b.resolveManager(libKey)
			if rErr != nil {
				res.Error = rErr.Error()
				results[i] = res
				failedCount++
				continue
			}
			entry = &openEntry{
				mgr:     mgr,
				release: release,
				libPath: mgr.GetActiveLibraryPath(),
			}
			openMgrs[libKey] = entry
		}
		mgr := entry.mgr
		detail, flags, uErr := applyBatchUpdateToItem(mgr, itemID, patch)
		if uErr != nil {
			res.Error = uErr.Error()
			results[i] = res
			failedCount++
			continue
		}
		mf := mutated[entry.libPath]
		mf.items = mf.items || flags.items
		mf.tags = mf.tags || flags.tags
		mf.folders = mf.folders || flags.folders
		mutated[entry.libPath] = mf

		res.OK = true
		res.Item = detail
		results[i] = res
		successCount++
	}

	b.notifyMutatedPaths(mutated)
	return &mcpserver.BatchUpdateItemsResult{
		Total:   len(params.Updates),
		Success: successCount,
		Failed:  failedCount,
		Results: results,
	}, nil
}

func applyBatchUpdateToItem(mgr *LibraryManager, itemID string, patch mcpserver.BatchUpdateItemPatch) (*mcpserver.ItemDetail, mcpMutateFlags, error) {
	var flags mcpMutateFlags
	existing, err := mgr.GetItem(itemID)
	if err != nil || existing == nil {
		return nil, flags, fmt.Errorf("%w: %s", mcpserver.ErrItemNotFound, itemID)
	}
	updated := existing

	if patch.Name != nil {
		newName := strings.TrimSpace(*patch.Name)
		if newName == "" {
			return nil, flags, errors.New("name must not be empty")
		}
		renamed, err := mgr.RenameItem(itemID, newName)
		if err != nil {
			return nil, flags, err
		}
		updated = renamed
		flags.items = true
	}

	note := updated.Note
	rawURL := updated.URL
	rating := updated.Rating
	prompt := updated.Prompt
	detailsChanged := false
	if patch.Note != nil {
		note = *patch.Note
		detailsChanged = true
	}
	if patch.URL != nil {
		rawURL = *patch.URL
		detailsChanged = true
	}
	if patch.Rating != nil {
		rating = *patch.Rating
		detailsChanged = true
	}
	if patch.Prompt != nil {
		prompt = *patch.Prompt
		detailsChanged = true
	}
	if detailsChanged {
		u, err := mgr.UpdateItemDetails(itemID, note, rawURL, rating, prompt)
		if err != nil {
			return nil, flags, err
		}
		updated = u
		flags.items = true
	}

	if patch.HasSetTags {
		if err := mgr.SetItemTags(itemID, patch.SetTags); err != nil {
			return nil, flags, err
		}
		flags.items = true
		flags.tags = true
	}
	for _, tag := range patch.AddTags {
		if err := mgr.AddTagToItem(itemID, tag); err != nil {
			return nil, flags, err
		}
		flags.items = true
		flags.tags = true
	}
	for _, tag := range patch.RemoveTags {
		if err := mgr.RemoveTagFromItem(itemID, tag); err != nil {
			return nil, flags, err
		}
		flags.items = true
		flags.tags = true
	}

	if patch.Favorite != nil {
		if refreshed, err := mgr.GetItem(itemID); err == nil && refreshed != nil {
			updated = refreshed
		}
		isFav := slices.Contains(updated.Tags, FavoriteTagName)
		if *patch.Favorite && !isFav {
			if err := mgr.AddTagToItem(itemID, FavoriteTagName); err != nil {
				return nil, flags, err
			}
			flags.items = true
			flags.tags = true
		} else if !*patch.Favorite && isFav {
			if err := mgr.RemoveTagFromItem(itemID, FavoriteTagName); err != nil {
				return nil, flags, err
			}
			flags.items = true
			flags.tags = true
		}
	}

	if patch.HasSetFolders {
		if err := mgr.SetItemFolders(itemID, patch.SetFolderIDs); err != nil {
			return nil, flags, err
		}
		flags.items = true
		flags.folders = true
	}
	for _, fid := range patch.AddFolderIDs {
		if err := mgr.AddItemToFolder(itemID, fid); err != nil {
			return nil, flags, err
		}
		flags.items = true
		flags.folders = true
	}
	if len(patch.RemoveFolderID) > 0 {
		if err := mgr.BatchRemoveItemsFromFolders([]string{itemID}, patch.RemoveFolderID); err != nil {
			return nil, flags, err
		}
		flags.items = true
		flags.folders = true
	}
	if patch.LinkSyncMode != nil {
		mode := strings.ToLower(strings.TrimSpace(*patch.LinkSyncMode))
		if _, err := mgr.SetItemLinkSyncMode(itemID, mode); err != nil {
			return nil, flags, err
		}
		flags.items = true
	}

	if refreshed, err := mgr.GetItem(itemID); err == nil && refreshed != nil {
		updated = refreshed
	}
	detail := toMCPItemDetailWithLib(mgr.activeVariantView(*updated), managerLibraryID(mgr))
	return &detail, flags, nil
}

func decodeMCPBase64Payload(raw string) ([]byte, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, errors.New("base64 payload is empty")
	}
	payload := trimmed
	if idx := strings.Index(trimmed, ","); idx != -1 && strings.HasPrefix(strings.ToLower(trimmed[:idx]), "data:") {
		payload = trimmed[idx+1:]
	}
	maxEncodedLen := (mcpserver.MaxImportBytes/3+2)*4 + 1024*1024
	if len(payload) > maxEncodedLen {
		return nil, fmt.Errorf("base64 payload exceeds limit of %d bytes", mcpserver.MaxImportBytes)
	}
	hasSpace := strings.ContainsAny(payload, " \t\r\n")
	if hasSpace {
		payload = strings.Map(func(r rune) rune {
			switch r {
			case ' ', '\t', '\r', '\n':
				return -1
			default:
				return r
			}
		}, payload)
	}
	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(payload)
		if err != nil {
			return nil, fmt.Errorf("invalid base64 payload: %w", err)
		}
	}
	if len(decoded) == 0 {
		return nil, errors.New("decoded base64 payload is empty")
	}
	if len(decoded) > mcpserver.MaxImportBytes {
		return nil, fmt.Errorf("base64 payload size %d bytes exceeds limit of %d bytes", len(decoded), mcpserver.MaxImportBytes)
	}
	return decoded, nil
}

func (b *mcpBackend) importSingleItem(ctx context.Context, params mcpserver.ImportItemParams) (*mcpserver.ItemDetail, string, mcpMutateFlags, error) {
	var flags mcpMutateFlags
	if b != nil && b.importSem != nil {
		select {
		case b.importSem <- struct{}{}:
			defer func() { <-b.importSem }()
		case <-ctx.Done():
			return nil, "", flags, ctx.Err()
		}
	}

	targetLib := strings.TrimSpace(params.Library)
	parentRaw := strings.TrimSpace(params.ParentID)
	parentID := ""
	if parentRaw != "" {
		resolvedLib, resolvedParent, err := mcpserver.ResolveItemRef(targetLib, parentRaw)
		if err != nil {
			return nil, "", flags, err
		}
		targetLib = resolvedLib
		parentID = resolvedParent
	}

	mgr, release, err := b.resolveManager(targetLib)
	if err != nil {
		return nil, "", flags, err
	}
	defer release()

	if parentID != "" {
		parent, pErr := mgr.GetItem(parentID)
		if pErr != nil || parent == nil {
			return nil, "", flags, fmt.Errorf("%w: parent_id %s", mcpserver.ErrItemNotFound, params.ParentID)
		}
		if parent.InTrash {
			return nil, "", flags, errors.New("cannot attach imported item to a trashed parent item")
		}
	}

	tags := append([]string(nil), params.Tags...)
	if params.Favorite && !slices.Contains(tags, FavoriteTagName) {
		tags = append(tags, FavoriteTagName)
	}

	opts := ImportItemOptions{
		Name:      strings.TrimSpace(params.Name),
		URL:       strings.TrimSpace(params.SourceURL),
		Note:      params.Note,
		Rating:    params.Rating,
		Prompt:    params.Prompt,
		Tags:      tags,
		FolderIDs: append([]string(nil), params.FolderIDs...),
		Headers:   params.Headers,
	}

	var imported *Item
	switch {
	case strings.TrimSpace(params.FilePath) != "":
		imported, err = mgr.ImportSingleFileWithOptions(params.FilePath, opts, true)
	case strings.TrimSpace(params.URL) != "":
		rawURL := strings.TrimSpace(params.URL)
		if opts.URL == "" && !strings.HasPrefix(strings.ToLower(rawURL), "data:") {
			opts.URL = rawURL
		}
		imported, err = mgr.ImportFromURLWithOptions(rawURL, opts)
	case strings.TrimSpace(params.Base64) != "":
		decoded, decErr := decodeMCPBase64Payload(params.Base64)
		params.Base64 = ""
		if decErr != nil {
			return nil, "", flags, decErr
		}
		filename := strings.TrimSpace(params.Filename)
		if filename != "" {
			filename = filepath.Base(filename)
			if filename == "." || filename == string(filepath.Separator) {
				filename = ""
			}
		}
		imported, err = mgr.ImportFromBytesWithOptions(filename, decoded, opts)
		decoded = nil
	default:
		return nil, "", flags, errors.New("one of file_path, url, or base64 is required")
	}
	if err != nil {
		return nil, "", flags, err
	}
	if imported == nil {
		return nil, "", flags, errors.New("import did not produce an item")
	}

	if parentID != "" && parentID != imported.ID {
		if _, linkErr := mgr.LinkVariants(parentID, []string{imported.ID}); linkErr != nil {
			return nil, "", flags, linkErr
		}
		if refreshed, gErr := mgr.GetItem(imported.ID); gErr == nil && refreshed != nil {
			imported = refreshed
		}
	}

	flags.items = true
	flags.tags = len(tags) > 0
	flags.folders = len(opts.FolderIDs) > 0 || parentID != ""
	detail := toMCPItemDetailWithLib(mgr.activeVariantView(*imported), managerLibraryID(mgr))
	return &detail, mgr.GetActiveLibraryPath(), flags, nil
}

func mergeUniqueStrings(a, b []string) []string {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	out := make([]string, 0, len(a)+len(b))
	seen := make(map[string]struct{}, len(a)+len(b))
	for _, s := range a {
		if s == "" {
			continue
		}
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	for _, s := range b {
		if s == "" {
			continue
		}
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	return out
}

func (b *mcpBackend) ImportItems(ctx context.Context, params mcpserver.BatchImportParams) (*mcpserver.BatchImportResult, error) {
	total := len(params.Items)
	results := make([]mcpserver.BatchImportItemResult, total)
	itemLibPaths := make([]string, total)
	itemHasParent := make([]bool, total)

	var (
		mu      sync.Mutex
		wg      sync.WaitGroup
		mutated = make(map[string]mcpMutateFlags)
	)

	def := params.Defaults
	for i := range params.Items {
		item := params.Items[i]
		params.Items[i].Base64 = ""

		if item.Library == "" {
			item.Library = def.Library
		}
		if item.Note == "" {
			item.Note = def.Note
		}
		if item.SourceURL == "" {
			item.SourceURL = def.SourceURL
		}
		if item.Prompt == "" {
			item.Prompt = def.Prompt
		}
		if !item.Favorite && def.Favorite {
			item.Favorite = true
		}
		item.Tags = mergeUniqueStrings(def.Tags, item.Tags)
		item.FolderIDs = mergeUniqueStrings(def.FolderIDs, item.FolderIDs)
		if item.ParentID == "" {
			item.ParentID = def.ParentID
		}
		itemHasParent[i] = strings.TrimSpace(item.ParentID) != ""

		wg.Add(1)
		go func(idx int, p mcpserver.ImportItemParams) {
			defer wg.Done()
			res := mcpserver.BatchImportItemResult{Index: idx}
			srcCount := 0
			if strings.TrimSpace(p.FilePath) != "" {
				srcCount++
			}
			if strings.TrimSpace(p.URL) != "" {
				srcCount++
			}
			if strings.TrimSpace(p.Base64) != "" {
				srcCount++
			}
			if srcCount != 1 {
				res.Error = "exactly one of file_path, url, or base64 is required"
				results[idx] = res
				return
			}
			detail, libPath, flags, err := b.importSingleItem(ctx, p)
			if err != nil {
				res.Error = err.Error()
				results[idx] = res
				return
			}
			res.OK = true
			res.Item = detail
			results[idx] = res
			itemLibPaths[idx] = libPath

			mu.Lock()
			mf := mutated[libPath]
			mf.items = mf.items || flags.items
			mf.tags = mf.tags || flags.tags
			mf.folders = mf.folders || flags.folders
			mutated[libPath] = mf
			mu.Unlock()
		}(i, item)
	}
	wg.Wait()

	if params.GroupAsCollection {
		groupedByLib := make(map[string][]int)
		var libOrder []string
		for i, r := range results {
			if !r.OK || r.Item == nil || itemHasParent[i] || itemLibPaths[i] == "" {
				continue
			}
			lp := itemLibPaths[i]
			if _, ok := groupedByLib[lp]; !ok {
				libOrder = append(libOrder, lp)
			}
			groupedByLib[lp] = append(groupedByLib[lp], i)
		}
		for _, lp := range libOrder {
			idxs := groupedByLib[lp]
			if len(idxs) < 2 {
				continue
			}
			mgr, release, err := b.resolveManager(lp)
			if err != nil {
				continue
			}
			libID := managerLibraryID(mgr)
			orderedIDs := make([]string, 0, len(idxs))
			seen := make(map[string]bool, len(idxs))
			for _, idx := range idxs {
				id := results[idx].Item.ID
				if !seen[id] {
					seen[id] = true
					orderedIDs = append(orderedIDs, id)
				}
			}
			if len(orderedIDs) >= 2 {
				coverID := orderedIDs[0]
				if _, lErr := mgr.LinkVariants(coverID, orderedIDs[1:]); lErr == nil {
					_, _ = mgr.ReorderVariants(coverID, orderedIDs)
					mf := mutated[lp]
					mf.items = true
					mf.folders = true
					mutated[lp] = mf
					for _, idx := range idxs {
						if refreshed, gErr := mgr.GetItem(results[idx].Item.ID); gErr == nil && refreshed != nil {
							d := toMCPItemDetailWithLib(mgr.activeVariantView(*refreshed), libID)
							results[idx].Item = &d
						}
					}
				}
			}
			release()
		}
	}

	b.notifyMutatedPaths(mutated)

	successCount := 0
	failedCount := 0
	for _, r := range results {
		if r.OK {
			successCount++
		} else {
			failedCount++
		}
	}
	return &mcpserver.BatchImportResult{
		Total:   total,
		Success: successCount,
		Failed:  failedCount,
		Results: results,
	}, nil
}

func (b *mcpBackend) UpdateVariantGroups(_ context.Context, library string, ops []mcpserver.VariantOperation) (*mcpserver.BatchVariantResult, error) {
	res := &mcpserver.BatchVariantResult{
		Total:   len(ops),
		Results: make([]mcpserver.VariantOperationResult, 0, len(ops)),
	}
	for i, op := range ops {
		itemRes := mcpserver.VariantOperationResult{Index: i, Action: op.Action}
		switch op.Action {
		case "set":
			if len(op.ItemIDs) < 2 {
				itemRes.Error = "item_ids must contain at least 2 distinct item IDs"
			} else if grp, err := b.setVariantGroup(library, op.ItemIDs, op.CoverID, op.Replace); err != nil {
				itemRes.Error = err.Error()
			} else {
				itemRes.OK = true
				itemRes.Group = grp
			}
		case "link":
			if op.ParentID == "" || len(op.VariantIDs) == 0 {
				itemRes.Error = "parent_id and variant_ids are required"
			} else if det, err := b.linkVariants(library, op.ParentID, op.VariantIDs); err != nil {
				itemRes.Error = err.Error()
			} else {
				itemRes.OK = true
				itemRes.Item = det
			}
		case "unlink":
			if op.ParentID == "" || len(op.VariantIDs) == 0 {
				itemRes.Error = "parent_id and variant_ids are required"
			} else if det, err := b.unlinkVariants(library, op.ParentID, op.VariantIDs); err != nil {
				itemRes.Error = err.Error()
			} else {
				itemRes.OK = true
				itemRes.Item = det
			}
		case "set_primary":
			if op.ParentID == "" || op.NewPrimaryID == "" {
				itemRes.Error = "parent_id and new_primary_id are required"
			} else if det, err := b.setPrimaryVariant(library, op.ParentID, op.NewPrimaryID); err != nil {
				itemRes.Error = err.Error()
			} else {
				itemRes.OK = true
				itemRes.Item = det
			}
		case "reorder":
			if op.ItemID == "" || len(op.OrderedIDs) == 0 {
				itemRes.Error = "item_id and ordered_ids are required"
			} else if grp, err := b.reorderVariants(library, op.ItemID, op.OrderedIDs); err != nil {
				itemRes.Error = err.Error()
			} else {
				itemRes.OK = true
				itemRes.Group = grp
			}
		default:
			itemRes.Error = fmt.Sprintf("unsupported variant action: %s", op.Action)
		}
		if itemRes.OK {
			res.Success++
		} else {
			res.Failed++
		}
		res.Results = append(res.Results, itemRes)
	}
	return res, nil
}

func (b *mcpBackend) linkVariants(library string, parentID string, variantIDs []string) (*mcpserver.ItemDetail, error) {
	refs := append([]string{parentID}, variantIDs...)
	resolvedLib, resolvedIDs, err := sameLibraryItemRefs(library, refs)
	if err != nil {
		return nil, err
	}
	if len(resolvedIDs) < 2 {
		return nil, errors.New("parent_id and at least one variant_id are required")
	}
	mgr, release, err := b.resolveManager(resolvedLib)
	if err != nil {
		return nil, err
	}
	defer release()

	updated, err := mgr.LinkVariants(resolvedIDs[0], resolvedIDs[1:])
	if err != nil {
		return nil, err
	}
	b.notifyMutation(mgr, "items-updated")
	detail := toMCPItemDetailWithLib(mgr.activeVariantView(*updated), managerLibraryID(mgr))
	return &detail, nil
}

func (b *mcpBackend) unlinkVariants(library string, parentID string, variantIDs []string) (*mcpserver.ItemDetail, error) {
	refs := append([]string{parentID}, variantIDs...)
	resolvedLib, resolvedIDs, err := sameLibraryItemRefs(library, refs)
	if err != nil {
		return nil, err
	}
	if len(resolvedIDs) < 2 {
		return nil, errors.New("parent_id and at least one variant_id are required")
	}
	mgr, release, err := b.resolveManager(resolvedLib)
	if err != nil {
		return nil, err
	}
	defer release()

	var updated *Item
	for _, vid := range resolvedIDs[1:] {
		u, uErr := mgr.UnlinkVariant(resolvedIDs[0], vid)
		if uErr != nil {
			return nil, uErr
		}
		updated = u
	}
	b.notifyMutation(mgr, "items-updated")
	if updated == nil {
		return nil, mcpserver.ErrItemNotFound
	}
	detail := toMCPItemDetailWithLib(mgr.activeVariantView(*updated), managerLibraryID(mgr))
	return &detail, nil
}

func (b *mcpBackend) setPrimaryVariant(library string, parentID string, newPrimaryID string) (*mcpserver.ItemDetail, error) {
	resolvedLib, resolvedIDs, err := sameLibraryItemRefs(library, []string{parentID, newPrimaryID})
	if err != nil {
		return nil, err
	}
	if len(resolvedIDs) < 2 {
		return nil, errors.New("parent_id and new_primary_id must be distinct")
	}
	mgr, release, err := b.resolveManager(resolvedLib)
	if err != nil {
		return nil, err
	}
	defer release()

	updated, err := mgr.SetPrimaryVariant(resolvedIDs[0], resolvedIDs[1])
	if err != nil {
		return nil, err
	}
	b.notifyMutation(mgr, "items-updated")
	detail := toMCPItemDetailWithLib(mgr.activeVariantView(*updated), managerLibraryID(mgr))
	return &detail, nil
}

func (b *mcpBackend) reorderVariants(library string, itemID string, orderedIDs []string) (*mcpserver.VariantGroup, error) {
	refs := append([]string{itemID}, orderedIDs...)
	resolvedLib, resolvedIDs, err := sameLibraryItemRefs(library, refs)
	if err != nil {
		return nil, err
	}
	_, anchorID := mcpserver.ParseItemRef(itemID)
	orderedResolved := make([]string, 0, len(orderedIDs))
	for _, raw := range orderedIDs {
		_, id := mcpserver.ParseItemRef(raw)
		if id != "" && !slices.Contains(orderedResolved, id) {
			orderedResolved = append(orderedResolved, id)
		}
	}
	if len(resolvedIDs) == 0 || len(orderedResolved) == 0 {
		return nil, errors.New("item_id and ordered_ids are required")
	}
	mgr, release, err := b.resolveManager(resolvedLib)
	if err != nil {
		return nil, err
	}
	defer release()

	updated, err := mgr.ReorderVariants(anchorID, orderedResolved)
	if err != nil {
		return nil, err
	}
	b.notifyMutation(mgr, "items-updated")

	primary, variants, err := mgr.GetVariantGroup(updated.ID)
	if err != nil {
		return nil, err
	}
	if primary == nil {
		return nil, fmt.Errorf("%w: %s", mcpserver.ErrItemNotFound, itemID)
	}
	libID := managerLibraryID(mgr)
	primarySummary := toMCPItemSummaryWithLib(*primary, libID)
	return &mcpserver.VariantGroup{
		Primary:  &primarySummary,
		Variants: toMCPItemSummariesWithLib(variants, libID),
	}, nil
}

func (b *mcpBackend) setVariantGroup(library string, itemIDs []string, coverID string, replace bool) (*mcpserver.VariantGroup, error) {
	refs := slices.Clone(itemIDs)
	if coverID != "" {
		refs = append([]string{coverID}, refs...)
	}
	resolvedLib, resolvedIDs, err := sameLibraryItemRefs(library, refs)
	if err != nil {
		return nil, err
	}
	mgr, release, err := b.resolveManager(resolvedLib)
	if err != nil {
		return nil, err
	}
	defer release()

	finalOrder := resolvedIDs
	if len(finalOrder) < 2 {
		return nil, errors.New("at least 2 distinct items are required to form a collection")
	}

	for _, id := range finalOrder {
		it, gErr := mgr.GetItem(id)
		if gErr != nil || it == nil {
			return nil, fmt.Errorf("%w: %s", mcpserver.ErrItemNotFound, id)
		}
		if it.InTrash {
			return nil, fmt.Errorf("cannot include trashed item %s in a collection", id)
		}
	}

	desiredCover := finalOrder[0]
	desiredSet := make(map[string]bool, len(finalOrder))
	for _, id := range finalOrder {
		desiredSet[id] = true
	}

	if replace {
		curPrimary, _, gErr := mgr.GetVariantGroup(desiredCover)
		if gErr == nil && curPrimary != nil && curPrimary.ID != desiredCover && !desiredSet[curPrimary.ID] {
			if _, uErr := mgr.UnlinkVariant(curPrimary.ID, desiredCover); uErr != nil {
				return nil, uErr
			}
		}
	}

	if _, err := mgr.LinkVariants(desiredCover, finalOrder[1:]); err != nil {
		return nil, err
	}
	updated, err := mgr.ReorderVariants(desiredCover, finalOrder)
	if err != nil {
		return nil, err
	}
	if replace {
		curPrimary, curVariants, gErr := mgr.GetVariantGroup(updated.ID)
		if gErr == nil && curPrimary != nil {
			for _, v := range curVariants {
				if !desiredSet[v.ID] {
					if _, uErr := mgr.UnlinkVariant(curPrimary.ID, v.ID); uErr != nil {
						return nil, uErr
					}
				}
			}
		}
	}
	b.notifyMutation(mgr, "items-updated")
	b.notifyMutation(mgr, "folders-updated")

	primary, variants, err := mgr.GetVariantGroup(updated.ID)
	if err != nil {
		return nil, err
	}
	if primary == nil {
		return nil, fmt.Errorf("%w: %s", mcpserver.ErrItemNotFound, desiredCover)
	}
	libID := managerLibraryID(mgr)
	primarySummary := toMCPItemSummaryWithLib(*primary, libID)
	return &mcpserver.VariantGroup{
		Primary:  &primarySummary,
		Variants: toMCPItemSummariesWithLib(variants, libID),
	}, nil
}

func (b *mcpBackend) TransferItems(_ context.Context, params mcpserver.CrossLibraryTransferParams) (*mcpserver.CrossLibraryTransferResult, error) {
	dstMgr, releaseDst, err := b.resolveManager(params.TargetLibrary)
	if err != nil {
		return nil, err
	}
	defer releaseDst()
	dstPath := dstMgr.GetActiveLibraryPath()

	groups, err := groupItemRefs(params.SourceLibrary, params.ItemIDs)
	if err != nil {
		return nil, err
	}

	combined := &mcpserver.CrossLibraryTransferResult{
		Action: params.Action,
		Items:  make([]mcpserver.CrossLibraryTransferItemResult, 0, len(params.ItemIDs)),
	}
	mutated := make(map[string]mcpMutateFlags)

	for _, grp := range groups {
		srcMgr, releaseSrc, err := b.resolveManager(grp.library)
		if err != nil {
			for _, id := range grp.ids {
				combined.Failed++
				combined.Items = append(combined.Items, mcpserver.CrossLibraryTransferItemResult{
					SourceItemID: id,
					Error:        err.Error(),
				})
			}
			continue
		}
		srcPath := srcMgr.GetActiveLibraryPath()
		res, tErr := b.manager.TransferItemsBetweenLibraries(CrossLibraryTransferRequest{
			SourceLibraryPath:  srcPath,
			TargetLibraryPath:  dstPath,
			ItemIDs:            grp.ids,
			Action:             params.Action,
			TargetFolderID:     params.TargetFolderID,
			LinkSyncMode:       params.LinkSyncMode,
			MoveSourceBehavior: params.MoveSourceBehavior,
		})
		releaseSrc()
		if tErr != nil {
			for _, id := range grp.ids {
				combined.Failed++
				combined.Items = append(combined.Items, mcpserver.CrossLibraryTransferItemResult{
					SourceItemID: id,
					Error:        tErr.Error(),
				})
			}
			continue
		}
		combined.Transferred += res.Transferred
		combined.Skipped += res.Skipped
		combined.Failed += res.Failed
		for _, it := range res.Items {
			combined.Items = append(combined.Items, mcpserver.CrossLibraryTransferItemResult{
				SourceItemID: it.SourceItemID,
				TargetItemID: it.TargetItemID,
				Skipped:      it.Skipped,
				Error:        it.Error,
			})
		}
		if res.Transferred > 0 {
			mutated[dstPath] = mcpMutateFlags{items: true, folders: params.TargetFolderID != "", tags: true}
			if params.Action == CrossLibraryActionMove {
				mutated[srcPath] = mcpMutateFlags{items: true, folders: true}
			}
		}
	}

	b.notifyMutatedPaths(mutated)
	return combined, nil
}

func (b *mcpBackend) ManageLibraryLinks(_ context.Context, params mcpserver.ManageLibraryLinksParams) (*mcpserver.ManageLibraryLinksResult, error) {
	mgr, release, err := b.resolveManager(params.Library)
	if err != nil {
		return nil, err
	}
	defer release()

	rawIDs := make([]string, 0, len(params.ItemIDs))
	for _, ref := range params.ItemIDs {
		_, id := mcpserver.ParseItemRef(ref)
		if id != "" {
			rawIDs = append(rawIDs, id)
		}
	}

	out := &mcpserver.ManageLibraryLinksResult{Action: params.Action}
	switch params.Action {
	case "scan":
		scan, err := mgr.ScanCrossLibraryLinks()
		if err != nil {
			return nil, err
		}
		out.TotalLinks = scan.TotalLinks
		out.Healthy = scan.Healthy
		out.Broken = scan.Broken
		out.Issues = toMCPLinkIssues(scan.Issues)
	case "repair":
		rep, err := mgr.RepairCrossLibraryLinks(rawIDs, params.FallbackLibraryPaths)
		if err != nil {
			return nil, err
		}
		out.Repaired = rep.Repaired
		out.Unresolved = rep.Unresolved
		out.Issues = toMCPLinkIssues(rep.Issues)
		if rep.Repaired > 0 {
			b.notifyMutation(mgr, "items-updated")
		}
	case "materialize":
		if len(rawIDs) == 0 {
			return nil, errors.New("item_ids is required for materialize action")
		}
		n, err := mgr.BatchMaterializeLinkedItems(rawIDs)
		if err != nil {
			return nil, err
		}
		out.Updated = n
		if n > 0 {
			b.notifyMutation(mgr, "items-updated")
		}
	case "set_sync_mode":
		if len(rawIDs) == 0 {
			return nil, errors.New("item_ids is required for set_sync_mode action")
		}
		n, err := mgr.BatchSetItemLinkSyncMode(rawIDs, params.SyncMode)
		if err != nil {
			return nil, err
		}
		out.Updated = n
		if n > 0 {
			b.notifyMutation(mgr, "items-updated")
		}
	case "remove_broken":
		removed, err := mgr.RemoveBrokenLibraryLinks(rawIDs)
		if err != nil {
			return nil, err
		}
		out.Removed = removed
		if removed > 0 {
			b.notifyMutation(mgr, "items-updated")
		}
	default:
		return nil, fmt.Errorf("unsupported action: %s", params.Action)
	}
	return out, nil
}

func toMCPLinkIssues(issues []CrossLibraryLinkIssue) []mcpserver.LibraryLinkIssue {
	if len(issues) == 0 {
		return []mcpserver.LibraryLinkIssue{}
	}
	out := make([]mcpserver.LibraryLinkIssue, 0, len(issues))
	for _, it := range issues {
		out = append(out, mcpserver.LibraryLinkIssue{
			ItemID:            it.ItemID,
			ItemName:          it.ItemName,
			SourceLibraryID:   it.SourceLibraryID,
			SourceLibraryName: it.SourceLibraryName,
			SourceItemID:      it.SourceItemID,
			Status:            it.Status,
			Repaired:          it.Repaired,
			Detail:            it.Detail,
		})
	}
	return out
}

func (b *mcpBackend) TrashItems(_ context.Context, library string, itemIDs []string) (int, error) {
	groups, err := groupItemRefs(library, itemIDs)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, grp := range groups {
		mgr, release, err := b.resolveManager(grp.library)
		if err != nil {
			return total, err
		}
		if err := mgr.BatchMoveToTrash(grp.ids); err != nil {
			release()
			return total, err
		}
		total += len(grp.ids)
		b.notifyMutation(mgr, "items-updated")
		release()
	}
	return total, nil
}

func (b *mcpBackend) RestoreItems(_ context.Context, library string, itemIDs []string) (int, error) {
	groups, err := groupItemRefs(library, itemIDs)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, grp := range groups {
		mgr, release, err := b.resolveManager(grp.library)
		if err != nil {
			return total, err
		}
		if err := mgr.BatchRestoreFromTrash(grp.ids); err != nil {
			release()
			return total, err
		}
		total += len(grp.ids)
		b.notifyMutation(mgr, "items-updated")
		release()
	}
	return total, nil
}

func toMCPFolders(src []Folder) []mcpserver.FolderInfo {
	out := make([]mcpserver.FolderInfo, 0, len(src))
	for _, f := range src {
		out = append(out, mcpserver.FolderInfo{
			ID:        f.ID,
			Name:      f.Name,
			ParentID:  f.ParentID,
			SortOrder: f.SortOrder,
			ItemCount: f.ItemCount,
			Children:  toMCPFolders(f.Children),
		})
	}
	return out
}

func toMCPItemSummary(it Item) mcpserver.ItemSummary {
	return toMCPItemSummaryWithLib(it, "")
}

func toMCPItemSummaryWithLib(it Item, libraryID string) mcpserver.ItemSummary {
	tags := it.Tags
	if tags == nil {
		tags = []string{}
	}
	folders := it.Folders
	if folders == nil {
		folders = []string{}
	}
	qualifiedID := ""
	if libraryID != "" {
		qualifiedID = mcpserver.FormatQualifiedID(libraryID, it.ID)
	}
	return mcpserver.ItemSummary{
		ID:            it.ID,
		LibraryID:     libraryID,
		QualifiedID:   qualifiedID,
		Name:          it.Name,
		Filename:      it.Filename,
		Extension:     it.Extension,
		MimeType:      it.MimeType,
		Width:         it.Width,
		Height:        it.Height,
		Size:          it.Size,
		DominantColor: it.DominantColor,
		Rating:        it.Rating,
		Note:          truncateText(it.Note, 240),
		URL:           it.URL,
		Prompt:        truncateText(it.Prompt, 240),
		Tags:          tags,
		Folders:       folders,
		VariantCount:      len(it.Variants),
		VariantOf:         it.VariantOf,
		InTrash:           it.InTrash,
		IsLinked:          it.IsLinked,
		LinkType:          it.LinkType,
		SourceLibraryID:   it.SourceLibraryID,
		SourceLibraryName: it.SourceLibraryName,
		SourceItemID:      it.SourceItemID,
		LinkSyncMode:      it.LinkSyncMode,
		LinkStatus:        it.LinkStatus,
		CreatedAt:         it.CreatedAt,
		ImportedAt:        it.ImportedAt,
		UpdatedAt:         it.UpdatedAt,
	}
}

func toMCPItemSummariesWithLib(src []Item, libraryID string) []mcpserver.ItemSummary {
	out := make([]mcpserver.ItemSummary, 0, len(src))
	for _, it := range src {
		out = append(out, toMCPItemSummaryWithLib(it, libraryID))
	}
	return out
}

func toMCPItemDetailWithLib(it Item, libraryID string) mcpserver.ItemDetail {
	tags := it.Tags
	if tags == nil {
		tags = []string{}
	}
	folders := it.Folders
	if folders == nil {
		folders = []string{}
	}
	var meta *mcpserver.ImageMeta
	if it.Meta != nil {
		meta = &mcpserver.ImageMeta{
			ColorModel:  it.Meta.ColorModel,
			ColorSpace:  it.Meta.ColorSpace,
			HasAlpha:    it.Meta.HasAlpha,
			AspectRatio: it.Meta.AspectRatio,
			Orientation: it.Meta.Orientation,
			BitDepth:    it.Meta.BitDepth,
			Animated:    it.Meta.Animated,
			ExifMake:    it.Meta.ExifMake,
			ExifModel:   it.Meta.ExifModel,
			ExifDate:    it.Meta.ExifDate,
			Megapixels:  it.Meta.Megapixels,
		}
	}
	var versions []mcpserver.ItemVersion
	if len(it.Versions) > 0 {
		versions = make([]mcpserver.ItemVersion, 0, len(it.Versions))
		for _, v := range it.Versions {
			versions = append(versions, mcpserver.ItemVersion{
				ID:        v.ID,
				Filename:  v.Filename,
				Extension: v.Extension,
				MimeType:  v.MimeType,
				Size:      v.Size,
				Width:     v.Width,
				Height:    v.Height,
				CreatedAt: v.CreatedAt,
				Note:      v.Note,
				Prompt:    v.Prompt,
				Source:    v.Source,
			})
		}
	}
	qualifiedID := ""
	if libraryID != "" {
		qualifiedID = mcpserver.FormatQualifiedID(libraryID, it.ID)
	}
	return mcpserver.ItemDetail{
		ID:            it.ID,
		LibraryID:     libraryID,
		QualifiedID:   qualifiedID,
		Hex:           it.Hex,
		Name:          it.Name,
		Filename:      it.Filename,
		Extension:     it.Extension,
		MimeType:      it.MimeType,
		Width:         it.Width,
		Height:        it.Height,
		Size:          it.Size,
		HasThumbnail:  it.HasThumbnail,
		DominantColor: it.DominantColor,
		Palette:       it.Palette,
		Meta:          meta,
		Rating:        it.Rating,
		Note:          it.Note,
		URL:           it.URL,
		Prompt:        it.Prompt,
		Tags:          tags,
		Folders:       folders,
		Versions:      versions,
		Variants:          it.Variants,
		VariantOf:         it.VariantOf,
		InTrash:           it.InTrash,
		TrashedAt:         it.TrashedAt,
		IsLinked:          it.IsLinked,
		LinkType:          it.LinkType,
		SourceLibraryID:   it.SourceLibraryID,
		SourceLibraryName: it.SourceLibraryName,
		SourceItemID:      it.SourceItemID,
		LinkSyncMode:      it.LinkSyncMode,
		LinkStatus:        it.LinkStatus,
		CreatedAt:         it.CreatedAt,
		ImportedAt:        it.ImportedAt,
		UpdatedAt:         it.UpdatedAt,
		FilePath:          it.FilePath,
	}
}

func truncateText(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes]) + "…"
}

func ToMCPItemSummary(it Item) mcpserver.ItemSummary {
	return toMCPItemSummary(it)
}

func ToMCPItemSummaryWithLibrary(it Item, libraryID string) mcpserver.ItemSummary {
	return toMCPItemSummaryWithLib(it, libraryID)
}
