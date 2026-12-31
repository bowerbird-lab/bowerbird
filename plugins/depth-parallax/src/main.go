//go:build wasip1 && wasm

package main

import (
	"encoding/binary"
	"math"
	"strconv"

	"bowerbird/pkg/wasmplugin"
)

const (
	maxDepthEdge = 512
	maxFillEdge  = 384
	focusPullTau = float32(0.18)
	smoothTauMs  = float32(150.0)
	nearMeters   = float32(0.6)
	farMeters    = float32(8.0)
)

type gpuHandles struct {
	colourTex  uint32
	sampler    uint32
	parallaxSh uint32
	focusSh    uint32
	prepSh     uint32
	convStdSh  uint32
	convDWSh   uint32
	convPWSh   uint32
	resizeSh   uint32
	reduceSh   uint32
	normSh     uint32
	upsampleSh uint32
	closeSh    uint32
	sharpenSh  uint32
	fillSh     uint32

	parallaxPipe uint32
	focusPipe    uint32
	prepPipe     uint32
	convStdPipe  uint32
	convDWPipe   uint32
	convPWPipe   uint32
	resizePipe   uint32
	reducePipe   uint32
	normPipe     uint32
	upsamplePipe uint32
	closePipe    uint32
	sharpenPipe  uint32
	fillPipe     uint32

	parallaxUniform uint32
	focusUniform    uint32
	nearnessBuf     uint32
	focusStateBuf   uint32
	filledBuf       uint32
	rawDepthBuf     uint32
	rangeBuf        uint32
	lowNearBuf      uint32
	highTmpABuf     uint32
	highTmpBBuf     uint32

	parallaxBG uint32
	focusBG    uint32

	tempHandles []uint32
	initDone    bool
}

type fillLevel struct {
	w      uint32
	h      uint32
	offset uint32
}

type parallaxState struct {
	gpu gpuHandles

	imgW     int
	imgH     int
	depthW   int
	depthH   int
	fillW    int
	fillH    int
	logicalW float64
	logicalH float64
	physW    float64
	physH    float64

	isDark        bool
	reducedMotion bool

	strength    float32
	focusDepth  float32
	focusBlur   float32
	focusBlurOn string
	layer       string
	cutoff      float32
	zoomMode    string
	idle        string
	depthView   bool
	normMode    string
	refine      bool
	sharpen     bool
	invert      bool

	pointerX   float32
	pointerY   float32
	targetX    float32
	targetY    float32
	focusU     float32
	focusV     float32
	hasFocusUV bool
	engaged    bool
	follow     float32
	blurGate   float32
	swayTime   float32
	snapFocus  bool

	waitingGPU       bool
	computing        bool
	hasDepth         bool
	depthReadyFrame  int
	tempReleaseFrame int
	filledCutoff     float32
	hasFilled        bool
	computeFailed    string
	frameCount       int
	lastUIKey        string
	lastSubmitKey    string
	uniformScratch   [96]byte
	focusScratch     [32]byte
}

var st = parallaxState{
	imgW:         1,
	imgH:         1,
	depthW:       fastDepthW,
	depthH:       fastDepthH,
	fillW:        1,
	fillH:        1,
	logicalW:     1024,
	logicalH:     700,
	physW:        1024,
	physH:        700,
	isDark:      true,
	strength:    0.04,
	focusDepth:  0.50,
	focusBlur:   0.00,
	focusBlurOn: "always",
	layer:       "image",
	cutoff:      0.60,
	zoomMode:    "auto",
	idle:        "sway",
	depthView:   false,
	normMode:    "auto",
	refine:      true,
	sharpen:     true,
	invert:      false,
	focusU:      0.5,
	focusV:      0.5,
	blurGate:    1.0,
	snapFocus:   true,
	filledCutoff: -1,
}

func clampf(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func fitWithin(w, h, maxSide int) (int, int) {
	if w <= 0 || h <= 0 {
		return 1, 1
	}
	m := max(w, h)
	if m <= maxSide {
		return w, h
	}
	scale := float64(maxSide) / float64(m)
	nw := int(math.Round(float64(w) * scale))
	nh := int(math.Round(float64(h) * scale))
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	return nw, nh
}

func layerIndex() float32 {
	switch st.layer {
	case "foreground":
		return 1
	case "flat":
		return 2
	case "background":
		return 3
	default:
		return 0
	}
}

func computeParallaxZoom(aspect float32) float32 {
	if st.zoomMode == "none" {
		return 1.0
	}
	ax := float32(math.Abs(float64(st.pointerX)))
	ay := float32(math.Abs(float64(st.pointerY)))
	pull := ax
	if ay > pull {
		pull = ay
	}
	if st.zoomMode == "fixed" && pull < 1.0 {
		pull = 1.0
	}
	maxSide := st.focusDepth
	if 1.0-st.focusDepth > maxSide {
		maxSide = 1.0 - st.focusDepth
	}
	reach := st.strength * maxSide * pull
	d := reach
	if aspect > 0 && reach/aspect > d {
		d = reach / aspect
	}
	z := 1.0 - 2.0*d
	return clampf(z, 0.25, 1.0)
}

func containFit(viewW, viewH float64) (scaleX, scaleY, offX, offY float32) {
	vw := float32(max(viewW, 1.0))
	vh := float32(max(viewH, 1.0))
	iw := float32(max(st.imgW, 1))
	ih := float32(max(st.imgH, 1))
	vAsp := vw / vh
	iAsp := iw / ih
	margin := float32(0.94)
	if iAsp > vAsp {
		drawW := vw * margin
		drawH := drawW / iAsp
		x0 := (vw - drawW) * 0.5
		y0 := (vh - drawH) * 0.5
		return vw / drawW, vh / drawH, -x0 / drawW, -y0 / drawH
	}
	drawH := vh * margin
	drawW := drawH * iAsp
	x0 := (vw - drawW) * 0.5
	y0 := (vh - drawH) * 0.5
	return vw / drawW, vh / drawH, -x0 / drawW, -y0 / drawH
}

func buildFillLevels(w, h uint32) ([]fillLevel, uint32) {
	var levels []fillLevel
	var offset uint32
	cw, ch := w, h
	for {
		levels = append(levels, fillLevel{w: cw, h: ch, offset: offset})
		offset += cw * ch
		if cw == 1 && ch == 1 {
			break
		}
		cw = (cw + 1) / 2
		ch = (ch + 1) / 2
	}
	return levels, offset
}

func parseAppTheme(state map[string]any) {
	if dark, ok := state["dark"].(bool); ok {
		st.isDark = dark
	}
	if rm, ok := state["reducedMotion"].(bool); ok {
		st.reducedMotion = rm
	}
}

func putU32(b []byte, off int, v uint32) {
	binary.LittleEndian.PutUint32(b[off:], v)
}

func putF32(b []byte, off int, v float32) {
	binary.LittleEndian.PutUint32(b[off:], math.Float32bits(v))
}

func makeUniform(size uint32, data []byte) (uint32, error) {
	return wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferUniform, size, data)
}

