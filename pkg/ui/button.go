package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/owocc/bowerbird/shared/icons"
)

func buttonIconColor(cx *nsgocore.Scope, variant nsui.ButtonVariant) func() nsgocore.Color {
	colors := nsui.ColorsOf(cx)
	switch variant {
	case nsui.ButtonPrimary:
		return colors.OnAccent
	case nsui.ButtonTinted:
		return colors.Accent
	case nsui.ButtonDanger:
		return colors.Danger
	default:
		return colors.Text
	}
}

type ButtonSpec struct {
	TestID     string
	Label      string
	Text       string
	TextFunc   func() string
	Icon       func() *icons.Icon
	Variant    nsui.ButtonVariant
	Size       nsui.Size
	FullWidth  bool
	AlignStart bool
	Disabled   func() bool
	Style      nsgocore.Style
	OnPress    func()

	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

func ButtonFor(cx *nsgocore.Scope, spec ButtonSpec) nsui.Button {
	st := spec.Style
	if spec.FullWidth {
		st.Width = nsgocore.Pct(100)
	}
	if spec.AlignStart {
		st.JustifyContent = nsgocore.JustifyStart
	}
	if IsMobile() || (cx != nil && IsMobileScope(cx)) {
		floor := MobileButtonMinHeight
		if spec.Size == nsui.SizeSmall {
			floor = MobileSmallButtonHeight
		}
		var zeroLen nsgocore.Length
		if st.MinHeight == zeroLen && st.Height == zeroLen {
			st.MinHeight = nsgocore.Pt(floor)
		}
		if st.FontSize <= 0 {
			if spec.Size == nsui.SizeSmall {
				st.FontSize = 13
			} else {
				st.FontSize = 15
			}
		}
	}
	var iconFn func() *nsgocore.SVG
	if spec.Icon != nil && cx != nil {
		fg := buttonIconColor(cx, spec.Variant)
		iconFn = func() *nsgocore.SVG { return icons.SVG(spec.Icon, fg()) }
	} else if spec.Icon != nil {
		iconFn = func() *nsgocore.SVG { return icons.SVG(spec.Icon, 0) }
	}
	return nsui.Button{
		TestID:   spec.TestID,
		Label:    spec.Label,
		Text:     spec.Text,
		TextFunc: spec.TextFunc,
		Icon:     iconFn,
		Variant:  spec.Variant,
		Size:     spec.Size,
		Disabled: spec.Disabled,
		Style:    st,
		OnPress:  spec.OnPress,
	}
}

func Button(spec ButtonSpec) nsgocore.Node {
	return nsgocore.Func(func(cx *nsgocore.Scope) nsgocore.Node {
		return ButtonFor(cx, spec)
	})
}

func ButtonNode(spec ButtonSpec) nsgocore.Node {
	return UIStyleNode(spec.UIStyle, func(cx *nsgocore.Scope) nsgocore.Node {
		return nativeButtonNode(cx, spec)
	}, func(cx *nsgocore.Scope) nsgocore.Node {
		return Button(spec)
	})
}

func nativeButtonNode(cx *nsgocore.Scope, spec ButtonSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	height := nsui.ButtonHeight
	fontSize := nsgocore.Points(13)
	padX := nsgocore.Points(12)
	radius := UnifiedCornerRadius
	background := colors.Surface()
	border := colors.Border()
	textColor := colors.Text()

	switch spec.Variant {
	case nsui.ButtonPrimary:
		background, border, textColor = colors.AccentFill(), colors.AccentFill(), colors.OnAccent()
	case nsui.ButtonSecondary, nsui.ButtonOutline:
		background = colors.Background()
	case nsui.ButtonGhost:
		background, border = nsgocore.Transparent, nsgocore.Transparent
	case nsui.ButtonDanger:
		background, border, textColor = colors.Danger(), colors.Danger(), colors.OnAccent()
	}
	if spec.Size == nsui.SizeSmall {
		height = 24
		fontSize = 12
		padX = 9
	}
	if IsMobile() || (cx != nil && IsMobileScope(cx)) {
		height = MinPoints(height, MobileButtonMinHeight)
	}
	st := nsgocore.Style{
		Direction:      nsgocore.Row,
		AlignItems:     nsgocore.AlignCenter,
		JustifyContent: nsgocore.JustifyCenter,
		Height:         nsgocore.Pt(height),
		MinHeight:      nsgocore.Pt(height),
		Padding:        nsgocore.Symmetric(0, padX),
		Gap:            6,
		CornerRadius:   radius,
		BorderWidth:    1,
		Background:     background,
		BorderColor:    border,
	}.Merge(spec.Style)
	if spec.FullWidth {
		st.Width = nsgocore.Pct(100)
	}
	if spec.AlignStart {
		st.JustifyContent = nsgocore.JustifyStart
	}

	var children []nsgocore.Node
	if spec.Icon != nil {
		children = append(children, icons.Node(spec.Icon, 14, func() nsgocore.Color { return textColor }))
	}
	text := spec.Text
	textFunc := spec.TextFunc
	if textFunc == nil {
		textFunc = func() string { return text }
	}
	children = append(children, nsui.Textf(textFunc, fontSize, nsui.Medium, func() nsgocore.Color { return textColor }))

	label := spec.Text
	if label == "" {
		label = spec.TestID
	}
	return base.Button{
		TestID: spec.TestID,
		Label:  label,
		OnPress: func(nsgocore.PressEvent) {
			if spec.OnPress != nil {
				spec.OnPress()
			}
		},
		Disabled: spec.Disabled,
		Style:    st,
		StyleFunc: func() nsgocore.Style {
			if spec.Variant == nsui.ButtonGhost {
				return nsgocore.Style{Hover: UnifiedHover(cx, spec.MotionMode, spec.ReducedMotion, colors.Hover())}
			}
			return nsgocore.Style{
				Hover: &nsgocore.Style{
					Background: nsui.Mix(background, colors.Text(), 0.06),
					Transition: MotionTransition(cx, spec.MotionMode, spec.ReducedMotion, UnifiedHoverTransition),
				},
				Pressed:  &nsgocore.Style{Background: colors.Pressed()},
				Disabled: nsui.Dimmed(),
			}
		},
		Children: children,
	}
}

func PrimaryButton(testID, text string, icon func() *icons.Icon, onPress func()) nsgocore.Node {
	return Button(ButtonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: nsui.ButtonPrimary,
		OnPress: onPress,
	})
}

