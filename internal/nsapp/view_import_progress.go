package nsapp

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/pkg/aisearch"
	"bowerbird/pkg/ingest"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type ImportProgressPhase string

const (
	ImportPhaseIdle        ImportProgressPhase = ""
	ImportPhasePreparing   ImportProgressPhase = "preparing"
	ImportPhaseResolving   ImportProgressPhase = "resolving"
	ImportPhaseDownloading ImportProgressPhase = "downloading"
	ImportPhaseImporting   ImportProgressPhase = "importing"
)

type ImportProgressState struct {
	Active        bool
	Phase         ImportProgressPhase
	Current       int
	Total         int
	Percent       float32
	Indeterminate bool
	Detail        string
}

type BottomProgressAction struct {
	TestID  string
	Label   string
	Icon    func() *icons.Icon
	Variant ui.ButtonVariant
	OnPress func()
}

type BottomProgressItem struct {
	ID           string
	TestIDPrefix string
	Active       bool
	Icon         func() *icons.Icon
	IconColor    func(ui.Colors) nsgocore.Color
	Title        string
	ShowProgress bool
	Percent      float32
	CountText    string
	Actions      []BottomProgressAction
}

type BottomProgressProvider func(host *Host, ws *Workspace, tr *i18n.Bundle) (BottomProgressItem, bool)

func (w *Workspace) RegisterBottomProgressProvider(provider BottomProgressProvider) {
	if w == nil || provider == nil {
		return
	}
	w.progressProvidersMu.Lock()
	w.progressProviders = append(w.progressProviders, provider)
	w.progressProvidersMu.Unlock()
	if w.progressRev != nil {
		w.postUI(func() {
			if w.progressRev != nil {
				w.progressRev.Set(w.progressRev.Get() + 1)
			}
		})
	}
}

func (w *Workspace) SetBottomProgress(item BottomProgressItem) {
	if w == nil || w.customProgress == nil || strings.TrimSpace(item.ID) == "" {
		return
	}
	item.Active = true
	w.postUI(func() {
		if w.customProgress == nil {
			return
		}
		cur := slices.Clone(w.customProgress.Get())
		for i := range cur {
			if cur[i].ID == item.ID {
				cur[i] = item
				w.customProgress.Set(cur)
				return
			}
		}
		cur = append(cur, item)
		w.customProgress.Set(cur)
	})
}

func (w *Workspace) ClearBottomProgress(id string) {
	if w == nil || w.customProgress == nil || strings.TrimSpace(id) == "" {
		return
	}
	w.postUI(func() {
		if w.customProgress == nil {
			return
		}
		cur := w.customProgress.Get()
		next := make([]BottomProgressItem, 0, len(cur))
		changed := false
		for _, item := range cur {
			if item.ID == id {
				changed = true
				continue
			}
			next = append(next, item)
		}
		if changed {
			w.customProgress.Set(next)
		}
	})
}

func importPhaseFromStage(stage string) ImportProgressPhase {
	switch strings.ToLower(strings.TrimSpace(stage)) {
	case "resolving":
		return ImportPhaseResolving
	case "downloading":
		return ImportPhaseDownloading
	case "importing":
		return ImportPhaseImporting
	default:
		return ImportPhasePreparing
	}
}

func clampImportPercent(p float32) float32 {
	if p < 0 {
		return 0
	}
	if p > 100 {
		return 100
	}
	return p
}

func (w *Workspace) beginImportProgress(st ImportProgressState) uint64 {
	if w == nil {
		return 0
	}
	w.localImports.Add(1)
	token := w.importSeq.Add(1)
	w.activeImportID.Store(token)
	st.Active = true
	st.Indeterminate = false
	st.Percent = clampImportPercent(st.Percent)
	if st.Percent <= 0 {
		st.Percent = 8
	}
	w.postUI(func() {
		if w.importProgress != nil && w.activeImportID.Load() == token {
			w.importProgress.Set(st)
		}
	})
	return token
}

