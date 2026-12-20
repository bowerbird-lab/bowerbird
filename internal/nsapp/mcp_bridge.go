package nsapp

import (
	"slices"
	"strings"

	"bowerbird/core"
	"bowerbird/pkg/applogic"
	"bowerbird/pkg/mcpserver"
)

func (h *Host) activeWorkspace() (string, *Workspace) {
	if h == nil {
		return "", nil
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.activeWSKey != "" {
		if ws := h.workspaces[h.activeWSKey]; ws != nil && ws.bound {
			return h.activeWSKey, ws
		}
	}
	if h.mainWS != nil && h.mainWS.bound {
		return "main", h.mainWS
	}
	for k, ws := range h.workspaces {
		if ws != nil && ws.bound {
			return k, ws
		}
	}
	return "", nil
}

func (h *Host) GetWorkspaceContext(includeItems bool) (*mcpserver.WorkspaceContext, error) {
	winKey, ws := h.activeWorkspace()
	if ws == nil {
		return nil, mcpserver.ErrWorkspaceInactive
	}

	var snap *mcpserver.WorkspaceContext
	h.RunOnMain(func() {
		snap = ws.snapshotMCPContext(winKey, includeItems)
	})
	if snap == nil {
		return nil, mcpserver.ErrWorkspaceInactive
	}
	return snap, nil
}

func (h *Host) SetWorkspaceView(update mcpserver.WorkspaceViewUpdate) (*mcpserver.WorkspaceContext, error) {
	winKey, ws := h.activeWorkspace()
	if ws == nil {
		return nil, mcpserver.ErrWorkspaceInactive
	}

	var snap *mcpserver.WorkspaceContext
	h.RunOnMain(func() {
		if update.ClosePreview {
			ws.ClosePreview()
		}
		if update.FolderID != "" {
			ws.Navigate(NavFolder, update.FolderID)
		} else if update.Nav != "" {
			switch strings.ToLower(update.Nav) {
			case NavAll, NavRecent, NavUntagged, NavUncategorized, NavTags, NavTrash:
				ws.Navigate(strings.ToLower(update.Nav), "")
			}
		}
		if update.SearchQuery != nil {
			ws.SetSearch(*update.SearchQuery)
		}
		if update.ClearSelection {
			ws.ClearSelection()
		} else if len(update.SelectItemIDs) > 0 {
			ws.SetSelection(update.SelectItemIDs)
		}
		if update.OpenPreviewItemID != "" {
			ws.OpenPreview(update.OpenPreviewItemID)
		}
		snap = ws.snapshotMCPContext(winKey, len(update.SelectItemIDs) > 0)
	})
	if snap == nil {
		return nil, mcpserver.ErrWorkspaceInactive
	}
	return snap, nil
}

func (w *Workspace) snapshotMCPContext(winKey string, includeItems bool) *mcpserver.WorkspaceContext {
	if w == nil || !w.bound {
		return nil
	}

	var libInfo *mcpserver.LibraryInfo
	if lib := w.library.Get(); lib != nil {
		libInfo = &mcpserver.LibraryInfo{
			ID:        lib.ID,
			Name:      lib.Name,
			Path:      lib.Path,
			Icon:      lib.Icon,
			ItemCount: lib.ItemCount,
			IsActive:  true,
		}
	}

	folderID := w.folderID.Get()
	folderName := ""
	if folderID != "" {
		folderName = findFolderNameByID(w.folders.Get(), folderID)
	}

	selectedIDs := slices.Clone(w.selectedIDs.Get())
	if selectedIDs == nil {
		selectedIDs = []string{}
	}

	activeItemID := ""
	if active := w.activeItem.Get(); active != nil {
		activeItemID = active.ID
	}

	previewOpen := w.previewOpen.Get()
	previewItemID := ""
	previewVariantID := ""
	if previewOpen {
		if w.previewVariantID != nil {
			previewVariantID = w.previewVariantID.Get()
		}
		items := w.items.Get()
		idx := w.previewIndex.Get()
		if idx >= 0 && idx < len(items) {
			previewItemID = items[idx].ID
		} else if activeItemID != "" {
			previewItemID = activeItemID
		}
	}

	var filtersSnap *mcpserver.WorkspaceFilters
	f := w.filters.Get()
	if hasActiveFilters(f) {
		filtersSnap = &mcpserver.WorkspaceFilters{
			Types:        slices.Clone(f.Types),
			Folders:      slices.Clone(f.Folders),
			Colors:       slices.Clone(f.Colors),
			Orientations: slices.Clone(f.Orientations),
			Sizes:        slices.Clone(f.Sizes),
			Ratings:      slices.Clone(f.Ratings),
			Has:          slices.Clone(f.Has),
			No:           slices.Clone(f.No),
			Unrated:      f.Unrated,
		}
	}

	ctxSnap := &mcpserver.WorkspaceContext{
		WindowKey:        winKey,
		Library:          libInfo,
		Nav:              w.nav.Get(),
		FolderID:         folderID,
		FolderName:       folderName,
		SearchQuery:      w.searchQuery.Get(),
		EffectiveQuery:   w.BuildQuery(),
		Filters:          filtersSnap,
		SortOrder:        w.sortOrder.Get(),
		TotalVisible:     w.totalCount.Get(),
		PreviewOpen:      previewOpen,
		PreviewItemID:    previewItemID,
		PreviewVariantID: previewVariantID,
		SelectedIDs:      selectedIDs,
		ActiveItemID:     activeItemID,
	}

	if includeItems && len(selectedIDs) > 0 {
		items := w.items.Get()
		byID := make(map[string]core.Item, len(items))
		for _, it := range items {
			byID[it.ID] = it
		}
		summaries := make([]mcpserver.ItemSummary, 0, len(selectedIDs))
		for _, id := range selectedIDs {
			if w.svc != nil {
				if it, err := w.svc.GetItem(id); err == nil && it != nil {
					summaries = append(summaries, core.ToMCPItemSummary(*it))
					continue
				}
			}
			if it, ok := byID[id]; ok {
				summaries = append(summaries, core.ToMCPItemSummary(it))
			}
		}
		ctxSnap.SelectedItems = summaries
	}

	return ctxSnap
}

func hasActiveFilters(f applogic.Filters) bool {
	return len(f.Types) > 0 ||
		len(f.Folders) > 0 ||
		len(f.Colors) > 0 ||
		len(f.Orientations) > 0 ||
		len(f.Sizes) > 0 ||
		len(f.Ratings) > 0 ||
		len(f.Has) > 0 ||
		len(f.No) > 0 ||
		f.Unrated
}

func findFolderNameByID(folders []core.Folder, id string) string {
	for _, f := range folders {
		if f.ID == id {
			return f.Name
		}
		if len(f.Children) > 0 {
			if name := findFolderNameByID(f.Children, id); name != "" {
				return name
			}
		}
	}
	return ""
}
