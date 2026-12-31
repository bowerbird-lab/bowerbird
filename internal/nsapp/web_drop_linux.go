//go:build linux && !android

package nsapp

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf16"
	"unsafe"

	"bowerbird/core"
	"bowerbird/pkg/ingest"

	"github.com/ebitengine/purego"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

const (
	linuxGDKActionCopy uint32 = 1
	linuxGDKActionMove uint32 = 2
	linuxGDKActionLink uint32 = 4

	linuxGTKPhaseCapture int32 = 1
	linuxGTKPhaseBubble  int32 = 2

	linuxDropReadChunk      uintptr = 64 << 10
	linuxDropMaxTextBytes           = 4 << 20
	linuxDropMaxImageBytes          = 64 << 20
	linuxMainWindowTitle            = "Bowerbird"
)

var linuxImageMIMEPriority = []struct {
	mime string
	ext  string
}{
	{mime: "image/png", ext: "png"},
	{mime: "image/webp", ext: "webp"},
	{mime: "image/jpeg", ext: "jpg"},
	{mime: "image/jpg", ext: "jpg"},
	{mime: "image/gif", ext: "gif"},
	{mime: "image/avif", ext: "avif"},
	{mime: "image/bmp", ext: "bmp"},
	{mime: "image/tiff", ext: "tiff"},
	{mime: "image/svg+xml", ext: "svg"},
}

type linuxWebDropReg struct {
	id             uintptr
	ws             atomic.Pointer[Workspace]
	allowed        atomic.Bool
	xid            atomic.Uint64
	removed        atomic.Bool
	attachedWin    uintptr
	captureCtrl    uintptr
	bubbleCtrl     uintptr
	destroyHandler uint64
}

type linuxDropReadState struct {
	reg      *linuxWebDropReg
	drop     uintptr
	action   uint32
	offered  []string
	plan     []string
	index    int
	results  map[string][]byte
}

var (
	linuxWebDropInitOnce sync.Once
	linuxWebDropReady    bool

	linuxGlibLib    uintptr
	linuxGobjectLib uintptr
	linuxGioLib     uintptr
	linuxGtkLib     uintptr

	lwdGIdleAdd                func(uintptr, uintptr) uint32
	lwdGBytesGetData           func(uintptr, *uintptr) uintptr
	lwdGBytesUnref             func(uintptr)
	lwdGObjectRef              func(uintptr) uintptr
	lwdGObjectUnref            func(uintptr)
	lwdGSignalConnectData      func(uintptr, *byte, uintptr, uintptr, uintptr, int32) uint64
	lwdGSignalHandlerDisconn   func(uintptr, uint64)
	lwdGTypeCheckInstanceIsA   func(uintptr, uintptr) int32
	lwdGListModelGetNItems     func(uintptr) uint32
	lwdGListModelGetItem       func(uintptr, uint32) uintptr
	lwdGInputStreamReadAsync   func(uintptr, uintptr, int32, uintptr, uintptr, uintptr)
	lwdGInputStreamReadFinish  func(uintptr, uintptr, uintptr) uintptr
	lwdGInputStreamCloseAsync  func(uintptr, int32, uintptr, uintptr, uintptr)
	lwdGdkDisplayGetDefault    func() uintptr
	lwdGdkDisplayGetClipboard  func(uintptr) uintptr
	lwdGdkClipboardGetFormats  func(uintptr) uintptr
	lwdGdkClipboardReadAsync   func(uintptr, *uintptr, int32, uintptr, uintptr, uintptr)
	lwdGdkClipboardReadFinish  func(uintptr, uintptr, uintptr, uintptr) uintptr
	lwdGtkWindowGetToplevels   func() uintptr
	lwdGtkWindowGetTitle       func(uintptr) uintptr
	lwdGtkWidgetGetVisible     func(uintptr) int32
	lwdGtkWidgetAddController  func(uintptr, uintptr)
	lwdGtkWidgetRemController  func(uintptr, uintptr)
	lwdGtkNativeGetSurface     func(uintptr) uintptr
	lwdGtkCtrlSetPhase         func(uintptr, int32)
	lwdGtkDropTargetAsyncNew   func(uintptr, uint32) uintptr
	lwdGdkDropGetFormats       func(uintptr) uintptr
	lwdGdkDropGetActions       func(uintptr) uint32
	lwdGdkDropGetDrag          func(uintptr) uintptr
	lwdGdkDropFinish           func(uintptr, uint32)
	lwdGdkDropReadAsync        func(uintptr, *uintptr, int32, uintptr, uintptr, uintptr)
	lwdGdkDropReadFinish       func(uintptr, uintptr, uintptr, uintptr) uintptr
	lwdGdkFormatsGetMimeTypes  func(uintptr, *uintptr) uintptr
	lwdGdkX11SurfaceGetType    func() uintptr
	lwdGdkX11SurfaceGetXID     func(uintptr) uint64

	lwdCBIdleDispatch      uintptr
	lwdCBAsyncReady        uintptr
	lwdCBToplevelsChanged  uintptr
	lwdCBWinDestroy        uintptr
	lwdCBCaptureAccept     uintptr
	lwdCBBubbleAccept      uintptr
	lwdCBDragMotion        uintptr
	lwdCBDragLeave         uintptr
	lwdCBDrop              uintptr

	lwdIdleMu    sync.Mutex
	lwdIdleSeq   uintptr
	lwdIdleFuncs = map[uintptr]func(){}

	lwdAsyncMu    sync.Mutex
	lwdAsyncSeq   uintptr
	lwdAsyncFuncs = map[uintptr]func(source, result uintptr){}

	lwdRegMu            sync.RWMutex
	lwdRegSeq           uintptr
	lwdRegs             = map[uintptr]*linuxWebDropReg{}
	lwdToplevelsWatched bool
)

