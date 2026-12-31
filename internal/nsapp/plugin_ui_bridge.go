package nsapp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"bowerbird/core"
	"bowerbird/internal/plugin"
	"bowerbird/pkg/preview"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	"github.com/MoeForge/moejs"
	"github.com/nsgo-dev/nsgo/audio"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type pluginUIOption struct {
	Value string
	Label string
}

type pluginCameraState struct {
	X         float64
	Y         float64
	Zoom      float64
	ViewportW float64
	ViewportH float64
}

type pluginUINode struct {
	Type            string
	TestID          string
	Title           string
	Text            string
	Subtext         string
	PlayLabel       string
	PauseLabel      string
	Icon            string
	ActionIcon      string
	Count           string
	ActionID        string
	ContextActionID string
	Bind            string
	NodeID          string
	Seed            string
	RefItemID       string
	NodeW           float64
	NodeH           float64
	Clip            bool
	Controls        bool
	HasControls     bool
	Placeholder     string
	TextValue       string
	HasTextVal      bool
	Src             string
	Fit             string
	Color           string
	Background      string
	BorderColor     string
	PointerEvents   string
	Checked         bool
	Disabled        bool
	Active          bool
	Wrap            bool
	Selectable      bool
	Align           string
	Position        string
	Anchor          string
	X               float64
	Y               float64
	WorldX          float64
	WorldY          float64
	WorldW          float64
	WorldH          float64
	OffsetX         float64
	OffsetY         float64
	MinZoom         float64
	HasWorldPos     bool
	ClampViewport   bool
	ZIndex          int
	Size            float64
	Width           float64
	Height          float64
	MinWidth        float64
	MaxWidth        float64
	MaxHeight       float64
	FlexGrow        float64
	Radius          float64
	Gap             float64
	Padding         float64
	FontSize        float64
	Weight          string
	Tone            string
	Variant         string
	Value           float64
	Min             float64
	Max             float64
	Options         []pluginUIOption
	Children        []pluginUINode
}

type pluginUIHost struct {
	cx               *nsgocore.Scope
	host             *Host
	ws               *Workspace
	ctrl             *preview.Controller
	rootSig          *nsgocore.Signal[*pluginUINode]
	stageSig         *nsgocore.Signal[*pluginUINode]
	sidebarSig       *nsgocore.Signal[*pluginUINode]
	inspectorSig     *nsgocore.Signal[*pluginUINode]
	headerContentSig *nsgocore.Signal[*pluginUINode]
	headerActionsSig *nsgocore.Signal[*pluginUINode]
	cameraSig        *nsgocore.Signal[pluginCameraState]
	camMu            sync.Mutex
	camLatest        pluginCameraState
	camHasLatest     bool
	camPending       atomic.Bool
	nodeRectsMu      sync.RWMutex
	nodeRects        map[string][4]float64
	nodeRectsRev     *nsgocore.Signal[uint64]
	nodeRectsSeq     atomic.Uint64
	nodeRectsPending atomic.Bool
	imageVer         *nsgocore.Signal[uint64]
	postUI           func(func())
	onAct            func(actionID string, value any)
	pluginHost       *plugin.Host
	pluginID         string
	persistRules     []string
	persistMu        sync.Mutex
	restoredRules    map[string]bool

	imagesMu   sync.RWMutex
	images     map[string]nsgocore.ImageSource
	nextImgVer atomic.Uint64

	inputsMu    sync.Mutex
	inputSigs   map[string]*nsgocore.Signal[string]
	inputSynced map[string]string

	rippleMu     sync.Mutex
	rippleStarts map[string]time.Time
}

func (u *pluginUIHost) setWorkspace(host *Host, ws *Workspace) {
	if u == nil {
		return
	}
	u.host = host
	u.ws = ws
}

type persistedUIAction struct {
	ActionID string `json:"actionId"`
	Value    any    `json:"value,omitempty"`
}

func (u *pluginUIHost) setPersist(ph *plugin.Host, pl *plugin.Plugin) {
	if u == nil || ph == nil || pl == nil || len(pl.Manifest.UI.PersistActions) == 0 {
		return
	}
	rules := make([]string, len(pl.Manifest.UI.PersistActions))
	copy(rules, pl.Manifest.UI.PersistActions)
	u.persistMu.Lock()
	u.pluginHost = ph
	u.pluginID = pl.Manifest.ID
	u.persistRules = rules
	if u.restoredRules == nil {
		u.restoredRules = make(map[string]bool, len(rules))
	}
	u.persistMu.Unlock()
}

func (u *pluginUIHost) matchPersistRule(actionID string) (string, bool) {
	if u == nil || actionID == "" {
		return "", false
	}
	u.persistMu.Lock()
	rules := u.persistRules
	u.persistMu.Unlock()
	for _, rule := range rules {
		if strings.HasSuffix(rule, ":") {
			if strings.HasPrefix(actionID, rule) && len(actionID) > len(rule) {
				return rule, true
			}
		} else if actionID == rule {
			return rule, true
		}
	}
	return "", false
}

func (u *pluginUIHost) emitAction(actionID string, value any) {
	if u == nil || actionID == "" {
		return
	}
	if rule, ok := u.matchPersistRule(actionID); ok {
		u.persistMu.Lock()
		ph := u.pluginHost
		pid := u.pluginID
		if u.restoredRules == nil {
			u.restoredRules = make(map[string]bool)
		}
		u.restoredRules[rule] = true
		u.persistMu.Unlock()
		if ph != nil && pid != "" {
			if raw, err := json.Marshal(persistedUIAction{ActionID: actionID, Value: value}); err == nil {
				_ = ph.StorageSet(pid, "ui:"+rule, string(raw), nil)
			}
		}
	}
	if u.onAct != nil {
		u.onAct(actionID, value)
	}
}

func (u *pluginUIHost) setRoot(node *pluginUINode) {
	if u == nil {
		return
	}
	u.postUI(func() {
		u.rootSig.Set(node)
	})
	if node != nil {
		u.restorePersistedUIActions(*node)
	}
}

func (u *pluginUIHost) setSidebar(node *pluginUINode) {
	if u == nil {
		return
	}
	u.postUI(func() {
		u.sidebarSig.Set(node)
	})
	if node != nil {
		u.restorePersistedUIActions(*node)
	}
}

func (u *pluginUIHost) setInspector(node *pluginUINode) {
	if u == nil {
		return
	}
	u.postUI(func() {
		u.inspectorSig.Set(node)
	})
	if node != nil {
		u.restorePersistedUIActions(*node)
	}
}

func (u *pluginUIHost) setHeader(content, actions *pluginUINode) {
	if u == nil {
		return
	}
	u.postUI(func() {
		u.headerContentSig.Set(content)
		u.headerActionsSig.Set(actions)
	})
	if content != nil {
		u.restorePersistedUIActions(*content)
	}
	if actions != nil {
		u.restorePersistedUIActions(*actions)
	}
}

func collectPluginUINodes(root pluginUINode, out *[]pluginUINode) {
	*out = append(*out, root)
	for _, ch := range root.Children {
		collectPluginUINodes(ch, out)
	}
}

func (u *pluginUIHost) restorePersistedUIActions(root pluginUINode) {
	if u == nil || u.onAct == nil {
		return
	}
	u.persistMu.Lock()
	ph := u.pluginHost
	pid := u.pluginID
	rules := u.persistRules
	u.persistMu.Unlock()
	if ph == nil || pid == "" || len(rules) == 0 {
		return
	}
	var nodes []pluginUINode
	collectPluginUINodes(root, &nodes)
	if len(nodes) == 0 {
		return
	}
	var toDispatch []persistedUIAction
	for _, rule := range rules {
		u.persistMu.Lock()
		done := u.restoredRules[rule]
		u.persistMu.Unlock()
		if done {
			continue
		}
		if strings.HasSuffix(rule, ":") {
			var group []pluginUINode
			for _, n := range nodes {
				if strings.HasPrefix(n.ActionID, rule) && len(n.ActionID) > len(rule) {
					switch strings.ToLower(strings.TrimSpace(n.Type)) {
					case "button", "navitem", "iconbutton", "card", "swatch":
						group = append(group, n)
					}
				}
			}
			if len(group) == 0 {
				continue
			}
			raw, ok, err := ph.StorageGet(pid, "ui:"+rule)
			u.persistMu.Lock()
			u.restoredRules[rule] = true
			u.persistMu.Unlock()
			if err != nil || !ok || raw == "" {
				continue
			}
			var saved persistedUIAction
			if err := json.Unmarshal([]byte(raw), &saved); err != nil || saved.ActionID == "" {
				continue
			}
			for _, n := range group {
				if n.ActionID != saved.ActionID {
					continue
				}
				if !n.Active && !strings.EqualFold(strings.TrimSpace(n.Variant), "primary") {
					val := saved.Value
					if strings.EqualFold(strings.TrimSpace(n.Type), "swatch") && val == nil {
						val = n.Color
					}
					toDispatch = append(toDispatch, persistedUIAction{ActionID: n.ActionID, Value: val})
				}
				break
			}
			continue
		}
		var target *pluginUINode
		for i := range nodes {
			if nodes[i].ActionID == rule {
				target = &nodes[i]
				break
			}
		}
		if target == nil {
			continue
		}
		nodeType := strings.ToLower(strings.TrimSpace(target.Type))
		if nodeType == "select" && len(target.Options) == 0 {
			continue
		}
		raw, ok, err := ph.StorageGet(pid, "ui:"+rule)
		u.persistMu.Lock()
		u.restoredRules[rule] = true
		u.persistMu.Unlock()
		if err != nil || !ok || raw == "" {
			continue
		}
		var saved persistedUIAction
		if err := json.Unmarshal([]byte(raw), &saved); err != nil {
			continue
		}
		switch nodeType {
		case "select":
			sv, ok := saved.Value.(string)
			if !ok || sv == target.TextValue {
				continue
			}
			valid := false
			for _, opt := range target.Options {
				if opt.Value == sv {
					valid = true
					break
				}
			}
			if valid {
				toDispatch = append(toDispatch, persistedUIAction{ActionID: target.ActionID, Value: sv})
			}
		case "toggle":
			bv, ok := saved.Value.(bool)
			if !ok || bv == target.Checked {
				continue
			}
			toDispatch = append(toDispatch, persistedUIAction{ActionID: target.ActionID, Value: bv})
		case "input", "textarea":
			sv, ok := saved.Value.(string)
			if !ok || sv == target.TextValue {
				continue
			}
			toDispatch = append(toDispatch, persistedUIAction{ActionID: target.ActionID, Value: sv})
		case "swatch":
			if !target.Active {
				val := saved.Value
				if val == nil {
					val = target.Color
				}
				toDispatch = append(toDispatch, persistedUIAction{ActionID: target.ActionID, Value: val})
			}
		}
	}
	for _, act := range toDispatch {
		u.onAct(act.ActionID, act.Value)
	}
}

