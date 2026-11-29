package nsapp

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"github.com/owocc/bowerbird/shared/uikit"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

type galleryLayoutPrefs struct {
	layoutMode string
	rowHeight  float64
	showNames  bool
}

type galleryTileSnap struct {
	tile         uikit.GalleryTile
	item         core.Item
	imgPath      string
	expanded     bool
	variantCount int
}

type galleryGridRowSnap struct {
	langVer   int
	showNames bool
	height    float32
	tiles     []galleryTileSnap
}

func equalGalleryGridRowSnap(a, b galleryGridRowSnap) bool {
	if a.langVer != b.langVer || a.showNames != b.showNames || a.height != b.height || len(a.tiles) != len(b.tiles) {
		return false
	}
	for i := range a.tiles {
		ta, tb := a.tiles[i], b.tiles[i]
		if ta.tile != tb.tile ||
			ta.imgPath != tb.imgPath ||
			ta.expanded != tb.expanded ||
			ta.variantCount != tb.variantCount ||
			ta.item.ID != tb.item.ID ||
			ta.item.Name != tb.item.Name ||
			ta.item.Filename != tb.item.Filename ||
			ta.item.Extension != tb.item.Extension ||
			ta.item.Rating != tb.item.Rating ||
			ta.item.VariantOf != tb.item.VariantOf ||
			ta.item.MimeType != tb.item.MimeType {
			return false
		}
	}
	return true
}

type galleryListRowSnap struct {
	langVer      int
	rowHeight    float64
	item         core.Item
	imgPath      string
	expanded     bool
	variantCount int
}

func equalGalleryListRowSnap(a, b galleryListRowSnap) bool {
	return a.langVer == b.langVer &&
		a.rowHeight == b.rowHeight &&
		a.imgPath == b.imgPath &&
		a.expanded == b.expanded &&
		a.variantCount == b.variantCount &&
		a.item.ID == b.item.ID &&
		a.item.Name == b.item.Name &&
		a.item.Filename == b.item.Filename &&
		a.item.Extension == b.item.Extension &&
		a.item.Width == b.item.Width &&
		a.item.Height == b.item.Height &&
		a.item.Size == b.item.Size &&
		a.item.Rating == b.item.Rating &&
		a.item.VariantOf == b.item.VariantOf &&
		a.item.MimeType == b.item.MimeType
}

const galleryWidthDebounce = 120 * time.Millisecond

func galleryLayoutAnimation() nsgocore.LayoutAnimation {
	return nsgocore.LayoutAnimation{
		Create: &nsgocore.LayoutTransition{
			Curve:    nsgocore.LayoutEaseInEaseOut,
			Property: nsgocore.LayoutOpacity,
			Duration: 180 * time.Millisecond,
		},
		Update: &nsgocore.LayoutTransition{
			Curve:    nsgocore.LayoutEaseInEaseOut,
			Duration: 220 * time.Millisecond,
		},
		Delete: &nsgocore.LayoutTransition{
			Curve:    nsgocore.LayoutEaseInEaseOut,
			Property: nsgocore.LayoutOpacity,
			Duration: 140 * time.Millisecond,
		},
	}
}

