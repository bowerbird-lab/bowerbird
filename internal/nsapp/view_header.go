package nsapp

import (
	"time"

	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"
	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func isGalleryBrowseNav(nav string) bool {
	return nav != NavTags && !isPluginPageNav(nav)
}

const zoomThrottleInterval = 32 * time.Millisecond

func renderMainHeader(cx *nsgocore.Scope, host *Host, ws *Workspace) appui.HeaderSlot {
	syncMode := ws.syncLoad || host == nil || host.app == nil
	var zoomDisposed bool
	var zoomTimer *time.Timer
	var pendingZoom float64
	var lastZoomApply time.Time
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
		now := time.Now()
		elapsed := now.Sub(lastZoomApply)
		if lastZoomApply.IsZero() || elapsed >= zoomThrottleInterval {
			if zoomTimer != nil {
				zoomTimer.Stop()
				zoomTimer = nil
			}
			lastZoomApply = now
			ws.SetRowHeight(v, false)
			return
		}
		if zoomTimer != nil {
			return
		}
		zoomTimer = time.AfterFunc(zoomThrottleInterval-elapsed, func() {
			ws.postUI(func() {
				if zoomDisposed {
					return
				}
				zoomTimer = nil
				lastZoomApply = time.Now()
				ws.SetRowHeight(pendingZoom, false)
			})
		})
	}

	layout := layoutFor(host)
	var leading []nsgocore.Node
	if !layout.IsMobile() {
		leading = []nsgocore.Node{
			langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				if ws.previewOpen != nil && ws.previewOpen.Get() {
					return nil
				}
				if ws.nav != nil && ws.nav.Get() == NavTags {
					return nil
				}
				return renderDesktopHeaderLeading(cx, host, ws, tr)
			}),
		}
	}
	return appui.HeaderSlot{
		Leading: leading,
		Content: []nsgocore.Node{
			langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				if ws.previewOpen != nil && ws.previewOpen.Get() {
					return renderPreviewHeaderContent(cx, host, ws, tr)
				}
				if isPluginPageNav(ws.nav.Get()) {
					if slot := ws.PluginPageUI(); slot != nil && slot.Host != nil && slot.Host.HasHeaderContent() {
						return slot.Host.RenderHeaderContent(cx)
					}
					return nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}}
				}
				if !isGalleryBrowseNav(ws.nav.Get()) {
					return nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}}
				}
				return layout.RenderGalleryHeaderContent(cx, host, ws, tr, onZoomChange)
			}),
		},
		Actions: []nsgocore.Node{
			renderMCPActivityIndicator(cx, host, ws),
			langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				if ws.previewOpen != nil && ws.previewOpen.Get() {
					return renderPreviewHeaderActions(cx, host, ws, tr)
				}
				if isPluginPageNav(ws.nav.Get()) {
					if slot := ws.PluginPageUI(); slot != nil && slot.Host != nil && slot.Host.HasHeaderActions() {
						return slot.Host.RenderHeaderActions(cx)
					}
					return nil
				}
				if !isGalleryBrowseNav(ws.nav.Get()) {
					return nil
				}
				return layout.RenderGalleryHeaderActions(cx, host, ws, tr)
			}),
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
