package plugin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"bowerbird/core"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/eventloop"
	"github.com/MoeForge/moejs/webapi"
)

const (
	maxNativeAssetReadBytes = 128 << 20
	nativeUnmountTimeout    = 150 * time.Millisecond
)

type NativeSessionOptions struct {
	Plugin    *Plugin
	Entry     string
	Item      core.Item
	ThumbPath string
	Bindings  func(rt *moejs.Runtime, loop *eventloop.Loop) (map[string]any, error)
	OnStatus  func(text string)
	OnError   func(err error)
	OnClose   func()
}

type NativeSession struct {
	host        *Host
	plugin      *Plugin
	rt          *moejs.Runtime
	loop        *eventloop.Loop
	api         *webapi.API
	holdDone    func(func(*moejs.Runtime))
	removeRoots func()
	onError     func(error)
	onClose     func()

	hooksMu     sync.Mutex
	hooksObj    moejs.Value
	onEventFn   moejs.Value
	onFrameFn   moejs.Value
	onUnmountFn moejs.Value
	hasHooks    bool

	frameCount  atomic.Int64
	frameCPUNs  atomic.Int64
	lastFrameNs atomic.Int64
	eventCount  atomic.Int64
	eventCPUNs  atomic.Int64

	closed    atomic.Bool
	closeOnce sync.Once
}

func (h *Host) StartNativeSession(opts NativeSessionOptions) (*NativeSession, error) {
	if opts.Plugin == nil || opts.Plugin.Dir == "" {
		return nil, errors.New("native plugin session requires a valid plugin")
	}
	cleanEntry, err := core.CleanRelativePluginPath(strings.TrimSpace(opts.Entry))
	if err != nil {
		return nil, err
	}
	mod, err := h.compilePluginFile(opts.Plugin, cleanEntry)
	if err != nil {
		return nil, err
	}

	rt := moejs.NewRuntime(moejs.Options{
		MemoryLimit:        pluginMemoryLimit,
		DisableDynamicCode: true,
	})
	sess := &NativeSession{
		host:    h,
		plugin:  opts.Plugin,
		rt:      rt,
		onError: opts.OnError,
		onClose: opts.OnClose,
	}
	loop, err := eventloop.New(rt, eventloop.Options{
		OnError: func(err error) {
			sess.reportError("event loop", err)
		},
	})
	if err != nil {
		return nil, err
	}
	sess.loop = loop

	api, err := webapi.Install(loop, webapi.Options{
		Client: h.currentHTTPClient(),
		Allow:  h.fetchAllowFunc(opts.Plugin, "native"),
	})
	if err != nil {
		return nil, err
	}
	sess.api = api

	if err := h.installGlobals(rt, opts.Plugin, "native"); err != nil {
		api.Close()
		return nil, err
	}

	sess.removeRoots = rt.AddLiveRoots(func(add func(moejs.Value)) {
		sess.hooksMu.Lock()
		defer sess.hooksMu.Unlock()
		if sess.hasHooks {
			add(sess.hooksObj)
			add(sess.onEventFn)
			add(sess.onFrameFn)
			add(sess.onUnmountFn)
		}
	})

	sess.holdDone = loop.Hold()
	if err := loop.Start(); err != nil {
		sess.holdDone(nil)
		if sess.removeRoots != nil {
			sess.removeRoots()
		}
		api.Close()
		return nil, err
	}

	ctxObj, err := sess.buildContextObject(opts)
	if err != nil {
		sess.Close()
		return nil, err
	}

	initDone := make(chan error, 1)
	mountStarted := time.Now()
	ok := loop.RunOnLoop(func(rt *moejs.Runtime) {
		if err := rt.Load(mod); err != nil {
			initDone <- err
			return
		}
		mountVal, found := rt.Export("mount")
		if !found {
			if def, hasDef := rt.Export("default"); hasDef {
				mountVal = def
				found = true
			}
		}
		if !found {
			initDone <- errors.New("native plugin entry must export mount(ctx)")
			return
		}
		ctxVal, err := rt.FromGo(ctxObj)
		if err != nil {
			initDone <- err
			return
		}
		res, err := rt.CallFunction(mountVal, moejs.Undefined(), ctxVal)
		if err != nil {
			initDone <- err
			return
		}
		sess.captureHooksOrPromise(rt, res)
		initDone <- nil
	})
	if !ok {
		sess.Close()
		return nil, errors.New("native plugin loop failed to accept mount task")
	}
	if err := <-initDone; err != nil {
		h.monitor.recordSpan(ExecutionSpan{
			PluginID:   opts.Plugin.Manifest.ID,
			Lane:       opts.Plugin.Manifest.ID,
			Kind:       "error",
			Label:      "mount",
			Detail:     cleanEntry + ": " + err.Error(),
			StartedAt:  mountStarted,
			DurationMs: float64(time.Since(mountStarted).Microseconds()) / 1000.0,
			Failed:     true,
		})
		sess.Close()
		return nil, err
	}
	h.monitor.registerJS(sess, opts.Plugin.Manifest.ID, cleanEntry)
	h.monitor.recordSpan(ExecutionSpan{
		PluginID:   opts.Plugin.Manifest.ID,
		Lane:       opts.Plugin.Manifest.ID,
		Kind:       "cpu",
		Label:      "mount",
		Detail:     cleanEntry,
		StartedAt:  mountStarted,
		DurationMs: float64(time.Since(mountStarted).Microseconds()) / 1000.0,
	})
	return sess, nil
}

