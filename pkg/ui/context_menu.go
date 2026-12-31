package ui

import (
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	nsui "github.com/nsgo-dev/nsgo/ui"
	"github.com/owocc/bowerbird/shared/icons"
)

type UIStyle string

const (
	UIStyleDefault UIStyle = "default"
	UIStyleNative  UIStyle = "native"
)

var (
	contextMenuPopTransition = nsgocore.Transition{
		Duration:   180 * time.Millisecond,
		Easing:     nsgocore.Curve{X1: 0.16, Y1: 1, X2: 0.3, Y2: 1},
		Properties: nsgocore.TransitionOpacity | nsgocore.TransitionTransform,
	}
	contextMenuStartingStyle = nsgocore.Style{
		Opacity:         nsgocore.Alpha(0),
		TransformOrigin: PopupOrigin(nsgocore.PlaceBottom, nsgocore.AlignStart),
		Transform:       nsgocore.Transform{Scale: 0.90, TranslateY: -6},
	}
	contextMenuEndingStyle = nsgocore.Style{
		Opacity:         nsgocore.Alpha(0),
		TransformOrigin: PopupOrigin(nsgocore.PlaceBottom, nsgocore.AlignStart),
		Transform:       nsgocore.Transform{Scale: 0.94, TranslateY: -3},
	}
)

type ContextMenuController struct {
	open  *nsgocore.Signal[bool]
	seq   *nsgocore.Signal[int]
	at    *nsgocore.Signal[nsgocore.Point]
	items *nsgocore.Signal[[]desktop.MenuItem]
}

func NewContextMenuController(cx *nsgocore.Scope) *ContextMenuController {
	return &ContextMenuController{
		open:  nsgocore.NewSignal(cx, false),
		seq:   nsgocore.NewSignal(cx, 0),
		at:    nsgocore.NewSignal(cx, nsgocore.Point{}),
		items: nsgocore.NewSignalFunc[[]desktop.MenuItem](cx, nil, nil),
	}
}

func (c *ContextMenuController) IsOpen() bool {
	return c != nil && c.open.Get()
}

func (c *ContextMenuController) Close() {
	if c == nil {
		return
	}
	c.open.Set(false)
}

func (c *ContextMenuController) Show(cx *nsgocore.Scope, items []desktop.MenuItem, at nsgocore.Point, style UIStyle) {
	if len(items) == 0 || cx == nil {
		return
	}
	if style == UIStyleNative && cx.Env().Desktop() {
		c.Close()
		desktop.PopupMenu(cx, items, at, nil)
		return
	}
	if c == nil {
		return
	}
	c.items.Set(items)
	c.at.Set(at)
	c.seq.Set(c.seq.GetUntracked() + 1)
	c.open.Set(true)
}

type ContextMenuHostOptions struct {
	Glass         func() bool
	MotionMode    func() MotionMode
	ReducedMotion func() bool
	BackLabel     func() string
	CloseLabel    func() string
	Title         func() string
}

type mobileContextMenuPage struct {
	title string
	items []desktop.MenuItem
}

