package nsapp

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type mobileStorageBreakdown struct {
	ready     bool
	originals int64
	thumbs    int64
	indexData int64
}

func measureLibraryStorage(libPath string) mobileStorageBreakdown {
	var out mobileStorageBreakdown
	if strings.TrimSpace(libPath) == "" {
		return out
	}
	_ = filepath.WalkDir(libPath, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			return nil
		}
		sz := info.Size()
		lower := strings.ToLower(p)
		base := strings.ToLower(d.Name())
		switch {
		case strings.HasSuffix(base, ".db") || strings.HasSuffix(base, ".db-wal") || strings.HasSuffix(base, ".db-shm") || strings.HasSuffix(base, ".sqlite"):
			out.indexData += sz
		case strings.Contains(base, "thumb") || strings.Contains(lower, string(filepath.Separator)+"thumbs"+string(filepath.Separator)):
			out.thumbs += sz
		default:
			out.originals += sz
		}
		return nil
	})
	out.ready = true
	return out
}

func mobileSettingsNavBar(colors ui.Colors, leftTestID, leftLabel string, onLeft func(), title string, right nsgocore.Node) nsgocore.Node {
	p := resolveMobilePalette(colors)
	rightNode := nsgocore.View{Style: nsgocore.Style{Width: nsgocore.Pt(74)}}
	if right != nil {
		rightNode = nsgocore.View{
			Style: nsgocore.Style{
				Width:          nsgocore.Pt(74),
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyEnd,
			},
			Children: []nsgocore.Node{right},
		}
	}
	return nsgocore.View{
		TestID: "mobile-page-header",
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Height:         nsgocore.Pt(44),
			Padding:        nsgocore.Symmetric(0, 12),
			FlexShrink:     nsgocore.NoShrink,
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{Background: resolveMobilePalette(colors).bg}
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				TestID: leftTestID,
				Label:  leftLabel,
				Role:   nsgocore.RoleButton,
				Style: nsgocore.Style{
					Width:      nsgocore.Pt(74),
					Height:     nsgocore.Pt(32),
					Direction:  nsgocore.Row,
					AlignItems: nsgocore.AlignCenter,
					Gap:        2,
					Pressed:    &nsgocore.Style{Opacity: nsgocore.Alpha(0.65)},
				},
				OnPress: func(nsgocore.PressEvent) {
					if onLeft != nil {
						onLeft()
					}
				},
				Children: []nsgocore.Node{
					icons.Static(icons.ChevronLeft(), 18, p.accent),
					nsgocore.Text{
						Content:  leftLabel,
						MaxLines: 1,
						Style:    nsgocore.Style{FontSize: 15, FontWeight: ui.Medium, Color: p.accent},
					},
				},
			},
			nsgocore.Text{
				Content:  title,
				MaxLines: 1,
				Style:    nsgocore.Style{FontSize: 16, FontWeight: ui.Semibold, Color: p.fg1},
			},
			rightNode,
		},
	}
}

func mobileSettingsCard(colors ui.Colors, children ...nsgocore.Node) nsgocore.Node {
	return nsgocore.View{
		Style: nsgocore.Style{
			CornerRadius: 12,
			BorderWidth:  0.5,
			BorderCurve:  nsgocore.BorderCurveContinuous,
			Overflow:     nsgocore.Hidden,
		},
		StyleFunc: func() nsgocore.Style {
			p := resolveMobilePalette(colors)
			cardBg := colors.Surface()
			if !p.dark {
				cardBg = nsgocore.RGB(0xFFFFFF)
			}
			return nsgocore.Style{
				Background:  cardBg,
				BorderColor: p.borderSubtle,
			}
		},
		Children: children,
	}
}

func mobileSettingsDivider(colors ui.Colors, insetLeft nsgocore.Points) nsgocore.Node {
	return nsgocore.View{
		Style: nsgocore.Style{
			Height:     nsgocore.Pt(0.5),
			Margin:     nsgocore.Edges{Left: insetLeft},
			FlexShrink: nsgocore.NoShrink,
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{Background: resolveMobilePalette(colors).borderSubtle}
		},
	}
}

func mobileSettingsGroup(colors ui.Colors, title string, rows []nsgocore.Node, dividerInset nsgocore.Points) nsgocore.Node {
	cardKids := make([]nsgocore.Node, 0, len(rows)*2)
	for i, r := range rows {
		if i > 0 {
			cardKids = append(cardKids, mobileSettingsDivider(colors, dividerInset))
		}
		cardKids = append(cardKids, r)
	}
	kids := make([]nsgocore.Node, 0, 2)
	if title != "" {
		kids = append(kids, nsgocore.Text{
			Content: title,
			Style:   nsgocore.Style{FontSize: 12, FontWeight: ui.Medium, Padding: nsgocore.Symmetric(0, 12)},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{Color: resolveMobilePalette(colors).fg3}
			},
		})
	}
	kids = append(kids, mobileSettingsCard(colors, cardKids...))
	return nsgocore.View{
		Style:    nsgocore.Style{Gap: 7},
		Children: kids,
	}
}

func mobileSettingsNavRow(
	colors ui.Colors,
	testID string,
	badgeBg nsgocore.Color,
	iconFn func() *icons.Icon,
	label string,
	value nsgocore.Node,
	onPress func(),
) nsgocore.Node {
	p := resolveMobilePalette(colors)
	kids := make([]nsgocore.Node, 0, 4)
	if iconFn != nil {
		kids = append(kids, nsgocore.View{
			Style: nsgocore.Style{
				Width:          nsgocore.Pt(26),
				Height:         nsgocore.Pt(26),
				CornerRadius:   7,
				BorderCurve:    nsgocore.BorderCurveContinuous,
				Background:     badgeBg,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				FlexShrink:     nsgocore.NoShrink,
			},
			Children: []nsgocore.Node{
				icons.Static(iconFn(), 14, nsgocore.RGB(0xFFFFFF)),
			},
		})
	}
	kids = append(kids, nsgocore.Text{
		Content:  label,
		MaxLines: 1,
		Style:    nsgocore.Style{FontSize: 15, FlexGrow: 1, Color: p.fg1},
	})
	if value != nil {
		kids = append(kids, value)
	}
	kids = append(kids, nsgocore.Icon{
		SVG:   icons.ChevronRight().SVG(p.fg3),
		Style: nsgocore.Style{Width: nsgocore.Pt(16), Height: nsgocore.Pt(16), Opacity: nsgocore.Alpha(0.55), FlexShrink: nsgocore.NoShrink},
	})
	return nsgocore.View{
		TestID: testID,
		Label:  label,
		Role:   nsgocore.RoleButton,
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			Gap:        12,
			MinHeight:  nsgocore.Pt(48),
			Padding:    nsgocore.Symmetric(0, 14),
			Pressed:    &nsgocore.Style{Background: p.surf2},
		},
		OnPress: func(nsgocore.PressEvent) {
			if onPress != nil {
				onPress()
			}
		},
		Children: kids,
	}
}

