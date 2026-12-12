package ui

import (
	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"github.com/owocc/bowerbird/shared/icons"
)

// SelectSpec configures a typed dropdown select control.
type SelectSpec[T comparable] struct {
	TestID            string
	Label             string
	Placeholder       string
	Value             func() T
	Options           []nsui.Option[T]
	OnChange          func(T)
	Searchable        bool
	SearchPlaceholder string
	Empty             string
	Disabled          func() bool
	Width             nsgocore.Points
	Style             nsgocore.Style
	StyleFunc         func() nsgocore.Style

	// UIStyle selects the unified styled select (UIStyleDefault) or the
	// platform-native menu (UIStyleNative, desktop.PopupMenu on desktops).
	// Use SelectNode to apply it; Select keeps returning the styled
	// nsui.Select for compatibility.
	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

// SelectNode renders the select with the app's UIStyle: the unified styled
// nsui.Select by default, or a platform-native popup menu when spec.UIStyle
// returns UIStyleNative on a desktop.
func SelectNode[T comparable](cx *nsgocore.Scope, spec SelectSpec[T]) nsgocore.Node {
	return UIStyleNode(spec.UIStyle, func(cx *nsgocore.Scope) nsgocore.Node {
		if !cx.Env().Desktop() {
			return Select(spec)
		}
		return nativeSelectNode(cx, spec)
	}, func(cx *nsgocore.Scope) nsgocore.Node {
		return Select(spec)
	})
}

func nativeSelectNode[T comparable](cx *nsgocore.Scope, spec SelectSpec[T]) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	ref := &nsgocore.Ref{}
	currentLabel := func() string {
		if spec.Options != nil && spec.Value != nil {
			v := spec.Value()
			for _, opt := range spec.Options {
				if opt.Value == v {
					if opt.LabelFunc != nil {
						return opt.LabelFunc()
					}
					return opt.Label
				}
			}
		}
		return spec.Placeholder
	}
	items := func() []desktop.MenuItem {
		out := make([]desktop.MenuItem, 0, len(spec.Options))
		for _, opt := range spec.Options {
			o := opt
			label := o.Label
			if o.LabelFunc != nil {
				label = o.LabelFunc()
			}
			it := desktop.MenuItem{Label: label}
			if o.Disabled != nil {
				it.Disabled = o.Disabled()
			}
			if spec.Value != nil {
				it.Checked = o.Value == spec.Value()
				it.Checkable = true
			}
			if spec.OnChange != nil {
				it.OnSelect = func() { spec.OnChange(o.Value) }
			}
			out = append(out, it)
		}
		return out
	}

	height := AdaptivePoints(cx, 28, MobileSelectMinHeight)
	width := spec.Width
	if width <= 0 {
		width = 200
	}
	label := spec.Label
	if label == "" {
		label = currentLabel()
	}
	return base.Button{
		Ref:      ref,
		TestID:   spec.TestID,
		Label:    label,
		Disabled: spec.Disabled,
		OnPress: func(nsgocore.PressEvent) {
			bounds, ok := ref.Bounds()
			if !ok {
				return
			}
			desktop.PopupMenu(cx, items(), bounds.Origin, nil)
		},
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Width:          nsgocore.Pt(width),
			Height:         nsgocore.Pt(height),
			Padding:        nsgocore.Symmetric(0, 10),
			CornerRadius:   UnifiedCornerRadius,
			BorderWidth:    1,
			BorderColor:    colors.FieldBorder(),
			Background:     colors.Field(),
			Gap:            6,
		}.Merge(spec.Style),
		StyleFunc: func() nsgocore.Style {
			st := nsgocore.Style{
				Hover: UnifiedHover(cx, spec.MotionMode, spec.ReducedMotion, colors.Hover()),
			}
			if spec.StyleFunc != nil {
				st = st.Merge(spec.StyleFunc())
			}
			return st
		},
		Children: []nsgocore.Node{
			nsui.Textf(currentLabel, AdaptivePoints(cx, 13, 14), nsui.Regular, colors.Text),
			nsui.Icon(icons.ChevronDown, 12, colors.Muted),
		},
	}
}

// Select builds an nsui.Select with mobile touch-target sizing on Android/iOS.
func Select[T comparable](spec SelectSpec[T]) nsui.Select[T] {
	st := spec.Style
	if spec.Width > 0 {
		st.Width = nsgocore.Pt(spec.Width)
	}
	if IsMobile() {
		var zeroLen nsgocore.Length
		if st.MinHeight == zeroLen && st.Height == zeroLen {
			st.MinHeight = nsgocore.Pt(MobileSelectMinHeight)
		}
		if st.FontSize <= 0 {
			st.FontSize = 14
		}
	}
	return nsui.Select[T]{
		TestID:            spec.TestID,
		Label:             spec.Label,
		Placeholder:       spec.Placeholder,
		Value:             spec.Value,
		Options:           spec.Options,
		OnChange:          spec.OnChange,
		Searchable:        spec.Searchable,
		SearchPlaceholder: spec.SearchPlaceholder,
		Empty:             spec.Empty,
		Disabled:          spec.Disabled,
		Style:             st,
	}
}

// FilterSelect renders a compact pill-height dropdown used across the filter bar,
// expanding to a touch-friendly height on mobile.
func FilterSelect(spec SelectSpec[string]) nsui.Select[string] {
	width := nsgocore.Points(132)
	height := nsgocore.Points(28)
	fontSize := nsgocore.Points(12)
	if IsMobile() {
		width = 140
		height = 36
		fontSize = 13
	}
	pill := nsgocore.Style{
		Width:    nsgocore.Pt(width),
		Height:   nsgocore.Pt(height),
		FontSize: fontSize,
	}
	if spec.Width > 0 {
		pill.Width = nsgocore.Pt(spec.Width)
		spec.Width = 0
	}
	spec.Style = pill.Merge(spec.Style)
	return Select(spec)
}