func (u *pluginUIHost) updateCamera(x, y, zoom, vw, vh float64) {
	if u == nil || u.cameraSig == nil {
		return
	}
	if zoom <= 0 {
		zoom = 1
	}
	next := pluginCameraState{X: x, Y: y, Zoom: zoom, ViewportW: vw, ViewportH: vh}
	u.camMu.Lock()
	if u.camHasLatest && u.camLatest == next {
		u.camMu.Unlock()
		return
	}
	u.camLatest = next
	u.camHasLatest = true
	u.camMu.Unlock()
	if u.camPending.CompareAndSwap(false, true) {
		u.postUI(func() {
			u.camPending.Store(false)
			u.camMu.Lock()
			cur := u.camLatest
			u.camMu.Unlock()
			u.cameraSig.Set(cur)
		})
	}
}

func (u *pluginUIHost) replaceNodeRects(rects map[string][4]float64) {
	if u == nil || u.nodeRectsRev == nil {
		return
	}
	u.nodeRectsMu.Lock()
	u.nodeRects = rects
	u.nodeRectsMu.Unlock()
	u.bumpNodeRectsCoalesced()
}

func (u *pluginUIHost) updateNodeRects(delta map[string][4]float64) {
	if u == nil || u.nodeRectsRev == nil || len(delta) == 0 {
		return
	}
	u.nodeRectsMu.Lock()
	if u.nodeRects == nil {
		u.nodeRects = make(map[string][4]float64, len(delta))
	}
	for id, r := range delta {
		u.nodeRects[id] = r
	}
	u.nodeRectsMu.Unlock()
	u.bumpNodeRectsCoalesced()
}

func (u *pluginUIHost) bumpNodeRectsCoalesced() {
	if u.nodeRectsPending.CompareAndSwap(false, true) {
		u.postUI(func() {
			u.nodeRectsPending.Store(false)
			u.nodeRectsRev.Set(u.nodeRectsSeq.Add(1))
		})
	}
}

func (u *pluginUIHost) getNodeRect(id string) ([4]float64, bool) {
	if u == nil || id == "" {
		return [4]float64{}, false
	}
	u.nodeRectsMu.RLock()
	r, ok := u.nodeRects[id]
	u.nodeRectsMu.RUnlock()
	return r, ok
}

func (u *pluginUIHost) panelTransition() nsgocore.Transition {
	if u != nil && u.ws != nil {
		if u.ws.MotionMode() == appui.MotionReduced {
			return nsgocore.Transition{}
		}
		if u.ws.prefs != nil && !u.ws.prefs.GetUntracked().EnableTransitions {
			return nsgocore.Transition{}
		}
	}
	return nsgocore.Transition{
		Duration: 180 * time.Millisecond,
		Easing:   nsgocore.EaseOut,
	}
}

func newPluginUIHost(cx *nsgocore.Scope, postUI func(func()), onAct func(actionID string, value any)) *pluginUIHost {
	if postUI == nil {
		postUI = func(fn func()) {
			if fn != nil {
				fn()
			}
		}
	}
	return &pluginUIHost{
		cx:               cx,
		rootSig:          nsgocore.NewSignalFunc[*pluginUINode](cx, nil, nil),
		stageSig:         nsgocore.NewSignalFunc[*pluginUINode](cx, nil, nil),
		sidebarSig:       nsgocore.NewSignalFunc[*pluginUINode](cx, nil, nil),
		inspectorSig:     nsgocore.NewSignalFunc[*pluginUINode](cx, nil, nil),
		headerContentSig: nsgocore.NewSignalFunc[*pluginUINode](cx, nil, nil),
		headerActionsSig: nsgocore.NewSignalFunc[*pluginUINode](cx, nil, nil),
		cameraSig:        nsgocore.NewSignal(cx, pluginCameraState{Zoom: 1, ViewportW: 1100, ViewportH: 720}),
		nodeRects:        make(map[string][4]float64),
		nodeRectsRev:     nsgocore.NewSignal(cx, uint64(0)),
		imageVer:         nsgocore.NewSignal(cx, uint64(0)),
		postUI:           postUI,
		onAct:            onAct,
		images:           make(map[string]nsgocore.ImageSource),
		inputSigs:        make(map[string]*nsgocore.Signal[string]),
		inputSynced:      make(map[string]string),
		rippleStarts:     make(map[string]time.Time),
	}
}

func (u *pluginUIHost) installBinding(rt *moejs.Runtime) map[string]any {
	renderFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if len(args) == 0 || args[0].IsNull() || args[0].IsUndefined() {
			u.setRoot(nil)
			return moejs.Undefined(), nil
		}
		raw, err := rt.ToGo(args[0])
		if err != nil {
			return moejs.Undefined(), err
		}
		node, ok := parsePluginUINode(raw)
		if !ok {
			return moejs.Undefined(), errors.New("ui.render requires a valid node object")
		}
		u.setRoot(&node)
		return moejs.Undefined(), nil
	})

	clearFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		u.setRoot(nil)
		return moejs.Undefined(), nil
	})

	renderStageFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if len(args) == 0 || args[0].IsNull() || args[0].IsUndefined() {
			u.postUI(func() {
				u.stageSig.Set(nil)
			})
			return moejs.Undefined(), nil
		}
		raw, err := rt.ToGo(args[0])
		if err != nil {
			return moejs.Undefined(), err
		}
		node, ok := parsePluginUINode(raw)
		if !ok {
			return moejs.Undefined(), errors.New("ui.renderStage requires a valid node object")
		}
		u.postUI(func() {
			u.stageSig.Set(&node)
		})
		return moejs.Undefined(), nil
	})

	clearStageFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		u.postUI(func() {
			u.stageSig.Set(nil)
		})
		return moejs.Undefined(), nil
	})

	renderSidebarFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if len(args) == 0 || args[0].IsNull() || args[0].IsUndefined() {
			u.setSidebar(nil)
			return moejs.Undefined(), nil
		}
		raw, err := rt.ToGo(args[0])
		if err != nil {
			return moejs.Undefined(), err
		}
		node, ok := parsePluginUINode(raw)
		if !ok {
			return moejs.Undefined(), errors.New("ui.renderSidebar requires a valid node object")
		}
		u.setSidebar(&node)
		return moejs.Undefined(), nil
	})

	clearSidebarFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		u.setSidebar(nil)
		return moejs.Undefined(), nil
	})

	renderInspectorFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if len(args) == 0 || args[0].IsNull() || args[0].IsUndefined() {
			u.setInspector(nil)
			return moejs.Undefined(), nil
		}
		raw, err := rt.ToGo(args[0])
		if err != nil {
			return moejs.Undefined(), err
		}
		node, ok := parsePluginUINode(raw)
		if !ok {
			return moejs.Undefined(), errors.New("ui.renderInspector requires a valid node object")
		}
		u.setInspector(&node)
		return moejs.Undefined(), nil
	})

	clearInspectorFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		u.setInspector(nil)
		return moejs.Undefined(), nil
	})

	renderHeaderFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		var contentNode, actionsNode *pluginUINode
		if len(args) > 0 && !args[0].IsNull() && !args[0].IsUndefined() {
			raw, err := rt.ToGo(args[0])
			if err != nil {
				return moejs.Undefined(), err
			}
			if m, ok := raw.(map[string]any); ok {
				if c, has := m["content"]; has {
					if parsed, ok := parsePluginUINode(c); ok {
						contentNode = &parsed
					}
				} else if parsed, ok := parsePluginUINode(m); ok {
					contentNode = &parsed
				}
				if a, has := m["actions"]; has {
					if parsed, ok := parsePluginUINode(a); ok {
						actionsNode = &parsed
					}
				}
			}
		}
		if len(args) > 1 && !args[1].IsNull() && !args[1].IsUndefined() {
			raw, err := rt.ToGo(args[1])
			if err != nil {
				return moejs.Undefined(), err
			}
			if parsed, ok := parsePluginUINode(raw); ok {
				actionsNode = &parsed
			}
		}
		u.setHeader(contentNode, actionsNode)
		return moejs.Undefined(), nil
	})

	clearHeaderFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		u.setHeader(nil, nil)
		return moejs.Undefined(), nil
	})

	setImageFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		id := strings.TrimSpace(moejs.Arg(args, 0).String())
		if id == "" {
			return moejs.Undefined(), errors.New("ui.setImage requires an image id")
		}
		if len(args) < 2 || args[1].IsNull() || args[1].IsUndefined() {
			u.clearImageByID(id)
			return moejs.Undefined(), nil
		}
		var data []byte
		if args[1].IsString() {
			rawStr := strings.TrimSpace(args[1].String())
			if idx := strings.Index(rawStr, ";base64,"); idx >= 0 {
				rawStr = rawStr[idx+len(";base64,"):]
			}
			decoded, err := base64.StdEncoding.DecodeString(rawStr)
			if err != nil {
				return moejs.Undefined(), err
			}
			data = decoded
		} else {
			b, err := extractJSBytes(rt, args[1])
			if err != nil {
				return moejs.Undefined(), err
			}
			data = b
		}
		if len(data) == 0 {
			u.clearImageByID(id)
			return moejs.Undefined(), nil
		}
		rgba, err := decodePluginUIImageBytes(data)
		if err != nil {
			return moejs.Undefined(), err
		}
		ver := u.nextImgVer.Add(1)
		u.imagesMu.Lock()
		u.images[id] = nsgocore.ImageSource{
			Pixels:  rgba,
			Version: ver,
		}
		u.imagesMu.Unlock()
		u.postUI(func() {
			u.imageVer.Set(ver)
		})
		return moejs.Undefined(), nil
	})

	clearImageFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		id := strings.TrimSpace(moejs.Arg(args, 0).String())
		if id != "" {
			u.clearImageByID(id)
		}
		return moejs.Undefined(), nil
	})

	openPickerFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if u.ws == nil || u.ws.resourcePicker == nil {
			return moejs.Undefined(), nil
		}
		var mode, title, pickCtx string
		if len(args) > 0 && !args[0].IsNull() && !args[0].IsUndefined() {
			if raw, err := rt.ToGo(args[0]); err == nil {
				if m, ok := raw.(map[string]any); ok {
					mode = strings.ToLower(strings.TrimSpace(strVal(m["mode"])))
					title = strVal(m["title"])
					pickCtx = strVal(m["context"])
				}
			}
		}
		u.postUI(func() {
			if mode == "window" {
				u.ws.resourcePicker.OpenWindow(u.host, title, pickCtx)
			} else {
				u.ws.resourcePicker.OpenFloating(title, pickCtx)
			}
		})
		return moejs.Undefined(), nil
	})

	togglePickerFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if u.ws == nil || u.ws.resourcePicker == nil {
			return moejs.Undefined(), nil
		}
		var mode, title, pickCtx string
		if len(args) > 0 && !args[0].IsNull() && !args[0].IsUndefined() {
			if raw, err := rt.ToGo(args[0]); err == nil {
				if m, ok := raw.(map[string]any); ok {
					mode = strVal(m["mode"])
					title = strVal(m["title"])
					pickCtx = strVal(m["context"])
				}
			}
		}
		u.postUI(func() {
			u.ws.resourcePicker.Toggle(u.host, mode, title, pickCtx)
		})
		return moejs.Undefined(), nil
	})

	closePickerFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		if u.ws != nil && u.ws.resourcePicker != nil {
			u.postUI(func() { u.ws.resourcePicker.Close(u.host) })
		}
		return moejs.Undefined(), nil
	})

	return map[string]any{
		"render":               renderFn,
		"clear":                clearFn,
		"renderStage":          renderStageFn,
		"clearStage":           clearStageFn,
		"renderSidebar":        renderSidebarFn,
		"clearSidebar":         clearSidebarFn,
		"renderInspector":      renderInspectorFn,
		"clearInspector":       clearInspectorFn,
		"renderHeader":         renderHeaderFn,
		"clearHeader":          clearHeaderFn,
		"setImage":             setImageFn,
		"clearImage":           clearImageFn,
		"openResourcePicker":   openPickerFn,
		"toggleResourcePicker": togglePickerFn,
		"closeResourcePicker":  closePickerFn,
	}
}

