package nsapp

import (
	"fmt"
	"path/filepath"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type pendingCrossLibraryTransfer struct {
	SourceLibraryID   string
	SourceLibraryPath string
	SourceLibraryName string
	TargetLibraryPath string
	TargetLibraryName string
	TargetFolderID    string
	ItemIDs           []string
}

func (w *Workspace) activeLibraryDragMeta() (string, string, string) {
	if w == nil {
		return "", "", ""
	}
	if w.library != nil {
		if lib := w.library.Get(); lib != nil {
			return lib.ID, lib.Path, lib.Name
		}
	}
	if w.svc != nil {
		p := w.svc.ActiveLibraryPath()
		return "", p, filepath.Base(p)
	}
	return "", "", ""
}

func (w *Workspace) isCrossLibraryPayload(p appui.ItemDragPayload) bool {
	if w == nil || len(p.ItemIDs) == 0 {
		return false
	}
	activeID, activePath, _ := w.activeLibraryDragMeta()
	if p.SourceLibraryID != "" && activeID != "" && p.SourceLibraryID != activeID {
		return true
	}
	if p.SourceLibraryPath != "" && activePath != "" && filepath.Clean(p.SourceLibraryPath) != filepath.Clean(activePath) {
		return true
	}
	return false
}

func (w *Workspace) RequestCrossLibraryTransfer(p appui.ItemDragPayload, targetPath, targetName, targetFolderID string) {
	if w == nil || w.svc == nil || len(p.ItemIDs) == 0 {
		return
	}
	srcPath := strings.TrimSpace(p.SourceLibraryPath)
	if srcPath == "" && p.SourceLibraryID != "" {
		if reg := w.svc.GetLibraryRegistry(); len(reg) > 0 {
			if entry, ok := reg[p.SourceLibraryID]; ok {
				srcPath = entry.Path
			}
		}
	}
	if srcPath == "" {
		_, srcPath, _ = w.activeLibraryDragMeta()
	}
	srcName := strings.TrimSpace(p.SourceLibraryName)
	if srcName == "" {
		srcName = strings.TrimSuffix(filepath.Base(srcPath), ".library")
	}
	cleanTargetPath := filepath.Clean(strings.TrimSpace(targetPath))
	cleanSrcPath := filepath.Clean(strings.TrimSpace(srcPath))
	if cleanTargetPath == "" || cleanSrcPath == "" || cleanTargetPath == cleanSrcPath {
		return
	}
	if strings.TrimSpace(targetName) == "" {
		targetName = strings.TrimSuffix(filepath.Base(cleanTargetPath), ".library")
	}

	pending := &pendingCrossLibraryTransfer{
		SourceLibraryID:   p.SourceLibraryID,
		SourceLibraryPath: cleanSrcPath,
		SourceLibraryName: srcName,
		TargetLibraryPath: cleanTargetPath,
		TargetLibraryName: targetName,
		TargetFolderID:    strings.TrimSpace(targetFolderID),
		ItemIDs:           append([]string{}, p.ItemIDs...),
	}

	settings := w.svc.GetCrossLibrarySettings()
	if settings.AlwaysPrompt != nil && !*settings.AlwaysPrompt {
		w.ExecuteCrossLibraryTransfer(pending, settings.DefaultAction, settings.DefaultLinkSync, settings.MoveSourceBehavior)
		return
	}
	if w.crossLibPending != nil {
		w.crossLibPending.Set(pending)
	}
}

func (w *Workspace) ExecuteCrossLibraryTransfer(pending *pendingCrossLibraryTransfer, action, linkSyncMode, moveBehavior string) {
	if w == nil || w.svc == nil || pending == nil || len(pending.ItemIDs) == 0 {
		return
	}
	if w.crossLibPending != nil {
		w.crossLibPending.Set(nil)
	}
	req := core.CrossLibraryTransferRequest{
		SourceLibraryPath:  pending.SourceLibraryPath,
		TargetLibraryPath:  pending.TargetLibraryPath,
		ItemIDs:            pending.ItemIDs,
		Action:             action,
		TargetFolderID:     pending.TargetFolderID,
		LinkSyncMode:       linkSyncMode,
		MoveSourceBehavior: moveBehavior,
	}
	tr := i18n.New("")
	if w.host != nil {
		tr = w.host.Translator()
	}

	go func() {
		res, err := w.svc.TransferItemsBetweenLibraries(req)
		w.postUI(func() {
			if err != nil {
				w.Toast(ui.ToastError, err.Error())
				return
			}
			w.refreshAffectedWorkspaces(pending.SourceLibraryPath, pending.TargetLibraryPath)
			if res.Failed > 0 && res.Transferred == 0 {
				w.Toast(ui.ToastError, tr.Tf("crossLibrary.toastFailed", map[string]any{"count": res.Failed}))
				return
			}
			var key string
			switch action {
			case core.CrossLibraryActionMove:
				key = "crossLibrary.toastMoved"
			case core.CrossLibraryActionLink:
				key = "crossLibrary.toastLinked"
			default:
				key = "crossLibrary.toastCopied"
			}
			if res.Transferred == 0 && res.Skipped > 0 {
				w.Toast(ui.ToastInfo, tr.Tf("crossLibrary.toastSkipped", map[string]any{"count": res.Skipped}))
				return
			}
			w.Toast(ui.ToastSuccess, tr.Tf(key, map[string]any{
				"count":  res.Transferred,
				"target": pending.TargetLibraryName,
			}))
		})
	}()
}

func (w *Workspace) refreshAffectedWorkspaces(paths ...string) {
	if w == nil {
		return
	}
	cleanSet := make(map[string]bool, len(paths))
	for _, p := range paths {
		if c := filepath.Clean(strings.TrimSpace(p)); c != "" && c != "." {
			cleanSet[c] = true
		}
	}
	if w.host == nil {
		w.RefreshAll()
		return
	}
	w.host.mu.RLock()
	targets := make([]*Workspace, 0, len(w.host.workspaces)+1)
	if w.host.mainWS != nil {
		targets = append(targets, w.host.mainWS)
	}
	for _, ws := range w.host.workspaces {
		if ws != nil && ws != w.host.mainWS {
			targets = append(targets, ws)
		}
	}
	w.host.mu.RUnlock()

	refreshedSelf := false
	for _, ws := range targets {
		if ws == nil || ws.svc == nil || ws.isDisposed() {
			continue
		}
		cur := filepath.Clean(strings.TrimSpace(ws.svc.ActiveLibraryPath()))
		if cleanSet[cur] {
			if ws == w {
				refreshedSelf = true
			}
			ws.postUI(func() { ws.RefreshAll() })
		}
	}
	if !refreshedSelf {
		w.RefreshAll()
	}
}

func (w *Workspace) JumpToLinkedSource(item core.Item) {
	if w == nil || w.svc == nil || !item.IsLinked || item.SourceLibraryID == "" {
		return
	}
	reg := w.svc.GetLibraryRegistry()
	entry, ok := reg[item.SourceLibraryID]
	if !ok || strings.TrimSpace(entry.Path) == "" {
		tr := i18n.New("")
		if w.host != nil {
			tr = w.host.Translator()
		}
		w.Toast(ui.ToastError, tr.T("crossLibrary.sourceLibraryUnavailable"))
		return
	}
	if w.host != nil {
		w.host.OpenNewMainWindow(entry.Path)
		return
	}
	w.SwitchLibrary(entry.Path)
}

func renderCrossLibraryTransferModal(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	settings := core.DefaultCrossLibrarySettings()
	if ws != nil && ws.svc != nil {
		settings = ws.svc.GetCrossLibrarySettings()
	}
	selectedAction := nsgocore.NewSignal(cx, settings.DefaultAction)
	selectedSync := nsgocore.NewSignal(cx, settings.DefaultLinkSync)
	selectedMoveBehavior := nsgocore.NewSignal(cx, settings.MoveSourceBehavior)

	return appDialog(cx, host, ws, appui.DialogSpec{
		TestID: "cross-library-transfer-dialog",
		Open: func() bool {
			return ws.crossLibPending != nil && ws.crossLibPending.Get() != nil
		},
		OnOpenChange: func(v bool, _ base.Reason) {
			if !v && ws.crossLibPending != nil {
				ws.crossLibPending.Set(nil)
			}
		},
		Title: tr.T("crossLibrary.modalTitle"),
		Children: []nsgocore.Node{
			nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				if ws.crossLibPending == nil {
					return nil
				}
				pending := ws.crossLibPending.Get()
				if pending == nil {
					return nil
				}
				curAction := selectedAction.Get()
				curSync := selectedSync.Get()
				curMove := selectedMoveBehavior.Get()

				optionCard := func(testID, value, title, desc string, iconFn func() *icons.Icon) nsgocore.Node {
					active := curAction == value
					return nsgocore.View{
						TestID: testID,
						Label:  title,
						Role:   nsgocore.RoleButton,
						Style: nsgocore.Style{
							Direction:    nsgocore.Row,
							AlignItems:   nsgocore.AlignCenter,
							Padding:      nsgocore.Symmetric(10, 12),
							CornerRadius: 8,
							BorderWidth:  1,
							Gap:          10,
						},
						StyleFunc: func() nsgocore.Style {
							if active {
								return nsgocore.Style{
									Background:  colors.Hover(),
									BorderColor: colors.Accent(),
								}
							}
							return nsgocore.Style{
								Background:  colors.Surface(),
								BorderColor: colors.Border(),
								Hover:       &nsgocore.Style{Background: colors.Hover()},
							}
						},
						OnPress: func(nsgocore.PressEvent) {
							selectedAction.Set(value)
						},
						Children: []nsgocore.Node{
							icons.Node(iconFn, 16, func() nsgocore.Color {
								if active {
									return colors.Accent()
								}
								return colors.Muted()
							}),
							nsgocore.View{
								Style: nsgocore.Style{FlexGrow: 1, Gap: 2},
								Children: []nsgocore.Node{
									appui.Text(title, 13, ui.Medium, colors.Text),
									appui.Text(desc, 11, ui.Regular, colors.Muted),
								},
							},
						},
					}
				}

				nodes := []nsgocore.Node{
					appui.Text(tr.Tf("crossLibrary.modalSummary", map[string]any{
						"count":  len(pending.ItemIDs),
						"source": pending.SourceLibraryName,
						"target": pending.TargetLibraryName,
					}), 13, ui.Regular, colors.Text),
					nsgocore.View{
						Style: nsgocore.Style{Gap: 8},
						Children: []nsgocore.Node{
							optionCard("cross-lib-action-move", core.CrossLibraryActionMove, tr.T("crossLibrary.actionMove"), tr.T("crossLibrary.actionMoveDesc"), icons.ArrowRight),
							optionCard("cross-lib-action-copy", core.CrossLibraryActionCopy, tr.T("crossLibrary.actionCopy"), tr.T("crossLibrary.actionCopyDesc"), icons.Copy),
							optionCard("cross-lib-action-link", core.CrossLibraryActionLink, tr.T("crossLibrary.actionLink"), tr.T("crossLibrary.actionLinkDesc"), icons.ExternalLink),
						},
					},
				}

				if curAction == core.CrossLibraryActionLink {
					syncOpts := []appui.SegmentedOption{
						{Value: core.LinkSyncModeBidirectional, TestID: "cross-lib-sync-bidirectional", Label: tr.T("crossLibrary.syncBidirectional")},
						{Value: core.LinkSyncModeLocal, TestID: "cross-lib-sync-local", Label: tr.T("crossLibrary.syncLocal")},
					}
					nodes = append(nodes, nsgocore.View{
						Style: nsgocore.Style{Gap: 6},
						Children: []nsgocore.Node{
							appui.Text(tr.T("crossLibrary.syncModeLabel"), 12, ui.Medium, colors.Muted),
							segmentedControl(cx, host, ws, "cross-lib-sync-mode", syncOpts, func() string { return curSync }, func(v string) {
								selectedSync.Set(v)
							}),
						},
					})
				}

				if curAction == core.CrossLibraryActionMove {
					moveOpts := []appui.SegmentedOption{
						{Value: core.MoveSourceBehaviorTrash, TestID: "cross-lib-move-trash", Label: tr.T("crossLibrary.moveToTrash")},
						{Value: core.MoveSourceBehaviorDelete, TestID: "cross-lib-move-delete", Label: tr.T("crossLibrary.moveDeletePermanent")},
					}
					nodes = append(nodes, nsgocore.View{
						Style: nsgocore.Style{Gap: 6},
						Children: []nsgocore.Node{
							appui.Text(tr.T("crossLibrary.moveSourceLabel"), 12, ui.Medium, colors.Muted),
							segmentedControl(cx, host, ws, "cross-lib-move-behavior", moveOpts, func() string { return curMove }, func(v string) {
								selectedMoveBehavior.Set(v)
							}),
						},
					})
				}

				return nsgocore.View{Style: nsgocore.Style{Gap: 12}, Children: nodes}
			}),
		},
		Footer: []nsgocore.Node{
			nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				if ws.crossLibPending == nil {
					return nil
				}
				pending := ws.crossLibPending.Get()
				if pending == nil {
					return nil
				}
				confirmLabel := tr.T("common.confirm")
				switch selectedAction.Get() {
				case core.CrossLibraryActionMove:
					confirmLabel = tr.T("crossLibrary.actionMove")
				case core.CrossLibraryActionCopy:
					confirmLabel = tr.T("crossLibrary.actionCopy")
				case core.CrossLibraryActionLink:
					confirmLabel = tr.T("crossLibrary.actionLink")
				}
				return nsgocore.View{
					Style: nsgocore.Style{Direction: nsgocore.Row, JustifyContent: nsgocore.JustifyEnd, Gap: 8},
					Children: []nsgocore.Node{
						appui.OutlineButton("cross-lib-cancel", tr.T("common.cancel"), nil, func() {
							ws.crossLibPending.Set(nil)
						}),
						appui.PrimaryButton("cross-lib-confirm", confirmLabel, nil, func() {
							ws.ExecuteCrossLibraryTransfer(pending, selectedAction.Get(), selectedSync.Get(), selectedMoveBehavior.Get())
						}),
					},
				}
			}),
		},
	})
}

func formatCrossLibraryLinkStatus(tr *i18n.Bundle, item core.Item) string {
	switch item.LinkStatus {
	case core.LinkStatusMissingLibrary:
		return tr.T("crossLibrary.statusMissingLibrary")
	case core.LinkStatusMissingItem:
		return tr.T("crossLibrary.statusMissingItem")
	case core.LinkStatusTrashedInSource:
		return tr.T("crossLibrary.statusTrashedInSource")
	default:
		name := strings.TrimSpace(item.SourceLibraryName)
		if name == "" {
			name = item.SourceLibraryID
		}
		return fmt.Sprintf("%s: %s", tr.T("crossLibrary.linkedFrom"), name)
	}
}
