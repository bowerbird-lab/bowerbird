package nsapp

import (
	"errors"
	"sort"
	"strings"
	"sync"

	"bowerbird/core"
	"bowerbird/internal/plugin"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/eventloop"
	nsgocore "github.com/nsgo-dev/nsgo/core"
)

type pluginShortcutBinding struct {
	Key          string
	ShortcutID   string
	ActionID     string
	When         nsgocore.KeyWhen
	Repeat       bool
	YieldsToMenu bool
}

type pluginShortcutScope struct {
	Name     string
	Priority int
	Active   bool
	Bindings []pluginShortcutBinding
}

type pluginShortcutEntry struct {
	Scope    string
	Priority int
	Binding  pluginShortcutBinding
	Dispatch func(actionID, key, scope string)
}

type pluginShortcutSession struct {
	token    uint64
	nav      string
	dispatch func(actionID, key, scope string)
	scopes   map[string]*pluginShortcutScope
}

type pluginShortcutStore struct {
	mu        sync.RWMutex
	nextToken uint64
	sessions  map[uint64]*pluginShortcutSession
}

func newPluginShortcutStore() *pluginShortcutStore {
	return &pluginShortcutStore{
		sessions: make(map[uint64]*pluginShortcutSession),
	}
}

func (w *Workspace) pluginShortcutStore() *pluginShortcutStore {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	if w.pluginShortcuts == nil {
		w.pluginShortcuts = newPluginShortcutStore()
	}
	store := w.pluginShortcuts
	w.mu.Unlock()
	return store
}

func (w *Workspace) bumpPluginShortcutsRev() {
	if w == nil || w.pluginShortcutsRev == nil {
		return
	}
	w.postUI(func() {
		if w.isDisposed() || w.pluginShortcutsRev == nil {
			return
		}
		w.pluginShortcutsRev.Set(w.pluginShortcutsRev.GetUntracked() + 1)
	})
}

func (w *Workspace) setActiveCanvasEngine(eng *CanvasEngine) {
	if w == nil {
		return
	}
	w.activeCanvasEngine = eng
	if w.canvasEngineRev != nil {
		w.canvasEngineRev.Set(w.canvasEngineRev.GetUntracked() + 1)
	}
}

func (s *pluginShortcutStore) openSession(nav string, dispatch func(actionID, key, scope string)) uint64 {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	s.nextToken++
	tok := s.nextToken
	s.sessions[tok] = &pluginShortcutSession{
		token:    tok,
		nav:      nav,
		dispatch: dispatch,
		scopes:   make(map[string]*pluginShortcutScope),
	}
	s.mu.Unlock()
	return tok
}

func (s *pluginShortcutStore) closeSession(tok uint64) {
	if s == nil || tok == 0 {
		return
	}
	s.mu.Lock()
	delete(s.sessions, tok)
	s.mu.Unlock()
}

func (s *pluginShortcutStore) register(tok uint64, scope string, priority int, active bool, bindings []pluginShortcutBinding) {
	if s == nil || tok == 0 {
		return
	}
	scope = strings.TrimSpace(scope)
	if scope == "" {
		scope = "default"
	}
	s.mu.Lock()
	if sess, ok := s.sessions[tok]; ok {
		sess.scopes[scope] = &pluginShortcutScope{
			Name:     scope,
			Priority: priority,
			Active:   active,
			Bindings: append([]pluginShortcutBinding(nil), bindings...),
		}
	}
	s.mu.Unlock()
}

func (s *pluginShortcutStore) setActiveScopes(tok uint64, scopes []string) {
	if s == nil || tok == 0 {
		return
	}
	allowed := make(map[string]bool, len(scopes))
	for _, sc := range scopes {
		if name := strings.TrimSpace(sc); name != "" {
			allowed[name] = true
		}
	}
	s.mu.Lock()
	if sess, ok := s.sessions[tok]; ok {
		for name, sc := range sess.scopes {
			sc.Active = allowed[name]
		}
	}
	s.mu.Unlock()
}

func (s *pluginShortcutStore) enableScope(tok uint64, scope string, enabled bool) {
	if s == nil || tok == 0 {
		return
	}
	scope = strings.TrimSpace(scope)
	if scope == "" {
		scope = "default"
	}
	s.mu.Lock()
	if sess, ok := s.sessions[tok]; ok {
		if sc, exists := sess.scopes[scope]; exists {
			sc.Active = enabled
		}
	}
	s.mu.Unlock()
}

