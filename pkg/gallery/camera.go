package gallery

import "math"

const (
	cameraModeVertical = 0
	cameraModeFreeform = 1

	cameraMinZoom     = 0.25
	cameraMaxZoom     = 5.0
	cameraZoomOmega   = 18.0
	cameraScrollOmega = 16.0
	cameraFlingDecay  = 4.2
	cameraVelEpsilon  = 4.0
	cameraDragRate       = 22.0
	cameraWheelRate      = 13.5
	cameraFitRate        = 12.0
	cameraPanLeadFrac    = 0.20
	edgeScrollZone       = 56.0
	edgeScrollMinSpeed   = 48.0
	edgeScrollEdgeSpeed  = 520.0
	edgeScrollMaxSpeed   = 1400.0
	edgeScrollBoostRange = 120.0
)

func edgeScrollVelocity(pos, span float64) float64 {
	if span <= 0 {
		return 0
	}
	zone := min(edgeScrollZone, span*0.25)
	if zone < 16 {
		return 0
	}
	var dist, sign float64
	if pos < zone {
		dist = zone - pos
		sign = -1
	} else if pos > span-zone {
		dist = pos - (span - zone)
		sign = 1
	} else {
		return 0
	}
	u := min(dist/zone, 1.0)
	speed := edgeScrollMinSpeed + (edgeScrollEdgeSpeed-edgeScrollMinSpeed)*u*u
	if dist > zone {
		extra := min((dist-zone)/edgeScrollBoostRange, 1.0)
		speed += (edgeScrollMaxSpeed - edgeScrollEdgeSpeed) * extra
	}
	return sign * speed
}

type camera2D struct {
	mode int

	x    float64
	y    float64
	zoom float64

	targetX       float64
	targetY       float64
	panSmoothRate float64
	smoothEnabled bool
	fitAnimating  bool

	targetZoom   float64
	zoomVel      float64
	zoomAnchorSX float64
	zoomAnchorSY float64
	zoomActive   bool

	vx float64
	vy float64

	vpW        float64
	vpH        float64
	contentH   float64
	dragging   bool
	overscroll bool
}

func newCamera2D() *camera2D {
	return &camera2D{
		mode:          cameraModeVertical,
		zoom:          1.0,
		targetZoom:    1.0,
		panSmoothRate: cameraWheelRate,
		smoothEnabled: true,
		vpW:           840,
		vpH:           defaultViewportH,
	}
}

func (c *camera2D) setMode(mode int) {
	if c.mode == mode {
		return
	}
	c.mode = mode
	c.vx = 0
	c.vy = 0
	c.dragging = false
	c.zoomActive = false
	c.zoomVel = 0
	c.fitAnimating = false
	if mode == cameraModeVertical {
		c.x = 0
		c.targetX = 0
		c.zoom = 1.0
		c.targetZoom = 1.0
		c.ClampVerticalBounds()
		c.targetY = c.y
	} else {
		if c.zoom < cameraMinZoom || c.zoom > cameraMaxZoom {
			c.zoom = 1.0
			c.targetZoom = 1.0
		}
		c.targetX = c.x
		c.targetY = c.y
	}
}

func (c *camera2D) setViewport(w, h float64) {
	if w > 0 {
		c.vpW = w
	}
	if h > 0 {
		c.vpH = h
	}
}

func (c *camera2D) setContentHeight(h float64) {
	if h < 0 {
		h = 0
	}
	c.contentH = h
}

func (c *camera2D) JumpTo(x, y float64) {
	c.fitAnimating = false
	c.vx = 0
	c.vy = 0
	c.x = x
	c.y = y
	c.targetX = x
	c.targetY = y
	if c.mode == cameraModeVertical {
		c.ClampVerticalBounds()
	}
}

func (c *camera2D) MaxScrollY() float64 {
	if c.contentH <= c.vpH {
		return 0
	}
	return c.contentH - c.vpH
}

func (c *camera2D) ScreenToWorld(sx, sy float64) (wx, wy float64) {
	z := c.safeZoom()
	return sx/z + c.x, sy/z + c.y
}

func (c *camera2D) WorldToScreen(wx, wy float64) (sx, sy float64) {
	z := c.safeZoom()
	return (wx - c.x) * z, (wy - c.y) * z
}

