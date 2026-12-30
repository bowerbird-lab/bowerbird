package nsapp

import (
	"fmt"
	"net/url"
	"runtime"
	"sort"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/internal/plugin"
	"bowerbird/pkg/ingest"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	pluginWindowDragBarHeight   nsgocore.Points = 42
	pluginWindowSidebarWidth    nsgocore.Points = 196
	pluginWindowSidebarMinWidth nsgocore.Points = 148
	pluginWindowSidebarMaxWidth nsgocore.Points = 340
	pluginWindowRailWidth       nsgocore.Points = 53
	pluginWindowInsetRailWidth  nsgocore.Points = 40
	pluginWindowOuterPad        nsgocore.Points = 8
	pluginWindowSheetRadius     nsgocore.Points = 12
	pluginWindowDefaultWidth    nsgocore.Points = 1040
	pluginWindowDefaultHeight   nsgocore.Points = 700
	pluginWindowMinWidth        nsgocore.Points = 720
	pluginWindowMinHeight       nsgocore.Points = 500
)

type InspectorPluginAction struct {
	PluginID  string
	ActionID  string
	Type      string
	Title     string
	WindowID  string
	IconPath  string
	Dir       string
	Placement string
}

type RailPluginAction struct {
	ID       string
	PluginID string
	ActionID string
	Type     string
	Title    string
	WindowID string
	PageID   string
	IconPath string
	Dir      string
	IsRemote bool
}

type SearchPluginAction struct {
	ID       string
	PluginID string
	ActionID string
	Type     string
	Title    string
	WindowID string
	PageID   string
	IconPath string
	Dir      string
	IsRemote bool
}

type pluginWindowTab struct {
	ID           string
	WindowID     string
	Title        string
	Entry        core.PluginUIEntry
	Item         core.Item
	Pinned       bool
	Badge        int
	Color        nsgocore.Color
	WebRef       *nsgocore.Ref
	CurrentURL   *nsgocore.Signal[string]
	PageTitle    *nsgocore.Signal[string]
	CanGoBack    *nsgocore.Signal[bool]
	CanGoForward *nsgocore.Signal[bool]
	Loading      *nsgocore.Signal[bool]
}

type pluginWindowSession struct {
	pluginID           string
	winKey             string
	host               *Host
	pl                 *plugin.Plugin
	winScope           *nsgocore.Scope
	tabs               *nsgocore.Signal[[]pluginWindowTab]
	activeTabID        *nsgocore.Signal[string]
	sidebarOpen        *nsgocore.Signal[bool]
	sidebarWidth       *nsgocore.Signal[nsgocore.Points]
	menuOpen           *nsgocore.Signal[bool]
	interceptDownloads *nsgocore.Signal[bool]
	tabSeq             atomic.Int64
}

var pluginTabColors = []nsgocore.Color{
	nsgocore.RGB(0x2F5E78),
	nsgocore.RGB(0x9E6B4B),
	nsgocore.RGB(0x5E56A6),
	nsgocore.RGB(0x3B7062),
	nsgocore.RGB(0x5A667A),
	nsgocore.RGB(0x8C586F),
}

func (s *pluginWindowSession) newTab(cx *nsgocore.Scope, entry core.PluginUIEntry, item core.Item, pinned bool) pluginWindowTab {
	seq := s.tabSeq.Add(1)
	id := fmt.Sprintf("tab-%d", seq)
	title := strings.TrimSpace(item.Name)
	if title == "" {
		title = strings.TrimSpace(entry.Title)
	}
	if title == "" && s.pl != nil {
		title = strings.TrimSpace(s.pl.Manifest.Name)
	}
	if title == "" {
		title = entry.ID
	}
	initialURL := entry.URL
	if initialURL == "" && entry.Entry != "" {
		initialURL = buildPluginEntryURL(entry.Entry)
	}
	color := pluginTabColors[int(seq-1)%len(pluginTabColors)]
	return pluginWindowTab{
		ID:           id,
		WindowID:     entry.ID,
		Title:        title,
		Entry:        entry,
		Item:         item,
		Pinned:       pinned,
		Color:        color,
		WebRef:       &nsgocore.Ref{},
		CurrentURL:   nsgocore.NewSignal(cx, initialURL),
		PageTitle:    nsgocore.NewSignal(cx, ""),
		CanGoBack:    nsgocore.NewSignal(cx, false),
		CanGoForward: nsgocore.NewSignal(cx, false),
		Loading:      nsgocore.NewSignal(cx, false),
	}
}

func (s *pluginWindowSession) addTab(cx *nsgocore.Scope, entry core.PluginUIEntry, item core.Item) pluginWindowTab {
	tab := s.newTab(cx, entry, item, false)
	cur := s.tabs.Get()
	next := make([]pluginWindowTab, len(cur)+1)
	copy(next, cur)
	next[len(cur)] = tab
	s.tabs.Set(next)
	s.activeTabID.Set(tab.ID)
	if entry.InterceptDownloads {
		s.interceptDownloads.Set(true)
	}
	return tab
}

func (s *pluginWindowSession) selectTab(id string) {
	if id == "" {
		return
	}
	s.activeTabID.Set(id)
	cur := s.tabs.Get()
	changed := false
	next := make([]pluginWindowTab, len(cur))
	for i, tab := range cur {
		if tab.ID == id && tab.Badge > 0 {
			tab.Badge = 0
			changed = true
		}
		next[i] = tab
	}
	if changed {
		s.tabs.Set(next)
	}
}

func (s *pluginWindowSession) togglePinTab(id string) {
	cur := s.tabs.Get()
	next := make([]pluginWindowTab, len(cur))
	changed := false
	for i, tab := range cur {
		if tab.ID == id {
			tab.Pinned = !tab.Pinned
			changed = true
		}
		next[i] = tab
	}
	if changed {
		s.tabs.Set(next)
	}
}

func (s *pluginWindowSession) incrementTabBadge(id string) {
	cur := s.tabs.Get()
	activeID := s.activeTabID.Get()
	if id == activeID {
		return
	}
	next := make([]pluginWindowTab, len(cur))
	changed := false
	for i, tab := range cur {
		if tab.ID == id {
			tab.Badge++
			changed = true
		}
		next[i] = tab
	}
	if changed {
		s.tabs.Set(next)
	}
}

