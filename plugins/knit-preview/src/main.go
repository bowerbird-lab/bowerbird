//go:build wasip1 && wasm

package main

import (
	"fmt"
	"math"
	"strconv"

	"bowerbird/pkg/wasmplugin"
)

const (
	elasticCols  = 7
	elasticRows  = 3
	maxShadowHUD = 16
	maxFrontHUD  = 256
)

type gpuHandles struct {
	ready bool

	knitShader uint32
	ropeShader uint32
	yarnShader uint32
	hairShader uint32
	hudShader  uint32

	knitPipe uint32
	ropePipe uint32
	yarnPipe uint32
	hairPipe uint32
	hudPipe  uint32

	knitUniform uint32
	ropeUniform uint32
	yarnUniform uint32
	hairUniform uint32
	hudUniform  uint32

	knitBG uint32
	ropeBG uint32
	yarnBG uint32
	hairBG uint32
	hudBG  uint32

	stitchVB     uint32
	stitchIB     uint32
	stitchIC     uint32
	medStitchVB  uint32
	medStitchIB  uint32
	medStitchIC  uint32
	fineStitchVB uint32
	fineStitchIB uint32
	fineStitchIC uint32
	closeupVB    uint32
	closeupIB   uint32
	closeupIC   uint32
	ropeSegVB   uint32
	ropeSegIB   uint32
	ropeSegIC   uint32
	ropeInstBuf uint32
	ropeSegCount uint32
	hairVB      uint32
	hairIB      uint32
	hairIC      uint32
	macroHairVB uint32
	macroHairIB uint32
	macroHairIC uint32
	quadVB      uint32
	quadIB      uint32
	quadIC      uint32
	yarnPlyInst uint32

	stitchInstBuf     uint32
	stitchCount       uint32
	elasticInstBuf    uint32
	elasticCount      uint32
	fabricHairInstBuf uint32
	fabricHairCount   uint32
	yarnHairInstBuf   uint32
	yarnHairCount     uint32

	shadowHUDBuf uint32
	frontHUDBuf  uint32
}

type knitState struct {
	gpu gpuHandles

	imgRGBA   []byte
	imgW      int
	imgH      int
	hasImage  bool
	gridColor [][3]float32
	avgColor  [3]float32
	accColor  [3]float32

	mode          string
	density       string
	thickness     string
	fluff         string
	source        string
	backdrop      string
	yarnLayer     string
	shaderSolid   bool
	wireframe     bool
	autoWeave     bool
	anatomyPreset string

	cols  int
	rows  int
	cellW float32
	cellH float32

	viewW float64
	viewH float64
	time  float32

	unravelHead   float32
	unravelTarget float32
	tailTipX      float32
	tailTipY      float32
	tailPull      float32
	rope          ropeSim

	foldAmt    float32
	foldTarget float32
	wireBlend  float32

	hoverStitch int
	hoverX      float32
	hoverY      float32
	pointerX    float32
	pointerY    float32
	pointerDown bool
	dragKind    string
	dragStartX  float32
	dragStartY  float32
	dragBaseA   float32
	dragBaseB   float32

	elasticW     float32
	elasticWGoal float32

	anatomyYaw      float32
	anatomyYawGoal  float32
	anatomyPitch    float32
	anatomyPitchG   float32
	anatomyWaveMix  float32

	zoom     float32
	zoomGoal float32
	panX     float32
	panY     float32
	panXGoal float32
	panYGoal float32

	yarnPhase      float32
	yarnPlyVis     float32
	yarnHairsVis   float32
	yarnFluffVis   float32
	yarnSolidBlend float32
	lampX          float32
	lampXGoal      float32
	lampY          float32

	tiltYaw   float32
	tiltPitch float32
	lightX    float32
	lightY    float32

	lastCmdSig      string
	shadowHUDCount  uint32
	frontHUDCount   uint32
	frameCount      int
	lastUIPushFrame int
	lastUIKey       string
	dirtyUI         bool
	lastVP          mat4
}

var st = knitState{
	mode:          "knit",
	density:       "36",
	thickness:     "balanced",
	fluff:         "soft",
	source:        "image",
	backdrop:      "obsidian",
	yarnLayer:     "fluff",
	autoWeave:     true,
	anatomyPreset: "front",

	cols:  36,
	rows:  36,
	cellW: 0.333,
	cellH: 0.29,

	viewW: 1024,
	viewH: 700,

	elasticW:     0.62,
	elasticWGoal: 0.62,

	zoom:     1.0,
	zoomGoal: 1.0,

	yarnPlyVis:   1.0,
	yarnHairsVis: 1.0,
	yarnFluffVis: 1.0,
	lampX:        0.0,
	lampXGoal:    0.0,
	lampY:        0.86,
	lightX:       -0.45,
	lightY:       0.62,
}

func backdropRGB() [3]float32 {
	switch st.backdrop {
	case "charcoal":
		return [3]float32{0.09, 0.095, 0.105}
	case "warm":
		return [3]float32{0.075, 0.062, 0.056}
	default:
		return [3]float32{0.024, 0.024, 0.026}
	}
}

func thicknessFactor() float32 {
	switch st.thickness {
	case "fine":
		return 0.145
	case "chunky":
		return 0.205
	default:
		return 0.175
	}
}

func fluffFactor() float32 {
	switch st.fluff {
	case "off":
		return 0.0
	case "fuzzy":
		return 1.25
	default:
		return 0.68
	}
}

