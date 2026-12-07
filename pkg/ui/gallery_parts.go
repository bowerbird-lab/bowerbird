package ui

import (
	"fmt"
	"time"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"github.com/owocc/bowerbird/shared/icons"
)

// MediaKindIcon returns the icon glyph corresponding to a media kind.
func MediaKindIcon(kind string) func() *nsgocore.SVG {
	switch kind {
	case "video":
		return icons.Film
	case "audio":
		return icons.Music
	default:
		return icons.File
	}
}

// MediaPlaceholder renders the inset fallback box used when an item lacks a
// raster thumbnail (shared across gallery list rows, grid tiles, and inspector).
func MediaPlaceholder(cx *nsgocore.Scope, kind, ext string, iconSize nsgocore.Points, height nsgocore.Points, cornerRadius nsgocore.Points, styleOverride ...FileIconStyle) nsgocore.Node {
	docSize := iconSize * 2.1
	if iconSize <= 18 {
		docSize = iconSize * 1.5
	}
	return MediaPlaceholderFunc(cx, kind, ext, func() nsgocore.Points { return docSize }, height, cornerRadius, styleOverride...)
}

// MediaPlaceholderFunc renders MediaPlaceholder with a reactive file icon size.
func MediaPlaceholderFunc(cx *nsgocore.Scope, kind, ext string, docSizeFn func() nsgocore.Points, height nsgocore.Points, cornerRadius nsgocore.Points, styleOverride ...FileIconStyle) nsgocore.Node {
	st := nsgocore.Style{
		Width:          nsgocore.Pct(100),
		AlignItems:     nsgocore.AlignCenter,
		JustifyContent: nsgocore.JustifyCenter,
	}
	if height > 0 {
		st.Height = nsgocore.Pt(height)
	} else {
		st.Height = nsgocore.Pct(100)
	}
	if cornerRadius > 0 {
		st.CornerRadius = cornerRadius
	}
	return nsgocore.View{
		Style: st,
		Children: []nsgocore.Node{
			FileIconFunc(cx, ext, kind, docSizeFn, styleOverride...),
		},
	}
}

// selectionRingOverlay renders the pointer-transparent accent outline placed
// over gallery thumbnails to indicate selection or file-drop hover state.
// SelectionRingOverlay renders an overlay ring over an item card when selected or drop-targeted.
func SelectionRingOverlay(cx *nsgocore.Scope, itemID string, radius nsgocore.Points, isSelected func() bool, isDropOver func() bool) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	return nsgocore.View{
		TestID:        "gallery-thumb-ring-" + itemID,
		PointerEvents: nsgocore.PointerEventsNone,
		Style: nsgocore.Style{
			Position:     nsgocore.Absolute,
			Top:          nsgocore.Pt(0),
			Left:         nsgocore.Pt(0),
			Right:        nsgocore.Pt(0),
			Bottom:       nsgocore.Pt(0),
			CornerRadius: radius,
		},
		StyleFunc: func() nsgocore.Style {
			if isDropOver != nil && isDropOver() {
				return nsgocore.Style{
					BorderWidth: 2,
					BorderColor: colors.Accent(),
					Background:  colors.Accent().Faded(0.16),
				}
			}
			if isSelected != nil && isSelected() {
				return nsgocore.Style{BorderWidth: 2, BorderColor: colors.Accent()}
			}
			return nsgocore.Style{BorderColor: nsgocore.Transparent}
		},
	}
}

// itemNamePill renders the single-line item title pill that highlights with the
// theme accent color when the item is selected (shared by list and grid views).
// ItemNamePill renders an item title pill with accent highlight when selected.
func ItemNamePill(cx *nsgocore.Scope, itemID, name string, fontSize nsgocore.Points, unselectedWeight nsgocore.FontWeight, maxWidth nsgocore.Length, isSelected func() bool) nsgocore.Node {
	return itemNamePillNode(cx, itemID, name, nil, fontSize, unselectedWeight, maxWidth, isSelected)
}

// ItemNamePillFunc renders an item title pill whose label updates reactively
// via nameFn without remounting the surrounding tile view.
func ItemNamePillFunc(cx *nsgocore.Scope, itemID string, nameFn func() string, fontSize nsgocore.Points, unselectedWeight nsgocore.FontWeight, maxWidth nsgocore.Length, isSelected func() bool) nsgocore.Node {
	return itemNamePillNode(cx, itemID, "", nameFn, fontSize, unselectedWeight, maxWidth, isSelected)
}

