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
	sharedtheme "github.com/owocc/bowerbird/shared/theme"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

func renderInspector(cx *nsgocore.Scope, host *Host, ws *Workspace) []nsgocore.Node {
	if host != nil && host.IsMobile() {
		return renderMobileInspector(cx, host, ws)
	}
	colors := ui.ColorsOf(cx)
	moreOpen := nsgocore.NewSignal(cx, false)
	selCountMemo := nsgocore.NewMemo(cx, func() int {
		if !ws.IsInspectorOpen() {
			return -1
		}
		return len(ws.selectedIDs.Get())
	})
	selKindMemo := nsgocore.NewMemo(cx, func() int {
		n := selCountMemo.Get()
		if n < 0 {
			return -1
		}
		if n == 0 {
			return 0
		}
		if n == 1 {
			return 1
		}
		return 2
	})

	headerRow := langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
		kind := selKindMemo.Get()
		if kind <= 0 {
			return nil
		}
		var item *core.Item
		single := false
		if kind == 1 {
			item = ws.activeItem.Get()
			single = item != nil
		}

		var left nsgocore.Node
		var right nsgocore.Node

		if single {
			curItem := *item
			tabOpts := []appui.SegmentedOption{
				{Value: "details", TestID: "inspector-tab-details", Label: tr.T("inspector.tabDetails")},
				{Value: "pages", TestID: "inspector-tab-pages", Label: tr.T("inspector.tabPages")},
			}
			if ws.IsPreviewOpen() {
				if slot := ws.PreviewPluginUI(); slot != nil && slot.Host != nil && slot.Host.HasContent() {
					tabOpts = append(tabOpts, appui.SegmentedOption{
						Value:  "plugin",
						TestID: "inspector-tab-plugin",
						Label:  slot.TabTitle(),
					})
				}
			}
			left = segmentedControl(cx, host, ws, "inspector-tabs", tabOpts, ws.InspectorTab, ws.SetInspectorTab)

			menuRow := func(testID, label string, icon func() *icons.Icon, danger bool, onPress func()) nsgocore.Node {
				fg := colors.Text
				iconFg := colors.Muted
				if danger {
					fg = colors.Danger
					iconFg = colors.Danger
				}
				return nsgocore.View{
					TestID: testID,
					Label:  label,
					Role:   nsgocore.RoleButton,
					Style: nsgocore.Style{
						Direction:    nsgocore.Row,
						AlignItems:   nsgocore.AlignCenter,
						Height:       nsgocore.Pt(30),
						Padding:      nsgocore.Symmetric(0, 8),
						CornerRadius: 6,
						Gap:          8,
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{
							Background: nsgocore.Transparent,
							Hover:      &nsgocore.Style{Background: colors.Hover()},
						}
					},
					OnPress: func(nsgocore.PressEvent) {
						moreOpen.Set(false)
						if onPress != nil {
							onPress()
						}
					},
					Children: []nsgocore.Node{
						icons.Node(icon, 14, iconFg),
						nsgocore.Text{
							Content:   label,
							MaxLines:  1,
							Style:     nsgocore.Style{FontSize: 12, FlexGrow: 1},
							StyleFunc: appui.Colored(fg),
						},
					},
				}
			}

			if host != nil {
				_ = host.PluginVersion()
			}
			activePreviewPlugin := ws.PreviewPluginOverride()
			previewIsOpen := ws.IsPreviewOpen()

			moreItems := make([]nsgocore.Node, 0, 12)
			moreItems = append(moreItems,
				menuRow("inspector-more-open", tr.T("contextMenu.openWithDefaultApp"), icons.ExternalLink, false, func() {
					_ = ws.svc.OpenWithDefaultApp(curItem.ID)
				}),
				menuRow("inspector-more-reveal", tr.T("inspector.revealInFinder"), icons.FolderOpen, false, func() {
					_ = ws.svc.RevealInFinder(curItem.ID)
				}),
				menuRow("inspector-more-preview", tr.T("inspector.preview"), icons.Eye, false, func() {
					ws.SetPreviewPluginOverride("")
					ws.OpenPreview(curItem.ID)
				}),
			)
			if host != nil {
				pluginMoreActions := host.InspectorPluginActions(curItem)
				for _, act := range pluginMoreActions {
					if act.Placement != "more" {
						continue
					}
					a := act
					var iconFn func() *icons.Icon
					if a.IconPath != "" && a.Dir != "" {
						if loaded := host.loadPluginSVG(a.Dir, a.IconPath); loaded != nil {
							ic := icons.FromSVG(loaded)
							iconFn = func() *icons.Icon { return ic }
						}
					}
					if iconFn == nil {
						if a.Type == "preview" {
							iconFn = icons.Sparkles
						} else {
							iconFn = icons.ExternalLink
						}
					}
					isActive := previewIsOpen && a.Type == "preview" && activePreviewPlugin == a.PluginID
					label := a.Title
					if label == "" {
						label = tr.T("common.openPluginWindow")
					}
					rowChildren := []nsgocore.Node{
						icons.Node(iconFn, 14, func() nsgocore.Color {
							if isActive {
								return colors.Accent()
							}
							return colors.Muted()
						}),
						nsgocore.Text{
							Content:   label,
							MaxLines:  1,
							Style:     nsgocore.Style{FontSize: 12, FlexGrow: 1},
							StyleFunc: appui.Colored(colors.Text),
						},
					}
					if isActive {
						rowChildren = append(rowChildren, icons.Node(icons.Check, 13, colors.Accent))
					}
					moreItems = append(moreItems, nsgocore.View{
						TestID: "inspector-more-plugin-" + a.PluginID + "-" + a.ActionID,
						Label:  label,
						Role:   nsgocore.RoleButton,
						Style: nsgocore.Style{
							Direction:    nsgocore.Row,
							AlignItems:   nsgocore.AlignCenter,
							Height:       nsgocore.Pt(30),
							Padding:      nsgocore.Symmetric(0, 8),
							CornerRadius: 6,
							Gap:          8,
						},
						StyleFunc: func() nsgocore.Style {
							if isActive {
								return nsgocore.Style{
									Background: colors.Accent().Faded(0.12),
									Hover:      &nsgocore.Style{Background: colors.Accent().Faded(0.18)},
								}
							}
							return nsgocore.Style{
								Background: nsgocore.Transparent,
								Hover:      &nsgocore.Style{Background: colors.Hover()},
							}
						},
						OnPress: func(nsgocore.PressEvent) {
							moreOpen.Set(false)
							if a.Type == "preview" {
								ws.TogglePreviewPlugin(curItem.ID, a.PluginID)
								return
							}
							if err := host.OpenPluginWindow(a.PluginID, a.WindowID, &curItem); err != nil {
								ws.Toast(ui.ToastError, err.Error())
							}
						},
						Children: rowChildren,
					})
				}
			}
			if ws.AISearchAvailable() && (curItem.HasThumbnail || MediaKind(curItem) == "image") {
				moreItems = append(moreItems, menuRow("inspector-more-ai-similar", tr.T("aiSearch.findSimilarMenu"), icons.Sparkles, false, func() {
					ws.StartAIComposedSearch(curItem)
				}))
			}
			if desktop.CanQuickLook(cx) && curItem.FilePath != "" {
				moreItems = append(moreItems, menuRow("inspector-more-quicklook", tr.T("inspector.quickPreview"), icons.Eye, false, func() {
					desktop.QuickLook(cx, []string{curItem.FilePath}, 0)
				}))
			}
			moreItems = append(moreItems,
				appui.HairlineDivider(cx, nsgocore.Symmetric(3, 4)),
				menuRow("inspector-more-copy-path", tr.T("inspector.copyFilePath"), icons.Copy, false, func() {
					if curItem.FilePath != "" {
						_ = ws.svc.WriteClipboardText(curItem.FilePath)
						ws.Toast(ui.ToastInfo, tr.T("inspector.copied"))
					}
				}),
				menuRow("inspector-more-copy-id", tr.T("inspector.copyId"), icons.Copy, false, func() {
					ws.CopyItemIDs([]string{curItem.ID}, tr)
				}),
			)
			if strings.TrimSpace(curItem.URL) != "" {
				u := strings.TrimSpace(curItem.URL)
				moreItems = append(moreItems, menuRow("inspector-more-open-url", tr.T("inspector.openInBrowser"), icons.ExternalLink, false, func() {
					if err := core.OpenExternalURL(u); err != nil {
						ws.Toast(ui.ToastError, tr.T("inspector.openUrlFailed"))
					}
				}))
			}
			moreItems = append(moreItems,
				appui.HairlineDivider(cx, nsgocore.Symmetric(3, 4)),
				menuRow("inspector-more-trash", tr.T("inspector.moveToTrash"), icons.Trash, true, func() {
					ws.RequestDeleteSelected()
				}),
			)

			moreTr, moreOrigin, moreStart, moreEnd := overlayPopupMotion(cx, host, ws, nsgocore.PlaceBottom, nsgocore.AlignEnd)
			right = base.Popover{
				TestID:       "inspector-more-menu",
				Open:         moreOpen.Get,
				Placement:    nsgocore.PlaceBottom,
				Align:        nsgocore.AlignEnd,
				Offset:       4,
				Margin:       8,
				OnOpenChange: func(v bool, _ base.Reason) { moreOpen.Set(v) },
				Style: nsgocore.Style{
					Width:          nsgocore.Pt(28),
					Height:         nsgocore.Pt(28),
					CornerRadius:   7,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
				},
				StyleFunc: func() nsgocore.Style {
					if moreOpen.Get() {
						return nsgocore.Style{Background: colors.Pressed()}
					}
					return nsgocore.Style{
						Background: nsgocore.Transparent,
						Hover:      &nsgocore.Style{Background: colors.Hover()},
					}
				},
				PopupStyle: nsgocore.Style{
					Width:           nsgocore.Pt(200),
					Padding:         nsgocore.All(6),
					CornerRadius:    10,
					BorderWidth:     1,
					Gap:             2,
					TransformOrigin: moreOrigin,
					Transition:      moreTr,
				},
				PopupStyleFunc: func() nsgocore.Style {
					t, o, _, _ := overlayPopupMotion(cx, host, ws, nsgocore.PlaceBottom, nsgocore.AlignEnd)
					st := overlayPopupStyle(cx, host, ws, 10)
					st.TransformOrigin = o
					st.Transition = t
					return st
				},
				StartingStyle: moreStart,
				EndingStyle:   moreEnd,
				Trigger: nsgocore.View{
					TestID:   "inspector-more-btn",
					Label:    tr.T("inspector.title"),
					Style:    nsgocore.Style{Width: nsgocore.Pt(28), Height: nsgocore.Pt(28), AlignItems: nsgocore.AlignCenter, JustifyContent: nsgocore.JustifyCenter},
					Children: []nsgocore.Node{icons.Node(icons.Ellipsis, 15, colors.Muted)},
				},
				Children: moreItems,
			}
		} else if kind == 2 {
			left = nsgocore.Text{
				ContentFunc: func() string {
					return tr.Tf("inspector.selectedCount", map[string]any{"count": selCountMemo.Get()})
				},
				MaxLines:  1,
				Style:     nsgocore.Style{FontSize: 13, FontWeight: ui.Semibold},
				StyleFunc: appui.Colored(colors.Text),
			}
		} else {
			return nil
		}

		rightNodes := make([]nsgocore.Node, 0, 1)
		if right != nil {
			rightNodes = append(rightNodes, right)
		}

		return nsgocore.View{
			TestID: "inspector-header",
			Style: nsgocore.Style{
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifySpaceBetween,
				Height:         nsgocore.Pt(appui.PanelHeaderHeight),
				Padding:        nsgocore.Symmetric(0, 12),
				FlexShrink:     nsgocore.NoShrink,
				Gap:            6,
			},
			StyleFunc: func() nsgocore.Style {
				if isInsetShell(ws) {
					return nsgocore.Style{}
				}
				return nsgocore.Style{
					Borders:      nsgocore.Edges{Bottom: 1},
					BorderColors: nsgocore.EdgeColors{Bottom: colors.Border()},
				}
			},
			Children: append([]nsgocore.Node{left}, rightNodes...),
		}
	})

	return []nsgocore.Node{
		headerRow,
		ui.ScrollView{
			Style:        ui.FillRest,
			ContentStyle: nsgocore.Style{Padding: nsgocore.All(12), Gap: 12},
			Children: []nsgocore.Node{
				langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
					kind := selKindMemo.Get()
					if kind < 0 {
						return nil
					}
					if kind == 0 {
						if fid := ws.selectedFolderID.Get(); fid != "" {
							_ = ws.folders.Get()
							if folder, ok := ws.FolderIndex().ByID[fid]; ok {
								return renderInspectorFolder(cx, ws, tr, folder)
							}
						}
						return renderInspectorEmpty(cx, host, ws, tr)
					}
					if kind == 2 {
						return renderInspectorMulti(cx, host, ws, tr, selCountMemo)
					}
					item := ws.activeItem.Get()
					if item == nil {
						return renderInspectorEmpty(cx, host, ws, tr)
					}
					if ws.InspectorTab() == "plugin" && ws.IsPreviewOpen() {
						if slot := ws.PreviewPluginUI(); slot != nil && slot.Host != nil && slot.Host.HasContent() {
							return slot.Host.RenderEmbedded(cx)
						}
					}
					if ws.InspectorTab() == "pages" {
						return renderInspectorPagesTab(cx, host, ws, tr, item)
					}
					return renderInspectorSingle(cx, host, ws, tr, item)
				}),
			},
		},
	}
}

