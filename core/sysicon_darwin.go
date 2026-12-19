//go:build darwin && !ios

package core

import (
	"runtime"
	"strings"
	"sync"

	"github.com/ebitengine/purego/objc"
)

var (
	iconCache   = make(map[string][]byte)
	iconCacheMu sync.RWMutex
)

// GetSystemFileIconPNG returns PNG data of the native OS file icon for the given extension or file path.
func GetSystemFileIconPNG(ext string, filePath string) []byte {
	cacheKey := strings.ToLower(ext)
	if filePath == "" && cacheKey != "" {
		iconCacheMu.RLock()
		cached, ok := iconCache[cacheKey]
		iconCacheMu.RUnlock()
		if ok {
			return cached
		}
	}

	if err := initDarwinObjc(); err != nil {
		return nil
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := darwinPoolPush()
	defer darwinPoolPop(pool)

	ws := objc.ID(clsNSWorkspace).Send(selSharedWorkspace)
	if ws == 0 {
		return nil
	}

	var icon objc.ID
	if filePath != "" {
		nsPath := nsString(filePath)
		fm := objc.ID(clsNSFileManager).Send(selDefaultManager)
		if fm != 0 && objc.Send[bool](fm, selFileExistsAtPath, nsPath) {
			icon = ws.Send(selIconForFile, nsPath)
		}
	}
	if icon == 0 && ext != "" {
		nsExt := nsString(ext)
		if clsUTType != 0 && darwinUTLib != 0 && objc.Send[bool](ws, selRespondsToSelector, selIconForContentType) {
			ut := objc.ID(clsUTType).Send(selTypeWithFilenameExt, nsExt)
			if ut != 0 {
				icon = ws.Send(selIconForContentType, ut)
			}
		}
		if icon == 0 {
			icon = ws.Send(selIconForFileType, nsExt)
		}
	}
	if icon == 0 {
		return nil
	}

	rect := cgRect{Size: cgSize{Width: 128, Height: 128}}
	pngBytes := nsImageToPNG(icon, &rect)
	if len(pngBytes) == 0 {
		return nil
	}

	if filePath == "" && cacheKey != "" {
		iconCacheMu.Lock()
		iconCache[cacheKey] = pngBytes
		iconCacheMu.Unlock()
	}

	return pngBytes
}
