package nsapp

import (
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// MainView returns the reactive NSGo desktop root view bound to host and ws.
func MainView(host *Host, ws *Workspace) func(cx *nsgocore.Scope) nsgocore.Node {
	return func(cx *nsgocore.Scope) nsgocore.Node {
		ws.Bind(cx)
		host.ApplyThemeToScope(cx)
		cx.Effect(func() { host.ApplyThemeToScope(cx) })

		registerWorkspaceShortcuts(cx, host, ws)

		return nsgocore.View{
			Style: ui.FillRest,
			Children: []nsgocore.Node{
				nsgocore.Show{
					When: func() bool { return mobileWelcomeVisible(host, ws) },
					Then: func(cx *nsgocore.Scope) nsgocore.Node {
						return WelcomeView(host, ws)(cx)
					},
					Else: func(cx *nsgocore.Scope) nsgocore.Node {
						return nsgocore.Show{
							When: func() bool { return ws.library.Get() == nil },
							Then: func(cx *nsgocore.Scope) nsgocore.Node {
								return SetupView(host, ws)(cx)
							},
							Else: func(cx *nsgocore.Scope) nsgocore.Node {
								return renderWorkspaceShell(cx, host, ws)
							},
						}
					},
				},
				renderMobilePageOverlay(cx, host, ws),
				renderWorkspaceModals(cx, host, ws),
				ui.Toasts{Toaster: ws.toaster, Placement: ui.ToastBottomEnd},
			},
		}
	}
}

func renderWorkspaceShell(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	insetMemo := nsgocore.NewMemo(cx, func() bool {
		return ws.prefs.Get().ExperimentalInsetUI
	})

	return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
		contentDrop := ws.DeclareDropTarget(cx, DropTargetSpec{
			Destination:        ws.CurrentDropDestination,
			IgnoreInternalSelf: true,
		})
		contentPane := nsgocore.View{
			TestID:          "workspace-content",
			Style:           ui.FillRest,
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
								return renderGallery(cx, host, ws)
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
			},
		}

		headerSlot := renderMainHeader(cx, host, ws)
		return workspaceFrame(cx, ws, workspaceFrameSpec{
			TestID:        "workspace-shell",
			InsetUI:       insetMemo.Get(),
			Sidebar:       renderSidebar(cx, host, ws),
			SidebarFooter: renderSidebarFooter(cx, host, ws),
			Header:        headerSlot.Content,
			Actions:       headerSlot.Actions,
			Content:       []nsgocore.Node{contentPane},
			Right:         renderInspector(cx, host, ws),
			ToggleLabel:   tr.T("common.toggleSidebar"),
			RightLabel:    tr.T("inspector.title"),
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

	on(settings.Accelerator(core.ShortcutSearch), func() {
		if ws.searchRef != nil {
			ws.searchRef.Focus()
		}
	})
	on(settings.Accelerator(core.ShortcutSelectAll), ws.SelectAll)
	cx.OnKey("mod+[", func() { ws.GoHistory(-1) })
	cx.OnKey("mod+]", func() { ws.GoHistory(1) })
	on(settings.Accelerator(core.ShortcutToggleSidebar), func() {
		ws.SavePrefs(func(p *Prefs) { p.SidebarOpen = !p.SidebarOpen })
	})
	on(settings.Accelerator(core.ShortcutToggleInspector), func() {
		ws.SavePrefs(func(p *Prefs) { p.InspectorOpen = !p.InspectorOpen })
	})
	on(settings.Accelerator(core.ShortcutTogglePreview), func() {
		if ws.previewOpen.Get() {
			ws.ClosePreview()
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
	on(settings.Accelerator(core.ShortcutMoveLeft), func() {
		if ws.previewOpen.Get() {
			ws.StepPreview(-1)
		} else {
			ws.MoveSelection(-1)
		}
	})
	on(settings.Accelerator(core.ShortcutMoveRight), func() {
		if ws.previewOpen.Get() {
			ws.StepPreview(1)
		} else {
			ws.MoveSelection(1)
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
		ws.SetRowHeight(min(maxGalleryRowHeight, ws.RowHeight()+20), true)
	})
	on(settings.Accelerator(core.ShortcutZoomOut), func() {
		if ws.previewOpen.Get() {
			if ctrl := ws.previewController(); ctrl != nil && ctrl.StateUntracked().Zoomable {
				ctrl.ZoomOut()
			}
			return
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
		ws.SetRowHeight(defaultRowHeight, true)
	})
	deleteHandler := func() { ws.RequestDeleteSelected() }
	on(settings.Accelerator(core.ShortcutDelete), deleteHandler)
	on(settings.Accelerator(core.ShortcutDeleteBackspace), deleteHandler)
	on("mod+c", func() {
		if len(ws.selectedIDs.Get()) > 0 || ws.activeItem.Get() != nil {
			ws.CopySelected()
		}
	})
	_ = host
}

func renderMobilePageOverlay(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	return nsgocore.Show{
		When: func() bool {
			return host != nil && host.IsMobile() && ws != nil && ws.mobilePage != nil && ws.mobilePage.Get() != ""
		},
		Then: func(cx *nsgocore.Scope) nsgocore.Node {
			return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				colors := ui.ColorsOf(cx)
				page := ws.mobilePage.Get()
				var title string
				var body nsgocore.Node
				switch page {
				case "settings":
					title = tr.T("settings.title")
					body = SettingsView(host, ws)(cx)
				case "logs":
					title = tr.T("logs.title")
					body = LogsView(host, ws.svc)(cx)
				case "about":
					title = "About Bowerbird"
					body = AboutView(host)(cx)
				default:
					return nil
				}

				return nsgocore.View{
					TestID: "mobile-page-overlay",
					StyleFunc: func() nsgocore.Style {
						safe := nsgocore.Insets(cx)
						return nsgocore.Style{
							Position:   nsgocore.Absolute,
							Top:        nsgocore.Pt(0),
							Left:       nsgocore.Pt(0),
							Right:      nsgocore.Pt(0),
							Bottom:     nsgocore.Pt(0),
							ZIndex:     40,
							Padding:    nsgocore.Edges{Top: safe.Top, Bottom: safe.Bottom, Left: safe.Left, Right: safe.Right},
							Background: colors.Background(),
						}
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							TestID: "mobile-page-header",
							Style: nsgocore.Style{
								Direction:  nsgocore.Row,
								AlignItems: nsgocore.AlignCenter,
								Gap:        8,
								MinHeight:  nsgocore.Pt(44),
								Padding:    nsgocore.Symmetric(4, 10),
								Borders:    nsgocore.Edges{Bottom: 1},
								FlexShrink: nsgocore.NoShrink,
							},
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{BorderColor: colors.Border(), Background: colors.Background()}
							},
							Children: []nsgocore.Node{
								appui.GhostIconButton("mobile-page-back", icons.ChevronLeft, tr.T("common.back"), 0, func() {
									ws.mobilePage.Set("")
								}),
								ui.Text(title, 15, ui.Semibold, colors.Text),
							},
						},
						nsgocore.View{
							Style:    ui.FillRest,
							Children: []nsgocore.Node{body},
						},
					},
				}
			})
		},
	}
}