func (s *pluginShortcutStore) clear(tok uint64, scope string) {
	if s == nil || tok == 0 {
		return
	}
	scope = strings.TrimSpace(scope)
	s.mu.Lock()
	if sess, ok := s.sessions[tok]; ok {
		if scope == "" {
			sess.scopes = make(map[string]*pluginShortcutScope)
		} else {
			delete(sess.scopes, scope)
		}
	}
	s.mu.Unlock()
}

func (s *pluginShortcutStore) activeEntriesForNav(nav string) []pluginShortcutEntry {
	if s == nil || nav == "" {
		return nil
	}
	s.mu.RLock()
	var out []pluginShortcutEntry
	for _, sess := range s.sessions {
		if sess.nav != nav {
			continue
		}
		for _, sc := range sess.scopes {
			if !sc.Active || len(sc.Bindings) == 0 {
				continue
			}
			for _, b := range sc.Bindings {
				out = append(out, pluginShortcutEntry{
					Scope:    sc.Name,
					Priority: sc.Priority,
					Binding:  b,
					Dispatch: sess.dispatch,
				})
			}
		}
	}
	s.mu.RUnlock()
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Priority > out[j].Priority
	})
	return out
}

func parsePluginKeyWhen(raw string) nsgocore.KeyWhen {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "always":
		return nsgocore.KeyAlways
	case "auto":
		return nsgocore.KeyAuto
	default:
		return nsgocore.KeyNotEditing
	}
}

func parsePluginShortcutBindings(raw any) []pluginShortcutBinding {
	arr, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]pluginShortcutBinding, 0, len(arr))
	for _, item := range arr {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		key := strings.TrimSpace(pluginStringArg(m["key"]))
		shortcutID := strings.TrimSpace(pluginStringArg(m["id"]))
		actionID := strings.TrimSpace(pluginStringArg(m["actionId"]))
		if actionID == "" {
			actionID = shortcutID
		}
		if actionID == "" {
			actionID = key
		}
		if (key == "" && shortcutID == "") || actionID == "" {
			continue
		}
		repeat, _ := m["repeat"].(bool)
		yields, _ := m["yieldsToMenu"].(bool)
		out = append(out, pluginShortcutBinding{
			Key:          key,
			ShortcutID:   shortcutID,
			ActionID:     actionID,
			When:         parsePluginKeyWhen(pluginStringArg(m["when"])),
			Repeat:       repeat,
			YieldsToMenu: yields,
		})
	}
	return out
}