func inspectorSectionTitle(cx *nsgocore.Scope, title string, action nsgocore.Node) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	headerChildren := []nsgocore.Node{
		appui.Text(title, 11.5, ui.Semibold, colors.Text),
	}
	if action != nil {
		headerChildren = append(headerChildren, action)
	}
	return nsgocore.View{
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			MinHeight:      nsgocore.Pt(20),
			Padding:        nsgocore.Symmetric(0, 2),
		},
		Children: headerChildren,
	}
}

func inspectorCardSection(cx *nsgocore.Scope, title string, action nsgocore.Node, dashed bool, body []nsgocore.Node) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	borderStyle := nsgocore.BorderSolid
	if dashed {
		borderStyle = nsgocore.BorderDashed
	}
	return nsgocore.View{
		Style: nsgocore.Style{Gap: 5},
		Children: []nsgocore.Node{
			inspectorSectionTitle(cx, title, action),
			nsgocore.View{
				Style: nsgocore.Style{
					Width:        nsgocore.Pct(100),
					Padding:      nsgocore.All(9),
					CornerRadius: 8,
					BorderWidth:  1,
					BorderStyle:  borderStyle,
					Background:   nsgocore.Transparent,
					Gap:          6,
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{BorderColor: colors.Border()}
				},
				Children: body,
			},
		},
	}
}

