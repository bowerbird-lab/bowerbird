package nsapp

import (
	"fmt"
	"image"
	"image/draw"
	"net/url"
	"path/filepath"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/internal/plugin"
	"bowerbird/pkg/preview"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"
	"github.com/owocc/bowerbird/shared/uikit"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderPreview(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	colors := ui.ColorsOf(cx)

	// Keep the renderless preview controller outside Dynamic so stage layout
	// measurements and zoom/pan responsiveness persist across re-renders.
	ctrl := preview.NewController(cx, preview.Options{
		MinZoom:        0.25,
		MaxZoom:        8.0,
		ZoomStep:       0.25,
		EnableSpacePan: false,
		AutoFocus:      true,
		OnNavigate:     func(delta int) { ws.StepPreview(delta) },
		OnPageNavigate: func(delta int) bool { return ws.StepPreviewPage(delta) },
	})
	ws.setPreviewController(ctrl)
	unsubZoom := ctrl.Subscribe(func(st preview.ViewportState) {
		if ws.previewZoom != nil && ws.previewZoom.Get() != st.Zoom {
			ws.previewZoom.Set(st.Zoom)
		}
	})
	cx.Cleanup(func() {
		unsubZoom()
		ws.clearPreviewController(ctrl)
	})

	settings := core.DefaultShortcutSettings()
	if ws.svc != nil {
		settings = ws.svc.GetShortcutSettings()
	}
	if upKey := AcceleratorForNSGo(settings.Accelerator(core.ShortcutMoveUp)); upKey != "" {
		cx.OnKey(upKey, func() { ws.StepPreviewPage(-1) })
	}
	if downKey := AcceleratorForNSGo(settings.Accelerator(core.ShortcutMoveDown)); downKey != "" {
		cx.OnKey(downKey, func() { ws.StepPreviewPage(1) })
	}

	return nsgocore.View{
		TestID: "preview-overlay",
		Style: nsgocore.Style{
			Position: nsgocore.Absolute,
			Top:      nsgocore.Pt(0),
			Left:     nsgocore.Pt(0),
			Right:    nsgocore.Pt(0),
			Bottom:   nsgocore.Pt(0),
			ZIndex:   20,
		},
		StyleFunc: ui.Filled(colors.Background),
		Children: []nsgocore.Node{
			langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				_ = ws.pageTick.Get()
				if ws.previewVariantID != nil {
					_ = ws.previewVariantID.Get()
				}
				items := ws.items.Get()
				idx := ws.previewIndex.Get()
				if len(items) == 0 || idx < 0 || idx >= len(items) {
					return uikit.EmptyState(cx, icons.Eye, tr.T("gallery.empty"), "", tr.T("common.close"), ws.ClosePreview, "preview-empty")
				}

				cur := ws.CurrentPreviewItem()
				kind := MediaKind(cur)
				overlayCtx := PreviewOverlayContext{
					Host:       host,
					Workspace:  ws,
					Controller: ctrl,
					Translator: tr,
					Item:       cur,
					MediaKind:  kind,
				}
				toolbar := renderPreviewToolbar(cx, host, ws, ctrl, tr, cur, idx, len(items), kind, overlayCtx)
				stage := renderPreviewStage(cx, host, ws, ctrl, tr, cur, kind, overlayCtx)

				viewChildren := []nsgocore.Node{
					toolbar,
					stage,
				}
				if len(items) > 1 {
					viewChildren = append(viewChildren, renderPreviewFilmstrip(cx, host, ws, idx, len(items)))
				}

				return nsgocore.View{
					Style:    ui.FillRest,
					Children: viewChildren,
				}
			}),
		},
	}
}