func renderGallery(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	containerWidth := nsgocore.NewSignal[nsgocore.Points](cx, 840)
	var hasLayoutWidth bool
	var disposed bool
	var widthTimer *time.Timer
	var pendingWidth nsgocore.Points
	cx.Cleanup(func() {
		disposed = true
		if widthTimer != nil {
			widthTimer.Stop()
			widthTimer = nil
		}
	})

	layoutPrefsMemo := nsgocore.NewMemo(cx, func() galleryLayoutPrefs {
		p := ws.prefs.Get()
		return galleryLayoutPrefs{
			layoutMode: p.LayoutMode,
			rowHeight:  p.RowHeight,
			showNames:  p.ShowNames,
		}
	})

	var prevLP galleryLayoutPrefs
	var hasPrevLP bool
	cx.Effect(func() {
		lp := layoutPrefsMemo.Get()
		if !hasPrevLP {
			prevLP = lp
			hasPrevLP = true
			return
		}
		if lp != prevLP {
			prevLP = lp
			if ws.prefs.Get().EnableTransitions {
				cx.AnimateLayout(galleryLayoutAnimation())
			}
		}
	})

	rowsMemo := nsgocore.NewMemoFunc(cx, func() []uikit.GalleryRow {
		lp := layoutPrefsMemo.Get()
		if lp.layoutMode == "list" {
			return nil
		}
		items := ws.items.Get()
		if len(items) == 0 {
			return nil
		}
		w := float32(containerWidth.Get()) - 24
		if w < 220 {
			w = 800
		}
		layoutItems := make([]uikit.LayoutItem, len(items))
		for i, it := range items {
			layoutItems[i] = uikit.LayoutItem{
				Index:  i,
				ID:     it.ID,
				Width:  it.Width,
				Height: it.Height,
			}
		}
		captionH := float32(0)
		if lp.showNames {
			captionH = 24
		}
		const gap float32 = 10
		if lp.layoutMode == "grid" {
			cols := max(int(w/(float32(lp.rowHeight)+gap)), 2)
			return uikit.ComputeGridRows(layoutItems, w, gap, cols, lp.showNames, captionH)
		}
		return uikit.ComputeJustifiedRows(layoutItems, w, float32(lp.rowHeight), gap, lp.showNames, captionH)
	}, nil)

	emptyView := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if host != nil && host.langVer != nil {
			_ = host.langVer.Get()
		}
		tr := host.Translator()
		return uikit.EmptyState(
			cx,
			lucide.Image,
			tr.T("gallery.empty"),
			tr.T("gallery.emptyHint"),
			tr.T("contextMenu.importLocalFiles"),
			ws.PickAndImportFiles,
			"gallery-empty",
		)
	})

	type marqueeBoxRect struct {
		X, Y, Width, Height nsgocore.Points
	}
	galleryListRef := &nsgocore.Ref{}
	marqueeActive := nsgocore.NewSignal(cx, false)
	marqueeRect := nsgocore.NewSignal(cx, marqueeBoxRect{})
	var scrollY float64
	var maxScrollY float64
	var subfolderH float64
	var containerH float64
	var marqueeStartX float64
	var marqueeStartContentY float64
	var marqueeCurX float64
	var marqueeCurY float64
	var marqueeAdditive bool
	var marqueeBase []string

	itemAtPoint := func(x, y float64) int {
		adjY := y - subfolderH + scrollY
		if adjY < 0 {
			return -1
		}
		if layoutPrefsMemo.Get().layoutMode == "list" {
			rowH := clampFloat(layoutPrefsMemo.Get().rowHeight/3.5, 42, 64, 48)
			curY := 10.0
			items := ws.items.Get()
			w := float64(containerWidth.Get())
			for i := range items {
				if adjY >= curY && adjY <= curY+rowH && x >= 10 && x <= w-10 {
					return i
				}
				curY += rowH + 2
			}
			return -1
		}
		rows := rowsMemo.Get()
		curY := 12.0
		const gap = 10.0
		for _, r := range rows {
			rowH := float64(r.Height)
			if adjY >= curY && adjY <= curY+rowH {
				curX := 12.0
				for _, t := range r.Tiles {
					tw := float64(t.Width)
					if x >= curX && x <= curX+tw {
						return t.Index
					}
					curX += tw + gap
				}
			}
			curY += rowH + gap
		}
		return -1
	}

	updateMarquee := func() {
		y0 := marqueeStartContentY - scrollY + subfolderH
		y1 := marqueeCurY
		bx := math.Min(marqueeStartX, marqueeCurX)
		by := math.Min(y0, y1)
		bw := math.Abs(marqueeCurX - marqueeStartX)
		bh := math.Abs(y1 - y0)
		marqueeRect.Set(marqueeBoxRect{
			X:      nsgocore.Points(bx),
			Y:      nsgocore.Points(by),
			Width:  nsgocore.Points(bw),
			Height: nsgocore.Points(bh),
		})

		cLeft := math.Min(marqueeStartX, marqueeCurX)
		cRight := math.Max(marqueeStartX, marqueeCurX)
		cTop := math.Min(marqueeStartContentY, marqueeCurY-subfolderH+scrollY)
		cBottom := math.Max(marqueeStartContentY, marqueeCurY-subfolderH+scrollY)

		items := ws.items.Get()
		hit := make(map[string]bool)
		if layoutPrefsMemo.Get().layoutMode == "list" {
			rowH := clampFloat(layoutPrefsMemo.Get().rowHeight/3.5, 42, 64, 48)
			curY := 10.0
			w := float64(containerWidth.Get())
			for _, it := range items {
				if !(curY+rowH < cTop || curY > cBottom || w-10 < cLeft || 10 > cRight) {
					hit[it.ID] = true
				}
				curY += rowH + 2
			}
		} else {
			rows := rowsMemo.Get()
			curY := 12.0
			const gap = 10.0
			for _, r := range rows {
				rowH := float64(r.Height)
				if !(curY+rowH < cTop || curY > cBottom) {
					curX := 12.0
					for _, t := range r.Tiles {
						tw := float64(t.Width)
						if !(curX+tw < cLeft || curX > cRight) {
							if t.Index >= 0 && t.Index < len(items) {
								hit[items[t.Index].ID] = true
							}
						}
						curX += tw + gap
					}
				}
				curY += rowH + gap
			}
		}

		next := make([]string, 0, len(marqueeBase)+len(hit))
		seen := make(map[string]bool, len(marqueeBase)+len(hit))
		if marqueeAdditive {
			for _, id := range marqueeBase {
				if !seen[id] {
					seen[id] = true
					next = append(next, id)
				}
			}
		}
		for _, it := range items {
			if hit[it.ID] && !seen[it.ID] {
				seen[it.ID] = true
				next = append(next, it.ID)
			}
		}
		ws.SetSelection(next)
	}

	onListScroll := func(ev nsgocore.ScrollEvent) {
		scrollY = float64(ev.Offset.Y)
		if ev.ContentSize.Height > ev.Size.Height {
			maxScrollY = float64(ev.ContentSize.Height - ev.Size.Height)
		} else {
			maxScrollY = 0
		}
	}

	listModeView := func(*nsgocore.Scope) nsgocore.Node {
		return nsgocore.List{
			TestID:        "gallery-list",
			Ref:           galleryListRef,
			Style:         ui.FillRest.Merge(nsgocore.Style{Padding: nsgocore.All(10)}),
			Gap:           2,
			EstimatedSize: 48,
			OnScroll:      onListScroll,
			Count:         func() int { return len(ws.items.Get()) },
			Key: func(i int) any {
				items := ws.items.Get()
				if i >= 0 && i < len(items) {
					return items[i].ID
				}
				return i
			},
			Empty: emptyView,
			Row: func(cx *nsgocore.Scope, row nsgocore.ListRow) nsgocore.Node {
				rowSnapMemo := nsgocore.NewMemoFunc(cx, func() galleryListRowSnap {
					var langVer int
					if host != nil && host.langVer != nil {
						langVer = host.langVer.Get()
					}
					_ = ws.pageTick.Get()
					idx := row.Index()
					items := ws.items.Get()
					if idx < 0 || idx >= len(items) {
						return galleryListRowSnap{}
					}
					item := ws.ItemAt(idx)
					return galleryListRowSnap{
						langVer:      langVer,
						rowHeight:    layoutPrefsMemo.Get().rowHeight,
						item:         item,
						imgPath:      ItemImagePath(item),
						expanded:     ws.expandedVariants.Get()[item.ID],
						variantCount: len(item.Variants),
					}
				}, equalGalleryListRowSnap)

				return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
					snap := rowSnapMemo.Get()
					if snap.item.ID == "" {
						return nil
					}
					tr := host.Translator()
					return renderGalleryListRow(cx, ws, tr, snap.item, snap.rowHeight)
				})
			},
		}
	}

	gridModeView := func(*nsgocore.Scope) nsgocore.Node {
		return nsgocore.List{
			TestID:        "gallery-list",
			Ref:           galleryListRef,
			Style:         ui.FillRest.Merge(nsgocore.Style{Padding: nsgocore.All(12)}),
			Gap:           10,
			EstimatedSize: 200,
			OnScroll:      onListScroll,
			Count:         func() int { return len(rowsMemo.Get()) },
			Key: func(i int) any {
				rows := rowsMemo.Get()
				if i >= 0 && i < len(rows) {
					return rows[i].Key
				}
				return i
			},
			Empty: emptyView,
			Row: func(cx *nsgocore.Scope, row nsgocore.ListRow) nsgocore.Node {
				rowSnapMemo := nsgocore.NewMemoFunc(cx, func() galleryGridRowSnap {
					var langVer int
					if host != nil && host.langVer != nil {
						langVer = host.langVer.Get()
					}
					_ = ws.pageTick.Get()
					idx := row.Index()
					rows := rowsMemo.Get()
					if idx < 0 || idx >= len(rows) {
						return galleryGridRowSnap{}
					}
					r := rows[idx]
					totalItems := len(ws.items.Get())
					expandedMap := ws.expandedVariants.Get()
					tiles := make([]galleryTileSnap, 0, len(r.Tiles))
					for _, tile := range r.Tiles {
						if tile.Index < 0 || tile.Index >= totalItems {
							continue
						}
						item := ws.ItemAt(tile.Index)
						tiles = append(tiles, galleryTileSnap{
							tile:         tile,
							item:         item,
							imgPath:      ItemImagePath(item),
							expanded:     expandedMap[item.ID],
							variantCount: len(item.Variants),
						})
					}
					return galleryGridRowSnap{
						langVer:   langVer,
						showNames: layoutPrefsMemo.Get().showNames,
						height:    r.Height,
						tiles:     tiles,
					}
				}, equalGalleryGridRowSnap)

				return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
					snap := rowSnapMemo.Get()
					if len(snap.tiles) == 0 {
						return nil
					}
					tr := host.Translator()
					tiles := make([]nsgocore.Node, 0, len(snap.tiles))
					for _, ts := range snap.tiles {
						tiles = append(tiles, renderGalleryTile(cx, host, ws, tr, ts.item, ts.tile, snap.showNames))
					}
					return nsgocore.View{
						Style: nsgocore.Style{
							Direction:  nsgocore.Row,
							Gap:        10,
							Height:     nsgocore.Pt(nsgocore.Points(snap.height)),
							AlignItems: nsgocore.AlignStart,
						},
						Children: tiles,
					}
				})
			},
		}
	}

	return nsgocore.View{
		TestID: "gallery-container",
		Style:  ui.FillRest,
		OnLayout: func(b nsgocore.Bounds) {
			containerH = float64(b.Size.Height)
			w := b.Size.Width
			if w <= 0 {
				return
			}
			if !hasLayoutWidth {
				hasLayoutWidth = true
				containerWidth.Set(w)
				return
			}
			if math.Abs(float64(w-containerWidth.Get())) < 1 {
				if widthTimer != nil {
					widthTimer.Stop()
					widthTimer = nil
				}
				return
			}
			if host == nil || host.app == nil {
				containerWidth.Set(w)
				return
			}
			pendingWidth = w
			if widthTimer != nil {
				widthTimer.Stop()
			}
			widthTimer = time.AfterFunc(galleryWidthDebounce, func() {
				ws.postUI(func() {
					if !disposed && pendingWidth > 0 && math.Abs(float64(pendingWidth-containerWidth.Get())) >= 1 {
						if ws.prefs.Get().EnableTransitions {
							cx.AnimateLayout(galleryLayoutAnimation())
						}
						containerWidth.Set(pendingWidth)
					}
				})
			})
		},
		OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
			ws.PopupMenu(viewContextMenu(ws, host.Translator()), ev.PagePosition)
		},
		OnMouseDown: func(ev nsgocore.MouseButtonEvent) {
			if ev.Button != nsgocore.MouseButtonLeft || len(ws.items.Get()) == 0 {
				return
			}
			px, py := float64(ev.Position.X), float64(ev.Position.Y)
			if py < subfolderH || itemAtPoint(px, py) >= 0 {
				return
			}
			marqueeActive.Set(true)
			marqueeStartX = px
			marqueeStartContentY = py - subfolderH + scrollY
			marqueeCurX = px
			marqueeCurY = py
			additive := ev.Modifiers.Platform || ev.Modifiers.Control || ev.Modifiers.Shift
			marqueeAdditive = additive
			if additive {
				marqueeBase = slices.Clone(ws.selectedIDs.Get())
			} else {
				marqueeBase = nil
				ws.ClearSelection()
			}
			updateMarquee()
		},
		OnMouseMove: func(ev nsgocore.MouseEvent) {
			if !marqueeActive.Get() {
				return
			}
			marqueeCurX = float64(ev.Position.X)
			marqueeCurY = float64(ev.Position.Y)
			if containerH > 120 && marqueeCurY > containerH-40 && maxScrollY > 0 {
				nextY := math.Min(maxScrollY, scrollY+(marqueeCurY-(containerH-40))*0.25)
				if nextY != scrollY {
					scrollY = nextY
					galleryListRef.ScrollTo(nsgocore.Point{Y: nsgocore.Points(nextY)}, false)
				}
			} else if marqueeCurY < subfolderH+40 && scrollY > 0 {
				nextY := math.Max(0, scrollY-((subfolderH+40)-marqueeCurY)*0.25)
				if nextY != scrollY {
					scrollY = nextY
					galleryListRef.ScrollTo(nsgocore.Point{Y: nsgocore.Points(nextY)}, false)
				}
			}
			updateMarquee()
		},
		OnMouseUp: func(ev nsgocore.MouseButtonEvent) {
			if !marqueeActive.Get() {
				return
			}
			startY := marqueeStartContentY - scrollY + subfolderH
			dx := marqueeCurX - marqueeStartX
			dy := marqueeCurY - startY
			if dx*dx+dy*dy < 16 && !marqueeAdditive {
				if idx := itemAtPoint(float64(ev.Position.X), float64(ev.Position.Y)); idx >= 0 {
					items := ws.items.Get()
					if idx < len(items) {
						ws.SelectItem(items[idx].ID, false)
					}
				} else {
					ws.ClearSelection()
				}
			}
			marqueeActive.Set(false)
			marqueeBase = nil
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				OnLayout: func(b nsgocore.Bounds) { subfolderH = float64(b.Size.Height) },
				Children: []nsgocore.Node{renderSubfolderStrip(cx, host, ws)},
			},
			nsgocore.Show{
				When: func() bool { return layoutPrefsMemo.Get().layoutMode == "list" },
				Then: listModeView,
				Else: gridModeView,
			},
			nsgocore.Show{
				When: marqueeActive.Get,
				Then: func(cx *nsgocore.Scope) nsgocore.Node {
					colors := ui.ColorsOf(cx)
					return nsgocore.View{
						TestID:        "gallery-marquee-box",
						PointerEvents: nsgocore.PointerEventsNone,
						StyleFunc: func() nsgocore.Style {
							r := marqueeRect.Get()
							if r.Width < 2 && r.Height < 2 {
								return nsgocore.Style{Position: nsgocore.Absolute, Width: nsgocore.Pt(0), Height: nsgocore.Pt(0)}
							}
							return nsgocore.Style{
								Position:     nsgocore.Absolute,
								Left:         nsgocore.Pt(r.X),
								Top:          nsgocore.Pt(r.Y),
								Width:        nsgocore.Pt(r.Width),
								Height:       nsgocore.Pt(r.Height),
								CornerRadius: 3,
								BorderWidth:  1,
								BorderColor:  colors.Accent().Faded(0.85),
								Background:   colors.Accent().Faded(0.18),
							}
						},
					}
				},
			},
		},
	}
}