func inspectorKVRow(cx *nsgocore.Scope, label string, value nsgocore.Node) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return nsgocore.View{
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			MinHeight:      nsgocore.Pt(20),
			Gap:            8,
		},
		Children: []nsgocore.Node{
			appui.Text(label, 11.5, ui.Regular, colors.Muted),
			value,
		},
	}
}

func renderInspectorPagesTab(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle, item *core.Item) nsgocore.Node {
	colors := ui.ColorsOf(cx)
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

	vp := ws.variantPrimary.Get()
	vList := ws.variantItems.Get()
	allPages := make([]core.Item, 0, 1+len(vList))
	if vp != nil {
		allPages = append(allPages, *vp)
		allPages = append(allPages, vList...)
	} else {
		allPages = append(allPages, *item)
	}
	primaryID := pageTargetID
	if vp != nil && vp.ID != "" {
		primaryID = vp.ID
	}

	pageRow := func(rowItem core.Item, pageIdx int, isPrimary bool) nsgocore.Node {
		imgPath := ItemImagePath(rowItem)
		isSelected := item.ID == rowItem.ID
		ext := strings.ToUpper(strings.TrimPrefix(rowItem.Extension, "."))
		meta := appui.FormatBytes(rowItem.Size)
		if rowItem.Width > 0 && rowItem.Height > 0 {
			meta = fmt.Sprintf("%s · %d×%d", ext, rowItem.Width, rowItem.Height)
		} else if ext != "" {
			meta = fmt.Sprintf("%s · %s", ext, meta)
		}

		thumbView := nsgocore.View{
			Style: nsgocore.Style{
				Width:        nsgocore.Pt(38),
				Height:       nsgocore.Pt(38),
				CornerRadius: 6,
				Overflow:     nsgocore.Hidden,
				FlexShrink:   nsgocore.NoShrink,
				BorderWidth:  2,
			},
			StyleFunc: func() nsgocore.Style {
				border := nsgocore.Transparent
				if isSelected {
					border = colors.Accent()
				}
				return nsgocore.Style{
					Background:  colors.Inset(),
					BorderColor: border,
				}
			},
			Children: []nsgocore.Node{
				thumb.Render(cx, thumb.Spec{
					ImagePath:       imgPath,
					Ext:             rowItem.Extension,
					MediaKind:       MediaKind(rowItem),
					BlurFn:          func() bool { return ws.prefs.Get().PrivacyMode },
					DocSize:         20,
					ResolveFileIcon: host.ResolveFileIcon,
				}),
			},
		}

		trailing := make([]nsgocore.Node, 0, 2)
		if isPrimary {
			trailing = append(trailing, appui.Badge(tr.T("variants.primaryBadge"), ui.BadgeNeutral))
		} else if vp != nil {
			vID := rowItem.ID
			trailing = append(trailing,
				appui.GhostIconButton("variant-set-primary-"+vID, icons.Crown, tr.T("variants.setPrimary"), 22, func() {
					ws.SetPrimaryVariant(primaryID, vID)
				}),
				appui.GhostIconButton("variant-unlink-"+vID, icons.Unlink, tr.T("variants.unlink"), 22, func() {
					ws.UnlinkVariant(primaryID, vID)
				}),
			)
		}

		testID := "inspector-variant-" + rowItem.ID
		if isPrimary {
			testID = "inspector-variant-primary"
		}

		return nsgocore.View{
			TestID: testID,
			Role:   nsgocore.RoleButton,
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Padding:      nsgocore.Symmetric(5, 6),
				CornerRadius: 7,
				Gap:          8,
			},
			StyleFunc: func() nsgocore.Style {
				if isSelected {
					return nsgocore.Style{Background: colors.Hover()}
				}
				return nsgocore.Style{
					Background: nsgocore.Transparent,
					Hover:      &nsgocore.Style{Background: colors.Hover()},
				}
			},
			OnPress: func(nsgocore.PressEvent) { ws.SelectOrPreviewVariant(rowItem) },
			OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
				if vp != nil {
					ws.PopupMenu(pageItemContextMenu(ws, tr, primaryID, allPages, rowItem, pageIdx), ev.PagePosition)
				}
			},
			Children: append([]nsgocore.Node{
				icons.Node(icons.GripVertical, 12, colors.Faint),
				thumbView,
				nsgocore.View{
					Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0), Gap: 2},
					Children: []nsgocore.Node{
						nsgocore.Text{
							Content:   rowItem.Name,
							MaxLines:  1,
							Style:     nsgocore.Style{FontSize: 12, FontWeight: ui.Medium},
							StyleFunc: appui.Colored(colors.Text),
						},
						nsgocore.Text{
							Content:   meta,
							MaxLines:  1,
							Style:     nsgocore.Style{FontSize: 10.5},
							StyleFunc: appui.Colored(colors.Muted),
						},
					},
				},
			}, trailing...),
		}
	}

	listRows := make([]nsgocore.Node, 0, len(allPages))
	for i, p := range allPages {
		listRows = append(listRows, pageRow(p, i, i == 0))
	}

	var headerAction nsgocore.Node
	if vp != nil && len(allPages) > 1 {
		headerAction = renderVariantSortControls(cx, host, ws, tr, "inspector-variant", primaryID, allPages)
	}

	listCard := inspectorCardSection(
		cx,
		tr.Tf("variants.titleCount", map[string]any{"count": len(allPages)}),
		headerAction,
		false,
		listRows,
	)

	dropZone := nsgocore.View{
		TestID: "inspector-pages-drop",
		Role:   nsgocore.RoleButton,
		Style: nsgocore.Style{
			Width:          nsgocore.Pct(100),
			MinHeight:      nsgocore.Pt(56),
			Padding:        nsgocore.Symmetric(12, 10),
			CornerRadius:   8,
			BorderWidth:    1,
			BorderStyle:    nsgocore.BorderDashed,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			Gap:            4,
		},
		StyleFunc: func() nsgocore.Style {
			if pagesDrop.Highlighted() {
				return nsgocore.Style{
					Background:  colors.Accent().Faded(0.08),
					BorderColor: colors.Accent(),
				}
			}
			return nsgocore.Style{
				Background:  nsgocore.Transparent,
				BorderColor: colors.Border(),
				Hover:       &nsgocore.Style{Background: colors.Hover()},
			}
		},
		OnPress: func(nsgocore.PressEvent) {
			ws.PickAndAddVariantFile(primaryID)
		},
		OnFileDragEnter: pagesDrop.OnFileDragEnter,
		OnFileDragLeave: pagesDrop.OnFileDragLeave,
		OnFileDrop:      pagesDrop.OnFileDrop,
		Desktop:         pagesDrop.DesktopProps(),
		Children: []nsgocore.Node{
			icons.Node(icons.ImagePlus, 16, colors.Muted),
			appui.Text(tr.T("variants.dropToAddPages"), 11.5, ui.Regular, colors.Muted),
		},
	}

	return nsgocore.View{
		TestID:   "inspector-pages-tab",
		Style:    nsgocore.Style{Gap: 10},
		Children: []nsgocore.Node{listCard, dropZone},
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
				icons.Node(c.Icon, 16, func() nsgocore.Color {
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
					return overlayPopupStyle(cx, host, ws, 10)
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
								StyleFunc: appui.Colored(colors.Text),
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
			appui.Text(strings.ToUpper(tr.T("inspector.libraryPath")), 10.5, ui.Semibold, colors.Faint),
			appui.Button(appui.ButtonSpec{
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
			}),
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
			inspectorKVRow(cx, "ID", nsgocore.View{
				TestID: "inspector-library-id",
				Style: nsgocore.Style{
					Direction:  nsgocore.Row,
					AlignItems: nsgocore.AlignCenter,
					Gap:        4,
					MinWidth:   nsgocore.Pt(0),
					FlexShrink: nsgocore.Shrink(1),
				},
				Children: []nsgocore.Node{
					nsgocore.Text{
						Content:   lib.ID,
						MaxLines:  1,
						Style:     nsgocore.Style{FontSize: 11, FontFamily: ui.Mono, FlexShrink: nsgocore.Shrink(1)},
						StyleFunc: appui.Colored(colors.Muted),
					},
					appui.GhostIconButton("inspector-library-copy-id", icons.Copy, tr.T("inspector.copyId"), 20, func() {
						if ws.svc != nil {
							_ = ws.svc.WriteClipboardText(lib.ID)
						} else if ws.host != nil {
							_ = ws.host.WriteTextToClipboard(lib.ID)
						}
						ws.Toast(ui.ToastInfo, tr.T("inspector.idCopied"))
					}),
				},
			}),
			appui.HairlineDivider(cx, nsgocore.Edges{}),
			pathRow,
		},
	}
}

