package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/owocc/bowerbird/shared/icons"
)

func mobileDrawerWidth(cx *nsgocore.Scope, ratio float64, minW, maxW nsgocore.Points) nsgocore.Points {
	win := cx.Env().Window()
	w, h := win.Width, win.Height
	if w <= 0 {
		w = 390
	}
	if h <= 0 {
		h = 844
	}
	base := min(w, h)
	dw := nsgocore.Points(float64(base) * ratio)
	if dw < minW {
		dw = minW
	}
	if dw > maxW {
		dw = maxW
	}
	if dw > w-24 && w > 120 {
		dw = w - 24
	}
	return dw
}

// renderMobileWorkspaceFrame renders the mobile full-screen layout with a
// classic 2/3-width push-content left sidebar drawer and a right inspector
// drawer, supporting both button toggles and horizontal swipe gestures.
func renderMobileWorkspaceFrame(cx *nsgocore.Scope, spec FrameSpec) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	header, actions := ComposeHeader(HeaderSpec{
		ToggleLabel:       spec.ToggleLabel,
		OnToggleSidebar:   spec.OnToggleSidebar,
		RightLabel:        spec.RightLabel,
		HasRightPanel:     len(spec.Right) > 0,
		OnToggleInspector: spec.OnToggleInspector,
		Slot:              spec.Header,
	})

	headerRowChildren := make([]nsgocore.Node, 0, len(header)+len(actions))
	headerRowChildren = append(headerRowChildren, header...)
	headerRowChildren = append(headerRowChildren, actions...)

	mobileHeader := nsgocore.View{
		TestID: "mobile-header",
		StyleFunc: func() nsgocore.Style {
			safe := nsgocore.Insets(cx)
			return nsgocore.Style{
				Direction:   nsgocore.Row,
				AlignItems:  nsgocore.AlignCenter,
				Gap:         6,
				FlexShrink:  nsgocore.NoShrink,
				MinHeight:   nsgocore.Pt(46 + safe.Top),
				Padding:     nsgocore.Edges{Top: safe.Top + 4, Bottom: 4, Left: safe.Left + 8, Right: safe.Right + 8},
				Borders:     nsgocore.Edges{Bottom: 1},
				BorderColor: colors.Border(),
				Background:  colors.Background(),
			}
		},
		Children: headerRowChildren,
	}

	var sidebarShown *nsgocore.Signal[bool]
	var sidebarReveal func() nsgocore.Points
	var sidebarDragX *nsgocore.Signal[nsgocore.Points]
	sidebarRatioWidth := func() nsgocore.Points {
		win := cx.Env().Window()
		w := win.Width
		if w <= 0 {
			w = 390
		}
		return nsgocore.Points(float64(w) * (2.0 / 3.0))
	}
	if spec.SidebarOpen != nil {
		sidebarShown, sidebarReveal = slideReveal(cx, spec.SidebarOpen)
		sidebarDragX = nsgocore.NewSignal[nsgocore.Points](cx, 0)
	}
	sidebarProgress := func() nsgocore.Points {
		if sidebarReveal == nil {
			return 0
		}
		dw := sidebarRatioWidth()
		p := sidebarReveal()
		if sidebarDragX != nil && dw > 0 {
			p += sidebarDragX.Get() / dw
		}
		if p < 0 {
			p = 0
		} else if p > 1 {
			p = 1
		}
		return p
	}

	mainColumn := nsgocore.View{
		TestID: spec.TestID,
		Style:  ui.FillRest,
		StyleFunc: func() nsgocore.Style {
			st := nsgocore.Style{Background: colors.Background()}
			if spec.SidebarOpen != nil {
				tx := sidebarRatioWidth() * sidebarProgress()
				st.Transform = nsgocore.Transform{TranslateX: tx}
			}
			return st
		},
		Children: []nsgocore.Node{
			mobileHeader,
			nsgocore.View{
				StyleFunc: func() nsgocore.Style {
					safe := nsgocore.Insets(cx)
					return ui.FillRest.Merge(nsgocore.Style{
						Padding: nsgocore.Edges{Left: safe.Left, Right: safe.Right},
					})
				},
				Children: spec.Content,
			},
		},
	}

	children := []nsgocore.Node{mainColumn}

	if spec.SidebarOpen != nil {
		// Left-edge swipe-to-open hit strip when the drawer is closed.
		children = append(children, nsgocore.View{
			TestID: "mobile-sidebar-edge-trigger",
			StyleFunc: func() nsgocore.Style {
				pe := nsgocore.PointerEventsAuto
				if sidebarShown.Get() {
					pe = nsgocore.PointerEventsNone
				}
				return nsgocore.Style{
					Position:      nsgocore.Absolute,
					Top:           nsgocore.Pt(60),
					Left:          nsgocore.Pt(0),
					Bottom:        nsgocore.Pt(0),
					Width:         nsgocore.Pt(20),
					ZIndex:        15,
					PointerEvents: pe,
				}
			},
			OnPan: func(ev nsgocore.PanEvent) {
				if ev.Phase == nsgocore.GestureEnded && (ev.Translation.X > 48 || ev.Velocity.X > 320) {
					if !spec.SidebarOpen() && spec.OnToggleSidebar != nil {
						spec.OnToggleSidebar()
					}
				}
			},
		})

		sidebarBody := []nsgocore.Node{
			nsgocore.View{Style: ui.FillRest, Children: spec.Sidebar},
		}
		if len(spec.SidebarFooter) > 0 {
			sidebarBody = append(sidebarBody, nsgocore.View{
				TestID: "sidebar-footer",
				Style: nsgocore.Style{
					Direction:  nsgocore.Row,
					AlignItems: nsgocore.AlignCenter,
					Gap:        4,
					Padding:    nsgocore.All(10),
					FlexShrink: nsgocore.NoShrink,
					Borders:    nsgocore.Edges{Top: 1},
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{BorderColor: colors.Border()}
				},
				Children: spec.SidebarFooter,
			})
		}

		children = append(children, nsgocore.View{
			TestID: "mobile-sidebar-layer",
			StyleFunc: func() nsgocore.Style {
				pe := nsgocore.PointerEventsNone
				if sidebarShown.Get() {
					pe = nsgocore.PointerEventsAuto
				}
				return nsgocore.Style{
					Position:      nsgocore.Absolute,
					Top:           nsgocore.Pt(0),
					Left:          nsgocore.Pt(0),
					Right:         nsgocore.Pt(0),
					Bottom:        nsgocore.Pt(0),
					ZIndex:        25,
					PointerEvents: pe,
				}
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					TestID: "mobile-sidebar-backdrop",
					Style: nsgocore.Style{
						Position:   nsgocore.Absolute,
						Top:        nsgocore.Pt(0),
						Right:      nsgocore.Pt(0),
						Bottom:     nsgocore.Pt(0),
						Background: nsgocore.RGBA(0x000000, 0.24),
					},
					StyleFunc: func() nsgocore.Style {
						p := sidebarProgress()
						return nsgocore.Style{
							Left:    nsgocore.Pt(sidebarRatioWidth() * p),
							Opacity: nsgocore.Alpha(float32(p)),
						}
					},
					OnPress: func(nsgocore.PressEvent) {
						if spec.OnToggleSidebar != nil {
							spec.OnToggleSidebar()
						}
					},
				},
				nsgocore.View{
					TestID: "mobile-sidebar-overlay",
					StyleFunc: func() nsgocore.Style {
						safe := nsgocore.Insets(cx)
						dw := sidebarRatioWidth()
						bg := SidebarChrome(cx)
						if bg == 0 {
							bg = colors.Surface()
						}
						tx := -dw * (1 - sidebarProgress())
						return nsgocore.Style{
							Position:    nsgocore.Absolute,
							Top:         nsgocore.Pt(0),
							Left:        nsgocore.Pt(0),
							Bottom:      nsgocore.Pt(0),
							Width:       nsgocore.Pt(dw),
							Padding:     nsgocore.Edges{Top: safe.Top, Bottom: safe.Bottom, Left: safe.Left},
							Background:  bg,
							Transform:   nsgocore.Transform{TranslateX: tx},
							Borders:     nsgocore.Edges{Right: 1},
							BorderColor: colors.Border(),
						}
					},
					OnPan: func(ev nsgocore.PanEvent) {
						switch ev.Phase {
						case nsgocore.GestureChanged:
							dx := ev.Translation.X
							if dx > 0 {
								dx = 0
							}
							sidebarDragX.Set(dx)
						case nsgocore.GestureEnded, nsgocore.GestureCancelled:
							dw := sidebarRatioWidth()
							shouldClose := ev.Translation.X < -dw*0.35 || ev.Velocity.X < -320
							sidebarDragX.Set(0)
							if shouldClose && spec.SidebarOpen() && spec.OnToggleSidebar != nil {
								spec.OnToggleSidebar()
							}
						}
					},
					Children: sidebarBody,
				},
			},
		})
	}

	if len(spec.Right) > 0 && spec.InspectorOpen != nil {
		inspShown, inspReveal := slideReveal(cx, spec.InspectorOpen)
		inspDragX := nsgocore.NewSignal[nsgocore.Points](cx, 0)
		title := spec.RightLabel
		if title == "" {
			title = "Inspector"
		}
		drawerHeader := nsgocore.View{
			TestID: "mobile-inspector-header",
			Style: nsgocore.Style{
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifySpaceBetween,
				Padding:        nsgocore.Symmetric(8, 12),
				Borders:        nsgocore.Edges{Bottom: 1},
				FlexShrink:     nsgocore.NoShrink,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{BorderColor: colors.Border()}
			},
			Children: []nsgocore.Node{
				ui.Text(title, 15, ui.Semibold, colors.Text),
				IconButton(IconButtonSpec{
					TestID:  "mobile-inspector-close",
					Icon:    icons.X,
					Label:   title,
					Size:    36,
					OnPress: func() {
						if spec.OnToggleInspector != nil {
							spec.OnToggleInspector()
						}
					},
				}),
			},
		}
		children = append(children, nsgocore.View{
			TestID: "mobile-inspector-layer",
			StyleFunc: func() nsgocore.Style {
				pe := nsgocore.PointerEventsNone
				if inspShown.Get() {
					pe = nsgocore.PointerEventsAuto
				}
				return nsgocore.Style{
					Position:      nsgocore.Absolute,
					Top:           nsgocore.Pt(0),
					Left:          nsgocore.Pt(0),
					Right:         nsgocore.Pt(0),
					Bottom:        nsgocore.Pt(0),
					ZIndex:        30,
					PointerEvents: pe,
				}
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					TestID: "mobile-inspector-backdrop",
					Style: nsgocore.Style{
						Position:   nsgocore.Absolute,
						Top:        nsgocore.Pt(0),
						Left:       nsgocore.Pt(0),
						Right:      nsgocore.Pt(0),
						Bottom:     nsgocore.Pt(0),
						Background: nsgocore.RGBA(0x000000, 0.38),
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{
							Opacity: nsgocore.Alpha(float32(inspReveal())),
						}
					},
					OnPress: func(nsgocore.PressEvent) {
						if spec.OnToggleInspector != nil {
							spec.OnToggleInspector()
						}
					},
				},
				nsgocore.View{
					TestID: "mobile-inspector-overlay",
					StyleFunc: func() nsgocore.Style {
						safe := nsgocore.Insets(cx)
						dw := mobileDrawerWidth(cx, 0.86, 280, 380)
						tx := dw*(1-inspReveal()) + inspDragX.Get()
						if tx < 0 {
							tx = 0
						}
						return nsgocore.Style{
							Position:    nsgocore.Absolute,
							Top:         nsgocore.Pt(0),
							Right:       nsgocore.Pt(0),
							Bottom:      nsgocore.Pt(0),
							Width:       nsgocore.Pt(dw),
							Padding:     nsgocore.Edges{Top: safe.Top, Bottom: safe.Bottom, Right: safe.Right},
							Background:  colors.Surface(),
							Transform:   nsgocore.Transform{TranslateX: tx},
							Borders:     nsgocore.Edges{Left: 1},
							BorderColor: colors.Border(),
						}
					},
					OnPan: func(ev nsgocore.PanEvent) {
						switch ev.Phase {
						case nsgocore.GestureChanged:
							dx := ev.Translation.X
							if dx < 0 {
								dx = 0
							}
							inspDragX.Set(dx)
						case nsgocore.GestureEnded, nsgocore.GestureCancelled:
							dw := mobileDrawerWidth(cx, 0.86, 280, 380)
							shouldClose := ev.Translation.X > dw*0.35 || ev.Velocity.X > 320
							inspDragX.Set(0)
							if shouldClose && spec.InspectorOpen() && spec.OnToggleInspector != nil {
								spec.OnToggleInspector()
							}
						}
					},
					Children: append([]nsgocore.Node{drawerHeader}, spec.Right...),
				},
			},
		})
	}

	return nsgocore.View{
		Style:    ui.FillRest,
		Children: children,
	}
}
