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
	return nav != NavTags
}

// renderMainHeader returns the replaceable header slot for the main workspace
// shell. The shell preserves the base sidebar and inspector toggles around it.
//
// Modes:
//   - Preview open: preview-specific title and action controls
//   - Gallery browsing: navigation, zoom slider, folder title, search, and trash actions
//   - Minimal/base (non-gallery, e.g. tags): empty slot (only base toggles remain)
func renderMainHeader(cx *nsgocore.Scope, host *Host, ws *Workspace) appui.HeaderSlot {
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

	layout := layoutFor(host)
	return appui.HeaderSlot{
		Content: []nsgocore.Node{
			langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				if ws.previewOpen != nil && ws.previewOpen.Get() {
					return renderPreviewHeaderContent(cx, ws)
				}
				if !isGalleryBrowseNav(ws.nav.Get()) {
					return nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}}
				}
				return layout.RenderGalleryHeaderContent(cx, host, ws, tr, onZoomChange)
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
