package nsapp

import (
	"bowerbird/pkg/preview"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

func (b *pluginGPUBridge) buildInputHandler() *preview.InputHandler {
	dispatchPointerFast := func(kind uint32, btn nsgocore.MouseButton, x, y float32, mods nsgocore.Modifiers) bool {
		wsess := b.getWasmSession()
		if wsess == nil || !wsess.HasPointerFastPath() {
			return false
		}
		var mb uint32
		switch btn {
		case nsgocore.MouseButtonLeft:
			mb = 0
		case nsgocore.MouseButtonRight:
			mb = 1
		case nsgocore.MouseButtonMiddle:
			mb = 2
		default:
			mb = 3
		}
		var flags uint32
		if mods.Shift {
			flags |= 1 << 2
		}
		if mods.Control {
			flags |= 1 << 3
		}
		if mods.Alt {
			flags |= 1 << 4
		}
		if mods.Platform {
			flags |= 1 << 5
		}
		return wsess.DispatchPointer(kind, mb, flags, x, y, 0)
	}
	return &preview.InputHandler{
		OnMouseDown: func(ev nsgocore.MouseButtonEvent) bool {
			active3D := b.scene3DActive.Get()
			if active3D {
				b.scene3d.HandleMouseDown(ev)
			}
			if ev.Clicks >= 2 {
				b.dispatchEvent(map[string]any{
					"type":   "doubleClick",
					"x":      float64(ev.Position.X),
					"y":      float64(ev.Position.Y),
					"button": mouseButtonName(ev.Button),
				})
			}
			if !dispatchPointerFast(0, ev.Button, float32(ev.Position.X), float32(ev.Position.Y), ev.Modifiers) {
				b.dispatchEvent(map[string]any{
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
			} else if s := b.getSession(); s != nil {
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
			return active3D || b.isCustomInteractive()
		},
		OnMouseMove: func(ev nsgocore.MouseEvent) bool {
			active3D := b.scene3DActive.Get()
			if active3D {
				b.scene3d.HandleMouseMove(ev)
			}
			if !dispatchPointerFast(1, ev.PressedButton, float32(ev.Position.X), float32(ev.Position.Y), ev.Modifiers) {
				b.dispatchEvent(map[string]any{
					"type":   "pointerMove",
					"x":      float64(ev.Position.X),
					"y":      float64(ev.Position.Y),
					"button": mouseButtonName(ev.PressedButton),
					"shift":  ev.Modifiers.Shift,
					"ctrl":   ev.Modifiers.Control,
					"alt":    ev.Modifiers.Alt,
					"meta":   ev.Modifiers.Platform,
				})
			} else if s := b.getSession(); s != nil {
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
			return active3D || b.isCustomInteractive()
		},
		OnMouseUp: func(ev nsgocore.MouseButtonEvent) bool {
			active3D := b.scene3DActive.Get()
			if active3D {
				b.scene3d.HandleMouseUp(ev)
			}
			if !dispatchPointerFast(2, ev.Button, float32(ev.Position.X), float32(ev.Position.Y), ev.Modifiers) {
				b.dispatchEvent(map[string]any{
					"type":   "pointerUp",
					"x":      float64(ev.Position.X),
					"y":      float64(ev.Position.Y),
					"button": mouseButtonName(ev.Button),
					"clicks": ev.Clicks,
				})
			} else if s := b.getSession(); s != nil {
				s.DispatchEvent(map[string]any{
					"type":   "pointerUp",
					"x":      float64(ev.Position.X),
					"y":      float64(ev.Position.Y),
					"button": mouseButtonName(ev.Button),
					"clicks": ev.Clicks,
				})
			}
			return active3D || b.isCustomInteractive()
		},
		OnMouseLeave: func(ev nsgocore.MouseEvent) bool {
			active3D := b.scene3DActive.Get()
			if active3D && ev.PressedButton == nsgocore.MouseButtonNone {
				b.scene3d.HandleMouseLeave()
			}
			if !dispatchPointerFast(3, ev.PressedButton, float32(ev.Position.X), float32(ev.Position.Y), ev.Modifiers) {
				b.dispatchEvent(map[string]any{
					"type": "pointerLeave",
					"x":    float64(ev.Position.X),
					"y":    float64(ev.Position.Y),
				})
			} else if s := b.getSession(); s != nil {
				s.DispatchEvent(map[string]any{
					"type": "pointerLeave",
					"x":    float64(ev.Position.X),
					"y":    float64(ev.Position.Y),
				})
			}
			return active3D || b.isCustomInteractive()
		},
		OnWheel: func(ev nsgocore.WheelEvent) bool {
			active3D := b.scene3DActive.Get()
			if active3D {
				b.scene3d.HandleWheel(ev)
			}
			b.dispatchEvent(map[string]any{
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
			return active3D || b.isCustomInteractive()
		},
		OnPinch: func(ev nsgocore.GestureEvent) bool {
			active3D := b.scene3DActive.Get()
			if active3D {
				b.scene3d.HandlePinch(ev)
			}
			b.dispatchEvent(map[string]any{
				"type":     "pinch",
				"phase":    gesturePhaseName(ev.Phase),
				"scale":    float64(ev.Value),
				"velocity": float64(ev.Velocity),
				"x":        float64(ev.Position.X),
				"y":        float64(ev.Position.Y),
			})
			return active3D || b.isCustomInteractive()
		},
		OnPan: func(ev nsgocore.PanEvent) bool {
			active3D := b.scene3DActive.Get()
			if active3D {
				b.scene3d.HandlePan(ev)
			}
			b.dispatchEvent(map[string]any{
				"type":  "pan",
				"phase": gesturePhaseName(ev.Phase),
				"tx":    float64(ev.Translation.X),
				"ty":    float64(ev.Translation.Y),
				"vx":    float64(ev.Velocity.X),
				"vy":    float64(ev.Velocity.Y),
				"x":     float64(ev.Position.X),
				"y":     float64(ev.Position.Y),
			})
			return active3D || b.isCustomInteractive()
		},
		OnRotation: func(ev nsgocore.GestureEvent) bool {
			active3D := b.scene3DActive.Get()
			if active3D {
				b.scene3d.HandleRotation(ev)
			}
			b.dispatchEvent(map[string]any{
				"type":     "rotation",
				"phase":    gesturePhaseName(ev.Phase),
				"angle":    float64(ev.Value),
				"velocity": float64(ev.Velocity),
				"x":        float64(ev.Position.X),
				"y":        float64(ev.Position.Y),
			})
			return active3D || b.isCustomInteractive()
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
