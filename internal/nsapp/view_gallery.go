package nsapp

import (
	"fmt"
	"path/filepath"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/pkg/gallery"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/drag"
	"github.com/owocc/bowerbird/shared/icons"
	"github.com/owocc/bowerbird/shared/uikit"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

type galleryLayoutPrefs struct {
	layoutMode string
	rowHeight  float64
	showNames  bool
}

type galleryTileSnap struct {
	tile         uikit.GalleryTile
	item         core.Item
	imgPath      string
	expanded     bool
	variantCount int
}

type galleryGridRowSnap struct {
	langVer   int
	showNames bool
	height    float32
	tiles     []galleryTileSnap
}

func equalGalleryGridRowSnap(a, b galleryGridRowSnap) bool {
	if a.langVer != b.langVer || a.showNames != b.showNames || a.height != b.height || len(a.tiles) != len(b.tiles) {
		return false
	}
	for i := range a.tiles {
		ta, tb := a.tiles[i], b.tiles[i]
		if ta.tile != tb.tile ||
			ta.imgPath != tb.imgPath ||
			ta.expanded != tb.expanded ||
			ta.variantCount != tb.variantCount ||
			ta.item.ID != tb.item.ID ||
			ta.item.Name != tb.item.Name ||
			ta.item.Filename != tb.item.Filename ||
			ta.item.Extension != tb.item.Extension ||
			ta.item.Rating != tb.item.Rating ||
			ta.item.VariantOf != tb.item.VariantOf ||
			ta.item.MimeType != tb.item.MimeType {
			return false
		}
	}
	return true
}

type galleryListRowSnap struct {
	langVer      int
	rowHeight    float64
	item         core.Item
	imgPath      string
	expanded     bool
	variantCount int
}

func equalGalleryListRowSnap(a, b galleryListRowSnap) bool {
	return a.langVer == b.langVer &&
		a.rowHeight == b.rowHeight &&
		a.imgPath == b.imgPath &&
		a.expanded == b.expanded &&
		a.variantCount == b.variantCount &&
		a.item.ID == b.item.ID &&
		a.item.Name == b.item.Name &&
		a.item.Filename == b.item.Filename &&
		a.item.Extension == b.item.Extension &&
		a.item.Width == b.item.Width &&
		a.item.Height == b.item.Height &&
		a.item.Size == b.item.Size &&
		a.item.Rating == b.item.Rating &&
		a.item.VariantOf == b.item.VariantOf &&
		a.item.MimeType == b.item.MimeType
}

func toGalleryItem(ws *Workspace, it core.Item) gallery.Item {
	name := it.Name
	if name == "" {
		name = it.Filename
	}
	ext := strings.TrimPrefix(it.Extension, ".")
	if ext == "" {
		ext = strings.TrimPrefix(filepath.Ext(it.Filename), ".")
	}
	var expanded bool
	if ws.expandedVariants != nil && len(it.Variants) > 0 {
		expanded = ws.expandedVariants.Get()[it.ID]
	}
	return gallery.Item{
		ID:              it.ID,
		Name:            name,
		Width:           it.Width,
		Height:          it.Height,
		Size:            it.Size,
		Extension:       ext,
		MediaKind:       MediaKind(it),
		ImagePath:       ws.ItemImagePathCached(it),
		Rating:          it.Rating,
		VariantCount:    len(it.Variants),
		VariantOf:       it.VariantOf,
		VariantExpanded: expanded,
	}
}

func renderGallery(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	return gallery.Render(cx, gallery.Spec{
		LayoutMode: func() string { return ws.prefs.Get().LayoutMode },
		RowHeight:  ws.RowHeight,
		ZoomBounds: gallery.ZoomBounds{
			Min:     minGalleryRowHeight,
			Max:     maxGalleryRowHeight,
			Default: defaultRowHeight,
		},
		ShowNames:         func() bool { return ws.prefs.Get().ShowNames },
		EnableTransitions: func() bool { return ws.prefs.Get().EnableTransitions },
		ImageCacheLimitMB: func() int { return ws.prefs.Get().PerfThumbCacheMB },

		SetRowHeight:       ws.SetRowHeight,
		ConsumeZoomAnimate: ws.ConsumeZoomAnimate,
		FlushRowHeight:     ws.FlushRowHeightPrefs,

		DataRev: func() int {
			n := len(ws.items.Get())
			var tick int
			if ws.pageTick != nil {
				tick = ws.pageTick.Get()
			}
			return n ^ (tick << 16)
		},
		Count: func() int { return len(ws.items.Get()) },
		IDAt: func(idx int) string {
			items := ws.items.Get()
			if idx >= 0 && idx < len(items) {
				return items[idx].ID
			}
			return ""
		},
		DimsAt: func(idx int) (int, int) {
			items := ws.items.Get()
			if idx >= 0 && idx < len(items) {
				return items[idx].Width, items[idx].Height
			}
			return 0, 0
		},
		ItemAt: func(idx int, expectedID string) gallery.Item {
			return toGalleryItem(ws, ws.ItemByIndexOrID(idx, expectedID))
		},
		ImagePathAt: func(idx int) string {
			items := ws.items.Get()
			if idx >= 0 && idx < len(items) {
				return ws.ItemImagePathCached(items[idx])
			}
			return ""
		},
		OnPrefetchRange: ws.PrefetchPage,

		SelectedIDs:  func() []string { return ws.selectedIDs.Get() },
		IsSelected:   ws.IsSelected,
		SelectItem:   func(id string, additive, rangeSelect bool) { ws.SelectItem(id, additive, rangeSelect) },
		SetSelection: ws.SetSelection,
		ClearSelect:  ws.ClearSelection,

		OnActivate:       ws.OpenPreview,
		OnToggleVariants: ws.ToggleVariantExpanded,
		VariantToggleLabel: func(expanded bool) string {
			if host != nil && host.langVer != nil {
				_ = host.langVer.Get()
			}
			tr := host.Translator()
			if expanded {
				return tr.T("variants.collapse")
			}
			return tr.T("variants.expand")
		},
		OnDragStart:   func(id string) { ws.StartItemDrag(id) },
		CanDropOnItem: func() bool { return ws.nav.Get() != NavTrash },
		OnDropOnItem: func(targetID string, uris []string) {
			if ids := ws.TakeInternalItemDrag(); len(ids) > 0 {
				ws.LinkItemsAsVariants(targetID, ids)
				return
			}
			if paths := drag.ExtractDropPaths(uris); len(paths) > 0 {
				ws.AddVariantFiles(targetID, paths)
			}
		},

		OnItemContextMenu: func(it gallery.Item, pos nsgocore.Point) {
			ws.PopupMenu(itemContextMenu(ws, host.Translator(), ws.ItemByIndexOrID(-1, it.ID)), pos)
		},
		OnBackgroundContextMenu: func(pos nsgocore.Point) {
			ws.PopupMenu(viewContextMenu(ws, host.Translator()), pos)
		},

		Header: func(cx *nsgocore.Scope) nsgocore.Node {
			return renderSubfolderStrip(cx, host, ws)
		},
		Empty: func(*nsgocore.Scope) nsgocore.Node {
			return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				return uikit.EmptyState(
					cx,
					icons.Image,
					tr.T("gallery.empty"),
					tr.T("gallery.emptyHint"),
					tr.T("contextMenu.importLocalFiles"),
					ws.PickAndImportFiles,
					"gallery-empty",
				)
			})
		},
		PostUI:   ws.postUI,
		SyncMode: ws.syncLoad || host == nil || host.app == nil,
	})
}

