package ui

import nsgocore "github.com/nsgo-dev/nsgo/core"

type MotionMode string

const (
	MotionDefault MotionMode = "default"
	MotionEnabled MotionMode = "enabled"
	MotionReduced MotionMode = "reduced"
)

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

func IsReducedMotion(cx *nsgocore.Scope, reduced func() bool) bool {
	return ResolveReducedMotion(cx, nil, reduced)
}
