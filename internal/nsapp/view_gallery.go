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
	"bowerbird/internal/plugin"
	"bowerbird/pkg/gallery"
	"bowerbird/pkg/ingest"
	"bowerbird/pkg/thumb"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"
	"github.com/owocc/bowerbird/shared/uikit"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

type galleryLayoutPrefs struct {
	layoutMode string
	rowHeight  float64
	showNames  bool
}

type folderDisplayPrefs struct {
	displayMode string
	styleMode   string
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

func toGalleryItem(ws *Workspace, it core.Item) gallery.Item {
	name := it.Name
	if name == "" {
		name = it.Filename
	}
	ext := strings.TrimPrefix(it.Extension, ".")
	if ext == "" {
		ext = strings.TrimPrefix(filepath.Ext(it.Filename), ".")
	}
	var expanded bool
	if ws.expandedVariants != nil && len(it.Variants) > 0 {
		expanded = ws.expandedVariants.Get()[it.ID]
	}
	return gallery.Item{
		ID:              it.ID,
		Name:            name,
		Width:           it.Width,
		Height:          it.Height,
		Size:            it.Size,
		Extension:       ext,
		MediaKind:       MediaKind(it),
		ImagePath:       ws.ItemImagePathCached(it),
		DominantColor:   it.DominantColor,
		HasThumbnail:    it.HasThumbnail,
		Rating:          it.Rating,
		VariantCount:      len(it.Variants),
		VariantOf:         it.VariantOf,
		VariantExpanded:   expanded,
		IsLinked:          it.IsLinked,
		SourceLibraryName: it.SourceLibraryName,
		LinkBroken:        it.IsLinked && it.LinkStatus != "" && it.LinkStatus != core.LinkStatusOK,
	}
}

func renderGallery(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	syncMode := ws.syncLoad || host == nil || host.app == nil
	_, floatingLeftReveal := appui.SlideReveal(cx, ws.IsSidebarOpen, ws.MotionMode, nil)
	_, floatingRightReveal := appui.SlideReveal(cx, ws.IsInspectorOpen, ws.MotionMode, nil)
	canvasWidth := nsgocore.NewSignal(cx, 840.0)
	var hasCanvasWidth bool
	var canvasDisposed bool
	var canvasWidthTimer *time.Timer
	var pendingCanvasWidth float64
	galleryCtrl := gallery.NewController()
	ws.setGalleryController(galleryCtrl)
	cx.Cleanup(func() {
		canvasDisposed = true
		ws.clearGalleryController(galleryCtrl)
		if canvasWidthTimer != nil {
			canvasWidthTimer.Stop()
			canvasWidthTimer = nil
		}
	})
	deleteGallerySelected := func() { ws.RequestDeleteSelected() }
	openPagesPreview := func() {
		coverID := ws.pagesOverlayCoverID
		if coverID == "" {
			return
		}
		if sel := ws.selectedIDs.GetUntracked(); len(sel) > 0 {
			if pages := ws.variantPagesForCover(coverID); len(pages) > 0 {
				for _, p := range pages {
					if p.ID == sel[0] {
						ws.OpenPreview(sel[0])
						return
					}
				}
			}
		}
		ws.OpenPreview(coverID)
	}
	ws.BindShortcutContext(cx, core.ShortcutContextGallery, map[string]func(){
		core.ShortcutSearch: func() {
			if ws.prefs != nil && ws.prefs.Get().LayoutMode == gallery.ModeFreeform {
				ws.TriggerFreeformSearch()
				return
			}
			if ws.searchRef != nil {
				ws.searchRef.Focus()
			}
		},
		core.ShortcutSelectAll: ws.SelectAll,
		core.ShortcutCopy: func() {
			if len(ws.selectedIDs.Get()) > 0 || ws.activeItem.Get() != nil {
				ws.CopySelected()
			}
		},
		core.ShortcutPaste: ws.PasteFromClipboard,
		core.ShortcutTogglePreview: func() {
			if sel := ws.selectedIDs.Get(); len(sel) > 0 {
				ws.OpenPreview(sel[0])
			}
		},
		core.ShortcutDismiss:         ws.ClearSelection,
		core.ShortcutMoveLeft:        func() { ws.MoveSelectionDir(gallery.DirLeft) },
		core.ShortcutMoveRight:       func() { ws.MoveSelectionDir(gallery.DirRight) },
		core.ShortcutMoveUp:          func() { ws.MoveSelectionDir(gallery.DirUp) },
		core.ShortcutMoveDown:        func() { ws.MoveSelectionDir(gallery.DirDown) },
		core.ShortcutDelete:          deleteGallerySelected,
		core.ShortcutDeleteBackspace: deleteGallerySelected,
		core.ShortcutZoomIn: func() {
			if ws.prefs.Get().LayoutMode == gallery.ModeFreeform {
				if ctrl := ws.galleryController(); ctrl != nil && ctrl.ZoomFreeform(1.25) {
					return
				}
			}
			ws.SetRowHeight(min(maxGalleryRowHeight, ws.RowHeight()+20), true)
		},
		core.ShortcutZoomOut: func() {
			if ws.prefs.Get().LayoutMode == gallery.ModeFreeform {
				if ctrl := ws.galleryController(); ctrl != nil && ctrl.ZoomFreeform(0.8) {
					return
				}
			}
			ws.SetRowHeight(max(minGalleryRowHeight, ws.RowHeight()-20), true)
		},
		core.ShortcutZoomReset: func() {
			if ws.prefs.Get().LayoutMode == gallery.ModeFreeform {
				if ctrl := ws.galleryController(); ctrl != nil && ctrl.ResetFreeformView() {
					return
				}
			}
			ws.SetRowHeight(defaultRowHeight, true)
		},
	})
	ws.BindShortcutContext(cx, core.ShortcutContextGalleryPages, map[string]func(){
		core.ShortcutGalleryPagesClose: func() {
			if ctrl := ws.galleryController(); ctrl != nil {
				ctrl.ClosePagesOverlay()
			}
		},
		core.ShortcutGalleryPagesPrev: func() {
			if ws.pagesOverlayCoverID != "" {
				ws.StepPagesOverlaySelection(ws.pagesOverlayCoverID, -1)
			}
		},
		core.ShortcutGalleryPagesNext: func() {
			if ws.pagesOverlayCoverID != "" {
				ws.StepPagesOverlaySelection(ws.pagesOverlayCoverID, 1)
			}
		},
		core.ShortcutGalleryPagesPreview: openPagesPreview,
	})
	return gallery.Render(cx, gallery.Spec{
		Controller: galleryCtrl,
		LayoutMode: func() string { return ws.prefs.Get().LayoutMode },
		VariantStyle: func() string { return ws.prefs.Get().VariantStyleMode },
		RowHeight:  ws.RowHeight,
		ZoomBounds: gallery.ZoomBounds{
			Min:     minGalleryRowHeight,
			Max:     maxGalleryRowHeight,
			Default: defaultRowHeight,
		},
		ShowNames:         func() bool { return ws.prefs.Get().ShowNames },
		PrivacyMode:       func() bool { return ws.prefs.Get().PrivacyMode },
		EnableTransitions: func() bool { return ws.prefs.Get().EnableTransitions },
		ScrollPlaceholder:      func() bool { return ws.prefs.Get().PerfScrollPlaceholder },
		ScrollPlaceholderStyle: func() string { return ws.prefs.Get().PerfScrollPlaceholderStyle },
		MotionMode:        func() appui.MotionMode { return appui.MotionMode(ws.prefs.Get().MotionMode) },
		ImageCacheLimitMB: func() int { return ws.prefs.Get().PerfThumbCacheMB },

		SetRowHeight:       ws.SetRowHeight,
		ConsumeZoomAnimate: ws.ConsumeZoomAnimate,
		FlushRowHeight:     ws.FlushRowHeightPrefs,

		LayoutRev: func() int {
			if ws.layoutRev != nil {
				return ws.layoutRev.Get()
			}
			return 0
		},
		DataRev: func() int {
			n := len(ws.items.Get())
			var tick int
			if ws.pageTick != nil {
				tick = ws.pageTick.Get()
			}
			return n ^ (tick << 16)
		},
		Count: func() int { return len(ws.items.Get()) },
		IDAt: func(idx int) string {
			items := ws.items.Get()
			if idx >= 0 && idx < len(items) {
				return items[idx].ID
			}
			return ""
		},
		DimsAt: func(idx int) (int, int) {
			items := ws.items.Get()
			if idx >= 0 && idx < len(items) {
				return items[idx].Width, items[idx].Height
			}
			return 0, 0
		},
		ItemAt: func(idx int, expectedID string) gallery.Item {
			return toGalleryItem(ws, ws.GalleryItemByIndexOrID(idx, expectedID))
		},
		ResolveFileIcon: func(ext, mediaKind string) thumb.FileIconStyle {
			return host.ResolveFileIcon(ext, mediaKind)
		},
		ImagePathAt: func(idx int) string {
			items := ws.items.Get()
			if idx >= 0 && idx < len(items) {
				return ws.ItemImagePathCached(items[idx])
			}
			return ""
		},
		CachedImagePathAt: func(idx int) string {
			items := ws.items.Get()
			if idx >= 0 && idx < len(items) {
				return ws.ItemImagePathMemCached(items[idx])
			}
			return ""
		},
		DominantColorAt: func(idx int) string {
			items := ws.items.Get()
			if idx >= 0 && idx < len(items) {
				return items[idx].DominantColor
			}
			return ""
		},
		OnPrefetchRange: ws.PrefetchPage,
		OnScrollMotion:  ws.SetGalleryScrollMotion,
		FreeformScope:   ws.LoadedCanvasScopeKey,
		FreeformPositions: ws.CopyFreeformPositions,
		OnFreeformMove: func(moves map[string]gallery.CanvasPoint) {
			if len(moves) == 0 {
				return
			}
			out := make(map[string]core.CanvasItemPosition, len(moves))
			for id, pt := range moves {
				out[id] = core.CanvasItemPosition{X: pt.X, Y: pt.Y, ZOrder: pt.ZOrder}
			}
			ws.SaveCanvasMoves(out)
		},
		OnFreeformReset: ws.ClearCanvasPositions,
		OnCanvasMonitor: ws.RecordCanvasMonitor,
		Paused:          func() bool { return ws.previewOpen != nil && ws.previewOpen.Get() },
		FreeformHUDLabel: func(key string, selectedCount int) string {
			if host != nil && host.langVer != nil {
				_ = host.langVer.Get()
			}
			tr := host.Translator()
			switch key {
			case "arrange":
				if selectedCount >= 2 {
					return tr.Tf("canvas.arrangeSelected", map[string]any{"count": selectedCount})
				}
				return tr.T("canvas.arrange")
			case "arrangeRows", "arrangeGrid", "arrangeSpread", "arrangeCompact", "arrangeReset", "searchButton", "searchPlaceholder", "searchEmpty", "searchNoResults":
				return tr.T("canvas." + key)
			default:
				return key
			}
		},
		SearchFreeformItems: ws.SearchCanvasItems,
		FreeformSearchTrigger: func() int {
			if ws.freeformSearchTrigger != nil {
				return ws.freeformSearchTrigger.Get()
			}
			return 0
		},
		FreeformInsetLeft: func() nsgocore.Points {
			if ws.prefs.Get().LayoutMode != gallery.ModeFreeform || (host != nil && host.IsMobile()) {
				return 0
			}
			w := clampFloat(ws.prefs.Get().SidebarWidth, minSidebarW, maxSidebarW, defaultSidebarW)
			return (nsgocore.Points(w) + appui.FloatingPanelMargin) * floatingLeftReveal()
		},
		FreeformInsetRight: func() nsgocore.Points {
			if ws.prefs.Get().LayoutMode != gallery.ModeFreeform || (host != nil && host.IsMobile()) {
				return 0
			}
			w := clampFloat(ws.prefs.Get().InspectorWidth, minInspectorW, maxInspectorW, defaultInspectorW)
			return (nsgocore.Points(w) + appui.FloatingPanelMargin) * floatingRightReveal()
		},

		SelectedIDs:  func() []string { return ws.selectedIDs.Get() },
		IsSelected:   ws.IsSelected,
		SelectItem:   func(id string, additive, rangeSelect bool) { ws.SelectItem(id, additive, rangeSelect) },
		SetSelection: ws.SetSelection,
		ClearSelect:  ws.ClearSelection,

		SingleClickActivate: host != nil && host.IsMobile(),
		MultiSelect: func() bool {
			return host != nil && host.IsMobile() && ws.IsMobileSelectMode()
		},
		OnLongPress: func(id string) {
			if host == nil || !host.IsMobile() || id == "" {
				return
			}
			ws.SetMobileSelectMode(true)
			ws.SelectItem(id, false)
		},
		ContentPaddingBottom: func() nsgocore.Points {
			if host == nil || !host.IsMobile() {
				return 0
			}
			safe := nsgocore.Insets(cx)
			return safe.Bottom + 92
		},
		EnableTouch: func() bool {
			return (host != nil && host.IsMobile()) || ws.prefs.Get().EnableTouchGestures
		},
		OnActivate:          ws.OpenPreview,
		OnToggleVariants:    ws.ToggleVariantExpanded,
		VariantPagesAt: func(id string) []gallery.Item {
			if ws.IsRemote() || ws.svc == nil || id == "" {
				return nil
			}
			primary, variants, err := ws.svc.GetVariantGroup(id)
			if err != nil || primary == nil || len(variants) == 0 {
				return nil
			}
			out := make([]gallery.Item, 0, 1+len(variants))
			out = append(out, toGalleryItem(ws, *primary))
			for _, p := range variants {
				out = append(out, toGalleryItem(ws, p))
			}
			return out
		},
		VariantToggleLabel: func(expanded bool) string {
			if host != nil && host.langVer != nil {
				_ = host.langVer.Get()
			}
			tr := host.Translator()
			if expanded {
				return tr.T("variants.collapse")
			}
			return tr.T("variants.expand")
		},
		OnPagesOverlayChange: func(coverID string) {
			ws.setPagesOverlayCoverID(coverID)
		},
		CanDismissOverlay: func() bool { return ws.previewOpen == nil || !ws.previewOpen.Get() },
		OnDragStart: func(id string, onEnd func()) bool {
			return ws.StartItemDrag(cx, id, onEnd)
		},
		CanDropOnItem: func() bool { return ws.nav.Get() != NavTrash },
		CanDropTarget: func(targetID string, draggedIDs []string) bool {
			return ws.nav.Get() != NavTrash && targetID != "" && !slices.Contains(draggedIDs, targetID)
		},
		OnDropItems: func(targetID string, itemIDs []string) {
			ws.HandleDrop(nil, itemIDs, ingest.PagesDestination(targetID))
		},
		OnDropOnItem: func(targetID string, uris []string) {
			ws.HandleDrop(uris, nil, ingest.PagesDestination(targetID))
		},
		OnDropOnBackground: func(uris []string) {
			ws.HandleDrop(uris, nil, ws.CurrentDropDestination())
		},

		OnItemContextMenu: func(it gallery.Item, pos nsgocore.Point) {
			ws.PopupMenu(itemContextMenu(ws, host.Translator(), ws.ItemByIndexOrID(-1, it.ID)), pos)
		},
		OnBackgroundContextMenu: func(pos nsgocore.Point) {
			ws.PopupMenu(viewContextMenu(ws, host.Translator()), pos)
		},

		Header: func(cx *nsgocore.Scope) nsgocore.Node {
			return renderSubfolderStrip(cx, host, ws)
		},
		CanvasHeader: func(cx *nsgocore.Scope) nsgocore.Node {
			return nsgocore.View{
				OnLayout: func(b nsgocore.Bounds) {
					w := float64(b.Size.Width)
					if w <= 0 {
						return
					}
					if !hasCanvasWidth {
						hasCanvasWidth = true
						canvasWidth.Set(w)
						return
					}
					if math.Abs(canvasWidth.Get()-w) < 1 {
						if canvasWidthTimer != nil {
							canvasWidthTimer.Stop()
							canvasWidthTimer = nil
						}
						return
					}
					if syncMode {
						canvasWidth.Set(w)
						return
					}
					pendingCanvasWidth = w
					if canvasWidthTimer != nil {
						canvasWidthTimer.Stop()
					}
					canvasWidthTimer = time.AfterFunc(48*time.Millisecond, func() {
						ws.postUI(func() {
							if !canvasDisposed && pendingCanvasWidth > 0 && math.Abs(canvasWidth.Get()-pendingCanvasWidth) >= 1 {
								canvasWidth.Set(pendingCanvasWidth)
							}
						})
					})
				},
				Children: []nsgocore.Node{
					nsgocore.Show{
						When: func() bool {
							if host == nil || !host.IsMobile() || ws.IsMobileFiltersOpen() {
								return false
							}
							if ws.prefs.Get().FolderDisplayMode == FolderDisplayStrip {
								if _, _, _, ok := activeSubfolders(host, ws); ok {
									return false
								}
							}
							return true
						},
						Then: func(cx *nsgocore.Scope) nsgocore.Node {
							return nsgocore.View{
								TestID: "mobile-gallery-top-spacer",
								StyleFunc: func() nsgocore.Style {
									safe := nsgocore.Insets(cx)
									return nsgocore.Style{Height: nsgocore.Pt(safe.Top + 54)}
								},
							}
						},
					},
					renderSubfolderCanvas(cx, host, ws, canvasWidth),
				},
			}
		},
		Empty: func(*nsgocore.Scope) nsgocore.Node {
			return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				if (ws.itemsLoaded != nil && !ws.itemsLoaded.Get()) || (ws.loading != nil && ws.loading.Get()) {
					return nil
				}
				return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
					return renderGalleryEmptyState(cx, ws, tr)
				})
			})
		},
		PostUI:   ws.postUI,
		SyncMode: syncMode,
	})
}