func (s *pluginWindowSession) closeTab(id string) bool {
	cur := s.tabs.Get()
	idx := -1
	for i, tab := range cur {
		if tab.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	next := make([]pluginWindowTab, 0, len(cur)-1)
	next = append(next, cur[:idx]...)
	next = append(next, cur[idx+1:]...)
	if len(next) == 0 {
		if s.host != nil {
			s.host.CloseWindow(s.winKey)
		}
		return true
	}
	s.tabs.Set(next)
	if s.activeTabID.Get() == id {
		pick := idx
		if pick >= len(next) {
			pick = len(next) - 1
		}
		s.selectTab(next[pick].ID)
	}
	return false
}

func (s *pluginWindowSession) activeTab() (pluginWindowTab, bool) {
	cur := s.tabs.Get()
	if len(cur) == 0 {
		return pluginWindowTab{}, false
	}
	id := s.activeTabID.Get()
	for _, tab := range cur {
		if tab.ID == id {
			return tab, true
		}
	}
	return cur[0], true
}

func (s *pluginWindowSession) scope() *nsgocore.Scope {
	if s.winScope != nil {
		return s.winScope
	}
	if s.host == nil {
		return nil
	}
	s.host.mu.RLock()
	sc := s.host.winScopes[s.winKey]
	s.host.mu.RUnlock()
	if sc != nil {
		return sc
	}
	return s.host.app
}

func (h *Host) InspectorPluginActions(item core.Item) []InspectorPluginAction {
	if h == nil || h.pluginHost == nil {
		return nil
	}
	var out []InspectorPluginAction
	for _, pl := range h.pluginHost.Plugins() {
		if !pl.Enabled || len(pl.Manifest.UI.Inspector) == 0 {
			continue
		}
		if !pluginMatchesItem(pl.Manifest, item) {
			continue
		}
		hasPreview := strings.TrimSpace(pl.Manifest.Preview.NativeEntry) != "" ||
			strings.TrimSpace(pl.Manifest.Preview.Entry) != "" ||
			strings.TrimSpace(pl.Manifest.Native) != ""
		for _, act := range pl.Manifest.UI.Inspector {
			iconPath := strings.TrimSpace(act.Icon)
			if iconPath == "" {
				iconPath = strings.TrimSpace(pl.Manifest.Icon)
			}
			placement := strings.ToLower(strings.TrimSpace(act.Placement))
			switch act.Type {
			case "window":
				if act.Window == "" {
					continue
				}
				if placement == "" {
					placement = "footer"
				}
				out = append(out, InspectorPluginAction{
					PluginID:  pl.Manifest.ID,
					ActionID:  act.ID,
					Type:      "window",
					Title:     act.Title,
					WindowID:  act.Window,
					IconPath:  iconPath,
					Dir:       pl.Dir,
					Placement: placement,
				})
			case "preview":
				if !hasPreview {
					continue
				}
				if placement == "" {
					placement = "more"
				}
				out = append(out, InspectorPluginAction{
					PluginID:  pl.Manifest.ID,
					ActionID:  act.ID,
					Type:      "preview",
					Title:     act.Title,
					IconPath:  iconPath,
					Dir:       pl.Dir,
					Placement: placement,
				})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].PluginID != out[j].PluginID {
			return out[i].PluginID < out[j].PluginID
		}
		return out[i].ActionID < out[j].ActionID
	})
	return out
}

func (h *Host) RailPluginActions() []RailPluginAction {
	if h == nil || h.pluginHost == nil {
		return nil
	}
	var out []RailPluginAction
	for _, pl := range h.pluginHost.Plugins() {
		if !pl.Enabled || len(pl.Manifest.UI.Rail) == 0 {
			continue
		}
		for _, act := range pl.Manifest.UI.Rail {
			iconPath := strings.TrimSpace(act.Icon)
			if iconPath == "" {
				iconPath = strings.TrimSpace(pl.Manifest.Icon)
			}
			switch act.Type {
			case "window":
				if act.Window == "" {
					continue
				}
				entry, ok := resolvePluginWindowEntry(pl, act.Window)
				if !ok {
					continue
				}
				out = append(out, RailPluginAction{
					ID:       "plugin:" + pl.Manifest.ID + ":" + act.ID,
					PluginID: pl.Manifest.ID,
					ActionID: act.ID,
					Type:     "window",
					Title:    act.Title,
					WindowID: act.Window,
					IconPath: iconPath,
					Dir:      pl.Dir,
					IsRemote: strings.TrimSpace(entry.URL) != "",
				})
			case "page":
				if act.Page == "" {
					continue
				}
				if _, ok := resolvePluginPageEntry(pl, act.Page); !ok {
					continue
				}
				out = append(out, RailPluginAction{
					ID:       "plugin:" + pl.Manifest.ID + ":" + act.ID,
					PluginID: pl.Manifest.ID,
					ActionID: act.ID,
					Type:     "page",
					Title:    act.Title,
					PageID:   act.Page,
					IconPath: iconPath,
					Dir:      pl.Dir,
				})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].PluginID != out[j].PluginID {
			return out[i].PluginID < out[j].PluginID
		}
		return out[i].ActionID < out[j].ActionID
	})
	return out
}

func (h *Host) SearchPluginActions() []SearchPluginAction {
	if h == nil || h.pluginHost == nil {
		return nil
	}
	var out []SearchPluginAction
	for _, pl := range h.pluginHost.Plugins() {
		if !pl.Enabled || len(pl.Manifest.UI.Search) == 0 {
			continue
		}
		for _, act := range pl.Manifest.UI.Search {
			iconPath := strings.TrimSpace(act.Icon)
			if iconPath == "" {
				iconPath = strings.TrimSpace(pl.Manifest.Icon)
			}
			switch act.Type {
			case "window":
				if act.Window == "" {
					continue
				}
				entry, ok := resolvePluginWindowEntry(pl, act.Window)
				if !ok {
					continue
				}
				out = append(out, SearchPluginAction{
					ID:       "plugin:" + pl.Manifest.ID + ":" + act.ID,
					PluginID: pl.Manifest.ID,
					ActionID: act.ID,
					Type:     "window",
					Title:    act.Title,
					WindowID: act.Window,
					IconPath: iconPath,
					Dir:      pl.Dir,
					IsRemote: strings.TrimSpace(entry.URL) != "",
				})
			case "page":
				if act.Page == "" {
					continue
				}
				if _, ok := resolvePluginPageEntry(pl, act.Page); !ok {
					continue
				}
				out = append(out, SearchPluginAction{
					ID:       "plugin:" + pl.Manifest.ID + ":" + act.ID,
					PluginID: pl.Manifest.ID,
					ActionID: act.ID,
					Type:     "page",
					Title:    act.Title,
					PageID:   act.Page,
					IconPath: iconPath,
					Dir:      pl.Dir,
				})
			case "aiSearch":
				out = append(out, SearchPluginAction{
					ID:       "plugin:" + pl.Manifest.ID + ":" + act.ID,
					PluginID: pl.Manifest.ID,
					ActionID: act.ID,
					Type:     "aiSearch",
					Title:    act.Title,
					IconPath: iconPath,
					Dir:      pl.Dir,
				})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].PluginID != out[j].PluginID {
			return out[i].PluginID < out[j].PluginID
		}
		return out[i].ActionID < out[j].ActionID
	})
	return out
}

func pluginMatchesItem(m core.PluginManifest, item core.Item) bool {
	if len(m.Extensions) == 0 && len(m.MimePrefixes) == 0 {
		return true
	}
	ext := itemExtension(item)
	for _, e := range m.Extensions {
		if strings.EqualFold(strings.TrimPrefix(strings.TrimSpace(e), "."), ext) && ext != "" {
			return true
		}
	}
	mimeType := strings.ToLower(strings.TrimSpace(item.MimeType))
	for _, p := range m.MimePrefixes {
		prefix := strings.ToLower(strings.TrimSpace(p))
		if prefix != "" && mimeType != "" && strings.HasPrefix(mimeType, prefix) {
			return true
		}
	}
	return false
}

func buildPluginEntryURL(entry string) string {
	parts := strings.Split(strings.TrimPrefix(entry, "/"), "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return "bowerplugin://localhost/" + strings.Join(parts, "/")
}

func resolvePluginWindowEntry(pl *plugin.Plugin, windowID string) (core.PluginUIEntry, bool) {
	if pl == nil {
		return core.PluginUIEntry{}, false
	}
	for _, w := range pl.Manifest.UI.Windows {
		if w.ID == windowID {
			return w, true
		}
	}
	return core.PluginUIEntry{}, false
}

func pluginWindowKey(pluginID string) string {
	return "plugin:" + pluginID
}

func pluginWindowShellLayout(host *Host) appui.ShellLayout {
	if host == nil || host.prefs == nil {
		return appui.ShellLayoutPlain
	}
	p := host.prefs.Get()
	return appui.ResolveShellLayout(appui.ShellLayout(p.ShellLayout), p.ExperimentalInsetUI)
}

func pluginWindowHostLabel(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.TrimPrefix(u.Host, "www.")
}

func pluginTabDisplayTitle(tab pluginWindowTab) string {
	if tab.PageTitle != nil {
		if t := strings.TrimSpace(tab.PageTitle.Get()); t != "" {
			return t
		}
	}
	if t := strings.TrimSpace(tab.Title); t != "" {
		return t
	}
	return tab.WindowID
}

func pluginTabMonogram(title string) string {
	s := strings.TrimSpace(title)
	if s == "" {
		return "P"
	}
	r, _ := utf8.DecodeRuneInString(s)
	return strings.ToUpper(string(r))
}

func pluginWindowControlsStart(cx *nsgocore.Scope) nsgocore.Points {
	left := desktop.TitleBar(cx).Left
	end := left + nsgocore.Insets(cx).Left
	if left > 0 {
		return end + 10
	}
	if runtime.GOOS == "darwin" {
		return end + 78
	}
	return end + 12
}

func isRemotePluginTab(tab pluginWindowTab) bool {
	return tab.Entry.Entry == "" && tab.Entry.NativeEntry == "" && strings.TrimSpace(tab.Entry.URL) != ""
}

func (h *Host) OpenPluginWindow(pluginID, windowID string, item *core.Item) error {
	if h == nil || h.pluginHost == nil {
		return fmt.Errorf("plugin host unavailable")
	}
	pl, ok := h.pluginHost.Get(pluginID)
	if !ok || !h.pluginHost.IsEnabled(pluginID) {
		return fmt.Errorf("plugin %s is not enabled", pluginID)
	}
	entry, ok := resolvePluginWindowEntry(pl, windowID)
	if !ok {
		return fmt.Errorf("plugin window %s.%s not found", pluginID, windowID)
	}
	if h.app == nil {
		return nil
	}

	var selected core.Item
	if item != nil {
		selected = *item
	}
	winKey := pluginWindowKey(pluginID)
	title := strings.TrimSpace(pl.Manifest.Name)
	if title == "" {
		title = entry.Title
	}

	h.RunOnMain(func() {
		h.mu.RLock()
		existingWin := h.keyedWins[winKey]
		existingSess := h.pluginWins[pluginID]
		h.mu.RUnlock()

		if existingWin != nil && !existingWin.Closed() && existingSess != nil {
			sc := existingSess.scope()
			if sc != nil {
				existingSess.addTab(sc, entry, selected)
			}
			focusDesktopWindow(existingWin)
			return
		}

		var sess *pluginWindowSession
		opts := desktop.WindowOptions{
			Key:            winKey,
			Title:          title,
			Width:          pluginWindowDefaultWidth,
			Height:         pluginWindowDefaultHeight,
			Material:       h.windowMaterialFor(winKey),
			TitleBar:       desktop.TitleBarHidden,
			TitleBarHeight: pluginWindowDragBarHeight,
			Constraints: desktop.WindowConstraints{
				MinWidth:  pluginWindowMinWidth,
				MinHeight: pluginWindowMinHeight,
			},
		}
		content := h.wrapWindow(winKey, func(cx *nsgocore.Scope) nsgocore.Node {
			sess = newPluginWindowSession(cx, h, pl, winKey, entry, selected)
			h.mu.Lock()
			h.pluginWins[pluginID] = sess
			h.mu.Unlock()
			return renderPluginWindow(cx, h, pl, sess)
		})
		w := desktop.OpenWindow(h.app, opts, content)
		if w != nil {
			h.mu.Lock()
			h.keyedWins[winKey] = w
			h.mu.Unlock()
			if wsc := w.Scope(); wsc != nil {
				wsc.Run(func() {
					wsc.Cleanup(func() {
						h.mu.Lock()
						if h.keyedWins[winKey] == w {
							delete(h.keyedWins, winKey)
						}
						delete(h.winScopes, winKey)
						if h.pluginWins[pluginID] == sess {
							delete(h.pluginWins, pluginID)
						}
						h.mu.Unlock()
						h.ScheduleMemoryReclaim(false)
					})
				})
			}
		}
	})
	return nil
}

func clampPluginSidebarWidth(w nsgocore.Points) nsgocore.Points {
	if w < pluginWindowSidebarMinWidth {
		return pluginWindowSidebarMinWidth
	}
	if w > pluginWindowSidebarMaxWidth {
		return pluginWindowSidebarMaxWidth
	}
	return w
}

func initialPluginSidebarWidth(host *Host) nsgocore.Points {
	if host != nil && host.prefs != nil {
		if w := host.prefs.Get().PluginSidebarWidth; w > 0 {
			return clampPluginSidebarWidth(nsgocore.Points(w))
		}
	}
	return pluginWindowSidebarWidth
}

func newPluginWindowSession(cx *nsgocore.Scope, host *Host, pl *plugin.Plugin, winKey string, initialEntry core.PluginUIEntry, initialItem core.Item) *pluginWindowSession {
	sess := &pluginWindowSession{
		pluginID:           pl.Manifest.ID,
		winKey:             winKey,
		host:               host,
		pl:                 pl,
		winScope:           cx,
		tabs:               nsgocore.NewSignalFunc[[]pluginWindowTab](cx, nil, nil),
		activeTabID:        nsgocore.NewSignal(cx, ""),
		sidebarOpen:        nsgocore.NewSignal(cx, true),
		sidebarWidth:       nsgocore.NewSignal(cx, initialPluginSidebarWidth(host)),
		menuOpen:           nsgocore.NewSignal(cx, false),
		interceptDownloads: nsgocore.NewSignal(cx, initialEntry.InterceptDownloads || (initialEntry.Entry == "" && initialEntry.URL != "")),
	}
	first := sess.newTab(cx, initialEntry, initialItem, false)
	sess.tabs.Set([]pluginWindowTab{first})
	sess.activeTabID.Set(first.ID)
	return sess
}

func renderPluginWindow(cx *nsgocore.Scope, host *Host, pl *plugin.Plugin, sess *pluginWindowSession) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	tr := host.Translator()
	layoutMemo := nsgocore.NewMemo(cx, func() appui.ShellLayout { return pluginWindowShellLayout(host) })
	layout := layoutMemo.Get
	isFramedMemo := nsgocore.NewMemo(cx, func() bool { return layout() == appui.ShellLayoutFramed })

	dragBar := renderPluginWindowDragBar(cx, host, tr, pl, sess, layout)
	sidebar := renderPluginWindowSidebar(cx, host, tr, sess, layout)
	sheet := renderPluginWindowSheet(cx, host, tr, pl, sess, layout)

	workspace := nsgocore.View{
		TestID: "plugin-window-workspace",
		StyleFunc: func() nsgocore.Style {
			l := layout()
			st := ui.FillRest.Merge(nsgocore.Style{Direction: nsgocore.Row})
			if l == appui.ShellLayoutInset {
				st.Gap = pluginWindowOuterPad
				st.Padding = nsgocore.Edges{
					Left:   pluginWindowOuterPad,
					Right:  pluginWindowOuterPad,
					Bottom: pluginWindowOuterPad,
				}
			} else if l == appui.ShellLayoutFramed {
				st.Padding = nsgocore.Edges{
					Left:   pluginWindowOuterPad,
					Right:  pluginWindowOuterPad,
					Bottom: pluginWindowOuterPad,
				}
			}
			return st
		},
		Children: []nsgocore.Node{
			nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				if isFramedMemo.Get() {
					return nsgocore.View{
						TestID: "plugin-window-framed-card",
						StyleFunc: func() nsgocore.Style {
							return ui.FillRest.Merge(nsgocore.Style{
								Direction:    nsgocore.Row,
								Background:   colors.Background(),
								CornerRadius: pluginWindowSheetRadius,
								BorderCurve:  nsgocore.BorderCurveContinuous,
								BorderWidth:  1,
								BorderColor:  colors.Border(),
								Overflow:     nsgocore.Hidden,
								Shadows: []nsgocore.BoxShadow{
									{Offset: nsgocore.Point{Y: 1}, Blur: 3, Color: ui.Black(0.04)},
								},
							})
						},
						Children: []nsgocore.Node{sidebar, sheet},
					}
				}
				return nsgocore.View{
					Style:    ui.FillRest.Merge(nsgocore.Style{Direction: nsgocore.Row, Gap: 0}),
					StyleFunc: func() nsgocore.Style {
						if layout() == appui.ShellLayoutInset {
							return nsgocore.Style{Gap: pluginWindowOuterPad}
						}
						return nsgocore.Style{}
					},
					Children: []nsgocore.Node{sidebar, sheet},
				}
			}),
		},
	}

	return nsgocore.View{
		TestID: "plugin-window-root",
		Style:  ui.FillRest,
		StyleFunc: func() nsgocore.Style {
			l := layout()
			bg := colors.Background()
			if l != appui.ShellLayoutPlain {
				bg = appui.SidebarChrome(cx)
			}
			return nsgocore.Style{Background: bg}
		},
		Children: []nsgocore.Node{
			dragBar,
			workspace,
		},
	}
}

