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

func gradientScrimStyle(angle float32, bg nsgocore.Color) nsgocore.Style {
	return nsgocore.Style{
		Position:      nsgocore.Absolute,
		Top:           nsgocore.Pt(0),
		Left:          nsgocore.Pt(0),
		Right:         nsgocore.Pt(0),
		Bottom:        nsgocore.Pt(0),
		PointerEvents: nsgocore.PointerEventsNone,
		Gradients: []nsgocore.Gradient{
			nsgocore.LinearGradient(
				angle,
				ui.Alpha(bg, 0.94),
				ui.Alpha(bg, 0.65),
				ui.Alpha(bg, 0),
			),
		},
	}
}

func mobileFloatingChromePill(colors ui.Colors, children ...nsgocore.Node) nsgocore.Node {
	return nsgocore.View{
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Direction:     nsgocore.Row,
				AlignItems:    nsgocore.AlignCenter,
				Gap:           4,
				Padding:       nsgocore.All(2),
				CornerRadius:  999,
				Background:    ui.Alpha(colors.Surface(), 0.88),
				PointerEvents: nsgocore.PointerEventsAuto,
				Shadows: []nsgocore.BoxShadow{
					{Offset: nsgocore.Point{Y: 2}, Blur: 10, Color: nsgocore.RGBA(0x000000, 0.12)},
				},
			}
		},
		Children: children,
	}
}

