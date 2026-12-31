//go:build wasip1 && wasm

package wasmplugin

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"unsafe"
)

//go:wasmimport bowerbird host_call
func rawHostCall(methodPtr, methodLen, argPtr, argLen uint32) uint64

//go:wasmimport bowerbird gpu_submit_capsules
func rawGPUSubmitCapsules(ptr, byteLen uint32) int32

//go:wasmimport bowerbird gpu_append_baked_capsules
func rawGPUAppendBakedCapsules(ptr, byteLen uint32) int32

//go:wasmimport bowerbird gpu_live_reset
func rawGPULiveReset() int32

//go:wasmimport bowerbird gpu_live_append
func rawGPULiveAppend(ptr, byteLen uint32) int32

//go:wasmimport bowerbird gpu_set_camera
func rawGPUSetCamera(xBits, yBits, zoomBits uint64) int32

//go:wasmimport bowerbird gpu_animate_camera
func rawGPUAnimateCamera(xBits, yBits, zoomBits, durationMsBits uint64) int32

//go:wasmimport bowerbird gpu_set_marquee
func rawGPUSetMarquee(active, x0Bits, y0Bits, x1Bits, y1Bits uint32) int32

//go:wasmimport bowerbird gpu_set_card_rects
func rawGPUSetCardRects(ptr, byteLen uint32) int32

//go:wasmimport bowerbird input_set_coalesce
func rawInputSetCoalesce(enabled uint32) int32

//go:wasmimport bowerbird gpu_set_rgba
func rawGPUSetRGBA(ptr, byteLen, width, height uint32) int32

//go:wasmimport bowerbird gpu_set_image
func rawGPUSetImage(ptr, byteLen uint32) int32

//go:wasmimport bowerbird gpu_set_image_from_asset
func rawGPUSetImageFromAsset(offset, length uint64) int32

//go:wasmimport bowerbird gpu_set_thumb_fallback
func rawGPUSetThumbFallback() int32

//go:wasmimport bowerbird scene3d_set_transforms_bin
func rawScene3DSetTransformsBin(ptr, byteLen uint32) int32

//go:wasmimport bowerbird scene3d_set_camera_bin
func rawScene3DSetCameraBin(pxBits, pyBits, pzBits, txBits, tyBits, tzBits, fovBits uint64) int32

//go:wasmimport bowerbird scene3d_set_colors_bin
func rawScene3DSetColorsBin(ptr, byteLen uint32) int32

//go:wasmimport bowerbird asset_size
func rawAssetSize() uint64

//go:wasmimport bowerbird asset_read
func rawAssetRead(offset uint64, dstPtr, dstLen uint32) int32

//go:wasmimport bowerbird fs_size
func rawFSSize(pathPtr, pathLen uint32) uint64

//go:wasmimport bowerbird fs_read_range
func rawFSReadRange(pathPtr, pathLen uint32, offset uint64, dstPtr, dstLen uint32) int32

//go:wasmimport bowerbird thumb_set_rgba
func rawThumbSetRGBA(ptr, byteLen, w, h, origW, origH uint32) int32

//go:wasmimport bowerbird thumb_set_encoded
func rawThumbSetEncoded(ptr, byteLen, origW, origH uint32) int32

//go:wasmimport bowerbird thumb_set_encoded_from_file
func rawThumbSetEncodedFromFile(pathPtr, pathLen uint32, offset, length uint64, origW, origH uint32) int32

//go:wasmimport bowerbird scene3d_begin
func rawScene3DBegin(meshCount, primCount, texCount, flags uint32) int32

//go:wasmimport bowerbird scene3d_upload_mesh
func rawScene3DUploadMesh(idPtr, idLen, vertsPtr, vertsBytes, indicesPtr, indicesBytes, indexFmt uint32) int32

//go:wasmimport bowerbird scene3d_upload_texture_from_asset
func rawScene3DUploadTextureFromAsset(texIdx uint32, offset, length uint64) int32

//go:wasmimport bowerbird scene3d_upload_texture_from_file
func rawScene3DUploadTextureFromFile(texIdx, pathPtr, pathLen uint32, offset, length uint64) int32

//go:wasmimport bowerbird scene3d_upload_texture
func rawScene3DUploadTexture(texIdx, dataPtr, dataLen, width, height, format uint32) int32

//go:wasmimport bowerbird scene3d_upload_item_texture
func rawScene3DUploadItemTexture(texIdx, itemIDPtr, itemIDLen, kindPtr, kindLen uint32) int32

//go:wasmimport bowerbird scene3d_add_prim
func rawScene3DAddPrim(idPtr, idLen, meshIDPtr, meshIDLen, matPtr, colorPtr, texIdx uint32) int32

//go:wasmimport bowerbird scene3d_commit
func rawScene3DCommit(metaPtr, metaLen uint32) int32

//go:wasmimport bowerbird scene3d_render_thumb
func rawScene3DRenderThumb(width, height, flags, metaPtr, metaLen uint32) int32

//go:wasmimport bowerbird gpu_create_buffer
func rawGPUCreateBuffer(usage, size, dataPtr, dataLen uint32) uint32

//go:wasmimport bowerbird gpu_write_buffer
func rawGPUWriteBuffer(handle, offset, dataPtr, dataLen uint32) int32

const (
	GPUBufferVertex  uint32 = 0
	GPUBufferIndex   uint32 = 1
	GPUBufferUniform uint32 = 2
	GPUBufferStorage uint32 = 3
)

const (
	PointerDown  uint32 = 0
	PointerMove  uint32 = 1
	PointerUp    uint32 = 2
	PointerLeave uint32 = 3

	MouseLeft   uint32 = 0
	MouseRight  uint32 = 1
	MouseMiddle uint32 = 2
	MouseNone   uint32 = 3

	FlagHasTablet uint32 = 1 << 0
	FlagIsEraser  uint32 = 1 << 1
	FlagShift     uint32 = 1 << 2
	FlagCtrl      uint32 = 1 << 3
	FlagAlt       uint32 = 1 << 4
	FlagMeta      uint32 = 1 << 5
)

type PointerEvent struct {
	Kind     uint32
	Button   uint32
	Flags    uint32
	X        float32
	Y        float32
	Pressure float32
}

type HookHandler func(req map[string]any) (any, error)

type NativeHandlers struct {
	OnMount   func(ctx map[string]any)
	OnEvent   func(ev map[string]any)
	OnPointer func(ev PointerEvent)
	OnFrame   func(dt float32, width, height uint32)
	OnUnmount func()
}

var (
	pinnedBuffers [][]byte
	hookHandlers  = map[string]HookHandler{}
	nativeHandler NativeHandlers
)

