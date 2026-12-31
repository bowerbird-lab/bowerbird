package nsapp

import (
	"math"
	"strings"
	"time"

	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"
	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type setupStep int

const (
	setupStepStart setupStep = iota
	setupStepCreate
	setupStepOpening
)

type setupArchCard struct {
	id       string
	glyph    string
	angleDeg float64
	arcDeg   float64
	delayMs  int
	preset   FlutedGlassPreset
}

var setupArchCards = []setupArchCard{
	{
		id: "film", glyph: "▶",
		angleDeg: -98, arcDeg: -188, delayMs: 480,
		preset: FlutedGlassPreset{
			ID: "film", Mode: FlutedModePlume, IsDark: true,
			Base: nsgocore.RGB(0x14090D), Primary: nsgocore.RGB(0xF43F5E),
			Secondary: nsgocore.RGB(0x9F1239), Accent: nsgocore.RGB(0xFDA4AF),
			FluteDensity: 34, Refraction: 0.62, Intensity: 1.00, Speed: 0.50, Grain: 0.010,
		},
	},
	{
		id: "type", glyph: "Aa",
		angleDeg: -73.5, arcDeg: -163.5, delayMs: 425,
		preset: FlutedGlassPreset{
			ID: "ember", Mode: FlutedModePlume, IsDark: true,
			Base: nsgocore.RGB(0x0E0E10), Primary: nsgocore.RGB(0xF0581D),
			Secondary: nsgocore.RGB(0xB83C12), Accent: nsgocore.RGB(0xFF9E5A),
			FluteDensity: 34, Refraction: 0.64, Intensity: 1.02, Speed: 0.54, Grain: 0.010,
		},
	},
	{
		id: "systems", glyph: "UI",
		angleDeg: -49, arcDeg: -139, delayMs: 370,
		preset: FlutedGlassPreset{
			ID: "tide", Mode: FlutedModeWave, IsDark: false,
			Base: nsgocore.RGB(0xF3F2EE), Primary: nsgocore.RGB(0x2B4AF0),
			Secondary: nsgocore.RGB(0x6D86F7), Accent: nsgocore.RGB(0xFFFFFF),
			FluteDensity: 34, Refraction: 0.60, Intensity: 0.98, Speed: 0.46, Grain: 0.008,
		},
	},
	{
		id: "mood", glyph: "◉",
		angleDeg: -24.5, arcDeg: -114.5, delayMs: 315,
		preset: FlutedGlassPreset{
			ID: "moss", Mode: FlutedModeCore, IsDark: false,
			Base: nsgocore.RGB(0xEFF1EB), Primary: nsgocore.RGB(0x1E513A),
			Secondary: nsgocore.RGB(0x5B8672), Accent: nsgocore.RGB(0xDCE3DA),
			FluteDensity: 34, Refraction: 0.58, Intensity: 0.96, Speed: 0.42, Grain: 0.008,
		},
	},
	{
		id: "hero", glyph: "✦",
		angleDeg: 0, arcDeg: -90, delayMs: 260,
		preset: FlutedGlassPreset{
			ID: "dusk", Mode: FlutedModeBloom, IsDark: true,
			Base: nsgocore.RGB(0x232758), Primary: nsgocore.RGB(0xF2BFE6),
			Secondary: nsgocore.RGB(0x8864BA), Accent: nsgocore.RGB(0x464B96),
			FluteDensity: 34, Refraction: 0.62, Intensity: 0.98, Speed: 0.44, Grain: 0.010,
		},
	},
	{
		id: "vector", glyph: "∿",
		angleDeg: 24.5, arcDeg: -65.5, delayMs: 205,
		preset: FlutedGlassPreset{
			ID: "night", Mode: FlutedModeShaft, IsDark: true,
			Base: nsgocore.RGB(0x0B0F17), Primary: nsgocore.RGB(0x8CA8FA),
			Secondary: nsgocore.RGB(0x384E8A), Accent: nsgocore.RGB(0xC9D8FF),
			FluteDensity: 34, Refraction: 0.64, Intensity: 1.00, Speed: 0.36, Grain: 0.010,
		},
	},
	{
		id: "shader", glyph: "◇",
		angleDeg: 49, arcDeg: -41, delayMs: 150,
		preset: FlutedGlassPreset{
			ID: "mist", Mode: FlutedModeHorizon, IsDark: false,
			Base: nsgocore.RGB(0x9A9EA4), Primary: nsgocore.RGB(0xFFFFFF),
			Secondary: nsgocore.RGB(0xD5D9DF), Accent: nsgocore.RGB(0x757A82),
			FluteDensity: 34, Refraction: 0.66, Intensity: 1.00, Speed: 0.38, Grain: 0.008,
		},
	},
	{
		id: "palette", glyph: "#",
		angleDeg: 73.5, arcDeg: -16.5, delayMs: 95,
		preset: FlutedGlassPreset{
			ID: "amber", Mode: FlutedModeHorizon, IsDark: false,
			Base: nsgocore.RGB(0xF5EFE6), Primary: nsgocore.RGB(0xF59E0B),
			Secondary: nsgocore.RGB(0xFCD34D), Accent: nsgocore.RGB(0xFFFBEB),
			FluteDensity: 34, Refraction: 0.60, Intensity: 0.96, Speed: 0.42, Grain: 0.008,
		},
	},
	{
		id: "audio", glyph: "≋",
		angleDeg: 98, arcDeg: 8, delayMs: 40,
		preset: FlutedGlassPreset{
			ID: "aurora", Mode: FlutedModeWave, IsDark: true,
			Base: nsgocore.RGB(0x071A1C), Primary: nsgocore.RGB(0x2DD4BF),
			Secondary: nsgocore.RGB(0x0F766E), Accent: nsgocore.RGB(0xCCFBF1),
			FluteDensity: 34, Refraction: 0.62, Intensity: 0.98, Speed: 0.44, Grain: 0.010,
		},
	},
}

func setupPresetForStep(step setupStep, dark bool) FlutedGlassPreset {
	if dark {
		switch step {
		case setupStepCreate:
			return FindFlutedPreset("dusk")
		case setupStepOpening:
			return FindFlutedPreset("night")
		default:
			return FindFlutedPreset("ember")
		}
	}
	switch step {
	case setupStepCreate:
		return FindFlutedPreset("moss")
	case setupStepOpening:
		return FindFlutedPreset("mist")
	default:
		return FindFlutedPreset("tide")
	}
}

const setupDeckAngle = 98.0

func renderArchGradientCard(
	card setupArchCard,
	anim *nsgocore.AnimatedValue,
	paused func() bool,
	originX, originY, radiusR, w, h float32,
	deckAngle float64,
	originPctY float32,
	zIndex int,
) nsgocore.Node {
	ink := flutedInkColor(card.preset.IsDark)
	glyphSize := nsgocore.Points(max(float32(34), w*0.34))
	corner := nsgocore.Points(max(float32(16), w*0.16))

	return nsgocore.View{
		TestID: "setup-arch-arm-" + card.id,
		Style: nsgocore.Style{
			Position:      nsgocore.Absolute,
			Top:           nsgocore.Pt(0),
			Right:         nsgocore.Pt(0),
			Bottom:        nsgocore.Pt(0),
			Left:          nsgocore.Pt(0),
			PointerEvents: nsgocore.PointerEventsNone,
			ZIndex:        zIndex,
			TransformOrigin: nsgocore.ObjectPosition{
				X: nsgocore.PositionAxis{Offset: nsgocore.Pct(50)},
				Y: nsgocore.PositionAxis{Offset: nsgocore.Pct(originPctY)},
			},
			Animated: &nsgocore.AnimatedStyle{
				Rotate: nsgocore.Interpolate(anim, nsgocore.Interpolation{
					Input:  []float64{0, 1},
					Output: []float64{deckAngle, card.angleDeg},
				}),
				Opacity: nsgocore.Interpolate(anim, nsgocore.Interpolation{
					Input:  []float64{0, 0.22, 0.65, 1},
					Output: []float64{0, 0.68, 1, 1},
				}),
			},
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				TestID: "setup-arch-card-" + card.id,
				Style: nsgocore.Style{
					Position:     nsgocore.Absolute,
					Left:         nsgocore.Pt(nsgocore.Points(originX - w*0.5)),
					Top:          nsgocore.Pt(nsgocore.Points(originY - radiusR - h*0.5)),
					Width:        nsgocore.Pt(nsgocore.Points(w)),
					Height:       nsgocore.Pt(nsgocore.Points(h)),
					CornerRadius: corner,
					Overflow:     nsgocore.Hidden,
					Background:   card.preset.Base,
					Shadows: []nsgocore.BoxShadow{
						{Offset: nsgocore.Point{Y: 16}, Blur: 36, Color: nsgocore.RGBA(0x000000, 0.16)},
						{Offset: nsgocore.Point{Y: 2}, Blur: 8, Color: nsgocore.RGBA(0x000000, 0.08)},
					},
					Hover: &nsgocore.Style{
						Transform: nsgocore.Transform{Scale: 1.06, TranslateY: -6},
					},
				},
				Children: []nsgocore.Node{
					FlutedGlassCard(
						card.preset,
						"setup-fluted-card-"+card.id,
						paused,
						nsgocore.Style{
							Position: nsgocore.Absolute,
							Top:      nsgocore.Pt(0),
							Right:    nsgocore.Pt(0),
							Bottom:   nsgocore.Pt(0),
							Left:     nsgocore.Pt(0),
						},
					),
					nsgocore.View{
						Style: nsgocore.Style{
							Position:       nsgocore.Absolute,
							Top:            nsgocore.Pt(0),
							Right:          nsgocore.Pt(0),
							Bottom:         nsgocore.Pt(0),
							Left:           nsgocore.Pt(0),
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifyCenter,
						},
						Children: []nsgocore.Node{
							nsgocore.Text{
								Content: card.glyph,
								Style: nsgocore.Style{
									FontSize:      glyphSize,
									FontWeight:    ui.Bold,
									LetterSpacing: -1.4,
									Color:         ink,
									TextAlign:     nsgocore.TextAlignCenter,
								},
							},
						},
					},
				},
			},
		},
	}
}

