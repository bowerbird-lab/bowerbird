package nsapp

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/applogic"
	"bowerbird/internal/i18n"
	"github.com/owocc/bowerbird/shared/uikit"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderSidebar(cx *nsgocore.Scope, host *Host, ws *Workspace) []nsgocore.Node {
	return []nsgocore.Node{
		nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
			if host != nil && host.langVer != nil {
				_ = host.langVer.Get()
			}
			tr := host.Translator()
			return nsgocore.View{
				Style: ui.FillRest,
				Children: []nsgocore.Node{
					renderLibrarySwitcher(cx, host, ws, tr),
					ui.ScrollView{
						Style:        ui.FillRest,
						ContentStyle: nsgocore.Style{Gap: 12, Padding: nsgocore.Symmetric(8, 8)},
						Children: []nsgocore.Node{
							renderSmartNavSection(cx, ws, tr),
							renderFolderTreeSection(cx, ws, tr),
						},
					},
				},
			}
		}),
	}
}

func renderSidebarFooter(cx *nsgocore.Scope, host *Host, ws *Workspace) []nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return []nsgocore.Node{
		nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
			if host != nil && host.langVer != nil {
				_ = host.langVer.Get()
			}
			tr := host.Translator()
			return nsgocore.View{
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					Width:          nsgocore.Pct(100),
					Gap:            6,
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						TestID: "sidebar-footer-actions",
						Style:  nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
						StyleFunc: func() nsgocore.Style {
							if liquidGlassEnabled(cx, host, ws) {
								return glassCapsuleStyle(cx, 12, true).Merge(nsgocore.Style{Padding: nsgocore.All(2)})
							}
							return nsgocore.Style{}
						},
						Children: []nsgocore.Node{
							ui.IconButton{
								TestID:  "sidebar-settings-btn",
								Icon:    lucide.Settings,
								Label:   tr.T("appMenu.settings"),
								Variant: ui.IconButtonGhost,
								OnPress: func() { _ = ws.svc.OpenSettingsWindow() },
							},
							ui.IconButton{
								TestID:  "sidebar-logs-btn",
								Icon:    lucide.Terminal,
								Label:   tr.T("appMenu.logs"),
								Variant: ui.IconButtonGhost,
								OnPress: func() { _ = ws.svc.OpenLogsWindow() },
							},
						},
					},
					ui.Textf(func() string {
						st := ws.stats.Get()
						if st == nil {
							return ""
						}
						return fmt.Sprintf("%d · %s", st.Total, uikit.FormatBytes(st.TotalSize))
					}, 11, ui.Regular, colors.Muted),
				},
			}
		}),
	}
}

func libraryIconSVG(lib *core.LibraryInfo) func() *nsgocore.SVG {
	if lib == nil {
		return lucide.Library
	}
	switch lib.Icon {
	case "folder":
		return lucide.Folder
	case "image", "photo":
		return lucide.Image
	case "palette", "color":
		return lucide.Palette
	case "sparkles", "magic":
		return lucide.Sparkles
	case "film", "video":
		return lucide.Film
	case "music", "audio":
		return lucide.Music
	case "star":
		return lucide.Star
	case "book", "bookmark":
		return lucide.Bookmark
	default:
		return lucide.Library
	}
}

func renderLibraryAvatar(cx *nsgocore.Scope, lib *core.LibraryInfo, size nsgocore.Points) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	radius := size * 0.24
	if lib != nil && lib.Icon == core.LibraryIconCustom && lib.Path != "" {
		iconPath := filepath.Join(lib.Path, core.LibraryIconFile)
		if info, err := os.Stat(iconPath); err == nil && !info.IsDir() {
			return nsgocore.View{
				Style: nsgocore.Style{
					Width:        nsgocore.Pt(size),
					Height:       nsgocore.Pt(size),
					CornerRadius: radius,
					Overflow:     nsgocore.Hidden,
				},
				StyleFunc: ui.Filled(colors.Inset),
				Children: []nsgocore.Node{
					nsgocore.Image{
						Source:     nsgocore.Src(iconPath),
						ResizeMode: nsgocore.Cover,
						Style:      nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pct(100)},
					},
				},
			}
		}
	}
	return nsgocore.View{
		Style: nsgocore.Style{
			Width:          nsgocore.Pt(size),
			Height:         nsgocore.Pt(size),
			CornerRadius:   radius,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
		},
		StyleFunc: ui.Filled(colors.Inset),
		Children: []nsgocore.Node{
			ui.Icon(libraryIconSVG(lib), size*0.54, colors.Accent),
		},
	}
}

