package nsapp

import (
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func bindHostTheme(cx *nsgocore.Scope, host *Host) {
	if host == nil {
		return
	}
	host.BindScope(cx)
	host.ApplyThemeToScope(cx)
	cx.Effect(func() { host.ApplyThemeToScope(cx) })
}

func langDynamic(host *Host, render func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node) nsgocore.Node {
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if host != nil && host.langVer != nil {
			_ = host.langVer.Get()
		}
		var tr *i18n.Bundle
		if host != nil {
			tr = host.Translator()
		}
		return render(cx, tr)
	})
}

func liquidGlassEnabled(cx *nsgocore.Scope, host *Host, ws *Workspace) bool {
	if !appui.IsMacOS(cx) {
		return false
	}
	if host != nil && host.prefs != nil {
		return host.prefs.Get().UIStyleMode == UIStyleNative
	}
	if ws != nil && ws.prefs != nil {
		return ws.prefs.Get().UIStyleMode == UIStyleNative
	}
	if host != nil {
		return host.PrefsSnapshot().UIStyleMode == UIStyleNative
	}
	return false
}

func glassFlag(cx *nsgocore.Scope, host *Host, ws *Workspace) func() bool {
	return func() bool { return liquidGlassEnabled(cx, host, ws) }
}

func uiStyleFunc(host *Host, ws *Workspace) func() appui.UIStyle {
	return func() appui.UIStyle {
		if host != nil {
			return host.UIStyle()
		}
		if ws != nil {
			return ws.UIStyle()
		}
		return appui.UIStyleDefault
	}
}

func motionModeFunc(host *Host, ws *Workspace) func() appui.MotionMode {
	return func() appui.MotionMode {
		if host != nil {
			return host.MotionMode()
		}
		if ws != nil {
			return ws.MotionMode()
		}
		return appui.MotionDefault
	}
}

func appSwitch(cx *nsgocore.Scope, host *Host, ws *Workspace, testID string, checked func() bool, onChange func(bool)) nsgocore.Node {
	return appui.SwitchNode(cx, appui.SwitchSpec{
		TestID:     testID,
		Checked:    checked,
		OnChange:   onChange,
		UIStyle:    uiStyleFunc(host, ws),
		MotionMode: motionModeFunc(host, ws),
	})
}

func appSelect[T comparable](cx *nsgocore.Scope, host *Host, ws *Workspace, spec appui.SelectSpec[T]) nsgocore.Node {
	if spec.UIStyle == nil {
		spec.UIStyle = uiStyleFunc(host, ws)
	}
	if spec.MotionMode == nil {
		spec.MotionMode = motionModeFunc(host, ws)
	}
	return appui.SelectNode(cx, spec)
}

func glassCapsuleGroup(cx *nsgocore.Scope, host *Host, ws *Workspace, testID string, gap nsgocore.Points, glassPadding nsgocore.Edges, children ...nsgocore.Node) nsgocore.Node {
	return appui.GlassCapsuleGroup(cx, glassFlag(cx, host, ws), testID, gap, glassPadding, children...)
}

func chromeBar(cx *nsgocore.Scope, host *Host, ws *Workspace, spec appui.ChromeBarSpec) nsgocore.Node {
	return appui.ChromeBar(cx, glassFlag(cx, host, ws), spec)
}

func segmentedControl(cx *nsgocore.Scope, host *Host, ws *Workspace, testID string, options []appui.SegmentedOption, activeValue func() string, onChange func(string)) nsgocore.Node {
	return appui.SegmentedControl(cx, glassFlag(cx, host, ws), testID, options, activeValue, onChange)
}

func glassSearchInput(cx *nsgocore.Scope, host *Host, ws *Workspace, spec appui.InputSpec) ui.Input {
	return appui.GlassSearchInput(cx, glassFlag(cx, host, ws), spec)
}

func appDialog(cx *nsgocore.Scope, host *Host, ws *Workspace, spec appui.DialogSpec) ui.Dialog {
	return appui.Dialog(cx, glassFlag(cx, host, ws), spec)
}

func promptDialog(cx *nsgocore.Scope, host *Host, ws *Workspace, spec appui.PromptDialogSpec) ui.Dialog {
	return appui.PromptDialog(cx, glassFlag(cx, host, ws), spec)
}

func isInsetShell(ws *Workspace) bool {
	if ws == nil || ws.prefs == nil {
		return false
	}
	p := ws.prefs.Get()
	return appui.ResolveShellLayout(appui.ShellLayout(p.ShellLayout), p.ExperimentalInsetUI) == appui.ShellLayoutInset
}

func overlayPopupStyle(cx *nsgocore.Scope, _ *Host, _ *Workspace, radius nsgocore.Points) nsgocore.Style {
	return appui.OverlayPopupStyle(cx, false, radius)
}

