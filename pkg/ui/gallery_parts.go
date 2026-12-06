package ui

import (
	"fmt"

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
func MediaPlaceholder(cx *nsgocore.Scope, kind, ext string, iconSize nsgocore.Points, height nsgocore.Points, cornerRadius nsgocore.Points) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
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
	children := []nsgocore.Node{nsui.Icon(MediaKindIcon(kind), iconSize, colors.Muted)}
	if ext != "" {
		st.Gap = 6
		children = append(children, nsui.Text(ext, 11, nsui.Semibold, colors.Muted))
	}
	return nsgocore.View{
		Style:     st,
		StyleFunc: nsui.Filled(colors.Inset),
		Children:  children,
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

// variantTogglePill renders the clickable stacked-variant count badge used in
// both gallery list rows (inline) and grid tiles (bottom-right overlay).
// VariantTogglePill renders a clickable variant count badge.
func VariantTogglePill(cx *nsgocore.Scope, itemID string, count int, label string, overlay bool, onToggle func()) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	st := nsgocore.Style{
		Direction:    nsgocore.Row,
		AlignItems:   nsgocore.AlignCenter,
		Gap:          3,
		Padding:      nsgocore.Symmetric(2, 6),
		CornerRadius: 4,
	}
	fg := colors.OnAccent
	styleFunc := nsui.Filled(colors.Accent)
	if overlay {
		st.Position = nsgocore.Absolute
		st.Bottom = nsgocore.Pt(6)
		st.Right = nsgocore.Pt(6)
		st.CornerRadius = 999
		fg = colors.Background
		styleFunc = func() nsgocore.Style { return nsgocore.Style{Background: colors.Text().Faded(0.75)} }
	}
	return nsgocore.View{
		TestID:    "gallery-variant-toggle-" + itemID,
		Label:     label,
		Role:      nsgocore.RoleButton,
		OnPress:   func(nsgocore.PressEvent) { onToggle() },
		Style:     st,
		StyleFunc: styleFunc,
		Children: []nsgocore.Node{
			nsui.Icon(icons.Layers, 10, fg),
			nsui.Text(fmt.Sprintf("%d", count), 10, nsui.Semibold, fg),
		},
	}
}
