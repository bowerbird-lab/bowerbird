//go:build darwin && !ios

package nsapp

import (
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"bowerbird/pkg/ingest"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

const (
	macDragOperationNone     uintptr = 0
	macDragOperationCopy     uintptr = 1
	macUTF8StringEncoding    uint    = 4
	macBitmapImageFilePNG    uint    = 4
)

var macWebDropExtraTypes = []string{
	"public.url",
	"public.html",
	"public.utf8-plain-text",
	"public.png",
	"public.jpeg",
	"public.tiff",
	"Apple HTML pasteboard type",
	"WebURLsWithTitlesPboardType",
	"NSURLPboardType",
	"NSStringPboardType",
}

type macWebDropWindow struct {
	ws      *Workspace
	allowed atomic.Bool
}

var (
	macWebDropMu        sync.RWMutex
	macWebDropWindows   = map[uintptr]*macWebDropWindow{}
	macWebDropActive    = map[uintptr]bool{}
	macWebDropMainMu    sync.Mutex
	macWebDropMainQueue []func()

	macWebDropInitOnce sync.Once
	macWebDropHookOnce sync.Once
	macWebDropReady    bool

	macWebDropDispatchAsyncF func(queue, context, work uintptr)
	macWebDropMainQ          uintptr
	macWebDropMainWork       uintptr
	macWebDropPoolPush       func() uintptr
	macWebDropPoolPop        func(uintptr)
	macWebDropGetMethod      func(objc.Class, objc.SEL) uintptr
	macWebDropGetIMP         func(uintptr) uintptr
	macWebDropSetIMP         func(uintptr, uintptr) uintptr

	origSurfaceDraggingEntered uintptr
	origSurfaceDraggingUpdated uintptr
	origSurfaceDraggingExited  uintptr
	origSurfaceDraggingEnded   uintptr
	origSurfacePrepareForDrag  uintptr
	origSurfacePerformDrag     uintptr

	cbSurfaceDraggingEntered uintptr
	cbSurfaceDraggingUpdated uintptr
	cbSurfaceDraggingExited  uintptr
	cbSurfaceDraggingEnded   uintptr
	cbSurfacePrepareForDrag  uintptr
	cbSurfacePerformDrag     uintptr

	wdClsNSString         objc.Class
	wdClsNSArray          objc.Class
	wdClsNSMutableArray   objc.Class
	wdClsNSDictionary     objc.Class
	wdClsNSURL            objc.Class
	wdClsNSBitmapImageRep objc.Class

	wdSelAlloc                     objc.SEL
	wdSelInitWithBytesLenEnc       objc.SEL
	wdSelAutorelease               objc.SEL
	wdSelArray                     objc.SEL
	wdSelArrayWithObject           objc.SEL
	wdSelDictionary                objc.SEL
	wdSelAddObject                 objc.SEL
	wdSelContainsObject            objc.SEL
	wdSelCount                     objc.SEL
	wdSelObjectAtIndex             objc.SEL
	wdSelIsKindOfClass             objc.SEL
	wdSelWindow                    objc.SEL
	wdSelContentView               objc.SEL
	wdSelSubviews                  objc.SEL
	wdSelRegisteredDraggedTypes    objc.SEL
	wdSelRegisterForDraggedTypes   objc.SEL
	wdSelDraggingPasteboard        objc.SEL
	wdSelDraggingSource            objc.SEL
	wdSelRespondsToSelector        objc.SEL
	wdSelAvailableTypeFromArray    objc.SEL
	wdSelStringForType             objc.SEL
	wdSelDataForType               objc.SEL
	wdSelPropertyListForType       objc.SEL
	wdSelReadObjectsForClassesOpts objc.SEL
	wdSelAbsoluteString            objc.SEL
	wdSelDataUsingEncoding         objc.SEL
	wdSelBytes                     objc.SEL
	wdSelLength                    objc.SEL
	wdSelImageRepWithData          objc.SEL
	wdSelRepUsingTypeProps         objc.SEL

	wdValueDragProxyOnce  sync.Once
	wdValueDragProxyObj   objc.ID
	wdValueDragProxyStack []objc.ID
)

func bindWebDropSupport(cx *nsgocore.Scope, ws *Workspace) {
	if cx == nil || ws == nil {
		return
	}
	var currentWin uintptr
	var entry *macWebDropWindow

	cx.Effect(func() {
		allowed := ws.CurrentDropDestination().Kind != ingest.DestReject
		nh, ok := desktop.NativeWindow(cx)
		if !ok || nh.Kind != desktop.NativeHandleAppKit || nh.Object == 0 {
			return
		}
		winPtr := uintptr(nh.Object)
		if currentWin != winPtr {
			if currentWin != 0 {
				unregisterMacWebDropWindow(currentWin, entry)
			}
			currentWin = winPtr
			entry = &macWebDropWindow{ws: ws}
			entry.allowed.Store(allowed)
			registerMacWebDropWindow(winPtr, entry)
			scheduleMacWebDropAttach(winPtr)
			return
		}
		if entry != nil {
			entry.allowed.Store(allowed)
		}
	})

	cx.Cleanup(func() {
		if currentWin != 0 {
			unregisterMacWebDropWindow(currentWin, entry)
			currentWin = 0
			entry = nil
		}
	})
}

func registerMacWebDropWindow(winPtr uintptr, entry *macWebDropWindow) {
	macWebDropMu.Lock()
	macWebDropWindows[winPtr] = entry
	macWebDropMu.Unlock()
}

func unregisterMacWebDropWindow(winPtr uintptr, entry *macWebDropWindow) {
	macWebDropMu.Lock()
	if cur, ok := macWebDropWindows[winPtr]; ok && cur == entry {
		delete(macWebDropWindows, winPtr)
	}
	macWebDropMu.Unlock()
}

func lookupMacWebDropWindow(winPtr uintptr) *macWebDropWindow {
	macWebDropMu.RLock()
	entry := macWebDropWindows[winPtr]
	macWebDropMu.RUnlock()
	return entry
}

func initMacWebDropRuntime() bool {
	macWebDropInitOnce.Do(func() {
		sysLib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
		if err != nil {
			return
		}
		objcLib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
		if err != nil {
			return
		}
		if _, err := purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", purego.RTLD_GLOBAL|purego.RTLD_LAZY); err != nil {
			return
		}
		if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_GLOBAL|purego.RTLD_LAZY); err != nil {
			return
		}

		purego.RegisterLibFunc(&macWebDropDispatchAsyncF, sysLib, "dispatch_async_f")
		mainQ, err := purego.Dlsym(sysLib, "_dispatch_main_q")
		if err != nil {
			return
		}
		macWebDropMainQ = mainQ
		macWebDropMainWork = purego.NewCallback(func(uintptr) { runMacWebDropMainQueue() })

		purego.RegisterLibFunc(&macWebDropPoolPush, objcLib, "objc_autoreleasePoolPush")
		purego.RegisterLibFunc(&macWebDropPoolPop, objcLib, "objc_autoreleasePoolPop")
		purego.RegisterLibFunc(&macWebDropGetMethod, objcLib, "class_getInstanceMethod")
		purego.RegisterLibFunc(&macWebDropGetIMP, objcLib, "method_getImplementation")
		purego.RegisterLibFunc(&macWebDropSetIMP, objcLib, "method_setImplementation")

		wdClsNSString = objc.GetClass("NSString")
		wdClsNSArray = objc.GetClass("NSArray")
		wdClsNSMutableArray = objc.GetClass("NSMutableArray")
		wdClsNSDictionary = objc.GetClass("NSDictionary")
		wdClsNSURL = objc.GetClass("NSURL")
		wdClsNSBitmapImageRep = objc.GetClass("NSBitmapImageRep")

		wdSelAlloc = objc.RegisterName("alloc")
		wdSelInitWithBytesLenEnc = objc.RegisterName("initWithBytes:length:encoding:")
		wdSelAutorelease = objc.RegisterName("autorelease")
		wdSelArray = objc.RegisterName("array")
		wdSelArrayWithObject = objc.RegisterName("arrayWithObject:")
		wdSelDictionary = objc.RegisterName("dictionary")
		wdSelAddObject = objc.RegisterName("addObject:")
		wdSelContainsObject = objc.RegisterName("containsObject:")
		wdSelCount = objc.RegisterName("count")
		wdSelObjectAtIndex = objc.RegisterName("objectAtIndex:")
		wdSelIsKindOfClass = objc.RegisterName("isKindOfClass:")
		wdSelWindow = objc.RegisterName("window")
		wdSelContentView = objc.RegisterName("contentView")
		wdSelSubviews = objc.RegisterName("subviews")
		wdSelRegisteredDraggedTypes = objc.RegisterName("registeredDraggedTypes")
		wdSelRegisterForDraggedTypes = objc.RegisterName("registerForDraggedTypes:")
		wdSelDraggingPasteboard = objc.RegisterName("draggingPasteboard")
		wdSelDraggingSource = objc.RegisterName("draggingSource")
		wdSelRespondsToSelector = objc.RegisterName("respondsToSelector:")
		wdSelAvailableTypeFromArray = objc.RegisterName("availableTypeFromArray:")
		wdSelStringForType = objc.RegisterName("stringForType:")
		wdSelDataForType = objc.RegisterName("dataForType:")
		wdSelPropertyListForType = objc.RegisterName("propertyListForType:")
		wdSelReadObjectsForClassesOpts = objc.RegisterName("readObjectsForClasses:options:")
		wdSelAbsoluteString = objc.RegisterName("absoluteString")
		wdSelDataUsingEncoding = objc.RegisterName("dataUsingEncoding:")
		wdSelBytes = objc.RegisterName("bytes")
		wdSelLength = objc.RegisterName("length")
		wdSelImageRepWithData = objc.RegisterName("imageRepWithData:")
		wdSelRepUsingTypeProps = objc.RegisterName("representationUsingType:properties:")

		macWebDropReady = true
	})
	return macWebDropReady
}