func pluginChromeIconBtn(cx *nsgocore.Scope, testID, label string, iconFn func() *icons.Icon, size nsgocore.Points, disabled func() bool, onPress func()) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	return nsgocore.View{
		TestID:  testID,
		Label:   label,
		Role:    nsgocore.RoleButton,
		Desktop: nsgocore.DesktopViewProps{WindowDrag: nsgocore.WindowDragOff},
		Style: nsgocore.Style{
			Width:          nsgocore.Pt(26),
			Height:         nsgocore.Pt(26),
			CornerRadius:   7,
			BorderCurve:    nsgocore.BorderCurveContinuous,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
			FlexShrink:     nsgocore.NoShrink,
		},
		StyleFunc: func() nsgocore.Style {
			if disabled != nil && disabled() {
				return nsgocore.Style{Opacity: nsgocore.Alpha(0.32)}
			}
			return nsgocore.Style{
				Cursor: nsgocore.CursorPointer,
				Hover:  &nsgocore.Style{Background: colors.Hover()},
			}
		},
		OnPress: func(nsgocore.PressEvent) {
			if disabled != nil && disabled() {
				return
			}
			if onPress != nil {
				onPress()
			}
		},
		Children: []nsgocore.Node{
			icons.Node(iconFn, size, func() nsgocore.Color {
				return colors.Text()
			}),
		},
	}
}

