package nsapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	xdraw "golang.org/x/image/draw"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"bowerbird/core"
	"bowerbird/internal/plugin"
	appui "bowerbird/pkg/ui"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/eventloop"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/ui"
)

func decodeCappedRGBA(imgPath string, maxEdge int) *image.RGBA {
	started := time.Now()
	f, err := os.Open(imgPath)
	if err != nil {
		return nil
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		return nil
	}
	decodeDur := time.Since(started)
	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	var dst *image.RGBA
	var scaleDur time.Duration
	if maxEdge > 0 && (w > maxEdge || h > maxEdge) {
		var nw, nh int
		if w >= h {
			nw = maxEdge
			nh = max(1, int(math.Round(float64(h)*float64(maxEdge)/float64(w))))
		} else {
			nh = maxEdge
			nw = max(1, int(math.Round(float64(w)*float64(maxEdge)/float64(h))))
		}
		ss := time.Now()
		dst = image.NewRGBA(image.Rect(0, 0, nw, nh))
		xdraw.BiLinear.Scale(dst, dst.Bounds(), src, bounds, xdraw.Src, nil)
		scaleDur = time.Since(ss)
	} else {
		ss := time.Now()
		dst = image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(dst, dst.Bounds(), src, bounds.Min, draw.Src)
		scaleDur = time.Since(ss)
	}
	total := time.Since(started)
	if total >= 8*time.Millisecond {
		core.RecordLog(
			"perf",
			"scene3d",
			"Slow texture decode",
			fmt.Sprintf("file=%s src=%dx%d dst=%dx%d maxEdge=%d decode=%.1fms scale=%.1fms total=%.1fms", filepath.Base(imgPath), w, h, dst.Bounds().Dx(), dst.Bounds().Dy(), maxEdge, float64(decodeDur.Microseconds())/1000.0, float64(scaleDur.Microseconds())/1000.0, float64(total.Microseconds())/1000.0),
			total.Milliseconds(),
		)
	}
	return dst
}

const NavPluginPagePrefix = "plugin-page:"

func pluginPageNav(pluginID, pageID string) string {
	return NavPluginPagePrefix + pluginID + ":" + pageID
}

func parsePluginPageNav(nav string) (pluginID, pageID string, ok bool) {
	rest, has := strings.CutPrefix(nav, NavPluginPagePrefix)
	if !has {
		return "", "", false
	}
	pluginID, pageID, found := strings.Cut(rest, ":")
	if !found || strings.TrimSpace(pluginID) == "" || strings.TrimSpace(pageID) == "" {
		return "", "", false
	}
	return pluginID, pageID, true
}

func isPluginPageNav(nav string) bool {
	_, _, ok := parsePluginPageNav(nav)
	return ok
}

func resolvePluginPageEntry(pl *plugin.Plugin, pageID string) (core.PluginUIEntry, bool) {
	if pl == nil {
		return core.PluginUIEntry{}, false
	}
	for _, entry := range pl.Manifest.UI.Pages {
		if entry.ID == pageID {
			return entry, true
		}
	}
	return core.PluginUIEntry{}, false
}

func activePluginPageEntry(host *Host, ws *Workspace) (*plugin.Plugin, core.PluginUIEntry, bool) {
	if host == nil || host.pluginHost == nil || ws == nil || ws.nav == nil {
		return nil, core.PluginUIEntry{}, false
	}
	pluginID, pageID, ok := parsePluginPageNav(ws.nav.Get())
	if !ok {
		return nil, core.PluginUIEntry{}, false
	}
	pl, exists := host.pluginHost.Get(pluginID)
	if !exists || !pl.Enabled {
		return nil, core.PluginUIEntry{}, false
	}
	entry, found := resolvePluginPageEntry(pl, pageID)
	if !found {
		return nil, core.PluginUIEntry{}, false
	}
	return pl, entry, true
}

func isActivePluginPageFloating(host *Host, ws *Workspace) bool {
	_, entry, ok := activePluginPageEntry(host, ws)
	return ok && entry.Floating
}

func hasActivePluginLeftSidebar(host *Host, ws *Workspace) bool {
	_, entry, ok := activePluginPageEntry(host, ws)
	if !ok {
		return false
	}
	sb := strings.ToLower(strings.TrimSpace(entry.Sidebar))
	return sb == "left" || sb == "both"
}

func renderPluginPageSidebar(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		slot := ws.PluginPageUI()
		if slot == nil || slot.Host == nil {
			return nil
		}
		return nsgocore.View{
			TestID: "plugin-page-sidebar",
			Style: ui.FillRest.Merge(nsgocore.Style{
				Direction: nsgocore.Column,
			}),
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{Background: appui.SidebarChrome(cx)}
			},
			Children: []nsgocore.Node{
				slot.Host.RenderSidebar(cx),
			},
		}
	})
}

func renderPluginPageInspector(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		slot := ws.PluginPageUI()
		if slot == nil || slot.Host == nil {
			return nil
		}
		return nsgocore.View{
			TestID: "plugin-page-inspector",
			Style: ui.FillRest.Merge(nsgocore.Style{
				Direction: nsgocore.Column,
			}),
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{Background: appui.SidebarChrome(cx)}
			},
			Children: []nsgocore.Node{
				slot.Host.RenderInspector(cx),
			},
		}
	})
}

func renderPluginWorkspacePage(cx *nsgocore.Scope, host *Host, ws *Workspace, nav string) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	pluginID, pageID, ok := parsePluginPageNav(nav)
	if !ok || host == nil || host.pluginHost == nil {
		return nsgocore.View{Style: ui.FillRest}
	}
	pl, exists := host.pluginHost.Get(pluginID)
	if !exists || !pl.Enabled {
		return nsgocore.View{
			Style: ui.FillRest.Merge(nsgocore.Style{
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
			}),
			Children: []nsgocore.Node{
				appui.Text("Plugin is disabled or not installed", 13, ui.Medium, colors.Muted),
			},
		}
	}
	entry, found := resolvePluginPageEntry(pl, pageID)
	if !found || strings.TrimSpace(entry.NativeEntry) == "" {
		return nsgocore.View{
			Style: ui.FillRest.Merge(nsgocore.Style{
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
			}),
			Children: []nsgocore.Node{
				appui.Text("Plugin page entry not found", 13, ui.Medium, colors.Muted),
			},
		}
	}
	return renderNativePluginSurface(cx, host, ws, pl, entry, core.Item{}, "plugin-page-"+pluginID+"-"+pageID)
}

func renderNativePluginSettingsCard(cx *nsgocore.Scope, host *Host, pl *plugin.Plugin) nsgocore.Node {
	if host == nil || host.pluginHost == nil || pl == nil || pl.Manifest.UI.Settings == nil {
		return nil
	}
	entry := *pl.Manifest.UI.Settings
	if strings.TrimSpace(entry.NativeEntry) == "" {
		return nil
	}
	return nsgocore.View{
		TestID: "plugin-native-settings-" + pl.Manifest.ID,
		Style: nsgocore.Style{
			Direction: nsgocore.Column,
			MinHeight: nsgocore.Pt(180),
		},
		Children: []nsgocore.Node{
			renderNativePluginSurface(cx, host, nil, pl, entry, core.Item{}, "plugin-settings-"+pl.Manifest.ID),
		},
	}
}

