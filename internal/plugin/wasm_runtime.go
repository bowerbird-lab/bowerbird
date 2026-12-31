package plugin

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"bowerbird/core"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

type wasmStateKey struct{}

type cachedOpenFile struct {
	file *os.File
	size int64
}

type WasmThumbnailResult struct {
	Image   *image.RGBA
	Encoded []byte
	Width   int
	Height  int
}

type wasmHostCallState struct {
	host                *Host
	plugin              *Plugin
	session             *WasmNativeSession
	hook                string
	allowedAssetPath    string
	extraCall           func(method string, args map[string]any) (any, error)
	onCapsules          func(raw []byte) error
	onAppendBaked       func(raw []byte) error
	onLiveReset         func() error
	onLiveAppend        func(raw []byte) error
	onSetCamera         func(x, y, zoom float64) error
	onAnimateCamera     func(x, y, zoom, durationMs float64) error
	onSetMarquee        func(active bool, x0, y0, x1, y1 float32) error
	onSetCardRects      func(raw []byte) error
	onSetCoalesce       func(enabled bool)
	onSetRGBA           func(raw []byte, width, height int) error
	onSetImage          func(raw []byte) error
	onSetThumbFallback  func() error
	onScene3DTransforms func(raw []byte) error
	onScene3DCamera     func(pos, target [3]float64, fov float64) error
	onScene3DColors     func(raw []byte) error
	onScene3DScene      func(scene *Scene3DData) error
	onGPUCreateBuffer   func(usage uint32, size uint64, data []byte) uint32
	onGPUWriteBuffer    func(handle uint32, offset uint64, data []byte) error
	dispatchEvent       func(ev map[string]any)
	assetMu             sync.Mutex
	assetFile           *os.File
	assetSize           int64
	assetOpened         bool
	openFiles           map[string]*cachedOpenFile
	sceneStream         *Scene3DData
	thumbResult         *WasmThumbnailResult
}

func (st *wasmHostCallState) ensureAssetFile() (*os.File, int64, error) {
	st.assetMu.Lock()
	defer st.assetMu.Unlock()
	if st.assetOpened {
		if st.assetFile == nil {
			return nil, 0, errors.New("asset file unavailable")
		}
		return st.assetFile, st.assetSize, nil
	}
	st.assetOpened = true
	if st.plugin == nil || !hasAssetPermission(st.plugin.Manifest, "read") {
		return nil, 0, errors.New("asset read permission denied")
	}
	p := strings.TrimSpace(st.allowedAssetPath)
	if p == "" {
		return nil, 0, errors.New("asset path unavailable")
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, 0, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, 0, err
	}
	st.assetFile = f
	st.assetSize = info.Size()
	return f, st.assetSize, nil
}

func (st *wasmHostCallState) ensureOpenFile(rawPath string) (*os.File, int64, error) {
	if st == nil || st.host == nil || st.plugin == nil {
		return nil, 0, errors.New("host state unavailable")
	}
	resolved, err := st.host.resolveAllowedReadPath(st, rawPath)
	if err != nil {
		return nil, 0, err
	}
	st.assetMu.Lock()
	defer st.assetMu.Unlock()
	if st.assetFile != nil && st.allowedAssetPath != "" {
		if cleanAllowed, err := filepath.Abs(filepath.Clean(st.allowedAssetPath)); err == nil && cleanAllowed == resolved {
			return st.assetFile, st.assetSize, nil
		}
	}
	if cached, ok := st.openFiles[resolved]; ok && cached != nil && cached.file != nil {
		return cached.file, cached.size, nil
	}
	f, err := os.Open(resolved)
	if err != nil {
		return nil, 0, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, 0, err
	}
	if st.openFiles == nil {
		st.openFiles = make(map[string]*cachedOpenFile, 4)
	}
	if len(st.openFiles) >= 8 {
		for k, old := range st.openFiles {
			if old != nil && old.file != nil {
				_ = old.file.Close()
			}
			delete(st.openFiles, k)
			break
		}
	}
	st.openFiles[resolved] = &cachedOpenFile{file: f, size: info.Size()}
	return f, info.Size(), nil
}

func (st *wasmHostCallState) closeAssetFile() {
	st.assetMu.Lock()
	f := st.assetFile
	st.assetFile = nil
	st.assetSize = 0
	st.assetOpened = false
	openMap := st.openFiles
	st.openFiles = nil
	st.sceneStream = nil
	st.thumbResult = nil
	st.assetMu.Unlock()
	if f != nil {
		_ = f.Close()
	}
	for _, entry := range openMap {
		if entry != nil && entry.file != nil {
			_ = entry.file.Close()
		}
	}
}

type cachedWasmModule struct {
	modTime  time.Time
	size     int64
	compiled wazero.CompiledModule
}

type wasmPool struct {
	mu       sync.Mutex
	cacheDir string
	runtime  wazero.Runtime
	modules  map[string]cachedWasmModule
}

func newWasmPool(cacheDir string) *wasmPool {
	return &wasmPool{
		cacheDir: cacheDir,
		modules:  make(map[string]cachedWasmModule),
	}
}

func IsWasmEntry(p *Plugin, relPath string) bool {
	if strings.HasSuffix(strings.ToLower(strings.TrimSpace(relPath)), ".wasm") {
		return true
	}
	return p != nil && strings.EqualFold(strings.TrimSpace(p.Manifest.Runtime), "wasm")
}

func (wp *wasmPool) ensureRuntime(ctx context.Context) (wazero.Runtime, error) {
	wp.mu.Lock()
	defer wp.mu.Unlock()
	if wp.runtime != nil {
		return wp.runtime, nil
	}
	cfg := wazero.NewRuntimeConfig().WithCloseOnContextDone(false)
	if strings.TrimSpace(wp.cacheDir) != "" {
		_ = os.MkdirAll(wp.cacheDir, 0o755)
		if cc, err := wazero.NewCompilationCacheWithDir(wp.cacheDir); err == nil {
			cfg = cfg.WithCompilationCache(cc)
		}
	}
	r := wazero.NewRuntimeWithConfig(ctx, cfg)
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, r); err != nil {
		_ = r.Close(ctx)
		return nil, err
	}
	_, err := r.NewHostModuleBuilder("bowerbird").
		NewFunctionBuilder().
		WithFunc(wasmHostCallTrampoline).
		Export("host_call").
		NewFunctionBuilder().
		WithFunc(wasmGPUSubmitCapsulesTrampoline).
		Export("gpu_submit_capsules").
		NewFunctionBuilder().
		WithFunc(wasmGPUAppendBakedCapsulesTrampoline).
		Export("gpu_append_baked_capsules").
		NewFunctionBuilder().
		WithFunc(wasmGPULiveResetTrampoline).
		Export("gpu_live_reset").
		NewFunctionBuilder().
		WithFunc(wasmGPULiveAppendTrampoline).
		Export("gpu_live_append").
		NewFunctionBuilder().
		WithFunc(wasmGPUSetCameraTrampoline).
		Export("gpu_set_camera").
		NewFunctionBuilder().
		WithFunc(wasmGPUAnimateCameraTrampoline).
		Export("gpu_animate_camera").
		NewFunctionBuilder().
		WithFunc(wasmGPUSetMarqueeTrampoline).
		Export("gpu_set_marquee").
		NewFunctionBuilder().
		WithFunc(wasmGPUSetCardRectsTrampoline).
		Export("gpu_set_card_rects").
		NewFunctionBuilder().
		WithFunc(wasmScene3DSetTransformsBinTrampoline).
		Export("scene3d_set_transforms_bin").
		NewFunctionBuilder().
		WithFunc(wasmInputSetCoalesceTrampoline).
		Export("input_set_coalesce").
		NewFunctionBuilder().
		WithFunc(wasmGPUSetRGBATrampoline).
		Export("gpu_set_rgba").
		NewFunctionBuilder().
		WithFunc(wasmGPUSetImageTrampoline).
		Export("gpu_set_image").
		NewFunctionBuilder().
		WithFunc(wasmGPUSetImageFromAssetTrampoline).
		Export("gpu_set_image_from_asset").
		NewFunctionBuilder().
		WithFunc(wasmGPUSetThumbFallbackTrampoline).
		Export("gpu_set_thumb_fallback").
		NewFunctionBuilder().
		WithFunc(wasmAssetSizeTrampoline).
		Export("asset_size").
		NewFunctionBuilder().
		WithFunc(wasmAssetReadTrampoline).
		Export("asset_read").
		NewFunctionBuilder().
		WithFunc(wasmFSSizeTrampoline).
		Export("fs_size").
		NewFunctionBuilder().
		WithFunc(wasmFSReadRangeTrampoline).
		Export("fs_read_range").
		NewFunctionBuilder().
		WithFunc(wasmThumbSetRGBATrampoline).
		Export("thumb_set_rgba").
		NewFunctionBuilder().
		WithFunc(wasmThumbSetEncodedTrampoline).
		Export("thumb_set_encoded").
		NewFunctionBuilder().
		WithFunc(wasmThumbSetEncodedFromFileTrampoline).
		Export("thumb_set_encoded_from_file").
		NewFunctionBuilder().
		WithFunc(wasmScene3DBeginTrampoline).
		Export("scene3d_begin").
		NewFunctionBuilder().
		WithFunc(wasmScene3DUploadMeshTrampoline).
		Export("scene3d_upload_mesh").
		NewFunctionBuilder().
		WithFunc(wasmScene3DUploadTextureFromAssetTrampoline).
		Export("scene3d_upload_texture_from_asset").
		NewFunctionBuilder().
		WithFunc(wasmScene3DUploadTextureFromFileTrampoline).
		Export("scene3d_upload_texture_from_file").
		NewFunctionBuilder().
		WithFunc(wasmScene3DUploadTextureTrampoline).
		Export("scene3d_upload_texture").
		NewFunctionBuilder().
		WithFunc(wasmScene3DUploadItemTextureTrampoline).
		Export("scene3d_upload_item_texture").
		NewFunctionBuilder().
		WithFunc(wasmScene3DAddPrimTrampoline).
		Export("scene3d_add_prim").
		NewFunctionBuilder().
		WithFunc(wasmScene3DCommitTrampoline).
		Export("scene3d_commit").
		NewFunctionBuilder().
		WithFunc(wasmScene3DRenderThumbTrampoline).
		Export("scene3d_render_thumb").
		NewFunctionBuilder().
		WithFunc(wasmScene3DSetCameraBinTrampoline).
		Export("scene3d_set_camera_bin").
		NewFunctionBuilder().
		WithFunc(wasmScene3DSetColorsBinTrampoline).
		Export("scene3d_set_colors_bin").
		NewFunctionBuilder().
		WithFunc(wasmGPUCreateBufferTrampoline).
		Export("gpu_create_buffer").
		NewFunctionBuilder().
		WithFunc(wasmGPUWriteBufferTrampoline).
		Export("gpu_write_buffer").
		Instantiate(ctx)
	if err != nil {
		_ = r.Close(ctx)
		return nil, err
	}
	wp.runtime = r
	return r, nil
}

