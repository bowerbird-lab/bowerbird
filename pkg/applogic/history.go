package applogic

type HistoryEntry struct {
	Nav        string
	FolderID   string
	Query      string
	Filters    Filters
	SortOrder  string
	SelectedID string
}

type HistoryStack struct {
	entries []HistoryEntry
	cursor  int
}

func NewHistoryStack() *HistoryStack {
	return &HistoryStack{cursor: -1}
}

func (h *HistoryStack) Clear() {
	h.entries = nil
	h.cursor = -1
}

func (h *HistoryStack) Record(entry HistoryEntry) {
	entry.Filters = CloneFilters(entry.Filters)
	if len(h.entries) > 0 && h.cursor >= 0 && h.cursor < len(h.entries) {
		cur := h.entries[h.cursor]
		if cur.Nav == entry.Nav && cur.FolderID == entry.FolderID &&
			cur.Query == entry.Query && cur.SortOrder == entry.SortOrder &&
			FiltersEqual(cur.Filters, entry.Filters) {
			return
		}
		h.entries = h.entries[:h.cursor+1]
	}
	h.entries = append(h.entries, entry)
	if len(h.entries) > 100 {
		h.entries = h.entries[len(h.entries)-100:]
	}
	h.cursor = len(h.entries) - 1
}

func (h *HistoryStack) CanBack() bool {
	return h.cursor > 0 && len(h.entries) > 1
}

func (h *HistoryStack) CanForward() bool {
	return h.cursor >= 0 && h.cursor+1 < len(h.entries)
}

func (h *HistoryStack) Step(delta int) (HistoryEntry, bool) {
	next := h.cursor + delta
	if next < 0 || next >= len(h.entries) {
		return HistoryEntry{}, false
	}
	h.cursor = next
	out := h.entries[next]
	out.Filters = CloneFilters(out.Filters)
	return out, true
}
