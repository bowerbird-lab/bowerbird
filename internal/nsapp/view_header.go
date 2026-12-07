package nsapp

import (
	"fmt"
	"strings"
	"time"

	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"
	"github.com/owocc/bowerbird/shared/icons"
	"github.com/owocc/bowerbird/shared/uikit"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderHeader(cx *nsgocore.Scope, host *Host, ws *Workspace) []nsgocore.Node {
	syncMode := ws.syncLoad || host == nil || host.app == nil
	var zoomDisposed bool
	var zoomTimer *time.Timer
	var pendingZoom float64
	cx.Cleanup(func() {
		zoomDisposed = true
		if zoomTimer != nil {
			zoomTimer.Stop()
			zoomTimer = nil
		}
	})
	return []nsgocore.Node{
		langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
			colors := ui.ColorsOf(cx)
			return nsgocore.View{
				Style: nsgocore.Style{
					Direction:  nsgocore.Row,
					AlignItems: nsgocore.AlignCenter,
					Gap:        6,
					FlexGrow:   1,
				},
				Children: []nsgocore.Node{
					glassCapsuleGroup(cx, host, ws, "header-nav-group", 0, nsgocore.Symmetric(1, 2),
						appui.IconButton(appui.IconButtonSpec{
							TestID:   "header-back",
							Icon:     icons.ChevronLeft,
							Label:    tr.T("common.back"),
							Variant:  ui.IconButtonGhost,
							Disabled: func() bool { return !ws.CanGoBack() },
							OnPress:  func() { ws.GoHistory(-1) },
						}),
						appui.IconButton(appui.IconButtonSpec{
							TestID:   "header-forward",
							Icon:     icons.ChevronRight,
							Label:    tr.T("common.forward"),
							Variant:  ui.IconButtonGhost,
							Disabled: func() bool { return !ws.CanGoForward() },
							OnPress:  func() { ws.GoHistory(1) },
						}),
					),
					nsgocore.View{
						Style: nsgocore.Style{Width: nsgocore.Pt(92)},
						Children: []nsgocore.Node{
							appui.Slider(appui.SliderSpec{
								TestID: "header-zoom",
								Label:  tr.T("header.zoomIn"),
								Min:    minGalleryRowHeight,
								Max:    maxGalleryRowHeight,
								StepFunc: func() float64 {
									if ws.prefs.Get().LayoutMode == "grid" {
										return 66
									}
									return 0
								},
								Value: ws.RowHeight,
								OnChange: func(v float64) {
									if syncMode {
										ws.SetRowHeight(v, false)
										return
									}
									pendingZoom = v
									if zoomTimer != nil {
										zoomTimer.Stop()
									}
									zoomTimer = time.AfterFunc(90*time.Millisecond, func() {
										ws.postUI(func() {
											if !zoomDisposed {
												zoomTimer = nil
												ws.SetRowHeight(pendingZoom, false)
											}
										})
									})
								},
							}),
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
					glassSearchInput(cx, host, ws, appui.InputSpec{
						TestID:      "header-search",
						Ref:         ws.searchRef,
						Placeholder: tr.T("header.searchPlaceholder"),
						Value:       ws.searchQuery.Get,
						OnChange:    ws.SetSearch,
						OnSubmit:    ws.SetSearch,
						Width:       210,
						FlexShrink:  nsgocore.Shrink(1),
					}),
					ui.Textf(func() string {
						return fmt.Sprintf("%d", ws.totalCount.Get())
					}, 12, ui.Regular, colors.Muted),
					nsgocore.Show{
						When: func() bool { return strings.TrimSpace(ws.searchQuery.Get()) != "" },
						Then: func(*nsgocore.Scope) nsgocore.Node {
							return appui.GhostIconButton("header-clear-search", icons.X, tr.T("header.clearFilters"), 24, func() {
								ws.SetSearch("")
							})
						},
					},
				},
			}
		}),
	}
}

func renderHeaderActions(cx *nsgocore.Scope, host *Host, ws *Workspace) []nsgocore.Node {
	return []nsgocore.Node{
		langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
			layoutSwitcher := segmentedControl(
				cx,
				host,
				ws,
				"header-layout-switcher",
				[]appui.SegmentedOption{
					{Value: "justified", TestID: "header-layout-justified", Label: tr.T("contextMenu.layoutJustified"), Icon: icons.Columns3},
					{Value: "grid", TestID: "header-layout-grid", Label: tr.T("contextMenu.layoutGrid"), Icon: icons.LayoutGrid},
					{Value: "list", TestID: "header-layout-list", Label: tr.T("contextMenu.layoutList"), Icon: icons.List},
				},
				func() string {
					if m := ws.prefs.Get().LayoutMode; m != "" {
						return m
					}
					return "justified"
				},
				func(mode string) {
					ws.SavePrefs(func(p *Prefs) { p.LayoutMode = mode })
				},
			)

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
							return appui.SmallButton(ui.ButtonDanger, "header-empty-trash", tr.T("workspace.emptyTrash"), icons.Trash, func() {
								ws.emptyTrashAlertOpen.Set(true)
							})
						},
					},
					appui.GhostIconButton("header-peers-btn", icons.ScanQrCode, "Peers", 0, func() {
						if ws.peersOpen != nil {
							ws.peersOpen.Set(true)
						}
					}),
					appui.GhostIconButton("header-refresh-btn", icons.RefreshCw, tr.T("logs.refresh"), 0, func() {
						ws.RefreshAll()
						ws.Toast(ui.ToastInfo, uikit.FormatBytes(ws.totalSize.Get()))
					}),
				},
			}
		}),
	}
}