func OutlineButton(testID, text string, icon func() *icons.Icon, onPress func()) nsgocore.Node {
	return Button(ButtonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: nsui.ButtonOutline,
		OnPress: onPress,
	})
}

func GhostButton(testID, text string, icon func() *icons.Icon, onPress func()) nsgocore.Node {
	return Button(ButtonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: nsui.ButtonGhost,
		OnPress: onPress,
	})
}

func DangerButton(testID, text string, icon func() *icons.Icon, onPress func()) nsgocore.Node {
	return Button(ButtonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: nsui.ButtonDanger,
		OnPress: onPress,
	})
}

func SecondaryButton(testID, text string, icon func() *icons.Icon, onPress func()) nsgocore.Node {
	return Button(ButtonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: nsui.ButtonSecondary,
		OnPress: onPress,
	})
}

func SmallButtonFor(cx *nsgocore.Scope, variant nsui.ButtonVariant, testID, text string, icon func() *icons.Icon, onPress func()) nsui.Button {
	return ButtonFor(cx, ButtonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: variant,
		Size:    nsui.SizeSmall,
		OnPress: onPress,
	})
}

func SmallButton(variant nsui.ButtonVariant, testID, text string, icon func() *icons.Icon, onPress func()) nsgocore.Node {
	return Button(ButtonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: variant,
		Size:    nsui.SizeSmall,
		OnPress: onPress,
	})
}

func FullWidthButton(variant nsui.ButtonVariant, testID, text string, icon func() *icons.Icon, onPress func()) nsgocore.Node {
	return Button(ButtonSpec{
		TestID:    testID,
		Text:      text,
		Icon:      icon,
		Variant:   variant,
		FullWidth: true,
		OnPress:   onPress,
	})
}
