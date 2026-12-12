package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// SettingsNavItem is one destination of a settings sidebar.
type SettingsNavItem struct {
	ID    string
	Label string
	Icon  func() *nsgocore.SVG
	Badge string
}

// SettingsNavGroup is a titled group of settings destinations.
type SettingsNavGroup struct {
	Title string
	Items []SettingsNavItem
}

// SettingsLayoutSpec configures the settings window's left navigation and the
// page shown beside it, as Pond's settings sidebar and page.
type SettingsLayoutSpec struct {
	TestID        string
	Groups        []SettingsNavGroup
	Active        func() string
	OnSelect      func(id string)
	Content       []nsgocore.Node
	ContentTestID string
	NavWidth      nsgocore.Points
	Style         nsgocore.Style

	// UIStyle selects the unified two-pane settings layout or a compact
	// platform-native single list.
	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

// SettingsLayout renders the settings layout with the app's UIStyle.
func SettingsLayout(cx *nsgocore.Scope, spec SettingsLayoutSpec) nsgocore.Node {
	return UIStyleNode(spec.UIStyle, func(cx *nsgocore.Scope) nsgocore.Node {
		return nativeSettingsLayout(cx, spec)
	}, func(cx *nsgocore.Scope) nsgocore.Node {
		return styledSettingsLayout(cx, spec)
	})
}

func styledSettingsLayout(cx *nsgocore.Scope, spec SettingsLayoutSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	width := spec.NavWidth
	if width <= 0 {
		width = AdaptivePoints(cx, 196, 220)
	}
	nav := make([]nsgocore.Node, 0, len(spec.Groups)*2)
	for _, group := range spec.Groups {
		g := group
		if g.Title != "" {
			nav = append(nav, nsgocore.View{
				Style: nsgocore.Style{Padding: nsgocore.Symmetric(4, 8)},
				Children: []nsgocore.Node{
					nsui.Text(g.Title, 11, nsui.Medium, colors.Muted),
				},
			})
		}
		for _, item := range g.Items {
			it := item
			selected := func() bool { return spec.Active != nil && spec.Active() == it.ID }
			rowChildren := make([]nsgocore.Node, 0, 3)
			if it.Icon != nil {
				rowChildren = append(rowChildren, nsui.Icon(it.Icon, 15, func() nsgocore.Color {
					if selected() {
						return colors.Accent()
					}
					return colors.Muted()
				}))
			}
			rowChildren = append(rowChildren, nsgocore.Text{
				Content:  it.Label,
				MaxLines: 1,
				Style:    nsgocore.Style{FontSize: 13, FlexGrow: 1},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{Color: colors.Text()}
				},
			})
			if it.Badge != "" {
				rowChildren = append(rowChildren, Badge(it.Badge, nsui.BadgeNeutral))
			}
			nav = append(nav, nsgocore.View{
				TestID: spec.TestID + "-nav-" + it.ID,
				Label:  it.Label,
				Role:   nsgocore.RoleButton,
				OnPress: func(nsgocore.PressEvent) {
					if spec.OnSelect != nil {
						spec.OnSelect(it.ID)
					}
				},
				Style: nsgocore.Style{
					Direction:    nsgocore.Row,
					AlignItems:   nsgocore.AlignCenter,
					Gap:          8,
					MinHeight:    nsgocore.Pt(AdaptivePoints(cx, 30, MobileRowMinHeight)),
					Padding:      nsgocore.Symmetric(0, 8),
					CornerRadius: UnifiedCornerRadius,
				},
				StyleFunc: func() nsgocore.Style {
					if selected() {
						return nsgocore.Style{
							Background: nsui.Alpha(colors.Accent(), 0.12),
							Transition: MotionTransition(cx, spec.MotionMode, spec.ReducedMotion, UnifiedHoverTransition),
						}
					}
					return nsgocore.Style{
						Hover: UnifiedHover(cx, spec.MotionMode, spec.ReducedMotion, colors.Hover()),
					}
				},
				Children: rowChildren,
			})
		}
	}
	navColumn := nsgocore.View{
		Style: nsgocore.Style{
			Width: nsgocore.Pt(width),
			Gap:   2,
		},
		Children: nav,
	}
	content := []nsgocore.Node{
		nsgocore.View{
			TestID: spec.ContentTestID,
			Style: nsgocore.Style{
				Gap:      16,
				Padding:  nsgocore.All(16),
				FlexGrow: 1,
				Overflow: nsgocore.OverflowScroll,
			},
			Children: spec.Content,
		},
	}
	if IsMobileScope(cx) {
		return nsgocore.View{
			TestID: spec.TestID,
			Style:  nsgocore.Style{Direction: nsgocore.Column, Gap: 12, FlexGrow: 1}.Merge(spec.Style),
			Children: []nsgocore.Node{
				nsgocore.View{Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 4}, Children: nav},
				nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}, Children: content},
			},
		}
	}
	return nsgocore.View{
		TestID: spec.TestID,
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignStretch,
			Gap:        AdaptivePoints(cx, 12, 16),
			FlexGrow:   1,
		}.Merge(spec.Style),
		Children: []nsgocore.Node{
			navColumn,
			nsgocore.View{
				Style: nsgocore.Style{
					FlexGrow:     1,
					CornerRadius: UnifiedCardRadius,
					BorderWidth:  1,
					BorderColor:  colors.Border(),
					Background:   colors.Surface(),
					Overflow:     nsgocore.Hidden,
				},
				Children: content,
			},
		},
	}
}

