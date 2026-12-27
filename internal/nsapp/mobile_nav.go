package nsapp

import "slices"

func (w *Workspace) CurrentMobilePage() string {
	if w == nil {
		return ""
	}
	if w.mobilePageStack != nil {
		stack := w.mobilePageStack.Get()
		if len(stack) > 0 {
			return stack[len(stack)-1]
		}
		return ""
	}
	if w.mobilePage != nil {
		return w.mobilePage.Get()
	}
	return ""
}

func (w *Workspace) MobilePageDepth() int {
	if w == nil {
		return 0
	}
	if w.mobilePageStack != nil {
		return len(w.mobilePageStack.Get())
	}
	if w.mobilePage != nil && w.mobilePage.Get() != "" {
		return 1
	}
	return 0
}

func (w *Workspace) CanPopMobilePage() bool {
	return w.MobilePageDepth() > 0
}

func (w *Workspace) PushMobilePage(name string) {
	if w == nil {
		return
	}
	if name == "" {
		w.CloseMobilePage("")
		return
	}
	w.CloseMobileSidebar()
	if w.mobilePageStack == nil {
		if w.mobilePage != nil {
			w.mobilePage.Set(name)
		}
		return
	}
	cur := w.mobilePageStack.GetUntracked()
	if len(cur) > 0 && cur[len(cur)-1] == name {
		return
	}
	next := make([]string, len(cur)+1)
	copy(next, cur)
	next[len(cur)] = name
	w.mobilePageStack.Set(next)
	if w.mobilePage != nil {
		w.mobilePage.Set(name)
	}
}

func (w *Workspace) PopMobilePage() bool {
	if w == nil {
		return false
	}
	if w.mobilePageStack == nil {
		if w.mobilePage != nil && w.mobilePage.GetUntracked() != "" {
			w.mobilePage.Set("")
			return true
		}
		return false
	}
	cur := w.mobilePageStack.GetUntracked()
	if len(cur) == 0 {
		if w.mobilePage != nil && w.mobilePage.GetUntracked() != "" {
			w.mobilePage.Set("")
			return true
		}
		return false
	}
	next := slices.Clone(cur[:len(cur)-1])
	w.mobilePageStack.Set(next)
	top := ""
	if len(next) > 0 {
		top = next[len(next)-1]
	}
	if w.mobilePage != nil {
		w.mobilePage.Set(top)
	}
	return true
}

func (w *Workspace) CloseMobilePage(name string) {
	if w == nil {
		return
	}
	if w.mobilePageStack == nil {
		if w.mobilePage != nil && (name == "" || w.mobilePage.GetUntracked() == name) {
			w.mobilePage.Set("")
		}
		return
	}
	if name == "" {
		w.mobilePageStack.Set(nil)
		if w.mobilePage != nil {
			w.mobilePage.Set("")
		}
		return
	}
	cur := w.mobilePageStack.GetUntracked()
	if len(cur) == 0 {
		return
	}
	next := make([]string, 0, len(cur))
	for _, entry := range cur {
		if entry != name {
			next = append(next, entry)
		}
	}
	if len(next) == len(cur) {
		return
	}
	w.mobilePageStack.Set(next)
	top := ""
	if len(next) > 0 {
		top = next[len(next)-1]
	}
	if w.mobilePage != nil {
		w.mobilePage.Set(top)
	}
}

func (w *Workspace) registerMobileSubpageBack(fn func() bool) func() {
	if w == nil || fn == nil {
		return func() {}
	}
	w.mobileSubpageBackToken++
	tok := w.mobileSubpageBackToken
	w.mobileSubpageBack = fn
	return func() {
		if w.mobileSubpageBackToken == tok {
			w.mobileSubpageBack = nil
		}
	}
}

func (w *Workspace) PopMobileRoute() bool {
	if w == nil {
		return false
	}
	if w.mobileSubpageBack != nil && w.mobileSubpageBack() {
		return true
	}
	return w.PopMobilePage()
}

func (w *Workspace) CanCloseMobilePreview() bool {
	if w == nil || w.previewOpen == nil || !w.previewOpen.Get() {
		return false
	}
	if w.IsSidebarOpen() || w.IsInspectorOpen() {
		return false
	}
	return w.CurrentMobilePage() == ""
}

func (w *Workspace) IsMobileLibrarySheetOpen() bool {
	return w != nil && w.mobileLibrarySheetOpen != nil && w.mobileLibrarySheetOpen.Get()
}

func (w *Workspace) SetMobileLibrarySheetOpen(open bool) {
	if w == nil || w.mobileLibrarySheetOpen == nil {
		return
	}
	w.mobileLibrarySheetOpen.Set(open)
	if open {
		w.RefreshAllPeerLibraries()
	}
}

func (w *Workspace) IsMobileSearchExpanded() bool {
	return w != nil && w.mobileSearchExpanded != nil && w.mobileSearchExpanded.Get()
}

func (w *Workspace) SetMobileSearchExpanded(expanded bool) {
	if w == nil || w.mobileSearchExpanded == nil {
		return
	}
	w.mobileSearchExpanded.Set(expanded)
}

func (w *Workspace) IsMobileSelectMode() bool {
	return w != nil && w.mobileSelectMode != nil && w.mobileSelectMode.Get()
}

func (w *Workspace) SetMobileSelectMode(on bool) {
	if w == nil || w.mobileSelectMode == nil {
		return
	}
	w.mobileSelectMode.Set(on)
	if !on && w.mobileBatchSheet != nil {
		w.mobileBatchSheet.Set("")
	}
}

func (w *Workspace) ExitMobileSelectMode() {
	if w == nil {
		return
	}
	if w.mobileBatchSheet != nil {
		w.mobileBatchSheet.Set("")
	}
	if w.mobileSelectMode != nil {
		w.mobileSelectMode.Set(false)
	}
	w.ClearSelection()
}

func (w *Workspace) MobileBatchSheet() string {
	if w == nil || w.mobileBatchSheet == nil {
		return ""
	}
	return w.mobileBatchSheet.Get()
}

func (w *Workspace) SetMobileBatchSheet(kind string) {
	if w == nil || w.mobileBatchSheet == nil {
		return
	}
	w.mobileBatchSheet.Set(kind)
}

func (w *Workspace) IsMobilePreviewChromeVisible() bool {
	if w == nil || w.mobilePreviewChromeVisible == nil {
		return true
	}
	return w.mobilePreviewChromeVisible.Get()
}

func (w *Workspace) SetMobilePreviewChromeVisible(visible bool) {
	if w == nil || w.mobilePreviewChromeVisible == nil {
		return
	}
	w.mobilePreviewChromeVisible.Set(visible)
}

func (w *Workspace) ToggleMobilePreviewChrome() {
	if w == nil || w.mobilePreviewChromeVisible == nil {
		return
	}
	w.mobilePreviewChromeVisible.Set(!w.mobilePreviewChromeVisible.Get())
}
