package applogic

// HistoryEntry records one navigable workspace snapshot.
type HistoryEntry struct {
	Nav        string
	FolderID   string
	Query      string
	Filters    Filters
	SortOrder  string
	SelectedID string
}

// HistoryStack stores up to 100 workspace navigation stops with back/forward traversal.
type HistoryStack struct {
	entries []HistoryEntry
	cursor  int
}

// NewHistoryStack creates an initialized empty history stack.
func NewHistoryStack() *HistoryStack {
	return &HistoryStack{cursor: -1}
}

// Clear discards all recorded navigation entries.
func (h *HistoryStack) Clear() {
	h.entries = nil
	h.cursor = -1
}

// Record appends entry if it differs from the current snapshot, truncating any
// forward branch when navigating after stepping back.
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

// CanBack reports whether stepping backward is possible.
func (h *HistoryStack) CanBack() bool {
	return h.cursor > 0 && len(h.entries) > 1
}

// CanForward reports whether stepping forward is possible.
func (h *HistoryStack) CanForward() bool {
	return h.cursor >= 0 && h.cursor+1 < len(h.entries)
}

// Step moves the cursor by delta (-1 back, +1 forward) and returns a deep copy
// of the target snapshot when valid.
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
