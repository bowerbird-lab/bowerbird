package uikit

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"
)

// RatingStars renders an interactive (or read-only when onChange is nil)
// five-star rating bar backed by ui.Rating.
func RatingStars(cx *core.Scope, value func() int, onChange func(int), max int, testID string) core.Node {
	if max <= 0 {
		max = 5
	}
	valFn := value
	if valFn == nil {
		valFn = func() int { return 0 }
	}
	return ui.Rating{
		Value:    valFn,
		OnChange: onChange,
		Max:      max,
		Readonly: onChange == nil,
		Label:    "Rating",
		TestID:   testID,
	}
}

// ColorSwatchBar renders a wrapping row of colour swatches for item palettes
// or filter bars, highlighting the currently selected hex colour.
func ColorSwatchBar(cx *core.Scope, colorsHex []string, selectedHex func() string, onSelect func(string), testID string) core.Node {
	colors := ui.ColorsOf(cx)
	if len(colorsHex) == 0 {
		return nil
	}
	children := make([]core.Node, 0, len(colorsHex))
	for i, raw := range colorsHex {
		hex := strings.TrimSpace(raw)
		parsed, err := sharedtheme.ParseColor(hex)
		if err != nil {
			continue
		}
		swatchID := ""
		if testID != "" {
			swatchID = fmt.Sprintf("%s-%d", testID, i)
		}
		isSelected := func() bool {
			if selectedHex == nil {
				return false
			}
			cur := strings.TrimSpace(selectedHex())
			return cur != "" && strings.EqualFold(cur, hex)
		}
		var onPress func(core.PressEvent)
		if onSelect != nil {
			h := hex
			onPress = func(core.PressEvent) { onSelect(h) }
		}
		swatch := core.View{
			TestID:  swatchID,
			Label:   hex,
			OnPress: onPress,
			Style: core.Style{
				Width:        core.Pt(20),
				Height:       core.Pt(20),
				CornerRadius: 10,
				Background:   parsed,
				BorderCurve:  core.BorderCurveContinuous,
			},
			StyleFunc: func() core.Style {
				if isSelected() {
					return core.Style{
						BorderWidth: 2,
						BorderColor: colors.Accent(),
					}
				}
				return core.Style{
					BorderWidth: 1,
					BorderColor: colors.Border(),
				}
			},
		}
		children = append(children, swatch)
	}
	if len(children) == 0 {
		return nil
	}
	return core.View{
		TestID: testID,
		Style: core.Style{
			Direction: core.Row,
			Wrap:      core.Wrap,
			Gap:       6,
			AlignItems: core.AlignCenter,
		},
		Children: children,
	}
}

// Chip renders a capsule pill with an optional leading icon, active highlight,
// press handler, and remove button.
func Chip(cx *core.Scope, icon func() *core.SVG, label string, active func() bool, onPress func(), onRemove func(), testID string) core.Node {
	colors := ui.ColorsOf(cx)
	isActive := func() bool { return active != nil && active() }

	fg := func() core.Color {
		if isActive() {
			return colors.OnAccent()
		}
		return colors.Text()
	}

	var press func(core.PressEvent)
	if onPress != nil {
		press = func(core.PressEvent) { onPress() }
	}

	children := make([]core.Node, 0, 3)
	if icon != nil {
		children = append(children, ui.Icon(icon, 11, fg))
	}
	children = append(children, core.Text{
		Content:  label,
		MaxLines: 1,
		Style:    core.Style{FontSize: 12, FontWeight: ui.Medium},
		StyleFunc: func() core.Style {
			return core.Style{Color: fg()}
		},
	})

	if onRemove != nil {
		removeID := ""
		if testID != "" {
			removeID = testID + "-remove"
		}
		children = append(children, core.View{
			TestID:  removeID,
			Label:   "Remove " + label,
			OnPress: func(core.PressEvent) { onRemove() },
			Style: core.Style{
				Width:          core.Pt(16),
				Height:         core.Pt(16),
				CornerRadius:   8,
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
			},
			Children: []core.Node{ui.Icon(lucide.X, 10, fg)},
		})
	}

	return core.View{
		TestID:  testID,
		Label:   label,
		OnPress: press,
		Style: core.Style{
			Direction:    core.Row,
			AlignItems:   core.AlignCenter,
			Gap:          5,
			Padding:      core.Symmetric(3, 8),
			CornerRadius: 999,
			BorderWidth:  1,
			BorderCurve:  core.BorderCurveContinuous,
		},
		StyleFunc: func() core.Style {
			if isActive() {
				return core.Style{
					Background:  colors.AccentFill(),
					BorderColor: colors.AccentFill(),
				}
			}
			return core.Style{
				Background:  colors.Surface(),
				BorderColor: colors.Border(),
				Hover:       &core.Style{Background: colors.Hover()},
			}
		},
		Children: children,
	}
}

