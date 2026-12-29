package nsapp

import (
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type shellLayoutOption struct {
	ID    string
	Title string
	Desc  string
}

func renderShellLayoutPicker(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	options := []shellLayoutOption{
		{
			ID:    ShellLayoutPlain,
			Title: tr.T("settings.shellLayout.plain"),
			Desc:  tr.T("settings.shellLayout.plainDescription"),
		},
		{
			ID:    ShellLayoutInset,
			Title: tr.T("settings.shellLayout.inset"),
			Desc:  tr.T("settings.shellLayout.insetDescription"),
		},
		{
			ID:    ShellLayoutFramed,
			Title: tr.T("settings.shellLayout.framed"),
			Desc:  tr.T("settings.shellLayout.framedDescription"),
		},
	}

	activeLayout := func() string {
		if host == nil || host.prefs == nil {
			return ShellLayoutPlain
		}
		p := host.prefs.Get()
		return string(appui.ResolveShellLayout(appui.ShellLayout(p.ShellLayout), p.ExperimentalInsetUI))
	}

	cards := make([]nsgocore.Node, 0, len(options))
	for _, opt := range options {
		o := opt
		isSelected := func() bool { return activeLayout() == o.ID }

		preview := nsgocore.View{
			Style: nsgocore.Style{
				Height:       nsgocore.Pt(102),
				CornerRadius: 9,
				BorderCurve:  nsgocore.BorderCurveContinuous,
				Overflow:     nsgocore.Hidden,
				BorderWidth:  1.5,
			},
			StyleFunc: func() nsgocore.Style {
				border := settingsBorderColor(cx)
				bg := settingsInnerBg(cx)
				if o.ID != ShellLayoutPlain {
					bg = ui.Mix(colors.Background(), colors.Text(), 0.06)
				}
				st := nsgocore.Style{
					Background:  bg,
					BorderColor: border,
				}
				if isSelected() {
					st.BorderColor = colors.Accent()
					st.Shadows = []nsgocore.BoxShadow{
						{Spread: 2, Color: colors.Accent().Faded(0.16)},
					}
				}
				return st
			},
			Children: []nsgocore.Node{
				renderShellLayoutWireframe(cx, o.ID),
			},
		}

		label := nsgocore.View{
			Style: nsgocore.Style{
				Direction:  nsgocore.Row,
				AlignItems: nsgocore.AlignCenter,
				Gap:        6,
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{
						Width:        nsgocore.Pt(8),
						Height:       nsgocore.Pt(8),
						CornerRadius: 4,
						BorderWidth:  1,
					},
					StyleFunc: func() nsgocore.Style {
						if isSelected() {
							return nsgocore.Style{
								Background:  colors.Accent(),
								BorderColor: colors.Accent(),
							}
						}
						return nsgocore.Style{
							Background:  nsgocore.Transparent,
							BorderColor: colors.Border(),
						}
					},
				},
				appui.Text(o.Title, 12.5, ui.Semibold, colors.Text),
			},
		}

		desc := appui.Text(o.Desc, 11, ui.Regular, colors.Muted)
		desc.Style.LineHeight = 14

		card := nsgocore.View{
			TestID: "settings-shell-layout-" + o.ID,
			Role:   nsgocore.RoleButton,
			Style: nsgocore.Style{
				FlexGrow:   1,
				FlexShrink: nsgocore.Shrink(1),
				MinWidth:   nsgocore.Pt(0),
				Gap:        6,
			},
			OnPress: func(nsgocore.PressEvent) {
				updateSettingsPrefs(host, ws, func(p *Prefs) {
					p.ShellLayout = o.ID
					p.ExperimentalInsetUI = o.ID == ShellLayoutInset
				})
			},
			Children: []nsgocore.Node{
				preview,
				nsgocore.View{
					Style:    nsgocore.Style{Gap: 2, Padding: nsgocore.Edges{Left: 2, Right: 2}},
					Children: []nsgocore.Node{label, desc},
				},
			},
		}
		cards = append(cards, card)
	}

	return nsgocore.View{
		TestID: "settings-shell-layout-picker",
		Style: nsgocore.Style{
			Direction: nsgocore.Column,
			Gap:       12,
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{Gap: 2},
				Children: []nsgocore.Node{
					appui.Text(tr.T("settings.shellLayout.title"), 13.5, ui.Medium, colors.Text),
					appui.Text(tr.T("settings.shellLayout.description"), 11.5, ui.Regular, colors.Muted),
				},
			},
			nsgocore.View{
				Style: nsgocore.Style{
					Direction: nsgocore.Row,
					Gap:       12,
				},
				Children: cards,
			},
		},
	}
}

