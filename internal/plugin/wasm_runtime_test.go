package plugin

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"bowerbird/core"
)

const testGoWasmPluginSource = `package main

import (
	"encoding/json"
	"unsafe"
)

//go:wasmimport bowerbird host_call
func hostCall(methodPtr, methodLen, argPtr, argLen uint32) uint64

//go:wasmimport bowerbird gpu_submit_capsules
func gpuSubmitCapsules(ptr, byteLen uint32) int32

var pinned [][]byte

//go:wasmexport bb_alloc
func bbAlloc(size uint32) uint32 {
	if size == 0 {
		return 0
	}
	buf := make([]byte, size)
	pinned = append(pinned, buf)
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
	pinned = append(pinned, b)
	ptr := uint32(uintptr(unsafe.Pointer(&b[0])))
	return (uint64(ptr) << 32) | uint64(len(b))
}

func callHost(method string, args map[string]any) map[string]any {
	mb := []byte(method)
	ab, _ := json.Marshal(args)
	var mp, ap uint32
	if len(mb) > 0 {
		mp = uint32(uintptr(unsafe.Pointer(&mb[0])))
	}
	if len(ab) > 0 {
		ap = uint32(uintptr(unsafe.Pointer(&ab[0])))
	}
	packed := hostCall(mp, uint32(len(mb)), ap, uint32(len(ab)))
	rp := uint32(packed >> 32)
	rl := uint32(packed & 0xFFFFFFFF)
	raw := bytesFromPtr(rp, rl)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out
}

//go:wasmexport bb_call
func bbCall(hookPtr, hookLen, reqPtr, reqLen uint32) uint64 {
	hook := string(bytesFromPtr(hookPtr, hookLen))
	var req map[string]any
	_ = json.Unmarshal(bytesFromPtr(reqPtr, reqLen), &req)

	switch hook {
	case "mcpTool":
		callHost("sqlite.exec", map[string]any{
			"db":    "wasm_test.db",
			"scope": "global",
			"sql":   "CREATE TABLE IF NOT EXISTS kv (k TEXT PRIMARY KEY, v TEXT)",
		})
		args, _ := req["arguments"].(map[string]any)
		val, _ := args["value"].(string)
		callHost("sqlite.exec", map[string]any{
			"db":     "wasm_test.db",
			"scope":  "global",
			"sql":    "INSERT OR REPLACE INTO kv (k, v) VALUES (?, ?)",
			"params": []any{"hello", val},
		})
		q := callHost("sqlite.query", map[string]any{
			"db":    "wasm_test.db",
			"scope": "global",
			"sql":   "SELECT k, v FROM kv WHERE k = 'hello'",
		})
		rowsJSON, _ := json.Marshal(q["result"])
		raw, _ := json.Marshal(map[string]any{
			"ok": true,
			"result": map[string]any{
				"content": []map[string]any{
					{"type": "text", "text": string(rowsJSON)},
				},
			},
		})
		return packBytes(raw)

	case "service":
		method, _ := req["method"].(string)
		raw, _ := json.Marshal(map[string]any{
			"ok": true,
			"result": map[string]any{
				"echoMethod": method,
				"runtime":    "go-wasm",
			},
		})
		return packBytes(raw)
	}

	raw, _ := json.Marshal(map[string]any{"ok": true, "result": nil})
	return packBytes(raw)
}

//go:wasmexport bb_mount
func bbMount(ctxPtr, ctxLen uint32) int32 {
	_ = bytesFromPtr(ctxPtr, ctxLen)
	callHost("ui.render", map[string]any{
		"type": "text",
		"text": "Hello from Go Wasm UI",
	})
	return 0
}

//go:wasmexport bb_on_event
func bbOnEvent(evPtr, evLen uint32) {
	var ev map[string]any
	_ = json.Unmarshal(bytesFromPtr(evPtr, evLen), &ev)
	if ev["type"] == "pointerMove" {
		buf := []byte{1, 2, 3, 4, 5, 6, 7, 8}
		ptr := uint32(uintptr(unsafe.Pointer(&buf[0])))
		gpuSubmitCapsules(ptr, uint32(len(buf)))
	}
}

func main() {}
`