func initGPUResources() error {
	g := &st.gpu
	if g.ready {
		return nil
	}
	var err error
	if g.knitShader, err = wasmplugin.GPUCreateShader(knitWGSL); err != nil {
		return err
	}
	if g.ropeShader, err = wasmplugin.GPUCreateShader(ropeWGSL); err != nil {
		return err
	}
	if g.yarnShader, err = wasmplugin.GPUCreateShader(yarnWGSL); err != nil {
		return err
	}
	if g.hairShader, err = wasmplugin.GPUCreateShader(hairWGSL); err != nil {
		return err
	}
	if g.hudShader, err = wasmplugin.GPUCreateShader(hudWGSL); err != nil {
		return err
	}

	uniformLayout := []map[string]any{
		{"binding": 0, "type": "uniform"},
	}

	if g.knitPipe, err = wasmplugin.GPUCreatePipeline(map[string]any{
		"shader":       g.knitShader,
		"blend":        "opaque",
		"topology":     "triangle-list",
		"cull":         "none",
		"depthTest":    true,
		"depthWrite":   true,
		"depthCompare": "less-equal",
		"vertexBuffers": []any{
			map[string]any{
				"stride": 8,
				"attributes": []any{
					map[string]any{"location": 0, "offset": 0, "format": "float32x2"},
				},
			},
			map[string]any{
				"stride":   32,
				"stepMode": "instance",
				"attributes": []any{
					map[string]any{"location": 1, "offset": 0, "format": "float32x4"},
					map[string]any{"location": 2, "offset": 16, "format": "float32x4"},
				},
			},
		},
		"bindGroups": []any{uniformLayout},
	}); err != nil {
		return err
	}

	if g.ropePipe, err = wasmplugin.GPUCreatePipeline(map[string]any{
		"shader":       g.ropeShader,
		"blend":        "opaque",
		"topology":     "triangle-list",
		"cull":         "none",
		"depthTest":    true,
		"depthWrite":   true,
		"depthCompare": "less-equal",
		"vertexBuffers": []any{
			map[string]any{
				"stride": 8,
				"attributes": []any{
					map[string]any{"location": 0, "offset": 0, "format": "float32x2"},
				},
			},
			map[string]any{
				"stride":   96,
				"stepMode": "instance",
				"attributes": []any{
					map[string]any{"location": 1, "offset": 0, "format": "float32x4"},
					map[string]any{"location": 2, "offset": 16, "format": "float32x4"},
					map[string]any{"location": 3, "offset": 32, "format": "float32x4"},
					map[string]any{"location": 4, "offset": 48, "format": "float32x4"},
					map[string]any{"location": 5, "offset": 64, "format": "float32x4"},
					map[string]any{"location": 6, "offset": 80, "format": "float32x4"},
				},
			},
		},
		"bindGroups": []any{uniformLayout},
	}); err != nil {
		return err
	}

	if g.yarnPipe, err = wasmplugin.GPUCreatePipeline(map[string]any{
		"shader":       g.yarnShader,
		"blend":        "opaque",
		"topology":     "triangle-list",
		"cull":         "none",
		"depthTest":    true,
		"depthWrite":   true,
		"depthCompare": "less-equal",
		"vertexBuffers": []any{
			map[string]any{
				"stride": 8,
				"attributes": []any{
					map[string]any{"location": 0, "offset": 0, "format": "float32x2"},
				},
			},
			map[string]any{
				"stride":   16,
				"stepMode": "instance",
				"attributes": []any{
					map[string]any{"location": 1, "offset": 0, "format": "float32x4"},
				},
			},
		},
		"bindGroups": []any{uniformLayout},
	}); err != nil {
		return err
	}

	if g.hairPipe, err = wasmplugin.GPUCreatePipeline(map[string]any{
		"shader":       g.hairShader,
		"blend":        "alpha",
		"topology":     "triangle-list",
		"cull":         "none",
		"depthTest":    true,
		"depthWrite":   false,
		"depthCompare": "less-equal",
		"vertexBuffers": []any{
			map[string]any{
				"stride": 8,
				"attributes": []any{
					map[string]any{"location": 0, "offset": 0, "format": "float32x2"},
				},
			},
			map[string]any{
				"stride":   32,
				"stepMode": "instance",
				"attributes": []any{
					map[string]any{"location": 1, "offset": 0, "format": "float32x4"},
					map[string]any{"location": 2, "offset": 16, "format": "float32x4"},
				},
			},
		},
		"bindGroups": []any{uniformLayout},
	}); err != nil {
		return err
	}

	if g.hudPipe, err = wasmplugin.GPUCreatePipeline(map[string]any{
		"shader":     g.hudShader,
		"blend":      "alpha",
		"topology":   "triangle-list",
		"cull":       "none",
		"depthTest":  false,
		"depthWrite": false,
		"vertexBuffers": []any{
			map[string]any{
				"stride": 8,
				"attributes": []any{
					map[string]any{"location": 0, "offset": 0, "format": "float32x2"},
				},
			},
			map[string]any{
				"stride":   48,
				"stepMode": "instance",
				"attributes": []any{
					map[string]any{"location": 1, "offset": 0, "format": "float32x4"},
					map[string]any{"location": 2, "offset": 16, "format": "float32x4"},
					map[string]any{"location": 3, "offset": 32, "format": "float32x4"},
				},
			},
		},
		"bindGroups": []any{uniformLayout},
	}); err != nil {
		return err
	}

	if g.knitUniform, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferUniform, 208, nil); err != nil {
		return err
	}
	if g.ropeUniform, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferUniform, 144, nil); err != nil {
		return err
	}
	if g.yarnUniform, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferUniform, 160, nil); err != nil {
		return err
	}
	if g.hairUniform, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferUniform, 160, nil); err != nil {
		return err
	}
	if g.hudUniform, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferUniform, 16, nil); err != nil {
		return err
	}

	if g.knitBG, err = wasmplugin.GPUCreateBindGroup(g.knitPipe, 0, []map[string]any{{"binding": 0, "buffer": g.knitUniform}}); err != nil {
		return err
	}
	if g.ropeBG, err = wasmplugin.GPUCreateBindGroup(g.ropePipe, 0, []map[string]any{{"binding": 0, "buffer": g.ropeUniform}}); err != nil {
		return err
	}
	if g.yarnBG, err = wasmplugin.GPUCreateBindGroup(g.yarnPipe, 0, []map[string]any{{"binding": 0, "buffer": g.yarnUniform}}); err != nil {
		return err
	}
	if g.hairBG, err = wasmplugin.GPUCreateBindGroup(g.hairPipe, 0, []map[string]any{{"binding": 0, "buffer": g.hairUniform}}); err != nil {
		return err
	}
	if g.hudBG, err = wasmplugin.GPUCreateBindGroup(g.hudPipe, 0, []map[string]any{{"binding": 0, "buffer": g.hudUniform}}); err != nil {
		return err
	}

	sv, si, sic := buildTubeMesh(18, 8)
	if g.stitchVB, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferVertex, uint32(len(sv)), sv); err != nil {
		return err
	}
	if g.stitchIB, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferIndex, uint32(len(si)), si); err != nil {
		return err
	}
	g.stitchIC = sic

	mv, mi, mic := buildTubeMesh(12, 6)
	if g.medStitchVB, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferVertex, uint32(len(mv)), mv); err != nil {
		return err
	}
	if g.medStitchIB, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferIndex, uint32(len(mi)), mi); err != nil {
		return err
	}
	g.medStitchIC = mic

	fv, fi, fic := buildTubeMesh(8, 5)
	if g.fineStitchVB, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferVertex, uint32(len(fv)), fv); err != nil {
		return err
	}
	if g.fineStitchIB, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferIndex, uint32(len(fi)), fi); err != nil {
		return err
	}
	g.fineStitchIC = fic

	cv, ci, cic := buildTubeMesh(42, 16)
	if g.closeupVB, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferVertex, uint32(len(cv)), cv); err != nil {
		return err
	}
	if g.closeupIB, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferIndex, uint32(len(ci)), ci); err != nil {
		return err
	}
	g.closeupIC = cic

	rv, ri, ric := buildTubeMesh(3, 10)
	if g.ropeSegVB, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferVertex, uint32(len(rv)), rv); err != nil {
		return err
	}
	if g.ropeSegIB, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferIndex, uint32(len(ri)), ri); err != nil {
		return err
	}
	g.ropeSegIC = ric
	if g.ropeInstBuf, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferVertex, maxRopeSegs*96, nil); err != nil {
		return err
	}

	hv, hi, hic := buildHairRibbonMesh(8)
	if g.hairVB, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferVertex, uint32(len(hv)), hv); err != nil {
		return err
	}
	if g.hairIB, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferIndex, uint32(len(hi)), hi); err != nil {
		return err
	}
	g.hairIC = hic

	mhv, mhi, mhic := buildHairRibbonMesh(56)
	if g.macroHairVB, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferVertex, uint32(len(mhv)), mhv); err != nil {
		return err
	}
	if g.macroHairIB, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferIndex, uint32(len(mhi)), mhi); err != nil {
		return err
	}
	g.macroHairIC = mhic

	qv, qi, qic := buildQuadMesh()
	if g.quadVB, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferVertex, uint32(len(qv)), qv); err != nil {
		return err
	}
	if g.quadIB, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferIndex, uint32(len(qi)), qi); err != nil {
		return err
	}
	g.quadIC = qic

	plyBuf := make([]byte, 3*16)
	putVec4(plyBuf, 0, 0, 0, 0, 0)
	putVec4(plyBuf, 16, 1, 0, 0, 0)
	putVec4(plyBuf, 32, 2, 0, 0, 0)
	if g.yarnPlyInst, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferVertex, uint32(len(plyBuf)), plyBuf); err != nil {
		return err
	}

	yhData, yhCount := buildYarnHairInstances(3, 96, 260)
	if g.yarnHairInstBuf, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferVertex, uint32(len(yhData)), yhData); err != nil {
		return err
	}
	g.yarnHairCount = yhCount

	if g.shadowHUDBuf, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferVertex, maxShadowHUD*48, nil); err != nil {
		return err
	}
	if g.frontHUDBuf, err = wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferVertex, maxFrontHUD*48, nil); err != nil {
		return err
	}

	g.ready = true
	return nil
}