func renderGalleryEmptyState(cx *nsgocore.Scope, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	var motionFn func() appui.MotionMode
	if ws != nil {
		motionFn = ws.MotionMode
	}
	reduced := appui.ResolveReducedMotion(cx, motionFn, nil)
	entered := nsgocore.NewSignal(cx, reduced)
	if !reduced && cx != nil {
		cx.AfterFunc(16*time.Millisecond, func() {
			entered.Set(true)
		})
	}
	animEase := nsgocore.Curve{X1: 0.16, Y1: 1, X2: 0.3, Y2: 1}
	animProps := nsgocore.TransitionOpacity | nsgocore.TransitionTransform
	cardNode := func(left, top, w, h nsgocore.Points, deg float32, startDX, startDY nsgocore.Points, delayMs int) nsgocore.Node {
		return nsgocore.View{
			Style: nsgocore.Style{
				Position:     nsgocore.Absolute,
				Left:         nsgocore.Pt(left),
				Top:          nsgocore.Pt(top),
				Width:        nsgocore.Pt(w),
				Height:       nsgocore.Pt(h),
				CornerRadius: 10,
				BorderWidth:  1,
				BorderCurve:  nsgocore.BorderCurveContinuous,
			},
			StyleFunc: func() nsgocore.Style {
				bg := colors.Surface()
				if cx == nil || !cx.Dark() {
					bg = ui.Mix(colors.Background(), colors.Text(), 0.03)
				}
				st := nsgocore.Style{
					Background:  bg,
					BorderColor: colors.Border(),
				}
				if !reduced {
					st.Transition = nsgocore.Transition{
						Duration:   360 * time.Millisecond,
						Delay:      time.Duration(delayMs) * time.Millisecond,
						Easing:     animEase,
						Properties: animProps,
					}
				}
				if entered.Get() {
					st.Opacity = nsgocore.Alpha(1)
					st.Transform = nsgocore.Transform{Rotate: deg, Scale: 1}
				} else {
					st.Opacity = nsgocore.Alpha(0)
					st.Transform = nsgocore.Transform{TranslateX: startDX, TranslateY: startDY, Rotate: 0, Scale: 0.88}
				}
				return st
			},
		}
	}
	pixelGlyph := func(left, top, cell nsgocore.Points, deg float32, hex uint32, rows []string, startDX, startDY nsgocore.Points, delayMs int) nsgocore.Node {
		gridRows := make([]nsgocore.Node, 0, len(rows))
		for _, row := range rows {
			cells := make([]nsgocore.Node, 0, len(row))
			for i := 0; i < len(row); i++ {
				bg := nsgocore.Transparent
				if row[i] == '#' {
					bg = nsgocore.RGB(hex)
				}
				cells = append(cells, nsgocore.View{
					Style: nsgocore.Style{
						Width:      nsgocore.Pt(cell),
						Height:     nsgocore.Pt(cell),
						Background: bg,
					},
				})
			}
			gridRows = append(gridRows, nsgocore.View{
				Style:    nsgocore.Style{Direction: nsgocore.Row},
				Children: cells,
			})
		}
		return nsgocore.View{
			Style: nsgocore.Style{
				Position:  nsgocore.Absolute,
				Left:      nsgocore.Pt(left),
				Top:       nsgocore.Pt(top),
				Direction: nsgocore.Column,
			},
			StyleFunc: func() nsgocore.Style {
				st := nsgocore.Style{}
				if !reduced {
					st.Transition = nsgocore.Transition{
						Duration:   400 * time.Millisecond,
						Delay:      time.Duration(delayMs) * time.Millisecond,
						Easing:     animEase,
						Properties: animProps,
					}
				}
				if entered.Get() {
					st.Opacity = nsgocore.Alpha(1)
					st.Transform = nsgocore.Transform{Rotate: deg, Scale: 1}
				} else {
					st.Opacity = nsgocore.Alpha(0)
					st.Transform = nsgocore.Transform{TranslateX: startDX, TranslateY: startDY, Rotate: 0, Scale: 0.45}
				}
				return st
			},
			Children: gridRows,
		}
	}

	illustration := nsgocore.View{
		Style: nsgocore.Style{
			Position: nsgocore.Relative,
			Width:    nsgocore.Pt(260),
			Height:   nsgocore.Pt(148),
		},
		Children: []nsgocore.Node{
			pixelGlyph(8, 60, 4.5, -18, 0xE87A3E, []string{
				".#.#",
				"#.#.",
				".#.#",
				"#.#.",
			}, 36, 18, 120),
			pixelGlyph(54, 16, 4.5, -16, 0x4A90E2, []string{
				"###",
				"#.#",
				"...",
				".#.",
			}, 20, 26, 90),
			pixelGlyph(122, 2, 4.5, 22, 0xEAB93E, []string{
				"#.#",
				"#.#",
				"###",
				"#.#",
			}, 0, 30, 140),
			pixelGlyph(184, 18, 4.5, -24, 0x4FB286, []string{
				".#.",
				"#.#",
				".#.",
				"#.#",
			}, -20, 26, 110),
			pixelGlyph(226, 56, 4.5, 16, 0xD864A9, []string{
				"#.#",
				".#.",
				"#.#",
			}, -36, 18, 160),
			cardNode(42, 46, 112, 80, -9, 28, 6, 0),
			cardNode(72, 34, 116, 82, -2, 0, 12, 40),
			cardNode(96, 48, 122, 86, 5, -26, 6, 80),
		},
	}

	return nsgocore.View{
		TestID: "gallery-empty",
		Style: ui.FillRest.Merge(nsgocore.Style{
			Direction:      nsgocore.Column,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			Gap:            10,
			Padding:        nsgocore.All(32),
		}),
		Children: []nsgocore.Node{
			illustration,
			nsgocore.View{
				Style: nsgocore.Style{
					Direction:  nsgocore.Column,
					AlignItems: nsgocore.AlignCenter,
					Gap:        6,
				},
				Children: []nsgocore.Node{
					appui.Text(tr.T("gallery.empty"), 15, ui.Semibold, colors.Text),
					appui.Text(tr.T("gallery.emptyHint"), 12.5, ui.Regular, colors.Muted),
				},
			},
		},
	}
}