func runMacWebDropMainQueue() {
	for {
		macWebDropMainMu.Lock()
		if len(macWebDropMainQueue) == 0 {
			macWebDropMainMu.Unlock()
			return
		}
		fn := macWebDropMainQueue[0]
		macWebDropMainQueue = macWebDropMainQueue[1:]
		macWebDropMainMu.Unlock()
		if fn != nil {
			pool := macWebDropPoolPush()
			fn()
			macWebDropPoolPop(pool)
		}
	}
}

func dispatchMacWebDropMain(fn func()) {
	if !initMacWebDropRuntime() {
		return
	}
	macWebDropMainMu.Lock()
	macWebDropMainQueue = append(macWebDropMainQueue, fn)
	macWebDropMainMu.Unlock()
	macWebDropDispatchAsyncF(macWebDropMainQ, 0, macWebDropMainWork)
}

func scheduleMacWebDropAttach(winPtr uintptr) {
	dispatchMacWebDropMain(func() {
		installNsgoSurfaceWebDropHooks()
		registerWindowSurfaceWebDropTypes(objc.ID(winPtr))
	})
}

func installNsgoSurfaceWebDropHooks() {
	macWebDropHookOnce.Do(func() {
		cls := objc.GetClass("NsgoSurface")
		if cls == 0 {
			return
		}
		swizzle := func(selName string, orig *uintptr, cb uintptr) {
			m := macWebDropGetMethod(cls, objc.RegisterName(selName))
			if m == 0 {
				return
			}
			*orig = macWebDropGetIMP(m)
			macWebDropSetIMP(m, cb)
		}

		cbSurfaceDraggingEntered = purego.NewCallback(macSurfaceDraggingEntered)
		cbSurfaceDraggingUpdated = purego.NewCallback(macSurfaceDraggingUpdated)
		cbSurfaceDraggingExited = purego.NewCallback(macSurfaceDraggingExited)
		cbSurfaceDraggingEnded = purego.NewCallback(macSurfaceDraggingEnded)
		cbSurfacePrepareForDrag = purego.NewCallback(macSurfacePrepareForDrag)
		cbSurfacePerformDrag = purego.NewCallback(macSurfacePerformDrag)

		swizzle("draggingEntered:", &origSurfaceDraggingEntered, cbSurfaceDraggingEntered)
		swizzle("draggingUpdated:", &origSurfaceDraggingUpdated, cbSurfaceDraggingUpdated)
		swizzle("draggingExited:", &origSurfaceDraggingExited, cbSurfaceDraggingExited)
		swizzle("draggingEnded:", &origSurfaceDraggingEnded, cbSurfaceDraggingEnded)
		swizzle("prepareForDragOperation:", &origSurfacePrepareForDrag, cbSurfacePrepareForDrag)
		swizzle("performDragOperation:", &origSurfacePerformDrag, cbSurfacePerformDrag)
	})
}