func rebuildStitchBuffers(resetWeave bool) {
	if !st.gpu.ready {
		return
	}
	cols, err := strconv.Atoi(st.density)
	if err != nil || cols < 16 {
		cols = 36
	}
	if cols > 160 {
		cols = 160
	}
	aspect := float32(1.0)
	if st.source != "demo" && st.hasImage && st.imgW > 0 && st.imgH > 0 {
		aspect = clampf(float32(st.imgW)/float32(st.imgH), 0.5, 2.2)
	}
	cellW := float32(12.0) / float32(cols)
	cellH := cellW * 0.87
	rows := int(math.Round(float64(float32(cols) / aspect * (cellW / cellH))))
	if rows < 14 {
		rows = 14
	}
	if rows > 160 {
		rows = 160
	}
	st.cols = cols
	st.rows = rows
	st.cellW = cellW
	st.cellH = cellH

	if st.source == "demo" || !st.hasImage {
		st.gridColor = sampleTriangleDemo(cols, rows)
		st.avgColor = [3]float32{0.23, 0.235, 0.23}
		st.accColor = [3]float32{0.89, 0.89, 0.88}
	} else {
		st.gridColor, st.avgColor, st.accColor = sampleImageToGrid(st.imgRGBA, st.imgW, st.imgH, cols, rows)
	}

	total := cols * rows
	instBuf := make([]byte, total*32)
	off := 0
	for n := 0; n < total; n++ {
		row, _, way, col := stitchIndexToRC(n, cols)
		c := st.gridColor[row*cols+col]
		seed := hashF32(uint32(n*2654435761 + 17))
		packStitchInstance(instBuf, off, float32(col), float32(row), float32(n), float32(way), c[0], c[1], c[2], seed)
		off += 32
	}

	if st.gpu.stitchInstBuf != 0 {
		_ = wasmplugin.GPURelease(st.gpu.stitchInstBuf)
	}
	if b, bErr := wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferVertex, uint32(len(instBuf)), instBuf); bErr == nil {
		st.gpu.stitchInstBuf = b
		st.gpu.stitchCount = uint32(total)
	}

	eBuf := make([]byte, elasticCols*elasticRows*32)
	eOff := 0
	sr0 := max(0, (rows-elasticRows)/2)
	sc0 := max(0, (cols-elasticCols)/2)
	for er := 0; er < elasticRows; er++ {
		for ec := 0; ec < elasticCols; ec++ {
			gr := min(rows-1, sr0+er)
			gc := min(cols-1, sc0+ec)
			colRGB := st.gridColor[gr*cols+gc]
			lum := colRGB[0]*0.3 + colRGB[1]*0.58 + colRGB[2]*0.12
			cVal := lerpf(0.32, 0.82, clampf(lum, 0, 1))
			en := rcToStitchIndex(er, ec, elasticCols)
			way := float32(-1)
			if er%2 == 1 {
				way = 1
			}
			packStitchInstance(eBuf, eOff, float32(ec), float32(er), float32(en), way, cVal, cVal, cVal, hashF32(uint32(en*131+7)))
			eOff += 32
		}
	}
	if st.gpu.elasticInstBuf != 0 {
		_ = wasmplugin.GPURelease(st.gpu.elasticInstBuf)
	}
	if b, bErr := wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferVertex, uint32(len(eBuf)), eBuf); bErr == nil {
		st.gpu.elasticInstBuf = b
		st.gpu.elasticCount = elasticCols * elasticRows
	}

	hairsPer := 2
	if st.fluff == "fuzzy" {
		hairsPer = 4
	} else if st.fluff == "off" {
		hairsPer = 1
	}
	maxTotalHairs := 3600
	if total*hairsPer > maxTotalHairs {
		hairsPer = max(1, maxTotalHairs/max(total, 1))
	}
	if st.cols <= 96 {
		fhData, fhCount := buildFabricHairInstances(cols, rows, cellW, cellH, st.gridColor, hairsPer)
		if st.gpu.fabricHairInstBuf != 0 {
			_ = wasmplugin.GPURelease(st.gpu.fabricHairInstBuf)
		}
		if b, bErr := wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferVertex, uint32(len(fhData)), fhData); bErr == nil {
			st.gpu.fabricHairInstBuf = b
			st.gpu.fabricHairCount = fhCount
		}
	} else {
		if st.gpu.fabricHairInstBuf != 0 {
			_ = wasmplugin.GPURelease(st.gpu.fabricHairInstBuf)
			st.gpu.fabricHairInstBuf = 0
		}
		st.gpu.fabricHairCount = 0
	}

	if st.hoverStitch >= total {
		st.hoverStitch = total / 3
	}
	if st.hoverStitch <= 0 {
		st.hoverStitch = max(0, total/4)
	}
	if resetWeave {
		if st.autoWeave && st.mode == "knit" {
			st.unravelHead = float32(total) * 0.42
			st.unravelTarget = 0
		} else {
			st.unravelHead = 0
			st.unravelTarget = 0
		}
	} else {
		st.unravelHead = clampf(st.unravelHead, 0, float32(total))
		st.unravelTarget = clampf(st.unravelTarget, 0, float32(total))
	}
	st.rope.reset()
	st.lastCmdSig = ""
	st.dirtyUI = true
}

func computeShaderReadout() (along, faces, bright float32) {
	lx := st.lampX
	dx := -lx
	dy := st.lampY
	inv := float32(1.0 / math.Sqrt(float64(dx*dx+dy*dy+1.6)))
	hx := dx * inv
	hy := dy * inv
	hz := 1.25 * inv
	rx, ry, rz := float32(0.86), float32(0.46), float32(0.21)
	along = clampf(rx*hx+ry*hy+rz*hz, -1, 1)
	faces = clampf(0.58*hy+0.81*hz, 0, 1)
	p := float32(7.6)
	bright = float32(math.Pow(float64(max(float32(0), 1.0-along*along)), float64(p))) * faces * faces
	return
}

func projectWorldToPx(vp mat4, p vec3) (x, y float32, ok bool) {
	nx, ny, _, valid := mat4Project(vp, p)
	if !valid {
		return 0, 0, false
	}
	return (nx*0.5 + 0.5) * float32(st.viewW), (0.5 - ny*0.5) * float32(st.viewH), true
}

func submitPipelineCommands() {
	g := &st.gpu
	if !g.ready {
		return
	}
	bg := backdropRGB()
	var cmds []map[string]any
	cmds = append(cmds, map[string]any{
		"op":         "clear",
		"color":      []any{bg[0], bg[1], bg[2], 1.0},
		"depth":      true,
		"clearDepth": 1.0,
	})

	showFabricHair := g.fabricHairInstBuf != 0 && g.fabricHairCount > 0 && st.mode == "knit" && st.fluff != "off" && st.wireBlend < 0.75
	sig := fmt.Sprintf("%s:%d:%d:%d:%t:%d:%d:%d", st.mode, g.stitchInstBuf, g.elasticInstBuf, g.fabricHairInstBuf, showFabricHair, g.ropeSegCount, st.shadowHUDCount, st.frontHUDCount)
	if sig == st.lastCmdSig {
		return
	}
	st.lastCmdSig = sig

	if st.shadowHUDCount > 0 {
		cmds = append(cmds,
			map[string]any{"op": "setPipeline", "pipeline": g.hudPipe},
			map[string]any{"op": "setBindGroup", "index": 0, "group": g.hudBG},
			map[string]any{"op": "setVertexBuffer", "slot": 0, "buffer": g.quadVB},
			map[string]any{"op": "setVertexBuffer", "slot": 1, "buffer": g.shadowHUDBuf},
			map[string]any{"op": "setIndexBuffer", "buffer": g.quadIB, "format": "uint16"},
			map[string]any{"op": "drawIndexed", "indexCount": g.quadIC, "instanceCount": st.shadowHUDCount},
		)
	}

	switch st.mode {
	case "knit", "path":
		if g.stitchInstBuf != 0 && g.stitchCount > 0 {
			vb, ib, ic := g.stitchVB, g.stitchIB, g.stitchIC
			if st.cols > 76 {
				vb, ib, ic = g.fineStitchVB, g.fineStitchIB, g.fineStitchIC
			} else if st.cols > 44 {
				vb, ib, ic = g.medStitchVB, g.medStitchIB, g.medStitchIC
			}
			cmds = append(cmds,
				map[string]any{"op": "setPipeline", "pipeline": g.knitPipe},
				map[string]any{"op": "setBindGroup", "index": 0, "group": g.knitBG},
				map[string]any{"op": "setVertexBuffer", "slot": 0, "buffer": vb},
				map[string]any{"op": "setVertexBuffer", "slot": 1, "buffer": g.stitchInstBuf},
				map[string]any{"op": "setIndexBuffer", "buffer": ib, "format": "uint16"},
				map[string]any{"op": "drawIndexed", "indexCount": ic, "instanceCount": g.stitchCount},
			)
		}
		if g.ropeSegCount > 0 {
			cmds = append(cmds,
				map[string]any{"op": "setPipeline", "pipeline": g.ropePipe},
				map[string]any{"op": "setBindGroup", "index": 0, "group": g.ropeBG},
				map[string]any{"op": "setVertexBuffer", "slot": 0, "buffer": g.ropeSegVB},
				map[string]any{"op": "setVertexBuffer", "slot": 1, "buffer": g.ropeInstBuf},
				map[string]any{"op": "setIndexBuffer", "buffer": g.ropeSegIB, "format": "uint16"},
				map[string]any{"op": "drawIndexed", "indexCount": g.ropeSegIC, "instanceCount": g.ropeSegCount},
			)
		}
		if showFabricHair {
			cmds = append(cmds,
				map[string]any{"op": "setPipeline", "pipeline": g.hairPipe},
				map[string]any{"op": "setBindGroup", "index": 0, "group": g.hairBG},
				map[string]any{"op": "setVertexBuffer", "slot": 0, "buffer": g.hairVB},
				map[string]any{"op": "setVertexBuffer", "slot": 1, "buffer": g.fabricHairInstBuf},
				map[string]any{"op": "setIndexBuffer", "buffer": g.hairIB, "format": "uint16"},
				map[string]any{"op": "drawIndexed", "indexCount": g.hairIC, "instanceCount": g.fabricHairCount},
			)
		}

	case "elastic", "anatomy":
		if g.elasticInstBuf != 0 && g.elasticCount > 0 {
			cmds = append(cmds,
				map[string]any{"op": "setPipeline", "pipeline": g.knitPipe},
				map[string]any{"op": "setBindGroup", "index": 0, "group": g.knitBG},
				map[string]any{"op": "setVertexBuffer", "slot": 0, "buffer": g.closeupVB},
				map[string]any{"op": "setVertexBuffer", "slot": 1, "buffer": g.elasticInstBuf},
				map[string]any{"op": "setIndexBuffer", "buffer": g.closeupIB, "format": "uint16"},
				map[string]any{"op": "drawIndexed", "indexCount": g.closeupIC, "instanceCount": g.elasticCount},
			)
		}

	case "yarn", "shader":
		cmds = append(cmds,
			map[string]any{"op": "setPipeline", "pipeline": g.yarnPipe},
			map[string]any{"op": "setBindGroup", "index": 0, "group": g.yarnBG},
			map[string]any{"op": "setVertexBuffer", "slot": 0, "buffer": g.closeupVB},
			map[string]any{"op": "setVertexBuffer", "slot": 1, "buffer": g.yarnPlyInst},
			map[string]any{"op": "setIndexBuffer", "buffer": g.closeupIB, "format": "uint16"},
			map[string]any{"op": "drawIndexed", "indexCount": g.closeupIC, "instanceCount": 3},
		)
		if g.yarnHairInstBuf != 0 && g.yarnHairCount > 0 {
			cmds = append(cmds,
				map[string]any{"op": "setPipeline", "pipeline": g.hairPipe},
				map[string]any{"op": "setBindGroup", "index": 0, "group": g.hairBG},
				map[string]any{"op": "setVertexBuffer", "slot": 0, "buffer": g.macroHairVB},
				map[string]any{"op": "setVertexBuffer", "slot": 1, "buffer": g.yarnHairInstBuf},
				map[string]any{"op": "setIndexBuffer", "buffer": g.macroHairIB, "format": "uint16"},
				map[string]any{"op": "drawIndexed", "indexCount": g.macroHairIC, "instanceCount": g.yarnHairCount},
			)
		}
	}

	if st.frontHUDCount > 0 {
		cmds = append(cmds,
			map[string]any{"op": "setPipeline", "pipeline": g.hudPipe},
			map[string]any{"op": "setBindGroup", "index": 0, "group": g.hudBG},
			map[string]any{"op": "setVertexBuffer", "slot": 0, "buffer": g.quadVB},
			map[string]any{"op": "setVertexBuffer", "slot": 1, "buffer": g.frontHUDBuf},
			map[string]any{"op": "setIndexBuffer", "buffer": g.quadIB, "format": "uint16"},
			map[string]any{"op": "drawIndexed", "indexCount": g.quadIC, "instanceCount": st.frontHUDCount},
		)
	}

	_ = wasmplugin.GPUSubmit(cmds)
}

