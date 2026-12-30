package applogic

import (
	"context"

	"bowerbird/core"
)

const (
	WorkspacePageSize  = 96
	WorkspacePageLimit = 6
)

type WorkspaceRequest struct {
	Context     context.Context
	Query       string
	Sort        string
	Scope       []string
	Unrated     bool
	Trash       bool
	Recent      bool
	ActiveID    string
	Expanded    map[string]bool
	VariantMode string
}

func WorkspaceSummary(item core.Item) core.Item {
	return core.Item{
		ID: item.ID, Name: item.Name, Extension: item.Extension, MimeType: item.MimeType,
		Width: item.Width, Height: item.Height, Size: item.Size, Rating: item.Rating,
		HasThumbnail: item.HasThumbnail, DominantColor: item.DominantColor, InTrash: item.InTrash,
		Variants: item.Variants, VariantOf: item.VariantOf,
	}
}

type PageCache struct {
	loaded  map[int]bool
	order   []int
	pending map[int]bool
	active  int
}

func NewPageCache() *PageCache {
	return &PageCache{
		loaded:  make(map[int]bool),
		pending: make(map[int]bool),
	}
}

func (c *PageCache) Reset(firstHydrated bool) {
	c.loaded = make(map[int]bool)
	c.order = nil
	c.pending = make(map[int]bool)
	c.active = 0
	if firstHydrated {
		c.loaded[0] = true
		c.order = []int{0}
	}
}

func (c *PageCache) HasPage(page int) bool {
	if c.loaded[page] {
		c.touch(page)
		return true
	}
	return false
}

func (c *PageCache) CanRequest(page int) bool {
	return !c.pending[page] && c.active < 2
}

func (c *PageCache) MarkPending(page int) {
	c.pending[page] = true
	c.active++
}

func (c *PageCache) CompletePending(page int, stillCurrent bool) {
	if c.active > 0 {
		c.active--
	}
	if stillCurrent {
		delete(c.pending, page)
	}
}

func (c *PageCache) StorePageInStore(page int, store *WorkspaceStore, cards []core.Item) {
	if store == nil || page*WorkspacePageSize >= store.Len() {
		return
	}
	c.loaded[page] = true
	c.touch(page)
	var evicted []int
	for len(c.order) > WorkspacePageLimit {
		drop := c.order[0]
		c.order = c.order[1:]
		delete(c.loaded, drop)
		evicted = append(evicted, drop)
	}
	store.StoreHydratedPage(page, cards, evicted)
}

func (c *PageCache) StorePage(page int, items []core.Item, cards []core.Item) {
	start := page * WorkspacePageSize
	if start >= len(items) {
		return
	}
	end := min(start+WorkspacePageSize, len(items))
	byID := make(map[string]core.Item, len(cards))
	for _, card := range cards {
		byID[card.ID] = card
	}
	for i := start; i < end; i++ {
		if card, ok := byID[items[i].ID]; ok {
			items[i] = card
		}
	}
	c.loaded[page] = true
	c.touch(page)
	for len(c.order) > WorkspacePageLimit {
		drop := c.order[0]
		c.order = c.order[1:]
		delete(c.loaded, drop)
		dropStart := drop * WorkspacePageSize
		dropEnd := min(dropStart+WorkspacePageSize, len(items))
		for i := dropStart; i < dropEnd; i++ {
			items[i] = WorkspaceSummary(items[i])
		}
	}
}

func (c *PageCache) touch(page int) {
	for i, existing := range c.order {
		if existing == page {
			copy(c.order[i:], c.order[i+1:])
			c.order = c.order[:len(c.order)-1]
			break
		}
	}
	c.order = append(c.order, page)
}

func ApplyVariantGrouping(items []core.Item, expanded map[string]bool, variantMode string) ([]core.Item, int64) {
	return applyVariantGrouping(items, expanded, variantMode, false)
}