func renderSubfolderStrip(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if ws.nav.Get() != NavFolder || ws.folderID.Get() == "" {
			return nil
		}
		children := ws.FolderIndex().Children[ws.folderID.Get()]
		if len(children) == 0 {
			return nil
		}
		if host != nil && host.langVer != nil {
			_ = host.langVer.Get()
		}
		tr := host.Translator()
		colors := ui.ColorsOf(cx)
		previews := ws.folderPreviews.Get()

		cards := make([]nsgocore.Node, 0, len(children))
		for _, child := range children {
			c := child
			pv := previews[c.ID]
			count := c.ItemCount
			if pv.Total > 0 {
				count = pv.Total
			}
			var thumbNode nsgocore.Node = nsgocore.View{
				Style: nsgocore.Style{
					Width:          nsgocore.Pt(40),
					Height:         nsgocore.Pt(40),
					CornerRadius:   6,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
				},
				StyleFunc: ui.Filled(colors.Inset),
				Children:  []nsgocore.Node{ui.Icon(icons.Folder, 18, colors.Accent)},
			}
			if len(pv.Items) > 0 {
				if p := ws.ItemImagePathCached(pv.Items[0]); p != "" {
					thumbNode = nsgocore.Image{
						Source:     nsgocore.Src(p),
						ResizeMode: nsgocore.Cover,
						Style:      nsgocore.Style{Width: nsgocore.Pt(40), Height: nsgocore.Pt(40), CornerRadius: 6},
					}
				}
			}

			cardDropOver := nsgocore.NewSignal(cx, false)
			cards = append(cards, appui.SurfaceBox(cx, appui.SurfaceBoxSpec{
				TestID:      "subfolder-card-" + c.ID,
				Label:       c.Name,
				Hoverable:   true,
				Highlighted: cardDropOver.Get,
				OnPress:     func(nsgocore.PressEvent) { ws.Navigate(NavFolder, c.ID) },
				OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
					ws.PopupMenu(folderContextMenu(ws, tr, c), ev.PagePosition)
				},
				OnFileDragEnter: func() { cardDropOver.Set(true) },
				OnFileDragLeave: func() { cardDropOver.Set(false) },
				OnFileDrop: func(uris []string) {
					cardDropOver.Set(false)
					if ids := ws.TakeInternalItemDrag(); len(ids) > 0 {
						ws.MoveItemsToFolder(ids, c.ID)
						return
					}
					if paths := drag.ExtractDropPaths(uris); len(paths) > 0 {
						ws.ImportPathsToFolder(paths, c.ID)
					}
				},
				Style: nsgocore.Style{
					Direction:    nsgocore.Row,
					AlignItems:   nsgocore.AlignCenter,
					Width:        nsgocore.Pt(164),
					Padding:      nsgocore.All(8),
					CornerRadius: 10,
					Gap:          8,
				},
				Children: []nsgocore.Node{
					thumbNode,
					nsgocore.View{
						Style: nsgocore.Style{FlexGrow: 1, Gap: 2},
						Children: []nsgocore.Node{
							ui.Text(c.Name, 12, ui.Medium, colors.Text),
							ui.Text(fmt.Sprintf("%d", count), 11, ui.Regular, colors.Muted),
						},
					},
				},
			}))
		}

		return nsgocore.View{
			TestID: "gallery-subfolders",
			Style: nsgocore.Style{
				Padding: nsgocore.Edges{Left: 12, Right: 12, Top: 8, Bottom: 8},
				Borders: nsgocore.Edges{Bottom: 1},
				Gap:     6,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{BorderColor: colors.Border()}
			},
			Children: []nsgocore.Node{
				ui.Text(tr.Tf("workspace.subfoldersCount", map[string]any{"count": len(children)}), 12, ui.Semibold, colors.Muted),
				ui.ScrollView{
					Horizontal:   true,
					Style:        nsgocore.Style{Height: nsgocore.Pt(62)},
					ContentStyle: nsgocore.Style{Direction: nsgocore.Row, Gap: 8},
					Children:     cards,
				},
			},
		}
	})
}

