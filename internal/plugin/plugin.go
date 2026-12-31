package plugin

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"bowerbird/core"

	_ "golang.org/x/image/webp"
)

type Manifest = core.PluginManifest
type FormatIconConfig = core.FormatIconConfig
type PreviewContribution = core.PreviewContribution
type PluginUI = core.PluginUI
type PluginInspectorAction = core.PluginInspectorAction
type PluginRailAction = core.PluginRailAction
type PluginUIEntry = core.PluginUIEntry
type Permissions = core.PluginPermissions
type Setting = core.PluginSetting

type Plugin struct {
	Manifest    Manifest
	Dir         string
	Enabled     bool
	Settings    map[string]string
	Grants      map[string]string
	urlPatterns []*regexp.Regexp
}

type Render3DThumbnailOptions struct {
	Width      int
	Height     int
	Yaw        *float64
	Pitch      *float64
	Distance   *float64
	ShowGrid   *bool
	Background string
}

type Render3DSceneFunc func(scene *Scene3DData, opts Render3DThumbnailOptions) (*image.RGBA, error)

type Host struct {
	mu            sync.RWMutex
	baseDir       string
	localDirs     []string
	builtins      map[string]*Plugin
	plugins       map[string]*Plugin
	states        map[string]pluginState
	urlIndex      *urlMatchIndex
	indexPath     string
	timeout       time.Duration
	httpClient    *http.Client
	modMu         sync.Mutex
	modules       map[string]cachedModule
	httpMu        sync.RWMutex
	render3DMu    sync.RWMutex
	render3DScene Render3DSceneFunc
	bridgeMu      sync.RWMutex
	libraryBridge LibraryBridge
	mlBridge      MLBridge
	aiBridge      AIBridge
	sqlitePool     *sqlitePool
	storage        *storagePool
	sessionOrderMu sync.Mutex
	closingDone    map[string]chan struct{}
	wasmPool       *wasmPool
	taskMgr       *taskManager
	monitor       *runtimeMonitor
	asyncSeq      atomic.Int64
}

type pluginState struct {
	Enabled     bool              `json:"enabled"`
	Uninstalled bool              `json:"uninstalled,omitempty"`
	Settings    map[string]string `json:"settings"`
	Grants      map[string]string `json:"grants,omitempty"`
}

type urlMatchIndex struct {
	exact    map[string][]*Plugin
	wildcard map[string][]*Plugin
	hostless []*Plugin
	fallback []*Plugin
}

func NewHost(baseDir string) *Host {
	wasmCacheDir := filepath.Join(baseDir, ".wasm-cache")
	if envDir := strings.TrimSpace(os.Getenv("BOWERBIRD_WASM_CACHE_DIR")); envDir != "" {
		wasmCacheDir = envDir
	}
	h := &Host{
		baseDir:     baseDir,
		builtins:    map[string]*Plugin{},
		plugins:     map[string]*Plugin{},
		states:      map[string]pluginState{},
		indexPath:   filepath.Join(baseDir, "native-plugins.json"),
		timeout:     60 * time.Second,
		httpClient:  &http.Client{Timeout: 60 * time.Second},
		modules:     map[string]cachedModule{},
		sqlitePool:  newSQLitePool(),
		storage:     newStoragePool(),
		closingDone: map[string]chan struct{}{},
		wasmPool:    newWasmPool(wasmCacheDir),
		monitor:     newRuntimeMonitor(),
	}
	h.taskMgr = newTaskManager(h)
	_ = os.MkdirAll(baseDir, 0o755)
	h.loadIndex()
	h.Scan()
	return h
}

func (h *Host) SetLocalDirs(dirs ...string) {
	h.mu.Lock()
	h.localDirs = append([]string(nil), dirs...)
	h.mu.Unlock()
	h.Scan()
}

func (h *Host) BaseDir() string { return h.baseDir }

func (h *Host) ShrinkMemory() {
	if h == nil {
		return
	}
	if h.sqlitePool != nil {
		h.sqlitePool.shrinkAll()
	}
}

func (h *Host) SetHTTPClient(client *http.Client) {
	h.httpMu.Lock()
	h.httpClient = client
	h.httpMu.Unlock()
}

func (h *Host) SetRender3DSceneFunc(fn Render3DSceneFunc) {
	h.render3DMu.Lock()
	h.render3DScene = fn
	h.render3DMu.Unlock()
}

func (h *Host) currentRender3DSceneFunc() Render3DSceneFunc {
	h.render3DMu.RLock()
	fn := h.render3DScene
	h.render3DMu.RUnlock()
	return fn
}

func (h *Host) currentHTTPClient() *http.Client {
	h.httpMu.RLock()
	client := h.httpClient
	h.httpMu.RUnlock()
	if client == nil {
		client = http.DefaultClient
	}
	return client
}

