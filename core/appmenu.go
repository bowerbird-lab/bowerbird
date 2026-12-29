package core

import (
	"fmt"
	"runtime"
)

// macOS registers the menu natively: the global menu bar is OS-styled and fully
// controllable, so the app draws nothing there. Windows and Linux render the
// model returned by GetAppMenu instead - a GTK menu bar cannot be hidden or
// restyled, and showing a native bar next to the ≡ button would duplicate it.

type AppMenuAction = string

const (
	AppMenuSettings          AppMenuAction = "settings"
	AppMenuLogs              AppMenuAction = "logs"
	AppMenuAbout             AppMenuAction = "about"
	AppMenuQuit              AppMenuAction = "quit"
	AppMenuCaptureArea       AppMenuAction = "capture-area"
	AppMenuCaptureFullscreen AppMenuAction = "capture-fullscreen"
	AppMenuCaptureWindow     AppMenuAction = "capture-window"
	AppMenuOpenMainWindow    AppMenuAction = "open-main-window"
	AppMenuNewWindow         AppMenuAction = "new-window"
	AppMenuToggleMainWindow  AppMenuAction = "toggle-main-window"
	AppMenuEnterLightweight  AppMenuAction = "enter-lightweight"
	AppMenuResourcePicker    AppMenuAction = "resource-picker"
)

const (
	AppMenuReload      AppMenuAction = "reload"
	AppMenuForceReload AppMenuAction = "force-reload"
	AppMenuFullscreen  AppMenuAction = "fullscreen"
	AppMenuDevTools    AppMenuAction = "devtools"

	AppMenuCloseWindow AppMenuAction = "close-window"
	AppMenuZoomIn      AppMenuAction = "zoom-in"
	AppMenuZoomOut     AppMenuAction = "zoom-out"
	AppMenuZoomReset   AppMenuAction = "zoom-reset"
)

const (
	AppMenuIconSettings          = "settings"
	AppMenuIconLogs              = "logs"
	AppMenuIconAbout             = "about"
	AppMenuIconReload            = "reload"
	AppMenuIconFullscreen        = "fullscreen"
	AppMenuIconDevTools          = "devtools"
	AppMenuIconQuit              = "quit"
	AppMenuIconCaptureArea       = "capture-area"
	AppMenuIconCaptureFullscreen = "capture-fullscreen"
	AppMenuIconCaptureWindow     = "capture-window"
)

type AppMenuItem struct {
	Action      string `json:"action"`
	Title       string `json:"title"`
	LabelKey    string `json:"labelKey"`
	Icon        string `json:"icon"`
	Shortcut    string `json:"shortcut"`
	Separator   bool   `json:"separator,omitempty"`
	Destructive bool   `json:"destructive,omitempty"`
}

func isDarwin() bool {
	return runtime.GOOS == "darwin"
}

func shortcutIDForAppMenu(action string) string {
	switch action {
	case AppMenuCaptureArea:
		return ShortcutCaptureArea
	case AppMenuCaptureFullscreen:
		return ShortcutCaptureFullscreen
	case AppMenuCaptureWindow:
		return ShortcutCaptureWindow
	case AppMenuToggleMainWindow, AppMenuOpenMainWindow:
		return ShortcutToggleMainWindow
	case AppMenuNewWindow:
		return ShortcutNewWindow
	case AppMenuSettings:
		return ShortcutOpenSettings
	case AppMenuLogs:
		return ShortcutLogs
	case AppMenuReload:
		return ShortcutReload
	case AppMenuForceReload:
		return ShortcutForceReload
	case AppMenuCloseWindow:
		return ShortcutCloseWindow
	case AppMenuZoomIn:
		return ShortcutZoomIn
	case AppMenuZoomOut:
		return ShortcutZoomOut
	case AppMenuZoomReset:
		return ShortcutZoomReset
	case AppMenuFullscreen:
		return ShortcutFullscreen
	case AppMenuDevTools:
		return ShortcutDevTools
	case AppMenuQuit:
		return ShortcutQuit
	}
	return ""
}

func (s *Service) ShortcutAccelerator(action string) string {
	id := shortcutIDForAppMenu(action)
	if id == "" {
		return ""
	}
	if s != nil && s.mgr != nil {
		return s.mgr.GetShortcutSettings().Accelerator(id)
	}
	return DefaultShortcutSettings().Accelerator(id)
}

func appMenuShortcutLabelFromSettings(action string, settings ShortcutSettings) string {
	id := shortcutIDForAppMenu(action)
	if id == "" {
		return ""
	}
	return AcceleratorDisplay(settings.Accelerator(id))
}

func appMenuAccelerator(action string) string {
	id := shortcutIDForAppMenu(action)
	if id == "" {
		return ""
	}
	return DefaultShortcutSettings().Accelerator(id)
}

func appMenuAcceleratorFromSettings(action string, settings ShortcutSettings) string {
	id := shortcutIDForAppMenu(action)
	if id == "" {
		return ""
	}
	return settings.Accelerator(id)
}

func AppMenuModel() []AppMenuItem {
	return AppMenuModelWithSettings(DefaultShortcutSettings())
}

