package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"github.com/owocc/bowerbird/shared/icons"
)

// AlertVariant selects an inline alert's tone.
type AlertVariant uint8

const (
	AlertInfo AlertVariant = iota
	AlertSuccess
	AlertWarning
	AlertDanger
)

// AlertSpec configures an inline alert: an icon, a title, a description and
// an optional action.
type AlertSpec struct {
	TestID          string
	Variant         AlertVariant
	Title           string
	TitleFunc       func() string
	Description     string
	DescriptionFunc func() string
	ActionLabel     string
	OnAction        func()
	DismissLabel    string
	OnDismiss       func()
	Style           nsgocore.Style

	// UIStyle selects the unified tinted alert or the platform-native
	// neutral alert surface.
	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

// Alert renders an inline alert with the app's UIStyle.
func Alert(cx *nsgocore.Scope, spec AlertSpec) nsgocore.Node {
	return UIStyleNode(spec.UIStyle, func(cx *nsgocore.Scope) nsgocore.Node {
		return nativeAlert(cx, spec)
	}, func(cx *nsgocore.Scope) nsgocore.Node {
		return styledAlert(cx, spec)
	})
}

func styledAlert(cx *nsgocore.Scope, spec AlertSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	tint, icon := alertTint(cx, spec.Variant)
	title := spec.Title
	titleFunc := spec.TitleFunc
	if titleFunc == nil {
		titleFunc = func() string { return title }
	}
	desc := spec.Description
	descFunc := spec.DescriptionFunc
	if descFunc == nil {
		descFunc = func() string { return desc }
	}

	content := []nsgocore.Node{
		nsui.Icon(icon, 16, func() nsgocore.Color { return tint }),
		nsgocore.View{
			Style: nsgocore.Style{FlexGrow: 1, Gap: 2},
			Children: []nsgocore.Node{
				nsui.Textf(titleFunc, 13, nsui.Medium, colors.Text),
				nsgocore.Show{
					When: func() bool { return descFunc() != "" },
					Then: func(*nsgocore.Scope) nsgocore.Node {
						return nsui.Textf(descFunc, 12, nsui.Regular, colors.Muted)
					},
				},
			},
		},
	}
	if spec.ActionLabel != "" && spec.OnAction != nil {
		content = append(content, baseOutlineButtonNode(cx, spec.ActionLabel, spec.OnAction))
	}
	if spec.OnDismiss != nil {
		label := spec.DismissLabel
		if label == "" {
			label = "Dismiss"
		}
		content = append(content, GhostIconButton("", icons.X, label, 20, spec.OnDismiss))
	}
	return nsgocore.View{
		TestID: spec.TestID,
		Role:   nsgocore.RoleAlert,
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Gap:          10,
			Padding:      nsgocore.Symmetric(10, 12),
			CornerRadius: UnifiedCornerRadius,
			BorderWidth:  1,
			BorderColor:  nsui.Alpha(tint, 0.35),
			Background:   nsui.Alpha(tint, 0.10),
		}.Merge(spec.Style),
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Transition: MotionTransition(cx, spec.MotionMode, spec.ReducedMotion, UnifiedRevealTransition),
			}
		},
		Children: content,
	}
}

func nativeAlert(cx *nsgocore.Scope, spec AlertSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	tint, icon := alertTint(cx, spec.Variant)
	title := spec.Title
	titleFunc := spec.TitleFunc
	if titleFunc == nil {
		titleFunc = func() string { return title }
	}
	desc := spec.Description
	descFunc := spec.DescriptionFunc
	if descFunc == nil {
		descFunc = func() string { return desc }
	}
	children := []nsgocore.Node{
		nsui.Icon(icon, 16, func() nsgocore.Color { return tint }),
		nsgocore.View{
			Style: nsgocore.Style{FlexGrow: 1, Gap: 2},
			Children: []nsgocore.Node{
				nsui.Textf(titleFunc, 13, nsui.Regular, colors.Text),
				nsgocore.Show{
					When: func() bool { return descFunc() != "" },
					Then: func(*nsgocore.Scope) nsgocore.Node {
						return nsui.Textf(descFunc, 12, nsui.Regular, colors.Muted)
					},
				},
			},
		},
	}
	if spec.ActionLabel != "" && spec.OnAction != nil {
		children = append(children, baseOutlineButtonNode(cx, spec.ActionLabel, spec.OnAction))
	}
	return nsgocore.View{
		TestID: spec.TestID,
		Role:   nsgocore.RoleAlert,
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Gap:          10,
			Padding:      nsgocore.Symmetric(10, 12),
			CornerRadius: 6,
			BorderWidth:  1,
			BorderColor:  colors.Line(),
			Background:   colors.Surface(),
		}.Merge(spec.Style),
		Children: children,
	}
}

func alertTint(cx *nsgocore.Scope, variant AlertVariant) (nsgocore.Color, func() *nsgocore.SVG) {
	colors := nsui.ColorsOf(cx)
	switch variant {
	case AlertSuccess:
		return colors.Up(), icons.Check
	case AlertWarning:
		return colors.Warn(), icons.Info
	case AlertDanger:
		return colors.Danger(), icons.X
	default:
		return colors.Info(), icons.Info
	}
}

// baseOutlineButtonNode is a compact unified outline action used inside alerts.
func baseOutlineButtonNode(cx *nsgocore.Scope, text string, onPress func()) nsgocore.Node {
	return ButtonNode(ButtonSpec{
		Text:    text,
		Variant: nsui.ButtonOutline,
		Size:    nsui.SizeSmall,
		OnPress: onPress,
	})
}