func (h *Host) Scan() {
	h.mu.RLock()
	base := h.baseDir
	local := append([]string(nil), h.localDirs...)
	builtins := make(map[string]*Plugin, len(h.builtins))
	for id, p := range h.builtins {
		builtins[id] = p
	}
	h.mu.RUnlock()
	found := map[string]*Plugin{}
	for _, root := range local {
		scanRoot(root, found, false)
	}
	h.mu.RLock()
	for id := range found {
		if h.states[id].Uninstalled {
			delete(found, id)
		}
	}
	h.mu.RUnlock()
	scanRoot(base, found, true)
	for id, p := range builtins {
		if _, exists := found[id]; !exists {
			h.mu.RLock()
			uninstalled := h.states[id].Uninstalled
			h.mu.RUnlock()
			if !uninstalled {
				found[id] = p
			}
		}
	}
	installedEnabled, hasInstalledIndex := loadInstalledEnabled(base)
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, p := range h.plugins {
		if _, ok := found[id]; !ok {
			delete(h.plugins, id)
		} else {
			found[id].Enabled = p.Enabled
			found[id].Settings = p.Settings
			found[id].Grants = p.Grants
		}
	}
	for id, p := range found {
		if old, ok := h.plugins[id]; ok {
			p.Enabled = old.Enabled
			p.Settings = old.Settings
			p.Grants = old.Grants
		} else if state, ok := h.states[id]; ok {
			if p.Dir != "" && state.Uninstalled {
				state.Uninstalled = false
				h.states[id] = state
			} else {
				p.Enabled = state.Enabled
			}
			p.Settings = state.Settings
			p.Grants = state.Grants
		}
		if hasInstalledIndex {
			if enabled, ok := installedEnabled[id]; ok {
				p.Enabled = enabled
			} else if !p.Manifest.Builtin && !h.isLocalDirPluginLocked(p) {
				p.Enabled = false
			}
		}
		h.plugins[id] = p
		h.logPlugin("info", p, "manifest.loaded", fmt.Sprintf("version=%s enabled=%t hooks=%v network=%v process=%v openExternal=%t", p.Manifest.Version, p.Enabled, p.Manifest.Hooks, p.Manifest.Permissions.Network, p.Manifest.Permissions.Process, p.Manifest.Permissions.OpenExternal), 0)
	}
	h.rebuildURLIndexLocked()
	h.saveIndexLocked()
}

func (h *Host) isLocalDirPluginLocked(p *Plugin) bool {
	if p == nil || strings.TrimSpace(p.Dir) == "" {
		return false
	}
	for _, root := range h.localDirs {
		if strings.TrimSpace(root) != "" && isPathWithinRoot(p.Dir, root) {
			return true
		}
	}
	return false
}

func (h *Host) SyncEnabledStates(states map[string]bool) {
	if h == nil {
		return
	}
	var newlyDisabled []string
	h.mu.Lock()
	for id, p := range h.plugins {
		wasEnabled := p.Enabled
		if enabled, ok := states[id]; ok {
			p.Enabled = enabled
		} else if !p.Manifest.Builtin && !h.isLocalDirPluginLocked(p) {
			p.Enabled = false
		}
		if wasEnabled && !p.Enabled {
			newlyDisabled = append(newlyDisabled, id)
		}
	}
	h.rebuildURLIndexLocked()
	h.saveIndexLocked()
	h.mu.Unlock()
	for _, id := range newlyDisabled {
		h.StopPlugin(id)
	}
}

func loadInstalledEnabled(baseDir string) (map[string]bool, bool) {
	if strings.TrimSpace(baseDir) == "" {
		return nil, false
	}
	data, err := os.ReadFile(filepath.Join(baseDir, "installed.json"))
	if err != nil {
		return nil, false
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, false
	}
	var list []core.InstalledPlugin
	switch trimmed[0] {
	case '[':
		if err := json.Unmarshal(trimmed, &list); err != nil {
			return nil, false
		}
	case '{':
		var wrapper struct {
			Plugins []core.InstalledPlugin `json:"plugins"`
		}
		if err := json.Unmarshal(trimmed, &wrapper); err != nil {
			return nil, false
		}
		list = wrapper.Plugins
	default:
		return nil, false
	}
	out := make(map[string]bool, len(list))
	for _, item := range list {
		if item.ID != "" {
			out[item.ID] = item.Enabled
		}
	}
	return out, true
}