func makeStorage(size uint32, data []byte) (uint32, error) {
	return wasmplugin.GPUCreateBufferRaw(wasmplugin.GPUBufferStorage, size, data)
}

func releaseTemps() {
	for _, h := range st.gpu.tempHandles {
		if h != 0 {
			_ = wasmplugin.GPURelease(h)
		}
	}
	st.gpu.tempHandles = nil
}

func trackTemp(h uint32) uint32 {
	if h != 0 {
		st.gpu.tempHandles = append(st.gpu.tempHandles, h)
	}
	return h
}

func initRenderResources() error {
	g := &st.gpu
	if g.initDone {
		return nil
	}
	tex, w, h, err := wasmplugin.GPULoadCurrentItemTexture(false, 2048)
	if err != nil {
		return err
	}
	g.colourTex = tex
	st.imgW = max(w, 1)
	st.imgH = max(h, 1)
	st.depthW, st.depthH = fitWithin(st.imgW, st.imgH, maxDepthEdge)
	st.fillW, st.fillH = fitWithin(st.imgW, st.imgH, maxFillEdge)

	if g.sampler, err = wasmplugin.GPUCreateSampler("linear", "clamp"); err != nil {
		return err
	}
	if g.parallaxSh, err = wasmplugin.GPUCreateShader(parallaxWGSL); err != nil {
		return err
	}
	if g.focusSh, err = wasmplugin.GPUCreateShader(focusWGSL); err != nil {
		return err
	}
	if g.prepSh, err = wasmplugin.GPUCreateShader(preprocessWGSL); err != nil {
		return err
	}
	if g.convStdSh, err = wasmplugin.GPUCreateShader(convStdWGSL); err != nil {
		return err
	}
	if g.convDWSh, err = wasmplugin.GPUCreateShader(convDWWGSL); err != nil {
		return err
	}
	if g.convPWSh, err = wasmplugin.GPUCreateShader(convPWWGSL); err != nil {
		return err
	}
	if g.resizeSh, err = wasmplugin.GPUCreateShader(resizeAddWGSL); err != nil {
		return err
	}
	if g.reduceSh, err = wasmplugin.GPUCreateShader(reduceRangeWGSL); err != nil {
		return err
	}
	if g.normSh, err = wasmplugin.GPUCreateShader(normalizeDepthWGSL); err != nil {
		return err
	}
	if g.upsampleSh, err = wasmplugin.GPUCreateShader(upsampleDepthWGSL); err != nil {
		return err
	}
	if g.closeSh, err = wasmplugin.GPUCreateShader(closeDepthWGSL); err != nil {
		return err
	}
	if g.sharpenSh, err = wasmplugin.GPUCreateShader(sharpenDepthWGSL); err != nil {
		return err
	}
	if g.fillSh, err = wasmplugin.GPUCreateShader(fillBackgroundWGSL); err != nil {
		return err
	}

	if g.parallaxPipe, err = wasmplugin.GPUCreatePipeline(map[string]any{
		"shader":   g.parallaxSh,
		"blend":    "opaque",
		"topology": "triangle-list",
		"cull":     "none",
		"bindGroups": []any{
			[]map[string]any{
				{"binding": 0, "type": "uniform", "visibility": "fragment"},
				{"binding": 1, "type": "storage-read", "visibility": "fragment"},
				{"binding": 2, "type": "texture", "visibility": "fragment"},
				{"binding": 3, "type": "storage-read", "visibility": "fragment"},
				{"binding": 4, "type": "storage-read", "visibility": "fragment"},
				{"binding": 5, "type": "sampler", "visibility": "fragment"},
			},
		},
	}); err != nil {
		return err
	}

	if g.focusPipe, err = wasmplugin.GPUCreateComputePipeline(map[string]any{
		"shader": g.focusSh,
		"bindGroups": []any{
			[]map[string]any{
				{"binding": 0, "type": "uniform"},
				{"binding": 1, "type": "storage-read"},
				{"binding": 2, "type": "storage"},
			},
		},
	}); err != nil {
		return err
	}

	if g.prepPipe, err = wasmplugin.GPUCreateComputePipeline(map[string]any{
		"shader": g.prepSh,
		"bindGroups": []any{
			[]map[string]any{
				{"binding": 0, "type": "uniform"},
				{"binding": 1, "type": "texture"},
				{"binding": 2, "type": "storage"},
			},
		},
	}); err != nil {
		return err
	}

	convBG := []any{
		[]map[string]any{
			{"binding": 0, "type": "uniform", "hasDynamicOffset": true},
			{"binding": 1, "type": "storage-read"},
			{"binding": 2, "type": "storage-read"},
			{"binding": 3, "type": "storage-read"},
			{"binding": 4, "type": "storage"},
		},
	}
	if g.convStdPipe, err = wasmplugin.GPUCreateComputePipeline(map[string]any{"shader": g.convStdSh, "bindGroups": convBG}); err != nil {
		return err
	}
	if g.convDWPipe, err = wasmplugin.GPUCreateComputePipeline(map[string]any{"shader": g.convDWSh, "bindGroups": convBG}); err != nil {
		return err
	}
	if g.convPWPipe, err = wasmplugin.GPUCreateComputePipeline(map[string]any{"shader": g.convPWSh, "bindGroups": convBG}); err != nil {
		return err
	}
	if g.resizePipe, err = wasmplugin.GPUCreateComputePipeline(map[string]any{
		"shader": g.resizeSh,
		"bindGroups": []any{
			[]map[string]any{
				{"binding": 0, "type": "uniform", "hasDynamicOffset": true},
				{"binding": 1, "type": "storage-read"},
				{"binding": 2, "type": "storage-read"},
				{"binding": 3, "type": "storage"},
			},
		},
	}); err != nil {
		return err
	}
	if g.reducePipe, err = wasmplugin.GPUCreateComputePipeline(map[string]any{
		"shader": g.reduceSh,
		"bindGroups": []any{
			[]map[string]any{
				{"binding": 0, "type": "uniform"},
				{"binding": 1, "type": "storage-read"},
				{"binding": 2, "type": "storage"},
			},
		},
	}); err != nil {
		return err
	}
	if g.normPipe, err = wasmplugin.GPUCreateComputePipeline(map[string]any{
		"shader": g.normSh,
		"bindGroups": []any{
			[]map[string]any{
				{"binding": 0, "type": "uniform"},
				{"binding": 1, "type": "storage-read"},
				{"binding": 2, "type": "storage-read"},
				{"binding": 3, "type": "storage"},
			},
		},
	}); err != nil {
		return err
	}
	if g.upsamplePipe, err = wasmplugin.GPUCreateComputePipeline(map[string]any{
		"shader": g.upsampleSh,
		"bindGroups": []any{
			[]map[string]any{
				{"binding": 0, "type": "uniform"},
				{"binding": 1, "type": "storage-read"},
				{"binding": 2, "type": "texture"},
				{"binding": 3, "type": "storage"},
			},
		},
	}); err != nil {
		return err
	}
	if g.closePipe, err = wasmplugin.GPUCreateComputePipeline(map[string]any{
		"shader": g.closeSh,
		"bindGroups": []any{
			[]map[string]any{
				{"binding": 0, "type": "uniform", "hasDynamicOffset": true},
				{"binding": 1, "type": "storage-read"},
				{"binding": 2, "type": "storage"},
			},
		},
	}); err != nil {
		return err
	}
	if g.sharpenPipe, err = wasmplugin.GPUCreateComputePipeline(map[string]any{
		"shader": g.sharpenSh,
		"bindGroups": []any{
			[]map[string]any{
				{"binding": 0, "type": "uniform"},
				{"binding": 1, "type": "storage-read"},
				{"binding": 2, "type": "storage"},
			},
		},
	}); err != nil {
		return err
	}
	if g.fillPipe, err = wasmplugin.GPUCreateComputePipeline(map[string]any{
		"shader": g.fillSh,
		"bindGroups": []any{
			[]map[string]any{
				{"binding": 0, "type": "uniform", "hasDynamicOffset": true},
				{"binding": 1, "type": "storage-read"},
				{"binding": 2, "type": "texture"},
				{"binding": 3, "type": "storage"},
			},
		},
	}); err != nil {
		return err
	}

	if g.parallaxUniform, err = makeUniform(96, nil); err != nil {
		return err
	}
	if g.focusUniform, err = makeUniform(32, nil); err != nil {
		return err
	}
	depthBytes := uint32(st.depthW*st.depthH) * 4
	if g.nearnessBuf, err = makeStorage(depthBytes, nil); err != nil {
		return err
	}
	initFocus := make([]byte, 4)
	putF32(initFocus, 0, st.focusDepth)
	if g.focusStateBuf, err = makeStorage(4, initFocus); err != nil {
		return err
	}
	_, fillTotal := buildFillLevels(uint32(st.fillW), uint32(st.fillH))
	if g.filledBuf, err = makeStorage(fillTotal*4, nil); err != nil {
		return err
	}
	if g.rawDepthBuf, err = makeStorage(fastDepthPixels*4, nil); err != nil {
		return err
	}
	if g.rangeBuf, err = makeStorage(8, nil); err != nil {
		return err
	}
	if g.lowNearBuf, err = makeStorage(fastDepthPixels*4, nil); err != nil {
		return err
	}
	if g.highTmpABuf, err = makeStorage(depthBytes, nil); err != nil {
		return err
	}
	if g.highTmpBBuf, err = makeStorage(depthBytes, nil); err != nil {
		return err
	}

	if g.parallaxBG, err = wasmplugin.GPUCreateBindGroup(g.parallaxPipe, 0, []map[string]any{
		{"binding": 0, "buffer": g.parallaxUniform},
		{"binding": 1, "buffer": g.nearnessBuf},
		{"binding": 2, "texture": g.colourTex},
		{"binding": 3, "buffer": g.focusStateBuf},
		{"binding": 4, "buffer": g.filledBuf},
		{"binding": 5, "sampler": g.sampler},
	}); err != nil {
		return err
	}
	if g.focusBG, err = wasmplugin.GPUCreateBindGroup(g.focusPipe, 0, []map[string]any{
		{"binding": 0, "buffer": g.focusUniform},
		{"binding": 1, "buffer": g.nearnessBuf},
		{"binding": 2, "buffer": g.focusStateBuf},
	}); err != nil {
		return err
	}

	g.initDone = true
	return nil
}

