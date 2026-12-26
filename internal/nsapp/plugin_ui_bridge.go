package nsapp

import (
	"errors"
	"strings"

	"bowerbird/internal/plugin"

	"github.com/MoeForge/moejs"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type pluginUINode struct {
	Type      string
	Title     string
	Text      string
	Subtext  string
	ActionID string
	Checked  bool
	Disabled bool
	Active   bool
	Align    string
	Position string
	Width    float64
	MaxHeight float64
	Gap      float64
	Padding  float64
	FontSize float64
	Weight   string
	Tone     string
	Variant  string
	Value    float64
	Min      float64
	Max      float64
	Children []pluginUINode
}

type pluginUIHost struct {
	rootSig *nsgocore.Signal[*pluginUINode]
	postUI  func(func())
	onAct   func(actionID string, value any)
}

func newPluginUIHost(cx *nsgocore.Scope, postUI func(func()), onAct func(actionID string, value any)) *pluginUIHost {
	if postUI == nil {
		postUI = func(fn func()) {
			if fn != nil {
				fn()
			}
		}
	}
	return &pluginUIHost{
		rootSig: nsgocore.NewSignalFunc[*pluginUINode](cx, nil, nil),
		postUI:  postUI,
		onAct:   onAct,
	}
}

func (u *pluginUIHost) installBinding(rt *moejs.Runtime) map[string]any {
	renderFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		if len(args) == 0 || args[0].IsNull() || args[0].IsUndefined() {
			u.postUI(func() {
				u.rootSig.Set(nil)
			})
			return moejs.Undefined(), nil
		}
		raw, err := rt.ToGo(args[0])
		if err != nil {
			return moejs.Undefined(), err
		}
		node, ok := parsePluginUINode(raw)
		if !ok {
			return moejs.Undefined(), errors.New("ui.render requires a valid node object")
		}
		u.postUI(func() {
			u.rootSig.Set(&node)
		})
		return moejs.Undefined(), nil
	})

	clearFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		u.postUI(func() {
			u.rootSig.Set(nil)
		})
		return moejs.Undefined(), nil
	})

	return map[string]any{
		"render": renderFn,
		"clear":  clearFn,
	}
}

func (u *pluginUIHost) HasContent() bool {
	if u == nil || u.rootSig == nil {
		return false
	}
	return u.rootSig.Get() != nil
}

func (u *pluginUIHost) Title(fallback string) string {
	if u == nil || u.rootSig == nil {
		return fallback
	}
	root := u.rootSig.Get()
	if root == nil {
		return fallback
	}
	if t := strings.TrimSpace(root.Title); t != "" {
		return t
	}
	return fallback
}

func (u *pluginUIHost) Render(cx *nsgocore.Scope) nsgocore.Node {
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		root := u.rootSig.Get()
		if root == nil {
			return nil
		}
		return u.renderNode(cx, *root, false)
	})
}

func (u *pluginUIHost) RenderEmbedded(cx *nsgocore.Scope) nsgocore.Node {
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		root := u.rootSig.Get()
		if root == nil {
			return nil
		}
		return u.renderNode(cx, *root, true)
	})
}