func renderLibrarySwitcher(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	open := nsgocore.NewSignal(cx, false)
	searchSig := nsgocore.NewSignal(cx, "")
	// Keep drag state outside inner Dynamic so row nodes are not rebuilt mid-drag.
	dragFromIdx := nsgocore.NewSignal(cx, -1)
	dragDy := nsgocore.NewSignal(cx, 0.0)
	dragTargetIdx := nsgocore.NewSignal(cx, -1)

	const (
		libRowH    = 36.0
		libRowGap  = 2.0
		libRowStep = libRowH + libRowGap
	)

	resetDrag := func() {
		dragFromIdx.Set(-1)
		dragDy.Set(0)
		dragTargetIdx.Set(-1)
	}
	closePopover := func() {
		open.Set(false)
		searchSig.Set("")
		resetDrag()
	}

	triggerFace := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		activeLib := ws.library.Get()
		name := tr.T("sidebar.noLibrary")
		if activeLib != nil && activeLib.Name != "" {
			name = activeLib.Name
		}
		return nsgocore.View{
			Style: nsgocore.Style{
				Direction:  nsgocore.Row,
				AlignItems: nsgocore.AlignCenter,
				Gap:        8,
				FlexGrow:   1,
				FlexShrink: 1,
			},
			Children: []nsgocore.Node{
				renderLibraryAvatar(cx, activeLib, 26),
				nsgocore.Text{
					Content:   name,
					MaxLines:  1,
					Style:     nsgocore.Style{FontSize: 12.5, FontWeight: ui.Semibold, FlexGrow: 1, FlexShrink: 1},
					StyleFunc: ui.Colored(colors.Text),
				},
				ui.Icon(lucide.ChevronsUpDown, 13, colors.Muted),
			},
		}
	})

	actionRow := func(testID, label string, icon func() *nsgocore.SVG, onPress func()) nsgocore.Node {
		return nsgocore.View{
			TestID:  testID,
			Label:   label,
			Role:    nsgocore.RoleButton,
			OnPress: func(nsgocore.PressEvent) { onPress() },
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Height:       nsgocore.Pt(30),
				Padding:      nsgocore.Symmetric(0, 8),
				CornerRadius: 7,
				Gap:          8,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{Hover: &nsgocore.Style{Background: colors.Hover()}}
			},
			Children: []nsgocore.Node{
				ui.Icon(icon, 14, colors.Muted),
				nsgocore.Text{
					Content:   label,
					MaxLines:  1,
					Style:     nsgocore.Style{FontSize: 12, FlexGrow: 1, FlexShrink: 1},
					StyleFunc: ui.Colored(colors.Text),
				},
			},
		}
	}

	activeIDOf := func() string {
		if cur := ws.library.Get(); cur != nil {
			return cur.ID
		}
		return ""
	}

	filteredRefs := func() []core.LibraryRef {
		all := ws.OrderedLibraryRefs()
		return applogic.FilterLibraryRefs(all, activeIDOf(), searchSig.Get())
	}

	return nsgocore.View{
		Style: nsgocore.Style{Padding: nsgocore.Edges{Top: 6, Left: 8, Right: 8, Bottom: 4}},
		Children: []nsgocore.Node{
			base.Popover{
				TestID:    "sidebar-library-switcher",
				Open:      open.Get,
				Placement: nsgocore.PlaceBottom,
				Align:     nsgocore.AlignStart,
				Offset:    4,
				Margin:    8,
				OnOpenChange: func(v bool, _ base.Reason) {
					open.Set(v)
					if !v {
						searchSig.Set("")
						resetDrag()
					}
				},
				Style: nsgocore.Style{
					Width:          nsgocore.Pct(100),
					Height:         nsgocore.Pt(38),
					Padding:        nsgocore.Symmetric(0, 8),
					CornerRadius:   8,
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
				},
				StyleFunc: func() nsgocore.Style {
					if liquidGlassEnabled(cx, host, ws) {
						st := glassCapsuleStyle(cx, 10, true)
						if open.Get() {
							st.Background = ui.Alpha(colors.Surface(), 0.42)
						}
						return st
					}
					if open.Get() {
						return nsgocore.Style{Background: colors.Pressed()}
					}
					return nsgocore.Style{
						Background: nsgocore.Transparent,
						Hover:      &nsgocore.Style{Background: colors.Hover()},
					}
				},
				PopupStyle: nsgocore.Style{
					Width:        nsgocore.Pt(268),
					Padding:      nsgocore.All(6),
					CornerRadius: 12,
					BorderWidth:  1,
					Gap:          4,
				},
				PopupStyleFunc: func() nsgocore.Style {
					if liquidGlassEnabled(cx, host, ws) {
						return glassPopoverStyle(cx, 14)
					}
					return ui.FinOf(cx).Menu().Over(nsgocore.Style{
						BorderColor: colors.Border(),
						Color:       colors.Text(),
					})
				},
				Trigger: triggerFace,
				Children: []nsgocore.Node{
					ui.Input{
						TestID:      "switcher-search",
						Placeholder: tr.T("sidebar.searchLibraryPlaceholder"),
						Value:       searchSig.Get,
						OnChange:    searchSig.Set,
						OnSubmit: func(string) {
							vis := filteredRefs()
							if len(vis) == 0 {
								return
							}
							closePopover()
							ws.SwitchLibrary(vis[0].Path)
						},
						Style: nsgocore.Style{Width: nsgocore.Pct(100)},
					},
					nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
						all := ws.OrderedLibraryRefs()
						vis := applogic.FilterLibraryRefs(all, activeIDOf(), searchSig.Get())
						if len(vis) == 0 {
							return nsgocore.View{
								Style:    nsgocore.Style{Padding: nsgocore.Symmetric(10, 8), AlignItems: nsgocore.AlignCenter},
								Children: []nsgocore.Node{ui.Text(tr.T("sidebar.noLibrariesFound"), 11.5, ui.Regular, colors.Muted)},
							}
						}
						canReorder := len(all) > 1 && strings.TrimSpace(searchSig.Get()) == ""
						activeLib := ws.library.Get()
						rowCount := len(vis)
						rows := make([]nsgocore.Node, 0, rowCount)
						for i, ref := range vis {
							rowIdx := i
							r := ref
							isActive := activeLib != nil && (activeLib.ID == r.ID || activeLib.Path == r.Path)
							title := applogic.LibraryRefName(r)
							refLib := &core.LibraryInfo{ID: r.ID, Name: title, Path: r.Path, Icon: r.Icon}
							if isActive && activeLib != nil {
								refLib = activeLib
							}

							var gripNode nsgocore.Node
							if canReorder {
								gripNode = nsgocore.View{
									TestID: "switcher-lib-drag-" + r.ID,
									Style: nsgocore.Style{
										Width:          nsgocore.Pt(14),
										Height:         nsgocore.Pt(24),
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifyCenter,
										Cursor:         nsgocore.CursorGrab,
									},
									Children: []nsgocore.Node{ui.Icon(lucide.GripVertical, 12, colors.Muted)},
								}
							} else {
								gripNode = nsgocore.View{Style: nsgocore.Style{Width: nsgocore.Pt(14), Height: nsgocore.Pt(24)}}
							}

							rowChildren := []nsgocore.Node{
								gripNode,
								renderLibraryAvatar(cx, refLib, 24),
								nsgocore.Text{
									Content:  title,
									MaxLines: 1,
									Style: nsgocore.Style{
										FontSize:   12,
										FontWeight: map[bool]nsgocore.FontWeight{true: ui.Semibold, false: ui.Regular}[isActive],
										FlexGrow:   1,
										FlexShrink: 1,
									},
									StyleFunc: func() nsgocore.Style {
										if isActive {
											return nsgocore.Style{Color: colors.Accent()}
										}
										return nsgocore.Style{Color: colors.Text()}
									},
								},
							}
							if isActive {
								rowChildren = append(rowChildren, ui.Icon(lucide.Check, 13, colors.Accent))
							}

							rowNode := nsgocore.View{
								TestID: "switcher-lib-" + r.ID,
								Label:  title,
								Role:   nsgocore.RoleButton,
								Style: nsgocore.Style{
									Direction:    nsgocore.Row,
									AlignItems:   nsgocore.AlignCenter,
									Height:       nsgocore.Pt(libRowH),
									Padding:      nsgocore.Symmetric(0, 6),
									CornerRadius: 7,
									Gap:          6,
								},
								StyleFunc: func() nsgocore.Style {
									baseStyle := nsgocore.Style{
										Background: nsgocore.Transparent,
										Hover:      &nsgocore.Style{Background: colors.Hover()},
									}
									if isActive {
										baseStyle = nsgocore.Style{Background: colors.Pressed()}
									}
									if canReorder {
										baseStyle.Cursor = nsgocore.CursorGrab
									}
									from := dragFromIdx.Get()
									if from < 0 {
										return baseStyle
									}
									target := dragTargetIdx.Get()
									if rowIdx == from {
										return nsgocore.Style{
											ZIndex:       10,
											Background:   colors.Surface(),
											BorderWidth:  1,
											BorderColor:  colors.Accent(),
											Cursor:       nsgocore.CursorGrabbing,
											Transform:    nsgocore.Transform{TranslateY: nsgocore.Points(dragDy.Get())},
											Shadows:      []nsgocore.BoxShadow{{Offset: nsgocore.Point{Y: 4}, Blur: 12, Color: nsgocore.RGBA(0, 0.16)}},
										}
									}
									if from < target && rowIdx > from && rowIdx <= target {
										baseStyle.Transform = nsgocore.Transform{TranslateY: -libRowStep}
									} else if from > target && rowIdx >= target && rowIdx < from {
										baseStyle.Transform = nsgocore.Transform{TranslateY: libRowStep}
									}
									return baseStyle
								},
								OnPress: func(nsgocore.PressEvent) {
									closePopover()
									ws.SwitchLibrary(r.Path)
								},
								OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
									menuItems := []desktop.MenuItem{
										{
											Label: tr.T("sidebar.openInNewWindow"),
											OnSelect: func() {
												open.Set(false)
												if host != nil {
													host.OpenNewMainWindow(r.Path)
												}
											},
										},
									}
									if isActive {
										menuItems = append(menuItems,
											desktop.MenuItem{Separator: true},
											desktop.MenuItem{
												Label: tr.T("sidebar.rescanLibrary"),
												OnSelect: func() {
													open.Set(false)
													added, err := ws.svc.RescanLibrary()
													if err != nil {
														ws.Toast(ui.ToastError, err.Error())
														return
													}
													ws.RefreshAll()
													if added > 0 {
														ws.Toast(ui.ToastSuccess, tr.Tf("sidebar.rescanLibraryAdded", map[string]any{"count": added}))
													} else {
														ws.Toast(ui.ToastInfo, tr.T("sidebar.rescanLibraryNone"))
													}
												},
											},
										)
									}
									menuItems = append(menuItems,
										desktop.MenuItem{Separator: true},
										desktop.MenuItem{
											Label: tr.T("sidebar.removeLibrary"),
											OnSelect: func() {
												if err := ws.svc.RemoveRecentLibrary(r.Path); err != nil {
													ws.Toast(ui.ToastError, err.Error())
													return
												}
												if isActive {
													remaining := ws.svc.GetRecentLibraryRefs()
													ordered, _ := applogic.OrderLibraryRefs(remaining, nil, ws.prefs.Get().LibraryOrder)
													if len(ordered) > 0 {
														ws.SwitchLibrary(ordered[0].Path)
														return
													}
													closePopover()
													_ = ws.svc.CloseLibrary()
												}
												ws.RefreshAll()
											},
										},
									)
									ws.PopupMenu(menuItems, ev.PagePosition)
								},
								Children: rowChildren,
							}
							if canReorder {
								rowNode.PanActivation = nsgocore.PanActivation{ActiveOffsetY: 5}
								rowNode.OnPan = func(ev nsgocore.PanEvent) {
									dy := float64(ev.Translation.Y)
									switch ev.Phase {
									case nsgocore.GestureBegan:
										dragFromIdx.Set(rowIdx)
										dragDy.Set(dy)
										dragTargetIdx.Set(rowIdx)
									case nsgocore.GestureChanged:
										dragDy.Set(dy)
										target := max(0, min(rowCount-1, rowIdx+int(math.Round(dy/libRowStep))))
										dragTargetIdx.Set(target)
									case nsgocore.GestureEnded:
										from := dragFromIdx.Get()
										if from < 0 {
											from = rowIdx
										}
										target := max(0, min(rowCount-1, from+int(math.Round(dy/libRowStep))))
										resetDrag()
										if from >= 0 && target != from {
											to := target
											if target > from {
												to = target + 1
											}
											ws.ReorderLibrary(from, to)
										}
									case nsgocore.GestureCancelled:
										resetDrag()
									}
								}
							}
							rows = append(rows, rowNode)
						}
						listH := float64(rowCount)*libRowH + float64(max(0, rowCount-1))*libRowGap
						if listH > 260 {
							listH = 260
						}
						return ui.ScrollView{
							Style:        nsgocore.Style{Height: nsgocore.Pt(nsgocore.Points(listH))},
							ContentStyle: nsgocore.Style{Gap: libRowGap},
							Children:     rows,
						}
					}),
					nsgocore.View{
						Style:     nsgocore.Style{Height: nsgocore.Pt(1), Margin: nsgocore.Symmetric(2, 4)},
						StyleFunc: ui.Filled(colors.Border),
					},
					actionRow("switcher-create-new", tr.T("sidebar.createLibrary.action"), lucide.FolderPlus, func() {
						closePopover()
						ws.createLibOpen.Set(true)
					}),
					actionRow("switcher-open-existing", tr.T("sidebar.openLibrary"), lucide.FolderOpen, func() {
						closePopover()
						if ws.scope == nil {
							return
						}
						ws.scope.PickDirectories(nsgocore.PickDirectoriesOptions{Title: tr.T("sidebar.openLibrary")}, func(dirs []nsgocore.Directory, err error) {
							if err != nil || len(dirs) == 0 || dirs[0].Path == "" {
								return
							}
							ws.SwitchLibrary(dirs[0].Path)
						})
					}),
					actionRow("switcher-new-window", tr.T("sidebar.openInNewWindow"), lucide.ExternalLink, func() {
						closePopover()
						if host != nil {
							path := ""
							if activeLib := ws.library.Get(); activeLib != nil {
								path = activeLib.Path
							}
							host.OpenNewMainWindow(path)
						}
					}),
					actionRow("switcher-rescan", tr.T("sidebar.rescanLibrary"), lucide.RefreshCw, func() {
						closePopover()
						added, err := ws.svc.RescanLibrary()
						if err != nil {
							ws.Toast(ui.ToastError, err.Error())
							return
						}
						ws.RefreshAll()
						if added > 0 {
							ws.Toast(ui.ToastSuccess, tr.Tf("sidebar.rescanLibraryAdded", map[string]any{"count": added}))
						} else {
							ws.Toast(ui.ToastInfo, tr.T("sidebar.rescanLibraryNone"))
						}
					}),
				},
			},
		},
	}
}

