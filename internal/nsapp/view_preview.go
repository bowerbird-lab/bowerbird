package nsapp

import (
	"fmt"
	"image"
	"image/draw"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/internal/plugin"
	"github.com/owocc/bowerbird/shared/uikit"

	"github.com/nsgo-dev/nsgo/audio"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

const maxDocumentPreviewBytes = 16 << 20

func renderPreview(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	// Measure stage bounds outside Dynamic so layout resizes update StyleFunc
	// without remounting WebView, Video, or async image decoders.
	stageW := nsgocore.NewSignal(cx, 800.0)
	stageH := nsgocore.NewSignal(cx, 560.0)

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
			nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				if host != nil && host.langVer != nil {
					_ = host.langVer.Get()
				}
				_ = ws.pageTick.Get()
				tr := host.Translator()
				items := ws.items.Get()
				idx := ws.previewIndex.Get()
				if len(items) == 0 || idx < 0 || idx >= len(items) {
					return uikit.EmptyState(cx, lucide.Eye, tr.T("gallery.empty"), "", tr.T("common.close"), func() { ws.previewOpen.Set(false) }, "preview-empty")
				}

				cur := hydratePreviewItem(ws, idx)
				kind := MediaKind(cur)
				toolbar := renderPreviewToolbar(cx, host, ws, tr, cur, idx, len(items), kind)
				body := renderPreviewBody(cx, host, ws, tr, cur, kind, stageW, stageH)

				viewChildren := []nsgocore.Node{
					toolbar,
					nsgocore.View{
						TestID: "preview-stage",
						Style: nsgocore.Style{
							Width:      nsgocore.Pct(100),
							FlexGrow:   1,
							FlexShrink: 1,
							MinWidth:   nsgocore.Pt(0),
							MinHeight:  nsgocore.Pt(0),
							Overflow:   nsgocore.Hidden,
						},
						OnLayout: func(b nsgocore.Bounds) {
							w, h := float64(b.Size.Width), float64(b.Size.Height)
							if w >= 32 && h >= 32 {
								if math.Abs(w-stageW.Get()) >= 1 {
									stageW.Set(w)
								}
								if math.Abs(h-stageH.Get()) >= 1 {
									stageH.Set(h)
								}
							}
						},
						Children: []nsgocore.Node{body},
					},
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

func renderPreviewToolbar(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle, item core.Item, idx, total int, kind string) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	actions := []nsgocore.Node{
		ui.IconButton{
			TestID:  "preview-prev",
			Icon:    lucide.ChevronLeft,
			Label:   tr.T("preview.previous"),
			Variant: ui.IconButtonGhost,
			OnPress: func() { ws.StepPreview(-1) },
		},
		ui.Text(fmt.Sprintf("%d / %d", idx+1, total), 12, ui.Medium, colors.Muted),
		ui.IconButton{
			TestID:  "preview-next",
			Icon:    lucide.ChevronRight,
			Label:   tr.T("preview.next"),
			Variant: ui.IconButtonGhost,
			OnPress: func() { ws.StepPreview(1) },
		},
	}

	if previewSupportsZoom(host, item, kind) {
		actions = append(actions,
			ui.IconButton{
				TestID:  "preview-zoom-out",
				Icon:    lucide.ZoomOut,
				Label:   tr.T("workspace.zoomOut"),
				Variant: ui.IconButtonGhost,
				OnPress: func() {
					z := ws.previewZoom.Get() - 0.25
					if z < 0.25 {
						z = 0.25
					}
					ws.previewZoom.Set(z)
				},
			},
			ui.Button{
				TestID:  "preview-fit",
				Text:    tr.T("zoom.fitToWindow"),
				Variant: ui.ButtonGhost,
				Size:    ui.SizeSmall,
				OnPress: func() { ws.previewZoom.Set(1.0) },
			},
			ui.Button{
				TestID:   "preview-zoom-reset",
				TextFunc: func() string { return fmt.Sprintf("%d%%", int(ws.previewZoom.Get()*100+0.5)) },
				Variant:  ui.ButtonGhost,
				Size:     ui.SizeSmall,
				OnPress:  func() { ws.previewZoom.Set(1.0) },
			},
			ui.IconButton{
				TestID:  "preview-zoom-in",
				Icon:    lucide.ZoomIn,
				Label:   tr.T("workspace.zoomIn"),
				Variant: ui.IconButtonGhost,
				OnPress: func() {
					z := ws.previewZoom.Get() + 0.25
					if z > 4.0 {
						z = 4.0
					}
					ws.previewZoom.Set(z)
				},
			},
		)
	}

	if desktop.CanQuickLook(cx) && item.FilePath != "" {
		actions = append(actions, ui.IconButton{
			TestID:  "preview-quicklook",
			Icon:    lucide.Eye,
			Label:   "Quick Look",
			Variant: ui.IconButtonGhost,
			OnPress: func() { desktop.QuickLook(cx, []string{item.FilePath}, 0) },
		})
	}

	actions = append(actions,
		ui.IconButton{
			TestID:  "preview-open-external",
			Icon:    lucide.ExternalLink,
			Label:   tr.T("contextMenu.openWithDefaultApp"),
			Variant: ui.IconButtonGhost,
			OnPress: func() { _ = ws.svc.OpenWithDefaultApp(item.ID) },
		},
		ui.IconButton{
			TestID:  "preview-close",
			Icon:    lucide.X,
			Label:   tr.T("common.close"),
			Variant: ui.IconButtonGhost,
			OnPress: func() { ws.previewOpen.Set(false) },
		},
	)

	title := item.Name
	if title == "" {
		title = item.Filename
	}

	return nsgocore.View{
		TestID: "preview-toolbar",
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Padding:        nsgocore.Symmetric(8, 12),
			Gap:            10,
		},
		StyleFunc: func() nsgocore.Style {
			if liquidGlassEnabled(cx, host, ws) {
				return glassPanelStyle(cx, 14).Merge(nsgocore.Style{
					Margin: nsgocore.Edges{Top: 8, Left: 12, Right: 12, Bottom: 4},
				})
			}
			return nsgocore.Style{
				Background:  colors.Surface(),
				Borders:     nsgocore.Edges{Bottom: 1},
				BorderColor: colors.Border(),
			}
		},
		Children: []nsgocore.Node{
			nsgocore.Text{
				Content:   title,
				MaxLines:  1,
				Style:     nsgocore.Style{FontSize: 13, FontWeight: ui.Semibold, FlexGrow: 1, FlexShrink: 1},
				StyleFunc: ui.Colored(colors.Text),
			},
			nsgocore.View{
				Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
				Children: actions,
			},
		},
	}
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
			content = ui.Icon(lucide.File, 16, colors.Muted)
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
	return nsgocore.View{
		TestID: "preview-filmstrip-bar",
		StyleFunc: func() nsgocore.Style {
			if liquidGlassEnabled(cx, host, ws) {
				return glassPanelStyle(cx, 14).Merge(nsgocore.Style{
					Margin: nsgocore.Edges{Top: 4, Left: 12, Right: 12, Bottom: 8},
				})
			}
			return nsgocore.Style{
				Background:  colors.Surface(),
				Borders:     nsgocore.Edges{Top: 1},
				BorderColor: colors.Border(),
			}
		},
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
	}
}

func renderPreviewBody(
	cx *nsgocore.Scope,
	host *Host,
	ws *Workspace,
	tr *i18n.Bundle,
	item core.Item,
	kind string,
	stageW, stageH *nsgocore.Signal[float64],
) nsgocore.Node {
	for _, ext := range ws.PreviewExtensions() {
		if ext.CanRender(item) {
			return ext.Render(cx, item)
		}
	}

	if pl := host.MatchPreviewWebView(item); pl != nil {
		return pluginWebViewPreview{
			host:   host,
			pl:     pl,
			item:   item,
			stageW: stageW,
			stageH: stageH,
		}
	}

	ext := itemExtension(item)
	if decoderKind, enabled := nativeRasterDecoder(host, ext); enabled {
		return renderNativeRasterPreview(cx, host, ws, tr, item, decoderKind, stageW, stageH)
	}

	path := item.FilePath
	if path == "" {
		path = ItemImagePath(item)
	}

	switch {
	case kind == "image":
		return renderImageFilePreview(cx, ws, tr, item, path, stageW, stageH)
	case kind == "video" && host.NativeFeature("builtin.video"):
		return nsgocore.Video{
			TestID:     "preview-video",
			Source:     path,
			Controls:   true,
			ResizeMode: nsgocore.Contain,
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{
					Width:  nsgocore.Pt(nsgocore.Points(stageW.Get())),
					Height: nsgocore.Pt(nsgocore.Points(stageH.Get())),
				}
			},
		}
	case kind == "audio" && host.NativeFeature("official.audio-player"):
		return wrapCenteredPreviewStage(stageW, stageH, renderAudioPreview(cx, tr, item, path))
	case isDocumentPreviewExt(ext):
		return renderDocumentPreview(cx, host, ws, tr, item, ext, stageW, stageH)
	default:
		return wrapCenteredPreviewStage(stageW, stageH, renderFallbackPreviewState(cx, ws, tr, item, ""))
	}
}

