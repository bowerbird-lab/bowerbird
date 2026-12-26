package nsapp

import (
	"fmt"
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
	open        *nsgocore.Signal[bool]
	query       *nsgocore.Signal[string]
	folderID    *nsgocore.Signal[string]
	items       *nsgocore.Signal[[]core.Item]
	total       *nsgocore.Signal[int]
	loading     *nsgocore.Signal[bool]
	loadedOnce  bool
	loadSeq     int
	searchTimer *time.Timer
}

func newCanvasPickerState(cx *nsgocore.Scope) *canvasPickerState {
	p := &canvasPickerState{
		open:     nsgocore.NewSignal(cx, false),
		query:    nsgocore.NewSignal(cx, ""),
		folderID: nsgocore.NewSignal(cx, ""),
		items:    nsgocore.NewSignalFunc[[]core.Item](cx, nil, nil),
		total:    nsgocore.NewSignal(cx, 0),
		loading:  nsgocore.NewSignal(cx, false),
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
	p.open.Set(next)
	if next && !p.loadedOnce {
		p.reload(ws, false)
	}
}

func (p *canvasPickerState) show(ws *Workspace) {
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

func renderCanvasAssetPicker(cx *nsgocore.Scope, host *Host, ws *Workspace, p *canvasPickerState, tr *i18n.Bundle) nsgocore.Node {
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
			opts := ws.FolderIndex().Options
			activeFolder := p.folderID.Get()
			chip := func(id, testID, label string) nsgocore.Node {
				isOn := activeFolder == id
				return nsgocore.View{
					TestID: testID,
					Role:   nsgocore.RoleButton,
					OnPress: func(nsgocore.PressEvent) {
						p.folderID.Set(id)
						p.reload(ws, false)
					},
					Style: nsgocore.Style{
						Height:         nsgocore.Pt(24),
						Padding:        nsgocore.Symmetric(0, 9),
						CornerRadius:   999,
						BorderWidth:    1,
						JustifyContent: nsgocore.JustifyCenter,
						FlexShrink:     nsgocore.NoShrink,
					},
					StyleFunc: func() nsgocore.Style {
						if isOn {
							return nsgocore.Style{
								Background:  colors.Accent().Faded(0.16),
								BorderColor: colors.Accent(),
							}
						}
						return nsgocore.Style{
							Background:  nsgocore.Transparent,
							BorderColor: colors.Border(),
							Hover:       &nsgocore.Style{Background: colors.Hover()},
						}
					},
					Children: []nsgocore.Node{
						nsgocore.Text{
							Content:  label,
							MaxLines: 1,
							Style:    nsgocore.Style{FontSize: 11, FontWeight: ui.Medium},
							StyleFunc: func() nsgocore.Style {
								if isOn {
									return nsgocore.Style{Color: colors.Accent()}
								}
								return nsgocore.Style{Color: colors.Muted()}
							},
						},
					},
				}
			}
			chips := make([]nsgocore.Node, 0, len(opts)+1)
			chips = append(chips, chip("", "canvas-picker-folder-all", tr.T("canvas.pickerAllFolders")))
			for _, f := range opts {
				opt := f
				chips = append(chips, chip(opt.ID, "canvas-picker-folder-"+opt.ID, strings.TrimSpace(opt.Name)))
			}
			return nsgocore.View{
				Style: nsgocore.Style{
					Direction:  nsgocore.Row,
					Wrap:       nsgocore.Wrap,
					Gap:        4,
					Padding:    nsgocore.Edges{Top: 4, Left: 10, Right: 10, Bottom: 8},
					FlexShrink: nsgocore.NoShrink,
				},
				Children: chips,
			}
		})

		grid := ui.ScrollView{
			TestID:       "canvas-picker-scroll",
			Style:        ui.FillRest,
			ContentStyle: nsgocore.Style{Padding: nsgocore.Edges{Top: 2, Left: 10, Right: 10, Bottom: 10}, Gap: 8},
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

					const cols = 3
					const tileGap = 6.0
					const tileSize = 84.0
					rows := make([]nsgocore.Node, 0, (len(list)+cols-1)/cols)
					for start := 0; start < len(list); start += cols {
						end := min(len(list), start+cols)
						cells := make([]nsgocore.Node, 0, end-start)
						for _, raw := range list[start:end] {
							it := raw
							imgPath := ws.ItemImagePathCached(it)

							var thumbNode nsgocore.Node
							if imgPath != "" {
								thumbNode = nsgocore.Image{
									Source:     nsgocore.Src(imgPath),
									ResizeMode: nsgocore.Cover,
									Style:      nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pct(100)},
								}
							} else {
								thumbNode = nsgocore.View{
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
									Width:        nsgocore.Pt(tileSize),
									Height:       nsgocore.Pt(tileSize),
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
										ws.StartSingleItemDrag(cx, it, func() {
											dragging = false
										})
									}
								},
								OnMouseUp: func(nsgocore.MouseButtonEvent) {
									downActive = false
									dragging = false
								},
								Children: []nsgocore.Node{thumbNode},
							})
						}
						rows = append(rows, nsgocore.View{
							Style:    nsgocore.Style{Direction: nsgocore.Row, Gap: tileGap},
							Children: cells,
						})
					}

					total := p.total.Get()
					if len(list) < total {
						remaining := total - len(list)
						rows = append(rows, nsgocore.View{
							Style: nsgocore.Style{Padding: nsgocore.Edges{Top: 4}},
							Children: []nsgocore.Node{
								appui.FullWidthButton(ui.ButtonOutline, "canvas-picker-load-more", tr.Tf("canvas.pickerLoadMore", map[string]any{"remaining": remaining}), nil, func() {
									p.reload(ws, true)
								}),
							},
						})
					}
					return nsgocore.View{Style: nsgocore.Style{Gap: tileGap}, Children: rows}
				}),
			},
		}

		hintBar := nsgocore.View{
			Style: nsgocore.Style{
				Padding:    nsgocore.Symmetric(7, 10),
				FlexShrink: nsgocore.NoShrink,
				Borders:    nsgocore.Edges{Top: 1},
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{BorderColors: nsgocore.EdgeColors{Top: colors.Border()}}
			},
			Children: []nsgocore.Node{
				nsgocore.Text{
					Content:   tr.T("canvas.pickerDragHint"),
					Style:     nsgocore.Style{FontSize: 10.5, TextAlign: nsgocore.TextAlignCenter},
					StyleFunc: ui.Colored(colors.Faint),
				},
			},
		}

		return nsgocore.View{
			TestID: "canvas-asset-picker",
			Style: nsgocore.Style{
				Position:     nsgocore.Absolute,
				Left:         nsgocore.Pt(12),
				Top:          nsgocore.Pt(12),
				Bottom:       nsgocore.Pt(76),
				Width:        nsgocore.Pt(288),
				CornerRadius: 12,
				BorderWidth:  1,
				Overflow:     nsgocore.Hidden,
				Shadows: []nsgocore.BoxShadow{
					{Offset: nsgocore.Point{Y: 6}, Blur: 22, Color: ui.Black(0.18)},
				},
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Border()}
			},
			Children: []nsgocore.Node{header, searchRow, folderStrip, grid, hintBar},
		}
	})
}
