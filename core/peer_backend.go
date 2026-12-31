package core

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"bowerbird/pkg/peerserver"
)

type peerBackend struct {
	manager     *LibraryManager
	mobileLibMu sync.RWMutex
	mobileMgr   *LibraryManager
}

func newPeerBackend(mgr *LibraryManager) *peerBackend {
	return &peerBackend{manager: mgr}
}

func (b *peerBackend) libraryManager() *LibraryManager {
	b.mobileLibMu.RLock()
	mgr := b.mobileMgr
	b.mobileLibMu.RUnlock()
	if mgr != nil {
		return mgr
	}
	if b.manager != nil {
		if b.manager.GetActiveLibrary() != nil {
			return b.manager
		}
		if pool := b.manager.Pool(); pool != nil {
			if active := pool.AnyActive(); active != nil {
				return active
			}
		}
	}
	return b.manager
}

func (b *peerBackend) HasSettings() bool {
	return b.manager != nil && b.manager.userData != nil
}

func (b *peerBackend) GetPeerSettings() peerserver.PeerSettings {
	if !b.HasSettings() {
		return peerserver.PeerSettings{Enabled: true, Port: 17878, PairingRequired: true}
	}
	ms := b.manager.userData.GetMobileSettings()
	return peerserver.PeerSettings{
		Enabled:         ms.Enabled,
		Port:            ms.Port,
		PairingRequired: ms.PairingRequired,
		AllowedNetworks: ms.AllowedNetworks,
	}
}

func (b *peerBackend) EnsureDeviceID() string {
	if !b.HasSettings() {
		return ""
	}
	return b.manager.userData.EnsureMobileDeviceID()
}

func (b *peerBackend) ListTokens() []peerserver.TokenEntry {
	if !b.HasSettings() {
		return nil
	}
	raw := b.manager.userData.ListMobileTokens()
	out := make([]peerserver.TokenEntry, 0, len(raw))
	for _, e := range raw {
		out = append(out, peerserver.TokenEntry{
			ID:         e.ID,
			Name:       e.DeviceName,
			Source:     e.Source,
			Token:      e.Token,
			Platform:   e.Platform,
			DeviceID:   e.DeviceID,
			CreatedAt:  e.CreatedAt,
			LastUsedAt: e.LastUsedAt,
		})
	}
	return out
}

func (b *peerBackend) HasToken(token string) bool {
	if !b.HasSettings() {
		return false
	}
	return b.manager.userData.HasMobileToken(token)
}

func (b *peerBackend) AddToken(entry peerserver.TokenEntry) error {
	if !b.HasSettings() {
		return ErrCoreNotInitialized
	}
	return b.manager.userData.AddMobileToken(MobileTokenEntry{
		ID:         entry.ID,
		Token:      entry.Token,
		DeviceName: entry.Name,
		Source:     entry.Source,
		Platform:   entry.Platform,
		DeviceID:   entry.DeviceID,
		CreatedAt:  entry.CreatedAt,
		LastUsedAt: entry.LastUsedAt,
	})
}

func (b *peerBackend) TouchToken(token string) {
	if b.HasSettings() {
		b.manager.userData.TouchMobileToken(token)
	}
}

func (b *peerBackend) HasActiveLibrary() bool {
	mgr := b.libraryManager()
	return mgr != nil && mgr.GetActiveLibrary() != nil
}

func (b *peerBackend) ActiveLibrarySummary() (string, int64, bool) {
	mgr := b.libraryManager()
	if mgr == nil {
		return "", 0, false
	}
	active := mgr.GetActiveLibrary()
	if active == nil {
		return "", 0, false
	}
	return active.Name, active.ItemCount, true
}

