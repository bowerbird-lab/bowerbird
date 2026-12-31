package nsapp

import (
	appui "bowerbird/pkg/ui"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"math"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"bowerbird/core"
	"bowerbird/internal/plugin"
	"bowerbird/pkg/preview"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/eventloop"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/ui"
)

const pluginStageCheckerWGSL = `
struct CheckerUniforms {
	viewport: vec4<f32>,
	rect: vec4<f32>,
	colorA: vec4<f32>,
	colorB: vec4<f32>,
}

@group(0) @binding(0) var<uniform> u: CheckerUniforms;

struct VertexOut {
	@builtin(position) pos: vec4<f32>,
	@location(0) localPt: vec2<f32>,
}

@vertex
fn vs_main(@builtin(vertex_index) vid: u32) -> VertexOut {
	var uv = vec2<f32>(0.0, 0.0);
	if (vid == 1u || vid == 4u) {
		uv = vec2<f32>(1.0, 0.0);
	} else if (vid == 2u || vid == 3u) {
		uv = vec2<f32>(0.0, 1.0);
	} else if (vid == 5u) {
		uv = vec2<f32>(1.0, 1.0);
	}
	let pt = u.rect.xy + uv * u.rect.zw;
	let ndcX = (pt.x / max(u.viewport.x, 1.0)) * 2.0 - 1.0;
	let ndcY = 1.0 - (pt.y / max(u.viewport.y, 1.0)) * 2.0;
	var out: VertexOut;
	out.pos = vec4<f32>(ndcX, ndcY, 0.0, 1.0);
	out.localPt = uv * u.rect.zw;
	return out;
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let cell = max(u.viewport.z, 4.0);
	let gx = floor(in.localPt.x / cell);
	let gy = floor(in.localPt.y / cell);
	let odd = (gx + gy) - floor((gx + gy) * 0.5) * 2.0;
	if (odd > 0.5) {
		return u.colorB;
	}
	return u.colorA;
}
`

const pluginStageLayerWGSL = `
struct LayerUniforms {
	viewport: vec4<f32>,
	rect: vec4<f32>,
	params: vec4<f32>,
}

@group(0) @binding(0) var<uniform> u: LayerUniforms;
@group(1) @binding(0) var layerTex: texture_2d<f32>;
@group(1) @binding(1) var layerSamp: sampler;

struct VertexOut {
	@builtin(position) pos: vec4<f32>,
	@location(0) uv: vec2<f32>,
}

@vertex
fn vs_main(@builtin(vertex_index) vid: u32) -> VertexOut {
	var uv = vec2<f32>(0.0, 0.0);
	if (vid == 1u || vid == 4u) {
		uv = vec2<f32>(1.0, 0.0);
	} else if (vid == 2u || vid == 3u) {
		uv = vec2<f32>(0.0, 1.0);
	} else if (vid == 5u) {
		uv = vec2<f32>(1.0, 1.0);
	}
	let pt = u.rect.xy + uv * u.rect.zw;
	let ndcX = (pt.x / max(u.viewport.x, 1.0)) * 2.0 - 1.0;
	let ndcY = 1.0 - (pt.y / max(u.viewport.y, 1.0)) * 2.0;
	var out: VertexOut;
	out.pos = vec4<f32>(ndcX, ndcY, 0.0, 1.0);
	out.uv = uv;
	return out;
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let c = textureSample(layerTex, layerSamp, in.uv);
	let opacity = clamp(u.params.x, 0.0, 1.0);
	return vec4<f32>(c.rgb, c.a * opacity);
}
`

var (
	pluginStageShaderOnce sync.Once
	pluginCheckerMod      *gpu.ShaderModule
	pluginLayerMod        *gpu.ShaderModule
)

func pluginStageShaderModules() (*gpu.ShaderModule, *gpu.ShaderModule) {
	pluginStageShaderOnce.Do(func() {
		pluginCheckerMod = gpu.MustCompileWGSL(pluginStageCheckerWGSL)
		pluginLayerMod = gpu.MustCompileWGSL(pluginStageLayerWGSL)
	})
	return pluginCheckerMod, pluginLayerMod
}

type pluginGPUStageLayer struct {
	Texture uint32
	X       float64
	Y       float64
	Width   float64
	Height  float64
	Opacity float64
	Visible bool
	Blend   string
}

type pluginGPUStage struct {
	Width        float64
	Height       float64
	Checkerboard bool
	HasBG        bool
	Background   [4]float32
	Layers       []pluginGPUStageLayer
}

type pluginGPUCommand struct {
	Op             string
	Color          [4]float32
	UseDepth       bool
	ClearDepth     float32
	Pipeline       uint32
	Index          uint32
	Group          uint32
	Slot           uint32
	Buffer         uint32
	IndexFormat    gpu.IndexFormat
	VertexCount    uint32
	IndexCount     uint32
	InstanceCount  uint32
	FirstVertex    uint32
	FirstIndex     uint32
	X              uint32
	Y              uint32
	Z              uint32
	DynamicOffsets []uint32
}

type pluginGPUOpKind uint8

const (
	gpuOpCreateBuffer pluginGPUOpKind = iota
	gpuOpWriteBuffer
	gpuOpCreateTexture
	gpuOpCreateSampler
	gpuOpCreatePipeline
	gpuOpCreateComputePipeline
	gpuOpCreateBindGroup
	gpuOpRelease
)

type pluginGPUPendingOp struct {
	Kind             pluginGPUOpKind
	Handle           uint32
	Offset           uint64
	Bytes            []byte
	RGBA             *image.RGBA
	Width            uint32
	Height           uint32
	Mipmaps          bool
	Usage            gpu.BufferUsage
	Size             uint64
	Filter           gpu.FilterMode
	Address          gpu.AddressMode
	Shader           *gpu.ShaderModule
	VertEntry        string
	FragEntry        string
	ComputeEntry     string
	Blend            string
	Topology         gpu.PrimitiveTopology
	Cull             gpu.CullMode
	DepthTest        bool
	DepthWrite       bool
	DepthCompare     gpu.CompareFunc
	HasDepth         bool
	VertexBuffers    []gpu.VertexBufferLayout
	BindGroupLayouts [][]gpu.BindGroupLayoutEntry
	PipelineID       uint32
	GroupIndex       uint32
	Entries          []pluginGPUBindEntrySpec
}

type pluginGPUBindEntrySpec struct {
	Binding uint32
	Buffer  uint32
	Offset  uint64
	Size    uint64
	Texture uint32
	Sampler uint32
}

type pluginCameraAnim struct {
	active     bool
	startX     float64
	startY     float64
	startZoom  float64
	targetX    float64
	targetY    float64
	targetZoom float64
	startTime  time.Time
	duration   time.Duration
}

type pluginCachedTex struct {
	handle uint32
	width  int
	height int
}

type pluginGPUBridge struct {
	cx            *nsgocore.Scope
	ctrl          *preview.Controller
	frameHost     *preview.ImageFrameHost
	uiHost        *pluginUIHost
	scene3d       *pluginScene3D
	scene3DActive *nsgocore.Signal[bool]
	postUI        func(func())
	item          core.Item

	nextHandle atomic.Uint32

	mu              sync.Mutex
	closed          bool
	dirty           bool
	pendingOps       []pluginGPUPendingOp
	pendingCompute   [][]pluginGPUCommand
	retiredBuffers   [3][]*gpu.Buffer
	shaders          map[uint32]*gpu.ShaderModule
	buffers          map[uint32]*gpu.Buffer
	bufferBytes      map[uint32]int64
	textures         map[uint32]*gpu.Texture
	textureBytes     map[uint32]int64
	texBindCache     map[uint32]*gpu.BindGroup
	samplers         map[uint32]*gpu.Sampler
	pipelines        map[uint32]*gpu.Pipeline
	computePipelines map[uint32]*gpu.ComputePipeline
	pipeLayouts      map[uint32][]*gpu.BindGroupLayout
	bindGroups       map[uint32]*gpu.BindGroup
	camAnim         pluginCameraAnim
	reducedMotionFn func() bool
	nextEdgesGen    uint64

	telemetryHost   *Host
	pluginID        string
	entry           string
	gpuFrames       atomic.Int64
	gpuFrameNs      atomic.Int64
	lastGPUFrameNs  atomic.Int64
	gpuDrawCalls    atomic.Int64

	itemTexMu    sync.Mutex
	itemTexCache map[string]pluginCachedTex
	texSem       chan struct{}

	stage       *pluginGPUStage
	commands    []pluginGPUCommand
	continuous  bool
	onFrame     func(dt float32, width, height uint32)
	lastFrameAt time.Time
	customInput atomic.Bool
	canvas2D     *pluginCanvas2DScene
	canvas2DRes  *pluginCanvas2DResources
	rawCapsules  []byte
	rawCapsGen   uint64
	liveCapsules []byte
	liveCapsGen  uint64
	logicalW    float64
	logicalH    float64

	dev            *gpu.Device
	uniformRing    *gpu.RingBuffer
	checkerPipe    *gpu.Pipeline
	layerPipeAlpha *gpu.Pipeline
	layerPipeAdd   *gpu.Pipeline
	layerPipeMul   *gpu.Pipeline
	uniformBGL     *gpu.BindGroupLayout
	texBGL         *gpu.BindGroupLayout
	checkerBG      *gpu.BindGroup
	layerUniformBG *gpu.BindGroup
	defaultSampler *gpu.Sampler
	physW          int
	physH          int

	sessionMu   sync.RWMutex
	session     *plugin.NativeSession
	wasmSession *plugin.WasmNativeSession
}

func newPluginGPUBridge(cx *nsgocore.Scope, ctrl *preview.Controller, postUI func(func()), item core.Item) *pluginGPUBridge {
	if postUI == nil {
		postUI = func(fn func()) {
			if fn != nil {
				fn()
			}
		}
	}
	b := &pluginGPUBridge{
		cx:            cx,
		ctrl:          ctrl,
		frameHost:     preview.NewImageFrameHost(cx, ctrl),
		scene3d:       newPluginScene3D(cx),
		scene3DActive: nsgocore.NewSignal(cx, false),
		postUI:        postUI,
		item:          item,
		dirty:        true,
		shaders:      map[uint32]*gpu.ShaderModule{},
		buffers:      map[uint32]*gpu.Buffer{},
		bufferBytes:  map[uint32]int64{},
		textures:     map[uint32]*gpu.Texture{},
		textureBytes: map[uint32]int64{},
		texBindCache: map[uint32]*gpu.BindGroup{},
		samplers:     map[uint32]*gpu.Sampler{},
		pipelines:        map[uint32]*gpu.Pipeline{},
		computePipelines: map[uint32]*gpu.ComputePipeline{},
		pipeLayouts:      map[uint32][]*gpu.BindGroupLayout{},
		bindGroups:   map[uint32]*gpu.BindGroup{},
		itemTexCache: map[string]pluginCachedTex{},
		texSem:       make(chan struct{}, 6),
	}
	b.uiHost = newPluginUIHost(cx, postUI, func(actionID string, value any) {
		b.dispatchEvent(map[string]any{
			"type":     "action",
			"actionId": actionID,
			"value":    value,
		})
	})
	b.uiHost.ctrl = ctrl
	return b
}

func (b *pluginGPUBridge) setSession(s *plugin.NativeSession) {
	b.sessionMu.Lock()
	b.session = s
	b.sessionMu.Unlock()
}

func (b *pluginGPUBridge) setWasmSession(s *plugin.WasmNativeSession) {
	b.sessionMu.Lock()
	b.wasmSession = s
	b.sessionMu.Unlock()
}

func (b *pluginGPUBridge) getSession() *plugin.NativeSession {
	b.sessionMu.RLock()
	s := b.session
	b.sessionMu.RUnlock()
	return s
}

func (b *pluginGPUBridge) getWasmSession() *plugin.WasmNativeSession {
	b.sessionMu.RLock()
	s := b.wasmSession
	b.sessionMu.RUnlock()
	return s
}

func (b *pluginGPUBridge) SetContinuous(enabled bool) {
	b.mu.Lock()
	b.continuous = enabled
	if enabled {
		b.dirty = true
	}
	b.mu.Unlock()
}

func (b *pluginGPUBridge) SetFrameCallback(fn func(dt float32, width, height uint32)) {
	b.mu.Lock()
	b.onFrame = fn
	b.mu.Unlock()
}

func (b *pluginGPUBridge) SetCustomInteractive(enabled bool) {
	b.customInput.Store(enabled)
}

func (b *pluginGPUBridge) isCustomInteractive() bool {
	return b.customInput.Load()
}

func (b *pluginGPUBridge) dispatchEvent(ev map[string]any) {
	b.sessionMu.RLock()
	s := b.session
	ws := b.wasmSession
	b.sessionMu.RUnlock()
	if s != nil {
		s.DispatchEvent(ev)
	}
	if ws != nil {
		ws.DispatchEvent(ev)
	}
}

func (b *pluginGPUBridge) allocHandle() uint32 {
	return b.nextHandle.Add(1)
}

func (b *pluginGPUBridge) markDirty() {
	b.mu.Lock()
	b.dirty = true
	b.mu.Unlock()
}

func (b *pluginGPUBridge) setTelemetry(host *Host, pluginID, entry string) {
	b.mu.Lock()
	b.telemetryHost = host
	b.pluginID = pluginID
	b.entry = entry
	s3d := b.scene3d
	b.mu.Unlock()
	if s3d != nil {
		s3d.mu.Lock()
		s3d.onFrameStats = func(elapsed time.Duration, draws int64) {
			ns := elapsed.Nanoseconds()
			b.gpuFrames.Add(1)
			b.gpuFrameNs.Add(ns)
			b.lastGPUFrameNs.Store(ns)
			if draws > 0 {
				b.gpuDrawCalls.Add(draws)
			}
		}
		s3d.onUploadStats = func(started time.Time, elapsed time.Duration, detail string) {
			if host != nil && pluginID != "" {
				host.recordTelemetrySpan(plugin.ExecutionSpan{
					PluginID:   pluginID,
					Lane:       pluginID,
					Kind:       "gpu",
					Label:      "scene3d.upload",
					Detail:     detail,
					StartedAt:  started,
					DurationMs: float64(elapsed.Microseconds()) / 1000.0,
				})
			}
		}
		s3d.mu.Unlock()
	}
	if host != nil {
		host.registerGPUBridge(b)
	}
}

