//go:build darwin && !ios && !cgo

package core

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	nsDragOperationCopy    uint = 1
	nsDragOperationGeneric uint = 4

	nsDraggingFormationNone int = 0

	nsEventTypeLeftMouseDown    uint = 1
	nsEventTypeLeftMouseDragged uint = 6
)

type cgPoint struct {
	X, Y float64
}

type cgSize struct {
	Width, Height float64
}

type cgRect struct {
	Origin cgPoint
	Size   cgSize
}

var (
	darwinDragOnce sync.Once
	darwinDragErr  error

	darwinDispatchAsyncF func(queue, context, work uintptr)
	darwinMainQueue      uintptr
	darwinMainWork       uintptr
	darwinPoolPush       func() uintptr
	darwinPoolPop        func(uintptr)

	darwinMainMu    sync.Mutex
	darwinMainFuncs []func()

	darwinDragEndMu sync.Mutex
	darwinDragEndFn func()

	darwinDragSource objc.ID

	selAlloc                                         objc.SEL
	selInit                                          objc.SEL
	selRelease                                       objc.SEL
	selSharedApplication                             objc.SEL
	selCurrentEvent                                  objc.SEL
	selType                                          objc.SEL
	selWindow                                        objc.SEL
	selKeyWindow                                     objc.SEL
	selMainWindow                                    objc.SEL
	selContentView                                   objc.SEL
	selIsFlipped                                     objc.SEL
	selMouseLocationOutsideOfEventStream             objc.SEL
	selConvertPointFromView                          objc.SEL
	selWindowNumber                                  objc.SEL
	selTimestamp                                     objc.SEL
	selModifierFlags                                 objc.SEL
	selPressedMouseButtons                           objc.SEL
	selMouseEventWithType                            objc.SEL
	selStringWithUTF8String                          objc.SEL
	selFileURLWithPathIsDirectory                    objc.SEL
	selArrayWithCapacity                             objc.SEL
	selAddObject                                     objc.SEL
	selCount                                         objc.SEL
	selFirstObject                                   objc.SEL
	selDataWithBytesLength                           objc.SEL
	selInitWithData                                  objc.SEL
	selInitWithContentsOfFile                        objc.SEL
	selIsValid                                       objc.SEL
	selRepresentations                               objc.SEL
	selPixelsWide                                    objc.SEL
	selPixelsHigh                                    objc.SEL
	selSetSize                                       objc.SEL
	selSize                                          objc.SEL
	selSharedWorkspace                               objc.SEL
	selIconForFile                                   objc.SEL
	selInitWithPasteboardWriter                      objc.SEL
	selSetDraggingFrameContents                      objc.SEL
	selBeginDraggingSessionWithItemsEventSource      objc.SEL
	selSetAnimatesToStartingPositionsOnCancelOrFail  objc.SEL
	selSetDraggingFormation                          objc.SEL
	selGeneralPasteboard                             objc.SEL
	selClearContents                                 objc.SEL
	selWriteObjects                                  objc.SEL
	selSetPropertyListForType                        objc.SEL
	selDraggingPasteboard                            objc.SEL
	selIsMainThread                                  objc.SEL
)

