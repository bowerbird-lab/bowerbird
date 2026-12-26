package ui

import (
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"github.com/owocc/bowerbird/shared/icons"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"
)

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

	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

func SelectNode[T comparable](cx *nsgocore.Scope, spec SelectSpec[T]) nsgocore.Node {
	return UIStyleNode(spec.UIStyle, func(cx *nsgocore.Scope) nsgocore.Node {
		if !cx.Env().Desktop() {
			return Select(spec)
		}
		return nativeSelectNode(cx, spec)
	}, func(cx *nsgocore.Scope) nsgocore.Node {
		return StyledSelect(cx, spec)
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
			icons.Node(icons.ChevronDown, 12, colors.Muted),
		},
	}
}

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

func StyledFilterSelect(cx *nsgocore.Scope, spec SelectSpec[string]) nsgocore.Node {
	height := nsgocore.Points(28)
	fontSize := nsgocore.Points(12)
	if IsMobileScope(cx) {
		height = 36
		fontSize = 13
	}
	baseStyle := nsgocore.Style{
		Height:   nsgocore.Pt(height),
		FontSize: fontSize,
	}
	if spec.Width > 0 {
		baseStyle.Width = nsgocore.Pt(spec.Width)
		spec.Width = 0
	} else if spec.Style.Width == (nsgocore.Length{}) {
		baseStyle.Width = nsgocore.Pt(132)
	}
	spec.Style = baseStyle.Merge(spec.Style)
	return StyledSelect(cx, spec)
}

