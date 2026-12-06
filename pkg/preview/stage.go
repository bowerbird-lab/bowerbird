package preview

import (
	"fmt"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

// SyncItem updates the controller for item only when item identity changes,
// resetting zoom/pan for new items while preserving viewport state across
// unrelated UI re-renders (e.g. theme or language updates).
func (c *Controller) SyncItem(item Item) {
	if c == nil {
		return
	}
	key := fmt.Sprintf("%s\x00%s\x00%s", item.ID, item.Kind, item.FilePath)
	c.mu.Lock()
	if key == c.lastItemKey {
		c.mu.Unlock()
		return
	}
	c.lastItemKey = key
	c.mu.Unlock()
	c.ConfigureForItem(item.SupportsZoom(), float64(item.Width), float64(item.Height))
}

// Render mounts the complete center preview stage by composing the renderless
// interaction layer (Renderless) with the rendering layer (RenderContent) and
// any optional sibling OverlayLayers.
func Render(cx *nsgocore.Scope, rawSpec Spec) nsgocore.Node {
	spec := rawSpec.withDefaults()
	ctrl := spec.Controller
	if ctrl == nil {
		ctrl = NewController(cx, spec.Options)
	}

	if cx != nil {
		cx.Untrack(func() {
			ctrl.SyncItem(spec.Item)
		})
	} else {
		ctrl.SyncItem(spec.Item)
	}

	testID := spec.TestID
	if testID == "" {
		testID = "preview-stage"
	}

	return Renderless{
		TestID:     testID,
		Controller: ctrl,
		Builder: func(cx *nsgocore.Scope, vp func() ViewportState) nsgocore.Node {
			content := RenderContent(cx, spec, ctrl)
			if spec.OverlayLayers == nil {
				return content
			}
			overlays := spec.OverlayLayers(cx, vp)
			if len(overlays) == 0 {
				return content
			}
			nodes := make([]nsgocore.Node, 0, 1+len(overlays))
			nodes = append(nodes, content)
			nodes = append(nodes, overlays...)
			return nsgocore.Group(nodes)
		},
	}
}
