package nsapp

import (
	"fmt"
	"log"
	"mime"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/internal/plugin"
	"bowerbird/pkg/connect"
	"bowerbird/pkg/ingest"
	"bowerbird/pkg/mobile"
	"bowerbird/pkg/thumb"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// HostAssets holds embedded icons passed from cmd/bowerbird.
type HostAssets struct {
	TrayIcon []byte
	AppIcon  []byte
}

// Host implements core.Host on top of NSGo desktop APIs and manages shared
// reactive state across all open Bowerbird desktop windows.
type Host struct {
	app         *nsgocore.Scope
	mgr         *core.LibraryManager
	svc         *core.Service
	pluginHost  *plugin.Host
	syncLoad    bool
	assets      HostAssets
	userDataDir string
	themes      *ThemeCatalog
	peerEnv     connect.Env
	peerStore   *connect.PeerStore

	prefs      *nsgocore.Signal[Prefs]
	themeVer   *nsgocore.Signal[int]
	vibrancy   *nsgocore.Signal[bool]
	appearance *nsgocore.Signal[nsgocore.Appearance]
	langVer    *nsgocore.Signal[int]
	pluginVer  *nsgocore.Signal[int]

	engineGID    atomic.Uint64
	quitting     atomic.Bool
	nextExtraSeq atomic.Int64

	mu             sync.RWMutex
	mainWin        *desktop.Window
	mainWS         *Workspace
	keyedWins      map[string]*desktop.Window
	winScopes      map[string]*nsgocore.Scope
	tray           *desktop.Tray
	hotkeys        []*desktop.HotKey
	listeners        map[uint64]func(name string, payload any)
	nextListenerID   uint64
	liteTimer        *time.Timer
	prefsCache       Prefs
	prefsSaveTimer   *time.Timer
	prefsSavePending bool
	pluginSVGMu      sync.RWMutex
	pluginSVGCache   map[string]*nsgocore.SVG
}

// NewHost builds the production desktop core.Host attached to the NSGo app scope.
func NewHost(app *nsgocore.Scope, mgr *core.LibraryManager, svc *core.Service, assets HostAssets) *Host {
	userDataDir := core.UserDataDir()
	h := newHostBase(mgr, svc, userDataDir, assets, false)
	h.app = app
	ph := plugin.NewHost(filepath.Join(userDataDir, "plugins"))
	if cwd, err := os.Getwd(); err == nil {
		localPlugins := filepath.Join(cwd, "plugins")
		if info, statErr := os.Stat(localPlugins); statErr == nil && info.IsDir() {
			ph.SetLocalDirs(localPlugins)
		}
	}
	ph.RegisterBuiltin(plugin.OfficialManifests()...)
	h.pluginHost = ph
	h.SyncPlugins()
	h.Subscribe(func(name string, _ any) {
		if name == "plugin:changed" {
			h.SyncPlugins()
		}
	})
	if app != nil {
		h.engineGID.Store(currentGID())
		h.peerEnv = mobile.ConfigureHostEnv(app, connect.HostEnv(app))
		h.BindScope(app)
	}
	return h
}

// isMobileRuntime reports whether the process is running on Android or iOS.
func isMobileRuntime() bool {
	return runtime.GOOS == "android" || runtime.GOOS == "ios"
}

// IsMobile reports whether the host is running on a mobile platform.
func (h *Host) IsMobile() bool {
	return isMobileRuntime() || (h != nil && h.peerEnv.HasHost)
}

// PeerEnv returns the platform capabilities (discovery, scanner, secure store, share intake).
func (h *Host) PeerEnv() connect.Env {
	if h == nil {
		return connect.Env{}
	}
	return h.peerEnv
}

// PeerStore returns the persisted multi-peer connection store.
func (h *Host) PeerStore() *connect.PeerStore {
	if h == nil {
		return nil
	}
	return h.peerStore
}

// NewTestHost creates a Host suitable for headless nsgotest suites without an OS
// desktop window loop (uses synchronous workspace loading for determinism).
func NewTestHost(svc *core.Service, userDataDir string) *Host {
	var mgr *core.LibraryManager
	if svc != nil {
		if active, err := svc.GetActiveLibrary(); err == nil && active != nil {
			_ = active
		}
	}
	if userDataDir == "" {
		userDataDir = core.UserDataDir()
	}
	h := newHostBase(mgr, svc, userDataDir, HostAssets{}, true)
	ph := plugin.NewHost(filepath.Join(userDataDir, "plugins"))
	ph.RegisterBuiltin(plugin.OfficialManifests()...)
	h.pluginHost = ph
	h.SyncPlugins()
	h.Subscribe(func(name string, _ any) {
		if name == "plugin:changed" {
			h.SyncPlugins()
		}
	})
	return h
}

// PluginVersion returns the reactive plugin state version so views (Inspector,
// Preview, Settings) re-render immediately when plugins are enabled or disabled.
func (h *Host) PluginVersion() int {
	if h == nil || h.pluginVer == nil {
		return 0
	}
	return h.pluginVer.Get()
}

// BumpPluginVersion invalidates reactive plugin views on the engine goroutine.
func (h *Host) BumpPluginVersion() {
	if h == nil {
		return
	}
	h.Post(func() {
		if h.pluginVer != nil {
			h.pluginVer.Set(h.pluginVer.Get() + 1)
		}
	})
}

// SyncPlugins reconciles pluginHost with core.PluginManager's installed.json,
// closes open windows for any newly disabled plugins, and bumps pluginVer.
func (h *Host) SyncPlugins() {
	if h == nil || h.pluginHost == nil {
		return
	}
	h.pluginHost.Scan()
	if h.svc != nil {
		if installed, err := h.svc.ListInstalledPlugins(); err == nil {
			states := make(map[string]bool, len(installed))
			for _, p := range installed {
				states[p.ID] = p.Enabled
			}
			h.pluginHost.SyncEnabledStates(states)
		}
	}
	h.closeDisabledPluginWindows()
	h.BumpPluginVersion()
}

func (h *Host) closeDisabledPluginWindows() {
	if h == nil || h.pluginHost == nil {
		return
	}
	h.mu.Lock()
	var toClose []*desktop.Window
	for k, w := range h.keyedWins {
		rest, ok := strings.CutPrefix(k, "plugin:")
		if !ok {
			continue
		}
		pluginID, _, hasSep := strings.Cut(rest, ":")
		if !hasSep || pluginID == "" {
			continue
		}
		if h.pluginHost.IsEnabled(pluginID) {
			continue
		}
		if w != nil && !w.Closed() {
			toClose = append(toClose, w)
		}
		delete(h.keyedWins, k)
		delete(h.winScopes, k)
	}
	h.mu.Unlock()
	if len(toClose) == 0 {
		return
	}
	h.RunOnMain(func() {
		for _, w := range toClose {
			if w != nil && !w.Closed() {
				w.Close()
			}
		}
	})
}

// NativeFeature reports whether the native preview or feature plugin with id
// is enabled. When no plugin host is attached it defaults to enabled.
func (h *Host) NativeFeature(id string) bool {
	return h == nil || h.pluginHost == nil || h.pluginHost.IsEnabled(id)
}

// MatchPreviewWebView returns the highest-priority enabled WebView preview
// plugin matching item, or nil when native rendering should handle it.
func (h *Host) MatchPreviewWebView(item core.Item) *plugin.Plugin {
	if h == nil || h.pluginHost == nil {
		return nil
	}
	pl := h.pluginHost.MatchPreviewWebView(item.Extension, item.MimeType)
	if pl == nil || pl.Dir == "" {
		return nil
	}
	native := strings.ToLower(strings.TrimSpace(pl.Manifest.Native))
	if native != "" && native != "webview" {
		return nil
	}
	return pl
}

// ResolveFileIcon resolves the FileIconStyle for a file extension and media kind,
// checking enabled plugin formatIcons overrides before falling back to defaults.
func (h *Host) ResolveFileIcon(ext, mediaKind string) thumb.FileIconStyle {
	style := thumb.DefaultFileIconStyle(ext, mediaKind)
	if h == nil || h.pluginHost == nil {
		return style
	}
	normExt := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), "."))
	mimeType := ""
	if normExt != "" {
		mimeType = mime.TypeByExtension("." + normExt)
	}
	cfg, pluginDir, ok := h.pluginHost.MatchFormatIcon(normExt, mimeType)
	if !ok {
		return style
	}
	if cfg.Color != "" {
		if parsed, err := nsgocore.ParseColor(cfg.Color); err == nil {
			style.Color = parsed
		}
	}
	if cfg.Icon != "" {
		if strings.HasSuffix(strings.ToLower(cfg.Icon), ".svg") || strings.Contains(cfg.Icon, "/") {
			if svg := h.loadPluginSVG(pluginDir, cfg.Icon); svg != nil {
				style.Icon = func() *nsgocore.SVG { return svg }
			}
		} else if svg := icons.Load(cfg.Icon); svg != nil {
			style.Icon = func() *nsgocore.SVG { return svg }
		}
	}
	return style
}

