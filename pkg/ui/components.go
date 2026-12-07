package ui

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// ============================================================================
// Buttons
// ============================================================================

// ButtonSpec configures a standard desktop button rendered via appButton.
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
}

// appButton builds a standardized nsui.Button for the desktop client so sizing,
// alignment, and variant styling stay consistent across all views.
func Button(spec ButtonSpec) nsui.Button {
	st := spec.Style
	if spec.FullWidth {
		st.Width = nsgocore.Pct(100)
	}
	if spec.AlignStart {
		st.JustifyContent = nsgocore.JustifyStart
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

// IconButtonSpec configures a standardized square icon-only button.
type IconButtonSpec struct {
	TestID   string
	Icon     func() *nsgocore.SVG
	Label    string
	Variant  nsui.IconButtonVariant
	Size     nsgocore.Points
	Disabled func() bool
	Selected func() bool
	OnPress  func()
}

func IconButton(spec IconButtonSpec) nsui.IconButton {
	return nsui.IconButton{
		TestID:   spec.TestID,
		Icon:     spec.Icon,
		Label:    spec.Label,
		Variant:  spec.Variant,
		Size:     spec.Size,
		Disabled: spec.Disabled,
		Selected: spec.Selected,
		OnPress:  spec.OnPress,
	}
}

func GhostIconButton(testID string, icon func() *nsgocore.SVG, label string, size nsgocore.Points, onPress func()) nsui.IconButton {
	return IconButton(IconButtonSpec{
		TestID:  testID,
		Icon:    icon,
		Label:   label,
		Variant: nsui.IconButtonGhost,
		Size:    size,
		OnPress: onPress,
	})
}

func FilledIconButton(testID string, icon func() *nsgocore.SVG, label string, onPress func()) nsui.IconButton {
	return IconButton(IconButtonSpec{
		TestID:  testID,
		Icon:    icon,
		Label:   label,
		Variant: nsui.IconButtonFilled,
		OnPress: onPress,
	})
}

// menuActionRow renders a full-width hoverable menu action row (icon + label)
// used inside custom popovers such as the sidebar library switcher.
func MenuActionRow(cx *nsgocore.Scope, testID, label string, icon func() *nsgocore.SVG, onPress func()) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	return nsgocore.View{
		TestID:  testID,
		Label:   label,
		Role:    nsgocore.RoleButton,
		OnPress: func(nsgocore.PressEvent) { onPress() },
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Height:       nsgocore.Pt(30),
			Padding:      nsgocore.Symmetric(0, 8),
			CornerRadius: 7,
			Gap:          8,
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{Hover: &nsgocore.Style{Background: colors.Hover()}}
		},
		Children: []nsgocore.Node{
			nsui.Icon(icon, 14, colors.Muted),
			nsgocore.Text{
				Content:   label,
				MaxLines:  1,
				Style:     nsgocore.Style{FontSize: 12, FlexGrow: 1},
				StyleFunc: nsui.Colored(colors.Text),
			},
		},
	}
}

// SidebarItemButton renders a flex-growing sidebar row button (icon, label,
// and optional trailing count) so the hover and selected background encompasses
// the entire item including its count badge.
func SidebarItemButton(cx *nsgocore.Scope, testID, label string, icon func() *nsgocore.SVG, selected func() bool, countFn func() int, onPress func()) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	lbl := nsui.Text(label, 13, nsui.Regular, colors.Text)
	lbl.MaxLines = 1
	lbl.Style.FlexGrow = 1
	lbl.Style.FlexShrink = nsgocore.Shrink(1)

	var children []nsgocore.Node
	if icon != nil {
		children = append(children, nsui.Icon(icon, 16, colors.Muted))
	}
	children = append(children, lbl)
	if countFn != nil {
		countText := nsui.Textf(func() string {
			c := countFn()
			if c <= 0 {
				return ""
			}
			return fmt.Sprintf("%d", c)
		}, 11, nsui.Regular, colors.Muted)
		countText.MaxLines = 1
		countText.Style.FlexShrink = nsgocore.NoShrink
		children = append(children, countText)
	}

	return base.Button{
		TestID:   testID,
		Label:    label,
		Selected: selected,
		OnPress: func(nsgocore.PressEvent) {
			if onPress != nil {
				onPress()
			}
		},
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Gap:          8,
			MinHeight:    nsgocore.Pt(32),
			MinWidth:     nsgocore.Pt(0),
			FlexGrow:     1,
			FlexShrink:   nsgocore.NoShrink,
			Padding:      nsgocore.Symmetric(0, 8),
			CornerRadius: 8,
			Cursor:       nsgocore.CursorDefault,
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Hover:        &nsgocore.Style{Background: colors.Hover()},
				Selected:     &nsgocore.Style{Background: nsui.Alpha(colors.Text(), 0.1)},
				FocusVisible: nsui.FocusRing(cx, -2),
			}
		},
		Children: children,
	}
}

