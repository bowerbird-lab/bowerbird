package preview

import (
	"fmt"
	"image"
	"io"
	"math"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"bowerbird/pkg/thumb"
	appui "bowerbird/pkg/ui"
	"github.com/owocc/bowerbird/shared/icons"

	"github.com/nsgo-dev/nsgo/audio"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func RenderContent(cx *nsgocore.Scope, rawSpec Spec, ctrl *Controller) nsgocore.Node {
	spec := rawSpec.withDefaults()
	if ctrl == nil {
		ctrl = NewController(cx, spec.Options)
	}
	vp := ctrl.State
	item := spec.Item

	if item.CustomRender != nil {
		return item.CustomRender(cx, vp)
	}

	if item.Kind == KindWebView && item.WebView != nil {
		return webViewPreview{
			cfg: item.WebView,
			vp:  vp,
		}
	}

	switch item.Kind {
	case KindRaster:
		return renderRasterPreview(cx, spec, ctrl, item)
	case KindImage:
		return renderImagePreview(cx, spec, ctrl, item)
	case KindVideo:
		return nsgocore.View{
			StyleFunc: func() nsgocore.Style {
				st := vp()
				return nsgocore.Style{
					Width:      nsgocore.Pt(nsgocore.Points(st.StageWidth)),
					Height:     nsgocore.Pt(nsgocore.Points(st.StageHeight)),
					Background: nsgocore.Transparent,
					Overflow:   nsgocore.Hidden,
				}
			},
			Children: []nsgocore.Node{
				nsgocore.Video{
					TestID:     "preview-video",
					Source:     item.FilePath,
					Controls:   true,
					ResizeMode: nsgocore.Contain,
					OnLoad: func(info nsgocore.VideoInfo) {
						if info.Size.Width > 0 && info.Size.Height > 0 {
							ctrl.SetNaturalSize(float64(info.Size.Width), float64(info.Size.Height))
						}
					},
					StyleFunc: func() nsgocore.Style {
						st := vp()
						rect := st.ImageRect()
						return nsgocore.Style{
							Position:   nsgocore.Absolute,
							Left:       nsgocore.Pt(rect.Origin.X),
							Top:        nsgocore.Pt(rect.Origin.Y),
							Width:      nsgocore.Pt(rect.Size.Width),
							Height:     nsgocore.Pt(rect.Size.Height),
							Background: nsgocore.Transparent,
						}
					},
				},
			},
		}
	case KindAudio:
		return wrapCenteredStage(vp, renderAudioPreview(cx, spec.Labels, item))
	case KindDocument:
		return renderDocumentPreview(cx, spec, vp, item)
	default:
		return wrapCenteredStage(vp, renderFallbackState(cx, spec, item, item.Detail, vp))
	}
}

type webViewPreview struct {
	cfg *WebViewConfig
	vp  func() ViewportState
}

func (p webViewPreview) Render(cx *nsgocore.Scope) nsgocore.Node {
	if p.cfg.Scheme != "" && p.cfg.SchemeHandler != nil {
		_ = cx.ServeSchemeRequest(p.cfg.Scheme, p.cfg.SchemeHandler)
	}
	colors := ui.ColorsOf(cx)
	return nsgocore.WebView{
		TestID:    "preview-plugin-webview",
		Incognito: p.cfg.Incognito,
		PinchZoom: p.cfg.PinchZoom,
		Source:    nsgocore.WebSrc(p.cfg.URL),
		StyleFunc: func() nsgocore.Style {
			st := p.vp()
			return nsgocore.Style{
				Width:      nsgocore.Pt(nsgocore.Points(st.StageWidth)),
				Height:     nsgocore.Pt(nsgocore.Points(st.StageHeight)),
				Background: colors.Background(),
			}
		},
	}
}

func wrapCenteredStage(vp func() ViewportState, child nsgocore.Node) nsgocore.Node {
	return nsgocore.View{
		StyleFunc: func() nsgocore.Style {
			st := vp()
			return nsgocore.Style{
				Width:          nsgocore.Pt(nsgocore.Points(st.StageWidth)),
				Height:         nsgocore.Pt(nsgocore.Points(st.StageHeight)),
				Padding:        nsgocore.All(16),
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
			}
		},
		Children: []nsgocore.Node{child},
	}
}

func renderFallbackState(cx *nsgocore.Scope, spec Spec, item Item, detail string, vp func() ViewportState) nsgocore.Node {
	ext := strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(item.Extension), "."))
	sub := detail
	if sub == "" {
		if ext != "" {
			sub = fmt.Sprintf("%s · %s", ext, appui.FormatBytes(item.Size))
		} else {
			sub = appui.FormatBytes(item.Size)
		}
	}
	var onOpen func()
	if spec.OnOpenExternal != nil {
		onOpen = func() { spec.OnOpenExternal(item) }
	}
	colors := ui.ColorsOf(cx)
	var styleOverride []thumb.FileIconStyle
	if spec.ResolveFileIcon != nil {
		styleOverride = []thumb.FileIconStyle{spec.ResolveFileIcon(item.Extension, string(item.Kind))}
	}
	sizeFn := func() nsgocore.Points {
		if vp == nil {
			return 84
		}
		st := vp()
		dim := math.Min(st.StageWidth, st.StageHeight)
		if dim <= 0 {
			return 84
		}
		sz := math.Round(dim * 0.22)
		if sz < 72 {
			sz = 72
		} else if sz > 160 {
			sz = 160
		}
		return nsgocore.Points(sz)
	}
	children := []nsgocore.Node{
		thumb.FileIconFunc(cx, item.Extension, string(item.Kind), sizeFn, styleOverride...),
	}
	if item.Name != "" {
		children = append(children, appui.Text(item.Name, 15, ui.Semibold, colors.Text))
	}
	if sub != "" {
		children = append(children, nsgocore.Text{
			Content: sub,
			Style: nsgocore.Style{
				FontSize:   13,
				LineHeight: 18,
				TextAlign:  nsgocore.TextAlignCenter,
				MaxWidth:   nsgocore.Pt(340),
			},
			StyleFunc: appui.Colored(colors.Muted),
		})
	}
	if spec.Labels.OpenWithDefault != "" && onOpen != nil {
		children = append(children, ui.Button{
			TestID:  "preview-file-fallback-action",
			Text:    spec.Labels.OpenWithDefault,
			Variant: ui.ButtonPrimary,
			OnPress: onOpen,
			Style:   nsgocore.Style{Margin: nsgocore.Edges{Top: 6}},
		})
	}
	return nsgocore.View{
		TestID: "preview-file-fallback",
		Style: nsgocore.Style{
			Width:          nsgocore.Pct(100),
			Height:         nsgocore.Pct(100),
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			Gap:            10,
			Padding:        nsgocore.All(24),
		},
		Children: children,
	}
}

