package nsapp

import (
	"slices"
	"sort"

	"bowerbird/core"

	"github.com/nsgo-dev/nsgo/ui"
)

type variantGroupSortState struct {
	Mode        string
	Desc        bool
	ManualOrder []string
}

func (w *Workspace) syncPreviewIndexForItem(active *core.Item, items []core.Item) {
	if w == nil || w.previewOpen == nil || !w.previewOpen.Get() || active == nil || len(items) == 0 {
		return
	}
	coverID := active.ID
	if active.VariantOf != "" {
		coverID = active.VariantOf
	}
	if idx := w.indexOfItem(coverID, items); idx >= 0 && w.previewIndex.Get() != idx {
		w.previewIndex.Set(idx)
	}
}

// CurrentPreviewItem returns the item currently shown in the preview stage,
// resolving any selected page inside a grouped item before falling back to
// the workspace item at previewIndex.
func (w *Workspace) CurrentPreviewItem() core.Item {
	if w == nil {
		return core.Item{}
	}
	if w.previewVariantID != nil {
		if vid := w.previewVariantID.Get(); vid != "" {
			if active := w.activeItem.Get(); active != nil && active.ID == vid {
				if active.FilePath == "" && w.svc != nil {
					if loaded, err := w.svc.GetItem(vid); err == nil && loaded != nil {
						return *loaded
					}
				}
				return *active
			}
			if vp := w.variantPrimary.Get(); vp != nil && vp.ID == vid {
				if vp.FilePath == "" && w.svc != nil {
					if loaded, err := w.svc.GetItem(vid); err == nil && loaded != nil {
						return *loaded
					}
				}
				return *vp
			}
			for _, vr := range w.variantItems.Get() {
				if vr.ID == vid {
					if vr.FilePath == "" && w.svc != nil {
						if loaded, err := w.svc.GetItem(vid); err == nil && loaded != nil {
							return *loaded
						}
					}
					return vr
				}
			}
			if w.svc != nil {
				if loaded, err := w.svc.GetItem(vid); err == nil && loaded != nil {
					return *loaded
				}
			}
		}
	}
	return hydratePreviewItem(w, w.previewIndex.Get())
}

// EnsureVariantGroupLoaded ensures variantPrimary/variantItems hold the page
// group for item when item belongs to one.
func (w *Workspace) EnsureVariantGroupLoaded(item core.Item) (*core.Item, []core.Item) {
	if w == nil || item.ID == "" || (len(item.Variants) == 0 && item.VariantOf == "") {
		return nil, nil
	}
	if vp := w.variantPrimary.Get(); vp != nil {
		rootID := item.ID
		if item.VariantOf != "" {
			rootID = item.VariantOf
		}
		if vp.ID == rootID || vp.ID == item.ID {
			return vp, w.variantItems.Get()
		}
		for _, v := range w.variantItems.Get() {
			if v.ID == item.ID {
				return vp, w.variantItems.Get()
			}
		}
	}
	w.LoadVariantGroup(item.ID)
	return w.variantPrimary.Get(), w.variantItems.Get()
}

// PreviewPagesForItem returns the ordered pages (primary followed by variants)
// for a multi-page preview item, or nil if the item is single-page or unloaded.
func (w *Workspace) PreviewPagesForItem(item core.Item) []core.Item {
	if len(item.Variants) == 0 && item.VariantOf == "" {
		return nil
	}
	primary, variants := w.EnsureVariantGroupLoaded(item)
	if primary == nil {
		return nil
	}
	all := make([]core.Item, 0, 1+len(variants))
	all = append(all, *primary)
	all = append(all, variants...)
	if len(all) <= 1 {
		return nil
	}
	return all
}

// SelectOrPreviewVariant activates page v in the Inspector and, when preview is
// open, switches the preview stage to display v.
func (w *Workspace) SelectOrPreviewVariant(v core.Item) {
	if w == nil || v.ID == "" {
		return
	}
	vCopy := v
	if vCopy.FilePath == "" && w.svc != nil {
		if loaded, err := w.svc.GetItem(vCopy.ID); err == nil && loaded != nil {
			vCopy = *loaded
		}
	}
	w.activeItem.Set(&vCopy)
	w.EnsureVariantGroupLoaded(vCopy)

	if w.previewOpen != nil && w.previewOpen.Get() {
		if w.previewVariantID != nil {
			w.previewVariantID.Set(vCopy.ID)
		}
		if w.previewZoom != nil {
			w.previewZoom.Set(1.0)
		}
		if ctrl := w.previewController(); ctrl != nil {
			ctrl.Reset()
		}
		w.RecordUsed(vCopy.ID)
		return
	}

	// If the variant is currently visible in the gallery, select it as well.
	items := w.items.Get()
	if idx := w.indexOfItem(vCopy.ID, items); idx >= 0 {
		w.setSelectedIDs([]string{vCopy.ID})
		w.selectedAnchor.Set(idx)
	}
}