type PluginGPUSnapshot struct {
	ActiveBridges   int     `json:"activeBridges"`
	Shaders         int     `json:"shaders"`
	Buffers         int     `json:"buffers"`
	BufferBytes     int64   `json:"bufferBytes"`
	Textures        int     `json:"textures"`
	TextureBytes    int64   `json:"textureBytes"`
	ItemTexCached   int     `json:"itemTexCached"`
	Scene3DTexCount int     `json:"scene3dTexCount"`
	Scene3DTexBytes int64   `json:"scene3dTexBytes"`
	CapsuleBytes    int64   `json:"capsuleBytes"`
	Samplers        int     `json:"samplers"`
	Pipelines       int     `json:"pipelines"`
	BindGroups      int     `json:"bindGroups"`
	Frames          int64   `json:"frames"`
	TotalFrameMs    float64 `json:"totalFrameMs"`
	LastFrameMs     float64 `json:"lastFrameMs"`
	AvgFrameMs      float64 `json:"avgFrameMs"`
	DrawCalls       int64   `json:"drawCalls"`
	TotalVRAMBytes  int64   `json:"totalVramBytes"`
}

func (b *pluginGPUBridge) gpuSnapshot() (string, PluginGPUSnapshot) {
	b.mu.Lock()
	pid := b.pluginID
	snap := PluginGPUSnapshot{
		ActiveBridges: 1,
		Shaders:       len(b.shaders),
		Buffers:       len(b.buffers),
		Textures:      len(b.textures),
		Samplers:      len(b.samplers),
		Pipelines:     len(b.pipelines) + len(b.computePipelines),
		BindGroups:    len(b.bindGroups),
		CapsuleBytes:  int64(len(b.rawCapsules) + len(b.liveCapsules)),
	}
	for _, n := range b.bufferBytes {
		snap.BufferBytes += n
	}
	for _, n := range b.textureBytes {
		snap.TextureBytes += n
	}
	b.mu.Unlock()

	b.itemTexMu.Lock()
	snap.ItemTexCached = len(b.itemTexCache)
	b.itemTexMu.Unlock()

	if b.scene3d != nil {
		st := b.scene3d.TextureStats()
		snap.Scene3DTexCount = st.CachedCount
		snap.Scene3DTexBytes = st.ApproxBytes
	}

	snap.Frames = b.gpuFrames.Load()
	totalNs := b.gpuFrameNs.Load()
	snap.TotalFrameMs = float64(totalNs) / 1e6
	snap.LastFrameMs = float64(b.lastGPUFrameNs.Load()) / 1e6
	if snap.Frames > 0 {
		snap.AvgFrameMs = snap.TotalFrameMs / float64(snap.Frames)
	}
	snap.DrawCalls = b.gpuDrawCalls.Load()
	snap.TotalVRAMBytes = snap.BufferBytes + snap.TextureBytes + snap.Scene3DTexBytes + snap.CapsuleBytes
	return pid, snap
}

func (b *pluginGPUBridge) closeResources() {
	b.mu.Lock()
	host := b.telemetryHost
	b.closed = true
	b.pendingOps = nil
	b.pendingCompute = nil
	b.retiredBuffers = [3][]*gpu.Buffer{}
	clear(b.shaders)
	clear(b.buffers)
	clear(b.bufferBytes)
	clear(b.textures)
	clear(b.textureBytes)
	clear(b.texBindCache)
	clear(b.samplers)
	clear(b.pipelines)
	clear(b.computePipelines)
	clear(b.pipeLayouts)
	clear(b.bindGroups)
	b.stage = nil
	b.commands = nil
	b.canvas2D = nil
	b.rawCapsules = nil
	b.rawCapsGen++
	b.liveCapsules = nil
	b.liveCapsGen++
	b.camAnim.active = false
	b.mu.Unlock()
	if host != nil {
		host.unregisterGPUBridge(b)
	}
	b.itemTexMu.Lock()
	clear(b.itemTexCache)
	b.itemTexMu.Unlock()
	if b.scene3d != nil {
		b.scene3d.Close()
	}
}

func (b *pluginGPUBridge) installBindings(rt *moejs.Runtime, loop *eventloop.Loop) (map[string]any, error) {
	createShader := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		var wgsl string
		if len(args) > 0 && args[0].IsString() {
			wgsl = args[0].String()
		} else if len(args) > 0 && args[0].IsObject() {
			raw, err := rt.ToGo(args[0])
			if err != nil {
				return moejs.Undefined(), err
			}
			if m, ok := raw.(map[string]any); ok {
				wgsl, _ = m["wgsl"].(string)
			}
		}
		if strings.TrimSpace(wgsl) == "" {
			return moejs.Undefined(), errors.New("gpu.createShader requires wgsl source")
		}
		mod, err := gpu.CompileWGSL(wgsl)
		if err != nil {
			return moejs.Undefined(), err
		}
		id := b.allocHandle()
		b.mu.Lock()
		b.shaders[id] = mod
		b.mu.Unlock()
		return rt.FromGo(int64(id))
	})

	createBuffer := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		raw, err := rt.ToGo(moejs.Arg(args, 0))
		if err != nil {
			return moejs.Undefined(), err
		}
		m, ok := raw.(map[string]any)
		if !ok {
			return moejs.Undefined(), errors.New("gpu.createBuffer requires descriptor object")
		}
		usage := parseBufferUsage(strVal(m["usage"]))
		var data []byte
		if rawBytes, ok := m["data"].([]byte); ok {
			data = append([]byte(nil), rawBytes...)
		}
		size := uint64(numVal(m["size"]))
		if size == 0 {
			size = uint64(len(data))
		}
		if size == 0 {
			return moejs.Undefined(), errors.New("gpu.createBuffer requires non-zero size or data")
		}
		id := b.allocHandle()
		b.mu.Lock()
		b.pendingOps = append(b.pendingOps, pluginGPUPendingOp{
			Kind:   gpuOpCreateBuffer,
			Handle: id,
			Usage:  usage,
			Size:   size,
			Bytes:  data,
		})
		b.dirty = true
		b.mu.Unlock()
		return rt.FromGo(int64(id))
	})

	writeBuffer := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		handle := uint32(argInt64(rt, args, 0))
		offset := uint64(max(0, argInt64(rt, args, 1)))
		raw, err := rt.ToGo(moejs.Arg(args, 2))
		if err != nil {
			return moejs.Undefined(), err
		}
		data, ok := raw.([]byte)
		if !ok {
			return moejs.Undefined(), errors.New("gpu.writeBuffer requires ArrayBuffer or TypedArray")
		}
		b.mu.Lock()
		b.pendingOps = append(b.pendingOps, pluginGPUPendingOp{
			Kind:   gpuOpWriteBuffer,
			Handle: handle,
			Offset: offset,
			Bytes:  append([]byte(nil), data...),
		})
		b.dirty = true
		b.mu.Unlock()
		return moejs.Undefined(), nil
	})

	createTexture := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		raw, err := rt.ToGo(moejs.Arg(args, 0))
		if err != nil {
			return moejs.Undefined(), err
		}
		m, ok := raw.(map[string]any)
		if !ok {
			return moejs.Undefined(), errors.New("gpu.createTexture requires descriptor object")
		}
		w := uint32(max(1, int64(numVal(m["width"]))))
		h := uint32(max(1, int64(numVal(m["height"]))))
		mips, _ := m["mipmaps"].(bool)
		var rgba *image.RGBA
		if len(args) > 1 && !args[1].IsUndefined() && !args[1].IsNull() {
			rawBytes, err := rt.ToGo(args[1])
			if err != nil {
				return moejs.Undefined(), err
			}
			if pix, ok := rawBytes.([]byte); ok && len(pix) >= int(w*h*4) {
				rgba = &image.RGBA{
					Pix:    append([]byte(nil), pix[:int(w*h*4)]...),
					Stride: int(w * 4),
					Rect:   image.Rect(0, 0, int(w), int(h)),
				}
			}
		}
		id := b.allocHandle()
		b.mu.Lock()
		b.pendingOps = append(b.pendingOps, pluginGPUPendingOp{
			Kind:    gpuOpCreateTexture,
			Handle:  id,
			Width:   w,
			Height:  h,
			Mipmaps: mips,
			RGBA:    rgba,
		})
		b.dirty = true
		b.mu.Unlock()
		return rt.FromGo(int64(id))
	})

	createSampler := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		filter := gpu.FilterLinear
		addr := gpu.AddressClampToEdge
		if len(args) > 0 && args[0].IsObject() {
			if raw, err := rt.ToGo(args[0]); err == nil {
				if m, ok := raw.(map[string]any); ok {
					if strings.EqualFold(strVal(m["filter"]), "nearest") {
						filter = gpu.FilterNearest
					}
					if strings.EqualFold(strVal(m["address"]), "repeat") {
						addr = gpu.AddressRepeat
					}
				}
			}
		}
		id := b.allocHandle()
		b.mu.Lock()
		b.pendingOps = append(b.pendingOps, pluginGPUPendingOp{
			Kind:    gpuOpCreateSampler,
			Handle:  id,
			Filter:  filter,
			Address: addr,
		})
		b.dirty = true
		b.mu.Unlock()
		return rt.FromGo(int64(id))
	})

	createPipeline := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		raw, err := rt.ToGo(moejs.Arg(args, 0))
		if err != nil {
			return moejs.Undefined(), err
		}
		m, ok := raw.(map[string]any)
		if !ok {
			return moejs.Undefined(), errors.New("gpu.createPipeline requires descriptor object")
		}
		id, err := b.createPipelineFromMap(m)
		if err != nil {
			return moejs.Undefined(), err
		}
		return rt.FromGo(int64(id))
	})

	createBindGroup := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		pipeID := uint32(argInt64(rt, args, 0))
		groupIdx := uint32(max(0, argInt64(rt, args, 1)))
		raw, err := rt.ToGo(moejs.Arg(args, 2))
		if err != nil {
			return moejs.Undefined(), err
		}
		list, ok := raw.([]any)
		if !ok {
			return moejs.Undefined(), errors.New("gpu.createBindGroup requires entries array")
		}
		id := b.createBindGroupFromList(pipeID, groupIdx, list)
		return rt.FromGo(int64(id))
	})

	releaseHandle := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		id := uint32(argInt64(rt, args, 0))
		b.mu.Lock()
		b.pendingOps = append(b.pendingOps, pluginGPUPendingOp{
			Kind:   gpuOpRelease,
			Handle: id,
		})
		b.dirty = true
		b.mu.Unlock()
		return moejs.Undefined(), nil
	})

	setStage := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		raw, err := rt.ToGo(moejs.Arg(args, 0))
		if err != nil {
			return moejs.Undefined(), err
		}
		m, ok := raw.(map[string]any)
		if !ok {
			return moejs.Undefined(), errors.New("gpu.setStage requires stage object")
		}
		stage := &pluginGPUStage{
			Width:  numVal(m["width"]),
			Height: numVal(m["height"]),
		}
		if cb, ok := m["checkerboard"].(bool); ok {
			stage.Checkerboard = cb
		}
		if bg, ok := parseColor4(m["background"]); ok {
			stage.HasBG = true
			stage.Background = bg
		}
		if rawLayers, ok := m["layers"].([]any); ok {
			stage.Layers = make([]pluginGPUStageLayer, 0, len(rawLayers))
			for _, item := range rawLayers {
				lm, ok := item.(map[string]any)
				if !ok {
					continue
				}
				vis := true
				if v, ok := lm["visible"].(bool); ok {
					vis = v
				}
				opacity := 1.0
				if _, hasOp := lm["opacity"]; hasOp {
					opacity = numVal(lm["opacity"])
				}
				w := numVal(lm["width"])
				h := numVal(lm["height"])
				if w <= 0 {
					w = stage.Width
				}
				if h <= 0 {
					h = stage.Height
				}
				stage.Layers = append(stage.Layers, pluginGPUStageLayer{
					Texture: uint32(max(0, int64(numVal(lm["texture"])))),
					X:       numVal(lm["x"]),
					Y:       numVal(lm["y"]),
					Width:   w,
					Height:  h,
					Opacity: opacity,
					Visible: vis,
					Blend:   strVal(lm["blend"]),
				})
			}
		}
		b.mu.Lock()
		b.stage = stage
		b.dirty = true
		b.mu.Unlock()
		if b.ctrl != nil && stage.Width > 0 && stage.Height > 0 {
			w, h := stage.Width, stage.Height
			b.postUI(func() {
				b.ctrl.SetNaturalSize(w, h)
			})
		}
		return moejs.Undefined(), nil
	})

	resetViewport := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		b.ResetViewport()
		return moejs.Undefined(), nil
	})

	capabilities := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		return rt.FromGo(b.capabilitiesMap())
	})

	createComputePipeline := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		raw, err := rt.ToGo(moejs.Arg(args, 0))
		if err != nil {
			return moejs.Undefined(), err
		}
		m, ok := raw.(map[string]any)
		if !ok {
			return moejs.Undefined(), errors.New("gpu.createComputePipeline requires descriptor object")
		}
		id, err := b.createComputePipelineFromMap(m)
		if err != nil {
			return moejs.Undefined(), err
		}
		return rt.FromGo(int64(id))
	})

	dispatch := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		raw, err := rt.ToGo(moejs.Arg(args, 0))
		if err != nil {
			return moejs.Undefined(), err
		}
		list, ok := raw.([]any)
		if !ok {
			return moejs.Undefined(), errors.New("gpu.dispatch requires commands array")
		}
		b.enqueueComputeList(list)
		return moejs.Undefined(), nil
	})

	submit := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		raw, err := rt.ToGo(moejs.Arg(args, 0))
		if err != nil {
			return moejs.Undefined(), err
		}
		list, ok := raw.([]any)
		if !ok {
			return moejs.Undefined(), errors.New("gpu.submit requires commands array")
		}
		b.submitCommandList(list)
		return moejs.Undefined(), nil
	})

	requestRender := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		b.markDirty()
		return moejs.Undefined(), nil
	})

	decodeImage := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		p, settle := loop.NewPromise()
		raw, err := rt.ToGo(moejs.Arg(args, 0))
		if err != nil {
			settle(func(*moejs.Runtime) (moejs.Value, error) {
				return moejs.Undefined(), err
			})
			return p, nil
		}
		data, ok := raw.([]byte)
		if !ok || len(data) == 0 {
			settle(func(*moejs.Runtime) (moejs.Value, error) {
				return moejs.Undefined(), errors.New("codec.decodeImage requires non-empty bytes")
			})
			return p, nil
		}
		copied := append([]byte(nil), data...)
		go func() {
			img, _, err := image.Decode(bytes.NewReader(copied))
			if err != nil {
				settle(func(*moejs.Runtime) (moejs.Value, error) {
					return moejs.Undefined(), err
				})
				return
			}
			rgba := imageToRGBA(img)
			if rgba == nil {
				settle(func(*moejs.Runtime) (moejs.Value, error) {
					return moejs.Undefined(), errors.New("decoded image is empty")
				})
				return
			}
			handle := b.queueTextureFromRGBA(rgba, true)
			w := rgba.Bounds().Dx()
			h := rgba.Bounds().Dy()
			settle(func(rt *moejs.Runtime) (moejs.Value, error) {
				return rt.FromGo(map[string]any{
					"width":   w,
					"height":  h,
					"texture": int64(handle),
				})
			})
		}()
		return p, nil
	})

	viewportSetImage := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		p, settle := loop.NewPromise()
		raw, err := rt.ToGo(moejs.Arg(args, 0))
		if err != nil {
			settle(func(*moejs.Runtime) (moejs.Value, error) {
				return moejs.Undefined(), err
			})
			return p, nil
		}
		data, ok := raw.([]byte)
		if !ok || len(data) == 0 {
			settle(func(*moejs.Runtime) (moejs.Value, error) {
				return moejs.Undefined(), errors.New("viewport.setImage requires non-empty bytes")
			})
			return p, nil
		}
		copied := append([]byte(nil), data...)
		go func() {
			img, _, err := image.Decode(bytes.NewReader(copied))
			if err != nil {
				settle(func(*moejs.Runtime) (moejs.Value, error) {
					return moejs.Undefined(), err
				})
				return
			}
			rgba := imageToRGBA(img)
			if rgba == nil {
				settle(func(*moejs.Runtime) (moejs.Value, error) {
					return moejs.Undefined(), errors.New("decoded image is empty")
				})
				return
			}
			w := rgba.Bounds().Dx()
			h := rgba.Bounds().Dy()
			b.postUI(func() {
				b.frameHost.SetRGBA(rgba)
			})
			settle(func(rt *moejs.Runtime) (moejs.Value, error) {
				return rt.FromGo(map[string]any{
					"width":  w,
					"height": h,
				})
			})
		}()
		return p, nil
	})

	viewportSetRGBA := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		w := int(max(1, argInt64(rt, args, 0)))
		h := int(max(1, argInt64(rt, args, 1)))
		raw, err := rt.ToGo(moejs.Arg(args, 2))
		if err != nil {
			return moejs.Undefined(), err
		}
		pix, ok := raw.([]byte)
		if !ok || len(pix) < w*h*4 {
			return moejs.Undefined(), errors.New("viewport.setRGBA requires RGBA bytes matching width*height*4")
		}
		rgba := &image.RGBA{
			Pix:    append([]byte(nil), pix[:w*h*4]...),
			Stride: w * 4,
			Rect:   image.Rect(0, 0, w, h),
		}
		b.postUI(func() {
			b.frameHost.SetRGBA(rgba)
		})
		return moejs.Undefined(), nil
	})

	viewportSetFile := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		path := strings.TrimSpace(moejs.Arg(args, 0).String())
		var thumbPath string
		if len(args) > 1 && !args[1].IsUndefined() && !args[1].IsNull() {
			thumbPath = strings.TrimSpace(args[1].String())
		}
		w := int(argInt64(rt, args, 2))
		h := int(argInt64(rt, args, 3))
		b.postUI(func() {
			b.scene3DActive.Set(false)
			b.uiHost.stageSig.Set(nil)
			b.frameHost.SetFile(path, thumbPath, w, h)
		})
		return moejs.Undefined(), nil
	})

	viewportClear := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		b.postUI(func() {
			b.frameHost.Clear()
		})
		return moejs.Undefined(), nil
	})

	viewportSetNaturalSize := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		w := float64(argInt64(rt, args, 0))
		h := float64(argInt64(rt, args, 1))
		if b.ctrl != nil && w > 0 && h > 0 {
			b.postUI(func() {
				b.ctrl.SetNaturalSize(w, h)
			})
		}
		return moejs.Undefined(), nil
	})

	viewportReset := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		b.ResetViewport()
		return moejs.Undefined(), nil
	})

	viewportZoomTo := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if b.ctrl == nil || len(args) == 0 {
			return moejs.Undefined(), nil
		}
		raw, err := rt.ToGo(args[0])
		if err != nil {
			return moejs.Undefined(), err
		}
		z := numVal(raw)
		if z > 0 {
			b.postUI(func() {
				b.ctrl.SetZoom(z)
			})
		}
		return moejs.Undefined(), nil
	})

	viewportState := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		var st preview.ViewportState
		if b.ctrl != nil {
			st = b.ctrl.StateUntracked()
		}
		return rt.FromGo(map[string]any{
			"stageWidth":    st.StageWidth,
			"stageHeight":   st.StageHeight,
			"naturalWidth":  st.NaturalWidth,
			"naturalHeight": st.NaturalHeight,
			"zoom":          st.Zoom,
			"offsetX":       st.OffsetX,
			"offsetY":       st.OffsetY,
			"rotation":      st.Rotation,
		})
	})

	scene3DSetScene := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if len(args) == 0 || !args[0].IsObject() {
			return moejs.Undefined(), errors.New("scene3d.setScene requires a scene object")
		}
		raw, err := rt.ToGo(args[0])
		if err != nil {
			return moejs.Undefined(), err
		}
		scene, err := plugin.DecodeScene3DData(raw)
		if err != nil {
			return moejs.Undefined(), err
		}
		b.scene3d.SetScene(scene)
		b.postUI(func() {
			b.uiHost.stageSig.Set(nil)
			b.frameHost.Clear()
			b.scene3DActive.Set(true)
		})
		return rt.FromGo(map[string]any{
			"meshCount":     scene.MeshCount,
			"vertexCount":   scene.VertexCount,
			"triangleCount": scene.TriangleCount,
			"materialCount": scene.MaterialCount,
		})
	})

	scene3DSetOptions := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if len(args) == 0 || !args[0].IsObject() {
			return moejs.Undefined(), nil
		}
		raw, err := rt.ToGo(args[0])
		if err != nil {
			return moejs.Undefined(), err
		}
		m, ok := raw.(map[string]any)
		if !ok {
			return moejs.Undefined(), nil
		}
		var grid, wire, auto *bool
		if v, ok := m["grid"].(bool); ok {
			vb := v
			grid = &vb
		}
		if v, ok := m["wireframe"].(bool); ok {
			vb := v
			wire = &vb
		}
		if v, ok := m["autoRotate"].(bool); ok {
			vb := v
			auto = &vb
		}
		b.scene3d.SetOptions(grid, wire, auto)
		return moejs.Undefined(), nil
	})

	scene3DResetCamera := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		b.scene3d.ResetCamera()
		return moejs.Undefined(), nil
	})

	return map[string]any{
		"gpu": map[string]any{
			"capabilities":          capabilities,
			"createShader":          createShader,
			"createBuffer":          createBuffer,
			"writeBuffer":           writeBuffer,
			"createTexture":         createTexture,
			"createSampler":         createSampler,
			"createPipeline":        createPipeline,
			"createComputePipeline": createComputePipeline,
			"createBindGroup":       createBindGroup,
			"release":               releaseHandle,
			"setStage":              setStage,
			"setCanvas2D":           b.makeSetCanvas2DFunc(rt),
			"resetViewport":         resetViewport,
			"dispatch":              dispatch,
			"submit":                submit,
			"requestRender":         requestRender,
		},
		"codec": map[string]any{
			"decodeImage": decodeImage,
		},
		"scene3d": map[string]any{
			"setScene":    scene3DSetScene,
			"setOptions":  scene3DSetOptions,
			"resetCamera": scene3DResetCamera,
		},
		"viewport": map[string]any{
			"setImage":       viewportSetImage,
			"setRGBA":        viewportSetRGBA,
			"setFile":        viewportSetFile,
			"clear":          viewportClear,
			"setNaturalSize": viewportSetNaturalSize,
			"reset":          viewportReset,
			"zoomTo":         viewportZoomTo,
			"state":          viewportState,
		},
		"ui": b.uiHost.installBinding(rt),
	}, nil
}

