package applogic

import (
	"context"
	"slices"
	"sync"

	"bowerbird/core"
)

type WorkspaceStore struct {
	compact   *core.CompactWorkspaceIndex
	hydrated  map[int]core.Item
	items     []core.Item
	idxMu     sync.RWMutex
	itemsIdx  map[string]int
	totalSize int64
}

func NewWorkspaceStoreFromCompact(compact *core.CompactWorkspaceIndex, firstPageCards []core.Item) *WorkspaceStore {
	if compact == nil {
		return &WorkspaceStore{}
	}
	st := &WorkspaceStore{
		compact:   compact,
		totalSize: compact.TotalSize(),
	}
	if len(firstPageCards) > 0 {
		st.StoreHydratedPage(0, firstPageCards, nil)
	}
	return st
}

func NewWorkspaceStoreFromItems(items []core.Item) *WorkspaceStore {
	var totalSize int64
	for i := range items {
		totalSize += items[i].Size
	}
	return &WorkspaceStore{
		items:     items,
		totalSize: totalSize,
	}
}

func (s *WorkspaceStore) Len() int {
	if s == nil {
		return 0
	}
	if s.compact != nil {
		return s.compact.Len()
	}
	return len(s.items)
}

func (s *WorkspaceStore) TotalSize() int64 {
	if s == nil {
		return 0
	}
	if s.compact != nil {
		return s.compact.TotalSize()
	}
	return s.totalSize
}

func (s *WorkspaceStore) IsCompact() bool {
	return s != nil && s.compact != nil
}

func (s *WorkspaceStore) IDAt(i int) string {
	if s == nil || i < 0 {
		return ""
	}
	if s.compact != nil {
		return s.compact.IDAt(i)
	}
	if i >= len(s.items) {
		return ""
	}
	return s.items[i].ID
}

func (s *WorkspaceStore) DimsAt(i int) (int, int) {
	if s == nil || i < 0 {
		return 0, 0
	}
	if s.compact != nil {
		if card, ok := s.hydrated[i]; ok && (card.Width > 0 || card.Height > 0) {
			return card.Width, card.Height
		}
		return s.compact.DimsAt(i)
	}
	if i >= len(s.items) {
		return 0, 0
	}
	return s.items[i].Width, s.items[i].Height
}

func (s *WorkspaceStore) SizeAt(i int) int64 {
	if s == nil || i < 0 {
		return 0
	}
	if s.compact != nil {
		return s.compact.SizeAt(i)
	}
	if i >= len(s.items) {
		return 0
	}
	return s.items[i].Size
}

func (s *WorkspaceStore) HasThumbnailAt(i int) bool {
	if s == nil || i < 0 {
		return false
	}
	if s.compact != nil {
		if card, ok := s.hydrated[i]; ok {
			return card.HasThumbnail
		}
		return s.compact.HasThumbnailAt(i)
	}
	if i >= len(s.items) {
		return false
	}
	return s.items[i].HasThumbnail
}

func (s *WorkspaceStore) DominantColorAt(i int) string {
	if s == nil || i < 0 {
		return ""
	}
	if s.compact != nil {
		if card, ok := s.hydrated[i]; ok && card.DominantColor != "" {
			return card.DominantColor
		}
		return s.compact.DominantColorHexAt(i)
	}
	if i >= len(s.items) {
		return ""
	}
	return s.items[i].DominantColor
}

func (s *WorkspaceStore) ItemAt(i int) core.Item {
	if s == nil || i < 0 {
		return core.Item{}
	}
	if s.compact != nil {
		if card, ok := s.hydrated[i]; ok {
			return card
		}
		return s.compact.SummaryItemAt(i)
	}
	if i >= len(s.items) {
		return core.Item{}
	}
	return s.items[i]
}

func (s *WorkspaceStore) HasHydratedAt(i int) bool {
	if s == nil || i < 0 {
		return false
	}
	if s.compact != nil {
		card, ok := s.hydrated[i]
		return ok && card.FilePath != ""
	}
	if i >= len(s.items) {
		return false
	}
	return s.items[i].FilePath != ""
}

func (s *WorkspaceStore) IndexOf(id string) int {
	if s == nil || id == "" {
		return -1
	}
	if s.compact != nil {
		return s.compact.IndexOf(id)
	}
	if len(s.items) == 0 {
		return -1
	}
	if len(s.items) <= 256 {
		for i := range s.items {
			if s.items[i].ID == id {
				return i
			}
		}
		return -1
	}
	s.idxMu.RLock()
	idx := s.itemsIdx
	if idx != nil && len(idx) == len(s.items) {
		i, ok := idx[id]
		s.idxMu.RUnlock()
		if ok {
			return i
		}
		return -1
	}
	s.idxMu.RUnlock()

	s.idxMu.Lock()
	if s.itemsIdx == nil || len(s.itemsIdx) != len(s.items) {
		built := make(map[string]int, len(s.items))
		for i := range s.items {
			built[s.items[i].ID] = i
		}
		s.itemsIdx = built
	}
	i, ok := s.itemsIdx[id]
	s.idxMu.Unlock()
	if ok {
		return i
	}
	return -1
}

func (s *WorkspaceStore) PageIDs(page int) []string {
	if s == nil || page < 0 {
		return nil
	}
	n := s.Len()
	start := page * WorkspacePageSize
	if start >= n {
		return nil
	}
	end := min(start+WorkspacePageSize, n)
	ids := make([]string, end-start)
	for i := range ids {
		ids[i] = s.IDAt(start + i)
	}
	return ids
}

