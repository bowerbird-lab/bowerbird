package core

import (
	"errors"
	"fmt"
	"runtime"

	"github.com/owocc/bowerbird/drag"
)

func init() {
	drag.InstallHook()
	drag.SetTracer(LogDragTrace)
}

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
	LogDragTrace("start-drag", fmt.Sprintf("platform=%s items=%d paths=%v", runtime.GOOS, len(paths), paths))
	return drag.StartFiles(paths, drag.Options{})
}

func (m *LibraryManager) StartDrag(id string) error {
	return m.StartDragItems([]string{id})
}

func StartNativeFilesDrag(paths []string, previewPNG []byte, hotspotX, hotspotY float64, onEnd func()) error {
	return drag.StartFiles(paths, drag.Options{
		PreviewPNG: previewPNG,
		HotspotX:   hotspotX,
		HotspotY:   hotspotY,
		OnEnd:      onEnd,
	})
}

func StartNativeFilesDragWithValue(paths []string, previewPNG []byte, hotspotX, hotspotY float64, valueMIME string, valueData []byte, onEnd func()) error {
	return drag.StartFiles(paths, drag.Options{
		PreviewPNG: previewPNG,
		HotspotX:   hotspotX,
		HotspotY:   hotspotY,
		ValueMIME:  valueMIME,
		ValueData:  valueData,
		OnEnd:      onEnd,
	})
}

func CanStartNativeFilesDrag() bool {
	return drag.CanStartNativeFilesDrag()
}

func PrepareOutboundDragFiles(paths []string) {
	drag.SetPendingOutboundFiles(paths)
}

func ClearOutboundDragFiles() {
	drag.ClearPendingOutboundFiles()
}

func CopyFilesToClipboard(paths []string) error {
	return drag.CopyFiles(paths)
}

func (m *LibraryManager) CopyItemsToClipboard(ids []string) error {
	if len(ids) == 0 {
		return errors.New("no items to copy")
	}
	paths := make([]string, 0, len(ids))
	for _, id := range ids {
		if item, err := m.GetItem(id); err == nil && item != nil && item.FilePath != "" {
			paths = append(paths, item.FilePath)
		}
	}
	if len(paths) == 0 {
		return errors.New("no valid files to copy")
	}
	if host := m.Host(); host != nil {
		if err := host.WriteFilesToClipboard(paths); err == nil {
			return nil
		}
	}
	return drag.CopyFiles(paths)
}

func AugmentPasteboardForTesting(paths []string) ([]string, error) {
	return drag.AugmentPasteboardForTesting(paths)
}