func (wp *wasmPool) compileFile(ctx context.Context, absPath string) (wazero.Runtime, wazero.CompiledModule, error) {
	info, err := os.Stat(absPath)
	if err != nil {
		return nil, nil, err
	}
	r, err := wp.ensureRuntime(ctx)
	if err != nil {
		return nil, nil, err
	}
	wp.mu.Lock()
	if cached, ok := wp.modules[absPath]; ok && cached.modTime.Equal(info.ModTime()) && cached.size == info.Size() {
		wp.mu.Unlock()
		return r, cached.compiled, nil
	}
	wp.mu.Unlock()

	raw, err := os.ReadFile(absPath)
	if err != nil {
		return nil, nil, err
	}
	compiled, err := r.CompileModule(ctx, raw)
	if err != nil {
		return nil, nil, err
	}
	wp.mu.Lock()
	if prev, ok := wp.modules[absPath]; ok && prev.compiled != nil {
		_ = prev.compiled.Close(context.Background())
	}
	wp.modules[absPath] = cachedWasmModule{
		modTime:  info.ModTime(),
		size:     info.Size(),
		compiled: compiled,
	}
	wp.mu.Unlock()
	return r, compiled, nil
}

func (wp *wasmPool) evictDir(dir string) int {
	if wp == nil || strings.TrimSpace(dir) == "" {
		return 0
	}
	wp.mu.Lock()
	var toClose []wazero.CompiledModule
	for p, entry := range wp.modules {
		if isPathWithinRoot(p, dir) {
			if entry.compiled != nil {
				toClose = append(toClose, entry.compiled)
			}
			delete(wp.modules, p)
		}
	}
	wp.mu.Unlock()
	for _, mod := range toClose {
		_ = mod.Close(context.Background())
	}
	return len(toClose)
}

func (wp *wasmPool) snapshotForDir(dir string) (int, int64) {
	if wp == nil || strings.TrimSpace(dir) == "" {
		return 0, 0
	}
	wp.mu.Lock()
	defer wp.mu.Unlock()
	var count int
	var total int64
	for p, entry := range wp.modules {
		if isPathWithinRoot(p, dir) {
			count++
			total += entry.size
		}
	}
	return count, total
}

func (wp *wasmPool) closeAll() {
	if wp == nil {
		return
	}
	wp.mu.Lock()
	r := wp.runtime
	wp.runtime = nil
	wp.modules = make(map[string]cachedWasmModule)
	wp.mu.Unlock()
	if r != nil {
		_ = r.Close(context.Background())
	}
}

func packWasmPtrLen(ptr, length uint32) uint64 {
	return (uint64(ptr) << 32) | uint64(length)
}

func unpackWasmPtrLen(v uint64) (uint32, uint32) {
	return uint32(v >> 32), uint32(v & 0xFFFFFFFF)
}

func writeToWasmGuest(ctx context.Context, mod api.Module, data []byte) (uint32, uint32, error) {
	if len(data) == 0 {
		return 0, 0, nil
	}
	allocFn := mod.ExportedFunction("bb_alloc")
	if allocFn == nil {
		return 0, 0, errors.New("wasm plugin missing exported bb_alloc(size)")
	}
	res, err := allocFn.Call(ctx, uint64(len(data)))
	if err != nil || len(res) == 0 {
		if err == nil {
			err = errors.New("bb_alloc returned no pointer")
		}
		return 0, 0, err
	}
	ptr := uint32(res[0])
	if !mod.Memory().Write(ptr, data) {
		return 0, 0, fmt.Errorf("wasm memory write out of range (ptr=%d len=%d)", ptr, len(data))
	}
	return ptr, uint32(len(data)), nil
}

func readFromWasmGuest(mod api.Module, ptr, length uint32) ([]byte, error) {
	if length == 0 {
		return nil, nil
	}
	raw, ok := mod.Memory().Read(ptr, length)
	if !ok {
		return nil, fmt.Errorf("wasm memory read out of range (ptr=%d len=%d)", ptr, length)
	}
	copied := make([]byte, len(raw))
	copy(copied, raw)
	return copied, nil
}

func wasmHostCallTrampoline(ctx context.Context, mod api.Module, methodPtr, methodLen, argPtr, argLen uint32) uint64 {
	writeResp := func(ok bool, result any, errMsg string) uint64 {
		payload := map[string]any{"ok": ok}
		if ok {
			payload["result"] = result
		} else {
			payload["error"] = errMsg
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			raw = []byte(`{"ok":false,"error":"marshal host response failed"}`)
		}
		p, n, err := writeToWasmGuest(ctx, mod, raw)
		if err != nil {
			return 0
		}
		return packWasmPtrLen(p, n)
	}

	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.host == nil || state.plugin == nil {
		return writeResp(false, nil, "wasm host state unavailable")
	}

	methodBytes, err := readFromWasmGuest(mod, methodPtr, methodLen)
	if err != nil {
		return writeResp(false, nil, err.Error())
	}
	method := strings.TrimSpace(string(methodBytes))

	argBytes, err := readFromWasmGuest(mod, argPtr, argLen)
	if err != nil {
		return writeResp(false, nil, err.Error())
	}
	var args map[string]any
	if len(argBytes) > 0 {
		if err := json.Unmarshal(argBytes, &args); err != nil {
			return writeResp(false, nil, "invalid host_call json args: "+err.Error())
		}
	}
	if args == nil {
		args = map[string]any{}
	}

	res, err := dispatchWasmHostCall(ctx, state, method, args)
	if err != nil {
		state.host.logPlugin("error", state.plugin, "wasm host_call "+method, err.Error(), 0)
		return writeResp(false, nil, err.Error())
	}
	return writeResp(true, res, "")
}

func wasmGPUSubmitCapsulesTrampoline(ctx context.Context, mod api.Module, ptr, byteLen uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.onCapsules == nil {
		return -1
	}
	if byteLen == 0 {
		if err := state.onCapsules(nil); err != nil {
			return -1
		}
		return 0
	}
	raw, ok := mod.Memory().Read(ptr, byteLen)
	if !ok {
		return -1
	}
	if err := state.onCapsules(raw); err != nil {
		return -1
	}
	return 0
}

func wasmGPUAppendBakedCapsulesTrampoline(ctx context.Context, mod api.Module, ptr, byteLen uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.onAppendBaked == nil {
		return -1
	}
	if byteLen == 0 {
		return 0
	}
	raw, ok := mod.Memory().Read(ptr, byteLen)
	if !ok {
		return -1
	}
	if err := state.onAppendBaked(raw); err != nil {
		return -1
	}
	return 0
}

func wasmGPULiveResetTrampoline(ctx context.Context, _ api.Module) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.onLiveReset == nil {
		return -1
	}
	if err := state.onLiveReset(); err != nil {
		return -1
	}
	return 0
}

func wasmGPULiveAppendTrampoline(ctx context.Context, mod api.Module, ptr, byteLen uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.onLiveAppend == nil {
		return -1
	}
	if byteLen == 0 {
		return 0
	}
	raw, ok := mod.Memory().Read(ptr, byteLen)
	if !ok {
		return -1
	}
	if err := state.onLiveAppend(raw); err != nil {
		return -1
	}
	return 0
}

func wasmGPUSetCameraTrampoline(ctx context.Context, _ api.Module, xBits, yBits, zoomBits uint64) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.onSetCamera == nil {
		return -1
	}
	if err := state.onSetCamera(math.Float64frombits(xBits), math.Float64frombits(yBits), math.Float64frombits(zoomBits)); err != nil {
		return -1
	}
	return 0
}

func wasmGPUAnimateCameraTrampoline(ctx context.Context, _ api.Module, xBits, yBits, zoomBits, durationMsBits uint64) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.onAnimateCamera == nil {
		return -1
	}
	if err := state.onAnimateCamera(
		math.Float64frombits(xBits),
		math.Float64frombits(yBits),
		math.Float64frombits(zoomBits),
		math.Float64frombits(durationMsBits),
	); err != nil {
		return -1
	}
	return 0
}

func wasmGPUSetMarqueeTrampoline(ctx context.Context, _ api.Module, active, x0Bits, y0Bits, x1Bits, y1Bits uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.onSetMarquee == nil {
		return -1
	}
	if err := state.onSetMarquee(
		active != 0,
		math.Float32frombits(x0Bits),
		math.Float32frombits(y0Bits),
		math.Float32frombits(x1Bits),
		math.Float32frombits(y1Bits),
	); err != nil {
		return -1
	}
	return 0
}

func wasmGPUSetCardRectsTrampoline(ctx context.Context, mod api.Module, ptr, byteLen uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.onSetCardRects == nil {
		return -1
	}
	if byteLen == 0 {
		return 0
	}
	raw, ok := mod.Memory().Read(ptr, byteLen)
	if !ok {
		return -1
	}
	if err := state.onSetCardRects(raw); err != nil {
		return -1
	}
	return 0
}

func wasmScene3DSetTransformsBinTrampoline(ctx context.Context, mod api.Module, ptr, byteLen uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.onScene3DTransforms == nil {
		return -1
	}
	if byteLen == 0 {
		return 0
	}
	raw, ok := mod.Memory().Read(ptr, byteLen)
	if !ok {
		return -1
	}
	if err := state.onScene3DTransforms(raw); err != nil {
		return -1
	}
	return 0
}

func wasmGPUCreateBufferTrampoline(ctx context.Context, mod api.Module, usage, size, dataPtr, dataLen uint32) uint32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.onGPUCreateBuffer == nil {
		return 0
	}
	var data []byte
	if dataLen > 0 {
		raw, ok := mod.Memory().Read(dataPtr, dataLen)
		if !ok {
			return 0
		}
		data = make([]byte, len(raw))
		copy(data, raw)
	}
	return state.onGPUCreateBuffer(usage, uint64(size), data)
}