func setupMagneticButton(
	testID string,
	text string,
	leadingIcon func() *icons.Icon,
	trailingIcon func() *icons.Icon,
	primary bool,
	fullWidth bool,
	dark func() bool,
	onPress func(),
) nsgocore.Node {
	var children []nsgocore.Node
	fgFn := func() nsgocore.Color {
		if primary {
			if dark() {
				return nsgocore.RGB(0x111115)
			}
			return nsgocore.RGB(0xFFFFFF)
		}
		return flutedInkColor(dark())
	}
	if leadingIcon != nil {
		children = append(children, icons.Node(leadingIcon, 15, fgFn))
	}
	children = append(children, nsgocore.Text{
		Content:  text,
		MaxLines: 1,
		Style:    nsgocore.Style{FontSize: 13.5, FontWeight: ui.Semibold, LetterSpacing: -0.1},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{Color: fgFn()}
		},
	})
	if trailingIcon != nil {
		children = append(children, icons.Node(trailingIcon, 15, fgFn))
	}

	w := nsgocore.Length{}
	if fullWidth {
		w = nsgocore.Pct(100)
	}
	padX := nsgocore.Points(20)
	if primary {
		padX = 24
	}

	return nsgocore.View{
		TestID: testID,
		Label:  text,
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			Gap:            8,
			Height:         nsgocore.Pt(44),
			Width:          w,
			Padding:        nsgocore.Symmetric(0, padX),
			CornerRadius:   999,
			BorderWidth:    1,
			Cursor:         nsgocore.CursorPointer,
			Transition: nsgocore.Transition{
				Duration:   180 * time.Millisecond,
				Properties: nsgocore.TransitionTransform | nsgocore.TransitionOpacity,
			},
		},
		StyleFunc: func() nsgocore.Style {
			isDark := dark()
			if primary {
				if isDark {
					return nsgocore.Style{
						Background:  nsgocore.RGB(0xF8F8FB),
						BorderColor: nsgocore.RGBA(0xFFFFFF, 0.90),
						Shadows: []nsgocore.BoxShadow{
							{Offset: nsgocore.Point{Y: 10}, Blur: 26, Color: nsgocore.RGBA(0x000000, 0.36)},
							{Offset: nsgocore.Point{Y: 0}, Blur: 18, Color: nsgocore.RGBA(0xFFFFFF, 0.16)},
						},
						Hover: &nsgocore.Style{
							Background: nsgocore.RGB(0xFFFFFF),
							Transform:  nsgocore.Transform{Scale: 1.035, TranslateY: -1},
						},
						Pressed: &nsgocore.Style{
							Transform: nsgocore.Transform{Scale: 0.98},
						},
					}
				}
				return nsgocore.Style{
					Background:  nsgocore.RGB(0x141418),
					BorderColor: nsgocore.RGB(0x141418),
					Shadows: []nsgocore.BoxShadow{
						{Offset: nsgocore.Point{Y: 10}, Blur: 24, Color: nsgocore.RGBA(0x000000, 0.22)},
					},
					Hover: &nsgocore.Style{
						Background: nsgocore.RGB(0x232329),
						Transform:  nsgocore.Transform{Scale: 1.035, TranslateY: -1},
					},
					Pressed: &nsgocore.Style{
						Transform: nsgocore.Transform{Scale: 0.98},
					},
				}
			}
			bg := nsgocore.RGBA(0xFFFFFF, 0.56)
			border := nsgocore.RGBA(0x161618, 0.14)
			hoverBG := nsgocore.RGBA(0xFFFFFF, 0.78)
			if isDark {
				bg = nsgocore.RGBA(0xFFFFFF, 0.10)
				border = nsgocore.RGBA(0xFFFFFF, 0.22)
				hoverBG = nsgocore.RGBA(0xFFFFFF, 0.18)
			}
			return nsgocore.Style{
				Background:      bg,
				BorderColor:     border,
				BackdropFilters: []nsgocore.Filter{nsgocore.Blur(18)},
				Hover: &nsgocore.Style{
					Background: hoverBG,
					Transform:  nsgocore.Transform{Scale: 1.025, TranslateY: -1},
				},
				Pressed: &nsgocore.Style{
					Transform: nsgocore.Transform{Scale: 0.985},
				},
			}
		},
		OnPress:  func(nsgocore.PressEvent) { onPress() },
		Children: children,
	}
}

