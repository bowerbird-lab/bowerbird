package applogic

import "bowerbird/core"

type PendingDelete struct {
	IDs         []string
	FolderIDs   []string
	FolderNames []string
}

type FolderDeletePlan struct {
	UnlinkIDs []string
	TrashIDs  []string
}

type PendingFolderDelete struct {
	Plan  FolderDeletePlan
	Scope []string
}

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
