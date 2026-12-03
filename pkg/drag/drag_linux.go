//go:build linux && !android

package drag

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	gdkActionCopy = 1 // GDK_ACTION_COPY
)

// gValue mirrors GLib's GValue: a GType and two 64-bit data words.
type gValue struct {
	gType uintptr
	data  [2]uint64
}

type linuxDragSession struct {
	dragPtr uintptr
	onEnd   func()
}

var (
	linuxDragOnce sync.Once
	linuxDragErr  error

	glibLib    uintptr
	gobjectLib uintptr
	gioLib     uintptr
	gtkLib     uintptr

	// GLib
	gIdleAdd              func(uintptr, uintptr) uint32
	gMainContextDefault   func() uintptr
	gMainContextIsOwner   func(uintptr) int32
	gBytesNew             func(unsafe.Pointer, uintptr) uintptr
	gBytesUnref           func(uintptr)

	// GObject
	gObjectUnref       func(uintptr)
	gSignalConnectData func(uintptr, *byte, uintptr, uintptr, uintptr, int32) uint64
	gValueInit         func(*gValue, uintptr) uintptr
	gValueTakeBoxed    func(*gValue, uintptr)
	gValueUnset        func(*gValue)

	// GIO
	gFileNewForPath     func(*byte) uintptr
	gListModelGetNItems func(uintptr) uint32
	gListModelGetItem   func(uintptr, uint32) uintptr

	// GTK4 / GDK4
	gdkDisplayGetDefault         func() uintptr
	gdkDisplayGetDefaultSeat     func(uintptr) uintptr
	gdkDisplayGetClipboard       func(uintptr) uintptr
	gdkClipboardSetContent       func(uintptr, uintptr) int32
	gdkSeatGetPointer            func(uintptr) uintptr
	gtkWindowGetToplevels        func() uintptr
	gtkWindowIsActive            func(uintptr) int32
	gtkWidgetGetVisible          func(uintptr) int32
	gtkNativeGetSurface          func(uintptr) uintptr
	gdkFileListGetType           func() uintptr
	gdkFileListNewFromArray      func(*uintptr, uintptr) uintptr
	gdkContentProviderNewForVal  func(*gValue) uintptr
	gdkDragBegin                 func(uintptr, uintptr, uintptr, uint32, float64, float64) uintptr
	gdkDragSetHotspot            func(uintptr, int32, int32)
	gdkTextureNewFromBytes       func(uintptr, uintptr) uintptr
	gdkTextureGetWidth           func(uintptr) int32
	gdkTextureGetHeight          func(uintptr) int32
	gtkDragIconGetForDrag        func(uintptr) uintptr
	gtkDragIconSetChild          func(uintptr, uintptr)
	gtkPictureNewForPaintable    func(uintptr) uintptr
	gtkPictureSetCanShrink       func(uintptr, int32)
	gtkWidgetSetSizeRequest      func(uintptr, int32, int32)

	cbIdleDispatch      uintptr
	cbDragDropPerformed uintptr
	cbDragCancel        uintptr

	idleMu    sync.Mutex
	idleSeq   uintptr
	idleFuncs = make(map[uintptr]func())

	activeDragsMu sync.Mutex
	activeDragSeq uintptr
	activeDrags   = make(map[uintptr]linuxDragSession)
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
		reg(&gdkDragBegin, gtkLib, "gdk_drag_begin")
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
		cbDragCancel = purego.NewCallback(dragCancelCallback)
	})
	return linuxDragErr
}

func cstr(s string) *byte {
	b := make([]byte, len(s)+1)
	copy(b, s)
	return &b[0]
}

func idleDispatchCallback(id uintptr) int32 {
	idleMu.Lock()
	fn := idleFuncs[id]
	delete(idleFuncs, id)
	idleMu.Unlock()
	if fn != nil {
		fn()
	}
	return 0 // G_SOURCE_REMOVE
}

func runOnGTKMain(fn func()) {
	idleMu.Lock()
	idleSeq++
	id := idleSeq
	idleFuncs[id] = fn
	idleMu.Unlock()
	gIdleAdd(cbIdleDispatch, id)
}

func finishLinuxDrag(id uintptr, reason string) {
	activeDragsMu.Lock()
	sess, ok := activeDrags[id]
	if ok {
		delete(activeDrags, id)
	}
	activeDragsMu.Unlock()
	if !ok {
		return
	}
	trace("native-drag", fmt.Sprintf("ended reason=%s", reason))
	if sess.dragPtr != 0 {
		gObjectUnref(sess.dragPtr)
	}
	callOnEnd(sess.onEnd)
}

func dragDropPerformedCallback(_ uintptr, id uintptr) {
	finishLinuxDrag(id, "drop-performed")
}

func dragCancelCallback(_ uintptr, reason int32, id uintptr) {
	finishLinuxDrag(id, fmt.Sprintf("cancel(%d)", reason))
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

// StartFiles starts a native GTK 4 GdkDrag session for the given file paths.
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

	runOnGTKMain(func() {
		display := gdkDisplayGetDefault()
		if display == 0 {
			trace("native-drag", "aborted: no GdkDisplay")
			callOnEnd(opts.OnEnd)
			return
		}
		seat := gdkDisplayGetDefaultSeat(display)
		if seat == 0 {
			trace("native-drag", "aborted: no default GdkSeat")
			callOnEnd(opts.OnEnd)
			return
		}
		pointer := gdkSeatGetPointer(seat)
		if pointer == 0 {
			trace("native-drag", "aborted: no pointer GdkDevice")
			callOnEnd(opts.OnEnd)
			return
		}
		surface := findDragSurface()
		if surface == 0 {
			trace("native-drag", "aborted: no active GdkSurface")
			callOnEnd(opts.OnEnd)
			return
		}

		content := newFileListContentProvider(valid)
		if content == 0 {
			trace("native-drag", "aborted: failed to build GdkContentProvider")
			callOnEnd(opts.OnEnd)
			return
		}

		gdkDrag := gdkDragBegin(surface, pointer, content, gdkActionCopy, 0, 0)
		gObjectUnref(content)
		if gdkDrag == 0 {
			trace("native-drag", "gdk_drag_begin returned nil")
			callOnEnd(opts.OnEnd)
			return
		}

		attachDragPreview(gdkDrag, imgCopy, opts.HotspotX, opts.HotspotY)

		activeDragsMu.Lock()
		activeDragSeq++
		dragID := activeDragSeq
		activeDrags[dragID] = linuxDragSession{dragPtr: gdkDrag, onEnd: opts.OnEnd}
		activeDragsMu.Unlock()

		sigDrop := cstr("drop-performed")
		sigCancel := cstr("cancel")
		gSignalConnectData(gdkDrag, sigDrop, cbDragDropPerformed, dragID, 0, 0)
		gSignalConnectData(gdkDrag, sigCancel, cbDragCancel, dragID, 0, 0)
		runtime.KeepAlive(sigDrop)
		runtime.KeepAlive(sigCancel)

		trace("native-drag", fmt.Sprintf("started GdkDrag items=%d", len(valid)))
	})

	return nil
}

// CopyFiles writes the given file paths to the GTK 4 display clipboard as a GdkFileList.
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
		content := newFileListContentProvider(valid)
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

// InstallHook is a no-op on Linux.
func InstallHook() {}

// AugmentPasteboardForTesting validates file paths on Linux.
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