func (s *NativeSession) buildContextObject(opts NativeSessionOptions) (map[string]any, error) {
	settings := map[string]string{}
	for _, setting := range opts.Plugin.Manifest.Settings {
		if setting.Default != "" {
			settings[setting.Key] = setting.Default
		}
	}
	for k, v := range opts.Plugin.Settings {
		settings[k] = v
	}
	getSetting := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		key := moejs.Arg(args, 0).String()
		value := settings[key]
		if len(args) > 1 && value == "" {
			value = moejs.Arg(args, 1).String()
		}
		return moejs.String(value), nil
	})
	logFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		level := "info"
		msg := ""
		detail := ""
		if len(args) >= 2 {
			level = strings.ToLower(moejs.Arg(args, 0).String())
			msg = moejs.Arg(args, 1).String()
			if len(args) >= 3 {
				detail = moejs.Arg(args, 2).String()
			}
		} else if len(args) == 1 {
			msg = moejs.Arg(args, 0).String()
		}
		s.host.logPlugin(level, opts.Plugin, msg, "native "+detail, 0)
		return moejs.Undefined(), nil
	})
	setStatus := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if opts.OnStatus != nil {
			opts.OnStatus(moejs.Arg(args, 0).String())
		}
		return moejs.Undefined(), nil
	})

	itemSnapshot := pluginItemSnapshot(opts.Item)
	if tp := strings.TrimSpace(opts.ThumbPath); tp != "" {
		itemSnapshot["thumbPath"] = tp
	}
	canReadAsset := hasAssetPermission(opts.Plugin.Manifest, "read")
	currentAsset := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		return s.rt.FromGo(itemSnapshot)
	})
	assetSize := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		if !canReadAsset {
			return s.rt.FromGo(int64(0))
		}
		if opts.Item.Size > 0 {
			return s.rt.FromGo(opts.Item.Size)
		}
		fp := strings.TrimSpace(opts.Item.FilePath)
		if fp == "" || strings.HasPrefix(fp, "http://") || strings.HasPrefix(fp, "https://") {
			return s.rt.FromGo(int64(0))
		}
		if info, err := os.Stat(fp); err == nil {
			return s.rt.FromGo(info.Size())
		}
		return s.rt.FromGo(int64(0))
	})
	readBytes := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		p, settle := s.loop.NewPromise()
		if !canReadAsset {
			settle(func(*moejs.Runtime) (moejs.Value, error) {
				return moejs.Undefined(), errors.New("asset read permission denied")
			})
			return p, nil
		}
		var offset int64
		var length int64 = -1
		if len(args) > 0 && args[0].IsNumber() {
			if raw, err := s.rt.ToGo(args[0]); err == nil {
				offset = toInt64(raw)
			}
		}
		if len(args) > 1 && args[1].IsNumber() {
			if raw, err := s.rt.ToGo(args[1]); err == nil {
				length = toInt64(raw)
			}
		}
		filePath := opts.Item.FilePath
		go func() {
			data, err := readFileSlice(filePath, offset, length, maxNativeAssetReadBytes)
			settle(func(rt *moejs.Runtime) (moejs.Value, error) {
				if err != nil {
					return moejs.Undefined(), err
				}
				return rt.FromGo(data)
			})
		}()
		return p, nil
	})
	readText := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		p, settle := s.loop.NewPromise()
		if !canReadAsset {
			settle(func(*moejs.Runtime) (moejs.Value, error) {
				return moejs.Undefined(), errors.New("asset read permission denied")
			})
			return p, nil
		}
		var maxBytes int64 = 16 << 20
		if len(args) > 0 && args[0].IsNumber() {
			if raw, err := s.rt.ToGo(args[0]); err == nil {
				if v := toInt64(raw); v > 0 {
					maxBytes = v
				}
			}
		}
		filePath := opts.Item.FilePath
		go func() {
			data, err := readFileSlice(filePath, 0, maxBytes, maxNativeAssetReadBytes)
			settle(func(rt *moejs.Runtime) (moejs.Value, error) {
				if err != nil {
					return moejs.Undefined(), err
				}
				return moejs.String(string(data)), nil
			})
		}()
		return p, nil
	})
	readThumbBytes := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		p, settle := s.loop.NewPromise()
		if !canReadAsset {
			settle(func(*moejs.Runtime) (moejs.Value, error) {
				return moejs.Undefined(), errors.New("asset read permission denied")
			})
			return p, nil
		}
		thumbPath := strings.TrimSpace(opts.ThumbPath)
		go func() {
			if thumbPath == "" {
				settle(func(rt *moejs.Runtime) (moejs.Value, error) {
					return rt.FromGo(nil)
				})
				return
			}
			data, err := readFileSlice(thumbPath, 0, -1, maxNativeAssetReadBytes)
			settle(func(rt *moejs.Runtime) (moejs.Value, error) {
				if err != nil {
					return rt.FromGo(nil)
				}
				return rt.FromGo(data)
			})
		}()
		return p, nil
	})

	ctxObj := map[string]any{
		"item": itemSnapshot,
		"assets": map[string]any{
			"current":        currentAsset,
			"size":           assetSize,
			"readBytes":      readBytes,
			"readText":       readText,
			"readThumbBytes": readThumbBytes,
		},
		"settings": map[string]any{
			"get": getSetting,
		},
		"storage":   s.host.buildStorageBindingAsync(s.rt, s.loop, opts.Plugin, s),
		"log":       logFn,
		"setStatus": setStatus,
	}
	if sqliteAPI := s.host.buildSQLiteBinding(s.rt, opts.Plugin); sqliteAPI != nil {
		ctxObj["sqlite"] = sqliteAPI
	}
	if fsAPI := s.host.buildFSBinding(s.rt, opts.Plugin); fsAPI != nil {
		ctxObj["fs"] = fsAPI
	}
	if libAPI := s.host.buildLibraryBinding(context.Background(), s.rt, s.loop, opts.Plugin); libAPI != nil {
		ctxObj["library"] = libAPI
	}
	if mlAPI := s.host.buildMLBinding(s.rt, opts.Plugin); mlAPI != nil {
		ctxObj["ml"] = mlAPI
	}
	if aiAPI := s.host.buildAIBinding(context.Background(), s.rt, s.loop, opts.Plugin); aiAPI != nil {
		ctxObj["ai"] = aiAPI
	}
	if renderAPI := s.host.buildRenderBinding(context.Background(), s.rt, opts.Plugin); renderAPI != nil {
		ctxObj["render"] = renderAPI
	}
	if tasksAPI := s.host.buildTasksBinding(s.rt, opts.Plugin); tasksAPI != nil {
		ctxObj["tasks"] = tasksAPI
	}
	if pluginsAPI := s.host.buildPluginsBinding(context.Background(), s.rt, opts.Plugin); pluginsAPI != nil {
		ctxObj["plugins"] = pluginsAPI
	}
	if opts.Bindings != nil {
		extra, err := opts.Bindings(s.rt, s.loop)
		if err != nil {
			return nil, err
		}
		for k, v := range extra {
			if existing, ok := ctxObj[k].(map[string]any); ok {
				if added, ok := v.(map[string]any); ok {
					for subK, subV := range added {
						existing[subK] = subV
					}
					continue
				}
			}
			ctxObj[k] = v
		}
	}
	return ctxObj, nil
}