func (w *Workspace) updateImportProgress(token uint64, st ImportProgressState) {
	if w == nil || token == 0 || w.activeImportID.Load() != token {
		return
	}
	st.Active = true
	st.Indeterminate = false
	st.Percent = clampImportPercent(st.Percent)
	w.postUI(func() {
		if w.importProgress != nil && w.activeImportID.Load() == token {
			prev := w.importProgress.Get()
			if prev.Active && st.Percent < prev.Percent {
				st.Percent = prev.Percent
			}
			w.importProgress.Set(st)
		}
	})
}

func (w *Workspace) updateImportProgressFromIngest(token uint64, ev ingest.ProgressEvent) {
	phase := importPhaseFromStage(ev.Stage)
	pct := float32(15)
	if ev.Total > 1 && ev.Current > 0 {
		pct = 10 + float32(ev.Current-1)/float32(ev.Total)*20
	}
	w.updateImportProgress(token, ImportProgressState{
		Active:  true,
		Phase:   phase,
		Current: ev.Current,
		Total:   ev.Total,
		Percent: pct,
		Detail:  ev.Detail,
	})
}

func (w *Workspace) endImportProgress(token uint64) {
	if w == nil || token == 0 {
		return
	}
	w.localImports.Add(-1)
	w.postUI(func() {
		if w.importProgress != nil && w.activeImportID.Load() == token {
			w.importProgress.Set(ImportProgressState{})
		}
	})
}

func (w *Workspace) handleHostImportEvent(name string, payload any) {
	if w == nil || w.importProgress == nil || w.localImports.Load() > 0 {
		return
	}
	switch name {
	case "import-started":
		total := payloadIntField(payload, "total")
		w.postUI(func() {
			if w.localImports.Load() > 0 || w.importProgress == nil {
				return
			}
			w.importProgress.Set(ImportProgressState{
				Active:  true,
				Phase:   ImportPhaseImporting,
				Total:   total,
				Percent: 8,
			})
		})
	case "import-progress":
		cur := payloadIntField(payload, "current")
		total := payloadIntField(payload, "total")
		filename := payloadStringField(payload, "filename")
		pct := float32(8)
		if total > 0 {
			pct = clampImportPercent(float32(cur) / float32(total) * 100)
		}
		w.postUI(func() {
			if w.localImports.Load() > 0 || w.importProgress == nil {
				return
			}
			prev := w.importProgress.Get()
			if prev.Active && pct < prev.Percent {
				pct = prev.Percent
			}
			w.importProgress.Set(ImportProgressState{
				Active:  true,
				Phase:   ImportPhaseImporting,
				Current: cur,
				Total:   total,
				Percent: pct,
				Detail:  filename,
			})
		})
	case "import-completed", "import-error":
		w.postUI(func() {
			if w.localImports.Load() > 0 || w.importProgress == nil {
				return
			}
			w.importProgress.Set(ImportProgressState{})
		})
	}
}

func payloadIntField(payload any, key string) int {
	m, ok := payload.(map[string]any)
	if !ok {
		return 0
	}
	switch v := m[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	default:
		return 0
	}
}

func payloadStringField(payload any, key string) string {
	m, ok := payload.(map[string]any)
	if !ok {
		return ""
	}
	s, _ := m[key].(string)
	return strings.TrimSpace(s)
}

func formatImportProgressTitle(tr *i18n.Bundle) string {
	return tr.T("importing.importingShort")
}

func formatImportProgressCount(st ImportProgressState) string {
	pct := int(math.Round(float64(clampImportPercent(st.Percent))))
	if st.Total > 1 {
		return fmt.Sprintf("%d/%d · %d%%", st.Current, st.Total, pct)
	}
	return fmt.Sprintf("%d%%", pct)
}

func importProgressIcon(phase ImportProgressPhase) func() *icons.Icon {
	switch phase {
	case ImportPhaseResolving:
		return icons.Sparkles
	case ImportPhaseDownloading:
		return icons.Download
	default:
		return icons.ImagePlus
	}
}