func (c *camera2D) VisibleWorldRect(marginScreenPx float64) (minX, minY, maxX, maxY float64) {
	z := c.safeZoom()
	mx := marginScreenPx / z
	my := marginScreenPx / z
	minX = c.x - mx
	minY = c.y - my
	maxX = c.x + c.vpW/z + mx
	maxY = c.y + c.vpH/z + my
	return minX, minY, maxX, maxY
}

func (c *camera2D) LookAheadWorldRect(marginScreenPx float64) (minX, minY, maxX, maxY float64, active bool) {
	z := c.safeZoom()
	dx := (c.targetX - c.x) - c.vx*0.35/z
	dy := (c.targetY - c.y) - c.vy*0.35/z
	maxDX := c.vpW / z
	maxDY := c.vpH * 1.2 / z
	if dx > maxDX {
		dx = maxDX
	} else if dx < -maxDX {
		dx = -maxDX
	}
	if dy > maxDY {
		dy = maxDY
	} else if dy < -maxDY {
		dy = -maxDY
	}
	if math.Hypot(dx, dy)*z < 16 {
		return 0, 0, 0, 0, false
	}
	mx := marginScreenPx / z
	my := marginScreenPx / z
	cx := c.x + dx
	cy := c.y + dy
	return cx - mx, cy - my, cx + c.vpW/z + mx, cy + c.vpH/z + my, true
}

func (c *camera2D) safeZoom() float64 {
	if c.zoom <= 0 || math.IsNaN(c.zoom) {
		return 1.0
	}
	return c.zoom
}

func (c *camera2D) ClampVerticalBounds() {
	if c.mode != cameraModeVertical {
		return
	}
	c.x = 0
	c.targetX = 0
	maxY := c.MaxScrollY()
	if c.y < 0 {
		c.y = 0
	} else if c.y > maxY {
		c.y = maxY
	}
	if c.targetY < 0 {
		c.targetY = 0
	} else if c.targetY > maxY {
		c.targetY = maxY
	}
}

func (c *camera2D) PanByScreenDelta(dx, dy float64, dragging bool) {
	c.fitAnimating = false
	c.dragging = dragging
	if dragging {
		c.vx = 0
		c.vy = 0
	}
	if c.mode == cameraModeVertical {
		c.x = 0
		c.targetX = 0
		maxY := c.MaxScrollY()
		baseY := c.targetY
		nextTY := baseY - dy
		if dragging {
			dim := max(c.vpH, 320.0)
			if baseY < 0 && dy > 0 {
				factor := 1.0 / (1.0 + math.Abs(baseY)/dim*2.2)
				nextTY = baseY - dy*factor
			} else if baseY > maxY && dy < 0 {
				over := baseY - maxY
				factor := 1.0 / (1.0 + over/dim*2.2)
				nextTY = baseY - dy*factor
			} else if nextTY < 0 {
				over := -nextTY
				nextTY = -over / (1.0 + over/dim*2.2)
			} else if nextTY > maxY {
				over := nextTY - maxY
				nextTY = maxY + over/(1.0+over/dim*2.2)
			}
			c.overscroll = nextTY < 0 || nextTY > maxY
		} else {
			if nextTY < 0 {
				nextTY = 0
			} else if nextTY > maxY {
				nextTY = maxY
			}
			c.overscroll = false
		}
		c.targetY = nextTY
		if !c.smoothEnabled {
			c.y = nextTY
			return
		}
		c.y += (c.targetY - c.y) * cameraPanLeadFrac
		if dragging {
			c.panSmoothRate = cameraDragRate
		} else {
			c.panSmoothRate = cameraWheelRate
		}
		return
	}

	z := c.safeZoom()
	c.targetX -= dx / z
	c.targetY -= dy / z
	if !c.smoothEnabled {
		c.x = c.targetX
		c.y = c.targetY
		return
	}
	c.x += (c.targetX - c.x) * cameraPanLeadFrac
	c.y += (c.targetY - c.y) * cameraPanLeadFrac
	if dragging {
		c.panSmoothRate = cameraDragRate
	} else {
		c.panSmoothRate = cameraWheelRate
	}
}

