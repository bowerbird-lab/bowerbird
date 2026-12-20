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
		Title:          "Set up your library",
		URL:            "/#/setup",
		Width:          600,
		Height:         450,
		MinWidth:       600,
		MinHeight:      450,
		MaxWidth:       600,
		MaxHeight:      450,
		TitleBarHidden: true,
		TitleBarHeight: 32,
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
