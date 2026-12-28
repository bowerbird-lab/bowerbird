package nsapp

import (
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/pkg/gallery"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func MainView(host *Host, ws *Workspace) func(cx *nsgocore.Scope) nsgocore.Node {
	return func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		bindWebDropSupport(cx, ws)
		host.ApplyThemeToScope(cx)
		cx.Effect(func() { host.ApplyThemeToScope(cx) })

		return layoutFor(host).RenderMainView(cx, host, ws)
	}
}

func renderWorkspaceShell(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	shellLayoutMemo := nsgocore.NewMemo(cx, func() appui.ShellLayout {
		p := ws.prefs.Get()
		return appui.ResolveShellLayout(appui.ShellLayout(p.ShellLayout), p.ExperimentalInsetUI)
	})

	return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
		var historyBack appui.PredictiveBack
		if host != nil && host.IsMobile() {
			historyBack = appui.BindBack(cx, appui.BackHandlerSpec{
				Takes: func() bool {
					return ws.IsMobileSelectMode() || ws.IsMobileFiltersOpen() || ws.CanGoBack()
				},
				OnBack: func() bool {
					if ws.IsMobileSelectMode() {
						ws.ExitMobileSelectMode()
						return true
					}
					if ws.IsMobileFiltersOpen() {
						ws.ToggleMobileFilters()
						return true
					}
					if ws.CanGoBack() {
						ws.GoHistory(-1)
						return true
					}
					return false
				},
			})
		}
		contentDrop := ws.DeclareDropTarget(cx, DropTargetSpec{
			Destination:        ws.CurrentDropDestination,
			IgnoreInternalSelf: true,
		})
		contentPane := nsgocore.View{
			TestID: "workspace-content",
			Style:  ui.FillRest,
			StyleFunc: func() nsgocore.Style {
				if host == nil || !host.IsMobile() || ws.IsMobileFiltersOpen() || !ws.CanGoBack() {
					return nsgocore.Style{}
				}
				return historyBack.PageStyle(cx)
			},
			OnFileDragEnter: contentDrop.OnFileDragEnter,
			OnFileDragLeave: contentDrop.OnFileDragLeave,
			OnFileDrop:      contentDrop.OnFileDrop,
			Children: []nsgocore.Node{
				renderFilterBar(cx, host, ws),
				nsgocore.View{
					Style: ui.FillRest,
					Children: []nsgocore.Node{
						nsgocore.Show{
							When: func() bool { return ws.nav.Get() == NavTags },
							Then: func(cx *nsgocore.Scope) nsgocore.Node {
								return renderTagsView(cx, host, ws)
							},
							Else: func(cx *nsgocore.Scope) nsgocore.Node {
								return nsgocore.Show{
									When: func() bool { return ws.nav.Get() == NavCanvases },
									Then: func(cx *nsgocore.Scope) nsgocore.Node {
										return renderCanvasView(cx, host, ws)
									},
									Else: func(cx *nsgocore.Scope) nsgocore.Node {
										return renderGallery(cx, host, ws)
									},
								}
							},
						},
					},
				},
				nsgocore.Show{
					When: ws.previewOpen.Get,
					Then: func(cx *nsgocore.Scope) nsgocore.Node {
						return renderPreview(cx, host, ws)
					},
				},
				renderImportProgressBar(cx, host, ws, tr),
			},
		}

		headerSlot := renderMainHeader(cx, host, ws)
		var sidebarFooter []nsgocore.Node
		if host != nil && host.IsMobile() {
			sidebarFooter = renderSidebarFooter(cx, host, ws)
		}
		return workspaceFrame(cx, ws, workspaceFrameSpec{
			TestID:        "workspace-shell",
			InsetUI:       shellLayoutMemo.Get() == appui.ShellLayoutInset,
			ShellLayout:   shellLayoutMemo.Get(),
			Rail:          renderSideRail(cx, host, ws),
			Sidebar:       renderSidebar(cx, host, ws),
			SidebarFooter: sidebarFooter,
			Header:        headerSlot.Content,
			Actions:       headerSlot.Actions,
			Content:       []nsgocore.Node{contentPane},
			Right:         renderInspector(cx, host, ws),
			BottomBar:     layoutFor(host).RenderBottomBar(cx, host, ws),
			BottomBarBare: func() bool { return host != nil && host.IsMobile() },
			ShowBottomBar: func() bool { return ws.previewOpen == nil || !ws.previewOpen.Get() },
			HideHeader: func() bool {
				return host != nil && host.IsMobile() && ws.previewOpen != nil && ws.previewOpen.Get()
			},
			HideInspectorHeader: func() bool {
				return host != nil && host.IsMobile()
			},
			HideSidebarToggle: func() bool {
				return host != nil && host.IsMobile() && ws.IsMobileSelectMode()
			},
			FloatingPanels: func() bool {
				return ws.nav.Get() == NavCanvases || ws.prefs.Get().LayoutMode == gallery.ModeFreeform
			},
			ToggleLabel: tr.T("common.toggleSidebar"),
			RightLabel:  tr.T("inspector.title"),
		})
	})
}