func mobileSettingsControlRow(colors ui.Colors, title, sub string, control nsgocore.Node) nsgocore.Node {
	p := resolveMobilePalette(colors)
	textKids := []nsgocore.Node{
		nsgocore.Text{
			Content: title,
			Style:   nsgocore.Style{FontSize: 14.5, FontWeight: ui.Medium, Color: p.fg1},
		},
	}
	if sub != "" {
		textKids = append(textKids, nsgocore.Text{
			Content: sub,
			Style:   nsgocore.Style{FontSize: 12, LineHeight: 16, Color: p.fg3},
		})
	}
	return nsgocore.View{
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			Gap:        12,
			MinHeight:  nsgocore.Pt(50),
			Padding:    nsgocore.Symmetric(10, 14),
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style:    nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0), Gap: 2},
				Children: textKids,
			},
			nsgocore.View{
				Style:    nsgocore.Style{FlexShrink: nsgocore.NoShrink},
				Children: []nsgocore.Node{control},
			},
		},
	}
}

func mobileThemeModeLabel(tr *i18n.Bundle, mode string) string {
	switch mode {
	case core.ThemeLight:
		return tr.T("settings.themeLight")
	case core.ThemeDark:
		return tr.T("settings.themeDark")
	default:
		return tr.T("settings.themeSystem")
	}
}

func mobileShortVersion() string {
	v := strings.TrimPrefix(settingsAppVersion, "v")
	if idx := strings.IndexByte(v, '-'); idx > 0 {
		v = v[:idx]
	}
	return "v" + v
}

