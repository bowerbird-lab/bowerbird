package nsapp

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/pkg/gallery"
	"bowerbird/pkg/preview"
	"bowerbird/pkg/thumb"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderMobilePreview(
	cx *nsgocore.Scope,
	host *Host,
	ws *Workspace,
	ctrl *preview.Controller,
	previewBack appui.PredictiveBack,
) nsgocore.Node {
	bgBlack := nsgocore.RGB(0x0A0A0A)
	pillBg := nsgocore.RGBA(0x1C1C20, 0.88)
	pillBorder := nsgocore.RGBA(0xFFFFFF, 0.12)
	barBg := nsgocore.RGBA(0x18181C, 0.92)
	barBorder := nsgocore.RGBA(0xFFFFFF, 0.10)
	fgPrimary := nsgocore.RGB(0xF4F4F5)
	fgSecondary := nsgocore.RGB(0xD4D4D8)
	fgMuted := nsgocore.RGB(0x8F8F98)
	accentBlue := nsgocore.RGB(0x0078D6)
	favRed := nsgocore.RGB(0xFF4D5A)
	white := nsgocore.RGB(0xFFFFFF)

	moreOpen := nsgocore.NewSignal(cx, false)

	return nsgocore.View{
		TestID: "preview-overlay",
		Style: nsgocore.Style{
			Position: nsgocore.Absolute,
			Top:      nsgocore.Pt(0),
			Left:     nsgocore.Pt(0),
			Right:    nsgocore.Pt(0),
			Bottom:   nsgocore.Pt(0),
			ZIndex:   20,
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{Background: bgBlack}.Merge(previewBack.PageStyle(cx))
		},
		Children: []nsgocore.Node{
			langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				if host != nil {
					_ = host.PluginVersion()
				}
				if ws.previewVariantID != nil {
					_ = ws.previewVariantID.Get()
				}
				standalone := ws.PreviewStandaloneItem()
				total := ws.ItemCount()
				idx := ws.previewIndex.Get()
				if standalone == nil && (total == 0 || idx < 0 || idx >= total) {
					return nsgocore.View{
						Style:    ui.FillRest,
						Children: []nsgocore.Node{appui.EmptyState(cx, icons.Eye, tr.T("gallery.empty"), "", tr.T("common.close"), ws.ClosePreview, "preview-empty")},
					}
				}

				cur := ws.CurrentPreviewItem()
				kind := MediaKind(cur)
				overlayCtx := PreviewOverlayContext{
					Host:       host,
					Workspace:  ws,
					Controller: ctrl,
					Translator: tr,
					Item:       cur,
					MediaKind:  kind,
				}
				title := cur.Name
				if title == "" {
					title = cur.Filename
				}
				var subParts []string
				if standalone == nil {
					subParts = append(subParts, fmt.Sprintf("%s / %s", formatMobileCount(idx+1), formatMobileCount(total)))
				}
				if cur.Width > 0 && cur.Height > 0 {
					subParts = append(subParts, fmt.Sprintf("%d × %d", cur.Width, cur.Height))
				}
				sub := strings.Join(subParts, " · ")

				stage := nsgocore.View{
					Style: ui.FillRest,
					Children: []nsgocore.Node{
						renderPreviewStage(cx, host, ws, ctrl, tr, cur, kind, overlayCtx),
					},
				}

				topBar := nsgocore.Show{
					When: ws.IsMobilePreviewChromeVisible,
					Then: func(cx *nsgocore.Scope) nsgocore.Node {
						moreItems := []nsgocore.Node{}
						if !ws.IsRemote() {
							moreItems = append(moreItems, mobilePreviewMenuRow("preview-more-open", tr.T("mobile.previewOpenOriginal"), icons.ExternalLink, func() {
								moreOpen.Set(false)
								if ws.svc != nil && cur.ID != "" {
									_ = ws.svc.OpenWithDefaultApp(cur.ID)
								}
							}))
						}
						moreItems = append(moreItems, mobilePreviewMenuRow("preview-more-copy-id", tr.T("inspector.copyId"), icons.Copy, func() {
							moreOpen.Set(false)
							ws.CopyItemIDs([]string{cur.ID}, tr)
						}))
						if standalone == nil && total > 1 {
							moreItems = append(moreItems,
								mobilePreviewMenuRow("preview-more-prev", tr.T("preview.previous"), icons.ChevronLeft, func() {
									moreOpen.Set(false)
									ws.StepPreview(-1)
								}),
								mobilePreviewMenuRow("preview-more-next", tr.T("preview.next"), icons.ChevronRight, func() {
									moreOpen.Set(false)
									ws.StepPreview(1)
								}),
							)
						}

						rightPillKids := make([]nsgocore.Node, 0, 4)
						for _, ov := range ws.PreviewOverlays() {
							if !ov.Visible(overlayCtx) {
								continue
							}
							if btn := ov.HeaderButton(cx, overlayCtx); btn != nil {
								rightPillKids = append(rightPillKids, btn)
							}
						}
						rightPillKids = append(rightPillKids,
							nsgocore.View{
								TestID: "inspector-toggle",
								Label:  tr.T("inspector.title"),
								Role:   nsgocore.RoleButton,
								StyleFunc: func() nsgocore.Style {
									bg := nsgocore.Transparent
									if ws.IsInspectorOpen() {
										bg = accentBlue
									}
									return nsgocore.Style{
										Width:          nsgocore.Pt(34),
										Height:         nsgocore.Pt(34),
										CornerRadius:   999,
										Background:     bg,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifyCenter,
										Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.7)},
									}
								},
								OnPress: func(nsgocore.PressEvent) { ws.ToggleInspector() },
								Children: []nsgocore.Node{
									icons.Node(icons.Info, 17, func() nsgocore.Color {
										if ws.IsInspectorOpen() {
											return white
										}
										return fgPrimary
									}),
								},
							},
							base.Popover{
								TestID:       "mobile-preview-more-menu",
								Open:         moreOpen.Get,
								Placement:    nsgocore.PlaceBottom,
								Align:        nsgocore.AlignEnd,
								Offset:       6,
								Margin:       10,
								OnOpenChange: func(v bool, _ base.Reason) { moreOpen.Set(v) },
								PopupStyle: nsgocore.Style{
									Width:        nsgocore.Pt(188),
									Padding:      nsgocore.All(6),
									CornerRadius: 12,
									Background:   nsgocore.RGB(0x1C1C20),
									BorderWidth:  0.5,
									BorderColor:  pillBorder,
									Gap:          2,
								},
								Trigger: nsgocore.View{
									TestID: "mobile-preview-more",
									Label:  tr.T("common.more"),
									Role:   nsgocore.RoleButton,
									Style: nsgocore.Style{
										Width:          nsgocore.Pt(34),
										Height:         nsgocore.Pt(34),
										CornerRadius:   999,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifyCenter,
										Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.7)},
									},
									Children: []nsgocore.Node{
										icons.Static(icons.Ellipsis(), 17, fgPrimary),
									},
								},
								Children: moreItems,
							},
						)

						return nsgocore.View{
							TestID: "mobile-preview-header",
							StyleFunc: func() nsgocore.Style {
								safe := nsgocore.Insets(cx)
								return nsgocore.Style{
									Position:      nsgocore.Absolute,
									Top:           nsgocore.Pt(0),
									Left:          nsgocore.Pt(0),
									Right:         nsgocore.Pt(0),
									Padding:       nsgocore.Edges{Top: safe.Top + 6, Left: safe.Left + 12, Right: safe.Right + 12, Bottom: 8},
									Direction:     nsgocore.Row,
									AlignItems:    nsgocore.AlignCenter,
									Gap:           10,
									ZIndex:        24,
									PointerEvents: nsgocore.PointerEventsBoxNone,
									Gradients: []nsgocore.Gradient{
										nsgocore.LinearGradient(180, nsgocore.RGBA(0x0A0A0A, 0.86), nsgocore.RGBA(0x0A0A0A, 0.45), nsgocore.Transparent),
									},
								}
							},
							Children: []nsgocore.Node{
								nsgocore.View{
									TestID: "preview-close",
									Label:  tr.T("common.close"),
									Role:   nsgocore.RoleButton,
									Style: nsgocore.Style{
										Width:          nsgocore.Pt(40),
										Height:         nsgocore.Pt(40),
										CornerRadius:   999,
										Background:     pillBg,
										BorderWidth:    0.5,
										BorderColor:    pillBorder,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifyCenter,
										FlexShrink:     nsgocore.NoShrink,
										PointerEvents:  nsgocore.PointerEventsAuto,
										Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.7)},
									},
									OnPress: func(nsgocore.PressEvent) { ws.ClosePreview() },
									Children: []nsgocore.Node{
										icons.Static(icons.ChevronLeft(), 19, fgPrimary),
									},
								},
								nsgocore.View{
									Style: nsgocore.Style{
										FlexGrow:      1,
										MinWidth:      nsgocore.Pt(0),
										AlignItems:    nsgocore.AlignCenter,
										Gap:           1,
										PointerEvents: nsgocore.PointerEventsNone,
									},
									Children: []nsgocore.Node{
										nsgocore.Text{
											TestID:   "preview-title",
											Content:  title,
											MaxLines: 1,
											Style:    nsgocore.Style{FontSize: 13.5, FontWeight: ui.Semibold, Color: fgPrimary},
										},
										nsgocore.Text{
											TestID:   "preview-subtitle",
											Content:  sub,
											MaxLines: 1,
											Style:    nsgocore.Style{FontSize: 11, FontFamily: ui.Mono, Color: fgMuted},
										},
									},
								},
								nsgocore.View{
									Style: nsgocore.Style{
										Direction:     nsgocore.Row,
										AlignItems:    nsgocore.AlignCenter,
										Height:        nsgocore.Pt(40),
										Padding:       nsgocore.All(3),
										Gap:           2,
										CornerRadius:  999,
										Background:    pillBg,
										BorderWidth:   0.5,
										BorderColor:   pillBorder,
										FlexShrink:    nsgocore.NoShrink,
										PointerEvents: nsgocore.PointerEventsAuto,
									},
									Children: rightPillKids,
								},
							},
						}
					},
				}

				bottomOverlay := nsgocore.Show{
					When: ws.IsMobilePreviewChromeVisible,
					Then: func(cx *nsgocore.Scope) nsgocore.Node {
						actionBtn := func(testID, label string, iconFn func() *icons.Icon, tint nsgocore.Color, ref *nsgocore.Ref, onPress func()) nsgocore.Node {
							return nsgocore.View{
								TestID: testID,
								Ref:    ref,
								Label:  label,
								Role:   nsgocore.RoleButton,
								Style: nsgocore.Style{
									FlexGrow:       1,
									FlexBasis:      nsgocore.Pt(0),
									AlignItems:     nsgocore.AlignCenter,
									JustifyContent: nsgocore.JustifyCenter,
									Gap:            2,
									Height:         nsgocore.Pt(46),
									CornerRadius:   10,
									Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.65)},
								},
								OnPress: func(nsgocore.PressEvent) {
									if onPress != nil {
										onPress()
									}
								},
								Children: []nsgocore.Node{
									icons.Static(iconFn(), 18, tint),
									nsgocore.Text{Content: label, Style: nsgocore.Style{FontSize: 10, FontWeight: ui.Medium, Color: tint}},
								},
							}
						}

						zoomPill := nsgocore.View{
							TestID: "preview-zoom-pill",
							Role:   nsgocore.RoleButton,
							Style: nsgocore.Style{
								AlignSelf:      nsgocore.AlignEnd,
								Height:         nsgocore.Pt(24),
								Padding:        nsgocore.Symmetric(0, 9),
								CornerRadius:   999,
								Background:     nsgocore.RGBA(0x0A0A0C, 0.62),
								BorderWidth:    0.5,
								BorderColor:    nsgocore.RGBA(0xFFFFFF, 0.14),
								AlignItems:     nsgocore.AlignCenter,
								JustifyContent: nsgocore.JustifyCenter,
								PointerEvents:  nsgocore.PointerEventsAuto,
								Margin:         nsgocore.Edges{Bottom: 10},
							},
							OnPress: func(nsgocore.PressEvent) {
								if ctrl == nil {
									return
								}
								if math.Abs(ctrl.StateUntracked().Zoom-1.0) > 0.05 {
									ctrl.Reset()
								} else {
									ctrl.SetZoom(2.0)
								}
							},
							Children: []nsgocore.Node{
								nsgocore.Text{
									ContentFunc: func() string {
										z := 1.0
										if ws.previewZoom != nil && ws.previewZoom.Get() > 0 {
											z = ws.previewZoom.Get()
										}
										return fmt.Sprintf("%.0f%%", z*100)
									},
									Style: nsgocore.Style{FontSize: 11, FontFamily: ui.Mono, Color: fgPrimary},
								},
							},
						}

						var filmstripNode nsgocore.Node
						showStrip := (ws.prefs == nil || ws.prefs.Get().LayoutMode != gallery.ModeFreeform) && (total > 1 || len(ws.CurrentPreviewCollectionPages()) > 1)
						if showStrip {
							filmstripNode = renderMobilePreviewFilmstrip(cx, host, ws, tr, cur, accentBlue, fgMuted)
						}

						actionBar := nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
							isFav := slices.Contains(cur.Tags, core.FavoriteTagName)
							if act := ws.activeItem.Get(); act != nil && act.ID == cur.ID {
								isFav = slices.Contains(act.Tags, core.FavoriteTagName)
							}
							favLabel := tr.T("mobile.previewFavorite")
							favColor := fgSecondary
							if isFav {
								favLabel = tr.T("mobile.previewFavorited")
								favColor = favRed
							}
							shareRef := &nsgocore.Ref{}
							return nsgocore.View{
								TestID: "mobile-preview-action-bar",
								Style: nsgocore.Style{
									Direction:      nsgocore.Row,
									AlignItems:     nsgocore.AlignCenter,
									JustifyContent: nsgocore.JustifySpaceAround,
									Height:         nsgocore.Pt(52),
									Padding:        nsgocore.Symmetric(0, 6),
									CornerRadius:   14,
									Background:     barBg,
									BorderWidth:    0.5,
									BorderColor:    barBorder,
									PointerEvents:  nsgocore.PointerEventsAuto,
								},
								Children: []nsgocore.Node{
									actionBtn("mobile-preview-favorite", favLabel, icons.Heart, favColor, nil, func() {
										if cur.ID == "" {
											return
										}
										if ws.IsRemote() && ws.remoteClient != nil {
											client := ws.remoteClient
											id := cur.ID
											go func() {
												ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
												defer cancel()
												if err := client.AddTag(ctx, id, core.FavoriteTagName); err == nil {
													ws.postUI(func() {
														ws.hydrateRemoteItemDetail(cur)
														ws.Toast(ui.ToastSuccess, tr.T("mobile.favorited"))
													})
												}
											}()
											return
										}
										if ws.svc == nil {
											return
										}
										_, _ = ws.svc.ToggleFavorite(cur.ID)
										if loaded, err := ws.svc.GetItem(cur.ID); err == nil && loaded != nil {
											ws.activeItem.Set(loaded)
										}
										ws.RefreshAll()
									}),
									actionBtn("mobile-preview-tag", tr.T("mobile.previewTag"), icons.Tag, fgSecondary, nil, func() {
										ws.SelectItem(cur.ID, false)
										ws.SetMobileBatchSheet("tag")
									}),
									actionBtn("mobile-preview-share", tr.T("mobile.previewShare"), icons.Share2, fgSecondary, shareRef, func() {
										ws.ShareItems([]string{cur.ID}, tr, shareRef)
									}),
									actionBtn("mobile-preview-delete", tr.T("mobile.previewDelete"), icons.Trash, fgSecondary, nil, func() {
										ws.SelectItem(cur.ID, false)
										ws.RequestDeleteSelected()
									}),
								},
							}
						})

						kids := []nsgocore.Node{zoomPill}
						if filmstripNode != nil {
							kids = append(kids, filmstripNode)
						}
						kids = append(kids, actionBar)

						return nsgocore.View{
							StyleFunc: func() nsgocore.Style {
								safe := nsgocore.Insets(cx)
								return nsgocore.Style{
									Position:      nsgocore.Absolute,
									Left:          nsgocore.Pt(0),
									Right:         nsgocore.Pt(0),
									Bottom:        nsgocore.Pt(0),
									Padding:       nsgocore.Edges{Top: 22, Left: safe.Left + 14, Right: safe.Right + 14, Bottom: safe.Bottom + 8},
									ZIndex:        24,
									PointerEvents: nsgocore.PointerEventsBoxNone,
									Gradients: []nsgocore.Gradient{
										nsgocore.LinearGradient(0, nsgocore.RGBA(0x0A0A0A, 0.90), nsgocore.RGBA(0x0A0A0A, 0.50), nsgocore.Transparent),
									},
								}
							},
							Children: kids,
						}
					},
				}

				return nsgocore.View{
					Style:    ui.FillRest,
					Children: []nsgocore.Node{stage, topBar, bottomOverlay},
				}
			}),
		},
	}
}