func bindWebDropSupport(cx *nsgocore.Scope, ws *Workspace) {
	if cx == nil || ws == nil {
		return
	}
	reg := registerLinuxWebDrop(ws)
	cx.Effect(func() {
		allowed := ws.CurrentDropDestination().Kind != ingest.DestReject
		reg.allowed.Store(allowed)

		nh, ok := desktop.NativeWindow(cx)
		_ = desktop.PortalParent(cx)
		_ = cx.Env().Lifecycle()
		if ok && nh.Kind == desktop.NativeHandleX11 && nh.Handle != 0 {
			reg.xid.Store(uint64(nh.Handle))
		}
		if !initLinuxWebDropRuntime() || lwdGdkDisplayGetDefault() == 0 {
			return
		}
		runOnLinuxWebDropMain(reconcileLinuxWebDropTargets)
	})
	cx.Cleanup(func() {
		reg.removed.Store(true)
		reg.ws.Store(nil)
		unregisterLinuxWebDrop(reg.id)
		if !linuxWebDropReady || lwdGdkDisplayGetDefault == nil || lwdGdkDisplayGetDefault() == 0 {
			return
		}
		runOnLinuxWebDropMain(func() {
			detachLinuxWebDropReg(reg)
		})
	})
}

func registerLinuxWebDrop(ws *Workspace) *linuxWebDropReg {
	lwdRegMu.Lock()
	lwdRegSeq++
	id := lwdRegSeq
	reg := &linuxWebDropReg{id: id}
	reg.ws.Store(ws)
	lwdRegs[id] = reg
	lwdRegMu.Unlock()
	return reg
}

func unregisterLinuxWebDrop(id uintptr) {
	lwdRegMu.Lock()
	delete(lwdRegs, id)
	lwdRegMu.Unlock()
}

func lookupLinuxWebDrop(id uintptr) *linuxWebDropReg {
	lwdRegMu.RLock()
	reg := lwdRegs[id]
	lwdRegMu.RUnlock()
	if reg == nil || reg.removed.Load() {
		return nil
	}
	return reg
}

func snapshotLinuxWebDropRegs() []*linuxWebDropReg {
	lwdRegMu.RLock()
	out := make([]*linuxWebDropReg, 0, len(lwdRegs))
	for _, reg := range lwdRegs {
		if !reg.removed.Load() {
			out = append(out, reg)
		}
	}
	lwdRegMu.RUnlock()
	return out
}

