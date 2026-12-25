package nsapp

import (
	"fmt"
	"strconv"
	"strings"

	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type welcomePalette struct {
	dark           bool
	bg             nsgocore.Color
	fg1            nsgocore.Color
	fg2            nsgocore.Color
	fg3            nsgocore.Color
	btnPrimaryBg   nsgocore.Color
	btnPrimaryFg   nsgocore.Color
	btnSecondaryBg nsgocore.Color
	btnSecondaryFg nsgocore.Color
	surf1          nsgocore.Color
	bSubtle        nsgocore.Color
	bStrong        nsgocore.Color
	cardMint       nsgocore.Color
	cardLavender   nsgocore.Color
	cardSand       nsgocore.Color
	cardInk        nsgocore.Color
	cardMutedInk   nsgocore.Color
	cardSubtleBg   nsgocore.Color
	cardDivider    nsgocore.Color
	chipNeutralBg  nsgocore.Color
	chipNeutralFg  nsgocore.Color
	chipPink       nsgocore.Color
	chipLavender   nsgocore.Color
	chipLime       nsgocore.Color
	chipCoral      nsgocore.Color
	chipBlue       nsgocore.Color
	liveGreen      nsgocore.Color
	liveGreenHalo  nsgocore.Color
	checkGreen     nsgocore.Color
	badgeDark      nsgocore.Color
	statLavBg      nsgocore.Color
	statMintBg     nsgocore.Color
	statSandBg     nsgocore.Color
	otpEmptyBg     nsgocore.Color
	heroStart      nsgocore.Color
	heroMid        nsgocore.Color
	heroEnd        nsgocore.Color
	white          nsgocore.Color
}

func resolveWelcomePalette(colors ui.Colors) welcomePalette {
	bg := colors.Background()
	r, g, b, _ := bg.Components()
	dark := (0.2126*r + 0.7152*g + 0.0722*b) < 0.5

	p := welcomePalette{
		dark:          dark,
		cardMint:      nsgocore.RGB(0xB8F3B0),
		cardLavender:  nsgocore.RGB(0xD6CEF6),
		cardSand:      nsgocore.RGB(0xEBDBC4),
		cardInk:       nsgocore.RGB(0x111111),
		cardMutedInk:  nsgocore.RGBA(0x111111, 0.66),
		cardSubtleBg:  nsgocore.RGBA(0x111111, 0.09),
		cardDivider:   nsgocore.RGBA(0x111111, 0.14),
		chipPink:      nsgocore.RGB(0xE342A6),
		chipLavender:  nsgocore.RGB(0x9B69F5),
		chipLime:      nsgocore.RGB(0xB8F547),
		chipCoral:     nsgocore.RGB(0xEB582B),
		chipBlue:      nsgocore.RGB(0x3D6DF2),
		liveGreen:     nsgocore.RGB(0x22C55E),
		liveGreenHalo: nsgocore.RGBA(0x22C55E, 0.18),
		checkGreen:    nsgocore.RGB(0x16A34A),
		badgeDark:     nsgocore.RGB(0x18181B),
		statLavBg:     nsgocore.RGB(0xDCD4FA),
		statMintBg:    nsgocore.RGB(0xC4F5C2),
		statSandBg:    nsgocore.RGB(0xF0DFC8),
		otpEmptyBg:    nsgocore.RGBA(0xFFFFFF, 0.58),
		heroStart:     nsgocore.RGB(0x273A4A),
		heroMid:       nsgocore.RGB(0x587B8C),
		heroEnd:       nsgocore.RGB(0xD8C9B4),
		white:         nsgocore.RGB(0xFFFFFF),
	}

	if dark {
		p.bg = nsgocore.RGB(0x0A0A0A)
		p.fg1 = nsgocore.RGB(0xF4F4F5)
		p.fg2 = nsgocore.RGB(0xC2C2C2)
		p.fg3 = nsgocore.RGB(0x97979F)
		p.btnPrimaryBg = nsgocore.RGB(0xFFFFFF)
		p.btnPrimaryFg = nsgocore.RGB(0x111111)
		p.btnSecondaryBg = nsgocore.RGB(0x1C1C1F)
		p.btnSecondaryFg = nsgocore.RGB(0xF4F4F5)
		p.surf1 = nsgocore.RGBA(0xFFFFFF, 0.04)
		p.bSubtle = nsgocore.RGBA(0xFFFFFF, 0.10)
		p.bStrong = nsgocore.RGBA(0xFFFFFF, 0.16)
		p.chipNeutralBg = nsgocore.RGB(0x1C1C1F)
		p.chipNeutralFg = nsgocore.RGB(0xF4F4F5)
	} else {
		p.bg = nsgocore.RGB(0xFFFFFF)
		p.fg1 = nsgocore.RGB(0x1B1B1B)
		p.fg2 = nsgocore.RGB(0x393939)
		p.fg3 = nsgocore.RGB(0x5F5F5F)
		p.btnPrimaryBg = nsgocore.RGB(0x111111)
		p.btnPrimaryFg = nsgocore.RGB(0xFFFFFF)
		p.btnSecondaryBg = nsgocore.RGB(0xF2F3F5)
		p.btnSecondaryFg = nsgocore.RGB(0x1B1B1B)
		p.surf1 = nsgocore.RGBA(0x000000, 0.032)
		p.bSubtle = nsgocore.RGBA(0x000000, 0.106)
		p.bStrong = nsgocore.RGBA(0x000000, 0.153)
		p.chipNeutralBg = nsgocore.RGB(0xF1F2F4)
		p.chipNeutralFg = nsgocore.RGB(0x1B1B1D)
	}
	return p
}

func WelcomeView(host *Host, ws *Workspace) func(cx *nsgocore.Scope) nsgocore.Node {
	return func(cx *nsgocore.Scope) nsgocore.Node {
		bindHostTheme(cx, host)
		ctrl := newWelcomeController(cx, host, ws)
		back := appui.BindBack(cx, appui.BackHandlerSpec{
			Takes:  ctrl.canPopMode,
			OnBack: ctrl.popMode,
		})

		return langDynamic(host, func(cx *nsgocore.Scope, _ *i18n.Bundle) nsgocore.Node {
			colors := ui.ColorsOf(cx)
			p := resolveWelcomePalette(colors)

			return nsgocore.View{
				TestID: "welcome-view",
				Style:  ui.FillRest,
				StyleFunc: func() nsgocore.Style {
					safe := nsgocore.Insets(cx)
					return nsgocore.Style{
						Background: p.bg,
						Padding: nsgocore.Edges{
							Top:    safe.Top,
							Bottom: safe.Bottom,
							Left:   safe.Left,
							Right:  safe.Right,
						},
					}.Merge(back.PageStyle(cx))
				},
				Children: []nsgocore.Node{
					nsgocore.Show{
						When: func() bool { return ctrl.modeSig.Get() == welcomeModeLaunch },
						Then: func(cx *nsgocore.Scope) nsgocore.Node {
							return renderWelcomeLaunch(cx, p, ctrl)
						},
					},
					nsgocore.Show{
						When: func() bool { return ctrl.modeSig.Get() == welcomeModeConnect },
						Then: func(cx *nsgocore.Scope) nsgocore.Node {
							return renderWelcomeConnect(cx, p, ctrl)
						},
					},
					nsgocore.Show{
						When: func() bool { return ctrl.modeSig.Get() == welcomeModeSource },
						Then: func(cx *nsgocore.Scope) nsgocore.Node {
							return renderWelcomeSource(cx, p, ctrl)
						},
					},
					nsgocore.Show{
						When: func() bool { return ctrl.modeSig.Get() == welcomeModeDetail },
						Then: func(cx *nsgocore.Scope) nsgocore.Node {
							return renderWelcomeDetail(cx, p, ctrl)
						},
					},
					nsgocore.Show{
						When: func() bool { return ctrl.modeSig.Get() == welcomeModeManual },
						Then: func(cx *nsgocore.Scope) nsgocore.Node {
							return renderWelcomeManual(cx, p, ctrl)
						},
					},
				},
			}
		})
	}
}

func welcomeIcon(svg *nsgocore.SVG, size nsgocore.Points, color nsgocore.Color) nsgocore.Node {
	return nsgocore.Icon{
		SVG: svg,
		Style: nsgocore.Style{
			Width:  nsgocore.Pt(size),
			Height: nsgocore.Pt(size),
			Color:  color,
		},
	}
}

func welcomeLiveDot(p welcomePalette) nsgocore.Node {
	return nsgocore.View{
		Style: nsgocore.Style{
			Width:        nsgocore.Pt(7),
			Height:       nsgocore.Pt(7),
			CornerRadius: 999,
			Background:   p.liveGreen,
			Shadows:      []nsgocore.BoxShadow{nsgocore.Ring(3, p.liveGreenHalo)},
			FlexShrink:   nsgocore.NoShrink,
		},
	}
}

func welcomeCircleBtn(testID string, svg *nsgocore.SVG, label string, p welcomePalette, onPress func()) nsgocore.Node {
	return nsgocore.View{
		TestID: testID,
		Label:  label,
		Role:   nsgocore.RoleButton,
		Style: nsgocore.Style{
			Width:          nsgocore.Pt(38),
			Height:         nsgocore.Pt(38),
			CornerRadius:   999,
			Background:     p.btnSecondaryBg,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			FlexShrink:     nsgocore.NoShrink,
			Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.72)},
		},
		OnPress: func(nsgocore.PressEvent) {
			if onPress != nil {
				onPress()
			}
		},
		Children: []nsgocore.Node{
			welcomeIcon(svg, 17, p.btnSecondaryFg),
		},
	}
}

func welcomeBrandPill(p welcomePalette, text string) nsgocore.Node {
	return nsgocore.View{
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Gap:          7,
			Height:       nsgocore.Pt(34),
			Padding:      nsgocore.Symmetric(0, 12),
			CornerRadius: 999,
			Background:   p.btnSecondaryBg,
			FlexShrink:   nsgocore.NoShrink,
		},
		Children: []nsgocore.Node{
			welcomeLiveDot(p),
			nsgocore.Text{
				Content: text,
				Style: nsgocore.Style{
					FontSize:   13,
					FontWeight: ui.Semibold,
					Color:      p.fg1,
				},
			},
		},
	}
}