func renderSmartNavSection(cx *nsgocore.Scope, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	itemRow := func(navID, testID, label string, icon func() *nsgocore.SVG, countFn func() int) nsgocore.Node {
		countNode := ui.Textf(func() string {
			if countFn == nil {
				return ""
			}
			c := countFn()
			if c <= 0 {
				return ""
			}
			return fmt.Sprintf("%d", c)
		}, 11, ui.Regular, colors.Muted)
		return nsgocore.View{
			Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{FlexGrow: 1, FlexShrink: 1},
					Children: []nsgocore.Node{
						ui.SidebarButton{
							TestID:   testID,
							Text:     label,
							Icon:     icon,
							Selected: func() bool { return ws.nav.Get() == navID },
							OnPress:  func() { ws.Navigate(navID, "") },
						},
					},
				},
				countNode,
			},
		}
	}

	return nsgocore.View{
		Style: nsgocore.Style{Gap: 2},
		Children: []nsgocore.Node{
			itemRow(NavAll, "nav-all", tr.T("sidebar.allItems"), lucide.LayoutGrid, func() int {
				if st := ws.stats.Get(); st != nil {
					return st.Total
				}
				return 0
			}),
			itemRow(NavRecent, "nav-recent", tr.T("sidebar.recent"), lucide.Clock, ws.recentCount.Get),
			itemRow(NavUntagged, "nav-untagged", tr.T("sidebar.untagged"), lucide.Inbox, func() int {
				if st := ws.stats.Get(); st != nil {
					return st.UntaggedCount
				}
				return 0
			}),
			itemRow(NavUncategorized, "nav-uncategorized", tr.T("sidebar.uncategorized"), lucide.FolderOpen, func() int {
				if st := ws.stats.Get(); st != nil {
					return st.UncategorizedCount
				}
				return 0
			}),
			itemRow(NavTags, "nav-tags", tr.T("sidebar.tags"), lucide.Tag, func() int { return len(ws.tags.Get()) }),
			itemRow(NavTrash, "nav-trash", tr.T("sidebar.trash"), lucide.Trash, ws.trashCount.Get),
		},
	}
}