func (h *Host) loadPluginSVG(pluginDir, relPath string) *nsgocore.SVG {
	if h == nil || pluginDir == "" || relPath == "" {
		return nil
	}
	cleanRel, err := core.CleanRelativePluginPath(relPath)
	if err != nil {
		return nil
	}
	fullPath := filepath.Join(pluginDir, filepath.FromSlash(cleanRel))
	h.pluginSVGMu.RLock()
	if h.pluginSVGCache != nil {
		if cached, ok := h.pluginSVGCache[fullPath]; ok {
			h.pluginSVGMu.RUnlock()
			return cached
		}
	}
	h.pluginSVGMu.RUnlock()

	data, err := os.ReadFile(fullPath)
	if err != nil {
		return nil
	}
	parsed, err := nsgocore.ParseSVG(data)
	if err != nil {
		return nil
	}
	h.pluginSVGMu.Lock()
	if h.pluginSVGCache == nil {
		h.pluginSVGCache = map[string]*nsgocore.SVG{}
	}
	h.pluginSVGCache[fullPath] = parsed
	h.pluginSVGMu.Unlock()
	return parsed
}

func newHostBase(mgr *core.LibraryManager, svc *core.Service, userDataDir string, assets HostAssets, syncLoad bool) *Host {
	prefs := LoadPrefs(userDataDir)
	pStore, _ := connect.NewPeerStore(filepath.Join(userDataDir, "peers.json"))
	return &Host{
		mgr:         mgr,
		svc:         svc,
		syncLoad:    syncLoad,
		assets:      assets,
		userDataDir: userDataDir,
		themes:      LoadThemeCatalog(userDataDir),
		peerStore:   pStore,
		prefsCache:  prefs,
		keyedWins:   make(map[string]*desktop.Window),
		winScopes:   make(map[string]*nsgocore.Scope),
		listeners:   make(map[uint64]func(name string, payload any)),
	}
}

// Post dispatches fn onto the NSGo engine goroutine, or runs it inline in
// synchronous test mode / when already on the engine goroutine.
func (h *Host) Post(fn func()) {
	if fn == nil {
		return
	}
	if h == nil || h.app == nil || h.syncLoad || h.onEngineGoroutine() {
		fn()
		return
	}
	h.app.Post(fn)
}

// BindScope initializes shared reactive signals on cx if not already bound.
func (h *Host) BindScope(cx *nsgocore.Scope) {
	if cx == nil || h.prefs != nil {
		return
	}
	h.engineGID.Store(currentGID())
	h.prefs = nsgocore.NewSignalFunc(cx, h.prefsCache, nil)
	h.themeVer = nsgocore.NewSignal(cx, 1)
	vibrancyOn := false
	if h.svc != nil {
		vibrancyOn = h.svc.GetVibrancyEnabled()
	} else {
		vibrancyOn = h.prefsCache.VibrancySidebar
	}
	h.vibrancy = nsgocore.NewSignal(cx, vibrancyOn)
	h.appearance = nsgocore.NewSignal(cx, h.resolveInitialAppearance())
	h.langVer = nsgocore.NewSignal(cx, 1)
	h.pluginVer = nsgocore.NewSignal(cx, 1)
}

