package nsapp

import (
	"strings"

	"bowerbird/core"
	"github.com/owocc/bowerbird/shared/uikit"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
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
					When: func() bool { return ws.library.Get() == nil },
					Then: func(cx *nsgocore.Scope) nsgocore.Node {
						return SetupView(host, ws)(cx)
					},
					Else: func(cx *nsgocore.Scope) nsgocore.Node {
						return renderWorkspaceShell(cx, host, ws)
					},
				},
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

	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if host != nil && host.langVer != nil {
			_ = host.langVer.Get()
		}
		tr := host.Translator()
		insetUI := insetMemo.Get()
		variant := ui.SidebarShellPlain
		if insetUI {
			variant = ui.SidebarShellInset
		}

		contentPane := nsgocore.View{
			Style: ui.FillRest,
			OnFileDrop: func(uris []string) {
				if ids := ws.TakeInternalItemDrag(); len(ids) > 0 {
					return
				}
				if paths := extractDropPaths(uris); len(paths) > 0 {
					ws.ImportPaths(paths)
				}
			},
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

		return ui.SidebarShell{
			TestID:             "workspace-shell",
			Variant:            variant,
			Sidebar:            renderSidebar(cx, host, ws),
			SidebarFooter:      renderSidebarFooter(cx, host, ws),
			Header:             renderHeader(cx, host, ws),
			Actions:            renderHeaderActions(cx, host, ws),
			Content:            []nsgocore.Node{contentPane},
			Open:               func() bool { return ws.prefs.Get().SidebarOpen },
			OnOpenChange:       func(open bool) { ws.SavePrefs(func(p *Prefs) { p.SidebarOpen = open }) },
			ToggleLabel:        tr.T("common.toggleSidebar"),
			Width:              func() nsgocore.Points { return nsgocore.Points(ws.prefs.Get().SidebarWidth) },
			OnWidthChange:      func(w nsgocore.Points) { ws.SavePrefs(func(p *Prefs) { p.SidebarWidth = float64(w) }) },
			DefaultWidth:       defaultSidebarW,
			MinWidth:           minSidebarW,
			MaxWidth:           maxSidebarW,
			Right:              renderInspector(cx, host, ws),
			RightOpen:          func() bool { return ws.prefs.Get().InspectorOpen },
			OnRightOpenChange:  func(open bool) { ws.SavePrefs(func(p *Prefs) { p.InspectorOpen = open }) },
			RightToggleLabel:   tr.T("inspector.title"),
			RightWidth:         func() nsgocore.Points { return nsgocore.Points(ws.prefs.Get().InspectorWidth) },
			OnRightWidthChange: func(w nsgocore.Points) { ws.SavePrefs(func(p *Prefs) { p.InspectorWidth = float64(w) }) },
			RightDefaultWidth:  defaultInspectorW,
			RightMinWidth:      minInspectorW,
			RightMaxWidth:      maxInspectorW,
		}
	})
}

