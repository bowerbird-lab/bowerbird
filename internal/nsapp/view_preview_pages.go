package nsapp

import (
	"fmt"
	"math"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/pkg/ingest"
	"bowerbird/pkg/preview"
	"bowerbird/pkg/thumb"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	previewPagesPanelWidth = 248.0
	previewPageThumbHeight = 116.0
	previewPageCardGap     = 10.0
	previewPageDragStep    = 146.0
)

type pagesPreviewOverlay struct{}

func (pagesPreviewOverlay) ID() string {
	return "builtin.preview-pages"
}

func (pagesPreviewOverlay) Visible(ctx PreviewOverlayContext) bool {
	return len(ctx.Item.Variants) > 0 || ctx.Item.VariantOf != ""
}

func (pagesPreviewOverlay) HeaderButton(_ *nsgocore.Scope, ctx PreviewOverlayContext) nsgocore.Node {
	ws := ctx.Workspace
	tr := ctx.Translator
	if ws == nil || tr == nil {
		return nil
	}
	return appui.IconButton(appui.IconButtonSpec{
		TestID:   "preview-variants-toggle",
		Icon:     icons.Layers,
		Label:    tr.T("variants.togglePanel"),
		Variant:  ui.IconButtonGhost,
		Selected: ws.previewPagesOpen.Get,
		OnPress: func() {
			ws.previewPagesOpen.Set(!ws.previewPagesOpen.Get())
		},
	})
}

func (pagesPreviewOverlay) OverlayLayer(cx *nsgocore.Scope, ctx PreviewOverlayContext, _ func() preview.ViewportState) nsgocore.Node {
	ws := ctx.Workspace
	if ws == nil || ws.previewPagesOpen == nil {
		return nil
	}
	return nsgocore.Show{
		When: ws.previewPagesOpen.Get,
		Then: func(cx *nsgocore.Scope) nsgocore.Node {
			return renderPreviewPagesPanel(cx, ctx)
		},
	}
}