type pluginWebViewPreview struct {
	host   *Host
	pl     *plugin.Plugin
	item   core.Item
	stageW *nsgocore.Signal[float64]
	stageH *nsgocore.Signal[float64]
}

func (p pluginWebViewPreview) Render(cx *nsgocore.Scope) nsgocore.Node {
	_ = cx.ServeSchemeRequest("bowerplugin", func(r *nsgocore.WebSchemeRequest) *nsgocore.WebSchemeResponse {
		return servePluginSchemeRequest(p.host, p.pl, p.item, r)
	})

	parts := strings.Split(strings.TrimPrefix(p.pl.Manifest.Preview.Entry, "/"), "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	targetURL := "bowerplugin://localhost/" + strings.Join(parts, "/")

	return nsgocore.WebView{
		TestID:    "preview-plugin-webview",
		Incognito: true,
		PinchZoom: p.pl.Manifest.SupportsZoom,
		Source:    nsgocore.WebSrc(targetURL),
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Width:  nsgocore.Pt(nsgocore.Points(p.stageW.Get())),
				Height: nsgocore.Pt(nsgocore.Points(p.stageH.Get())),
			}
		},
	}
}

func fitPreviewSize(availW, availH, natW, natH, zoom float64) (float64, float64) {
	availW = math.Max(availW, 64)
	availH = math.Max(availH, 64)
	zoom = math.Max(zoom, 0.1)
	if natW > 0 && natH > 0 {
		scale := math.Min(availW/natW, availH/natH)
		return natW * scale * zoom, natH * scale * zoom
	}
	return availW * zoom, availH * zoom
}

