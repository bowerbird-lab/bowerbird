package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (m *LibraryManager) resolveSourceLibraryLocation(sourceLibID string) (string, string, bool) {
	sourceLibID = strings.TrimSpace(sourceLibID)
	if sourceLibID == "" {
		return "", "", false
	}
	if active := m.GetActiveLibrary(); active != nil && active.ID == sourceLibID && active.Path != "" {
		return active.Path, active.Name, true
	}
	if pool := m.Pool(); pool != nil {
		if mgr := pool.FindByID(sourceLibID); mgr != nil {
			if info := mgr.GetActiveLibrary(); info != nil && info.Path != "" {
				return info.Path, info.Name, true
			}
		}
	}
	if m.userData != nil {
		if entry, ok := m.userData.LookupLibrary(sourceLibID); ok && entry.Path != "" {
			if _, err := os.Stat(filepath.Join(entry.Path, libraryManifestName)); err == nil {
				return entry.Path, entry.Name, true
			}
		}
	}
	return "", "", false
}

func (m *LibraryManager) resolveLinkedItemPaths(item *Item, port int) {
	item.OriginalURL = fmt.Sprintf("http://127.0.0.1:%d/asset/item/%s/original", port, item.ID)
	item.ThumbnailURL = fmt.Sprintf("http://127.0.0.1:%d/asset/item/%s/thumbnail", port, item.ID)
	item.DownloadURL = fmt.Sprintf("http://127.0.0.1:%d/asset/download/%s", port, item.ID)

	srcPath, srcName, ok := m.resolveSourceLibraryLocation(item.SourceLibraryID)
	if !ok {
		item.ItemPath = ""
		item.FilePath = ""
		item.ShellPath = ""
		item.FileURL = ""
		item.LinkStatus = LinkStatusMissingLibrary
		return
	}
	if srcName != "" {
		item.SourceLibraryName = srcName
	}

	item.ItemPath = filepath.Join(srcPath, "items", item.SourceItemID)
	item.FilePath = filepath.Join(item.ItemPath, item.Filename)
	item.ShellPath = EscapeShellPath(item.FilePath)
	item.FileURL = PathToURL(item.FilePath)

	if pool := m.Pool(); pool != nil {
		if srcMgr := pool.FindByID(item.SourceLibraryID); srcMgr != nil {
			srcItem, err := srcMgr.GetItem(item.SourceItemID)
			if err != nil || srcItem == nil {
				item.LinkStatus = LinkStatusMissingItem
				return
			}
			if srcItem.InTrash {
				item.LinkStatus = LinkStatusTrashedInSource
				return
			}
		}
	}

	if _, err := os.Stat(item.FilePath); err != nil {
		item.LinkStatus = LinkStatusMissingItem
		return
	}
	item.LinkStatus = LinkStatusOK
}

func (m *LibraryManager) effectiveLinkSyncMode(item *Item) string {
	if item != nil {
		switch item.LinkSyncMode {
		case LinkSyncModeBidirectional, LinkSyncModeLocal:
			return item.LinkSyncMode
		}
	}
	if m.userData != nil {
		return m.userData.GetCrossLibrarySettings().DefaultLinkSync
	}
	return LinkSyncModeBidirectional
}

func (m *LibraryManager) acquireLibraryForCrossOp(libraryPath string) (*LibraryManager, func(), error) {
	clean := filepath.Clean(strings.TrimSpace(libraryPath))
	if clean == "" {
		return nil, nil, errors.New("library path is required")
	}
	if active := m.GetActiveLibrary(); active != nil && filepath.Clean(active.Path) == clean {
		return m, func() {}, nil
	}
	if pool := m.Pool(); pool != nil {
		mgr, err := pool.Acquire(clean)
		if err != nil {
			return nil, nil, err
		}
		return mgr, func() { pool.Release(mgr) }, nil
	}
	sub := m.newChildManager()
	if _, err := sub.openLibraryInternal(clean, false); err != nil {
		return nil, nil, err
	}
	return sub, func() { sub.closeDBOnly() }, nil
}

func (m *LibraryManager) acquireSourceLibraryByID(sourceLibID string) (*LibraryManager, func(), error) {
	sourceLibID = strings.TrimSpace(sourceLibID)
	if sourceLibID == "" {
		return nil, nil, errors.New("source library id is required")
	}
	if active := m.GetActiveLibrary(); active != nil && active.ID == sourceLibID {
		return m, func() {}, nil
	}
	if pool := m.Pool(); pool != nil {
		if mgr := pool.FindByID(sourceLibID); mgr != nil {
			if info := mgr.GetActiveLibrary(); info != nil {
				acquired, err := pool.Acquire(info.Path)
				if err == nil {
					return acquired, func() { pool.Release(acquired) }, nil
				}
			}
		}
	}
	srcPath, _, ok := m.resolveSourceLibraryLocation(sourceLibID)
	if !ok {
		return nil, nil, fmt.Errorf("source library %s not found", sourceLibID)
	}
	return m.acquireLibraryForCrossOp(srcPath)
}

func (m *LibraryManager) TransferItemsBetweenLibraries(req CrossLibraryTransferRequest) (*CrossLibraryTransferResult, error) {
	action := strings.TrimSpace(req.Action)
	switch action {
	case CrossLibraryActionMove, CrossLibraryActionCopy, CrossLibraryActionLink:
	default:
		return nil, fmt.Errorf("unsupported cross-library action: %s", req.Action)
	}

	if len(req.ItemIDs) == 0 {
		return &CrossLibraryTransferResult{Action: action, Items: []CrossLibraryTransferItemResult{}}, nil
	}

	srcPath := filepath.Clean(strings.TrimSpace(req.SourceLibraryPath))
	dstPath := filepath.Clean(strings.TrimSpace(req.TargetLibraryPath))
	if srcPath == "" || dstPath == "" {
		return nil, errors.New("source and target library paths are required")
	}
	if srcPath == dstPath {
		return nil, errors.New("source and target libraries must be different")
	}

	settings := DefaultCrossLibrarySettings()
	if m.userData != nil {
		settings = m.userData.GetCrossLibrarySettings()
	}
	linkSyncMode := strings.TrimSpace(req.LinkSyncMode)
	if linkSyncMode != LinkSyncModeBidirectional && linkSyncMode != LinkSyncModeLocal {
		linkSyncMode = settings.DefaultLinkSync
	}
	moveBehavior := strings.TrimSpace(req.MoveSourceBehavior)
	if moveBehavior != MoveSourceBehaviorTrash && moveBehavior != MoveSourceBehaviorDelete {
		moveBehavior = settings.MoveSourceBehavior
	}

	srcMgr, releaseSrc, err := m.acquireLibraryForCrossOp(srcPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open source library: %w", err)
	}
	defer releaseSrc()

	dstMgr, releaseDst, err := m.acquireLibraryForCrossOp(dstPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open target library: %w", err)
	}
	defer releaseDst()

	srcLib := srcMgr.GetActiveLibrary()
	dstLib := dstMgr.GetActiveLibrary()
	if srcLib == nil || dstLib == nil {
		return nil, errors.New("failed to resolve active libraries")
	}
	if srcLib.ID == dstLib.ID {
		return nil, errors.New("source and target libraries have the same ID")
	}

	res := &CrossLibraryTransferResult{
		Action: action,
		Items:  make([]CrossLibraryTransferItemResult, 0, len(req.ItemIDs)),
	}

	for _, rawID := range req.ItemIDs {
		id := strings.TrimSpace(rawID)
		if id == "" {
			continue
		}
		itemRes := m.transferSingleItem(srcMgr, dstMgr, srcLib, dstLib, id, action, req.TargetFolderID, linkSyncMode, moveBehavior)
		res.Items = append(res.Items, itemRes)
		switch {
		case itemRes.Error != "":
			res.Failed++
		case itemRes.Skipped:
			res.Skipped++
		default:
			res.Transferred++
		}
	}

	return res, nil
}

