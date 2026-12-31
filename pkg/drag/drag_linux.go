//go:build linux && !android

package drag

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	gdkActionCopy = 1
)

type gValue struct {
	gType uintptr
	data  [2]uint64
}

type linuxDragSession struct {
	dragPtr       uintptr
	dropPerformed bool
	dropDone      bool
	ended         bool
	onEnd         func()
}

var (
	linuxDragOnce sync.Once
	linuxDragErr  error

	glibLib    uintptr
	gobjectLib uintptr
	gioLib     uintptr
	gtkLib     uintptr

	gIdleAdd            func(uintptr, uintptr) uint32
	gMainContextDefault func() uintptr
	gMainContextIsOwner func(uintptr) int32
	gBytesNew           func(unsafe.Pointer, uintptr) uintptr
	gBytesUnref         func(uintptr)

	gObjectUnref       func(uintptr)
	gSignalConnectData func(uintptr, *byte, uintptr, uintptr, uintptr, int32) uint64
	gValueInit         func(*gValue, uintptr) uintptr
	gValueTakeBoxed    func(*gValue, uintptr)
	gValueUnset        func(*gValue)

	gFileNewForPath     func(*byte) uintptr
	gListModelGetNItems func(uintptr) uint32
	gListModelGetItem   func(uintptr, uint32) uintptr

	gdkDisplayGetDefault           func() uintptr
	gdkDisplayGetDefaultSeat       func(uintptr) uintptr
	gdkDisplayGetClipboard         func(uintptr) uintptr
	gdkClipboardSetContent         func(uintptr, uintptr) int32
	gdkSeatGetPointer              func(uintptr) uintptr
	gtkWindowGetToplevels          func() uintptr
	gtkWindowIsActive              func(uintptr) int32
	gtkWidgetGetVisible            func(uintptr) int32
	gtkNativeGetSurface            func(uintptr) uintptr
	gdkFileListGetType             func() uintptr
	gdkFileListNewFromArray        func(*uintptr, uintptr) uintptr
	gdkContentProviderNewForVal    func(*gValue) uintptr
	gdkContentProviderNewForBytes  func(*byte, uintptr) uintptr
	gdkContentProviderNewUnion     func(*uintptr, uintptr) uintptr
	gdkContentProviderRefFormats   func(uintptr) uintptr
	gdkContentFormatsGetMimeTypes  func(uintptr, *uintptr) uintptr
	gdkContentFormatsUnref         func(uintptr)
	gdkDragBegin                   func(uintptr, uintptr, uintptr, uint32, float64, float64) uintptr
	gdkDragDropDone                func(uintptr, int32)
	gdkDragSetHotspot              func(uintptr, int32, int32)
	gdkTextureNewFromBytes         func(uintptr, uintptr) uintptr
	gdkTextureGetWidth             func(uintptr) int32
	gdkTextureGetHeight            func(uintptr) int32
	gtkDragIconGetForDrag          func(uintptr) uintptr
	gtkDragIconSetChild            func(uintptr, uintptr)
	gtkPictureNewForPaintable      func(uintptr) uintptr
	gtkPictureSetCanShrink         func(uintptr, int32)
	gtkWidgetSetSizeRequest        func(uintptr, int32, int32)

	cbIdleDispatch      uintptr
	cbDragDropPerformed uintptr
	cbDragFinished      uintptr
	cbDragCancel        uintptr

	idleMu    sync.Mutex
	idleSeq   uintptr
	idleFuncs = make(map[uintptr]func())

	activeDragsMu sync.Mutex
	activeDragSeq uintptr
	activeDrags   = make(map[uintptr]*linuxDragSession)
)