func wrapCenteredPreviewStage(stageW, stageH *nsgocore.Signal[float64], child nsgocore.Node) nsgocore.Node {
	return nsgocore.View{
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{
				Width:          nsgocore.Pt(nsgocore.Points(stageW.Get())),
				Height:         nsgocore.Pt(nsgocore.Points(stageH.Get())),
				Padding:        nsgocore.All(16),
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
			}
		},
		Children: []nsgocore.Node{child},
	}
}

func renderFallbackPreviewState(cx *nsgocore.Scope, ws *Workspace, tr *i18n.Bundle, item core.Item, detail string) nsgocore.Node {
	ext := strings.ToUpper(itemExtension(item))
	sub := fmt.Sprintf("%s · %s", ext, uikit.FormatBytes(item.Size))
	if detail != "" {
		sub = detail
	}
	return uikit.EmptyState(cx, lucide.FileText, item.Name, sub, tr.T("contextMenu.openWithDefaultApp"), func() {
		_ = ws.svc.OpenWithDefaultApp(item.ID)
	}, "preview-file-fallback")
}

func renderZoomableImage(
	ws *Workspace,
	stageW, stageH *nsgocore.Signal[float64],
	natW, natH *nsgocore.Signal[float64],
	sourceFunc func() nsgocore.ImageSource,
	onError func(error),
) nsgocore.Node {
	return ui.ScrollView{
		Style: ui.FillRest,
		ContentStyle: nsgocore.Style{
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{
						MinWidth:       nsgocore.Pt(nsgocore.Points(stageW.Get())),
						MinHeight:      nsgocore.Pt(nsgocore.Points(stageH.Get())),
						Padding:        nsgocore.All(16),
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
					}
				},
				Children: []nsgocore.Node{
					nsgocore.Image{
						TestID:     "preview-image",
						SourceFunc: sourceFunc,
						ResizeMode: nsgocore.Contain,
						StyleFunc: func() nsgocore.Style {
							availW := math.Max(64, stageW.Get()-32)
							availH := math.Max(64, stageH.Get()-32)
							dw, dh := fitPreviewSize(availW, availH, natW.Get(), natH.Get(), ws.previewZoom.Get())
							return nsgocore.Style{
								Width:  nsgocore.Pt(nsgocore.Points(dw)),
								Height: nsgocore.Pt(nsgocore.Points(dh)),
							}
						},
						OnLoad: func(sz nsgocore.Size) {
							if sz.Width > 0 && sz.Height > 0 {
								natW.Set(float64(sz.Width))
								natH.Set(float64(sz.Height))
							}
						},
						OnError: onError,
					},
				},
			},
		},
	}
}