func activeSubfolders(host *Host, ws *Workspace) ([]core.Folder, *i18n.Bundle, map[string]core.FolderPreview, bool) {
	if ws.nav.Get() != NavFolder || ws.folderID.Get() == "" {
		return nil, nil, nil, false
	}
	if ws.folders != nil {
		_ = ws.folders.Get()
	}
	children := ws.FolderIndex().Children[ws.folderID.Get()]
	if len(children) == 0 {
		return nil, nil, nil, false
	}
	if host != nil && host.langVer != nil {
		_ = host.langVer.Get()
	}
	return children, host.Translator(), ws.folderPreviews.Get(), true
}

func activateFolderCard(ws *Workspace, id string, ev nsgocore.PressEvent) {
	if ev.Clicks >= 2 || ev.Keyboard || (ws.host != nil && ws.host.IsMobile()) {
		ws.Navigate(NavFolder, id)
		return
	}
	ws.SelectFolder(id)
}

func subfolderItemCount(c core.Folder, pv core.FolderPreview) int {
	if pv.Total > 0 {
		return pv.Total
	}
	return c.ItemCount
}

func subfolderCardBox(cx *nsgocore.Scope, ws *Workspace, tr *i18n.Bundle, c core.Folder, style nsgocore.Style, styleFunc func() nsgocore.Style, children []nsgocore.Node) nsgocore.Node {
	cardDrop := ws.DeclareDropTarget(cx, DropTargetSpec{
		Destination: func() ingest.Destination {
			return ingest.FolderDestination(c.ID)
		},
	})
	return appui.SurfaceBox(cx, appui.SurfaceBoxSpec{
		TestID:    "subfolder-card-" + c.ID,
		Label:     c.Name,
		Hoverable: true,
		Drop:      &cardDrop,
		Highlighted: func() bool {
			return cardDrop.Highlighted() || ws.IsFolderSelected(c.ID)
		},
		OnPress: func(ev nsgocore.PressEvent) { activateFolderCard(ws, c.ID, ev) },
		OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
			ws.PopupMenu(folderContextMenu(ws, tr, c), ev.PagePosition)
		},
		Style:     style,
		StyleFunc: styleFunc,
		Children:  children,
	})
}