func appendCurveHUD(dst []byte, count *uint32, pts [][2]float32, thick float32, r, g, b, a float32) {
	for i := 0; i < len(pts)-1; i++ {
		if *count >= maxFrontHUD {
			return
		}
		packHUDInstance(dst, int(*count)*48, pts[i][0], pts[i][1], pts[i+1][0], pts[i+1][1], 1, thick, 1, 0, r, g, b, a)
		*count++
	}
}

func appendLineHUD(dst []byte, count *uint32, x0, y0, x1, y1, thick float32, r, g, b, a float32) {
	if *count >= maxFrontHUD {
		return
	}
	packHUDInstance(dst, int(*count)*48, x0, y0, x1, y1, 1, thick, 1, 0, r, g, b, a)
	*count++
}

func appendCircleHUD(dst []byte, count *uint32, cx, cy, rad, thick float32, ring bool, r, g, b, a float32) {
	if *count >= maxFrontHUD {
		return
	}
	extra := float32(0)
	if ring {
		extra = 1
	}
	d := rad * 1.41421356
	packHUDInstance(dst, int(*count)*48, cx-d*0.5, cy-d*0.5, cx+d*0.5, cy+d*0.5, 2, thick, 1, extra, r, g, b, a)
	*count++
}

func appendGlowHUD(dst []byte, count *uint32, cx, cy, rad, falloff float32, r, g, b, a float32) {
	if *count >= maxFrontHUD {
		return
	}
	d := rad * 1.41421356
	packHUDInstance(dst, int(*count)*48, cx-d*0.5, cy-d*0.5, cx+d*0.5, cy+d*0.5, 3, 2, 1, falloff, r, g, b, a)
	*count++
}

