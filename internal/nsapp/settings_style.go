package nsapp

import (
	appui "bowerbird/pkg/ui"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/owocc/bowerbird/shared/icons"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"
)

const (
	settingsCardRadius    nsgocore.Points = 12
	settingsRowMinHeight  nsgocore.Points = 48
	settingsRowCompactH   nsgocore.Points = 42
	settingsRowPadX       nsgocore.Points = 16
	settingsRowPadY       nsgocore.Points = 11
	settingsContentMaxW   nsgocore.Points = 728
	settingsNavItemHeight nsgocore.Points = 33
	settingsAppVersion                    = "v1.0.0-alpha.1"
)

func settingsCardBg(cx *nsgocore.Scope) nsgocore.Color {
	colors := ui.ColorsOf(cx)
	if cx != nil && cx.Dark() {
		return ui.Mix(colors.Background(), colors.Text(), 0.038)
	}
	return ui.Mix(colors.Background(), colors.Text(), 0.028)
}

func settingsInnerBg(cx *nsgocore.Scope) nsgocore.Color {
	colors := ui.ColorsOf(cx)
	if cx != nil && cx.Dark() {
		return ui.Mix(colors.Background(), colors.Text(), 0.068)
	}
	return colors.Background()
}

func settingsDividerColor(cx *nsgocore.Scope) nsgocore.Color {
	colors := ui.ColorsOf(cx)
	return ui.Alpha(colors.Text(), 0.065)
}

func settingsBorderColor(cx *nsgocore.Scope) nsgocore.Color {
	colors := ui.ColorsOf(cx)
	if cx != nil && cx.Dark() {
		return ui.Alpha(colors.Text(), 0.09)
	}
	return ui.Alpha(colors.Text(), 0.085)
}

func settingsCategoryColor(id string) nsgocore.Color {
	switch id {
	case "appearance":
		return nsgocore.RGB(0x0078D6)
	case "themes":
		return nsgocore.RGB(0xE13D82)
	case "general":
		return nsgocore.RGB(0x6E737D)
	case "performance":
		return nsgocore.RGB(0xF08A1A)
	case "shortcuts":
		return nsgocore.RGB(0x525866)
	case "plugins":
		return nsgocore.RGB(0x7C5CFA)
	case "mobile":
		return nsgocore.RGB(0x16A36A)
	case "mcp":
		return nsgocore.RGB(0x2596D9)
	case "data":
		return nsgocore.RGB(0x78716C)
	default:
		return nsgocore.RGB(0x6E737D)
	}
}

func isBareSettingsItem(categoryID, itemID string) bool {
	switch categoryID + "/" + itemID {
	case "themes/theme-editor-panel",
		"plugins/plugins-installed",
		"mcp/mcp-quick-json",
		"mcp/mcp-agents-list",
		"mcp/mcp-agent-connect-card",
		"mcp/mcp-agent-skill-row",
		"mcp/mcp-try-asking-list",
		"mcp/mcp-plugin-tools-list",
		"mcp/mcp-plugin-detail-tools":
		return true
	default:
		return false
	}
}

func settingsCard(cx *nsgocore.Scope, children ...nsgocore.Node) nsgocore.Node {
	return nsgocore.View{
		Style: nsgocore.Style{
			CornerRadius: settingsCardRadius,
			BorderWidth:  1,
			BorderCurve:  nsgocore.BorderCurveContinuous,
			Overflow:     nsgocore.Hidden,
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Background:  settingsCardBg(cx),
				BorderColor: settingsBorderColor(cx),
			}
		},
		Children: children,
	}
}

func settingsDivider(cx *nsgocore.Scope, inset nsgocore.Points) nsgocore.Node {
	return nsgocore.View{
		Style: nsgocore.Style{
			Height:     nsgocore.Pt(1),
			Margin:     nsgocore.Symmetric(0, inset),
			FlexShrink: nsgocore.NoShrink,
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{Background: settingsDividerColor(cx)}
		},
	}
}