func renderFolderPreviewTile(cx *nsgocore.Scope, ws *Workspace, item core.Item, fallbackDocSize nsgocore.Points) nsgocore.Node {
	return thumb.Render(cx, thumb.Spec{
		ImagePath:       ws.ItemImagePathCached(item),
		Ext:             item.Extension,
		MediaKind:       MediaKind(item),
		BlurFn:          func() bool { return ws.prefs.Get().PrivacyMode },
		DocSize:         fallbackDocSize,
		ResolveFileIcon: ws.host.ResolveFileIcon,
	})
}

func renderSubfolderStrip(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	displayModeMemo := nsgocore.NewMemo(cx, func() string {
		return ws.prefs.Get().FolderDisplayMode
	})
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if displayModeMemo.Get() != FolderDisplayStrip {
			return nil
		}
		children, tr, previews, ok := activeSubfolders(host, ws)
		if !ok {
			return nil
		}
		colors := ui.ColorsOf(cx)

		cards := make([]nsgocore.Node, 0, len(children))
		for _, child := range children {
			c := child
			pv := previews[c.ID]
			count := subfolderItemCount(c, pv)
			var thumbNode nsgocore.Node = nsgocore.View{
				Style: nsgocore.Style{
					Width:          nsgocore.Pt(40),
					Height:         nsgocore.Pt(40),
					CornerRadius:   6,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
				},
				StyleFunc: appui.Filled(colors.Inset),
				Children:  []nsgocore.Node{icons.Node(icons.Folder, 18, colors.Accent)},
			}
			if len(pv.Items) > 0 {
				if p := ws.ItemImagePathCached(pv.Items[0]); p != "" {
					thumbNode = nsgocore.View{
						Style: nsgocore.Style{
							Width:        nsgocore.Pt(40),
							Height:       nsgocore.Pt(40),
							CornerRadius: 6,
							Overflow:     nsgocore.Hidden,
						},
						Children: []nsgocore.Node{
							nsgocore.Image{
								Source:     nsgocore.Src(p),
								ResizeMode: nsgocore.Cover,
								Style:      nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pct(100)},
								StyleFunc: func() nsgocore.Style {
									if ws.prefs.Get().PrivacyMode {
										return thumb.PrivacyImageStyle()
									}
									return nsgocore.Style{}
								},
							},
						},
					}
				}
			}

			cards = append(cards, subfolderCardBox(
				cx, ws, tr, c,
				nsgocore.Style{
					Direction:    nsgocore.Row,
					AlignItems:   nsgocore.AlignCenter,
					Width:        nsgocore.Pt(164),
					Padding:      nsgocore.All(8),
					CornerRadius: 10,
					Gap:          8,
				},
				nil,
				[]nsgocore.Node{
					thumbNode,
					nsgocore.View{
						Style: nsgocore.Style{FlexGrow: 1, Gap: 2},
						Children: []nsgocore.Node{
							appui.Text(c.Name, 12, ui.Medium, colors.Text),
							appui.Text(fmt.Sprintf("%d", count), 11, ui.Regular, colors.Muted),
						},
					},
				},
			))
		}

		return nsgocore.View{
			TestID: "gallery-subfolders",
			Style: nsgocore.Style{
				Borders: nsgocore.Edges{Bottom: 1},
				Gap:     6,
			},
			StyleFunc: func() nsgocore.Style {
				pad := nsgocore.Edges{Left: 12, Right: 12, Top: 8, Bottom: 8}
				if host != nil && host.IsMobile() && !ws.IsMobileFiltersOpen() {
					safe := nsgocore.Insets(cx)
					pad.Top = safe.Top + 56
				}
				return nsgocore.Style{
					Padding:     pad,
					BorderColor: colors.Border(),
				}
			},
			Children: []nsgocore.Node{
				appui.Text(tr.Tf("workspace.subfoldersCount", map[string]any{"count": len(children)}), 12, ui.Semibold, colors.Muted),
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

func renderSubfolderCanvas(cx *nsgocore.Scope, host *Host, ws *Workspace, canvasWidth *nsgocore.Signal[float64]) nsgocore.Node {
	const (
		padX        = 12.0
		gap         = 10.0
		targetCardW = 172.0
		cardH       = 158.0
		thumbH      = 114.0
	)
	folderPrefsMemo := nsgocore.NewMemo(cx, func() folderDisplayPrefs {
		p := ws.prefs.Get()
		styleMode := p.FolderStyleMode
		if styleMode == "" {
			styleMode = FolderStyleSimple
		}
		return folderDisplayPrefs{
			displayMode: p.FolderDisplayMode,
			styleMode:   styleMode,
		}
	})
	cardWidthMemo := nsgocore.NewMemo(cx, func() float64 {
		availW := max(canvasWidth.Get()-padX*2, 200.0)
		cols := max(int((availW+gap)/(targetCardW+gap)), 1)
		cardW := math.Floor((availW - gap*float64(cols-1)) / float64(cols))
		if cardW < 132 {
			cardW = 132
		}
		return cardW
	})

	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		fp := folderPrefsMemo.Get()
		if fp.displayMode != FolderDisplayCanvas {
			return nil
		}
		children, tr, previews, ok := activeSubfolders(host, ws)
		if !ok {
			return nil
		}
		colors := ui.ColorsOf(cx)
		collapsed := ws.subfoldersCollapsed != nil && ws.subfoldersCollapsed.Get()

		chev := icons.ChevronDown
		if collapsed {
			chev = icons.ChevronRight
		}
		headerToggle := nsgocore.View{
			TestID: "gallery-subfolders-toggle",
			Label:  tr.Tf("workspace.subfoldersCount", map[string]any{"count": len(children)}),
			Role:   nsgocore.RoleButton,
			OnPress: func(nsgocore.PressEvent) {
				if ws.subfoldersCollapsed != nil {
					ws.subfoldersCollapsed.Set(!ws.subfoldersCollapsed.Get())
				}
			},
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				AlignSelf:    nsgocore.AlignStart,
				Gap:          6,
				Padding:      nsgocore.Symmetric(4, 6),
				CornerRadius: 6,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{Hover: &nsgocore.Style{Background: colors.Hover()}}
			},
			Children: []nsgocore.Node{
				icons.Node(chev, 13, colors.Muted),
				appui.Text(tr.Tf("workspace.subfoldersCount", map[string]any{"count": len(children)}), 12, ui.Semibold, colors.Text),
			},
		}

		sectionChildren := []nsgocore.Node{headerToggle}
		if !collapsed {
			cards := make([]nsgocore.Node, 0, len(children))
			for _, child := range children {
				c := child
				pv := previews[c.ID]
				count := subfolderItemCount(c, pv)
				if fp.styleMode == FolderStyleRefined {
					cards = append(cards, renderRefinedFolderCard(cx, ws, tr, c, pv, count, cardWidthMemo.Get, cardH))
				} else {
					cards = append(cards, renderSimpleFolderCard(cx, ws, tr, c, pv, count, cardWidthMemo.Get, cardH, thumbH))
				}
			}

			sectionChildren = append(sectionChildren, nsgocore.View{
				TestID: "gallery-subfolders-grid",
				Style: nsgocore.Style{
					Direction: nsgocore.Row,
					Wrap:      nsgocore.Wrap,
					Gap:       gap,
				},
				Children: cards,
			})
		}

		return nsgocore.View{
			TestID: "gallery-subfolders",
			Style: nsgocore.Style{
				Padding: nsgocore.Edges{Left: padX, Right: padX, Top: 10, Bottom: 4},
				Gap:     8,
			},
			Children: sectionChildren,
		}
	})
}

