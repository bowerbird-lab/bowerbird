package nsapp

import (
	"fmt"
	"log"
	"math"
	"mime"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/internal/plugin"
	"bowerbird/pkg/connect"
	"bowerbird/pkg/gallery"
	"bowerbird/pkg/ingest"
	"bowerbird/pkg/mcpserver"
	"bowerbird/pkg/mobile"
	"bowerbird/pkg/thumb"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

type HostAssets struct {
	TrayIcon []byte
	AppIcon  []byte
}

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
	langVer       *nsgocore.Signal[int]
	pluginVer     *nsgocore.Signal[int]
	aiSettingsVer *nsgocore.Signal[int]
	mcpActivity   *nsgocore.Signal[mcpserver.ActivitySnapshot]

	engineGID     atomic.Uint64
	boundScope    atomic.Pointer[nsgocore.Scope]
	quitting      atomic.Bool
	openLibsSaved atomic.Bool
	nextExtraSeq  atomic.Int64
	lastMemLimit  atomic.Int64

	mu               sync.RWMutex
	mainWin          *desktop.Window
	mainWS           *Workspace
	workspaces       map[string]*Workspace
	activeWSKey      string
	lastFocusedWSKey string
	keyedWins        map[string]*desktop.Window
	winScopes        map[string]*nsgocore.Scope
	pluginWins       map[string]*pluginWindowSession
	tray             *desktop.Tray
	hotkeys          []*desktop.HotKey
	listeners        map[uint64]func(name string, payload any)
	nextListenerID   uint64
	liteTimer        *time.Timer
	prefsCache       Prefs
	prefsSaveTimer   *time.Timer
	prefsSavePending bool
	pluginSVGMu             sync.RWMutex
	pluginSVGCache          map[string]*nsgocore.SVG
	pendingSettingsCategory string
	pendingSettingsPluginID string

	reclaimMu         sync.Mutex
	reclaimTimer      *time.Timer
	reclaimDueAt      time.Time
	reclaimTrimImages bool
	reclaimInFlight   bool
	reclaimPending    bool
	lastActivityUnix  atomic.Int64
	lastReclaimHeap   atomic.Uint64
	idleReclaimed     atomic.Bool

	lastSystemAccent atomic.Uint64
	appliedThemeMu   sync.Mutex
	appliedTheme     map[*nsgocore.Scope]appliedThemeState

	gpuBridgesMu sync.RWMutex
	gpuBridges   map[*pluginGPUBridge]struct{}
	telemetry    *TelemetryRecorder
}

type appliedThemeState struct {
	themeVer   int
	lightTheme string
	darkTheme  string
	accent     nsgocore.Color
	appearance nsgocore.Appearance
}

func NewHost(app *nsgocore.Scope, mgr *core.LibraryManager, svc *core.Service, assets HostAssets) *Host {
	userDataDir := core.UserDataDir()
	h := newHostBase(mgr, svc, userDataDir, assets, false)
	h.app = app
	ph := plugin.NewHost(filepath.Join(userDataDir, "plugins"))
	ph.SetRender3DSceneFunc(RenderScene3DThumbnail)
	ph.SetLibraryBridge(&nsappLibraryBridge{host: h, svc: svc})
	ph.SetMLBridge(&nsappMLBridge{svc: svc})
	ph.SetAIBridge(&nsappAIBridge{svc: svc})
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

func isMobileRuntime() bool {
	return runtime.GOOS == "android" || runtime.GOOS == "ios"
}

func (h *Host) IsMobile() bool {
	return isMobileRuntime() || (h != nil && h.peerEnv.HasHost)
}

func (h *Host) PeerEnv() connect.Env {
	if h == nil {
		return connect.Env{}
	}
	return h.peerEnv
}

func (h *Host) PeerStore() *connect.PeerStore {
	if h == nil {
		return nil
	}
	return h.peerStore
}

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
	ph.SetRender3DSceneFunc(RenderScene3DThumbnail)
	ph.SetLibraryBridge(&nsappLibraryBridge{host: h, svc: svc})
	ph.SetMLBridge(&nsappMLBridge{svc: svc})
	ph.SetAIBridge(&nsappAIBridge{svc: svc})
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

func (h *Host) PluginVersion() int {
	if h == nil || h.pluginVer == nil {
		return 0
	}
	return h.pluginVer.Get()
}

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
	h.exitDisabledPluginPages()
	h.syncPluginMCP()
	h.syncPluginSkills()
	h.BumpPluginVersion()
}

func (h *Host) syncPluginMCP() {
	if h == nil || h.pluginHost == nil || h.svc == nil {
		return
	}
	mcpSrv := h.svc.MCPServer()
	if mcpSrv == nil {
		return
	}
	mcpSrv.SyncPluginMCP(h.pluginHost.BuildMCPRegistrations())
}