func SetupView(host *Host, ws *Workspace) func(cx *nsgocore.Scope) nsgocore.Node {
	return func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		host.ApplyThemeToScope(cx)
		cx.Effect(func() { host.ApplyThemeToScope(cx) })

		stepSig := nsgocore.NewSignal(cx, setupStepStart)
		errSig := nsgocore.NewSignal(cx, "")
		sizeW := nsgocore.NewSignal(cx, float32(1024))
		sizeH := nsgocore.NewSignal(cx, float32(680))
		reduced := func() bool {
			return ws != nil && ws.MotionMode() == appui.MotionReduced
		}

		cardAnims := make([]*nsgocore.AnimatedValue, len(setupArchCards))
		for i := range setupArchCards {
			cardAnims[i] = nsgocore.NewAnimatedValue(cx, 0)
		}
		heroAnim := nsgocore.NewAnimatedValue(cx, 0)
		createAnim := nsgocore.NewAnimatedValue(cx, 0)

		cardShaderPaused := func() bool {
			return reduced() || stepSig.Get() != setupStepStart
		}

		dealCards := func(show bool) {
			if reduced() {
				v := 0.0
				cv := 1.0
				if show {
					v = 1.0
					cv = 0.0
				}
				for _, a := range cardAnims {
					a.Set(v)
				}
				heroAnim.Set(1.0)
				createAnim.Set(cv)
				return
			}
			for i, card := range setupArchCards {
				if show {
					cx.StartAnimation(
						nsgocore.Sequence(
							nsgocore.Delay(time.Duration(card.delayMs)*time.Millisecond),
							nsgocore.Spring(cardAnims[i], 1.0, nsgocore.SpringConfig{
								Stiffness: 145,
								Damping:   22,
								Mass:      1,
							}),
						),
						nil,
					)
				} else {
					collectDelay := time.Duration(i*28) * time.Millisecond
					cx.StartAnimation(
						nsgocore.Sequence(
							nsgocore.Delay(collectDelay),
							nsgocore.Timing(cardAnims[i], 0.0, nsgocore.TimingConfig{
								Duration: 380 * time.Millisecond,
								Easing:   nsgocore.BezierEasing(nsgocore.Curve{X1: 0.4, Y1: 0, X2: 0.2, Y2: 1}),
							}),
						),
						nil,
					)
				}
			}
			if show {
				createAnim.Set(0.0)
				cx.StartAnimation(
					nsgocore.Sequence(
						nsgocore.Delay(160*time.Millisecond),
						nsgocore.Timing(heroAnim, 1.0, nsgocore.TimingConfig{
							Duration: 460 * time.Millisecond,
							Easing:   nsgocore.BezierEasing(nsgocore.Curve{X1: 0.22, Y1: 1, X2: 0.36, Y2: 1}),
						}),
					),
					nil,
				)
			} else {
				heroAnim.Set(0.0)
				createAnim.Set(0.0)
				cx.StartAnimation(
					nsgocore.Sequence(
						nsgocore.Delay(240*time.Millisecond),
						nsgocore.Timing(createAnim, 1.0, nsgocore.TimingConfig{
							Duration: 360 * time.Millisecond,
							Easing:   nsgocore.BezierEasing(nsgocore.Curve{X1: 0.22, Y1: 1, X2: 0.36, Y2: 1}),
						}),
					),
					nil,
				)
			}
		}

		cx.Effect(func() {
			dealCards(stepSig.Get() == setupStepStart)
		})

		goStep := func(next setupStep) {
			errSig.Set("")
			stepSig.Set(next)
		}

		isDark := func() bool {
			return cx != nil && cx.Dark()
		}

		return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
			openLib := func() {
				cx.PickDirectories(nsgocore.PickDirectoriesOptions{Title: tr.T("setup.openTitle")}, func(dirs []nsgocore.Directory, err error) {
					if err != nil || len(dirs) == 0 || dirs[0].Path == "" {
						return
					}
					goStep(setupStepOpening)
					if _, openErr := ws.svc.OpenLibrary(dirs[0].Path); openErr != nil {
						goStep(setupStepStart)
						errSig.Set(openErr.Error())
						ws.Toast(ui.ToastError, openErr.Error())
						return
					}
					ws.RefreshAll()
				})
			}

			submitCreate := func() {
				name := strings.TrimSpace(ws.newLibName.Get())
				if name == "" {
					errSig.Set(tr.T("setup.errors.enterName"))
					return
				}
				errSig.Set("")
				cx.PickDirectories(nsgocore.PickDirectoriesOptions{Title: tr.T("setup.create.chooseLocation")}, func(dirs []nsgocore.Directory, err error) {
					if err != nil || len(dirs) == 0 || dirs[0].Path == "" {
						return
					}
					ws.newLibParentDir.Set(dirs[0].Path)
					goStep(setupStepOpening)
					if _, createErr := ws.svc.CreateLibrary(dirs[0].Path, name); createErr != nil {
						goStep(setupStepCreate)
						errSig.Set(createErr.Error())
						ws.Toast(ui.ToastError, createErr.Error())
						return
					}
					ws.RefreshAll()
				})
			}

			mobile := layoutFor(host).IsMobile()

			topBar := nsgocore.View{
				Style: nsgocore.Style{Height: nsgocore.Pt(8), Width: nsgocore.Pct(100), ZIndex: 3},
			}

			archLayer := nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
				vw := sizeW.Get()
				vh := sizeH.Get()
				if vw <= 0 {
					vw = 1024
				}
				if vh <= 0 {
					vh = 680
				}
				if mobile || vw < 720 {
					cw, ch := float32(92), float32(114)
					originX := vw * 0.5
					originY := vh * 0.44
					radiusR := vw * 0.38
					indices := []int{3, 4, 5}
					nodes := make([]nsgocore.Node, 0, len(indices))
					for k, idx := range indices {
						c := setupArchCards[idx]
						nodes = append(nodes, renderArchGradientCard(c, cardAnims[idx], cardShaderPaused, originX, originY, radiusR, cw, ch, 24.5, 44, k+1))
					}
					return nsgocore.View{
						TestID: "setup-arch-layer",
						Style: nsgocore.Style{
							Position:      nsgocore.Absolute,
							Top:           nsgocore.Pt(0),
							Right:         nsgocore.Pt(0),
							Bottom:        nsgocore.Pt(0),
							Left:          nsgocore.Pt(0),
							PointerEvents: nsgocore.PointerEventsNone,
							ZIndex:        1,
						},
						Children: nodes,
					}
				}
				scale := float32(math.Min(float64(vw)/980.0, float64(vh)/640.0))
				if scale < 0.72 {
					scale = 0.72
				}
				if scale > 1.35 {
					scale = 1.35
				}
				cw := 140 * scale
				ch := 172 * scale
				originX := vw * 0.5
				originY := vh * 0.875
				radiusR := float32(math.Min(float64(vw)*0.455, float64(vh)*0.715))

				nodes := make([]nsgocore.Node, 0, len(setupArchCards))
				for i, card := range setupArchCards {
					nodes = append(nodes, renderArchGradientCard(card, cardAnims[i], cardShaderPaused, originX, originY, radiusR, cw, ch, setupDeckAngle, 87.5, i+1))
				}
				return nsgocore.View{
					TestID: "setup-arch-layer",
					Style: nsgocore.Style{
						Position:      nsgocore.Absolute,
						Top:           nsgocore.Pt(0),
						Right:         nsgocore.Pt(0),
						Bottom:        nsgocore.Pt(0),
						Left:          nsgocore.Pt(0),
						PointerEvents: nsgocore.PointerEventsNone,
						ZIndex:        1,
					},
					Children: nodes,
				}
			})

			recent := ws.recentLibs.Get()
			recentNodes := make([]nsgocore.Node, 0, len(recent))
			for _, ref := range recent {
				r := ref
				label := r.Name
				if label == "" {
					label = r.Path
				}
				recentNodes = append(recentNodes, nsgocore.View{
					Style: nsgocore.Style{
						Direction:       nsgocore.Row,
						AlignItems:      nsgocore.AlignCenter,
						Gap:             7,
						Padding:         nsgocore.Symmetric(5, 11),
						CornerRadius:    999,
						BorderWidth:     1,
						Cursor:          nsgocore.CursorPointer,
						BackdropFilters: []nsgocore.Filter{nsgocore.Blur(14)},
					},
					StyleFunc: func() nsgocore.Style {
						d := isDark()
						bg := nsgocore.RGBA(0xFFFFFF, 0.42)
						border := nsgocore.RGBA(0x161618, 0.12)
						hoverBG := nsgocore.RGBA(0xFFFFFF, 0.68)
						if d {
							bg = nsgocore.RGBA(0xFFFFFF, 0.08)
							border = nsgocore.RGBA(0xFFFFFF, 0.16)
							hoverBG = nsgocore.RGBA(0xFFFFFF, 0.16)
						}
						return nsgocore.Style{
							Background:  bg,
							BorderColor: border,
							Hover:       &nsgocore.Style{Background: hoverBG},
						}
					},
					OnPress: func(nsgocore.PressEvent) {
						goStep(setupStepOpening)
						if _, err := ws.svc.OpenLibrary(r.Path); err != nil {
							goStep(setupStepStart)
							ws.Toast(ui.ToastError, err.Error())
							return
						}
						ws.RefreshAll()
					},
					Children: []nsgocore.Node{
						icons.Node(icons.Clock, 12, func() nsgocore.Color { return flutedMutedInkColor(isDark()) }),
						nsgocore.Text{
							Content:  label,
							MaxLines: 1,
							Style:    nsgocore.Style{FontSize: 11.5, FontWeight: ui.Medium},
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{Color: flutedInkColor(isDark())}
							},
						},
					},
				})
			}

			var actionChildren []nsgocore.Node
			if mobile {
				actionChildren = []nsgocore.Node{
					setupMagneticButton("setup-create-btn", tr.T("setup.createTitle"), icons.Plus, icons.ArrowRight, true, true, isDark, func() { goStep(setupStepCreate) }),
					setupMagneticButton("setup-open-btn", tr.T("setup.openTitle"), icons.FolderOpen, nil, false, true, isDark, openLib),
					setupMagneticButton("setup-pair-btn", tr.T("setup.pairComputer"), icons.Monitor, nil, false, true, isDark, func() {
						if ws.peersOpen != nil {
							ws.peersOpen.Set(true)
						}
					}),
				}
			} else {
				actionChildren = []nsgocore.Node{
					setupMagneticButton("setup-create-btn", tr.T("setup.createTitle"), icons.Plus, icons.ArrowRight, true, false, isDark, func() { goStep(setupStepCreate) }),
					setupMagneticButton("setup-open-btn", tr.T("setup.openTitle"), icons.FolderOpen, nil, false, false, isDark, openLib),
				}
			}
			dir := nsgocore.Row
			if mobile {
				dir = nsgocore.Column
			}
			actionsNode := nsgocore.View{
				Style: nsgocore.Style{
					Direction:      dir,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
					Gap:            10,
					Width:          nsgocore.Pct(100),
				},
				Children: actionChildren,
			}

			heroAnimated := &nsgocore.AnimatedStyle{
				Opacity: heroAnim,
				TranslateY: nsgocore.Interpolate(heroAnim, nsgocore.Interpolation{
					Input:  []float64{0, 1},
					Output: []float64{20, 0},
				}),
			}

			stage := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				switch stepSig.Get() {
				case setupStepCreate:
					return nsgocore.View{
						TestID: "setup-step-create",
						Style: nsgocore.Style{
							Width:      nsgocore.Pt(440),
							MaxWidth:   nsgocore.Pct(100),
							Gap:        16,
							AlignItems: nsgocore.AlignStretch,
							ZIndex:     2,
							Animated: &nsgocore.AnimatedStyle{
								Opacity: createAnim,
								TranslateY: nsgocore.Interpolate(createAnim, nsgocore.Interpolation{
									Input:  []float64{0, 1},
									Output: []float64{16, 0},
								}),
							},
						},
						Children: []nsgocore.Node{
							nsgocore.View{
								TestID: "setup-back-btn",
								Style: nsgocore.Style{
									Direction:    nsgocore.Row,
									AlignItems:   nsgocore.AlignCenter,
									AlignSelf:    nsgocore.AlignStart,
									Gap:          6,
									Padding:      nsgocore.Symmetric(4, 10),
									Margin:       nsgocore.Edges{Left: -10},
									CornerRadius: 999,
									Cursor:       nsgocore.CursorPointer,
								},
								StyleFunc: func() nsgocore.Style {
									hoverBG := nsgocore.RGBA(0x161618, 0.08)
									if isDark() {
										hoverBG = nsgocore.RGBA(0xFFFFFF, 0.12)
									}
									return nsgocore.Style{Hover: &nsgocore.Style{Background: hoverBG}}
								},
								OnPress: func(nsgocore.PressEvent) { goStep(setupStepStart) },
								Children: []nsgocore.Node{
									icons.Node(icons.ChevronLeft, 15, func() nsgocore.Color { return flutedMutedInkColor(isDark()) }),
									nsgocore.Text{
										Content: tr.T("setup.back"),
										Style:   nsgocore.Style{FontSize: 13, FontWeight: ui.Medium},
										StyleFunc: func() nsgocore.Style {
											return nsgocore.Style{Color: flutedMutedInkColor(isDark())}
										},
									},
								},
							},
							nsgocore.Text{
								Content: tr.T("setup.create.title"),
								Style:   nsgocore.Style{FontSize: 32, FontWeight: ui.Bold, LetterSpacing: -0.5},
								StyleFunc: func() nsgocore.Style {
									return nsgocore.Style{Color: flutedInkColor(isDark())}
								},
							},
							nsgocore.View{
								Style: nsgocore.Style{Gap: 14, Margin: nsgocore.Edges{Top: 4}},
								Children: []nsgocore.Node{
									nsgocore.View{
										Style: nsgocore.Style{Gap: 6},
										Children: []nsgocore.Node{
											nsgocore.Text{
												Content: tr.T("setup.create.nameLabel"),
												Style:   nsgocore.Style{FontSize: 12, FontWeight: ui.Medium},
												StyleFunc: func() nsgocore.Style {
													return nsgocore.Style{Color: flutedMutedInkColor(isDark())}
												},
											},
											appui.Input(appui.InputSpec{
												TestID:      "setup-create-name-input",
												Placeholder: tr.T("setup.create.namePlaceholder"),
												Value:       ws.newLibName.Get,
												OnChange: func(v string) {
													errSig.Set("")
													ws.newLibName.Set(v)
												},
												Style: nsgocore.Style{Height: nsgocore.Pt(40), FontSize: 14, CornerRadius: 12},
											}),
										},
									},
									nsgocore.Show{
										When: func() bool { return errSig.Get() != "" },
										Then: func(*nsgocore.Scope) nsgocore.Node {
											return nsgocore.Text{
												TestID:      "setup-error-text",
												ContentFunc: errSig.Get,
												Style:       nsgocore.Style{FontSize: 12.5, FontWeight: ui.Medium, Color: nsgocore.RGB(0xFF7B72)},
											}
										},
									},
									nsgocore.View{
										Style: nsgocore.Style{Margin: nsgocore.Edges{Top: 4}, AlignSelf: nsgocore.AlignStart},
										Children: []nsgocore.Node{
											setupMagneticButton("setup-create-submit-btn", tr.T("setup.create.submit"), icons.Plus, icons.ArrowRight, true, false, isDark, submitCreate),
										},
									},
								},
							},
						},
					}

				case setupStepOpening:
					return nsgocore.View{
						TestID: "setup-step-opening",
						Style: nsgocore.Style{
							AlignItems: nsgocore.AlignCenter,
							Gap:        10,
							Width:      nsgocore.Pt(420),
							MaxWidth:   nsgocore.Pct(100),
							ZIndex:     2,
						},
						Children: []nsgocore.Node{
							nsgocore.Text{
								Content: tr.T("setup.create.creating"),
								Style:   nsgocore.Style{FontSize: 28, FontWeight: ui.Bold, LetterSpacing: -0.4},
								StyleFunc: func() nsgocore.Style {
									return nsgocore.Style{Color: flutedInkColor(isDark())}
								},
							},
						},
					}

				default:
					topPad := nsgocore.Points(168)
					if mobile {
						topPad = 152
					}
					children := []nsgocore.Node{
						nsgocore.Text{
							Content: "Bowerbird",
							Style: nsgocore.Style{
								FontSize:      42,
								FontWeight:    ui.Bold,
								LineHeight:    48,
								LetterSpacing: -1.0,
								TextAlign:     nsgocore.TextAlignCenter,
								MaxWidth:      nsgocore.Pt(480),
							},
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{Color: flutedInkColor(isDark())}
							},
						},
						nsgocore.Text{
							Content: tr.T("setup.subtitle"),
							Style: nsgocore.Style{
								FontSize:   13.5,
								FontWeight: ui.Regular,
								LineHeight: 21,
								TextAlign:  nsgocore.TextAlignCenter,
								MaxWidth:   nsgocore.Pt(430),
							},
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{Color: flutedMutedInkColor(isDark())}
							},
						},
						nsgocore.View{
							Style:    nsgocore.Style{Margin: nsgocore.Edges{Top: 12}, Width: nsgocore.Pct(100), AlignItems: nsgocore.AlignCenter},
							Children: []nsgocore.Node{actionsNode},
						},
					}
					if len(recentNodes) > 0 {
						children = append(children,
							nsgocore.View{
								Style: nsgocore.Style{
									Direction:      nsgocore.Row,
									Wrap:           nsgocore.Wrap,
									JustifyContent: nsgocore.JustifyCenter,
									Gap:            6,
									Margin:         nsgocore.Edges{Top: 10},
									MaxWidth:       nsgocore.Pt(460),
								},
								Children: recentNodes,
							},
						)
					}
					return nsgocore.View{
						TestID: "setup-step-start",
						Style: nsgocore.Style{
							AlignItems: nsgocore.AlignCenter,
							Gap:        12,
							MaxWidth:   nsgocore.Pt(520),
							Width:      nsgocore.Pct(100),
							Padding:    nsgocore.Edges{Top: topPad},
							ZIndex:     2,
							Animated:   heroAnimated,
						},
						Children: children,
					}
				}
			})

			bottomBar := nsgocore.View{
				Style: nsgocore.Style{Height: nsgocore.Pt(8), Width: nsgocore.Pct(100), ZIndex: 2},
			}

			return nsgocore.View{
				TestID: "setup-view",
				Style: nsgocore.Style{
					FlexGrow: 1,
					Overflow: nsgocore.Hidden,
				},
				StyleFunc: func() nsgocore.Style {
					if isDark() {
						return nsgocore.Style{Background: nsgocore.RGB(0x0C0C0E)}
					}
					return nsgocore.Style{Background: nsgocore.RGB(0xF8F8F6)}
				},
				OnLayout: func(b nsgocore.Bounds) {
					if b.Size.Width > 0 && b.Size.Height > 0 {
						sizeW.Set(float32(b.Size.Width))
						sizeH.Set(float32(b.Size.Height))
					}
				},
				Children: []nsgocore.Node{
					archLayer,
					nsgocore.View{
						Style: nsgocore.Style{
							FlexGrow:       1,
							JustifyContent: nsgocore.JustifySpaceBetween,
							AlignItems:     nsgocore.AlignCenter,
							Padding:        nsgocore.Edges{Top: 30, Right: 28, Bottom: 22, Left: 28},
							Gap:            12,
							ZIndex:         2,
						},
						Children: []nsgocore.Node{topBar, stage, bottomBar},
					},
				},
			}
		})
	}
}