func (h *Host) resolveInitialAppearance() nsgocore.Appearance {
	if h.svc == nil {
		return nsgocore.AppearanceSystem
	}
	return toNSGoAppearance(h.svc.GetTheme())
}

// Start configures application lifetime, menus, tray, URL/file handlers,
// global hotkeys and opens the initial main window.
func (h *Host) Start() {
	if h.app == nil {
		return
	}
	if isMobileRuntime() {
		// On mobile, the PeerServer defaults to off unless explicitly enabled
		// by the user, and UI renders directly into the single mobile surface.
		h.Subscribe(func(name string, _ any) {
			if name == core.LanguageChangedEvent && h.langVer != nil {
				h.langVer.Set(h.langVer.Get() + 1)
			}
		})
		h.app.OnHostEvent("openUrl", func(data any) {
			if raw, ok := data.(string); ok {
				h.handleProtocolURL(raw)
			}
		})
		ws := h.ensureMainWorkspace()
		h.app.SetMainView(h.wrapWindow("main", MainView(h, ws)))
		return
	}
	desktop.SetShutdownMode(h.app, desktop.ShutdownOnExplicit)
	desktop.OnReopen(h.app, func() { h.FocusMainWindow() })
	desktop.OnQuitRequest(h.app, func(*desktop.QuitRequest) {
		h.quitting.Store(true)
		h.flushPrefsSave()
	})
	desktop.OnOpenLinks(h.app, func(links []string) {
		for _, raw := range links {
			h.handleProtocolURL(raw)
		}
	})
	desktop.OnOpenFiles(h.app, func(paths []string) {
		if len(paths) == 0 || h.svc == nil {
			return
		}
		go func() {
			if _, err := IngestPathsWithPluginHost(h.svc, h.pluginHost, paths, ingest.RootDestination()); err != nil {
				log.Printf("[NSGo] import open files error: %v", err)
				return
			}
			h.Emit("library-updated", nil)
		}()
	})

	h.setupTray()
	h.syncGlobalHotKeys()
	h.Subscribe(func(name string, _ any) {
		switch name {
		case core.ShortcutsChangedEvent:
			h.syncGlobalHotKeys()
			h.refreshMenuAndTray()
		case core.LanguageChangedEvent:
			if h.langVer != nil {
				h.langVer.Set(h.langVer.Get() + 1)
			}
			h.refreshMenuAndTray()
		}
	})

	h.OpenMainWindow()
}

// Translator returns an i18n bundle configured for the persisted language.
func (h *Host) Translator() *i18n.Bundle {
	lang := "system"
	if h.svc != nil {
		if saved := h.svc.GetLanguage(); saved != "" {
			lang = saved
		}
	}
	return i18n.New(lang)
}

// PrefsSnapshot returns the current appearance/layout preferences.
func (h *Host) PrefsSnapshot() Prefs {
	if h.prefs != nil && h.onEngineGoroutine() {
		return h.prefs.Get()
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.prefsCache
}

// UIStyle returns the unified component UI style configured in host preferences.
func (h *Host) UIStyle() appui.UIStyle {
	if h != nil && h.PrefsSnapshot().UIStyleMode == UIStyleNative {
		return appui.UIStyleNative
	}
	return appui.UIStyleDefault
}

// MotionMode returns the appearance motion preference configured in host preferences.
func (h *Host) MotionMode() appui.MotionMode {
	if h == nil {
		return appui.MotionDefault
	}
	return appui.MotionMode(h.PrefsSnapshot().MotionMode)
}

const prefsSaveDebounce = 250 * time.Millisecond

func themePrefsChanged(a, b Prefs) bool {
	return a.LightTheme != b.LightTheme ||
		a.DarkTheme != b.DarkTheme ||
		a.SystemAccent != b.SystemAccent ||
		a.UIStyleMode != b.UIStyleMode ||
		a.ExperimentalInsetUI != b.ExperimentalInsetUI ||
		a.ShellLayout != b.ShellLayout
}

func (h *Host) schedulePrefsSave() {
	if h.userDataDir == "" {
		return
	}
	h.mu.Lock()
	h.prefsSavePending = true
	if h.prefsSaveTimer != nil {
		h.prefsSaveTimer.Stop()
	}
	h.prefsSaveTimer = time.AfterFunc(prefsSaveDebounce, func() {
		h.flushPrefsSave()
	})
	h.mu.Unlock()
}

func (h *Host) flushPrefsSave() {
	h.mu.Lock()
	if h.prefsSaveTimer != nil {
		h.prefsSaveTimer.Stop()
		h.prefsSaveTimer = nil
	}
	if !h.prefsSavePending {
		h.mu.Unlock()
		return
	}
	h.prefsSavePending = false
	cur := h.prefsCache
	dir := h.userDataDir
	h.mu.Unlock()
	if err := SavePrefs(dir, cur); err != nil {
		log.Printf("[NSGo] save prefs failed: %v", err)
	}
}

// UpdatePrefs atomically updates Prefs, saves native-ui.json, and bumps
// theme version when visual tokens change.
func (h *Host) UpdatePrefs(fn func(*Prefs)) {
	apply := func() {
		prev := h.prefsCache
		if h.prefs != nil {
			prev = h.prefs.Get()
		}
		cur := prev
		fn(&cur)
		cur = NormalizePrefs(cur)
		if reflect.DeepEqual(prev, cur) {
			return
		}
		h.mu.Lock()
		h.prefsCache = cur
		h.mu.Unlock()
		if h.prefs != nil {
			h.prefs.Set(cur)
		}
		if h.app == nil {
			if err := SavePrefs(h.userDataDir, cur); err != nil {
				log.Printf("[NSGo] save prefs failed: %v", err)
			}
		} else {
			h.schedulePrefsSave()
		}
		if h.themeVer != nil && themePrefsChanged(prev, cur) {
			h.themeVer.Set(h.themeVer.Get() + 1)
		}
	}
	if h.app != nil && !h.onEngineGoroutine() {
		h.app.Post(apply)
		return
	}
	apply()
}

func windowSupportsMaterial(key string) bool {
	return key == "main" || strings.HasPrefix(key, "main-") || key == "settings"
}

func (h *Host) windowMaterialFor(key string) desktop.WindowMaterial {
	if h == nil || !windowSupportsMaterial(key) {
		return desktop.WindowMaterialNone
	}
	if h.vibrancy != nil && h.vibrancy.Get() {
		return desktop.WindowMaterialSidebar
	}
	return desktop.WindowMaterialNone
}

func (h *Host) syncWindowMaterials() {
	if h == nil {
		return
	}
	type scopedWin struct {
		key string
		sc  *nsgocore.Scope
	}
	h.mu.RLock()
	wins := make([]scopedWin, 0, len(h.winScopes))
	for k, sc := range h.winScopes {
		wins = append(wins, scopedWin{key: k, sc: sc})
	}
	h.mu.RUnlock()
	for _, w := range wins {
		desktop.SetWindowMaterial(w.sc, h.windowMaterialFor(w.key))
	}
}

// ApplyThemeToScope applies the active theme and appearance signals to cx.
func (h *Host) ApplyThemeToScope(cx *nsgocore.Scope) {
	if cx == nil {
		return
	}
	h.BindScope(cx)
	_ = h.themeVer.Get()
	p := h.prefs.Get()
	var accent nsgocore.Color
	coreTheme := h.themes.Resolve(p.LightTheme, p.DarkTheme, accent)
	cx.SetTheme(coreTheme)
	cx.SetAppearance(h.appearance.Get())
}

// ThemesDir returns the user themes directory (<userDataDir>/themes).
func (h *Host) ThemesDir() string {
	if h == nil || h.svc == nil {
		return ""
	}
	dir := strings.TrimSpace(h.svc.GetUserDataDir())
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "themes")
}