func (h *Host) syncPluginSkills() {
	if h == nil || h.pluginHost == nil || h.svc == nil {
		return
	}
	refs := h.pluginHost.BuildSkillReferences()
	if mcpSrv := h.svc.MCPServer(); mcpSrv != nil {
		mcpSrv.SyncPluginSkills(refs)
	}
	_ = h.svc.SyncPluginSkills(refs)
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
		pluginID, _, _ := strings.Cut(rest, ":")
		if pluginID == "" {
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
		delete(h.pluginWins, pluginID)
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

func (h *Host) exitDisabledPluginPages() {
	if h == nil || h.pluginHost == nil {
		return
	}
	h.mu.RLock()
	seen := map[*Workspace]struct{}{}
	var list []*Workspace
	if h.mainWS != nil {
		seen[h.mainWS] = struct{}{}
		list = append(list, h.mainWS)
	}
	for _, ws := range h.workspaces {
		if ws != nil {
			if _, ok := seen[ws]; !ok {
				seen[ws] = struct{}{}
				list = append(list, ws)
			}
		}
	}
	h.mu.RUnlock()
	if len(list) == 0 {
		return
	}
	h.RunOnMain(func() {
		for _, ws := range list {
			if ws == nil || ws.nav == nil {
				continue
			}
			pid, _, ok := parsePluginPageNav(ws.nav.Get())
			if ok && !h.pluginHost.IsEnabled(pid) {
				ws.Navigate(NavAll, "")
			}
		}
	})
}

func (h *Host) NativeFeature(id string) bool {
	return h == nil || h.pluginHost == nil || h.pluginHost.IsEnabled(id)
}

func (h *Host) OpenSettingsCategory(category string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.pendingSettingsCategory = category
	h.pendingSettingsPluginID = ""
	h.mu.Unlock()
	if h.svc != nil {
		_ = h.svc.OpenSettingsWindow()
	}
	h.Emit("settings:navigate", map[string]string{
		"category": category,
	})
}

func (h *Host) OpenPluginSettings(pluginID string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.pendingSettingsCategory = "plugins"
	h.pendingSettingsPluginID = pluginID
	h.mu.Unlock()
	if h.svc != nil {
		_ = h.svc.OpenSettingsWindow()
	}
	h.Emit("settings:navigate", map[string]string{
		"category": "plugins",
		"pluginId": pluginID,
	})
}

func (h *Host) ConsumePendingSettingsRoute() (string, string) {
	if h == nil {
		return "", ""
	}
	h.mu.Lock()
	cat := h.pendingSettingsCategory
	pid := h.pendingSettingsPluginID
	h.pendingSettingsCategory = ""
	h.pendingSettingsPluginID = ""
	h.mu.Unlock()
	return cat, pid
}

func (h *Host) MatchPreviewNative(item core.Item) *plugin.Plugin {
	if h == nil || h.pluginHost == nil {
		return nil
	}
	pl := h.pluginHost.MatchPreviewNative(item.Extension, item.MimeType)
	if pl == nil || pl.Dir == "" {
		return nil
	}
	return pl
}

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

func (h *Host) MatchPreviewOverride(pluginID string, item core.Item) (*plugin.Plugin, *plugin.Plugin) {
	if h == nil || h.pluginHost == nil || strings.TrimSpace(pluginID) == "" {
		return nil, nil
	}
	pl, ok := h.pluginHost.Get(pluginID)
	if !ok || !pl.Enabled || pl.Dir == "" || !pluginMatchesItem(pl.Manifest, item) {
		return nil, nil
	}
	mode := strings.ToLower(strings.TrimSpace(pl.Manifest.Preview.Mode))
	hasNative := strings.TrimSpace(pl.Manifest.Preview.NativeEntry) != "" && mode != "webview"
	hasWeb := strings.TrimSpace(pl.Manifest.Preview.Entry) != "" && mode != "native"
	if hasNative {
		return pl, nil
	}
	if hasWeb {
		return nil, pl
	}
	return nil, nil
}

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
				ic := icons.FromSVG(svg)
				style.Icon = func() *icons.Icon { return ic }
			}
		} else if ic := icons.Load(cfg.Icon); ic != nil {
			style.Icon = func() *icons.Icon { return ic }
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
	h := &Host{
		mgr:         mgr,
		svc:         svc,
		syncLoad:    syncLoad,
		assets:      assets,
		userDataDir: userDataDir,
		themes:      LoadThemeCatalog(userDataDir),
		peerStore:   pStore,
		prefsCache:  prefs,
		workspaces:  make(map[string]*Workspace),
		keyedWins:   make(map[string]*desktop.Window),
		winScopes:   make(map[string]*nsgocore.Scope),
		pluginWins:  make(map[string]*pluginWindowSession),
		listeners:   make(map[uint64]func(name string, payload any)),
	}
	h.Subscribe(func(name string, payload any) {
		switch name {
		case core.MCPActivityChangedEvent:
			if snap, ok := payload.(mcpserver.ActivitySnapshot); ok && h.mcpActivity != nil {
				h.mcpActivity.Set(snap)
			}
		case core.AIImageSettingsChangedEvent, core.AIProvidersChangedEvent:
			h.Post(func() {
				if h.aiSettingsVer != nil {
					h.aiSettingsVer.Set(h.aiSettingsVer.GetUntracked() + 1)
				}
			})
		}
	})
	return h
}

func (h *Host) Post(fn func()) {
	if fn == nil {
		return
	}
	if h == nil || h.onEngineGoroutine() {
		fn()
		return
	}
	if h.app != nil && !h.syncLoad {
		h.app.Post(fn)
		return
	}
	if bs := h.boundScope.Load(); bs != nil && !bs.Disposed() {
		bs.Post(fn)
		return
	}
	fn()
}

func (h *Host) BindScope(cx *nsgocore.Scope) {
	if cx == nil || h.prefs != nil {
		return
	}
	h.engineGID.Store(currentGID())
	h.boundScope.Store(cx)
	cx.Cleanup(func() {
		h.boundScope.CompareAndSwap(cx, nil)
	})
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
	h.aiSettingsVer = nsgocore.NewSignal(cx, 1)
	var initialMCP mcpserver.ActivitySnapshot
	if h.svc != nil {
		initialMCP = h.svc.GetMCPActivity()
	}
	h.mcpActivity = nsgocore.NewSignalFunc(cx, initialMCP, nil)
}

func (h *Host) AISettingsRev() int {
	if h == nil || h.aiSettingsVer == nil {
		return 0
	}
	return h.aiSettingsVer.Get()
}