func renderMobileWorkspaceFrame(cx *nsgocore.Scope, spec FrameSpec) nsgocore.Node {
	colors := ui.ColorsOf(cx)

	headerRowChildren := make([]nsgocore.Node, 0, 3)
	if spec.OnToggleSidebar != nil {
		headerRowChildren = append(headerRowChildren, mobileFloatingChromePill(colors, SidebarToggle(spec.ToggleLabel, spec.OnToggleSidebar)))
	}
	if len(spec.Header.Content) > 0 {
		headerRowChildren = append(headerRowChildren, nsgocore.View{
			Style: nsgocore.Style{
				Direction:     nsgocore.Row,
				AlignItems:    nsgocore.AlignCenter,
				FlexGrow:      1,
				MinWidth:      nsgocore.Pt(0),
				PointerEvents: nsgocore.PointerEventsBoxNone,
			},
			Children: spec.Header.Content,
		})
	} else {
		headerRowChildren = append(headerRowChildren, nsgocore.View{
			Style: nsgocore.Style{FlexGrow: 1, PointerEvents: nsgocore.PointerEventsNone},
		})
	}
	if len(spec.Header.Actions) > 0 {
		headerRowChildren = append(headerRowChildren, mobileFloatingChromePill(colors, spec.Header.Actions...))
	}

	mobileHeader := nsgocore.View{
		TestID: "mobile-header",
		Style: nsgocore.Style{
			Position:      nsgocore.Absolute,
			Top:           nsgocore.Pt(0),
			Left:          nsgocore.Pt(0),
			Right:         nsgocore.Pt(0),
			ZIndex:        12,
			PointerEvents: nsgocore.PointerEventsBoxNone,
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				TestID:    "mobile-header-blur",
				StyleFunc: func() nsgocore.Style { return gradientScrimStyle(180, colors.Background()) },
			},
			nsgocore.View{
				StyleFunc: func() nsgocore.Style {
					safe := nsgocore.Insets(cx)
					return nsgocore.Style{
						Direction:     nsgocore.Row,
						AlignItems:    nsgocore.AlignCenter,
						Gap:           8,
						MinHeight:     nsgocore.Pt(56 + safe.Top),
						Padding:       nsgocore.Edges{Top: safe.Top + 6, Bottom: 18, Left: safe.Left + 10, Right: safe.Right + 10},
						PointerEvents: nsgocore.PointerEventsBoxNone,
					}
				},
				Children: headerRowChildren,
			},
		},
	}

	var sidebarShown *nsgocore.Signal[bool]
	var sidebarReveal func() nsgocore.Points
	var sidebarDragX *nsgocore.Signal[nsgocore.Points]
	var sidebarBack PredictiveBack
	sidebarRatioWidth := func() nsgocore.Points {
		win := cx.Env().Window()
		w := win.Width
		if w <= 0 {
			w = 390
		}
		return nsgocore.Points(float64(w) * (2.0 / 3.0))
	}
	if spec.SidebarOpen != nil {
		sidebarShown, sidebarReveal = slideReveal(cx, spec.SidebarOpen, spec.MotionMode, spec.ReducedMotion)
		sidebarDragX = nsgocore.NewSignal[nsgocore.Points](cx, 0)
		sidebarBack = BindBack(cx, BackHandlerSpec{
			Takes: func() bool { return spec.SidebarOpen() },
			OnBack: func() bool {
				if spec.SidebarOpen() && spec.OnToggleSidebar != nil {
					spec.OnToggleSidebar()
					return true
				}
				return false
			},
		})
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
		if bp := sidebarBack.ProgressValue(); bp > 0 {
			p *= nsgocore.Points(1 - bp)
		}
		if p < 0 {
			p = 0
		} else if p > 1 {
			p = 1
		}
		return p
	}

	mainChildren := []nsgocore.Node{
		nsgocore.View{
			StyleFunc: func() nsgocore.Style {
				safe := nsgocore.Insets(cx)
				return ui.FillRest.Merge(nsgocore.Style{
					Padding: nsgocore.Edges{Left: safe.Left, Right: safe.Right},
				})
			},
			Children: spec.Content,
		},
		mobileHeader,
	}

	if len(spec.BottomBar) > 0 {
		showDock := spec.ShowBottomBar
		if showDock == nil {
			showDock = func() bool { return true }
		}
		mainChildren = append(mainChildren, nsgocore.Show{
			When: showDock,
			Then: func(cx *nsgocore.Scope) nsgocore.Node {
				return nsgocore.View{
					TestID: "mobile-bottom-dock",
					StyleFunc: func() nsgocore.Style {
						safe := nsgocore.Insets(cx)
						return nsgocore.Style{
							Position:      nsgocore.Absolute,
							Left:          nsgocore.Pt(0),
							Right:         nsgocore.Pt(0),
							Bottom:        nsgocore.Pt(0),
							Padding:       nsgocore.Edges{Top: 24, Bottom: safe.Bottom + 14},
							AlignItems:    nsgocore.AlignCenter,
							ZIndex:        12,
							PointerEvents: nsgocore.PointerEventsBoxNone,
						}
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							TestID:    "mobile-bottom-blur",
							StyleFunc: func() nsgocore.Style { return gradientScrimStyle(0, colors.Background()) },
						},
						nsgocore.View{
							TestID: "mobile-bottom-pill",
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{
									Direction:     nsgocore.Row,
									AlignItems:    nsgocore.AlignCenter,
									Gap:           8,
									Padding:       nsgocore.Symmetric(6, 10),
									CornerRadius:  999,
									Background:    ui.Alpha(colors.Surface(), 0.92),
									PointerEvents: nsgocore.PointerEventsAuto,
									Shadows: []nsgocore.BoxShadow{
										{Offset: nsgocore.Point{Y: 4}, Blur: 16, Color: nsgocore.RGBA(0x000000, 0.14)},
									},
								}
							},
							Children: spec.BottomBar,
						},
					},
				}
			},
		})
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
		Children: mainChildren,
	}

	children := []nsgocore.Node{mainColumn}

	if spec.SidebarOpen != nil {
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
		inspShown, inspReveal := slideReveal(cx, spec.InspectorOpen, spec.MotionMode, spec.ReducedMotion)
		inspDragX := nsgocore.NewSignal[nsgocore.Points](cx, 0)
		inspBack := BindBack(cx, BackHandlerSpec{
			Takes: func() bool { return spec.InspectorOpen() },
			OnBack: func() bool {
				if spec.InspectorOpen() && spec.OnToggleInspector != nil {
					spec.OnToggleInspector()
					return true
				}
				return false
			},
		})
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
					TestID: "mobile-inspector-close",
					Icon:   icons.X,
					Label:  title,
					Size:   36,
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
							Opacity: nsgocore.Alpha(inspBack.ScrimOpacity(float32(inspReveal()))),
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
						tx := dw*(1-inspReveal()) + inspDragX.Get() + inspBack.DrawerTranslateX(dw, true)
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
