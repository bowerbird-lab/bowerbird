//go:build wasip1 && wasm

package main

import (
	"encoding/base64"
	"encoding/binary"
	"math"
	"strconv"
	"strings"
)

const (
	caseHalfW  float32 = 0.57
	caseHalfH  float32 = 0.50
	caseHalfD  float32 = 0.044
	artMinX    float32 = -0.440
	artMaxX    float32 = 0.542
	artMinY    float32 = -0.480
	artMaxY    float32 = 0.480
	artZ       float32 = 0.020
	frameFront float32 = 0.044
	frameBack  float32 = -0.044
)

type meshBuilder struct {
	verts []float32
	idxs  []uint32
}

func (m *meshBuilder) addQuad(
	p0, p1, p2, p3 [3]float32,
	n [3]float32,
	u0, v0, u1, v1 float32,
) {
	base := uint32(len(m.verts) / 8)
	m.verts = append(m.verts,
		p0[0], p0[1], p0[2], n[0], n[1], n[2], u0, v0,
		p1[0], p1[1], p1[2], n[0], n[1], n[2], u1, v0,
		p2[0], p2[1], p2[2], n[0], n[1], n[2], u1, v1,
		p3[0], p3[1], p3[2], n[0], n[1], n[2], u0, v1,
	)
	m.idxs = append(m.idxs,
		base, base+2, base+1,
		base, base+3, base+2,
	)
}

func (m *meshBuilder) addBox(x0, y0, z0, x1, y1, z1 float32) {
	m.addQuad(
		[3]float32{x0, y1, z1}, [3]float32{x1, y1, z1},
		[3]float32{x1, y0, z1}, [3]float32{x0, y0, z1},
		[3]float32{0, 0, 1}, 0, 0, 1, 1,
	)
	m.addQuad(
		[3]float32{x1, y1, z0}, [3]float32{x0, y1, z0},
		[3]float32{x0, y0, z0}, [3]float32{x1, y0, z0},
		[3]float32{0, 0, -1}, 0, 0, 1, 1,
	)
	m.addQuad(
		[3]float32{x1, y1, z1}, [3]float32{x1, y1, z0},
		[3]float32{x1, y0, z0}, [3]float32{x1, y0, z1},
		[3]float32{1, 0, 0}, 0, 0, 1, 1,
	)
	m.addQuad(
		[3]float32{x0, y1, z0}, [3]float32{x0, y1, z1},
		[3]float32{x0, y0, z1}, [3]float32{x0, y0, z0},
		[3]float32{-1, 0, 0}, 0, 0, 1, 1,
	)
	m.addQuad(
		[3]float32{x0, y1, z0}, [3]float32{x1, y1, z0},
		[3]float32{x1, y1, z1}, [3]float32{x0, y1, z1},
		[3]float32{0, 1, 0}, 0, 0, 1, 1,
	)
	m.addQuad(
		[3]float32{x0, y0, z1}, [3]float32{x1, y0, z1},
		[3]float32{x1, y0, z0}, [3]float32{x0, y0, z0},
		[3]float32{0, -1, 0}, 0, 0, 1, 1,
	)
}

func (m *meshBuilder) encodeVerticesBase64() string {
	buf := make([]byte, len(m.verts)*4)
	for i, v := range m.verts {
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(v))
	}
	return base64.StdEncoding.EncodeToString(buf)
}

func (m *meshBuilder) encodeIndicesBase64() string {
	buf := make([]byte, len(m.idxs)*4)
	for i, v := range m.idxs {
		binary.LittleEndian.PutUint32(buf[i*4:], v)
	}
	return base64.StdEncoding.EncodeToString(buf)
}

func computeCoverUV(srcW, srcH int, dstAspect float32) (u0, v0, u1, v1 float32) {
	u0, v0, u1, v1 = 0, 0, 1, 1
	if srcW <= 0 || srcH <= 0 || dstAspect <= 0 {
		return
	}
	srcAspect := float32(srcW) / float32(srcH)
	if srcAspect > dstAspect {
		span := dstAspect / srcAspect
		u0 = (1 - span) * 0.5
		u1 = 1 - u0
	} else if srcAspect < dstAspect {
		span := srcAspect / dstAspect
		v0 = (1 - span) * 0.5
		v1 = 1 - v0
	}
	return
}

func parseHexColorRGB(raw string, fallback [3]float32) [3]float32 {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) == 8 {
		s = s[:6]
	}
	if len(s) != 6 {
		return fallback
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return fallback
	}
	return [3]float32{
		float32((v>>16)&0xFF) / 255.0,
		float32((v>>8)&0xFF) / 255.0,
		float32(v&0xFF) / 255.0,
	}
}