func registerWindowSurfaceWebDropTypes(win objc.ID) {
	if win == 0 {
		return
	}
	clsSurface := objc.GetClass("NsgoSurface")
	if clsSurface == 0 {
		return
	}
	root := win.Send(wdSelContentView)
	if root == 0 {
		return
	}
	var walk func(v objc.ID)
	walk = func(v objc.ID) {
		if v == 0 {
			return
		}
		if objc.Send[bool](v, wdSelIsKindOfClass, objc.ID(clsSurface)) {
			appendDraggedTypes(v, macWebDropExtraTypes)
		}
		subs := v.Send(wdSelSubviews)
		if subs == 0 {
			return
		}
		n := objc.Send[uint](subs, wdSelCount)
		for i := range n {
			walk(subs.Send(wdSelObjectAtIndex, i))
		}
	}
	walk(root)
}

func appendDraggedTypes(view objc.ID, extras []string) {
	arr := objc.ID(wdClsNSMutableArray).Send(wdSelArray)
	if existing := view.Send(wdSelRegisteredDraggedTypes); existing != 0 {
		n := objc.Send[uint](existing, wdSelCount)
		for i := range n {
			if obj := existing.Send(wdSelObjectAtIndex, i); obj != 0 {
				arr.Send(wdSelAddObject, obj)
			}
		}
	}
	for _, t := range extras {
		s := makeNSString(t)
		if s != 0 && !objc.Send[bool](arr, wdSelContainsObject, s) {
			arr.Send(wdSelAddObject, s)
		}
	}
	view.Send(wdSelRegisterForDraggedTypes, arr)
}