func AppMenuModelWithSettings(settings ShortcutSettings) []AppMenuItem {
	item := func(action, title, labelKey, icon string, destructive bool) AppMenuItem {
		return AppMenuItem{
			Action:      action,
			Title:       title,
			LabelKey:    labelKey,
			Icon:        icon,
			Shortcut:    appMenuShortcutLabelFromSettings(action, settings),
			Destructive: destructive,
		}
	}

	return []AppMenuItem{
		item(AppMenuCaptureArea, "Area Capture", "appMenu.captureArea", AppMenuIconCaptureArea, false),
		item(AppMenuCaptureFullscreen, "Fullscreen Capture", "appMenu.captureFullscreen", AppMenuIconCaptureFullscreen, false),
		item(AppMenuCaptureWindow, "Window Capture", "appMenu.captureWindow", AppMenuIconCaptureWindow, false),

		{Separator: true},

		item(AppMenuSettings, "Settings…", "appMenu.settings", AppMenuIconSettings, false),
		item(AppMenuLogs, "Logs…", "appMenu.logs", AppMenuIconLogs, false),
		item(AppMenuAbout, "About Bowerbird", "appMenu.about", AppMenuIconAbout, false),

		{Separator: true},

		item(AppMenuReload, "Reload", "appMenu.reload", AppMenuIconReload, false),
		item(AppMenuFullscreen, "Toggle Full Screen", "appMenu.fullscreen", AppMenuIconFullscreen, false),
		item(AppMenuDevTools, "Developer Tools", "appMenu.devtools", AppMenuIconDevTools, false),

		{Separator: true},

		item(AppMenuQuit, "Quit Bowerbird", "appMenu.quit", AppMenuIconQuit, true),
	}
}

func (s *Service) GetAppMenu() []AppMenuItem {
	if s != nil && s.mgr != nil {
		return AppMenuModelWithSettings(s.mgr.GetShortcutSettings())
	}
	return AppMenuModel()
}

func (s *Service) InvokeAppMenu(action string) error {
	switch action {
	case AppMenuCaptureArea:
		_, err := s.CaptureArea()
		return err
	case AppMenuCaptureFullscreen:
		_, err := s.CaptureFullscreen()
		return err
	case AppMenuCaptureWindow:
		_, err := s.CaptureWindow()
		return err
	case AppMenuOpenMainWindow:
		if h := s.getHost(); h != nil {
			h.OpenMainWindow()
		}
		return nil
	case AppMenuNewWindow:
		if h := s.getHost(); h != nil {
			h.OpenNewMainWindow("")
		}
		return nil
	case AppMenuToggleMainWindow:
		if h := s.getHost(); h != nil {
			h.ToggleMainWindow()
		}
		return nil
	case AppMenuEnterLightweight:
		s.EnterLightweightMode()
		return nil
	case AppMenuResourcePicker:
		if opener, ok := s.getHost().(resourcePickerOpener); ok && opener != nil {
			opener.OpenResourcePicker()
		}
		return nil
	case AppMenuSettings:
		return s.OpenSettingsWindow()

	case AppMenuLogs:
		return s.OpenLogsWindow()

	case AppMenuAbout:
		if h := s.getHost(); h != nil {
			h.ShowAbout()
		}
		return nil
	case AppMenuQuit:
		if h := s.getHost(); h != nil {
			h.Quit()
		}
		return nil
	}

	return fmt.Errorf("core: unknown application menu action %q", action)
}

type TrayMenuItem struct {
	Label       string
	Action      string
	Accelerator string
	Separator   bool
}

func TrayMenuModel(appName string, isZh bool) []TrayMenuItem {
	return TrayMenuModelWithSettings(appName, isZh, DefaultShortcutSettings())
}

func TrayMenuModelWithSettings(appName string, isZh bool, settings ShortcutSettings) []TrayMenuItem {
	areaTitle := "Area Capture"
	fullscreenTitle := "Fullscreen Capture"
	windowTitle := "Window Capture"
	showTitle := "Show Main Window"
	newWinTitle := "New Window"
	pickerTitle := "Resource Picker"
	settingsTitle := "Settings…"
	liteTitle := "Enter Lightweight Mode"
	quitTitle := "Quit " + appName

	if isZh {
		areaTitle = "区域截图"
		fullscreenTitle = "全屏截图"
		windowTitle = "窗口截图"
		showTitle = "显示主窗口"
		newWinTitle = "新建窗口"
		pickerTitle = "从资源库添加"
		settingsTitle = "偏好设置…"
		liteTitle = "立即进入轻量模式"
		quitTitle = "退出 " + appName
	}

	return []TrayMenuItem{
		{Label: areaTitle, Action: AppMenuCaptureArea, Accelerator: appMenuAcceleratorFromSettings(AppMenuCaptureArea, settings)},
		{Label: windowTitle, Action: AppMenuCaptureWindow, Accelerator: appMenuAcceleratorFromSettings(AppMenuCaptureWindow, settings)},
		{Label: fullscreenTitle, Action: AppMenuCaptureFullscreen, Accelerator: appMenuAcceleratorFromSettings(AppMenuCaptureFullscreen, settings)},
		{Separator: true},
		{Label: showTitle, Action: AppMenuOpenMainWindow, Accelerator: appMenuAcceleratorFromSettings(AppMenuToggleMainWindow, settings)},
		{Label: newWinTitle, Action: AppMenuNewWindow, Accelerator: settings.Accelerator(ShortcutNewWindow)},
		{Label: pickerTitle, Action: AppMenuResourcePicker},
		{Label: settingsTitle, Action: AppMenuSettings, Accelerator: appMenuAcceleratorFromSettings(AppMenuSettings, settings)},
		{Label: liteTitle, Action: AppMenuEnterLightweight},
		{Separator: true},
		{Label: quitTitle, Action: AppMenuQuit, Accelerator: appMenuAcceleratorFromSettings(AppMenuQuit, settings)},
	}
}

type resourcePickerOpener interface {
	OpenResourcePicker()
}
