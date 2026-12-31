//go:build wasip1 && wasm

package main

import (
	"math"
)

const (
	ropeMaxNodes  = 512
	maxRopeSegs   = ropeMaxNodes - 1
	stitchMeters  = float32(0.0205)
	earthGravity  = float32(9.81)
	fabricMetersW = float32(0.32)
)

type ropeNode struct {
	x, y, z    float32
	px, py, pz float32
}

type ropeSim struct {
	nodes       [ropeMaxNodes]ropeNode
	activeCount int
	initialized bool
	lastHead    float32
	segLen      float32
	floorY      float32
	grabIdx     int
	dragX       float32
	dragY       float32
	dragging    bool
	instBuf     []byte
}

func worldMetersScale() float32 {
	fabricW := max(float32(st.cols)*st.cellW, 1.0)
	return fabricW / fabricMetersW
}

func unraveledLengthMeters() float32 {
	total := st.cols * st.rows
	if total <= 0 {
		return 0
	}
	return clampf(st.unravelHead, 0, float32(total)) * stitchMeters
}

func totalYarnMeters() float32 {
	return float32(st.cols*st.rows) * stitchMeters
}

func stitchWorldAnchor(head float32) (ax, ay, az float32, color [3]float32) {
	halfW := float32(st.cols) * st.cellW * 0.5
	halfH := float32(st.rows) * st.cellH * 0.5
	total := st.cols * st.rows
	if total <= 0 {
		return halfW, halfH, 0.2, st.avgColor
	}
	if head <= 0.001 {
		c := st.avgColor
		if st.cols-1 < len(st.gridColor) {
			c = st.gridColor[st.cols-1]
		}
		return halfW - st.cellW*0.18, halfH - st.cellH*0.20, st.cellH * 0.24, c
	}
	clamped := clampf(head, 0, float32(total-1))
	i0 := int(clamped)
	frac := clamped - float32(i0)
	i1 := min(total-1, i0+1)

	r0, _, _, c0 := stitchIndexToRC(i0, st.cols)
	r1, _, _, c1 := stitchIndexToRC(i1, st.cols)

	x0 := (float32(c0)+0.5)*st.cellW - halfW
	y0 := halfH - (float32(r0)+0.5)*st.cellH
	x1 := (float32(c1)+0.5)*st.cellW - halfW
	y1 := halfH - (float32(r1)+0.5)*st.cellH

	ax = lerpf(x0, x1, frac)
	ay = lerpf(y0, y1, frac)
	az = st.cellH * 0.28

	col0 := st.avgColor
	col1 := st.avgColor
	if r0*st.cols+c0 < len(st.gridColor) {
		col0 = st.gridColor[r0*st.cols+c0]
	}
	if r1*st.cols+c1 < len(st.gridColor) {
		col1 = st.gridColor[r1*st.cols+c1]
	}
	color = [3]float32{
		lerpf(col0[0], col1[0], frac),
		lerpf(col0[1], col1[1], frac),
		lerpf(col0[2], col1[2], frac),
	}
	return
}

func (rs *ropeSim) reset() {
	rs.initialized = false
	rs.activeCount = 0
	rs.grabIdx = -1
	rs.dragging = false
}

func (rs *ropeSim) computeTargetSegLenAndCount() (segLen float32, wantCount int) {
	halfH := float32(st.rows) * st.cellH * 0.5
	segLen = clampf(max(st.cellW*0.72, halfH*0.036), 0.14, 0.34)
	if st.unravelHead <= 0.5 {
		return segLen, 14
	}
	totalLenWorld := 0.16*halfH + max(st.unravelHead, 0)*max(st.cellW*1.85, 0.22)
	rawCount := int(math.Ceil(float64(totalLenWorld/segLen))) + 1
	return segLen, min(ropeMaxNodes, max(14, rawCount))
}

func (rs *ropeSim) ensureInit() {
	halfW := float32(st.cols) * st.cellW * 0.5
	halfH := float32(st.rows) * st.cellH * 0.5
	segLen, wantCount := rs.computeTargetSegLenAndCount()
	rs.segLen = segLen
	rs.floorY = -halfH - max(st.cellH*2.1, 0.72)

	ax, ay, az, _ := stitchWorldAnchor(st.unravelHead)
	if !rs.initialized {
		if rs.instBuf == nil {
			rs.instBuf = make([]byte, maxRopeSegs*96)
		}
		rs.grabIdx = -1
		rs.activeCount = wantCount
		for i := 0; i < ropeMaxNodes; i++ {
			fi := float32(i)
			nx := ax + min(fi*segLen*0.14, halfW*0.14)
			ny := ay - fi*segLen
			if ny < rs.floorY {
				over := rs.floorY - ny
				ny = rs.floorY
				nx = halfW*0.25 + float32(math.Sin(float64(over*0.55)))*halfW*0.70
			}
			nz := az + st.cellH*0.22
			rs.nodes[i] = ropeNode{x: nx, y: ny, z: nz, px: nx, py: ny, pz: nz}
		}
		rs.lastHead = st.unravelHead
		rs.initialized = true
	}
}

