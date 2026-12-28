package plugin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"bowerbird/core"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

type wasmStateKey struct{}

type wasmHostCallState struct {
	host            *Host
	plugin          *Plugin
	hook            string
	extraCall       func(method string, args map[string]any) (any, error)
	onCapsules      func(raw []byte) error
	onAppendBaked   func(raw []byte) error
	onLiveReset     func() error
	onLiveAppend    func(raw []byte) error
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
		db, err := h.sqlitePool.open(dbPath)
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
		db, err := h.sqlitePool.open(dbPath)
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
		resolved, err := h.resolvePluginFSPath(p, target, false)
		if err != nil {
			return nil, err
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

	case "library.listCanvases":
		b := h.currentLibraryBridge()
		if b == nil {
			return []any{}, nil
		}
		return b.ListCanvases()

	case "library.getCanvas":
		b := h.currentLibraryBridge()
		if b == nil {
			return nil, errors.New("library bridge unavailable")
		}
		id, _ := args["id"].(string)
		return b.GetCanvas(id)

	case "library.createCanvas":
		b := h.currentLibraryBridge()
		if b == nil {
			return nil, errors.New("library bridge unavailable")
		}
		name, _ := args["name"].(string)
		var itemIDs []string
		if rawIDs, ok := args["itemIds"].([]any); ok {
			for _, v := range rawIDs {
				if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
					itemIDs = append(itemIDs, s)
				}
			}
		}
		return b.CreateCanvas(name, itemIDs)

	case "library.saveCanvasData":
		b := h.currentLibraryBridge()
		if b == nil {
			return nil, errors.New("library bridge unavailable")
		}
		id, _ := args["id"].(string)
		rawData, err := json.Marshal(args["data"])
		if err != nil {
			return nil, err
		}
		var data core.CanvasData
		if err := json.Unmarshal(rawData, &data); err != nil {
			return nil, err
		}
		return b.SaveCanvasData(id, data)

	case "library.deleteCanvas":
		b := h.currentLibraryBridge()
		if b == nil {
			return nil, errors.New("library bridge unavailable")
		}
		id, _ := args["id"].(string)
		if err := b.DeleteCanvas(id); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil

	case "library.renderCanvasHeadless":
		b := h.currentLibraryBridge()
		if b == nil {
			return nil, errors.New("library bridge unavailable")
		}
		return b.RenderCanvasHeadless(ctx, args)

	case "library.listItems":
		b := h.currentLibraryBridge()
		if b == nil {
			return []any{}, nil
		}
		limit := 100
		if v, ok := args["limit"].(float64); ok && v > 0 {
			limit = int(v)
		}
		offset := 0
		if v, ok := args["offset"].(float64); ok && v > 0 {
			offset = int(v)
		}
		query, _ := args["query"].(string)
		items, total, err := b.ListItems(limit, offset, query)
		if err != nil {
			return nil, err
		}
		return map[string]any{"items": items, "total": total}, nil

	case "library.getItem":
		b := h.currentLibraryBridge()
		if b == nil {
			return nil, errors.New("library bridge unavailable")
		}
		id, _ := args["id"].(string)
		return b.GetItem(id)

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
	cfg := wazero.NewModuleConfig().WithName("")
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
	started := time.Now()
	argsJSON, err := json.Marshal(args)
	if err != nil {
		return err
	}
	h.logPlugin("info", p, "wasm hook "+hook, "start args="+summarizeBytes(argsJSON), 0)

	callCtx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()
	callCtx = context.WithValue(callCtx, wasmStateKey{}, &wasmHostCallState{
		host:   h,
		plugin: p,
		hook:   hook,
	})

	mod, err := h.instantiateWasm(callCtx, p, p.Manifest.Main)
	if err != nil {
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
		h.logPlugin("error", p, "wasm hook "+hook, err.Error(), time.Since(started).Milliseconds())
		return err
	}
	if len(resVals) == 0 || resVals[0] == 0 {
		return nil
	}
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
	if out != nil && len(envelope.Result) > 0 && string(envelope.Result) != "null" {
		if err := json.Unmarshal(envelope.Result, out); err != nil {
			return err
		}
	}
	h.logPlugin("info", p, "wasm hook "+hook, "ok", time.Since(started).Milliseconds())
	return nil
}

