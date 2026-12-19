//go:build darwin && !ios

package core

import (
	"structs"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	nsUTF8StringEncoding     uint = 4
	nsBitmapImageFileTypePNG uint = 4
)

type cgPoint struct {
	_    structs.HostLayout
	X, Y float64
}

type cgSize struct {
	_             structs.HostLayout
	Width, Height float64
}

type cgRect struct {
	_      structs.HostLayout
	Origin cgPoint
	Size   cgSize
}

type cgAffineTransform struct {
	_                  structs.HostLayout
	A, B, C, D, Tx, Ty float64
}

type cmTime struct {
	_         structs.HostLayout
	Value     int64
	Timescale int32
	Flags     uint32
	Epoch     int64
}

func cgSizeApplyAffineTransform(size cgSize, t cgAffineTransform) cgSize {
	return cgSize{
		Width:  t.A*size.Width + t.C*size.Height,
		Height: t.B*size.Width + t.D*size.Height,
	}
}

var (
	darwinObjcOnce sync.Once
	darwinObjcErr  error

	darwinPoolPush func() uintptr
	darwinPoolPop  func(uintptr)
	darwinDlsym    func(lib uintptr, symbol string) unsafe.Pointer

	cgImageGetWidth  func(uintptr) uintptr
	cgImageGetHeight func(uintptr) uintptr
	cgImageRelease   func(uintptr)

	darwinAVLib uintptr
	darwinUTLib uintptr
	darwinCMLib uintptr

	clsNSString         objc.Class
	clsNSDictionary     objc.Class
	clsNSData           objc.Class
	clsNSFileManager    objc.Class
	clsNSWorkspace      objc.Class
	clsNSImage          objc.Class
	clsNSBitmapImageRep objc.Class
	clsNSURL            objc.Class
	clsUTType           objc.Class
	clsAVURLAsset       objc.Class
	clsAVMetadataItem   objc.Class
	clsAVAssetImageGen  objc.Class

	selAlloc                 objc.SEL
	selRelease               objc.SEL
	selAutorelease           objc.SEL
	selInitWithBytesLenEnc   objc.SEL
	selDictionary            objc.SEL
	selObjectForKey          objc.SEL
	selIsKindOfClass         objc.SEL
	selBytes                 objc.SEL
	selLength                objc.SEL
	selCount                 objc.SEL
	selObjectAtIndex         objc.SEL
	selDefaultManager        objc.SEL
	selFileExistsAtPath      objc.SEL
	selSharedWorkspace       objc.SEL
	selIconForFile           objc.SEL
	selIconForContentType    objc.SEL
	selIconForFileType       objc.SEL
	selTypeWithFilenameExt   objc.SEL
	selRespondsToSelector    objc.SEL
	selSize                  objc.SEL
	selInitWithData          objc.SEL
	selCGImageForProposed    objc.SEL
	selInitWithCGImage       objc.SEL
	selRepUsingTypeProps     objc.SEL
	selFileURLWithPath       objc.SEL
	selURLAssetWithURLOpts   objc.SEL
	selTracksWithMediaType   objc.SEL
	selNaturalSize           objc.SEL
	selPreferredTransform    objc.SEL
	selCommonMetadata        objc.SEL
	selMetadataItemsKeySpace objc.SEL
	selDataValue             objc.SEL
	selValue                 objc.SEL
	selInitWithAsset         objc.SEL
	selSetAppliesTransform   objc.SEL
	selSetToleranceBefore    objc.SEL
	selSetToleranceAfter     objc.SEL
	selCopyCGImageAtTime     objc.SEL
)