func (u *pluginUIHost) clearImageByID(id string) {
	u.imagesMu.Lock()
	delete(u.images, id)
	u.imagesMu.Unlock()
	ver := u.nextImgVer.Add(1)
	u.postUI(func() {
		u.imageVer.Set(ver)
	})
}

func extractJSBytes(rt *moejs.Runtime, v moejs.Value) ([]byte, error) {
	raw, err := rt.ToGo(v)
	if err != nil {
		return nil, err
	}
	switch b := raw.(type) {
	case []byte:
		return b, nil
	case string:
		return []byte(b), nil
	default:
		return nil, errors.New("expected binary bytes")
	}
}

func decodePluginUIImageBytes(data []byte) (*image.RGBA, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	rgba := imageToRGBA(img)
	if rgba == nil {
		return nil, errors.New("decoded image is nil")
	}
	return rgba, nil
}

func (u *pluginUIHost) HasContent() bool {
	if u == nil || u.rootSig == nil {
		return false
	}
	return u.rootSig.Get() != nil
}

func (u *pluginUIHost) Title(fallback string) string {
	if u == nil || u.rootSig == nil {
		return fallback
	}
	root := u.rootSig.Get()
	if root == nil {
		return fallback
	}
	if t := strings.TrimSpace(root.Title); t != "" {
		return t
	}
	return fallback
}

func (u *pluginUIHost) Render(cx *nsgocore.Scope) nsgocore.Node {
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		root := u.rootSig.Get()
		if root == nil {
			return nil
		}
		return u.renderNode(cx, *root, false)
	})
}

func (u *pluginUIHost) RenderEmbedded(cx *nsgocore.Scope) nsgocore.Node {
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		root := u.rootSig.Get()
		if root == nil {
			return nil
		}
		return u.renderNode(cx, *root, true)
	})
}

func (u *pluginUIHost) RenderWindow(cx *nsgocore.Scope) nsgocore.Node {
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		root := u.rootSig.Get()
		if root == nil {
			return nil
		}
		return u.renderNode(cx, *root, false)
	})
}

func (u *pluginUIHost) HasStage() bool {
	if u == nil || u.stageSig == nil {
		return false
	}
	return u.stageSig.Get() != nil
}

func (u *pluginUIHost) RenderStage(cx *nsgocore.Scope) nsgocore.Node {
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		root := u.stageSig.Get()
		if root == nil {
			return nil
		}
		return u.renderNode(cx, *root, false)
	})
}

func (u *pluginUIHost) HasSidebar() bool {
	if u == nil || u.sidebarSig == nil {
		return false
	}
	return u.sidebarSig.Get() != nil
}

func (u *pluginUIHost) RenderSidebar(cx *nsgocore.Scope) nsgocore.Node {
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		root := u.sidebarSig.Get()
		if root == nil {
			return nil
		}
		return u.renderNode(cx, *root, true)
	})
}

func (u *pluginUIHost) HasInspector() bool {
	if u == nil || u.inspectorSig == nil {
		return false
	}
	return u.inspectorSig.Get() != nil
}

func (u *pluginUIHost) RenderInspector(cx *nsgocore.Scope) nsgocore.Node {
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		root := u.inspectorSig.Get()
		if root == nil {
			return nil
		}
		return u.renderNode(cx, *root, true)
	})
}

func (u *pluginUIHost) HasHeaderContent() bool {
	if u == nil || u.headerContentSig == nil {
		return false
	}
	return u.headerContentSig.Get() != nil
}

func stripHeaderIcons(n pluginUINode) (pluginUINode, bool) {
	if strings.EqualFold(n.Type, "icon") {
		return pluginUINode{}, false
	}
	if len(n.Children) > 0 {
		out := make([]pluginUINode, 0, len(n.Children))
		for _, ch := range n.Children {
			if cleaned, ok := stripHeaderIcons(ch); ok {
				out = append(out, cleaned)
			}
		}
		n.Children = out
	}
	return n, true
}

func (u *pluginUIHost) RenderHeaderContent(cx *nsgocore.Scope) nsgocore.Node {
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		root := u.headerContentSig.Get()
		if root == nil {
			return nil
		}
		cleaned, ok := stripHeaderIcons(*root)
		if !ok {
			return nil
		}
		return nsgocore.View{
			Style: nsgocore.Style{
				Direction:  nsgocore.Row,
				AlignItems: nsgocore.AlignCenter,
				Height:     nsgocore.Pt(34),
				FlexGrow:   1,
			},
			Children: []nsgocore.Node{u.renderNode(cx, cleaned, true)},
		}
	})
}

func (u *pluginUIHost) HasHeaderActions() bool {
	if u == nil || u.headerActionsSig == nil {
		return false
	}
	return u.headerActionsSig.Get() != nil
}

func (u *pluginUIHost) RenderHeaderActions(cx *nsgocore.Scope) nsgocore.Node {
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		root := u.headerActionsSig.Get()
		if root == nil {
			return nil
		}
		return u.renderNode(cx, *root, true)
	})
}

func (u *pluginUIHost) ensureInputSignal(actionID string, initial string, hasInitial bool) *nsgocore.Signal[string] {
	u.inputsMu.Lock()
	defer u.inputsMu.Unlock()
	sig, ok := u.inputSigs[actionID]
	if !ok {
		sig = nsgocore.NewSignal(u.cx, initial)
		u.inputSigs[actionID] = sig
		u.inputSynced[actionID] = initial
		return sig
	}
	if hasInitial && u.inputSynced[actionID] != initial {
		u.inputSynced[actionID] = initial
		sig.Set(initial)
	}
	return sig
}

func applyBoxSizing(st *nsgocore.Style, n pluginUINode) {
	if n.Width > 0 {
		st.Width = nsgocore.Pt(nsgocore.Points(n.Width))
	}
	if n.Height > 0 {
		st.Height = nsgocore.Pt(nsgocore.Points(n.Height))
	}
	if n.MinWidth > 0 {
		st.MinWidth = nsgocore.Pt(nsgocore.Points(n.MinWidth))
	}
	if n.MaxWidth > 0 {
		st.MaxWidth = nsgocore.Pt(nsgocore.Points(n.MaxWidth))
	}
	if n.MaxHeight > 0 {
		st.MaxHeight = nsgocore.Pt(nsgocore.Points(n.MaxHeight))
	}
	if n.FlexGrow > 0 {
		st.FlexGrow = float32(n.FlexGrow)
	}
}