func (h *Host) MCPActivity() mcpserver.ActivitySnapshot {
	if h == nil || h.mcpActivity == nil {
		return mcpserver.ActivitySnapshot{}
	}
	return h.mcpActivity.Get()
}

func (h *Host) SetMCPActivity(snap mcpserver.ActivitySnapshot) {
	if h == nil {
		return
	}
	h.Post(func() {
		if h.mcpActivity != nil {
			h.mcpActivity.Set(snap)
		}
	})
}

func (h *Host) resolveInitialAppearance() nsgocore.Appearance {
	if h.svc == nil {
		return nsgocore.AppearanceSystem
	}
	return toNSGoAppearance(h.svc.GetTheme())
}

func (h *Host) Start() {
	if h.app == nil {
		return
	}
	h.syncMemoryLimit(h.PrefsSnapshot())
	h.app.OnMemoryPressure(func(_ nsgocore.MemoryPressure) {
		h.shrinkAllDBMemory()
		h.clearWorkspaceEphemeralCaches()
		h.ScheduleMemoryReclaim(true)
	})
	if isMobileRuntime() {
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
		h.recordOpenLibraries()
		h.cancelPendingMemoryReclaim()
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
	h.restoreSecondaryLibraryWindows()
}

func (h *Host) Translator() *i18n.Bundle {
	lang := "system"
	if h.svc != nil {
		if saved := h.svc.GetLanguage(); saved != "" {
			lang = saved
		}
	}
	return i18n.New(lang)
}

func (h *Host) PrefsSnapshot() Prefs {
	if h.prefs != nil && h.onEngineGoroutine() {
		return h.prefs.Get()
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.prefsCache
}

func (h *Host) UIStyle() appui.UIStyle {
	if h != nil && h.PrefsSnapshot().UIStyleMode == UIStyleNative {
		return appui.UIStyleNative
	}
	return appui.UIStyleDefault
}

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
		if prev.PerfMemoryReclaim != cur.PerfMemoryReclaim || prev.PerfMemoryLimitMB != cur.PerfMemoryLimitMB {
			h.syncMemoryLimit(cur)
		}
		if prev.LayoutMode != cur.LayoutMode {
			h.MarkActivity()
			if prev.LayoutMode == gallery.ModeFreeform && cur.LayoutMode != gallery.ModeFreeform {
				h.releaseWorkspaceCanvasPositions()
			} else if prev.LayoutMode != gallery.ModeFreeform && cur.LayoutMode == gallery.ModeFreeform {
				h.ensureWorkspaceCanvasPositions()
			}
			h.ScheduleMemoryReclaimAfter(idleSwitchReclaimDelay, cur.PerfIdleCacheTrim)
		}
	}
	if h.app != nil && !h.onEngineGoroutine() {
		h.app.Post(apply)
		return
	}
	apply()
}

func windowSupportsMaterial(key string) bool {
	return key == "main" || strings.HasPrefix(key, "main-") || key == "settings" || strings.HasPrefix(key, "plugin:")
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

func (h *Host) CachedSystemAccent() nsgocore.Color {
	if h == nil {
		return 0
	}
	return nsgocore.Color(h.lastSystemAccent.Load())
}

func (h *Host) ApplyThemeToScope(cx *nsgocore.Scope) {
	if cx == nil {
		return
	}
	h.BindScope(cx)
	ver := h.themeVer.Get()
	p := h.prefs.Get()
	app := h.appearance.Get()
	var accent nsgocore.Color
	if p.SystemAccent {
		accent = h.SystemAccentColor(cx)
	}
	h.lastSystemAccent.Store(uint64(accent))
	next := appliedThemeState{
		themeVer:   ver,
		lightTheme: p.LightTheme,
		darkTheme:  p.DarkTheme,
		accent:     accent,
		appearance: app,
	}
	h.appliedThemeMu.Lock()
	if h.appliedTheme == nil {
		h.appliedTheme = make(map[*nsgocore.Scope]appliedThemeState)
	}
	prev, had := h.appliedTheme[cx]
	if had && prev == next {
		h.appliedThemeMu.Unlock()
		return
	}
	h.appliedTheme[cx] = next
	h.appliedThemeMu.Unlock()
	if !had {
		cx.Cleanup(func() {
			h.appliedThemeMu.Lock()
			delete(h.appliedTheme, cx)
			h.appliedThemeMu.Unlock()
		})
	}
	coreTheme := h.themes.Resolve(p.LightTheme, p.DarkTheme, accent)
	cx.SetTheme(coreTheme)
	cx.SetAppearance(app)
}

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

func (h *Host) OpenWindow(spec core.WindowSpec) error {
	if h.IsMobile() {
		switch spec.Name {
		case "settings", "logs", "about":
			ws := h.ensureMainWorkspace()
			h.RunOnMain(func() {
				ws.PushMobilePage(spec.Name)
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
			Key:      spec.Name,
			Title:    spec.Title,
			Width:    nsgocore.Points(width),
			Height:   nsgocore.Points(height),
			Material: mat,
			Constraints: desktop.WindowConstraints{
				MinWidth:  nsgocore.Points(spec.MinWidth),
				MinHeight: nsgocore.Points(spec.MinHeight),
				MaxWidth:  nsgocore.Points(spec.MaxWidth),
				MaxHeight: nsgocore.Points(spec.MaxHeight),
				NoResize:  spec.MinWidth > 0 && spec.MinWidth == spec.MaxWidth && spec.MinHeight > 0 && spec.MinHeight == spec.MaxHeight,
			},
		}
		if spec.TitleBarHidden {
			opts.TitleBar = desktop.TitleBarHidden
			if spec.TitleBarHeight > 0 {
				opts.TitleBarHeight = nsgocore.Points(spec.TitleBarHeight)
			}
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
		case "plugin-monitor":
			if opts.Title == "" {
				opts.Title = h.Translator().T("pluginMonitor.title")
			}
			content = h.wrapWindow(spec.Name, PluginMonitorView(h, h.svc))
		case "setup":
			if opts.Title == "" {
				opts.Title = "Bowerbird"
			}
			opts.TitleBar = desktop.TitleBarHidden
			if opts.TitleBarHeight == 0 {
				opts.TitleBarHeight = 36
			}
			ws := h.ensureMainWorkspace()
			content = h.wrapWindow(spec.Name, SetupView(h, ws))
		case "about":
			if opts.Title == "" {
				opts.Title = "About Bowerbird"
			}
			content = h.wrapWindow(spec.Name, AboutView(h))
		case "resource-picker":
			if opts.Title == "" {
				opts.Title = "Resources"
			}
			ws := h.ensureMainWorkspace()
			content = h.wrapWindow(spec.Name, ResourcePickerWindowView(h, ws))
		default:
			ws := h.ensureMainWorkspace()
			content = h.wrapWindow(spec.Name, MainView(h, ws))
		}
		w := desktop.OpenWindow(h.app, opts, content)
		if w != nil {
			h.mu.Lock()
			h.keyedWins[spec.Name] = w
			h.mu.Unlock()
			if wsc := w.Scope(); wsc != nil {
				wsc.Run(func() {
					wsc.Cleanup(func() {
						h.mu.Lock()
						if h.keyedWins[spec.Name] == w {
							delete(h.keyedWins, spec.Name)
						}
						delete(h.winScopes, spec.Name)
						h.mu.Unlock()
						h.ScheduleMemoryReclaim(false)
					})
				})
			}
		}
	})
	return openErr
}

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
		focusDesktopWindow(w)
		if isMainWindowKey(name) {
			h.markWindowFocused(name)
		}
	})
	return true
}

