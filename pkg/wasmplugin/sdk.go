//go:build wasip1 && wasm

package wasmplugin

import (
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
	if err := json.Unmarshal(raw, &envelope); err != nil {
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

func UIRender(node map[string]any) error {
	_, err := CallHost("ui.render", node)
	return err
}

func UIRenderSidebar(node map[string]any) error {
	_, err := CallHost("ui.renderSidebar", node)
	return err
}

func UIRenderHeader(content, actions map[string]any) error {
	_, err := CallHost("ui.renderHeader", map[string]any{
		"content": content,
		"actions": actions,
	})
	return err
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

func Log(level, message, detail string) {
	_, _ = CallHost("log", map[string]any{
		"level":   level,
		"message": message,
		"detail":  detail,
	})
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