func initLinuxWebDropRuntime() bool {
	linuxWebDropInitOnce.Do(func() {
		glibLib, err := loadLinuxSharedLib("libglib-2.0.so.0", "libglib-2.0.so")
		if err != nil {
			core.LogDragTrace("linux-web-drop", fmt.Sprintf("init failed: %v", err))
			return
		}
		gobjectLib, err := loadLinuxSharedLib("libgobject-2.0.so.0", "libgobject-2.0.so")
		if err != nil {
			core.LogDragTrace("linux-web-drop", fmt.Sprintf("init failed: %v", err))
			return
		}
		gioLib, err := loadLinuxSharedLib("libgio-2.0.so.0", "libgio-2.0.so")
		if err != nil {
			core.LogDragTrace("linux-web-drop", fmt.Sprintf("init failed: %v", err))
			return
		}
		gtkLib, err := loadLinuxSharedLib("libgtk-4.so.1", "libgtk-4.so.0", "libgtk-4.so")
		if err != nil {
			core.LogDragTrace("linux-web-drop", fmt.Sprintf("init failed: %v", err))
			return
		}
		linuxGlibLib = glibLib
		linuxGobjectLib = gobjectLib
		linuxGioLib = gioLib
		linuxGtkLib = gtkLib

		required := []struct {
			fn   any
			lib  uintptr
			name string
		}{
			{&lwdGIdleAdd, glibLib, "g_idle_add"},
			{&lwdGBytesGetData, glibLib, "g_bytes_get_data"},
			{&lwdGBytesUnref, glibLib, "g_bytes_unref"},
			{&lwdGObjectRef, gobjectLib, "g_object_ref"},
			{&lwdGObjectUnref, gobjectLib, "g_object_unref"},
			{&lwdGSignalConnectData, gobjectLib, "g_signal_connect_data"},
			{&lwdGSignalHandlerDisconn, gobjectLib, "g_signal_handler_disconnect"},
			{&lwdGTypeCheckInstanceIsA, gobjectLib, "g_type_check_instance_is_a"},
			{&lwdGListModelGetNItems, gioLib, "g_list_model_get_n_items"},
			{&lwdGListModelGetItem, gioLib, "g_list_model_get_item"},
			{&lwdGInputStreamReadAsync, gioLib, "g_input_stream_read_bytes_async"},
			{&lwdGInputStreamReadFinish, gioLib, "g_input_stream_read_bytes_finish"},
			{&lwdGInputStreamCloseAsync, gioLib, "g_input_stream_close_async"},
			{&lwdGdkDisplayGetDefault, gtkLib, "gdk_display_get_default"},
			{&lwdGdkDisplayGetClipboard, gtkLib, "gdk_display_get_clipboard"},
			{&lwdGdkClipboardGetFormats, gtkLib, "gdk_clipboard_get_formats"},
			{&lwdGdkClipboardReadAsync, gtkLib, "gdk_clipboard_read_async"},
			{&lwdGdkClipboardReadFinish, gtkLib, "gdk_clipboard_read_finish"},
			{&lwdGtkWindowGetToplevels, gtkLib, "gtk_window_get_toplevels"},
			{&lwdGtkWindowGetTitle, gtkLib, "gtk_window_get_title"},
			{&lwdGtkWidgetGetVisible, gtkLib, "gtk_widget_get_visible"},
			{&lwdGtkWidgetAddController, gtkLib, "gtk_widget_add_controller"},
			{&lwdGtkWidgetRemController, gtkLib, "gtk_widget_remove_controller"},
			{&lwdGtkNativeGetSurface, gtkLib, "gtk_native_get_surface"},
			{&lwdGtkCtrlSetPhase, gtkLib, "gtk_event_controller_set_propagation_phase"},
			{&lwdGtkDropTargetAsyncNew, gtkLib, "gtk_drop_target_async_new"},
			{&lwdGdkDropGetFormats, gtkLib, "gdk_drop_get_formats"},
			{&lwdGdkDropGetActions, gtkLib, "gdk_drop_get_actions"},
			{&lwdGdkDropGetDrag, gtkLib, "gdk_drop_get_drag"},
			{&lwdGdkDropFinish, gtkLib, "gdk_drop_finish"},
			{&lwdGdkDropReadAsync, gtkLib, "gdk_drop_read_async"},
			{&lwdGdkDropReadFinish, gtkLib, "gdk_drop_read_finish"},
			{&lwdGdkFormatsGetMimeTypes, gtkLib, "gdk_content_formats_get_mime_types"},
		}
		for _, item := range required {
			if _, symErr := purego.Dlsym(item.lib, item.name); symErr != nil {
				core.LogDragTrace("linux-web-drop", fmt.Sprintf("missing symbol %s: %v", item.name, symErr))
				return
			}
			purego.RegisterLibFunc(item.fn, item.lib, item.name)
		}

		// Wayland-only GTK4 builds omit X11 surface symbols.
		if _, err := purego.Dlsym(gtkLib, "gdk_x11_surface_get_type"); err == nil {
			if _, err := purego.Dlsym(gtkLib, "gdk_x11_surface_get_xid"); err == nil {
				purego.RegisterLibFunc(&lwdGdkX11SurfaceGetType, gtkLib, "gdk_x11_surface_get_type")
				purego.RegisterLibFunc(&lwdGdkX11SurfaceGetXID, gtkLib, "gdk_x11_surface_get_xid")
			}
		}

		lwdCBIdleDispatch = purego.NewCallback(linuxIdleDispatchCB)
		lwdCBAsyncReady = purego.NewCallback(linuxAsyncReadyCB)
		lwdCBToplevelsChanged = purego.NewCallback(linuxToplevelsChangedCB)
		lwdCBWinDestroy = purego.NewCallback(linuxWinDestroyCB)
		lwdCBCaptureAccept = purego.NewCallback(linuxCaptureAcceptCB)
		lwdCBBubbleAccept = purego.NewCallback(linuxBubbleAcceptCB)
		lwdCBDragMotion = purego.NewCallback(linuxDragMotionCB)
		lwdCBDragLeave = purego.NewCallback(linuxDragLeaveCB)
		lwdCBDrop = purego.NewCallback(linuxDropCB)

		linuxWebDropReady = true
	})
	return linuxWebDropReady
}

func loadLinuxSharedLib(candidates ...string) (uintptr, error) {
	var last error
	for _, candidate := range candidates {
		h, err := purego.Dlopen(candidate, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err == nil {
			return h, nil
		}
		last = err
	}
	return 0, last
}

func linuxCStr(s string) *byte {
	b := make([]byte, len(s)+1)
	copy(b, s)
	return &b[0]
}

func linuxCPtr(p uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&p))
}

func linuxGoString(ptr uintptr) string {
	if ptr == 0 {
		return ""
	}
	p := (*byte)(linuxCPtr(ptr))
	var n int
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	if n == 0 {
		return ""
	}
	return string(unsafe.Slice(p, n))
}

func linuxIdleDispatchCB(id uintptr) int32 {
	lwdIdleMu.Lock()
	fn := lwdIdleFuncs[id]
	delete(lwdIdleFuncs, id)
	lwdIdleMu.Unlock()
	if fn != nil {
		fn()
	}
	return 0
}

func runOnLinuxWebDropMain(fn func()) {
	if fn == nil || lwdGIdleAdd == nil || lwdCBIdleDispatch == 0 {
		return
	}
	lwdIdleMu.Lock()
	lwdIdleSeq++
	id := lwdIdleSeq
	lwdIdleFuncs[id] = fn
	lwdIdleMu.Unlock()
	lwdGIdleAdd(lwdCBIdleDispatch, id)
}

func linuxAsyncReadyCB(source, result, id uintptr) {
	lwdAsyncMu.Lock()
	fn := lwdAsyncFuncs[id]
	delete(lwdAsyncFuncs, id)
	lwdAsyncMu.Unlock()
	if fn != nil {
		fn(source, result)
	}
}

func registerLinuxAsync(fn func(source, result uintptr)) uintptr {
	lwdAsyncMu.Lock()
	lwdAsyncSeq++
	id := lwdAsyncSeq
	lwdAsyncFuncs[id] = fn
	lwdAsyncMu.Unlock()
	return id
}