func (b *pluginGPUBridge) queueTextureFromRGBA(rgba *image.RGBA, mipmaps bool) uint32 {
	id := b.allocHandle()
	b.queueTextureFromRGBAWithHandle(id, rgba, mipmaps)
	return id
}

func (b *pluginGPUBridge) queueTextureFromRGBAWithHandle(id uint32, rgba *image.RGBA, mipmaps bool) {
	if id == 0 || rgba == nil {
		return
	}
	b.mu.Lock()
	if !b.closed {
		b.pendingOps = append(b.pendingOps, pluginGPUPendingOp{
			Kind:    gpuOpCreateTexture,
			Handle:  id,
			Width:   uint32(rgba.Bounds().Dx()),
			Height:  uint32(rgba.Bounds().Dy()),
			Mipmaps: mipmaps,
			RGBA:    rgba,
		})
		b.dirty = true
	}
	b.mu.Unlock()
}

func (b *pluginGPUBridge) loadItemTextureAsync(host *Host, itemID, kind string) (uint32, int, int, error) {
	if b == nil || host == nil || host.svc == nil {
		return 0, 0, 0, errors.New("texture loader unavailable")
	}
	itemID = strings.TrimSpace(itemID)
	if itemID == "" {
		return 0, 0, 0, errors.New("itemId is required")
	}
	if kind == "" {
		kind = "thumbnail"
	}
	cacheKey := itemID + ":" + kind
	b.itemTexMu.Lock()
	if cached, ok := b.itemTexCache[cacheKey]; ok {
		b.itemTexMu.Unlock()
		return cached.handle, cached.width, cached.height, nil
	}
	b.itemTexMu.Unlock()

	it, err := host.svc.GetItem(itemID)
	if err != nil || it == nil {
		if err == nil {
			err = errors.New("item not found")
		}
		return 0, 0, 0, err
	}
	imgPath := ItemImagePath(*it)
	if kind != "original" && it.HasThumbnail && it.ItemPath != "" {
		if tp := core.ResolveThumbnailPath(it.ItemPath); tp != "" {
			imgPath = tp
		}
	}
	if imgPath == "" {
		return 0, 0, 0, errors.New("item image path empty")
	}
	handle := b.allocHandle()
	w, h := it.Width, it.Height
	b.itemTexMu.Lock()
	if cached, ok := b.itemTexCache[cacheKey]; ok {
		b.itemTexMu.Unlock()
		return cached.handle, cached.width, cached.height, nil
	}
	b.itemTexCache[cacheKey] = pluginCachedTex{handle: handle, width: w, height: h}
	b.itemTexMu.Unlock()

	go func() {
		b.texSem <- struct{}{}
		defer func() { <-b.texSem }()
		b.mu.Lock()
		closed := b.closed
		b.mu.Unlock()
		if closed {
			return
		}
		f, err := os.Open(imgPath)
		if err != nil {
			return
		}
		defer f.Close()
		src, _, err := image.Decode(f)
		if err != nil {
			return
		}
		bounds := src.Bounds()
		rgba := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
		draw.Draw(rgba, rgba.Bounds(), src, bounds.Min, draw.Src)
		if w == 0 || h == 0 {
			b.itemTexMu.Lock()
			b.itemTexCache[cacheKey] = pluginCachedTex{handle: handle, width: bounds.Dx(), height: bounds.Dy()}
			b.itemTexMu.Unlock()
		}
		b.queueTextureFromRGBAWithHandle(handle, rgba, true)
	}()
	return handle, w, h, nil
}

func (b *pluginGPUBridge) ResetViewport() {
	if b.ctrl != nil {
		b.postUI(func() {
			b.ctrl.Reset()
		})
	}
	b.markDirty()
}

func (b *pluginGPUBridge) OnReady(dev *gpu.Device) {
	b.mu.Lock()
	b.dev = dev
	clear(b.texBindCache)
	b.dirty = true
	b.mu.Unlock()

	checkerMod, layerMod := pluginStageShaderModules()
	fmtColor := dev.SurfaceFormat()
	sampleCount := dev.SurfaceSampleCount()

	ring, err := dev.CreateRingBuffer(b.cx, gpu.RingBufferDesc{
		Label:    "plugin-gpu-uniform-ring",
		SlotSize: 64 * 1024,
		Usage:    gpu.UsageUniform,
		Retained: true,
	})
	if err != nil {
		return
	}
	uniformBGL, err := dev.CreateBindGroupLayout(b.cx, []gpu.BindGroupLayoutEntry{
		{Binding: 0, Visibility: gpu.StageVertex | gpu.StageFragment, Type: gpu.BindingUniform, HasDynamicOffset: true},
	})
	if err != nil {
		return
	}
	texBGL, err := dev.CreateBindGroupLayout(b.cx, []gpu.BindGroupLayoutEntry{
		{Binding: 0, Visibility: gpu.StageFragment, Type: gpu.BindingTexture},
		{Binding: 1, Visibility: gpu.StageFragment, Type: gpu.BindingSampler},
	})
	if err != nil {
		return
	}
	checkerBG, err := dev.CreateBindGroup(b.cx, uniformBGL, []gpu.BindGroupEntry{
		{Binding: 0, Buffer: ring.Buffer(), Size: 64},
	})
	if err != nil {
		return
	}
	layerUniformBG, err := dev.CreateBindGroup(b.cx, uniformBGL, []gpu.BindGroupEntry{
		{Binding: 0, Buffer: ring.Buffer(), Size: 48},
	})
	if err != nil {
		return
	}
	samp, err := dev.CreateSampler(b.cx, gpu.SamplerDesc{
		Label:     "plugin-stage-sampler",
		MinFilter: gpu.FilterLinear,
		MagFilter: gpu.FilterLinear,
		AddressU:  gpu.AddressClampToEdge,
		AddressV:  gpu.AddressClampToEdge,
		Retained:  true,
	})
	if err != nil {
		return
	}
	checkerPipe, err := dev.CreatePipeline(b.cx, gpu.PipelineDesc{
		Label:    "plugin-stage-checker",
		Vertex:   gpu.ShaderStage{Module: checkerMod, EntryPoint: "vs_main"},
		Fragment: gpu.ShaderStage{Module: checkerMod, EntryPoint: "fs_main"},
		Layouts:  []*gpu.BindGroupLayout{uniformBGL},
		Primitive: gpu.PrimitiveState{
			Topology: gpu.TopologyTriangleList,
		},
		Targets: []gpu.ColorTargetState{
			{Format: fmtColor, Blend: gpu.BlendAlpha(), WriteMask: gpu.ColorWriteAll},
		},
		SampleCount: sampleCount,
		Retained:    true,
	})
	if err != nil {
		return
	}
	makeLayerPipe := func(label string, blend *gpu.BlendState) (*gpu.Pipeline, error) {
		return dev.CreatePipeline(b.cx, gpu.PipelineDesc{
			Label:    label,
			Vertex:   gpu.ShaderStage{Module: layerMod, EntryPoint: "vs_main"},
			Fragment: gpu.ShaderStage{Module: layerMod, EntryPoint: "fs_main"},
			Layouts:  []*gpu.BindGroupLayout{uniformBGL, texBGL},
			Primitive: gpu.PrimitiveState{
				Topology: gpu.TopologyTriangleList,
			},
			Targets: []gpu.ColorTargetState{
				{Format: fmtColor, Blend: blend, WriteMask: gpu.ColorWriteAll},
			},
			SampleCount: sampleCount,
			Retained:    true,
		})
	}
	alphaPipe, err := makeLayerPipe("plugin-stage-layer-alpha", gpu.BlendAlpha())
	if err != nil {
		return
	}
	addPipe, err := makeLayerPipe("plugin-stage-layer-add", gpu.BlendAdditive())
	if err != nil {
		return
	}
	mulPipe, err := makeLayerPipe("plugin-stage-layer-mul", gpu.BlendMultiply())
	if err != nil {
		return
	}

	b.mu.Lock()
	b.uniformRing = ring
	b.uniformBGL = uniformBGL
	b.texBGL = texBGL
	b.checkerBG = checkerBG
	b.layerUniformBG = layerUniformBG
	b.defaultSampler = samp
	b.checkerPipe = checkerPipe
	b.layerPipeAlpha = alphaPipe
	b.layerPipeAdd = addPipe
	b.layerPipeMul = mulPipe
	b.dirty = true
	b.mu.Unlock()
	b.initCanvas2DResources(dev, ring, uniformBGL, texBGL, samp)
}