func renderImageFilePreview(
	cx *nsgocore.Scope,
	ws *Workspace,
	tr *i18n.Bundle,
	item core.Item,
	primaryPath string,
	stageW, stageH *nsgocore.Signal[float64],
) nsgocore.Node {
	natW := nsgocore.NewSignal(cx, float64(item.Width))
	natH := nsgocore.NewSignal(cx, float64(item.Height))
	useFallback := nsgocore.NewSignal(cx, false)
	loadErr := nsgocore.NewSignal(cx, "")
	thumbPath := ""
	if item.HasThumbnail && item.ItemPath != "" {
		thumbPath = core.ResolveThumbnailPath(item.ItemPath)
	}

	if primaryPath == "" {
		return wrapCenteredPreviewStage(stageW, stageH, renderFallbackPreviewState(cx, ws, tr, item, tr.T("preview.imageLoadFailed")))
	}

	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if msg := loadErr.Get(); msg != "" {
			return wrapCenteredPreviewStage(stageW, stageH, renderFallbackPreviewState(cx, ws, tr, item, msg))
		}
		return renderZoomableImage(
			ws,
			stageW,
			stageH,
			natW,
			natH,
			func() nsgocore.ImageSource {
				if useFallback.Get() && thumbPath != "" {
					return nsgocore.Src(thumbPath)
				}
				return nsgocore.Src(primaryPath)
			},
			func(err error) {
				if !useFallback.Get() && thumbPath != "" && thumbPath != primaryPath {
					useFallback.Set(true)
					return
				}
				if err != nil {
					loadErr.Set(err.Error())
				} else {
					loadErr.Set(tr.T("preview.imageLoadFailed"))
				}
			},
		)
	})
}