func viewContextMenu(ws *Workspace, tr *i18n.Bundle) []desktop.MenuItem {
	p := ws.prefs.Get()
	curRowH := ws.RowHeight()
	layoutMode := p.LayoutMode
	if layoutMode == "" {
		layoutMode = "justified"
	}

	var items []desktop.MenuItem
	if ws.nav.Get() == NavFolder && ws.folderID.Get() != "" {
		curFolder := ws.folderID.Get()
		items = append(items,
			desktop.MenuItem{
				Label: tr.T("contextMenu.newSubfolder"),
				OnSelect: func() {
					ws.createFolderParent.Set(curFolder)
					ws.folderNameDraft.Set("")
					ws.createFolderOpen.Set(true)
				},
			},
			desktop.MenuItem{Separator: true},
		)
	}

	if ws.nav.Get() != NavTrash {
		items = append(items, desktop.MenuItem{
			Label:    tr.T("contextMenu.importLocalFiles"),
			OnSelect: ws.PickAndImportFiles,
		})
	}
	if len(ws.items.Get()) > 0 {
		items = append(items, desktop.MenuItem{
			Label:    tr.T("contextMenu.selectAll"),
			OnSelect: ws.SelectAll,
		})
	}
	if len(ws.selectedIDs.Get()) > 0 {
		items = append(items, desktop.MenuItem{
			Label:    tr.T("contextMenu.deselectAll"),
			OnSelect: ws.ClearSelection,
		})
	}

	items = append(items,
		desktop.MenuItem{Separator: true},
		desktop.MenuItem{
			Label:     tr.T("contextMenu.showSidebar"),
			Checkable: true,
			Checked:   p.SidebarOpen,
			OnSelect:  func() { ws.SavePrefs(func(pf *Prefs) { pf.SidebarOpen = !pf.SidebarOpen }) },
		},
		desktop.MenuItem{
			Label:     tr.T("workspace.includeSubfolders"),
			Checkable: true,
			Checked:   p.IncludeSubs,
			OnSelect:  func() { ws.SavePrefs(func(pf *Prefs) { pf.IncludeSubs = !pf.IncludeSubs }) },
		},
		desktop.MenuItem{
			Label:     tr.T("contextMenu.showInspector"),
			Checkable: true,
			Checked:   p.InspectorOpen,
			OnSelect:  func() { ws.SavePrefs(func(pf *Prefs) { pf.InspectorOpen = !pf.InspectorOpen }) },
		},
		desktop.MenuItem{
			Label:     tr.T("contextMenu.showName"),
			Checkable: true,
			Checked:   p.ShowNames,
			OnSelect:  func() { ws.SavePrefs(func(pf *Prefs) { pf.ShowNames = !pf.ShowNames }) },
		},
		desktop.MenuItem{
			Label: tr.T("contextMenu.layout"),
			Items: []desktop.MenuItem{
				{
					Label:    tr.T("contextMenu.layoutJustified"),
					Radio:    true,
					Checked:  layoutMode == "justified",
					OnSelect: func() { ws.SavePrefs(func(pf *Prefs) { pf.LayoutMode = "justified" }) },
				},
				{
					Label:    tr.T("contextMenu.layoutGrid"),
					Radio:    true,
					Checked:  layoutMode == "grid",
					OnSelect: func() { ws.SavePrefs(func(pf *Prefs) { pf.LayoutMode = "grid" }) },
				},
				{
					Label:    tr.T("contextMenu.layoutList"),
					Radio:    true,
					Checked:  layoutMode == "list",
					OnSelect: func() { ws.SavePrefs(func(pf *Prefs) { pf.LayoutMode = "list" }) },
				},
			},
		},
		desktop.MenuItem{
			Label: tr.T("contextMenu.thumbnail"),
			Items: func() []desktop.MenuItem {
				sizes := []int{120, 190, 280, 360}
				out := make([]desktop.MenuItem, 0, len(sizes))
				for _, sz := range sizes {
					r := sz
					out = append(out, desktop.MenuItem{
						Label:    fmt.Sprintf("%d px", r),
						Radio:    true,
						Checked:  int(curRowH+0.5) == r,
						OnSelect: func() { ws.SetRowHeight(float64(r), true) },
					})
				}
				return out
			}(),
		},
	)
	return items
}

