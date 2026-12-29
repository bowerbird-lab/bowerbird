package nsapp

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

const resourcePickerPageSize = 60

type resourcePickerState struct {
	ws         *Workspace
	open       *nsgocore.Signal[bool]
	windowOpen *nsgocore.Signal[bool]
	title      *nsgocore.Signal[string]
	context    *nsgocore.Signal[string]
	posX       *nsgocore.Signal[float64]
	posY       *nsgocore.Signal[float64]
	width      *nsgocore.Signal[float64]
	height     *nsgocore.Signal[float64]
	query      *nsgocore.Signal[string]
	folderID   *nsgocore.Signal[string]
	items      *nsgocore.Signal[[]core.Item]
	total      *nsgocore.Signal[int]
	loading    *nsgocore.Signal[bool]
	scrollY    *nsgocore.Signal[float64]
	viewportH  *nsgocore.Signal[float64]

	mu          sync.RWMutex
	onPick      func(itemIDs []string, context string)
	loadedOnce  bool
	loadSeq     int
	searchTimer *time.Timer
}

func newResourcePickerState(cx *nsgocore.Scope, ws *Workspace) *resourcePickerState {
	p := &resourcePickerState{
		ws:         ws,
		open:       nsgocore.NewSignal(cx, false),
		windowOpen: nsgocore.NewSignal(cx, false),
		title:      nsgocore.NewSignal(cx, ""),
		context:    nsgocore.NewSignal(cx, ""),
		posX:       nsgocore.NewSignal(cx, -1.0),
		posY:       nsgocore.NewSignal(cx, 62.0),
		width:      nsgocore.NewSignal(cx, 326.0),
		height:     nsgocore.NewSignal(cx, 500.0),
		query:      nsgocore.NewSignal(cx, ""),
		folderID:   nsgocore.NewSignal(cx, ""),
		items:      nsgocore.NewSignalFunc[[]core.Item](cx, nil, nil),
		total:      nsgocore.NewSignal(cx, 0),
		loading:    nsgocore.NewSignal(cx, false),
		scrollY:    nsgocore.NewSignal(cx, 0.0),
		viewportH:  nsgocore.NewSignal(cx, 360.0),
	}
	cx.Cleanup(func() {
		if p.searchTimer != nil {
			p.searchTimer.Stop()
			p.searchTimer = nil
		}
	})
	return p
}

func (p *resourcePickerState) SetPickHandler(fn func(itemIDs []string, context string)) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.onPick = fn
	p.mu.Unlock()
}

func (p *resourcePickerState) ClearPickHandler() {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.onPick = nil
	p.mu.Unlock()
}

func (p *resourcePickerState) emitPick(itemIDs []string) {
	if p == nil || len(itemIDs) == 0 {
		return
	}
	p.mu.RLock()
	fn := p.onPick
	p.mu.RUnlock()
	ctx := p.context.GetUntracked()
	if fn != nil {
		fn(itemIDs, ctx)
		return
	}
	if p.ws != nil && len(itemIDs) > 0 {
		p.ws.SelectItem(itemIDs[0], false)
	}
}

func (p *resourcePickerState) OpenFloating(title, ctx string) {
	if p == nil {
		return
	}
	p.title.Set(strings.TrimSpace(title))
	p.context.Set(strings.TrimSpace(ctx))
	p.open.Set(true)
	if !p.loadedOnce {
		p.reload(false)
	}
}

func (p *resourcePickerState) OpenWindow(host *Host, title, ctx string) {
	if p == nil || host == nil {
		return
	}
	p.title.Set(strings.TrimSpace(title))
	p.context.Set(strings.TrimSpace(ctx))
	p.open.Set(false)
	p.windowOpen.Set(true)
	if !p.loadedOnce {
		p.reload(false)
	}
	_ = host.OpenWindow(core.WindowSpec{
		Name:      "resource-picker",
		Title:     "Resources",
		Width:     356,
		Height:    580,
		MinWidth:  264,
		MinHeight: 360,
	})
}

func (p *resourcePickerState) Toggle(host *Host, mode, title, ctx string) {
	if p == nil {
		return
	}
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "window" {
		if p.windowOpen.GetUntracked() {
			p.Close(host)
			return
		}
		p.OpenWindow(host, title, ctx)
		return
	}
	if p.open.GetUntracked() && p.context.GetUntracked() == strings.TrimSpace(ctx) {
		p.open.Set(false)
		return
	}
	if p.windowOpen.GetUntracked() {
		p.context.Set(strings.TrimSpace(ctx))
		p.title.Set(strings.TrimSpace(title))
		if host != nil {
			host.FocusWindow("resource-picker")
		}
		return
	}
	p.OpenFloating(title, ctx)
}

