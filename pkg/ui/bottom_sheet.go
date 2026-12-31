package ui

import (
	nsgocore "github.com/nsgo-dev/nsgo/core"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"github.com/owocc/bowerbird/shared/icons"
)

type BottomSheetSpec struct {
	LayerTestID    string
	BackdropTestID string
	SheetTestID    string
	CloseTestID    string
	ScrollTestID   string
	Title          string
	TitleLeading   nsgocore.Node
	HeaderActions  []nsgocore.Node
	ShowClose      bool
	CloseLabel     string
	ZIndex         int
	CornerRadius   nsgocore.Points
	MaxHeightPct   float32
	BodyMaxHeight  nsgocore.Points
	BodyPadding    nsgocore.Edges
	BodyGap        nsgocore.Points
	Footer         nsgocore.Node
	ShowFooterRule bool
	Back           *PredictiveBack
	OnClose        func()
	Children       []nsgocore.Node
}

type bottomSheetPalette struct {
	bg             nsgocore.Color
	fg1            nsgocore.Color
	fg3            nsgocore.Color
	borderSubtle   nsgocore.Color
	borderStrong   nsgocore.Color
	btnSecondaryBg nsgocore.Color
	btnSecondaryFg nsgocore.Color
	rowHover       nsgocore.Color
}

func resolveBottomSheetPalette(colors nsui.Colors) bottomSheetPalette {
	bg := colors.Background()
	r, g, b, _ := bg.Components()
	dark := (0.2126*r + 0.7152*g + 0.0722*b) < 0.5
	p := bottomSheetPalette{
		bg:           bg,
		fg1:          colors.Text(),
		fg3:          colors.Muted(),
		borderSubtle: colors.Border(),
	}
	if dark {
		p.borderStrong = nsgocore.RGBA(0xFFFFFF, 0.14)
		p.btnSecondaryBg = colors.Inset()
		p.btnSecondaryFg = colors.Text()
		p.rowHover = nsgocore.RGBA(0xFFFFFF, 0.08)
	} else {
		p.borderStrong = nsgocore.RGBA(0x000000, 0.16)
		p.btnSecondaryBg = nsgocore.RGB(0xF2F3F5)
		p.btnSecondaryFg = nsgocore.RGB(0x1B1B1B)
		p.rowHover = nsgocore.RGBA(0x000000, 0.068)
	}
	return p
}

func BottomSheetIconButton(cx *nsgocore.Scope, testID, label string, iconFn func() *icons.Icon, size nsgocore.Points, onPress func()) nsgocore.Node {
	p := resolveBottomSheetPalette(nsui.ColorsOf(cx))
	if size <= 0 {
		size = 15
	}
	return nsgocore.View{
		TestID: testID,
		Label:  label,
		Role:   nsgocore.RoleButton,
		Style: nsgocore.Style{
			Width:          nsgocore.Pt(32),
			Height:         nsgocore.Pt(32),
			CornerRadius:   999,
			Background:     p.btnSecondaryBg,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			FlexShrink:     nsgocore.NoShrink,
			Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.7)},
		},
		OnPress: func(nsgocore.PressEvent) {
			if onPress != nil {
				onPress()
			}
		},
		Children: []nsgocore.Node{
			icons.Static(iconFn(), size, p.btnSecondaryFg),
		},
	}
}