func welcomeMiniTag(text string, bg, fg nsgocore.Color, rotate float32, height nsgocore.Points) nsgocore.Node {
	return nsgocore.View{
		Style: nsgocore.Style{
			Height:         nsgocore.Pt(height),
			Padding:        nsgocore.Symmetric(0, 12),
			CornerRadius:   999,
			Background:     bg,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			Transform:      nsgocore.Transform{Rotate: rotate},
			FlexShrink:     nsgocore.NoShrink,
		},
		Children: []nsgocore.Node{
			nsgocore.Text{
				Content: text,
				Style: nsgocore.Style{
					FontSize:   12,
					FontWeight: ui.Semibold,
					Color:      fg,
				},
			},
		},
	}
}

func welcomePrimaryArrowCTA(testID, text string, svg *nsgocore.SVG, height, badgeSize nsgocore.Points, p welcomePalette, disabled func() bool, onPress func()) nsgocore.Node {
	return nsgocore.View{
		TestID: testID,
		Label:  text,
		Role:   nsgocore.RoleButton,
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyEnd,
			Height:         nsgocore.Pt(height),
			Padding:        nsgocore.All(6),
			CornerRadius:   999,
			Background:     p.btnPrimaryBg,
			Width:          nsgocore.Pct(100),
			FlexShrink:     nsgocore.NoShrink,
			Position:       nsgocore.Relative,
			Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.84)},
		},
		StyleFunc: func() nsgocore.Style {
			if disabled != nil && disabled() {
				return nsgocore.Style{Opacity: nsgocore.Alpha(0.55)}
			}
			return nsgocore.Style{Opacity: nsgocore.Alpha(1)}
		},
		OnPress: func(nsgocore.PressEvent) {
			if disabled != nil && disabled() {
				return
			}
			if onPress != nil {
				onPress()
			}
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				PointerEvents: nsgocore.PointerEventsNone,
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
						Content: text,
						Style: nsgocore.Style{
							FontSize:      15.5,
							FontWeight:    ui.Semibold,
							Color:         p.btnPrimaryFg,
							LetterSpacing: -0.2,
						},
					},
				},
			},
			nsgocore.View{
				Style: nsgocore.Style{
					Width:          nsgocore.Pt(badgeSize),
					Height:         nsgocore.Pt(badgeSize),
					CornerRadius:   999,
					Background:     p.bg,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
					FlexShrink:     nsgocore.NoShrink,
				},
				Children: []nsgocore.Node{
					welcomeIcon(svg, 20, p.fg1),
				},
			},
		},
	}
}

func welcomeStatusBanner(p welcomePalette, ctrl *welcomeController) nsgocore.Node {
	return nsgocore.Show{
		When: func() bool { return strings.TrimSpace(ctrl.state.statusMsgSig.Get()) != "" },
		Then: func(*nsgocore.Scope) nsgocore.Node {
			return nsgocore.View{
				TestID: "welcome-status-banner",
				Style: nsgocore.Style{
					Direction:    nsgocore.Row,
					AlignItems:   nsgocore.AlignCenter,
					Gap:          8,
					Padding:      nsgocore.Symmetric(8, 12),
					CornerRadius: 14,
					Background:   p.surf1,
					BorderWidth:  1,
					BorderColor:  p.bSubtle,
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{
							Width:        nsgocore.Pt(6),
							Height:       nsgocore.Pt(6),
							CornerRadius: 999,
							Background:   p.liveGreen,
							FlexShrink:   nsgocore.NoShrink,
						},
					},
					nsgocore.Text{
						ContentFunc: ctrl.state.statusMsgSig.Get,
						Style: nsgocore.Style{
							FontSize:   12,
							FontWeight: ui.Medium,
							Color:      p.fg2,
							FlexShrink: nsgocore.Shrink(1),
						},
					},
				},
			}
		},
	}
}

func welcomeSkipLink(testID, label string, p welcomePalette, disabled func() bool, onPress func()) nsgocore.Node {
	return nsgocore.View{
		TestID: testID,
		Label:  label,
		Role:   nsgocore.RoleButton,
		Style: nsgocore.Style{
			Height:         nsgocore.Pt(36),
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			Width:          nsgocore.Pct(100),
			Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.6)},
		},
		OnPress: func(nsgocore.PressEvent) {
			if disabled != nil && disabled() {
				return
			}
			if onPress != nil {
				onPress()
			}
		},
		Children: []nsgocore.Node{
			nsgocore.Text{
				Content: label,
				Style: nsgocore.Style{
					FontSize:   13.5,
					FontWeight: ui.Medium,
					Color:      p.fg3,
				},
			},
		},
	}
}

type launchChipSpec struct {
	key    string
	fb     string
	left   nsgocore.Points
	top    nsgocore.Points
	width  nsgocore.Points
	rotate float32
	bg     func(welcomePalette) nsgocore.Color
	fg     func(welcomePalette) nsgocore.Color
}

func renderWelcomeLaunch(_ *nsgocore.Scope, p welcomePalette, ctrl *welcomeController) nsgocore.Node {
	chips := []launchChipSpec{
		{key: "welcome.chipPngJpg", fb: "PNG & JPG", left: 16, top: 24, width: 196, bg: func(p welcomePalette) nsgocore.Color { return p.chipNeutralBg }, fg: func(p welcomePalette) nsgocore.Color { return p.chipNeutralFg }},
		{key: "welcome.chipSvg", fb: "SVG Vector", left: 214, top: 16, width: 158, rotate: 9, bg: func(p welcomePalette) nsgocore.Color { return p.chipPink }, fg: func(p welcomePalette) nsgocore.Color { return p.white }},
		{key: "welcome.chipWebp", fb: "WebP · AVIF", left: 12, top: 86, width: 184, rotate: -6, bg: func(p welcomePalette) nsgocore.Color { return p.chipLavender }, fg: func(p welcomePalette) nsgocore.Color { return p.white }},
		{key: "welcome.chipFonts", fb: "Fonts", left: 192, top: 84, width: 186, bg: func(p welcomePalette) nsgocore.Color { return p.chipNeutralBg }, fg: func(p welcomePalette) nsgocore.Color { return p.chipNeutralFg }},
		{key: "welcome.chipGif", fb: "GIF · Motion", left: 16, top: 150, width: 212, bg: func(p welcomePalette) nsgocore.Color { return p.chipNeutralBg }, fg: func(p welcomePalette) nsgocore.Color { return p.chipNeutralFg }},
		{key: "welcome.chipRaw", fb: "RAW Photos", left: 234, top: 150, width: 140, bg: func(p welcomePalette) nsgocore.Color { return p.chipNeutralBg }, fg: func(p welcomePalette) nsgocore.Color { return p.chipNeutralFg }},
		{key: "welcome.chipPdf", fb: "PDF & Docs", left: 14, top: 214, width: 194, bg: func(p welcomePalette) nsgocore.Color { return p.chipNeutralBg }, fg: func(p welcomePalette) nsgocore.Color { return p.chipNeutralFg }},
		{key: "welcome.chipFigma", fb: "Figma Files", left: 212, top: 214, width: 162, rotate: -4, bg: func(p welcomePalette) nsgocore.Color { return p.chipLime }, fg: func(p welcomePalette) nsgocore.Color { return nsgocore.RGB(0x121212) }},
		{key: "welcome.chipPalette", fb: "Palette", left: 12, top: 278, width: 204, rotate: 5, bg: func(p welcomePalette) nsgocore.Color { return p.chipCoral }, fg: func(p welcomePalette) nsgocore.Color { return p.white }},
		{key: "welcome.chipAudio", fb: "Audio", left: 216, top: 282, width: 160, bg: func(p welcomePalette) nsgocore.Color { return p.chipNeutralBg }, fg: func(p welcomePalette) nsgocore.Color { return p.chipNeutralFg }},
		{key: "welcome.chipVideo", fb: "Video", left: 18, top: 344, width: 210, bg: func(p welcomePalette) nsgocore.Color { return p.chipNeutralBg }, fg: func(p welcomePalette) nsgocore.Color { return p.chipNeutralFg }},
		{key: "welcome.chip3d", fb: "3D / OBJ", left: 228, top: 342, width: 146, rotate: -8, bg: func(p welcomePalette) nsgocore.Color { return p.chipBlue }, fg: func(p welcomePalette) nsgocore.Color { return p.white }},
		{key: "welcome.chipMarkdown", fb: "MD Notes", left: 16, top: 408, width: 138, bg: func(p welcomePalette) nsgocore.Color { return p.chipNeutralBg }, fg: func(p welcomePalette) nsgocore.Color { return p.chipNeutralFg }},
		{key: "welcome.chipAiSync", fb: "AI Tags · LAN Sync", left: 160, top: 408, width: 214, bg: func(p welcomePalette) nsgocore.Color { return p.chipNeutralBg }, fg: func(p welcomePalette) nsgocore.Color { return p.chipNeutralFg }},
	}

	chipNodes := make([]nsgocore.Node, 0, len(chips))
	for _, ch := range chips {
		chipNodes = append(chipNodes, nsgocore.View{
			Style: nsgocore.Style{
				Position:       nsgocore.Absolute,
				Left:           nsgocore.Pt(ch.left),
				Top:            nsgocore.Pt(ch.top),
				Width:          nsgocore.Pt(ch.width),
				Height:         nsgocore.Pt(60),
				CornerRadius:   999,
				Background:     ch.bg(p),
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				Transform:      nsgocore.Transform{Rotate: ch.rotate},
				Padding:        nsgocore.Symmetric(0, 14),
			},
			Children: []nsgocore.Node{
				nsgocore.Text{
					Content:  ctrl.t(ch.key, ch.fb),
					MaxLines: 1,
					Style: nsgocore.Style{
						FontSize:      16,
						FontWeight:    ui.Medium,
						Color:         ch.fg(p),
						LetterSpacing: -0.25,
					},
				},
			},
		})
	}

	return nsgocore.View{
		TestID: "welcome-launch-screen",
		Style: nsgocore.Style{
			Direction: nsgocore.Column,
			FlexGrow:  1,
			Overflow:  nsgocore.Hidden,
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Padding:    nsgocore.Edges{Top: 24, Right: 24, Bottom: 0, Left: 24},
					Gap:        10,
					FlexShrink: nsgocore.NoShrink,
				},
				Children: []nsgocore.Node{
					nsgocore.Text{
						Content: ctrl.t("welcome.launchTitle", "Collect all\nyour inspiration"),
						Style: nsgocore.Style{
							FontSize:           40,
							FontWeight:         ui.Medium,
							LineHeightMultiple: 1.08,
							LetterSpacing:      -1.2,
							Color:              p.fg1,
						},
					},
					nsgocore.Text{
						Content: ctrl.t("welcome.launchLead", "Images, vectors, fonts, palettes, videos and notes — local-first, ready to browse across devices."),
						Style: nsgocore.Style{
							FontSize:           14.5,
							LineHeightMultiple: 1.48,
							Color:              p.fg3,
							MaxWidth:           nsgocore.Pt(330),
						},
					},
				},
			},
			nsgocore.View{
				TestID: "welcome-launch-pills",
				Style: nsgocore.Style{
					FlexGrow:       1,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
					Overflow:       nsgocore.Hidden,
					Margin:         nsgocore.Edges{Top: 8, Bottom: 8},
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{
							Width:    nsgocore.Pt(390),
							Height:   nsgocore.Pt(484),
							Overflow: nsgocore.Hidden,
						},
						Children: chipNodes,
					},
				},
			},
			nsgocore.View{
				Style: nsgocore.Style{
					Padding:    nsgocore.Edges{Top: 0, Right: 22, Bottom: 18, Left: 22},
					FlexShrink: nsgocore.NoShrink,
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						TestID: "welcome-start-btn",
						Label:  ctrl.t("welcome.getStarted", "Get started"),
						Role:   nsgocore.RoleButton,
						Style: nsgocore.Style{
							Height:         nsgocore.Pt(58),
							CornerRadius:   999,
							Background:     p.btnPrimaryBg,
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifyCenter,
							Width:          nsgocore.Pct(100),
							Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.84)},
						},
						OnPress: func(nsgocore.PressEvent) {
							ctrl.enterConnect()
						},
						Children: []nsgocore.Node{
							nsgocore.Text{
								Content: ctrl.t("welcome.getStarted", "Get started"),
								Style: nsgocore.Style{
									FontSize:      16.5,
									FontWeight:    ui.Semibold,
									Color:         p.btnPrimaryFg,
									LetterSpacing: -0.2,
								},
							},
						},
					},
				},
			},
		},
	}
}