func folderContextMenu(ws *Workspace, tr *i18n.Bundle, folder core.Folder) []desktop.MenuItem {
	return []desktop.MenuItem{
		{
			Label: tr.T("sidebar.renameMenu"),
			OnSelect: func() {
				ws.renameFolderID.Set(folder.ID)
				ws.folderNameDraft.Set(folder.Name)
				ws.renameFolderOpen.Set(true)
			},
		},
		{
			Label: tr.T("sidebar.newSubfolderMenu"),
			OnSelect: func() {
				ws.createFolderParent.Set(folder.ID)
				ws.folderNameDraft.Set("")
				ws.createFolderOpen.Set(true)
			},
		},
		{Separator: true},
		{
			Label: tr.T("sidebar.deleteFolderMenu"),
			OnSelect: func() {
				if err := ws.svc.DeleteFolder(folder.ID); err != nil {
					ws.Toast(ui.ToastError, err.Error())
					return
				}
				if ws.nav.Get() == NavFolder && ws.folderID.Get() == folder.ID {
					ws.Navigate(NavAll, "")
				}
				ws.RefreshAll()
			},
		},
	}
}

const (
	folderDropInto   = 0
	folderDropBefore = -1
	folderDropAfter  = 1
	folderRowH       = 30.0
)

func classifyFolderDropZone(y float32) int {
	switch {
	case y < folderRowH*0.25:
		return folderDropBefore
	case y > folderRowH*0.75:
		return folderDropAfter
	default:
		return folderDropInto
	}
}