func BottomSheet(cx *nsgocore.Scope, spec BottomSheetSpec) nsgocore.Node {
	p := resolveBottomSheetPalette(nsui.ColorsOf(cx))
	zIndex := spec.ZIndex
	if zIndex <= 0 {
		zIndex = 45
	}
	radius := spec.CornerRadius
	if radius <= 0 {
		radius = 34
	}
	maxPct := spec.MaxHeightPct
	if maxPct <= 0 {
		maxPct = 78
	}
	if maxPct > 86 {
		maxPct = 86
	}
	bodyMaxH := spec.BodyMaxHeight
	if bodyMaxH <= 0 {
		bodyMaxH = 420
	}
	bodyPad := spec.BodyPadding
	if bodyPad == (nsgocore.Edges{}) {
		bodyPad = nsgocore.Edges{Top: 2, Left: 16, Right: 16, Bottom: 12}
	}
	bodyGap := spec.BodyGap
	if bodyGap <= 0 {
		bodyGap = 6
	}
	closeLabel := spec.CloseLabel
	if closeLabel == "" {
		closeLabel = "Close"
	}

	closeSheet := func() {
		if spec.OnClose != nil {
			spec.OnClose()
		}
	}

	var dragDismissed bool
	handlePan := func(ev nsgocore.PanEvent) {
		switch ev.Phase {
		case nsgocore.GestureBegan:
			dragDismissed = false
		case nsgocore.GestureChanged, nsgocore.GestureEnded:
			if !dragDismissed && ev.Translation.Y > 48 {
				dragDismissed = true
				closeSheet()
			}
		}
	}

	sheetChildren := make([]nsgocore.Node, 0, 5)
	sheetChildren = append(sheetChildren, nsgocore.View{
		Style: nsgocore.Style{
			Padding:        nsgocore.Edges{Top: 10, Bottom: 6},
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			FlexShrink:     nsgocore.NoShrink,
		},
		OnPan: handlePan,
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Width:        nsgocore.Pt(40),
					Height:       nsgocore.Pt(4.5),
					CornerRadius: 999,
					Background:   p.borderStrong,
				},
			},
		},
	})

	hasHeader := spec.Title != "" || spec.TitleLeading != nil || len(spec.HeaderActions) > 0 || spec.ShowClose
	if hasHeader {
		leftKids := make([]nsgocore.Node, 0, 2)
		if spec.TitleLeading != nil {
			leftKids = append(leftKids, spec.TitleLeading)
		}
		if spec.Title != "" {
			leftKids = append(leftKids, nsgocore.Text{
				Content:  spec.Title,
				MaxLines: 1,
				Style: nsgocore.Style{
					FontSize:      18,
					FontWeight:    nsui.Bold,
					LetterSpacing: -0.35,
					Color:         p.fg1,
					FlexShrink:    nsgocore.Shrink(1),
				},
			})
		}

		rightKids := make([]nsgocore.Node, 0, len(spec.HeaderActions)+1)
		rightKids = append(rightKids, spec.HeaderActions...)
		if spec.ShowClose {
			rightKids = append(rightKids, BottomSheetIconButton(cx, spec.CloseTestID, closeLabel, icons.X, 15, closeSheet))
		}

		headerChildren := []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Direction:  nsgocore.Row,
					AlignItems: nsgocore.AlignCenter,
					Gap:        10,
					FlexGrow:   1,
					MinWidth:   nsgocore.Pt(0),
				},
				Children: leftKids,
			},
		}
		if len(rightKids) > 0 {
			headerChildren = append(headerChildren, nsgocore.View{
				Style: nsgocore.Style{
					Direction:  nsgocore.Row,
					AlignItems: nsgocore.AlignCenter,
					Gap:        8,
					FlexShrink: nsgocore.NoShrink,
				},
				Children: rightKids,
			})
		}
		sheetChildren = append(sheetChildren, nsgocore.View{
			Style: nsgocore.Style{
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifySpaceBetween,
				Gap:            10,
				Padding:        nsgocore.Edges{Top: 8, Left: 20, Right: 20, Bottom: 12},
				FlexShrink:     nsgocore.NoShrink,
			},
			OnPan:    handlePan,
			Children: headerChildren,
		})
	}

	sheetChildren = append(sheetChildren, nsgocore.Scroll{
		TestID: spec.ScrollTestID,
		Style: nsgocore.Style{
			MaxHeight:  nsgocore.Pt(bodyMaxH),
			FlexShrink: nsgocore.Shrink(1),
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Padding: bodyPad,
					Gap:     bodyGap,
				},
				Children: spec.Children,
			},
		},
	})

	if spec.Footer != nil {
		if spec.ShowFooterRule {
			sheetChildren = append(sheetChildren, nsgocore.View{
				Style: nsgocore.Style{
					Height:     nsgocore.Pt(0.5),
					Background: p.borderSubtle,
					Margin:     nsgocore.Edges{Top: 4, Left: 20, Right: 20, Bottom: 12},
					FlexShrink: nsgocore.NoShrink,
				},
			})
		}
		sheetChildren = append(sheetChildren, spec.Footer)
	}

	return nsgocore.View{
		TestID: spec.LayerTestID,
		Style: nsgocore.Style{
			Position: nsgocore.Absolute,
			Top:      nsgocore.Pt(0),
			Left:     nsgocore.Pt(0),
			Right:    nsgocore.Pt(0),
			Bottom:   nsgocore.Pt(0),
			ZIndex:   zIndex,
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				TestID: spec.BackdropTestID,
				StyleFunc: func() nsgocore.Style {
					alpha := float32(0.36)
					if spec.Back != nil && spec.Back.IsActive() {
						alpha = spec.Back.ScrimOpacity(0.36)
					}
					return nsgocore.Style{
						Position:   nsgocore.Absolute,
						Top:        nsgocore.Pt(0),
						Left:       nsgocore.Pt(0),
						Right:      nsgocore.Pt(0),
						Bottom:     nsgocore.Pt(0),
						Background: nsgocore.RGBA(0x000000, alpha),
					}
				},
				OnPress: func(nsgocore.PressEvent) { closeSheet() },
			},
			nsgocore.View{
				TestID: spec.SheetTestID,
				StyleFunc: func() nsgocore.Style {
					safe := nsgocore.Insets(cx)
					st := nsgocore.Style{
						Position:    nsgocore.Absolute,
						Left:        nsgocore.Pt(0),
						Right:       nsgocore.Pt(0),
						Bottom:      nsgocore.Pt(0),
						Background:  p.bg,
						CornerRadii: nsgocore.Corners{TopLeft: radius, TopRight: radius},
						Padding:     nsgocore.Edges{Bottom: safe.Bottom + 10},
						Overflow:    nsgocore.Hidden,
						MaxHeight:   nsgocore.Pct(maxPct),
						Shadows:     []nsgocore.BoxShadow{{Offset: nsgocore.Point{Y: -6}, Blur: 28, Color: nsgocore.RGBA(0, 0.16)}},
					}
					if spec.Back != nil && spec.Back.IsActive() {
						st.Transform = nsgocore.Transform{TranslateY: nsgocore.Points(spec.Back.ProgressValue() * 240)}
					}
					return st
				},
				Children: sheetChildren,
			},
		},
	}
}