func linuxToplevelsChangedCB(_ uintptr, _, _, _ uint32, _ uintptr) {
	reconcileLinuxWebDropTargets()
}

func linuxWinDestroyCB(win, regID uintptr) {
	lwdRegMu.RLock()
	reg := lwdRegs[regID]
	lwdRegMu.RUnlock()
	if reg == nil {
		return
	}
	if reg.attachedWin == win {
		reg.attachedWin = 0
		reg.captureCtrl = 0
		reg.bubbleCtrl = 0
		reg.destroyHandler = 0
	}
}

func connectLinuxSignal(instance uintptr, name string, cb, data uintptr) uint64 {
	cName := linuxCStr(name)
	id := lwdGSignalConnectData(instance, cName, cb, data, 0, 0)
	runtime.KeepAlive(cName)
	return id
}

func listVisibleLinuxToplevels() []uintptr {
	toplevels := lwdGtkWindowGetToplevels()
	if toplevels == 0 {
		return nil
	}
	n := lwdGListModelGetNItems(toplevels)
	out := make([]uintptr, 0, n)
	for i := range n {
		win := lwdGListModelGetItem(toplevels, i)
		if win == 0 {
			continue
		}
		visible := lwdGtkWidgetGetVisible(win) != 0
		lwdGObjectUnref(win)
		if visible {
			out = append(out, win)
		}
	}
	return out
}

func isLinuxToplevelAlive(target uintptr) bool {
	if target == 0 {
		return false
	}
	toplevels := lwdGtkWindowGetToplevels()
	if toplevels == 0 {
		return false
	}
	n := lwdGListModelGetNItems(toplevels)
	for i := range n {
		win := lwdGListModelGetItem(toplevels, i)
		if win == 0 {
			continue
		}
		lwdGObjectUnref(win)
		if win == target {
			return true
		}
	}
	return false
}

func linuxWindowXID(win uintptr) uint64 {
	if win == 0 || lwdGdkX11SurfaceGetType == nil || lwdGdkX11SurfaceGetXID == nil {
		return 0
	}
	surf := lwdGtkNativeGetSurface(win)
	if surf == 0 {
		return 0
	}
	if lwdGTypeCheckInstanceIsA(surf, lwdGdkX11SurfaceGetType()) == 0 {
		return 0
	}
	return lwdGdkX11SurfaceGetXID(surf)
}

func reconcileLinuxWebDropTargets() {
	if !linuxWebDropReady || lwdGdkDisplayGetDefault() == 0 {
		return
	}
	if !lwdToplevelsWatched {
		if toplevels := lwdGtkWindowGetToplevels(); toplevels != 0 {
			connectLinuxSignal(toplevels, "items-changed", lwdCBToplevelsChanged, 0)
			lwdToplevelsWatched = true
		}
	}

	regs := snapshotLinuxWebDropRegs()
	if len(regs) == 0 {
		return
	}
	visibleWins := listVisibleLinuxToplevels()
	if len(visibleWins) == 0 {
		return
	}

	attachedWins := make(map[uintptr]bool, len(regs))
	unattached := make([]*linuxWebDropReg, 0, len(regs))
	for _, reg := range regs {
		if reg.attachedWin != 0 && isLinuxToplevelAlive(reg.attachedWin) {
			attachedWins[reg.attachedWin] = true
			continue
		}
		reg.attachedWin = 0
		reg.captureCtrl = 0
		reg.bubbleCtrl = 0
		reg.destroyHandler = 0
		unattached = append(unattached, reg)
	}
	if len(unattached) == 0 {
		return
	}

	remaining := make([]*linuxWebDropReg, 0, len(unattached))
	for _, reg := range unattached {
		xid := reg.xid.Load()
		if xid == 0 {
			remaining = append(remaining, reg)
			continue
		}
		matched := false
		for _, win := range visibleWins {
			if attachedWins[win] {
				continue
			}
			if linuxWindowXID(win) == xid {
				attachLinuxWebDropControllers(reg, win, "x11")
				attachedWins[win] = true
				matched = true
				break
			}
		}
		if !matched {
			remaining = append(remaining, reg)
		}
	}

	for _, reg := range remaining {
		for _, win := range visibleWins {
			if attachedWins[win] {
				continue
			}
			if linuxGoString(lwdGtkWindowGetTitle(win)) == linuxMainWindowTitle {
				attachLinuxWebDropControllers(reg, win, "title")
				attachedWins[win] = true
				break
			}
		}
	}
}