func renderNativePluginSurface(cx *nsgocore.Scope, host *Host, ws *Workspace, pl *plugin.Plugin, entry core.PluginUIEntry, item core.Item, testID string) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	statusText := nsgocore.NewSignal(cx, "")
	var postUI func(func())
	if host != nil {
		postUI = host.Post
	}

	var bridge *pluginGPUBridge
	var uiHost *pluginUIHost
	var sessMu sync.RWMutex
	var sessRef *plugin.NativeSession
	var wasmSessRef *plugin.WasmNativeSession

	dispatchAny := func(ev map[string]any) {
		sessMu.RLock()
		js := sessRef
		wsess := wasmSessRef
		sessMu.RUnlock()
		if js != nil {
			js.DispatchEvent(ev)
		}
		if wsess != nil {
			wsess.DispatchEvent(ev)
		}
	}

	onUIAction := func(actionID string, value any) {
		dispatchAny(map[string]any{
			"type":     "action",
			"actionId": actionID,
			"value":    value,
		})
	}
	if entry.GPU {
		bridge = newPluginGPUBridge(cx, nil, postUI, item)
		if pl != nil {
			bridge.setTelemetry(host, pl.Manifest.ID, entry.NativeEntry)
		}
		bridge.reducedMotionFn = func() bool {
			if ws != nil {
				if ws.MotionMode() == appui.MotionReduced {
					return true
				}
				if ws.prefs != nil && !ws.prefs.GetUntracked().EnableTransitions {
					return true
				}
			}
			return false
		}
		uiHost = bridge.uiHost
		uiHost.onAct = onUIAction
	} else {
		uiHost = newPluginUIHost(cx, postUI, onUIAction)
	}
	uiHost.setWorkspace(host, ws)

	if ws != nil && ws.resourcePicker != nil {
		rp := ws.resourcePicker
		rp.SetPickHandler(func(itemIDs []string, pickCtx string) {
			dispatchAny(map[string]any{
				"type":    "resourcePicked",
				"itemIds": itemIDs,
				"context": pickCtx,
			})
		})
		cx.Cleanup(func() {
			rp.ClearPickHandler()
		})
	}

	if ws != nil {
		title := strings.TrimSpace(entry.Title)
		if title == "" && pl != nil {
			title = pl.Manifest.Name
		}
		ws.SetPluginPageUI(&previewPluginInspectorSlot{
			FallbackTitle: title,
			Host:          uiHost,
		})
		cx.Cleanup(func() {
			ws.ClearPluginPageUI(uiHost)
		})
	}

	var shortcutToken uint64
	if ws != nil && pl != nil && strings.TrimSpace(entry.ID) != "" {
		pageNav := pluginPageNav(pl.Manifest.ID, entry.ID)
		store := ws.pluginShortcutStore()
		shortcutToken = store.openSession(pageNav, func(actionID, key, scope string) {
			dispatchAny(map[string]any{
				"type":     "shortcut",
				"actionId": actionID,
				"key":      key,
				"scope":    scope,
			})
		})
		cx.Cleanup(func() {
			store.closeSession(shortcutToken)
			ws.bumpPluginShortcutsRev()
		})
	}

	storagePath := ""
	if host != nil && host.userDataDir != "" && pl != nil {
		storagePath = filepath.Join(host.userDataDir, "plugin-storage", pl.Manifest.ID+".json")
	}
	storage := newPluginNativeStorage(storagePath)

	var appStateMu sync.RWMutex
	var previewOpenCached atomic.Bool
	var previewActiveIDCached atomic.Value
	previewActiveIDCached.Store("")
	if ws != nil {
		var lastPreviewOpen bool
		var lastPreviewItemID string
		previewEffectInit := false
		cx.Effect(func() {
			isOpen := ws.previewOpen != nil && ws.previewOpen.Get()
			previewOpenCached.Store(isOpen)
			id := ""
			if ws.activeItem != nil {
				if it := ws.activeItem.Get(); it != nil {
					id = it.ID
				}
			}
			previewActiveIDCached.Store(id)
			if !previewEffectInit {
				previewEffectInit = true
				lastPreviewOpen = isOpen
				lastPreviewItemID = id
				return
			}
			if isOpen != lastPreviewOpen || (isOpen && id != lastPreviewItemID) {
				prevID := lastPreviewItemID
				lastPreviewOpen = isOpen
				lastPreviewItemID = id
				evType := "previewClosed"
				evItemID := prevID
				if isOpen {
					evType = "previewOpened"
					evItemID = id
				}
				dispatchAny(map[string]any{
					"type":   evType,
					"open":   isOpen,
					"itemId": evItemID,
				})
				dispatchAny(map[string]any{
					"type":   "previewStateChanged",
					"open":   isOpen,
					"itemId": evItemID,
				})
			}
		})
	}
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

	sessionCtx, cancelSession := context.WithCancel(context.Background())
	var sessionUnmounted atomic.Bool
	cx.Cleanup(func() {
		sessionUnmounted.Store(true)
		cancelSession()
	})
	if host != nil && host.pluginHost != nil && pl != nil {
		unsubTasks := host.pluginHost.SubscribeTasks(pl.Manifest.ID, func(task plugin.PluginTask) bool {
			if sessionUnmounted.Load() {
				return false
			}
			sessMu.RLock()
			hasSess := sessRef != nil || wasmSessRef != nil
			sessMu.RUnlock()
			if !hasSess {
				return false
			}
			var taskMap any
			if raw, err := json.Marshal(task); err == nil {
				_ = json.Unmarshal(raw, &taskMap)
			}
			dispatchAny(map[string]any{
				"type": "taskUpdated",
				"task": taskMap,
			})
			return true
		})
		cx.Cleanup(unsubTasks)
	}

	var rawKeysEnabled atomic.Bool
	rawKeysSig := nsgocore.NewSignal(cx, false)
	var gpuWrapRef nsgocore.Ref
	var pointerLockMu sync.Mutex
	var pointerUnlockFn func()
	pointerLocked := false
	unlockPointer := func(notify bool) {
		pointerLockMu.Lock()
		fn := pointerUnlockFn
		wasLocked := pointerLocked
		pointerUnlockFn = nil
		pointerLocked = false
		pointerLockMu.Unlock()
		if fn != nil {
			if uiHost != nil {
				uiHost.postUI(fn)
			} else {
				fn()
			}
		}
		if notify && wasLocked {
			dispatchAny(map[string]any{"type": "pointerLockChange", "locked": false})
		}
	}
	lockPointer := func() {
		if uiHost == nil {
			return
		}
		uiHost.postUI(func() {
			pointerLockMu.Lock()
			if pointerLocked {
				pointerLockMu.Unlock()
				return
			}
			pointerLockMu.Unlock()
			unlock := gpuWrapRef.LockPointer()
			if unlock == nil {
				return
			}
			pointerLockMu.Lock()
			pointerUnlockFn = unlock
			pointerLocked = true
			pointerLockMu.Unlock()
			dispatchAny(map[string]any{"type": "pointerLockChange", "locked": true})
		})
	}
	cx.Cleanup(func() {
		unlockPointer(false)
	})
	setRawKeys := func(enabled bool) {
		rawKeysEnabled.Store(enabled)
		if uiHost != nil {
			uiHost.postUI(func() {
				rawKeysSig.Set(enabled)
				if enabled {
					uiHost.postUI(func() {
						gpuWrapRef.Focus()
					})
				}
			})
		}
	}

	if host != nil && host.pluginHost != nil && pl != nil {
		if plugin.IsWasmEntry(pl, entry.NativeEntry) {
			wsess, err := host.pluginHost.StartWasmNativeSession(plugin.WasmNativeSessionOptions{
				Plugin:        pl,
				Entry:         entry.NativeEntry,
				Item:          item,
				ExtraHostCall: makeWasmExtraHostCall(sessionCtx, host, ws, pl, uiHost, bridge, shortcutToken, dispatchAny, getCachedAppState, setRawKeys, lockPointer, func() { unlockPointer(true) }, &previewOpenCached, &previewActiveIDCached),
				OnCapsules: func(raw []byte) error {
					if bridge != nil {
						bridge.setRawCapsules(raw)
					}
					return nil
				},
				OnAppendBaked: func(raw []byte) error {
					if bridge != nil {
						bridge.appendBakedCapsules(raw)
					}
					return nil
				},
				OnLiveReset: func() error {
					if bridge != nil {
						bridge.resetLiveCapsules()
					}
					return nil
				},
				OnLiveAppend: func(raw []byte) error {
					if bridge != nil {
						bridge.appendLiveCapsules(raw)
					}
					return nil
				},
				OnSetCamera: func(x, y, zoom float64) error {
					if bridge != nil {
						bridge.setCameraFast(x, y, zoom)
					}
					return nil
				},
				OnAnimateCamera: func(x, y, zoom, durationMs float64) error {
					if bridge != nil {
						bridge.animateCameraFast(x, y, zoom, durationMs)
					}
					return nil
				},
				OnSetMarquee: func(active bool, x0, y0, x1, y1 float32) error {
					if bridge != nil {
						bridge.setMarqueeFast(active, x0, y0, x1, y1)
					}
					return nil
				},
				OnSetCardRects: func(raw []byte) error {
					if bridge != nil {
						bridge.setCardRectsFast(raw)
					}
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
					if bridge != nil && bridge.scene3d != nil {
						ensureScene3DItemTextureLoader(bridge, host)
						bridge.scene3d.SetScene(scene)
						var postPageUI func(func())
						if ws != nil {
							postPageUI = ws.postUI
						} else if uiHost != nil && uiHost.postUI != nil {
							postPageUI = uiHost.postUI
						} else if host != nil {
							postPageUI = host.Post
						}
						if postPageUI != nil {
							postPageUI(func() {
								if !bridge.scene3DActive.GetUntracked() {
									bridge.scene3DActive.Set(true)
								}
							})
						}
					}
					return nil
				},
				OnError: func(err error) {
					if err != nil {
						msg := err.Error()
						uiHost.postUI(func() {
							statusText.Set(msg)
						})
					}
				},
				OnClose: func() {
					if bridge != nil {
						bridge.closeResources()
					}
				},
			})
			if err != nil {
				statusText.Set(err.Error())
			} else {
				sessMu.Lock()
				wasmSessRef = wsess
				sessMu.Unlock()
				if bridge != nil && bridge.scene3d != nil {
					bridge.scene3d.SetFrameCallback(func(dt float32, w, h uint32) {
						wsess.DispatchFrame(dt, w, h)
					})
				}
				cx.Cleanup(func() {
					if bridge != nil && bridge.scene3d != nil {
						bridge.scene3d.SetContinuous(false)
						bridge.scene3d.SetFrameCallback(nil)
					}
					wsess.Close()
				})
			}
		} else {
			sess, err := host.pluginHost.StartNativeSession(plugin.NativeSessionOptions{
				Plugin: pl,
				Entry:  entry.NativeEntry,
				Item:   item,
				Bindings: func(rt *moejs.Runtime, loop *eventloop.Loop) (map[string]any, error) {
					out := map[string]any{
						"storage":   storage.installBinding(rt, loop),
						"gestures":  makePluginGesturesBinding(rt),
						"shortcuts": makePluginShortcutsBinding(rt, loop, ws, shortcutToken),
						"preview":   makePluginPreviewBinding(rt, loop, host, ws),
						"app": map[string]any{
							"getState": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
								return rt.FromGo(getCachedAppState())
							}),
						},
						"assets": map[string]any{
							"save": nativeAssetSaveFunc(rt, loop, host, pl, item),
						},
					}
					if bridge != nil {
						gpuBindings, err := bridge.installBindings(rt, loop)
						if err != nil {
							return nil, err
						}
						for k, v := range gpuBindings {
							out[k] = v
						}
						if gpuObj, ok := out["gpu"].(map[string]any); ok {
							gpuObj["loadItemTexture"] = makeLoadItemTextureFunc(rt, loop, host, bridge)
						}
					} else {
						out["ui"] = uiHost.installBinding(rt)
					}
					return out, nil
				},
				OnStatus: func(text string) {
					uiHost.postUI(func() {
						statusText.Set(text)
					})
				},
				OnError: func(err error) {
					if err != nil {
						msg := err.Error()
						uiHost.postUI(func() {
							statusText.Set(msg)
						})
					}
				},
				OnClose: func() {
					if bridge != nil {
						bridge.closeResources()
					}
				},
			})
			if err != nil {
				statusText.Set(err.Error())
			} else {
				sessMu.Lock()
				sessRef = sess
				sessMu.Unlock()
				if bridge != nil {
					bridge.setSession(sess)
				}
				cx.Cleanup(func() {
					sess.Close()
				})
			}
		}
	}

	children := make([]nsgocore.Node, 0, 3)
	if bridge != nil {
		dispatchInput := dispatchAny
		dispatchPointerFast := func(kind uint32, btn nsgocore.MouseButton, x, y float32, st stylusSnapshot, mods nsgocore.Modifiers) bool {
			sessMu.RLock()
			wsess := wasmSessRef
			sessMu.RUnlock()
			if wsess == nil || !wsess.HasPointerFastPath() {
				return false
			}
			var b uint32
			switch btn {
			case nsgocore.MouseButtonLeft:
				b = 0
			case nsgocore.MouseButtonRight:
				b = 1
			case nsgocore.MouseButtonMiddle:
				b = 2
			default:
				b = 3
			}
			var flags uint32
			if st.HasTablet {
				flags |= 1 << 0
			}
			if st.IsEraser {
				flags |= 1 << 1
			}
			if mods.Shift {
				flags |= 1 << 2
			}
			if mods.Control {
				flags |= 1 << 3
			}
			if mods.Alt {
				flags |= 1 << 4
			}
			if mods.Platform {
				flags |= 1 << 5
			}
			return wsess.DispatchPointer(kind, b, flags, x, y, float32(st.Pressure))
		}
		children = append(children, nsgocore.View{
			Ref:       &gpuWrapRef,
			TestID:    testID + "-gpu-wrap",
			Focusable: func() bool { return rawKeysSig.Get() },
			OnKeyDown: func(e nsgocore.KeyEvent) bool {
				if !rawKeysEnabled.Load() {
					return false
				}
				if e.Modifiers.Platform || e.Modifiers.Control {
					return false
				}
				dispatchInput(map[string]any{
					"type":   "keyDown",
					"key":    strings.ToLower(e.Key),
					"code":   e.Code,
					"repeat": e.Repeat,
					"shift":  e.Modifiers.Shift,
					"ctrl":   e.Modifiers.Control,
					"alt":    e.Modifiers.Alt,
					"meta":   e.Modifiers.Platform,
				})
				return true
			},
			OnKeyUp: func(e nsgocore.KeyEvent) {
				if !rawKeysEnabled.Load() {
					return
				}
				dispatchInput(map[string]any{
					"type":  "keyUp",
					"key":   strings.ToLower(e.Key),
					"code":  e.Code,
					"shift": e.Modifiers.Shift,
					"ctrl":  e.Modifiers.Control,
					"alt":   e.Modifiers.Alt,
					"meta":  e.Modifiers.Platform,
				})
			},
			OnBlur: func() {
				if rawKeysEnabled.Load() {
					dispatchInput(map[string]any{"type": "blur"})
				}
			},
			OnPointerDelta: func(dx, dy float64) {
				dispatchInput(map[string]any{
					"type": "pointerDelta",
					"dx":   dx,
					"dy":   dy,
				})
			},
			OnPointerUnlock: func() {
				pointerLockMu.Lock()
				pointerUnlockFn = nil
				pointerLocked = false
				pointerLockMu.Unlock()
				dispatchInput(map[string]any{
					"type":   "pointerLockChange",
					"locked": false,
				})
			},
			OnLayout: func(bounds nsgocore.Bounds) {
				w := float64(bounds.Size.Width)
				h := float64(bounds.Size.Height)
				bridge.setLogicalSize(w, h)
				if w > 0 && h > 0 {
					dispatchInput(map[string]any{
						"type":   "resize",
						"width":  w,
						"height": h,
					})
				}
			},
			Style: nsgocore.Style{
				Position: nsgocore.Absolute,
				Left:     nsgocore.Pt(0),
				Top:      nsgocore.Pt(0),
				Right:    nsgocore.Pt(0),
				Bottom:   nsgocore.Pt(0),
			},
			OnMouseDown: func(e nsgocore.MouseButtonEvent) {
				if rawKeysEnabled.Load() {
					gpuWrapRef.Focus()
				} else {
					cx.DismissKeyboard()
				}
				st := stylusSnapshotFromPointer(e.PointerState)
				if dispatchPointerFast(0, e.Button, float32(e.Position.X), float32(e.Position.Y), st, e.Modifiers) {
					return
				}
				if e.Clicks >= 2 {
					dispatchInput(map[string]any{
						"type":   "doubleClick",
						"x":      float64(e.Position.X),
						"y":      float64(e.Position.Y),
						"button": mouseButtonName(e.Button),
					})
				}
				dispatchInput(map[string]any{
					"type":      "pointerDown",
					"x":         float64(e.Position.X),
					"y":         float64(e.Position.Y),
					"button":    mouseButtonName(e.Button),
					"clicks":    e.Clicks,
					"pressure":  st.Pressure,
					"hasTablet": st.HasTablet,
					"isEraser":  st.IsEraser,
					"shift":     e.Modifiers.Shift,
					"ctrl":      e.Modifiers.Control,
					"alt":       e.Modifiers.Alt,
					"meta":      e.Modifiers.Platform,
				})
			},
			OnMouseMove: func(e nsgocore.MouseEvent) {
				st := stylusSnapshotFromPointer(e.PointerState)
				if dispatchPointerFast(1, e.PressedButton, float32(e.Position.X), float32(e.Position.Y), st, e.Modifiers) {
					return
				}
				dispatchInput(map[string]any{
					"type":      "pointerMove",
					"x":         float64(e.Position.X),
					"y":         float64(e.Position.Y),
					"button":    mouseButtonName(e.PressedButton),
					"pressure":  st.Pressure,
					"hasTablet": st.HasTablet,
					"isEraser":  st.IsEraser,
					"shift":     e.Modifiers.Shift,
					"ctrl":      e.Modifiers.Control,
					"alt":       e.Modifiers.Alt,
					"meta":      e.Modifiers.Platform,
				})
			},
			OnMouseUp: func(e nsgocore.MouseButtonEvent) {
				st := stylusSnapshotFromPointer(e.PointerState)
				if dispatchPointerFast(2, e.Button, float32(e.Position.X), float32(e.Position.Y), st, e.Modifiers) {
					return
				}
				dispatchInput(map[string]any{
					"type":      "pointerUp",
					"x":         float64(e.Position.X),
					"y":         float64(e.Position.Y),
					"button":    mouseButtonName(e.Button),
					"pressure":  st.Pressure,
					"hasTablet": st.HasTablet,
					"isEraser":  st.IsEraser,
					"shift":     e.Modifiers.Shift,
					"ctrl":      e.Modifiers.Control,
					"alt":       e.Modifiers.Alt,
					"meta":      e.Modifiers.Platform,
				})
			},
			OnMouseLeave: func(e nsgocore.MouseEvent) {
				if dispatchPointerFast(3, 0, float32(e.Position.X), float32(e.Position.Y), stylusSnapshot{}, nsgocore.Modifiers{}) {
					return
				}
				dispatchInput(map[string]any{
					"type": "pointerLeave",
					"x":    float64(e.Position.X),
					"y":    float64(e.Position.Y),
				})
			},
			OnWheel: func(e nsgocore.WheelEvent) bool {
				dispatchInput(map[string]any{
					"type":     "wheel",
					"x":        float64(e.Position.X),
					"y":        float64(e.Position.Y),
					"deltaX":   float64(e.Delta.X),
					"deltaY":   float64(e.Delta.Y),
					"touchpad": e.Touchpad,
					"phase":    gesturePhaseName(e.Phase),
					"shift":    e.Modifiers.Shift,
					"ctrl":     e.Modifiers.Control,
					"alt":      e.Modifiers.Alt,
					"meta":     e.Modifiers.Platform,
				})
				return true
			},
			OnPinch: func(e nsgocore.GestureEvent) {
				dispatchInput(map[string]any{
					"type":  "pinch",
					"x":     float64(e.Position.X),
					"y":     float64(e.Position.Y),
					"scale": float64(e.Value),
					"phase": gesturePhaseName(e.Phase),
				})
			},
			OnContextMenu: func(e nsgocore.ContextMenuEvent) {
				dispatchInput(map[string]any{
					"type":  "contextMenu",
					"x":     float64(e.Position.X),
					"y":     float64(e.Position.Y),
					"pageX": float64(e.PagePosition.X),
					"pageY": float64(e.PagePosition.Y),
				})
			},
			OnFileDrop: func(uris []string) {
				if len(uris) > 0 {
					dispatchInput(map[string]any{
						"type":  "dropFiles",
						"paths": uris,
					})
				}
			},
			Desktop: nsgocore.DesktopViewProps{
				DropValueTypes:   []string{appui.DragTypeItems},
				DropValueActions: nsgocore.DragActionMove | nsgocore.DragActionCopy | nsgocore.DragActionLink,
				OnValueDrop: func(ev nsgocore.ValueDropEvent) {
					if ids := appui.DecodeItemDragEvent(ev); len(ids) > 0 {
						dispatchInput(map[string]any{
							"type":    "dropItems",
							"itemIds": ids,
							"x":       float64(ev.Position.X),
							"y":       float64(ev.Position.Y),
						})
					}
				},
			},
			Children: []nsgocore.Node{
				nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
					if bridge.scene3DActive.Get() {
						return gpu.View(cx, gpu.ViewProps{
							TestID:          testID + "-gpu-3d",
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
					return gpu.View(cx, gpu.ViewProps{
						TestID:          testID + "-gpu",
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
				}),
			},
		})
	}

	if bridge != nil {
		children = append(children, nsgocore.View{
			TestID: testID + "-ui-overlay",
			Style: nsgocore.Style{
				Position:      nsgocore.Absolute,
				Left:          nsgocore.Pt(0),
				Top:           nsgocore.Pt(0),
				Right:         nsgocore.Pt(0),
				Bottom:        nsgocore.Pt(0),
				PointerEvents: nsgocore.PointerEventsBoxNone,
			},
			Children: []nsgocore.Node{
				uiHost.RenderWindow(cx),
			},
		})
	} else {
		children = append(children, uiHost.RenderWindow(cx))
	}

	children = append(children, nsgocore.Dynamic(func(*nsgocore.Scope) nsgocore.Node {
		msg := strings.TrimSpace(statusText.Get())
		if msg == "" || uiHost.HasContent() {
			return nil
		}
		return nsgocore.View{
			Style: nsgocore.Style{
				Position:       nsgocore.Absolute,
				Left:           nsgocore.Pt(0),
				Top:            nsgocore.Pt(0),
				Right:          nsgocore.Pt(0),
				Bottom:         nsgocore.Pt(0),
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				Padding:        nsgocore.All(24),
				PointerEvents:  nsgocore.PointerEventsNone,
			},
			Children: []nsgocore.Node{
				appui.Text(msg, 13, ui.Medium, colors.Muted),
			},
		}
	}))

	if bridge != nil {
		cx.Effect(func() {
			bg := colors.Background()
			_ = colors.Text()
			bridge.markDirty()
			if bridge.scene3d != nil {
				bridge.scene3d.SetClearColor(bg)
			}
		})
	}

	var lastAppStateJSON string
	cx.Effect(func() {
		st := buildPluginAppState(cx, host, ws, true)
		appStateMu.Lock()
		cachedAppState = st
		appStateMu.Unlock()
		raw, err := json.Marshal(st)
		if err != nil {
			return
		}
		s := string(raw)
		if s == lastAppStateJSON {
			return
		}
		first := lastAppStateJSON == ""
		lastAppStateJSON = s
		if !first {
			dispatchAny(map[string]any{
				"type":  "appStateChanged",
				"state": st,
			})
		}
	})

	return nsgocore.View{
		TestID: testID,
		Style: ui.FillRest.Merge(nsgocore.Style{
			Position: nsgocore.Relative,
		}),
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{Background: colors.Background()}
		},
		Children: children,
	}
}

func makePluginGesturesBinding(rt *moejs.Runtime) map[string]any {
	var pinchMu sync.Mutex
	pinchActive := false
	pinchBaseZoom := 1.0

	zoomAround := func(camX, camY, camZoom, sx, sy, factor float64) (float64, float64, float64) {
		curZoom := clampZoom(camZoom)
		nextZoom := clampZoom(curZoom * factor)
		wx := sx/curZoom + camX
		wy := sy/curZoom + camY
		return wx - sx/nextZoom, wy - sy/nextZoom, nextZoom
	}

	applyWheel := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if len(args) < 2 {
			return moejs.Undefined(), errors.New("gestures.applyWheel requires (camera, event)")
		}
		rawCam, _ := rt.ToGo(args[0])
		rawEv, _ := rt.ToGo(args[1])
		cm, _ := rawCam.(map[string]any)
		em, _ := rawEv.(map[string]any)
		camX := c2dFloat(cm["x"])
		camY := c2dFloat(cm["y"])
		camZoom := clampZoom(c2dFloat(cm["zoom"]))
		ctrl, _ := em["ctrl"].(bool)
		meta, _ := em["meta"].(bool)
		shift, _ := em["shift"].(bool)
		touchpad, _ := em["touchpad"].(bool)
		dx := c2dFloat(em["deltaX"])
		dy := c2dFloat(em["deltaY"])
		if ctrl || meta {
			if dy == 0 && shift {
				dy = dx
			}
			if dy != 0 {
				factor := math.Exp(dy * 0.004)
				camX, camY, camZoom = zoomAround(camX, camY, camZoom, c2dFloat(em["x"]), c2dFloat(em["y"]), factor)
			}
		} else {
			if shift && !touchpad && dx == 0 {
				dx, dy = dy, 0
			}
			camX -= dx / camZoom
			camY -= dy / camZoom
		}
		return rt.FromGo(map[string]any{"x": camX, "y": camY, "zoom": camZoom})
	})

	applyPinch := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if len(args) < 2 {
			return moejs.Undefined(), errors.New("gestures.applyPinch requires (camera, event)")
		}
		rawCam, _ := rt.ToGo(args[0])
		rawEv, _ := rt.ToGo(args[1])
		cm, _ := rawCam.(map[string]any)
		em, _ := rawEv.(map[string]any)
		camX := c2dFloat(cm["x"])
		camY := c2dFloat(cm["y"])
		camZoom := clampZoom(c2dFloat(cm["zoom"]))
		phase, _ := em["phase"].(string)
		scale := c2dFloat(em["scale"])

		pinchMu.Lock()
		switch phase {
		case "began":
			pinchActive = true
			pinchBaseZoom = camZoom
		case "ended", "cancelled":
			pinchActive = false
		default:
			if !pinchActive || pinchBaseZoom <= 0 {
				pinchActive = true
				pinchBaseZoom = camZoom
			}
			if scale > 0 {
				targetZoom := clampZoom(pinchBaseZoom * scale)
				camX, camY, camZoom = zoomAround(camX, camY, camZoom, c2dFloat(em["x"]), c2dFloat(em["y"]), targetZoom/camZoom)
			}
		}
		pinchMu.Unlock()
		return rt.FromGo(map[string]any{"x": camX, "y": camY, "zoom": camZoom})
	})

	zoomAroundFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if len(args) < 4 {
			return moejs.Undefined(), errors.New("gestures.zoomAround requires (camera, sx, sy, factor)")
		}
		rawCam, _ := rt.ToGo(args[0])
		cm, _ := rawCam.(map[string]any)
		sx, _ := rt.ToGo(args[1])
		sy, _ := rt.ToGo(args[2])
		factor, _ := rt.ToGo(args[3])
		nx, ny, nz := zoomAround(c2dFloat(cm["x"]), c2dFloat(cm["y"]), c2dFloat(cm["zoom"]), c2dFloat(sx), c2dFloat(sy), c2dFloat(factor))
		return rt.FromGo(map[string]any{"x": nx, "y": ny, "zoom": nz})
	})

	return map[string]any{
		"applyWheel": applyWheel,
		"applyPinch": applyPinch,
		"zoomAround": zoomAroundFn,
	}
}

