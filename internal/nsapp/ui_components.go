package nsapp

import (
	"fmt"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// ============================================================================
// Buttons
// ============================================================================

// buttonSpec configures a standard desktop button rendered via appButton.
type buttonSpec struct {
	TestID     string
	Text       string
	TextFunc   func() string
	Icon       func() *nsgocore.SVG
	Variant    ui.ButtonVariant
	Size       ui.Size
	FullWidth  bool
	AlignStart bool
	Disabled   func() bool
	Style      nsgocore.Style
	OnPress    func()
}

// appButton builds a standardized ui.Button for the desktop client so sizing,
// alignment, and variant styling stay consistent across all views.
func appButton(spec buttonSpec) ui.Button {
	st := spec.Style
	if spec.FullWidth {
		st.Width = nsgocore.Pct(100)
	}
	if spec.AlignStart {
		st.JustifyContent = nsgocore.JustifyStart
	}
	return ui.Button{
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

func primaryButton(testID, text string, icon func() *nsgocore.SVG, onPress func()) ui.Button {
	return appButton(buttonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: ui.ButtonPrimary,
		OnPress: onPress,
	})
}

func outlineButton(testID, text string, icon func() *nsgocore.SVG, onPress func()) ui.Button {
	return appButton(buttonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: ui.ButtonOutline,
		OnPress: onPress,
	})
}

func ghostButton(testID, text string, icon func() *nsgocore.SVG, onPress func()) ui.Button {
	return appButton(buttonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: ui.ButtonGhost,
		OnPress: onPress,
	})
}

func dangerButton(testID, text string, icon func() *nsgocore.SVG, onPress func()) ui.Button {
	return appButton(buttonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: ui.ButtonDanger,
		OnPress: onPress,
	})
}

func secondaryButton(testID, text string, icon func() *nsgocore.SVG, onPress func()) ui.Button {
	return appButton(buttonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: ui.ButtonSecondary,
		OnPress: onPress,
	})
}

func smallButton(variant ui.ButtonVariant, testID, text string, icon func() *nsgocore.SVG, onPress func()) ui.Button {
	return appButton(buttonSpec{
		TestID:  testID,
		Text:    text,
		Icon:    icon,
		Variant: variant,
		Size:    ui.SizeSmall,
		OnPress: onPress,
	})
}

func fullWidthButton(variant ui.ButtonVariant, testID, text string, icon func() *nsgocore.SVG, onPress func()) ui.Button {
	return appButton(buttonSpec{
		TestID:    testID,
		Text:      text,
		Icon:      icon,
		Variant:   variant,
		FullWidth: true,
		OnPress:   onPress,
	})
}

// iconButtonSpec configures a standardized square icon-only button.
type iconButtonSpec struct {
	TestID   string
	Icon     func() *nsgocore.SVG
	Label    string
	Variant  ui.IconButtonVariant
	Size     nsgocore.Points
	Disabled func() bool
	Selected func() bool
	OnPress  func()
}

func appIconButton(spec iconButtonSpec) ui.IconButton {
	return ui.IconButton{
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

func ghostIconButton(testID string, icon func() *nsgocore.SVG, label string, size nsgocore.Points, onPress func()) ui.IconButton {
	return appIconButton(iconButtonSpec{
		TestID:  testID,
		Icon:    icon,
		Label:   label,
		Variant: ui.IconButtonGhost,
		Size:    size,
		OnPress: onPress,
	})
}

func filledIconButton(testID string, icon func() *nsgocore.SVG, label string, onPress func()) ui.IconButton {
	return appIconButton(iconButtonSpec{
		TestID:  testID,
		Icon:    icon,
		Label:   label,
		Variant: ui.IconButtonFilled,
		OnPress: onPress,
	})
}

// menuActionRow renders a full-width hoverable menu action row (icon + label)
// used inside custom popovers such as the sidebar library switcher.
func menuActionRow(cx *nsgocore.Scope, testID, label string, icon func() *nsgocore.SVG, onPress func()) nsgocore.Node {
	colors := ui.ColorsOf(cx)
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
			ui.Icon(icon, 14, colors.Muted),
			nsgocore.Text{
				Content:   label,
				MaxLines:  1,
				Style:     nsgocore.Style{FontSize: 12, FlexGrow: 1, FlexShrink: 1},
				StyleFunc: ui.Colored(colors.Text),
			},
		},
	}
}

// sidebarItemButton wraps ui.SidebarButton in a flex-growing container for use
// inside sidebar rows (both smart navigation and folder tree nodes).
func sidebarItemButton(testID, label string, icon func() *nsgocore.SVG, selected func() bool, onPress func()) nsgocore.Node {
	return nsgocore.View{
		Style: nsgocore.Style{FlexGrow: 1, FlexShrink: 1},
		Children: []nsgocore.Node{
			ui.SidebarButton{
				TestID:   testID,
				Text:     label,
				Icon:     icon,
				Selected: selected,
				OnPress:  onPress,
			},
		},
	}
}