func settingsCardRows(cx *nsgocore.Scope, rows []nsgocore.Node) nsgocore.Node {
	children := make([]nsgocore.Node, 0, len(rows)*2)
	for i, row := range rows {
		if i > 0 {
			children = append(children, settingsDivider(cx, settingsRowPadX))
		}
		children = append(children, row)
	}
	return settingsCard(cx, children...)
}

func settingsIconBox(cx *nsgocore.Scope, icon func() *icons.Icon, tint nsgocore.Color, boxSize, iconSize, radius nsgocore.Points) nsgocore.Node {
	return nsgocore.View{
		Style: nsgocore.Style{
			Width:          nsgocore.Pt(boxSize),
			Height:         nsgocore.Pt(boxSize),
			CornerRadius:   radius,
			BorderCurve:    nsgocore.BorderCurveContinuous,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			FlexShrink:     nsgocore.NoShrink,
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Background: tint.Faded(0.14),
			}
		},
		Children: []nsgocore.Node{
			icons.Node(icon, iconSize, func() nsgocore.Color { return tint }),
		},
	}
}

func settingsSuccessColor(cx *nsgocore.Scope) nsgocore.Color {
	return sharedtheme.RoleColor(cx, "success")
}

func settingsStatusPill(cx *nsgocore.Scope, text string, running bool) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return nsgocore.View{
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Gap:          6,
			Height:       nsgocore.Pt(24),
			Padding:      nsgocore.Symmetric(0, 10),
			CornerRadius: 999,
			FlexShrink:   nsgocore.NoShrink,
		},
		StyleFunc: func() nsgocore.Style {
			if running {
				return nsgocore.Style{Background: settingsSuccessColor(cx).Faded(0.14)}
			}
			return nsgocore.Style{Background: ui.Alpha(colors.Text(), 0.07)}
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Width:        nsgocore.Pt(6),
					Height:       nsgocore.Pt(6),
					CornerRadius: 3,
					FlexShrink:   nsgocore.NoShrink,
				},
				StyleFunc: func() nsgocore.Style {
					if running {
						return nsgocore.Style{Background: settingsSuccessColor(cx)}
					}
					return nsgocore.Style{Background: colors.Muted()}
				},
			},
			nsgocore.Text{
				Content:  text,
				MaxLines: 1,
				Style:    nsgocore.Style{FontSize: 11.5, FontWeight: ui.Medium},
				StyleFunc: func() nsgocore.Style {
					if running {
						return nsgocore.Style{Color: settingsSuccessColor(cx)}
					}
					return nsgocore.Style{Color: colors.Muted()}
				},
			},
		},
	}
}

func settingsDangerActionPill(cx *nsgocore.Scope, testID, text string, onPress func()) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return nsgocore.View{
		TestID: testID,
		Role:   nsgocore.RoleButton,
		Label:  text,
		OnPress: func(nsgocore.PressEvent) {
			if onPress != nil {
				onPress()
			}
		},
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Gap:          6,
			Height:       nsgocore.Pt(24),
			Padding:      nsgocore.Symmetric(0, 10),
			CornerRadius: 999,
			FlexShrink:   nsgocore.NoShrink,
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Background: colors.Danger().Faded(0.14),
				Hover:      &nsgocore.Style{Background: colors.Danger().Faded(0.22)},
			}
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Width:        nsgocore.Pt(6),
					Height:       nsgocore.Pt(6),
					CornerRadius: 3,
					FlexShrink:   nsgocore.NoShrink,
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{Background: colors.Danger()}
				},
			},
			nsgocore.Text{
				Content:   text,
				MaxLines:  1,
				Style:     nsgocore.Style{FontSize: 11.5, FontWeight: ui.Medium},
				StyleFunc: appui.Colored(colors.Danger),
			},
			icons.Node(icons.ChevronRight, 12, colors.Danger),
		},
	}
}

