package nsapp

import (
	"fmt"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// mediaKindIcon returns the Lucide glyph corresponding to a media kind.
func mediaKindIcon(kind string) func() *nsgocore.SVG {
	switch kind {
	case "video":
		return lucide.Film
	case "audio":
		return lucide.Music
	default:
		return lucide.File
	}
}

// mediaPlaceholder renders the inset fallback box used when an item lacks a
// raster thumbnail (shared across gallery list rows, grid tiles, and inspector).
func mediaPlaceholder(cx *nsgocore.Scope, kind, ext string, iconSize nsgocore.Points, height nsgocore.Points, cornerRadius nsgocore.Points) nsgocore.Node {
	colors := ui.ColorsOf(cx)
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
	children := []nsgocore.Node{ui.Icon(mediaKindIcon(kind), iconSize, colors.Muted)}
	if ext != "" {
		st.Gap = 6
		children = append(children, ui.Text(ext, 11, ui.Semibold, colors.Muted))
	}
	return nsgocore.View{
		Style:     st,
		StyleFunc: ui.Filled(colors.Inset),
		Children:  children,
	}
}

// selectionRingOverlay renders the pointer-transparent accent outline placed
// over gallery thumbnails to indicate selection or file-drop hover state.
func selectionRingOverlay(cx *nsgocore.Scope, itemID string, radius nsgocore.Points, isSelected func() bool, isDropOver func() bool) nsgocore.Node {
	colors := ui.ColorsOf(cx)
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
			BorderCurve:  nsgocore.BorderCurveContinuous,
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
func itemNamePill(cx *nsgocore.Scope, itemID, name string, fontSize nsgocore.Points, unselectedWeight nsgocore.FontWeight, maxWidth nsgocore.Length, isSelected func() bool) nsgocore.Node {
	colors := ui.ColorsOf(cx)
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
				Content:  name,
				MaxLines: 1,
				Style:    nsgocore.Style{FontSize: fontSize},
				StyleFunc: func() nsgocore.Style {
					if isSelected != nil && isSelected() {
						return nsgocore.Style{Color: colors.OnAccent(), FontWeight: ui.Semibold}
					}
					return nsgocore.Style{Color: colors.Text(), FontWeight: unselectedWeight}
				},
			},
		},
	}
}

// variantTogglePill renders the clickable stacked-variant count badge used in
// both gallery list rows (inline) and grid tiles (bottom-right overlay).
func variantTogglePill(cx *nsgocore.Scope, itemID string, count int, label string, overlay bool, onToggle func()) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	st := nsgocore.Style{
		Direction:    nsgocore.Row,
		AlignItems:   nsgocore.AlignCenter,
		Gap:          3,
		Padding:      nsgocore.Symmetric(2, 6),
		CornerRadius: 4,
	}
	fg := colors.OnAccent
	styleFunc := ui.Filled(colors.Accent)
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
			ui.Icon(lucide.Layers, 10, fg),
			ui.Text(fmt.Sprintf("%d", count), 10, ui.Semibold, fg),
		},
	}
}
