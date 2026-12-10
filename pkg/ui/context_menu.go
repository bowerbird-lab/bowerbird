package ui

import (
	"time"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

// UIStyle selects whether wrapped components render with NSGo's custom styled
// controls or the host operating system's native controls where available.
type UIStyle string

const (
	UIStyleDefault UIStyle = "default"
	UIStyleNative  UIStyle = "native"
)

var (
	contextMenuPopTransition = nsgocore.Transition{
		Duration:   150 * time.Millisecond,
		Easing:     nsgocore.EaseOut,
		Properties: nsgocore.TransitionOpacity | nsgocore.TransitionTransform,
	}
	contextMenuStartingStyle = nsgocore.Style{
		Opacity:   nsgocore.Alpha(0),
		Transform: nsgocore.Transform{Scale: 0.95, TranslateY: -4},
	}
	contextMenuEndingStyle = nsgocore.Style{
		Opacity:   nsgocore.Alpha(0),
		Transform: nsgocore.Transform{Scale: 0.97},
	}
)

// ContextMenuController manages a workspace-wide context menu that follows the
// app's unified UIStyle (custom NSGo menu or platform native popup menu).
type ContextMenuController struct {
	open  *nsgocore.Signal[bool]
	seq   *nsgocore.Signal[int]
	at    *nsgocore.Signal[nsgocore.Point]
	items *nsgocore.Signal[[]desktop.MenuItem]
}

// NewContextMenuController creates a reactive ContextMenuController bound to cx.
func NewContextMenuController(cx *nsgocore.Scope) *ContextMenuController {
	return &ContextMenuController{
		open:  nsgocore.NewSignal(cx, false),
		seq:   nsgocore.NewSignal(cx, 0),
		at:    nsgocore.NewSignal(cx, nsgocore.Point{}),
		items: nsgocore.NewSignalFunc[[]desktop.MenuItem](cx, nil, nil),
	}
}

// IsOpen reports whether the custom context menu overlay is currently open.
func (c *ContextMenuController) IsOpen() bool {
	return c != nil && c.open.Get()
}

// Close dismisses the custom context menu if open.
func (c *ContextMenuController) Close() {
	if c == nil {
		return
	}
	c.open.Set(false)
}

// Show presents items at the given surface point using either the native
// desktop popup menu or the custom NSGo menu overlay.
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

// ContextMenuHostOptions configures the root-mounted custom context menu host.
type ContextMenuHostOptions struct {
	Glass         func() bool
	MotionMode    func() MotionMode
	ReducedMotion func() bool
	BackLabel     func() string
}

// ContextMenuHost renders the custom context menu overlay controlled by ctrl.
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
		at := ctrl.at.Get()
		back := "Back"
		if opts.BackLabel != nil {
			if v := opts.BackLabel(); v != "" {
				back = v
			}
		}
		var presentation base.Presentation
		if IsMobileScope(cx) {
			presentation = base.PresentSheet
		}
		sheet := presentation == base.PresentSheet
		reduced := ResolveReducedMotion(cx, opts.MotionMode, opts.ReducedMotion)
		var starting, ending nsgocore.Style
		if !sheet && !reduced {
			starting = contextMenuStartingStyle
			ending = contextMenuEndingStyle
		}
		return base.Menu{
			TestID:       "app-context-menu",
			Open:         ctrl.IsOpen,
			Presentation: presentation,
			Placement:    nsgocore.PlaceBottom,
			Align:        nsgocore.AlignStart,
			Offset:       2,
			Margin:       8,
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{
					Position: nsgocore.Absolute,
					Left:     nsgocore.Pt(at.X),
					Top:      nsgocore.Pt(at.Y),
					Width:    nsgocore.Pt(0),
					Height:   nsgocore.Pt(0),
				}
			},
			PopupStyleFunc: contextMenuSurfaceStyleWithMotion(cx, sheet, opts.Glass, opts.MotionMode, opts.ReducedMotion),
			StartingStyle:  starting,
			EndingStyle:    ending,
			BackdropStyle:  contextMenuBackdropStyle(cx, sheet),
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

// ContextMenuSpec configures a declarative trigger-wrapped context menu that
// follows the unified UIStyle.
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

// ContextMenu wraps Trigger so secondary clicks present either a native desktop
// menu or a custom NSGo menu according to Style.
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
		colors := nsui.ColorsOf(cx)
		baseStyle := nsui.FinOf(cx).Menu().Over(nsgocore.Style{
			Padding:      nsgocore.All(4),
			MinWidth:     nsgocore.Pt(180),
			CornerRadius: nsui.RadiusControl + 2,
			BorderWidth:  1,
			Color:        colors.Text(),
		})
		if glass != nil && glass() {
			baseStyle = baseStyle.Merge(GlassPopoverStyle(cx, nsui.RadiusControl+2))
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
