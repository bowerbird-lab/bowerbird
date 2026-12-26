package nsapp

import (
	"fmt"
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
	id        string
	kind      string
	mediaType string
	label     string
	status    string
	errMsg    string
	prompt    string
}

const textNodeSkeletonZoom = 0.45

func textNodeUsesSkeleton(zoom float64) bool {
	return zoom < textNodeSkeletonZoom
}

func renderCanvasOverlayNodeInner(cx *nsgocore.Scope, engine *CanvasEngine, tr *i18n.Bundle, colors ui.Colors, key canvasNodeContentKey, item func() core.CanvasNode) nsgocore.Node {
	hud := engine.HUD()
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
									OnPinch: func(ev nsgocore.GestureEvent) {
										n, ok := engine.NodeByID(nodeID)
										if !ok {
											return
										}
										sx, sy := engine.WorldToScreen(n.X, n.Y)
										ev.Position.X = nsgocore.Points(sx) + ev.Position.X
										ev.Position.Y = nsgocore.Points(sy) + ev.Position.Y
										engine.HandlePinch(ev)
									},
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
		return nsgocore.View{
			PointerEvents: nsgocore.PointerEventsNone,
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
				icons.Node(icons.Sparkles, 24, colors.Accent),
				ui.Text(tr.T("canvas.aiGenerating"), 12, ui.Semibold, colors.Text),
				nsgocore.Text{
					Content:   key.prompt,
					MaxLines:  3,
					Style:     nsgocore.Style{FontSize: 10.5, TextAlign: nsgocore.TextAlignCenter},
					StyleFunc: ui.Colored(colors.Muted),
				},
			},
		}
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
		TestID:          "canvas-gpu-surface",
		RetainResources: true,
		FramesInFlight:  2,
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
		OnPinch:      engine.HandlePinch,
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