func attachLinuxWebDropControllers(reg *linuxWebDropReg, win uintptr, matchKind string) {
	if reg == nil || win == 0 || reg.removed.Load() {
		return
	}
	actions := linuxGDKActionCopy | linuxGDKActionMove | linuxGDKActionLink

	// Capture intercepts browser drags before NSGo's GtkDropTarget drops remote URIs; bubble handles plain-text URLs after text inputs.
	captureCtrl := lwdGtkDropTargetAsyncNew(0, actions)
	lwdGtkCtrlSetPhase(captureCtrl, linuxGTKPhaseCapture)
	connectLinuxSignal(captureCtrl, "accept", lwdCBCaptureAccept, reg.id)
	connectLinuxSignal(captureCtrl, "drag-enter", lwdCBDragMotion, reg.id)
	connectLinuxSignal(captureCtrl, "drag-motion", lwdCBDragMotion, reg.id)
	connectLinuxSignal(captureCtrl, "drag-leave", lwdCBDragLeave, reg.id)
	connectLinuxSignal(captureCtrl, "drop", lwdCBDrop, reg.id)
	lwdGtkWidgetAddController(win, captureCtrl)

	bubbleCtrl := lwdGtkDropTargetAsyncNew(0, actions)
	lwdGtkCtrlSetPhase(bubbleCtrl, linuxGTKPhaseBubble)
	connectLinuxSignal(bubbleCtrl, "accept", lwdCBBubbleAccept, reg.id)
	connectLinuxSignal(bubbleCtrl, "drag-enter", lwdCBDragMotion, reg.id)
	connectLinuxSignal(bubbleCtrl, "drag-motion", lwdCBDragMotion, reg.id)
	connectLinuxSignal(bubbleCtrl, "drag-leave", lwdCBDragLeave, reg.id)
	connectLinuxSignal(bubbleCtrl, "drop", lwdCBDrop, reg.id)
	lwdGtkWidgetAddController(win, bubbleCtrl)

	reg.destroyHandler = connectLinuxSignal(win, "destroy", lwdCBWinDestroy, reg.id)
	reg.attachedWin = win
	reg.captureCtrl = captureCtrl
	reg.bubbleCtrl = bubbleCtrl
	core.LogDragTrace("linux-web-drop", fmt.Sprintf("attached win=%#x match=%s reg=%d xid=%#x", win, matchKind, reg.id, reg.xid.Load()))
}

func detachLinuxWebDropReg(reg *linuxWebDropReg) {
	if reg == nil || reg.attachedWin == 0 {
		return
	}
	win := reg.attachedWin
	if isLinuxToplevelAlive(win) {
		if reg.captureCtrl != 0 {
			lwdGtkWidgetRemController(win, reg.captureCtrl)
		}
		if reg.bubbleCtrl != 0 {
			lwdGtkWidgetRemController(win, reg.bubbleCtrl)
		}
		if reg.destroyHandler != 0 {
			lwdGSignalHandlerDisconn(win, reg.destroyHandler)
		}
	}
	reg.attachedWin = 0
	reg.captureCtrl = 0
	reg.bubbleCtrl = 0
	reg.destroyHandler = 0
}

func readLinuxFormatsMIMEs(formats uintptr) []string {
	if formats == 0 || lwdGdkFormatsGetMimeTypes == nil {
		return nil
	}
	var n uintptr
	mimesPtr := lwdGdkFormatsGetMimeTypes(formats, &n)
	if mimesPtr == 0 {
		return nil
	}
	var out []string
	for i := uintptr(0); ; i++ {
		ptr := *(*uintptr)(linuxCPtr(mimesPtr + i*unsafe.Sizeof(uintptr(0))))
		if ptr == 0 {
			break
		}
		out = append(out, linuxGoString(ptr))
	}
	return out
}

func readLinuxDropMIMEs(drop uintptr) []string {
	if drop == 0 || lwdGdkDropGetFormats == nil {
		return nil
	}
	return readLinuxFormatsMIMEs(lwdGdkDropGetFormats(drop))
}

func normalizeMIMEType(raw string) string {
	base := strings.TrimSpace(raw)
	if semi := strings.IndexByte(base, ';'); semi >= 0 {
		base = base[:semi]
	}
	return strings.ToLower(strings.TrimSpace(base))
}

func hasExcludedLinuxDropMIME(mimes []string) bool {
	for _, raw := range mimes {
		norm := normalizeMIMEType(raw)
		if strings.HasPrefix(norm, "application/x-nsgo-value") {
			return true
		}
		switch norm {
		case "x-special/gnome-copied-files",
			"x-special/nautilus-clipboard",
			"application/vnd.portal.files",
			"application/vnd.portal.filetransfer":
			return true
		}
	}
	return false
}

func isLinuxCaptureWebMIME(norm string) bool {
	switch norm {
	case "text/html",
		"text/x-moz-url",
		"text/x-moz-url-data",
		"text/x-moz-url-desc",
		"text/x-moz-url-priv",
		"text/_moz_htmlcontext",
		"text/_moz_htmlinfo",
		"chromium/x-web-custom-data",
		"chromium/x-bookmark-entries",
		"application/x-moz-nativeimage",
		"downloadurl":
		return true
	}
	for _, img := range linuxImageMIMEPriority {
		if norm == img.mime {
			return true
		}
	}
	return false
}

func isLinuxPlainTextMIME(norm string) bool {
	switch norm {
	case "text/plain", "utf8_string", "string":
		return true
	}
	return false
}

func shouldAcceptCaptureMIMEs(mimes []string) bool {
	if len(mimes) == 0 || hasExcludedLinuxDropMIME(mimes) {
		return false
	}
	for _, raw := range mimes {
		if isLinuxCaptureWebMIME(normalizeMIMEType(raw)) {
			return true
		}
	}
	return false
}

func shouldAcceptBubbleMIMEs(mimes []string) bool {
	if len(mimes) == 0 || hasExcludedLinuxDropMIME(mimes) || shouldAcceptCaptureMIMEs(mimes) {
		return false
	}
	hasPlain := false
	for _, raw := range mimes {
		norm := normalizeMIMEType(raw)
		if norm == "text/uri-list" {
			return false
		}
		if isLinuxPlainTextMIME(norm) {
			hasPlain = true
		}
	}
	return hasPlain
}