func renderNativeRasterPreview(
	cx *nsgocore.Scope,
	host *Host,
	ws *Workspace,
	tr *i18n.Bundle,
	item core.Item,
	decoderKind string,
	stageW, stageH *nsgocore.Signal[float64],
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	natW := nsgocore.NewSignal(cx, float64(item.Width))
	natH := nsgocore.NewSignal(cx, float64(item.Height))
	rgbaSig := nsgocore.NewSignalFunc[*image.RGBA](cx, nil, nil)
	verSig := nsgocore.NewSignal[uint64](cx, 0)
	loadingSig := nsgocore.NewSignal(cx, true)
	errSig := nsgocore.NewSignal(cx, "")
	useThumbFallback := nsgocore.NewSignal(cx, false)

	thumbPath := ItemImagePath(item)
	path := item.FilePath

	var cancelled atomic.Bool
	cx.Cleanup(func() { cancelled.Store(true) })

	decode := func() {
		if path == "" {
			if thumbPath != "" {
				useThumbFallback.Set(true)
			} else {
				errSig.Set(tr.T("preview.imageLoadFailed"))
			}
			loadingSig.Set(false)
			return
		}
		var img image.Image
		var w, h int
		var err error
		switch decoderKind {
		case "psd":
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
		}
		rgba := imageToRGBA(img)
		if rgba != nil && (w <= 0 || h <= 0) {
			w, h = rgba.Bounds().Dx(), rgba.Bounds().Dy()
		}
		deliver := func() {
			if cancelled.Load() {
				return
			}
			if err != nil || rgba == nil {
				if thumbPath != "" {
					useThumbFallback.Set(true)
				} else if err != nil {
					errSig.Set(err.Error())
				} else {
					errSig.Set(tr.T("preview.imageLoadFailed"))
				}
				loadingSig.Set(false)
				return
			}
			if w > 0 && h > 0 {
				natW.Set(float64(w))
				natH.Set(float64(h))
			}
			verSig.Set(verSig.Get() + 1)
			rgbaSig.Set(rgba)
			loadingSig.Set(false)
		}
		if host != nil && !host.syncLoad {
			host.Post(deliver)
		} else {
			deliver()
		}
	}

	if host == nil || host.syncLoad {
		decode()
	} else {
		go decode()
	}

	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if loadingSig.Get() {
			return wrapCenteredPreviewStage(stageW, stageH, nsgocore.View{
				TestID: "preview-loading",
				Style:  nsgocore.Style{AlignItems: nsgocore.AlignCenter, Gap: 10},
				Children: []nsgocore.Node{
					ui.Spinner{Size: 28},
					ui.Text(item.Name, 12, ui.Regular, colors.Muted),
				},
			})
		}
		if msg := errSig.Get(); msg != "" {
			return wrapCenteredPreviewStage(stageW, stageH, renderFallbackPreviewState(cx, ws, tr, item, msg))
		}
		return renderZoomableImage(
			ws,
			stageW,
			stageH,
			natW,
			natH,
			func() nsgocore.ImageSource {
				if useThumbFallback.Get() && thumbPath != "" {
					return nsgocore.Src(thumbPath)
				}
				return nsgocore.ImageSource{
					Pixels:  rgbaSig.Get(),
					Version: verSig.Get(),
				}
			},
			func(err error) {
				if !useThumbFallback.Get() && thumbPath != "" {
					useThumbFallback.Set(true)
					return
				}
				if err != nil {
					errSig.Set(err.Error())
				}
			},
		)
	})
}

func renderDocumentPreview(
	cx *nsgocore.Scope,
	host *Host,
	ws *Workspace,
	tr *i18n.Bundle,
	item core.Item,
	ext string,
	stageW, stageH *nsgocore.Signal[float64],
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	textSig := nsgocore.NewSignal(cx, "")
	errSig := nsgocore.NewSignal(cx, "")
	loadingSig := nsgocore.NewSignal(cx, true)

	if ext == "prompt" && strings.TrimSpace(item.Prompt) != "" {
		textSig.Set(item.Prompt)
		loadingSig.Set(false)
	} else if item.FilePath == "" {
		errSig.Set(tr.T("preview.imageLoadFailed"))
		loadingSig.Set(false)
	} else {
		path := item.FilePath
		var cancelled atomic.Bool
		cx.Cleanup(func() { cancelled.Store(true) })
		loadDoc := func() {
			data, err := readPreviewFilePrefix(path, maxDocumentPreviewBytes+1)
			if err == nil && len(data) > maxDocumentPreviewBytes {
				data = nil
				err = fmt.Errorf("document exceeds the 16 MiB preview limit")
			}
			deliver := func() {
				if cancelled.Load() {
					return
				}
				if err != nil {
					errSig.Set(err.Error())
				} else {
					textSig.Set(string(data))
				}
				loadingSig.Set(false)
			}
			if host != nil && !host.syncLoad {
				host.Post(deliver)
			} else {
				deliver()
			}
		}
		if host == nil || host.syncLoad {
			loadDoc()
		} else {
			go loadDoc()
		}
	}

	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if loadingSig.Get() {
			return wrapCenteredPreviewStage(stageW, stageH, ui.Spinner{Size: 28})
		}
		if msg := errSig.Get(); msg != "" {
			return wrapCenteredPreviewStage(stageW, stageH, renderFallbackPreviewState(cx, ws, tr, item, msg))
		}
		return ui.ScrollView{
			TestID: "preview-document",
			Style:  ui.FillRest,
			ContentStyle: nsgocore.Style{
				Width:      nsgocore.Pct(100),
				Padding:    nsgocore.Symmetric(24, 36),
				AlignItems: nsgocore.AlignCenter,
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{
						Width:    nsgocore.Pct(100),
						MaxWidth: nsgocore.Pt(820),
						Gap:      8,
					},
					Children: []nsgocore.Node{
						nsgocore.Text{
							Content:    textSig.Get(),
							Selectable: nsgocore.SelectableOn,
							Style:      nsgocore.Style{FontSize: 13, LineHeight: 20, Width: nsgocore.Pct(100)},
							StyleFunc:  ui.Colored(colors.Text),
						},
					},
				},
			},
		}
	})
}

