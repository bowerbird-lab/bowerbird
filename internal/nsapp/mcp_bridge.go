package nsapp

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"bowerbird/core"
	"bowerbird/pkg/applogic"
	"bowerbird/pkg/mcpserver"
)

func (h *Host) MainWindowCount() int {
	if h == nil {
		return 0
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	count := 0
	for _, ws := range h.workspaces {
		if ws != nil && ws.bound {
			count++
		}
	}
	return count
}

func (h *Host) workspaceByKey(windowKey string) (string, *Workspace) {
	if h == nil {
		return "", nil
	}
	key := strings.TrimSpace(windowKey)
	if key == "" {
		return h.activeWorkspace()
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	if ws := h.workspaces[key]; ws != nil && ws.bound {
		return key, ws
	}
	return "", nil
}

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

func (h *Host) ListWindows() ([]mcpserver.WindowInfo, error) {
	if h == nil {
		return []mcpserver.WindowInfo{}, nil
	}
	activeKey, _ := h.activeWorkspace()

	type wsEntry struct {
		key     string
		ws      *Workspace
		visible bool
	}

	h.mu.RLock()
	entries := make([]wsEntry, 0, len(h.workspaces))
	for k, ws := range h.workspaces {
		if ws == nil || !ws.bound {
			continue
		}
		visible := true
		if win := h.keyedWins[k]; win != nil {
			visible = !win.Closed() && win.Visible()
		}
		entries = append(entries, wsEntry{
			key:     k,
			ws:      ws,
			visible: visible,
		})
	}
	h.mu.RUnlock()

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].key == "main" {
			return true
		}
		if entries[j].key == "main" {
			return false
		}
		return entries[i].key < entries[j].key
	})

	if len(entries) == 0 {
		return []mcpserver.WindowInfo{}, nil
	}

	out := make([]mcpserver.WindowInfo, 0, len(entries))
	h.RunOnMain(func() {
		for _, e := range entries {
			snap := e.ws.snapshotMCPContext(e.key, false)
			if snap == nil {
				continue
			}
			title := "Bowerbird"
			if snap.Library != nil && strings.TrimSpace(snap.Library.Name) != "" {
				title = snap.Library.Name + " — Bowerbird"
			}
			out = append(out, mcpserver.WindowInfo{
				WindowKey:     e.key,
				Title:         title,
				Focused:       e.key == activeKey,
				Visible:       e.visible,
				Library:       snap.Library,
				Nav:           snap.Nav,
				FolderID:      snap.FolderID,
				FolderName:    snap.FolderName,
				SearchQuery:   snap.SearchQuery,
				TotalVisible:  snap.TotalVisible,
				SelectedCount: len(snap.SelectedIDs),
				SelectedIDs:   snap.SelectedIDs,
				PreviewOpen:   snap.PreviewOpen,
				PreviewItemID: snap.PreviewItemID,
			})
		}
	})
	return out, nil
}

func (h *Host) GetWorkspaceContext(includeItems bool) (*mcpserver.WorkspaceContext, error) {
	return h.GetWindowContext("", includeItems)
}

func (h *Host) GetWindowContext(windowKey string, includeItems bool) (*mcpserver.WorkspaceContext, error) {
	var (
		winKey string
		ws     *Workspace
	)
	if strings.TrimSpace(windowKey) != "" {
		winKey, ws = h.workspaceByKey(windowKey)
		if ws == nil {
			return nil, fmt.Errorf("%w: %s", mcpserver.ErrWindowNotFound, strings.TrimSpace(windowKey))
		}
	} else {
		winKey, ws = h.activeWorkspace()
		if ws == nil {
			return nil, mcpserver.ErrWorkspaceInactive
		}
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
	var (
		winKey string
		ws     *Workspace
	)
	if strings.TrimSpace(update.WindowKey) != "" {
		winKey, ws = h.workspaceByKey(update.WindowKey)
		if ws == nil {
			return nil, fmt.Errorf("%w: %s", mcpserver.ErrWindowNotFound, strings.TrimSpace(update.WindowKey))
		}
	} else {
		winKey, ws = h.activeWorkspace()
		if ws == nil {
			return nil, mcpserver.ErrWorkspaceInactive
		}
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
	libID := ""
	if lib := w.library.Get(); lib != nil {
		libID = lib.ID
		libInfo = &mcpserver.LibraryInfo{
			ID:         lib.ID,
			Name:       lib.Name,
			Path:       lib.Path,
			Icon:       lib.Icon,
			ItemCount:  lib.ItemCount,
			IsActive:   true,
			WindowKeys: []string{winKey},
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
					summaries = append(summaries, core.ToMCPItemSummaryWithLibrary(*it, libID))
					continue
				}
			}
			if it, ok := byID[id]; ok {
				summaries = append(summaries, core.ToMCPItemSummaryWithLibrary(it, libID))
			}
		}
		ctxSnap.SelectedItems = summaries
	}

	if w.nav.Get() == NavCanvases {
		ctxSnap.CanvasState = w.snapshotCanvasMCPState(winKey)
	}

	return ctxSnap
}