func renderWorkspaceModals(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
		colors := ui.ColorsOf(cx)

		createFolder := func() {
			name := strings.TrimSpace(ws.folderNameDraft.Get())
			if name == "" {
				return
			}
			if _, err := ws.svc.CreateFolder(name, ws.createFolderParent.Get()); err != nil {
				ws.Toast(ui.ToastError, err.Error())
				return
			}
			ws.createFolderOpen.Set(false)
			ws.folderNameDraft.Set("")
			ws.RefreshAll()
		}

		renameFolder := func() {
			id := strings.TrimSpace(ws.renameFolderID.Get())
			name := strings.TrimSpace(ws.folderNameDraft.Get())
			if id == "" || name == "" {
				return
			}
			if err := ws.svc.RenameFolder(id, name); err != nil {
				ws.Toast(ui.ToastError, err.Error())
				return
			}
			ws.renameFolderOpen.Set(false)
			ws.renameFolderID.Set("")
			ws.folderNameDraft.Set("")
			ws.RefreshAll()
		}

		createTag := func() {
			name := strings.TrimSpace(ws.tagNameDraft.Get())
			if name == "" {
				return
			}
			if _, err := ws.svc.CreateTag(name); err != nil {
				ws.Toast(ui.ToastError, err.Error())
				return
			}
			ws.createTagOpen.Set(false)
			ws.tagNameDraft.Set("")
			ws.RefreshAll()
		}

		createLib := func() {
			parent := strings.TrimSpace(ws.newLibParentDir.Get())
			name := strings.TrimSpace(ws.newLibName.Get())
			if parent == "" || name == "" {
				return
			}
			if _, err := ws.svc.CreateLibrary(parent, name); err != nil {
				ws.Toast(ui.ToastError, err.Error())
				return
			}
			ws.createLibOpen.Set(false)
			ws.RefreshAll()
		}

		return nsgocore.Group{
			promptDialog(cx, host, ws, appui.PromptDialogSpec{
				TestID:       "create-folder-dialog",
				InputTestID:  "create-folder-name",
				SubmitTestID: "create-folder-submit",
				Title:        tr.T("sidebar.newFolder"),
				Placeholder:  tr.T("sidebar.folderName"),
				CancelText:   tr.T("common.cancel"),
				SubmitText:   tr.T("common.create"),
				Open:         ws.createFolderOpen.Get,
				OnClose:      func() { ws.createFolderOpen.Set(false) },
				Value:        ws.folderNameDraft.Get,
				OnChange:     ws.folderNameDraft.Set,
				OnSubmit:     createFolder,
			}),
			promptDialog(cx, host, ws, appui.PromptDialogSpec{
				TestID:       "rename-folder-dialog",
				InputTestID:  "rename-folder-name",
				SubmitTestID: "rename-folder-submit",
				Title:        tr.T("common.rename"),
				Placeholder:  tr.T("sidebar.folderName"),
				CancelText:   tr.T("common.cancel"),
				SubmitText:   tr.T("common.save"),
				Open:         ws.renameFolderOpen.Get,
				OnClose:      func() { ws.renameFolderOpen.Set(false) },
				Value:        ws.folderNameDraft.Get,
				OnChange:     ws.folderNameDraft.Set,
				OnSubmit:     renameFolder,
			}),
			promptDialog(cx, host, ws, appui.PromptDialogSpec{
				TestID:       "create-tag-dialog",
				InputTestID:  "create-tag-name",
				SubmitTestID: "create-tag-submit",
				Title:        tr.T("tags.new"),
				Placeholder:  tr.T("tags.tagName"),
				CancelText:   tr.T("common.cancel"),
				SubmitText:   tr.T("common.create"),
				Open:         ws.createTagOpen.Get,
				OnClose:      func() { ws.createTagOpen.Set(false) },
				Value:        ws.tagNameDraft.Get,
				OnChange:     ws.tagNameDraft.Set,
				OnSubmit:     createTag,
			}),
			appDialog(cx, host, ws, appui.DialogSpec{
				TestID:       "create-library-dialog",
				Open:         ws.createLibOpen.Get,
				OnOpenChange: func(v bool, _ base.Reason) { ws.createLibOpen.Set(v) },
				OnConfirm:    createLib,
				Title:        tr.T("setup.createTitle"),
				Children: []nsgocore.Node{
					appui.Input(appui.InputSpec{
						TestID:      "create-library-name",
						Placeholder: tr.T("setup.libraryName"),
						Value:       ws.newLibName.Get,
						OnChange:    ws.newLibName.Set,
					}),
					nsgocore.View{
						Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
						Children: []nsgocore.Node{
							appui.OutlineButton("create-library-pick-dir", tr.T("setup.chooseFolder"), icons.FolderOpen, func() {
								cx.PickDirectories(nsgocore.PickDirectoriesOptions{Title: tr.T("setup.chooseFolder")}, func(dirs []nsgocore.Directory, err error) {
									if err == nil && len(dirs) > 0 && dirs[0].Path != "" {
										ws.newLibParentDir.Set(dirs[0].Path)
									}
								})
							}),
							ui.Textf(func() string {
								d := ws.newLibParentDir.Get()
								if d == "" {
									return tr.T("setup.create.noDirectory")
								}
								return d
							}, 12, ui.Regular, colors.Muted),
						},
					},
				},
				Footer: []nsgocore.Node{
					appui.OutlineButton("", tr.T("common.cancel"), nil, func() { ws.createLibOpen.Set(false) }),
					appui.PrimaryButton("create-library-submit", tr.T("common.create"), nil, createLib),
				},
			}),
			appui.AlertDialog(appui.AlertDialogSpec{
				TestID:       "empty-trash-dialog",
				Open:         ws.emptyTrashAlertOpen.Get,
				OnOpenChange: func(v bool, _ base.Reason) { ws.emptyTrashAlertOpen.Set(v) },
				Title:        tr.T("workspace.emptyTrashConfirmTitle"),
				DescriptionFunc: func() string {
					return tr.Tf("workspace.emptyTrashConfirmMessage_other", map[string]any{"count": ws.trashCount.Get()})
				},
				Actions: []ui.AlertAction{
					{Text: tr.T("common.cancel"), Variant: ui.ButtonOutline, Role: nsgocore.AlertCancel},
					{
						TestID:  "empty-trash-confirm",
						Text:    tr.T("workspace.emptyTrash"),
						Variant: ui.ButtonDanger,
						Role:    nsgocore.AlertDestructive,
						OnPress: func() {
							if err := ws.svc.EmptyTrash(); err != nil {
								ws.Toast(ui.ToastError, err.Error())
								return
							}
							ws.ClearSelection()
							ws.RefreshAll()
						},
					},
				},
			}),
			appDialog(cx, host, ws, appui.DialogSpec{
				TestID: "folder-delete-dialog",
				Open:   func() bool { return ws.folderDeletePending.Get() != nil },
				OnOpenChange: func(v bool, _ base.Reason) {
					if !v {
						ws.folderDeletePending.Set(nil)
					}
				},
				Title: tr.T("workspace.deleteLastFolderTitle"),
				Children: []nsgocore.Node{
					nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
						pending := ws.folderDeletePending.Get()
						if pending == nil {
							return nil
						}
						nodes := []nsgocore.Node{
							ui.Text(tr.T("workspace.deleteLastFolderMessage"), 13, ui.Regular, colors.Text),
						}
						if len(pending.Plan.UnlinkIDs) > 0 {
							nodes = append(nodes, ui.Text(tr.T("workspace.deleteLastFolderOtherItems"), 12, ui.Regular, colors.Muted))
						}
						return nsgocore.View{Style: nsgocore.Style{Gap: 8}, Children: nodes}
					}),
				},
				Footer: []nsgocore.Node{
					nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
						pending := ws.folderDeletePending.Get()
						if pending == nil {
							return nil
						}
						btns := []nsgocore.Node{
							appui.OutlineButton("", tr.T("common.cancel"), nil, func() { ws.folderDeletePending.Set(nil) }),
						}
						if len(pending.Plan.UnlinkIDs) > 0 {
							btns = append(btns, appui.SecondaryButton("folder-delete-unlink-only", tr.T("workspace.removeFromFolder"), nil, func() { ws.ExecuteFolderDelete(pending, false) }))
						}
						btns = append(btns, appui.DangerButton("folder-delete-confirm", tr.T("workspace.moveToTrash"), nil, func() { ws.ExecuteFolderDelete(pending, true) }))
						return nsgocore.View{
							Style:    nsgocore.Style{Direction: nsgocore.Row, JustifyContent: nsgocore.JustifyEnd, Gap: 8},
							Children: btns,
						}
					}),
				},
			}),
			renderPeersModal(cx, host, ws),
			renderCanvasModals(cx, host, ws, tr),
		}
	})
}