func renderPreviewStage(
	cx *nsgocore.Scope,
	host *Host,
	ws *Workspace,
	ctrl *preview.Controller,
	tr *i18n.Bundle,
	item core.Item,
	kind string,
	overlayCtx PreviewOverlayContext,
) nsgocore.Node {
	var postUI func(func())
	if host != nil {
		postUI = host.Post
	}
	spec := preview.Spec{
		TestID:     "preview-stage",
		Controller: ctrl,
		Item:       buildPreviewItem(host, ws, item, kind),
		Labels: preview.Labels{
			AudioHint:       tr.T("preview.audioHint"),
			Play:            tr.T("preview.video.play"),
			Pause:           tr.T("preview.video.pause"),
			OpenWithDefault: tr.T("contextMenu.openWithDefaultApp"),
			ImageLoadFailed: tr.T("preview.imageLoadFailed"),
		},
		DecodePixels: decodeRasterPreview(itemExtension(item)),
		OnOpenExternal: func(it preview.Item) {
			if ws.svc != nil && it.ID != "" {
				_ = ws.svc.OpenWithDefaultApp(it.ID)
			}
		},
		PostUI:   postUI,
		SyncMode: host == nil || host.syncLoad,
		OverlayLayers: func(cx *nsgocore.Scope, vp func() preview.ViewportState) []nsgocore.Node {
			overlays := ws.PreviewOverlays()
			if len(overlays) == 0 {
				return nil
			}
			var layers []nsgocore.Node
			for _, ov := range overlays {
				if ov.Visible(overlayCtx) {
					if layer := ov.OverlayLayer(cx, overlayCtx, vp); layer != nil {
						layers = append(layers, layer)
					}
				}
			}
			return layers
		},
	}
	return preview.Render(cx, spec)
}

func buildPreviewItem(host *Host, ws *Workspace, item core.Item, kind string) preview.Item {
	ext := itemExtension(item)
	path := item.FilePath
	if path == "" {
		path = ItemImagePath(item)
	}
	thumbPath := ItemImagePath(item)
	if item.HasThumbnail && item.ItemPath != "" {
		thumbPath = core.ResolveThumbnailPath(item.ItemPath)
	}

	out := preview.Item{
		ID:        item.ID,
		Name:      item.Name,
		Extension: ext,
		Size:      item.Size,
		FilePath:  path,
		ThumbPath: thumbPath,
		Width:     item.Width,
		Height:    item.Height,
	}

	for _, extRenderer := range ws.PreviewExtensions() {
		if extRenderer.CanRender(item) {
			r := extRenderer
			out.Kind = preview.KindCustom
			out.CustomRender = func(cx *nsgocore.Scope, _ func() preview.ViewportState) nsgocore.Node {
				return r.Render(cx, item)
			}
			return out
		}
	}

	if pl := host.MatchPreviewWebView(item); pl != nil {
		out.Kind = preview.KindWebView
		out.WebView = buildPluginWebViewConfig(host, pl, item)
		return out
	}

	if _, enabled := nativeRasterDecoder(host, ext); enabled {
		out.Kind = preview.KindRaster
		out.FilePath = item.FilePath
		return out
	}

	switch {
	case kind == "image":
		out.Kind = preview.KindImage
	case kind == "video" && host.NativeFeature("builtin.video"):
		out.Kind = preview.KindVideo
	case kind == "audio" && host.NativeFeature("official.audio-player"):
		out.Kind = preview.KindAudio
	case isDocumentPreviewExt(ext):
		out.Kind = preview.KindDocument
		if ext == "prompt" && strings.TrimSpace(item.Prompt) != "" {
			out.InlineText = item.Prompt
		}
	default:
		out.Kind = preview.KindFallback
	}
	return out
}