func renderWelcomeConnect(_ *nsgocore.Scope, p welcomePalette, ctrl *welcomeController) nsgocore.Node {
	return nsgocore.View{
		TestID: "welcome-connect-screen",
		Style: nsgocore.Style{
			Direction: nsgocore.Column,
			FlexGrow:  1,
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					Padding:        nsgocore.Edges{Top: 12, Right: 22, Bottom: 0, Left: 22},
					FlexShrink:     nsgocore.NoShrink,
				},
				Children: []nsgocore.Node{
					welcomeBrandPill(p, ctrl.t("welcome.brandPill", "Bowerbird · LAN")),
					nsgocore.View{
						Style: nsgocore.Style{
							Direction:  nsgocore.Row,
							AlignItems: nsgocore.AlignCenter,
							Gap:        8,
						},
						Children: []nsgocore.Node{
							welcomeCircleBtn("welcome-source-btn", icons.Layers(), ctrl.t("welcome.sourceTitle", "Choose source"), p, ctrl.openSourceChooser),
							welcomeCircleBtn("welcome-discover-btn", icons.RefreshCw(), ctrl.t("common.refresh", "Refresh"), p, ctrl.startDiscover),
						},
					},
				},
			},
			nsgocore.Scroll{
				Style: nsgocore.Style{FlexGrow: 1},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{
							Padding: nsgocore.Edges{Top: 18, Right: 22, Bottom: 12, Left: 22},
							Gap:     20,
						},
						Children: []nsgocore.Node{
							nsgocore.View{
								Style: nsgocore.Style{Gap: 10},
								Children: []nsgocore.Node{
									nsgocore.Text{
										Content: ctrl.t("welcome.connectTitle", "Connect to\nyour computer"),
										Style: nsgocore.Style{
											FontSize:           38,
											FontWeight:         ui.Bold,
											LineHeightMultiple: 1.08,
											LetterSpacing:      -1.1,
											Color:              p.fg1,
										},
									},
									nsgocore.Text{
										Content: ctrl.t("welcome.connectLead", "Pair with a desktop on your LAN to browse your library and send inspiration straight back."),
										Style: nsgocore.Style{
											FontSize:           14,
											LineHeightMultiple: 1.5,
											Color:              p.fg3,
											MaxWidth:           nsgocore.Pt(320),
										},
									},
									nsgocore.View{
										Style: nsgocore.Style{
											Direction:  nsgocore.Row,
											AlignItems: nsgocore.AlignCenter,
											Gap:        8,
											Margin:     nsgocore.Edges{Top: 2},
										},
										Children: []nsgocore.Node{
											welcomeMiniTag(ctrl.t("welcome.tagRealtime", "Live Sync"), p.cardMint, p.cardInk, -2, 28),
											welcomeMiniTag(ctrl.t("welcome.tagLocalDirect", "LAN Direct"), p.cardLavender, p.cardInk, 2, 28),
											welcomeMiniTag(ctrl.t("welcome.tagNoCloud", "No Cloud"), p.cardSand, p.cardInk, -1, 28),
										},
									},
								},
							},
							nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
								svcs := ctrl.validServices()
								searching := ctrl.discoveringSig.Get()
								headerLeft := ctrl.tf("welcome.discoveredCount", fmt.Sprintf("Found %d online device(s)", len(svcs)), map[string]any{"count": len(svcs)})
								if searching && len(svcs) == 0 {
									headerLeft = ctrl.t("welcome.discoveredSearching", "Searching for computers on this network...")
								}

								items := make([]nsgocore.Node, 0, len(svcs)+1)
								items = append(items, nsgocore.View{
									Style: nsgocore.Style{
										Direction:      nsgocore.Row,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifySpaceBetween,
										Padding:        nsgocore.Symmetric(0, 4),
									},
									Children: []nsgocore.Node{
										nsgocore.Text{
											Content: headerLeft,
											Style: nsgocore.Style{
												FontSize:   12.5,
												FontWeight: ui.Semibold,
												Color:      p.fg3,
											},
										},
										nsgocore.Show{
											When: func() bool { return len(svcs) > 0 },
											Then: func(*nsgocore.Scope) nsgocore.Node {
												return nsgocore.Text{
													Content: ctrl.t("welcome.tapToPair", "Tap to pair"),
													Style: nsgocore.Style{
														FontSize:   12.5,
														FontWeight: ui.Semibold,
														Color:      p.fg3,
													},
												}
											},
										},
									},
								})

								if len(svcs) == 0 {
									emptyText := ctrl.t("welcome.discoveredEmpty", "No computers found yet. Make sure Bowerbird is running on the same network.")
									if searching {
										emptyText = ctrl.t("welcome.discoveredSearching", "Searching for computers on this network...")
									}
									items = append(items, nsgocore.View{
										TestID: "welcome-empty-devices",
										Style: nsgocore.Style{
											Direction:    nsgocore.Row,
											AlignItems:   nsgocore.AlignCenter,
											Gap:          12,
											Padding:      nsgocore.All(16),
											CornerRadius: 24,
											Background:   p.surf1,
											BorderWidth:  1,
											BorderColor:  p.bSubtle,
										},
										Children: []nsgocore.Node{
											nsgocore.View{
												Style: nsgocore.Style{
													Width:          nsgocore.Pt(42),
													Height:         nsgocore.Pt(42),
													CornerRadius:   14,
													Background:     p.btnSecondaryBg,
													AlignItems:     nsgocore.AlignCenter,
													JustifyContent: nsgocore.JustifyCenter,
													FlexShrink:     nsgocore.NoShrink,
												},
												Children: []nsgocore.Node{
													welcomeIcon(icons.Wifi(), 19, p.fg3),
												},
											},
											nsgocore.Text{
												Content: emptyText,
												Style: nsgocore.Style{
													FontSize:           12.5,
													LineHeightMultiple: 1.45,
													Color:              p.fg3,
													FlexShrink:         nsgocore.Shrink(1),
												},
											},
										},
									})
								} else {
									for i, svc := range svcs {
										item := svc
										bg := p.cardMint
										if i%2 == 1 {
											bg = p.cardLavender
										}
										sub := fmt.Sprintf("%s · %d", item.Hosts[0], item.Port)
										if item.Platform != "" {
											sub = fmt.Sprintf("%s · %s", item.Hosts[0], item.Platform)
										}
										items = append(items, nsgocore.View{
											TestID: fmt.Sprintf("welcome-service-%d", i),
											Role:   nsgocore.RoleButton,
											Style: nsgocore.Style{
												Direction:    nsgocore.Row,
												AlignItems:   nsgocore.AlignCenter,
												Gap:          12,
												Padding:      nsgocore.All(16),
												CornerRadius: 26,
												Background:   bg,
												Pressed:      &nsgocore.Style{Opacity: nsgocore.Alpha(0.88)},
											},
											OnPress: func(nsgocore.PressEvent) {
												ctrl.openDetail(item)
											},
											Children: []nsgocore.Node{
												nsgocore.View{
													Style: nsgocore.Style{
														Width:          nsgocore.Pt(44),
														Height:         nsgocore.Pt(44),
														CornerRadius:   15,
														Background:     nsgocore.RGB(0x141416),
														AlignItems:     nsgocore.AlignCenter,
														JustifyContent: nsgocore.JustifyCenter,
														FlexShrink:     nsgocore.NoShrink,
													},
													Children: []nsgocore.Node{
														welcomeIcon(icons.Monitor(), 21, p.white),
													},
												},
												nsgocore.View{
													Style: nsgocore.Style{
														FlexGrow:   1,
														FlexShrink: nsgocore.Shrink(1),
														Gap:        3,
													},
													Children: []nsgocore.Node{
														nsgocore.Text{
															Content:  item.Name,
															MaxLines: 1,
															Style: nsgocore.Style{
																FontSize:      16,
																FontWeight:    ui.Bold,
																LetterSpacing: -0.3,
																Color:         p.cardInk,
															},
														},
														nsgocore.Text{
															Content:  sub,
															MaxLines: 1,
															Style: nsgocore.Style{
																FontSize:   11.5,
																FontFamily: ui.Mono,
																Color:      p.cardMutedInk,
															},
														},
													},
												},
												nsgocore.View{
													TestID: fmt.Sprintf("welcome-use-%d", i),
													Role:   nsgocore.RoleButton,
													Style: nsgocore.Style{
														Height:         nsgocore.Pt(36),
														Padding:        nsgocore.Symmetric(0, 16),
														CornerRadius:   999,
														Background:     p.cardInk,
														AlignItems:     nsgocore.AlignCenter,
														JustifyContent: nsgocore.JustifyCenter,
														FlexShrink:     nsgocore.NoShrink,
													},
													OnPress: func(nsgocore.PressEvent) {
														ctrl.openDetail(item)
													},
													Children: []nsgocore.Node{
														nsgocore.Text{
															Content: ctrl.t("welcome.pair", "Pair"),
															Style: nsgocore.Style{
																FontSize:   13,
																FontWeight: ui.Semibold,
																Color:      p.white,
															},
														},
													},
												},
											},
										})
									}
								}

								return nsgocore.View{
									TestID:   "welcome-service-list",
									Style:    nsgocore.Style{Gap: 12},
									Children: items,
								}
							}),
						},
					},
				},
			},
			nsgocore.View{
				TestID: "welcome-actions",
				Style: nsgocore.Style{
					Padding:    nsgocore.Edges{Top: 8, Right: 22, Bottom: 14, Left: 22},
					Gap:        10,
					FlexShrink: nsgocore.NoShrink,
				},
				Children: []nsgocore.Node{
					welcomeStatusBanner(p, ctrl),
					welcomePrimaryArrowCTA(
						"welcome-scan-btn",
						ctrl.t("welcome.scanQr", "Scan QR to Pair"),
						icons.ScanQrCode(),
						58,
						46,
						p,
						ctrl.busy,
						ctrl.startScan,
					),
					nsgocore.View{
						TestID: "welcome-manual-btn",
						Label:  ctrl.t("welcome.manualEntry", "Enter IP & Pairing Code"),
						Role:   nsgocore.RoleButton,
						Style: nsgocore.Style{
							Direction:      nsgocore.Row,
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifyCenter,
							Gap:            8,
							Height:         nsgocore.Pt(48),
							CornerRadius:   999,
							Background:     p.btnSecondaryBg,
							Width:          nsgocore.Pct(100),
							Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.78)},
						},
						OnPress: func(nsgocore.PressEvent) {
							if ctrl.busy() {
								return
							}
							ctrl.openManualEmpty()
						},
						Children: []nsgocore.Node{
							welcomeIcon(icons.Keyboard(), 16, p.btnSecondaryFg),
							nsgocore.Text{
								Content: ctrl.t("welcome.manualEntry", "Enter IP & Pairing Code"),
								Style: nsgocore.Style{
									FontSize:   14,
									FontWeight: ui.Semibold,
									Color:      p.btnSecondaryFg,
								},
							},
						},
					},
					welcomeSkipLink(
						"welcome-skip-btn",
						ctrl.t("welcome.useLocal", "Use local library first"),
						p,
						ctrl.busy,
						ctrl.dismissToLocal,
					),
				},
			},
		},
	}
}

