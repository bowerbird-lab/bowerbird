//go:build darwin && !ios

package core

import (
	"bytes"
	"image"
	_ "image/png"
	"math"
	"runtime"

	"github.com/ebitengine/purego/objc"
)

// ExtractNativeVideoFrame attempts to extract the embedded cover artwork or first frame
// of a video file using native OS media APIs (AVFoundation on macOS via purego).
func ExtractNativeVideoFrame(filePath string) (image.Image, int, int) {
	if filePath == "" {
		return nil, 0, 0
	}
	if err := initDarwinObjc(); err != nil {
		return nil, 0, 0
	}
	if clsAVURLAsset == 0 || clsAVMetadataItem == 0 || clsAVAssetImageGen == 0 || darwinAVLib == 0 || darwinCMLib == 0 {
		return nil, 0, 0
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := darwinPoolPush()
	defer darwinPoolPop(pool)

	nsPath := nsString(filePath)
	fm := objc.ID(clsNSFileManager).Send(selDefaultManager)
	if fm == 0 || !objc.Send[bool](fm, selFileExistsAtPath, nsPath) {
		return nil, 0, 0
	}

	url := objc.ID(clsNSURL).Send(selFileURLWithPath, nsPath)
	if url == 0 {
		return nil, 0, 0
	}
	asset := objc.ID(clsAVURLAsset).Send(selURLAssetWithURLOpts, url, uintptr(0))
	if asset == 0 {
		return nil, 0, 0
	}

	var width, height int

	// 1. Determine natural video track dimensions (accounting for preferredTransform).
	if mediaTypeVideo := darwinDlsymID(darwinAVLib, "AVMediaTypeVideo"); mediaTypeVideo != 0 {
		tracks := asset.Send(selTracksWithMediaType, mediaTypeVideo)
		if tracks != 0 && objc.Send[uintptr](tracks, selCount) > 0 {
			track := tracks.Send(selObjectAtIndex, uintptr(0))
			if track != 0 {
				nat := objc.Send[cgSize](track, selNaturalSize)
				xf := objc.Send[cgAffineTransform](track, selPreferredTransform)
				applied := cgSizeApplyAffineTransform(nat, xf)
				w := int(math.Abs(applied.Width))
				h := int(math.Abs(applied.Height))
				if w > 0 && h > 0 {
					width = w
					height = h
				}
			}
		}
	}

	// 2. Priority 1: Check for embedded artwork / cover metadata in the video container.
	artworkKey := darwinDlsymID(darwinAVLib, "AVMetadataCommonKeyArtwork")
	keySpaceCommon := darwinDlsymID(darwinAVLib, "AVMetadataKeySpaceCommon")
	if artworkKey != 0 && keySpaceCommon != 0 {
		commonMeta := asset.Send(selCommonMetadata)
		artworks := objc.ID(clsAVMetadataItem).Send(selMetadataItemsKeySpace, commonMeta, artworkKey, keySpaceCommon)
		if artworks != 0 {
			count := objc.Send[uintptr](artworks, selCount)
			dataKey := nsString("data")
			for i := uintptr(0); i < count; i++ {
				item := artworks.Send(selObjectAtIndex, i)
				if item == 0 {
					continue
				}
				artData := item.Send(selDataValue)
				if artData == 0 {
					val := item.Send(selValue)
					if val != 0 && objc.Send[bool](val, selIsKindOfClass, uintptr(clsNSData)) {
						artData = val
					} else if val != 0 && objc.Send[bool](val, selIsKindOfClass, uintptr(clsNSDictionary)) {
						cand := val.Send(selObjectForKey, dataKey)
						if cand != 0 && objc.Send[bool](cand, selIsKindOfClass, uintptr(clsNSData)) {
							artData = cand
						}
					}
				}
				if artData == 0 || objc.Send[uintptr](artData, selLength) == 0 {
					continue
				}
				nsImg := objc.ID(clsNSImage).Send(selAlloc).Send(selInitWithData, artData)
				if nsImg == 0 {
					continue
				}
				sz := objc.Send[cgSize](nsImg, selSize)
				rect := cgRect{Size: sz}
				cgArt := objc.Send[uintptr](nsImg, selCGImageForProposed, &rect, uintptr(0), uintptr(0))
				var pngBytes []byte
				if cgArt != 0 {
					if width <= 0 || height <= 0 {
						width = int(cgImageGetWidth(cgArt))
						height = int(cgImageGetHeight(cgArt))
					}
					pngBytes = cgImageToPNG(cgArt)
				}
				nsImg.Send(selRelease)
				if len(pngBytes) > 0 {
					if img, _, err := image.Decode(bytes.NewReader(pngBytes)); err == nil {
						if width <= 0 || height <= 0 {
							b := img.Bounds()
							width, height = b.Dx(), b.Dy()
						}
						return img, width, height
					}
				}
			}
		}
	}

	// 3. Priority 2: Extract first video frame via AVAssetImageGenerator.
	gen := objc.ID(clsAVAssetImageGen).Send(selAlloc).Send(selInitWithAsset, asset)
	if gen == 0 {
		return nil, width, height
	}
	defer gen.Send(selRelease)

	gen.Send(selSetAppliesTransform, true)
	if infSym := darwinDlsymPtr(darwinCMLib, "kCMTimePositiveInfinity"); infSym != nil {
		inf := *(*cmTime)(infSym)
		gen.Send(selSetToleranceBefore, inf)
		gen.Send(selSetToleranceAfter, inf)
	}

	var actualTime cmTime
	var nsErr objc.ID
	reqTime := cmTime{Value: 0, Timescale: 600, Flags: 1} // kCMTimeFlags_Valid = 1
	cgImg := objc.Send[uintptr](gen, selCopyCGImageAtTime, reqTime, &actualTime, &nsErr)
	if cgImg == 0 {
		return nil, width, height
	}
	defer cgImageRelease(cgImg)

	frameW := int(cgImageGetWidth(cgImg))
	frameH := int(cgImageGetHeight(cgImg))
	if width <= 0 || height <= 0 {
		width = frameW
		height = frameH
	}

	pngBytes := cgImageToPNG(cgImg)
	if len(pngBytes) == 0 {
		return nil, width, height
	}
	img, _, err := image.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return nil, width, height
	}
	if width <= 0 || height <= 0 {
		b := img.Bounds()
		width, height = b.Dx(), b.Dy()
	}
	return img, width, height
}