func renderSimpleFolderCard(cx *nsgocore.Scope, ws *Workspace, tr *i18n.Bundle, c core.Folder, pv core.FolderPreview, count int, cardWidthFn func() float64, cardH, thumbH float64) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	var thumbContent nsgocore.Node
	switch len(pv.Items) {
	case 0:
		thumbContent = nsgocore.View{
			Style: nsgocore.Style{
				Width:          nsgocore.Pct(100),
				Height:         nsgocore.Pct(100),
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
			},
			Children: []nsgocore.Node{icons.Node(icons.Folder, 28, colors.Accent)},
		}
	case 1:
		thumbContent = renderFolderPreviewTile(cx, ws, pv.Items[0], 46)
	default:
		rows := make([]nsgocore.Node, 0, 2)
		for r := range 2 {
			cells := make([]nsgocore.Node, 0, 2)
			for col := range 2 {
				idx := r*2 + col
				var cellChild nsgocore.Node
				if idx < len(pv.Items) {
					cellChild = renderFolderPreviewTile(cx, ws, pv.Items[idx], 24)
				} else {
					cellChild = nsgocore.View{
						Style: nsgocore.Style{
							Width:          nsgocore.Pct(100),
							Height:         nsgocore.Pct(100),
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifyCenter,
						},
						Children: []nsgocore.Node{icons.Node(icons.Folder, 12, func() nsgocore.Color { return colors.Muted().Faded(0.45) })},
					}
				}
				cells = append(cells, nsgocore.View{
					Style: nsgocore.Style{
						FlexGrow:   1,
						FlexShrink: nsgocore.Shrink(1),
						Height:     nsgocore.Pct(100),
						Overflow:   nsgocore.Hidden,
					},
					StyleFunc: appui.Filled(colors.Surface),
					Children:  []nsgocore.Node{cellChild},
				})
			}
			rows = append(rows, nsgocore.View{
				Style: nsgocore.Style{
					Direction:  nsgocore.Row,
					Width:      nsgocore.Pct(100),
					FlexGrow:   1,
					FlexShrink: nsgocore.Shrink(1),
					Gap:        2,
				},
				Children: cells,
			})
		}
		thumbContent = nsgocore.View{
			Style: nsgocore.Style{
				Width:  nsgocore.Pct(100),
				Height: nsgocore.Pt(nsgocore.Points(thumbH)),
				Gap:    2,
			},
			Children: rows,
		}
	}

	previewBox := nsgocore.View{
		Style: nsgocore.Style{
			Width:        nsgocore.Pct(100),
			Height:       nsgocore.Pt(nsgocore.Points(thumbH)),
			CornerRadius: 7,
			Overflow:     nsgocore.Hidden,
		},
		StyleFunc: appui.Filled(colors.Inset),
		Children:  []nsgocore.Node{thumbContent},
	}

	footerRow := nsgocore.View{
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			Width:      nsgocore.Pct(100),
			Height:     nsgocore.Pt(22),
			Padding:    nsgocore.Symmetric(0, 2),
			Gap:        5,
		},
		Children: []nsgocore.Node{
			icons.Node(icons.Folder, 13, colors.Muted),
			nsgocore.Text{
				Content:   c.Name,
				MaxLines:  1,
				Style:     nsgocore.Style{FontSize: 12, FontWeight: ui.Medium, FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
				StyleFunc: appui.Colored(colors.Text),
			},
			appui.Text(fmt.Sprintf("%d", count), 11, ui.Regular, colors.Muted),
		},
	}

	return subfolderCardBox(
		cx, ws, tr, c,
		nsgocore.Style{
			Height:       nsgocore.Pt(nsgocore.Points(cardH)),
			Padding:      nsgocore.All(6),
			CornerRadius: 10,
			Gap:          6,
		},
		func() nsgocore.Style {
			return nsgocore.Style{Width: nsgocore.Pt(nsgocore.Points(cardWidthFn()))}
		},
		[]nsgocore.Node{previewBox, footerRow},
	)
}