func (m *LibraryManager) transferSingleItem(
	srcMgr, dstMgr *LibraryManager,
	srcLib, dstLib *LibraryInfo,
	itemID, action, targetFolderID, linkSyncMode, moveBehavior string,
) CrossLibraryTransferItemResult {
	srcItem, err := srcMgr.GetItem(itemID)
	if err != nil || srcItem == nil {
		return CrossLibraryTransferItemResult{SourceItemID: itemID, Error: "source item not found"}
	}

	switch action {
	case CrossLibraryActionLink:
		canonLibID, canonLibName, canonItemID, canonItem, err := m.canonicalizeItemSource(srcMgr, srcLib, srcItem)
		if err != nil {
			return CrossLibraryTransferItemResult{SourceItemID: itemID, Error: err.Error()}
		}
		if canonLibID == dstLib.ID {
			return CrossLibraryTransferItemResult{SourceItemID: itemID, Skipped: true}
		}
		targetID, skipped, err := dstMgr.createLibraryLinkRecord(canonItem, canonLibID, canonLibName, canonItemID, targetFolderID, linkSyncMode)
		if err != nil {
			return CrossLibraryTransferItemResult{SourceItemID: itemID, Error: err.Error()}
		}
		return CrossLibraryTransferItemResult{SourceItemID: itemID, TargetItemID: targetID, Skipped: skipped}

	case CrossLibraryActionCopy:
		_, _, _, canonItem, err := m.canonicalizeItemSource(srcMgr, srcLib, srcItem)
		if err != nil {
			return CrossLibraryTransferItemResult{SourceItemID: itemID, Error: err.Error()}
		}
		newID, err := dstMgr.copyPhysicalItemFrom(canonItem, targetFolderID)
		if err != nil {
			return CrossLibraryTransferItemResult{SourceItemID: itemID, Error: err.Error()}
		}
		return CrossLibraryTransferItemResult{SourceItemID: itemID, TargetItemID: newID}

	case CrossLibraryActionMove:
		if srcItem.IsLinked {
			if srcItem.SourceLibraryID == dstLib.ID {
				return CrossLibraryTransferItemResult{SourceItemID: itemID, Skipped: true}
			}
			syncMode := srcItem.LinkSyncMode
			if syncMode == "" {
				syncMode = linkSyncMode
			}
			targetID, skipped, err := dstMgr.createLibraryLinkRecord(srcItem, srcItem.SourceLibraryID, srcItem.SourceLibraryName, srcItem.SourceItemID, targetFolderID, syncMode)
			if err != nil {
				return CrossLibraryTransferItemResult{SourceItemID: itemID, Error: err.Error()}
			}
			if !skipped {
				if moveBehavior == MoveSourceBehaviorDelete {
					_ = srcMgr.DeleteItem(itemID)
				} else {
					_ = srcMgr.MoveToTrash(itemID)
				}
			}
			return CrossLibraryTransferItemResult{SourceItemID: itemID, TargetItemID: targetID, Skipped: skipped}
		}

		newID, err := dstMgr.copyPhysicalItemFrom(srcItem, targetFolderID)
		if err != nil {
			return CrossLibraryTransferItemResult{SourceItemID: itemID, Error: err.Error()}
		}
		m.propagateSourceItemMoved(srcLib.ID, srcItem.ID, dstLib.ID, dstLib.Name, newID)
		if moveBehavior == MoveSourceBehaviorDelete {
			if delErr := srcMgr.DeleteItem(srcItem.ID); delErr != nil {
				return CrossLibraryTransferItemResult{SourceItemID: itemID, TargetItemID: newID, Error: delErr.Error()}
			}
		} else {
			if trashErr := srcMgr.MoveToTrash(srcItem.ID); trashErr != nil {
				return CrossLibraryTransferItemResult{SourceItemID: itemID, TargetItemID: newID, Error: trashErr.Error()}
			}
		}
		return CrossLibraryTransferItemResult{SourceItemID: itemID, TargetItemID: newID}
	}

	return CrossLibraryTransferItemResult{SourceItemID: itemID, Error: "invalid action"}
}

func (m *LibraryManager) canonicalizeItemSource(srcMgr *LibraryManager, srcLib *LibraryInfo, item *Item) (string, string, string, *Item, error) {
	if !item.IsLinked {
		return srcLib.ID, srcLib.Name, item.ID, item, nil
	}
	origMgr, release, err := m.acquireSourceLibraryByID(item.SourceLibraryID)
	if err != nil {
		return item.SourceLibraryID, item.SourceLibraryName, item.SourceItemID, item, nil
	}
	defer release()
	origLib := origMgr.GetActiveLibrary()
	origItem, getErr := origMgr.GetItem(item.SourceItemID)
	if getErr != nil || origItem == nil {
		return "", "", "", nil, fmt.Errorf("canonical source item %s not found in library %s", item.SourceItemID, item.SourceLibraryID)
	}
	libName := item.SourceLibraryName
	if origLib != nil && origLib.Name != "" {
		libName = origLib.Name
	}
	return item.SourceLibraryID, libName, origItem.ID, origItem, nil
}