func getValueDragInfoProxy() objc.ID {
	wdValueDragProxyOnce.Do(func() {
		cls := objc.GetClass("BowerbirdValueDragInfoProxy")
		if cls == 0 {
			var err error
			cls, err = objc.RegisterClass(
				"BowerbirdValueDragInfoProxy",
				objc.GetClass("NSObject"),
				nil,
				nil,
				[]objc.MethodDef{
					{
						Cmd: wdSelDraggingPasteboard,
						Fn: func(objc.ID, objc.SEL) objc.ID {
							return 0
						},
					},
					{
						Cmd: wdSelRespondsToSelector,
						Fn: func(_ objc.ID, _ objc.SEL, s objc.SEL) bool {
							if s == wdSelDraggingPasteboard {
								return true
							}
							if n := len(wdValueDragProxyStack); n > 0 {
								return objc.Send[bool](wdValueDragProxyStack[n-1], wdSelRespondsToSelector, s)
							}
							return false
						},
					},
					{
						Cmd: objc.RegisterName("forwardingTargetForSelector:"),
						Fn: func(objc.ID, objc.SEL, objc.SEL) objc.ID {
							if n := len(wdValueDragProxyStack); n > 0 {
								return wdValueDragProxyStack[n-1]
							}
							return 0
						},
					},
				},
			)
			if err != nil {
				return
			}
		}
		wdValueDragProxyObj = objc.ID(cls).Send(wdSelAlloc).Send(objc.RegisterName("init"))
	})
	return wdValueDragProxyObj
}

