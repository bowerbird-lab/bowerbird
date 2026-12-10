package ui

import nsgocore "github.com/nsgo-dev/nsgo/core"

// MotionMode controls how interface and popup transition animations behave.
type MotionMode string

const (
	// MotionDefault follows the system accessibility setting (cx.Env().ReduceMotion()).
	MotionDefault MotionMode = "default"
	// MotionEnabled forces transition animations on regardless of system settings.
	MotionEnabled MotionMode = "enabled"
	// MotionReduced forces reduced motion regardless of system settings.
	MotionReduced MotionMode = "reduced"
)

// ResolveReducedMotion reports whether reduced motion is active given an
// explicit MotionMode preference, an optional legacy reduced-motion callback,
// and the system environment cx.Env().ReduceMotion().
func ResolveReducedMotion(cx *nsgocore.Scope, mode func() MotionMode, reduced func() bool) bool {
	if mode != nil {
		switch mode() {
		case MotionEnabled:
			return false
		case MotionReduced:
			return true
		default:
			return cx != nil && cx.Env().ReduceMotion()
		}
	}
	if reduced != nil && reduced() {
		return true
	}
	return cx != nil && cx.Env().ReduceMotion()
}

// IsReducedMotion reports whether reduced motion is active via app settings or OS accessibility.
func IsReducedMotion(cx *nsgocore.Scope, reduced func() bool) bool {
	return ResolveReducedMotion(cx, nil, reduced)
}
