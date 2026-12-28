package core

import (
	"fmt"
	"runtime"
	"strings"
	"unicode"
)

const ShortcutsChangedEvent = "shortcuts-changed"

type ShortcutScope = string

const (
	ShortcutScopeApp    ShortcutScope = "app"
	ShortcutScopeGlobal ShortcutScope = "global"
)

type ShortcutContext = string

const (
	ShortcutContextGlobal       ShortcutContext = "global"
	ShortcutContextApp          ShortcutContext = "app"
	ShortcutContextGallery      ShortcutContext = "gallery"
	ShortcutContextGalleryPages ShortcutContext = "gallery-pages"
	ShortcutContextPreview      ShortcutContext = "preview"
	ShortcutContextCanvas       ShortcutContext = "canvas"
	ShortcutContextCanvasDraw   ShortcutContext = "canvas-draw"
)

const (
	ShortcutCaptureArea       = "capture-area"
	ShortcutCaptureFullscreen = "capture-fullscreen"
	ShortcutCaptureWindow     = "capture-window"
	ShortcutToggleMainWindow  = "toggle-main-window"
	ShortcutOpenSettings      = "settings"
	ShortcutLogs              = "logs"
	ShortcutReload            = "reload"
	ShortcutForceReload       = "force-reload"
	ShortcutFullscreen        = "fullscreen"
	ShortcutQuit              = "quit"
	ShortcutCloseWindow       = "close-window"
	ShortcutNewWindow         = "new-window"
	ShortcutZoomIn            = "zoom-in"
	ShortcutZoomOut           = "zoom-out"
	ShortcutZoomReset         = "zoom-reset"

	ShortcutDevTools = "devtools"
)

const (
	ShortcutSearch          = "search"
	ShortcutCopy            = "copy"
	ShortcutPaste           = "paste"
	ShortcutSelectAll       = "select-all"
	ShortcutDismiss         = "dismiss"
	ShortcutTogglePreview   = "toggle-preview"
	ShortcutMoveLeft        = "move-left"
	ShortcutMoveRight       = "move-right"
	ShortcutMoveUp          = "move-up"
	ShortcutMoveDown        = "move-down"
	ShortcutToggleSidebar   = "toggle-sidebar"
	ShortcutToggleInspector = "toggle-inspector"
	ShortcutHistoryBack     = "history-back"
	ShortcutHistoryForward  = "history-forward"
	ShortcutDelete          = "delete"
	ShortcutDeleteBackspace = "delete-backspace"
)

const (
	ShortcutGalleryPagesClose   = "gallery-pages-close"
	ShortcutGalleryPagesPrev    = "gallery-pages-prev"
	ShortcutGalleryPagesNext    = "gallery-pages-next"
	ShortcutGalleryPagesPreview = "gallery-pages-preview"
)

const (
	ShortcutPreviewClose           = "preview-close"
	ShortcutPreviewToggleClose     = "preview-toggle-close"
	ShortcutPreviewZoomIn          = "preview-zoom-in"
	ShortcutPreviewZoomOut         = "preview-zoom-out"
	ShortcutPreviewZoomFit         = "preview-zoom-fit"
	ShortcutPreviewZoomActual      = "preview-zoom-actual"
	ShortcutPreviewPrev            = "preview-prev"
	ShortcutPreviewNext            = "preview-next"
	ShortcutPreviewPrevPage        = "preview-prev-page"
	ShortcutPreviewNextPage        = "preview-next-page"
	ShortcutPreviewDelete          = "preview-delete"
	ShortcutPreviewDeleteBackspace = "preview-delete-backspace"
)

