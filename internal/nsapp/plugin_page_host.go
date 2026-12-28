package nsapp

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"bowerbird/core"
	"bowerbird/internal/plugin"
	appui "bowerbird/pkg/ui"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/eventloop"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/ui"
)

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

func renderPluginPageSidebar(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		slot := ws.PluginPageUI()
		if slot == nil || slot.Host == nil {
			return nil
		}
		return nsgocore.View{
			TestID: "plugin-page-sidebar",
			Style: ui.FillRest.Merge(nsgocore.Style{
				Direction:  nsgocore.Column,
				Background: appui.SidebarChrome(cx),
			}),
			Children: []nsgocore.Node{
				slot.Host.RenderSidebar(cx),
			},
		}
	})
}

func renderPluginWorkspacePage(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	nav := ws.nav.Get()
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
				ui.Text("Plugin is disabled or not installed", 13, ui.Medium, colors.Muted),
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
				ui.Text("Plugin page entry not found", 13, ui.Medium, colors.Muted),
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

	if entry.GPU {
		ensureStylusMonitor()
		bridge = newPluginGPUBridge(cx, nil, postUI, item)
		uiHost = bridge.uiHost
	} else {
		uiHost = newPluginUIHost(cx, postUI, func(actionID string, value any) {
			dispatchAny(map[string]any{
				"type":     "action",
				"actionId": actionID,
				"value":    value,
			})
		})
	}
	uiHost.setWorkspace(host, ws)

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

	if host != nil && host.pluginHost != nil && pl != nil {
		if plugin.IsWasmEntry(pl, entry.NativeEntry) {
			wsess, err := host.pluginHost.StartWasmNativeSession(plugin.WasmNativeSessionOptions{
				Plugin:        pl,
				Entry:         entry.NativeEntry,
				Item:          item,
				ExtraHostCall: makeWasmExtraHostCall(host, ws, uiHost, bridge, shortcutToken),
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
				cx.Cleanup(func() {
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
						"canvas":    makePluginCanvasBinding(rt, loop, host, ws),
						"shortcuts": makePluginShortcutsBinding(rt, loop, ws, shortcutToken),
						"preview":   makePluginPreviewBinding(rt, loop, host, ws),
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
			TestID: testID + "-gpu-wrap",
			OnLayout: func(bounds nsgocore.Bounds) {
				bridge.setLogicalSize(float64(bounds.Size.Width), float64(bounds.Size.Height))
			},
			Style: nsgocore.Style{
				Position: nsgocore.Absolute,
				Left:     nsgocore.Pt(0),
				Top:      nsgocore.Pt(0),
				Right:    nsgocore.Pt(0),
				Bottom:   nsgocore.Pt(0),
			},
			OnMouseDown: func(e nsgocore.MouseButtonEvent) {
				st := currentStylusSnapshot()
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
				st := currentStylusSnapshot()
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
				st := currentStylusSnapshot()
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
			OnWheel: func(e nsgocore.WheelEvent) {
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
			Children: []nsgocore.Node{
				gpu.View(cx, gpu.ViewProps{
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
		if uiHost.HasContent() || bridge != nil {
			return nil
		}
		msg := strings.TrimSpace(statusText.Get())
		if msg == "" {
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
			},
			Children: []nsgocore.Node{
				ui.Text(msg, 13, ui.Medium, colors.Muted),
			},
		}
	}))

	return nsgocore.View{
		TestID: testID,
		Style: ui.FillRest.Merge(nsgocore.Style{
			Position:   nsgocore.Relative,
			Background: colors.Background(),
		}),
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

func makeWasmExtraHostCall(host *Host, ws *Workspace, uiHost *pluginUIHost, bridge *pluginGPUBridge, shortcutToken uint64) func(method string, args map[string]any) (any, error) {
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

	return func(method string, args map[string]any) (any, error) {
		switch method {
		case "ui.render":
			if uiHost == nil {
				return nil, errors.New("ui host unavailable")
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
					if it, ok := ws.CanvasItemByID(itemID); ok {
						ws.activeItem.Set(&it)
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
			return ws != nil && ws.previewOpen != nil && ws.previewOpen.GetUntracked(), nil

		case "preview.activeItemId":
			if ws != nil && ws.activeItem != nil {
				if it := ws.activeItem.GetUntracked(); it != nil {
					return it.ID, nil
				}
			}
			return "", nil

		case "gpu.setCanvas2D":
			if bridge == nil {
				return nil, errors.New("gpu bridge unavailable")
			}
			scene := parsePluginCanvas2DScene(args)
			bridge.mu.Lock()
			bridge.canvas2D = scene
			bridge.stage = nil
			bridge.commands = nil
			bridge.dirty = true
			bridge.mu.Unlock()
			return map[string]any{"ok": true}, nil
		}
		return nil, fmt.Errorf("unknown native wasm host_call method %q", method)
	}
}
