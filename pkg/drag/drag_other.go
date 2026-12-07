//go:build (!darwin && !windows && !linux) || ios || android

package drag

import (
	"errors"
	"fmt"
	"os"
)

// StartFiles is a no-op on platforms without native drag-out support.
func StartFiles(_ []string, opts Options) error {
	callOnEnd(opts.OnEnd)
	return errors.New("native drag-out is not implemented on this platform")
}

// CopyFiles is unsupported on this platform.
func CopyFiles(_ []string) error {
	return errors.New("file clipboard is not implemented on this platform")
}

// InstallHook is a no-op on this platform.
func InstallHook() {}

// AugmentPasteboardForTesting validates file paths on unsupported platforms.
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