// StepPreviewPage switches to the previous or next page of a multi-page item
// while preview is open, returning true when a page switch occurred.
func (w *Workspace) StepPreviewPage(delta int) bool {
	if w == nil || w.previewOpen == nil || !w.previewOpen.Get() || len(w.items.Get()) == 0 {
		return false
	}
	item := w.CurrentPreviewItem()
	pages := w.PreviewPagesForItem(item)
	if len(pages) <= 1 {
		return false
	}
	curIdx := 0
	for i := range pages {
		if pages[i].ID == item.ID {
			curIdx = i
			break
		}
	}
	next := (curIdx + delta) % len(pages)
	if next < 0 {
		next += len(pages)
	}
	w.SelectOrPreviewVariant(pages[next])
	return true
}

// SetPrimaryVariant promotes newPrimaryID to be the cover of parentID's page
// group and keeps both preview and inspector synced.
func (w *Workspace) SetPrimaryVariant(parentID, newPrimaryID string) {
	if w == nil || w.svc == nil || parentID == "" || newPrimaryID == "" {
		return
	}
	updated, err := w.svc.SetPrimaryVariant(parentID, newPrimaryID)
	if err != nil {
		w.Toast(ui.ToastError, err.Error())
		return
	}
	if w.expandedVariants != nil {
		cur := w.expandedVariants.Get()
		if cur[parentID] {
			next := make(map[string]bool, len(cur))
			for k, v := range cur {
				if k != parentID {
					next[k] = v
				}
			}
			w.expandedVariants.Set(next)
		}
	}
	if updated != nil {
		cp := *updated
		w.activeItem.Set(&cp)
		w.setSelectedIDs([]string{updated.ID})
		w.LoadVariantGroup(updated.ID)
		if w.previewOpen != nil && w.previewOpen.Get() && w.previewVariantID != nil {
			w.previewVariantID.Set(updated.ID)
		}
	}
	if w.host != nil {
		w.Toast(ui.ToastSuccess, w.host.Translator().T("variants.primaryUpdated"))
	}
	w.RefreshAll()
}

// UnlinkVariant detaches variantID from parentID's page group.
func (w *Workspace) UnlinkVariant(parentID, variantID string) {
	if w == nil || w.svc == nil || parentID == "" || variantID == "" {
		return
	}
	updated, err := w.svc.UnlinkVariant(parentID, variantID)
	if err != nil {
		w.Toast(ui.ToastError, err.Error())
		return
	}
	if updated != nil {
		if w.previewOpen != nil && w.previewOpen.Get() && w.previewVariantID != nil && w.previewVariantID.Get() == variantID {
			w.previewVariantID.Set(updated.ID)
			cp := *updated
			w.activeItem.Set(&cp)
		} else if active := w.activeItem.Get(); active != nil && active.ID == updated.ID {
			cp := *updated
			w.activeItem.Set(&cp)
		} else if active != nil && active.ID == variantID {
			cp := *updated
			w.activeItem.Set(&cp)
		}
		w.LoadVariantGroup(updated.ID)
	}
	if w.host != nil {
		w.Toast(ui.ToastSuccess, w.host.Translator().T("variants.unlinked"))
	}
	w.RefreshAll()
}

func (w *Workspace) setVariantGroupSortState(primaryID string, st variantGroupSortState) {
	if w == nil || primaryID == "" {
		return
	}
	w.mu.Lock()
	if w.variantGroupSort == nil {
		w.variantGroupSort = make(map[string]variantGroupSortState)
	}
	w.variantGroupSort[primaryID] = st
	w.mu.Unlock()
}

// VariantGroupSortStateFor returns the remembered sort mode and direction for primaryID.
func (w *Workspace) VariantGroupSortStateFor(primaryID string) (mode string, desc bool) {
	if w == nil || primaryID == "" {
		return "manual", false
	}
	w.mu.Lock()
	st, ok := w.variantGroupSort[primaryID]
	w.mu.Unlock()
	if ok && st.Mode != "" {
		return st.Mode, st.Desc
	}
	return "manual", false
}

