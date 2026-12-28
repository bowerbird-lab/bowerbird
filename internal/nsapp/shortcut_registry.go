package nsapp

import (
	"sync"

	"bowerbird/core"
	"bowerbird/pkg/gallery"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

type shortcutKeySpec struct {
	id           string
	actionKey    string
	aliases      []string
	when         nsgocore.KeyWhen
	repeat       bool
	yieldsToMenu bool
	passthrough  bool
	delegateUp   bool
}

type ShortcutRegistry struct {
	mu        sync.RWMutex
	nextToken uint64
	handlers  map[core.ShortcutContext][]registeredShortcutCtx
}

type registeredShortcutCtx struct {
	token   uint64
	actions map[string]func()
}

func newShortcutRegistry() *ShortcutRegistry {
	return &ShortcutRegistry{
		handlers: make(map[core.ShortcutContext][]registeredShortcutCtx),
	}
}

func (r *ShortcutRegistry) bind(cx *nsgocore.Scope, ctx core.ShortcutContext, actions map[string]func()) {
	if r == nil || cx == nil || ctx == "" || len(actions) == 0 {
		return
	}
	copied := make(map[string]func(), len(actions))
	for k, fn := range actions {
		if fn != nil {
			copied[k] = fn
		}
	}
	if len(copied) == 0 {
		return
	}
	r.mu.Lock()
	r.nextToken++
	token := r.nextToken
	r.handlers[ctx] = append(r.handlers[ctx], registeredShortcutCtx{
		token:   token,
		actions: copied,
	})
	r.mu.Unlock()

	cx.Cleanup(func() {
		r.mu.Lock()
		list := r.handlers[ctx]
		for i := range list {
			if list[i].token == token {
				r.handlers[ctx] = append(list[:i], list[i+1:]...)
				break
			}
		}
		if len(r.handlers[ctx]) == 0 {
			delete(r.handlers, ctx)
		}
		r.mu.Unlock()
	})
}

func (r *ShortcutRegistry) run(ctx core.ShortcutContext, actionKey string) {
	if r == nil || ctx == "" || actionKey == "" {
		return
	}
	r.mu.RLock()
	var fn func()
	list := r.handlers[ctx]
	for i := len(list) - 1; i >= 0; i-- {
		if h := list[i].actions[actionKey]; h != nil {
			fn = h
			break
		}
	}
	r.mu.RUnlock()
	if fn != nil {
		fn()
	}
}

func (r *ShortcutRegistry) runFirst(stack []core.ShortcutContext, actionKey string) {
	if r == nil || actionKey == "" {
		return
	}
	r.mu.RLock()
	var fn func()
	for _, ctx := range stack {
		list := r.handlers[ctx]
		for i := len(list) - 1; i >= 0; i-- {
			if h := list[i].actions[actionKey]; h != nil {
				fn = h
				break
			}
		}
		if fn != nil {
			break
		}
	}
	r.mu.RUnlock()
	if fn != nil {
		fn()
	}
}

func (w *Workspace) shortcutRegistry() *ShortcutRegistry {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	if w.shortcuts == nil {
		w.shortcuts = newShortcutRegistry()
	}
	reg := w.shortcuts
	w.mu.Unlock()
	return reg
}

func (w *Workspace) BindShortcutContext(cx *nsgocore.Scope, ctx core.ShortcutContext, actions map[string]func()) {
	if w == nil {
		return
	}
	w.shortcutRegistry().bind(cx, ctx, actions)
}

func (w *Workspace) setPagesOverlayCoverID(id string) {
	if w == nil {
		return
	}
	w.pagesOverlayCoverID = id
	if w.pagesOverlayCoverIDSig != nil && w.pagesOverlayCoverIDSig.GetUntracked() != id {
		w.pagesOverlayCoverIDSig.Set(id)
	}
}

func (w *Workspace) setCanvasDrawNodeID(id string) {
	if w == nil {
		return
	}
	if w.canvasDrawNodeID != nil && w.canvasDrawNodeID.GetUntracked() != id {
		w.canvasDrawNodeID.Set(id)
	}
}

func activeShortcutContexts(ws *Workspace) []core.ShortcutContext {
	if ws == nil {
		return nil
	}
	if ws.canvasDrawNodeID != nil && ws.canvasDrawNodeID.Get() != "" {
		return []core.ShortcutContext{core.ShortcutContextCanvasDraw, core.ShortcutContextApp}
	}
	if ws.previewOpen != nil && ws.previewOpen.Get() {
		return []core.ShortcutContext{core.ShortcutContextPreview, core.ShortcutContextApp}
	}
	nav := NavAll
	if ws.nav != nil {
		nav = ws.nav.Get()
	}
	if nav == NavCanvases || (isPluginPageNav(nav) && ws.activeCanvasEngine != nil) {
		if ws.activeCanvas != nil && ws.activeCanvas.Get() != nil {
			return []core.ShortcutContext{core.ShortcutContextCanvas, core.ShortcutContextApp}
		}
		return []core.ShortcutContext{core.ShortcutContextApp}
	}
	if isGalleryBrowseNav(nav) {
		if ws.pagesOverlayCoverIDSig != nil && ws.pagesOverlayCoverIDSig.Get() != "" {
			return []core.ShortcutContext{core.ShortcutContextGalleryPages, core.ShortcutContextGallery, core.ShortcutContextApp}
		}
		return []core.ShortcutContext{core.ShortcutContextGallery, core.ShortcutContextApp}
	}
	return []core.ShortcutContext{core.ShortcutContextApp}
}

func shortcutSpecsForContext(ctx core.ShortcutContext) []shortcutKeySpec {
	switch ctx {
	case core.ShortcutContextApp:
		return []shortcutKeySpec{
			{id: core.ShortcutOpenSettings, when: nsgocore.KeyAuto, yieldsToMenu: true},
			{id: core.ShortcutLogs, when: nsgocore.KeyAuto, yieldsToMenu: true},
			{id: core.ShortcutToggleSidebar, when: nsgocore.KeyAuto},
			{id: core.ShortcutToggleInspector, when: nsgocore.KeyAuto},
			{id: core.ShortcutHistoryBack, when: nsgocore.KeyAuto},
			{id: core.ShortcutHistoryForward, when: nsgocore.KeyAuto},
			{id: core.ShortcutZoomIn, when: nsgocore.KeyAuto, delegateUp: true},
			{id: core.ShortcutZoomOut, when: nsgocore.KeyAuto, delegateUp: true},
			{id: core.ShortcutZoomReset, when: nsgocore.KeyAuto, delegateUp: true},
		}
	case core.ShortcutContextGallery:
		return []shortcutKeySpec{
			{id: core.ShortcutSearch, when: nsgocore.KeyAuto},
			{id: core.ShortcutSelectAll, when: nsgocore.KeyAuto},
			{id: core.ShortcutCopy, when: nsgocore.KeyAuto},
			{id: core.ShortcutPaste, when: nsgocore.KeyAuto},
			{id: core.ShortcutTogglePreview, when: nsgocore.KeyAuto},
			{id: core.ShortcutDismiss, when: nsgocore.KeyAuto},
			{id: core.ShortcutMoveLeft, when: nsgocore.KeyAuto, repeat: true},
			{id: core.ShortcutMoveRight, when: nsgocore.KeyAuto, repeat: true},
			{id: core.ShortcutMoveUp, when: nsgocore.KeyAuto, repeat: true},
			{id: core.ShortcutMoveDown, when: nsgocore.KeyAuto, repeat: true},
			{id: core.ShortcutDelete, when: nsgocore.KeyAuto},
			{id: core.ShortcutDeleteBackspace, when: nsgocore.KeyAuto},
		}
	case core.ShortcutContextGalleryPages:
		return []shortcutKeySpec{
			{id: core.ShortcutGalleryPagesClose, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutGalleryPagesPreview, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutGalleryPagesPrev, aliases: []string{"up"}, when: nsgocore.KeyNotEditing, repeat: true},
			{id: core.ShortcutGalleryPagesNext, aliases: []string{"down"}, when: nsgocore.KeyNotEditing, repeat: true},
		}
	case core.ShortcutContextPreview:
		return []shortcutKeySpec{
			{id: core.ShortcutPreviewClose, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutPreviewToggleClose, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutPreviewZoomIn, aliases: []string{"+", "shift+="}, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutPreviewZoomOut, aliases: []string{"_", "shift+-"}, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutPreviewZoomFit, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutPreviewZoomActual, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutPreviewPrev, when: nsgocore.KeyNotEditing, repeat: true},
			{id: core.ShortcutPreviewNext, when: nsgocore.KeyNotEditing, repeat: true},
			{id: core.ShortcutPreviewPrevPage, when: nsgocore.KeyNotEditing, repeat: true},
			{id: core.ShortcutPreviewNextPage, when: nsgocore.KeyNotEditing, repeat: true},
			{id: core.ShortcutPreviewPrev, actionKey: "shift-left", aliases: []string{"shift+left"}, when: nsgocore.KeyNotEditing, repeat: true},
			{id: core.ShortcutPreviewNext, actionKey: "shift-right", aliases: []string{"shift+right"}, when: nsgocore.KeyNotEditing, repeat: true},
			{id: core.ShortcutPreviewPrevPage, actionKey: "shift-up", aliases: []string{"shift+up"}, when: nsgocore.KeyNotEditing, repeat: true},
			{id: core.ShortcutPreviewNextPage, actionKey: "shift-down", aliases: []string{"shift+down"}, when: nsgocore.KeyNotEditing, repeat: true},
			{id: core.ShortcutPreviewDelete, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutPreviewDeleteBackspace, when: nsgocore.KeyNotEditing},
		}
	case core.ShortcutContextCanvas:
		return []shortcutKeySpec{
			{id: core.ShortcutCanvasHoldPan, passthrough: true},
			{id: core.ShortcutCanvasDismiss, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutCanvasToolSelect, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutCanvasToolPan, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutCanvasToolBrush, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutCanvasToolEraser, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutCanvasUndo, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutCanvasRedo, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutCanvasGroup, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutCanvasUngroup, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutCanvasDelete, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutCanvasDeleteBackspace, when: nsgocore.KeyNotEditing},
		}
	case core.ShortcutContextCanvasDraw:
		return []shortcutKeySpec{
			{id: core.ShortcutCanvasDrawHoldPan, passthrough: true},
			{id: core.ShortcutCanvasDrawDismiss, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutCanvasDrawToolPin, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutCanvasDrawToolBrush, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutCanvasDrawToolArrow, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutCanvasDrawToolText, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutCanvasDrawToolEraser, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutCanvasDrawToolPan, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutCanvasDrawUndo, when: nsgocore.KeyNotEditing},
			{id: core.ShortcutCanvasDrawRedo, when: nsgocore.KeyNotEditing},
		}
	default:
		return nil
	}
}

func renderShortcutHost(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	_ = host
	if ws == nil || ws.shortcutSettings == nil {
		return nil
	}
	reg := ws.shortcutRegistry()
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		settings := ws.shortcutSettings.Get()
		if ws.pluginShortcutsRev != nil {
			_ = ws.pluginShortcutsRev.Get()
		}
		if ws.canvasEngineRev != nil {
			_ = ws.canvasEngineRev.Get()
		}
		isFreeform := ws.prefs != nil && ws.prefs.Get().LayoutMode == gallery.ModeFreeform
		hasGallerySel := ws.selectedIDs != nil && len(ws.selectedIDs.Get()) > 0
		stack := activeShortcutContexts(ws)
		claimed := make(map[string]bool, 32)
		previewOpen := ws.previewOpen != nil && ws.previewOpen.Get()
		drawOpen := ws.canvasDrawNodeID != nil && ws.canvasDrawNodeID.Get() != ""
		nav := ""
		if ws.nav != nil {
			nav = ws.nav.Get()
		}
		if !previewOpen && !drawOpen && isPluginPageNav(nav) && ws.pluginShortcuts != nil {
			for _, entry := range ws.pluginShortcuts.activeEntriesForNav(nav) {
				b := entry.Binding
				key := ""
				if b.ShortcutID != "" {
					key = AcceleratorForNSGo(settings.Accelerator(b.ShortcutID))
				}
				if key == "" && b.Key != "" {
					key = AcceleratorForNSGo(b.Key)
				}
				if key == "" || claimed[key] {
					continue
				}
				claimed[key] = true
				actionID := b.ActionID
				scopeName := entry.Scope
				dispatch := entry.Dispatch
				boundKey := key
				opts := nsgocore.KeyOptions{
					When:         b.When,
					Repeat:       b.Repeat,
					YieldsToMenu: b.YieldsToMenu,
				}
				cx.OnKeyWith(boundKey, opts, func() {
					if dispatch != nil {
						dispatch(actionID, boundKey, scopeName)
					}
				})
			}
		}
		for _, ctx := range stack {
			specs := shortcutSpecsForContext(ctx)
			for _, spec := range specs {
				if ctx == core.ShortcutContextGallery && spec.id == core.ShortcutTogglePreview {
					if isFreeform {
						spec.passthrough = true
					} else if !hasGallerySel {
						continue
					}
				}
				keys := spec.aliases
				if spec.actionKey == "" {
					primary := AcceleratorForNSGo(settings.Accelerator(spec.id))
					if primary != "" {
						keys = append([]string{primary}, spec.aliases...)
					}
				}
				actionKey := spec.actionKey
				if actionKey == "" {
					actionKey = spec.id
				}
				curCtx := ctx
				curSpec := spec
				for _, k := range keys {
					if k == "" || claimed[k] {
						continue
					}
					claimed[k] = true
					if curSpec.passthrough {
						continue
					}
					opts := nsgocore.KeyOptions{
						When:         curSpec.when,
						Repeat:       curSpec.repeat,
						YieldsToMenu: curSpec.yieldsToMenu,
					}
					if curSpec.delegateUp {
						stackCopy := stack
						cx.OnKeyWith(k, opts, func() {
							reg.runFirst(stackCopy, actionKey)
						})
					} else {
						cx.OnKeyWith(k, opts, func() {
							reg.run(curCtx, actionKey)
						})
					}
				}
			}
		}
		return nil
	})
}