func (u *pluginUIHost) renderNode(cx *nsgocore.Scope, n pluginUINode, embedded bool) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	switch strings.ToLower(strings.TrimSpace(n.Type)) {
	case "panel":
		gap := n.Gap
		if gap <= 0 {
			gap = 8
		}
		if embedded {
			return nsgocore.View{
				TestID: "plugin-native-ui-panel",
				Style: nsgocore.Style{
					Direction: nsgocore.Column,
					Width:     nsgocore.Pct(100),
					Gap:       nsgocore.Points(gap),
				},
				Children: u.renderChildren(cx, n.Children, true),
			}
		}
		width := n.Width
		if width <= 0 {
			width = 256
		}
		pad := n.Padding
		if pad <= 0 {
			pad = 10
		}
		style := nsgocore.Style{
			Position:      nsgocore.Absolute,
			Top:           nsgocore.Pt(56),
			Bottom:        nsgocore.Pt(64),
			Width:         nsgocore.Pt(nsgocore.Points(width)),
			Direction:     nsgocore.Column,
			Gap:           nsgocore.Points(gap),
			Padding:       nsgocore.All(nsgocore.Points(pad)),
			CornerRadius:  12,
			Background:    colors.Surface(),
			BorderWidth:   1,
			BorderColor:   colors.Border(),
			PointerEvents: nsgocore.PointerEventsAuto,
		}
		if strings.EqualFold(n.Position, "left") {
			style.Left = nsgocore.Pt(16)
		} else {
			style.Right = nsgocore.Pt(16)
		}
		return nsgocore.View{
			TestID:   "plugin-native-ui-panel",
			Style:    style,
			Children: u.renderChildren(cx, n.Children, false),
		}

	case "column":
		style := nsgocore.Style{
			Direction: nsgocore.Column,
			Gap:       nsgocore.Points(n.Gap),
		}
		if n.Padding > 0 {
			style.Padding = nsgocore.All(nsgocore.Points(n.Padding))
		}
		if n.Width > 0 {
			style.Width = nsgocore.Pt(nsgocore.Points(n.Width))
		}
		return nsgocore.View{
			Style:    style,
			Children: u.renderChildren(cx, n.Children, embedded),
		}

	case "row":
		style := nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			Gap:        nsgocore.Points(n.Gap),
		}
		if n.Padding > 0 {
			style.Padding = nsgocore.All(nsgocore.Points(n.Padding))
		}
		if strings.EqualFold(n.Align, "between") {
			style.JustifyContent = nsgocore.JustifySpaceBetween
		}
		return nsgocore.View{
			Style:    style,
			Children: u.renderChildren(cx, n.Children, embedded),
		}

	case "scroll":
		if embedded {
			return nsgocore.View{
				Style: nsgocore.Style{
					Direction: nsgocore.Column,
					Width:     nsgocore.Pct(100),
					Gap:       nsgocore.Points(n.Gap),
				},
				Children: u.renderChildren(cx, n.Children, true),
			}
		}
		style := nsgocore.Style{
			Direction: nsgocore.Column,
			FlexGrow:  1,
			MinHeight: nsgocore.Pt(0),
			Gap:       nsgocore.Points(n.Gap),
		}
		if n.MaxHeight > 0 {
			style.MaxHeight = nsgocore.Pt(nsgocore.Points(n.MaxHeight))
		}
		return nsgocore.Scroll{
			Style:    style,
			Children: u.renderChildren(cx, n.Children, false),
		}

	case "spacer":
		return nsgocore.View{
			Style: nsgocore.Style{FlexGrow: 1},
		}

	case "divider":
		return nsgocore.View{
			Style: nsgocore.Style{
				Height:     nsgocore.Pt(1),
				Width:      nsgocore.Pct(100),
				Background: colors.Border(),
			},
		}

	case "text":
		sz := n.FontSize
		if sz <= 0 {
			sz = 12
		}
		weight := ui.Regular
		switch strings.ToLower(n.Weight) {
		case "medium":
			weight = ui.Medium
		case "semibold":
			weight = ui.Semibold
		case "bold":
			weight = ui.Bold
		}
		col := colors.Text
		switch strings.ToLower(n.Tone) {
		case "muted":
			col = colors.Muted
		case "faint":
			col = colors.Faint
		case "accent":
			col = colors.Accent
		}
		return ui.Text(n.Text, nsgocore.Points(sz), weight, col)

	case "badge":
		return nsgocore.View{
			Style: nsgocore.Style{
				Padding:      nsgocore.Symmetric(2, 6),
				CornerRadius: 6,
				Background:   colors.Inset(),
			},
			Children: []nsgocore.Node{
				ui.Text(n.Text, 10, ui.Medium, colors.Muted),
			},
		}

	case "button":
		variant := ui.ButtonGhost
		switch strings.ToLower(n.Variant) {
		case "primary":
			variant = ui.ButtonPrimary
		case "secondary":
			variant = ui.ButtonSecondary
		}
		actionID := n.ActionID
		disabled := n.Disabled
		return ui.Button{
			Text:     n.Text,
			Variant:  variant,
			Disabled: func() bool { return disabled },
			OnPress: func() {
				if u.onAct != nil && actionID != "" {
					u.onAct(actionID, nil)
				}
			},
		}

	case "toggle":
		actionID := n.ActionID
		checked := n.Checked
		bg := nsgocore.Transparent
		if n.Active {
			bg = colors.Hover()
		}
		dotColor := colors.Faint()
		if checked {
			dotColor = colors.Accent()
		}
		labelColor := colors.Muted
		if checked {
			labelColor = colors.Text
		}
		children := []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Width:          nsgocore.Pt(14),
					Height:         nsgocore.Pt(14),
					CornerRadius:   4,
					BorderWidth:    1,
					BorderColor:    dotColor,
					Background:     ternaryColor(checked, colors.Accent(), nsgocore.Transparent),
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
				},
			},
			nsgocore.View{
				Style: nsgocore.Style{
					Direction: nsgocore.Column,
					FlexGrow:  1,
					MinWidth:  nsgocore.Pt(0),
					Gap:       1,
				},
				Children: toggleLabels(n.Text, n.Subtext, labelColor, colors.Faint),
			},
		}
		return nsgocore.View{
			Role: nsgocore.RoleButton,
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Gap:          8,
				Padding:      nsgocore.Symmetric(5, 8),
				CornerRadius: 7,
				Background:   bg,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{
					Background: bg,
					Hover:      &nsgocore.Style{Background: colors.Hover()},
				}
			},
			OnPress: func(nsgocore.PressEvent) {
				if u.onAct != nil && actionID != "" {
					u.onAct(actionID, !checked)
				}
			},
			Children: children,
		}
	}
	return nil
}

