package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// FieldSpec configures a form field: a label and description above a control,
// with an optional error below, as Pond's field-control.
type FieldSpec struct {
	TestID           string
	Label            string
	LabelFunc        func() string
	Description      string
	DescriptionFunc  func() string
	Error            string
	ErrorFunc        func() string
	Required         bool
	Control          nsgocore.Node
	Horizontal       bool
	Style            nsgocore.Style

	// UIStyle selects the unified styled field layout or a compact
	// platform-native form row.
	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

// Field renders a labeled form control with the app's UIStyle.
func Field(cx *nsgocore.Scope, spec FieldSpec) nsgocore.Node {
	return UIStyleNode(spec.UIStyle, func(cx *nsgocore.Scope) nsgocore.Node {
		return nativeField(cx, spec)
	}, func(cx *nsgocore.Scope) nsgocore.Node {
		return styledField(cx, spec)
	})
}

func fieldStrings(spec FieldSpec) (label, desc, errText func() string) {
	label = func() string {
		if spec.LabelFunc != nil {
			return spec.LabelFunc()
		}
		return spec.Label
	}
	desc = func() string {
		if spec.DescriptionFunc != nil {
			return spec.DescriptionFunc()
		}
		return spec.Description
	}
	errText = func() string {
		if spec.ErrorFunc != nil {
			return spec.ErrorFunc()
		}
		return spec.Error
	}
	return
}

func styledField(cx *nsgocore.Scope, spec FieldSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	label, desc, errText := fieldStrings(spec)
	labelNode := nsui.Textf(func() string {
		text := label()
		if spec.Required {
			text += " *"
		}
		return text
	}, 12, nsui.Medium, colors.Text)
	descNode := nsui.Textf(desc, 11, nsui.Regular, colors.Muted)
	errNode := nsui.Textf(errText, 11, nsui.Regular, colors.Danger)

	var children []nsgocore.Node
	textColumn := func() []nsgocore.Node {
		col := []nsgocore.Node{labelNode}
		col = append(col, nsgocore.Show{
			When: func() bool { return desc() != "" },
			Then: func(*nsgocore.Scope) nsgocore.Node { return descNode },
		})
		return col
	}
	if spec.Horizontal {
		children = append(children, nsgocore.View{
			Style:    nsgocore.Style{FlexGrow: 1, Gap: 2},
			Children: textColumn(),
		})
		children = append(children, spec.Control)
	} else {
		children = append(children, nsgocore.View{
			Style:    nsgocore.Style{Gap: 2},
			Children: textColumn(),
		})
		children = append(children, spec.Control)
	}
	children = append(children, nsgocore.Show{
		When: func() bool { return errText() != "" },
		Then: func(*nsgocore.Scope) nsgocore.Node { return errNode },
	})

	direction := nsgocore.Column
	if spec.Horizontal {
		direction = nsgocore.Row
	}
	align := nsgocore.AlignStretch
	if spec.Horizontal {
		align = nsgocore.AlignCenter
	}
	return nsgocore.View{
		TestID: spec.TestID,
		Style: nsgocore.Style{
			Direction:  direction,
			AlignItems: align,
			Gap:        UnifiedControlGap,
		}.Merge(spec.Style),
		Children: children,
	}
}

func nativeField(cx *nsgocore.Scope, spec FieldSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	label, desc, errText := fieldStrings(spec)
	labelText := nsui.Textf(label, 13, nsui.Regular, colors.Text)
	descText := nsui.Textf(desc, 11, nsui.Regular, colors.Muted)
	errTextNode := nsui.Textf(errText, 11, nsui.Regular, colors.Danger)

	labelColumn := []nsgocore.Node{labelText}
	labelColumn = append(labelColumn, nsgocore.Show{
		When: func() bool { return desc() != "" },
		Then: func(*nsgocore.Scope) nsgocore.Node { return descText },
	})
	var children []nsgocore.Node
	if spec.Horizontal {
		children = []nsgocore.Node{
			nsgocore.View{Style: nsgocore.Style{FlexGrow: 1, Gap: 2}, Children: labelColumn},
			spec.Control,
		}
	} else {
		children = []nsgocore.Node{
			nsgocore.View{Style: nsgocore.Style{Gap: 2}, Children: labelColumn},
			spec.Control,
		}
	}
	children = append(children, nsgocore.Show{
		When: func() bool { return errText() != "" },
		Then: func(*nsgocore.Scope) nsgocore.Node { return errTextNode },
	})
	direction := nsgocore.Column
	align := nsgocore.AlignStretch
	if spec.Horizontal {
		direction, align = nsgocore.Row, nsgocore.AlignCenter
	}
	return nsgocore.View{
		TestID: spec.TestID,
		Style: nsgocore.Style{
			Direction:  direction,
			AlignItems: align,
			Gap:        UnifiedControlGap,
		}.Merge(spec.Style),
		Children: children,
	}
}