func TestWasmPlugin_GoCompiledMCPServiceSQLiteAndNativeSession(t *testing.T) {
	srcDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(srcDir, "go.mod"), []byte("module wasmtestplugin\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "main.go"), []byte(testGoWasmPluginSource), 0o644); err != nil {
		t.Fatal(err)
	}

	pluginDir := filepath.Join(t.TempDir(), "go-wasm-demo")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	wasmOut := filepath.Join(pluginDir, "plugin.wasm")
	cmd := exec.Command("go", "build", "-buildmode=c-shared", "-o", wasmOut, ".")
	cmd.Dir = srcDir
	cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile go wasm plugin failed: %v\n%s", err, string(out))
	}

	manifest := `{
  "id": "test.go-wasm-demo",
  "name": "Go Wasm Demo",
  "version": "1.0.0",
  "kind": "action",
  "runtime": "wasm",
  "main": "plugin.wasm",
  "hooks": ["mcpTool", "service"],
  "capabilities": ["wasm-demo"],
  "permissions": {
    "sqlite": true,
    "mcp": true
  },
  "mcp": {
    "tools": [
      {
        "name": "wasm_kv_put",
        "description": "Store and read a value in isolated SQLite from Go Wasm"
      }
    ]
  }
}`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	hostDir := t.TempDir()
	h := NewHost(hostDir)
	h.SetLocalDirs(filepath.Dir(pluginDir))
	h.Scan()

	pl, ok := h.Get("test.go-wasm-demo")
	if !ok || pl == nil {
		t.Fatalf("expected wasm plugin to be loaded")
	}

	res, err := h.CallMCPTool(context.Background(), "test.go-wasm-demo", "wasm_kv_put", map[string]any{"value": "bowerbird-wasm"})
	if err != nil {
		t.Fatalf("CallMCPTool failed: %v", err)
	}
	if res == nil || len(res.Content) == 0 || res.Content[0].Text != `[{"k":"hello","v":"bowerbird-wasm"}]` {
		t.Fatalf("unexpected MCP sqlite result from wasm plugin: %+v", res)
	}

	svcRes, err := h.CallPluginService(context.Background(), "wasm-demo", "ping", nil)
	if err != nil {
		t.Fatalf("CallPluginService failed: %v", err)
	}
	svcMap, _ := svcRes.(map[string]any)
	if svcMap["echoMethod"] != "ping" || svcMap["runtime"] != "go-wasm" {
		t.Fatalf("unexpected service response: %+v", svcRes)
	}

	var mu sync.Mutex
	var renderedText string
	var capsuleBytes []byte
	gotCapsules := make(chan struct{}, 1)

	sess, err := h.StartWasmNativeSession(WasmNativeSessionOptions{
		Plugin: pl,
		Entry:  "plugin.wasm",
		ExtraHostCall: func(method string, args map[string]any) (any, error) {
			if method == "ui.render" {
				mu.Lock()
				renderedText, _ = args["text"].(string)
				mu.Unlock()
			}
			return map[string]any{"ok": true}, nil
		},
		OnCapsules: func(raw []byte) error {
			mu.Lock()
			capsuleBytes = append([]byte(nil), raw...)
			mu.Unlock()
			select {
			case gotCapsules <- struct{}{}:
			default:
			}
			return nil
		},
	})
	if err != nil {
		t.Fatalf("StartWasmNativeSession failed: %v", err)
	}
	sess.DispatchEvent(map[string]any{"type": "pointerMove", "x": 120, "y": 80, "pressure": 0.8})
	<-gotCapsules
	sess.Close()

	mu.Lock()
	defer mu.Unlock()
	if renderedText != "Hello from Go Wasm UI" {
		t.Fatalf("expected ui.render text from wasm mount, got %q", renderedText)
	}
	if len(capsuleBytes) != 8 || capsuleBytes[0] != 1 || capsuleBytes[7] != 8 {
		t.Fatalf("unexpected zero-copy capsule bytes: %v", capsuleBytes)
	}
}

type panicListLibraryBridge struct {
	panicNow bool
	items    []core.Item
}

func (b *panicListLibraryBridge) ActiveLibraryPath() string { return "/tmp/test" }
func (b *panicListLibraryBridge) ListItems(limit, offset int, _ string) ([]core.Item, int, error) {
	if b.panicNow {
		panic("boom from bridge")
	}
	if offset >= len(b.items) {
		return nil, len(b.items), nil
	}
	end := offset + limit
	if end > len(b.items) {
		end = len(b.items)
	}
	return b.items[offset:end], len(b.items), nil
}
func (b *panicListLibraryBridge) GetItem(id string) (*core.Item, error) {
	for i := range b.items {
		if b.items[i].ID == id {
			cp := b.items[i]
			return &cp, nil
		}
	}
	return nil, nil
}
func (b *panicListLibraryBridge) ImportItem(_ LibraryImportRequest) (*core.Item, error) {
	return nil, nil
}
func (b *panicListLibraryBridge) CreateItemVersion(_ string, _ LibraryImportRequest) (*core.Item, error) {
	return nil, nil
}

