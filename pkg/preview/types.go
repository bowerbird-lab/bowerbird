// Package preview provides a decoupled, center-stage media preview module for
// NSGo applications. It separates input handling and viewport mathematics into a
// renderless interaction layer (Controller and Renderless) whose reactive
// ViewportState drives the rendering layer (RenderContent / Render) as well as
// optional sibling overlay layers.
package preview

import (
	"image"

	appui "bowerbird/pkg/ui"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

// Kind classifies the preview renderer strategy for an item.
type Kind string

const (
	KindImage    Kind = "image"
	KindRaster   Kind = "raster"
	KindVideo    Kind = "video"
	KindAudio    Kind = "audio"
	KindDocument Kind = "document"
	KindWebView  Kind = "webview"
	KindCustom   Kind = "custom"
	KindFallback Kind = "fallback"
)

const (
	DefaultMinZoom          = 0.25
	DefaultMaxZoom          = 8.0
	DefaultZoomStep         = 0.25
	DefaultDoubleClickZoom  = 2.0
	DefaultStagePadding     = 16.0
	DefaultStageWidth       = 800.0
	DefaultStageHeight      = 560.0
	DefaultPanStep          = 48.0
	DefaultWheelSensitivity = 0.004
	DefaultMaxDocumentBytes = 16 << 20
)

// WheelMode controls how non-touchpad mouse wheel events behave on zoomable content.
type WheelMode uint8

const (
	// WheelZoom zooms around the pointer cursor on mouse wheel turns, while
	// touchpad scrolls pan (unless Ctrl/Cmd is held).
	WheelZoom WheelMode = iota
	// WheelPan pans on mouse wheel turns unless Ctrl/Cmd is held.
	WheelPan
)

// WebViewConfig configures an embedded WebView preview plugin or page.
type WebViewConfig struct {
	URL           string
	Scheme        string
	SchemeHandler func(*nsgocore.WebSchemeRequest) *nsgocore.WebSchemeResponse
	PinchZoom     bool
	Incognito     bool
}

// Item describes a single media item rendered in the center preview stage.
type Item struct {
	ID           string
	Name         string
	Extension    string
	Size         int64
	Kind         Kind
	FilePath     string
	ThumbPath    string
	Width        int
	Height       int
	InlineText   string
	Detail       string
	AllowZoom    bool
	WebView      *WebViewConfig
	CustomRender func(cx *nsgocore.Scope, vp func() ViewportState) nsgocore.Node
}

// SupportsZoom reports whether the item uses interactive zoom/pan viewport state.
func (it Item) SupportsZoom() bool {
	return it.Kind == KindImage || it.Kind == KindRaster || it.AllowZoom
}

// Labels holds UI copy for the preview rendering layer so callers can plug in i18n.
type Labels struct {
	AudioHint        string
	Play             string
	Pause            string
	OpenWithDefault  string
	ImageLoadFailed  string
	DocumentTooLarge string
}

func (l Labels) withDefaults() Labels {
	if l.AudioHint == "" {
		l.AudioHint = "Audio preview"
	}
	if l.Play == "" {
		l.Play = "Play"
	}
	if l.Pause == "" {
		l.Pause = "Pause"
	}
	if l.OpenWithDefault == "" {
		l.OpenWithDefault = "Open with default app"
	}
	if l.ImageLoadFailed == "" {
		l.ImageLoadFailed = "Failed to load preview"
	}
	if l.DocumentTooLarge == "" {
		l.DocumentTooLarge = "document exceeds the 16 MiB preview limit"
	}
	return l
}

// Options configures the renderless interaction controller.
type Options struct {
	MinZoom          float64
	MaxZoom          float64
	ZoomStep         float64
	DoubleClickZoom  float64 // Set < 0 to disable double-click zoom toggle.
	StagePadding     float64
	DefaultStageSize nsgocore.Size
	WheelMode        WheelMode
	WheelSensitivity float64
	PanStep          float64

	// EnableSpacePan lets holding Space activate hand/pan mode and consume Space.
	// Leave false when the host app binds Space to close/toggle the preview modal.
	EnableSpacePan bool
	// PanWithoutZoom allows pointer dragging and touchpad panning even at 1.0x zoom.
	PanWithoutZoom bool
	// FreePan disables automatic edge clamping so content can be dragged freely.
	FreePan bool
	// AllowRotate tracks two-finger rotation gestures in ViewportState.Rotation.
	AllowRotate bool
	// AutoFocus focuses the renderless stage container on pointer press so
	// subsequent keyboard events route directly to it.
	AutoFocus bool

	OnNavigate     func(delta int)
	// OnPageNavigate is invoked on Up/Down arrow keys when the viewport is not
	// zoomed or pannable (for switching pages inside a grouped item). Returning
	// true consumes the key event.
	OnPageNavigate func(delta int) bool
	OnDismiss      func()
	OnKeyDown  func(nsgocore.KeyEvent) bool
	OnKeyUp    func(nsgocore.KeyEvent)
}

func (o Options) withDefaults() Options {
	if o.MinZoom <= 0 {
		o.MinZoom = DefaultMinZoom
	}
	if o.MaxZoom < o.MinZoom {
		o.MaxZoom = DefaultMaxZoom
	}
	if o.ZoomStep <= 0 {
		o.ZoomStep = DefaultZoomStep
	}
	if o.DoubleClickZoom == 0 {
		o.DoubleClickZoom = DefaultDoubleClickZoom
	}
	if o.StagePadding == 0 {
		o.StagePadding = DefaultStagePadding
	} else if o.StagePadding < 0 {
		o.StagePadding = 0
	}
	if o.DefaultStageSize.Width <= 0 {
		o.DefaultStageSize.Width = DefaultStageWidth
	}
	if o.DefaultStageSize.Height <= 0 {
		o.DefaultStageSize.Height = DefaultStageHeight
	}
	if o.WheelSensitivity <= 0 {
		o.WheelSensitivity = DefaultWheelSensitivity
	}
	if o.PanStep <= 0 {
		o.PanStep = DefaultPanStep
	}
	return o
}

// ViewportState contains the reactive response values computed by the renderless
// interaction layer and consumed by the rendering layer (and sibling overlay layers).
type ViewportState struct {
	StageWidth     float64
	StageHeight    float64
	NaturalWidth   float64
	NaturalHeight  float64
	BaseWidth      float64
	BaseHeight     float64
	DisplayWidth   float64
	DisplayHeight  float64
	FitScale       float64
	EffectiveScale float64

	Zoom     float64
	OffsetX  float64
	OffsetY  float64
	Rotation float64 // Radians

	PointerX      float64
	PointerY      float64
	PointerInside bool
	Dragging      bool
	Pinching      bool
	SpaceHeld     bool
	Focused       bool
	Zoomable      bool
	CanPan        bool
	Modifiers     nsgocore.Modifiers
	Cursor        nsgocore.Cursor
}

// ImageRect returns the rendered content bounds in stage coordinates.
func (s ViewportState) ImageRect() nsgocore.Bounds {
	return nsgocore.Bounds{
		Origin: nsgocore.Point{
			X: nsgocore.Points((s.StageWidth-s.DisplayWidth)/2 + s.OffsetX),
			Y: nsgocore.Points((s.StageHeight-s.DisplayHeight)/2 + s.OffsetY),
		},
		Size: nsgocore.Size{
			Width:  nsgocore.Points(s.DisplayWidth),
			Height: nsgocore.Points(s.DisplayHeight),
		},
	}
}

// StageToContent maps a stage-local coordinate (sx, sy) to intrinsic content
// coordinates (cx, cy).
func (s ViewportState) StageToContent(sx, sy float64) (cx, cy float64) {
	rect := s.ImageRect()
	dx := sx - float64(rect.Origin.X)
	dy := sy - float64(rect.Origin.Y)
	if s.NaturalWidth > 0 && s.DisplayWidth > 0 {
		cx = dx * (s.NaturalWidth / s.DisplayWidth)
	} else {
		cx = dx
	}
	if s.NaturalHeight > 0 && s.DisplayHeight > 0 {
		cy = dy * (s.NaturalHeight / s.DisplayHeight)
	} else {
		cy = dy
	}
	return cx, cy
}

// ContentToStage maps an intrinsic content coordinate (cx, cy) to stage-local
// coordinates (sx, sy).
func (s ViewportState) ContentToStage(cx, cy float64) (sx, sy float64) {
	rect := s.ImageRect()
	sx = float64(rect.Origin.X)
	sy = float64(rect.Origin.Y)
	if s.NaturalWidth > 0 && s.DisplayWidth > 0 {
		sx += cx * (s.DisplayWidth / s.NaturalWidth)
	} else {
		sx += cx
	}
	if s.NaturalHeight > 0 && s.DisplayHeight > 0 {
		sy += cy * (s.DisplayHeight / s.NaturalHeight)
	} else {
		sy += cy
	}
	return sx, sy
}

// PixelDecoder decodes a native raster file path into an RGBA image and its
// intrinsic dimensions.
type PixelDecoder func(path string) (rgba *image.RGBA, natW, natH int, err error)

// Spec configures the center-stage preview component.
type Spec struct {
	TestID          string
	Controller      *Controller
	Options         Options
	Item            Item
	Labels          Labels
	DecodePixels    PixelDecoder
	MaxDocBytes     int64
	ResolveFileIcon appui.FileIconResolver
	OnOpenExternal  func(item Item)
	PostUI          func(fn func())
	SyncMode        bool

	// OverlayLayers renders optional sibling layers (such as multi-layer canvases,
	// annotations, or crop guides) above the preview content inside the same stage.
	OverlayLayers func(cx *nsgocore.Scope, vp func() ViewportState) []nsgocore.Node
}

func (s Spec) withDefaults() Spec {
	s.Options = s.Options.withDefaults()
	s.Labels = s.Labels.withDefaults()
	if s.MaxDocBytes <= 0 {
		s.MaxDocBytes = DefaultMaxDocumentBytes
	}
	if s.PostUI == nil {
		s.PostUI = func(fn func()) {
			if fn != nil {
				fn()
			}
		}
	}
	return s
}