func (h *Host) CloseWindow(name string) {
	if h.IsMobile() {
		h.RunOnMain(func() {
			if h.mainWS != nil {
				h.mainWS.CloseMobilePage(name)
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
			focusDesktopWindow(w)
			h.markWindowFocused("main")
			return
		}
		if h.svc != nil && h.mgr != nil {
			if active, _ := h.svc.GetActiveLibrary(); active == nil {
				if store := h.mgr.GetUserDataStore(); store != nil {
					if lastPath := strings.TrimSpace(store.GetActiveLibraryPath()); lastPath != "" {
						if _, err := os.Stat(filepath.Join(lastPath, "library.json")); err == nil {
							_, _ = h.svc.OpenLibraryWithoutPersist(lastPath)
						}
					}
				}
			}
		}
		ws := h.ensureMainWorkspace()
		mat := h.windowMaterialFor("main")
		win := desktop.OpenWindow(h.app, desktop.WindowOptions{
			Key:            "main",
			Title:          "Bowerbird",
			Width:          1280,
			Height:         800,
			Material:       mat,
			TitleBar:       desktop.TitleBarHidden,
			TitleBarHeight: ui.HeaderHeight,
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
			h.activeWSKey = "main"
			h.lastFocusedWSKey = "main"
			h.mu.Unlock()
			if wsc := win.Scope(); wsc != nil {
				wsc.Run(func() {
					win.OnClosing(wsc, func(c *desktop.WindowClosing) {
						if h.quitting.Load() {
							return
						}
						if runtime.GOOS == "darwin" {
							c.Cancel()
							win.Hide()
							h.scheduleLightweightIdleIfEnabled()
							return
						}
						h.persistOpenLibrariesSnapshot()
					})
					wsc.Cleanup(func() {
						h.mu.Lock()
						if h.mainWin == win {
							h.mainWin = nil
						}
						if h.keyedWins["main"] == win {
							delete(h.keyedWins, "main")
						}
						delete(h.winScopes, "main")
						if h.mainWS == ws {
							h.mainWS = nil
							if h.workspaces["main"] == ws {
								delete(h.workspaces, "main")
							}
						}
						if h.activeWSKey == "main" {
							h.activeWSKey = h.pickFallbackWSKeyLocked()
						}
						if h.lastFocusedWSKey == "main" {
							h.lastFocusedWSKey = h.activeWSKey
						}
						h.mu.Unlock()
						ws.Dispose()
						if h.svc != nil {
							h.svc.ReleaseActiveLibrary()
						}
						if h.app != nil && !h.quitting.Load() {
							h.buildAppMenu(h.app)
						}
						h.ScheduleMemoryReclaim(true)
					})
				})
			}
		}
	})
}

func (h *Host) FocusMainWindow() {
	h.OpenMainWindow()
	h.restoreSecondaryLibraryWindows()
}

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
		if w.Visible() && !isWindowMinimized(w) {
			w.Hide()
			h.scheduleLightweightIdleIfEnabled()
			return
		}
		h.CancelLightweightIdle()
		focusDesktopWindow(w)
	})
}

func (h *Host) CloseMainWindow() {
	if h.app == nil {
		return
	}
	h.RunOnMain(func() {
		h.mu.Lock()
		w := h.mainWin
		h.mainWin = nil
		delete(h.keyedWins, "main")
		delete(h.winScopes, "main")
		h.mu.Unlock()
		if w != nil && !w.Closed() {
			w.Close()
		}
	})
}

func (h *Host) OpenNewMainWindow(libraryPath string) {
	h.openNewMainWindow(libraryPath, true)
}