func (h *Host) rebuildURLIndexLocked() {
	idx := &urlMatchIndex{
		exact:    map[string][]*Plugin{},
		wildcard: map[string][]*Plugin{},
	}
	for _, p := range h.plugins {
		if !hasHook(p.Manifest, "resolveUrl") && p.Manifest.Kind != "resolver" {
			continue
		}
		if len(p.Manifest.URLHosts) == 0 && len(p.Manifest.URLPatterns) == 0 {
			idx.fallback = append(idx.fallback, p)
			continue
		}
		if len(p.Manifest.URLHosts) == 0 {
			idx.hostless = append(idx.hostless, p)
			continue
		}
		complexHost := false
		for _, raw := range p.Manifest.URLHosts {
			host := strings.ToLower(strings.TrimSpace(raw))
			if host == "" {
				continue
			}
			switch {
			case !strings.Contains(host, "*"):
				idx.exact[host] = append(idx.exact[host], p)
			case strings.HasPrefix(host, "*.") && strings.Count(host, "*") == 1:
				idx.wildcard[host[1:]] = append(idx.wildcard[host[1:]], p)
			default:
				complexHost = true
			}
		}
		if complexHost {
			idx.hostless = append(idx.hostless, p)
		}
	}
	sortPlugins := func(list []*Plugin) {
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].Manifest.Priority != list[j].Manifest.Priority {
				return list[i].Manifest.Priority > list[j].Manifest.Priority
			}
			return list[i].Manifest.ID < list[j].Manifest.ID
		})
	}
	for _, list := range idx.exact {
		sortPlugins(list)
	}
	for _, list := range idx.wildcard {
		sortPlugins(list)
	}
	sortPlugins(idx.hostless)
	sortPlugins(idx.fallback)
	h.urlIndex = idx
}

func scanRoot(root string, out map[string]*Plugin, installed bool) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		dir := filepath.Join(root, e.Name())
		p, err := loadPlugin(dir)
		if err != nil {
			continue
		}
		if existing, exists := out[p.Manifest.ID]; exists && !shouldReplacePlugin(existing, p, installed) {
			continue
		}
		out[p.Manifest.ID] = p
	}
}

func shouldReplacePlugin(existing, candidate *Plugin, candidateInstalled bool) bool {
	if existing == nil {
		return true
	}
	if cmp := core.CompareSemVer(candidate.Manifest.Version, existing.Manifest.Version); cmp != 0 {
		return cmp > 0
	}
	existingTime := pluginFreshnessTime(existing)
	candidateTime := pluginFreshnessTime(candidate)
	if !candidateTime.Equal(existingTime) {
		return candidateTime.After(existingTime)
	}
	return candidateInstalled
}

func pluginFreshnessTime(p *Plugin) time.Time {
	if p == nil || strings.TrimSpace(p.Dir) == "" {
		return time.Time{}
	}
	candidates := []string{"plugin.json", "manifest.json", p.Manifest.Main, p.Manifest.Preview.Entry}
	var latest time.Time
	for _, rel := range candidates {
		rel = strings.TrimSpace(rel)
		if rel == "" {
			continue
		}
		if info, err := os.Stat(filepath.Join(p.Dir, rel)); err == nil && info.ModTime().After(latest) {
			latest = info.ModTime()
		}
	}
	return latest
}

func loadPlugin(dir string) (*Plugin, error) {
	data, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		data, err = os.ReadFile(filepath.Join(dir, "manifest.json"))
		if err != nil {
			return nil, err
		}
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	if err := validateManifest(&m); err != nil {
		return nil, err
	}
	if m.Main == "" && m.Native == "" && m.Preview.Entry == "" && m.Preview.NativeEntry == "" && len(m.UI.Panels) == 0 && len(m.UI.Windows) == 0 && len(m.UI.Pages) == 0 && m.UI.Settings == nil {
		m.Main = "index.js"
	}
	if m.Main != "" {
		if _, err := os.Stat(filepath.Join(dir, m.Main)); err != nil {
			return nil, err
		}
	}
	p := &Plugin{Manifest: m, Dir: dir, Enabled: true, Settings: map[string]string{}}
	if err := p.prepareURLRules(); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *Plugin) prepareURLRules() error {
	p.urlPatterns = nil
	for _, raw := range p.Manifest.URLPatterns {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		re, err := regexp.Compile(raw)
		if err != nil {
			return fmt.Errorf("invalid url pattern %q: %w", raw, err)
		}
		p.urlPatterns = append(p.urlPatterns, re)
	}
	return nil
}

func validateManifest(m *Manifest) error {
	return core.ValidatePluginManifest(m)
}

func normalizeExtensions(list []string) []string {
	return core.NormalizePluginExtensions(list)
}

func (h *Host) RegisterBuiltin(manifests ...Manifest) {
	h.mu.Lock()
	for _, m := range manifests {
		if err := validateManifest(&m); err != nil {
			continue
		}
		if h.states[m.ID].Uninstalled {
			continue
		}
		m.Builtin = true
		p := &Plugin{Manifest: m, Enabled: true, Settings: map[string]string{}}
		if err := p.prepareURLRules(); err != nil {
			continue
		}
		if old, ok := h.plugins[m.ID]; ok {
			p.Enabled = old.Enabled
			if old.Settings != nil {
				p.Settings = old.Settings
			}
		}
		h.builtins[m.ID] = p
	}
	h.mu.Unlock()
	h.Scan()
}

func (h *Host) IsEnabled(id string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	p, ok := h.plugins[id]
	return ok && p.Enabled
}

