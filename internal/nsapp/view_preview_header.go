package nsapp

import (
	"fmt"

	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderPreviewHeaderContent(cx *nsgocore.Scope, ws *Workspace) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	_ = ws.pageTick.Get()
	if ws.previewVariantID != nil {
		_ = ws.previewVariantID.Get()
	}
	items := ws.items.Get()
	idx := ws.previewIndex.Get()
	if len(items) == 0 || idx < 0 || idx >= len(items) {
		return nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}}
	}

	cur := ws.CurrentPreviewItem()
	title := cur.Name
	if title == "" {
		title = cur.Filename
	}

	return nsgocore.View{
		TestID: "preview-header-content",
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			FlexGrow:   1,
			MinWidth:   nsgocore.Pt(0),
			Padding:    nsgocore.Symmetric(0, 6),
		},
		Children: []nsgocore.Node{
			nsgocore.Text{
				TestID:    "preview-title",
				Content:   title,
				MaxLines:  1,
				Style:     nsgocore.Style{FontSize: 13, FontWeight: ui.Semibold, FlexGrow: 1},
				StyleFunc: ui.Colored(colors.Text),
			},
		},
	}
}

func renderPreviewHeaderActions(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	_ = ws.pageTick.Get()
	if ws.previewVariantID != nil {
		_ = ws.previewVariantID.Get()
	}
	items := ws.items.Get()
	idx := ws.previewIndex.Get()
	if len(items) == 0 || idx < 0 || idx >= len(items) {
		return nsgocore.View{
			TestID: "preview-header-actions",
			Style:  nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
			Children: []nsgocore.Node{
				appui.GhostIconButton("preview-close", icons.X, tr.T("common.close"), 0, ws.ClosePreview),
			},
		}
	}

	cur := ws.CurrentPreviewItem()
	kind := MediaKind(cur)
	overlayCtx := PreviewOverlayContext{
		Host:       host,
		Workspace:  ws,
		Controller: ws.previewController(),
		Translator: tr,
		Item:       cur,
		MediaKind:  kind,
	}

	actions := []nsgocore.Node{
		appui.GhostIconButton("preview-prev", icons.ChevronLeft, tr.T("preview.previous"), 0, func() { ws.StepPreview(-1) }),
		ui.Text(fmt.Sprintf("%d / %d", idx+1, len(items)), 12, ui.Medium, colors.Muted),
		appui.GhostIconButton("preview-next", icons.ChevronRight, tr.T("preview.next"), 0, func() { ws.StepPreview(1) }),
	}

	isMobile := host != nil && host.IsMobile()

	if !isMobile && previewSupportsZoom(host, cur, kind) {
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

	if !isMobile && desktop.CanQuickLook(cx) && cur.FilePath != "" {
		actions = append(actions, appui.GhostIconButton("preview-quicklook", icons.Eye, "Quick Look", 0, func() {
			desktop.QuickLook(cx, []string{cur.FilePath}, 0)
		}))
	}

	if !isMobile {
		actions = append(actions,
			appui.GhostIconButton("preview-open-external", icons.ExternalLink, tr.T("contextMenu.openWithDefaultApp"), 0, func() {
				if ws.svc != nil && cur.ID != "" {
					_ = ws.svc.OpenWithDefaultApp(cur.ID)
				}
			}),
		)
	}
	for _, ov := range ws.PreviewOverlays() {
		if ov.Visible(overlayCtx) {
			if btn := ov.HeaderButton(cx, overlayCtx); btn != nil {
				actions = append(actions, btn)
			}
		}
	}
	actions = append(actions,
		appui.GhostIconButton("preview-close", icons.X, tr.T("common.close"), 0, ws.ClosePreview),
	)

	return nsgocore.View{
		TestID:   "preview-header-actions",
		Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
		Children: actions,
	}
}
