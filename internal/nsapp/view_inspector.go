package nsapp

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/pkg/ingest"
	"bowerbird/pkg/thumb"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/drag"
	"github.com/owocc/bowerbird/shared/icons"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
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
						return renderInspectorEmpty(cx, host, ws, tr)
					}
					if len(sel) > 1 {
						return renderInspectorMulti(cx, host, ws, tr, sel)
					}
					item := ws.activeItem.Get()
					if item == nil {
						return renderInspectorEmpty(cx, host, ws, tr)
					}
					return renderInspectorSingle(cx, host, ws, tr, item)
				}),
			},
		},
	}
}

func renderInspectorEmpty(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	lib := ws.library.Get()
	if lib == nil {
		return appui.EmptyState(cx, icons.Library, tr.T("sidebar.noLibrary"), tr.T("inspector.noSelectionHint"), "", nil, "inspector-empty")
	}

	iconPickerOpen := nsgocore.NewSignal(cx, false)
	iconDrop := appui.BindDropTarget(cx, nil, func(uris []string) {
		paths := drag.ExtractDropPaths(uris)
		imgPath := firstImagePath(paths)
		if imgPath == "" {
			ws.Toast(ui.ToastError, tr.T("inspector.iconUnsupported"))
			return
		}
		saveLibraryIconFromPath(ws, tr, imgPath)
	})
	renaming := nsgocore.NewSignal(cx, false)
	nameDraft := nsgocore.NewSignal(cx, lib.Name)

	commitRename := func() {
		trimmed := strings.TrimSpace(nameDraft.Get())
		renaming.Set(false)
		if trimmed == "" || trimmed == lib.Name {
			nameDraft.Set(lib.Name)
			return
		}
		updated, err := ws.svc.UpdateLibraryDetails(trimmed, lib.Icon)
		if err != nil {
			ws.Toast(ui.ToastError, err.Error())
			return
		}
		if updated != nil {
			ws.library.Set(updated)
		}
		ws.RefreshAll()
	}

	choosePresetIcon := func(iconName string) {
		iconPickerOpen.Set(false)
		updated, err := ws.svc.UpdateLibraryDetails(lib.Name, iconName)
		if err != nil {
			ws.Toast(ui.ToastError, err.Error())
			return
		}
		if updated != nil {
			ws.library.Set(updated)
		}
		ws.RefreshAll()
	}

	pickIconFile := func() {
		iconPickerOpen.Set(false)
		cx.PickFiles(nsgocore.PickFilesOptions{
			Title:    tr.T("inspector.iconChooseFile"),
			Multiple: false,
		}, func(files []nsgocore.File, err error) {
			if err != nil || len(files) == 0 {
				return
			}
			if p := strings.TrimSpace(files[0].Path); p != "" {
				saveLibraryIconFromPath(ws, tr, p)
			}
		})
	}

	iconGrid := make([]nsgocore.Node, 0, len(icons.LibraryChoices))
	for _, choice := range icons.LibraryChoices {
		c := choice
		active := lib.Icon != core.LibraryIconCustom && (lib.Icon == c.Name || (lib.Icon == "" && c.Name == "library"))
		iconGrid = append(iconGrid, nsgocore.View{
			TestID: "inspector-lib-icon-" + c.Name,
			Style: nsgocore.Style{
				Width:          nsgocore.Pt(34),
				Height:         nsgocore.Pt(34),
				CornerRadius:   8,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				BorderWidth:    1,
			},
			StyleFunc: func() nsgocore.Style {
				if active {
					return nsgocore.Style{
						Background:  colors.Accent().Faded(0.16),
						BorderColor: colors.Accent(),
					}
				}
				return nsgocore.Style{
					Background:  nsgocore.Transparent,
					BorderColor: nsgocore.Transparent,
					Hover:       &nsgocore.Style{Background: colors.Hover()},
				}
			},
			OnPress: func(nsgocore.PressEvent) { choosePresetIcon(c.Name) },
			Children: []nsgocore.Node{
				ui.Icon(c.Icon, 16, func() nsgocore.Color {
					if active {
						return colors.Accent()
					}
					return colors.Text()
				}),
			},
		})
	}

	popChildren := []nsgocore.Node{
		nsgocore.View{
			Style:    nsgocore.Style{Direction: nsgocore.Row, Wrap: nsgocore.Wrap, Gap: 6},
			Children: iconGrid,
		},
		appui.HairlineDivider(cx, nsgocore.Edges{Top: 2, Bottom: 2}),
		appui.FullWidthButton(ui.ButtonSecondary, "inspector-lib-icon-file", tr.T("inspector.iconChooseFile"), icons.Upload, pickIconFile),
	}
	if lib.Icon == core.LibraryIconCustom {
		popChildren = append(popChildren, appui.FullWidthButton(ui.ButtonGhost, "inspector-lib-icon-reset", tr.T("common.reset"), icons.RotateCcw, func() {
			choosePresetIcon("")
		}))
	}

	iconTile := nsgocore.View{
		TestID: "inspector-library-icon-drop",
		Style: nsgocore.Style{
			CornerRadius: 11,
			BorderWidth:  1.5,
			Padding:      nsgocore.All(1),
		},
		StyleFunc: func() nsgocore.Style {
			if iconDrop.Highlighted() {
				return nsgocore.Style{
					BorderColor: colors.Accent(),
					Background:  colors.Accent().Faded(0.12),
				}
			}
			return nsgocore.Style{BorderColor: nsgocore.Transparent}
		},
		OnFileDragEnter: iconDrop.OnFileDragEnter,
		OnFileDragLeave: iconDrop.OnFileDragLeave,
		OnFileDrop:      iconDrop.OnFileDrop,
		Children: []nsgocore.Node{
			base.Popover{
				TestID:       "inspector-library-icon",
				Open:         iconPickerOpen.Get,
				OnOpenChange: func(open bool, _ base.Reason) { iconPickerOpen.Set(open) },
				Placement:    nsgocore.PlaceBottom,
				Align:        nsgocore.AlignStart,
				Offset:       6,
				Margin:       8,
				Style: nsgocore.Style{
					CornerRadius: 10,
				},
				PopupStyle: nsgocore.Style{
					Width:        nsgocore.Pt(206),
					Padding:      nsgocore.All(10),
					CornerRadius: 12,
					BorderWidth:  1,
					Gap:          8,
				},
				PopupStyleFunc: func() nsgocore.Style {
					if liquidGlassEnabled(cx, host, ws) {
						return appui.GlassPopoverStyle(cx, 14)
					}
					return ui.FinOf(cx).Menu().Over(nsgocore.Style{
						BorderColor: colors.Border(),
						Color:       colors.Text(),
					})
				},
				Trigger:  renderLibraryAvatar(cx, lib, 40),
				Children: popChildren,
			},
		},
	}

	headerRow := nsgocore.View{
		TestID: "inspector-library-header",
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			Gap:        10,
		},
		Children: []nsgocore.Node{
			iconTile,
			nsgocore.Show{
				When: renaming.Get,
				Then: func(cx *nsgocore.Scope) nsgocore.Node {
					return nsgocore.View{
						Style: nsgocore.Style{
							Direction:  nsgocore.Row,
							AlignItems: nsgocore.AlignCenter,
							Gap:        4,
							FlexGrow:   1,
							MinWidth:   nsgocore.Pt(0),
						},
						Children: []nsgocore.Node{
							nsgocore.View{
								Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
								Children: []nsgocore.Node{
									appui.Input(appui.InputSpec{
										TestID:      "inspector-library-name-input",
										Placeholder: tr.T("inspector.renameLibrary"),
										Value:       nameDraft.Get,
										OnChange:    nameDraft.Set,
										OnSubmit:    func(string) { commitRename() },
									}),
								},
							},
							appui.GhostIconButton("inspector-library-name-save", icons.Check, tr.T("common.save"), 26, commitRename),
						},
					}
				},
				Else: func(cx *nsgocore.Scope) nsgocore.Node {
					return nsgocore.View{
						Style: nsgocore.Style{
							Direction:  nsgocore.Row,
							AlignItems: nsgocore.AlignCenter,
							Gap:        4,
							FlexGrow:   1,
							MinWidth:   nsgocore.Pt(0),
						},
						Children: []nsgocore.Node{
							nsgocore.Text{
								Content:  lib.Name,
								MaxLines: 1,
								Style: nsgocore.Style{
									FontSize:   15,
									FontWeight: ui.Semibold,
									FlexGrow:   1,
									MinWidth:   nsgocore.Pt(0),
								},
								StyleFunc: ui.Colored(colors.Text),
							},
							appui.GhostIconButton("inspector-library-rename", icons.Pencil, tr.T("inspector.renameLibrary"), 26, func() {
								nameDraft.Set(lib.Name)
								renaming.Set(true)
							}),
						},
					}
				},
			},
		},
	}

	st := ws.stats.Get()
	var totalItems int64 = lib.ItemCount
	var totalSize int64
	if st != nil {
		totalItems = int64(st.Total)
		totalSize = st.TotalSize
	}

	pathRow := nsgocore.View{
		TestID: "inspector-library-path",
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Gap:            6,
		},
		Children: []nsgocore.Node{
			ui.Text(strings.ToUpper(tr.T("inspector.libraryPath")), 10.5, ui.Semibold, colors.Faint),
			ui.Button{
				TestID:  "inspector-library-open",
				Variant: ui.ButtonGhost,
				Size:    ui.SizeSmall,
				Text:    tr.T("settings.storage.open"),
				Icon:    icons.Folder,
				Style:   nsgocore.Style{Padding: nsgocore.Edges{Left: 8, Right: 8, Top: 4, Bottom: 4}},
				OnPress: func() {
					if err := ws.svc.OpenFolder(lib.Path); err != nil {
						ws.Toast(ui.ToastError, err.Error())
					}
				},
			},
		},
	}

	return nsgocore.View{
		TestID: "inspector-library",
		Style:  nsgocore.Style{Gap: 10},
		Children: []nsgocore.Node{
			headerRow,
			appui.HairlineDivider(cx, nsgocore.Edges{}),
			libraryMetaRow(cx, tr.T("settings.storage.items"), fmt.Sprintf("%d", totalItems)),
			libraryMetaRow(cx, tr.T("inspector.storageUsed"), appui.FormatBytes(totalSize)),
			libraryMetaRow(cx, tr.T("sidebar.folders"), fmt.Sprintf("%d", len(ws.FolderIndex().Options))),
			libraryMetaRow(cx, tr.T("sidebar.tags"), fmt.Sprintf("%d", len(ws.tags.Get()))),
			libraryMetaRow(cx, tr.T("inspector.createdAt"), formatUnixDate(lib.CreatedAt)),
			appui.HairlineDivider(cx, nsgocore.Edges{}),
			pathRow,
		},
	}
}