func renderCanvasWorldOverlayLayer(cx *nsgocore.Scope, engine *CanvasEngine, tr *i18n.Bundle, colors ui.Colors) nsgocore.Node {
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
				hud.OverlayNodes.Get,
				func(n core.CanvasNode) string { return n.ID },
				func(cx *nsgocore.Scope, item func() core.CanvasNode, _ func() int) nsgocore.Node {
					initial := item()
					nodeID := initial.ID
					isMediaBadgeOnly := initial.Kind != core.CanvasNodeKindText &&
						initial.Status != core.CanvasNodeStatusGenerating &&
						initial.Status != core.CanvasNodeStatusError

					contentKey := nsgocore.NewMemo(cx, func() canvasNodeContentKey {
						n := item()
						return canvasNodeContentKey{
							id:        n.ID,
							kind:      n.Kind,
							mediaType: n.MediaType,
							label:     n.Label,
							status:    n.Status,
							errMsg:    n.Error,
							prompt:    n.Prompt,
						}
					})

					contentNode := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
						return renderCanvasOverlayNodeInner(cx, engine, tr, colors, contentKey.Get(), item)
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
	cx.Cleanup(engine.Dispose)
	picker := newCanvasPickerState(cx)

	cx.OnKey("v", func() {
		if hud.EditingDrawNodeID.GetUntracked() == "" {
			engine.SetTool(canvasToolSelect)
		}
	})
	cx.OnKey("h", func() {
		if hud.EditingDrawNodeID.GetUntracked() == "" {
			engine.SetTool(canvasToolPan)
		}
	})
	cx.OnKey("b", func() {
		if hud.EditingDrawNodeID.GetUntracked() == "" {
			engine.SetTool(canvasToolBrush)
		}
	})
	cx.OnKey("e", func() {
		if hud.EditingDrawNodeID.GetUntracked() == "" {
			engine.SetTool(canvasToolEraser)
		}
	})
	cx.OnKey("mod+z", func() {
		if hud.EditingDrawNodeID.GetUntracked() == "" {
			engine.Undo()
		}
	})
	cx.OnKey("mod+shift+z", func() {
		if hud.EditingDrawNodeID.GetUntracked() == "" {
			engine.Redo()
		}
	})
	cx.OnKey("mod+g", func() {
		if hud.EditingDrawNodeID.GetUntracked() == "" && len(engine.selectedIDs) >= 2 {
			engine.GroupSelected("")
		}
	})
	cx.OnKey("mod+shift+g", func() {
		if hud.EditingDrawNodeID.GetUntracked() == "" && engine.SelectionHasGroup() {
			engine.UngroupSelected()
		}
	})
	deleteSelected := func() {
		if hud.EditingDrawNodeID.GetUntracked() != "" {
			return
		}
		if len(engine.selectedIDs) > 0 {
			engine.RemoveNodes(engine.selectedIDs)
			return
		}
		if engine.selectedEdge != "" {
			engine.RemoveEdge(engine.selectedEdge)
		}
	}
	cx.OnKey("delete", deleteSelected)
	cx.OnKey("backspace", deleteSelected)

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
		cx.Effect(func() {
			_ = cx.Dark()
			renderer.MarkDirty()
		})

		renderLayer := renderCanvasRenderLayer(cx, ws, engine, renderer, tr, nodeContextMenu)
		worldOverlayLayer := renderCanvasWorldOverlayLayer(cx, engine, tr, colors)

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
			var availModels []string
			if ws != nil && ws.svc != nil {
				cfg := ws.svc.GetAIImageSettings()
				availModels = cfg.AvailableModels()
				if curM := strings.TrimSpace(hud.AIModel.GetUntracked()); curM == "" && cfg.Model != "" {
					hud.AIModel.Set(cfg.Model)
				}
			}
			modelOptions := make([]ui.Option[string], 0, len(availModels))
			for _, m := range availModels {
				modelOptions = append(modelOptions, ui.Option[string]{Value: m, Label: m})
			}

			sizeBtns := make([]nsgocore.Node, 0, len(canvasAISizes))
			for _, sz := range canvasAISizes {
				sizeVal := sz
				label := "1:1"
				switch sz {
				case "1024x1536":
					label = "2:3"
				case "1536x1024":
					label = "3:2"
				case "1536x1536":
					label = "1.5K"
				case "2048x2048":
					label = "2K"
				}
				sizeBtns = append(sizeBtns, nsgocore.View{
					TestID: "canvas-ai-size-" + sizeVal,
					Role:   nsgocore.RoleButton,
					OnPress: func(nsgocore.PressEvent) {
						hud.AISize.Set(sizeVal)
					},
					Style: nsgocore.Style{
						Height:         nsgocore.Pt(26),
						Padding:        nsgocore.Symmetric(0, 7),
						CornerRadius:   6,
						JustifyContent: nsgocore.JustifyCenter,
					},
					StyleFunc: func() nsgocore.Style {
						if hud.AISize.Get() == sizeVal {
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
							Style:   nsgocore.Style{FontSize: 11, FontWeight: ui.Medium},
							StyleFunc: func() nsgocore.Style {
								if hud.AISize.Get() == sizeVal {
									return nsgocore.Style{Color: colors.Accent()}
								}
								return nsgocore.Style{Color: colors.Muted()}
							},
						},
					},
				})
			}

			return nsgocore.View{
				TestID: "canvas-ai-bar",
				Style: nsgocore.Style{
					Width:        nsgocore.Pt(620),
					MaxWidth:     nsgocore.Pct(94),
					Padding:      nsgocore.All(10),
					CornerRadius: 12,
					BorderWidth:  1,
					Gap:          8,
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Border()}
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, JustifyContent: nsgocore.JustifySpaceBetween, Gap: 8},
						Children: []nsgocore.Node{
							nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
								refIDs := engine.EffectiveAIRefNodeIDsTracked()
								modeText := tr.T("canvas.aiModeText")
								if len(refIDs) > 1 {
									modeText = tr.Tf("canvas.aiModeMultiRef", map[string]any{"count": len(refIDs)})
								} else if len(refIDs) == 1 {
									if refNode, ok := engine.NodeByID(refIDs[0]); ok {
										if engine.StrokeCountForNode(refNode.ID) > 0 {
											modeText = tr.T("canvas.aiModeRefAnnotated")
										} else {
											modeText = tr.T("canvas.aiModeRef")
										}
									}
								}
								return nsgocore.View{
									Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 5},
									Children: []nsgocore.Node{
										icons.Node(icons.WandSparkles, 13, colors.Accent),
										ui.Text(modeText, 11.5, ui.Semibold, colors.Accent),
									},
								}
							}),
							nsgocore.View{
								Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
								Children: func() []nsgocore.Node {
									right := make([]nsgocore.Node, 0, len(sizeBtns)+3)
									if len(modelOptions) > 0 {
										right = append(right, nsgocore.View{
											Style: nsgocore.Style{Width: nsgocore.Pt(148)},
											Children: []nsgocore.Node{
												appui.StyledSelect(cx, appui.SelectSpec[string]{
													TestID:   "canvas-ai-model-select",
													Value:    hud.AIModel.Get,
													Options:  modelOptions,
													OnChange: hud.AIModel.Set,
												}),
											},
										})
									}
									right = append(right, sizeBtns...)
									right = append(right,
										nsgocore.View{
											Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(14), Margin: nsgocore.Symmetric(0, 3)},
											StyleFunc: ui.Filled(colors.Border),
										},
										appui.GhostIconButton("canvas-ai-bar-close", icons.X, tr.T("common.close"), 24, func() {
											hud.AIBarOpen.Set(false)
										}),
									)
									return right
								}(),
							},
						},
					},
					nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
						refIDs := engine.EffectiveAIRefNodeIDsTracked()
						explicit := hud.AIRefNodeIDs.Get()
						if len(refIDs) == 0 {
							return nil
						}
						chips := make([]nsgocore.Node, 0, len(refIDs)+1)
						for i, rid := range refIDs {
							id := rid
							label := tr.Tf("canvas.aiRefChipLabel", map[string]any{"index": i + 1})
							if nd, ok := engine.NodeByID(id); ok && strings.TrimSpace(nd.Label) != "" {
								r := []rune(strings.TrimSpace(nd.Label))
								if len(r) > 14 {
									label = string(r[:14]) + "…"
								} else {
									label = string(r)
								}
							}
							chips = append(chips, nsgocore.View{
								TestID: "canvas-ai-ref-chip-" + id,
								Style: nsgocore.Style{
									Direction:    nsgocore.Row,
									AlignItems:   nsgocore.AlignCenter,
									Gap:          4,
									Padding:      nsgocore.Symmetric(3, 7),
									CornerRadius: 999,
									BorderWidth:  1,
								},
								StyleFunc: func() nsgocore.Style {
									return nsgocore.Style{
										Background:  colors.Accent().Faded(0.12),
										BorderColor: colors.Accent().Faded(0.35),
									}
								},
								Children: []nsgocore.Node{
									icons.Node(icons.Image, 11, colors.Accent),
									ui.Text(label, 11, ui.Medium, colors.Text),
									nsgocore.Show{
										When: func() bool { return slices.Contains(explicit, id) },
										Then: func(*nsgocore.Scope) nsgocore.Node {
											return nsgocore.View{
												TestID: "canvas-ai-ref-remove-" + id,
												Role:   nsgocore.RoleButton,
												OnPress: func(nsgocore.PressEvent) {
													engine.RemoveAIRefNode(id)
												},
												Style: nsgocore.Style{
													Width:          nsgocore.Pt(14),
													Height:         nsgocore.Pt(14),
													CornerRadius:   7,
													AlignItems:     nsgocore.AlignCenter,
													JustifyContent: nsgocore.JustifyCenter,
												},
												Children: []nsgocore.Node{
													icons.Node(icons.X, 10, colors.Muted),
												},
											}
										},
									},
								},
							})
						}
						if len(explicit) > 0 {
							chips = append(chips, nsgocore.View{
								TestID: "canvas-ai-ref-clear",
								Role:   nsgocore.RoleButton,
								OnPress: func(nsgocore.PressEvent) {
									engine.SetAIRefNodes(nil)
								},
								Style: nsgocore.Style{
									Padding:      nsgocore.Symmetric(3, 7),
									CornerRadius: 999,
								},
								StyleFunc: func() nsgocore.Style {
									return nsgocore.Style{Hover: &nsgocore.Style{Background: colors.Hover()}}
								},
								Children: []nsgocore.Node{
									ui.Text(tr.T("canvas.aiClearRefs"), 11, ui.Regular, colors.Muted),
								},
							})
						}
						return nsgocore.View{
							TestID: "canvas-ai-ref-row",
							Style: nsgocore.Style{
								Direction:  nsgocore.Row,
								AlignItems: nsgocore.AlignCenter,
								Wrap:       nsgocore.Wrap,
								Gap:        5,
							},
							Children: chips,
						}
					}),
					nsgocore.View{
						Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
						Children: []nsgocore.Node{
							nsgocore.View{
								Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
								Children: []nsgocore.Node{
									appui.Input(appui.InputSpec{
										TestID:      "canvas-ai-prompt",
										Placeholder: tr.T("canvas.aiPromptPlaceholder"),
										Value:       hud.AIPrompt.Get,
										OnChange:    hud.AIPrompt.Set,
										OnSubmit: func(string) {
											engine.TriggerAIGenerate(tr, "")
										},
									}),
								},
							},
							appui.PrimaryButton("canvas-ai-generate-btn", tr.T("canvas.aiGenerateBtn"), icons.Send, func() {
								engine.TriggerAIGenerate(tr, "")
							}),
						},
					},
				},
			}
		})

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
				nsgocore.View{
					TestID: "canvas-picker-toggle",
					Label:  tr.T("canvas.pickerOpen"),
					Role:   nsgocore.RoleButton,
					OnPress: func(nsgocore.PressEvent) {
						picker.toggle(ws)
					},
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
				hasRefCapable := false
				for _, id := range sel {
					if nd, ok := engine.NodeByID(id); ok && engine.isAIRefCapableNode(nd) {
						hasRefCapable = true
						break
					}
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
			if !engine.CanDrawEditNode(selID) {
				return nil
			}
			nd, ok := engine.NodeByID(selID)
			if !ok {
				return nil
			}

			isImageNode := nd.Kind == core.CanvasNodeKindItem && nd.ItemID != ""
			var actions []nsgocore.Node
			if isImageNode {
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
					floatActionBtn("canvas-edit-node-btn", tr.T("canvas.smartEdit"), icons.WandSparkles, true, func() {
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
			TestID: "canvas-stage",
			Style:  ui.FillRest.Merge(nsgocore.Style{Overflow: nsgocore.Hidden}),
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
						renderCanvasAssetPicker(cx, host, ws, picker, tr),
						hudContainer,
						dropHighlightOverlay,
					},
				},
				renderCanvasDrawModal(cx, host, ws, engine, tr),
			},
		}
	})
}