func parsePluginHexColor(hexStr string, opacity float64) nsgocore.Color {
	s := strings.TrimPrefix(strings.TrimSpace(hexStr), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if opacity <= 0 {
		opacity = 1
	}
	if len(s) == 8 {
		v, err := strconv.ParseUint(s, 16, 32)
		if err == nil {
			rgb := uint32(v >> 8)
			a := (float64(v&0xff) / 255.0) * opacity
			return nsgocore.RGBA(rgb, float32(a))
		}
	}
	if len(s) == 6 {
		v, err := strconv.ParseUint(s, 16, 32)
		if err == nil {
			return nsgocore.RGBA(uint32(v), float32(opacity))
		}
	}
	return nsgocore.Transparent
}

func (u *pluginUIHost) renderNode(cx *nsgocore.Scope, n pluginUINode, embedded bool) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	switch strings.ToLower(strings.TrimSpace(n.Type)) {
	case "window", "root":
		pad := n.Padding
		if pad <= 0 {
			pad = 16
		}
		gap := n.Gap
		if gap <= 0 {
			gap = 12
		}
		return nsgocore.View{
			TestID: "plugin-native-ui-window",
			Style: ui.FillRest.Merge(nsgocore.Style{
				Direction:  nsgocore.Column,
				Gap:        nsgocore.Points(gap),
				Padding:    nsgocore.All(nsgocore.Points(pad)),
				Background: colors.Background(),
			}),
			Children: u.renderChildren(cx, n.Children, false),
		}

	case "panel":
		gap := n.Gap
		if gap <= 0 {
			gap = 8
		}
		if embedded {
			pad := n.Padding
			if pad > 0 && len(n.Children) > 0 && strings.EqualFold(strings.TrimSpace(n.Children[0].Type), "sidebarheader") {
				headerNode := u.renderNode(cx, n.Children[0], true)
				children := []nsgocore.Node{headerNode}
				if len(n.Children) > 1 {
					children = append(children, nsgocore.View{
						TestID: "plugin-native-ui-panel-body",
						Style: nsgocore.Style{
							Direction: nsgocore.Column,
							Width:     nsgocore.Pct(100),
							Gap:       nsgocore.Points(gap),
							Padding:   nsgocore.All(nsgocore.Points(pad)),
						},
						Children: u.renderChildren(cx, n.Children[1:], true),
					})
				}
				return nsgocore.View{
					TestID: "plugin-native-ui-panel",
					Style: nsgocore.Style{
						Direction: nsgocore.Column,
						Width:     nsgocore.Pct(100),
					},
					Children: children,
				}
			}
			style := nsgocore.Style{
				Direction: nsgocore.Column,
				Width:     nsgocore.Pct(100),
				Gap:       nsgocore.Points(gap),
			}
			if pad > 0 {
				style.Padding = nsgocore.All(nsgocore.Points(pad))
			}
			return nsgocore.View{
				TestID:   "plugin-native-ui-panel",
				Style:    style,
				Children: u.renderChildren(cx, n.Children, true),
			}
		}
		pos := strings.ToLower(strings.TrimSpace(n.Position))
		pad := n.Padding
		if pad <= 0 {
			pad = 10
		}
		radius := n.Radius
		if radius <= 0 {
			radius = 12
		}
		if pos == "left-center" || pos == "right-center" {
			capsule := nsgocore.Style{
				Direction:     nsgocore.Column,
				AlignItems:    nsgocore.AlignCenter,
				Gap:           nsgocore.Points(gap),
				Padding:       nsgocore.All(nsgocore.Points(pad)),
				CornerRadius:  nsgocore.Points(radius),
				Background:    colors.Surface(),
				BorderWidth:   1,
				BorderColor:   colors.Border(),
				PointerEvents: nsgocore.PointerEventsAuto,
			}
			applyBoxSizing(&capsule, n)
			anchor := nsgocore.Style{
				Position:       nsgocore.Absolute,
				Top:            nsgocore.Pt(0),
				Bottom:         nsgocore.Pt(0),
				Direction:      nsgocore.Column,
				JustifyContent: nsgocore.JustifyCenter,
				PointerEvents:  nsgocore.PointerEventsBoxNone,
				ZIndex:         22,
			}
			var anchorStyleFunc func() nsgocore.Style
			if pos == "left-center" {
				anchor.Left = nsgocore.Pt(16)
				if u.ws != nil && u.ws.prefs != nil {
					ws := u.ws
					anchorStyleFunc = func() nsgocore.Style {
						p := ws.prefs.Get()
						tr := u.panelTransition()
						if p.SidebarOpen {
							w := p.SidebarWidth
							if w <= 0 {
								w = 240
							}
							return nsgocore.Style{Left: nsgocore.Pt(nsgocore.Points(w + 24)), Transition: tr}
						}
						return nsgocore.Style{Left: nsgocore.Pt(16), Transition: tr}
					}
				}
			} else {
				anchor.Right = nsgocore.Pt(16)
			}
			return nsgocore.View{
				TestID:    "plugin-native-ui-dock-anchor",
				Style:     anchor,
				StyleFunc: anchorStyleFunc,
				Children: []nsgocore.Node{
					nsgocore.View{
						TestID:   "plugin-native-ui-dock",
						Style:    capsule,
						Children: u.renderChildren(cx, n.Children, false),
					},
				},
			}
		}
		if pos == "top-left" || pos == "top-center" || pos == "top-right" || pos == "bottom-left" || pos == "bottom-center" || pos == "bottom-right" {
			capsule := nsgocore.Style{
				Direction:     nsgocore.Column,
				AlignItems:    nsgocore.AlignCenter,
				Gap:           nsgocore.Points(gap),
				Padding:       nsgocore.All(nsgocore.Points(pad)),
				CornerRadius:  nsgocore.Points(radius),
				Background:    colors.Surface(),
				BorderWidth:   1,
				BorderColor:   colors.Border(),
				PointerEvents: nsgocore.PointerEventsAuto,
			}
			applyBoxSizing(&capsule, n)
			anchor := nsgocore.Style{
				Position:      nsgocore.Absolute,
				Left:          nsgocore.Pt(16),
				Right:         nsgocore.Pt(16),
				Direction:     nsgocore.Row,
				PointerEvents: nsgocore.PointerEventsBoxNone,
				ZIndex:        24,
			}
			if strings.HasPrefix(pos, "top-") {
				anchor.Top = nsgocore.Pt(56)
			} else {
				anchor.Bottom = nsgocore.Pt(16)
			}
			switch {
			case strings.HasSuffix(pos, "-left"):
				anchor.JustifyContent = nsgocore.JustifyStart
			case strings.HasSuffix(pos, "-right"):
				anchor.JustifyContent = nsgocore.JustifyEnd
			default:
				anchor.JustifyContent = nsgocore.JustifyCenter
			}
			return nsgocore.View{
				TestID: "plugin-native-ui-hud-anchor",
				Style:  anchor,
				Children: []nsgocore.Node{
					nsgocore.View{
						TestID:   "plugin-native-ui-panel",
						Style:    capsule,
						Children: u.renderChildren(cx, n.Children, false),
					},
				},
			}
		}
		width := n.Width
		if width <= 0 {
			width = 256
		}
		style := nsgocore.Style{
			Position:      nsgocore.Absolute,
			Top:           nsgocore.Pt(56),
			Bottom:        nsgocore.Pt(64),
			Width:         nsgocore.Pt(nsgocore.Points(width)),
			Direction:     nsgocore.Column,
			Gap:           nsgocore.Points(gap),
			Padding:       nsgocore.All(nsgocore.Points(pad)),
			CornerRadius:  nsgocore.Points(radius),
			Background:    colors.Surface(),
			BorderWidth:   1,
			BorderColor:   colors.Border(),
			PointerEvents: nsgocore.PointerEventsAuto,
		}
		if pos == "left" {
			style.Left = nsgocore.Pt(16)
		} else {
			style.Right = nsgocore.Pt(16)
		}
		return nsgocore.View{
			TestID:   "plugin-native-ui-panel",
			Style:    style,
			Children: u.renderChildren(cx, n.Children, false),
		}

	case "hud":
		return nsgocore.View{
			TestID: "plugin-native-ui-hud",
			Style: nsgocore.Style{
				Position:      nsgocore.Absolute,
				Left:          nsgocore.Pt(0),
				Top:           nsgocore.Pt(0),
				Right:         nsgocore.Pt(0),
				Bottom:        nsgocore.Pt(0),
				PointerEvents: nsgocore.PointerEventsBoxNone,
			},
			Children: u.renderChildren(cx, n.Children, false),
		}

	case "card", "box":
		radius := n.Radius
		if radius <= 0 {
			radius = 10
		}
		pad := n.Padding
		if pad <= 0 {
			pad = 12
		}
		style := nsgocore.Style{
			Direction:    nsgocore.Column,
			Gap:          nsgocore.Points(n.Gap),
			Padding:      nsgocore.All(nsgocore.Points(pad)),
			CornerRadius: nsgocore.Points(radius),
			Background:   colors.Surface(),
			BorderWidth:  1,
			BorderColor:  ternaryColor(n.Active, colors.Accent(), colors.Border()),
		}
		applyBoxSizing(&style, n)
		actionID := n.ActionID
		if actionID != "" {
			return nsgocore.View{
				Role:     nsgocore.RoleButton,
				Style:    style,
				Children: u.renderChildren(cx, n.Children, embedded),
				OnPress: func(nsgocore.PressEvent) {
					u.emitAction(actionID, nil)
				},
			}
		}
		return nsgocore.View{
			Style:    style,
			Children: u.renderChildren(cx, n.Children, embedded),
		}

	case "column":
		style := nsgocore.Style{
			Direction: nsgocore.Column,
			Gap:       nsgocore.Points(n.Gap),
			MinWidth:  nsgocore.Pt(0),
		}
		if n.Padding > 0 {
			style.Padding = nsgocore.All(nsgocore.Points(n.Padding))
		}
		applyBoxSizing(&style, n)
		return nsgocore.View{
			Style:    style,
			Children: u.renderChildren(cx, n.Children, embedded),
		}

	case "row":
		style := nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			Gap:        nsgocore.Points(n.Gap),
		}
		if n.Padding > 0 {
			style.Padding = nsgocore.All(nsgocore.Points(n.Padding))
		}
		if n.Wrap {
			style.Wrap = nsgocore.Wrap
		}
		switch strings.ToLower(strings.TrimSpace(n.Align)) {
		case "between":
			style.JustifyContent = nsgocore.JustifySpaceBetween
		case "stretch":
			style.AlignItems = nsgocore.AlignStretch
		case "start":
			style.AlignItems = nsgocore.AlignStart
		}
		applyBoxSizing(&style, n)
		return nsgocore.View{
			Style:    style,
			Children: u.renderChildren(cx, n.Children, embedded),
		}

	case "scroll":
		if embedded && n.FlexGrow <= 0 {
			return nsgocore.View{
				TestID: n.TestID,
				Style: nsgocore.Style{
					Direction: nsgocore.Column,
					Width:     nsgocore.Pct(100),
					Gap:       nsgocore.Points(n.Gap),
				},
				Children: u.renderChildren(cx, n.Children, true),
			}
		}
		style := nsgocore.Style{
			Direction: nsgocore.Column,
			FlexGrow:  1,
			Width:     nsgocore.Pct(100),
			Height:    nsgocore.Pct(100),
			MinHeight: nsgocore.Pt(0),
			Gap:       nsgocore.Points(n.Gap),
		}
		applyBoxSizing(&style, n)
		contentStyle := nsgocore.Style{
			Width:   nsgocore.Pct(100),
			Gap:     nsgocore.Points(n.Gap),
			Padding: nsgocore.Symmetric(4, 8),
		}
		if n.Padding > 0 {
			contentStyle.Padding = nsgocore.All(nsgocore.Points(n.Padding))
		}
		if strings.EqualFold(strings.TrimSpace(n.Align), "center") {
			contentStyle.AlignItems = nsgocore.AlignCenter
		}
		return ui.ScrollView{
			TestID:       n.TestID,
			Style:        style,
			ContentStyle: contentStyle,
			Children:     u.renderChildren(cx, n.Children, embedded),
		}

	case "video":
		testID := strings.TrimSpace(n.TestID)
		if testID == "" {
			testID = "preview-video"
		}
		controls := true
		if n.HasControls {
			controls = n.Controls
		}
		ctrl := u.ctrl
		vid := nsgocore.Video{
			TestID:     testID,
			Source:     n.Src,
			Controls:   controls,
			ResizeMode: nsgocore.Contain,
			OnLoad: func(info nsgocore.VideoInfo) {
				if ctrl != nil && info.Size.Width > 0 && info.Size.Height > 0 {
					ctrl.SetNaturalSize(float64(info.Size.Width), float64(info.Size.Height))
				}
			},
			Style: nsgocore.Style{
				Width:      nsgocore.Pct(100),
				Height:     nsgocore.Pct(100),
				Background: nsgocore.Transparent,
			},
		}
		if ctrl != nil {
			vid.StyleFunc = func() nsgocore.Style {
				st := ctrl.State()
				rect := st.ImageRect()
				return nsgocore.Style{
					Position:   nsgocore.Absolute,
					Left:       nsgocore.Pt(rect.Origin.X),
					Top:        nsgocore.Pt(rect.Origin.Y),
					Width:      nsgocore.Pt(rect.Size.Width),
					Height:     nsgocore.Pt(rect.Size.Height),
					Background: nsgocore.Transparent,
				}
			}
		}
		return nsgocore.View{
			Style: nsgocore.Style{
				Width:      nsgocore.Pct(100),
				Height:     nsgocore.Pct(100),
				Background: nsgocore.Transparent,
				Overflow:   nsgocore.Hidden,
			},
			Children: []nsgocore.Node{vid},
		}

	case "audio":
		testID := strings.TrimSpace(n.TestID)
		if testID == "" {
			testID = "preview-audio"
		}
		playLabel := strings.TrimSpace(n.PlayLabel)
		if playLabel == "" {
			playLabel = "Play"
		}
		pauseLabel := strings.TrimSpace(n.PauseLabel)
		if pauseLabel == "" {
			pauseLabel = "Pause"
		}
		sub := strings.TrimSpace(n.Subtext)
		if sub == "" {
			sub = "Audio"
		}
		pos := nsgocore.NewSignal(cx, time.Duration(0))
		dur := nsgocore.NewSignal(cx, time.Duration(0))
		playing := nsgocore.NewSignal(cx, false)
		player := audio.NewPlayer(cx, audio.Source{URI: n.Src}, audio.PlayerOptions{
			OnLoad: func(d time.Duration) { dur.Set(d) },
			OnProgress: func(p, d time.Duration) {
				pos.Set(p)
				if d > 0 {
					dur.Set(d)
				}
			},
			OnEnd: func() { playing.Set(false) },
		})
		cx.Cleanup(player.Close)
		formatDur := func(d time.Duration) string {
			if d < 0 {
				d = 0
			}
			secs := int(d.Seconds())
			return fmt.Sprintf("%d:%02d", secs/60, secs%60)
		}
		card := appui.SurfaceBox(cx, appui.SurfaceBoxSpec{
			TestID: testID,
			Style: nsgocore.Style{
				Width:        nsgocore.Pt(420),
				Padding:      nsgocore.All(24),
				CornerRadius: 14,
				Gap:          14,
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 10},
					Children: []nsgocore.Node{
						icons.Node(icons.Music, 24, colors.Accent),
						nsgocore.View{
							Style: nsgocore.Style{Gap: 2},
							Children: []nsgocore.Node{
								appui.Text(n.Title, 14, ui.Semibold, colors.Text),
								appui.Text(sub, 11, ui.Regular, colors.Muted),
							},
						},
					},
				},
				appui.Slider(appui.SliderSpec{
					Label: sub,
					Min:   0,
					MaxFunc: func() float64 {
						d := dur.Get().Seconds()
						if d <= 0 {
							return 1
						}
						return d
					},
					Value: func() float64 { return pos.Get().Seconds() },
					OnChange: func(sec float64) {
						player.Seek(time.Duration(sec * float64(time.Second)))
					},
				}),
				nsgocore.View{
					Style: nsgocore.Style{
						Direction:      nsgocore.Row,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifySpaceBetween,
					},
					Children: []nsgocore.Node{
						appui.Textf(func() string {
							return formatDur(pos.Get()) + " / " + formatDur(dur.Get())
						}, 12, ui.Regular, colors.Muted),
						appui.Button(appui.ButtonSpec{
							TestID: "preview-audio-toggle",
							TextFunc: func() string {
								if playing.Get() {
									return pauseLabel
								}
								return playLabel
							},
							Variant: ui.ButtonPrimary,
							OnPress: func() {
								if playing.Get() {
									player.Pause()
									playing.Set(false)
									return
								}
								player.Play(func(err error) {
									if err == nil {
										playing.Set(true)
									}
								})
							},
						}),
					},
				},
			},
		})
		return nsgocore.View{
			Style: nsgocore.Style{
				Width:          nsgocore.Pct(100),
				Height:         nsgocore.Pct(100),
				Padding:        nsgocore.All(16),
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
			},
			Children: []nsgocore.Node{card},
		}

	case "spacer":
		return nsgocore.View{
			Style: nsgocore.Style{FlexGrow: 1},
		}

	case "divider":
		if strings.EqualFold(strings.TrimSpace(n.Variant), "vertical") {
			h := n.Height
			if h <= 0 {
				h = 18
			}
			return nsgocore.View{
				Style: nsgocore.Style{
					Width:      nsgocore.Pt(1),
					Height:     nsgocore.Pt(nsgocore.Points(h)),
					Margin:     nsgocore.Symmetric(0, 4),
					Background: colors.Border(),
					FlexShrink: nsgocore.NoShrink,
				},
			}
		}
		return nsgocore.View{
			Style: nsgocore.Style{
				Height:     nsgocore.Pt(1),
				Width:      nsgocore.Pct(100),
				Background: colors.Border(),
			},
		}

	case "vdivider":
		h := n.Height
		if h <= 0 {
			h = 18
		}
		return nsgocore.View{
			Style: nsgocore.Style{
				Width:      nsgocore.Pt(1),
				Height:     nsgocore.Pt(nsgocore.Points(h)),
				Margin:     nsgocore.Symmetric(0, 4),
				Background: colors.Border(),
				FlexShrink: nsgocore.NoShrink,
			},
		}

	case "overlay":
		pe := nsgocore.PointerEventsAuto
		switch strings.ToLower(strings.TrimSpace(n.PointerEvents)) {
		case "none":
			pe = nsgocore.PointerEventsNone
		case "box-none":
			pe = nsgocore.PointerEventsBoxNone
		}
		z := n.ZIndex
		if z == 0 {
			z = 12
		}
		st := nsgocore.Style{
			Position:      nsgocore.Absolute,
			Left:          nsgocore.Pt(nsgocore.Points(n.X)),
			Top:           nsgocore.Pt(nsgocore.Points(n.Y)),
			ZIndex:        z,
			Direction:     nsgocore.Column,
			Gap:           nsgocore.Points(n.Gap),
			PointerEvents: pe,
		}
		if n.Padding > 0 {
			st.Padding = nsgocore.All(nsgocore.Points(n.Padding))
		}
		if n.Radius > 0 {
			st.CornerRadius = nsgocore.Points(n.Radius)
		}
		if n.Clip {
			st.Overflow = nsgocore.Hidden
		}
		switch strings.ToLower(strings.TrimSpace(n.Background)) {
		case "surface":
			st.Background = colors.Surface()
			st.BorderWidth = 1
			st.BorderColor = colors.Border()
			st.Shadows = []nsgocore.BoxShadow{
				{Offset: nsgocore.Point{Y: 6}, Blur: 18, Color: ui.Black(0.24)},
			}
		case "inset":
			st.Background = colors.Inset()
		default:
			if strings.HasPrefix(strings.TrimSpace(n.Background), "#") {
				st.Background = parsePluginHexColor(n.Background, 1)
			}
		}
		if strings.HasPrefix(strings.TrimSpace(n.BorderColor), "#") {
			st.BorderWidth = 1
			st.BorderColor = parsePluginHexColor(n.BorderColor, 1)
		}
		applyBoxSizing(&st, n)
		if n.HasWorldPos && u.cameraSig != nil {
			nodeCopy := n
			return nsgocore.View{
				Style: st,
				StyleFunc: func() nsgocore.Style {
					cam := u.cameraSig.Get()
					wx, wy, ww, wh := nodeCopy.WorldX, nodeCopy.WorldY, nodeCopy.WorldW, nodeCopy.WorldH
					if nodeCopy.NodeID != "" && u.nodeRectsRev != nil {
						_ = u.nodeRectsRev.Get()
						if live, ok := u.getNodeRect(nodeCopy.NodeID); ok {
							wx, wy, ww, wh = live[0], live[1], live[2], live[3]
						}
					}
					z := cam.Zoom
					if z <= 0 {
						z = 1
					}
					if nodeCopy.MinZoom > 0 && z < nodeCopy.MinZoom {
						return nsgocore.Style{Visibility: nsgocore.VisibilityHidden, PointerEvents: nsgocore.PointerEventsNone}
					}
					sx := (wx-cam.X)*z + nodeCopy.OffsetX
					sy := (wy-cam.Y)*z + nodeCopy.OffsetY
					sw := ww * z
					sh := wh * z
					vw, vh := cam.ViewportW, cam.ViewportH
					if vw <= 0 {
						vw = 1200
					}
					if vh <= 0 {
						vh = 800
					}
					if nodeCopy.Anchor == "top-center" {
						w := nodeCopy.Width
						if w <= 0 {
							w = 280
						}
						sx = (wx+ww*0.5-cam.X)*z - w*0.5 + nodeCopy.OffsetX
						sy = (wy-cam.Y)*z + nodeCopy.OffsetY
						if nodeCopy.ClampViewport {
							sx = math.Max(72, math.Min(vw-w-16, sx))
							sy = math.Max(58, math.Min(vh-120, sy))
						}
						return nsgocore.Style{
							Left:       nsgocore.Pt(nsgocore.Points(sx)),
							Top:        nsgocore.Pt(nsgocore.Points(sy)),
							Visibility: nsgocore.VisibilityVisible,
						}
					}
					checkW := sw
					if checkW <= 0 {
						checkW = math.Max(60, nodeCopy.Width)
					}
					checkH := sh
					if checkH <= 0 {
						checkH = math.Max(24, nodeCopy.Height)
					}
					if sx+checkW < -60 || sy+checkH < -60 || sx > vw+60 || sy > vh+60 {
						return nsgocore.Style{Visibility: nsgocore.VisibilityHidden, PointerEvents: nsgocore.PointerEventsNone}
					}
					dyn := nsgocore.Style{
						Left:       nsgocore.Pt(nsgocore.Points(sx)),
						Top:        nsgocore.Pt(nsgocore.Points(sy)),
						Visibility: nsgocore.VisibilityVisible,
					}
					if ww > 0 && (nodeCopy.WorldW > 0 || nodeCopy.NodeID != "") {
						minW := 40.0
						if nodeCopy.Clip {
							minW = 8.0
						}
						w := math.Max(minW, sw-nodeCopy.OffsetX*2)
						if nodeCopy.MinWidth > 0 && w < nodeCopy.MinWidth {
							w = nodeCopy.MinWidth
						}
						dyn.Width = nsgocore.Pt(nsgocore.Points(w))
					}
					if wh > 0 && nodeCopy.WorldH > 0 {
						minH := 20.0
						if nodeCopy.Clip {
							minH = 8.0
						}
						h := math.Max(minH, sh-nodeCopy.OffsetY*2)
						dyn.Height = nsgocore.Pt(nsgocore.Points(h))
					}
					if nodeCopy.Clip && nodeCopy.Radius > 0 {
						cr := math.Max(2.0, math.Min(nodeCopy.Radius*z, 18.0))
						dyn.CornerRadius = nsgocore.Points(cr)
					}
					return dyn
				},
				Children: u.renderChildren(cx, n.Children, false),
			}
		}
		return nsgocore.View{
			Style:    st,
			Children: u.renderChildren(cx, n.Children, false),
		}

	case "icon":
		ic := icons.Load(strings.TrimSpace(n.Icon))
		if ic == nil {
			return nil
		}
		captured := ic
		sz := n.Size
		if sz <= 0 {
			sz = 14
		}
		tint := colors.Muted
		switch strings.ToLower(strings.TrimSpace(n.Tone)) {
		case "accent":
			tint = colors.Accent
		case "text", "default":
			tint = colors.Text
		case "faint":
			tint = colors.Faint
		}
		return icons.Node(func() *icons.Icon { return captured }, nsgocore.Points(sz), tint)

	case "swatch":
		actionID := n.ActionID
		active := n.Active
		sz := n.Size
		if sz <= 0 {
			sz = 20
		}
		colHex := strings.TrimSpace(n.Color)
		if colHex == "" {
			colHex = "#EF4444"
		}
		swatchCol := parsePluginHexColor(colHex, 1)
		outer := sz + 6
		return nsgocore.View{
			Role:  nsgocore.RoleButton,
			Label: colHex,
			Style: nsgocore.Style{
				Width:          nsgocore.Pt(nsgocore.Points(outer)),
				Height:         nsgocore.Pt(nsgocore.Points(outer)),
				CornerRadius:   nsgocore.Points(outer * 0.5),
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				BorderWidth:    1.5,
				FlexShrink:     nsgocore.NoShrink,
			},
			StyleFunc: func() nsgocore.Style {
				if active {
					return nsgocore.Style{BorderColor: colors.Accent()}
				}
				return nsgocore.Style{
					BorderColor: nsgocore.Transparent,
					Hover:       &nsgocore.Style{BorderColor: colors.Border()},
				}
			},
			OnPress: func(nsgocore.PressEvent) {
				u.emitAction(actionID, colHex)
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{
						Width:        nsgocore.Pt(nsgocore.Points(sz)),
						Height:       nsgocore.Pt(nsgocore.Points(sz)),
						CornerRadius: nsgocore.Points(sz * 0.5),
						Background:   swatchCol,
						BorderWidth:  1,
						BorderColor:  ui.Black(0.18),
					},
				},
			},
		}

	case "sizedot":
		actionID := n.ActionID
		active := n.Active
		dot := n.Value
		if dot < 3 {
			dot = 3
		}
		if dot > 14 {
			dot = 14
		}
		return nsgocore.View{
			Role:  nsgocore.RoleButton,
			Label: n.Title,
			Style: nsgocore.Style{
				Width:          nsgocore.Pt(26),
				Height:         nsgocore.Pt(26),
				CornerRadius:   7,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				FlexShrink:     nsgocore.NoShrink,
			},
			StyleFunc: func() nsgocore.Style {
				if active {
					return nsgocore.Style{Background: colors.Accent().Faded(0.18)}
				}
				return nsgocore.Style{
					Background: nsgocore.Transparent,
					Hover:      &nsgocore.Style{Background: colors.Hover()},
				}
			},
			OnPress: func(nsgocore.PressEvent) {
				u.emitAction(actionID, n.Value)
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{
						Width:        nsgocore.Pt(nsgocore.Points(dot)),
						Height:       nsgocore.Pt(nsgocore.Points(dot)),
						CornerRadius: nsgocore.Points(dot * 0.5),
					},
					StyleFunc: func() nsgocore.Style {
						if active {
							return nsgocore.Style{Background: colors.Accent()}
						}
						return nsgocore.Style{Background: colors.Text()}
					},
				},
			},
		}

	case "text":
		sz := n.FontSize
		if sz <= 0 {
			sz = 12
		}
		weight := ui.Regular
		switch strings.ToLower(n.Weight) {
		case "medium":
			weight = ui.Medium
		case "semibold":
			weight = ui.Semibold
		case "bold":
			weight = ui.Bold
		}
		col := colors.Text
		switch strings.ToLower(n.Tone) {
		case "muted":
			col = colors.Muted
		case "faint":
			col = colors.Faint
		case "accent":
			col = colors.Accent
		}
		if strings.EqualFold(strings.TrimSpace(n.Bind), "camera.zoomPercent") && u.cameraSig != nil {
			return nsgocore.Text{
				ContentFunc: func() string {
					z := u.cameraSig.Get().Zoom
					if z <= 0 {
						z = 1
					}
					return fmt.Sprintf("%d%%", int(math.Round(z*100)))
				},
				Style:     nsgocore.Style{FontSize: nsgocore.Points(sz), FontWeight: weight},
				StyleFunc: appui.Colored(col),
			}
		}
		if n.Selectable {
			return nsgocore.Text{
				Content:    n.Text,
				Selectable: nsgocore.SelectableOn,
				Style: nsgocore.Style{
					FontSize: nsgocore.Points(sz),
				},
				StyleFunc: appui.Colored(col),
			}
		}
		return appui.Text(n.Text, nsgocore.Points(sz), weight, col)

	case "badge":
		return nsgocore.View{
			Style: nsgocore.Style{
				Padding:      nsgocore.Symmetric(2, 6),
				CornerRadius: 6,
				Background:   colors.Inset(),
			},
			Children: []nsgocore.Node{
				appui.Text(n.Text, 10, ui.Medium, colors.Muted),
			},
		}

	case "button":
		variant := ui.ButtonGhost
		switch strings.ToLower(n.Variant) {
		case "primary":
			variant = ui.ButtonPrimary
		case "secondary":
			variant = ui.ButtonSecondary
		}
		actionID := n.ActionID
		disabled := n.Disabled
		style := nsgocore.Style{}
		applyBoxSizing(&style, n)
		if strings.EqualFold(strings.TrimSpace(n.Bind), "camera.zoomPercent") && u.cameraSig != nil {
			return nsgocore.View{
				Role:  nsgocore.RoleButton,
				Label: n.Title,
				Style: nsgocore.Style{
					Height:         nsgocore.Pt(28),
					Padding:        nsgocore.Symmetric(0, 8),
					CornerRadius:   7,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
					FlexShrink:     nsgocore.NoShrink,
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{
						Background: nsgocore.Transparent,
						Hover:      &nsgocore.Style{Background: colors.Hover()},
					}
				},
				OnPress: func(nsgocore.PressEvent) {
					if !disabled {
						u.emitAction(actionID, nil)
					}
				},
				Children: []nsgocore.Node{
					nsgocore.Text{
						ContentFunc: func() string {
							z := u.cameraSig.Get().Zoom
							if z <= 0 {
								z = 1
							}
							return fmt.Sprintf("%d%%", int(math.Round(z*100)))
						},
						Style:     nsgocore.Style{FontSize: 12, FontWeight: ui.Medium},
						StyleFunc: appui.Colored(colors.Text),
					},
				},
			}
		}
		return ui.Button{
			Text:     n.Text,
			Variant:  variant,
			Style:    style,
			Disabled: func() bool { return disabled },
			OnPress: func() {
				cx.DismissKeyboard()
				u.emitAction(actionID, nil)
			},
		}

	case "input", "textarea":
		multiline := strings.EqualFold(n.Type, "textarea")
		actionID := n.ActionID
		sig := u.ensureInputSignal(actionID, n.TextValue, n.HasTextVal)
		style := nsgocore.Style{CornerRadius: 8}
		if multiline {
			h := n.Height
			if h <= 0 {
				h = 84
			}
			style.Height = nsgocore.Pt(nsgocore.Points(h))
		} else if n.Height <= 0 {
			style.Height = nsgocore.Pt(34)
		}
		applyBoxSizing(&style, n)
		colors := ui.ColorsOf(cx)
		var styleFunc func() nsgocore.Style
		if !multiline {
			styleFunc = func() nsgocore.Style {
				if liquidGlassEnabled(cx, u.host, u.ws) {
					return appui.GlassCapsuleStyle(cx, 9999, false).Merge(nsgocore.Style{
						Height:           nsgocore.Pt(34),
						Padding:          nsgocore.Symmetric(0, 12),
						Color:            colors.Text(),
						PlaceholderColor: colors.Faint(),
					})
				}
				return nsgocore.Style{
					Height:  nsgocore.Pt(34),
					Padding: nsgocore.Symmetric(0, 10),
				}
			}
		}
		return appui.Input(appui.InputSpec{
			TestID:      "plugin-native-input-" + actionID,
			Placeholder: n.Placeholder,
			Value:       sig.Get,
			Multiline:   multiline,
			FullWidth:   n.Width <= 0,
			Width:       nsgocore.Points(n.Width),
			Style:       style,
			StyleFunc:   styleFunc,
			OnChange: func(v string) {
				u.inputsMu.Lock()
				u.inputSynced[actionID] = v
				u.inputsMu.Unlock()
				sig.Set(v)
				u.emitAction(actionID, v)
			},
		})

	case "select":
		actionID := n.ActionID
		opts := make([]ui.Option[string], 0, len(n.Options))
		for _, opt := range n.Options {
			lbl := opt.Label
			if lbl == "" {
				lbl = opt.Value
			}
			opts = append(opts, ui.Option[string]{Value: opt.Value, Label: lbl})
		}
		current := n.TextValue
		style := nsgocore.Style{CornerRadius: 8}
		applyBoxSizing(&style, n)
		return appui.StyledSelect(cx, appui.SelectSpec[string]{
			TestID:      "plugin-native-select-" + actionID,
			Placeholder: n.Placeholder,
			Value:       func() string { return current },
			Options:     opts,
			Width:       nsgocore.Points(n.Width),
			Disabled:    func() bool { return n.Disabled },
			Style:       style,
			OnChange: func(v string) {
				u.emitAction(actionID, v)
			},
		})

	case "image":
		src := strings.TrimSpace(n.Src)
		resizeMode := nsgocore.Contain
		if strings.EqualFold(strings.TrimSpace(n.Fit), "cover") {
			resizeMode = nsgocore.Cover
		}
		radius := n.Radius
		if radius <= 0 {
			radius = 8
		}
		style := nsgocore.Style{
			CornerRadius: nsgocore.Points(radius),
			Background:   colors.Inset(),
			Overflow:     nsgocore.Hidden,
		}
		if n.Width <= 0 {
			style.Width = nsgocore.Pct(100)
		}
		if n.Height <= 0 && n.FlexGrow <= 0 {
			style.Height = nsgocore.Pt(220)
		}
		applyBoxSizing(&style, n)
		imgNode := nsgocore.Image{
			ResizeMode: resizeMode,
			Style:      style,
			SourceFunc: func() nsgocore.ImageSource {
				if strings.HasPrefix(src, "image:") {
					_ = u.imageVer.Get()
					id := strings.TrimPrefix(src, "image:")
					u.imagesMu.RLock()
					imgSrc := u.images[id]
					u.imagesMu.RUnlock()
					return imgSrc
				}
				if src != "" {
					return nsgocore.Src(src)
				}
				return nsgocore.ImageSource{}
			},
		}
		if n.ActionID != "" {
			actionID := n.ActionID
			return nsgocore.View{
				Role:     nsgocore.RoleButton,
				Children: []nsgocore.Node{imgNode},
				OnPress: func(nsgocore.PressEvent) {
					u.emitAction(actionID, nil)
				},
			}
		}
		return imgNode

	case "sidebarheader":
		var lead []nsgocore.Node
		if icName := strings.TrimSpace(n.Icon); icName != "" {
			if ic := icons.Load(icName); ic != nil {
				captured := ic
				lead = append(lead, icons.Node(func() *icons.Icon { return captured }, 15, colors.Accent))
			}
		}
		lead = append(lead, nsgocore.Text{
			Content:   n.Title,
			MaxLines:  1,
			Style:     nsgocore.Style{FontSize: 13, FontWeight: ui.Semibold, FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
			StyleFunc: appui.Colored(colors.Text),
		})
		children := []nsgocore.Node{
			nsgocore.View{
				Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6, FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
				Children: lead,
			},
		}
		if n.ActionID != "" {
			actionID := n.ActionID
			actIconName := strings.TrimSpace(n.ActionIcon)
			if actIconName == "" {
				actIconName = "plus"
			}
			ic := icons.Load(actIconName)
			if ic == nil {
				ic = icons.Plus()
			}
			captured := ic
			children = append(children, appui.GhostIconButton("plugin-sidebar-hdr-"+actionID, func() *icons.Icon { return captured }, n.Text, 24, func() {
				u.emitAction(actionID, nil)
			}))
		}
		return nsgocore.View{
			Style: nsgocore.Style{
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifySpaceBetween,
				Height:         nsgocore.Pt(appui.PanelHeaderHeight),
				Padding:        nsgocore.Symmetric(0, 12),
				FlexShrink:     nsgocore.NoShrink,
			},
			Children: children,
		}

	case "navitem":
		actionID := n.ActionID
		ctxActionID := n.ContextActionID
		active := n.Active
		label := n.Title
		if strings.TrimSpace(label) == "" {
			label = n.Text
		}
		var rowChildren []nsgocore.Node
		if icName := strings.TrimSpace(n.Icon); icName != "" {
			if ic := icons.Load(icName); ic != nil {
				captured := ic
				rowChildren = append(rowChildren, nsgocore.View{
					Style: nsgocore.Style{
						Width:          nsgocore.Pt(28),
						Height:         nsgocore.Pt(28),
						CornerRadius:   7,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
						FlexShrink:     nsgocore.NoShrink,
					},
					StyleFunc: func() nsgocore.Style {
						if active {
							return nsgocore.Style{Background: colors.Accent().Faded(0.18)}
						}
						return nsgocore.Style{Background: colors.Inset()}
					},
					Children: []nsgocore.Node{
						icons.Node(func() *icons.Icon { return captured }, 14, func() nsgocore.Color {
							if active {
								return colors.Accent()
							}
							return colors.Muted()
						}),
					},
				})
			}
		}
		textCol := colors.Text
		if !active && n.Tone == "muted" {
			textCol = colors.Muted
		}
		labelNodes := []nsgocore.Node{
			nsgocore.Text{
				Content:   label,
				MaxLines:  1,
				Style:     nsgocore.Style{FontSize: 12.5, FontWeight: ternaryWeight(active, ui.Semibold, ui.Regular)},
				StyleFunc: appui.Colored(textCol),
			},
		}
		if strings.TrimSpace(n.Subtext) != "" {
			labelNodes = append(labelNodes, nsgocore.Text{
				Content:   n.Subtext,
				MaxLines:  1,
				Style:     nsgocore.Style{FontSize: 10.5},
				StyleFunc: appui.Colored(colors.Faint),
			})
		}
		rowChildren = append(rowChildren, nsgocore.View{
			Style:    nsgocore.Style{Direction: nsgocore.Column, FlexGrow: 1, MinWidth: nsgocore.Pt(0), Gap: 1},
			Children: labelNodes,
		})
		if strings.TrimSpace(n.Count) != "" {
			rowChildren = append(rowChildren, appui.Text(n.Count, 11, ui.Regular, colors.Faint))
		}
		bg := nsgocore.Transparent
		if active {
			bg = colors.Pressed()
		}
		view := nsgocore.View{
			Role: nsgocore.RoleButton,
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Gap:          9,
				Padding:      nsgocore.Symmetric(7, 10),
				CornerRadius: 8,
				Background:   bg,
			},
			StyleFunc: func() nsgocore.Style {
				if active {
					return nsgocore.Style{Background: colors.Pressed()}
				}
				return nsgocore.Style{
					Background: nsgocore.Transparent,
					Hover:      &nsgocore.Style{Background: colors.Hover()},
				}
			},
			OnPress: func(nsgocore.PressEvent) {
				u.emitAction(actionID, nil)
			},
			Children: rowChildren,
		}
		if ctxActionID != "" {
			view.OnContextMenu = func(ev nsgocore.ContextMenuEvent) {
				u.emitAction(ctxActionID, map[string]any{
					"pageX": float64(ev.PagePosition.X),
					"pageY": float64(ev.PagePosition.Y),
				})
			}
		}
		return view

	case "iconbutton":
		actionID := n.ActionID
		active := n.Active
		disabled := n.Disabled
		ic := icons.Load(strings.TrimSpace(n.Icon))
		if ic == nil {
			ic = icons.Sparkles()
		}
		captured := ic
		hasText := strings.TrimSpace(n.Text) != ""
		size := n.Size
		if size <= 0 {
			size = n.Width
		}
		if size <= 0 {
			size = 30
		}
		iconSz := nsgocore.Points(15)
		if size <= 24 {
			iconSz = 13
		}
		if hasText {
			iconSz = 14
		}
		tint := func() nsgocore.Color {
			if active {
				return colors.Accent()
			}
			if disabled {
				return colors.Faint()
			}
			return colors.Text()
		}
		st := nsgocore.Style{
			Height:         nsgocore.Pt(nsgocore.Points(size)),
			CornerRadius:   7,
			Direction:      nsgocore.Row,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			FlexShrink:     nsgocore.NoShrink,
		}
		if hasText {
			st.Padding = nsgocore.Symmetric(0, 9)
			st.Gap = 5
		} else {
			st.Width = nsgocore.Pt(nsgocore.Points(size))
		}
		children := []nsgocore.Node{
			icons.Node(func() *icons.Icon { return captured }, iconSz, tint),
		}
		if hasText {
			children = append(children, nsgocore.Text{
				Content:   n.Text,
				MaxLines:  1,
				Style:     nsgocore.Style{FontSize: 12, FontWeight: ui.Medium},
				StyleFunc: appui.Colored(tint),
			})
		}
		label := n.Title
		if label == "" {
			label = n.Text
		}
		return nsgocore.View{
			Role:  nsgocore.RoleButton,
			Label: label,
			Style: st,
			StyleFunc: func() nsgocore.Style {
				if active {
					return nsgocore.Style{Background: colors.Accent().Faded(0.18)}
				}
				return nsgocore.Style{
					Background: nsgocore.Transparent,
					Hover:      &nsgocore.Style{Background: colors.Hover()},
				}
			},
			OnPress: func(nsgocore.PressEvent) {
				if !disabled {
					u.emitAction(actionID, nil)
				}
			},
			Children: children,
		}

	case "capsule":
		pad := n.Padding
		if pad <= 0 {
			pad = 6
		}
		radius := n.Radius
		if radius <= 0 {
			radius = 999
		}
		return nsgocore.View{
			Style: nsgocore.Style{
				Direction:     nsgocore.Row,
				AlignItems:    nsgocore.AlignCenter,
				Gap:           nsgocore.Points(n.Gap),
				Padding:       nsgocore.Symmetric(nsgocore.Points(pad), nsgocore.Points(pad+4)),
				CornerRadius:  nsgocore.Points(radius),
				Background:    colors.Surface(),
				BorderWidth:   1,
				BorderColor:   colors.Border(),
				PointerEvents: nsgocore.PointerEventsAuto,
			},
			Children: u.renderChildren(cx, n.Children, embedded),
		}

	case "asciiripple":
		return u.renderASCIIRipple(cx, colors, n)

	case "toggle":
		actionID := n.ActionID
		checked := n.Checked
		bg := nsgocore.Transparent
		if n.Active {
			bg = colors.Hover()
		}
		dotColor := colors.Faint()
		if checked {
			dotColor = colors.Accent()
		}
		labelColor := colors.Muted
		if checked {
			labelColor = colors.Text
		}
		children := []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Width:          nsgocore.Pt(14),
					Height:         nsgocore.Pt(14),
					CornerRadius:   4,
					BorderWidth:    1,
					BorderColor:    dotColor,
					Background:     ternaryColor(checked, colors.Accent(), nsgocore.Transparent),
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
				},
			},
			nsgocore.View{
				Style: nsgocore.Style{
					Direction: nsgocore.Column,
					FlexGrow:  1,
					MinWidth:  nsgocore.Pt(0),
					Gap:       1,
				},
				Children: toggleLabels(n.Text, n.Subtext, labelColor, colors.Faint),
			},
		}
		return nsgocore.View{
			Role: nsgocore.RoleButton,
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Gap:          8,
				Padding:      nsgocore.Symmetric(5, 8),
				CornerRadius: 7,
				Background:   bg,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{
					Background: bg,
					Hover:      &nsgocore.Style{Background: colors.Hover()},
				}
			},
			OnPress: func(nsgocore.PressEvent) {
				u.emitAction(actionID, !checked)
			},
			Children: children,
		}
	}
	return nil
}

