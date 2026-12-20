//go:build !android && !ios

package mobile

import (
	"bowerbird/pkg/connect"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

func NewScanner(*nsgocore.Scope) connect.Scanner {
	return nil
}

func CanScanQR(*nsgocore.Scope) bool {
	return false
}

func ConfigureHostEnv(_ *nsgocore.Scope, env connect.Env) connect.Env {
	return env
}
