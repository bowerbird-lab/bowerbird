package preview

import (
	"math"
	"strings"
	"sync"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

// Controller is the headless (renderless) state and event engine for the
// preview viewport. It encapsulates mouse, touchpad, gesture, and keyboard
// input and exposes reactive ViewportState response values for rendering layers
// and sibling overlay layers.
type Controller struct {
	mu       sync.RWMutex
	opts     Options
	state    ViewportState
	stateSig *nsgocore.Signal[ViewportState]
	ref      *nsgocore.Ref

	dragStartPos    nsgocore.Point
	dragStartOffset nsgocore.Point
	dragButton      nsgocore.MouseButton
	panMode         uint8 // 0=none, 1=mouse, 2=gesture

	pinchBaseZoom float64
	rotationBase  float64
	panBaseOffset nsgocore.Point
	lastItemKey   string

	nextSubID uint64
	subs      map[uint64]func(ViewportState)
}

// NewController constructs a renderless preview Controller bound to cx (when
// non-nil) and initialized with opts. Passing a nil Scope creates a pure
// headless controller suitable for unit tests without an NSGo tree.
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

// Ref returns the NSGo Ref attached by Renderless to the stage container.
func (c *Controller) Ref() *nsgocore.Ref {
	if c == nil {
		return nil
	}
	return c.ref
}

// Focus requests keyboard focus on the mounted Renderless stage container.
func (c *Controller) Focus() {
	if c != nil && c.ref != nil {
		c.ref.Focus()
	}
}

// State returns the current ViewportState. Inside an NSGo reactive scope, it
// creates a tracked read so dependent views re-render when parameters change.
func (c *Controller) State() ViewportState {
	if c == nil {
		return ViewportState{Zoom: 1.0, FitScale: 1.0, EffectiveScale: 1.0}
	}
	if c.stateSig != nil {
		return c.stateSig.Get()
	}
	return c.StateUntracked()
}

// StateUntracked returns the current ViewportState without registering reactive tracking.
func (c *Controller) StateUntracked() ViewportState {
	if c == nil {
		return ViewportState{Zoom: 1.0, FitScale: 1.0, EffectiveScale: 1.0}
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.state
}

// Subscribe registers a listener notified whenever ViewportState changes.
// Returns an unsubscribe function.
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

// SetOptions updates controller options and recomputes constraints.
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

// SetStageSize updates the available viewport stage dimensions in points.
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

// SetNaturalSize updates the intrinsic dimensions of the previewed media.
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

// SetZoomable enables or disables interactive zoom/pan for the current item.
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

// ConfigureForItem resets viewport transforms when switching to a new item
// and applies its zoomability and intrinsic dimensions in one state update.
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

// SetZoom sets the relative zoom factor (1.0 = fit to stage) around the stage center.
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

// ZoomAt sets the zoom factor while keeping the point at stage coordinate
// (anchorX, anchorY) fixed beneath the cursor/gesture focal point.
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

// ZoomBy multiplies the current zoom by factor around the stage center.
func (c *Controller) ZoomBy(factor float64) {
	if c == nil || factor <= 0 {
		return
	}
	st := c.StateUntracked()
	c.ZoomAt(st.Zoom*factor, st.StageWidth/2, st.StageHeight/2)
}

// ZoomByAt multiplies the current zoom by factor around stage coordinate (anchorX, anchorY).
func (c *Controller) ZoomByAt(factor, anchorX, anchorY float64) {
	if c == nil || factor <= 0 {
		return
	}
	st := c.StateUntracked()
	c.ZoomAt(st.Zoom*factor, anchorX, anchorY)
}

// ZoomIn increases zoom by Options.ZoomStep around the stage center.
func (c *Controller) ZoomIn() {
	st := c.StateUntracked()
	c.SetZoom(st.Zoom + c.optsCopy().ZoomStep)
}

// ZoomOut decreases zoom by Options.ZoomStep around the stage center.
func (c *Controller) ZoomOut() {
	st := c.StateUntracked()
	c.SetZoom(st.Zoom - c.optsCopy().ZoomStep)
}

// ZoomToActual zooms so EffectiveScale == 1.0 (1:1 intrinsic pixels), clamped to bounds.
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

// PanBy shifts the content offset by (dx, dy) points.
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

// SetOffset sets the content pan offset explicitly.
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

// Reset restores fit-to-window zoom (1.0), centered offset (0, 0), and zero rotation.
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

// HandleLayout updates the stage dimensions from NSGo OnLayout bounds.
func (c *Controller) HandleLayout(b nsgocore.Bounds) {
	c.SetStageSize(float64(b.Size.Width), float64(b.Size.Height))
}

// HandleFocus marks the stage as focused.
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

// HandleBlur clears transient held states (SpaceHeld, Dragging, Modifiers) on focus loss.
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

// HandleMouseEnter records pointer entry and position.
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

// HandleMouseLeave records pointer exit and cancels idle drags if no button is held.
func (c *Controller) HandleMouseLeave(ev nsgocore.MouseEvent) {
	if c == nil {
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

// HandleMouseDown handles mouse button presses (double-click zoom toggle and drag panning).
func (c *Controller) HandleMouseDown(ev nsgocore.MouseButtonEvent) {
	if c == nil {
		return
	}
	if c.optsCopy().AutoFocus && c.ref != nil {
		c.ref.Focus()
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

// HandleMouseMove tracks cursor coordinates and updates pan offsets during mouse drags.
func (c *Controller) HandleMouseMove(ev nsgocore.MouseEvent) {
	if c == nil {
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

// HandleMouseUp completes mouse drag interactions.
func (c *Controller) HandleMouseUp(ev nsgocore.MouseButtonEvent) {
	if c == nil {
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

// HandleWheel handles both mouse wheel turns and touchpad two-finger scroll/zoom.
func (c *Controller) HandleWheel(ev nsgocore.WheelEvent) {
	if c == nil {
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

// HandlePinch handles trackpad / touch pinch gestures anchored at ev.Position.
func (c *Controller) HandlePinch(ev nsgocore.GestureEvent) {
	if c == nil {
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
	}

	c.recomputeLocked()
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

// HandlePan handles touch/trackpad pan gestures.
func (c *Controller) HandlePan(ev nsgocore.PanEvent) {
	if c == nil {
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
		c.state.Dragging = false
		c.panMode = 0
		next, subs := c.snapshotLocked()
		c.mu.Unlock()
		c.publish(next, subs)
		return
	}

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
		}
	}

	c.recomputeLocked()
	next, subs := c.snapshotLocked()
	c.mu.Unlock()
	c.publish(next, subs)
}

// HandleRotation handles two-finger trackpad rotation gestures when Options.AllowRotate is true.
func (c *Controller) HandleRotation(ev nsgocore.GestureEvent) {
	if c == nil {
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

// HandleKeyDown handles keyboard zoom, pan, Space-hand toggle, and navigation events.
// Returns true when the event was consumed by the controller.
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

	if zoomable && !ev.Modifiers.Alt {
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

// HandleKeyUp handles keyboard release events (updating modifiers and releasing SpaceHeld).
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