const (
	ShortcutCanvasToolSelect      = "canvas-tool-select"
	ShortcutCanvasToolPan         = "canvas-tool-pan"
	ShortcutCanvasToolBrush       = "canvas-tool-brush"
	ShortcutCanvasToolEraser      = "canvas-tool-eraser"
	ShortcutCanvasUndo            = "canvas-undo"
	ShortcutCanvasRedo            = "canvas-redo"
	ShortcutCanvasGroup           = "canvas-group"
	ShortcutCanvasUngroup         = "canvas-ungroup"
	ShortcutCanvasDelete          = "canvas-delete"
	ShortcutCanvasDeleteBackspace = "canvas-delete-backspace"
	ShortcutCanvasDismiss         = "canvas-dismiss"
	ShortcutCanvasHoldPan         = "canvas-hold-pan"
)

const (
	ShortcutCanvasDrawToolPin    = "canvas-draw-tool-pin"
	ShortcutCanvasDrawToolBrush  = "canvas-draw-tool-brush"
	ShortcutCanvasDrawToolArrow  = "canvas-draw-tool-arrow"
	ShortcutCanvasDrawToolText   = "canvas-draw-tool-text"
	ShortcutCanvasDrawToolEraser = "canvas-draw-tool-eraser"
	ShortcutCanvasDrawToolPan    = "canvas-draw-tool-pan"
	ShortcutCanvasDrawUndo       = "canvas-draw-undo"
	ShortcutCanvasDrawRedo       = "canvas-draw-redo"
	ShortcutCanvasDrawDismiss    = "canvas-draw-dismiss"
	ShortcutCanvasDrawHoldPan    = "canvas-draw-hold-pan"
)

type ShortcutDef struct {
	ID      string
	Scope   ShortcutScope
	Context ShortcutContext
	Fixed   bool
	Repeat  bool
}