func (b *pluginGPUBridge) OnResize(width, height int) {
	b.mu.Lock()
	b.physW = width
	b.physH = height
	b.dirty = true
	b.mu.Unlock()
	b.dispatchEvent(map[string]any{
		"type":   "resize",
		"width":  width,
		"height": height,
	})
}

func (b *pluginGPUBridge) OnDeviceLost(_ gpu.DeviceLostEvent) {
	b.mu.Lock()
	b.dev = nil
	b.retiredBuffers = [3][]*gpu.Buffer{}
	clear(b.texBindCache)
	b.dirty = true
	b.mu.Unlock()
}

func (b *pluginGPUBridge) OnFrame(frame *gpu.Frame) {
	b.mu.Lock()
	dev := b.dev
	if dev == nil || b.closed {
		b.mu.Unlock()
		return
	}
	now := time.Now()
	dt := 0.016
	if !b.lastFrameAt.IsZero() {
		dt = math.Min(0.05, math.Max(0.001, now.Sub(b.lastFrameAt).Seconds()))
	}
	b.lastFrameAt = now
	onFrame := b.onFrame
	continuous := b.continuous
	b.mu.Unlock()

	surfW, surfH := frame.Size()
	if surfW <= 0 || surfH <= 0 {
		b.mu.Lock()
		surfW, surfH = b.physW, b.physH
		b.mu.Unlock()
	}
	if continuous && onFrame != nil && surfW > 0 && surfH > 0 {
		onFrame(float32(dt), uint32(surfW), uint32(surfH))
	}

	b.mu.Lock()
	if b.dev == nil || b.closed {
		b.mu.Unlock()
		return
	}
	animUpdated := false
	var camX, camY, camZoom, logW, logH float64
	if b.camAnim.active && b.canvas2D != nil {
		elapsed := time.Since(b.camAnim.startTime)
		t := 1.0
		if b.camAnim.duration > 0 {
			t = float64(elapsed) / float64(b.camAnim.duration)
		}
		if t >= 1.0 {
			b.canvas2D.CamX = b.camAnim.targetX
			b.canvas2D.CamY = b.camAnim.targetY
			b.canvas2D.CamZoom = b.camAnim.targetZoom
			b.camAnim.active = false
		} else {
			ease := 1.0 - math.Pow(1.0-t, 3)
			b.canvas2D.CamX = b.camAnim.startX + (b.camAnim.targetX-b.camAnim.startX)*ease
			b.canvas2D.CamY = b.camAnim.startY + (b.camAnim.targetY-b.camAnim.startY)*ease
			b.canvas2D.CamZoom = b.camAnim.startZoom + (b.camAnim.targetZoom-b.camAnim.startZoom)*ease
		}
		camX, camY, camZoom = b.canvas2D.CamX, b.canvas2D.CamY, b.canvas2D.CamZoom
		logW, logH = b.logicalW, b.logicalH
		b.dirty = true
		animUpdated = true
	}
	ops := b.pendingOps
	b.pendingOps = nil
	computeQueue := b.pendingCompute
	b.pendingCompute = nil
	toClose := b.retiredBuffers[2]
	b.retiredBuffers[2] = b.retiredBuffers[1]
	b.retiredBuffers[1] = b.retiredBuffers[0]
	b.retiredBuffers[0] = nil
	dirty := b.dirty || len(ops) > 0 || len(computeQueue) > 0 || b.continuous
	b.dirty = b.camAnim.active || b.continuous
	b.mu.Unlock()

	for _, buf := range toClose {
		_ = buf.Close()
	}

	if animUpdated && b.uiHost != nil {
		b.uiHost.updateCamera(camX, camY, camZoom, logW, logH)
	}

	var releaseOps []pluginGPUPendingOp
	if len(ops) > 0 {
		var createOps []pluginGPUPendingOp
		for _, op := range ops {
			if op.Kind == gpuOpRelease {
				releaseOps = append(releaseOps, op)
			} else {
				createOps = append(createOps, op)
			}
		}
		if len(createOps) > 0 {
			b.applyPendingOps(dev, createOps)
		}
	}
	if len(computeQueue) > 0 {
		for _, batch := range computeQueue {
			b.executeComputeCommands(frame, batch)
		}
	}
	defer func() {
		if len(releaseOps) > 0 {
			b.applyPendingOps(dev, releaseOps)
		}
	}()
	if !dirty {
		return
	}

	b.mu.Lock()
	stage := b.stage
	cmds := b.commands
	canvas2D := b.snapshotCanvas2DLocked()
	canvas2DRes := b.canvas2DRes
	rawCapsules := b.rawCapsules
	rawCapsGen := b.rawCapsGen
	liveCapsules := b.liveCapsules
	liveCapsGen := b.liveCapsGen
	ring := b.uniformRing
	checkerPipe := b.checkerPipe
	layerPipeAlpha := b.layerPipeAlpha
	layerPipeAdd := b.layerPipeAdd
	layerPipeMul := b.layerPipeMul
	checkerBG := b.checkerBG
	layerUniformBG := b.layerUniformBG
	b.mu.Unlock()

	frameStart := time.Now()
	defer func() {
		elapsed := time.Since(frameStart)
		ns := elapsed.Nanoseconds()
		count := b.gpuFrames.Add(1)
		b.gpuFrameNs.Add(ns)
		b.lastGPUFrameNs.Store(ns)
		b.mu.Lock()
		host := b.telemetryHost
		pid := b.pluginID
		entry := b.entry
		b.mu.Unlock()
		if host != nil && pid != "" && (elapsed >= 4*time.Millisecond || count%60 == 1) {
			host.recordTelemetrySpan(plugin.ExecutionSpan{
				PluginID:   pid,
				Lane:       pid,
				Kind:       "gpu",
				Label:      "gpuFrame",
				Detail:     fmt.Sprintf("%s #%d %dx%d", entry, count, b.physW, b.physH),
				StartedAt:  frameStart,
				DurationMs: float64(elapsed.Microseconds()) / 1000.0,
			})
		}
	}()

	if canvas2D != nil && canvas2DRes != nil {
		b.gpuDrawCalls.Add(1)
		b.renderCanvas2D(frame, dev, ring, checkerBG, canvas2DRes, canvas2D, rawCapsules, rawCapsGen, liveCapsules, liveCapsGen)
		return
	}
	if len(cmds) > 0 {
		b.executeCommandBatch(frame, cmds)
		return
	}
	if stage == nil || ring == nil || checkerPipe == nil || layerPipeAlpha == nil {
		return
	}

	if surfW <= 0 || surfH <= 0 {
		return
	}
	vw := float32(surfW)
	vh := float32(surfH)

	pass := frame.BeginRenderPass(gpu.RenderPassDesc{
		ColorAttachments: []gpu.ColorAttachment{{
			LoadOp:     gpu.LoadClear,
			StoreOp:    gpu.StoreStore,
			ClearColor: stageClearColor(stage),
		}},
	})

	docW := stage.Width
	docH := stage.Height
	if docW <= 0 {
		docW = float64(vw)
	}
	if docH <= 0 {
		docH = float64(vh)
	}
	var originX, originY, drawW, drawH, scaleX, scaleY float64
	if b.ctrl != nil {
		st := b.ctrl.StateUntracked()
		rect := st.ImageRect()
		dpiX := 1.0
		dpiY := 1.0
		if st.StageWidth > 0 {
			dpiX = float64(surfW) / st.StageWidth
		}
		if st.StageHeight > 0 {
			dpiY = float64(surfH) / st.StageHeight
		}
		originX = float64(rect.Origin.X) * dpiX
		originY = float64(rect.Origin.Y) * dpiY
		drawW = float64(rect.Size.Width) * dpiX
		drawH = float64(rect.Size.Height) * dpiY
		scaleX = drawW / docW
		scaleY = drawH / docH
	} else {
		fitScale := math.Min(float64(vw)*0.94/docW, float64(vh)*0.94/docH)
		if fitScale <= 0 {
			fitScale = 1.0
		}
		scaleX = fitScale
		scaleY = fitScale
		drawW = docW * fitScale
		drawH = docH * fitScale
		originX = (float64(vw) - drawW) * 0.5
		originY = (float64(vh) - drawH) * 0.5
	}

	if stage.Checkerboard {
		var buf [64]byte
		putFloat32s(buf[:],
			vw, vh, 16, 0,
			float32(originX), float32(originY), float32(drawW), float32(drawH),
			0.22, 0.22, 0.24, 1.0,
			0.16, 0.16, 0.18, 1.0,
		)
		if _, off, err := ring.Write(buf[:]); err == nil {
			pass.SetPipeline(checkerPipe)
			pass.SetBindGroup(0, checkerBG, off)
			pass.Draw(6, 0)
		}
	}

	for _, layer := range stage.Layers {
		if !layer.Visible || layer.Opacity <= 0 || layer.Texture == 0 {
			continue
		}
		texBG := b.ensureStageTexBindGroup(dev, layer.Texture)
		if texBG == nil {
			continue
		}
		lx := originX + layer.X*scaleX
		ly := originY + layer.Y*scaleY
		lw := layer.Width * scaleX
		lh := layer.Height * scaleY
		var buf [48]byte
		putFloat32s(buf[:],
			vw, vh, 0, 0,
			float32(lx), float32(ly), float32(lw), float32(lh),
			float32(layer.Opacity), 0, 0, 0,
		)
		_, off, err := ring.Write(buf[:])
		if err != nil {
			continue
		}
		pipe := layerPipeAlpha
		switch strings.ToLower(layer.Blend) {
		case "additive", "screen":
			pipe = layerPipeAdd
		case "multiply":
			pipe = layerPipeMul
		}
		pass.SetPipeline(pipe)
		pass.SetBindGroup(0, layerUniformBG, off)
		pass.SetBindGroup(1, texBG)
		pass.Draw(6, 0)
	}

	pass.End()
}