func (h *Host) HasEnabledCapability(cap string) bool {
	target := strings.TrimSpace(cap)
	if target == "" {
		return false
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, p := range h.plugins {
		if p == nil || !p.Enabled {
			continue
		}
		for _, c := range p.Manifest.Capabilities {
			if strings.EqualFold(strings.TrimSpace(c), target) {
				return true
			}
		}
	}
	return false
}

func (p *Plugin) MatchesItem(extension, mimeType string) bool {
	if len(p.Manifest.Extensions) == 0 && len(p.Manifest.MimePrefixes) == 0 {
		return true
	}
	return manifestMatchesItem(p.Manifest, extension, mimeType)
}

func manifestMatchesItem(m Manifest, extension, mimeType string) bool {
	ext := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(extension), "."))
	mime := strings.ToLower(strings.TrimSpace(mimeType))
	for _, candidate := range m.Extensions {
		if strings.ToLower(strings.TrimPrefix(candidate, ".")) == ext {
			return true
		}
	}
	for _, prefix := range m.MimePrefixes {
		prefix = strings.ToLower(strings.TrimSpace(prefix))
		if prefix == "" {
			continue
		}
		if strings.HasSuffix(prefix, "/") && strings.HasPrefix(mime, prefix) {
			return true
		}
		if mime == prefix || strings.HasPrefix(mime, prefix+";") {
			return true
		}
	}
	return false
}

func (h *Host) MatchPreview(extension, mimeType string) *Plugin {
	var best *Plugin
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, p := range h.plugins {
		if !p.Enabled || p.Manifest.Native == "" || p.Manifest.Kind != "preview" {
			continue
		}
		if !manifestMatchesItem(p.Manifest, extension, mimeType) {
			continue
		}
		if best == nil || p.Manifest.Priority > best.Manifest.Priority {
			best = p
		}
	}
	if best == nil {
		return nil
	}
	cp := *best
	return &cp
}

func (h *Host) HasNativePreview(renderer, extension, mimeType string) bool {
	if h == nil {
		return true
	}
	pl := h.MatchPreview(extension, mimeType)
	return pl != nil && strings.EqualFold(strings.TrimSpace(pl.Manifest.Native), strings.TrimSpace(renderer))
}

func (h *Host) MatchPreviewNative(extension, mimeType string) *Plugin {
	var best *Plugin
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, p := range h.plugins {
		if !p.Enabled || p.Manifest.Preview.NativeEntry == "" || p.Manifest.Kind != "preview" {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(p.Manifest.Preview.Mode), "webview") {
			continue
		}
		if !manifestMatchesItem(p.Manifest, extension, mimeType) {
			continue
		}
		if best == nil || p.Manifest.Priority > best.Manifest.Priority {
			best = p
		}
	}
	if best == nil {
		return nil
	}
	cp := *best
	return &cp
}

func (h *Host) MatchPreviewWebView(extension, mimeType string) *Plugin {
	var best *Plugin
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, p := range h.plugins {
		if !p.Enabled || p.Manifest.Preview.Entry == "" || p.Manifest.Kind != "preview" {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(p.Manifest.Preview.Mode), "native") {
			continue
		}
		if !manifestMatchesItem(p.Manifest, extension, mimeType) {
			continue
		}
		if best == nil || p.Manifest.Priority > best.Manifest.Priority {
			best = p
		}
	}
	if best == nil {
		return nil
	}
	cp := *best
	return &cp
}

func (h *Host) MatchFormatIcon(extension, mimeType string) (FormatIconConfig, string, bool) {
	ext := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(extension), "."))
	var (
		best    *Plugin
		bestCfg FormatIconConfig
	)
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, p := range h.plugins {
		if !p.Enabled || len(p.Manifest.FormatIcons) == 0 {
			continue
		}
		cfg, ok := p.Manifest.FormatIcons[ext]
		if !ok || (cfg.Color == "" && cfg.Icon == "") {
			wildcardCfg, hasWildcard := p.Manifest.FormatIcons["*"]
			if !hasWildcard || (wildcardCfg.Color == "" && wildcardCfg.Icon == "") || !manifestMatchesItem(p.Manifest, ext, mimeType) {
				continue
			}
			cfg = wildcardCfg
		}
		if best == nil || p.Manifest.Priority > best.Manifest.Priority ||
			(p.Manifest.Priority == best.Manifest.Priority && p.Manifest.ID < best.Manifest.ID) {
			best = p
			bestCfg = cfg
		}
	}
	if best == nil {
		return FormatIconConfig{}, "", false
	}
	return bestCfg, best.Dir, true
}

func (h *Host) Plugins() []*Plugin {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]*Plugin, 0, len(h.plugins))
	for _, p := range h.plugins {
		cp := *p
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Manifest.ID < out[j].Manifest.ID })
	return out
}

func (h *Host) Get(id string) (*Plugin, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	p, ok := h.plugins[id]
	return p, ok
}