func ViewportImage(
	ctrl *Controller,
	sourceFunc func() nsgocore.ImageSource,
	onError func(error),
) nsgocore.Node {
	return renderViewportImage(ctrl, sourceFunc, nsgocore.ImageSource{}, onError)
}

type ImageFrameHost struct {
	ctrl           *Controller
	srcSig         *nsgocore.Signal[nsgocore.ImageSource]
	placeholderSig *nsgocore.Signal[nsgocore.ImageSource]
	fallbackPath   *nsgocore.Signal[string]
	useFallback    *nsgocore.Signal[bool]
	verSig         *nsgocore.Signal[uint64]
	hasSig         *nsgocore.Signal[bool]
}

func NewImageFrameHost(cx *nsgocore.Scope, ctrl *Controller) *ImageFrameHost {
	return &ImageFrameHost{
		ctrl:           ctrl,
		srcSig:         nsgocore.NewSignalFunc(cx, nsgocore.ImageSource{}, nil),
		placeholderSig: nsgocore.NewSignalFunc(cx, nsgocore.ImageSource{}, nil),
		fallbackPath:   nsgocore.NewSignal(cx, ""),
		useFallback:    nsgocore.NewSignal(cx, false),
		verSig:         nsgocore.NewSignal[uint64](cx, 0),
		hasSig:         nsgocore.NewSignal(cx, false),
	}
}