func renderGalleryListRow(cx *nsgocore.Scope, ws *Workspace, tr *i18n.Bundle, item core.Item, rowHeight float64) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	rowH := clampFloat(rowHeight/3.5, 42, 64, 48)
	thumbSize := nsgocore.Points(rowH - 10)
	kind := MediaKind(item)
	imgPath := ItemImagePath(item)

	var thumb nsgocore.Node
	if imgPath != "" {
		thumb = nsgocore.Image{
			Source:     nsgocore.Src(imgPath),
			ResizeMode: nsgocore.Cover,
			Style:      nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pct(100)},
		}
	} else {
		icon := lucide.File
		switch kind {
		case "video":
			icon = lucide.Film
		case "audio":
			icon = lucide.Music
		}
		thumb = nsgocore.View{
			Style: nsgocore.Style{
				Width:          nsgocore.Pct(100),
				Height:         nsgocore.Pct(100),
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
			},
			StyleFunc: ui.Filled(colors.Inset),
			Children:  []nsgocore.Node{ui.Icon(icon, 16, colors.Muted)},
		}
	}

	thumbBox := nsgocore.View{
		TestID: "gallery-thumb-" + item.ID,
		Style: nsgocore.Style{
			Width:        nsgocore.Pt(thumbSize),
			Height:       nsgocore.Pt(thumbSize),
			CornerRadius: 6,
			BorderCurve:  nsgocore.BorderCurveContinuous,
			Overflow:     nsgocore.Hidden,
		},
		Children: []nsgocore.Node{
			thumb,
			nsgocore.View{
				TestID:        "gallery-thumb-ring-" + item.ID,
				PointerEvents: nsgocore.PointerEventsNone,
				Style: nsgocore.Style{
					Position:     nsgocore.Absolute,
					Top:          nsgocore.Pt(0),
					Left:         nsgocore.Pt(0),
					Right:        nsgocore.Pt(0),
					Bottom:       nsgocore.Pt(0),
					CornerRadius: 6,
					BorderCurve:  nsgocore.BorderCurveContinuous,
				},
				StyleFunc: func() nsgocore.Style {
					if ws.IsSelected(item.ID) {
						return nsgocore.Style{BorderWidth: 2, BorderColor: colors.Accent()}
					}
					return nsgocore.Style{BorderColor: nsgocore.Transparent}
				},
			},
		},
	}

	name := item.Name
	if name == "" {
		name = item.Filename
	}

	dimStr := "-"
	if item.Width > 0 && item.Height > 0 {
		dimStr = fmt.Sprintf("%d × %d", item.Width, item.Height)
	}
	ext := strings.ToUpper(strings.TrimPrefix(item.Extension, "."))
	if ext == "" {
		ext = strings.ToUpper(strings.TrimPrefix(filepath.Ext(item.Filename), "."))
	}
	if ext == "" {
		ext = "-"
	}

	rowChildren := []nsgocore.Node{
		thumbBox,
		nsgocore.View{
			Style: nsgocore.Style{
				FlexGrow:   1,
				FlexShrink: 1,
				MinWidth:   nsgocore.Pt(0),
				AlignItems: nsgocore.AlignStart,
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					TestID: "gallery-label-" + item.ID,
					Style: nsgocore.Style{
						MaxWidth:     nsgocore.Pct(100),
						CornerRadius: 4,
						Padding:      nsgocore.Symmetric(2, 6),
					},
					StyleFunc: func() nsgocore.Style {
						if ws.IsSelected(item.ID) {
							return nsgocore.Style{Background: colors.Accent()}
						}
						return nsgocore.Style{Background: nsgocore.Transparent}
					},
					Children: []nsgocore.Node{
						nsgocore.Text{
							Content:  name,
							MaxLines: 1,
							Style:    nsgocore.Style{FontSize: 12.5},
							StyleFunc: func() nsgocore.Style {
								if ws.IsSelected(item.ID) {
									return nsgocore.Style{Color: colors.OnAccent(), FontWeight: ui.Semibold}
								}
								return nsgocore.Style{Color: colors.Text(), FontWeight: ui.Medium}
							},
						},
					},
				},
			},
		},
	}

	if len(item.Variants) > 0 {
		itemID := item.ID
		toggleLabel := tr.T("variants.expand")
		if ws.expandedVariants.Get()[itemID] {
			toggleLabel = tr.T("variants.collapse")
		}
		rowChildren = append(rowChildren, nsgocore.View{
			TestID:  "gallery-variant-toggle-" + itemID,
			Label:   toggleLabel,
			OnPress: func(nsgocore.PressEvent) { ws.ToggleVariantExpanded(itemID) },
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Gap:          3,
				Padding:      nsgocore.Symmetric(2, 6),
				CornerRadius: 4,
			},
			StyleFunc: ui.Filled(colors.Accent),
			Children: []nsgocore.Node{
				ui.Icon(lucide.Layers, 10, colors.OnAccent),
				ui.Text(fmt.Sprintf("%d", len(item.Variants)+1), 10, ui.Semibold, colors.OnAccent),
			},
		})
	} else if item.VariantOf != "" {
		rowChildren = append(rowChildren, nsgocore.View{
			Style: nsgocore.Style{
				Padding:      nsgocore.Symmetric(2, 6),
				CornerRadius: 4,
			},
			StyleFunc: ui.Filled(colors.Inset),
			Children:  []nsgocore.Node{ui.Icon(lucide.Layers, 10, colors.Muted)},
		})
	}

	if item.Rating > 0 {
		rowChildren = append(rowChildren, nsgocore.View{
			Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 2},
			Children: []nsgocore.Node{
				ui.Icon(lucide.Star, 11, colors.Warn),
				ui.Text(fmt.Sprintf("%d", item.Rating), 11, ui.Semibold, colors.Warn),
			},
		})
	}

	rowChildren = append(rowChildren,
		nsgocore.Text{
			Content:   dimStr,
			MaxLines:  1,
			Style:     nsgocore.Style{Width: nsgocore.Pt(88), FontSize: 11, TextAlign: nsgocore.TextAlignEnd},
			StyleFunc: ui.Colored(colors.Muted),
		},
		nsgocore.View{
			Style: nsgocore.Style{
				Width:          nsgocore.Pt(48),
				Height:         nsgocore.Pt(20),
				CornerRadius:   4,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
			},
			StyleFunc: ui.Filled(colors.Inset),
			Children:  []nsgocore.Node{ui.Text(ext, 10, ui.Semibold, colors.Muted)},
		},
		nsgocore.Text{
			Content:   uikit.FormatBytes(item.Size),
			MaxLines:  1,
			Style:     nsgocore.Style{Width: nsgocore.Pt(72), FontSize: 11, TextAlign: nsgocore.TextAlignEnd},
			StyleFunc: ui.Colored(colors.Muted),
		},
	)

	dropOver := nsgocore.NewSignal(cx, false)
	var dragStarted bool

	return nsgocore.View{
		TestID: "gallery-item-" + item.ID,
		Label:  name,
		Style: nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Height:       nsgocore.Pt(nsgocore.Points(rowH)),
			Padding:      nsgocore.Symmetric(4, 10),
			CornerRadius: 8,
			Gap:          10,
		},
		StyleFunc: func() nsgocore.Style {
			if dropOver.Get() {
				return nsgocore.Style{Background: colors.Accent().Faded(0.16), BorderWidth: 1, BorderColor: colors.Accent()}
			}
			return nsgocore.Style{
				Hover: &nsgocore.Style{Background: colors.Hover()},
			}
		},
		OnPan: func(ev nsgocore.PanEvent) {
			if ev.Phase == nsgocore.GestureBegan {
				dragStarted = true
				ws.StartItemDrag(item.ID)
			} else if ev.Phase == nsgocore.GestureEnded || ev.Phase == nsgocore.GestureCancelled {
				dragStarted = false
			}
		},
		OnPress: func(ev nsgocore.PressEvent) {
			if dragStarted {
				dragStarted = false
				return
			}
			isRange := ev.Modifiers.Shift
			additive := ev.Modifiers.Control || ev.Modifiers.Platform
			ws.SelectItem(item.ID, additive, isRange)
			if ev.Clicks >= 2 {
				ws.OpenPreview(item.ID)
			}
		},
		OnFileDragEnter: func() {
			if ws.nav.Get() != NavTrash {
				dropOver.Set(true)
			}
		},
		OnFileDragLeave: func() {
			dropOver.Set(false)
		},
		OnFileDrop: func(uris []string) {
			dropOver.Set(false)
			if ws.nav.Get() == NavTrash {
				return
			}
			if ids := ws.TakeInternalItemDrag(); len(ids) > 0 {
				ws.LinkItemsAsVariants(item.ID, ids)
				return
			}
			if paths := extractDropPaths(uris); len(paths) > 0 {
				ws.AddVariantFiles(item.ID, paths)
			}
		},
		OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
			if !ws.IsSelected(item.ID) {
				ws.SelectItem(item.ID, false)
			}
			ws.PopupMenu(itemContextMenu(ws, tr, item), ev.PagePosition)
		},
		Children: rowChildren,
	}
}