func (m *LibraryManager) createLibraryLinkRecord(
	srcItem *Item,
	sourceLibID, sourceLibName, sourceItemID string,
	targetFolderID string,
	linkSyncMode string,
) (string, bool, error) {
	m.mu.RLock()
	db := m.db
	active := m.activeLib
	port := m.GetAssetServerPort()
	m.mu.RUnlock()

	if db == nil || active == nil {
		return "", false, errors.New("no active library")
	}

	var existingID string
	err := db.QueryRow(
		`SELECT id FROM items WHERE link_type = ? AND source_library_id = ? AND source_item_id = ? AND COALESCE(in_trash, 0) = 0 LIMIT 1`,
		LinkTypeLibrary, sourceLibID, sourceItemID,
	).Scan(&existingID)
	if err == nil && existingID != "" {
		if strings.TrimSpace(targetFolderID) != "" {
			_ = m.AddItemToFolder(existingID, targetFolderID)
		}
		return existingID, true, nil
	}

	newID, err := generateUniqueLinkItemID(db)
	if err != nil {
		return "", false, err
	}

	now := time.Now().Unix()
	hasThumbInt := 0
	if srcItem.HasThumbnail {
		hasThumbInt = 1
	}
	paletteStr := strings.Join(srcItem.Palette, ",")
	metaJSON := ""
	if srcItem.Meta != nil {
		if b, mErr := json.Marshal(srcItem.Meta); mErr == nil {
			metaJSON = string(b)
		}
	}
	tagsStr := strings.Join(srcItem.Tags, ",")

	_, err = db.Exec(
		`INSERT INTO items (
			id, hex, name, extension, filename, size, mime_type, width, height, has_thumbnail,
			dominant_color, palette, meta_json, tags, note, url, rating, prompt,
			created_at, imported_at, updated_at,
			link_type, source_library_id, source_item_id, source_library_name, link_sync_mode
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		newID, srcItem.Hex, srcItem.Name, srcItem.Extension, srcItem.Filename, srcItem.Size, srcItem.MimeType,
		srcItem.Width, srcItem.Height, hasThumbInt,
		srcItem.DominantColor, paletteStr, metaJSON, tagsStr, srcItem.Note, srcItem.URL, srcItem.Rating, srcItem.Prompt,
		srcItem.CreatedAt, now, now,
		LinkTypeLibrary, sourceLibID, sourceItemID, sourceLibName, linkSyncMode,
	)
	if err != nil {
		return "", false, fmt.Errorf("failed to insert linked item: %w", err)
	}

	for _, t := range srcItem.Tags {
		cleanTag := strings.TrimSpace(t)
		if cleanTag != "" {
			_, _ = db.Exec("INSERT OR IGNORE INTO tags (name, created_at, color) VALUES (?, ?, '')", cleanTag, now)
		}
	}

	folders := []string{}
	if fid := strings.TrimSpace(targetFolderID); fid != "" {
		_, _ = db.Exec("INSERT OR IGNORE INTO item_folders (item_id, folder_id, added_at) VALUES (?, ?, ?)", newID, fid, now)
		folders = append(folders, fid)
	}

	created := *srcItem
	created.ID = newID
	created.ImportedAt = now
	created.UpdatedAt = now
	created.InTrash = false
	created.TrashedAt = 0
	created.Folders = folders
	created.Variants = nil
	created.VariantOf = ""
	created.IsLinked = true
	created.LinkType = LinkTypeLibrary
	created.SourceLibraryID = sourceLibID
	created.SourceLibraryName = sourceLibName
	created.SourceItemID = sourceItemID
	created.LinkSyncMode = linkSyncMode
	if created.Tags == nil {
		created.Tags = []string{}
	}
	if created.Palette == nil {
		created.Palette = []string{}
	}
	m.populateItemPaths(&created, active.Path, port)
	m.upsertItemsInCache([]Item{created}, strings.TrimSpace(targetFolderID))
	m.notifyItemsUpdated()
	return newID, false, nil
}

func (m *LibraryManager) copyPhysicalItemFrom(srcItem *Item, targetFolderID string) (string, error) {
	m.mu.RLock()
	db := m.db
	active := m.activeLib
	port := m.GetAssetServerPort()
	m.mu.RUnlock()

	if db == nil || active == nil {
		return "", errors.New("no active library")
	}
	if srcItem.FilePath == "" {
		return "", errors.New("source file path is empty")
	}
	if _, err := os.Stat(srcItem.FilePath); err != nil {
		return "", fmt.Errorf("source file not accessible: %w", err)
	}

	itemsRoot := filepath.Join(active.Path, "items")
	newID, itemDir, err := allocateAndCreateItemDir(db, itemsRoot)
	if err != nil {
		return "", fmt.Errorf("failed to allocate target item directory: %w", err)
	}
	cleanupDir := true
	defer func() {
		if cleanupDir {
			_ = os.RemoveAll(itemDir)
		}
	}()

	dstFilePath := filepath.Join(itemDir, srcItem.Filename)
	if err := copyFileContents(srcItem.FilePath, dstFilePath); err != nil {
		return "", fmt.Errorf("failed to copy item file: %w", err)
	}

	if srcItem.ItemPath != "" {
		srcThumb := ResolveThumbnailPath(srcItem.ItemPath)
		if _, statErr := os.Stat(srcThumb); statErr == nil {
			_ = copyFileContents(srcThumb, filepath.Join(itemDir, filepath.Base(srcThumb)))
		}
		srcVersions := filepath.Join(srcItem.ItemPath, "versions")
		if info, statErr := os.Stat(srcVersions); statErr == nil && info.IsDir() {
			_ = copyDirContents(srcVersions, filepath.Join(itemDir, "versions"))
		}
	}

	now := time.Now().Unix()
	folders := []string{}
	if fid := strings.TrimSpace(targetFolderID); fid != "" {
		folders = append(folders, fid)
	}
	tags := append([]string{}, srcItem.Tags...)
	if tags == nil {
		tags = []string{}
	}
	palette := append([]string{}, srcItem.Palette...)
	if palette == nil {
		palette = []string{}
	}

	meta := ItemMetadata{
		ID:            newID,
		Hex:           srcItem.Hex,
		Name:          srcItem.Name,
		Extension:     srcItem.Extension,
		Filename:      srcItem.Filename,
		Size:          srcItem.Size,
		MimeType:      srcItem.MimeType,
		Width:         srcItem.Width,
		Height:        srcItem.Height,
		HasThumbnail:  srcItem.HasThumbnail,
		DominantColor: srcItem.DominantColor,
		Palette:       palette,
		Meta:          srcItem.Meta,
		Note:          srcItem.Note,
		URL:           srcItem.URL,
		Rating:        srcItem.Rating,
		Prompt:        srcItem.Prompt,
		Tags:          tags,
		Folders:       folders,
		Versions:      readItemVersions(itemDir),
		CreatedAt:     srcItem.CreatedAt,
		ImportedAt:    now,
		UpdatedAt:     now,
	}
	if metaBytes, mErr := json.MarshalIndent(meta, "", "  "); mErr == nil {
		_ = os.WriteFile(filepath.Join(itemDir, itemMetadataName), metaBytes, 0644)
	}

	hasThumbInt := 0
	if srcItem.HasThumbnail {
		hasThumbInt = 1
	}
	paletteStr := strings.Join(palette, ",")
	metaJSON := ""
	if srcItem.Meta != nil {
		if b, mErr := json.Marshal(srcItem.Meta); mErr == nil {
			metaJSON = string(b)
		}
	}
	tagsStr := strings.Join(tags, ",")

	_, err = db.Exec(
		`INSERT INTO items (
			id, hex, name, extension, filename, size, mime_type, width, height, has_thumbnail,
			dominant_color, palette, meta_json, tags, note, url, rating, prompt,
			created_at, imported_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		newID, srcItem.Hex, srcItem.Name, srcItem.Extension, srcItem.Filename, srcItem.Size, srcItem.MimeType,
		srcItem.Width, srcItem.Height, hasThumbInt,
		srcItem.DominantColor, paletteStr, metaJSON, tagsStr, srcItem.Note, srcItem.URL, srcItem.Rating, srcItem.Prompt,
		srcItem.CreatedAt, now, now,
	)
	if err != nil {
		return "", fmt.Errorf("failed to insert copied item: %w", err)
	}

	for _, t := range tags {
		cleanTag := strings.TrimSpace(t)
		if cleanTag != "" {
			_, _ = db.Exec("INSERT OR IGNORE INTO tags (name, created_at, color) VALUES (?, ?, '')", cleanTag, now)
		}
	}
	for _, fid := range folders {
		_, _ = db.Exec("INSERT OR IGNORE INTO item_folders (item_id, folder_id, added_at) VALUES (?, ?, ?)", newID, fid, now)
	}

	cleanupDir = false

	created := *srcItem
	created.ID = newID
	created.ImportedAt = now
	created.UpdatedAt = now
	created.InTrash = false
	created.TrashedAt = 0
	created.Folders = folders
	created.Tags = tags
	created.Palette = palette
	created.Variants = nil
	created.VariantOf = ""
	created.IsLinked = false
	created.LinkType = ""
	created.SourceLibraryID = ""
	created.SourceLibraryName = ""
	created.SourceItemID = ""
	created.LinkSyncMode = ""
	created.LinkStatus = ""
	m.populateItemPaths(&created, active.Path, port)
	m.upsertItemsInCache([]Item{created}, strings.TrimSpace(targetFolderID))
	m.notifyItemsUpdated()
	return newID, nil
}

func (m *LibraryManager) MaterializeLinkedItem(id string) (*Item, error) {
	m.mu.RLock()
	db := m.db
	active := m.activeLib
	port := m.GetAssetServerPort()
	m.mu.RUnlock()

	if db == nil || active == nil {
		return nil, errors.New("no active library")
	}

	item, err := m.GetItem(id)
	if err != nil || item == nil {
		return nil, errors.New("item not found")
	}
	if !item.IsLinked {
		return item, nil
	}
	if item.FilePath == "" {
		return nil, errors.New("linked source file is unavailable")
	}
	if _, err := os.Stat(item.FilePath); err != nil {
		return nil, fmt.Errorf("linked source file not found: %w", err)
	}

	itemDir := filepath.Join(active.Path, "items", item.ID)
	if err := os.MkdirAll(itemDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create item directory: %w", err)
	}
	cleanupDir := true
	defer func() {
		if cleanupDir {
			_ = os.RemoveAll(itemDir)
		}
	}()

	dstFilePath := filepath.Join(itemDir, item.Filename)
	if err := copyFileContents(item.FilePath, dstFilePath); err != nil {
		return nil, fmt.Errorf("failed to copy linked file: %w", err)
	}
	if item.ItemPath != "" {
		srcThumb := ResolveThumbnailPath(item.ItemPath)
		if _, statErr := os.Stat(srcThumb); statErr == nil {
			_ = copyFileContents(srcThumb, filepath.Join(itemDir, filepath.Base(srcThumb)))
		}
	}

	now := time.Now().Unix()
	meta := ItemMetadata{
		ID:            item.ID,
		Hex:           item.Hex,
		Name:          item.Name,
		Extension:     item.Extension,
		Filename:      item.Filename,
		Size:          item.Size,
		MimeType:      item.MimeType,
		Width:         item.Width,
		Height:        item.Height,
		HasThumbnail:  item.HasThumbnail,
		DominantColor: item.DominantColor,
		Palette:       item.Palette,
		Meta:          item.Meta,
		Note:          item.Note,
		URL:           item.URL,
		Rating:        item.Rating,
		Prompt:        item.Prompt,
		Tags:          item.Tags,
		Folders:       item.Folders,
		CreatedAt:     item.CreatedAt,
		ImportedAt:    item.ImportedAt,
		UpdatedAt:     now,
	}
	if metaBytes, mErr := json.MarshalIndent(meta, "", "  "); mErr == nil {
		_ = os.WriteFile(filepath.Join(itemDir, itemMetadataName), metaBytes, 0644)
	}

	_, err = db.Exec(
		`UPDATE items SET link_type = '', source_library_id = '', source_item_id = '', source_library_name = '', link_sync_mode = '', updated_at = ? WHERE id = ?`,
		now, item.ID,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to update materialized item: %w", err)
	}
	cleanupDir = false

	item.IsLinked = false
	item.LinkType = ""
	item.SourceLibraryID = ""
	item.SourceLibraryName = ""
	item.SourceItemID = ""
	item.LinkSyncMode = ""
	item.LinkStatus = ""
	item.UpdatedAt = now
	m.populateItemPaths(item, active.Path, port)
	m.mutateCachedItem(item.ID, func(it *Item) {
		it.IsLinked = false
		it.LinkType = ""
		it.SourceLibraryID = ""
		it.SourceLibraryName = ""
		it.SourceItemID = ""
		it.LinkSyncMode = ""
		it.LinkStatus = ""
		it.UpdatedAt = now
		m.populateItemPaths(it, active.Path, port)
	})
	m.notifyItemsUpdated()
	return item, nil
}

func (m *LibraryManager) SetItemLinkSyncMode(id string, mode string) (*Item, error) {
	if mode != LinkSyncModeBidirectional && mode != LinkSyncModeLocal {
		return nil, fmt.Errorf("unsupported link sync mode: %s", mode)
	}
	m.mu.RLock()
	db := m.db
	active := m.activeLib
	m.mu.RUnlock()

	if db == nil || active == nil {
		return nil, errors.New("no active library")
	}

	item, err := m.GetItem(id)
	if err != nil || item == nil {
		return nil, errors.New("item not found")
	}
	if !item.IsLinked {
		return nil, errors.New("item is not a cross-library link")
	}

	now := time.Now().Unix()
	if _, err := db.Exec("UPDATE items SET link_sync_mode = ?, updated_at = ? WHERE id = ?", mode, now, id); err != nil {
		return nil, err
	}
	item.LinkSyncMode = mode
	item.UpdatedAt = now
	m.mutateCachedItem(id, func(it *Item) {
		it.LinkSyncMode = mode
		it.UpdatedAt = now
	})
	m.notifyItemsUpdated()
	return item, nil
}

func (m *LibraryManager) BatchMaterializeLinkedItems(ids []string) (int, error) {
	updated := 0
	var lastErr error
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, err := m.MaterializeLinkedItem(id); err != nil {
			lastErr = err
			continue
		}
		updated++
	}
	if updated == 0 && lastErr != nil {
		return 0, lastErr
	}
	return updated, nil
}