func itemNamePillNode(cx *nsgocore.Scope, itemID, name string, nameFn func() string, fontSize nsgocore.Points, unselectedWeight nsgocore.FontWeight, maxWidth nsgocore.Length, isSelected func() bool) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	return nsgocore.View{
		TestID: "gallery-label-" + itemID,
		Style: nsgocore.Style{
			MaxWidth:     maxWidth,
			CornerRadius: 4,
			Padding:      nsgocore.Symmetric(2, 6),
		},
		StyleFunc: func() nsgocore.Style {
			if isSelected != nil && isSelected() {
				return nsgocore.Style{Background: colors.Accent()}
			}
			return nsgocore.Style{Background: nsgocore.Transparent}
		},
		Children: []nsgocore.Node{
			nsgocore.Text{
				Content:     name,
				ContentFunc: nameFn,
				MaxLines:    1,
				Style:       nsgocore.Style{FontSize: fontSize},
				StyleFunc: func() nsgocore.Style {
					if isSelected != nil && isSelected() {
						return nsgocore.Style{Color: colors.OnAccent(), FontWeight: nsui.Semibold}
					}
					return nsgocore.Style{Color: colors.Text(), FontWeight: unselectedWeight}
				},
			},
		},
	}
}

// PagesTogglePillSpec configures the clickable pages/variant count pill.
type PagesTogglePillSpec struct {
	TestID            string
	ItemID            string
	Count             int
	Label             string
	Overlay           bool
	TopLeft           bool
	Expanded          bool
	EnableTransitions bool
	OnToggle          func()
}

// PagesTogglePill renders a clickable pages count badge with hover, expanded
// highlight, and optional transition feedback.
func PagesTogglePill(cx *nsgocore.Scope, spec PagesTogglePillSpec) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	st := nsgocore.Style{
		Direction:    nsgocore.Row,
		AlignItems:   nsgocore.AlignCenter,
		Gap:          3,
		Padding:      nsgocore.Symmetric(2, 6),
		CornerRadius: 4,
	}
	fg := colors.OnAccent
	if spec.Overlay {
		st.Position = nsgocore.Absolute
		st.CornerRadius = 999
		st.Padding = nsgocore.Symmetric(3, 7)
		if spec.TopLeft {
			st.Top = nsgocore.Pt(6)
			st.Left = nsgocore.Pt(6)
		} else {
			st.Bottom = nsgocore.Pt(6)
			st.Right = nsgocore.Pt(6)
		}
		if !spec.Expanded {
			fg = colors.Background
		}
	}
	if spec.EnableTransitions {
		st.Transition = nsgocore.Transition{
			Duration:   150 * time.Millisecond,
			Easing:     nsgocore.Curve{X1: 0.22, Y1: 1, X2: 0.36, Y2: 1},
			Properties: nsgocore.TransitionBackground | nsgocore.TransitionTransform,
		}
	}
	styleFunc := func() nsgocore.Style {
		if spec.Expanded || !spec.Overlay {
			return nsgocore.Style{
				Background: colors.Accent(),
				Hover: &nsgocore.Style{
					Background: colors.Accent().Faded(0.88),
					Transform:  nsgocore.Transform{Scale: 1.04},
				},
			}
		}
		return nsgocore.Style{
			Background: colors.Text().Faded(0.78),
			Hover: &nsgocore.Style{
				Background: colors.Text().Faded(0.92),
				Transform:  nsgocore.Transform{Scale: 1.04},
			},
		}
	}
	testID := spec.TestID
	if testID == "" {
		testID = "gallery-variant-toggle-" + spec.ItemID
	}
	return nsgocore.View{
		TestID:    testID,
		Label:     spec.Label,
		Role:      nsgocore.RoleButton,
		OnPress:   func(nsgocore.PressEvent) { if spec.OnToggle != nil { spec.OnToggle() } },
		Style:     st,
		StyleFunc: styleFunc,
		Children: []nsgocore.Node{
			nsui.Icon(icons.Layers, 10, fg),
			nsui.Text(fmt.Sprintf("%d", spec.Count), 10, nsui.Semibold, fg),
		},
	}
}

// VariantTogglePill renders a clickable variant count badge.
func VariantTogglePill(cx *nsgocore.Scope, itemID string, count int, label string, overlay bool, onToggle func()) nsgocore.Node {
	return PagesTogglePill(cx, PagesTogglePillSpec{
		ItemID:   itemID,
		Count:    count,
		Label:    label,
		Overlay:  overlay,
		OnToggle: onToggle,
	})
}
