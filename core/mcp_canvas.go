package core

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"strings"
	"time"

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

func toMCPCanvasState(mgr *LibraryManager, libID string, c *Canvas, selectedNodeIDs []string) *mcpserver.CanvasState {
	if c == nil {
		return nil
	}
	selSet := make(map[string]bool, len(selectedNodeIDs))
	for _, id := range selectedNodeIDs {
		selSet[id] = true
	}
	strokesByNode := make(map[string][]mcpserver.CanvasStroke)
	for _, st := range c.Data.Strokes {
		if st.TargetItemID == "" {
			continue
		}
		pts := make([]mcpserver.CanvasStrokePoint, len(st.Points))
		for i, p := range st.Points {
			pts[i] = mcpserver.CanvasStrokePoint{X: p.X, Y: p.Y}
		}
		strokesByNode[st.TargetItemID] = append(strokesByNode[st.TargetItemID], mcpserver.CanvasStroke{
			ID:           st.ID,
			Tool:         st.Tool,
			Color:        st.Color,
			Width:        st.Width,
			TargetItemID: st.TargetItemID,
			Points:       pts,
			CreatedAt:    st.CreatedAt,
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
	return &mcpserver.CanvasState{
		LibraryID:       libID,
		CanvasID:        c.ID,
		CanvasName:      c.Name,
		Camera:          mcpserver.CanvasCamera{X: c.Data.Camera.X, Y: c.Data.Camera.Y, Zoom: c.Data.Camera.Zoom},
		NodeCount:       len(c.Data.Nodes),
		EdgeCount:       len(c.Data.Edges),
		StrokeCount:     len(c.Data.Strokes),
		SelectedNodeIDs: cleanSel,
		SelectedNodes:   selNodes,
		Nodes:           nodes,
		Edges:           edges,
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
