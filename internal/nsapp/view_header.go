package nsapp

import (
	"fmt"
	"strings"

	"github.com/owocc/bowerbird/shared/uikit"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderHeader(cx *nsgocore.Scope, host *Host, ws *Workspace) []nsgocore.Node {
	return []nsgocore.Node{
		nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
			if host != nil && host.langVer != nil {
				_ = host.langVer.Get()
			}
			tr := host.Translator()
			colors := ui.ColorsOf(cx)
			return nsgocore.View{
				Style: nsgocore.Style{
					Direction:  nsgocore.Row,
					AlignItems: nsgocore.AlignCenter,
					Gap:        6,
					FlexGrow:   1,
					FlexShrink: 1,
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						TestID: "header-nav-group",
						Style: nsgocore.Style{
							Direction:  nsgocore.Row,
							AlignItems: nsgocore.AlignCenter,
						},
						StyleFunc: func() nsgocore.Style {
							if liquidGlassEnabled(cx, host, ws) {
								return glassCapsuleStyle(cx, 12, true).Merge(nsgocore.Style{
									Padding: nsgocore.Symmetric(1, 2),
								})
							}
							return nsgocore.Style{}
						},
						Children: []nsgocore.Node{
							ui.IconButton{
								TestID:   "header-back",
								Icon:     lucide.ChevronLeft,
								Label:    tr.T("common.back"),
								Variant:  ui.IconButtonGhost,
								Disabled: func() bool { return !ws.CanGoBack() },
								OnPress:  func() { ws.GoHistory(-1) },
							},
							ui.IconButton{
								TestID:   "header-forward",
								Icon:     lucide.ChevronRight,
								Label:    tr.T("common.forward"),
								Variant:  ui.IconButtonGhost,
								Disabled: func() bool { return !ws.CanGoForward() },
								OnPress:  func() { ws.GoHistory(1) },
							},
						},
					},
					nsgocore.View{
						Style: nsgocore.Style{Width: nsgocore.Pt(92)},
						Children: []nsgocore.Node{
							ui.Slider{
								TestID: "header-zoom",
								Label:  tr.T("header.zoomIn"),
								Min:    minGalleryRowHeight,
								Max:    maxGalleryRowHeight,
								Step:   10,
								Value:  func() float64 { return ws.prefs.Get().RowHeight },
								OnChange: func(v float64) {
									ws.SavePrefs(func(p *Prefs) { p.RowHeight = v })
								},
							},
						},
					},
					nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}},
					nsgocore.Show{
						When: func() bool { return ws.nav.Get() == NavFolder && ws.folderID.Get() != "" },
						Then: func(*nsgocore.Scope) nsgocore.Node {
							return ui.Textf(func() string {
								if f, ok := ws.FolderIndex().ByID[ws.folderID.Get()]; ok {
									return f.Name
								}
								return ""
							}, 13, ui.Semibold, colors.Text)
						},
					},
					ui.Input{
						TestID:      "header-search",
						Ref:         ws.searchRef,
						Placeholder: tr.T("header.searchPlaceholder"),
						Value:       ws.searchQuery.Get,
						OnChange:    ws.SetSearch,
						OnSubmit:    ws.SetSearch,
						Style:       nsgocore.Style{Width: nsgocore.Pt(210), FlexShrink: 1},
						StyleFunc: func() nsgocore.Style {
							if liquidGlassEnabled(cx, host, ws) {
								return glassCapsuleStyle(cx, 14, false)
							}
							return nsgocore.Style{}
						},
					},
					ui.Textf(func() string {
						return fmt.Sprintf("%d", ws.totalCount.Get())
					}, 12, ui.Regular, colors.Muted),
					nsgocore.Show{
						When: func() bool { return strings.TrimSpace(ws.searchQuery.Get()) != "" },
						Then: func(*nsgocore.Scope) nsgocore.Node {
							return ui.IconButton{
								TestID:  "header-clear-search",
								Icon:    lucide.X,
								Label:   tr.T("header.clearFilters"),
								Variant: ui.IconButtonGhost,
								Size:    24,
								OnPress: func() { ws.SetSearch("") },
							}
						},
					},
				},
			}
		}),
	}
}