func renderSubfolderStrip(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if ws.nav.Get() != NavFolder || ws.folderID.Get() == "" {
			return nil
		}
		children := ws.FolderIndex().Children[ws.folderID.Get()]
		if len(children) == 0 {
			return nil
		}
		if host != nil && host.langVer != nil {
			_ = host.langVer.Get()
		}
		tr := host.Translator()
		colors := ui.ColorsOf(cx)
		previews := ws.folderPreviews.Get()

		cards := make([]nsgocore.Node, 0, len(children))
		for _, child := range children {
			c := child
			pv := previews[c.ID]
			count := c.ItemCount
			if pv.Total > 0 {
				count = pv.Total
			}
			var thumbNode nsgocore.Node = nsgocore.View{
				Style: nsgocore.Style{
					Width:          nsgocore.Pt(40),
					Height:         nsgocore.Pt(40),
					CornerRadius:   6,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
				},
				StyleFunc: ui.Filled(colors.Inset),
				Children:  []nsgocore.Node{ui.Icon(lucide.Folder, 18, colors.Accent)},
			}
			if len(pv.Items) > 0 {
				if p := ItemImagePath(pv.Items[0]); p != "" {
					thumbNode = nsgocore.Image{
						Source:     nsgocore.Src(p),
						ResizeMode: nsgocore.Cover,
						Style:      nsgocore.Style{Width: nsgocore.Pt(40), Height: nsgocore.Pt(40), CornerRadius: 6},
					}
				}
			}

			cardDropOver := nsgocore.NewSignal(cx, false)
			cards = append(cards, nsgocore.View{
				TestID:  "subfolder-card-" + c.ID,
				Label:   c.Name,
				OnPress: func(nsgocore.PressEvent) { ws.Navigate(NavFolder, c.ID) },
				OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
					ws.PopupMenu(folderContextMenu(ws, tr, c), ev.PagePosition)
				},
				OnFileDragEnter: func() { cardDropOver.Set(true) },
				OnFileDragLeave: func() { cardDropOver.Set(false) },
				OnFileDrop: func(uris []string) {
					cardDropOver.Set(false)
					if ids := ws.TakeInternalItemDrag(); len(ids) > 0 {
						ws.MoveItemsToFolder(ids, c.ID)
						return
					}
					if paths := extractDropPaths(uris); len(paths) > 0 {
						ws.ImportPathsToFolder(paths, c.ID)
					}
				},
				Style: nsgocore.Style{
					Direction:    nsgocore.Row,
					AlignItems:   nsgocore.AlignCenter,
					Width:        nsgocore.Pt(164),
					Padding:      nsgocore.All(8),
					CornerRadius: 10,
					BorderWidth:  1,
					Gap:          8,
				},
				StyleFunc: func() nsgocore.Style {
					bg := colors.Surface()
					border := colors.Border()
					if cardDropOver.Get() {
						bg = colors.Accent().Faded(0.16)
						border = colors.Accent()
					}
					return nsgocore.Style{
						Background:  bg,
						BorderColor: border,
						Hover:       &nsgocore.Style{Background: colors.Hover()},
					}
				},
				Children: []nsgocore.Node{
					thumbNode,
					nsgocore.View{
						Style: nsgocore.Style{FlexGrow: 1, FlexShrink: 1, Gap: 2},
						Children: []nsgocore.Node{
							ui.Text(c.Name, 12, ui.Medium, colors.Text),
							ui.Text(fmt.Sprintf("%d", count), 11, ui.Regular, colors.Muted),
						},
					},
				},
			})
		}

		return nsgocore.View{
			TestID: "gallery-subfolders",
			Style: nsgocore.Style{
				Padding: nsgocore.Edges{Left: 12, Right: 12, Top: 8, Bottom: 8},
				Borders: nsgocore.Edges{Bottom: 1},
				Gap:     6,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{BorderColor: colors.Border()}
			},
			Children: []nsgocore.Node{
				ui.Text(tr.Tf("workspace.subfoldersCount", map[string]any{"count": len(children)}), 12, ui.Semibold, colors.Muted),
				ui.ScrollView{
					Horizontal:   true,
					Style:        nsgocore.Style{Height: nsgocore.Pt(62)},
					ContentStyle: nsgocore.Style{Direction: nsgocore.Row, Gap: 8},
					Children:     cards,
				},
			},
		}
	})
}