func drawScallopedCard(d *nsgocore.Drawing, size nsgocore.Size, fill nsgocore.Color, peek bool) {
	w := float32(size.Width)
	h := float32(size.Height)
	if w <= 0 || h <= 0 {
		return
	}
	sx := w / 312
	sy := h / 452
	d.Save()
	d.Scale(sx, sy)
	d.BeginPath()
	if peek {
		d.MoveTo(60, 14)
		d.CubicTo(120, 4, 192, 4, 252, 14)
		d.CubicTo(282, 19, 298, 42, 302, 76)
		d.CubicTo(310, 144, 310, 308, 302, 376)
		d.CubicTo(298, 410, 282, 433, 252, 438)
		d.CubicTo(192, 448, 120, 448, 60, 438)
		d.CubicTo(30, 433, 14, 410, 10, 376)
		d.CubicTo(2, 308, 2, 144, 10, 76)
		d.CubicTo(14, 42, 30, 19, 60, 14)
	} else {
		d.MoveTo(52, 4)
		d.CubicTo(118, 18, 194, 18, 260, 4)
		d.CubicTo(292, -2, 310, 18, 308, 52)
		d.CubicTo(292, 165, 292, 287, 308, 400)
		d.CubicTo(310, 434, 292, 454, 260, 448)
		d.CubicTo(194, 434, 118, 434, 52, 448)
		d.CubicTo(20, 454, 2, 434, 4, 400)
		d.CubicTo(20, 287, 20, 165, 4, 52)
		d.CubicTo(2, 18, 20, -2, 52, 4)
	}
	d.ClosePath()
	d.SetFillColor(fill)
	d.Fill()
	d.Restore()
}

func sourceCardColor(p welcomePalette, item welcomeSourceItem, idx int) nsgocore.Color {
	if item.isLocal {
		return p.cardSand
	}
	switch idx % 3 {
	case 0:
		return p.cardMint
	case 1:
		return p.cardLavender
	default:
		return p.cardSand
	}
}