func (p *resourcePickerState) Close(host *Host) {
	if p == nil {
		return
	}
	p.open.Set(false)
	if p.windowOpen.GetUntracked() {
		p.windowOpen.Set(false)
		if host != nil {
			host.CloseWindow("resource-picker")
		}
	}
}

func (p *resourcePickerState) PopOut(host *Host) {
	if p == nil || host == nil {
		return
	}
	p.OpenWindow(host, p.title.GetUntracked(), p.context.GetUntracked())
}

func (p *resourcePickerState) DockBack(host *Host) {
	if p == nil {
		return
	}
	p.windowOpen.Set(false)
	if host != nil {
		host.CloseWindow("resource-picker")
	}
	p.open.Set(true)
	if !p.loadedOnce {
		p.reload(false)
	}
}

func (p *resourcePickerState) scheduleReload() {
	ws := p.ws
	if ws != nil && ws.syncLoad {
		p.reload(false)
		return
	}
	if p.searchTimer != nil {
		p.searchTimer.Stop()
	}
	p.searchTimer = time.AfterFunc(110*time.Millisecond, func() {
		if ws == nil {
			return
		}
		ws.postUI(func() {
			if !ws.isDisposed() {
				p.reload(false)
			}
		})
	})
}

func (p *resourcePickerState) reload(appendPage bool) {
	ws := p.ws
	if ws == nil || ws.svc == nil || ws.remoteClient != nil {
		return
	}
	p.loadedOnce = true
	p.loadSeq++
	seq := p.loadSeq
	query := strings.TrimSpace(p.query.GetUntracked())
	folderID := p.folderID.GetUntracked()
	offset := 0
	var existing []core.Item
	if appendPage {
		existing = p.items.GetUntracked()
		offset = len(existing)
	} else {
		p.scrollY.Set(0)
	}
	var scope []string
	if folderID != "" && ws.FolderIndex() != nil {
		scope = ws.FolderIndex().ScopeIDs(folderID, true)
	}
	p.loading.Set(true)
	run := func() {
		page, err := ws.svc.QueryWorkspace(query, "desc", offset, resourcePickerPageSize, scope, false)
		ws.postUI(func() {
			if ws.isDisposed() || seq != p.loadSeq {
				return
			}
			p.loading.Set(false)
			if err != nil || page == nil {
				if !appendPage {
					p.items.Set(nil)
					p.total.Set(0)
				}
				return
			}
			if appendPage {
				merged := make([]core.Item, 0, len(existing)+len(page.Items))
				merged = append(merged, existing...)
				merged = append(merged, page.Items...)
				p.items.Set(merged)
			} else {
				p.items.Set(page.Items)
			}
			p.total.Set(page.Total)
		})
	}
	if ws.syncLoad {
		run()
		return
	}
	go run()
}

func renderResourcePickerTrigger(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	if host != nil && host.IsMobile() {
		return nil
	}
	colors := ui.ColorsOf(cx)
	return nsgocore.View{
		TestID: "header-resource-picker-btn",
		Role:   nsgocore.RoleButton,
		Label:  "Resources Mini-Window",
		Style: nsgocore.Style{
			Width:          nsgocore.Pt(28),
			Height:         nsgocore.Pt(28),
			CornerRadius:   7,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			FlexShrink:     nsgocore.NoShrink,
		},
		StyleFunc: func() nsgocore.Style {
			active := ws.resourcePicker != nil && (ws.resourcePicker.open.Get() || ws.resourcePicker.windowOpen.Get())
			if active {
				return nsgocore.Style{Background: colors.Accent().Faded(0.18)}
			}
			return nsgocore.Style{
				Background: nsgocore.Transparent,
				Hover:      &nsgocore.Style{Background: colors.Hover()},
			}
		},
		OnPress: func(nsgocore.PressEvent) {
			if ws.resourcePicker != nil {
				ws.resourcePicker.Toggle(host, "floating", "", "")
			}
		},
		OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
			if ws.resourcePicker == nil {
				return
			}
			ws.PopupMenu([]desktop.MenuItem{
				{
					Label: "Open Floating Mini-Window",
					OnSelect: func() {
						ws.resourcePicker.OpenFloating("", "")
					},
				},
				{
					Label: "Open in New Window",
					OnSelect: func() {
						ws.resourcePicker.OpenWindow(host, "", "")
					},
				},
			}, ev.PagePosition)
		},
		Children: []nsgocore.Node{
			icons.Node(icons.ImagePlus, 15, func() nsgocore.Color {
				if ws.resourcePicker != nil && (ws.resourcePicker.open.Get() || ws.resourcePicker.windowOpen.Get()) {
					return colors.Accent()
				}
				return colors.Muted()
			}),
		},
	}
}