func (m *LibraryManager) BatchSetItemLinkSyncMode(ids []string, mode string) (int, error) {
	if mode != LinkSyncModeBidirectional && mode != LinkSyncModeLocal {
		return 0, fmt.Errorf("unsupported link sync mode: %s", mode)
	}
	updated := 0
	var lastErr error
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, err := m.SetItemLinkSyncMode(id, mode); err != nil {
			lastErr = err
			continue
		}
		updated++
	}
	if updated == 0 && lastErr != nil {
		return 0, lastErr
	}
	return updated, nil
}

func (m *LibraryManager) ScanCrossLibraryLinks() (*CrossLibraryLinkScanResult, error) {
	m.mu.RLock()
	db := m.db
	active := m.activeLib
	port := m.GetAssetServerPort()
	m.mu.RUnlock()

	if db == nil || active == nil {
		return nil, errors.New("no active library")
	}

	rows, err := db.Query(
		`SELECT id FROM items WHERE link_type = ? AND COALESCE(in_trash, 0) = 0 ORDER BY imported_at DESC`,
		LinkTypeLibrary,
	)
	if err != nil {
		return nil, err
	}
	var linkIDs []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil && id != "" {
			linkIDs = append(linkIDs, id)
		}
	}
	rows.Close()

	res := &CrossLibraryLinkScanResult{
		TotalLinks: len(linkIDs),
		Issues:     []CrossLibraryLinkIssue{},
	}

	statusChanged := false
	for _, id := range linkIDs {
		it, err := m.GetItem(id)
		if err != nil || it == nil {
			continue
		}
		prevStatus := it.LinkStatus
		m.populateItemPaths(it, active.Path, port)
		if it.LinkStatus != prevStatus {
			statusChanged = true
			updated := *it
			m.mutateCachedItem(id, func(cached *Item) {
				cached.ItemPath = updated.ItemPath
				cached.FilePath = updated.FilePath
				cached.ShellPath = updated.ShellPath
				cached.FileURL = updated.FileURL
				cached.SourceLibraryName = updated.SourceLibraryName
				cached.LinkStatus = updated.LinkStatus
			})
		}
		if it.LinkStatus == LinkStatusOK {
			res.Healthy++
		} else {
			res.Broken++
			res.Issues = append(res.Issues, CrossLibraryLinkIssue{
				ItemID:            it.ID,
				ItemName:          it.Name,
				SourceLibraryID:   it.SourceLibraryID,
				SourceLibraryName: it.SourceLibraryName,
				SourceItemID:      it.SourceItemID,
				Status:            it.LinkStatus,
			})
		}
	}

	if statusChanged {
		m.notifyItemsUpdated()
	}
	return res, nil
}

