package gallery

import (
	"fmt"
	"math"
	"strings"
	"time"

	"bowerbird/pkg/thumb"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func dropOverTransform(dropOver, motionOn bool, compressedScale float32) nsgocore.Transform {
	if dropOver && motionOn {
		return nsgocore.Transform{Scale: compressedScale}
	}
	return nsgocore.Transform{Scale: 1}
}

func dropOverTransition(motionOn bool) nsgocore.Transition {
	if motionOn {
		return nsgocore.Transition{
			Duration:   200 * time.Millisecond,
			Easing:     nsgocore.EaseOut,
			Properties: nsgocore.TransitionBackground | nsgocore.TransitionTransform | nsgocore.TransitionOpacity,
		}
	}
	return nsgocore.Transition{
		Duration:   160 * time.Millisecond,
		Easing:     nsgocore.EaseOut,
		Properties: nsgocore.TransitionBackground,
	}
}

func collagePreviewItems(pages []Item) []Item {
	if len(pages) <= 3 {
		return pages
	}
	return pages[:3]
}

func collageCardTransform(slotIdx, total int, hovered, dropOver, motionOn bool) nsgocore.Transform {
	if total <= 1 {
		return dropOverTransform(dropOver, motionOn, 0.78)
	}
	if total == 2 {
		if slotIdx == 0 {
			if dropOver && motionOn {
				return nsgocore.Transform{Rotate: -1, TranslateX: -3, TranslateY: 2, Scale: 0.86}
			}
			if hovered && motionOn {
				return nsgocore.Transform{Rotate: -4, TranslateX: -10, TranslateY: 5, Scale: 0.98}
			}
			return nsgocore.Transform{Rotate: -2, TranslateX: -6, TranslateY: 3, Scale: 0.94}
		}
		if dropOver && motionOn {
			return nsgocore.Transform{Rotate: 3, TranslateX: 5, TranslateY: -2, Scale: 0.82}
		}
		if hovered && motionOn {
			return nsgocore.Transform{Rotate: 9, TranslateX: 16, TranslateY: -7, Scale: 0.92}
		}
		return nsgocore.Transform{Rotate: 5, TranslateX: 10, TranslateY: -4, Scale: 0.89}
	}
	switch slotIdx {
	case 0:
		if dropOver && motionOn {
			return nsgocore.Transform{Rotate: 0, TranslateY: 4, Scale: 0.84}
		}
		if hovered && motionOn {
			return nsgocore.Transform{Rotate: 0, TranslateY: 8, Scale: 0.98}
		}
		return nsgocore.Transform{Rotate: 0, TranslateY: 6, Scale: 0.94}
	case 1:
		if dropOver && motionOn {
			return nsgocore.Transform{Rotate: -4, TranslateX: -8, TranslateY: -2, Scale: 0.78}
		}
		if hovered && motionOn {
			return nsgocore.Transform{Rotate: -11, TranslateX: -20, TranslateY: -4, Scale: 0.90}
		}
		return nsgocore.Transform{Rotate: -7, TranslateX: -13, TranslateY: -2, Scale: 0.87}
	default:
		if dropOver && motionOn {
			return nsgocore.Transform{Rotate: 4, TranslateX: 8, TranslateY: -4, Scale: 0.76}
		}
		if hovered && motionOn {
			return nsgocore.Transform{Rotate: 12, TranslateX: 20, TranslateY: -9, Scale: 0.86}
		}
		return nsgocore.Transform{Rotate: 7, TranslateX: 13, TranslateY: -6, Scale: 0.84}
	}
}

type thumbImageHooks struct {
	throttledFn          func() bool
	placeholderEnabledFn func() bool
	isLoaded             func(path string) bool
	markLoaded           func(path string)
}

func (h thumbImageHooks) placeholderBg(domColor string, bg, fallback nsgocore.Color) nsgocore.Color {
	if h.placeholderEnabledFn != nil && !h.placeholderEnabledFn() {
		return fallback
	}
	return placeholderBgColor(domColor, bg, fallback)
}

func (h thumbImageHooks) canRenderImage(path string) bool {
	if path == "" {
		return false
	}
	if h.throttledFn != nil && h.throttledFn() {
		return h.isLoaded != nil && h.isLoaded(path)
	}
	return true
}

func (h thumbImageHooks) recordLoaded(path string) {
	if path != "" && h.markLoaded != nil {
		h.markLoaded(path)
	}
}

func placeholderBgColor(domColor string, bg, fallback nsgocore.Color) nsgocore.Color {
	if domColor != "" {
		if c, ok := parseDominantColor(domColor); ok {
			return blendColor(c, bg, dominantPlaceholderAlpha)
		}
	}
	return fallback
}

func renderVirtualSlot(
	cx *nsgocore.Scope,
	spec *Spec,
	slotFn func() visibleSlotItem,
	imgHooks thumbImageHooks,
	activePagesID *nsgocore.Signal[string],
	pagesExpanded *nsgocore.Signal[bool],
	togglePagesOverlay func(string),
	closePagesOverlay func(),
	focusGallery func(),
	onDragHover func(slotY, localY float64),
	onDragLeave func(),
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	itemID := slotFn().id
	transitionsEnabled := animationsEnabled(cx, spec)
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
	domColorMemo := nsgocore.NewMemo(cx, func() string {
		return itemMemo.Get().DominantColor
	})
	displayPathMemo := nsgocore.NewMemo(cx, func() string {
		p := imgPathMemo.Get()
		if !imgHooks.canRenderImage(p) {
			return ""
		}
		return p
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
	canDrop := func(draggedIDs []string) bool {
		if spec.CanDropOnItem != nil && !spec.CanDropOnItem() {
			return false
		}
		if spec.CanDropTarget != nil && !spec.CanDropTarget(itemID, draggedIDs) {
			return false
		}
		return true
	}
	dropMotionOn := func() bool {
		if spec.EnableTransitions != nil && !spec.EnableTransitions() {
			return false
		}
		return !appui.ResolveReducedMotion(cx, spec.MotionMode, nil)
	}

	isCollageActive := func() bool {
		if spec.VariantStyle == nil || spec.VariantStyle() != VariantStyleCollage {
			return false
		}
		return itemMemo.Get().VariantCount > 0 && spec.VariantPagesAt != nil
	}
	collagePagesMemo := nsgocore.NewMemoFunc(cx, func() []Item {
		if !isCollageActive() {
			return nil
		}
		_ = itemMemo.Get()
		return collagePreviewItems(spec.VariantPagesAt(itemID))
	}, func(a, b []Item) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if !equalItemDisplay(a[i], b[i]) {
				return false
			}
		}
		return true
	})

	tileContent := func(cx *nsgocore.Scope) nsgocore.Node {
		singleThumb := nsgocore.View{
			Style: nsgocore.Style{
				Width:        nsgocore.Pct(100),
				Height:       nsgocore.Pct(100),
				CornerRadius: 8,
				Overflow:     nsgocore.Hidden,
			},
			StyleFunc: func() nsgocore.Style {
				motionOn := dropMotionOn()
				activeDrop := dropOver.Get()
				st := nsgocore.Style{
					Transform:  dropOverTransform(activeDrop, motionOn, 0.72),
					Transition: dropOverTransition(motionOn),
				}
				if activeDrop && motionOn {
					st.Shadows = []nsgocore.BoxShadow{
						{Offset: nsgocore.Point{Y: 4}, Blur: 12, Color: nsgocore.RGB(0x000000).Faded(0.22)},
					}
				}
				return st
			},
			Children: []nsgocore.Node{
				nsgocore.Show{
					When: func() bool { return displayPathMemo.Get() != "" },
					Then: func(*nsgocore.Scope) nsgocore.Node {
						return nsgocore.Image{
							SourceFunc: func() nsgocore.ImageSource { return nsgocore.Src(displayPathMemo.Get()) },
							ResizeMode: nsgocore.Cover,
							Style:      nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pct(100)},
							StyleFunc: func() nsgocore.Style {
								if spec.PrivacyMode != nil && spec.PrivacyMode() {
									return thumb.PrivacyImageStyle()
								}
								return nsgocore.Style{}
							},
							OnLoad: func(nsgocore.Size) {
								imgHooks.recordLoaded(displayPathMemo.Get())
							},
						}
					},
					Else: func(cx *nsgocore.Scope) nsgocore.Node {
						return nsgocore.Show{
							When: func() bool { return imgPathMemo.Get() == "" },
							Then: func(cx *nsgocore.Scope) nsgocore.Node {
								return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
									it := itemMemo.Get()
									var override []thumb.FileIconStyle
									if spec.ResolveFileIcon != nil {
										override = []thumb.FileIconStyle{spec.ResolveFileIcon(it.Extension, it.MediaKind)}
									}
									return thumb.PlaceholderFunc(cx, it.MediaKind, thumb.NormalizeExt(it.Extension), func() nsgocore.Points {
										s := slotFn()
										return nsgocore.Points(max(36.0, math.Round(float64(min(s.w, s.h))*0.44)))
									}, 0, 0, override...)
								})
							},
						}
					},
				},
			},
		}

		dropHalo := nsgocore.View{
			TestID:        "gallery-drop-halo-" + itemID,
			PointerEvents: nsgocore.PointerEventsNone,
			Style: nsgocore.Style{
				Position:     nsgocore.Absolute,
				Top:          nsgocore.Pt(0),
				Left:         nsgocore.Pt(0),
				Right:        nsgocore.Pt(0),
				Bottom:       nsgocore.Pt(0),
				CornerRadius: 12,
				BorderCurve:  nsgocore.BorderCurveContinuous,
				BorderWidth:  1,
			},
			StyleFunc: func() nsgocore.Style {
				motionOn := dropMotionOn()
				activeDrop := dropOver.Get()
				bg := colors.Surface()
				if cx.Dark() {
					bg = ui.White(0.10)
				}
				if activeDrop && motionOn {
					return nsgocore.Style{
						Opacity:     nsgocore.Alpha(1),
						Background:  bg,
						BorderColor: colors.Accent().Faded(0.55),
						Transform:   nsgocore.Transform{Scale: 1.04},
						Transition:  dropOverTransition(true),
					}
				}
				return nsgocore.Style{
					Opacity:     nsgocore.Alpha(0),
					Background:  nsgocore.Transparent,
					BorderColor: nsgocore.Transparent,
					Transform:   nsgocore.Transform{Scale: 0.96},
					Transition:  dropOverTransition(motionOn),
				}
			},
		}

		collageView := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
			pages := collagePagesMemo.Get()
			if len(pages) < 2 {
				return nil
			}
			total := len(pages)
			outlines := make([]nsgocore.Node, 0, total)
			cards := make([]nsgocore.Node, 0, total)
			for i := total - 1; i >= 0; i-- {
				idx := i
				pg := pages[idx]
				pgPath := pg.ImagePath
				pgExt := pg.Extension
				pgKind := pg.MediaKind
				outlines = append(outlines, nsgocore.View{
					TestID:        fmt.Sprintf("gallery-collage-outline-%s-%d", itemID, idx),
					PointerEvents: nsgocore.PointerEventsNone,
					Style: nsgocore.Style{
						Position:    nsgocore.Absolute,
						BorderCurve: nsgocore.BorderCurveContinuous,
					},
					StyleFunc: func() nsgocore.Style {
						s := slotFn()
						cw := nsgocore.Points(max(44.0, s.w*0.68))
						ch := nsgocore.Points(max(44.0, s.h*0.70))
						selected := selMemo.Get()
						dropping := dropOver.Get()
						pad := nsgocore.Points(3)
						if dropping {
							pad = 4
						}
						ow := cw + pad*2
						oh := ch + pad*2
						left := (nsgocore.Points(s.w) - ow) / 2
						top := (nsgocore.Points(s.h) - oh) / 2
						opacity := nsgocore.Alpha(0)
						if selected || dropping {
							opacity = nsgocore.Alpha(1)
						}
						motionOn := dropMotionOn()
						st := nsgocore.Style{
							Left:         nsgocore.Pt(left),
							Top:          nsgocore.Pt(top),
							Width:        nsgocore.Pt(ow),
							Height:       nsgocore.Pt(oh),
							CornerRadius: 7 + pad,
							Background:   colors.Accent(),
							Opacity:      opacity,
							Transform:    collageCardTransform(idx, total, hovered.Get(), dropping, motionOn),
							Transition:   dropOverTransition(motionOn),
						}
						if dropping {
							st.Shadows = []nsgocore.BoxShadow{
								{Blur: 10, Spread: 1, Color: colors.Accent().Faded(0.32)},
							}
						}
						return st
					},
				})
				cards = append(cards, nsgocore.View{
					TestID: fmt.Sprintf("gallery-collage-card-%s-%d", itemID, idx),
					Style: nsgocore.Style{
						Position:     nsgocore.Absolute,
						CornerRadius: 7,
						BorderCurve:  nsgocore.BorderCurveContinuous,
						BorderWidth:  2,
						Overflow:     nsgocore.Hidden,
					},
					StyleFunc: func() nsgocore.Style {
						s := slotFn()
						cw := nsgocore.Points(max(44.0, s.w*0.68))
						ch := nsgocore.Points(max(44.0, s.h*0.70))
						left := (nsgocore.Points(s.w) - cw) / 2
						top := (nsgocore.Points(s.h) - ch) / 2
						borderCol := nsgocore.RGB(0xFFFFFF).Faded(0.95)
						if cx.Dark() {
							borderCol = nsgocore.RGB(0x2A2A2F)
						}
						shadowCol := nsgocore.RGB(0x000000).Faded(0.18)
						if selMemo.Get() || dropOver.Get() {
							shadowCol = nsgocore.RGB(0x000000).Faded(0.10)
						}
						motionOn := dropMotionOn()
						return nsgocore.Style{
							Left:        nsgocore.Pt(left),
							Top:         nsgocore.Pt(top),
							Width:       nsgocore.Pt(cw),
							Height:      nsgocore.Pt(ch),
							BorderColor: borderCol,
							Background:  colors.Surface(),
							Transform:   collageCardTransform(idx, total, hovered.Get(), dropOver.Get(), motionOn),
							Transition:  dropOverTransition(motionOn),
							Shadows: []nsgocore.BoxShadow{
								{Offset: nsgocore.Point{Y: 2}, Blur: 7, Color: shadowCol},
							},
						}
					},
	Children: []nsgocore.Node{
						nsgocore.Show{
							When: func() bool { return imgHooks.canRenderImage(pgPath) },
							Then: func(*nsgocore.Scope) nsgocore.Node {
								return nsgocore.Image{
									Source:     nsgocore.Src(pgPath),
									ResizeMode: nsgocore.Cover,
									Style:      nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pct(100)},
									StyleFunc: func() nsgocore.Style {
										if spec.PrivacyMode != nil && spec.PrivacyMode() {
											return thumb.PrivacyImageStyle()
										}
										return nsgocore.Style{}
									},
									OnLoad: func(nsgocore.Size) {
										imgHooks.recordLoaded(pgPath)
									},
								}
							},
							Else: func(cx *nsgocore.Scope) nsgocore.Node {
								return nsgocore.Show{
									When: func() bool { return pgPath == "" },
									Then: func(cx *nsgocore.Scope) nsgocore.Node {
										var override []thumb.FileIconStyle
										if spec.ResolveFileIcon != nil {
											override = []thumb.FileIconStyle{spec.ResolveFileIcon(pgExt, pgKind)}
										}
										return thumb.PlaceholderFunc(cx, pgKind, thumb.NormalizeExt(pgExt), func() nsgocore.Points {
											s := slotFn()
											return nsgocore.Points(max(24.0, math.Round(float64(min(s.w, s.h))*0.28)))
										}, 0, 0, override...)
									},
								}
							},
						},
					},
				})
			}

			layers := make([]nsgocore.Node, 0, len(outlines)+len(cards))
			layers = append(layers, outlines...)
			layers = append(layers, cards...)

			return nsgocore.View{
				TestID: "gallery-collage-" + itemID,
				Style: nsgocore.Style{
					Width:       nsgocore.Pct(100),
					Height:      nsgocore.Pct(100),
					Background:  nsgocore.Transparent,
					BorderColor: nsgocore.Transparent,
				},
				StyleFunc: func() nsgocore.Style {
					motionOn := dropMotionOn()
					trf := nsgocore.Transform{Scale: 1}
					if dropOver.Get() && motionOn {
						trf = nsgocore.Transform{Scale: 1.04}
					}
					return nsgocore.Style{
						Background:  nsgocore.Transparent,
						BorderColor: nsgocore.Transparent,
						Transform:   trf,
						Transition:  dropOverTransition(motionOn),
					}
				},
				Children: layers,
			}
		})

		thumbBox := nsgocore.View{
			TestID: "gallery-thumb-" + itemID,
			Style: nsgocore.Style{
				CornerRadius: 8,
			},
			StyleFunc: func() nsgocore.Style {
				s := slotFn()
				bg := imgHooks.placeholderBg(domColorMemo.Get(), colors.Background(), colors.Surface())
				if isCollageActive() || imgPathMemo.Get() == "" && !hovered.Get() {
					bg = nsgocore.Transparent
				}
				return nsgocore.Style{
					Width:      nsgocore.Pt(nsgocore.Points(s.w)),
					Height:     nsgocore.Pt(nsgocore.Points(s.h)),
					Background: bg,
					Transition: dropOverTransition(dropMotionOn()),
				}
			},
			OnMouseEnter: func(nsgocore.MouseEvent) { hovered.Set(true) },
			OnMouseLeave: func(nsgocore.MouseEvent) { hovered.Set(false) },
			Children: []nsgocore.Node{
				nsgocore.Show{
					When: func() bool { return itemMemo.Get().IsLinked },
					Then: func(cx *nsgocore.Scope) nsgocore.Node {
						return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
							it := itemMemo.Get()
							if !it.IsLinked {
								return nil
							}
							iconFn := icons.ExternalLink
							bg := nsgocore.RGBA(0x000000, 0.58)
							if it.LinkBroken {
								iconFn = icons.Unlink
								bg = nsgocore.RGBA(0xDC2626, 0.85)
							}
							return nsgocore.View{
								TestID:        "gallery-item-link-badge-" + itemID,
								PointerEvents: nsgocore.PointerEventsNone,
								Style: nsgocore.Style{
									Position:       nsgocore.Absolute,
									Bottom:         nsgocore.Pt(6),
									Left:           nsgocore.Pt(6),
									Direction:      nsgocore.Row,
									AlignItems:     nsgocore.AlignCenter,
									JustifyContent: nsgocore.JustifyCenter,
									Height:         nsgocore.Pt(20),
									MinWidth:       nsgocore.Pt(20),
									Padding:        nsgocore.Symmetric(0, 5),
									CornerRadius:   10,
									Background:     bg,
									Gap:            3,
								},
								Children: []nsgocore.Node{
									icons.Node(iconFn, 11, func() nsgocore.Color { return nsgocore.RGB(0xFFFFFF) }),
								},
							}
						})
					},
				},
				nsgocore.Show{
					When: func() bool { return !isCollageActive() },
					Then: func(cx *nsgocore.Scope) nsgocore.Node { return dropHalo },
				},
				nsgocore.Show{
					When: func() bool { return isCollageActive() && len(collagePagesMemo.Get()) >= 2 },
					Then: func(cx *nsgocore.Scope) nsgocore.Node { return collageView },
					Else: func(cx *nsgocore.Scope) nsgocore.Node { return singleThumb },
				},
				nsgocore.Show{
					When: func() bool {
						if !hovered.Get() {
							return false
						}
						it := itemMemo.Get()
						return it.VariantCount <= 0 && (it.MediaKind == "video" || it.MediaKind == "audio" || strings.TrimSpace(it.Extension) != "")
					},
					Then: func(cx *nsgocore.Scope) nsgocore.Node {
						it := itemMemo.Get()
						k := it.MediaKind
						ext := strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(it.Extension), "."))
						badgeChildren := make([]nsgocore.Node, 0, 2)
						if k == "video" || k == "audio" {
							badgeChildren = append(badgeChildren, icons.Node(thumb.MediaKindIcon(k), 10, func() nsgocore.Color { return nsgocore.RGB(0xFFFFFF) }))
						}
						if ext != "" {
							badgeChildren = append(badgeChildren, nsgocore.Text{
								Content: ext,
								Style:   nsgocore.Style{FontSize: 9.5, FontWeight: ui.Semibold, Color: nsgocore.RGB(0xFFFFFF)},
							})
						}
						return nsgocore.View{
							TestID: "gallery-hover-badge-" + itemID,
							Style: nsgocore.Style{
								Position:     nsgocore.Absolute,
								Top:          nsgocore.Pt(6),
								Left:         nsgocore.Pt(6),
								Padding:      nsgocore.Symmetric(2, 6),
								CornerRadius: 5,
								Direction:    nsgocore.Row,
								AlignItems:   nsgocore.AlignCenter,
								Gap:          3,
								Background:   nsgocore.RGBA(0, 0.56),
							},
							Children: badgeChildren,
						}
					},
				},
				nsgocore.Show{
					When: func() bool { return spec.MultiSelect != nil && spec.MultiSelect() },
					Then: func(cx *nsgocore.Scope) nsgocore.Node {
						return nsgocore.View{
							TestID:        "gallery-check-" + itemID,
							PointerEvents: nsgocore.PointerEventsNone,
							Style: nsgocore.Style{
								Position:       nsgocore.Absolute,
								Top:            nsgocore.Pt(8),
								Right:          nsgocore.Pt(8),
								Width:          nsgocore.Pt(24),
								Height:         nsgocore.Pt(24),
								CornerRadius:   999,
								AlignItems:     nsgocore.AlignCenter,
								JustifyContent: nsgocore.JustifyCenter,
							},
							StyleFunc: func() nsgocore.Style {
								if selMemo.Get() {
									return nsgocore.Style{
										Background:  colors.Accent(),
										BorderWidth: 2,
										BorderColor: nsgocore.RGB(0xFFFFFF),
										Shadows:     []nsgocore.BoxShadow{{Offset: nsgocore.Point{Y: 2}, Blur: 6, Color: nsgocore.RGBA(0, 0.22)}},
									}
								}
								return nsgocore.Style{
									Background:  nsgocore.RGBA(0, 0.22),
									BorderWidth: 1.5,
									BorderColor: nsgocore.RGBA(0xFFFFFF, 0.85),
								}
							},
							Children: []nsgocore.Node{
								nsgocore.Show{
									When: selMemo.Get,
									Then: func(*nsgocore.Scope) nsgocore.Node {
										return icons.Node(icons.Check, 13, func() nsgocore.Color { return nsgocore.RGB(0xFFFFFF) })
									},
								},
							},
						}
					},
				},
				nsgocore.Show{
					When: func() bool { return itemMemo.Get().Rating > 0 && (spec.MultiSelect == nil || !spec.MultiSelect()) },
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
								icons.Node(icons.Star, 10, colors.Warn),
								nsgocore.Text{
									ContentFunc: func() string { return fmt.Sprintf("%d", itemMemo.Get().Rating) },
									Style:       nsgocore.Style{FontSize: 10, FontWeight: ui.Semibold},
									StyleFunc:   appui.Colored(colors.Background),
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
				nsgocore.Show{
					When: func() bool { return itemMemo.Get().IsLinked },
					Then: func(cx *nsgocore.Scope) nsgocore.Node {
						return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
							it := itemMemo.Get()
							if !it.IsLinked {
								return nil
							}
							iconFn := icons.ExternalLink
							bg := nsgocore.RGBA(0x000000, 0.58)
							if it.LinkBroken {
								iconFn = icons.Unlink
								bg = nsgocore.RGBA(0xDC2626, 0.85)
							}
							return nsgocore.View{
								TestID:        "gallery-item-link-badge-" + itemID,
								PointerEvents: nsgocore.PointerEventsNone,
								Style: nsgocore.Style{
									Position:       nsgocore.Absolute,
									Bottom:         nsgocore.Pt(6),
									Left:           nsgocore.Pt(6),
									Direction:      nsgocore.Row,
									AlignItems:     nsgocore.AlignCenter,
									JustifyContent: nsgocore.JustifyCenter,
									Height:         nsgocore.Pt(20),
									MinWidth:       nsgocore.Pt(20),
									Padding:        nsgocore.Symmetric(0, 5),
									CornerRadius:   10,
									Background:     bg,
									Gap:            3,
								},
								Children: []nsgocore.Node{
									icons.Node(iconFn, 11, func() nsgocore.Color { return nsgocore.RGB(0xFFFFFF) }),
								},
							}
						})
					},
				},
				nsgocore.Show{
					When: func() bool { return !isCollageActive() },
					Then: func(cx *nsgocore.Scope) nsgocore.Node {
						return appui.SelectionRingOverlay(cx, itemID, 8, selMemo.Get, dropOver.Get)
					},
				},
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
				bg := imgHooks.placeholderBg(domColorMemo.Get(), colors.Background(), colors.Surface())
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
					When: func() bool { return displayPathMemo.Get() != "" },
					Then: func(*nsgocore.Scope) nsgocore.Node {
						return nsgocore.Image{
							SourceFunc: func() nsgocore.ImageSource { return nsgocore.Src(displayPathMemo.Get()) },
							ResizeMode: nsgocore.Cover,
							Style:      nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pct(100)},
							StyleFunc: func() nsgocore.Style {
								if spec.PrivacyMode != nil && spec.PrivacyMode() {
									return thumb.PrivacyImageStyle()
								}
								return nsgocore.Style{}
							},
							OnLoad: func(nsgocore.Size) {
								imgHooks.recordLoaded(displayPathMemo.Get())
							},
						}
					},
					Else: func(cx *nsgocore.Scope) nsgocore.Node {
						return nsgocore.Show{
							When: func() bool { return imgPathMemo.Get() == "" },
							Then: func(cx *nsgocore.Scope) nsgocore.Node {
								return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
									it := itemMemo.Get()
									var override []thumb.FileIconStyle
									if spec.ResolveFileIcon != nil {
										override = []thumb.FileIconStyle{spec.ResolveFileIcon(it.Extension, it.MediaKind)}
									}
									return thumb.PlaceholderFunc(cx, it.MediaKind, thumb.NormalizeExt(it.Extension), func() nsgocore.Points {
										ts := max(float64(slotFn().fullH)-10, 24)
										return nsgocore.Points(max(24.0, math.Round(ts*0.78)))
									}, 0, 0, override...)
								})
							},
						}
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
								StyleFunc: appui.Filled(colors.Inset),
								Children:  []nsgocore.Node{icons.Node(icons.Layers, 10, colors.Muted)},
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
							icons.Node(icons.Star, 11, colors.Warn),
							nsgocore.Text{
								ContentFunc: func() string { return fmt.Sprintf("%d", itemMemo.Get().Rating) },
								Style:       nsgocore.Style{FontSize: 11, FontWeight: ui.Semibold},
								StyleFunc:   appui.Colored(colors.Warn),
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
				StyleFunc: appui.Colored(colors.Muted),
			},
			nsgocore.View{
				Style: nsgocore.Style{
					Width:          nsgocore.Pt(48),
					Height:         nsgocore.Pt(20),
					CornerRadius:   4,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
				},
				StyleFunc: appui.Filled(colors.Inset),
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
						StyleFunc: appui.Colored(colors.Muted),
					},
				},
			},
			nsgocore.Text{
				ContentFunc: func() string { return appui.FormatBytes(itemMemo.Get().Size) },
				MaxLines:    1,
				Style:       nsgocore.Style{Width: nsgocore.Pt(72), FontSize: 11, TextAlign: nsgocore.TextAlignEnd},
				StyleFunc:   appui.Colored(colors.Muted),
			},
		}
	}

	return nsgocore.View{
		TestID:    "gallery-item-" + itemID,
		LabelFunc: nameFn,
		NoFocus:   true,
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
				motionOn := dropMotionOn()
				if dropOver.Get() {
					st.Background = colors.Accent().Faded(0.16)
					st.BorderWidth = 1
					st.BorderColor = colors.Accent()
					if motionOn {
						st.Transform = dropOverTransform(true, true, 0.985)
						st.Transition = dropOverTransition(true)
					}
				} else {
					st.Transform = dropOverTransform(false, motionOn, 0.985)
					if motionOn {
						st.Transition = dropOverTransition(true)
					}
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
				if spec.OnDragStart != nil {
					dragStarted = spec.OnDragStart(itemID, func() {
						dragStarted = false
						if onDragLeave != nil {
							onDragLeave()
						}
					})
				}
			} else if ev.Phase == nsgocore.GestureEnded || ev.Phase == nsgocore.GestureCancelled {
				dragStarted = false
			}
		},
		OnLongPress: func(nsgocore.PressEvent) {
			if spec.OnLongPress != nil {
				spec.OnLongPress(itemID)
			}
		},
		OnPress: func(ev nsgocore.PressEvent) {
			if dragStarted {
				dragStarted = false
				return
			}
			if focusGallery != nil {
				focusGallery()
			}
			if activePagesID != nil && activePagesID.Get() != "" && activePagesID.Get() != itemID && closePagesOverlay != nil {
				closePagesOverlay()
			}
			inMulti := spec.MultiSelect != nil && spec.MultiSelect()
			isRange := ev.Modifiers.Shift
			additive := ev.Modifiers.Control || ev.Modifiers.Platform || inMulti
			if spec.SelectItem != nil {
				spec.SelectItem(itemID, additive, isRange)
			}
			if !inMulti && spec.OnActivate != nil && (ev.Clicks >= 2 || (spec.SingleClickActivate && !additive && !isRange)) {
				spec.OnActivate(itemID)
			}
		},
		Desktop: nsgocore.DesktopViewProps{
			DropValueTypes:   []string{appui.DragTypeItems},
			DropValueActions: nsgocore.DragActionMove | nsgocore.DragActionCopy | nsgocore.DragActionLink,
			OnValueDragEnter: func(ev nsgocore.ValueDropEvent) {
				if onDragHover != nil {
					onDragHover(float64(slotFn().y), float64(ev.Position.Y))
				}
				ids := appui.DecodeItemDragEvent(ev)
				dropOver.Set(len(ids) > 0 && canDrop(ids))
			},
			OnValueDragMove: func(ev nsgocore.ValueDropEvent) {
				if onDragHover != nil {
					onDragHover(float64(slotFn().y), float64(ev.Position.Y))
				}
				ids := appui.DecodeItemDragEvent(ev)
				dropOver.Set(len(ids) > 0 && canDrop(ids))
			},
			OnValueDragLeave: func(nsgocore.ValueDropEvent) {
				if onDragLeave != nil {
					onDragLeave()
				}
				dropOver.Set(false)
			},
			OnValueDrop: func(ev nsgocore.ValueDropEvent) {
				if onDragLeave != nil {
					onDragLeave()
				}
				dropOver.Set(false)
				ids := appui.DecodeItemDragEvent(ev)
				if len(ids) == 0 || !canDrop(ids) {
					return
				}
				if spec.OnDropItems != nil {
					spec.OnDropItems(itemID, ids)
				}
			},
		},
		OnFileDragEnter: func() {
			if canDrop(nil) {
				dropOver.Set(true)
			}
		},
		OnFileDragLeave: func() {
			dropOver.Set(false)
		},
		OnFileDrop: func(uris []string) {
			dropOver.Set(false)
			if !canDrop(nil) {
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

type listScrollState struct {
	scrollY    float64
	vpH        float64
	maxScrollY float64
	active     bool
}

type listRowIdentity struct {
	active bool
	index  int
	id     string
}

type listRowDisplay struct {
	id              string
	name            string
	imgPath         string
	dominantColor   string
	ext             string
	mediaKind       string
	dimsText        string
	extText         string
	sizeText        string
	ratingText      string
	rating          int
	variantCount    int
	variantOf       string
	variantExpanded bool
}

func renderPooledListRow(
	cx *nsgocore.Scope,
	spec *Spec,
	slotFn func() pooledSlot[visibleSlotItem],
	scrollAnimFn func() listScrollState,
	imgHooks thumbImageHooks,
	activePagesID *nsgocore.Signal[string],
	pagesExpanded *nsgocore.Signal[bool],
	togglePagesOverlay func(string),
	closePagesOverlay func(),
	focusGallery func(),
	onDragHover func(slotY, localY float64),
	onDragLeave func(),
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	idMemo := nsgocore.NewMemo(cx, func() listRowIdentity {
		s := slotFn()
		if !s.active {
			return listRowIdentity{}
		}
		return listRowIdentity{active: true, index: s.item.index, id: s.item.id}
	})
	itemMemo := nsgocore.NewMemoFunc(cx, func() Item {
		ident := idMemo.Get()
		if !ident.active {
			return Item{}
		}
		if spec.DataRev != nil {
			_ = spec.DataRev()
		}
		if spec.ItemAt == nil {
			return Item{ID: ident.id}
		}
		return spec.ItemAt(ident.index, ident.id)
	}, equalItemDisplay)

	displayMemo := nsgocore.NewMemo(cx, func() listRowDisplay {
		it := itemMemo.Get()
		if it.ID == "" {
			return listRowDisplay{}
		}
		dims := "-"
		if it.Width > 0 && it.Height > 0 {
			dims = fmt.Sprintf("%d × %d", it.Width, it.Height)
		}
		ext := strings.ToUpper(strings.TrimPrefix(it.Extension, "."))
		if ext == "" {
			ext = "-"
		}
		ratingText := ""
		if it.Rating > 0 {
			ratingText = fmt.Sprintf("%d", it.Rating)
		}
		return listRowDisplay{
			id:              it.ID,
			name:            it.Name,
			imgPath:         it.ImagePath,
			dominantColor:   it.DominantColor,
			ext:             it.Extension,
			mediaKind:       it.MediaKind,
			dimsText:        dims,
			extText:         ext,
			sizeText:        appui.FormatBytes(it.Size),
			ratingText:      ratingText,
			rating:          it.Rating,
			variantCount:    it.VariantCount,
			variantOf:       it.VariantOf,
			variantExpanded: it.VariantExpanded,
		}
	})

	selMemo := nsgocore.NewMemo(cx, func() bool {
		ident := idMemo.Get()
		if !ident.active || spec.IsSelected == nil {
			return false
		}
		return spec.IsSelected(ident.id)
	})

	dropOverID := nsgocore.NewSignal(cx, "")
	var dragStarted bool

	isDropOver := func() bool {
		ident := idMemo.Get()
		return ident.active && dropOverID.Get() == ident.id
	}
	canDrop := func(id string, draggedIDs []string) bool {
		if id == "" {
			return false
		}
		if spec.CanDropOnItem != nil && !spec.CanDropOnItem() {
			return false
		}
		if spec.CanDropTarget != nil && !spec.CanDropTarget(id, draggedIDs) {
			return false
		}
		return true
	}
	motionOn := func() bool {
		return animationsEnabled(cx, spec)
	}
	togglePages := func() {
		id := idMemo.Get().id
		if id == "" {
			return
		}
		if spec.VariantPagesAt != nil && togglePagesOverlay != nil {
			togglePagesOverlay(id)
			return
		}
		if spec.OnToggleVariants != nil {
			spec.OnToggleVariants(id)
		}
	}

	thumbBox := nsgocore.View{
		TestIDFunc: func() string {
			ident := idMemo.Get()
			if !ident.active {
				return ""
			}
			return "gallery-thumb-" + ident.id
		},
		Style: nsgocore.Style{
			CornerRadius: 6,
			Overflow:     nsgocore.Hidden,
		},
		StyleFunc: func() nsgocore.Style {
			s := slotFn()
			if !s.active {
				return nsgocore.Style{}
			}
			ts := nsgocore.Points(max(float64(s.item.fullH)-10, 24))
			d := displayMemo.Get()
			bg := imgHooks.placeholderBg(d.dominantColor, colors.Background(), colors.Surface())
			if d.imgPath == "" {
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
				When: func() bool { return imgHooks.canRenderImage(displayMemo.Get().imgPath) },
				Then: func(*nsgocore.Scope) nsgocore.Node {
					return nsgocore.Image{
						SourceFunc: func() nsgocore.ImageSource { return nsgocore.Src(displayMemo.Get().imgPath) },
						ResizeMode: nsgocore.Cover,
						Style:      nsgocore.Style{Width: nsgocore.Pct(100), Height: nsgocore.Pct(100)},
						StyleFunc: func() nsgocore.Style {
							if spec.PrivacyMode != nil && spec.PrivacyMode() {
								return thumb.PrivacyImageStyle()
							}
							return nsgocore.Style{}
						},
						OnLoad: func(nsgocore.Size) {
							imgHooks.recordLoaded(displayMemo.Get().imgPath)
						},
					}
				},
				Else: func(cx *nsgocore.Scope) nsgocore.Node {
					return nsgocore.Show{
						When: func() bool { return displayMemo.Get().imgPath == "" },
						Then: func(cx *nsgocore.Scope) nsgocore.Node {
							return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
								d := displayMemo.Get()
								return thumb.PlaceholderFunc(cx, d.mediaKind, thumb.NormalizeExt(d.ext), func() nsgocore.Points {
									ts := max(float64(slotFn().item.fullH)-10, 24)
									return nsgocore.Points(max(24.0, math.Round(ts*0.78)))
								}, 0, 0)
							})
						},
					}
				},
			},
			nsgocore.View{
				TestIDFunc: func() string {
					ident := idMemo.Get()
					if !ident.active {
						return ""
					}
					return "gallery-thumb-ring-" + ident.id
				},
				PointerEvents: nsgocore.PointerEventsNone,
				Style: nsgocore.Style{
					Position:     nsgocore.Absolute,
					Top:          nsgocore.Pt(0),
					Left:         nsgocore.Pt(0),
					Right:        nsgocore.Pt(0),
					Bottom:       nsgocore.Pt(0),
					CornerRadius: 6,
				},
				StyleFunc: func() nsgocore.Style {
					if isDropOver() {
						return nsgocore.Style{
							BorderWidth: 2,
							BorderColor: colors.Accent(),
							Background:  colors.Accent().Faded(0.16),
						}
					}
					if selMemo.Get() {
						return nsgocore.Style{BorderWidth: 2, BorderColor: colors.Accent()}
					}
					return nsgocore.Style{BorderColor: nsgocore.Transparent}
				},
			},
		},
	}

	namePill := nsgocore.View{
		TestIDFunc: func() string {
			ident := idMemo.Get()
			if !ident.active {
				return ""
			}
			return "gallery-label-" + ident.id
		},
		Style: nsgocore.Style{
			MaxWidth:     nsgocore.Pct(100),
			CornerRadius: 4,
			Padding:      nsgocore.Symmetric(2, 4),
			AlignItems:   nsgocore.AlignCenter,
			Background:   nsgocore.Transparent,
		},
		Children: []nsgocore.Node{
			nsgocore.Text{
				ContentFunc: func() string { return displayMemo.Get().name },
				MaxLines:    1,
				Style:       nsgocore.Style{FontSize: 12.5, TextAlign: nsgocore.TextAlignCenter},
				StyleFunc: func() nsgocore.Style {
					if selMemo.Get() {
						return nsgocore.Style{Color: colors.Text(), FontWeight: ui.Medium}
					}
					return nsgocore.Style{Color: colors.Text(), FontWeight: ui.Medium}
				},
			},
		},
	}

	return nsgocore.View{
		TestIDFunc: func() string {
			ident := idMemo.Get()
			if !ident.active {
				return ""
			}
			return "gallery-item-" + ident.id
		},
		LabelFunc: func() string { return displayMemo.Get().name },
		NoFocus:   true,
		StyleFunc: func() nsgocore.Style {
			s := slotFn()
			if !s.active {
				return nsgocore.Style{
					Display:       nsgocore.DisplayNone,
					PointerEvents: nsgocore.PointerEventsNone,
				}
			}
			it := s.item
			st := nsgocore.Style{
				Position:     nsgocore.Absolute,
				Left:         nsgocore.Pt(nsgocore.Points(it.x)),
				Top:          nsgocore.Pt(nsgocore.Points(it.y)),
				Width:        nsgocore.Pt(nsgocore.Points(it.w)),
				Height:       nsgocore.Pt(nsgocore.Points(it.fullH)),
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Padding:      nsgocore.Symmetric(4, 10),
				CornerRadius: 8,
				Gap:          10,
			}
			anim := motionOn()
			scale := float32(1.0)
			alpha := float32(1.0)
			if anim && scrollAnimFn != nil {
				sc := scrollAnimFn()
				if sc.active {
					scale, alpha = evalListEdgeScrollTransform(float64(it.y), float64(it.fullH), sc.scrollY, sc.vpH, sc.maxScrollY, true)
				}
			}
			if isDropOver() {
				st.Background = colors.Accent().Faded(0.16)
				st.BorderWidth = 1
				st.BorderColor = colors.Accent()
				if anim {
					scale *= 0.985
					st.Transition = dropOverTransition(true)
				}
			} else {
				st.Hover = &nsgocore.Style{Background: colors.Hover()}
				if anim {
					st.Transition = nsgocore.Transition{
						Duration:   180 * time.Millisecond,
						Easing:     nsgocore.EaseOut,
						Properties: nsgocore.TransitionTransform | nsgocore.TransitionOpacity,
					}
				}
			}
			if anim {
				st.Transform = nsgocore.Transform{Scale: scale}
				st.Opacity = nsgocore.Alpha(alpha)
			} else {
				st.Transform = nsgocore.Transform{Scale: 1}
				st.Opacity = nsgocore.Alpha(1)
			}
			return st
		},
		OnPan: func(ev nsgocore.PanEvent) {
			if ev.Phase == nsgocore.GestureBegan {
				if spec.OnDragStart != nil {
					if id := idMemo.Get().id; id != "" {
						dragStarted = spec.OnDragStart(id, func() {
							dragStarted = false
							if onDragLeave != nil {
								onDragLeave()
							}
						})
					}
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
			id := idMemo.Get().id
			if id == "" {
				return
			}
			if focusGallery != nil {
				focusGallery()
			}
			if activePagesID != nil && activePagesID.Get() != "" && activePagesID.Get() != id && closePagesOverlay != nil {
				closePagesOverlay()
			}
			isRange := ev.Modifiers.Shift
			additive := ev.Modifiers.Control || ev.Modifiers.Platform
			if spec.SelectItem != nil {
				spec.SelectItem(id, additive, isRange)
			}
			if spec.OnActivate != nil && (ev.Clicks >= 2 || (spec.SingleClickActivate && !additive && !isRange)) {
				spec.OnActivate(id)
			}
		},
		Desktop: nsgocore.DesktopViewProps{
			DropValueTypes:   []string{appui.DragTypeItems},
			DropValueActions: nsgocore.DragActionMove | nsgocore.DragActionCopy | nsgocore.DragActionLink,
			OnValueDragEnter: func(ev nsgocore.ValueDropEvent) {
				if onDragHover != nil && slotFn().active {
					onDragHover(float64(slotFn().item.y), float64(ev.Position.Y))
				}
				id := idMemo.Get().id
				ids := appui.DecodeItemDragEvent(ev)
				if len(ids) > 0 && canDrop(id, ids) {
					dropOverID.Set(id)
				} else {
					dropOverID.Set("")
				}
			},
			OnValueDragMove: func(ev nsgocore.ValueDropEvent) {
				if onDragHover != nil && slotFn().active {
					onDragHover(float64(slotFn().item.y), float64(ev.Position.Y))
				}
				id := idMemo.Get().id
				ids := appui.DecodeItemDragEvent(ev)
				if len(ids) > 0 && canDrop(id, ids) {
					dropOverID.Set(id)
				} else {
					dropOverID.Set("")
				}
			},
			OnValueDragLeave: func(nsgocore.ValueDropEvent) {
				if onDragLeave != nil {
					onDragLeave()
				}
				dropOverID.Set("")
			},
			OnValueDrop: func(ev nsgocore.ValueDropEvent) {
				if onDragLeave != nil {
					onDragLeave()
				}
				id := idMemo.Get().id
				dropOverID.Set("")
				ids := appui.DecodeItemDragEvent(ev)
				if len(ids) == 0 || !canDrop(id, ids) {
					return
				}
				if spec.OnDropItems != nil {
					spec.OnDropItems(id, ids)
				}
			},
		},
		OnFileDragEnter: func() {
			if id := idMemo.Get().id; canDrop(id, nil) {
				dropOverID.Set(id)
			}
		},
		OnFileDragLeave: func() {
			dropOverID.Set("")
		},
		OnFileDrop: func(uris []string) {
			id := idMemo.Get().id
			dropOverID.Set("")
			if !canDrop(id, nil) {
				return
			}
			if spec.OnDropOnItem != nil {
				spec.OnDropOnItem(id, uris)
			}
		},
		OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
			id := idMemo.Get().id
			if id == "" {
				return
			}
			if spec.IsSelected != nil && !spec.IsSelected(id) && spec.SelectItem != nil {
				spec.SelectItem(id, false, false)
			}
			if spec.OnItemContextMenu != nil {
				spec.OnItemContextMenu(itemMemo.Get(), ev.PagePosition)
			}
		},
		Children: []nsgocore.Node{
			thumbBox,
			nsgocore.View{
				Style: nsgocore.Style{
					FlexGrow:   1,
					MinWidth:   nsgocore.Pt(0),
					AlignItems: nsgocore.AlignStart,
				},
				Children: []nsgocore.Node{namePill},
			},
			nsgocore.Show{
				When: func() bool {
					d := displayMemo.Get()
					return d.variantCount > 0 || d.variantOf != ""
				},
				Then: func(cx *nsgocore.Scope) nsgocore.Node {
					return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
						d := displayMemo.Get()
						if d.variantCount > 0 {
							open := activePagesID != nil && activePagesID.Get() == d.id && (pagesExpanded == nil || pagesExpanded.Get())
							expanded := d.variantExpanded || open
							label := ""
							if spec.VariantToggleLabel != nil {
								label = spec.VariantToggleLabel(expanded)
							}
							return appui.PagesTogglePill(cx, appui.PagesTogglePillSpec{
								ItemID:            d.id,
								Count:             d.variantCount + 1,
								Label:             label,
								Overlay:           false,
								Expanded:          expanded,
								EnableTransitions: motionOn(),
								OnToggle:          togglePages,
							})
						}
						if d.variantOf != "" {
							return nsgocore.View{
								Style: nsgocore.Style{
									Padding:      nsgocore.Symmetric(2, 6),
									CornerRadius: 4,
								},
								StyleFunc: appui.Filled(colors.Inset),
								Children:  []nsgocore.Node{icons.Node(icons.Layers, 10, colors.Muted)},
							}
						}
						return nil
					})
				},
			},
			nsgocore.Show{
				When: func() bool { return displayMemo.Get().rating > 0 },
				Then: func(cx *nsgocore.Scope) nsgocore.Node {
					return nsgocore.View{
						Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 2},
						Children: []nsgocore.Node{
							icons.Node(icons.Star, 11, colors.Warn),
							nsgocore.Text{
								ContentFunc: func() string { return displayMemo.Get().ratingText },
								Style:       nsgocore.Style{FontSize: 11, FontWeight: ui.Semibold},
								StyleFunc:   appui.Colored(colors.Warn),
							},
						},
					}
				},
			},
			nsgocore.Text{
				ContentFunc: func() string { return displayMemo.Get().dimsText },
				MaxLines:    1,
				Style:       nsgocore.Style{Width: nsgocore.Pt(88), FontSize: 11, TextAlign: nsgocore.TextAlignEnd},
				StyleFunc:   appui.Colored(colors.Muted),
			},
			nsgocore.View{
				Style: nsgocore.Style{
					Width:          nsgocore.Pt(48),
					Height:         nsgocore.Pt(20),
					CornerRadius:   4,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
				},
				StyleFunc: appui.Filled(colors.Inset),
				Children: []nsgocore.Node{
					nsgocore.Text{
						ContentFunc: func() string { return displayMemo.Get().extText },
						MaxLines:    1,
						Style:       nsgocore.Style{FontSize: 10, FontWeight: ui.Semibold},
						StyleFunc:   appui.Colored(colors.Muted),
					},
				},
			},
			nsgocore.Text{
				ContentFunc: func() string { return displayMemo.Get().sizeText },
				MaxLines:    1,
				Style:       nsgocore.Style{Width: nsgocore.Pt(72), FontSize: 11, TextAlign: nsgocore.TextAlignEnd},
				StyleFunc:   appui.Colored(colors.Muted),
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
		a.DominantColor == b.DominantColor &&
		a.Rating == b.Rating &&
		a.VariantCount == b.VariantCount &&
		a.VariantOf == b.VariantOf &&
		a.VariantExpanded == b.VariantExpanded &&
		a.IsLinked == b.IsLinked &&
		a.SourceLibraryName == b.SourceLibraryName &&
		a.LinkBroken == b.LinkBroken
}