func initDarwinObjc() error {
	darwinObjcOnce.Do(func() {
		libObjc, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			darwinObjcErr = err
			return
		}
		purego.RegisterLibFunc(&darwinPoolPush, libObjc, "objc_autoreleasePoolPush")
		purego.RegisterLibFunc(&darwinPoolPop, libObjc, "objc_autoreleasePoolPop")
		if libSystem, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil {
			purego.RegisterLibFunc(&darwinDlsym, libSystem, "dlsym")
		}

		if _, err := purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
			darwinObjcErr = err
			return
		}
		if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
			darwinObjcErr = err
			return
		}
		cgLib, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			darwinObjcErr = err
			return
		}
		purego.RegisterLibFunc(&cgImageGetWidth, cgLib, "CGImageGetWidth")
		purego.RegisterLibFunc(&cgImageGetHeight, cgLib, "CGImageGetHeight")
		purego.RegisterLibFunc(&cgImageRelease, cgLib, "CGImageRelease")

		// Optional frameworks (checked when used).
		darwinUTLib, _ = purego.Dlopen("/System/Library/Frameworks/UniformTypeIdentifiers.framework/UniformTypeIdentifiers", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		darwinAVLib, _ = purego.Dlopen("/System/Library/Frameworks/AVFoundation.framework/AVFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		darwinCMLib, _ = purego.Dlopen("/System/Library/Frameworks/CoreMedia.framework/CoreMedia", purego.RTLD_NOW|purego.RTLD_GLOBAL)

		clsNSString = objc.GetClass("NSString")
		clsNSDictionary = objc.GetClass("NSDictionary")
		clsNSData = objc.GetClass("NSData")
		clsNSFileManager = objc.GetClass("NSFileManager")
		clsNSWorkspace = objc.GetClass("NSWorkspace")
		clsNSImage = objc.GetClass("NSImage")
		clsNSBitmapImageRep = objc.GetClass("NSBitmapImageRep")
		clsNSURL = objc.GetClass("NSURL")
		clsUTType = objc.GetClass("UTType")
		clsAVURLAsset = objc.GetClass("AVURLAsset")
		clsAVMetadataItem = objc.GetClass("AVMetadataItem")
		clsAVAssetImageGen = objc.GetClass("AVAssetImageGenerator")

		selAlloc = objc.RegisterName("alloc")
		selRelease = objc.RegisterName("release")
		selAutorelease = objc.RegisterName("autorelease")
		selInitWithBytesLenEnc = objc.RegisterName("initWithBytes:length:encoding:")
		selDictionary = objc.RegisterName("dictionary")
		selObjectForKey = objc.RegisterName("objectForKey:")
		selIsKindOfClass = objc.RegisterName("isKindOfClass:")
		selBytes = objc.RegisterName("bytes")
		selLength = objc.RegisterName("length")
		selCount = objc.RegisterName("count")
		selObjectAtIndex = objc.RegisterName("objectAtIndex:")
		selDefaultManager = objc.RegisterName("defaultManager")
		selFileExistsAtPath = objc.RegisterName("fileExistsAtPath:")
		selSharedWorkspace = objc.RegisterName("sharedWorkspace")
		selIconForFile = objc.RegisterName("iconForFile:")
		selIconForContentType = objc.RegisterName("iconForContentType:")
		selIconForFileType = objc.RegisterName("iconForFileType:")
		selTypeWithFilenameExt = objc.RegisterName("typeWithFilenameExtension:")
		selRespondsToSelector = objc.RegisterName("respondsToSelector:")
		selSize = objc.RegisterName("size")
		selInitWithData = objc.RegisterName("initWithData:")
		selCGImageForProposed = objc.RegisterName("CGImageForProposedRect:context:hints:")
		selInitWithCGImage = objc.RegisterName("initWithCGImage:")
		selRepUsingTypeProps = objc.RegisterName("representationUsingType:properties:")
		selFileURLWithPath = objc.RegisterName("fileURLWithPath:")
		selURLAssetWithURLOpts = objc.RegisterName("URLAssetWithURL:options:")
		selTracksWithMediaType = objc.RegisterName("tracksWithMediaType:")
		selNaturalSize = objc.RegisterName("naturalSize")
		selPreferredTransform = objc.RegisterName("preferredTransform")
		selCommonMetadata = objc.RegisterName("commonMetadata")
		selMetadataItemsKeySpace = objc.RegisterName("metadataItemsFromArray:withKey:keySpace:")
		selDataValue = objc.RegisterName("dataValue")
		selValue = objc.RegisterName("value")
		selInitWithAsset = objc.RegisterName("initWithAsset:")
		selSetAppliesTransform = objc.RegisterName("setAppliesPreferredTrackTransform:")
		selSetToleranceBefore = objc.RegisterName("setRequestedTimeToleranceBefore:")
		selSetToleranceAfter = objc.RegisterName("setRequestedTimeToleranceAfter:")
		selCopyCGImageAtTime = objc.RegisterName("copyCGImageAtTime:actualTime:error:")
	})
	return darwinObjcErr
}

func nsString(s string) objc.ID {
	raw := objc.ID(clsNSString).Send(selAlloc)
	var dataPtr uintptr
	if len(s) > 0 {
		dataPtr = uintptr(unsafe.Pointer(unsafe.StringData(s)))
	}
	str := raw.Send(selInitWithBytesLenEnc, dataPtr, uintptr(len(s)), nsUTF8StringEncoding)
	return str.Send(selAutorelease)
}

func nsDataToBytes(data objc.ID) []byte {
	if data == 0 {
		return nil
	}
	n := int(objc.Send[uintptr](data, selLength))
	if n <= 0 {
		return nil
	}
	ptr := objc.Send[unsafe.Pointer](data, selBytes)
	if ptr == nil {
		return nil
	}
	src := unsafe.Slice((*byte)(ptr), n)
	out := make([]byte, n)
	copy(out, src)
	return out
}

func cgImageToPNG(cgImg uintptr) []byte {
	if cgImg == 0 || clsNSBitmapImageRep == 0 {
		return nil
	}
	rep := objc.ID(clsNSBitmapImageRep).Send(selAlloc).Send(selInitWithCGImage, cgImg)
	if rep == 0 {
		return nil
	}
	defer rep.Send(selRelease)
	props := objc.ID(clsNSDictionary).Send(selDictionary)
	pngData := rep.Send(selRepUsingTypeProps, nsBitmapImageFileTypePNG, props)
	return nsDataToBytes(pngData)
}

func nsImageToPNG(icon objc.ID, proposed *cgRect) []byte {
	if icon == 0 {
		return nil
	}
	cgRef := objc.Send[uintptr](icon, selCGImageForProposed, proposed, uintptr(0), uintptr(0))
	if cgRef == 0 {
		return nil
	}
	return cgImageToPNG(cgRef)
}

func darwinDlsymPtr(lib uintptr, symbol string) unsafe.Pointer {
	if lib == 0 || darwinDlsym == nil {
		return nil
	}
	return darwinDlsym(lib, symbol)
}

func darwinDlsymID(lib uintptr, symbol string) objc.ID {
	sym := darwinDlsymPtr(lib, symbol)
	if sym == nil {
		return 0
	}
	return *(*objc.ID)(sym)
}