func (b *pluginGPUBridge) applyPendingOps(dev *gpu.Device, ops []pluginGPUPendingOp) {
	for _, op := range ops {
		switch op.Kind {
		case gpuOpCreateBuffer:
			buf, err := dev.CreateBuffer(b.cx, gpu.BufferDesc{
				Usage:    op.Usage,
				Size:     op.Size,
				Data:     op.Bytes,
				Retained: true,
			})
			if err == nil {
				b.mu.Lock()
				b.buffers[op.Handle] = buf
				bufSize := int64(op.Size)
				if int64(len(op.Bytes)) > bufSize {
					bufSize = int64(len(op.Bytes))
				}
				b.bufferBytes[op.Handle] = bufSize
				b.mu.Unlock()
			}
		case gpuOpWriteBuffer:
			b.mu.Lock()
			buf := b.buffers[op.Handle]
			b.mu.Unlock()
			if buf != nil {
				dev.WriteBuffer(buf, op.Offset, op.Bytes)
			}
		case gpuOpCreateTexture:
			mipLevels := uint32(1)
			var mips []*image.RGBA
			if op.RGBA != nil && op.Mipmaps {
				mips = gpu.GenerateMipChainRGBA(op.RGBA, gpu.MaxMipLevels(op.Width, op.Height))
				mipLevels = uint32(len(mips))
			}
			tex, err := dev.CreateTexture(b.cx, gpu.TextureDesc{
				Dimension: gpu.Dim2D,
				Width:     op.Width,
				Height:    op.Height,
				MipLevels: mipLevels,
				Format:    gpu.FormatRGBA8Unorm,
				Usage:     gpu.TextureSampled | gpu.TextureCopyDst,
				Retained:  true,
			})
			if err == nil {
				if len(mips) > 0 {
					for lvl, img := range mips {
						dev.WriteTextureRGBA(tex, uint32(lvl), 0, img)
					}
				} else if op.RGBA != nil {
					dev.WriteTextureRGBA(tex, 0, 0, op.RGBA)
				}
				b.mu.Lock()
				b.textures[op.Handle] = tex
				texSize := int64(op.Width) * int64(op.Height) * 4
				if len(mips) > 1 {
					texSize = texSize * 4 / 3
				}
				b.textureBytes[op.Handle] = texSize
				delete(b.texBindCache, op.Handle)
				b.mu.Unlock()
			}
		case gpuOpCreateSampler:
			samp, err := dev.CreateSampler(b.cx, gpu.SamplerDesc{
				MinFilter: op.Filter,
				MagFilter: op.Filter,
				AddressU:  op.Address,
				AddressV:  op.Address,
				Retained:  true,
			})
			if err == nil {
				b.mu.Lock()
				b.samplers[op.Handle] = samp
				b.mu.Unlock()
			}
		case gpuOpCreatePipeline:
			blend := parseBlendState(op.Blend)
			var depth *gpu.DepthStencilState
			if op.HasDepth || op.DepthTest || op.DepthWrite {
				cmp := op.DepthCompare
				if cmp == 0 {
					if op.DepthTest {
						cmp = gpu.CompareLessEqual
					} else {
						cmp = gpu.CompareAlways
					}
				}
				depth = &gpu.DepthStencilState{
					Format:       gpu.FormatDepth24Plus,
					DepthWrite:   op.DepthWrite,
					DepthCompare: cmp,
				}
			}
			var layouts []*gpu.BindGroupLayout
			if len(op.BindGroupLayouts) > 0 {
				layouts = make([]*gpu.BindGroupLayout, 0, len(op.BindGroupLayouts))
				failed := false
				for _, groupEntries := range op.BindGroupLayouts {
					l, lErr := dev.CreateBindGroupLayout(b.cx, groupEntries)
					if lErr != nil {
						failed = true
						break
					}
					layouts = append(layouts, l)
				}
				if failed {
					continue
				}
			}
			pipe, err := dev.CreatePipeline(b.cx, gpu.PipelineDesc{
				Vertex:        gpu.ShaderStage{Module: op.Shader, EntryPoint: op.VertEntry},
				Fragment:      gpu.ShaderStage{Module: op.Shader, EntryPoint: op.FragEntry},
				Layouts:       layouts,
				VertexBuffers: op.VertexBuffers,
				Primitive: gpu.PrimitiveState{
					Topology: op.Topology,
					CullMode: op.Cull,
				},
				DepthStencil: depth,
				Targets: []gpu.ColorTargetState{{
					Format:    dev.SurfaceFormat(),
					Blend:     blend,
					WriteMask: gpu.ColorWriteAll,
				}},
				SampleCount: dev.SurfaceSampleCount(),
				Retained:    true,
			})
			if err == nil {
				b.mu.Lock()
				b.pipelines[op.Handle] = pipe
				if len(layouts) > 0 {
					b.pipeLayouts[op.Handle] = layouts
				}
				b.mu.Unlock()
			} else {
				core.RecordLog("error", "gpu", "CreatePipeline failed", err.Error(), 0)
			}
		case gpuOpCreateComputePipeline:
			var layouts []*gpu.BindGroupLayout
			if len(op.BindGroupLayouts) > 0 {
				layouts = make([]*gpu.BindGroupLayout, 0, len(op.BindGroupLayouts))
				failed := false
				for _, groupEntries := range op.BindGroupLayouts {
					l, lErr := dev.CreateBindGroupLayout(b.cx, groupEntries)
					if lErr != nil {
						core.RecordLog("error", "gpu", "CreateBindGroupLayout(compute) failed", lErr.Error(), 0)
						failed = true
						break
					}
					layouts = append(layouts, l)
				}
				if failed {
					continue
				}
			}
			cp, err := dev.CreateComputePipeline(b.cx, gpu.ComputePipelineDesc{
				Compute:  gpu.ShaderStage{Module: op.Shader, EntryPoint: op.ComputeEntry},
				Layouts:  layouts,
				Retained: true,
			})
			if err == nil {
				b.mu.Lock()
				b.computePipelines[op.Handle] = cp
				if len(layouts) > 0 {
					b.pipeLayouts[op.Handle] = layouts
				}
				b.mu.Unlock()
			} else {
				core.RecordLog("error", "gpu", "CreateComputePipeline failed", err.Error(), 0)
			}
		case gpuOpCreateBindGroup:
			layoutEntries := make([]gpu.BindGroupLayoutEntry, 0, len(op.Entries))
			bgEntries := make([]gpu.BindGroupEntry, 0, len(op.Entries))
			var pipeLayout *gpu.BindGroupLayout
			b.mu.Lock()
			if layouts := b.pipeLayouts[op.PipelineID]; int(op.GroupIndex) < len(layouts) {
				pipeLayout = layouts[op.GroupIndex]
			}
			for _, e := range op.Entries {
				switch {
				case e.Buffer != 0:
					if buf := b.buffers[e.Buffer]; buf != nil {
						layoutEntries = append(layoutEntries, gpu.BindGroupLayoutEntry{
							Binding:    e.Binding,
							Visibility: gpu.StageVertex | gpu.StageFragment,
							Type:       gpu.BindingUniform,
						})
						bgEntries = append(bgEntries, gpu.BindGroupEntry{
							Binding: e.Binding,
							Buffer:  buf,
							Offset:  e.Offset,
							Size:    e.Size,
						})
					}
				case e.Texture != 0:
					if tex := b.textures[e.Texture]; tex != nil {
						layoutEntries = append(layoutEntries, gpu.BindGroupLayoutEntry{
							Binding:    e.Binding,
							Visibility: gpu.StageFragment,
							Type:       gpu.BindingTexture,
						})
						bgEntries = append(bgEntries, gpu.BindGroupEntry{Binding: e.Binding, Texture: tex})
					}
				case e.Sampler != 0:
					if samp := b.samplers[e.Sampler]; samp != nil {
						layoutEntries = append(layoutEntries, gpu.BindGroupLayoutEntry{
							Binding:    e.Binding,
							Visibility: gpu.StageFragment,
							Type:       gpu.BindingSampler,
						})
						bgEntries = append(bgEntries, gpu.BindGroupEntry{Binding: e.Binding, Sampler: samp})
					}
				}
			}
			b.mu.Unlock()
			if len(bgEntries) == 0 {
				continue
			}
			layout := pipeLayout
			if layout == nil {
				var lErr error
				layout, lErr = dev.CreateBindGroupLayout(b.cx, layoutEntries)
				if lErr != nil {
					continue
				}
			}
			bg, err := dev.CreateBindGroup(b.cx, layout, bgEntries)
			if err == nil {
				b.mu.Lock()
				b.bindGroups[op.Handle] = bg
				b.mu.Unlock()
			} else {
				core.RecordLog("error", "gpu", "CreateBindGroup failed", err.Error(), 0)
			}
		case gpuOpRelease:
			b.mu.Lock()
			if buf := b.buffers[op.Handle]; buf != nil {
				b.retiredBuffers[0] = append(b.retiredBuffers[0], buf)
			}
			delete(b.shaders, op.Handle)
			delete(b.buffers, op.Handle)
			delete(b.bufferBytes, op.Handle)
			delete(b.textures, op.Handle)
			delete(b.textureBytes, op.Handle)
			delete(b.texBindCache, op.Handle)
			delete(b.samplers, op.Handle)
			delete(b.pipelines, op.Handle)
			delete(b.computePipelines, op.Handle)
			delete(b.pipeLayouts, op.Handle)
			delete(b.bindGroups, op.Handle)
			b.mu.Unlock()
		}
	}
}

func (b *pluginGPUBridge) ensureStageTexBindGroup(dev *gpu.Device, texHandle uint32) *gpu.BindGroup {
	b.mu.Lock()
	if cached := b.texBindCache[texHandle]; cached != nil {
		b.mu.Unlock()
		return cached
	}
	tex := b.textures[texHandle]
	texBGL := b.texBGL
	samp := b.defaultSampler
	b.mu.Unlock()
	if tex == nil || texBGL == nil || samp == nil {
		return nil
	}
	bg, err := dev.CreateBindGroup(b.cx, texBGL, []gpu.BindGroupEntry{
		{Binding: 0, Texture: tex},
		{Binding: 1, Sampler: samp},
	})
	if err != nil {
		return nil
	}
	b.mu.Lock()
	b.texBindCache[texHandle] = bg
	b.mu.Unlock()
	return bg
}

func (b *pluginGPUBridge) executeComputeCommands(frame *gpu.Frame, cmds []pluginGPUCommand) {
	if len(cmds) == 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	var pass *gpu.ComputePass
	for _, cmd := range cmds {
		switch cmd.Op {
		case "computePass":
			if pass != nil {
				pass.End()
				pass = nil
			}
		case "setComputePipeline":
			if pass == nil {
				pass = frame.BeginComputePass()
			}
			if p := b.computePipelines[cmd.Pipeline]; p != nil {
				pass.SetPipeline(p)
			}
		case "setBindGroup":
			if pass != nil {
				if bg := b.bindGroups[cmd.Group]; bg != nil {
					pass.SetBindGroup(cmd.Index, bg, cmd.DynamicOffsets...)
				}
			}
		case "dispatch":
			if pass == nil {
				pass = frame.BeginComputePass()
			}
			x, y, z := cmd.X, cmd.Y, cmd.Z
			if x == 0 {
				x = 1
			}
			if y == 0 {
				y = 1
			}
			if z == 0 {
				z = 1
			}
			_ = pass.Dispatch(x, y, z)
			b.gpuDrawCalls.Add(1)
		}
	}
	if pass != nil {
		pass.End()
	}
}

func (b *pluginGPUBridge) executeCommandBatch(frame *gpu.Frame, cmds []pluginGPUCommand) {
	renderStart := len(cmds)
	hasCompute := false
	for i, cmd := range cmds {
		if cmd.Op == "computePass" || cmd.Op == "setComputePipeline" || cmd.Op == "dispatch" {
			hasCompute = true
			continue
		}
		if cmd.Op == "clear" || cmd.Op == "setPipeline" || cmd.Op == "setVertexBuffer" || cmd.Op == "setIndexBuffer" || cmd.Op == "draw" || cmd.Op == "drawIndexed" {
			renderStart = i
			break
		}
	}
	if hasCompute {
		b.executeComputeCommands(frame, cmds[:renderStart])
		cmds = cmds[renderStart:]
		if len(cmds) == 0 {
			return
		}
	} else if renderStart == len(cmds) {
		return
	}
	clearColor := nsgocore.RGBA(0x000000, 0)
	useDepth := false
	clearDepth := float32(1.0)
	for _, cmd := range cmds {
		if cmd.Op == "clear" {
			clearColor = float4ToColor(cmd.Color)
			useDepth = cmd.UseDepth
			if cmd.UseDepth {
				clearDepth = cmd.ClearDepth
			}
			break
		}
	}
	passDesc := gpu.RenderPassDesc{
		ColorAttachments: []gpu.ColorAttachment{{
			LoadOp:     gpu.LoadClear,
			StoreOp:    gpu.StoreStore,
			ClearColor: clearColor,
		}},
	}
	if useDepth {
		passDesc.DepthStencil = &gpu.DepthStencilAttachment{
			DepthLoadOp:  gpu.LoadClear,
			DepthStoreOp: gpu.StoreStore,
			ClearDepth:   clearDepth,
		}
	}
	pass := frame.BeginRenderPass(passDesc)
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, cmd := range cmds {
		switch cmd.Op {
		case "setPipeline":
			if p := b.pipelines[cmd.Pipeline]; p != nil {
				pass.SetPipeline(p)
			}
		case "setBindGroup":
			if bg := b.bindGroups[cmd.Group]; bg != nil {
				pass.SetBindGroup(cmd.Index, bg, cmd.DynamicOffsets...)
			}
		case "setVertexBuffer":
			if buf := b.buffers[cmd.Buffer]; buf != nil {
				pass.SetVertexBuffer(cmd.Slot, buf, 0)
			}
		case "setIndexBuffer":
			if buf := b.buffers[cmd.Buffer]; buf != nil {
				pass.SetIndexBuffer(buf, cmd.IndexFormat, 0)
			}
		case "draw":
			if cmd.InstanceCount > 1 {
				pass.DrawInstanced(cmd.VertexCount, cmd.InstanceCount, cmd.FirstVertex, 0)
			} else {
				pass.Draw(cmd.VertexCount, cmd.FirstVertex)
			}
			b.gpuDrawCalls.Add(1)
		case "drawIndexed":
			if cmd.InstanceCount > 1 {
				pass.DrawIndexedInstanced(cmd.IndexCount, cmd.InstanceCount, cmd.FirstIndex, 0, 0)
			} else {
				pass.DrawIndexed(cmd.IndexCount, cmd.FirstIndex, 0)
			}
			b.gpuDrawCalls.Add(1)
		}
	}
	pass.End()
}

