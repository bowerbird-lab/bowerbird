package gallery

import (
	"fmt"
	"math"
	"strings"

	"bowerbird/pkg/thumb"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type hudOverlayItem struct {
	id           string
	name         string
	ext          string
	mediaKind    string
	imgPath      string
	hasThumbnail bool
	showIcon     bool
	rating       int
	variantCount int
	selected     bool
	showNames    bool
	wx, wy, w, h float64
	alpha        float32
}

type canvasHUDCamera struct {
	mode          string
	camX          float64
	camY          float64
	maxScroll     float64
	vpW           float64
	vpH           float64
	zoom          float64
	selectedCount int
}

func freeformHUDLabel(spec *Spec, key string, selectedCount int) string {
	if spec != nil && spec.FreeformHUDLabel != nil {
		if label := spec.FreeformHUDLabel(key, selectedCount); label != "" {
			return label
		}
	}
	switch key {
	case "arrange":
		if selectedCount >= 2 {
			return fmt.Sprintf("Arrange (%d)", selectedCount)
		}
		return "Arrange"
	case "arrangeRows":
		return "Balanced rows"
	case "arrangeGrid":
		return "Aligned grid"
	case "arrangeSpread":
		return "Spacious board"
	case "arrangeCompact":
		return "Compact pack"
	case "arrangeReset":
		return "Reset to default"
	case "searchButton":
		return "Jump to asset"
	case "searchPlaceholder":
		return "Jump to an asset..."
	case "searchEmpty":
		return "Type a name or extension to locate an asset"
	case "searchNoResults":
		return "No matching assets on this canvas"
	default:
		return key
	}
}

func searchFreeformFallback(st *gpuCanvasState, spec *Spec, query string, limit int) []FreeformSearchHit {
	tokens := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	if len(tokens) == 0 || st == nil || st.scene == nil {
		return nil
	}
	if limit <= 0 {
		limit = 24
	}
	var prefixHits []FreeformSearchHit
	var otherHits []FreeformSearchHit
	for _, n := range st.scene.nodes {
		name := n.name
		ext := n.ext
		imgPath := n.imgPath
		w := int(math.Round(n.w.target))
		h := int(math.Round(n.h.target))
		if name == "" && spec != nil && spec.ItemAt != nil {
			it := spec.ItemAt(n.index, n.id)
			name = it.Name
			ext = it.Extension
			if imgPath == "" {
				imgPath = it.ImagePath
			}
			if it.Width > 0 && it.Height > 0 {
				w = it.Width
				h = it.Height
			}
		}
		lName := strings.ToLower(name)
		lExt := strings.ToLower(strings.TrimPrefix(ext, "."))
		lID := strings.ToLower(n.id)
		hay := lName + " " + lExt + " " + lID
		matched := true
		for _, tok := range tokens {
			if !strings.Contains(hay, tok) {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}
		hit := FreeformSearchHit{
			ID:        n.id,
			Name:      name,
			Extension: strings.TrimPrefix(ext, "."),
			Width:     w,
			Height:    h,
			ImagePath: imgPath,
		}
		if strings.HasPrefix(lName, tokens[0]) {
			prefixHits = append(prefixHits, hit)
			if len(prefixHits) >= limit {
				break
			}
		} else if len(otherHits) < limit {
			otherHits = append(otherHits, hit)
		}
	}
	out := make([]FreeformSearchHit, 0, min(limit, len(prefixHits)+len(otherHits)))
	out = append(out, prefixHits...)
	if rem := limit - len(out); rem > 0 && len(otherHits) > 0 {
		if len(otherHits) > rem {
			otherHits = otherHits[:rem]
		}
		out = append(out, otherHits...)
	}
	return out
}

func renderHUDOverlay(
	cx *nsgocore.Scope,
	spec *Spec,
	st *gpuCanvasState,
	activePagesID *nsgocore.Signal[string],
	pagesExpanded *nsgocore.Signal[bool],
	togglePagesOverlay func(string),
	focusGallery func(),
	canvasHeaderH *nsgocore.Signal[float64],
	planMemo *nsgocore.Memo[planState],
	modeMemo *nsgocore.Memo[string],
) nsgocore.Node {
	colors := ui.ColorsOf(cx)

	children := make([]nsgocore.Node, 0, 4)

	if spec.CanvasHeader != nil {
		children = append(children, nsgocore.Show{
			When: func() bool { return modeMemo.Get() != ModeFreeform },
			Then: func(cx *nsgocore.Scope) nsgocore.Node {
				return nsgocore.View{
					TestID:        "gallery-canvas-header",
					PointerEvents: nsgocore.PointerEventsBoxNone,
					StyleFunc: func() nsgocore.Style {
						cam := st.hudCam.Get()
						return nsgocore.Style{
							Position:  nsgocore.Absolute,
							Left:      nsgocore.Pt(0),
							Right:     nsgocore.Pt(0),
							Top:       nsgocore.Pt(0),
							Transform: nsgocore.Transform{TranslateY: nsgocore.Points(-cam.camY)},
						}
					},
					OnLayout: func(b nsgocore.Bounds) {
						h := float64(b.Size.Height)
						if math.Abs(canvasHeaderH.Get()-h) >= 1 {
							canvasHeaderH.Set(h)
							st.markDirty()
						}
					},
					Children: []nsgocore.Node{spec.CanvasHeader(cx)},
				}
			},
		})
	}

	children = append(children, nsgocore.View{
		PointerEvents: nsgocore.PointerEventsBoxNone,
		StyleFunc: func() nsgocore.Style {
			cam := st.hudCam.Get()
			z := cam.zoom
			if z <= 0 {
				z = 1
			}
			return nsgocore.Style{
				Position: nsgocore.Absolute,
				Top:      nsgocore.Pt(0),
				Left:     nsgocore.Pt(0),
				Right:    nsgocore.Pt(0),
				Bottom:   nsgocore.Pt(0),
				Transform: nsgocore.Transform{
					TranslateX: nsgocore.Points(-cam.camX * z),
					TranslateY: nsgocore.Points(-cam.camY * z),
				},
			}
		},
		Children: []nsgocore.Node{
			pooledEach(
				cx,
				func() []hudOverlayItem {
					return st.hudItems.Get()
				},
				func(it hudOverlayItem) string { return it.id },
				192,
				func(cx *nsgocore.Scope, slotFn func() pooledSlot[hudOverlayItem]) nsgocore.Node {
					itemFn := func() hudOverlayItem { return slotFn().item }
					hasExtra := func() bool {
						s := slotFn()
						if !s.active {
							return false
						}
						it := s.item
						return it.showIcon || it.rating > 0 || it.variantCount > 0
					}
					return nsgocore.View{
						PointerEvents: nsgocore.PointerEventsBoxNone,
						StyleFunc: func() nsgocore.Style {
							s := slotFn()
							if !s.active {
								return nsgocore.Style{
									Display:       nsgocore.DisplayNone,
									PointerEvents: nsgocore.PointerEventsNone,
								}
							}
							it := s.item
							extra := 0.0
							if it.showNames {
								extra = 24
							}
							return nsgocore.Style{
								Position:  nsgocore.Absolute,
								Left:      nsgocore.Pt(0),
								Top:       nsgocore.Pt(0),
								Width:     nsgocore.Pt(nsgocore.Points(it.w)),
								Height:    nsgocore.Pt(nsgocore.Points(it.h + extra)),
								Opacity:   nsgocore.Alpha(it.alpha),
								Transform: nsgocore.Transform{TranslateX: nsgocore.Points(it.wx), TranslateY: nsgocore.Points(it.wy)},
							}
						},
						Children: []nsgocore.Node{
							nsgocore.Show{
								When: hasExtra,
								Then: func(cx *nsgocore.Scope) nsgocore.Node {
									return nsgocore.Group{
										nsgocore.Show{
											When: func() bool {
												return itemFn().showIcon
											},
											Then: func(cx *nsgocore.Scope) nsgocore.Node {
												return nsgocore.View{
													PointerEvents: nsgocore.PointerEventsNone,
													StyleFunc: func() nsgocore.Style {
														it := itemFn()
														return nsgocore.Style{
															Position:       nsgocore.Absolute,
															Left:           nsgocore.Pt(0),
															Top:            nsgocore.Pt(0),
															Width:          nsgocore.Pt(nsgocore.Points(it.w)),
															Height:         nsgocore.Pt(nsgocore.Points(it.h)),
															AlignItems:     nsgocore.AlignCenter,
															JustifyContent: nsgocore.JustifyCenter,
														}
													},
													Children: []nsgocore.Node{
														nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
															it := itemFn()
															return thumb.PlaceholderFunc(cx, it.mediaKind, thumb.NormalizeExt(it.ext), func() nsgocore.Points {
																cur := itemFn()
																return nsgocore.Points(max(28.0, math.Round(min(cur.w, cur.h)*0.44)))
															}, 0, 8)
														}),
													},
												}
											},
										},
										nsgocore.Show{
											When: func() bool { return itemFn().rating > 0 },
											Then: func(cx *nsgocore.Scope) nsgocore.Node {
												return nsgocore.View{
													PointerEvents: nsgocore.PointerEventsNone,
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
															ContentFunc: func() string { return fmt.Sprintf("%d", itemFn().rating) },
															Style:       nsgocore.Style{FontSize: 10, FontWeight: ui.Semibold},
															StyleFunc:   appui.Colored(colors.Background),
														},
													},
												}
											},
										},
										nsgocore.Show{
											When: func() bool { return itemFn().variantCount > 0 },
											Then: func(cx *nsgocore.Scope) nsgocore.Node {
												return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
													it := itemFn()
													if it.variantCount <= 0 {
														return nil
													}
													itemID := it.id
													expanded := activePagesID != nil && activePagesID.Get() == itemID && (pagesExpanded == nil || pagesExpanded.Get())
													label := ""
													if spec.VariantToggleLabel != nil {
														label = spec.VariantToggleLabel(expanded)
													}
													topLeft := it.mediaKind != "video" && it.mediaKind != "audio"
													return appui.PagesTogglePill(cx, appui.PagesTogglePillSpec{
														ItemID:            itemID,
														Count:             it.variantCount + 1,
														Label:             label,
														Overlay:           true,
														TopLeft:           topLeft,
														Expanded:          expanded,
														EnableTransitions: animationsEnabled(cx, spec),
														OnToggle: func() {
															if focusGallery != nil {
																focusGallery()
															}
															if togglePagesOverlay != nil {
																togglePagesOverlay(itemID)
															}
														},
													})
												})
											},
										},
									}
								},
							},
							nsgocore.Show{
								When: func() bool {
									s := slotFn()
									return s.active && s.item.showNames
								},
								Then: func(cx *nsgocore.Scope) nsgocore.Node {
									return nsgocore.Text{
										TestIDFunc: func() string {
											s := slotFn()
											if !s.active || !s.item.showNames {
												return ""
											}
											return "gallery-label-" + s.item.id
										},
										ContentFunc: func() string { return itemFn().name },
										MaxLines:    1,
										StyleFunc: func() nsgocore.Style {
											it := itemFn()
											w := ui.Regular
											if it.selected {
												w = ui.Medium
											}
											return nsgocore.Style{
												Position:   nsgocore.Absolute,
												Left:       nsgocore.Pt(0),
												Top:        nsgocore.Pt(nsgocore.Points(it.h + 4)),
												Width:      nsgocore.Pt(nsgocore.Points(it.w)),
												Padding:    nsgocore.Symmetric(2, 4),
												FontSize:   11,
												FontWeight: w,
												TextAlign:  nsgocore.TextAlignCenter,
												Color:      colors.Text(),
											}
										},
									}
								},
							},
						},
					}
				},
			),
		},
	})

	var scrubStartY float64
	children = append(children, nsgocore.Show{
		When: func() bool {
			cam := st.hudCam.Get()
			return cam.mode != ModeFreeform && cam.maxScroll > 1
		},
		Then: func(cx *nsgocore.Scope) nsgocore.Node {
			return nsgocore.View{
				TestID: "gallery-gpu-scrollbar",
				Style: nsgocore.Style{
					Position: nsgocore.Absolute,
					Top:      nsgocore.Pt(4),
					Bottom:   nsgocore.Pt(4),
					Right:    nsgocore.Pt(0),
					Width:    nsgocore.Pt(16),
				},
				OnMouseDown: func(ev nsgocore.MouseButtonEvent) {
					if ev.Button != nsgocore.MouseButtonLeft {
						return
					}
					st.scrollbarDragging = true
					st.setScrollbarScrubbing(true)
					st.cam.SetDragging(true)
					cam := st.hudCam.Get()
					if cam.maxScroll > 0 {
						trackH := max(40.0, cam.vpH-8)
						totalH := cam.vpH + cam.maxScroll
						thumbH := max(28.0, trackH*(cam.vpH/max(totalH, 1)))
						usable := max(1.0, trackH-thumbH)
						frac := clampFloat((float64(ev.Position.Y)-thumbH*0.5)/usable, 0, 1, 0)
						st.cam.JumpTo(0, frac*cam.maxScroll)
						st.notifyJump(false)
						st.markDirty()
					}
				},
				OnMouseUp: func(nsgocore.MouseButtonEvent) {
					st.scrollbarDragging = false
					st.setScrollbarScrubbing(false)
					st.cam.SetDragging(false)
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						StyleFunc: func() nsgocore.Style {
							cam := st.hudCam.Get()
							trackH := max(40.0, cam.vpH-8)
							totalH := cam.vpH + cam.maxScroll
							thumbH := max(28.0, trackH*(cam.vpH/max(totalH, 1)))
							frac := 0.0
							if cam.maxScroll > 0 {
								frac = clampFloat(cam.camY/cam.maxScroll, 0, 1, 0)
								if cam.camY <= 0 {
									frac = 0
								}
							}
							top := (trackH - thumbH) * frac
							bg := colors.Muted().Faded(0.38)
							if st.scrollbarDragging {
								bg = colors.Muted().Faded(0.68)
							}
							return nsgocore.Style{
								Position:     nsgocore.Absolute,
								Right:        nsgocore.Pt(3),
								Width:        nsgocore.Pt(6),
								Top:          nsgocore.Pt(nsgocore.Points(top)),
								Height:       nsgocore.Pt(nsgocore.Points(thumbH)),
								CornerRadius: 999,
								Background:   bg,
								Hover:        &nsgocore.Style{Background: colors.Muted().Faded(0.62)},
							}
						},
						OnMouseDown: func(ev nsgocore.MouseButtonEvent) {
							if ev.Button == nsgocore.MouseButtonLeft {
								st.scrollbarDragging = true
								st.setScrollbarScrubbing(true)
								st.cam.SetDragging(true)
							}
						},
						OnMouseUp: func(nsgocore.MouseButtonEvent) {
							st.scrollbarDragging = false
							st.setScrollbarScrubbing(false)
							st.cam.SetDragging(false)
						},
						OnPan: func(ev nsgocore.PanEvent) {
							cam := st.hudCam.Get()
							if cam.maxScroll <= 0 {
								return
							}
							if ev.Phase == nsgocore.GestureBegan {
								st.scrollbarDragging = true
								st.setScrollbarScrubbing(true)
								scrubStartY = st.cam.y
								st.cam.SetDragging(true)
								return
							}
							if ev.Phase == nsgocore.GestureChanged {
								trackH := max(40.0, cam.vpH-8)
								totalH := cam.vpH + cam.maxScroll
								thumbH := max(28.0, trackH*(cam.vpH/max(totalH, 1)))
								usable := max(1.0, trackH-thumbH)
								nextY := scrubStartY + (float64(ev.Translation.Y)/usable)*cam.maxScroll
								st.cam.JumpTo(0, nextY)
								st.notifyJump(false)
								st.markDirty()
								return
							}
							st.scrollbarDragging = false
							st.setScrollbarScrubbing(false)
							st.cam.SetDragging(false)
						},
					},
				},
			}
		},
	})

	children = append(children, nsgocore.Show{
		When: func() bool { return modeMemo.Get() == ModeFreeform },
		Then: func(cx *nsgocore.Scope) nsgocore.Node {
			menuOpen := nsgocore.NewSignal(cx, false)
			searchOpen := nsgocore.NewSignal(cx, false)
			searchQuery := nsgocore.NewSignal(cx, "")
			searchInputRef := &nsgocore.Ref{}
			focusSearchInput := func() {
				if spec.PostUI != nil {
					spec.PostUI(func() { searchInputRef.Focus() })
				} else {
					searchInputRef.Focus()
				}
			}
			openSearch := func() {
				menuOpen.Set(false)
				searchOpen.Set(true)
				focusSearchInput()
			}
			if spec.FreeformSearchTrigger != nil {
				lastTrigger := -1
				cx.Effect(func() {
					v := spec.FreeformSearchTrigger()
					cx.Untrack(func() {
						if lastTrigger < 0 {
							lastTrigger = v
							return
						}
						if v != lastTrigger {
							lastTrigger = v
							openSearch()
						}
					})
				})
			}
			runSearch := func(q string) []FreeformSearchHit {
				if strings.TrimSpace(q) == "" {
					return nil
				}
				if spec.SearchFreeformItems != nil {
					return spec.SearchFreeformItems(q, 24)
				}
				return searchFreeformFallback(st, spec, q, 24)
			}
			jumpToItem := func(id string) {
				n, ok := st.scene.byID[id]
				if !ok {
					return
				}
				searchOpen.Set(false)
				animate := animationsEnabled(cx, spec)
				prevX, prevY := st.cam.x, st.cam.y
				st.cam.FocusWorldRect(n.x.target, n.y.target, n.w.target, max(n.h.target, n.fullH), animate)
				if st.motion != nil {
					z := st.cam.safeZoom()
					jumpDist := math.Hypot((st.cam.targetX-prevX)*z, (st.cam.targetY-prevY)*z)
					if st.motion.IsAPIJumpDelta(jumpDist, st.cam.vpH) {
						st.notifyJump(true)
					}
				}
				if spec.SetSelection != nil {
					spec.SetSelection([]string{id})
				}
				st.scene.SyncSelection([]string{id})
				st.syncHUD(spec)
				st.markDirty()
				if focusGallery != nil {
					focusGallery()
				}
			}
			runArrange := func(arrangeMode string) {
				menuOpen.Set(false)
				animate := animationsEnabled(cx, spec)
				pad := max(st.cam.vpH, 600.0)
				vMinX, vMinY, vMaxX, vMaxY := st.cam.VisibleWorldRect(pad)
				onlySelected := len(st.scene.selectedSet) >= 2
				moves, arrangedAll := st.scene.ArrangeFreeform(arrangeMode, onlySelected, animate, true, vMinX, vMinY, vMaxX, vMaxY)
				if arrangedAll {
					if minX, minY, maxX, maxY, ok := st.scene.WorldBounds(); ok {
						st.cam.FitWorldBounds(minX, minY, maxX, maxY, 80, animate)
					}
				}
				if len(moves) > 0 && spec.OnFreeformMove != nil {
					spec.OnFreeformMove(moves)
				}
				st.syncHUD(spec)
				st.markDirty()
			}
			runReset := func() {
				menuOpen.Set(false)
				animate := animationsEnabled(cx, spec)
				pad := max(st.cam.vpH, 600.0)
				vMinX, vMinY, vMaxX, vMaxY := st.cam.VisibleWorldRect(pad)
				st.scene.ResetFreeformLayout(animate, true, vMinX, vMinY, vMaxX, vMaxY)
				if spec.OnFreeformReset != nil {
					spec.OnFreeformReset()
				}
				if minX, minY, maxX, maxY, ok := st.scene.WorldBounds(); ok {
					st.cam.FitWorldBounds(minX, minY, maxX, maxY, 80, animate)
				}
				st.syncHUD(spec)
				st.markDirty()
			}
			menuRow := func(testID string, icon func() *icons.Icon, labelKey string, onPress func()) nsgocore.Node {
				return nsgocore.View{
					TestID: testID,
					Role:   nsgocore.RoleButton,
					Style: nsgocore.Style{
						Direction:    nsgocore.Row,
						AlignItems:   nsgocore.AlignCenter,
						Gap:          8,
						Height:       nsgocore.Pt(28),
						Padding:      nsgocore.Symmetric(0, 10),
						CornerRadius: 7,
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{
							Background: nsgocore.Transparent,
							Hover:      &nsgocore.Style{Background: colors.Hover()},
						}
					},
					OnPress: func(nsgocore.PressEvent) { onPress() },
					Children: []nsgocore.Node{
						icons.Node(icon, 13, colors.Muted),
						nsgocore.Text{
							ContentFunc: func() string {
								return freeformHUDLabel(spec, labelKey, st.hudCam.Get().selectedCount)
							},
							MaxLines:  1,
							Style:     nsgocore.Style{FontSize: 12, FontWeight: ui.Medium},
							StyleFunc: appui.Colored(colors.Text),
						},
					},
				}
			}
			btn := func(testID string, icon func() *icons.Icon, onPress func()) nsgocore.Node {
				return nsgocore.View{
					TestID: testID,
					Role:   nsgocore.RoleButton,
					Style: nsgocore.Style{
						Width:          nsgocore.Pt(26),
						Height:         nsgocore.Pt(26),
						CornerRadius:   999,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{
							Background: nsgocore.Transparent,
							Hover:      &nsgocore.Style{Background: colors.Hover()},
						}
					},
					OnPress: func(nsgocore.PressEvent) { onPress() },
					Children: []nsgocore.Node{
						icons.Node(icon, 13, colors.Text),
					},
				}
			}
			return nsgocore.View{
				PointerEvents: nsgocore.PointerEventsBoxNone,
				Style: nsgocore.Style{
					Position: nsgocore.Absolute,
					Top:      nsgocore.Pt(0),
					Left:     nsgocore.Pt(0),
					Right:    nsgocore.Pt(0),
					Bottom:   nsgocore.Pt(0),
				},
				Children: []nsgocore.Node{
					nsgocore.Show{
						When: searchOpen.Get,
						Then: func(cx *nsgocore.Scope) nsgocore.Node {
							return nsgocore.View{
								PointerEvents: nsgocore.PointerEventsBoxNone,
								Style: nsgocore.Style{
									Position: nsgocore.Absolute,
									Top:      nsgocore.Pt(0),
									Left:     nsgocore.Pt(0),
									Right:    nsgocore.Pt(0),
									Bottom:   nsgocore.Pt(0),
								},
								Children: []nsgocore.Node{
									nsgocore.View{
										Style: nsgocore.Style{
											Position: nsgocore.Absolute,
											Top:      nsgocore.Pt(0),
											Left:     nsgocore.Pt(0),
											Right:    nsgocore.Pt(0),
											Bottom:   nsgocore.Pt(0),
											ZIndex:   1,
										},
										OnPress: func(nsgocore.PressEvent) {
											searchOpen.Set(false)
										},
									},
									nsgocore.View{
										TestID: "gallery-freeform-search-panel",
										Style: nsgocore.Style{
											Position:     nsgocore.Absolute,
											Bottom:       nsgocore.Pt(56),
											ZIndex:       2,
											Width:        nsgocore.Pt(292),
											Direction:    nsgocore.Column,
											Padding:      nsgocore.Symmetric(8, 8),
											Gap:          6,
											CornerRadius: 12,
											BorderWidth:  1,
										},
										StyleFunc: func() nsgocore.Style {
											leftInset := nsgocore.Points(0)
											if spec.FreeformInsetLeft != nil {
												leftInset = spec.FreeformInsetLeft()
											}
											return nsgocore.Style{
												Left:        nsgocore.Pt(14 + leftInset),
												Background:  colors.Surface().Faded(0.96),
												BorderColor: colors.Border(),
												Shadows:     []nsgocore.BoxShadow{{Offset: nsgocore.Point{Y: 6}, Blur: 18, Color: nsgocore.RGBA(0, 0.16)}},
											}
										},
										Children: []nsgocore.Node{
											nsgocore.View{
												Style: nsgocore.Style{
													Direction:    nsgocore.Row,
													AlignItems:   nsgocore.AlignCenter,
													Gap:          6,
													Height:       nsgocore.Pt(32),
													Padding:      nsgocore.Symmetric(0, 8),
													CornerRadius: 8,
													BorderWidth:  1,
												},
												StyleFunc: func() nsgocore.Style {
													return nsgocore.Style{
														Background:  colors.Background().Faded(0.85),
														BorderColor: colors.Border(),
													}
												},
												Children: []nsgocore.Node{
													icons.Node(icons.Search, 13, colors.Muted),
													base.Input{
														TestID:      "gallery-freeform-search-input",
														Ref:         searchInputRef,
														Placeholder: freeformHUDLabel(spec, "searchPlaceholder", 0),
														Value:       searchQuery.Get,
														OnChange:    func(v string) { searchQuery.Set(v) },
														OnSubmit: func(v string) {
															if hits := runSearch(v); len(hits) > 0 {
																jumpToItem(hits[0].ID)
															}
														},
														Style: nsgocore.Style{
															FlexGrow:    1,
															MinWidth:    nsgocore.Pt(0),
															Height:      nsgocore.Pt(26),
															FontSize:    12,
															Background:  nsgocore.Transparent,
															BorderWidth: 0,
														},
														StyleFunc: appui.Colored(colors.Text),
													},
													nsgocore.Show{
														When: func() bool { return searchQuery.Get() != "" },
														Then: func(*nsgocore.Scope) nsgocore.Node {
															return nsgocore.View{
																TestID: "gallery-freeform-search-clear",
																Role:   nsgocore.RoleButton,
																Style: nsgocore.Style{
																	Width:          nsgocore.Pt(20),
																	Height:         nsgocore.Pt(20),
																	CornerRadius:   999,
																	AlignItems:     nsgocore.AlignCenter,
																	JustifyContent: nsgocore.JustifyCenter,
																},
																StyleFunc: func() nsgocore.Style {
																	return nsgocore.Style{
																		Background: nsgocore.Transparent,
																		Hover:      &nsgocore.Style{Background: colors.Hover()},
																	}
																},
																OnPress: func(nsgocore.PressEvent) {
																	searchQuery.Set("")
																	focusSearchInput()
																},
																Children: []nsgocore.Node{
																	icons.Node(icons.X, 11, colors.Muted),
																},
															}
														},
													},
												},
											},
											nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
												q := searchQuery.Get()
												if strings.TrimSpace(q) == "" {
													return nsgocore.Text{
														Content:   freeformHUDLabel(spec, "searchEmpty", 0),
														MaxLines:  2,
														Style:     nsgocore.Style{FontSize: 11, Padding: nsgocore.Symmetric(8, 4), TextAlign: nsgocore.TextAlignCenter},
														StyleFunc: appui.Colored(colors.Muted),
													}
												}
												hits := runSearch(q)
												if len(hits) == 0 {
													return nsgocore.Text{
														Content:   freeformHUDLabel(spec, "searchNoResults", 0),
														MaxLines:  2,
														Style:     nsgocore.Style{FontSize: 11, Padding: nsgocore.Symmetric(8, 4), TextAlign: nsgocore.TextAlignCenter},
														StyleFunc: appui.Colored(colors.Muted),
													}
												}
												rows := make([]nsgocore.Node, 0, len(hits))
												for _, hit := range hits {
													h := hit
													title := h.Name
													if title == "" {
														title = h.ID
													}
													var subParts []string
													if h.Extension != "" {
														subParts = append(subParts, strings.ToUpper(strings.TrimPrefix(h.Extension, ".")))
													}
													if h.Width > 0 && h.Height > 0 {
														subParts = append(subParts, fmt.Sprintf("%d×%d", h.Width, h.Height))
													}
													subtitle := strings.Join(subParts, " · ")
													var thumbNode nsgocore.Node
													if h.ImagePath != "" {
														thumbNode = nsgocore.Image{
															Source:     nsgocore.Src(h.ImagePath),
															ResizeMode: nsgocore.Cover,
															Style:      nsgocore.Style{Width: nsgocore.Pt(28), Height: nsgocore.Pt(28)},
														}
													} else {
														thumbNode = icons.Node(icons.Image, 13, colors.Muted)
													}
													textChildren := []nsgocore.Node{
														nsgocore.Text{
															Content:   title,
															MaxLines:  1,
															Style:     nsgocore.Style{FontSize: 12, FontWeight: ui.Medium},
															StyleFunc: appui.Colored(colors.Text),
														},
													}
													if subtitle != "" {
														textChildren = append(textChildren, nsgocore.Text{
															Content:   subtitle,
															MaxLines:  1,
															Style:     nsgocore.Style{FontSize: 10},
															StyleFunc: appui.Colored(colors.Muted),
														})
													}
													rows = append(rows, nsgocore.View{
														TestID: "gallery-freeform-search-hit-" + h.ID,
														Role:   nsgocore.RoleButton,
														Style: nsgocore.Style{
															Direction:    nsgocore.Row,
															AlignItems:   nsgocore.AlignCenter,
															Gap:          8,
															Height:       nsgocore.Pt(38),
															Padding:      nsgocore.Symmetric(4, 6),
															CornerRadius: 8,
														},
														StyleFunc: func() nsgocore.Style {
															return nsgocore.Style{
																Background: nsgocore.Transparent,
																Hover:      &nsgocore.Style{Background: colors.Hover()},
															}
														},
														OnPress: func(nsgocore.PressEvent) {
															jumpToItem(h.ID)
														},
														Children: []nsgocore.Node{
															nsgocore.View{
																Style: nsgocore.Style{
																	Width:          nsgocore.Pt(28),
																	Height:         nsgocore.Pt(28),
																	CornerRadius:   5,
																	Overflow:       nsgocore.Hidden,
																	AlignItems:     nsgocore.AlignCenter,
																	JustifyContent: nsgocore.JustifyCenter,
																},
																StyleFunc: func() nsgocore.Style {
																	return nsgocore.Style{Background: colors.Background()}
																},
																Children: []nsgocore.Node{thumbNode},
															},
															nsgocore.View{
																Style: nsgocore.Style{
																	Direction: nsgocore.Column,
																	FlexGrow:  1,
																	MinWidth:  nsgocore.Pt(0),
																	Gap:       1,
																},
																Children: textChildren,
															},
														},
													})
												}
												return nsgocore.Scroll{
													TestID: "gallery-freeform-search-results",
													Style:  nsgocore.Style{MaxHeight: nsgocore.Pt(260)},
													Children: []nsgocore.Node{
														nsgocore.View{
															Style:    nsgocore.Style{Direction: nsgocore.Column, Gap: 2},
															Children: rows,
														},
													},
												}
											}),
										},
									},
								},
							}
						},
					},
					nsgocore.View{
						TestID: "gallery-freeform-search-btn",
						Role:   nsgocore.RoleButton,
						Label:  freeformHUDLabel(spec, "searchButton", 0),
						Style: nsgocore.Style{
							Position:       nsgocore.Absolute,
							Bottom:         nsgocore.Pt(14),
							ZIndex:         2,
							Width:          nsgocore.Pt(34),
							Height:         nsgocore.Pt(34),
							CornerRadius:   999,
							BorderWidth:    1,
							AlignItems:     nsgocore.AlignCenter,
							JustifyContent: nsgocore.JustifyCenter,
						},
						StyleFunc: func() nsgocore.Style {
							leftInset := nsgocore.Points(0)
							if spec.FreeformInsetLeft != nil {
								leftInset = spec.FreeformInsetLeft()
							}
							bg := colors.Surface().Faded(0.92)
							if searchOpen.Get() {
								bg = colors.Hover()
							}
							return nsgocore.Style{
								Left:        nsgocore.Pt(14 + leftInset),
								Background:  bg,
								BorderColor: colors.Border(),
								Shadows:     []nsgocore.BoxShadow{{Offset: nsgocore.Point{Y: 4}, Blur: 14, Color: nsgocore.RGBA(0, 0.14)}},
								Hover:       &nsgocore.Style{Background: colors.Hover()},
							}
						},
						OnPress: func(nsgocore.PressEvent) {
							if searchOpen.Get() {
								searchOpen.Set(false)
							} else {
								openSearch()
							}
						},
						Children: []nsgocore.Node{
							icons.Node(icons.Search, 14, colors.Text),
						},
					},
					nsgocore.Show{
						When: menuOpen.Get,
						Then: func(cx *nsgocore.Scope) nsgocore.Node {
							return nsgocore.View{
								PointerEvents: nsgocore.PointerEventsBoxNone,
								Style: nsgocore.Style{
									Position: nsgocore.Absolute,
									Top:      nsgocore.Pt(0),
									Left:     nsgocore.Pt(0),
									Right:    nsgocore.Pt(0),
									Bottom:   nsgocore.Pt(0),
								},
								Children: []nsgocore.Node{
									nsgocore.View{
										Style: nsgocore.Style{
											Position: nsgocore.Absolute,
											Top:      nsgocore.Pt(0),
											Left:     nsgocore.Pt(0),
											Right:    nsgocore.Pt(0),
											Bottom:   nsgocore.Pt(0),
											ZIndex:   1,
										},
										OnPress: func(nsgocore.PressEvent) {
											menuOpen.Set(false)
										},
									},
									nsgocore.View{
										TestID: "gallery-freeform-arrange-menu",
										Style: nsgocore.Style{
											Position:     nsgocore.Absolute,
											Bottom:       nsgocore.Pt(52),
											ZIndex:       2,
											MinWidth:     nsgocore.Pt(172),
											Direction:    nsgocore.Column,
											Padding:      nsgocore.Symmetric(5, 5),
											Gap:          2,
											CornerRadius: 12,
											BorderWidth:  1,
										},
										StyleFunc: func() nsgocore.Style {
											rightInset := nsgocore.Points(0)
											if spec.FreeformInsetRight != nil {
												rightInset = spec.FreeformInsetRight()
											}
											return nsgocore.Style{
												Right:       nsgocore.Pt(14 + rightInset),
												Background:  colors.Surface().Faded(0.96),
												BorderColor: colors.Border(),
												Shadows:     []nsgocore.BoxShadow{{Offset: nsgocore.Point{Y: 6}, Blur: 18, Color: nsgocore.RGBA(0, 0.16)}},
											}
										},
										Children: []nsgocore.Node{
											menuRow("gallery-freeform-arrange-rows", icons.Layers, "arrangeRows", func() { runArrange(FreeformArrangeRows) }),
											menuRow("gallery-freeform-arrange-grid", icons.LayoutGrid, "arrangeGrid", func() { runArrange(FreeformArrangeGrid) }),
											menuRow("gallery-freeform-arrange-spread", icons.Sparkles, "arrangeSpread", func() { runArrange(FreeformArrangeSpread) }),
											menuRow("gallery-freeform-arrange-compact", icons.Columns3, "arrangeCompact", func() { runArrange(FreeformArrangeCompact) }),
											nsgocore.View{
												Style: nsgocore.Style{
													Height: nsgocore.Pt(1),
													Margin: nsgocore.Symmetric(3, 6),
												},
												StyleFunc: func() nsgocore.Style {
													return nsgocore.Style{Background: colors.Border()}
												},
											},
											menuRow("gallery-freeform-arrange-reset", icons.RotateCcw, "arrangeReset", runReset),
										},
									},
								},
							}
						},
					},
					nsgocore.View{
						TestID: "gallery-freeform-hud",
						Style: nsgocore.Style{
							Position:     nsgocore.Absolute,
							Bottom:       nsgocore.Pt(14),
							ZIndex:       2,
							Direction:    nsgocore.Row,
							AlignItems:   nsgocore.AlignCenter,
							Gap:          2,
							Padding:      nsgocore.Symmetric(3, 4),
							CornerRadius: 999,
							BorderWidth:  1,
						},
						StyleFunc: func() nsgocore.Style {
							rightInset := nsgocore.Points(0)
							if spec.FreeformInsetRight != nil {
								rightInset = spec.FreeformInsetRight()
							}
							return nsgocore.Style{
								Right:       nsgocore.Pt(14 + rightInset),
								Background:  colors.Surface().Faded(0.92),
								BorderColor: colors.Border(),
								Shadows:     []nsgocore.BoxShadow{{Offset: nsgocore.Point{Y: 4}, Blur: 14, Color: nsgocore.RGBA(0, 0.14)}},
							}
						},
						Children: []nsgocore.Node{
							nsgocore.View{
								TestID: "gallery-freeform-arrange",
								Role:   nsgocore.RoleButton,
								Style: nsgocore.Style{
									Direction:      nsgocore.Row,
									AlignItems:     nsgocore.AlignCenter,
									JustifyContent: nsgocore.JustifyCenter,
									Gap:            5,
									Height:         nsgocore.Pt(26),
									Padding:        nsgocore.Symmetric(0, 8),
									CornerRadius:   999,
								},
								StyleFunc: func() nsgocore.Style {
									bg := nsgocore.Transparent
									if menuOpen.Get() {
										bg = colors.Hover()
									}
									return nsgocore.Style{
										Background: bg,
										Hover:      &nsgocore.Style{Background: colors.Hover()},
									}
								},
								OnPress: func(nsgocore.PressEvent) {
									searchOpen.Set(false)
									menuOpen.Set(!menuOpen.Get())
								},
								Children: []nsgocore.Node{
									icons.Node(icons.LayoutGrid, 13, colors.Text),
									nsgocore.Text{
										ContentFunc: func() string {
											return freeformHUDLabel(spec, "arrange", st.hudCam.Get().selectedCount)
										},
										MaxLines:  1,
										Style:     nsgocore.Style{FontSize: 11, FontWeight: ui.Medium},
										StyleFunc: appui.Colored(colors.Text),
									},
									icons.Node(icons.ChevronDown, 11, colors.Muted),
								},
							},
							nsgocore.View{
								Style: nsgocore.Style{
									Width:  nsgocore.Pt(1),
									Height: nsgocore.Pt(14),
									Margin: nsgocore.Symmetric(0, 3),
								},
								StyleFunc: func() nsgocore.Style {
									return nsgocore.Style{Background: colors.Border()}
								},
							},
							btn("gallery-freeform-zoom-out", icons.ZoomOut, func() {
								st.cam.ZoomAroundScreen(0.8, st.cam.vpW*0.5, st.cam.vpH*0.5, !animationsEnabled(cx, spec))
								st.markDirty()
							}),
							nsgocore.Text{
								ContentFunc: func() string {
									return fmt.Sprintf("%d%%", int(math.Round(st.hudCam.Get().zoom*100)))
								},
								MaxLines:  1,
								Style:     nsgocore.Style{MinWidth: nsgocore.Pt(42), FontSize: 11, FontWeight: ui.Medium, TextAlign: nsgocore.TextAlignCenter},
								StyleFunc: appui.Colored(colors.Text),
							},
							btn("gallery-freeform-zoom-in", icons.ZoomIn, func() {
								st.cam.ZoomAroundScreen(1.25, st.cam.vpW*0.5, st.cam.vpH*0.5, !animationsEnabled(cx, spec))
								st.markDirty()
							}),
							btn("gallery-freeform-reset", icons.RotateCcw, func() {
								if minX, minY, maxX, maxY, ok := st.scene.WorldBounds(); ok {
									st.cam.FitWorldBounds(minX, minY, maxX, maxY, 80, animationsEnabled(cx, spec))
								} else {
									st.cam.FitWorldBounds(0, 0, 0, 0, 80, animationsEnabled(cx, spec))
								}
								st.markDirty()
							}),
						},
					},
				},
			}
		},
	})

	_ = planMemo
	return nsgocore.View{
		PointerEvents: nsgocore.PointerEventsBoxNone,
		Style: nsgocore.Style{
			Position: nsgocore.Absolute,
			Top:      nsgocore.Pt(0),
			Left:     nsgocore.Pt(0),
			Right:    nsgocore.Pt(0),
			Bottom:   nsgocore.Pt(0),
			ZIndex:   2,
		},
		Children: children,
	}
}
