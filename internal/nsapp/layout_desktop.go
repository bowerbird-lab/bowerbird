package nsapp

import (
	"fmt"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

// desktopLayout implements uiLayout for desktop platforms (macOS, Windows, Linux).
type desktopLayout struct{}

func (desktopLayout) IsMobile() bool { return false }

func (desktopLayout) RenderMainView(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	registerWorkspaceShortcuts(cx, host, ws)

	return nsgocore.View{
		Style: ui.FillRest,
		Children: []nsgocore.Node{
			nsgocore.Show{
				When: func() bool { return ws.library.Get() == nil },
				Then: func(cx *nsgocore.Scope) nsgocore.Node {
					return SetupView(host, ws)(cx)
				},
				Else: func(cx *nsgocore.Scope) nsgocore.Node {
					return renderWorkspaceShell(cx, host, ws)
				},
			},
			renderWorkspaceModals(cx, host, ws),
			ui.Toasts{Toaster: ws.toaster, Placement: ui.ToastBottomEnd},
		},
	}
}

func (desktopLayout) RenderGalleryHeaderContent(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle, onZoomChange func(float64)) nsgocore.Node {
	colors := ui.ColorsOf(cx)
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

func (desktopLayout) RenderGalleryHeaderActions(_ *nsgocore.Scope, _ *Host, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	return renderGalleryHeaderActions(ws, tr)
}

func (desktopLayout) ShowFilterBar(_ *Workspace) bool {
	return true
}

func (desktopLayout) RenderBottomBar(_ *nsgocore.Scope, _ *Host, _ *Workspace) []nsgocore.Node {
	return nil
}

func (desktopLayout) RenderSetupActions(_ *nsgocore.Scope, _ *Host, ws *Workspace, tr *i18n.Bundle, openLib func()) nsgocore.Node {
	return nsgocore.View{
		Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 10, Margin: nsgocore.Edges{Top: 8}},
		Children: []nsgocore.Node{
			appui.PrimaryButton("setup-create-btn", tr.T("setup.createTitle"), icons.Plus, func() { ws.createLibOpen.Set(true) }),
			appui.OutlineButton("setup-open-btn", tr.T("setup.openTitle"), icons.FolderOpen, openLib),
		},
	}
}

func (desktopLayout) RenderPreviewHeaderActions(
	cx *nsgocore.Scope,
	host *Host,
	ws *Workspace,
	tr *i18n.Bundle,
	overlayCtx PreviewOverlayContext,
	cur core.Item,
	kind string,
	idx, total int,
) []nsgocore.Node {
	actions := previewBaseNavActions(cx, ws, tr, idx, total)

	if previewSupportsZoom(host, cur, kind) {
		actions = append(actions,
			appui.GhostIconButton("preview-zoom-out", icons.ZoomOut, tr.T("workspace.zoomOut"), 0, ws.PreviewZoomOut),
			appui.SmallButton(ui.ButtonGhost, "preview-fit", tr.T("zoom.fitToWindow"), nil, ws.PreviewResetZoom),
			appui.Button(appui.ButtonSpec{
				TestID:   "preview-zoom-reset",
				TextFunc: func() string { return fmt.Sprintf("%d%%", int(ws.previewZoom.Get()*100+0.5)) },
				Variant:  ui.ButtonGhost,
				Size:     ui.SizeSmall,
				OnPress:  ws.PreviewResetZoom,
			}),
			appui.GhostIconButton("preview-zoom-in", icons.ZoomIn, tr.T("workspace.zoomIn"), 0, ws.PreviewZoomIn),
		)
	}

	if desktop.CanQuickLook(cx) && cur.FilePath != "" {
		actions = append(actions, appui.GhostIconButton("preview-quicklook", icons.Eye, "Quick Look", 0, func() {
			desktop.QuickLook(cx, []string{cur.FilePath}, 0)
		}))
	}

	actions = append(actions,
		appui.GhostIconButton("preview-open-external", icons.ExternalLink, tr.T("contextMenu.openWithDefaultApp"), 0, func() {
			if ws.svc != nil && cur.ID != "" {
				_ = ws.svc.OpenWithDefaultApp(cur.ID)
			}
		}),
	)

	return appendPreviewOverlayAndCloseActions(cx, ws, tr, overlayCtx, actions)
}

func (desktopLayout) PreviewContainerStyle(_ *nsgocore.Scope, colors ui.Colors) nsgocore.Style {
	return nsgocore.Style{Background: colors.Background()}
}

func (desktopLayout) SettingsOptions(_ *Host) (func() bool, bool) {
	return func() bool { return false }, false
}