func ShortcutCatalog() []ShortcutDef {
	return []ShortcutDef{
		{ID: ShortcutCaptureArea, Scope: ShortcutScopeGlobal, Context: ShortcutContextGlobal},
		{ID: ShortcutCaptureFullscreen, Scope: ShortcutScopeGlobal, Context: ShortcutContextGlobal},
		{ID: ShortcutCaptureWindow, Scope: ShortcutScopeGlobal, Context: ShortcutContextGlobal},
		{ID: ShortcutToggleMainWindow, Scope: ShortcutScopeGlobal, Context: ShortcutContextGlobal},

		{ID: ShortcutOpenSettings, Scope: ShortcutScopeApp, Context: ShortcutContextApp},
		{ID: ShortcutLogs, Scope: ShortcutScopeApp, Context: ShortcutContextApp},
		{ID: ShortcutReload, Scope: ShortcutScopeApp, Context: ShortcutContextApp},
		{ID: ShortcutForceReload, Scope: ShortcutScopeApp, Context: ShortcutContextApp},
		{ID: ShortcutFullscreen, Scope: ShortcutScopeApp, Context: ShortcutContextApp},
		{ID: ShortcutQuit, Scope: ShortcutScopeApp, Context: ShortcutContextApp},
		{ID: ShortcutCloseWindow, Scope: ShortcutScopeApp, Context: ShortcutContextApp},
		{ID: ShortcutNewWindow, Scope: ShortcutScopeApp, Context: ShortcutContextApp},
		{ID: ShortcutZoomIn, Scope: ShortcutScopeApp, Context: ShortcutContextApp},
		{ID: ShortcutZoomOut, Scope: ShortcutScopeApp, Context: ShortcutContextApp},
		{ID: ShortcutZoomReset, Scope: ShortcutScopeApp, Context: ShortcutContextApp},
		{ID: ShortcutToggleSidebar, Scope: ShortcutScopeApp, Context: ShortcutContextApp, Fixed: true},
		{ID: ShortcutToggleInspector, Scope: ShortcutScopeApp, Context: ShortcutContextApp, Fixed: true},
		{ID: ShortcutHistoryBack, Scope: ShortcutScopeApp, Context: ShortcutContextApp, Fixed: true},
		{ID: ShortcutHistoryForward, Scope: ShortcutScopeApp, Context: ShortcutContextApp, Fixed: true},

		{ID: ShortcutSearch, Scope: ShortcutScopeApp, Context: ShortcutContextGallery, Fixed: true},
		{ID: ShortcutCopy, Scope: ShortcutScopeApp, Context: ShortcutContextGallery, Fixed: true},
		{ID: ShortcutPaste, Scope: ShortcutScopeApp, Context: ShortcutContextGallery, Fixed: true},
		{ID: ShortcutSelectAll, Scope: ShortcutScopeApp, Context: ShortcutContextGallery, Fixed: true},
		{ID: ShortcutDismiss, Scope: ShortcutScopeApp, Context: ShortcutContextGallery, Fixed: true},
		{ID: ShortcutTogglePreview, Scope: ShortcutScopeApp, Context: ShortcutContextGallery, Fixed: true},
		{ID: ShortcutMoveLeft, Scope: ShortcutScopeApp, Context: ShortcutContextGallery, Fixed: true, Repeat: true},
		{ID: ShortcutMoveRight, Scope: ShortcutScopeApp, Context: ShortcutContextGallery, Fixed: true, Repeat: true},
		{ID: ShortcutMoveUp, Scope: ShortcutScopeApp, Context: ShortcutContextGallery, Fixed: true, Repeat: true},
		{ID: ShortcutMoveDown, Scope: ShortcutScopeApp, Context: ShortcutContextGallery, Fixed: true, Repeat: true},
		{ID: ShortcutDelete, Scope: ShortcutScopeApp, Context: ShortcutContextGallery, Fixed: true},
		{ID: ShortcutDeleteBackspace, Scope: ShortcutScopeApp, Context: ShortcutContextGallery, Fixed: true},

		{ID: ShortcutGalleryPagesClose, Scope: ShortcutScopeApp, Context: ShortcutContextGalleryPages, Fixed: true},
		{ID: ShortcutGalleryPagesPrev, Scope: ShortcutScopeApp, Context: ShortcutContextGalleryPages, Fixed: true, Repeat: true},
		{ID: ShortcutGalleryPagesNext, Scope: ShortcutScopeApp, Context: ShortcutContextGalleryPages, Fixed: true, Repeat: true},
		{ID: ShortcutGalleryPagesPreview, Scope: ShortcutScopeApp, Context: ShortcutContextGalleryPages, Fixed: true},

		{ID: ShortcutPreviewClose, Scope: ShortcutScopeApp, Context: ShortcutContextPreview, Fixed: true},
		{ID: ShortcutPreviewToggleClose, Scope: ShortcutScopeApp, Context: ShortcutContextPreview, Fixed: true},
		{ID: ShortcutPreviewZoomIn, Scope: ShortcutScopeApp, Context: ShortcutContextPreview, Fixed: true},
		{ID: ShortcutPreviewZoomOut, Scope: ShortcutScopeApp, Context: ShortcutContextPreview, Fixed: true},
		{ID: ShortcutPreviewZoomFit, Scope: ShortcutScopeApp, Context: ShortcutContextPreview, Fixed: true},
		{ID: ShortcutPreviewZoomActual, Scope: ShortcutScopeApp, Context: ShortcutContextPreview, Fixed: true},
		{ID: ShortcutPreviewPrev, Scope: ShortcutScopeApp, Context: ShortcutContextPreview, Fixed: true, Repeat: true},
		{ID: ShortcutPreviewNext, Scope: ShortcutScopeApp, Context: ShortcutContextPreview, Fixed: true, Repeat: true},
		{ID: ShortcutPreviewPrevPage, Scope: ShortcutScopeApp, Context: ShortcutContextPreview, Fixed: true, Repeat: true},
		{ID: ShortcutPreviewNextPage, Scope: ShortcutScopeApp, Context: ShortcutContextPreview, Fixed: true, Repeat: true},
		{ID: ShortcutPreviewDelete, Scope: ShortcutScopeApp, Context: ShortcutContextPreview, Fixed: true},
		{ID: ShortcutPreviewDeleteBackspace, Scope: ShortcutScopeApp, Context: ShortcutContextPreview, Fixed: true},

		{ID: ShortcutCanvasToolSelect, Scope: ShortcutScopeApp, Context: ShortcutContextCanvas, Fixed: true},
		{ID: ShortcutCanvasToolPan, Scope: ShortcutScopeApp, Context: ShortcutContextCanvas, Fixed: true},
		{ID: ShortcutCanvasToolBrush, Scope: ShortcutScopeApp, Context: ShortcutContextCanvas, Fixed: true},
		{ID: ShortcutCanvasToolEraser, Scope: ShortcutScopeApp, Context: ShortcutContextCanvas, Fixed: true},
		{ID: ShortcutCanvasUndo, Scope: ShortcutScopeApp, Context: ShortcutContextCanvas, Fixed: true},
		{ID: ShortcutCanvasRedo, Scope: ShortcutScopeApp, Context: ShortcutContextCanvas, Fixed: true},
		{ID: ShortcutCanvasGroup, Scope: ShortcutScopeApp, Context: ShortcutContextCanvas, Fixed: true},
		{ID: ShortcutCanvasUngroup, Scope: ShortcutScopeApp, Context: ShortcutContextCanvas, Fixed: true},
		{ID: ShortcutCanvasDelete, Scope: ShortcutScopeApp, Context: ShortcutContextCanvas, Fixed: true},
		{ID: ShortcutCanvasDeleteBackspace, Scope: ShortcutScopeApp, Context: ShortcutContextCanvas, Fixed: true},
		{ID: ShortcutCanvasDismiss, Scope: ShortcutScopeApp, Context: ShortcutContextCanvas, Fixed: true},
		{ID: ShortcutCanvasHoldPan, Scope: ShortcutScopeApp, Context: ShortcutContextCanvas, Fixed: true},

		{ID: ShortcutCanvasDrawToolPin, Scope: ShortcutScopeApp, Context: ShortcutContextCanvasDraw, Fixed: true},
		{ID: ShortcutCanvasDrawToolBrush, Scope: ShortcutScopeApp, Context: ShortcutContextCanvasDraw, Fixed: true},
		{ID: ShortcutCanvasDrawToolArrow, Scope: ShortcutScopeApp, Context: ShortcutContextCanvasDraw, Fixed: true},
		{ID: ShortcutCanvasDrawToolText, Scope: ShortcutScopeApp, Context: ShortcutContextCanvasDraw, Fixed: true},
		{ID: ShortcutCanvasDrawToolEraser, Scope: ShortcutScopeApp, Context: ShortcutContextCanvasDraw, Fixed: true},
		{ID: ShortcutCanvasDrawToolPan, Scope: ShortcutScopeApp, Context: ShortcutContextCanvasDraw, Fixed: true},
		{ID: ShortcutCanvasDrawUndo, Scope: ShortcutScopeApp, Context: ShortcutContextCanvasDraw, Fixed: true},
		{ID: ShortcutCanvasDrawRedo, Scope: ShortcutScopeApp, Context: ShortcutContextCanvasDraw, Fixed: true},
		{ID: ShortcutCanvasDrawDismiss, Scope: ShortcutScopeApp, Context: ShortcutContextCanvasDraw, Fixed: true},
		{ID: ShortcutCanvasDrawHoldPan, Scope: ShortcutScopeApp, Context: ShortcutContextCanvasDraw, Fixed: true},
	}
}