func makePluginShortcutsBinding(rt *moejs.Runtime, _ *eventloop.Loop, ws *Workspace, tok uint64) map[string]any {
	store := ws.pluginShortcutStore()

	registerFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if store == nil || tok == 0 || len(args) == 0 {
			return moejs.Undefined(), nil
		}
		raw, err := rt.ToGo(args[0])
		if err != nil {
			return moejs.Undefined(), err
		}
		scope := "default"
		priority := 0
		active := true
		var bindings []pluginShortcutBinding
		switch v := raw.(type) {
		case []any:
			bindings = parsePluginShortcutBindings(v)
		case map[string]any:
			if s := strings.TrimSpace(pluginStringArg(v["scope"])); s != "" {
				scope = s
			}
			priority = int(pluginFloatArg(v["priority"], 0))
			if a, ok := v["active"].(bool); ok {
				active = a
			}
			bindings = parsePluginShortcutBindings(v["bindings"])
		default:
			return moejs.Undefined(), errors.New("shortcuts.register requires an array or options object")
		}
		store.register(tok, scope, priority, active, bindings)
		ws.bumpPluginShortcutsRev()
		return moejs.Undefined(), nil
	})

	setScopeFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if store == nil || tok == 0 || len(args) < 2 {
			return moejs.Undefined(), nil
		}
		scope := strings.TrimSpace(args[0].String())
		rawBindings, err := rt.ToGo(args[1])
		if err != nil {
			return moejs.Undefined(), err
		}
		priority := 0
		active := true
		if len(args) > 2 && !args[2].IsNull() && !args[2].IsUndefined() {
			if rawOpts, err := rt.ToGo(args[2]); err == nil {
				if m, ok := rawOpts.(map[string]any); ok {
					priority = int(pluginFloatArg(m["priority"], 0))
					if a, ok := m["active"].(bool); ok {
						active = a
					}
				}
			}
		}
		store.register(tok, scope, priority, active, parsePluginShortcutBindings(rawBindings))
		ws.bumpPluginShortcutsRev()
		return moejs.Undefined(), nil
	})

	setActiveScopesFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if store == nil || tok == 0 || len(args) == 0 {
			return moejs.Undefined(), nil
		}
		raw, err := rt.ToGo(args[0])
		if err != nil {
			return moejs.Undefined(), err
		}
		arr, _ := raw.([]any)
		scopes := make([]string, 0, len(arr))
		for _, item := range arr {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				scopes = append(scopes, s)
			}
		}
		store.setActiveScopes(tok, scopes)
		ws.bumpPluginShortcutsRev()
		return moejs.Undefined(), nil
	})

	enableScopeFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if store == nil || tok == 0 || len(args) == 0 {
			return moejs.Undefined(), nil
		}
		scope := strings.TrimSpace(args[0].String())
		enabled := true
		if len(args) > 1 && !args[1].IsNull() && !args[1].IsUndefined() {
			if raw, err := rt.ToGo(args[1]); err == nil {
				if b, ok := raw.(bool); ok {
					enabled = b
				}
			}
		}
		store.enableScope(tok, scope, enabled)
		ws.bumpPluginShortcutsRev()
		return moejs.Undefined(), nil
	})

	clearFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if store == nil || tok == 0 {
			return moejs.Undefined(), nil
		}
		scope := ""
		if len(args) > 0 && !args[0].IsNull() && !args[0].IsUndefined() {
			scope = strings.TrimSpace(args[0].String())
		}
		store.clear(tok, scope)
		ws.bumpPluginShortcutsRev()
		return moejs.Undefined(), nil
	})

	getAcceleratorFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if len(args) == 0 {
			return rt.FromGo("")
		}
		id := strings.TrimSpace(args[0].String())
		if id == "" {
			return rt.FromGo("")
		}
		settings := core.DefaultShortcutSettings()
		if ws != nil && ws.shortcutSettings != nil {
			settings = ws.shortcutSettings.GetUntracked()
		}
		return rt.FromGo(AcceleratorForNSGo(settings.Accelerator(id)))
	})

	return map[string]any{
		"register":        registerFn,
		"setScope":        setScopeFn,
		"setActiveScopes": setActiveScopesFn,
		"enableScope":     enableScopeFn,
		"clear":           clearFn,
		"getAccelerator":  getAcceleratorFn,
	}
}

func dispatchPluginShortcut(sess *plugin.NativeSession, actionID, key, scope string) {
	if sess == nil || actionID == "" {
		return
	}
	sess.DispatchEvent(map[string]any{
		"type":     "shortcut",
		"actionId": actionID,
		"key":      key,
		"scope":    scope,
	})
}

func makePluginPreviewBinding(rt *moejs.Runtime, _ *eventloop.Loop, host *Host, ws *Workspace) map[string]any {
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

	return map[string]any{
		"open": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			if ws == nil || len(args) == 0 {
				return moejs.Undefined(), nil
			}
			itemID := strings.TrimSpace(args[0].String())
			if itemID == "" {
				return moejs.Undefined(), nil
			}
			runUI(func() {
				if it, ok := ws.CanvasItemByID(itemID); ok {
					ws.activeItem.Set(&it)
				}
				ws.OpenPreview(itemID)
			})
			return moejs.Undefined(), nil
		}),

		"close": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
			if ws == nil {
				return moejs.Undefined(), nil
			}
			runUI(func() {
				ws.ClosePreview()
			})
			return moejs.Undefined(), nil
		}),

		"isOpen": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
			open := ws != nil && ws.previewOpen != nil && ws.previewOpen.GetUntracked()
			return rt.FromGo(open)
		}),

		"activeItemId": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
			if ws != nil && ws.activeItem != nil {
				if it := ws.activeItem.GetUntracked(); it != nil {
					return rt.FromGo(it.ID)
				}
			}
			return rt.FromGo("")
		}),
	}
}