func settingsKeycapBadge(cx *nsgocore.Scope, text string) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return nsgocore.View{
		Style: nsgocore.Style{
			MinWidth:       nsgocore.Pt(38),
			Height:         nsgocore.Pt(26),
			Padding:        nsgocore.Symmetric(0, 9),
			CornerRadius:   6,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			FlexShrink:     nsgocore.NoShrink,
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Background: ui.Alpha(colors.Text(), 0.065),
			}
		},
		Children: []nsgocore.Node{
			nsgocore.Text{
				Content:  text,
				MaxLines: 1,
				Style: nsgocore.Style{
					FontSize:   11.5,
					FontWeight: ui.Medium,
					FontFamily: ui.Mono,
				},
				StyleFunc: appui.Colored(colors.Muted),
			},
		},
	}
}

func settingsKeycapButton(cx *nsgocore.Scope, testID, text string, active func() bool, onPress func()) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return nsgocore.View{
		TestID: testID,
		Label:  text,
		Role:   nsgocore.RoleButton,
		OnPress: func(nsgocore.PressEvent) {
			if onPress != nil {
				onPress()
			}
		},
		Style: nsgocore.Style{
			MinWidth:       nsgocore.Pt(38),
			Height:         nsgocore.Pt(26),
			Padding:        nsgocore.Symmetric(0, 9),
			CornerRadius:   6,
			BorderWidth:    1,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			FlexShrink:     nsgocore.NoShrink,
			Cursor:         nsgocore.CursorPointer,
		},
		StyleFunc: func() nsgocore.Style {
			if active != nil && active() {
				return nsgocore.Style{
					Background:  colors.Accent().Faded(0.12),
					BorderColor: colors.Accent(),
				}
			}
			st := nsgocore.Style{
				Background:  settingsInnerBg(cx),
				BorderColor: settingsBorderColor(cx),
				Hover:       &nsgocore.Style{Background: colors.Hover()},
				Pressed:     &nsgocore.Style{Background: colors.Pressed()},
			}
			if cx == nil || !cx.Dark() {
				st.Shadows = []nsgocore.BoxShadow{
					{Offset: nsgocore.Point{Y: 1}, Blur: 1, Color: ui.Black(0.05)},
				}
			}
			return st
		},
		Children: []nsgocore.Node{
			nsgocore.Text{
				Content:  text,
				MaxLines: 1,
				Style: nsgocore.Style{
					FontSize:   11.5,
					FontWeight: ui.Medium,
					FontFamily: ui.Mono,
				},
				StyleFunc: func() nsgocore.Style {
					if active != nil && active() {
						return nsgocore.Style{Color: colors.Accent()}
					}
					return nsgocore.Style{Color: colors.Text()}
				},
			},
		},
	}
}

func settingsHistoryPill(
	cx *nsgocore.Scope,
	canBack func() bool,
	canFwd func() bool,
	backTestID string,
	backLabel string,
	fwdLabel string,
	onBack func(),
	onFwd func(),
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	btn := func(testID, label string, icon func() *icons.Icon, enabled func() bool, action func()) nsgocore.Node {
		isEnabled := func() bool { return enabled != nil && enabled() }
		return nsgocore.View{
			TestID:   testID,
			Label:    label,
			Role:     nsgocore.RoleButton,
			Disabled: func() bool { return !isEnabled() },
			OnPress: func(nsgocore.PressEvent) {
				if isEnabled() && action != nil {
					action()
				}
			},
			Style: nsgocore.Style{
				Width:          nsgocore.Pt(28),
				Height:         nsgocore.Pt(26),
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				FlexShrink:     nsgocore.NoShrink,
			},
			StyleFunc: func() nsgocore.Style {
				if isEnabled() {
					return nsgocore.Style{
						Hover:   &nsgocore.Style{Background: colors.Hover()},
						Pressed: &nsgocore.Style{Background: colors.Pressed()},
					}
				}
				return nsgocore.Style{}
			},
			Children: []nsgocore.Node{
				icons.Node(icon, 13, func() nsgocore.Color {
					if isEnabled() {
						return colors.Text()
					}
					return colors.Faint()
				}),
			},
		}
	}

	return nsgocore.View{
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Height:       nsgocore.Pt(28),
			CornerRadius: 999,
			BorderWidth:  1,
			Overflow:     nsgocore.Hidden,
			FlexShrink:   nsgocore.NoShrink,
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Background:  settingsCardBg(cx),
				BorderColor: settingsBorderColor(cx),
			}
		},
		Children: []nsgocore.Node{
			btn(backTestID, backLabel, icons.ChevronLeft, canBack, onBack),
			nsgocore.View{
				Style: nsgocore.Style{
					Width:      nsgocore.Pt(1),
					Height:     nsgocore.Pt(14),
					FlexShrink: nsgocore.NoShrink,
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{Background: settingsDividerColor(cx)}
				},
			},
			btn("settings-nav-forward", fwdLabel, icons.ChevronRight, canFwd, onFwd),
		},
	}
}