func renderGalleryTile(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle, item core.Item, tile uikit.GalleryTile, showNames bool) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	imgPath := ItemImagePath(item)
	kind := MediaKind(item)

	var thumb nsgocore.Node
	if imgPath != "" {
		thumb = nsgocore.Image{
			Source:     nsgocore.Src(imgPath),
			ResizeMode: nsgocore.Cover,
			Style: nsgocore.Style{
				Width:  nsgocore.Pct(100),
				Height: nsgocore.Pct(100),
			},
		}
	} else {
		icon := lucide.File
		switch kind {
		case "video":
			icon = lucide.Film
		case "audio":
			icon = lucide.Music
		}
		ext := strings.ToUpper(strings.TrimPrefix(item.Extension, "."))
		if ext == "" {
			ext = strings.ToUpper(strings.TrimPrefix(filepath.Ext(item.Filename), "."))
		}
		thumb = nsgocore.View{
			Style: nsgocore.Style{
				Width:          nsgocore.Pct(100),
				Height:         nsgocore.Pct(100),
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				Gap:            6,
			},
			StyleFunc: ui.Filled(colors.Inset),
			Children: []nsgocore.Node{
				ui.Icon(icon, 28, colors.Muted),
				ui.Text(ext, 11, ui.Semibold, colors.Muted),
			},
		}
	}

	var overlays []nsgocore.Node
	if kind == "video" || kind == "audio" {
		mediaIcon := lucide.Film
		if kind == "audio" {
			mediaIcon = lucide.Music
		}
		overlays = append(overlays, nsgocore.View{
			Style: nsgocore.Style{
				Position:     nsgocore.Absolute,
				Top:          nsgocore.Pt(6),
				Left:         nsgocore.Pt(6),
				Padding:      nsgocore.Symmetric(2, 6),
				CornerRadius: 999,
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Gap:          3,
			},
			StyleFunc: func() nsgocore.Style { return nsgocore.Style{Background: colors.Text().Faded(0.65)} },
			Children:  []nsgocore.Node{ui.Icon(mediaIcon, 11, colors.Background)},
		})
	}
	if item.Rating > 0 {
		overlays = append(overlays, nsgocore.View{
			Style: nsgocore.Style{
				Position:     nsgocore.Absolute,
				Top:          nsgocore.Pt(6),
				Right:        nsgocore.Pt(6),
				Padding:      nsgocore.Symmetric(2, 6),
				CornerRadius: 999,
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Gap:          3,
			},
			StyleFunc: func() nsgocore.Style { return nsgocore.Style{Background: colors.Text().Faded(0.65)} },
			Children: []nsgocore.Node{
				ui.Icon(lucide.Star, 10, colors.Warn),
				ui.Text(fmt.Sprintf("%d", item.Rating), 10, ui.Semibold, colors.Background),
			},
		})
	}
	if len(item.Variants) > 0 {
		expanded := ws.expandedVariants.Get()[item.ID]
		toggleLabel := tr.T("variants.expand")
		if expanded {
			toggleLabel = tr.T("variants.collapse")
		}
		itemID := item.ID
		overlays = append(overlays, nsgocore.View{
			TestID:  "gallery-variant-toggle-" + itemID,
			Label:   toggleLabel,
			OnPress: func(nsgocore.PressEvent) { ws.ToggleVariantExpanded(itemID) },
			Style: nsgocore.Style{
				Position:     nsgocore.Absolute,
				Bottom:       nsgocore.Pt(6),
				Right:        nsgocore.Pt(6),
				Padding:      nsgocore.Symmetric(2, 6),
				CornerRadius: 999,
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Gap:          3,
			},
			StyleFunc: func() nsgocore.Style { return nsgocore.Style{Background: colors.Text().Faded(0.75)} },
			Children: []nsgocore.Node{
				ui.Icon(lucide.Layers, 10, colors.Background),
				ui.Text(fmt.Sprintf("%d", len(item.Variants)+1), 10, ui.Semibold, colors.Background),
			},
		})
	}

	dropOver := nsgocore.NewSignal(cx, false)
	var dragStarted bool

	thumbChildren := make([]nsgocore.Node, 0, 2+len(overlays))
	thumbChildren = append(thumbChildren, thumb)
	thumbChildren = append(thumbChildren, overlays...)
	thumbChildren = append(thumbChildren, nsgocore.View{
		TestID:        "gallery-thumb-ring-" + item.ID,
		PointerEvents: nsgocore.PointerEventsNone,
		Style: nsgocore.Style{
			Position:     nsgocore.Absolute,
			Top:          nsgocore.Pt(0),
			Left:         nsgocore.Pt(0),
			Right:        nsgocore.Pt(0),
			Bottom:       nsgocore.Pt(0),
			CornerRadius: 8,
			BorderCurve:  nsgocore.BorderCurveContinuous,
		},
		StyleFunc: func() nsgocore.Style {
			if dropOver.Get() {
				return nsgocore.Style{BorderWidth: 2, BorderColor: colors.Accent(), Background: colors.Accent().Faded(0.16)}
			}
			if ws.IsSelected(item.ID) {
				return nsgocore.Style{BorderWidth: 2, BorderColor: colors.Accent()}
			}
			return nsgocore.Style{BorderColor: nsgocore.Transparent}
		},
	})

	children := []nsgocore.Node{
		nsgocore.View{
			TestID: "gallery-thumb-" + item.ID,
			Style: nsgocore.Style{
				Width:        nsgocore.Pt(nsgocore.Points(tile.Width)),
				Height:       nsgocore.Pt(nsgocore.Points(tile.Height)),
				CornerRadius: 8,
				BorderCurve:  nsgocore.BorderCurveContinuous,
				Overflow:     nsgocore.Hidden,
			},
			StyleFunc: ui.Filled(colors.Surface),
			Children:  thumbChildren,
		},
	}

	if showNames {
		name := item.Name
		if name == "" {
			name = item.Filename
		}
		children = append(children, nsgocore.View{
			TestID: "gallery-label-" + item.ID,
			Style: nsgocore.Style{
				MaxWidth:     nsgocore.Pt(nsgocore.Points(tile.Width)),
				CornerRadius: 4,
				Padding:      nsgocore.Symmetric(2, 6),
			},
			StyleFunc: func() nsgocore.Style {
				if ws.IsSelected(item.ID) {
					return nsgocore.Style{Background: colors.Accent()}
				}
				return nsgocore.Style{Background: nsgocore.Transparent}
			},
			Children: []nsgocore.Node{
				nsgocore.Text{
					Content:  name,
					MaxLines: 1,
					Style:    nsgocore.Style{FontSize: 11},
					StyleFunc: func() nsgocore.Style {
						if ws.IsSelected(item.ID) {
							return nsgocore.Style{Color: colors.OnAccent(), FontWeight: ui.Semibold}
						}
						return nsgocore.Style{Color: colors.Text(), FontWeight: ui.Regular}
					},
				},
			},
		})
	}

	_ = host
	return nsgocore.View{
		TestID: "gallery-item-" + item.ID,
		Label:  item.Name,
		Style: nsgocore.Style{
			Width:      nsgocore.Pt(nsgocore.Points(tile.Width)),
			AlignItems: nsgocore.AlignCenter,
			Gap:        4,
		},
		OnPan: func(ev nsgocore.PanEvent) {
			if ev.Phase == nsgocore.GestureBegan {
				dragStarted = true
				ws.StartItemDrag(item.ID)
			} else if ev.Phase == nsgocore.GestureEnded || ev.Phase == nsgocore.GestureCancelled {
				dragStarted = false
			}
		},
		OnPress: func(ev nsgocore.PressEvent) {
			if dragStarted {
				dragStarted = false
				return
			}
			isRange := ev.Modifiers.Shift
			additive := ev.Modifiers.Control || ev.Modifiers.Platform
			ws.SelectItem(item.ID, additive, isRange)
			if ev.Clicks >= 2 {
				ws.OpenPreview(item.ID)
			}
		},
		OnFileDragEnter: func() {
			if ws.nav.Get() != NavTrash {
				dropOver.Set(true)
			}
		},
		OnFileDragLeave: func() {
			dropOver.Set(false)
		},
		OnFileDrop: func(uris []string) {
			dropOver.Set(false)
			if ws.nav.Get() == NavTrash {
				return
			}
			if ids := ws.TakeInternalItemDrag(); len(ids) > 0 {
				ws.LinkItemsAsVariants(item.ID, ids)
				return
			}
			if paths := extractDropPaths(uris); len(paths) > 0 {
				ws.AddVariantFiles(item.ID, paths)
			}
		},
		OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
			if !ws.IsSelected(item.ID) {
				ws.SelectItem(item.ID, false)
			}
			ws.PopupMenu(itemContextMenu(ws, tr, item), ev.PagePosition)
		},
		Children: children,
	}
}

