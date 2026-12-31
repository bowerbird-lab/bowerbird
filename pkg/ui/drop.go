package ui

import (
	"encoding/json"
	"slices"
	"strings"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

const DragTypeItems = "bowerbird.items"

type ItemDragPayload struct {
	ItemIDs           []string `json:"itemIds"`
	SourceLibraryID   string   `json:"sourceLibraryId,omitempty"`
	SourceLibraryPath string   `json:"sourceLibraryPath,omitempty"`
	SourceLibraryName string   `json:"sourceLibraryName,omitempty"`
}

func EncodeItemDragPayload(ids []string) []byte {
	return EncodeItemDragPayloadWithLibrary(ids, "", "", "")
}

func EncodeItemDragPayloadWithLibrary(ids []string, sourceLibID, sourceLibPath, sourceLibName string) []byte {
	clean := normalizeItemDragIDs(ids)
	if len(clean) == 0 {
		return nil
	}
	b, err := json.Marshal(ItemDragPayload{
		ItemIDs:           clean,
		SourceLibraryID:   strings.TrimSpace(sourceLibID),
		SourceLibraryPath: strings.TrimSpace(sourceLibPath),
		SourceLibraryName: strings.TrimSpace(sourceLibName),
	})
	if err != nil {
		return nil
	}
	return b
}

func DecodeItemDragPayload(ev nsgocore.ValueDropEvent) ItemDragPayload {
	switch v := ev.Value.(type) {
	case ItemDragPayload:
		v.ItemIDs = normalizeItemDragIDs(v.ItemIDs)
		return v
	case *ItemDragPayload:
		if v != nil {
			cp := *v
			cp.ItemIDs = normalizeItemDragIDs(cp.ItemIDs)
			return cp
		}
	}
	if len(ev.Data) == 0 {
		return ItemDragPayload{}
	}
	var p ItemDragPayload
	if err := json.Unmarshal(ev.Data, &p); err != nil {
		return ItemDragPayload{}
	}
	p.ItemIDs = normalizeItemDragIDs(p.ItemIDs)
	return p
}

func DecodeItemDragEvent(ev nsgocore.ValueDropEvent) []string {
	return DecodeItemDragPayload(ev).ItemIDs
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
	var canPayload func(ItemDragPayload) bool
	if canItemDrop != nil {
		canPayload = func(p ItemDragPayload) bool { return canItemDrop(p.ItemIDs) }
	}
	var onPayload func(ItemDragPayload)
	if onItemDrop != nil {
		onPayload = func(p ItemDragPayload) { onItemDrop(p.ItemIDs) }
	}
	return BindUnifiedDropTargetWithPayload(cx, canFileDrop, onFileDrop, canPayload, onPayload)
}

func BindUnifiedDropTargetWithPayload(
	cx *nsgocore.Scope,
	canFileDrop func() bool,
	onFileDrop func([]string),
	canItemDrop func(ItemDragPayload) bool,
	onItemDrop func(ItemDragPayload),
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
		itemAllowed := func(p ItemDragPayload) bool {
			return len(p.ItemIDs) > 0 && (canItemDrop == nil || canItemDrop(p))
		}
		b.DropValueTypes = []string{DragTypeItems}
		b.DropValueActions = nsgocore.DragActionMove | nsgocore.DragActionCopy | nsgocore.DragActionLink
		b.OnValueDragEnter = func(ev nsgocore.ValueDropEvent) {
			p := DecodeItemDragPayload(ev)
			valueOver.Set(itemAllowed(p))
		}
		b.OnValueDragMove = func(ev nsgocore.ValueDropEvent) {
			p := DecodeItemDragPayload(ev)
			valueOver.Set(itemAllowed(p))
		}
		b.OnValueDragLeave = func(nsgocore.ValueDropEvent) {
			valueOver.Set(false)
		}
		b.OnValueDrop = func(ev nsgocore.ValueDropEvent) {
			valueOver.Set(false)
			p := DecodeItemDragPayload(ev)
			if !itemAllowed(p) {
				return
			}
			onItemDrop(p)
		}
	}
	return b
}