func (w *Workspace) snapshotCanvasMCPState(winKey string) *mcpserver.CanvasState {
	if w == nil || !w.bound || w.activeCanvas == nil {
		return nil
	}
	c := w.activeCanvas.Get()
	if c == nil {
		return nil
	}
	libID := ""
	if lib := w.library.Get(); lib != nil {
		libID = lib.ID
	}
	var selIDs []string
	if w.canvasSelectedNodeIDs != nil {
		selIDs = slices.Clone(w.canvasSelectedNodeIDs.Get())
	}
	if selIDs == nil {
		selIDs = []string{}
	}
	selSet := make(map[string]bool, len(selIDs))
	for _, id := range selIDs {
		selSet[id] = true
	}
	cam := c.Data.Camera
	nodesData := c.Data.Nodes
	groupsData := c.Data.Groups
	edgesData := c.Data.Edges
	strokesData := c.Data.Strokes
	selectedEdgeID := ""
	var viewport *mcpserver.CanvasViewport
	if eng := w.activeCanvasEngine; eng != nil {
		cam = eng.Camera()
		if engNodes := eng.Nodes(); len(engNodes) > 0 || len(nodesData) == 0 {
			nodesData = engNodes
		}
		if engGroups := eng.Groups(); len(engGroups) > 0 {
			groupsData = engGroups
		}
		if engEdges := eng.Edges(); len(engEdges) > 0 || len(edgesData) == 0 {
			edgesData = engEdges
		}
		if engStrokes := eng.Strokes(); len(engStrokes) > 0 || len(strokesData) == 0 {
			strokesData = engStrokes
		}
		_, selectedEdgeID = eng.SelectionState()
		vw, vh := eng.ViewportSize()
		if vw > 0 && vh > 0 {
			z := cam.Zoom
			if z <= 0 {
				z = 1
			}
			dark := w.scope != nil && w.scope.Dark()
			viewport = &mcpserver.CanvasViewport{
				X:              cam.X,
				Y:              cam.Y,
				Width:          vw / z,
				Height:         vh / z,
				ViewportWidth:  int(math.Round(vw)),
				ViewportHeight: int(math.Round(vh)),
				Zoom:           z,
				Dark:           dark,
			}
		}
	}

	strokesByNode := make(map[string][]mcpserver.CanvasStroke)
	worldStrokes := make([]mcpserver.CanvasStroke, 0)
	for _, st := range strokesData {
		pts := make([]mcpserver.CanvasStrokePoint, len(st.Points))
		for i, p := range st.Points {
			pts[i] = mcpserver.CanvasStrokePoint{X: p.X, Y: p.Y, P: p.P}
		}
		ms := mcpserver.CanvasStroke{
			ID:           st.ID,
			Tool:         st.Tool,
			Color:        st.Color,
			Width:        st.Width,
			Opacity:      st.Opacity,
			TargetItemID: st.TargetItemID,
			Text:         st.Text,
			Index:        st.Index,
			Points:       pts,
			CreatedAt:    st.CreatedAt,
		}
		if st.TargetItemID == "" {
			worldStrokes = append(worldStrokes, ms)
		} else {
			strokesByNode[st.TargetItemID] = append(strokesByNode[st.TargetItemID], ms)
		}
	}
	incomingByNode := make(map[string][]string)
	outgoingByNode := make(map[string][]string)
	edges := make([]mcpserver.CanvasEdgeInfo, 0, len(edgesData))
	for _, e := range edgesData {
		edges = append(edges, mcpserver.CanvasEdgeInfo{
			ID:         e.ID,
			FromNodeID: e.FromNodeID,
			ToNodeID:   e.ToNodeID,
			Label:      e.Label,
			CreatedAt:  e.CreatedAt,
		})
		outgoingByNode[e.FromNodeID] = append(outgoingByNode[e.FromNodeID], e.ToNodeID)
		incomingByNode[e.ToNodeID] = append(incomingByNode[e.ToNodeID], e.FromNodeID)
	}
	groups := make([]mcpserver.CanvasGroupInfo, 0, len(groupsData))
	for _, g := range groupsData {
		groups = append(groups, mcpserver.CanvasGroupInfo{
			ID:        g.ID,
			Label:     g.Label,
			Color:     g.Color,
			CreatedAt: g.CreatedAt,
		})
	}
	nodes := make([]mcpserver.CanvasNodeInfo, 0, len(nodesData))
	selNodes := make([]mcpserver.CanvasNodeInfo, 0)
	for _, n := range nodesData {
		info := mcpserver.CanvasNodeInfo{
			ID:              n.ID,
			Kind:            n.Kind,
			MediaType:       n.MediaType,
			Label:           n.Label,
			Text:            n.Text,
			ItemID:          n.ItemID,
			X:               n.X,
			Y:               n.Y,
			W:               n.W,
			H:               n.H,
			ZOrder:          n.ZOrder,
			Prompt:          n.Prompt,
			Model:           n.Model,
			Status:          n.Status,
			Strokes:         strokesByNode[n.ID],
			StrokeCount:     len(strokesByNode[n.ID]),
			HasStrokes:      len(strokesByNode[n.ID]) > 0,
			IncomingNodeIDs: incomingByNode[n.ID],
			OutgoingNodeIDs: outgoingByNode[n.ID],
		}
		if n.ItemID != "" && libID != "" {
			info.QualifiedID = mcpserver.FormatQualifiedID(libID, n.ItemID)
		}
		if n.ItemID != "" {
			if it, ok := w.CanvasItemByID(n.ItemID); ok {
				if info.MediaType == "" {
					info.MediaType = core.DetectCanvasMediaType(&it)
				}
				if info.Label == "" {
					info.Label = it.Name
				}
				sum := core.ToMCPItemSummaryWithLibrary(it, libID)
				info.Item = &sum
				info.VariantCount = len(it.Variants)
				info.VariantOf = it.VariantOf
				info.FilePath = it.FilePath
			}
		}
		nodes = append(nodes, info)
		if selSet[n.ID] {
			selNodes = append(selNodes, info)
		}
	}
	return &mcpserver.CanvasState{
		WindowKey:       winKey,
		LibraryID:       libID,
		CanvasID:        c.ID,
		CanvasName:      c.Name,
		Camera:          mcpserver.CanvasCamera{X: cam.X, Y: cam.Y, Zoom: cam.Zoom},
		Viewport:        viewport,
		NodeCount:       len(nodesData),
		EdgeCount:       len(edgesData),
		StrokeCount:     len(strokesData),
		SelectedEdgeID:  selectedEdgeID,
		SelectedNodeIDs: selIDs,
		SelectedNodes:   selNodes,
		Nodes:           nodes,
		Groups:          groups,
		Edges:           edges,
		WorldStrokes:    worldStrokes,
		Chains:          core.ComputeCanvasChains(nodesData, edgesData),
	}
}

