package nsapp

import (
	"fmt"
	"slices"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"github.com/owocc/bowerbird/shared/uikit"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderInspector(cx *nsgocore.Scope, host *Host, ws *Workspace) []nsgocore.Node {
	return []nsgocore.Node{
		ui.ScrollView{
			Style:        ui.FillRest,
			ContentStyle: nsgocore.Style{Padding: nsgocore.All(12), Gap: 12},
			Children: []nsgocore.Node{
				langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
					sel := ws.selectedIDs.Get()
					if len(sel) == 0 {
						return renderInspectorEmpty(cx, ws, tr)
					}
					if len(sel) > 1 {
						return renderInspectorMulti(cx, host, ws, tr, sel)
					}
					item := ws.activeItem.Get()
					if item == nil {
						return renderInspectorEmpty(cx, ws, tr)
					}
					return renderInspectorSingle(cx, host, ws, tr, item)
				}),
			},
		},
	}
}

func renderInspectorEmpty(cx *nsgocore.Scope, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	st := ws.stats.Get()
	var topColors []string
	if st != nil {
		topColors = st.TopColors
	}
	children := []nsgocore.Node{
		uikit.EmptyState(cx, lucide.Eye, tr.T("inspector.noSelection"), tr.T("inspector.noSelectionHint"), "", nil, "inspector-empty"),
	}
	if len(topColors) > 0 {
		children = append(children,
			uikit.SectionHeader(cx, tr.T("inspector.colorPalette"), nil),
			uikit.ColorSwatchBar(cx, topColors, func() string { return firstOrEmpty(ws.filters.Get().Colors) }, ws.ToggleColorFilter, "inspector-top-colors"),
		)
	}
	if st != nil {
		children = append(children,
			uikit.SectionHeader(cx, tr.T("inspector.classification"), nil),
			ui.Text(fmt.Sprintf("%s · %s", tr.Tf("inspector.totalItems", map[string]any{"count": st.Total}), uikit.FormatBytes(st.TotalSize)), 12, ui.Regular, colors.Muted),
		)
	}
	return nsgocore.View{Style: nsgocore.Style{Gap: 12}, Children: children}
}

func renderInspectorMulti(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle, sel []string) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	folderPopOpen := nsgocore.NewSignal(cx, false)
	batchTagDraft := nsgocore.NewSignal(cx, "")

	var totalBytes int64
	byID := make(map[string]core.Item)
	for _, it := range ws.items.Get() {
		byID[it.ID] = it
	}
	for _, id := range sel {
		if it, ok := byID[id]; ok {
			totalBytes += it.Size
		}
	}

	countTitle := tr.Tf("multiInspector.selectedCount_other", map[string]any{"count": len(sel)})
	if len(sel) == 1 {
		countTitle = tr.Tf("multiInspector.selectedCount_one", map[string]any{"count": 1})
	}

	opts := ws.FolderIndex().Options
	pickerOpts := make([]folderPickerOption, 0, len(opts))
	for _, fOpt := range opts {
		pickerOpts = append(pickerOpts, folderPickerOption{ID: fOpt.ID, Name: fOpt.Name})
	}

	children := []nsgocore.Node{
		ui.Text(countTitle, 15, ui.Semibold, colors.Text),
		ui.Text(fmt.Sprintf("%s: %s", tr.T("multiInspector.totalSize"), uikit.FormatBytes(totalBytes)), 12, ui.Regular, colors.Muted),
	}

	if picker := folderPickerPopover(cx, host, ws, folderPickerSpec{
		TestID:        "inspector-multi-folder",
		TriggerTestID: "inspector-multi-folder-btn",
		TriggerText:   tr.T("multiInspector.addToFolder"),
		Open:          folderPopOpen,
		Options:       pickerOpts,
		OnSelect: func(folderID string) {
			for _, id := range sel {
				_ = ws.svc.AddItemToFolder(id, folderID)
			}
			ws.RefreshAll()
		},
	}); picker != nil {
		children = append(children, picker)
	}

	children = append(children, appInput(inputSpec{
		TestID:      "inspector-multi-tag",
		Placeholder: tr.T("inspector.batchTags"),
		Value:       batchTagDraft.Get,
		OnChange:    batchTagDraft.Set,
		OnSubmit: func(v string) {
			trimmed := strings.TrimSpace(v)
			if trimmed == "" {
				return
			}
			for _, id := range sel {
				_ = ws.svc.AddTagToItem(id, trimmed)
			}
			batchTagDraft.Set("")
			ws.RefreshAll()
		},
	}))

	if ws.nav.Get() == NavTrash {
		children = append(children,
			fullWidthButton(ui.ButtonSecondary, "inspector-batch-restore", tr.T("multiInspector.restore"), nil, func() {
				_ = ws.svc.BatchRestoreFromTrash(sel)
				ws.ClearSelection()
				ws.RefreshAll()
			}),
			fullWidthButton(ui.ButtonDanger, "inspector-batch-delete", tr.T("multiInspector.deletePermanently"), lucide.Trash, func() {
				ws.RequestDeleteSelected()
			}),
		)
	} else {
		children = append(children,
			fullWidthButton(ui.ButtonOutline, "inspector-group-variants", tr.T("variants.groupSelected"), lucide.Layers, func() {
				ws.GroupSelectedAsVariants(sel[0])
			}),
			fullWidthButton(ui.ButtonDanger, "inspector-batch-trash", tr.T("multiInspector.moveToTrash"), lucide.Trash, func() {
				ws.RequestDeleteSelected()
			}),
		)
	}

	return nsgocore.View{
		TestID:   "inspector-multi",
		Style:    nsgocore.Style{Gap: 10},
		Children: children,
	}
}

