package applogic

import "bowerbird/core"

// PendingDelete captures a delete confirmation target before background refreshes
// replace the active item slice.
type PendingDelete struct {
	IDs         []string
	FolderIDs   []string
	FolderNames []string
}

// FolderDeletePlan splits a folder-view selection into items that only lose their
// current folder link and items whose sole folder membership is the current scope
// (which move to the trash).
type FolderDeletePlan struct {
	UnlinkIDs []string
	TrashIDs  []string
}

// PendingFolderDelete retains a planned folder-view delete operation across
// modal confirmation.
type PendingFolderDelete struct {
	Plan  FolderDeletePlan
	Scope []string
}

// PlanFolderDelete partitions items being deleted from folder scope into items
// that remain in other folders (unlink) vs. items whose last folder is scope (trash).
func PlanFolderDelete(items []core.Item, scope []string) FolderDeletePlan {
	inScope := make(map[string]bool, len(scope))
	for _, folderID := range scope {
		if folderID != "" {
			inScope[folderID] = true
		}
	}

	var plan FolderDeletePlan
	for _, item := range items {
		if len(item.Folders) == 0 {
			continue
		}
		matched := 0
		for _, folderID := range item.Folders {
			if inScope[folderID] {
				matched++
			}
		}
		if matched == 0 {
			continue
		}
		if matched == len(item.Folders) {
			plan.TrashIDs = append(plan.TrashIDs, item.ID)
		} else {
			plan.UnlinkIDs = append(plan.UnlinkIDs, item.ID)
		}
	}
	return plan
}

// ItemFolderIDs returns unique folder IDs referenced by items in deterministic order.
func ItemFolderIDs(items []core.Item) []string {
	seen := make(map[string]bool)
	out := make([]string, 0)
	for _, item := range items {
		for _, folderID := range item.Folders {
			if folderID != "" && !seen[folderID] {
				seen[folderID] = true
				out = append(out, folderID)
			}
		}
	}
	return out
}

// FolderNamesForIDs resolves folder IDs into display names in folder tree order.
func FolderNamesForIDs(folders []core.Folder, ids []string) []string {
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id != "" {
			wanted[id] = true
		}
	}
	seen := make(map[string]bool, len(ids))
	out := make([]string, 0, len(ids))
	for _, folder := range FlattenFolders(folders) {
		if wanted[folder.ID] && !seen[folder.ID] {
			seen[folder.ID] = true
			out = append(out, folder.Name)
		}
	}
	for _, id := range ids {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
