package nsapp

import (
	"fmt"
	"math"
	"strings"

	"bowerbird/internal/i18n"
	"bowerbird/pkg/ingest"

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

func importProgressIcon(phase ImportProgressPhase) func() *nsgocore.SVG {
	switch phase {
	case ImportPhaseResolving:
		return icons.Sparkles
	case ImportPhaseDownloading:
		return icons.Download
	default:
		return icons.ImagePlus
	}
}

func renderImportProgressBar(cx *nsgocore.Scope, _ *Host, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	if ws == nil || ws.importProgress == nil {
		return nil
	}
	return nsgocore.Show{
		When: func() bool { return ws.importProgress.Get().Active },
		Then: func(cx *nsgocore.Scope) nsgocore.Node {
			colors := ui.ColorsOf(cx)
			return nsgocore.View{
				TestID: "import-progress-bar",
				Style: nsgocore.Style{
					Position:  nsgocore.Absolute,
					Left:      nsgocore.Pt(0),
					Right:     nsgocore.Pt(0),
					Bottom:    nsgocore.Pt(0),
					Direction: nsgocore.Column,
					ZIndex:    35,
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{
						Background: colors.Surface(),
					}
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						TestID: "import-progress-top-border",
						Style: nsgocore.Style{
							Width:  nsgocore.Pct(100),
							Height: nsgocore.Pt(1),
						},
						StyleFunc: ui.Filled(colors.Border),
					},
					nsgocore.View{
						TestID: "import-progress-row",
						Style: nsgocore.Style{
							Width:      nsgocore.Pct(100),
							Direction:  nsgocore.Row,
							AlignItems: nsgocore.AlignCenter,
							Padding:    nsgocore.Symmetric(8, 14),
							Gap:        10,
						},
						Children: []nsgocore.Node{
							ui.IconOf(func() *nsgocore.SVG {
								return importProgressIcon(ws.importProgress.Get().Phase)()
							}, 13, colors.Muted),
							nsgocore.Text{
								TestID:   "import-progress-title",
								Content:  formatImportProgressTitle(tr),
								MaxLines: 1,
								Style: nsgocore.Style{
									FontSize:   12,
									FontWeight: ui.Medium,
									FlexShrink: nsgocore.NoShrink,
								},
								StyleFunc: ui.Colored(colors.Text),
							},
							nsgocore.View{
								Style: nsgocore.Style{
									FlexGrow:   1,
									FlexShrink: nsgocore.Shrink(1),
									MinWidth:   nsgocore.Pt(0),
								},
								Children: []nsgocore.Node{
									ui.Progress{
										TestID: "import-progress-track",
										Value: func() float32 {
											return ws.importProgress.Get().Percent
										},
										Style: nsgocore.Style{Width: nsgocore.Pct(100)},
									},
								},
							},
							nsgocore.Text{
								TestID: "import-progress-count",
								ContentFunc: func() string {
									return formatImportProgressCount(ws.importProgress.Get())
								},
								MaxLines: 1,
								Style: nsgocore.Style{
									FontSize:   11,
									FontWeight: ui.Semibold,
									FlexShrink: nsgocore.NoShrink,
								},
								StyleFunc: ui.Colored(colors.Muted),
							},
						},
					},
				},
			}
		},
	}
}
