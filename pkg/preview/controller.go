package preview

import (
	"math"
	"strings"
	"sync"
	"time"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

type Controller struct {
	mu       sync.RWMutex
	opts     Options
	state    ViewportState
	stateSig *nsgocore.Signal[ViewportState]
	ref      *nsgocore.Ref

	dragStartPos    nsgocore.Point
	dragStartOffset nsgocore.Point
	dragButton      nsgocore.MouseButton
	panMode         uint8

	pinchBaseZoom    float64
	rotationBase     float64
	panBaseOffset    nsgocore.Point
	lastItemKey      string
	lastTapAt        time.Time
	lastTapPos       nsgocore.Point
	suppressTapUntil time.Time
	swipeActive      bool
	swipeLastTX      float64
	swipeLastTY      float64

	nextSubID    uint64
	subs         map[uint64]func(ViewportState)
	inputHandler *InputHandler
}

func NewController(cx *nsgocore.Scope, opts Options) *Controller {
	o := opts.withDefaults()
	c := &Controller{
		opts: o,
		ref:  &nsgocore.Ref{},
		state: ViewportState{
			StageWidth:     float64(o.DefaultStageSize.Width),
			StageHeight:    float64(o.DefaultStageSize.Height),
			Zoom:           1.0,
			FitScale:       1.0,
			EffectiveScale: 1.0,
			Cursor:         nsgocore.CursorDefault,
		},
	}
	c.recomputeLocked()
	if cx != nil {
		c.stateSig = nsgocore.NewSignalFunc(cx, c.state, equalViewportState)
	}
	return c
}

func (c *Controller) Ref() *nsgocore.Ref {
	if c == nil {
		return nil
	}
	return c.ref
}

func (c *Controller) Focus() {
	if c != nil && c.ref != nil {
		c.ref.Focus()
	}
}

func (c *Controller) State() ViewportState {
	if c == nil {
		return ViewportState{Zoom: 1.0, FitScale: 1.0, EffectiveScale: 1.0}
	}
	if c.stateSig != nil {
		return c.stateSig.Get()
	}
	return c.StateUntracked()
}

func (c *Controller) StateUntracked() ViewportState {
	if c == nil {
		return ViewportState{Zoom: 1.0, FitScale: 1.0, EffectiveScale: 1.0}
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.state
}

func (c *Controller) Subscribe(fn func(ViewportState)) func() {
	if c == nil || fn == nil {
		return func() {}
	}
	c.mu.Lock()
	if c.subs == nil {
		c.subs = make(map[uint64]func(ViewportState))
	}
	c.nextSubID++
	id := c.nextSubID
	c.subs[id] = fn
	c.mu.Unlock()
	return func() {
		c.mu.Lock()
		delete(c.subs, id)
		c.mu.Unlock()
	}
}

func (c *Controller) SetInputHandler(h *InputHandler) func() {
	if c == nil {
		return func() {}
	}
	c.mu.Lock()
	c.inputHandler = h
	c.mu.Unlock()
	return func() {
		c.mu.Lock()
		if c.inputHandler == h {
			c.inputHandler = nil
		}
		c.mu.Unlock()
	}
}

func (c *Controller) currentInputHandler() *InputHandler {
	if c == nil {
		return nil
	}
	c.mu.RLock()
	h := c.inputHandler
	c.mu.RUnlock()
	return h
}

func (c *Controller) SetOptions(opts Options) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.opts = opts.withDefaults()
	c.recomputeLocked()
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

func (c *Controller) SetStageSize(w, h float64) {
	if c == nil || w < 32 || h < 32 {
		return
	}
	c.mu.Lock()
	if math.Abs(w-c.state.StageWidth) < 0.5 && math.Abs(h-c.state.StageHeight) < 0.5 {
		c.mu.Unlock()
		return
	}
	c.state.StageWidth = w
	c.state.StageHeight = h
	c.recomputeLocked()
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

func (c *Controller) SetNaturalSize(w, h float64) {
	if c == nil {
		return
	}
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	c.mu.Lock()
	if math.Abs(w-c.state.NaturalWidth) < 0.5 && math.Abs(h-c.state.NaturalHeight) < 0.5 {
		c.mu.Unlock()
		return
	}
	c.state.NaturalWidth = w
	c.state.NaturalHeight = h
	c.recomputeLocked()
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

func (c *Controller) SetZoomable(zoomable bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.state.Zoomable == zoomable {
		c.mu.Unlock()
		return
	}
	c.state.Zoomable = zoomable
	if !zoomable {
		c.state.Zoom = 1.0
		c.state.OffsetX = 0
		c.state.OffsetY = 0
		c.state.Rotation = 0
		c.state.Dragging = false
		c.state.Pinching = false
		c.panMode = 0
	}
	c.recomputeLocked()
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

func (c *Controller) ConfigureForItem(zoomable bool, natW, natH float64) {
	if c == nil {
		return
	}
	if natW < 0 {
		natW = 0
	}
	if natH < 0 {
		natH = 0
	}
	c.mu.Lock()
	c.state.Zoomable = zoomable
	c.state.NaturalWidth = natW
	c.state.NaturalHeight = natH
	c.state.Zoom = 1.0
	c.state.OffsetX = 0
	c.state.OffsetY = 0
	c.state.Rotation = 0
	c.state.Dragging = false
	c.state.Pinching = false
	c.panMode = 0
	c.panMode = 0
	c.recomputeLocked()
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

func (c *Controller) SetZoom(zoom float64) {
	if c == nil {
		return
	}
	c.mu.RLock()
	cx := c.state.StageWidth / 2
	cy := c.state.StageHeight / 2
	c.mu.RUnlock()
	c.ZoomAt(zoom, cx, cy)
}

func (c *Controller) ZoomAt(zoom, anchorX, anchorY float64) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if !c.state.Zoomable {
		c.mu.Unlock()
		return
	}
	oldZoom := c.state.Zoom
	if oldZoom <= 0 {
		oldZoom = 1.0
	}
	newZoom := clampFloat(zoom, c.opts.MinZoom, c.opts.MaxZoom, 1.0)
	if math.Abs(newZoom-oldZoom) < 1e-6 {
		c.mu.Unlock()
		return
	}
	ratio := newZoom / oldZoom
	cx := c.state.StageWidth / 2
	cy := c.state.StageHeight / 2
	c.state.OffsetX = anchorX - cx - (anchorX-cx-c.state.OffsetX)*ratio
	c.state.OffsetY = anchorY - cy - (anchorY-cy-c.state.OffsetY)*ratio
	c.state.Zoom = newZoom
	c.recomputeLocked()
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

func (c *Controller) ZoomBy(factor float64) {
	if c == nil || factor <= 0 {
		return
	}
	st := c.StateUntracked()
	c.ZoomAt(st.Zoom*factor, st.StageWidth/2, st.StageHeight/2)
}

func (c *Controller) ZoomByAt(factor, anchorX, anchorY float64) {
	if c == nil || factor <= 0 {
		return
	}
	st := c.StateUntracked()
	c.ZoomAt(st.Zoom*factor, anchorX, anchorY)
}

func (c *Controller) ZoomIn() {
	st := c.StateUntracked()
	c.SetZoom(st.Zoom + c.optsCopy().ZoomStep)
}

func (c *Controller) ZoomOut() {
	st := c.StateUntracked()
	c.SetZoom(st.Zoom - c.optsCopy().ZoomStep)
}

func (c *Controller) ZoomToActual() {
	c.mu.RLock()
	fit := c.state.FitScale
	cx := c.state.StageWidth / 2
	cy := c.state.StageHeight / 2
	c.mu.RUnlock()
	if fit <= 0 {
		fit = 1.0
	}
	c.ZoomAt(1.0/fit, cx, cy)
}

func (c *Controller) PanBy(dx, dy float64) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if !c.state.Zoomable {
		c.mu.Unlock()
		return
	}
	c.state.OffsetX += dx
	c.state.OffsetY += dy
	c.recomputeLocked()
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

func (c *Controller) SetOffset(x, y float64) {
	if c == nil {
		return
	}
	c.mu.Lock()
	if !c.state.Zoomable {
		c.mu.Unlock()
		return
	}
	c.state.OffsetX = x
	c.state.OffsetY = y
	c.recomputeLocked()
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

func (c *Controller) Reset() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.state.Zoom = 1.0
	c.state.OffsetX = 0
	c.state.OffsetY = 0
	c.state.Rotation = 0
	c.state.Dragging = false
	c.state.Pinching = false
	c.panMode = 0
	c.panMode = 0
	c.recomputeLocked()
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

func (c *Controller) HandleLayout(b nsgocore.Bounds) {
	c.SetStageSize(float64(b.Size.Width), float64(b.Size.Height))
}

func (c *Controller) HandleFocus() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.state.Focused {
		c.mu.Unlock()
		return
	}
	c.state.Focused = true
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

func (c *Controller) HandleBlur() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.state.Focused = false
	c.state.SpaceHeld = false
	c.state.Dragging = false
	c.panMode = 0
	c.state.Modifiers = nsgocore.Modifiers{}
	c.recomputeLocked()
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

func (c *Controller) HandleMouseEnter(ev nsgocore.MouseEvent) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.state.PointerInside = true
	c.state.PointerX = float64(ev.Position.X)
	c.state.PointerY = float64(ev.Position.Y)
	c.state.Modifiers = ev.Modifiers
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

func (c *Controller) HandleMouseLeave(ev nsgocore.MouseEvent) {
	if c == nil {
		return
	}
	if h := c.currentInputHandler(); h != nil && h.OnMouseLeave != nil && h.OnMouseLeave(ev) {
		return
	}
	c.mu.Lock()
	c.state.PointerInside = false
	c.state.PointerX = float64(ev.Position.X)
	c.state.PointerY = float64(ev.Position.Y)
	c.state.Modifiers = ev.Modifiers
	if ev.PressedButton == nsgocore.MouseButtonNone {
		c.state.Dragging = false
		c.panMode = 0
	}
	c.recomputeLocked()
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

func (c *Controller) HandleMouseDown(ev nsgocore.MouseButtonEvent) {
	if c == nil {
		return
	}
	if c.optsCopy().AutoFocus && c.ref != nil {
		c.ref.Focus()
	}
	if h := c.currentInputHandler(); h != nil && h.OnMouseDown != nil && h.OnMouseDown(ev) {
		return
	}
	c.mu.Lock()
	c.state.PointerInside = true
	c.state.PointerX = float64(ev.Position.X)
	c.state.PointerY = float64(ev.Position.Y)
	c.state.Modifiers = ev.Modifiers

	if c.state.Zoomable && ev.Button == nsgocore.MouseButtonLeft && ev.Clicks >= 2 && c.opts.DoubleClickZoom > 0 {
		target := c.opts.DoubleClickZoom
		if math.Abs(c.state.Zoom-1.0) > 0.05 {
			c.state.Zoom = 1.0
			c.state.OffsetX = 0
			c.state.OffsetY = 0
		} else {
			oldZoom := c.state.Zoom
			if oldZoom <= 0 {
				oldZoom = 1.0
			}
			newZoom := clampFloat(target, c.opts.MinZoom, c.opts.MaxZoom, 1.0)
			ratio := newZoom / oldZoom
			cx := c.state.StageWidth / 2
			cy := c.state.StageHeight / 2
			c.state.OffsetX = float64(ev.Position.X) - cx - (float64(ev.Position.X)-cx-c.state.OffsetX)*ratio
			c.state.OffsetY = float64(ev.Position.Y) - cy - (float64(ev.Position.Y)-cy-c.state.OffsetY)*ratio
			c.state.Zoom = newZoom
		}
		c.state.Dragging = false
		c.lastTapAt = time.Time{}
		c.suppressTapUntil = time.Now().Add(220 * time.Millisecond)
		c.recomputeLocked()
		next, subs := c.snapshotLocked()
		c.mu.Unlock()
		c.publish(next, subs)
		return
	}

	canDrag := c.state.Zoomable && (ev.Button == nsgocore.MouseButtonMiddle ||
		(ev.Button == nsgocore.MouseButtonLeft && (c.state.CanPan || c.state.SpaceHeld || c.opts.PanWithoutZoom)))
	if canDrag {
		c.state.Dragging = true
		c.panMode = 1
		c.dragButton = ev.Button
		c.dragStartPos = ev.Position
		c.dragStartOffset = nsgocore.Point{
			X: nsgocore.Points(c.state.OffsetX),
			Y: nsgocore.Points(c.state.OffsetY),
		}
	}
	c.recomputeLocked()
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

func (c *Controller) HandleMouseMove(ev nsgocore.MouseEvent) {
	if c == nil {
		return
	}
	if h := c.currentInputHandler(); h != nil && h.OnMouseMove != nil && h.OnMouseMove(ev) {
		return
	}
	c.mu.Lock()
	c.state.PointerInside = true
	c.state.PointerX = float64(ev.Position.X)
	c.state.PointerY = float64(ev.Position.Y)
	c.state.Modifiers = ev.Modifiers

	if c.state.Dragging && c.panMode == 1 {
		if ev.PressedButton == nsgocore.MouseButtonNone {
			c.state.Dragging = false
			c.panMode = 0
		} else {
			dx := float64(ev.Position.X - c.dragStartPos.X)
			dy := float64(ev.Position.Y - c.dragStartPos.Y)
			c.state.OffsetX = float64(c.dragStartOffset.X) + dx
			c.state.OffsetY = float64(c.dragStartOffset.Y) + dy
		}
	}
	c.recomputeLocked()
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

func (c *Controller) HandleMouseUp(ev nsgocore.MouseButtonEvent) {
	if c == nil {
		return
	}
	if h := c.currentInputHandler(); h != nil && h.OnMouseUp != nil && h.OnMouseUp(ev) {
		return
	}
	c.mu.Lock()
	c.state.PointerX = float64(ev.Position.X)
	c.state.PointerY = float64(ev.Position.Y)
	c.state.Modifiers = ev.Modifiers
	if c.state.Dragging && c.panMode == 1 && (ev.Button == c.dragButton || ev.Clicks == 0) {
		c.state.Dragging = false
		c.panMode = 0
		c.dragButton = nsgocore.MouseButtonNone
	}
	c.recomputeLocked()
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

func (c *Controller) HandleWheel(ev nsgocore.WheelEvent) {
	if c == nil {
		return
	}
	if h := c.currentInputHandler(); h != nil && h.OnWheel != nil && h.OnWheel(ev) {
		return
	}
	c.mu.Lock()
	c.state.PointerInside = true
	c.state.PointerX = float64(ev.Position.X)
	c.state.PointerY = float64(ev.Position.Y)
	c.state.Modifiers = ev.Modifiers

	if !c.state.Zoomable {
		next, subs := c.snapshotLocked()
		c.mu.Unlock()
		c.publish(next, subs)
		return
	}

	modZoom := ev.Modifiers.Platform || ev.Modifiers.Control
	shouldZoom := modZoom || (!ev.Touchpad && c.opts.WheelMode == WheelZoom)
	if shouldZoom {
		dy := float64(ev.Delta.Y)
		if dy == 0 && ev.Modifiers.Shift {
			dy = float64(ev.Delta.X)
		}
		if dy != 0 {
			factor := math.Exp(dy * c.opts.WheelSensitivity)
			oldZoom := c.state.Zoom
			if oldZoom <= 0 {
				oldZoom = 1.0
			}
			newZoom := clampFloat(oldZoom*factor, c.opts.MinZoom, c.opts.MaxZoom, 1.0)
			ratio := newZoom / oldZoom
			cx := c.state.StageWidth / 2
			cy := c.state.StageHeight / 2
			c.state.OffsetX = float64(ev.Position.X) - cx - (float64(ev.Position.X)-cx-c.state.OffsetX)*ratio
			c.state.OffsetY = float64(ev.Position.Y) - cy - (float64(ev.Position.Y)-cy-c.state.OffsetY)*ratio
			c.state.Zoom = newZoom
		}
	} else if c.state.CanPan || c.opts.PanWithoutZoom || !ev.Touchpad {
		c.state.OffsetX += float64(ev.Delta.X)
		c.state.OffsetY += float64(ev.Delta.Y)
	}

	c.recomputeLocked()
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

func (c *Controller) HandlePinch(ev nsgocore.GestureEvent) {
	if c == nil {
		return
	}
	if h := c.currentInputHandler(); h != nil && h.OnPinch != nil && h.OnPinch(ev) {
		return
	}
	c.mu.Lock()
	c.state.PointerX = float64(ev.Position.X)
	c.state.PointerY = float64(ev.Position.Y)
	if !c.state.Zoomable {
		c.state.Pinching = false
		next, subs := c.snapshotLocked()
		c.mu.Unlock()
		c.publish(next, subs)
		return
	}

	switch ev.Phase {
	case nsgocore.GestureBegan:
		c.state.Pinching = true
		c.pinchBaseZoom = c.state.Zoom
		if c.pinchBaseZoom <= 0 {
			c.pinchBaseZoom = 1.0
		}
	case nsgocore.GestureChanged:
		if !c.state.Pinching || c.pinchBaseZoom <= 0 {
			c.state.Pinching = true
			c.pinchBaseZoom = c.state.Zoom
			if c.pinchBaseZoom <= 0 {
				c.pinchBaseZoom = 1.0
			}
		}
		if ev.Value > 0 {
			oldZoom := c.state.Zoom
			if oldZoom <= 0 {
				oldZoom = 1.0
			}
			newZoom := clampFloat(c.pinchBaseZoom*float64(ev.Value), c.opts.MinZoom, c.opts.MaxZoom, 1.0)
			ratio := newZoom / oldZoom
			cx := c.state.StageWidth / 2
			cy := c.state.StageHeight / 2
			c.state.OffsetX = float64(ev.Position.X) - cx - (float64(ev.Position.X)-cx-c.state.OffsetX)*ratio
			c.state.OffsetY = float64(ev.Position.Y) - cy - (float64(ev.Position.Y)-cy-c.state.OffsetY)*ratio
			c.state.Zoom = newZoom
		}
	case nsgocore.GestureEnded, nsgocore.GestureCancelled:
		c.state.Pinching = false
		c.suppressTapUntil = time.Now().Add(160 * time.Millisecond)
	}

	c.recomputeLocked()
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

func (c *Controller) HandlePan(ev nsgocore.PanEvent) {
	if c == nil {
		return
	}
	if h := c.currentInputHandler(); h != nil && h.OnPan != nil && h.OnPan(ev) {
		return
	}
	c.mu.Lock()
	c.state.PointerX = float64(ev.Position.X)
	c.state.PointerY = float64(ev.Position.Y)
	if c.panMode == 1 {
		c.mu.Unlock()
		return
	}
	if !c.state.Zoomable || (!c.state.CanPan && !c.opts.PanWithoutZoom && !c.state.SpaceHeld) {
		var navDelta int
		if c.opts.EnableSwipeNav && c.opts.OnNavigate != nil && !c.state.Pinching {
			switch ev.Phase {
			case nsgocore.GestureBegan:
				c.swipeActive = true
				c.swipeLastTX = float64(ev.Translation.X)
				c.swipeLastTY = float64(ev.Translation.Y)
			case nsgocore.GestureChanged:
				if c.swipeActive {
					c.swipeLastTX = float64(ev.Translation.X)
					c.swipeLastTY = float64(ev.Translation.Y)
				}
			case nsgocore.GestureEnded:
				if c.swipeActive {
					tx := float64(ev.Translation.X)
					ty := float64(ev.Translation.Y)
					if tx == 0 && ty == 0 {
						tx = c.swipeLastTX
						ty = c.swipeLastTY
					}
					vx := float64(ev.Velocity.X)
					absTX := math.Abs(tx)
					absTY := math.Abs(ty)
					if absTX >= 48 && absTX > absTY*1.2 || (math.Abs(vx) >= 360 && absTX > absTY) {
						if tx > 0 || (tx == 0 && vx > 0) {
							navDelta = -1
						} else {
							navDelta = 1
						}
					}
					c.swipeActive = false
					c.swipeLastTX = 0
					c.swipeLastTY = 0
					c.suppressTapUntil = time.Now().Add(140 * time.Millisecond)
				}
			case nsgocore.GestureCancelled:
				c.swipeActive = false
				c.swipeLastTX = 0
				c.swipeLastTY = 0
				c.suppressTapUntil = time.Now().Add(140 * time.Millisecond)
			}
		}
		onNav := c.opts.OnNavigate
		c.state.Dragging = false
		c.panMode = 0
		next, subs := c.snapshotLocked()
		c.mu.Unlock()
		c.publish(next, subs)
		if navDelta != 0 && onNav != nil {
			onNav(navDelta)
		}
		return
	}

	c.swipeActive = false
	switch ev.Phase {
	case nsgocore.GestureBegan:
		c.state.Dragging = true
		c.panMode = 2
		c.panBaseOffset = nsgocore.Point{
			X: nsgocore.Points(c.state.OffsetX),
			Y: nsgocore.Points(c.state.OffsetY),
		}
	case nsgocore.GestureChanged:
		if !c.state.Dragging || c.panMode != 2 {
			c.state.Dragging = true
			c.panMode = 2
			c.panBaseOffset = nsgocore.Point{
				X: nsgocore.Points(c.state.OffsetX),
				Y: nsgocore.Points(c.state.OffsetY),
			}
		}
		c.state.OffsetX = float64(c.panBaseOffset.X + ev.Translation.X)
		c.state.OffsetY = float64(c.panBaseOffset.Y + ev.Translation.Y)
	case nsgocore.GestureEnded, nsgocore.GestureCancelled:
		if c.panMode == 2 {
			c.state.Dragging = false
			c.panMode = 0
			c.suppressTapUntil = time.Now().Add(120 * time.Millisecond)
		}
	}

	c.recomputeLocked()
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

func (c *Controller) HasOnTap() bool {
	if c == nil {
		return false
	}
	c.mu.RLock()
	has := c.opts.OnTap != nil
	c.mu.RUnlock()
	return has
}

func (c *Controller) HandlePress(ev nsgocore.PressEvent) {
	if c == nil {
		return
	}
	now := time.Now()
	c.mu.Lock()
	if !c.suppressTapUntil.IsZero() && now.Before(c.suppressTapUntil) {
		c.mu.Unlock()
		return
	}
	isDoubleTap := ev.Clicks >= 2
	if !isDoubleTap && !c.lastTapAt.IsZero() && now.Sub(c.lastTapAt) <= 300*time.Millisecond {
		dx := float64(ev.Position.X - c.lastTapPos.X)
		dy := float64(ev.Position.Y - c.lastTapPos.Y)
		if math.Hypot(dx, dy) <= 32 {
			isDoubleTap = true
		}
	}
	if isDoubleTap && c.state.Zoomable && c.opts.DoubleClickZoom > 0 {
		target := c.opts.DoubleClickZoom
		if math.Abs(c.state.Zoom-1.0) > 0.05 {
			c.state.Zoom = 1.0
			c.state.OffsetX = 0
			c.state.OffsetY = 0
		} else {
			oldZoom := c.state.Zoom
			if oldZoom <= 0 {
				oldZoom = 1.0
			}
			newZoom := clampFloat(target, c.opts.MinZoom, c.opts.MaxZoom, 1.0)
			ratio := newZoom / oldZoom
			cx := c.state.StageWidth / 2
			cy := c.state.StageHeight / 2
			c.state.OffsetX = float64(ev.Position.X) - cx - (float64(ev.Position.X)-cx-c.state.OffsetX)*ratio
			c.state.OffsetY = float64(ev.Position.Y) - cy - (float64(ev.Position.Y)-cy-c.state.OffsetY)*ratio
			c.state.Zoom = newZoom
		}
		c.state.Dragging = false
		c.lastTapAt = time.Time{}
		c.suppressTapUntil = time.Now().Add(220 * time.Millisecond)
		c.recomputeLocked()
		next, subs := c.snapshotLocked()
		c.mu.Unlock()
		c.publish(next, subs)
		return
	}
	c.lastTapAt = now
	c.lastTapPos = ev.Position
	onTap := c.opts.OnTap
	c.mu.Unlock()
	if onTap != nil {
		onTap(ev)
	}
}

func (c *Controller) HandleRotation(ev nsgocore.GestureEvent) {
	if c == nil {
		return
	}
	if h := c.currentInputHandler(); h != nil && h.OnRotation != nil && h.OnRotation(ev) {
		return
	}
	c.mu.Lock()
	if !c.opts.AllowRotate || !c.state.Zoomable {
		c.mu.Unlock()
		return
	}
	switch ev.Phase {
	case nsgocore.GestureBegan:
		c.rotationBase = c.state.Rotation
	case nsgocore.GestureChanged:
		c.state.Rotation = c.rotationBase + float64(ev.Value)
	}
	c.recomputeLocked()
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

func (c *Controller) HandleKeyDown(ev nsgocore.KeyEvent) bool {
	if c == nil {
		return false
	}
	opts := c.optsCopy()
	if opts.OnKeyDown != nil && opts.OnKeyDown(ev) {
		return true
	}

	key := strings.ToLower(strings.TrimSpace(ev.Key))
	c.mu.Lock()
	c.state.Modifiers = ev.Modifiers
	zoomable := c.state.Zoomable
	canPan := c.state.CanPan
	zoom := c.state.Zoom
	fit := c.state.FitScale
	cx := c.state.StageWidth / 2
	cy := c.state.StageHeight / 2

	if key == "space" && opts.EnableSpacePan && zoomable {
		c.state.SpaceHeld = true
		c.recomputeLocked()
		next, subs := c.snapshotLocked()
		c.mu.Unlock()
		c.publish(next, subs)
		return true
	}
	c.mu.Unlock()

	if key == "escape" && opts.OnDismiss != nil {
		opts.OnDismiss()
		return true
	}

	if zoomable && !ev.Modifiers.Alt && !ev.Modifiers.Platform && !ev.Modifiers.Control {
		switch key {
		case "=", "+":
			c.ZoomIn()
			return true
		case "-", "_":
			c.ZoomOut()
			return true
		case "0":
			c.Reset()
			return true
		case "1":
			if fit <= 0 {
				fit = 1.0
			}
			c.ZoomAt(1.0/fit, cx, cy)
			return true
		}
	}

	isZoomedOrPannable := zoomable && (canPan || zoom > 1.001 || opts.PanWithoutZoom)
	step := opts.PanStep
	if ev.Modifiers.Shift {
		step *= 2.5
	}

	switch key {
	case "left":
		if isZoomedOrPannable {
			c.PanBy(step, 0)
			return true
		}
		if opts.OnNavigate != nil {
			opts.OnNavigate(-1)
			return true
		}
	case "right":
		if isZoomedOrPannable {
			c.PanBy(-step, 0)
			return true
		}
		if opts.OnNavigate != nil {
			opts.OnNavigate(1)
			return true
		}
	case "up":
		if isZoomedOrPannable {
			c.PanBy(0, step)
			return true
		}
		if opts.OnPageNavigate != nil && opts.OnPageNavigate(-1) {
			return true
		}
	case "down":
		if isZoomedOrPannable {
			c.PanBy(0, -step)
			return true
		}
		if opts.OnPageNavigate != nil && opts.OnPageNavigate(1) {
			return true
		}
	}

	return false
}

func (c *Controller) HandleKeyUp(ev nsgocore.KeyEvent) {
	if c == nil {
		return
	}
	opts := c.optsCopy()
	if opts.OnKeyUp != nil {
		opts.OnKeyUp(ev)
	}
	key := strings.ToLower(strings.TrimSpace(ev.Key))
	c.mu.Lock()
	c.state.Modifiers = ev.Modifiers
	if key == "space" && c.state.SpaceHeld {
		c.state.SpaceHeld = false
	}
	c.recomputeLocked()
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

func (c *Controller) optsCopy() Options {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.opts
}

func (c *Controller) snapshotLocked() (ViewportState, []func(ViewportState)) {
	var subs []func(ViewportState)
	if len(c.subs) > 0 {
		subs = make([]func(ViewportState), 0, len(c.subs))
		for _, fn := range c.subs {
			subs = append(subs, fn)
		}
	}
	return c.state, subs
}

func (c *Controller) publish(next ViewportState, subs []func(ViewportState)) {
	if c.stateSig != nil {
		c.stateSig.Set(next)
	}
	for _, fn := range subs {
		fn(next)
	}
}

func (c *Controller) recomputeLocked() {
	pad := c.opts.StagePadding
	availW := math.Max(64, c.state.StageWidth-pad*2)
	availH := math.Max(64, c.state.StageHeight-pad*2)

	if c.state.NaturalWidth > 0 && c.state.NaturalHeight > 0 {
		fit := math.Min(availW/c.state.NaturalWidth, availH/c.state.NaturalHeight)
		c.state.FitScale = fit
		c.state.BaseWidth = c.state.NaturalWidth * fit
		c.state.BaseHeight = c.state.NaturalHeight * fit
	} else {
		c.state.FitScale = 1.0
		c.state.BaseWidth = availW
		c.state.BaseHeight = availH
	}

	if !c.state.Zoomable {
		c.state.Zoom = 1.0
		c.state.OffsetX = 0
		c.state.OffsetY = 0
		c.state.Rotation = 0
	} else {
		c.state.Zoom = clampFloat(c.state.Zoom, c.opts.MinZoom, c.opts.MaxZoom, 1.0)
	}

	c.state.DisplayWidth = c.state.BaseWidth * c.state.Zoom
	c.state.DisplayHeight = c.state.BaseHeight * c.state.Zoom
	c.state.EffectiveScale = c.state.FitScale * c.state.Zoom

	if c.state.Zoomable && !c.opts.FreePan && !c.opts.PanWithoutZoom {
		maxPanX := math.Max(0, (c.state.DisplayWidth-availW)/2)
		maxPanY := math.Max(0, (c.state.DisplayHeight-availH)/2)
		c.state.OffsetX = clampFloat(c.state.OffsetX, -maxPanX, maxPanX, 0)
		c.state.OffsetY = clampFloat(c.state.OffsetY, -maxPanY, maxPanY, 0)
	}

	overflows := c.state.DisplayWidth > availW+0.5 || c.state.DisplayHeight > availH+0.5
	c.state.CanPan = c.state.Zoomable && (overflows || c.opts.PanWithoutZoom || (c.opts.FreePan && c.state.Zoom > 1.001))

	switch {
	case c.state.Dragging:
		c.state.Cursor = nsgocore.CursorGrabbing
	case c.state.Zoomable && (c.state.CanPan || c.state.SpaceHeld):
		c.state.Cursor = nsgocore.CursorGrab
	default:
		c.state.Cursor = nsgocore.CursorDefault
	}
}

func clampFloat(v, lo, hi, fallback float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fallback
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func equalViewportState(a, b ViewportState) bool {
	return a.StageWidth == b.StageWidth &&
		a.StageHeight == b.StageHeight &&
		a.NaturalWidth == b.NaturalWidth &&
		a.NaturalHeight == b.NaturalHeight &&
		a.BaseWidth == b.BaseWidth &&
		a.BaseHeight == b.BaseHeight &&
		a.DisplayWidth == b.DisplayWidth &&
		a.DisplayHeight == b.DisplayHeight &&
		a.FitScale == b.FitScale &&
		a.EffectiveScale == b.EffectiveScale &&
		a.Zoom == b.Zoom &&
		a.OffsetX == b.OffsetX &&
		a.OffsetY == b.OffsetY &&
		a.Rotation == b.Rotation &&
		a.PointerX == b.PointerX &&
		a.PointerY == b.PointerY &&
		a.PointerInside == b.PointerInside &&
		a.Dragging == b.Dragging &&
		a.Pinching == b.Pinching &&
		a.SpaceHeld == b.SpaceHeld &&
		a.Focused == b.Focused &&
		a.Zoomable == b.Zoomable &&
		a.CanPan == b.CanPan &&
		a.Modifiers == b.Modifiers &&
		a.Cursor == b.Cursor
}