func makeLoadItemTextureFunc(rt *moejs.Runtime, loop *eventloop.Loop, host *Host, bridge *pluginGPUBridge) moejs.NativeFunc {
	return moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		p, settle := loop.NewPromise()
		itemID := strings.TrimSpace(moejs.Arg(args, 0).String())
		kind := "thumbnail"
		if len(args) > 1 && args[1].IsString() {
			if k := strings.TrimSpace(args[1].String()); k != "" {
				kind = k
			}
		}
		if itemID == "" || host == nil || host.svc == nil {
			settle(func(*moejs.Runtime) (moejs.Value, error) {
				return moejs.Undefined(), errors.New("item id and service are required")
			})
			return p, nil
		}
		go func() {
			item, err := host.svc.GetItem(itemID)
			if err != nil || item == nil {
				settle(func(*moejs.Runtime) (moejs.Value, error) {
					if err != nil {
						return moejs.Undefined(), err
					}
					return moejs.Undefined(), errors.New("item not found")
				})
				return
			}
			imgPath := ItemImagePath(*item)
			if kind == "thumbnail" && item.HasThumbnail && item.ItemPath != "" {
				if tp := core.ResolveThumbnailPath(item.ItemPath); tp != "" {
					imgPath = tp
				}
			}
			f, err := os.Open(imgPath)
			if err != nil {
				settle(func(*moejs.Runtime) (moejs.Value, error) {
					return moejs.Undefined(), err
				})
				return
			}
			defer f.Close()
			src, _, err := image.Decode(f)
			if err != nil {
				settle(func(*moejs.Runtime) (moejs.Value, error) {
					return moejs.Undefined(), err
				})
				return
			}
			bounds := src.Bounds()
			rgba := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
			draw.Draw(rgba, rgba.Bounds(), src, bounds.Min, draw.Src)
			handle := bridge.queueTextureFromRGBA(rgba, true)
			settle(func(rt *moejs.Runtime) (moejs.Value, error) {
				return rt.FromGo(map[string]any{
					"texture": handle,
					"width":   bounds.Dx(),
					"height":  bounds.Dy(),
				})
			})
		}()
		return p, nil
	})
}