func RegisterHook(name string, fn HookHandler) {
	hookHandlers[name] = fn
}

func RegisterNative(h NativeHandlers) {
	nativeHandler = h
}

func resetPinned() {
	if len(pinnedBuffers) > 256 {
		pinnedBuffers = pinnedBuffers[len(pinnedBuffers)-32:]
	}
}

//go:wasmexport bb_alloc
func bbAlloc(size uint32) uint32 {
	if size == 0 {
		return 0
	}
	resetPinned()
	buf := make([]byte, size)
	pinnedBuffers = append(pinnedBuffers, buf)
	return uint32(uintptr(unsafe.Pointer(&buf[0])))
}

func bytesFromPtr(ptr, length uint32) []byte {
	if ptr == 0 || length == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(uintptr(ptr))), length)
}

func packBytes(b []byte) uint64 {
	if len(b) == 0 {
		return 0
	}
	resetPinned()
	pinnedBuffers = append(pinnedBuffers, b)
	ptr := uint32(uintptr(unsafe.Pointer(&b[0])))
	return (uint64(ptr) << 32) | uint64(len(b))
}

func releasePinned(ptr uint32) {
	if ptr == 0 {
		return
	}
	for i := len(pinnedBuffers) - 1; i >= 0; i-- {
		b := pinnedBuffers[i]
		if len(b) > 0 && uint32(uintptr(unsafe.Pointer(&b[0]))) == ptr {
			pinnedBuffers[i] = pinnedBuffers[len(pinnedBuffers)-1]
			pinnedBuffers[len(pinnedBuffers)-1] = nil
			pinnedBuffers = pinnedBuffers[:len(pinnedBuffers)-1]
			return
		}
	}
}

func CallHost(method string, args map[string]any) (any, error) {
	mb := []byte(method)
	if args == nil {
		args = map[string]any{}
	}
	ab, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	var mp, ap uint32
	if len(mb) > 0 {
		mp = uint32(uintptr(unsafe.Pointer(&mb[0])))
	}
	if len(ab) > 0 {
		ap = uint32(uintptr(unsafe.Pointer(&ab[0])))
	}
	packed := rawHostCall(mp, uint32(len(mb)), ap, uint32(len(ab)))
	rp := uint32(packed >> 32)
	rl := uint32(packed & 0xFFFFFFFF)
	if rl == 0 {
		return nil, errors.New("empty host_call response")
	}
	raw := bytesFromPtr(rp, rl)
	var envelope struct {
		OK     bool   `json:"ok"`
		Result any    `json:"result"`
		Error  string `json:"error"`
	}
	err = json.Unmarshal(raw, &envelope)
	releasePinned(rp)
	if err != nil {
		return nil, err
	}
	if !envelope.OK {
		if envelope.Error == "" {
			return nil, errors.New("host_call failed")
		}
		return nil, errors.New(envelope.Error)
	}
	return envelope.Result, nil
}

func SubmitCapsules(raw []byte) error {
	if len(raw) == 0 {
		if rawGPUSubmitCapsules(0, 0) != 0 {
			return errors.New("gpu_submit_capsules failed")
		}
		return nil
	}
	ptr := uint32(uintptr(unsafe.Pointer(&raw[0])))
	if rawGPUSubmitCapsules(ptr, uint32(len(raw))) != 0 {
		return errors.New("gpu_submit_capsules failed")
	}
	return nil
}

func AppendBakedCapsules(raw []byte) error {
	if len(raw) == 0 {
		return nil
	}
	ptr := uint32(uintptr(unsafe.Pointer(&raw[0])))
	if rawGPUAppendBakedCapsules(ptr, uint32(len(raw))) != 0 {
		return errors.New("gpu_append_baked_capsules failed")
	}
	return nil
}

func LiveReset() error {
	if rawGPULiveReset() != 0 {
		return errors.New("gpu_live_reset failed")
	}
	return nil
}

func LiveAppendCapsules(raw []byte) error {
	if len(raw) == 0 {
		return nil
	}
	ptr := uint32(uintptr(unsafe.Pointer(&raw[0])))
	if rawGPULiveAppend(ptr, uint32(len(raw))) != 0 {
		return errors.New("gpu_live_append failed")
	}
	return nil
}

type CardRectUpdate struct {
	Index uint32
	X     float32
	Y     float32
	W     float32
	H     float32
}

type TextureInfo struct {
	Handle uint32
	Width  int
	Height int
}

func InputSetCoalesce(enabled bool) {
	var v uint32
	if enabled {
		v = 1
	}
	rawInputSetCoalesce(v)
}

func GPUSetCamera(x, y, zoom float64) error {
	if rawGPUSetCamera(math.Float64bits(x), math.Float64bits(y), math.Float64bits(zoom)) != 0 {
		return errors.New("gpu_set_camera failed")
	}
	return nil
}

func GPUAnimateCamera(x, y, zoom, durationMs float64) error {
	if rawGPUAnimateCamera(math.Float64bits(x), math.Float64bits(y), math.Float64bits(zoom), math.Float64bits(durationMs)) != 0 {
		return errors.New("gpu_animate_camera failed")
	}
	return nil
}

func GPUSetMarquee(active bool, x0, y0, x1, y1 float32) error {
	var act uint32
	if active {
		act = 1
	}
	if rawGPUSetMarquee(act, math.Float32bits(x0), math.Float32bits(y0), math.Float32bits(x1), math.Float32bits(y1)) != 0 {
		return errors.New("gpu_set_marquee failed")
	}
	return nil
}

func GPUSetCardRects(rects []CardRectUpdate) error {
	if len(rects) == 0 {
		return nil
	}
	buf := make([]byte, len(rects)*20)
	for i, r := range rects {
		off := i * 20
		binary.LittleEndian.PutUint32(buf[off:], r.Index)
		binary.LittleEndian.PutUint32(buf[off+4:], math.Float32bits(r.X))
		binary.LittleEndian.PutUint32(buf[off+8:], math.Float32bits(r.Y))
		binary.LittleEndian.PutUint32(buf[off+12:], math.Float32bits(r.W))
		binary.LittleEndian.PutUint32(buf[off+16:], math.Float32bits(r.H))
	}
	ptr := uint32(uintptr(unsafe.Pointer(&buf[0])))
	if rawGPUSetCardRects(ptr, uint32(len(buf))) != 0 {
		return errors.New("gpu_set_card_rects failed")
	}
	return nil
}