func (h *ImageFrameHost) SetRGBA(rgba *image.RGBA) {
	if h == nil || rgba == nil {
		return
	}
	w := rgba.Bounds().Dx()
	hPx := rgba.Bounds().Dy()
	if h.ctrl != nil && w > 0 && hPx > 0 {
		h.ctrl.SetNaturalSize(float64(w), float64(hPx))
	}
	nextVer := h.verSig.Get() + 1
	h.verSig.Set(nextVer)
	h.placeholderSig.Set(nsgocore.ImageSource{})
	h.fallbackPath.Set("")
	h.useFallback.Set(false)
	h.srcSig.Set(nsgocore.ImageSource{
		Pixels:  rgba,
		Version: nextVer,
	})
	h.hasSig.Set(true)
}

func (h *ImageFrameHost) SetFile(path, placeholderPath string, natW, natH int) {
	if h == nil {
		return
	}
	path = strings.TrimSpace(path)
	placeholderPath = strings.TrimSpace(placeholderPath)
	if path == "" {
		path = placeholderPath
	}
	if path == "" {
		return
	}
	if h.ctrl != nil && natW > 0 && natH > 0 {
		h.ctrl.SetNaturalSize(float64(natW), float64(natH))
	}
	nextVer := h.verSig.Get() + 1
	h.verSig.Set(nextVer)
	var ph nsgocore.ImageSource
	if placeholderPath != "" && placeholderPath != path {
		ph = nsgocore.Src(placeholderPath)
		h.fallbackPath.Set(placeholderPath)
	} else {
		h.fallbackPath.Set("")
	}
	h.placeholderSig.Set(ph)
	h.useFallback.Set(false)
	src := nsgocore.Src(path)
	src.Version = nextVer
	h.srcSig.Set(src)
	h.hasSig.Set(true)
}

func (h *ImageFrameHost) SetSource(src nsgocore.ImageSource, natW, natH int) {
	if h == nil {
		return
	}
	if h.ctrl != nil && natW > 0 && natH > 0 {
		h.ctrl.SetNaturalSize(float64(natW), float64(natH))
	}
	nextVer := h.verSig.Get() + 1
	h.verSig.Set(nextVer)
	h.placeholderSig.Set(nsgocore.ImageSource{})
	h.fallbackPath.Set("")
	h.useFallback.Set(false)
	src.Version = nextVer
	h.srcSig.Set(src)
	h.hasSig.Set(true)
}

func (h *ImageFrameHost) Clear() {
	if h == nil {
		return
	}
	h.hasSig.Set(false)
	h.useFallback.Set(false)
	h.fallbackPath.Set("")
	h.placeholderSig.Set(nsgocore.ImageSource{})
	h.srcSig.Set(nsgocore.ImageSource{})
}

func (h *ImageFrameHost) HasFrame() bool {
	if h == nil {
		return false
	}
	return h.hasSig.Get()
}

func (h *ImageFrameHost) Render(onError func(error)) nsgocore.Node {
	if h == nil {
		return nil
	}
	return renderViewportImage(
		h.ctrl,
		func() nsgocore.ImageSource {
			_ = h.verSig.Get()
			if h.useFallback.Get() {
				if fb := h.fallbackPath.Get(); fb != "" {
					return nsgocore.Src(fb)
				}
			}
			return h.srcSig.Get()
		},
		h.placeholderSig.GetUntracked(),
		func(err error) {
			if !h.useFallback.Get() && h.fallbackPath.Get() != "" {
				h.useFallback.Set(true)
				return
			}
			if onError != nil {
				onError(err)
			}
		},
	)
}

func renderViewportImage(
	ctrl *Controller,
	sourceFunc func() nsgocore.ImageSource,
	placeholder nsgocore.ImageSource,
	onError func(error),
) nsgocore.Node {
	vp := ctrl.State
	return nsgocore.View{
		PointerEvents: nsgocore.PointerEventsNone,
		StyleFunc: func() nsgocore.Style {
			st := vp()
			return nsgocore.Style{
				Width:    nsgocore.Pt(nsgocore.Points(st.StageWidth)),
				Height:   nsgocore.Pt(nsgocore.Points(st.StageHeight)),
				Overflow: nsgocore.Hidden,
			}
		},
		Children: []nsgocore.Node{
			nsgocore.Image{
				TestID:      "preview-image",
				SourceFunc:  sourceFunc,
				Placeholder: placeholder,
				ResizeMode:  nsgocore.Contain,
				StyleFunc: func() nsgocore.Style {
					st := vp()
					rect := st.ImageRect()
					style := nsgocore.Style{
						Position: nsgocore.Absolute,
						Left:     nsgocore.Pt(rect.Origin.X),
						Top:      nsgocore.Pt(rect.Origin.Y),
						Width:    nsgocore.Pt(rect.Size.Width),
						Height:   nsgocore.Pt(rect.Size.Height),
					}
					if math.Abs(st.Rotation) > 1e-5 {
						style.Transform = nsgocore.Transform{
							Rotate: float32(st.Rotation * 180 / math.Pi),
						}
					}
					return style
				},
				OnLoad: func(sz nsgocore.Size) {
					if sz.Width > 0 && sz.Height > 0 {
						ctrl.SetNaturalSize(float64(sz.Width), float64(sz.Height))
					}
				},
				OnError: onError,
			},
		},
	}
}