func (s *NativeSession) captureHooksOrPromise(rt *moejs.Runtime, res moejs.Value) {
	if state, val, ok := moejs.PromiseResult(res); ok {
		switch state {
		case moejs.PromiseFulfilled:
			s.captureHooks(rt, val)
			return
		case moejs.PromiseRejected:
			reason, _ := rt.ToGo(val)
			s.reportError("mount rejected", fmt.Errorf("%v", reason))
			return
		default:
			thenFn, err := rt.Get(res, "then")
			if err != nil || !thenFn.IsObject() {
				return
			}
			onFulfilled := rt.Function("onMounted", 1, func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
				s.captureHooks(rt, moejs.Arg(args, 0))
				return moejs.Undefined(), nil
			})
			onRejected := rt.Function("onMountError", 1, func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
				reason, _ := rt.ToGo(moejs.Arg(args, 0))
				s.reportError("mount rejected", fmt.Errorf("%v", reason))
				return moejs.Undefined(), nil
			})
			_, _ = rt.CallFunction(thenFn, res, onFulfilled, onRejected)
			return
		}
	}
	s.captureHooks(rt, res)
}

func (s *NativeSession) captureHooks(rt *moejs.Runtime, val moejs.Value) {
	if !val.IsObject() {
		return
	}
	onEvent, _ := rt.Get(val, "onEvent")
	onFrame, _ := rt.Get(val, "onFrame")
	onUnmount, _ := rt.Get(val, "onUnmount")

	s.hooksMu.Lock()
	s.hooksObj = val
	s.onEventFn = onEvent
	s.onFrameFn = onFrame
	s.onUnmountFn = onUnmount
	s.hasHooks = true
	s.hooksMu.Unlock()
}

