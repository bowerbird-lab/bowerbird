package core

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"bowerbird/pkg/canvas"
	"bowerbird/pkg/mcpserver"
)

func toMCPCanvasSummary(s CanvasSummary) mcpserver.CanvasSummary {
	return mcpserver.CanvasSummary{
		ID:          s.ID,
		Name:        s.Name,
		SortOrder:   s.SortOrder,
		ItemCount:   s.ItemCount,
		StrokeCount: s.StrokeCount,
		CreatedAt:   s.CreatedAt,
		UpdatedAt:   s.UpdatedAt,
	}
}

func (s *Service) RenderCanvasHeadless(ctx context.Context, params mcpserver.RenderCanvasParams) (*mcpserver.RenderCanvasResult, error) {
	if s == nil || s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return newMCPBackend(s.mgr).RenderCanvas(ctx, params)
}

func toMCPCanvasState(mgr *LibraryManager, libID string, c *Canvas, selectedNodeIDs []string) *mcpserver.CanvasState {
	if c == nil {
		return nil
	}
	selSet := make(map[string]bool, len(selectedNodeIDs))
	for _, id := range selectedNodeIDs {
		selSet[id] = true
	}
	strokesByNode := make(map[string][]mcpserver.CanvasStroke)
	worldStrokes := make([]mcpserver.CanvasStroke, 0)
	for _, st := range c.Data.Strokes {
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
	groups := make([]mcpserver.CanvasGroupInfo, 0, len(c.Data.Groups))
	for _, g := range c.Data.Groups {
		groups = append(groups, mcpserver.CanvasGroupInfo{
			ID:        g.ID,
			Label:     g.Label,
			Color:     g.Color,
			CreatedAt: g.CreatedAt,
		})
	}
	incomingByNode := make(map[string][]string)
	outgoingByNode := make(map[string][]string)
	edges := make([]mcpserver.CanvasEdgeInfo, 0, len(c.Data.Edges))
	for _, e := range c.Data.Edges {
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
	nodes := make([]mcpserver.CanvasNodeInfo, 0, len(c.Data.Nodes))
	selNodes := make([]mcpserver.CanvasNodeInfo, 0)
	for _, n := range c.Data.Nodes {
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
		if n.ItemID != "" && mgr != nil {
			if it, err := mgr.GetItem(n.ItemID); err == nil && it != nil {
				sum := toMCPItemSummaryWithLib(*it, libID)
				info.Item = &sum
				info.VariantCount = len(it.Variants)
				info.VariantOf = it.VariantOf
				info.FilePath = it.FilePath
				if info.MediaType == "" {
					info.MediaType = DetectCanvasMediaType(it)
				}
				if info.Label == "" {
					info.Label = it.Name
				}
			}
		}
		nodes = append(nodes, info)
		if selSet[n.ID] {
			selNodes = append(selNodes, info)
		}
	}
	cleanSel := make([]string, 0, len(selectedNodeIDs))
	for _, id := range selectedNodeIDs {
		if id != "" {
			cleanSel = append(cleanSel, id)
		}
	}
	var worldBounds *mcpserver.CanvasBounds
	if b := computeCanvasDataBounds(c.Data); !b.Empty() {
		worldBounds = &mcpserver.CanvasBounds{
			X:      b.X,
			Y:      b.Y,
			Width:  b.W,
			Height: b.H,
			MinX:   b.X,
			MinY:   b.Y,
			MaxX:   b.MaxX(),
			MaxY:   b.MaxY(),
		}
	}
	return &mcpserver.CanvasState{
		LibraryID:       libID,
		CanvasID:        c.ID,
		CanvasName:      c.Name,
		Camera:          mcpserver.CanvasCamera{X: c.Data.Camera.X, Y: c.Data.Camera.Y, Zoom: c.Data.Camera.Zoom},
		WorldBounds:     worldBounds,
		NodeCount:       len(c.Data.Nodes),
		EdgeCount:       len(c.Data.Edges),
		StrokeCount:     len(c.Data.Strokes),
		SelectedNodeIDs: cleanSel,
		SelectedNodes:   selNodes,
		Nodes:           nodes,
		Groups:          groups,
		Edges:           edges,
		WorldStrokes:    worldStrokes,
		Chains:          ComputeCanvasChains(c.Data.Nodes, c.Data.Edges),
	}
}

func (b *mcpBackend) ListCanvases(_ context.Context, library string) ([]mcpserver.CanvasSummary, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()
	list, err := mgr.ListCanvases()
	if err != nil {
		return nil, err
	}
	out := make([]mcpserver.CanvasSummary, len(list))
	for i, s := range list {
		out[i] = toMCPCanvasSummary(s)
	}
	return out, nil
}

func (b *mcpBackend) CreateCanvas(_ context.Context, library string, name string, itemIDs []string) (*mcpserver.CanvasState, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()
	cleanIDs := make([]string, 0, len(itemIDs))
	for _, raw := range itemIDs {
		_, id := mcpserver.ParseItemRef(raw)
		if id != "" {
			cleanIDs = append(cleanIDs, id)
		}
	}
	c, err := mgr.CreateCanvas(name, cleanIDs...)
	if err != nil {
		return nil, err
	}
	libID := ""
	if lib := mgr.GetActiveLibrary(); lib != nil {
		libID = lib.ID
	}
	if br := b.WorkspaceBridge(); br != nil {
		br.RefreshActiveCanvas(c.ID)
	}
	return toMCPCanvasState(mgr, libID, c, nil), nil
}

func (b *mcpBackend) GetCanvas(_ context.Context, library string, canvasID string) (*mcpserver.CanvasState, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()
	var selected []string
	if strings.TrimSpace(canvasID) == "" {
		if br := b.WorkspaceBridge(); br != nil {
			if st, err := br.GetCanvasState(""); err == nil && st != nil && st.CanvasID != "" {
				canvasID = st.CanvasID
				selected = st.SelectedNodeIDs
			}
		}
	} else if br := b.WorkspaceBridge(); br != nil {
		if st, err := br.GetCanvasState(""); err == nil && st != nil && st.CanvasID == strings.TrimSpace(canvasID) {
			selected = st.SelectedNodeIDs
		}
	}
	if strings.TrimSpace(canvasID) == "" {
		return nil, errors.New("canvas_id is required (no canvas is currently open in the workspace)")
	}
	c, err := mgr.GetCanvas(canvasID)
	if err != nil {
		return nil, err
	}
	libID := ""
	if lib := mgr.GetActiveLibrary(); lib != nil {
		libID = lib.ID
	}
	return toMCPCanvasState(mgr, libID, c, selected), nil
}

func (b *mcpBackend) AddItemsToCanvas(_ context.Context, library string, canvasID string, itemIDs []string) (*mcpserver.CanvasAddResult, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()
	if strings.TrimSpace(canvasID) == "" {
		if br := b.WorkspaceBridge(); br != nil {
			if st, err := br.GetCanvasState(""); err == nil && st != nil && st.CanvasID != "" {
				canvasID = st.CanvasID
			}
		}
	}
	if strings.TrimSpace(canvasID) == "" {
		return nil, errors.New("canvas_id is required (no canvas is currently open in the workspace)")
	}
	cleanIDs := make([]string, 0, len(itemIDs))
	for _, raw := range itemIDs {
		_, id := mcpserver.ParseItemRef(raw)
		if id != "" {
			cleanIDs = append(cleanIDs, id)
		}
	}
	c, err := mgr.AddItemsToCanvas(canvasID, cleanIDs)
	if err != nil {
		return nil, err
	}
	libID := ""
	if lib := mgr.GetActiveLibrary(); lib != nil {
		libID = lib.ID
	}
	added := make([]mcpserver.ItemDetail, 0, len(cleanIDs))
	for _, id := range cleanIDs {
		if it, getErr := mgr.GetItem(id); getErr == nil && it != nil {
			added = append(added, toMCPItemDetailWithLib(*it, libID))
		}
	}
	if br := b.WorkspaceBridge(); br != nil {
		br.RefreshActiveCanvas(c.ID)
	}
	return &mcpserver.CanvasAddResult{
		Canvas:     toMCPCanvasState(mgr, libID, c, nil),
		AddedItems: added,
	}, nil
}

func (b *mcpBackend) ImportItemToCanvas(ctx context.Context, params mcpserver.CanvasImportParams) (*mcpserver.CanvasAddResult, error) {
	detail, err := b.ImportItem(ctx, mcpserver.ImportItemParams{
		Library:   params.Library,
		FilePath:  params.FilePath,
		URL:       params.URL,
		Base64:    params.Base64,
		Filename:  params.Filename,
		Name:      params.Name,
		Note:      params.Note,
		Prompt:    params.Prompt,
		Tags:      params.Tags,
		FolderIDs: params.FolderIDs,
	})
	if err != nil {
		return nil, err
	}
	mgr, release, err := b.resolveManager(params.Library)
	if err != nil {
		return nil, err
	}
	defer release()

	canvasID := strings.TrimSpace(params.CanvasID)
	if canvasID == "" {
		if br := b.WorkspaceBridge(); br != nil {
			if st, err := br.GetCanvasState(""); err == nil && st != nil && st.CanvasID != "" {
				canvasID = st.CanvasID
			}
		}
	}
	if canvasID == "" {
		c, createErr := mgr.CreateCanvas(params.Name, detail.ID)
		if createErr != nil {
			return nil, createErr
		}
		canvasID = c.ID
	} else {
		c, getErr := mgr.GetCanvas(canvasID)
		if getErr != nil {
			return nil, getErr
		}
		if params.X != nil && params.Y != nil {
			w, h := mgr.defaultCanvasNodeDims(detail.ID)
			maxZ := 0
			for _, n := range c.Data.Nodes {
				if n.ZOrder > maxZ {
					maxZ = n.ZOrder
				}
			}
			c.Data.Nodes = append(c.Data.Nodes, CanvasNode{
				ID:        newCanvasID("cn"),
				Kind:      CanvasNodeKindItem,
				ItemID:    detail.ID,
				X:         *params.X,
				Y:         *params.Y,
				W:         w,
				H:         h,
				ZOrder:    maxZ + 1,
				Prompt:    params.Prompt,
				Status:    CanvasNodeStatusDone,
				CreatedAt: time.Now().UnixMilli(),
			})
			if saveErr := mgr.SaveCanvasData(canvasID, c.Data); saveErr != nil {
				return nil, saveErr
			}
		} else if params.PlaceRight != "" {
			w, h := mgr.defaultCanvasNodeDims(detail.ID)
			placed := false
			maxZ := 0
			for _, n := range c.Data.Nodes {
				if n.ZOrder > maxZ {
					maxZ = n.ZOrder
				}
			}
			for _, n := range c.Data.Nodes {
				if n.ID == params.PlaceRight || n.ItemID == params.PlaceRight {
					c.Data.Nodes = append(c.Data.Nodes, CanvasNode{
						ID:        newCanvasID("cn"),
						Kind:      CanvasNodeKindItem,
						ItemID:    detail.ID,
						X:         math.Round(n.X + n.W + 32),
						Y:         math.Round(n.Y),
						W:         w,
						H:         h,
						ZOrder:    maxZ + 1,
						Prompt:    params.Prompt,
						Status:    CanvasNodeStatusDone,
						CreatedAt: time.Now().UnixMilli(),
					})
					placed = true
					break
				}
			}
			if !placed {
				placeItemsOnCanvas(&c.Data, mgr.defaultCanvasNodeDims, []string{detail.ID})
			}
			if saveErr := mgr.SaveCanvasData(canvasID, c.Data); saveErr != nil {
				return nil, saveErr
			}
		} else {
			if _, addErr := mgr.AddItemsToCanvas(canvasID, []string{detail.ID}); addErr != nil {
				return nil, addErr
			}
		}
	}

	c, err := mgr.GetCanvas(canvasID)
	if err != nil {
		return nil, err
	}
	libID := ""
	if lib := mgr.GetActiveLibrary(); lib != nil {
		libID = lib.ID
	}
	if br := b.WorkspaceBridge(); br != nil {
		br.RefreshActiveCanvas(c.ID)
	}
	return &mcpserver.CanvasAddResult{
		Canvas:     toMCPCanvasState(mgr, libID, c, nil),
		AddedItems: []mcpserver.ItemDetail{*detail},
	}, nil
}

func (b *mcpBackend) CreateCanvasItemVersion(ctx context.Context, params mcpserver.CanvasVersionParams) (*mcpserver.CanvasVersionResult, error) {
	mgr, release, err := b.resolveManager(params.Library)
	if err != nil {
		return nil, err
	}
	defer release()

	canvasID := strings.TrimSpace(params.CanvasID)
	targetID := strings.TrimSpace(params.TargetID)
	var selectedNodeID string
	if br := b.WorkspaceBridge(); br != nil {
		if st, stErr := br.GetCanvasState(""); stErr == nil && st != nil {
			if canvasID == "" {
				canvasID = st.CanvasID
			}
			if targetID == "" && len(st.SelectedNodes) > 0 {
				selectedNodeID = st.SelectedNodes[0].ID
				targetID = st.SelectedNodes[0].ItemID
			}
		}
	}
	if targetID == "" {
		return nil, errors.New("target_item_id is required (or select an item on the active canvas)")
	}
	_, targetID = mcpserver.ParseItemRef(targetID)
	primaryItem, err := mgr.GetItem(targetID)
	if err != nil || primaryItem == nil {
		return nil, mcpserver.ErrItemNotFound
	}
	groupRootID := primaryItem.ID
	if primaryItem.VariantOf != "" {
		groupRootID = primaryItem.VariantOf
	}

	var newDetail *mcpserver.ItemDetail
	if strings.TrimSpace(params.NewItemID) != "" {
		_, nid := mcpserver.ParseItemRef(params.NewItemID)
		it, getErr := mgr.GetItem(nid)
		if getErr != nil || it == nil {
			return nil, mcpserver.ErrItemNotFound
		}
		libID := ""
		if lib := mgr.GetActiveLibrary(); lib != nil {
			libID = lib.ID
		}
		d := toMCPItemDetailWithLib(*it, libID)
		newDetail = &d
	} else {
		newDetail, err = b.ImportItem(ctx, mcpserver.ImportItemParams{
			Library:   params.Library,
			FilePath:  params.FilePath,
			URL:       params.URL,
			Base64:    params.Base64,
			Filename:  params.Filename,
			Name:      params.Name,
			Note:      params.Note,
			Prompt:    params.Prompt,
			Tags:      params.Tags,
			FolderIDs: params.FolderIDs,
		})
		if err != nil {
			return nil, err
		}
	}

	linked, err := b.LinkVariants(ctx, params.Library, groupRootID, []string{newDetail.ID})
	if err != nil {
		return nil, err
	}
	group, _ := b.GetVariantGroup(ctx, params.Library, groupRootID)

	var canvasState *mcpserver.CanvasState
	if params.AddToCanvas && canvasID != "" {
		placeNear := strings.TrimSpace(params.PlaceNearID)
		if placeNear == "" {
			placeNear = selectedNodeID
		}
		if placeNear == "" {
			placeNear = primaryItem.ID
		}
		if c, getErr := mgr.GetCanvas(canvasID); getErr == nil && c != nil {
			w, h := mgr.defaultCanvasNodeDims(newDetail.ID)
			maxZ := 0
			for _, n := range c.Data.Nodes {
				if n.ZOrder > maxZ {
					maxZ = n.ZOrder
				}
			}
			placed := false
			for _, n := range c.Data.Nodes {
				if n.ID == placeNear || n.ItemID == placeNear {
					c.Data.Nodes = append(c.Data.Nodes, CanvasNode{
						ID:        newCanvasID("cn"),
						Kind:      CanvasNodeKindItem,
						ItemID:    newDetail.ID,
						X:         math.Round(n.X + n.W + 32),
						Y:         math.Round(n.Y),
						W:         w,
						H:         h,
						ZOrder:    maxZ + 1,
						Prompt:    params.Prompt,
						Status:    CanvasNodeStatusDone,
						CreatedAt: time.Now().UnixMilli(),
					})
					placed = true
					break
				}
			}
			if !placed {
				placeItemsOnCanvas(&c.Data, mgr.defaultCanvasNodeDims, []string{newDetail.ID})
			}
			if saveErr := mgr.SaveCanvasData(canvasID, c.Data); saveErr == nil {
				libID := ""
				if lib := mgr.GetActiveLibrary(); lib != nil {
					libID = lib.ID
				}
				canvasState = toMCPCanvasState(mgr, libID, c, nil)
				if br := b.WorkspaceBridge(); br != nil {
					br.RefreshActiveCanvas(c.ID)
				}
			}
		}
	}

	return &mcpserver.CanvasVersionResult{
		PrimaryItem:  linked,
		NewItem:      newDetail,
		VariantGroup: group,
		Canvas:       canvasState,
	}, nil
}

func (b *mcpBackend) GetAnnotatedNodeImage(_ context.Context, library string, canvasID string, nodeID string) (*mcpserver.ItemImage, error) {
	mgr, release, err := b.resolveManager(library)
	if err != nil {
		return nil, err
	}
	defer release()
	if strings.TrimSpace(canvasID) == "" || strings.TrimSpace(nodeID) == "" {
		if br := b.WorkspaceBridge(); br != nil {
			if st, err := br.GetCanvasState(""); err == nil && st != nil {
				if canvasID == "" {
					canvasID = st.CanvasID
				}
				if nodeID == "" && len(st.SelectedNodeIDs) > 0 {
					nodeID = st.SelectedNodeIDs[0]
				}
			}
		}
	}
	if canvasID == "" || nodeID == "" {
		return nil, errors.New("canvas_id and node_id are required (or select a node on the active canvas)")
	}
	c, err := mgr.GetCanvas(canvasID)
	if err != nil {
		return nil, err
	}
	var target *CanvasNode
	for i := range c.Data.Nodes {
		if c.Data.Nodes[i].ID == nodeID || c.Data.Nodes[i].ItemID == nodeID {
			target = &c.Data.Nodes[i]
			break
		}
	}
	if target == nil || target.ItemID == "" {
		return nil, mcpserver.ErrItemNotFound
	}
	item, err := mgr.GetItem(target.ItemID)
	if err != nil || item == nil {
		return nil, mcpserver.ErrItemNotFound
	}
	imgPath := item.FilePath
	if imgPath == "" && item.ItemPath != "" && item.Filename != "" {
		imgPath = filepath.Join(item.ItemPath, item.Filename)
	}
	var strokes []CanvasStroke
	for _, st := range c.Data.Strokes {
		if st.TargetItemID == target.ID {
			strokes = append(strokes, st)
		}
	}
	pngBytes, err := CompositeAnnotatedImage(imgPath, strokes)
	if err != nil {
		return nil, err
	}
	return &mcpserver.ItemImage{
		Data:     pngBytes,
		MimeType: "image/png",
		Kind:     "annotated",
		Width:    item.Width,
		Height:   item.Height,
		Filename: item.Filename,
	}, nil
}

func computeCanvasDataBounds(data CanvasData) canvas.Rect {
	var b canvas.Rect
	for _, n := range data.Nodes {
		b = b.Union(canvas.Rect{X: n.X, Y: n.Y, W: n.W, H: n.H})
	}
	for _, st := range data.Strokes {
		if st.TargetItemID != "" || len(st.Points) == 0 {
			continue
		}
		pts := make([]canvas.StrokePoint, len(st.Points))
		for i, p := range st.Points {
			pts[i] = canvas.StrokePoint{X: p.X, Y: p.Y, P: p.P}
		}
		b = b.Union(canvas.StrokeWorldBounds(canvas.Stroke{Width: st.Width, Points: pts}))
	}
	return b
}

func resolveCanvasImagePath(libPath string, it Item, quality string) string {
	origPath := it.FilePath
	if origPath == "" && it.ItemPath != "" && it.Filename != "" {
		origPath = filepath.Join(it.ItemPath, it.Filename)
	}
	thumbPath := ""
	if libPath != "" && it.ID != "" {
		for _, ext := range []string{".webp", ".jpg", ".png"} {
			cand := filepath.Join(libPath, "thumbnails", it.ID+ext)
			if _, err := os.Stat(cand); err == nil {
				thumbPath = cand
				break
			}
		}
	}
	if quality == "original" && origPath != "" {
		if _, err := os.Stat(origPath); err == nil {
			return origPath
		}
	}
	if thumbPath != "" {
		return thumbPath
	}
	if origPath != "" {
		if _, err := os.Stat(origPath); err == nil {
			return origPath
		}
	}
	return ""
}

func (b *mcpBackend) RenderCanvas(_ context.Context, params mcpserver.RenderCanvasParams) (*mcpserver.RenderCanvasResult, error) {
	mgr, release, err := b.resolveManager(params.Library)
	if err != nil {
		return nil, err
	}
	defer release()

	canvasID := strings.TrimSpace(params.CanvasID)
	var liveState *mcpserver.CanvasState
	if br := b.WorkspaceBridge(); br != nil {
		if st, stErr := br.GetCanvasState(strings.TrimSpace(params.WindowKey)); stErr == nil && st != nil && st.CanvasID != "" {
			if canvasID == "" || canvasID == st.CanvasID {
				liveState = st
				if canvasID == "" {
					canvasID = st.CanvasID
				}
			}
		}
	}
	if canvasID == "" {
		return nil, errors.New("canvas_id is required (no canvas is currently open in the workspace)")
	}
	c, err := mgr.GetCanvas(canvasID)
	if err != nil {
		return nil, err
	}
	libID := ""
	if lib := mgr.GetActiveLibrary(); lib != nil {
		libID = lib.ID
	}
	activePath := mgr.GetActiveLibraryPath()

	selSet := make(map[string]bool)
	selectedEdgeID := ""
	var viewport *mcpserver.CanvasViewport
	winKey := ""
	if liveState != nil {
		winKey = liveState.WindowKey
		selectedEdgeID = liveState.SelectedEdgeID
		viewport = liveState.Viewport
		for _, id := range liveState.SelectedNodeIDs {
			if id != "" {
				selSet[id] = true
			}
		}
	}

	nodeByID := make(map[string]CanvasNode, len(c.Data.Nodes))
	nodeByItemID := make(map[string]CanvasNode, len(c.Data.Nodes))
	for _, n := range c.Data.Nodes {
		nodeByID[n.ID] = n
		if n.ItemID != "" {
			nodeByItemID[n.ItemID] = n
		}
	}
	resolveNode := func(ref string) (CanvasNode, bool) {
		raw := strings.TrimSpace(ref)
		if raw == "" {
			return CanvasNode{}, false
		}
		if n, ok := nodeByID[raw]; ok {
			return n, true
		}
		_, itemID := mcpserver.ParseItemRef(raw)
		if itemID != "" {
			if n, ok := nodeByItemID[itemID]; ok {
				return n, true
			}
		}
		return CanvasNode{}, false
	}

	padValue := func(def float64) float64 {
		if params.Padding != nil && *params.Padding >= 0 {
			return *params.Padding
		}
		return def
	}

	var worldRect canvas.Rect
	var drawNodes []CanvasNode
	target := strings.ToLower(strings.TrimSpace(params.Target))
	if target == "" {
		target = "all"
	}

	switch target {
	case "node":
		n, ok := resolveNode(params.NodeID)
		if !ok {
			return nil, mcpserver.ErrItemNotFound
		}
		worldRect = canvas.Rect{X: n.X, Y: n.Y, W: n.W, H: n.H}.Expand(padValue(24))
		if params.IncludeContext {
			drawNodes = c.Data.Nodes
		} else {
			drawNodes = []CanvasNode{n}
		}
	case "selection":
		var selNodes []CanvasNode
		for _, n := range c.Data.Nodes {
			if selSet[n.ID] {
				selNodes = append(selNodes, n)
				worldRect = worldRect.Union(canvas.Rect{X: n.X, Y: n.Y, W: n.W, H: n.H})
			}
		}
		if len(selNodes) == 0 {
			return nil, mcpserver.ErrCanvasSelectionEmpty
		}
		worldRect = worldRect.Expand(padValue(36))
		if params.IncludeContext {
			drawNodes = c.Data.Nodes
		} else {
			drawNodes = selNodes
		}
	case "nodes":
		var matched []CanvasNode
		seen := make(map[string]bool, len(params.NodeIDs))
		for _, ref := range params.NodeIDs {
			n, ok := resolveNode(ref)
			if !ok || seen[n.ID] {
				continue
			}
			seen[n.ID] = true
			matched = append(matched, n)
			worldRect = worldRect.Union(canvas.Rect{X: n.X, Y: n.Y, W: n.W, H: n.H})
		}
		if len(matched) == 0 {
			return nil, mcpserver.ErrItemNotFound
		}
		worldRect = worldRect.Expand(padValue(36))
		if params.IncludeContext {
			drawNodes = c.Data.Nodes
		} else {
			drawNodes = matched
		}
	case "viewport":
		if viewport == nil || viewport.Width <= 0 || viewport.Height <= 0 {
			return nil, mcpserver.ErrCanvasViewportUnavailable
		}
		worldRect = canvas.Rect{
			X: viewport.X,
			Y: viewport.Y,
			W: viewport.Width,
			H: viewport.Height,
		}
		if params.Padding != nil && *params.Padding > 0 {
			worldRect = worldRect.Expand(*params.Padding)
		}
		drawNodes = c.Data.Nodes
	case "region":
		if params.Region == nil || params.Region.Width <= 0 || params.Region.Height <= 0 {
			return nil, fmt.Errorf("region with positive width and height is required")
		}
		worldRect = canvas.Rect{
			X: params.Region.X,
			Y: params.Region.Y,
			W: params.Region.Width,
			H: params.Region.Height,
		}
		if params.Padding != nil && *params.Padding > 0 {
			worldRect = worldRect.Expand(*params.Padding)
		}
		drawNodes = c.Data.Nodes
	default:
		fullBounds := computeCanvasDataBounds(c.Data)
		if fullBounds.Empty() {
			return nil, mcpserver.ErrCanvasEmpty
		}
		worldRect = fullBounds.Expand(padValue(48))
		drawNodes = c.Data.Nodes
	}

	itemByID := make(map[string]Item)
	renderNodes := make([]canvas.RenderNode, 0, len(drawNodes))
	drawSet := make(map[string]bool, len(drawNodes))
	for _, n := range drawNodes {
		r := canvas.Rect{X: n.X, Y: n.Y, W: n.W, H: n.H}
		if !r.Intersects(worldRect) {
			continue
		}
		drawSet[n.ID] = true
		rn := canvas.RenderNode{
			ID:       n.ID,
			Kind:     n.Kind,
			GroupID:  n.GroupID,
			X:        n.X,
			Y:        n.Y,
			W:        n.W,
			H:        n.H,
			ZOrder:   n.ZOrder,
			Label:    n.Label,
			Text:     n.Text,
			Prompt:   n.Prompt,
			Status:   n.Status,
			Selected: selSet[n.ID],
		}
		if n.ItemID != "" {
			if it, getErr := mgr.GetItem(n.ItemID); getErr == nil && it != nil {
				itemByID[n.ItemID] = *it
				rn.ImagePath = resolveCanvasImagePath(activePath, *it, params.Quality)
				rn.DominantColor = it.DominantColor
				rn.Extension = it.Extension
				if rn.Label == "" {
					rn.Label = it.Name
				}
			}
		}
		renderNodes = append(renderNodes, rn)
	}

	renderGroups := make([]canvas.Group, 0, len(c.Data.Groups))
	manifestGroups := make([]mcpserver.CanvasGroupInfo, 0, len(c.Data.Groups))
	for _, g := range c.Data.Groups {
		renderGroups = append(renderGroups, canvas.Group{ID: g.ID, Label: g.Label, Color: g.Color})
		manifestGroups = append(manifestGroups, mcpserver.CanvasGroupInfo{ID: g.ID, Label: g.Label, Color: g.Color, CreatedAt: g.CreatedAt})
	}

	incomingByNode := make(map[string][]string)
	outgoingByNode := make(map[string][]string)
	renderEdges := make([]canvas.Edge, 0, len(c.Data.Edges))
	manifestEdges := make([]mcpserver.CanvasEdgeInfo, 0, len(c.Data.Edges))
	for _, e := range c.Data.Edges {
		outgoingByNode[e.FromNodeID] = append(outgoingByNode[e.FromNodeID], e.ToNodeID)
		incomingByNode[e.ToNodeID] = append(incomingByNode[e.ToNodeID], e.FromNodeID)
		if !drawSet[e.FromNodeID] || !drawSet[e.ToNodeID] {
			continue
		}
		renderEdges = append(renderEdges, canvas.Edge{
			ID:         e.ID,
			FromNodeID: e.FromNodeID,
			ToNodeID:   e.ToNodeID,
			Label:      e.Label,
		})
		manifestEdges = append(manifestEdges, mcpserver.CanvasEdgeInfo{
			ID:         e.ID,
			FromNodeID: e.FromNodeID,
			ToNodeID:   e.ToNodeID,
			Label:      e.Label,
			CreatedAt:  e.CreatedAt,
		})
	}

	renderStrokes := make([]canvas.Stroke, 0, len(c.Data.Strokes))
	nodeStrokeCount := make(map[string]int)
	nodeStrokesMCP := make(map[string][]mcpserver.CanvasStroke)
	worldStrokesMCP := make([]mcpserver.CanvasStroke, 0)
	worldStrokeCount := 0
	for _, st := range c.Data.Strokes {
		pts := make([]canvas.StrokePoint, len(st.Points))
		mcpPts := make([]mcpserver.CanvasStrokePoint, len(st.Points))
		for i, p := range st.Points {
			pts[i] = canvas.StrokePoint{X: p.X, Y: p.Y, P: p.P}
			mcpPts[i] = mcpserver.CanvasStrokePoint{X: p.X, Y: p.Y, P: p.P}
		}
		cs := canvas.Stroke{
			ID:           st.ID,
			Tool:         st.Tool,
			Color:        st.Color,
			Width:        st.Width,
			Opacity:      st.Opacity,
			TargetNodeID: st.TargetItemID,
			Text:         st.Text,
			Index:        st.Index,
			Points:       pts,
		}
		if st.TargetItemID != "" {
			if !drawSet[st.TargetItemID] {
				continue
			}
			renderStrokes = append(renderStrokes, cs)
			nodeStrokeCount[st.TargetItemID]++
			if params.IncludeStrokes {
				nodeStrokesMCP[st.TargetItemID] = append(nodeStrokesMCP[st.TargetItemID], mcpserver.CanvasStroke{
					ID:           st.ID,
					Tool:         st.Tool,
					Color:        st.Color,
					Width:        st.Width,
					Opacity:      st.Opacity,
					TargetItemID: st.TargetItemID,
					Text:         st.Text,
					Index:        st.Index,
					Points:       mcpPts,
					CreatedAt:    st.CreatedAt,
				})
			}
		} else if canvas.StrokeWorldBounds(cs).Intersects(worldRect) {
			renderStrokes = append(renderStrokes, cs)
			worldStrokeCount++
			if params.IncludeStrokes {
				worldStrokesMCP = append(worldStrokesMCP, mcpserver.CanvasStroke{
					ID:        st.ID,
					Tool:      st.Tool,
					Color:     st.Color,
					Width:     st.Width,
					Opacity:   st.Opacity,
					Text:      st.Text,
					Index:     st.Index,
					Points:    mcpPts,
					CreatedAt: st.CreatedAt,
				})
			}
		}
	}

	dark := false
	switch params.Theme {
	case "dark":
		dark = true
	case "light":
		dark = false
	default:
		if viewport != nil {
			dark = viewport.Dark
		}
	}

	maxScale := 2.5
	if params.Quality == "original" {
		maxScale = 6.0
	} else if target == "node" {
		maxScale = 3.0
	}

	rendered, err := canvas.RenderScene(canvas.Scene{
		Nodes:          renderNodes,
		Groups:         renderGroups,
		Edges:          renderEdges,
		Strokes:        renderStrokes,
		SelectedEdgeID: selectedEdgeID,
	}, canvas.RenderOptions{
		WorldRect:     worldRect,
		MaxWidth:      params.MaxWidth,
		MaxHeight:     params.MaxHeight,
		MaxScale:      maxScale,
		Format:        params.Format,
		MaxBytes:      mcpserver.MaxImageBytes,
		Dark:          dark,
		ShowGrid:      params.ShowGrid,
		ShowSelection: params.ShowSelection,
		ShowLabels:    params.ShowLabels,
	})
	if err != nil {
		return nil, err
	}

	manifest := mcpserver.RenderCanvasManifest{
		Target:            target,
		LibraryID:         libID,
		WindowKey:         winKey,
		CanvasID:          c.ID,
		CanvasName:        c.Name,
		ImageWidth:        rendered.Width,
		ImageHeight:       rendered.Height,
		MimeType:          rendered.MimeType,
		Bytes:             len(rendered.Data),
		Scale:             rendered.Scale,
		WorldRect:         mcpserver.CanvasRect{X: rendered.WorldRect.X, Y: rendered.WorldRect.Y, Width: rendered.WorldRect.W, Height: rendered.WorldRect.H},
		Viewport:          viewport,
		TotalNodes:        len(c.Data.Nodes),
		RenderedNodeCount: len(rendered.Placements),
		WorldStrokeCount:  worldStrokeCount,
		SelectedEdgeID:    selectedEdgeID,
		Edges:             manifestEdges,
		Groups:            manifestGroups,
	}
	if params.IncludeStrokes && len(worldStrokesMCP) > 0 {
		manifest.WorldStrokes = worldStrokesMCP
	}
	if params.IncludeNodes {
		outNodes := make([]mcpserver.RenderedCanvasNode, 0, len(rendered.Placements))
		for _, pl := range rendered.Placements {
			n := nodeByID[pl.ID]
			rn := mcpserver.RenderedCanvasNode{
				LabelIndex:   pl.LabelIndex,
				ID:           pl.ID,
				Kind:         n.Kind,
				MediaType:    n.MediaType,
				Label:        n.Label,
				Text:         n.Text,
				Prompt:       n.Prompt,
				Status:       n.Status,
				ItemID:       n.ItemID,
				X:            pl.WorldX,
				Y:            pl.WorldY,
				Width:        pl.WorldW,
				Height:       pl.WorldH,
				RenderX:      pl.RenderX,
				RenderY:      pl.RenderY,
				RenderWidth:  pl.RenderW,
				RenderHeight: pl.RenderH,
				ZOrder:       pl.ZOrder,
				Selected:     pl.Selected,
				ImageLoaded:  pl.ImageLoaded,
				StrokeCount:  nodeStrokeCount[pl.ID],
				Strokes:      nodeStrokesMCP[pl.ID],
				IncomingIDs:  incomingByNode[pl.ID],
				OutgoingIDs:  outgoingByNode[pl.ID],
			}
			if n.ItemID != "" && libID != "" {
				rn.QualifiedID = mcpserver.FormatQualifiedID(libID, n.ItemID)
			}
			if it, ok := itemByID[n.ItemID]; ok {
				sum := toMCPItemSummaryWithLib(it, libID)
				rn.Item = &sum
				rn.FilePath = it.FilePath
				if rn.MediaType == "" {
					rn.MediaType = DetectCanvasMediaType(&it)
				}
				if rn.Label == "" {
					rn.Label = it.Name
				}
			}
			outNodes = append(outNodes, rn)
		}
		manifest.Nodes = outNodes
	}

	return &mcpserver.RenderCanvasResult{
		Data:     rendered.Data,
		MimeType: rendered.MimeType,
		Manifest: manifest,
	}, nil
}

func (b *mcpBackend) CreateCollage(_ context.Context, params mcpserver.CreateCollageParams) (*mcpserver.CreateCollageResult, error) {
	libRef := strings.TrimSpace(params.Library)
	canvasID := strings.TrimSpace(params.CanvasID)
	nodeIDs := make([]string, 0, len(params.NodeIDs))
	itemIDs := make([]string, 0, len(params.ItemIDs))

	for _, raw := range params.ItemIDs {
		parsedLib, id := mcpserver.ParseItemRef(raw)
		if id == "" {
			continue
		}
		if libRef == "" && parsedLib != "" {
			libRef = parsedLib
		}
		itemIDs = append(itemIDs, id)
	}
	for _, raw := range params.NodeIDs {
		parsedLib, id := mcpserver.ParseItemRef(raw)
		if id == "" {
			continue
		}
		if libRef == "" && parsedLib != "" {
			libRef = parsedLib
		}
		nodeIDs = append(nodeIDs, id)
	}

	br := b.WorkspaceBridge()
	if br != nil && (params.UseSelection || ((len(nodeIDs) > 0 || params.AddToCanvas) && canvasID == "")) {
		if st, err := br.GetCanvasState(strings.TrimSpace(params.WindowKey)); err == nil && st != nil && st.CanvasID != "" {
			if canvasID == "" {
				canvasID = st.CanvasID
			}
			if libRef == "" && st.LibraryID != "" {
				libRef = st.LibraryID
			}
			if params.UseSelection && len(nodeIDs) == 0 && len(itemIDs) == 0 && len(st.SelectedNodeIDs) > 0 {
				nodeIDs = append(nodeIDs, st.SelectedNodeIDs...)
			}
		}
		if params.UseSelection && len(nodeIDs) == 0 && len(itemIDs) == 0 {
			var wc *mcpserver.WorkspaceContext
			var err error
			if wk := strings.TrimSpace(params.WindowKey); wk != "" {
				wc, err = br.GetWindowContext(wk, false)
			} else {
				wc, err = br.GetWorkspaceContext(false)
			}
			if err == nil && wc != nil {
				if libRef == "" && wc.Library != nil && wc.Library.ID != "" {
					libRef = wc.Library.ID
				}
				for _, raw := range wc.SelectedIDs {
					_, id := mcpserver.ParseItemRef(raw)
					if id != "" {
						itemIDs = append(itemIDs, id)
					}
				}
			}
		}
	}

	mgr, release, err := b.resolveManager(libRef)
	if err != nil {
		return nil, err
	}
	defer release()

	includeStrokes := params.IncludeStrokes
	res, err := mgr.CreateCollage(CollageRequest{
		ItemIDs:        itemIDs,
		CanvasID:       canvasID,
		NodeIDs:        nodeIDs,
		Layout:         params.Layout,
		Columns:        params.Columns,
		Gap:            params.Gap,
		Padding:        params.Padding,
		Background:     params.Background,
		MaxWidth:       params.MaxWidth,
		MaxHeight:      params.MaxHeight,
		Format:         params.Format,
		MaxBytes:       mcpserver.MaxImageBytes,
		ShowLabels:     params.ShowLabels,
		IncludeStrokes: &includeStrokes,
		SaveToLibrary:  params.SaveToLibrary,
		AddToCanvas:    params.AddToCanvas,
		Name:           params.Name,
		FolderID:       params.FolderID,
		Tags:           params.Tags,
	})
	if err != nil {
		return nil, err
	}

	libID := ""
	if lib := mgr.GetActiveLibrary(); lib != nil {
		libID = lib.ID
	}

	if res.Item != nil && res.NodeID != "" && res.CanvasID != "" && br != nil {
		br.RefreshActiveCanvas(res.CanvasID)
	}

	placements := make([]mcpserver.CollagePlacementInfo, len(res.Placements))
	for i, p := range res.Placements {
		placements[i] = mcpserver.CollagePlacementInfo{
			Index:  p.Index,
			ID:     p.ID,
			Label:  p.Label,
			X:      p.X,
			Y:      p.Y,
			Width:  p.Width,
			Height: p.Height,
		}
	}

	manifest := mcpserver.CreateCollageManifest{
		LibraryID:   libID,
		CanvasID:    res.CanvasID,
		NodeID:      res.NodeID,
		Layout:      res.Layout,
		ImageWidth:  res.Width,
		ImageHeight: res.Height,
		MimeType:    res.MimeType,
		Bytes:       len(res.Data),
		Saved:       res.Item != nil,
		Placements:  placements,
	}
	if res.Item != nil {
		detail := toMCPItemDetailWithLib(*res.Item, libID)
		manifest.Item = &detail
	}

	return &mcpserver.CreateCollageResult{
		Data:     res.Data,
		MimeType: res.MimeType,
		Manifest: manifest,
	}, nil
}