func (u *pluginUIHost) renderChildren(cx *nsgocore.Scope, list []pluginUINode, embedded bool) []nsgocore.Node {
	if len(list) == 0 {
		return nil
	}
	out := make([]nsgocore.Node, 0, len(list))
	for _, ch := range list {
		if node := u.renderNode(cx, ch, embedded); node != nil {
			out = append(out, node)
		}
	}
	return out
}

func toggleLabels(title, sub string, titleCol, subCol func() nsgocore.Color) []nsgocore.Node {
	nodes := []nsgocore.Node{
		appui.Text(title, 12, ui.Medium, titleCol),
	}
	if strings.TrimSpace(sub) != "" {
		nodes = append(nodes, appui.Text(sub, 10, ui.Regular, subCol))
	}
	return nodes
}

func ternaryColor(cond bool, a, b nsgocore.Color) nsgocore.Color {
	if cond {
		return a
	}
	return b
}

func ternaryWeight(cond bool, a, b nsgocore.FontWeight) nsgocore.FontWeight {
	if cond {
		return a
	}
	return b
}

func parsePluginUINode(raw any) (pluginUINode, bool) {
	m, ok := raw.(map[string]any)
	if !ok {
		return pluginUINode{}, false
	}
	n := pluginUINode{
		Type:            strVal(m["type"]),
		TestID:          strVal(m["testId"]),
		Title:           strVal(m["title"]),
		Text:            strVal(m["text"]),
		Subtext:         strVal(m["subtext"]),
		PlayLabel:       strVal(m["playLabel"]),
		PauseLabel:      strVal(m["pauseLabel"]),
		Icon:            strVal(m["icon"]),
		ActionIcon:      strVal(m["actionIcon"]),
		Count:           strVal(m["count"]),
		ActionID:        strVal(m["actionId"]),
		ContextActionID: strVal(m["contextActionId"]),
		Bind:            strVal(m["bind"]),
		NodeID:          strVal(m["nodeId"]),
		Seed:            strVal(m["seed"]),
		RefItemID:       strVal(m["refItemId"]),
		NodeW:           numVal(m["nodeW"]),
		NodeH:           numVal(m["nodeH"]),
		Placeholder:     strVal(m["placeholder"]),
		Src:             strVal(m["src"]),
		Fit:             strVal(m["fit"]),
		Color:           strVal(m["color"]),
		Background:      strVal(m["background"]),
		BorderColor:     strVal(m["borderColor"]),
		PointerEvents:   strVal(m["pointerEvents"]),
		Align:           strVal(m["align"]),
		Position:        strVal(m["position"]),
		Anchor:          strVal(m["anchor"]),
		X:               numVal(m["x"]),
		Y:               numVal(m["y"]),
		WorldX:          numVal(m["worldX"]),
		WorldY:          numVal(m["worldY"]),
		WorldW:          numVal(m["worldW"]),
		WorldH:          numVal(m["worldH"]),
		OffsetX:         numVal(m["offsetX"]),
		OffsetY:         numVal(m["offsetY"]),
		MinZoom:         numVal(m["minZoom"]),
		ZIndex:          int(numVal(m["zIndex"])),
		Size:            numVal(m["size"]),
		Width:           numVal(m["width"]),
		Height:          numVal(m["height"]),
		MinWidth:        numVal(m["minWidth"]),
		MaxWidth:        numVal(m["maxWidth"]),
		MaxHeight:       numVal(m["maxHeight"]),
		FlexGrow:        numVal(m["flexGrow"]),
		Radius:          numVal(m["radius"]),
		Gap:             numVal(m["gap"]),
		Padding:         numVal(m["padding"]),
		FontSize:        numVal(m["fontSize"]),
		Weight:          strVal(m["weight"]),
		Tone:            strVal(m["tone"]),
		Variant:         strVal(m["variant"]),
		Value:           numVal(m["value"]),
		Min:             numVal(m["min"]),
		Max:             numVal(m["max"]),
	}
	if s, ok := m["value"].(string); ok {
		n.TextValue = s
		n.HasTextVal = true
	}
	n.Checked, _ = m["checked"].(bool)
	n.Disabled, _ = m["disabled"].(bool)
	n.Active, _ = m["active"].(bool)
	n.Wrap, _ = m["wrap"].(bool)
	n.Selectable, _ = m["selectable"].(bool)
	if v, ok := m["controls"].(bool); ok {
		n.Controls = v
		n.HasControls = true
	}
	n.ClampViewport, _ = m["clampViewport"].(bool)
	n.Clip, _ = m["clip"].(bool)
	if ov := strings.ToLower(strings.TrimSpace(strVal(m["overflow"]))); ov == "hidden" {
		n.Clip = true
	}
	_, hasWX := m["worldX"]
	_, hasWY := m["worldY"]
	n.HasWorldPos = hasWX || hasWY
	if rawOpts, ok := m["options"].([]any); ok {
		n.Options = make([]pluginUIOption, 0, len(rawOpts))
		for _, item := range rawOpts {
			if om, ok := item.(map[string]any); ok {
				val := strVal(om["value"])
				lbl := strVal(om["label"])
				if val != "" || lbl != "" {
					n.Options = append(n.Options, pluginUIOption{Value: val, Label: lbl})
				}
			}
		}
	}
	if rawChildren, ok := m["children"].([]any); ok {
		n.Children = make([]pluginUINode, 0, len(rawChildren))
		for _, ch := range rawChildren {
			if parsed, ok := parsePluginUINode(ch); ok {
				n.Children = append(n.Children, parsed)
			}
		}
	}
	return n, n.Type != ""
}