func stepAndRender(dt float32, surfW, surfH uint32) {
	if !st.gpu.ready {
		return
	}
	st.frameCount++
	st.time += dt
	if surfW > 0 && surfH > 0 {
		st.viewW = float64(surfW)
		st.viewH = float64(surfH)
	}
	vw := float32(max(st.viewW, 1.0))
	vh := float32(max(st.viewH, 1.0))
	aspect := vw / vh

	smooth := clampf(dt*7.5, 0.02, 0.35)
	st.zoom = lerpf(st.zoom, st.zoomGoal, clampf(dt*11.0, 0.06, 0.5))
	st.panX = lerpf(st.panX, st.panXGoal, clampf(dt*11.0, 0.06, 0.5))
	st.panY = lerpf(st.panY, st.panYGoal, clampf(dt*11.0, 0.06, 0.5))
	if st.mode == "knit" {
		if st.dragKind != "tail" {
			prevHead := st.unravelHead
			diff := st.unravelTarget - st.unravelHead
			speed := float32(max(st.cols*st.rows, 200)) * 0.62
			step := clampf(diff, -speed*dt, speed*dt)
			st.unravelHead += step
			if prevHead != st.unravelHead {
				total := max(float32(st.cols*st.rows), 1)
				prevPct := int(math.Round(float64(1.0-clampf(prevHead/total, 0, 1)) * 100))
				nowPct := int(math.Round(float64(1.0-clampf(st.unravelHead/total, 0, 1)) * 100))
				if prevPct/5 != nowPct/5 || nowPct == 0 || nowPct == 100 {
					st.dirtyUI = true
				}
			}
		}
		st.foldAmt = lerpf(st.foldAmt, st.foldTarget, clampf(dt*6.5, 0.02, 0.35))
		wantWire := float32(0)
		if st.wireframe {
			wantWire = 1
		}
		st.wireBlend = lerpf(st.wireBlend, wantWire, smooth)
	} else if st.mode == "path" {
		st.unravelHead = lerpf(st.unravelHead, 0, smooth)
		st.foldAmt = lerpf(st.foldAmt, st.foldTarget, clampf(dt*6.5, 0.02, 0.35))
		st.wireBlend = lerpf(st.wireBlend, 1.0, smooth)
	} else if st.mode == "elastic" {
		st.elasticW = lerpf(st.elasticW, st.elasticWGoal, clampf(dt*10.0, 0.05, 0.5))
		st.wireBlend = 1.0
	} else if st.mode == "anatomy" {
		st.anatomyYaw = lerpf(st.anatomyYaw, st.anatomyYawGoal, smooth)
		st.anatomyPitch = lerpf(st.anatomyPitch, st.anatomyPitchG, smooth)
		wantWave := float32(0)
		if st.anatomyPreset == "wave" {
			wantWave = 1
		}
		st.anatomyWaveMix = lerpf(st.anatomyWaveMix, wantWave, smooth)
		st.wireBlend = 1.0
	} else if st.mode == "yarn" {
		plyT := float32(0)
		hairT := float32(0)
		fluffT := float32(0)
		switch st.yarnLayer {
		case "plies":
			plyT = 1
		case "hairs":
			plyT = 1
			hairT = 1
		case "fluff":
			plyT = 1
			hairT = 1
			fluffT = 1
		}
		st.yarnPlyVis = lerpf(st.yarnPlyVis, plyT, smooth)
		st.yarnHairsVis = lerpf(st.yarnHairsVis, hairT, smooth)
		st.yarnFluffVis = lerpf(st.yarnFluffVis, fluffT, smooth)
		st.yarnSolidBlend = lerpf(st.yarnSolidBlend, 0.0, smooth)
	} else if st.mode == "shader" {
		st.yarnPlyVis = lerpf(st.yarnPlyVis, 1.0, smooth)
		st.yarnHairsVis = lerpf(st.yarnHairsVis, 1.0, smooth)
		st.yarnFluffVis = lerpf(st.yarnFluffVis, 1.0, smooth)
		wantSolid := float32(0)
		if st.shaderSolid {
			wantSolid = 1.0
		}
		st.yarnSolidBlend = lerpf(st.yarnSolidBlend, wantSolid, clampf(dt*6.0, 0.02, 0.35))
		st.lampX = lerpf(st.lampX, st.lampXGoal, clampf(dt*12.0, 0.06, 0.5))
	}

	targetTailPull := float32(0)
	if st.unravelHead > 0.5 || st.dragKind == "tail" {
		targetTailPull = 1.0
	}
	st.tailPull = lerpf(st.tailPull, targetTailPull, clampf(dt*8.0, 0.04, 0.4))

	bg := backdropRGB()
	hudUni := make([]byte, 16)
	putVec4(hudUni, 0, vw, vh, 0, 0)
	_ = wasmplugin.GPUWriteBufferRaw(st.gpu.hudUniform, 0, hudUni)

	shadowBuf := make([]byte, maxShadowHUD*48)
	frontBuf := make([]byte, maxFrontHUD*48)
	var shadowCount, frontCount uint32

	switch st.mode {
	case "knit", "path":
		halfW := float32(st.cols) * st.cellW * 0.5
		halfH := float32(st.rows) * st.cellH * 0.5
		tanHalf := float32(math.Tan(0.31))
		hPad := float32(1.30)
		if st.mode == "knit" && st.unravelHead > 0.5 {
			hPad = 1.48
		}
		distY := (halfH * hPad) / tanHalf
		distX := (halfW * 1.32) / max(tanHalf*aspect, 0.15)
		camDist := max(distY, distX) / clampf(st.zoom, 0.45, 6.0)
		panYOff := float32(0)
		if st.mode == "knit" && st.unravelHead > 0.5 && st.zoom <= 1.15 {
			panYOff = -halfH * 0.12
		}
		eye := vec3{st.panX, st.panY + panYOff, camDist}
		tgt := vec3{st.panX, st.panY + panYOff, 0.0}
		vp := mat4Mul(mat4Perspective(0.62, aspect, 0.15, 260), mat4LookAt(eye, tgt, vec3{0, 1, 0}))
		st.lastVP = vp

		total := float32(st.cols * st.rows)
		unravelFrac := clampf(st.unravelHead/max(total, 1), 0, 1)

		st.rope.dragging = st.dragKind == "tail" && st.pointerDown
		if st.rope.dragging {
			nx := clampf(st.pointerX/vw, -0.1, 1.15)
			ny := clampf(st.pointerY/vh, -0.1, 1.15)
			worldH := camDist * tanHalf * 2.0
			worldW := worldH * aspect
			st.rope.dragX = eye.x + (nx-0.5)*worldW
			st.rope.dragY = eye.y + (0.5-ny)*worldH
		}
		st.rope.step(dt)
		ropeCount := st.rope.packInstances()
		st.gpu.ropeSegCount = ropeCount
		if ropeCount > 0 {
			_ = wasmplugin.GPUWriteBufferRaw(st.gpu.ropeInstBuf, 0, st.rope.instBuf[:int(ropeCount)*96])
		}

		pullPt := st.rope.nodes[0]
		if st.rope.activeCount > 1 {
			pullPt = st.rope.nodes[1]
		}

		hiVal := float32(-1.0)
		isPathDim := float32(0.0)
		if st.mode == "path" {
			hiVal = float32(st.hoverStitch)
			isPathDim = 1.0
		}

		yaw := st.tiltYaw
		pitch := st.tiltPitch
		lightDir := v3Norm(vec3{st.lightX, st.lightY, 0.85})
		kUni := make([]byte, 208)
		putMat4(kUni, 0, vp)
		putVec4(kUni, 64, eye.x, eye.y, eye.z, 1)
		putVec4(kUni, 80, lightDir.x, lightDir.y, lightDir.z, 0)
		putVec4(kUni, 96, float32(st.cols), float32(st.rows), st.cellW, st.cellH)
		putVec4(kUni, 112, st.unravelHead, hiVal, st.cellW*thicknessFactor(), 0)
		putVec4(kUni, 128, st.foldAmt, yaw, pitch, 0)
		putVec4(kUni, 144, st.wireBlend, 0.45, isPathDim, 0)
		putVec4(kUni, 160, 0.225, 0.78, 0.22, 1.0)
		putVec4(kUni, 176, pullPt.x, pullPt.y, pullPt.z, 0)
		putVec4(kUni, 192, bg[0], bg[1], bg[2], 1)
		_ = wasmplugin.GPUWriteBufferRaw(st.gpu.knitUniform, 0, kUni)

		ropeRad := max(st.cellW*thicknessFactor(), 0.048)
		rUni := make([]byte, 144)
		putMat4(rUni, 0, vp)
		putVec4(rUni, 64, eye.x, eye.y, eye.z, 1)
		putVec4(rUni, 80, lightDir.x, lightDir.y, lightDir.z, 0)
		putVec4(rUni, 96, st.wireBlend, ropeRad, yaw, pitch)
		putVec4(rUni, 112, bg[0], bg[1], bg[2], 1)
		putVec4(rUni, 128, 0.45, isPathDim, 0, 0)
		_ = wasmplugin.GPUWriteBufferRaw(st.gpu.ropeUniform, 0, rUni)

		hUni := make([]byte, 160)
		putMat4(hUni, 0, vp)
		putVec4(hUni, 64, eye.x, eye.y, eye.z, 1)
		putVec4(hUni, 80, lightDir.x, lightDir.y, lightDir.z, 0)
		putVec4(hUni, 96, float32(st.cols), float32(st.rows), st.cellW, st.cellH)
		putVec4(hUni, 112, 0.0, st.unravelHead, st.foldAmt, fluffFactor())
		putVec4(hUni, 128, yaw, pitch, 0, 0)
		putVec4(hUni, 144, st.avgColor[0], st.avgColor[1], st.avgColor[2], 0)
		_ = wasmplugin.GPUWriteBufferRaw(st.gpu.hairUniform, 0, hUni)

		tlX, tlY, ok1 := projectWorldToPx(vp, vec3{-halfW, halfH, -0.5})
		brX, brY, ok2 := projectWorldToPx(vp, vec3{halfW, -halfH, -0.5})
		if ok1 && ok2 && unravelFrac < 0.92 {
			shTop := lerpf(tlY+18, brY-20, unravelFrac*0.9)
			packHUDInstance(shadowBuf, 0, tlX+16, shTop, brX+32, brY+28, 0, 0, 42, 10, 0, 0, 0, 0.56*(1.0-st.wireBlend*0.85))
			shadowCount = 1
		}

		if st.mode == "path" {
			hr, _, _, hc := stitchIndexToRC(st.hoverStitch, st.cols)
			sx, sy, ok := projectWorldToPx(vp, vec3{(float32(hc)+0.5)*st.cellW - halfW, halfH - (float32(hr)+0.5)*st.cellH, 0.1})
			if ok {
				appendLineHUD(frontBuf, &frontCount, sx, 56, sx, sy, 1.4, 0.92, 0.95, 1.0, 0.85)
				appendCircleHUD(frontBuf, &frontCount, sx, sy, 5.5, 1.6, true, 0.36, 0.63, 1.0, 0.95)
				appendCircleHUD(frontBuf, &frontCount, sx, 56, 2.5, 1.0, false, 0.92, 0.95, 1.0, 0.9)
			}
		} else if st.foldAmt < 0.08 && ok1 && ok2 && st.rope.activeCount > 1 {
			markerIdx := st.rope.activeCount - 1
			if st.unravelHead >= 1.0 {
				markerIdx = min(8, st.rope.activeCount-1)
			}
			tip := st.rope.nodes[markerIdx]
			tx, ty, okT := projectWorldToPx(vp, vec3{tip.x, tip.y, tip.z})
			if okT && st.unravelHead < float32(st.cols*st.rows)-1 {
				appendCircleHUD(frontBuf, &frontCount, tx, ty, 8.5, 1.4, true, 1.0, 1.0, 1.0, 0.25+0.15*float32(math.Sin(float64(st.time*3.2))))
			}
			if st.unravelHead < 1.0 {
				appendCircleHUD(frontBuf, &frontCount, tlX+4, brY-4, 9, 1.3, true, 1.0, 1.0, 1.0, 0.18)
			}
		}

	case "elastic", "anatomy":
		cellW := float32(1.0)
		cellH := float32(0.84)
		ampX := float32(0.27)
		ampY := float32(0.72)
		ampZ := float32(0.23)
		stretchY := float32(1.0)
		yaw := float32(0.0)
		pitch := float32(0.0)
		camDist := float32(8.8)
		shiftX := float32(0.0)
		shiftY := float32(0.0)

		if st.mode == "elastic" {
			aw := st.elasticW
			ah := solveConservedHeight(aw)
			cellW = aw / 0.62
			stretchY = (ah / 0.45) / max(cellH, 0.1) * 0.84
			ampX = clampf(0.24*(aw/0.62), 0.15, 0.34)
			ampY = 0.76
			shiftX = 0.0
			shiftY = 0.25
			camDist = 10.6 / clampf(st.zoom, 0.45, 6.0)
		} else {
			yaw = st.anatomyYaw
			pitch = st.anatomyPitch
			camDist = lerpf(5.6, 3.65, st.anatomyWaveMix) / clampf(st.zoom, 0.45, 6.0)
			shiftY = 0.0
		}

		eye := vec3{shiftX + st.panX, shiftY + st.panY, camDist}
		tgt := vec3{shiftX + st.panX, shiftY + st.panY, 0}
		vp := mat4Mul(mat4Perspective(0.56, aspect, 0.12, 160), mat4LookAt(eye, tgt, vec3{0, 1, 0}))
		st.lastVP = vp

		centerIdx := rcToStitchIndex(elasticRows/2, elasticCols/2, elasticCols)
		hiVal := float32(-2.0 - float32(centerIdx))
		lightDir := v3Norm(vec3{-0.35, 0.55, 0.9})

		kUni := make([]byte, 208)
		putMat4(kUni, 0, vp)
		putVec4(kUni, 64, eye.x, eye.y, eye.z, 1)
		putVec4(kUni, 80, lightDir.x, lightDir.y, lightDir.z, 0)
		putVec4(kUni, 96, float32(elasticCols), float32(elasticRows), cellW, cellH)
		putVec4(kUni, 112, 0.0, hiVal, lerpf(0.155, 0.105, st.anatomyWaveMix), 0)
		putVec4(kUni, 128, 0.0, yaw, pitch, st.anatomyWaveMix)
		putVec4(kUni, 144, 1.0, 0.3, 0.0, 0)
		putVec4(kUni, 160, ampX, ampY, ampZ, stretchY)
		putVec4(kUni, 176, 0, 0, 0, 0)
		putVec4(kUni, 192, bg[0], bg[1], bg[2], 1)
		_ = wasmplugin.GPUWriteBufferRaw(st.gpu.knitUniform, 0, kUni)

		if st.mode == "elastic" {
			halfW := float32(elasticCols) * cellW * 0.5
			halfH := float32(elasticRows) * cellH * stretchY * 0.5
			cx0, cy0, okC := projectWorldToPx(vp, vec3{halfW, -halfH, 0.2})
			if okC {
				appendCircleHUD(frontBuf, &frontCount, cx0, cy0, 11, 2.2, true, 0.35, 0.63, 1.0, 0.95)
				appendCircleHUD(frontBuf, &frontCount, cx0, cy0, 3.6, 1.0, false, 0.95, 0.97, 1.0, 0.95)
			}

			aw := st.elasticW
			ah := solveConservedHeight(aw)
			long, _, _ := elasticLoopMetrics(aw, ah)
			barX := max(float32(24), vw*0.03)
			barY := float32(29)
			barW := min(float32(180), vw*0.18)
			segA := barW * (aw / (aw + 2*ah))
			segB := (barW - segA) * 0.5
			appendLineHUD(frontBuf, &frontCount, barX, barY, barX+barW, barY, 2.6, 0.35, 0.63, 1.0, 0.95)
			appendLineHUD(frontBuf, &frontCount, barX, barY-5, barX, barY+5, 1.4, 0.85, 0.9, 1.0, 0.9)
			appendLineHUD(frontBuf, &frontCount, barX+segA, barY-5, barX+segA, barY+5, 1.4, 0.85, 0.9, 1.0, 0.9)
			appendLineHUD(frontBuf, &frontCount, barX+segA+segB, barY-5, barX+segA+segB, barY+5, 1.4, 0.85, 0.9, 1.0, 0.9)
			appendLineHUD(frontBuf, &frontCount, barX+barW, barY-5, barX+barW, barY+5, 1.4, 0.85, 0.9, 1.0, 0.9)

			bx0, by0, okB0 := projectWorldToPx(vp, vec3{-cellW * 0.5, -halfH - 0.18, 0})
			bx1, _, okB1 := projectWorldToPx(vp, vec3{cellW * 0.5, -halfH - 0.18, 0})
			if okB0 && okB1 {
				appendLineHUD(frontBuf, &frontCount, bx0, by0, bx1, by0, 1.5, 0.85, 0.88, 0.94, 0.85)
				appendLineHUD(frontBuf, &frontCount, bx0, by0-4, bx0, by0+4, 1.3, 0.85, 0.88, 0.94, 0.85)
				appendLineHUD(frontBuf, &frontCount, bx1, by0-4, bx1, by0+4, 1.3, 0.85, 0.88, 0.94, 0.85)
			}

			gx0 := max(float32(160), vw*0.26)
			gx1 := min(vw*0.58, gx0+220)
			gyBot := vh - 96
			gyTop := vh - 168
			appendLineHUD(frontBuf, &frontCount, gx0, gyBot, gx1, gyBot, 1.2, 0.65, 0.70, 0.78, 0.55)
			pts := make([][2]float32, 0, 28)
			for i := 0; i <= 26; i++ {
				t := float32(i) / 26.0
				lx := lerpf(-0.12, 0.085, t)
				var f float32
				if lx > 0 {
					f = lx * 50.0
					f = 0.3 * f * f
				} else {
					f = lx * -2.4
					f = 0.16 * f * f
				}
				px := lerpf(gx0, gx1, t)
				py := gyBot - clampf(f/11.0, 0, 1)*(gyBot-gyTop)
				pts = append(pts, [2]float32{px, py})
			}
			appendCurveHUD(frontBuf, &frontCount, pts, 2.0, 0.92, 0.94, 0.98, 0.9)

			dotT := clampf((long+0.12)/0.205, 0, 1)
			dotX := lerpf(gx0, gx1, dotT)
			var dotS float32
			if long > 0 {
				fr := long * 50.0
				dotS = 0.3 * fr * fr
			} else {
				fr := long * -2.4
				dotS = 0.16 * fr * fr
			}
			dotY := gyBot - clampf(dotS/11.0, 0, 1)*(gyBot-gyTop)
			appendLineHUD(frontBuf, &frontCount, dotX, dotY, dotX, gyBot, 1.5, 0.35, 0.63, 1.0, 0.9)
			appendCircleHUD(frontBuf, &frontCount, dotX, dotY, 4.5, 1.0, false, 0.35, 0.63, 1.0, 1.0)
			if okC {
				appendLineHUD(frontBuf, &frontCount, cx0, cy0+12, dotX, dotY, 1.0, 0.35, 0.63, 1.0, 0.35)
			}
		}

	case "yarn", "shader":
		baseDist := float32(3.85)
		tgtY := float32(-0.08)
		if st.mode == "shader" {
			tgtY = -0.35
			baseDist = 4.35
		}
		camDist := baseDist / clampf(st.zoom, 0.45, 6.0)
		eye := vec3{st.panX, st.panY, camDist}
		tgt := vec3{st.panX, tgtY + st.panY, 0}
		vp := mat4Mul(mat4Perspective(0.54, aspect, 0.1, 100), mat4LookAt(eye, tgt, vec3{0, 1, 0}))
		st.lastVP = vp

		yarnCol := st.avgColor
		if st.source == "demo" {
			yarnCol = [3]float32{0.34, 0.345, 0.35}
		}
		lampOn := float32(0)
		if st.mode == "shader" {
			lampOn = 1.0
		}
		lightDir := v3Norm(vec3{-0.2, 0.7, 0.85})
		yUni := make([]byte, 160)
		putMat4(yUni, 0, vp)
		putVec4(yUni, 64, eye.x, eye.y, eye.z, 1)
		putVec4(yUni, 80, lightDir.x, lightDir.y, lightDir.z, 0)
		putVec4(yUni, 96, yarnCol[0], yarnCol[1], yarnCol[2], 1)
		putVec4(yUni, 112, st.yarnSolidBlend, st.yarnPlyVis, st.yarnHairsVis, st.yarnPhase)
		putVec4(yUni, 128, st.lampX, st.lampY, 1.15, lampOn)
		putVec4(yUni, 144, bg[0], bg[1], bg[2], 1)
		_ = wasmplugin.GPUWriteBufferRaw(st.gpu.yarnUniform, 0, yUni)

		hUni := make([]byte, 160)
		putMat4(hUni, 0, vp)
		putVec4(hUni, 64, eye.x, eye.y, eye.z, 1)
		putVec4(hUni, 80, lightDir.x, lightDir.y, lightDir.z, 0)
		putVec4(hUni, 96, 0, 0, 0, 0)
		putVec4(hUni, 112, 1.0, st.yarnHairsVis, st.yarnFluffVis, st.yarnPhase)
		putVec4(hUni, 128, st.lampX, st.lampY, 1.15, lampOn)
		putVec4(hUni, 144, yarnCol[0], yarnCol[1], yarnCol[2], st.yarnSolidBlend)
		_ = wasmplugin.GPUWriteBufferRaw(st.gpu.hairUniform, 0, hUni)

		if st.mode == "yarn" && st.yarnPlyVis < 0.99 {
			lineAlpha := 1.0 - st.yarnPlyVis
			_, yTop, okT := projectWorldToPx(vp, vec3{0, 0.54, 0})
			_, yBot, okB := projectWorldToPx(vp, vec3{0, -0.54, 0})
			if okT && okB {
				appendLineHUD(frontBuf, &frontCount, 0, yTop, vw, yTop, 2.0, 0.35, 0.63, 1.0, lineAlpha)
				appendLineHUD(frontBuf, &frontCount, 0, yBot, vw, yBot, 2.0, 0.35, 0.63, 1.0, lineAlpha)
			}
		}

		if st.mode == "shader" {
			lx, ly, okL := projectWorldToPx(vp, vec3{st.lampX, st.lampY * 0.72, 0.0})
			if okL && st.yarnSolidBlend < 0.85 {
				la := 1.0 - st.yarnSolidBlend
				appendGlowHUD(frontBuf, &frontCount, lx, ly, 42, 2.2, 1.0, 0.97, 0.90, 0.28*la)
				appendCircleHUD(frontBuf, &frontCount, lx, ly, 9.5, 1.8, false, 0.98, 0.98, 1.0, 0.98*la)
				for i := 0; i < 8; i++ {
					ang := float64(i) * math.Pi * 0.25
					r0, r1 := float32(13.5), float32(19.5)
					appendLineHUD(frontBuf, &frontCount, lx+float32(math.Cos(ang))*r0, ly+float32(math.Sin(ang))*r0, lx+float32(math.Cos(ang))*r1, ly+float32(math.Sin(ang))*r1, 1.7, 0.98, 0.98, 1.0, 0.95*la)
				}
			}

			gx0 := max(float32(126), vw*0.18)
			gx1 := min(vw-240, vw*0.68)
			if gx1 < gx0+140 {
				gx1 = min(vw-24, gx0+220)
			}
			gyBot := vh - 142
			gyTop := vh - 208
			appendLineHUD(frontBuf, &frontCount, gx0, gyBot, gx1, gyBot, 1.2, 0.65, 0.70, 0.78, 0.55)
			pts := make([][2]float32, 0, 44)
			for i := 0; i <= 40; i++ {
				t := float32(i) / 40.0
				sampleX := lerpf(-4.2, 4.2, t)
				dx := sampleX - st.lampX
				inv := float32(1.0 / math.Sqrt(float64(dx*dx+st.lampY*st.lampY+1.6)))
				hx, hy, hz := dx*inv, st.lampY*inv, 1.25*inv
				along := clampf(0.86*hx+0.46*hy+0.21*hz, -1, 1)
				faces := clampf(0.58*hy+0.81*hz, 0, 1)
				br := float32(math.Pow(float64(max(float32(0), 1.0-along*along)), 7.6)) * faces * faces
				pts = append(pts, [2]float32{lerpf(gx0, gx1, t), gyBot - clampf(br/0.85, 0, 1)*(gyBot-gyTop)})
			}
			appendCurveHUD(frontBuf, &frontCount, pts, 2.0, 0.94, 0.95, 0.98, 0.92)
			_, _, bright := computeShaderReadout()
			dotT := clampf((0.0+4.2)/8.4, 0, 1)
			dotX := lerpf(gx0, gx1, dotT)
			dotY := gyBot - clampf(bright/0.85, 0, 1)*(gyBot-gyTop)
			appendLineHUD(frontBuf, &frontCount, dotX, dotY, dotX, gyBot, 1.6, 0.35, 0.63, 1.0, 0.92)
			appendCircleHUD(frontBuf, &frontCount, dotX, dotY, 4.8, 1.0, false, 0.35, 0.63, 1.0, 1.0)
			if okL {
				appendLineHUD(frontBuf, &frontCount, dotX, gyBot, lx, ly+18, 1.0, 0.35, 0.63, 1.0, 0.25)
			}
		}
	}

	st.shadowHUDCount = shadowCount
	st.frontHUDCount = frontCount
	if shadowCount > 0 {
		_ = wasmplugin.GPUWriteBufferRaw(st.gpu.shadowHUDBuf, 0, shadowBuf[:int(shadowCount)*48])
	}
	if frontCount > 0 {
		_ = wasmplugin.GPUWriteBufferRaw(st.gpu.frontHUDBuf, 0, frontBuf[:int(frontCount)*48])
	}

	submitPipelineCommands()
	if st.dirtyUI {
		st.dirtyUI = false
		pushUI(false)
	}
}