func appendPostProcessCommands(cmds []map[string]any) ([]map[string]any, error) {
	g := &st.gpu
	dw := uint32(st.depthW)
	dh := uint32(st.depthH)
	gx := (dw + 7) / 8
	gy := (dh + 7) / 8

	redU := make([]byte, 16)
	putU32(redU, 0, fastDepthPixels)
	redUBuf, err := makeUniform(16, redU)
	if err != nil {
		return nil, err
	}
	trackTemp(redUBuf)
	redBG, err := wasmplugin.GPUCreateBindGroup(g.reducePipe, 0, []map[string]any{
		{"binding": 0, "buffer": redUBuf},
		{"binding": 1, "buffer": g.rawDepthBuf},
		{"binding": 2, "buffer": g.rangeBuf},
	})
	if err != nil {
		return nil, err
	}
	trackTemp(redBG)

	normU := make([]byte, 16)
	putU32(normU, 0, fastDepthPixels)
	modeVal := float32(1.0)
	if st.normMode == "metric" {
		modeVal = 0.0
	}
	putF32(normU, 4, modeVal)
	putF32(normU, 8, nearMeters)
	putF32(normU, 12, farMeters)
	normUBuf, err := makeUniform(16, normU)
	if err != nil {
		return nil, err
	}
	trackTemp(normUBuf)
	normBG, err := wasmplugin.GPUCreateBindGroup(g.normPipe, 0, []map[string]any{
		{"binding": 0, "buffer": normUBuf},
		{"binding": 1, "buffer": g.rawDepthBuf},
		{"binding": 2, "buffer": g.rangeBuf},
		{"binding": 3, "buffer": g.lowNearBuf},
	})
	if err != nil {
		return nil, err
	}
	trackTemp(normBG)

	upU := make([]byte, 32)
	putU32(upU, 0, fastDepthW)
	putU32(upU, 4, fastDepthH)
	putU32(upU, 8, dw)
	putU32(upU, 12, dh)
	putU32(upU, 16, uint32(st.imgW))
	putU32(upU, 20, uint32(st.imgH))
	if st.refine {
		putU32(upU, 24, 1)
	}
	upUBuf, err := makeUniform(32, upU)
	if err != nil {
		return nil, err
	}
	trackTemp(upUBuf)
	upBG, err := wasmplugin.GPUCreateBindGroup(g.upsamplePipe, 0, []map[string]any{
		{"binding": 0, "buffer": upUBuf},
		{"binding": 1, "buffer": g.lowNearBuf},
		{"binding": 2, "texture": g.colourTex},
		{"binding": 3, "buffer": g.highTmpABuf},
	})
	if err != nil {
		return nil, err
	}
	trackTemp(upBG)

	closeRad := int32(math.Round(float64(max(st.depthW, st.depthH)) / 512.0))
	if closeRad < 1 {
		closeRad = 1
	}
	closeU := make([]byte, 2*uniformSlotBytes)
	putU32(closeU, 0, dw)
	putU32(closeU, 4, dh)
	putU32(closeU, 8, uint32(closeRad))
	putU32(closeU, 12, 0)
	putU32(closeU, uniformSlotBytes, dw)
	putU32(closeU, uniformSlotBytes+4, dh)
	putU32(closeU, uniformSlotBytes+8, uint32(closeRad))
	putU32(closeU, uniformSlotBytes+12, 1)
	closeUBuf, err := makeUniform(uint32(len(closeU)), closeU)
	if err != nil {
		return nil, err
	}
	trackTemp(closeUBuf)
	dilateBG, err := wasmplugin.GPUCreateBindGroup(g.closePipe, 0, []map[string]any{
		{"binding": 0, "buffer": closeUBuf, "size": 16},
		{"binding": 1, "buffer": g.highTmpABuf},
		{"binding": 2, "buffer": g.highTmpBBuf},
	})
	if err != nil {
		return nil, err
	}
	trackTemp(dilateBG)
	erodeBG, err := wasmplugin.GPUCreateBindGroup(g.closePipe, 0, []map[string]any{
		{"binding": 0, "buffer": closeUBuf, "size": 16},
		{"binding": 1, "buffer": g.highTmpBBuf},
		{"binding": 2, "buffer": g.highTmpABuf},
	})
	if err != nil {
		return nil, err
	}
	trackTemp(erodeBG)

	grow := int32(math.Round(float64(max(st.depthW, st.depthH)) / 768.0))
	if grow < 1 {
		grow = 1
	}
	if grow > 4 {
		grow = 4
	}
	shU := make([]byte, 16)
	putU32(shU, 0, dw)
	putU32(shU, 4, dh)
	putU32(shU, 8, uint32(grow))
	if st.sharpen {
		putU32(shU, 12, 1)
	}
	shUBuf, err := makeUniform(16, shU)
	if err != nil {
		return nil, err
	}
	trackTemp(shUBuf)
	shBG, err := wasmplugin.GPUCreateBindGroup(g.sharpenPipe, 0, []map[string]any{
		{"binding": 0, "buffer": shUBuf},
		{"binding": 1, "buffer": g.highTmpABuf},
		{"binding": 2, "buffer": g.nearnessBuf},
	})
	if err != nil {
		return nil, err
	}
	trackTemp(shBG)

	cmds = append(cmds,
		map[string]any{"op": "computePass"},
		map[string]any{"op": "setComputePipeline", "pipeline": g.reducePipe},
		map[string]any{"op": "setBindGroup", "index": 0, "group": redBG},
		map[string]any{"op": "dispatch", "x": 1, "y": 1, "z": 1},
		map[string]any{"op": "computePass"},
		map[string]any{"op": "setComputePipeline", "pipeline": g.normPipe},
		map[string]any{"op": "setBindGroup", "index": 0, "group": normBG},
		map[string]any{"op": "dispatch", "x": (fastDepthPixels + 63) / 64, "y": 1, "z": 1},
		map[string]any{"op": "computePass"},
		map[string]any{"op": "setComputePipeline", "pipeline": g.upsamplePipe},
		map[string]any{"op": "setBindGroup", "index": 0, "group": upBG},
		map[string]any{"op": "dispatch", "x": gx, "y": gy, "z": 1},
	)
	if st.sharpen {
		cmds = append(cmds,
			map[string]any{"op": "computePass"},
			map[string]any{"op": "setComputePipeline", "pipeline": g.closePipe},
			map[string]any{"op": "setBindGroup", "index": 0, "group": dilateBG, "dynamicOffsets": []any{0}},
			map[string]any{"op": "dispatch", "x": gx, "y": gy, "z": 1},
			map[string]any{"op": "computePass"},
			map[string]any{"op": "setComputePipeline", "pipeline": g.closePipe},
			map[string]any{"op": "setBindGroup", "index": 0, "group": erodeBG, "dynamicOffsets": []any{uniformSlotBytes}},
			map[string]any{"op": "dispatch", "x": gx, "y": gy, "z": 1},
		)
	}
	cmds = append(cmds,
		map[string]any{"op": "computePass"},
		map[string]any{"op": "setComputePipeline", "pipeline": g.sharpenPipe},
		map[string]any{"op": "setBindGroup", "index": 0, "group": shBG},
		map[string]any{"op": "dispatch", "x": gx, "y": gy, "z": 1},
	)
	return cmds, nil
}