func buildPluginAppState(cx *nsgocore.Scope, host *Host, ws *Workspace, tracked bool) map[string]any {
	var p Prefs
	if ws != nil && ws.prefs != nil {
		if tracked {
			p = ws.prefs.Get()
		} else {
			p = ws.prefs.GetUntracked()
		}
	} else if host != nil {
		p = host.PrefsSnapshot()
	} else {
		p = DefaultPrefs()
	}
	isDark := false
	accentHex := "#3b82f6"
	if cx != nil {
		isDark = cx.Dark()
		colors := ui.ColorsOf(cx)
		var ac nsgocore.Color
		if tracked {
			ac = colors.Accent()
		} else {
			cx.Untrack(func() { ac = colors.Accent() })
		}
		u := uint32(ac)
		accentHex = fmt.Sprintf("#%02x%02x%02x", (u>>24)&0xFF, (u>>16)&0xFF, (u>>8)&0xFF)
	}
	themeMode := "light"
	if isDark {
		themeMode = "dark"
	}
	reducedMotion := p.MotionMode == MotionReduced || !p.EnableTransitions
	lang := "en"
	if host != nil && host.Translator() != nil {
		if l := strings.TrimSpace(host.Translator().Language()); l != "" {
			lang = l
		}
	}
	libName, libPath := "", ""
	if ws != nil && ws.library != nil {
		var lib *core.LibraryInfo
		if tracked {
			lib = ws.library.Get()
		} else {
			lib = ws.library.GetUntracked()
		}
		if lib != nil {
			libName = lib.Name
			libPath = lib.Path
		}
	}
	pickerOpen := false
	pickerWinOpen := false
	if ws != nil && ws.resourcePicker != nil {
		if tracked {
			pickerOpen = ws.resourcePicker.open.Get()
			pickerWinOpen = ws.resourcePicker.windowOpen.Get()
		} else {
			pickerOpen = ws.resourcePicker.open.GetUntracked()
			pickerWinOpen = ws.resourcePicker.windowOpen.GetUntracked()
		}
	}
	aiProvidersRev := 0
	if host != nil && host.aiSettingsVer != nil {
		if tracked {
			aiProvidersRev = host.aiSettingsVer.Get()
		} else {
			aiProvidersRev = host.aiSettingsVer.GetUntracked()
		}
	}
	return map[string]any{
		"theme":                    themeMode,
		"dark":                     isDark,
		"lightTheme":               p.LightTheme,
		"darkTheme":                p.DarkTheme,
		"accentColor":              accentHex,
		"motionMode":               p.MotionMode,
		"enableTransitions":        p.EnableTransitions,
		"reducedMotion":            reducedMotion,
		"uiStyleMode":              p.UIStyleMode,
		"shellLayout":              p.ShellLayout,
		"sidebarOpen":              p.SidebarOpen,
		"sidebarWidth":             p.SidebarWidth,
		"inspectorOpen":            p.InspectorOpen,
		"inspectorWidth":           p.InspectorWidth,
		"language":                 lang,
		"libraryName":              libName,
		"libraryPath":              libPath,
		"isMobile":                 host != nil && host.IsMobile(),
		"resourcePickerOpen":       pickerOpen,
		"resourcePickerWindowOpen": pickerWinOpen,
		"aiProvidersRev":           aiProvidersRev,
	}
}

