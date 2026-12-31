//go:build wasip1 && wasm

package main

import (
	"encoding/binary"
	"math"
)

type vec3 struct {
	x, y, z float32
}

type mat4 [16]float32

func clampf(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func lerpf(a, b, t float32) float32 {
	return a + (b-a)*t
}

func smoothstepf(e0, e1, x float32) float32 {
	if e1 == e0 {
		if x >= e1 {
			return 1
		}
		return 0
	}
	t := clampf((x-e0)/(e1-e0), 0, 1)
	return t * t * (3 - 2*t)
}

func v3Sub(a, b vec3) vec3 { return vec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func v3Cross(a, b vec3) vec3 {
	return vec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}
func v3Dot(a, b vec3) float32 { return a.x*b.x + a.y*b.y + a.z*b.z }
func v3Norm(a vec3) vec3 {
	l := float32(math.Sqrt(float64(v3Dot(a, a))))
	if l < 1e-6 {
		return vec3{0, 0, 1}
	}
	inv := 1 / l
	return vec3{a.x * inv, a.y * inv, a.z * inv}
}

func mat4Mul(a, b mat4) mat4 {
	var r mat4
	for c := 0; c < 4; c++ {
		for row := 0; row < 4; row++ {
			r[c*4+row] = a[0*4+row]*b[c*4+0] +
				a[1*4+row]*b[c*4+1] +
				a[2*4+row]*b[c*4+2] +
				a[3*4+row]*b[c*4+3]
		}
	}
	return r
}

func mat4Perspective(fovRad, aspect, near, far float32) mat4 {
	f := float32(1.0 / math.Tan(float64(fovRad)*0.5))
	var m mat4
	m[0] = f / max(aspect, 0.05)
	m[5] = f
	m[10] = far / (near - far)
	m[11] = -1
	m[14] = (far * near) / (near - far)
	return m
}

func mat4LookAt(eye, target, up vec3) mat4 {
	f := v3Norm(v3Sub(target, eye))
	s := v3Norm(v3Cross(f, up))
	u := v3Cross(s, f)
	return mat4{
		s.x, u.x, -f.x, 0,
		s.y, u.y, -f.y, 0,
		s.z, u.z, -f.z, 0,
		-v3Dot(s, eye), -v3Dot(u, eye), v3Dot(f, eye), 1,
	}
}

func mat4Project(m mat4, p vec3) (ndcX, ndcY, ndcZ float32, ok bool) {
	cx := m[0]*p.x + m[4]*p.y + m[8]*p.z + m[12]
	cy := m[1]*p.x + m[5]*p.y + m[9]*p.z + m[13]
	cz := m[2]*p.x + m[6]*p.y + m[10]*p.z + m[14]
	cw := m[3]*p.x + m[7]*p.y + m[11]*p.z + m[15]
	if cw <= 1e-4 {
		return 0, 0, 0, false
	}
	inv := 1 / cw
	return cx * inv, cy * inv, cz * inv, true
}

func buildTubeMesh(segU, segV int) ([]byte, []byte, uint32) {
	verts := make([]byte, 0, (segU+1)*(segV+1)*8)
	var tmp [4]byte
	for iu := 0; iu <= segU; iu++ {
		u := float32(iu) / float32(segU)
		for iv := 0; iv <= segV; iv++ {
			v := float32(iv) / float32(segV)
			binary.LittleEndian.PutUint32(tmp[:], math.Float32bits(u))
			verts = append(verts, tmp[:]...)
			binary.LittleEndian.PutUint32(tmp[:], math.Float32bits(v))
			verts = append(verts, tmp[:]...)
		}
	}
	stride := segV + 1
	indices := make([]byte, 0, segU*segV*6*2)
	var itmp [2]byte
	putU16 := func(val int) {
		binary.LittleEndian.PutUint16(itmp[:], uint16(val))
		indices = append(indices, itmp[:]...)
	}
	for iu := 0; iu < segU; iu++ {
		for iv := 0; iv < segV; iv++ {
			a := iu*stride + iv
			b := a + stride
			c := b + 1
			d := a + 1
			putU16(a)
			putU16(b)
			putU16(d)
			putU16(d)
			putU16(b)
			putU16(c)
		}
	}
	return verts, indices, uint32(segU * segV * 6)
}

func buildHairRibbonMesh(segs int) ([]byte, []byte, uint32) {
	verts := make([]byte, 0, (segs+1)*2*8)
	var tmp [4]byte
	for i := 0; i <= segs; i++ {
		t := float32(i) / float32(segs)
		for _, side := range []float32{-1, 1} {
			binary.LittleEndian.PutUint32(tmp[:], math.Float32bits(t))
			verts = append(verts, tmp[:]...)
			binary.LittleEndian.PutUint32(tmp[:], math.Float32bits(side))
			verts = append(verts, tmp[:]...)
		}
	}
	indices := make([]byte, 0, segs*6*2)
	var itmp [2]byte
	putU16 := func(val int) {
		binary.LittleEndian.PutUint16(itmp[:], uint16(val))
		indices = append(indices, itmp[:]...)
	}
	for i := 0; i < segs; i++ {
		a := i * 2
		b := a + 1
		c := a + 2
		d := a + 3
		putU16(a)
		putU16(c)
		putU16(b)
		putU16(b)
		putU16(c)
		putU16(d)
	}
	return verts, indices, uint32(segs * 6)
}

func buildQuadMesh() ([]byte, []byte, uint32) {
	pts := [4][2]float32{{0, 0}, {1, 0}, {0, 1}, {1, 1}}
	verts := make([]byte, 4*8)
	for i, p := range pts {
		binary.LittleEndian.PutUint32(verts[i*8:], math.Float32bits(p[0]))
		binary.LittleEndian.PutUint32(verts[i*8+4:], math.Float32bits(p[1]))
	}
	idxs := [6]uint16{0, 1, 2, 2, 1, 3}
	indices := make([]byte, 12)
	for i, idx := range idxs {
		binary.LittleEndian.PutUint16(indices[i*2:], idx)
	}
	return verts, indices, 6
}

func hashU32(x uint32) uint32 {
	x ^= x >> 16
	x *= 0x7feb352d
	x ^= x >> 15
	x *= 0x846ca68b
	x ^= x >> 16
	return x
}

func hashF32(seed uint32) float32 {
	return float32(hashU32(seed)&0xFFFFFF) / float32(0x1000000)
}

func stitchIndexToRC(n, cols int) (row, i, way, col int) {
	if cols < 1 {
		cols = 1
	}
	row = n / cols
	i = n % cols
	if row%2 == 1 {
		way = 1
		col = i
	} else {
		way = -1
		col = cols - 1 - i
	}
	return
}

func rcToStitchIndex(row, col, cols int) int {
	if row%2 == 1 {
		return row*cols + col
	}
	return row*cols + (cols - 1 - col)
}

func elasticLoopMetrics(aw, ah float32) (long, far, stiff float32) {
	unit := float32(1.48)
	long = (aw + 2*ah) - unit
	if long > 0 {
		far = long * 50.0
		stiff = 0.3 * far * far
	} else {
		far = long * -2.4
		stiff = 0.2 * 0.8 * far * far
	}
	return
}

func solveConservedHeight(aw float32) float32 {
	const baseW = float32(0.62)
	const baseH = float32(0.45)
	const targetLen = float32(1.52)
	dx := aw - baseW
	ah := baseH - dx*0.36
	if dx > 0 {
		ah = baseH / (1.0 + dx*1.12)
	} else {
		ah = baseH + (-dx)*0.92
	}
	_ = targetLen
	return clampf(ah, 0.24, 0.72)
}

func putVec4(dst []byte, off int, a, b, c, d float32) {
	binary.LittleEndian.PutUint32(dst[off:], math.Float32bits(a))
	binary.LittleEndian.PutUint32(dst[off+4:], math.Float32bits(b))
	binary.LittleEndian.PutUint32(dst[off+8:], math.Float32bits(c))
	binary.LittleEndian.PutUint32(dst[off+12:], math.Float32bits(d))
}

func putMat4(dst []byte, off int, m mat4) {
	for i := 0; i < 16; i++ {
		binary.LittleEndian.PutUint32(dst[off+i*4:], math.Float32bits(m[i]))
	}
}

func packStitchInstance(dst []byte, off int, col, row, idx, way float32, r, g, b, seed float32) {
	putVec4(dst, off, col, row, idx, way)
	putVec4(dst, off+16, r, g, b, seed)
}

func packHUDInstance(dst []byte, off int, x0, y0, x1, y1, p0, p1, p2, p3, r, g, b, a float32) {
	putVec4(dst, off, x0, y0, x1, y1)
	putVec4(dst, off+16, p0, p1, p2, p3)
	putVec4(dst, off+32, r, g, b, a)
}

func packHairInstance(dst []byte, off int, a0, a1, a2, a3, b0, b1, b2, b3 float32) {
	putVec4(dst, off, a0, a1, a2, a3)
	putVec4(dst, off+16, b0, b1, b2, b3)
}

func buildFabricHairInstances(cols, rows int, cellW, cellH float32, colors [][3]float32, hairsPerStitch int) ([]byte, uint32) {
	total := cols * rows * hairsPerStitch
	buf := make([]byte, total*32)
	off := 0
	count := uint32(0)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			colRGB := colors[r*cols+c]
			n := rcToStitchIndex(r, c, cols)
			for h := 0; h < hairsPerStitch; h++ {
				seed := uint32(r*1999 + c*137 + h*31 + 11)
				u := 0.14 + hashF32(seed+1)*0.72
				phi := hashF32(seed+2) * 6.2831853
				edgeBoost := float32(0)
				if r == 0 || r == rows-1 || c == 0 || c == cols-1 {
					edgeBoost = 1.0
				}
				length := 0.24 + hashF32(seed+3)*0.34 + edgeBoost*0.18
				packHairInstance(
					buf, off,
					float32(c), float32(r), float32(n), u,
					phi, length, colRGB[0]*0.33+colRGB[1]*0.5+colRGB[2]*0.17, hashF32(seed+4),
				)
				off += 32
				count++
			}
		}
	}
	return buf, count
}