func renderImagePreview(cx *nsgocore.Scope, spec Spec, ctrl *Controller, item Item) nsgocore.Node {
	useFallback := nsgocore.NewSignal(cx, false)
	loadErr := nsgocore.NewSignal(cx, "")
	primaryPath := item.FilePath
	thumbPath := item.ThumbPath

	if primaryPath == "" {
		return wrapCenteredStage(ctrl.State, renderFallbackState(cx, spec, item, spec.Labels.ImageLoadFailed, ctrl.State))
	}

	var placeholder nsgocore.ImageSource
	if thumbPath != "" && thumbPath != primaryPath {
		placeholder = nsgocore.Src(thumbPath)
	}

	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if msg := loadErr.Get(); msg != "" {
			return wrapCenteredStage(ctrl.State, renderFallbackState(cx, spec, item, msg, ctrl.State))
		}
		return renderViewportImage(
			ctrl,
			func() nsgocore.ImageSource {
				if useFallback.Get() && thumbPath != "" {
					return nsgocore.Src(thumbPath)
				}
				return nsgocore.Src(primaryPath)
			},
			placeholder,
			func(err error) {
				if !useFallback.Get() && thumbPath != "" && thumbPath != primaryPath {
					useFallback.Set(true)
					return
				}
				if err != nil {
					loadErr.Set(err.Error())
				} else {
					loadErr.Set(spec.Labels.ImageLoadFailed)
				}
			},
		)
	})
}

