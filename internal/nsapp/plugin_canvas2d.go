package nsapp

import (
	"encoding/binary"
	"image"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/MoeForge/moejs"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/ui"
)

const pluginCanvas2DVectorWGSL = `
struct VecUniforms {
	viewport: vec4<f32>,
}

@group(0) @binding(0) var<uniform> u: VecUniforms;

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

const pluginCanvas2DCardWGSL = `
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
	let hasTex = u.style.w;
	let dist = sdRoundedBox(p, halfSize, radius);
	let aa = 1.0;
	let alpha = 1.0 - smoothstep(-aa * 0.5, aa * 0.5, dist);
	if (alpha <= 0.001) {
		discard;
	}
	var col = u.fillColor;
	if (hasTex > 0.5) {
		let uv = clamp(in.localPt / max(size, vec2<f32>(1.0, 1.0)), vec2<f32>(0.0, 0.0), vec2<f32>(1.0, 1.0));
		let texCol = textureSample(cardTex, cardSamp, uv);
		col = vec4<f32>(mix(u.fillColor.rgb, texCol.rgb, texCol.a), max(u.fillColor.a, texCol.a));
	}
	if (borderW > 0.0 && u.borderColor.a > 0.0) {
		let inner = smoothstep(-borderW - aa * 0.5, -borderW + aa * 0.5, dist);
		col = vec4<f32>(mix(col.rgb, u.borderColor.rgb, inner * u.borderColor.a), max(col.a, inner * u.borderColor.a));
	}
	return vec4<f32>(col.rgb, col.a * alpha);
}
`

var (
	pluginCanvas2DShaderOnce sync.Once
	pluginCanvas2DGridMod    *gpu.ShaderModule
	pluginCanvas2DCardMod    *gpu.ShaderModule
	pluginCanvas2DVecMod     *gpu.ShaderModule
	pluginCanvas2DCapsuleMod *gpu.ShaderModule
)

func pluginCanvas2DShaders() (*gpu.ShaderModule, *gpu.ShaderModule, *gpu.ShaderModule, *gpu.ShaderModule) {
	pluginCanvas2DShaderOnce.Do(func() {
		pluginCanvas2DGridMod = gpu.MustCompileWGSL(canvasGridWGSL)
		pluginCanvas2DCardMod = gpu.MustCompileWGSL(canvasCardWGSL)
		pluginCanvas2DVecMod = gpu.MustCompileWGSL(pluginCanvas2DVectorWGSL)
		pluginCanvas2DCapsuleMod = gpu.MustCompileWGSL(canvasCapsuleWGSL)
	})
	return pluginCanvas2DGridMod, pluginCanvas2DCardMod, pluginCanvas2DVecMod, pluginCanvas2DCapsuleMod
}

type pluginCanvas2DCard struct {
	X           float64
	Y           float64
	W           float64
	H           float64
	Radius      float64
	Fill        [4]float32
	BorderColor [4]float32
	BorderWidth float64
	Texture     uint32
	TexAspect   float64
}

type pluginCanvas2DHandle struct {
	X         float64
	Y         float64
	Radius    float64
	Thickness float64
	Fill      [4]float32
	Border    [4]float32
}

type pluginCanvas2DEdge struct {
	X0    float64
	Y0    float64
	X1    float64
	Y1    float64
	Color [4]float32
	Width float64
}

type pluginCanvas2DStrokePoint struct {
	X float64
	Y float64
	P float64
}

type pluginCanvas2DStroke struct {
	Color   [4]float32
	Width   float64
	Opacity float64
	Tool    string
	Points  []pluginCanvas2DStrokePoint
}

type pluginCanvas2DMarquee struct {
	Active      bool
	X0, Y0      float64
	X1, Y1      float64
	Fill        [4]float32
	BorderColor [4]float32
}

type pluginCanvas2DScene struct {
	CamX        float64
	CamY        float64
	CamZoom     float64
	ShowGrid    bool
	GridSpacing float64
	UseThemeBG  bool
	UseThemeDot bool
	BGColor     [4]float32
	DotColor    [4]float32
	Groups      []pluginCanvas2DCard
	Cards       []pluginCanvas2DCard
	Edges       []pluginCanvas2DEdge
	Handles     []pluginCanvas2DHandle
	Strokes     []pluginCanvas2DStroke
	Marquee     pluginCanvas2DMarquee
}

type pluginCanvas2DResources struct {
	gridPipe        *gpu.Pipeline
	cardPipe        *gpu.Pipeline
	vecPipe         *gpu.Pipeline
	capsulePipe     *gpu.Pipeline
	cardUniformBG   *gpu.BindGroup
	vecUniformBG    *gpu.BindGroup
	capsuleBG       *gpu.BindGroup
	unitQuadVB      *gpu.Buffer
	capsuleBuf      *gpu.Buffer
	capsuleBufCap   int
	uploadedCapsGen uint64
	uploadedCapsLen int
	liveCapBuf      *gpu.Buffer
	liveCapBufCap   int
	uploadedLiveGen uint64
	uploadedLiveLen int
	edgeCapBuf      *gpu.Buffer
	edgeCapBufCap   int
	handleCapBuf    *gpu.Buffer
	handleCapBufCap int
	whiteTexBG      *gpu.BindGroup
	vecBuf          *gpu.Buffer
	vecBufCap       int
}

func (b *pluginGPUBridge) initCanvas2DResources(dev *gpu.Device, ring *gpu.RingBuffer, uniformBGL, texBGL *gpu.BindGroupLayout, samp *gpu.Sampler) {
	gridMod, cardMod, vecMod, capsuleMod := pluginCanvas2DShaders()
	fmtColor := dev.SurfaceFormat()

	gridPipe, err := dev.CreatePipeline(b.cx, gpu.PipelineDesc{
		Label:     "plugin-canvas2d-grid",
		Vertex:    gpu.ShaderStage{Module: gridMod, EntryPoint: "vs_main"},
		Fragment:  gpu.ShaderStage{Module: gridMod, EntryPoint: "fs_main"},
		Layouts:   []*gpu.BindGroupLayout{uniformBGL},
		Primitive: gpu.PrimitiveState{Topology: gpu.TopologyTriangleList},
		Targets:   []gpu.ColorTargetState{{Format: fmtColor, WriteMask: gpu.ColorWriteAll}},
		Retained:  true,
	})
	if err != nil {
		return
	}
	cardPipe, err := dev.CreatePipeline(b.cx, gpu.PipelineDesc{
		Label:     "plugin-canvas2d-card",
		Vertex:    gpu.ShaderStage{Module: cardMod, EntryPoint: "vs_main"},
		Fragment:  gpu.ShaderStage{Module: cardMod, EntryPoint: "fs_main"},
		Layouts:   []*gpu.BindGroupLayout{uniformBGL, texBGL},
		Primitive: gpu.PrimitiveState{Topology: gpu.TopologyTriangleList},
		Targets:   []gpu.ColorTargetState{{Format: fmtColor, Blend: gpu.BlendPremultipliedAlpha(), WriteMask: gpu.ColorWriteAll}},
		Retained:  true,
	})
	if err != nil {
		return
	}
	vecPipe, err := dev.CreatePipeline(b.cx, gpu.PipelineDesc{
		Label:     "plugin-canvas2d-vec",
		Vertex:    gpu.ShaderStage{Module: vecMod, EntryPoint: "vs_main"},
		Fragment:  gpu.ShaderStage{Module: vecMod, EntryPoint: "fs_main"},
		Layouts:   []*gpu.BindGroupLayout{uniformBGL},
		Primitive: gpu.PrimitiveState{Topology: gpu.TopologyTriangleList},
		VertexBuffers: []gpu.VertexBufferLayout{{
			Stride: 24,
			Attributes: []gpu.VertexAttribute{
				{Format: gpu.VertexFloat32x2, Offset: 0, Location: 0},
				{Format: gpu.VertexFloat32x4, Offset: 8, Location: 1},
			},
		}},
		Targets:  []gpu.ColorTargetState{{Format: fmtColor, Blend: gpu.BlendAlpha(), WriteMask: gpu.ColorWriteAll}},
		Retained: true,
	})
	if err != nil {
		return
	}
	cardUniformBG, err := dev.CreateBindGroup(b.cx, uniformBGL, []gpu.BindGroupEntry{
		{Binding: 0, Buffer: ring.Buffer(), Size: 80},
	})
	if err != nil {
		return
	}
	vecUniformBG, err := dev.CreateBindGroup(b.cx, uniformBGL, []gpu.BindGroupEntry{
		{Binding: 0, Buffer: ring.Buffer(), Size: 16},
	})
	if err != nil {
		return
	}
	capsulePipe, err := dev.CreatePipeline(b.cx, gpu.PipelineDesc{
		Label:    "plugin-canvas2d-capsule",
		Vertex:   gpu.ShaderStage{Module: capsuleMod, EntryPoint: "vs_main"},
		Fragment: gpu.ShaderStage{Module: capsuleMod, EntryPoint: "fs_main"},
		Layouts:  []*gpu.BindGroupLayout{uniformBGL},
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
		Primitive: gpu.PrimitiveState{Topology: gpu.TopologyTriangleList},
		Targets:   []gpu.ColorTargetState{{Format: fmtColor, Blend: gpu.BlendAlpha(), WriteMask: gpu.ColorWriteAll}},
		Retained:  true,
	})
	if err != nil {
		return
	}
	capsuleBG, err := dev.CreateBindGroup(b.cx, uniformBGL, []gpu.BindGroupEntry{
		{Binding: 0, Buffer: ring.Buffer(), Size: 32},
	})
	if err != nil {
		return
	}
	var quadBytes [12 * 4]byte
	putFloat32s(quadBytes[:], -1, -1, 1, -1, 1, 1, -1, -1, 1, 1, -1, 1)
	unitQuadVB, err := dev.CreateBuffer(b.cx, gpu.BufferDesc{
		Label:    "plugin-canvas2d-unit-quad",
		Size:     uint64(len(quadBytes)),
		Usage:    gpu.UsageVertex | gpu.UsageCopyDst,
		Retained: true,
	})
	if err != nil {
		return
	}
	dev.WriteBuffer(unitQuadVB, 0, quadBytes[:])
	whiteTex, err := dev.CreateTexture(b.cx, gpu.TextureDesc{
		Label:    "plugin-canvas2d-white",
		Width:    1,
		Height:   1,
		Format:   gpu.FormatRGBA8Unorm,
		Usage:    gpu.TextureSampled | gpu.TextureCopyDst,
		Retained: true,
	})
	if err != nil {
		return
	}
	whiteImg := image.NewRGBA(image.Rect(0, 0, 1, 1))
	whiteImg.Pix = []byte{255, 255, 255, 255}
	dev.WriteTextureRGBA(whiteTex, 0, 0, whiteImg)
	whiteTexBG, err := dev.CreateBindGroup(b.cx, texBGL, []gpu.BindGroupEntry{
		{Binding: 0, Texture: whiteTex},
		{Binding: 1, Sampler: samp},
	})
	if err != nil {
		return
	}

	b.mu.Lock()
	b.canvas2DRes = &pluginCanvas2DResources{
		gridPipe:      gridPipe,
		cardPipe:      cardPipe,
		vecPipe:       vecPipe,
		capsulePipe:   capsulePipe,
		cardUniformBG: cardUniformBG,
		vecUniformBG:  vecUniformBG,
		capsuleBG:     capsuleBG,
		unitQuadVB:    unitQuadVB,
		whiteTexBG:    whiteTexBG,
	}
	b.mu.Unlock()
}

func (b *pluginGPUBridge) makeSetCanvas2DFunc(rt *moejs.Runtime) moejs.NativeFunc {
	return moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if len(args) == 0 || args[0].IsNull() || args[0].IsUndefined() {
			b.mu.Lock()
			b.canvas2D = nil
			b.dirty = true
			b.mu.Unlock()
			return moejs.Undefined(), nil
		}
		raw, err := rt.ToGo(args[0])
		if err != nil {
			return moejs.Undefined(), err
		}
		scene := parsePluginCanvas2DScene(raw)
		b.mu.Lock()
		b.canvas2D = scene
		b.stage = nil
		b.commands = nil
		b.dirty = true
		b.mu.Unlock()
		return moejs.Undefined(), nil
	})
}

func (b *pluginGPUBridge) setLogicalSize(w, h float64) {
	if b == nil || w <= 0 || h <= 0 {
		return
	}
	b.mu.Lock()
	changed := b.logicalW != w || b.logicalH != h
	b.logicalW = w
	b.logicalH = h
	if changed {
		b.dirty = true
	}
	b.mu.Unlock()
}

func (b *pluginGPUBridge) ensureDefaultCanvas2DLocked() {
	if b.canvas2D == nil {
		b.canvas2D = &pluginCanvas2DScene{
			CamZoom:     1,
			ShowGrid:    true,
			GridSpacing: 28,
			UseThemeBG:  true,
			UseThemeDot: true,
			BGColor:     [4]float32{0.09, 0.095, 0.11, 1},
			DotColor:    [4]float32{0.45, 0.48, 0.56, 0.28},
		}
	}
	b.stage = nil
	b.commands = nil
	b.dirty = true
}

func (b *pluginGPUBridge) setRawCapsules(raw []byte) {
	if b == nil {
		return
	}
	copied := make([]byte, len(raw))
	copy(copied, raw)
	b.mu.Lock()
	b.rawCapsules = copied
	b.rawCapsGen++
	b.ensureDefaultCanvas2DLocked()
	b.mu.Unlock()
}

func (b *pluginGPUBridge) appendBakedCapsules(raw []byte) {
	if b == nil || len(raw) == 0 {
		return
	}
	b.mu.Lock()
	if cap(b.rawCapsules)-len(b.rawCapsules) < len(raw) {
		grown := make([]byte, len(b.rawCapsules), max(cap(b.rawCapsules)*2, len(b.rawCapsules)+len(raw)+gpuCapsuleInstanceStride*256))
		copy(grown, b.rawCapsules)
		b.rawCapsules = grown
	}
	b.rawCapsules = append(b.rawCapsules, raw...)
	b.ensureDefaultCanvas2DLocked()
	b.mu.Unlock()
}

func (b *pluginGPUBridge) resetLiveCapsules() {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.liveCapsules = b.liveCapsules[:0]
	b.liveCapsGen++
	b.dirty = true
	b.mu.Unlock()
}

func (b *pluginGPUBridge) appendLiveCapsules(raw []byte) {
	if b == nil || len(raw) == 0 {
		return
	}
	b.mu.Lock()
	if cap(b.liveCapsules)-len(b.liveCapsules) < len(raw) {
		grown := make([]byte, len(b.liveCapsules), max(cap(b.liveCapsules)*2, len(b.liveCapsules)+len(raw)+gpuCapsuleInstanceStride*128))
		copy(grown, b.liveCapsules)
		b.liveCapsules = grown
	}
	b.liveCapsules = append(b.liveCapsules, raw...)
	b.ensureDefaultCanvas2DLocked()
	b.mu.Unlock()
}

func nsgoColorToVec4(c nsgocore.Color) [4]float32 {
	u := uint32(c)
	return [4]float32{
		float32((u>>24)&0xFF) / 255.0,
		float32((u>>16)&0xFF) / 255.0,
		float32((u>>8)&0xFF) / 255.0,
		float32(u&0xFF) / 255.0,
	}
}

func (b *pluginGPUBridge) renderCanvas2D(frame *gpu.Frame, dev *gpu.Device, ring *gpu.RingBuffer, checkerBG *gpu.BindGroup, res *pluginCanvas2DResources, scene *pluginCanvas2DScene, rawCapsules []byte, rawCapsGen uint64, liveCapsules []byte, liveCapsGen uint64) {
	if res == nil || scene == nil || ring == nil {
		return
	}
	bgColor := scene.BGColor
	dotColor := scene.DotColor
	if (scene.UseThemeBG || scene.UseThemeDot) && b.cx != nil {
		colors := ui.ColorsOf(b.cx)
		if scene.UseThemeBG {
			bgColor = nsgoColorToVec4(colors.Background())
		}
		if scene.UseThemeDot {
			dotColor = nsgoColorToVec4(colors.Text().Faded(0.18))
		}
	}
	surfW, surfH := frame.Size()
	if surfW <= 0 || surfH <= 0 {
		surfW, surfH = b.physW, b.physH
	}
	if surfW <= 0 || surfH <= 0 {
		return
	}
	scale := 1.0
	if b.logicalW > 0 && surfW > 0 {
		scale = float64(surfW) / b.logicalW
	}
	if scale <= 0 {
		scale = 1.0
	}
	vw := float32(surfW)
	vh := float32(surfH)
	zoom := scene.CamZoom
	if zoom <= 0 {
		zoom = 1
	}

	pass := frame.BeginRenderPass(gpu.RenderPassDesc{
		ColorAttachments: []gpu.ColorAttachment{{
			LoadOp:  gpu.LoadClear,
			StoreOp: gpu.StoreStore,
			ClearColor: nsgocore.RGBA(
				(uint32(math.Round(float64(bgColor[0])*255))<<16)|
					(uint32(math.Round(float64(bgColor[1])*255))<<8)|
					uint32(math.Round(float64(bgColor[2])*255)),
				1,
			),
		}},
	})

	showDots := float32(0)
	if scene.ShowGrid {
		showDots = 1
	}
	spacing := float32(scene.GridSpacing)
	if spacing <= 0 {
		spacing = 28
	}
	var gridBuf [64]byte
	putFloat32s(gridBuf[:],
		vw, vh, float32(scene.CamX), float32(scene.CamY),
		float32(zoom*scale), spacing, float32(1.35*scale), showDots,
		bgColor[0], bgColor[1], bgColor[2], bgColor[3],
		dotColor[0], dotColor[1], dotColor[2], dotColor[3],
	)
	if _, off, err := ring.Write(gridBuf[:]); err == nil {
		pass.SetPipeline(res.gridPipe)
		pass.SetBindGroup(0, checkerBG, off)
		pass.Draw(3, 0)
	}

	toPx := func(wx, wy float64) (float32, float32) {
		return float32((wx - scene.CamX) * zoom * scale), float32((wy - scene.CamY) * zoom * scale)
	}

	drawCardList := func(list []pluginCanvas2DCard) {
		for _, c := range list {
			sx, sy := toPx(c.X, c.Y)
			sw := float32(c.W * zoom * scale)
			sh := float32(c.H * zoom * scale)
			if sx+sw < -8 || sy+sh < -8 || sx > vw+8 || sy > vh+8 {
				continue
			}
			texBG := res.whiteTexBG
			hasTex := float32(0)
			if c.Texture != 0 {
				if bg := b.ensureStageTexBindGroup(dev, c.Texture); bg != nil {
					texBG = bg
					hasTex = 1
				}
			}
			var cardBuf [80]byte
			putFloat32s(cardBuf[:],
				vw, vh, 0, 0,
				sx, sy, sw, sh,
				float32(c.Radius*zoom*scale), float32(c.BorderWidth*scale), float32(c.TexAspect), hasTex,
				c.BorderColor[0], c.BorderColor[1], c.BorderColor[2], c.BorderColor[3],
				c.Fill[0], c.Fill[1], c.Fill[2], c.Fill[3],
			)
			if _, off, err := ring.Write(cardBuf[:]); err == nil {
				pass.SetPipeline(res.cardPipe)
				pass.SetBindGroup(0, res.cardUniformBG, off)
				pass.SetBindGroup(1, texBG)
				pass.Draw(6, 0)
			}
		}
	}

	drawScreenCapsules := func(capData []byte, buf **gpu.Buffer, bufCap *int, label string) {
		if len(capData) < gpuCapsuleInstanceStride || res.capsulePipe == nil || res.unitQuadVB == nil {
			return
		}
		count := uint32(len(capData) / gpuCapsuleInstanceStride)
		validBytes := int(count) * gpuCapsuleInstanceStride
		if *buf == nil || *bufCap < validBytes {
			newCap := max(validBytes, max(*bufCap*2, gpuCapsuleInstanceStride*256))
			nb, err := dev.CreateBuffer(b.cx, gpu.BufferDesc{
				Label:    label,
				Size:     uint64(newCap),
				Usage:    gpu.UsageVertex | gpu.UsageCopyDst,
				Retained: true,
			})
			if err != nil {
				return
			}
			*buf = nb
			*bufCap = newCap
		}
		dev.WriteBuffer(*buf, 0, capData[:validBytes])
		var capUniform [32]byte
		putFloat32s(capUniform[:], vw, vh, 0, 0, 1, 1, 1, 0)
		if _, off, err := ring.Write(capUniform[:]); err == nil {
			pass.SetPipeline(res.capsulePipe)
			pass.SetBindGroup(0, res.capsuleBG, off)
			pass.SetVertexBuffer(0, res.unitQuadVB, 0)
			pass.SetVertexBuffer(1, *buf, 0)
			pass.DrawInstanced(6, count, 0, 0)
		}
	}

	drawCardList(scene.Groups)

	if len(scene.Edges) > 0 {
		var edgeCaps []byte
		for _, e := range scene.Edges {
			x0, y0 := toPx(e.X0, e.Y0)
			x1, y1 := toPx(e.X1, e.Y1)
			r := float32(math.Max(1.0, e.Width*0.5*scale))
			dx := float32(math.Max(48*zoom*scale, math.Abs(float64(x1-x0))*0.45))
			c0x, c0y := x0+dx, y0
			c1x, c1y := x1-dx, y1
			rgba := packColorRGBA8f(e.Color[0], e.Color[1], e.Color[2], e.Color[3])
			const steps = 28
			var pts [steps + 1][2]float32
			for i := 0; i <= steps; i++ {
				t := float32(i) / float32(steps)
				mt := 1 - t
				pts[i][0] = mt*mt*mt*x0 + 3*mt*mt*t*c0x + 3*mt*t*t*c1x + t*t*t*x1
				pts[i][1] = mt*mt*mt*y0 + 3*mt*mt*t*c0y + 3*mt*t*t*c1y + t*t*t*y1
			}
			for i := 0; i < steps; i++ {
				appendCapsuleInstance(&edgeCaps, pts[i][0], pts[i][1], pts[i+1][0], pts[i+1][1], r, r, rgba)
			}
			dotR := float32(math.Max(3.0*scale, float64(r*2.2)))
			appendCapsuleDisc(&edgeCaps, x0, y0, dotR, rgba)
			appendCapsuleDisc(&edgeCaps, x1, y1, dotR, rgba)
		}
		drawScreenCapsules(edgeCaps, &res.edgeCapBuf, &res.edgeCapBufCap, "plugin-canvas2d-edges")
	}

	drawCardList(scene.Cards)

	var overlayVerts []float32
	for _, s := range scene.Strokes {
		if len(s.Points) == 0 {
			continue
		}
		col := s.Color
		if s.Opacity > 0 && s.Opacity < 1 {
			col[3] *= float32(s.Opacity)
		}
		baseW := math.Max(1.0, s.Width*zoom*scale)
		if len(s.Points) == 1 {
			px, py := toPx(s.Points[0].X, s.Points[0].Y)
			r := float32(baseW * 0.5 * strokePressureScale(s.Points[0].P))
			appendDisc(&overlayVerts, px, py, r, col)
			continue
		}
		if s.Tool == "arrow" && len(s.Points) >= 2 {
			first := s.Points[0]
			last := s.Points[len(s.Points)-1]
			x0, y0 := toPx(first.X, first.Y)
			x1, y1 := toPx(last.X, last.Y)
			hw := float32(baseW * 0.5)
			appendThickSegment(&overlayVerts, x0, y0, x1, y1, hw, hw, col)
			ang := math.Atan2(float64(y1-y0), float64(x1-x0))
			headLen := math.Max(12*scale, baseW*3.2)
			for _, da := range []float64{2.6, -2.6} {
				ax := x1 + float32(math.Cos(ang+da)*headLen)
				ay := y1 + float32(math.Sin(ang+da)*headLen)
				appendThickSegment(&overlayVerts, x1, y1, ax, ay, hw, hw*0.6, col)
			}
			continue
		}
		for i := 0; i < len(s.Points)-1; i++ {
			p0 := s.Points[i]
			p1 := s.Points[i+1]
			x0, y0 := toPx(p0.X, p0.Y)
			x1, y1 := toPx(p1.X, p1.Y)
			r0 := float32(baseW * 0.5 * strokePressureScale(p0.P))
			r1 := float32(baseW * 0.5 * strokePressureScale(p1.P))
			appendThickSegment(&overlayVerts, x0, y0, x1, y1, r0, r1, col)
			appendDisc(&overlayVerts, x1, y1, r1, col)
		}
	}

	if scene.Marquee.Active {
		x0, y0 := toPx(scene.Marquee.X0, scene.Marquee.Y0)
		x1, y1 := toPx(scene.Marquee.X1, scene.Marquee.Y1)
		appendRectFill(&overlayVerts, x0, y0, x1, y1, scene.Marquee.Fill)
		bw := float32(1.5 * scale)
		appendThickSegment(&overlayVerts, x0, y0, x1, y0, bw*0.5, bw*0.5, scene.Marquee.BorderColor)
		appendThickSegment(&overlayVerts, x1, y0, x1, y1, bw*0.5, bw*0.5, scene.Marquee.BorderColor)
		appendThickSegment(&overlayVerts, x1, y1, x0, y1, bw*0.5, bw*0.5, scene.Marquee.BorderColor)
		appendThickSegment(&overlayVerts, x0, y1, x0, y0, bw*0.5, bw*0.5, scene.Marquee.BorderColor)
	}

	b.drawCanvas2DVectors(dev, pass, ring, res, vw, vh, overlayVerts)
	drawCapsuleStream := func(data []byte, gen uint64, buf **gpu.Buffer, bufCap *int, uploadedGen *uint64, uploadedLen *int, label string) {
		if len(data) < gpuCapsuleInstanceStride || res.capsulePipe == nil || res.unitQuadVB == nil {
			return
		}
		count := uint32(len(data) / gpuCapsuleInstanceStride)
		validBytes := int(count) * gpuCapsuleInstanceStride
		if *buf == nil || *bufCap < validBytes {
			newCap := max(validBytes, max(*bufCap*2, gpuCapsuleInstanceStride*512))
			nb, err := dev.CreateBuffer(b.cx, gpu.BufferDesc{
				Label:    label,
				Size:     uint64(newCap),
				Usage:    gpu.UsageVertex | gpu.UsageCopyDst,
				Retained: true,
			})
			if err != nil {
				return
			}
			*buf = nb
			*bufCap = newCap
			*uploadedGen = 0
			*uploadedLen = 0
		}
		if *uploadedGen != gen || *uploadedLen > validBytes {
			dev.WriteBuffer(*buf, 0, data[:validBytes])
			*uploadedGen = gen
			*uploadedLen = validBytes
		} else if validBytes > *uploadedLen {
			dev.WriteBuffer(*buf, uint64(*uploadedLen), data[*uploadedLen:validBytes])
			*uploadedLen = validBytes
		}
		zs := float32(zoom * scale)
		var capUniform [32]byte
		putFloat32s(capUniform[:],
			vw, vh, float32(-scene.CamX)*zs, float32(-scene.CamY)*zs,
			zs, zs, zs, 0,
		)
		if _, off, err := ring.Write(capUniform[:]); err == nil {
			pass.SetPipeline(res.capsulePipe)
			pass.SetBindGroup(0, res.capsuleBG, off)
			pass.SetVertexBuffer(0, res.unitQuadVB, 0)
			pass.SetVertexBuffer(1, *buf, 0)
			pass.DrawInstanced(6, count, 0, 0)
		}
	}
	drawCapsuleStream(rawCapsules, rawCapsGen, &res.capsuleBuf, &res.capsuleBufCap, &res.uploadedCapsGen, &res.uploadedCapsLen, "plugin-canvas2d-capsules")
	drawCapsuleStream(liveCapsules, liveCapsGen, &res.liveCapBuf, &res.liveCapBufCap, &res.uploadedLiveGen, &res.uploadedLiveLen, "plugin-canvas2d-live-capsules")
	if len(scene.Handles) > 0 {
		var hCaps []byte
		for _, h := range scene.Handles {
			hx, hy := toPx(h.X, h.Y)
			rad := float32(math.Max(3.0, h.Radius*scale))
			if h.Fill[3] > 0.01 {
				appendCapsuleDisc(&hCaps, hx, hy, rad, packColorRGBA8f(h.Fill[0], h.Fill[1], h.Fill[2], h.Fill[3]))
			}
			if h.Border[3] > 0.01 {
				thick := float32(math.Max(1.2, h.Thickness*scale))
				appendCapsuleRing(&hCaps, hx, hy, rad, thick, packColorRGBA8f(h.Border[0], h.Border[1], h.Border[2], h.Border[3]))
			}
		}
		drawScreenCapsules(hCaps, &res.handleCapBuf, &res.handleCapBufCap, "plugin-canvas2d-handles")
	}
	pass.End()
}

func (b *pluginGPUBridge) drawCanvas2DVectors(dev *gpu.Device, pass *gpu.RenderPass, ring *gpu.RingBuffer, res *pluginCanvas2DResources, vw, vh float32, verts []float32) {
	if len(verts) < 18 {
		return
	}
	byteLen := len(verts) * 4
	if res.vecBuf == nil || res.vecBufCap < byteLen {
		capBytes := byteLen
		if capBytes < 64*1024 {
			capBytes = 64 * 1024
		}
		buf, err := dev.CreateBuffer(b.cx, gpu.BufferDesc{
			Label:    "plugin-canvas2d-verts",
			Size:     uint64(capBytes),
			Usage:    gpu.UsageVertex | gpu.UsageCopyDst,
			Retained: true,
		})
		if err != nil {
			return
		}
		res.vecBuf = buf
		res.vecBufCap = capBytes
	}
	raw := make([]byte, byteLen)
	for i, f := range verts {
		binary.LittleEndian.PutUint32(raw[i*4:], math.Float32bits(f))
	}
	dev.WriteBuffer(res.vecBuf, 0, raw)
	var uBuf [16]byte
	putFloat32s(uBuf[:], vw, vh, 0, 0)
	if _, off, err := ring.Write(uBuf[:]); err == nil {
		pass.SetPipeline(res.vecPipe)
		pass.SetBindGroup(0, res.vecUniformBG, off)
		pass.SetVertexBuffer(0, res.vecBuf, 0)
		pass.Draw(uint32(len(verts)/6), 0)
	}
}

func strokePressureScale(p float64) float64 {
	if p <= 0 {
		return 1.0
	}
	if p > 1 {
		p = 1
	}
	return 0.35 + p*1.15
}

func appendVertex(out *[]float32, x, y float32, c [4]float32) {
	*out = append(*out, x, y, c[0], c[1], c[2], c[3])
}

func appendThickSegment(out *[]float32, x0, y0, x1, y1, r0, r1 float32, c [4]float32) {
	dx := x1 - x0
	dy := y1 - y0
	dist := float32(math.Hypot(float64(dx), float64(dy)))
	if dist < 0.001 {
		return
	}
	nx := -dy / dist
	ny := dx / dist
	ax, ay := x0+nx*r0, y0+ny*r0
	bx, by := x0-nx*r0, y0-ny*r0
	cx, cy := x1+nx*r1, y1+ny*r1
	dx2, dy2 := x1-nx*r1, y1-ny*r1
	appendVertex(out, ax, ay, c)
	appendVertex(out, bx, by, c)
	appendVertex(out, cx, cy, c)
	appendVertex(out, bx, by, c)
	appendVertex(out, dx2, dy2, c)
	appendVertex(out, cx, cy, c)
}

func appendDisc(out *[]float32, cx, cy, r float32, c [4]float32) {
	if r < 0.5 {
		return
	}
	const segs = 8
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2 * math.Pi / segs
		a1 := float64(i+1) * 2 * math.Pi / segs
		appendVertex(out, cx, cy, c)
		appendVertex(out, cx+float32(math.Cos(a0))*r, cy+float32(math.Sin(a0))*r, c)
		appendVertex(out, cx+float32(math.Cos(a1))*r, cy+float32(math.Sin(a1))*r, c)
	}
}

func appendRectFill(out *[]float32, x0, y0, x1, y1 float32, c [4]float32) {
	appendVertex(out, x0, y0, c)
	appendVertex(out, x1, y0, c)
	appendVertex(out, x1, y1, c)
	appendVertex(out, x0, y0, c)
	appendVertex(out, x1, y1, c)
	appendVertex(out, x0, y1, c)
}

func c2dFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case uint32:
		return float64(x)
	default:
		return 0
	}
}

func c2dInt(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case float64:
		return int64(x)
	case float32:
		return int64(x)
	case uint32:
		return int64(x)
	default:
		return 0
	}
}

func parseCanvas2DColor(raw any, fallback [4]float32) [4]float32 {
	if s, ok := raw.(string); ok {
		s = strings.TrimSpace(strings.TrimPrefix(s, "#"))
		if len(s) == 6 || len(s) == 8 {
			r, err1 := strconv.ParseUint(s[0:2], 16, 8)
			g, err2 := strconv.ParseUint(s[2:4], 16, 8)
			b, err3 := strconv.ParseUint(s[4:6], 16, 8)
			a := uint64(255)
			if len(s) == 8 {
				if parsedA, err4 := strconv.ParseUint(s[6:8], 16, 8); err4 == nil {
					a = parsedA
				}
			}
			if err1 == nil && err2 == nil && err3 == nil {
				return [4]float32{float32(r) / 255, float32(g) / 255, float32(b) / 255, float32(a) / 255}
			}
		}
		return fallback
	}
	if arr, ok := raw.([]any); ok && len(arr) >= 3 {
		out := fallback
		for i := 0; i < len(arr) && i < 4; i++ {
			out[i] = float32(c2dFloat(arr[i]))
		}
		return out
	}
	return fallback
}

func parsePluginCanvas2DScene(raw any) *pluginCanvas2DScene {
	m, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	scene := &pluginCanvas2DScene{
		CamZoom:     1,
		ShowGrid:    true,
		GridSpacing: 28,
		BGColor:     [4]float32{0.09, 0.095, 0.11, 1},
		DotColor:    [4]float32{0.45, 0.48, 0.55, 0.32},
	}
	if cam, ok := m["camera"].(map[string]any); ok {
		scene.CamX = c2dFloat(cam["x"])
		scene.CamY = c2dFloat(cam["y"])
		if z := c2dFloat(cam["zoom"]); z > 0 {
			scene.CamZoom = z
		}
	}
	if v, ok := m["showGrid"].(bool); ok {
		scene.ShowGrid = v
	}
	if v := c2dFloat(m["gridSpacing"]); v > 0 {
		scene.GridSpacing = v
	}
	isAutoColor := func(raw any) bool {
		if raw == nil {
			return true
		}
		if s, ok := raw.(string); ok {
			t := strings.ToLower(strings.TrimSpace(s))
			return t == "" || t == "auto" || t == "theme"
		}
		return false
	}
	scene.UseThemeBG = isAutoColor(m["bgColor"])
	scene.UseThemeDot = isAutoColor(m["dotColor"])
	scene.BGColor = parseCanvas2DColor(m["bgColor"], scene.BGColor)
	scene.DotColor = parseCanvas2DColor(m["dotColor"], scene.DotColor)

	parseCards := func(rawList any) []pluginCanvas2DCard {
		arr, ok := rawList.([]any)
		if !ok {
			return nil
		}
		out := make([]pluginCanvas2DCard, 0, len(arr))
		for _, item := range arr {
			cm, ok := item.(map[string]any)
			if !ok {
				continue
			}
			card := pluginCanvas2DCard{
				X:           c2dFloat(cm["x"]),
				Y:           c2dFloat(cm["y"]),
				W:           c2dFloat(cm["w"]),
				H:           c2dFloat(cm["h"]),
				Radius:      c2dFloat(cm["radius"]),
				Fill:        parseCanvas2DColor(cm["fill"], [4]float32{0.15, 0.16, 0.19, 1}),
				BorderColor: parseCanvas2DColor(cm["borderColor"], [4]float32{0.35, 0.38, 0.45, 0.6}),
				BorderWidth: c2dFloat(cm["borderWidth"]),
				Texture:     uint32(c2dInt(cm["texture"])),
				TexAspect:   c2dFloat(cm["texAspect"]),
			}
			if card.Radius <= 0 {
				card.Radius = 10
			}
			out = append(out, card)
		}
		return out
	}
	scene.Groups = parseCards(m["groups"])
	scene.Cards = parseCards(m["cards"])

	if handles, ok := m["handles"].([]any); ok {
		for _, item := range handles {
			hm, ok := item.(map[string]any)
			if !ok {
				continue
			}
			rad := c2dFloat(hm["radius"])
			if rad <= 0 {
				rad = 5
			}
			thick := c2dFloat(hm["thickness"])
			if thick <= 0 {
				thick = 1.8
			}
			scene.Handles = append(scene.Handles, pluginCanvas2DHandle{
				X:         c2dFloat(hm["x"]),
				Y:         c2dFloat(hm["y"]),
				Radius:    rad,
				Thickness: thick,
				Fill:      parseCanvas2DColor(hm["fill"], [4]float32{1, 1, 1, 1}),
				Border:    parseCanvas2DColor(hm["borderColor"], [4]float32{0.95, 0.45, 0.15, 1}),
			})
		}
	}
	if edges, ok := m["edges"].([]any); ok {
		for _, item := range edges {
			em, ok := item.(map[string]any)
			if !ok {
				continue
			}
			edge := pluginCanvas2DEdge{
				X0:    c2dFloat(em["x0"]),
				Y0:    c2dFloat(em["y0"]),
				X1:    c2dFloat(em["x1"]),
				Y1:    c2dFloat(em["y1"]),
				Color: parseCanvas2DColor(em["color"], [4]float32{0.45, 0.65, 1, 0.85}),
				Width: c2dFloat(em["width"]),
			}
			if edge.Width <= 0 {
				edge.Width = 2.5
			}
			scene.Edges = append(scene.Edges, edge)
		}
	}
	if strokes, ok := m["strokes"].([]any); ok {
		for _, item := range strokes {
			sm, ok := item.(map[string]any)
			if !ok {
				continue
			}
			stroke := pluginCanvas2DStroke{
				Color:   parseCanvas2DColor(sm["color"], [4]float32{0.94, 0.27, 0.27, 1}),
				Width:   c2dFloat(sm["width"]),
				Opacity: c2dFloat(sm["opacity"]),
			}
			stroke.Tool, _ = sm["tool"].(string)
			if stroke.Width <= 0 {
				stroke.Width = 4
			}
			if stroke.Opacity <= 0 {
				stroke.Opacity = 1
			}
			if pts, ok := sm["points"].([]any); ok {
				stroke.Points = make([]pluginCanvas2DStrokePoint, 0, len(pts))
				for _, pt := range pts {
					pm, ok := pt.(map[string]any)
					if !ok {
						continue
					}
					stroke.Points = append(stroke.Points, pluginCanvas2DStrokePoint{
						X: c2dFloat(pm["x"]),
						Y: c2dFloat(pm["y"]),
						P: c2dFloat(pm["p"]),
					})
				}
			}
			scene.Strokes = append(scene.Strokes, stroke)
		}
	}
	if mq, ok := m["marquee"].(map[string]any); ok {
		scene.Marquee = pluginCanvas2DMarquee{
			Active:      true,
			X0:          c2dFloat(mq["x0"]),
			Y0:          c2dFloat(mq["y0"]),
			X1:          c2dFloat(mq["x1"]),
			Y1:          c2dFloat(mq["y1"]),
			Fill:        parseCanvas2DColor(mq["fill"], [4]float32{0.3, 0.55, 1, 0.14}),
			BorderColor: parseCanvas2DColor(mq["borderColor"], [4]float32{0.4, 0.65, 1, 0.85}),
		}
	}
	return scene
}