func (u *pluginUIHost) rippleStart(key string) time.Time {
	u.rippleMu.Lock()
	defer u.rippleMu.Unlock()
	if u.rippleStarts == nil {
		u.rippleStarts = make(map[string]time.Time)
	}
	if len(u.rippleStarts) > 64 {
		clear(u.rippleStarts)
	}
	if ts, ok := u.rippleStarts[key]; ok {
		return ts
	}
	now := time.Now()
	u.rippleStarts[key] = now
	return now
}

func (u *pluginUIHost) resolvePluginItemImagePath(itemID string) string {
	itemID = strings.TrimSpace(itemID)
	if itemID == "" {
		return ""
	}
	if u.ws != nil {
		if p := resolveGeneratingRefImagePath(u.ws, itemID); p != "" {
			return p
		}
	}
	if u.host != nil && u.host.svc != nil {
		if it, err := u.host.svc.GetItem(itemID); err == nil && it != nil {
			if it.HasThumbnail && it.ItemPath != "" {
				if tp := core.ResolveThumbnailPath(it.ItemPath); tp != "" {
					if _, statErr := os.Stat(tp); statErr == nil {
						return tp
					}
				}
			}
			if it.FilePath != "" {
				return it.FilePath
			}
			if it.ItemPath != "" && it.Filename != "" {
				return filepath.Join(it.ItemPath, it.Filename)
			}
		}
	}
	return ""
}