func chooseLinuxDropAction(offered uint32) uint32 {
	switch {
	case offered&linuxGDKActionCopy != 0:
		return linuxGDKActionCopy
	case offered&linuxGDKActionLink != 0:
		return linuxGDKActionLink
	case offered&linuxGDKActionMove != 0:
		return linuxGDKActionMove
	default:
		return linuxGDKActionCopy
	}
}

func linuxDropAccept(regID, drop uintptr, capture bool) int32 {
	reg := lookupLinuxWebDrop(regID)
	if reg == nil || !reg.allowed.Load() || drop == 0 {
		return 0
	}
	if lwdGdkDropGetDrag(drop) != 0 {
		return 0
	}
	mimes := readLinuxDropMIMEs(drop)
	if capture {
		if shouldAcceptCaptureMIMEs(mimes) {
			return 1
		}
		return 0
	}
	if shouldAcceptBubbleMIMEs(mimes) {
		return 1
	}
	return 0
}

func linuxCaptureAcceptCB(_, drop, regID uintptr) int32 {
	return linuxDropAccept(regID, drop, true)
}

func linuxBubbleAcceptCB(_, drop, regID uintptr) int32 {
	return linuxDropAccept(regID, drop, false)
}

func linuxDragMotionCB(_, drop uintptr, _, _ float64, regID uintptr) uint32 {
	reg := lookupLinuxWebDrop(regID)
	if reg == nil || !reg.allowed.Load() || drop == 0 {
		return 0
	}
	if lwdGdkDropGetDrag(drop) != 0 {
		return 0
	}
	return chooseLinuxDropAction(lwdGdkDropGetActions(drop))
}

func linuxDragLeaveCB(_, _ uintptr, _ uintptr) {}

func linuxDropCB(_, drop uintptr, _, _ float64, regID uintptr) int32 {
	reg := lookupLinuxWebDrop(regID)
	if reg == nil || reg.ws.Load() == nil || !reg.allowed.Load() || drop == 0 {
		return 0
	}
	if lwdGdkDropGetDrag(drop) != 0 {
		return 0
	}
	offered := readLinuxDropMIMEs(drop)
	plan := selectLinuxDropMIMEsToRead(offered)
	core.LogDragTrace("linux-web-drop", fmt.Sprintf("drop offered=%v plan=%v", offered, plan))
	if len(plan) == 0 {
		lwdGdkDropFinish(drop, 0)
		return 0
	}
	action := chooseLinuxDropAction(lwdGdkDropGetActions(drop))
	state := &linuxDropReadState{
		reg:     reg,
		drop:    drop,
		action:  action,
		offered: offered,
		plan:    plan,
		results: make(map[string][]byte, len(plan)),
	}
	lwdGObjectRef(drop)
	readNextLinuxDropMIME(state)
	return 1
}

func findFirstExactMIME(offered []string, target string) string {
	for _, raw := range offered {
		if strings.EqualFold(strings.TrimSpace(raw), target) {
			return raw
		}
	}
	return ""
}

func findBestMIME(offered []string, exactPrefs []string, baseType string) string {
	for _, pref := range exactPrefs {
		if found := findFirstExactMIME(offered, pref); found != "" {
			return found
		}
	}
	for _, raw := range offered {
		if normalizeMIMEType(raw) == baseType {
			return raw
		}
	}
	return ""
}

func selectLinuxDropMIMEsToRead(offered []string) []string {
	var plan []string
	seen := make(map[string]bool, 8)
	add := func(m string) {
		if m == "" || seen[m] {
			return
		}
		seen[m] = true
		plan = append(plan, m)
	}

	if m := findFirstExactMIME(offered, "text/x-moz-url"); m != "" {
		add(m)
	} else {
		add(findFirstExactMIME(offered, "text/x-moz-url-data"))
		add(findFirstExactMIME(offered, "text/x-moz-url-desc"))
	}
	add(findFirstExactMIME(offered, "text/uri-list"))
	add(findFirstExactMIME(offered, "DownloadURL"))
	add(findBestMIME(offered, []string{"text/html;charset=utf-8", "text/html"}, "text/html"))

	if m := findBestMIME(offered, []string{"text/plain;charset=utf-8", "text/plain"}, "text/plain"); m != "" {
		add(m)
	} else if m := findFirstExactMIME(offered, "UTF8_STRING"); m != "" {
		add(m)
	} else if m := findFirstExactMIME(offered, "STRING"); m != "" {
		add(m)
	}

	for _, img := range linuxImageMIMEPriority {
		if m := findBestMIME(offered, []string{img.mime}, img.mime); m != "" {
			add(m)
			break
		}
	}
	return plan
}

func linuxDropMIMELimit(mime string) int {
	if strings.HasPrefix(normalizeMIMEType(mime), "image/") {
		return linuxDropMaxImageBytes
	}
	return linuxDropMaxTextBytes
}

func readNextLinuxDropMIME(state *linuxDropReadState) {
	if state.index >= len(state.plan) {
		finalizeLinuxDropRead(state)
		return
	}
	mime := state.plan[state.index]
	state.index++
	limit := linuxDropMIMELimit(mime)

	cMIME := linuxCStr(mime)
	cArray := [2]uintptr{uintptr(unsafe.Pointer(cMIME)), 0}
	cbID := registerLinuxAsync(func(source, result uintptr) {
		stream := lwdGdkDropReadFinish(source, result, 0, 0)
		if stream == 0 {
			core.LogDragTrace("linux-web-drop", fmt.Sprintf("read mime=%s failed", mime))
			readNextLinuxDropMIME(state)
			return
		}
		readLinuxDropStreamChunk(state, mime, stream, limit, nil)
	})
	lwdGdkDropReadAsync(state.drop, &cArray[0], 0, 0, lwdCBAsyncReady, cbID)
	runtime.KeepAlive(cMIME)
	runtime.KeepAlive(&cArray)
}