func TestWasmLibraryListItemsAsyncAndPanicIsolation(t *testing.T) {
	h := NewHost(t.TempDir())
	pl := &Plugin{
		Manifest: core.PluginManifest{
			ID:          "test.async-lib",
			Permissions: core.PluginPermissions{Assets: []string{"read"}},
		},
	}
	bridge := &panicListLibraryBridge{
		items: []core.Item{
			{ID: "1", Name: "One", Extension: "png", MimeType: "image/png"},
			{ID: "2", Name: "Two", Extension: "md", MimeType: "text/markdown"},
			{ID: "3", Name: "Three", Extension: "jpg", MimeType: "image/jpeg"},
		},
	}
	h.SetLibraryBridge(bridge)

	events := make(chan map[string]any, 4)
	state := &wasmHostCallState{
		host:   h,
		plugin: pl,
		hook:   "native",
		dispatchEvent: func(ev map[string]any) {
			events <- ev
		},
	}

	res, err := dispatchWasmHostCall(context.Background(), state, "library.listItemsAsync", map[string]any{
		"requestId": "req-1",
		"limit":     float64(3),
		"offset":    float64(0),
		"mediaKind": "image",
		"fields":    []any{"id", "name"},
	})
	if err != nil {
		t.Fatalf("listItemsAsync failed: %v", err)
	}
	resMap, ok := res.(map[string]any)
	if !ok || resMap["async"] != true || resMap["requestId"] != "req-1" {
		t.Fatalf("unexpected async ack: %#v", res)
	}
	select {
	case ev := <-events:
		if ev["type"] != "libraryItemsLoaded" || ev["requestId"] != "req-1" {
			t.Fatalf("unexpected event header: %#v", ev)
		}
		if ev["rawCount"] != 3 || ev["total"] != 3 {
			t.Fatalf("unexpected counts: %#v", ev)
		}
		got, _ := ev["items"].([]map[string]any)
		if len(got) != 2 || got[0]["id"] != "1" || got[1]["id"] != "3" {
			t.Fatalf("unexpected filtered items: %#v", ev["items"])
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for libraryItemsLoaded event")
	}

	bridge.panicNow = true
	_, err = dispatchWasmHostCall(context.Background(), state, "library.listItemsAsync", map[string]any{
		"requestId": "req-panic",
		"limit":     float64(2),
		"offset":    float64(0),
	})
	if err != nil {
		t.Fatalf("listItemsAsync panic test failed synchronously: %v", err)
	}
	select {
	case ev := <-events:
		errMsg, _ := ev["error"].(string)
		if ev["requestId"] != "req-panic" || !strings.Contains(errMsg, "boom from bridge") {
			t.Fatalf("expected isolated panic error event, got %#v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for panic error event")
	}
}

func TestBinaryExchange_CachedOpenFile_FSReadRange_And_GetItems(t *testing.T) {
	baseDir := t.TempDir()
	plDir := filepath.Join(baseDir, "test.bin-js")
	if err := os.MkdirAll(plDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	samplePath := filepath.Join(plDir, "sample.bin")
	payload := []byte("0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	if err := os.WriteFile(samplePath, payload, 0o644); err != nil {
		t.Fatalf("write sample: %v", err)
	}
	manifest := `{"id":"test.bin-js","name":"BinJS","version":"1.0.0","kind":"action","main":"index.js","hooks":["runAction"],"permissions":{"fs":["read"],"assets":["read"]}}`
	if err := os.WriteFile(filepath.Join(plDir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	script := `export function runAction(req) {
		const slice = new Uint8Array(host.fs.readRange(req.path, 10, 6));
		let text = "";
		for (let i = 0; i < slice.length; i++) text += String.fromCharCode(slice[i]);
		const items = host.library.getItems(["1", "3", "missing"]);
		return { slice: text, count: Object.keys(items).length, firstName: items["1"]?.name || "", thirdName: items["3"]?.name || "" };
	}`
	if err := os.WriteFile(filepath.Join(plDir, "index.js"), []byte(script), 0o644); err != nil {
		t.Fatalf("write index.js: %v", err)
	}

	h := NewHost(baseDir)
	bridge := &panicListLibraryBridge{
		items: []core.Item{
			{ID: "1", Name: "One", Extension: "png", MimeType: "image/png"},
			{ID: "3", Name: "Three", Extension: "jpg", MimeType: "image/jpeg"},
		},
	}
	h.SetLibraryBridge(bridge)

	var out map[string]any
	if err := h.CallAction("test.bin-js", "probe", map[string]any{"path": samplePath}, &out); err != nil {
		t.Fatalf("CallAction: %v", err)
	}
	if out["slice"] != "ABCDEF" {
		t.Fatalf("fs.readRange slice = %#v, want ABCDEF", out["slice"])
	}
	if out["count"] != float64(2) || out["firstName"] != "One" || out["thirdName"] != "Three" {
		t.Fatalf("library.getItems result = %#v", out)
	}

	pl, _ := h.Get("test.bin-js")
	st := &wasmHostCallState{host: h, plugin: pl, hook: "thumbnail"}
	defer st.closeAssetFile()
	f1, sz1, err := st.ensureOpenFile(samplePath)
	if err != nil || sz1 != int64(len(payload)) {
		t.Fatalf("ensureOpenFile #1: %v sz=%d", err, sz1)
	}
	f2, sz2, err := st.ensureOpenFile(samplePath)
	if err != nil || f1 != f2 || sz2 != sz1 {
		t.Fatalf("expected cached open file reuse: f1=%v f2=%v err=%v", f1, f2, err)
	}
	gotBatch, err := dispatchWasmHostCall(context.Background(), st, "library.getItems", map[string]any{
		"ids":    []any{"1", "3"},
		"fields": []any{"id", "name"},
	})
	if err != nil {
		t.Fatalf("wasm library.getItems: %v", err)
	}
	batchMap, _ := gotBatch.(map[string]any)
	if len(batchMap) != 2 {
		t.Fatalf("expected 2 batched items, got %#v", gotBatch)
	}
}