func ContextMenuHost(cx *nsgocore.Scope, ctrl *ContextMenuController, opts ContextMenuHostOptions) nsgocore.Node {
	if ctrl == nil {
		return nil
	}
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		_ = ctrl.seq.Get()
		items := ctrl.items.Get()
		if len(items) == 0 {
			return nil
		}
		back := "Back"
		if opts.BackLabel != nil {
			if v := opts.BackLabel(); v != "" {
				back = v
			}
		}
		if IsMobileScope(cx) {
			return renderMobileContextMenuSheet(cx, ctrl, items, back, opts)
		}
		at := ctrl.at.Get()
		reduced := ResolveReducedMotion(cx, opts.MotionMode, opts.ReducedMotion)
		var starting, ending nsgocore.Style
		if !reduced {
			starting = contextMenuStartingStyle
			ending = contextMenuEndingStyle
		}
		return base.Menu{
			TestID:         "app-context-menu",
			Open:           ctrl.IsOpen,
			Placement:      nsgocore.PlaceBottom,
			Align:          nsgocore.AlignStart,
			Offset:         2,
			Margin:         8,
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{
					Position: nsgocore.Absolute,
					Left:     nsgocore.Pt(at.X),
					Top:      nsgocore.Pt(at.Y),
					Width:    nsgocore.Pt(0),
					Height:   nsgocore.Pt(0),
				}
			},
			PopupStyleFunc: contextMenuSurfaceStyleWithMotion(cx, false, opts.Glass, opts.MotionMode, opts.ReducedMotion),
			StartingStyle:  starting,
			EndingStyle:    ending,
			BackdropStyle:  contextMenuBackdropStyle(cx, false),
			Trigger:        nsgocore.View{},
			Children:       buildContextMenuNodes(items, back),
			OnOpenChange: func(open bool, _ base.Reason) {
				if !open {
					ctrl.Close()
				}
			},
		}
	})
}

func renderMobileContextMenuSheet(
	cx *nsgocore.Scope,
	ctrl *ContextMenuController,
	rootItems []desktop.MenuItem,
	backLabel string,
	opts ContextMenuHostOptions,
) nsgocore.Node {
	return nsgocore.Show{
		When: ctrl.IsOpen,
		Then: func(cx *nsgocore.Scope) nsgocore.Node {
			stack := nsgocore.NewSignalFunc[[]mobileContextMenuPage](cx, nil, nil)
			popSubmenu := func() {
				cur := stack.GetUntracked()
				if len(cur) > 0 {
					stack.Set(cur[:len(cur)-1])
				}
			}
			backHandler := BindBack(cx, BackHandlerSpec{
				Takes: ctrl.IsOpen,
				OnBack: func() bool {
					if !ctrl.IsOpen() {
						return false
					}
					if cur := stack.GetUntracked(); len(cur) > 0 {
						stack.Set(cur[:len(cur)-1])
						return true
					}
					ctrl.Close()
					return true
				},
			})

			return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				curStack := stack.Get()
				curItems := rootItems
				title := ""
				if opts.Title != nil {
					title = opts.Title()
				}
				var titleLeading nsgocore.Node
				if len(curStack) > 0 {
					top := curStack[len(curStack)-1]
					curItems = top.items
					title = top.title
					titleLeading = BottomSheetIconButton(cx, "app-context-menu-back", backLabel, icons.ChevronLeft, 16, popSubmenu)
				}
				closeLabel := "Close"
				if opts.CloseLabel != nil {
					if v := opts.CloseLabel(); v != "" {
						closeLabel = v
					}
				}

				rows := buildMobileContextMenuRows(cx, curItems, func(subTitle string, subItems []desktop.MenuItem) {
					next := append(append([]mobileContextMenuPage(nil), stack.GetUntracked()...), mobileContextMenuPage{
						title: subTitle,
						items: subItems,
					})
					stack.Set(next)
				}, ctrl.Close)

				return BottomSheet(cx, BottomSheetSpec{
					LayerTestID:    "app-context-menu-layer",
					BackdropTestID: "app-context-menu-backdrop",
					SheetTestID:    "app-context-menu",
					CloseTestID:    "app-context-menu-close",
					ScrollTestID:   "app-context-menu-scroll",
					Title:          title,
					TitleLeading:   titleLeading,
					ShowClose:      true,
					CloseLabel:     closeLabel,
					ZIndex:         50,
					CornerRadius:   34,
					MaxHeightPct:   65,
					BodyMaxHeight:  380,
					BodyPadding:    nsgocore.Edges{Top: 2, Left: 12, Right: 12, Bottom: 12},
					BodyGap:        2,
					Back:           &backHandler,
					OnClose:        ctrl.Close,
					Children:       rows,
				})
			})
		},
	}
}