func initDarwinDrag() error {
	darwinDragOnce.Do(func() {
		sysLib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
		if err != nil {
			darwinDragErr = fmt.Errorf("dlopen libSystem: %w", err)
			return
		}
		objcLib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
		if err != nil {
			darwinDragErr = fmt.Errorf("dlopen libobjc: %w", err)
			return
		}
		if _, err := purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", purego.RTLD_GLOBAL|purego.RTLD_LAZY); err != nil {
			darwinDragErr = fmt.Errorf("dlopen Foundation: %w", err)
			return
		}
		if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_GLOBAL|purego.RTLD_LAZY); err != nil {
			darwinDragErr = fmt.Errorf("dlopen AppKit: %w", err)
			return
		}

		purego.RegisterLibFunc(&darwinDispatchAsyncF, sysLib, "dispatch_async_f")
		mainQ, err := purego.Dlsym(sysLib, "_dispatch_main_q")
		if err != nil {
			darwinDragErr = fmt.Errorf("dlsym _dispatch_main_q: %w", err)
			return
		}
		darwinMainQueue = mainQ
		darwinMainWork = purego.NewCallback(func(uintptr) { runDarwinMainFuncs() })

		purego.RegisterLibFunc(&darwinPoolPush, objcLib, "objc_autoreleasePoolPush")
		purego.RegisterLibFunc(&darwinPoolPop, objcLib, "objc_autoreleasePoolPop")

		selAlloc = objc.RegisterName("alloc")
		selInit = objc.RegisterName("init")
		selRelease = objc.RegisterName("release")
		selSharedApplication = objc.RegisterName("sharedApplication")
		selCurrentEvent = objc.RegisterName("currentEvent")
		selType = objc.RegisterName("type")
		selWindow = objc.RegisterName("window")
		selKeyWindow = objc.RegisterName("keyWindow")
		selMainWindow = objc.RegisterName("mainWindow")
		selContentView = objc.RegisterName("contentView")
		selIsFlipped = objc.RegisterName("isFlipped")
		selMouseLocationOutsideOfEventStream = objc.RegisterName("mouseLocationOutsideOfEventStream")
		selConvertPointFromView = objc.RegisterName("convertPoint:fromView:")
		selWindowNumber = objc.RegisterName("windowNumber")
		selTimestamp = objc.RegisterName("timestamp")
		selModifierFlags = objc.RegisterName("modifierFlags")
		selPressedMouseButtons = objc.RegisterName("pressedMouseButtons")
		selMouseEventWithType = objc.RegisterName("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:")
		selStringWithUTF8String = objc.RegisterName("stringWithUTF8String:")
		selFileURLWithPathIsDirectory = objc.RegisterName("fileURLWithPath:isDirectory:")
		selArrayWithCapacity = objc.RegisterName("arrayWithCapacity:")
		selAddObject = objc.RegisterName("addObject:")
		selCount = objc.RegisterName("count")
		selFirstObject = objc.RegisterName("firstObject")
		selDataWithBytesLength = objc.RegisterName("dataWithBytes:length:")
		selInitWithData = objc.RegisterName("initWithData:")
		selInitWithContentsOfFile = objc.RegisterName("initWithContentsOfFile:")
		selIsValid = objc.RegisterName("isValid")
		selRepresentations = objc.RegisterName("representations")
		selPixelsWide = objc.RegisterName("pixelsWide")
		selPixelsHigh = objc.RegisterName("pixelsHigh")
		selSetSize = objc.RegisterName("setSize:")
		selSize = objc.RegisterName("size")
		selSharedWorkspace = objc.RegisterName("sharedWorkspace")
		selIconForFile = objc.RegisterName("iconForFile:")
		selInitWithPasteboardWriter = objc.RegisterName("initWithPasteboardWriter:")
		selSetDraggingFrameContents = objc.RegisterName("setDraggingFrame:contents:")
		selBeginDraggingSessionWithItemsEventSource = objc.RegisterName("beginDraggingSessionWithItems:event:source:")
		selSetAnimatesToStartingPositionsOnCancelOrFail = objc.RegisterName("setAnimatesToStartingPositionsOnCancelOrFail:")
		selSetDraggingFormation = objc.RegisterName("setDraggingFormation:")
		selGeneralPasteboard = objc.RegisterName("generalPasteboard")
		selClearContents = objc.RegisterName("clearContents")
		selWriteObjects = objc.RegisterName("writeObjects:")
		selSetPropertyListForType = objc.RegisterName("setPropertyList:forType:")
		selDraggingPasteboard = objc.RegisterName("draggingPasteboard")
		selIsMainThread = objc.RegisterName("isMainThread")

		var protocols []*objc.Protocol
		if p := objc.GetProtocol("NSDraggingSource"); p != nil {
			protocols = append(protocols, p)
		}
		cls := objc.GetClass("BowerbirdNativeFileDragSource")
		if cls == 0 {
			var regErr error
			cls, regErr = objc.RegisterClass(
				"BowerbirdNativeFileDragSource",
				objc.GetClass("NSObject"),
				protocols,
				nil,
				[]objc.MethodDef{
					{
						Cmd: objc.RegisterName("draggingSession:sourceOperationMaskForDraggingContext:"),
						Fn: func(objc.ID, objc.SEL, objc.ID, int) uint {
							return nsDragOperationCopy | nsDragOperationGeneric
						},
					},
					{
						Cmd: objc.RegisterName("draggingSession:endedAtPoint:operation:"),
						Fn: func(objc.ID, objc.SEL, objc.ID, cgPoint, uint) {
							fireDarwinDragEnded()
						},
					},
				},
			)
			if regErr != nil {
				darwinDragErr = fmt.Errorf("register NSDraggingSource class: %w", regErr)
				return
			}
		}
		darwinDragSource = objc.ID(cls).Send(selAlloc).Send(selInit)
	})
	return darwinDragErr
}