func renderMobileSettingsView(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle, params settingsShellParams) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	mobileCat := params.MobileCategory
	if mobileCat == nil {
		mobileCat = nsgocore.NewSignal(cx, "")
	}
	storageSig := nsgocore.NewSignalFunc(cx, mobileStorageBreakdown{}, nil)
	var storageLoading atomic.Bool
	triggerStorageMeasure := func() {
		if ws == nil || ws.svc == nil || storageLoading.Swap(true) {
			return
		}
		lib := ws.library.Get()
		if lib == nil || lib.Path == "" {
			storageLoading.Store(false)
			return
		}
		libPath := lib.Path
		go func() {
			res := measureLibraryStorage(libPath)
			storageLoading.Store(false)
			cx.Post(func() {
				storageSig.Set(res)
			})
		}()
	}

	cx.Effect(func() {
		if mobileCat.Get() == "data" && !storageSig.Get().ready {
			triggerStorageMeasure()
		}
	})

	openCat := func(id string) {
		if params.Category != nil {
			params.Category.Set(id)
		}
		if params.Query != nil {
			params.Query.Set("")
		}
		mobileCat.Set(id)
		if id == "data" {
			triggerStorageMeasure()
		}
	}

	renderRoot := func(cx *nsgocore.Scope) nsgocore.Node {
		p := resolveMobilePalette(colors)
		var q string
		if params.Query != nil {
			q = strings.TrimSpace(strings.ToLower(params.Query.Get()))
		}

		themeVal := ""
		if params.ThemeMode != nil {
			themeVal = mobileThemeModeLabel(tr, params.ThemeMode.Get())
		}
		pluginVal := ""
		if params.PluginCount != nil {
			pluginVal = fmt.Sprintf("%d", params.PluginCount())
		}
		connected := ws != nil && ws.IsRemote()
		var peerDot nsgocore.Color = p.fg3
		peerText := tr.T("mobile.settingsDisconnected")
		if connected {
			peerDot = p.liveGreen
			peerText = tr.T("mobile.settingsConnected")
		}
		storageVal := ""
		if ws != nil && ws.stats != nil {
			if st := ws.stats.Get(); st != nil && st.TotalSize > 0 {
				storageVal = appui.FormatBytes(st.TotalSize)
			}
		}

		searchBox := nsgocore.View{
			TestID: "mobile-settings-search",
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Gap:          8,
				Height:       nsgocore.Pt(38),
				Padding:      nsgocore.Symmetric(0, 12),
				CornerRadius: 10,
				BorderWidth:  0.5,
			},
			StyleFunc: func() nsgocore.Style {
				p := resolveMobilePalette(colors)
				bg := colors.Surface()
				if !p.dark {
					bg = nsgocore.RGB(0xFFFFFF)
				}
				return nsgocore.Style{Background: bg, BorderColor: p.borderSubtle}
			},
			Children: []nsgocore.Node{
				nsgocore.Icon{
					SVG:   icons.Search().SVG(p.fg3),
					Style: nsgocore.Style{Width: nsgocore.Pt(15), Height: nsgocore.Pt(15), FlexShrink: nsgocore.NoShrink},
				},
				nsgocore.View{
					Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
					Children: []nsgocore.Node{
						appui.Input(appui.InputSpec{
							TestID:      "settings-search-input",
							Placeholder: tr.T("mobile.settingsSearch"),
							Value: func() string {
								if params.Query != nil {
									return params.Query.Get()
								}
								return ""
							},
							OnChange: func(v string) {
								if params.Query != nil {
									params.Query.Set(v)
								}
							},
							FullWidth: true,
							Style:     nsgocore.Style{BorderWidth: 0, Background: nsgocore.Transparent, FontSize: 14, Padding: nsgocore.All(0)},
						}),
					},
				},
			},
		}

		type navEntry struct {
			id      string
			testID  string
			badge   nsgocore.Color
			icon    func() *icons.Icon
			label   string
			valNode nsgocore.Node
			action  func()
		}

		valText := func(txt string) nsgocore.Node {
			if txt == "" {
				return nil
			}
			return nsgocore.Text{
				Content: txt,
				Style:   nsgocore.Style{FontSize: 13.5, Color: p.fg3},
			}
		}

		g1 := []navEntry{
			{id: "appearance", testID: "mobile-settings-row-appearance", badge: nsgocore.RGB(0x0078D6), icon: icons.SlidersHorizontal, label: tr.T("mobile.settingsAppearance"), valNode: valText(themeVal), action: func() { openCat("appearance") }},
			{id: "themes", testID: "mobile-settings-row-themes", badge: nsgocore.RGB(0xE13B6D), icon: icons.Palette, label: tr.T("mobile.settingsThemes"), valNode: valText(tr.T("mobile.settingsDefaultTheme")), action: func() { openCat("themes") }},
			{id: "general", testID: "mobile-settings-row-general", badge: nsgocore.RGB(0x6B7280), icon: icons.Settings, label: tr.T("mobile.settingsGeneral"), action: func() { openCat("general") }},
			{id: "performance", testID: "mobile-settings-row-performance", badge: nsgocore.RGB(0xF59E0B), icon: icons.Gauge, label: tr.T("mobile.settingsPerformance"), action: func() { openCat("performance") }},
		}
		g2 := []navEntry{
			{id: "plugins", testID: "mobile-settings-row-plugins", badge: nsgocore.RGB(0x7C3AED), icon: icons.Sparkles, label: tr.T("mobile.settingsPlugins"), valNode: valText(pluginVal), action: func() { openCat("plugins") }},
			{
				id:     "mobile",
				testID: "mobile-settings-row-mobile",
				badge:  nsgocore.RGB(0x16A34A),
				icon:   icons.ScanQrCode,
				label:  tr.T("mobile.settingsDevices"),
				valNode: nsgocore.View{
					Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
					Children: []nsgocore.Node{
						nsgocore.View{Style: nsgocore.Style{Width: nsgocore.Pt(7), Height: nsgocore.Pt(7), CornerRadius: 999, Background: peerDot}},
						nsgocore.Text{Content: peerText, Style: nsgocore.Style{FontSize: 13.5, Color: p.fg3}},
					},
				},
				action: func() { openCat("mobile") },
			},
			{id: "data", testID: "mobile-settings-row-data", badge: nsgocore.RGB(0x52525B), icon: icons.HardDrive, label: tr.T("mobile.settingsStorage"), valNode: valText(storageVal), action: func() { openCat("data") }},
		}
		g3 := []navEntry{
			{id: "logs", testID: "mobile-settings-row-logs", badge: nsgocore.RGB(0x3F3F46), icon: icons.Terminal, label: tr.T("mobile.settingsLogs"), action: func() {
				if ws != nil {
					ws.PushMobilePage("logs")
				}
			}},
			{id: "about", testID: "mobile-settings-row-about", badge: nsgocore.RGB(0x0EA5E9), icon: icons.Info, label: tr.T("mobile.settingsAbout"), valNode: valText(mobileShortVersion()), action: func() {
				if ws != nil {
					ws.PushMobilePage("about")
				}
			}},
		}

		toRows := func(entries []navEntry) []nsgocore.Node {
			out := make([]nsgocore.Node, 0, len(entries))
			for _, e := range entries {
				out = append(out, mobileSettingsNavRow(colors, e.testID, e.badge, e.icon, e.label, e.valNode, e.action))
			}
			return out
		}

		bodyKids := []nsgocore.Node{searchBox}
		if q != "" {
			all := append(append(append([]navEntry(nil), g1...), g2...), g3...)
			var matched []nsgocore.Node
			for _, e := range all {
				if strings.Contains(strings.ToLower(e.label), q) || strings.Contains(strings.ToLower(e.id), q) {
					matched = append(matched, mobileSettingsNavRow(colors, e.testID, e.badge, e.icon, e.label, e.valNode, e.action))
				}
			}
			if len(matched) == 0 {
				bodyKids = append(bodyKids, nsgocore.View{
					Style: nsgocore.Style{Padding: nsgocore.Symmetric(28, 16), AlignItems: nsgocore.AlignCenter},
					Children: []nsgocore.Node{
						nsgocore.Text{Content: tr.T("mobile.settingsNoResults"), Style: nsgocore.Style{FontSize: 13.5, Color: p.fg3}},
					},
				})
			} else {
				bodyKids = append(bodyKids, mobileSettingsGroup(colors, "", matched, 52))
			}
		} else {
			bodyKids = append(bodyKids,
				mobileSettingsGroup(colors, tr.T("mobile.settingsGroupAppearance"), toRows(g1), 52),
				mobileSettingsGroup(colors, tr.T("mobile.settingsGroupConnections"), toRows(g2), 52),
				mobileSettingsGroup(colors, "", toRows(g3), 52),
			)
		}

		bodyKids = append(bodyKids, nsgocore.View{
			Style: nsgocore.Style{
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				Gap:            8,
				Margin:         nsgocore.Edges{Top: 12},
				Padding:        nsgocore.Symmetric(8, 0),
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{
						Width:          nsgocore.Pt(20),
						Height:         nsgocore.Pt(20),
						CornerRadius:   5,
						Background:     p.surf2,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
					},
					Children: []nsgocore.Node{
						icons.Static(icons.Layers(), 11, p.fg2),
					},
				},
				nsgocore.Text{
					Content: fmt.Sprintf("%s %s", tr.T("mobile.settingsFooter"), mobileShortVersion()),
					Style:   nsgocore.Style{FontSize: 12, Color: p.fg3},
				},
			},
		})

		return nsgocore.View{
			TestID: "settings-surface",
			Style:  ui.FillRest,
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{Background: resolveMobilePalette(colors).bg}
			},
			Children: []nsgocore.Node{
				mobileSettingsNavBar(colors, "mobile-page-back", tr.T("common.back"), func() {
					if ws != nil {
						ws.PopMobileRoute()
					}
				}, tr.T("settings.title"), nil),
				ui.ScrollView{
					Style:        ui.FillRest,
					ContentStyle: nsgocore.Style{Padding: nsgocore.Edges{Top: 8, Left: 16, Right: 16, Bottom: 24}, Gap: 18},
					Children:     bodyKids,
				},
			},
		}
	}

	renderAppearance := func(cx *nsgocore.Scope) nsgocore.Node {
		p := resolveMobilePalette(colors)
		svc := host.svc
		themeSeg := nsgocore.View{
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Height:       nsgocore.Pt(36),
				Padding:      nsgocore.All(3),
				CornerRadius: 9,
				Background:   p.surf2,
				Gap:          3,
			},
			Children: func() []nsgocore.Node {
				opts := []struct {
					val   string
					label string
				}{
					{core.ThemeSystem, tr.T("settings.themeSystem")},
					{core.ThemeLight, tr.T("settings.themeLight")},
					{core.ThemeDark, tr.T("settings.themeDark")},
				}
				nodes := make([]nsgocore.Node, 0, len(opts))
				for _, o := range opts {
					opt := o
					active := params.ThemeMode != nil && params.ThemeMode.Get() == opt.val
					bg := nsgocore.Transparent
					fg := p.fg3
					var shadows []nsgocore.BoxShadow
					if active {
						bg = colors.Surface()
						if !p.dark {
							bg = nsgocore.RGB(0xFFFFFF)
						}
						fg = p.fg1
						shadows = []nsgocore.BoxShadow{{Offset: nsgocore.Point{Y: 1}, Blur: 2, Color: nsgocore.RGBA(0, 0.10)}}
					}
					nodes = append(nodes, nsgocore.View{
						TestID: "settings-theme-mode-" + opt.val,
						Role:   nsgocore.RoleButton,
						Style: nsgocore.Style{
							FlexGrow:       1,
							FlexBasis:      nsgocore.Pt(0),
							Height:         nsgocore.Pt(30),
							CornerRadius:   7,
							Background:     bg,
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifyCenter,
							Shadows:        shadows,
						},
						OnPress: func(nsgocore.PressEvent) {
							if params.ThemeMode != nil {
								params.ThemeMode.Set(opt.val)
							}
							if svc != nil {
								_ = svc.SetTheme(opt.val)
							}
						},
						Children: []nsgocore.Node{
							nsgocore.Text{Content: opt.label, Style: nsgocore.Style{FontSize: 13, FontWeight: ui.Medium, Color: fg}},
						},
					})
				}
				return nodes
			}(),
		}

		colsSeg := nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
			is2 := host.prefs.Get().RowHeight >= 340
			optBtn := func(testID, label string, active bool, targetRowH float64) nsgocore.Node {
				bg := nsgocore.Transparent
				fg := p.fg3
				if active {
					bg = colors.Surface()
					if !p.dark {
						bg = nsgocore.RGB(0xFFFFFF)
					}
					fg = p.fg1
				}
				return nsgocore.View{
					TestID: testID,
					Role:   nsgocore.RoleButton,
					Style: nsgocore.Style{
						Height:         nsgocore.Pt(26),
						Padding:        nsgocore.Symmetric(0, 10),
						CornerRadius:   6,
						Background:     bg,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
					},
					OnPress: func(nsgocore.PressEvent) {
						updateSettingsPrefs(host, ws, func(pf *Prefs) { pf.RowHeight = targetRowH })
					},
					Children: []nsgocore.Node{
						nsgocore.Text{Content: label, Style: nsgocore.Style{FontSize: 12, FontWeight: ui.Medium, Color: fg}},
					},
				}
			}
			return nsgocore.View{
				Style: nsgocore.Style{
					Direction:    nsgocore.Row,
					AlignItems:   nsgocore.AlignCenter,
					Height:       nsgocore.Pt(30),
					Padding:      nsgocore.All(2),
					CornerRadius: 8,
					Background:   p.surf2,
					Gap:          2,
				},
				Children: []nsgocore.Node{
					optBtn("settings-cols-2", tr.T("mobile.settingsCols2"), is2, 410),
					optBtn("settings-cols-3", tr.T("mobile.settingsCols3"), !is2, 270),
				},
			}
		})

		return nsgocore.View{
			TestID: "settings-surface",
			Style:  ui.FillRest,
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{Background: resolveMobilePalette(colors).bg}
			},
			Children: []nsgocore.Node{
				mobileSettingsNavBar(colors, "mobile-settings-back", tr.T("settings.title"), func() {
					mobileCat.Set("")
				}, tr.T("mobile.settingsAppearance"), nil),
				ui.ScrollView{
					Style:        ui.FillRest,
					ContentStyle: nsgocore.Style{Padding: nsgocore.Edges{Top: 10, Left: 16, Right: 16, Bottom: 24}, Gap: 20},
					Children: []nsgocore.Node{
						mobileSettingsGroup(colors, tr.T("mobile.settingsAppearanceMode"), []nsgocore.Node{
							nsgocore.View{
								Style: nsgocore.Style{Padding: nsgocore.All(12), Gap: 10},
								Children: []nsgocore.Node{
									themeSeg,
									nsgocore.Text{
										Content: tr.T("mobile.settingsAppearanceModeDesc"),
										Style:   nsgocore.Style{FontSize: 12, LineHeight: 17, Color: p.fg3},
									},
								},
							},
						}, 14),
						mobileSettingsGroup(colors, tr.T("mobile.settingsGalleryDisplay"), []nsgocore.Node{
							mobileSettingsControlRow(colors, tr.T("mobile.settingsGridColumns"), tr.T("mobile.settingsGridColumnsDesc"), colsSeg),
							mobileSettingsControlRow(colors, tr.T("contextMenu.showName"), tr.T("mobile.settingsShowNamesDesc"),
								appSwitch(cx, host, ws, "settings-show-names", func() bool { return host.prefs.Get().ShowNames }, func(v bool) {
									updateSettingsPrefs(host, ws, func(pf *Prefs) { pf.ShowNames = v })
								}),
							),
							mobileSettingsControlRow(colors, tr.T("mobile.settingsVariantDisplay"), tr.T("mobile.settingsVariantDisplayDesc"),
								appui.StyledSelect(cx, appui.SelectSpec[string]{
									TestID: "settings-variant-display",
									Value:  func() string { return host.prefs.Get().VariantDisplayMode },
									Options: []ui.Option[string]{
										{Value: "stacked", Label: tr.T("mobile.settingsVariantStacked")},
										{Value: "flat", Label: tr.T("mobile.settingsVariantFlat")},
									},
									OnChange: func(v string) {
										updateSettingsPrefs(host, ws, func(pf *Prefs) { pf.VariantDisplayMode = v })
									},
								}),
							),
							mobileSettingsControlRow(colors, tr.T("mobile.settingsFolderStyle"), tr.T("mobile.settingsFolderStyleDesc"),
								appui.StyledSelect(cx, appui.SelectSpec[string]{
									TestID: "settings-folder-style",
									Value:  func() string { return host.prefs.Get().FolderStyleMode },
									Options: []ui.Option[string]{
										{Value: FolderStyleSimple, Label: tr.T("settings.appearance.folderStyleSimple")},
										{Value: FolderStyleRefined, Label: tr.T("settings.appearance.folderStyleRefined")},
									},
									OnChange: func(v string) {
										updateSettingsPrefs(host, ws, func(pf *Prefs) { pf.FolderStyleMode = v })
									},
								}),
							),
						}, 14),
						mobileSettingsGroup(colors, tr.T("mobile.settingsInteractionLang"), []nsgocore.Node{
							mobileSettingsControlRow(colors, tr.T("mobile.settingsHaptics"), tr.T("mobile.settingsHapticsDesc"),
								appSwitch(cx, host, ws, "settings-touch-gestures", func() bool { return host.prefs.Get().EnableTouchGestures }, func(v bool) {
									updateSettingsPrefs(host, ws, func(pf *Prefs) { pf.EnableTouchGestures = v })
								}),
							),
							mobileSettingsControlRow(colors, tr.T("mobile.settingsMotion"), tr.T("mobile.settingsMotionDesc"),
								appui.StyledSelect(cx, appui.SelectSpec[string]{
									TestID: "settings-motion-mode",
									Value:  func() string { return host.prefs.Get().MotionMode },
									Options: []ui.Option[string]{
										{Value: MotionDefault, Label: tr.T("settings.appearance.motionDefault")},
										{Value: MotionEnabled, Label: tr.T("settings.appearance.motionEnabled")},
										{Value: MotionReduced, Label: tr.T("settings.appearance.motionReduced")},
									},
									OnChange: func(v string) {
										updateSettingsPrefs(host, ws, func(pf *Prefs) { pf.MotionMode = v })
									},
								}),
							),
							mobileSettingsControlRow(colors, tr.T("mobile.settingsLanguage"), "",
								appui.StyledSelect(cx, appui.SelectSpec[string]{
									TestID: "settings-language",
									Value: func() string {
										if params.Lang != nil {
											return params.Lang.Get()
										}
										return "system"
									},
									Options: []ui.Option[string]{
										{Value: "system", Label: tr.T("settings.languageSystem")},
										{Value: "en", Label: tr.T("settings.language.en")},
										{Value: "zh-CN", Label: tr.T("settings.language.zh")},
									},
									OnChange: func(v string) {
										if params.Lang != nil {
											params.Lang.Set(v)
										}
										if svc != nil {
											_ = svc.SetLanguage(v)
										}
									},
								}),
							),
						}, 14),
					},
				},
			},
		}
	}

	renderDevices := func(cx *nsgocore.Scope) nsgocore.Node {
		p := resolveMobilePalette(colors)
		peerState := newPeerViewState(cx, host, ws)
		svc := peerState.svc

		triggerPair := func() {
			if host != nil && host.PeerEnv().Scanner != nil {
				host.PeerEnv().Scanner.Scan(func(payload string, cancelled bool, err error) {
					peerState.postUI(func() {
						if err == nil && !cancelled && payload != "" {
							peerState.pairAndSave(payload, "")
						}
					})
				})
				return
			}
			if ws != nil {
				ws.PopMobilePage()
				if ws.peersOpen != nil {
					ws.peersOpen.Set(true)
				}
			}
		}

		remotePeer := (*struct {
			name string
			url  string
		})(nil)
		if ws != nil && ws.IsRemote() {
			if rp := ws.RemotePeer(); rp != nil {
				name := rp.Name
				if name == "" {
					name = rp.LibraryName
				}
				if name == "" {
					name = rp.BaseURL
				}
				remotePeer = &struct {
					name string
					url  string
				}{name: name, url: strings.TrimPrefix(strings.TrimPrefix(rp.BaseURL, "http://"), "https://")}
			}
		}

		var heroCard nsgocore.Node
		if remotePeer != nil {
			ink := nsgocore.RGB(0x111111)
			mutedInk := nsgocore.RGBA(0x111111, 0.65)
			itemCount := "0"
			if ws != nil && ws.stats != nil {
				if st := ws.stats.Get(); st != nil {
					itemCount = formatMobileCount(st.Total)
				}
			}
			metric := func(k, v string) nsgocore.Node {
				return nsgocore.View{
					Style: nsgocore.Style{FlexGrow: 1, FlexBasis: nsgocore.Pt(0), Gap: 2},
					Children: []nsgocore.Node{
						nsgocore.Text{Content: k, Style: nsgocore.Style{FontSize: 11, Color: mutedInk}},
						nsgocore.Text{Content: v, Style: nsgocore.Style{FontSize: 13.5, FontWeight: ui.Bold, Color: ink}},
					},
				}
			}
			heroCard = nsgocore.View{
				TestID: "mobile-devices-hero",
				Style: nsgocore.Style{
					Padding:      nsgocore.All(16),
					CornerRadius: 18,
					Background:   p.cardMint,
					Gap:          12,
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 12},
						Children: []nsgocore.Node{
							nsgocore.View{
								Style: nsgocore.Style{
									Width:          nsgocore.Pt(44),
									Height:         nsgocore.Pt(44),
									CornerRadius:   14,
									Background:     nsgocore.RGB(0x141416),
									AlignItems:     nsgocore.AlignCenter,
									JustifyContent: nsgocore.JustifyCenter,
									FlexShrink:     nsgocore.NoShrink,
								},
								Children: []nsgocore.Node{
									icons.Static(icons.Monitor(), 22, nsgocore.RGB(0xFFFFFF)),
								},
							},
							nsgocore.View{
								Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0), Gap: 2},
								Children: []nsgocore.Node{
									nsgocore.Text{Content: remotePeer.name, MaxLines: 1, Style: nsgocore.Style{FontSize: 16, FontWeight: ui.Bold, Color: ink}},
									nsgocore.Text{Content: fmt.Sprintf("%s · %s", remotePeer.url, tr.T("mobile.settingsPeerLan")), MaxLines: 1, Style: nsgocore.Style{FontSize: 12, Color: mutedInk}},
								},
							},
							nsgocore.View{
								Style: nsgocore.Style{
									Direction:    nsgocore.Row,
									AlignItems:   nsgocore.AlignCenter,
									Gap:          5,
									Height:       nsgocore.Pt(24),
									Padding:      nsgocore.Symmetric(0, 10),
									CornerRadius: 999,
									Background:   nsgocore.RGBA(0x111111, 0.10),
								},
								Children: []nsgocore.Node{
									nsgocore.View{Style: nsgocore.Style{Width: nsgocore.Pt(6), Height: nsgocore.Pt(6), CornerRadius: 999, Background: nsgocore.RGB(0x16A34A)}},
									nsgocore.Text{Content: tr.T("mobile.settingsConnected"), Style: nsgocore.Style{FontSize: 11.5, FontWeight: ui.Semibold, Color: ink}},
								},
							},
						},
					},
					nsgocore.View{
						Style: nsgocore.Style{
							Direction:   nsgocore.Row,
							Gap:         8,
							Padding:     nsgocore.Edges{Top: 10},
							Borders:     nsgocore.Edges{Top: 0.5},
							BorderColor: nsgocore.RGBA(0x111111, 0.12),
						},
						Children: []nsgocore.Node{
							metric(tr.T("mobile.settingsPeerMetricStatus"), tr.T("mobile.settingsPeerOnline")),
							metric(tr.T("mobile.settingsPeerMetricItems"), itemCount),
							metric(tr.T("mobile.settingsPeerMetricMode"), tr.T("mobile.settingsPeerModeRemote")),
						},
					},
				},
			}
		} else {
			heroCard = nsgocore.View{
				TestID: "mobile-devices-hero",
				Style: nsgocore.Style{
					Padding:      nsgocore.All(16),
					CornerRadius: 18,
					BorderWidth:  0.5,
					Direction:    nsgocore.Row,
					AlignItems:   nsgocore.AlignCenter,
					Gap:          12,
				},
				StyleFunc: func() nsgocore.Style {
					p := resolveMobilePalette(colors)
					bg := colors.Surface()
					if !p.dark {
						bg = nsgocore.RGB(0xFFFFFF)
					}
					return nsgocore.Style{Background: bg, BorderColor: p.borderSubtle}
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{
							Width:          nsgocore.Pt(44),
							Height:         nsgocore.Pt(44),
							CornerRadius:   14,
							Background:     p.surf2,
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifyCenter,
							FlexShrink:     nsgocore.NoShrink,
						},
						Children: []nsgocore.Node{
							icons.Static(icons.Monitor(), 22, p.fg2),
						},
					},
					nsgocore.View{
						Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0), Gap: 2},
						Children: []nsgocore.Node{
							nsgocore.Text{Content: tr.T("mobile.settingsNoPeer"), Style: nsgocore.Style{FontSize: 15, FontWeight: ui.Semibold, Color: p.fg1}},
							nsgocore.Text{Content: tr.T("mobile.settingsNoPeerDesc"), Style: nsgocore.Style{FontSize: 12, Color: p.fg3}},
						},
					},
				},
			}
		}

		var pairedRows []nsgocore.Node
		if host != nil && host.PeerStore() != nil {
			saved := host.PeerStore().List()
			var curPeerID string
			if ws != nil {
				if rp := ws.RemotePeer(); rp != nil {
					curPeerID = rp.ID
				}
			}
			for _, rec := range saved {
				r := rec
				isAct := curPeerID != "" && r.ID == curPeerID
				statusLabel := tr.T("mobile.settingsPeerOffline")
				if isAct {
					statusLabel = tr.T("mobile.settingsPeerOnline")
				}
				name := r.Name
				if name == "" {
					name = r.BaseURL
				}
				pairedRows = append(pairedRows, nsgocore.View{
					Role: nsgocore.RoleButton,
					Style: nsgocore.Style{
						Direction:  nsgocore.Row,
						AlignItems: nsgocore.AlignCenter,
						Gap:        12,
						MinHeight:  nsgocore.Pt(52),
						Padding:    nsgocore.Symmetric(10, 14),
						Pressed:    &nsgocore.Style{Background: p.surf2},
					},
					OnPress: func(nsgocore.PressEvent) {
						if ws == nil {
							return
						}
						if isAct {
							ws.DisconnectRemotePeer()
						} else {
							ws.ConnectRemotePeer(r)
						}
						peerState.bump()
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							Style: nsgocore.Style{
								Width:          nsgocore.Pt(32),
								Height:         nsgocore.Pt(32),
								CornerRadius:   9,
								Background:     p.surf2,
								AlignItems:     nsgocore.AlignCenter,
								JustifyContent: nsgocore.JustifyCenter,
								FlexShrink:     nsgocore.NoShrink,
							},
							Children: []nsgocore.Node{
								icons.Static(icons.Monitor(), 17, p.fg1),
							},
						},
						nsgocore.View{
							Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0), Gap: 2},
							Children: []nsgocore.Node{
								nsgocore.Text{Content: name, MaxLines: 1, Style: nsgocore.Style{FontSize: 14.5, FontWeight: ui.Medium, Color: p.fg1}},
								nsgocore.Text{Content: strings.TrimPrefix(strings.TrimPrefix(r.BaseURL, "http://"), "https://"), MaxLines: 1, Style: nsgocore.Style{FontSize: 12, Color: p.fg3}},
							},
						},
						nsgocore.Text{Content: statusLabel, Style: nsgocore.Style{FontSize: 12.5, Color: p.fg3}},
					},
				})
			}
		}
		if len(pairedRows) == 0 {
			pairedRows = append(pairedRows, nsgocore.View{
				Style: nsgocore.Style{Padding: nsgocore.Symmetric(14, 14)},
				Children: []nsgocore.Node{
					nsgocore.Text{Content: tr.T("mobile.settingsNoPairedDevices"), Style: nsgocore.Style{FontSize: 13, Color: p.fg3}},
				},
			})
		}

		rightScan := nsgocore.View{
			TestID: "mobile-devices-scan-top",
			Role:   nsgocore.RoleButton,
			Style: nsgocore.Style{
				Height:         nsgocore.Pt(32),
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				Padding:        nsgocore.Edges{Right: 4},
				Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.65)},
			},
			OnPress: func(nsgocore.PressEvent) { triggerPair() },
			Children: []nsgocore.Node{
				nsgocore.Text{Content: tr.T("mobile.settingsScan"), Style: nsgocore.Style{FontSize: 14.5, FontWeight: ui.Medium, Color: p.accent}},
			},
		}

		ctaLabel := tr.T("mobile.settingsPairConnectBtn")
		if host != nil && host.PeerEnv().Scanner != nil {
			ctaLabel = tr.T("mobile.settingsPairNewDevice")
		}

		return nsgocore.View{
			TestID: "settings-surface",
			Style:  ui.FillRest,
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{Background: resolveMobilePalette(colors).bg}
			},
			Children: []nsgocore.Node{
				mobileSettingsNavBar(colors, "mobile-settings-back", tr.T("settings.title"), func() {
					mobileCat.Set("")
				}, tr.T("mobile.settingsDevices"), rightScan),
				ui.ScrollView{
					Style:        ui.FillRest,
					ContentStyle: nsgocore.Style{Padding: nsgocore.Edges{Top: 10, Left: 16, Right: 16, Bottom: 16}, Gap: 18},
					Children: []nsgocore.Node{
						heroCard,
						mobileSettingsGroup(colors, tr.T("mobile.settingsPairedDevices"), pairedRows, 14),
						mobileSettingsGroup(colors, tr.T("mobile.settingsSyncPrefs"), []nsgocore.Node{
							mobileSettingsControlRow(colors, tr.T("mobile.settingsPeerServer"), tr.T("mobile.settingsPeerServerDesc"),
								appSwitch(cx, host, ws, "settings-mobile-enabled", func() bool {
									_ = peerState.revSig.Get()
									if svc == nil {
										return false
									}
									st, err := svc.GetMobileServerStatus()
									return err == nil && st != nil && st.Enabled
								}, func(v bool) {
									if svc != nil {
										_ = svc.SetMobileServerEnabled(v)
										peerState.bump()
									}
								}),
							),
							mobileSettingsControlRow(colors, tr.T("mobile.settingsShareNotify"), tr.T("mobile.settingsShareNotifyDesc"),
								appSwitch(cx, host, ws, "settings-mobile-share-notify", func() bool {
									_ = peerState.revSig.Get()
									return svc != nil && svc.IsMobileShareNotifyEnabled()
								}, func(v bool) {
									if svc != nil {
										_ = svc.SetMobileShareNotifyEnabled(v)
										peerState.bump()
									}
								}),
							),
							mobileSettingsNavRow(colors, "mobile-devices-manual-row", nsgocore.RGB(0x16A34A), icons.ScanQrCode, tr.T("mobile.settingsManualPair"), nil, func() {
								openCat("mobile-advanced")
							}),
						}, 14),
					},
				},
				nsgocore.View{
					Style: nsgocore.Style{Padding: nsgocore.Edges{Top: 6, Left: 16, Right: 16, Bottom: 12}, FlexShrink: nsgocore.NoShrink},
					Children: []nsgocore.Node{
						nsgocore.View{
							TestID: "mobile-devices-pair-cta",
							Role:   nsgocore.RoleButton,
							Style: nsgocore.Style{
								Height:         nsgocore.Pt(48),
								CornerRadius:   999,
								Background:     p.btnPrimaryBg,
								Direction:      nsgocore.Row,
								AlignItems:     nsgocore.AlignCenter,
								JustifyContent: nsgocore.JustifyCenter,
								Gap:            8,
								Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.84)},
							},
							OnPress: func(nsgocore.PressEvent) { triggerPair() },
							Children: []nsgocore.Node{
								icons.Static(icons.ScanQrCode(), 17, p.btnPrimaryFg),
								nsgocore.Text{Content: ctaLabel, Style: nsgocore.Style{FontSize: 14.5, FontWeight: ui.Semibold, Color: p.btnPrimaryFg}},
							},
						},
					},
				},
			},
		}
	}

	renderStorage := func(cx *nsgocore.Scope) nsgocore.Node {
		p := resolveMobilePalette(colors)
		svc := host.svc
		br := storageSig.Get()
		origBytes := br.originals
		thumbBytes := br.thumbs
		idxBytes := br.indexData
		totalBytes := origBytes + thumbBytes + idxBytes
		if !br.ready && ws != nil && ws.stats != nil {
			if st := ws.stats.Get(); st != nil && st.TotalSize > 0 {
				origBytes = st.TotalSize
				totalBytes = st.TotalSize
			}
		}

		origPct, thumbPct, idxPct := float32(0), float32(0), float32(0)
		if totalBytes > 0 {
			origPct = float32(origBytes) / float32(totalBytes)
			thumbPct = float32(thumbBytes) / float32(totalBytes)
			idxPct = float32(idxBytes) / float32(totalBytes)
		}

		legendItem := func(dot nsgocore.Color, label, val string) nsgocore.Node {
			return nsgocore.View{
				Style: nsgocore.Style{FlexGrow: 1, FlexBasis: nsgocore.Pt(0), Gap: 2},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
						Children: []nsgocore.Node{
							nsgocore.View{Style: nsgocore.Style{Width: nsgocore.Pt(8), Height: nsgocore.Pt(8), CornerRadius: 999, Background: dot}},
							nsgocore.Text{Content: label, Style: nsgocore.Style{FontSize: 11.5, Color: p.fg3}},
						},
					},
					nsgocore.Text{
						Content: val,
						Style:   nsgocore.Style{FontSize: 13.5, FontWeight: ui.Semibold, Color: p.fg1, Padding: nsgocore.Edges{Left: 14}},
					},
				},
			}
		}

		origColor := nsgocore.RGB(0x111111)
		if p.dark {
			origColor = nsgocore.RGB(0xE4E4E7)
		}

		var barKids []nsgocore.Node
		if origPct > 0 {
			barKids = append(barKids, nsgocore.View{Style: nsgocore.Style{FlexGrow: origPct, Height: nsgocore.Pct(100), Background: origColor}})
		}
		if thumbPct > 0 {
			barKids = append(barKids, nsgocore.View{Style: nsgocore.Style{FlexGrow: thumbPct, Height: nsgocore.Pct(100), Background: p.accent}})
		}
		if idxPct > 0 {
			barKids = append(barKids, nsgocore.View{Style: nsgocore.Style{FlexGrow: idxPct, Height: nsgocore.Pct(100), Background: p.liveGreen}})
		}

		clearLabel := tr.T("mobile.settingsClearCache")
		if thumbBytes > 0 {
			clearLabel = tr.Tf("mobile.settingsClearCacheSize", map[string]any{"size": appui.FormatBytes(thumbBytes)})
		}

		return nsgocore.View{
			TestID: "settings-surface",
			Style:  ui.FillRest,
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{Background: resolveMobilePalette(colors).bg}
			},
			Children: []nsgocore.Node{
				mobileSettingsNavBar(colors, "mobile-settings-back", tr.T("settings.title"), func() {
					mobileCat.Set("")
				}, tr.T("mobile.settingsStorage"), nil),
				ui.ScrollView{
					Style:        ui.FillRest,
					ContentStyle: nsgocore.Style{Padding: nsgocore.Edges{Top: 10, Left: 16, Right: 16, Bottom: 24}, Gap: 18},
					Children: []nsgocore.Node{
						nsgocore.View{
							TestID: "mobile-storage-card",
							Style: nsgocore.Style{
								Padding:      nsgocore.All(16),
								CornerRadius: 16,
								BorderWidth:  0.5,
								Gap:          14,
							},
							StyleFunc: func() nsgocore.Style {
								p := resolveMobilePalette(colors)
								bg := colors.Surface()
								if !p.dark {
									bg = nsgocore.RGB(0xFFFFFF)
								}
								return nsgocore.Style{Background: bg, BorderColor: p.borderSubtle}
							},
							Children: []nsgocore.Node{
								nsgocore.View{
									Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignBaseline, JustifyContent: nsgocore.JustifySpaceBetween},
									Children: []nsgocore.Node{
										nsgocore.Text{Content: appui.FormatBytes(totalBytes), Style: nsgocore.Style{FontSize: 28, FontWeight: ui.Bold, Color: p.fg1}},
										nsgocore.Text{Content: tr.T("mobile.settingsStorageMeasured"), Style: nsgocore.Style{FontSize: 12.5, Color: p.fg3}},
									},
								},
								nsgocore.View{
									Style: nsgocore.Style{
										Direction:    nsgocore.Row,
										Height:       nsgocore.Pt(12),
										CornerRadius: 999,
										Background:   p.surf2,
										Gap:          2,
										Overflow:     nsgocore.Hidden,
									},
									Children: barKids,
								},
								nsgocore.View{
									Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 8},
									Children: []nsgocore.Node{
										legendItem(origColor, tr.T("mobile.settingsStorageOriginals"), appui.FormatBytes(origBytes)),
										legendItem(p.accent, tr.T("mobile.settingsStorageThumbs"), appui.FormatBytes(thumbBytes)),
										legendItem(p.liveGreen, tr.T("mobile.settingsStorageIndex"), appui.FormatBytes(idxBytes)),
									},
								},
							},
						},
						mobileSettingsGroup(colors, tr.T("mobile.settingsCachePolicy"), []nsgocore.Node{
							mobileSettingsControlRow(colors, tr.T("mobile.settingsThumbLimit"), tr.T("mobile.settingsThumbLimitDesc"),
								appui.StyledSelect(cx, appui.SelectSpec[int]{
									TestID: "settings-perf-thumb-cache-mb",
									Value:  func() int { return host.prefs.Get().PerfThumbCacheMB },
									Options: []ui.Option[int]{
										{Value: 16, Label: "16 MB"},
										{Value: 32, Label: "32 MB"},
										{Value: 64, Label: "64 MB"},
										{Value: 128, Label: "128 MB"},
										{Value: 256, Label: "256 MB"},
										{Value: 512, Label: "512 MB"},
									},
									OnChange: func(v int) {
										updateSettingsPrefs(host, ws, func(pf *Prefs) {
											pf.PerfThumbCacheMB = v
											pf.PerfProfile = detectPerfProfile(*pf)
										})
									},
								}),
							),
							mobileSettingsControlRow(colors, tr.T("mobile.settingsIdleTrim"), tr.T("mobile.settingsIdleTrimDesc"),
								appSwitch(cx, host, ws, "settings-perf-idle-cache-trim", func() bool { return host.prefs.Get().PerfIdleCacheTrim }, func(v bool) {
									updateSettingsPrefs(host, ws, func(pf *Prefs) {
										pf.PerfIdleCacheTrim = v
										pf.PerfProfile = detectPerfProfile(*pf)
									})
								}),
							),
							mobileSettingsControlRow(colors, tr.T("settings.perfScrollPlaceholder.title"), tr.T("settings.perfScrollPlaceholder.description"),
								appSwitch(cx, host, ws, "settings-perf-scroll-placeholder", func() bool { return host.prefs.Get().PerfScrollPlaceholder }, func(v bool) {
									updateSettingsPrefs(host, ws, func(pf *Prefs) {
										pf.PerfScrollPlaceholder = v
										pf.PerfProfile = detectPerfProfile(*pf)
									})
								}),
							),
							mobileSettingsControlRow(colors, tr.T("settings.perfScrollPlaceholderStyle.title"), tr.T("settings.perfScrollPlaceholderStyle.description"),
								appui.StyledSelect(cx, appui.SelectSpec[string]{
									TestID: "settings-perf-scroll-placeholder-style",
									Value:  func() string { return host.prefs.Get().PerfScrollPlaceholderStyle },
									Options: []ui.Option[string]{
										{Value: ScrollPlaceholderDominant, Label: tr.T("settings.perfScrollPlaceholderStyle.dominant")},
										{Value: ScrollPlaceholderSkeleton, Label: tr.T("settings.perfScrollPlaceholderStyle.skeleton")},
									},
									OnChange: func(v string) {
										updateSettingsPrefs(host, ws, func(pf *Prefs) {
											pf.PerfScrollPlaceholderStyle = v
										})
									},
								}),
							),
						}, 14),
						mobileSettingsGroup(colors, tr.T("mobile.settingsMaintenance"), []nsgocore.Node{
							mobileSettingsNavRow(colors, "settings-open-userdata", nsgocore.RGB(0x52525B), icons.FolderOpen, tr.T("mobile.settingsOpenDataDir"), nil, func() {
								if svc != nil {
									_ = svc.OpenUserDataFolder()
								}
							}),
							mobileSettingsNavRow(colors, "settings-open-plugins-data", nsgocore.RGB(0x7C3AED), icons.Sparkles, tr.T("mobile.settingsOpenPluginsDir"), nil, func() {
								if svc != nil {
									_ = svc.OpenPluginsFolder()
								}
							}),
						}, 52),
						nsgocore.View{
							TestID: "mobile-storage-clear-cache",
							Role:   nsgocore.RoleButton,
							Style: nsgocore.Style{
								Height:         nsgocore.Pt(44),
								CornerRadius:   12,
								BorderWidth:    0.5,
								AlignItems:     nsgocore.AlignCenter,
								JustifyContent: nsgocore.JustifyCenter,
								Pressed:        &nsgocore.Style{Opacity: nsgocore.Alpha(0.7)},
							},
							StyleFunc: func() nsgocore.Style {
								p := resolveMobilePalette(colors)
								bg := colors.Surface()
								if !p.dark {
									bg = nsgocore.RGB(0xFFFFFF)
								}
								return nsgocore.Style{Background: bg, BorderColor: p.borderSubtle}
							},
							OnPress: func(nsgocore.PressEvent) {
								if ws != nil {
									ws.thumbPathMu.Lock()
									ws.thumbPathCache = nil
									ws.thumbPathMu.Unlock()
								}
								runtime.GC()
								if ws != nil {
									ws.Toast(ui.ToastSuccess, tr.T("mobile.settingsCacheCleared"))
								}
								triggerStorageMeasure()
							},
							Children: []nsgocore.Node{
								nsgocore.Text{Content: clearLabel, Style: nsgocore.Style{FontSize: 14.5, FontWeight: ui.Semibold, Color: p.danger}},
							},
						},
					},
				},
			},
		}
	}

	renderFallbackCategory := func(cx *nsgocore.Scope, catID string) nsgocore.Node {
		narrowSettings, hideSettingsHeading := (mobileLayout{}).SettingsOptions(host)
		title := tr.T("settings.title")
		leftLabel := tr.T("settings.title")
		onBack := func() { mobileCat.Set("") }
		if params.Subpage != nil {
			title = params.Subpage.Title
			leftLabel = params.Subpage.ParentTitle
			if leftLabel == "" {
				leftLabel = tr.T("common.back")
			}
			onBack = params.Subpage.OnBack
		} else {
			for _, cat := range params.Categories {
				if cat.ID == catID {
					title = cat.Title
					break
				}
			}
		}
		targetCat := catID
		if catID == "mobile-advanced" {
			targetCat = "mobile"
			onBack = func() { mobileCat.Set("mobile") }
			title = tr.T("mobile.settingsManualPair")
		}
		if params.Category != nil && params.Category.Get() != targetCat {
			params.Category.Set(targetCat)
		}
		backID := "mobile-settings-back"
		if params.Subpage != nil && params.Subpage.BackTestID != "" {
			backID = params.Subpage.BackTestID
		}
		return nsgocore.View{
			TestID: "settings-surface",
			Style:  ui.FillRest,
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{Background: resolveMobilePalette(colors).bg}
			},
			Children: []nsgocore.Node{
				mobileSettingsNavBar(colors, backID, leftLabel, onBack, title, nil),
				ui.Settings{
					TestID:            "settings-category-surface",
					Title:             title,
					SearchLabel:       tr.T("common.search"),
					SearchPlaceholder: tr.T("settings.search"),
					ResultsTitle:      tr.T("common.search"),
					EmptyText:         tr.T("contextMenu.noResults"),
					Categories:        params.Categories,
					Category:          params.Category,
					Query:             params.Query,
					Narrow:            narrowSettings,
					HideHeading:       hideSettingsHeading,
				},
			},
		}
	}

	children := []nsgocore.Node{
		nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
			if host != nil && host.themeVer != nil {
				_ = host.themeVer.Get()
			}
			cat := mobileCat.Get()
			switch cat {
			case "":
				return renderRoot(cx)
			case "appearance":
				return renderAppearance(cx)
			case "mobile":
				return renderDevices(cx)
			case "data":
				return renderStorage(cx)
			default:
				return renderFallbackCategory(cx, cat)
			}
		}),
	}
	children = append(children, params.Dialogs...)

	return nsgocore.View{
		TestID: "settings-view",
		Style:  ui.FillRest,
		StyleFunc: func() nsgocore.Style {
			st := nsgocore.Style{Background: resolveMobilePalette(colors).bg}
			if params.Subpage != nil {
				st = st.Merge(params.SubpageBack.PageStyle(cx))
			}
			return st
		},
		Children: children,
	}
}