func (rs *ropeSim) pickNode(px, py float32, vp mat4, maxDistPx float32) int {
	nAct := rs.activeCount
	if nAct < 2 {
		return -1
	}
	bestIdx := -1
	bestD2 := maxDistPx * maxDistPx
	for i := 1; i < nAct; i++ {
		nd := rs.nodes[i]
		sx, sy, ok := projectWorldToPx(vp, vec3{nd.x, nd.y, nd.z})
		if !ok {
			continue
		}
		dx := px - sx
		dy := py - sy
		d2 := dx*dx + dy*dy
		if d2 < bestD2 {
			bestD2 = d2
			bestIdx = i
		}
	}
	return bestIdx
}

func (rs *ropeSim) step(dt float32) {
	rs.ensureInit()
	halfW := float32(st.cols) * st.cellW * 0.5
	halfH := float32(st.rows) * st.cellH * 0.5
	ax, ay, az, _ := stitchWorldAnchor(st.unravelHead)

	segLen, wantCount := rs.computeTargetSegLenAndCount()
	rs.segLen = segLen

	if wantCount > rs.activeCount {
		for i := rs.activeCount; i < wantCount; i++ {
			prev := rs.nodes[max(0, i-1)]
			nx := prev.x
			ny := prev.y - segLen*0.92
			if ny < rs.floorY {
				ny = rs.floorY
				nx = prev.x + segLen*0.65
				if nx > halfW*0.92 {
					nx = prev.x - segLen*0.65
				}
			}
			nz := max(st.cellH*0.24, prev.z)
			rs.nodes[i] = ropeNode{x: nx, y: ny, z: nz, px: nx, py: ny, pz: nz}
		}
		rs.activeCount = wantCount
	} else if wantCount < rs.activeCount {
		rs.activeCount = max(14, wantCount)
		if rs.grabIdx >= rs.activeCount {
			rs.grabIdx = rs.activeCount - 1
		}
	}

	rs.lastHead = st.unravelHead
	nAct := rs.activeCount
	if nAct < 2 {
		return
	}

	if st.unravelHead < 0.5 {
		for i := 1; i < nAct; i++ {
			if rs.nodes[i].x < halfW+st.cellW*0.30 {
				nx := rs.nodes[i].x + (halfW+st.cellW*0.30-rs.nodes[i].x)*0.22
				rs.nodes[i].x = nx
				rs.nodes[i].px = nx
			}
		}
	}

	substeps := 2
	subDt := clampf(dt, 0.002, 0.025) / float32(substeps)
	dt2 := subDt * subDt
	gravity := -earthGravity * worldMetersScale() * 0.55
	floorY := rs.floorY
	minZFront := st.cellH * 0.44
	maxStep := segLen * 0.42
	activeRow := float32(math.Floor(float64(clampf(st.unravelHead, 0, float32(max(st.cols*st.rows-1, 0))) / float32(max(st.cols, 1)))))
	activeRowY := halfH - (activeRow+0.5)*st.cellH
	grabIdx := rs.grabIdx
	isGrabbing := rs.dragging && grabIdx >= 1 && grabIdx < nAct

	for stepIdx := 0; stepIdx < substeps; stepIdx++ {
		rs.nodes[0].x = ax
		rs.nodes[0].y = ay
		rs.nodes[0].z = az
		rs.nodes[0].px = ax
		rs.nodes[0].py = ay
		rs.nodes[0].pz = az

		for i := 1; i < nAct; i++ {
			nd := &rs.nodes[i]
			onFloor := nd.y <= floorY+0.05
			damp := float32(0.86)
			if onFloor {
				damp = 0.22
			}
			vx := clampf((nd.x-nd.px)*damp, -maxStep, maxStep)
			vy := clampf((nd.y-nd.py)*damp, -maxStep, maxStep)
			vz := clampf((nd.z-nd.pz)*damp*0.7, -maxStep*0.5, maxStep*0.5)

			nd.px = nd.x
			nd.py = nd.y
			nd.pz = nd.z

			if onFloor {
				vy = 0
			}
			nd.x += vx
			if onFloor {
				nd.y = floorY
				nd.py = floorY
			} else {
				nd.y += vy + gravity*dt2
			}
			nd.z += vz
		}

		for iter := 0; iter < 10; iter++ {
			rs.nodes[0].x = ax
			rs.nodes[0].y = ay
			rs.nodes[0].z = az

			if isGrabbing {
				rs.nodes[grabIdx].x = rs.dragX
				rs.nodes[grabIdx].y = rs.dragY
				rs.nodes[grabIdx].z = minZFront + 0.10
				rs.nodes[grabIdx].px = rs.dragX
				rs.nodes[grabIdx].py = rs.dragY
				rs.nodes[grabIdx].pz = minZFront + 0.10
			}

			for i := 0; i < nAct-1; i++ {
				a := &rs.nodes[i]
				b := &rs.nodes[i+1]
				dx := b.x - a.x
				dy := b.y - a.y
				dz := b.z - a.z
				d2 := dx*dx + dy*dy + dz*dz
				if d2 < 1e-8 {
					continue
				}
				d := float32(math.Sqrt(float64(d2)))
				diff := (d - segLen) / d
				pinA := i == 0 || (isGrabbing && i == grabIdx)
				pinB := isGrabbing && i+1 == grabIdx
				if pinA && !pinB {
					b.x -= dx * diff
					b.y -= dy * diff
					b.z -= dz * diff
				} else if pinB && !pinA {
					a.x += dx * diff
					a.y += dy * diff
					a.z += dz * diff
				} else if !pinA && !pinB {
					wA := float32(0.5)
					wB := float32(0.5)
					aFloor := a.y <= floorY+0.03
					bFloor := b.y <= floorY+0.03
					if aFloor && !bFloor {
						wA, wB = 0.15, 0.85
					} else if bFloor && !aFloor {
						wA, wB = 0.85, 0.15
					}
					a.x += dx * diff * wA
					a.y += dy * diff * wA
					a.z += dz * diff * wA
					b.x -= dx * diff * wB
					b.y -= dy * diff * wB
					b.z -= dz * diff * wB
				}
			}

			for i := 1; i < nAct; i++ {
				nd := &rs.nodes[i]
				if nd.x > -halfW-st.cellW*0.2 && nd.x < halfW+st.cellW*0.2 && nd.y < activeRowY+st.cellH*0.1 && nd.y > -halfH-st.cellH*0.2 {
					if nd.z < minZFront {
						nd.z = minZFront
						nd.pz = minZFront
					}
				}
				if nd.y < floorY {
					nd.y = floorY
					nd.py = floorY
					nd.px = lerpf(nd.px, nd.x, 0.78)
					nd.pz = lerpf(nd.pz, nd.z, 0.78)
				}
				if nd.z > minZFront+0.55 {
					nd.z = minZFront + 0.55
					nd.pz = nd.z
				}
				if nd.z < 0.08 {
					nd.z = 0.08
					nd.pz = 0.08
				}
			}
		}

		for i := 1; i < nAct-1; i++ {
			if (isGrabbing && i == grabIdx) || rs.nodes[i].y <= floorY+0.05 {
				continue
			}
			mx := (rs.nodes[i-1].x + rs.nodes[i+1].x) * 0.5
			my := (rs.nodes[i-1].y + rs.nodes[i+1].y) * 0.5
			rs.nodes[i].x = lerpf(rs.nodes[i].x, mx, 0.04)
			rs.nodes[i].y = lerpf(rs.nodes[i].y, my, 0.04)
		}
	}
}