func (h *Host) openNewMainWindow(libraryPath string, persist bool) {
	if h.app == nil {
		return
	}
	seq := h.nextExtraSeq.Add(1)
	winKey := fmt.Sprintf("main-%d", seq)
	var targetSvc *core.Service
	if h.mgr != nil {
		targetSvc = core.NewWindowService(h.mgr, h)
		if libraryPath == "" {
			if _, activeWS := h.activeWorkspace(); activeWS != nil && activeWS.svc != nil {
				if active, err := activeWS.svc.GetActiveLibrary(); err == nil && active != nil {
					libraryPath = active.Path
				}
			}
			if libraryPath == "" && h.svc != nil {
				if active, err := h.svc.GetActiveLibrary(); err == nil && active != nil {
					libraryPath = active.Path
				}
			}
		}
		if libraryPath != "" {
			if persist {
				_, _ = targetSvc.OpenLibrary(libraryPath)
			} else {
				_, _ = targetSvc.OpenLibraryWithoutPersist(libraryPath)
			}
		}
	} else {
		targetSvc = h.svc
	}
	ws := NewWorkspace(h, targetSvc)
	ws.secondary = true
	h.mu.Lock()
	h.workspaces[winKey] = ws
	h.activeWSKey = winKey
	h.lastFocusedWSKey = winKey
	h.mu.Unlock()
	h.RunOnMain(func() {
		mat := h.windowMaterialFor(winKey)
		win := desktop.OpenWindow(h.app, desktop.WindowOptions{
			Key:            winKey,
			Title:          "Bowerbird",
			Width:          1280,
			Height:         800,
			Material:       mat,
			TitleBar:       desktop.TitleBarHidden,
			TitleBarHeight: ui.HeaderHeight,
			Constraints: desktop.WindowConstraints{
				MinWidth:  900,
				MinHeight: 600,
			},
		}, h.wrapWindow(winKey, MainView(h, ws)))
		var releaseOnce sync.Once
		release := func() {
			releaseOnce.Do(func() {
				h.mu.Lock()
				if h.keyedWins[winKey] == win {
					delete(h.keyedWins, winKey)
				}
				delete(h.winScopes, winKey)
				if h.workspaces[winKey] == ws {
					delete(h.workspaces, winKey)
				}
				if h.activeWSKey == winKey {
					h.activeWSKey = h.pickFallbackWSKeyLocked()
				}
				if h.lastFocusedWSKey == winKey {
					h.lastFocusedWSKey = ""
				}
				h.mu.Unlock()
				ws.Dispose()
				if targetSvc != nil && targetSvc != h.svc {
					targetSvc.ReleaseWindow()
				}
				h.mu.RLock()
				noMain := h.mainWin == nil
				h.mu.RUnlock()
				if noMain && h.app != nil && !h.quitting.Load() {
					h.buildAppMenu(h.app)
				}
				h.ScheduleMemoryReclaim(true)
			})
		}
		if win == nil {
			release()
			return
		}
		h.mu.Lock()
		h.keyedWins[winKey] = win
		h.mu.Unlock()
		if wsc := win.Scope(); wsc != nil {
			wsc.Run(func() {
				wsc.Cleanup(release)
			})
		}
	})
}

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

func (h *Host) Quit() {
	if h.app != nil {
		h.RunOnMain(func() {
			h.quitting.Store(true)
			h.recordOpenLibraries()
			h.cancelPendingMemoryReclaim()
			h.flushPrefsSave()
			h.app.Quit()
		})
		return
	}
	h.quitting.Store(true)
	h.recordOpenLibraries()
	h.cancelPendingMemoryReclaim()
	h.flushPrefsSave()
}

func (h *Host) persistOpenLibrariesSnapshot() {
	if h == nil || h.mgr == nil || h.quitting.Load() || h.openLibsSaved.Load() {
		return
	}
	store := h.mgr.GetUserDataStore()
	if store == nil {
		return
	}
	paths := h.collectOpenLibraryPaths()
	if len(paths) == 0 {
		return
	}
	if err := store.SetOpenLibraries(paths); err != nil {
		log.Printf("[NSGo] save open libraries failed: %v", err)
	}
}

func (h *Host) recordOpenLibraries() {
	if h == nil || h.mgr == nil {
		return
	}
	store := h.mgr.GetUserDataStore()
	if store == nil {
		return
	}
	if !h.openLibsSaved.CompareAndSwap(false, true) {
		return
	}
	paths := h.collectOpenLibraryPaths()
	if len(paths) == 0 {
		return
	}
	if err := store.SetOpenLibraries(paths); err != nil {
		log.Printf("[NSGo] save open libraries failed: %v", err)
	}
}