func renderRasterPreview(cx *nsgocore.Scope, spec Spec, ctrl *Controller, item Item) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	rgbaSig := nsgocore.NewSignalFunc[*image.RGBA](cx, nil, nil)
	verSig := nsgocore.NewSignal[uint64](cx, 0)
	loadingSig := nsgocore.NewSignal(cx, true)
	errSig := nsgocore.NewSignal(cx, "")
	useThumbFallback := nsgocore.NewSignal(cx, false)

	thumbPath := item.ThumbPath
	path := item.FilePath

	var cancelled atomic.Bool
	cx.Cleanup(func() { cancelled.Store(true) })

	decode := func() {
		if path == "" || spec.DecodePixels == nil {
			if thumbPath != "" {
				useThumbFallback.Set(true)
			} else {
				errSig.Set(spec.Labels.ImageLoadFailed)
			}
			loadingSig.Set(false)
			return
		}
		rgba, w, h, err := spec.DecodePixels(path)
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
					errSig.Set(spec.Labels.ImageLoadFailed)
				}
				loadingSig.Set(false)
				return
			}
			if w > 0 && h > 0 {
				ctrl.SetNaturalSize(float64(w), float64(h))
			}
			verSig.Set(verSig.Get() + 1)
			rgbaSig.Set(rgba)
			loadingSig.Set(false)
		}
		if spec.SyncMode {
			deliver()
		} else {
			spec.PostUI(deliver)
		}
	}

	if spec.SyncMode {
		decode()
	} else {
		go decode()
	}

	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if loadingSig.Get() {
			return wrapCenteredStage(ctrl.State, nsgocore.View{
				TestID: "preview-loading",
				Style:  nsgocore.Style{AlignItems: nsgocore.AlignCenter, Gap: 10},
				Children: []nsgocore.Node{
					ui.Spinner{Size: 28},
					appui.Text(item.Name, 12, ui.Regular, colors.Muted),
				},
			})
		}
		if msg := errSig.Get(); msg != "" {
			return wrapCenteredStage(ctrl.State, renderFallbackState(cx, spec, item, msg, ctrl.State))
		}
		return renderViewportImage(
			ctrl,
			func() nsgocore.ImageSource {
				if useThumbFallback.Get() && thumbPath != "" {
					return nsgocore.Src(thumbPath)
				}
				return nsgocore.ImageSource{
					Pixels:  rgbaSig.Get(),
					Version: verSig.Get(),
				}
			},
			nsgocore.ImageSource{},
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

func renderDocumentPreview(cx *nsgocore.Scope, spec Spec, vp func() ViewportState, item Item) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	textSig := nsgocore.NewSignal(cx, "")
	errSig := nsgocore.NewSignal(cx, "")
	loadingSig := nsgocore.NewSignal(cx, true)

	if strings.TrimSpace(item.InlineText) != "" {
		textSig.Set(item.InlineText)
		loadingSig.Set(false)
	} else if item.FilePath == "" {
		errSig.Set(spec.Labels.ImageLoadFailed)
		loadingSig.Set(false)
	} else {
		path := item.FilePath
		limit := spec.MaxDocBytes
		var cancelled atomic.Bool
		cx.Cleanup(func() { cancelled.Store(true) })
		loadDoc := func() {
			data, err := readFilePrefix(path, limit+1)
			if err == nil && int64(len(data)) > limit {
				data = nil
				err = fmt.Errorf("%s", spec.Labels.DocumentTooLarge)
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
			if spec.SyncMode {
				deliver()
			} else {
				spec.PostUI(deliver)
			}
		}
		if spec.SyncMode {
			loadDoc()
		} else {
			go loadDoc()
		}
	}

	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if loadingSig.Get() {
			return wrapCenteredStage(vp, ui.Spinner{Size: 28})
		}
		if msg := errSig.Get(); msg != "" {
			return wrapCenteredStage(vp, renderFallbackState(cx, spec, item, msg, vp))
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
							StyleFunc:  appui.Colored(colors.Text),
						},
					},
				},
			},
		}
	})
}

var previewHTTPClient = &http.Client{Timeout: 15 * time.Second}

func readFilePrefix(path string, limit int64) ([]byte, error) {
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		resp, err := previewHTTPClient.Get(path)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		return io.ReadAll(io.LimitReader(resp.Body, limit))
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, limit))
}

func renderAudioPreview(cx *nsgocore.Scope, labels Labels, item Item) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	pos := nsgocore.NewSignal(cx, time.Duration(0))
	dur := nsgocore.NewSignal(cx, time.Duration(0))
	playing := nsgocore.NewSignal(cx, false)

	player := audio.NewPlayer(cx, audio.Source{URI: item.FilePath}, audio.PlayerOptions{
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

	return appui.SurfaceBox(cx, appui.SurfaceBoxSpec{
		TestID: "preview-audio",
		Style: nsgocore.Style{
			Width:        nsgocore.Pt(420),
			Padding:      nsgocore.All(24),
			CornerRadius: 14,
			Gap:          14,
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 10},
				Children: []nsgocore.Node{
					icons.Node(icons.Music, 24, colors.Accent),
					nsgocore.View{
						Style: nsgocore.Style{Gap: 2},
						Children: []nsgocore.Node{
							appui.Text(item.Name, 14, ui.Semibold, colors.Text),
							appui.Text(labels.AudioHint, 11, ui.Regular, colors.Muted),
						},
					},
				},
			},
			appui.Slider(appui.SliderSpec{
				Label: labels.AudioHint,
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
			}),
			nsgocore.View{
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
				},
				Children: []nsgocore.Node{
					appui.Textf(func() string {
						return formatDuration(pos.Get()) + " / " + formatDuration(dur.Get())
					}, 12, ui.Regular, colors.Muted),
					appui.Button(appui.ButtonSpec{
						TestID: "preview-audio-toggle",
						TextFunc: func() string {
							if playing.Get() {
								return labels.Pause
							}
							return labels.Play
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
					}),
				},
			},
		},
	})
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	secs := int(d.Seconds())
	return fmt.Sprintf("%d:%02d", secs/60, secs%60)
}