func (m *LibraryManager) registerCandidateLibrariesFromDisk(paths []string) []string {
	seen := make(map[string]bool)
	candidates := make([]string, 0, len(paths)+8)
	addPath := func(raw string) {
		c := filepath.Clean(strings.TrimSpace(raw))
		if c == "" || c == "." || seen[c] {
			return
		}
		seen[c] = true
		candidates = append(candidates, c)
	}
	for _, p := range paths {
		addPath(p)
	}
	if m.userData != nil {
		for _, p := range m.userData.GetRecentLibraries() {
			addPath(p)
		}
		for _, entry := range m.userData.GetLibraryRegistry() {
			addPath(entry.Path)
		}
	}
	if pool := m.Pool(); pool != nil {
		for _, info := range pool.ActiveLibraries() {
			if info != nil {
				addPath(info.Path)
			}
		}
	}

	valid := make([]string, 0, len(candidates))
	for _, libPath := range candidates {
		data, err := os.ReadFile(filepath.Join(libPath, libraryManifestName))
		if err != nil {
			continue
		}
		var meta struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		if json.Unmarshal(data, &meta) != nil || strings.TrimSpace(meta.ID) == "" {
			continue
		}
		if m.userData != nil {
			_ = m.userData.RegisterLibrary(meta.ID, meta.Name, libPath)
		}
		valid = append(valid, libPath)
	}
	return valid
}

func (m *LibraryManager) RepairCrossLibraryLinks(itemIDs []string, fallbackLibraryPaths []string) (*CrossLibraryLinkRepairResult, error) {
	m.mu.RLock()
	db := m.db
	active := m.activeLib
	port := m.GetAssetServerPort()
	m.mu.RUnlock()

	if db == nil || active == nil {
		return nil, errors.New("no active library")
	}

	candidatePaths := m.registerCandidateLibrariesFromDisk(fallbackLibraryPaths)

	filterSet := make(map[string]bool, len(itemIDs))
	for _, raw := range itemIDs {
		if id := strings.TrimSpace(raw); id != "" {
			filterSet[id] = true
		}
	}

	scan, err := m.ScanCrossLibraryLinks()
	if err != nil {
		return nil, err
	}

	res := &CrossLibraryLinkRepairResult{
		Issues: []CrossLibraryLinkIssue{},
	}

	activeCleanPath := filepath.Clean(active.Path)
	repairedAny := false

	for _, issue := range scan.Issues {
		if len(filterSet) > 0 && !filterSet[issue.ItemID] {
			continue
		}
		res.Scanned++

		it, getErr := m.GetItem(issue.ItemID)
		if getErr != nil || it == nil {
			res.Unresolved++
			res.Issues = append(res.Issues, issue)
			continue
		}

		m.populateItemPaths(it, active.Path, port)
		if it.LinkStatus == LinkStatusOK {
			now := time.Now().Unix()
			_, _ = db.Exec(`UPDATE items SET source_library_name = ?, updated_at = ? WHERE id = ?`, it.SourceLibraryName, now, it.ID)
			updated := *it
			m.mutateCachedItem(it.ID, func(cached *Item) {
				*cached = updated
			})
			issue.Status = LinkStatusOK
			issue.Repaired = true
			issue.Detail = "library path recovered"
			res.Repaired++
			repairedAny = true
			res.Issues = append(res.Issues, issue)
			continue
		}

		if it.Hex != "" {
			if foundLibID, foundLibName, foundItem, ok := m.findHealthySourceByHex(it.Hex, activeCleanPath, candidatePaths); ok {
				now := time.Now().Unix()
				if _, execErr := db.Exec(
					`UPDATE items SET source_library_id = ?, source_library_name = ?, source_item_id = ?, filename = ?, updated_at = ? WHERE id = ?`,
					foundLibID, foundLibName, foundItem.ID, foundItem.Filename, now, it.ID,
				); execErr == nil {
					it.SourceLibraryID = foundLibID
					it.SourceLibraryName = foundLibName
					it.SourceItemID = foundItem.ID
					it.Filename = foundItem.Filename
					it.UpdatedAt = now
					m.populateItemPaths(it, active.Path, port)
					updated := *it
					m.mutateCachedItem(it.ID, func(cached *Item) {
						*cached = updated
					})
					issue.SourceLibraryID = foundLibID
					issue.SourceLibraryName = foundLibName
					issue.SourceItemID = foundItem.ID
					issue.Status = it.LinkStatus
					issue.Repaired = true
					issue.Detail = "relinked by content hash"
					res.Repaired++
					repairedAny = true
					res.Issues = append(res.Issues, issue)
					continue
				}
			}
		}

		res.Unresolved++
		res.Issues = append(res.Issues, issue)
	}

	if repairedAny {
		m.notifyItemsUpdated()
	}
	return res, nil
}

