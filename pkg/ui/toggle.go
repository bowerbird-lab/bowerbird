package ui

import (
	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"github.com/owocc/bowerbird/shared/icons"
)

type SwitchSpec struct {
	TestID   string
	Label    string
	Checked  func() bool
	Disabled func() bool
	OnChange func(bool)
	Size     nsui.Size
	Style    nsgocore.Style

	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

func SwitchNode(cx *nsgocore.Scope, spec SwitchSpec) nsgocore.Node {
	return UIStyleNode(spec.UIStyle, func(cx *nsgocore.Scope) nsgocore.Node {
		return renderNSUISwitch(cx, spec, true)
	}, func(cx *nsgocore.Scope) nsgocore.Node {
		return renderNSUISwitch(cx, spec, false)
	})
}

func renderNSUISwitch(cx *nsgocore.Scope, spec SwitchSpec, system bool) nsgocore.Node {
	size := spec.Size
	if size == 0 && IsMobileScope(cx) {
		size = nsui.SizeLarge
	}
	sw := nsui.Switch{
		TestID:   spec.TestID,
		Label:    spec.Label,
		Checked:  spec.Checked,
		Disabled: spec.Disabled,
		OnChange: spec.OnChange,
		Size:     size,
	}
	if !system {
		return sw
	}
	var sysSize string
	switch size {
	case nsui.SizeSmall:
		sysSize = "small"
	case nsui.SizeLarge:
		sysSize = "large"
	}
	return nsgocore.Show{
		When: func() bool { return nsgocore.SystemSwitchAvailable(cx) },
		Else: func(*nsgocore.Scope) nsgocore.Node { return sw },
		Then: func(*nsgocore.Scope) nsgocore.Node {
			return nsgocore.SystemSwitch{
				Checked:  spec.Checked,
				OnChange: spec.OnChange,
				Label:    spec.Label,
				TestID:   spec.TestID,
				Disabled: spec.Disabled,
				Size:     sysSize,
			}
		},
	}
}

type CheckboxSpec struct {
	TestID   string
	Text     string
	Checked  func() bool
	Disabled func() bool
	OnChange func(bool)
	Style    nsgocore.Style

	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

func CheckboxNode(cx *nsgocore.Scope, spec CheckboxSpec) nsgocore.Node {
	return UIStyleNode(spec.UIStyle, func(cx *nsgocore.Scope) nsgocore.Node {
		return nativeCheckboxNode(cx, spec)
	}, func(cx *nsgocore.Scope) nsgocore.Node {
		st := spec.Style
		if IsMobileScope(cx) {
			var zeroLen nsgocore.Length
			if st.MinHeight == zeroLen && st.Height == zeroLen {
				st.MinHeight = nsgocore.Pt(MobileTouchTarget)
			}
			if st.FontSize <= 0 {
				st.FontSize = 15
			}
		}
		return nsui.Checkbox{
			TestID:   spec.TestID,
			Text:     spec.Text,
			Checked:  spec.Checked,
			Disabled: spec.Disabled,
			OnChange: spec.OnChange,
			Style:    st,
		}
	})
}

func nativeCheckboxNode(cx *nsgocore.Scope, spec CheckboxSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	checked := func() bool { return spec.Checked != nil && spec.Checked() }
	size := AdaptivePoints(cx, 18, 22)
	children := []nsgocore.Node{
		nsui.Text(spec.Text, AdaptivePoints(cx, 13, 15), nsui.Regular, colors.Text),
	}
	var indicator nsgocore.Node
	if checked() {
		indicator = icons.Node(icons.Check, size-4, func() nsgocore.Color { return colors.OnAccent() })
	}
	return base.Checkbox{
		TestID:    spec.TestID,
		Label:     spec.Text,
		Checked:   spec.Checked,
		Disabled:  spec.Disabled,
		OnChange:  spec.OnChange,
		Indicator: indicator,
		Children:  children,
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			Gap:        UnifiedControlGap,
			MinHeight:  nsgocore.Pt(AdaptivePoints(cx, 24, MobileTouchTarget)),
		}.Merge(spec.Style),
		IndicatorStyle: nsgocore.Style{
			Width:          nsgocore.Pt(size),
			Height:         nsgocore.Pt(size),
			CornerRadius:   4,
			BorderWidth:    1,
			BorderColor:    colors.FieldBorder(),
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
		},
		IndicatorStyleFunc: func() nsgocore.Style {
			if checked() {
				return nsgocore.Style{Background: colors.AccentFill(), BorderColor: colors.AccentFill()}
			}
			return nsgocore.Style{Background: colors.Field()}
		},
	}
}

func Switch(testID string, checked func() bool, onChange func(bool)) nsui.Switch {
	size := nsui.SizeDefault
	if IsMobile() {
		size = nsui.SizeLarge
	}
	return nsui.Switch{
		TestID:   testID,
		Checked:  checked,
		OnChange: onChange,
		Size:     size,
	}
}

func Checkbox(testID, text string, checked func() bool, onChange func(bool)) nsui.Checkbox {
	var st nsgocore.Style
	if IsMobile() {
		st.MinHeight = nsgocore.Pt(MobileTouchTarget)
		st.FontSize = 15
	}
	return nsui.Checkbox{
		TestID:   testID,
		Text:     text,
		Checked:  checked,
		OnChange: onChange,
		Style:    st,
	}
}