func runFastDepthCompute() error {
	g := &st.gpu
	plan, err := buildFastDepthPlan()
	if err != nil {
		return err
	}

	uBytes := encodeFastDepthUniforms(plan.ops, plan.slotCount)
	paramsBuf, err := makeUniform(uint32(len(uBytes)), uBytes)
	if err != nil {
		return err
	}
	trackTemp(paramsBuf)
	weightsBuf, err := makeStorage(uint32(len(plan.weightsF32)), plan.weightsF32)
	if err != nil {
		return err
	}
	trackTemp(weightsBuf)
	biasesBuf, err := makeStorage(uint32(len(plan.biasesF32)), plan.biasesF32)
	if err != nil {
		return err
	}
	trackTemp(biasesBuf)

	actA, err := makeStorage(fastDepthMaxAct*4, nil)
	if err != nil {
		return err
	}
	trackTemp(actA)
	actB, err := makeStorage(fastDepthMaxAct*4, nil)
	if err != nil {
		return err
	}
	trackTemp(actB)
	skip0, err := makeStorage(fastDepthSkip0Len*4, nil)
	if err != nil {
		return err
	}
	trackTemp(skip0)
	skip1, err := makeStorage(fastDepthSkip1Len*4, nil)
	if err != nil {
		return err
	}
	trackTemp(skip1)
	skip2, err := makeStorage(fastDepthSkip2Len*4, nil)
	if err != nil {
		return err
	}
	trackTemp(skip2)

	bufByID := map[uint8]uint32{
		bufActA:  actA,
		bufActB:  actB,
		bufSkip0: skip0,
		bufSkip1: skip1,
		bufSkip2: skip2,
		bufRawD:  g.rawDepthBuf,
	}

	prepU := make([]byte, 16)
	putU32(prepU, 0, uint32(st.imgW))
	putU32(prepU, 4, uint32(st.imgH))
	putU32(prepU, 8, fastDepthW)
	putU32(prepU, 12, fastDepthH)
	prepUBuf, err := makeUniform(16, prepU)
	if err != nil {
		return err
	}
	trackTemp(prepUBuf)
	prepBG, err := wasmplugin.GPUCreateBindGroup(g.prepPipe, 0, []map[string]any{
		{"binding": 0, "buffer": prepUBuf},
		{"binding": 1, "texture": g.colourTex},
		{"binding": 2, "buffer": actA},
	})
	if err != nil {
		return err
	}
	trackTemp(prepBG)

	cmds := []map[string]any{
		{"op": "computePass"},
		{"op": "setComputePipeline", "pipeline": g.prepPipe},
		{"op": "setBindGroup", "index": 0, "group": prepBG},
		{"op": "dispatch", "x": (fastDepthW + 7) / 8, "y": (fastDepthH + 7) / 8, "z": 1},
	}

	type convBGKey struct {
		pipe uint32
		src  uint8
		dst  uint8
	}
	convBGCache := map[convBGKey]uint32{}
	type resizeBGKey struct {
		src  uint8
		skip uint8
		dst  uint8
	}
	resizeBGCache := map[resizeBGKey]uint32{}

	for _, op := range plan.ops {
		if op.isResize {
			r := op.resize
			rk := resizeBGKey{src: r.src, skip: r.skip, dst: r.dst}
			bg, ok := resizeBGCache[rk]
			if !ok {
				bg, err = wasmplugin.GPUCreateBindGroup(g.resizePipe, 0, []map[string]any{
					{"binding": 0, "buffer": paramsBuf, "size": 16},
					{"binding": 1, "buffer": bufByID[r.src]},
					{"binding": 2, "buffer": bufByID[r.skip]},
					{"binding": 3, "buffer": bufByID[r.dst]},
				})
				if err != nil {
					return err
				}
				trackTemp(bg)
				resizeBGCache[rk] = bg
			}
			outHW := (r.inH * 2) * (r.inW * 2)
			cmds = append(cmds,
				map[string]any{"op": "computePass"},
				map[string]any{"op": "setComputePipeline", "pipeline": g.resizePipe},
				map[string]any{"op": "setBindGroup", "index": 0, "group": bg, "dynamicOffsets": []any{int(op.slot) * uniformSlotBytes}},
				map[string]any{"op": "dispatch", "x": (outHW + 63) / 64, "y": r.c, "z": 1},
			)
			continue
		}
		c := op.conv
		var pipe uint32
		gy := c.outC
		switch c.kind {
		case convKindStd:
			pipe = g.convStdPipe
		case convKindDW:
			pipe = g.convDWPipe
		default:
			pipe = g.convPWPipe
			gy = (c.outC + 3) / 4
		}
		ck := convBGKey{pipe: pipe, src: c.src, dst: c.dst}
		bg, ok := convBGCache[ck]
		if !ok {
			bg, err = wasmplugin.GPUCreateBindGroup(pipe, 0, []map[string]any{
				{"binding": 0, "buffer": paramsBuf, "size": 48},
				{"binding": 1, "buffer": weightsBuf},
				{"binding": 2, "buffer": biasesBuf},
				{"binding": 3, "buffer": bufByID[c.src]},
				{"binding": 4, "buffer": bufByID[c.dst]},
			})
			if err != nil {
				return err
			}
			trackTemp(bg)
			convBGCache[ck] = bg
		}
		outHW := c.outH * c.outW
		cmds = append(cmds,
			map[string]any{"op": "computePass"},
			map[string]any{"op": "setComputePipeline", "pipeline": pipe},
			map[string]any{"op": "setBindGroup", "index": 0, "group": bg, "dynamicOffsets": []any{int(op.slot) * uniformSlotBytes}},
			map[string]any{"op": "dispatch", "x": (outHW + 63) / 64, "y": gy, "z": 1},
		)
	}

	cmds, err = appendPostProcessCommands(cmds)
	if err != nil {
		return err
	}
	if err := wasmplugin.GPUDispatch(cmds); err != nil {
		return err
	}
	st.computing = true
	st.depthReadyFrame = st.frameCount + 1
	st.tempReleaseFrame = st.frameCount + 4
	st.hasFilled = false
	st.filledCutoff = -1
	_ = wasmplugin.StatusSet("正在 GPU 计算深度…")
	pushUI(true)
	return nil
}