func renderInspectorSingle(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle, item *core.Item) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	nameSignal := nsgocore.NewSignal(cx, item.Name)
	noteSignal := nsgocore.NewSignal(cx, item.Note)
	urlSignal := nsgocore.NewSignal(cx, item.URL)
	promptSignal := nsgocore.NewSignal(cx, item.Prompt)
	newTagSignal := nsgocore.NewSignal(cx, "")
	addFolderOpen := nsgocore.NewSignal(cx, false)

	imgPath := ItemImagePath(*item)
	var thumb nsgocore.Node
	if imgPath != "" {
		thumb = nsgocore.Image{
			Source:     nsgocore.Src(imgPath),
			ResizeMode: nsgocore.Contain,
			Style:      nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pt(180)},
		}
	} else {
		thumb = mediaPlaceholder(cx, MediaKind(*item), "", 28, 120, 8)
	}

	tagNodes := make([]nsgocore.Node, 0, len(item.Tags))
	for _, tag := range item.Tags {
		tName := tag
		tagNodes = append(tagNodes, uikit.TagChip(
			cx,
			tName,
			func() bool { return false },
			func() { ws.OpenTagFilter(tName) },
			func() {
				next := make([]string, 0, len(item.Tags))
				for _, cur := range item.Tags {
					if cur != tName {
						next = append(next, cur)
					}
				}
				_ = ws.svc.SetItemTags(item.ID, next)
				ws.RefreshAll()
			},
			"inspector-tag-"+tName,
		))
	}

	// Folders assigned to item
	folderIdx := ws.FolderIndex()
	_ = ws.folders.Get()
	folderChips := make([]nsgocore.Node, 0, len(item.Folders))
	for _, fid := range item.Folders {
		id := fid
		label := folderIdx.PathOf(id)
		if label == "" {
			if f, ok := folderIdx.ByID[id]; ok {
				label = f.Name
			} else {
				label = id
			}
		}
		folderChips = append(folderChips, uikit.FolderChip(
			cx,
			label,
			func() bool { return ws.nav.Get() == NavFolder && ws.folderID.Get() == id },
			func() { ws.Navigate(NavFolder, id) },
			func() {
				_ = ws.svc.RemoveItemFromFolder(item.ID, id)
				ws.RefreshAll()
			},
			"inspector-folder-"+id,
		))
	}
	var unassignedOpts []folderPickerOption
	for _, fOpt := range folderIdx.Options {
		if slices.Contains(item.Folders, fOpt.ID) {
			continue
		}
		unassignedOpts = append(unassignedOpts, folderPickerOption{ID: fOpt.ID, Name: fOpt.Name})
	}

	saveDetails := func() {
		if trimmedName := strings.TrimSpace(nameSignal.Get()); trimmedName != "" && trimmedName != item.Name {
			if renamed, err := ws.svc.RenameItem(item.ID, trimmedName); err != nil {
				ws.Toast(ui.ToastError, err.Error())
				return
			} else if renamed != nil {
				ws.activeItem.Set(renamed)
			}
		}
		updated, err := ws.svc.UpdateItemDetails(
			item.ID,
			noteSignal.Get(),
			urlSignal.Get(),
			item.Rating,
			promptSignal.Get(),
		)
		if err != nil {
			ws.Toast(ui.ToastError, err.Error())
			return
		}
		if updated != nil {
			ws.activeItem.Set(updated)
		}
		ws.RefreshWorkspace()
		ws.Toast(ui.ToastSuccess, tr.T("common.save"))
	}

	dims := uikit.FormatBytes(item.Size)
	if item.Width > 0 && item.Height > 0 {
		dims = fmt.Sprintf("%dx%d · %s", item.Width, item.Height, uikit.FormatBytes(item.Size))
	}

	compactRowStyle := nsgocore.Style{
		Direction:      nsgocore.Row,
		AlignItems:     nsgocore.AlignCenter,
		JustifyContent: nsgocore.JustifySpaceBetween,
		Padding:        nsgocore.Symmetric(4, 6),
		CornerRadius:   6,
		Gap:            4,
	}

	var heroDragStarted bool
	children := []nsgocore.Node{
		nsgocore.View{
			TestID: "inspector-hero",
			Style: nsgocore.Style{
				Width:        nsgocore.Pct(100),
				CornerRadius: 10,
				BorderCurve:  nsgocore.BorderCurveContinuous,
				Overflow:     nsgocore.Hidden,
			},
			StyleFunc: ui.Filled(colors.Inset),
			OnPan: func(ev nsgocore.PanEvent) {
				if ev.Phase == nsgocore.GestureBegan {
					heroDragStarted = true
					ws.StartItemDrag(item.ID)
				} else if ev.Phase == nsgocore.GestureEnded || ev.Phase == nsgocore.GestureCancelled {
					heroDragStarted = false
				}
			},
			OnPress: func(nsgocore.PressEvent) {
				if heroDragStarted {
					heroDragStarted = false
					return
				}
				ws.OpenPreview(item.ID)
			},
			Children: []nsgocore.Node{thumb},
		},
		appInput(inputSpec{
			TestID:      "inspector-rename",
			Placeholder: tr.T("inspector.filename"),
			Value:       nameSignal.Get,
			OnChange:    nameSignal.Set,
			OnSubmit: func(v string) {
				trimmed := strings.TrimSpace(v)
				if trimmed == "" || trimmed == item.Name {
					return
				}
				updated, err := ws.svc.RenameItem(item.ID, trimmed)
				if err != nil {
					ws.Toast(ui.ToastError, err.Error())
					return
				}
				if updated != nil {
					ws.activeItem.Set(updated)
				}
				ws.RefreshWorkspace()
			},
		}),
		ui.Text(dims, 12, ui.Regular, colors.Muted),
		uikit.SectionHeader(cx, tr.T("inspector.rating"), nil),
		uikit.RatingStars(cx, func() int {
			if cur := ws.activeItem.Get(); cur != nil && cur.ID == item.ID {
				return cur.Rating
			}
			return item.Rating
		}, func(r int) {
			if updated, err := ws.svc.UpdateItemDetails(item.ID, noteSignal.Get(), urlSignal.Get(), r, promptSignal.Get()); err == nil && updated != nil {
				ws.activeItem.Set(updated)
				ws.RefreshWorkspace()
			}
		}, 5, "inspector-rating"),
		nsgocore.Show{
			When: func() bool { return len(item.Palette) > 0 },
			Then: func(cx *nsgocore.Scope) nsgocore.Node {
				return nsgocore.View{
					Style: nsgocore.Style{Gap: 6},
					Children: []nsgocore.Node{
						uikit.SectionHeader(cx, tr.T("inspector.colorPalette"), nil),
						uikit.ColorSwatchBar(cx, item.Palette, func() string { return firstOrEmpty(ws.filters.Get().Colors) }, ws.ToggleColorFilter, "inspector-palette"),
					},
				}
			},
		},
		uikit.SectionHeader(cx, tr.Tf("inspector.foldersCount", map[string]any{"count": len(item.Folders)}), nil),
		nsgocore.View{
			Style:    nsgocore.Style{Direction: nsgocore.Row, Wrap: nsgocore.Wrap, Gap: 6},
			Children: folderChips,
		},
	}

	if picker := folderPickerPopover(cx, host, ws, folderPickerSpec{
		TestID:        "inspector-add-folder",
		TriggerTestID: "inspector-add-folder-btn",
		TriggerText:   tr.T("inspector.addToFolder"),
		TriggerSize:   ui.SizeSmall,
		Open:          addFolderOpen,
		Options:       unassignedOpts,
		OnSelect: func(folderID string) {
			if err := ws.svc.AddItemToFolder(item.ID, folderID); err != nil {
				ws.Toast(ui.ToastError, err.Error())
				return
			}
			ws.RefreshAll()
		},
	}); picker != nil {
		children = append(children, picker)
	}

	children = append(children,
		uikit.SectionHeader(cx, tr.T("inspector.tags"), nil),
		nsgocore.View{
			Style:    nsgocore.Style{Direction: nsgocore.Row, Wrap: nsgocore.Wrap, Gap: 6},
			Children: tagNodes,
		},
		appInput(inputSpec{
			TestID:      "inspector-add-tag",
			Placeholder: tr.T("inspector.addTag"),
			Value:       newTagSignal.Get,
			OnChange:    newTagSignal.Set,
			OnSubmit: func(v string) {
				trimmed := strings.TrimSpace(v)
				if trimmed == "" {
					return
				}
				next := slices.Clone(item.Tags)
				if !slices.Contains(next, trimmed) {
					next = append(next, trimmed)
				}
				if err := ws.svc.SetItemTags(item.ID, next); err != nil {
					ws.Toast(ui.ToastError, err.Error())
					return
				}
				newTagSignal.Set("")
				ws.RefreshAll()
			},
		}),
	)

	// Variant / Page group section
	vp := ws.variantPrimary.Get()
	vList := ws.variantItems.Get()
	if vp != nil && len(vList) > 0 {
		variantNodes := make([]nsgocore.Node, 0, len(vList)+2)
		variantNodes = append(variantNodes, uikit.SectionHeader(cx, tr.Tf("variants.titleCount", map[string]any{"count": len(vList) + 1}), nil))
		variantNodes = append(variantNodes, surfaceBox(cx, surfaceBoxSpec{
			TestID:  "inspector-variant-primary",
			Style:   compactRowStyle,
			OnPress: func(nsgocore.PressEvent) { ws.SelectItem(vp.ID, false) },
			Children: []nsgocore.Node{
				nsgocore.Text{Content: vp.Name, MaxLines: 1, Style: nsgocore.Style{FontSize: 12, FlexGrow: 1, FlexShrink: 1}, StyleFunc: ui.Colored(colors.Text)},
				appBadge(tr.T("variants.primaryBadge"), ui.BadgeAccent),
			},
		}))
		for _, vr := range vList {
			v := vr
			variantNodes = append(variantNodes, surfaceBox(cx, surfaceBoxSpec{
				TestID:  "inspector-variant-" + v.ID,
				Style:   compactRowStyle,
				OnPress: func(nsgocore.PressEvent) { ws.SelectItem(v.ID, false) },
				Children: []nsgocore.Node{
					nsgocore.Text{Content: v.Name, MaxLines: 1, Style: nsgocore.Style{FontSize: 12, FlexGrow: 1, FlexShrink: 1}, StyleFunc: ui.Colored(colors.Text)},
					ghostIconButton("variant-set-primary-"+v.ID, lucide.Crown, tr.T("variants.setPrimary"), 20, func() {
						if _, err := ws.svc.SetPrimaryVariant(vp.ID, v.ID); err != nil {
							ws.Toast(ui.ToastError, err.Error())
							return
						}
						ws.RefreshAll()
					}),
					ghostIconButton("variant-unlink-"+v.ID, lucide.Unlink, tr.T("variants.unlink"), 20, func() {
						if _, err := ws.svc.UnlinkVariant(vp.ID, v.ID); err != nil {
							ws.Toast(ui.ToastError, err.Error())
							return
						}
						ws.RefreshAll()
					}),
				},
			}))
		}
		children = append(children, variantNodes...)
	}

	// Historical versions section
	if len(item.Versions) > 0 {
		children = append(children, uikit.SectionHeader(cx, tr.Tf("versions.titleCount", map[string]any{"count": len(item.Versions)}), nil))
		for _, ver := range item.Versions {
			v := ver
			children = append(children, surfaceBox(cx, surfaceBoxSpec{
				TestID: "inspector-version-" + v.ID,
				Style:  compactRowStyle,
				Children: []nsgocore.Node{
					nsgocore.Text{
						Content:   fmt.Sprintf("%s (%s)", v.Filename, uikit.FormatBytes(v.Size)),
						MaxLines:  1,
						Style:     nsgocore.Style{FontSize: 11, FlexGrow: 1, FlexShrink: 1},
						StyleFunc: ui.Colored(colors.Muted),
					},
					ghostIconButton("version-restore-"+v.ID, lucide.RotateCcw, tr.T("versions.restore"), 20, func() {
						if updated, err := ws.svc.RestoreItemVersion(item.ID, v.ID); err != nil {
							ws.Toast(ui.ToastError, err.Error())
						} else {
							if updated != nil {
								ws.activeItem.Set(updated)
							}
							ws.RefreshAll()
						}
					}),
					ghostIconButton("version-delete-"+v.ID, lucide.Trash, tr.T("versions.delete"), 20, func() {
						if updated, err := ws.svc.DeleteItemVersion(item.ID, v.ID); err != nil {
							ws.Toast(ui.ToastError, err.Error())
						} else {
							if updated != nil {
								ws.activeItem.Set(updated)
							}
							ws.RefreshAll()
						}
					}),
				},
			}))
		}
	}

	children = append(children,
		uikit.SectionHeader(cx, tr.T("inspector.url"), nil),
		appInput(inputSpec{
			TestID:      "inspector-url",
			Placeholder: tr.T("inspector.urlPlaceholder"),
			Value:       urlSignal.Get,
			OnChange:    urlSignal.Set,
		}),
		uikit.SectionHeader(cx, tr.T("inspector.note"), nil),
		appInput(inputSpec{
			TestID:      "inspector-note",
			Multiline:   true,
			Placeholder: tr.T("inspector.notePlaceholder"),
			Value:       noteSignal.Get,
			OnChange:    noteSignal.Set,
		}),
		uikit.SectionHeader(cx, tr.T("inspector.prompt"), nil),
		appInput(inputSpec{
			TestID:      "inspector-prompt",
			Multiline:   true,
			Placeholder: tr.T("inspector.promptPlaceholder"),
			Value:       promptSignal.Get,
			OnChange:    promptSignal.Set,
		}),
		fullWidthButton(ui.ButtonPrimary, "inspector-save", tr.T("common.save"), lucide.Check, saveDetails),
		nsgocore.View{
			Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 6},
			Children: []nsgocore.Node{
				filledIconButton("inspector-preview-btn", lucide.Eye, tr.T("inspector.preview"), func() { ws.OpenPreview(item.ID) }),
				filledIconButton("inspector-reveal-btn", lucide.FolderOpen, tr.T("inspector.revealInFinder"), func() { _ = ws.svc.RevealInFinder(item.ID) }),
				filledIconButton("inspector-open-btn", lucide.ExternalLink, tr.T("contextMenu.openWithDefaultApp"), func() { _ = ws.svc.OpenWithDefaultApp(item.ID) }),
				filledIconButton("inspector-trash-btn", lucide.Trash, tr.T("inspector.moveToTrash"), func() { ws.RequestDeleteSelected() }),
			},
		},
	)

	return nsgocore.View{
		TestID:   "inspector-detail",
		Style:    nsgocore.Style{Gap: 10},
		Children: children,
	}
}
