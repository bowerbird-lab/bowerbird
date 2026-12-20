//go:build !darwin || ios

package ui

import nsgocore "github.com/nsgo-dev/nsgo/core"

func NativeComponents() nsgocore.NativeComponents {
	return nil
}