func updateHoverStitch(px, py float32) {
	if st.cols <= 0 || st.rows <= 0 {
		return
	}
	halfW := float32(st.cols) * st.cellW * 0.5
	halfH := float32(st.rows) * st.cellH * 0.5
	bestDist := float32(1e9)
	bestN := st.hoverStitch
	for r := 0; r < st.rows; r++ {
		for c := 0; c < st.cols; c++ {
			sx, sy, ok := projectWorldToPx(st.lastVP, vec3{(float32(c)+0.5)*st.cellW - halfW, halfH - (float32(r)+0.5)*st.cellH, 0})
			if !ok {
				continue
			}
			dx := px - sx
			dy := py - sy
			d := dx*dx + dy*dy
			if d < bestDist {
				bestDist = d
				bestN = rcToStitchIndex(r, c, st.cols)
			}
		}
	}
	if bestN != st.hoverStitch {
		st.hoverStitch = bestN
		st.dirtyUI = true
	}
}

func handlePointer(ev wasmplugin.PointerEvent) {
	vw := float32(max(st.viewW, 1.0))
	vh := float32(max(st.viewH, 1.0))
	nx := clampf(ev.X/vw, 0, 1)
	ny := clampf(ev.Y/vh, 0, 1)
	st.pointerX = ev.X
	st.pointerY = ev.Y

	switch ev.Kind {
	case wasmplugin.PointerDown:
		st.pointerDown = true
		st.dragStartX = ev.X
		st.dragStartY = ev.Y
		if ev.Button == wasmplugin.MouseMiddle || ev.Button == wasmplugin.MouseRight || (ev.Flags&wasmplugin.FlagShift) != 0 {
			st.dragKind = "pan"
			st.dragBaseA = st.panXGoal
			st.dragBaseB = st.panYGoal
			break
		}
		switch st.mode {
		case "knit":
			picked := st.rope.pickNode(ev.X, ev.Y, st.lastVP, 42)
			if picked >= 1 {
				st.dragKind = "tail"
				st.rope.grabIdx = picked
				st.dragBaseA = st.unravelHead
			} else if nx < 0.42 && ny > 0.58 {
				st.dragKind = "fold"
				st.dragBaseA = st.foldTarget
			} else if nx > 0.55 || st.unravelHead > 0.5 {
				st.dragKind = "tail"
				st.rope.grabIdx = max(1, min(10, st.rope.activeCount-1))
				st.dragBaseA = st.unravelHead
			} else {
				st.dragKind = "light"
			}
		case "path":
			if nx < 0.36 && ny > 0.62 {
				st.dragKind = "fold"
				st.dragBaseA = st.foldTarget
			} else {
				st.dragKind = "pick"
				updateHoverStitch(ev.X, ev.Y)
			}
		case "elastic":
			st.dragKind = "stretch"
			st.dragBaseA = st.elasticWGoal
		case "anatomy":
			st.dragKind = "orbit"
			st.dragBaseA = st.anatomyYawGoal
			st.dragBaseB = st.anatomyPitchG
		case "yarn":
			st.dragKind = "phase"
			st.dragBaseA = st.yarnPhase
		case "shader":
			st.dragKind = "lamp"
			st.lampXGoal = lerpf(-3.8, 3.8, nx)
			st.dirtyUI = true
		}

	case wasmplugin.PointerMove:
		dx := (ev.X - st.dragStartX) / vw
		dy := (ev.Y - st.dragStartY) / vh
		if st.pointerDown {
			switch st.dragKind {
			case "pan":
				scale := float32(12.0) / max(st.zoom, 0.45)
				if st.mode == "yarn" || st.mode == "shader" {
					scale = float32(5.5) / max(st.zoom, 0.45)
				}
				st.panXGoal = clampf(st.dragBaseA-dx*scale, -12, 12)
				st.panYGoal = clampf(st.dragBaseB+dy*scale*(vh/vw), -12, 12)
			case "tail":
				total := float32(st.cols * st.rows)
				pullDist := float32(math.Hypot(float64(max(dx, 0)), float64(max(dy, 0)*0.7)))
				if dx < -0.02 && dy <= 0.02 {
					pullDist = dx
				}
				prevHead := st.unravelHead
				st.unravelHead = clampf(st.dragBaseA+pullDist*total*1.45, 0, total)
				st.unravelTarget = st.unravelHead
				prevPct := int(math.Round(float64(1.0-clampf(prevHead/max(total, 1), 0, 1)) * 100))
				nowPct := int(math.Round(float64(1.0-clampf(st.unravelHead/max(total, 1), 0, 1)) * 100))
				if prevPct/5 != nowPct/5 || nowPct == 0 || nowPct == 100 {
					st.dirtyUI = true
				}
			case "fold":
				delta := (dx - dy) * 1.4
				st.foldTarget = clampf(st.dragBaseA+delta, 0, 1)
				st.dirtyUI = true
			case "pick":
				updateHoverStitch(ev.X, ev.Y)
			case "stretch":
				st.elasticWGoal = clampf(st.dragBaseA+(dx-dy*0.45)*0.72, 0.42, 0.96)
				st.dirtyUI = true
			case "orbit":
				st.anatomyYawGoal = st.dragBaseA + dx*5.2
				st.anatomyPitchG = clampf(st.dragBaseB+dy*2.8, -1.15, 1.15)
				if math.Abs(float64(st.anatomyYawGoal)) > 1.75 {
					st.anatomyPreset = "back"
				} else if st.anatomyPreset != "wave" {
					st.anatomyPreset = "front"
				}
				st.dirtyUI = true
			case "phase":
				st.yarnPhase = st.dragBaseA + dx*8.0
			case "lamp":
				st.lampXGoal = lerpf(-3.8, 3.8, nx)
				st.dirtyUI = true
			case "light":
				st.lightX = lerpf(-1.0, 1.0, nx)
				st.lightY = lerpf(0.95, -0.25, ny)
				st.tiltYaw = (nx - 0.5) * 0.24
				st.tiltPitch = (ny - 0.5) * 0.16
			}
		} else {
			if st.mode == "path" {
				if ev.X >= 0 && ev.X <= vw && ev.Y >= 0 && ev.Y <= vh {
					updateHoverStitch(ev.X, ev.Y)
				}
			} else if st.mode == "shader" {
				st.lampXGoal = lerpf(-3.8, 3.8, nx)
			} else if st.mode == "knit" {
				st.lightX = lerpf(-0.9, 0.9, nx)
				st.lightY = lerpf(0.85, -0.1, ny)
				st.tiltYaw = (nx - 0.5) * 0.14
				st.tiltPitch = (ny - 0.5) * 0.10
			}
		}

	case wasmplugin.PointerUp:
		if st.dragKind == "fold" {
			prev := st.foldTarget
			if st.foldTarget > 0.42 {
				st.foldTarget = 1.0
			} else {
				st.foldTarget = 0.0
			}
			if st.foldTarget != prev {
				st.dirtyUI = true
			}
		}
		st.pointerDown = false
		st.dragKind = ""
		st.rope.dragging = false
		st.rope.grabIdx = -1

	case wasmplugin.PointerLeave:
		st.pointerDown = false
		st.dragKind = ""
		st.rope.dragging = false
		st.rope.grabIdx = -1
		st.tiltYaw = 0
		st.tiltPitch = 0
	}
	_ = wasmplugin.GPURequestRender()
}

