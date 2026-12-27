package nsapp

import (
	"fmt"
	"math"
	"strings"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const canvasPickerPageSize = 60

type canvasPickerState struct {
	open                *nsgocore.Signal[bool]
	targetSubjectNodeID *nsgocore.Signal[string]
	query               *nsgocore.Signal[string]
	folderID            *nsgocore.Signal[string]
	items               *nsgocore.Signal[[]core.Item]
	total               *nsgocore.Signal[int]
	loading             *nsgocore.Signal[bool]
	scrollY             *nsgocore.Signal[float64]
	viewportH           *nsgocore.Signal[float64]
	loadedOnce          bool
	loadSeq             int
	searchTimer         *time.Timer
}

func newCanvasPickerState(cx *nsgocore.Scope) *canvasPickerState {
	p := &canvasPickerState{
		open:                nsgocore.NewSignal(cx, false),
		targetSubjectNodeID: nsgocore.NewSignal(cx, ""),
		query:               nsgocore.NewSignal(cx, ""),
		folderID:            nsgocore.NewSignal(cx, ""),
		items:               nsgocore.NewSignalFunc[[]core.Item](cx, nil, nil),
		total:               nsgocore.NewSignal(cx, 0),
		loading:             nsgocore.NewSignal(cx, false),
		scrollY:             nsgocore.NewSignal(cx, 0.0),
		viewportH:           nsgocore.NewSignal(cx, 300.0),
	}
	cx.Cleanup(func() {
		if p.searchTimer != nil {
			p.searchTimer.Stop()
			p.searchTimer = nil
		}
	})
	return p
}

func (p *canvasPickerState) toggle(ws *Workspace) {
	next := !p.open.Get()
	if !next {
		p.targetSubjectNodeID.Set("")
	}
	p.open.Set(next)
	if next && !p.loadedOnce {
		p.reload(ws, false)
	}
}

func (p *canvasPickerState) show(ws *Workspace) {
	p.targetSubjectNodeID.Set("")
	p.open.Set(true)
	if !p.loadedOnce {
		p.reload(ws, false)
	}
}

func (p *canvasPickerState) showForSubject(ws *Workspace, nodeID string) {
	p.targetSubjectNodeID.Set(nodeID)
	p.open.Set(true)
	if !p.loadedOnce {
		p.reload(ws, false)
	}
}

func (p *canvasPickerState) scheduleReload(ws *Workspace) {
	if ws != nil && ws.syncLoad {
		p.reload(ws, false)
		return
	}
	if p.searchTimer != nil {
		p.searchTimer.Stop()
	}
	p.searchTimer = time.AfterFunc(120*time.Millisecond, func() {
		ws.postUI(func() {
			if ws != nil && !ws.isDisposed() {
				p.reload(ws, false)
			}
		})
	})
}

func (p *canvasPickerState) reload(ws *Workspace, appendPage bool) {
	if ws == nil || ws.svc == nil || ws.remoteClient != nil {
		return
	}
	p.loadedOnce = true
	p.loadSeq++
	seq := p.loadSeq
	query := strings.TrimSpace(p.query.Get())
	folderID := p.folderID.Get()
	offset := 0
	var existing []core.Item
	if appendPage {
		existing = p.items.Get()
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
		page, err := ws.svc.QueryWorkspace(query, "desc", offset, canvasPickerPageSize, scope, false)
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

func renderCanvasAssetPicker(cx *nsgocore.Scope, host *Host, ws *Workspace, p *canvasPickerState, tr *i18n.Bundle, onQuickAttach func(string)) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if !p.open.Get() {
			return nil
		}
		header := nsgocore.View{
			Style: nsgocore.Style{
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifySpaceBetween,
				Padding:        nsgocore.Edges{Top: 10, Left: 12, Right: 8, Bottom: 8},
				FlexShrink:     nsgocore.NoShrink,
				Borders:        nsgocore.Edges{Bottom: 1},
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{BorderColors: nsgocore.EdgeColors{Bottom: colors.Border()}}
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
					Children: []nsgocore.Node{
						icons.Node(icons.ImagePlus, 14, colors.Accent),
						ui.Text(tr.T("canvas.pickerTitle"), 12.5, ui.Semibold, colors.Text),
						nsgocore.Text{
							ContentFunc: func() string {
								return fmt.Sprintf("%d", p.total.Get())
							},
							Style:     nsgocore.Style{FontSize: 11},
							StyleFunc: ui.Colored(colors.Faint),
						},
					},
				},
				appui.GhostIconButton("canvas-picker-close", icons.X, tr.T("common.close"), 24, func() {
					p.targetSubjectNodeID.Set("")
					p.open.Set(false)
				}),
			},
		}

		searchRow := nsgocore.View{
			Style: nsgocore.Style{
				Padding:    nsgocore.Edges{Top: 8, Left: 10, Right: 10, Bottom: 4},
				FlexShrink: nsgocore.NoShrink,
			},
			Children: []nsgocore.Node{
				appui.Input(appui.InputSpec{
					TestID:      "canvas-picker-search",
					Placeholder: tr.T("canvas.pickerSearchPlaceholder"),
					Value:       p.query.Get,
					OnChange: func(v string) {
						p.query.Set(v)
						p.scheduleReload(ws)
					},
					OnSubmit: func(string) {
						p.reload(ws, false)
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
				TestID: "canvas-picker-folder-all",
			})
			for _, f := range opts {
				opt := f
				selectOpts = append(selectOpts, ui.Option[string]{
					Value:  opt.ID,
					Label:  strings.TrimSpace(opt.Name),
					TestID: "canvas-picker-folder-" + opt.ID,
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
								TestID:            "canvas-picker-folder-select",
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
									p.reload(ws, false)
								},
							}),
						},
					},
					nsgocore.Show{
						When: func() bool { return p.folderID.Get() != "" },
						Then: func(*nsgocore.Scope) nsgocore.Node {
							return appui.GhostIconButton("canvas-picker-folder-clear", icons.X, tr.T("canvas.pickerClearSelection"), 24, func() {
								p.folderID.Set("")
								p.reload(ws, false)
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
		}
		const pickerCols = 3
		const pickerTileGap = 6.0
		const pickerTileSize = 84.0
		const pickerRowPitch = pickerTileSize + pickerTileGap
		const pickerOverscan = 2
		rowRange := nsgocore.NewMemo(cx, func() pickerRowRange {
			n := len(p.items.Get())
			totalRows := (n + pickerCols - 1) / pickerCols
			if totalRows == 0 {
				return pickerRowRange{}
			}
			sy := p.scrollY.Get()
			vh := max(pickerTileSize, p.viewportH.Get())
			start := max(0, int(math.Floor(sy/pickerRowPitch))-pickerOverscan)
			end := min(totalRows, int(math.Ceil((sy+vh)/pickerRowPitch))+pickerOverscan)
			return pickerRowRange{start: start, end: end, total: totalRows}
		})

		grid := nsgocore.Scroll{
			TestID: "canvas-picker-scroll",
			Style:  ui.FillRest.Merge(nsgocore.Style{Padding: nsgocore.Edges{Top: 2, Left: 10, Right: 10, Bottom: 10}}),
			OnScroll: func(ev nsgocore.ScrollEvent) {
				if ev.Stale {
					return
				}
				p.scrollY.Set(max(0.0, float64(ev.Offset.Y)))
				if ev.Size.Height > 0 {
					p.viewportH.Set(float64(ev.Size.Height))
				}
				if ev.ContentSize.Height > 0 && ev.Size.Height > 0 &&
					float64(ev.Offset.Y+ev.Size.Height) >= float64(ev.ContentSize.Height)-pickerRowPitch*2 {
					if !p.loading.GetUntracked() && len(p.items.GetUntracked()) < p.total.GetUntracked() {
						p.reload(ws, true)
					}
				}
			},
			Children: []nsgocore.Node{
				nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
					list := p.items.Get()
					if len(list) == 0 {
						if p.loading.Get() {
							return nsgocore.View{
								Style:    nsgocore.Style{Padding: nsgocore.All(20), AlignItems: nsgocore.AlignCenter},
								Children: []nsgocore.Node{ui.Text(tr.T("common.loading"), 11.5, ui.Regular, colors.Faint)},
							}
						}
						return nsgocore.View{
							Style:    nsgocore.Style{Padding: nsgocore.All(24), AlignItems: nsgocore.AlignCenter, Gap: 6},
							Children: []nsgocore.Node{
								icons.Node(icons.Image, 24, colors.Faint),
								ui.Text(tr.T("canvas.pickerEmpty"), 11.5, ui.Regular, colors.Faint),
							},
						}
					}

					rng := rowRange.Get()
					containerH := float64(rng.total)*pickerRowPitch - pickerTileGap
					if containerH < pickerTileSize {
						containerH = pickerTileSize
					}

					children := make([]nsgocore.Node, 0, max(0, rng.end-rng.start))
					for rowIdx := rng.start; rowIdx < rng.end; rowIdx++ {
						start := rowIdx * pickerCols
						end := min(len(list), start+pickerCols)
						cells := make([]nsgocore.Node, 0, end-start)
						for _, raw := range list[start:end] {
							it := raw
							imgPath := ws.ItemImagePathCached(it)

							var thumbNode nsgocore.Node
							if imgPath != "" {
								thumbNode = nsgocore.View{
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
								thumbNode = nsgocore.View{
									PointerEvents: nsgocore.PointerEventsNone,
									Style: ui.FillRest.Merge(nsgocore.Style{
										AlignItems:     nsgocore.AlignCenter,
										JustifyContent: nsgocore.JustifyCenter,
									}),
									StyleFunc: ui.Filled(colors.Inset),
									Children:  []nsgocore.Node{icons.Node(icons.File, 18, colors.Faint)},
								}
							}

							var downPos nsgocore.Point
							var dragging bool
							var downActive bool
							cells = append(cells, nsgocore.View{
								TestID: "canvas-picker-item-" + it.ID,
								Label:  it.Name,
								Style: nsgocore.Style{
									Width:        nsgocore.Pt(pickerTileSize),
									Height:       nsgocore.Pt(pickerTileSize),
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
										if !ws.StartSingleItemDrag(cx, it, func() {
											dragging = false
										}) {
											dragging = false
										}
									}
								},
								OnMouseUp: func(nsgocore.MouseButtonEvent) {
									clicked := downActive && !dragging
									downActive = false
									dragging = false
									if clicked && onQuickAttach != nil {
										onQuickAttach(it.ID)
									}
								},
								Children: []nsgocore.Node{thumbNode},
							})
						}
						children = append(children, nsgocore.View{
							Style: nsgocore.Style{
								Position:  nsgocore.Absolute,
								Left:      nsgocore.Pt(0),
								Right:     nsgocore.Pt(0),
								Top:       nsgocore.Pt(nsgocore.Points(float64(rowIdx) * pickerRowPitch)),
								Direction: nsgocore.Row,
								Gap:       pickerTileGap,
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
			TestID: "canvas-asset-picker",
			Style: nsgocore.Style{
				Position:     nsgocore.Absolute,
				Left:         nsgocore.Pt(70),
				Bottom:       nsgocore.Pt(74),
				Width:        nsgocore.Pt(292),
				Height:       nsgocore.Pt(380),
				ZIndex:       30,
				CornerRadius: 12,
				BorderWidth:  1,
				Overflow:     nsgocore.Hidden,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{
					Background:  colors.Surface(),
					BorderColor: colors.Border(),
				}
			},
			Children: []nsgocore.Node{header, searchRow, folderStrip, grid},
		}
	})
}