func buildYarnHairInstances(plyCount, hairsPerPly, fluffCount int) ([]byte, uint32) {
	total := plyCount*hairsPerPly + fluffCount
	buf := make([]byte, total*32)
	off := 0
	count := uint32(0)
	for p := 0; p < plyCount; p++ {
		for h := 0; h < hairsPerPly; h++ {
			seed := uint32(p*7919 + h*193 + 5)
			ang := (float32(h) / float32(hairsPerPly)) * 6.2831853
			jitter := (hashF32(seed+1) - 0.5) * 0.14
			radScale := 1.015 + hashF32(seed+2)*0.045
			hero := float32(0)
			if p == 0 && h == 7 {
				hero = 1.0
			}
			phase := hashF32(seed+3) * 0.35
			packHairInstance(
				buf, off,
				float32(p), ang+jitter, radScale, hero,
				phase, 0.0, hashF32(seed+4), hashF32(seed+5),
			)
			off += 32
			count++
		}
	}
	for f := 0; f < fluffCount; f++ {
		seed := uint32(f*3571 + 991)
		xNorm := hashF32(seed+1)*2.0 - 1.0
		ang := hashF32(seed+2) * 6.2831853
		length := 0.18 + hashF32(seed+3)*0.48
		curl := (hashF32(seed+4) - 0.5) * 3.0
		slant := (hashF32(seed+5) - 0.5) * 1.9
		thickness := 0.38 + hashF32(seed+6)*0.45
		packHairInstance(
			buf, off,
			xNorm, ang, length, curl,
			slant, 1.0, thickness, hashF32(seed+7),
		)
		off += 32
		count++
	}
	return buf, count
}