func renderInspectorFolder(cx *nsgocore.Scope, ws *Workspace, tr *i18n.Bundle, folder core.Folder) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	idx := ws.FolderIndex()
	count := subfolderItemCount(folder, ws.folderPreviews.Get()[folder.ID])
	path := idx.PathOf(folder.ID)
	if path == "" {
		path = folder.Name
	}
	return nsgocore.View{
		TestID: "inspector-folder-info",
		Style:  nsgocore.Style{Gap: 10},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 10},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{
							Width:          nsgocore.Pt(40),
							Height:         nsgocore.Pt(40),
							CornerRadius:   10,
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifyCenter,
							FlexShrink:     nsgocore.NoShrink,
						},
						StyleFunc: appui.Filled(colors.Inset),
						Children:  []nsgocore.Node{icons.Node(icons.Folder, 20, colors.Accent)},
					},
					nsgocore.Text{
						Content:   folder.Name,
						MaxLines:  2,
						Style:     nsgocore.Style{FontSize: 15, FontWeight: ui.Semibold, FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
						StyleFunc: appui.Colored(colors.Text),
					},
				},
			},
			appui.HairlineDivider(cx, nsgocore.Edges{}),
			libraryMetaRow(cx, tr.T("inspector.folderItems"), fmt.Sprintf("%d", count)),
			libraryMetaRow(cx, tr.T("inspector.folderSubfolders"), fmt.Sprintf("%d", len(idx.Children[folder.ID]))),
			libraryMetaRow(cx, tr.T("inspector.createdAt"), formatUnixDate(folder.CreatedAt)),
			inspectorKVRow(cx, tr.T("inspector.folderPath"), nsgocore.Text{
				Content:   path,
				MaxLines:  2,
				Style:     nsgocore.Style{FontSize: 12, FontWeight: ui.Medium, TextAlign: nsgocore.TextAlignEnd, FlexShrink: nsgocore.Shrink(1), MinWidth: nsgocore.Pt(0)},
				StyleFunc: appui.Colored(colors.Text),
			}),
			inspectorKVRow(cx, "ID", nsgocore.View{
				Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4, MinWidth: nsgocore.Pt(0), FlexShrink: nsgocore.Shrink(1)},
				Children: []nsgocore.Node{
					nsgocore.Text{
						Content:   folder.ID,
						MaxLines:  1,
						Style:     nsgocore.Style{FontSize: 11, FontFamily: ui.Mono, FlexShrink: nsgocore.Shrink(1)},
						StyleFunc: appui.Colored(colors.Muted),
					},
					appui.GhostIconButton("inspector-folder-copy-id", icons.Copy, tr.T("inspector.copyId"), 20, func() {
						_ = ws.svc.WriteClipboardText(folder.ID)
						ws.Toast(ui.ToastInfo, tr.T("inspector.idCopied"))
					}),
				},
			}),
			appui.FullWidthButton(ui.ButtonOutline, "inspector-folder-open", tr.T("inspector.folderOpen"), icons.FolderOpen, func() {
				ws.Navigate(NavFolder, folder.ID)
			}),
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
			appui.Text(label, 12, ui.Regular, colors.Muted),
			appui.Text(value, 12, ui.Medium, colors.Text),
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