func wasmGPUWriteBufferTrampoline(ctx context.Context, mod api.Module, handle, offset, dataPtr, dataLen uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.onGPUWriteBuffer == nil || handle == 0 {
		return -1
	}
	if dataLen == 0 {
		return 0
	}
	raw, ok := mod.Memory().Read(dataPtr, dataLen)
	if !ok {
		return -1
	}
	cp := make([]byte, len(raw))
	copy(cp, raw)
	if err := state.onGPUWriteBuffer(handle, uint64(offset), cp); err != nil {
		return -1
	}
	return 0
}

const maxStreamTextureBytes = 64 << 20

func wasmAssetSizeTrampoline(ctx context.Context, _ api.Module) uint64 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil {
		return 0
	}
	_, sz, err := state.ensureAssetFile()
	if err != nil || sz < 0 {
		return 0
	}
	return uint64(sz)
}

func wasmAssetReadTrampoline(ctx context.Context, mod api.Module, offset uint64, dstPtr, dstLen uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || dstLen == 0 {
		return 0
	}
	f, _, err := state.ensureAssetFile()
	if err != nil {
		return -1
	}
	dst, ok := mod.Memory().Read(dstPtr, dstLen)
	if !ok {
		return -1
	}
	n, err := f.ReadAt(dst, int64(offset))
	if err != nil && n == 0 {
		return 0
	}
	return int32(n)
}

func (h *Host) resolveAllowedReadPath(state *wasmHostCallState, target string) (string, error) {
	p := state.plugin
	if !hasFSPermission(p.Manifest, "read") && !hasAssetPermission(p.Manifest, "read") {
		return "", errors.New("fs read permission not granted")
	}
	if hasAssetPermission(p.Manifest, "read") && state.allowedAssetPath != "" {
		cleanTarget, err1 := filepath.Abs(filepath.Clean(strings.TrimSpace(target)))
		cleanAllowed, err2 := filepath.Abs(filepath.Clean(state.allowedAssetPath))
		if err1 == nil && err2 == nil && (cleanTarget == cleanAllowed || isPathWithinRoot(cleanTarget, filepath.Dir(cleanAllowed))) {
			return cleanTarget, nil
		}
	}
	if hasAssetPermission(p.Manifest, "read") {
		if libPath := h.activeLibraryPath(); libPath != "" {
			if cleanTarget, err := filepath.Abs(filepath.Clean(strings.TrimSpace(target))); err == nil && isPathWithinRoot(cleanTarget, libPath) {
				return cleanTarget, nil
			}
		}
	}
	return h.resolvePluginFSPath(p, target, false)
}

func wasmFSSizeTrampoline(ctx context.Context, mod api.Module, pathPtr, pathLen uint32) uint64 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || pathLen == 0 {
		return 0
	}
	pathBytes, ok := mod.Memory().Read(pathPtr, pathLen)
	if !ok {
		return 0
	}
	_, sz, err := state.ensureOpenFile(string(pathBytes))
	if err != nil || sz < 0 {
		return 0
	}
	return uint64(sz)
}

func wasmFSReadRangeTrampoline(ctx context.Context, mod api.Module, pathPtr, pathLen uint32, offset uint64, dstPtr, dstLen uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || pathLen == 0 {
		return -1
	}
	pathBytes, ok := mod.Memory().Read(pathPtr, pathLen)
	if !ok {
		return -1
	}
	f, sz, err := state.ensureOpenFile(string(pathBytes))
	if err != nil {
		return -1
	}
	if dstLen == 0 {
		if sz > math.MaxInt32 {
			return math.MaxInt32
		}
		return int32(sz)
	}
	dst, ok := mod.Memory().Read(dstPtr, dstLen)
	if !ok {
		return -1
	}
	n, err := f.ReadAt(dst, int64(offset))
	if err != nil && n == 0 {
		return 0
	}
	return int32(n)
}

func wasmGPUSetImageTrampoline(ctx context.Context, mod api.Module, ptr, byteLen uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.onSetImage == nil || byteLen == 0 || byteLen > maxStreamTextureBytes {
		return -1
	}
	raw, ok := mod.Memory().Read(ptr, byteLen)
	if !ok {
		return -1
	}
	cp := make([]byte, len(raw))
	copy(cp, raw)
	if err := state.onSetImage(cp); err != nil {
		return -1
	}
	return 0
}

func wasmGPUSetImageFromAssetTrampoline(ctx context.Context, _ api.Module, offset, length uint64) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.onSetImage == nil || length == 0 || length > maxStreamTextureBytes {
		return -1
	}
	f, sz, err := state.ensureAssetFile()
	if err != nil || int64(offset) < 0 || int64(offset) >= sz {
		return -1
	}
	readLen := int64(length)
	if int64(offset)+readLen > sz {
		readLen = sz - int64(offset)
	}
	if readLen <= 0 {
		return -1
	}
	buf := make([]byte, readLen)
	n, err := f.ReadAt(buf, int64(offset))
	if n <= 0 && err != nil {
		return -1
	}
	if err := state.onSetImage(buf[:n]); err != nil {
		return -1
	}
	return 0
}

func wasmGPUSetThumbFallbackTrampoline(ctx context.Context, _ api.Module) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.onSetThumbFallback == nil {
		return -1
	}
	if err := state.onSetThumbFallback(); err != nil {
		return -1
	}
	return 0
}

func wasmThumbSetRGBATrampoline(ctx context.Context, mod api.Module, ptr, byteLen, w, h, origW, origH uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || w == 0 || h == 0 {
		return -1
	}
	want := uint64(w) * uint64(h) * 4
	if want == 0 || want > maxStreamTextureBytes || uint64(byteLen) < want {
		return -1
	}
	raw, ok := mod.Memory().Read(ptr, uint32(want))
	if !ok {
		return -1
	}
	cp := make([]byte, len(raw))
	copy(cp, raw)
	ow, oh := int(origW), int(origH)
	if ow <= 0 || oh <= 0 {
		ow, oh = int(w), int(h)
	}
	state.thumbResult = &WasmThumbnailResult{
		Image: &image.RGBA{
			Pix:    cp,
			Stride: int(w) * 4,
			Rect:   image.Rect(0, 0, int(w), int(h)),
		},
		Width:  ow,
		Height: oh,
	}
	return 0
}

func wasmThumbSetEncodedTrampoline(ctx context.Context, mod api.Module, ptr, byteLen, origW, origH uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || byteLen == 0 || byteLen > maxStreamTextureBytes {
		return -1
	}
	raw, ok := mod.Memory().Read(ptr, byteLen)
	if !ok {
		return -1
	}
	cp := make([]byte, len(raw))
	copy(cp, raw)
	state.thumbResult = &WasmThumbnailResult{
		Encoded: cp,
		Width:   int(origW),
		Height:  int(origH),
	}
	return 0
}

func wasmThumbSetEncodedFromFileTrampoline(ctx context.Context, mod api.Module, pathPtr, pathLen uint32, offset, length uint64, origW, origH uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || pathLen == 0 || length == 0 || length > maxStreamTextureBytes {
		return -1
	}
	pathBytes, ok := mod.Memory().Read(pathPtr, pathLen)
	if !ok {
		return -1
	}
	f, sz, err := state.ensureOpenFile(string(pathBytes))
	if err != nil || int64(offset) < 0 || int64(offset) >= sz {
		return -1
	}
	readLen := int64(length)
	if int64(offset)+readLen > sz {
		readLen = sz - int64(offset)
	}
	if readLen <= 0 {
		return -1
	}
	buf := make([]byte, readLen)
	n, err := f.ReadAt(buf, int64(offset))
	if n <= 0 && err != nil {
		return -1
	}
	state.thumbResult = &WasmThumbnailResult{
		Encoded: buf[:n],
		Width:   int(origW),
		Height:  int(origH),
	}
	return 0
}

func wasmScene3DBeginTrampoline(ctx context.Context, _ api.Module, meshCount, primCount, texCount, flags uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || (state.onScene3DScene == nil && state.hook != "thumbnail") {
		return -1
	}
	s := &Scene3DData{
		Meshes:     make(map[string]Scene3DMesh, int(meshCount)),
		Primitives: make([]Scene3DPrimitive, 0, int(primCount)),
		Textures:   make([]Scene3DTexture, int(texCount)),
		WorldSpace: (flags & 1) != 0,
	}
	state.sceneStream = s
	return 0
}

func wasmScene3DUploadMeshTrampoline(ctx context.Context, mod api.Module, idPtr, idLen, vertsPtr, vertsBytes, indicesPtr, indicesBytes, indexFmt uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.sceneStream == nil || idLen == 0 || vertsBytes == 0 || indicesBytes == 0 {
		return -1
	}
	if indexFmt != uint32(Scene3DIndexUint32) && indexFmt != uint32(Scene3DIndexUint16) {
		return -1
	}
	if vertsBytes%32 != 0 {
		return -1
	}
	idxStride := uint32(4)
	if indexFmt == uint32(Scene3DIndexUint16) {
		idxStride = 2
	}
	if indicesBytes%idxStride != 0 || indicesBytes/idxStride < 3 {
		return -1
	}
	idBytes, ok := mod.Memory().Read(idPtr, idLen)
	if !ok {
		return -1
	}
	meshID := strings.Clone(string(idBytes))
	vRaw, ok := mod.Memory().Read(vertsPtr, vertsBytes)
	if !ok {
		return -1
	}
	iRaw, ok := mod.Memory().Read(indicesPtr, indicesBytes)
	if !ok {
		return -1
	}
	vCopy := make([]byte, len(vRaw))
	copy(vCopy, vRaw)
	iCopy := make([]byte, len(iRaw))
	copy(iCopy, iRaw)
	state.sceneStream.Meshes[meshID] = Scene3DMesh{
		RawVertices: vCopy,
		RawIndices:  iCopy,
		IndexFormat: uint8(indexFmt),
	}
	return 0
}

func wasmScene3DUploadTextureFromAssetTrampoline(ctx context.Context, _ api.Module, texIdx uint32, offset, length uint64) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.sceneStream == nil {
		return -1
	}
	if int(texIdx) >= len(state.sceneStream.Textures) || length == 0 || length > maxStreamTextureBytes {
		return -1
	}
	f, sz, err := state.ensureAssetFile()
	if err != nil || int64(offset) < 0 || int64(offset) >= sz {
		return -1
	}
	readLen := int64(length)
	if int64(offset)+readLen > sz {
		readLen = sz - int64(offset)
	}
	if readLen <= 0 {
		return -1
	}
	buf := make([]byte, readLen)
	n, err := f.ReadAt(buf, int64(offset))
	if n <= 0 && err != nil {
		return -1
	}
	state.sceneStream.Textures[texIdx] = Scene3DTexture{
		RawImage: buf[:n],
	}
	return 0
}