func renderNativePluginPreview(cx *nsgocore.Scope, host *Host, ws *Workspace, ctrl *preview.Controller, pl *plugin.Plugin, item core.Item, thumbPath string) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	statusText := nsgocore.NewSignal(cx, "")
	var postUI func(func())
	if host != nil {
		postUI = host.Post
	}
	bridge := newPluginGPUBridge(cx, ctrl, postUI, item)
	if pl != nil {
		bridge.setTelemetry(host, pl.Manifest.ID, pl.Manifest.Preview.NativeEntry)
		if host != nil {
			bridge.uiHost.setPersist(host.pluginHost, pl)
		}
	}

	if ws != nil {
		ws.SetPreviewPluginUI(&previewPluginInspectorSlot{
			FallbackTitle: pl.Manifest.Name,
			Host:          bridge.uiHost,
		})
		cx.Cleanup(func() {
			ws.ClearPreviewPluginUI(bridge.uiHost)
		})
	}

	if ctrl != nil {
		initSt := ctrl.StateUntracked()
		bridge.setLogicalSize(initSt.StageWidth, initSt.StageHeight)
		unsub := ctrl.Subscribe(func(st preview.ViewportState) {
			bridge.setLogicalSize(st.StageWidth, st.StageHeight)
			bridge.markDirty()
			bridge.dispatchEvent(map[string]any{
				"type":   "viewport",
				"width":  st.StageWidth,
				"height": st.StageHeight,
				"zoom":   st.Zoom,
			})
		})
		unsubInput := ctrl.SetInputHandler(bridge.buildInputHandler())
		cx.Cleanup(func() {
			unsubInput()
			unsub()
		})
	}

	var appStateMu sync.RWMutex
	cachedAppState := buildPluginAppState(cx, host, ws, false)
	getCachedAppState := func() map[string]any {
		appStateMu.RLock()
		src := cachedAppState
		appStateMu.RUnlock()
		out := make(map[string]any, len(src))
		for k, v := range src {
			out[k] = v
		}
		return out
	}
	cx.Effect(func() {
		st := buildPluginAppState(cx, host, ws, true)
		appStateMu.Lock()
		cachedAppState = st
		appStateMu.Unlock()
		bridge.dispatchEvent(map[string]any{
			"type":  "appStateChanged",
			"state": st,
		})
	})

	if plugin.IsWasmEntry(pl, pl.Manifest.Preview.NativeEntry) {
		wasmSess, err := host.pluginHost.StartWasmNativeSession(plugin.WasmNativeSessionOptions{
			Plugin: pl,
			Entry:  pl.Manifest.Preview.NativeEntry,
			Item:   item,
			OnSetRGBA: func(raw []byte, width, height int) error {
				if width <= 0 || height <= 0 || len(raw) < width*height*4 {
					return errors.New("invalid rgba buffer")
				}
				rgba := &image.RGBA{
					Pix:    raw[:width*height*4],
					Stride: width * 4,
					Rect:   image.Rect(0, 0, width, height),
				}
				bridge.postUI(func() {
					bridge.scene3DActive.Set(false)
					bridge.uiHost.stageSig.Set(nil)
					bridge.frameHost.SetRGBA(rgba)
				})
				return nil
			},
			OnSetImage: func(raw []byte) error {
				if len(raw) == 0 {
					return errors.New("empty image bytes")
				}
				img, _, err := image.Decode(bytes.NewReader(raw))
				if err != nil {
					return err
				}
				rgba := imageToRGBA(img)
				if rgba == nil {
					return errors.New("decoded image is empty")
				}
				bridge.postUI(func() {
					bridge.scene3DActive.Set(false)
					bridge.uiHost.stageSig.Set(nil)
					bridge.frameHost.SetRGBA(rgba)
				})
				return nil
			},
			OnSetThumbFallback: func() error {
				tp := strings.TrimSpace(thumbPath)
				if tp == "" {
					return errors.New("thumbnail unavailable")
				}
				if _, err := os.Stat(tp); err != nil {
					return err
				}
				bridge.postUI(func() {
					bridge.scene3DActive.Set(false)
					bridge.uiHost.stageSig.Set(nil)
					bridge.frameHost.SetFile(tp, "", item.Width, item.Height)
				})
				return nil
			},
			OnScene3DTransforms: func(raw []byte) error {
				if bridge != nil && bridge.scene3d != nil {
					return bridge.scene3d.SetNodeTransformsBinary(raw)
				}
				return nil
			},
			OnScene3DCamera: func(pos, target [3]float64, fov float64) error {
				if bridge != nil && bridge.scene3d != nil {
					bridge.scene3d.SetCamera(pos, target, fov)
				}
				return nil
			},
			OnScene3DColors: func(raw []byte) error {
				if bridge != nil && bridge.scene3d != nil {
					return bridge.scene3d.SetNodeColorsBinary(raw)
				}
				return nil
			},
			OnScene3DScene: func(scene *plugin.Scene3DData) error {
				if bridge == nil || bridge.scene3d == nil {
					return errors.New("scene3d unavailable")
				}
				bridge.scene3d.SetScene(scene)
				bridge.postUI(func() {
					bridge.uiHost.stageSig.Set(nil)
					bridge.frameHost.Clear()
					bridge.scene3DActive.Set(true)
				})
				return nil
			},
			OnGPUCreateBuffer: func(usage uint32, size uint64, data []byte) uint32 {
				return bridge.createBufferRaw(parseBufferUsageCode(usage), size, data)
			},
			OnGPUWriteBuffer: func(handle uint32, offset uint64, data []byte) error {
				bridge.writeBufferRaw(handle, offset, data)
				return nil
			},
			ExtraHostCall: makePreviewWasmHostCall(bridge, item, thumbPath, statusText, getCachedAppState),
			OnError: func(err error) {
				if err != nil {
					msg := err.Error()
					bridge.postUI(func() {
						statusText.Set(msg)
					})
				}
			},
			OnClose: func() {
				bridge.closeResources()
			},
		})
		if err != nil {
			statusText.Set(err.Error())
		} else {
			bridge.setWasmSession(wasmSess)
			bridge.SetFrameCallback(func(dt float32, w, h uint32) {
				wasmSess.DispatchFrame(dt, w, h)
			})
			if bridge.scene3d != nil {
				bridge.scene3d.SetFrameCallback(func(dt float32, w, h uint32) {
					wasmSess.DispatchFrame(dt, w, h)
				})
			}
			cx.Cleanup(func() {
				bridge.SetContinuous(false)
				bridge.SetFrameCallback(nil)
				if bridge.scene3d != nil {
					bridge.scene3d.SetContinuous(false)
					bridge.scene3d.SetFrameCallback(nil)
				}
				wasmSess.Close()
			})
		}
	} else {
		sess, err := host.pluginHost.StartNativeSession(plugin.NativeSessionOptions{
			Plugin:    pl,
			Entry:     pl.Manifest.Preview.NativeEntry,
			Item:      item,
			ThumbPath: thumbPath,
			Bindings:  bridge.installBindings,
			OnStatus: func(text string) {
				bridge.postUI(func() {
					statusText.Set(text)
				})
			},
			OnError: func(err error) {
				if err != nil {
					msg := err.Error()
					bridge.postUI(func() {
						statusText.Set(msg)
					})
				}
			},
			OnClose: func() {
				bridge.closeResources()
			},
		})
		if err != nil {
			statusText.Set(err.Error())
		} else {
			bridge.setSession(sess)
			cx.Cleanup(func() {
				sess.Close()
			})
		}
	}

	contentLayer := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if bridge.uiHost.HasStage() {
			return nsgocore.View{
				Style: nsgocore.Style{
					Position:      nsgocore.Absolute,
					Left:          nsgocore.Pt(0),
					Top:           nsgocore.Pt(0),
					Right:         nsgocore.Pt(0),
					Bottom:        nsgocore.Pt(0),
					PointerEvents: nsgocore.PointerEventsAuto,
				},
				Children: []nsgocore.Node{bridge.uiHost.RenderStage(cx)},
			}
		}
		if bridge.scene3DActive.Get() {
			return gpu.View(cx, gpu.ViewProps{
				TestID:          "preview-plugin-gpu-3d",
				DepthFormat:     gpu.FormatDepth24Plus,
				SampleCount:     4,
				RetainResources: true,
				FramesInFlight:  2,
				Style: nsgocore.Style{
					Position:      nsgocore.Absolute,
					Left:          nsgocore.Pt(0),
					Top:           nsgocore.Pt(0),
					Right:         nsgocore.Pt(0),
					Bottom:        nsgocore.Pt(0),
					PointerEvents: nsgocore.PointerEventsNone,
				},
				OnReady:      bridge.scene3d.OnReady,
				OnResize:     bridge.scene3d.OnResize,
				OnDeviceLost: bridge.scene3d.OnDeviceLost,
				OnFrame:      bridge.scene3d.OnFrame,
			})
		}
		if bridge.frameHost.HasFrame() {
			return bridge.frameHost.Render(func(err error) {
				if err != nil {
					statusText.Set(err.Error())
				}
			})
		}
		return gpu.View(cx, gpu.ViewProps{
			TestID:          "preview-plugin-gpu",
			DepthFormat:     gpu.FormatDepth24Plus,
			SampleCount:     4,
			RetainResources: true,
			FramesInFlight:  2,
			Style: nsgocore.Style{
				Position:      nsgocore.Absolute,
				Left:          nsgocore.Pt(0),
				Top:           nsgocore.Pt(0),
				Right:         nsgocore.Pt(0),
				Bottom:        nsgocore.Pt(0),
				PointerEvents: nsgocore.PointerEventsNone,
			},
			OnReady:      bridge.OnReady,
			OnResize:     bridge.OnResize,
			OnDeviceLost: bridge.OnDeviceLost,
			OnFrame:      bridge.OnFrame,
		})
	})

	statusOverlay := nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
		msg := strings.TrimSpace(statusText.Get())
		if msg == "" {
			return nil
		}
		return nsgocore.View{
			TestID: "preview-plugin-gpu-status",
			Style: nsgocore.Style{
				Position:       nsgocore.Absolute,
				Left:           nsgocore.Pt(0),
				Top:            nsgocore.Pt(0),
				Right:          nsgocore.Pt(0),
				Bottom:         nsgocore.Pt(0),
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				PointerEvents:  nsgocore.PointerEventsNone,
			},
			Children: []nsgocore.Node{
				appui.Text(msg, 12, ui.Medium, colors.Muted),
			},
		}
	})

	return nsgocore.View{
		TestID: "preview-plugin-native",
		Style: nsgocore.Style{
			Position: nsgocore.Relative,
			FlexGrow: 1,
			Width:    nsgocore.Pct(100),
			Height:   nsgocore.Pct(100),
		},
		StyleFunc: func() nsgocore.Style {
			if bridge.uiHost.HasStage() {
				return nsgocore.Style{PointerEvents: nsgocore.PointerEventsAuto}
			}
			return nsgocore.Style{PointerEvents: nsgocore.PointerEventsNone}
		},
		Children: []nsgocore.Node{
			contentLayer,
			statusOverlay,
		},
	}
}

