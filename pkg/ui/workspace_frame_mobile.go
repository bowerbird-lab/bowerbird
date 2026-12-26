package ui

import (
	"time"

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

func newMobileDrawerReveal(
	cx *nsgocore.Scope,
	open func() bool,
	motion func() MotionMode,
	reducedMotion func() bool,
) (shown *nsgocore.Signal[bool], reveal func() nsgocore.Points, peek func() nsgocore.Points, snap func(nsgocore.Points), settleTo func(nsgocore.Points)) {
	was := nsgocore.Untracked(cx, open)
	shown = nsgocore.NewSignal(cx, was)
	var at nsgocore.Points
	if was {
		at = 1
	}
	revSig := nsgocore.NewSignal(cx, at)
	var stop func()
	stopAnim := func() {
		if stop != nil {
			stop()
			stop = nil
		}
	}
	animateTo := func(to nsgocore.Points, hideAtEnd bool) {
		stopAnim()
		from := revSig.GetUntracked()
		if to > 0 {
			shown.Set(true)
		}
		dist := to - from
		if dist < 0 {
			dist = -dist
		}
		if ResolveReducedMotion(cx, motion, reducedMotion) || dist < 0.001 {
			revSig.Set(to)
			if hideAtEnd {
				shown.Set(false)
			}
			return
		}
		dur := max(90*time.Millisecond, time.Duration(float64(PanelSlideDuration)*float64(dist)))
		stop = cx.Animate(dur, nsgocore.EaseOut, func(p float64) {
			revSig.Set(from + (to-from)*nsgocore.Points(p))
			if p == 1 && hideAtEnd {
				shown.Set(false)
			}
		})
	}
	snap = func(p nsgocore.Points) {
		stopAnim()
		if p < 0 {
			p = 0
		} else if p > 1 {
			p = 1
		}
		revSig.Set(p)
		if p > 0 && !shown.GetUntracked() {
			shown.Set(true)
		}
	}
	settleTo = func(to nsgocore.Points) {
		animateTo(to, to <= 0)
	}
	cx.Effect(func() {
		o := open()
		if o == was {
			return
		}
		was = o
		cx.Untrack(func() {
			var to nsgocore.Points
			if o {
				to = 1
			}
			animateTo(to, !o)
		})
	})
	return shown, revSig.Get, revSig.GetUntracked, snap, settleTo
}

func mobileFloatingCirclePill(colors ui.Colors, children ...nsgocore.Node) nsgocore.Node {
	return nsgocore.View{
		TestID: "mobile-header-left-pill",
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Width:          nsgocore.Pt(40),
				Height:         nsgocore.Pt(40),
				CornerRadius:   999,
				Padding:        nsgocore.All(0),
				Overflow:       nsgocore.Hidden,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				FlexShrink:     nsgocore.NoShrink,
				Background:     ui.Alpha(colors.Surface(), 0.92),
				BorderWidth:    0.5,
				BorderColor:    colors.Border(),
				PointerEvents:  nsgocore.PointerEventsAuto,
				Shadows: []nsgocore.BoxShadow{
					{Offset: nsgocore.Point{Y: 2}, Blur: 10, Color: nsgocore.RGBA(0x000000, 0.10)},
				},
			}
		},
		Children: children,
	}
}