func rerunPostProcessOnly() error {
	if !st.gpu.initDone || st.computing {
		return nil
	}
	cmds, err := appendPostProcessCommands(nil)
	if err != nil {
		return err
	}
	if err := wasmplugin.GPUDispatch(cmds); err != nil {
		return err
	}
	st.hasFilled = false
	st.filledCutoff = -1
	st.tempReleaseFrame = st.frameCount + 4
	if st.layer == "background" {
		_ = dispatchBackgroundFill()
	}
	return nil
}

func dispatchBackgroundFill() error {
	g := &st.gpu
	if !g.initDone || !st.hasDepth {
		return nil
	}
	levels, _ := buildFillLevels(uint32(st.fillW), uint32(st.fillH))
	grow := int32(math.Round(float64(max(st.fillW, st.fillH)) / 512.0))
	if grow < 1 {
		grow = 1
	}

	type fillStep struct {
		mode  uint32
		write fillLevel
		read  fillLevel
	}
	var steps []fillStep
	steps = append(steps, fillStep{mode: 0, write: levels[0], read: levels[0]})
	for k := 0; k+1 < len(levels); k++ {
		steps = append(steps, fillStep{mode: 1, write: levels[k+1], read: levels[k]})
	}
	for k := len(levels) - 2; k >= 0; k-- {
		steps = append(steps, fillStep{mode: 2, write: levels[k], read: levels[k+1]})
	}

	uData := make([]byte, len(steps)*uniformSlotBytes)
	for i, s := range steps {
		off := i * uniformSlotBytes
		putU32(uData, off, s.write.w)
		putU32(uData, off+4, s.write.h)
		putU32(uData, off+8, s.read.w)
		putU32(uData, off+12, s.read.h)
		putU32(uData, off+16, uint32(st.depthW))
		putU32(uData, off+20, uint32(st.depthH))
		putU32(uData, off+24, uint32(st.imgW))
		putU32(uData, off+28, uint32(st.imgH))
		putU32(uData, off+32, s.write.offset)
		putU32(uData, off+36, s.read.offset)
		putU32(uData, off+40, s.mode)
		putU32(uData, off+44, uint32(grow))
		putF32(uData, off+48, st.cutoff)
	}
	uBuf, err := makeUniform(uint32(len(uData)), uData)
	if err != nil {
		return err
	}
	trackTemp(uBuf)
	bg, err := wasmplugin.GPUCreateBindGroup(g.fillPipe, 0, []map[string]any{
		{"binding": 0, "buffer": uBuf, "size": 64},
		{"binding": 1, "buffer": g.nearnessBuf},
		{"binding": 2, "texture": g.colourTex},
		{"binding": 3, "buffer": g.filledBuf},
	})
	if err != nil {
		return err
	}
	trackTemp(bg)

	var cmds []map[string]any
	for i, s := range steps {
		cmds = append(cmds,
			map[string]any{"op": "computePass"},
			map[string]any{"op": "setComputePipeline", "pipeline": g.fillPipe},
			map[string]any{"op": "setBindGroup", "index": 0, "group": bg, "dynamicOffsets": []any{i * uniformSlotBytes}},
			map[string]any{"op": "dispatch", "x": (s.write.w + 7) / 8, "y": (s.write.h + 7) / 8, "z": 1},
		)
	}
	if err := wasmplugin.GPUDispatch(cmds); err != nil {
		return err
	}
	st.hasFilled = true
	st.filledCutoff = st.cutoff
	st.tempReleaseFrame = st.frameCount + 4
	return nil
}

