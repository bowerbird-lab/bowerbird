package ui

import (
	"encoding/json"
	"slices"
	"strings"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

const DragTypeItems = "bowerbird.items"

type ItemDragPayload struct {
	ItemIDs []string `json:"itemIds"`
}

func EncodeItemDragPayload(ids []string) []byte {
	clean := normalizeItemDragIDs(ids)
	if len(clean) == 0 {
		return nil
	}
	b, err := json.Marshal(ItemDragPayload{ItemIDs: clean})
	if err != nil {
		return nil
	}
	return b
}

func DecodeItemDragEvent(ev nsgocore.ValueDropEvent) []string {
	switch v := ev.Value.(type) {
	case ItemDragPayload:
		return normalizeItemDragIDs(v.ItemIDs)
	case *ItemDragPayload:
		if v != nil {
			return normalizeItemDragIDs(v.ItemIDs)
		}
	}
	if len(ev.Data) == 0 {
		return nil
	}
	var p ItemDragPayload
	if err := json.Unmarshal(ev.Data, &p); err != nil {
		return nil
	}
	return normalizeItemDragIDs(p.ItemIDs)
}

func normalizeItemDragIDs(ids []string) []string {
	if len(ids) == 0 {
		return nil
	}
	out := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	if len(out) == 0 {
		return nil
	}
	return slices.Clip(out)
}

type DropBinding struct {
	Highlighted      func() bool
	OnFileDragEnter  func()
	OnFileDragLeave  func()
	OnFileDrop       func([]string)
	DropValueTypes   []string
	DropValueActions nsgocore.DragActions
	OnValueDragEnter func(nsgocore.ValueDropEvent)
	OnValueDragMove  func(nsgocore.ValueDropEvent)
	OnValueDragLeave func(nsgocore.ValueDropEvent)
	OnValueDrop      func(nsgocore.ValueDropEvent)
}

func (d DropBinding) DesktopProps() nsgocore.DesktopViewProps {
	if d.OnValueDrop == nil {
		return nsgocore.DesktopViewProps{}
	}
	return nsgocore.DesktopViewProps{
		DropValueTypes:   d.DropValueTypes,
		DropValueActions: d.DropValueActions,
		OnValueDragEnter: d.OnValueDragEnter,
		OnValueDragMove:  d.OnValueDragMove,
		OnValueDragLeave: d.OnValueDragLeave,
		OnValueDrop:      d.OnValueDrop,
	}
}

func BindDropTarget(cx *nsgocore.Scope, canDrop func() bool, onDrop func([]string)) DropBinding {
	return BindUnifiedDropTarget(cx, canDrop, onDrop, nil, nil)
}

func BindUnifiedDropTarget(
	cx *nsgocore.Scope,
	canFileDrop func() bool,
	onFileDrop func([]string),
	canItemDrop func([]string) bool,
	onItemDrop func([]string),
) DropBinding {
	fileOver := nsgocore.NewSignal(cx, false)
	valueOver := nsgocore.NewSignal(cx, false)
	fileAllowed := func() bool {
		return canFileDrop == nil || canFileDrop()
	}
	b := DropBinding{
		Highlighted: func() bool {
			return (fileOver.Get() && fileAllowed()) || valueOver.Get()
		},
		OnFileDragLeave: func() {
			fileOver.Set(false)
		},
	}
	if onFileDrop != nil {
		b.OnFileDragEnter = func() {
			if fileAllowed() {
				fileOver.Set(true)
			}
		}
		b.OnFileDrop = func(uris []string) {
			fileOver.Set(false)
			if !fileAllowed() {
				return
			}
			onFileDrop(uris)
		}
	}
	if onItemDrop != nil {
		itemAllowed := func(ids []string) bool {
			return len(ids) > 0 && (canItemDrop == nil || canItemDrop(ids))
		}
		b.DropValueTypes = []string{DragTypeItems}
		b.DropValueActions = nsgocore.DragActionMove | nsgocore.DragActionCopy | nsgocore.DragActionLink
		b.OnValueDragEnter = func(ev nsgocore.ValueDropEvent) {
			ids := DecodeItemDragEvent(ev)
			valueOver.Set(itemAllowed(ids))
		}
		b.OnValueDragMove = func(ev nsgocore.ValueDropEvent) {
			ids := DecodeItemDragEvent(ev)
			valueOver.Set(itemAllowed(ids))
		}
		b.OnValueDragLeave = func(nsgocore.ValueDropEvent) {
			valueOver.Set(false)
		}
		b.OnValueDrop = func(ev nsgocore.ValueDropEvent) {
			valueOver.Set(false)
			ids := DecodeItemDragEvent(ev)
			if !itemAllowed(ids) {
				return
			}
			onItemDrop(ids)
		}
	}
	return b
}