func renderInspectorMulti(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle, selCountMemo *nsgocore.Memo[int]) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	folderPopOpen := nsgocore.NewSignal(cx, false)
	batchTagDraft := nsgocore.NewSignal(cx, "")

	opts := ws.FolderIndex().Options
	pickerOpts := make([]appui.FolderPickerOption, 0, len(opts))
	for _, fOpt := range opts {
		pickerOpts = append(pickerOpts, appui.FolderPickerOption{ID: fOpt.ID, Name: fOpt.Name})
	}

	children := []nsgocore.Node{
		nsgocore.Text{
			ContentFunc: func() string {
				n := max(selCountMemo.Get(), 0)
				if n == 1 {
					return tr.Tf("multiInspector.selectedCount_one", map[string]any{"count": 1})
				}
				return tr.Tf("multiInspector.selectedCount_other", map[string]any{"count": n})
			},
			MaxLines:  1,
			Style:     nsgocore.Style{FontSize: 15, FontWeight: ui.Semibold},
			StyleFunc: appui.Colored(colors.Text),
		},
		nsgocore.Text{
			ContentFunc: func() string {
				totalBytes := ws.SelectedTotalSize(ws.selectedIDs.Get())
				return fmt.Sprintf("%s: %s", tr.T("multiInspector.totalSize"), appui.FormatBytes(totalBytes))
			},
			MaxLines:  1,
			Style:     nsgocore.Style{FontSize: 12, FontWeight: ui.Regular},
			StyleFunc: appui.Colored(colors.Muted),
		},
	}

	if picker := folderPickerPopover(cx, host, ws, appui.FolderPickerSpec{
		TestID:        "inspector-multi-folder",
		TriggerTestID: "inspector-multi-folder-btn",
		TriggerText:   tr.T("multiInspector.addToFolder"),
		Open:          folderPopOpen,
		Options:       pickerOpts,
		OnSelect: func(folderID string) {
			for _, id := range ws.selectedIDs.GetUntracked() {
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
			for _, id := range ws.selectedIDs.GetUntracked() {
				_ = ws.svc.AddTagToItem(id, trimmed)
			}
			batchTagDraft.Set("")
			ws.RefreshAll()
		},
	}))

	children = append(children, nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
		n := max(selCountMemo.Get(), 0)
		return appui.FullWidthButton(ui.ButtonOutline, "inspector-multi-copy-ids", tr.Tf("contextMenu.copyIds", map[string]any{"count": n}), icons.Copy, func() {
			ws.CopyItemIDs(ws.selectedIDs.GetUntracked(), tr)
		})
	}))

	if ws.nav.Get() == NavTrash {
		children = append(children,
			appui.FullWidthButton(ui.ButtonSecondary, "inspector-batch-restore", tr.T("multiInspector.restore"), nil, func() {
				_ = ws.svc.BatchRestoreFromTrash(ws.selectedIDs.GetUntracked())
				ws.ClearSelection()
				ws.RefreshAll()
			}),
			appui.FullWidthButton(ui.ButtonDanger, "inspector-batch-delete", tr.T("multiInspector.deletePermanently"), icons.Trash, func() {
				ws.RequestDeleteSelected()
			}),
		)
	} else {
		if host != nil && host.pluginHost != nil && !isPluginPageNav(ws.nav.Get()) {
			actCtx := ws.BuildPluginItemContext(ws.selectedIDs.GetUntracked(), nil)
			for _, pa := range host.pluginHost.Actions(actCtx) {
				if pa.Target != "multi" {
					continue
				}
				act := pa
				if len(act.Items) > 0 {
					btns := make([]nsgocore.Node, 0, len(act.Items))
					for _, sub := range act.Items {
						s := sub
						btns = append(btns, nsgocore.View{
							TestID: "inspector-plugin-action-" + s.ID,
							Label:  s.Title,
							Role:   nsgocore.RoleButton,
							Style: nsgocore.Style{
								FlexGrow:       1,
								Height:         nsgocore.Pt(28),
								CornerRadius:   7,
								BorderWidth:    1,
								AlignItems:     nsgocore.AlignCenter,
								JustifyContent: nsgocore.JustifyCenter,
							},
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{
									Background:  colors.Surface(),
									BorderColor: colors.Border(),
									Hover:       &nsgocore.Style{Background: colors.Hover()},
								}
							},
							OnPress: func(nsgocore.PressEvent) {
								ws.ExecutePluginAction(s.ID, actCtx)
							},
							Children: []nsgocore.Node{
								appui.Text(s.Title, 11.5, ui.Medium, colors.Text),
							},
						})
					}
					children = append(children, nsgocore.View{
						TestID: "inspector-plugin-action-group-" + act.ID,
						Style:  nsgocore.Style{Gap: 6},
						Children: []nsgocore.Node{
							appui.Text(act.Title, 11.5, ui.Medium, colors.Muted),
							nsgocore.View{
								Style:    nsgocore.Style{Direction: nsgocore.Row, Gap: 6},
								Children: btns,
							},
						},
					})
				} else {
					children = append(children, appui.FullWidthButton(ui.ButtonOutline, "inspector-plugin-action-"+act.ID, act.Title, icons.Sparkles, func() {
						ws.ExecutePluginAction(act.ID, actCtx)
					}))
				}
			}
		}
		children = append(children,
			appui.FullWidthButton(ui.ButtonOutline, "inspector-group-variants", tr.T("variants.groupSelected"), icons.Layers, func() {
				if sel := ws.selectedIDs.GetUntracked(); len(sel) > 0 {
					ws.GroupSelectedAsVariants(sel[0])
				}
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
	saved := *item
	var renameTimer *time.Timer
	disposed := false

	currentRating := func() int {
		if cur := ws.activeItem.GetUntracked(); cur != nil && cur.ID == item.ID {
			return cur.Rating
		}
		return saved.Rating
	}

	persistDetails := func(note, rawURL string, rating int, prompt string, syncActive bool) {
		if ws.svc == nil {
			return
		}
		cleanURL := strings.TrimSpace(rawURL)
		if note == saved.Note && cleanURL == saved.URL && rating == saved.Rating && prompt == saved.Prompt {
			return
		}
		updated, err := ws.svc.UpdateItemDetails(item.ID, note, rawURL, rating, prompt)
		if err != nil {
			ws.Toast(ui.ToastError, err.Error())
			return
		}
		if updated != nil {
			saved = *updated
			if syncActive {
				ws.activeItem.Set(updated)
			}
			ws.ApplyItemMetadataUpdate(updated)
		} else {
			saved.Note = note
			saved.URL = cleanURL
			saved.Rating = rating
			saved.Prompt = prompt
		}
	}

	commitRename := func(raw string, syncActive bool) {
		if renameTimer != nil {
			renameTimer.Stop()
			renameTimer = nil
		}
		if ws.svc == nil {
			return
		}
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || trimmed == saved.Name {
			return
		}
		updated, err := ws.svc.RenameItem(item.ID, trimmed)
		if err != nil {
			ws.Toast(ui.ToastError, err.Error())
			return
		}
		if updated != nil {
			saved.Name = updated.Name
			saved.Filename = updated.Filename
			saved.FilePath = updated.FilePath
			saved.UpdatedAt = updated.UpdatedAt
			if syncActive {
				ws.activeItem.Set(updated)
			}
			ws.ApplyItemMetadataUpdate(updated)
		}
	}

	cx.Cleanup(func() {
		disposed = true
		if renameTimer != nil {
			renameTimer.Stop()
			renameTimer = nil
		}
		if !ws.isDisposed() {
			commitRename(nameSignal.GetUntracked(), false)
		}
	})

	imgPath := ItemImagePath(*item)
	thumbNode := thumb.Render(cx, thumb.Spec{
		ImagePath:       imgPath,
		Ext:             item.Extension,
		MediaKind:       MediaKind(*item),
		BlurFn:          func() bool { return ws.prefs.Get().PrivacyMode },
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

	folderIdx := ws.FolderIndex()
	_ = ws.folders.Get()
	folderChips := make([]nsgocore.Node, 0, len(item.Folders))
	for _, fid := range item.Folders {
		id := fid
		fullPath := folderIdx.PathOf(id)
		leafName := ""
		parentPath := ""
		if f, ok := folderIdx.ByID[id]; ok && strings.TrimSpace(f.Name) != "" {
			leafName = strings.TrimSpace(f.Name)
		}
		if fullPath != "" {
			parts := strings.Split(fullPath, " / ")
			if leafName == "" && len(parts) > 0 {
				leafName = strings.TrimSpace(parts[len(parts)-1])
			}
			if len(parts) > 1 {
				parentPath = strings.Join(parts[:len(parts)-1], " / ")
			}
		} else if leafName != "" {
			fullPath = leafName
		} else {
			leafName = id
			fullPath = id
		}

		isCurrent := func() bool { return ws.nav.Get() == NavFolder && ws.folderID.Get() == id }
		textChildren := []nsgocore.Node{
			nsgocore.Text{
				Content:   leafName,
				MaxLines:  1,
				Style:     nsgocore.Style{FontSize: 12, FontWeight: ui.Medium, MinWidth: nsgocore.Pt(0)},
				StyleFunc: appui.Colored(colors.Text),
			},
		}
		if parentPath != "" {
			textChildren = append(textChildren, nsgocore.Text{
				Content:   parentPath,
				MaxLines:  1,
				Style:     nsgocore.Style{FontSize: 10.5, MinWidth: nsgocore.Pt(0)},
				StyleFunc: appui.Colored(colors.Muted),
			})
		}

		folderChips = append(folderChips, nsgocore.View{
			TestID:  "inspector-folder-" + id,
			Label:   fullPath,
			Tooltip: appui.Text(fullPath, 11.5, ui.Regular, colors.Text),
			Role:    nsgocore.RoleButton,
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Width:        nsgocore.Pct(100),
				MinWidth:     nsgocore.Pt(0),
				Padding:      nsgocore.Symmetric(5, 6),
				CornerRadius: 6,
				Gap:          7,
				Overflow:     nsgocore.Hidden,
			},
			StyleFunc: func() nsgocore.Style {
				if isCurrent() {
					return nsgocore.Style{Background: colors.Pressed()}
				}
				return nsgocore.Style{
					Background: nsgocore.Transparent,
					Hover:      &nsgocore.Style{Background: colors.Hover()},
				}
			},
			OnPress: func(nsgocore.PressEvent) { ws.Navigate(NavFolder, id) },
			Children: []nsgocore.Node{
				nsgocore.View{
					Style:    nsgocore.Style{FlexShrink: nsgocore.NoShrink},
					Children: []nsgocore.Node{icons.Node(icons.Folder, 14, colors.Muted)},
				},
				nsgocore.View{
					Style:    nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0), Gap: 1, Overflow: nsgocore.Hidden},
					Children: textChildren,
				},
				nsgocore.View{
					TestID: "inspector-folder-" + id + "-remove",
					Label:  "Remove " + leafName,
					Role:   nsgocore.RoleButton,
					Style: nsgocore.Style{
						Width:          nsgocore.Pt(20),
						Height:         nsgocore.Pt(20),
						CornerRadius:   5,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
						FlexShrink:     nsgocore.NoShrink,
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{
							Background: nsgocore.Transparent,
							Hover:      &nsgocore.Style{Background: colors.Pressed()},
						}
					},
					OnPress: func(nsgocore.PressEvent) {
						_ = ws.svc.RemoveItemFromFolder(item.ID, id)
						ws.RefreshAll()
					},
					Children: []nsgocore.Node{icons.Node(icons.X, 11, colors.Muted)},
				},
			},
		})
	}
	var unassignedOpts []appui.FolderPickerOption
	for _, fOpt := range folderIdx.Options {
		if slices.Contains(item.Folders, fOpt.ID) {
			continue
		}
		unassignedOpts = append(unassignedOpts, appui.FolderPickerOption{ID: fOpt.ID, Name: fOpt.Name})
	}

	extLabel := strings.ToUpper(strings.TrimPrefix(item.Extension, "."))
	if extLabel == "" {
		extLabel = "-"
	}
	dimLabel := "-"
	if item.Width > 0 && item.Height > 0 {
		dimLabel = fmt.Sprintf("%d × %d", item.Width, item.Height)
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

	var folderAddAction nsgocore.Node
	folderTr, folderOrigin, folderStart, folderEnd := overlayPopupMotion(cx, host, ws, nsgocore.PlaceBottom, nsgocore.AlignEnd)
	if len(unassignedOpts) > 0 {
		folderRows := make([]nsgocore.Node, 0, len(unassignedOpts))
		for _, opt := range unassignedOpts {
			o := opt
			folderRows = append(folderRows, appui.MenuActionRow(cx, "inspector-add-folder-"+o.ID, o.Name, icons.Folder, func() {
				addFolderOpen.Set(false)
				if err := ws.svc.AddItemToFolder(item.ID, o.ID); err != nil {
					ws.Toast(ui.ToastError, err.Error())
					return
				}
				ws.RefreshAll()
			}))
		}
		folderAddAction = base.Popover{
			TestID:       "inspector-add-folder",
			Open:         addFolderOpen.Get,
			Placement:    nsgocore.PlaceBottom,
			Align:        nsgocore.AlignEnd,
			Offset:       4,
			Margin:       8,
			OnOpenChange: func(v bool, _ base.Reason) { addFolderOpen.Set(v) },
			Style: nsgocore.Style{
				Width:          nsgocore.Pt(22),
				Height:         nsgocore.Pt(22),
				CornerRadius:   6,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
			},
			StyleFunc: func() nsgocore.Style {
				if addFolderOpen.Get() {
					return nsgocore.Style{Background: colors.Pressed()}
				}
				return nsgocore.Style{
					Background: nsgocore.Transparent,
					Hover:      &nsgocore.Style{Background: colors.Hover()},
				}
			},
			PopupStyle: nsgocore.Style{
				Width:           nsgocore.Pt(200),
				Padding:         nsgocore.All(6),
				CornerRadius:    10,
				BorderWidth:     1,
				Gap:             2,
				TransformOrigin: folderOrigin,
				Transition:      folderTr,
			},
			PopupStyleFunc: func() nsgocore.Style {
				t, o, _, _ := overlayPopupMotion(cx, host, ws, nsgocore.PlaceBottom, nsgocore.AlignEnd)
				st := overlayPopupStyle(cx, host, ws, 10)
				st.TransformOrigin = o
				st.Transition = t
				return st
			},
			StartingStyle: folderStart,
			EndingStyle:   folderEnd,
			Trigger: nsgocore.View{
				TestID:   "inspector-add-folder-btn",
				Label:    tr.T("inspector.addToFolder"),
				Style:    nsgocore.Style{Width: nsgocore.Pt(22), Height: nsgocore.Pt(22), AlignItems: nsgocore.AlignCenter, JustifyContent: nsgocore.JustifyCenter},
				Children: []nsgocore.Node{icons.Node(icons.Plus, 13, colors.Muted)},
			},
			Children: folderRows,
		}
	}

	folderBody := []nsgocore.Node{
		nsgocore.View{
			Style:    nsgocore.Style{Width: nsgocore.Pct(100), MinWidth: nsgocore.Pt(0), Gap: 2},
			Children: folderChips,
		},
	}
	if len(folderChips) == 0 {
		folderBody = []nsgocore.Node{
			nsgocore.View{
				Style:    nsgocore.Style{Padding: nsgocore.Symmetric(4, 0), AlignItems: nsgocore.AlignCenter},
				Children: []nsgocore.Node{appui.Text(tr.T("inspector.noFolder"), 11.5, ui.Regular, colors.Faint)},
			},
		}
	}

	tagBody := []nsgocore.Node{
		nsgocore.View{
			Style:    nsgocore.Style{Direction: nsgocore.Row, Wrap: nsgocore.Wrap, Gap: 6},
			Children: tagNodes,
		},
	}
	if len(tagNodes) == 0 {
		tagBody = []nsgocore.Node{
			nsgocore.View{
				Style:    nsgocore.Style{Padding: nsgocore.Symmetric(4, 0), AlignItems: nsgocore.AlignCenter},
				Children: []nsgocore.Node{appui.Text(tr.T("inspector.noTags"), 11.5, ui.Regular, colors.Faint)},
			},
		}
	}

	inputBg := func() nsgocore.Color {
		return sharedtheme.RoleColor(cx, "inputBg")
	}
	transparentInputStyle := nsgocore.Style{
		CornerRadius: 8,
		BorderWidth:  1,
	}
	transparentInputStyleFunc := func() nsgocore.Style {
		return nsgocore.Style{
			Background:   inputBg(),
			BorderColor:  colors.Border(),
			FocusVisible: ui.FocusRing(-1),
		}
	}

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
			Desktop:         pagesDrop.DesktopProps(),
			OnPan: func(ev nsgocore.PanEvent) {
				if ev.Phase == nsgocore.GestureBegan {
					heroDragStarted = ws.StartItemDrag(cx, item.ID, func() {
						heroDragStarted = false
					})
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
	}

	if item.IsLinked {
		linkedCopy := *item
		isBroken := linkedCopy.LinkStatus != "" && linkedCopy.LinkStatus != core.LinkStatusOK
		badgeIcon := icons.ExternalLink
		accentColor := colors.Accent
		if isBroken {
			badgeIcon = icons.Unlink
			accentColor = colors.Danger
		}
		curSyncMode := linkedCopy.LinkSyncMode
		if curSyncMode == "" {
			curSyncMode = ws.svc.GetCrossLibrarySettings().DefaultLinkSync
		}
		syncOpts := []appui.SegmentedOption{
			{Value: core.LinkSyncModeBidirectional, TestID: "inspector-link-sync-bidirectional", Label: tr.T("crossLibrary.syncBidirectional")},
			{Value: core.LinkSyncModeLocal, TestID: "inspector-link-sync-local", Label: tr.T("crossLibrary.syncLocal")},
		}
		children = append(children, nsgocore.View{
			TestID: "inspector-cross-library-card",
			Style: nsgocore.Style{
				Width:        nsgocore.Pct(100),
				Padding:      nsgocore.All(10),
				CornerRadius: 8,
				BorderWidth:  1,
				Gap:          8,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{
					Background:  colors.Surface(),
					BorderColor: colors.Border(),
				}
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
					Children: []nsgocore.Node{
						icons.Node(badgeIcon, 14, accentColor),
						appui.Text(formatCrossLibraryLinkStatus(tr, linkedCopy), 12, ui.Medium, accentColor),
					},
				},
				segmentedControl(cx, host, ws, "inspector-link-sync-mode", syncOpts, func() string { return curSyncMode }, func(v string) {
					if _, err := ws.svc.SetItemLinkSyncMode(linkedCopy.ID, v); err != nil {
						ws.Toast(ui.ToastError, err.Error())
						return
					}
					ws.Toast(ui.ToastSuccess, tr.T("crossLibrary.syncModeUpdated"))
					ws.RefreshAll()
				}),
				nsgocore.View{
					Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 6},
					Children: []nsgocore.Node{
						appui.OutlineButton("inspector-link-jump-source", tr.T("crossLibrary.jumpToSource"), nil, func() {
							ws.JumpToLinkedSource(linkedCopy)
						}),
						appui.SecondaryButton("inspector-link-materialize", tr.T("crossLibrary.materialize"), nil, func() {
							if _, err := ws.svc.MaterializeLinkedItem(linkedCopy.ID); err != nil {
								ws.Toast(ui.ToastError, err.Error())
								return
							}
							ws.Toast(ui.ToastSuccess, tr.T("crossLibrary.materializedToast"))
							ws.RefreshAll()
						}),
					},
				},
			},
		})
	}

	children = append(children,
		appui.Input(appui.InputSpec{
			TestID:      "inspector-rename",
			Placeholder: tr.T("inspector.filename"),
			Value:       nameSignal.Get,
			OnChange: func(v string) {
				nameSignal.Set(v)
				if renameTimer != nil {
					renameTimer.Stop()
					renameTimer = nil
				}
				if strings.TrimSpace(v) == "" {
					return
				}
				renameTimer = time.AfterFunc(300*time.Millisecond, func() {
					ws.postUI(func() {
						if !disposed && !ws.isDisposed() {
							commitRename(nameSignal.GetUntracked(), false)
						}
					})
				})
			},
			FullWidth: true,
			Style: nsgocore.Style{
				TextAlign:    nsgocore.TextAlignCenter,
				FontWeight:   ui.Medium,
				CornerRadius: 6,
				BorderWidth:  1,
				Background:   nsgocore.Transparent,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{
					Background:   nsgocore.Transparent,
					BorderColor:  nsgocore.Transparent,
					Hover:        &nsgocore.Style{BorderColor: colors.Border()},
					FocusVisible: ui.FocusRing(-1),
				}
			},
			OnSubmit: func(v string) {
				commitRename(v, true)
			},
		}),
		nsgocore.View{
			Style: nsgocore.Style{Gap: 5},
			Children: []nsgocore.Node{
				inspectorSectionTitle(cx, tr.T("inspector.note"), nil),
				appui.Input(appui.InputSpec{
					TestID:      "inspector-note",
					Multiline:   true,
					Placeholder: tr.T("inspector.notePlaceholder"),
					Value:       noteSignal.Get,
					OnChange: func(v string) {
						noteSignal.Set(v)
						persistDetails(v, urlSignal.GetUntracked(), currentRating(), promptSignal.GetUntracked(), false)
					},
					FullWidth: true,
					Style:     transparentInputStyle,
					StyleFunc: transparentInputStyleFunc,
				}),
			},
		},
		inspectorCardSection(
			cx,
			tr.Tf("inspector.foldersCount", map[string]any{"count": len(item.Folders)}),
			folderAddAction,
			len(folderChips) == 0,
			folderBody,
		),
		nsgocore.View{
			Style: nsgocore.Style{Gap: 5},
			Children: []nsgocore.Node{
				inspectorCardSection(
					cx,
					tr.T("inspector.tags"),
					nil,
					len(tagNodes) == 0,
					tagBody,
				),
				appui.Input(appui.InputSpec{
					TestID:      "inspector-add-tag",
					Placeholder: tr.T("inspector.addTag"),
					Value:       newTagSignal.Get,
					OnChange:    newTagSignal.Set,
					FullWidth:   true,
					Style:       transparentInputStyle,
					StyleFunc:   transparentInputStyleFunc,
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
			},
		},
	)

	if len(item.Palette) > 0 {
		paletteHex := strings.Join(item.Palette, ", ")
		children = append(children, inspectorCardSection(
			cx,
			tr.T("inspector.colorPalette"),
			appui.GhostIconButton("inspector-palette-copy", icons.Copy, tr.T("inspector.copied"), 22, func() {
				_ = ws.svc.WriteClipboardText(paletteHex)
				ws.Toast(ui.ToastInfo, tr.T("inspector.copied"))
			}),
			false,
			[]nsgocore.Node{
				appui.ColorSwatchBar(cx, item.Palette, func() string { return firstOrEmpty(ws.filters.Get().Colors) }, ws.ToggleColorFilter, "inspector-palette"),
			},
		))
	}

	copyIDValue := ws.ItemCopyID(item.ID)
	children = append(children,
		inspectorCardSection(
			cx,
			tr.T("inspector.metadata"),
			nil,
			false,
			[]nsgocore.Node{
				inspectorKVRow(cx, tr.T("inspector.rating"), appui.RatingStars(cx, func() int {
					if cur := ws.activeItem.Get(); cur != nil && cur.ID == item.ID {
						return cur.Rating
					}
					return item.Rating
				}, func(r int) {
					persistDetails(noteSignal.GetUntracked(), urlSignal.GetUntracked(), r, promptSignal.GetUntracked(), true)
				}, 5, "inspector-rating")),
				inspectorKVRow(cx, "ID", nsgocore.View{
					TestID: "inspector-item-id",
					Style: nsgocore.Style{
						Direction:  nsgocore.Row,
						AlignItems: nsgocore.AlignCenter,
						Gap:        4,
						MinWidth:   nsgocore.Pt(0),
						FlexShrink: nsgocore.Shrink(1),
					},
					Children: []nsgocore.Node{
						nsgocore.Text{
							Content:   copyIDValue,
							MaxLines:  1,
							Style:     nsgocore.Style{FontSize: 11, FontFamily: ui.Mono, FlexShrink: nsgocore.Shrink(1)},
							StyleFunc: appui.Colored(colors.Muted),
						},
						appui.GhostIconButton("inspector-copy-id", icons.Copy, tr.T("inspector.copyId"), 20, func() {
							ws.CopyItemIDs([]string{item.ID}, tr)
						}),
					},
				}),
				inspectorKVRow(cx, tr.T("inspector.format"), appui.Text(extLabel, 11.5, ui.Medium, colors.Text)),
				inspectorKVRow(cx, tr.T("inspector.dimensions"), appui.Text(dimLabel, 11.5, ui.Medium, colors.Text)),
				inspectorKVRow(cx, tr.T("inspector.size"), appui.Text(appui.FormatBytes(item.Size), 11.5, ui.Medium, colors.Text)),
				inspectorKVRow(cx, tr.T("inspector.importedAt"), appui.Text(formatUnixDate(item.CreatedAt), 11.5, ui.Medium, colors.Text)),
			},
		),
		nsgocore.View{
			Style: nsgocore.Style{Gap: 5},
			Children: []nsgocore.Node{
				inspectorSectionTitle(cx, tr.T("inspector.sourceUrl"), nil),
				appui.Input(appui.InputSpec{
					TestID:      "inspector-url",
					Placeholder: tr.T("inspector.urlPlaceholder"),
					Value:       urlSignal.Get,
					OnChange: func(v string) {
						urlSignal.Set(v)
						persistDetails(noteSignal.GetUntracked(), v, currentRating(), promptSignal.GetUntracked(), false)
					},
					FullWidth: true,
					Style:     transparentInputStyle,
					StyleFunc: transparentInputStyleFunc,
				}),
			},
		},
		nsgocore.View{
			Style: nsgocore.Style{Gap: 5},
			Children: []nsgocore.Node{
				inspectorSectionTitle(cx, tr.T("inspector.prompt"), nil),
				appui.Input(appui.InputSpec{
					TestID:      "inspector-prompt",
					Multiline:   true,
					Placeholder: tr.T("inspector.promptPlaceholder"),
					Value:       promptSignal.Get,
					OnChange: func(v string) {
						promptSignal.Set(v)
						persistDetails(noteSignal.GetUntracked(), urlSignal.GetUntracked(), currentRating(), v, false)
					},
					FullWidth: true,
					Style:     transparentInputStyle,
					StyleFunc: transparentInputStyleFunc,
				}),
			},
		},
	)

	if len(item.Versions) > 0 {
		verNodes := make([]nsgocore.Node, 0, len(item.Versions))
		for _, ver := range item.Versions {
			v := ver
			verNodes = append(verNodes, appui.SurfaceBox(cx, appui.SurfaceBoxSpec{
				TestID: "inspector-version-" + v.ID,
				Style:  compactRowStyle,
				Children: []nsgocore.Node{
					nsgocore.Text{
						Content:   fmt.Sprintf("%s (%s)", v.Filename, appui.FormatBytes(v.Size)),
						MaxLines:  1,
						Style:     nsgocore.Style{FontSize: 11, FlexGrow: 1},
						StyleFunc: appui.Colored(colors.Muted),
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
		children = append(children, inspectorCardSection(
			cx,
			tr.Tf("versions.titleCount", map[string]any{"count": len(item.Versions)}),
			nil,
			false,
			verNodes,
		))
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
			if act.Placement == "more" {
				continue
			}
			a := act
			label := a.Title
			if label == "" {
				label = tr.T("common.openPluginWindow")
			}
			iconFn := icons.ExternalLink
			if a.Type == "preview" {
				iconFn = icons.Sparkles
			}
			btns = append(btns, appui.FullWidthButton(
				ui.ButtonOutline,
				"inspector-plugin-"+a.PluginID+"-"+a.ActionID,
				label,
				iconFn,
				func() {
					if a.Type == "preview" {
						ws.TogglePreviewPlugin(selectedItem.ID, a.PluginID)
						return
					}
					if err := host.OpenPluginWindow(a.PluginID, a.WindowID, &selectedItem); err != nil {
						ws.Toast(ui.ToastError, err.Error())
					}
				},
			))
		}
		if len(btns) == 0 {
			return nil
		}
		return nsgocore.View{
			Style:    nsgocore.Style{Gap: 6},
			Children: btns,
		}
	}))

	return nsgocore.View{
		TestID:   "inspector-detail",
		Style:    nsgocore.Style{Gap: 10},
		Children: children,
	}
}