func (m *LibraryManager) findHealthySourceByHex(hexHash string, excludePath string, candidatePaths []string) (string, string, *Item, bool) {
	hexHash = strings.TrimSpace(hexHash)
	if hexHash == "" {
		return "", "", nil, false
	}
	for _, libPath := range candidatePaths {
		if filepath.Clean(libPath) == excludePath {
			continue
		}
		candMgr, release, err := m.acquireLibraryForCrossOp(libPath)
		if err != nil || candMgr == nil {
			continue
		}
		candLib := candMgr.GetActiveLibrary()
		if candLib == nil {
			release()
			continue
		}
		candMgr.mu.RLock()
		candDB := candMgr.db
		candMgr.mu.RUnlock()
		if candDB == nil {
			release()
			continue
		}
		var matchID string
		qErr := candDB.QueryRow(
			`SELECT id FROM items WHERE hex = ? AND COALESCE(link_type, '') = '' AND COALESCE(in_trash, 0) = 0 LIMIT 1`,
			hexHash,
		).Scan(&matchID)
		if qErr == nil && matchID != "" {
			if matchItem, getErr := candMgr.GetItem(matchID); getErr == nil && matchItem != nil && matchItem.FilePath != "" {
				if _, statErr := os.Stat(matchItem.FilePath); statErr == nil {
					libID, libName := candLib.ID, candLib.Name
					release()
					return libID, libName, matchItem, true
				}
			}
		}
		release()
	}
	return "", "", nil, false
}

func (m *LibraryManager) RemoveBrokenLibraryLinks(itemIDs []string) (int, error) {
	scan, err := m.ScanCrossLibraryLinks()
	if err != nil {
		return 0, err
	}
	filterSet := make(map[string]bool, len(itemIDs))
	for _, raw := range itemIDs {
		if id := strings.TrimSpace(raw); id != "" {
			filterSet[id] = true
		}
	}
	removed := 0
	for _, issue := range scan.Issues {
		if len(filterSet) > 0 && !filterSet[issue.ItemID] {
			continue
		}
		if err := m.DeleteItem(issue.ItemID); err == nil {
			removed++
		}
	}
	return removed, nil
}

func (m *LibraryManager) syncLinkedDetailsToSource(linkedItem *Item, note, cleanURL string, rating int, prompt string, now int64) {
	if linkedItem == nil || !linkedItem.IsLinked || m.effectiveLinkSyncMode(linkedItem) != LinkSyncModeBidirectional {
		return
	}
	srcMgr, release, err := m.acquireSourceLibraryByID(linkedItem.SourceLibraryID)
	if err != nil || srcMgr == nil {
		return
	}
	defer release()
	if srcMgr.applySyncedDetailsToLocal(linkedItem.SourceItemID, note, cleanURL, rating, prompt, now) {
		srcMgr.propagateSourceDetailsChangeExcluding(linkedItem.SourceLibraryID, linkedItem.SourceItemID, m, note, cleanURL, rating, prompt, now)
	}
}

func (m *LibraryManager) syncLinkedTagsToSource(linkedItem *Item, tags []string, now int64) {
	if linkedItem == nil || !linkedItem.IsLinked || m.effectiveLinkSyncMode(linkedItem) != LinkSyncModeBidirectional {
		return
	}
	srcMgr, release, err := m.acquireSourceLibraryByID(linkedItem.SourceLibraryID)
	if err != nil || srcMgr == nil {
		return
	}
	defer release()
	if srcMgr.applySyncedTagsToLocal(linkedItem.SourceItemID, tags, now) {
		srcMgr.propagateSourceTagsChangeExcluding(linkedItem.SourceLibraryID, linkedItem.SourceItemID, m, tags, now)
	}
}

func (m *LibraryManager) renameLinkedItemBidirectional(linkedItem *Item, cleanName string) (*Item, error) {
	srcMgr, release, err := m.acquireSourceLibraryByID(linkedItem.SourceLibraryID)
	if err != nil || srcMgr == nil {
		return nil, fmt.Errorf("source library unavailable for bidirectional rename: %w", err)
	}
	defer release()

	renamedSrc, err := srcMgr.RenameItem(linkedItem.SourceItemID, cleanName)
	if err != nil {
		return nil, err
	}
	m.applySyncedRenameToLinks(linkedItem.SourceLibraryID, linkedItem.SourceItemID, renamedSrc.Name, renamedSrc.Filename, renamedSrc.UpdatedAt)
	return m.GetItem(linkedItem.ID)
}

