package nsapp

import (
	"strings"
	"time"

	"bowerbird/internal/i18n"
	"bowerbird/internal/nsapp/layout"
	appui "bowerbird/pkg/ui"
	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func isGalleryBrowseNav(nav string) bool {
	return nav != NavTags
}

// renderMainHeader returns the replaceable header slot for the main workspace
// shell. The shell preserves the base sidebar and inspector toggles around it.
//
// Modes:
//   - Preview open: preview-specific title and action controls
//   - Gallery browsing: navigation, zoom slider, folder title, search, and trash actions
//   - Minimal/base (non-gallery, e.g. tags): empty slot (only base toggles remain)
func renderMainHeader(cx *nsgocore.Scope, host *Host, ws *Workspace) layout.HeaderSlot {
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

	onZoomChange := func(v float64) {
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
	}

	return layout.HeaderSlot{
		Content: []nsgocore.Node{
			langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				if ws.previewOpen != nil && ws.previewOpen.Get() {
					return renderPreviewHeaderContent(cx, ws)
				}
				if !isGalleryBrowseNav(ws.nav.Get()) {
					return nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}}
				}
				return renderGalleryHeaderContent(cx, host, ws, tr, onZoomChange)
			}),
		},
		Actions: []nsgocore.Node{
			langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				if ws.previewOpen != nil && ws.previewOpen.Get() {
					return renderPreviewHeaderActions(cx, host, ws, tr)
				}
				if !isGalleryBrowseNav(ws.nav.Get()) {
					return nil
				}
				return renderGalleryHeaderActions(ws, tr)
			}),
		},
	}
}

func renderGalleryHeaderContent(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle, onZoomChange func(float64)) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	if host != nil && host.IsMobile() {
		return nsgocore.View{
			TestID: "gallery-header-content",
			Style: nsgocore.Style{
				Direction:  nsgocore.Row,
				AlignItems: nsgocore.AlignCenter,
				Gap:        6,
				FlexGrow:   1,
				MinWidth:   nsgocore.Pt(0),
			},
			Children: []nsgocore.Node{
				nsgocore.Show{
					When: func() bool { return ws.nav.Get() == NavFolder && ws.folderID.Get() != "" },
					Then: func(*nsgocore.Scope) nsgocore.Node {
						return nsgocore.Text{
							MaxLines: 1,
							ContentFunc: func() string {
								if f, ok := ws.FolderIndex().ByID[ws.folderID.Get()]; ok {
									return f.Name
								}
								return ""
							},
							Style:     nsgocore.Style{FontSize: 13, FontWeight: ui.Semibold, MaxWidth: nsgocore.Pt(96), FlexShrink: nsgocore.Shrink(1)},
							StyleFunc: ui.Colored(colors.Text),
						}
					},
				},
				nsgocore.View{
					Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
					Children: []nsgocore.Node{
						glassSearchInput(cx, host, ws, appui.InputSpec{
							TestID:      "header-search",
							Ref:         ws.searchRef,
							Placeholder: tr.T("header.searchPlaceholder"),
							Value:       ws.searchQuery.Get,
							OnChange:    ws.SetSearch,
							OnSubmit:    ws.SetSearch,
							FlexShrink:  nsgocore.Shrink(1),
						}),
					},
				},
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
	}

	return nsgocore.View{
		TestID: "gallery-header-content",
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
						Value:    ws.RowHeight,
						OnChange: onZoomChange,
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
}

func renderGalleryHeaderActions(ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	return nsgocore.Show{
		When: func() bool { return ws.nav.Get() == NavTrash },
		Then: func(*nsgocore.Scope) nsgocore.Node {
			return appui.SmallButton(ui.ButtonDanger, "header-empty-trash", tr.T("workspace.emptyTrash"), icons.Trash, func() {
				ws.emptyTrashAlertOpen.Set(true)
			})
		},
	}
}