func (h *Host) collectOpenLibraryPaths() []string {
	if h == nil {
		return nil
	}
	type entry struct {
		key string
		ws  *Workspace
		win *desktop.Window
	}
	h.mu.RLock()
	lastFocusedKey := h.lastFocusedWSKey
	entries := make([]entry, 0, len(h.workspaces))
	for key, ws := range h.workspaces {
		if ws == nil {
			continue
		}
		entries = append(entries, entry{
			key: key,
			ws:  ws,
			win: h.keyedWins[key],
		})
	}
	h.mu.RUnlock()

	keys := make([]string, len(entries))
	byKey := make(map[string]entry, len(entries))
	for i, e := range entries {
		keys[i] = e.key
		byKey[e.key] = e
	}
	sortMainWindowKeys(keys)

	addUnique := func(dst []string, seen map[string]bool, p string) []string {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			return dst
		}
		clean := filepath.Clean(trimmed)
		if seen[clean] {
			return dst
		}
		seen[clean] = true
		return append(dst, clean)
	}

	moveToFront := func(paths []string, target string) []string {
		if target == "" || len(paths) <= 1 {
			return paths
		}
		idx := -1
		for i, p := range paths {
			if p == target {
				idx = i
				break
			}
		}
		if idx <= 0 {
			return paths
		}
		out := make([]string, 0, len(paths))
		out = append(out, paths[idx])
		out = append(out, paths[:idx]...)
		out = append(out, paths[idx+1:]...)
		return out
	}

	var visiblePaths []string
	visibleSeen := make(map[string]bool)
	visibleFocusedPath := ""
	var hiddenPaths []string
	hiddenSeen := make(map[string]bool)
	hiddenFocusedPath := ""

	for _, key := range keys {
		e := byKey[key]
		if e.ws.isDisposed() || e.ws.svc == nil {
			continue
		}
		if e.win != nil && e.win.Closed() {
			continue
		}
		lib, err := e.ws.svc.GetActiveLibrary()
		if err != nil || lib == nil || lib.Path == "" {
			continue
		}
		clean := filepath.Clean(strings.TrimSpace(lib.Path))
		if e.win != nil && !e.win.Visible() {
			if key == lastFocusedKey {
				hiddenFocusedPath = clean
			}
			hiddenPaths = addUnique(hiddenPaths, hiddenSeen, clean)
			continue
		}
		if key == lastFocusedKey {
			visibleFocusedPath = clean
		}
		visiblePaths = addUnique(visiblePaths, visibleSeen, clean)
	}

	if len(visiblePaths) > 0 {
		return moveToFront(visiblePaths, visibleFocusedPath)
	}
	return moveToFront(hiddenPaths, hiddenFocusedPath)
}

func (h *Host) restoreSecondaryLibraryWindows() {
	if h == nil || h.app == nil || h.mgr == nil || isMobileRuntime() {
		return
	}
	store := h.mgr.GetUserDataStore()
	if store == nil || !store.GetRestoreLastWindows() {
		return
	}
	mainClean := ""
	if h.svc != nil {
		if active, err := h.svc.GetActiveLibrary(); err == nil && active != nil && active.Path != "" {
			mainClean = filepath.Clean(active.Path)
		}
	}
	if mainClean == "" {
		if activePath := h.mgr.GetActiveLibraryPath(); activePath != "" {
			mainClean = filepath.Clean(activePath)
		}
	}
	seen := make(map[string]bool)
	if mainClean != "" {
		seen[mainClean] = true
	}
	restored := false
	for _, p := range store.GetOpenLibraries() {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			continue
		}
		clean := filepath.Clean(trimmed)
		if seen[clean] {
			continue
		}
		if _, err := os.Stat(filepath.Join(clean, "library.json")); err != nil {
			continue
		}
		seen[clean] = true
		h.openNewMainWindow(clean, false)
		restored = true
	}
	if restored {
		h.FocusWindow("main")
	}
}

func sortMainWindowKeys(keys []string) {
	sort.Slice(keys, func(i, j int) bool {
		ki, kj := keys[i], keys[j]
		if ki == kj {
			return false
		}
		if ki == "main" {
			return true
		}
		if kj == "main" {
			return false
		}
		si, oki := strings.CutPrefix(ki, "main-")
		sj, okj := strings.CutPrefix(kj, "main-")
		if oki && okj {
			ni, erri := strconv.Atoi(si)
			nj, errj := strconv.Atoi(sj)
			if erri == nil && errj == nil {
				return ni < nj
			}
		}
		return ki < kj
	})
}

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

func (h *Host) NativeWindowHandle() uintptr { return 0 }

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

func (h *Host) EnterLightweightMode() {
	if h.app == nil {
		return
	}
	h.RunOnMain(func() {
		h.CancelLightweightIdle()
		h.persistOpenLibrariesSnapshot()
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
		h.shrinkAllDBMemory()
		h.ScheduleMemoryReclaim(true)
	})
}

const (
	windowCloseReclaimDelay = 200 * time.Millisecond
	idleSwitchReclaimDelay  = 1500 * time.Millisecond
	idlePreviewReclaimDelay = 3000 * time.Millisecond
	idleQuietThreshold      = 10 * time.Second
	idleReclaimAllocGrowth  = 24 << 20
)

func effectiveMemoryLimitBytes(requestedMB int, liveHeap, nonHeap uint64) int64 {
	if requestedMB <= 0 {
		return math.MaxInt64
	}
	const maxMB = math.MaxInt64 >> 20
	if int64(requestedMB) >= maxMB {
		return math.MaxInt64
	}
	requested := uint64(requestedMB) << 20
	const floorHeadroom = 16 << 20
	if liveHeap > math.MaxUint64/2 {
		return math.MaxInt64
	}
	heapFloor := liveHeap + liveHeap/2
	var floor uint64
	if math.MaxUint64-heapFloor < nonHeap {
		floor = math.MaxUint64
	} else {
		floor = heapFloor + nonHeap
		if math.MaxUint64-floor < floorHeadroom {
			floor = math.MaxUint64
		} else {
			floor += floorHeadroom
		}
	}
	target := max(requested, floor)
	if target >= math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(target)
}

func currentGoMemoryFootprint() (liveHeap, nonHeap uint64) {
	samples := []metrics.Sample{
		{Name: "/gc/heap/live:bytes"},
		{Name: "/memory/classes/heap/stacks:bytes"},
		{Name: "/memory/classes/os-stacks:bytes"},
		{Name: "/memory/classes/metadata/mspan/inuse:bytes"},
		{Name: "/memory/classes/metadata/mcache/inuse:bytes"},
		{Name: "/memory/classes/metadata/other:bytes"},
		{Name: "/memory/classes/other:bytes"},
	}
	metrics.Read(samples)
	for i, s := range samples {
		if s.Value.Kind() != metrics.KindUint64 {
			continue
		}
		v := s.Value.Uint64()
		if i == 0 {
			liveHeap = v
			continue
		}
		if math.MaxUint64-nonHeap < v {
			nonHeap = math.MaxUint64
			break
		}
		nonHeap += v
	}
	return liveHeap, nonHeap
}

