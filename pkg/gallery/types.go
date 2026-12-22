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

	VariantStyleCover   = "cover"
	VariantStyleCollage = "collage"

	DefaultMinRowHeight float64 = 90
	DefaultMaxRowHeight float64 = 420
	DefaultRowHeight    float64 = 190
)

type Item struct {
	ID              string
	Name            string
	Width           int
	Height          int
	Size            int64
	Extension       string
	MediaKind       string
	ImagePath       string
	Rating          int
	VariantCount    int
	VariantOf       string
	VariantsPinned  bool
	VariantExpanded bool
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

type Spec struct {
	LayoutMode        func() string
	VariantStyle      func() string
	RowHeight         func() float64
	ZoomBounds        ZoomBounds
	ShowNames         func() bool
	EnableTransitions func() bool
	MotionMode        func() appui.MotionMode
	ImageCacheLimitMB func() int
	DefaultWidth      nsgocore.Points

	SetRowHeight       func(height float64, animate bool)
	ConsumeZoomAnimate func() bool
	FlushRowHeight     func()

	DataRev         func() int
	Count           func() int
	IDAt            func(index int) string
	DimsAt          func(index int) (width, height int)
	ItemAt          func(index int, expectedID string) Item
	ImagePathAt     func(index int) string
	ResolveFileIcon thumb.FileIconResolver
	OnPrefetchRange func(endIndex int)

	SelectedIDs  func() []string
	IsSelected   func(id string) bool
	SelectItem   func(id string, additive, rangeSelect bool)
	SetSelection func(ids []string)
	ClearSelect  func()

	SingleClickActivate  bool
	OnActivate           func(id string)
	OnToggleVariants     func(id string)
	VariantToggleLabel   func(expanded bool) string
	VariantPagesAt       func(id string) []Item
	OnPagesOverlayChange func(coverID string)
	CanDismissOverlay    func() bool
	OnDragStart          func(id string)
	CanDropOnItem        func() bool
	CanDropTarget        func(targetID string) bool
	OnDropOnItem         func(targetID string, uris []string)

	OnItemContextMenu       func(item Item, pos nsgocore.Point)
	OnBackgroundContextMenu func(pos nsgocore.Point)

	ShuffleRequest    func() *ShuffleRequest
	OnShuffleMidpoint func(reqID uint64)
	OnShuffleComplete func(reqID uint64)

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