func handleAction(actionID string, val any) {
	str := func() string {
		s, _ := val.(string)
		return s
	}
	bl := func() bool {
		b, _ := val.(bool)
		return b
	}

	switch actionID {
	case "knit.mode":
		if m := str(); m != "" {
			st.mode = m
			if m == "path" {
				st.unravelHead = 0
				st.unravelTarget = 0
				st.rope.reset()
			}
		}
	case "knit.mode.knit":
		st.mode = "knit"
	case "knit.mode.path":
		st.mode = "path"
		st.unravelHead = 0
		st.unravelTarget = 0
		st.rope.reset()
	case "knit.mode.elastic":
		st.mode = "elastic"
	case "knit.mode.anatomy":
		st.mode = "anatomy"
	case "knit.mode.yarn":
		st.mode = "yarn"
	case "knit.mode.shader":
		st.mode = "shader"

	case "knit.density":
		if d := str(); d != "" {
			st.density = d
			rebuildStitchBuffers(false)
		}
	case "knit.thickness":
		if t := str(); t != "" {
			st.thickness = t
		}
	case "knit.fluff":
		if f := str(); f != "" {
			st.fluff = f
			rebuildStitchBuffers(false)
		}
	case "knit.source":
		if s := str(); s != "" {
			st.source = s
			rebuildStitchBuffers(false)
		}
	case "knit.backdrop":
		if b := str(); b != "" {
			st.backdrop = b
		}
	case "knit.wireframe":
		st.wireframe = bl()
	case "knit.toggleWire":
		st.wireframe = !st.wireframe
	case "knit.fold":
		if bl() {
			st.foldTarget = 1
		} else {
			st.foldTarget = 0
		}
	case "knit.toggleFold":
		if st.foldTarget > 0.5 {
			st.foldTarget = 0
		} else {
			st.foldTarget = 1
		}
	case "knit.autoWeave":
		st.autoWeave = bl()
	case "knit.toggleWeave":
		total := float32(st.cols * st.rows)
		if st.unravelHead > total*0.45 {
			st.unravelTarget = 0
		} else {
			st.unravelTarget = total
		}
	case "knit.reset":
		st.unravelTarget = 0
		st.rope.reset()
		st.foldTarget = 0
		st.wireframe = false
		st.elasticWGoal = 0.62
		st.anatomyPreset = "front"
		st.anatomyYawGoal = 0
		st.anatomyPitchG = 0
		st.zoomGoal = 1.0
		st.panXGoal = 0
		st.panYGoal = 0
		st.lampXGoal = 0
		st.shaderSolid = false

	case "knit.zoom.1":
		st.zoomGoal = 1.0
		st.panXGoal = 0
		st.panYGoal = 0
	case "knit.zoom.2":
		st.zoomGoal = 2.0
	case "knit.zoom.4":
		st.zoomGoal = 4.0

	case "knit.anatomy.front":
		st.anatomyPreset = "front"
		st.anatomyYawGoal = 0
		st.anatomyPitchG = 0
		st.zoomGoal = 1.0
		st.panXGoal = 0
		st.panYGoal = 0
	case "knit.anatomy.back":
		st.anatomyPreset = "back"
		st.anatomyYawGoal = 3.14159265
		st.anatomyPitchG = 0
		st.zoomGoal = 1.0
		st.panXGoal = 0
		st.panYGoal = 0
	case "knit.anatomy.wave":
		st.anatomyPreset = "wave"
		st.anatomyYawGoal = 0.0
		st.anatomyPitchG = 0.14
		st.zoomGoal = 1.15
		st.panXGoal = 0
		st.panYGoal = 0

	case "knit.yarnLayer":
		if y := str(); y != "" {
			st.yarnLayer = y
		}
	case "knit.yarnLayer.line":
		st.yarnLayer = "line"
	case "knit.yarnLayer.plies":
		st.yarnLayer = "plies"
	case "knit.yarnLayer.hairs":
		st.yarnLayer = "hairs"
	case "knit.yarnLayer.fluff":
		st.yarnLayer = "fluff"

	case "knit.shaderSolid":
		st.shaderSolid = bl()
	case "knit.toggleShaderSolid":
		st.shaderSolid = !st.shaderSolid
	}
	st.rope.reset()
	st.lastCmdSig = ""
	st.dirtyUI = true
	pushUI(true)
	_ = wasmplugin.GPURequestRender()
}

