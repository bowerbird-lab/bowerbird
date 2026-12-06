package ui

import nsgocore "github.com/nsgo-dev/nsgo/core"

// DropBinding holds reactive hover state and file-drop callbacks produced by
// BindDropTarget so any drop-zone view can wire consistent feedback and routing.
type DropBinding struct {
	Highlighted     func() bool
	OnFileDragEnter func()
	OnFileDragLeave func()
	OnFileDrop      func([]string)
}

// BindDropTarget creates a scope-bound DropBinding that tracks pointer drag-over
// state and forwards accepted drops to onDrop.
func BindDropTarget(cx *nsgocore.Scope, canDrop func() bool, onDrop func([]string)) DropBinding {
	over := nsgocore.NewSignal(cx, false)
	allowed := func() bool {
		return canDrop == nil || canDrop()
	}
	return DropBinding{
		Highlighted: func() bool {
			return over.Get() && allowed()
		},
		OnFileDragEnter: func() {
			if allowed() {
				over.Set(true)
			}
		},
		OnFileDragLeave: func() {
			over.Set(false)
		},
		OnFileDrop: func(uris []string) {
			over.Set(false)
			if !allowed() || onDrop == nil {
				return
			}
			onDrop(uris)
		},
	}
}
