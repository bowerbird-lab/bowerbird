package applogic

import (
	"slices"

	"bowerbird/core"
)

// DragItemIDs returns the item IDs a drag anchored at anchorID carries: the
// whole selection in gallery order when anchorID is part of a multi-selection,
// otherwise just anchorID.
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
