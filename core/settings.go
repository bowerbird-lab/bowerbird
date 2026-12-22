package core

import "errors"

const (
	ThemeDark   = "dark"
	ThemeLight  = "light"
	ThemeSystem = "system"
)

const settingsWindowName = "settings"

const ThemeChangedEvent = "theme-changed"

const LanguageChangedEvent = "language-changed"

const (
	ImportModeCopy = "copy"
	ImportModeMove = "move"
)

const ImportModeChangedEvent = "import-mode-changed"

func isValidImportMode(mode string) bool {
	switch mode {
	case ImportModeCopy, ImportModeMove:
		return true
	default:
		return false
	}
}

func isValidLanguage(lang string) bool {
	switch lang {
	case "system", "en", "zh", "zh-CN":
		return true
	default:
		return false
	}
}
func isValidTheme(theme string) bool {
	switch theme {
	case ThemeDark, ThemeLight, ThemeSystem:
		return true
	default:
		return false
	}
}

func (s *Service) GetTheme() string {
	if s.mgr == nil || s.mgr.userData == nil {
		return ""
	}
	theme := s.mgr.userData.GetTheme()
	if !isValidTheme(theme) {
		return ""
	}
	return theme
}

func (s *Service) SetTheme(theme string) error {
	if !isValidTheme(theme) {
		return NewAppError(ErrCodeInvalidTheme, "invalid theme: "+theme)
	}

	if s.mgr != nil && s.mgr.userData != nil {
		if err := s.mgr.userData.SetTheme(theme); err != nil {
			return WrapAppError(ErrCodeInvalidTheme, err)
		}
	}

	if h := s.getHost(); h != nil {
		h.ApplyTheme(theme)
	}

	s.emit(ThemeChangedEvent, theme)
	return nil
}

func (s *Service) GetLanguage() string {
	if s.mgr == nil || s.mgr.userData == nil {
		return ""
	}
	lang := s.mgr.userData.GetLanguage()
	if !isValidLanguage(lang) {
		return ""
	}
	return lang
}

func (s *Service) SetLanguage(language string) error {
	if !isValidLanguage(language) {
		return NewAppError(ErrCodeInvalidLanguage, "invalid language: "+language)
	}

	if s.mgr != nil && s.mgr.userData != nil {
		if err := s.mgr.userData.SetLanguage(language); err != nil {
			return WrapAppError(ErrCodeInvalidLanguage, err)
		}
	}

	s.emit(LanguageChangedEvent, language)
	return nil
}

func (s *Service) GetImportMode() string {
	if s.mgr == nil || s.mgr.userData == nil {
		return ImportModeCopy
	}
	mode := s.mgr.userData.GetImportMode()
	if !isValidImportMode(mode) {
		return ImportModeCopy
	}
	return mode
}

func (s *Service) SetImportMode(mode string) error {
	if !isValidImportMode(mode) {
		return NewAppError(ErrCodeInvalidImportMode, "invalid import mode: "+mode)
	}
	if s.mgr != nil && s.mgr.userData != nil {
		if err := s.mgr.userData.SetImportMode(mode); err != nil {
			return WrapAppError(ErrCodeInvalidImportMode, err)
		}
	}
	s.emit(ImportModeChangedEvent, mode)
	return nil
}

const LightweightModeChangedEvent = "lightweight-mode-changed"

const RestoreLastWindowsChangedEvent = "restore-last-windows-changed"

const VibrancyChangedEvent = "vibrancy-changed"

func (s *Service) GetVibrancyEnabled() bool {
	if s.mgr == nil || s.mgr.userData == nil {
		return false
	}
	return s.mgr.userData.GetVibrancyEnabled()
}

func (s *Service) SetVibrancyEnabled(enabled bool) error {
	if s.mgr != nil && s.mgr.userData != nil {
		if err := s.mgr.userData.SetVibrancyEnabled(enabled); err != nil {
			return err
		}
	}
	if h := s.getHost(); h != nil {
		h.ApplyVibrancy(enabled)
	}
	s.emit(VibrancyChangedEvent, enabled)
	return nil
}

func (s *Service) GetLightweightModeEnabled() bool {
	if s.mgr == nil || s.mgr.userData == nil {
		return false
	}
	return s.mgr.userData.GetLightweightModeEnabled()
}

func (s *Service) SetLightweightModeEnabled(enabled bool) error {
	if s.mgr != nil && s.mgr.userData != nil {
		if err := s.mgr.userData.SetLightweightModeEnabled(enabled); err != nil {
			return err
		}
	}
	if !enabled {
		if h := s.getHost(); h != nil {
			h.CancelLightweightIdle()
		}
	}
	s.emit(LightweightModeChangedEvent, enabled)
	return nil
}

func (s *Service) GetRestoreLastWindows() bool {
	if s.mgr == nil || s.mgr.userData == nil {
		return false
	}
	return s.mgr.userData.GetRestoreLastWindows()
}

func (s *Service) SetRestoreLastWindows(enabled bool) error {
	if s.mgr != nil && s.mgr.userData != nil {
		if err := s.mgr.userData.SetRestoreLastWindows(enabled); err != nil {
			return err
		}
	}
	s.emit(RestoreLastWindowsChangedEvent, enabled)
	return nil
}

func (s *Service) EnterLightweightMode() {
	if h := s.getHost(); h != nil {
		h.EnterLightweightMode()
	}
}

func (s *Service) OpenSettingsWindow() error {
	host := s.getHost()
	if host == nil {
		return ErrAppNotInitialized
	}

	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	return host.OpenWindow(WindowSpec{
		Name:           settingsWindowName,
		Title:          "Settings",
		URL:            "/#/settings",
		Width:          860,
		Height:         660,
		MinWidth:       800,
		MinHeight:      650,
		TitleBarHidden: true,
		TitleBarHeight: 52,
	})
}

func OpenSettingsWindowWithHost(host Host) error {
	if host == nil {
		return errors.New("application not initialized")
	}
	return host.OpenWindow(WindowSpec{
		Name:           settingsWindowName,
		Title:          "Settings",
		URL:            "/#/settings",
		Width:          860,
		Height:         660,
		MinWidth:       800,
		MinHeight:      650,
		TitleBarHidden: true,
		TitleBarHeight: 52,
	})
}