func renderPluginWindowDragBar(cx *nsgocore.Scope, host *Host, tr *i18n.Bundle, pl *plugin.Plugin, sess *pluginWindowSession, layout func() appui.ShellLayout) nsgocore.Node {
	colors := ui.ColorsOf(cx)

	leftCluster := nsgocore.View{
		Desktop: nsgocore.DesktopViewProps{WindowDrag: nsgocore.WindowDragOff},
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			Gap:        7,
			FlexShrink: nsgocore.NoShrink,
		},
		Children: []nsgocore.Node{
			pluginChromeIconBtn(cx, "plugin-window-toggle-sidebar", tr.T("pluginWindow.toggleSidebar"), icons.SidebarLeft, 14, nil, func() {
				sess.sidebarOpen.Set(!sess.sidebarOpen.Get())
			}),
			nsgocore.View{
				Style: nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(14), FlexShrink: nsgocore.NoShrink},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{Background: colors.Border()}
				},
			},
			renderPluginIcon(cx, host, pl.Manifest.ID, pl, 20, 11, 6),
			appui.Text(pl.Manifest.Name, 12.5, ui.Semibold, colors.Text),
			nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				tab, ok := sess.activeTab()
				if !ok {
					return nil
				}
				pageTitle := pluginTabDisplayTitle(tab)
				if pageTitle == "" || pageTitle == strings.TrimSpace(pl.Manifest.Name) {
					return nil
				}
				return nsgocore.View{
					Style: nsgocore.Style{
						Direction:  nsgocore.Row,
						AlignItems: nsgocore.AlignCenter,
						Gap:        6,
					},
					Children: []nsgocore.Node{
						appui.Text("/", 12, ui.Regular, func() nsgocore.Color { return colors.Muted().Faded(0.6) }),
						nsgocore.View{
							Style: nsgocore.Style{MaxWidth: nsgocore.Pt(240), Overflow: nsgocore.Hidden},
							Children: []nsgocore.Node{
								nsgocore.Text{
									Content:   pageTitle,
									MaxLines:  1,
									Style:     nsgocore.Style{FontSize: 12.5, FontWeight: ui.Medium},
									StyleFunc: appui.Colored(colors.Muted),
								},
							},
						},
					},
				}
			}),
		},
	}

	rightCluster := nsgocore.View{
		Desktop: nsgocore.DesktopViewProps{WindowDrag: nsgocore.WindowDragOff},
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			Gap:        2,
			FlexShrink: nsgocore.NoShrink,
		},
		Children: []nsgocore.Node{
			nsgocore.Show{
				When: func() bool {
					tab, ok := sess.activeTab()
					return ok && isRemotePluginTab(tab)
				},
				Then: func(cx *nsgocore.Scope) nsgocore.Node {
					return nsgocore.View{
						Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 1},
						Children: []nsgocore.Node{
							pluginChromeIconBtn(cx, "plugin-window-back", tr.T("pluginWindow.back"), icons.ChevronLeft, 13.5, func() bool {
								tab, ok := sess.activeTab()
								return !ok || !tab.CanGoBack.Get()
							}, func() {
								if tab, ok := sess.activeTab(); ok && tab.WebRef != nil {
									tab.WebRef.GoBack()
								}
							}),
							pluginChromeIconBtn(cx, "plugin-window-forward", tr.T("pluginWindow.forward"), icons.ChevronRight, 13.5, func() bool {
								tab, ok := sess.activeTab()
								return !ok || !tab.CanGoForward.Get()
							}, func() {
								if tab, ok := sess.activeTab(); ok && tab.WebRef != nil {
									tab.WebRef.GoForward()
								}
							}),
						},
					}
				},
			},
			pluginChromeIconBtn(cx, "plugin-window-reload", tr.T("pluginWindow.reload"), icons.RefreshCw, 13, nil, func() {
				if tab, ok := sess.activeTab(); ok && tab.WebRef != nil {
					tab.WebRef.Reload()
				}
			}),
			nsgocore.View{
				Style: nsgocore.Style{Width: nsgocore.Pt(1), Height: nsgocore.Pt(14), Margin: nsgocore.Edges{Left: 3, Right: 3}},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{Background: colors.Border()}
				},
			},
			renderPluginWindowMoreMenu(cx, host, tr, sess),
		},
	}

	return nsgocore.View{
		TestID:  "plugin-window-drag-bar",
		Desktop: nsgocore.DesktopViewProps{WindowDrag: nsgocore.WindowDragOn},
		StyleFunc: func() nsgocore.Style {
			safe := nsgocore.Insets(cx)
			rightPad := nsgocore.Points(12) + desktop.TitleBar(cx).Right
			st := nsgocore.Style{
				FlexShrink: nsgocore.NoShrink,
				Direction:  nsgocore.Row,
				AlignItems: nsgocore.AlignCenter,
				Gap:        8,
				Height:     nsgocore.Pt(pluginWindowDragBarHeight + safe.Top),
				Padding:    nsgocore.Edges{Top: safe.Top, Left: pluginWindowControlsStart(cx), Right: rightPad},
			}
			if layout() == appui.ShellLayoutPlain {
				st.Background = ui.Mix(colors.Background(), colors.Text(), 0.025)
				st.Borders = nsgocore.Edges{Bottom: 1}
				st.BorderColors = nsgocore.EdgeColors{Bottom: colors.Border()}
			}
			return st
		},
		Children: []nsgocore.Node{
			leftCluster,
			nsgocore.View{
				TestID:  "plugin-window-drag-space",
				Desktop: nsgocore.DesktopViewProps{WindowDrag: nsgocore.WindowDragOn},
				Style:   nsgocore.Style{FlexGrow: 1, Height: nsgocore.Pct(100)},
			},
			rightCluster,
		},
	}
}