func renderPreviewPagesPanel(cx *nsgocore.Scope, ctx PreviewOverlayContext) nsgocore.Node {
	host := ctx.Host
	ws := ctx.Workspace
	colors := ui.ColorsOf(cx)

	pagesDrop := ws.DeclareDropTarget(cx, DropTargetSpec{
		CanDrop: func() bool { return !ctx.Item.InTrash },
		Destination: func() ingest.Destination {
			if vp := ws.variantPrimary.Get(); vp != nil && vp.ID != "" {
				return ingest.PagesDestination(vp.ID)
			}
			targetID := ctx.Item.ID
			if ctx.Item.VariantOf != "" {
				targetID = ctx.Item.VariantOf
			}
			return ingest.PagesDestination(targetID)
		},
		AfterCommit: func(core.CommitIngestResult) {
			ws.LoadVariantGroup(ctx.Item.ID)
		},
	})

	return nsgocore.View{
		TestID: "preview-pages-panel",
		Style: nsgocore.Style{
			Position: nsgocore.Absolute,
			Top:      nsgocore.Pt(8),
			Right:    nsgocore.Pt(12),
			Bottom:   nsgocore.Pt(8),
			Width:    nsgocore.Pt(previewPagesPanelWidth),
			ZIndex:   10,
			Overflow: nsgocore.Hidden,
		},
		StyleFunc: func() nsgocore.Style {
			var st nsgocore.Style
			if liquidGlassEnabled(cx, host, ws) {
				st = appui.GlassPopoverStyle(cx, 14)
			} else {
				st = nsgocore.Style{
					Background:   colors.Surface(),
					CornerRadius: 12,
					BorderWidth:  1,
					BorderColor:  colors.Border(),
					Shadows:      []nsgocore.BoxShadow{{Offset: nsgocore.Point{Y: 6}, Blur: 20, Color: nsgocore.RGBA(0, 0.14)}},
				}
			}
			if pagesDrop.Highlighted() {
				st.BorderWidth = 2
				st.BorderColor = colors.Accent()
			}
			return st
		},
		OnFileDragEnter: pagesDrop.OnFileDragEnter,
		OnFileDragLeave: pagesDrop.OnFileDragLeave,
		OnFileDrop:      pagesDrop.OnFileDrop,
		OnMouseDown:     func(nsgocore.MouseButtonEvent) {},
		OnMouseMove:     func(nsgocore.MouseEvent) {},
		OnMouseUp:       func(nsgocore.MouseButtonEvent) {},
		OnWheel:         func(nsgocore.WheelEvent) {},
		OnPinch:         func(nsgocore.GestureEvent) {},
		OnPan:           func(nsgocore.PanEvent) {},
		OnRotation:      func(nsgocore.GestureEvent) {},
		Children: []nsgocore.Node{
			langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				vp := ws.variantPrimary.Get()
				vList := ws.variantItems.Get()
				if vp == nil {
					return nsgocore.View{
						Style:    ui.FillRest.Merge(nsgocore.Style{AlignItems: nsgocore.AlignCenter, JustifyContent: nsgocore.JustifyCenter}),
						Children: []nsgocore.Node{ui.Spinner{Size: 22}},
					}
				}

				all := make([]core.Item, 0, 1+len(vList))
				all = append(all, *vp)
				all = append(all, vList...)

				curID := ctx.Item.ID
				if ws.previewVariantID != nil {
					if vid := ws.previewVariantID.Get(); vid != "" {
						curID = vid
					}
				}

				header := nsgocore.View{
					TestID: "preview-pages-header",
					Style: nsgocore.Style{
						Direction:  nsgocore.Row,
						AlignItems: nsgocore.AlignCenter,
						Height:     nsgocore.Pt(38),
						Padding:    nsgocore.Edges{Left: 12, Right: 8},
						Borders:    nsgocore.Edges{Bottom: 1},
						Gap:        4,
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{BorderColor: colors.Border()}
					},
					Children: []nsgocore.Node{
						nsgocore.Text{
							Content:   tr.Tf("variants.titleCount", map[string]any{"count": len(all)}),
							MaxLines:  1,
							Style:     nsgocore.Style{FontSize: 12, FontWeight: ui.Semibold, FlexGrow: 1},
							StyleFunc: ui.Colored(colors.Text),
						},
						renderVariantSortControls(cx, host, ws, tr, "preview-pages", vp.ID, all),
					},
				}

				dragFromIdx := nsgocore.NewSignal(cx, -1)
				dragTargetIdx := nsgocore.NewSignal(cx, -1)
				dragDy := nsgocore.NewSignal(cx, 0.0)
				resetDrag := func() {
					dragFromIdx.Set(-1)
					dragTargetIdx.Set(-1)
					dragDy.Set(0)
				}

				cards := make([]nsgocore.Node, 0, len(all))
				rowCount := len(all)
				for idx, page := range all {
					rowIdx := idx
					v := page
					isPrimary := rowIdx == 0
					isCurrent := v.ID == curID

					imgPath := ws.ItemImagePathCached(v)
					thumbContent := thumb.Render(cx, thumb.Spec{
						ImagePath:       imgPath,
						Ext:             v.Extension,
						MediaKind:       MediaKind(v),
						Height:          previewPageThumbHeight,
						CornerRadius:    7,
						DocSize:         50,
						ResolveFileIcon: host.ResolveFileIcon,
					})

					var topBadge nsgocore.Node
					if isPrimary {
						topBadge = nsgocore.View{
							Style:    nsgocore.Style{Position: nsgocore.Absolute, Top: nsgocore.Pt(6), Left: nsgocore.Pt(6)},
							Children: []nsgocore.Node{appui.Badge(tr.T("variants.primaryBadge"), ui.BadgeAccent)},
						}
					} else {
						topBadge = nsgocore.View{
							Style: nsgocore.Style{
								Position:     nsgocore.Absolute,
								Top:          nsgocore.Pt(6),
								Left:         nsgocore.Pt(6),
								Padding:      nsgocore.Symmetric(2, 6),
								CornerRadius: 999,
							},
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{Background: colors.Text().Faded(0.68)}
							},
							Children: []nsgocore.Node{
								nsgocore.Text{
									Content:   fmt.Sprintf("#%d", rowIdx+1),
									Style:     nsgocore.Style{FontSize: 9.5, FontWeight: ui.Semibold},
									StyleFunc: ui.Colored(colors.Background),
								},
							},
						}
					}

					thumbChildren := []nsgocore.Node{thumbContent, topBadge}
					if ext := strings.ToUpper(itemExtension(v)); ext != "" {
						thumbChildren = append(thumbChildren, nsgocore.View{
							Style: nsgocore.Style{
								Position:     nsgocore.Absolute,
								Bottom:       nsgocore.Pt(6),
								Right:        nsgocore.Pt(6),
								Padding:      nsgocore.Symmetric(2, 6),
								CornerRadius: 999,
							},
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{Background: colors.Text().Faded(0.68)}
							},
							Children: []nsgocore.Node{
								nsgocore.Text{
									Content:   ext,
									Style:     nsgocore.Style{FontSize: 9, FontWeight: ui.Semibold},
									StyleFunc: ui.Colored(colors.Background),
								},
							},
						})
					}
					thumbChildren = append(thumbChildren, appui.SelectionRingOverlay(cx, "preview-page-"+v.ID, 7, func() bool { return isCurrent }, nil))

					pickBox := nsgocore.View{
						TestID:  "preview-page-pick-" + v.ID,
						Label:   v.Name,
						Role:    nsgocore.RoleButton,
						OnPress: func(nsgocore.PressEvent) { ws.SelectOrPreviewVariant(v) },
						OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
							ws.PopupMenu(pageItemContextMenu(ws, tr, vp.ID, all, v, rowIdx), ev.PagePosition)
						},
						Style: nsgocore.Style{
							Width:          nsgocore.Pct(100),
							Height:         nsgocore.Pt(previewPageThumbHeight),
							CornerRadius:   7,
							Overflow:       nsgocore.Hidden,
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifyCenter,
							Cursor:         nsgocore.CursorPointer,
						},
						StyleFunc: func() nsgocore.Style {
							return nsgocore.Style{
								Background: colors.Inset(),
								Hover:      &nsgocore.Style{Opacity: nsgocore.Alpha(0.92)},
							}
						},
						Children: thumbChildren,
					}

					title := v.Name
					if title == "" {
						title = v.Filename
					}

					cardNode := nsgocore.View{
						TestID: "preview-page-card-" + v.ID,
						Style:  nsgocore.Style{Width: nsgocore.Pct(100), Gap: 4},
						StyleFunc: func() nsgocore.Style {
							from := dragFromIdx.Get()
							if from < 0 {
								return nsgocore.Style{}
							}
							target := dragTargetIdx.Get()
							if rowIdx == from {
								return nsgocore.Style{
									ZIndex:    10,
									Opacity:   nsgocore.Alpha(0.92),
									Transform: nsgocore.Transform{TranslateY: nsgocore.Points(dragDy.Get())},
								}
							}
							if from < target && rowIdx > from && rowIdx <= target {
								return nsgocore.Style{Transform: nsgocore.Transform{TranslateY: -previewPageDragStep}}
							}
							if from > target && rowIdx >= target && rowIdx < from {
								return nsgocore.Style{Transform: nsgocore.Transform{TranslateY: previewPageDragStep}}
							}
							return nsgocore.Style{}
						},
						Children: []nsgocore.Node{
							pickBox,
							nsgocore.Text{
								Content:  title,
								MaxLines: 1,
								Style:    nsgocore.Style{FontSize: 11, FontWeight: ui.Semibold, Width: nsgocore.Pct(100)},
								StyleFunc: func() nsgocore.Style {
									if isCurrent {
										return nsgocore.Style{Color: colors.Accent()}
									}
									return nsgocore.Style{Color: colors.Text()}
								},
							},
						},
					}
					if rowCount > 1 {
						cardNode.PanActivation = nsgocore.PanActivation{ActiveOffsetY: 6}
						cardNode.OnPan = func(ev nsgocore.PanEvent) {
							dy := float64(ev.Translation.Y)
							switch ev.Phase {
							case nsgocore.GestureBegan:
								dragFromIdx.Set(rowIdx)
								dragDy.Set(dy)
								dragTargetIdx.Set(rowIdx)
							case nsgocore.GestureChanged:
								dragDy.Set(dy)
								target := max(0, min(rowCount-1, rowIdx+int(math.Round(dy/previewPageDragStep))))
								dragTargetIdx.Set(target)
							case nsgocore.GestureEnded:
								from := dragFromIdx.Get()
								if from < 0 {
									from = rowIdx
								}
								target := max(0, min(rowCount-1, from+int(math.Round(dy/previewPageDragStep))))
								resetDrag()
								if from >= 0 && target != from {
									ws.MoveVariantPageToPosition(vp.ID, all, v.ID, target)
								}
							case nsgocore.GestureCancelled:
								resetDrag()
							}
						}
					}
					cards = append(cards, cardNode)
				}

				scrollList := ui.ScrollView{
					TestID: "preview-pages-scroll",
					Style:  ui.FillRest,
					EdgeColor: func() nsgocore.Color {
						if liquidGlassEnabled(cx, host, ws) {
							return nsgocore.Transparent
						}
						return colors.Surface()
					},
					ContentStyle: nsgocore.Style{
						Padding: nsgocore.All(10),
						Gap:     previewPageCardGap,
					},
					Children: cards,
				}

				return nsgocore.View{
					Style:    ui.FillRest,
					Children: []nsgocore.Node{header, scrollList},
				}
			}),
		},
	}
}