func loadCurrentImage() {
	rgba, w, h, err := wasmplugin.AssetsDecodeRGBA(512)
	if err == nil && w > 0 && h > 0 && len(rgba) >= w*h*4 {
		st.imgRGBA = rgba
		st.imgW = w
		st.imgH = h
		st.hasImage = true
	} else {
		st.hasImage = false
	}
}

func init() {
	wasmplugin.RegisterNative(wasmplugin.NativeHandlers{
		OnMount: func(ctx map[string]any) {
			vw, vh := wasmplugin.UIGetViewport()
			st.viewW = vw
			st.viewH = vh
			loadCurrentImage()
			if err := initGPUResources(); err != nil {
				_ = wasmplugin.StatusSet("GPU init failed: " + err.Error())
				return
			}
			rebuildStitchBuffers(true)
			_ = wasmplugin.InputSetInteractive(true)
			_ = wasmplugin.FrameSetContinuous(true)
			pushUI(true)
			stepAndRender(0.016, uint32(vw), uint32(vh))
		},
		OnEvent: func(ev map[string]any) {
			evType, _ := ev["type"].(string)
			switch evType {
			case "resize", "viewport":
				if w, ok := ev["width"].(float64); ok && w > 0 {
					st.viewW = w
				}
				if h, ok := ev["height"].(float64); ok && h > 0 {
					st.viewH = h
				}
				st.dirtyUI = true
			case "doubleClick":
				handleAction("knit.toggleWeave", nil)
			case "wheel":
				dy, _ := ev["deltaY"].(float64)
				if dy != 0 {
					factor := float32(math.Exp(float64(clampf(float32(-dy)*0.0022, -0.45, 0.45))))
					st.zoomGoal = clampf(st.zoomGoal*factor, 0.45, 6.0)
					if st.zoomGoal <= 1.02 {
						st.panXGoal = 0
						st.panYGoal = 0
					}
					st.dirtyUI = true
				}
			case "pinch":
				sc, _ := ev["scale"].(float64)
				if sc > 0.1 && sc < 10.0 {
					st.zoomGoal = clampf(st.zoomGoal*float32(sc), 0.45, 6.0)
					st.dirtyUI = true
				}
			case "action":
				id, _ := ev["actionId"].(string)
				handleAction(id, ev["value"])
			}
		},
		OnPointer: handlePointer,
		OnFrame: func(dt float32, width, height uint32) {
			stepAndRender(dt, width, height)
		},
		OnUnmount: func() {},
	})
}

func main() {}