func nativeSettingsLayout(cx *nsgocore.Scope, spec SettingsLayoutSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	nav := make([]nsgocore.Node, 0, len(spec.Groups))
	for _, group := range spec.Groups {
		for _, item := range group.Items {
			it := item
			nav = append(nav, ButtonNode(ButtonSpec{
				TestID:     spec.TestID + "-nav-" + it.ID,
				Text:       it.Label,
				Icon:       it.Icon,
				Variant:    nsui.ButtonGhost,
				Size:       nsui.SizeSmall,
				AlignStart: true,
				OnPress: func() {
					if spec.OnSelect != nil {
						spec.OnSelect(it.ID)
					}
				},
			}))
		}
	}
	return nsgocore.View{
		TestID: spec.TestID,
		Style: nsgocore.Style{
			Direction: nsgocore.Column,
			Gap:       12,
			Padding:   nsgocore.All(12),
		}.Merge(spec.Style),
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Direction:    nsgocore.Row,
					Gap:          4,
					BorderWidth:  1,
					BorderColor:  colors.Line(),
					CornerRadius: 6,
					Padding:      nsgocore.All(2),
				},
				Children: nav,
			},
			nsgocore.View{
				TestID:   spec.ContentTestID,
				Style:    nsgocore.Style{Gap: 16},
				Children: spec.Content,
			},
		},
	}
}

// SettingsSectionSpec configures a settings page section.
type SettingsSectionSpec struct {
	TestID      string
	Title       string
	Description string
	Footer      string
	Children    []nsgocore.Node
	Style       nsgocore.Style

	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

// SettingsSection renders a settings section with the app's UIStyle.
func SettingsSection(cx *nsgocore.Scope, spec SettingsSectionSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	header := make([]nsgocore.Node, 0, 2)
	if spec.Title != "" {
		header = append(header, nsui.Text(spec.Title, AdaptivePoints(cx, 13, 15), nsui.Semibold, colors.Text))
	}
	if spec.Description != "" {
		header = append(header, nsui.Text(spec.Description, AdaptivePoints(cx, 11, 12), nsui.Regular, colors.Muted))
	}
	children := append([]nsgocore.Node{}, header...)
	children = append(children, spec.Children...)
	if spec.Footer != "" {
		children = append(children, nsui.Text(spec.Footer, 11, nsui.Regular, colors.Muted))
	}
	st := nsgocore.Style{
		Direction:    nsgocore.Column,
		Gap:          UnifiedRowGap,
		Padding:      nsgocore.All(AdaptivePoints(cx, 12, 14)),
		CornerRadius: UnifiedCornerRadius,
		BorderWidth:  1,
		BorderColor:  colors.Border(),
		Background:   colors.Surface(),
	}.Merge(spec.Style)
	if IsNativeUIStyle(spec.UIStyle) {
		st.CornerRadius = 0
		st.BorderWidth = 0
		st.BorderColors = nsgocore.EdgeColors{Bottom: colors.Line()}
		st.Borders = nsgocore.Edges{Bottom: 1}
		st.Padding = nsgocore.Symmetric(12, 0)
	}
	return nsgocore.View{
		TestID: spec.TestID,
		Style:  st,
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{Transition: MotionTransition(cx, spec.MotionMode, spec.ReducedMotion, UnifiedHoverTransition)}
		},
		Children: children,
	}
}