func renderVariantSortControls(
	cx *nsgocore.Scope,
	host *Host,
	ws *Workspace,
	tr *i18n.Bundle,
	keyPrefix string,
	primaryID string,
	all []core.Item,
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	sortMenuOpen := nsgocore.NewSignal(cx, false)
	sortMode, isDesc := ws.VariantGroupSortStateFor(primaryID)

	menuRow := func(testID, label string, active bool, onSelect func()) nsgocore.Node {
		return nsgocore.View{
			TestID: testID,
			Label:  label,
			Role:   nsgocore.RoleButton,
			OnPress: func(nsgocore.PressEvent) {
				sortMenuOpen.Set(false)
				onSelect()
			},
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Height:       nsgocore.Pt(28),
				Padding:      nsgocore.Symmetric(0, 8),
				CornerRadius: 6,
				Gap:          8,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{Hover: &nsgocore.Style{Background: colors.Hover()}}
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{Width: nsgocore.Pt(14), AlignItems: nsgocore.AlignCenter},
					Children: func() []nsgocore.Node {
						if active {
							return []nsgocore.Node{ui.Icon(icons.Check, 12, colors.Text)}
						}
						return nil
					}(),
				},
				nsgocore.Text{
					Content:   label,
					MaxLines:  1,
					Style:     nsgocore.Style{FontSize: 12, FlexGrow: 1},
					StyleFunc: ui.Colored(colors.Text),
				},
			},
		}
	}

	sortTrigger := nsgocore.View{
		TestID: keyPrefix + "-sort-menu-btn",
		Label:  tr.T("variants.sort"),
		Style: nsgocore.Style{
			Width:          nsgocore.Pt(24),
			Height:         nsgocore.Pt(24),
			CornerRadius:   6,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{Hover: &nsgocore.Style{Background: colors.Hover()}}
		},
		Children: []nsgocore.Node{ui.Icon(icons.SlidersHorizontal, 13, colors.Muted)},
	}

	sortPopover := base.Popover{
		TestID:       keyPrefix + "-sort-menu",
		Open:         sortMenuOpen.Get,
		Placement:    nsgocore.PlaceBottom,
		Align:        nsgocore.AlignEnd,
		Offset:       4,
		Margin:       8,
		OnOpenChange: func(v bool, _ base.Reason) { sortMenuOpen.Set(v) },
		PopupStyle: nsgocore.Style{
			Width:           nsgocore.Pt(216),
			Padding:         nsgocore.All(6),
			CornerRadius:    10,
			BorderWidth:     1,
			Gap:             2,
			TransformOrigin: appui.PopupOrigin(nsgocore.PlaceBottom, nsgocore.AlignEnd),
		},
		PopupStyleFunc: func() nsgocore.Style {
			t, o, _, _ := overlayPopupMotion(cx, host, ws, nsgocore.PlaceBottom, nsgocore.AlignEnd)
			st := overlayPopupStyle(cx, host, ws, 10)
			st.TransformOrigin = o
			st.Transition = t
			return st
		},
		StartingStyle: func() nsgocore.Style {
			_, _, s, _ := overlayPopupMotion(cx, host, ws, nsgocore.PlaceBottom, nsgocore.AlignEnd)
			return s
		}(),
		EndingStyle: func() nsgocore.Style {
			_, _, _, e := overlayPopupMotion(cx, host, ws, nsgocore.PlaceBottom, nsgocore.AlignEnd)
			return e
		}(),
		Trigger: sortTrigger,
		Children: []nsgocore.Node{
			menuRow(keyPrefix+"-sort-manual", tr.T("variants.sortManual"), sortMode == "manual", func() {
				ws.SwitchVariantGroupToManual(primaryID)
			}),
			menuRow(keyPrefix+"-sort-name-asc", tr.T("variants.sortNameAsc"), sortMode == "name" && !isDesc, func() {
				ws.SortVariantGroupAlphanumeric(primaryID, false)
			}),
			menuRow(keyPrefix+"-sort-name-desc", tr.T("variants.sortNameDesc"), sortMode == "name" && isDesc, func() {
				ws.SortVariantGroupAlphanumeric(primaryID, true)
			}),
			appui.HairlineDivider(cx, nsgocore.Symmetric(4, 0)),
			menuRow(keyPrefix+"-sort-reverse", tr.T("variants.reverseOrder"), false, func() {
				ws.ReverseVariantGroupOrder(primaryID)
			}),
		},
	}

	return nsgocore.View{
		Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 2},
		Children: []nsgocore.Node{
			appui.GhostIconButton(keyPrefix+"-sort-dir", icons.ChevronsUpDown, tr.T("variants.toggleOrder"), 24, func() {
				ws.ToggleVariantGroupOrder(primaryID, all)
			}),
			sortPopover,
			appui.GhostIconButton(keyPrefix+"-add-file", icons.Plus, tr.T("variants.addFile"), 24, func() {
				ws.PickAndAddVariantFile(primaryID)
			}),
		},
	}
}