func renderRefinedFolderCard(cx *nsgocore.Scope, ws *Workspace, tr *i18n.Bundle, c core.Folder, pv core.FolderPreview, count int, cardWidthFn func() float64, cardH float64) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	hovered := nsgocore.NewSignal(cx, false)
	cardDrop := ws.DeclareDropTarget(cx, DropTargetSpec{
		Destination: func() ingest.Destination {
			return ingest.FolderDestination(c.ID)
		},
	})
	isActive := func() bool {
		return hovered.Get() || cardDrop.Highlighted()
	}

	animDur := func() time.Duration {
		if ws.prefs.Get().EnableTransitions {
			return 220 * time.Millisecond
		}
		return 0
	}
	animEase := nsgocore.Curve{X1: 0.22, Y1: 1, X2: 0.36, Y2: 1}

	const (
		folderW = 118.0
		folderH = 92.0
		pocketH = 62.0
	)

	backCanvas := nsgocore.Canvas{
		Style: nsgocore.Style{
			Position: nsgocore.Absolute,
			Bottom:   nsgocore.Pt(0),
			Width:    nsgocore.Pt(folderW),
			Height:   nsgocore.Pt(folderH),
		},
		Draw: func(d *nsgocore.Drawing, sz nsgocore.Size) {
			w, h := float32(sz.Width), float32(sz.Height)
			if w <= 0 || h <= 0 {
				return
			}
			base := colors.Accent()
			topCol := nsgocore.RGB(0x000000).Faded(0.24).Over(base)
			botCol := nsgocore.RGB(0x000000).Faded(0.38).Over(base)
			r := float32(10)
			tabW := w * 0.40
			stepEnd := w * 0.52
			shY := float32(11)

			d.MoveTo(r, 0)
			d.LineTo(tabW-6, 0)
			d.QuadTo(tabW+2, 0, tabW+6, shY*0.55)
			d.QuadTo(stepEnd-4, shY, stepEnd+6, shY)
			d.LineTo(w-r, shY)
			d.QuadTo(w, shY, w, shY+r)
			d.LineTo(w, h-r)
			d.QuadTo(w, h, w-r, h)
			d.LineTo(r, h)
			d.QuadTo(0, h, 0, h-r)
			d.LineTo(0, r)
			d.QuadTo(0, 0, r, 0)
			d.ClosePath()
			d.SetFillGradient(nsgocore.CanvasLinear(0, 0, 0, h,
				nsgocore.GradientStop{Offset: 0, Color: topCol},
				nsgocore.GradientStop{Offset: 1, Color: botCol},
			))
			d.Fill()
		},
	}

	previewSheet := func(idx int, restRot, hoverRot, restX, hoverX, restY, hoverY float32) nsgocore.Node {
		var inner nsgocore.Node
		if idx < len(pv.Items) {
			inner = renderFolderPreviewTile(cx, ws, pv.Items[idx], 24)
		} else {
			inner = nsgocore.View{
				Style: nsgocore.Style{
					Width:   nsgocore.Pct(100),
					Height:  nsgocore.Pct(100),
					Padding: nsgocore.All(7),
					Gap:     4,
				},
				StyleFunc: appui.Filled(colors.Surface),
				Children: []nsgocore.Node{
					nsgocore.View{
						Style:     nsgocore.Style{Width: nsgocore.Pct(78), Height: nsgocore.Pt(4), CornerRadius: 2},
						StyleFunc: func() nsgocore.Style { return nsgocore.Style{Background: colors.Muted().Faded(0.28)} },
					},
					nsgocore.View{
						Style:     nsgocore.Style{Width: nsgocore.Pct(56), Height: nsgocore.Pt(4), CornerRadius: 2},
						StyleFunc: func() nsgocore.Style { return nsgocore.Style{Background: colors.Muted().Faded(0.2)} },
					},
				},
			}
		}

		return nsgocore.View{
			Style: nsgocore.Style{
				Position:     nsgocore.Absolute,
				Bottom:       nsgocore.Pt(20),
				Width:        nsgocore.Pt(50),
				Height:       nsgocore.Pt(62),
				CornerRadius: 7,
				BorderWidth:  2,
				Overflow:     nsgocore.Hidden,
				Shadows: []nsgocore.BoxShadow{
					{Offset: nsgocore.Point{Y: 3}, Blur: 8, Color: nsgocore.RGB(0x000000).Faded(0.22)},
				},
			},
			StyleFunc: func() nsgocore.Style {
				trf := nsgocore.Transform{Rotate: restRot, TranslateX: nsgocore.Points(restX), TranslateY: nsgocore.Points(restY), Scale: 1}
				if isActive() {
					trf = nsgocore.Transform{Rotate: hoverRot, TranslateX: nsgocore.Points(hoverX), TranslateY: nsgocore.Points(hoverY), Scale: 1.04}
				}
				return nsgocore.Style{
					BorderColor: nsgocore.RGB(0xffffff).Faded(0.9),
					Background:  colors.Surface(),
					Transform:   trf,
					Transition: nsgocore.Transition{
						Duration:   animDur(),
						Easing:     animEase,
						Properties: nsgocore.TransitionTransform,
					},
				}
			},
			Children: []nsgocore.Node{inner},
		}
	}

	var previewNodes []nsgocore.Node
	switch len(pv.Items) {
	case 0:
		previewNodes = []nsgocore.Node{
			previewSheet(0, -5, -9, -12, -18, 8, -2),
			previewSheet(1, 5, 9, 12, 18, 10, 0),
		}
	case 1:
		previewNodes = []nsgocore.Node{
			previewSheet(0, -3, -5, 0, 0, 5, -6),
		}
	default:
		previewNodes = []nsgocore.Node{
			previewSheet(0, -6, -10, -14, -20, 6, -5),
			previewSheet(1, 6, 10, 14, 20, 8, -3),
		}
	}

	frontCanvas := nsgocore.Canvas{
		Style: nsgocore.Style{
			Position: nsgocore.Absolute,
			Bottom:   nsgocore.Pt(0),
			Width:    nsgocore.Pt(folderW),
			Height:   nsgocore.Pt(pocketH),
		},
		StyleFunc: func() nsgocore.Style {
			trf := nsgocore.Transform{TranslateY: 0, ScaleY: 1}
			if isActive() {
				trf = nsgocore.Transform{TranslateY: 3, ScaleY: 0.94}
			}
			return nsgocore.Style{
				Transform: trf,
				Transition: nsgocore.Transition{
					Duration:   animDur(),
					Easing:     animEase,
					Properties: nsgocore.TransitionTransform,
				},
			}
		},
		Draw: func(d *nsgocore.Drawing, sz nsgocore.Size) {
			w, h := float32(sz.Width), float32(sz.Height)
			if w <= 0 || h <= 0 {
				return
			}
			base := colors.Accent()
			topCol := nsgocore.RGB(0xffffff).Faded(0.18).Over(base)
			botCol := nsgocore.RGB(0x000000).Faded(0.14).Over(base)
			r := float32(10)
			lipX0 := w * 0.38
			lipX1 := w * 0.50
			lipDrop := float32(8)

			d.MoveTo(r, 0)
			d.LineTo(lipX0-6, 0)
			d.QuadTo(lipX0+2, 0, lipX0+6, lipDrop*0.5)
			d.QuadTo(lipX1-4, lipDrop, lipX1+6, lipDrop)
			d.LineTo(w-r, lipDrop)
			d.QuadTo(w, lipDrop, w, lipDrop+r)
			d.LineTo(w, h-r)
			d.QuadTo(w, h, w-r, h)
			d.LineTo(r, h)
			d.QuadTo(0, h, 0, h-r)
			d.LineTo(0, r)
			d.QuadTo(0, 0, r, 0)
			d.ClosePath()
			d.SetFillGradient(nsgocore.CanvasLinear(0, 0, 0, h,
				nsgocore.GradientStop{Offset: 0, Color: topCol},
				nsgocore.GradientStop{Offset: 0.55, Color: base},
				nsgocore.GradientStop{Offset: 1, Color: botCol},
			))
			d.Fill()

			d.SetStrokeColor(nsgocore.RGB(0xffffff).Faded(0.32))
			d.SetLineWidth(1.2)
			d.Stroke()
		},
	}

	folderVisualChildren := make([]nsgocore.Node, 0, 2+len(previewNodes))
	folderVisualChildren = append(folderVisualChildren, backCanvas)
	folderVisualChildren = append(folderVisualChildren, previewNodes...)
	folderVisualChildren = append(folderVisualChildren, frontCanvas)

	folderStage := nsgocore.View{
		TestID: "subfolder-refined-visual-" + c.ID,
		Style: nsgocore.Style{
			Width:          nsgocore.Pt(folderW + 12),
			Height:         nsgocore.Pt(folderH + 10),
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyEnd,
		},
		Children: folderVisualChildren,
	}

	meta := nsgocore.View{
		Style: nsgocore.Style{
			Width:      nsgocore.Pct(100),
			AlignItems: nsgocore.AlignCenter,
			Gap:        2,
		},
		Children: []nsgocore.Node{
			nsgocore.Text{
				Content:   c.Name,
				MaxLines:  1,
				Style:     nsgocore.Style{FontSize: 12.5, FontWeight: ui.Semibold, TextAlign: nsgocore.TextAlignCenter, MaxWidth: nsgocore.Pct(100)},
				StyleFunc: appui.Colored(colors.Text),
			},
			nsgocore.Text{
				Content:   tr.Tf("workspace.itemCount", map[string]any{"count": count}),
				MaxLines:  1,
				Style:     nsgocore.Style{FontSize: 11, FontWeight: ui.Regular, TextAlign: nsgocore.TextAlignCenter, MaxWidth: nsgocore.Pct(100)},
				StyleFunc: appui.Colored(colors.Muted),
			},
		},
	}

	return nsgocore.View{
		TestID: "subfolder-card-" + c.ID,
		Label:  c.Name,
		Role:   nsgocore.RoleButton,
		Style: nsgocore.Style{
			Height:         nsgocore.Pt(nsgocore.Points(cardH)),
			Padding:        nsgocore.Symmetric(8, 8),
			CornerRadius:   12,
			BorderWidth:    1,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			Gap:            6,
		},
		StyleFunc: func() nsgocore.Style {
			bg := nsgocore.Transparent
			border := nsgocore.Transparent
			if cardDrop.Highlighted() || ws.IsFolderSelected(c.ID) {
				bg = colors.Accent().Faded(0.14)
				border = colors.Accent()
			} else if hovered.Get() {
				bg = colors.Surface()
				border = colors.Border()
			}
			return nsgocore.Style{
				Width:       nsgocore.Pt(nsgocore.Points(cardWidthFn())),
				Background:  bg,
				BorderColor: border,
				Transition: nsgocore.Transition{
					Duration:   160 * time.Millisecond,
					Easing:     animEase,
					Properties: nsgocore.TransitionBackground | nsgocore.TransitionBorder,
				},
			}
		},
		OnMouseEnter:    func(nsgocore.MouseEvent) { hovered.Set(true) },
		OnMouseLeave:    func(nsgocore.MouseEvent) { hovered.Set(false) },
		OnPress:         func(ev nsgocore.PressEvent) { activateFolderCard(ws, c.ID, ev) },
		OnFileDragEnter: cardDrop.OnFileDragEnter,
		OnFileDragLeave: cardDrop.OnFileDragLeave,
		OnFileDrop:      cardDrop.OnFileDrop,
		Desktop:         cardDrop.DesktopProps(),
		OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
			ws.PopupMenu(folderContextMenu(ws, tr, c), ev.PagePosition)
		},
		Children: []nsgocore.Node{folderStage, meta},
	}
}