type ShortcutSection struct {
	Key  string
	Defs []ShortcutDef
}

var shortcutSectionOrder = []ShortcutContext{
	ShortcutContextGlobal,
	ShortcutContextApp,
	ShortcutContextGallery,
	ShortcutContextGalleryPages,
	ShortcutContextPreview,
	ShortcutContextCanvas,
	ShortcutContextCanvasDraw,
}

func ShortcutSections() []ShortcutSection {
	byKey := make(map[ShortcutContext][]ShortcutDef, len(shortcutSectionOrder))
	for _, def := range ShortcutCatalog() {
		ctx := def.Context
		if ctx == "" {
			if def.Scope == ShortcutScopeGlobal {
				ctx = ShortcutContextGlobal
			} else {
				ctx = ShortcutContextApp
			}
		}
		byKey[ctx] = append(byKey[ctx], def)
	}
	sections := make([]ShortcutSection, 0, len(shortcutSectionOrder))
	for _, key := range shortcutSectionOrder {
		if defs := byKey[key]; len(defs) > 0 {
			sections = append(sections, ShortcutSection{Key: key, Defs: defs})
		}
	}
	return sections
}

func ShortcutDefsForContext(ctx ShortcutContext) []ShortcutDef {
	var out []ShortcutDef
	for _, def := range ShortcutCatalog() {
		if def.Context == ctx {
			out = append(out, def)
		}
	}
	return out
}