func buildPluginWebViewConfig(host *Host, pl *plugin.Plugin, item core.Item) *preview.WebViewConfig {
	parts := strings.Split(strings.TrimPrefix(pl.Manifest.Preview.Entry, "/"), "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	targetURL := "bowerplugin://localhost/" + strings.Join(parts, "/")
	return &preview.WebViewConfig{
		URL:       targetURL,
		Scheme:    "bowerplugin",
		PinchZoom: pl.Manifest.SupportsZoom,
		Incognito: true,
		SchemeHandler: func(r *nsgocore.WebSchemeRequest) *nsgocore.WebSchemeResponse {
			return servePluginSchemeRequest(host, pl, item, r)
		},
	}
}

func decodeRasterPreview(ext string) preview.PixelDecoder {
	return func(path string) (*image.RGBA, int, int, error) {
		var img image.Image
		var w, h int
		var err error
		switch ext {
		case "psd", "psb":
			var info *core.PSDInfo
			info, img, err = core.ReadPSD(path)
			if info != nil {
				w, h = info.Width, info.Height
			}
		case "hsj":
			img, w, h, err = core.ReadHSJ(path)
		case "ipv":
			img, w, h, err = core.ReadIPV(path)
		case "pntr":
			img, w, h, err = core.ReadPNTR(path)
		default:
			return nil, 0, 0, fmt.Errorf("unsupported raster extension: %s", ext)
		}
		rgba := imageToRGBA(img)
		if rgba != nil && (w <= 0 || h <= 0) {
			w, h = rgba.Bounds().Dx(), rgba.Bounds().Dy()
		}
		return rgba, w, h, err
	}
}

func hydratePreviewItem(ws *Workspace, idx int) core.Item {
	cur := ws.ItemAt(idx)
	if ws.svc != nil && cur.ID != "" {
		if loaded, err := ws.svc.GetItem(cur.ID); err == nil && loaded != nil {
			cur = *loaded
		}
	}
	return cur
}

func itemExtension(item core.Item) string {
	ext := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(item.Extension), "."))
	if ext == "" {
		ext = strings.ToLower(strings.TrimPrefix(filepath.Ext(item.Filename), "."))
	}
	return ext
}

func nativeRasterDecoder(host *Host, ext string) (string, bool) {
	switch ext {
	case "psd", "psb":
		return "psd", host.NativeFeature("official.psd-preview")
	case "hsj":
		return "hsj", host.NativeFeature("official.hsj-preview")
	case "ipv":
		return "ipv", host.NativeFeature("official.ipv-preview")
	case "pntr":
		return "pntr", host.NativeFeature("official.pntr-preview")
	default:
		return "", false
	}
}

func isDocumentPreviewExt(ext string) bool {
	switch ext {
	case "md", "markdown", "mdown", "mkd", "mdwn", "mdt", "txt", "json", "js", "ts", "go", "py", "prompt":
		return true
	default:
		return false
	}
}

func previewSupportsZoom(host *Host, item core.Item, kind string) bool {
	if host.MatchPreviewWebView(item) != nil {
		return false
	}
	if kind == "image" {
		return true
	}
	_, ok := nativeRasterDecoder(host, itemExtension(item))
	return ok
}

func renderPreviewToolbar(cx *nsgocore.Scope, host *Host, ws *Workspace, ctrl *preview.Controller, tr *i18n.Bundle, item core.Item, idx, total int, kind string, overlayCtx PreviewOverlayContext) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	actions := []nsgocore.Node{
		appui.GhostIconButton("preview-prev", icons.ChevronLeft, tr.T("preview.previous"), 0, func() { ws.StepPreview(-1) }),
		ui.Text(fmt.Sprintf("%d / %d", idx+1, total), 12, ui.Medium, colors.Muted),
		appui.GhostIconButton("preview-next", icons.ChevronRight, tr.T("preview.next"), 0, func() { ws.StepPreview(1) }),
	}

	if previewSupportsZoom(host, item, kind) {
		actions = append(actions,
			appui.GhostIconButton("preview-zoom-out", icons.ZoomOut, tr.T("workspace.zoomOut"), 0, ctrl.ZoomOut),
			appui.SmallButton(ui.ButtonGhost, "preview-fit", tr.T("zoom.fitToWindow"), nil, ctrl.Reset),
			appui.Button(appui.ButtonSpec{
				TestID:   "preview-zoom-reset",
				TextFunc: func() string { return fmt.Sprintf("%d%%", int(ctrl.State().Zoom*100+0.5)) },
				Variant:  ui.ButtonGhost,
				Size:     ui.SizeSmall,
				OnPress:  ctrl.Reset,
			}),
			appui.GhostIconButton("preview-zoom-in", icons.ZoomIn, tr.T("workspace.zoomIn"), 0, ctrl.ZoomIn),
		)
	}

	if desktop.CanQuickLook(cx) && item.FilePath != "" {
		actions = append(actions, appui.GhostIconButton("preview-quicklook", icons.Eye, "Quick Look", 0, func() {
			desktop.QuickLook(cx, []string{item.FilePath}, 0)
		}))
	}

	actions = append(actions,
		appui.GhostIconButton("preview-open-external", icons.ExternalLink, tr.T("contextMenu.openWithDefaultApp"), 0, func() { _ = ws.svc.OpenWithDefaultApp(item.ID) }),
	)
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

	title := item.Name
	if title == "" {
		title = item.Filename
	}

	return chromeBar(cx, host, ws, appui.ChromeBarSpec{
		TestID: "preview-toolbar",
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Padding:        nsgocore.Symmetric(8, 12),
			Gap:            10,
		},
		GlassRadius:   14,
		GlassMargin:   nsgocore.Edges{Top: 8, Left: 12, Right: 12, Bottom: 4},
		StandardBg:    colors.Surface,
		StandardEdges: nsgocore.Edges{Bottom: 1},
		Children: []nsgocore.Node{
			nsgocore.Text{
				Content:   title,
				MaxLines:  1,
				Style:     nsgocore.Style{FontSize: 13, FontWeight: ui.Semibold, FlexGrow: 1},
				StyleFunc: ui.Colored(colors.Text),
			},
			nsgocore.View{
				Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
				Children: actions,
			},
		},
	})
}