func (h *Host) SetEnabled(id string, enabled bool) {
	h.mu.Lock()
	var changedToDisabled bool
	if p, ok := h.plugins[id]; ok {
		if p.Enabled && !enabled {
			changedToDisabled = true
		}
		p.Enabled = enabled
		h.saveIndexLocked()
		h.logPlugin("info", p, "api.setEnabled", fmt.Sprintf("enabled=%t", enabled), 0)
	}
	h.mu.Unlock()
	if changedToDisabled || !enabled {
		h.StopPlugin(id)
	}
}

func (h *Host) CanUninstall(id string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	_, ok := h.plugins[id]
	return ok
}

func (h *Host) GetSetting(id, key string) string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	p, ok := h.plugins[id]
	if !ok {
		return ""
	}
	if p.Settings != nil {
		if v, exists := p.Settings[key]; exists {
			return v
		}
	}
	for _, setting := range p.Manifest.Settings {
		if setting.Key == key {
			return setting.Default
		}
	}
	return ""
}

func (h *Host) SetSetting(id, key, value string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if p, ok := h.plugins[id]; ok {
		if p.Settings == nil {
			p.Settings = map[string]string{}
		}
		p.Settings[key] = value
		h.saveIndexLocked()
		detail := fmt.Sprintf("key=%s", key)
		secret := false
		for _, setting := range p.Manifest.Settings {
			if setting.Key == key && setting.Secret {
				secret = true
				break
			}
		}
		if !secret {
			detail += " value=" + value
		}
		h.logPlugin("info", p, "api.setSetting", detail, 0)
	}
}

func (h *Host) InstallZip(path string) (*Plugin, error) {
	r, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	stage, err := os.MkdirTemp(h.baseDir, ".install-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)
	for _, f := range r.File {
		name := filepath.Clean(f.Name)
		if name == "." || strings.HasPrefix(name, "..") || filepath.IsAbs(name) {
			continue
		}
		target := filepath.Join(stage, name)
		if !strings.HasPrefix(target, filepath.Clean(stage)+string(os.PathSeparator)) {
			return nil, errors.New("plugin archive contains an unsafe path")
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(target, 0o755)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return nil, err
		}
		in, err := f.Open()
		if err != nil {
			return nil, err
		}
		out, err := os.Create(target)
		if err != nil {
			in.Close()
			return nil, err
		}
		_, copyErr := io.Copy(out, in)
		in.Close()
		out.Close()
		if copyErr != nil {
			return nil, copyErr
		}
	}
	dir := stage
	if _, err := os.Stat(filepath.Join(dir, "plugin.json")); err != nil {
		entries, _ := os.ReadDir(stage)
		var subs []os.DirEntry
		for _, e := range entries {
			if e.IsDir() {
				subs = append(subs, e)
			}
		}
		if len(subs) == 1 {
			dir = filepath.Join(stage, subs[0].Name())
		}
	}
	p, err := loadPlugin(dir)
	if err != nil {
		return nil, err
	}
	dst := filepath.Join(h.baseDir, p.Manifest.ID)
	_ = os.RemoveAll(dst)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return nil, err
	}
	if err := copyDir(dir, dst); err != nil {
		return nil, err
	}
	h.Scan()
	installed, _ := h.Get(p.Manifest.ID)
	return installed, nil
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(target)
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
}

func (h *Host) Uninstall(id string) error {
	h.mu.RLock()
	p, ok := h.plugins[id]
	base := h.baseDir
	h.mu.RUnlock()
	if !ok {
		return fmt.Errorf("plugin %s is not installed", id)
	}
	isInstalledInBase := p.Dir != "" && strings.HasPrefix(filepath.Clean(p.Dir), filepath.Clean(base)+string(os.PathSeparator))
	if isInstalledInBase {
		if err := os.RemoveAll(p.Dir); err != nil {
			h.logPlugin("error", p, "api.uninstall", err.Error(), 0)
			return err
		}
	}
	h.mu.Lock()
	if !isInstalledInBase {
		h.states[id] = pluginState{Enabled: false, Uninstalled: true}
		delete(h.builtins, id)
	} else {
		delete(h.states, id)
	}
	delete(h.plugins, id)
	h.rebuildURLIndexLocked()
	h.saveIndexLocked()
	h.mu.Unlock()
	h.DeletePluginStorage(id)
	h.logPlugin("info", p, "api.uninstall", "removed "+p.Dir, 0)
	h.Scan()
	return nil
}

type ResolveItem struct {
	URL        string   `json:"url"`
	Candidates []string `json:"candidates,omitempty"`
	SourceURL  string   `json:"sourceUrl,omitempty"`
	Name       string   `json:"name,omitempty"`
	Tags       []string `json:"tags,omitempty"`
}

type ResolveResult struct {
	URL        string        `json:"url"`
	Candidates []string      `json:"candidates"`
	SourceURL  string        `json:"sourceUrl"`
	Name       string        `json:"name"`
	Tags       []string      `json:"tags"`
	FolderName string        `json:"folderName,omitempty"`
	Items      []ResolveItem `json:"items,omitempty"`
}

