//go:build windows

package drag

// Windows native drag-out for library assets.
//
// Why this exists: a drag started inside WebView2 only publishes text formats
// (text/plain, text/uri-list, plus the app's custom MIME types). The OS drag
// payload therefore never carries CF_HDROP, so Explorer, terminals, Photoshop
// and browsers treat the gesture as a text/URL drop - a browser navigates to
// the file:// URI and reports about:blank#blocked. WebView2 exposes no
// host-side outbound drag API (its composition controller only has
// DragEnter/DragOver/Drop for incoming drags), so the drag has to be started by
// us on the app's own window:
//
//  1. drag-out.ts cancels the webview's HTML5 drag and calls
//     Service.StartDragItems with the dragged item ids.
//  2. We build a shell data object from the item file paths
//     (SHCreateDataObject -> CF_HDROP, FileGroupDescriptorW and FileContents,
//     i.e. exactly the payload Explorer publishes for its own file drags) and
//     hand it to OLE together with a minimal IDropSource.
//  3. DoDragDrop runs the OS drag loop; the target application reads CF_HDROP.
//
// Only DROPEFFECT_COPY is offered, so no drop target can ever move or delete a
// library file. The effect DoDragDrop reports back is the authoritative
// "did anything accept this drop" signal and is written to the drag trace.
//
// No drag image is attached. OLE draws a supplied bitmap by treating one colour
// as its background (SHDRAGIMAGE.crColorKey, black when left at zero) and the
// ghost came out with the asset's own colours cut out of it, so the preview
// damaged what it was previewing. Windows' own default drag feedback is used
// instead: the app never hands OLE a bitmap it could render wrongly.

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	hresultOK                  = 0
	hresultNoInterface         = 0x80004002
	hresultPointer             = 0x80004003
	dropeffectCopy             = 1
	dragdropSDrop              = 0x00040100
	dragdropSCancel            = 0x00040101
	dragdropSUseDefaultCursors = 0x00040102
	mkLButton                  = 0x0001
	vkLButton                  = 0x01
	dvaspectContent            = 1
)

var (
	modOle32   = syscall.NewLazyDLL("ole32.dll")
	modShell32 = syscall.NewLazyDLL("shell32.dll")
	modUser32  = syscall.NewLazyDLL("user32.dll")

	procOleInitialize      = modOle32.NewProc("OleInitialize")
	procDoDragDrop         = modOle32.NewProc("DoDragDrop")
	procOleSetClipboard    = modOle32.NewProc("OleSetClipboard")
	procOleFlushClipboard  = modOle32.NewProc("OleFlushClipboard")
	procSHCreateDataObject = modShell32.NewProc("SHCreateDataObject")
	procILCreateFromPathW  = modShell32.NewProc("ILCreateFromPathW")
	procILClone            = modShell32.NewProc("ILClone")
	procILRemoveLastID     = modShell32.NewProc("ILRemoveLastID")
	procILFindLastID       = modShell32.NewProc("ILFindLastID")
	procILFree             = modShell32.NewProc("ILFree")
	procGetAsyncKeyState   = modUser32.NewProc("GetAsyncKeyState")
)