func (s *WorkspaceStore) StoreHydratedPage(page int, cards []core.Item, evictedPages []int) {
	if s == nil {
		return
	}
	n := s.Len()
	start := page * WorkspacePageSize
	if start < 0 || start >= n {
		return
	}
	end := min(start+WorkspacePageSize, n)
	byID := make(map[string]core.Item, len(cards))
	for _, card := range cards {
		byID[card.ID] = card
	}
	if s.compact != nil {
		if s.hydrated == nil {
			s.hydrated = make(map[int]core.Item, WorkspacePageSize*2)
		}
		for i := start; i < end; i++ {
			id := s.compact.IDAt(i)
			if card, ok := byID[id]; ok {
				s.hydrated[i] = card
			}
		}
		for _, drop := range evictedPages {
			dropStart := drop * WorkspacePageSize
			dropEnd := min(dropStart+WorkspacePageSize, n)
			for i := dropStart; i < dropEnd; i++ {
				delete(s.hydrated, i)
			}
		}
		if len(s.hydrated) > WorkspacePageLimit*WorkspacePageSize*2 {
			rebuilt := make(map[int]core.Item, len(s.hydrated))
			for k, v := range s.hydrated {
				rebuilt[k] = v
			}
			s.hydrated = rebuilt
		}
		return
	}
	for i := start; i < end; i++ {
		if card, ok := byID[s.items[i].ID]; ok {
			s.items[i] = card
		}
	}
	for _, drop := range evictedPages {
		dropStart := drop * WorkspacePageSize
		dropEnd := min(dropStart+WorkspacePageSize, n)
		for i := dropStart; i < dropEnd; i++ {
			s.items[i] = WorkspaceSummary(s.items[i])
		}
	}
}

func (s *WorkspaceStore) ApplyItemUpdate(updated core.Item) int {
	if s == nil || updated.ID == "" {
		return -1
	}
	idx := s.IndexOf(updated.ID)
	if idx < 0 {
		return -1
	}
	if s.compact != nil {
		s.compact.UpdateEntryFromItem(idx, updated)
		if s.hydrated == nil {
			s.hydrated = make(map[int]core.Item, WorkspacePageSize)
		}
		s.hydrated[idx] = updated
		return idx
	}
	s.totalSize += updated.Size - s.items[idx].Size
	s.items[idx] = updated
	return idx
}

func (s *WorkspaceStore) AppendItems(extra []core.Item) {
	if s == nil || len(extra) == 0 || s.compact != nil {
		return
	}
	for i := range extra {
		s.totalSize += extra[i].Size
	}
	s.items = append(s.items, extra...)
	s.idxMu.Lock()
	s.itemsIdx = nil
	s.idxMu.Unlock()
}

func (s *WorkspaceStore) IDsSlice() []string {
	if s == nil {
		return nil
	}
	if s.compact != nil {
		return s.compact.IDsSlice()
	}
	out := make([]string, len(s.items))
	for i := range s.items {
		out[i] = s.items[i].ID
	}
	return out
}

func (s *WorkspaceStore) Slice(start, end int) []core.Item {
	if s == nil {
		return nil
	}
	n := s.Len()
	if start < 0 {
		start = 0
	}
	if end > n {
		end = n
	}
	if start >= end {
		return nil
	}
	if s.compact == nil {
		return slices.Clone(s.items[start:end])
	}
	out := make([]core.Item, end-start)
	for i := start; i < end; i++ {
		out[i-start] = s.ItemAt(i)
	}
	return out
}

func (s *WorkspaceStore) TrimEphemeral() {
	if s == nil {
		return
	}
	if s.compact != nil {
		s.compact.TrimHashIndex()
	}
	s.idxMu.Lock()
	s.itemsIdx = nil
	s.idxMu.Unlock()
}

func (s *WorkspaceStore) RawItems() []core.Item {
	if s == nil {
		return nil
	}
	if s.compact == nil {
		return s.items
	}
	return s.Slice(0, s.Len())
}

func FetchWorkspaceStore(svc *core.Service, req WorkspaceRequest) (*WorkspaceStore, int, int64, *core.Item, error) {
	if svc == nil {
		return &WorkspaceStore{}, 0, 0, nil, nil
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
			return &WorkspaceStore{}, 0, 0, active, err
		}
		items, err := svc.GetWorkspaceCards(recentIDs)
		if err != nil {
			return &WorkspaceStore{}, 0, 0, active, err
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
		return NewWorkspaceStoreFromItems(ordered), len(ordered), totalSize, active, nil
	}

	compact, err := svc.QueryWorkspaceCompactIndexContext(req.Context, req.Query, req.Sort, req.Scope, req.Unrated, req.Trash)
	if err != nil || compact == nil {
		return &WorkspaceStore{}, 0, 0, nil, err
	}
	if !req.Trash {
		compact.ApplyVariantGrouping(req.Expanded, req.VariantMode)
	}
	total := compact.Len()
	totalSize := compact.TotalSize()

	var firstCards []core.Item
	if total > 0 {
		firstCount := min(WorkspacePageSize, total)
		ids := make([]string, firstCount)
		for i := range firstCount {
			ids[i] = compact.IDAt(i)
		}
		cards, cardErr := svc.GetWorkspaceCards(ids)
		if cardErr != nil {
			return &WorkspaceStore{}, 0, 0, nil, cardErr
		}
		firstCards = cards
	}
	var active *core.Item
	if req.ActiveID != "" {
		active, _ = svc.GetItem(req.ActiveID)
	}
	return NewWorkspaceStoreFromCompact(compact, firstCards), total, totalSize, active, nil
}