func (b *peerBackend) ListLibraries() []peerserver.LibraryInfo {
	mgr := b.libraryManager()
	var activePath string
	var activeLib *LibraryInfo
	if mgr != nil {
		activePath = filepath.Clean(strings.TrimSpace(mgr.GetActiveLibraryPath()))
		activeLib = mgr.GetActiveLibrary()
	}
	var desktopPath string
	var desktopLib *LibraryInfo
	var openPaths []string
	var recentPaths []string
	poolLibs := make(map[string]*LibraryInfo)
	if b.manager != nil {
		desktopPath = strings.TrimSpace(b.manager.GetActiveLibraryPath())
		desktopLib = b.manager.GetActiveLibrary()
		if pool := b.manager.Pool(); pool != nil {
			for _, info := range pool.ActiveLibraries() {
				if info != nil && strings.TrimSpace(info.Path) != "" {
					clean := filepath.Clean(strings.TrimSpace(info.Path))
					poolLibs[clean] = info
					openPaths = append(openPaths, clean)
				}
			}
		}
		if b.manager.userData != nil {
			openPaths = append(openPaths, b.manager.userData.GetOpenLibraries()...)
			recentPaths = b.manager.userData.GetRecentLibraries()
		}
	}

	seen := make(map[string]bool)
	var candidatePaths []string
	addPath := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		if clean == "." || seen[clean] {
			return
		}
		seen[clean] = true
		candidatePaths = append(candidatePaths, clean)
	}
	if activePath != "" && activePath != "." {
		addPath(activePath)
	}
	addPath(desktopPath)
	for _, p := range openPaths {
		addPath(p)
	}
	for _, p := range recentPaths {
		addPath(p)
	}

	result := make([]peerserver.LibraryInfo, 0, len(candidatePaths))
	for _, p := range candidatePaths {
		isActive := activePath != "" && activePath != "." && p == activePath
		var info *LibraryInfo
		if isActive && activeLib != nil {
			info = activeLib
		} else if pl, ok := poolLibs[p]; ok && pl != nil {
			info = pl
		} else if desktopLib != nil && desktopPath != "" && filepath.Clean(desktopPath) == p {
			info = desktopLib
		} else if meta := readLibraryMetadataFile(p); meta != nil {
			info = meta
		} else {
			if _, statErr := os.Stat(p); statErr != nil {
				continue
			}
			info = &LibraryInfo{
				ID:   filepath.Base(p),
				Name: strings.TrimSuffix(filepath.Base(p), ".library"),
				Path: p,
			}
		}
		name := info.Name
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(p), ".library")
		}
		id := info.ID
		if id == "" {
			id = filepath.Base(p)
		}
		result = append(result, peerserver.LibraryInfo{
			ID:        id,
			Name:      name,
			Path:      p,
			ItemCount: info.ItemCount,
			IsActive:  isActive,
		})
	}
	return result
}

func (b *peerBackend) SwitchLibrary(id, path string) error {
	targetPath := strings.TrimSpace(path)
	if targetPath == "" && id != "" {
		for _, lib := range b.ListLibraries() {
			if lib.ID == id {
				targetPath = lib.Path
				break
			}
		}
	}
	if targetPath == "" {
		return fmt.Errorf("library path or valid id is required")
	}
	targetPath = filepath.Clean(targetPath)
	if b.manager != nil {
		desktopPath := strings.TrimSpace(b.manager.GetActiveLibraryPath())
		if desktopPath != "" && filepath.Clean(desktopPath) == targetPath {
			b.mobileLibMu.Lock()
			oldMgr := b.mobileMgr
			b.mobileMgr = nil
			b.mobileLibMu.Unlock()
			if oldMgr != nil {
				if pool := b.manager.Pool(); pool != nil {
					pool.Release(oldMgr)
				} else {
					oldMgr.closeDBOnly()
				}
			}
			return nil
		}
	}
	var targetMgr *LibraryManager
	if b.manager != nil {
		if pool := b.manager.Pool(); pool != nil {
			acquired, err := pool.Acquire(targetPath)
			if err != nil {
				return err
			}
			targetMgr = acquired
		} else {
			child := b.manager.newChildManager()
			if _, err := child.OpenLibrary(targetPath); err != nil {
				return err
			}
			targetMgr = child
		}
	}
	if targetMgr == nil {
		return ErrCoreNotInitialized
	}
	b.mobileLibMu.Lock()
	oldMgr := b.mobileMgr
	b.mobileMgr = targetMgr
	b.mobileLibMu.Unlock()
	if oldMgr != nil {
		if b.manager != nil && b.manager.Pool() != nil {
			b.manager.Pool().Release(oldMgr)
		} else {
			oldMgr.closeDBOnly()
		}
	}
	return nil
}