func extractDropPaths(uris []string) []string {
	var paths []string
	for _, u := range uris {
		if f, err := nsgocore.FileFromURL(u); err == nil && f.Path != "" {
			paths = append(paths, f.Path)
		}
	}
	return paths
}

func viewContextMenu(ws *Workspace, tr *i18n.Bundle) []desktop.MenuItem {
	p := ws.prefs.Get()
	layoutMode := p.LayoutMode
	if layoutMode == "" {
		layoutMode = "justified"
	}

	var items []desktop.MenuItem
	if ws.nav.Get() == NavFolder && ws.folderID.Get() != "" {
		curFolder := ws.folderID.Get()
		items = append(items,
			desktop.MenuItem{
				Label: tr.T("contextMenu.newSubfolder"),
				OnSelect: func() {
					ws.createFolderParent.Set(curFolder)
					ws.folderNameDraft.Set("")
					ws.createFolderOpen.Set(true)
				},
			},
			desktop.MenuItem{Separator: true},
		)
	}

	if ws.nav.Get() != NavTrash {
		items = append(items, desktop.MenuItem{
			Label:    tr.T("contextMenu.importLocalFiles"),
			OnSelect: ws.PickAndImportFiles,
		})
	}
	if len(ws.items.Get()) > 0 {
		items = append(items, desktop.MenuItem{
			Label:    tr.T("contextMenu.selectAll"),
			OnSelect: ws.SelectAll,
		})
	}
	if len(ws.selectedIDs.Get()) > 0 {
		items = append(items, desktop.MenuItem{
			Label:    tr.T("contextMenu.deselectAll"),
			OnSelect: ws.ClearSelection,
		})
	}

	items = append(items,
		desktop.MenuItem{Separator: true},
		desktop.MenuItem{
			Label:     tr.T("contextMenu.showSidebar"),
			Checkable: true,
			Checked:   p.SidebarOpen,
			OnSelect:  func() { ws.SavePrefs(func(pf *Prefs) { pf.SidebarOpen = !pf.SidebarOpen }) },
		},
		desktop.MenuItem{
			Label:     tr.T("workspace.includeSubfolders"),
			Checkable: true,
			Checked:   p.IncludeSubs,
			OnSelect:  func() { ws.SavePrefs(func(pf *Prefs) { pf.IncludeSubs = !pf.IncludeSubs }) },
		},
		desktop.MenuItem{
			Label:     tr.T("contextMenu.showInspector"),
			Checkable: true,
			Checked:   p.InspectorOpen,
			OnSelect:  func() { ws.SavePrefs(func(pf *Prefs) { pf.InspectorOpen = !pf.InspectorOpen }) },
		},
		desktop.MenuItem{
			Label:     tr.T("contextMenu.showName"),
			Checkable: true,
			Checked:   p.ShowNames,
			OnSelect:  func() { ws.SavePrefs(func(pf *Prefs) { pf.ShowNames = !pf.ShowNames }) },
		},
		desktop.MenuItem{
			Label: tr.T("contextMenu.layout"),
			Items: []desktop.MenuItem{
				{
					Label:    tr.T("contextMenu.layoutJustified"),
					Radio:    true,
					Checked:  layoutMode == "justified",
					OnSelect: func() { ws.SavePrefs(func(pf *Prefs) { pf.LayoutMode = "justified" }) },
				},
				{
					Label:    tr.T("contextMenu.layoutGrid"),
					Radio:    true,
					Checked:  layoutMode == "grid",
					OnSelect: func() { ws.SavePrefs(func(pf *Prefs) { pf.LayoutMode = "grid" }) },
				},
				{
					Label:    tr.T("contextMenu.layoutList"),
					Radio:    true,
					Checked:  layoutMode == "list",
					OnSelect: func() { ws.SavePrefs(func(pf *Prefs) { pf.LayoutMode = "list" }) },
				},
			},
		},
		desktop.MenuItem{
			Label: tr.T("contextMenu.thumbnail"),
			Items: func() []desktop.MenuItem {
				sizes := []int{120, 190, 280, 360}
				out := make([]desktop.MenuItem, 0, len(sizes))
				for _, sz := range sizes {
					r := sz
					out = append(out, desktop.MenuItem{
						Label:    fmt.Sprintf("%d px", r),
						Radio:    true,
						Checked:  int(p.RowHeight+0.5) == r,
						OnSelect: func() { ws.SavePrefs(func(pf *Prefs) { pf.RowHeight = float64(r) }) },
					})
				}
				return out
			}(),
		},
	)
	return items
}