func importBottomProgressProvider(_ *Host, ws *Workspace, tr *i18n.Bundle) (BottomProgressItem, bool) {
	if ws == nil || ws.importProgress == nil {
		return BottomProgressItem{}, false
	}
	st := ws.importProgress.Get()
	if !st.Active {
		return BottomProgressItem{}, false
	}
	return BottomProgressItem{
		ID:           "import",
		TestIDPrefix: "import-progress",
		Active:       true,
		Icon:         importProgressIcon(st.Phase),
		Title:        formatImportProgressTitle(tr),
		ShowProgress: true,
		Percent:      clampImportPercent(st.Percent),
		CountText:    formatImportProgressCount(st),
	}, true
}

func aiSearchBottomProgressProvider(host *Host, ws *Workspace, tr *i18n.Bundle) (BottomProgressItem, bool) {
	if ws == nil || !ws.AISearchActive() || ws.svc == nil || ws.aiStatus == nil {
		return BottomProgressItem{}, false
	}
	st := ws.aiStatus.Get()
	noMatch := ws.shouldRunAISearch() && st.Loaded && st.IndexedCount > 0 && !st.IndexModelMismatch && ws.aiLastMatched != nil && ws.aiLastMatched.Get() == 0
	needsStrip := !st.Loaded || st.Downloading || st.Loading || st.Indexing || st.IndexModelMismatch || (st.TotalImages > 0 && st.IndexedCount < st.TotalImages) || st.LastError != "" || noMatch
	if !needsStrip {
		return BottomProgressItem{}, false
	}
	item := BottomProgressItem{
		ID:           "ai-search",
		TestIDPrefix: "ai-progress",
		Active:       true,
		Icon:         icons.Sparkles,
		IconColor:    func(c ui.Colors) nsgocore.Color { return c.Text() },
	}
	switch {
	case st.Downloading:
		pct := float32(st.DownloadProgress * 100)
		item.Title = tr.Tf("aiSearch.bannerDownloading", map[string]any{
			"percent": int(pct),
			"done":    appui.FormatBytes(st.DownloadBytes),
			"total":   appui.FormatBytes(st.DownloadTotal),
		})
		item.ShowProgress = true
		item.Percent = clampImportPercent(pct)
		item.CountText = fmt.Sprintf("%d%%", int(math.Round(float64(clampImportPercent(pct)))))
		item.Actions = append(item.Actions, BottomProgressAction{
			TestID:  "ai-strip-cancel-dl",
			Label:   tr.T("common.cancel"),
			Icon:    icons.X,
			Variant: ui.ButtonOutline,
			OnPress: func() { ws.svc.CancelAIModelDownload() },
		})
	case !st.Downloaded:
		item.Title = tr.Tf("aiSearch.bannerNotDownloaded", map[string]any{"size": appui.FormatBytes(st.ExpectedBytes)})
		item.Actions = append(item.Actions, BottomProgressAction{
			TestID:  "ai-strip-download",
			Label:   tr.T("aiSearch.downloadShortBtn"),
			Icon:    icons.Download,
			Variant: ui.ButtonPrimary,
			OnPress: func() {
				mirror := aisearch.DefaultMirrorBaseURL
				if host != nil && host.pluginHost != nil {
					if pid := host.pluginHost.SearchProviderID(); pid != "" {
						if saved := host.pluginHost.GetSetting(pid, "mirror"); saved != "" {
							mirror = saved
						}
					}
				}
				_ = ws.svc.DownloadAIModel(mirror)
			},
		})
	case st.Loading:
		item.Title = tr.T("aiSearch.statusLoading")
	case !st.Loaded:
		item.Title = tr.T("aiSearch.bannerNeedLoad")
		item.Actions = append(item.Actions, BottomProgressAction{
			TestID:  "ai-strip-load",
			Label:   tr.T("aiSearch.loadModelBtn"),
			Icon:    icons.Sparkles,
			Variant: ui.ButtonPrimary,
			OnPress: func() {
				go func() {
					_ = ws.svc.LoadAIModel()
				}()
			},
		})
	case st.Indexing:
		var pct float32
		if st.IndexTotal > 0 {
			pct = clampImportPercent(float32(st.IndexProcessed) / float32(st.IndexTotal) * 100)
		}
		item.Title = tr.Tf("aiSearch.indexingProgress", map[string]any{
			"done":  st.IndexProcessed,
			"total": st.IndexTotal,
		})
		item.ShowProgress = true
		item.Percent = pct
		item.CountText = fmt.Sprintf("%d/%d · %d%%", st.IndexProcessed, st.IndexTotal, int(math.Round(float64(pct))))
		item.Actions = append(item.Actions, BottomProgressAction{
			TestID:  "ai-strip-stop-idx",
			Label:   tr.T("aiSearch.stopIndexBtn"),
			Icon:    icons.X,
			Variant: ui.ButtonOutline,
			OnPress: func() { ws.svc.CancelLibraryAIIndex() },
		})
	case st.IndexModelMismatch:
		item.Title = tr.Tf("aiSearch.bannerModelMismatch", map[string]any{
			"indexModel":  st.IndexModelID,
			"activeModel": st.ModelID,
		})
		item.Actions = append(item.Actions, BottomProgressAction{
			TestID:  "ai-strip-rebuild",
			Label:   tr.T("aiSearch.rebuildIndexBtn"),
			Icon:    icons.RefreshCw,
			Variant: ui.ButtonPrimary,
			OnPress: func() { _ = ws.svc.RebuildLibraryAIIndex() },
		})
	case st.TotalImages > 0 && st.IndexedCount < st.TotalImages:
		item.Title = tr.Tf("aiSearch.indexedCount", map[string]any{
			"indexed": st.IndexedCount,
			"total":   st.TotalImages,
		})
		item.Actions = append(item.Actions, BottomProgressAction{
			TestID:  "ai-strip-index",
			Label:   tr.T("aiSearch.buildIndexBtn"),
			Icon:    icons.RefreshCw,
			Variant: ui.ButtonOutline,
			OnPress: func() { _ = ws.svc.StartLibraryAIIndex() },
		})
	case noMatch:
		topPct := 0
		if ws.aiLastTopScore != nil {
			topPct = int(ws.aiLastTopScore.Get() * 100)
		}
		item.Title = tr.Tf("aiSearch.noMatchAboveThreshold", map[string]any{"top": topPct})
		if ws.AIStrictness() != core.AISearchStrictnessRelaxed {
			item.Actions = append(item.Actions, BottomProgressAction{
				TestID:  "ai-strip-relax",
				Label:   tr.T("aiSearch.switchRelaxedBtn"),
				Icon:    icons.SlidersHorizontal,
				Variant: ui.ButtonOutline,
				OnPress: func() { ws.SetAIStrictness(core.AISearchStrictnessRelaxed) },
			})
		}
	default:
		item.Title = st.LastError
	}
	if host != nil && host.pluginHost != nil {
		if pid := host.pluginHost.SearchProviderID(); pid != "" {
			item.Actions = append(item.Actions, BottomProgressAction{
				TestID:  "ai-strip-settings",
				Label:   tr.T("aiSearch.managePluginBtn"),
				Icon:    icons.Settings,
				Variant: ui.ButtonGhost,
				OnPress: func() { host.OpenPluginSettings(pid) },
			})
		}
	}
	return item, true
}