func renderWorkspaceModals(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if host != nil && host.langVer != nil {
			_ = host.langVer.Get()
		}
		tr := host.Translator()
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

		dialogGlassStyle := func() nsgocore.Style {
			if liquidGlassEnabled(cx, host, ws) {
				return glassPopoverStyle(cx, 16)
			}
			return nsgocore.Style{}
		}

		return nsgocore.Group{
			ui.Dialog{
				TestID:       "create-folder-dialog",
				Open:         ws.createFolderOpen.Get,
				OnOpenChange: func(v bool, _ base.Reason) { ws.createFolderOpen.Set(v) },
				OnConfirm:    createFolder,
				StyleFunc:    dialogGlassStyle,
				Title:        tr.T("sidebar.newFolder"),
				Children: []nsgocore.Node{
					ui.Input{
						TestID:      "create-folder-name",
						Placeholder: tr.T("sidebar.folderName"),
						Value:       ws.folderNameDraft.Get,
						OnChange:    ws.folderNameDraft.Set,
						OnSubmit:    func(string) { createFolder() },
					},
				},
				Footer: []nsgocore.Node{
					ui.Button{Text: tr.T("common.cancel"), Variant: ui.ButtonOutline, OnPress: func() { ws.createFolderOpen.Set(false) }},
					ui.Button{TestID: "create-folder-submit", Text: tr.T("common.create"), Variant: ui.ButtonPrimary, OnPress: createFolder},
				},
			},
			ui.Dialog{
				TestID:       "rename-folder-dialog",
				Open:         ws.renameFolderOpen.Get,
				OnOpenChange: func(v bool, _ base.Reason) { ws.renameFolderOpen.Set(v) },
				OnConfirm:    renameFolder,
				StyleFunc:    dialogGlassStyle,
				Title:        tr.T("common.rename"),
				Children: []nsgocore.Node{
					ui.Input{
						TestID:      "rename-folder-name",
						Placeholder: tr.T("sidebar.folderName"),
						Value:       ws.folderNameDraft.Get,
						OnChange:    ws.folderNameDraft.Set,
						OnSubmit:    func(string) { renameFolder() },
					},
				},
				Footer: []nsgocore.Node{
					ui.Button{Text: tr.T("common.cancel"), Variant: ui.ButtonOutline, OnPress: func() { ws.renameFolderOpen.Set(false) }},
					ui.Button{TestID: "rename-folder-submit", Text: tr.T("common.save"), Variant: ui.ButtonPrimary, OnPress: renameFolder},
				},
			},
			ui.Dialog{
				TestID:       "create-tag-dialog",
				Open:         ws.createTagOpen.Get,
				OnOpenChange: func(v bool, _ base.Reason) { ws.createTagOpen.Set(v) },
				OnConfirm:    createTag,
				StyleFunc:    dialogGlassStyle,
				Title:        tr.T("tags.new"),
				Children: []nsgocore.Node{
					ui.Input{
						TestID:      "create-tag-name",
						Placeholder: tr.T("tags.tagName"),
						Value:       ws.tagNameDraft.Get,
						OnChange:    ws.tagNameDraft.Set,
						OnSubmit:    func(string) { createTag() },
					},
				},
				Footer: []nsgocore.Node{
					ui.Button{Text: tr.T("common.cancel"), Variant: ui.ButtonOutline, OnPress: func() { ws.createTagOpen.Set(false) }},
					ui.Button{TestID: "create-tag-submit", Text: tr.T("common.create"), Variant: ui.ButtonPrimary, OnPress: createTag},
				},
			},
			ui.Dialog{
				TestID:       "create-library-dialog",
				Open:         ws.createLibOpen.Get,
				OnOpenChange: func(v bool, _ base.Reason) { ws.createLibOpen.Set(v) },
				OnConfirm:    createLib,
				StyleFunc:    dialogGlassStyle,
				Title:        tr.T("setup.createTitle"),
				Children: []nsgocore.Node{
					ui.Input{
						TestID:      "create-library-name",
						Placeholder: tr.T("setup.libraryName"),
						Value:       ws.newLibName.Get,
						OnChange:    ws.newLibName.Set,
					},
					nsgocore.View{
						Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
						Children: []nsgocore.Node{
							ui.Button{
								TestID:  "create-library-pick-dir",
								Text:    tr.T("setup.chooseFolder"),
								Icon:    lucide.FolderOpen,
								Variant: ui.ButtonOutline,
								OnPress: func() {
									cx.PickDirectories(nsgocore.PickDirectoriesOptions{Title: tr.T("setup.chooseFolder")}, func(dirs []nsgocore.Directory, err error) {
										if err == nil && len(dirs) > 0 && dirs[0].Path != "" {
											ws.newLibParentDir.Set(dirs[0].Path)
										}
									})
								},
							},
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
					ui.Button{Text: tr.T("common.cancel"), Variant: ui.ButtonOutline, OnPress: func() { ws.createLibOpen.Set(false) }},
					ui.Button{TestID: "create-library-submit", Text: tr.T("common.create"), Variant: ui.ButtonPrimary, OnPress: createLib},
				},
			},
			ui.AlertDialog{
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
			},
			ui.Dialog{
				TestID: "folder-delete-dialog",
				Open:   func() bool { return ws.folderDeletePending.Get() != nil },
				OnOpenChange: func(v bool, _ base.Reason) {
					if !v {
						ws.folderDeletePending.Set(nil)
					}
				},
				StyleFunc: dialogGlassStyle,
				Title:     tr.T("workspace.deleteLastFolderTitle"),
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
							ui.Button{
								Text:    tr.T("common.cancel"),
								Variant: ui.ButtonOutline,
								OnPress: func() { ws.folderDeletePending.Set(nil) },
							},
						}
						if len(pending.Plan.UnlinkIDs) > 0 {
							btns = append(btns, ui.Button{
								TestID:  "folder-delete-unlink-only",
								Text:    tr.T("workspace.removeFromFolder"),
								Variant: ui.ButtonSecondary,
								OnPress: func() { ws.ExecuteFolderDelete(pending, false) },
							})
						}
						btns = append(btns, ui.Button{
							TestID:  "folder-delete-confirm",
							Text:    tr.T("workspace.moveToTrash"),
							Variant: ui.ButtonDanger,
							OnPress: func() { ws.ExecuteFolderDelete(pending, true) },
						})
						return nsgocore.View{
							Style:    nsgocore.Style{Direction: nsgocore.Row, JustifyContent: nsgocore.JustifyEnd, Gap: 8},
							Children: btns,
						}
					}),
				},
			},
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
			ws.previewOpen.Set(false)
			return
		}
		if sel := ws.selectedIDs.Get(); len(sel) > 0 {
			ws.OpenPreview(sel[0])
		}
	})
	on(settings.Accelerator(core.ShortcutDismiss), func() {
		if ws.previewOpen.Get() {
			ws.previewOpen.Set(false)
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
		ws.SavePrefs(func(p *Prefs) { p.RowHeight = min(maxGalleryRowHeight, p.RowHeight+20) })
	})
	on(settings.Accelerator(core.ShortcutZoomOut), func() {
		ws.SavePrefs(func(p *Prefs) { p.RowHeight = max(minGalleryRowHeight, p.RowHeight-20) })
	})
	on(settings.Accelerator(core.ShortcutZoomReset), func() {
		ws.SavePrefs(func(p *Prefs) { p.RowHeight = defaultRowHeight })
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
	_ = uikit.FormatBytes
}