func (b *peerBackend) Query(queryString, sortOrder string, offset, limit int) (peerserver.ItemsResponse, error) {
	mgr := b.libraryManager()
	if mgr == nil || mgr.GetActiveLibrary() == nil {
		return peerserver.ItemsResponse{Limit: limit, Offset: offset, Items: []peerserver.ItemSummary{}}, nil
	}
	spec, err := ParseQuery(queryString)
	if err != nil {
		return peerserver.ItemsResponse{}, fmt.Errorf("%w: %v", peerserver.ErrInvalidQuery, err)
	}
	items, total, err := mgr.QueryItems(spec, sortOrder, offset, limit)
	if err != nil {
		return peerserver.ItemsResponse{}, err
	}
	return peerserver.ItemsResponse{
		Total:  total,
		Limit:  limit,
		Offset: offset,
		Items:  peerItemSummaries(items),
	}, nil
}

func (b *peerBackend) LegacyList(p peerserver.LegacyListParams) (peerserver.ItemsResponse, error) {
	mgr := b.libraryManager()
	if mgr == nil || mgr.GetActiveLibrary() == nil {
		return peerserver.ItemsResponse{Limit: p.Limit, Offset: p.Offset, Items: []peerserver.ItemSummary{}}, nil
	}
	items, err := mgr.GetItems(p.Search, "desc")
	if err != nil {
		return peerserver.ItemsResponse{}, err
	}
	filtered := make([]Item, 0, len(items))
	for _, it := range items {
		if it.InTrash {
			continue
		}
		if p.Tag != "" {
			found := false
			for _, t := range it.Tags {
				if strings.EqualFold(t, p.Tag) {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		if p.FolderID != "" {
			found := false
			for _, f := range it.Folders {
				if f == p.FolderID {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		if p.Color != "" && !itemMatchesColor(it, p.Color) {
			continue
		}
		if p.Orientation != "" {
			orient := itemOrientation(it)
			if orient == "" {
				orient = "landscape"
			}
			if !strings.EqualFold(orient, p.Orientation) {
				continue
			}
		}
		filtered = append(filtered, it)
	}
	total := len(filtered)
	var page []Item
	if p.Offset < total {
		end := p.Offset + p.Limit
		if end > total {
			end = total
		}
		page = append([]Item(nil), filtered[p.Offset:end]...)
		mgr.filterActiveVariants(page)
	}
	return peerserver.ItemsResponse{
		Total:  total,
		Limit:  p.Limit,
		Offset: p.Offset,
		Items:  peerItemSummaries(page),
	}, nil
}

func (b *peerBackend) CollectionItems(name string, offset, limit int) (peerserver.ItemsResponse, error) {
	switch name {
	case "untagged":
		return b.Query("is:untagged", "desc", offset, limit)
	case "uncategorized":
		return b.Query("is:uncategorized", "desc", offset, limit)
	case "recent":
		return b.Query("", "desc", offset, limit)
	case "trash":
		mgr := b.libraryManager()
		if mgr == nil || mgr.GetActiveLibrary() == nil {
			return peerserver.ItemsResponse{Limit: limit, Offset: offset, Items: []peerserver.ItemSummary{}}, nil
		}
		items, err := mgr.GetTrashItems("", "desc")
		if err != nil {
			return peerserver.ItemsResponse{}, err
		}
		total := len(items)
		var page []Item
		if offset < total {
			end := offset + limit
			if end > total {
				end = total
			}
			page = append([]Item(nil), items[offset:end]...)
			mgr.filterActiveVariants(page)
		}
		return peerserver.ItemsResponse{
			Total:  total,
			Limit:  limit,
			Offset: offset,
			Items:  peerItemSummaries(page),
		}, nil
	default:
		return peerserver.ItemsResponse{}, fmt.Errorf("unknown collection %q", name)
	}
}

func (b *peerBackend) EmptyTrash() error {
	mgr := b.libraryManager()
	if mgr == nil || mgr.GetActiveLibrary() == nil {
		return ErrCoreNotInitialized
	}
	return mgr.EmptyTrash()
}

func (b *peerBackend) Stats() (peerserver.StatsResponse, error) {
	mgr := b.libraryManager()
	if mgr == nil || mgr.GetActiveLibrary() == nil {
		return peerserver.StatsResponse{TopColors: []string{}}, nil
	}
	ws, err := mgr.WorkspaceStats("desc")
	if err != nil {
		return peerserver.StatsResponse{}, err
	}
	trash, err := mgr.GetTrashCount()
	if err != nil {
		return peerserver.StatsResponse{}, err
	}
	topColors := ws.TopColors
	if topColors == nil {
		topColors = []string{}
	}
	return peerserver.StatsResponse{
		Total:              ws.Total,
		UntaggedCount:      ws.UntaggedCount,
		UncategorizedCount: ws.UncategorizedCount,
		TrashCount:         trash,
		TotalSize:          ws.TotalSize,
		TopColors:          topColors,
	}, nil
}

func (b *peerBackend) Tags() ([]peerserver.TagInfo, error) {
	mgr := b.libraryManager()
	if mgr == nil || mgr.GetActiveLibrary() == nil {
		return []peerserver.TagInfo{}, nil
	}
	tags, err := mgr.GetTags()
	if err != nil {
		return nil, err
	}
	out := make([]peerserver.TagInfo, 0, len(tags))
	for _, t := range tags {
		out = append(out, peerserver.TagInfo{
			Name:      t.Name,
			CreatedAt: t.CreatedAt,
			ItemCount: t.ItemCount,
		})
	}
	return out, nil
}

func (b *peerBackend) Folders() ([]peerserver.FolderInfo, error) {
	mgr := b.libraryManager()
	if mgr == nil || mgr.GetActiveLibrary() == nil {
		return []peerserver.FolderInfo{}, nil
	}
	folders, err := mgr.GetFolders()
	if err != nil {
		return nil, err
	}
	return convertFolders(folders), nil
}

func convertFolders(src []Folder) []peerserver.FolderInfo {
	out := make([]peerserver.FolderInfo, 0, len(src))
	for _, f := range src {
		out = append(out, peerserver.FolderInfo{
			ID:        f.ID,
			Name:      f.Name,
			ParentID:  f.ParentID,
			CreatedAt: f.CreatedAt,
			SortOrder: f.SortOrder,
			Children:  convertFolders(f.Children),
			ItemCount: f.ItemCount,
		})
	}
	return out
}

func readLibraryMetadataFile(libPath string) *LibraryInfo {
	if info := readLibraryManifestFile(libPath); info != nil {
		return info
	}
	raw, err := os.ReadFile(filepath.Join(libPath, "metadata.json"))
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

func (b *peerBackend) Colors() ([]string, error) {
	mgr := b.libraryManager()
	if mgr == nil || mgr.GetActiveLibrary() == nil {
		return []string{}, nil
	}
	items, err := mgr.GetItems("", "desc")
	if err != nil {
		return nil, err
	}
	type colorCount struct {
		hex   string
		count int
	}
	counts := make(map[string]int)
	for _, it := range items {
		if it.InTrash {
			continue
		}
		c := strings.ToUpper(strings.TrimSpace(it.DominantColor))
		if c != "" && strings.HasPrefix(c, "#") {
			counts[c]++
		}
	}
	list := make([]colorCount, 0, len(counts))
	for c, cnt := range counts {
		list = append(list, colorCount{hex: c, count: cnt})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].count == list[j].count {
			return list[i].hex < list[j].hex
		}
		return list[i].count > list[j].count
	})
	limit := 16
	if len(list) < limit {
		limit = len(list)
	}
	res := make([]string, 0, limit)
	for i := range limit {
		res = append(res, list[i].hex)
	}
	return res, nil
}

func (b *peerBackend) ItemDetail(id string) (*peerserver.ItemDetail, error) {
	mgr := b.libraryManager()
	if mgr == nil || mgr.GetActiveLibrary() == nil {
		return nil, ErrCoreNotInitialized
	}
	it, err := mgr.GetItem(id)
	if err != nil || it == nil {
		return nil, err
	}
	d := itemToPeerDetail(mgr.activeVariantView(*it))
	return &d, nil
}

func (b *peerBackend) DeleteItem(id string) (int, string, string) {
	mgr := b.libraryManager()
	if mgr == nil || mgr.GetActiveLibrary() == nil {
		return http.StatusServiceUnavailable, "NO_ACTIVE_LIBRARY", "no active library opened"
	}
	it, err := mgr.GetItem(id)
	if err != nil || it == nil {
		return http.StatusNotFound, "NOT_FOUND", "item not found"
	}
	if it.InTrash {
		return http.StatusConflict, "ERR_ITEM_ALREADY_TRASHED", "item is already in trash"
	}
	if err := mgr.MoveToTrash(id); err != nil {
		return http.StatusInternalServerError, "INTERNAL_ERROR", err.Error()
	}
	mgr.emit("library-items-trashed", []string{id})
	return http.StatusOK, "", ""
}

func (b *peerBackend) RestoreItem(id string) (bool, error) {
	mgr := b.libraryManager()
	if mgr == nil {
		return false, ErrCoreNotInitialized
	}
	it, err := mgr.GetItem(id)
	if err != nil || it == nil {
		return false, nil
	}
	return true, mgr.RestoreFromTrash(id)
}

func (b *peerBackend) AddItemTag(id, tag string) (bool, error) {
	mgr := b.libraryManager()
	if mgr == nil {
		return false, ErrCoreNotInitialized
	}
	it, err := mgr.GetItem(id)
	if err != nil || it == nil {
		return false, nil
	}
	return true, mgr.AddTagToItem(id, tag)
}

func (b *peerBackend) AddItemFolder(id, folderID string) (bool, error) {
	mgr := b.libraryManager()
	if mgr == nil {
		return false, ErrCoreNotInitialized
	}
	it, err := mgr.GetItem(id)
	if err != nil || it == nil {
		return false, nil
	}
	return true, mgr.AddItemToFolder(id, folderID)
}

func (b *peerBackend) ImportFiles(paths []string, folderID string) ([]peerserver.ItemDetail, error) {
	mgr := b.libraryManager()
	if mgr == nil || mgr.GetActiveLibrary() == nil {
		return nil, ErrCoreNotInitialized
	}
	items, err := mgr.ImportFilesFromMobileToFolder(paths, folderID)
	if err != nil {
		return nil, err
	}
	out := make([]peerserver.ItemDetail, 0, len(items))
	for _, it := range items {
		out = append(out, itemToPeerDetail(it))
	}
	return out, nil
}

func (b *peerBackend) defaultURLImporter(rawURL, folderID string) ([]peerserver.ItemDetail, error) {
	mgr := b.libraryManager()
	if mgr == nil || mgr.GetActiveLibrary() == nil {
		return nil, ErrCoreNotInitialized
	}
	opts := ImportItemOptions{URL: rawURL}
	if folderID != "" {
		opts.FolderIDs = []string{folderID}
	}
	single, err := mgr.ImportFromURLWithOptions(rawURL, opts)
	if err != nil {
		return nil, err
	}
	if single == nil {
		return nil, nil
	}
	return []peerserver.ItemDetail{itemToPeerDetail(*single)}, nil
}

func (b *peerBackend) ThumbnailPath(id string) (string, bool) {
	mgr := b.libraryManager()
	if mgr == nil {
		return "", false
	}
	it, err := mgr.GetItem(id)
	if err != nil || it == nil {
		return "", false
	}
	libPath := mgr.GetActiveLibraryPath()
	thumbPath := ResolveThumbnailPath(filepath.Join(libPath, "items", it.ID))
	if _, err := os.Stat(thumbPath); err != nil {
		return "", false
	}
	return thumbPath, true
}

func (b *peerBackend) OriginalPath(id string) (string, string, bool) {
	mgr := b.libraryManager()
	if mgr == nil {
		return "", "", false
	}
	it, err := mgr.GetItem(id)
	if err != nil || it == nil {
		return "", "", false
	}
	if _, err := os.Stat(it.FilePath); err != nil {
		return "", "", false
	}
	return it.FilePath, it.Filename, true
}

func (b *peerBackend) EmitEvent(name string, payload any) {
	if b.manager != nil {
		b.manager.emit(name, payload)
	}
}

func itemToPeerDetail(it Item) peerserver.ItemDetail {
	var meta *peerserver.ImageMeta
	if it.Meta != nil {
		meta = &peerserver.ImageMeta{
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
	return peerserver.ItemDetail{
		ID:            it.ID,
		Hex:           it.Hex,
		Name:          it.Name,
		Extension:     it.Extension,
		Filename:      it.Filename,
		Size:          it.Size,
		MimeType:      it.MimeType,
		Width:         it.Width,
		Height:        it.Height,
		HasThumbnail:  it.HasThumbnail,
		DominantColor: it.DominantColor,
		Palette:       it.Palette,
		Meta:          meta,
		Note:          it.Note,
		URL:           it.URL,
		Rating:        it.Rating,
		Prompt:        it.Prompt,
		Tags:          it.Tags,
		Folders:       it.Folders,
		InTrash:       it.InTrash,
		TrashedAt:     it.TrashedAt,
		CreatedAt:     it.CreatedAt,
		ImportedAt:    it.ImportedAt,
		UpdatedAt:     it.UpdatedAt,
		ItemPath:      it.ItemPath,
		FilePath:      it.FilePath,
		OriginalURL:   fmt.Sprintf("/api/v1/originals/%s", it.ID),
		ThumbnailURL:  fmt.Sprintf("/api/v1/thumbs/%s", it.ID),
		Variants:      it.Variants,
		VariantOf:     it.VariantOf,
	}
}

func peerItemSummaries(items []Item) []peerserver.ItemSummary {
	summaries := make([]peerserver.ItemSummary, 0, len(items))
	for _, it := range items {
		date := it.ImportedAt
		if it.CreatedAt > 0 {
			date = it.CreatedAt
		}
		if it.Meta != nil && it.Meta.ExifDate != "" {
			if t, parseErr := time.Parse("2006:01:02 15:04:05", it.Meta.ExifDate); parseErr == nil {
				date = t.UnixMilli()
			}
		}
		orientation := itemOrientation(it)
		if orientation == "" {
			orientation = "landscape"
		}
		summaries = append(summaries, peerserver.ItemSummary{
			ID:           it.ID,
			Name:         it.Name,
			Filename:     it.Filename,
			Extension:    it.Extension,
			Width:        it.Width,
			Height:       it.Height,
			Size:         it.Size,
			MimeType:     it.MimeType,
			ThumbnailURL: fmt.Sprintf("/api/v1/thumbs/%s", it.ID),
			OriginalURL:  fmt.Sprintf("/api/v1/originals/%s", it.ID),
			CreatedAt:    it.CreatedAt,
			ImportedAt:   it.ImportedAt,
			Date:         date,
			Orientation:  orientation,
			Tags:         it.Tags,
			Folders:      it.Folders,
			Variants:     it.Variants,
			VariantOf:    it.VariantOf,
		})
	}
	return summaries
}

const colorMatchToleranceSq = 115.0 * 115.0

type rgbColor struct {
	r, g, b uint8
}

func itemMatchesColor(it Item, targetHex string) bool {
	tr, tg, tb, ok := parseHexRGB(targetHex)
	if !ok {
		return false
	}
	return itemMatchesColorRGB(&it, tr, tg, tb)
}

func itemMatchesColorRGB(it *Item, tr, tg, tb uint8) bool {
	if it.DominantColor != "" {
		if r, g, b, ok := parseHexRGB(it.DominantColor); ok {
			if perceptualColorDistanceSq(r, g, b, tr, tg, tb) <= colorMatchToleranceSq {
				return true
			}
		}
	}
	for _, p := range it.Palette {
		if p == "" {
			continue
		}
		if r, g, b, ok := parseHexRGB(p); ok {
			if perceptualColorDistanceSq(r, g, b, tr, tg, tb) <= colorMatchToleranceSq {
				return true
			}
		}
	}
	return false
}

func colorDistanceHex(hexA, hexB string) float64 {
	r1, g1, b1, ok1 := parseHexRGB(hexA)
	r2, g2, b2, ok2 := parseHexRGB(hexB)
	if !ok1 || !ok2 {
		return 999.0
	}
	return math.Sqrt(perceptualColorDistanceSq(r1, g1, b1, r2, g2, b2))
}

func parseHexNibble(c byte) (uint8, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

func parseHexRGB(h string) (uint8, uint8, uint8, bool) {
	start, end := 0, len(h)
	for start < end && (h[start] == ' ' || h[start] == '\t' || h[start] == '\n' || h[start] == '\r') {
		start++
	}
	for end > start && (h[end-1] == ' ' || h[end-1] == '\t' || h[end-1] == '\n' || h[end-1] == '\r') {
		end--
	}
	if start < end && h[start] == '#' {
		start++
	}
	if end-start != 6 {
		return 0, 0, 0, false
	}
	h0, ok0 := parseHexNibble(h[start])
	h1, ok1 := parseHexNibble(h[start+1])
	h2, ok2 := parseHexNibble(h[start+2])
	h3, ok3 := parseHexNibble(h[start+3])
	h4, ok4 := parseHexNibble(h[start+4])
	h5, ok5 := parseHexNibble(h[start+5])
	if !(ok0 && ok1 && ok2 && ok3 && ok4 && ok5) {
		return 0, 0, 0, false
	}
	return (h0 << 4) | h1, (h2 << 4) | h3, (h4 << 4) | h5, true
}
