package core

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