func pageItemContextMenu(ws *Workspace, tr *i18n.Bundle, primaryID string, all []core.Item, v core.Item, idx int) []desktop.MenuItem {
	isPrimary := idx == 0
	var items []desktop.MenuItem
	if !isPrimary {
		items = append(items, desktop.MenuItem{
			Label:    tr.T("variants.setPrimary"),
			OnSelect: func() { ws.SetPrimaryVariant(primaryID, v.ID) },
		})
	}
	if len(all) > 1 {
		if idx > 0 {
			items = append(items, desktop.MenuItem{
				Label:    tr.T("variants.moveUp"),
				OnSelect: func() { ws.MoveVariantPage(primaryID, all, v.ID, -1) },
			})
		}
		if idx < len(all)-1 {
			items = append(items, desktop.MenuItem{
				Label:    tr.T("variants.moveDown"),
				OnSelect: func() { ws.MoveVariantPage(primaryID, all, v.ID, 1) },
			})
		}
		if idx > 0 && !isPrimary {
			items = append(items, desktop.MenuItem{
				Label:    tr.T("variants.moveToTop"),
				OnSelect: func() { ws.MoveVariantPageToEdge(primaryID, all, v.ID, true) },
			})
		}
		if idx < len(all)-1 {
			items = append(items, desktop.MenuItem{
				Label:    tr.T("variants.moveToBottom"),
				OnSelect: func() { ws.MoveVariantPageToEdge(primaryID, all, v.ID, false) },
			})
		}
		sortMode, isDesc := ws.VariantGroupSortStateFor(primaryID)
		items = append(items,
			desktop.MenuItem{Separator: true},
			desktop.MenuItem{
				Label:    tr.T("variants.sortManual"),
				Radio:    true,
				Checked:  sortMode == "manual",
				OnSelect: func() { ws.SwitchVariantGroupToManual(primaryID) },
			},
			desktop.MenuItem{
				Label:    tr.T("variants.sortNameAsc"),
				Radio:    true,
				Checked:  sortMode == "name" && !isDesc,
				OnSelect: func() { ws.SortVariantGroupAlphanumeric(primaryID, false) },
			},
			desktop.MenuItem{
				Label:    tr.T("variants.sortNameDesc"),
				Radio:    true,
				Checked:  sortMode == "name" && isDesc,
				OnSelect: func() { ws.SortVariantGroupAlphanumeric(primaryID, true) },
			},
			desktop.MenuItem{
				Label:    tr.T("variants.reverseOrder"),
				OnSelect: func() { ws.ReverseVariantGroupOrder(primaryID) },
			},
		)
	}
	if !isPrimary {
		items = append(items,
			desktop.MenuItem{Separator: true},
			desktop.MenuItem{
				Label:    tr.T("variants.unlink"),
				OnSelect: func() { ws.UnlinkVariant(primaryID, v.ID) },
			},
		)
	}
	items = append(items,
		desktop.MenuItem{Separator: true},
		desktop.MenuItem{
			Label:    tr.T("variants.addFile"),
			OnSelect: func() { ws.PickAndAddVariantFile(primaryID) },
		},
	)
	return items
}
