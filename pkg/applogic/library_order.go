package applogic

import (
	"path/filepath"
	"strings"

	"bowerbird/core"
)

func LibraryDisplayName(path string) string {
	base := filepath.Base(strings.TrimRight(path, `/\`))
	if strings.HasSuffix(strings.ToLower(base), ".library") {
		base = base[:len(base)-len(".library")]
	}
	if base == "" || base == "." {
		return path
	}
	return base
}

func LibraryRefName(ref core.LibraryRef) string {
	if strings.TrimSpace(ref.Name) != "" {
		return ref.Name
	}
	return LibraryDisplayName(ref.Path)
}

func OrderLibraryRefs(recent []core.LibraryRef, active *core.LibraryInfo, order []string) ([]core.LibraryRef, []string) {
	refs := make([]core.LibraryRef, 0, len(recent)+1)
	seen := make(map[string]bool, len(recent)+1)
	add := func(ref core.LibraryRef) {
		if ref.ID == "" || seen[ref.ID] {
			return
		}
		seen[ref.ID] = true
		refs = append(refs, ref)
	}
	for _, ref := range recent {
		add(ref)
	}
	if active != nil {
		add(core.LibraryRef{
			ID:   active.ID,
			Path: active.Path,
			Name: active.Name,
			Icon: active.Icon,
		})
	}

	if len(order) > 0 {
		byID := make(map[string]core.LibraryRef, len(refs))
		for _, ref := range refs {
			byID[ref.ID] = ref
		}
		ordered := make([]core.LibraryRef, 0, len(refs))
		used := make(map[string]bool, len(refs))
		for _, id := range order {
			if ref, ok := byID[id]; ok && !used[id] {
				ordered = append(ordered, ref)
				used[id] = true
			}
		}
		for _, ref := range refs {
			if !used[ref.ID] {
				ordered = append(ordered, ref)
			}
		}
		refs = ordered
	}

	ids := make([]string, len(refs))
	for i, ref := range refs {
		ids[i] = ref.ID
	}
	return refs, ids
}

func FilterLibraryRefs(all []core.LibraryRef, activeID, query string) []core.LibraryRef {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return all
	}
	visible := make([]core.LibraryRef, 0, len(all))
	for _, ref := range all {
		isActive := activeID != "" && ref.ID == activeID
		if isActive ||
			strings.Contains(strings.ToLower(LibraryRefName(ref)), q) ||
			strings.Contains(strings.ToLower(ref.Path), q) {
			visible = append(visible, ref)
		}
	}
	return visible
}

func ReorderLibraryIDs(ids []string, rows []int, to int) []string {
	if len(ids) == 0 || len(rows) == 0 {
		return append([]string(nil), ids...)
	}
	moving := make(map[int]bool, len(rows))
	movingIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		if row < 0 || row >= len(ids) || moving[row] {
			continue
		}
		moving[row] = true
		movingIDs = append(movingIDs, ids[row])
	}
	if len(movingIDs) == 0 {
		return append([]string(nil), ids...)
	}

	insertAt := 0
	for i := 0; i < to && i < len(ids); i++ {
		if !moving[i] {
			insertAt++
		}
	}
	remaining := make([]string, 0, len(ids)-len(movingIDs))
	for i, id := range ids {
		if !moving[i] {
			remaining = append(remaining, id)
		}
	}
	next := make([]string, 0, len(ids))
	next = append(next, remaining[:insertAt]...)
	next = append(next, movingIDs...)
	next = append(next, remaining[insertAt:]...)
	return next
}