func renderHeaderActions(cx *nsgocore.Scope, host *Host, ws *Workspace) []nsgocore.Node {
	return []nsgocore.Node{
		nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
			if host != nil && host.langVer != nil {
				_ = host.langVer.Get()
			}
			tr := host.Translator()
			colors := ui.ColorsOf(cx)

			layoutBtn := func(mode, testID, label string, icon func() *nsgocore.SVG) nsgocore.Node {
				isActive := func() bool {
					m := ws.prefs.Get().LayoutMode
					if m == "" {
						m = "justified"
					}
					return m == mode
				}
				return nsgocore.View{
					TestID:  testID,
					Label:   label,
					Role:    nsgocore.RoleButton,
					OnPress: func(nsgocore.PressEvent) { ws.SavePrefs(func(p *Prefs) { p.LayoutMode = mode }) },
					Style: nsgocore.Style{
						Width:          nsgocore.Pt(26),
						Height:         nsgocore.Pt(24),
						CornerRadius:   6,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
					},
					StyleFunc: func() nsgocore.Style {
						if isActive() {
							if liquidGlassEnabled(cx, host, ws) {
								return nsgocore.Style{
									Background:  ui.Alpha(colors.Surface(), 0.72),
									BorderColor: nsgocore.Transparent,
								}
							}
							return nsgocore.Style{
								BorderWidth: 1,
								Background:  colors.Surface(),
								BorderColor: colors.Border(),
							}
						}
						return nsgocore.Style{
							Background:  nsgocore.Transparent,
							BorderColor: nsgocore.Transparent,
							Hover:       &nsgocore.Style{Background: colors.Hover()},
						}
					},
					Children: []nsgocore.Node{
						ui.Icon(icon, 13, func() nsgocore.Color {
							if isActive() {
								return colors.Accent()
							}
							return colors.Muted()
						}),
					},
				}
			}

			layoutSwitcher := nsgocore.View{
				TestID: "header-layout-switcher",
				Style: nsgocore.Style{
					Direction:    nsgocore.Row,
					AlignItems:   nsgocore.AlignCenter,
					Gap:          2,
					Padding:      nsgocore.All(2),
					CornerRadius: 8,
					BorderWidth:  1,
				},
				StyleFunc: func() nsgocore.Style {
					if liquidGlassEnabled(cx, host, ws) {
						return glassCapsuleStyle(cx, 12, true)
					}
					return nsgocore.Style{
						Background:  colors.Inset(),
						BorderColor: colors.Border(),
					}
				},
				Children: []nsgocore.Node{
					layoutBtn("justified", "header-layout-justified", tr.T("contextMenu.layoutJustified"), lucide.Columns3),
					layoutBtn("grid", "header-layout-grid", tr.T("contextMenu.layoutGrid"), lucide.LayoutGrid),
					layoutBtn("list", "header-layout-list", tr.T("contextMenu.layoutList"), lucide.List),
				},
			}

			return nsgocore.View{
				Style: nsgocore.Style{
					Direction:  nsgocore.Row,
					AlignItems: nsgocore.AlignCenter,
					Gap:        6,
				},
				Children: []nsgocore.Node{
					layoutSwitcher,
					nsgocore.Show{
						When: func() bool { return ws.nav.Get() == NavTrash },
						Then: func(*nsgocore.Scope) nsgocore.Node {
							return ui.Button{
								TestID:  "header-empty-trash",
								Text:    tr.T("workspace.emptyTrash"),
								Icon:    lucide.Trash,
								Variant: ui.ButtonDanger,
								Size:    ui.SizeSmall,
								OnPress: func() { ws.emptyTrashAlertOpen.Set(true) },
							}
						},
					},
					ui.IconButton{
						TestID:  "header-refresh-btn",
						Icon:    lucide.RefreshCw,
						Label:   tr.T("logs.refresh"),
						Variant: ui.IconButtonGhost,
						OnPress: func() {
							ws.RefreshAll()
							ws.Toast(ui.ToastInfo, uikit.FormatBytes(ws.totalSize.Get()))
						},
					},
				},
			}
		}),
	}
}