func (u *pluginUIHost) renderChildren(cx *nsgocore.Scope, list []pluginUINode, embedded bool) []nsgocore.Node {
	if len(list) == 0 {
		return nil
	}
	out := make([]nsgocore.Node, 0, len(list))
	for _, ch := range list {
		if node := u.renderNode(cx, ch, embedded); node != nil {
			out = append(out, node)
		}
	}
	return out
}

func toggleLabels(title, sub string, titleCol, subCol func() nsgocore.Color) []nsgocore.Node {
	nodes := []nsgocore.Node{
		ui.Text(title, 12, ui.Medium, titleCol),
	}
	if strings.TrimSpace(sub) != "" {
		nodes = append(nodes, ui.Text(sub, 10, ui.Regular, subCol))
	}
	return nodes
}

func ternaryColor(cond bool, a, b nsgocore.Color) nsgocore.Color {
	if cond {
		return a
	}
	return b
}

func parsePluginUINode(raw any) (pluginUINode, bool) {
	m, ok := raw.(map[string]any)
	if !ok {
		return pluginUINode{}, false
	}
	n := pluginUINode{
		Type:      strVal(m["type"]),
		Title:     strVal(m["title"]),
		Text:      strVal(m["text"]),
		Subtext:   strVal(m["subtext"]),
		ActionID:  strVal(m["actionId"]),
		Align:     strVal(m["align"]),
		Position:  strVal(m["position"]),
		Width:     numVal(m["width"]),
		MaxHeight: numVal(m["maxHeight"]),
		Gap:       numVal(m["gap"]),
		Padding:   numVal(m["padding"]),
		FontSize:  numVal(m["fontSize"]),
		Weight:    strVal(m["weight"]),
		Tone:      strVal(m["tone"]),
		Variant:   strVal(m["variant"]),
		Value:     numVal(m["value"]),
		Min:       numVal(m["min"]),
		Max:       numVal(m["max"]),
	}
	n.Checked, _ = m["checked"].(bool)
	n.Disabled, _ = m["disabled"].(bool)
	n.Active, _ = m["active"].(bool)
	if rawChildren, ok := m["children"].([]any); ok {
		n.Children = make([]pluginUINode, 0, len(rawChildren))
		for _, ch := range rawChildren {
			if parsed, ok := parsePluginUINode(ch); ok {
				n.Children = append(n.Children, parsed)
			}
		}
	}
	return n, n.Type != ""
}

func dispatchPluginUIAction(sess *plugin.NativeSession, actionID string, value any) {
	if sess == nil || actionID == "" {
		return
	}
	sess.DispatchEvent(map[string]any{
		"type":     "action",
		"actionId": actionID,
		"value":    value,
	})
}