func makeWasmExtraHostCall(sessionCtx context.Context, host *Host, ws *Workspace, pl *plugin.Plugin, uiHost *pluginUIHost, bridge *pluginGPUBridge, shortcutToken uint64, dispatch func(map[string]any), getAppState func() map[string]any, setRawKeys func(bool), lockPointer func(), unlockPointer func(), previewOpenCached *atomic.Bool, previewActiveIDCached *atomic.Value) func(method string, args map[string]any) (any, error) {
	var aiJobSeq atomic.Uint64
	runUI := func(fn func()) {
		if fn == nil {
			return
		}
		if ws != nil {
			ws.postUI(fn)
			return
		}
		if host != nil {
			host.Post(fn)
			return
		}
		fn()
	}

	var pinchMu sync.Mutex
	pinchActive := false
	pinchBaseZoom := 1.0
	zoomAround := func(camX, camY, camZoom, sx, sy, factor float64) (float64, float64, float64) {
		curZoom := clampZoom(camZoom)
		nextZoom := clampZoom(curZoom * factor)
		wx := sx/curZoom + camX
		wy := sy/curZoom + camY
		return wx - sx/nextZoom, wy - sy/nextZoom, nextZoom
	}

	return func(method string, args map[string]any) (any, error) {
		switch method {
		case "ui.render":
			if uiHost == nil {
				return nil, errors.New("ui host unavailable")
			}
			if len(args) == 0 {
				uiHost.postUI(func() { uiHost.rootSig.Set(nil) })
				return map[string]any{"ok": true}, nil
			}
			node, ok := parsePluginUINode(args)
			if !ok {
				return nil, errors.New("ui.render requires a valid node object")
			}
			uiHost.postUI(func() { uiHost.rootSig.Set(&node) })
			return map[string]any{"ok": true}, nil

		case "ui.clear":
			if uiHost != nil {
				uiHost.postUI(func() { uiHost.rootSig.Set(nil) })
			}
			return map[string]any{"ok": true}, nil

		case "ui.renderSidebar":
			if uiHost == nil {
				return nil, errors.New("ui host unavailable")
			}
			node, ok := parsePluginUINode(args)
			if !ok {
				return nil, errors.New("ui.renderSidebar requires a valid node object")
			}
			uiHost.postUI(func() { uiHost.sidebarSig.Set(&node) })
			return map[string]any{"ok": true}, nil

		case "ui.clearSidebar":
			if uiHost != nil {
				uiHost.postUI(func() { uiHost.sidebarSig.Set(nil) })
			}
			return map[string]any{"ok": true}, nil

		case "ui.renderInspector":
			if uiHost == nil {
				return nil, errors.New("ui host unavailable")
			}
			node, ok := parsePluginUINode(args)
			if !ok {
				return nil, errors.New("ui.renderInspector requires a valid node object")
			}
			uiHost.postUI(func() { uiHost.inspectorSig.Set(&node) })
			return map[string]any{"ok": true}, nil

		case "ui.clearInspector":
			if uiHost != nil {
				uiHost.postUI(func() { uiHost.inspectorSig.Set(nil) })
			}
			return map[string]any{"ok": true}, nil

		case "ui.setInspectorOpen":
			if ws == nil {
				return map[string]any{"ok": false}, nil
			}
			open, _ := args["open"].(bool)
			runUI(func() {
				if ws.host != nil && ws.host.IsMobile() {
					if ws.mobileInspectorOpen != nil {
						ws.mobileInspectorOpen.Set(open)
					}
					return
				}
				ws.SavePrefs(func(p *Prefs) { p.InspectorOpen = open })
			})
			return map[string]any{"ok": true}, nil

		case "ui.selectItems":
			if ws == nil {
				return map[string]any{"ok": false}, nil
			}
			var ids []string
			if raw, ok := args["itemIds"].([]any); ok {
				for _, v := range raw {
					if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
						ids = append(ids, strings.TrimSpace(s))
					}
				}
			}
			runUI(func() {
				if len(ids) == 0 {
					ws.ClearSelection()
					return
				}
				ws.SelectItem(ids[0], false)
				for _, id := range ids[1:] {
					ws.SelectItem(id, true)
				}
			})
			return map[string]any{"ok": true}, nil

		case "ui.popupMenu":
			if ws == nil {
				return map[string]any{"ok": false}, nil
			}
			rawItems, _ := args["items"].([]any)
			px := c2dFloat(args["x"])
			py := c2dFloat(args["y"])
			menuItems := make([]desktop.MenuItem, 0, len(rawItems))
			for _, it := range rawItems {
				m, ok := it.(map[string]any)
				if !ok {
					continue
				}
				if sep, _ := m["separator"].(bool); sep {
					menuItems = append(menuItems, desktop.MenuItem{Separator: true})
					continue
				}
				label := strings.TrimSpace(pluginStringArg(m["label"]))
				actionID := strings.TrimSpace(pluginStringArg(m["actionId"]))
				if label == "" {
					continue
				}
				act := actionID
				menuItems = append(menuItems, desktop.MenuItem{
					Label: label,
					OnSelect: func() {
						if dispatch != nil && act != "" {
							dispatch(map[string]any{
								"type":     "action",
								"actionId": act,
							})
						}
					},
				})
			}
			if len(menuItems) > 0 {
				runUI(func() {
					ws.PopupMenu(menuItems, nsgocore.Point{
						X: nsgocore.Points(px),
						Y: nsgocore.Points(py),
					})
				})
			}
			return map[string]any{"ok": true}, nil

		case "gestures.applyWheel":
			cm, _ := args["camera"].(map[string]any)
			em, _ := args["event"].(map[string]any)
			camX := c2dFloat(cm["x"])
			camY := c2dFloat(cm["y"])
			camZoom := clampZoom(c2dFloat(cm["zoom"]))
			dx := c2dFloat(em["deltaX"])
			dy := c2dFloat(em["deltaY"])
			ctrl, _ := em["ctrl"].(bool)
			meta, _ := em["meta"].(bool)
			touchpad, _ := em["touchpad"].(bool)
			if ctrl || meta || !touchpad {
				if dy != 0 {
					factor := math.Exp(-dy * 0.004)
					camX, camY, camZoom = zoomAround(camX, camY, camZoom, c2dFloat(em["x"]), c2dFloat(em["y"]), factor)
				}
			} else {
				camX -= dx / camZoom
				camY -= dy / camZoom
			}
			return map[string]any{"x": camX, "y": camY, "zoom": camZoom}, nil

		case "gestures.applyPinch":
			cm, _ := args["camera"].(map[string]any)
			em, _ := args["event"].(map[string]any)
			camX := c2dFloat(cm["x"])
			camY := c2dFloat(cm["y"])
			camZoom := clampZoom(c2dFloat(cm["zoom"]))
			phase, _ := em["phase"].(string)
			scale := c2dFloat(em["scale"])
			pinchMu.Lock()
			switch phase {
			case "began":
				pinchActive = true
				pinchBaseZoom = camZoom
			case "ended", "cancelled":
				pinchActive = false
			default:
				if !pinchActive || pinchBaseZoom <= 0 {
					pinchActive = true
					pinchBaseZoom = camZoom
				}
				if scale > 0 {
					targetZoom := clampZoom(pinchBaseZoom * scale)
					camX, camY, camZoom = zoomAround(camX, camY, camZoom, c2dFloat(em["x"]), c2dFloat(em["y"]), targetZoom/camZoom)
				}
			}
			pinchMu.Unlock()
			return map[string]any{"x": camX, "y": camY, "zoom": camZoom}, nil

		case "app.getState":
			if getAppState != nil {
				return getAppState(), nil
			}
			return map[string]any{}, nil

		case "ui.openResourcePicker":
			if ws == nil || ws.resourcePicker == nil {
				return map[string]any{"ok": false}, nil
			}
			mode := strings.ToLower(strings.TrimSpace(pluginStringArg(args["mode"])))
			title := pluginStringArg(args["title"])
			pickCtx := pluginStringArg(args["context"])
			runUI(func() {
				if mode == "window" {
					ws.resourcePicker.OpenWindow(host, title, pickCtx)
				} else {
					ws.resourcePicker.OpenFloating(title, pickCtx)
				}
			})
			return map[string]any{"ok": true}, nil

		case "ui.closeResourcePicker":
			if ws != nil && ws.resourcePicker != nil {
				runUI(func() { ws.resourcePicker.Close(host) })
			}
			return map[string]any{"ok": true}, nil

		case "ui.toggleResourcePicker":
			if ws == nil || ws.resourcePicker == nil {
				return map[string]any{"ok": false}, nil
			}
			mode := pluginStringArg(args["mode"])
			title := pluginStringArg(args["title"])
			pickCtx := pluginStringArg(args["context"])
			runUI(func() { ws.resourcePicker.Toggle(host, mode, title, pickCtx) })
			return map[string]any{"ok": true}, nil

		case "gpu.loadItemTexture":
			if bridge == nil {
				return nil, errors.New("texture loader unavailable")
			}
			itemID := strings.TrimSpace(pluginStringArg(args["itemId"]))
			kind := strings.TrimSpace(pluginStringArg(args["kind"]))
			handle, w, h, err := bridge.loadItemTextureAsync(host, itemID, kind)
			if err != nil {
				return nil, err
			}
			return map[string]any{
				"texture": handle,
				"width":   w,
				"height":  h,
			}, nil

		case "gpu.preloadItemTextures":
			if bridge == nil {
				return map[string]any{}, nil
			}
			kind := strings.TrimSpace(pluginStringArg(args["kind"]))
			out := map[string]any{}
			if rawIDs, ok := args["itemIds"].([]any); ok {
				for _, raw := range rawIDs {
					id, _ := raw.(string)
					id = strings.TrimSpace(id)
					if id == "" {
						continue
					}
					if handle, w, h, err := bridge.loadItemTextureAsync(host, id, kind); err == nil && handle != 0 {
						out[id] = map[string]any{
							"texture": handle,
							"width":   w,
							"height":  h,
						}
					}
				}
			}
			return out, nil

		case "ui.renderHeader":
			if uiHost == nil {
				return nil, errors.New("ui host unavailable")
			}
			var contentNode, actionsNode *pluginUINode
			if c, has := args["content"]; has {
				if parsed, ok := parsePluginUINode(c); ok {
					contentNode = &parsed
				}
			}
			if a, has := args["actions"]; has {
				if parsed, ok := parsePluginUINode(a); ok {
					actionsNode = &parsed
				}
			}
			uiHost.postUI(func() {
				uiHost.headerContentSig.Set(contentNode)
				uiHost.headerActionsSig.Set(actionsNode)
			})
			return map[string]any{"ok": true}, nil

		case "ui.clearHeader":
			if uiHost != nil {
				uiHost.postUI(func() {
					uiHost.headerContentSig.Set(nil)
					uiHost.headerActionsSig.Set(nil)
				})
			}
			return map[string]any{"ok": true}, nil

		case "shortcuts.register":
			if ws == nil || shortcutToken == 0 {
				return map[string]any{"ok": false}, nil
			}
			scope := strings.TrimSpace(pluginStringArg(args["scope"]))
			if scope == "" {
				scope = "default"
			}
			priority := int(pluginFloatArg(args["priority"], 0))
			active := true
			if a, ok := args["active"].(bool); ok {
				active = a
			}
			ws.pluginShortcutStore().register(shortcutToken, scope, priority, active, parsePluginShortcutBindings(args["bindings"]))
			ws.bumpPluginShortcutsRev()
			return map[string]any{"ok": true}, nil

		case "shortcuts.enableScope":
			if ws == nil || shortcutToken == 0 {
				return map[string]any{"ok": false}, nil
			}
			scope := strings.TrimSpace(pluginStringArg(args["scope"]))
			enabled := true
			if e, ok := args["enabled"].(bool); ok {
				enabled = e
			}
			ws.pluginShortcutStore().enableScope(shortcutToken, scope, enabled)
			ws.bumpPluginShortcutsRev()
			return map[string]any{"ok": true}, nil

		case "shortcuts.setActiveScopes":
			if ws == nil || shortcutToken == 0 {
				return map[string]any{"ok": false}, nil
			}
			var scopes []string
			if raw, ok := args["scopes"].([]any); ok {
				for _, v := range raw {
					if s, ok := v.(string); ok {
						scopes = append(scopes, s)
					}
				}
			}
			ws.pluginShortcutStore().setActiveScopes(shortcutToken, scopes)
			ws.bumpPluginShortcutsRev()
			return map[string]any{"ok": true}, nil

		case "shortcuts.clear":
			if ws != nil && shortcutToken != 0 {
				ws.pluginShortcutStore().clear(shortcutToken, strings.TrimSpace(pluginStringArg(args["scope"])))
				ws.bumpPluginShortcutsRev()
			}
			return map[string]any{"ok": true}, nil

		case "preview.open":
			if ws == nil {
				return map[string]any{"ok": false}, nil
			}
			itemID := strings.TrimSpace(pluginStringArg(args["itemId"]))
			if itemID != "" {
				runUI(func() {
					if ws.svc != nil {
						if it, err := ws.svc.GetItem(itemID); err == nil && it != nil {
							ws.activeItem.Set(it)
						}
					}
					ws.OpenPreview(itemID)
				})
			}
			return map[string]any{"ok": true}, nil

		case "preview.close":
			if ws != nil {
				runUI(func() { ws.ClosePreview() })
			}
			return map[string]any{"ok": true}, nil

		case "preview.isOpen":
			return previewOpenCached != nil && previewOpenCached.Load(), nil

		case "preview.activeItemId":
			if previewActiveIDCached != nil {
				if s, ok := previewActiveIDCached.Load().(string); ok {
					return s, nil
				}
			}
			return "", nil

		case "ui.viewportSize":
			if bridge == nil {
				return map[string]any{"width": 1000.0, "height": 700.0}, nil
			}
			bridge.mu.Lock()
			w, h := bridge.logicalW, bridge.logicalH
			bridge.mu.Unlock()
			return map[string]any{"width": w, "height": h}, nil

		case "nav.back":
			if ws != nil {
				runUI(func() { ws.GoHistory(-1) })
			}
			return map[string]any{"ok": true}, nil

		case "nav.forward":
			if ws != nil {
				runUI(func() { ws.GoHistory(1) })
			}
			return map[string]any{"ok": true}, nil

		case "gpu.setCanvas2D":
			if bridge == nil {
				return nil, errors.New("gpu bridge unavailable")
			}
			scene := parsePluginCanvas2DScene(args)
			bridge.setCanvas2DScene(scene)
			runUI(func() {
				if bridge.scene3DActive.GetUntracked() {
					bridge.scene3DActive.Set(false)
				}
			})
			return map[string]any{"ok": true}, nil

		case "scene3d.setScene":
			if bridge == nil || bridge.scene3d == nil {
				return nil, errors.New("3D scene renderer unavailable")
			}
			decodeStart := time.Now()
			scene, err := plugin.DecodeScene3DData(args)
			decodeElapsed := time.Since(decodeStart)
			if err != nil {
				return nil, err
			}
			if decodeElapsed >= 4*time.Millisecond {
				detail := fmt.Sprintf("prims=%d textures=%d decode=%.1fms", len(scene.Primitives), len(scene.Textures), float64(decodeElapsed.Microseconds())/1000.0)
				level := "perf"
				if decodeElapsed >= 16*time.Millisecond {
					level = "warn"
				}
				core.RecordLog(level, "scene3d", "Scene3D decode", detail, decodeElapsed.Milliseconds())
				if host != nil && pl != nil {
					host.recordTelemetrySpan(plugin.ExecutionSpan{
						PluginID:   pl.Manifest.ID,
						Lane:       pl.Manifest.ID,
						Kind:       "cpu",
						Label:      "scene3d.decode",
						Detail:     detail,
						StartedAt:  decodeStart,
						DurationMs: float64(decodeElapsed.Microseconds())/1000.0,
					})
				}
			}
			ensureScene3DItemTextureLoader(bridge, host)
			bridge.scene3d.SetScene(scene)
			runUI(func() {
				if !bridge.scene3DActive.GetUntracked() {
					bridge.scene3DActive.Set(true)
				}
			})
			return map[string]any{"ok": true}, nil

		case "scene3d.setOptions":
			if bridge == nil || bridge.scene3d == nil {
				return map[string]any{"ok": false}, nil
			}
			var grid, wire, rot *bool
			if v, ok := args["grid"].(bool); ok {
				grid = &v
			}
			if v, ok := args["wireframe"].(bool); ok {
				wire = &v
			}
			if v, ok := args["autoRotate"].(bool); ok {
				rot = &v
			}
			bridge.scene3d.SetOptions(grid, wire, rot)
			return map[string]any{"ok": true}, nil

		case "scene3d.resetCamera":
			if bridge != nil && bridge.scene3d != nil {
				bridge.scene3d.ResetCamera()
			}
			return map[string]any{"ok": true}, nil

		case "scene3d.setCamera":
			if bridge == nil || bridge.scene3d == nil {
				return map[string]any{"ok": false}, nil
			}
			pos := parseScene3DVec3Arg(args["pos"])
			target := parseScene3DVec3Arg(args["target"])
			fov := pluginFloatArg(args["fov"], 45.0)
			bridge.scene3d.SetCamera(pos, target, fov)
			return map[string]any{"ok": true}, nil

		case "scene3d.setTransforms":
			if bridge == nil || bridge.scene3d == nil {
				return map[string]any{"ok": false}, nil
			}
			rawUpdates, _ := args["updates"].([]any)
			updates := make([]scene3DNodeUpdate, 0, len(rawUpdates))
			for _, item := range rawUpdates {
				um, ok := item.(map[string]any)
				if !ok {
					continue
				}
				u := scene3DNodeUpdate{ID: pluginStringArg(um["id"])}
				if u.ID == "" {
					continue
				}
				if _, has := um["pos"]; has {
					u.HasPos = true
					u.Pos = parseScene3DVec3Arg(um["pos"])
					u.RotY = pluginFloatArg(um["rotY"], 0)
				}
				_, hasRotX := um["rotX"]
				_, hasRotZ := um["rotZ"]
				if hasRotX || hasRotZ {
					u.HasRot = true
					u.RotX = pluginFloatArg(um["rotX"], 0)
					u.RotY = pluginFloatArg(um["rotY"], u.RotY)
					u.RotZ = pluginFloatArg(um["rotZ"], 0)
				}
				if _, has := um["scale"]; has {
					u.HasScale = true
					u.Scale = parseScene3DVec3Arg(um["scale"])
				}
				if rawCol, ok := um["color"].([]any); ok && len(rawCol) >= 4 {
					u.HasColor = true
					u.Color = [4]float32{
						float32(pluginFloatArg(rawCol[0], 1)),
						float32(pluginFloatArg(rawCol[1], 1)),
						float32(pluginFloatArg(rawCol[2], 1)),
						float32(pluginFloatArg(rawCol[3], 1)),
					}
				}
				updates = append(updates, u)
			}
			bridge.scene3d.SetNodeTransforms(updates)
			return map[string]any{"ok": true}, nil

		case "scene3d.setTextureBudget":
			if bridge == nil || bridge.scene3d == nil {
				return map[string]any{"ok": false}, nil
			}
			maxTex := int(pluginFloatArg(args["maxTextures"], 96))
			maxBytes := int64(pluginFloatArg(args["maxBytes"], 0))
			if maxBytes <= 0 {
				if maxMB := pluginFloatArg(args["maxMB"], 0); maxMB > 0 {
					maxBytes = int64(maxMB * 1024 * 1024)
				}
			}
			bridge.scene3d.SetTextureBudgetBytes(maxTex, maxBytes)
			return map[string]any{"ok": true}, nil

		case "scene3d.preloadTextures":
			if bridge == nil || bridge.scene3d == nil {
				return map[string]any{"queued": 0}, nil
			}
			ensureScene3DItemTextureLoader(bridge, host)
			kind := strings.TrimSpace(pluginStringArg(args["kind"]))
			if kind == "" {
				kind = "thumbnail"
			}
			var ids []string
			if rawIDs, ok := args["itemIds"].([]any); ok {
				ids = make([]string, 0, len(rawIDs))
				for _, raw := range rawIDs {
					if id, ok := raw.(string); ok {
						id = strings.TrimSpace(id)
						if id != "" {
							ids = append(ids, id)
						}
					}
				}
			}
			queued := bridge.scene3d.PreloadItemTextures(ids, kind)
			return map[string]any{"queued": queued}, nil

		case "scene3d.evictTextures":
			if bridge != nil && bridge.scene3d != nil {
				bridge.scene3d.EvictTextures(true)
			}
			return map[string]any{"ok": true}, nil

		case "scene3d.textureStats":
			if bridge == nil || bridge.scene3d == nil {
				return Scene3DTextureStats{}, nil
			}
			return bridge.scene3d.TextureStats(), nil

		case "scene3d.setAtmosphere":
			if bridge == nil || bridge.scene3d == nil {
				return map[string]any{"ok": false}, nil
			}
			fog := parseScene3DVec3Arg(args["fogColor"])
			sconce := parseScene3DVec3Arg(args["sconceColor"])
			bridge.scene3d.SetAtmosphere(scene3DAtmosphere{
				FogColor:        [3]float32{float32(fog[0]), float32(fog[1]), float32(fog[2])},
				FogDensity:      float32(pluginFloatArg(args["fogDensity"], 0)),
				FogStart:        float32(pluginFloatArg(args["fogStart"], 8.0)),
				LightSpacing:    float32(pluginFloatArg(args["lightSpacing"], 0)),
				LightPhase:      float32(pluginFloatArg(args["lightPhase"], 0)),
				LightIntensity:  float32(pluginFloatArg(args["lightIntensity"], 0)),
				LightHeight:     float32(pluginFloatArg(args["lightHeight"], 4.4)),
				SconceColor:     [3]float32{float32(sconce[0]), float32(sconce[1]), float32(sconce[2])},
				SconceIntensity: float32(pluginFloatArg(args["sconceIntensity"], 0)),
				SconceSpacing:   float32(pluginFloatArg(args["sconceSpacing"], 0)),
				SconcePhase:     float32(pluginFloatArg(args["sconcePhase"], 0)),
				HalfW:           float32(pluginFloatArg(args["halfWidth"], 3.4)),
				PortalFX:        float32(pluginFloatArg(args["portalFX"], 0)),
			})
			return map[string]any{"ok": true}, nil

		case "input.setRawKeys":
			if setRawKeys != nil {
				enabled, _ := args["enabled"].(bool)
				setRawKeys(enabled)
			}
			return map[string]any{"ok": true}, nil

		case "input.lockPointer":
			if lockPointer != nil {
				lockPointer()
			}
			return map[string]any{"ok": true}, nil

		case "input.unlockPointer":
			if unlockPointer != nil {
				unlockPointer()
			}
			return map[string]any{"ok": true}, nil

		case "frame.setContinuous":
			if bridge != nil && bridge.scene3d != nil {
				enabled, _ := args["enabled"].(bool)
				bridge.scene3d.SetContinuous(enabled)
			}
			return map[string]any{"ok": true}, nil

		case "ai.chatAsync", "ai.generateImageAsync", "ai.generateVideoAsync":
			if pl == nil || !pl.Manifest.Permissions.AI {
				return nil, errors.New("ai permission not granted")
			}
			if host == nil || host.svc == nil {
				return nil, errors.New("AI service unavailable")
			}
			rawArgs, err := json.Marshal(args)
			if err != nil {
				return nil, err
			}
			jobID := fmt.Sprintf("ai_%d", aiJobSeq.Add(1))
			kind := "chat"
			if method == "ai.generateImageAsync" {
				kind = "image"
			} else if method == "ai.generateVideoAsync" {
				kind = "video"
			}
			canWriteAssets := slices.Contains(pl.Manifest.Permissions.Assets, "write")
			go func() {
				var res any
				var callErr error
				switch kind {
				case "chat":
					var req core.AIChatRequest
					if err := json.Unmarshal(rawArgs, &req); err != nil {
						callErr = err
					} else {
						res, callErr = host.svc.AIChat(sessionCtx, req)
					}
				case "image":
					var req core.AIProviderImageRequest
					if err := json.Unmarshal(rawArgs, &req); err != nil {
						callErr = err
					} else if req.SaveToLibrary && !canWriteAssets {
						callErr = errors.New("asset write permission denied for saveToLibrary")
					} else {
						res, callErr = host.svc.AIGenerateImageViaProvider(sessionCtx, req)
					}
				case "video":
					var req core.AIProviderVideoRequest
					if err := json.Unmarshal(rawArgs, &req); err != nil {
						callErr = err
					} else if req.SaveToLibrary && !canWriteAssets {
						callErr = errors.New("asset write permission denied for saveToLibrary")
					} else {
						res, callErr = host.svc.AIGenerateVideoViaProvider(sessionCtx, req)
					}
				}
				if sessionCtx.Err() != nil || dispatch == nil {
					return
				}
				ev := map[string]any{
					"type":  "aiJobCompleted",
					"jobId": jobID,
					"kind":  kind,
					"ok":    callErr == nil,
				}
				if callErr != nil {
					ev["error"] = callErr.Error()
				} else {
					var resMap any
					if b, err := json.Marshal(res); err == nil {
						_ = json.Unmarshal(b, &resMap)
					}
					ev["result"] = resMap
				}
				dispatch(ev)
			}()
			return map[string]any{"jobId": jobID, "kind": kind}, nil
		}
		return nil, fmt.Errorf("unknown native wasm host_call method %q", method)
	}
}

func ensureScene3DItemTextureLoader(bridge *pluginGPUBridge, host *Host) {
	if bridge == nil || bridge.scene3d == nil {
		return
	}
	bridge.scene3d.SetItemTextureLoader(func(itemID, kind string) *image.RGBA {
		if host == nil || host.svc == nil {
			return nil
		}
		it, err := host.svc.GetItem(itemID)
		if err != nil || it == nil {
			return nil
		}
		imgPath := ItemImagePath(*it)
		maxEdge := 1024
		if kind == "thumbnail" {
			maxEdge = 512
			if it.HasThumbnail && it.ItemPath != "" {
				if tp := core.ResolveThumbnailPath(it.ItemPath); tp != "" {
					imgPath = tp
				}
			}
		}
		return decodeCappedRGBA(imgPath, maxEdge)
	})
}

func parseScene3DVec3Arg(raw any) [3]float64 {
	var out [3]float64
	if arr, ok := raw.([]any); ok {
		for i := 0; i < 3 && i < len(arr); i++ {
			out[i] = pluginFloatArg(arr[i], 0)
		}
	}
	return out
}

func pluginStringArg(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func pluginFloatArg(v any, fallback float64) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int64:
		return float64(n)
	default:
		return fallback
	}
}