// SidebarNavButton wraps SidebarItemButton inside a row container with optional
// file drop bindings.
func SidebarNavButton(cx *nsgocore.Scope, testID, label string, icon func() *nsgocore.SVG, selected func() bool, countFn func() int, onPress func(), drop ...DropBinding) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	row := nsgocore.View{
		Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, CornerRadius: 8},
		Children: []nsgocore.Node{
			SidebarItemButton(cx, testID, label, icon, selected, countFn, onPress),
		},
	}
	if len(drop) > 0 {
		d := drop[0]
		row.OnFileDragEnter = d.OnFileDragEnter
		row.OnFileDragLeave = d.OnFileDragLeave
		row.OnFileDrop = d.OnFileDrop
		row.StyleFunc = func() nsgocore.Style {
			if d.Highlighted != nil && d.Highlighted() {
				return nsgocore.Style{Background: colors.Accent().Faded(0.16)}
			}
			return nsgocore.Style{Background: nsgocore.Transparent}
		}
	}
	return row
}

// ============================================================================
// Segmented Control
// ============================================================================

// SegmentedOption describes one selectable icon button inside segmentedControl.
type SegmentedOption struct {
	Value  string
	TestID string
	Label  string
	Icon   func() *nsgocore.SVG
}

// SegmentedControl renders a compact single-select icon toggle group that
// automatically adopts the macOS Liquid Glass capsule look when glass returns true.
func SegmentedControl(
	cx *nsgocore.Scope,
	glass func() bool,
	testID string,
	options []SegmentedOption,
	activeValue func() string,
	onChange func(string),
) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	buttons := make([]nsgocore.Node, 0, len(options))
	for _, opt := range options {
		o := opt
		isActive := func() bool { return activeValue != nil && activeValue() == o.Value }
		buttons = append(buttons, nsgocore.View{
			TestID:  o.TestID,
			Label:   o.Label,
			Role:    nsgocore.RoleButton,
			OnPress: func(nsgocore.PressEvent) { onChange(o.Value) },
			Style: nsgocore.Style{
				Width:          nsgocore.Pt(26),
				Height:         nsgocore.Pt(24),
				CornerRadius:   6,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
			},
			StyleFunc: func() nsgocore.Style {
				if isActive() {
					if glass != nil && glass() {
						return nsgocore.Style{
							Background:  nsui.Alpha(colors.Surface(), 0.72),
							BorderColor: nsgocore.Transparent,
						}
					}
					return nsgocore.Style{
						BorderWidth: 1,
						Background:  colors.Surface(),
						BorderColor: colors.Border(),
					}
				}
				return nsgocore.Style{
					Background:  nsgocore.Transparent,
					BorderColor: nsgocore.Transparent,
					Hover:       &nsgocore.Style{Background: colors.Hover()},
				}
			},
			Children: []nsgocore.Node{
				nsui.Icon(o.Icon, 13, func() nsgocore.Color {
					if isActive() {
						return colors.Accent()
					}
					return colors.Muted()
				}),
			},
		})
	}
	return nsgocore.View{
		TestID: testID,
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Gap:          2,
			Padding:      nsgocore.All(2),
			CornerRadius: 8,
			BorderWidth:  1,
		},
		StyleFunc: func() nsgocore.Style {
			if glass != nil && glass() {
				return GlassCapsuleStyle(cx, 12, true)
			}
			return nsgocore.Style{
				Background:  colors.Inset(),
				BorderColor: colors.Border(),
			}
		},
		Children: buttons,
	}
}

// ============================================================================
// Form Controls (Input, Select, Switch, Checkbox, Slider, Badge)
// ============================================================================

// InputSpec configures a desktop text input control.
type InputSpec struct {
	TestID      string
	Ref         *nsgocore.Ref
	Placeholder string
	Value       func() string
	OnChange    func(string)
	OnSubmit    func(string)
	Multiline   bool
	FullWidth   bool
	Width       nsgocore.Points
	FlexShrink  nsgocore.FlexShrink
	Style       nsgocore.Style
	StyleFunc   func() nsgocore.Style
}

func Input(spec InputSpec) nsui.Input {
	st := spec.Style
	if spec.FullWidth {
		st.Width = nsgocore.Pct(100)
	} else if spec.Width > 0 {
		st.Width = nsgocore.Pt(spec.Width)
	}
	if spec.FlexShrink.IsSet() {
		st.FlexShrink = spec.FlexShrink
	}
	return nsui.Input{
		TestID:      spec.TestID,
		Ref:         spec.Ref,
		Placeholder: spec.Placeholder,
		Value:       spec.Value,
		OnChange:    spec.OnChange,
		OnSubmit:    spec.OnSubmit,
		Multiline:   spec.Multiline,
		Style:       st,
		StyleFunc:   spec.StyleFunc,
	}
}

