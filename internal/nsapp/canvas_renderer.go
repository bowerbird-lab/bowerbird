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
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"

	"bowerbird/core"
	appui "bowerbird/pkg/ui"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/ui"
	_ "golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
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
	let pad = 2.0;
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
	var basePremul = vec4<f32>(u.fillColor.rgb * u.fillColor.a, u.fillColor.a);
	if (hasTex > 0.5 && insideTex > 0.5) {
		basePremul = sampled;
	}

	let d = sdRoundedBox(p, halfSize, radius);
	let fillMask = 1.0 - smoothstep(-0.75, 0.75, d);
	if (fillMask <= 0.001) {
		discard;
	}
	var borderMask = 0.0;
	var innerMask = fillMask;
	if (borderW > 0.001) {
		innerMask = 1.0 - smoothstep(-0.75, 0.75, d + borderW);
		borderMask = clamp(fillMask - innerMask, 0.0, 1.0);
	}
	let inner = basePremul * innerMask;
	let borderA = u.borderColor.a * borderMask;
	let border = vec4<f32>(u.borderColor.rgb * borderA, borderA);
	let outCol = border + inner * (1.0 - border.a);
	if (outCol.a <= 0.001) {
		discard;
	}
	return outCol;
}
`

const canvasCapsuleWGSL = `
struct CapsuleUniforms {
	viewport: vec4<f32>,
	xform: vec4<f32>,
}

@group(0) @binding(0) var<uniform> u: CapsuleUniforms;

struct VertexIn {
	@location(0) corner: vec2<f32>,
	@location(1) p0: vec2<f32>,
	@location(2) p1: vec2<f32>,
	@location(3) radii: vec2<f32>,
	@location(4) color: vec4<f32>,
}

struct VertexOut {
	@builtin(position) pos: vec4<f32>,
	@location(0) localUV: vec2<f32>,
	@location(1) segInfo: vec3<f32>,
	@location(2) color: vec4<f32>,
}

@vertex
fn vs_main(in: VertexIn) -> VertexOut {
	var out: VertexOut;
	let a = in.p0 * u.xform.xy + u.viewport.zw;
	let b = in.p1 * u.xform.xy + u.viewport.zw;
	let isRing = in.radii.y < 0.0;
	let r0 = max(in.radii.x * u.xform.z, 0.35);
	var r1 = max(in.radii.y * u.xform.z, 0.35);
	var halfT = 0.0;
	if (isRing) {
		halfT = max(-in.radii.y * u.xform.z, 0.5);
		r1 = -halfT;
	}

	let ab = b - a;
	let segLen = length(ab);
	var dir = vec2<f32>(1.0, 0.0);
	if (segLen > 0.0001) {
		dir = ab / segLen;
	}
	let perp = vec2<f32>(-dir.y, dir.x);

	let pad = 1.25;
	var extentL = r0 + pad;
	var extentR = r1 + pad;
	var extentV = max(r0, r1) + pad;
	if (isRing) {
		let outer = r0 + halfT + pad;
		extentL = outer;
		extentR = outer;
		extentV = outer;
	}
	let uCoord = mix(-extentL, segLen + extentR, in.corner.x * 0.5 + 0.5);
	let vCoord = in.corner.y * extentV;
	let screenPt = a + dir * uCoord + perp * vCoord;

	let ndcX = (screenPt.x / max(u.viewport.x, 1.0)) * 2.0 - 1.0;
	let ndcY = 1.0 - (screenPt.y / max(u.viewport.y, 1.0)) * 2.0;
	out.pos = vec4<f32>(ndcX, ndcY, 0.0, 1.0);
	out.localUV = vec2<f32>(uCoord, vCoord);
	out.segInfo = vec3<f32>(segLen, r0, r1);
	out.color = in.color;
	return out;
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let p = in.localUV;
	let segLen = in.segInfo.x;
	let r0 = in.segInfo.y;
	let r1 = in.segInfo.z;
	var d = 0.0;
	if (r1 < 0.0) {
		d = abs(length(p) - r0) - (-r1);
	} else if (segLen <= 0.0001) {
		d = length(p) - max(r0, r1);
	} else {
		let dr = r0 - r1;
		if (abs(dr) >= segLen) {
			if (r0 >= r1) {
				d = length(p) - r0;
			} else {
				d = length(vec2<f32>(p.x - segLen, p.y)) - r1;
			}
		} else {
			let py = abs(p.y);
			let sinT = dr / segLen;
			let cosT = sqrt(max(1.0 - sinT * sinT, 0.0));
			let s = p.x * cosT - py * sinT;
			if (s < 0.0) {
				d = length(vec2<f32>(p.x, py)) - r0;
			} else if (s > segLen * cosT) {
				d = length(vec2<f32>(p.x - segLen, py)) - r1;
			} else {
				d = p.x * sinT + py * cosT - r0;
			}
		}
	}
	let aa = 1.0 - smoothstep(-0.6, 0.6, d);
	let a = in.color.a * aa;
	if (a <= 0.002) {
		discard;
	}
	return vec4<f32>(in.color.rgb, a);
}
`

const canvasFlatWGSL = `
struct FlatUniforms {
	viewport: vec4<f32>,
}

@group(0) @binding(0) var<uniform> u: FlatUniforms;

struct VertexIn {
	@location(0) pos: vec2<f32>,
	@location(1) color: vec4<f32>,
}

struct VertexOut {
	@builtin(position) pos: vec4<f32>,
	@location(0) color: vec4<f32>,
}

