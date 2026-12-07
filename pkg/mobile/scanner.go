//go:build android || ios

package mobile

import (
	"bowerbird/pkg/connect"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

type nsgoScanner struct {
	cx *nsgocore.Scope
}

// NewScanner returns a QR scanner backed by NSGo's native ScanCode API on mobile.
func NewScanner(cx *nsgocore.Scope) connect.Scanner {
	if cx == nil {
		return nil
	}
	return &nsgoScanner{cx: cx}
}

// CanScanQR reports whether the current mobile runtime has a camera capable of scanning QR codes.
func CanScanQR(cx *nsgocore.Scope) bool {
	return cx != nil && cx.Env().CanScanCode()
}

// ConfigureHostEnv attaches mobile-only capabilities (such as native QR scanning)
// to the peer host environment when running on Android or iOS.
func ConfigureHostEnv(cx *nsgocore.Scope, env connect.Env) connect.Env {
	if scanner := NewScanner(cx); scanner != nil {
		env.Scanner = scanner
	}
	return env
}

func (s *nsgoScanner) Scan(done func(payload string, cancelled bool, err error)) {
	if s == nil || s.cx == nil {
		if done != nil {
			done("", false, nsgocore.ErrNoScanner)
		}
		return
	}
	s.cx.ScanCode(nsgocore.ScanOptions{Kinds: []nsgocore.CodeKind{nsgocore.CodeQR}}, func(code *nsgocore.ScannedCode, err error) {
		if done == nil {
			return
		}
		if err != nil {
			done("", false, err)
			return
		}
		if code == nil || code.Text == "" {
			done("", true, nil)
			return
		}
		done(code.Text, false, nil)
	})
}
