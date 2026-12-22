package core

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"bowerbird/pkg/mcpserver"
)

const MCPSettingsChangedEvent = "mcp-settings-changed"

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

	req := strings.TrimSpace(library)
	if req == "" {
		if bridge := b.WorkspaceBridge(); bridge != nil {
			if ctxSnap, err := bridge.GetWorkspaceContext(false); err == nil && ctxSnap != nil && ctxSnap.Library != nil && ctxSnap.Library.Path != "" {
				req = ctxSnap.Library.Path
			}
		}
	}

	if req == "" {
		if b.manager.GetActiveLibrary() != nil {
			return b.manager, noop, nil
		}
		if pool := b.manager.Pool(); pool != nil {
			if active := pool.AnyActive(); active != nil {
				return active, noop, nil
			}
		}
		return nil, noop, mcpserver.ErrNoActiveLibrary
	}

	cleanReq := filepath.Clean(req)
	if active := b.manager.GetActiveLibrary(); active != nil {
		if active.ID == req || filepath.Clean(active.Path) == cleanReq {
			return b.manager, noop, nil
		}
	}

	targetPath := ""
	if info, err := os.Stat(cleanReq); err == nil && info.IsDir() {
		if _, metaErr := os.Stat(filepath.Join(cleanReq, "library.json")); metaErr == nil {
			targetPath = cleanReq
		}
	}

	if targetPath == "" && b.manager.userData != nil {
		for _, p := range b.manager.userData.GetRecentLibraries() {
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

	if pool := b.manager.Pool(); pool != nil {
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

func (b *mcpBackend) ListLibraries(_ context.Context) ([]mcpserver.LibraryInfo, error) {
	if b == nil || b.manager == nil {
		return []mcpserver.LibraryInfo{}, nil
	}

	activePath := ""
	var activeLib *LibraryInfo
	if bridge := b.WorkspaceBridge(); bridge != nil {
		if snap, err := bridge.GetWorkspaceContext(false); err == nil && snap != nil && snap.Library != nil && snap.Library.Path != "" {
			activePath = filepath.Clean(snap.Library.Path)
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
			ID:        info.ID,
			Name:      name,
			Path:      p,
			Icon:      info.Icon,
			ItemCount: info.ItemCount,
			IsActive:  isActive,
		})
	}
	return out, nil
}

func (b *mcpBackend) GetLibraryStats(_ context.Context, library string) (*mcpserver.LibraryStats, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()

	ws, err := mgr.WorkspaceStats("desc")
	if err != nil {
		return nil, err
	}
	trash, err := mgr.GetTrashCount()
	if err != nil {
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
	return &mcpserver.LibraryStats{
		Library:            libInfo,
		Total:              ws.Total,
		UntaggedCount:      ws.UntaggedCount,
		UncategorizedCount: ws.UncategorizedCount,
		TrashCount:         trash,
		TotalSize:          ws.TotalSize,
		TopColors:          topColors,
	}, nil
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
			Items:     toMCPItemSummaries(filtered[offset:end]),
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
		Items:     toMCPItemSummaries(page.Items),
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
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, nil, err
	}
	defer release()

	raw := make([]Item, 0, len(itemIDs))
	var missing []string
	for _, id := range itemIDs {
		it, err := mgr.GetItem(id)
		if err != nil || it == nil {
			missing = append(missing, id)
			continue
		}
		raw = append(raw, *it)
	}
	mgr.filterActiveVariants(raw)
	items := make([]mcpserver.ItemDetail, len(raw))
	for i := range raw {
		items[i] = toMCPItemDetail(raw[i])
	}
	return items, missing, nil
}

func (b *mcpBackend) GetItemImage(_ context.Context, library string, itemID string, kind string) (*mcpserver.ItemImage, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()

	it, err := mgr.GetItem(itemID)
	if err != nil || it == nil {
		return nil, fmt.Errorf("%w: %s", mcpserver.ErrItemNotFound, itemID)
	}

	activePath := mgr.GetActiveLibraryPath()
	itemDir := filepath.Join(activePath, "items", it.ID)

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

func (b *mcpBackend) GetVariantGroup(_ context.Context, library string, itemID string) (*mcpserver.VariantGroup, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()

	primary, variants, err := mgr.GetVariantGroup(itemID)
	if err != nil {
		return nil, err
	}
	if primary == nil {
		return nil, fmt.Errorf("%w: %s", mcpserver.ErrItemNotFound, itemID)
	}
	primarySummary := toMCPItemSummary(*primary)
	return &mcpserver.VariantGroup{
		Primary:  &primarySummary,
		Variants: toMCPItemSummaries(variants),
	}, nil
}

func (b *mcpBackend) CreateTag(_ context.Context, library string, name string) (*mcpserver.TagInfo, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()

	tag, err := mgr.CreateTag(name)
	if err != nil {
		return nil, err
	}
	b.notifyMutation(mgr, "tags-updated")
	return &mcpserver.TagInfo{
		Name:      tag.Name,
		CreatedAt: tag.CreatedAt,
		ItemCount: tag.ItemCount,
	}, nil
}

func (b *mcpBackend) DeleteTag(_ context.Context, library string, name string) error {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return err
	}
	defer release()

	if err := mgr.DeleteTag(name); err != nil {
		return err
	}
	b.notifyMutation(mgr, "tags-updated")
	return nil
}

func (b *mcpBackend) UpdateItemTags(_ context.Context, library string, itemIDs []string, mode string, tags []string) (int, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return 0, err
	}
	defer release()

	updated := 0
	for _, id := range itemIDs {
		switch mode {
		case "set":
			if err := mgr.SetItemTags(id, tags); err != nil {
				return updated, err
			}
			updated++
		case "add":
			for _, tag := range tags {
				if err := mgr.AddTagToItem(id, tag); err != nil {
					return updated, err
				}
			}
			updated++
		case "remove":
			for _, tag := range tags {
				if err := mgr.RemoveTagFromItem(id, tag); err != nil {
					return updated, err
				}
			}
			updated++
		default:
			return updated, fmt.Errorf("invalid mode: %s", mode)
		}
	}
	b.notifyMutation(mgr, "tags-updated")
	b.notifyMutation(mgr, "items-updated")
	return updated, nil
}

func (b *mcpBackend) CreateFolder(_ context.Context, library string, name string, parentID string) (*mcpserver.FolderInfo, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()

	folder, err := mgr.CreateFolder(name, parentID)
	if err != nil {
		return nil, err
	}
	b.notifyMutation(mgr, "folders-updated")
	return &mcpserver.FolderInfo{
		ID:        folder.ID,
		Name:      folder.Name,
		ParentID:  folder.ParentID,
		SortOrder: folder.SortOrder,
		ItemCount: folder.ItemCount,
	}, nil
}

func (b *mcpBackend) RenameFolder(_ context.Context, library string, folderID string, name string) error {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return err
	}
	defer release()

	if err := mgr.RenameFolder(folderID, name); err != nil {
		return err
	}
	b.notifyMutation(mgr, "folders-updated")
	return nil
}