func (u *pluginUIHost) renderASCIIRipple(cx *nsgocore.Scope, colors ui.Colors, n pluginUINode) nsgocore.Node {
	seedKey := strings.TrimSpace(n.Seed)
	if seedKey == "" {
		seedKey = strings.TrimSpace(n.NodeID)
	}
	if seedKey == "" {
		seedKey = strings.TrimSpace(n.Text)
	}
	if seedKey == "" {
		seedKey = "ascii-ripple"
	}
	seed := asciiSeedHash(seedKey)
	startWall := u.rippleStart(seedKey)
	initialElapsed := math.Mod(time.Since(startWall).Seconds(), 3600)
	phase := nsgocore.NewSignal(cx, initialElapsed)
	refField := nsgocore.NewSignal[*asciiDensityField](cx, nil)

	disposed := false
	var stopAnim func()
	stopAnimation := func() {
		if stopAnim != nil {
			stopAnim()
			stopAnim = nil
		}
	}
	cx.Cleanup(func() {
		disposed = true
		stopAnimation()
	})

	if refPath := u.resolvePluginItemImagePath(n.RefItemID); refPath != "" {
		go func(p string) {
			field, err := loadASCIIFieldFromImage(p)
			if err != nil || field == nil {
				return
			}
			u.postUI(func() {
				if !disposed {
					refField.Set(field)
				}
			})
		}(refPath)
	}

	resolveMotionMode := func() appui.MotionMode {
		if u.ws != nil {
			return u.ws.MotionMode()
		}
		if u.host != nil {
			return u.host.MotionMode()
		}
		return appui.MotionDefault
	}

	cx.Effect(func() {
		reduced := appui.ResolveReducedMotion(cx, resolveMotionMode, nil)
		stopAnimation()
		if reduced {
			phase.Set(0.0)
			return
		}
		var lastEmit time.Time
		var tick func(at time.Time)
		tick = func(at time.Time) {
			if disposed {
				stopAnim = nil
				return
			}
			if lastEmit.IsZero() || at.Sub(lastEmit) >= aiASCIIFrameInterval {
				lastEmit = at
				elapsed := math.Mod(time.Since(startWall).Seconds(), 3600)
				phase.Set(elapsed)
			}
			stopAnim = cx.RequestAnimationFrame(tick)
		}
		stopAnim = cx.RequestAnimationFrame(tick)
	})

	nodeW := n.NodeW
	if nodeW <= 0 {
		nodeW = n.Width
	}
	nodeH := n.NodeH
	if nodeH <= 0 {
		nodeH = n.Height
	}
	style := ui.FillRest.Merge(nsgocore.Style{
		Overflow: nsgocore.Hidden,
	})
	if n.Radius > 0 {
		style.CornerRadius = nsgocore.Points(n.Radius)
	}
	applyBoxSizing(&style, n)

	var scratch asciiDrawScratch
	testID := "plugin-ascii-ripple"
	if n.NodeID != "" {
		testID = "plugin-ascii-ripple-" + n.NodeID
	}
	return nsgocore.View{
		TestID:        testID,
		PointerEvents: nsgocore.PointerEventsNone,
		Style:         style,
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{Background: colors.Surface()}
		},
		Children: []nsgocore.Node{
			nsgocore.Canvas{
				TestID: testID + "-canvas",
				Style:  ui.FillRest,
				Draw: func(d *nsgocore.Drawing, sz nsgocore.Size) {
					t := phase.Get()
					f := refField.Get()
					drawGeneratingASCIIMatrix(d, sz, nodeW, nodeH, f, seed, t, colors.Surface(), colors.Text(), cx.Dark(), &scratch)
				},
			},
		},
	}
}

func dispatchPluginUIAction(sess *plugin.NativeSession, actionID string, value any) {
	if sess == nil || actionID == "" {
		return
	}
	sess.DispatchEvent(map[string]any{
		"type":     "action",
		"actionId": actionID,
		"value":    value,
	})
}
