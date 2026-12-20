package applogic

import (
	"slices"

	"bowerbird/core"
)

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
