package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"github.com/owocc/bowerbird/shared/icons"
)

// BadgeSpec configures a compact status badge.
type BadgeSpec struct {
	TestID  string
	Text    string
	Variant nsui.BadgeVariant
	Style   nsgocore.Style

	// UIStyle selects the unified styled badge or the platform-native one.
	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

// BadgeNode renders a badge with the app's UIStyle.
func BadgeNode(cx *nsgocore.Scope, spec BadgeSpec) nsgocore.Node {
	if IsNativeUIStyle(spec.UIStyle) {
		return nsui.Badge{
			TestID:  spec.TestID,
			Text:    spec.Text,
			Variant: spec.Variant,
			Style:   spec.Style,
		}
	}
	st := nsgocore.Style{
		CornerRadius: 999,
		FontSize:     AdaptivePoints(cx, 11, 12),
		FontWeight:   nsui.Medium,
		Padding:      nsgocore.Symmetric(AdaptivePoints(cx, 2, 3), AdaptivePoints(cx, 7, 8)),
	}.Merge(spec.Style)
	if spec.MotionMode != nil || spec.ReducedMotion != nil {
		st.Transition = MotionTransition(cx, spec.MotionMode, spec.ReducedMotion, UnifiedHoverTransition)
	}
	return nsui.Badge{
		TestID:  spec.TestID,
		Text:    spec.Text,
		Variant: spec.Variant,
		Style:   st,
	}
}

// Badge renders a compact status badge.
func Badge(text string, variant nsui.BadgeVariant) nsui.Badge {
	var st nsgocore.Style
	if IsMobile() {
		st.FontSize = 12
		st.Padding = nsgocore.Symmetric(3, 8)
	}
	return nsui.Badge{
		Text:    text,
		Variant: variant,
		Style:   st,
	}
}

// Chip renders a capsule pill with an optional leading icon, active highlight,
// press handler, and remove button, expanding touch targets on mobile.
func Chip(cx *nsgocore.Scope, icon func() *nsgocore.SVG, label string, active func() bool, onPress func(), onRemove func(), testID string) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	isActive := func() bool { return active != nil && active() }

	fg := func() nsgocore.Color {
		if isActive() {
			return colors.OnAccent()
		}
		return colors.Text()
	}

	var press func(nsgocore.PressEvent)
	if onPress != nil {
		press = func(nsgocore.PressEvent) { onPress() }
	}

	iconSize := AdaptivePoints(cx, 11, 14)
	fontSize := AdaptivePoints(cx, 12, 13)
	minH := AdaptivePoints(cx, 0, MobileChipMinHeight)
	padV := AdaptivePoints(cx, 3, 6)
	padH := AdaptivePoints(cx, 8, 12)
	removeSize := AdaptivePoints(cx, 16, 24)
	removeIconSize := AdaptivePoints(cx, 10, 12)

	children := make([]nsgocore.Node, 0, 3)
	if icon != nil {
		children = append(children, nsui.Icon(icon, iconSize, fg))
	}
	children = append(children, nsgocore.Text{
		Content:  label,
		MaxLines: 1,
		Style:    nsgocore.Style{FontSize: fontSize, FontWeight: nsui.Medium},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{Color: fg()}
		},
	})

	if onRemove != nil {
		removeID := ""
		if testID != "" {
			removeID = testID + "-remove"
		}
		children = append(children, nsgocore.View{
			TestID:  removeID,
			Label:   "Remove " + label,
			OnPress: func(nsgocore.PressEvent) { onRemove() },
			Style: nsgocore.Style{
				Width:          nsgocore.Pt(removeSize),
				Height:         nsgocore.Pt(removeSize),
				CornerRadius:   removeSize / 2,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
			},
			Children: []nsgocore.Node{nsui.Icon(icons.X, removeIconSize, fg)},
		})
	}

	st := nsgocore.Style{
		Direction:    nsgocore.Row,
		AlignItems:   nsgocore.AlignCenter,
		Gap:          AdaptivePoints(cx, 5, 6),
		Padding:      nsgocore.Symmetric(padV, padH),
		CornerRadius: 999,
		BorderWidth:  1,
		BorderCurve:  nsgocore.BorderCurveContinuous,
	}
	if minH > 0 {
		st.MinHeight = nsgocore.Pt(minH)
	}

	return nsgocore.View{
		TestID:  testID,
		Label:   label,
		OnPress: press,
		Style:   st,
		StyleFunc: func() nsgocore.Style {
			if isActive() {
				return nsgocore.Style{
					Background:  colors.AccentFill(),
					BorderColor: colors.AccentFill(),
				}
			}
			return nsgocore.Style{
				Background:  colors.Surface(),
				BorderColor: colors.Border(),
				Hover:       &nsgocore.Style{Background: colors.Hover()},
			}
		},
		Children: children,
	}
}

// TagChip renders a tag capsule with optional selection toggle and remove button.
func TagChip(cx *nsgocore.Scope, label string, active func() bool, onPress func(), onRemove func(), testID string) nsgocore.Node {
	return Chip(cx, icons.Tag, label, active, onPress, onRemove, testID)
}

// FolderChip renders a folder capsule with optional selection toggle and remove button.
func FolderChip(cx *nsgocore.Scope, label string, active func() bool, onPress func(), onRemove func(), testID string) nsgocore.Node {
	return Chip(cx, icons.Folder, label, active, onPress, onRemove, testID)
}