func sampleTriangleDemo(cols, rows int) [][3]float32 {
	out := make([][3]float32, cols*rows)
	for r := 0; r < rows; r++ {
		v := (float32(r) + 0.5) / float32(rows)
		for c := 0; c < cols; c++ {
			u := (float32(c) + 0.5) / float32(cols)
			top := float32(0.11)
			bot := float32(0.84)
			inTri := false
			if v >= top && v <= bot {
				t := (v - top) / (bot - top)
				halfW := t * 0.375
				if math.Abs(float64(u-0.5)) <= float64(halfW) {
					inTri = true
				}
			}
			if inTri {
				out[r*cols+c] = [3]float32{0.89, 0.89, 0.88}
			} else {
				out[r*cols+c] = [3]float32{0.23, 0.235, 0.23}
			}
		}
	}
	return out
}

func sampleImageToGrid(rgba []byte, imgW, imgH, cols, rows int) ([][3]float32, [3]float32, [3]float32) {
	out := make([][3]float32, cols*rows)
	if imgW <= 0 || imgH <= 0 || len(rgba) < imgW*imgH*4 {
		demo := sampleTriangleDemo(cols, rows)
		return demo, [3]float32{0.23, 0.235, 0.23}, [3]float32{0.89, 0.89, 0.88}
	}
	var sumR, sumG, sumB float64
	var accRGB [3]float32
	var bestLum float32
	for r := 0; r < rows; r++ {
		y0 := (r * imgH) / rows
		y1 := ((r + 1) * imgH) / rows
		if y1 <= y0 {
			y1 = min(imgH, y0+1)
		}
		for c := 0; c < cols; c++ {
			x0 := (c * imgW) / cols
			x1 := ((c + 1) * imgW) / cols
			if x1 <= x0 {
				x1 = min(imgW, x0+1)
			}
			var cr, cg, cb float64
			var cnt float64
			for y := y0; y < y1; y++ {
				rowOff := y * imgW * 4
				for x := x0; x < x1; x++ {
					p := rowOff + x*4
					a := float64(rgba[p+3]) / 255.0
					pr := (float64(rgba[p]) / 255.0) * a
					pg := (float64(rgba[p+1]) / 255.0) * a
					pb := (float64(rgba[p+2]) / 255.0) * a
					cr += pr + 0.08*(1.0-a)
					cg += pg + 0.08*(1.0-a)
					cb += pb + 0.08*(1.0-a)
					cnt++
				}
			}
			if cnt <= 0 {
				cnt = 1
			}
			fr := float32(cr / cnt)
			fg := float32(cg / cnt)
			fb := float32(cb / cnt)
			luma := fr*0.299 + fg*0.587 + fb*0.114
			sat := max(max(fr, fg), fb) - min(min(fr, fg), fb)
			score := sat*0.8 + luma*0.25
			if score > bestLum && luma > 0.14 {
				bestLum = score
				accRGB = [3]float32{fr, fg, fb}
			}
			sumR += float64(fr)
			sumG += float64(fg)
			sumB += float64(fb)
			out[r*cols+c] = [3]float32{fr, fg, fb}
		}
	}
	n := float64(cols * rows)
	avg := [3]float32{float32(sumR / n), float32(sumG / n), float32(sumB / n)}
	if bestLum < 0.08 {
		accRGB = [3]float32{0.35, 0.62, 1.0}
	}
	return out, avg, accRGB
}
