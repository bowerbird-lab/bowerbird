package ui

import (
	"fmt"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// GlassCapsuleGroup wraps compact toolbar action clusters and switches to
// Liquid Glass capsule chrome when glass returns true.
func GlassCapsuleGroup(cx *nsgocore.Scope, glass func() bool, testID string, gap nsgocore.Points, glassPadding nsgocore.Edges, children ...nsgocore.Node) nsgocore.Node {
	return nsgocore.View{
		TestID: testID,
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			Gap:        gap,
		},
		StyleFunc: func() nsgocore.Style {
			if glass != nil && glass() {
				return GlassCapsuleStyle(cx, 12, true).Merge(nsgocore.Style{
					Padding: glassPadding,
				})
			}
			return nsgocore.Style{}
		},
		Children: children,
	}
}

// ChromeBarSpec configures a horizontal toolbar/strip frame that adapts between
// Liquid Glass and standard bordered chrome.
type ChromeBarSpec struct {
	TestID        string
	Style         nsgocore.Style
	GlassRadius   nsgocore.Points
	GlassMargin   nsgocore.Edges
	StandardBg    func() nsgocore.Color
	StandardEdges nsgocore.Edges
	Children      []nsgocore.Node
}

// ChromeBar renders a horizontal toolbar/strip frame.
func ChromeBar(cx *nsgocore.Scope, glass func() bool, spec ChromeBarSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	radius := spec.GlassRadius
	if radius <= 0 {
		radius = 12
	}
	bgFn := spec.StandardBg
	if bgFn == nil {
		bgFn = colors.Surface
	}
	return nsgocore.View{
		TestID: spec.TestID,
		Style:  spec.Style,
		StyleFunc: func() nsgocore.Style {
			if glass != nil && glass() {
				return GlassPanelStyle(cx, radius).Merge(nsgocore.Style{
					Margin:      spec.GlassMargin,
					BorderColor: nsgocore.Transparent,
				})
			}
			return nsgocore.Style{
				Background:  bgFn(),
				Borders:     spec.StandardEdges,
				BorderColor: colors.Border(),
			}
		},
		Children: spec.Children,
	}
}

// SurfaceBoxSpec configures a bordered Surface card or interactive list row.
type SurfaceBoxSpec struct {
	TestID          string
	Label           string
	Style           nsgocore.Style
	StyleFunc       func() nsgocore.Style
	Hoverable       bool
	Highlighted     func() bool
	OnPress         func(nsgocore.PressEvent)
	OnContextMenu   func(nsgocore.ContextMenuEvent)
	Drop            *DropBinding
	OnFileDragEnter func()
	OnFileDragLeave func()
	OnFileDrop      func([]string)
	Children        []nsgocore.Node
}

// SurfaceBox renders a theme-consistent Surface container with Border styling,
// optional hover/press feedback, and optional accent highlight (for drop targets).
func SurfaceBox(cx *nsgocore.Scope, spec SurfaceBoxSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	mobile := IsMobileScope(cx)
	st := spec.Style
	if st.BorderWidth == 0 {
		st.BorderWidth = 1
	}
	var zeroLen nsgocore.Length
	if mobile && spec.OnPress != nil && st.MinHeight == zeroLen && st.Height == zeroLen {
		st.MinHeight = nsgocore.Pt(MobileRowMinHeight)
	}
	highlighted := spec.Highlighted
	onDragEnter := spec.OnFileDragEnter
	onDragLeave := spec.OnFileDragLeave
	onDrop := spec.OnFileDrop
	if spec.Drop != nil {
		if highlighted == nil {
			highlighted = spec.Drop.Highlighted
		}
		if onDragEnter == nil {
			onDragEnter = spec.Drop.OnFileDragEnter
		}
		if onDragLeave == nil {
			onDragLeave = spec.Drop.OnFileDragLeave
		}
		if onDrop == nil {
			onDrop = spec.Drop.OnFileDrop
		}
	}
	return nsgocore.View{
		TestID:          spec.TestID,
		Label:           spec.Label,
		Style:           st,
		OnPress:         spec.OnPress,
		OnContextMenu:   spec.OnContextMenu,
		OnFileDragEnter: onDragEnter,
		OnFileDragLeave: onDragLeave,
		OnFileDrop:      onDrop,
		StyleFunc: func() nsgocore.Style {
			bg := colors.Surface()
			border := colors.Border()
			if highlighted != nil && highlighted() {
				bg = colors.Accent().Faded(0.16)
				border = colors.Accent()
			}
			var out nsgocore.Style
			if spec.StyleFunc != nil {
				out = spec.StyleFunc()
			}
			out.Background = bg
			out.BorderColor = border
			if spec.Hoverable {
				if mobile {
					out.Pressed = &nsgocore.Style{Background: colors.Hover()}
				} else {
					out.Hover = &nsgocore.Style{Background: colors.Hover()}
				}
			}
			return out
		},
		Children: spec.Children,
	}
}

