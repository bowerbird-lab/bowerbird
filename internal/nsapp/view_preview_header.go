package nsapp

import (
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderPreviewHeaderContent(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	if ws.previewVariantID != nil {
		_ = ws.previewVariantID.Get()
	}
	standalone := ws.PreviewStandaloneItem()
	total := ws.ItemCount()
	idx := ws.previewIndex.Get()
	if standalone == nil && (total == 0 || idx < 0 || idx >= total) {
		return nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}}
	}

	cur := ws.CurrentPreviewItem()
	title := cur.Name
	if title == "" {
		title = cur.Filename
	}

	children := make([]nsgocore.Node, 0, 5)
	if (host == nil || !host.IsMobile()) && standalone == nil {
		children = append(children, previewBaseNavActions(cx, ws, tr, idx, total)...)
	}
	children = append(children, nsgocore.Text{
		TestID:    "preview-title",
		Content:   title,
		MaxLines:  1,
		Style:     nsgocore.Style{FontSize: 13, FontWeight: ui.Semibold, FlexGrow: 1, MinWidth: nsgocore.Pt(0), Margin: nsgocore.Edges{Left: 4}},
		StyleFunc: appui.Colored(colors.Text),
	})

	return nsgocore.View{
		TestID: "preview-header-content",
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			Gap:        4,
			FlexGrow:   1,
			MinWidth:   nsgocore.Pt(0),
			Padding:    nsgocore.Symmetric(0, 6),
		},
		Children: children,
	}
}

func renderPreviewHeaderActions(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	if ws.previewVariantID != nil {
		_ = ws.previewVariantID.Get()
	}
	standalone := ws.PreviewStandaloneItem()
	total := ws.ItemCount()
	idx := ws.previewIndex.Get()
	if standalone == nil && (total == 0 || idx < 0 || idx >= total) {
		return nsgocore.View{
			TestID: "preview-header-actions",
			Style:  nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
			Children: []nsgocore.Node{
				appui.IconButton(appui.IconButtonSpec{TestID: "preview-close", Icon: icons.X, Label: tr.T("common.close"), IconSize: 16, OnPress: ws.ClosePreview}),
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

	actions := layoutFor(host).RenderPreviewHeaderActions(cx, host, ws, tr, overlayCtx, cur, kind, idx, total)
	return nsgocore.View{
		TestID:   "preview-header-actions",
		Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
		Children: actions,
	}
}
