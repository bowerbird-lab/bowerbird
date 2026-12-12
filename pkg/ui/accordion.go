package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"github.com/owocc/bowerbird/shared/icons"
)

// AccordionEntry is one titled section of an Accordion.
type AccordionEntry struct {
	TestID   string
	Title    string
	Content  nsgocore.Node
	Disabled func() bool
}

// AccordionSpec configures an accordion. Open reports which entry is expanded,
// and OnOpenChange is asked to change it.
type AccordionSpec struct {
	TestID       string
	Entries      []AccordionEntry
	Open         func(index int) bool
	OnOpenChange func(index int, open bool)
	Style        nsgocore.Style

	// UIStyle selects the unified styled accordion or the platform-native one.
	UIStyle       func() UIStyle
	MotionMode    func() MotionMode
	ReducedMotion func() bool
}

// Accordion renders an accordion with the app's UIStyle.
func Accordion(cx *nsgocore.Scope, spec AccordionSpec) nsgocore.Node {
	return UIStyleNode(spec.UIStyle, func(cx *nsgocore.Scope) nsgocore.Node {
		return nativeAccordion(cx, spec)
	}, func(cx *nsgocore.Scope) nsgocore.Node {
		return styledAccordion(cx, spec)
	})
}

func nativeAccordion(cx *nsgocore.Scope, spec AccordionSpec) nsgocore.Node {
	items := make([]nsui.AccordionItem, 0, len(spec.Entries))
	for _, e := range spec.Entries {
		items = append(items, nsui.AccordionItem{
			Text:     e.Title,
			Content:  e.Content,
			Disabled: e.Disabled,
			TestID:   e.TestID,
		})
	}
	return nsui.Accordion{
		Items:        items,
		Open:         spec.Open,
		OnOpenChange: spec.OnOpenChange,
		TestID:       spec.TestID,
		Style:        spec.Style,
	}
}

func styledAccordion(cx *nsgocore.Scope, spec AccordionSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	rows := make([]nsgocore.Node, 0, len(spec.Entries))
	for i, e := range spec.Entries {
		index := i
		entry := e
		isOpen := func() bool { return spec.Open != nil && spec.Open(index) }
		header := nsgocore.View{
			TestID:   entry.TestID,
			Role:     nsgocore.RoleButton,
			Label:    entry.Title,
			Disabled: entry.Disabled,
			OnPress: func(nsgocore.PressEvent) {
				if entry.Disabled != nil && entry.Disabled() {
					return
				}
				if spec.OnOpenChange != nil {
					spec.OnOpenChange(index, !isOpen())
				}
			},
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				MinHeight:    nsgocore.Pt(AdaptivePoints(cx, 34, MobileRowMinHeight)),
				Padding:      nsgocore.Symmetric(0, AdaptivePoints(cx, 10, 12)),
				CornerRadius: UnifiedCornerRadius,
				Gap:          8,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{
					Hover: UnifiedHover(cx, spec.MotionMode, spec.ReducedMotion, colors.Hover()),
				}
			},
			Children: []nsgocore.Node{
				nsui.Text(entry.Title, AdaptivePoints(cx, 13, 15), nsui.Medium, colors.Text),
				nsgocore.View{
					PointerEvents: nsgocore.PointerEventsNone,
					Style:         nsgocore.Style{Transform: nsgocore.Transform{Scale: 1}},
					StyleFunc: func() nsgocore.Style {
						rotation := float32(0)
						if isOpen() {
							rotation = 90
						}
						return nsgocore.Style{
							Transform:  nsgocore.Transform{Rotate: rotation},
							Transition: MotionTransition(cx, spec.MotionMode, spec.ReducedMotion, nsgocore.Transition{Duration: UnifiedRevealTransition.Duration, Easing: nsgocore.EaseOut, Properties: nsgocore.TransitionTransform}),
						}
					},
					Children: []nsgocore.Node{
						nsui.Icon(icons.ChevronRight, 14, colors.Muted),
					},
				},
			},
		}
		body := nsgocore.Show{
			When: isOpen,
			Then: func(cx *nsgocore.Scope) nsgocore.Node {
				return nsgocore.View{
					Style: nsgocore.Style{
						Padding: nsgocore.Edges{Top: 2, Bottom: 10, Left: AdaptivePoints(cx, 10, 12), Right: AdaptivePoints(cx, 10, 12)},
					},
					Children: []nsgocore.Node{entry.Content},
				}
			},
		}
		rows = append(rows, nsgocore.View{
			Style: nsgocore.Style{Gap: 0},
			Children: []nsgocore.Node{
				header,
				body,
			},
		})
	}
	return nsgocore.View{
		TestID: spec.TestID,
		Style: nsgocore.Style{
			Direction:    nsgocore.Column,
			BorderWidth:  1,
			BorderColor:  colors.Border(),
			CornerRadius: UnifiedCornerRadius,
			Padding:      nsgocore.All(2),
			Background:   colors.Surface(),
		}.Merge(spec.Style),
		Children: rows,
	}
}