func variantGroupItemIDs(all []core.Item) []string {
	ids := make([]string, len(all))
	for i, it := range all {
		ids[i] = it.ID
	}
	return ids
}

// ReorderVariantPages persists orderedIDs as the manual page order for parentID.
func (w *Workspace) ReorderVariantPages(parentID string, orderedIDs []string) {
	w.ReorderVariantPagesWithSort(parentID, orderedIDs, variantGroupSortState{
		Mode:        "manual",
		Desc:        false,
		ManualOrder: slices.Clone(orderedIDs),
	})
}

// ReorderVariantPagesWithSort persists orderedIDs and records sortState for the group.
func (w *Workspace) ReorderVariantPagesWithSort(parentID string, orderedIDs []string, sortState variantGroupSortState) {
	if w == nil || parentID == "" || len(orderedIDs) == 0 {
		return
	}
	w.setVariantGroupSortState(parentID, sortState)
	if w.svc == nil {
		return
	}
	updated, err := w.svc.ReorderVariants(parentID, orderedIDs)
	if err != nil {
		w.Toast(ui.ToastError, err.Error())
		return
	}
	if w.expandedVariants != nil {
		cur := w.expandedVariants.Get()
		if cur[parentID] {
			next := make(map[string]bool, len(cur))
			for k, v := range cur {
				if k != parentID {
					next[k] = v
				}
			}
			w.expandedVariants.Set(next)
		}
	}
	if updated != nil {
		if updated.ID != parentID {
			w.mu.Lock()
			if st, ok := w.variantGroupSort[parentID]; ok {
				if w.variantGroupSort == nil {
					w.variantGroupSort = make(map[string]variantGroupSortState)
				}
				w.variantGroupSort[updated.ID] = st
				delete(w.variantGroupSort, parentID)
			}
			w.mu.Unlock()
		}
		targetID := updated.ID
		if w.previewOpen != nil && w.previewOpen.Get() && w.previewVariantID != nil {
			curVID := w.previewVariantID.Get()
			if curVID != "" && slices.Contains(orderedIDs, curVID) {
				targetID = curVID
			} else {
				w.previewVariantID.Set(updated.ID)
			}
		}
		if loaded, lErr := w.svc.GetItem(targetID); lErr == nil && loaded != nil {
			cp := *loaded
			w.activeItem.Set(&cp)
		} else {
			cp := *updated
			w.activeItem.Set(&cp)
		}
		w.setSelectedIDs([]string{updated.ID})
		w.LoadVariantGroup(updated.ID)
	}
	if w.host != nil {
		w.Toast(ui.ToastSuccess, w.host.Translator().T("variants.orderUpdated"))
	}
	w.RefreshAll()
}

// SwitchVariantGroupToManual restores manual page ordering for parentID.
func (w *Workspace) SwitchVariantGroupToManual(parentID string) {
	if w == nil || parentID == "" {
		return
	}
	w.mu.Lock()
	st := w.variantGroupSort[parentID]
	w.mu.Unlock()
	manualOrder := slices.Clone(st.ManualOrder)
	nextState := variantGroupSortState{
		Mode:        "manual",
		Desc:        false,
		ManualOrder: manualOrder,
	}
	if len(manualOrder) > 1 && w.svc != nil {
		w.ReorderVariantPagesWithSort(parentID, manualOrder, nextState)
		return
	}
	w.setVariantGroupSortState(parentID, nextState)
	if w.host != nil {
		w.Toast(ui.ToastInfo, w.host.Translator().T("variants.sortManual"))
	}
	w.RefreshWorkspace()
}

