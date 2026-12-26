package nsapp

import (
	"encoding/binary"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"slices"
	"sync"

	"bowerbird/core"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/ui"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

const canvasGridWGSL = `
struct GridUniforms {
	viewport: vec4<f32>,
	params: vec4<f32>,
	bgColor: vec4<f32>,
	dotColor: vec4<f32>,
}

@group(0) @binding(0) var<uniform> u: GridUniforms;

struct VertexOut {
	@builtin(position) pos: vec4<f32>,
	@location(0) screenPt: vec2<f32>,
}

@vertex
fn vs_main(@builtin(vertex_index) vid: u32) -> VertexOut {
	var out: VertexOut;
	var ndc = vec2<f32>(-1.0, -1.0);
	if (vid == 1u) {
		ndc = vec2<f32>(3.0, -1.0);
	} else if (vid == 2u) {
		ndc = vec2<f32>(-1.0, 3.0);
	}
	out.pos = vec4<f32>(ndc, 0.0, 1.0);
	out.screenPt = vec2<f32>(
		(ndc.x * 0.5 + 0.5) * u.viewport.x,
		(0.5 - ndc.y * 0.5) * u.viewport.y
	);
	return out;
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let zoom = u.params.x;
	let spacing = u.params.y;
	let dotRadius = u.params.z;
	let showDots = u.params.w;
	var col = u.bgColor;
	if (showDots > 0.5) {
		let worldPt = in.screenPt / zoom + u.viewport.zw;
		let cell = fract(worldPt / spacing + vec2<f32>(0.5, 0.5)) - vec2<f32>(0.5, 0.5);
		let distPx = length(cell * spacing * zoom);
		let dotAlpha = (1.0 - smoothstep(dotRadius - 0.55, dotRadius + 0.55, distPx)) * u.dotColor.a;
		col = vec4<f32>(mix(col.rgb, u.dotColor.rgb, dotAlpha), 1.0);
	}
	return col;
}
`

const canvasCardWGSL = `
struct CardUniforms {
	viewport: vec4<f32>,
	rect: vec4<f32>,
	style: vec4<f32>,
	borderColor: vec4<f32>,
	fillColor: vec4<f32>,
}

@group(0) @binding(0) var<uniform> u: CardUniforms;
@group(1) @binding(0) var cardTex: texture_2d<f32>;
@group(1) @binding(1) var cardSamp: sampler;

struct VertexOut {
	@builtin(position) pos: vec4<f32>,
	@location(0) localPt: vec2<f32>,
}

@vertex
fn vs_main(@builtin(vertex_index) vid: u32) -> VertexOut {
	let pad = 14.0;
	let x0 = u.rect.x - pad;
	let y0 = u.rect.y - pad;
	let x1 = u.rect.x + u.rect.z + pad;
	let y1 = u.rect.y + u.rect.w + pad;

	var pt = vec2<f32>(x0, y0);
	if (vid == 1u) {
		pt = vec2<f32>(x1, y0);
	} else if (vid == 2u) {
		pt = vec2<f32>(x1, y1);
	} else if (vid == 3u) {
		pt = vec2<f32>(x0, y0);
	} else if (vid == 4u) {
		pt = vec2<f32>(x1, y1);
	} else if (vid == 5u) {
		pt = vec2<f32>(x0, y1);
	}

	var out: VertexOut;
	let ndcX = (pt.x / max(u.viewport.x, 1.0)) * 2.0 - 1.0;
	let ndcY = 1.0 - (pt.y / max(u.viewport.y, 1.0)) * 2.0;
	out.pos = vec4<f32>(ndcX, ndcY, 0.0, 1.0);
	out.localPt = pt - u.rect.xy;
	return out;
}

fn sdRoundedBox(p: vec2<f32>, b: vec2<f32>, r: f32) -> f32 {
	let q = abs(p) - b + vec2<f32>(r, r);
	return min(max(q.x, q.y), 0.0) + length(max(q, vec2<f32>(0.0, 0.0))) - r;
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let size = u.rect.zw;
	let halfSize = size * 0.5;
	let p = in.localPt - halfSize;
	let radius = min(u.style.x, min(halfSize.x, halfSize.y));
	let borderW = u.style.y;
	let texAspect = u.style.z;
	let hasTex = u.style.w;

	let uvRaw = clamp(in.localPt / max(size, vec2<f32>(1.0, 1.0)), vec2<f32>(0.0, 0.0), vec2<f32>(1.0, 1.0));
	let boxAspect = size.x / max(size.y, 1.0);
	var uv = uvRaw;
	var insideTex = 1.0;
	if (texAspect > 0.001) {
		if (texAspect > boxAspect) {
			let scale = texAspect / boxAspect;
			uv.y = (uvRaw.y - 0.5) * scale + 0.5;
		} else {
			let scale = boxAspect / texAspect;
			uv.x = (uvRaw.x - 0.5) * scale + 0.5;
		}
		if (uv.x < 0.0 || uv.x > 1.0 || uv.y < 0.0 || uv.y > 1.0) {
			insideTex = 0.0;
		}
	}
	let sampled = textureSample(cardTex, cardSamp, clamp(uv, vec2<f32>(0.0, 0.0), vec2<f32>(1.0, 1.0)));
	var baseCol = u.fillColor;
	if (hasTex > 0.5 && insideTex > 0.5) {
		baseCol = sampled;
	}

	let d = sdRoundedBox(p, halfSize, radius);
	let shadowD = sdRoundedBox(p - vec2<f32>(0.0, 3.0), halfSize, radius);
	let shadowAlpha = exp(-max(shadowD, 0.0) * 0.24) * 0.16;

	let fillMask = 1.0 - smoothstep(-0.75, 0.75, d);
	let innerMask = 1.0 - smoothstep(-0.75, 0.75, d + borderW);
	let borderMask = clamp(fillMask - innerMask, 0.0, 1.0);

	var col = vec4<f32>(0.0, 0.0, 0.0, shadowAlpha * (1.0 - fillMask));
	if (fillMask > 0.001) {
		let bodyRgb = mix(baseCol.rgb, u.borderColor.rgb, borderMask * u.borderColor.a);
		let bodyA = max(baseCol.a * innerMask, u.borderColor.a * borderMask);
		let outA = bodyA + col.a * (1.0 - bodyA);
		let outRgb = (bodyRgb * bodyA + col.rgb * col.a * (1.0 - bodyA)) / max(outA, 0.0001);
		col = vec4<f32>(outRgb, outA);
	}
	return col;
}
`

const canvasStrokeWGSL = `
struct StrokeUniforms {
	viewport: vec4<f32>,
	xform: vec4<f32>,
}

@group(0) @binding(0) var<uniform> u: StrokeUniforms;

struct VertexIn {
	@location(0) pos: vec2<f32>,
	@location(1) off: vec2<f32>,
	@location(2) color: vec4<f32>,
}

struct VertexOut {
	@builtin(position) pos: vec4<f32>,
	@location(0) color: vec4<f32>,
	@location(1) localOff: vec2<f32>,
	@location(2) halfW: f32,
}

@vertex
fn vs_main(in: VertexIn) -> VertexOut {
	var out: VertexOut;
	let center = in.pos * u.xform.xy + u.viewport.zw;
	let offPx = in.off * u.xform.z;
	let rad = length(offPx);
	var screenPt = center;
	if (rad > 0.0001) {
		let expanded = offPx * ((rad + 0.85) / rad);
		screenPt = center + expanded;
		out.localOff = expanded;
		out.halfW = rad;
	} else {
		out.localOff = vec2<f32>(0.0, 0.0);
		out.halfW = 1000.0;
	}
	let ndcX = (screenPt.x / max(u.viewport.x, 1.0)) * 2.0 - 1.0;
	let ndcY = 1.0 - (screenPt.y / max(u.viewport.y, 1.0)) * 2.0;
	out.pos = vec4<f32>(ndcX, ndcY, 0.0, 1.0);
	out.color = in.color;
	return out;
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let d = length(in.localOff);
	let hw = max(in.halfW, 0.5);
	let aa = 1.0 - smoothstep(max(hw - 0.65, 0.0), hw + 0.65, d);
	let a = in.color.a * aa;
	if (a <= 0.001) {
		discard;
	}
	return vec4<f32>(in.color.rgb, a);
}
`

var (
	canvasShadersOnce sync.Once
	canvasGridMod     *gpu.ShaderModule
	canvasCardMod     *gpu.ShaderModule
	canvasStrokeMod   *gpu.ShaderModule
)

func canvasGPUShaderModules() (*gpu.ShaderModule, *gpu.ShaderModule, *gpu.ShaderModule) {
	canvasShadersOnce.Do(func() {
		canvasGridMod = gpu.MustCompileWGSL(canvasGridWGSL)
		canvasCardMod = gpu.MustCompileWGSL(canvasCardWGSL)
		canvasStrokeMod = gpu.MustCompileWGSL(canvasStrokeWGSL)
	})
	return canvasGridMod, canvasCardMod, canvasStrokeMod
}

func colorToRGBAf(c nsgocore.Color) (float32, float32, float32, float32) {
	u := uint32(c)
	r := float32((u>>24)&0xFF) / 255.0
	g := float32((u>>16)&0xFF) / 255.0
	b := float32((u>>8)&0xFF) / 255.0
	a := float32(u&0xFF) / 255.0
	return r, g, b, a
}

func packFloats(dst []byte, vals ...float32) {
	for i, v := range vals {
		binary.LittleEndian.PutUint32(dst[i*4:], math.Float32bits(v))
	}
}

type gpuTextureEntry struct {
	tex     *gpu.Texture
	bg      *gpu.BindGroup
	aspect  float32
	loading bool
	failed  bool
}

type gpuVertexRange struct {
	first uint32
	count uint32
}

type canvasGPURenderer struct {
	cx     *nsgocore.Scope
	ws     *Workspace
	ctrl   *canvasController
	colors ui.Colors

	dev         *gpu.Device
	gridPipe    *gpu.Pipeline
	cardPipe    *gpu.Pipeline
	strokePipe  *gpu.Pipeline
	uniformRing *gpu.RingBuffer
	gridBG      *gpu.BindGroup
	cardDynBG   *gpu.BindGroup
	strokeBG    *gpu.BindGroup
	cardTexBGL  *gpu.BindGroupLayout
	sampler     *gpu.Sampler
	fallbackTex *gpu.Texture
	fallbackBG  *gpu.BindGroup

	committedBuf      *gpu.Buffer
	committedBufCap   uint64
	committedBytes    []byte
	cachedStrokesRev  int
	worldRange        gpuVertexRange
	nodeStrokeRanges  map[string]gpuVertexRange

	dynBuf     *gpu.Buffer
	dynBufCap  uint64
	scratchVtx []byte

	texCache map[string]*gpuTextureEntry

	physW   int
	physH   int
	dirty   bool
	lastGen uint64
}

func newCanvasGPURenderer(cx *nsgocore.Scope, ws *Workspace, ctrl *canvasController, colors ui.Colors) *canvasGPURenderer {
	return &canvasGPURenderer{
		cx:               cx,
		ws:               ws,
		ctrl:             ctrl,
		colors:           colors,
		texCache:         make(map[string]*gpuTextureEntry),
		nodeStrokeRanges: make(map[string]gpuVertexRange),
		cachedStrokesRev: -1,
		dirty:            true,
	}
}

func (r *canvasGPURenderer) MarkDirty() {
	r.dirty = true
}

func (r *canvasGPURenderer) OnResize(w, h int) {
	if w > 0 && h > 0 && (w != r.physW || h != r.physH) {
		r.physW = w
		r.physH = h
		r.dirty = true
	}
}

func (r *canvasGPURenderer) OnDeviceLost(_ gpu.DeviceLostEvent) {
	r.dev = nil
	r.gridPipe = nil
	r.cardPipe = nil
	r.strokePipe = nil
	r.uniformRing = nil
	r.committedBuf = nil
	r.committedBufCap = 0
	r.cachedStrokesRev = -1
	r.dynBuf = nil
	r.dynBufCap = 0
	clear(r.texCache)
	r.dirty = true
}

func (r *canvasGPURenderer) OnReady(dev *gpu.Device) {
	r.dev = dev
	clear(r.texCache)
	r.committedBuf = nil
	r.committedBufCap = 0
	r.cachedStrokesRev = -1
	r.dynBuf = nil
	r.dynBufCap = 0
	r.dirty = true

	gridMod, cardMod, strokeMod := canvasGPUShaderModules()
	fmtColor := dev.SurfaceFormat()

	ring, err := dev.CreateRingBuffer(r.cx, gpu.RingBufferDesc{
		Label:    "canvas-uniform-ring",
		SlotSize: 256 * 1024,
		Usage:    gpu.UsageUniform,
		Retained: true,
	})
	if err != nil {
		return
	}
	r.uniformRing = ring

	dynUniformBGL, err := dev.CreateBindGroupLayout(r.cx, []gpu.BindGroupLayoutEntry{
		{Binding: 0, Visibility: gpu.StageVertex | gpu.StageFragment, Type: gpu.BindingUniform, HasDynamicOffset: true},
	})
	if err != nil {
		return
	}
	cardTexBGL, err := dev.CreateBindGroupLayout(r.cx, []gpu.BindGroupLayoutEntry{
		{Binding: 0, Visibility: gpu.StageFragment, Type: gpu.BindingTexture},
		{Binding: 1, Visibility: gpu.StageFragment, Type: gpu.BindingSampler},
	})
	if err != nil {
		return
	}
	r.cardTexBGL = cardTexBGL

	r.gridBG, err = dev.CreateBindGroup(r.cx, dynUniformBGL, []gpu.BindGroupEntry{
		{Binding: 0, Buffer: ring.Buffer(), Size: 64},
	})
	if err != nil {
		return
	}
	r.cardDynBG, err = dev.CreateBindGroup(r.cx, dynUniformBGL, []gpu.BindGroupEntry{
		{Binding: 0, Buffer: ring.Buffer(), Size: 80},
	})
	if err != nil {
		return
	}
	r.strokeBG, err = dev.CreateBindGroup(r.cx, dynUniformBGL, []gpu.BindGroupEntry{
		{Binding: 0, Buffer: ring.Buffer(), Size: 32},
	})
	if err != nil {
		return
	}

	r.sampler, err = dev.CreateSampler(r.cx, gpu.SamplerDesc{
		Label:        "canvas-linear-sampler",
		MinFilter:    gpu.FilterLinear,
		MagFilter:    gpu.FilterLinear,
		MipmapFilter: gpu.FilterLinear,
		AddressU:     gpu.AddressClampToEdge,
		AddressV:     gpu.AddressClampToEdge,
		Retained:     true,
	})
	if err != nil {
		return
	}

	fallbackImg := image.NewRGBA(image.Rect(0, 0, 1, 1))
	fallbackImg.Pix[0], fallbackImg.Pix[1], fallbackImg.Pix[2], fallbackImg.Pix[3] = 255, 255, 255, 255
	r.fallbackTex, err = dev.CreateTexture(r.cx, gpu.TextureDesc{
		Label:    "canvas-fallback-1x1",
		Width:    1,
		Height:   1,
		Format:   gpu.FormatRGBA8Unorm,
		Usage:    gpu.TextureSampled | gpu.TextureCopyDst,
		Retained: true,
	})
	if err != nil {
		return
	}
	dev.WriteTextureRGBA(r.fallbackTex, 0, 0, fallbackImg)
	r.fallbackBG, err = dev.CreateBindGroup(r.cx, cardTexBGL, []gpu.BindGroupEntry{
		{Binding: 0, Texture: r.fallbackTex},
		{Binding: 1, Sampler: r.sampler},
	})
	if err != nil {
		return
	}

	r.gridPipe, err = dev.CreatePipeline(r.cx, gpu.PipelineDesc{
		Label:    "canvas-grid-pipe",
		Vertex:   gpu.ShaderStage{Module: gridMod, EntryPoint: "vs_main"},
		Fragment: gpu.ShaderStage{Module: gridMod, EntryPoint: "fs_main"},
		Layouts:  []*gpu.BindGroupLayout{dynUniformBGL},
		Primitive: gpu.PrimitiveState{
			Topology: gpu.TopologyTriangleList,
		},
		Targets: []gpu.ColorTargetState{{Format: fmtColor}},
	})
	if err != nil {
		return
	}

	r.cardPipe, err = dev.CreatePipeline(r.cx, gpu.PipelineDesc{
		Label:    "canvas-card-pipe",
		Vertex:   gpu.ShaderStage{Module: cardMod, EntryPoint: "vs_main"},
		Fragment: gpu.ShaderStage{Module: cardMod, EntryPoint: "fs_main"},
		Layouts:  []*gpu.BindGroupLayout{dynUniformBGL, cardTexBGL},
		Primitive: gpu.PrimitiveState{
			Topology: gpu.TopologyTriangleList,
		},
		Targets: []gpu.ColorTargetState{{
			Format: fmtColor,
			Blend:  gpu.BlendAlpha(),
		}},
	})
	if err != nil {
		return
	}

	r.strokePipe, err = dev.CreatePipeline(r.cx, gpu.PipelineDesc{
		Label:    "canvas-stroke-pipe",
		Vertex:   gpu.ShaderStage{Module: strokeMod, EntryPoint: "vs_main"},
		Fragment: gpu.ShaderStage{Module: strokeMod, EntryPoint: "fs_main"},
		Layouts:  []*gpu.BindGroupLayout{dynUniformBGL},
		VertexBuffers: []gpu.VertexBufferLayout{{
			Stride: gpuStrokeVertexStride,
			Attributes: []gpu.VertexAttribute{
				{Location: 0, Offset: 0, Format: gpu.VertexFloat32x2},
				{Location: 1, Offset: 2 * 4, Format: gpu.VertexFloat32x2},
				{Location: 2, Offset: 4 * 4, Format: gpu.VertexFloat32x4},
			},
		}},
		Primitive: gpu.PrimitiveState{
			Topology: gpu.TopologyTriangleList,
		},
		Targets: []gpu.ColorTargetState{{
			Format: fmtColor,
			Blend:  gpu.BlendAlpha(),
		}},
	})
	if err != nil {
		return
	}
}

func decodeFileToRGBA(path string, maxSide int) (*image.RGBA, float32, bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 1, false
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		return nil, 1, false
	}
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return nil, 1, false
	}
	aspect := float32(sw) / float32(sh)
	dw, dh := sw, sh
	if maxSide > 0 && (sw > maxSide || sh > maxSide) {
		if sw >= sh {
			dw = maxSide
			dh = max(1, int(math.Round(float64(sh)*float64(maxSide)/float64(sw))))
		} else {
			dh = maxSide
			dw = max(1, int(math.Round(float64(sw)*float64(maxSide)/float64(sh))))
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	if dw == sw && dh == sh {
		draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
		return dst, aspect, true
	}
	for y := 0; y < dh; y++ {
		sy := b.Min.Y + y*sh/dh
		for x := 0; x < dw; x++ {
			sx := b.Min.X + x*sw/dw
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	return dst, aspect, true
}

func (r *canvasGPURenderer) textureForPath(path string) (*gpu.BindGroup, float32, bool) {
	if path == "" || r.dev == nil || r.cardTexBGL == nil || r.sampler == nil {
		return r.fallbackBG, 1, false
	}
	if ent, ok := r.texCache[path]; ok {
		if ent.bg != nil {
			return ent.bg, ent.aspect, true
		}
		return r.fallbackBG, 1, false
	}
	ent := &gpuTextureEntry{loading: true}
	r.texCache[path] = ent
	dev := r.dev
	run := func() {
		rgba, aspect, ok := decodeFileToRGBA(path, 2048)
		upload := func() {
			if r.cx.Disposed() || r.dev != dev {
				return
			}
			ent.loading = false
			if !ok || rgba == nil {
				ent.failed = true
				return
			}
			tex, err := dev.CreateTexture(r.cx, gpu.TextureDesc{
				Label:    "canvas-node-tex",
				Width:    uint32(rgba.Bounds().Dx()),
				Height:   uint32(rgba.Bounds().Dy()),
				Format:   gpu.FormatRGBA8Unorm,
				Usage:    gpu.TextureSampled | gpu.TextureCopyDst,
				Retained: true,
			})
			if err != nil {
				ent.failed = true
				return
			}
			dev.WriteTextureRGBA(tex, 0, 0, rgba)
			bg, err := dev.CreateBindGroup(r.cx, r.cardTexBGL, []gpu.BindGroupEntry{
				{Binding: 0, Texture: tex},
				{Binding: 1, Sampler: r.sampler},
			})
			if err != nil {
				ent.failed = true
				return
			}
			ent.tex = tex
			ent.bg = bg
			ent.aspect = aspect
			r.dirty = true
		}
		if r.ws != nil && !r.ws.syncLoad {
			r.ws.postUI(upload)
		} else {
			upload()
		}
	}
	if r.ws != nil && r.ws.syncLoad {
		run()
	} else {
		go run()
	}
	if ent.bg != nil {
		return ent.bg, ent.aspect, true
	}
	return r.fallbackBG, 1, false
}

func (r *canvasGPURenderer) ensureBuffer(buf **gpu.Buffer, capPtr *uint64, needed uint64, label string) bool {
	if needed == 0 || r.dev == nil {
		return false
	}
	if *buf != nil && *capPtr >= needed {
		return true
	}
	capBytes := max(uint64(256*1024), needed*2)
	b, err := r.dev.CreateBuffer(r.cx, gpu.BufferDesc{
		Label: label,
		Size:  capBytes,
		Usage: gpu.UsageVertex | gpu.UsageCopyDst,
	})
	if err != nil {
		return false
	}
	*buf = b
	*capPtr = capBytes
	return true
}

func (r *canvasGPURenderer) rebuildCommittedStrokes() {
	rev := r.ctrl.strokesRev.GetUntracked()
	if rev == r.cachedStrokesRev && (len(r.committedBytes) == 0 || r.committedBuf != nil) {
		return
	}
	r.cachedStrokesRev = rev
	r.committedBytes = r.committedBytes[:0]
	r.worldRange = gpuVertexRange{}
	clear(r.nodeStrokeRanges)

	if len(r.ctrl.strokes) == 0 {
		return
	}

	worldStart := uint32(0)
	byNode := make(map[string][]core.CanvasStroke)
	for _, sk := range r.ctrl.strokes {
		if len(sk.Points) == 0 {
			continue
		}
		if sk.TargetItemID == "" {
			col := parseCanvasColor(sk.Color, sk.Opacity)
			cr, cg, cb, ca := colorToRGBAf(col)
			tessellateStroke(&r.committedBytes, sk.Points, sk.Width*0.5, 6.0, cr, cg, cb, ca)
		} else {
			byNode[sk.TargetItemID] = append(byNode[sk.TargetItemID], sk)
		}
	}
	worldEnd := uint32(len(r.committedBytes) / gpuStrokeVertexStride)
	if worldEnd > worldStart {
		r.worldRange = gpuVertexRange{first: worldStart, count: worldEnd - worldStart}
	}

	for nodeID, list := range byNode {
		start := uint32(len(r.committedBytes) / gpuStrokeVertexStride)
		for _, sk := range list {
			col := parseCanvasColor(sk.Color, sk.Opacity)
			cr, cg, cb, ca := colorToRGBAf(col)
			tessellateStroke(&r.committedBytes, sk.Points, sk.Width*0.5, 0.014, cr, cg, cb, ca)
		}
		end := uint32(len(r.committedBytes) / gpuStrokeVertexStride)
		if end > start {
			r.nodeStrokeRanges[nodeID] = gpuVertexRange{first: start, count: end - start}
		}
	}

	if len(r.committedBytes) > 0 && r.ensureBuffer(&r.committedBuf, &r.committedBufCap, uint64(len(r.committedBytes)), "canvas-committed-vtx") {
		r.dev.WriteBuffer(r.committedBuf, 0, r.committedBytes)
	}
}

type gpuDrawBatch struct {
	firstVertex uint32
	vertexCount uint32
	hasScissor  bool
	sx, sy      int32
	sw, sh      int32
}

func (r *canvasGPURenderer) OnFrame(frame *gpu.Frame) {
	if r.dev == nil || r.gridPipe == nil || r.cardPipe == nil || r.strokePipe == nil || r.uniformRing == nil {
		return
	}
	gen := r.ctrl.renderGen.Load()
	if !r.dirty && gen == r.lastGen {
		return
	}
	r.dirty = false
	r.lastGen = gen

	vw := float32(r.ctrl.viewportW)
	vh := float32(r.ctrl.viewportH)
	if vw < 1 {
		vw = 900
	}
	if vh < 1 {
		vh = 640
	}
	surfW, surfH := r.dev.SurfaceSize()
	if surfW <= 0 || surfH <= 0 {
		surfW, surfH = r.physW, r.physH
	}
	if surfW <= 0 || surfH <= 0 {
		surfW = int(math.Ceil(float64(vw)))
		surfH = int(math.Ceil(float64(vh)))
	}
	scaleX := float64(surfW) / float64(vw)
	scaleY := float64(surfH) / float64(vh)

	cam := r.ctrl.cameraSig.GetUntracked()
	zoom := clampZoom(cam.Zoom)
	nodes := r.ctrl.nodesSig.GetUntracked()
	selIDs := r.ctrl.selectedIDs.GetUntracked()
	curTool := r.ctrl.tool.GetUntracked()

	bgR, bgG, bgB, _ := colorToRGBAf(r.colors.Background())
	dotCol := ui.Black(0.12)
	if r.cx.Dark() {
		dotCol = ui.White(0.11)
	}
	dotR, dotG, dotB, dotA := colorToRGBAf(dotCol)
	spacing := float32(40.0)
	if zoom < 0.35 {
		spacing = 200.0
	} else if zoom < 0.6 {
		spacing = 80.0
	}
	showDots := float32(1.0)
	if float64(spacing)*zoom < 10.0 {
		showDots = 0.0
	}
	dotRad := float32(1.25)
	if zoom < 0.5 {
		dotRad = 0.95
	}

	gridU, gridOff, err := r.uniformRing.Alloc(64)
	if err != nil {
		return
	}
	packFloats(gridU.Data,
		vw, vh, float32(cam.X), float32(cam.Y),
		float32(zoom), spacing, dotRad, showDots,
		bgR, bgG, bgB, 1.0,
		dotR, dotG, dotB, dotA,
	)

	r.rebuildCommittedStrokes()

	screenStrokeU, screenStrokeOff, err := r.uniformRing.Alloc(32)
	if err != nil {
		return
	}
	packFloats(screenStrokeU.Data, vw, vh, 0, 0, 1, 1, 1, 0)

	var worldStrokeOff uint32
	if r.worldRange.count > 0 {
		u, off, uErr := r.uniformRing.Alloc(32)
		if uErr == nil {
			packFloats(u.Data, vw, vh, float32(-cam.X*zoom), float32(-cam.Y*zoom), float32(zoom), float32(zoom), float32(zoom), 0)
			worldStrokeOff = off
		}
	}

	r.scratchVtx = r.scratchVtx[:0]
	var dynBatches []gpuDrawBatch

	nodeMap := make(map[string]core.CanvasNode, len(nodes))
	for _, n := range nodes {
		nodeMap[n.ID] = n
	}

	if live := r.ctrl.liveStroke; live != nil && len(live.Points) > 0 {
		col := parseCanvasColor(live.Color, live.Opacity)
		cr, cg, cb, ca := colorToRGBAf(col)
		firstV := uint32(len(r.scratchVtx) / gpuStrokeVertexStride)
		if live.TargetItemID == "" {
			screenPts := make([]core.CanvasStrokePoint, len(live.Points))
			for i, p := range live.Points {
				screenPts[i] = core.CanvasStrokePoint{
					X: (p.X - cam.X) * zoom,
					Y: (p.Y - cam.Y) * zoom,
					P: p.P,
				}
			}
			tessellateScreenStroke(&r.scratchVtx, screenPts, live.Width*zoom*0.5, cr, cg, cb, ca)
			cnt := uint32(len(r.scratchVtx)/gpuStrokeVertexStride) - firstV
			if cnt > 0 {
				dynBatches = append(dynBatches, gpuDrawBatch{firstVertex: firstV, vertexCount: cnt})
			}
		} else if nd, ok := nodeMap[live.TargetItemID]; ok {
			nx := (nd.X - cam.X) * zoom
			ny := (nd.Y - cam.Y) * zoom
			nw := nd.W * zoom
			nh := nd.H * zoom
			if nx+nw >= 0 && ny+nh >= 0 && nx <= float64(vw) && ny <= float64(vh) {
				screenPts := make([]core.CanvasStrokePoint, len(live.Points))
				for i, p := range live.Points {
					screenPts[i] = core.CanvasStrokePoint{
						X: nx + p.X*nw,
						Y: ny + p.Y*nh,
						P: p.P,
					}
				}
				scale := max(0.4, min(nd.W, nd.H)/320.0)
				tessellateScreenStroke(&r.scratchVtx, screenPts, live.Width*scale*zoom*0.5, cr, cg, cb, ca)
				cnt := uint32(len(r.scratchVtx)/gpuStrokeVertexStride) - firstV
				if cnt > 0 {
					scX := max(int32(0), int32(math.Floor(max(0, nx)*scaleX)))
					scY := max(int32(0), int32(math.Floor(max(0, ny)*scaleY)))
					scR := min(int32(surfW), int32(math.Ceil(min(float64(vw), nx+nw)*scaleX)))
					scB := min(int32(surfH), int32(math.Ceil(min(float64(vh), ny+nh)*scaleY)))
					if scR > scX && scB > scY {
						dynBatches = append(dynBatches, gpuDrawBatch{
							firstVertex: firstV,
							vertexCount: cnt,
							hasScissor:  true,
							sx:          scX,
							sy:          scY,
							sw:          scR - scX,
							sh:          scB - scY,
						})
					}
				}
			}
		}
	}

	type nodeStrokeDraw struct {
		rng    gpuVertexRange
		dynOff uint32
		sx, sy int32
		sw, sh int32
	}
	var nodeStrokeDraws []nodeStrokeDraw
	if r.committedBuf != nil && len(r.nodeStrokeRanges) > 0 {
		for _, nd := range nodes {
			rng, ok := r.nodeStrokeRanges[nd.ID]
			if !ok || rng.count == 0 {
				continue
			}
			nx := (nd.X - cam.X) * zoom
			ny := (nd.Y - cam.Y) * zoom
			nw := nd.W * zoom
			nh := nd.H * zoom
			if nx+nw < 0 || ny+nh < 0 || nx > float64(vw) || ny > float64(vh) {
				continue
			}
			scX := max(int32(0), int32(math.Floor(max(0, nx)*scaleX)))
			scY := max(int32(0), int32(math.Floor(max(0, ny)*scaleY)))
			scR := min(int32(surfW), int32(math.Ceil(min(float64(vw), nx+nw)*scaleX)))
			scB := min(int32(surfH), int32(math.Ceil(min(float64(vh), ny+nh)*scaleY)))
			if scR <= scX || scB <= scY {
				continue
			}
			u, off, uErr := r.uniformRing.Alloc(32)
			if uErr != nil {
				break
			}
			offScale := max(0.4, min(nd.W, nd.H)/320.0) * zoom
			packFloats(u.Data, vw, vh, float32(nx), float32(ny), float32(nw), float32(nh), float32(offScale), 0)
			nodeStrokeDraws = append(nodeStrokeDraws, nodeStrokeDraw{
				rng:    rng,
				dynOff: off,
				sx:     scX,
				sy:     scY,
				sw:     scR - scX,
				sh:     scB - scY,
			})
		}
	}

	overlayStart := uint32(len(r.scratchVtx) / gpuStrokeVertexStride)
	accR, accG, accB, accA := colorToRGBAf(r.colors.Accent())
	edgeDefCol := ui.Black(0.28)
	if r.cx.Dark() {
		edgeDefCol = ui.White(0.32)
	}
	edR, edG, edB, edA := colorToRGBAf(edgeDefCol)
	selEdgeID := r.ctrl.selectedEdgeID.GetUntracked()

	for _, e := range r.ctrl.edgesSig.GetUntracked() {
		fromN, ok0 := nodeMap[e.FromNodeID]
		toN, ok1 := nodeMap[e.ToNodeID]
		if !ok0 || !ok1 {
			continue
		}
		x0 := float32((fromN.X + fromN.W - cam.X) * zoom)
		y0 := float32((fromN.Y + fromN.H*0.5 - cam.Y) * zoom)
		x1 := float32((toN.X - cam.X) * zoom)
		y1 := float32((toN.Y + toN.H*0.5 - cam.Y) * zoom)
		if e.ID == selEdgeID {
			appendEdgeBezier(&r.scratchVtx, x0, y0, x1, y1, 2.8, accR, accG, accB, 0.95, true)
		} else {
			appendEdgeBezier(&r.scratchVtx, x0, y0, x1, y1, 1.8, edR, edG, edB, edA, true)
		}
	}

	if lk := r.ctrl.liveLink; lk != nil {
		if fromN, ok := nodeMap[lk.FromNodeID]; ok {
			sx0 := float32((fromN.X + fromN.W - cam.X) * zoom)
			sy0 := float32((fromN.Y + fromN.H*0.5 - cam.Y) * zoom)
			sx1 := float32(lk.CurX)
			sy1 := float32(lk.CurY)
			if lk.FromSide == portSideLeft {
				sx1 = float32((fromN.X - cam.X) * zoom)
				sy1 = float32((fromN.Y + fromN.H*0.5 - cam.Y) * zoom)
				sx0 = float32(lk.CurX)
				sy0 = float32(lk.CurY)
			}
			if lk.SnapNodeID != "" {
				if snapN, okS := nodeMap[lk.SnapNodeID]; okS {
					if lk.FromSide == portSideLeft {
						sx0 = float32((snapN.X + snapN.W - cam.X) * zoom)
						sy0 = float32((snapN.Y + snapN.H*0.5 - cam.Y) * zoom)
					} else {
						sx1 = float32((snapN.X - cam.X) * zoom)
						sy1 = float32((snapN.Y + snapN.H*0.5 - cam.Y) * zoom)
					}
				}
			}
			appendEdgeBezier(&r.scratchVtx, sx0, sy0, sx1, sy1, 2.2, accR, accG, accB, 0.92, true)
		}
	} else if pm := r.ctrl.pendingLinkMenu.GetUntracked(); pm != nil {
		if fromN, ok := nodeMap[pm.FromNodeID]; ok {
			tx := float32((pm.WorldX - cam.X) * zoom)
			ty := float32((pm.WorldY - cam.Y) * zoom)
			sx0 := float32((fromN.X + fromN.W - cam.X) * zoom)
			sy0 := float32((fromN.Y + fromN.H*0.5 - cam.Y) * zoom)
			sx1, sy1 := tx, ty
			if pm.FromSide == portSideLeft {
				sx1 = float32((fromN.X - cam.X) * zoom)
				sy1 = float32((fromN.Y + fromN.H*0.5 - cam.Y) * zoom)
				sx0, sy0 = tx, ty
			}
			appendEdgeBezier(&r.scratchVtx, sx0, sy0, sx1, sy1, 2.2, accR, accG, accB, 0.92, true)
			appendDisc(&r.scratchVtx, tx, ty, 3.6, accR, accG, accB, 0.95, 12)
		}
	}

	hoverNodeID := r.ctrl.hoverNodeID.GetUntracked()
	hoverPort := r.ctrl.hoverPortSig.GetUntracked()
	snapLinkID := ""
	if r.ctrl.liveLink != nil {
		snapLinkID = r.ctrl.liveLink.SnapNodeID
	}
	surfPR, surfPG, surfPB, _ := colorToRGBAf(r.colors.Surface())
	mutedPR, mutedPG, mutedPB, _ := colorToRGBAf(r.colors.Muted())
	bdrPR, bdrPG, bdrPB, bdrPA := colorToRGBAf(r.colors.Border())
	if curTool == canvasToolSelect {
		for _, nd := range nodes {
			if nd.Status == core.CanvasNodeStatusGenerating {
				continue
			}
			showPorts := nd.ID == hoverNodeID || nd.ID == snapLinkID || slices.Contains(selIDs, nd.ID) || r.ctrl.liveLink != nil
			if !showPorts {
				continue
			}
			lx := float32((nd.X - cam.X) * zoom)
			ly := float32((nd.Y + nd.H*0.5 - cam.Y) * zoom)
			rx := float32((nd.X + nd.W - cam.X) * zoom)
			ry := ly
			drawPort := func(px, py float32, active bool) {
				rad := float32(8.0)
				if active {
					rad = 9.5
					appendDisc(&r.scratchVtx, px, py, rad+1.2, accR, accG, accB, 0.95, 18)
					appendDisc(&r.scratchVtx, px, py, rad, accR, accG, accB, 1.0, 18)
					arm := rad * 0.48
					thick := float32(1.6)
					appendFilledRect(&r.scratchVtx, px-arm, py-thick*0.5, arm*2, thick, 1, 1, 1, 1)
					appendFilledRect(&r.scratchVtx, px-thick*0.5, py-arm, thick, arm*2, 1, 1, 1, 1)
					return
				}
				appendDisc(&r.scratchVtx, px, py, rad+1.0, bdrPR, bdrPG, bdrPB, max(0.85, bdrPA), 18)
				appendDisc(&r.scratchVtx, px, py, rad, surfPR, surfPG, surfPB, 0.98, 18)
				arm := rad * 0.48
				thick := float32(1.5)
				appendFilledRect(&r.scratchVtx, px-arm, py-thick*0.5, arm*2, thick, mutedPR, mutedPG, mutedPB, 0.95)
				appendFilledRect(&r.scratchVtx, px-thick*0.5, py-arm, thick, arm*2, mutedPR, mutedPG, mutedPB, 0.95)
			}
			drawPort(lx, ly, (hoverPort.NodeID == nd.ID && hoverPort.Side == portSideLeft) || (snapLinkID == nd.ID && r.ctrl.liveLink != nil && r.ctrl.liveLink.FromSide == portSideRight))
			drawPort(rx, ry, (hoverPort.NodeID == nd.ID && hoverPort.Side == portSideRight) || (snapLinkID == nd.ID && r.ctrl.liveLink != nil && r.ctrl.liveLink.FromSide == portSideLeft))
		}
	}

	if curTool == canvasToolSelect && len(selIDs) == 1 {
		if nd, ok := nodeMap[selIDs[0]]; ok && nd.Status != core.CanvasNodeStatusGenerating && canvasNodeResizable(nd) {
			x0 := float32((nd.X - cam.X) * zoom)
			y0 := float32((nd.Y - cam.Y) * zoom)
			x1 := float32((nd.X + nd.W - cam.X) * zoom)
			y1 := float32((nd.Y + nd.H - cam.Y) * zoom)
			hoverH := r.ctrl.hoverHandleSig.GetUntracked()
			corners := [4]struct {
				h canvasResizeHandle
				x float32
				y float32
			}{
				{resizeHandleNW, x0, y0},
				{resizeHandleNE, x1, y0},
				{resizeHandleSW, x0, y1},
				{resizeHandleSE, x1, y1},
			}
			for _, h := range corners {
				rad := float32(4.5)
				if hoverH == h.h {
					rad = 6.0
				}
				appendDisc(&r.scratchVtx, h.x, h.y, rad+1.8, accR, accG, accB, 1.0, 14)
				appendDisc(&r.scratchVtx, h.x, h.y, rad-0.2, 1.0, 1.0, 1.0, 1.0, 14)
			}
		}
	}

	if mr := r.ctrl.marqueeSig.GetUntracked(); mr != nil {
		x := float32(min(mr.X0, mr.X1))
		y := float32(min(mr.Y0, mr.Y1))
		w := float32(math.Abs(mr.X1 - mr.X0))
		h := float32(math.Abs(mr.Y1 - mr.Y0))
		if w > 0.5 && h > 0.5 {
			appendFilledRect(&r.scratchVtx, x, y, w, h, accR, accG, accB, 0.11)
			appendStrokedRect(&r.scratchVtx, x, y, w, h, 1.25, accR, accG, accB, 0.85)
		}
	}

	stylusSnap := currentStylusSnapshot()
	showPenCursor := curTool == canvasToolBrush || curTool == canvasToolEraser || (curTool == canvasToolSelect && stylusSnap.HasTablet)
	if showPenCursor {
		if r.ctrl.hasCursor {
			cp := r.ctrl.cursorPt
			bw := r.ctrl.brushWidth.GetUntracked()
			isEraserCursor := curTool == canvasToolEraser || (stylusSnap.HasTablet && stylusSnap.IsEraser)
			var rad float32
			if isEraserCursor {
				rad = float32(max(12.0, bw*0.75))
			} else {
				rad = float32(bw * zoom * 0.5)
			}
			if rad < 3 {
				rad = 3
			}
			cxPt := float32(cp.X)
			cyPt := float32(cp.Y)
			appendRing(&r.scratchVtx, cxPt, cyPt, rad, 2.2, 1, 1, 1, 0.85, 24)
			if isEraserCursor {
				dr, dg, db, _ := colorToRGBAf(r.colors.Danger())
				appendRing(&r.scratchVtx, cxPt, cyPt, rad, 1.2, dr, dg, db, 0.9, 24)
			} else {
				br, bg, bb, _ := colorToRGBAf(parseCanvasColor(r.ctrl.brushColor.GetUntracked(), 1))
				appendRing(&r.scratchVtx, cxPt, cyPt, rad, 1.2, br, bg, bb, 0.95, 24)
			}
		}
	}

	overlayCount := uint32(len(r.scratchVtx)/gpuStrokeVertexStride) - overlayStart
	if overlayCount > 0 {
		dynBatches = append(dynBatches, gpuDrawBatch{firstVertex: overlayStart, vertexCount: overlayCount})
	}

	hasDynVtx := len(r.scratchVtx) > 0 && r.ensureBuffer(&r.dynBuf, &r.dynBufCap, uint64(len(r.scratchVtx)), "canvas-dyn-vtx")
	if hasDynVtx {
		r.dev.WriteBuffer(r.dynBuf, 0, r.scratchVtx)
	}

	type cardDraw struct {
		dynOff uint32
		texBG  *gpu.BindGroup
	}
	var cards []cardDraw
	borderDefR, borderDefG, borderDefB, borderDefA := colorToRGBAf(r.colors.Border())
	insetR, insetG, insetB, insetA := colorToRGBAf(r.colors.Inset())
	surfR, surfG, surfB, surfA := colorToRGBAf(r.colors.Surface())

	for _, n := range nodes {
		if n.Kind == core.CanvasNodeKindText || n.Status == core.CanvasNodeStatusGenerating || n.Status == core.CanvasNodeStatusError {
			continue
		}
		sx := float32((n.X - cam.X) * zoom)
		sy := float32((n.Y - cam.Y) * zoom)
		sw := float32(max(12.0, n.W*zoom))
		sh := float32(max(12.0, n.H*zoom))
		if sx+sw+16 < 0 || sy+sh+16 < 0 || sx-16 > vw || sy-16 > vh {
			continue
		}
		var imgPath string
		if n.Kind != core.CanvasNodeKindBoard && n.ItemID != "" && r.ws != nil {
			if it, ok := r.ws.CanvasItemByID(n.ItemID); ok {
				imgPath = r.ws.ItemImagePathCached(it)
			}
		}
		texBG, aspect, hasTex := r.textureForPath(imgPath)
		uSlice, dynOff, allocErr := r.uniformRing.Alloc(80)
		if allocErr != nil {
			break
		}
		isSel := slices.Contains(selIDs, n.ID)
		bw := float32(1.0)
		br, bg, bb, ba := borderDefR, borderDefG, borderDefB, borderDefA
		if isSel {
			bw = 2.0
			br, bg, bb, ba = accR, accG, accB, accA
		}
		hasTexF := float32(0.0)
		fr, fg, fb, fa := insetR, insetG, insetB, insetA
		if n.Kind == core.CanvasNodeKindBoard {
			fr, fg, fb, fa = 1.0, 1.0, 1.0, 1.0
			texBG = r.fallbackBG
			hasTexF = 0.0
		} else if hasTex {
			hasTexF = 1.0
			fr, fg, fb, fa = surfR, surfG, surfB, surfA
		}
		packFloats(uSlice.Data,
			vw, vh, 0, 0,
			sx, sy, sw, sh,
			8.0, bw, aspect, hasTexF,
			br, bg, bb, ba,
			fr, fg, fb, fa,
		)
		cards = append(cards, cardDraw{dynOff: dynOff, texBG: texBG})
	}

	pass := frame.BeginRenderPass(gpu.RenderPassDesc{})
	pass.ClearColor(r.colors.Background())

	pass.SetPipeline(r.gridPipe)
	pass.SetBindGroup(0, r.gridBG, gridOff)
	pass.Draw(3, 0)

	if len(cards) > 0 {
		pass.SetPipeline(r.cardPipe)
		for _, cd := range cards {
			pass.SetBindGroup(0, r.cardDynBG, cd.dynOff)
			pass.SetBindGroup(1, cd.texBG)
			pass.Draw(6, 0)
		}
	}

	fullW := int32(max(1, surfW))
	fullH := int32(max(1, surfH))
	scissorActive := false

	if r.committedBuf != nil && (r.worldRange.count > 0 || len(nodeStrokeDraws) > 0) {
		pass.SetPipeline(r.strokePipe)
		pass.SetVertexBuffer(0, r.committedBuf, 0)
		if r.worldRange.count > 0 {
			pass.SetBindGroup(0, r.strokeBG, worldStrokeOff)
			pass.Draw(r.worldRange.count, r.worldRange.first)
		}
		for _, ns := range nodeStrokeDraws {
			pass.SetScissor(ns.sx, ns.sy, ns.sw, ns.sh)
			scissorActive = true
			pass.SetBindGroup(0, r.strokeBG, ns.dynOff)
			pass.Draw(ns.rng.count, ns.rng.first)
		}
	}

	if hasDynVtx && len(dynBatches) > 0 {
		pass.SetPipeline(r.strokePipe)
		pass.SetBindGroup(0, r.strokeBG, screenStrokeOff)
		pass.SetVertexBuffer(0, r.dynBuf, 0)
		for _, b := range dynBatches {
			if b.hasScissor {
				pass.SetScissor(b.sx, b.sy, b.sw, b.sh)
				scissorActive = true
			} else if scissorActive {
				pass.SetScissor(0, 0, fullW, fullH)
				scissorActive = false
			}
			pass.Draw(b.vertexCount, b.firstVertex)
		}
	}

	pass.End()
	frame.Submit()
}
