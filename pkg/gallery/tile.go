package gallery

import (
	"fmt"
	"math"
	"strings"
	"time"

	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"
	"github.com/owocc/bowerbird/shared/uikit"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderVirtualSlot(
	cx *nsgocore.Scope,
	spec *Spec,
	slotFn func() visibleSlotItem,
	activePagesID *nsgocore.Signal[string],
	pagesExpanded *nsgocore.Signal[bool],
	togglePagesOverlay func(string),
	closePagesOverlay func(),
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	itemID := slotFn().id
	transitionsEnabled := spec.EnableTransitions == nil || spec.EnableTransitions()
	isPagesOverlayOpen := func() bool {
		return activePagesID != nil && activePagesID.Get() == itemID && (pagesExpanded == nil || pagesExpanded.Get())
	}
	togglePages := func() {
		if spec.VariantPagesAt != nil && togglePagesOverlay != nil {
			togglePagesOverlay(itemID)
			return
		}
		if spec.OnToggleVariants != nil {
			spec.OnToggleVariants(itemID)
		}
	}
	slotIndexMemo := nsgocore.NewMemo(cx, func() int {
		return slotFn().index
	})

	itemMemo := nsgocore.NewMemoFunc(cx, func() Item {
		if spec.DataRev != nil {
			_ = spec.DataRev()
		}
		idx := slotIndexMemo.Get()
		if spec.ItemAt == nil {
			return Item{ID: itemID}
		}
		return spec.ItemAt(idx, itemID)
	}, equalItemDisplay)

	imgPathMemo := nsgocore.NewMemo(cx, func() string {
		return itemMemo.Get().ImagePath
	})
	selMemo := nsgocore.NewMemo(cx, func() bool {
		if spec.IsSelected == nil {
			return false
		}
		return spec.IsSelected(itemID)
	})
	nameFn := func() string {
		return itemMemo.Get().Name
	}

	dropOver := nsgocore.NewSignal(cx, false)
	hovered := nsgocore.NewSignal(cx, false)
	var dragStarted bool

	tileContent := func(cx *nsgocore.Scope) nsgocore.Node {
		thumbBox := nsgocore.View{
			TestID: "gallery-thumb-" + itemID,
			Style: nsgocore.Style{
				CornerRadius: 8,
				Overflow:     nsgocore.Hidden,
			},
			StyleFunc: func() nsgocore.Style {
				s := slotFn()
				bg := colors.Surface()
				if imgPathMemo.Get() == "" {
					if hovered.Get() {
						bg = colors.Surface()
					} else {
						bg = nsgocore.Transparent
					}
				}
				return nsgocore.Style{
					Width:      nsgocore.Pt(nsgocore.Points(s.w)),
					Height:     nsgocore.Pt(nsgocore.Points(s.h)),
					Background: bg,
					Transition: nsgocore.Transition{
						Duration:   160 * time.Millisecond,
						Easing:     nsgocore.EaseOut,
						Properties: nsgocore.TransitionBackground,
					},
				}
			},
			OnMouseEnter: func(nsgocore.MouseEvent) { hovered.Set(true) },
			OnMouseLeave: func(nsgocore.MouseEvent) { hovered.Set(false) },
			Children: []nsgocore.Node{
				nsgocore.Show{
					When: func() bool { return imgPathMemo.Get() != "" },
					Then: func(*nsgocore.Scope) nsgocore.Node {
						return nsgocore.Image{
							SourceFunc: func() nsgocore.ImageSource { return nsgocore.Src(imgPathMemo.Get()) },
							ResizeMode: nsgocore.Cover,
							Style:      nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pct(100)},
						}
					},
					Else: func(cx *nsgocore.Scope) nsgocore.Node {
						it := itemMemo.Get()
						var styleOverride []appui.FileIconStyle
						if spec.ResolveFileIcon != nil {
							styleOverride = []appui.FileIconStyle{spec.ResolveFileIcon(it.Extension, it.MediaKind)}
						}
						return appui.MediaPlaceholderFunc(cx, it.MediaKind, strings.ToUpper(strings.TrimPrefix(it.Extension, ".")), func() nsgocore.Points {
							s := slotFn()
							return nsgocore.Points(max(36.0, math.Round(float64(min(s.w, s.h))*0.44)))
						}, 0, 0, styleOverride...)
					},
				},
				nsgocore.Show{
					When: func() bool {
						k := itemMemo.Get().MediaKind
						return k == "video" || k == "audio"
					},
					Then: func(cx *nsgocore.Scope) nsgocore.Node {
						k := itemMemo.Get().MediaKind
						return nsgocore.View{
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
							Children:  []nsgocore.Node{ui.Icon(appui.MediaKindIcon(k), 11, colors.Background)},
						}
					},
				},
				nsgocore.Show{
					When: func() bool { return itemMemo.Get().Rating > 0 },
					Then: func(cx *nsgocore.Scope) nsgocore.Node {
						return nsgocore.View{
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
								ui.Icon(icons.Star, 10, colors.Warn),
								nsgocore.Text{
									ContentFunc: func() string { return fmt.Sprintf("%d", itemMemo.Get().Rating) },
									Style:       nsgocore.Style{FontSize: 10, FontWeight: ui.Semibold},
									StyleFunc:   ui.Colored(colors.Background),
								},
							},
						}
					},
				},
				nsgocore.Show{
					When: func() bool { return itemMemo.Get().VariantCount > 0 },
					Then: func(cx *nsgocore.Scope) nsgocore.Node {
						return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
							it := itemMemo.Get()
							if it.VariantCount <= 0 {
								return nil
							}
							expanded := it.VariantExpanded || isPagesOverlayOpen()
							label := ""
							if spec.VariantToggleLabel != nil {
								label = spec.VariantToggleLabel(expanded)
							}
							topLeft := it.MediaKind != "video" && it.MediaKind != "audio"
							return appui.PagesTogglePill(cx, appui.PagesTogglePillSpec{
								ItemID:            itemID,
								Count:             it.VariantCount + 1,
								Label:             label,
								Overlay:           true,
								TopLeft:           topLeft,
								Expanded:          expanded,
								EnableTransitions: transitionsEnabled,
								OnToggle:          togglePages,
							})
						})
					},
				},
				appui.SelectionRingOverlay(cx, itemID, 8, selMemo.Get, dropOver.Get),
			},
		}

		return nsgocore.Group{
			thumbBox,
			nsgocore.Show{
				When: func() bool { return slotFn().showNames },
				Then: func(cx *nsgocore.Scope) nsgocore.Node {
					return appui.ItemNamePillFunc(cx, itemID, nameFn, 11, ui.Regular, nsgocore.Pct(100), selMemo.Get)
				},
			},
		}
	}

	listContent := func(cx *nsgocore.Scope) nsgocore.Node {
		thumbBox := nsgocore.View{
			TestID: "gallery-thumb-" + itemID,
			Style: nsgocore.Style{
				CornerRadius: 6,
				Overflow:     nsgocore.Hidden,
			},
			StyleFunc: func() nsgocore.Style {
				ts := nsgocore.Points(max(float64(slotFn().fullH)-10, 24))
				bg := colors.Surface()
				if imgPathMemo.Get() == "" {
					bg = nsgocore.Transparent
				}
				return nsgocore.Style{
					Width:      nsgocore.Pt(ts),
					Height:     nsgocore.Pt(ts),
					Background: bg,
				}
			},
			Children: []nsgocore.Node{
				nsgocore.Show{
					When: func() bool { return imgPathMemo.Get() != "" },
					Then: func(*nsgocore.Scope) nsgocore.Node {
						return nsgocore.Image{
							SourceFunc: func() nsgocore.ImageSource { return nsgocore.Src(imgPathMemo.Get()) },
							ResizeMode: nsgocore.Cover,
							Style:      nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pct(100)},
						}
					},
					Else: func(cx *nsgocore.Scope) nsgocore.Node {
						it := itemMemo.Get()
						var styleOverride []appui.FileIconStyle
						if spec.ResolveFileIcon != nil {
							styleOverride = []appui.FileIconStyle{spec.ResolveFileIcon(it.Extension, it.MediaKind)}
						}
						return appui.MediaPlaceholderFunc(cx, it.MediaKind, strings.ToUpper(strings.TrimPrefix(it.Extension, ".")), func() nsgocore.Points {
							ts := max(float64(slotFn().fullH)-10, 24)
							return nsgocore.Points(max(24.0, math.Round(ts*0.78)))
						}, 0, 0, styleOverride...)
					},
				},
				appui.SelectionRingOverlay(cx, itemID, 6, selMemo.Get, nil),
			},
		}

		return nsgocore.Group{
			thumbBox,
			nsgocore.View{
				Style: nsgocore.Style{
					FlexGrow:   1,
					MinWidth:   nsgocore.Pt(0),
					AlignItems: nsgocore.AlignStart,
				},
				Children: []nsgocore.Node{
					appui.ItemNamePillFunc(cx, itemID, nameFn, 12.5, ui.Medium, nsgocore.Pct(100), selMemo.Get),
				},
			},
			nsgocore.Show{
				When: func() bool {
					it := itemMemo.Get()
					return it.VariantCount > 0 || it.VariantOf != ""
				},
				Then: func(cx *nsgocore.Scope) nsgocore.Node {
					return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
						it := itemMemo.Get()
						if it.VariantCount > 0 {
							expanded := it.VariantExpanded || isPagesOverlayOpen()
							label := ""
							if spec.VariantToggleLabel != nil {
								label = spec.VariantToggleLabel(expanded)
							}
							return appui.PagesTogglePill(cx, appui.PagesTogglePillSpec{
								ItemID:            itemID,
								Count:             it.VariantCount + 1,
								Label:             label,
								Overlay:           false,
								Expanded:          expanded,
								EnableTransitions: transitionsEnabled,
								OnToggle:          togglePages,
							})
						}
						if it.VariantOf != "" {
							return nsgocore.View{
								Style: nsgocore.Style{
									Padding:      nsgocore.Symmetric(2, 6),
									CornerRadius: 4,
								},
								StyleFunc: ui.Filled(colors.Inset),
								Children:  []nsgocore.Node{ui.Icon(icons.Layers, 10, colors.Muted)},
							}
						}
						return nil
					})
				},
			},
			nsgocore.Show{
				When: func() bool { return itemMemo.Get().Rating > 0 },
				Then: func(cx *nsgocore.Scope) nsgocore.Node {
					return nsgocore.View{
						Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 2},
						Children: []nsgocore.Node{
							ui.Icon(icons.Star, 11, colors.Warn),
							nsgocore.Text{
								ContentFunc: func() string { return fmt.Sprintf("%d", itemMemo.Get().Rating) },
								Style:       nsgocore.Style{FontSize: 11, FontWeight: ui.Semibold},
								StyleFunc:   ui.Colored(colors.Warn),
							},
						},
					}
				},
			},
			nsgocore.Text{
				ContentFunc: func() string {
					it := itemMemo.Get()
					if it.Width > 0 && it.Height > 0 {
						return fmt.Sprintf("%d × %d", it.Width, it.Height)
					}
					return "-"
				},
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
				Children: []nsgocore.Node{
					nsgocore.Text{
						ContentFunc: func() string {
							ext := strings.ToUpper(strings.TrimPrefix(itemMemo.Get().Extension, "."))
							if ext == "" {
								return "-"
							}
							return ext
						},
						MaxLines:  1,
						Style:     nsgocore.Style{FontSize: 10, FontWeight: ui.Semibold},
						StyleFunc: ui.Colored(colors.Muted),
					},
				},
			},
			nsgocore.Text{
				ContentFunc: func() string { return uikit.FormatBytes(itemMemo.Get().Size) },
				MaxLines:    1,
				Style:       nsgocore.Style{Width: nsgocore.Pt(72), FontSize: 11, TextAlign: nsgocore.TextAlignEnd},
				StyleFunc:   ui.Colored(colors.Muted),
			},
		}
	}

	return nsgocore.View{
		TestID:    "gallery-item-" + itemID,
		LabelFunc: nameFn,
		StyleFunc: func() nsgocore.Style {
			s := slotFn()
			st := nsgocore.Style{
				Position: nsgocore.Absolute,
				Left:     nsgocore.Pt(nsgocore.Points(s.x)),
				Top:      nsgocore.Pt(nsgocore.Points(s.y)),
				Width:    nsgocore.Pt(nsgocore.Points(s.w)),
				Height:   nsgocore.Pt(nsgocore.Points(s.fullH)),
			}
			if s.listMode {
				st.Direction = nsgocore.Row
				st.AlignItems = nsgocore.AlignCenter
				st.Padding = nsgocore.Symmetric(4, 10)
				st.CornerRadius = 8
				st.Gap = 10
				if dropOver.Get() {
					st.Background = colors.Accent().Faded(0.16)
					st.BorderWidth = 1
					st.BorderColor = colors.Accent()
				} else {
					st.Hover = &nsgocore.Style{Background: colors.Hover()}
				}
			} else {
				st.AlignItems = nsgocore.AlignCenter
				st.Gap = 4
			}
			return st
		},
		OnPan: func(ev nsgocore.PanEvent) {
			if ev.Phase == nsgocore.GestureBegan {
				dragStarted = true
				if spec.OnDragStart != nil {
					spec.OnDragStart(itemID)
				}
			} else if ev.Phase == nsgocore.GestureEnded || ev.Phase == nsgocore.GestureCancelled {
				dragStarted = false
			}
		},
		OnPress: func(ev nsgocore.PressEvent) {
			if dragStarted {
				dragStarted = false
				return
			}
			if activePagesID != nil && activePagesID.Get() != "" && activePagesID.Get() != itemID && closePagesOverlay != nil {
				closePagesOverlay()
			}
			isRange := ev.Modifiers.Shift
			additive := ev.Modifiers.Control || ev.Modifiers.Platform
			if spec.SelectItem != nil {
				spec.SelectItem(itemID, additive, isRange)
			}
			if ev.Clicks >= 2 && spec.OnActivate != nil {
				spec.OnActivate(itemID)
			}
		},
		OnFileDragEnter: func() {
			if spec.CanDropOnItem == nil || spec.CanDropOnItem() {
				dropOver.Set(true)
			}
		},
		OnFileDragLeave: func() {
			dropOver.Set(false)
		},
		OnFileDrop: func(uris []string) {
			dropOver.Set(false)
			if spec.CanDropOnItem != nil && !spec.CanDropOnItem() {
				return
			}
			if spec.OnDropOnItem != nil {
				spec.OnDropOnItem(itemID, uris)
			}
		},
		OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
			if spec.IsSelected != nil && !spec.IsSelected(itemID) && spec.SelectItem != nil {
				spec.SelectItem(itemID, false, false)
			}
			if spec.OnItemContextMenu != nil {
				spec.OnItemContextMenu(itemMemo.Get(), ev.PagePosition)
			}
		},
		Children: []nsgocore.Node{
			nsgocore.Show{
				When: func() bool { return slotFn().listMode },
				Then: listContent,
				Else: tileContent,
			},
		},
	}
}

func equalItemDisplay(a, b Item) bool {
	return a.ID == b.ID &&
		a.Name == b.Name &&
		a.Width == b.Width &&
		a.Height == b.Height &&
		a.Size == b.Size &&
		a.Extension == b.Extension &&
		a.MediaKind == b.MediaKind &&
		a.ImagePath == b.ImagePath &&
		a.Rating == b.Rating &&
		a.VariantCount == b.VariantCount &&
		a.VariantOf == b.VariantOf &&
		a.VariantExpanded == b.VariantExpanded
}