func StyledSelect[T comparable](cx *nsgocore.Scope, spec SelectSpec[T]) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	open := nsgocore.NewSignal(cx, false)
	query := nsgocore.NewSignal(cx, "")
	triggerRef := &nsgocore.Ref{}
	popupW := nsgocore.NewSignal(cx, nsgocore.Points(180))

	currentLabel := func() string {
		if spec.Value != nil {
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

	height := AdaptivePoints(cx, 28, MobileSelectMinHeight)
	fontSize := AdaptivePoints(cx, 12, 14)
	triggerStyle := nsgocore.Style{
		Direction:      nsgocore.Row,
		AlignItems:     nsgocore.AlignCenter,
		JustifyContent: nsgocore.JustifySpaceBetween,
		Height:         nsgocore.Pt(height),
		Padding:        nsgocore.Symmetric(0, 10),
		CornerRadius:   8,
		BorderWidth:    1,
		Gap:            6,
	}.Merge(spec.Style)
	if spec.Width > 0 {
		triggerStyle.Width = nsgocore.Pt(spec.Width)
	}
	if triggerStyle.FontSize > 0 {
		fontSize = triggerStyle.FontSize
	}

	labelNode := nsgocore.Text{
		ContentFunc: currentLabel,
		MaxLines:    1,
		Style:       nsgocore.Style{FontSize: fontSize, FlexGrow: 1, MinWidth: nsgocore.Pt(0), TextAlign: nsgocore.TextAlignStart},
		StyleFunc:   nsui.Colored(colors.Text),
	}

	rowsNode := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		q := strings.ToLower(strings.TrimSpace(query.Get()))
		curValSet := spec.Value != nil
		var curVal T
		if curValSet {
			curVal = spec.Value()
		}
		var rows []nsgocore.Node
		for _, opt := range spec.Options {
			o := opt
			label := o.Label
			if o.LabelFunc != nil {
				label = o.LabelFunc()
			}
			if q != "" && !strings.Contains(strings.ToLower(label), q) {
				continue
			}
			isSelected := curValSet && o.Value == curVal
			rows = append(rows, nsgocore.View{
				TestID:   o.TestID,
				Label:    label,
				Role:     nsgocore.RoleButton,
				Disabled: o.Disabled,
				Style: nsgocore.Style{
					Direction:    nsgocore.Row,
					AlignItems:   nsgocore.AlignCenter,
					MinHeight:    nsgocore.Pt(28),
					Padding:      nsgocore.Symmetric(0, 8),
					CornerRadius: 6,
					Gap:          6,
				},
				StyleFunc: func() nsgocore.Style {
					if isSelected {
						return nsgocore.Style{Background: nsui.Alpha(colors.Text(), 0.08)}
					}
					return nsgocore.Style{
						Background: nsgocore.Transparent,
						Hover:      &nsgocore.Style{Background: colors.Hover()},
					}
				},
				OnPress: func(nsgocore.PressEvent) {
					open.Set(false)
					query.Set("")
					if spec.OnChange != nil {
						spec.OnChange(o.Value)
					}
				},
				Children: []nsgocore.Node{
					nsgocore.Text{
						Content:  label,
						MaxLines: 1,
						Style:    nsgocore.Style{FontSize: fontSize, FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
						StyleFunc: func() nsgocore.Style {
							if isSelected {
								return nsgocore.Style{Color: colors.Text(), FontWeight: nsui.Medium}
							}
							return nsgocore.Style{Color: colors.Text(), FontWeight: nsui.Regular}
						},
					},
					nsgocore.Show{
						When: func() bool { return isSelected },
						Then: func(*nsgocore.Scope) nsgocore.Node {
							return icons.Node(icons.Check, 12, colors.Text)
						},
					},
				},
			})
		}
		if len(rows) == 0 && spec.Empty != "" {
			rows = append(rows, nsgocore.View{
				Style:    nsgocore.Style{Padding: nsgocore.Symmetric(8, 8), AlignItems: nsgocore.AlignCenter},
				Children: []nsgocore.Node{nsui.Text(spec.Empty, 11.5, nsui.Regular, colors.Muted)},
			})
		}
		rowH := float64(len(rows)*28 + max(0, len(rows)-1)*2)
		if rowH > 260 {
			rowH = 260
		}
		if rowH < 28 {
			rowH = 28
		}
		return nsui.ScrollView{
			Style:        nsgocore.Style{Height: nsgocore.Pt(nsgocore.Points(rowH))},
			ContentStyle: nsgocore.Style{Gap: 2},
			Children:     rows,
		}
	})

	var popChildren []nsgocore.Node
	if spec.Searchable {
		popChildren = append(popChildren, base.Input{
			Placeholder: spec.SearchPlaceholder,
			Value:       query.Get,
			OnChange:    query.Set,
			Style: nsgocore.Style{
				Width:        nsgocore.Pct(100),
				Height:       nsgocore.Pt(26),
				CornerRadius: 6,
				BorderWidth:  1,
				Padding:      nsgocore.Symmetric(0, 8),
				FontSize:     11.5,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{
					Color:            colors.Text(),
					Background:       sharedtheme.RoleColor(cx, "inputBg"),
					BorderColor:      colors.Border(),
					PlaceholderColor: colors.Faint(),
				}
			},
		})
	}
	popChildren = append(popChildren, rowsNode)

	triggerLabel := spec.Label
	if triggerLabel == "" {
		triggerLabel = currentLabel()
	}

	var tr nsgocore.Transition
	var origin nsgocore.ObjectPosition
	var startSt, endSt nsgocore.Style
	cx.Untrack(func() {
		tr, origin, startSt, endSt = PopupMotion(cx, spec.MotionMode, spec.ReducedMotion, nsgocore.PlaceBottom, nsgocore.AlignStart)
	})
	return base.Popover{
		TestID:    spec.TestID,
		Open:      open.Get,
		Disabled:  spec.Disabled,
		Placement: nsgocore.PlaceBottom,
		Align:     nsgocore.AlignStart,
		Offset:    4,
		Margin:    8,
		OnOpenChange: func(v bool, _ base.Reason) {
			if v {
				if b, ok := triggerRef.Bounds(); ok && b.Size.Width > 0 {
					w := b.Size.Width
					if w < 140 {
						w = 140
					}
					popupW.Set(w)
				}
			} else {
				query.Set("")
			}
			open.Set(v)
		},
		Style: triggerStyle,
		StyleFunc: func() nsgocore.Style {
			bg := sharedtheme.RoleColor(cx, "inputBg")
			if open.Get() {
				bg = colors.Inset()
			}
			st := nsgocore.Style{
				Background:   bg,
				BorderColor:  colors.Border(),
				Hover:        &nsgocore.Style{Background: colors.Hover()},
				FocusVisible: nsui.FocusRing(cx, -1),
			}
			if spec.StyleFunc != nil {
				st = st.Merge(spec.StyleFunc())
			}
			return st
		},
		PopupStyle: nsgocore.Style{
			Padding:         nsgocore.All(4),
			CornerRadius:    10,
			BorderWidth:     1,
			Gap:             4,
			TransformOrigin: origin,
			Transition:      tr,
		},
		PopupStyleFunc: func() nsgocore.Style {
			t, o, _, _ := PopupMotion(cx, spec.MotionMode, spec.ReducedMotion, nsgocore.PlaceBottom, nsgocore.AlignStart)
			st := OverlayMenuStyle(cx, 10)
			st.Width = nsgocore.Pt(popupW.Get())
			st.TransformOrigin = o
			st.Transition = t
			return st
		},
		StartingStyle: startSt,
		EndingStyle:   endSt,
		Trigger: nsgocore.View{
			Ref:   triggerRef,
			Label: triggerLabel,
			Style: nsgocore.Style{
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifySpaceBetween,
				Width:          nsgocore.Pct(100),
				Gap:            6,
			},
			Children: []nsgocore.Node{
				labelNode,
				icons.Node(icons.ChevronDown, 12, colors.Muted),
			},
		},
		Children: popChildren,
	}
}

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