func renderFolderTreeSection(cx *nsgocore.Scope, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	dragFolderID := nsgocore.NewSignal(cx, "")
	dragFolderParentID := nsgocore.NewSignal(cx, "")
	hoverFolderID := nsgocore.NewSignal(cx, "")
	hoverFolderZone := nsgocore.NewSignal(cx, folderDropInto)
	hoverRootHeader := nsgocore.NewSignal(cx, false)
	var folderPointerDown bool
	var folderDragOrigin nsgocore.Point
	var pendingFolderID string
	var pendingParentID string

	resetFolderDrag := func() {
		folderPointerDown = false
		pendingFolderID = ""
		pendingParentID = ""
		dragFolderID.Set("")
		dragFolderParentID.Set("")
		hoverFolderID.Set("")
		hoverFolderZone.Set(folderDropInto)
		hoverRootHeader.Set(false)
	}

	commitFolderDrag := func() {
		dID := dragFolderID.Get()
		dParent := dragFolderParentID.Get()
		if dID == "" {
			resetFolderDrag()
			return
		}
		if hoverRootHeader.Get() && dParent != "" {
			ws.MoveFolderToParent(dID, "")
			resetFolderDrag()
			return
		}
		tID := hoverFolderID.Get()
		zone := hoverFolderZone.Get()
		if tID != "" && tID != dID {
			idx := ws.FolderIndex()
			if target, ok := idx.ByID[tID]; ok {
				if dParent == target.ParentID && zone != folderDropInto {
					ws.ReorderFolder(dID, tID, zone == folderDropAfter)
				} else if ws.FolderCanNest(dID, tID) {
					ws.MoveFolderToParent(dID, tID)
				}
			}
		}
		resetFolderDrag()
	}

	addBtn := ui.IconButton{
		TestID:  "sidebar-new-folder",
		Icon:    lucide.FolderPlus,
		Label:   tr.T("sidebar.newFolder"),
		Variant: ui.IconButtonGhost,
		Size:    22,
		OnPress: func() {
			parent := ""
			if ws.nav.Get() == NavFolder {
				parent = ws.folderID.Get()
			}
			ws.createFolderParent.Set(parent)
			ws.folderNameDraft.Set("")
			ws.createFolderOpen.Set(true)
		},
	}

	return nsgocore.View{
		Style: nsgocore.Style{Gap: 4},
		OnMouseMove: func(ev nsgocore.MouseEvent) {
			if folderPointerDown && dragFolderID.Get() == "" && ev.PressedButton == nsgocore.MouseButtonLeft {
				dx := float64(ev.PagePosition.X - folderDragOrigin.X)
				dy := float64(ev.PagePosition.Y - folderDragOrigin.Y)
				if dx*dx+dy*dy > 16 && pendingFolderID != "" {
					dragFolderID.Set(pendingFolderID)
					dragFolderParentID.Set(pendingParentID)
				}
			}
		},
		OnMouseUp: func(nsgocore.MouseButtonEvent) {
			if dragFolderID.Get() != "" {
				commitFolderDrag()
			} else {
				folderPointerDown = false
				pendingFolderID = ""
				pendingParentID = ""
			}
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				TestID: "sidebar-folders-header",
				Style:  nsgocore.Style{CornerRadius: 6},
				StyleFunc: func() nsgocore.Style {
					if hoverRootHeader.Get() && dragFolderID.Get() != "" && dragFolderParentID.Get() != "" {
						colors := ui.ColorsOf(cx)
						return nsgocore.Style{Background: colors.Accent().Faded(0.16)}
					}
					return nsgocore.Style{Background: nsgocore.Transparent}
				},
				OnMouseMove: func(nsgocore.MouseEvent) {
					if dragFolderID.Get() != "" && dragFolderParentID.Get() != "" {
						hoverRootHeader.Set(true)
						hoverFolderID.Set("")
					}
				},
				OnMouseLeave: func(nsgocore.MouseEvent) {
					hoverRootHeader.Set(false)
				},
				Children: []nsgocore.Node{
					uikit.SectionHeader(cx, tr.T("sidebar.folders"), addBtn),
				},
			},
			nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				colors := ui.ColorsOf(cx)
				allFolders := ws.folders.Get()
				if len(allFolders) == 0 {
					return ui.Text(tr.T("sidebar.noFolders"), 12, ui.Regular, colors.Faint)
				}
				idx := ws.FolderIndex()
				expanded := ws.expandedFolders.Get()
				var rows []nsgocore.Node
				var appendFolder func(f core.Folder, depth int)
				appendFolder = func(f core.Folder, depth int) {
					folder := f
					children := idx.Children[folder.ID]
					hasChildren := len(children) > 0
					isExpanded := expanded[folder.ID]
					indent := nsgocore.Points(depth * 14)
					fileDropOver := nsgocore.NewSignal(cx, false)

					var disclosure nsgocore.Node = nsgocore.View{Style: nsgocore.Style{Width: nsgocore.Pt(18)}}
					if hasChildren {
						chev := lucide.ChevronRight
						if isExpanded {
							chev = lucide.ChevronDown
						}
						disclosure = ui.IconButton{
							TestID:  "folder-toggle-" + folder.ID,
							Icon:    chev,
							Label:   folder.Name,
							Variant: ui.IconButtonGhost,
							Size:    18,
							OnPress: func() {
								cur := ws.expandedFolders.Get()
								next := make(map[string]bool, len(cur)+1)
								for k, v := range cur {
									next[k] = v
								}
								next[folder.ID] = !cur[folder.ID]
								ws.expandedFolders.Set(next)
							},
						}
					}

					var trailing nsgocore.Node
					if folder.ItemCount > 0 {
						trailing = ui.Text(fmt.Sprintf("%d", folder.ItemCount), 11, ui.Regular, colors.Faint)
					}

					reorderIndicator := nsgocore.View{
						PointerEvents: nsgocore.PointerEventsNone,
						StyleFunc: func() nsgocore.Style {
							dID := dragFolderID.Get()
							if dID == "" || dID == folder.ID || hoverFolderID.Get() != folder.ID {
								return nsgocore.Style{Position: nsgocore.Absolute, Height: nsgocore.Pt(0)}
							}
							zone := hoverFolderZone.Get()
							if dragFolderParentID.Get() != folder.ParentID || zone == folderDropInto {
								return nsgocore.Style{Position: nsgocore.Absolute, Height: nsgocore.Pt(0)}
							}
							st := nsgocore.Style{
								Position:     nsgocore.Absolute,
								Left:         nsgocore.Pt(4),
								Right:        nsgocore.Pt(4),
								Height:       nsgocore.Pt(2),
								CornerRadius: 1,
								Background:   colors.Accent(),
							}
							if zone == folderDropAfter {
								st.Bottom = nsgocore.Pt(0)
							} else {
								st.Top = nsgocore.Pt(0)
							}
							return st
						},
					}

					rows = append(rows, nsgocore.View{
						TestID: "folder-" + folder.ID,
						Style: nsgocore.Style{
							Direction:    nsgocore.Row,
							AlignItems:   nsgocore.AlignCenter,
							Padding:      nsgocore.Edges{Left: indent},
							CornerRadius: 7,
							Gap:          2,
						},
						StyleFunc: func() nsgocore.Style {
							if fileDropOver.Get() {
								return nsgocore.Style{Background: colors.Accent().Faded(0.16)}
							}
							dID := dragFolderID.Get()
							if dID != "" && dID != folder.ID && hoverFolderID.Get() == folder.ID {
								zone := hoverFolderZone.Get()
								if (zone == folderDropInto || dragFolderParentID.Get() != folder.ParentID) && ws.FolderCanNest(dID, folder.ID) {
									return nsgocore.Style{Background: colors.Accent().Faded(0.16)}
								}
							}
							return nsgocore.Style{Background: nsgocore.Transparent}
						},
						OnMouseDown: func(ev nsgocore.MouseButtonEvent) {
							if ev.Button == nsgocore.MouseButtonLeft {
								folderPointerDown = true
								folderDragOrigin = ev.PagePosition
								pendingFolderID = folder.ID
								pendingParentID = folder.ParentID
							}
						},
						OnMouseMove: func(ev nsgocore.MouseEvent) {
							dID := dragFolderID.Get()
							if dID != "" && dID != folder.ID {
								hoverRootHeader.Set(false)
								hoverFolderID.Set(folder.ID)
								hoverFolderZone.Set(classifyFolderDropZone(float32(ev.Position.Y)))
							}
						},
						OnFileDragEnter: func() { fileDropOver.Set(true) },
						OnFileDragLeave: func() { fileDropOver.Set(false) },
						OnFileDrop: func(uris []string) {
							fileDropOver.Set(false)
							if ids := ws.TakeInternalItemDrag(); len(ids) > 0 {
								ws.MoveItemsToFolder(ids, folder.ID)
								return
							}
							if paths := extractDropPaths(uris); len(paths) > 0 {
								ws.ImportPathsToFolder(paths, folder.ID)
							}
						},
						OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
							ws.PopupMenu(folderContextMenu(ws, tr, folder), ev.PagePosition)
						},
						Children: []nsgocore.Node{
							disclosure,
							nsgocore.View{
								Style: nsgocore.Style{FlexGrow: 1, FlexShrink: 1},
								Children: []nsgocore.Node{
									ui.SidebarButton{
										TestID:   "nav-folder-" + folder.ID,
										Text:     strings.TrimSpace(folder.Name),
										Icon:     lucide.Folder,
										Selected: func() bool { return ws.nav.Get() == NavFolder && ws.folderID.Get() == folder.ID },
										OnPress:  func() { ws.Navigate(NavFolder, folder.ID) },
									},
								},
							},
							trailing,
							reorderIndicator,
						},
					})

					if hasChildren && isExpanded {
						for _, child := range children {
							appendFolder(child, depth+1)
						}
					}
				}
				for _, root := range idx.Roots {
					appendFolder(root, 0)
				}
				return nsgocore.View{Style: nsgocore.Style{Gap: 2}, Children: rows}
			}),
		},
	}
}