// HairlineDivider renders a 1pt horizontal separator using the theme border color.
func HairlineDivider(cx *nsgocore.Scope, margin nsgocore.Edges) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	return nsgocore.View{
		Style:     nsgocore.Style{Height: nsgocore.Pt(1), Margin: margin},
		StyleFunc: nsui.Filled(colors.Border),
	}
}

// EmptyState renders a centred placeholder card with an icon, title, subtitle
// and optional primary call-to-action button.
func EmptyState(cx *nsgocore.Scope, icon func() *nsgocore.SVG, title, subtitle, actionLabel string, onAction func(), testID string) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	badgeSize := AdaptivePoints(cx, 52, 60)
	iconSize := AdaptivePoints(cx, 24, 28)
	titleSize := AdaptivePoints(cx, 15, 17)
	subSize := AdaptivePoints(cx, 13, 14)

	var children []nsgocore.Node
	if icon != nil {
		children = append(children, nsgocore.View{
			Style: nsgocore.Style{
				Width:          nsgocore.Pt(badgeSize),
				Height:         nsgocore.Pt(badgeSize),
				CornerRadius:   badgeSize / 2,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{
					Background:  colors.Inset(),
					BorderWidth: 1,
					BorderColor: colors.Border(),
				}
			},
			Children: []nsgocore.Node{nsui.Icon(icon, iconSize, colors.Muted)},
		})
	}
	if title != "" {
		children = append(children, nsui.Text(title, titleSize, nsui.Semibold, colors.Text))
	}
	if subtitle != "" {
		children = append(children, nsgocore.Text{
			Content: subtitle,
			Style: nsgocore.Style{
				FontSize:   subSize,
				LineHeight: AdaptivePoints(cx, 18, 20),
				TextAlign:  nsgocore.TextAlignCenter,
				MaxWidth:   nsgocore.Pt(AdaptivePoints(cx, 340, 300)),
			},
			StyleFunc: nsui.Colored(colors.Muted),
		})
	}
	if actionLabel != "" && onAction != nil {
		btnID := ""
		if testID != "" {
			btnID = testID + "-action"
		}
		children = append(children, Button(ButtonSpec{
			TestID:  btnID,
			Text:    actionLabel,
			Variant: nsui.ButtonPrimary,
			OnPress: onAction,
			Style:   nsgocore.Style{Margin: nsgocore.Edges{Top: 6}},
		}))
	}
	return nsgocore.View{
		TestID: testID,
		Style: nsgocore.Style{
			FlexGrow:       1,
			MinHeight:      nsgocore.Pt(220),
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			Gap:            AdaptivePoints(cx, 8, 10),
			Padding:        nsgocore.All(AdaptivePoints(cx, 24, 20)),
		},
		Children: children,
	}
}

// SectionHeader renders a compact muted header label with an optional trailing node.
func SectionHeader(cx *nsgocore.Scope, title string, trailing nsgocore.Node) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	fontSize := AdaptivePoints(cx, 11, 12)
	children := []nsgocore.Node{
		nsui.Text(title, fontSize, nsui.Semibold, colors.Muted),
	}
	if trailing != nil {
		children = append(children, trailing)
	}
	return nsgocore.View{
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Gap:            8,
			MinHeight:      nsgocore.Pt(AdaptivePoints(cx, 0, 28)),
		},
		Children: children,
	}
}

// FormatBytes formats a byte size into a compact human-readable string.
func FormatBytes(size int64) string {
	if size <= 0 {
		return "0 B"
	}
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}
	div, exp := int64(unit), 0
	for n := size / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	suffixes := []string{"KB", "MB", "GB", "TB"}
	if exp >= len(suffixes) {
		exp = len(suffixes) - 1
	}
	return fmt.Sprintf("%.1f %s", float64(size)/float64(div), suffixes[exp])
}