type InspectRow struct {
	Label    string `json:"label"`
	Value    string `json:"value"`
	Copyable bool   `json:"copyable"`
}

type InspectText struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

type InspectSection struct {
	Title      string        `json:"title"`
	Rows       []InspectRow  `json:"rows"`
	TextBlocks []InspectText `json:"textBlocks"`
	Actions    []Action      `json:"actions,omitempty"`
}

type InspectResult struct {
	Sections []InspectSection `json:"sections"`
}

type Action struct {
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	Icon   string   `json:"icon,omitempty"`
	Target string   `json:"target,omitempty"`
	Items  []Action `json:"items,omitempty"`
}

type ActionResult struct {
	Toast           string   `json:"toast,omitempty"`
	Navigate        string   `json:"navigate,omitempty"`
	Refresh         bool     `json:"refresh,omitempty"`
	SelectItems     []string `json:"selectItems,omitempty"`
	ReferenceItemID string   `json:"referenceItemId,omitempty"`
}

type ItemContext struct {
	Item   map[string]any   `json:"item"`
	Folder string           `json:"folder,omitempty"`
	Items  []map[string]any `json:"items,omitempty"`
}

var ErrHookNotDeclared = errors.New("plugin did not declare this hook")

var ErrNoURLResolver = errors.New("no plugin matched this URL")

var ErrURLNotResolved = errors.New("matched plugin did not resolve this URL")

func normalizePluginURL(raw string) (*url.URL, string) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, ""
	}
	if strings.HasPrefix(s, "//") {
		s = "https:" + s
	}
	if !strings.Contains(s, "://") && strings.Contains(s, ".") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme == "" {
		return nil, s
	}
	return u, s
}

func matchURLHost(host, pattern string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	pattern = strings.ToLower(strings.TrimSpace(pattern))
	if host == "" || pattern == "" {
		return false
	}
	if !strings.Contains(pattern, "*") {
		return host == pattern
	}
	parts := strings.Split(pattern, "*")
	if !strings.HasPrefix(host, parts[0]) {
		return false
	}
	trailingStar := strings.HasSuffix(pattern, "*")
	pos := len(parts[0])
	for i := 1; i < len(parts); i++ {
		part := parts[i]
		if part == "" {
			continue
		}
		idx := strings.Index(host[pos:], part)
		if idx < 0 {
			return false
		}
		pos += idx + len(part)
		if i == len(parts)-1 && !trailingStar && pos != len(host) {
			return false
		}
	}
	return trailingStar || pos == len(host)
}