func ShortcutContextsConflict(a, b ShortcutContext) bool {
	if a == "" || b == "" || a == ShortcutContextGlobal || b == ShortcutContextGlobal || a == ShortcutContextApp || b == ShortcutContextApp {
		return true
	}
	return a == b
}

func shortcutDefFor(id string) (ShortcutDef, bool) {
	for _, def := range ShortcutCatalog() {
		if def.ID == id {
			return def, true
		}
	}
	return ShortcutDef{}, false
}

func ShortcutContextFor(id string) ShortcutContext {
	if def, ok := shortcutDefFor(id); ok && def.Context != "" {
		return def.Context
	}
	return ShortcutContextApp
}

func IsFixedShortcut(id string) bool {
	def, ok := shortcutDefFor(id)
	return ok && def.Fixed
}

func ShortcutScopeFor(id string) ShortcutScope {
	if def, ok := shortcutDefFor(id); ok && def.Scope != "" {
		return def.Scope
	}
	return ShortcutScopeApp
}

func IsGlobalShortcut(id string) bool {
	return ShortcutScopeFor(id) == ShortcutScopeGlobal
}

type ShortcutSettings struct {
	Bindings map[string]string `json:"bindings"`
}

var defaultShortcutBindings = func() map[string]string {
	settingsAccel := "CmdOrCtrl+I"
	if runtime.GOOS == "darwin" {
		settingsAccel = "CmdOrCtrl+,"
	}
	return map[string]string{
		ShortcutCaptureArea:       "Alt+A",
		ShortcutCaptureFullscreen: "Alt+S",
		ShortcutCaptureWindow:     "Alt+W",
		ShortcutToggleMainWindow:  "Alt+B",
		ShortcutOpenSettings:      settingsAccel,
		ShortcutLogs:              "CmdOrCtrl+L",
		ShortcutReload:            "CmdOrCtrl+R",
		ShortcutForceReload:       "CmdOrCtrl+Shift+R",
		ShortcutFullscreen:        "F11",
		ShortcutQuit:              "CmdOrCtrl+Q",
		ShortcutCloseWindow:       "CmdOrCtrl+W",
		ShortcutNewWindow:         "CmdOrCtrl+N",
		ShortcutZoomIn:            "CmdOrCtrl+=",
		ShortcutZoomOut:           "CmdOrCtrl+-",
		ShortcutZoomReset:         "CmdOrCtrl+0",
		ShortcutToggleSidebar:     "CmdOrCtrl+Shift+B",
		ShortcutToggleInspector:   "CmdOrCtrl+Shift+I",
		ShortcutHistoryBack:       "CmdOrCtrl+[",
		ShortcutHistoryForward:    "CmdOrCtrl+]",

		ShortcutSearch:          "CmdOrCtrl+F",
		ShortcutCopy:            "CmdOrCtrl+C",
		ShortcutPaste:           "CmdOrCtrl+V",
		ShortcutSelectAll:       "CmdOrCtrl+A",
		ShortcutDismiss:         "Escape",
		ShortcutTogglePreview:   "Space",
		ShortcutMoveLeft:        "Left",
		ShortcutMoveRight:       "Right",
		ShortcutMoveUp:          "Up",
		ShortcutMoveDown:        "Down",
		ShortcutDelete:          "Delete",
		ShortcutDeleteBackspace: "Backspace",

		ShortcutGalleryPagesClose:   "Escape",
		ShortcutGalleryPagesPrev:    "Left",
		ShortcutGalleryPagesNext:    "Right",
		ShortcutGalleryPagesPreview: "Space",

		ShortcutPreviewClose:           "Escape",
		ShortcutPreviewToggleClose:     "Space",
		ShortcutPreviewZoomIn:          "=",
		ShortcutPreviewZoomOut:         "-",
		ShortcutPreviewZoomFit:         "0",
		ShortcutPreviewZoomActual:      "1",
		ShortcutPreviewPrev:            "Left",
		ShortcutPreviewNext:            "Right",
		ShortcutPreviewPrevPage:        "Up",
		ShortcutPreviewNextPage:        "Down",
		ShortcutPreviewDelete:          "Delete",
		ShortcutPreviewDeleteBackspace: "Backspace",

		ShortcutCanvasToolSelect:      "V",
		ShortcutCanvasToolPan:         "H",
		ShortcutCanvasToolBrush:       "B",
		ShortcutCanvasToolEraser:      "E",
		ShortcutCanvasUndo:            "CmdOrCtrl+Z",
		ShortcutCanvasRedo:            "CmdOrCtrl+Shift+Z",
		ShortcutCanvasGroup:           "CmdOrCtrl+G",
		ShortcutCanvasUngroup:         "CmdOrCtrl+Shift+G",
		ShortcutCanvasDelete:          "Delete",
		ShortcutCanvasDeleteBackspace: "Backspace",
		ShortcutCanvasDismiss:         "Escape",
		ShortcutCanvasHoldPan:         "Space",

		ShortcutCanvasDrawToolPin:    "M",
		ShortcutCanvasDrawToolBrush:  "B",
		ShortcutCanvasDrawToolArrow:  "A",
		ShortcutCanvasDrawToolText:   "T",
		ShortcutCanvasDrawToolEraser: "E",
		ShortcutCanvasDrawToolPan:    "H",
		ShortcutCanvasDrawUndo:       "CmdOrCtrl+Z",
		ShortcutCanvasDrawRedo:       "CmdOrCtrl+Shift+Z",
		ShortcutCanvasDrawDismiss:    "Escape",
		ShortcutCanvasDrawHoldPan:    "Space",
	}
}()

