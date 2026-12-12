package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"

	"github.com/nsgo-dev/nsgo/base"
)

// ButtonSpec configures a standard button rendered via Button.
type ButtonSpec struct {
	TestID     string
	Text       string
	TextFunc   func() string
	Icon       func() *nsgocore.SVG
	Variant    nsui.ButtonVariant
	Size       nsui.Size
	FullWidth  bool
	AlignStart bool
	Disabled   func() bool
	Style      nsgocore.Style
	OnPress    func()

	// UIStyle selects the unified styled button (UIStyleDefault) or a
	// platform-native pressable (UIStyleNative). Use ButtonNode to apply it;
	// Button keeps returning the styled nsui.Button for compatibility.
	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

// Button builds a standardized nsui.Button with automatic mobile touch-target
// sizing when running on Android or iOS.
func Button(spec ButtonSpec) nsui.Button {
	st := spec.Style
	if spec.FullWidth {
		st.Width = nsgocore.Pct(100)
	}
	if spec.AlignStart {
		st.JustifyContent = nsgocore.JustifyStart
	}
	if IsMobile() {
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
	return nsui.Button{
		TestID:   spec.TestID,
		Text:     spec.Text,
		TextFunc: spec.TextFunc,
		Icon:     spec.Icon,
		Variant:  spec.Variant,
		Size:     spec.Size,
		Disabled: spec.Disabled,
		Style:    st,
		OnPress:  spec.OnPress,
	}
}

// ButtonNode renders the button with the app's UIStyle: the unified styled
// nsui.Button by default, or a platform-native pressable with the native
// control look when spec.UIStyle returns UIStyleNative.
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
	if IsMobileScope(cx) {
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
		children = append(children, nsui.Icon(spec.Icon, 14, func() nsgocore.Color { return textColor }))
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

func PrimaryButton(testID, text string, icon func() *nsgocore.SVG, onPress func()) nsui.Button {
	return Button(ButtonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: nsui.ButtonPrimary,
		OnPress: onPress,
	})
}

func OutlineButton(testID, text string, icon func() *nsgocore.SVG, onPress func()) nsui.Button {
	return Button(ButtonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: nsui.ButtonOutline,
		OnPress: onPress,
	})
}

func GhostButton(testID, text string, icon func() *nsgocore.SVG, onPress func()) nsui.Button {
	return Button(ButtonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: nsui.ButtonGhost,
		OnPress: onPress,
	})
}

func DangerButton(testID, text string, icon func() *nsgocore.SVG, onPress func()) nsui.Button {
	return Button(ButtonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: nsui.ButtonDanger,
		OnPress: onPress,
	})
}

func SecondaryButton(testID, text string, icon func() *nsgocore.SVG, onPress func()) nsui.Button {
	return Button(ButtonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: nsui.ButtonSecondary,
		OnPress: onPress,
	})
}

func SmallButton(variant nsui.ButtonVariant, testID, text string, icon func() *nsgocore.SVG, onPress func()) nsui.Button {
	return Button(ButtonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: variant,
		Size:    nsui.SizeSmall,
		OnPress: onPress,
	})
}

func FullWidthButton(variant nsui.ButtonVariant, testID, text string, icon func() *nsgocore.SVG, onPress func()) nsui.Button {
	return Button(ButtonSpec{
		TestID:    testID,
		Text:      text,
		Icon:      icon,
		Variant:   variant,
		FullWidth: true,
		OnPress:   onPress,
	})
}