func (b *mcpBackend) MoveFolder(_ context.Context, library string, folderID string, parentID string) error {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return err
	}
	defer release()

	if err := mgr.MoveFolder(folderID, parentID); err != nil {
		return err
	}
	b.notifyMutation(mgr, "folders-updated")
	return nil
}

func (b *mcpBackend) DeleteFolder(_ context.Context, library string, folderID string) error {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return err
	}
	defer release()

	if err := mgr.DeleteFolder(folderID); err != nil {
		return err
	}
	b.notifyMutation(mgr, "folders-updated")
	return nil
}

func (b *mcpBackend) UpdateItemFolders(_ context.Context, library string, itemIDs []string, mode string, folderIDs []string, fromFolderID string, toFolderID string) (int, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return 0, err
	}
	defer release()

	updated := 0
	switch mode {
	case "remove":
		if err := mgr.BatchRemoveItemsFromFolders(itemIDs, folderIDs); err != nil {
			return 0, err
		}
		updated = len(itemIDs)
	case "set":
		for _, id := range itemIDs {
			if err := mgr.SetItemFolders(id, folderIDs); err != nil {
				return updated, err
			}
			updated++
		}
	case "add":
		for _, id := range itemIDs {
			for _, fid := range folderIDs {
				if err := mgr.AddItemToFolder(id, fid); err != nil {
					return updated, err
				}
			}
			updated++
		}
	case "move":
		for _, id := range itemIDs {
			if err := mgr.MoveItemToFolder(id, fromFolderID, toFolderID); err != nil {
				return updated, err
			}
			updated++
		}
	default:
		return 0, fmt.Errorf("invalid mode: %s", mode)
	}
	b.notifyMutation(mgr, "folders-updated")
	b.notifyMutation(mgr, "items-updated")
	return updated, nil
}