func DefaultShortcutSettings() ShortcutSettings {
	bindings := make(map[string]string, len(defaultShortcutBindings))
	for id, accel := range defaultShortcutBindings {
		bindings[id] = accel
	}
	return ShortcutSettings{Bindings: bindings}
}

func NormalizeShortcutSettings(in ShortcutSettings) ShortcutSettings {
	out := DefaultShortcutSettings()
	if in.Bindings == nil {
		return out
	}
	for id, accel := range in.Bindings {
		if _, ok := out.Bindings[id]; !ok || IsFixedShortcut(id) {
			continue
		}
		norm := NormalizeAccelerator(accel)
		out.Bindings[id] = norm
	}
	return out
}

func ShortcutConflict(settings ShortcutSettings, id, accel string) string {
	norm := NormalizeAccelerator(accel)
	if id == "" || norm == "" {
		return ""
	}
	targetCtx := ShortcutContextFor(id)
	bindings := NormalizeShortcutSettings(settings).Bindings
	for _, def := range ShortcutCatalog() {
		other := def.ID
		value := bindings[other]
		if other == id || value == "" {
			continue
		}
		if !ShortcutContextsConflict(targetCtx, def.Context) {
			continue
		}
		if strings.EqualFold(value, norm) {
			return other
		}
	}
	return ""
}