func wasmScene3DUploadTextureFromFileTrampoline(ctx context.Context, mod api.Module, texIdx, pathPtr, pathLen uint32, offset, length uint64) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.sceneStream == nil || pathLen == 0 {
		return -1
	}
	if int(texIdx) >= len(state.sceneStream.Textures) || length == 0 || length > maxStreamTextureBytes {
		return -1
	}
	pathBytes, ok := mod.Memory().Read(pathPtr, pathLen)
	if !ok {
		return -1
	}
	f, sz, err := state.ensureOpenFile(string(pathBytes))
	if err != nil || int64(offset) < 0 || int64(offset) >= sz {
		return -1
	}
	readLen := int64(length)
	if int64(offset)+readLen > sz {
		readLen = sz - int64(offset)
	}
	if readLen <= 0 {
		return -1
	}
	buf := make([]byte, readLen)
	n, err := f.ReadAt(buf, int64(offset))
	if n <= 0 && err != nil {
		return -1
	}
	state.sceneStream.Textures[texIdx] = Scene3DTexture{
		RawImage: buf[:n],
	}
	return 0
}

func wasmScene3DUploadItemTextureTrampoline(ctx context.Context, mod api.Module, texIdx, itemIDPtr, itemIDLen, kindPtr, kindLen uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.sceneStream == nil || itemIDLen == 0 {
		return -1
	}
	if int(texIdx) >= len(state.sceneStream.Textures) {
		return -1
	}
	idBytes, ok := mod.Memory().Read(itemIDPtr, itemIDLen)
	if !ok {
		return -1
	}
	kind := "thumbnail"
	if kindLen > 0 {
		kb, ok := mod.Memory().Read(kindPtr, kindLen)
		if !ok {
			return -1
		}
		if s := strings.TrimSpace(string(kb)); s != "" {
			kind = strings.Clone(s)
		}
	}
	state.sceneStream.Textures[texIdx] = Scene3DTexture{
		ItemID: strings.Clone(string(idBytes)),
		Kind:   kind,
	}
	return 0
}

func wasmScene3DSetCameraBinTrampoline(ctx context.Context, _ api.Module, pxBits, pyBits, pzBits, txBits, tyBits, tzBits, fovBits uint64) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.onScene3DCamera == nil {
		return -1
	}
	pos := [3]float64{math.Float64frombits(pxBits), math.Float64frombits(pyBits), math.Float64frombits(pzBits)}
	target := [3]float64{math.Float64frombits(txBits), math.Float64frombits(tyBits), math.Float64frombits(tzBits)}
	fov := math.Float64frombits(fovBits)
	if err := state.onScene3DCamera(pos, target, fov); err != nil {
		return -1
	}
	return 0
}

func wasmScene3DSetColorsBinTrampoline(ctx context.Context, mod api.Module, ptr, byteLen uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.onScene3DColors == nil {
		return -1
	}
	if byteLen == 0 {
		return 0
	}
	raw, ok := mod.Memory().Read(ptr, byteLen)
	if !ok {
		return -1
	}
	if err := state.onScene3DColors(raw); err != nil {
		return -1
	}
	return 0
}

func wasmScene3DUploadTextureTrampoline(ctx context.Context, mod api.Module, texIdx, dataPtr, dataLen, width, height, format uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.sceneStream == nil {
		return -1
	}
	if int(texIdx) >= len(state.sceneStream.Textures) || dataLen == 0 || dataLen > maxStreamTextureBytes {
		return -1
	}
	raw, ok := mod.Memory().Read(dataPtr, dataLen)
	if !ok {
		return -1
	}
	cp := make([]byte, len(raw))
	copy(cp, raw)
	if format == 1 {
		if width == 0 || height == 0 || uint64(width)*uint64(height)*4 > uint64(len(cp)) {
			return -1
		}
		state.sceneStream.Textures[texIdx] = Scene3DTexture{
			Width:   int(width),
			Height:  int(height),
			RawRGBA: cp,
		}
		return 0
	}
	state.sceneStream.Textures[texIdx] = Scene3DTexture{
		RawImage: cp,
	}
	return 0
}

func wasmScene3DAddPrimTrampoline(ctx context.Context, mod api.Module, idPtr, idLen, meshIDPtr, meshIDLen, matPtr, colorPtr, texIdx uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.sceneStream == nil || meshIDLen == 0 {
		return -1
	}
	meshIDBytes, ok := mod.Memory().Read(meshIDPtr, meshIDLen)
	if !ok {
		return -1
	}
	prim := Scene3DPrimitive{
		MeshID:       strings.Clone(string(meshIDBytes)),
		BaseColor:    [4]float32{0.82, 0.84, 0.88, 1.0},
		TextureIndex: int(int32(texIdx)),
	}
	if idLen > 0 {
		idBytes, ok := mod.Memory().Read(idPtr, idLen)
		if !ok {
			return -1
		}
		prim.ID = strings.Clone(string(idBytes))
	}
	if matPtr != 0 {
		matBytes, ok := mod.Memory().Read(matPtr, 64)
		if !ok {
			return -1
		}
		prim.HasTransform = true
		for i := 0; i < 16; i++ {
			prim.Transform[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(matBytes[i*4 : i*4+4])))
		}
	}
	if colorPtr != 0 {
		colBytes, ok := mod.Memory().Read(colorPtr, 16)
		if !ok {
			return -1
		}
		for i := 0; i < 4; i++ {
			prim.BaseColor[i] = math.Float32frombits(binary.LittleEndian.Uint32(colBytes[i*4 : i*4+4]))
		}
	}
	state.sceneStream.Primitives = append(state.sceneStream.Primitives, prim)
	return 0
}

func applyScene3DMeta(scene *Scene3DData, mod api.Module, metaPtr, metaLen uint32) bool {
	if metaLen < 48 || metaPtr == 0 {
		return true
	}
	meta, ok := mod.Memory().Read(metaPtr, metaLen)
	if !ok {
		return false
	}
	readF32 := func(off int) float32 {
		return math.Float32frombits(binary.LittleEndian.Uint32(meta[off : off+4]))
	}
	readU32 := func(off int) uint32 {
		return binary.LittleEndian.Uint32(meta[off : off+4])
	}
	scene.BoundsMin = [3]float32{readF32(0), readF32(4), readF32(8)}
	scene.BoundsMax = [3]float32{readF32(12), readF32(16), readF32(20)}
	scene.MeshCount = int(readU32(24))
	scene.VertexCount = int(readU32(28))
	scene.TriangleCount = int(readU32(32))
	scene.MaterialCount = int(readU32(36))
	scene.FarPlane = float64(readF32(40))
	if readU32(44) != 0 && len(meta) >= 76 {
		scene.Camera = &Scene3DCamera{
			Pos:    [3]float64{float64(readF32(48)), float64(readF32(52)), float64(readF32(56))},
			Target: [3]float64{float64(readF32(60)), float64(readF32(64)), float64(readF32(68))},
			FOV:    float64(readF32(72)),
		}
	}
	return true
}

func wasmScene3DCommitTrampoline(ctx context.Context, mod api.Module, metaPtr, metaLen uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.sceneStream == nil || state.onScene3DScene == nil {
		return -1
	}
	scene := state.sceneStream
	state.sceneStream = nil
	if !applyScene3DMeta(scene, mod, metaPtr, metaLen) {
		return -1
	}
	if len(scene.Primitives) == 0 {
		return -1
	}
	if err := state.onScene3DScene(scene); err != nil {
		return -1
	}
	return 0
}

func wasmScene3DRenderThumbTrampoline(ctx context.Context, mod api.Module, width, height, flags, metaPtr, metaLen uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.host == nil || state.sceneStream == nil {
		return -1
	}
	render3D := state.host.currentRender3DSceneFunc()
	if render3D == nil {
		return -1
	}
	scene := state.sceneStream
	state.sceneStream = nil
	if !applyScene3DMeta(scene, mod, metaPtr, metaLen) || len(scene.Primitives) == 0 {
		return -1
	}
	if ctx != nil && ctx.Err() != nil {
		return -1
	}
	showGrid := (flags & 1) != 0
	img, err := render3D(scene, Render3DThumbnailOptions{
		Width:    int(width),
		Height:   int(height),
		ShowGrid: &showGrid,
	})
	if err != nil || img == nil {
		return -1
	}
	b := img.Bounds()
	state.thumbResult = &WasmThumbnailResult{
		Image:  img,
		Width:  b.Dx(),
		Height: b.Dy(),
	}
	return 0
}

func wasmInputSetCoalesceTrampoline(ctx context.Context, _ api.Module, enabled uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state != nil && state.onSetCoalesce != nil {
		state.onSetCoalesce(enabled != 0)
	}
	return 0
}

func wasmGPUSetRGBATrampoline(ctx context.Context, mod api.Module, ptr, byteLen, width, height uint32) int32 {
	state, _ := ctx.Value(wasmStateKey{}).(*wasmHostCallState)
	if state == nil || state.onSetRGBA == nil || width == 0 || height == 0 {
		return -1
	}
	want := uint64(width) * uint64(height) * 4
	if uint64(byteLen) < want {
		return -1
	}
	raw, ok := mod.Memory().Read(ptr, uint32(want))
	if !ok {
		return -1
	}
	copied := make([]byte, len(raw))
	copy(copied, raw)
	if err := state.onSetRGBA(copied, int(width), int(height)); err != nil {
		return -1
	}
	return 0
}