func submitRenderPipeline(withFocus bool) {
	g := &st.gpu
	if !g.initDone {
		return
	}
	key := "base"
	if withFocus {
		key = "focus"
	}
	if key == st.lastSubmitKey {
		return
	}
	st.lastSubmitKey = key

	var cmds []map[string]any
	if withFocus {
		cmds = append(cmds,
			map[string]any{"op": "computePass"},
			map[string]any{"op": "setComputePipeline", "pipeline": g.focusPipe},
			map[string]any{"op": "setBindGroup", "index": 0, "group": g.focusBG},
			map[string]any{"op": "dispatch", "x": 1, "y": 1, "z": 1},
		)
	}
	cmds = append(cmds,
		map[string]any{"op": "clear", "color": []any{0.045, 0.048, 0.056, 1.0}, "depth": false},
		map[string]any{"op": "setPipeline", "pipeline": g.parallaxPipe},
		map[string]any{"op": "setBindGroup", "index": 0, "group": g.parallaxBG},
		map[string]any{"op": "draw", "vertexCount": 3},
	)
	_ = wasmplugin.GPUSubmit(cmds)
}

func updateUniformsAndRender(dt float32) {
	g := &st.gpu
	if !g.initDone {
		return
	}
	if st.idle == "sway" && !st.engaged && !st.reducedMotion {
		st.swayTime += dt
		mul := float32(1.0)
		if st.invert {
			mul = -1.0
		}
		st.targetX = float32(math.Sin(float64(st.swayTime)*math.Pi*2.0/7.0)) * 0.65 * mul
		st.targetY = float32(math.Sin(float64(st.swayTime)*math.Pi*2.0/11.0)) * 0.35 * mul
	}
	ease := float32(1.0 - math.Exp(float64(-dt/(smoothTauMs/1000.0))))
	st.pointerX += (st.targetX - st.pointerX) * ease
	st.pointerY += (st.targetY - st.pointerY) * ease

	steering := st.engaged && st.hasFocusUV
	swaying := st.idle == "sway" && !st.engaged && !st.reducedMotion
	followGoal := float32(0.0)
	if steering || swaying {
		followGoal = 1.0
	}
	blurGoal := float32(0.0)
	if st.focusBlurOn == "always" || steering {
		blurGoal = 1.0
	}
	gateEase := float32(1.0 - math.Exp(float64(-dt/0.25)))
	st.follow += (followGoal - st.follow) * gateEase
	st.blurGate += (blurGoal - st.blurGate) * gateEase

	fx, fy := st.pointerX*0.5+0.5, st.pointerY*0.5+0.5
	if st.hasFocusUV {
		fx, fy = st.focusU, st.focusV
	}

	effectiveBlur := st.focusBlur * st.blurGate
	runFocus := st.hasDepth && effectiveBlur > 0.005
	if runFocus {
		focusEase := float32(1.0 - math.Exp(float64(-dt/focusPullTau)))
		if st.snapFocus {
			focusEase = 1.0
			st.snapFocus = false
		}
		fb := st.focusScratch[:]
		putF32(fb, 0, fx)
		putF32(fb, 4, fy)
		putF32(fb, 8, st.follow)
		putF32(fb, 12, st.focusDepth)
		putF32(fb, 16, focusEase)
		putF32(fb, 20, 0)
		putF32(fb, 24, float32(st.depthW))
		putF32(fb, 28, float32(st.depthH))
		_ = wasmplugin.GPUWriteBufferRaw(g.focusUniform, 0, fb)
	} else if st.focusBlur <= 0.005 {
		st.snapFocus = true
	}

	scaleX, scaleY, offX, offY := containFit(st.physW, st.physH)
	aspect := float32(max(st.imgW, 1)) / float32(max(st.imgH, 1))
	hasRes := float32(0.0)
	if st.hasDepth {
		hasRes = 1.0
	}
	viewFlag := float32(0.0)
	if st.depthView {
		viewFlag = 1.0
	}
	darkFlag := float32(0.0)
	if st.isDark {
		darkFlag = 1.0
	}
	b := st.uniformScratch[:]
	putF32(b, 0, float32(max(st.physW, 1.0)))
	putF32(b, 4, float32(max(st.physH, 1.0)))
	putF32(b, 8, float32(st.depthW))
	putF32(b, 12, float32(st.depthH))
	putF32(b, 16, float32(st.imgW))
	putF32(b, 20, float32(st.imgH))
	putF32(b, 24, float32(st.fillW))
	putF32(b, 28, float32(st.fillH))
	putF32(b, 32, st.pointerX)
	putF32(b, 36, st.pointerY)
	putF32(b, 40, scaleX)
	putF32(b, 44, scaleY)
	putF32(b, 48, offX)
	putF32(b, 52, offY)
	putF32(b, 56, st.strength)
	putF32(b, 60, st.focusDepth)
	putF32(b, 64, hasRes)
	putF32(b, 68, viewFlag)
	putF32(b, 72, effectiveBlur)
	putF32(b, 76, layerIndex())
	putF32(b, 80, st.cutoff)
	putF32(b, 84, computeParallaxZoom(aspect))
	putF32(b, 88, darkFlag)
	putF32(b, 92, 0)
	_ = wasmplugin.GPUWriteBufferRaw(g.parallaxUniform, 0, b)

	submitRenderPipeline(runFocus)
}