func renderWelcomeSource(_ *nsgocore.Scope, p welcomePalette, ctrl *welcomeController) nsgocore.Node {
	var panStartX float64
	panActive := false

	return nsgocore.View{
		TestID: "welcome-source-screen",
		Style: nsgocore.Style{
			Direction: nsgocore.Column,
			FlexGrow:  1,
			Overflow:  nsgocore.Hidden,
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					Padding:        nsgocore.Edges{Top: 12, Right: 22, Bottom: 0, Left: 22},
					FlexShrink:     nsgocore.NoShrink,
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{
							Direction:  nsgocore.Row,
							AlignItems: nsgocore.AlignCenter,
							Gap:        8,
						},
						OnPress: func(nsgocore.PressEvent) {
							ctrl.popMode()
						},
						Children: []nsgocore.Node{
							welcomeLiveDot(p),
							nsgocore.Text{
								Content: ctrl.t("welcome.brandPill", "Bowerbird · LAN"),
								Style: nsgocore.Style{
									FontSize:   14,
									FontWeight: ui.Medium,
									Color:      p.fg2,
								},
							},
						},
					},
					nsgocore.View{
						Style: nsgocore.Style{
							Direction:  nsgocore.Row,
							AlignItems: nsgocore.AlignCenter,
							Gap:        8,
						},
						Children: []nsgocore.Node{
							welcomeCircleBtn("welcome-source-refresh-btn", icons.RefreshCw(), ctrl.t("common.refresh", "Refresh"), p, ctrl.startDiscover),
							welcomeCircleBtn("welcome-source-manual-btn", icons.Plus(), ctrl.t("welcome.manualTitle", "Manual Connect"), p, ctrl.openManualEmpty),
						},
					},
				},
			},
			nsgocore.Text{
				Content: ctrl.t("welcome.sourceTitle", "Choose a computer\nor local library"),
				Style: nsgocore.Style{
					Padding:            nsgocore.Edges{Top: 16, Right: 22, Bottom: 0, Left: 22},
					FontSize:           32,
					FontWeight:         ui.Bold,
					LineHeightMultiple: 1.15,
					LetterSpacing:      -0.95,
					Color:              p.fg1,
					FlexShrink:         nsgocore.NoShrink,
				},
			},
			nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
				items := ctrl.sourceItems()
				idx := ctrl.sourceIdxSig.Get()
				if idx >= len(items) {
					idx = len(items) - 1
				}
				if idx < 0 {
					idx = 0
				}
				active := items[idx]
				activeFill := sourceCardColor(p, active, idx)

				var leftPeek, rightPeek nsgocore.Node
				if idx > 0 {
					prevIdx := idx - 1
					fill := sourceCardColor(p, items[prevIdx], prevIdx)
					leftPeek = nsgocore.View{
						TestID: "welcome-source-peek-prev",
						Style: nsgocore.Style{
							Position: nsgocore.Absolute,
							Left:     nsgocore.Pt(-244),
							Width:    nsgocore.Pt(268),
							Height:   nsgocore.Pt(436),
							Opacity:  nsgocore.Alpha(0.94),
						},
						OnPress: func(nsgocore.PressEvent) {
							ctrl.selectSourceAt(prevIdx)
						},
						Children: []nsgocore.Node{
							nsgocore.Canvas{
								Style: nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pct(100)},
								Draw: func(d *nsgocore.Drawing, size nsgocore.Size) {
									drawScallopedCard(d, size, fill, true)
								},
							},
						},
					}
				}
				if idx < len(items)-1 {
					nextIdx := idx + 1
					fill := sourceCardColor(p, items[nextIdx], nextIdx)
					rightPeek = nsgocore.View{
						TestID: "welcome-source-peek-next",
						Style: nsgocore.Style{
							Position: nsgocore.Absolute,
							Right:    nsgocore.Pt(-244),
							Width:    nsgocore.Pt(268),
							Height:   nsgocore.Pt(436),
							Opacity:  nsgocore.Alpha(0.94),
						},
						OnPress: func(nsgocore.PressEvent) {
							ctrl.selectSourceAt(nextIdx)
						},
						Children: []nsgocore.Node{
							nsgocore.Canvas{
								Style: nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pct(100)},
								Draw: func(d *nsgocore.Drawing, size nsgocore.Size) {
									drawScallopedCard(d, size, fill, true)
								},
							},
						},
					}
				}

				badgeLabel := ctrl.t("welcome.sourceJustFound", "Just discovered")
				cornerIcon := icons.Wifi()
				mainIcon := icons.Monitor()
				title := active.service.Name
				sub := ""
				meta := ""
				desc := ctrl.t("welcome.sourceComputerDesc", "Browse the Bowerbird library on your computer with tags, ratings and folders kept in sync.")
				cta := ctrl.t("welcome.sourceConnectBtn", "Connect computer")
				if active.isLocal {
					badgeLabel = ctrl.t("welcome.sourceLocalBadge", "Local storage")
					cornerIcon = icons.Layers()
					mainIcon = icons.Layers()
					title = ctrl.t("welcome.sourceLocalTitle", "Local Library")
					sub = ctrl.t("welcome.sourceLocalSub", "On this device · Offline ready")
					meta = ctrl.t("welcome.sourceLocalMeta", "Stored locally · Full privacy")
					desc = ctrl.t("welcome.sourceLocalDesc", "Create or open a library directly on this device. You can pair with a computer anytime.")
					cta = ctrl.t("welcome.sourceUseLocalBtn", "Use local library")
				} else {
					portStr := defaultPeerPort
					if active.service.Port > 0 {
						portStr = strconv.Itoa(active.service.Port)
					}
					if len(active.service.Hosts) > 0 {
						sub = fmt.Sprintf("%s · %s", active.service.Hosts[0], portStr)
					}
					stateLabel := ctrl.t("welcome.sourceReady", "Ready")
					if active.service.PairingRequired {
						stateLabel = ctrl.t("welcome.sourcePairRequired", "Code required")
					}
					meta = ctrl.tf("welcome.sourceComputerMeta", fmt.Sprintf("Port %s · %s", portStr, stateLabel), map[string]any{
						"port":  portStr,
						"state": stateLabel,
					})
				}

				dotNodes := make([]nsgocore.Node, 0, len(items))
				for i := range items {
					dotIdx := i
					w := nsgocore.Points(6)
					bg := p.bStrong
					if i == idx {
						w = 18
						bg = p.fg1
					}
					dotNodes = append(dotNodes, nsgocore.View{
						TestID: fmt.Sprintf("welcome-source-dot-%d", i),
						Style: nsgocore.Style{
							Width:        nsgocore.Pt(w),
							Height:       nsgocore.Pt(6),
							CornerRadius: 999,
							Background:   bg,
						},
						OnPress: func(nsgocore.PressEvent) {
							ctrl.selectSourceAt(dotIdx)
						},
					})
				}

				dockIcon := icons.Monitor()
				dockLabel := ctrl.t("welcome.sourceDockComputer", "Computer")
				if active.isLocal {
					dockIcon = icons.Layers()
					dockLabel = ctrl.t("welcome.sourceDockLocal", "Local")
				}

				carouselChildren := make([]nsgocore.Node, 0, 3)
				if leftPeek != nil {
					carouselChildren = append(carouselChildren, leftPeek)
				}
				carouselChildren = append(carouselChildren, nsgocore.View{
					TestID: "welcome-source-active-card",
					Style: nsgocore.Style{
						Width:    nsgocore.Pt(312),
						Height:   nsgocore.Pt(452),
						Position: nsgocore.Relative,
					},
					Children: []nsgocore.Node{
						nsgocore.Canvas{
							Style: nsgocore.Style{
								Position: nsgocore.Absolute,
								Top:      nsgocore.Pt(0),
								Right:    nsgocore.Pt(0),
								Bottom:   nsgocore.Pt(0),
								Left:     nsgocore.Pt(0),
							},
							Draw: func(d *nsgocore.Drawing, size nsgocore.Size) {
								drawScallopedCard(d, size, activeFill, false)
							},
						},
						nsgocore.View{
							Style: nsgocore.Style{
								Width:      nsgocore.Pct(100),
								Height:     nsgocore.Pct(100),
								Padding:    nsgocore.Edges{Top: 34, Right: 36, Bottom: 34, Left: 36},
								AlignItems: nsgocore.AlignCenter,
							},
							Children: []nsgocore.Node{
								nsgocore.View{
									Style: nsgocore.Style{
										Direction:      nsgocore.Row,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifySpaceBetween,
										Width:          nsgocore.Pct(100),
									},
									Children: []nsgocore.Node{
										nsgocore.View{
											Style: nsgocore.Style{
												Direction:  nsgocore.Row,
												AlignItems: nsgocore.AlignCenter,
												Gap:        6,
											},
											Children: []nsgocore.Node{
												nsgocore.View{
													Style: nsgocore.Style{
														Width:        nsgocore.Pt(7),
														Height:       nsgocore.Pt(7),
														CornerRadius: 999,
														Background:   p.checkGreen,
													},
												},
												nsgocore.Text{
													Content: badgeLabel,
													Style: nsgocore.Style{
														FontSize:   13,
														FontWeight: ui.Medium,
														Color:      p.cardMutedInk,
													},
												},
											},
										},
										nsgocore.View{
											Style: nsgocore.Style{
												Width:          nsgocore.Pt(36),
												Height:         nsgocore.Pt(36),
												CornerRadius:   999,
												Background:     p.cardSubtleBg,
												AlignItems:     nsgocore.AlignCenter,
												JustifyContent: nsgocore.JustifyCenter,
											},
											Children: []nsgocore.Node{
												welcomeIcon(cornerIcon, 17, p.cardInk),
											},
										},
									},
								},
								nsgocore.View{
									Style: nsgocore.Style{
										Margin:         nsgocore.Edges{Top: 22},
										Width:          nsgocore.Pt(74),
										Height:         nsgocore.Pt(74),
										CornerRadius:   22,
										Background:     p.badgeDark,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifyCenter,
									},
									Children: []nsgocore.Node{
										welcomeIcon(mainIcon, 34, p.white),
									},
								},
								nsgocore.Text{
									Content:  title,
									MaxLines: 1,
									Style: nsgocore.Style{
										Margin:        nsgocore.Edges{Top: 20, Bottom: 6},
										FontSize:      23,
										FontWeight:    ui.Bold,
										LetterSpacing: -0.6,
										Color:         p.cardInk,
										TextAlign:     nsgocore.TextAlignCenter,
									},
								},
								nsgocore.Text{
									Content:  sub,
									MaxLines: 1,
									Style: nsgocore.Style{
										FontSize:   13,
										FontFamily: ui.Mono,
										Color:      p.cardMutedInk,
										TextAlign:  nsgocore.TextAlignCenter,
									},
								},
								nsgocore.View{
									Style: nsgocore.Style{
										Width:      nsgocore.Pct(100),
										Height:     nsgocore.Pt(1),
										Background: p.cardDivider,
										Margin:     nsgocore.Edges{Top: 18, Bottom: 16},
									},
								},
								nsgocore.Text{
									Content:  meta,
									MaxLines: 1,
									Style: nsgocore.Style{
										FontSize:   12.5,
										FontWeight: ui.Semibold,
										FontFamily: ui.Mono,
										Color:      p.cardInk,
										TextAlign:  nsgocore.TextAlignCenter,
									},
								},
								nsgocore.Text{
									Content: desc,
									Style: nsgocore.Style{
										Margin:             nsgocore.Edges{Top: 10},
										FontSize:           12.5,
										LineHeightMultiple: 1.5,
										Color:              p.cardMutedInk,
										TextAlign:          nsgocore.TextAlignCenter,
										MaxWidth:           nsgocore.Pt(224),
									},
								},
								nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}},
								nsgocore.View{
									TestID: "welcome-source-cta-btn",
									Role:   nsgocore.RoleButton,
									Style: nsgocore.Style{
										Width:          nsgocore.Pct(100),
										Height:         nsgocore.Pt(48),
										CornerRadius:   999,
										Background:     p.cardInk,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifyCenter,
										Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.85)},
									},
									OnPress: func(nsgocore.PressEvent) {
										if active.isLocal {
											ctrl.dismissToLocal()
										} else {
											ctrl.openDetail(active.service)
										}
									},
									Children: []nsgocore.Node{
										nsgocore.Text{
											Content: cta,
											Style: nsgocore.Style{
												FontSize:   14.5,
												FontWeight: ui.Semibold,
												Color:      p.white,
											},
										},
									},
								},
							},
						},
					},
				})
				if rightPeek != nil {
					carouselChildren = append(carouselChildren, rightPeek)
				}

				return nsgocore.View{
					Style: nsgocore.Style{
						Direction: nsgocore.Column,
						FlexGrow:  1,
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							TestID: "welcome-source-carousel",
							Style: nsgocore.Style{
								FlexGrow:       1,
								AlignItems:     nsgocore.AlignCenter,
								JustifyContent: nsgocore.JustifyCenter,
								Overflow:       nsgocore.Hidden,
								Padding:        nsgocore.Edges{Top: 14, Bottom: 10},
							},
							OnPan: func(ev nsgocore.PanEvent) {
								switch ev.Phase {
								case nsgocore.GestureBegan:
									panStartX = float64(ev.Translation.X)
									panActive = true
								case nsgocore.GestureEnded:
									if !panActive {
										return
									}
									panActive = false
									dx := float64(ev.Translation.X) - panStartX
									if dx < -45 {
										ctrl.stepSource(1)
									} else if dx > 45 {
										ctrl.stepSource(-1)
									}
								case nsgocore.GestureCancelled:
									panActive = false
								}
							},
							Children: carouselChildren,
						},
						nsgocore.View{
							Style: nsgocore.Style{
								Direction:      nsgocore.Row,
								AlignItems:     nsgocore.AlignCenter,
								JustifyContent: nsgocore.JustifyCenter,
								Gap:            6,
								Margin:         nsgocore.Edges{Bottom: 14},
								FlexShrink:     nsgocore.NoShrink,
							},
							Children: dotNodes,
						},
						nsgocore.View{
							TestID: "welcome-source-dock",
							Style: nsgocore.Style{
								Direction:      nsgocore.Row,
								AlignItems:     nsgocore.AlignCenter,
								JustifyContent: nsgocore.JustifyCenter,
								Gap:            10,
								Padding:        nsgocore.Edges{Top: 0, Right: 22, Bottom: 16, Left: 22},
								FlexShrink:     nsgocore.NoShrink,
							},
							Children: []nsgocore.Node{
								nsgocore.View{
									TestID: "welcome-source-qr-btn",
									Role:   nsgocore.RoleButton,
									Style: nsgocore.Style{
										Width:          nsgocore.Pt(60),
										Height:         nsgocore.Pt(52),
										CornerRadius:   999,
										Background:     p.btnSecondaryBg,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifyCenter,
									},
									OnPress: func(nsgocore.PressEvent) { ctrl.startScan() },
									Children: []nsgocore.Node{
										welcomeIcon(icons.ScanQrCode(), 20, p.fg3),
									},
								},
								nsgocore.View{
									TestID: "welcome-source-center-btn",
									Role:   nsgocore.RoleButton,
									Style: nsgocore.Style{
										Direction:      nsgocore.Row,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifyCenter,
										Gap:            8,
										Height:         nsgocore.Pt(52),
										Padding:        nsgocore.Symmetric(0, 28),
										CornerRadius:   999,
										Background:     p.btnPrimaryBg,
									},
									OnPress: func(nsgocore.PressEvent) {
										if active.isLocal && len(items) > 1 {
											ctrl.selectSourceAt(0)
										} else {
											ctrl.popMode()
										}
									},
									Children: []nsgocore.Node{
										welcomeIcon(dockIcon, 17, p.btnPrimaryFg),
										nsgocore.Text{
											Content: dockLabel,
											Style: nsgocore.Style{
												FontSize:   14.5,
												FontWeight: ui.Semibold,
												Color:      p.btnPrimaryFg,
											},
										},
									},
								},
								nsgocore.View{
									TestID: "welcome-source-local-btn",
									Role:   nsgocore.RoleButton,
									Style: nsgocore.Style{
										Width:          nsgocore.Pt(60),
										Height:         nsgocore.Pt(52),
										CornerRadius:   999,
										Background:     p.btnSecondaryBg,
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifyCenter,
									},
									OnPress: func(nsgocore.PressEvent) {
										ctrl.selectSourceAt(len(items) - 1)
									},
									Children: []nsgocore.Node{
										welcomeIcon(icons.Layers(), 20, p.fg3),
									},
								},
							},
						},
					},
				}
			}),
		},
	}
}