func dispatchWasmHostCall(ctx context.Context, state *wasmHostCallState, method string, args map[string]any) (any, error) {
	h := state.host
	p := state.plugin

	switch method {
	case "log":
		level, _ := args["level"].(string)
		msg, _ := args["message"].(string)
		detail, _ := args["detail"].(string)
		h.logPlugin(level, p, msg, detail, 0)
		return map[string]any{"ok": true}, nil

	case "settings.get":
		key, _ := args["key"].(string)
		return h.GetSetting(p.Manifest.ID, key), nil

	case "settings.all":
		out := make(map[string]string, len(p.Manifest.Settings))
		for _, s := range p.Manifest.Settings {
			out[s.Key] = h.GetSetting(p.Manifest.ID, s.Key)
		}
		return out, nil

	case "storage.get", "storage.set", "storage.remove", "storage.keys", "storage.getAll", "storage.setMany", "storage.clear":
		var origin any
		if state.session != nil {
			origin = state.session
		}
		return h.handleStorageHostCall(p.Manifest.ID, method, args, origin)

	case "sqlite.exec":
		if !p.Manifest.Permissions.SQLite {
			return nil, errors.New("sqlite permission not granted")
		}
		name, _ := args["db"].(string)
		scope, _ := args["scope"].(string)
		sqlStr, _ := args["sql"].(string)
		params, _ := args["params"].([]any)
		dbPath, err := h.resolvePluginSQLitePath(p, name, scope)
		if err != nil {
			return nil, err
		}
		db, err := h.sqlitePool.openFor(p.Manifest.ID, dbPath)
		if err != nil {
			return nil, err
		}
		res, err := db.ExecContext(ctx, sqlStr, params...)
		if err != nil {
			return nil, err
		}
		rowsAffected, _ := res.RowsAffected()
		lastInsertID, _ := res.LastInsertId()
		return map[string]any{"rowsAffected": rowsAffected, "lastInsertId": lastInsertID}, nil

	case "sqlite.query":
		if !p.Manifest.Permissions.SQLite {
			return nil, errors.New("sqlite permission not granted")
		}
		name, _ := args["db"].(string)
		scope, _ := args["scope"].(string)
		sqlStr, _ := args["sql"].(string)
		params, _ := args["params"].([]any)
		dbPath, err := h.resolvePluginSQLitePath(p, name, scope)
		if err != nil {
			return nil, err
		}
		db, err := h.sqlitePool.openFor(p.Manifest.ID, dbPath)
		if err != nil {
			return nil, err
		}
		rows, err := db.QueryContext(ctx, sqlStr, params...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		return scanSQLRows(rows)

	case "fs.readText", "fs.readFile":
		if !hasFSPermission(p.Manifest, "read") && !hasAssetPermission(p.Manifest, "read") {
			return nil, errors.New("fs read permission not granted")
		}
		target, _ := args["path"].(string)
		resolved := ""
		if hasAssetPermission(p.Manifest, "read") && state.allowedAssetPath != "" {
			cleanTarget, err1 := filepath.Abs(filepath.Clean(strings.TrimSpace(target)))
			cleanAllowed, err2 := filepath.Abs(filepath.Clean(state.allowedAssetPath))
			if err1 == nil && err2 == nil && (cleanTarget == cleanAllowed || isPathWithinRoot(cleanTarget, filepath.Dir(cleanAllowed))) {
				resolved = cleanTarget
			}
		}
		if resolved == "" && hasAssetPermission(p.Manifest, "read") {
			if libPath := h.activeLibraryPath(); libPath != "" {
				if cleanTarget, err := filepath.Abs(filepath.Clean(strings.TrimSpace(target))); err == nil && isPathWithinRoot(cleanTarget, libPath) {
					resolved = cleanTarget
				}
			}
		}
		if resolved == "" {
			var err error
			resolved, err = h.resolvePluginFSPath(p, target, false)
			if err != nil {
				return nil, err
			}
		}
		raw, err := os.ReadFile(resolved)
		if err != nil {
			return nil, err
		}
		if method == "fs.readText" {
			return string(raw), nil
		}
		return base64.StdEncoding.EncodeToString(raw), nil

	case "fs.writeText", "fs.writeFile":
		if !hasFSPermission(p.Manifest, "write") {
			return nil, errors.New("fs write permission not granted")
		}
		target, _ := args["path"].(string)
		resolved, err := h.resolvePluginFSPath(p, target, true)
		if err != nil {
			return nil, err
		}
		var data []byte
		if method == "fs.writeText" {
			text, _ := args["content"].(string)
			data = []byte(text)
		} else {
			b64, _ := args["base64"].(string)
			decoded, err := base64.StdEncoding.DecodeString(b64)
			if err != nil {
				return nil, err
			}
			data = decoded
		}
		if err := os.MkdirAll(filepath.Dir(resolved), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(resolved, data, 0o644); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "bytes": len(data)}, nil

	case "library.listItems":
		return h.execLibraryListItems(p, args, "library.listItems")

	case "library.listItemsAsync":
		if state.dispatchEvent == nil {
			return nil, errors.New("library.listItemsAsync requires an active native plugin session")
		}
		if h.currentLibraryBridge() == nil {
			return nil, errors.New("library bridge unavailable")
		}
		reqID := strings.TrimSpace(asString(args["requestId"]))
		if reqID == "" {
			reqID = fmt.Sprintf("lib-%d", h.asyncSeq.Add(1))
		}
		reqArgs := cloneHostArgs(args)
		offset := 0
		if v := toInt64(reqArgs["offset"]); v > 0 {
			offset = int(v)
		}
		limit := 100
		if v := toInt64(reqArgs["limit"]); v > 0 {
			limit = int(v)
		}
		dispatch := state.dispatchEvent
		go func() {
			defer func() {
				if r := recover(); r != nil {
					msg := fmt.Sprintf("library.listItemsAsync panic: %v", r)
					h.logPlugin("error", p, "library.listItemsAsync", msg, 0)
					if ctx.Err() != nil {
						return
					}
					dispatch(map[string]any{
						"type":      "libraryItemsLoaded",
						"requestId": reqID,
						"offset":    offset,
						"limit":     limit,
						"error":     msg,
					})
				}
			}()
			if ctx.Err() != nil {
				return
			}
			res, err := h.execLibraryListItems(p, reqArgs, "library.listItemsAsync")
			if ctx.Err() != nil {
				return
			}
			ev := map[string]any{
				"type":      "libraryItemsLoaded",
				"requestId": reqID,
				"offset":    offset,
				"limit":     limit,
			}
			if err != nil {
				ev["error"] = err.Error()
			} else {
				for k, v := range res {
					ev[k] = v
				}
			}
			dispatch(ev)
		}()
		return map[string]any{
			"ok":        true,
			"async":     true,
			"requestId": reqID,
		}, nil

	case "library.getItem":
		b := h.currentLibraryBridge()
		if b == nil {
			return nil, errors.New("library bridge unavailable")
		}
		id, _ := args["id"].(string)
		return b.GetItem(id)

	case "library.getItems":
		b := h.currentLibraryBridge()
		if b == nil {
			return nil, errors.New("library bridge unavailable")
		}
		ids := parseStringSlice(args["ids"])
		fields := parseStringSlice(args["fields"])
		out := make(map[string]any, len(ids))
		for _, id := range ids {
			if _, seen := out[id]; seen {
				continue
			}
			it, err := b.GetItem(id)
			if err != nil || it == nil {
				continue
			}
			if len(fields) > 0 {
				out[id] = projectItemFields(*it, fields)
			} else {
				out[id] = it
			}
		}
		return out, nil

	case "library.importItem":
		if !hasAssetPermission(p.Manifest, "write") {
			return nil, errors.New("asset write permission denied")
		}
		b := h.currentLibraryBridge()
		if b == nil {
			return nil, errors.New("library bridge unavailable")
		}
		req := LibraryImportRequest{}
		req.Base64, _ = args["base64"].(string)
		req.Filename, _ = args["filename"].(string)
		req.Name, _ = args["name"].(string)
		req.Prompt, _ = args["prompt"].(string)
		req.Note, _ = args["note"].(string)
		if rawTags, ok := args["tags"].([]any); ok {
			for _, t := range rawTags {
				if s, ok := t.(string); ok && strings.TrimSpace(s) != "" {
					req.Tags = append(req.Tags, strings.TrimSpace(s))
				}
			}
		}
		return b.ImportItem(req)

	case "library.createItemVersion":
		if !hasAssetPermission(p.Manifest, "write") {
			return nil, errors.New("asset write permission denied")
		}
		b := h.currentLibraryBridge()
		if b == nil {
			return nil, errors.New("library bridge unavailable")
		}
		itemID, _ := args["itemId"].(string)
		req := LibraryImportRequest{}
		req.Base64, _ = args["base64"].(string)
		req.Filename, _ = args["filename"].(string)
		req.Name, _ = args["name"].(string)
		req.Prompt, _ = args["prompt"].(string)
		req.Note, _ = args["note"].(string)
		req.Source, _ = args["source"].(string)
		return b.CreateItemVersion(strings.TrimSpace(itemID), req)

	case "ai.listProviders", "ai.listModels", "ai.chat", "ai.generateImage", "ai.generateVideo", "ai.request":
		return h.handleAIHostCall(ctx, p, method, args)

	case "render.render2D", "render.render3D", "render.render3DScene", "media.extractVideoFrame":
		return h.handleRenderHostCall(ctx, p, method, args)

	case "tasks.start", "tasks.list", "tasks.get", "tasks.updateMeta", "tasks.ack", "tasks.cancel":
		return h.handleTasksHostCall(p, method, args)

	case "plugins.list":
		if !p.Manifest.Permissions.Plugins {
			return nil, errors.New("plugins permission not granted")
		}
		capFilter := strings.ToLower(strings.TrimSpace(fmt.Sprint(args["capability"])))
		if args["capability"] == nil {
			capFilter = ""
		}
		list := h.Plugins()
		out := make([]map[string]any, 0, len(list))
		for _, pl := range list {
			if pl == nil || !pl.Enabled {
				continue
			}
			if capFilter != "" {
				matched := false
				for _, c := range pl.Manifest.Capabilities {
					if strings.EqualFold(strings.TrimSpace(c), capFilter) {
						matched = true
						break
					}
				}
				if !matched {
					continue
				}
			}
			out = append(out, map[string]any{
				"id":           pl.Manifest.ID,
				"name":         pl.Manifest.Name,
				"version":      pl.Manifest.Version,
				"capabilities": pl.Manifest.Capabilities,
			})
		}
		return out, nil

	case "plugins.call":
		if !p.Manifest.Permissions.Plugins {
			return nil, errors.New("plugins permission not granted")
		}
		target, _ := args["target"].(string)
		svcMethod, _ := args["method"].(string)
		svcArgs, _ := args["args"].(map[string]any)
		return h.CallPluginService(ctx, target, svcMethod, svcArgs)
	}

	if state.extraCall != nil {
		return state.extraCall(method, args)
	}
	return nil, fmt.Errorf("unknown host_call method %q", method)
}

func (h *Host) instantiateWasm(ctx context.Context, p *Plugin, relPath string) (api.Module, error) {
	absPath := filepath.Join(p.Dir, filepath.FromSlash(relPath))
	r, compiled, err := h.wasmPool.compileFile(ctx, absPath)
	if err != nil {
		return nil, err
	}
	cfg := wazero.NewModuleConfig().WithName("").WithSysWalltime().WithSysNanotime()
	mod, err := r.InstantiateModule(ctx, compiled, cfg)
	if err != nil {
		return nil, err
	}
	if initFn := mod.ExportedFunction("_initialize"); initFn != nil {
		if _, err := initFn.Call(ctx); err != nil {
			_ = mod.Close(context.Background())
			return nil, err
		}
	}
	return mod, nil
}

func (h *Host) callWasmContext(ctx context.Context, p *Plugin, hook string, args any, out any) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if p == nil || !hasHook(p.Manifest, hook) {
		return ErrHookNotDeclared
	}
	doneHook := h.monitor.beginHook(p.Manifest.ID, hook)
	defer doneHook()
	started := time.Now()
	argsJSON, err := json.Marshal(args)
	if err != nil {
		return err
	}
	h.logPlugin("info", p, "wasm hook "+hook, "start args="+summarizeBytes(argsJSON), 0)

	callCtx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()
	allowedAssetPath := ""
	if m, ok := args.(map[string]any); ok {
		if fp, ok := m["filePath"].(string); ok && strings.TrimSpace(fp) != "" {
			allowedAssetPath = strings.TrimSpace(fp)
		} else if it, ok := m["item"].(map[string]any); ok {
			if fp, ok := it["filePath"].(string); ok && strings.TrimSpace(fp) != "" {
				allowedAssetPath = strings.TrimSpace(fp)
			}
		}
	}
	callState := &wasmHostCallState{
		host:             h,
		plugin:           p,
		hook:             hook,
		allowedAssetPath: allowedAssetPath,
	}
	defer callState.closeAssetFile()
	callCtx = context.WithValue(callCtx, wasmStateKey{}, callState)

	mod, err := h.instantiateWasm(callCtx, p, p.Manifest.Main)
	if err != nil {
		h.monitor.recordHookFailure(p.Manifest.ID, hook, err.Error(), started)
		h.logPlugin("error", p, "wasm hook "+hook, err.Error(), time.Since(started).Milliseconds())
		return err
	}
	defer func() {
		_ = mod.Close(context.Background())
	}()

	callFn := mod.ExportedFunction("bb_call")
	if callFn == nil {
		return errors.New("wasm plugin missing exported bb_call")
	}
	hookPtr, hookLen, err := writeToWasmGuest(callCtx, mod, []byte(hook))
	if err != nil {
		return err
	}
	reqPtr, reqLen, err := writeToWasmGuest(callCtx, mod, argsJSON)
	if err != nil {
		return err
	}
	resVals, err := callFn.Call(callCtx, uint64(hookPtr), uint64(hookLen), uint64(reqPtr), uint64(reqLen))
	if err != nil {
		h.monitor.recordHookFailure(p.Manifest.ID, hook, err.Error(), started)
		h.logPlugin("error", p, "wasm hook "+hook, err.Error(), time.Since(started).Milliseconds())
		return err
	}
	if len(resVals) > 0 && resVals[0] != 0 {
		resPtr, resLen := unpackWasmPtrLen(resVals[0])
		raw, err := readFromWasmGuest(mod, resPtr, resLen)
		if err != nil {
			return err
		}
		var envelope struct {
			OK     bool            `json:"ok"`
			Result json.RawMessage `json:"result"`
			Error  string          `json:"error"`
		}
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return fmt.Errorf("invalid wasm response json: %w", err)
		}
		if !envelope.OK {
			msg := strings.TrimSpace(envelope.Error)
			if msg == "" {
				msg = "wasm hook failed"
			}
			h.logPlugin("error", p, "wasm hook "+hook, msg, time.Since(started).Milliseconds())
			return errors.New(msg)
		}
		if callState.thumbResult == nil && out != nil && len(envelope.Result) > 0 && string(envelope.Result) != "null" {
			if err := json.Unmarshal(envelope.Result, out); err != nil {
				return err
			}
		}
	}
	if callState.thumbResult != nil {
		if outMap, ok := out.(*map[string]any); ok {
			res := map[string]any{
				"width":  callState.thumbResult.Width,
				"height": callState.thumbResult.Height,
			}
			if callState.thumbResult.Image != nil {
				res["image"] = callState.thumbResult.Image
			}
			if len(callState.thumbResult.Encoded) > 0 {
				res["imageBytes"] = callState.thumbResult.Encoded
			}
			*outMap = res
		}
	}
	h.logPlugin("info", p, "wasm hook "+hook, "ok", time.Since(started).Milliseconds())
	return nil
}

