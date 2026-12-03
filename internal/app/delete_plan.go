package app

import (
	"bowerbird/core"
	"bowerbird/pkg/applogic"
)

// pendingDelete holds the selection a delete dialog is checking. Capturing it
// keeps the dialog stable while the background refresh after a previous action
// may replace a.items.
type pendingDelete struct {
	ids         []string
	folderIDs   []string
	folderNames []string
}

// pendingFolderDelete is the folder-view warning for items that would leave the
// library because the current folder is their last one. The plan is captured so
// confirming acts on exactly the selection the dialog described.
type pendingFolderDelete struct {
	plan  folderDeletePlan
	scope []string
}

// folderDeletePlan splits a folder-view selection into the items that can
// simply lose the current folder link and the items whose last folder is the
// current one, which therefore have to leave for the trash.
type folderDeletePlan struct {
	unlinkIDs []string
	trashIDs  []string
}

func planFolderDelete(items []core.Item, scope []string) folderDeletePlan {
	p := applogic.PlanFolderDelete(items, scope)
	return folderDeletePlan{unlinkIDs: p.UnlinkIDs, trashIDs: p.TrashIDs}
}

func itemFolderIDs(items []core.Item) []string {
	return applogic.ItemFolderIDs(items)
}

func folderNamesForIDs(folders []core.Folder, ids []string) []string {
	return applogic.FolderNamesForIDs(folders, ids)
}
