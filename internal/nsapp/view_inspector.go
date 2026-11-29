package nsapp

import (
	"fmt"
	"slices"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"github.com/owocc/bowerbird/shared/uikit"

	"github.com/nsgo-dev/nsgo/base"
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
				nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
					if host != nil && host.langVer != nil {
						_ = host.langVer.Get()
					}
					tr := host.Translator()
					sel := ws.selectedIDs.Get()
					if len(sel) == 0 {
						return renderInspectorEmpty(cx, ws, tr)
					}
					if len(sel) > 1 {
						return renderInspectorMulti(cx, ws, tr, sel)
					}
					item := ws.activeItem.Get()
					if item == nil {
						return renderInspectorEmpty(cx, ws, tr)
					}
					return renderInspectorSingle(cx, ws, tr, item)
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

func renderInspectorMulti(cx *nsgocore.Scope, ws *Workspace, tr *i18n.Bundle, sel []string) nsgocore.Node {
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
	folderItems := make([]nsgocore.Node, 0, len(opts))
	for _, fOpt := range opts {
		opt := fOpt
		folderItems = append(folderItems, ui.Button{
			Text:    opt.Name,
			Icon:    lucide.Folder,
			Variant: ui.ButtonGhost,
			Size:    ui.SizeSmall,
			Style:   nsgocore.Style{Width: nsgocore.Pct(100), JustifyContent: nsgocore.JustifyStart},
			OnPress: func() {
				folderPopOpen.Set(false)
				for _, id := range sel {
					_ = ws.svc.AddItemToFolder(id, opt.ID)
				}
				ws.RefreshAll()
			},
		})
	}

	children := []nsgocore.Node{
		ui.Text(countTitle, 15, ui.Semibold, colors.Text),
		ui.Text(fmt.Sprintf("%s: %s", tr.T("multiInspector.totalSize"), uikit.FormatBytes(totalBytes)), 12, ui.Regular, colors.Muted),
	}

	if len(folderItems) > 0 {
		children = append(children, ui.Popover{
			TestID:       "inspector-multi-folder",
			Open:         folderPopOpen.Get,
			OnOpenChange: func(v bool, _ base.Reason) { folderPopOpen.Set(v) },
			Trigger: ui.Button{
				TestID:  "inspector-multi-folder-btn",
				Text:    tr.T("multiInspector.addToFolder"),
				Icon:    lucide.FolderPlus,
				Variant: ui.ButtonOutline,
				Style:   nsgocore.Style{Width: nsgocore.Pct(100), JustifyContent: nsgocore.JustifyStart},
			},
			Children: []nsgocore.Node{
				nsgocore.View{Style: nsgocore.Style{Width: nsgocore.Pt(210), Gap: 4}, Children: folderItems},
			},
		})
	}

	children = append(children, ui.Input{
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
	})

	if ws.nav.Get() == NavTrash {
		children = append(children,
			ui.Button{
				TestID:  "inspector-batch-restore",
				Text:    tr.T("multiInspector.restore"),
				Variant: ui.ButtonSecondary,
				Style:   nsgocore.Style{Width: nsgocore.Pct(100)},
				OnPress: func() {
					_ = ws.svc.BatchRestoreFromTrash(sel)
					ws.ClearSelection()
					ws.RefreshAll()
				},
			},
			ui.Button{
				TestID:  "inspector-batch-delete",
				Text:    tr.T("multiInspector.deletePermanently"),
				Icon:    lucide.Trash,
				Variant: ui.ButtonDanger,
				Style:   nsgocore.Style{Width: nsgocore.Pct(100)},
				OnPress: func() { ws.RequestDeleteSelected() },
			},
		)
	} else {
		children = append(children,
			ui.Button{
				TestID:  "inspector-group-variants",
				Text:    tr.T("variants.groupSelected"),
				Icon:    lucide.Layers,
				Variant: ui.ButtonOutline,
				Style:   nsgocore.Style{Width: nsgocore.Pct(100)},
				OnPress: func() { ws.GroupSelectedAsVariants(sel[0]) },
			},
			ui.Button{
				TestID:  "inspector-batch-trash",
				Text:    tr.T("multiInspector.moveToTrash"),
				Icon:    lucide.Trash,
				Variant: ui.ButtonDanger,
				Style:   nsgocore.Style{Width: nsgocore.Pct(100)},
				OnPress: func() { ws.RequestDeleteSelected() },
			},
		)
	}

	return nsgocore.View{
		TestID:   "inspector-multi",
		Style:    nsgocore.Style{Gap: 10},
		Children: children,
	}
}

func renderInspectorSingle(cx *nsgocore.Scope, ws *Workspace, tr *i18n.Bundle, item *core.Item) nsgocore.Node {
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
		thumb = nsgocore.View{
			Style: nsgocore.Style{
				Width:          nsgocore.Pct(100),
				Height:         nsgocore.Pt(120),
				CornerRadius:   8,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
			},
			StyleFunc: ui.Filled(colors.Inset),
			Children:  []nsgocore.Node{ui.Icon(lucide.File, 28, colors.Muted)},
		}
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
		folderChips = append(folderChips, uikit.TagChip(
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
	var unassignedOpts []nsgocore.Node
	for _, fOpt := range folderIdx.Options {
		if slices.Contains(item.Folders, fOpt.ID) {
			continue
		}
		opt := fOpt
		unassignedOpts = append(unassignedOpts, ui.Button{
			Text:    opt.Name,
			Icon:    lucide.Folder,
			Variant: ui.ButtonGhost,
			Size:    ui.SizeSmall,
			Style:   nsgocore.Style{Width: nsgocore.Pct(100), JustifyContent: nsgocore.JustifyStart},
			OnPress: func() {
				addFolderOpen.Set(false)
				if err := ws.svc.AddItemToFolder(item.ID, opt.ID); err != nil {
					ws.Toast(ui.ToastError, err.Error())
					return
				}
				ws.RefreshAll()
			},
		})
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
		ui.Input{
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
		},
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

	if len(unassignedOpts) > 0 {
		children = append(children, ui.Popover{
			TestID:       "inspector-add-folder",
			Open:         addFolderOpen.Get,
			OnOpenChange: func(v bool, _ base.Reason) { addFolderOpen.Set(v) },
			Trigger: ui.Button{
				TestID:  "inspector-add-folder-btn",
				Text:    tr.T("inspector.addToFolder"),
				Icon:    lucide.FolderPlus,
				Variant: ui.ButtonOutline,
				Size:    ui.SizeSmall,
				Style:   nsgocore.Style{Width: nsgocore.Pct(100), JustifyContent: nsgocore.JustifyStart},
			},
			Children: []nsgocore.Node{
				nsgocore.View{Style: nsgocore.Style{Width: nsgocore.Pt(210), Gap: 4}, Children: unassignedOpts},
			},
		})
	}

	children = append(children,
		uikit.SectionHeader(cx, tr.T("inspector.tags"), nil),
		nsgocore.View{
			Style:    nsgocore.Style{Direction: nsgocore.Row, Wrap: nsgocore.Wrap, Gap: 6},
			Children: tagNodes,
		},
		ui.Input{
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
		},
	)

	// Variant / Page group section
	vp := ws.variantPrimary.Get()
	vList := ws.variantItems.Get()
	if vp != nil && len(vList) > 0 {
		variantNodes := make([]nsgocore.Node, 0, len(vList)+2)
		variantNodes = append(variantNodes, uikit.SectionHeader(cx, tr.Tf("variants.titleCount", map[string]any{"count": len(vList) + 1}), nil))
		variantNodes = append(variantNodes, nsgocore.View{
			TestID:  "inspector-variant-primary",
			OnPress: func(nsgocore.PressEvent) { ws.SelectItem(vp.ID, false) },
			Style: nsgocore.Style{
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifySpaceBetween,
				Padding:        nsgocore.Symmetric(4, 6),
				CornerRadius:   6,
				BorderWidth:    1,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Border()}
			},
			Children: []nsgocore.Node{
				nsgocore.Text{Content: vp.Name, MaxLines: 1, Style: nsgocore.Style{FontSize: 12, FlexGrow: 1, FlexShrink: 1}, StyleFunc: ui.Colored(colors.Text)},
				ui.Badge{Text: tr.T("variants.primaryBadge"), Variant: ui.BadgeAccent},
			},
		})
		for _, vr := range vList {
			v := vr
			variantNodes = append(variantNodes, nsgocore.View{
				TestID: "inspector-variant-" + v.ID,
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					Padding:        nsgocore.Symmetric(4, 6),
					CornerRadius:   6,
					BorderWidth:    1,
					Gap:            4,
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Border()}
				},
				OnPress: func(nsgocore.PressEvent) { ws.SelectItem(v.ID, false) },
				Children: []nsgocore.Node{
					nsgocore.Text{Content: v.Name, MaxLines: 1, Style: nsgocore.Style{FontSize: 12, FlexGrow: 1, FlexShrink: 1}, StyleFunc: ui.Colored(colors.Text)},
					ui.IconButton{
						TestID:  "variant-set-primary-" + v.ID,
						Icon:    lucide.Crown,
						Label:   tr.T("variants.setPrimary"),
						Variant: ui.IconButtonGhost,
						Size:    20,
						OnPress: func() {
							if _, err := ws.svc.SetPrimaryVariant(vp.ID, v.ID); err != nil {
								ws.Toast(ui.ToastError, err.Error())
								return
							}
							ws.RefreshAll()
						},
					},
					ui.IconButton{
						TestID:  "variant-unlink-" + v.ID,
						Icon:    lucide.Unlink,
						Label:   tr.T("variants.unlink"),
						Variant: ui.IconButtonGhost,
						Size:    20,
						OnPress: func() {
							if _, err := ws.svc.UnlinkVariant(vp.ID, v.ID); err != nil {
								ws.Toast(ui.ToastError, err.Error())
								return
							}
							ws.RefreshAll()
						},
					},
				},
			})
		}
		children = append(children, variantNodes...)
	}

	// Historical versions section
	if len(item.Versions) > 0 {
		children = append(children, uikit.SectionHeader(cx, tr.Tf("versions.titleCount", map[string]any{"count": len(item.Versions)}), nil))
		for _, ver := range item.Versions {
			v := ver
			children = append(children, nsgocore.View{
				TestID: "inspector-version-" + v.ID,
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					Padding:        nsgocore.Symmetric(4, 6),
					CornerRadius:   6,
					BorderWidth:    1,
					Gap:            4,
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Border()}
				},
				Children: []nsgocore.Node{
					nsgocore.Text{
						Content:   fmt.Sprintf("%s (%s)", v.Filename, uikit.FormatBytes(v.Size)),
						MaxLines:  1,
						Style:     nsgocore.Style{FontSize: 11, FlexGrow: 1, FlexShrink: 1},
						StyleFunc: ui.Colored(colors.Muted),
					},
					ui.IconButton{
						TestID:  "version-restore-" + v.ID,
						Icon:    lucide.RotateCcw,
						Label:   tr.T("versions.restore"),
						Variant: ui.IconButtonGhost,
						Size:    20,
						OnPress: func() {
							if updated, err := ws.svc.RestoreItemVersion(item.ID, v.ID); err != nil {
								ws.Toast(ui.ToastError, err.Error())
							} else {
								if updated != nil {
									ws.activeItem.Set(updated)
								}
								ws.RefreshAll()
							}
						},
					},
					ui.IconButton{
						TestID:  "version-delete-" + v.ID,
						Icon:    lucide.Trash,
						Label:   tr.T("versions.delete"),
						Variant: ui.IconButtonGhost,
						Size:    20,
						OnPress: func() {
							if updated, err := ws.svc.DeleteItemVersion(item.ID, v.ID); err != nil {
								ws.Toast(ui.ToastError, err.Error())
							} else {
								if updated != nil {
									ws.activeItem.Set(updated)
								}
								ws.RefreshAll()
							}
						},
					},
				},
			})
		}
	}

	children = append(children,
		uikit.SectionHeader(cx, tr.T("inspector.url"), nil),
		ui.Input{
			TestID:      "inspector-url",
			Placeholder: tr.T("inspector.urlPlaceholder"),
			Value:       urlSignal.Get,
			OnChange:    urlSignal.Set,
		},
		uikit.SectionHeader(cx, tr.T("inspector.note"), nil),
		ui.Input{
			TestID:      "inspector-note",
			Multiline:   true,
			Placeholder: tr.T("inspector.notePlaceholder"),
			Value:       noteSignal.Get,
			OnChange:    noteSignal.Set,
		},
		uikit.SectionHeader(cx, tr.T("inspector.prompt"), nil),
		ui.Input{
			TestID:      "inspector-prompt",
			Multiline:   true,
			Placeholder: tr.T("inspector.promptPlaceholder"),
			Value:       promptSignal.Get,
			OnChange:    promptSignal.Set,
		},
		ui.Button{
			TestID:  "inspector-save",
			Text:    tr.T("common.save"),
			Icon:    lucide.Check,
			Variant: ui.ButtonPrimary,
			Style:   nsgocore.Style{Width: nsgocore.Pct(100)},
			OnPress: saveDetails,
		},
		nsgocore.View{
			Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 6},
			Children: []nsgocore.Node{
				ui.IconButton{
					TestID:  "inspector-preview-btn",
					Icon:    lucide.Eye,
					Label:   tr.T("inspector.preview"),
					Variant: ui.IconButtonFilled,
					OnPress: func() { ws.OpenPreview(item.ID) },
				},
				ui.IconButton{
					TestID:  "inspector-reveal-btn",
					Icon:    lucide.FolderOpen,
					Label:   tr.T("inspector.revealInFinder"),
					Variant: ui.IconButtonFilled,
					OnPress: func() { _ = ws.svc.RevealInFinder(item.ID) },
				},
				ui.IconButton{
					TestID:  "inspector-open-btn",
					Icon:    lucide.ExternalLink,
					Label:   tr.T("contextMenu.openWithDefaultApp"),
					Variant: ui.IconButtonFilled,
					OnPress: func() { _ = ws.svc.OpenWithDefaultApp(item.ID) },
				},
				ui.IconButton{
					TestID:  "inspector-trash-btn",
					Icon:    lucide.Trash,
					Label:   tr.T("inspector.moveToTrash"),
					Variant: ui.IconButtonFilled,
					OnPress: func() { ws.RequestDeleteSelected() },
				},
			},
		},
	)

	return nsgocore.View{
		TestID:   "inspector-detail",
		Style:    nsgocore.Style{Gap: 10},
		Children: children,
	}
}