func mobilePreviewMenuRow(testID, label string, iconFn func() *icons.Icon, onPress func()) nsgocore.Node {
	return nsgocore.View{
		TestID: testID,
		Role:   nsgocore.RoleButton,
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Gap:          10,
			Height:       nsgocore.Pt(36),
			Padding:      nsgocore.Symmetric(0, 10),
			CornerRadius: 8,
			Pressed:      &nsgocore.Style{Background: nsgocore.RGBA(0xFFFFFF, 0.10)},
		},
		OnPress: func(nsgocore.PressEvent) {
			if onPress != nil {
				onPress()
			}
		},
		Children: []nsgocore.Node{
			icons.Static(iconFn(), 15, nsgocore.RGB(0xE4E4E7)),
			nsgocore.Text{Content: label, Style: nsgocore.Style{FontSize: 13.5, Color: nsgocore.RGB(0xF4F4F5)}},
		},
	}
}

func renderMobilePreviewFilmstrip(
	cx *nsgocore.Scope,
	host *Host,
	ws *Workspace,
	tr *i18n.Bundle,
	cur core.Item,
	accentBlue nsgocore.Color,
	fgMuted nsgocore.Color,
) nsgocore.Node {
	pages := ws.CurrentPreviewCollectionPages()
	isCollection := len(pages) > 1
	st := ws.Store()
	total := st.Len()
	curIdx := ws.previewIndex.Get()
	metaTitle := tr.T("mobile.previewItems")
	if isCollection {
		total = len(pages)
		metaTitle = tr.T("mobile.previewPages")
		curIdx = 0
		for i := range pages {
			if pages[i].ID == cur.ID {
				curIdx = i
				break
			}
		}
	}
	if !isCollection && ws.PreviewStandaloneItem() != nil {
		return nil
	}
	if total == 0 {
		return nil
	}
	start := max(0, curIdx-12)
	end := min(total, curIdx+13)
	thumbs := make([]nsgocore.Node, 0, end-start+1)
	for i := start; i < end; i++ {
		index := i
		var it core.Item
		if isCollection {
			it = pages[index]
		} else {
			it = st.ItemAt(index)
		}
		active := index == curIdx
		borderColor := nsgocore.RGBA(0xFFFFFF, 0.14)
		borderW := nsgocore.Points(0.5)
		if active {
			borderColor = accentBlue
			borderW = 2
		}
		thumbs = append(thumbs, nsgocore.View{
			TestID: fmt.Sprintf("preview-filmstrip-%d", index),
			Label:  it.Name,
			Style: nsgocore.Style{
				Width:        nsgocore.Pt(58),
				Height:       nsgocore.Pt(46),
				CornerRadius: 7,
				Overflow:     nsgocore.Hidden,
				BorderWidth:  borderW,
				BorderColor:  borderColor,
				FlexShrink:   nsgocore.NoShrink,
				Background:   nsgocore.RGB(0x1C1C20),
			},
			OnPress: func(nsgocore.PressEvent) {
				if isCollection {
					ws.SelectOrPreviewVariant(it)
					return
				}
				ws.JumpPreview(index)
			},
			Children: []nsgocore.Node{
				thumb.Render(cx, thumb.Spec{
					ImagePath:       ws.ItemImagePathCached(it),
					Ext:             it.Extension,
					MediaKind:       MediaKind(it),
					DocSize:         thumb.DocSizeForBox(58, 46, 22),
					ResolveFileIcon: host.ResolveFileIcon,
				}),
			},
		})
	}
	primaryID := cur.ID
	if cur.VariantOf != "" {
		primaryID = cur.VariantOf
	}
	thumbs = append(thumbs, nsgocore.View{
		TestID: "preview-add-page",
		Role:   nsgocore.RoleButton,
		Style: nsgocore.Style{
			Width:          nsgocore.Pt(46),
			Height:         nsgocore.Pt(46),
			CornerRadius:   7,
			BorderWidth:    1,
			BorderStyle:    nsgocore.BorderDashed,
			BorderColor:    nsgocore.RGBA(0xFFFFFF, 0.22),
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			FlexShrink:     nsgocore.NoShrink,
		},
		OnPress: func(nsgocore.PressEvent) { ws.PickAndAddVariantFile(primaryID) },
		Children: []nsgocore.Node{
			icons.Static(icons.Plus(), 16, fgMuted),
		},
	})

	return nsgocore.View{
		TestID: "preview-filmstrip-bar",
		Style: nsgocore.Style{
			Gap:           8,
			Margin:        nsgocore.Edges{Bottom: 12},
			PointerEvents: nsgocore.PointerEventsAuto,
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					Padding:        nsgocore.Symmetric(0, 2),
				},
				Children: []nsgocore.Node{
					nsgocore.Text{Content: metaTitle, Style: nsgocore.Style{FontSize: 11.5, Color: fgMuted}},
					nsgocore.Text{Content: fmt.Sprintf("%d / %d", curIdx+1, total), Style: nsgocore.Style{FontSize: 11.5, FontFamily: ui.Mono, Color: fgMuted}},
				},
			},
			ui.ScrollView{
				TestID:       "preview-filmstrip",
				Horizontal:   true,
				Style:        nsgocore.Style{Height: nsgocore.Pt(48)},
				EdgeColor:    func() nsgocore.Color { return nsgocore.Transparent },
				ContentStyle: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
				Children:     thumbs,
			},
		},
	}
}
