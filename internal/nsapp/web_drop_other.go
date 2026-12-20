//go:build !darwin || ios

package nsapp

import nsgocore "github.com/nsgo-dev/nsgo/core"

func bindWebDropSupport(*nsgocore.Scope, *Workspace) {}