func renderResourcePickerBody(cx *nsgocore.Scope, host *Host, ws *Workspace, p *resourcePickerState, tr *i18n.Bundle, inWindow bool) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	var dragStartX, dragStartY float64

	titleLabel := func() string {
		if t := strings.TrimSpace(p.title.Get()); t != "" {
			return t
		}
		if tr != nil {
			if s := tr.T("canvas.pickerTitle"); s != "" && s != "canvas.pickerTitle" {
				return s
			}
		}
		return "Resources"
	}

	headerBtns := []nsgocore.Node{}
	if inWindow {
		headerBtns = append(headerBtns, appui.GhostIconButton("resource-picker-dock", icons.PanelRight, "Dock to Main Window", 24, func() {
			p.DockBack(host)
		}))
	} else {
		headerBtns = append(headerBtns, appui.GhostIconButton("resource-picker-popout", icons.ExternalLink, "Open in New Window", 24, func() {
			p.PopOut(host)
		}))
		headerBtns = append(headerBtns, appui.GhostIconButton("resource-picker-close", icons.X, "Close", 24, func() {
			p.Close(host)
		}))
	}

	header := nsgocore.View{
		TestID: "resource-picker-header",
		Style: nsgocore.Style{
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifySpaceBetween,
			Padding:        nsgocore.Edges{Top: 9, Left: 11, Right: 7, Bottom: 8},
			FlexShrink:     nsgocore.NoShrink,
			Borders:        nsgocore.Edges{Bottom: 1},
		},
		StyleFunc: func() nsgocore.Style {
			st := nsgocore.Style{BorderColors: nsgocore.EdgeColors{Bottom: colors.Border()}}
			if !inWindow {
				st.Cursor = nsgocore.CursorGrab
			}
			return st
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6, FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
				Children: []nsgocore.Node{
					icons.Node(icons.ImagePlus, 14, colors.Accent),
					nsgocore.Text{
						ContentFunc: titleLabel,
						MaxLines:    1,
						Style:       nsgocore.Style{FontSize: 12.5, FontWeight: ui.Semibold},
						StyleFunc:   appui.Colored(colors.Text),
					},
					nsgocore.Text{
						ContentFunc: func() string { return fmt.Sprintf("%d", p.total.Get()) },
						Style:       nsgocore.Style{FontSize: 11},
						StyleFunc:   appui.Colored(colors.Faint),
					},
				},
			},
			nsgocore.View{
				Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 2},
				Children: headerBtns,
			},
		},
	}
	if !inWindow {
		header.OnPan = func(ev nsgocore.PanEvent) {
			switch ev.Phase {
			case nsgocore.GestureBegan:
				dragStartX = p.posX.GetUntracked()
				if dragStartX < 0 {
					dragStartX = 680
				}
				dragStartY = p.posY.GetUntracked()
			case nsgocore.GestureChanged, nsgocore.GestureEnded:
				nx := math.Max(12, dragStartX+float64(ev.Translation.X))
				ny := math.Max(12, dragStartY+float64(ev.Translation.Y))
				p.posX.Set(nx)
				p.posY.Set(ny)
			}
		}
	}

	searchRow := nsgocore.View{
		Style: nsgocore.Style{
			Padding:    nsgocore.Edges{Top: 8, Left: 10, Right: 10, Bottom: 4},
			FlexShrink: nsgocore.NoShrink,
		},
		Children: []nsgocore.Node{
			appui.Input(appui.InputSpec{
				TestID:      "resource-picker-search",
				Placeholder: "Search assets...",
				Value:       p.query.Get,
				OnChange: func(v string) {
					p.query.Set(v)
					p.scheduleReload()
				},
				OnSubmit: func(string) {
					p.reload(false)
				},
			}),
		},
	}

	folderStrip := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		_ = ws.folders.Get()
		opts := ws.FolderIndex().Options
		if len(opts) == 0 {
			return nil
		}
		selectOpts := make([]ui.Option[string], 0, len(opts)+1)
		selectOpts = append(selectOpts, ui.Option[string]{
			Value:  "",
			Label:  tr.T("filters.allFolders"),
			TestID: "resource-picker-folder-all",
		})
		for _, f := range opts {
			opt := f
			selectOpts = append(selectOpts, ui.Option[string]{
				Value:  opt.ID,
				Label:  strings.TrimSpace(opt.Name),
				TestID: "resource-picker-folder-" + opt.ID,
			})
		}
		return nsgocore.View{
			Style: nsgocore.Style{
				Direction:  nsgocore.Row,
				AlignItems: nsgocore.AlignCenter,
				Gap:        6,
				Padding:    nsgocore.Edges{Top: 4, Left: 10, Right: 10, Bottom: 8},
				FlexShrink: nsgocore.NoShrink,
			},
			Children: []nsgocore.Node{
				icons.Node(icons.Folder, 13, colors.Muted),
				nsgocore.View{
					Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
					Children: []nsgocore.Node{
						appui.StyledFilterSelect(cx, appui.SelectSpec[string]{
							TestID:            "resource-picker-folder-select",
							Label:             tr.T("filters.folder"),
							Placeholder:       tr.T("filters.allFolders"),
							Style:             nsgocore.Style{Width: nsgocore.Pct(100)},
							MotionMode:        ws.MotionMode,
							Searchable:        len(opts) > 6,
							SearchPlaceholder: tr.T("contextMenu.searchFolderPlaceholder"),
							Empty:             tr.T("contextMenu.noResults"),
							Value:             p.folderID.Get,
							Options:           selectOpts,
							OnChange: func(v string) {
								p.folderID.Set(v)
								p.reload(false)
							},
						}),
					},
				},
				nsgocore.Show{
					When: func() bool { return p.folderID.Get() != "" },
					Then: func(*nsgocore.Scope) nsgocore.Node {
						return appui.GhostIconButton("resource-picker-folder-clear", icons.X, "Clear", 24, func() {
							p.folderID.Set("")
							p.reload(false)
						})
					},
				},
			},
		}
	})

	type pickerRowRange struct {
		start int
		end   int
		total int
		cols  int
		size  float64
	}
	const tileGap = 6.0
	const overscan = 2
	gridWidthSig := nsgocore.NewSignal(cx, 300.0)
	rowRange := nsgocore.NewMemo(cx, func() pickerRowRange {
		n := len(p.items.Get())
		avail := math.Max(180, gridWidthSig.Get())
		cols := max(2, int(math.Floor((avail+tileGap)/92.0)))
		tileSize := math.Floor((avail - float64(cols-1)*tileGap) / float64(cols))
		if tileSize < 64 {
			tileSize = 64
		}
		pitch := tileSize + tileGap
		totalRows := (n + cols - 1) / cols
		if totalRows == 0 {
			return pickerRowRange{cols: cols, size: tileSize}
		}
		sy := p.scrollY.Get()
		vh := math.Max(tileSize, p.viewportH.Get())
		start := max(0, int(math.Floor(sy/pitch))-overscan)
		end := min(totalRows, int(math.Ceil((sy+vh)/pitch))+overscan)
		return pickerRowRange{start: start, end: end, total: totalRows, cols: cols, size: tileSize}
	})

	grid := nsgocore.Scroll{
		TestID: "resource-picker-scroll",
		Style:  ui.FillRest.Merge(nsgocore.Style{Padding: nsgocore.Edges{Top: 2, Left: 10, Right: 10, Bottom: 10}}),
		OnLayout: func(b nsgocore.Bounds) {
			w := float64(b.Size.Width) - 20
			if w > 80 {
				gridWidthSig.Set(w)
			}
			if b.Size.Height > 0 {
				p.viewportH.Set(float64(b.Size.Height))
			}
		},
		OnScroll: func(ev nsgocore.ScrollEvent) {
			if ev.Stale {
				return
			}
			p.scrollY.Set(math.Max(0, float64(ev.Offset.Y)))
			if ev.Size.Height > 0 {
				p.viewportH.Set(float64(ev.Size.Height))
			}
			if ev.ContentSize.Height > 0 && ev.Size.Height > 0 &&
				float64(ev.Offset.Y+ev.Size.Height) >= float64(ev.ContentSize.Height)-220 {
				if !p.loading.GetUntracked() && len(p.items.GetUntracked()) < p.total.GetUntracked() {
					p.reload(true)
				}
			}
		},
		Children: []nsgocore.Node{
			nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				list := p.items.Get()
				if len(list) == 0 {
					if p.loading.Get() {
						return nsgocore.View{
							Style:    nsgocore.Style{Padding: nsgocore.All(24), AlignItems: nsgocore.AlignCenter},
							Children: []nsgocore.Node{appui.Text(tr.T("common.loading"), 11.5, ui.Regular, colors.Faint)},
						}
					}
					return nsgocore.View{
						Style: nsgocore.Style{Padding: nsgocore.All(24), AlignItems: nsgocore.AlignCenter, Gap: 6},
						Children: []nsgocore.Node{
							icons.Node(icons.Image, 24, colors.Faint),
							appui.Text("No resources found", 11.5, ui.Regular, colors.Faint),
						},
					}
				}
				rng := rowRange.Get()
				pitch := rng.size + tileGap
				containerH := math.Max(rng.size, float64(rng.total)*pitch-tileGap)
				children := make([]nsgocore.Node, 0, max(0, rng.end-rng.start))
				for rowIdx := rng.start; rowIdx < rng.end; rowIdx++ {
					start := rowIdx * rng.cols
					end := min(len(list), start+rng.cols)
					cells := make([]nsgocore.Node, 0, end-start)
					for _, raw := range list[start:end] {
						it := raw
						imgPath := ws.ItemImagePathCached(it)
						var thumb nsgocore.Node
						if imgPath != "" {
							thumb = nsgocore.View{
								PointerEvents: nsgocore.PointerEventsNone,
								Style:         nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pct(100)},
								Children: []nsgocore.Node{
									nsgocore.Image{
										Source:     nsgocore.Src(imgPath),
										ResizeMode: nsgocore.Cover,
										Style:      nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pct(100)},
									},
								},
							}
						} else {
							thumb = nsgocore.View{
								PointerEvents: nsgocore.PointerEventsNone,
								Style: ui.FillRest.Merge(nsgocore.Style{
									AlignItems:     nsgocore.AlignCenter,
									JustifyContent: nsgocore.JustifyCenter,
								}),
								StyleFunc: appui.Filled(colors.Inset),
								Children:  []nsgocore.Node{icons.Node(icons.File, 18, colors.Faint)},
							}
						}
						var downPos nsgocore.Point
						var dragging, downActive bool
						cells = append(cells, nsgocore.View{
							TestID: "resource-picker-item-" + it.ID,
							Label:  it.Name,
							Style: nsgocore.Style{
								Width:        nsgocore.Pt(nsgocore.Points(rng.size)),
								Height:       nsgocore.Pt(nsgocore.Points(rng.size)),
								CornerRadius: 7,
								Overflow:     nsgocore.Hidden,
								BorderWidth:  1,
								FlexShrink:   nsgocore.NoShrink,
								Cursor:       nsgocore.CursorGrab,
							},
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{
									BorderColor: colors.Border(),
									Hover:       &nsgocore.Style{BorderColor: colors.Accent()},
								}
							},
							OnMouseDown: func(ev nsgocore.MouseButtonEvent) {
								if ev.Button == nsgocore.MouseButtonLeft {
									downActive = true
									dragging = false
									downPos = ev.PagePosition
								}
							},
							OnMouseMove: func(ev nsgocore.MouseEvent) {
								if !downActive || dragging {
									return
								}
								if ev.PressedButton != nsgocore.MouseButtonLeft {
									downActive = false
									return
								}
								dx := float64(ev.PagePosition.X - downPos.X)
								dy := float64(ev.PagePosition.Y - downPos.Y)
								if dx*dx+dy*dy >= 16 {
									dragging = true
									downActive = false
									if !ws.StartSingleItemDrag(cx, it, func() { dragging = false }) {
										dragging = false
									}
								}
							},
							OnMouseUp: func(nsgocore.MouseButtonEvent) {
								clicked := downActive && !dragging
								downActive = false
								dragging = false
								if clicked {
									p.emitPick([]string{it.ID})
								}
							},
							Children: []nsgocore.Node{thumb},
						})
					}
					children = append(children, nsgocore.View{
						Style: nsgocore.Style{
							Position:  nsgocore.Absolute,
							Left:      nsgocore.Pt(0),
							Right:     nsgocore.Pt(0),
							Top:       nsgocore.Pt(nsgocore.Points(float64(rowIdx) * pitch)),
							Direction: nsgocore.Row,
							Gap:       tileGap,
						},
						Children: cells,
					})
				}
				return nsgocore.View{
					Style:    nsgocore.Style{Height: nsgocore.Pt(nsgocore.Points(containerH))},
					Children: children,
				}
			}),
		},
	}

	return nsgocore.View{
		Style: ui.FillRest.Merge(nsgocore.Style{
			Direction: nsgocore.Column,
			Overflow:  nsgocore.Hidden,
		}),
		Children: []nsgocore.Node{header, searchRow, folderStrip, grid},
	}
}

