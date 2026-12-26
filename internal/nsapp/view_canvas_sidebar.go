package nsapp

import (
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

func canvasRowContextMenu(ws *Workspace, tr *i18n.Bundle, c core.CanvasSummary) []desktop.MenuItem {
	return []desktop.MenuItem{
		{
			Label: tr.T("canvas.renameCanvas"),
			OnSelect: func() {
				ws.renameCanvasID.Set(c.ID)
				ws.canvasNameDraft.Set(c.Name)
				ws.renameCanvasOpen.Set(true)
			},
		},
		{
			Label: tr.T("canvas.duplicateCanvas"),
			OnSelect: func() {
				ws.DuplicateCanvasByID(c.ID)
			},
		},
		{Separator: true},
		{
			Label: tr.T("canvas.deleteCanvas"),
			OnSelect: func() {
				target := c
				ws.deleteCanvasTarget.Set(&target)
			},
		},
	}
}

func bindCanvasDropTarget(cx *nsgocore.Scope, ws *Workspace, canvasID string) appui.DropBinding {
	return appui.BindUnifiedDropTarget(
		cx,
		func() bool { return ws != nil && ws.svc != nil && ws.remoteClient == nil },
		func(uris []string) {
			if ws == nil || len(uris) == 0 {
				return
			}
			ws.HandleDrop(uris, nil, ws.CurrentDropDestination(), func(res core.CommitIngestResult) {
				if len(res.ImportedItems) == 0 {
					return
				}
				ids := make([]string, 0, len(res.ImportedItems))
				for _, it := range res.ImportedItems {
					if it.ID != "" {
						ids = append(ids, it.ID)
					}
				}
				ws.AddItemsToCanvasByID(canvasID, ids)
			})
		},
		func(ids []string) bool { return len(ids) > 0 },
		func(ids []string) { ws.AddItemsToCanvasByID(canvasID, ids) },
	)
}

func renderCanvasSidebar(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	topNode := nsgocore.View{
		TestID: "canvas-sidebar-header",
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Height:         nsgocore.Pt(appui.PanelHeaderHeight),
			Padding:        nsgocore.Symmetric(0, 12),
			FlexShrink:     nsgocore.NoShrink,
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
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6, FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
				Children: []nsgocore.Node{
					icons.Node(icons.Infinity, 15, colors.Accent),
					nsgocore.Text{
						Content:   tr.T("canvas.sidebarTitle"),
						MaxLines:  1,
						Style:     nsgocore.Style{FontSize: 13, FontWeight: ui.Semibold, FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
						StyleFunc: ui.Colored(colors.Text),
					},
				},
			},
			appui.GhostIconButton("canvas-sidebar-new-btn", icons.Plus, tr.T("canvas.newCanvas"), 24, func() {
				ws.createCanvasItemIDs.Set(nil)
				ws.canvasNameDraft.Set("")
				ws.createCanvasOpen.Set(true)
			}),
		},
	}

	searchBox := nsgocore.View{
		Style: nsgocore.Style{Padding: nsgocore.Edges{Top: 8, Left: 8, Right: 8, Bottom: 4}, FlexShrink: nsgocore.NoShrink},
		Children: []nsgocore.Node{
			appui.Input(appui.InputSpec{
				TestID:      "canvas-sidebar-search",
				Placeholder: tr.T("canvas.searchCanvasesPlaceholder"),
				Value:       ws.canvasSearchQuery.Get,
				OnChange:    ws.canvasSearchQuery.Set,
			}),
		},
	}

	badge := nsgocore.View{
		Style: nsgocore.Style{
			Padding:    nsgocore.Edges{Left: 10, Right: 10, Bottom: 6},
			FlexShrink: nsgocore.NoShrink,
		},
		Children: []nsgocore.Node{
			ui.Text(tr.T("canvas.sidebarSubtitle"), 10.5, ui.Regular, colors.Faint),
		},
	}

	listNode := ui.ScrollView{
		TestID: "canvas-sidebar-scroll",
		Style:  ui.FillRest,
		EdgeColor: func() nsgocore.Color {
			return appui.SidebarChrome(cx)
		},
		ContentStyle: nsgocore.Style{Gap: 3, Padding: nsgocore.Symmetric(4, 8)},
		Children: []nsgocore.Node{
			nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				all := ws.canvases.Get()
				q := strings.ToLower(strings.TrimSpace(ws.canvasSearchQuery.Get()))
				filtered := make([]core.CanvasSummary, 0, len(all))
				for _, c := range all {
					if q == "" || strings.Contains(strings.ToLower(c.Name), q) {
						filtered = append(filtered, c)
					}
				}
				if len(all) == 0 {
					return nsgocore.View{
						Style: nsgocore.Style{Padding: nsgocore.All(12), Gap: 8, AlignItems: nsgocore.AlignCenter},
						Children: []nsgocore.Node{
							icons.Node(icons.Infinity, 28, colors.Faint),
							ui.Text(tr.T("canvas.noCanvases"), 12.5, ui.Medium, colors.Muted),
							nsgocore.Text{
								Content:   tr.T("canvas.noCanvasesHint"),
								Style:     nsgocore.Style{FontSize: 11, TextAlign: nsgocore.TextAlignCenter},
								StyleFunc: ui.Colored(colors.Faint),
							},
							appui.SmallButton(ui.ButtonPrimary, "canvas-sidebar-empty-new", tr.T("canvas.newCanvas"), icons.Plus, func() {
								ws.createCanvasItemIDs.Set(nil)
								ws.canvasNameDraft.Set("")
								ws.createCanvasOpen.Set(true)
							}),
						},
					}
				}
				if len(filtered) == 0 {
					return nsgocore.View{
						Style:    nsgocore.Style{Padding: nsgocore.All(12), AlignItems: nsgocore.AlignCenter},
						Children: []nsgocore.Node{ui.Text(tr.T("canvas.noCanvasesMatch"), 11.5, ui.Regular, colors.Faint)},
					}
				}

				rows := make([]nsgocore.Node, 0, len(filtered))
				for _, item := range filtered {
					c := item
					drop := bindCanvasDropTarget(cx, ws, c.ID)
					isActive := func() bool { return ws.canvasID.Get() == c.ID }
					meta := tr.Tf("canvas.itemCount", map[string]any{"count": c.ItemCount})
					if c.StrokeCount > 0 {
						meta += " · " + tr.Tf("canvas.strokeCount", map[string]any{"count": c.StrokeCount})
					}
					row := nsgocore.View{
						TestID:          "canvas-row-" + c.ID,
						Label:           c.Name,
						Role:            nsgocore.RoleButton,
						OnFileDragEnter: drop.OnFileDragEnter,
						OnFileDragLeave: drop.OnFileDragLeave,
						OnFileDrop:      drop.OnFileDrop,
						Desktop:         drop.DesktopProps(),
						OnPress: func(nsgocore.PressEvent) {
							ws.OpenCanvas(c.ID)
						},
						OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
							ws.PopupMenu(canvasRowContextMenu(ws, tr, c), ev.PagePosition)
						},
						Style: nsgocore.Style{
							Direction:    nsgocore.Row,
							AlignItems:   nsgocore.AlignCenter,
							Padding:      nsgocore.Symmetric(8, 10),
							CornerRadius: 8,
							Gap:          9,
						},
						StyleFunc: func() nsgocore.Style {
							if drop.Highlighted() {
								return nsgocore.Style{
									Background:  colors.Accent().Faded(0.18),
									BorderWidth: 1,
									BorderColor: colors.Accent(),
								}
							}
							if isActive() {
								return nsgocore.Style{
									Background: colors.Pressed(),
								}
							}
							return nsgocore.Style{
								Background: nsgocore.Transparent,
								Hover:      &nsgocore.Style{Background: colors.Hover()},
							}
						},
						Children: []nsgocore.Node{
							nsgocore.View{
								Style: nsgocore.Style{
									Width:          nsgocore.Pt(28),
									Height:         nsgocore.Pt(28),
									CornerRadius:   7,
									AlignItems:     nsgocore.AlignCenter,
									JustifyContent: nsgocore.JustifyCenter,
									FlexShrink:     nsgocore.NoShrink,
								},
								StyleFunc: func() nsgocore.Style {
									if isActive() {
										return nsgocore.Style{Background: colors.Accent().Faded(0.18)}
									}
									return nsgocore.Style{Background: colors.Inset()}
								},
								Children: []nsgocore.Node{
									icons.Node(icons.Frame, 14, func() nsgocore.Color {
										if isActive() {
											return colors.Accent()
										}
										return colors.Muted()
									}),
								},
							},
							nsgocore.View{
								Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0), Gap: 1},
								Children: []nsgocore.Node{
									nsgocore.Text{
										Content:  c.Name,
										MaxLines: 1,
										Style:    nsgocore.Style{FontSize: 12.5},
										StyleFunc: func() nsgocore.Style {
											w := ui.Regular
											if isActive() {
												w = ui.Semibold
											}
											return nsgocore.Style{Color: colors.Text(), FontWeight: w}
										},
									},
									nsgocore.Text{
										Content:   meta,
										MaxLines:  1,
										Style:     nsgocore.Style{FontSize: 10.5},
										StyleFunc: ui.Colored(colors.Faint),
									},
								},
							},
						},
					}
					rows = append(rows, row)
				}
				return nsgocore.View{Style: nsgocore.Style{Gap: 3}, Children: rows}
			}),
		},
	}

	return nsgocore.View{
		TestID:   "canvas-sidebar",
		Style:    ui.FillRest,
		Children: []nsgocore.Node{topNode, searchBox, badge, listNode},
	}
}