// SettingsRowSpec configures one settings row: a title and description with a
// control at the trailing edge, as Pond's field-control.
type SettingsRowSpec struct {
	TestID      string
	Title       string
	Description string
	Leading     nsgocore.Node
	Control     nsgocore.Node
	OnPress     func()
	Disabled    func() bool
	Style       nsgocore.Style

	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

// SettingsRow renders one settings row with the app's UIStyle.
func SettingsRow(cx *nsgocore.Scope, spec SettingsRowSpec) nsgocore.Node {
	return UIStyleNode(spec.UIStyle, func(cx *nsgocore.Scope) nsgocore.Node {
		return nsui.FormRow{
			Title:    spec.Title,
			Detail:   spec.Description,
			Leading:  spec.Leading,
			Control:  spec.Control,
			OnPress:  spec.OnPress,
			Disabled: spec.Disabled,
			TestID:   spec.TestID,
		}
	}, func(cx *nsgocore.Scope) nsgocore.Node {
		return styledSettingsRow(cx, spec)
	})
}

func styledSettingsRow(cx *nsgocore.Scope, spec SettingsRowSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	children := make([]nsgocore.Node, 0, 3)
	if spec.Leading != nil {
		children = append(children, spec.Leading)
	}
	textColumn := []nsgocore.Node{
		nsui.Text(spec.Title, AdaptivePoints(cx, 13, 15), nsui.Regular, colors.Text),
	}
	if spec.Description != "" {
		desc := nsui.Text(spec.Description, AdaptivePoints(cx, 11, 12), nsui.Regular, colors.Muted)
		desc.MaxLines = 3
		textColumn = append(textColumn, desc)
	}
	children = append(children, nsgocore.View{
		Style:    nsgocore.Style{FlexGrow: 1, Gap: 1},
		Children: textColumn,
	})
	if spec.Control != nil {
		children = append(children, spec.Control)
	}
	return nsgocore.View{
		TestID:   spec.TestID,
		Role:     nsgocore.RoleButton,
		Label:    spec.Title,
		Disabled: spec.Disabled,
		OnPress: func(nsgocore.PressEvent) {
			if spec.OnPress != nil {
				spec.OnPress()
			}
		},
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Gap:          10,
			MinHeight:    nsgocore.Pt(AdaptivePoints(cx, 36, MobileRowMinHeight)),
			Padding:      nsgocore.Symmetric(6, 10),
			CornerRadius: UnifiedCornerRadius,
		}.Merge(spec.Style),
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Hover:    UnifiedHover(cx, spec.MotionMode, spec.ReducedMotion, colors.Hover()),
				Disabled: nsui.Dimmed(),
			}
		},
		Children: children,
	}
}

// SettingsGroupSpec configures a titled group of settings rows.
type SettingsGroupSpec struct {
	TestID   string
	Title    string
	Children []nsgocore.Node
	Style    nsgocore.Style
	UIStyle  func() UIStyle
}

// SettingsGroup renders a titled group of settings rows with the app's UIStyle.
func SettingsGroup(cx *nsgocore.Scope, spec SettingsGroupSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	children := make([]nsgocore.Node, 0, len(spec.Children)+1)
	if spec.Title != "" {
		children = append(children, nsgocore.View{
			Style: nsgocore.Style{Padding: nsgocore.Symmetric(0, 2)},
			Children: []nsgocore.Node{
				nsui.Text(spec.Title, 11, nsui.Medium, colors.Muted),
			},
		})
	}
	children = append(children, spec.Children...)
	st := nsgocore.Style{
		Direction: nsgocore.Column,
		Gap:       2,
	}
	if IsNativeUIStyle(spec.UIStyle) {
		st.Gap = 0
		st.BorderWidth = 1
		st.BorderColor = colors.Line()
		st.CornerRadius = 6
	}
	return nsgocore.View{
		TestID:   spec.TestID,
		Style:    st.Merge(spec.Style),
		Children: children,
	}
}