func renderPreviewFilmstrip(cx *nsgocore.Scope, host *Host, ws *Workspace, curIdx, total int) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	start := max(0, curIdx-20)
	end := min(total, curIdx+21)
	thumbs := make([]nsgocore.Node, 0, end-start)
	for i := start; i < end; i++ {
		index := i
		it := ws.ItemAt(index)
		imgPath := ItemImagePath(it)
		var content nsgocore.Node
		if imgPath != "" {
			content = nsgocore.Image{
				Source:     nsgocore.Src(imgPath),
				ResizeMode: nsgocore.Cover,
				Style:      nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pct(100)},
			}
		} else {
			content = ui.Icon(icons.File, 16, colors.Muted)
		}
		isCurrent := index == curIdx
		thumbs = append(thumbs, nsgocore.View{
			TestID:  fmt.Sprintf("preview-filmstrip-%d", index),
			Label:   it.Name,
			OnPress: func(nsgocore.PressEvent) { ws.JumpPreview(index) },
			Style: nsgocore.Style{
				Width:          nsgocore.Pt(52),
				Height:         nsgocore.Pt(44),
				CornerRadius:   6,
				Overflow:       nsgocore.Hidden,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
			},
			StyleFunc: func() nsgocore.Style {
				if isCurrent {
					return nsgocore.Style{Background: colors.Inset(), BorderWidth: 2, BorderColor: colors.Accent()}
				}
				return nsgocore.Style{Background: colors.Inset(), BorderColor: nsgocore.Transparent}
			},
			Children: []nsgocore.Node{content},
		})
	}
	return chromeBar(cx, host, ws, appui.ChromeBarSpec{
		TestID:        "preview-filmstrip-bar",
		GlassRadius:   14,
		GlassMargin:   nsgocore.Edges{Top: 4, Left: 12, Right: 12, Bottom: 8},
		StandardBg:    colors.Surface,
		StandardEdges: nsgocore.Edges{Top: 1},
		Children: []nsgocore.Node{
			ui.ScrollView{
				Horizontal: true,
				TestID:     "preview-filmstrip",
				Style:      nsgocore.Style{Height: nsgocore.Pt(60)},
				EdgeColor: func() nsgocore.Color {
					if liquidGlassEnabled(cx, host, ws) {
						return nsgocore.Transparent
					}
					return colors.Surface()
				},
				ContentStyle: nsgocore.Style{
					Direction:  nsgocore.Row,
					AlignItems: nsgocore.AlignCenter,
					Gap:        6,
					Padding:    nsgocore.Symmetric(6, 12),
				},
				Children: thumbs,
			},
		},
	})
}

func imageToRGBA(img image.Image) *image.RGBA {
	if img == nil {
		return nil
	}
	b := img.Bounds()
	if b.Empty() {
		return nil
	}
	if rgba, ok := img.(*image.RGBA); ok && b.Min == (image.Point{}) {
		return rgba
	}
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	return dst
}
