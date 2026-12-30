package gallery

import (
	"bowerbird/pkg/thumb"
	appui "bowerbird/pkg/ui"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

const (
	ModeJustified = "justified"
	ModeGrid      = "grid"
	ModeList      = "list"
	ModeFreeform  = "freeform"

	VariantStyleCover   = "cover"
	VariantStyleCollage = "collage"

	ScrollPlaceholderDominant = "dominant"
	ScrollPlaceholderSkeleton = "skeleton"

	FreeformArrangeRows    = "rows"
	FreeformArrangeGrid    = "grid"
	FreeformArrangeSpread  = "spread"
	FreeformArrangeCompact = "compact"

	DefaultMinRowHeight float64 = 90
	DefaultMaxRowHeight float64 = 420
	DefaultRowHeight    float64 = 190
)

type CanvasPoint struct {
	X      float64
	Y      float64
	ZOrder int
}

type FreeformSearchHit struct {
	ID        string
	Name      string
	Extension string
	Width     int
	Height    int
	ImagePath string
}

type CanvasMonitorSnapshot struct {
	Event            string
	Mode             string
	Scope            string
	GPUReady         bool
	TotalNodes       int
	VisibleNodes     int
	RenderedCards    int
	ReadyTexCards    int
	LoadingTexCards  int
	BlankTexCards    int
	MissingPathCards int
	AtlasStopped     bool
	AtlasGen         uint64
	AtlasHiUsed      int
	AtlasHiCap       int
	AtlasLoUsed      int
	AtlasLoCap       int
	AtlasPending     int
	AtlasInFlight    int
	AtlasUploads      int
	AtlasFailed       int
	AtlasUploadBytes  int64
	AtlasTextureBytes int64
	AtlasDecoded      uint64
	AtlasDecodeFails uint64
	AtlasEvictions   uint64
	Zoom             float64
	ViewportW        int
	ViewportH        int
}

type Item struct {
	ID              string
	Name            string
	Width           int
	Height          int
	Size            int64
	Extension       string
	MediaKind       string
	ImagePath       string
	DominantColor   string
	HasThumbnail    bool
	Rating          int
	VariantCount    int
	VariantOf       string
	VariantsPinned    bool
	VariantExpanded   bool
	IsLinked          bool
	SourceLibraryName string
	LinkBroken        bool
}

type ZoomBounds struct {
	Min     float64
	Max     float64
	Default float64
}

func (b ZoomBounds) normalized() ZoomBounds {
	if b.Min <= 0 {
		b.Min = DefaultMinRowHeight
	}
	if b.Max <= b.Min {
		b.Max = DefaultMaxRowHeight
	}
	if b.Default < b.Min || b.Default > b.Max {
		b.Default = DefaultRowHeight
	}
	return b
}

func ClampRowHeight(v float64, bounds ZoomBounds) float64 {
	b := bounds.normalized()
	return clampFloat(v, b.Min, b.Max, b.Default)
}

type Direction int

const (
	DirLeft Direction = iota
	DirRight
	DirUp
	DirDown
)

type Controller struct {
	moveSelection     func(dir Direction) bool
	zoomFreeform      func(factor float64) bool
	resetFreeformView func() bool
	closePagesOverlay func() bool
	trimIdleCache     func(keepHi, keepLo int) (int, int)
}

func NewController() *Controller {
	return &Controller{}
}

func (c *Controller) MoveSelection(dir Direction) bool {
	if c == nil || c.moveSelection == nil {
		return false
	}
	return c.moveSelection(dir)
}

func (c *Controller) ZoomFreeform(factor float64) bool {
	if c == nil || c.zoomFreeform == nil {
		return false
	}
	return c.zoomFreeform(factor)
}

func (c *Controller) ResetFreeformView() bool {
	if c == nil || c.resetFreeformView == nil {
		return false
	}
	return c.resetFreeformView()
}

func (c *Controller) ClosePagesOverlay() bool {
	if c == nil || c.closePagesOverlay == nil {
		return false
	}
	return c.closePagesOverlay()
}

func (c *Controller) TrimIdleCache(keepHi, keepLo int) (int, int) {
	if c == nil || c.trimIdleCache == nil {
		return 0, 0
	}
	return c.trimIdleCache(keepHi, keepLo)
}

type Spec struct {
	Controller *Controller

	LayoutMode        func() string
	VariantStyle      func() string
	RowHeight         func() float64
	ZoomBounds        ZoomBounds
	ShowNames         func() bool
	PrivacyMode       func() bool
	EnableTransitions      func() bool
	ScrollPlaceholder      func() bool
	ScrollPlaceholderStyle func() string
	MotionMode             func() appui.MotionMode
	ImageCacheLimitMB func() int
	DefaultWidth      nsgocore.Points

	SetRowHeight       func(height float64, animate bool)
	ConsumeZoomAnimate func() bool
	FlushRowHeight     func()

	DataRev         func() int
	LayoutRev       func() int
	Count           func() int
	IDAt            func(index int) string
	IndexOfID       func(id string) int
	DimsAt          func(index int) (width, height int)
	ItemAt            func(index int, expectedID string) Item
	ImagePathAt       func(index int) string
	CachedImagePathAt func(index int) string
	DominantColorAt   func(index int) string
	ResolveFileIcon   thumb.FileIconResolver
	OnPrefetchRange   func(endIndex int)
	OnScrollMotion    func(throttled bool, visibleIndices []int)

	FreeformScope     func() string
	FreeformPositions func() map[string]CanvasPoint
	OnFreeformMove    func(moves map[string]CanvasPoint)
	OnFreeformReset       func()
	FreeformHUDLabel      func(key string, selectedCount int) string
	SearchFreeformItems   func(query string, limit int) []FreeformSearchHit
	FreeformSearchTrigger func() int
	FreeformInsetLeft     func() nsgocore.Points
	FreeformInsetRight    func() nsgocore.Points
	OnCanvasMonitor       func(CanvasMonitorSnapshot)
	Paused                func() bool

	SelectedIDs  func() []string
	IsSelected   func(id string) bool
	SelectItem   func(id string, additive, rangeSelect bool)
	SetSelection func(ids []string)
	ClearSelect  func()

	SingleClickActivate  bool
	MultiSelect          func() bool
	OnLongPress          func(id string)
	ContentPaddingBottom func() nsgocore.Points
	EnableTouch          func() bool
	OnActivate          func(id string)
	OnToggleVariants    func(id string)
	VariantToggleLabel  func(expanded bool) string
	VariantPagesAt       func(id string) []Item
	OnPagesOverlayChange func(coverID string)
	CanDismissOverlay    func() bool
	OnDragStart         func(id string, onEnd func()) bool
	CanDropOnItem       func() bool
	CanDropTarget       func(targetID string, draggedIDs []string) bool
	OnDropItems         func(targetID string, itemIDs []string)
	OnDropOnItem        func(targetID string, uris []string)
	OnDropOnBackground  func(uris []string)

	OnItemContextMenu       func(item Item, pos nsgocore.Point)
	OnBackgroundContextMenu func(pos nsgocore.Point)

	Header       func(cx *nsgocore.Scope) nsgocore.Node
	CanvasHeader func(cx *nsgocore.Scope) nsgocore.Node
	Empty        func(cx *nsgocore.Scope) nsgocore.Node
	PostUI       func(fn func())
	SyncMode     bool
}

func (s *Spec) withDefaults() Spec {
	out := *s
	out.ZoomBounds = out.ZoomBounds.normalized()
	if out.DefaultWidth <= 0 {
		out.DefaultWidth = 840
	}
	if out.PostUI == nil {
		out.PostUI = func(fn func()) {
			if fn != nil {
				fn()
			}
		}
	}
	return out
}
