package ui

import nsgocore "github.com/nsgo-dev/nsgo/core"

type DropBinding struct {
	Highlighted     func() bool
	OnFileDragEnter func()
	OnFileDragLeave func()
	OnFileDrop      func([]string)
}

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