func buildMobileContextMenuRows(
	cx *nsgocore.Scope,
	items []desktop.MenuItem,
	onOpenSubmenu func(title string, items []desktop.MenuItem),
	onClose func(),
) []nsgocore.Node {
	colors := nsui.ColorsOf(cx)
	p := resolveBottomSheetPalette(colors)
	rows := make([]nsgocore.Node, 0, len(items))
	pendingSep := false

	for idx, raw := range items {
		item := raw
		if item.Separator {
			if len(rows) > 0 {
				pendingSep = true
			}
			continue
		}
		if pendingSep {
			rows = append(rows, nsgocore.View{
				Style: nsgocore.Style{
					Height:     nsgocore.Pt(0.5),
					Background: p.borderSubtle,
					Margin:     nsgocore.Symmetric(4, 10),
				},
			})
			pendingSep = false
		}

		isSubmenu := len(item.Items) > 0
		rowKids := make([]nsgocore.Node, 0, 4)
		if item.Icon.SVG != nil {
			rowKids = append(rowKids, nsgocore.Icon{
				SVG: item.Icon.SVG,
				Style: nsgocore.Style{
					Width:      nsgocore.Pt(16),
					Height:     nsgocore.Pt(16),
					Color:      p.fg1,
					FlexShrink: nsgocore.NoShrink,
				},
			})
		} else if item.Checked {
			rowKids = append(rowKids, icons.Static(icons.Check(), 16, colors.Accent()))
		}

		rowKids = append(rowKids, nsgocore.Text{
			Content:  item.Label,
			MaxLines: 1,
			Style: nsgocore.Style{
				FontSize:   15,
				FontWeight: nsui.Medium,
				Color:      p.fg1,
				FlexGrow:   1,
				MinWidth:   nsgocore.Pt(0),
			},
		})

		if item.Checked && item.Icon.SVG != nil {
			rowKids = append(rowKids, icons.Static(icons.Check(), 15, colors.Accent()))
		}
		if isSubmenu {
			rowKids = append(rowKids, icons.Static(icons.ChevronRight(), 16, p.fg3))
		}

		rowStyle := nsgocore.Style{
			Direction:    nsgocore.Row,
			AlignItems:   nsgocore.AlignCenter,
			Gap:          10,
			MinHeight:    nsgocore.Pt(44),
			Padding:      nsgocore.Symmetric(10, 12),
			CornerRadius: 14,
			Background:   nsgocore.Transparent,
		}
		var onPress func(nsgocore.PressEvent)
		if item.Disabled {
			rowStyle.Opacity = nsgocore.Alpha(0.42)
		} else {
			rowStyle.Pressed = &nsgocore.Style{Background: p.rowHover}
			onPress = func(nsgocore.PressEvent) {
				if isSubmenu {
					if onOpenSubmenu != nil {
						onOpenSubmenu(item.Label, item.Items)
					}
					return
				}
				if onClose != nil {
					onClose()
				}
				if item.OnSelect != nil {
					item.OnSelect()
				}
			}
		}

		rows = append(rows, nsgocore.View{
			TestID:   fmt.Sprintf("app-context-menu-item-%d", idx),
			Label:    item.Label,
			Role:     nsgocore.RoleButton,
			Style:    rowStyle,
			OnPress:  onPress,
			Children: rowKids,
		})
	}
	return rows
}

type ContextMenuSpec struct {
	TestID        string
	Style         func() UIStyle
	Glass         func() bool
	MotionMode    func() MotionMode
	ReducedMotion func() bool
	Presentation  base.Presentation
	BackLabel     string
	Items         func() []desktop.MenuItem
	Trigger       nsgocore.Node
	ViewStyle     nsgocore.Style
}