func applyVariantGrouping(items []core.Item, expanded map[string]bool, variantMode string, inPlace bool) ([]core.Item, int64) {
	if len(items) == 0 {
		return items, 0
	}
	if variantMode == "flat" {
		var totalSize int64
		for i := range items {
			totalSize += items[i].Size
		}
		return items, totalSize
	}

	var totalSize int64
	hasVariantChild := false
	hasExpandedVariant := false
	for i := range items {
		it := &items[i]
		totalSize += it.Size
		if it.VariantOf != "" {
			hasVariantChild = true
		}
		if expanded[it.ID] && len(it.Variants) > 0 {
			hasExpandedVariant = true
		}
	}
	if !hasVariantChild && !hasExpandedVariant {
		return items, totalSize
	}

	needed := make(map[string]int)
	for i := range items {
		it := &items[i]
		if it.VariantOf != "" {
			needed[it.VariantOf] = -1
		}
		if expanded[it.ID] && len(it.Variants) > 0 {
			for _, vid := range it.Variants {
				needed[vid] = -1
			}
		}
	}
	for i := range items {
		id := items[i].ID
		if _, ok := needed[id]; ok {
			needed[id] = i
		}
	}
	needsRebuild := false
	for i := range items {
		it := &items[i]
		if it.VariantOf != "" {
			if idx, ok := needed[it.VariantOf]; ok && idx >= 0 {
				needsRebuild = true
				break
			}
		}
		if expanded[it.ID] && len(it.Variants) > 0 {
			for _, vid := range it.Variants {
				if idx, ok := needed[vid]; ok && idx >= 0 {
					needsRebuild = true
					break
				}
			}
			if needsRebuild {
				break
			}
		}
	}
	if !needsRebuild {
		return items, totalSize
	}
	if inPlace && !hasExpandedVariant {
		write := 0
		totalSize = 0
		for i := range items {
			it := &items[i]
			if it.VariantOf != "" {
				if idx, ok := needed[it.VariantOf]; ok && idx >= 0 {
					continue
				}
			}
			if write != i {
				items[write] = *it
			}
			totalSize += it.Size
			write++
		}
		clear(items[write:])
		return items[:write], totalSize
	}
	out := make([]core.Item, 0, len(items))
	totalSize = 0
	for i := range items {
		it := &items[i]
		if it.VariantOf != "" {
			if idx, ok := needed[it.VariantOf]; ok && idx >= 0 {
				continue
			}
		}
		out = append(out, *it)
		totalSize += it.Size
		if expanded[it.ID] && len(it.Variants) > 0 {
			for _, vid := range it.Variants {
				if vIdx, ok := needed[vid]; ok && vIdx >= 0 {
					vIt := &items[vIdx]
					out = append(out, *vIt)
					totalSize += vIt.Size
				}
			}
		}
	}
	return out, totalSize
}

func FetchWorkspace(svc *core.Service, req WorkspaceRequest) ([]core.Item, int, int64, *core.Item, error) {
	if svc == nil {
		return nil, 0, 0, nil, nil
	}
	if req.Context == nil {
		req.Context = context.Background()
	}
	if req.Recent {
		var active *core.Item
		if req.ActiveID != "" {
			active, _ = svc.GetItem(req.ActiveID)
		}
		recentIDs, err := svc.GetRecentlyUsedIDs()
		if err != nil || len(recentIDs) == 0 {
			return nil, 0, 0, active, err
		}
		items, err := svc.GetWorkspaceCards(recentIDs)
		if err != nil {
			return nil, 0, 0, active, err
		}
		byID := make(map[string]core.Item, len(items))
		for _, item := range items {
			byID[item.ID] = item
		}
		ordered := make([]core.Item, 0, len(recentIDs))
		var totalSize int64
		for _, id := range recentIDs {
			item, ok := byID[id]
			if !ok {
				continue
			}
			ordered = append(ordered, item)
			totalSize += item.Size
		}
		return ordered, len(ordered), totalSize, active, nil
	}

	page, err := svc.QueryWorkspaceIndexContext(req.Context, req.Query, req.Sort, req.Scope, req.Unrated, req.Trash)
	if err != nil || page == nil {
		return nil, 0, 0, nil, err
	}
	itemsToGroup := page.Items
	total := page.Total
	totalSize := page.TotalSize
	if !req.Trash {
		itemsToGroup, totalSize = applyVariantGrouping(itemsToGroup, req.Expanded, req.VariantMode, true)
		total = len(itemsToGroup)
	}
	ids := make([]string, min(WorkspacePageSize, len(itemsToGroup)))
	for index := range ids {
		ids[index] = itemsToGroup[index].ID
	}
	items, err := svc.GetWorkspaceCards(ids)
	if err != nil {
		return nil, 0, 0, nil, err
	}
	byID := make(map[string]core.Item, len(items))
	for _, item := range items {
		byID[item.ID] = item
	}
	for index := range ids {
		if item, ok := byID[ids[index]]; ok {
			itemsToGroup[index] = item
		}
	}
	var active *core.Item
	if req.ActiveID != "" {
		active, _ = svc.GetItem(req.ActiveID)
	}
	return itemsToGroup, total, totalSize, active, nil
}