func (s *NativeSession) DispatchEvent(event map[string]any) {
	if s == nil || s.closed.Load() || s.loop == nil {
		return
	}
	s.loop.RunOnLoop(func(rt *moejs.Runtime) {
		s.hooksMu.Lock()
		hooksObj := s.hooksObj
		fn := s.onEventFn
		has := s.hasHooks
		s.hooksMu.Unlock()
		if !has || !fn.IsObject() {
			return
		}
		arg, err := rt.FromGo(event)
		if err != nil {
			s.reportError("event encode", err)
			return
		}
		started := time.Now()
		_, err = rt.CallFunction(fn, hooksObj, arg)
		elapsed := time.Since(started)
		s.eventCount.Add(1)
		s.eventCPUNs.Add(elapsed.Nanoseconds())
		if err != nil {
			s.reportError("onEvent", err)
		}
		if s.host != nil && s.plugin != nil && (err != nil || elapsed >= 2*time.Millisecond) {
			evType, _ := event["type"].(string)
			kind := "cpu"
			if err != nil {
				kind = "error"
			}
			s.host.monitor.recordSpan(ExecutionSpan{
				PluginID:   s.plugin.Manifest.ID,
				Lane:       s.plugin.Manifest.ID,
				Kind:       kind,
				Label:      "onEvent:" + evType,
				StartedAt:  started,
				DurationMs: float64(elapsed.Microseconds()) / 1000.0,
				Failed:     err != nil,
			})
		}
	})
}

func (s *NativeSession) DispatchFrame(dt float64, width, height float64) {
	if s == nil || s.closed.Load() || s.loop == nil {
		return
	}
	s.loop.RunOnLoop(func(rt *moejs.Runtime) {
		s.hooksMu.Lock()
		hooksObj := s.hooksObj
		fn := s.onFrameFn
		has := s.hasHooks
		s.hooksMu.Unlock()
		if !has || !fn.IsObject() {
			return
		}
		started := time.Now()
		dtVal, _ := rt.FromGo(dt)
		wVal, _ := rt.FromGo(width)
		hVal, _ := rt.FromGo(height)
		_, err := rt.CallFunction(fn, hooksObj, dtVal, wVal, hVal)
		elapsed := time.Since(started)
		ns := elapsed.Nanoseconds()
		count := s.frameCount.Add(1)
		s.frameCPUNs.Add(ns)
		s.lastFrameNs.Store(ns)
		if err != nil {
			s.reportError("onFrame", err)
		}
		if s.host != nil && s.plugin != nil && (err != nil || elapsed >= 4*time.Millisecond || count%60 == 1) {
			kind := "cpu"
			if err != nil {
				kind = "error"
			}
			s.host.monitor.recordSpan(ExecutionSpan{
				PluginID:   s.plugin.Manifest.ID,
				Lane:       s.plugin.Manifest.ID,
				Kind:       kind,
				Label:      "onFrame",
				Detail:     fmt.Sprintf("#%d %.0fx%.0f", count, width, height),
				StartedAt:  started,
				DurationMs: float64(elapsed.Microseconds()) / 1000.0,
				Failed:     err != nil,
			})
		}
	})
}