// ReloadThemes reloads built-in and user themes from disk and refreshes all scopes.
func (h *Host) ReloadThemes() {
	if h == nil {
		return
	}
	userDataDir := ""
	if h.svc != nil {
		userDataDir = h.svc.GetUserDataDir()
	}
	h.themes = LoadThemeCatalog(userDataDir)
	if h.themeVer != nil {
		h.themeVer.Set(h.themeVer.Get() + 1)
	}
}

// OpenThemesFolder ensures the user themes directory exists and opens it in the file manager.
func (h *Host) OpenThemesFolder() error {
	if h == nil || h.svc == nil {
		return fmt.Errorf("service unavailable")
	}
	dir := h.ThemesDir()
	if dir == "" {
		return fmt.Errorf("themes directory unavailable")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return h.svc.OpenFolder(dir)
}

// SaveTheme persists a user theme JSON file to disk and reloads the theme catalog.
func (h *Host) SaveTheme(t *sharedtheme.Theme) error {
	if h == nil {
		return fmt.Errorf("host unavailable")
	}
	if err := sharedtheme.Save(h.ThemesDir(), t); err != nil {
		return err
	}
	h.ReloadThemes()
	return nil
}

// DuplicateTheme creates an editable copy of source in the user themes folder and reloads the catalog.
func (h *Host) DuplicateTheme(source *sharedtheme.Theme) (*sharedtheme.Theme, error) {
	if h == nil {
		return nil, fmt.Errorf("host unavailable")
	}
	if source == nil {
		return nil, fmt.Errorf("source theme is nil")
	}
	var existing map[string]*sharedtheme.Theme
	if h.themes != nil {
		existing = h.themes.ByID
	}
	cp := source.Clone()
	cp.ID = sharedtheme.NextCopyID(source.ID, existing)
	cp.Builtin = false
	if err := sharedtheme.Save(h.ThemesDir(), cp); err != nil {
		return nil, err
	}
	h.ReloadThemes()
	return cp, nil
}

// Subscribe registers an event listener invoked on the NSGo engine goroutine.
func (h *Host) Subscribe(fn func(name string, payload any)) func() {
	h.mu.Lock()
	h.nextListenerID++
	id := h.nextListenerID
	h.listeners[id] = fn
	h.mu.Unlock()
	return func() {
		h.mu.Lock()
		delete(h.listeners, id)
		h.mu.Unlock()
	}
}

// Emit implements core.Host.
func (h *Host) Emit(name string, payload any) {
	dispatch := func() {
		h.mu.RLock()
		fns := make([]func(string, any), 0, len(h.listeners))
		for _, fn := range h.listeners {
			fns = append(fns, fn)
		}
		h.mu.RUnlock()
		for _, fn := range fns {
			fn(name, payload)
		}
	}
	if h.app != nil && !h.onEngineGoroutine() {
		h.app.Post(dispatch)
		return
	}
	dispatch()
}

// OpenWindow implements core.Host.
func (h *Host) OpenWindow(spec core.WindowSpec) error {
	if h.IsMobile() {
		switch spec.Name {
		case "settings", "logs", "about":
			ws := h.ensureMainWorkspace()
			h.RunOnMain(func() {
				ws.CloseMobileSidebar()
				if ws.mobilePage != nil {
					ws.mobilePage.Set(spec.Name)
				}
			})
			return nil
		}
	}
	if h.app == nil {
		return nil
	}
	var openErr error
	h.RunOnMain(func() {
		if h.FocusWindow(spec.Name) {
			return
		}
		mat := h.windowMaterialFor(spec.Name)
		width := spec.Width
		if width <= 0 {
			width = 900
		}
		height := spec.Height
		if height <= 0 {
			height = 640
		}
		opts := desktop.WindowOptions{
			Key:    spec.Name,
			Title:  spec.Title,
			Width:  nsgocore.Points(width),
			Height: nsgocore.Points(height),
			Material: mat,
			Constraints: desktop.WindowConstraints{
				MinWidth:  nsgocore.Points(spec.MinWidth),
				MinHeight: nsgocore.Points(spec.MinHeight),
				MaxWidth:  nsgocore.Points(spec.MaxWidth),
				MaxHeight: nsgocore.Points(spec.MaxHeight),
			},
		}
		var content func(*nsgocore.Scope) nsgocore.Node
		switch spec.Name {
		case "settings":
			if opts.Title == "" {
				opts.Title = h.Translator().T("settings.title")
			}
			ws := h.ensureMainWorkspace()
			content = h.wrapWindow(spec.Name, SettingsView(h, ws))
		case "logs":
			if opts.Title == "" {
				opts.Title = h.Translator().T("logs.title")
			}
			content = h.wrapWindow(spec.Name, LogsView(h, h.svc))
		case "setup":
			if opts.Title == "" {
				opts.Title = "Set up your library"
			}
			ws := h.ensureMainWorkspace()
			content = h.wrapWindow(spec.Name, SetupView(h, ws))
		case "about":
			if opts.Title == "" {
				opts.Title = "About Bowerbird"
			}
			content = h.wrapWindow(spec.Name, AboutView(h))
		default:
			ws := h.ensureMainWorkspace()
			content = h.wrapWindow(spec.Name, MainView(h, ws))
		}
		w := desktop.OpenWindow(h.app, opts, content)
		if w != nil {
			h.mu.Lock()
			h.keyedWins[spec.Name] = w
			h.mu.Unlock()
			w.OnClosing(h.app, func(*desktop.WindowClosing) {
				h.mu.Lock()
				delete(h.keyedWins, spec.Name)
				delete(h.winScopes, spec.Name)
				h.mu.Unlock()
			})
		}
	})
	return openErr
}

// FocusWindow implements core.Host.
func (h *Host) FocusWindow(name string) bool {
	if h.app == nil {
		return false
	}
	h.mu.RLock()
	w := h.keyedWins[name]
	h.mu.RUnlock()
	if w == nil || w.Closed() {
		return false
	}
	h.RunOnMain(func() {
		w.Show()
		w.Focus()
	})
	return true
}

// CloseWindow implements core.Host.
func (h *Host) CloseWindow(name string) {
	if h.IsMobile() {
		h.RunOnMain(func() {
			if h.mainWS != nil && h.mainWS.mobilePage != nil && (name == "" || h.mainWS.mobilePage.Get() == name) {
				h.mainWS.mobilePage.Set("")
			}
		})
		return
	}
	if h.app == nil {
		return
	}
	h.mu.RLock()
	w := h.keyedWins[name]
	h.mu.RUnlock()
	if w == nil || w.Closed() {
		return
	}
	h.RunOnMain(func() {
		w.Close()
	})
}

// OpenMainWindow implements core.Host.
func (h *Host) OpenMainWindow() {
	if h.app == nil || isMobileRuntime() {
		return
	}
	h.RunOnMain(func() {
		h.CancelLightweightIdle()
		h.mu.RLock()
		w := h.mainWin
		h.mu.RUnlock()
		if w != nil && !w.Closed() {
			w.Show()
			w.Focus()
			return
		}
		ws := h.ensureMainWorkspace()
		mat := h.windowMaterialFor("main")
		win := desktop.OpenWindow(h.app, desktop.WindowOptions{
			Key:      "main",
			Title:    "Bowerbird",
			Width:    1280,
			Height:   800,
			Material: mat,
			Constraints: desktop.WindowConstraints{
				MinWidth:  900,
				MinHeight: 600,
			},
		}, h.wrapWindow("main", MainView(h, ws)))
		if win != nil {
			desktop.SetMainWindow(h.app, win)
			h.mu.Lock()
			h.mainWin = win
			h.keyedWins["main"] = win
			h.mu.Unlock()
			win.OnClosing(h.app, func(c *desktop.WindowClosing) {
				if h.quitting.Load() {
					return
				}
				if runtime.GOOS == "darwin" {
					c.Cancel()
					win.Hide()
					h.scheduleLightweightIdleIfEnabled()
				} else {
					h.mu.Lock()
					h.mainWin = nil
					delete(h.keyedWins, "main")
					delete(h.winScopes, "main")
					h.mu.Unlock()
				}
			})
		}
	})
}

// FocusMainWindow implements core.Host.
func (h *Host) FocusMainWindow() {
	h.OpenMainWindow()
}

// ToggleMainWindow implements core.Host.
func (h *Host) ToggleMainWindow() {
	if h.app == nil {
		return
	}
	h.RunOnMain(func() {
		h.mu.RLock()
		w := h.mainWin
		h.mu.RUnlock()
		if w == nil || w.Closed() {
			h.OpenMainWindow()
			return
		}
		if w.Visible() {
			w.Hide()
			h.scheduleLightweightIdleIfEnabled()
			return
		}
		h.CancelLightweightIdle()
		w.Show()
		w.Focus()
	})
}

// CloseMainWindow implements core.Host.
func (h *Host) CloseMainWindow() {
	if h.app == nil {
		return
	}
	h.RunOnMain(func() {
		h.mu.RLock()
		w := h.mainWin
		h.mainWin = nil
		delete(h.keyedWins, "main")
		delete(h.winScopes, "main")
		h.mu.RUnlock()
		if w != nil && !w.Closed() {
			w.Close()
		}
	})
}

// OpenNewMainWindow implements core.Host.
func (h *Host) OpenNewMainWindow(libraryPath string) {
	if h.app == nil {
		return
	}
	seq := h.nextExtraSeq.Add(1)
	winKey := fmt.Sprintf("main-%d", seq)
	var targetSvc *core.Service
	if h.mgr != nil {
		targetSvc = core.NewWindowService(h.mgr, h)
		if libraryPath != "" {
			_, _ = targetSvc.OpenLibrary(libraryPath)
		}
	} else {
		targetSvc = h.svc
	}
	ws := NewWorkspace(h, targetSvc)
	h.RunOnMain(func() {
		mat := h.windowMaterialFor(winKey)
		win := desktop.OpenWindow(h.app, desktop.WindowOptions{
			Key:      winKey,
			Title:    "Bowerbird",
			Width:    1280,
			Height:   800,
			Material: mat,
			Constraints: desktop.WindowConstraints{
				MinWidth:  900,
				MinHeight: 600,
			},
		}, h.wrapWindow(winKey, MainView(h, ws)))
		if win != nil {
			h.mu.Lock()
			h.keyedWins[winKey] = win
			h.mu.Unlock()
			win.OnClosing(h.app, func(*desktop.WindowClosing) {
				h.mu.Lock()
				delete(h.keyedWins, winKey)
				delete(h.winScopes, winKey)
				h.mu.Unlock()
				if targetSvc != nil && targetSvc != h.svc {
					targetSvc.ReleaseWindow()
				}
			})
		}
	})
}

// OpenDirectory implements core.Host. To prevent engine-goroutine deadlocks, it
// returns an explicit error if invoked synchronously on the engine goroutine
// (UI actions call cx.PickDirectories directly).
func (h *Host) OpenDirectory(title string) (string, error) {
	if h.app == nil {
		return "", fmt.Errorf("nsapp host has no running NSGo app")
	}
	if h.onEngineGoroutine() {
		return "", fmt.Errorf("open directory cannot block engine goroutine; use async PickDirectories")
	}
	scope := h.pickScope()
	if scope == nil {
		return "", fmt.Errorf("no window scope available for directory picker")
	}
	type result struct {
		path string
		err  error
	}
	ch := make(chan result, 1)
	h.app.Post(func() {
		scope.PickDirectories(nsgocore.PickDirectoriesOptions{Title: title}, func(dirs []nsgocore.Directory, err error) {
			if err != nil {
				ch <- result{err: err}
				return
			}
			if len(dirs) == 0 {
				ch <- result{}
				return
			}
			ch <- result{path: dirs[0].Path}
		})
	})
	res := <-ch
	return res.path, res.err
}

// ShowAbout implements core.Host.
func (h *Host) ShowAbout() {
	_ = h.OpenWindow(core.WindowSpec{
		Name:      "about",
		Title:     "About Bowerbird",
		Width:     420,
		Height:    280,
		MinWidth:  420,
		MinHeight: 280,
		MaxWidth:  420,
		MaxHeight: 280,
	})
}

// Quit implements core.Host.
func (h *Host) Quit() {
	h.quitting.Store(true)
	h.flushPrefsSave()
	if h.app != nil {
		h.RunOnMain(func() {
			h.app.Quit()
		})
	}
}

// RunOnMain implements core.Host.
func (h *Host) RunOnMain(fn func()) {
	if fn == nil {
		return
	}
	if h.app == nil || h.onEngineGoroutine() {
		fn()
		return
	}
	done := make(chan struct{})
	h.app.Post(func() {
		defer close(done)
		fn()
	})
	<-done
}

// NativeWindowHandle implements core.Host.
func (h *Host) NativeWindowHandle() uintptr { return 0 }

// WriteFilesToClipboard implements core.Host.
func (h *Host) WriteFilesToClipboard(paths []string) error {
	if len(paths) == 0 {
		return fmt.Errorf("no files to copy")
	}
	if err := core.CopyFilesToClipboard(paths); err == nil {
		return nil
	}
	switch runtime.GOOS {
	case "darwin":
		var aliases []string
		for _, p := range paths {
			escaped := strings.ReplaceAll(p, `\`, `\\`)
			escaped = strings.ReplaceAll(escaped, `"`, `\"`)
			aliases = append(aliases, fmt.Sprintf(`POSIX file "%s"`, escaped))
		}
		script := fmt.Sprintf("set the clipboard to {%s}", strings.Join(aliases, ", "))
		if len(aliases) == 1 {
			script = fmt.Sprintf("set the clipboard to (%s as alias)", aliases[0])
		}
		if err := exec.Command("osascript", "-e", script).Run(); err == nil {
			return nil
		}
	case "windows":
		var quoted []string
		for _, p := range paths {
			quoted = append(quoted, `'`+strings.ReplaceAll(p, `'`, `''`)+`'`)
		}
		cmd := "Set-Clipboard -Path " + strings.Join(quoted, ",")
		if err := exec.Command("powershell", "-NoProfile", "-Command", cmd).Run(); err == nil {
			return nil
		}
	}
	return h.WriteTextToClipboard(strings.Join(paths, "\n"))
}

// WriteTextToClipboard implements core.Host.
func (h *Host) WriteTextToClipboard(text string) error {
	scope := h.pickScope()
	if scope == nil {
		return fmt.Errorf("no active window scope for clipboard")
	}
	h.RunOnMain(func() {
		scope.SetClipboard(text)
	})
	return nil
}

// ApplyTheme implements core.Host.
func (h *Host) ApplyTheme(theme string) {
	appMode := toNSGoAppearance(theme)
	apply := func() {
		if h.appearance != nil {
			h.appearance.Set(appMode)
		}
		if h.themeVer != nil {
			h.themeVer.Set(h.themeVer.Get() + 1)
		}
	}
	if h.app != nil && !h.onEngineGoroutine() {
		h.app.Post(apply)
		return
	}
	apply()
}

// ApplyVibrancy implements core.Host.
func (h *Host) ApplyVibrancy(enabled bool) {
	apply := func() {
		if h.vibrancy != nil {
			h.vibrancy.Set(enabled)
		}
		h.syncWindowMaterials()
		if h.themeVer != nil {
			h.themeVer.Set(h.themeVer.Get() + 1)
		}
	}
	if h.app != nil && !h.onEngineGoroutine() {
		h.app.Post(apply)
		return
	}
	apply()
}

// EnterLightweightMode implements core.Host.
func (h *Host) EnterLightweightMode() {
	if h.app == nil {
		return
	}
	h.RunOnMain(func() {
		h.CancelLightweightIdle()
		h.mu.Lock()
		mainW := h.mainWin
		h.mainWin = nil
		wins := make([]*desktop.Window, 0, len(h.keyedWins))
		for k, w := range h.keyedWins {
			if w != nil && !w.Closed() {
				wins = append(wins, w)
			}
			delete(h.keyedWins, k)
			delete(h.winScopes, k)
		}
		h.mu.Unlock()
		if mainW != nil && !mainW.Closed() {
			mainW.Close()
		}
		for _, w := range wins {
			if w != mainW {
				w.Close()
			}
		}
		if h.svc != nil {
			h.svc.ShrinkDBMemory()
		}
	})
}

// CancelLightweightIdle implements core.Host.
func (h *Host) CancelLightweightIdle() {
	h.mu.Lock()
	if h.liteTimer != nil {
		h.liteTimer.Stop()
		h.liteTimer = nil
	}
	h.mu.Unlock()
}

func (h *Host) scheduleLightweightIdleIfEnabled() {
	if h.svc == nil || !h.svc.GetLightweightModeEnabled() {
		return
	}
	h.mu.Lock()
	if h.liteTimer != nil {
		h.liteTimer.Stop()
	}
	h.liteTimer = time.AfterFunc(time.Minute, func() {
		h.EnterLightweightMode()
	})
	h.mu.Unlock()
}

func (h *Host) wrapWindow(key string, fn func(*nsgocore.Scope) nsgocore.Node) func(*nsgocore.Scope) nsgocore.Node {
	return func(cx *nsgocore.Scope) nsgocore.Node {
		h.mu.Lock()
		h.winScopes[key] = cx
		h.mu.Unlock()
		h.ApplyThemeToScope(cx)
		cx.Effect(func() { h.ApplyThemeToScope(cx) })
		if key == "main" {
			h.buildAppMenu(cx)
		}
		return fn(cx)
	}
}

func (h *Host) ensureMainWorkspace() *Workspace {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.mainWS == nil {
		h.mainWS = NewWorkspace(h, h.svc)
	}
	return h.mainWS
}

func (h *Host) pickScope() *nsgocore.Scope {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if sc := h.winScopes["main"]; sc != nil {
		return sc
	}
	for _, sc := range h.winScopes {
		if sc != nil {
			return sc
		}
	}
	return nil
}

func (h *Host) buildAppMenu(cx *nsgocore.Scope) {
	if cx == nil {
		return
	}
	tr := h.Translator()
	var settings core.ShortcutSettings
	if h.svc != nil {
		settings = h.svc.GetShortcutSettings()
	} else {
		settings = core.DefaultShortcutSettings()
	}
	settingsKey := AcceleratorForNSGo(settings.Accelerator(core.ShortcutOpenSettings))
	logsKey := AcceleratorForNSGo(settings.Accelerator(core.ShortcutLogs))
	newWinKey := AcceleratorForNSGo(settings.Accelerator(core.ShortcutNewWindow))
	quitKey := AcceleratorForNSGo(settings.Accelerator(core.ShortcutQuit))
	closeKey := AcceleratorForNSGo(settings.Accelerator(core.ShortcutCloseWindow))
	fullKey := AcceleratorForNSGo(settings.Accelerator(core.ShortcutFullscreen))

	menu := []desktop.MenuItem{
		{
			Label: "Bowerbird",
			Items: []desktop.MenuItem{
				{Label: tr.T("appMenu.about"), Role: desktop.MenuAbout, OnSelect: h.ShowAbout},
				{Separator: true},
				{Label: tr.T("appMenu.settings"), Shortcut: settingsKey, OnSelect: func() { _ = h.svc.OpenSettingsWindow() }},
				{Label: tr.T("appMenu.logs"), Shortcut: logsKey, OnSelect: func() { _ = h.svc.OpenLogsWindow() }},
				{Separator: true},
				{Label: "Hide Bowerbird", Role: desktop.MenuHide},
				{Label: "Hide Others", Role: desktop.MenuHideOthers},
				{Label: "Show All", Role: desktop.MenuShowAll},
				{Separator: true},
				{Label: tr.T("appMenu.quit"), Shortcut: quitKey, Role: desktop.MenuQuit, OnSelect: h.Quit},
			},
		},
		{
			Label: "File",
			Items: []desktop.MenuItem{
				{Label: tr.T("tray.newWindow"), Shortcut: newWinKey, OnSelect: func() { h.OpenNewMainWindow("") }},
				{Label: tr.T("contextMenu.importLocalFiles"), OnSelect: func() {
					if ws := h.ensureMainWorkspace(); ws != nil {
						ws.PickAndImportFiles()
					}
				}},
				{Separator: true},
				{Label: tr.T("appMenu.captureArea"), Shortcut: AcceleratorForNSGo(settings.Accelerator(core.ShortcutCaptureArea)), OnSelect: func() { _ = h.svc.InvokeAppMenu(core.AppMenuCaptureArea) }},
				{Label: tr.T("appMenu.captureWindow"), Shortcut: AcceleratorForNSGo(settings.Accelerator(core.ShortcutCaptureWindow)), OnSelect: func() { _ = h.svc.InvokeAppMenu(core.AppMenuCaptureWindow) }},
				{Label: tr.T("appMenu.captureFullscreen"), Shortcut: AcceleratorForNSGo(settings.Accelerator(core.ShortcutCaptureFullscreen)), OnSelect: func() { _ = h.svc.InvokeAppMenu(core.AppMenuCaptureFullscreen) }},
				{Separator: true},
				{Label: "Close Window", Shortcut: closeKey, Role: desktop.MenuClose},
			},
		},
		{
			Label: "Edit",
			Items: []desktop.MenuItem{
				{Label: "Undo", Role: desktop.MenuUndo},
				{Label: "Redo", Role: desktop.MenuRedo},
				{Separator: true},
				{Label: "Cut", Role: desktop.MenuCut},
				{Label: "Copy", Role: desktop.MenuCopy},
				{Label: "Paste", Role: desktop.MenuPaste},
				{Label: "Select All", Role: desktop.MenuSelectAll},
			},
		},
		{
			Label: "View",
			Items: []desktop.MenuItem{
				{Label: tr.T("appMenu.fullscreen"), Shortcut: fullKey, Role: desktop.MenuToggleFullScreen},
				{Label: tr.T("appMenu.reload"), Shortcut: AcceleratorForNSGo(settings.Accelerator(core.ShortcutReload)), OnSelect: func() {
					if ws := h.ensureMainWorkspace(); ws != nil {
						ws.Refresh()
					}
				}},
			},
		},
		{
			Label: "Window",
			Items: []desktop.MenuItem{
				{Label: "Minimize", Role: desktop.MenuMinimize},
				{Label: "Zoom", Role: desktop.MenuZoom},
				{Separator: true},
				{Label: "Bring All to Front", Role: desktop.MenuBringAllToFront},
			},
		},
	}
	desktop.SetApplicationMenu(cx, menu)
}

func (h *Host) setupTray() {
	if h.app == nil || len(h.assets.TrayIcon) == 0 {
		return
	}
	buildItems := func() []desktop.MenuItem {
		isZh := strings.HasPrefix(strings.ToLower(h.Translator().Language()), "zh")
		var settings core.ShortcutSettings
		if h.svc != nil {
			settings = h.svc.GetShortcutSettings()
		} else {
			settings = core.DefaultShortcutSettings()
		}
		model := core.TrayMenuModelWithSettings("Bowerbird", isZh, settings)
		items := make([]desktop.MenuItem, 0, len(model))
		for _, entry := range model {
			if entry.Separator {
				items = append(items, desktop.MenuItem{Separator: true})
				continue
			}
			action := entry.Action
			items = append(items, desktop.MenuItem{
				Label:    entry.Label,
				Shortcut: AcceleratorForNSGo(entry.Accelerator),
				OnSelect: func() {
					if h.svc != nil {
						_ = h.svc.InvokeAppMenu(action)
					}
				},
			})
		}
		return items
	}
	h.tray = desktop.NewTray(h.app, desktop.TrayOptions{
		Icon:     h.assets.TrayIcon,
		Template: runtime.GOOS == "darwin",
		Tooltip:  "Bowerbird",
		OnClick:  func() { h.FocusMainWindow() },
		Menu:     buildItems,
	})
}

func (h *Host) refreshMenuAndTray() {
	if sc := h.pickScope(); sc != nil {
		h.buildAppMenu(sc)
	}
}

func (h *Host) syncGlobalHotKeys() {
	if h.app == nil {
		return
	}
	var settings core.ShortcutSettings
	if h.svc != nil {
		settings = h.svc.GetShortcutSettings()
	} else {
		settings = core.DefaultShortcutSettings()
	}
	bindings := []struct {
		id     string
		action func()
	}{
		{core.ShortcutCaptureArea, func() { _ = h.svc.InvokeAppMenu(core.AppMenuCaptureArea) }},
		{core.ShortcutCaptureFullscreen, func() { _ = h.svc.InvokeAppMenu(core.AppMenuCaptureFullscreen) }},
		{core.ShortcutCaptureWindow, func() { _ = h.svc.InvokeAppMenu(core.AppMenuCaptureWindow) }},
		{core.ShortcutToggleMainWindow, func() { h.ToggleMainWindow() }},
	}
	h.mu.Lock()
	h.hotkeys = h.hotkeys[:0]
	for _, b := range bindings {
		nsKey := AcceleratorForNSGo(settings.Accelerator(b.id))
		if nsKey == "" {
			continue
		}
		hk := desktop.RegisterHotKey(h.app, nsKey, b.action)
		h.hotkeys = append(h.hotkeys, hk)
	}
	h.mu.Unlock()
}

func (h *Host) handleProtocolURL(rawURL string) {
	if !strings.HasPrefix(rawURL, "bowerbird://") {
		return
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return
	}
	combined := strings.Trim(u.Host+u.Path, "/")
	if combined != "plugin/install" && !strings.HasPrefix(combined, "plugin/install") {
		return
	}
	q := u.Query()
	manifestURL := q.Get("manifest")
	if manifestURL == "" {
		manifestURL = q.Get("manifestUrl")
	}
	if manifestURL == "" {
		manifestURL = q.Get("url")
	}
	req := &core.PluginInstallRequest{
		ManifestURL: manifestURL,
		ID:          q.Get("id"),
		Version:     q.Get("version"),
		Name:        q.Get("name"),
	}
	if h.mgr != nil {
		if pm := h.mgr.GetPluginManager(); pm != nil {
			pm.SetPendingInstall(req)
		}
	}
	if h.svc != nil {
		_ = h.svc.OpenSettingsWindow()
	}
	h.Emit("plugin:install-requested", req)
}

func (h *Host) onEngineGoroutine() bool {
	gid := h.engineGID.Load()
	return gid == 0 || currentGID() == gid
}

func toNSGoAppearance(theme string) nsgocore.Appearance {
	switch theme {
	case core.ThemeLight:
		return nsgocore.AppearanceLight
	case core.ThemeDark:
		return nsgocore.AppearanceDark
	default:
		return nsgocore.AppearanceSystem
	}
}

func currentGID() uint64 {
	var buf [64]byte
	n := runtime.Stack(buf[:], false)
	s := strings.TrimPrefix(string(buf[:n]), "goroutine ")
	field, _, _ := strings.Cut(s, " ")
	id, _ := strconv.ParseUint(field, 10, 64)
	return id
}