func makePreviewWasmHostCall(
	bridge *pluginGPUBridge,
	item core.Item,
	thumbPath string,
	statusText *nsgocore.Signal[string],
	getAppState func() map[string]any,
) func(method string, args map[string]any) (any, error) {
	return func(method string, args map[string]any) (any, error) {
		switch method {
		case "assets.readBytes":
			localPath, cleanup, err := materializeAssetFile(item.FilePath, itemExtension(item))
			if err != nil {
				return nil, err
			}
			if cleanup != nil {
				defer cleanup()
			}
			raw, err := os.ReadFile(localPath)
			if err != nil {
				return nil, err
			}
			return base64.StdEncoding.EncodeToString(raw), nil

		case "assets.readText":
			localPath, cleanup, err := materializeAssetFile(item.FilePath, itemExtension(item))
			if err != nil {
				return nil, err
			}
			if cleanup != nil {
				defer cleanup()
			}
			raw, err := os.ReadFile(localPath)
			if err != nil {
				return nil, err
			}
			return string(raw), nil

		case "assets.readThumbBytes":
			tp := strings.TrimSpace(thumbPath)
			if tp == "" {
				return "", nil
			}
			raw, err := os.ReadFile(tp)
			if err != nil {
				return "", nil
			}
			return base64.StdEncoding.EncodeToString(raw), nil

		case "assets.decodeRGBA":
			maxEdge := int(numVal(args["maxEdge"]))
			if maxEdge <= 0 {
				maxEdge = 256
			} else if maxEdge < 16 {
				maxEdge = 16
			} else if maxEdge > 512 {
				maxEdge = 512
			}
			rgba := decodeCurrentItemRGBA(item, thumbPath, maxEdge)
			if rgba == nil {
				return nil, errors.New("unable to decode current item image")
			}
			w := rgba.Bounds().Dx()
			h := rgba.Bounds().Dy()
			return map[string]any{
				"width":  w,
				"height": h,
				"rgba":   base64.StdEncoding.EncodeToString(rgba.Pix[:w*h*4]),
			}, nil

		case "viewport.setRGBA":
			w := int(numVal(args["width"]))
			h := int(numVal(args["height"]))
			b64 := strVal(args["rgba"])
			if w <= 0 || h <= 0 || b64 == "" {
				return nil, errors.New("viewport.setRGBA requires width, height, and rgba")
			}
			pix, err := base64.StdEncoding.DecodeString(b64)
			if err != nil || len(pix) < w*h*4 {
				return nil, errors.New("invalid rgba bytes")
			}
			rgba := &image.RGBA{
				Pix:    pix[:w*h*4],
				Stride: w * 4,
				Rect:   image.Rect(0, 0, w, h),
			}
			bridge.postUI(func() {
				bridge.scene3DActive.Set(false)
				bridge.uiHost.stageSig.Set(nil)
				bridge.frameHost.SetRGBA(rgba)
			})
			return map[string]any{"width": w, "height": h}, nil

		case "viewport.setImage":
			b64 := strVal(args["base64"])
			if b64 == "" {
				b64 = strVal(args["data"])
			}
			if b64 == "" {
				return nil, errors.New("viewport.setImage requires base64 data")
			}
			raw, err := base64.StdEncoding.DecodeString(b64)
			if err != nil {
				return nil, err
			}
			img, _, err := image.Decode(bytes.NewReader(raw))
			if err != nil {
				return nil, err
			}
			rgba := imageToRGBA(img)
			if rgba == nil {
				return nil, errors.New("decoded image is empty")
			}
			w, h := rgba.Bounds().Dx(), rgba.Bounds().Dy()
			bridge.postUI(func() {
				bridge.scene3DActive.Set(false)
				bridge.uiHost.stageSig.Set(nil)
				bridge.frameHost.SetRGBA(rgba)
			})
			return map[string]any{"width": w, "height": h}, nil

		case "viewport.setFile":
			path := strings.TrimSpace(strVal(args["path"]))
			tp := strings.TrimSpace(strVal(args["thumbPath"]))
			w := int(numVal(args["width"]))
			h := int(numVal(args["height"]))
			bridge.postUI(func() {
				bridge.scene3DActive.Set(false)
				bridge.uiHost.stageSig.Set(nil)
				bridge.frameHost.SetFile(path, tp, w, h)
			})
			return map[string]any{"ok": true}, nil

		case "viewport.setThumb":
			tp := strings.TrimSpace(thumbPath)
			if tp == "" {
				return nil, errors.New("thumbnail unavailable")
			}
			bridge.postUI(func() {
				bridge.scene3DActive.Set(false)
				bridge.uiHost.stageSig.Set(nil)
				bridge.frameHost.SetFile(tp, "", item.Width, item.Height)
			})
			return map[string]any{"ok": true}, nil

		case "viewport.clear":
			bridge.postUI(func() {
				bridge.frameHost.Clear()
			})
			return map[string]any{"ok": true}, nil

		case "viewport.setNaturalSize":
			w := numVal(args["width"])
			h := numVal(args["height"])
			if bridge.ctrl != nil && w > 0 && h > 0 {
				bridge.postUI(func() {
					bridge.ctrl.SetNaturalSize(w, h)
				})
			}
			return map[string]any{"ok": true}, nil

		case "viewport.reset":
			bridge.ResetViewport()
			return map[string]any{"ok": true}, nil

		case "viewport.zoomTo":
			z := numVal(args["zoom"])
			if bridge.ctrl != nil && z > 0 {
				bridge.postUI(func() {
					bridge.ctrl.SetZoom(z)
				})
			}
			return map[string]any{"ok": true}, nil

		case "viewport.state":
			var st preview.ViewportState
			if bridge.ctrl != nil {
				st = bridge.ctrl.StateUntracked()
			}
			return map[string]any{
				"stageWidth":    st.StageWidth,
				"stageHeight":   st.StageHeight,
				"naturalWidth":  st.NaturalWidth,
				"naturalHeight": st.NaturalHeight,
				"zoom":          st.Zoom,
				"offsetX":       st.OffsetX,
				"offsetY":       st.OffsetY,
				"rotation":      st.Rotation,
			}, nil

		case "scene3d.setScene":
			sceneRaw := args["scene"]
			if sceneRaw == nil {
				sceneRaw = args
			}
			scene, err := plugin.DecodeScene3DData(sceneRaw)
			if err != nil {
				return nil, err
			}
			bridge.scene3d.SetScene(scene)
			bridge.postUI(func() {
				bridge.uiHost.stageSig.Set(nil)
				bridge.frameHost.Clear()
				bridge.scene3DActive.Set(true)
			})
			return map[string]any{
				"meshCount":     scene.MeshCount,
				"vertexCount":   scene.VertexCount,
				"triangleCount": scene.TriangleCount,
				"materialCount": scene.MaterialCount,
			}, nil

		case "scene3d.setOptions":
			var grid, wire, auto *bool
			if v, ok := args["grid"].(bool); ok {
				vb := v
				grid = &vb
			}
			if v, ok := args["wireframe"].(bool); ok {
				vb := v
				wire = &vb
			}
			if v, ok := args["autoRotate"].(bool); ok {
				vb := v
				auto = &vb
			}
			bridge.scene3d.SetOptions(grid, wire, auto)
			return map[string]any{"ok": true}, nil

		case "scene3d.resetCamera":
			bridge.scene3d.ResetCamera()
			return map[string]any{"ok": true}, nil

		case "ui.render":
			nodeRaw := args["node"]
			if nodeRaw == nil && strVal(args["type"]) != "" {
				nodeRaw = args
			}
			if nodeRaw != nil {
				if parsed, ok := parsePluginUINode(nodeRaw); ok {
					bridge.uiHost.setRoot(&parsed)
					return map[string]any{"ok": true}, nil
				}
			}
			bridge.uiHost.setRoot(nil)
			return map[string]any{"ok": true}, nil

		case "ui.clear":
			bridge.uiHost.setRoot(nil)
			return map[string]any{"ok": true}, nil

		case "ui.renderStage":
			nodeRaw := args["node"]
			if nodeRaw == nil && strVal(args["type"]) != "" {
				nodeRaw = args
			}
			if nodeRaw != nil {
				if parsed, ok := parsePluginUINode(nodeRaw); ok {
					bridge.postUI(func() {
						bridge.scene3DActive.Set(false)
						bridge.frameHost.Clear()
						bridge.uiHost.stageSig.Set(&parsed)
					})
					return map[string]any{"ok": true}, nil
				}
			}
			bridge.postUI(func() {
				bridge.uiHost.stageSig.Set(nil)
			})
			return map[string]any{"ok": true}, nil

		case "ui.clearStage":
			bridge.postUI(func() {
				bridge.uiHost.stageSig.Set(nil)
			})
			return map[string]any{"ok": true}, nil

		case "status.set":
			text := strVal(args["text"])
			bridge.postUI(func() {
				statusText.Set(text)
			})
			return map[string]any{"ok": true}, nil

		case "frame.setContinuous":
			enabled, _ := args["enabled"].(bool)
			bridge.SetContinuous(enabled)
			if bridge.scene3d != nil {
				bridge.scene3d.SetContinuous(enabled)
			}
			return map[string]any{"ok": true}, nil

		case "input.setInteractive":
			enabled, _ := args["enabled"].(bool)
			bridge.SetCustomInteractive(enabled)
			return map[string]any{"ok": true}, nil

		case "ui.viewportSize":
			bridge.mu.Lock()
			w, h := bridge.logicalW, bridge.logicalH
			bridge.mu.Unlock()
			if (w <= 0 || h <= 0) && bridge.ctrl != nil {
				st := bridge.ctrl.StateUntracked()
				w, h = st.StageWidth, st.StageHeight
			}
			if w <= 0 {
				w = 800
			}
			if h <= 0 {
				h = 560
			}
			return map[string]any{"width": w, "height": h}, nil

		case "app.getState":
			if getAppState != nil {
				return getAppState(), nil
			}
			return map[string]any{}, nil

		case "gpu.createShader":
			wgsl := strVal(args["wgsl"])
			id, err := bridge.createShader(wgsl)
			if err != nil {
				return nil, err
			}
			return int64(id), nil

		case "gpu.createBuffer":
			usage := parseBufferUsage(strVal(args["usage"]))
			size := uint64(max(0, int64(numVal(args["size"]))))
			var data []byte
			if b64 := strVal(args["dataBase64"]); b64 != "" {
				decoded, err := base64.StdEncoding.DecodeString(b64)
				if err != nil {
					return nil, err
				}
				data = decoded
			}
			id := bridge.createBufferRaw(usage, size, data)
			if id == 0 {
				return nil, errors.New("gpu.createBuffer requires non-zero size or data")
			}
			return int64(id), nil

		case "gpu.writeBuffer":
			handle := uint32(max(0, int64(numVal(args["buffer"]))))
			offset := uint64(max(0, int64(numVal(args["offset"]))))
			b64 := strVal(args["dataBase64"])
			if handle == 0 || b64 == "" {
				return map[string]any{"ok": false}, nil
			}
			data, err := base64.StdEncoding.DecodeString(b64)
			if err != nil {
				return nil, err
			}
			bridge.writeBufferRaw(handle, offset, data)
			return map[string]any{"ok": true}, nil

		case "gpu.createTexture":
			w := uint32(max(1, int64(numVal(args["width"]))))
			h := uint32(max(1, int64(numVal(args["height"]))))
			mips, _ := args["mipmaps"].(bool)
			var pix []byte
			if b64 := strVal(args["rgba"]); b64 != "" {
				decoded, err := base64.StdEncoding.DecodeString(b64)
				if err != nil {
					return nil, err
				}
				pix = decoded
			}
			id := bridge.createTextureRGBA(w, h, mips, pix)
			return int64(id), nil

		case "gpu.loadCurrentItemTexture":
			mips := true
			if v, ok := args["mipmaps"].(bool); ok {
				mips = v
			}
			maxEdge := int(numVal(args["maxEdge"]))
			if maxEdge <= 0 {
				maxEdge = 2048
			}
			handle, w, h, err := bridge.loadCurrentItemTexture(item, thumbPath, mips, maxEdge)
			if err != nil {
				return nil, err
			}
			return map[string]any{
				"texture": int64(handle),
				"width":   w,
				"height":  h,
			}, nil

		case "gpu.createSampler":
			id := bridge.createSamplerFromMap(args)
			return int64(id), nil

		case "gpu.capabilities":
			return bridge.capabilitiesMap(), nil

		case "gpu.createPipeline":
			id, err := bridge.createPipelineFromMap(args)
			if err != nil {
				return nil, err
			}
			return int64(id), nil

		case "gpu.createComputePipeline":
			id, err := bridge.createComputePipelineFromMap(args)
			if err != nil {
				return nil, err
			}
			return int64(id), nil

		case "gpu.createBindGroup":
			pipeID := uint32(max(0, int64(numVal(args["pipeline"]))))
			groupIdx := uint32(max(0, int64(numVal(args["group"]))))
			list, _ := args["entries"].([]any)
			id := bridge.createBindGroupFromList(pipeID, groupIdx, list)
			return int64(id), nil

		case "gpu.dispatch":
			list, _ := args["commands"].([]any)
			bridge.enqueueComputeList(list)
			return map[string]any{"ok": true}, nil

		case "gpu.submit":
			list, _ := args["commands"].([]any)
			bridge.submitCommandList(list)
			return map[string]any{"ok": true}, nil

		case "gpu.release":
			handle := uint32(max(0, int64(numVal(args["handle"]))))
			if handle != 0 {
				bridge.mu.Lock()
				bridge.pendingOps = append(bridge.pendingOps, pluginGPUPendingOp{
					Kind:   gpuOpRelease,
					Handle: handle,
				})
				bridge.dirty = true
				bridge.mu.Unlock()
			}
			return map[string]any{"ok": true}, nil

		case "gpu.requestRender":
			bridge.markDirty()
			return map[string]any{"ok": true}, nil
		}
		return nil, fmt.Errorf("unknown preview wasm host_call method %q", method)
	}
}

func (b *pluginGPUBridge) createShader(wgsl string) (uint32, error) {
	if strings.TrimSpace(wgsl) == "" {
		return 0, errors.New("gpu.createShader requires wgsl source")
	}
	mod, err := gpu.CompileWGSL(wgsl)
	if err != nil {
		return 0, err
	}
	id := b.allocHandle()
	b.mu.Lock()
	b.shaders[id] = mod
	b.mu.Unlock()
	return id, nil
}

func (b *pluginGPUBridge) createBufferRaw(usage gpu.BufferUsage, size uint64, data []byte) uint32 {
	if size == 0 {
		size = uint64(len(data))
	}
	if size == 0 {
		return 0
	}
	id := b.allocHandle()
	cp := append([]byte(nil), data...)
	b.mu.Lock()
	if !b.closed {
		b.pendingOps = append(b.pendingOps, pluginGPUPendingOp{
			Kind:   gpuOpCreateBuffer,
			Handle: id,
			Usage:  usage,
			Size:   size,
			Bytes:  cp,
		})
		b.dirty = true
	}
	b.mu.Unlock()
	return id
}

func (b *pluginGPUBridge) writeBufferRaw(handle uint32, offset uint64, data []byte) {
	if handle == 0 || len(data) == 0 {
		return
	}
	cp := append([]byte(nil), data...)
	b.mu.Lock()
	if !b.closed {
		b.pendingOps = append(b.pendingOps, pluginGPUPendingOp{
			Kind:   gpuOpWriteBuffer,
			Handle: handle,
			Offset: offset,
			Bytes:  cp,
		})
		b.dirty = true
	}
	b.mu.Unlock()
}

func (b *pluginGPUBridge) createTextureRGBA(w, h uint32, mipmaps bool, pix []byte) uint32 {
	var rgba *image.RGBA
	if len(pix) >= int(w*h*4) {
		rgba = &image.RGBA{
			Pix:    append([]byte(nil), pix[:int(w*h*4)]...),
			Stride: int(w * 4),
			Rect:   image.Rect(0, 0, int(w), int(h)),
		}
	}
	id := b.allocHandle()
	b.mu.Lock()
	if !b.closed {
		b.pendingOps = append(b.pendingOps, pluginGPUPendingOp{
			Kind:    gpuOpCreateTexture,
			Handle:  id,
			Width:   w,
			Height:  h,
			Mipmaps: mipmaps,
			RGBA:    rgba,
		})
		b.dirty = true
	}
	b.mu.Unlock()
	return id
}

func decodeCurrentItemRGBA(item core.Item, thumbPath string, maxEdge int) *image.RGBA {
	candidates := make([]string, 0, 2)
	if p := strings.TrimSpace(item.FilePath); p != "" {
		candidates = append(candidates, p)
	}
	if tp := strings.TrimSpace(thumbPath); tp != "" && (len(candidates) == 0 || candidates[0] != tp) {
		candidates = append(candidates, tp)
	}
	for _, cand := range candidates {
		localPath, cleanup, err := materializeAssetFile(cand, itemExtension(item))
		if err != nil {
			continue
		}
		decoded := decodeCappedRGBA(localPath, maxEdge)
		if cleanup != nil {
			cleanup()
		}
		if decoded != nil {
			return decoded
		}
	}
	return nil
}

func (b *pluginGPUBridge) loadCurrentItemTexture(item core.Item, thumbPath string, mipmaps bool, maxEdge int) (uint32, int, int, error) {
	rgba := decodeCurrentItemRGBA(item, thumbPath, maxEdge)
	if rgba == nil {
		rgba = &image.RGBA{
			Pix:    []byte{255, 255, 255, 255},
			Stride: 4,
			Rect:   image.Rect(0, 0, 1, 1),
		}
	}
	handle := b.queueTextureFromRGBA(rgba, mipmaps)
	return handle, rgba.Bounds().Dx(), rgba.Bounds().Dy(), nil
}

func (b *pluginGPUBridge) createSamplerFromMap(m map[string]any) uint32 {
	filter := gpu.FilterLinear
	addr := gpu.AddressClampToEdge
	if strings.EqualFold(strVal(m["filter"]), "nearest") {
		filter = gpu.FilterNearest
	}
	if strings.EqualFold(strVal(m["address"]), "repeat") {
		addr = gpu.AddressRepeat
	}
	id := b.allocHandle()
	b.mu.Lock()
	if !b.closed {
		b.pendingOps = append(b.pendingOps, pluginGPUPendingOp{
			Kind:    gpuOpCreateSampler,
			Handle:  id,
			Filter:  filter,
			Address: addr,
		})
		b.dirty = true
	}
	b.mu.Unlock()
	return id
}

func (b *pluginGPUBridge) createPipelineFromMap(m map[string]any) (uint32, error) {
	var mod *gpu.ShaderModule
	switch sh := m["shader"].(type) {
	case int64:
		b.mu.Lock()
		mod = b.shaders[uint32(sh)]
		b.mu.Unlock()
	case float64:
		b.mu.Lock()
		mod = b.shaders[uint32(sh)]
		b.mu.Unlock()
	case map[string]any:
		wgsl := strVal(sh["wgsl"])
		if strings.TrimSpace(wgsl) != "" {
			compiled, err := gpu.CompileWGSL(wgsl)
			if err != nil {
				return 0, err
			}
			mod = compiled
		}
	}
	if mod == nil {
		return 0, errors.New("gpu.createPipeline requires valid shader handle or wgsl")
	}
	vertEntry := strVal(m["vertexEntry"])
	if vertEntry == "" {
		vertEntry = "vs_main"
	}
	fragEntry := strVal(m["fragmentEntry"])
	if fragEntry == "" {
		fragEntry = "fs_main"
	}
	depthTest, _ := m["depthTest"].(bool)
	depthWrite, _ := m["depthWrite"].(bool)
	depthCompare := parseDepthCompare(strVal(m["depthCompare"]))
	hasDepth := depthTest || depthWrite || depthCompare != 0 || strings.TrimSpace(strVal(m["depthFormat"])) != ""
	vertexBuffers := parseVertexBufferLayouts(m["vertexBuffers"])
	bindGroupLayouts := parseBindGroupLayouts(m["bindGroups"])
	id := b.allocHandle()
	b.mu.Lock()
	if !b.closed {
		b.pendingOps = append(b.pendingOps, pluginGPUPendingOp{
			Kind:             gpuOpCreatePipeline,
			Handle:           id,
			Shader:           mod,
			VertEntry:        vertEntry,
			FragEntry:        fragEntry,
			Blend:            strVal(m["blend"]),
			Topology:         parseTopology(strVal(m["topology"])),
			Cull:             parseCullMode(strVal(m["cull"])),
			DepthTest:        depthTest,
			DepthWrite:       depthWrite,
			DepthCompare:     depthCompare,
			HasDepth:         hasDepth,
			VertexBuffers:    vertexBuffers,
			BindGroupLayouts: bindGroupLayouts,
		})
		b.dirty = true
	}
	b.mu.Unlock()
	return id, nil
}