func (c *camera2D) PanByAutoScroll(screenDX, screenDY float64) bool {
	if c.mode == cameraModeVertical {
		maxY := c.MaxScrollY()
		nextY := clampFloat(c.y+screenDY, 0, maxY, 0)
		if math.Abs(nextY-c.y) < 0.01 {
			return false
		}
		c.fitAnimating = false
		c.vx = 0
		c.vy = 0
		c.overscroll = false
		c.x = 0
		c.targetX = 0
		c.y = nextY
		c.targetY = nextY
		return true
	}
	if math.Abs(screenDX) < 0.01 && math.Abs(screenDY) < 0.01 {
		return false
	}
	z := c.safeZoom()
	c.fitAnimating = false
	c.vx = 0
	c.vy = 0
	c.x += screenDX / z
	c.y += screenDY / z
	c.targetX = c.x
	c.targetY = c.y
	return true
}

func (c *camera2D) Snap() {
	c.x = c.targetX
	c.y = c.targetY
	c.zoom = c.targetZoom
	c.vx = 0
	c.vy = 0
	c.zoomVel = 0
	c.zoomActive = false
	c.fitAnimating = false
	c.overscroll = false
	if c.mode == cameraModeVertical {
		c.ClampVerticalBounds()
	}
}

func (c *camera2D) StartFling(vx, vy float64) {
	c.fitAnimating = false
	c.dragging = false
	if !c.smoothEnabled {
		c.vx = 0
		c.vy = 0
		return
	}
	if c.mode == cameraModeVertical {
		c.vx = 0
		c.vy = vy
		return
	}
	c.vx = vx
	c.vy = vy
}

func (c *camera2D) SetDragging(dragging bool) {
	c.fitAnimating = false
	c.dragging = dragging
	if dragging {
		c.vx = 0
		c.vy = 0
		c.targetX = c.x
		c.targetY = c.y
	}
}

func (c *camera2D) ZoomAroundScreen(factor, sx, sy float64, immediate bool) {
	if c.mode != cameraModeFreeform || factor <= 0 || math.IsNaN(factor) {
		return
	}
	c.fitAnimating = false
	wx, wy := c.ScreenToWorld(sx, sy)
	if immediate || !c.smoothEnabled {
		oldZoom := c.safeZoom()
		leadX := c.targetX - c.x
		leadY := c.targetY - c.y
		nextZoom := clampZoom(c.zoom * factor)
		scaleRatio := oldZoom / nextZoom
		c.zoom = nextZoom
		c.targetZoom = nextZoom
		c.zoomVel = 0
		c.zoomActive = false
		c.x = wx - sx/nextZoom
		c.y = wy - sy/nextZoom
		c.targetX = c.x + leadX*scaleRatio
		c.targetY = c.y + leadY*scaleRatio
		return
	}
	base := c.targetZoom
	if !c.zoomActive {
		base = c.zoom
	}
	c.targetZoom = clampZoom(base * factor)
	c.zoomAnchorSX = sx
	c.zoomAnchorSY = sy
	c.zoomActive = true
}

func (c *camera2D) FitWorldBounds(minX, minY, maxX, maxY, padding float64, animate bool) {
	if c.mode != cameraModeFreeform {
		return
	}
	c.vx = 0
	c.vy = 0
	c.zoomActive = false
	c.zoomVel = 0

	var fitZoom, destX, destY float64
	bw := maxX - minX
	bh := maxY - minY
	if bw <= 0 || bh <= 0 {
		fitZoom = 1.0
		destX = -c.vpW * 0.5
		destY = -c.vpH * 0.5
	} else {
		availW := max(100.0, c.vpW-padding*2)
		availH := max(100.0, c.vpH-padding*2)
		fitZoom = min(availW/bw, availH/bh)
		if fitZoom < cameraMinZoom {
			fitZoom = cameraMinZoom
		} else if fitZoom > 1.5 {
			fitZoom = 1.5
		}
		cx := (minX + maxX) * 0.5
		cy := (minY + maxY) * 0.5
		destX = cx - c.vpW/(2*fitZoom)
		destY = cy - c.vpH/(2*fitZoom)
	}

	if animate && c.smoothEnabled {
		c.targetZoom = fitZoom
		c.targetX = destX
		c.targetY = destY
		c.fitAnimating = true
		return
	}
	c.fitAnimating = false
	c.zoom = fitZoom
	c.targetZoom = fitZoom
	c.x = destX
	c.y = destY
	c.targetX = destX
	c.targetY = destY
}