// GlassSearchInput renders a search text input with optional macOS Liquid Glass
// capsule chrome when glass is active.
func GlassSearchInput(cx *nsgocore.Scope, glass func() bool, spec InputSpec) nsui.Input {
	spec.StyleFunc = func() nsgocore.Style {
		if glass != nil && glass() {
			return GlassCapsuleStyle(cx, 14, false)
		}
		return nsgocore.Style{}
	}
	return Input(spec)
}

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
	Width             nsgocore.Points
	Style             nsgocore.Style
}

func Select[T comparable](spec SelectSpec[T]) nsui.Select[T] {
	st := spec.Style
	if spec.Width > 0 {
		st.Width = nsgocore.Pt(spec.Width)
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
		Style:             st,
	}
}

// filterSelect renders a compact pill-height dropdown used across the filter bar.
func FilterSelect(spec SelectSpec[string]) nsui.Select[string] {
	pill := nsgocore.Style{
		Width:    nsgocore.Pt(132),
		Height:   nsgocore.Pt(28),
		FontSize: 12,
	}
	if spec.Width > 0 {
		pill.Width = nsgocore.Pt(spec.Width)
		spec.Width = 0
	}
	spec.Style = pill.Merge(spec.Style)
	return Select(spec)
}

func Switch(testID string, checked func() bool, onChange func(bool)) nsui.Switch {
	return nsui.Switch{
		TestID:   testID,
		Checked:  checked,
		OnChange: onChange,
	}
}

func Checkbox(testID, text string, checked func() bool, onChange func(bool)) nsui.Checkbox {
	return nsui.Checkbox{
		TestID:   testID,
		Text:     text,
		Checked:  checked,
		OnChange: onChange,
	}
}

func Badge(text string, variant nsui.BadgeVariant) nsui.Badge {
	return nsui.Badge{
		Text:    text,
		Variant: variant,
	}
}

// NativeSliderComponent is the registered native component name for AppKit NSSlider on macOS.
const NativeSliderComponent = "bowerbird/slider"

type SliderSpec struct {
	TestID   string
	Label    string
	Min      float64
	Max      float64
	MaxFunc  func() float64
	Step     float64
	StepFunc func() float64
	Value    func() float64
	OnChange func(float64)
	Disabled func() bool
	Size     string
	Style    nsgocore.Style
}

// Slider renders a native NSSlider on macOS and falls back to nsui.Slider on other platforms.
func Slider(spec SliderSpec) nsgocore.Node {
	return nsgocore.Func(func(cx *nsgocore.Scope) nsgocore.Node {
		if IsMacOS(cx) {
			st := nsgocore.Style{
				AlignSelf: nsgocore.AlignStretch,
				MinWidth:  nsgocore.Pt(80),
				MinHeight: nsgocore.Pt(20),
			}.Merge(spec.Style)
			return nsgocore.Native{
				Component: NativeSliderComponent,
				TestID:    spec.TestID,
				Label:     spec.Label,
				Style:     st,
				PropsFunc: func() map[string]any {
					lo, hi := spec.Min, spec.Max
					if spec.MaxFunc != nil {
						hi = spec.MaxFunc()
					} else if !(hi > lo) {
						lo, hi = 0, 100
					}
					val := lo
					if spec.Value != nil {
						val = spec.Value()
					}
					props := map[string]any{
						"min":   lo,
						"max":   hi,
						"value": val,
					}
					if spec.Disabled != nil {
						props["disabled"] = spec.Disabled()
					}
					step := spec.Step
					if spec.StepFunc != nil {
						step = spec.StepFunc()
					}
					if step > 0 {
						props["step"] = step
					} else {
						props["step"] = 0.0
					}
					if spec.Size != "" {
						props["size"] = spec.Size
					}
					return props
				},
				OnEvent: func(name string, data any) {
					if v, ok := data.(float64); ok && name == "change" && spec.OnChange != nil {
						spec.OnChange(v)
					}
				},
			}
		}
		return nsui.Slider{
			TestID:   spec.TestID,
			Label:    spec.Label,
			Min:      spec.Min,
			Max:      spec.Max,
			MaxFunc:  spec.MaxFunc,
			Step:     spec.Step,
			Value:    spec.Value,
			OnChange: spec.OnChange,
			Disabled: spec.Disabled,
			Style:    spec.Style,
		}
	})
}