func (b *pluginGPUBridge) capabilitiesMap() map[string]any {
	b.mu.Lock()
	dev := b.dev
	b.mu.Unlock()
	if dev == nil {
		return map[string]any{
			"ready":                       false,
			"compute":                     false,
			"storageTextures":             false,
			"maxStorageBufferBindingSize": int64(0),
		}
	}
	caps := dev.Capabilities()
	return map[string]any{
		"ready":                       true,
		"compute":                     dev.SupportsCompute(),
		"software":                    dev.Adapter().Software,
		"storageTextures":             caps.Features.StorageTextures,
		"maxStorageBufferBindingSize": int64(caps.Limits.MaxStorageBufferBindingSize),
	}
}

func (b *pluginGPUBridge) shaderFromMapField(raw any) (*gpu.ShaderModule, error) {
	switch sh := raw.(type) {
	case int64:
		b.mu.Lock()
		mod := b.shaders[uint32(sh)]
		b.mu.Unlock()
		return mod, nil
	case float64:
		b.mu.Lock()
		mod := b.shaders[uint32(sh)]
		b.mu.Unlock()
		return mod, nil
	case map[string]any:
		wgsl := strVal(sh["wgsl"])
		if strings.TrimSpace(wgsl) != "" {
			return gpu.CompileWGSL(wgsl)
		}
	}
	return nil, nil
}

func (b *pluginGPUBridge) createComputePipelineFromMap(m map[string]any) (uint32, error) {
	mod, err := b.shaderFromMapField(m["shader"])
	if err != nil {
		return 0, err
	}
	if mod == nil {
		return 0, errors.New("gpu.createComputePipeline requires valid shader handle or wgsl")
	}
	entry := strVal(m["entryPoint"])
	if entry == "" {
		entry = "main"
	}
	bindGroupLayouts := parseBindGroupLayoutsWithDefault(m["bindGroups"], gpu.StageCompute)
	id := b.allocHandle()
	b.mu.Lock()
	if !b.closed {
		b.pendingOps = append(b.pendingOps, pluginGPUPendingOp{
			Kind:             gpuOpCreateComputePipeline,
			Handle:           id,
			Shader:           mod,
			ComputeEntry:     entry,
			BindGroupLayouts: bindGroupLayouts,
		})
		b.dirty = true
	}
	b.mu.Unlock()
	return id, nil
}

func (b *pluginGPUBridge) createBindGroupFromList(pipeID, groupIdx uint32, list []any) uint32 {
	entries := make([]pluginGPUBindEntrySpec, 0, len(list))
	for _, item := range list {
		em, ok := item.(map[string]any)
		if !ok {
			continue
		}
		entries = append(entries, pluginGPUBindEntrySpec{
			Binding: uint32(max(0, int64(numVal(em["binding"])))),
			Buffer:  uint32(max(0, int64(numVal(em["buffer"])))),
			Offset:  uint64(max(0, int64(numVal(em["offset"])))),
			Size:    uint64(max(0, int64(numVal(em["size"])))),
			Texture: uint32(max(0, int64(numVal(em["texture"])))),
			Sampler: uint32(max(0, int64(numVal(em["sampler"])))),
		})
	}
	id := b.allocHandle()
	b.mu.Lock()
	if !b.closed {
		b.pendingOps = append(b.pendingOps, pluginGPUPendingOp{
			Kind:       gpuOpCreateBindGroup,
			Handle:     id,
			PipelineID: pipeID,
			GroupIndex: groupIdx,
			Entries:    entries,
		})
		b.dirty = true
	}
	b.mu.Unlock()
	return id
}

func parseCommandList(list []any) []pluginGPUCommand {
	cmds := make([]pluginGPUCommand, 0, len(list))
	for _, item := range list {
		cm, ok := item.(map[string]any)
		if !ok {
			continue
		}
		cmd := pluginGPUCommand{
			Op:            strVal(cm["op"]),
			Pipeline:      uint32(max(0, int64(numVal(cm["pipeline"])))),
			Index:         uint32(max(0, int64(numVal(cm["index"])))),
			Group:         uint32(max(0, int64(numVal(cm["group"])))),
			Slot:          uint32(max(0, int64(numVal(cm["slot"])))),
			Buffer:        uint32(max(0, int64(numVal(cm["buffer"])))),
			VertexCount:   uint32(max(0, int64(numVal(cm["vertexCount"])))),
			IndexCount:    uint32(max(0, int64(numVal(cm["indexCount"])))),
			InstanceCount: uint32(max(1, int64(numVal(cm["instanceCount"])))),
			FirstVertex:   uint32(max(0, int64(numVal(cm["firstVertex"])))),
			FirstIndex:    uint32(max(0, int64(numVal(cm["firstIndex"])))),
			X:             uint32(max(0, int64(numVal(cm["x"])))),
			Y:             uint32(max(0, int64(numVal(cm["y"])))),
			Z:             uint32(max(0, int64(numVal(cm["z"])))),
			IndexFormat:   gpu.IndexUint16,
			ClearDepth:    1.0,
		}
		if rawDyn, ok := cm["dynamicOffsets"].([]any); ok && len(rawDyn) > 0 {
			dyn := make([]uint32, len(rawDyn))
			for i, v := range rawDyn {
				dyn[i] = uint32(max(0, int64(numVal(v))))
			}
			cmd.DynamicOffsets = dyn
		}
		if strings.EqualFold(strVal(cm["format"]), "uint32") {
			cmd.IndexFormat = gpu.IndexUint32
		}
		if col, ok := parseColor4(cm["color"]); ok {
			cmd.Color = col
		}
		if d, ok := cm["depth"].(bool); ok {
			cmd.UseDepth = d
		}
		if _, has := cm["clearDepth"]; has {
			cmd.UseDepth = true
			cmd.ClearDepth = float32(numVal(cm["clearDepth"]))
		}
		cmds = append(cmds, cmd)
	}
	return cmds
}

func (b *pluginGPUBridge) enqueueComputeList(list []any) {
	cmds := parseCommandList(list)
	if len(cmds) == 0 {
		return
	}
	b.mu.Lock()
	if !b.closed {
		b.pendingCompute = append(b.pendingCompute, cmds)
		b.dirty = true
	}
	b.mu.Unlock()
}

func (b *pluginGPUBridge) submitCommandList(list []any) {
	cmds := parseCommandList(list)
	b.mu.Lock()
	b.commands = cmds
	b.dirty = true
	b.mu.Unlock()
}

func parseBufferUsageCode(code uint32) gpu.BufferUsage {
	switch code {
	case 1:
		return gpu.UsageIndex
	case 2:
		return gpu.UsageUniform
	case 3:
		return gpu.UsageStorage
	default:
		return gpu.UsageVertex
	}
}

func parseDepthCompare(s string) gpu.CompareFunc {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "always":
		return gpu.CompareAlways
	case "less":
		return gpu.CompareLess
	case "less-equal", "lessequal":
		return gpu.CompareLessEqual
	case "greater":
		return gpu.CompareGreater
	case "greater-equal", "greaterequal":
		return gpu.CompareGreaterEqual
	case "equal":
		return gpu.CompareEqual
	case "not-equal", "notequal":
		return gpu.CompareNotEqual
	case "never":
		return gpu.CompareNever
	default:
		return 0
	}
}

func parseVertexFormat(s string) gpu.VertexFormat {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "float32":
		return gpu.VertexFloat32
	case "float32x2":
		return gpu.VertexFloat32x2
	case "float32x3":
		return gpu.VertexFloat32x3
	case "float32x4":
		return gpu.VertexFloat32x4
	case "uint32":
		return gpu.VertexUint32
	case "uint32x2":
		return gpu.VertexUint32x2
	case "uint32x3":
		return gpu.VertexUint32x3
	case "uint32x4":
		return gpu.VertexUint32x4
	case "sint32":
		return gpu.VertexSint32
	case "unorm8x4":
		return gpu.VertexUnorm8x4
	default:
		return gpu.VertexFloat32x3
	}
}

func parseVertexBufferLayouts(raw any) []gpu.VertexBufferLayout {
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil
	}
	out := make([]gpu.VertexBufferLayout, 0, len(list))
	for _, entry := range list {
		em, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		step := gpu.StepVertex
		if strings.EqualFold(strVal(em["stepMode"]), "instance") {
			step = gpu.StepInstance
		}
		rawAttrs, _ := em["attributes"].([]any)
		attrs := make([]gpu.VertexAttribute, 0, len(rawAttrs))
		for _, a := range rawAttrs {
			am, ok := a.(map[string]any)
			if !ok {
				continue
			}
			attrs = append(attrs, gpu.VertexAttribute{
				Location: uint32(max(0, int64(numVal(am["location"])))),
				Offset:   uint64(max(0, int64(numVal(am["offset"])))),
				Format:   parseVertexFormat(strVal(am["format"])),
			})
		}
		out = append(out, gpu.VertexBufferLayout{
			Stride:     uint64(max(0, int64(numVal(em["stride"])))),
			StepMode:   step,
			Attributes: attrs,
		})
	}
	return out
}

func parseShaderVisibility(s string, fallback gpu.ShaderStageFlags) gpu.ShaderStageFlags {
	trimmed := strings.ToLower(strings.TrimSpace(s))
	if trimmed == "" {
		return fallback
	}
	var vis gpu.ShaderStageFlags
	for _, part := range strings.Split(trimmed, "|") {
		switch strings.TrimSpace(part) {
		case "vertex":
			vis |= gpu.StageVertex
		case "fragment":
			vis |= gpu.StageFragment
		case "compute":
			vis |= gpu.StageCompute
		case "all":
			vis |= gpu.StageAll
		}
	}
	if vis == 0 {
		return fallback
	}
	return vis
}

func parseBindGroupLayouts(raw any) [][]gpu.BindGroupLayoutEntry {
	return parseBindGroupLayoutsWithDefault(raw, gpu.StageVertex|gpu.StageFragment)
}

func parseBindGroupLayoutsWithDefault(raw any, defaultVis gpu.ShaderStageFlags) [][]gpu.BindGroupLayoutEntry {
	groups, ok := raw.([]any)
	if !ok || len(groups) == 0 {
		return nil
	}
	out := make([][]gpu.BindGroupLayoutEntry, 0, len(groups))
	for _, g := range groups {
		entriesRaw, ok := g.([]any)
		if !ok {
			continue
		}
		entries := make([]gpu.BindGroupLayoutEntry, 0, len(entriesRaw))
		for _, e := range entriesRaw {
			em, ok := e.(map[string]any)
			if !ok {
				continue
			}
			vis := parseShaderVisibility(strVal(em["visibility"]), defaultVis)
			bt := gpu.BindingUniform
			switch strings.ToLower(strings.TrimSpace(strVal(em["type"]))) {
			case "storage":
				bt = gpu.BindingStorage
			case "storage-read", "readonly-storage":
				bt = gpu.BindingStorageRead
			case "storage-texture":
				bt = gpu.BindingStorageTexture
			case "texture":
				bt = gpu.BindingTexture
			case "sampler":
				bt = gpu.BindingSampler
			}
			dyn, _ := em["hasDynamicOffset"].(bool)
			entries = append(entries, gpu.BindGroupLayoutEntry{
				Binding:          uint32(max(0, int64(numVal(em["binding"])))),
				Visibility:       vis,
				Type:             bt,
				HasDynamicOffset: dyn,
			})
		}
		out = append(out, entries)
	}
	return out
}

func stageClearColor(stage *pluginGPUStage) nsgocore.Color {
	if stage != nil && stage.HasBG {
		return float4ToColor(stage.Background)
	}
	return nsgocore.RGBA(0x000000, 0)
}

func float4ToColor(c [4]float32) nsgocore.Color {
	clampU8 := func(v float32) uint32 {
		if v <= 0 {
			return 0
		}
		if v >= 1 {
			return 255
		}
		return uint32(math.Round(float64(v) * 255))
	}
	alpha := c[3]
	if alpha < 0 {
		alpha = 0
	} else if alpha > 1 {
		alpha = 1
	}
	hex := (clampU8(c[0]) << 16) | (clampU8(c[1]) << 8) | clampU8(c[2])
	return nsgocore.RGBA(hex, alpha)
}

func putFloat32s(dst []byte, vals ...float32) {
	for i, v := range vals {
		binary.LittleEndian.PutUint32(dst[i*4:], math.Float32bits(v))
	}
}

func parseBufferUsage(s string) gpu.BufferUsage {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "index":
		return gpu.UsageIndex
	case "uniform":
		return gpu.UsageUniform
	case "storage":
		return gpu.UsageStorage
	default:
		return gpu.UsageVertex
	}
}

func parseTopology(s string) gpu.PrimitiveTopology {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "triangle-strip":
		return gpu.TopologyTriangleStrip
	case "line-list":
		return gpu.TopologyLineList
	default:
		return gpu.TopologyTriangleList
	}
}

func parseCullMode(s string) gpu.CullMode {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "front":
		return gpu.CullFront
	case "back":
		return gpu.CullBack
	default:
		return gpu.CullNone
	}
}

func parseBlendState(s string) *gpu.BlendState {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "opaque":
		return gpu.BlendOpaque()
	case "premultiplied":
		return gpu.BlendPremultipliedAlpha()
	case "additive":
		return gpu.BlendAdditive()
	case "multiply":
		return gpu.BlendMultiply()
	default:
		return gpu.BlendAlpha()
	}
}

func parseColor4(v any) ([4]float32, bool) {
	list, ok := v.([]any)
	if !ok || len(list) < 4 {
		return [4]float32{}, false
	}
	return [4]float32{
		float32(numVal(list[0])),
		float32(numVal(list[1])),
		float32(numVal(list[2])),
		float32(numVal(list[3])),
	}, true
}

func strVal(v any) string {
	s, _ := v.(string)
	return s
}

func numVal(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int64:
		return float64(n)
	case int:
		return float64(n)
	default:
		return 0
	}
}

func argInt64(rt *moejs.Runtime, args []moejs.Value, idx int) int64 {
	if idx >= len(args) {
		return 0
	}
	raw, err := rt.ToGo(args[idx])
	if err != nil {
		return 0
	}
	return int64(numVal(raw))
}