func mobileFloatingChromePill(colors ui.Colors, children ...nsgocore.Node) nsgocore.Node {
	return nsgocore.View{
		TestID: "mobile-header-right-pill",
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				Gap:            2,
				Height:         nsgocore.Pt(40),
				Padding:        nsgocore.All(2),
				CornerRadius:   999,
				FlexShrink:     nsgocore.NoShrink,
				Background:     ui.Alpha(colors.Surface(), 0.92),
				BorderWidth:    0.5,
				BorderColor:    colors.Border(),
				PointerEvents:  nsgocore.PointerEventsAuto,
				Shadows: []nsgocore.BoxShadow{
					{Offset: nsgocore.Point{Y: 2}, Blur: 10, Color: nsgocore.RGBA(0x000000, 0.10)},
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
		toggleNode := mobileFloatingCirclePill(colors, ui.IconButton{
			TestID:   "sidebar-toggle",
			Icon:     func() *nsgocore.SVG { return icons.SVG(icons.SidebarLeft, colors.Text()) },
			Label:    spec.ToggleLabel,
			Size:     40,
			IconSize: 18,
			OnPress:  spec.OnToggleSidebar,
		})
		if spec.HideSidebarToggle != nil {
			headerRowChildren = append(headerRowChildren, nsgocore.Show{
				When: func() bool { return !spec.HideSidebarToggle() },
				Then: func(*nsgocore.Scope) nsgocore.Node { return toggleNode },
			})
		} else {
			headerRowChildren = append(headerRowChildren, toggleNode)
		}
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
						MinHeight:     nsgocore.Pt(48 + safe.Top),
						Padding:       nsgocore.Edges{Top: safe.Top + 4, Bottom: 8, Left: safe.Left + 12, Right: safe.Right + 12},
						PointerEvents: nsgocore.PointerEventsBoxNone,
					}
				},
				Children: headerRowChildren,
			},
		},
	}

	var sidebarShown *nsgocore.Signal[bool]
	var sidebarReveal func() nsgocore.Points
	var sidebarPeek func() nsgocore.Points
	var sidebarSnap func(nsgocore.Points)
	var sidebarSettle func(nsgocore.Points)
	var sidebarDragX *nsgocore.Signal[nsgocore.Points]
	var sidebarBack PredictiveBack
	var sidebarBackLastP float32
	sidebarRatioWidth := func() nsgocore.Points {
		win := cx.Env().Window()
		w := win.Width
		if w <= 0 {
			w = 390
		}
		return nsgocore.Points(float64(w) * 0.785)
	}
	if spec.SidebarOpen != nil {
		sidebarShown, sidebarReveal, sidebarPeek, sidebarSnap, sidebarSettle = newMobileDrawerReveal(cx, spec.SidebarOpen, spec.MotionMode, spec.ReducedMotion)
		sidebarDragX = nsgocore.NewSignal[nsgocore.Points](cx, 0)
		sidebarBack = BindBack(cx, BackHandlerSpec{
			Takes: func() bool { return spec.SidebarOpen() },
			OnProgress: func(p nsgocore.BackProgress) {
				switch p.Phase {
				case nsgocore.BackGestureStart, nsgocore.BackGestureMove:
					sidebarBackLastP = p.Progress
				case nsgocore.BackGestureCancel:
					bp := sidebarBackLastP
					sidebarBackLastP = 0
					if bp > 0 {
						base := sidebarPeek()
						if dw := sidebarRatioWidth(); dw > 0 {
							base += sidebarDragX.GetUntracked() / dw
						}
						sidebarDragX.Set(0)
						sidebarSnap(base * nsgocore.Points(1-bp))
						sidebarSettle(1)
					}
				case nsgocore.BackGestureFinish:
					bp := p.Progress
					if sidebarBackLastP > bp {
						bp = sidebarBackLastP
					}
					sidebarBackLastP = 0
					base := sidebarPeek()
					if dw := sidebarRatioWidth(); dw > 0 {
						base += sidebarDragX.GetUntracked() / dw
					}
					cur := base * nsgocore.Points(1-bp)
					sidebarDragX.Set(0)
					sidebarSnap(cur)
				}
			},
			OnBack: func() bool {
				if spec.SidebarOpen() && spec.OnToggleSidebar != nil {
					if sidebarBackLastP > 0 {
						base := sidebarPeek()
						sidebarDragX.Set(0)
						sidebarSnap(base * nsgocore.Points(1-sidebarBackLastP))
						sidebarBackLastP = 0
					}
					spec.OnToggleSidebar()
					return true
				}
				sidebarBackLastP = 0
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
	}
	if spec.HideHeader != nil {
		mainChildren = append(mainChildren, nsgocore.Show{
			When: func() bool { return !spec.HideHeader() },
			Then: func(*nsgocore.Scope) nsgocore.Node { return mobileHeader },
		})
	} else {
		mainChildren = append(mainChildren, mobileHeader)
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
							Padding:       nsgocore.Edges{Top: 22, Left: safe.Left + 14, Right: safe.Right + 14, Bottom: safe.Bottom + 10},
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
						nsgocore.Show{
							When: func() bool { return spec.BottomBarBare != nil && spec.BottomBarBare() },
							Then: func(*nsgocore.Scope) nsgocore.Node {
								return nsgocore.View{
									Style: nsgocore.Style{
										Width:         nsgocore.Pct(100),
										AlignItems:    nsgocore.AlignCenter,
										PointerEvents: nsgocore.PointerEventsBoxNone,
									},
									Children: spec.BottomBar,
								}
							},
							Else: func(*nsgocore.Scope) nsgocore.Node {
								return nsgocore.View{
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
								}
							},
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
				p := sidebarProgress()
				tx := (sidebarRatioWidth() + 6*p) * p
				st.Transform = nsgocore.Transform{TranslateX: tx}
				if p > 0 {
					st.CornerRadius = 34 * p
					st.Overflow = nsgocore.Hidden
					st.Margin = nsgocore.Edges{Top: 6 * p, Bottom: 6 * p}
					st.Shadows = []nsgocore.BoxShadow{
						nsgocore.Ring(0.5, ui.Mix(nsgocore.Transparent, colors.Border(), float32(p))),
						{Offset: nsgocore.Point{X: -4, Y: 4}, Blur: 24, Color: nsgocore.RGBA(0x000000, float32(p)*0.14)},
					}
				}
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
					Gap:        8,
					Padding:    nsgocore.Edges{Top: 8, Left: 14, Right: 14, Bottom: 8},
					FlexShrink: nsgocore.NoShrink,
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
						Background: nsgocore.Transparent,
					},
					StyleFunc: func() nsgocore.Style {
						p := sidebarProgress()
						return nsgocore.Style{
							Left: nsgocore.Pt((sidebarRatioWidth() + 6*p) * p),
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
						tx := -dw * (1 - sidebarProgress())
						return nsgocore.Style{
							Position:   nsgocore.Absolute,
							Top:        nsgocore.Pt(0),
							Left:       nsgocore.Pt(0),
							Bottom:     nsgocore.Pt(0),
							Width:      nsgocore.Pt(dw),
							Padding:    nsgocore.Edges{Top: safe.Top, Bottom: safe.Bottom, Left: safe.Left},
							Background: nsgocore.Transparent,
							Transform:  nsgocore.Transform{TranslateX: tx},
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
							cur := sidebarPeek()
							if dw > 0 {
								cur += sidebarDragX.GetUntracked() / dw
							}
							if cur < 0 {
								cur = 0
							} else if cur > 1 {
								cur = 1
							}
							shouldClose := ev.Phase == nsgocore.GestureEnded && (ev.Translation.X < -dw*0.35 || ev.Velocity.X < -320)
							sidebarSnap(cur)
							sidebarDragX.Set(0)
							if shouldClose && spec.SidebarOpen() && spec.OnToggleSidebar != nil {
								spec.OnToggleSidebar()
							} else if spec.SidebarOpen() {
								sidebarSettle(1)
							}
						}
					},
					Children: sidebarBody,
				},
			},
		})
	}

	if len(spec.Right) > 0 && spec.InspectorOpen != nil {
		inspShown, inspReveal, inspPeek, inspSnap, inspSettle := newMobileDrawerReveal(cx, spec.InspectorOpen, spec.MotionMode, spec.ReducedMotion)
		inspDragY := nsgocore.NewSignal[nsgocore.Points](cx, 0)
		var inspBackLastP float32
		sheetHeight := func() nsgocore.Points {
			win := cx.Env().Window()
			h := win.Height
			if h <= 0 {
				h = 844
			}
			sh := h * 0.87
			if sh < 420 {
				sh = min(h, 420)
			}
			return sh
		}
		inspBack := BindBack(cx, BackHandlerSpec{
			Takes: func() bool { return spec.InspectorOpen() },
			OnProgress: func(p nsgocore.BackProgress) {
				switch p.Phase {
				case nsgocore.BackGestureStart, nsgocore.BackGestureMove:
					inspBackLastP = p.Progress
				case nsgocore.BackGestureCancel:
					bp := inspBackLastP
					inspBackLastP = 0
					if bp > 0 {
						sh := sheetHeight()
						base := inspPeek()
						if sh > 0 {
							base -= inspDragY.GetUntracked() / sh
						}
						inspDragY.Set(0)
						inspSnap(base * nsgocore.Points(1-bp))
						inspSettle(1)
					}
				case nsgocore.BackGestureFinish:
					bp := p.Progress
					if inspBackLastP > bp {
						bp = inspBackLastP
					}
					inspBackLastP = 0
					sh := sheetHeight()
					base := inspPeek()
					if sh > 0 {
						base -= inspDragY.GetUntracked() / sh
					}
					inspDragY.Set(0)
					inspSnap(base * nsgocore.Points(1-bp))
				}
			},
			OnBack: func() bool {
				if spec.InspectorOpen() && spec.OnToggleInspector != nil {
					if inspBackLastP > 0 {
						base := inspPeek()
						inspDragY.Set(0)
						inspSnap(base * nsgocore.Points(1-inspBackLastP))
						inspBackLastP = 0
					}
					spec.OnToggleInspector()
					return true
				}
				inspBackLastP = 0
				return false
			},
		})
		title := spec.RightLabel
		if title == "" {
			title = "Inspector"
		}
		grabber := nsgocore.View{
			Style: nsgocore.Style{
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				Padding:        nsgocore.Edges{Top: 9, Bottom: 4},
				FlexShrink:     nsgocore.NoShrink,
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{
							Width:        nsgocore.Pt(38),
							Height:       nsgocore.Pt(4.5),
							CornerRadius: 999,
							Background:   ui.Alpha(colors.Text(), 0.18),
						}
					},
				},
			},
		}
		sheetChildren := []nsgocore.Node{grabber}
		if spec.HideInspectorHeader == nil || !spec.HideInspectorHeader() {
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
			sheetChildren = append(sheetChildren, drawerHeader)
		}
		sheetChildren = append(sheetChildren, spec.Right...)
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
						Background: nsgocore.RGBA(0x000000, 0.42),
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
						sh := sheetHeight()
						ty := sh*(1-inspReveal()) + inspDragY.Get() + sh*nsgocore.Points(inspBack.ProgressValue())
						if ty < 0 {
							ty = 0
						}
						return nsgocore.Style{
							Position:    nsgocore.Absolute,
							Left:        nsgocore.Pt(0),
							Right:       nsgocore.Pt(0),
							Bottom:      nsgocore.Pt(0),
							Height:      nsgocore.Pt(sh),
							Padding:     nsgocore.Edges{Bottom: safe.Bottom, Left: safe.Left, Right: safe.Right},
							CornerRadii: nsgocore.Corners{TopLeft: 24, TopRight: 24},
							Overflow:    nsgocore.Hidden,
							Background:  colors.Surface(),
							Transform:   nsgocore.Transform{TranslateY: ty},
							Shadows: []nsgocore.BoxShadow{
								nsgocore.Ring(0.5, colors.Border()),
								{Offset: nsgocore.Point{Y: -8}, Blur: 32, Color: nsgocore.RGBA(0x000000, 0.24)},
							},
						}
					},
					OnPan: func(ev nsgocore.PanEvent) {
						switch ev.Phase {
						case nsgocore.GestureChanged:
							dy := ev.Translation.Y
							if dy < 0 {
								dy = 0
							}
							inspDragY.Set(dy)
						case nsgocore.GestureEnded, nsgocore.GestureCancelled:
							sh := sheetHeight()
							cur := inspPeek()
							if sh > 0 {
								cur -= inspDragY.GetUntracked() / sh
							}
							if cur < 0 {
								cur = 0
							} else if cur > 1 {
								cur = 1
							}
							shouldClose := ev.Phase == nsgocore.GestureEnded && (ev.Translation.Y > sh*0.24 || ev.Velocity.Y > 420)
							inspSnap(cur)
							inspDragY.Set(0)
							if shouldClose && spec.InspectorOpen() && spec.OnToggleInspector != nil {
								spec.OnToggleInspector()
							} else if spec.InspectorOpen() {
								inspSettle(1)
							}
						}
					},
					Children: sheetChildren,
				},
			},
		})
	}

	return nsgocore.View{
		Style: ui.FillRest,
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{Background: colors.Background()}
		},
		Children: children,
	}
}