func (b *mcpBackend) RenameItem(_ context.Context, library string, itemID string, newName string) (*mcpserver.ItemSummary, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()

	updated, err := mgr.RenameItem(itemID, newName)
	if err != nil {
		return nil, err
	}
	b.notifyMutation(mgr, "items-updated")
	summary := toMCPItemSummary(mgr.activeVariantView(*updated))
	return &summary, nil
}

func (b *mcpBackend) UpdateItemMetadata(_ context.Context, library string, itemID string, patch mcpserver.MetadataPatch) (*mcpserver.ItemDetail, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()

	existing, err := mgr.GetItem(itemID)
	if err != nil || existing == nil {
		return nil, fmt.Errorf("%w: %s", mcpserver.ErrItemNotFound, itemID)
	}

	note := existing.Note
	rawURL := existing.URL
	rating := existing.Rating
	prompt := existing.Prompt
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

	var updated *Item = existing
	if detailsChanged {
		u, err := mgr.UpdateItemDetails(itemID, note, rawURL, rating, prompt)
		if err != nil {
			return nil, err
		}
		updated = u
	}

	if patch.Favorite != nil {
		isFav := false
		for _, t := range updated.Tags {
			if t == FavoriteTagName {
				isFav = true
				break
			}
		}
		if *patch.Favorite && !isFav {
			if err := mgr.AddTagToItem(itemID, FavoriteTagName); err != nil {
				return nil, err
			}
		} else if !*patch.Favorite && isFav {
			if err := mgr.RemoveTagFromItem(itemID, FavoriteTagName); err != nil {
				return nil, err
			}
		}
		if refreshed, err := mgr.GetItem(itemID); err == nil && refreshed != nil {
			updated = refreshed
		}
	}

	b.notifyMutation(mgr, "items-updated")
	if patch.Favorite != nil {
		b.notifyMutation(mgr, "tags-updated")
	}
	detail := toMCPItemDetail(mgr.activeVariantView(*updated))
	return &detail, nil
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

func (b *mcpBackend) ImportItem(ctx context.Context, params mcpserver.ImportItemParams) (*mcpserver.ItemDetail, error) {
	if b != nil && b.importSem != nil {
		select {
		case b.importSem <- struct{}{}:
			defer func() { <-b.importSem }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	mgr, release, err := b.resolveManager(params.Library)
	if err != nil {
		return nil, err
	}
	defer release()

	parentID := strings.TrimSpace(params.ParentID)
	if parentID != "" {
		parent, pErr := mgr.GetItem(parentID)
		if pErr != nil || parent == nil {
			return nil, fmt.Errorf("%w: parent_id %s", mcpserver.ErrItemNotFound, parentID)
		}
		if parent.InTrash {
			return nil, errors.New("cannot attach imported item to a trashed parent item")
		}
	}

	tags := append([]string(nil), params.Tags...)
	if params.Favorite {
		hasFav := false
		for _, t := range tags {
			if t == FavoriteTagName {
				hasFav = true
				break
			}
		}
		if !hasFav {
			tags = append(tags, FavoriteTagName)
		}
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
			return nil, decErr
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
		return nil, errors.New("one of file_path, url, or base64 is required")
	}
	if err != nil {
		return nil, err
	}
	if imported == nil {
		return nil, errors.New("import did not produce an item")
	}

	if parentID != "" && parentID != imported.ID {
		if _, linkErr := mgr.LinkVariants(parentID, []string{imported.ID}); linkErr != nil {
			return nil, linkErr
		}
		if refreshed, gErr := mgr.GetItem(imported.ID); gErr == nil && refreshed != nil {
			imported = refreshed
		}
	}

	b.notifyMutation(mgr, "items-updated")
	if len(tags) > 0 {
		b.notifyMutation(mgr, "tags-updated")
	}
	if len(opts.FolderIDs) > 0 || parentID != "" {
		b.notifyMutation(mgr, "folders-updated")
	}
	detail := toMCPItemDetail(mgr.activeVariantView(*imported))
	return &detail, nil
}

func (b *mcpBackend) LinkVariants(_ context.Context, library string, parentID string, variantIDs []string) (*mcpserver.ItemDetail, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()

	updated, err := mgr.LinkVariants(parentID, variantIDs)
	if err != nil {
		return nil, err
	}
	b.notifyMutation(mgr, "items-updated")
	detail := toMCPItemDetail(mgr.activeVariantView(*updated))
	return &detail, nil
}

func (b *mcpBackend) UnlinkVariant(_ context.Context, library string, parentID string, variantID string) (*mcpserver.ItemDetail, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()

	updated, err := mgr.UnlinkVariant(parentID, variantID)
	if err != nil {
		return nil, err
	}
	b.notifyMutation(mgr, "items-updated")
	detail := toMCPItemDetail(mgr.activeVariantView(*updated))
	return &detail, nil
}

func (b *mcpBackend) SetPrimaryVariant(_ context.Context, library string, parentID string, newPrimaryID string) (*mcpserver.ItemDetail, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()

	updated, err := mgr.SetPrimaryVariant(parentID, newPrimaryID)
	if err != nil {
		return nil, err
	}
	b.notifyMutation(mgr, "items-updated")
	detail := toMCPItemDetail(mgr.activeVariantView(*updated))
	return &detail, nil
}

func (b *mcpBackend) ReorderVariants(_ context.Context, library string, itemID string, orderedIDs []string) (*mcpserver.VariantGroup, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()

	updated, err := mgr.ReorderVariants(itemID, orderedIDs)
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
	primarySummary := toMCPItemSummary(*primary)
	return &mcpserver.VariantGroup{
		Primary:  &primarySummary,
		Variants: toMCPItemSummaries(variants),
	}, nil
}

func (b *mcpBackend) SetVariantGroup(_ context.Context, library string, itemIDs []string, coverID string, replace bool) (*mcpserver.VariantGroup, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()

	finalOrder := make([]string, 0, len(itemIDs)+1)
	seen := make(map[string]bool, len(itemIDs)+1)
	if coverID != "" {
		finalOrder = append(finalOrder, coverID)
		seen[coverID] = true
	}
	for _, id := range itemIDs {
		if !seen[id] {
			seen[id] = true
			finalOrder = append(finalOrder, id)
		}
	}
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
	primarySummary := toMCPItemSummary(*primary)
	return &mcpserver.VariantGroup{
		Primary:  &primarySummary,
		Variants: toMCPItemSummaries(variants),
	}, nil
}

func (b *mcpBackend) TrashItems(_ context.Context, library string, itemIDs []string) (int, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return 0, err
	}
	defer release()

	if err := mgr.BatchMoveToTrash(itemIDs); err != nil {
		return 0, err
	}
	b.notifyMutation(mgr, "items-updated")
	return len(itemIDs), nil
}

func (b *mcpBackend) RestoreItems(_ context.Context, library string, itemIDs []string) (int, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return 0, err
	}
	defer release()

	if err := mgr.BatchRestoreFromTrash(itemIDs); err != nil {
		return 0, err
	}
	b.notifyMutation(mgr, "items-updated")
	return len(itemIDs), nil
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
	tags := it.Tags
	if tags == nil {
		tags = []string{}
	}
	folders := it.Folders
	if folders == nil {
		folders = []string{}
	}
	return mcpserver.ItemSummary{
		ID:            it.ID,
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
		VariantCount:  len(it.Variants),
		VariantOf:     it.VariantOf,
		InTrash:       it.InTrash,
		CreatedAt:     it.CreatedAt,
		ImportedAt:    it.ImportedAt,
		UpdatedAt:     it.UpdatedAt,
	}
}

func toMCPItemSummaries(src []Item) []mcpserver.ItemSummary {
	out := make([]mcpserver.ItemSummary, 0, len(src))
	for _, it := range src {
		out = append(out, toMCPItemSummary(it))
	}
	return out
}

func toMCPItemDetail(it Item) mcpserver.ItemDetail {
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
	return mcpserver.ItemDetail{
		ID:            it.ID,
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
		Variants:      it.Variants,
		VariantOf:     it.VariantOf,
		InTrash:       it.InTrash,
		TrashedAt:     it.TrashedAt,
		CreatedAt:     it.CreatedAt,
		ImportedAt:    it.ImportedAt,
		UpdatedAt:     it.UpdatedAt,
		FilePath:      it.FilePath,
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