func renderPluginWindowMoreMenu(cx *nsgocore.Scope, host *Host, tr *i18n.Bundle, sess *pluginWindowSession) nsgocore.Node {
	glass := func() bool { return host != nil && host.prefs != nil && host.prefs.Get().VibrancyHeader }
	return appui.Popover(cx, glass, appui.PopoverSpec{
		TestID: "plugin-window-menu",
		Open:   sess.menuOpen.Get,
		OnOpenChange: func(open bool, _ base.Reason) {
			sess.menuOpen.Set(open)
		},
		Width: 210,
		Gap:   2,
		Trigger: appui.ButtonFor(cx, appui.ButtonSpec{
			TestID:  "plugin-window-more",
			Label:   tr.T("pluginWindow.moreActions"),
			Variant: ui.ButtonGhost,
			Size:    ui.SizeSmall,
			Icon:    icons.Ellipsis,
			Style: nsgocore.Style{
				Width:   nsgocore.Pt(26),
				Height:  nsgocore.Pt(26),
				Padding: nsgocore.All(0),
			},
		}),
		Children: []nsgocore.Node{
			nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				colors := ui.ColorsOf(cx)
				menuRow := func(testID, label string, icon func() *icons.Icon, danger bool, onSelect func()) nsgocore.Node {
					fg := colors.Text
					if danger {
						fg = colors.Danger
					}
					return nsgocore.View{
						TestID: testID,
						Label:  label,
						Role:   nsgocore.RoleButton,
						OnPress: func(nsgocore.PressEvent) {
							if onSelect != nil {
								onSelect()
							}
						},
						Style: nsgocore.Style{
							Direction:    nsgocore.Row,
							AlignItems:   nsgocore.AlignCenter,
							Height:       nsgocore.Pt(31),
							Padding:      nsgocore.Symmetric(0, 9),
							CornerRadius: 7,
							Gap:          8,
							Cursor:       nsgocore.CursorPointer,
						},
						StyleFunc: func() nsgocore.Style {
							return nsgocore.Style{Hover: &nsgocore.Style{Background: colors.Hover()}}
						},
						Children: []nsgocore.Node{
							icons.Node(icon, 14, fg),
							nsgocore.Text{
								Content:   label,
								MaxLines:  1,
								Style:     nsgocore.Style{FontSize: 12.5, FlexGrow: 1},
								StyleFunc: appui.Colored(fg),
							},
						},
					}
				}
				tab, hasTab := sess.activeTab()
				pinLabel := tr.T("pluginWindow.pinTab")
				if hasTab && tab.Pinned {
					pinLabel = tr.T("pluginWindow.unpinTab")
				}
				items := []nsgocore.Node{
					menuRow("plugin-window-menu-reload", tr.T("pluginWindow.reload"), icons.RefreshCw, false, func() {
						sess.menuOpen.Set(false)
						if t, ok := sess.activeTab(); ok && t.WebRef != nil {
							t.WebRef.Reload()
						}
					}),
					menuRow("plugin-window-menu-pin", pinLabel, icons.Bookmark, false, func() {
						sess.menuOpen.Set(false)
						if t, ok := sess.activeTab(); ok {
							sess.togglePinTab(t.ID)
						}
					}),
					menuRow("plugin-window-menu-sidebar", tr.T("pluginWindow.toggleSidebar"), icons.SidebarLeft, false, func() {
						sess.menuOpen.Set(false)
						sess.sidebarOpen.Set(!sess.sidebarOpen.Get())
					}),
				}
				if hasTab && isRemotePluginTab(tab) {
					interceptLabel := tr.T("pluginWindow.interceptDownloads")
					iconFn := icons.Download
					if sess.interceptDownloads.Get() {
						iconFn = icons.Check
					}
					items = append(items,
						nsgocore.View{Style: nsgocore.Style{Height: nsgocore.Pt(1), Margin: nsgocore.Edges{Top: 3, Bottom: 3, Left: 6, Right: 6}}, StyleFunc: func() nsgocore.Style { return nsgocore.Style{Background: colors.Border()} }},
						menuRow("plugin-window-menu-external", tr.T("pluginWindow.openInBrowser"), icons.ExternalLink, false, func() {
							sess.menuOpen.Set(false)
							if u := strings.TrimSpace(tab.CurrentURL.Get()); u != "" {
								_ = core.OpenExternalURL(u)
							}
						}),
						menuRow("plugin-window-menu-intercept", interceptLabel, iconFn, false, func() {
							sess.interceptDownloads.Set(!sess.interceptDownloads.Get())
							sess.menuOpen.Set(false)
						}),
					)
				}
				items = append(items,
					nsgocore.View{Style: nsgocore.Style{Height: nsgocore.Pt(1), Margin: nsgocore.Edges{Top: 3, Bottom: 3, Left: 6, Right: 6}}, StyleFunc: func() nsgocore.Style { return nsgocore.Style{Background: colors.Border()} }},
					menuRow("plugin-window-menu-settings", tr.T("pluginWindow.pluginSettings"), icons.Settings, false, func() {
						sess.menuOpen.Set(false)
						_ = host.OpenWindow(core.WindowSpec{Name: "settings"})
					}),
				)
				return nsgocore.View{Style: nsgocore.Style{Gap: 1}, Children: items}
			}),
		},
	})
}