func isInProcessNsgoValueDrag(info objc.ID) bool {
	if info == 0 {
		return false
	}
	cls := objc.GetClass("NsgoDragSessionSource")
	if cls == 0 {
		return false
	}
	if !objc.Send[bool](info, wdSelRespondsToSelector, wdSelDraggingSource) {
		return false
	}
	src := info.Send(wdSelDraggingSource)
	return src != 0 && objc.Send[bool](src, wdSelIsKindOfClass, objc.ID(cls))
}

func macSurfaceDraggingEntered(self, cmd, info uintptr) uintptr {
	if isInProcessNsgoValueDrag(objc.ID(info)) {
		delete(macWebDropActive, self)
		if origSurfaceDraggingEntered == 0 {
			return macDragOperationNone
		}
		proxy := getValueDragInfoProxy()
		if proxy == 0 {
			orig, _, _ := purego.SyscallN(origSurfaceDraggingEntered, self, cmd, info)
			return orig
		}
		wdValueDragProxyStack = append(wdValueDragProxyStack, objc.ID(info))
		orig, _, _ := purego.SyscallN(origSurfaceDraggingEntered, self, cmd, uintptr(proxy))
		wdValueDragProxyStack = wdValueDragProxyStack[:len(wdValueDragProxyStack)-1]
		return orig
	}
	var orig uintptr
	if origSurfaceDraggingEntered != 0 {
		orig, _, _ = purego.SyscallN(origSurfaceDraggingEntered, self, cmd, info)
	}
	delete(macWebDropActive, self)
	if orig != 0 {
		return orig
	}
	win := objc.ID(self).Send(wdSelWindow)
	entry := lookupMacWebDropWindow(uintptr(win))
	if entry == nil || !entry.allowed.Load() {
		return macDragOperationNone
	}
	pool := macWebDropPoolPush()
	defer macWebDropPoolPop(pool)
	pb := objc.ID(info).Send(wdSelDraggingPasteboard)
	if pasteboardHasWebDrop(pb) {
		macWebDropActive[self] = true
		return macDragOperationCopy
	}
	return macDragOperationNone
}

func macSurfaceDraggingUpdated(self, cmd, info uintptr) uintptr {
	var orig uintptr
	if origSurfaceDraggingUpdated != 0 {
		orig, _, _ = purego.SyscallN(origSurfaceDraggingUpdated, self, cmd, info)
	}
	if orig != 0 {
		return orig
	}
	if macWebDropActive[self] {
		return macDragOperationCopy
	}
	return macDragOperationNone
}

func macSurfaceDraggingExited(self, cmd, info uintptr) {
	delete(macWebDropActive, self)
	if origSurfaceDraggingExited != 0 {
		purego.SyscallN(origSurfaceDraggingExited, self, cmd, info)
	}
}

func macSurfaceDraggingEnded(self, cmd, info uintptr) {
	delete(macWebDropActive, self)
	if origSurfaceDraggingEnded != 0 {
		purego.SyscallN(origSurfaceDraggingEnded, self, cmd, info)
	}
}

func macSurfacePrepareForDrag(self, cmd, info uintptr) uintptr {
	if origSurfacePrepareForDrag != 0 {
		r1, _, _ := purego.SyscallN(origSurfacePrepareForDrag, self, cmd, info)
		if byte(r1) != 0 {
			return 1
		}
	}
	if macWebDropActive[self] {
		return 1
	}
	return 0
}

