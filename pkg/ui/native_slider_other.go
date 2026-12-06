//go:build !darwin || ios

package ui

import nsgocore "github.com/nsgo-dev/nsgo/core"

// NativeComponents returns nil on platforms without custom registered native components.
func NativeComponents() nsgocore.NativeComponents {
	return nil
}