func itemContextMenu(ws *Workspace, tr *i18n.Bundle, item core.Item) []desktop.MenuItem {
	if item.FilePath == "" && ws.svc != nil {
		if full, err := ws.svc.GetItem(item.ID); err == nil && full != nil {
			item = *full
		}
	}
	sel := ws.selectedIDs.Get()
	if len(sel) == 0 {
		sel = []string{item.ID}
	}

	if item.InTrash || ws.nav.Get() == NavTrash {
		items := []desktop.MenuItem{
			{
				Label: tr.T("contextMenu.restore"),
				OnSelect: func() {
					_ = ws.svc.BatchRestoreFromTrash(sel)
					ws.ClearSelection()
					ws.RefreshAll()
				},
			},
			{
				Label: tr.T("contextMenu.deletePermanently"),
				OnSelect: func() {
					for _, id := range sel {
						_ = ws.svc.DeleteItem(id)
					}
					ws.ClearSelection()
					ws.RefreshAll()
				},
			},
			{Separator: true},
		}
		return append(items, viewContextMenu(ws, tr)...)
	}

	items := []desktop.MenuItem{
		{
			Label:    tr.T("contextMenu.fullPreview"),
			OnSelect: func() { ws.OpenPreview(item.ID) },
		},
	}
	if ws.scope != nil && desktop.CanQuickLook(ws.scope) && item.FilePath != "" {
		items = append(items, desktop.MenuItem{
			Label:    "Quick Look",
			OnSelect: func() { desktop.QuickLook(ws.scope, []string{item.FilePath}, 0) },
		})
	}
	items = append(items,
		desktop.MenuItem{
			Label:    tr.T("contextMenu.openWithDefaultApp"),
			OnSelect: func() { _ = ws.svc.OpenWithDefaultApp(item.ID) },
		},
		desktop.MenuItem{
			Label:    tr.T("contextMenu.revealInFinder"),
			OnSelect: func() { _ = ws.svc.RevealInFinder(item.ID) },
		},
		desktop.MenuItem{
			Label: tr.T("contextMenu.copyFilePath"),
			OnSelect: func() {
				if item.FilePath != "" {
					_ = ws.svc.WriteClipboardText(item.FilePath)
					ws.Toast(ui.ToastInfo, tr.T("common.copied"))
				}
			},
		},
		desktop.MenuItem{
			Label:    tr.T("contextMenu.generateThumbnails"),
			OnSelect: func() { ws.RegenerateThumbnails(sel) },
		},
		desktop.MenuItem{Separator: true},
	)

	if len(sel) >= 2 {
		items = append(items, desktop.MenuItem{
			Label:    tr.T("variants.groupSelected"),
			OnSelect: func() { ws.GroupSelectedAsVariants(item.ID) },
		})
	}
	if len(item.Variants) > 0 {
		label := tr.T("variants.expand")
		if ws.expandedVariants.Get()[item.ID] {
			label = tr.T("variants.collapse")
		}
		items = append(items, desktop.MenuItem{
			Label:    label,
			OnSelect: func() { ws.ToggleVariantExpanded(item.ID) },
		})
	}
	primaryID := item.ID
	if item.VariantOf != "" {
		primaryID = item.VariantOf
	}
	items = append(items, desktop.MenuItem{
		Label:    tr.T("variants.addFile"),
		OnSelect: func() { ws.PickAndAddVariantFile(primaryID) },
	})
	if item.VariantOf != "" {
		items = append(items,
			desktop.MenuItem{
				Label: tr.T("variants.setPrimary"),
				OnSelect: func() {
					if _, err := ws.svc.SetPrimaryVariant(item.VariantOf, item.ID); err != nil {
						ws.Toast(ui.ToastError, err.Error())
						return
					}
					ws.RefreshAll()
				},
			},
			desktop.MenuItem{
				Label: tr.T("variants.unlink"),
				OnSelect: func() {
					if _, err := ws.svc.UnlinkVariant(item.VariantOf, item.ID); err != nil {
						ws.Toast(ui.ToastError, err.Error())
						return
					}
					ws.RefreshAll()
				},
			},
		)
	}

	items = append(items, desktop.MenuItem{Separator: true})

	opts := ws.FolderIndex().Options
	if len(opts) > 0 {
		sub := make([]desktop.MenuItem, 0, len(opts))
		for _, fOpt := range opts {
			opt := fOpt
			sub = append(sub, desktop.MenuItem{
				Label: opt.Name,
				OnSelect: func() {
					for _, id := range sel {
						if err := ws.svc.AddItemToFolder(id, opt.ID); err != nil {
							ws.Toast(ui.ToastError, err.Error())
							return
						}
					}
					ws.RefreshAll()
				},
			})
		}
		items = append(items, desktop.MenuItem{Label: tr.T("contextMenu.addToFolder"), Items: sub})
	}

	if ws.nav.Get() == NavFolder && ws.folderID.Get() != "" {
		curFolder := ws.folderID.Get()
		items = append(items, desktop.MenuItem{
			Label: tr.T("contextMenu.removeFromCurrentFolder"),
			OnSelect: func() {
				for _, id := range sel {
					_ = ws.svc.RemoveItemFromFolder(id, curFolder)
				}
				ws.ClearSelection()
				ws.RefreshAll()
			},
		})
	}

	items = append(items,
		desktop.MenuItem{
			Label:    tr.T("contextMenu.moveToTrash"),
			OnSelect: func() { ws.RequestDeleteSelected() },
		},
		desktop.MenuItem{Separator: true},
	)
	return append(items, viewContextMenu(ws, tr)...)
}