func readLinuxDropStreamChunk(state *linuxDropReadState, mime string, stream uintptr, limit int, buf []byte) {
	cbID := registerLinuxAsync(func(source, result uintptr) {
		b := lwdGInputStreamReadFinish(source, result, 0)
		if b == 0 {
			closeLinuxDropStream(stream)
			if len(buf) > 0 {
				state.results[mime] = buf
			}
			readNextLinuxDropMIME(state)
			return
		}
		var n uintptr
		ptr := lwdGBytesGetData(b, &n)
		if n == 0 {
			lwdGBytesUnref(b)
			closeLinuxDropStream(stream)
			if len(buf) > 0 {
				state.results[mime] = buf
			}
			readNextLinuxDropMIME(state)
			return
		}
		if ptr == 0 || len(buf)+int(n) > limit {
			lwdGBytesUnref(b)
			closeLinuxDropStream(stream)
			core.LogDragTrace("linux-web-drop", fmt.Sprintf("mime=%s exceeded limit=%d", mime, limit))
			readNextLinuxDropMIME(state)
			return
		}
		buf = append(buf, unsafe.Slice((*byte)(linuxCPtr(ptr)), n)...)
		lwdGBytesUnref(b)
		readLinuxDropStreamChunk(state, mime, stream, limit, buf)
	})
	lwdGInputStreamReadAsync(stream, linuxDropReadChunk, 0, 0, lwdCBAsyncReady, cbID)
}

func closeLinuxDropStream(stream uintptr) {
	lwdGInputStreamCloseAsync(stream, 0, 0, 0, 0)
	lwdGObjectUnref(stream)
}

func finalizeLinuxDropRead(state *linuxDropReadState) {
	payload, fileURIs := buildLinuxWebDropPayload(state.results)
	var ws *Workspace
	if state.reg != nil && !state.reg.removed.Load() {
		ws = state.reg.ws.Load()
	}

	if isActionableWebDrop(payload) {
		lwdGdkDropFinish(state.drop, state.action)
		lwdGObjectUnref(state.drop)
		core.LogDragTrace("linux-web-drop", fmt.Sprintf("dispatch web-drop urls=%d html=%d text=%d image=%d ext=%s title=%q", len(payload.URLs), len(payload.HTML), len(strings.TrimSpace(payload.Text)), len(payload.ImageData), payload.ImageExt, payload.Title))
		if ws != nil {
			ws.postUI(func() {
				if ws.isDisposed() {
					return
				}
				ws.HandleWebDrop(payload, ws.CurrentDropDestination())
			})
		}
		return
	}

	if len(fileURIs) > 0 {
		lwdGdkDropFinish(state.drop, state.action)
		lwdGObjectUnref(state.drop)
		core.LogDragTrace("linux-web-drop", fmt.Sprintf("fallback file-drop uris=%d", len(fileURIs)))
		if ws != nil {
			ws.postUI(func() {
				if ws.isDisposed() {
					return
				}
				ws.HandleDrop(fileURIs, nil, ws.CurrentDropDestination())
			})
		}
		return
	}

	core.LogDragTrace("linux-web-drop", fmt.Sprintf("ignored drop offered=%v read=%d", state.offered, len(state.results)))
	lwdGdkDropFinish(state.drop, 0)
	lwdGObjectUnref(state.drop)
}

func decodeDropText(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	if len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE {
		return decodeUTF16Bytes(raw[2:], binary.LittleEndian)
	}
	if len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF {
		return decodeUTF16Bytes(raw[2:], binary.BigEndian)
	}
	if looksLikeUTF16LE(raw) {
		return decodeUTF16Bytes(raw, binary.LittleEndian)
	}
	if looksLikeUTF16BE(raw) {
		return decodeUTF16Bytes(raw, binary.BigEndian)
	}
	return strings.ReplaceAll(string(raw), "\x00", "")
}

func looksLikeUTF16LE(raw []byte) bool {
	if len(raw) < 4 || len(raw)%2 != 0 {
		return false
	}
	zerosOdd := 0
	zerosEven := 0
	pairs := min(len(raw)/2, 64)
	for i := range pairs {
		if raw[2*i] == 0 {
			zerosEven++
		}
		if raw[2*i+1] == 0 {
			zerosOdd++
		}
	}
	return zerosOdd > 0 && zerosEven == 0 && zerosOdd*2 >= pairs
}

func looksLikeUTF16BE(raw []byte) bool {
	if len(raw) < 4 || len(raw)%2 != 0 {
		return false
	}
	zerosOdd := 0
	zerosEven := 0
	pairs := min(len(raw)/2, 64)
	for i := range pairs {
		if raw[2*i] == 0 {
			zerosEven++
		}
		if raw[2*i+1] == 0 {
			zerosOdd++
		}
	}
	return zerosEven > 0 && zerosOdd == 0 && zerosEven*2 >= pairs
}

func decodeUTF16Bytes(raw []byte, order binary.ByteOrder) string {
	n := len(raw) / 2
	if n == 0 {
		return ""
	}
	units := make([]uint16, 0, n)
	for i := range n {
		u := order.Uint16(raw[2*i : 2*i+2])
		if u == 0 {
			continue
		}
		units = append(units, u)
	}
	return string(utf16.Decode(units))
}