func renderBottomProgressRow(colors ui.Colors, item BottomProgressItem) nsgocore.Node {
	prefix := item.TestIDPrefix
	if prefix == "" {
		prefix = "bottom-progress-" + item.ID
	}
	iconFn := item.Icon
	if iconFn == nil {
		iconFn = icons.Sparkles
	}
	iconColorFn := func() nsgocore.Color {
		if item.IconColor != nil {
			return item.IconColor(colors)
		}
		return colors.Muted()
	}
	titleShrink := nsgocore.NoShrink
	if !item.ShowProgress {
		titleShrink = nsgocore.Shrink(1)
	}
	rowChildren := []nsgocore.Node{
		icons.Node(iconFn, 13, iconColorFn),
		nsgocore.Text{
			TestID:   prefix + "-title",
			Content:  item.Title,
			MaxLines: 1,
			Style: nsgocore.Style{
				FontSize:   12,
				FontWeight: ui.Medium,
				FlexShrink: titleShrink,
				MinWidth:   nsgocore.Pt(0),
			},
			StyleFunc: appui.Colored(colors.Text),
		},
	}
	if item.ShowProgress {
		rowChildren = append(rowChildren, nsgocore.View{
			Style: nsgocore.Style{
				FlexGrow:   1,
				FlexShrink: nsgocore.Shrink(1),
				MinWidth:   nsgocore.Pt(0),
			},
			Children: []nsgocore.Node{
				ui.Progress{
					TestID: prefix + "-track",
					Value:  func() float32 { return clampImportPercent(item.Percent) },
					Style:  nsgocore.Style{Width: nsgocore.Pct(100)},
				},
			},
		})
	} else {
		rowChildren = append(rowChildren, nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}})
	}
	if item.CountText != "" {
		rowChildren = append(rowChildren, nsgocore.Text{
			TestID:   prefix + "-count",
			Content:  item.CountText,
			MaxLines: 1,
			Style: nsgocore.Style{
				FontSize:   11,
				FontWeight: ui.Semibold,
				FlexShrink: nsgocore.NoShrink,
			},
			StyleFunc: appui.Colored(colors.Muted),
		})
	}
	if len(item.Actions) > 0 {
		btns := make([]nsgocore.Node, 0, len(item.Actions))
		for _, act := range item.Actions {
			a := act
			btns = append(btns, appui.SmallButton(a.Variant, a.TestID, a.Label, a.Icon, a.OnPress))
		}
		rowChildren = append(rowChildren, nsgocore.View{
			Style: nsgocore.Style{
				Direction:  nsgocore.Row,
				AlignItems: nsgocore.AlignCenter,
				Gap:        6,
				FlexShrink: nsgocore.NoShrink,
			},
			Children: btns,
		})
	}
	return nsgocore.View{
		TestID: prefix + "-bar",
		Style: nsgocore.Style{
			Width:     nsgocore.Pct(100),
			Direction: nsgocore.Column,
		},
		StyleFunc: func() nsgocore.Style {
			return nsgocore.Style{Background: colors.Surface()}
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				TestID: prefix + "-top-border",
				Style: nsgocore.Style{
					Width:  nsgocore.Pct(100),
					Height: nsgocore.Pt(1),
				},
				StyleFunc: appui.Filled(colors.Border),
			},
			nsgocore.View{
				TestID: prefix + "-row",
				Style: nsgocore.Style{
					Width:      nsgocore.Pct(100),
					Direction:  nsgocore.Row,
					AlignItems: nsgocore.AlignCenter,
					Padding:    nsgocore.Symmetric(8, 14),
					Gap:        10,
				},
				Children: rowChildren,
			},
		},
	}
}