func (m *LibraryManager) applySyncedDetailsToLocal(itemID, note, cleanURL string, rating int, prompt string, now int64) bool {
	m.mu.RLock()
	db := m.db
	active := m.activeLib
	m.mu.RUnlock()
	if db == nil || active == nil {
		return false
	}

	item, err := m.GetItem(itemID)
	if err != nil || item == nil {
		return false
	}
	if _, err := db.Exec(
		"UPDATE items SET note = ?, url = ?, rating = ?, prompt = ?, updated_at = ? WHERE id = ?",
		note, cleanURL, rating, prompt, now, item.ID,
	); err != nil {
		return false
	}
	if !item.IsLinked {
		metaPath := filepath.Join(item.ItemPath, itemMetadataName)
		if data, readErr := os.ReadFile(metaPath); readErr == nil {
			var meta ItemMetadata
			if json.Unmarshal(data, &meta) == nil {
				meta.Note = note
				meta.URL = cleanURL
				meta.Rating = rating
				meta.Prompt = prompt
				meta.UpdatedAt = now
				if updated, mErr := json.MarshalIndent(meta, "", "  "); mErr == nil {
					_ = os.WriteFile(metaPath, updated, 0644)
				}
			}
		}
	}
	m.mutateCachedItem(item.ID, func(it *Item) {
		it.Note = note
		it.URL = cleanURL
		it.Rating = rating
		it.Prompt = prompt
		it.UpdatedAt = now
	})
	m.notifyItemsUpdated()
	return true
}

func (m *LibraryManager) applySyncedTagsToLocal(itemID string, tags []string, now int64) bool {
	m.mu.RLock()
	db := m.db
	active := m.activeLib
	m.mu.RUnlock()
	if db == nil || active == nil {
		return false
	}

	item, err := m.GetItem(itemID)
	if err != nil || item == nil {
		return false
	}
	cleanTags := make([]string, 0, len(tags))
	for _, t := range tags {
		if trimmed := strings.TrimSpace(t); trimmed != "" {
			cleanTags = append(cleanTags, trimmed)
		}
	}
	tagsStr := strings.Join(cleanTags, ",")
	if _, err := db.Exec("UPDATE items SET tags = ?, updated_at = ? WHERE id = ?", tagsStr, now, item.ID); err != nil {
		return false
	}
	for _, t := range cleanTags {
		_, _ = db.Exec("INSERT OR IGNORE INTO tags (name, created_at, color) VALUES (?, ?, '')", t, now)
	}
	if !item.IsLinked {
		metaPath := filepath.Join(item.ItemPath, itemMetadataName)
		if data, readErr := os.ReadFile(metaPath); readErr == nil {
			var meta ItemMetadata
			if json.Unmarshal(data, &meta) == nil {
				meta.Tags = cleanTags
				meta.UpdatedAt = now
				if updated, mErr := json.MarshalIndent(meta, "", "  "); mErr == nil {
					_ = os.WriteFile(metaPath, updated, 0644)
				}
			}
		}
	}
	m.mutateCachedItem(item.ID, func(it *Item) {
		it.Tags = cleanTags
		it.UpdatedAt = now
	})
	m.notifyItemsUpdated()
	return true
}

func (m *LibraryManager) propagateSourceDetailsChange(sourceLibID, sourceItemID, note, cleanURL string, rating int, prompt string, now int64) {
	m.propagateSourceDetailsChangeExcluding(sourceLibID, sourceItemID, nil, note, cleanURL, rating, prompt, now)
}

func (m *LibraryManager) propagateSourceDetailsChangeExcluding(sourceLibID, sourceItemID string, exclude *LibraryManager, note, cleanURL string, rating int, prompt string, now int64) {
	pool := m.Pool()
	if pool == nil {
		return
	}
	for _, peer := range pool.ActiveManagers() {
		if peer == nil || peer == m || peer == exclude {
			continue
		}
		peer.applySyncedDetailsToLinks(sourceLibID, sourceItemID, note, cleanURL, rating, prompt, now)
	}
}

func (m *LibraryManager) applySyncedDetailsToLinks(sourceLibID, sourceItemID, note, cleanURL string, rating int, prompt string, now int64) {
	m.mu.RLock()
	db := m.db
	m.mu.RUnlock()
	if db == nil {
		return
	}
	rows, err := db.Query(
		`SELECT id, COALESCE(link_sync_mode, '') FROM items WHERE link_type = ? AND source_library_id = ? AND source_item_id = ?`,
		LinkTypeLibrary, sourceLibID, sourceItemID,
	)
	if err != nil {
		return
	}
	type linkTarget struct {
		id   string
		mode string
	}
	var targets []linkTarget
	for rows.Next() {
		var t linkTarget
		if rows.Scan(&t.id, &t.mode) == nil {
			targets = append(targets, t)
		}
	}
	rows.Close()
	if len(targets) == 0 {
		return
	}
	updatedAny := false
	for _, t := range targets {
		if m.effectiveLinkSyncMode(&Item{LinkSyncMode: t.mode}) != LinkSyncModeBidirectional {
			continue
		}
		if _, err := db.Exec(
			"UPDATE items SET note = ?, url = ?, rating = ?, prompt = ?, updated_at = ? WHERE id = ?",
			note, cleanURL, rating, prompt, now, t.id,
		); err == nil {
			m.mutateCachedItem(t.id, func(it *Item) {
				it.Note = note
				it.URL = cleanURL
				it.Rating = rating
				it.Prompt = prompt
				it.UpdatedAt = now
			})
			updatedAny = true
		}
	}
	if updatedAny {
		m.notifyItemsUpdated()
	}
}

func (m *LibraryManager) propagateSourceTagsChange(sourceLibID, sourceItemID string, tags []string, now int64) {
	m.propagateSourceTagsChangeExcluding(sourceLibID, sourceItemID, nil, tags, now)
}

func (m *LibraryManager) propagateSourceTagsChangeExcluding(sourceLibID, sourceItemID string, exclude *LibraryManager, tags []string, now int64) {
	pool := m.Pool()
	if pool == nil {
		return
	}
	for _, peer := range pool.ActiveManagers() {
		if peer == nil || peer == m || peer == exclude {
			continue
		}
		peer.applySyncedTagsToLinks(sourceLibID, sourceItemID, tags, now)
	}
}

func (m *LibraryManager) applySyncedTagsToLinks(sourceLibID, sourceItemID string, tags []string, now int64) {
	m.mu.RLock()
	db := m.db
	m.mu.RUnlock()
	if db == nil {
		return
	}
	rows, err := db.Query(
		`SELECT id, COALESCE(link_sync_mode, '') FROM items WHERE link_type = ? AND source_library_id = ? AND source_item_id = ?`,
		LinkTypeLibrary, sourceLibID, sourceItemID,
	)
	if err != nil {
		return
	}
	type linkTarget struct {
		id   string
		mode string
	}
	var targets []linkTarget
	for rows.Next() {
		var t linkTarget
		if rows.Scan(&t.id, &t.mode) == nil {
			targets = append(targets, t)
		}
	}
	rows.Close()
	if len(targets) == 0 {
		return
	}
	cleanTags := make([]string, 0, len(tags))
	for _, t := range tags {
		if trimmed := strings.TrimSpace(t); trimmed != "" {
			cleanTags = append(cleanTags, trimmed)
		}
	}
	tagsStr := strings.Join(cleanTags, ",")
	updatedAny := false
	for _, t := range targets {
		if m.effectiveLinkSyncMode(&Item{LinkSyncMode: t.mode}) != LinkSyncModeBidirectional {
			continue
		}
		if _, err := db.Exec("UPDATE items SET tags = ?, updated_at = ? WHERE id = ?", tagsStr, now, t.id); err == nil {
			for _, tag := range cleanTags {
				_, _ = db.Exec("INSERT OR IGNORE INTO tags (name, created_at, color) VALUES (?, ?, '')", tag, now)
			}
			m.mutateCachedItem(t.id, func(it *Item) {
				it.Tags = append([]string{}, cleanTags...)
				it.UpdatedAt = now
			})
			updatedAny = true
		}
	}
	if updatedAny {
		m.notifyItemsUpdated()
	}
}