func (p *Plugin) matchesURL(u *url.URL, normalized string) bool {
	if len(p.Manifest.URLHosts) > 0 {
		host := ""
		if u != nil {
			host = u.Hostname()
		}
		matched := false
		for _, pattern := range p.Manifest.URLHosts {
			if matchURLHost(host, pattern) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	if len(p.urlPatterns) > 0 {
		matched := false
		candidates := []string{normalized}
		if u != nil && u.String() != normalized {
			candidates = append(candidates, u.String())
		}
		for _, re := range p.urlPatterns {
			for _, candidate := range candidates {
				if re.MatchString(candidate) {
					matched = true
					break
				}
			}
			if matched {
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func (h *Host) urlCandidates(rawURL string) ([]*Plugin, bool) {
	u, normalized := normalizePluginURL(rawURL)
	if u == nil {
		return nil, false
	}
	h.mu.RLock()
	idx := h.urlIndex
	if idx == nil {
		idx = &urlMatchIndex{}
	}
	h.mu.RUnlock()

	seen := map[*Plugin]bool{}
	var candidates []*Plugin
	add := func(list []*Plugin) {
		for _, p := range list {
			if p == nil || seen[p] || !p.Enabled || p.Manifest.Main == "" || !hasHook(p.Manifest, "resolveUrl") {
				continue
			}
			seen[p] = true
			if p.matchesURL(u, normalized) {
				candidates = append(candidates, p)
			}
		}
	}
	host := strings.ToLower(u.Hostname())
	add(idx.exact[host])
	for suffix, list := range idx.wildcard {
		if host == strings.TrimPrefix(suffix, ".") || strings.HasSuffix(host, suffix) {
			add(list)
		}
	}
	add(idx.hostless)
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Manifest.Priority != candidates[j].Manifest.Priority {
			return candidates[i].Manifest.Priority > candidates[j].Manifest.Priority
		}
		return candidates[i].Manifest.ID < candidates[j].Manifest.ID
	})
	if len(candidates) > 0 {
		return candidates, true
	}
	var fallback []*Plugin
	for _, p := range idx.fallback {
		if p != nil && p.Enabled && p.Manifest.Main != "" && hasHook(p.Manifest, "resolveUrl") && p.matchesURL(u, normalized) {
			fallback = append(fallback, p)
		}
	}
	sort.SliceStable(fallback, func(i, j int) bool {
		return fallback[i].Manifest.Priority > fallback[j].Manifest.Priority
	})
	return fallback, len(fallback) > 0
}

func (h *Host) CanResolve(rawURL string) bool {
	if h == nil {
		return false
	}
	_, matched := h.urlCandidates(rawURL)
	return matched
}

func (h *Host) Resolve(rawURL string) (*ResolveResult, string, error) {
	plugins, matched := h.urlCandidates(rawURL)
	if !matched {
		return nil, "", ErrNoURLResolver
	}
	var lastErr error
	for _, p := range plugins {
		var out ResolveResult
		err := h.call(p, "resolveUrl", map[string]any{"url": rawURL}, &out)
		if err != nil {
			lastErr = err
			continue
		}
		if out.URL != "" || len(out.Candidates) > 0 || len(out.Items) > 0 {
			return &out, p.Manifest.ID, nil
		}
	}
	if lastErr != nil {
		return nil, "", lastErr
	}
	return nil, "", ErrURLNotResolved
}

func (h *Host) Inspect(item map[string]any) []InspectSection {
	ext, _ := item["extension"].(string)
	mime, _ := item["mimeType"].(string)
	var out []InspectSection
	for _, p := range h.Plugins() {
		if !p.Enabled || p.Manifest.Main == "" || !hasHook(p.Manifest, "inspect") {
			continue
		}
		if (len(p.Manifest.Extensions) > 0 || len(p.Manifest.MimePrefixes) > 0) &&
			!manifestMatchesItem(p.Manifest, ext, mime) {
			continue
		}
		var result InspectResult
		if err := h.call(p, "inspect", ItemContext{Item: item}, &result); err == nil {
			for i := range result.Sections {
				for j := range result.Sections[i].Actions {
					result.Sections[i].Actions[j].ID = p.Manifest.ID + ":" + result.Sections[i].Actions[j].ID
				}
			}
			out = append(out, result.Sections...)
		}
	}
	return out
}

func prefixActionIDs(pluginID string, list []Action) {
	for i := range list {
		list[i].ID = pluginID + ":" + list[i].ID
		if len(list[i].Items) > 0 {
			prefixActionIDs(pluginID, list[i].Items)
		}
	}
}

func (h *Host) Actions(ctx ItemContext) []Action {
	var out []Action
	for _, p := range h.Plugins() {
		if !p.Enabled || p.Manifest.Main == "" || !hasHook(p.Manifest, "actions") {
			continue
		}
		var actions []Action
		if err := h.call(p, "actions", ctx, &actions); err == nil {
			prefixActionIDs(p.Manifest.ID, actions)
			out = append(out, actions...)
		}
	}
	return out
}

func (h *Host) RunAction(id string, ctx ItemContext) error {
	_, err := h.RunActionWithResult(id, ctx)
	return err
}

func (h *Host) RunActionWithResult(id string, ctx ItemContext) (*ActionResult, error) {
	pluginID, actionID, ok := strings.Cut(id, ":")
	if !ok {
		return nil, errors.New("invalid action id")
	}
	var res ActionResult
	if err := h.CallAction(pluginID, actionID, map[string]any{
		"items":  ctx.Items,
		"item":   ctx.Item,
		"folder": ctx.Folder,
	}, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

func (h *Host) CallAction(pluginID, actionID string, params map[string]any, out any) error {
	p, found := h.Get(pluginID)
	if !found || !p.Enabled || p.Manifest.Main == "" || !hasHook(p.Manifest, "runAction") {
		return errors.New("plugin action is not declared")
	}
	payload := map[string]any{"id": actionID}
	for k, v := range params {
		if k == "id" {
			continue
		}
		payload[k] = v
	}
	return h.call(p, "runAction", payload, out)
}

type SettingOption = core.PluginSettingOption

func (h *Host) SettingOptions(pluginID, key string) ([]SettingOption, error) {
	p, ok := h.Get(pluginID)
	if !ok || !p.Enabled || p.Manifest.Main == "" || !hasHook(p.Manifest, "settingOptions") {
		return nil, ErrHookNotDeclared
	}
	var out []SettingOption
	if err := h.call(p, "settingOptions", map[string]any{"key": key}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (h *Host) CanGenerateThumbnail(extension, mimeType string) bool {
	for _, p := range h.Plugins() {
		if !p.Enabled || p.Manifest.Main == "" || !hasHook(p.Manifest, "thumbnail") {
			continue
		}
		if (len(p.Manifest.Extensions) > 0 || len(p.Manifest.MimePrefixes) > 0) &&
			!manifestMatchesItem(p.Manifest, extension, mimeType) {
			continue
		}
		return true
	}
	return false
}

func hasHook(m Manifest, hook string) bool {
	for _, candidate := range m.Hooks {
		if candidate == hook {
			return true
		}
	}
	return false
}

func (h *Host) Thumbnail(filePath, extension, mimeType string) (map[string]any, error) {
	return h.ThumbnailContext(context.Background(), filePath, extension, mimeType)
}

func DecodeThumbnailResult(out map[string]any) (image.Image, int, int, error) {
	if out == nil {
		return nil, 0, 0, errors.New("thumbnail result is empty")
	}
	w, _ := toIntOpt(out["width"])
	h, _ := toIntOpt(out["height"])
	if img, ok := out["image"].(image.Image); ok && img != nil {
		if w <= 0 || h <= 0 {
			b := img.Bounds()
			w, h = b.Dx(), b.Dy()
		}
		return img, w, h, nil
	}
	var data []byte
	if rawBytes, ok := out["imageBytes"].([]byte); ok && len(rawBytes) > 0 {
		data = rawBytes
	} else if b64, _ := out["imageBase64"].(string); strings.TrimSpace(b64) != "" {
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
		if err != nil {
			return nil, 0, 0, err
		}
		data = decoded
	} else {
		imagePath, _ := out["imagePath"].(string)
		if imagePath == "" {
			return nil, 0, 0, errors.New("plugin returned no thumbnail image")
		}
		if cleanup, _ := out["cleanup"].(bool); cleanup {
			defer os.Remove(imagePath)
		}
		fileData, err := os.ReadFile(imagePath)
		if err != nil {
			return nil, 0, 0, err
		}
		data = fileData
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, err
	}
	if w <= 0 || h <= 0 {
		b := img.Bounds()
		w, h = b.Dx(), b.Dy()
	}
	return img, w, h, nil
}

func (h *Host) ThumbnailContext(ctx context.Context, filePath, extension, mimeType string) (map[string]any, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for _, p := range h.Plugins() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !p.Enabled || p.Manifest.Main == "" || !hasHook(p.Manifest, "thumbnail") {
			continue
		}
		if (len(p.Manifest.Extensions) > 0 || len(p.Manifest.MimePrefixes) > 0) &&
			!manifestMatchesItem(p.Manifest, extension, mimeType) {
			continue
		}
		var out map[string]any
		err := h.callContext(ctx, p, "thumbnail", map[string]any{"filePath": filePath, "mimeType": mimeType}, &out)
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		if err == nil && out != nil {
			return out, nil
		}
	}
	return nil, errors.New("no plugin produced a thumbnail")
}

func (h *Host) SearchProviderID() string {
	for _, p := range h.Plugins() {
		if p == nil || !p.Enabled {
			continue
		}
		if p.Manifest.Main != "" && hasHook(p.Manifest, "search") {
			return p.Manifest.ID
		}
		for _, c := range p.Manifest.Capabilities {
			if strings.EqualFold(strings.TrimSpace(c), "search") {
				return p.Manifest.ID
			}
		}
	}
	return ""
}

func (h *Host) RunSearch(ctx context.Context, req map[string]any) (map[string]any, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for _, p := range h.Plugins() {
		if p == nil || !p.Enabled || p.Manifest.Main == "" || !hasHook(p.Manifest, "search") {
			continue
		}
		var out map[string]any
		if err := h.callContext(ctx, p, "search", req, &out); err != nil {
			return nil, err
		}
		return out, nil
	}
	return nil, errors.New("no enabled search provider plugin")
}

func (h *Host) RunIndexItem(ctx context.Context, item core.Item) error {
	if ctx == nil {
		ctx = context.Background()
	}
	for _, p := range h.Plugins() {
		if p == nil || !p.Enabled || p.Manifest.Main == "" || !hasHook(p.Manifest, "indexItem") {
			continue
		}
		var out map[string]any
		_ = h.callContext(ctx, p, "indexItem", map[string]any{"item": pluginItemSnapshot(item)}, &out)
	}
	return nil
}

func (h *Host) loadIndex() {
	h.mu.Lock()
	defer h.mu.Unlock()
	data, err := os.ReadFile(h.indexPath)
	if err != nil {
		return
	}
	var state map[string]pluginState
	if json.Unmarshal(data, &state) != nil {
		return
	}
	for id, s := range state {
		h.states[id] = s
		h.plugins[id] = &Plugin{Manifest: Manifest{ID: id}, Enabled: s.Enabled, Settings: s.Settings, Grants: s.Grants}
	}
}

func (h *Host) saveIndexLocked() {
	state := map[string]any{}
	for id, p := range h.plugins {
		if p.Manifest.Name == "" {
			continue
		}
		entry := pluginState{Enabled: p.Enabled, Settings: p.Settings, Grants: p.Grants}
		h.states[id] = entry
		state[id] = entry
	}
	for id, entry := range h.states {
		if _, exists := state[id]; !exists {
			state[id] = entry
		}
	}
	data, _ := json.MarshalIndent(state, "", "  ")
	_ = os.WriteFile(h.indexPath, data, 0o644)
}