func pointerToImageUV(px, py float32) (u, v float32, inside bool) {
	vw := float32(max(st.logicalW, 1.0))
	vh := float32(max(st.logicalH, 1.0))
	scaleX, scaleY, offX, offY := containFit(st.logicalW, st.logicalH)
	u = (px/vw)*scaleX + offX
	v = (py/vh)*scaleY + offY
	inside = u >= 0 && u <= 1 && v >= 0 && v <= 1
	return u, v, inside
}

func tryStartPipeline() {
	if st.gpu.initDone || st.computeFailed != "" {
		return
	}
	caps, err := wasmplugin.GPUCapabilities()
	if err != nil {
		return
	}
	ready, _ := caps["ready"].(bool)
	if !ready {
		st.waitingGPU = true
		return
	}
	st.waitingGPU = false
	computeOK, _ := caps["compute"].(bool)
	if !computeOK {
		st.computeFailed = "当前 GPU 后端不支持 Compute Shader"
		_ = wasmplugin.StatusSet(st.computeFailed)
		pushUI(true)
		return
	}
	if err := initRenderResources(); err != nil {
		st.computeFailed = "初始化失败: " + err.Error()
		_ = wasmplugin.StatusSet(st.computeFailed)
		pushUI(true)
		return
	}
	if soft, _ := caps["software"].(bool); soft {
		st.computeFailed = "软渲染后端：已跳过神经网络深度推理"
		_ = wasmplugin.StatusSet(st.computeFailed)
		updateUniformsAndRender(0.016)
		pushUI(true)
		return
	}
	if err := runFastDepthCompute(); err != nil {
		st.computeFailed = "深度计算失败: " + err.Error()
		_ = wasmplugin.StatusSet(st.computeFailed)
		pushUI(true)
		return
	}
	updateUniformsAndRender(0.016)
}

func parseActionFloat(v any, fallback float32, lo, hi float32) float32 {
	var parsed float64
	switch n := v.(type) {
	case float64:
		parsed = n
	case string:
		p, err := strconv.ParseFloat(n, 64)
		if err != nil {
			return fallback
		}
		parsed = p
	default:
		return fallback
	}
	return clampf(float32(parsed), lo, hi)
}