func (h *Host) GetCanvasState(windowKey string) (*mcpserver.CanvasState, error) {
	var (
		winKey string
		ws     *Workspace
	)
	if strings.TrimSpace(windowKey) != "" {
		winKey, ws = h.workspaceByKey(windowKey)
		if ws == nil {
			return nil, fmt.Errorf("%w: %s", mcpserver.ErrWindowNotFound, strings.TrimSpace(windowKey))
		}
	} else {
		winKey, ws = h.activeWorkspace()
		if ws == nil {
			return nil, mcpserver.ErrWorkspaceInactive
		}
	}
	var st *mcpserver.CanvasState
	h.RunOnMain(func() {
		st = ws.snapshotCanvasMCPState(winKey)
	})
	return st, nil
}

func (h *Host) RefreshActiveCanvas(canvasID string) {
	if h == nil {
		return
	}
	h.Post(func() {
		h.mu.RLock()
		list := make([]*Workspace, 0, len(h.workspaces))
		for _, ws := range h.workspaces {
			if ws != nil && ws.bound {
				list = append(list, ws)
			}
		}
		h.mu.RUnlock()
		for _, ws := range list {
			ws.RefreshCanvases()
			if canvasID != "" && ws.canvasID != nil && ws.canvasID.Get() == canvasID {
				ws.OpenCanvas(canvasID)
			}
		}
	})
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