func renderWelcomeDetail(_ *nsgocore.Scope, p welcomePalette, ctrl *welcomeController) nsgocore.Node {
	svcPtr := ctrl.selectedServiceSig.Get()
	if svcPtr == nil {
		return renderWelcomeConnect(nil, p, ctrl)
	}
	svc := *svcPtr
	portStr := defaultPeerPort
	if svc.Port > 0 {
		portStr = strconv.Itoa(svc.Port)
	}
	hostAddr := ""
	if len(svc.Hosts) > 0 {
		hostAddr = svc.Hosts[0] + ":" + portStr
	}
	platform := strings.TrimSpace(svc.Platform)
	firstStatLabel := ctrl.t("welcome.statPlatform", "Platform")
	firstStatVal := platform
	if firstStatVal == "" {
		firstStatLabel = ctrl.t("welcome.statPort", "Port")
		firstStatVal = portStr
	}
	onlineTag := ctrl.t("welcome.detailOnlineReadyTag", "Online · Ready")
	statusVal := ctrl.t("welcome.statReady", "Ready")
	if svc.PairingRequired {
		onlineTag = ctrl.t("welcome.detailOnlineTag", "Online · Pairable")
		statusVal = ctrl.t("welcome.statNeedsCode", "Needs code")
	}

	heroTag := func(content string, dot bool) nsgocore.Node {
		children := make([]nsgocore.Node, 0, 2)
		if dot {
			children = append(children, nsgocore.View{
				Style: nsgocore.Style{
					Width:        nsgocore.Pt(6),
					Height:       nsgocore.Pt(6),
					CornerRadius: 999,
					Background:   p.chipLime,
				},
			})
		}
		children = append(children, nsgocore.Text{
			Content: content,
			Style: nsgocore.Style{
				FontSize:   11,
				FontWeight: ui.Medium,
				Color:      p.white,
			},
		})
		return nsgocore.View{
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Gap:          5,
				Height:       nsgocore.Pt(24),
				Padding:      nsgocore.Symmetric(0, 10),
				CornerRadius: 999,
				Background:   nsgocore.RGBA(0x0C0C0E, 0.52),
			},
			Children: children,
		}
	}

	statCol := func(iconBg nsgocore.Color, svg *nsgocore.SVG, label, val string, withDivider bool) nsgocore.Node {
		st := nsgocore.Style{
			FlexGrow:   1,
			AlignItems: nsgocore.AlignCenter,
			Gap:        7,
			Padding:    nsgocore.Symmetric(0, 6),
		}
		if withDivider {
			st.Borders = nsgocore.Edges{Left: 1}
			st.BorderColor = p.bSubtle
		}
		return nsgocore.View{
			Style: st,
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{
						Width:          nsgocore.Pt(34),
						Height:         nsgocore.Pt(34),
						CornerRadius:   999,
						Background:     iconBg,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
					},
					Children: []nsgocore.Node{
						welcomeIcon(svg, 16, p.cardInk),
					},
				},
				nsgocore.Text{
					Content: label,
					Style:   nsgocore.Style{FontSize: 11, Color: p.fg3},
				},
				nsgocore.Text{
					Content:  val,
					MaxLines: 1,
					Style: nsgocore.Style{
						FontSize:   13.5,
						FontWeight: ui.Semibold,
						Color:      p.fg1,
					},
				},
			},
		}
	}

	noteRow := func(text string) nsgocore.Node {
		return nsgocore.View{
			Style: nsgocore.Style{
				Direction:  nsgocore.Row,
				AlignItems: nsgocore.AlignStart,
				Gap:        8,
			},
			Children: []nsgocore.Node{
				nsgocore.Text{
					Content: "•",
					Style: nsgocore.Style{
						FontSize:   14,
						FontWeight: ui.Bold,
						Color:      p.checkGreen,
					},
				},
				nsgocore.Text{
					Content: text,
					Style: nsgocore.Style{
						FontSize:           13.5,
						LineHeightMultiple: 1.5,
						Color:              p.fg3,
						FlexShrink:         nsgocore.Shrink(1),
					},
				},
			},
		}
	}

	heroTags := []nsgocore.Node{heroTag(onlineTag, true)}
	if platform != "" {
		heroTags = append(heroTags, heroTag(platform, false))
	} else {
		heroTags = append(heroTags, heroTag(portStr, false))
	}

	return nsgocore.View{
		TestID: "welcome-detail-screen",
		Style: nsgocore.Style{
			Direction: nsgocore.Column,
			FlexGrow:  1,
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					Height:         nsgocore.Pt(48),
					Padding:        nsgocore.Symmetric(0, 18),
					FlexShrink:     nsgocore.NoShrink,
				},
				Children: []nsgocore.Node{
					welcomeCircleBtn("welcome-detail-back-btn", icons.ChevronLeft(), ctrl.t("common.back", "Back"), p, ctrl.goBackFromDetail),
					nsgocore.Text{
						Content: ctrl.t("welcome.detailTitle", "Connect Computer"),
						Style: nsgocore.Style{
							FontSize:   16,
							FontWeight: ui.Semibold,
							Color:      p.fg1,
						},
					},
					welcomeCircleBtn("welcome-detail-refresh-btn", icons.RefreshCw(), ctrl.t("common.refresh", "Refresh"), p, ctrl.startDiscover),
				},
			},
			nsgocore.Scroll{
				Style: nsgocore.Style{FlexGrow: 1},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{
							Padding: nsgocore.Edges{Top: 12, Right: 20, Bottom: 12, Left: 20},
						},
						Children: []nsgocore.Node{
							nsgocore.View{
								Style: nsgocore.Style{
									Padding:  nsgocore.Edges{Bottom: 34},
									Position: nsgocore.Relative,
								},
								Children: []nsgocore.Node{
									nsgocore.View{
										Style: nsgocore.Style{
											Direction:      nsgocore.Row,
											AlignItems:     nsgocore.AlignEnd,
											JustifyContent: nsgocore.JustifySpaceBetween,
											Width:          nsgocore.Pct(100),
											Height:         nsgocore.Pt(186),
											Padding:        nsgocore.All(16),
											CornerRadius:   26,
											Gradients: []nsgocore.Gradient{
												{
													Kind:  nsgocore.GradientLinear,
													Angle: 135,
													Stops: []nsgocore.ColorStop{
														{Color: p.heroStart, At: nsgocore.Pct(0)},
														{Color: p.heroMid, At: nsgocore.Pct(48)},
														{Color: p.heroEnd, At: nsgocore.Pct(100)},
													},
												},
											},
										},
										Children: heroTags,
									},
									nsgocore.View{
										Style: nsgocore.Style{
											Position:       nsgocore.Absolute,
											Bottom:         nsgocore.Pt(0),
											Left:           nsgocore.Pct(50),
											Width:          nsgocore.Pt(78),
											Height:         nsgocore.Pt(78),
											Margin:         nsgocore.Edges{Left: -39},
											CornerRadius:   999,
											Background:     p.bg,
											Padding:        nsgocore.All(6),
											AlignItems:     nsgocore.AlignCenter,
											JustifyContent: nsgocore.JustifyCenter,
										},
										Children: []nsgocore.Node{
											nsgocore.View{
												Style: nsgocore.Style{
													Width:          nsgocore.Pct(100),
													Height:         nsgocore.Pct(100),
													CornerRadius:   999,
													Background:     p.badgeDark,
													AlignItems:     nsgocore.AlignCenter,
													JustifyContent: nsgocore.JustifyCenter,
												},
												Children: []nsgocore.Node{
													welcomeIcon(icons.Layers(), 28, p.white),
												},
											},
											nsgocore.View{
												Style: nsgocore.Style{
													Position:       nsgocore.Absolute,
													Right:          nsgocore.Pt(0),
													Bottom:         nsgocore.Pt(2),
													Width:          nsgocore.Pt(24),
													Height:         nsgocore.Pt(24),
													CornerRadius:   999,
													Background:     p.chipLime,
													BorderWidth:    2.5,
													BorderColor:    p.bg,
													AlignItems:     nsgocore.AlignCenter,
													JustifyContent: nsgocore.JustifyCenter,
												},
												Children: []nsgocore.Node{
													welcomeIcon(icons.Check(), 12, p.cardInk),
												},
											},
										},
									},
								},
							},
							nsgocore.View{
								Style: nsgocore.Style{
									AlignItems: nsgocore.AlignCenter,
									Margin:     nsgocore.Edges{Top: 10},
									Gap:        5,
								},
								Children: []nsgocore.Node{
									nsgocore.Text{
										Content: svc.Name,
										Style: nsgocore.Style{
											FontSize:      24,
											FontWeight:    ui.Bold,
											LetterSpacing: -0.6,
											Color:         p.fg1,
											TextAlign:     nsgocore.TextAlignCenter,
										},
									},
									nsgocore.Text{
										Content: ctrl.tf("welcome.detailAddressPrefix", "LAN · "+hostAddr, map[string]any{"addr": hostAddr}),
										Style: nsgocore.Style{
											FontSize:   13,
											FontFamily: ui.Mono,
											Color:      p.fg3,
										},
									},
								},
							},
							nsgocore.View{
								Style: nsgocore.Style{
									Direction:    nsgocore.Row,
									Margin:       nsgocore.Edges{Top: 22},
									Padding:      nsgocore.Symmetric(16, 8),
									CornerRadius: 20,
									Background:   p.surf1,
									BorderWidth:  1,
									BorderColor:  p.bSubtle,
								},
								Children: []nsgocore.Node{
									statCol(p.statLavBg, icons.LayoutGrid(), firstStatLabel, firstStatVal, false),
									statCol(p.statMintBg, icons.Wifi(), ctrl.t("welcome.statConnection", "Connection"), ctrl.t("welcome.statConnectionVal", "LAN"), true),
									statCol(p.statSandBg, icons.Sparkles(), ctrl.t("welcome.statStatus", "Sync Status"), statusVal, true),
								},
							},
							nsgocore.View{
								Style: nsgocore.Style{
									Margin:  nsgocore.Edges{Top: 22},
									Padding: nsgocore.Symmetric(0, 2),
									Gap:     10,
								},
								Children: []nsgocore.Node{
									nsgocore.Text{
										Content: ctrl.t("welcome.notesTitle", "Connection Notes"),
										Style: nsgocore.Style{
											FontSize:   15,
											FontWeight: ui.Semibold,
											Color:      p.fg1,
										},
									},
									noteRow(ctrl.t("welcome.note1", "End-to-end LAN connection — originals and tags never pass through the cloud.")),
									noteRow(ctrl.t("welcome.note2", "Thumbnails are cached on demand for fast browsing and low storage usage.")),
									noteRow(ctrl.t("welcome.note3", "Switch back to your local library anytime from the sidebar for offline use.")),
								},
							},
						},
					},
				},
			},
			nsgocore.View{
				Style: nsgocore.Style{
					Padding:    nsgocore.Edges{Top: 8, Right: 20, Bottom: 16, Left: 20},
					Gap:        10,
					FlexShrink: nsgocore.NoShrink,
				},
				Children: []nsgocore.Node{
					welcomeStatusBanner(p, ctrl),
					welcomePrimaryArrowCTA(
						"welcome-detail-connect-btn",
						ctrl.t("welcome.startConnect", "Connect"),
						icons.ArrowRight(),
						60,
						48,
						p,
						ctrl.busy,
						func() { ctrl.probeAndConnect(svc) },
					),
				},
			},
		},
	}
}

