package nsapp

import (
	"fmt"
	"runtime"
	"slices"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/ui"
)

// On Linux, nsgo turns Ctrl+wheel into 2^(-delta/20) pseudo-pinch events whenever OnPinch is set; omitting OnPinch without touch gestures delivers full wheel notch deltas to OnWheel.
func useCanvasPinch(ws *Workspace) bool {
	if runtime.GOOS != "linux" {
		return true
	}
	if ws != nil && ws.host != nil && ws.host.IsMobile() {
		return true
	}
	return ws != nil && ws.prefs != nil && ws.prefs.GetUntracked().EnableTouchGestures
}

func renderCanvasHeaderContent(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return nsgocore.View{
		TestID: "canvas-header-content",
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			Gap:        8,
			FlexGrow:   1,
			MinWidth:   nsgocore.Pt(0),
		},
		Children: []nsgocore.Node{
			glassCapsuleGroup(cx, host, ws, "header-nav-group", 0, nsgocore.Symmetric(1, 2),
				appui.IconButton(appui.IconButtonSpec{
					TestID:   "header-back",
					Icon:     icons.ChevronLeft,
					Label:    tr.T("common.back"),
					Variant:  ui.IconButtonGhost,
					IconSize: 16,
					Disabled: func() bool { return !ws.CanGoBack() },
					OnPress:  func() { ws.GoHistory(-1) },
				}),
				appui.IconButton(appui.IconButtonSpec{
					TestID:   "header-forward",
					Icon:     icons.ChevronRight,
					Label:    tr.T("common.forward"),
					Variant:  ui.IconButtonGhost,
					IconSize: 16,
					Disabled: func() bool { return !ws.CanGoForward() },
					OnPress:  func() { ws.GoHistory(1) },
				}),
			),
			nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
				c := ws.activeCanvas.Get()
				if c == nil {
					return ui.Text(tr.T("canvas.sidebarTitle"), 13, ui.Semibold, colors.Text)
				}
				return nsgocore.View{
					Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
					Children: []nsgocore.Node{
						icons.Node(icons.Infinity, 14, colors.Accent),
						nsgocore.View{
							TestID: "canvas-header-title",
							Role:   nsgocore.RoleButton,
							OnPress: func(nsgocore.PressEvent) {
								ws.renameCanvasID.Set(c.ID)
								ws.canvasNameDraft.Set(c.Name)
								ws.renameCanvasOpen.Set(true)
							},
							Style: nsgocore.Style{
								Padding:      nsgocore.Symmetric(3, 6),
								CornerRadius: 6,
							},
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{
									Background: nsgocore.Transparent,
									Hover:      &nsgocore.Style{Background: colors.Hover()},
								}
							},
							Children: []nsgocore.Node{
								ui.Text(c.Name, 13, ui.Semibold, colors.Text),
							},
						},
						ui.Text(tr.Tf("canvas.itemCount", map[string]any{"count": len(c.Data.Nodes)}), 11, ui.Regular, colors.Faint),
					},
				}
			}),
			nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}},
		},
	}
}

func renderCanvasHeaderActions(cx *nsgocore.Scope, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	return nsgocore.View{
		Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
		Children: []nsgocore.Node{
			appui.SmallButton(ui.ButtonPrimary, "canvas-header-new", tr.T("canvas.newCanvas"), icons.Plus, func() {
				ws.createCanvasItemIDs.Set(nil)
				ws.canvasNameDraft.Set("")
				ws.createCanvasOpen.Set(true)
			}),
		},
	}
}

type canvasNodeContentKey struct {
	id           string
	kind         string
	mediaType    string
	label        string
	text         string
	subjectCount int
	subjectKey   string
	status       string
	errMsg       string
	prompt       string
	refItemID    string
	nodeW        float64
	nodeH        float64
}

const textNodeSkeletonZoom = 0.45

func textNodeUsesSkeleton(zoom float64) bool {
	return zoom < textNodeSkeletonZoom
}

func renderCanvasOverlayNodeInner(cx *nsgocore.Scope, engine *CanvasEngine, picker *canvasPickerState, ws *Workspace, tr *i18n.Bundle, colors ui.Colors, key canvasNodeContentKey, item func() core.CanvasNode) nsgocore.Node {
	hud := engine.HUD()
	if key.kind == core.CanvasNodeKindSubject {
		nodeID := key.id
		nameDraft := nsgocore.NewSignal(cx, key.label)
		descDraft := nsgocore.NewSignal(cx, key.text)
		dropOver := nsgocore.NewSignal(cx, false)
		zoomTracked := func() float64 {
			_ = hud.OverlayTransformRev.Get()
			return clampZoom(engine.Camera().Zoom)
		}
		commitName := func() {
			if hud.EditingLabelNodeID.GetUntracked() == nodeID {
				engine.SetNodeLabel(nodeID, nameDraft.GetUntracked())
				hud.EditingLabelNodeID.Set("")
			}
		}
		commitDesc := func() {
			if hud.EditingSubjectDescID.GetUntracked() == nodeID {
				engine.UpdateNodeText(nodeID, descDraft.GetUntracked())
				hud.EditingSubjectDescID.Set("")
			}
		}
		subjectDropDesktop := nsgocore.DesktopViewProps{
			DropValueTypes:   []string{appui.DragTypeItems},
			DropValueActions: nsgocore.DragActionMove | nsgocore.DragActionCopy | nsgocore.DragActionLink,
			OnValueDragEnter: func(ev nsgocore.ValueDropEvent) {
				if len(appui.DecodeItemDragEvent(ev)) > 0 {
					dropOver.Set(true)
				}
			},
			OnValueDragMove: func(ev nsgocore.ValueDropEvent) {
				if len(appui.DecodeItemDragEvent(ev)) > 0 {
					dropOver.Set(true)
				}
			},
			OnValueDragLeave: func(nsgocore.ValueDropEvent) { dropOver.Set(false) },
			OnValueDrop: func(ev nsgocore.ValueDropEvent) {
				dropOver.Set(false)
				if ids := appui.DecodeItemDragEvent(ev); len(ids) > 0 {
					engine.AddItemsToSubject(nodeID, ids)
				}
			},
		}
		nd := item()
		displayName := engine.NodeDisplayName(nd)

		var bodyNode nsgocore.Node
		if len(nd.SubjectItemIDs) == 0 {
			bodyNode = nsgocore.View{
				TestID: "canvas-subject-empty-" + nodeID,
				Style: nsgocore.Style{
					FlexGrow:       1,
					MinHeight:      nsgocore.Pt(0),
					CornerRadius:   10,
					BorderWidth:    1,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
					Gap:            10,
					Padding:        nsgocore.All(12),
				},
				StyleFunc: func() nsgocore.Style {
					if dropOver.Get() {
						return nsgocore.Style{Background: colors.Accent().Faded(0.10), BorderColor: colors.Accent()}
					}
					return nsgocore.Style{Background: colors.Inset(), BorderColor: colors.Border()}
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						TestID: "canvas-subject-add-asset-" + nodeID,
						Role:   nsgocore.RoleButton,
						OnPress: func(nsgocore.PressEvent) {
							if picker != nil {
								picker.showForSubject(ws, nodeID)
							}
						},
						Style: nsgocore.Style{
							Direction:    nsgocore.Row,
							AlignItems:   nsgocore.AlignCenter,
							Gap:          6,
							Padding:      nsgocore.Symmetric(7, 14),
							CornerRadius: 8,
						},
						StyleFunc: func() nsgocore.Style {
							return nsgocore.Style{
								Background: nsgocore.Transparent,
								Hover:      &nsgocore.Style{Background: colors.Hover()},
							}
						},
						Children: []nsgocore.Node{
							icons.Node(icons.Plus, 14, colors.Text),
							ui.Text(tr.T("canvas.subjectAddAsset"), 12.5, ui.Medium, colors.Text),
						},
					},
					ui.Text(tr.T("canvas.subjectMultiViewHint"), 11, ui.Regular, colors.Faint),
				},
			}
		} else {
			tiles := make([]nsgocore.Node, 0, len(nd.SubjectItemIDs)+1)
			for _, subID := range nd.SubjectItemIDs {
				sid := subID
				var imgChild nsgocore.Node = nsgocore.View{
					Style:     nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pct(100), AlignItems: nsgocore.AlignCenter, JustifyContent: nsgocore.JustifyCenter},
					StyleFunc: ui.Filled(colors.Inset),
					Children:  []nsgocore.Node{icons.Node(icons.Image, 16, colors.Faint)},
				}
				if ws != nil {
					if it, found := ws.CanvasItemByID(sid); found {
						p := it.FilePath
						if p == "" {
							p = ws.ItemImagePathCached(it)
						}
						if p != "" {
							imgChild = nsgocore.Image{
								Source:     nsgocore.Src(p),
								ResizeMode: nsgocore.Cover,
								Style:      nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pct(100)},
							}
						}
					}
				}
				tiles = append(tiles, nsgocore.View{
					TestID: "canvas-subject-item-" + nodeID + "-" + sid,
					Style: nsgocore.Style{
						Width:        nsgocore.Pt(78),
						Height:       nsgocore.Pt(78),
						CornerRadius: 8,
						BorderWidth:  1,
						Overflow:     nsgocore.Hidden,
						Position:     nsgocore.Relative,
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{BorderColor: colors.Border()}
					},
					Children: []nsgocore.Node{
						imgChild,
						nsgocore.View{
							TestID: "canvas-subject-remove-" + nodeID + "-" + sid,
							Role:   nsgocore.RoleButton,
							OnPress: func(nsgocore.PressEvent) {
								engine.RemoveItemFromSubject(nodeID, sid)
							},
							Style: nsgocore.Style{
								Position:       nsgocore.Absolute,
								Top:            nsgocore.Pt(3),
								Right:          nsgocore.Pt(3),
								Width:          nsgocore.Pt(18),
								Height:         nsgocore.Pt(18),
								CornerRadius:   9,
								Background:     ui.Black(0.62),
								AlignItems:     nsgocore.AlignCenter,
								JustifyContent: nsgocore.JustifyCenter,
							},
							Children: []nsgocore.Node{
								icons.Static(icons.X(), 10, nsgocore.Color(0xFFFFFFFF)),
							},
						},
					},
				})
			}
			tiles = append(tiles, nsgocore.View{
				TestID: "canvas-subject-add-asset-" + nodeID,
				Role:   nsgocore.RoleButton,
				OnPress: func(nsgocore.PressEvent) {
					if picker != nil {
						picker.showForSubject(ws, nodeID)
					}
				},
				Style: nsgocore.Style{
					Width:          nsgocore.Pt(78),
					Height:         nsgocore.Pt(78),
					CornerRadius:   8,
					BorderWidth:    1,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
					Gap:            4,
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{
						Background:  colors.Inset(),
						BorderColor: colors.Border(),
						Hover:       &nsgocore.Style{Background: colors.Hover(), BorderColor: colors.Accent()},
					}
				},
				Children: []nsgocore.Node{
					icons.Node(icons.Plus, 16, colors.Muted),
					ui.Text(tr.T("canvas.subjectAddMore"), 10.5, ui.Medium, colors.Muted),
				},
			})
			bodyNode = nsgocore.View{
				Style: nsgocore.Style{
					FlexGrow:     1,
					MinHeight:    nsgocore.Pt(0),
					CornerRadius: 10,
					BorderWidth:  1,
					Padding:      nsgocore.All(8),
					Direction:    nsgocore.Row,
					Wrap:         nsgocore.Wrap,
					Gap:          6,
					AlignContent: nsgocore.AlignStart,
					Overflow:     nsgocore.Hidden,
				},
				StyleFunc: func() nsgocore.Style {
					if dropOver.Get() {
						return nsgocore.Style{Background: colors.Accent().Faded(0.10), BorderColor: colors.Accent()}
					}
					return nsgocore.Style{Background: colors.Inset(), BorderColor: colors.Border()}
				},
				Children: tiles,
			}
		}

		return nsgocore.View{
			TestID:  "canvas-subject-card-" + nodeID,
			Desktop: subjectDropDesktop,
			Style: nsgocore.Style{
				Width:     nsgocore.Pct(100),
				Height:    nsgocore.Pct(100),
				Direction: nsgocore.Column,
				Padding:   nsgocore.All(12),
				Gap:       8,
				Overflow:  nsgocore.Hidden,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{Background: colors.Surface()}
			},
			Children: []nsgocore.Node{
				nsgocore.Show{
					When: func() bool { return hud.EditingLabelNodeID.Get() == nodeID },
					Then: func(*nsgocore.Scope) nsgocore.Node {
						return nsgocore.View{
							Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
							Children: []nsgocore.Node{
								ui.Text("@", 14, ui.Semibold, colors.Accent),
								nsgocore.Input{
									TestID:    "canvas-subject-name-input-" + nodeID,
									AutoFocus: true,
									Value:     nameDraft.Get,
									OnChange:  nameDraft.Set,
									OnSubmit:  func(string) { commitName() },
									OnBlur:    commitName,
									Style: nsgocore.Style{
										FlexGrow:     1,
										Height:       nsgocore.Pt(26),
										Padding:      nsgocore.Symmetric(2, 6),
										CornerRadius: 6,
										BorderWidth:  1,
									},
									StyleFunc: func() nsgocore.Style {
										return nsgocore.Style{
											FontSize:    13,
											Color:       colors.Text(),
											Background:  colors.Inset(),
											BorderColor: colors.Accent(),
										}
									},
								},
							},
						}
					},
					Else: func(*nsgocore.Scope) nsgocore.Node {
						return nsgocore.View{
							TestID: "canvas-subject-name-btn-" + nodeID,
							Role:   nsgocore.RoleButton,
							OnPress: func(nsgocore.PressEvent) {
								nameDraft.Set(displayName)
								hud.EditingLabelNodeID.Set(nodeID)
							},
							Style: nsgocore.Style{
								Direction:    nsgocore.Row,
								AlignItems:   nsgocore.AlignCenter,
								Gap:          6,
								AlignSelf:    nsgocore.AlignStart,
								Padding:      nsgocore.Symmetric(2, 4),
								CornerRadius: 6,
							},
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{Hover: &nsgocore.Style{Background: colors.Hover()}}
							},
							Children: []nsgocore.Node{
								ui.Text("@ "+displayName, 14, ui.Semibold, colors.Text),
								icons.Node(icons.Pencil, 12, colors.Muted),
							},
						}
					},
				},
				nsgocore.Show{
					When: func() bool { return hud.EditingSubjectDescID.Get() == nodeID },
					Then: func(*nsgocore.Scope) nsgocore.Node {
						return nsgocore.Input{
							TestID:      "canvas-subject-desc-input-" + nodeID,
							AutoFocus:   true,
							Placeholder: tr.T("canvas.subjectDescPlaceholder"),
							Value:       descDraft.Get,
							OnChange:    descDraft.Set,
							OnSubmit:    func(string) { commitDesc() },
							OnBlur:      commitDesc,
							Style: nsgocore.Style{
								Width:        nsgocore.Pct(100),
								Height:       nsgocore.Pt(26),
								Padding:      nsgocore.Symmetric(2, 6),
								CornerRadius: 6,
								BorderWidth:  1,
							},
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{
									FontSize:         12,
									Color:            colors.Text(),
									PlaceholderColor: colors.Faint(),
									Background:       colors.Inset(),
									BorderColor:      colors.Accent(),
								}
							},
						}
					},
					Else: func(*nsgocore.Scope) nsgocore.Node {
						desc := strings.TrimSpace(nd.Text)
						return nsgocore.View{
							TestID: "canvas-subject-desc-btn-" + nodeID,
							Role:   nsgocore.RoleButton,
							OnPress: func(nsgocore.PressEvent) {
								descDraft.Set(nd.Text)
								hud.EditingSubjectDescID.Set(nodeID)
							},
							Style: nsgocore.Style{
								Padding:      nsgocore.Symmetric(2, 4),
								CornerRadius: 5,
							},
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{Hover: &nsgocore.Style{Background: colors.Hover()}}
							},
							Children: []nsgocore.Node{
								nsgocore.Text{
									Content: func() string {
										if desc == "" {
											return tr.T("canvas.subjectDescPlaceholder")
										}
										return desc
									}(),
									MaxLines: 2,
									StyleFunc: func() nsgocore.Style {
										z := zoomTracked()
										col := colors.Muted()
										if desc == "" {
											col = colors.Faint()
										}
										return nsgocore.Style{
											FontSize: nsgocore.Points(max(9.0, 12.0*min(1.0, z))),
											Color:    col,
										}
									},
								},
							},
						}
					},
				},
				bodyNode,
			},
		}
	}
	if key.kind == core.CanvasNodeKindText {
		nodeID := key.id
		label := key.label
		if label == "" {
			label = tr.T("canvas.textNodeTitle")
		}
		zoomTracked := func() float64 {
			_ = hud.OverlayTransformRev.Get()
			return clampZoom(engine.Camera().Zoom)
		}
		showSkeleton := nsgocore.NewMemo(cx, func() bool {
			if hud.EditingTextNodeID.Get() == nodeID {
				return false
			}
			return textNodeUsesSkeleton(zoomTracked())
		})
		skeletonBar := func(widthPct float32) nsgocore.Node {
			return nsgocore.View{
				PointerEvents: nsgocore.PointerEventsNone,
				Style: nsgocore.Style{
					Width:        nsgocore.Pct(widthPct),
					CornerRadius: 999,
					Opacity:      nsgocore.Alpha(0.55),
				},
				StyleFunc: func() nsgocore.Style {
					z := zoomTracked()
					return nsgocore.Style{
						Height:     nsgocore.Pt(nsgocore.Points(max(2.0, 8.0*z))),
						Background: colors.Faint(),
					}
				},
			}
		}
		return nsgocore.Show{
			When: showSkeleton.Get,
			Then: func(*nsgocore.Scope) nsgocore.Node {
				return nsgocore.View{
					TestID:        "canvas-text-skeleton-" + nodeID,
					PointerEvents: nsgocore.PointerEventsNone,
					Style: nsgocore.Style{
						Width:     nsgocore.Pct(100),
						Height:    nsgocore.Pct(100),
						Direction: nsgocore.Column,
						Overflow:  nsgocore.Hidden,
					},
					StyleFunc: func() nsgocore.Style {
						z := zoomTracked()
						return nsgocore.Style{
							Padding:    nsgocore.All(nsgocore.Points(max(4.0, 22.0*z))),
							Gap:        nsgocore.Points(max(3.0, 14.0*z)),
							Background: colors.Surface(),
						}
					},
					Children: []nsgocore.Node{
						skeletonBar(80),
						skeletonBar(54),
					},
				}
			},
			Else: func(*nsgocore.Scope) nsgocore.Node {
				return nsgocore.View{
					PointerEvents: nsgocore.PointerEventsBoxNone,
					Style: nsgocore.Style{
						Width:     nsgocore.Pct(100),
						Height:    nsgocore.Pct(100),
						Direction: nsgocore.Column,
						Overflow:  nsgocore.Hidden,
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{Background: colors.Surface()}
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							PointerEvents: nsgocore.PointerEventsNone,
							Style: nsgocore.Style{
								Direction:  nsgocore.Row,
								AlignItems: nsgocore.AlignCenter,
								Overflow:   nsgocore.Hidden,
							},
							StyleFunc: func() nsgocore.Style {
								z := zoomTracked()
								return nsgocore.Style{
									Gap:     nsgocore.Points(max(3.0, 6.0*z)),
									Padding: nsgocore.Symmetric(nsgocore.Points(max(3.0, 7.0*z)), nsgocore.Points(max(4.0, 10.0*z))),
								}
							},
							Children: []nsgocore.Node{
								icons.Node(icons.FileText, 12, colors.Muted),
								nsgocore.Text{
									Content:  label,
									MaxLines: 1,
									Style:    nsgocore.Style{FontWeight: ui.Medium},
									StyleFunc: func() nsgocore.Style {
										z := zoomTracked()
										return nsgocore.Style{
											FontSize: nsgocore.Points(max(7.0, 11.5*z)),
											Color:    colors.Muted(),
										}
									},
								},
							},
						},
						nsgocore.View{
							PointerEvents: nsgocore.PointerEventsNone,
							Style:         nsgocore.Style{Height: nsgocore.Pt(1), Width: nsgocore.Pct(100)},
							StyleFunc:     ui.Filled(colors.Border),
						},
						nsgocore.Show{
							When: func() bool {
								return hud.EditingTextNodeID.Get() == nodeID
							},
							Then: func(*nsgocore.Scope) nsgocore.Node {
								return nsgocore.View{
									Style: nsgocore.Style{
										FlexGrow:  1,
										MinHeight: nsgocore.Pt(0),
									},
									StyleFunc: func() nsgocore.Style {
										z := zoomTracked()
										return nsgocore.Style{
											Padding: nsgocore.All(nsgocore.Points(max(4.0, 8.0*z))),
										}
									},
									OnPinch: func() func(nsgocore.GestureEvent) {
										if !useCanvasPinch(ws) {
											return nil
										}
										return func(ev nsgocore.GestureEvent) {
											n, ok := engine.NodeByID(nodeID)
											if !ok {
												return
											}
											sx, sy := engine.WorldToScreen(n.X, n.Y)
											ev.Position.X = nsgocore.Points(sx) + ev.Position.X
											ev.Position.Y = nsgocore.Points(sy) + ev.Position.Y
											engine.HandlePinch(ev)
										}
									}(),
									OnWheel: func(ev nsgocore.WheelEvent) {
										n, ok := engine.NodeByID(nodeID)
										if !ok {
											return
										}
										sx, sy := engine.WorldToScreen(n.X, n.Y)
										ev.Position.X = nsgocore.Points(sx) + ev.Position.X
										ev.Position.Y = nsgocore.Points(sy) + ev.Position.Y
										engine.HandleWheel(ev)
									},
									Children: []nsgocore.Node{
										nsgocore.Input{
											TestID:      "canvas-text-input-" + nodeID,
											Multiline:   true,
											AutoFocus:   true,
											Placeholder: tr.T("canvas.textNodePlaceholder"),
											Value: func() string {
												return item().Text
											},
											OnChange: func(v string) {
												engine.UpdateNodeText(nodeID, v)
											},
											OnBlur: func() {
												if hud.EditingTextNodeID.GetUntracked() == nodeID {
													hud.EditingTextNodeID.Set("")
												}
											},
											Style: nsgocore.Style{
												Width:      nsgocore.Pct(100),
												Height:     nsgocore.Pct(100),
												Background: nsgocore.Transparent,
											},
											StyleFunc: func() nsgocore.Style {
												z := zoomTracked()
												return nsgocore.Style{
													FontSize:         nsgocore.Points(max(8.0, 12.5*z)),
													Color:            colors.Text(),
													PlaceholderColor: colors.Faint(),
												}
											},
										},
									},
								}
							},
							Else: func(*nsgocore.Scope) nsgocore.Node {
								return nsgocore.View{
									TestID:        "canvas-text-preview-" + nodeID,
									PointerEvents: nsgocore.PointerEventsNone,
									Style: nsgocore.Style{
										FlexGrow:  1,
										MinHeight: nsgocore.Pt(0),
										Overflow:  nsgocore.Hidden,
									},
									StyleFunc: func() nsgocore.Style {
										z := zoomTracked()
										return nsgocore.Style{
											Padding: nsgocore.All(nsgocore.Points(max(4.0, 10.0*z))),
										}
									},
									Children: []nsgocore.Node{
										nsgocore.Text{
											ContentFunc: func() string {
												t := item().Text
												if strings.TrimSpace(t) == "" {
													return tr.T("canvas.textNodePlaceholder")
												}
												return t
											},
											StyleFunc: func() nsgocore.Style {
												z := zoomTracked()
												col := colors.Text()
												if strings.TrimSpace(item().Text) == "" {
													col = colors.Faint()
												}
												return nsgocore.Style{
													FontSize: nsgocore.Points(max(8.0, 12.5*z)),
													Color:    col,
												}
											},
										},
									},
								}
							},
						},
					},
				}
			},
		}
	}
	if key.status == core.CanvasNodeStatusGenerating {
		return renderCanvasGeneratingNode(cx, ws, colors, key)
	}
	if key.status == core.CanvasNodeStatusError {
		nodeID := key.id
		return nsgocore.View{
			PointerEvents: nsgocore.PointerEventsBoxNone,
			Style: ui.FillRest.Merge(nsgocore.Style{
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				Padding:        nsgocore.All(12),
				Gap:            8,
			}),
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{Background: colors.Surface()}
			},
			Children: []nsgocore.Node{
				icons.Node(icons.Info, 22, colors.Danger),
				nsgocore.Text{
					Content:   key.errMsg,
					MaxLines:  3,
					Style:     nsgocore.Style{FontSize: 10.5, TextAlign: nsgocore.TextAlignCenter},
					StyleFunc: ui.Colored(colors.Danger),
				},
				nsgocore.View{
					Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 6},
					Children: []nsgocore.Node{
						appui.SmallButton(ui.ButtonPrimary, "canvas-ai-retry-"+nodeID, tr.T("canvas.aiRetry"), icons.RefreshCw, func() {
							engine.TriggerAIGenerate(tr, nodeID)
						}),
						appui.SmallButton(ui.ButtonOutline, "canvas-ai-dismiss-"+nodeID, tr.T("canvas.aiDismiss"), icons.X, func() {
							engine.RemoveNodes([]string{nodeID})
						}),
					},
				},
			},
		}
	}
	if key.mediaType == "video" || key.mediaType == "audio" {
		badgeIcon := icons.Film
		badgeText := tr.T("canvas.mediaVideo")
		if key.mediaType == "audio" {
			badgeIcon = icons.Music
			badgeText = tr.T("canvas.mediaAudio")
		}
		children := []nsgocore.Node{
			nsgocore.View{
				PointerEvents: nsgocore.PointerEventsNone,
				Style: nsgocore.Style{
					Position:     nsgocore.Absolute,
					Top:          nsgocore.Pt(8),
					Left:         nsgocore.Pt(8),
					Direction:    nsgocore.Row,
					AlignItems:   nsgocore.AlignCenter,
					Gap:          4,
					Padding:      nsgocore.Symmetric(3, 7),
					CornerRadius: 999,
					Background:   ui.Black(0.65),
				},
				Children: []nsgocore.Node{
					icons.Static(badgeIcon(), 11, nsgocore.Color(0xFFFFFFFF)),
					nsgocore.Text{
						Content: badgeText,
						Style:   nsgocore.Style{FontSize: 9.5, FontWeight: ui.Semibold, Color: nsgocore.Color(0xFFFFFFFF)},
					},
				},
			},
		}
		if key.mediaType == "audio" && key.label != "" {
			children = append(children, nsgocore.View{
				PointerEvents: nsgocore.PointerEventsNone,
				Style: ui.FillRest.Merge(nsgocore.Style{
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
					Padding:        nsgocore.All(12),
					Gap:            6,
				}),
				Children: []nsgocore.Node{
					icons.Node(icons.Music, 28, colors.Accent),
					nsgocore.Text{
						Content:   key.label,
						MaxLines:  2,
						Style:     nsgocore.Style{FontSize: 11, FontWeight: ui.Medium, TextAlign: nsgocore.TextAlignCenter},
						StyleFunc: ui.Colored(colors.Text),
					},
				},
			})
		}
		return nsgocore.View{
			PointerEvents: nsgocore.PointerEventsNone,
			Style:         ui.FillRest,
			Children:      children,
		}
	}
	return nil
}