func viewContextMenu(ws *Workspace, tr *i18n.Bundle) []desktop.MenuItem {
	p := ws.prefs.Get()
	curRowH := ws.RowHeight()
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
	items = append(items, desktop.MenuItem{
		Label: tr.T("contextMenu.refresh"),
		OnSelect: func() {
			ws.RefreshAll()
			ws.Toast(ui.ToastInfo, appui.FormatBytes(ws.totalSize.Get()))
		},
	})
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
			Checked:   ws.IsSidebarOpen(),
			OnSelect:  ws.ToggleSidebar,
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
			Checked:   ws.IsInspectorOpen(),
			OnSelect:  ws.ToggleInspector,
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
				{
					Label:    tr.T("contextMenu.layoutFreeform"),
					Radio:    true,
					Checked:  layoutMode == "freeform",
					OnSelect: func() { ws.SavePrefs(func(pf *Prefs) { pf.LayoutMode = "freeform" }) },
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
						Checked:  int(curRowH+0.5) == r,
						OnSelect: func() { ws.SetRowHeight(float64(r), true) },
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

	copyIDLabel := tr.T("contextMenu.copyId")
	if len(sel) > 1 {
		copyIDLabel = tr.Tf("contextMenu.copyIds", map[string]any{"count": len(sel)})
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
				Label: copyIDLabel,
				OnSelect: func() {
					ws.CopyItemIDs(sel, tr)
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
	if ws.AISearchAvailable() && (item.HasThumbnail || MediaKind(item) == "image") {
		target := item
		items = append(items, desktop.MenuItem{
			Label:    tr.T("aiSearch.findSimilarMenu"),
			OnSelect: func() { ws.StartAIComposedSearch(target) },
		})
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
			Label: copyIDLabel,
			OnSelect: func() {
				ws.CopyItemIDs(sel, tr)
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

	if otherLibs := ws.OtherLocalLibraries(); len(otherLibs) > 0 {
		libSub := make([]desktop.MenuItem, 0, len(otherLibs))
		targetIDs := append([]string{}, sel...)
		for _, rawLib := range otherLibs {
			lib := rawLib
			libSub = append(libSub, desktop.MenuItem{
				Label: lib.Name,
				OnSelect: func() {
					ws.SendItemsToLibrary(targetIDs, lib.Path, lib.Name)
				},
			})
		}
		items = append(items, desktop.MenuItem{Label: tr.T("crossLibrary.sendToLibrary"), Items: libSub})
	}

	if item.IsLinked {
		linkedTarget := item
		selectedIDs := append([]string{}, sel...)
		items = append(items,
			desktop.MenuItem{
				Label:    tr.T("crossLibrary.jumpToSource"),
				OnSelect: func() { ws.JumpToLinkedSource(linkedTarget) },
			},
			desktop.MenuItem{
				Label: tr.T("crossLibrary.materialize"),
				OnSelect: func() {
					if ws.svc == nil {
						return
					}
					if len(selectedIDs) > 1 {
						if _, err := ws.svc.BatchMaterializeLinkedItems(selectedIDs); err != nil {
							ws.Toast(ui.ToastError, err.Error())
							return
						}
					} else {
						if _, err := ws.svc.MaterializeLinkedItem(linkedTarget.ID); err != nil {
							ws.Toast(ui.ToastError, err.Error())
							return
						}
					}
					ws.Toast(ui.ToastSuccess, tr.T("crossLibrary.materializedToast"))
					ws.RefreshAll()
				},
			},
		)
	}

	if ws.host != nil && ws.host.pluginHost != nil {
		actCtx := ws.BuildPluginItemContext(sel, &item)
		pluginActs := ws.host.pluginHost.Actions(actCtx)
		if len(pluginActs) > 0 {
			var buildMenuItems func(list []plugin.Action) []desktop.MenuItem
			buildMenuItems = func(list []plugin.Action) []desktop.MenuItem {
				out := make([]desktop.MenuItem, 0, len(list))
				for _, pa := range list {
					act := pa
					if len(act.Items) > 0 {
						out = append(out, desktop.MenuItem{
							Label: act.Title,
							Items: buildMenuItems(act.Items),
						})
					} else {
						out = append(out, desktop.MenuItem{
							Label: act.Title,
							OnSelect: func() {
								ws.ExecutePluginAction(act.ID, actCtx)
							},
						})
					}
				}
				return out
			}
			items = append(items, desktop.MenuItem{
				Label: tr.T("contextMenu.plugins"),
				Items: buildMenuItems(pluginActs),
			})
		}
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