func renderLibraryCanvasSection(cx *nsgocore.Scope, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	addBtn := appui.GhostIconButton("sidebar-new-canvas", icons.Plus, tr.T("canvas.newCanvas"), 22, func() {
		ws.createCanvasItemIDs.Set(nil)
		ws.canvasNameDraft.Set("")
		ws.createCanvasOpen.Set(true)
	})
	return nsgocore.View{
		Style: nsgocore.Style{Gap: 4},
		Children: []nsgocore.Node{
			appui.SectionHeader(cx, tr.T("canvas.sidebarTitle"), addBtn),
			nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				colors := ui.ColorsOf(cx)
				all := ws.canvases.Get()
				if len(all) == 0 {
					return nsgocore.View{
						TestID: "sidebar-canvas-empty-btn",
						Role:   nsgocore.RoleButton,
						OnPress: func(nsgocore.PressEvent) {
							ws.createCanvasItemIDs.Set(nil)
							ws.canvasNameDraft.Set("")
							ws.createCanvasOpen.Set(true)
						},
						Style: nsgocore.Style{
							Direction:    nsgocore.Row,
							AlignItems:   nsgocore.AlignCenter,
							Gap:          6,
							Padding:      nsgocore.Symmetric(5, 8),
							CornerRadius: 6,
						},
						StyleFunc: func() nsgocore.Style {
							return nsgocore.Style{
								Background: nsgocore.Transparent,
								Hover:      &nsgocore.Style{Background: colors.Hover()},
							}
						},
						Children: []nsgocore.Node{
							icons.Node(icons.Infinity, 13, colors.Faint),
							ui.Text(tr.T("canvas.newCanvas"), 11.5, ui.Regular, colors.Faint),
						},
					}
				}
				rows := make([]nsgocore.Node, 0, len(all))
				for _, item := range all {
					c := item
					drop := bindCanvasDropTarget(cx, ws, c.ID)
					var countFn func() int
					if c.ItemCount > 0 {
						cnt := c.ItemCount
						countFn = func() int { return cnt }
					}
					rows = append(rows, nsgocore.View{
						TestID:          "sidebar-canvas-" + c.ID,
						Style:           nsgocore.Style{CornerRadius: 7},
						OnFileDragEnter: drop.OnFileDragEnter,
						OnFileDragLeave: drop.OnFileDragLeave,
						OnFileDrop:      drop.OnFileDrop,
						Desktop:         drop.DesktopProps(),
						OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
							ws.PopupMenu(canvasRowContextMenu(ws, tr, c), ev.PagePosition)
						},
						StyleFunc: func() nsgocore.Style {
							if drop.Highlighted() {
								return nsgocore.Style{Background: colors.Accent().Faded(0.16)}
							}
							return nsgocore.Style{Background: nsgocore.Transparent}
						},
						Children: []nsgocore.Node{
							appui.SidebarItemButton(
								cx,
								"nav-canvas-"+c.ID,
								strings.TrimSpace(c.Name),
								icons.Infinity,
								func() bool { return ws.nav.Get() == NavCanvases && ws.canvasID.Get() == c.ID },
								countFn,
								func() { ws.OpenCanvas(c.ID) },
							),
						},
					})
				}
				return nsgocore.View{Style: nsgocore.Style{Gap: 2}, Children: rows}
			}),
		},
	}
}
