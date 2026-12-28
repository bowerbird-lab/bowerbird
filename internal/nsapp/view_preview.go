package nsapp

import (
	"fmt"
	"image"
	"image/draw"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/internal/plugin"
	"bowerbird/pkg/gallery"
	"bowerbird/pkg/preview"
	"bowerbird/pkg/thumb"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderPreview(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	mountStart := time.Now()
	colors := ui.ColorsOf(cx)
	isMobile := host != nil && host.IsMobile()
	ctrlOpts := preview.Options{
		MinZoom:        0.20,
		MaxZoom:        8.0,
		ZoomStep:       0.25,
		EnableSpacePan: false,
		AutoFocus:      true,
		OnNavigate:     func(delta int) { ws.StepPreview(delta) },
		OnPageNavigate: func(delta int) bool { return ws.StepPreviewPage(delta) },
	}
	if isMobile {
		ctrlOpts.StagePadding = -1
		ctrlOpts.EnableSwipeNav = true
		ctrlOpts.OnTap = func(nsgocore.PressEvent) { ws.ToggleMobilePreviewChrome() }
	}
	ctrl := preview.NewController(cx, ctrlOpts)
	cx.RequestAnimationFrame(func(time.Time) {
		ctrl.Focus()
		if ws != nil && ws.monitor != nil {
			ws.monitor.LogPreviewTiming(ws, "first_frame", ws.monitor.SincePreviewOpen(), fmt.Sprintf("mountMs=%.2f", float64(time.Since(mountStart).Microseconds())/1000.0))
		}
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

	deletePreviewItem := func() {
		if ws.nav.Get() != NavCanvases {
			ws.RequestDeleteSelected()
		}
	}
	ws.BindShortcutContext(cx, core.ShortcutContextPreview, map[string]func(){
		core.ShortcutPreviewClose:       ws.ClosePreview,
		core.ShortcutPreviewToggleClose: ws.ClosePreview,
		core.ShortcutPreviewZoomIn: func() {
			if ctrl.StateUntracked().Zoomable {
				ctrl.ZoomIn()
			}
		},
		core.ShortcutPreviewZoomOut: func() {
			if ctrl.StateUntracked().Zoomable {
				ctrl.ZoomOut()
			}
		},
		core.ShortcutPreviewZoomFit: func() {
			if ctrl.StateUntracked().Zoomable {
				ctrl.Reset()
			}
		},
		core.ShortcutPreviewZoomActual: func() {
			if ctrl.StateUntracked().Zoomable {
				ctrl.ZoomToActual()
			}
		},
		core.ShortcutZoomIn: func() {
			if ctrl.StateUntracked().Zoomable {
				ctrl.ZoomIn()
			}
		},
		core.ShortcutZoomOut: func() {
			if ctrl.StateUntracked().Zoomable {
				ctrl.ZoomOut()
			}
		},
		core.ShortcutZoomReset: func() {
			if ctrl.StateUntracked().Zoomable {
				ctrl.Reset()
			}
		},
		core.ShortcutPreviewPrev:            func() { ctrl.HandleKeyDown(nsgocore.KeyEvent{Key: "left"}) },
		core.ShortcutPreviewNext:            func() { ctrl.HandleKeyDown(nsgocore.KeyEvent{Key: "right"}) },
		core.ShortcutPreviewPrevPage:        func() { ctrl.HandleKeyDown(nsgocore.KeyEvent{Key: "up"}) },
		core.ShortcutPreviewNextPage:        func() { ctrl.HandleKeyDown(nsgocore.KeyEvent{Key: "down"}) },
		"shift-left":                        func() { ctrl.HandleKeyDown(nsgocore.KeyEvent{Key: "left", Modifiers: nsgocore.Modifiers{Shift: true}}) },
		"shift-right":                       func() { ctrl.HandleKeyDown(nsgocore.KeyEvent{Key: "right", Modifiers: nsgocore.Modifiers{Shift: true}}) },
		"shift-up":                          func() { ctrl.HandleKeyDown(nsgocore.KeyEvent{Key: "up", Modifiers: nsgocore.Modifiers{Shift: true}}) },
		"shift-down":                        func() { ctrl.HandleKeyDown(nsgocore.KeyEvent{Key: "down", Modifiers: nsgocore.Modifiers{Shift: true}}) },
		core.ShortcutPreviewDelete:          deletePreviewItem,
		core.ShortcutPreviewDeleteBackspace: deletePreviewItem,
	})

	var previewBack appui.PredictiveBack
	if host != nil && host.IsMobile() {
		previewBack = appui.BindBack(cx, appui.BackHandlerSpec{
			Takes: ws.CanCloseMobilePreview,
			OnBack: func() bool {
				if !ws.CanCloseMobilePreview() {
					return false
				}
				ws.ClosePreview()
				return true
			},
		})
		return renderMobilePreview(cx, host, ws, ctrl, previewBack)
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
		StyleFunc: func() nsgocore.Style {
			return layoutFor(host).PreviewContainerStyle(cx, colors).Merge(previewBack.PageStyle(cx))
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: ui.FillRest,
				Children: []nsgocore.Node{
					langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
						if ws.previewVariantID != nil {
							_ = ws.previewVariantID.Get()
						}
						items := ws.items.Get()
						idx := ws.previewIndex.Get()
						if len(items) == 0 || idx < 0 || idx >= len(items) {
							return appui.EmptyState(cx, icons.Eye, tr.T("gallery.empty"), "", tr.T("common.close"), ws.ClosePreview, "preview-empty")
						}

						curStart := time.Now()
						cur := ws.CurrentPreviewItem()
						hydrateDur := time.Since(curStart)
						kind := MediaKind(cur)
						overlayCtx := PreviewOverlayContext{
							Host:       host,
							Workspace:  ws,
							Controller: ctrl,
							Translator: tr,
							Item:       cur,
							MediaKind:  kind,
						}
						stageStart := time.Now()
						node := renderPreviewStage(cx, host, ws, ctrl, tr, cur, kind, overlayCtx)
						stageDur := time.Since(stageStart)
						if ws != nil && ws.monitor != nil {
							ws.monitor.LogPreviewTiming(ws, "stage_render", hydrateDur+stageDur, fmt.Sprintf(
								"id=%s idx=%d/%d kind=%s ext=%s hydrateMs=%.2f stageMs=%.2f",
								cur.ID, idx, len(items), kind, itemExtension(cur),
								float64(hydrateDur.Microseconds())/1000.0,
								float64(stageDur.Microseconds())/1000.0,
							))
						}
						return node
					}),
					nsgocore.Show{
						When: func() bool {
							if ws.prefs != nil && ws.prefs.Get().LayoutMode == gallery.ModeFreeform {
								return false
							}
							if len(ws.items.Get()) > 1 {
								return true
							}
							return len(ws.CurrentPreviewCollectionPages()) > 1
						},
						Then: func(cx *nsgocore.Scope) nsgocore.Node {
							return renderPreviewFilmstrip(cx, host, ws)
						},
					},
				},
			},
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
	var onOpenExternal func(preview.Item)
	if ws != nil && !ws.IsRemote() {
		onOpenExternal = func(it preview.Item) {
			if ws.svc != nil && it.ID != "" {
				_ = ws.svc.OpenWithDefaultApp(it.ID)
			}
		}
	}
	spec := preview.Spec{
		TestID:     "preview-stage",
		Controller: ctrl,
		Item:       buildPreviewItem(host, ws, ctrl, item, kind),
		Labels: preview.Labels{
			AudioHint:       tr.T("preview.audioHint"),
			Play:            tr.T("preview.video.play"),
			Pause:           tr.T("preview.video.pause"),
			OpenWithDefault: tr.T("contextMenu.openWithDefaultApp"),
			ImageLoadFailed: tr.T("preview.imageLoadFailed"),
		},
		DecodePixels: decodeRasterPreview(itemExtension(item)),
		ResolveFileIcon: func(ext, mediaKind string) thumb.FileIconStyle {
			return host.ResolveFileIcon(ext, mediaKind)
		},
		OnOpenExternal: onOpenExternal,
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

func buildPreviewItem(host *Host, ws *Workspace, ctrl *preview.Controller, item core.Item, kind string) preview.Item {
	ext := itemExtension(item)
	thumbPath := ""
	if ws != nil {
		thumbPath = ws.ItemImagePathCached(item)
	}
	if thumbPath == "" {
		thumbPath = ItemImagePath(item)
		if (ws == nil || !ws.IsRemote()) && item.HasThumbnail && item.ItemPath != "" {
			thumbPath = core.ResolveThumbnailPath(item.ItemPath)
		}
	}
	path := item.FilePath
	if path == "" {
		path = thumbPath
	}
	if path == "" {
		path = ItemImagePath(item)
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

	if pl := host.MatchPreviewNative(item); pl != nil {
		matched := pl
		out.Kind = preview.KindCustom
		out.AllowZoom = matched.Manifest.SupportsZoom
		out.CustomRender = func(cx *nsgocore.Scope, _ func() preview.ViewportState) nsgocore.Node {
			return renderNativePluginPreview(cx, host, ws, ctrl, matched, item, thumbPath)
		}
		return out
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
	return &preview.WebViewConfig{
		URL:       buildPluginEntryURL(pl.Manifest.Preview.Entry),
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
		localPath, cleanup, err := materializeAssetFile(path, ext)
		if err != nil {
			return nil, 0, 0, err
		}
		if cleanup != nil {
			defer cleanup()
		}
		var img image.Image
		var w, h int
		switch ext {
		case "psd", "psb":
			var info *core.PSDInfo
			info, img, err = core.ReadPSD(localPath)
			if info != nil {
				w, h = info.Width, info.Height
			}
		case "hsj":
			img, w, h, err = core.ReadHSJ(localPath)
		case "ipv":
			img, w, h, err = core.ReadIPV(localPath)
		case "pntr":
			img, w, h, err = core.ReadPNTR(localPath)
		case "svg":
			return decodeSVGAssetToRGBA(localPath)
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

var previewAssetHTTPClient = &http.Client{Timeout: 25 * time.Second}

const maxRemotePreviewAssetBytes = 64 << 20

func isRemoteAssetURL(path string) bool {
	return strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://")
}

func materializeAssetFile(path, ext string) (string, func(), error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return "", nil, fmt.Errorf("asset path is empty")
	}
	if !isRemoteAssetURL(trimmed) {
		return trimmed, nil, nil
	}
	resp, err := previewAssetHTTPClient.Get(trimmed)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	suffix := ""
	if cleanExt := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(ext)), "."); cleanExt != "" {
		suffix = "." + cleanExt
	}
	tmp, err := os.CreateTemp("", "bowerbird-preview-*"+suffix)
	if err != nil {
		return "", nil, err
	}
	tmpPath := tmp.Name()
	n, copyErr := io.Copy(tmp, io.LimitReader(resp.Body, maxRemotePreviewAssetBytes+1))
	closeErr := tmp.Close()
	if copyErr != nil {
		_ = os.Remove(tmpPath)
		return "", nil, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return "", nil, closeErr
	}
	if n > maxRemotePreviewAssetBytes {
		_ = os.Remove(tmpPath)
		return "", nil, fmt.Errorf("remote asset exceeds preview size limit")
	}
	return tmpPath, func() { _ = os.Remove(tmpPath) }, nil
}

func hydratePreviewItem(ws *Workspace, idx int) core.Item {
	cur := ws.ItemAt(idx)
	if !ws.IsRemote() && ws.svc != nil && cur.ID != "" {
		start := time.Now()
		if loaded, err := ws.svc.GetItem(cur.ID); err == nil && loaded != nil {
			cur = *loaded
		}
		if dur := time.Since(start); dur >= 10*time.Millisecond && ws.monitor != nil {
			ws.monitor.LogPreviewTiming(ws, "hydrate_db", dur, fmt.Sprintf("id=%s idx=%d", cur.ID, idx))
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
	var renderer string
	switch ext {
	case "psd", "psb":
		renderer = "psd"
	case "hsj":
		renderer = "hsj"
	case "ipv":
		renderer = "ipv"
	case "pntr":
		renderer = "pntr"
	case "svg":
		if host != nil && host.IsMobile() {
			return "svg", true
		}
		return "", false
	default:
		return "", false
	}
	if host == nil || host.pluginHost == nil {
		return renderer, true
	}
	if host.pluginHost.HasNativePreview(renderer, ext, "") {
		return renderer, true
	}
	if host.IsMobile() {
		return renderer, true
	}
	return renderer, false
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
	if pl := host.MatchPreviewNative(item); pl != nil {
		return pl.Manifest.SupportsZoom
	}
	if host.MatchPreviewWebView(item) != nil {
		return false
	}
	if kind == "image" {
		return true
	}
	_, ok := nativeRasterDecoder(host, itemExtension(item))
	return ok
}

func filmstripBounceScale(p float64) float32 {
	switch {
	case p < 0.35:
		t := p / 0.35
		e := 1 - math.Pow(1-t, 3)
		return float32(1.0 + 0.14*e)
	case p < 0.68:
		t := (p - 0.35) / 0.33
		e := t * t * (3 - 2*t)
		return float32(1.14 - 0.18*e)
	default:
		t := min(1.0, (p-0.68)/0.32)
		e := t * t * (3 - 2*t)
		return float32(0.96 + 0.04*e)
	}
}

func renderPreviewFilmstrip(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	scrollRef := &nsgocore.Ref{}
	viewportW := nsgocore.NewSignal(cx, 0.0)
	bounceScale := nsgocore.NewSignal(cx, float32(1.0))
	var stopBounce func()
	var disposed bool
	var lastKey string

	const (
		thumbW    = 52.0
		thumbH    = 44.0
		thumbGap  = 6.0
		thumbStep = thumbW + thumbGap
		padH      = 12.0
	)

	cx.Cleanup(func() {
		disposed = true
		if stopBounce != nil {
			stopBounce()
			stopBounce = nil
		}
	})

	motionEnabled := func() bool {
		var enabled bool
		cx.Untrack(func() {
			enabled = !appui.ResolveReducedMotion(cx, ws.MotionMode, nil) && ws.prefs.Get().EnableTransitions
		})
		return enabled
	}

	triggerBounce := func() {
		if stopBounce != nil {
			stopBounce()
			stopBounce = nil
		}
		if !motionEnabled() {
			bounceScale.Set(1.0)
			return
		}
		bounceScale.Set(1.0)
		stopBounce = cx.Animate(280*time.Millisecond, nsgocore.Linear, func(p float64) {
			if disposed {
				return
			}
			bounceScale.Set(filmstripBounceScale(p))
			if p >= 1 {
				bounceScale.Set(1.0)
				stopBounce = nil
			}
		})
	}

	centerActive := func(idx, total int, animated bool) {
		if total <= 0 || idx < 0 || idx >= total {
			return
		}
		vw := viewportW.GetUntracked()
		if vw <= 0 {
			if b, ok := scrollRef.Bounds(); ok && b.Size.Width > 0 {
				vw = float64(b.Size.Width)
				viewportW.Set(vw)
			}
		}
		if vw <= 0 {
			return
		}
		start := max(0, idx-20)
		end := min(total, idx+21)
		count := end - start
		contentW := padH*2 + float64(count)*thumbW + float64(max(0, count-1))*thumbGap
		maxScroll := math.Max(0, contentW-vw)
		itemCenterX := padH + float64(idx-start)*thumbStep + thumbW/2
		targetX := math.Max(0, math.Min(maxScroll, itemCenterX-vw/2))
		scrollRef.ScrollTo(nsgocore.Point{X: nsgocore.Points(targetX)}, animated)
	}

	filmstripState := func() (items []core.Item, curIdx int, curID string, isCollection bool) {
		if pages := ws.CurrentPreviewCollectionPages(); len(pages) > 1 {
			if ws.previewVariantID != nil {
				curID = ws.previewVariantID.Get()
			}
			if curID == "" {
				wsItems := ws.items.Get()
				idx := ws.previewIndex.Get()
				if idx >= 0 && idx < len(wsItems) {
					curID = wsItems[idx].ID
				}
			}
			for i := range pages {
				if pages[i].ID == curID {
					curIdx = i
					break
				}
			}
			return pages, curIdx, curID, true
		}
		wsItems := ws.items.Get()
		if len(wsItems) == 0 {
			return nil, -1, "", false
		}
		curIdx = ws.previewIndex.Get()
		if curIdx < 0 {
			curIdx = 0
		} else if curIdx >= len(wsItems) {
			curIdx = len(wsItems) - 1
		}
		return wsItems, curIdx, wsItems[curIdx].ID, false
	}

	cx.Effect(func() {
		items, idx, curID, isCollection := filmstripState()
		key := fmt.Sprintf("%t:%s", isCollection, curID)
		first := lastKey == ""
		changed := key != lastKey
		lastKey = key
		if !changed || len(items) == 0 {
			return
		}
		animated := !first && motionEnabled()
		triggerBounce()
		centerActive(idx, len(items), animated)
		cx.RequestAnimationFrame(func(time.Time) {
			if !disposed {
				centerActive(idx, len(items), animated)
			}
		})
	})

	filmstripContent := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		filmStart := time.Now()
		items, curIdx, _, isCollection := filmstripState()
		total := len(items)
		if total == 0 {
			return nil
		}
		start := max(0, curIdx-20)
		end := min(total, curIdx+21)
		thumbs := make([]nsgocore.Node, 0, end-start)
		for i := start; i < end; i++ {
			index := i
			it := items[index]
			imgPath := ws.ItemImagePathCached(it)
			content := thumb.Render(cx, thumb.Spec{
				ImagePath:       imgPath,
				Ext:             it.Extension,
				MediaKind:       MediaKind(it),
				DocSize:         thumb.DocSizeForBox(thumbW, thumbH, 24),
				ResolveFileIcon: host.ResolveFileIcon,
			})
			isCurrent := index == curIdx
			pageItem := it
			thumbs = append(thumbs, nsgocore.View{
				TestID: fmt.Sprintf("preview-filmstrip-%d", index),
				Label:  it.Name,
				OnPress: func(nsgocore.PressEvent) {
					if isCollection {
						ws.SelectOrPreviewVariant(pageItem)
						return
					}
					ws.JumpPreview(index)
				},
				Style: nsgocore.Style{
					Width:          nsgocore.Pt(thumbW),
					Height:         nsgocore.Pt(thumbH),
					CornerRadius:   6,
					Overflow:       nsgocore.Hidden,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
					FlexShrink:     nsgocore.NoShrink,
				},
				StyleFunc: func() nsgocore.Style {
					if isCurrent {
						return nsgocore.Style{
							Background:  colors.Inset(),
							BorderWidth: 2,
							BorderColor: colors.Accent(),
							ZIndex:      2,
							Transform:   nsgocore.Transform{Scale: bounceScale.Get()},
						}
					}
					return nsgocore.Style{
						Background:  colors.Inset(),
						BorderColor: nsgocore.Transparent,
						Opacity:     nsgocore.Alpha(0.76),
						Hover:       &nsgocore.Style{Opacity: nsgocore.Alpha(1.0)},
					}
				},
				Children: []nsgocore.Node{content},
			})
		}
		if ws != nil && ws.monitor != nil {
			ws.monitor.LogPreviewTiming(ws, "filmstrip_render", time.Since(filmStart), fmt.Sprintf("idx=%d/%d thumbs=%d collection=%t", curIdx, total, len(thumbs), isCollection))
		}
		return nsgocore.View{
			Style: nsgocore.Style{
				Direction:  nsgocore.Row,
				AlignItems: nsgocore.AlignCenter,
				Gap:        thumbGap,
				Padding:    nsgocore.Symmetric(8, padH),
			},
			Children: thumbs,
		}
	})

	navBtn := func(testID string, icon func() *icons.Icon, label string, delta int) nsgocore.Node {
		return nsgocore.View{
			Style: nsgocore.Style{
				FlexShrink:     nsgocore.NoShrink,
				Padding:        nsgocore.Symmetric(0, 6),
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
			},
			Children: []nsgocore.Node{
				appui.GhostIconButton(testID, icon, label, 28, func() {
					ws.StepPreview(delta)
				}),
			},
		}
	}

	return chromeBar(cx, host, ws, appui.ChromeBarSpec{
		TestID:        "preview-filmstrip-bar",
		GlassRadius:   14,
		GlassMargin:   nsgocore.Edges{Top: 4, Left: 12, Right: 12, Bottom: 8},
		StandardBg:    colors.Surface,
		StandardEdges: nsgocore.Edges{Top: 1},
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			Height:     nsgocore.Pt(60),
			FlexShrink: nsgocore.NoShrink,
		},
		Children: []nsgocore.Node{
			langDynamic(host, func(_ *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				return navBtn("preview-filmstrip-prev", icons.ChevronLeft, tr.T("common.back"), -1)
			}),
			nsgocore.View{
				Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0), Height: nsgocore.Pt(60)},
				OnLayout: func(b nsgocore.Bounds) {
					w := float64(b.Size.Width)
					if w > 0 && math.Abs(w-viewportW.GetUntracked()) >= 1 {
						viewportW.Set(w)
						cx.Untrack(func() {
							items, idx, _, _ := filmstripState()
							centerActive(idx, len(items), false)
						})
					}
				},
				Children: []nsgocore.Node{
					ui.ScrollView{
						Ref:        scrollRef,
						Horizontal: true,
						TestID:     "preview-filmstrip",
						Style:      nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pt(60)},
						EdgeColor: func() nsgocore.Color {
							if liquidGlassEnabled(cx, host, ws) {
								return nsgocore.Transparent
							}
							return colors.Surface()
						},
						ContentStyle: nsgocore.Style{
							Direction:  nsgocore.Row,
							AlignItems: nsgocore.AlignCenter,
						},
						Children: []nsgocore.Node{filmstripContent},
					},
				},
			},
			langDynamic(host, func(_ *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				return navBtn("preview-filmstrip-next", icons.ChevronRight, tr.T("common.forward"), 1)
			}),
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