var (
	iidIUnknown    = syscall.GUID{Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIDataObject = syscall.GUID{Data1: 0x0000010e, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIDropSource = syscall.GUID{Data1: 0x00000121, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
)

type dropSourceVtbl struct {
	queryInterface    ComProc
	addRef            ComProc
	release           ComProc
	queryContinueDrag ComProc
	giveFeedback      ComProc
}

type dropSource struct {
	vtbl *dropSourceVtbl
}

var theDropSource = &dropSource{
	vtbl: &dropSourceVtbl{
		queryInterface:    NewComProc(dropSourceQueryInterface),
		addRef:            NewComProc(dropSourceAddRef),
		release:           NewComProc(dropSourceRelease),
		queryContinueDrag: NewComProc(dropSourceQueryContinueDrag),
		giveFeedback:      NewComProc(dropSourceGiveFeedback),
	},
}

func dropSourceQueryInterface(this, riid, ppv uintptr) uintptr {
	if ppv == 0 {
		return hresultPointer
	}
	out := (*uintptr)(unsafe.Pointer(ppv))
	*out = 0
	if riid == 0 {
		return hresultNoInterface
	}
	requested := *(*syscall.GUID)(unsafe.Pointer(riid))
	if requested != iidIDropSource && requested != iidIUnknown {
		return hresultNoInterface
	}
	*out = this
	return hresultOK
}

func dropSourceAddRef(this uintptr) uintptr { return 1 }

func dropSourceRelease(this uintptr) uintptr { return 1 }

func dropSourceQueryContinueDrag(this, escapePressed, keyState uintptr) uintptr {
	if escapePressed != 0 {
		return dragdropSCancel
	}
	if keyState&mkLButton == 0 {
		return dragdropSDrop
	}
	return hresultOK
}

func dropSourceGiveFeedback(this, effect uintptr) uintptr { return dragdropSUseDefaultCursors }

type shellDropPayload struct {
	folder uintptr
	items  []uintptr
}

func (p *shellDropPayload) free() {
	for _, pidl := range p.items {
		procILFree.Call(pidl)
	}
	if p.folder != 0 {
		procILFree.Call(p.folder)
	}
	p.items = nil
	p.folder = 0
}

func newShellDropPayload(paths []string) (*shellDropPayload, error) {
	payload := &shellDropPayload{}
	for _, path := range paths {
		wide, err := syscall.UTF16PtrFromString(path)
		if err != nil {
			continue
		}
		pidl, _, _ := procILCreateFromPathW.Call(uintptr(unsafe.Pointer(wide)))
		if pidl == 0 {
			continue
		}
		if payload.folder == 0 {
			parent, _, _ := procILClone.Call(pidl)
			removed, _, _ := procILRemoveLastID.Call(parent)
			if parent != 0 && removed != 0 {
				payload.folder = parent
			} else if parent != 0 {
				procILFree.Call(parent)
			}
		}
		payload.items = append(payload.items, pidl)
	}
	if payload.folder == 0 || len(payload.items) == 0 {
		payload.free()
		return nil, errors.New("no shell items for the given paths")
	}
	return payload, nil
}

func (p *shellDropPayload) childArray() []uintptr {
	children := make([]uintptr, 0, len(p.items))
	for _, pidl := range p.items {
		child, _, _ := procILFindLastID.Call(pidl)
		if child != 0 {
			children = append(children, child)
		}
	}
	return children
}

type windowsDrag struct {
	payload *shellDropPayload
	object  unsafe.Pointer
}

func (d *windowsDrag) release() {
	(*IDataObject)(d.object).Vtbl.CallRelease(d.object)
	d.payload.free()
}

func newWindowsDrag(paths []string) (*windowsDrag, error) {
	payload, err := newShellDropPayload(paths)
	if err != nil {
		return nil, err
	}

	children := payload.childArray()
	if len(children) == 0 {
		payload.free()
		return nil, errors.New("no drag item ids resolved")
	}

	var dataObject unsafe.Pointer
	hr, _, _ := procSHCreateDataObject.Call(
		payload.folder,
		uintptr(len(children)),
		uintptr(unsafe.Pointer(&children[0])),
		0,
		uintptr(unsafe.Pointer(&iidIDataObject)),
		uintptr(unsafe.Pointer(&dataObject)),
	)
	runtime.KeepAlive(children)
	if int32(hr) < 0 || dataObject == nil {
		payload.free()
		return nil, fmt.Errorf("SHCreateDataObject failed: 0x%08x", uint32(hr))
	}
	return &windowsDrag{payload: payload, object: dataObject}, nil
}

func runWindowsFileDrag(paths []string) (uint32, error) {
	if hr, _, _ := procOleInitialize.Call(0); hr != hresultOK && hr != 1 {
		trace("start-drag", fmt.Sprintf("OleInitialize=0x%08x (thread is not an STA)", uint32(hr)))
	}

	drag, err := newWindowsDrag(paths)
	if err != nil {
		return 0, err
	}
	defer drag.release()

	// No drag image is attached on purpose: OLE renders a supplied bitmap by
	// keying out its background colour, which cuts holes into assets that contain
	// that colour, and a drag preview that damages the asset is worse than none.
	// Windows draws its own default drag feedback instead.
	var effect uint32
	hr, _, _ := procDoDragDrop.Call(
		uintptr(drag.object),
		uintptr(unsafe.Pointer(theDropSource)),
		dropeffectCopy,
		uintptr(unsafe.Pointer(&effect)),
	)
	if int32(hr) < 0 {
		return effect, fmt.Errorf("DoDragDrop failed: 0x%08x", uint32(hr))
	}
	return effect, nil
}

func StartFiles(paths []string, opts Options) error {
	defer callOnEnd(opts.OnEnd)
	if len(paths) == 0 {
		return errors.New("no paths to drag")
	}
	valid := ValidatePaths(paths)
	if len(valid) == 0 {
		return errors.New("no draggable files resolved")
	}
	if state, _, _ := procGetAsyncKeyState.Call(vkLButton); state&0x8000 == 0 {
		trace("start-drag", "aborted: left mouse button already released")
		return errors.New("drag gesture already ended")
	}
	trace("start-drag", fmt.Sprintf("platform=windows items=%d paths=%v", len(valid), valid))
	effect, err := runWindowsFileDrag(valid)
	if err != nil {
		trace("drag-out-finished", fmt.Sprintf("error=%v", err))
		return err
	}
	trace("drag-out-finished", fmt.Sprintf("effect=0x%x accepted=%t items=%d", effect, effect != 0, len(valid)))
	return nil
}

func CopyFiles(paths []string) error {
	if len(paths) == 0 {
		return errors.New("no files to copy")
	}
	_, _, _ = procOleInitialize.Call(0)
	drag, err := newWindowsDrag(paths)
	if err != nil {
		return err
	}
	defer drag.release()
	hr, _, _ := procOleSetClipboard.Call(uintptr(drag.object))
	if int32(hr) < 0 {
		return fmt.Errorf("OleSetClipboard failed: 0x%08x", uint32(hr))
	}
	_, _, _ = procOleFlushClipboard.Call()
	return nil
}

func InstallHook() {}

func CanStartNativeFilesDrag() bool { return false }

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