func renderPluginWindowSidebar(cx *nsgocore.Scope, host *Host, tr *i18n.Bundle, sess *pluginWindowSession, layout func() appui.ShellLayout) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	motionMode := func() appui.MotionMode {
		if host == nil || host.prefs == nil {
			return appui.MotionDefault
		}
		return appui.MotionMode(host.prefs.Get().MotionMode)
	}

	wasOpen := nsgocore.Untracked(cx, sess.sidebarOpen.Get)
	var initialReveal nsgocore.Points
	if wasOpen {
		initialReveal = 1
	}
	reveal := nsgocore.NewSignal(cx, initialReveal)
	var stop func()
	cx.Effect(func() {
		open := sess.sidebarOpen.Get()
		if open == wasOpen {
			return
		}
		wasOpen = open
		cx.Untrack(func() {
			if stop != nil {
				stop()
				stop = nil
			}
			var to nsgocore.Points
			if open {
				to = 1
			}
			from := reveal.Get()
			if appui.ResolveReducedMotion(cx, motionMode, nil) {
				reveal.Set(to)
				return
			}
			stop = cx.Animate(appui.PanelSlideDuration, nsgocore.EaseInOut, func(p float64) {
				reveal.Set(from + (to-from)*nsgocore.Points(p))
			})
		})
	})

	var dragStart nsgocore.Points
	resizeHandle := nsgocore.View{
		TestID: "plugin-window-sidebar-resize",
		Style: nsgocore.Style{
			Position: nsgocore.Absolute,
			Top:      nsgocore.Pt(0),
			Bottom:   nsgocore.Pt(0),
			Right:    nsgocore.Pt(0),
			Width:    nsgocore.Pt(6),
			ZIndex:   5,
			Cursor:   nsgocore.CursorColResize,
		},
		StyleFunc: func() nsgocore.Style {
			if !sess.sidebarOpen.Get() {
				return nsgocore.Style{Visibility: nsgocore.VisibilityHidden, PointerEvents: nsgocore.PointerEventsNone}
			}
			return nsgocore.Style{
				Visibility:    nsgocore.VisibilityVisible,
				PointerEvents: nsgocore.PointerEventsOn,
			}
		},
		OnPan: func(ev nsgocore.PanEvent) {
			if !sess.sidebarOpen.Get() {
				return
			}
			switch ev.Phase {
			case nsgocore.GestureBegan:
				dragStart = sess.sidebarWidth.Get()
			case nsgocore.GestureChanged:
				next := clampPluginSidebarWidth(dragStart + ev.Translation.X)
				sess.sidebarWidth.Set(next)
			case nsgocore.GestureEnded:
				next := clampPluginSidebarWidth(dragStart + ev.Translation.X)
				sess.sidebarWidth.Set(next)
				if host != nil {
					host.UpdatePrefs(func(p *Prefs) {
						p.PluginSidebarWidth = float64(next)
					})
				}
			}
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style: nsgocore.Style{
					Position: nsgocore.Absolute,
					Top:      nsgocore.Pt(0),
					Bottom:   nsgocore.Pt(0),
					Right:    nsgocore.Pt(0),
					Width:    nsgocore.Pt(2),
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{
						Hover: &nsgocore.Style{Background: colors.Accent().Faded(0.45)},
					}
				},
			},
		},
	}

	buildRow := func(tab pluginWindowTab, totalCount int) nsgocore.Node {
		t := tab
		isActive := func() bool { return sess.activeTabID.Get() == t.ID }
		title := pluginTabDisplayTitle(t)

		var tile nsgocore.Node
		tileChildren := make([]nsgocore.Node, 0, 2)
		if t.Pinned {
			tileChildren = append(tileChildren, icons.Node(icons.Bookmark, 13, func() nsgocore.Color {
				if isActive() {
					return colors.Accent()
				}
				return colors.Muted()
			}))
		} else {
			tileChildren = append(tileChildren, appui.Text(pluginTabMonogram(title), 11.5, ui.Semibold, func() nsgocore.Color {
				return nsgocore.RGB(0xFFFFFF)
			}))
		}
		if t.Badge > 0 {
			tileChildren = append(tileChildren, nsgocore.View{
				TestID: "plugin-tab-badge-" + t.ID,
				Style: nsgocore.Style{
					Position:       nsgocore.Absolute,
					Top:            nsgocore.Pt(-4),
					Right:          nsgocore.Pt(-4),
					MinWidth:       nsgocore.Pt(15),
					Height:         nsgocore.Pt(15),
					Padding:        nsgocore.Edges{Left: 3, Right: 3},
					CornerRadius:   8,
					Background:     colors.Accent(),
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
					ZIndex:         2,
				},
				Children: []nsgocore.Node{
					appui.Text(fmt.Sprintf("%d", t.Badge), 9.5, ui.Bold, func() nsgocore.Color {
						return nsgocore.RGB(0xFFFFFF)
					}),
				},
			})
		}

		tile = nsgocore.View{
			TestID: "plugin-tab-icon-" + t.ID,
			Style: nsgocore.Style{
				Width:          nsgocore.Pt(28),
				Height:         nsgocore.Pt(28),
				CornerRadius:   8,
				BorderCurve:    nsgocore.BorderCurveContinuous,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				FlexShrink:     nsgocore.NoShrink,
			},
			StyleFunc: func() nsgocore.Style {
				if t.Pinned {
					bg := ui.Mix(colors.Background(), colors.Text(), 0.05)
					if isActive() {
						bg = colors.Accent().Faded(0.12)
					}
					return nsgocore.Style{
						Background:  bg,
						BorderWidth: 1,
						BorderColor: colors.Border().Faded(0.75),
					}
				}
				return nsgocore.Style{Background: t.Color}
			},
			Children: tileChildren,
		}

		rowChildren := []nsgocore.Node{
			tile,
			nsgocore.View{
				Style: nsgocore.Style{
					FlexGrow:   1,
					FlexShrink: nsgocore.Shrink(1),
					MinWidth:   nsgocore.Pt(0),
					Overflow:   nsgocore.Hidden,
				},
				StyleFunc: func() nsgocore.Style {
					r := reveal.Get()
					st := nsgocore.Style{Opacity: nsgocore.Alpha(float32(r))}
					if r <= 0.02 {
						st.Visibility = nsgocore.VisibilityHidden
					}
					return st
				},
				Children: []nsgocore.Node{
					nsgocore.Text{
						Content:  title,
						MaxLines: 1,
						Style:    nsgocore.Style{FontSize: 12.5, FontWeight: ui.Medium},
						StyleFunc: func() nsgocore.Style {
							if isActive() {
								return nsgocore.Style{Color: colors.Text()}
							}
							return nsgocore.Style{Color: colors.Muted()}
						},
					},
				},
			},
		}

		if totalCount > 1 {
			rowChildren = append(rowChildren, nsgocore.View{
				TestID: "plugin-tab-close-" + t.ID,
				Label:  tr.T("pluginWindow.closeTab"),
				Role:   nsgocore.RoleButton,
				Style: nsgocore.Style{
					Width:          nsgocore.Pt(18),
					Height:         nsgocore.Pt(18),
					CornerRadius:   4,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
					FlexShrink:     nsgocore.NoShrink,
				},
				StyleFunc: func() nsgocore.Style {
					r := reveal.Get()
					st := nsgocore.Style{Opacity: nsgocore.Alpha(float32(r))}
					if !sess.sidebarOpen.Get() || r <= 0.02 {
						st.Visibility = nsgocore.VisibilityHidden
						st.PointerEvents = nsgocore.PointerEventsNone
					}
					return st
				},
				OnPress: func(nsgocore.PressEvent) {
					sess.closeTab(t.ID)
				},
				Children: []nsgocore.Node{
					icons.Node(icons.X, 10.5, colors.Muted),
				},
			})
		}

		return nsgocore.View{
			TestID: "plugin-tab-" + t.ID,
			Label:  title,
			Role:   nsgocore.RoleButton,
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Gap:          8,
				Height:       nsgocore.Pt(40),
				Padding:      nsgocore.Edges{Left: 5, Right: 5},
				BorderWidth:  1,
				CornerRadius: 10,
				BorderCurve:  nsgocore.BorderCurveContinuous,
				Overflow:     nsgocore.Hidden,
			},
			StyleFunc: func() nsgocore.Style {
				if isActive() {
					st := nsgocore.Style{
						Background:  colors.Background(),
						BorderColor: colors.Border().Faded(0.85),
						Cursor:      nsgocore.CursorPointer,
					}
					if cx.Dark() {
						st.Background = ui.White(0.09)
					} else {
						st.Shadows = []nsgocore.BoxShadow{
							{Offset: nsgocore.Point{Y: 1}, Blur: 3, Color: ui.Black(0.05)},
						}
					}
					return st
				}
				return nsgocore.Style{
					BorderColor: nsgocore.Transparent,
					Cursor:      nsgocore.CursorPointer,
					Hover:       &nsgocore.Style{Background: colors.Hover()},
				}
			},
			OnPress: func(nsgocore.PressEvent) {
				sess.selectTab(t.ID)
			},
			Children: rowChildren,
		}
	}

	list := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		allTabs := sess.tabs.Get()
		var pinned, open []pluginWindowTab
		for _, tab := range allTabs {
			if tab.Pinned {
				pinned = append(pinned, tab)
			} else {
				open = append(open, tab)
			}
		}

		sections := make([]nsgocore.Node, 0, 3)
		if len(pinned) > 0 {
			pRows := make([]nsgocore.Node, 0, len(pinned)+1)
			pRows = append(pRows, nsgocore.View{
				StyleFunc: func() nsgocore.Style {
					r := reveal.Get()
					return nsgocore.Style{
						Height:   nsgocore.Pt(18 * r),
						Opacity:  nsgocore.Alpha(float32(r)),
						Overflow: nsgocore.Hidden,
						Padding:  nsgocore.Edges{Left: 8, Right: 8},
					}
				},
				Children: []nsgocore.Node{
					appui.Text(tr.T("pluginWindow.pinned"), 10.5, ui.Medium, colors.Muted),
				},
			})
			for _, t := range pinned {
				pRows = append(pRows, buildRow(t, len(allTabs)))
			}
			sections = append(sections, nsgocore.View{
				TestID:   "plugin-tabs-pinned",
				Style:    nsgocore.Style{Gap: 4},
				Children: pRows,
			})
			if len(open) > 0 {
				sections = append(sections, nsgocore.View{
					StyleFunc: func() nsgocore.Style {
						r := reveal.Get()
						return nsgocore.Style{
							Height:     nsgocore.Pt(1),
							Margin:     nsgocore.Edges{Top: 4 + 2*(1-r), Bottom: 4 + 2*(1-r), Left: 8, Right: 8},
							Background: colors.Border().Faded(0.85),
						}
					},
				})
			}
		}

		oRows := make([]nsgocore.Node, 0, len(open)+1)
		oRows = append(oRows, nsgocore.View{
			StyleFunc: func() nsgocore.Style {
				r := reveal.Get()
				return nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					Height:         nsgocore.Pt(18 * r),
					Opacity:        nsgocore.Alpha(float32(r)),
					Overflow:       nsgocore.Hidden,
					Padding:        nsgocore.Edges{Left: 8, Right: 8},
				}
			},
			Children: []nsgocore.Node{
				appui.Text(tr.T("pluginWindow.openPages"), 10.5, ui.Medium, colors.Muted),
				appui.Text(fmt.Sprintf("%d", len(open)), 10.5, ui.Regular, colors.Muted),
			},
		})
		for _, t := range open {
			oRows = append(oRows, buildRow(t, len(allTabs)))
		}
		sections = append(sections, nsgocore.View{
			TestID:   "plugin-tabs-open",
			Style:    nsgocore.Style{Gap: 4},
			Children: oRows,
		})

		return nsgocore.View{
			TestID: "plugin-window-sidebar",
			StyleFunc: func() nsgocore.Style {
				padX := nsgocore.Points(6)
				if layout() == appui.ShellLayoutInset {
					padX = 0
				}
				return nsgocore.Style{
					FlexGrow: 1,
					Height:   nsgocore.Pct(100),
					Padding:  nsgocore.Edges{Top: 8, Left: padX, Right: padX, Bottom: 8},
					Gap:      2,
					Overflow: nsgocore.Hidden,
				}
			},
			Children: sections,
		}
	})

	return nsgocore.View{
		TestID: "plugin-window-sidebar-slot",
		StyleFunc: func() nsgocore.Style {
			r := reveal.Get()
			targetW := sess.sidebarWidth.Get()
			l := layout()
			railW := pluginWindowRailWidth
			if l == appui.ShellLayoutInset {
				railW = pluginWindowInsetRailWidth
			}
			w := railW + (targetW-railW)*r
			st := nsgocore.Style{
				Width:      nsgocore.Pt(w),
				FlexShrink: nsgocore.NoShrink,
				Height:     nsgocore.Pct(100),
				Overflow:   nsgocore.Hidden,
			}
			if l == appui.ShellLayoutPlain {
				st.Background = ui.Mix(colors.Background(), colors.Text(), 0.025)
				st.Borders = nsgocore.Edges{Right: 1}
				st.BorderColors = nsgocore.EdgeColors{Right: colors.Border()}
			} else if l == appui.ShellLayoutFramed {
				st.Background = ui.Mix(colors.Background(), colors.Text(), 0.02)
				st.Borders = nsgocore.Edges{Right: 1}
				st.BorderColors = nsgocore.EdgeColors{Right: colors.Border()}
			}
			return st
		},
		Children: []nsgocore.Node{
			list,
			resizeHandle,
		},
	}
}

