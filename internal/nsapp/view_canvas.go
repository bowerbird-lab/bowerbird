package nsapp

import (
	"fmt"
	"math"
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

var textNodeTopLeftOrigin = nsgocore.ObjectPosition{
	X: nsgocore.PositionAxis{Offset: nsgocore.Pct(0)},
	Y: nsgocore.PositionAxis{Offset: nsgocore.Pct(0)},
}

func textNodeUsesSkeleton(zoom float64) bool {
	return zoom < textNodeSkeletonZoom
}

func renderCanvasOverlayNodeInner(cx *nsgocore.Scope, ctrl *canvasController, tr *i18n.Bundle, colors ui.Colors, key canvasNodeContentKey, item func() core.CanvasNode) nsgocore.Node {
	if key.kind == core.CanvasNodeKindText {
		nodeID := key.id
		label := key.label
		if label == "" {
			label = tr.T("canvas.textNodeTitle")
		}
		showSkeleton := nsgocore.NewMemo(cx, func() bool {
			if ctrl.editingTextNodeID.Get() == nodeID {
				return false
			}
			return textNodeUsesSkeleton(clampZoom(ctrl.cameraSig.Get().Zoom))
		})
		skeletonBar := func(widthPct float32) nsgocore.Node {
			return nsgocore.View{
				PointerEvents: nsgocore.PointerEventsNone,
				Style: nsgocore.Style{
					Width:        nsgocore.Pct(widthPct),
					Height:       nsgocore.Pt(8),
					CornerRadius: 999,
					Opacity:      nsgocore.Alpha(0.55),
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{Background: colors.Faint()}
				},
			}
		}
		worldScaledStyle := func() nsgocore.Style {
			n := item()
			zoom := clampZoom(ctrl.cameraSig.Get().Zoom)
			return nsgocore.Style{
				Width:      nsgocore.Pt(nsgocore.Points(max(1.0, n.W))),
				Height:     nsgocore.Pt(nsgocore.Points(max(1.0, n.H))),
				Background: colors.Surface(),
				Transform:  nsgocore.Transform{Scale: float32(zoom)},
			}
		}
		return nsgocore.Show{
			When: showSkeleton.Get,
			Then: func(*nsgocore.Scope) nsgocore.Node {
				return nsgocore.View{
					TestID:        "canvas-text-skeleton-" + nodeID,
					PointerEvents: nsgocore.PointerEventsNone,
					Style: nsgocore.Style{
						Position:        nsgocore.Absolute,
						Left:            nsgocore.Pt(0),
						Top:             nsgocore.Pt(0),
						Direction:       nsgocore.Column,
						Padding:         nsgocore.All(22),
						Gap:             14,
						Overflow:        nsgocore.Hidden,
						TransformOrigin: textNodeTopLeftOrigin,
					},
					StyleFunc: worldScaledStyle,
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
						Position:        nsgocore.Absolute,
						Left:            nsgocore.Pt(0),
						Top:             nsgocore.Pt(0),
						Direction:       nsgocore.Column,
						Overflow:        nsgocore.Hidden,
						TransformOrigin: textNodeTopLeftOrigin,
					},
					StyleFunc: worldScaledStyle,
					Children: []nsgocore.Node{
						nsgocore.View{
							PointerEvents: nsgocore.PointerEventsNone,
							Style: nsgocore.Style{
								Direction:  nsgocore.Row,
								AlignItems: nsgocore.AlignCenter,
								Gap:        6,
								Padding:    nsgocore.Symmetric(7, 10),
								Overflow:   nsgocore.Hidden,
							},
							Children: []nsgocore.Node{
								icons.Node(icons.FileText, 12, colors.Muted),
								nsgocore.Text{
									Content:   label,
									MaxLines:  1,
									Style:     nsgocore.Style{FontSize: 11.5, FontWeight: ui.Medium},
									StyleFunc: ui.Colored(colors.Muted),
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
								return ctrl.editingTextNodeID.Get() == nodeID
							},
							Then: func(*nsgocore.Scope) nsgocore.Node {
								return nsgocore.View{
									Style: nsgocore.Style{
										FlexGrow:  1,
										MinHeight: nsgocore.Pt(0),
										Padding:   nsgocore.All(8),
									},
									OnPinch: func(ev nsgocore.GestureEvent) {
										n := item()
										zoom := clampZoom(ctrl.cameraSig.GetUntracked().Zoom)
										sx, sy := ctrl.worldToScreen(n.X, n.Y)
										ev.Position.X = nsgocore.Points(sx) + ev.Position.X*nsgocore.Points(zoom)
										ev.Position.Y = nsgocore.Points(sy) + ev.Position.Y*nsgocore.Points(zoom)
										ctrl.HandlePinch(ev)
									},
									OnWheel: func(ev nsgocore.WheelEvent) {
										n := item()
										zoom := clampZoom(ctrl.cameraSig.GetUntracked().Zoom)
										sx, sy := ctrl.worldToScreen(n.X, n.Y)
										ev.Position.X = nsgocore.Points(sx) + ev.Position.X*nsgocore.Points(zoom)
										ev.Position.Y = nsgocore.Points(sy) + ev.Position.Y*nsgocore.Points(zoom)
										ctrl.HandleWheel(ev)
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
												ctrl.UpdateNodeText(nodeID, v)
											},
											OnBlur: func() {
												if ctrl.editingTextNodeID.GetUntracked() == nodeID {
													ctrl.editingTextNodeID.Set("")
												}
											},
											Style: nsgocore.Style{
												Width:      nsgocore.Pct(100),
												Height:     nsgocore.Pct(100),
												FontSize:   12.5,
												Background: nsgocore.Transparent,
											},
											StyleFunc: func() nsgocore.Style {
												return nsgocore.Style{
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
										Padding:   nsgocore.All(10),
										Overflow:  nsgocore.Hidden,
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
											Style: nsgocore.Style{FontSize: 12.5},
											StyleFunc: func() nsgocore.Style {
												if strings.TrimSpace(item().Text) == "" {
													return nsgocore.Style{Color: colors.Faint()}
												}
												return nsgocore.Style{Color: colors.Text()}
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
							ctrl.TriggerAIGenerate(tr, nodeID)
						}),
						appui.SmallButton(ui.ButtonOutline, "canvas-ai-dismiss-"+nodeID, tr.T("canvas.aiDismiss"), icons.X, func() {
							ctrl.RemoveNodes([]string{nodeID})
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

func renderCanvasView(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	ctrl := newCanvasController(cx, ws)
	cx.Cleanup(ctrl.Dispose)
	picker := newCanvasPickerState(cx)

	cx.OnKey("v", func() {
		if ctrl.editingDrawNodeID.GetUntracked() == "" {
			ctrl.SetTool(canvasToolSelect)
		}
	})
	cx.OnKey("h", func() {
		if ctrl.editingDrawNodeID.GetUntracked() == "" {
			ctrl.SetTool(canvasToolPan)
		}
	})
	cx.OnKey("b", func() {
		if ctrl.editingDrawNodeID.GetUntracked() == "" {
			ctrl.SetTool(canvasToolBrush)
		}
	})
	cx.OnKey("e", func() {
		if ctrl.editingDrawNodeID.GetUntracked() == "" {
			ctrl.SetTool(canvasToolEraser)
		}
	})
	cx.OnKey("mod+z", func() {
		if ctrl.editingDrawNodeID.GetUntracked() == "" {
			ctrl.Undo()
		}
	})
	cx.OnKey("mod+shift+z", func() {
		if ctrl.editingDrawNodeID.GetUntracked() == "" {
			ctrl.Redo()
		}
	})
	deleteSelected := func() {
		if ctrl.editingDrawNodeID.GetUntracked() != "" {
			return
		}
		if sel := ctrl.selectedIDs.GetUntracked(); len(sel) > 0 {
			ctrl.RemoveNodes(sel)
			return
		}
		if edgeID := ctrl.selectedEdgeID.GetUntracked(); edgeID != "" {
			ctrl.RemoveEdge(edgeID)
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
			ctrl.finishInteraction()
			wx, wy := ctrl.screenToWorld(float64(ev.Position.X), float64(ev.Position.Y))
			ws.AddItemsToCanvasAt(activeID, ids, wx, wy)
		}
		handleCanvasFileDrop := func(uris []string) {
			canvasDropOver.Set(false)
			if len(uris) == 0 {
				return
			}
			ctrl.finishInteraction()
			ws.HandleDrop(uris, nil, ws.CurrentDropDestination(), func(res core.CommitIngestResult) {
				ids := make([]string, 0, len(res.ImportedItems))
				for _, it := range res.ImportedItems {
					if it.ID != "" {
						ids = append(ids, it.ID)
					}
				}
				if len(ids) > 0 {
					wx, wy := ctrl.screenToWorld(ctrl.viewportW*0.5, ctrl.viewportH*0.5)
					ws.AddItemsToCanvasAt(activeID, ids, wx, wy)
				}
			})
		}

		nodeContextMenu := func(n core.CanvasNode) []desktop.MenuItem {
			items := []desktop.MenuItem{}
			if ctrl.CanDrawEditNode(n.ID) {
				items = append(items, desktop.MenuItem{
					Label: tr.T("canvas.editDraw"),
					OnSelect: func() {
						ctrl.OpenDrawEditor(n.ID)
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
						ctrl.selectedIDs.Set([]string{n.ID})
						ctrl.aiBarOpen.Set(true)
					},
				})
				items = append(items, desktop.MenuItem{Separator: true})
			}
			items = append(items,
				desktop.MenuItem{
					Label: tr.T("canvas.addNextTextNode"),
					OnSelect: func() {
						ctrl.AddTextNode(tr.T("canvas.textNodeTitle"), "", n.ID)
					},
				},
				desktop.MenuItem{
					Label: tr.T("canvas.addNextBoardNode"),
					OnSelect: func() {
						ctrl.AddBoardNode(tr.T("canvas.boardNodeTitle"), n.ID)
					},
				},
				desktop.MenuItem{
					Label: tr.T("canvas.bringToFront"),
					OnSelect: func() {
						ctrl.ReorderNode(n.ID, true)
					},
				},
				desktop.MenuItem{
					Label: tr.T("canvas.sendToBack"),
					OnSelect: func() {
						ctrl.ReorderNode(n.ID, false)
					},
				},
			)
			if ctrl.nodeHasEdges(n.ID) {
				items = append(items, desktop.MenuItem{
					Label: tr.T("canvas.clearNodeLinks"),
					OnSelect: func() {
						ctrl.ClearNodeEdges(n.ID)
					},
				})
			}
			if ctrl.strokeCountForNode(n.ID) > 0 {
				items = append(items, desktop.MenuItem{
					Label: tr.T("canvas.clearImageStrokes"),
					OnSelect: func() {
						ctrl.ClearNodeStrokes(n.ID)
					},
				})
			}
			items = append(items,
				desktop.MenuItem{Separator: true},
				desktop.MenuItem{
					Label: tr.T("canvas.removeFromCanvas"),
					OnSelect: func() {
						ctrl.RemoveNodes([]string{n.ID})
					},
				},
			)
			return items
		}

		gpuRenderer := newCanvasGPURenderer(cx, ws, ctrl, colors)
		cx.Effect(func() {
			_ = cx.Dark()
			gpuRenderer.MarkDirty()
		})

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
			OnReady:      gpuRenderer.OnReady,
			OnResize:     gpuRenderer.OnResize,
			OnDeviceLost: gpuRenderer.OnDeviceLost,
			OnFrame:      gpuRenderer.OnFrame,
		})

		overlayNodes := func() []core.CanvasNode {
			all := ctrl.nodesSig.Get()
			var out []core.CanvasNode
			for _, n := range all {
				if n.Kind == core.CanvasNodeKindText ||
					n.Status == core.CanvasNodeStatusGenerating ||
					n.Status == core.CanvasNodeStatusError ||
					n.MediaType == "video" ||
					n.MediaType == "audio" {
					out = append(out, n)
				}
			}
			return out
		}

		overlayNodesLayer := nsgocore.View{
			PointerEvents: nsgocore.PointerEventsBoxNone,
			Style: nsgocore.Style{
				Position: nsgocore.Absolute,
				Left:     nsgocore.Pt(0),
				Top:      nsgocore.Pt(0),
				Right:    nsgocore.Pt(0),
				Bottom:   nsgocore.Pt(0),
			},
			Children: []nsgocore.Node{
				nsgocore.Each(
					overlayNodes,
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
							return renderCanvasOverlayNodeInner(cx, ctrl, tr, colors, contentKey.Get(), item)
						})

						return nsgocore.View{
							TestID:        "canvas-node-" + nodeID,
							PointerEvents: nsgocore.PointerEventsBoxNone,
							Style: nsgocore.Style{
								Position:     nsgocore.Absolute,
								CornerRadius: 8,
							},
							StyleFunc: func() nsgocore.Style {
								n := item()
								cam := ctrl.cameraSig.Get()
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
									isSel := slices.Contains(ctrl.selectedIDs.Get(), nodeID)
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

		emptyHint := nsgocore.Show{
			When: ctrl.emptySig.Get,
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
					ctrl.arrangeOpen.Set(false)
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
			Open:         ctrl.arrangeOpen.Get,
			Placement:    nsgocore.PlaceTop,
			Align:        nsgocore.AlignCenter,
			Offset:       8,
			Margin:       8,
			OnOpenChange: func(v bool, _ base.Reason) { ctrl.arrangeOpen.Set(v) },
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
					if ctrl.arrangeOpen.Get() {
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
				arrangeMenuRow("canvas-arrange-rows", tr.T("canvas.arrangeRows"), func() { ctrl.Arrange("rows") }),
				arrangeMenuRow("canvas-arrange-grid", tr.T("canvas.arrangeGrid"), func() { ctrl.Arrange("grid") }),
				arrangeMenuRow("canvas-arrange-spread", tr.T("canvas.arrangeSpread"), func() { ctrl.Arrange("spread") }),
				arrangeMenuRow("canvas-arrange-compact", tr.T("canvas.arrangeCompact"), func() { ctrl.Arrange("compact") }),
				appui.HairlineDivider(cx, nsgocore.Symmetric(3, 4)),
				arrangeMenuRow("canvas-arrange-fit", tr.T("canvas.fitView"), func() { ctrl.FitToView() }),
			},
		}

		brushSubbar := nsgocore.Show{
			When: func() bool {
				t := ctrl.tool.Get()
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
						OnPress: func(nsgocore.PressEvent) { ctrl.SetBrushColor(colHex) },
						OnMouseDown: func(ev nsgocore.MouseButtonEvent) {
							if ev.Button == nsgocore.MouseButtonLeft {
								ctrl.SetBrushColor(colHex)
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
							if ctrl.brushColor.Get() == colHex {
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
									if ctrl.brushColor.Get() == colHex {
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
						OnPress: func(nsgocore.PressEvent) { ctrl.SetBrushWidth(wVal) },
						OnMouseDown: func(ev nsgocore.MouseButtonEvent) {
							if ev.Button == nsgocore.MouseButtonLeft {
								ctrl.SetBrushWidth(wVal)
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
							if ctrl.brushWidth.Get() == wVal {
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
							When: func() bool { return ctrl.tool.Get() == canvasToolBrush },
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
							ctrl.ClearAllStrokes()
						}),
					},
				}
			},
		}

		aiBar := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
			if !ctrl.aiBarOpen.Get() {
				return nil
			}
			sizeBtns := make([]nsgocore.Node, 0, len(canvasAISizes))
			for _, sz := range canvasAISizes {
				sizeVal := sz
				label := "1:1"
				if sz == "1024x1536" {
					label = "2:3"
				} else if sz == "1536x1024" {
					label = "3:2"
				}
				sizeBtns = append(sizeBtns, nsgocore.View{
					TestID: "canvas-ai-size-" + sizeVal,
					Role:   nsgocore.RoleButton,
					OnPress: func(nsgocore.PressEvent) {
						ctrl.aiSize.Set(sizeVal)
					},
					Style: nsgocore.Style{
						Height:         nsgocore.Pt(26),
						Padding:        nsgocore.Symmetric(0, 7),
						CornerRadius:   6,
						JustifyContent: nsgocore.JustifyCenter,
					},
					StyleFunc: func() nsgocore.Style {
						if ctrl.aiSize.Get() == sizeVal {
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
								if ctrl.aiSize.Get() == sizeVal {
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
					Width:        nsgocore.Pt(560),
					MaxWidth:     nsgocore.Pct(92),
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
								modeText := tr.T("canvas.aiModeText")
								_ = ctrl.strokesRev.Get()
								if selID := ctrl.singleSelectedIDTracked(); selID != "" {
									if refNode, _, ok := findCanvasNode(ctrl.nodesSig.Get(), selID); ok {
										if refNode.ItemID != "" {
											if ctrl.strokeCountForNode(refNode.ID) > 0 {
												modeText = tr.T("canvas.aiModeRefAnnotated")
											} else {
												modeText = tr.T("canvas.aiModeRef")
											}
										} else if refNode.Kind == core.CanvasNodeKindBoard && ctrl.strokeCountForNode(refNode.ID) > 0 {
											modeText = tr.T("canvas.aiModeRefAnnotated")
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
								Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 3},
								Children: append(sizeBtns,
									nsgocore.View{
										Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(14), Margin: nsgocore.Symmetric(0, 3)},
										StyleFunc: ui.Filled(colors.Border),
									},
									appui.GhostIconButton("canvas-ai-bar-close", icons.X, tr.T("common.close"), 24, func() {
										ctrl.aiBarOpen.Set(false)
									}),
								),
							},
						},
					},
					nsgocore.View{
						Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
						Children: []nsgocore.Node{
							nsgocore.View{
								Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
								Children: []nsgocore.Node{
									appui.Input(appui.InputSpec{
										TestID:      "canvas-ai-prompt",
										Placeholder: tr.T("canvas.aiPromptPlaceholder"),
										Value:       ctrl.aiPrompt.Get,
										OnChange:    ctrl.aiPrompt.Set,
										OnSubmit: func(string) {
											ctrl.TriggerAIGenerate(tr, "")
										},
									}),
								},
							},
							appui.PrimaryButton("canvas-ai-generate-btn", tr.T("canvas.aiGenerateBtn"), icons.Send, func() {
								ctrl.TriggerAIGenerate(tr, "")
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
				toolBtn("canvas-tool-select", tr.T("canvas.toolSelect"), icons.Cursor, func() bool { return ctrl.tool.Get() == canvasToolSelect }, func() { ctrl.SetTool(canvasToolSelect) }),
				toolBtn("canvas-tool-pan", tr.T("canvas.toolPan"), icons.Hand, func() bool { return ctrl.tool.Get() == canvasToolPan }, func() { ctrl.SetTool(canvasToolPan) }),
				toolBtn("canvas-tool-brush", tr.T("canvas.toolBrush"), icons.Brush, func() bool { return ctrl.tool.Get() == canvasToolBrush }, func() { ctrl.SetTool(canvasToolBrush) }),
				toolBtn("canvas-tool-eraser", tr.T("canvas.toolEraser"), icons.Eraser, func() bool { return ctrl.tool.Get() == canvasToolEraser }, func() { ctrl.SetTool(canvasToolEraser) }),
				nsgocore.View{
					Style:     nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(18), Margin: nsgocore.Symmetric(0, 4)},
					StyleFunc: ui.Filled(colors.Border),
				},
				toolBtn("canvas-undo", tr.T("canvas.undo"), icons.Undo, nil, func() { ctrl.Undo() }),
				toolBtn("canvas-redo", tr.T("canvas.redo"), icons.Redo, nil, func() { ctrl.Redo() }),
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
					ctrl.ZoomAround(ctrl.viewportW*0.5, ctrl.viewportH*0.5, 0.85, true)
				}),
				nsgocore.View{
					TestID: "canvas-zoom-reset",
					Role:   nsgocore.RoleButton,
					OnPress: func(nsgocore.PressEvent) {
						curZoom := clampZoom(ctrl.cameraSig.GetUntracked().Zoom)
						ctrl.ZoomAround(ctrl.viewportW*0.5, ctrl.viewportH*0.5, 1.0/curZoom, true)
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
								return fmt.Sprintf("%d%%", int(math.Round(clampZoom(ctrl.cameraSig.Get().Zoom)*100)))
							},
							Style:     nsgocore.Style{FontSize: 11.5, FontWeight: ui.Medium},
							StyleFunc: ui.Colored(colors.Text),
						},
					},
				},
				toolBtn("canvas-zoom-in", tr.T("zoom.zoomIn"), icons.Plus, nil, func() {
					ctrl.ZoomAround(ctrl.viewportW*0.5, ctrl.viewportH*0.5, 1.18, true)
				}),
				toolBtn("canvas-fit", tr.T("canvas.fitView"), icons.Maximize, nil, func() {
					ctrl.FitToView()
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
						ctrl.aiBarOpen.Set(!ctrl.aiBarOpen.GetUntracked())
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
						if ctrl.aiBarOpen.Get() {
							return nsgocore.Style{Background: colors.Accent()}
						}
						return nsgocore.Style{
							Background: colors.Accent().Faded(0.14),
							Hover:      &nsgocore.Style{Background: colors.Accent().Faded(0.24)},
						}
					},
					Children: []nsgocore.Node{
						icons.Node(icons.Sparkles, 14, func() nsgocore.Color {
							if ctrl.aiBarOpen.Get() {
								return nsgocore.Color(0xFFFFFFFF)
							}
							return colors.Accent()
						}),
						nsgocore.Text{
							Content: tr.T("canvas.aiGenerate"),
							Style:   nsgocore.Style{FontSize: 12, FontWeight: ui.Semibold},
							StyleFunc: func() nsgocore.Style {
								if ctrl.aiBarOpen.Get() {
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
					ctrl.AddTextNode(tr.T("canvas.textNodeTitle"), "", "")
				}),
				dockBtn("canvas-dock-add-board", tr.T("canvas.dockBoard"), icons.Frame, func() {
					ctrl.AddBoardNode(tr.T("canvas.boardNodeTitle"), "")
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

		floatingNodeEditBtn := nsgocore.Show{
			When: func() bool {
				if ctrl.editingDrawNodeID.Get() != "" {
					return false
				}
				return ctrl.CanDrawEditNode(ctrl.singleSelectedIDTracked())
			},
			Then: func(*nsgocore.Scope) nsgocore.Node {
				return nsgocore.View{
					TestID:  "canvas-edit-node-btn",
					Label:   tr.T("canvas.editDraw"),
					Role:    nsgocore.RoleButton,
					HitSlop: nsgocore.All(4),
					OnPress: func(nsgocore.PressEvent) {
						if selID := ctrl.singleSelectedID(); selID != "" {
							ctrl.OpenDrawEditor(selID)
						}
					},
					Style: nsgocore.Style{
						Position:     nsgocore.Absolute,
						ZIndex:       25,
						Height:       nsgocore.Pt(32),
						Padding:      nsgocore.Symmetric(0, 11),
						CornerRadius: 9,
						BorderWidth:  1,
						Direction:    nsgocore.Row,
						AlignItems:   nsgocore.AlignCenter,
						Gap:          5,
					},
					StyleFunc: func() nsgocore.Style {
						selID := ctrl.singleSelectedIDTracked()
						nd, _, ok := findCanvasNode(ctrl.nodesSig.Get(), selID)
						if !ok {
							return nsgocore.Style{Display: nsgocore.DisplayNone}
						}
						cam := ctrl.cameraSig.Get()
						zoom := clampZoom(cam.Zoom)
						rightEdge := (nd.X + nd.W - cam.X) * zoom
						topEdge := (nd.Y - cam.Y) * zoom
						left := rightEdge + 10
						if left > ctrl.viewportW-120 {
							left = max(12, rightEdge-108)
						}
						top := max(12, min(ctrl.viewportH-100, topEdge))
						return nsgocore.Style{
							Left:        nsgocore.Pt(nsgocore.Points(left)),
							Top:         nsgocore.Pt(nsgocore.Points(top)),
							Background:  colors.Surface(),
							BorderColor: colors.Border(),
							Hover:       &nsgocore.Style{Background: colors.Hover()},
						}
					},
					Children: []nsgocore.Node{
						icons.Node(icons.Brush, 14, colors.Accent),
						ui.Text(tr.T("canvas.editDraw"), 12, ui.Semibold, colors.Text),
					},
				}
			},
		}

		linkAddMenu := nsgocore.Show{
			When: func() bool {
				return ctrl.pendingLinkMenu.Get() != nil && ctrl.editingDrawNodeID.Get() == ""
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
						pm := ctrl.pendingLinkMenu.Get()
						var left, top float64 = 16, 16
						if pm != nil {
							sx, sy := ctrl.worldToScreen(pm.WorldX, pm.WorldY)
							left = max(12, min(ctrl.viewportW-176, sx+8))
							top = max(12, min(ctrl.viewportH-160, sy-16))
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
							pm := ctrl.pendingLinkMenu.GetUntracked()
							if pm == nil {
								return
							}
							ctrl.AddTextNodeAt(tr.T("canvas.textNodeTitle"), "", pm.FromNodeID, pm.FromSide, pm.WorldX, pm.WorldY)
						}),
						menuItem("canvas-link-add-board", tr.T("canvas.dockBoard"), icons.Frame, func() {
							pm := ctrl.pendingLinkMenu.GetUntracked()
							if pm == nil {
								return
							}
							ctrl.AddBoardNodeAt(tr.T("canvas.boardNodeTitle"), pm.FromNodeID, pm.FromSide, pm.WorldX, pm.WorldY)
						}),
						menuItem("canvas-link-add-image", tr.T("canvas.dockLibrary"), icons.Image, func() {
							ctrl.clearPendingLinkMenu()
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
			OnLayout: ctrl.HandleLayout,
			Children: []nsgocore.Node{
				nsgocore.View{
					TestID: "canvas-surface",
					Ref:    ctrl.ref,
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
						return nsgocore.Style{Cursor: ctrl.cursorStyleSig.Get()}
					},
					OnWheel:      ctrl.HandleWheel,
					OnPinch:      ctrl.HandlePinch,
					OnMouseDown:  ctrl.HandleMouseDown,
					OnMouseMove:  ctrl.HandleMouseMove,
					OnMouseUp:    ctrl.HandleMouseUp,
					OnMouseLeave: ctrl.HandleMouseLeave,
					OnBlur:       ctrl.HandleBlur,
					OnKeyDown:    ctrl.HandleKeyDown,
					OnKeyUp:      ctrl.HandleKeyUp,
					OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
						wx, wy := ctrl.screenToWorld(float64(ev.Position.X), float64(ev.Position.Y))
						if hitNode, ok := ctrl.hitTestNode(wx, wy); ok {
							if !slices.Contains(ctrl.selectedIDs.GetUntracked(), hitNode.ID) {
								ctrl.selectedIDs.Set([]string{hitNode.ID})
							}
							ctrl.selectedEdgeID.Set("")
							ws.PopupMenu(nodeContextMenu(hitNode), ev.PagePosition)
							return
						}
						if edge, ok := ctrl.hitTestEdge(float64(ev.Position.X), float64(ev.Position.Y)); ok {
							ctrl.selectedIDs.Set(nil)
							ctrl.selectedEdgeID.Set(edge.ID)
							ws.PopupMenu([]desktop.MenuItem{
								{
									Label: tr.T("canvas.removeLink"),
									OnSelect: func() {
										ctrl.RemoveEdge(edge.ID)
									},
								},
							}, ev.PagePosition)
						}
					},
					Children: []nsgocore.Node{
						gpuLayer,
						overlayNodesLayer,
						emptyHint,
					},
				},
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
						leftCreationDock,
						floatingNodeEditBtn,
						linkAddMenu,
						renderCanvasAssetPicker(cx, host, ws, picker, tr),
						hudContainer,
						dropHighlightOverlay,
					},
				},
				renderCanvasDrawModal(cx, host, ws, ctrl, tr),
			},
		}
	})
}
