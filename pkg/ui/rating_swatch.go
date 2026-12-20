package ui

import (
	"fmt"
	"strings"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"
)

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

func ColorSwatchBar(cx *nsgocore.Scope, colorsHex []string, selectedHex func() string, onSelect func(string), testID string) nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	if len(colorsHex) == 0 {
		return nil
	}
	swatchSize := AdaptivePoints(cx, 22, MobileSwatchSize)
	gap := AdaptivePoints(cx, 8, 10)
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
