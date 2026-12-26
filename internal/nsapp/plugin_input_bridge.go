package nsapp

import (
	"bowerbird/pkg/preview"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

func (b *pluginGPUBridge) buildInputHandler() *preview.InputHandler {
	return &preview.InputHandler{
		OnMouseDown: func(ev nsgocore.MouseButtonEvent) bool {
			active3D := b.scene3DActive.Get()
			if active3D {
				b.scene3d.HandleMouseDown(ev)
			}
			if s := b.getSession(); s != nil {
				if ev.Clicks >= 2 {
					s.DispatchEvent(map[string]any{
						"type":   "doubleClick",
						"x":      float64(ev.Position.X),
						"y":      float64(ev.Position.Y),
						"button": mouseButtonName(ev.Button),
					})
				}
				s.DispatchEvent(map[string]any{
					"type":   "pointerDown",
					"x":      float64(ev.Position.X),
					"y":      float64(ev.Position.Y),
					"button": mouseButtonName(ev.Button),
					"clicks": ev.Clicks,
					"shift":  ev.Modifiers.Shift,
					"ctrl":   ev.Modifiers.Control,
					"alt":    ev.Modifiers.Alt,
					"meta":   ev.Modifiers.Platform,
				})
			}
			return active3D
		},
		OnMouseMove: func(ev nsgocore.MouseEvent) bool {
			active3D := b.scene3DActive.Get()
			if active3D {
				b.scene3d.HandleMouseMove(ev)
			}
			if s := b.getSession(); s != nil {
				s.DispatchEvent(map[string]any{
					"type":   "pointerMove",
					"x":      float64(ev.Position.X),
					"y":      float64(ev.Position.Y),
					"button": mouseButtonName(ev.PressedButton),
					"shift":  ev.Modifiers.Shift,
					"ctrl":   ev.Modifiers.Control,
					"alt":    ev.Modifiers.Alt,
					"meta":   ev.Modifiers.Platform,
				})
			}
			return active3D
		},
		OnMouseUp: func(ev nsgocore.MouseButtonEvent) bool {
			active3D := b.scene3DActive.Get()
			if active3D {
				b.scene3d.HandleMouseUp(ev)
			}
			if s := b.getSession(); s != nil {
				s.DispatchEvent(map[string]any{
					"type":   "pointerUp",
					"x":      float64(ev.Position.X),
					"y":      float64(ev.Position.Y),
					"button": mouseButtonName(ev.Button),
					"clicks": ev.Clicks,
				})
			}
			return active3D
		},
		OnMouseLeave: func(ev nsgocore.MouseEvent) bool {
			active3D := b.scene3DActive.Get()
			if active3D && ev.PressedButton == nsgocore.MouseButtonNone {
				b.scene3d.HandleMouseLeave()
			}
			if s := b.getSession(); s != nil {
				s.DispatchEvent(map[string]any{
					"type": "pointerLeave",
					"x":    float64(ev.Position.X),
					"y":    float64(ev.Position.Y),
				})
			}
			return active3D
		},
		OnWheel: func(ev nsgocore.WheelEvent) bool {
			active3D := b.scene3DActive.Get()
			if active3D {
				b.scene3d.HandleWheel(ev)
			}
			if s := b.getSession(); s != nil {
				s.DispatchEvent(map[string]any{
					"type":     "wheel",
					"x":        float64(ev.Position.X),
					"y":        float64(ev.Position.Y),
					"deltaX":   float64(ev.Delta.X),
					"deltaY":   float64(ev.Delta.Y),
					"touchpad": ev.Touchpad,
					"phase":    gesturePhaseName(ev.Phase),
					"shift":    ev.Modifiers.Shift,
					"ctrl":     ev.Modifiers.Control,
					"alt":      ev.Modifiers.Alt,
					"meta":     ev.Modifiers.Platform,
				})
			}
			return active3D
		},
		OnPinch: func(ev nsgocore.GestureEvent) bool {
			active3D := b.scene3DActive.Get()
			if active3D {
				b.scene3d.HandlePinch(ev)
			}
			if s := b.getSession(); s != nil {
				s.DispatchEvent(map[string]any{
					"type":     "pinch",
					"phase":    gesturePhaseName(ev.Phase),
					"scale":    float64(ev.Value),
					"velocity": float64(ev.Velocity),
					"x":        float64(ev.Position.X),
					"y":        float64(ev.Position.Y),
				})
			}
			return active3D
		},
		OnPan: func(ev nsgocore.PanEvent) bool {
			active3D := b.scene3DActive.Get()
			if active3D {
				b.scene3d.HandlePan(ev)
			}
			if s := b.getSession(); s != nil {
				s.DispatchEvent(map[string]any{
					"type":  "pan",
					"phase": gesturePhaseName(ev.Phase),
					"tx":    float64(ev.Translation.X),
					"ty":    float64(ev.Translation.Y),
					"vx":    float64(ev.Velocity.X),
					"vy":    float64(ev.Velocity.Y),
					"x":     float64(ev.Position.X),
					"y":     float64(ev.Position.Y),
				})
			}
			return active3D
		},
		OnRotation: func(ev nsgocore.GestureEvent) bool {
			active3D := b.scene3DActive.Get()
			if active3D {
				b.scene3d.HandleRotation(ev)
			}
			if s := b.getSession(); s != nil {
				s.DispatchEvent(map[string]any{
					"type":     "rotation",
					"phase":    gesturePhaseName(ev.Phase),
					"angle":    float64(ev.Value),
					"velocity": float64(ev.Velocity),
					"x":        float64(ev.Position.X),
					"y":        float64(ev.Position.Y),
				})
			}
			return active3D
		},
	}
}

func mouseButtonName(b nsgocore.MouseButton) string {
	switch b {
	case nsgocore.MouseButtonLeft:
		return "left"
	case nsgocore.MouseButtonRight:
		return "right"
	case nsgocore.MouseButtonMiddle:
		return "middle"
	default:
		return "none"
	}
}

func gesturePhaseName(p nsgocore.GesturePhase) string {
	switch p {
	case nsgocore.GestureBegan:
		return "began"
	case nsgocore.GestureChanged:
		return "changed"
	case nsgocore.GestureEnded:
		return "ended"
	case nsgocore.GestureCancelled:
		return "cancelled"
	default:
		return "none"
	}
}