func renderCanvasRenderLayer(cx *nsgocore.Scope, ws *Workspace, engine *CanvasEngine, renderer *CanvasRenderer, tr *i18n.Bundle, nodeContextMenu func(core.CanvasNode) []desktop.MenuItem) nsgocore.Node {
	hud := engine.HUD()
	gpuLayer := gpu.View(cx, gpu.ViewProps{
		TestID:         "canvas-gpu-surface",
		FramesInFlight: 2,
		Style: nsgocore.Style{
			Position:      nsgocore.Absolute,
			Left:          nsgocore.Pt(0),
			Top:           nsgocore.Pt(0),
			Right:         nsgocore.Pt(0),
			Bottom:        nsgocore.Pt(0),
			PointerEvents: nsgocore.PointerEventsNone,
		},
		OnReady:      renderer.OnReady,
		OnResize:     renderer.OnResize,
		OnDeviceLost: renderer.OnDeviceLost,
		OnFrame:      renderer.OnFrame,
	})

	var pinchHandler func(nsgocore.GestureEvent)
	if useCanvasPinch(ws) {
		pinchHandler = engine.HandlePinch
	}
	return nsgocore.View{
		TestID: "canvas-surface",
		Ref:    engine.ref,
		Focusable: func() bool {
			return true
		},
		Style: nsgocore.Style{
			Position: nsgocore.Absolute,
			Left:     nsgocore.Pt(0),
			Top:      nsgocore.Pt(0),
			Right:    nsgocore.Pt(0),
			Bottom:   nsgocore.Pt(0),
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{Cursor: hud.Cursor.Get()}
		},
		OnWheel:      engine.HandleWheel,
		OnPinch:      pinchHandler,
		OnMouseDown:  engine.HandleMouseDown,
		OnMouseMove:  engine.HandleMouseMove,
		OnMouseUp:    engine.HandleMouseUp,
		OnMouseLeave: engine.HandleMouseLeave,
		OnBlur:       engine.HandleBlur,
		OnKeyDown:    engine.HandleKeyDown,
		OnKeyUp:      engine.HandleKeyUp,
		OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
			wx, wy := engine.ScreenToWorld(float64(ev.Position.X), float64(ev.Position.Y))
			if hitNode, ok := engine.hitTestNode(wx, wy); ok {
				if !slices.Contains(engine.selectedIDs, hitNode.ID) {
					engine.setSelectedIDs([]string{hitNode.ID})
				}
				engine.setSelectedEdgeID("")
				ws.PopupMenu(nodeContextMenu(hitNode), ev.PagePosition)
				return
			}
			if edge, ok := engine.hitTestEdge(float64(ev.Position.X), float64(ev.Position.Y)); ok {
				engine.setSelectedIDs(nil)
				engine.setSelectedEdgeID(edge.ID)
				ws.PopupMenu([]desktop.MenuItem{
					{
						Label: tr.T("canvas.removeLink"),
						OnSelect: func() {
							engine.RemoveEdge(edge.ID)
						},
					},
				}, ev.PagePosition)
			}
		},
		Children: []nsgocore.Node{
			gpuLayer,
		},
	}
}

func renderCanvasWorldOverlayLayer(cx *nsgocore.Scope, engine *CanvasEngine, picker *canvasPickerState, ws *Workspace, tr *i18n.Bundle, colors ui.Colors) nsgocore.Node {
	hud := engine.HUD()
	return nsgocore.View{
		TestID:        "canvas-world-overlay-layer",
		PointerEvents: nsgocore.PointerEventsBoxNone,
		Style: nsgocore.Style{
			Position: nsgocore.Absolute,
			Left:     nsgocore.Pt(0),
			Top:      nsgocore.Pt(0),
			Right:    nsgocore.Pt(0),
			Bottom:   nsgocore.Pt(0),
			ZIndex:   10,
		},
		Children: []nsgocore.Node{
			nsgocore.Each(
				hud.LabelNodes.Get,
				func(n core.CanvasNode) string { return "lbl:" + n.ID },
				func(cx *nsgocore.Scope, item func() core.CanvasNode, _ func() int) nsgocore.Node {
					initial := item()
					nodeID := initial.ID
					draft := nsgocore.NewSignal(cx, "")
					commit := func() {
						if hud.EditingLabelNodeID.GetUntracked() == nodeID {
							engine.SetNodeLabel(nodeID, draft.GetUntracked())
							hud.EditingLabelNodeID.Set("")
						}
					}
					return nsgocore.View{
						TestID: "canvas-node-label-" + nodeID,
						Style: nsgocore.Style{
							Position:   nsgocore.Absolute,
							Direction:  nsgocore.Row,
							AlignItems: nsgocore.AlignCenter,
							Gap:        5,
							Height:     nsgocore.Pt(22),
						},
						StyleFunc: func() nsgocore.Style {
							_ = hud.LabelTransformRev.Get()
							n, ok := engine.NodeByID(nodeID)
							if !ok {
								n = item()
							}
							cam := engine.Camera()
							zoom := clampZoom(cam.Zoom)
							if zoom < 0.35 {
								return nsgocore.Style{Display: nsgocore.DisplayNone}
							}
							sx := nsgocore.Points((n.X - cam.X) * zoom)
							sy := nsgocore.Points((n.Y-cam.Y)*zoom - 26)
							sw := nsgocore.Points(max(120.0, n.W*zoom))
							return nsgocore.Style{
								Left:     nsgocore.Pt(sx),
								Top:      nsgocore.Pt(sy),
								MaxWidth: nsgocore.Pt(sw),
							}
						},
						Children: []nsgocore.Node{
							nsgocore.Show{
								When: func() bool {
									cur := item()
									if cur.Kind == core.CanvasNodeKindSubject || cur.Status == core.CanvasNodeStatusGenerating {
										return false
									}
									return hud.EditingLabelNodeID.Get() == nodeID
								},
								Then: func(*nsgocore.Scope) nsgocore.Node {
									return nsgocore.Input{
										TestID:    "canvas-node-label-input-" + nodeID,
										AutoFocus: true,
										Value:     draft.Get,
										OnChange:  draft.Set,
										OnSubmit:  func(string) { commit() },
										OnBlur:    commit,
										Style: nsgocore.Style{
											Width:        nsgocore.Pt(160),
											Height:       nsgocore.Pt(22),
											Padding:      nsgocore.Symmetric(1, 6),
											CornerRadius: 5,
											BorderWidth:  1,
										},
										StyleFunc: func() nsgocore.Style {
											return nsgocore.Style{
												FontSize:    11.5,
												Color:       colors.Text(),
												Background:  colors.Surface(),
												BorderColor: colors.Accent(),
											}
										},
									}
								},
								Else: func(*nsgocore.Scope) nsgocore.Node {
									return nsgocore.View{
										TestID: "canvas-node-label-btn-" + nodeID,
										Role:   nsgocore.RoleButton,
										OnPress: func(nsgocore.PressEvent) {
											n, ok := engine.NodeByID(nodeID)
											if !ok {
												n = item()
											}
											if n.Status == core.CanvasNodeStatusGenerating {
												return
											}
											draft.Set(engine.NodeDisplayName(n))
											hud.EditingLabelNodeID.Set(nodeID)
										},
										Style: nsgocore.Style{
											Direction:    nsgocore.Row,
											AlignItems:   nsgocore.AlignCenter,
											Gap:          5,
											Padding:      nsgocore.Symmetric(1, 4),
											CornerRadius: 5,
											Overflow:     nsgocore.Hidden,
										},
										StyleFunc: func() nsgocore.Style {
											return nsgocore.Style{Hover: &nsgocore.Style{Background: colors.Hover()}}
										},
										Children: []nsgocore.Node{
											nsgocore.Show{
												When: func() bool { return item().Status == core.CanvasNodeStatusGenerating },
												Then: func(*nsgocore.Scope) nsgocore.Node {
													return icons.Node(icons.Sparkles, 12, colors.Accent)
												},
												Else: func(*nsgocore.Scope) nsgocore.Node {
													cur := item()
													ic := icons.Image
													switch cur.Kind {
													case core.CanvasNodeKindSubject:
														ic = icons.Tag
													case core.CanvasNodeKindBoard:
														ic = icons.Brush
													default:
														if cur.MediaType == "video" {
															ic = icons.Film
														} else if cur.MediaType == "audio" {
															ic = icons.Music
														}
													}
													return icons.Node(ic, 12, colors.Muted)
												},
											},
											nsgocore.Text{
												ContentFunc: func() string {
													cur := item()
													if cur.Status == core.CanvasNodeStatusGenerating {
														return formatGeneratingNodeTitle(tr, cur)
													}
													return engine.NodeDisplayName(cur)
												},
												MaxLines:  1,
												Style:     nsgocore.Style{FontSize: 12, FontWeight: ui.Medium},
												StyleFunc: ui.Colored(colors.Muted),
											},
										},
									}
								},
							},
						},
					}
				},
			),
			nsgocore.Each(
				hud.OverlayNodes.Get,
				func(n core.CanvasNode) string { return n.ID },
				func(cx *nsgocore.Scope, item func() core.CanvasNode, _ func() int) nsgocore.Node {
					initial := item()
					nodeID := initial.ID
					isMediaBadgeOnly := initial.Kind != core.CanvasNodeKindText &&
						initial.Kind != core.CanvasNodeKindSubject &&
						initial.Status != core.CanvasNodeStatusGenerating &&
						initial.Status != core.CanvasNodeStatusError

					contentKey := nsgocore.NewMemo(cx, func() canvasNodeContentKey {
						n := item()
						return canvasNodeContentKey{
							id:           n.ID,
							kind:         n.Kind,
							mediaType:    n.MediaType,
							label:        n.Label,
							text:         n.Text,
							subjectCount: len(n.SubjectItemIDs),
							subjectKey:   strings.Join(n.SubjectItemIDs, ","),
							status:       n.Status,
							errMsg:       n.Error,
							prompt:       n.Prompt,
							refItemID:    resolveFirstGeneratingRefItemID(engine, n),
							nodeW:        n.W,
							nodeH:        n.H,
						}
					})

					contentNode := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
						return renderCanvasOverlayNodeInner(cx, engine, picker, ws, tr, colors, contentKey.Get(), item)
					})

					return nsgocore.View{
						TestID:        "canvas-node-" + nodeID,
						PointerEvents: nsgocore.PointerEventsBoxNone,
						Style: nsgocore.Style{
							Position:     nsgocore.Absolute,
							CornerRadius: 8,
						},
						StyleFunc: func() nsgocore.Style {
							_ = hud.OverlayTransformRev.Get()
							n, ok := engine.NodeByID(nodeID)
							if !ok {
								n = item()
							}
							cam := engine.Camera()
							zoom := clampZoom(cam.Zoom)
							sx := nsgocore.Points((n.X - cam.X) * zoom)
							sy := nsgocore.Points((n.Y - cam.Y) * zoom)
							sw := nsgocore.Points(max(12.0, n.W*zoom))
							sh := nsgocore.Points(max(12.0, n.H*zoom))
							st := nsgocore.Style{
								Left:   nsgocore.Pt(sx),
								Top:    nsgocore.Pt(sy),
								Width:  nsgocore.Pt(sw),
								Height: nsgocore.Pt(sh),
							}
							if !isMediaBadgeOnly {
								isSel := slices.Contains(hud.SelectedIDs.Get(), nodeID)
								if isSel {
									st.BorderWidth = 2
									st.BorderColor = colors.Accent()
								} else {
									st.BorderWidth = 1
									st.BorderColor = colors.Border()
								}
							}
							return st
						},
						Children: []nsgocore.Node{
							nsgocore.View{
								PointerEvents: nsgocore.PointerEventsBoxNone,
								Style: nsgocore.Style{
									Width:        nsgocore.Pct(100),
									Height:       nsgocore.Pct(100),
									CornerRadius: 8,
									Overflow:     nsgocore.Hidden,
								},
								Children: []nsgocore.Node{contentNode},
							},
						},
					}
				},
			),
		},
	}
}

