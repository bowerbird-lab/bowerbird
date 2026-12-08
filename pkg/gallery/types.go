// Package gallery provides a reusable, virtualized NSGo media gallery
// component with Google Photos-style justified rows, uniform grid, list view,
// focal-anchor zooming, trackpad pinch zoom, marquee selection, and image
// prefetching. It is decoupled from application persistence and domain models.
package gallery

import (
	"bowerbird/pkg/thumb"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

const (
	// ModeJustified lays out rows preserving each item's aspect ratio.
	ModeJustified = "justified"
	// ModeGrid lays out uniform square tiles per row.
	ModeGrid = "grid"
	// ModeList lays out full-width metadata rows.
	ModeList = "list"

	DefaultMinRowHeight float64 = 90
	DefaultMaxRowHeight float64 = 420
	DefaultRowHeight    float64 = 190
)

// Item is the lightweight display projection consumed for visible gallery slots.
type Item struct {
	ID             string
	Name           string
	Width          int
	Height         int
	Size           int64
	Extension      string
	MediaKind      string // "image", "video", "audio", or "other"
	ImagePath      string
	Rating         int
	VariantCount   int    // Number of child variants (badge displays VariantCount+1 when > 0)
	VariantOf      string // Non-empty when displayed as an expanded child variant
	VariantsPinned bool   // Optional indicator; UI expansion uses VariantExpanded
	VariantExpanded bool
}

// ZoomBounds defines the inclusive range and default target row height.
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

// ClampRowHeight constrains v within bounds, returning bounds.Default when v == 0.
func ClampRowHeight(v float64, bounds ZoomBounds) float64 {
	b := bounds.normalized()
	return clampFloat(v, b.Min, b.Max, b.Default)
}

// Spec configures a reusable virtualized gallery instance.
// Required data accessors are Count, IDAt, DimsAt, and ItemAt.
type Spec struct {
	// Appearance & layout signals
	LayoutMode        func() string
	RowHeight         func() float64
	ZoomBounds        ZoomBounds
	ShowNames         func() bool
	EnableTransitions func() bool
	ImageCacheLimitMB func() int
	DefaultWidth      nsgocore.Points

	// Zoom mutations
	SetRowHeight       func(height float64, animate bool)
	ConsumeZoomAnimate func() bool
	FlushRowHeight     func()

	// Data source (index-based so huge libraries avoid copying all items)
	DataRev         func() int
	Count           func() int
	IDAt            func(index int) string
	DimsAt          func(index int) (width, height int)
	ItemAt          func(index int, expectedID string) Item
	ImagePathAt     func(index int) string
	ResolveFileIcon thumb.FileIconResolver
	OnPrefetchRange func(endIndex int)

	// Selection & marquee
	SelectedIDs  func() []string
	IsSelected   func(id string) bool
	SelectItem   func(id string, additive, rangeSelect bool)
	SetSelection func(ids []string)
	ClearSelect  func()

	// Item interactions & drag/drop
	SingleClickActivate bool
	OnActivate          func(id string)
	OnToggleVariants   func(id string)
	VariantToggleLabel func(expanded bool) string
	VariantPagesAt     func(id string) []Item
	OnDragStart        func(id string)
	CanDropOnItem      func() bool
	OnDropOnItem       func(targetID string, uris []string)

	// Context menus
	OnItemContextMenu       func(item Item, pos nsgocore.Point)
	OnBackgroundContextMenu func(pos nsgocore.Point)

	// Extension slots & UI scheduling
	Header       func(cx *nsgocore.Scope) nsgocore.Node
	CanvasHeader func(cx *nsgocore.Scope) nsgocore.Node
	Empty        func(cx *nsgocore.Scope) nsgocore.Node
	PostUI   func(fn func())
	SyncMode bool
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