func renderShellLayoutWireframe(cx *nsgocore.Scope, mode string) nsgocore.Node {
	colors := ui.ColorsOf(cx)

	dot := func(c nsgocore.Color) nsgocore.Node {
		return nsgocore.View{
			Style: nsgocore.Style{
				Width:        nsgocore.Pt(4),
				Height:       nsgocore.Pt(4),
				CornerRadius: 2,
				Background:   c,
			},
		}
	}

	trafficLights := nsgocore.View{
		Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 2.5},
		Children: []nsgocore.Node{
			dot(nsgocore.RGB(0xFF5F57)),
			dot(nsgocore.RGB(0xFEBC2E)),
			dot(nsgocore.RGB(0x28C840)),
		},
	}

	bar := func(width nsgocore.Length, height nsgocore.Points, muted bool) nsgocore.Node {
		return nsgocore.View{
			Style: nsgocore.Style{
				Width:        width,
				Height:       nsgocore.Pt(height),
				CornerRadius: height / 2,
			},
			StyleFunc: func() nsgocore.Style {
				if muted {
					return nsgocore.Style{Background: ui.Alpha(colors.Muted(), 0.35)}
				}
				return nsgocore.Style{Background: colors.Border()}
			},
		}
	}

	navLines := func(includeDots bool) nsgocore.Node {
		children := make([]nsgocore.Node, 0, 5)
		if includeDots {
			children = append(children, nsgocore.View{
				Style:    nsgocore.Style{Padding: nsgocore.Edges{Bottom: 4}},
				Children: []nsgocore.Node{trafficLights},
			})
		}
		children = append(children,
			bar(nsgocore.Pct(88), 5, true),
			bar(nsgocore.Pct(72), 4, false),
			bar(nsgocore.Pct(80), 4, false),
			bar(nsgocore.Pct(60), 4, false),
		)
		return nsgocore.View{
			Style:    nsgocore.Style{Gap: 5, Padding: nsgocore.Edges{Top: 6, Left: 6, Right: 6}},
			Children: children,
		}
	}

	miniTile := func() nsgocore.Node {
		return nsgocore.View{
			Style: nsgocore.Style{
				FlexGrow:     1,
				Height:       nsgocore.Pt(20),
				CornerRadius: 3,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{Background: colors.Inset()}
			},
		}
	}

	miniGrid := nsgocore.View{
		Style: nsgocore.Style{FlexGrow: 1, Gap: 4, Padding: nsgocore.All(6)},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style:    nsgocore.Style{Direction: nsgocore.Row, Gap: 4},
				Children: []nsgocore.Node{miniTile(), miniTile()},
			},
			nsgocore.View{
				Style:    nsgocore.Style{Direction: nsgocore.Row, Gap: 4},
				Children: []nsgocore.Node{miniTile(), miniTile()},
			},
		},
	}

	inspectorLines := nsgocore.View{
		Style: nsgocore.Style{Gap: 5, Padding: nsgocore.All(6)},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Height:       nsgocore.Pt(20),
					CornerRadius: 3,
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{Background: colors.Inset()}
				},
			},
			bar(nsgocore.Pct(85), 4, true),
			bar(nsgocore.Pct(65), 3.5, false),
			bar(nsgocore.Pct(75), 3.5, false),
		},
	}

	switch mode {
	case ShellLayoutInset:
		centerCard := nsgocore.View{
			Style: nsgocore.Style{
				FlexGrow:     1,
				CornerRadius: 5,
				BorderWidth:  1,
				Overflow:     nsgocore.Hidden,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{
					Background:  colors.Background(),
					BorderColor: colors.Border(),
				}
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{
						Height:  nsgocore.Pt(14),
						Padding: nsgocore.Edges{Left: 6, Right: 6},
						Borders: nsgocore.Edges{Bottom: 1},
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{BorderColors: nsgocore.EdgeColors{Bottom: colors.Border()}}
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							Style:    nsgocore.Style{FlexGrow: 1, JustifyContent: nsgocore.JustifyCenter},
							Children: []nsgocore.Node{bar(nsgocore.Pct(45), 3.5, true)},
						},
					},
				},
				miniGrid,
			},
		}
		return nsgocore.View{
			Style: nsgocore.Style{
				FlexGrow:  1,
				Direction: nsgocore.Row,
				Padding:   nsgocore.All(4),
				Gap:       4,
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style:    nsgocore.Style{Width: nsgocore.Pct(25)},
					Children: []nsgocore.Node{navLines(true)},
				},
				centerCard,
				nsgocore.View{
					Style:    nsgocore.Style{Width: nsgocore.Pct(23), Padding: nsgocore.Edges{Top: 10}},
					Children: []nsgocore.Node{inspectorLines},
				},
			},
		}

	case ShellLayoutFramed:
		railDot := func() nsgocore.Node {
			return nsgocore.View{
				Style: nsgocore.Style{
					Width:        nsgocore.Pt(6),
					Height:       nsgocore.Pt(6),
					CornerRadius: 2,
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{Background: ui.Alpha(colors.Muted(), 0.35)}
				},
			}
		}
		unifiedSheet := nsgocore.View{
			Style: nsgocore.Style{
				FlexGrow:     1,
				Direction:    nsgocore.Row,
				CornerRadius: 5,
				BorderWidth:  1,
				Overflow:     nsgocore.Hidden,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{
					Background:  colors.Background(),
					BorderColor: colors.Border(),
				}
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{
						Width:   nsgocore.Pct(24),
						Borders: nsgocore.Edges{Right: 1},
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{BorderColors: nsgocore.EdgeColors{Right: colors.Border()}}
					},
					Children: []nsgocore.Node{navLines(false)},
				},
				nsgocore.View{
					Style:    nsgocore.Style{FlexGrow: 1},
					Children: []nsgocore.Node{miniGrid},
				},
				nsgocore.View{
					Style: nsgocore.Style{
						Width:   nsgocore.Pct(23),
						Borders: nsgocore.Edges{Left: 1},
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{BorderColors: nsgocore.EdgeColors{Left: colors.Border()}}
					},
					Children: []nsgocore.Node{inspectorLines},
				},
			},
		}
		return nsgocore.View{
			Style: nsgocore.Style{FlexGrow: 1},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{
						Height:         nsgocore.Pt(15),
						Direction:      nsgocore.Row,
						AlignItems:     nsgocore.AlignCenter,
						Gap:            8,
						Padding:        nsgocore.Edges{Left: 7, Right: 7},
						JustifyContent: nsgocore.JustifyStart,
					},
					Children: []nsgocore.Node{
						trafficLights,
						bar(nsgocore.Pct(26), 3.5, true),
					},
				},
				nsgocore.View{
					Style: nsgocore.Style{
						FlexGrow:  1,
						Direction: nsgocore.Row,
						Padding:   nsgocore.Edges{Left: 4, Right: 5, Bottom: 5},
						Gap:       4,
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							Style:    nsgocore.Style{Width: nsgocore.Pt(8), AlignItems: nsgocore.AlignCenter, Gap: 4, Padding: nsgocore.Edges{Top: 5}},
							Children: []nsgocore.Node{railDot(), railDot(), railDot(), railDot()},
						},
						unifiedSheet,
					},
				},
			},
		}

	default:
		return nsgocore.View{
			Style: nsgocore.Style{FlexGrow: 1, Direction: nsgocore.Row},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{
						Width:   nsgocore.Pct(26),
						Borders: nsgocore.Edges{Right: 1},
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{
							Background:   colors.Inset(),
							BorderColors: nsgocore.EdgeColors{Right: colors.Border()},
						}
					},
					Children: []nsgocore.Node{navLines(true)},
				},
				nsgocore.View{
					Style: nsgocore.Style{FlexGrow: 1},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{Background: colors.Background()}
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							Style: nsgocore.Style{
								Height:  nsgocore.Pt(14),
								Padding: nsgocore.Edges{Left: 6, Right: 6},
								Borders: nsgocore.Edges{Bottom: 1},
							},
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{BorderColors: nsgocore.EdgeColors{Bottom: colors.Border()}}
							},
							Children: []nsgocore.Node{
								nsgocore.View{
									Style:    nsgocore.Style{FlexGrow: 1, JustifyContent: nsgocore.JustifyCenter},
									Children: []nsgocore.Node{bar(nsgocore.Pct(45), 3.5, true)},
								},
							},
						},
						miniGrid,
					},
				},
				nsgocore.View{
					Style: nsgocore.Style{
						Width:   nsgocore.Pct(23),
						Borders: nsgocore.Edges{Left: 1},
						Padding: nsgocore.Edges{Top: 10},
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{
							Background:   colors.Background(),
							BorderColors: nsgocore.EdgeColors{Left: colors.Border()},
						}
					},
					Children: []nsgocore.Node{inspectorLines},
				},
			},
		}
	}
}