func macSurfacePerformDrag(self, cmd, info uintptr) uintptr {
	if origSurfacePerformDrag != 0 {
		r1, _, _ := purego.SyscallN(origSurfacePerformDrag, self, cmd, info)
		if byte(r1) != 0 {
			delete(macWebDropActive, self)
			return 1
		}
	}
	active := macWebDropActive[self]
	delete(macWebDropActive, self)
	if !active {
		return 0
	}
	win := objc.ID(self).Send(wdSelWindow)
	entry := lookupMacWebDropWindow(uintptr(win))
	if entry == nil || entry.ws == nil {
		return 0
	}
	pool := macWebDropPoolPush()
	defer macWebDropPoolPop(pool)
	pb := objc.ID(info).Send(wdSelDraggingPasteboard)
	payload := extractWebDropPayload(pb)
	if !payload.HasContent() {
		return 0
	}
	ws := entry.ws
	ws.postUI(func() {
		ws.HandleWebDrop(payload, ws.CurrentDropDestination())
	})
	return 1
}

func pasteboardHasWebDrop(pb objc.ID) bool {
	if pb == 0 {
		return false
	}
	if availablePasteboardType(pb, "public.png", "public.jpeg", "public.tiff", "public.url", "NSURLPboardType", "WebURLsWithTitlesPboardType") != "" {
		return true
	}
	if t := availablePasteboardType(pb, "public.html", "Apple HTML pasteboard type"); t != "" {
		if raw := readNSData(pb.Send(wdSelDataForType, makeNSString(t))); len(raw) > 0 {
			lower := strings.ToLower(string(raw))
			if strings.Contains(lower, "<img") || strings.Contains(lower, "<source") ||
				strings.Contains(lower, "http://") || strings.Contains(lower, "https://") ||
				strings.Contains(lower, "data:image/") {
				return true
			}
		}
	}
	if t := availablePasteboardType(pb, "public.utf8-plain-text", "NSStringPboardType"); t != "" {
		txt := readNSString(pb.Send(wdSelStringForType, makeNSString(t)))
		if len(ingest.NormalizeURLs([]string{txt})) > 0 {
			return true
		}
	}
	return false
}

func extractWebDropPayload(pb objc.ID) WebDropPayload {
	var payload WebDropPayload
	if pb == 0 {
		return payload
	}

	seenURL := map[string]bool{}
	addURL := func(raw string) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || seenURL[trimmed] {
			return
		}
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "file://") {
			return
		}
		if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || ingest.IsDataMediaURI(trimmed) {
			seenURL[trimmed] = true
			payload.URLs = append(payload.URLs, trimmed)
		}
	}

	for _, t := range []string{"public.url", "NSURLPboardType"} {
		addURL(readNSString(pb.Send(wdSelStringForType, makeNSString(t))))
	}

	classes := objc.ID(wdClsNSArray).Send(wdSelArrayWithObject, objc.ID(wdClsNSURL))
	if objs := pb.Send(wdSelReadObjectsForClassesOpts, classes, objc.ID(0)); objs != 0 {
		n := objc.Send[uint](objs, wdSelCount)
		for i := range n {
			if u := objs.Send(wdSelObjectAtIndex, i); u != 0 {
				addURL(readNSString(u.Send(wdSelAbsoluteString)))
			}
		}
	}

	if plist := pb.Send(wdSelPropertyListForType, makeNSString("WebURLsWithTitlesPboardType")); plist != 0 && objc.Send[bool](plist, wdSelIsKindOfClass, objc.ID(wdClsNSArray)) {
		if objc.Send[uint](plist, wdSelCount) >= 1 {
			if urlArr := plist.Send(wdSelObjectAtIndex, uint(0)); urlArr != 0 && objc.Send[bool](urlArr, wdSelIsKindOfClass, objc.ID(wdClsNSArray)) {
				n := objc.Send[uint](urlArr, wdSelCount)
				for i := range n {
					if item := urlArr.Send(wdSelObjectAtIndex, i); item != 0 && objc.Send[bool](item, wdSelIsKindOfClass, objc.ID(wdClsNSString)) {
						addURL(readNSString(item))
					}
				}
			}
		}
		if objc.Send[uint](plist, wdSelCount) >= 2 {
			if titleArr := plist.Send(wdSelObjectAtIndex, uint(1)); titleArr != 0 && objc.Send[bool](titleArr, wdSelIsKindOfClass, objc.ID(wdClsNSArray)) {
				if objc.Send[uint](titleArr, wdSelCount) >= 1 {
					if item := titleArr.Send(wdSelObjectAtIndex, uint(0)); item != 0 && objc.Send[bool](item, wdSelIsKindOfClass, objc.ID(wdClsNSString)) {
						payload.Title = strings.TrimSpace(readNSString(item))
					}
				}
			}
		}
	}

	if title := strings.TrimSpace(readNSString(pb.Send(wdSelStringForType, makeNSString("public.url-name")))); title != "" {
		payload.Title = title
	}

	for _, t := range []string{"public.html", "Apple HTML pasteboard type"} {
		if raw := readNSData(pb.Send(wdSelDataForType, makeNSString(t))); len(raw) > 0 {
			payload.HTML = raw
			break
		}
	}

	for _, t := range []string{"public.utf8-plain-text", "NSStringPboardType"} {
		if txt := strings.TrimSpace(readNSString(pb.Send(wdSelStringForType, makeNSString(t)))); txt != "" {
			payload.Text = txt
			break
		}
	}

	if raw := readNSData(pb.Send(wdSelDataForType, makeNSString("public.png"))); len(raw) > 0 {
		payload.ImageData = raw
		payload.ImageExt = "png"
	} else if raw := readNSData(pb.Send(wdSelDataForType, makeNSString("public.jpeg"))); len(raw) > 0 {
		payload.ImageData = raw
		payload.ImageExt = "jpg"
	} else if tiffID := pb.Send(wdSelDataForType, makeNSString("public.tiff")); tiffID != 0 {
		if pngBytes := convertNSImageDataToPNG(tiffID); len(pngBytes) > 0 {
			payload.ImageData = pngBytes
			payload.ImageExt = "png"
		}
	}

	return payload
}

