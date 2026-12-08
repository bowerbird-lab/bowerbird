package nsapp

import (
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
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

	actions := layoutFor(host).RenderPreviewHeaderActions(cx, host, ws, tr, overlayCtx, cur, kind, idx, len(items))
	return nsgocore.View{
		TestID:   "preview-header-actions",
		Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
		Children: actions,
	}
}
