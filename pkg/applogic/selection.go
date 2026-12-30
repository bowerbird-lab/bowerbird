package applogic

import (
	"cmp"
	"slices"

	"bowerbird/core"
)

func DragItemIDsFromStore(anchorID string, selectedIDs []string, store *WorkspaceStore) []string {
	if anchorID == "" {
		return nil
	}
	if len(selectedIDs) <= 1 || !slices.Contains(selectedIDs, anchorID) {
		return []string{anchorID}
	}
	if store == nil || store.Len() == 0 {
		return []string{anchorID}
	}
	type indexedID struct {
		idx int
		id  string
	}
	seen := make(map[string]struct{}, len(selectedIDs))
	matched := make([]indexedID, 0, len(selectedIDs))
	for _, id := range selectedIDs {
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		if idx := store.IndexOf(id); idx >= 0 {
			matched = append(matched, indexedID{idx: idx, id: id})
		}
	}
	if len(matched) == 0 {
		return []string{anchorID}
	}
	slices.SortFunc(matched, func(a, b indexedID) int {
		return cmp.Compare(a.idx, b.idx)
	})
	ids := make([]string, len(matched))
	for i, m := range matched {
		ids[i] = m.id
	}
	return ids
}

func DragItemIDs(anchorID string, selectedIDs []string, items []core.Item) []string {
	if anchorID == "" {
		return nil
	}
	if len(selectedIDs) <= 1 || !slices.Contains(selectedIDs, anchorID) {
		return []string{anchorID}
	}
	selectedSet := make(map[string]bool, len(selectedIDs))
	for _, id := range selectedIDs {
		selectedSet[id] = true
	}
	ids := make([]string, 0, len(selectedIDs))
	for _, it := range items {
		if selectedSet[it.ID] {
			ids = append(ids, it.ID)
		}
	}
	if len(ids) == 0 {
		return []string{anchorID}
	}
	return ids
}