func renderPluginWindowSheet(cx *nsgocore.Scope, host *Host, tr *i18n.Bundle, pl *plugin.Plugin, sess *pluginWindowSession, layout func() appui.ShellLayout) nsgocore.Node {
	colors := ui.ColorsOf(cx)

	webStack := nsgocore.View{
		TestID: "plugin-window-webview-stack",
		Style:  ui.FillRest,
		Children: []nsgocore.Node{
			nsgocore.Each(sess.tabs.Get, func(t pluginWindowTab) string { return t.ID }, func(cx *nsgocore.Scope, tabGet func() pluginWindowTab, _ func() int) nsgocore.Node {
				tab := tabGet()
				if isNativePluginTab(tab) {
					return nsgocore.View{
						TestID: "plugin-webview-pane-" + tab.ID,
						Style: nsgocore.Style{
							Position: nsgocore.Absolute,
							Top:      nsgocore.Pt(0),
							Left:     nsgocore.Pt(0),
							Right:    nsgocore.Pt(0),
							Bottom:   nsgocore.Pt(0),
						},
						StyleFunc: func() nsgocore.Style {
							if sess.activeTabID.Get() == tab.ID {
								return nsgocore.Style{ZIndex: 2, Visibility: nsgocore.VisibilityVisible}
							}
							return nsgocore.Style{ZIndex: 1, Visibility: nsgocore.VisibilityHidden}
						},
						Children: []nsgocore.Node{
							renderNativePluginWindowPane(cx, host, pl, tab),
						},
					}
				}
				var source nsgocore.WebSource
				var injected string
				var onMsg func(string)
				var onDownload func(nsgocore.WebDownload)

				if tab.Entry.Entry != "" {
					_ = cx.ServeSchemeRequest("bowerplugin", func(r *nsgocore.WebSchemeRequest) *nsgocore.WebSchemeResponse {
						return servePluginSchemeRequest(host, pl, tab.Item, r)
					})
					source = nsgocore.WebSrc(buildPluginEntryURL(tab.Entry.Entry))
					injected = pluginAPIFetchShimJS
					onMsg = func(data string) {
						handlePluginAPIBridgeMessage(host, pl, tab.Item, tab.WebRef, data)
					}
				} else if tab.Entry.URL != "" {
					source = nsgocore.WebSrc(tab.Entry.URL)
					if tab.Entry.InterceptDownloads {
						tabID := tab.ID
						onDownload = func(dl nsgocore.WebDownload) {
							handlePluginWindowDownload(host, sess, tabID, dl)
						}
					}
				}

				updateNav := func(nav nsgocore.WebNavigation) {
					if nav.URL != "" {
						tab.CurrentURL.Set(nav.URL)
					}
					if strings.TrimSpace(nav.Title) != "" {
						tab.PageTitle.Set(strings.TrimSpace(nav.Title))
					}
					tab.CanGoBack.Set(nav.CanGoBack)
					tab.CanGoForward.Set(nav.CanGoForward)
					tab.Loading.Set(nav.Loading)
				}

				onOpenWindow := func(req nsgocore.WebWindowRequest) {
					raw := strings.TrimSpace(req.URL)
					if raw == "" {
						return
					}
					parsed, err := url.Parse(raw)
					if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") {
						return
					}
					if isRemotePluginTab(tab) {
						nextEntry := tab.Entry
						nextEntry.URL = raw
						nextEntry.Title = pluginWindowHostLabel(raw)
						if sc := sess.scope(); sc != nil {
							sess.addTab(sc, nextEntry, core.Item{})
						}
						return
					}
					_ = core.OpenExternalURL(raw)
				}

				return nsgocore.View{
					TestID: "plugin-webview-pane-" + tab.ID,
					Style: nsgocore.Style{
						Position: nsgocore.Absolute,
						Top:      nsgocore.Pt(0),
						Left:     nsgocore.Pt(0),
						Right:    nsgocore.Pt(0),
						Bottom:   nsgocore.Pt(0),
					},
					StyleFunc: func() nsgocore.Style {
						if sess.activeTabID.Get() == tab.ID {
							return nsgocore.Style{ZIndex: 2, Visibility: nsgocore.VisibilityVisible}
						}
						return nsgocore.Style{ZIndex: 1, Visibility: nsgocore.VisibilityHidden}
					},
					Children: []nsgocore.Node{
						nsgocore.WebView{
							TestID:                          "plugin-window-webview",
							Ref:                             tab.WebRef,
							Source:                          source,
							Incognito:                       tab.Entry.Entry != "",
							InjectedJavaScriptBeforeContent: injected,
							OnMessage:                       onMsg,
							OnDownload:                      onDownload,
							OnLoadStart:                     updateNav,
							OnLoad:                          updateNav,
							OnNavigationStateChange:         updateNav,
							OnOpenWindow:                    onOpenWindow,
							Style:                           ui.FillRest,
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{Background: colors.Background()}
							},
						},
					},
				}
			}),
		},
	}

	return nsgocore.View{
		TestID: "plugin-window-sheet",
		StyleFunc: func() nsgocore.Style {
			l := layout()
			st := ui.FillRest.Merge(nsgocore.Style{
				Background: colors.Background(),
				Overflow:   nsgocore.Hidden,
			})
			if l == appui.ShellLayoutInset {
				st.CornerRadius = pluginWindowSheetRadius
				st.BorderCurve = nsgocore.BorderCurveContinuous
				st.BorderWidth = 1
				st.BorderColor = colors.Border()
				st.Shadows = []nsgocore.BoxShadow{
					{Offset: nsgocore.Point{Y: 1}, Blur: 3, Color: ui.Black(0.04)},
				}
			}
			return st
		},
		Children: []nsgocore.Node{
			webStack,
		},
	}
}