@vertex
fn vs_main(in: VertexIn) -> VertexOut {
	var out: VertexOut;
	let ndcX = (in.pos.x / max(u.viewport.x, 1.0)) * 2.0 - 1.0;
	let ndcY = 1.0 - (in.pos.y / max(u.viewport.y, 1.0)) * 2.0;
	out.pos = vec4<f32>(ndcX, ndcY, 0.0, 1.0);
	out.color = in.color;
	return out;
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	return in.color;
}
`

var (
	canvasShadersOnce sync.Once
	canvasGridMod     *gpu.ShaderModule
	canvasCardMod     *gpu.ShaderModule
	canvasCapsuleMod  *gpu.ShaderModule
	canvasFlatMod     *gpu.ShaderModule
)

func canvasGPUShaderModules() (*gpu.ShaderModule, *gpu.ShaderModule, *gpu.ShaderModule, *gpu.ShaderModule) {
	canvasShadersOnce.Do(func() {
		canvasGridMod = gpu.MustCompileWGSL(canvasGridWGSL)
		canvasCardMod = gpu.MustCompileWGSL(canvasCardWGSL)
		canvasCapsuleMod = gpu.MustCompileWGSL(canvasCapsuleWGSL)
		canvasFlatMod = gpu.MustCompileWGSL(canvasFlatWGSL)
	})
	return canvasGridMod, canvasCardMod, canvasCapsuleMod, canvasFlatMod
}

var unitQuadCornersBytes = func() []byte {
	coords := [12]float32{
		-1, -1,
		1, -1,
		1, 1,
		-1, -1,
		1, 1,
		-1, 1,
	}
	b := make([]byte, len(coords)*4)
	for i, v := range coords {
		binary.LittleEndian.PutUint32(b[i*4:], math.Float32bits(v))
	}
	return b
}()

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

const (
	canvasTexDecodeMaxConcurrency = 3
	canvasTexCacheMaxBytes        = 128 << 20
	canvasTexCacheMaxEntries      = 256
	canvasTexThumbScreenThreshold = 420.0
	canvasTexThumbMaxSide         = 512
	canvasTexFullMaxSide          = 2048
)

var canvasTexDecodeSem = make(chan struct{}, canvasTexDecodeMaxConcurrency)

type gpuTextureEntry struct {
	tex       *gpu.Texture
	bg        *gpu.BindGroup
	aspect    float32
	sizeBytes int64
	lastUsed  uint64
	loading   bool
	failed    bool
	evicted   atomic.Bool
}

type gpuInstanceRange struct {
	first uint32
	count uint32
}

type CanvasRenderMode uint8

const (
	CanvasRenderModeInfinite CanvasRenderMode = iota
	CanvasRenderModeFocusedDraw
)

type CanvasRenderSource interface {
	RenderMode() CanvasRenderMode
	RenderGen() uint64
	ViewportSize() (float64, float64)
	Camera() core.CanvasCamera
	Nodes() []core.CanvasNode
	Groups() []core.CanvasGroup
	NodeByID(id string) (core.CanvasNode, bool)
	Edges() []core.CanvasEdge
	StrokeEntries() []strokeEntry
	StrokesState() (rev uint64, appendOnly bool)
	LiveStream() *liveStrokeStream
	SelectionState() (selectedIDs []string, selectedEdgeID string)
	OverlayInteractionState() (tool string, hoverNodeID string, hoverPort canvasPortHit, hoverHandle canvasResizeHandle, marquee *canvasMarqueeRect, liveLink *canvasLiveLink, pendingLink *canvasPendingLinkMenu)
	BrushLinkTarget() (fromID, toID string)
	BrushCursorState() (hasCursor bool, pt nsgocore.Point, brushColor string, brushWidth float64, tool string)
	FocusedNode() (core.CanvasNode, bool)
}

func (e *CanvasEngine) RenderMode() CanvasRenderMode { return CanvasRenderModeInfinite }
func (e *CanvasEngine) ViewportSize() (float64, float64) {
	return e.viewportW, e.viewportH
}
func (e *CanvasEngine) StrokeEntries() []strokeEntry { return e.strokes }
func (e *CanvasEngine) StrokesState() (uint64, bool) { return e.strokesRev, e.strokesAppend }
func (e *CanvasEngine) LiveStream() *liveStrokeStream {
	return e.liveStream
}
func (e *CanvasEngine) SelectionState() ([]string, string) {
	return e.selectedIDs, e.selectedEdge
}
func (e *CanvasEngine) OverlayInteractionState() (string, string, canvasPortHit, canvasResizeHandle, *canvasMarqueeRect, *canvasLiveLink, *canvasPendingLinkMenu) {
	return e.tool, e.hoverNodeID, e.hoverPort, e.hoverHandle, e.marquee, e.liveLink, e.hud.PendingLinkMenu.GetUntracked()
}
func (e *CanvasEngine) BrushLinkTarget() (string, string) {
	return e.brushLinkFromID, e.brushLinkToID
}
func (e *CanvasEngine) BrushCursorState() (bool, nsgocore.Point, string, float64, string) {
	return e.hasCursor, e.cursorPt, e.brushColor, e.brushWidth, e.tool
}
func (e *CanvasEngine) FocusedNode() (core.CanvasNode, bool) {
	return core.CanvasNode{}, false
}

type CanvasRenderer struct {
	cx     *nsgocore.Scope
	ws     *Workspace
	src    CanvasRenderSource
	colors ui.Colors

	dev         *gpu.Device
	gridPipe    *gpu.Pipeline
	cardPipe    *gpu.Pipeline
	capsulePipe *gpu.Pipeline
	flatPipe    *gpu.Pipeline
	edgePipe    *gpu.Pipeline
	uniformRing *gpu.RingBuffer
	unitQuadVB  *gpu.Buffer
	gridBG      *gpu.BindGroup
	cardDynBG   *gpu.BindGroup
	capsuleBG   *gpu.BindGroup
	flatBG      *gpu.BindGroup
	edgeBG      *gpu.BindGroup
	cardTexBGL  *gpu.BindGroupLayout
	sampler     *gpu.Sampler
	fallbackTex *gpu.Texture
	fallbackBG  *gpu.BindGroup

	worldStrokeBuf    *gpu.Buffer
	worldStrokeCap    uint64
	worldStrokeBytes  []byte
	worldStrokeCount  uint32
	worldStrokeSource int

	nodeStrokeBuf    *gpu.Buffer
	nodeStrokeCap    uint64
	nodeStrokeBytes  []byte
	nodeStrokeRanges map[string]gpuInstanceRange

	cachedStrokesRev uint64
	hasStrokeCache   bool

	liveBakedBuf   *gpu.Buffer
	liveBakedCap   uint64
	liveTailBuf    *gpu.Buffer
	liveTailCap    uint64
	lastLiveStream *liveStrokeStream

	overlayCapBuf   *gpu.Buffer
	overlayCapCap   uint64
	overlayCapBytes []byte

	overlayFlatBuf   *gpu.Buffer
	overlayFlatCap   uint64
	overlayFlatBytes []byte

	edgeVertBuf       *gpu.Buffer
	edgeVertCap       uint64
	edgeVertBytes     []byte
	edgeFlowTime      float64
	edgeFlowingActive bool

	texCache      map[string]*gpuTextureEntry
	texCacheBytes int64
	itemPathCache map[string]canvasImagePaths
	frameSeq      uint64
	texGen        atomic.Uint64
	disposed      atomic.Bool

	physW   int
	physH   int
	dirty   bool
	lastGen uint64
}

func NewCanvasRenderer(cx *nsgocore.Scope, ws *Workspace, src CanvasRenderSource, colors ui.Colors) *CanvasRenderer {
	return &CanvasRenderer{
		cx:               cx,
		ws:               ws,
		src:              src,
		colors:           colors,
		texCache:         make(map[string]*gpuTextureEntry),
		itemPathCache:    make(map[string]canvasImagePaths),
		nodeStrokeRanges: make(map[string]gpuInstanceRange),
		dirty:            true,
	}
}

func (r *CanvasRenderer) MarkDirty() {
	r.dirty = true
}

func (r *CanvasRenderer) OnResize(w, h int) {
	if w > 0 && h > 0 && (w != r.physW || h != r.physH) {
		r.physW = w
		r.physH = h
		r.dirty = true
	}
}

func (r *CanvasRenderer) closeTextureEntry(ent *gpuTextureEntry) {
	if ent == nil {
		return
	}
	ent.evicted.Store(true)
	if ent.sizeBytes > 0 {
		r.texCacheBytes -= ent.sizeBytes
		if r.texCacheBytes < 0 {
			r.texCacheBytes = 0
		}
		ent.sizeBytes = 0
	}
	if ent.bg != nil {
		_ = ent.bg.Close()
		ent.bg = nil
	}
	if ent.tex != nil {
		_ = ent.tex.Close()
		ent.tex = nil
	}
}

func (r *CanvasRenderer) resetTextures() {
	r.texGen.Add(1)
	for k, ent := range r.texCache {
		r.closeTextureEntry(ent)
		delete(r.texCache, k)
	}
	r.texCacheBytes = 0
}

func (r *CanvasRenderer) evictTexturesIfNeeded() {
	for r.texCacheBytes > canvasTexCacheMaxBytes || len(r.texCache) > canvasTexCacheMaxEntries {
		var victimKey string
		var victimEnt *gpuTextureEntry
		oldest := ^uint64(0)
		for k, ent := range r.texCache {
			if ent == nil || ent.loading || ent.lastUsed >= r.frameSeq {
				continue
			}
			if ent.lastUsed < oldest {
				oldest = ent.lastUsed
				victimKey = k
				victimEnt = ent
			}
		}
		if victimEnt == nil {
			break
		}
		r.closeTextureEntry(victimEnt)
		delete(r.texCache, victimKey)
	}
}

func (r *CanvasRenderer) Dispose() {
	if r == nil {
		return
	}
	r.disposed.Store(true)
	r.resetTextures()
	r.texCache = nil
	r.itemPathCache = nil
	r.worldStrokeBytes = nil
	r.nodeStrokeBytes = nil
	r.nodeStrokeRanges = nil
	r.overlayCapBytes = nil
	r.overlayFlatBytes = nil
	r.edgeVertBytes = nil
	r.dev = nil
}

func (r *CanvasRenderer) OnDeviceLost(_ gpu.DeviceLostEvent) {
	r.dev = nil
	r.gridPipe = nil
	r.cardPipe = nil
	r.capsulePipe = nil
	r.flatPipe = nil
	r.edgePipe = nil
	r.uniformRing = nil
	r.unitQuadVB = nil
	r.worldStrokeBuf = nil
	r.worldStrokeCap = 0
	r.nodeStrokeBuf = nil
	r.nodeStrokeCap = 0
	r.liveBakedBuf = nil
	r.liveBakedCap = 0
	r.liveTailBuf = nil
	r.liveTailCap = 0
	r.lastLiveStream = nil
	r.overlayCapBuf = nil
	r.overlayCapCap = 0
	r.overlayFlatBuf = nil
	r.overlayFlatCap = 0
	r.edgeVertBuf = nil
	r.edgeVertCap = 0
	r.edgeFlowingActive = false
	r.hasStrokeCache = false
	r.resetTextures()
	r.dirty = true
}

func (r *CanvasRenderer) OnReady(dev *gpu.Device) {
	r.dev = dev
	r.resetTextures()
	r.worldStrokeBuf = nil
	r.worldStrokeCap = 0
	r.nodeStrokeBuf = nil
	r.nodeStrokeCap = 0
	r.liveBakedBuf = nil
	r.liveBakedCap = 0
	r.liveTailBuf = nil
	r.liveTailCap = 0
	r.lastLiveStream = nil
	r.overlayCapBuf = nil
	r.overlayCapCap = 0
	r.overlayFlatBuf = nil
	r.overlayFlatCap = 0
	r.edgeVertBuf = nil
	r.edgeVertCap = 0
	r.edgeFlowingActive = false
	r.hasStrokeCache = false
	r.dirty = true

	gridMod, cardMod, capsuleMod, flatMod := canvasGPUShaderModules()
	edgeMod := canvasFluidEdgeShaderModule()
	fmtColor := dev.SurfaceFormat()

	quadVB, err := dev.CreateBuffer(r.cx, gpu.BufferDesc{
		Label:    "canvas-unit-quad",
		Usage:    gpu.UsageVertex,
		Data:     unitQuadCornersBytes,
		Retained: true,
	})
	if err != nil {
		return
	}
	r.unitQuadVB = quadVB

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
	r.capsuleBG, err = dev.CreateBindGroup(r.cx, dynUniformBGL, []gpu.BindGroupEntry{
		{Binding: 0, Buffer: ring.Buffer(), Size: 32},
	})
	if err != nil {
		return
	}
	r.flatBG, err = dev.CreateBindGroup(r.cx, dynUniformBGL, []gpu.BindGroupEntry{
		{Binding: 0, Buffer: ring.Buffer(), Size: 16},
	})
	if err != nil {
		return
	}
	r.edgeBG, err = dev.CreateBindGroup(r.cx, dynUniformBGL, []gpu.BindGroupEntry{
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
	})
	if err != nil {
		return
	}

	fallbackImg := image.NewRGBA(image.Rect(0, 0, 1, 1))
	fallbackImg.Pix[0], fallbackImg.Pix[1], fallbackImg.Pix[2], fallbackImg.Pix[3] = 255, 255, 255, 255
	r.fallbackTex, err = dev.CreateTexture(r.cx, gpu.TextureDesc{
		Label:  "canvas-fallback-1x1",
		Width:  1,
		Height: 1,
		Format: gpu.FormatRGBA8Unorm,
		Usage:  gpu.TextureSampled | gpu.TextureCopyDst,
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
			Blend:  gpu.BlendPremultipliedAlpha(),
		}},
	})
	if err != nil {
		return
	}

	r.capsulePipe, err = dev.CreatePipeline(r.cx, gpu.PipelineDesc{
		Label:    "canvas-capsule-pipe",
		Vertex:   gpu.ShaderStage{Module: capsuleMod, EntryPoint: "vs_main"},
		Fragment: gpu.ShaderStage{Module: capsuleMod, EntryPoint: "fs_main"},
		Layouts:  []*gpu.BindGroupLayout{dynUniformBGL},
		VertexBuffers: []gpu.VertexBufferLayout{
			{
				Stride:   2 * 4,
				StepMode: gpu.StepVertex,
				Attributes: []gpu.VertexAttribute{
					{Location: 0, Offset: 0, Format: gpu.VertexFloat32x2},
				},
			},
			{
				Stride:   gpuCapsuleInstanceStride,
				StepMode: gpu.StepInstance,
				Attributes: []gpu.VertexAttribute{
					{Location: 1, Offset: 0, Format: gpu.VertexFloat32x2},
					{Location: 2, Offset: 8, Format: gpu.VertexFloat32x2},
					{Location: 3, Offset: 16, Format: gpu.VertexFloat32x2},
					{Location: 4, Offset: 24, Format: gpu.VertexUnorm8x4},
				},
			},
		},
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

	r.flatPipe, err = dev.CreatePipeline(r.cx, gpu.PipelineDesc{
		Label:    "canvas-flat-pipe",
		Vertex:   gpu.ShaderStage{Module: flatMod, EntryPoint: "vs_main"},
		Fragment: gpu.ShaderStage{Module: flatMod, EntryPoint: "fs_main"},
		Layouts:  []*gpu.BindGroupLayout{dynUniformBGL},
		VertexBuffers: []gpu.VertexBufferLayout{
			{
				Stride:   gpuFlatVertexStride,
				StepMode: gpu.StepVertex,
				Attributes: []gpu.VertexAttribute{
					{Location: 0, Offset: 0, Format: gpu.VertexFloat32x2},
					{Location: 1, Offset: 8, Format: gpu.VertexFloat32x4},
				},
			},
		},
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
	r.edgePipe, err = dev.CreatePipeline(r.cx, gpu.PipelineDesc{
		Label:    "canvas-edge-pipe",
		Vertex:   gpu.ShaderStage{Module: edgeMod, EntryPoint: "vs_main"},
		Fragment: gpu.ShaderStage{Module: edgeMod, EntryPoint: "fs_main"},
		Layouts:  []*gpu.BindGroupLayout{dynUniformBGL},
		VertexBuffers: []gpu.VertexBufferLayout{
			{
				Stride:   gpuCanvasEdgeVertStride,
				StepMode: gpu.StepVertex,
				Attributes: []gpu.VertexAttribute{
					{Location: 0, Offset: 0, Format: gpu.VertexFloat32x4},
					{Location: 1, Offset: 16, Format: gpu.VertexFloat32x4},
					{Location: 2, Offset: 32, Format: gpu.VertexFloat32x4},
					{Location: 3, Offset: 48, Format: gpu.VertexFloat32x4},
				},
			},
		},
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
	xdraw.BiLinear.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	return dst, aspect, true
}

type canvasImagePaths struct {
	primary  string
	fallback string
}

func (r *CanvasRenderer) resolveItemImagePaths(itemID string) canvasImagePaths {
	if itemID == "" || r.ws == nil {
		return canvasImagePaths{}
	}
	if p, ok := r.itemPathCache[itemID]; ok {
		return p
	}
	if it, ok := r.ws.CanvasItemByID(itemID); ok {
		thumbPath := r.ws.ItemImagePathCached(it)
		origPath := it.FilePath
		if origPath == "" && it.ItemPath != "" && it.Filename != "" {
			origPath = filepath.Join(it.ItemPath, it.Filename)
		}
		var resolved canvasImagePaths
		if MediaKind(it) == "image" && origPath != "" {
			resolved.primary = origPath
			if thumbPath != "" && thumbPath != origPath {
				resolved.fallback = thumbPath
			}
		} else {
			resolved.primary = thumbPath
		}
		if resolved.primary != "" {
			r.itemPathCache[itemID] = resolved
		}
		return resolved
	}
	return canvasImagePaths{}
}

func (r *CanvasRenderer) textureForPaths(paths canvasImagePaths, wantFull bool) (*gpu.BindGroup, float32, bool) {
	if r.disposed.Load() || r.texCache == nil || paths.primary == "" || r.dev == nil || r.cardTexBGL == nil || r.sampler == nil {
		return r.fallbackBG, 1, false
	}
	if ent, ok := r.texCache[paths.primary]; ok && ent.bg != nil {
		ent.lastUsed = r.frameSeq
		return ent.bg, ent.aspect, true
	}
	targetPath := paths.primary
	maxSide := canvasTexFullMaxSide
	fallbackPath := paths.fallback
	isFull := true
	if !wantFull && paths.fallback != "" {
		targetPath = paths.fallback
		maxSide = canvasTexThumbMaxSide
		fallbackPath = paths.primary
		isFull = false
	}
	if ent, ok := r.texCache[targetPath]; ok {
		ent.lastUsed = r.frameSeq
		if ent.bg != nil {
			return ent.bg, ent.aspect, true
		}
		if isFull && paths.fallback != "" {
			if fb, fbOK := r.texCache[paths.fallback]; fbOK && fb.bg != nil {
				fb.lastUsed = r.frameSeq
				return fb.bg, fb.aspect, true
			}
		}
		return r.fallbackBG, 1, false
	}
	ent := &gpuTextureEntry{loading: true, lastUsed: r.frameSeq}
	r.texCache[targetPath] = ent
	dev := r.dev
	gen := r.texGen.Load()
	syncMode := r.ws != nil && r.ws.syncLoad
	run := func() {
		if !syncMode {
			canvasTexDecodeSem <- struct{}{}
			defer func() { <-canvasTexDecodeSem }()
		}
		if r.disposed.Load() || r.texGen.Load() != gen || ent.evicted.Load() || r.cx.Disposed() {
			return
		}
		rgba, aspect, ok := decodeFileToRGBA(targetPath, maxSide)
		if !ok && fallbackPath != "" && fallbackPath != targetPath {
			fbMax := canvasTexThumbMaxSide
			if fallbackPath == paths.primary {
				fbMax = canvasTexFullMaxSide
			}
			rgba, aspect, ok = decodeFileToRGBA(fallbackPath, fbMax)
		}
		if r.disposed.Load() || r.texGen.Load() != gen || ent.evicted.Load() || r.cx.Disposed() {
			return
		}
		var mips []*image.RGBA
		if ok && rgba != nil {
			mips = gpu.GenerateMipChainRGBA(rgba, 0)
		}
		upload := func() {
			if r.disposed.Load() || r.cx.Disposed() || r.dev != dev || r.texGen.Load() != gen || ent.evicted.Load() || r.texCache == nil {
				return
			}
			ent.loading = false
			if !ok || rgba == nil || len(mips) == 0 {
				ent.failed = true
				return
			}
			tex, err := dev.CreateTexture(r.cx, gpu.TextureDesc{
				Label:     "canvas-node-tex",
				Width:     uint32(rgba.Bounds().Dx()),
				Height:    uint32(rgba.Bounds().Dy()),
				MipLevels: uint32(len(mips)),
				Format:    gpu.FormatRGBA8Unorm,
				Usage:     gpu.TextureSampled | gpu.TextureCopyDst,
			})
			if err != nil {
				ent.failed = true
				return
			}
			var sizeBytes int64
			for lvl, m := range mips {
				dev.WriteTextureRGBA(tex, uint32(lvl), 0, m)
				b := m.Bounds()
				sizeBytes += int64(b.Dx()) * int64(b.Dy()) * 4
			}
			bg, err := dev.CreateBindGroup(r.cx, r.cardTexBGL, []gpu.BindGroupEntry{
				{Binding: 0, Texture: tex},
				{Binding: 1, Sampler: r.sampler},
			})
			if err != nil {
				_ = tex.Close()
				ent.failed = true
				return
			}
			ent.tex = tex
			ent.bg = bg
			ent.aspect = aspect
			ent.sizeBytes = sizeBytes
			ent.lastUsed = r.frameSeq
			r.texCacheBytes += sizeBytes
			if isFull && paths.fallback != "" && paths.fallback != targetPath {
				if fb, fbOK := r.texCache[paths.fallback]; fbOK && !fb.loading {
					r.closeTextureEntry(fb)
					delete(r.texCache, paths.fallback)
				}
			}
			r.dirty = true
		}
		if r.ws != nil && !r.ws.syncLoad {
			r.ws.postUI(upload)
		} else {
			upload()
		}
	}
	if syncMode {
		run()
	} else {
		go run()
	}
	if ent.bg != nil {
		return ent.bg, ent.aspect, true
	}
	if isFull && paths.fallback != "" {
		if fb, fbOK := r.texCache[paths.fallback]; fbOK && fb.bg != nil {
			fb.lastUsed = r.frameSeq
			return fb.bg, fb.aspect, true
		}
	}
	return r.fallbackBG, 1, false
}

func (r *CanvasRenderer) ensureBuffer(buf **gpu.Buffer, capPtr *uint64, needed uint64, minCap uint64, label string) (ok bool, reallocated bool) {
	if needed == 0 || r.dev == nil {
		return false, false
	}
	if *buf != nil && *capPtr >= needed {
		return true, false
	}
	capBytes := max(minCap, needed*2)
	b, err := r.dev.CreateBuffer(r.cx, gpu.BufferDesc{
		Label: label,
		Size:  capBytes,
		Usage: gpu.UsageVertex | gpu.UsageCopyDst,
	})
	if err != nil {
		return false, false
	}
	*buf = b
	*capPtr = capBytes
	return true, true
}

func (r *CanvasRenderer) syncCommittedStrokes() {
	rev, appendOnly := r.src.StrokesState()
	if r.hasStrokeCache && rev == r.cachedStrokesRev {
		return
	}
	entries := r.src.StrokeEntries()

	if r.hasStrokeCache && appendOnly && r.worldStrokeSource < len(entries) && r.src.RenderMode() == CanvasRenderModeInfinite {
		canAppend := true
		var deltaBytes []byte
		for i := r.worldStrokeSource; i < len(entries); i++ {
			if entries[i].stroke.TargetItemID != "" {
				canAppend = false
				break
			}
			deltaBytes = append(deltaBytes, entries[i].capsuleBytes...)
		}
		if canAppend {
			r.cachedStrokesRev = rev
			r.worldStrokeSource = len(entries)
			if len(deltaBytes) == 0 {
				return
			}
			prevLen := uint64(len(r.worldStrokeBytes))
			r.worldStrokeBytes = append(r.worldStrokeBytes, deltaBytes...)
			r.worldStrokeCount = uint32(len(r.worldStrokeBytes) / gpuCapsuleInstanceStride)
			ok, reallocated := r.ensureBuffer(&r.worldStrokeBuf, &r.worldStrokeCap, uint64(len(r.worldStrokeBytes)), 256*1024, "canvas-world-strokes")
			if ok {
				if reallocated {
					r.dev.WriteBuffer(r.worldStrokeBuf, 0, r.worldStrokeBytes)
				} else {
					r.dev.WriteBuffer(r.worldStrokeBuf, prevLen, deltaBytes)
				}
			}
			return
		}
	}

	r.hasStrokeCache = true
	r.cachedStrokesRev = rev
	r.worldStrokeBytes = r.worldStrokeBytes[:0]
	r.worldStrokeCount = 0
	r.worldStrokeSource = len(entries)
	r.nodeStrokeBytes = r.nodeStrokeBytes[:0]
	clear(r.nodeStrokeRanges)

	if len(entries) == 0 {
		return
	}

	byNode := make(map[string][]int)
	for i := range entries {
		if len(entries[i].capsuleBytes) == 0 {
			continue
		}
		if entries[i].stroke.TargetItemID == "" {
			r.worldStrokeBytes = append(r.worldStrokeBytes, entries[i].capsuleBytes...)
		} else {
			byNode[entries[i].stroke.TargetItemID] = append(byNode[entries[i].stroke.TargetItemID], i)
		}
	}
	r.worldStrokeCount = uint32(len(r.worldStrokeBytes) / gpuCapsuleInstanceStride)
	if len(r.worldStrokeBytes) > 0 {
		if ok, _ := r.ensureBuffer(&r.worldStrokeBuf, &r.worldStrokeCap, uint64(len(r.worldStrokeBytes)), 256*1024, "canvas-world-strokes"); ok {
			r.dev.WriteBuffer(r.worldStrokeBuf, 0, r.worldStrokeBytes)
		}
	}

	for nodeID, idxs := range byNode {
		start := uint32(len(r.nodeStrokeBytes) / gpuCapsuleInstanceStride)
		for _, idx := range idxs {
			r.nodeStrokeBytes = append(r.nodeStrokeBytes, entries[idx].capsuleBytes...)
		}
		end := uint32(len(r.nodeStrokeBytes) / gpuCapsuleInstanceStride)
		if end > start {
			r.nodeStrokeRanges[nodeID] = gpuInstanceRange{first: start, count: end - start}
		}
	}
	if len(r.nodeStrokeBytes) > 0 {
		if ok, _ := r.ensureBuffer(&r.nodeStrokeBuf, &r.nodeStrokeCap, uint64(len(r.nodeStrokeBytes)), 256*1024, "canvas-node-strokes"); ok {
			r.dev.WriteBuffer(r.nodeStrokeBuf, 0, r.nodeStrokeBytes)
		}
	}
}

func (r *CanvasRenderer) syncLiveStream(live *liveStrokeStream) (bakedCount, tailCount uint32) {
	if live == nil {
		r.lastLiveStream = nil
		return 0, 0
	}
	if live != r.lastLiveStream {
		r.lastLiveStream = live
		live.uploadedBaked = 0
		live.tailDirty = true
	}
	if len(live.bakedBytes) > 0 {
		ok, reallocated := r.ensureBuffer(&r.liveBakedBuf, &r.liveBakedCap, uint64(len(live.bakedBytes)), 64*1024, "canvas-live-baked")
		if ok {
			if reallocated || live.uploadedBaked == 0 {
				r.dev.WriteBuffer(r.liveBakedBuf, 0, live.bakedBytes)
			} else if len(live.bakedBytes) > live.uploadedBaked {
				r.dev.WriteBuffer(r.liveBakedBuf, uint64(live.uploadedBaked), live.bakedBytes[live.uploadedBaked:])
			}
			live.uploadedBaked = len(live.bakedBytes)
			bakedCount = live.BakedInstanceCount()
		}
	}
	if len(live.tailBytes) > 0 {
		ok, reallocated := r.ensureBuffer(&r.liveTailBuf, &r.liveTailCap, uint64(len(live.tailBytes)), 4*1024, "canvas-live-tail")
		if ok {
			if reallocated || live.tailDirty {
				r.dev.WriteBuffer(r.liveTailBuf, 0, live.tailBytes)
				live.tailDirty = false
			}
			tailCount = live.TailInstanceCount()
		}
	}
	return bakedCount, tailCount
}

func (r *CanvasRenderer) OnFrame(frame *gpu.Frame) {
	if r.dev == nil || r.gridPipe == nil || r.cardPipe == nil || r.capsulePipe == nil || r.flatPipe == nil || r.edgePipe == nil || r.uniformRing == nil || r.unitQuadVB == nil {
		return
	}
	gen := r.src.RenderGen()
	var motionMode func() appui.MotionMode
	if r.ws != nil {
		motionMode = r.ws.MotionMode
	}
	motionAllowed := !appui.ResolveReducedMotion(r.cx, motionMode, nil)
	animEdges := r.src.RenderMode() == CanvasRenderModeInfinite && r.edgeFlowingActive && motionAllowed
	if !r.dirty && gen == r.lastGen && !animEdges {
		return
	}
	if animEdges {
		stepDt := frame.Delta().Seconds()
		if stepDt <= 0 || stepDt > 0.05 {
			stepDt = 1.0 / 60.0
		}
		r.edgeFlowTime += stepDt
		if r.edgeFlowTime > 10000 {
			r.edgeFlowTime -= 10000
		}
	}
	r.dirty = false
	r.lastGen = gen

	if r.src.RenderMode() == CanvasRenderModeFocusedDraw {
		r.renderFocusedDrawFrame(frame)
		return
	}
	r.renderInfiniteCanvasFrame(frame)
}

func (r *CanvasRenderer) renderInfiniteCanvasFrame(frame *gpu.Frame) {
	r.frameSeq++
	vw64, vh64 := r.src.ViewportSize()
	vw := float32(max(1.0, vw64))
	vh := float32(max(1.0, vh64))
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

	cam := r.src.Camera()
	zoom := clampZoom(cam.Zoom)
	nodes := r.src.Nodes()
	selIDs, selEdgeID := r.src.SelectionState()
	curTool, hoverNodeID, hoverPort, hoverHandle, marquee, liveLink, pendingLink := r.src.OverlayInteractionState()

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

	r.syncCommittedStrokes()

	screenCapU, screenCapOff, err := r.uniformRing.Alloc(32)
	if err != nil {
		return
	}
	packFloats(screenCapU.Data, vw, vh, 0, 0, 1, 1, 1, 0)

	flatU, flatOff, err := r.uniformRing.Alloc(16)
	if err != nil {
		return
	}
	packFloats(flatU.Data, vw, vh, 0, 0)

	var worldCapOff uint32
	hasWorldUniform := false
	live := r.src.LiveStream()
	needWorldUniform := r.worldStrokeCount > 0 || (live != nil && live.stroke.TargetItemID == "")
	if needWorldUniform {
		if u, off, uErr := r.uniformRing.Alloc(32); uErr == nil {
			packFloats(u.Data, vw, vh, float32(-cam.X*zoom), float32(-cam.Y*zoom), float32(zoom), float32(zoom), float32(zoom), 0)
			worldCapOff = off
			hasWorldUniform = true
		}
	}

	liveBakedCount, liveTailCount := r.syncLiveStream(live)
	var liveNodeCapOff uint32
	var liveNodeScissor [4]int32
	hasLiveNodeDraw := false
	if live != nil && live.stroke.TargetItemID != "" && (liveBakedCount > 0 || liveTailCount > 0) {
		if nd, ok := r.src.NodeByID(live.stroke.TargetItemID); ok {
			nx := (nd.X - cam.X) * zoom
			ny := (nd.Y - cam.Y) * zoom
			nw := nd.W * zoom
			nh := nd.H * zoom
			if nx+nw >= 0 && ny+nh >= 0 && nx <= float64(vw) && ny <= float64(vh) {
				scX := max(int32(0), int32(math.Floor(max(0, nx)*scaleX)))
				scY := max(int32(0), int32(math.Floor(max(0, ny)*scaleY)))
				scR := min(int32(surfW), int32(math.Ceil(min(float64(vw), nx+nw)*scaleX)))
				scB := min(int32(surfH), int32(math.Ceil(min(float64(vh), ny+nh)*scaleY)))
				if scR > scX && scB > scY {
					if u, off, uErr := r.uniformRing.Alloc(32); uErr == nil {
						offScale := max(0.4, min(nd.W, nd.H)/320.0) * zoom
						packFloats(u.Data, vw, vh, float32(nx), float32(ny), float32(nw), float32(nh), float32(offScale), 0)
						liveNodeCapOff = off
						liveNodeScissor = [4]int32{scX, scY, scR - scX, scB - scY}
						hasLiveNodeDraw = true
					}
				}
			}
		}
	}

	type nodeStrokeDraw struct {
		rng    gpuInstanceRange
		dynOff uint32
		sx, sy int32
		sw, sh int32
	}
	var nodeStrokeDraws []nodeStrokeDraw
	if r.nodeStrokeBuf != nil && len(r.nodeStrokeRanges) > 0 {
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

	r.overlayCapBytes = r.overlayCapBytes[:0]
	r.overlayFlatBytes = r.overlayFlatBytes[:0]
	r.edgeVertBytes = r.edgeVertBytes[:0]

	accR, accG, accB, accA := colorToRGBAf(r.colors.Accent())
	dark := r.cx.Dark()
	selSet := make(map[string]bool, len(selIDs))
	for _, id := range selIDs {
		selSet[id] = true
	}

	hasFlowingEdge := false
	allEdges := r.src.Edges()
	selectedEdgeIdx := -1
	emitEdge := func(e core.CanvasEdge, isSel bool) {
		fromN, ok0 := r.src.NodeByID(e.FromNodeID)
		toN, ok1 := r.src.NodeByID(e.ToNodeID)
		if !ok0 || !ok1 {
			return
		}
		x0 := (fromN.X + fromN.W - cam.X) * zoom
		y0 := (fromN.Y + fromN.H*0.5 - cam.Y) * zoom
		x1 := (toN.X - cam.X) * zoom
		y1 := (toN.Y + toN.H*0.5 - cam.Y) * zoom
		phase := canvasEdgePhaseSeed(e.ID)
		if isSel {
			hasFlowingEdge = true
			r.edgeVertBytes = appendFluidCanvasEdge(
				r.edgeVertBytes, x0, y0, x1, y1,
				1.30, canvasEdgeFlowSelected, phase,
				accR, accG, accB, accR, accG, accB,
				true,
			)
			return
		}
		if shouldCanvasEdgeFlow(e.FromNodeID, e.ToNodeID, selSet) {
			hasFlowingEdge = true
			r.edgeVertBytes = appendFluidCanvasEdge(
				r.edgeVertBytes, x0, y0, x1, y1,
				1.03, canvasEdgeFlowItems, phase,
				accR, accG, accB, accR, accG, accB,
				false,
			)
			return
		}
		r.edgeVertBytes = appendFluidCanvasEdge(
			r.edgeVertBytes, x0, y0, x1, y1,
			0.87, canvasEdgeFlowDefault, phase,
			accR, accG, accB, accR, accG, accB,
			false,
		)
	}
	for i, e := range allEdges {
		if e.ID == selEdgeID && selEdgeID != "" {
			selectedEdgeIdx = i
			continue
		}
		emitEdge(e, false)
	}
	if selectedEdgeIdx >= 0 {
		emitEdge(allEdges[selectedEdgeIdx], true)
	}

	if liveLink != nil {
		if fromN, ok := r.src.NodeByID(liveLink.FromNodeID); ok {
			sx0 := (fromN.X + fromN.W - cam.X) * zoom
			sy0 := (fromN.Y + fromN.H*0.5 - cam.Y) * zoom
			sx1 := float64(liveLink.CurX)
			sy1 := float64(liveLink.CurY)
			if liveLink.FromSide == portSideLeft {
				sx1 = (fromN.X - cam.X) * zoom
				sy1 = (fromN.Y + fromN.H*0.5 - cam.Y) * zoom
				sx0 = float64(liveLink.CurX)
				sy0 = float64(liveLink.CurY)
			}
			if liveLink.SnapNodeID != "" {
				if snapN, okS := r.src.NodeByID(liveLink.SnapNodeID); okS {
					if liveLink.FromSide == portSideLeft {
						sx0 = (snapN.X + snapN.W - cam.X) * zoom
						sy0 = (snapN.Y + snapN.H*0.5 - cam.Y) * zoom
					} else {
						sx1 = (snapN.X - cam.X) * zoom
						sy1 = (snapN.Y + snapN.H*0.5 - cam.Y) * zoom
					}
				}
			}
			hasFlowingEdge = true
			r.edgeVertBytes = appendFluidCanvasEdge(
				r.edgeVertBytes, sx0, sy0, sx1, sy1,
				1.10, canvasEdgeFlowSelected, 0,
				accR, accG, accB, accR, accG, accB,
				false,
			)
		}
	} else if pendingLink != nil {
		if fromN, ok := r.src.NodeByID(pendingLink.FromNodeID); ok {
			tx := (pendingLink.WorldX - cam.X) * zoom
			ty := (pendingLink.WorldY - cam.Y) * zoom
			sx0 := (fromN.X + fromN.W - cam.X) * zoom
			sy0 := (fromN.Y + fromN.H*0.5 - cam.Y) * zoom
			sx1, sy1 := tx, ty
			if pendingLink.FromSide == portSideLeft {
				sx1 = (fromN.X - cam.X) * zoom
				sy1 = (fromN.Y + fromN.H*0.5 - cam.Y) * zoom
				sx0, sy0 = tx, ty
			}
			hasFlowingEdge = true
			r.edgeVertBytes = appendFluidCanvasEdge(
				r.edgeVertBytes, sx0, sy0, sx1, sy1,
				1.10, canvasEdgeFlowSelected, 0,
				accR, accG, accB, accR, accG, accB,
				false,
			)
			r.edgeVertBytes = appendCanvasEdgeDot(r.edgeVertBytes, tx, ty, 3.4, canvasEdgeFlowSelected, 0.2, accR, accG, accB, accR, accG, accB)
		}
	}

	if brushFromID, brushToID := r.src.BrushLinkTarget(); brushFromID != "" && brushToID != "" {
		fromN, ok0 := r.src.NodeByID(brushFromID)
		toN, ok1 := r.src.NodeByID(brushToID)
		if ok0 && ok1 {
			fx := (fromN.X + fromN.W - cam.X) * zoom
			fy := (fromN.Y + fromN.H*0.5 - cam.Y) * zoom
			tx := (toN.X - cam.X) * zoom
			ty := (toN.Y + toN.H*0.5 - cam.Y) * zoom
			hasFlowingEdge = true
			r.edgeVertBytes = appendFluidCanvasEdge(
				r.edgeVertBytes, fx, fy, tx, ty,
				1.20, canvasEdgeFlowSelected, 0,
				accR, accG, accB, accR, accG, accB,
				true,
			)
			accRGBA := packColorRGBA8f(accR, accG, accB, 1.0)
			tnx := float32((toN.X - cam.X) * zoom)
			tny := float32((toN.Y - cam.Y) * zoom)
			tnw := float32(max(12.0, toN.W*zoom))
			tnh := float32(max(12.0, toN.H*zoom))
			appendCapsuleRectOutline(&r.overlayCapBytes, tnx, tny, tnw, tnh, 2.2, accRGBA)
		}
	}
	if hasFlowingEdge && !r.edgeFlowingActive {
		r.dirty = true
	}
	r.edgeFlowingActive = hasFlowingEdge

	edgeVertCount := uint32(len(r.edgeVertBytes) / gpuCanvasEdgeVertStride)
	hasEdgeVerts := edgeVertCount > 0
	var edgeOff uint32
	if hasEdgeVerts {
		edgeU, off, allocErr := r.uniformRing.Alloc(32)
		if allocErr != nil {
			hasEdgeVerts = false
		} else {
			edgeOff = off
			dpr := float32(max(1.0, scaleX))
			darkFlag := float32(0)
			if dark {
				darkFlag = 1
			}
			packFloats(edgeU.Data, vw, vh, dpr, float32(r.edgeFlowTime), accR, accG, accB, darkFlag)
			if ok, _ := r.ensureBuffer(&r.edgeVertBuf, &r.edgeVertCap, uint64(len(r.edgeVertBytes)), 64*1024, "canvas-fluid-edges"); ok {
				r.dev.WriteBuffer(r.edgeVertBuf, 0, r.edgeVertBytes)
			} else {
				hasEdgeVerts = false
			}
		}
	}

	snapLinkID := ""
	if liveLink != nil {
		snapLinkID = liveLink.SnapNodeID
	}
	surfPR, surfPG, surfPB, _ := colorToRGBAf(r.colors.Surface())
	mutedPR, mutedPG, mutedPB, _ := colorToRGBAf(r.colors.Muted())
	bdrPR, bdrPG, bdrPB, bdrPA := colorToRGBAf(r.colors.Border())
	if curTool == canvasToolSelect {
		for _, nd := range nodes {
			if nd.Status == core.CanvasNodeStatusGenerating {
				continue
			}
			showPorts := nd.ID == hoverNodeID || nd.ID == snapLinkID || slices.Contains(selIDs, nd.ID) || liveLink != nil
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
					appendCapsuleDisc(&r.overlayCapBytes, px, py, rad+1.2, packColorRGBA8f(accR, accG, accB, 0.95))
					appendCapsuleDisc(&r.overlayCapBytes, px, py, rad, packColorRGBA8f(accR, accG, accB, 1.0))
					arm := rad * 0.48
					thick := float32(1.6)
					appendFlatRect(&r.overlayFlatBytes, px-arm, py-thick*0.5, arm*2, thick, 1, 1, 1, 1)
					appendFlatRect(&r.overlayFlatBytes, px-thick*0.5, py-arm, thick, arm*2, 1, 1, 1, 1)
					return
				}
				appendCapsuleDisc(&r.overlayCapBytes, px, py, rad+1.0, packColorRGBA8f(bdrPR, bdrPG, bdrPB, max(0.85, bdrPA)))
				appendCapsuleDisc(&r.overlayCapBytes, px, py, rad, packColorRGBA8f(surfPR, surfPG, surfPB, 0.98))
				arm := rad * 0.48
				thick := float32(1.5)
				appendFlatRect(&r.overlayFlatBytes, px-arm, py-thick*0.5, arm*2, thick, mutedPR, mutedPG, mutedPB, 0.95)
				appendFlatRect(&r.overlayFlatBytes, px-thick*0.5, py-arm, thick, arm*2, mutedPR, mutedPG, mutedPB, 0.95)
			}
			drawPort(lx, ly, (hoverPort.NodeID == nd.ID && hoverPort.Side == portSideLeft) || (snapLinkID == nd.ID && liveLink != nil && liveLink.FromSide == portSideRight))
			drawPort(rx, ry, (hoverPort.NodeID == nd.ID && hoverPort.Side == portSideRight) || (snapLinkID == nd.ID && liveLink != nil && liveLink.FromSide == portSideLeft))
		}
	}

	if curTool == canvasToolSelect && len(selIDs) == 1 {
		if nd, ok := r.src.NodeByID(selIDs[0]); ok && nd.Status != core.CanvasNodeStatusGenerating && canvasNodeResizable(nd) {
			x0 := float32((nd.X - cam.X) * zoom)
			y0 := float32((nd.Y - cam.Y) * zoom)
			x1 := float32((nd.X + nd.W - cam.X) * zoom)
			y1 := float32((nd.Y + nd.H - cam.Y) * zoom)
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
			accRGBA := packColorRGBA8f(accR, accG, accB, 1.0)
			whiteRGBA := [4]byte{255, 255, 255, 255}
			for _, h := range corners {
				rad := float32(4.5)
				if hoverHandle == h.h {
					rad = 6.0
				}
				appendCapsuleDisc(&r.overlayCapBytes, h.x, h.y, rad+1.8, accRGBA)
				appendCapsuleDisc(&r.overlayCapBytes, h.x, h.y, rad-0.2, whiteRGBA)
			}
		}
	}

	if marquee != nil {
		x := float32(min(marquee.X0, marquee.X1))
		y := float32(min(marquee.Y0, marquee.Y1))
		w := float32(math.Abs(marquee.X1 - marquee.X0))
		h := float32(math.Abs(marquee.Y1 - marquee.Y0))
		if w > 0.5 && h > 0.5 {
			appendFlatRect(&r.overlayFlatBytes, x, y, w, h, accR, accG, accB, 0.11)
			appendCapsuleRectOutline(&r.overlayCapBytes, x, y, w, h, 1.25, packColorRGBA8f(accR, accG, accB, 0.85))
		}
	}

	hasCursor, cp, brushColor, brushWidth, tool := r.src.BrushCursorState()
	stylusSnap := currentStylusSnapshot()
	showPenCursor := tool == canvasToolBrush || tool == canvasToolEraser || (tool == canvasToolSelect && stylusSnap.HasTablet)
	if showPenCursor && hasCursor {
		isEraserCursor := tool == canvasToolEraser || (stylusSnap.HasTablet && stylusSnap.IsEraser)
		var rad float32
		if isEraserCursor {
			rad = float32(max(12.0, brushWidth*0.75))
		} else {
			rad = float32(brushWidth * zoom * 0.5)
		}
		if rad < 3 {
			rad = 3
		}
		cxPt := float32(cp.X)
		cyPt := float32(cp.Y)
		appendCapsuleRing(&r.overlayCapBytes, cxPt, cyPt, rad, 2.2, packColorRGBA8f(1, 1, 1, 0.85))
		if isEraserCursor {
			dr, dg, db, _ := colorToRGBAf(r.colors.Danger())
			appendCapsuleRing(&r.overlayCapBytes, cxPt, cyPt, rad, 1.2, packColorRGBA8f(dr, dg, db, 0.9))
		} else {
			br, bg, bb, _ := colorToRGBAf(parseCanvasColor(brushColor, 1))
			appendCapsuleRing(&r.overlayCapBytes, cxPt, cyPt, rad, 1.2, packColorRGBA8f(br, bg, bb, 0.95))
		}
	}

	overlayCapCount := uint32(len(r.overlayCapBytes) / gpuCapsuleInstanceStride)
	hasOverlayCap := overlayCapCount > 0
	if hasOverlayCap {
		if ok, _ := r.ensureBuffer(&r.overlayCapBuf, &r.overlayCapCap, uint64(len(r.overlayCapBytes)), 32*1024, "canvas-overlay-cap"); ok {
			r.dev.WriteBuffer(r.overlayCapBuf, 0, r.overlayCapBytes)
		} else {
			hasOverlayCap = false
		}
	}
	overlayFlatCount := uint32(len(r.overlayFlatBytes) / gpuFlatVertexStride)
	hasOverlayFlat := overlayFlatCount > 0
	if hasOverlayFlat {
		if ok, _ := r.ensureBuffer(&r.overlayFlatBuf, &r.overlayFlatCap, uint64(len(r.overlayFlatBytes)), 16*1024, "canvas-overlay-flat"); ok {
			r.dev.WriteBuffer(r.overlayFlatBuf, 0, r.overlayFlatBytes)
		} else {
			hasOverlayFlat = false
		}
	}

	type cardDraw struct {
		dynOff uint32
		texBG  *gpu.BindGroup
	}
	var cards []cardDraw
	borderDefR, borderDefG, borderDefB, borderDefA := colorToRGBAf(r.colors.Border())
	insetR, insetG, insetB, insetA := colorToRGBAf(r.colors.Inset())

	if groups := r.src.Groups(); len(groups) > 0 {
		type grpBounds struct {
			minX, minY, maxX, maxY float64
			count                  int
			allSel                 bool
		}
		gMap := make(map[string]*grpBounds, len(groups))
		for _, g := range groups {
			gMap[g.ID] = &grpBounds{
				minX:   math.MaxFloat64,
				minY:   math.MaxFloat64,
				maxX:   -math.MaxFloat64,
				maxY:   -math.MaxFloat64,
				allSel: true,
			}
		}
		for _, n := range nodes {
			if n.GroupID == "" {
				continue
			}
			gb, ok := gMap[n.GroupID]
			if !ok {
				continue
			}
			gb.count++
			if n.X < gb.minX {
				gb.minX = n.X
			}
			if n.Y < gb.minY {
				gb.minY = n.Y
			}
			if n.X+n.W > gb.maxX {
				gb.maxX = n.X + n.W
			}
			if n.Y+n.H > gb.maxY {
				gb.maxY = n.Y + n.H
			}
			if !slices.Contains(selIDs, n.ID) {
				gb.allSel = false
			}
		}
		pad := 18.0
		gFillR, gFillG, gFillB, gFillA := float32(1), float32(1), float32(1), float32(0.035)
		if !r.cx.Dark() {
			gFillR, gFillG, gFillB, gFillA = 0, 0, 0, 0.035
		}
		for _, g := range groups {
			gb := gMap[g.ID]
			if gb == nil || gb.count == 0 {
				continue
			}
			sx := float32((gb.minX - pad - cam.X) * zoom)
			sy := float32((gb.minY - pad - cam.Y) * zoom)
			sw := float32((gb.maxX - gb.minX + pad*2) * zoom)
			sh := float32((gb.maxY - gb.minY + pad*2) * zoom)
			if sx+sw+16 < 0 || sy+sh+16 < 0 || sx-16 > vw || sy-16 > vh {
				continue
			}
			uSlice, dynOff, allocErr := r.uniformRing.Alloc(80)
			if allocErr != nil {
				break
			}
			br, bg, bb, ba := borderDefR, borderDefG, borderDefB, max(float32(0.45), borderDefA)
			bw := float32(1.25)
			if gb.allSel && len(selIDs) > 0 {
				br, bg, bb, ba = accR, accG, accB, 0.8
				bw = 1.6
			}
			packFloats(uSlice.Data,
				vw, vh, 0, 0,
				sx, sy, sw, sh,
				14.0, bw, 1.0, 0.0,
				br, bg, bb, ba,
				gFillR, gFillG, gFillB, gFillA,
			)
			cards = append(cards, cardDraw{dynOff: dynOff, texBG: r.fallbackBG})
		}
	}

	for _, n := range nodes {
		if n.Kind == core.CanvasNodeKindText || n.Kind == core.CanvasNodeKindSubject || n.Status == core.CanvasNodeStatusGenerating || n.Status == core.CanvasNodeStatusError {
			continue
		}
		sx := float32((n.X - cam.X) * zoom)
		sy := float32((n.Y - cam.Y) * zoom)
		sw := float32(max(12.0, n.W*zoom))
		sh := float32(max(12.0, n.H*zoom))
		if sx+sw+16 < 0 || sy+sh+16 < 0 || sx-16 > vw || sy-16 > vh {
			continue
		}
		var imgPaths canvasImagePaths
		if n.Kind != core.CanvasNodeKindBoard && n.ItemID != "" {
			imgPaths = r.resolveItemImagePaths(n.ItemID)
		}
		wantFull := float64(max(sw, sh))*max(1.0, scaleX) > canvasTexThumbScreenThreshold || imgPaths.fallback == ""
		texBG, aspect, hasTex := r.textureForPaths(imgPaths, wantFull)
		uSlice, dynOff, allocErr := r.uniformRing.Alloc(80)
		if allocErr != nil {
			break
		}
		isSel := slices.Contains(selIDs, n.ID)
		bw := float32(0.0)
		br, bg, bb, ba := borderDefR, borderDefG, borderDefB, borderDefA
		if isSel {
			bw = 2.0
			br, bg, bb, ba = accR, accG, accB, accA
		} else if n.Kind == core.CanvasNodeKindBoard {
			bw = 1.0
		}
		hasTexF := float32(0.0)
		fr, fg, fb, fa := insetR, insetG, insetB, insetA
		if n.Kind == core.CanvasNodeKindBoard {
			fr, fg, fb, fa = 1.0, 1.0, 1.0, 1.0
			texBG = r.fallbackBG
			hasTexF = 0.0
		} else if hasTex {
			hasTexF = 1.0
			fr, fg, fb, fa = 0, 0, 0, 0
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
	capsulePipeBound := false

	bindCapsulePipe := func() {
		if !capsulePipeBound {
			pass.SetPipeline(r.capsulePipe)
			pass.SetVertexBuffer(0, r.unitQuadVB, 0)
			capsulePipeBound = true
		}
	}

	if r.worldStrokeBuf != nil && r.worldStrokeCount > 0 && hasWorldUniform {
		bindCapsulePipe()
		pass.SetBindGroup(0, r.capsuleBG, worldCapOff)
		pass.SetVertexBuffer(1, r.worldStrokeBuf, 0)
		pass.DrawInstanced(6, r.worldStrokeCount, 0, 0)
	}

	if r.nodeStrokeBuf != nil && len(nodeStrokeDraws) > 0 {
		bindCapsulePipe()
		pass.SetVertexBuffer(1, r.nodeStrokeBuf, 0)
		for _, ns := range nodeStrokeDraws {
			pass.SetScissor(ns.sx, ns.sy, ns.sw, ns.sh)
			scissorActive = true
			pass.SetBindGroup(0, r.capsuleBG, ns.dynOff)
			pass.DrawInstanced(6, ns.rng.count, 0, ns.rng.first)
		}
	}

	if live != nil && (liveBakedCount > 0 || liveTailCount > 0) {
		if live.stroke.TargetItemID == "" && hasWorldUniform {
			bindCapsulePipe()
			if scissorActive {
				pass.SetScissor(0, 0, fullW, fullH)
				scissorActive = false
			}
			pass.SetBindGroup(0, r.capsuleBG, worldCapOff)
			if liveBakedCount > 0 && r.liveBakedBuf != nil {
				pass.SetVertexBuffer(1, r.liveBakedBuf, 0)
				pass.DrawInstanced(6, liveBakedCount, 0, 0)
			}
			if liveTailCount > 0 && r.liveTailBuf != nil {
				pass.SetVertexBuffer(1, r.liveTailBuf, 0)
				pass.DrawInstanced(6, liveTailCount, 0, 0)
			}
		} else if hasLiveNodeDraw {
			bindCapsulePipe()
			pass.SetScissor(liveNodeScissor[0], liveNodeScissor[1], liveNodeScissor[2], liveNodeScissor[3])
			scissorActive = true
			pass.SetBindGroup(0, r.capsuleBG, liveNodeCapOff)
			if liveBakedCount > 0 && r.liveBakedBuf != nil {
				pass.SetVertexBuffer(1, r.liveBakedBuf, 0)
				pass.DrawInstanced(6, liveBakedCount, 0, 0)
			}
			if liveTailCount > 0 && r.liveTailBuf != nil {
				pass.SetVertexBuffer(1, r.liveTailBuf, 0)
				pass.DrawInstanced(6, liveTailCount, 0, 0)
			}
		}
	}

	if hasEdgeVerts {
		if scissorActive {
			pass.SetScissor(0, 0, fullW, fullH)
			scissorActive = false
		}
		pass.SetPipeline(r.edgePipe)
		pass.SetBindGroup(0, r.edgeBG, edgeOff)
		pass.SetVertexBuffer(0, r.edgeVertBuf, 0)
		pass.Draw(edgeVertCount, 0)
		capsulePipeBound = false
	}

	if hasOverlayCap {
		bindCapsulePipe()
		if scissorActive {
			pass.SetScissor(0, 0, fullW, fullH)
			scissorActive = false
		}
		pass.SetBindGroup(0, r.capsuleBG, screenCapOff)
		pass.SetVertexBuffer(1, r.overlayCapBuf, 0)
		pass.DrawInstanced(6, overlayCapCount, 0, 0)
	}

	if hasOverlayFlat {
		if scissorActive {
			pass.SetScissor(0, 0, fullW, fullH)
		}
		pass.SetPipeline(r.flatPipe)
		pass.SetBindGroup(0, r.flatBG, flatOff)
		pass.SetVertexBuffer(0, r.overlayFlatBuf, 0)
		pass.Draw(overlayFlatCount, 0)
	}

	pass.End()
	frame.Submit()
	r.evictTexturesIfNeeded()
}

func (r *CanvasRenderer) renderFocusedDrawFrame(frame *gpu.Frame) {
	r.frameSeq++
	n, ok := r.src.FocusedNode()
	if !ok {
		return
	}
	vw64, vh64 := r.src.ViewportSize()
	vw := float32(max(1.0, vw64))
	vh := float32(max(1.0, vh64))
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

	cam := r.src.Camera()
	nx := (0 - cam.X) * cam.Zoom
	ny := (0 - cam.Y) * cam.Zoom
	nw := n.W * cam.Zoom
	nh := n.H * cam.Zoom

	r.syncCommittedStrokes()

	var imgPaths canvasImagePaths
	if n.Kind != core.CanvasNodeKindBoard && n.ItemID != "" {
		imgPaths = r.resolveItemImagePaths(n.ItemID)
	}
	texBG, aspect, hasTex := r.textureForPaths(imgPaths, true)
	cardU, cardOff, err := r.uniformRing.Alloc(80)
	if err != nil {
		return
	}
	bR, bG, bB, bA := colorToRGBAf(r.colors.Border())
	hasTexF := float32(0.0)
	fR, fG, fB, fA := float32(1), float32(1), float32(1), float32(1)
	if n.Kind != core.CanvasNodeKindBoard && hasTex {
		hasTexF = 1.0
		fR, fG, fB, fA = 0, 0, 0, 0
	} else if n.Kind != core.CanvasNodeKindBoard {
		fR, fG, fB, fA = colorToRGBAf(r.colors.Surface())
	}
	cardBorderW := float32(0.0)
	if n.Kind == core.CanvasNodeKindBoard {
		cardBorderW = 1.0
	}
	packFloats(cardU.Data,
		vw, vh, 0, 0,
		float32(nx), float32(ny), float32(nw), float32(nh),
		10.0, cardBorderW, aspect, hasTexF,
		bR, bG, bB, bA,
		fR, fG, fB, fA,
	)

	strokeScale := max(0.4, min(n.W, n.H)/320.0) * cam.Zoom
	nodeCapU, nodeCapOff, err := r.uniformRing.Alloc(32)
	if err != nil {
		return
	}
	packFloats(nodeCapU.Data, vw, vh, float32(nx), float32(ny), float32(nw), float32(nh), float32(strokeScale), 0)

	screenCapU, screenCapOff, err := r.uniformRing.Alloc(32)
	if err != nil {
		return
	}
	packFloats(screenCapU.Data, vw, vh, 0, 0, 1, 1, 1, 0)

	live := r.src.LiveStream()
	liveBakedCount, liveTailCount := r.syncLiveStream(live)

	r.overlayCapBytes = r.overlayCapBytes[:0]
	hasCursor, cp, brushColor, brushWidth, tool := r.src.BrushCursorState()
	if hasCursor && (tool == canvasToolBrush || tool == canvasToolEraser) {
		rad := float32(brushWidth * strokeScale * 0.5)
		if tool == canvasToolEraser {
			rad = float32(max(12.0, brushWidth*0.75))
		}
		if rad < 3 {
			rad = 3
		}
		cxPt := float32(cp.X)
		cyPt := float32(cp.Y)
		appendCapsuleRing(&r.overlayCapBytes, cxPt, cyPt, rad, 2.2, packColorRGBA8f(1, 1, 1, 0.85))
		if tool == canvasToolEraser {
			dr, dg, db, _ := colorToRGBAf(r.colors.Danger())
			appendCapsuleRing(&r.overlayCapBytes, cxPt, cyPt, rad, 1.2, packColorRGBA8f(dr, dg, db, 0.9))
		} else {
			br, bg, bb, _ := colorToRGBAf(parseCanvasColor(brushColor, 1))
			appendCapsuleRing(&r.overlayCapBytes, cxPt, cyPt, rad, 1.2, packColorRGBA8f(br, bg, bb, 0.95))
		}
	}
	cursorCount := uint32(len(r.overlayCapBytes) / gpuCapsuleInstanceStride)
	hasCursorBuf := cursorCount > 0
	if hasCursorBuf {
		if ok, _ := r.ensureBuffer(&r.overlayCapBuf, &r.overlayCapCap, uint64(len(r.overlayCapBytes)), 8*1024, "draw-modal-cursor"); ok {
			r.dev.WriteBuffer(r.overlayCapBuf, 0, r.overlayCapBytes)
		} else {
			hasCursorBuf = false
		}
	}

	scX := max(int32(0), int32(math.Floor(max(0, nx)*scaleX)))
	scY := max(int32(0), int32(math.Floor(max(0, ny)*scaleY)))
	scR := min(int32(surfW), int32(math.Ceil(min(float64(vw), nx+nw)*scaleX)))
	scB := min(int32(surfH), int32(math.Ceil(min(float64(vh), ny+nh)*scaleY)))
	hasValidScissor := scR > scX && scB > scY

	backdrop := nsgocore.Color(0x0E0E12F2)
	if !r.cx.Dark() {
		backdrop = nsgocore.Color(0xF3F4F6F5)
	}

	pass := frame.BeginRenderPass(gpu.RenderPassDesc{})
	pass.ClearColor(backdrop)

	pass.SetPipeline(r.cardPipe)
	pass.SetBindGroup(0, r.cardDynBG, cardOff)
	pass.SetBindGroup(1, texBG)
	pass.Draw(6, 0)

	committedRng := r.nodeStrokeRanges[n.ID]
	if hasValidScissor && (committedRng.count > 0 || liveBakedCount > 0 || liveTailCount > 0) {
		pass.SetPipeline(r.capsulePipe)
		pass.SetScissor(scX, scY, scR-scX, scB-scY)
		pass.SetVertexBuffer(0, r.unitQuadVB, 0)
		pass.SetBindGroup(0, r.capsuleBG, nodeCapOff)
		if r.nodeStrokeBuf != nil && committedRng.count > 0 {
			pass.SetVertexBuffer(1, r.nodeStrokeBuf, 0)
			pass.DrawInstanced(6, committedRng.count, 0, committedRng.first)
		}
		if liveBakedCount > 0 && r.liveBakedBuf != nil {
			pass.SetVertexBuffer(1, r.liveBakedBuf, 0)
			pass.DrawInstanced(6, liveBakedCount, 0, 0)
		}
		if liveTailCount > 0 && r.liveTailBuf != nil {
			pass.SetVertexBuffer(1, r.liveTailBuf, 0)
			pass.DrawInstanced(6, liveTailCount, 0, 0)
		}
	}

	if hasCursorBuf {
		pass.SetPipeline(r.capsulePipe)
		pass.SetScissor(0, 0, int32(max(1, surfW)), int32(max(1, surfH)))
		pass.SetVertexBuffer(0, r.unitQuadVB, 0)
		pass.SetBindGroup(0, r.capsuleBG, screenCapOff)
		pass.SetVertexBuffer(1, r.overlayCapBuf, 0)
		pass.DrawInstanced(6, cursorCount, 0, 0)
	}

	pass.End()
	frame.Submit()
	r.evictTexturesIfNeeded()
}