func settingsNavSearch(cx *nsgocore.Scope, glass func() bool, testID, placeholder string, value func() string, onChange func(string)) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return nsgocore.View{
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Height:       nsgocore.Pt(32),
			Padding:      nsgocore.Symmetric(0, 10),
			Gap:          6,
			CornerRadius: 999,
			BorderWidth:  1,
		},
		StyleFunc: func() nsgocore.Style {
			if glass != nil && glass() {
				return appui.GlassCapsuleStyle(cx, 9999, false)
			}
			bg := ui.Alpha(colors.Surface(), 0.78)
			if cx != nil && cx.Dark() {
				bg = ui.Alpha(colors.Text(), 0.06)
			}
			return nsgocore.Style{
				Background:  bg,
				BorderColor: settingsBorderColor(cx),
			}
		},
		Children: []nsgocore.Node{
			icons.Node(icons.Search, 13, colors.Muted),
			base.Input{
				TestID:      testID,
				Placeholder: placeholder,
				Value:       value,
				OnChange:    onChange,
				Style: nsgocore.Style{
					FlexGrow:    1,
					FlexShrink:  nsgocore.Shrink(1),
					MinWidth:    nsgocore.Pt(0),
					Height:      nsgocore.Pt(30),
					FontSize:    12.5,
					BorderWidth: 0,
					Background:  nsgocore.Transparent,
					Padding:     nsgocore.All(0),
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{
						Color:            colors.Text(),
						PlaceholderColor: colors.Muted(),
						Background:       nsgocore.Transparent,
						BorderColor:      nsgocore.Transparent,
					}
				},
			},
		},
	}
}

func settingsActionRow(cx *nsgocore.Scope, title, description, path string, action nsgocore.Node) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	texts := []nsgocore.Node{
		appui.Text(title, 13.5, ui.Medium, colors.Text),
	}
	if description != "" {
		desc := appui.Text(description, 11.5, ui.Regular, colors.Muted)
		desc.Style.LineHeight = 16
		texts = append(texts, desc)
	}
	if path != "" {
		texts = append(texts, nsgocore.Text{
			Content:  path,
			MaxLines: 1,
			Style: nsgocore.Style{
				FontSize:   11,
				FontFamily: ui.Mono,
				Margin:     nsgocore.Edges{Top: 2},
			},
			StyleFunc: appui.Colored(colors.Muted),
		})
	}
	return nsgocore.View{
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Gap:            16,
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style:    nsgocore.Style{FlexGrow: 1, FlexShrink: nsgocore.Shrink(1), MinWidth: nsgocore.Pt(0), Gap: 2},
				Children: texts,
			},
			nsgocore.View{
				Style:    nsgocore.Style{FlexShrink: nsgocore.NoShrink},
				Children: []nsgocore.Node{action},
			},
		},
	}
}