// TagChip renders a tag capsule with optional selection toggle and remove button.
func TagChip(cx *core.Scope, label string, active func() bool, onPress func(), onRemove func(), testID string) core.Node {
	return Chip(cx, lucide.Tag, label, active, onPress, onRemove, testID)
}

// FolderChip renders a folder capsule with optional selection toggle and remove button.
func FolderChip(cx *core.Scope, label string, active func() bool, onPress func(), onRemove func(), testID string) core.Node {
	return Chip(cx, lucide.Folder, label, active, onPress, onRemove, testID)
}

// EmptyState renders a centred placeholder card with an icon, title, subtitle
// and optional primary call-to-action button.
func EmptyState(cx *core.Scope, icon func() *core.SVG, title, subtitle, actionLabel string, onAction func(), testID string) core.Node {
	colors := ui.ColorsOf(cx)
	var children []core.Node
	if icon != nil {
		children = append(children, core.View{
			Style: core.Style{
				Width:          core.Pt(52),
				Height:         core.Pt(52),
				CornerRadius:   26,
				AlignItems:     core.AlignCenter,
				JustifyContent: core.JustifyCenter,
			},
			StyleFunc: func() core.Style {
				return core.Style{
					Background:  colors.Inset(),
					BorderWidth: 1,
					BorderColor: colors.Border(),
				}
			},
			Children: []core.Node{ui.Icon(icon, 24, colors.Muted)},
		})
	}
	if title != "" {
		children = append(children, ui.Text(title, 15, ui.Semibold, colors.Text))
	}
	if subtitle != "" {
		children = append(children, core.Text{
			Content: subtitle,
			Style: core.Style{
				FontSize:   13,
				LineHeight: 18,
				TextAlign:  core.TextAlignCenter,
				MaxWidth:   core.Pt(340),
			},
			StyleFunc: ui.Colored(colors.Muted),
		})
	}
	if actionLabel != "" && onAction != nil {
		btnID := ""
		if testID != "" {
			btnID = testID + "-action"
		}
		children = append(children, ui.Button{
			TestID:  btnID,
			Text:    actionLabel,
			Variant: ui.ButtonPrimary,
			OnPress: onAction,
			Style:   core.Style{Margin: core.Edges{Top: 6}},
		})
	}
	return core.View{
		TestID: testID,
		Style: core.Style{
			FlexGrow:       1,
			FlexShrink:     1,
			MinHeight:      core.Pt(220),
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifyCenter,
			Gap:            8,
			Padding:        core.All(24),
		},
		Children: children,
	}
}

// SectionHeader renders a compact muted header label with an optional trailing node.
func SectionHeader(cx *core.Scope, title string, trailing core.Node) core.Node {
	colors := ui.ColorsOf(cx)
	children := []core.Node{
		ui.Text(title, 11, ui.Semibold, colors.Muted),
	}
	if trailing != nil {
		children = append(children, trailing)
	}
	return core.View{
		Style: core.Style{
			Direction:      core.Row,
			AlignItems:     core.AlignCenter,
			JustifyContent: core.JustifySpaceBetween,
			Gap:            8,
		},
		Children: children,
	}
}

// FormatBytes formats a byte size into a compact human-readable string.
func FormatBytes(size int64) string {
	if size <= 0 {
		return "0 B"
	}
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}
	div, exp := int64(unit), 0
	for n := size / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	suffixes := []string{"KB", "MB", "GB", "TB"}
	if exp >= len(suffixes) {
		exp = len(suffixes) - 1
	}
	return fmt.Sprintf("%.1f %s", float64(size)/float64(div), suffixes[exp])
}
