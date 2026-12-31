package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/eventloop"
)

const (
	maxStorageKeyLen     = 256
	maxStorageValueBytes = 256 << 10
	maxStorageKeys       = 1024
	maxStorageTotalBytes = 4 << 20
)

type pluginStorageEntry struct {
	mu         sync.Mutex
	path       string
	legacyPath string
	loaded     bool
	data       map[string]string
}

type storagePool struct {
	mu      sync.Mutex
	entries map[string]*pluginStorageEntry
}

func newStoragePool() *storagePool {
	return &storagePool{
		entries: make(map[string]*pluginStorageEntry),
	}
}

func (h *Host) pluginStoragePaths(pluginID string) (string, string, error) {
	id := strings.TrimSpace(pluginID)
	if id == "" || strings.Contains(id, "..") || strings.ContainsAny(id, `/\`) {
		return "", "", fmt.Errorf("invalid plugin id %q", pluginID)
	}
	canonical := filepath.Join(h.pluginDataDir(id), "storage.json")
	legacy := filepath.Join(filepath.Dir(h.baseDir), "plugin-storage", id+".json")
	return canonical, legacy, nil
}

func (h *Host) storageEntry(pluginID string) (*pluginStorageEntry, error) {
	canonical, legacy, err := h.pluginStoragePaths(pluginID)
	if err != nil {
		return nil, err
	}
	if h.storage == nil {
		return nil, errors.New("plugin storage unavailable")
	}
	h.storage.mu.Lock()
	defer h.storage.mu.Unlock()
	if existing, ok := h.storage.entries[pluginID]; ok {
		return existing, nil
	}
	entry := &pluginStorageEntry{
		path:       canonical,
		legacyPath: legacy,
		data:       make(map[string]string),
	}
	h.storage.entries[pluginID] = entry
	return entry, nil
}

func (e *pluginStorageEntry) ensureLoadedLocked() {
	if e.loaded {
		return
	}
	e.loaded = true
	if e.data == nil {
		e.data = make(map[string]string)
	}
	raw, err := os.ReadFile(e.path)
	if err != nil && e.legacyPath != "" {
		raw, err = os.ReadFile(e.legacyPath)
	}
	if err != nil || len(raw) == 0 {
		return
	}
	var parsed map[string]string
	if err := json.Unmarshal(raw, &parsed); err == nil && parsed != nil {
		e.data = parsed
	}
}

func (e *pluginStorageEntry) persistLocked() error {
	if e.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(e.path), 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(e.data)
	if err != nil {
		return err
	}
	tmp := e.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, e.path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func validateStorageKey(raw string) (string, error) {
	key := strings.TrimSpace(raw)
	if key == "" {
		return "", errors.New("storage key is required")
	}
	if len(key) > maxStorageKeyLen {
		return "", fmt.Errorf("storage key exceeds %d bytes", maxStorageKeyLen)
	}
	if strings.ContainsAny(key, "\x00\r\n") {
		return "", errors.New("storage key contains invalid control characters")
	}
	return key, nil
}

func checkStorageQuotas(data map[string]string) error {
	if len(data) > maxStorageKeys {
		return fmt.Errorf("storage key limit (%d) exceeded", maxStorageKeys)
	}
	total := 0
	for k, v := range data {
		if len(v) > maxStorageValueBytes {
			return fmt.Errorf("storage value for %q exceeds %d bytes", k, maxStorageValueBytes)
		}
		total += len(k) + len(v)
	}
	if total > maxStorageTotalBytes {
		return fmt.Errorf("storage quota (%d bytes) exceeded", maxStorageTotalBytes)
	}
	return nil
}

func (h *Host) notifyStorageChanged(pluginID string, keys []string, origin any) {
	if h == nil || h.monitor == nil || len(keys) == 0 {
		return
	}
	sort.Strings(keys)
	ev := map[string]any{
		"type":  "storageChanged",
		"scope": "global",
		"keys":  keys,
	}
	jsList, wasmList := h.monitor.sessionsForPlugin(pluginID)
	for _, s := range jsList {
		if origin != nil && any(s) == origin {
			continue
		}
		s.DispatchEvent(ev)
	}
	for _, s := range wasmList {
		if origin != nil && any(s) == origin {
			continue
		}
		s.DispatchEvent(ev)
	}
}

func (h *Host) StorageGet(pluginID, rawKey string) (string, bool, error) {
	key, err := validateStorageKey(rawKey)
	if err != nil {
		return "", false, err
	}
	entry, err := h.storageEntry(pluginID)
	if err != nil {
		return "", false, err
	}
	entry.mu.Lock()
	entry.ensureLoadedLocked()
	val, ok := entry.data[key]
	entry.mu.Unlock()
	return val, ok, nil
}

func (h *Host) StorageSet(pluginID, rawKey, value string, origin any) error {
	key, err := validateStorageKey(rawKey)
	if err != nil {
		return err
	}
	if len(value) > maxStorageValueBytes {
		return fmt.Errorf("storage value for %q exceeds %d bytes", key, maxStorageValueBytes)
	}
	entry, err := h.storageEntry(pluginID)
	if err != nil {
		return err
	}
	entry.mu.Lock()
	entry.ensureLoadedLocked()
	prev, existed := entry.data[key]
	if existed && prev == value {
		entry.mu.Unlock()
		return nil
	}
	entry.data[key] = value
	if err := checkStorageQuotas(entry.data); err != nil {
		if existed {
			entry.data[key] = prev
		} else {
			delete(entry.data, key)
		}
		entry.mu.Unlock()
		return err
	}
	if err := entry.persistLocked(); err != nil {
		if existed {
			entry.data[key] = prev
		} else {
			delete(entry.data, key)
		}
		entry.mu.Unlock()
		return err
	}
	entry.mu.Unlock()
	h.notifyStorageChanged(pluginID, []string{key}, origin)
	return nil
}

func (h *Host) StorageSetMany(pluginID string, rawEntries map[string]string, origin any) error {
	if len(rawEntries) == 0 {
		return nil
	}
	clean := make(map[string]string, len(rawEntries))
	for k, v := range rawEntries {
		ck, err := validateStorageKey(k)
		if err != nil {
			return err
		}
		if len(v) > maxStorageValueBytes {
			return fmt.Errorf("storage value for %q exceeds %d bytes", ck, maxStorageValueBytes)
		}
		clean[ck] = v
	}
	entry, err := h.storageEntry(pluginID)
	if err != nil {
		return err
	}
	entry.mu.Lock()
	entry.ensureLoadedLocked()
	backup := make(map[string]string, len(entry.data))
	for k, v := range entry.data {
		backup[k] = v
	}
	changed := make([]string, 0, len(clean))
	for k, v := range clean {
		if prev, existed := entry.data[k]; !existed || prev != v {
			entry.data[k] = v
			changed = append(changed, k)
		}
	}
	if len(changed) == 0 {
		entry.mu.Unlock()
		return nil
	}
	if err := checkStorageQuotas(entry.data); err != nil {
		entry.data = backup
		entry.mu.Unlock()
		return err
	}
	if err := entry.persistLocked(); err != nil {
		entry.data = backup
		entry.mu.Unlock()
		return err
	}
	entry.mu.Unlock()
	h.notifyStorageChanged(pluginID, changed, origin)
	return nil
}

func (h *Host) StorageRemove(pluginID, rawKey string, origin any) error {
	key, err := validateStorageKey(rawKey)
	if err != nil {
		return err
	}
	entry, err := h.storageEntry(pluginID)
	if err != nil {
		return err
	}
	entry.mu.Lock()
	entry.ensureLoadedLocked()
	prev, existed := entry.data[key]
	if !existed {
		entry.mu.Unlock()
		return nil
	}
	delete(entry.data, key)
	if err := entry.persistLocked(); err != nil {
		entry.data[key] = prev
		entry.mu.Unlock()
		return err
	}
	entry.mu.Unlock()
	h.notifyStorageChanged(pluginID, []string{key}, origin)
	return nil
}

func (h *Host) StorageKeys(pluginID, prefix string) ([]string, error) {
	entry, err := h.storageEntry(pluginID)
	if err != nil {
		return nil, err
	}
	entry.mu.Lock()
	entry.ensureLoadedLocked()
	out := make([]string, 0, len(entry.data))
	for k := range entry.data {
		if prefix == "" || strings.HasPrefix(k, prefix) {
			out = append(out, k)
		}
	}
	entry.mu.Unlock()
	sort.Strings(out)
	return out, nil
}

func (h *Host) StorageGetAll(pluginID, prefix string) (map[string]string, error) {
	entry, err := h.storageEntry(pluginID)
	if err != nil {
		return nil, err
	}
	entry.mu.Lock()
	entry.ensureLoadedLocked()
	out := make(map[string]string, len(entry.data))
	for k, v := range entry.data {
		if prefix == "" || strings.HasPrefix(k, prefix) {
			out[k] = v
		}
	}
	entry.mu.Unlock()
	return out, nil
}

func (h *Host) StorageClear(pluginID, prefix string, origin any) error {
	entry, err := h.storageEntry(pluginID)
	if err != nil {
		return err
	}
	entry.mu.Lock()
	entry.ensureLoadedLocked()
	backup := make(map[string]string, len(entry.data))
	for k, v := range entry.data {
		backup[k] = v
	}
	changed := make([]string, 0)
	for k := range entry.data {
		if prefix == "" || strings.HasPrefix(k, prefix) {
			delete(entry.data, k)
			changed = append(changed, k)
		}
	}
	if len(changed) == 0 {
		entry.mu.Unlock()
		return nil
	}
	if err := entry.persistLocked(); err != nil {
		entry.data = backup
		entry.mu.Unlock()
		return err
	}
	entry.mu.Unlock()
	h.notifyStorageChanged(pluginID, changed, origin)
	return nil
}

func (h *Host) DeletePluginStorage(pluginID string) {
	canonical, legacy, err := h.pluginStoragePaths(pluginID)
	if err != nil {
		return
	}
	if h.storage != nil {
		h.storage.mu.Lock()
		delete(h.storage.entries, pluginID)
		h.storage.mu.Unlock()
	}
	_ = os.Remove(canonical)
	_ = os.Remove(canonical + ".tmp")
	_ = os.Remove(legacy)
	_ = os.Remove(legacy + ".tmp")
}

func (h *Host) handleStorageHostCall(pluginID, method string, args map[string]any, origin any) (any, error) {
	switch method {
	case "storage.get":
		key, _ := args["key"].(string)
		val, ok, err := h.StorageGet(pluginID, key)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, nil
		}
		return val, nil

	case "storage.set":
		key, _ := args["key"].(string)
		val, ok := args["value"].(string)
		if !ok {
			return nil, errors.New("storage.set requires a string value")
		}
		if err := h.StorageSet(pluginID, key, val, origin); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil

	case "storage.remove":
		key, _ := args["key"].(string)
		if err := h.StorageRemove(pluginID, key, origin); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil

	case "storage.keys":
		prefix, _ := args["prefix"].(string)
		return h.StorageKeys(pluginID, prefix)

	case "storage.getAll":
		prefix, _ := args["prefix"].(string)
		return h.StorageGetAll(pluginID, prefix)

	case "storage.setMany":
		raw, ok := args["entries"].(map[string]any)
		if !ok {
			return nil, errors.New("storage.setMany requires an entries object")
		}
		entries := make(map[string]string, len(raw))
		for k, v := range raw {
			s, ok := v.(string)
			if !ok {
				return nil, fmt.Errorf("storage.setMany value for %q must be a string", k)
			}
			entries[k] = s
		}
		if err := h.StorageSetMany(pluginID, entries, origin); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil

	case "storage.clear":
		prefix, _ := args["prefix"].(string)
		if err := h.StorageClear(pluginID, prefix, origin); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	}
	return nil, fmt.Errorf("unknown storage method %q", method)
}

func (h *Host) buildStorageBindingSync(rt *moejs.Runtime, pl *Plugin) map[string]any {
	if pl == nil {
		return nil
	}
	pid := pl.Manifest.ID
	return map[string]any{
		"get": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			val, ok, err := h.StorageGet(pid, moejs.Arg(args, 0).String())
			if err != nil {
				return moejs.Undefined(), err
			}
			if !ok {
				return moejs.Null(), nil
			}
			return moejs.String(val), nil
		}),
		"set": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			if err := h.StorageSet(pid, moejs.Arg(args, 0).String(), moejs.Arg(args, 1).String(), nil); err != nil {
				return moejs.Undefined(), err
			}
			return moejs.Undefined(), nil
		}),
		"remove": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			if err := h.StorageRemove(pid, moejs.Arg(args, 0).String(), nil); err != nil {
				return moejs.Undefined(), err
			}
			return moejs.Undefined(), nil
		}),
		"keys": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			prefix := ""
			if len(args) > 0 && !args[0].IsUndefined() && !args[0].IsNull() {
				prefix = args[0].String()
			}
			keys, err := h.StorageKeys(pid, prefix)
			if err != nil {
				return moejs.Undefined(), err
			}
			return rt.FromGo(keys)
		}),
		"getAll": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			prefix := ""
			if len(args) > 0 && !args[0].IsUndefined() && !args[0].IsNull() {
				prefix = args[0].String()
			}
			all, err := h.StorageGetAll(pid, prefix)
			if err != nil {
				return moejs.Undefined(), err
			}
			return rt.FromGo(all)
		}),
		"setMany": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			raw, err := rt.ToGo(moejs.Arg(args, 0))
			if err != nil {
				return moejs.Undefined(), err
			}
			m, ok := raw.(map[string]any)
			if !ok {
				return moejs.Undefined(), errors.New("storage.setMany requires an object")
			}
			entries := make(map[string]string, len(m))
			for k, v := range m {
				s, ok := v.(string)
				if !ok {
					return moejs.Undefined(), fmt.Errorf("storage.setMany value for %q must be a string", k)
				}
				entries[k] = s
			}
			if err := h.StorageSetMany(pid, entries, nil); err != nil {
				return moejs.Undefined(), err
			}
			return moejs.Undefined(), nil
		}),
		"clear": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			prefix := ""
			if len(args) > 0 && !args[0].IsUndefined() && !args[0].IsNull() {
				prefix = args[0].String()
			}
			if err := h.StorageClear(pid, prefix, nil); err != nil {
				return moejs.Undefined(), err
			}
			return moejs.Undefined(), nil
		}),
	}
}

func (h *Host) buildStorageBindingAsync(rt *moejs.Runtime, loop *eventloop.Loop, pl *Plugin, origin any) map[string]any {
	if pl == nil || loop == nil {
		return nil
	}
	pid := pl.Manifest.ID
	settleErr := func(settle func(func(*moejs.Runtime) (moejs.Value, error)), err error) {
		settle(func(*moejs.Runtime) (moejs.Value, error) {
			if err != nil {
				return moejs.Undefined(), err
			}
			return moejs.Undefined(), nil
		})
	}
	return map[string]any{
		"get": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			p, settle := loop.NewPromise()
			key := moejs.Arg(args, 0).String()
			val, ok, err := h.StorageGet(pid, key)
			settle(func(*moejs.Runtime) (moejs.Value, error) {
				if err != nil {
					return moejs.Undefined(), err
				}
				if !ok {
					return moejs.Null(), nil
				}
				return moejs.String(val), nil
			})
			return p, nil
		}),
		"set": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			p, settle := loop.NewPromise()
			key := moejs.Arg(args, 0).String()
			val := moejs.Arg(args, 1).String()
			go func() {
				settleErr(settle, h.StorageSet(pid, key, val, origin))
			}()
			return p, nil
		}),
		"remove": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			p, settle := loop.NewPromise()
			key := moejs.Arg(args, 0).String()
			go func() {
				settleErr(settle, h.StorageRemove(pid, key, origin))
			}()
			return p, nil
		}),
		"keys": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			p, settle := loop.NewPromise()
			prefix := ""
			if len(args) > 0 && !args[0].IsUndefined() && !args[0].IsNull() {
				prefix = args[0].String()
			}
			keys, err := h.StorageKeys(pid, prefix)
			settle(func(rt *moejs.Runtime) (moejs.Value, error) {
				if err != nil {
					return moejs.Undefined(), err
				}
				return rt.FromGo(keys)
			})
			return p, nil
		}),
		"getAll": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			p, settle := loop.NewPromise()
			prefix := ""
			if len(args) > 0 && !args[0].IsUndefined() && !args[0].IsNull() {
				prefix = args[0].String()
			}
			all, err := h.StorageGetAll(pid, prefix)
			settle(func(rt *moejs.Runtime) (moejs.Value, error) {
				if err != nil {
					return moejs.Undefined(), err
				}
				return rt.FromGo(all)
			})
			return p, nil
		}),
		"setMany": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			p, settle := loop.NewPromise()
			raw, err := rt.ToGo(moejs.Arg(args, 0))
			if err != nil {
				settleErr(settle, err)
				return p, nil
			}
			m, ok := raw.(map[string]any)
			if !ok {
				settleErr(settle, errors.New("storage.setMany requires an object"))
				return p, nil
			}
			entries := make(map[string]string, len(m))
			for k, v := range m {
				s, ok := v.(string)
				if !ok {
					settleErr(settle, fmt.Errorf("storage.setMany value for %q must be a string", k))
					return p, nil
				}
				entries[k] = s
			}
			go func() {
				settleErr(settle, h.StorageSetMany(pid, entries, origin))
			}()
			return p, nil
		}),
		"clear": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			p, settle := loop.NewPromise()
			prefix := ""
			if len(args) > 0 && !args[0].IsUndefined() && !args[0].IsNull() {
				prefix = args[0].String()
			}
			go func() {
				settleErr(settle, h.StorageClear(pid, prefix, origin))
			}()
			return p, nil
		}),
		"getJSON": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			p, settle := loop.NewPromise()
			key := moejs.Arg(args, 0).String()
			val, ok, err := h.StorageGet(pid, key)
			settle(func(rt *moejs.Runtime) (moejs.Value, error) {
				if err != nil {
					return moejs.Undefined(), err
				}
				if !ok {
					return moejs.Null(), nil
				}
				var parsed any
				if err := json.Unmarshal([]byte(val), &parsed); err != nil {
					return moejs.Undefined(), err
				}
				return rt.FromGo(parsed)
			})
			return p, nil
		}),
		"setJSON": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			p, settle := loop.NewPromise()
			key := moejs.Arg(args, 0).String()
			raw, err := rt.ToGo(moejs.Arg(args, 1))
			if err != nil {
				settleErr(settle, err)
				return p, nil
			}
			encoded, err := json.Marshal(raw)
			if err != nil {
				settleErr(settle, err)
				return p, nil
			}
			go func() {
				settleErr(settle, h.StorageSet(pid, key, string(encoded), origin))
			}()
			return p, nil
		}),
	}
}