func ContextMenu(cx *nsgocore.Scope, spec ContextMenuSpec) nsgocore.Node {
	ctrl := NewContextMenuController(cx)
	openAt := func(at nsgocore.Point) {
		if spec.Items == nil {
			return
		}
		items := spec.Items()
		if len(items) == 0 {
			return
		}
		style := UIStyleDefault
		if spec.Style != nil {
			style = spec.Style()
		}
		ctrl.Show(cx, items, at, style)
	}
	return nsgocore.Group{
		nsgocore.View{
			TestID: spec.TestID,
			Style:  spec.ViewStyle,
			OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
				openAt(ev.PagePosition)
			},
			Children: []nsgocore.Node{spec.Trigger},
		},
		ContextMenuHost(cx, ctrl, ContextMenuHostOptions{
			Glass:         spec.Glass,
			MotionMode:    spec.MotionMode,
			ReducedMotion: spec.ReducedMotion,
			BackLabel:     func() string { return spec.BackLabel },
		}),
	}
}

func contextMenuSurfaceStyle(cx *nsgocore.Scope, sheet bool, glass func() bool, reducedMotion func() bool) func() nsgocore.Style {
	return contextMenuSurfaceStyleWithMotion(cx, sheet, glass, nil, reducedMotion)
}

func contextMenuSurfaceStyleWithMotion(cx *nsgocore.Scope, sheet bool, glass func() bool, motion func() MotionMode, reducedMotion func() bool) func() nsgocore.Style {
	if sheet {
		safe := nsgocore.Untracked(cx, cx.Env().SafeArea)
		return func() nsgocore.Style {
			colors := nsui.ColorsOf(cx)
			return nsgocore.Style{
				Background:   colors.Surface(),
				CornerRadius: 14,
				Padding: nsgocore.Edges{
					Top:    8,
					Bottom: 8 + safe.Bottom,
					Left:   safe.Left,
					Right:  safe.Right,
				},
			}
		}
	}
	return func() nsgocore.Style {
		baseStyle := OverlayMenuStyle(cx, 10).Merge(nsgocore.Style{
			Padding:  nsgocore.All(4),
			MinWidth: nsgocore.Pt(180),
		})
		if glass != nil && glass() {
			baseStyle = baseStyle.Merge(GlassPopoverStyle(cx, 10))
		}
		if !ResolveReducedMotion(cx, motion, reducedMotion) {
			baseStyle.Transition = contextMenuPopTransition
		}
		return baseStyle
	}
}

func contextMenuBackdropStyle(cx *nsgocore.Scope, sheet bool) nsgocore.Style {
	if !sheet {
		return nsgocore.Style{}
	}
	return nsgocore.Style{Background: nsui.Alpha(nsui.ColorsOf(cx).Text(), 0.25)}
}

func buildContextMenuNodes(items []desktop.MenuItem, backLabel string) []nsgocore.Node {
	nodes := make([]nsgocore.Node, 0, len(items))
	for _, it := range items {
		item := it
		if item.Separator {
			nodes = append(nodes, nsui.MenuSeparator{})
			continue
		}
		var iconFn func() *nsgocore.SVG
		if item.Icon.SVG != nil {
			svg := item.Icon.SVG
			iconFn = func() *nsgocore.SVG { return svg }
		}
		var disabledFn func() bool
		if item.Disabled {
			disabledFn = func() bool { return true }
		}
		if len(item.Items) > 0 {
			nodes = append(nodes, nsui.Submenu{
				Text:     item.Label,
				Icon:     iconFn,
				Back:     backLabel,
				Disabled: disabledFn,
				Children: buildContextMenuNodes(item.Items, backLabel),
			})
			continue
		}
		var checkedFn func() bool
		if item.Checkable || item.Checked || item.Radio {
			checked := item.Checked
			checkedFn = func() bool { return checked }
		}
		nodes = append(nodes, nsui.MenuItem{
			Text:     item.Label,
			Icon:     iconFn,
			Shortcut: item.Shortcut,
			Checked:  checkedFn,
			Disabled: disabledFn,
			OnSelect: item.OnSelect,
		})
	}
	return nodes
}