func ValidateShortcutSettings(in ShortcutSettings) error {
	norm := NormalizeShortcutSettings(in)
	defs := ShortcutCatalog()
	for i := range defs {
		idA := defs[i].ID
		accelA := norm.Bindings[idA]
		if accelA == "" {
			continue
		}
		for j := i + 1; j < len(defs); j++ {
			idB := defs[j].ID
			accelB := norm.Bindings[idB]
			if accelB == "" {
				continue
			}
			if !ShortcutContextsConflict(defs[i].Context, defs[j].Context) {
				continue
			}
			if strings.EqualFold(accelA, accelB) {
				return fmt.Errorf("shortcut conflict: %s and %s both use %s", idA, idB, accelB)
			}
		}
	}
	return nil
}

func (s ShortcutSettings) Accelerator(id string) string {
	if IsFixedShortcut(id) {
		return defaultShortcutBindings[id]
	}
	if s.Bindings != nil {
		if v, ok := s.Bindings[id]; ok {
			return NormalizeAccelerator(v)
		}
	}
	return defaultShortcutBindings[id]
}

func NormalizeAccelerator(accel string) string {
	accel = strings.TrimSpace(accel)
	if accel == "" {
		return ""
	}
	parts := strings.Split(accel, "+")
	var ctrl, alt, shift, meta bool
	var key string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		low := strings.ToLower(p)
		switch low {
		case "ctrl", "control":
			ctrl = true
		case "cmdorctrl", "cmd", "command", "meta", "super":
			meta = true
		case "alt", "option", "opt":
			alt = true
		case "shift":
			shift = true
		default:
			key = p
		}
	}
	if key == "" {
		return ""
	}
	if len(key) == 1 {
		r := []rune(key)[0]
		if unicode.IsLetter(r) {
			key = strings.ToUpper(key)
		}
	}
	lowKey := strings.ToLower(key)
	switch lowKey {
	case "cmdorctrl", "ctrl", "control", "cmd", "command", "meta", "super", "alt", "option", "shift":
		return ""
	case "comma":
		key = ","
	case "equal", "plus":
		key = "="
	case "minus":
		key = "-"
	}
	var out []string
	if meta {
		out = append(out, "CmdOrCtrl")
	}
	if ctrl && !meta {
		out = append(out, "Ctrl")
	}
	if alt {
		out = append(out, "Alt")
	}
	if shift {
		out = append(out, "Shift")
	}
	out = append(out, key)
	return strings.Join(out, "+")
}

func AcceleratorKeys(accel string) []string {
	accel = NormalizeAccelerator(accel)
	if accel == "" {
		return nil
	}
	darwin := runtime.GOOS == "darwin"
	parts := strings.Split(accel, "+")
	keys := make([]string, 0, len(parts))
	for _, p := range parts {
		switch strings.ToLower(p) {
		case "cmdorctrl":
			if darwin {
				keys = append(keys, "⌘")
			} else {
				keys = append(keys, "Ctrl")
			}
		case "ctrl":
			if darwin {
				keys = append(keys, "⌃")
			} else {
				keys = append(keys, "Ctrl")
			}
		case "alt":
			if darwin {
				keys = append(keys, "⌥")
			} else {
				keys = append(keys, "Alt")
			}
		case "shift":
			if darwin {
				keys = append(keys, "⇧")
			} else {
				keys = append(keys, "Shift")
			}
		default:
			keys = append(keys, shortcutKeyDisplay(p))
		}
	}
	return keys
}

func AcceleratorDisplay(accel string) string {
	keys := AcceleratorKeys(accel)
	if len(keys) == 0 {
		return ""
	}
	if runtime.GOOS == "darwin" {
		return strings.Join(keys, "")
	}
	return strings.Join(keys, "+")
}

func shortcutKeyDisplay(key string) string {
	switch strings.ToLower(key) {
	case "escape", "esc":
		return "Esc"
	case "space":
		return "Space"
	case "left":
		return "←"
	case "right":
		return "→"
	case "up":
		return "↑"
	case "down":
		return "↓"
	case "pageup", "page-up":
		return "Page ↑"
	case "pagedown", "page-down":
		return "Page ↓"
	}
	return key
}