func libraryMetaRow(cx *nsgocore.Scope, label, value string) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return nsgocore.View{
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Gap:            8,
		},
		Children: []nsgocore.Node{
			ui.Text(label, 12, ui.Regular, colors.Muted),
			ui.Text(value, 12, ui.Medium, colors.Text),
		},
	}
}

func formatUnixDate(ts int64) string {
	if ts <= 0 {
		return "-"
	}
	if ts > 1_000_000_000_000 {
		return time.UnixMilli(ts).Format("2006-01-02")
	}
	return time.Unix(ts, 0).Format("2006-01-02")
}

func firstImagePath(paths []string) string {
	for _, p := range paths {
		switch strings.ToLower(filepath.Ext(p)) {
		case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp":
			return p
		}
	}
	if len(paths) == 1 {
		return paths[0]
	}
	return ""
}

func saveLibraryIconFromPath(ws *Workspace, tr *i18n.Bundle, path string) {
	if ws == nil || ws.svc == nil || strings.TrimSpace(path) == "" {
		return
	}
	go func() {
		f, err := os.Open(path)
		if err != nil {
			ws.postUI(func() { ws.Toast(ui.ToastError, tr.T("inspector.iconUnsupported")) })
			return
		}
		src, _, err := image.Decode(f)
		_ = f.Close()
		if err != nil {
			ws.postUI(func() { ws.Toast(ui.ToastError, tr.T("inspector.iconUnsupported")) })
			return
		}

		// Center-crop to square and scale to 256x256 PNG for crisp avatar rendering.
		b := src.Bounds()
		side := min(b.Dx(), b.Dy())
		if side <= 0 {
			ws.postUI(func() { ws.Toast(ui.ToastError, tr.T("inspector.iconUnsupported")) })
			return
		}
		cropRect := image.Rect(
			b.Min.X+(b.Dx()-side)/2,
			b.Min.Y+(b.Dy()-side)/2,
			b.Min.X+(b.Dx()-side)/2+side,
			b.Min.Y+(b.Dy()-side)/2+side,
		)
		const targetSize = 256
		dst := image.NewNRGBA(image.Rect(0, 0, targetSize, targetSize))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, cropRect, xdraw.Over, nil)

		var buf bytes.Buffer
		if err := png.Encode(&buf, dst); err != nil {
			ws.postUI(func() { ws.Toast(ui.ToastError, err.Error()) })
			return
		}
		info, err := ws.svc.SaveLibraryIcon(buf.Bytes())
		ws.postUI(func() {
			if err != nil {
				ws.Toast(ui.ToastError, err.Error())
				return
			}
			if info != nil {
				ws.library.Set(info)
			}
			ws.RefreshAll()
			ws.Toast(ui.ToastSuccess, tr.T("inspector.iconUpdated"))
		})
	}()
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
	pickerOpts := make([]appui.FolderPickerOption, 0, len(opts))
	for _, fOpt := range opts {
		pickerOpts = append(pickerOpts, appui.FolderPickerOption{ID: fOpt.ID, Name: fOpt.Name})
	}

	children := []nsgocore.Node{
		ui.Text(countTitle, 15, ui.Semibold, colors.Text),
		ui.Text(fmt.Sprintf("%s: %s", tr.T("multiInspector.totalSize"), appui.FormatBytes(totalBytes)), 12, ui.Regular, colors.Muted),
	}

	if picker := folderPickerPopover(cx, host, ws, appui.FolderPickerSpec{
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

	children = append(children, appui.Input(appui.InputSpec{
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
			appui.FullWidthButton(ui.ButtonSecondary, "inspector-batch-restore", tr.T("multiInspector.restore"), nil, func() {
				_ = ws.svc.BatchRestoreFromTrash(sel)
				ws.ClearSelection()
				ws.RefreshAll()
			}),
			appui.FullWidthButton(ui.ButtonDanger, "inspector-batch-delete", tr.T("multiInspector.deletePermanently"), icons.Trash, func() {
				ws.RequestDeleteSelected()
			}),
		)
	} else {
		children = append(children,
			appui.FullWidthButton(ui.ButtonOutline, "inspector-group-variants", tr.T("variants.groupSelected"), icons.Layers, func() {
				ws.GroupSelectedAsVariants(sel[0])
			}),
			appui.FullWidthButton(ui.ButtonDanger, "inspector-batch-trash", tr.T("multiInspector.moveToTrash"), icons.Trash, func() {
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
	thumbNode := thumb.Render(cx, thumb.Spec{
		ImagePath:       imgPath,
		Ext:             item.Extension,
		MediaKind:       MediaKind(*item),
		ResizeMode:      nsgocore.Contain,
		Height:          120,
		ImageHeight:     180,
		CornerRadius:    8,
		DocSize:         59,
		ResolveFileIcon: host.ResolveFileIcon,
	})

	tagNodes := make([]nsgocore.Node, 0, len(item.Tags))
	for _, tag := range item.Tags {
		tName := tag
		tagNodes = append(tagNodes, appui.TagChip(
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
		folderChips = append(folderChips, appui.FolderChip(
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
	var unassignedOpts []appui.FolderPickerOption
	for _, fOpt := range folderIdx.Options {
		if slices.Contains(item.Folders, fOpt.ID) {
			continue
		}
		unassignedOpts = append(unassignedOpts, appui.FolderPickerOption{ID: fOpt.ID, Name: fOpt.Name})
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

	dims := appui.FormatBytes(item.Size)
	if item.Width > 0 && item.Height > 0 {
		dims = fmt.Sprintf("%dx%d · %s", item.Width, item.Height, appui.FormatBytes(item.Size))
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
	pageTargetID := item.ID
	if item.VariantOf != "" {
		pageTargetID = item.VariantOf
	}
	pagesDrop := ws.DeclareDropTarget(cx, DropTargetSpec{
		CanDrop: func() bool { return !item.InTrash },
		Destination: func() ingest.Destination {
			if vp := ws.variantPrimary.Get(); vp != nil && vp.ID != "" {
				return ingest.PagesDestination(vp.ID)
			}
			return ingest.PagesDestination(pageTargetID)
		},
		AfterCommit: func(core.CommitIngestResult) {
			ws.LoadVariantGroup(pageTargetID)
		},
	})
	children := []nsgocore.Node{
		nsgocore.View{
			TestID: "inspector-hero",
			Style: nsgocore.Style{
				Width:        nsgocore.Pct(100),
				CornerRadius: 10,
				BorderCurve:  nsgocore.BorderCurveContinuous,
				Overflow:     nsgocore.Hidden,
				BorderWidth:  1.5,
			},
			StyleFunc: func() nsgocore.Style {
				if pagesDrop.Highlighted() {
					return nsgocore.Style{Background: colors.Inset(), BorderColor: colors.Accent()}
				}
				return nsgocore.Style{Background: colors.Inset(), BorderColor: nsgocore.Transparent}
			},
			OnFileDragEnter: pagesDrop.OnFileDragEnter,
			OnFileDragLeave: pagesDrop.OnFileDragLeave,
			OnFileDrop:      pagesDrop.OnFileDrop,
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
			Children: []nsgocore.Node{thumbNode},
		},
		appui.Input(appui.InputSpec{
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
		appui.SectionHeader(cx, tr.T("inspector.rating"), nil),
		appui.RatingStars(cx, func() int {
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
						appui.SectionHeader(cx, tr.T("inspector.colorPalette"), nil),
						appui.ColorSwatchBar(cx, item.Palette, func() string { return firstOrEmpty(ws.filters.Get().Colors) }, ws.ToggleColorFilter, "inspector-palette"),
					},
				}
			},
		},
		appui.SectionHeader(cx, tr.Tf("inspector.foldersCount", map[string]any{"count": len(item.Folders)}), nil),
		nsgocore.View{
			Style:    nsgocore.Style{Direction: nsgocore.Row, Wrap: nsgocore.Wrap, Gap: 6},
			Children: folderChips,
		},
	}

	if picker := folderPickerPopover(cx, host, ws, appui.FolderPickerSpec{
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
		appui.SectionHeader(cx, tr.T("inspector.tags"), nil),
		nsgocore.View{
			Style:    nsgocore.Style{Direction: nsgocore.Row, Wrap: nsgocore.Wrap, Gap: 6},
			Children: tagNodes,
		},
		appui.Input(appui.InputSpec{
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
		allPages := make([]core.Item, 0, 1+len(vList))
		allPages = append(allPages, *vp)
		allPages = append(allPages, vList...)

		variantNodes := make([]nsgocore.Node, 0, len(vList)+2)
		variantNodes = append(variantNodes, appui.SectionHeader(
			cx,
			tr.Tf("variants.titleCount", map[string]any{"count": len(allPages)}),
			renderVariantSortControls(cx, host, ws, tr, "inspector-variant", vp.ID, allPages),
		))
		variantNodes = append(variantNodes, appui.SurfaceBox(cx, appui.SurfaceBoxSpec{
			TestID:      "inspector-variant-primary",
			Style:       compactRowStyle,
			Highlighted: func() bool { return item.ID == vp.ID },
			OnPress:     func(nsgocore.PressEvent) { ws.SelectOrPreviewVariant(*vp) },
			OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
				ws.PopupMenu(pageItemContextMenu(ws, tr, vp.ID, allPages, *vp, 0), ev.PagePosition)
			},
			Children: []nsgocore.Node{
				nsgocore.Text{Content: vp.Name, MaxLines: 1, Style: nsgocore.Style{FontSize: 12, FlexGrow: 1}, StyleFunc: ui.Colored(colors.Text)},
				appui.Badge(tr.T("variants.primaryBadge"), ui.BadgeAccent),
			},
		}))
		for idx, vr := range vList {
			v := vr
			pageIdx := idx + 1
			variantNodes = append(variantNodes, appui.SurfaceBox(cx, appui.SurfaceBoxSpec{
				TestID:      "inspector-variant-" + v.ID,
				Style:       compactRowStyle,
				Highlighted: func() bool { return item.ID == v.ID },
				OnPress:     func(nsgocore.PressEvent) { ws.SelectOrPreviewVariant(v) },
				OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
					ws.PopupMenu(pageItemContextMenu(ws, tr, vp.ID, allPages, v, pageIdx), ev.PagePosition)
				},
				Children: []nsgocore.Node{
					nsgocore.Text{Content: v.Name, MaxLines: 1, Style: nsgocore.Style{FontSize: 12, FlexGrow: 1}, StyleFunc: ui.Colored(colors.Text)},
					appui.GhostIconButton("variant-set-primary-"+v.ID, icons.Crown, tr.T("variants.setPrimary"), 20, func() {
						ws.SetPrimaryVariant(vp.ID, v.ID)
					}),
					appui.GhostIconButton("variant-unlink-"+v.ID, icons.Unlink, tr.T("variants.unlink"), 20, func() {
						ws.UnlinkVariant(vp.ID, v.ID)
					}),
				},
			}))
		}
		children = append(children, nsgocore.View{
			TestID: "inspector-pages-drop",
			Style: nsgocore.Style{
				Gap:          6,
				CornerRadius: 8,
				BorderWidth:  1,
				Padding:      nsgocore.All(4),
			},
			StyleFunc: func() nsgocore.Style {
				if pagesDrop.Highlighted() {
					return nsgocore.Style{
						Background:  colors.Accent().Faded(0.08),
						BorderColor: colors.Accent(),
					}
				}
				return nsgocore.Style{BorderColor: nsgocore.Transparent}
			},
			OnFileDragEnter: pagesDrop.OnFileDragEnter,
			OnFileDragLeave: pagesDrop.OnFileDragLeave,
			OnFileDrop:      pagesDrop.OnFileDrop,
			Children:        variantNodes,
		})
	}

	// Historical versions section
	if len(item.Versions) > 0 {
		children = append(children, appui.SectionHeader(cx, tr.Tf("versions.titleCount", map[string]any{"count": len(item.Versions)}), nil))
		for _, ver := range item.Versions {
			v := ver
			children = append(children, appui.SurfaceBox(cx, appui.SurfaceBoxSpec{
				TestID: "inspector-version-" + v.ID,
				Style:  compactRowStyle,
				Children: []nsgocore.Node{
					nsgocore.Text{
						Content:   fmt.Sprintf("%s (%s)", v.Filename, appui.FormatBytes(v.Size)),
						MaxLines:  1,
						Style:     nsgocore.Style{FontSize: 11, FlexGrow: 1},
						StyleFunc: ui.Colored(colors.Muted),
					},
					appui.GhostIconButton("version-restore-"+v.ID, icons.RotateCcw, tr.T("versions.restore"), 20, func() {
						if updated, err := ws.svc.RestoreItemVersion(item.ID, v.ID); err != nil {
							ws.Toast(ui.ToastError, err.Error())
						} else {
							if updated != nil {
								ws.activeItem.Set(updated)
							}
							ws.RefreshAll()
						}
					}),
					appui.GhostIconButton("version-delete-"+v.ID, icons.Trash, tr.T("versions.delete"), 20, func() {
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

	selectedItem := *item
	children = append(children, nsgocore.Dynamic(func(_ *nsgocore.Scope) nsgocore.Node {
		_ = host.PluginVersion()
		pluginActions := host.InspectorPluginActions(selectedItem)
		if len(pluginActions) == 0 {
			return nil
		}
		btns := make([]nsgocore.Node, 0, len(pluginActions))
		for _, act := range pluginActions {
			a := act
			label := a.Title
			if label == "" {
				label = tr.T("common.openPluginWindow")
			}
			btns = append(btns, appui.FullWidthButton(
				ui.ButtonOutline,
				"inspector-plugin-"+a.PluginID+"-"+a.ActionID,
				label,
				icons.ExternalLink,
				func() {
					if err := host.OpenPluginWindow(a.PluginID, a.WindowID, &selectedItem); err != nil {
						ws.Toast(ui.ToastError, err.Error())
					}
				},
			))
		}
		return nsgocore.View{
			Style:    nsgocore.Style{Gap: 6},
			Children: btns,
		}
	}))

	children = append(children,
		appui.SectionHeader(cx, tr.T("inspector.url"), nil),
		appui.Input(appui.InputSpec{
			TestID:      "inspector-url",
			Placeholder: tr.T("inspector.urlPlaceholder"),
			Value:       urlSignal.Get,
			OnChange:    urlSignal.Set,
		}),
		appui.SectionHeader(cx, tr.T("inspector.note"), nil),
		appui.Input(appui.InputSpec{
			TestID:      "inspector-note",
			Multiline:   true,
			Placeholder: tr.T("inspector.notePlaceholder"),
			Value:       noteSignal.Get,
			OnChange:    noteSignal.Set,
		}),
		appui.SectionHeader(cx, tr.T("inspector.prompt"), nil),
		appui.Input(appui.InputSpec{
			TestID:      "inspector-prompt",
			Multiline:   true,
			Placeholder: tr.T("inspector.promptPlaceholder"),
			Value:       promptSignal.Get,
			OnChange:    promptSignal.Set,
		}),
		appui.FullWidthButton(ui.ButtonPrimary, "inspector-save", tr.T("common.save"), icons.Check, saveDetails),
		nsgocore.View{
			Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 6},
			Children: []nsgocore.Node{
				appui.FilledIconButton("inspector-preview-btn", icons.Eye, tr.T("inspector.preview"), func() { ws.OpenPreview(item.ID) }),
				appui.FilledIconButton("inspector-reveal-btn", icons.FolderOpen, tr.T("inspector.revealInFinder"), func() { _ = ws.svc.RevealInFinder(item.ID) }),
				appui.FilledIconButton("inspector-open-btn", icons.ExternalLink, tr.T("contextMenu.openWithDefaultApp"), func() { _ = ws.svc.OpenWithDefaultApp(item.ID) }),
				appui.FilledIconButton("inspector-trash-btn", icons.Trash, tr.T("inspector.moveToTrash"), func() { ws.RequestDeleteSelected() }),
			},
		},
	)

	return nsgocore.View{
		TestID:   "inspector-detail",
		Style:    nsgocore.Style{Gap: 10},
		Children: children,
	}
}