func (c *camera2D) FocusWorldRect(x, y, w, h float64, animate bool) {
	if c.mode != cameraModeFreeform {
		return
	}
	c.vx = 0
	c.vy = 0
	c.zoomActive = false
	c.zoomVel = 0

	desiredZoom := min((c.vpW*0.42)/max(w, 1), (c.vpH*0.45)/max(h, 1))
	if desiredZoom < 0.85 {
		desiredZoom = 0.85
	} else if desiredZoom > 1.35 {
		desiredZoom = 1.35
	}
	desiredZoom = clampZoom(desiredZoom)
	cx := x + w*0.5
	cy := y + h*0.5
	destX := cx - c.vpW/(2*desiredZoom)
	destY := cy - c.vpH/(2*desiredZoom)

	if animate && c.smoothEnabled {
		c.targetZoom = desiredZoom
		c.targetX = destX
		c.targetY = destY
		c.fitAnimating = true
		return
	}
	c.fitAnimating = false
	c.zoom = desiredZoom
	c.targetZoom = desiredZoom
	c.x = destX
	c.y = destY
	c.targetX = destX
	c.targetY = destY
}

func (c *camera2D) EnsureVerticalVisible(topY, botY, margin float64, animate bool) bool {
	if c.mode != cameraModeVertical || c.vpH <= 0 {
		return false
	}
	maxY := c.MaxScrollY()
	curY := c.targetY
	nextY := curY
	if topY < curY+margin {
		nextY = topY - margin
	} else if botY > curY+c.vpH-margin {
		nextY = botY - c.vpH + margin
	} else {
		return false
	}
	if nextY < 0 {
		nextY = 0
	} else if nextY > maxY {
		nextY = maxY
	}
	if math.Abs(nextY-curY) < 0.5 && math.Abs(nextY-c.y) < 0.5 {
		return false
	}
	c.fitAnimating = false
	c.vy = 0
	c.overscroll = false
	c.targetY = nextY
	c.panSmoothRate = cameraWheelRate
	if !animate || !c.smoothEnabled {
		c.y = nextY
	}
	return true
}

func (c *camera2D) EnsureFreeformVisible(x, y, w, h, marginScreenPx float64, animate bool) bool {
	if c.mode != cameraModeFreeform || c.vpW <= 0 || c.vpH <= 0 {
		return false
	}
	z := c.safeZoom()
	vpW := c.vpW / z
	vpH := c.vpH / z
	m := marginScreenPx / z
	curX := c.targetX
	curY := c.targetY
	nextX := curX
	nextY := curY
	if w+m*2 >= vpW {
		nextX = x + w*0.5 - vpW*0.5
	} else if x < curX+m {
		nextX = x - m
	} else if x+w > curX+vpW-m {
		nextX = x + w - vpW + m
	}
	if h+m*2 >= vpH {
		nextY = y + h*0.5 - vpH*0.5
	} else if y < curY+m {
		nextY = y - m
	} else if y+h > curY+vpH-m {
		nextY = y + h - vpH + m
	}
	if math.Abs(nextX-curX)*z < 0.5 && math.Abs(nextY-curY)*z < 0.5 {
		return false
	}
	c.fitAnimating = false
	c.vx = 0
	c.vy = 0
	c.targetX = nextX
	c.targetY = nextY
	c.panSmoothRate = cameraWheelRate
	if !animate || !c.smoothEnabled {
		c.x = nextX
		c.y = nextY
	}
	return true
}