func renderCanvasView(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	engine := NewCanvasEngine(cx, ws)
	hud := engine.HUD()
	ws.setActiveCanvasEngine(engine)
	cx.Cleanup(func() {
		if ws.activeCanvasEngine == engine {
			ws.setActiveCanvasEngine(nil)
			ws.setCanvasDrawNodeID("")
		}
		engine.Dispose()
	})
	picker := newCanvasPickerState(cx)

	deleteSelected := func() {
		if len(engine.selectedIDs) > 0 {
			engine.RemoveNodes(engine.selectedIDs)
			return
		}
		if engine.selectedEdge != "" {
			engine.RemoveEdge(engine.selectedEdge)
		}
	}
	ws.BindShortcutContext(cx, core.ShortcutContextCanvas, map[string]func(){
		core.ShortcutCanvasToolSelect: func() { engine.SetTool(canvasToolSelect) },
		core.ShortcutCanvasToolPan:    func() { engine.SetTool(canvasToolPan) },
		core.ShortcutCanvasToolBrush:  func() { engine.SetTool(canvasToolBrush) },
		core.ShortcutCanvasToolEraser: func() { engine.SetTool(canvasToolEraser) },
		core.ShortcutCanvasUndo:       engine.Undo,
		core.ShortcutCanvasRedo:       engine.Redo,
		core.ShortcutCanvasGroup: func() {
			if len(engine.selectedIDs) >= 2 {
				engine.GroupSelected("")
			}
		},
		core.ShortcutCanvasUngroup: func() {
			if engine.SelectionHasGroup() {
				engine.UngroupSelected()
			}
		},
		core.ShortcutCanvasDelete:          deleteSelected,
		core.ShortcutCanvasDeleteBackspace: deleteSelected,
		core.ShortcutCanvasDismiss:         func() { engine.HandleEscape() },
		core.ShortcutZoomIn: func() {
			engine.ZoomAround(engine.viewportW*0.5, engine.viewportH*0.5, 1.18, true)
		},
		core.ShortcutZoomOut: func() {
			engine.ZoomAround(engine.viewportW*0.5, engine.viewportH*0.5, 0.85, true)
		},
		core.ShortcutZoomReset: func() {
			curZoom := clampZoom(engine.Camera().Zoom)
			engine.ZoomAround(engine.viewportW*0.5, engine.viewportH*0.5, 1.0/curZoom, true)
		},
	})

	return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
		colors := ui.ColorsOf(cx)
		activeID := ws.canvasID.Get()
		if activeID == "" {
			return nsgocore.View{
				TestID: "canvas-empty-selection",
				Style: ui.FillRest.Merge(nsgocore.Style{
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
					Padding:        nsgocore.All(32),
					Gap:            12,
				}),
				StyleFunc: ui.Filled(colors.Background),
				Children: []nsgocore.Node{
					icons.Node(icons.Infinity, 44, colors.Faint),
					ui.Text(tr.T("canvas.selectCanvasTitle"), 16, ui.Semibold, colors.Text),
					nsgocore.Text{
						Content:   tr.T("canvas.selectCanvasHint"),
						Style:     nsgocore.Style{FontSize: 12.5, MaxWidth: nsgocore.Pt(420), TextAlign: nsgocore.TextAlignCenter},
						StyleFunc: ui.Colored(colors.Muted),
					},
					nsgocore.View{
						Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 8, Margin: nsgocore.Edges{Top: 6}},
						Children: []nsgocore.Node{
							appui.PrimaryButton("canvas-empty-create", tr.T("canvas.newCanvas"), icons.Plus, func() {
								ws.createCanvasItemIDs.Set(nil)
								ws.canvasNameDraft.Set("")
								ws.createCanvasOpen.Set(true)
							}),
						},
					},
				},
			}
		}

		canvasDropOver := nsgocore.NewSignal(cx, false)
		handleCanvasItemDrop := func(ev nsgocore.ValueDropEvent) {
			canvasDropOver.Set(false)
			ids := appui.DecodeItemDragEvent(ev)
			if len(ids) == 0 {
				return
			}
			engine.finishInteraction()
			wx, wy := engine.ScreenToWorld(float64(ev.Position.X), float64(ev.Position.Y))
			ws.AddItemsToCanvasAt(activeID, ids, wx, wy)
		}
		handleCanvasFileDrop := func(uris []string) {
			canvasDropOver.Set(false)
			if len(uris) == 0 {
				return
			}
			engine.finishInteraction()
			ws.HandleDrop(uris, nil, ws.CurrentDropDestination(), func(res core.CommitIngestResult) {
				ids := make([]string, 0, len(res.ImportedItems))
				for _, it := range res.ImportedItems {
					if it.ID != "" {
						ids = append(ids, it.ID)
					}
				}
				if len(ids) > 0 {
					wx, wy := engine.ScreenToWorld(engine.viewportW*0.5, engine.viewportH*0.5)
					ws.AddItemsToCanvasAt(activeID, ids, wx, wy)
				}
			})
		}

		nodeContextMenu := func(n core.CanvasNode) []desktop.MenuItem {
			items := []desktop.MenuItem{}
			if engine.CanDrawEditNode(n.ID) {
				items = append(items, desktop.MenuItem{
					Label: tr.T("canvas.editDraw"),
					OnSelect: func() {
						engine.OpenDrawEditor(n.ID)
					},
				})
			}
			if n.ItemID != "" {
				items = append(items, desktop.MenuItem{
					Label: tr.T("contextMenu.fullPreview"),
					OnSelect: func() {
						if it, ok := ws.CanvasItemByID(n.ItemID); ok {
							ws.activeItem.Set(&it)
							ws.OpenPreview(n.ItemID)
						}
					},
				})
				items = append(items, desktop.MenuItem{
					Label: tr.T("canvas.useAsAIRef"),
					OnSelect: func() {
						if !slices.Contains(engine.selectedIDs, n.ID) {
							engine.setSelectedIDs([]string{n.ID})
						}
						engine.AddSelectedAsAIRefs()
					},
				})
				items = append(items, desktop.MenuItem{Separator: true})
			}
			if len(engine.selectedIDs) >= 2 {
				items = append(items,
					desktop.MenuItem{
						Label: tr.T("canvas.groupNodes"),
						OnSelect: func() {
							engine.GroupSelected(tr.T("canvas.groupDefaultName"))
						},
					},
					desktop.MenuItem{
						Label: tr.T("canvas.stackNodes"),
						OnSelect: func() {
							engine.StackSelected()
						},
					},
				)
			}
			if engine.SelectionHasGroup() {
				items = append(items, desktop.MenuItem{
					Label: tr.T("canvas.ungroupNodes"),
					OnSelect: func() {
						engine.UngroupSelected()
					},
				})
			}
			items = append(items,
				desktop.MenuItem{
					Label: tr.T("canvas.addNextTextNode"),
					OnSelect: func() {
						engine.AddTextNode(tr.T("canvas.textNodeTitle"), "", n.ID)
					},
				},
				desktop.MenuItem{
					Label: tr.T("canvas.addNextBoardNode"),
					OnSelect: func() {
						engine.AddBoardNode(tr.T("canvas.boardNodeTitle"), n.ID)
					},
				},
				desktop.MenuItem{
					Label: tr.T("canvas.bringToFront"),
					OnSelect: func() {
						engine.ReorderNode(n.ID, true)
					},
				},
				desktop.MenuItem{
					Label: tr.T("canvas.sendToBack"),
					OnSelect: func() {
						engine.ReorderNode(n.ID, false)
					},
				},
			)
			if engine.NodeHasEdges(n.ID) {
				items = append(items, desktop.MenuItem{
					Label: tr.T("canvas.clearNodeLinks"),
					OnSelect: func() {
						engine.ClearNodeEdges(n.ID)
					},
				})
			}
			if engine.StrokeCountForNode(n.ID) > 0 {
				items = append(items, desktop.MenuItem{
					Label: tr.T("canvas.clearImageStrokes"),
					OnSelect: func() {
						engine.ClearNodeStrokes(n.ID)
					},
				})
			}
			items = append(items,
				desktop.MenuItem{Separator: true},
				desktop.MenuItem{
					Label: tr.T("canvas.removeFromCanvas"),
					OnSelect: func() {
						engine.RemoveNodes([]string{n.ID})
					},
				},
			)
			return items
		}

		renderer := NewCanvasRenderer(cx, ws, engine, colors)
		cx.Cleanup(renderer.Dispose)
		cx.Effect(func() {
			_ = cx.Dark()
			renderer.MarkDirty()
		})

		renderLayer := renderCanvasRenderLayer(cx, ws, engine, renderer, tr, nodeContextMenu)
		worldOverlayLayer := renderCanvasWorldOverlayLayer(cx, engine, picker, ws, tr, colors)

		emptyHint := nsgocore.Show{
			When: hud.Empty.Get,
			Then: func(*nsgocore.Scope) nsgocore.Node {
				return nsgocore.View{
					PointerEvents: nsgocore.PointerEventsBoxNone,
					Style: nsgocore.Style{
						Position:       nsgocore.Absolute,
						Left:           nsgocore.Pt(0),
						Top:            nsgocore.Pt(0),
						Right:          nsgocore.Pt(0),
						Bottom:         nsgocore.Pt(80),
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
						Gap:            8,
						Padding:        nsgocore.All(24),
					},
					Children: []nsgocore.Node{
						icons.Node(icons.Infinity, 34, colors.Faint),
						ui.Text(tr.T("canvas.emptyTitle"), 14.5, ui.Semibold, colors.Muted),
						nsgocore.Text{
							Content:   tr.T("canvas.emptyHint"),
							Style:     nsgocore.Style{FontSize: 12, MaxWidth: nsgocore.Pt(380), TextAlign: nsgocore.TextAlignCenter},
							StyleFunc: ui.Colored(colors.Faint),
						},
						nsgocore.View{
							Style: nsgocore.Style{Margin: nsgocore.Edges{Top: 6}},
							Children: []nsgocore.Node{
								appui.PrimaryButton("canvas-empty-add-assets", tr.T("canvas.pickerOpen"), icons.ImagePlus, func() {
									picker.show(ws)
								}),
							},
						},
					},
				}
			},
		}

		toolBtn := func(testID, label string, icon func() *icons.Icon, active func() bool, onPress func()) nsgocore.Node {
			return nsgocore.View{
				TestID: testID,
				Label:  label,
				Role:   nsgocore.RoleButton,
				OnPress: func(nsgocore.PressEvent) {
					onPress()
				},
				Style: nsgocore.Style{
					Width:          nsgocore.Pt(30),
					Height:         nsgocore.Pt(30),
					CornerRadius:   7,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
				},
				StyleFunc: func() nsgocore.Style {
					if active != nil && active() {
						return nsgocore.Style{Background: colors.Accent().Faded(0.18)}
					}
					return nsgocore.Style{
						Background: nsgocore.Transparent,
						Hover:      &nsgocore.Style{Background: colors.Hover()},
					}
				},
				Children: []nsgocore.Node{
					icons.Node(icon, 15, func() nsgocore.Color {
						if active != nil && active() {
							return colors.Accent()
						}
						return colors.Text()
					}),
				},
			}
		}

		arrangeTr, arrangeOrigin, arrangeStart, arrangeEnd := overlayPopupMotion(cx, host, ws, nsgocore.PlaceTop, nsgocore.AlignCenter)
		arrangeMenuRow := func(testID, label string, onPress func()) nsgocore.Node {
			return nsgocore.View{
				TestID: testID,
				Label:  label,
				Role:   nsgocore.RoleButton,
				OnPress: func(nsgocore.PressEvent) {
					hud.ArrangeOpen.Set(false)
					onPress()
				},
				Style: nsgocore.Style{
					Height:         nsgocore.Pt(28),
					Padding:        nsgocore.Symmetric(0, 10),
					CornerRadius:   6,
					JustifyContent: nsgocore.JustifyCenter,
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{
						Background: nsgocore.Transparent,
						Hover:      &nsgocore.Style{Background: colors.Hover()},
					}
				},
				Children: []nsgocore.Node{ui.Text(label, 12, ui.Regular, colors.Text)},
			}
		}

		arrangePopover := base.Popover{
			TestID:       "canvas-arrange-popover",
			Open:         hud.ArrangeOpen.Get,
			Placement:    nsgocore.PlaceTop,
			Align:        nsgocore.AlignCenter,
			Offset:       8,
			Margin:       8,
			OnOpenChange: func(v bool, _ base.Reason) { hud.ArrangeOpen.Set(v) },
			Style:        nsgocore.Style{CornerRadius: 7},
			PopupStyle: nsgocore.Style{
				Width:           nsgocore.Pt(156),
				Padding:         nsgocore.All(6),
				CornerRadius:    10,
				BorderWidth:     1,
				Gap:             2,
				TransformOrigin: arrangeOrigin,
				Transition:      arrangeTr,
			},
			PopupStyleFunc: func() nsgocore.Style {
				t, o, _, _ := overlayPopupMotion(cx, host, ws, nsgocore.PlaceTop, nsgocore.AlignCenter)
				ps := overlayPopupStyle(cx, host, ws, 10)
				ps.TransformOrigin = o
				ps.Transition = t
				return ps
			},
			StartingStyle: arrangeStart,
			EndingStyle:   arrangeEnd,
			Trigger: nsgocore.View{
				TestID: "canvas-arrange-btn",
				Label:  tr.T("canvas.arrange"),
				Style: nsgocore.Style{
					Height:       nsgocore.Pt(30),
					Padding:      nsgocore.Symmetric(0, 9),
					CornerRadius: 7,
					Direction:    nsgocore.Row,
					AlignItems:   nsgocore.AlignCenter,
					Gap:          5,
				},
				StyleFunc: func() nsgocore.Style {
					if hud.ArrangeOpen.Get() {
						return nsgocore.Style{Background: colors.Pressed()}
					}
					return nsgocore.Style{
						Background: nsgocore.Transparent,
						Hover:      &nsgocore.Style{Background: colors.Hover()},
					}
				},
				Children: []nsgocore.Node{
					icons.Node(icons.LayoutGrid, 14, colors.Text),
					ui.Text(tr.T("canvas.arrange"), 12, ui.Medium, colors.Text),
				},
			},
			Children: []nsgocore.Node{
				arrangeMenuRow("canvas-arrange-rows", tr.T("canvas.arrangeRows"), func() { engine.Arrange("rows") }),
				arrangeMenuRow("canvas-arrange-columns", tr.T("canvas.arrangeColumns"), func() { engine.Arrange("columns") }),
				arrangeMenuRow("canvas-arrange-grid", tr.T("canvas.arrangeGrid"), func() { engine.Arrange("grid") }),
				arrangeMenuRow("canvas-arrange-spread", tr.T("canvas.arrangeSpread"), func() { engine.Arrange("spread") }),
				arrangeMenuRow("canvas-arrange-compact", tr.T("canvas.arrangeCompact"), func() { engine.Arrange("compact") }),
				appui.HairlineDivider(cx, nsgocore.Symmetric(3, 4)),
				arrangeMenuRow("canvas-arrange-fit", tr.T("canvas.fitView"), func() { engine.FitToView() }),
			},
		}

		brushSubbar := nsgocore.Show{
			When: func() bool {
				t := hud.Tool.Get()
				return t == canvasToolBrush || t == canvasToolEraser
			},
			Then: func(cx *nsgocore.Scope) nsgocore.Node {
				swatchNodes := make([]nsgocore.Node, 0, len(canvasBrushColors))
				for _, hex := range canvasBrushColors {
					colHex := hex
					swatchNodes = append(swatchNodes, nsgocore.View{
						TestID:  "canvas-color-" + strings.TrimPrefix(colHex, "#"),
						Role:    nsgocore.RoleButton,
						HitSlop: nsgocore.All(4),
						OnPress: func(nsgocore.PressEvent) { engine.SetBrushColor(colHex) },
						OnMouseDown: func(ev nsgocore.MouseButtonEvent) {
							if ev.Button == nsgocore.MouseButtonLeft {
								engine.SetBrushColor(colHex)
							}
						},
						Style: nsgocore.Style{
							Width:          nsgocore.Pt(24),
							Height:         nsgocore.Pt(24),
							CornerRadius:   12,
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifyCenter,
						},
						StyleFunc: func() nsgocore.Style {
							if hud.BrushColor.Get() == colHex {
								return nsgocore.Style{Background: colors.Accent().Faded(0.22)}
							}
							return nsgocore.Style{
								Background: nsgocore.Transparent,
								Hover:      &nsgocore.Style{Background: colors.Hover()},
							}
						},
						Children: []nsgocore.Node{
							nsgocore.View{
								PointerEvents: nsgocore.PointerEventsNone,
								Style: nsgocore.Style{
									Width:        nsgocore.Pt(16),
									Height:       nsgocore.Pt(16),
									CornerRadius: 8,
									Background:   parseCanvasColor(colHex, 1),
									BorderWidth:  1.5,
								},
								StyleFunc: func() nsgocore.Style {
									if hud.BrushColor.Get() == colHex {
										return nsgocore.Style{BorderColor: colors.Accent()}
									}
									return nsgocore.Style{BorderColor: colors.Border()}
								},
							},
						},
					})
				}

				widthNodes := make([]nsgocore.Node, 0, len(canvasBrushWidths))
				for _, bw := range canvasBrushWidths {
					wVal := bw
					dotSize := nsgocore.Points(max(4.0, min(14.0, wVal*0.6+2)))
					widthNodes = append(widthNodes, nsgocore.View{
						TestID:  fmt.Sprintf("canvas-width-%d", int(wVal)),
						Role:    nsgocore.RoleButton,
						HitSlop: nsgocore.All(3),
						OnPress: func(nsgocore.PressEvent) { engine.SetBrushWidth(wVal) },
						OnMouseDown: func(ev nsgocore.MouseButtonEvent) {
							if ev.Button == nsgocore.MouseButtonLeft {
								engine.SetBrushWidth(wVal)
							}
						},
						Style: nsgocore.Style{
							Width:          nsgocore.Pt(26),
							Height:         nsgocore.Pt(26),
							CornerRadius:   6,
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifyCenter,
						},
						StyleFunc: func() nsgocore.Style {
							if hud.BrushWidth.Get() == wVal {
								return nsgocore.Style{Background: colors.Pressed()}
							}
							return nsgocore.Style{
								Background: nsgocore.Transparent,
								Hover:      &nsgocore.Style{Background: colors.Hover()},
							}
						},
						Children: []nsgocore.Node{
							nsgocore.View{
								PointerEvents: nsgocore.PointerEventsNone,
								Style: nsgocore.Style{
									Width:        nsgocore.Pt(dotSize),
									Height:       nsgocore.Pt(dotSize),
									CornerRadius: dotSize * 0.5,
								},
								StyleFunc: ui.Filled(colors.Text),
							},
						},
					})
				}

				return nsgocore.View{
					TestID: "canvas-brush-subbar",
					Style: nsgocore.Style{
						Direction:    nsgocore.Row,
						AlignItems:   nsgocore.AlignCenter,
						Gap:          6,
						Padding:      nsgocore.Symmetric(5, 10),
						CornerRadius: 10,
						BorderWidth:  1,
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Border()}
					},
					Children: []nsgocore.Node{
						nsgocore.Show{
							When: func() bool { return hud.Tool.Get() == canvasToolBrush },
							Then: func(*nsgocore.Scope) nsgocore.Node {
								return nsgocore.View{
									Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 3},
									Children: append(swatchNodes, nsgocore.View{
										Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(16), Margin: nsgocore.Symmetric(0, 4)},
										StyleFunc: ui.Filled(colors.Border),
									}),
								}
							},
						},
						nsgocore.View{
							Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 2},
							Children: widthNodes,
						},
						nsgocore.View{
							Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(16), Margin: nsgocore.Symmetric(0, 4)},
							StyleFunc: ui.Filled(colors.Border),
						},
						appui.GhostIconButton("canvas-clear-strokes", icons.Trash, tr.T("canvas.clearStrokes"), 24, func() {
							engine.ClearAllStrokes()
						}),
					},
				}
			},
		}

		aiBar := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
			if !hud.AIBarOpen.Get() {
				return nil
			}
			_ = host.AISettingsRev()
			isVideoMode := hud.AIMediaKind.Get() == "video"

			var cfg core.AIImageSettings
			var availModels []string
			if ws != nil && ws.svc != nil {
				cfg = core.NormalizeAIImageSettings(ws.svc.GetAIImageSettings())
				if isVideoMode {
					availModels = cfg.AvailableVideoModels()
					curM := strings.TrimSpace(hud.AIVideoModel.GetUntracked())
					if (curM == "" || (len(availModels) > 0 && !slices.Contains(availModels, curM))) && cfg.VideoModel != "" {
						hud.AIVideoModel.Set(cfg.VideoModel)
					}
				} else {
					availModels = cfg.AvailableModels()
					curM := strings.TrimSpace(hud.AIModel.GetUntracked())
					if (curM == "" || (len(availModels) > 0 && !slices.Contains(availModels, curM))) && cfg.Model != "" {
						hud.AIModel.Set(cfg.Model)
					}
				}
			}
			modelOptions := make([]ui.Option[string], 0, len(availModels))
			for _, m := range availModels {
				modelOptions = append(modelOptions, ui.Option[string]{Value: m, Label: m})
			}

			makeChipBtn := func(testID, label string, active func() bool, onPress func()) nsgocore.Node {
				return nsgocore.View{
					TestID:  testID,
					Role:    nsgocore.RoleButton,
					OnPress: func(nsgocore.PressEvent) { onPress() },
					Style: nsgocore.Style{
						Height:         nsgocore.Pt(26),
						Padding:        nsgocore.Symmetric(0, 8),
						CornerRadius:   6,
						JustifyContent: nsgocore.JustifyCenter,
					},
					StyleFunc: func() nsgocore.Style {
						if active() {
							return nsgocore.Style{Background: colors.Accent().Faded(0.18)}
						}
						return nsgocore.Style{
							Background: nsgocore.Transparent,
							Hover:      &nsgocore.Style{Background: colors.Hover()},
						}
					},
					Children: []nsgocore.Node{
						nsgocore.Text{
							Content: label,
							Style:   nsgocore.Style{FontSize: 11.5, FontWeight: ui.Medium},
							StyleFunc: func() nsgocore.Style {
								if active() {
									return nsgocore.Style{Color: colors.Accent()}
								}
								return nsgocore.Style{Color: colors.Muted()}
							},
						},
					},
				}
			}

			aspectLabel := func(ar string) string {
				if ar == "" || ar == "auto" {
					return tr.T("canvas.aiOptAuto")
				}
				return ar
			}
			aspectBtns := make([]nsgocore.Node, 0, len(canvasAIAspectRatios))
			for _, ar := range canvasAIAspectRatios {
				val := ar
				aspectBtns = append(aspectBtns, makeChipBtn("canvas-ai-aspect-"+val, aspectLabel(val), func() bool {
					return hud.AIAspectRatio.Get() == val
				}, func() {
					hud.AIAspectRatio.Set(val)
				}))
			}
			resBtns := make([]nsgocore.Node, 0, len(canvasAIResolutions))
			for _, res := range canvasAIResolutions {
				val := res
				resBtns = append(resBtns, makeChipBtn("canvas-ai-res-"+val, val, func() bool {
					return hud.AIResolution.Get() == val
				}, func() {
					hud.AIResolution.Set(val)
				}))
			}
			qualityLabel := func(q string) string {
				switch q {
				case "low":
					return tr.T("canvas.aiQualityLow")
				case "medium":
					return tr.T("canvas.aiQualityMedium")
				case "high":
					return tr.T("canvas.aiQualityHigh")
				default:
					return tr.T("canvas.aiOptAuto")
				}
			}
			qualityBtns := make([]nsgocore.Node, 0, len(canvasAIQualities))
			for _, q := range canvasAIQualities {
				val := q
				qualityBtns = append(qualityBtns, makeChipBtn("canvas-ai-quality-"+val, qualityLabel(val), func() bool {
					return hud.AIQuality.Get() == val
				}, func() {
					hud.AIQuality.Set(val)
				}))
			}
			bgLabel := func(bg string) string {
				switch bg {
				case "transparent":
					return tr.T("canvas.aiBgTransparent")
				case "opaque":
					return tr.T("canvas.aiBgOpaque")
				default:
					return tr.T("canvas.aiOptAuto")
				}
			}
			bgBtns := make([]nsgocore.Node, 0, len(canvasAIBackgrounds))
			for _, bg := range canvasAIBackgrounds {
				val := bg
				bgBtns = append(bgBtns, makeChipBtn("canvas-ai-bg-"+val, bgLabel(val), func() bool {
					return hud.AIBackground.Get() == val
				}, func() {
					hud.AIBackground.Set(val)
				}))
			}

			videoAspectBtns := make([]nsgocore.Node, 0, len(canvasAIVideoAspectRatios))
			for _, ar := range canvasAIVideoAspectRatios {
				val := ar
				videoAspectBtns = append(videoAspectBtns, makeChipBtn("canvas-ai-video-aspect-"+val, val, func() bool {
					return hud.AIVideoAspect.Get() == val
				}, func() {
					hud.AIVideoAspect.Set(val)
				}))
			}
			videoResBtns := make([]nsgocore.Node, 0, len(canvasAIVideoResolutions))
			for _, res := range canvasAIVideoResolutions {
				val := res
				videoResBtns = append(videoResBtns, makeChipBtn("canvas-ai-video-res-"+val, val, func() bool {
					return hud.AIVideoRes.Get() == val
				}, func() {
					hud.AIVideoRes.Set(val)
				}))
			}
			videoDurBtns := make([]nsgocore.Node, 0, len(canvasAIVideoDurations))
			for _, d := range canvasAIVideoDurations {
				val := d
				videoDurBtns = append(videoDurBtns, makeChipBtn(fmt.Sprintf("canvas-ai-video-dur-%d", val), fmt.Sprintf("%ds", val), func() bool {
					return hud.AIVideoDuration.Get() == val
				}, func() {
					hud.AIVideoDuration.Set(val)
				}))
			}

			renderRefThumb := func(ref canvasAIRef, w, h nsgocore.Points) nsgocore.Node {
				itemID := ref.ItemID
				if itemID == "" && ref.NodeID != "" {
					if nd, ok := engine.NodeByID(ref.NodeID); ok {
						itemID = nd.ItemID
					}
				}
				if itemID != "" {
					if it, found := ws.CanvasItemByID(itemID); found {
						if imgPath := ws.ItemImagePathCached(it); imgPath != "" {
							imgNode := nsgocore.Image{
								Source:     nsgocore.Src(imgPath),
								ResizeMode: nsgocore.Cover,
								Style:      nsgocore.Style{Width: nsgocore.Pt(w), Height: nsgocore.Pt(h)},
							}
							if ref.NodeID != "" && engine.StrokeCountForNode(ref.NodeID) > 0 {
								return nsgocore.View{
									Style: nsgocore.Style{
										Width:    nsgocore.Pt(w),
										Height:   nsgocore.Pt(h),
										Position: nsgocore.Relative,
									},
									Children: []nsgocore.Node{
										imgNode,
										nsgocore.View{
											TestID:        "canvas-ref-annotated-" + ref.NodeID,
											PointerEvents: nsgocore.PointerEventsNone,
											Style: nsgocore.Style{
												Position:       nsgocore.Absolute,
												Right:          nsgocore.Pt(2),
												Bottom:         nsgocore.Pt(2),
												Width:          nsgocore.Pt(16),
												Height:         nsgocore.Pt(16),
												CornerRadius:   8,
												AlignItems:     nsgocore.AlignCenter,
												JustifyContent: nsgocore.JustifyCenter,
											},
											StyleFunc: ui.Filled(colors.Accent),
											Children: []nsgocore.Node{
												icons.Node(icons.Brush, 9.5, colors.OnAccent),
											},
										},
									},
								}
							}
							return imgNode
						}
					}
				}
				ic := icons.Image
				switch ref.MediaType {
				case "video":
					ic = icons.Film
				case "audio":
					ic = icons.Music
				case "doc":
					ic = icons.FileText
				default:
					if ref.NodeID != "" {
						if nd, ok := engine.NodeByID(ref.NodeID); ok && nd.Kind == core.CanvasNodeKindBoard {
							ic = icons.Brush
						}
					}
				}
				return nsgocore.View{
					Style: nsgocore.Style{
						Width:          nsgocore.Pt(w),
						Height:         nsgocore.Pt(h),
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
					},
					StyleFunc: ui.Filled(colors.Inset),
					Children:  []nsgocore.Node{icons.Node(ic, 18, colors.Muted)},
				}
			}

			removeRefByKey := func(ref canvasAIRef) {
				explicit := hud.AIRefs.GetUntracked()
				if len(explicit) > 0 {
					engine.RemoveAIRefByKey(ref.Key)
					return
				}
				eff := engine.EffectiveAIRefs()
				next := make([]canvasAIRef, 0, len(eff))
				for _, r := range eff {
					if r.Key != ref.Key {
						next = append(next, r)
					}
				}
				engine.SetAIRefs(next)
				if len(next) == 0 && ref.NodeID != "" && slices.Contains(engine.selectedIDs, ref.NodeID) {
					keptSel := make([]string, 0, len(engine.selectedIDs))
					for _, sid := range engine.selectedIDs {
						if sid != ref.NodeID {
							keptSel = append(keptSel, sid)
						}
					}
					engine.setSelectedIDs(keptSel)
				}
			}

			clearAllRefs := func() {
				engine.SetAIRefs(nil)
				engine.setSelectedIDs(nil)
				hud.AIBarExpanded.Set(false)
				hud.AIRefDeckHovered.Set(false)
			}

			addMoreRefs := func() {
				explicit := hud.AIRefs.GetUntracked()
				seen := make(map[string]bool, len(explicit))
				for _, r := range explicit {
					seen[r.Key] = true
				}
				added := false
				for _, sid := range engine.selectedIDs {
					if nd, ok := engine.NodeByID(sid); ok && engine.isAIRefCapableNode(nd) && !seen["node:"+sid] {
						added = true
						break
					}
				}
				if added {
					engine.AddSelectedAsAIRefs()
					return
				}
				picker.show(ws)
			}

			creationSettingsPopover := base.Popover{
				TestID:       "canvas-ai-settings-popover",
				Open:         hud.AICreationSettingsOpen.Get,
				Placement:    nsgocore.PlaceTop,
				Align:        nsgocore.AlignStart,
				Offset:       8,
				Margin:       8,
				OnOpenChange: func(v bool, _ base.Reason) { hud.AICreationSettingsOpen.Set(v) },
				Style:        nsgocore.Style{CornerRadius: 7},
				PopupStyle: nsgocore.Style{
					Padding:         nsgocore.All(10),
					CornerRadius:    12,
					BorderWidth:     1,
					Gap:             8,
					TransformOrigin: arrangeOrigin,
					Transition:      arrangeTr,
				},
				PopupStyleFunc: func() nsgocore.Style {
					t, o, _, _ := overlayPopupMotion(cx, host, ws, nsgocore.PlaceTop, nsgocore.AlignStart)
					ps := overlayPopupStyle(cx, host, ws, 12)
					ps.TransformOrigin = o
					ps.Transition = t
					return ps
				},
				StartingStyle: arrangeStart,
				EndingStyle:   arrangeEnd,
				Trigger: nsgocore.View{
					TestID: "canvas-ai-settings-btn",
					Label:  tr.T("canvas.aiCreationSettings"),
					Style: nsgocore.Style{
						Height:       nsgocore.Pt(28),
						Padding:      nsgocore.Symmetric(0, 9),
						CornerRadius: 8,
						Direction:    nsgocore.Row,
						AlignItems:   nsgocore.AlignCenter,
						Gap:          5,
					},
					StyleFunc: func() nsgocore.Style {
						if hud.AICreationSettingsOpen.Get() {
							return nsgocore.Style{Background: colors.Pressed()}
						}
						return nsgocore.Style{
							Background: nsgocore.Transparent,
							Hover:      &nsgocore.Style{Background: colors.Hover()},
						}
					},
					Children: []nsgocore.Node{
						icons.Node(icons.SlidersHorizontal, 13.5, colors.Text),
						ui.Text(tr.T("canvas.aiCreationSettings"), 12, ui.Medium, colors.Text),
						nsgocore.Text{
							ContentFunc: func() string {
								if isVideoMode {
									return fmt.Sprintf("%s · %s · %ds", hud.AIVideoAspect.Get(), hud.AIVideoRes.Get(), hud.AIVideoDuration.Get())
								}
								return fmt.Sprintf("%s · %s", aspectLabel(hud.AIAspectRatio.Get()), hud.AIResolution.Get())
							},
							Style:     nsgocore.Style{FontSize: 11, FontWeight: ui.Medium},
							StyleFunc: ui.Colored(colors.Muted),
						},
					},
				},
				Children: func() []nsgocore.Node {
					if isVideoMode {
						return []nsgocore.Node{
							ui.Text(tr.T("canvas.aiAspectRatio"), 11, ui.Medium, colors.Muted),
							nsgocore.View{
								Style:    nsgocore.Style{Direction: nsgocore.Row, Wrap: nsgocore.Wrap, AlignItems: nsgocore.AlignCenter, Gap: 4},
								Children: videoAspectBtns,
							},
							ui.Text(tr.T("canvas.aiResolution"), 11, ui.Medium, colors.Muted),
							nsgocore.View{
								Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
								Children: videoResBtns,
							},
							ui.Text(tr.T("canvas.aiVideoDuration"), 11, ui.Medium, colors.Muted),
							nsgocore.View{
								Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
								Children: videoDurBtns,
							},
							nsgocore.View{
								Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, JustifyContent: nsgocore.JustifySpaceBetween, Gap: 8},
								Children: []nsgocore.Node{
									ui.Text(tr.T("canvas.aiVideoAudio"), 11, ui.Medium, colors.Muted),
									appSwitch(cx, host, ws, "canvas-ai-video-audio-switch", hud.AIVideoAudio.Get, hud.AIVideoAudio.Set),
								},
							},
						}
					}
					return []nsgocore.Node{
						ui.Text(tr.T("canvas.aiAspectRatio"), 11, ui.Medium, colors.Muted),
						nsgocore.View{
							Style:    nsgocore.Style{Direction: nsgocore.Row, Wrap: nsgocore.Wrap, AlignItems: nsgocore.AlignCenter, Gap: 4, MaxWidth: nsgocore.Pt(280)},
							Children: aspectBtns,
						},
						ui.Text(tr.T("canvas.aiResolution"), 11, ui.Medium, colors.Muted),
						nsgocore.View{
							Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
							Children: resBtns,
						},
						ui.Text(tr.T("canvas.aiQuality"), 11, ui.Medium, colors.Muted),
						nsgocore.View{
							Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
							Children: qualityBtns,
						},
						ui.Text(tr.T("canvas.aiBackground"), 11, ui.Medium, colors.Muted),
						nsgocore.View{
							Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
							Children: bgBtns,
						},
					}
				}(),
			}

			mediaKindToggle := nsgocore.View{
				Style: nsgocore.Style{
					Direction:    nsgocore.Row,
					AlignItems:   nsgocore.AlignCenter,
					Padding:      nsgocore.All(2),
					CornerRadius: 8,
					Gap:          2,
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{Background: colors.Inset()}
				},
				Children: []nsgocore.Node{
					makeChipBtn("canvas-ai-kind-image", tr.T("canvas.aiKindImage"), func() bool { return !isVideoMode }, func() {
						hud.AIMediaKind.Set("image")
					}),
					makeChipBtn("canvas-ai-kind-video", tr.T("canvas.aiKindVideo"), func() bool { return isVideoMode }, func() {
						hud.AIMediaKind.Set("video")
					}),
				},
			}

			bottomControls := nsgocore.View{
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					Gap:            8,
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
						Children: []nsgocore.Node{
							mediaKindToggle,
							nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
								refs := engine.EffectiveAIRefsTracked()
								modeText := tr.T("canvas.aiModeText")
								if isVideoMode {
									if len(refs) > 0 {
										modeText = tr.T("canvas.aiModeImg2Video")
									} else {
										modeText = tr.T("canvas.aiModeText2Video")
									}
								} else if len(refs) > 1 {
									modeText = tr.Tf("canvas.aiModeMultiRef", map[string]any{"count": len(refs)})
								} else if len(refs) == 1 {
									if refs[0].NodeID != "" && engine.StrokeCountForNode(refs[0].NodeID) > 0 {
										modeText = tr.T("canvas.aiModeRefAnnotated")
									} else {
										modeText = tr.T("canvas.aiModeRef")
									}
								}
								return nsgocore.View{
									Style: nsgocore.Style{
										Direction:    nsgocore.Row,
										AlignItems:   nsgocore.AlignCenter,
										Gap:          5,
										Height:       nsgocore.Pt(28),
										Padding:      nsgocore.Symmetric(0, 9),
										CornerRadius: 8,
									},
									StyleFunc: func() nsgocore.Style {
										return nsgocore.Style{Background: colors.Accent().Faded(0.14)}
									},
									Children: []nsgocore.Node{
										icons.Node(icons.WandSparkles, 13, colors.Accent),
										ui.Text(modeText, 12, ui.Semibold, colors.Accent),
									},
								}
							}),
							creationSettingsPopover,
						},
					},
					nsgocore.View{
						Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
						Children: func() []nsgocore.Node {
							right := make([]nsgocore.Node, 0, 4)
							if len(modelOptions) > 0 {
								modelVal := hud.AIModel.Get
								modelSet := hud.AIModel.Set
								if isVideoMode {
									modelVal = hud.AIVideoModel.Get
									modelSet = hud.AIVideoModel.Set
								}
								right = append(right, nsgocore.View{
									Style: nsgocore.Style{Width: nsgocore.Pt(156)},
									Children: []nsgocore.Node{
										appui.StyledSelect(cx, appui.SelectSpec[string]{
											TestID:   "canvas-ai-model-select",
											Value:    modelVal,
											Options:  modelOptions,
											OnChange: modelSet,
										}),
									},
								})
							}
							right = append(right,
								appui.GhostIconButton("canvas-ai-bar-close", icons.X, tr.T("common.close"), 26, func() {
									hud.AIBarOpen.Set(false)
									hud.AIBarExpanded.Set(false)
									hud.AIRefDeckHovered.Set(false)
								}),
								nsgocore.View{
									TestID: "canvas-ai-generate-btn",
									Label:  tr.T("canvas.aiGenerateBtn"),
									Role:   nsgocore.RoleButton,
									OnPress: func(nsgocore.PressEvent) {
										engine.TriggerAIGenerate(tr, "")
									},
									Style: nsgocore.Style{
										Width:          nsgocore.Pt(32),
										Height:         nsgocore.Pt(32),
										CornerRadius:   16,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifyCenter,
									},
									StyleFunc: func() nsgocore.Style {
										return nsgocore.Style{
											Background: colors.Accent(),
											Hover:      &nsgocore.Style{Background: colors.Accent().Faded(0.88)},
										}
									},
									Children: []nsgocore.Node{
										icons.Static(icons.Send(), 14, nsgocore.Color(0xFFFFFFFF)),
									},
								},
							)
							return right
						}(),
					},
				},
			}

			promptInput := nsgocore.Input{
				TestID:      "canvas-ai-prompt",
				Multiline:   true,
				Placeholder: tr.T("canvas.aiPromptPlaceholder"),
				Value:       hud.AIPrompt.Get,
				OnChange:    hud.AIPrompt.Set,
				OnSubmit: func(string) {
					engine.TriggerAIGenerate(tr, "")
				},
				Style: nsgocore.Style{
					Width:      nsgocore.Pct(100),
					MinHeight:  nsgocore.Pt(48),
					MaxHeight:  nsgocore.Pt(108),
					Background: nsgocore.Transparent,
					Padding:    nsgocore.Symmetric(4, 2),
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{
						FontSize:         13,
						Color:            colors.Text(),
						PlaceholderColor: colors.Faint(),
					}
				},
			}

			aiDropOver := nsgocore.NewSignal(cx, false)
			handleAIItemDrop := func(ev nsgocore.ValueDropEvent) {
				aiDropOver.Set(false)
				canvasDropOver.Set(false)
				ids := appui.DecodeItemDragEvent(ev)
				if len(ids) == 0 {
					return
				}
				engine.finishInteraction()
				engine.AddItemIDsAsAIRefs(ids)
			}
			handleAIFileDrop := func(uris []string) {
				aiDropOver.Set(false)
				canvasDropOver.Set(false)
				if len(uris) == 0 {
					return
				}
				engine.finishInteraction()
				ws.HandleDrop(uris, nil, ws.CurrentDropDestination(), func(res core.CommitIngestResult) {
					ids := make([]string, 0, len(res.ImportedItems))
					for _, it := range res.ImportedItems {
						if it.ID != "" {
							ids = append(ids, it.ID)
						}
					}
					if len(ids) > 0 {
						engine.AddItemIDsAsAIRefs(ids)
					}
				})
			}
			aiDropDesktop := nsgocore.DesktopViewProps{
				DropValueTypes:   []string{appui.DragTypeItems},
				DropValueActions: nsgocore.DragActionMove | nsgocore.DragActionCopy | nsgocore.DragActionLink,
				OnValueDragEnter: func(ev nsgocore.ValueDropEvent) {
					if len(appui.DecodeItemDragEvent(ev)) > 0 {
						aiDropOver.Set(true)
					}
				},
				OnValueDragMove: func(ev nsgocore.ValueDropEvent) {
					if len(appui.DecodeItemDragEvent(ev)) > 0 {
						aiDropOver.Set(true)
					}
				},
				OnValueDragLeave: func(nsgocore.ValueDropEvent) { aiDropOver.Set(false) },
				OnValueDrop:      handleAIItemDrop,
			}

			mentionPopup := nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
				_ = hud.LabelNodes.Get()
				promptVal := hud.AIPrompt.Get()
				allCandidates := engine.MentionCandidates("")
				query, atIdx, active := extractActiveMentionQuery(promptVal, allCandidates)
				if !active {
					return nil
				}
				matches := engine.MentionCandidates(query)
				if len(matches) == 0 {
					return nil
				}
				rows := make([]nsgocore.Node, 0, len(matches))
				for _, cand := range matches {
					c := cand
					subText := tr.T("canvas.dockImage")
					if c.Kind == core.CanvasNodeKindSubject {
						subText = fmt.Sprintf("%s · %d", tr.T("canvas.dockSubject"), c.ImageCount)
					} else if c.Kind == core.CanvasNodeKindBoard {
						subText = tr.T("canvas.dockBoard")
					}
					var thumb nsgocore.Node = nsgocore.View{
						Style: nsgocore.Style{
							Width:          nsgocore.Pt(28),
							Height:         nsgocore.Pt(28),
							CornerRadius:   6,
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifyCenter,
						},
						StyleFunc: ui.Filled(colors.Inset),
						Children: []nsgocore.Node{
							icons.Node(func() *icons.Icon {
								if c.Kind == core.CanvasNodeKindSubject {
									return icons.Tag()
								}
								if c.Kind == core.CanvasNodeKindBoard {
									return icons.Brush()
								}
								return icons.Image()
							}, 13, colors.Muted),
						},
					}
					if c.ItemID != "" {
						if it, ok := ws.CanvasItemByID(c.ItemID); ok {
							if p := ws.ItemImagePathCached(it); p != "" {
								thumb = nsgocore.View{
									Style: nsgocore.Style{Width: nsgocore.Pt(28), Height: nsgocore.Pt(28), CornerRadius: 6, Overflow: nsgocore.Hidden},
									Children: []nsgocore.Node{
										nsgocore.Image{
											Source:     nsgocore.Src(p),
											ResizeMode: nsgocore.Cover,
											Style:      nsgocore.Style{Width: nsgocore.Pt(28), Height: nsgocore.Pt(28)},
										},
									},
								}
							}
						}
					}
					rows = append(rows, nsgocore.View{
						TestID: "canvas-mention-item-" + c.NodeID,
						Role:   nsgocore.RoleButton,
						OnPress: func(nsgocore.PressEvent) {
							cur := hud.AIPrompt.GetUntracked()
							prefix := cur
							if atIdx >= 0 && atIdx <= len(cur) {
								prefix = cur[:atIdx]
							}
							hud.AIPrompt.Set(prefix + "@" + c.DisplayName + " ")
							engine.AddNodeAsAIRef(c.NodeID)
						},
						Style: nsgocore.Style{
							Direction:    nsgocore.Row,
							AlignItems:   nsgocore.AlignCenter,
							Gap:          8,
							Padding:      nsgocore.Symmetric(6, 8),
							CornerRadius: 8,
						},
						StyleFunc: func() nsgocore.Style {
							return nsgocore.Style{Hover: &nsgocore.Style{Background: colors.Hover()}}
						},
						Children: []nsgocore.Node{
							thumb,
							nsgocore.View{
								Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0), Gap: 1},
								Children: []nsgocore.Node{
									nsgocore.Text{
										Content:   "@" + c.DisplayName,
										MaxLines:  1,
										Style:     nsgocore.Style{FontSize: 12.5, FontWeight: ui.Medium},
										StyleFunc: ui.Colored(colors.Text),
									},
									nsgocore.Text{
										Content:   subText,
										MaxLines:  1,
										Style:     nsgocore.Style{FontSize: 10.5},
										StyleFunc: ui.Colored(colors.Muted),
									},
								},
							},
						},
					})
				}
				return nsgocore.View{
					TestID: "canvas-mention-popup",
					Style: nsgocore.Style{
						Width:        nsgocore.Pct(100),
						MaxHeight:    nsgocore.Pt(200),
						Padding:      nsgocore.All(6),
						CornerRadius: 12,
						BorderWidth:  1,
						Gap:          2,
						Overflow:     nsgocore.Hidden,
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Border()}
					},
					Children: rows,
				}
			})

			return nsgocore.View{
				TestID:          "canvas-ai-bar",
				OnFileDragEnter: func() { aiDropOver.Set(true) },
				OnFileDragLeave: func() { aiDropOver.Set(false) },
				OnFileDrop:      handleAIFileDrop,
				Desktop:         aiDropDesktop,
				Style: nsgocore.Style{
					Width:        nsgocore.Pt(680),
					MaxWidth:     nsgocore.Pct(94),
					Padding:      nsgocore.Symmetric(12, 14),
					CornerRadius: 16,
					BorderWidth:  1,
					Gap:          10,
				},
				StyleFunc: func() nsgocore.Style {
					if aiDropOver.Get() {
						return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Accent()}
					}
					return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Border()}
				},
				Children: []nsgocore.Node{
					mentionPopup,
					nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
						refs := engine.EffectiveAIRefsTracked()
						expanded := hud.AIBarExpanded.Get()
						hovered := hud.AIRefDeckHovered.Get()

						if expanded {
							filter := hud.AIRefFilter.Get()
							counts := map[string]int{"all": len(refs), "image": 0, "video": 0, "audio": 0, "doc": 0}
							filtered := make([]canvasAIRef, 0, len(refs))
							for _, r := range refs {
								cat := r.MediaType
								if cat == "" {
									cat = "image"
								}
								counts[cat]++
								if filter == "all" || filter == cat {
									filtered = append(filtered, r)
								}
							}
							filterSpec := []struct {
								id    string
								label string
							}{
								{"all", tr.T("canvas.aiRefFilterAll")},
								{"image", tr.T("canvas.aiRefFilterImage")},
								{"video", tr.T("canvas.aiRefFilterVideo")},
								{"audio", tr.T("canvas.aiRefFilterAudio")},
								{"doc", tr.T("canvas.aiRefFilterDoc")},
							}
							tabs := make([]nsgocore.Node, 0, len(filterSpec))
							for _, f := range filterSpec {
								fid := f.id
								cnt := counts[fid]
								tabLabel := f.label
								if cnt > 0 || fid == "all" {
									tabLabel = fmt.Sprintf("%s (%d)", f.label, cnt)
								}
								active := filter == fid
								tabs = append(tabs, nsgocore.View{
									TestID: "canvas-ai-filter-" + fid,
									Role:   nsgocore.RoleButton,
									OnPress: func(nsgocore.PressEvent) {
										hud.AIRefFilter.Set(fid)
									},
									Style: nsgocore.Style{
										Height:         nsgocore.Pt(28),
										Padding:        nsgocore.Symmetric(0, 11),
										CornerRadius:   999,
										JustifyContent: nsgocore.JustifyCenter,
									},
									StyleFunc: func() nsgocore.Style {
										if active {
											return nsgocore.Style{Background: colors.Pressed()}
										}
										return nsgocore.Style{
											Background: nsgocore.Transparent,
											Hover:      &nsgocore.Style{Background: colors.Hover()},
										}
									},
									Children: []nsgocore.Node{
										nsgocore.Text{
											Content: tabLabel,
											Style:   nsgocore.Style{FontSize: 12, FontWeight: ui.Medium},
											StyleFunc: func() nsgocore.Style {
												if active {
													return nsgocore.Style{Color: colors.Text()}
												}
												return nsgocore.Style{Color: colors.Muted()}
											},
										},
									},
								})
							}

							cards := make([]nsgocore.Node, 0, len(filtered)+1)
							for _, rf := range filtered {
								ref := rf
								cards = append(cards, nsgocore.View{
									TestID: "canvas-ai-ref-chip-" + ref.Key,
									Style: nsgocore.Style{
										Width:        nsgocore.Pt(60),
										Height:       nsgocore.Pt(60),
										CornerRadius: 8,
										BorderWidth:  1,
										Overflow:     nsgocore.Hidden,
									},
									StyleFunc: func() nsgocore.Style {
										return nsgocore.Style{BorderColor: colors.Border()}
									},
									Children: []nsgocore.Node{
										renderRefThumb(ref, 60, 60),
										nsgocore.View{
											TestID: "canvas-ai-ref-remove-" + ref.Key,
											Role:   nsgocore.RoleButton,
											OnPress: func(nsgocore.PressEvent) {
												removeRefByKey(ref)
											},
											Style: nsgocore.Style{
												Position:       nsgocore.Absolute,
												Top:            nsgocore.Pt(3),
												Right:          nsgocore.Pt(3),
												Width:          nsgocore.Pt(18),
												Height:         nsgocore.Pt(18),
												CornerRadius:   9,
												Background:     ui.Black(0.72),
												AlignItems:     nsgocore.AlignCenter,
												JustifyContent: nsgocore.JustifyCenter,
											},
											Children: []nsgocore.Node{
												icons.Static(icons.X(), 11, nsgocore.Color(0xFFFFFFFF)),
											},
										},
									},
								})
							}
							cards = append(cards, nsgocore.View{
								TestID: "canvas-ai-ref-add",
								Label:  tr.T("canvas.aiAddRef"),
								Role:   nsgocore.RoleButton,
								OnPress: func(nsgocore.PressEvent) {
									addMoreRefs()
								},
								Style: nsgocore.Style{
									Width:          nsgocore.Pt(60),
									Height:         nsgocore.Pt(60),
									CornerRadius:   8,
									BorderWidth:    1,
									AlignItems:     nsgocore.AlignCenter,
									JustifyContent: nsgocore.JustifyCenter,
								},
								StyleFunc: func() nsgocore.Style {
									return nsgocore.Style{
										Background:  colors.Inset(),
										BorderColor: colors.Border(),
										Hover:       &nsgocore.Style{Background: colors.Hover()},
									}
								},
								Children: []nsgocore.Node{
									icons.Node(icons.Plus, 18, colors.Muted),
								},
							})

							return nsgocore.View{
								TestID: "canvas-ai-ref-expanded-panel",
								Style:  nsgocore.Style{Direction: nsgocore.Column, Gap: 10},
								Children: []nsgocore.Node{
									nsgocore.View{
										Style: nsgocore.Style{
											Direction:      nsgocore.Row,
											AlignItems:     nsgocore.AlignCenter,
											JustifyContent: nsgocore.JustifySpaceBetween,
											Gap:            8,
										},
										Children: []nsgocore.Node{
											nsgocore.View{
												Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
												Children: tabs,
											},
											nsgocore.View{
												Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
												Children: []nsgocore.Node{
													nsgocore.Show{
														When: func() bool { return len(refs) > 0 },
														Then: func(*nsgocore.Scope) nsgocore.Node {
															return nsgocore.View{
																TestID: "canvas-ai-ref-clear",
																Role:   nsgocore.RoleButton,
																OnPress: func(nsgocore.PressEvent) {
																	clearAllRefs()
																},
																Style: nsgocore.Style{
																	Padding:      nsgocore.Symmetric(4, 8),
																	CornerRadius: 6,
																},
																StyleFunc: func() nsgocore.Style {
																	return nsgocore.Style{Hover: &nsgocore.Style{Background: colors.Hover()}}
																},
																Children: []nsgocore.Node{
																	ui.Text(tr.T("canvas.aiClearRefs"), 12, ui.Regular, colors.Muted),
																},
															}
														},
													},
													appui.GhostIconButton("canvas-ai-collapse-refs", icons.ChevronDown, tr.T("canvas.aiCollapseRefs"), 26, func() {
														hud.AIBarExpanded.Set(false)
														hud.AIRefDeckHovered.Set(false)
													}),
												},
											},
										},
									},
									nsgocore.View{
										TestID:   "canvas-ai-ref-expanded-grid",
										Style:    nsgocore.Style{Direction: nsgocore.Row, Wrap: nsgocore.Wrap, Gap: 8},
										Children: cards,
									},
									promptInput,
								},
							}
						}

						var deckNode nsgocore.Node
						if len(refs) == 0 {
							deckNode = nsgocore.View{
								TestID: "canvas-ai-ref-add",
								Label:  tr.T("canvas.aiAddRef"),
								Role:   nsgocore.RoleButton,
								OnPress: func(nsgocore.PressEvent) {
									addMoreRefs()
								},
								Style: nsgocore.Style{
									Width:          nsgocore.Pt(46),
									Height:         nsgocore.Pt(54),
									CornerRadius:   9,
									BorderWidth:    1,
									AlignItems:     nsgocore.AlignCenter,
									JustifyContent: nsgocore.JustifyCenter,
								},
								StyleFunc: func() nsgocore.Style {
									return nsgocore.Style{
										Background:  colors.Inset(),
										BorderColor: colors.Border(),
										Hover:       &nsgocore.Style{Background: colors.Hover()},
									}
								},
								Children: []nsgocore.Node{
									icons.Node(icons.Plus, 17, colors.Muted),
								},
							}
						} else if !hovered {
							firstRef := refs[0]
							stackChildren := []nsgocore.Node{}
							if len(refs) >= 2 {
								stackChildren = append(stackChildren, nsgocore.View{
									PointerEvents: nsgocore.PointerEventsNone,
									Style: nsgocore.Style{
										Position:     nsgocore.Absolute,
										Left:         nsgocore.Pt(4),
										Top:          nsgocore.Pt(0),
										Width:        nsgocore.Pt(44),
										Height:       nsgocore.Pt(50),
										CornerRadius: 8,
										BorderWidth:  1,
										Opacity:      nsgocore.Alpha(0.7),
									},
									StyleFunc: func() nsgocore.Style {
										return nsgocore.Style{Background: colors.Inset(), BorderColor: colors.Border()}
									},
								})
							}
							stackChildren = append(stackChildren,
								nsgocore.View{
									TestID: "canvas-ai-ref-chip-" + firstRef.Key,
									Role:   nsgocore.RoleButton,
									OnPress: func(nsgocore.PressEvent) {
										hud.AIBarExpanded.Set(true)
									},
									Style: nsgocore.Style{
										Position:     nsgocore.Absolute,
										Left:         nsgocore.Pt(0),
										Top:          nsgocore.Pt(3),
										Width:        nsgocore.Pt(46),
										Height:       nsgocore.Pt(52),
										CornerRadius: 8,
										BorderWidth:  1.5,
										Overflow:     nsgocore.Hidden,
									},
									StyleFunc: func() nsgocore.Style {
										return nsgocore.Style{BorderColor: colors.Border()}
									},
									Children: []nsgocore.Node{
										renderRefThumb(firstRef, 46, 52),
									},
								},
								nsgocore.View{
									TestID: "canvas-ai-ref-add",
									Role:   nsgocore.RoleButton,
									OnPress: func(nsgocore.PressEvent) {
										addMoreRefs()
									},
									Style: nsgocore.Style{
										Position:       nsgocore.Absolute,
										Right:          nsgocore.Pt(0),
										Bottom:         nsgocore.Pt(0),
										Width:          nsgocore.Pt(22),
										Height:         nsgocore.Pt(22),
										CornerRadius:   11,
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
									Children: []nsgocore.Node{
										icons.Node(icons.Plus, 12, colors.Text),
									},
								},
							)
							deckNode = nsgocore.View{
								TestID:       "canvas-ai-ref-deck",
								OnMouseEnter: func(nsgocore.MouseEvent) { hud.AIRefDeckHovered.Set(true) },
								OnMouseLeave: func(nsgocore.MouseEvent) { hud.AIRefDeckHovered.Set(false) },
								Style: nsgocore.Style{
									Width:  nsgocore.Pt(56),
									Height: nsgocore.Pt(58),
								},
								Children: stackChildren,
							}
						} else {
							firstRef := refs[0]
							expandThumbRef := firstRef
							if len(refs) >= 2 {
								expandThumbRef = refs[1]
							}
							fanCards := []nsgocore.Node{
								nsgocore.View{
									TestID: "canvas-ai-ref-chip-" + firstRef.Key,
									Style: nsgocore.Style{
										Width:        nsgocore.Pt(50),
										Height:       nsgocore.Pt(58),
										CornerRadius: 8,
										BorderWidth:  1.5,
										Overflow:     nsgocore.Hidden,
									},
									StyleFunc: func() nsgocore.Style {
										return nsgocore.Style{BorderColor: colors.Border()}
									},
									Children: []nsgocore.Node{
										renderRefThumb(firstRef, 50, 58),
										nsgocore.View{
											TestID: "canvas-ai-ref-remove-" + firstRef.Key,
											Role:   nsgocore.RoleButton,
											OnPress: func(nsgocore.PressEvent) {
												removeRefByKey(firstRef)
											},
											Style: nsgocore.Style{
												Position:       nsgocore.Absolute,
												Top:            nsgocore.Pt(2),
												Right:          nsgocore.Pt(2),
												Width:          nsgocore.Pt(18),
												Height:         nsgocore.Pt(18),
												CornerRadius:   9,
												Background:     ui.Black(0.75),
												AlignItems:     nsgocore.AlignCenter,
												JustifyContent: nsgocore.JustifyCenter,
											},
											Children: []nsgocore.Node{
												icons.Static(icons.X(), 11, nsgocore.Color(0xFFFFFFFF)),
											},
										},
									},
								},
								nsgocore.View{
									TestID: "canvas-ai-view-all-card",
									Label:  tr.T("canvas.aiViewAllRefs"),
									Role:   nsgocore.RoleButton,
									OnPress: func(nsgocore.PressEvent) {
										hud.AIBarExpanded.Set(true)
										hud.AIRefDeckHovered.Set(false)
									},
									Style: nsgocore.Style{
										Width:        nsgocore.Pt(50),
										Height:       nsgocore.Pt(58),
										CornerRadius: 8,
										BorderWidth:  1.5,
										Overflow:     nsgocore.Hidden,
									},
									StyleFunc: func() nsgocore.Style {
										return nsgocore.Style{BorderColor: colors.Border()}
									},
									Children: []nsgocore.Node{
										renderRefThumb(expandThumbRef, 50, 58),
										nsgocore.View{
											PointerEvents: nsgocore.PointerEventsNone,
											Style: nsgocore.Style{
												Position:       nsgocore.Absolute,
												Left:           nsgocore.Pt(0),
												Top:            nsgocore.Pt(0),
												Right:          nsgocore.Pt(0),
												Bottom:         nsgocore.Pt(0),
												Background:     ui.Black(0.54),
												AlignItems:     nsgocore.AlignCenter,
												JustifyContent: nsgocore.JustifyCenter,
											},
											Children: []nsgocore.Node{
												icons.Static(icons.Maximize(), 16, nsgocore.Color(0xFFFFFFFF)),
											},
										},
									},
								},
								nsgocore.View{
									TestID: "canvas-ai-ref-add",
									Label:  tr.T("canvas.aiAddRef"),
									Role:   nsgocore.RoleButton,
									OnPress: func(nsgocore.PressEvent) {
										addMoreRefs()
									},
									Style: nsgocore.Style{
										Width:          nsgocore.Pt(50),
										Height:         nsgocore.Pt(58),
										CornerRadius:   8,
										BorderWidth:    1,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifyCenter,
									},
									StyleFunc: func() nsgocore.Style {
										return nsgocore.Style{
											Background:  colors.Inset(),
											BorderColor: colors.Border(),
											Hover:       &nsgocore.Style{Background: colors.Hover()},
										}
									},
									Children: []nsgocore.Node{
										icons.Node(icons.Plus, 17, colors.Muted),
									},
								},
							}

							deckNode = nsgocore.View{
								TestID:       "canvas-ai-ref-deck",
								OnMouseEnter: func(nsgocore.MouseEvent) { hud.AIRefDeckHovered.Set(true) },
								OnMouseLeave: func(nsgocore.MouseEvent) { hud.AIRefDeckHovered.Set(false) },
								Style: nsgocore.Style{
									Direction: nsgocore.Column,
									Gap:       5,
								},
								Children: []nsgocore.Node{
									nsgocore.View{
										TestID: "canvas-ai-view-all",
										Role:   nsgocore.RoleButton,
										OnPress: func(nsgocore.PressEvent) {
											hud.AIBarExpanded.Set(true)
											hud.AIRefDeckHovered.Set(false)
										},
										Style: nsgocore.Style{
											AlignSelf:    nsgocore.AlignStart,
											Padding:      nsgocore.Symmetric(4, 10),
											CornerRadius: 8,
											BorderWidth:  1,
											Direction:    nsgocore.Row,
											AlignItems:   nsgocore.AlignCenter,
											Gap:          4,
										},
										StyleFunc: func() nsgocore.Style {
											return nsgocore.Style{
												Background:  colors.Inset(),
												BorderColor: colors.Border(),
												Hover:       &nsgocore.Style{Background: colors.Hover()},
											}
										},
										Children: []nsgocore.Node{
											ui.Text(fmt.Sprintf("%s (%d)", tr.T("canvas.aiViewAllRefs"), len(refs)), 11.5, ui.Medium, colors.Text),
										},
									},
									nsgocore.View{
										Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
										Children: fanCards,
									},
								},
							}
						}

						return nsgocore.View{
							Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignStart, Gap: 12},
							Children: []nsgocore.Node{
								deckNode,
								nsgocore.View{
									Style:    nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
									Children: []nsgocore.Node{promptInput},
								},
							},
						}
					}),
					bottomControls,
					nsgocore.Show{
						When: func() bool { return aiDropOver.Get() || canvasDropOver.Get() },
						Then: func(*nsgocore.Scope) nsgocore.Node {
							return nsgocore.View{
								TestID:          "canvas-ai-drop-zone",
								OnFileDragEnter: func() { aiDropOver.Set(true) },
								OnFileDragLeave: func() { aiDropOver.Set(false) },
								OnFileDrop:      handleAIFileDrop,
								Desktop:         aiDropDesktop,
								Style: nsgocore.Style{
									Position:       nsgocore.Absolute,
									Left:           nsgocore.Pt(0),
									Top:            nsgocore.Pt(0),
									Right:          nsgocore.Pt(0),
									Bottom:         nsgocore.Pt(0),
									ZIndex:         30,
									CornerRadius:   16,
									BorderWidth:    2,
									AlignItems:     nsgocore.AlignCenter,
									JustifyContent: nsgocore.JustifyCenter,
									Direction:      nsgocore.Row,
									Gap:            8,
								},
								StyleFunc: func() nsgocore.Style {
									if aiDropOver.Get() {
										return nsgocore.Style{
											Background:  colors.Surface().Faded(0.92),
											BorderColor: colors.Accent(),
										}
									}
									return nsgocore.Style{
										Background:  colors.Surface().Faded(0.75),
										BorderColor: colors.Accent().Faded(0.5),
									}
								},
								Children: []nsgocore.Node{
									icons.Node(icons.ImagePlus, 18, colors.Accent),
									ui.Text(tr.T("canvas.aiDropRefHint"), 13, ui.Semibold, colors.Accent),
								},
							}
						},
					},
				},
			}
		})

		pickerTr, pickerOrigin, pickerStart, pickerEnd := overlayPopupMotion(cx, host, ws, nsgocore.PlaceTop, nsgocore.AlignCenter)
		pickerPopover := base.Popover{
			TestID:                "canvas-picker-popover",
			Open:                  picker.open.Get,
			Placement:             nsgocore.PlaceTop,
			Align:                 nsgocore.AlignCenter,
			Offset:                12,
			Margin:                12,
			NoCloseOnPressOutside: true,
			OnOpenChange: func(v bool, _ base.Reason) {
				if v {
					picker.show(ws)
				} else {
					picker.close()
				}
			},
			Style: nsgocore.Style{CornerRadius: 7},
			PopupStyle: nsgocore.Style{
				Width:           nsgocore.Pt(292),
				Height:          nsgocore.Pt(380),
				CornerRadius:    12,
				BorderWidth:     1,
				Overflow:        nsgocore.Hidden,
				TransformOrigin: pickerOrigin,
				Transition:      pickerTr,
			},
			PopupStyleFunc: func() nsgocore.Style {
				t, o, _, _ := overlayPopupMotion(cx, host, ws, nsgocore.PlaceTop, nsgocore.AlignCenter)
				return nsgocore.Style{
					Background:      colors.Surface(),
					BorderColor:     colors.Border(),
					Color:           colors.Text(),
					TransformOrigin: o,
					Transition:      t,
				}
			},
			StartingStyle: pickerStart,
			EndingStyle:   pickerEnd,
			Trigger: nsgocore.View{
				TestID: "canvas-picker-toggle",
				Label:  tr.T("canvas.pickerOpen"),
				Style: nsgocore.Style{
					Height:       nsgocore.Pt(30),
					Padding:      nsgocore.Symmetric(0, 9),
					CornerRadius: 7,
					Direction:    nsgocore.Row,
					AlignItems:   nsgocore.AlignCenter,
					Gap:          5,
				},
				StyleFunc: func() nsgocore.Style {
					if picker.open.Get() {
						return nsgocore.Style{Background: colors.Accent().Faded(0.18)}
					}
					return nsgocore.Style{
						Background: nsgocore.Transparent,
						Hover:      &nsgocore.Style{Background: colors.Hover()},
					}
				},
				Children: []nsgocore.Node{
					icons.Node(icons.ImagePlus, 14, func() nsgocore.Color {
						if picker.open.Get() {
							return colors.Accent()
						}
						return colors.Text()
					}),
					nsgocore.Text{
						Content: tr.T("canvas.pickerOpen"),
						Style:   nsgocore.Style{FontSize: 12, FontWeight: ui.Medium},
						StyleFunc: func() nsgocore.Style {
							if picker.open.Get() {
								return nsgocore.Style{Color: colors.Accent()}
							}
							return nsgocore.Style{Color: colors.Text()}
						},
					},
				},
			},
			Children: []nsgocore.Node{
				renderCanvasAssetPicker(cx, host, ws, picker, tr, func(itemID string) {
					if targetSub := picker.targetSubjectNodeID.GetUntracked(); targetSub != "" {
						engine.AddItemsToSubject(targetSub, []string{itemID})
						return
					}
					if hud.AIBarOpen.GetUntracked() {
						engine.AddItemIDsAsAIRefs([]string{itemID})
					}
				}),
			},
		}

		toolbar := nsgocore.View{
			TestID: "canvas-toolbar",
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Gap:          3,
				Padding:      nsgocore.Symmetric(5, 8),
				CornerRadius: 12,
				BorderWidth:  1,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Border()}
			},
			Children: []nsgocore.Node{
				toolBtn("canvas-tool-select", tr.T("canvas.toolSelect"), icons.Cursor, func() bool { return hud.Tool.Get() == canvasToolSelect }, func() { engine.SetTool(canvasToolSelect) }),
				toolBtn("canvas-tool-pan", tr.T("canvas.toolPan"), icons.Hand, func() bool { return hud.Tool.Get() == canvasToolPan }, func() { engine.SetTool(canvasToolPan) }),
				toolBtn("canvas-tool-brush", tr.T("canvas.toolBrush"), icons.Brush, func() bool { return hud.Tool.Get() == canvasToolBrush }, func() { engine.SetTool(canvasToolBrush) }),
				toolBtn("canvas-tool-eraser", tr.T("canvas.toolEraser"), icons.Eraser, func() bool { return hud.Tool.Get() == canvasToolEraser }, func() { engine.SetTool(canvasToolEraser) }),
				nsgocore.View{
					Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(18), Margin: nsgocore.Symmetric(0, 4)},
					StyleFunc: ui.Filled(colors.Border),
				},
				toolBtn("canvas-undo", tr.T("canvas.undo"), icons.Undo, nil, func() { engine.Undo() }),
				toolBtn("canvas-redo", tr.T("canvas.redo"), icons.Redo, nil, func() { engine.Redo() }),
				nsgocore.View{
					Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(18), Margin: nsgocore.Symmetric(0, 4)},
					StyleFunc: ui.Filled(colors.Border),
				},
				arrangePopover,
				nsgocore.View{
					Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(18), Margin: nsgocore.Symmetric(0, 4)},
					StyleFunc: ui.Filled(colors.Border),
				},
				toolBtn("canvas-zoom-out", tr.T("zoom.zoomOut"), icons.Minus, nil, func() {
					engine.ZoomAround(engine.viewportW*0.5, engine.viewportH*0.5, 0.85, true)
				}),
				nsgocore.View{
					TestID: "canvas-zoom-reset",
					Role:   nsgocore.RoleButton,
					OnPress: func(nsgocore.PressEvent) {
						curZoom := clampZoom(engine.Camera().Zoom)
						engine.ZoomAround(engine.viewportW*0.5, engine.viewportH*0.5, 1.0/curZoom, true)
					},
					Style: nsgocore.Style{
						MinWidth:       nsgocore.Pt(44),
						Height:         nsgocore.Pt(28),
						CornerRadius:   6,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{
							Background: nsgocore.Transparent,
							Hover:      &nsgocore.Style{Background: colors.Hover()},
						}
					},
					Children: []nsgocore.Node{
						nsgocore.Text{
							ContentFunc: func() string {
								return fmt.Sprintf("%d%%", hud.ZoomPercent.Get())
							},
							Style:     nsgocore.Style{FontSize: 11.5, FontWeight: ui.Medium},
							StyleFunc: ui.Colored(colors.Text),
						},
					},
				},
				toolBtn("canvas-zoom-in", tr.T("zoom.zoomIn"), icons.Plus, nil, func() {
					engine.ZoomAround(engine.viewportW*0.5, engine.viewportH*0.5, 1.18, true)
				}),
				toolBtn("canvas-fit", tr.T("canvas.fitView"), icons.Maximize, nil, func() {
					engine.FitToView()
				}),
				nsgocore.View{
					Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(18), Margin: nsgocore.Symmetric(0, 4)},
					StyleFunc: ui.Filled(colors.Border),
				},
				pickerPopover,
				nsgocore.View{
					Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(18), Margin: nsgocore.Symmetric(0, 4)},
					StyleFunc: ui.Filled(colors.Border),
				},
				nsgocore.View{
					TestID: "canvas-ai-toggle",
					Role:   nsgocore.RoleButton,
					OnPress: func(nsgocore.PressEvent) {
						hud.AIBarOpen.Set(!hud.AIBarOpen.GetUntracked())
					},
					Style: nsgocore.Style{
						Height:       nsgocore.Pt(30),
						Padding:      nsgocore.Symmetric(0, 10),
						CornerRadius: 7,
						Direction:    nsgocore.Row,
						AlignItems:   nsgocore.AlignCenter,
						Gap:          5,
					},
					StyleFunc: func() nsgocore.Style {
						if hud.AIBarOpen.Get() {
							return nsgocore.Style{Background: colors.Accent()}
						}
						return nsgocore.Style{
							Background: colors.Accent().Faded(0.14),
							Hover:      &nsgocore.Style{Background: colors.Accent().Faded(0.24)},
						}
					},
					Children: []nsgocore.Node{
						icons.Node(icons.Sparkles, 14, func() nsgocore.Color {
							if hud.AIBarOpen.Get() {
								return nsgocore.Color(0xFFFFFFFF)
							}
							return colors.Accent()
						}),
						nsgocore.Text{
							Content: tr.T("canvas.aiGenerate"),
							Style:   nsgocore.Style{FontSize: 12, FontWeight: ui.Semibold},
							StyleFunc: func() nsgocore.Style {
								if hud.AIBarOpen.Get() {
									return nsgocore.Style{Color: nsgocore.Color(0xFFFFFFFF)}
								}
								return nsgocore.Style{Color: colors.Accent()}
							},
						},
					},
				},
			},
		}

		dockBtn := func(testID, label string, icon func() *icons.Icon, onPress func()) nsgocore.Node {
			return nsgocore.View{
				TestID: testID,
				Label:  label,
				Role:   nsgocore.RoleButton,
				OnPress: func(nsgocore.PressEvent) {
					onPress()
				},
				Style: nsgocore.Style{
					Width:          nsgocore.Pt(34),
					Height:         nsgocore.Pt(34),
					CornerRadius:   9,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{
						Background: nsgocore.Transparent,
						Hover:      &nsgocore.Style{Background: colors.Hover()},
					}
				},
				Children: []nsgocore.Node{
					icons.Node(icon, 16, colors.Text),
				},
			}
		}

		leftCreationDock := nsgocore.View{
			TestID: "canvas-creation-dock",
			Style: nsgocore.Style{
				Position:     nsgocore.Absolute,
				Left:         nsgocore.Pt(16),
				Top:          nsgocore.Pt(76),
				ZIndex:       20,
				Direction:    nsgocore.Column,
				AlignItems:   nsgocore.AlignCenter,
				Gap:          4,
				Padding:      nsgocore.All(5),
				CornerRadius: 12,
				BorderWidth:  1,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Border()}
			},
			Children: []nsgocore.Node{
				dockBtn("canvas-dock-add-text", tr.T("canvas.dockText"), icons.FileText, func() {
					engine.AddTextNode(tr.T("canvas.textNodeTitle"), "", "")
				}),
				dockBtn("canvas-dock-add-subject", tr.T("canvas.dockSubject"), icons.Tag, func() {
					engine.AddSubjectNode(tr.T("canvas.subjectNodeTitle"), "")
				}),
				dockBtn("canvas-dock-add-board", tr.T("canvas.dockBoard"), icons.Frame, func() {
					engine.AddBoardNode(tr.T("canvas.boardNodeTitle"), "")
				}),
				dockBtn("canvas-dock-add-image", tr.T("canvas.dockImage"), icons.Image, func() {
					picker.show(ws)
				}),
				dockBtn("canvas-dock-add-video", tr.T("canvas.dockVideo"), icons.Film, func() {
					picker.show(ws)
				}),
				dockBtn("canvas-dock-add-audio", tr.T("canvas.dockAudio"), icons.Music, func() {
					picker.show(ws)
				}),
				nsgocore.View{
					Style:     nsgocore.Style{Width: nsgocore.Pt(20), Height: nsgocore.Pt(1), Margin: nsgocore.Symmetric(2, 0)},
					StyleFunc: ui.Filled(colors.Border),
				},
				dockBtn("canvas-dock-picker", tr.T("canvas.dockLibrary"), icons.FolderOpen, func() {
					picker.toggle(ws)
				}),
			},
		}

		floatActionBtn := func(testID, label string, icon func() *icons.Icon, accent bool, onPress func()) nsgocore.Node {
			return nsgocore.View{
				TestID:  testID,
				Label:   label,
				Role:    nsgocore.RoleButton,
				HitSlop: nsgocore.All(2),
				OnPress: func(nsgocore.PressEvent) { onPress() },
				Style: nsgocore.Style{
					Height:       nsgocore.Pt(28),
					Padding:      nsgocore.Symmetric(0, 9),
					CornerRadius: 7,
					Direction:    nsgocore.Row,
					AlignItems:   nsgocore.AlignCenter,
					Gap:          5,
				},
				StyleFunc: func() nsgocore.Style {
					if accent {
						return nsgocore.Style{
							Background: colors.Accent().Faded(0.14),
							Hover:      &nsgocore.Style{Background: colors.Accent().Faded(0.24)},
						}
					}
					return nsgocore.Style{
						Background: nsgocore.Transparent,
						Hover:      &nsgocore.Style{Background: colors.Hover()},
					}
				},
				Children: []nsgocore.Node{
					icons.Node(icon, 13.5, func() nsgocore.Color {
						if accent {
							return colors.Accent()
						}
						return colors.Text()
					}),
					nsgocore.Text{
						Content: label,
						Style:   nsgocore.Style{FontSize: 12, FontWeight: ui.Medium},
						StyleFunc: func() nsgocore.Style {
							if accent {
								return nsgocore.Style{Color: colors.Accent()}
							}
							return nsgocore.Style{Color: colors.Text()}
						},
					},
				},
			}
		}

		selTr, selOrigin, selStart, selEnd := overlayPopupMotion(cx, host, ws, nsgocore.PlaceBottom, nsgocore.AlignCenter)
		popoverMenuRow := func(testID, label string, onPress func()) nsgocore.Node {
			return nsgocore.View{
				TestID: testID,
				Label:  label,
				Role:   nsgocore.RoleButton,
				OnPress: func(nsgocore.PressEvent) {
					onPress()
				},
				Style: nsgocore.Style{
					Height:         nsgocore.Pt(28),
					Padding:        nsgocore.Symmetric(0, 10),
					CornerRadius:   6,
					JustifyContent: nsgocore.JustifyCenter,
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{
						Background: nsgocore.Transparent,
						Hover:      &nsgocore.Style{Background: colors.Hover()},
					}
				},
				Children: []nsgocore.Node{ui.Text(label, 12, ui.Regular, colors.Text)},
			}
		}

		floatingNodeEditBtn := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
			if hud.EditingDrawNodeID.Get() != "" {
				return nil
			}
			sel := hud.SelectedIDs.Get()
			_ = hud.GroupsRev.Get()
			if len(sel) == 0 {
				return nil
			}

			if len(sel) >= 2 {
				hasGroup := engine.SelectionHasGroup()
				refCapableCount := 0
				for _, id := range sel {
					if nd, ok := engine.NodeByID(id); ok && engine.isAIRefCapableNode(nd) {
						refCapableCount++
					}
				}
				hasRefCapable := refCapableCount > 0
				collagePopover := base.Popover{
					TestID:       "canvas-sel-collage-popover",
					Open:         hud.SelCollageOpen.Get,
					Placement:    nsgocore.PlaceBottom,
					Align:        nsgocore.AlignCenter,
					Offset:       6,
					Margin:       8,
					OnOpenChange: func(v bool, _ base.Reason) { hud.SelCollageOpen.Set(v) },
					Style:        nsgocore.Style{CornerRadius: 7},
					PopupStyle: nsgocore.Style{
						Width:           nsgocore.Pt(160),
						Padding:         nsgocore.All(6),
						CornerRadius:    10,
						BorderWidth:     1,
						Gap:             2,
						TransformOrigin: selOrigin,
						Transition:      selTr,
					},
					PopupStyleFunc: func() nsgocore.Style {
						t, o, _, _ := overlayPopupMotion(cx, host, ws, nsgocore.PlaceBottom, nsgocore.AlignCenter)
						ps := overlayPopupStyle(cx, host, ws, 10)
						ps.TransformOrigin = o
						ps.Transition = t
						return ps
					},
					StartingStyle: selStart,
					EndingStyle:   selEnd,
					Trigger: nsgocore.View{
						TestID: "canvas-sel-collage-btn",
						Label:  tr.T("canvas.collage"),
						Style: nsgocore.Style{
							Height:       nsgocore.Pt(28),
							Padding:      nsgocore.Symmetric(0, 9),
							CornerRadius: 7,
							Direction:    nsgocore.Row,
							AlignItems:   nsgocore.AlignCenter,
							Gap:          4,
						},
						StyleFunc: func() nsgocore.Style {
							if hud.SelCollageOpen.Get() {
								return nsgocore.Style{Background: colors.Pressed()}
							}
							return nsgocore.Style{
								Background: nsgocore.Transparent,
								Hover:      &nsgocore.Style{Background: colors.Hover()},
							}
						},
						Children: []nsgocore.Node{
							icons.Node(icons.ImagePlus, 13.5, colors.Text),
							ui.Text(tr.T("canvas.collage"), 12, ui.Medium, colors.Text),
							icons.Node(icons.ChevronDown, 12, colors.Muted),
						},
					},
					Children: []nsgocore.Node{
						popoverMenuRow("canvas-sel-collage-horizontal", tr.T("canvas.collageHorizontal"), func() {
							hud.SelCollageOpen.Set(false)
							engine.StitchSelectedNodes("horizontal", tr.T("canvas.collageCreated"))
						}),
						popoverMenuRow("canvas-sel-collage-vertical", tr.T("canvas.collageVertical"), func() {
							hud.SelCollageOpen.Set(false)
							engine.StitchSelectedNodes("vertical", tr.T("canvas.collageCreated"))
						}),
						popoverMenuRow("canvas-sel-collage-grid", tr.T("canvas.collageGrid"), func() {
							hud.SelCollageOpen.Set(false)
							engine.StitchSelectedNodes("grid", tr.T("canvas.collageCreated"))
						}),
						popoverMenuRow("canvas-sel-collage-board", tr.T("canvas.collageBoard"), func() {
							hud.SelCollageOpen.Set(false)
							engine.StitchSelectedNodes("board", tr.T("canvas.collageCreated"))
						}),
					},
				}
				layoutPopover := base.Popover{
					TestID:       "canvas-sel-layout-popover",
					Open:         hud.SelLayoutOpen.Get,
					Placement:    nsgocore.PlaceBottom,
					Align:        nsgocore.AlignCenter,
					Offset:       6,
					Margin:       8,
					OnOpenChange: func(v bool, _ base.Reason) { hud.SelLayoutOpen.Set(v) },
					Style:        nsgocore.Style{CornerRadius: 7},
					PopupStyle: nsgocore.Style{
						Width:           nsgocore.Pt(148),
						Padding:         nsgocore.All(6),
						CornerRadius:    10,
						BorderWidth:     1,
						Gap:             2,
						TransformOrigin: selOrigin,
						Transition:      selTr,
					},
					PopupStyleFunc: func() nsgocore.Style {
						t, o, _, _ := overlayPopupMotion(cx, host, ws, nsgocore.PlaceBottom, nsgocore.AlignCenter)
						ps := overlayPopupStyle(cx, host, ws, 10)
						ps.TransformOrigin = o
						ps.Transition = t
						return ps
					},
					StartingStyle: selStart,
					EndingStyle:   selEnd,
					Trigger: nsgocore.View{
						TestID: "canvas-sel-layout-btn",
						Label:  tr.T("canvas.selectionLayout"),
						Style: nsgocore.Style{
							Height:       nsgocore.Pt(28),
							Padding:      nsgocore.Symmetric(0, 9),
							CornerRadius: 7,
							Direction:    nsgocore.Row,
							AlignItems:   nsgocore.AlignCenter,
							Gap:          4,
						},
						StyleFunc: func() nsgocore.Style {
							if hud.SelLayoutOpen.Get() {
								return nsgocore.Style{Background: colors.Pressed()}
							}
							return nsgocore.Style{
								Background: nsgocore.Transparent,
								Hover:      &nsgocore.Style{Background: colors.Hover()},
							}
						},
						Children: []nsgocore.Node{
							icons.Node(icons.LayoutGrid, 13.5, colors.Text),
							ui.Text(tr.T("canvas.selectionLayout"), 12, ui.Medium, colors.Text),
							icons.Node(icons.ChevronDown, 12, colors.Muted),
						},
					},
					Children: []nsgocore.Node{
						popoverMenuRow("canvas-sel-layout-rows", tr.T("canvas.arrangeRows"), func() {
							hud.SelLayoutOpen.Set(false)
							engine.Arrange("rows")
						}),
						popoverMenuRow("canvas-sel-layout-columns", tr.T("canvas.arrangeColumns"), func() {
							hud.SelLayoutOpen.Set(false)
							engine.Arrange("columns")
						}),
						popoverMenuRow("canvas-sel-layout-grid", tr.T("canvas.arrangeGrid"), func() {
							hud.SelLayoutOpen.Set(false)
							engine.Arrange("grid")
						}),
						popoverMenuRow("canvas-sel-layout-compact", tr.T("canvas.arrangeCompact"), func() {
							hud.SelLayoutOpen.Set(false)
							engine.Arrange("compact")
						}),
						popoverMenuRow("canvas-sel-layout-spread", tr.T("canvas.arrangeSpread"), func() {
							hud.SelLayoutOpen.Set(false)
							engine.Arrange("spread")
						}),
					},
				}

				children := []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{Padding: nsgocore.Symmetric(0, 8)},
						Children: []nsgocore.Node{
							ui.Text(tr.Tf("canvas.selectedNodesCount", map[string]any{"count": len(sel)}), 11.5, ui.Medium, colors.Muted),
						},
					},
					nsgocore.View{
						Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(16), Margin: nsgocore.Symmetric(0, 2)},
						StyleFunc: ui.Filled(colors.Border),
					},
				}
				if hasRefCapable {
					children = append(children, floatActionBtn("canvas-sel-ai-ref", tr.T("canvas.img2img"), icons.Sparkles, true, func() {
						engine.AddSelectedAsAIRefs()
					}))
				}
				if refCapableCount >= 2 {
					children = append(children, collagePopover)
				}
				children = append(children, floatActionBtn("canvas-sel-stack", tr.T("canvas.stackNodes"), icons.Layers, false, func() {
					engine.StackSelected()
				}))
				if hasGroup {
					children = append(children, floatActionBtn("canvas-sel-ungroup", tr.T("canvas.ungroupNodes"), icons.Unlink, false, func() {
						engine.UngroupSelected()
					}))
				} else {
					children = append(children, floatActionBtn("canvas-sel-group", tr.T("canvas.groupNodes"), icons.Frame, false, func() {
						engine.GroupSelected(tr.T("canvas.groupDefaultName"))
					}))
				}
				children = append(children,
					layoutPopover,
					nsgocore.View{
						Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(16), Margin: nsgocore.Symmetric(0, 2)},
						StyleFunc: ui.Filled(colors.Border),
					},
					appui.GhostIconButton("canvas-sel-delete", icons.Trash, tr.T("canvas.removeFromCanvas"), 26, func() {
						engine.RemoveNodes(engine.selectedIDs)
					}),
				)

				return nsgocore.View{
					TestID: "canvas-multi-selection-bar",
					Style: nsgocore.Style{
						Position:     nsgocore.Absolute,
						ZIndex:       25,
						Height:       nsgocore.Pt(38),
						Padding:      nsgocore.Symmetric(0, 6),
						CornerRadius: 11,
						BorderWidth:  1,
						Direction:    nsgocore.Row,
						AlignItems:   nsgocore.AlignCenter,
						Gap:          3,
						Shadows: []nsgocore.BoxShadow{
							{Offset: nsgocore.Point{Y: 6}, Blur: 18, Color: ui.Black(0.24)},
						},
					},
					StyleFunc: func() nsgocore.Style {
						_ = hud.OverlayTransformRev.Get()
						bx, by, bw, _, ok := engine.SelectionBoundsWorld()
						if !ok {
							return nsgocore.Style{Display: nsgocore.DisplayNone}
						}
						cam := engine.Camera()
						zoom := clampZoom(cam.Zoom)
						centerX := (bx + bw*0.5 - cam.X) * zoom
						topEdge := (by - cam.Y) * zoom
						barW := 430.0
						left := max(16.0, min(engine.viewportW-barW-16.0, centerX-barW*0.5))
						top := max(14.0, min(engine.viewportH-120.0, topEdge-52.0))
						return nsgocore.Style{
							Left:        nsgocore.Pt(nsgocore.Points(left)),
							Top:         nsgocore.Pt(nsgocore.Points(top)),
							Background:  colors.Surface(),
							BorderColor: colors.Border(),
						}
					},
					Children: children,
				}
			}

			selID := sel[0]
			nd, ok := engine.NodeByID(selID)
			if !ok {
				return nil
			}
			isSubjectNode := nd.Kind == core.CanvasNodeKindSubject
			if !isSubjectNode && !engine.CanDrawEditNode(selID) {
				return nil
			}

			isImageNode := nd.Kind == core.CanvasNodeKindItem && nd.ItemID != ""
			var actions []nsgocore.Node
			if isSubjectNode {
				actions = []nsgocore.Node{
					floatActionBtn("canvas-subject-bar-add", tr.T("canvas.subjectAddAsset"), icons.Plus, true, func() {
						picker.showForSubject(ws, selID)
					}),
					floatActionBtn("canvas-op-ref", tr.T("canvas.img2img"), icons.ImagePlus, false, func() {
						engine.AddSelectedAsAIRefs()
					}),
				}
			} else if isImageNode {
				outpaintPopover := base.Popover{
					TestID:       "canvas-outpaint-popover",
					Open:         hud.OutpaintMenuOpen.Get,
					Placement:    nsgocore.PlaceBottom,
					Align:        nsgocore.AlignCenter,
					Offset:       6,
					Margin:       8,
					OnOpenChange: func(v bool, _ base.Reason) { hud.OutpaintMenuOpen.Set(v) },
					Style:        nsgocore.Style{CornerRadius: 7},
					PopupStyle: nsgocore.Style{
						Width:           nsgocore.Pt(156),
						Padding:         nsgocore.All(6),
						CornerRadius:    10,
						BorderWidth:     1,
						Gap:             2,
						TransformOrigin: selOrigin,
						Transition:      selTr,
					},
					PopupStyleFunc: func() nsgocore.Style {
						t, o, _, _ := overlayPopupMotion(cx, host, ws, nsgocore.PlaceBottom, nsgocore.AlignCenter)
						ps := overlayPopupStyle(cx, host, ws, 10)
						ps.TransformOrigin = o
						ps.Transition = t
						return ps
					},
					StartingStyle: selStart,
					EndingStyle:   selEnd,
					Trigger: nsgocore.View{
						TestID: "canvas-op-outpaint",
						Label:  tr.T("canvas.opOutpaint"),
						Style: nsgocore.Style{
							Height:       nsgocore.Pt(28),
							Padding:      nsgocore.Symmetric(0, 9),
							CornerRadius: 7,
							Direction:    nsgocore.Row,
							AlignItems:   nsgocore.AlignCenter,
							Gap:          4,
						},
						StyleFunc: func() nsgocore.Style {
							if hud.OutpaintMenuOpen.Get() {
								return nsgocore.Style{Background: colors.Pressed()}
							}
							return nsgocore.Style{
								Background: nsgocore.Transparent,
								Hover:      &nsgocore.Style{Background: colors.Hover()},
							}
						},
						Children: []nsgocore.Node{
							icons.Node(icons.Maximize, 13.5, colors.Text),
							ui.Text(tr.T("canvas.opOutpaint"), 12, ui.Medium, colors.Text),
						},
					},
					Children: []nsgocore.Node{
						popoverMenuRow("canvas-outpaint-expand", tr.T("canvas.outpaintExpand15"), func() {
							hud.OutpaintMenuOpen.Set(false)
							engine.TriggerSingleImageOperation(tr, selID, core.AIImageOpOutpaint, "expand")
						}),
						popoverMenuRow("canvas-outpaint-16-9", tr.T("canvas.outpaint169"), func() {
							hud.OutpaintMenuOpen.Set(false)
							engine.TriggerSingleImageOperation(tr, selID, core.AIImageOpOutpaint, "16:9")
						}),
						popoverMenuRow("canvas-outpaint-9-16", tr.T("canvas.outpaint916"), func() {
							hud.OutpaintMenuOpen.Set(false)
							engine.TriggerSingleImageOperation(tr, selID, core.AIImageOpOutpaint, "9:16")
						}),
						popoverMenuRow("canvas-outpaint-1-1", tr.T("canvas.outpaint11"), func() {
							hud.OutpaintMenuOpen.Set(false)
							engine.TriggerSingleImageOperation(tr, selID, core.AIImageOpOutpaint, "1:1")
						}),
					},
				}

				actions = []nsgocore.Node{
					floatActionBtn("canvas-edit-node-btn", tr.T("canvas.editDraw"), icons.Brush, true, func() {
						engine.OpenDrawEditor(selID)
					}),
					outpaintPopover,
					floatActionBtn("canvas-op-upscale", tr.T("canvas.opUpscale"), icons.Sparkles, false, func() {
						engine.TriggerSingleImageOperation(tr, selID, core.AIImageOpUpscale, "")
					}),
					floatActionBtn("canvas-op-cutout", tr.T("canvas.opCutout"), icons.Layers, false, func() {
						engine.TriggerSingleImageOperation(tr, selID, core.AIImageOpCutout, "")
					}),
					nsgocore.View{
						Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(16), Margin: nsgocore.Symmetric(0, 2)},
						StyleFunc: ui.Filled(colors.Border),
					},
					floatActionBtn("canvas-op-ref", tr.T("canvas.img2img"), icons.ImagePlus, false, func() {
						engine.AddSelectedAsAIRefs()
					}),
					appui.GhostIconButton("canvas-op-preview", icons.Eye, tr.T("contextMenu.fullPreview"), 26, func() {
						if it, found := ws.CanvasItemByID(nd.ItemID); found {
							ws.activeItem.Set(&it)
							ws.OpenPreview(nd.ItemID)
						}
					}),
				}
			} else {
				actions = []nsgocore.Node{
					floatActionBtn("canvas-edit-node-btn", tr.T("canvas.editDraw"), icons.Brush, true, func() {
						engine.OpenDrawEditor(selID)
					}),
					floatActionBtn("canvas-op-ref", tr.T("canvas.img2img"), icons.ImagePlus, false, func() {
						engine.AddSelectedAsAIRefs()
					}),
				}
			}

			return nsgocore.View{
				TestID: "canvas-single-selection-bar",
				Style: nsgocore.Style{
					Position:     nsgocore.Absolute,
					ZIndex:       25,
					Height:       nsgocore.Pt(38),
					Padding:      nsgocore.Symmetric(0, 6),
					CornerRadius: 11,
					BorderWidth:  1,
					Direction:    nsgocore.Row,
					AlignItems:   nsgocore.AlignCenter,
					Gap:          3,
					Shadows: []nsgocore.BoxShadow{
						{Offset: nsgocore.Point{Y: 6}, Blur: 18, Color: ui.Black(0.24)},
					},
				},
				StyleFunc: func() nsgocore.Style {
					_ = hud.OverlayTransformRev.Get()
					cur, found := engine.NodeByID(selID)
					if !found {
						return nsgocore.Style{Display: nsgocore.DisplayNone}
					}
					cam := engine.Camera()
					zoom := clampZoom(cam.Zoom)
					centerX := (cur.X + cur.W*0.5 - cam.X) * zoom
					topEdge := (cur.Y - cam.Y) * zoom
					barW := 420.0
					if !isImageNode {
						barW = 200.0
					}
					left := max(16.0, min(engine.viewportW-barW-16.0, centerX-barW*0.5))
					top := max(14.0, min(engine.viewportH-120.0, topEdge-52.0))
					return nsgocore.Style{
						Left:        nsgocore.Pt(nsgocore.Points(left)),
						Top:         nsgocore.Pt(nsgocore.Points(top)),
						Background:  colors.Surface(),
						BorderColor: colors.Border(),
					}
				},
				Children: actions,
			}
		})

		linkAddMenu := nsgocore.Show{
			When: func() bool {
				return hud.PendingLinkMenu.Get() != nil && hud.EditingDrawNodeID.Get() == ""
			},
			Then: func(*nsgocore.Scope) nsgocore.Node {
				menuItem := func(testID, label string, icon func() *icons.Icon, onPress func()) nsgocore.Node {
					return nsgocore.View{
						TestID: testID,
						Style: nsgocore.Style{
							Direction:    nsgocore.Row,
							AlignItems:   nsgocore.AlignCenter,
							Gap:          8,
							Height:       nsgocore.Pt(32),
							Padding:      nsgocore.Symmetric(0, 10),
							CornerRadius: 7,
						},
						StyleFunc: func() nsgocore.Style {
							return nsgocore.Style{Hover: &nsgocore.Style{Background: colors.Hover()}}
						},
						OnPress: func(nsgocore.PressEvent) { onPress() },
						Children: []nsgocore.Node{
							icons.Node(icon, 14, colors.Muted),
							ui.Text(label, 12.5, ui.Medium, colors.Text),
						},
					}
				}
				return nsgocore.View{
					TestID: "canvas-link-add-menu",
					Style: nsgocore.Style{
						Position:     nsgocore.Absolute,
						ZIndex:       35,
						Width:        nsgocore.Pt(164),
						Padding:      nsgocore.All(6),
						CornerRadius: 10,
						BorderWidth:  1,
						Gap:          2,
					},
					StyleFunc: func() nsgocore.Style {
						_ = hud.OverlayTransformRev.Get()
						pm := hud.PendingLinkMenu.Get()
						var left, top float64 = 16, 16
						if pm != nil {
							sx, sy := engine.WorldToScreen(pm.WorldX, pm.WorldY)
							left = max(12, min(engine.viewportW-176, sx+8))
							top = max(12, min(engine.viewportH-160, sy-16))
						}
						return nsgocore.Style{
							Left:        nsgocore.Pt(nsgocore.Points(left)),
							Top:         nsgocore.Pt(nsgocore.Points(top)),
							Background:  colors.Surface(),
							BorderColor: colors.Border(),
						}
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							Style: nsgocore.Style{Padding: nsgocore.Symmetric(4, 10)},
							Children: []nsgocore.Node{
								ui.Text(tr.T("canvas.linkAddNodeTitle"), 11, ui.Medium, colors.Faint),
							},
						},
						menuItem("canvas-link-add-text", tr.T("canvas.dockText"), icons.FileText, func() {
							pm := hud.PendingLinkMenu.GetUntracked()
							if pm == nil {
								return
							}
							engine.AddTextNodeAt(tr.T("canvas.textNodeTitle"), "", pm.FromNodeID, pm.FromSide, pm.WorldX, pm.WorldY)
						}),
						menuItem("canvas-link-add-subject", tr.T("canvas.dockSubject"), icons.Tag, func() {
							pm := hud.PendingLinkMenu.GetUntracked()
							if pm == nil {
								return
							}
							engine.AddSubjectNodeAt(tr.T("canvas.subjectNodeTitle"), pm.FromNodeID, pm.FromSide, pm.WorldX, pm.WorldY)
						}),
						menuItem("canvas-link-add-board", tr.T("canvas.dockBoard"), icons.Frame, func() {
							pm := hud.PendingLinkMenu.GetUntracked()
							if pm == nil {
								return
							}
							engine.AddBoardNodeAt(tr.T("canvas.boardNodeTitle"), pm.FromNodeID, pm.FromSide, pm.WorldX, pm.WorldY)
						}),
						menuItem("canvas-link-add-image", tr.T("canvas.dockLibrary"), icons.Image, func() {
							engine.ClearPendingLinkMenu()
							picker.show(ws)
						}),
					},
				}
			},
		}

		hudContainer := nsgocore.View{
			PointerEvents: nsgocore.PointerEventsBoxNone,
			Style: nsgocore.Style{
				Position:       nsgocore.Absolute,
				Left:           nsgocore.Pt(0),
				Right:          nsgocore.Pt(0),
				Bottom:         nsgocore.Pt(16),
				ZIndex:         20,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyEnd,
				Gap:            8,
			},
			Children: []nsgocore.Node{aiBar, brushSubbar, toolbar},
		}

		dropHighlightOverlay := nsgocore.Show{
			When: canvasDropOver.Get,
			Then: func(*nsgocore.Scope) nsgocore.Node {
				return nsgocore.View{
					PointerEvents: nsgocore.PointerEventsNone,
					Style: nsgocore.Style{
						Position:    nsgocore.Absolute,
						Left:        nsgocore.Pt(0),
						Top:         nsgocore.Pt(0),
						Right:       nsgocore.Pt(0),
						Bottom:      nsgocore.Pt(0),
						ZIndex:      40,
						BorderWidth: 2,
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{BorderColor: colors.Accent()}
					},
				}
			},
		}

		return nsgocore.View{
			TestID:          "canvas-stage",
			Style:           ui.FillRest.Merge(nsgocore.Style{Overflow: nsgocore.Hidden}),
			OnFileDragEnter: func() { canvasDropOver.Set(true) },
			OnFileDragLeave: func() { canvasDropOver.Set(false) },
			OnFileDrop:      handleCanvasFileDrop,
			Desktop: nsgocore.DesktopViewProps{
				DropValueTypes:   []string{appui.DragTypeItems},
				DropValueActions: nsgocore.DragActionMove | nsgocore.DragActionCopy | nsgocore.DragActionLink,
				OnValueDragEnter: func(ev nsgocore.ValueDropEvent) {
					canvasDropOver.Set(len(appui.DecodeItemDragEvent(ev)) > 0)
				},
				OnValueDragMove: func(ev nsgocore.ValueDropEvent) {
					canvasDropOver.Set(len(appui.DecodeItemDragEvent(ev)) > 0)
				},
				OnValueDragLeave: func(nsgocore.ValueDropEvent) { canvasDropOver.Set(false) },
				OnValueDrop:      handleCanvasItemDrop,
			},
			OnLayout: engine.HandleLayout,
			Children: []nsgocore.Node{
				renderLayer,
				worldOverlayLayer,
				nsgocore.View{
					TestID:        "canvas-tools-layer",
					PointerEvents: nsgocore.PointerEventsBoxNone,
					Style: nsgocore.Style{
						Position: nsgocore.Absolute,
						Left:     nsgocore.Pt(0),
						Top:      nsgocore.Pt(0),
						Right:    nsgocore.Pt(0),
						Bottom:   nsgocore.Pt(0),
						ZIndex:   20,
					},
					Children: []nsgocore.Node{
						emptyHint,
						leftCreationDock,
						floatingNodeEditBtn,
						linkAddMenu,
						hudContainer,
						dropHighlightOverlay,
					},
				},
				renderCanvasDrawModal(cx, host, ws, engine, tr),
			},
		}
	})
}