// sidebarNavButton wraps sidebarItemButton inside a row container with an
// optional trailing item count badge.
func sidebarNavButton(cx *nsgocore.Scope, testID, label string, icon func() *nsgocore.SVG, selected func() bool, countFn func() int, onPress func()) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	children := []nsgocore.Node{
		sidebarItemButton(testID, label, icon, selected, onPress),
	}
	if countFn != nil {
		children = append(children, ui.Textf(func() string {
			c := countFn()
			if c <= 0 {
				return ""
			}
			return fmt.Sprintf("%d", c)
		}, 11, ui.Regular, colors.Muted))
	}
	return nsgocore.View{
		Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
		Children: children,
	}
}

// ============================================================================
// Segmented Control
// ============================================================================

// segmentedOption describes one selectable icon button inside segmentedControl.
type segmentedOption struct {
	Value  string
	TestID string
	Label  string
	Icon   func() *nsgocore.SVG
}

// segmentedControl renders a compact single-select icon toggle group that
// automatically adopts the macOS Liquid Glass capsule look when enabled.
func segmentedControl(
	cx *nsgocore.Scope,
	host *Host,
	ws *Workspace,
	testID string,
	options []segmentedOption,
	activeValue func() string,
	onChange func(string),
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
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
					if liquidGlassEnabled(cx, host, ws) {
						return nsgocore.Style{
							Background:  ui.Alpha(colors.Surface(), 0.72),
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
				ui.Icon(o.Icon, 13, func() nsgocore.Color {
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
			if liquidGlassEnabled(cx, host, ws) {
				return glassCapsuleStyle(cx, 12, true)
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

// inputSpec configures a desktop text input control.
type inputSpec struct {
	TestID      string
	Ref         *nsgocore.Ref
	Placeholder string
	Value       func() string
	OnChange    func(string)
	OnSubmit    func(string)
	Multiline   bool
	FullWidth   bool
	Width       nsgocore.Points
	FlexShrink  float32
	Style       nsgocore.Style
	StyleFunc   func() nsgocore.Style
}

func appInput(spec inputSpec) ui.Input {
	st := spec.Style
	if spec.FullWidth {
		st.Width = nsgocore.Pct(100)
	} else if spec.Width > 0 {
		st.Width = nsgocore.Pt(spec.Width)
	}
	if spec.FlexShrink > 0 {
		st.FlexShrink = spec.FlexShrink
	}
	return ui.Input{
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

// glassSearchInput renders a search text input with optional macOS Liquid Glass
// capsule chrome when Liquid Glass is active.
func glassSearchInput(cx *nsgocore.Scope, host *Host, ws *Workspace, spec inputSpec) ui.Input {
	spec.StyleFunc = func() nsgocore.Style {
		if liquidGlassEnabled(cx, host, ws) {
			return glassCapsuleStyle(cx, 14, false)
		}
		return nsgocore.Style{}
	}
	return appInput(spec)
}

// selectSpec configures a typed dropdown select control.
type selectSpec[T comparable] struct {
	TestID            string
	Label             string
	Placeholder       string
	Value             func() T
	Options           []ui.Option[T]
	OnChange          func(T)
	Searchable        bool
	SearchPlaceholder string
	Empty             string
	Width             nsgocore.Points
	Style             nsgocore.Style
}

func appSelect[T comparable](spec selectSpec[T]) ui.Select[T] {
	st := spec.Style
	if spec.Width > 0 {
		st.Width = nsgocore.Pt(spec.Width)
	}
	return ui.Select[T]{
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
func filterSelect(spec selectSpec[string]) ui.Select[string] {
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
	return appSelect(spec)
}

func appSwitch(testID string, checked func() bool, onChange func(bool)) ui.Switch {
	return ui.Switch{
		TestID:   testID,
		Checked:  checked,
		OnChange: onChange,
	}
}

func appCheckbox(testID, text string, checked func() bool, onChange func(bool)) ui.Checkbox {
	return ui.Checkbox{
		TestID:   testID,
		Text:     text,
		Checked:  checked,
		OnChange: onChange,
	}
}

func appBadge(text string, variant ui.BadgeVariant) ui.Badge {
	return ui.Badge{
		Text:    text,
		Variant: variant,
	}
}

type sliderSpec struct {
	TestID   string
	Label    string
	Min      float64
	Max      float64
	MaxFunc  func() float64
	Step     float64
	Value    func() float64
	OnChange func(float64)
}

func appSlider(spec sliderSpec) ui.Slider {
	return ui.Slider{
		TestID:   spec.TestID,
		Label:    spec.Label,
		Min:      spec.Min,
		Max:      spec.Max,
		MaxFunc:  spec.MaxFunc,
		Step:     spec.Step,
		Value:    spec.Value,
		OnChange: spec.OnChange,
	}
}
