package ui

import (
	"fmt"
	"strings"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"
)

// RatingStars renders an interactive (or read-only when onChange is nil)
// five-star rating bar backed by nsui.Rating with mobile touch sizing.
func RatingStars(cx *nsgocore.Scope, value func() int, onChange func(int), max int, testID string) nsgocore.Node {
	if max <= 0 {
		max = 5
	}
	valFn := value
	if valFn == nil {
		valFn = func() int { return 0 }
	}
	var st nsgocore.Style
	if IsMobileScope(cx) {
		st.MinHeight = nsgocore.Pt(MobileRowMinHeight)
		st.AlignItems = nsgocore.AlignCenter
	}
	return nsui.Rating{
		Value:    valFn,
		OnChange: onChange,
		Max:      max,
		Readonly: onChange == nil,
		Label:    "Rating",
		TestID:   testID,
		Style:    st,
	}
}

// ColorSwatchBar renders a wrapping row of colour swatches for item palettes
// or filter bars, highlighting the currently selected hex colour and scaling
// swatch touch targets up on mobile.
func ColorSwatchBar(cx *nsgocore.Scope, colorsHex []string, selectedHex func() string, onSelect func(string), testID string) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	if len(colorsHex) == 0 {
		return nil
	}
	swatchSize := AdaptivePoints(cx, 20, MobileSwatchSize)
	gap := AdaptivePoints(cx, 6, 10)
	children := make([]nsgocore.Node, 0, len(colorsHex))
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
		var onPress func(nsgocore.PressEvent)
		if onSelect != nil {
			h := hex
			onPress = func(nsgocore.PressEvent) { onSelect(h) }
		}
		swatch := nsgocore.View{
			TestID:  swatchID,
			Label:   hex,
			OnPress: onPress,
			Style: nsgocore.Style{
				Width:        nsgocore.Pt(swatchSize),
				Height:       nsgocore.Pt(swatchSize),
				CornerRadius: swatchSize / 2,
				Background:   parsed,
				BorderCurve:  nsgocore.BorderCurveContinuous,
			},
			StyleFunc: func() nsgocore.Style {
				if isSelected() {
					return nsgocore.Style{
						BorderWidth: 2,
						BorderColor: colors.Accent(),
					}
				}
				return nsgocore.Style{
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
	return nsgocore.View{
		TestID: testID,
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			Wrap:       nsgocore.Wrap,
			Gap:        gap,
			AlignItems: nsgocore.AlignCenter,
		},
		Children: children,
	}
}