func (m *LibraryManager) propagateSourceRenameChange(sourceLibID, sourceItemID, displayName, newFilename string, now int64) {
	pool := m.Pool()
	if pool == nil {
		return
	}
	for _, peer := range pool.ActiveManagers() {
		if peer == nil || peer == m {
			continue
		}
		peer.applySyncedRenameToLinks(sourceLibID, sourceItemID, displayName, newFilename, now)
	}
}

func (m *LibraryManager) applySyncedRenameToLinks(sourceLibID, sourceItemID, displayName, newFilename string, now int64) {
	m.mu.RLock()
	db := m.db
	active := m.activeLib
	port := m.GetAssetServerPort()
	m.mu.RUnlock()
	if db == nil || active == nil {
		return
	}
	rows, err := db.Query(
		`SELECT id, COALESCE(link_sync_mode, '') FROM items WHERE link_type = ? AND source_library_id = ? AND source_item_id = ?`,
		LinkTypeLibrary, sourceLibID, sourceItemID,
	)
	if err != nil {
		return
	}
	type linkTarget struct {
		id   string
		mode string
	}
	var targets []linkTarget
	for rows.Next() {
		var t linkTarget
		if rows.Scan(&t.id, &t.mode) == nil {
			targets = append(targets, t)
		}
	}
	rows.Close()
	if len(targets) == 0 {
		return
	}
	updatedAny := false
	for _, t := range targets {
		syncName := m.effectiveLinkSyncMode(&Item{LinkSyncMode: t.mode}) == LinkSyncModeBidirectional
		var execErr error
		if syncName {
			_, execErr = db.Exec("UPDATE items SET name = ?, filename = ?, updated_at = ? WHERE id = ?", displayName, newFilename, now, t.id)
		} else {
			_, execErr = db.Exec("UPDATE items SET filename = ?, updated_at = ? WHERE id = ?", newFilename, now, t.id)
		}
		if execErr == nil {
			m.mutateCachedItem(t.id, func(it *Item) {
				if syncName {
					it.Name = displayName
				}
				it.Filename = newFilename
				it.UpdatedAt = now
				m.populateItemPaths(it, active.Path, port)
			})
			updatedAny = true
		}
	}
	if updatedAny {
		m.notifyItemsUpdated()
	}
}

func (m *LibraryManager) propagateSourceItemStatusChange(sourceLibID, sourceItemID, status string) {
	pool := m.Pool()
	if pool == nil {
		return
	}
	for _, peer := range pool.ActiveManagers() {
		if peer == nil || peer == m {
			continue
		}
		peer.refreshLinkedStatusForSource(sourceLibID, sourceItemID, status)
	}
}

func (m *LibraryManager) refreshLinkedStatusForSource(sourceLibID, sourceItemID, status string) {
	m.mu.RLock()
	db := m.db
	m.mu.RUnlock()
	if db == nil {
		return
	}
	rows, err := db.Query(
		`SELECT id FROM items WHERE link_type = ? AND source_library_id = ? AND source_item_id = ?`,
		LinkTypeLibrary, sourceLibID, sourceItemID,
	)
	if err != nil {
		return
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if len(ids) == 0 {
		return
	}
	for _, id := range ids {
		m.mutateCachedItem(id, func(it *Item) {
			it.LinkStatus = status
		})
	}
	m.notifyItemsUpdated()
}

func (m *LibraryManager) propagateSourceItemMoved(oldLibID, oldItemID, newLibID, newLibName, newItemID string) {
	pool := m.Pool()
	if pool == nil {
		return
	}
	for _, peer := range pool.ActiveManagers() {
		if peer == nil {
			continue
		}
		info := peer.GetActiveLibrary()
		if info == nil || info.ID == oldLibID || info.ID == newLibID {
			continue
		}
		peer.repointLinks(oldLibID, oldItemID, newLibID, newLibName, newItemID)
	}
}

func (m *LibraryManager) repointLinks(oldLibID, oldItemID, newLibID, newLibName, newItemID string) {
	m.mu.RLock()
	db := m.db
	active := m.activeLib
	port := m.GetAssetServerPort()
	m.mu.RUnlock()
	if db == nil || active == nil {
		return
	}
	rows, err := db.Query(
		`SELECT id FROM items WHERE link_type = ? AND source_library_id = ? AND source_item_id = ?`,
		LinkTypeLibrary, oldLibID, oldItemID,
	)
	if err != nil {
		return
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if len(ids) == 0 {
		return
	}
	now := time.Now().Unix()
	updatedAny := false
	for _, id := range ids {
		if _, err := db.Exec(
			`UPDATE items SET source_library_id = ?, source_library_name = ?, source_item_id = ?, updated_at = ? WHERE id = ?`,
			newLibID, newLibName, newItemID, now, id,
		); err == nil {
			m.mutateCachedItem(id, func(it *Item) {
				it.SourceLibraryID = newLibID
				it.SourceLibraryName = newLibName
				it.SourceItemID = newItemID
				it.UpdatedAt = now
				m.populateItemPaths(it, active.Path, port)
			})
			updatedAny = true
		}
	}
	if updatedAny {
		m.notifyItemsUpdated()
	}
}

func generateUniqueLinkItemID(db *sql.DB) (string, error) {
	for i := 0; i < 16; i++ {
		id, err := generateRandomItemID()
		if err != nil {
			return "", err
		}
		var exists int
		if qErr := db.QueryRow("SELECT 1 FROM items WHERE id = ? LIMIT 1", id).Scan(&exists); errors.Is(qErr, sql.ErrNoRows) {
			return id, nil
		}
	}
	return "", errors.New("failed to allocate unique linked item ID")
}

func copyFileContents(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer func() {
		_ = out.Close()
	}()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Sync()
}

func copyDirContents(srcDir, dstDir string) error {
	return filepath.WalkDir(srcDir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dstDir, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		return copyFileContents(path, target)
	})
}