func (h *Host) refreshMemoryLimit() {
	if h == nil || h.app == nil || h.syncLoad {
		return
	}
	h.syncMemoryLimit(h.PrefsSnapshot())
}

func (h *Host) syncMemoryLimit(p Prefs) {
	if h == nil || h.app == nil || h.syncLoad {
		return
	}
	limit := int64(math.MaxInt64)
	if p.PerfMemoryReclaim && p.PerfMemoryLimitMB > 0 {
		liveHeap, nonHeap := currentGoMemoryFootprint()
		limit = effectiveMemoryLimitBytes(p.PerfMemoryLimitMB, liveHeap, nonHeap)
	}
	if h.lastMemLimit.Swap(limit) != limit {
		debug.SetMemoryLimit(limit)
	}
}

func (h *Host) cancelPendingMemoryReclaim() {
	if h == nil {
		return
	}
	h.reclaimMu.Lock()
	if h.reclaimTimer != nil {
		h.reclaimTimer.Stop()
		h.reclaimTimer = nil
	}
	h.reclaimDueAt = time.Time{}
	h.reclaimPending = false
	h.reclaimTrimImages = false
	h.reclaimMu.Unlock()
}

func (h *Host) shrinkAllDBMemory() {
	if h == nil {
		return
	}
	if h.mgr != nil {
		if pool := h.mgr.Pool(); pool != nil {
			pool.ShrinkMemory()
		}
		h.mgr.ShrinkDBMemory()
	}
	if h.svc != nil {
		h.svc.ShrinkDBMemory()
	}
	if h.pluginHost != nil {
		h.pluginHost.ShrinkMemory()
	}
}

func (h *Host) MarkActivity() {
	if h == nil {
		return
	}
	h.lastActivityUnix.Store(time.Now().UnixNano())
	h.idleReclaimed.Store(false)
}

func (h *Host) snapshotWorkspaces() []*Workspace {
	if h == nil {
		return nil
	}
	h.mu.RLock()
	wss := make([]*Workspace, 0, len(h.workspaces))
	for _, ws := range h.workspaces {
		if ws != nil {
			wss = append(wss, ws)
		}
	}
	h.mu.RUnlock()
	return wss
}

func (h *Host) clearWorkspaceEphemeralCaches() {
	for _, ws := range h.snapshotWorkspaces() {
		ws.ClearEphemeralCaches()
	}
}

func (h *Host) releaseWorkspaceCanvasPositions() {
	for _, ws := range h.snapshotWorkspaces() {
		ws.ReleaseCanvasPositions()
	}
}

func (h *Host) ensureWorkspaceCanvasPositions() {
	for _, ws := range h.snapshotWorkspaces() {
		ws.EnsureCanvasPositionsLoaded()
	}
}

func (h *Host) trimWorkspaceIdleCaches(keep int) {
	if keep < 0 {
		keep = 0
	}
	for _, ws := range h.snapshotWorkspaces() {
		ws.TrimIdleCaches(keep)
	}
}

func (h *Host) trimImageCaches() {
	if h == nil || h.quitting.Load() {
		return
	}
	sc := h.pickScope()
	if sc == nil || sc.Disposed() {
		sc = h.app
	}
	if sc == nil || sc.Disposed() {
		return
	}
	mb := h.PrefsSnapshot().PerfThumbCacheMB
	if mb <= 0 {
		mb = 32
	}
	sc.Run(func() {
		sc.SetImageCacheLimit(0)
		sc.SetImageCacheLimit(int64(mb) << 20)
	})
}

func (h *Host) ScheduleMemoryReclaim(trimImageCache bool) {
	h.ScheduleMemoryReclaimAfter(windowCloseReclaimDelay, trimImageCache)
}

func (h *Host) ScheduleMemoryReclaimAfter(delay time.Duration, trimImageCache bool) {
	if h == nil || h.quitting.Load() {
		return
	}
	if delay < 0 {
		delay = 0
	}
	if h.syncLoad {
		if trimImageCache {
			h.trimWorkspaceIdleCaches(h.PrefsSnapshot().PerfIdleThumbKeep)
			h.trimImageCaches()
		}
		h.shrinkAllDBMemory()
		runtime.GC()
		debug.FreeOSMemory()
		return
	}
	due := time.Now().Add(delay)
	h.reclaimMu.Lock()
	if trimImageCache {
		h.reclaimTrimImages = true
	}
	if h.reclaimTimer != nil && !h.reclaimDueAt.IsZero() && h.reclaimDueAt.Before(due) {
		h.reclaimMu.Unlock()
		return
	}
	if h.reclaimTimer != nil {
		h.reclaimTimer.Stop()
	}
	h.reclaimDueAt = due
	h.reclaimTimer = time.AfterFunc(delay, h.runScheduledMemoryReclaim)
	h.reclaimMu.Unlock()
}