type WasmNativeSessionOptions struct {
	Plugin              *Plugin
	Entry               string
	Item                core.Item
	ExtraHostCall       func(method string, args map[string]any) (any, error)
	OnCapsules          func(raw []byte) error
	OnAppendBaked       func(raw []byte) error
	OnLiveReset         func() error
	OnLiveAppend        func(raw []byte) error
	OnSetCamera         func(x, y, zoom float64) error
	OnAnimateCamera     func(x, y, zoom, durationMs float64) error
	OnSetMarquee        func(active bool, x0, y0, x1, y1 float32) error
	OnSetCardRects      func(raw []byte) error
	OnSetRGBA           func(raw []byte, width, height int) error
	OnSetImage          func(raw []byte) error
	OnSetThumbFallback  func() error
	OnScene3DTransforms func(raw []byte) error
	OnScene3DCamera     func(pos, target [3]float64, fov float64) error
	OnScene3DColors     func(raw []byte) error
	OnScene3DScene      func(scene *Scene3DData) error
	OnGPUCreateBuffer   func(usage uint32, size uint64, data []byte) uint32
	OnGPUWriteBuffer    func(handle uint32, offset uint64, data []byte) error
	OnError             func(error)
	OnClose             func()
}

type pendingWasmMove struct {
	valid    bool
	button   uint32
	flags    uint32
	x        float32
	y        float32
	pressure float32
}

type WasmNativeSession struct {
	host         *Host
	plugin       *Plugin
	mu           sync.RWMutex
	mod          api.Module
	ctx          context.Context
	cancel       context.CancelFunc
	onEventFn    api.Function
	onPointerFn  api.Function
	onFrameFn    api.Function
	unmountFn    api.Function
	onError      func(error)
	onClose      func()
	events       chan func()
	moveNotify   chan struct{}
	wheelNotify  chan struct{}
	coalesceMove atomic.Bool
	moveMu       sync.Mutex
	pendingMove  pendingWasmMove
	wheelMu      sync.Mutex
	pendingWheel map[string]any
	frameCount   atomic.Int64
	frameCPUNs   atomic.Int64
	lastFrameNs  atomic.Int64
	eventCount   atomic.Int64
	eventCPUNs   atomic.Int64
	done         chan struct{}
	unmountDone  chan struct{}
	unmountOnce  sync.Once
	closeOnce    sync.Once
}

func (h *Host) recordWasmClosing(pluginID string, ch chan struct{}) {
	if h == nil || ch == nil || strings.TrimSpace(pluginID) == "" {
		return
	}
	h.sessionOrderMu.Lock()
	if h.closingDone == nil {
		h.closingDone = map[string]chan struct{}{}
	}
	h.closingDone[pluginID] = ch
	h.sessionOrderMu.Unlock()
}

func (h *Host) takeWasmClosing(pluginID string) chan struct{} {
	if h == nil || strings.TrimSpace(pluginID) == "" {
		return nil
	}
	h.sessionOrderMu.Lock()
	ch := h.closingDone[pluginID]
	delete(h.closingDone, pluginID)
	h.sessionOrderMu.Unlock()
	return ch
}

func (s *WasmNativeSession) markUnmountDone() {
	s.unmountOnce.Do(func() {
		if s.unmountDone != nil {
			close(s.unmountDone)
		}
	})
}