func registerWorkspaceShortcuts(cx *nsgocore.Scope, host *Host, ws *Workspace) {
	settings := core.DefaultShortcutSettings()
	if ws.svc != nil {
		settings = ws.svc.GetShortcutSettings()
	}
	on := func(accel string, fn func()) {
		k := AcceleratorForNSGo(accel)
		if k != "" {
			cx.OnKey(k, fn)
		}
	}
	onRepeat := func(accel string, fn func()) {
		k := AcceleratorForNSGo(accel)
		if k != "" {
			cx.OnKeyWith(k, nsgocore.KeyOptions{Repeat: true}, fn)
		}
	}

	on(settings.Accelerator(core.ShortcutSearch), func() {
		if ws.prefs != nil && ws.prefs.Get().LayoutMode == gallery.ModeFreeform {
			ws.TriggerFreeformSearch()
			return
		}
		if ws.searchRef != nil {
			ws.searchRef.Focus()
		}
	})
	on(settings.Accelerator(core.ShortcutSelectAll), ws.SelectAll)
	cx.OnKey("mod+[", func() { ws.GoHistory(-1) })
	cx.OnKey("mod+]", func() { ws.GoHistory(1) })
	on(settings.Accelerator(core.ShortcutToggleSidebar), func() {
		ws.ToggleSidebar()
	})
	on(settings.Accelerator(core.ShortcutToggleInspector), func() {
		ws.ToggleInspector()
	})
	on(settings.Accelerator(core.ShortcutTogglePreview), func() {
		if ws.previewOpen.Get() {
			ws.ClosePreview()
			return
		}
		if ws.pagesOverlayCoverID != "" {
			if sel := ws.selectedIDs.Get(); len(sel) > 0 {
				if pages := ws.variantPagesForCover(ws.pagesOverlayCoverID); len(pages) > 0 {
					for _, p := range pages {
						if p.ID == sel[0] {
							ws.OpenPreview(sel[0])
							return
						}
					}
				}
			}
			ws.OpenPreview(ws.pagesOverlayCoverID)
			return
		}
		if sel := ws.selectedIDs.Get(); len(sel) > 0 {
			ws.OpenPreview(sel[0])
		}
	})
	on(settings.Accelerator(core.ShortcutDismiss), func() {
		if ws.previewOpen.Get() {
			ws.ClosePreview()
			return
		}
		ws.ClearSelection()
	})
	onRepeat(settings.Accelerator(core.ShortcutMoveLeft), func() {
		if ws.previewOpen.Get() {
			ws.StepPreview(-1)
		} else {
			ws.MoveSelectionDir(gallery.DirLeft)
		}
	})
	onRepeat(settings.Accelerator(core.ShortcutMoveRight), func() {
		if ws.previewOpen.Get() {
			ws.StepPreview(1)
		} else {
			ws.MoveSelectionDir(gallery.DirRight)
		}
	})
	onRepeat(settings.Accelerator(core.ShortcutMoveUp), func() {
		if ws.previewOpen.Get() {
			ws.StepPreviewPage(-1)
		} else {
			ws.MoveSelectionDir(gallery.DirUp)
		}
	})
	onRepeat(settings.Accelerator(core.ShortcutMoveDown), func() {
		if ws.previewOpen.Get() {
			ws.StepPreviewPage(1)
		} else {
			ws.MoveSelectionDir(gallery.DirDown)
		}
	})
	on(settings.Accelerator(core.ShortcutOpenSettings), func() {
		_ = ws.svc.OpenSettingsWindow()
	})
	on(settings.Accelerator(core.ShortcutLogs), func() {
		_ = ws.svc.OpenLogsWindow()
	})
	on(settings.Accelerator(core.ShortcutZoomIn), func() {
		if ws.previewOpen.Get() {
			if ctrl := ws.previewController(); ctrl != nil && ctrl.StateUntracked().Zoomable {
				ctrl.ZoomIn()
			}
			return
		}
		if ws.activeCanvas != nil && ws.activeCanvas.GetUntracked() != nil && ws.activeCanvasEngine != nil {
			eng := ws.activeCanvasEngine
			eng.ZoomAround(eng.viewportW*0.5, eng.viewportH*0.5, 1.18, true)
			return
		}
		if ws.prefs.Get().LayoutMode == gallery.ModeFreeform {
			if ctrl := ws.galleryController(); ctrl != nil && ctrl.ZoomFreeform(1.25) {
				return
			}
		}
		ws.SetRowHeight(min(maxGalleryRowHeight, ws.RowHeight()+20), true)
	})
	on(settings.Accelerator(core.ShortcutZoomOut), func() {
		if ws.previewOpen.Get() {
			if ctrl := ws.previewController(); ctrl != nil && ctrl.StateUntracked().Zoomable {
				ctrl.ZoomOut()
			}
			return
		}
		if ws.activeCanvas != nil && ws.activeCanvas.GetUntracked() != nil && ws.activeCanvasEngine != nil {
			eng := ws.activeCanvasEngine
			eng.ZoomAround(eng.viewportW*0.5, eng.viewportH*0.5, 0.85, true)
			return
		}
		if ws.prefs.Get().LayoutMode == gallery.ModeFreeform {
			if ctrl := ws.galleryController(); ctrl != nil && ctrl.ZoomFreeform(0.8) {
				return
			}
		}
		ws.SetRowHeight(max(minGalleryRowHeight, ws.RowHeight()-20), true)
	})
	on(settings.Accelerator(core.ShortcutZoomReset), func() {
		if ws.previewOpen.Get() {
			if ctrl := ws.previewController(); ctrl != nil && ctrl.StateUntracked().Zoomable {
				ctrl.Reset()
			}
			return
		}
		if ws.activeCanvas != nil && ws.activeCanvas.GetUntracked() != nil && ws.activeCanvasEngine != nil {
			eng := ws.activeCanvasEngine
			curZoom := clampZoom(eng.Camera().Zoom)
			eng.ZoomAround(eng.viewportW*0.5, eng.viewportH*0.5, 1.0/curZoom, true)
			return
		}
		if ws.prefs.Get().LayoutMode == gallery.ModeFreeform {
			if ctrl := ws.galleryController(); ctrl != nil && ctrl.ResetFreeformView() {
				return
			}
		}
		ws.SetRowHeight(defaultRowHeight, true)
	})
	deleteHandler := func() { ws.RequestDeleteSelected() }
	on(settings.Accelerator(core.ShortcutDelete), deleteHandler)
	on(settings.Accelerator(core.ShortcutDeleteBackspace), deleteHandler)
	on(settings.Accelerator(core.ShortcutCopy), func() {
		if len(ws.selectedIDs.Get()) > 0 || ws.activeItem.Get() != nil {
			ws.CopySelected()
		}
	})
	on(settings.Accelerator(core.ShortcutPaste), ws.PasteFromClipboard)
	_ = host
}