func loadSharedLib(name string, candidates ...string) (uintptr, error) {
	var last error
	for _, candidate := range candidates {
		h, err := purego.Dlopen(candidate, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err == nil {
			return h, nil
		}
		last = err
	}
	return 0, fmt.Errorf("%s: %w", name, last)
}

func initLinuxDrag() error {
	linuxDragOnce.Do(func() {
		var err error
		if glibLib, err = loadSharedLib("GLib", "libglib-2.0.so.0", "libglib-2.0.so"); err != nil {
			linuxDragErr = err
			return
		}
		if gobjectLib, err = loadSharedLib("GObject", "libgobject-2.0.so.0", "libgobject-2.0.so"); err != nil {
			linuxDragErr = err
			return
		}
		if gioLib, err = loadSharedLib("GIO", "libgio-2.0.so.0", "libgio-2.0.so"); err != nil {
			linuxDragErr = err
			return
		}
		if gtkLib, err = loadSharedLib("GTK 4", "libgtk-4.so.1", "libgtk-4.so.0", "libgtk-4.so"); err != nil {
			linuxDragErr = err
			return
		}

		reg := func(fn any, lib uintptr, name string) {
			purego.RegisterLibFunc(fn, lib, name)
		}

		reg(&gIdleAdd, glibLib, "g_idle_add")
		reg(&gMainContextDefault, glibLib, "g_main_context_default")
		reg(&gMainContextIsOwner, glibLib, "g_main_context_is_owner")
		reg(&gBytesNew, glibLib, "g_bytes_new")
		reg(&gBytesUnref, glibLib, "g_bytes_unref")

		reg(&gObjectUnref, gobjectLib, "g_object_unref")
		reg(&gSignalConnectData, gobjectLib, "g_signal_connect_data")
		reg(&gValueInit, gobjectLib, "g_value_init")
		reg(&gValueTakeBoxed, gobjectLib, "g_value_take_boxed")
		reg(&gValueUnset, gobjectLib, "g_value_unset")

		reg(&gFileNewForPath, gioLib, "g_file_new_for_path")
		reg(&gListModelGetNItems, gioLib, "g_list_model_get_n_items")
		reg(&gListModelGetItem, gioLib, "g_list_model_get_item")

		reg(&gdkDisplayGetDefault, gtkLib, "gdk_display_get_default")
		reg(&gdkDisplayGetDefaultSeat, gtkLib, "gdk_display_get_default_seat")
		reg(&gdkDisplayGetClipboard, gtkLib, "gdk_display_get_clipboard")
		reg(&gdkClipboardSetContent, gtkLib, "gdk_clipboard_set_content")
		reg(&gdkSeatGetPointer, gtkLib, "gdk_seat_get_pointer")
		reg(&gtkWindowGetToplevels, gtkLib, "gtk_window_get_toplevels")
		reg(&gtkWindowIsActive, gtkLib, "gtk_window_is_active")
		reg(&gtkWidgetGetVisible, gtkLib, "gtk_widget_get_visible")
		reg(&gtkNativeGetSurface, gtkLib, "gtk_native_get_surface")
		reg(&gdkFileListGetType, gtkLib, "gdk_file_list_get_type")
		reg(&gdkFileListNewFromArray, gtkLib, "gdk_file_list_new_from_array")
		reg(&gdkContentProviderNewForVal, gtkLib, "gdk_content_provider_new_for_value")
		reg(&gdkContentProviderNewForBytes, gtkLib, "gdk_content_provider_new_for_bytes")
		reg(&gdkContentProviderNewUnion, gtkLib, "gdk_content_provider_new_union")
		reg(&gdkContentProviderRefFormats, gtkLib, "gdk_content_provider_ref_formats")
		reg(&gdkContentFormatsGetMimeTypes, gtkLib, "gdk_content_formats_get_mime_types")
		reg(&gdkContentFormatsUnref, gtkLib, "gdk_content_formats_unref")
		reg(&gdkDragBegin, gtkLib, "gdk_drag_begin")
		reg(&gdkDragDropDone, gtkLib, "gdk_drag_drop_done")
		reg(&gdkDragSetHotspot, gtkLib, "gdk_drag_set_hotspot")
		reg(&gdkTextureNewFromBytes, gtkLib, "gdk_texture_new_from_bytes")
		reg(&gdkTextureGetWidth, gtkLib, "gdk_texture_get_width")
		reg(&gdkTextureGetHeight, gtkLib, "gdk_texture_get_height")
		reg(&gtkDragIconGetForDrag, gtkLib, "gtk_drag_icon_get_for_drag")
		reg(&gtkDragIconSetChild, gtkLib, "gtk_drag_icon_set_child")
		reg(&gtkPictureNewForPaintable, gtkLib, "gtk_picture_new_for_paintable")
		reg(&gtkPictureSetCanShrink, gtkLib, "gtk_picture_set_can_shrink")
		reg(&gtkWidgetSetSizeRequest, gtkLib, "gtk_widget_set_size_request")

		cbIdleDispatch = purego.NewCallback(idleDispatchCallback)
		cbDragDropPerformed = purego.NewCallback(dragDropPerformedCallback)
		cbDragFinished = purego.NewCallback(dragFinishedCallback)
		cbDragCancel = purego.NewCallback(dragCancelCallback)
	})
	return linuxDragErr
}

func cstr(s string) *byte {
	b := make([]byte, len(s)+1)
	copy(b, s)
	return &b[0]
}

func goString(ptr uintptr) string {
	if ptr == 0 {
		return ""
	}
	var out []byte
	for i := uintptr(0); ; i++ {
		b := *(*byte)(unsafe.Add(unsafe.Pointer(ptr), i))
		if b == 0 {
			break
		}
		out = append(out, b)
	}
	return string(out)
}

func buildURIList(paths []string) string {
	var b strings.Builder
	for _, p := range paths {
		u := url.URL{Scheme: "file", Path: p}
		b.WriteString(u.String())
		b.WriteString("\r\n")
	}
	return b.String()
}

func idleDispatchCallback(id uintptr) int32 {
	idleMu.Lock()
	fn := idleFuncs[id]
	delete(idleFuncs, id)
	idleMu.Unlock()
	if fn != nil {
		fn()
	}
	return 0
}

func runOnGTKMain(fn func()) {
	idleMu.Lock()
	idleSeq++
	id := idleSeq
	idleFuncs[id] = fn
	idleMu.Unlock()
	gIdleAdd(cbIdleDispatch, id)
}

func finishLinuxDrag(id uintptr, success bool, reason string) {
	activeDragsMu.Lock()
	sess, ok := activeDrags[id]
	if !ok || sess.ended {
		activeDragsMu.Unlock()
		return
	}
	sess.ended = true
	delete(activeDrags, id)
	activeDragsMu.Unlock()

	trace("native-drag", fmt.Sprintf("ended reason=%s success=%t", reason, success))
	if sess.dragPtr != 0 {
		if !sess.dropDone && gdkDragDropDone != nil {
			sess.dropDone = true
			var okInt int32
			if success {
				okInt = 1
			}
			gdkDragDropDone(sess.dragPtr, okInt)
		}
		gObjectUnref(sess.dragPtr)
		sess.dragPtr = 0
	}
	callOnEnd(sess.onEnd)
}

func dragDropPerformedCallback(drag uintptr, id uintptr) {
	activeDragsMu.Lock()
	sess := activeDrags[id]
	if sess != nil && !sess.ended {
		sess.dropPerformed = true
		if !sess.dropDone && gdkDragDropDone != nil {
			sess.dropDone = true
			gdkDragDropDone(drag, 1)
		}
	}
	activeDragsMu.Unlock()
	trace("native-drag", "drop-performed")
}

func dragFinishedCallback(_ uintptr, id uintptr) {
	finishLinuxDrag(id, true, "dnd-finished")
}

func dragCancelCallback(_ uintptr, reason int32, id uintptr) {
	finishLinuxDrag(id, false, fmt.Sprintf("cancel(%d)", reason))
}

func findDragSurface() uintptr {
	toplevels := gtkWindowGetToplevels()
	if toplevels == 0 {
		return 0
	}
	n := gListModelGetNItems(toplevels)
	var fallback uintptr
	for i := uint32(0); i < n; i++ {
		win := gListModelGetItem(toplevels, i)
		if win == 0 {
			continue
		}
		visible := gtkWidgetGetVisible(win) != 0
		active := gtkWindowIsActive(win) != 0
		surface := gtkNativeGetSurface(win)
		gObjectUnref(win)
		if !visible || surface == 0 {
			continue
		}
		if active {
			return surface
		}
		if fallback == 0 {
			fallback = surface
		}
	}
	return fallback
}

func newBytesContentProvider(mime string, data []byte) uintptr {
	if mime == "" {
		return 0
	}
	var ptr unsafe.Pointer
	if len(data) > 0 {
		ptr = unsafe.Pointer(&data[0])
	}
	gb := gBytesNew(ptr, uintptr(len(data)))
	runtime.KeepAlive(data)
	if gb == 0 {
		return 0
	}
	cMime := cstr(mime)
	provider := gdkContentProviderNewForBytes(cMime, gb)
	runtime.KeepAlive(cMime)
	gBytesUnref(gb)
	return provider
}

func newFileListContentProvider(paths []string) uintptr {
	files := make([]uintptr, 0, len(paths))
	for _, p := range paths {
		cp := cstr(p)
		f := gFileNewForPath(cp)
		runtime.KeepAlive(cp)
		if f != 0 {
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		return 0
	}
	fileList := gdkFileListNewFromArray(&files[0], uintptr(len(files)))
	for _, f := range files {
		gObjectUnref(f)
	}
	if fileList == 0 {
		return 0
	}
	var val gValue
	gValueInit(&val, gdkFileListGetType())
	gValueTakeBoxed(&val, fileList)
	provider := gdkContentProviderNewForVal(&val)
	gValueUnset(&val)
	return provider
}

func newDragContentProvider(paths []string, valueMIME string, valueData []byte) uintptr {
	providers := make([]uintptr, 0, 3)
	// Publish explicit text/uri-list alongside GdkFileList so both GTK/portal
	// targets and non-GTK Wayland/X11 receivers (browsers, Electron, Qt) accept files.
	if uriList := buildURIList(paths); uriList != "" {
		if p := newBytesContentProvider("text/uri-list", []byte(uriList)); p != 0 {
			providers = append(providers, p)
		}
	}
	if p := newFileListContentProvider(paths); p != 0 {
		providers = append(providers, p)
	}
	if valueMIME != "" {
		if p := newBytesContentProvider(valueMIME, valueData); p != 0 {
			providers = append(providers, p)
		}
	}
	if len(providers) == 0 {
		return 0
	}
	if len(providers) == 1 {
		return providers[0]
	}
	union := gdkContentProviderNewUnion(&providers[0], uintptr(len(providers)))
	runtime.KeepAlive(providers)
	return union
}

func contentProviderMimeTypes(provider uintptr) []string {
	if provider == 0 || gdkContentProviderRefFormats == nil || gdkContentFormatsGetMimeTypes == nil {
		return nil
	}
	formats := gdkContentProviderRefFormats(provider)
	if formats == 0 {
		return nil
	}
	defer gdkContentFormatsUnref(formats)
	var n uintptr
	mimes := gdkContentFormatsGetMimeTypes(formats, &n)
	if mimes == 0 {
		return nil
	}
	out := make([]string, 0, int(n))
	for i := uintptr(0); ; i++ {
		ptr := *(*uintptr)(unsafe.Add(unsafe.Pointer(mimes), i*unsafe.Sizeof(uintptr(0))))
		if ptr == 0 {
			break
		}
		out = append(out, goString(ptr))
	}
	return out
}

func attachDragPreview(gdkDrag uintptr, previewPNG []byte, hotspotX, hotspotY float64) {
	if gdkDrag == 0 || len(previewPNG) == 0 {
		return
	}
	bytes := gBytesNew(unsafe.Pointer(&previewPNG[0]), uintptr(len(previewPNG)))
	runtime.KeepAlive(previewPNG)
	if bytes == 0 {
		return
	}
	tex := gdkTextureNewFromBytes(bytes, 0)
	gBytesUnref(bytes)
	if tex == 0 {
		return
	}
	defer gObjectUnref(tex)

	pic := gtkPictureNewForPaintable(tex)
	if pic == 0 {
		return
	}
	w := gdkTextureGetWidth(tex)
	h := gdkTextureGetHeight(tex)
	gtkPictureSetCanShrink(pic, 1)
	if w > 0 && h > 0 {
		gtkWidgetSetSizeRequest(pic, w, h)
	}
	icon := gtkDragIconGetForDrag(gdkDrag)
	if icon != 0 {
		gtkDragIconSetChild(icon, pic)
		gdkDragSetHotspot(gdkDrag, int32(hotspotX), int32(hotspotY))
	}
}

func CanStartNativeFilesDrag() bool {
	if err := initLinuxDrag(); err != nil {
		return false
	}
	return gdkDisplayGetDefault() != 0
}

func StartFiles(paths []string, opts Options) error {
	if len(paths) == 0 {
		callOnEnd(opts.OnEnd)
		return errors.New("no paths to drag")
	}
	if err := initLinuxDrag(); err != nil {
		callOnEnd(opts.OnEnd)
		return err
	}
	valid := ValidatePaths(paths)
	if len(valid) == 0 {
		callOnEnd(opts.OnEnd)
		return errors.New("no existing files to drag")
	}
	if gdkDisplayGetDefault() == 0 {
		callOnEnd(opts.OnEnd)
		return errors.New("no GTK display available")
	}

	var imgCopy []byte
	if len(opts.PreviewPNG) > 0 {
		imgCopy = append([]byte(nil), opts.PreviewPNG...)
	}
	var valueDataCopy []byte
	if len(opts.ValueData) > 0 {
		valueDataCopy = append([]byte(nil), opts.ValueData...)
	}
	valueMIME := strings.TrimSpace(opts.ValueMIME)

	startErr := make(chan error, 1)
	run := func() {
		display := gdkDisplayGetDefault()
		if display == 0 {
			trace("native-drag", "aborted: no GdkDisplay")
			callOnEnd(opts.OnEnd)
			startErr <- errors.New("no GdkDisplay")
			return
		}
		seat := gdkDisplayGetDefaultSeat(display)
		if seat == 0 {
			trace("native-drag", "aborted: no default GdkSeat")
			callOnEnd(opts.OnEnd)
			startErr <- errors.New("no default GdkSeat")
			return
		}
		pointer := gdkSeatGetPointer(seat)
		if pointer == 0 {
			trace("native-drag", "aborted: no pointer GdkDevice")
			callOnEnd(opts.OnEnd)
			startErr <- errors.New("no pointer GdkDevice")
			return
		}
		surface := findDragSurface()
		if surface == 0 {
			trace("native-drag", "aborted: no active GdkSurface")
			callOnEnd(opts.OnEnd)
			startErr <- errors.New("no active GdkSurface")
			return
		}

		content := newDragContentProvider(valid, valueMIME, valueDataCopy)
		if content == 0 {
			trace("native-drag", "aborted: failed to build GdkContentProvider")
			callOnEnd(opts.OnEnd)
			startErr <- errors.New("failed to build GdkContentProvider")
			return
		}

		gdkDrag := gdkDragBegin(surface, pointer, content, gdkActionCopy, 0, 0)
		gObjectUnref(content)
		if gdkDrag == 0 {
			trace("native-drag", "gdk_drag_begin returned nil")
			callOnEnd(opts.OnEnd)
			startErr <- errors.New("gdk_drag_begin returned nil")
			return
		}

		attachDragPreview(gdkDrag, imgCopy, opts.HotspotX, opts.HotspotY)

		activeDragsMu.Lock()
		activeDragSeq++
		dragID := activeDragSeq
		activeDrags[dragID] = &linuxDragSession{dragPtr: gdkDrag, onEnd: opts.OnEnd}
		activeDragsMu.Unlock()

		sigDrop := cstr("drop-performed")
		sigFinish := cstr("dnd-finished")
		sigCancel := cstr("cancel")
		gSignalConnectData(gdkDrag, sigDrop, cbDragDropPerformed, dragID, 0, 0)
		gSignalConnectData(gdkDrag, sigFinish, cbDragFinished, dragID, 0, 0)
		gSignalConnectData(gdkDrag, sigCancel, cbDragCancel, dragID, 0, 0)
		runtime.KeepAlive(sigDrop)
		runtime.KeepAlive(sigFinish)
		runtime.KeepAlive(sigCancel)

		trace("native-drag", fmt.Sprintf("started GdkDrag items=%d hasValue=%t", len(valid), valueMIME != ""))
		startErr <- nil
	}

	// Invoke synchronously on the GTK main context so Wayland/Hyprland retains
	// the live implicit pointer grab serial required by wl_data_device.start_drag.
	if ctx := gMainContextDefault(); ctx != 0 && gMainContextIsOwner(ctx) != 0 {
		run()
		return <-startErr
	}

	runOnGTKMain(run)
	return nil
}

func CopyFiles(paths []string) error {
	if len(paths) == 0 {
		return errors.New("no files to copy")
	}
	if err := initLinuxDrag(); err != nil {
		return err
	}
	valid := ValidatePaths(paths)
	if len(valid) == 0 {
		return errors.New("no valid files to copy")
	}
	if gdkDisplayGetDefault() == 0 {
		return errors.New("no GTK display available")
	}

	doCopy := func() error {
		display := gdkDisplayGetDefault()
		if display == 0 {
			return errors.New("no GdkDisplay")
		}
		clip := gdkDisplayGetClipboard(display)
		if clip == 0 {
			return errors.New("no GdkClipboard")
		}
		content := newDragContentProvider(valid, "", nil)
		if content == 0 {
			return errors.New("failed to build GdkContentProvider")
		}
		ok := gdkClipboardSetContent(clip, content) != 0
		gObjectUnref(content)
		if !ok {
			return errors.New("gdk_clipboard_set_content failed")
		}
		return nil
	}

	if ctx := gMainContextDefault(); ctx != 0 && gMainContextIsOwner(ctx) != 0 {
		return doCopy()
	}

	errCh := make(chan error, 1)
	runOnGTKMain(func() {
		errCh <- doCopy()
	})
	return <-errCh
}

func InstallHook() {}

func AugmentPasteboardForTesting(paths []string) ([]string, error) {
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if info.IsDir() {
			return nil, fmt.Errorf("%s is a directory", path)
		}
		out = append(out, path)
	}
	return out, nil
}
