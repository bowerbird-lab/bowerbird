package mobile

import (
	"testing"

	"bowerbird/pkg/connect"
)

func TestConfigureHostEnvNonMobilePreservesEnv(t *testing.T) {
	in := connect.Env{HasHost: false}
	out := ConfigureHostEnv(nil, in)
	if out.Scanner != nil {
		t.Fatalf("expected nil scanner on non-mobile without host, got %T", out.Scanner)
	}
	if CanScanQR(nil) {
		t.Fatal("expected CanScanQR(nil) to be false")
	}
}