func itemContextMenu(ws *Workspace, tr *i18n.Bundle, item core.Item) []desktop.MenuItem {
	if item.FilePath == "" && ws.svc != nil {
		if full, err := ws.svc.GetItem(item.ID); err == nil && full != nil {
			item = *full
		}
	}
	sel := ws.selectedIDs.Get()
	if len(sel) == 0 {
		sel = []string{item.ID}
	}

	if item.InTrash || ws.nav.Get() == NavTrash {
		items := []desktop.MenuItem{
			{
				Label: tr.T("contextMenu.restore"),
				OnSelect: func() {
					_ = ws.svc.BatchRestoreFromTrash(sel)
					ws.ClearSelection()
					ws.RefreshAll()
				},
			},
			{
				Label: tr.T("contextMenu.deletePermanently"),
				OnSelect: func() {
					for _, id := range sel {
						_ = ws.svc.DeleteItem(id)
					}
					ws.ClearSelection()
					ws.RefreshAll()
				},
			},
			{Separator: true},
		}
		return append(items, viewContextMenu(ws, tr)...)
	}

	items := []desktop.MenuItem{
		{
			Label:    tr.T("contextMenu.fullPreview"),
			OnSelect: func() { ws.OpenPreview(item.ID) },
		},
	}
	if ws.scope != nil && desktop.CanQuickLook(ws.scope) && item.FilePath != "" {
		items = append(items, desktop.MenuItem{
			Label:    "Quick Look",
			OnSelect: func() { desktop.QuickLook(ws.scope, []string{item.FilePath}, 0) },
		})
	}
	items = append(items,
		desktop.MenuItem{
			Label:    tr.T("contextMenu.openWithDefaultApp"),
			OnSelect: func() { _ = ws.svc.OpenWithDefaultApp(item.ID) },
		},
		desktop.MenuItem{
			Label:    tr.T("contextMenu.revealInFinder"),
			OnSelect: func() { _ = ws.svc.RevealInFinder(item.ID) },
		},
		desktop.MenuItem{
			Label: tr.T("contextMenu.copyFilePath"),
			OnSelect: func() {
				if item.FilePath != "" {
					_ = ws.svc.WriteClipboardText(item.FilePath)
					ws.Toast(ui.ToastInfo, tr.T("common.copied"))
				}
			},
		},
		desktop.MenuItem{
			Label:    tr.T("contextMenu.generateThumbnails"),
			OnSelect: func() { ws.RegenerateThumbnails(sel) },
		},
		desktop.MenuItem{Separator: true},
	)

	if len(sel) >= 2 {
		items = append(items, desktop.MenuItem{
			Label:    tr.T("variants.groupSelected"),
			OnSelect: func() { ws.GroupSelectedAsVariants(item.ID) },
		})
	}
	if len(item.Variants) > 0 {
		label := tr.T("variants.expand")
		if ws.expandedVariants.Get()[item.ID] {
			label = tr.T("variants.collapse")
		}
		items = append(items, desktop.MenuItem{
			Label:    label,
			OnSelect: func() { ws.ToggleVariantExpanded(item.ID) },
		})
	}
	primaryID := item.ID
	if item.VariantOf != "" {
		primaryID = item.VariantOf
	}
	items = append(items, desktop.MenuItem{
		Label:    tr.T("variants.addFile"),
		OnSelect: func() { ws.PickAndAddVariantFile(primaryID) },
	})
	if item.VariantOf != "" {
		items = append(items,
			desktop.MenuItem{
				Label: tr.T("variants.setPrimary"),
				OnSelect: func() {
					if _, err := ws.svc.SetPrimaryVariant(item.VariantOf, item.ID); err != nil {
						ws.Toast(ui.ToastError, err.Error())
						return
					}
					ws.RefreshAll()
				},
			},
			desktop.MenuItem{
				Label: tr.T("variants.unlink"),
				OnSelect: func() {
					if _, err := ws.svc.UnlinkVariant(item.VariantOf, item.ID); err != nil {
						ws.Toast(ui.ToastError, err.Error())
						return
					}
					ws.RefreshAll()
				},
			},
		)
	}

	items = append(items, desktop.MenuItem{Separator: true})

	opts := ws.FolderIndex().Options
	if len(opts) > 0 {
		sub := make([]desktop.MenuItem, 0, len(opts))
		for _, fOpt := range opts {
			opt := fOpt
			sub = append(sub, desktop.MenuItem{
				Label: opt.Name,
				OnSelect: func() {
					for _, id := range sel {
						if err := ws.svc.AddItemToFolder(id, opt.ID); err != nil {
							ws.Toast(ui.ToastError, err.Error())
							return
						}
					}
					ws.RefreshAll()
				},
			})
		}
		items = append(items, desktop.MenuItem{Label: tr.T("contextMenu.addToFolder"), Items: sub})
	}

	if ws.nav.Get() == NavFolder && ws.folderID.Get() != "" {
		curFolder := ws.folderID.Get()
		items = append(items, desktop.MenuItem{
			Label: tr.T("contextMenu.removeFromCurrentFolder"),
			OnSelect: func() {
				for _, id := range sel {
					_ = ws.svc.RemoveItemFromFolder(id, curFolder)
				}
				ws.ClearSelection()
				ws.RefreshAll()
			},
		})
	}

	items = append(items,
		desktop.MenuItem{
			Label:    tr.T("contextMenu.moveToTrash"),
			OnSelect: func() { ws.RequestDeleteSelected() },
		},
		desktop.MenuItem{Separator: true},
	)
	return append(items, viewContextMenu(ws, tr)...)
}