func (c *camera2D) step(dt float64) bool {
	if dt <= 0 {
		return false
	}
	if dt < 0.001 {
		dt = 0.001
	} else if dt > 0.05 {
		dt = 0.05
	}
	moving := false

	if c.fitAnimating && c.mode == cameraModeFreeform {
		k := 1.0 - math.Exp(-cameraFitRate*dt)
		c.zoom += (c.targetZoom - c.zoom) * k
		c.x += (c.targetX - c.x) * k
		c.y += (c.targetY - c.y) * k
		z := c.safeZoom()
		if math.Abs(c.zoom-c.targetZoom) < 0.001 &&
			math.Abs(c.x-c.targetX)*z < 0.35 &&
			math.Abs(c.y-c.targetY)*z < 0.35 {
			c.zoom = c.targetZoom
			c.x = c.targetX
			c.y = c.targetY
			c.fitAnimating = false
			return false
		}
		return true
	}

	if c.zoomActive && c.mode == cameraModeFreeform {
		oldZoom := c.safeZoom()
		leadX := c.targetX - c.x
		leadY := c.targetY - c.y
		wx, wy := c.ScreenToWorld(c.zoomAnchorSX, c.zoomAnchorSY)
		diff := c.zoom - c.targetZoom
		omega := cameraZoomOmega
		acc := -omega*omega*diff - 2*omega*c.zoomVel
		c.zoomVel += acc * dt
		c.zoom += c.zoomVel * dt
		c.zoom = clampZoom(c.zoom)
		if math.Abs(c.zoom-c.targetZoom) < 0.0008 && math.Abs(c.zoomVel) < 0.005 {
			c.zoom = c.targetZoom
			c.zoomVel = 0
			c.zoomActive = false
		} else {
			moving = true
		}
		scaleRatio := oldZoom / c.zoom
		c.x = wx - c.zoomAnchorSX/c.zoom
		c.y = wy - c.zoomAnchorSY/c.zoom
		c.targetX = c.x + leadX*scaleRatio
		c.targetY = c.y + leadY*scaleRatio
	}

	rate := c.panSmoothRate
	if rate <= 0 {
		rate = cameraWheelRate
	}

	if c.mode == cameraModeFreeform {
		z := c.safeZoom()
		speed := math.Hypot(c.vx, c.vy)
		if !c.dragging && speed >= cameraVelEpsilon {
			stepX := c.vx * dt / z
			stepY := c.vy * dt / z
			c.x -= stepX
			c.y -= stepY
			c.targetX -= stepX
			c.targetY -= stepY
			decay := math.Exp(-cameraFlingDecay * dt)
			c.vx *= decay
			c.vy *= decay
			if math.Hypot(c.vx, c.vy) < cameraVelEpsilon {
				c.vx = 0
				c.vy = 0
			} else {
				moving = true
			}
		}
		dx := c.targetX - c.x
		dy := c.targetY - c.y
		if math.Hypot(dx, dy)*z >= 0.35 {
			k := 1.0 - math.Exp(-rate*dt)
			c.x += dx * k
			c.y += dy * k
			if math.Hypot(c.targetX-c.x, c.targetY-c.y)*z < 0.35 {
				c.x = c.targetX
				c.y = c.targetY
			} else {
				moving = true
			}
		} else {
			c.x = c.targetX
			c.y = c.targetY
		}
		return moving
	}

	maxY := c.MaxScrollY()
	if !c.dragging {
		if math.Abs(c.vy) >= cameraVelEpsilon {
			stepY := c.vy * dt
			c.y -= stepY
			c.targetY -= stepY
			if c.y < 0 || c.y > maxY {
				c.vy *= math.Exp(-18.0 * dt)
			} else {
				c.vy *= math.Exp(-cameraFlingDecay * dt)
			}
			if math.Abs(c.vy) < cameraVelEpsilon {
				c.vy = 0
			} else {
				moving = true
			}
		} else {
			c.vy = 0
		}

		if c.targetY < 0 {
			c.targetY = 0
		} else if c.targetY > maxY {
			c.targetY = maxY
		}

		var bound float64
		needSpring := false
		if c.y < 0 {
			bound = 0
			needSpring = true
		} else if c.y > maxY {
			bound = maxY
			needSpring = true
		}
		if needSpring {
			diff := c.y - bound
			omega := cameraScrollOmega
			vel := -c.vy
			acc := -omega*omega*diff - 2*omega*vel
			vel += acc * dt
			c.y += vel * dt
			c.vy = -vel
			if math.Abs(c.y-bound) < 0.35 && math.Abs(c.vy) < 4.0 {
				c.y = bound
				c.targetY = bound
				c.vy = 0
				c.overscroll = false
			} else {
				c.overscroll = true
				moving = true
			}
		} else {
			c.overscroll = false
			dy := c.targetY - c.y
			if math.Abs(dy) >= 0.35 {
				k := 1.0 - math.Exp(-rate*dt)
				c.y += dy * k
				if math.Abs(c.targetY-c.y) < 0.35 {
					c.y = c.targetY
				} else {
					moving = true
				}
			} else {
				c.y = c.targetY
			}
		}
	} else {
		dy := c.targetY - c.y
		if math.Abs(dy) >= 0.35 {
			k := 1.0 - math.Exp(-rate*dt)
			c.y += dy * k
			if math.Abs(c.targetY-c.y) < 0.35 {
				c.y = c.targetY
			} else {
				moving = true
			}
		} else {
			c.y = c.targetY
		}
	}

	return moving
}

func clampZoom(z float64) float64 {
	if z < cameraMinZoom {
		return cameraMinZoom
	}
	if z > cameraMaxZoom {
		return cameraMaxZoom
	}
	return z
}