func handleAction(actionID string, value any) {
	switch actionID {
	case "dp.recompute":
		if st.gpu.initDone && !st.computing {
			_ = runFastDepthCompute()
		}
	case "dp.reset":
		st.engaged = false
		st.hasFocusUV = false
		st.targetX = 0
		st.targetY = 0
		st.pointerX = 0
		st.pointerY = 0
		st.snapFocus = true
	case "dp.layer":
		if s, ok := value.(string); ok {
			switch s {
			case "image", "foreground", "flat", "background":
				st.layer = s
				if s == "background" && (!st.hasFilled || math.Abs(float64(st.filledCutoff-st.cutoff)) > 0.005) {
					_ = dispatchBackgroundFill()
				}
			}
		}
	case "dp.depthView":
		if b, ok := value.(bool); ok {
			st.depthView = b
		} else {
			st.depthView = !st.depthView
		}
	case "dp.strength":
		st.strength = parseActionFloat(value, st.strength, 0.0, 0.25)
	case "dp.focusDepth":
		st.focusDepth = parseActionFloat(value, st.focusDepth, 0.0, 1.0)
		st.snapFocus = true
	case "dp.focusBlur":
		st.focusBlur = parseActionFloat(value, st.focusBlur, 0.0, 1.0)
		st.snapFocus = true
	case "dp.focusBlurOn":
		if s, ok := value.(string); ok && (s == "always" || s == "hover") {
			st.focusBlurOn = s
		}
	case "dp.cutoff":
		st.cutoff = parseActionFloat(value, st.cutoff, 0.05, 0.95)
		if st.layer == "background" && st.hasDepth {
			_ = dispatchBackgroundFill()
		}
	case "dp.normMode":
		if s, ok := value.(string); ok && (s == "auto" || s == "metric") && s != st.normMode {
			st.normMode = s
			_ = rerunPostProcessOnly()
		}
	case "dp.zoom":
		if s, ok := value.(string); ok && (s == "auto" || s == "fixed" || s == "none") {
			st.zoomMode = s
		}
	case "dp.idle":
		if s, ok := value.(string); ok && (s == "sway" || s == "none") {
			st.idle = s
		}
	case "dp.refine":
		next := !st.refine
		if b, ok := value.(bool); ok {
			next = b
		}
		if next != st.refine {
			st.refine = next
			_ = rerunPostProcessOnly()
		}
	case "dp.sharpen":
		next := !st.sharpen
		if b, ok := value.(bool); ok {
			next = b
		}
		if next != st.sharpen {
			st.sharpen = next
			_ = rerunPostProcessOnly()
		}
	case "dp.invert":
		if b, ok := value.(bool); ok {
			st.invert = b
		} else {
			st.invert = !st.invert
		}
	}
	pushUI(false)
}

func init() {
	wasmplugin.RegisterNative(wasmplugin.NativeHandlers{
		OnMount: func(_ map[string]any) {
			st.logicalW, st.logicalH = wasmplugin.UIGetViewport()
			st.physW, st.physH = st.logicalW, st.logicalH
			parseAppTheme(wasmplugin.AppGetState())
			_ = wasmplugin.InputSetInteractive(true)
			_ = wasmplugin.FrameSetContinuous(true)
			wasmplugin.InputSetCoalesce(true)
			tryStartPipeline()
			pushUI(true)
		},
		OnEvent: func(ev map[string]any) {
			evType, _ := ev["type"].(string)
			switch evType {
			case "action":
				id, _ := ev["actionId"].(string)
				handleAction(id, ev["value"])
			case "appStateChanged":
				if sm, ok := ev["state"].(map[string]any); ok {
					parseAppTheme(sm)
				}
			case "viewport":
				if w, ok := ev["width"].(float64); ok && w > 0 {
					st.logicalW = w
				}
				if h, ok := ev["height"].(float64); ok && h > 0 {
					st.logicalH = h
				}
			case "resize":
				if w, ok := ev["width"].(float64); ok && w > 0 {
					st.physW = w
				}
				if h, ok := ev["height"].(float64); ok && h > 0 {
					st.physH = h
				}
			case "doubleClick":
				st.engaged = false
				st.hasFocusUV = false
				st.targetX = 0
				st.targetY = 0
				st.snapFocus = true
			}
		},
		OnPointer: func(ev wasmplugin.PointerEvent) {
			if ev.Kind == wasmplugin.PointerLeave {
				st.engaged = false
				st.hasFocusUV = false
				st.targetX = 0
				st.targetY = 0
				return
			}
			u, v, inside := pointerToImageUV(ev.X, ev.Y)
			mul := float32(1.0)
			if st.invert {
				mul = -1.0
			}
			st.engaged = true
			st.hasFocusUV = inside
			cu := clampf(u, 0, 1)
			cv := clampf(v, 0, 1)
			st.focusU = cu
			st.focusV = cv
			st.targetX = (cu*2 - 1) * mul
			st.targetY = (cv*2 - 1) * mul
		},
		OnFrame: func(dt float32, width, height uint32) {
			st.frameCount++
			if width > 0 && height > 0 {
				st.physW = float64(width)
				st.physH = float64(height)
			}
			if !st.gpu.initDone && st.waitingGPU {
				tryStartPipeline()
				return
			}
			if !st.gpu.initDone {
				return
			}
			if st.computing && st.frameCount >= st.depthReadyFrame {
				st.computing = false
				st.hasDepth = true
				_ = wasmplugin.StatusSet("")
				if st.layer == "background" {
					_ = dispatchBackgroundFill()
				}
				pushUI(true)
			}
			if len(st.gpu.tempHandles) > 0 && st.frameCount >= st.tempReleaseFrame {
				releaseTemps()
			}
			updateUniformsAndRender(dt)
		},
		OnUnmount: func() {
			releaseTemps()
			_ = wasmplugin.FrameSetContinuous(false)
			_ = wasmplugin.InputSetInteractive(false)
		},
	})
}

func main() {}
