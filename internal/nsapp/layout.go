package nsapp

import (
	"fmt"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type settingsSubpage struct {
	ParentTitle string
	Title       string
	BackTestID  string
	BackLabel   string
	OnBack      func()
}

type settingsShellParams struct {
	Categories     []ui.SettingsCategory
	Category       *nsgocore.Signal[string]
	MobileCategory *nsgocore.Signal[string]
	ThemeMode      *nsgocore.Signal[string]
	Lang           *nsgocore.Signal[string]
	PluginCount    func() int
	Query          *nsgocore.Signal[string]
	SidebarOpen    *nsgocore.Signal[bool]
	Subpage        *settingsSubpage
	SubpageBack    appui.PredictiveBack
	HeaderTrailing nsgocore.Node
	CanGoBack      func() bool
	CanGoForward   func() bool
	OnGoBack       func()
	OnGoForward    func()
	OnSelectNav    func(id string)
	MCPRunning     func() bool
	Dialogs        []nsgocore.Node
}

type uiLayout interface {
	IsMobile() bool
	RenderMainView(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node
	RenderSettingsView(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle, params settingsShellParams) nsgocore.Node
	RenderGalleryHeaderContent(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle, onZoomChange func(float64)) nsgocore.Node
	RenderGalleryHeaderActions(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle) nsgocore.Node
	ShowFilterBar(ws *Workspace) bool
	RenderBottomBar(cx *nsgocore.Scope, host *Host, ws *Workspace) []nsgocore.Node
	RenderSetupActions(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle, createLib, openLib func()) nsgocore.Node
	RenderPreviewHeaderActions(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle, overlayCtx PreviewOverlayContext, cur core.Item, kind string, idx, total int) []nsgocore.Node
	PreviewContainerStyle(cx *nsgocore.Scope, colors ui.Colors) nsgocore.Style
	SettingsOptions(host *Host) (narrow func() bool, hideHeading bool)
}

func layoutFor(host *Host) uiLayout {
	if host != nil && host.IsMobile() {
		return mobileLayout{}
	}
	return desktopLayout{}
}

func previewBaseNavActions(cx *nsgocore.Scope, ws *Workspace, tr *i18n.Bundle, idx, total int) []nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return []nsgocore.Node{
		appui.IconButton(appui.IconButtonSpec{TestID: "preview-prev", Icon: icons.ChevronLeft, Label: tr.T("preview.previous"), IconSize: 16, OnPress: func() { ws.StepPreview(-1) }}),
		appui.Text(fmt.Sprintf("%d / %d", idx+1, total), 12, ui.Medium, colors.Muted),
		appui.IconButton(appui.IconButtonSpec{TestID: "preview-next", Icon: icons.ChevronRight, Label: tr.T("preview.next"), IconSize: 16, OnPress: func() { ws.StepPreview(1) }}),
	}
}

func appendPreviewOverlayAndCloseActions(cx *nsgocore.Scope, ws *Workspace, tr *i18n.Bundle, overlayCtx PreviewOverlayContext, actions []nsgocore.Node) []nsgocore.Node {
	for _, ov := range ws.PreviewOverlays() {
		if ov.Visible(overlayCtx) {
			if btn := ov.HeaderButton(cx, overlayCtx); btn != nil {
				actions = append(actions, btn)
			}
		}
	}
	return append(actions,
		appui.IconButton(appui.IconButtonSpec{TestID: "preview-close", Icon: icons.X, Label: tr.T("common.close"), IconSize: 16, OnPress: ws.ClosePreview}),
	)
}