func (s *NativeSession) CPUSnapshot() (frameCount int64, frameCPUMs, lastFrameMs float64, eventCount int64, eventCPUMs float64) {
	if s == nil {
		return 0, 0, 0, 0, 0
	}
	return s.frameCount.Load(), float64(s.frameCPUNs.Load()) / 1e6, float64(s.lastFrameNs.Load()) / 1e6, s.eventCount.Load(), float64(s.eventCPUNs.Load()) / 1e6
}

func (s *NativeSession) StatsSnapshot() moejs.Stats {
	if s == nil || s.closed.Load() || s.loop == nil || s.rt == nil {
		return moejs.Stats{}
	}
	ch := make(chan moejs.Stats, 1)
	posted := s.loop.RunOnLoop(func(rt *moejs.Runtime) {
		ch <- rt.Stats()
	})
	if !posted {
		return moejs.Stats{}
	}
	select {
	case st := <-ch:
		return st
	case <-time.After(30 * time.Millisecond):
		return moejs.Stats{}
	}
}

func (s *NativeSession) Close() {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() {
		s.closed.Store(true)
		if s.host != nil {
			s.host.monitor.unregisterJS(s)
		}
		if s.loop != nil {
			done := make(chan struct{})
			posted := s.loop.RunOnLoop(func(rt *moejs.Runtime) {
				defer close(done)
				s.hooksMu.Lock()
				hooksObj := s.hooksObj
				fn := s.onUnmountFn
				has := s.hasHooks
				s.hasHooks = false
				s.hooksObj = moejs.Undefined()
				s.onEventFn = moejs.Undefined()
				s.onFrameFn = moejs.Undefined()
				s.onUnmountFn = moejs.Undefined()
				s.hooksMu.Unlock()
				if has && fn.IsObject() {
					_, _ = rt.CallFunction(fn, hooksObj)
				}
			})
			if posted {
				select {
				case <-done:
				case <-time.After(nativeUnmountTimeout):
					s.loop.Interrupt("unmount timeout")
				}
			}
			if s.holdDone != nil {
				s.holdDone(nil)
			}
			s.loop.Terminate()
		}
		if s.removeRoots != nil {
			s.removeRoots()
		}
		if s.api != nil {
			s.api.Close()
		}
		if s.onClose != nil {
			s.onClose()
		}
	})
}

func (s *NativeSession) reportError(stage string, err error) {
	if err == nil {
		return
	}
	if s.host != nil && s.plugin != nil {
		s.host.logPlugin("error", s.plugin, "native "+stage, err.Error(), 0)
	}
	if s.onError != nil {
		s.onError(err)
	}
}

func hasAssetPermission(m Manifest, perm string) bool {
	for _, p := range m.Permissions.Assets {
		if strings.EqualFold(strings.TrimSpace(p), perm) {
			return true
		}
	}
	return false
}

func pluginItemSnapshot(item core.Item) map[string]any {
	return map[string]any{
		"id":           item.ID,
		"name":         item.Name,
		"filename":     item.Filename,
		"extension":    item.Extension,
		"mimeType":     item.MimeType,
		"size":         item.Size,
		"width":        item.Width,
		"height":       item.Height,
		"hasThumbnail": item.HasThumbnail,
		"filePath":     item.FilePath,
	}
}

var nativeAssetHTTPClient = &http.Client{Timeout: 25 * time.Second}

func readFileSlice(path string, offset, length, maxBytes int64) ([]byte, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return nil, errors.New("asset path is empty")
	}
	if offset < 0 {
		offset = 0
	}
	limit := maxBytes
	if length >= 0 && length < limit {
		limit = length
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		resp, err := nativeAssetHTTPClient.Get(trimmed)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		all, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
		if err != nil {
			return nil, err
		}
		if int64(len(all)) > maxBytes {
			return nil, fmt.Errorf("asset exceeds max read size (%d bytes)", maxBytes)
		}
		if offset >= int64(len(all)) {
			return []byte{}, nil
		}
		sliced := all[offset:]
		if length >= 0 && int64(len(sliced)) > length {
			sliced = sliced[:length]
		}
		return sliced, nil
	}
	f, err := os.Open(trimmed)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if offset > 0 {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return nil, err
		}
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		if length >= 0 {
			data = data[:limit]
		} else {
			return nil, fmt.Errorf("asset exceeds max read size (%d bytes)", maxBytes)
		}
	}
	return data, nil
}

func toInt64(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	default:
		return 0
	}
}