func buildAcrylicFrameGeometry() (vertsB64, idxsB64 string, vertCount, triCount int) {
	var m meshBuilder
	m.addBox(-caseHalfW, caseHalfH-0.009, 0.032, caseHalfW, caseHalfH, frameFront-0.002)
	m.addBox(-caseHalfW, -caseHalfH, 0.032, caseHalfW, -caseHalfH+0.009, frameFront-0.002)
	m.addBox(caseHalfW-0.009, -caseHalfH, 0.032, caseHalfW, caseHalfH, frameFront-0.002)
	m.addBox(-caseHalfW, -caseHalfH, 0.032, -caseHalfW+0.009, caseHalfH, frameFront-0.002)
	m.addBox(-caseHalfW, caseHalfH-0.008, frameBack, caseHalfW, caseHalfH, frameBack+0.008)
	m.addBox(caseHalfW-0.008, -caseHalfH, frameBack, caseHalfW, caseHalfH, frameBack+0.008)
	m.addBox(-0.452, artMinY, 0.016, artMinX, artMaxY, 0.034)
	m.addBox(-0.558, 0.31, 0.028, -0.538, 0.43, 0.040)
	m.addBox(-0.558, -0.43, 0.028, -0.538, -0.31, 0.040)
	m.addBox(-0.18, 0.468, 0.024, -0.10, 0.482, 0.036)
	m.addBox(0.24, 0.468, 0.024, 0.32, 0.482, 0.036)
	m.addBox(-0.18, -0.482, 0.024, -0.10, -0.468, 0.036)
	m.addBox(0.24, -0.482, 0.024, 0.32, -0.468, 0.036)
	return m.encodeVerticesBase64(), m.encodeIndicesBase64(), len(m.verts) / 8, len(m.idxs) / 3
}

func buildTrayShellGeometry() (vertsB64, idxsB64 string, vertCount, triCount int) {
	var m meshBuilder
	m.addBox(-0.450, -0.482, -0.028, 0.544, 0.482, 0.014)
	for i := 0; i < 10; i++ {
		y := -0.42 + float32(i)*0.093
		m.addBox(-0.538, y-0.0035, 0.010, -0.456, y+0.0035, 0.022)
	}
	return m.encodeVerticesBase64(), m.encodeIndicesBase64(), len(m.verts) / 8, len(m.idxs) / 3
}

func buildEdgeAccentGeometry() (vertsB64, idxsB64 string, vertCount, triCount int) {
	var m meshBuilder
	m.addBox(0.540, -0.478, -0.030, 0.556, 0.478, 0.018)
	m.addBox(-0.440, 0.476, -0.030, 0.552, 0.492, 0.018)
	m.addBox(-0.440, -0.492, -0.030, 0.552, -0.476, 0.018)
	m.addBox(-0.552, -0.476, -0.030, -0.452, 0.476, 0.008)
	return m.encodeVerticesBase64(), m.encodeIndicesBase64(), len(m.verts) / 8, len(m.idxs) / 3
}

func buildCoverArtworkGeometryMode(srcW, srcH int, autoCrop bool) (vertsB64, idxsB64 string, vertCount, triCount int) {
	var m meshBuilder
	dstAspect := (artMaxX - artMinX) / (artMaxY - artMinY)
	if autoCrop || srcW <= 0 || srcH <= 0 {
		u0, v0, u1, v1 := computeCoverUV(srcW, srcH, dstAspect)
		m.addQuad(
			[3]float32{artMinX, artMaxY, artZ},
			[3]float32{artMaxX, artMaxY, artZ},
			[3]float32{artMaxX, artMinY, artZ},
			[3]float32{artMinX, artMinY, artZ},
			[3]float32{0, 0, 1},
			u0, v0, u1, v1,
		)
	} else {
		srcAspect := float32(srcW) / float32(srcH)
		boxW := artMaxX - artMinX
		boxH := artMaxY - artMinY
		cx := (artMinX + artMaxX) * 0.5
		cy := (artMinY + artMaxY) * 0.5
		w, h := boxW, boxH
		if srcAspect > dstAspect {
			h = boxW / srcAspect
		} else {
			w = boxH * srcAspect
		}
		m.addQuad(
			[3]float32{cx - w*0.5, cy + h*0.5, artZ},
			[3]float32{cx + w*0.5, cy + h*0.5, artZ},
			[3]float32{cx + w*0.5, cy - h*0.5, artZ},
			[3]float32{cx - w*0.5, cy - h*0.5, artZ},
			[3]float32{0, 0, 1},
			0, 0, 1, 1,
		)
	}
	return m.encodeVerticesBase64(), m.encodeIndicesBase64(), len(m.verts) / 8, len(m.idxs) / 3
}

func buildGlassShellGeometry() (vertsB64, idxsB64 string, vertCount, triCount int) {
	var m meshBuilder
	pad := float32(0.014)
	gzFront := frameFront + 0.010
	gzBack := frameBack - 0.008
	m.addBox(-caseHalfW-pad, -caseHalfH-pad, gzBack, caseHalfW+pad, caseHalfH+pad, gzFront)
	m.addBox(-caseHalfW-pad, artMaxY+0.002, 0.018, caseHalfW+pad, caseHalfH+pad, gzFront)
	m.addBox(artMaxX+0.002, -caseHalfH-pad, 0.018, caseHalfW+pad, caseHalfH+pad, gzFront)
	m.addBox(-caseHalfW-pad, -caseHalfH-pad, 0.012, -0.448, caseHalfH+pad, gzFront)
	return m.encodeVerticesBase64(), m.encodeIndicesBase64(), len(m.verts) / 8, len(m.idxs) / 3
}