func convertNSImageDataToPNG(dataID objc.ID) []byte {
	if dataID == 0 || wdClsNSBitmapImageRep == 0 {
		return nil
	}
	rep := objc.ID(wdClsNSBitmapImageRep).Send(wdSelImageRepWithData, dataID)
	if rep == 0 {
		return nil
	}
	props := objc.ID(wdClsNSDictionary).Send(wdSelDictionary)
	pngData := rep.Send(wdSelRepUsingTypeProps, macBitmapImageFilePNG, props)
	return readNSData(pngData)
}

func availablePasteboardType(pb objc.ID, types ...string) string {
	arr := objc.ID(wdClsNSMutableArray).Send(wdSelArray)
	for _, t := range types {
		if s := makeNSString(t); s != 0 {
			arr.Send(wdSelAddObject, s)
		}
	}
	matched := pb.Send(wdSelAvailableTypeFromArray, arr)
	return readNSString(matched)
}

func makeNSString(s string) objc.ID {
	b := []byte(s)
	var ptr uintptr
	if len(b) > 0 {
		ptr = uintptr(unsafe.Pointer(&b[0]))
	}
	res := objc.ID(wdClsNSString).Send(wdSelAlloc).Send(wdSelInitWithBytesLenEnc, ptr, uint(len(b)), macUTF8StringEncoding).Send(wdSelAutorelease)
	runtime.KeepAlive(b)
	return res
}

func readNSString(id objc.ID) string {
	if id == 0 {
		return ""
	}
	data := id.Send(wdSelDataUsingEncoding, macUTF8StringEncoding)
	b := readNSData(data)
	if len(b) == 0 {
		return ""
	}
	return string(b)
}

func readNSData(id objc.ID) []byte {
	if id == 0 {
		return nil
	}
	n := objc.Send[uint](id, wdSelLength)
	if n == 0 {
		return nil
	}
	ptr := objc.Send[uintptr](id, wdSelBytes)
	if ptr == 0 {
		return nil
	}
	out := make([]byte, n)
	copy(out, unsafe.Slice((*byte)(unsafe.Pointer(ptr)), n))
	return out
}