func (h *Host) StartWasmNativeSession(opts WasmNativeSessionOptions) (*WasmNativeSession, error) {
	if opts.Plugin == nil {
		return nil, errors.New("wasm plugin is nil")
	}
	entry := strings.TrimSpace(opts.Entry)
	if entry == "" {
		return nil, errors.New("wasm native entry is empty")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &WasmNativeSession{
		host:        h,
		plugin:      opts.Plugin,
		ctx:         ctx,
		cancel:      cancel,
		onError:     opts.OnError,
		onClose:     opts.OnClose,
		events:      make(chan func(), 512),
		moveNotify:  make(chan struct{}, 1),
		wheelNotify: make(chan struct{}, 1),
		done:        make(chan struct{}),
		unmountDone: make(chan struct{}),
	}
	prevClosing := h.takeWasmClosing(opts.Plugin.Manifest.ID)
	s.coalesceMove.Store(true)
	callState := &wasmHostCallState{
		host:             h,
		plugin:           opts.Plugin,
		session:          s,
		hook:             "native",
		allowedAssetPath: strings.TrimSpace(opts.Item.FilePath),
		extraCall:        opts.ExtraHostCall,
		onCapsules:      opts.OnCapsules,
		onAppendBaked:   opts.OnAppendBaked,
		onLiveReset:     opts.OnLiveReset,
		onLiveAppend:    opts.OnLiveAppend,
		onSetCamera:     opts.OnSetCamera,
		onAnimateCamera: opts.OnAnimateCamera,
		onSetMarquee:    opts.OnSetMarquee,
		onSetCardRects:      opts.OnSetCardRects,
		onSetRGBA:           opts.OnSetRGBA,
		onSetImage:          opts.OnSetImage,
		onSetThumbFallback:  opts.OnSetThumbFallback,
		onScene3DTransforms: opts.OnScene3DTransforms,
		onScene3DCamera:     opts.OnScene3DCamera,
		onScene3DColors:     opts.OnScene3DColors,
		onScene3DScene:      opts.OnScene3DScene,
		onGPUCreateBuffer:   opts.OnGPUCreateBuffer,
		onGPUWriteBuffer:    opts.OnGPUWriteBuffer,
		onSetCoalesce: func(enabled bool) {
			s.coalesceMove.Store(enabled)
		},
		dispatchEvent: s.DispatchPriorityEvent,
	}
	ctx = context.WithValue(ctx, wasmStateKey{}, callState)
	s.ctx = ctx

	flushPendingMove := func() {
		s.moveMu.Lock()
		mv := s.pendingMove
		s.pendingMove.valid = false
		s.moveMu.Unlock()
		if !mv.valid {
			return
		}
		s.mu.RLock()
		fn := s.onPointerFn
		s.mu.RUnlock()
		if fn == nil {
			return
		}
		if _, err := fn.Call(
			s.ctx,
			1,
			uint64(mv.button),
			uint64(mv.flags),
			uint64(math.Float32bits(mv.x)),
			uint64(math.Float32bits(mv.y)),
			uint64(math.Float32bits(mv.pressure)),
		); err != nil && s.onError != nil {
			s.onError(err)
		}
	}

	flushPendingWheel := func() {
		s.wheelMu.Lock()
		ev := s.pendingWheel
		s.pendingWheel = nil
		s.wheelMu.Unlock()
		if ev == nil {
			return
		}
		raw, err := json.Marshal(ev)
		if err != nil {
			return
		}
		s.mu.RLock()
		mod := s.mod
		fn := s.onEventFn
		s.mu.RUnlock()
		if mod == nil || fn == nil {
			return
		}
		ptr, length, err := writeToWasmGuest(s.ctx, mod, raw)
		if err != nil {
			if s.onError != nil {
				s.onError(err)
			}
			return
		}
		started := time.Now()
		_, err = fn.Call(s.ctx, uint64(ptr), uint64(length))
		elapsed := time.Since(started)
		s.eventCount.Add(1)
		s.eventCPUNs.Add(elapsed.Nanoseconds())
		if err != nil && s.onError != nil {
			s.onError(err)
		}
		if s.host != nil && s.plugin != nil && (err != nil || elapsed >= 2*time.Millisecond) {
			evType, _ := ev["type"].(string)
			kind := "wasm"
			if err != nil {
				kind = "error"
			}
			s.host.monitor.recordSpan(ExecutionSpan{
				PluginID:   s.plugin.Manifest.ID,
				Lane:       s.plugin.Manifest.ID,
				Kind:       kind,
				Label:      "event:" + evType,
				StartedAt:  started,
				DurationMs: float64(elapsed.Microseconds()) / 1000.0,
				MemBytes:   int64(s.MemoryBytes()),
				Failed:     err != nil,
			})
		}
	}

	h.monitor.registerWasm(s, opts.Plugin.Manifest.ID, entry)

	go func() {
		defer close(s.done)
		defer s.markUnmountDone()
		defer callState.closeAssetFile()
		defer h.monitor.unregisterWasm(s)
		defer func() {
			if r := recover(); r != nil {
				err := fmt.Errorf("wasm native panic: %v", r)
				h.logPlugin("error", opts.Plugin, "wasm native panic", err.Error(), 0)
				if s.onError != nil && s.ctx.Err() == nil {
					s.onError(err)
				}
				if s.onClose != nil {
					s.onClose()
				}
			}
		}()
		started := time.Now()
		if prevClosing != nil {
			select {
			case <-prevClosing:
			case <-time.After(nativeUnmountTimeout):
			case <-s.ctx.Done():
			}
		}
		h.logPlugin("info", opts.Plugin, "wasm native start", "entry="+entry, 0)
		mod, err := h.instantiateWasm(s.ctx, opts.Plugin, entry)
		if err != nil {
			h.logPlugin("error", opts.Plugin, "wasm native instantiate failed", err.Error(), time.Since(started).Milliseconds())
			if s.onError != nil && s.ctx.Err() == nil {
				s.onError(err)
			}
			if s.onClose != nil {
				s.onClose()
			}
			return
		}
		h.logPlugin("info", opts.Plugin, "wasm native instantiated", "entry="+entry, time.Since(started).Milliseconds())
		s.mu.Lock()
		s.mod = mod
		s.onEventFn = mod.ExportedFunction("bb_on_event")
		s.onPointerFn = mod.ExportedFunction("bb_on_pointer")
		s.onFrameFn = mod.ExportedFunction("bb_on_frame")
		s.unmountFn = mod.ExportedFunction("bb_on_unmount")
		s.mu.Unlock()

		if mountFn := mod.ExportedFunction("bb_mount"); mountFn != nil && s.ctx.Err() == nil {
			mountStart := time.Now()
			initPayload, _ := json.Marshal(map[string]any{
				"item": opts.Item,
			})
			ptr, length, err := writeToWasmGuest(s.ctx, mod, initPayload)
			if err != nil {
				h.logPlugin("error", opts.Plugin, "wasm native mount alloc failed", err.Error(), time.Since(mountStart).Milliseconds())
				if s.onError != nil {
					s.onError(err)
				}
			} else if _, err := mountFn.Call(s.ctx, uint64(ptr), uint64(length)); err != nil {
				h.logPlugin("error", opts.Plugin, "wasm native mount failed", err.Error(), time.Since(mountStart).Milliseconds())
				if s.onError != nil {
					s.onError(err)
				}
			} else {
				h.logPlugin("info", opts.Plugin, "wasm native mounted", "entry="+entry, time.Since(mountStart).Milliseconds())
				h.monitor.recordSpan(ExecutionSpan{
					PluginID:   opts.Plugin.Manifest.ID,
					Lane:       opts.Plugin.Manifest.ID,
					Kind:       "wasm",
					Label:      "bb_mount",
					Detail:     entry,
					StartedAt:  mountStart,
					DurationMs: float64(time.Since(mountStart).Microseconds()) / 1000.0,
					MemBytes:   int64(s.MemoryBytes()),
				})
			}
		}
		for {
			select {
			case <-s.ctx.Done():
				if s.unmountFn != nil {
					_, _ = s.unmountFn.Call(context.Background())
				}
				s.markUnmountDone()
				s.mu.Lock()
				s.mod = nil
				s.onEventFn = nil
				s.onPointerFn = nil
				s.onFrameFn = nil
				s.unmountFn = nil
				s.mu.Unlock()
				_ = mod.Close(context.Background())
				h.logPlugin("info", opts.Plugin, "wasm native closed", "entry="+entry, 0)
				if s.onClose != nil {
					s.onClose()
				}
				return
			case fn := <-s.events:
				s.runIsolated(opts.Plugin, "move", flushPendingMove)
				if fn != nil {
					s.runIsolated(opts.Plugin, "event", fn)
				}
			case <-s.moveNotify:
				s.runIsolated(opts.Plugin, "move", flushPendingMove)
			case <-s.wheelNotify:
				s.runIsolated(opts.Plugin, "wheel", flushPendingWheel)
			}
		}
	}()

	return s, nil
}

func (s *WasmNativeSession) runIsolated(p *Plugin, label string, fn func()) {
	defer func() {
		if r := recover(); r != nil {
			err := fmt.Errorf("wasm %s panic: %v", label, r)
			if s.host != nil && p != nil {
				s.host.logPlugin("error", p, "wasm native "+label+" panic", err.Error(), 0)
			}
			if s.onError != nil && s.ctx.Err() == nil {
				s.onError(err)
			}
		}
	}()
	fn()
}

func (s *WasmNativeSession) DispatchPriorityEvent(ev map[string]any) {
	if s == nil || s.ctx.Err() != nil {
		return
	}
	raw, err := json.Marshal(ev)
	if err != nil {
		return
	}
	evType, _ := ev["type"].(string)
	task := func() {
		s.mu.RLock()
		mod := s.mod
		fn := s.onEventFn
		s.mu.RUnlock()
		if mod == nil || fn == nil {
			return
		}
		ptr, length, err := writeToWasmGuest(s.ctx, mod, raw)
		if err != nil {
			if s.onError != nil {
				s.onError(err)
			}
			return
		}
		started := time.Now()
		_, err = fn.Call(s.ctx, uint64(ptr), uint64(length))
		elapsed := time.Since(started)
		s.eventCount.Add(1)
		s.eventCPUNs.Add(elapsed.Nanoseconds())
		if err != nil && s.onError != nil {
			s.onError(err)
		}
		if s.host != nil && s.plugin != nil && (err != nil || elapsed >= 2*time.Millisecond) {
			kind := "wasm"
			if err != nil {
				kind = "error"
			}
			s.host.monitor.recordSpan(ExecutionSpan{
				PluginID:   s.plugin.Manifest.ID,
				Lane:       s.plugin.Manifest.ID,
				Kind:       kind,
				Label:      "event:" + evType,
				StartedAt:  started,
				DurationMs: float64(elapsed.Microseconds()) / 1000.0,
				MemBytes:   int64(s.MemoryBytes()),
				Failed:     err != nil,
			})
		}
	}
	select {
	case s.events <- task:
	case <-s.ctx.Done():
	}
}

func cloneHostArgs(args map[string]any) map[string]any {
	if len(args) == 0 {
		return map[string]any{}
	}
	out := make(map[string]any, len(args))
	for k, v := range args {
		if sl, ok := v.([]any); ok {
			cp := make([]any, len(sl))
			copy(cp, sl)
			out[k] = cp
			continue
		}
		if ss, ok := v.([]string); ok {
			cp := make([]string, len(ss))
			copy(cp, ss)
			out[k] = cp
			continue
		}
		out[k] = v
	}
	return out
}

func (h *Host) execLibraryListItems(p *Plugin, args map[string]any, label string) (map[string]any, error) {
	b := h.currentLibraryBridge()
	if b == nil {
		return map[string]any{"items": []any{}, "total": 0, "rawCount": 0}, nil
	}
	limit := 100
	if v := toInt64(args["limit"]); v > 0 {
		limit = int(v)
	}
	offset := 0
	if v := toInt64(args["offset"]); v > 0 {
		offset = int(v)
	}
	query, _ := args["query"].(string)
	mediaKind := strings.ToLower(strings.TrimSpace(asString(args["mediaKind"])))
	extFilter := parseStringSet(args["extensions"])
	fieldList := parseStringSlice(args["fields"])
	started := time.Now()
	items, total, err := b.ListItems(limit, offset, query)
	elapsed := time.Since(started)
	durMs := elapsed.Milliseconds()
	level := "perf"
	if err != nil {
		level = "error"
	} else if durMs >= 16 {
		level = "warn"
	}
	detail := fmt.Sprintf("limit=%d offset=%d got=%d total=%d fields=%d query=%q", limit, offset, len(items), total, len(fieldList), query)
	if err != nil {
		detail += " err=" + err.Error()
	}
	h.logPlugin(level, p, label, detail, durMs)
	h.monitor.recordSpan(ExecutionSpan{
		PluginID:   p.Manifest.ID,
		Lane:       p.Manifest.ID,
		Kind:       "hook",
		Label:      label,
		Detail:     detail,
		StartedAt:  started,
		DurationMs: float64(elapsed.Microseconds()) / 1000.0,
		Failed:     err != nil,
	})
	if err != nil {
		return nil, err
	}
	rawCount := len(items)
	if mediaKind != "" || len(extFilter) > 0 {
		filtered := make([]core.Item, 0, len(items))
		for _, it := range items {
			if mediaKind != "" && !itemMatchesMediaKind(it, mediaKind) {
				continue
			}
			if len(extFilter) > 0 {
				ext := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(it.Extension)), ".")
				if !extFilter[ext] {
					continue
				}
			}
			filtered = append(filtered, it)
		}
		items = filtered
	}
	if len(fieldList) > 0 {
		projected := make([]map[string]any, 0, len(items))
		for _, it := range items {
			projected = append(projected, projectItemFields(it, fieldList))
		}
		return map[string]any{"items": projected, "total": total, "rawCount": rawCount}, nil
	}
	return map[string]any{"items": items, "total": total, "rawCount": rawCount}, nil
}