func decodeMozURL(raw []byte) (urlStr, title string) {
	text := strings.ReplaceAll(decodeDropText(raw), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimSpace(text)
	if text == "" {
		return "", ""
	}
	lines := strings.SplitN(text, "\n", 2)
	urlStr = strings.TrimSpace(lines[0])
	if len(lines) > 1 {
		title = strings.TrimSpace(lines[1])
	}
	return urlStr, title
}

func parseURIList(raw []byte) (webURLs, fileURIs []string) {
	text := strings.ReplaceAll(decodeDropText(raw), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		lower := strings.ToLower(trimmed)
		switch {
		case strings.HasPrefix(lower, "file://"):
			fileURIs = append(fileURIs, trimmed)
		case strings.HasPrefix(lower, "http://"), strings.HasPrefix(lower, "https://"), ingest.IsDataMediaURI(trimmed):
			webURLs = append(webURLs, trimmed)
		}
	}
	return webURLs, fileURIs
}

func parseDownloadURL(raw []byte) (urlStr, title string) {
	text := strings.TrimSpace(decodeDropText(raw))
	if text == "" {
		return "", ""
	}
	parts := strings.SplitN(text, ":", 3)
	if len(parts) < 3 {
		return "", ""
	}
	title = strings.TrimSpace(parts[1])
	urlStr = strings.TrimSpace(parts[2])
	return urlStr, title
}

func decodeDropHTML(raw []byte) []byte {
	if len(raw) == 0 {
		return nil
	}
	decoded := strings.TrimSpace(decodeDropText(raw))
	if decoded == "" {
		return nil
	}
	return []byte(decoded)
}

func htmlHasWebDropMedia(raw []byte) bool {
	if len(raw) == 0 {
		return false
	}
	media, _ := ingest.ExtractMediaFromHTML("", raw)
	if len(media) > 0 {
		return true
	}
	lower := strings.ToLower(string(raw))
	return strings.Contains(lower, "<img") || strings.Contains(lower, "<source") || strings.Contains(lower, "data:image/")
}

func isActionableWebDrop(payload WebDropPayload) bool {
	if len(payload.URLs) > 0 || len(payload.ImageData) > 0 || htmlHasWebDropMedia(payload.HTML) {
		return true
	}
	if strings.TrimSpace(payload.Text) != "" && len(ingest.NormalizeURLs([]string{payload.Text})) > 0 {
		return true
	}
	return false
}

func buildLinuxWebDropPayload(reads map[string][]byte) (WebDropPayload, []string) {
	var payload WebDropPayload
	var fileURIs []string

	seenURL := map[string]bool{}
	seenFile := map[string]bool{}
	addURL := func(raw string) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return
		}
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "file://") {
			if !seenFile[trimmed] {
				seenFile[trimmed] = true
				fileURIs = append(fileURIs, trimmed)
			}
			return
		}
		if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || ingest.IsDataMediaURI(trimmed) {
			if !seenURL[trimmed] {
				seenURL[trimmed] = true
				payload.URLs = append(payload.URLs, trimmed)
			}
		}
	}

	keys := make([]string, 0, len(reads))
	for k := range reads {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	findRead := func(match func(raw, norm string) bool) []byte {
		for _, k := range keys {
			if match(k, normalizeMIMEType(k)) {
				return reads[k]
			}
		}
		return nil
	}

	if raw := findRead(func(_, norm string) bool { return norm == "text/x-moz-url" }); len(raw) > 0 {
		u, title := decodeMozURL(raw)
		addURL(u)
		if title != "" && payload.Title == "" {
			payload.Title = title
		}
	} else {
		if raw := findRead(func(_, norm string) bool { return norm == "text/x-moz-url-data" }); len(raw) > 0 {
			u, title := decodeMozURL(raw)
			addURL(u)
			if title != "" && payload.Title == "" {
				payload.Title = title
			}
		}
		if raw := findRead(func(_, norm string) bool { return norm == "text/x-moz-url-desc" }); len(raw) > 0 {
			if title := strings.TrimSpace(decodeDropText(raw)); title != "" && payload.Title == "" {
				payload.Title = title
			}
		}
	}

	if raw := findRead(func(_, norm string) bool { return norm == "text/uri-list" }); len(raw) > 0 {
		webURLs, files := parseURIList(raw)
		for _, u := range webURLs {
			addURL(u)
		}
		for _, f := range files {
			addURL(f)
		}
	}

	if raw := findRead(func(_, norm string) bool { return norm == "downloadurl" }); len(raw) > 0 {
		u, title := parseDownloadURL(raw)
		addURL(u)
		if title != "" && payload.Title == "" {
			payload.Title = title
		}
	}

	if raw := findRead(func(_, norm string) bool { return norm == "text/html" }); len(raw) > 0 {
		payload.HTML = decodeDropHTML(raw)
	}

	if raw := findRead(func(_, norm string) bool { return isLinuxPlainTextMIME(norm) }); len(raw) > 0 {
		if txt := strings.TrimSpace(decodeDropText(raw)); txt != "" {
			payload.Text = txt
		}
	}

	for _, img := range linuxImageMIMEPriority {
		if raw := findRead(func(_, norm string) bool { return norm == img.mime }); len(raw) > 0 {
			payload.ImageData = bytes.Clone(raw)
			payload.ImageExt = img.ext
			break
		}
	}

	return payload, fileURIs
}