func renderBottomProgressBar(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	if ws == nil {
		return nil
	}
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if ws.progressRev != nil {
			_ = ws.progressRev.Get()
		}
		ws.progressProvidersMu.RLock()
		providers := slices.Clone(ws.progressProviders)
		ws.progressProvidersMu.RUnlock()

		var activeItems []BottomProgressItem
		for _, provider := range providers {
			if item, ok := provider(host, ws, tr); ok && item.Active {
				activeItems = append(activeItems, item)
			}
		}
		if ws.customProgress != nil {
			for _, item := range ws.customProgress.Get() {
				if item.Active {
					activeItems = append(activeItems, item)
				}
			}
		}
		if len(activeItems) == 0 {
			return nil
		}
		colors := ui.ColorsOf(cx)
		rows := make([]nsgocore.Node, 0, len(activeItems))
		for _, item := range activeItems {
			rows = append(rows, renderBottomProgressRow(colors, item))
		}
		return nsgocore.View{
			TestID: "bottom-progress-container",
			Style: nsgocore.Style{
				Position:  nsgocore.Absolute,
				Left:      nsgocore.Pt(0),
				Right:     nsgocore.Pt(0),
				Bottom:    nsgocore.Pt(0),
				Direction: nsgocore.Column,
				ZIndex:    35,
			},
			Children: rows,
		}
	})
}