type WasmNativeSessionOptions struct {
	Plugin        *Plugin
	Entry         string
	Item          core.Item
	ExtraHostCall func(method string, args map[string]any) (any, error)
	OnCapsules    func(raw []byte) error
	OnAppendBaked func(raw []byte) error
	OnLiveReset   func() error
	OnLiveAppend  func(raw []byte) error
	OnError       func(error)
	OnClose       func()
}

type WasmNativeSession struct {
	host        *Host
	plugin      *Plugin
	mu          sync.RWMutex
	mod         api.Module
	ctx         context.Context
	cancel      context.CancelFunc
	onEventFn   api.Function
	onPointerFn api.Function
	onFrameFn   api.Function
	unmountFn   api.Function
	onError     func(error)
	onClose     func()
	events      chan func()
	done        chan struct{}
	closeOnce   sync.Once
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
	ctx = context.WithValue(ctx, wasmStateKey{}, &wasmHostCallState{
		host:          h,
		plugin:        opts.Plugin,
		hook:          "native",
		extraCall:     opts.ExtraHostCall,
		onCapsules:    opts.OnCapsules,
		onAppendBaked: opts.OnAppendBaked,
		onLiveReset:   opts.OnLiveReset,
		onLiveAppend:  opts.OnLiveAppend,
	})
	s := &WasmNativeSession{
		host:    h,
		plugin:  opts.Plugin,
		ctx:     ctx,
		cancel:  cancel,
		onError: opts.OnError,
		onClose: opts.OnClose,
		events:  make(chan func(), 512),
		done:    make(chan struct{}),
	}

	go func() {
		defer close(s.done)
		mod, err := h.instantiateWasm(s.ctx, opts.Plugin, entry)
		if err != nil {
			if s.onError != nil && s.ctx.Err() == nil {
				s.onError(err)
			}
			if s.onClose != nil {
				s.onClose()
			}
			return
		}
		s.mu.Lock()
		s.mod = mod
		s.onEventFn = mod.ExportedFunction("bb_on_event")
		s.onPointerFn = mod.ExportedFunction("bb_on_pointer")
		s.onFrameFn = mod.ExportedFunction("bb_on_frame")
		s.unmountFn = mod.ExportedFunction("bb_on_unmount")
		s.mu.Unlock()

		if mountFn := mod.ExportedFunction("bb_mount"); mountFn != nil && s.ctx.Err() == nil {
			initPayload, _ := json.Marshal(map[string]any{
				"item": opts.Item,
			})
			ptr, length, err := writeToWasmGuest(s.ctx, mod, initPayload)
			if err != nil {
				if s.onError != nil {
					s.onError(err)
				}
			} else if _, err := mountFn.Call(s.ctx, uint64(ptr), uint64(length)); err != nil {
				if s.onError != nil {
					s.onError(err)
				}
			}
		}
		for {
			select {
			case <-s.ctx.Done():
				if s.unmountFn != nil {
					_, _ = s.unmountFn.Call(context.Background())
				}
				_ = mod.Close(context.Background())
				if s.onClose != nil {
					s.onClose()
				}
				return
			case fn := <-s.events:
				if fn != nil {
					fn()
				}
			}
		}
	}()

	return s, nil
}

func (s *WasmNativeSession) DispatchEvent(ev map[string]any) {
	if s == nil {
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
		if _, err := fn.Call(s.ctx, uint64(ptr), uint64(length)); err != nil && s.onError != nil {
			s.onError(err)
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
		if _, err := fn.Call(s.ctx, uint64(dtBits), uint64(width), uint64(height)); err != nil && s.onError != nil {
			s.onError(err)
		}
	}:
	default:
	}
}

func (s *WasmNativeSession) Close() {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() {
		s.cancel()
	})
}
