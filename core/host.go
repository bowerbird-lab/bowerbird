package core

import "bowerbird/pkg/mcpserver"

type WorkspaceStateProvider interface {
	ListWindows() ([]mcpserver.WindowInfo, error)
	GetWorkspaceContext(includeItems bool) (*mcpserver.WorkspaceContext, error)
	GetWindowContext(windowKey string, includeItems bool) (*mcpserver.WorkspaceContext, error)
	SetWorkspaceView(update mcpserver.WorkspaceViewUpdate) (*mcpserver.WorkspaceContext, error)
	GetCanvasState(windowKey string) (*mcpserver.CanvasState, error)
	RefreshActiveCanvas(canvasID string)
}

type WindowSpec struct {
	Name            string
	Title           string
	URL             string
	Width           int
	Height          int
	MinWidth        int
	MinHeight       int
	MaxWidth        int
	MaxHeight       int
	BackgroundColor string
	TitleBarHidden  bool
	TitleBarHeight  int
}

type Host interface {
	Emit(name string, payload any)

	OpenWindow(spec WindowSpec) error
	FocusWindow(name string) bool
	CloseWindow(name string)
	FocusMainWindow()
	ToggleMainWindow()
	CloseMainWindow()
	OpenMainWindow()
	OpenNewMainWindow(libraryPath string)

	OpenDirectory(title string) (string, error)

	ShowAbout()
	Quit()

	RunOnMain(fn func())
	NativeWindowHandle() uintptr

	WriteFilesToClipboard(paths []string) error
	WriteTextToClipboard(text string) error

	ApplyTheme(theme string)

	ApplyVibrancy(enabled bool)

	EnterLightweightMode()
	CancelLightweightIdle()
}

func AttachHost(s *Service, h Host) {
	if s != nil {
		s.host = h
		if s.mgr != nil {
			s.mgr.SetHost(h)
		}
		if s.rootMgr != nil && s.rootMgr != s.mgr {
			s.rootMgr.SetHost(h)
		}
	}
}

func AttachManager(s *Service, m *LibraryManager) {
	if s != nil {
		s.mgr = m
		if s.rootMgr == nil {
			s.rootMgr = m
		}
	}
}
