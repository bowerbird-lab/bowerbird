package core

import (
	"errors"
	"sync"
)

const setupWindowName = "setup"

const (
	LibraryOpenedEvent = "library-opened"
	LibraryClosedEvent = "library-closed"
)

var setupWindowMu sync.Mutex

func (s *Service) OpenSetupWindow() error {
	host := s.getHost()
	if host == nil {
		return errors.New("application not initialized")
	}

	setupWindowMu.Lock()
	defer setupWindowMu.Unlock()

	return host.OpenWindow(WindowSpec{
		Name:           setupWindowName,
		Title:          "Bowerbird",
		URL:            "/#/setup",
		Width:          980,
		Height:         640,
		MinWidth:       980,
		MinHeight:      640,
		MaxWidth:       980,
		MaxHeight:      640,
		TitleBarHidden: true,
		TitleBarHeight: 36,
	})
}

func (s *Service) CloseSetupWindow() error {
	host := s.getHost()
	if host == nil {
		return nil
	}

	setupWindowMu.Lock()
	defer setupWindowMu.Unlock()

	host.CloseWindow(setupWindowName)
	return nil
}