func (h *Host) pluginDownloadTarget() (*core.Service, *Workspace, ingest.Destination) {
	if h == nil {
		return nil, nil, ingest.RootDestination()
	}
	_, ws := h.activeWorkspace()
	svc := h.svc
	if ws != nil && ws.svc != nil {
		svc = ws.svc
	}
	dest := ingest.RootDestination()
	if ws != nil && !ws.IsRemote() && ws.nav != nil && ws.nav.Get() == NavFolder && ws.folderID != nil {
		if fid := strings.TrimSpace(ws.folderID.Get()); fid != "" {
			dest = ingest.FolderDestination(fid)
		}
	}
	return svc, ws, dest
}

func handlePluginWindowDownload(host *Host, sess *pluginWindowSession, tabID string, dl nsgocore.WebDownload) {
	if host == nil || sess == nil || !sess.interceptDownloads.Get() {
		return
	}
	if dl.State != nsgocore.WebDownloadFinished || strings.TrimSpace(dl.Path) == "" {
		return
	}
	svc, targetWS, dest := host.pluginDownloadTarget()
	if svc == nil {
		return
	}
	go func(path string) {
		res, err := IngestPathsWithPluginHost(svc, host.pluginHost, []string{path}, dest)
		host.Post(func() {
			ws := targetWS
			if ws == nil {
				ws = host.ensureMainWorkspace()
			}
			if err != nil && len(res.ImportedItems) == 0 {
				if ws != nil {
					ws.Toast(ui.ToastError, err.Error())
				}
				return
			}
			if len(res.ImportedItems) > 0 {
				sess.incrementTabBadge(tabID)
				if ws != nil {
					ws.RefreshAll()
					ws.Toast(ui.ToastSuccess, res.ImportedItems[0].Name)
				}
			}
		})
	}(dl.Path)
}