func renderFloatingResourcePickerOverlay(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	if host != nil && host.IsMobile() {
		return nil
	}
	return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
		colors := ui.ColorsOf(cx)
		p := ws.resourcePicker
		if p == nil {
			return nil
		}
		var resizeStartW, resizeStartH float64
		return nsgocore.Show{
			When: p.open.Get,
			Then: func(cx *nsgocore.Scope) nsgocore.Node {
				resizeHandle := nsgocore.View{
					TestID: "resource-picker-resize",
					Style: nsgocore.Style{
						Position:     nsgocore.Absolute,
						Right:        nsgocore.Pt(2),
						Bottom:       nsgocore.Pt(2),
						Width:        nsgocore.Pt(14),
						Height:       nsgocore.Pt(14),
						CornerRadius: 4,
						ZIndex:       10,
						Cursor:       nsgocore.CursorGrab,
					},
					OnPan: func(ev nsgocore.PanEvent) {
						switch ev.Phase {
						case nsgocore.GestureBegan:
							resizeStartW = p.width.GetUntracked()
							resizeStartH = p.height.GetUntracked()
						case nsgocore.GestureChanged, nsgocore.GestureEnded:
							p.width.Set(math.Max(264, math.Min(600, resizeStartW+float64(ev.Translation.X))))
							p.height.Set(math.Max(320, math.Min(780, resizeStartH+float64(ev.Translation.Y))))
						}
					},
				}
				return nsgocore.View{
					TestID: "floating-resource-picker",
					Style: nsgocore.Style{
						Position:     nsgocore.Absolute,
						ZIndex:       42,
						CornerRadius: 12,
						BorderWidth:  1,
						Overflow:     nsgocore.Hidden,
						Shadows: []nsgocore.BoxShadow{
							{Offset: nsgocore.Point{Y: 10}, Blur: 28, Color: ui.Black(0.32)},
							{Offset: nsgocore.Point{Y: 2}, Blur: 6, Color: ui.Black(0.16)},
						},
					},
					StyleFunc: func() nsgocore.Style {
						w := p.width.Get()
						h := p.height.Get()
						x := p.posX.Get()
						y := p.posY.Get()
						st := nsgocore.Style{
							Width:       nsgocore.Pt(nsgocore.Points(w)),
							Height:      nsgocore.Pt(nsgocore.Points(h)),
							Top:         nsgocore.Pt(nsgocore.Points(y)),
							Background:  colors.Surface(),
							BorderColor: colors.Border(),
						}
						if x < 0 {
							st.Right = nsgocore.Pt(18)
						} else {
							st.Left = nsgocore.Pt(nsgocore.Points(x))
						}
						return st
					},
					Children: []nsgocore.Node{
						renderResourcePickerBody(cx, host, ws, p, tr, false),
						resizeHandle,
					},
				}
			},
		}
	})
}

func ResourcePickerWindowView(host *Host, ws *Workspace) func(cx *nsgocore.Scope) nsgocore.Node {
	return func(cx *nsgocore.Scope) nsgocore.Node {
		bindHostTheme(cx, host)
		cx.Cleanup(func() {
			if ws != nil && ws.resourcePicker != nil {
				ws.resourcePicker.windowOpen.Set(false)
			}
		})
		return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
			colors := ui.ColorsOf(cx)
			if ws == nil || ws.resourcePicker == nil {
				return nsgocore.View{Style: ui.FillRest}
			}
			return nsgocore.View{
				TestID: "resource-picker-window",
				Style:  ui.FillRest,
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{Background: colors.Background()}
				},
				Children: []nsgocore.Node{
					renderResourcePickerBody(cx, host, ws, ws.resourcePicker, tr, true),
				},
			}
		})
	}
}
