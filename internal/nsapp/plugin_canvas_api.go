package nsapp

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/eventloop"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderPluginCanvasSurface(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	if ws == nil {
		return nsgocore.View{Style: ui.FillRest}
	}
	return renderCanvasView(cx, host, ws)
}

func renderPluginCanvasSidebar(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	if ws == nil {
		return nsgocore.View{Style: ui.FillRest}
	}
	return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
		return renderCanvasSidebar(cx, host, ws, tr)
	})
}

func renderPluginCanvasHeaderContent(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	if ws == nil {
		return nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}}
	}
	return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
		return renderCanvasHeaderContent(cx, host, ws, tr)
	})
}

func renderPluginCanvasHeaderActions(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	if ws == nil {
		return nil
	}
	return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
		return renderCanvasHeaderActions(cx, ws, tr)
	})
}

func renderPluginCanvasSettings(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
		colors := ui.ColorsOf(cx)
		cat := renderCanvasSettingsCategory(cx, host, ws, tr)
		groupNodes := make([]nsgocore.Node, 0, len(cat.Groups))
		for _, grp := range cat.Groups {
			itemNodes := make([]nsgocore.Node, 0, len(grp.Items))
			for _, it := range grp.Items {
				if it.Control == nil {
					continue
				}
				labelCol := nsgocore.View{
					Style: nsgocore.Style{
						Direction: nsgocore.Column,
						Gap:       2,
						FlexGrow:  1,
						MinWidth:  nsgocore.Pt(0),
					},
					Children: []nsgocore.Node{
						ui.Text(it.Title, 13, ui.Medium, colors.Text),
					},
				}
				if strings.TrimSpace(it.Description) != "" {
					labelCol.Children = append(labelCol.Children, ui.Text(it.Description, 11.5, ui.Regular, colors.Muted))
				}
				itemNodes = append(itemNodes, nsgocore.View{
					Style: nsgocore.Style{
						Direction:      nsgocore.Row,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifySpaceBetween,
						Gap:            12,
						Padding:        nsgocore.Symmetric(10, 12),
						CornerRadius:   8,
						BorderWidth:    1,
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{
							Background:  colors.Surface(),
							BorderColor: colors.Border(),
						}
					},
					Children: []nsgocore.Node{labelCol, it.Control},
				})
			}
			children := make([]nsgocore.Node, 0, len(itemNodes)+1)
			if strings.TrimSpace(grp.Title) != "" {
				children = append(children, ui.Text(grp.Title, 12, ui.Semibold, colors.Muted))
			}
			children = append(children, itemNodes...)
			groupNodes = append(groupNodes, nsgocore.View{
				Style: nsgocore.Style{
					Direction: nsgocore.Column,
					Gap:       8,
				},
				Children: children,
			})
		}
		return nsgocore.View{
			TestID: "plugin-canvas-settings",
			Style: nsgocore.Style{
				Direction: nsgocore.Column,
				Gap:       14,
				Width:     nsgocore.Pct(100),
			},
			Children: groupNodes,
		}
	})
}