func readPreviewFilePrefix(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, limit))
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

func renderAudioPreview(cx *nsgocore.Scope, tr *i18n.Bundle, item core.Item, path string) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	pos := nsgocore.NewSignal(cx, time.Duration(0))
	dur := nsgocore.NewSignal(cx, time.Duration(0))
	playing := nsgocore.NewSignal(cx, false)

	player := audio.NewPlayer(cx, audio.Source{URI: path}, audio.PlayerOptions{
		OnLoad: func(d time.Duration) { dur.Set(d) },
		OnProgress: func(p, d time.Duration) {
			pos.Set(p)
			if d > 0 {
				dur.Set(d)
			}
		},
		OnEnd: func() { playing.Set(false) },
	})
	cx.Cleanup(player.Close)

	return nsgocore.View{
		TestID: "preview-audio",
		Style: nsgocore.Style{
			Width:        nsgocore.Pt(420),
			Padding:      nsgocore.All(24),
			CornerRadius: 14,
			Gap:          14,
			BorderWidth:  1,
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Border()}
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 10},
				Children: []nsgocore.Node{
					ui.Icon(lucide.Music, 24, colors.Accent),
					nsgocore.View{
						Style: nsgocore.Style{Gap: 2},
						Children: []nsgocore.Node{
							ui.Text(item.Name, 14, ui.Semibold, colors.Text),
							ui.Text(tr.T("preview.audioHint"), 11, ui.Regular, colors.Muted),
						},
					},
				},
			},
			ui.Slider{
				Label: tr.T("preview.audioHint"),
				Min:   0,
				MaxFunc: func() float64 {
					d := dur.Get().Seconds()
					if d <= 0 {
						return 1
					}
					return d
				},
				Value: func() float64 { return pos.Get().Seconds() },
				OnChange: func(sec float64) {
					player.Seek(time.Duration(sec * float64(time.Second)))
				},
			},
			nsgocore.View{
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
				},
				Children: []nsgocore.Node{
					ui.Textf(func() string {
						return formatDuration(pos.Get()) + " / " + formatDuration(dur.Get())
					}, 12, ui.Regular, colors.Muted),
					ui.Button{
						TestID: "preview-audio-toggle",
						TextFunc: func() string {
							if playing.Get() {
								return tr.T("preview.video.pause")
							}
							return tr.T("preview.video.play")
						},
						Variant: ui.ButtonPrimary,
						OnPress: func() {
							if playing.Get() {
								player.Pause()
								playing.Set(false)
								return
							}
							player.Play(func(err error) {
								if err == nil {
									playing.Set(true)
								}
							})
						},
					},
				},
			},
		},
	}
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	secs := int(d.Seconds())
	return fmt.Sprintf("%d:%02d", secs/60, secs%60)
}