func (s *WasmNativeSession) DispatchEvent(ev map[string]any) {
	if s == nil {
		return
	}
	if t, _ := ev["type"].(string); t == "wheel" {
		s.wheelMu.Lock()
		if s.pendingWheel != nil {
			dxPrev, _ := s.pendingWheel["deltaX"].(float64)
			dyPrev, _ := s.pendingWheel["deltaY"].(float64)
			dxNew, _ := ev["deltaX"].(float64)
			dyNew, _ := ev["deltaY"].(float64)
			merged := make(map[string]any, len(ev))
			for k, v := range ev {
				merged[k] = v
			}
			merged["deltaX"] = dxPrev + dxNew
			merged["deltaY"] = dyPrev + dyNew
			s.pendingWheel = merged
		} else {
			copied := make(map[string]any, len(ev))
			for k, v := range ev {
				copied[k] = v
			}
			s.pendingWheel = copied
		}
		s.wheelMu.Unlock()
		select {
		case s.wheelNotify <- struct{}{}:
		default:
		}
		return
	}
	raw, err := json.Marshal(ev)
	if err != nil {
		return
	}
	select {
	case s.events <- func() {
		s.mu.RLock()
		mod := s.mod
		fn := s.onEventFn
		s.mu.RUnlock()
		if mod == nil || fn == nil {
			return
		}
		ptr, length, err := writeToWasmGuest(s.ctx, mod, raw)
		if err != nil {
			if s.onError != nil {
				s.onError(err)
			}
			return
		}
		started := time.Now()
		_, err = fn.Call(s.ctx, uint64(ptr), uint64(length))
		elapsed := time.Since(started)
		s.eventCount.Add(1)
		s.eventCPUNs.Add(elapsed.Nanoseconds())
		if err != nil && s.onError != nil {
			s.onError(err)
		}
		if s.host != nil && s.plugin != nil && (err != nil || elapsed >= 2*time.Millisecond) {
			evType, _ := ev["type"].(string)
			kind := "wasm"
			if err != nil {
				kind = "error"
			}
			s.host.monitor.recordSpan(ExecutionSpan{
				PluginID:   s.plugin.Manifest.ID,
				Lane:       s.plugin.Manifest.ID,
				Kind:       kind,
				Label:      "event:" + evType,
				StartedAt:  started,
				DurationMs: float64(elapsed.Microseconds()) / 1000.0,
				MemBytes:   int64(s.MemoryBytes()),
				Failed:     err != nil,
			})
		}
	}:
	default:
	}
}

func (s *WasmNativeSession) HasPointerFastPath() bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	has := s.onPointerFn != nil
	s.mu.RUnlock()
	return has
}

func (s *WasmNativeSession) DispatchPointer(kind, button, flags uint32, x, y, pressure float32) bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	fn := s.onPointerFn
	s.mu.RUnlock()
	if fn == nil {
		return false
	}
	if kind == 1 && s.coalesceMove.Load() {
		s.moveMu.Lock()
		s.pendingMove = pendingWasmMove{
			valid:    true,
			button:   button,
			flags:    flags,
			x:        x,
			y:        y,
			pressure: pressure,
		}
		s.moveMu.Unlock()
		select {
		case s.moveNotify <- struct{}{}:
		default:
		}
		return true
	}
	xBits := uint64(math.Float32bits(x))
	yBits := uint64(math.Float32bits(y))
	pBits := uint64(math.Float32bits(pressure))
	select {
	case s.events <- func() {
		if _, err := fn.Call(s.ctx, uint64(kind), uint64(button), uint64(flags), xBits, yBits, pBits); err != nil && s.onError != nil {
			s.onError(err)
		}
	}:
	default:
	}
	return true
}

func (s *WasmNativeSession) DispatchFrame(dt float32, width, height uint32) {
	if s == nil {
		return
	}
	s.mu.RLock()
	fn := s.onFrameFn
	s.mu.RUnlock()
	if fn == nil {
		return
	}
	dtBits := math.Float32bits(dt)
	select {
	case s.events <- func() {
		started := time.Now()
		_, err := fn.Call(s.ctx, uint64(dtBits), uint64(width), uint64(height))
		elapsed := time.Since(started)
		ns := elapsed.Nanoseconds()
		count := s.frameCount.Add(1)
		s.frameCPUNs.Add(ns)
		s.lastFrameNs.Store(ns)
		if err != nil && s.onError != nil {
			s.onError(err)
		}
		if s.host != nil && s.plugin != nil && (err != nil || elapsed >= 4*time.Millisecond || count%60 == 1) {
			kind := "wasm"
			if err != nil {
				kind = "error"
			}
			s.host.monitor.recordSpan(ExecutionSpan{
				PluginID:   s.plugin.Manifest.ID,
				Lane:       s.plugin.Manifest.ID,
				Kind:       kind,
				Label:      "bb_on_frame",
				Detail:     fmt.Sprintf("#%d %dx%d", count, width, height),
				StartedAt:  started,
				DurationMs: float64(elapsed.Microseconds()) / 1000.0,
				MemBytes:   int64(s.MemoryBytes()),
				Failed:     err != nil,
			})
		}
	}:
	default:
	}
}

func (s *WasmNativeSession) CPUSnapshot() (frameCount int64, frameCPUMs, lastFrameMs float64, eventCount int64, eventCPUMs float64) {
	if s == nil {
		return 0, 0, 0, 0, 0
	}
	return s.frameCount.Load(), float64(s.frameCPUNs.Load()) / 1e6, float64(s.lastFrameNs.Load()) / 1e6, s.eventCount.Load(), float64(s.eventCPUNs.Load()) / 1e6
}

func (s *WasmNativeSession) MemoryBytes() uint64 {
	if s == nil {
		return 0
	}
	s.mu.RLock()
	mod := s.mod
	s.mu.RUnlock()
	if mod == nil {
		return 0
	}
	mem := mod.Memory()
	if mem == nil {
		return 0
	}
	return uint64(mem.Size())
}

func (s *WasmNativeSession) Close() {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() {
		if s.host != nil && s.plugin != nil {
			s.host.recordWasmClosing(s.plugin.Manifest.ID, s.unmountDone)
		}
		if s.host != nil {
			s.host.monitor.unregisterWasm(s)
		}
		s.cancel()
	})
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func parseStringSlice(v any) []string {
	switch raw := v.(type) {
	case []string:
		return raw
	case []any:
		out := make([]string, 0, len(raw))
		for _, el := range raw {
			if s, ok := el.(string); ok {
				s = strings.TrimSpace(s)
				if s != "" {
					out = append(out, s)
				}
			}
		}
		return out
	default:
		return nil
	}
}

func parseStringSet(v any) map[string]bool {
	list := parseStringSlice(v)
	if len(list) == 0 {
		return nil
	}
	out := make(map[string]bool, len(list))
	for _, s := range list {
		out[strings.TrimPrefix(strings.ToLower(s), ".")] = true
	}
	return out
}

func itemMatchesMediaKind(it core.Item, kind string) bool {
	mime := strings.ToLower(it.MimeType)
	ext := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(it.Extension)), ".")
	switch kind {
	case "image":
		if strings.HasPrefix(mime, "image/") {
			return true
		}
		switch ext {
		case "png", "jpg", "jpeg", "webp", "gif", "bmp", "tif", "tiff", "avif", "heic", "heif", "jxl":
			return true
		}
		return false
	case "video":
		return strings.HasPrefix(mime, "video/") || ext == "mp4" || ext == "mov" || ext == "webm" || ext == "mkv"
	case "audio":
		return strings.HasPrefix(mime, "audio/") || ext == "mp3" || ext == "wav" || ext == "flac" || ext == "ogg" || ext == "m4a"
	default:
		return true
	}
}

func projectItemFields(it core.Item, fields []string) map[string]any {
	out := make(map[string]any, len(fields))
	for _, f := range fields {
		switch f {
		case "id":
			out["id"] = it.ID
		case "name":
			out["name"] = it.Name
		case "filename":
			out["filename"] = it.Filename
		case "extension":
			out["extension"] = it.Extension
		case "mimeType":
			out["mimeType"] = it.MimeType
		case "size":
			out["size"] = it.Size
		case "width":
			out["width"] = it.Width
		case "height":
			out["height"] = it.Height
		case "dominantColor":
			out["dominantColor"] = it.DominantColor
		case "palette":
			out["palette"] = it.Palette
		case "hasThumbnail":
			out["hasThumbnail"] = it.HasThumbnail
		case "inTrash":
			out["inTrash"] = it.InTrash
		case "rating":
			out["rating"] = it.Rating
		case "filePath":
			out["filePath"] = it.FilePath
		case "itemPath":
			out["itemPath"] = it.ItemPath
		case "createdAt":
			out["createdAt"] = it.CreatedAt
		case "importedAt":
			out["importedAt"] = it.ImportedAt
		case "tags":
			out["tags"] = it.Tags
		case "note":
			out["note"] = it.Note
		case "prompt":
			out["prompt"] = it.Prompt
		}
	}
	return out
}
