//go:build !android && !ios

package mobile

import (
	"bowerbird/pkg/connect"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

// NewScanner returns nil on non-mobile platforms where QR scanning is not enabled.
func NewScanner(*nsgocore.Scope) connect.Scanner {
	return nil
}

// CanScanQR reports false on non-mobile platforms.
func CanScanQR(*nsgocore.Scope) bool {
	return false
}

// ConfigureHostEnv is a no-op on non-mobile platforms.
func ConfigureHostEnv(_ *nsgocore.Scope, env connect.Env) connect.Env {
	return env
}