func overlayPopupMotion(cx *nsgocore.Scope, host *Host, ws *Workspace, placement nsgocore.Placement, align nsgocore.Align) (nsgocore.Transition, nsgocore.ObjectPosition, nsgocore.Style, nsgocore.Style) {
	var tr nsgocore.Transition
	var origin nsgocore.ObjectPosition
	var startSt, endSt nsgocore.Style
	cx.Untrack(func() {
		tr, origin, startSt, endSt = appui.PopupMotion(cx, motionModeFunc(host, ws), nil, placement, align)
	})
	return tr, origin, startSt, endSt
}

func appPopover(cx *nsgocore.Scope, host *Host, ws *Workspace, spec appui.PopoverSpec) ui.Popover {
	return appui.Popover(cx, glassFlag(cx, host, ws), spec)
}

func folderPickerPopover(cx *nsgocore.Scope, host *Host, ws *Workspace, spec appui.FolderPickerSpec) nsgocore.Node {
	return appui.FolderPickerPopover(cx, glassFlag(cx, host, ws), spec)
}

type workspaceFrameSpec struct {
	TestID              string
	InsetUI             bool
	ShellLayout         appui.ShellLayout
	Rail                []nsgocore.Node
	Sidebar             []nsgocore.Node
	SidebarFooter       []nsgocore.Node
	HeaderLeading       []nsgocore.Node
	Header              []nsgocore.Node
	Actions             []nsgocore.Node
	Content             []nsgocore.Node
	Right               []nsgocore.Node
	BottomBar           []nsgocore.Node
	BottomBarBare       func() bool
	ShowBottomBar       func() bool
	HideHeader          func() bool
	HideInspectorHeader func() bool
	HideSidebarToggle   func() bool
	FloatingPanels      func() bool
	Glass               func() bool
	ToggleLabel         string
	RightLabel          string
}

func workspaceFrame(cx *nsgocore.Scope, ws *Workspace, spec workspaceFrameSpec) nsgocore.Node {
	var dragStartW float64
	return appui.WorkspaceFrame(cx, appui.FrameSpec{
		TestID:        spec.TestID,
		InsetUI:       spec.InsetUI,
		ShellLayout:   spec.ShellLayout,
		Rail:          spec.Rail,
		Sidebar:       spec.Sidebar,
		SidebarFooter: spec.SidebarFooter,
		Header: appui.HeaderSlot{
			Leading: spec.HeaderLeading,
			Content: spec.Header,
			Actions: spec.Actions,
		},
		Content:              spec.Content,
		Right:                spec.Right,
		BottomBar:            spec.BottomBar,
		BottomBarBare:        spec.BottomBarBare,
		ShowBottomBar:        spec.ShowBottomBar,
		HideHeader:           spec.HideHeader,
		HideInspectorHeader:  spec.HideInspectorHeader,
		HideSidebarToggle:    spec.HideSidebarToggle,
		IsMobile:             ws != nil && layoutFor(ws.host).IsMobile(),
		SidebarOpen:          ws.IsSidebarOpen,
		OnToggleSidebar:      ws.ToggleSidebar,
		SidebarWidth:         func() nsgocore.Points { return nsgocore.Points(ws.prefs.Get().SidebarWidth) },
		OnSidebarWidthChange: func(w nsgocore.Points) { ws.SavePrefs(func(p *Prefs) { p.SidebarWidth = float64(w) }) },
		DefaultSidebarWidth:  defaultSidebarW,
		MinSidebarWidth:      minSidebarW,
		MaxSidebarWidth:      maxSidebarW,
		InspectorOpen:        ws.IsInspectorOpen,
		OnToggleInspector:    ws.ToggleInspector,
		InspectorWidth: func() nsgocore.Points {
			return nsgocore.Points(clampFloat(ws.prefs.Get().InspectorWidth, minInspectorW, maxInspectorW, defaultInspectorW))
		},
		OnInspectorWidthDrag: func(deltaX float64, phase nsgocore.GesturePhase) {
			switch phase {
			case nsgocore.GestureBegan:
				dragStartW = ws.prefs.Get().InspectorWidth
			case nsgocore.GestureChanged, nsgocore.GestureEnded:
				next := clampFloat(dragStartW-deltaX, minInspectorW, maxInspectorW, defaultInspectorW)
				ws.SavePrefs(func(p *Prefs) { p.InspectorWidth = next })
			}
		},
		ToggleLabel:    spec.ToggleLabel,
		RightLabel:     spec.RightLabel,
		FloatingPanels: spec.FloatingPanels,
		Glass:          spec.Glass,
		MotionMode:     ws.MotionMode,
	})
}

const panelSlideDuration = appui.PanelSlideDuration

var _ = base.Reason(0)