func GPUPreloadItemTextures(itemIDs []string, kind string) map[string]TextureInfo {
	out := make(map[string]TextureInfo, len(itemIDs))
	if len(itemIDs) == 0 {
		return out
	}
	res, err := CallHost("gpu.preloadItemTextures", map[string]any{
		"itemIds": itemIDs,
		"kind":    kind,
	})
	if err != nil {
		return out
	}
	m, _ := res.(map[string]any)
	for id, raw := range m {
		im, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		tex, _ := im["texture"].(float64)
		w, _ := im["width"].(float64)
		h, _ := im["height"].(float64)
		if tex > 0 {
			out[id] = TextureInfo{Handle: uint32(tex), Width: int(w), Height: int(h)}
		}
	}
	return out
}

func AppGetState() map[string]any {
	res, err := CallHost("app.getState", nil)
	if err != nil {
		return map[string]any{}
	}
	if m, ok := res.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func UIOpenResourcePicker(opts map[string]any) error {
	_, err := CallHost("ui.openResourcePicker", opts)
	return err
}

func UICloseResourcePicker() error {
	_, err := CallHost("ui.closeResourcePicker", nil)
	return err
}

func UIToggleResourcePicker(opts map[string]any) error {
	_, err := CallHost("ui.toggleResourcePicker", opts)
	return err
}

func UIRender(node map[string]any) error {
	_, err := CallHost("ui.render", node)
	return err
}

func UIRenderSidebar(node map[string]any) error {
	_, err := CallHost("ui.renderSidebar", node)
	return err
}

func UIRenderInspector(node map[string]any) error {
	_, err := CallHost("ui.renderInspector", node)
	return err
}

func UIClearInspector() error {
	_, err := CallHost("ui.clearInspector", nil)
	return err
}

func UISetInspectorOpen(open bool) error {
	_, err := CallHost("ui.setInspectorOpen", map[string]any{"open": open})
	return err
}

func UISelectItems(itemIDs []string) error {
	_, err := CallHost("ui.selectItems", map[string]any{"itemIds": itemIDs})
	return err
}

func UIPopupMenu(items []map[string]any, x, y float64) error {
	_, err := CallHost("ui.popupMenu", map[string]any{
		"items": items,
		"x":     x,
		"y":     y,
	})
	return err
}

func UIRenderHeader(content, actions map[string]any) error {
	_, err := CallHost("ui.renderHeader", map[string]any{
		"content": content,
		"actions": actions,
	})
	return err
}

func GPULoadItemTexture(itemID, kind string) (uint32, int, int, error) {
	res, err := CallHost("gpu.loadItemTexture", map[string]any{
		"itemId": itemID,
		"kind":   kind,
	})
	if err != nil {
		return 0, 0, 0, err
	}
	m, _ := res.(map[string]any)
	tex, _ := m["texture"].(float64)
	w, _ := m["width"].(float64)
	h, _ := m["height"].(float64)
	return uint32(tex), int(w), int(h), nil
}

func GesturesApplyWheel(camX, camY, camZoom float64, ev map[string]any) (float64, float64, float64) {
	res, err := CallHost("gestures.applyWheel", map[string]any{
		"camera": map[string]any{"x": camX, "y": camY, "zoom": camZoom},
		"event":  ev,
	})
	if err != nil {
		return camX, camY, camZoom
	}
	if m, ok := res.(map[string]any); ok {
		nx, _ := m["x"].(float64)
		ny, _ := m["y"].(float64)
		nz, _ := m["zoom"].(float64)
		if nz > 0 {
			return nx, ny, nz
		}
	}
	return camX, camY, camZoom
}

func GesturesApplyPinch(camX, camY, camZoom float64, ev map[string]any) (float64, float64, float64) {
	res, err := CallHost("gestures.applyPinch", map[string]any{
		"camera": map[string]any{"x": camX, "y": camY, "zoom": camZoom},
		"event":  ev,
	})
	if err != nil {
		return camX, camY, camZoom
	}
	if m, ok := res.(map[string]any); ok {
		nx, _ := m["x"].(float64)
		ny, _ := m["y"].(float64)
		nz, _ := m["zoom"].(float64)
		if nz > 0 {
			return nx, ny, nz
		}
	}
	return camX, camY, camZoom
}

func ShortcutsRegister(scope string, priority int, bindings []map[string]any) error {
	_, err := CallHost("shortcuts.register", map[string]any{
		"scope":    scope,
		"priority": priority,
		"active":   true,
		"bindings": bindings,
	})
	return err
}

func GPUSetCanvas2D(scene map[string]any) error {
	_, err := CallHost("gpu.setCanvas2D", scene)
	return err
}

func PreviewOpen(itemID string) error {
	_, err := CallHost("preview.open", map[string]any{"itemId": itemID})
	return err
}

func NavBack() {
	_, _ = CallHost("nav.back", nil)
}

func NavForward() {
	_, _ = CallHost("nav.forward", nil)
}

func UIGetViewport() (float64, float64) {
	res, err := CallHost("ui.viewportSize", nil)
	if err != nil {
		return 1000, 700
	}
	if m, ok := res.(map[string]any); ok {
		w, _ := m["width"].(float64)
		h, _ := m["height"].(float64)
		if w > 0 && h > 0 {
			return w, h
		}
	}
	return 1000, 700
}

func Log(level, message, detail string) {
	_, _ = CallHost("log", map[string]any{
		"level":   level,
		"message": message,
		"detail":  detail,
	})
}

func AIListProviders() (any, error) {
	return CallHost("ai.listProviders", nil)
}

func AIListModels(capability, providerID string) (any, error) {
	args := map[string]any{}
	if capability != "" {
		args["capability"] = capability
	}
	if providerID != "" {
		args["providerId"] = providerID
	}
	return CallHost("ai.listModels", args)
}

func AIChat(req map[string]any) (any, error) {
	return CallHost("ai.chat", req)
}

func AIChatAsync(req map[string]any) (string, error) {
	res, err := CallHost("ai.chatAsync", req)
	if err != nil {
		return "", err
	}
	if m, ok := res.(map[string]any); ok {
		if id, ok := m["jobId"].(string); ok {
			return id, nil
		}
	}
	return "", nil
}

func AIGenerateImage(req map[string]any) (any, error) {
	return CallHost("ai.generateImage", req)
}

func AIGenerateImageAsync(req map[string]any) (string, error) {
	res, err := CallHost("ai.generateImageAsync", req)
	if err != nil {
		return "", err
	}
	if m, ok := res.(map[string]any); ok {
		if id, ok := m["jobId"].(string); ok {
			return id, nil
		}
	}
	return "", nil
}

func AIGenerateVideo(req map[string]any) (any, error) {
	return CallHost("ai.generateVideo", req)
}

func AIGenerateVideoAsync(req map[string]any) (string, error) {
	res, err := CallHost("ai.generateVideoAsync", req)
	if err != nil {
		return "", err
	}
	if m, ok := res.(map[string]any); ok {
		if id, ok := m["jobId"].(string); ok {
			return id, nil
		}
	}
	return "", nil
}

func AIRequest(req map[string]any) (any, error) {
	return CallHost("ai.request", req)
}

func Render2D(spec map[string]any) (map[string]any, error) {
	res, err := CallHost("render.render2D", spec)
	if err != nil {
		return nil, err
	}
	if m, ok := res.(map[string]any); ok {
		return m, nil
	}
	return nil, errors.New("render.render2D returned unexpected response")
}

func LibraryGetItems(ids []string, fields ...string) (map[string]map[string]any, error) {
	out := make(map[string]map[string]any, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	args := map[string]any{"ids": ids}
	if len(fields) > 0 {
		args["fields"] = fields
	}
	res, err := CallHost("library.getItems", args)
	if err != nil {
		return nil, err
	}
	if m, ok := res.(map[string]any); ok {
		for k, v := range m {
			if im, ok := v.(map[string]any); ok {
				out[k] = im
			}
		}
	}
	return out, nil
}

func LibraryImportItem(req map[string]any) (any, error) {
	return CallHost("library.importItem", req)
}

func LibraryCreateItemVersion(itemID string, req map[string]any) (any, error) {
	payload := map[string]any{"itemId": itemID}
	for k, v := range req {
		payload[k] = v
	}
	return CallHost("library.createItemVersion", payload)
}

func SQLiteExec(db, scope, query string, params ...any) (map[string]any, error) {
	res, err := CallHost("sqlite.exec", map[string]any{
		"db":     db,
		"scope":  scope,
		"sql":    query,
		"params": params,
	})
	if err != nil {
		return nil, err
	}
	if m, ok := res.(map[string]any); ok {
		return m, nil
	}
	return map[string]any{}, nil
}

func SQLiteQuery(db, scope, query string, params ...any) ([]map[string]any, error) {
	res, err := CallHost("sqlite.query", map[string]any{
		"db":     db,
		"scope":  scope,
		"sql":    query,
		"params": params,
	})
	if err != nil {
		return nil, err
	}
	rawList, _ := res.([]any)
	out := make([]map[string]any, 0, len(rawList))
	for _, row := range rawList {
		if m, ok := row.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out, nil
}

func FSReadFileBytes(path string) ([]byte, error) {
	if size, err := FSSize(path); err == nil && size > 0 && size <= 512<<20 {
		nSize := int(size)
		out := make([]byte, nSize)
		var read int
		for read < nSize {
			chunk := min(4<<20, nSize-read)
			n, rErr := FSReadRange(path, uint64(read), out[read:read+chunk])
			if rErr != nil {
				return nil, rErr
			}
			if n <= 0 {
				break
			}
			read += n
		}
		return out[:read], nil
	}
	res, err := CallHost("fs.readFile", map[string]any{"path": path})
	if err != nil {
		return nil, err
	}
	b64, _ := res.(string)
	if b64 == "" {
		return nil, nil
	}
	return base64.StdEncoding.DecodeString(b64)
}

func AssetsReadBytes() ([]byte, error) {
	if size := AssetSize(); size > 0 && size <= 512<<20 {
		nSize := int(size)
		out := make([]byte, nSize)
		var read int
		for read < nSize {
			chunk := min(4<<20, nSize-read)
			n, rErr := AssetReadAt(uint64(read), out[read:read+chunk])
			if rErr != nil {
				return nil, rErr
			}
			if n <= 0 {
				break
			}
			read += n
		}
		return out[:read], nil
	}
	res, err := CallHost("assets.readBytes", nil)
	if err != nil {
		return nil, err
	}
	b64, _ := res.(string)
	if b64 == "" {
		return nil, nil
	}
	return base64.StdEncoding.DecodeString(b64)
}

func AssetsReadThumbBytes() ([]byte, error) {
	res, err := CallHost("assets.readThumbBytes", nil)
	if err != nil {
		return nil, err
	}
	b64, _ := res.(string)
	if b64 == "" {
		return nil, nil
	}
	return base64.StdEncoding.DecodeString(b64)
}

func AssetsDecodeRGBA(maxEdge int) ([]byte, int, int, error) {
	args := map[string]any{}
	if maxEdge > 0 {
		args["maxEdge"] = maxEdge
	}
	res, err := CallHost("assets.decodeRGBA", args)
	if err != nil {
		return nil, 0, 0, err
	}
	m, ok := res.(map[string]any)
	if !ok {
		return nil, 0, 0, errors.New("assets.decodeRGBA returned invalid response")
	}
	w, _ := m["width"].(float64)
	h, _ := m["height"].(float64)
	b64, _ := m["rgba"].(string)
	if w <= 0 || h <= 0 || b64 == "" {
		return nil, 0, 0, errors.New("assets.decodeRGBA returned empty image")
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, 0, 0, err
	}
	if len(raw) < int(w)*int(h)*4 {
		return nil, 0, 0, errors.New("assets.decodeRGBA buffer shorter than dimensions")
	}
	return raw[:int(w)*int(h)*4], int(w), int(h), nil
}

func ViewportSetRGBA(width, height int, rgba []byte) error {
	if width <= 0 || height <= 0 || len(rgba) < width*height*4 {
		return errors.New("invalid rgba buffer dimensions")
	}
	ptr := uint32(uintptr(unsafe.Pointer(&rgba[0])))
	if rawGPUSetRGBA(ptr, uint32(width*height*4), uint32(width), uint32(height)) != 0 {
		return errors.New("gpu_set_rgba failed")
	}
	return nil
}

func ViewportSetImage(encoded []byte) error {
	if len(encoded) == 0 {
		return errors.New("empty image bytes")
	}
	ptr := uint32(uintptr(unsafe.Pointer(&encoded[0])))
	if rawGPUSetImage(ptr, uint32(len(encoded))) == 0 {
		return nil
	}
	_, err := CallHost("viewport.setImage", map[string]any{
		"base64": base64.StdEncoding.EncodeToString(encoded),
	})
	return err
}

func ViewportSetImageFromAsset(offset, length uint64) error {
	if length == 0 {
		return errors.New("empty asset image slice")
	}
	if rawGPUSetImageFromAsset(offset, length) != 0 {
		return errors.New("gpu_set_image_from_asset failed")
	}
	return nil
}

func ViewportSetThumb() error {
	if rawGPUSetThumbFallback() == 0 {
		return nil
	}
	if _, err := CallHost("viewport.setThumb", nil); err == nil {
		return nil
	}
	thumb, err := AssetsReadThumbBytes()
	if err != nil || len(thumb) == 0 {
		return errors.New("thumbnail unavailable")
	}
	return ViewportSetImage(thumb)
}

func ThumbSetRGBA(width, height, origW, origH int, rgba []byte) error {
	if width <= 0 || height <= 0 || len(rgba) < width*height*4 {
		return errors.New("invalid thumbnail rgba buffer")
	}
	ptr := uint32(uintptr(unsafe.Pointer(&rgba[0])))
	if rawThumbSetRGBA(ptr, uint32(width*height*4), uint32(width), uint32(height), uint32(origW), uint32(origH)) != 0 {
		return errors.New("thumb_set_rgba failed")
	}
	return nil
}

func ThumbSetEncoded(encoded []byte, origW, origH int) error {
	if len(encoded) == 0 {
		return errors.New("empty thumbnail bytes")
	}
	ptr := uint32(uintptr(unsafe.Pointer(&encoded[0])))
	if rawThumbSetEncoded(ptr, uint32(len(encoded)), uint32(origW), uint32(origH)) != 0 {
		return errors.New("thumb_set_encoded failed")
	}
	return nil
}

func ThumbSetEncodedFromFile(path string, offset, length uint64, origW, origH int) error {
	if path == "" || length == 0 {
		return errors.New("invalid thumbnail file slice")
	}
	pb := []byte(path)
	if rawThumbSetEncodedFromFile(uint32(uintptr(unsafe.Pointer(&pb[0]))), uint32(len(pb)), offset, length, uint32(origW), uint32(origH)) != 0 {
		return errors.New("thumb_set_encoded_from_file failed")
	}
	return nil
}

func ViewportSetFile(path, thumbPath string, width, height int) error {
	_, err := CallHost("viewport.setFile", map[string]any{
		"path":      path,
		"thumbPath": thumbPath,
		"width":     width,
		"height":    height,
	})
	return err
}

func ViewportClear() error {
	_, err := CallHost("viewport.clear", nil)
	return err
}

func UIRenderStage(node map[string]any) error {
	_, err := CallHost("ui.renderStage", node)
	return err
}

func StatusSet(text string) error {
	_, err := CallHost("status.set", map[string]any{"text": text})
	return err
}

func LibraryListItemsAsync(args map[string]any) (string, error) {
	res, err := CallHost("library.listItemsAsync", args)
	if err != nil {
		return "", err
	}
	if m, ok := res.(map[string]any); ok {
		if id, ok := m["requestId"].(string); ok {
			return id, nil
		}
	}
	return "", nil
}

func Scene3DSetScene(scene map[string]any) error {
	_, err := CallHost("scene3d.setScene", scene)
	return err
}

type Scene3DCommitMeta struct {
	BoundsMin     [3]float32
	BoundsMax     [3]float32
	MeshCount     uint32
	VertexCount   uint32
	TriangleCount uint32
	MaterialCount uint32
	FarPlane      float32
	HasCamera     bool
	CamPos        [3]float32
	CamTarget     [3]float32
	CamFOV        float32
}

func AssetSize() uint64 {
	return rawAssetSize()
}

func AssetReadAt(offset uint64, dst []byte) (int, error) {
	if len(dst) == 0 {
		return 0, nil
	}
	n := rawAssetRead(offset, uint32(uintptr(unsafe.Pointer(&dst[0]))), uint32(len(dst)))
	if n < 0 {
		return 0, errors.New("asset_read failed")
	}
	return int(n), nil
}

func FSSize(path string) (uint64, error) {
	if path == "" {
		return 0, errors.New("path is required")
	}
	pb := []byte(path)
	sz := rawFSSize(uint32(uintptr(unsafe.Pointer(&pb[0]))), uint32(len(pb)))
	if sz == 0 {
		return 0, errors.New("fs_size failed")
	}
	return sz, nil
}

func FSReadRange(path string, offset uint64, dst []byte) (int, error) {
	if path == "" {
		return 0, errors.New("path is required")
	}
	pb := []byte(path)
	var dp, dl uint32
	if len(dst) > 0 {
		dp = uint32(uintptr(unsafe.Pointer(&dst[0])))
		dl = uint32(len(dst))
	}
	n := rawFSReadRange(uint32(uintptr(unsafe.Pointer(&pb[0]))), uint32(len(pb)), offset, dp, dl)
	if n < 0 {
		return 0, errors.New("fs_read_range failed")
	}
	return int(n), nil
}

func Scene3DBegin(meshCount, primCount, texCount uint32, worldSpace bool) error {
	var flags uint32
	if worldSpace {
		flags = 1
	}
	if rawScene3DBegin(meshCount, primCount, texCount, flags) != 0 {
		return errors.New("scene3d_begin failed")
	}
	return nil
}

func Scene3DUploadMeshRaw(id string, verts []byte, indices []byte, indexUint16 bool) error {
	if id == "" || len(verts) == 0 || len(indices) == 0 {
		return errors.New("invalid mesh buffer")
	}
	idb := []byte(id)
	var fmtCode uint32
	if indexUint16 {
		fmtCode = 1
	}
	rc := rawScene3DUploadMesh(
		uint32(uintptr(unsafe.Pointer(&idb[0]))),
		uint32(len(idb)),
		uint32(uintptr(unsafe.Pointer(&verts[0]))),
		uint32(len(verts)),
		uint32(uintptr(unsafe.Pointer(&indices[0]))),
		uint32(len(indices)),
		fmtCode,
	)
	if rc != 0 {
		return errors.New("scene3d_upload_mesh failed")
	}
	return nil
}

func Scene3DUploadTextureFromAsset(texIdx uint32, offset, length uint64) error {
	if rawScene3DUploadTextureFromAsset(texIdx, offset, length) != 0 {
		return errors.New("scene3d_upload_texture_from_asset failed")
	}
	return nil
}

func Scene3DUploadTextureFromFile(texIdx uint32, path string, offset, length uint64) error {
	if path == "" || length == 0 {
		return errors.New("invalid file texture range")
	}
	pb := []byte(path)
	if rawScene3DUploadTextureFromFile(texIdx, uint32(uintptr(unsafe.Pointer(&pb[0]))), uint32(len(pb)), offset, length) != 0 {
		return errors.New("scene3d_upload_texture_from_file failed")
	}
	return nil
}

func Scene3DUploadItemTexture(texIdx uint32, itemID, kind string) error {
	if itemID == "" {
		return errors.New("itemID is required")
	}
	idb := []byte(itemID)
	var kp, kl uint32
	var kb []byte
	if kind != "" {
		kb = []byte(kind)
		kp = uint32(uintptr(unsafe.Pointer(&kb[0])))
		kl = uint32(len(kb))
	}
	if rawScene3DUploadItemTexture(texIdx, uint32(uintptr(unsafe.Pointer(&idb[0]))), uint32(len(idb)), kp, kl) != 0 {
		return errors.New("scene3d_upload_item_texture failed")
	}
	return nil
}

func Scene3DUploadTexture(texIdx uint32, data []byte, width, height uint32, rawRGBA bool) error {
	if len(data) == 0 {
		return errors.New("empty texture data")
	}
	var fmtCode uint32
	if rawRGBA {
		fmtCode = 1
	}
	if rawScene3DUploadTexture(texIdx, uint32(uintptr(unsafe.Pointer(&data[0]))), uint32(len(data)), width, height, fmtCode) != 0 {
		return errors.New("scene3d_upload_texture failed")
	}
	return nil
}

func Scene3DAddPrim(id, meshID string, mat4 *[16]float32, color *[4]float32, texIdx int32) error {
	if meshID == "" {
		return errors.New("meshID is required")
	}
	var idPtr, idLen uint32
	var idb []byte
	if id != "" {
		idb = []byte(id)
		idPtr = uint32(uintptr(unsafe.Pointer(&idb[0])))
		idLen = uint32(len(idb))
	}
	mb := []byte(meshID)
	var matPtr, colPtr uint32
	if mat4 != nil {
		matPtr = uint32(uintptr(unsafe.Pointer(&mat4[0])))
	}
	if color != nil {
		colPtr = uint32(uintptr(unsafe.Pointer(&color[0])))
	}
	rc := rawScene3DAddPrim(idPtr, idLen, uint32(uintptr(unsafe.Pointer(&mb[0]))), uint32(len(mb)), matPtr, colPtr, uint32(texIdx))
	if rc != 0 {
		return errors.New("scene3d_add_prim failed")
	}
	return nil
}

func encodeScene3DCommitMeta(meta Scene3DCommitMeta) [76]byte {
	var buf [76]byte
	binary.LittleEndian.PutUint32(buf[0:], math.Float32bits(meta.BoundsMin[0]))
	binary.LittleEndian.PutUint32(buf[4:], math.Float32bits(meta.BoundsMin[1]))
	binary.LittleEndian.PutUint32(buf[8:], math.Float32bits(meta.BoundsMin[2]))
	binary.LittleEndian.PutUint32(buf[12:], math.Float32bits(meta.BoundsMax[0]))
	binary.LittleEndian.PutUint32(buf[16:], math.Float32bits(meta.BoundsMax[1]))
	binary.LittleEndian.PutUint32(buf[20:], math.Float32bits(meta.BoundsMax[2]))
	binary.LittleEndian.PutUint32(buf[24:], meta.MeshCount)
	binary.LittleEndian.PutUint32(buf[28:], meta.VertexCount)
	binary.LittleEndian.PutUint32(buf[32:], meta.TriangleCount)
	binary.LittleEndian.PutUint32(buf[36:], meta.MaterialCount)
	binary.LittleEndian.PutUint32(buf[40:], math.Float32bits(meta.FarPlane))
	if meta.HasCamera {
		binary.LittleEndian.PutUint32(buf[44:], 1)
		binary.LittleEndian.PutUint32(buf[48:], math.Float32bits(meta.CamPos[0]))
		binary.LittleEndian.PutUint32(buf[52:], math.Float32bits(meta.CamPos[1]))
		binary.LittleEndian.PutUint32(buf[56:], math.Float32bits(meta.CamPos[2]))
		binary.LittleEndian.PutUint32(buf[60:], math.Float32bits(meta.CamTarget[0]))
		binary.LittleEndian.PutUint32(buf[64:], math.Float32bits(meta.CamTarget[1]))
		binary.LittleEndian.PutUint32(buf[68:], math.Float32bits(meta.CamTarget[2]))
		binary.LittleEndian.PutUint32(buf[72:], math.Float32bits(meta.CamFOV))
	}
	return buf
}

func Scene3DCommit(meta Scene3DCommitMeta) error {
	buf := encodeScene3DCommitMeta(meta)
	if rawScene3DCommit(uint32(uintptr(unsafe.Pointer(&buf[0]))), uint32(len(buf))) != 0 {
		return errors.New("scene3d_commit failed")
	}
	return nil
}

func Scene3DRenderThumb(width, height int, showGrid bool, meta Scene3DCommitMeta) error {
	buf := encodeScene3DCommitMeta(meta)
	var flags uint32
	if showGrid {
		flags = 1
	}
	if rawScene3DRenderThumb(uint32(width), uint32(height), flags, uint32(uintptr(unsafe.Pointer(&buf[0]))), uint32(len(buf))) != 0 {
		return errors.New("scene3d_render_thumb failed")
	}
	return nil
}

func Scene3DSetOptions(opts map[string]any) error {
	_, err := CallHost("scene3d.setOptions", opts)
	return err
}

func Scene3DResetCamera() error {
	_, err := CallHost("scene3d.resetCamera", nil)
	return err
}

func Scene3DSetCameraBin(pos, target [3]float64, fov float64) error {
	if rawScene3DSetCameraBin(
		math.Float64bits(pos[0]), math.Float64bits(pos[1]), math.Float64bits(pos[2]),
		math.Float64bits(target[0]), math.Float64bits(target[1]), math.Float64bits(target[2]),
		math.Float64bits(fov),
	) != 0 {
		return errors.New("scene3d_set_camera_bin failed")
	}
	return nil
}

func Scene3DSetCamera(pos, target [3]float64, fov float64) error {
	if Scene3DSetCameraBin(pos, target, fov) == nil {
		return nil
	}
	_, err := CallHost("scene3d.setCamera", map[string]any{
		"pos":    []float64{pos[0], pos[1], pos[2]},
		"target": []float64{target[0], target[1], target[2]},
		"fov":    fov,
	})
	return err
}

func AppendScene3DColor(dst []byte, id string, color [4]float32) []byte {
	idLen := len(id)
	padded := (idLen + 3) &^ 3
	off := len(dst)
	dst = append(dst, make([]byte, 20+padded)...)
	binary.LittleEndian.PutUint32(dst[off:], uint32(idLen))
	binary.LittleEndian.PutUint32(dst[off+4:], math.Float32bits(color[0]))
	binary.LittleEndian.PutUint32(dst[off+8:], math.Float32bits(color[1]))
	binary.LittleEndian.PutUint32(dst[off+12:], math.Float32bits(color[2]))
	binary.LittleEndian.PutUint32(dst[off+16:], math.Float32bits(color[3]))
	copy(dst[off+20:], id)
	return dst
}

func Scene3DSetColorsBin(buf []byte) error {
	if len(buf) == 0 {
		return nil
	}
	ptr := uint32(uintptr(unsafe.Pointer(&buf[0])))
	if rawScene3DSetColorsBin(ptr, uint32(len(buf))) != 0 {
		return errors.New("scene3d_set_colors_bin failed")
	}
	return nil
}

func Scene3DSetTransforms(updates []map[string]any) error {
	_, err := CallHost("scene3d.setTransforms", map[string]any{
		"updates": updates,
	})
	return err
}

func AppendScene3DTransform(dst []byte, id string, pos, rot, scale [3]float32) []byte {
	idLen := len(id)
	padded := (idLen + 3) &^ 3
	off := len(dst)
	dst = append(dst, make([]byte, 40+padded)...)
	binary.LittleEndian.PutUint32(dst[off:], uint32(idLen))
	binary.LittleEndian.PutUint32(dst[off+4:], math.Float32bits(pos[0]))
	binary.LittleEndian.PutUint32(dst[off+8:], math.Float32bits(pos[1]))
	binary.LittleEndian.PutUint32(dst[off+12:], math.Float32bits(pos[2]))
	binary.LittleEndian.PutUint32(dst[off+16:], math.Float32bits(rot[0]))
	binary.LittleEndian.PutUint32(dst[off+20:], math.Float32bits(rot[1]))
	binary.LittleEndian.PutUint32(dst[off+24:], math.Float32bits(rot[2]))
	binary.LittleEndian.PutUint32(dst[off+28:], math.Float32bits(scale[0]))
	binary.LittleEndian.PutUint32(dst[off+32:], math.Float32bits(scale[1]))
	binary.LittleEndian.PutUint32(dst[off+36:], math.Float32bits(scale[2]))
	copy(dst[off+40:], id)
	return dst
}

func Scene3DSetTransformsBin(buf []byte) error {
	if len(buf) == 0 {
		return nil
	}
	ptr := uint32(uintptr(unsafe.Pointer(&buf[0])))
	if rawScene3DSetTransformsBin(ptr, uint32(len(buf))) != 0 {
		return errors.New("scene3d_set_transforms_bin failed")
	}
	return nil
}

func Scene3DSetTextureBudget(maxTextures int) error {
	_, err := CallHost("scene3d.setTextureBudget", map[string]any{
		"maxTextures": maxTextures,
	})
	return err
}

func Scene3DSetTextureBudgetBytes(maxTextures int, maxBytes int64) error {
	payload := map[string]any{
		"maxTextures": maxTextures,
	}
	if maxBytes > 0 {
		payload["maxBytes"] = maxBytes
	}
	_, err := CallHost("scene3d.setTextureBudget", payload)
	return err
}

func Scene3DPreloadTextures(itemIDs []string, kind string) (int, error) {
	if len(itemIDs) == 0 {
		return 0, nil
	}
	if kind == "" {
		kind = "thumbnail"
	}
	res, err := CallHost("scene3d.preloadTextures", map[string]any{
		"itemIds": itemIDs,
		"kind":    kind,
	})
	if err != nil {
		return 0, err
	}
	if m, ok := res.(map[string]any); ok {
		if q, ok := m["queued"].(float64); ok {
			return int(q), nil
		}
	}
	return 0, nil
}

func Scene3DEvictTextures() error {
	_, err := CallHost("scene3d.evictTextures", nil)
	return err
}

func Scene3DTextureStats() (map[string]any, error) {
	res, err := CallHost("scene3d.textureStats", nil)
	if err != nil {
		return nil, err
	}
	if m, ok := res.(map[string]any); ok {
		return m, nil
	}
	return map[string]any{}, nil
}

func Scene3DSetAtmosphere(opts map[string]any) error {
	_, err := CallHost("scene3d.setAtmosphere", opts)
	return err
}

func InputSetRawKeys(enabled bool) error {
	_, err := CallHost("input.setRawKeys", map[string]any{"enabled": enabled})
	return err
}

func InputLockPointer() error {
	_, err := CallHost("input.lockPointer", nil)
	return err
}

func InputUnlockPointer() error {
	_, err := CallHost("input.unlockPointer", nil)
	return err
}

func FrameSetContinuous(enabled bool) error {
	_, err := CallHost("frame.setContinuous", map[string]any{"enabled": enabled})
	return err
}

func InputSetInteractive(enabled bool) error {
	_, err := CallHost("input.setInteractive", map[string]any{"enabled": enabled})
	return err
}

func GPUCreateShader(wgsl string) (uint32, error) {
	res, err := CallHost("gpu.createShader", map[string]any{"wgsl": wgsl})
	if err != nil {
		return 0, err
	}
	if f, ok := res.(float64); ok && f > 0 {
		return uint32(f), nil
	}
	return 0, errors.New("gpu.createShader returned invalid handle")
}

func GPUCreateBufferRaw(usage uint32, size uint32, data []byte) (uint32, error) {
	var ptr, length uint32
	if len(data) > 0 {
		ptr = uint32(uintptr(unsafe.Pointer(&data[0])))
		length = uint32(len(data))
	}
	h := rawGPUCreateBuffer(usage, size, ptr, length)
	if h == 0 {
		return 0, errors.New("gpu_create_buffer failed")
	}
	return h, nil
}

func GPUWriteBufferRaw(handle, offset uint32, data []byte) error {
	if handle == 0 || len(data) == 0 {
		return nil
	}
	ptr := uint32(uintptr(unsafe.Pointer(&data[0])))
	if rawGPUWriteBuffer(handle, offset, ptr, uint32(len(data))) != 0 {
		return errors.New("gpu_write_buffer failed")
	}
	return nil
}

func GPUCreateTextureRGBA(width, height uint32, mipmaps bool, rgba []byte) (uint32, error) {
	args := map[string]any{
		"width":   width,
		"height":  height,
		"mipmaps": mipmaps,
	}
	if len(rgba) > 0 {
		args["rgba"] = base64.StdEncoding.EncodeToString(rgba)
	}
	res, err := CallHost("gpu.createTexture", args)
	if err != nil {
		return 0, err
	}
	if f, ok := res.(float64); ok && f > 0 {
		return uint32(f), nil
	}
	return 0, errors.New("gpu.createTexture returned invalid handle")
}

func GPULoadCurrentItemTexture(mipmaps bool, maxEdge int) (uint32, int, int, error) {
	args := map[string]any{"mipmaps": mipmaps}
	if maxEdge > 0 {
		args["maxEdge"] = maxEdge
	}
	res, err := CallHost("gpu.loadCurrentItemTexture", args)
	if err != nil {
		return 0, 0, 0, err
	}
	m, _ := res.(map[string]any)
	tex, _ := m["texture"].(float64)
	w, _ := m["width"].(float64)
	h, _ := m["height"].(float64)
	if tex <= 0 {
		return 0, 0, 0, errors.New("gpu.loadCurrentItemTexture returned invalid handle")
	}
	return uint32(tex), int(w), int(h), nil
}

func GPUCreateSampler(filter, address string) (uint32, error) {
	res, err := CallHost("gpu.createSampler", map[string]any{
		"filter":  filter,
		"address": address,
	})
	if err != nil {
		return 0, err
	}
	if f, ok := res.(float64); ok && f > 0 {
		return uint32(f), nil
	}
	return 0, errors.New("gpu.createSampler returned invalid handle")
}

func GPUCapabilities() (map[string]any, error) {
	res, err := CallHost("gpu.capabilities", nil)
	if err != nil {
		return nil, err
	}
	if m, ok := res.(map[string]any); ok {
		return m, nil
	}
	return map[string]any{}, nil
}

func GPUCreatePipeline(desc map[string]any) (uint32, error) {
	res, err := CallHost("gpu.createPipeline", desc)
	if err != nil {
		return 0, err
	}
	if f, ok := res.(float64); ok && f > 0 {
		return uint32(f), nil
	}
	return 0, errors.New("gpu.createPipeline returned invalid handle")
}

func GPUCreateComputePipeline(desc map[string]any) (uint32, error) {
	res, err := CallHost("gpu.createComputePipeline", desc)
	if err != nil {
		return 0, err
	}
	if f, ok := res.(float64); ok && f > 0 {
		return uint32(f), nil
	}
	return 0, errors.New("gpu.createComputePipeline returned invalid handle")
}

func GPUCreateBindGroup(pipeline, group uint32, entries []map[string]any) (uint32, error) {
	res, err := CallHost("gpu.createBindGroup", map[string]any{
		"pipeline": pipeline,
		"group":    group,
		"entries":  entries,
	})
	if err != nil {
		return 0, err
	}
	if f, ok := res.(float64); ok && f > 0 {
		return uint32(f), nil
	}
	return 0, errors.New("gpu.createBindGroup returned invalid handle")
}

func GPUDispatch(commands []map[string]any) error {
	_, err := CallHost("gpu.dispatch", map[string]any{"commands": commands})
	return err
}

func GPUSubmit(commands []map[string]any) error {
	_, err := CallHost("gpu.submit", map[string]any{"commands": commands})
	return err
}

func GPURelease(handle uint32) error {
	_, err := CallHost("gpu.release", map[string]any{"handle": handle})
	return err
}

func GPURequestRender() error {
	_, err := CallHost("gpu.requestRender", nil)
	return err
}

func Render3DScene(scene map[string]any, opts map[string]any) (map[string]any, error) {
	payload := map[string]any{"scene": scene}
	for k, v := range opts {
		payload[k] = v
	}
	res, err := CallHost("render.render3DScene", payload)
	if err != nil {
		return nil, err
	}
	if m, ok := res.(map[string]any); ok {
		return m, nil
	}
	return nil, errors.New("render.render3DScene returned unexpected response")
}

func TasksStart(req map[string]any) (map[string]any, error) {
	res, err := CallHost("tasks.start", req)
	if err != nil {
		return nil, err
	}
	if m, ok := res.(map[string]any); ok {
		return m, nil
	}
	return nil, errors.New("tasks.start returned unexpected response")
}

func TasksList(status string, includeAcked bool) ([]map[string]any, error) {
	args := map[string]any{
		"includeAcked": includeAcked,
	}
	if status != "" {
		args["status"] = status
	}
	res, err := CallHost("tasks.list", args)
	if err != nil {
		return nil, err
	}
	rawList, _ := res.([]any)
	out := make([]map[string]any, 0, len(rawList))
	for _, item := range rawList {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out, nil
}

func TasksUpdateMeta(id string, meta map[string]any) error {
	_, err := CallHost("tasks.updateMeta", map[string]any{
		"id":   id,
		"meta": meta,
	})
	return err
}

func TasksAck(id string) error {
	_, err := CallHost("tasks.ack", map[string]any{"id": id})
	return err
}

func TasksCancel(id string) error {
	_, err := CallHost("tasks.cancel", map[string]any{"id": id})
	return err
}

//go:wasmexport bb_call
func bbCall(hookPtr, hookLen, reqPtr, reqLen uint32) uint64 {
	hook := string(bytesFromPtr(hookPtr, hookLen))
	var req map[string]any
	if rawReq := bytesFromPtr(reqPtr, reqLen); len(rawReq) > 0 {
		_ = json.Unmarshal(rawReq, &req)
	}
	if req == nil {
		req = map[string]any{}
	}
	fn, ok := hookHandlers[hook]
	if !ok {
		out, _ := json.Marshal(map[string]any{"ok": true, "result": nil})
		return packBytes(out)
	}
	res, err := fn(req)
	if err != nil {
		out, _ := json.Marshal(map[string]any{"ok": false, "error": err.Error()})
		return packBytes(out)
	}
	out, _ := json.Marshal(map[string]any{"ok": true, "result": res})
	return packBytes(out)
}

//go:wasmexport bb_mount
func bbMount(ctxPtr, ctxLen uint32) int32 {
	var ctx map[string]any
	if raw := bytesFromPtr(ctxPtr, ctxLen); len(raw) > 0 {
		_ = json.Unmarshal(raw, &ctx)
	}
	if ctx == nil {
		ctx = map[string]any{}
	}
	if nativeHandler.OnMount != nil {
		nativeHandler.OnMount(ctx)
	}
	return 0
}

//go:wasmexport bb_on_event
func bbOnEvent(evPtr, evLen uint32) {
	if nativeHandler.OnEvent == nil {
		return
	}
	var ev map[string]any
	if raw := bytesFromPtr(evPtr, evLen); len(raw) > 0 {
		_ = json.Unmarshal(raw, &ev)
	}
	if ev != nil {
		nativeHandler.OnEvent(ev)
	}
}

//go:wasmexport bb_on_pointer
func bbOnPointer(kind, button, flags, xBits, yBits, pBits uint32) {
	if nativeHandler.OnPointer == nil {
		return
	}
	nativeHandler.OnPointer(PointerEvent{
		Kind:     kind,
		Button:   button,
		Flags:    flags,
		X:        math.Float32frombits(xBits),
		Y:        math.Float32frombits(yBits),
		Pressure: math.Float32frombits(pBits),
	})
}

//go:wasmexport bb_on_frame
func bbOnFrame(dtBits, width, height uint32) {
	if nativeHandler.OnFrame != nil {
		nativeHandler.OnFrame(math.Float32frombits(dtBits), width, height)
	}
}

//go:wasmexport bb_on_unmount
func bbOnUnmount() {
	if nativeHandler.OnUnmount != nil {
		nativeHandler.OnUnmount()
	}
}