func renderWelcomeManual(_ *nsgocore.Scope, p welcomePalette, ctrl *welcomeController) nsgocore.Node {
	octetBox := func(idx int, flex float32) nsgocore.Node {
		return nsgocore.View{
			Style: nsgocore.Style{
				FlexGrow:       flex,
				Height:         nsgocore.Pt(50),
				CornerRadius:   15,
				Background:     p.white,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				MinWidth:       nsgocore.Pt(0),
			},
			StyleFunc: func() nsgocore.Style {
				if ctrl.activeOctetSig.Get() == idx {
					return nsgocore.Style{Shadows: []nsgocore.BoxShadow{nsgocore.Ring(2, p.cardInk)}}
				}
				return nsgocore.Style{Shadows: nil}
			},
			Children: []nsgocore.Node{
				nsgocore.Input{
					TestID:       fmt.Sprintf("welcome-ip-octet-%d", idx),
					Ref:          ctrl.octetRefs[idx],
					Placeholder:  "0",
					KeyboardType: nsgocore.KeyboardNumber,
					Value:        ctrl.octetSigs[idx].Get,
					OnChange:     func(next string) { ctrl.onOctetChange(idx, next) },
					OnFocus:      func() { ctrl.activeOctetSig.Set(idx) },
					OnBlur: func() {
						if ctrl.activeOctetSig.Get() == idx {
							ctrl.activeOctetSig.Set(-1)
						}
					},
					OnSubmit: func(string) {
						if idx < 3 && ctrl.octetRefs[idx+1] != nil {
							ctrl.octetRefs[idx+1].Focus()
						} else if ctrl.codeRef != nil {
							ctrl.codeRef.Focus()
						}
					},
					Style: nsgocore.Style{
						Width:      nsgocore.Pct(100),
						Height:     nsgocore.Pct(100),
						FontSize:   18,
						FontWeight: ui.Bold,
						FontFamily: ui.Mono,
						Color:      p.cardInk,
						TextAlign:  nsgocore.TextAlignCenter,
						Background: nsgocore.Transparent,
						Padding:    nsgocore.All(0),
					},
				},
			},
		}
	}

	dotSep := func() nsgocore.Node {
		return nsgocore.Text{
			Content: ".",
			Style: nsgocore.Style{
				FontSize:   18,
				FontWeight: ui.Bold,
				Color:      nsgocore.RGBA(0x111111, 0.45),
				Padding:    nsgocore.Edges{Top: 10},
			},
		}
	}

	return nsgocore.View{
		TestID: "welcome-manual-panel",
		Style: nsgocore.Style{
			Direction: nsgocore.Column,
			FlexGrow:  1,
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					Height:         nsgocore.Pt(48),
					Padding:        nsgocore.Symmetric(0, 18),
					FlexShrink:     nsgocore.NoShrink,
				},
				Children: []nsgocore.Node{
					welcomeCircleBtn("welcome-back-btn", icons.ChevronLeft(), ctrl.t("common.back", "Back"), p, ctrl.goBackFromManual),
					nsgocore.Text{
						Content: ctrl.t("welcome.manualTitle", "Manual Connect"),
						Style: nsgocore.Style{
							FontSize:   16,
							FontWeight: ui.Semibold,
							Color:      p.fg1,
						},
					},
					welcomeCircleBtn("welcome-manual-qr-btn", icons.ScanQrCode(), ctrl.t("welcome.scanQr", "Scan QR"), p, ctrl.startScan),
				},
			},
			nsgocore.Scroll{
				Style: nsgocore.Style{FlexGrow: 1},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{
							Padding: nsgocore.Edges{Top: 14, Right: 20, Bottom: 12, Left: 20},
							Gap:     18,
						},
						Children: []nsgocore.Node{
							nsgocore.View{
								Style: nsgocore.Style{Gap: 8},
								Children: []nsgocore.Node{
									nsgocore.Text{
										Content: ctrl.t("welcome.manualHeroTitle", "Enter IP &\npairing code"),
										Style: nsgocore.Style{
											FontSize:           32,
											FontWeight:         ui.Bold,
											LineHeightMultiple: 1.12,
											LetterSpacing:      -0.95,
											Color:              p.fg1,
										},
									},
									nsgocore.Text{
										Content: ctrl.t("welcome.manualLead", "Find this on your computer under Bowerbird → Settings → Connect Other Devices."),
										Style: nsgocore.Style{
											FontSize:           13.5,
											LineHeightMultiple: 1.48,
											Color:              p.fg3,
										},
									},
									nsgocore.View{
										Style: nsgocore.Style{
											Direction:  nsgocore.Row,
											AlignItems: nsgocore.AlignCenter,
											Gap:        8,
											Margin:     nsgocore.Edges{Top: 2},
										},
										Children: []nsgocore.Node{
											welcomeMiniTag(ctrl.t("welcome.manualTagPort", "Default port 17878"), p.cardMint, p.cardInk, -1.5, 26),
											welcomeMiniTag(ctrl.t("welcome.manualTagLan", "LAN Direct"), p.cardLavender, p.cardInk, 1.5, 26),
										},
									},
								},
							},
							nsgocore.View{
								TestID: "welcome-ip-card",
								Style: nsgocore.Style{
									Padding:      nsgocore.All(16),
									CornerRadius: 26,
									Background:   p.cardMint,
									Gap:          12,
								},
								Children: []nsgocore.Node{
									nsgocore.View{
										Style: nsgocore.Style{
											Direction:      nsgocore.Row,
											AlignItems:     nsgocore.AlignCenter,
											JustifyContent: nsgocore.JustifySpaceBetween,
											Padding:        nsgocore.Symmetric(0, 2),
										},
										Children: []nsgocore.Node{
											nsgocore.Text{
												Content: ctrl.t("welcome.manualIpLabel", "IP address & port"),
												Style: nsgocore.Style{
													FontSize:   13,
													FontWeight: ui.Bold,
													Color:      p.cardInk,
												},
											},
											nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
												valid := isValidPeerInput(ctrl.ipSig.Get())
												label := ctrl.t("welcome.manualInvalid", "Enter IP")
												children := []nsgocore.Node{}
												if valid {
													label = ctrl.t("welcome.manualValid", "Valid format")
													children = append(children, welcomeIcon(icons.Check(), 11, p.cardInk))
												}
												children = append(children, nsgocore.Text{
													Content: label,
													Style: nsgocore.Style{
														FontSize:   11,
														FontWeight: ui.Semibold,
														Color:      p.cardInk,
													},
												})
												return nsgocore.View{
													TestID: "welcome-ip-valid-pill",
													Style: nsgocore.Style{
														Direction:    nsgocore.Row,
														AlignItems:   nsgocore.AlignCenter,
														Gap:          4,
														Height:       nsgocore.Pt(22),
														Padding:      nsgocore.Symmetric(0, 9),
														CornerRadius: 999,
														Background:   p.cardSubtleBg,
													},
													Children: children,
												}
											}),
										},
									},
									nsgocore.Show{
										When: func() bool {
											raw := strings.TrimSpace(ctrl.ipSig.Get())
											return strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://")
										},
										Then: func(*nsgocore.Scope) nsgocore.Node {
											return nsgocore.View{
												Style: nsgocore.Style{
													Height:       nsgocore.Pt(50),
													CornerRadius: 15,
													Background:   p.white,
													Padding:      nsgocore.Symmetric(0, 14),
												},
												Children: []nsgocore.Node{
													nsgocore.Input{
														TestID:      "welcome-ip-input",
														Placeholder: "http://192.168.1.8:17878",
														Value:       ctrl.ipSig.Get,
														OnChange:    ctrl.setIPAndSyncOctets,
														OnSubmit:    func(string) { ctrl.submitManual() },
														Style: nsgocore.Style{
															Width:      nsgocore.Pct(100),
															Height:     nsgocore.Pct(100),
															FontSize:   15,
															FontWeight: ui.Semibold,
															FontFamily: ui.Mono,
															Color:      p.cardInk,
															Background: nsgocore.Transparent,
														},
													},
												},
											}
										},
										Else: func(*nsgocore.Scope) nsgocore.Node {
											return nsgocore.View{
												Style: nsgocore.Style{
													Direction:  nsgocore.Row,
													AlignItems: nsgocore.AlignCenter,
													Gap:        3,
												},
												Children: []nsgocore.Node{
													octetBox(0, 1),
													dotSep(),
													octetBox(1, 1),
													dotSep(),
													octetBox(2, 0.86),
													dotSep(),
													octetBox(3, 0.86),
													nsgocore.Text{
														Content: ":",
														Style: nsgocore.Style{
															FontSize:   16,
															FontWeight: ui.Bold,
															Color:      nsgocore.RGBA(0x111111, 0.45),
														},
													},
													nsgocore.View{
														Style: nsgocore.Style{
															Width:          nsgocore.Pt(64),
															Height:         nsgocore.Pt(50),
															CornerRadius:   15,
															Background:     nsgocore.RGBA(0xFFFFFF, 0.72),
															AlignItems:     nsgocore.AlignCenter,
															JustifyContent: nsgocore.JustifyCenter,
															FlexShrink:     nsgocore.NoShrink,
														},
														Children: []nsgocore.Node{
															nsgocore.Input{
																TestID:       "welcome-port-input",
																Ref:          ctrl.portRef,
																Placeholder:  defaultPeerPort,
																KeyboardType: nsgocore.KeyboardNumber,
																MaxLength:    5,
																Value:        ctrl.portSig.Get,
																OnChange:     func(next string) { ctrl.portSig.Set(digitsOnly(next, 5)) },
																OnSubmit:     func(string) { ctrl.submitManual() },
																Style: nsgocore.Style{
																	Width:      nsgocore.Pct(100),
																	Height:     nsgocore.Pct(100),
																	FontSize:   14.5,
																	FontWeight: ui.Bold,
																	FontFamily: ui.Mono,
																	Color:      nsgocore.RGB(0x2B2B2B),
																	TextAlign:  nsgocore.TextAlignCenter,
																	Background: nsgocore.Transparent,
																	Padding:    nsgocore.All(0),
																},
															},
														},
													},
												},
											}
										},
									},
								},
							},
							nsgocore.View{
								TestID: "welcome-code-card",
								Style: nsgocore.Style{
									Padding:      nsgocore.All(16),
									CornerRadius: 26,
									Background:   p.cardSand,
									Gap:          12,
								},
								Children: []nsgocore.Node{
									nsgocore.View{
										Style: nsgocore.Style{
											Direction:      nsgocore.Row,
											AlignItems:     nsgocore.AlignCenter,
											JustifyContent: nsgocore.JustifySpaceBetween,
											Padding:        nsgocore.Symmetric(0, 2),
										},
										Children: []nsgocore.Node{
											nsgocore.Text{
												Content: ctrl.t("welcome.manualCodeLabel", "6-digit pairing code"),
												Style: nsgocore.Style{
													FontSize:   13,
													FontWeight: ui.Bold,
													Color:      p.cardInk,
												},
											},
											nsgocore.Text{
												Content: ctrl.t("welcome.manualCodeExpiry", "Valid for 5 min"),
												Style: nsgocore.Style{
													FontSize:   11.5,
													FontWeight: ui.Medium,
													Color:      p.cardMutedInk,
												},
											},
										},
									},
									nsgocore.View{
										Style: nsgocore.Style{
											Position: nsgocore.Relative,
											Height:   nsgocore.Pt(54),
											Width:    nsgocore.Pct(100),
										},
										OnPress: func(nsgocore.PressEvent) {
											if ctrl.codeRef != nil {
												ctrl.codeRef.Focus()
											}
										},
										Children: []nsgocore.Node{
											nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
												code := digitsOnly(ctrl.state.codeSig.Get(), 6)
												focused := ctrl.codeFocusedSig.Get()
												activeSlot := len(code)
												if activeSlot >= 6 {
													activeSlot = 5
												}
												boxes := make([]nsgocore.Node, 6)
												for i := 0; i < 6; i++ {
													var boxContent nsgocore.Node
													bg := p.otpEmptyBg
													var shadows []nsgocore.BoxShadow
													if i < len(code) {
														bg = p.white
														boxContent = nsgocore.Text{
															Content: string(code[i]),
															Style: nsgocore.Style{
																FontSize:   22,
																FontWeight: ui.Bold,
																FontFamily: ui.Mono,
																Color:      p.cardInk,
															},
														}
													} else if focused && i == activeSlot {
														bg = p.white
														boxContent = nsgocore.View{
															Style: nsgocore.Style{
																Width:        nsgocore.Pt(2),
																Height:       nsgocore.Pt(24),
																CornerRadius: 2,
																Background:   p.cardInk,
															},
														}
													}
													if focused && i == activeSlot {
														shadows = []nsgocore.BoxShadow{nsgocore.Ring(2, p.cardInk)}
													}
													boxes[i] = nsgocore.View{
														Style: nsgocore.Style{
															FlexGrow:       1,
															Height:         nsgocore.Pt(54),
															CornerRadius:   16,
															Background:     bg,
															Shadows:        shadows,
															AlignItems:     nsgocore.AlignCenter,
															JustifyContent: nsgocore.JustifyCenter,
														},
														Children: func() []nsgocore.Node {
															if boxContent != nil {
																return []nsgocore.Node{boxContent}
															}
															return nil
														}(),
													}
												}
												return nsgocore.View{
													Style: nsgocore.Style{
														Direction: nsgocore.Row,
														Gap:       8,
														Width:     nsgocore.Pct(100),
													},
													Children: boxes,
												}
											}),
											nsgocore.Input{
												TestID:       "welcome-code-input",
												Ref:          ctrl.codeRef,
												KeyboardType: nsgocore.KeyboardNumber,
												MaxLength:    6,
												HideCaret:    true,
												Value:        ctrl.state.codeSig.Get,
												OnChange:     func(next string) { ctrl.state.codeSig.Set(digitsOnly(next, 6)) },
												OnFocus:      func() { ctrl.codeFocusedSig.Set(true) },
												OnBlur:       func() { ctrl.codeFocusedSig.Set(false) },
												OnSubmit:     func(string) { ctrl.submitManual() },
												Style: nsgocore.Style{
													Position:   nsgocore.Absolute,
													Top:        nsgocore.Pt(0),
													Right:      nsgocore.Pt(0),
													Bottom:     nsgocore.Pt(0),
													Left:       nsgocore.Pt(0),
													Color:      nsgocore.Transparent,
													Background: nsgocore.Transparent,
													Padding:    nsgocore.All(0),
												},
											},
										},
									},
								},
							},
							nsgocore.View{
								Style: nsgocore.Style{
									Direction:  nsgocore.Row,
									AlignItems: nsgocore.AlignCenter,
									Gap:        8,
									Padding:    nsgocore.Symmetric(0, 6),
								},
								Children: []nsgocore.Node{
									nsgocore.View{
										Style: nsgocore.Style{
											Width:        nsgocore.Pt(6),
											Height:       nsgocore.Pt(6),
											CornerRadius: 999,
											Background:   p.liveGreen,
											FlexShrink:   nsgocore.NoShrink,
										},
									},
									nsgocore.Text{
										Content: ctrl.t("welcome.manualWifiHint", "Make sure your phone and computer are on the same Wi-Fi network."),
										Style: nsgocore.Style{
											FontSize:   12,
											Color:      p.fg3,
											FlexShrink: nsgocore.Shrink(1),
										},
									},
								},
							},
						},
					},
				},
			},
			nsgocore.View{
				Style: nsgocore.Style{
					Padding:    nsgocore.Edges{Top: 8, Right: 20, Bottom: 12, Left: 20},
					Gap:        8,
					FlexShrink: nsgocore.NoShrink,
				},
				Children: []nsgocore.Node{
					welcomeStatusBanner(p, ctrl),
					welcomePrimaryArrowCTA(
						"welcome-connect-btn",
						ctrl.t("welcome.manualSubmit", "Pair & Connect"),
						icons.ArrowRight(),
						58,
						46,
						p,
						ctrl.busy,
						ctrl.submitManual,
					),
					welcomeSkipLink(
						"welcome-switch-qr-btn",
						ctrl.t("welcome.manualSwitchQr", "Scan QR instead"),
						p,
						ctrl.busy,
						ctrl.startScan,
					),
				},
			},
		},
	}
}