func runOnDarwinMain(fn func()) {
	if fn == nil {
		return
	}
	if objc.Send[bool](objc.ID(objc.GetClass("NSThread")), selIsMainThread) {
		fn()
		return
	}
	darwinMainMu.Lock()
	darwinMainFuncs = append(darwinMainFuncs, fn)
	first := len(darwinMainFuncs) == 1
	darwinMainMu.Unlock()
	if first {
		darwinDispatchAsyncF(darwinMainQueue, 0, darwinMainWork)
	}
}

func runDarwinMainFuncs() {
	darwinMainMu.Lock()
	fns := darwinMainFuncs
	darwinMainFuncs = nil
	darwinMainMu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

func setDarwinDragEndCallback(fn func()) {
	darwinDragEndMu.Lock()
	darwinDragEndFn = fn
	darwinDragEndMu.Unlock()
}

func fireDarwinDragEnded() {
	darwinDragEndMu.Lock()
	fn := darwinDragEndFn
	darwinDragEndFn = nil
	darwinDragEndMu.Unlock()
	if fn != nil {
		fn()
	}
}

func nsString(s string) objc.ID {
	return objc.ID(objc.GetClass("NSString")).Send(selStringWithUTF8String, s)
}

func withAutoreleasePool(fn func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := darwinPoolPush()
	defer darwinPoolPop(pool)
	fn()
}

type validatedFile struct {
	path  string
	isDir bool
}

func validateDragPaths(paths []string) []validatedFile {
	seen := make(map[string]bool, len(paths))
	out := make([]validatedFile, 0, len(paths))
	for _, p := range paths {
		if p == "" || seen[p] {
			continue
		}
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		seen[p] = true
		out = append(out, validatedFile{path: p, isDir: info.IsDir()})
	}
	return out
}

// StartDragItems starts a native drag session for the given asset items.
func (m *LibraryManager) StartDragItems(ids []string) error {
	if len(ids) == 0 {
		return errors.New("no items to drag")
	}
	paths := make([]string, 0, len(ids))
	for _, id := range ids {
		if item, err := m.GetItem(id); err == nil && item != nil && item.FilePath != "" {
			paths = append(paths, item.FilePath)
		}
	}
	if len(paths) == 0 {
		return errors.New("no valid files to drag")
	}
	return StartNativeFilesDrag(paths, nil, 0, 0, nil)
}

// StartNativeFilesDrag starts a native macOS NSDraggingSession for one or more
// file paths using purego/objc (no cgo required, compatible with NSGo builds).
func StartNativeFilesDrag(paths []string, previewPNG []byte, hotspotX, hotspotY float64, onEnd func()) error {
	if len(paths) == 0 {
		if onEnd != nil {
			onEnd()
		}
		return errors.New("no paths to drag")
	}
	if err := initDarwinDrag(); err != nil {
		if onEnd != nil {
			onEnd()
		}
		return err
	}

	files := validateDragPaths(paths)
	if len(files) == 0 {
		if onEnd != nil {
			onEnd()
		}
		return errors.New("no existing files to drag")
	}

	var imgCopy []byte
	if len(previewPNG) > 0 {
		imgCopy = append([]byte(nil), previewPNG...)
	}

	setDarwinDragEndCallback(onEnd)

	runOnDarwinMain(func() {
		withAutoreleasePool(func() {
			clsNSEvent := objc.ID(objc.GetClass("NSEvent"))
			if objc.Send[uint](clsNSEvent, selPressedMouseButtons)&1 == 0 {
				LogDragTrace("native-drag", "aborted: left mouse button not pressed")
				fireDarwinDragEnded()
				return
			}

			nsApp := objc.ID(objc.GetClass("NSApplication")).Send(selSharedApplication)
			event := nsApp.Send(selCurrentEvent)
			var window objc.ID
			if event != 0 {
				window = event.Send(selWindow)
			}
			if window == 0 {
				window = nsApp.Send(selKeyWindow)
			}
			if window == 0 {
				window = nsApp.Send(selMainWindow)
			}
			if window == 0 {
				LogDragTrace("native-drag", "aborted: no active window")
				fireDarwinDragEnded()
				return
			}
			view := window.Send(selContentView)
			if view == 0 {
				LogDragTrace("native-drag", "aborted: no contentView")
				fireDarwinDragEnded()
				return
			}

			var previewImg objc.ID
			if len(imgCopy) > 0 {
				nsData := objc.ID(objc.GetClass("NSData")).Send(selDataWithBytesLength, unsafe.Pointer(&imgCopy[0]), uintptr(len(imgCopy)))
				runtime.KeepAlive(imgCopy)
				if nsData != 0 {
					img := objc.ID(objc.GetClass("NSImage")).Send(selAlloc).Send(selInitWithData, nsData)
					if img != 0 {
						if objc.Send[bool](img, selIsValid) {
							reps := img.Send(selRepresentations)
							if reps != 0 {
								rep := reps.Send(selFirstObject)
								if rep != 0 {
									pw := objc.Send[int](rep, selPixelsWide)
									ph := objc.Send[int](rep, selPixelsHigh)
									if pw > 0 && ph > 0 {
										img.Send(selSetSize, cgSize{Width: float64(pw), Height: float64(ph)})
									}
								}
							}
							previewImg = img
						} else {
							img.Send(selRelease)
						}
					}
				}
			}
			if previewImg != 0 {
				defer previewImg.Send(selRelease)
			}

			winLoc := objc.Send[cgPoint](window, selMouseLocationOutsideOfEventStream)
			viewLoc := objc.Send[cgPoint](view, selConvertPointFromView, winLoc, objc.ID(0))
			flipped := objc.Send[bool](view, selIsFlipped)

			clsNSURL := objc.ID(objc.GetClass("NSURL"))
			clsNSDraggingItem := objc.ID(objc.GetClass("NSDraggingItem"))
			clsNSMutableArray := objc.ID(objc.GetClass("NSMutableArray"))
			workspace := objc.ID(objc.GetClass("NSWorkspace")).Send(selSharedWorkspace)

			dragItems := clsNSMutableArray.Send(selArrayWithCapacity, uint(len(files)))
			nsPaths := clsNSMutableArray.Send(selArrayWithCapacity, uint(len(files)))
			for i, f := range files {
				nsPath := nsString(f.path)
				nsPaths.Send(selAddObject, nsPath)
				fileURL := clsNSURL.Send(selFileURLWithPathIsDirectory, nsPath, f.isDir)
				if fileURL == 0 {
					continue
				}
				dragItem := clsNSDraggingItem.Send(selAlloc).Send(selInitWithPasteboardWriter, fileURL)
				if dragItem == 0 {
					continue
				}
				if i == 0 && previewImg != 0 {
					sz := objc.Send[cgSize](previewImg, selSize)
					x := viewLoc.X - hotspotX
					var y float64
					if flipped {
						y = viewLoc.Y - hotspotY
					} else {
						y = viewLoc.Y - (sz.Height - hotspotY)
					}
					dragItem.Send(selSetDraggingFrameContents, cgRect{
						Origin: cgPoint{X: x, Y: y},
						Size:   sz,
					}, previewImg)
				} else if previewImg != 0 {
					dragItem.Send(selSetDraggingFrameContents, cgRect{
						Origin: viewLoc,
						Size:   cgSize{Width: 1, Height: 1},
					}, objc.ID(0))
				} else {
					icon := workspace.Send(selIconForFile, nsPath)
					if icon != 0 {
						icon.Send(selSetSize, cgSize{Width: 48, Height: 48})
					}
					offset := float64(i) * 4.0
					dragItem.Send(selSetDraggingFrameContents, cgRect{
						Origin: cgPoint{X: viewLoc.X - 24 + offset, Y: viewLoc.Y - 24 + offset},
						Size:   cgSize{Width: 48, Height: 48},
					}, icon)
				}
				dragItems.Send(selAddObject, dragItem)
				dragItem.Send(selRelease)
			}

			if objc.Send[uint](dragItems, selCount) == 0 {
				LogDragTrace("native-drag", "aborted: no valid NSDraggingItems created")
				fireDarwinDragEnded()
				return
			}

			dragEvent := event
			needSynthetic := dragEvent == 0
			if !needSynthetic {
				evType := objc.Send[uint](dragEvent, selType)
				evWin := dragEvent.Send(selWindow)
				if (evType != nsEventTypeLeftMouseDown && evType != nsEventTypeLeftMouseDragged) || evWin != window {
					needSynthetic = true
				}
			}
			if needSynthetic {
				var ts float64
				var mods uint
				if event != 0 {
					ts = objc.Send[float64](event, selTimestamp)
					mods = objc.Send[uint](event, selModifierFlags)
				}
				winNum := objc.Send[int](window, selWindowNumber)
				dragEvent = clsNSEvent.Send(
					selMouseEventWithType,
					nsEventTypeLeftMouseDragged,
					winLoc,
					mods,
					ts,
					winNum,
					objc.ID(0),
					0,
					1,
					float32(1.0),
				)
			}

			session := view.Send(selBeginDraggingSessionWithItemsEventSource, dragItems, dragEvent, darwinDragSource)
			if session != 0 {
				session.Send(selSetAnimatesToStartingPositionsOnCancelOrFail, true)
				if previewImg != 0 {
					session.Send(selSetDraggingFormation, nsDraggingFormationNone)
				}
				if pb := session.Send(selDraggingPasteboard); pb != 0 {
					pb.Send(selSetPropertyListForType, nsPaths, nsString("NSFilenamesPboardType"))
				}
				LogDragTrace("native-drag", fmt.Sprintf("started NSDraggingSession items=%d", len(files)))
			} else {
				LogDragTrace("native-drag", "beginDraggingSessionWithItems returned nil")
				fireDarwinDragEnded()
			}
		})
	})

	return nil
}

// CopyFilesToClipboard writes the given file paths directly to the macOS general
// pasteboard as native file URLs (and NSImage when a single image is copied).
func CopyFilesToClipboard(paths []string) error {
	if len(paths) == 0 {
		return errors.New("no files to copy")
	}
	if err := initDarwinDrag(); err != nil {
		return err
	}
	files := validateDragPaths(paths)
	if len(files) == 0 {
		return errors.New("no valid files to copy")
	}

	var ok bool
	withAutoreleasePool(func() {
		clsNSURL := objc.ID(objc.GetClass("NSURL"))
		clsNSMutableArray := objc.ID(objc.GetClass("NSMutableArray"))

		writers := clsNSMutableArray.Send(selArrayWithCapacity, uint(len(files)+1))
		nsPaths := clsNSMutableArray.Send(selArrayWithCapacity, uint(len(files)))
		for _, f := range files {
			p := nsString(f.path)
			u := clsNSURL.Send(selFileURLWithPathIsDirectory, p, f.isDir)
			if u != 0 {
				writers.Send(selAddObject, u)
				nsPaths.Send(selAddObject, p)
			}
		}
		if objc.Send[uint](writers, selCount) == 0 {
			return
		}
		if len(files) == 1 && !files[0].isDir {
			img := objc.ID(objc.GetClass("NSImage")).Send(selAlloc).Send(selInitWithContentsOfFile, nsString(files[0].path))
			if img != 0 {
				if objc.Send[bool](img, selIsValid) {
					writers.Send(selAddObject, img)
				}
				img.Send(selRelease)
			}
		}

		pb := objc.ID(objc.GetClass("NSPasteboard")).Send(selGeneralPasteboard)
		pb.Send(selClearContents)
		ok = objc.Send[bool](pb, selWriteObjects, writers)
		pb.Send(selSetPropertyListForType, nsPaths, nsString("NSFilenamesPboardType"))
	})

	if !ok {
		return errors.New("failed to write files to clipboard")
	}
	return nil
}

// CopyItemsToClipboard writes the given library items to the macOS general
// pasteboard as native file URLs (and NSImage when a single image is copied).
func (m *LibraryManager) CopyItemsToClipboard(ids []string) error {
	if len(ids) == 0 {
		return errors.New("no items to copy")
	}
	paths := make([]string, 0, len(ids))
	for _, id := range ids {
		item, err := m.GetItem(id)
		if err != nil || item == nil || item.FilePath == "" {
			continue
		}
		paths = append(paths, item.FilePath)
	}
	if len(paths) == 0 {
		return errors.New("no valid files to copy")
	}
	if host := m.Host(); host != nil {
		return host.WriteFilesToClipboard(paths)
	}
	return CopyFilesToClipboard(paths)
}

// AugmentPasteboardForTesting validates file paths when running without cgo.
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
