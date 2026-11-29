// Package applogic provides pure-Go desktop workspace logic shared across UI
// frontends (NSGo desktop and legacy mygo) with zero GUI framework coupling.
package applogic

import "bowerbird/core"

// FilterFolderOption pairs a folder ID with its breadcrumb hierarchy label.
type FilterFolderOption struct {
	ID   string
	Name string
}

// FolderIndex pre-computes lookup maps and hierarchical display options from a
// library's folder list so large trees (500+ folders) resolve scopes without
// repeated queries or recursion on every frame.
type FolderIndex struct {
	Source    *core.Folder
	SourceLen int
	All       []core.Folder
	Roots     []core.Folder
	ByID      map[string]core.Folder
	Children  map[string][]core.Folder
	Options   []FilterFolderOption
}

// FlattenFolders returns a folder tree's roots and all descendants in depth-first order.
func FlattenFolders(folders []core.Folder) []core.Folder {
	out := make([]core.Folder, 0, len(folders))
	var walk func([]core.Folder)
	walk = func(list []core.Folder) {
		for _, f := range list {
			out = append(out, f)
			walk(f.Children)
		}
	}
	walk(folders)
	return out
}

// NewFolderIndex indexes folders into flat lookup maps, parent-child adjacency
// lists, roots, and "A / B" option labels.
func NewFolderIndex(folders []core.Folder) *FolderIndex {
	index := &FolderIndex{SourceLen: len(folders)}
	if len(folders) > 0 {
		index.Source = &folders[0]
	}
	index.All = FlattenFolders(folders)
	index.ByID = make(map[string]core.Folder, len(index.All))
	index.Children = make(map[string][]core.Folder)
	for _, folder := range index.All {
		if _, exists := index.ByID[folder.ID]; !exists {
			index.ByID[folder.ID] = folder
		}
		index.Children[folder.ParentID] = append(index.Children[folder.ParentID], folder)
	}
	for _, folder := range index.All {
		if _, exists := index.ByID[folder.ParentID]; folder.ParentID == "" || !exists {
			index.Roots = append(index.Roots, folder)
		}
	}
	var walkOptions func([]core.Folder, string)
	walkOptions = func(list []core.Folder, prefix string) {
		for _, folder := range list {
			name := folder.Name
			if prefix != "" {
				name = prefix + " / " + name
			}
			index.Options = append(index.Options, FilterFolderOption{ID: folder.ID, Name: name})
			walkOptions(folder.Children, name)
		}
	}
	walkOptions(folders, "")
	return index
}

// ScopeIDs returns the target folder ID and, when includeSubs is true, all
// descendant folder IDs recursively so nested subfolder trees work cleanly.
func (index *FolderIndex) ScopeIDs(rootID string, includeSubs bool) []string {
	if rootID == "" {
		return nil
	}
	if !includeSubs || index == nil {
		return []string{rootID}
	}
	ids := make([]string, 0, 8)
	seen := make(map[string]bool, 8)
	queue := []string{rootID}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur == "" || seen[cur] {
			continue
		}
		seen[cur] = true
		ids = append(ids, cur)
		for _, child := range index.Children[cur] {
			if !seen[child.ID] {
				queue = append(queue, child.ID)
			}
		}
	}
	return ids
}

// PreviewGroups returns one-folder groups for all immediate child folders of parentID.
func (index *FolderIndex) PreviewGroups(parentID string) [][]string {
	if index == nil {
		return nil
	}
	children := index.Children[parentID]
	groups := make([][]string, len(children))
	for i, child := range children {
		groups[i] = []string{child.ID}
	}
	return groups
}

// PathOf returns the hierarchical "A / B" label for id, or "" if missing.
func (index *FolderIndex) PathOf(id string) string {
	if index == nil || id == "" {
		return ""
	}
	for _, opt := range index.Options {
		if opt.ID == id {
			return opt.Name
		}
	}
	return ""
}

// CanNest reports whether folderID can be moved under parentID without cycles.
func (index *FolderIndex) CanNest(folderID, parentID string) bool {
	if index == nil || folderID == "" || folderID == parentID {
		return false
	}
	for remaining := len(index.ByID) + 1; remaining > 0; remaining-- {
		if parentID == "" {
			return true
		}
		if parentID == folderID {
			return false
		}
		parent, exists := index.ByID[parentID]
		if !exists {
			return true
		}
		parentID = parent.ParentID
	}
	return false
}