func (h *Host) MaybeRunIdleMemoryReclaim() {
	if h == nil || h.quitting.Load() || h.syncLoad {
		return
	}
	last := h.lastActivityUnix.Load()
	if last == 0 {
		h.lastActivityUnix.Store(time.Now().UnixNano())
		return
	}
	if time.Since(time.Unix(0, last)) < idleQuietThreshold {
		return
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	if h.idleReclaimed.Load() {
		prev := h.lastReclaimHeap.Load()
		if ms.HeapAlloc < prev+idleReclaimAllocGrowth {
			return
		}
	}
	p := h.PrefsSnapshot()
	needGC := p.PerfMemoryReclaim || ms.HeapAlloc >= 64<<20 || (ms.HeapIdle > ms.HeapReleased && ms.HeapIdle-ms.HeapReleased >= 16<<20)
	if !needGC && !p.PerfIdleCacheTrim {
		return
	}
	h.idleReclaimed.Store(true)
	h.ScheduleMemoryReclaimAfter(0, p.PerfIdleCacheTrim)
}

func (h *Host) runScheduledMemoryReclaim() {
	if h == nil || h.quitting.Load() {
		return
	}
	h.reclaimMu.Lock()
	h.reclaimTimer = nil
	h.reclaimDueAt = time.Time{}
	if h.reclaimInFlight {
		h.reclaimPending = true
		h.reclaimMu.Unlock()
		return
	}
	h.reclaimInFlight = true
	trimImages := h.reclaimTrimImages
	h.reclaimTrimImages = false
	h.reclaimPending = false
	h.reclaimMu.Unlock()

	for {
		if h.quitting.Load() {
			break
		}
		if trimImages {
			keep := h.PrefsSnapshot().PerfIdleThumbKeep
			if keep <= 0 {
				keep = 64
			}
			h.trimWorkspaceIdleCaches(keep)
			if h.app != nil {
				h.Post(h.trimImageCaches)
				time.Sleep(50 * time.Millisecond)
			}
		}
		if h.quitting.Load() {
			break
		}
		h.shrinkAllDBMemory()
		runtime.GC()
		debug.FreeOSMemory()
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		h.lastReclaimHeap.Store(ms.HeapAlloc)

		h.reclaimMu.Lock()
		if !h.reclaimPending || h.quitting.Load() {
			h.reclaimInFlight = false
			h.reclaimPending = false
			h.reclaimMu.Unlock()
			return
		}
		trimImages = h.reclaimTrimImages
		h.reclaimTrimImages = false
		h.reclaimPending = false
		h.reclaimMu.Unlock()
	}

	h.reclaimMu.Lock()
	h.reclaimInFlight = false
	h.reclaimPending = false
	h.reclaimMu.Unlock()
}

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

func isMainWindowKey(key string) bool {
	return key == "main" || strings.HasPrefix(key, "main-")
}

func (h *Host) markWindowFocused(key string) {
	if h == nil || !isMainWindowKey(key) {
		return
	}
	h.mu.Lock()
	h.activeWSKey = key
	h.lastFocusedWSKey = key
	h.mu.Unlock()
}

func (h *Host) wrapWindow(key string, fn func(*nsgocore.Scope) nsgocore.Node) func(*nsgocore.Scope) nsgocore.Node {
	return func(cx *nsgocore.Scope) nsgocore.Node {
		h.mu.Lock()
		h.winScopes[key] = cx
		h.mu.Unlock()
		cx.Cleanup(func() {
			h.mu.Lock()
			if h.winScopes[key] == cx {
				delete(h.winScopes, key)
			}
			h.mu.Unlock()
		})
		h.ApplyThemeToScope(cx)
		cx.Effect(func() { h.ApplyThemeToScope(cx) })
		if isMainWindowKey(key) {
			first := true
			prevLifecycle := nsgocore.LifecycleActive
			cx.Effect(func() {
				cur := cx.Env().Lifecycle()
				if !first && cur == nsgocore.LifecycleActive && prevLifecycle != nsgocore.LifecycleActive {
					h.markWindowFocused(key)
				}
				first = false
				prevLifecycle = cur
			})
		}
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
	if h.workspaces == nil {
		h.workspaces = make(map[string]*Workspace)
	}
	h.workspaces["main"] = h.mainWS
	if h.activeWSKey == "" {
		h.activeWSKey = "main"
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
				{Label: tr.T("appMenu.pluginMonitor"), OnSelect: func() { _ = h.svc.OpenPluginMonitorWindow() }},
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
				{Label: tr.T("appMenu.resourcePicker"), OnSelect: h.OpenResourcePicker},
				{Label: tr.T("contextMenu.importLocalFiles"), OnSelect: func() {
					if _, ws := h.activeWorkspace(); ws != nil {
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
				{Label: "Paste", Role: desktop.MenuPaste, OnSelect: func() {
					if _, ws := h.activeWorkspace(); ws != nil {
						ws.PasteFromClipboard()
					}
				}},
				{Label: "Select All", Role: desktop.MenuSelectAll},
			},
		},
		{
			Label: "View",
			Items: []desktop.MenuItem{
				{Label: tr.T("appMenu.fullscreen"), Shortcut: fullKey, Role: desktop.MenuToggleFullScreen},
				{Label: tr.T("appMenu.reload"), Shortcut: AcceleratorForNSGo(settings.Accelerator(core.ShortcutReload)), OnSelect: func() {
					if _, ws := h.activeWorkspace(); ws != nil {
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

func (h *Host) OpenResourcePicker() {
	if h == nil {
		return
	}
	if _, ws := h.activeWorkspace(); ws != nil && ws.resourcePicker != nil {
		ws.resourcePicker.Toggle(h, "floating", "", "")
	}
}

func (h *Host) refreshMenuAndTray() {
	if h == nil {
		return
	}
	if sc := h.pickScope(); sc != nil {
		h.buildAppMenu(sc)
		return
	}
	if h.app != nil {
		h.buildAppMenu(h.app)
	}
}

func (h *Host) pickFallbackWSKeyLocked() string {
	if h.mainWS != nil {
		return "main"
	}
	keys := make([]string, 0, len(h.workspaces))
	for k, ws := range h.workspaces {
		if ws != nil && ws.bound {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return ""
	}
	sortMainWindowKeys(keys)
	return keys[0]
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
