package nsapp

import (
	"bytes"
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"bowerbird/core"
	"bowerbird/internal/plugin"
	"bowerbird/pkg/preview"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestDeclarativeUIPersistActionsExactAndGroup(t *testing.T) {
	ph := plugin.NewHost(t.TempDir())
	pl := &plugin.Plugin{
		Manifest: core.PluginManifest{
			ID:      "example.ui-persist",
			Name:    "UI Persist",
			Version: "1.0.0",
			UI: core.PluginUI{
				PersistActions: []string{"mode", "shadows", "note", "floor:", "color:"},
			},
		},
	}

	cx := nsgocore.NewRoot(nsgocore.RootOptions{})
	defer cx.Dispose()

	var events []map[string]any
	ui1 := newPluginUIHost(cx, nil, func(actionID string, value any) {
		events = append(events, map[string]any{"actionId": actionID, "value": value})
	})
	ui1.setPersist(ph, pl)

	ui1.emitAction("mode", "holo")
	ui1.emitAction("shadows", false)
	ui1.emitAction("note", "warm")
	ui1.emitAction("floor:oak", nil)
	ui1.emitAction("color:#A855F7", "#A855F7")
	ui1.emitAction("ephemeralButton", nil)

	if _, ok, _ := ph.StorageGet(pl.Manifest.ID, "ui:ephemeralButton"); ok {
		t.Fatal("non-persisted action must not be saved")
	}

	events = nil
	ui2 := newPluginUIHost(cx, nil, func(actionID string, value any) {
		events = append(events, map[string]any{"actionId": actionID, "value": value})
	})
	ui2.setPersist(ph, pl)

	tree, ok := parsePluginUINode(map[string]any{
		"type": "panel",
		"children": []any{
			map[string]any{
				"type":     "select",
				"actionId": "mode",
				"value":    "default",
				"options": []any{
					map[string]any{"value": "default", "label": "Default"},
					map[string]any{"value": "holo", "label": "Holo"},
				},
			},
			map[string]any{"type": "toggle", "actionId": "shadows", "checked": true},
			map[string]any{"type": "input", "actionId": "note", "value": ""},
			map[string]any{"type": "button", "actionId": "floor:mirror", "variant": "primary"},
			map[string]any{"type": "button", "actionId": "floor:oak", "variant": "ghost"},
			map[string]any{"type": "swatch", "actionId": "color:#38BDF8", "color": "#38BDF8", "active": true},
			map[string]any{"type": "swatch", "actionId": "color:#A855F7", "color": "#A855F7", "active": false},
		},
	})
	if !ok {
		t.Fatal("failed to parse UI tree")
	}
	ui2.setRoot(&tree)

	want := map[string]any{
		"mode":          "holo",
		"shadows":       false,
		"note":          "warm",
		"floor:oak":     nil,
		"color:#A855F7": "#A855F7",
	}
	if len(events) != len(want) {
		t.Fatalf("restored %d events (%v), want %d", len(events), events, len(want))
	}
	for _, ev := range events {
		id := ev["actionId"].(string)
		expected, exists := want[id]
		if !exists || ev["value"] != expected {
			t.Fatalf("unexpected restored event %v", ev)
		}
	}

	events = nil
	ui2.setRoot(&tree)
	if len(events) != 0 {
		t.Fatalf("expected no duplicate restore events after plugin reset/rerender, got %v", events)
	}

	if err := ph.StorageSet(pl.Manifest.ID, "ui:mode", `{"actionId":"mode","value":"removed-option"}`, nil); err != nil {
		t.Fatalf("StorageSet: %v", err)
	}
	events = nil
	ui3 := newPluginUIHost(cx, nil, func(actionID string, value any) {
		events = append(events, map[string]any{"actionId": actionID, "value": value})
	})
	ui3.setPersist(ph, pl)
	ui3.setRoot(&tree)
	for _, ev := range events {
		if ev["actionId"] == "mode" {
			t.Fatalf("invalid option must not be replayed: %v", ev)
		}
	}
}

func TestWebViewStorageEndpoint(t *testing.T) {
	tmp := t.TempDir()
	ph := plugin.NewHost(filepath.Join(tmp, "plugins"))
	host := &Host{pluginHost: ph}
	pl := &plugin.Plugin{Manifest: core.PluginManifest{ID: "example.web", Name: "Web", Version: "1.0.0"}}
	h := pluginPreviewAPI(host, pl, core.Item{})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/_api/storage", bytes.NewBufferString(`{"key":"k1","value":"v1"}`))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/_api/storage?key=k1", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d", rec.Code)
	}
	var got struct {
		Value *string `json:"value"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Value == nil || *got.Value != "v1" {
		t.Fatalf("GET body = %s err=%v", rec.Body.String(), err)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/_api/storage?key=k1", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/_api/storage?key=k1", nil)
	h.ServeHTTP(rec, req)
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Value != nil {
		t.Fatalf("GET after DELETE = %s err=%v", rec.Body.String(), err)
	}
}

func TestTargetPluginsPersistAcrossSessions(t *testing.T) {
	tmp := t.TempDir()
	artPath := filepath.Join(tmp, "art.png")
	f, err := os.Create(artPath)
	if err != nil {
		t.Fatalf("create art: %v", err)
	}
	if err := png.Encode(f, makeDiscTestArtwork(128, 128)); err != nil {
		_ = f.Close()
		t.Fatalf("encode art: %v", err)
	}
	_ = f.Close()

	ph := plugin.NewHost(filepath.Join(tmp, "plugins"))
	ph.SetLocalDirs(filepath.Join("..", "..", "plugins"))

	items := []core.Item{{
		ID:        "img-1",
		Name:      "Art",
		Filename:  "art.png",
		Extension: "png",
		MimeType:  "image/png",
		Width:     128,
		Height:    128,
		FilePath:  artPath,
	}}
	ph.SetLibraryBridge(&stubAlbumLibraryBridge{items: items})

	t.Run("disc-preview-manifest-persist", func(t *testing.T) {
		pl, ok := ph.Get("official.disc-preview")
		if !ok {
			t.Skip("official.disc-preview not found")
		}
		ph.SetEnabled(pl.Manifest.ID, true)
		cx := nsgocore.NewRoot(nsgocore.RootOptions{})
		defer cx.Dispose()

		runSession := func(mutate bool) string {
			ctrl := preview.NewController(cx, preview.Options{})
			bridge := newPluginGPUBridge(cx, ctrl, func(fn func()) { fn() }, items[0])
			bridge.uiHost.setPersist(ph, pl)
			var sessMu sync.RWMutex
			var wsess *plugin.WasmNativeSession
			bridge.uiHost.onAct = func(actionID string, value any) {
				sessMu.RLock()
				s := wsess
				sessMu.RUnlock()
				if s != nil {
					s.DispatchEvent(map[string]any{"type": "action", "actionId": actionID, "value": value})
				}
			}
			s, err := ph.StartWasmNativeSession(plugin.WasmNativeSessionOptions{
				Plugin: pl,
				Entry:  pl.Manifest.Preview.NativeEntry,
				Item:   items[0],
				OnGPUCreateBuffer: func(uint32, uint64, []byte) uint32 { return 1 },
				OnGPUWriteBuffer:  func(uint32, uint64, []byte) error { return nil },
				ExtraHostCall: makePreviewWasmHostCall(bridge, items[0], artPath, nsgocore.NewSignal(cx, ""), func() map[string]any {
					return map[string]any{"dark": true}
				}),
			})
			if err != nil {
				t.Fatalf("StartWasmNativeSession: %v", err)
			}
			sessMu.Lock()
			wsess = s
			sessMu.Unlock()
			defer s.Close()

			deadline := time.Now().Add(8 * time.Second)
			for time.Now().Before(deadline) {
				if root := bridge.uiHost.rootSig.GetUntracked(); root != nil {
					if mutate {
						bridge.uiHost.emitAction("disc.surface", "holographic")
						bridge.uiHost.emitAction("disc.hoverLift", false)
					}
					break
				}
				time.Sleep(20 * time.Millisecond)
			}
			time.Sleep(200 * time.Millisecond)
			root := bridge.uiHost.rootSig.GetUntracked()
			if root == nil {
				t.Fatal("disc-preview did not render UI")
			}
			var nodes []pluginUINode
			collectPluginUINodes(*root, &nodes)
			for _, n := range nodes {
				if n.ActionID == "disc.surface" {
					return n.TextValue
				}
			}
			return ""
		}

		if got := runSession(true); got != "holographic" {
			t.Fatalf("first session disc.surface = %q, want holographic", got)
		}
		if got := runSession(false); got != "holographic" {
			t.Fatalf("second session disc.surface = %q, want holographic", got)
		}
	})

	t.Run("impression-strokes-manifest-persist", func(t *testing.T) {
		pl, ok := ph.Get("official.impression-strokes")
		if !ok {
			t.Skip("official.impression-strokes not found")
		}
		ph.SetEnabled(pl.Manifest.ID, true)
		cx := nsgocore.NewRoot(nsgocore.RootOptions{})
		defer cx.Dispose()

		runSession := func(mutate bool) (string, bool) {
			ctrl := preview.NewController(cx, preview.Options{})
			bridge := newPluginGPUBridge(cx, ctrl, func(fn func()) { fn() }, items[0])
			bridge.uiHost.setPersist(ph, pl)
			var sessMu sync.RWMutex
			var wsess *plugin.WasmNativeSession
			bridge.uiHost.onAct = func(actionID string, value any) {
				sessMu.RLock()
				s := wsess
				sessMu.RUnlock()
				if s != nil {
					s.DispatchEvent(map[string]any{"type": "action", "actionId": actionID, "value": value})
				}
			}
			s, err := ph.StartWasmNativeSession(plugin.WasmNativeSessionOptions{
				Plugin: pl,
				Entry:  pl.Manifest.Preview.NativeEntry,
				Item:   items[0],
				OnGPUCreateBuffer: func(uint32, uint64, []byte) uint32 { return 1 },
				OnGPUWriteBuffer:  func(uint32, uint64, []byte) error { return nil },
				ExtraHostCall: makePreviewWasmHostCall(bridge, items[0], artPath, nsgocore.NewSignal(cx, ""), func() map[string]any {
					return map[string]any{"dark": true}
				}),
			})
			if err != nil {
				t.Fatalf("StartWasmNativeSession: %v", err)
			}
			sessMu.Lock()
			wsess = s
			sessMu.Unlock()
			defer s.Close()

			deadline := time.Now().Add(8 * time.Second)
			for time.Now().Before(deadline) {
				if root := bridge.uiHost.rootSig.GetUntracked(); root != nil {
					if mutate {
						bridge.uiHost.emitAction("imp.viewMode", "shadow")
						bridge.uiHost.emitAction("imp.shadows", false)
					}
					break
				}
				time.Sleep(20 * time.Millisecond)
			}
			time.Sleep(250 * time.Millisecond)
			root := bridge.uiHost.rootSig.GetUntracked()
			if root == nil {
				t.Fatal("impression-strokes did not render UI")
			}
			var nodes []pluginUINode
			collectPluginUINodes(*root, &nodes)
			mode := ""
			shadows := true
			for _, n := range nodes {
				if n.ActionID == "imp.viewMode" {
					mode = n.TextValue
				}
				if n.ActionID == "imp.shadows" {
					shadows = n.Checked
				}
			}
			return mode, shadows
		}

		if mode, shadows := runSession(true); mode != "shadow" || shadows {
			t.Fatalf("first session got (mode=%q shadows=%v), want (shadow, false)", mode, shadows)
		}
		if mode, shadows := runSession(false); mode != "shadow" || shadows {
			t.Fatalf("second session got (mode=%q shadows=%v), want (shadow, false)", mode, shadows)
		}
	})

	t.Run("gallery-roamer-manifest-persist", func(t *testing.T) {
		pl, ok := ph.Get("official.gallery-roamer")
		if !ok {
			t.Skip("official.gallery-roamer not found")
		}
		ph.SetEnabled(pl.Manifest.ID, true)
		cx := nsgocore.NewRoot(nsgocore.RootOptions{})
		defer cx.Dispose()

		runSession := func(mutate bool) (floorOakPrimary bool, wallsChecked bool, purpleActive bool) {
			uiHost := newPluginUIHost(cx, func(fn func()) { fn() }, nil)
			uiHost.setPersist(ph, pl)
			var sessMu sync.RWMutex
			var wsess *plugin.WasmNativeSession
			uiHost.onAct = func(actionID string, value any) {
				sessMu.RLock()
				s := wsess
				sessMu.RUnlock()
				if s != nil {
					s.DispatchEvent(map[string]any{"type": "action", "actionId": actionID, "value": value})
				}
			}
			s, err := ph.StartWasmNativeSession(plugin.WasmNativeSessionOptions{
				Plugin: pl,
				Entry:  "plugin.wasm",
				OnScene3DScene: func(*plugin.Scene3DData) error { return nil },
				OnScene3DCamera: func([3]float64, [3]float64, float64) error { return nil },
				OnScene3DTransforms: func([]byte) error { return nil },
				OnScene3DColors: func([]byte) error { return nil },
				ExtraHostCall: func(method string, args map[string]any) (any, error) {
					switch method {
					case "ui.renderSidebar":
						if node, ok := parsePluginUINode(args); ok {
							uiHost.setSidebar(&node)
						}
					case "ui.renderHeader":
						var c, a *pluginUINode
						if parsed, ok := parsePluginUINode(args["content"]); ok {
							c = &parsed
						}
						if parsed, ok := parsePluginUINode(args["actions"]); ok {
							a = &parsed
						}
						uiHost.setHeader(c, a)
					case "ui.viewportSize":
						return map[string]any{"width": 1000.0, "height": 700.0}, nil
					}
					return map[string]any{"ok": true}, nil
				},
			})
			if err != nil {
				t.Fatalf("StartWasmNativeSession gallery-roamer: %v", err)
			}
			sessMu.Lock()
			wsess = s
			sessMu.Unlock()
			defer s.Close()

			deadline := time.Now().Add(8 * time.Second)
			for time.Now().Before(deadline) {
				if sb := uiHost.sidebarSig.GetUntracked(); sb != nil {
					if mutate {
						uiHost.emitAction("floor:oak", nil)
						uiHost.emitAction("toggleWalls", true)
						uiHost.emitAction("color:#A855F7", "#A855F7")
					}
					break
				}
				time.Sleep(20 * time.Millisecond)
			}
			time.Sleep(250 * time.Millisecond)
			sb := uiHost.sidebarSig.GetUntracked()
			if sb == nil {
				t.Fatal("gallery-roamer did not render sidebar")
			}
			var nodes []pluginUINode
			collectPluginUINodes(*sb, &nodes)
			for _, n := range nodes {
				if n.ActionID == "floor:oak" {
					floorOakPrimary = n.Variant == "primary"
				}
				if n.ActionID == "toggleWalls" {
					wallsChecked = n.Checked
				}
				if n.ActionID == "color:#A855F7" {
					purpleActive = n.Active
				}
			}
			return floorOakPrimary, wallsChecked, purpleActive
		}

		if f, w, c := runSession(true); !f || !w || !c {
			t.Fatalf("first session got (floorOak=%v walls=%v purple=%v), want all true", f, w, c)
		}
		if f, w, c := runSession(false); !f || !w || !c {
			t.Fatalf("second session got (floorOak=%v walls=%v purple=%v), want all true", f, w, c)
		}
	})

	t.Run("album-gallery-wasm-storage", func(t *testing.T) {
		pl, ok := ph.Get("official.album-gallery")
		if !ok {
			t.Skip("official.album-gallery not found")
		}
		ph.SetEnabled(pl.Manifest.ID, true)
		var mu sync.Mutex
		var lastSidebar map[string]any
		start := func() *plugin.WasmNativeSession {
			s, err := ph.StartWasmNativeSession(plugin.WasmNativeSessionOptions{
				Plugin: pl,
				Entry:  "plugin.wasm",
				OnScene3DScene: func(*plugin.Scene3DData) error { return nil },
				OnScene3DCamera: func([3]float64, [3]float64, float64) error { return nil },
				OnScene3DTransforms: func([]byte) error { return nil },
				OnScene3DColors: func([]byte) error { return nil },
				ExtraHostCall: func(method string, args map[string]any) (any, error) {
					if method == "ui.renderSidebar" {
						mu.Lock()
						lastSidebar = args
						mu.Unlock()
					}
					if method == "ui.viewportSize" {
						return map[string]any{"width": 1000.0, "height": 700.0}, nil
					}
					return map[string]any{"ok": true}, nil
				},
			})
			if err != nil {
				t.Fatalf("StartWasmNativeSession album-gallery: %v", err)
			}
			return s
		}
		s1 := start()
		deadline := time.Now().Add(8 * time.Second)
		for time.Now().Before(deadline) {
			mu.Lock()
			ready := lastSidebar != nil
			mu.Unlock()
			if ready {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		s1.DispatchEvent(map[string]any{"type": "action", "actionId": "album.spacing", "value": "wide"})
		s1.DispatchEvent(map[string]any{"type": "action", "actionId": "album.autoCrop", "value": false})
		time.Sleep(200 * time.Millisecond)
		s1.Close()

		raw, ok, err := ph.StorageGet(pl.Manifest.ID, "prefs")
		if err != nil || !ok || raw == "" {
			t.Fatalf("expected album-gallery prefs saved immediately, got (%q, %v, %v)", raw, ok, err)
		}
		var saved struct {
			Spacing  string `json:"spacing"`
			AutoCrop bool   `json:"autoCrop"`
		}
		if err := json.Unmarshal([]byte(raw), &saved); err != nil {
			t.Fatalf("unmarshal saved prefs: %v", err)
		}
		if saved.Spacing != "wide" || saved.AutoCrop {
			t.Fatalf("unexpected saved prefs: %+v", saved)
		}

		mu.Lock()
		lastSidebar = nil
		mu.Unlock()
		s2 := start()
		defer s2.Close()
		deadline = time.Now().Add(8 * time.Second)
		for time.Now().Before(deadline) {
			mu.Lock()
			sb := lastSidebar
			mu.Unlock()
			if sb != nil {
				node, ok := parsePluginUINode(sb)
				if !ok {
					t.Fatal("invalid sidebar node")
				}
				var nodes []pluginUINode
				collectPluginUINodes(node, &nodes)
				gotSpacing := ""
				gotCrop := true
				for _, n := range nodes {
					if n.ActionID == "album.spacing" {
						gotSpacing = n.TextValue
					}
					if n.ActionID == "album.autoCrop" {
						gotCrop = n.Checked
					}
				}
				if gotSpacing == "wide" && !gotCrop {
					return
				}
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("second album-gallery session did not restore saved spacing=wide autoCrop=false")
	})
}

func TestPluginSidebarPanelPadding(t *testing.T) {
	t.Run("with sidebarHeader splits body padding", func(t *testing.T) {
		var u *pluginUIHost
		app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
			u = newPluginUIHost(cx, nil, nil)
			return u.RenderSidebar(cx)
		}, nsgotest.Size(260, 400))
		app.Post(func() {
			node, ok := parsePluginUINode(map[string]any{
				"type":    "panel",
				"padding": float64(12),
				"gap":     float64(10),
				"children": []any{
					map[string]any{"type": "sidebarHeader", "title": "Album Gallery"},
					map[string]any{"type": "text", "text": "LAYOUT"},
				},
			})
			if !ok {
				t.Fatal("invalid sidebar node")
			}
			u.sidebarSig.Set(&node)
		})
		app.Settle()

		panel := app.Find("id:plugin-native-ui-panel")
		hdrText := app.Find("text:Album Gallery")
		body := app.Find("id:plugin-native-ui-panel-body")
		layoutText := app.Find("text:LAYOUT")
		if got := hdrText.Bounds().Origin.X - panel.Bounds().Origin.X; got != 12 {
			t.Fatalf("expected sidebarHeader title x inset 12, got %v", got)
		}
		if got := body.Bounds().Origin.X - panel.Bounds().Origin.X; got != 0 {
			t.Fatalf("expected sidebar panel body container x offset 0, got %v", got)
		}
		if got := layoutText.Bounds().Origin.X - body.Bounds().Origin.X; got != 12 {
			t.Fatalf("expected sidebar body text left padding 12, got %v", got)
		}
		if got := (body.Bounds().Origin.X + body.Bounds().Size.Width) - (layoutText.Bounds().Origin.X + layoutText.Bounds().Size.Width); got != 12 {
			t.Fatalf("expected sidebar body text right padding 12, got %v", got)
		}
	})

	t.Run("without sidebarHeader applies padding directly", func(t *testing.T) {
		var u *pluginUIHost
		app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
			u = newPluginUIHost(cx, nil, nil)
			return u.RenderSidebar(cx)
		}, nsgotest.Size(260, 400))
		app.Post(func() {
			node, ok := parsePluginUINode(map[string]any{
				"type":    "panel",
				"padding": float64(12),
				"gap":     float64(8),
				"children": []any{
					map[string]any{"type": "text", "text": "Settings"},
				},
			})
			if !ok {
				t.Fatal("invalid sidebar node")
			}
			u.sidebarSig.Set(&node)
		})
		app.Settle()

		panel := app.Find("id:plugin-native-ui-panel")
		text := app.Find("text:Settings")
		if got := text.Bounds().Origin.X - panel.Bounds().Origin.X; got != 12 {
			t.Fatalf("expected embedded panel left padding 12, got %v", got)
		}
		if got := (panel.Bounds().Origin.X + panel.Bounds().Size.Width) - (text.Bounds().Origin.X + text.Bounds().Size.Width); got != 12 {
			t.Fatalf("expected embedded panel right padding 12, got %v", got)
		}
	})
}