// SortVariantGroupAlphanumeric sorts pages in parentID's group using natural alphanumeric order.
func (w *Workspace) SortVariantGroupAlphanumeric(parentID string, desc bool) {
	if w == nil || w.svc == nil || parentID == "" {
		return
	}
	primary, variants, err := w.svc.GetVariantGroup(parentID)
	if err != nil || primary == nil {
		return
	}
	all := make([]core.Item, 0, 1+len(variants))
	all = append(all, *primary)
	all = append(all, variants...)
	if len(all) <= 1 {
		return
	}
	w.mu.Lock()
	st := w.variantGroupSort[primary.ID]
	w.mu.Unlock()
	manualOrder := st.ManualOrder
	if st.Mode != "name" || len(manualOrder) == 0 {
		manualOrder = variantGroupItemIDs(all)
	}
	sort.SliceStable(all, func(i, j int) bool {
		nameI := all[i].Name
		nameJ := all[j].Name
		if nameI != nameJ {
			if desc {
				return core.NaturalLess(nameJ, nameI)
			}
			return core.NaturalLess(nameI, nameJ)
		}
		if desc {
			return all[j].ID < all[i].ID
		}
		return all[i].ID < all[j].ID
	})
	orderedIDs := variantGroupItemIDs(all)
	w.ReorderVariantPagesWithSort(primary.ID, orderedIDs, variantGroupSortState{
		Mode:        "name",
		Desc:        desc,
		ManualOrder: manualOrder,
	})
}

// ReverseVariantGroupOrder reverses the current page order of parentID's group.
func (w *Workspace) ReverseVariantGroupOrder(parentID string) {
	if w == nil || w.svc == nil || parentID == "" {
		return
	}
	primary, variants, err := w.svc.GetVariantGroup(parentID)
	if err != nil || primary == nil {
		return
	}
	all := make([]core.Item, 0, 1+len(variants))
	all = append(all, *primary)
	all = append(all, variants...)
	if len(all) <= 1 {
		return
	}
	orderedIDs := make([]string, len(all))
	for i := range all {
		orderedIDs[i] = all[len(all)-1-i].ID
	}
	w.mu.Lock()
	st := w.variantGroupSort[primary.ID]
	w.mu.Unlock()
	if st.Mode == "name" {
		st.Desc = !st.Desc
	} else {
		st.Mode = "manual"
		st.Desc = !st.Desc
		st.ManualOrder = slices.Clone(orderedIDs)
	}
	w.ReorderVariantPagesWithSort(primary.ID, orderedIDs, st)
}

// ToggleVariantGroupOrder flips ascending/descending order for primaryID's group.
func (w *Workspace) ToggleVariantGroupOrder(parentID string, all []core.Item) {
	if len(all) <= 1 {
		return
	}
	mode, desc := w.VariantGroupSortStateFor(parentID)
	if mode == "name" {
		w.SortVariantGroupAlphanumeric(parentID, !desc)
		return
	}
	w.ReverseVariantGroupOrder(parentID)
}

// MoveVariantPage moves itemID by delta slots inside its page group.
func (w *Workspace) MoveVariantPage(primaryID string, all []core.Item, itemID string, delta int) {
	if len(all) <= 1 || itemID == "" {
		return
	}
	for i, it := range all {
		if it.ID == itemID {
			w.MoveVariantPageToPosition(primaryID, all, itemID, i+delta)
			return
		}
	}
}

// MoveVariantPageToEdge moves itemID to the beginning (cover) or end of its page group.
func (w *Workspace) MoveVariantPageToEdge(primaryID string, all []core.Item, itemID string, toStart bool) {
	if len(all) <= 1 || itemID == "" {
		return
	}
	orderedIDs := make([]string, 0, len(all))
	for _, it := range all {
		if it.ID != itemID {
			orderedIDs = append(orderedIDs, it.ID)
		}
	}
	if toStart {
		orderedIDs = append([]string{itemID}, orderedIDs...)
	} else {
		orderedIDs = append(orderedIDs, itemID)
	}
	w.ReorderVariantPages(primaryID, orderedIDs)
}

// MoveVariantPageToPosition moves itemID to targetIdx inside all and persists the order.
func (w *Workspace) MoveVariantPageToPosition(primaryID string, all []core.Item, itemID string, targetIdx int) {
	if len(all) <= 1 || itemID == "" || targetIdx < 0 || targetIdx >= len(all) {
		return
	}
	curIdx := -1
	for i, it := range all {
		if it.ID == itemID {
			curIdx = i
			break
		}
	}
	if curIdx < 0 || curIdx == targetIdx {
		return
	}
	remaining := make([]string, 0, len(all)-1)
	for _, it := range all {
		if it.ID != itemID {
			remaining = append(remaining, it.ID)
		}
	}
	finalIDs := make([]string, 0, len(all))
	finalIDs = append(finalIDs, remaining[:targetIdx]...)
	finalIDs = append(finalIDs, itemID)
	finalIDs = append(finalIDs, remaining[targetIdx:]...)
	w.ReorderVariantPages(primaryID, finalIDs)
}