func makePluginCanvasBinding(rt *moejs.Runtime, _ *eventloop.Loop, host *Host, ws *Workspace) map[string]any {
	runUI := func(fn func()) {
		if fn == nil {
			return
		}
		if ws != nil {
			ws.postUI(fn)
			return
		}
		if host != nil {
			host.Post(fn)
			return
		}
		fn()
	}

	activeEngine := func() *CanvasEngine {
		if ws == nil {
			return nil
		}
		return ws.activeCanvasEngine
	}

	toStringSlice := func(raw any) []string {
		switch v := raw.(type) {
		case []any:
			out := make([]string, 0, len(v))
			for _, item := range v {
				if s := strings.TrimSpace(fmt.Sprint(item)); s != "" {
					out = append(out, s)
				}
			}
			return out
		case []string:
			out := make([]string, 0, len(v))
			for _, item := range v {
				if s := strings.TrimSpace(item); s != "" {
					out = append(out, s)
				}
			}
			return out
		default:
			return nil
		}
	}

	parseStroke := func(m map[string]any) (core.CanvasStroke, error) {
		st := core.CanvasStroke{
			ID:           strings.TrimSpace(pluginStringArg(m["id"])),
			Tool:         strings.TrimSpace(pluginStringArg(m["tool"])),
			Color:        strings.TrimSpace(pluginStringArg(m["color"])),
			Width:        pluginFloatArg(m["width"], defaultBrushWidth),
			Opacity:      pluginFloatArg(m["opacity"], 1),
			TargetItemID: strings.TrimSpace(pluginStringArg(m["targetItemId"])),
			Text:         pluginStringArg(m["text"]),
			Index:        int(pluginFloatArg(m["index"], 0)),
			CreatedAt:    time.Now().UnixMilli(),
		}
		if st.ID == "" {
			st.ID = fmt.Sprintf("stroke_%d", time.Now().UnixNano())
		}
		if st.Tool == "" {
			st.Tool = canvasToolBrush
		}
		if st.Color == "" {
			st.Color = defaultBrushColor
		}
		if ptsRaw, ok := m["points"].([]any); ok {
			st.Points = make([]core.CanvasStrokePoint, 0, len(ptsRaw))
			for _, p := range ptsRaw {
				pm, ok := p.(map[string]any)
				if !ok {
					continue
				}
				st.Points = append(st.Points, core.CanvasStrokePoint{
					X: pluginFloatArg(pm["x"], 0),
					Y: pluginFloatArg(pm["y"], 0),
					P: pluginFloatArg(pm["p"], pluginFloatArg(pm["pressure"], 0.5)),
				})
			}
		}
		if len(st.Points) == 0 {
			return core.CanvasStroke{}, errors.New("stroke requires at least one point")
		}
		return st, nil
	}

	numArg := func(v moejs.Value, fallback float64) float64 {
		raw, err := rt.ToGo(v)
		if err != nil {
			return fallback
		}
		return pluginFloatArg(raw, fallback)
	}

	boolArg := func(v moejs.Value, fallback bool) bool {
		raw, err := rt.ToGo(v)
		if err != nil {
			return fallback
		}
		if b, ok := raw.(bool); ok {
			return b
		}
		return fallback
	}

	return map[string]any{
		"list": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
			if ws == nil || ws.svc == nil {
				return rt.FromGo([]any{})
			}
			list, err := ws.svc.ListCanvases()
			if err != nil {
				return moejs.Undefined(), err
			}
			out := make([]map[string]any, 0, len(list))
			for _, c := range list {
				out = append(out, map[string]any{
					"id":          c.ID,
					"name":        c.Name,
					"itemCount":   c.ItemCount,
					"strokeCount": c.StrokeCount,
					"createdAt":   c.CreatedAt,
					"updatedAt":   c.UpdatedAt,
				})
			}
			return rt.FromGo(out)
		}),

		"active": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
			if ws == nil || ws.activeCanvas == nil {
				return moejs.Null(), nil
			}
			cur := ws.activeCanvas.GetUntracked()
			if cur == nil {
				return moejs.Null(), nil
			}
			return rt.FromGo(map[string]any{
				"id":          cur.ID,
				"name":        cur.Name,
				"itemCount":   cur.ItemCount,
				"strokeCount": cur.StrokeCount,
				"createdAt":   cur.CreatedAt,
				"updatedAt":   cur.UpdatedAt,
			})
		}),

		"refresh": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
			if ws != nil {
				runUI(func() { ws.RefreshCanvases() })
			}
			return moejs.Undefined(), nil
		}),

		"open": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			if ws == nil || len(args) == 0 {
				return moejs.Undefined(), nil
			}
			id := strings.TrimSpace(args[0].String())
			if id != "" {
				runUI(func() { ws.OpenCanvas(id) })
			}
			return moejs.Undefined(), nil
		}),

		"create": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			if ws == nil {
				return moejs.Undefined(), nil
			}
			name := ""
			if len(args) > 0 && !args[0].IsNull() && !args[0].IsUndefined() {
				name = strings.TrimSpace(args[0].String())
			}
			var itemIDs []string
			if len(args) > 1 && !args[1].IsNull() && !args[1].IsUndefined() {
				raw, err := rt.ToGo(args[1])
				if err == nil {
					itemIDs = toStringSlice(raw)
				}
			}
			runUI(func() { ws.CreateAndOpenCanvas(name, itemIDs...) })
			return moejs.Undefined(), nil
		}),

		"rename": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			if ws == nil || len(args) < 2 {
				return moejs.Undefined(), nil
			}
			id := strings.TrimSpace(args[0].String())
			name := strings.TrimSpace(args[1].String())
			if id != "" && name != "" {
				runUI(func() { ws.RenameCanvasByID(id, name) })
			}
			return moejs.Undefined(), nil
		}),

		"duplicate": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			if ws == nil || len(args) == 0 {
				return moejs.Undefined(), nil
			}
			id := strings.TrimSpace(args[0].String())
			if id != "" {
				runUI(func() { ws.DuplicateCanvasByID(id) })
			}
			return moejs.Undefined(), nil
		}),

		"delete": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			if ws == nil || len(args) == 0 {
				return moejs.Undefined(), nil
			}
			id := strings.TrimSpace(args[0].String())
			if id != "" {
				runUI(func() { ws.DeleteCanvasByID(id) })
			}
			return moejs.Undefined(), nil
		}),

		"getState": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
			state := map[string]any{
				"activeId":         "",
				"tool":             canvasToolSelect,
				"brushColor":       defaultBrushColor,
				"brushWidth":       defaultBrushWidth,
				"zoom":             1.0,
				"camera":           map[string]any{"x": 0.0, "y": 0.0, "zoom": 1.0},
				"selectedIds":      []string{},
				"selectedEdgeId":   "",
				"nodeCount":        0,
				"edgeCount":        0,
				"groupCount":       0,
				"strokeCount":      0,
				"drawEditorNodeId": "",
				"aiBarOpen":        false,
			}
			if ws != nil && ws.canvasID != nil {
				state["activeId"] = ws.canvasID.GetUntracked()
			}
			if eng := activeEngine(); eng != nil {
				hud := eng.HUD()
				cam := eng.Camera()
				state["camera"] = map[string]any{"x": cam.X, "y": cam.Y, "zoom": clampZoom(cam.Zoom)}
				state["zoom"] = clampZoom(cam.Zoom)
				state["nodeCount"] = len(eng.Nodes())
				state["edgeCount"] = len(eng.Edges())
				state["groupCount"] = len(eng.Groups())
				state["strokeCount"] = len(eng.Strokes())
				if hud != nil {
					state["tool"] = hud.Tool.GetUntracked()
					state["brushColor"] = hud.BrushColor.GetUntracked()
					state["brushWidth"] = hud.BrushWidth.GetUntracked()
					state["selectedIds"] = hud.SelectedIDs.GetUntracked()
					state["selectedEdgeId"] = hud.SelectedEdgeID.GetUntracked()
					state["drawEditorNodeId"] = hud.EditingDrawNodeID.GetUntracked()
					state["aiBarOpen"] = hud.AIBarOpen.GetUntracked()
				}
			}
			return rt.FromGo(state)
		}),

		"getTool": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
			if eng := activeEngine(); eng != nil && eng.HUD() != nil {
				return rt.FromGo(eng.HUD().Tool.GetUntracked())
			}
			return rt.FromGo(canvasToolSelect)
		}),

		"setTool": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			if len(args) == 0 {
				return moejs.Undefined(), nil
			}
			tool := strings.TrimSpace(args[0].String())
			runUI(func() {
				if eng := activeEngine(); eng != nil {
					eng.SetTool(tool)
				}
			})
			return moejs.Undefined(), nil
		}),

		"getBrush": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
			color := defaultBrushColor
			width := defaultBrushWidth
			if eng := activeEngine(); eng != nil && eng.HUD() != nil {
				color = eng.HUD().BrushColor.GetUntracked()
				width = eng.HUD().BrushWidth.GetUntracked()
			}
			bs := core.DefaultCanvasBrushSettings()
			if ws != nil && ws.svc != nil {
				bs = ws.svc.GetCanvasBrushSettings()
			}
			return rt.FromGo(map[string]any{
				"color":                 color,
				"width":                 width,
				"stabilizationEnabled":  bs.StabilizationEnabled,
				"stabilizationStrength": bs.StabilizationStrength,
				"preserveCorners":       bs.PreserveCorners,
			})
		}),

		"setBrush": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			if len(args) == 0 {
				return moejs.Undefined(), nil
			}
			raw, err := rt.ToGo(args[0])
			if err != nil {
				return moejs.Undefined(), err
			}
			m, ok := raw.(map[string]any)
			if !ok {
				return moejs.Undefined(), errors.New("canvas.setBrush requires an object")
			}
			color := strings.TrimSpace(pluginStringArg(m["color"]))
			width, hasWidth := m["width"]
			widthVal := pluginFloatArg(width, 0)
			hasStab := m["stabilizationEnabled"] != nil || m["stabilizationStrength"] != nil || m["preserveCorners"] != nil
			runUI(func() {
				if eng := activeEngine(); eng != nil {
					if color != "" {
						eng.SetBrushColor(color)
					}
					if hasWidth && widthVal > 0 {
						eng.SetBrushWidth(widthVal)
					}
				}
				if hasStab && ws != nil && ws.svc != nil {
					cur := ws.svc.GetCanvasBrushSettings()
					if v, ok := m["stabilizationEnabled"].(bool); ok {
						cur.StabilizationEnabled = v
					}
					if m["stabilizationStrength"] != nil {
						cur.StabilizationStrength = int(math.Round(pluginFloatArg(m["stabilizationStrength"], float64(cur.StabilizationStrength))))
					}
					if v, ok := m["preserveCorners"].(bool); ok {
						cur.PreserveCorners = v
					}
					_ = ws.svc.SetCanvasBrushSettings(cur)
				}
			})
			return moejs.Undefined(), nil
		}),

		"addStroke": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			if ws == nil || len(args) == 0 {
				return moejs.Undefined(), nil
			}
			raw, err := rt.ToGo(args[0])
			if err != nil {
				return moejs.Undefined(), err
			}
			m, ok := raw.(map[string]any)
			if !ok {
				return moejs.Undefined(), errors.New("canvas.addStroke requires a stroke object")
			}
			st, err := parseStroke(m)
			if err != nil {
				return moejs.Undefined(), err
			}
			runUI(func() {
				ws.MutateActiveCanvas(func(d *core.CanvasData) {
					d.Strokes = append(d.Strokes, st)
				}, true)
			})
			return rt.FromGo(st.ID)
		}),

		"replaceNodeStrokes": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			if len(args) < 2 {
				return moejs.Undefined(), nil
			}
			nodeID := strings.TrimSpace(args[0].String())
			raw, err := rt.ToGo(args[1])
			if err != nil {
				return moejs.Undefined(), err
			}
			arr, ok := raw.([]any)
			if !ok {
				return moejs.Undefined(), errors.New("canvas.replaceNodeStrokes requires an array of strokes")
			}
			strokes := make([]core.CanvasStroke, 0, len(arr))
			for _, item := range arr {
				if m, ok := item.(map[string]any); ok {
					st, err := parseStroke(m)
					if err == nil {
						st.TargetItemID = nodeID
						strokes = append(strokes, st)
					}
				}
			}
			runUI(func() {
				if eng := activeEngine(); eng != nil {
					eng.ReplaceNodeStrokes(nodeID, strokes)
				}
			})
			return moejs.Undefined(), nil
		}),

		"clearStrokes": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			nodeID := ""
			if len(args) > 0 && !args[0].IsNull() && !args[0].IsUndefined() {
				nodeID = strings.TrimSpace(args[0].String())
			}
			runUI(func() {
				if eng := activeEngine(); eng != nil {
					if nodeID != "" {
						eng.ClearNodeStrokes(nodeID)
					} else {
						eng.ClearAllStrokes()
					}
				}
			})
			return moejs.Undefined(), nil
		}),

		"openDrawEditor": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			if len(args) == 0 {
				return moejs.Undefined(), nil
			}
			nodeID := strings.TrimSpace(args[0].String())
			runUI(func() {
				if eng := activeEngine(); eng != nil && nodeID != "" {
					eng.OpenDrawEditor(nodeID)
				}
			})
			return moejs.Undefined(), nil
		}),

		"closeDrawEditor": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
			runUI(func() {
				if eng := activeEngine(); eng != nil {
					eng.CloseDrawEditor()
				}
			})
			return moejs.Undefined(), nil
		}),

		"addTextNode": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			title, text, fromID := "Text", "", ""
			if len(args) > 0 && !args[0].IsNull() && !args[0].IsUndefined() {
				title = args[0].String()
			}
			if len(args) > 1 && !args[1].IsNull() && !args[1].IsUndefined() {
				text = args[1].String()
			}
			if len(args) > 2 && !args[2].IsNull() && !args[2].IsUndefined() {
				fromID = strings.TrimSpace(args[2].String())
			}
			runUI(func() {
				if eng := activeEngine(); eng != nil {
					eng.AddTextNode(title, text, fromID)
				}
			})
			return moejs.Undefined(), nil
		}),

		"addBoardNode": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			title, fromID := "Board", ""
			if len(args) > 0 && !args[0].IsNull() && !args[0].IsUndefined() {
				title = args[0].String()
			}
			if len(args) > 1 && !args[1].IsNull() && !args[1].IsUndefined() {
				fromID = strings.TrimSpace(args[1].String())
			}
			runUI(func() {
				if eng := activeEngine(); eng != nil {
					eng.AddBoardNode(title, fromID)
				}
			})
			return moejs.Undefined(), nil
		}),

		"addSubjectNode": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			title, fromID := "Subject", ""
			if len(args) > 0 && !args[0].IsNull() && !args[0].IsUndefined() {
				title = args[0].String()
			}
			if len(args) > 1 && !args[1].IsNull() && !args[1].IsUndefined() {
				fromID = strings.TrimSpace(args[1].String())
			}
			runUI(func() {
				if eng := activeEngine(); eng != nil {
					eng.AddSubjectNode(title, fromID)
				}
			})
			return moejs.Undefined(), nil
		}),

		"addItems": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			if ws == nil || len(args) == 0 {
				return moejs.Undefined(), nil
			}
			raw, err := rt.ToGo(args[0])
			if err != nil {
				return moejs.Undefined(), err
			}
			ids := toStringSlice(raw)
			if len(ids) == 0 {
				return moejs.Undefined(), nil
			}
			hasPos := len(args) >= 3 && !args[1].IsNull() && !args[1].IsUndefined() && !args[2].IsNull() && !args[2].IsUndefined()
			var wx, wy float64
			if hasPos {
				wx = numArg(args[1], 0)
				wy = numArg(args[2], 0)
			}
			runUI(func() {
				cid := ws.canvasID.GetUntracked()
				if cid == "" {
					return
				}
				if hasPos {
					ws.AddItemsToCanvasAt(cid, ids, wx, wy)
				} else {
					ws.AddItemsToCanvasByID(cid, ids)
				}
			})
			return moejs.Undefined(), nil
		}),

		"removeNodes": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			if len(args) == 0 {
				return moejs.Undefined(), nil
			}
			raw, err := rt.ToGo(args[0])
			if err != nil {
				return moejs.Undefined(), err
			}
			ids := toStringSlice(raw)
			runUI(func() {
				if eng := activeEngine(); eng != nil && len(ids) > 0 {
					eng.RemoveNodes(ids)
				}
			})
			return moejs.Undefined(), nil
		}),

		"addEdge": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			if len(args) < 2 {
				return moejs.Undefined(), nil
			}
			fromID := strings.TrimSpace(args[0].String())
			toID := strings.TrimSpace(args[1].String())
			runUI(func() {
				if eng := activeEngine(); eng != nil {
					eng.AddEdge(fromID, toID)
				}
			})
			return moejs.Undefined(), nil
		}),

		"removeEdge": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			if len(args) == 0 {
				return moejs.Undefined(), nil
			}
			edgeID := strings.TrimSpace(args[0].String())
			runUI(func() {
				if eng := activeEngine(); eng != nil {
					eng.RemoveEdge(edgeID)
				}
			})
			return moejs.Undefined(), nil
		}),

		"groupSelected": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			label := ""
			if len(args) > 0 && !args[0].IsNull() && !args[0].IsUndefined() {
				label = strings.TrimSpace(args[0].String())
			}
			runUI(func() {
				if eng := activeEngine(); eng != nil {
					eng.GroupSelected(label)
				}
			})
			return moejs.Undefined(), nil
		}),

		"ungroupSelected": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
			runUI(func() {
				if eng := activeEngine(); eng != nil {
					eng.UngroupSelected()
				}
			})
			return moejs.Undefined(), nil
		}),

		"stackSelected": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
			runUI(func() {
				if eng := activeEngine(); eng != nil {
					eng.StackSelected()
				}
			})
			return moejs.Undefined(), nil
		}),

		"arrange": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			mode := "grid"
			if len(args) > 0 && !args[0].IsNull() && !args[0].IsUndefined() {
				mode = strings.TrimSpace(args[0].String())
			}
			runUI(func() {
				if eng := activeEngine(); eng != nil {
					eng.Arrange(mode)
				}
			})
			return moejs.Undefined(), nil
		}),

		"getCamera": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
			if eng := activeEngine(); eng != nil {
				cam := eng.Camera()
				return rt.FromGo(map[string]any{"x": cam.X, "y": cam.Y, "zoom": clampZoom(cam.Zoom)})
			}
			return rt.FromGo(map[string]any{"x": 0.0, "y": 0.0, "zoom": 1.0})
		}),

		"zoomAround": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			if len(args) < 3 {
				return moejs.Undefined(), nil
			}
			sx := numArg(args[0], 0)
			sy := numArg(args[1], 0)
			factor := numArg(args[2], 1)
			persist := true
			if len(args) > 3 {
				persist = boolArg(args[3], true)
			}
			runUI(func() {
				if eng := activeEngine(); eng != nil {
					eng.ZoomAround(sx, sy, factor, persist)
				}
			})
			return moejs.Undefined(), nil
		}),

		"fitToView": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
			runUI(func() {
				if eng := activeEngine(); eng != nil {
					eng.FitToView()
				}
			})
			return moejs.Undefined(), nil
		}),

		"screenToWorld": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			if len(args) < 2 {
				return rt.FromGo(map[string]any{"x": 0.0, "y": 0.0})
			}
			sx := numArg(args[0], 0)
			sy := numArg(args[1], 0)
			if eng := activeEngine(); eng != nil {
				wx, wy := eng.ScreenToWorld(sx, sy)
				return rt.FromGo(map[string]any{"x": wx, "y": wy})
			}
			return rt.FromGo(map[string]any{"x": sx, "y": sy})
		}),

		"worldToScreen": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			if len(args) < 2 {
				return rt.FromGo(map[string]any{"x": 0.0, "y": 0.0})
			}
			wx := numArg(args[0], 0)
			wy := numArg(args[1], 0)
			if eng := activeEngine(); eng != nil {
				sx, sy := eng.WorldToScreen(wx, wy)
				return rt.FromGo(map[string]any{"x": sx, "y": sy})
			}
			return rt.FromGo(map[string]any{"x": wx, "y": wy})
		}),

		"undo": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
			runUI(func() {
				if eng := activeEngine(); eng != nil {
					eng.Undo()
				}
			})
			return moejs.Undefined(), nil
		}),

		"redo": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
			runUI(func() {
				if eng := activeEngine(); eng != nil {
					eng.Redo()
				}
			})
			return moejs.Undefined(), nil
		}),

		"openCreateDialog": moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			if ws == nil {
				return moejs.Undefined(), nil
			}
			var itemIDs []string
			if len(args) > 0 && !args[0].IsNull() && !args[0].IsUndefined() {
				if raw, err := rt.ToGo(args[0]); err == nil {
					itemIDs = toStringSlice(raw)
				}
			}
			runUI(func() {
				ws.createCanvasItemIDs.Set(itemIDs)
				ws.canvasNameDraft.Set("")
				ws.createCanvasOpen.Set(true)
			})
			return moejs.Undefined(), nil
		}),
	}
}

func pluginStringArg(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func pluginFloatArg(v any, fallback float64) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int64:
		return float64(n)
	default:
		return fallback
	}
}