func (rs *ropeSim) colorAtNode(idx int) [3]float32 {
	total := st.cols * st.rows
	if total <= 0 || len(st.gridColor) == 0 {
		return st.avgColor
	}
	if st.unravelHead <= 0.5 {
		_, _, _, c := stitchWorldAnchor(0)
		return c
	}
	t := float32(idx) / max(float32(max(rs.activeCount-1, 1)), 1.0)
	srcN := clampf(st.unravelHead*(1.0-t), 0, float32(total-1))
	_, _, _, c := stitchWorldAnchor(srcN)
	return c
}

func (rs *ropeSim) packInstances() uint32 {
	nAct := rs.activeCount
	if nAct < 2 {
		return 0
	}
	segs := min(nAct-1, maxRopeSegs)
	off := 0
	sStep := float32(1.4)
	for i := 0; i < segs; i++ {
		iPrev := max(0, i-1)
		iNext := min(nAct-1, i+2)
		pPrev := rs.nodes[iPrev]
		p0 := rs.nodes[i]
		p1 := rs.nodes[i+1]
		pNext := rs.nodes[iNext]

		c0 := rs.colorAtNode(i)
		c1 := rs.colorAtNode(i + 1)

		radScale := float32(1.0)
		if i == segs-1 {
			radScale = 0.88
		}
		ao := float32(1.0)
		if p0.y <= rs.floorY+0.25 {
			ao = 0.78
		}
		s0 := float32(i) * sStep
		s1 := float32(i+1) * sStep

		putVec4(rs.instBuf, off, pPrev.x, pPrev.y, pPrev.z, s0)
		putVec4(rs.instBuf, off+16, p0.x, p0.y, p0.z, s1)
		putVec4(rs.instBuf, off+32, p1.x, p1.y, p1.z, radScale)
		putVec4(rs.instBuf, off+48, pNext.x, pNext.y, pNext.z, 1.0)
		putVec4(rs.instBuf, off+64, c0[0], c0[1], c0[2], ao)
		putVec4(rs.instBuf, off+80, c1[0], c1[1], c1[2], 0.0)
		off += 96
	}
	return uint32(segs)
}
