package nsapp

import (
	"fmt"
	"slices"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/pkg/applogic"
	appui "bowerbird/pkg/ui"
	"github.com/owocc/bowerbird/shared/icons"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderFilterBar(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	colorOpen := nsgocore.NewSignal(cx, false)
	manageOpen := nsgocore.NewSignal(cx, false)
	pinnedMemo := nsgocore.NewMemoFunc(cx, func() []string {
		return slices.Clone(ws.prefs.Get().PinnedFilters)
	}, slices.Equal)

	return nsgocore.Show{
		When: func() bool { return ws.nav.Get() != NavTags && layoutFor(host).ShowFilterBar(ws) },
		Then: func(cx *nsgocore.Scope) nsgocore.Node {
			if host == nil || !host.IsMobile() {
				return renderDesktopSearchFilterBar(cx, host, ws, manageOpen)
			}
			return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				colors := ui.ColorsOf(cx)
				curNav := ws.nav.Get()
				pinnedFilters := pinnedMemo.Get()
				curFilters := ws.filters.Get()
				curSort := ws.sortOrder.Get()
				folderIdx := ws.FolderIndex()
				_ = ws.folders.Get()
				st := ws.stats.Get()

				children := make([]nsgocore.Node, 0, 12)

				children = append(children, appui.FilterSelect(appui.SelectSpec[string]{
					TestID: "filter-sort",
					Label:  tr.T("header.newest"),
					Value:  func() string { return curSort },
					Options: []ui.Option[string]{
						{Value: "desc", Label: tr.T("header.newest")},
						{Value: "asc", Label: tr.T("header.oldest")},
						{Value: "name_asc", Label: tr.T("header.nameAsc")},
						{Value: "name_desc", Label: tr.T("header.nameDesc")},
					},
					OnChange: func(v string) {
						ws.SavePrefs(func(p *Prefs) { p.SortOrder = v })
					},
				}))

				if curNav == NavFolder {
					children = append(children, appui.Checkbox(
						"filter-include-subs",
						tr.T("workspace.includeSubfolders"),
						func() bool { return ws.prefs.Get().IncludeSubs },
						func(v bool) { ws.SavePrefs(func(p *Prefs) { p.IncludeSubs = v }) },
					))
				}

				visible := applogic.VisibleFilterCriteria(pinnedFilters, curFilters)
				for _, crit := range visible {
					switch crit {
					case applogic.FilterType:
						curVal := firstOrEmpty(curFilters.Types)
						children = append(children, appui.FilterSelect(appui.SelectSpec[string]{
							TestID:      "filter-type",
							Label:       tr.T("filters.type"),
							Placeholder: tr.T("filters.type"),
							Value:       func() string { return curVal },
							Options: []ui.Option[string]{
								{Value: "", Label: tr.T("filters.allTypes")},
								{Value: "image", Label: tr.T("filter.type.image")},
								{Value: "video", Label: tr.T("filter.type.video")},
								{Value: "audio", Label: tr.T("filter.type.audio")},
								{Value: "document", Label: tr.T("filter.type.document")},
							},
							OnChange: func(v string) {
								ws.SetFilters(func(f *applogic.Filters) {
									f.SetSingleValue(applogic.FilterType, v)
								})
							},
						}))

					case applogic.FilterColor:
						children = append(children, renderColorFilterPopover(cx, host, ws, tr, colorOpen, curFilters, st))

					case applogic.FilterFolder:
						curVal := firstOrEmpty(curFilters.Folders)
						opts := make([]ui.Option[string], 0, len(folderIdx.Options)+2)
						opts = append(opts,
							ui.Option[string]{Value: "", Label: tr.T("filters.allFolders")},
							ui.Option[string]{Value: applogic.FilterFolderUncategorized, Label: tr.T("filters.uncategorized")},
						)
						for _, fOpt := range folderIdx.Options {
							opts = append(opts, ui.Option[string]{Value: fOpt.ID, Label: fOpt.Name})
						}
						children = append(children, appui.FilterSelect(appui.SelectSpec[string]{
							TestID:            "filter-folder",
							Label:             tr.T("filters.folder"),
							Placeholder:       tr.T("filters.folder"),
							Searchable:        len(opts) > 8,
							SearchPlaceholder: tr.T("contextMenu.searchFolderPlaceholder"),
							Empty:             tr.T("contextMenu.noResults"),
							Value:             func() string { return curVal },
							Options:           opts,
							Width:             156,
							OnChange: func(v string) {
								ws.SetFilters(func(f *applogic.Filters) {
									f.SetSingleValue(applogic.FilterFolder, v)
								})
							},
						}))

					case applogic.FilterOrientation:
						curVal := firstOrEmpty(curFilters.Orientations)
						children = append(children, appui.FilterSelect(appui.SelectSpec[string]{
							TestID:      "filter-orientation",
							Label:       tr.T("filters.orientation"),
							Placeholder: tr.T("filters.orientation"),
							Value:       func() string { return curVal },
							Options: []ui.Option[string]{
								{Value: "", Label: tr.T("filters.allOrientations")},
								{Value: "landscape", Label: tr.T("filter.orientation.landscape")},
								{Value: "portrait", Label: tr.T("filter.orientation.portrait")},
								{Value: "square", Label: tr.T("filter.orientation.square")},
							},
							OnChange: func(v string) {
								ws.SetFilters(func(f *applogic.Filters) {
									f.SetSingleValue(applogic.FilterOrientation, v)
								})
							},
						}))

					case applogic.FilterSize:
						curVal := firstOrEmpty(curFilters.Sizes)
						children = append(children, appui.FilterSelect(appui.SelectSpec[string]{
							TestID:      "filter-size",
							Label:       tr.T("filters.size"),
							Placeholder: tr.T("filters.size"),
							Value:       func() string { return curVal },
							Options: []ui.Option[string]{
								{Value: "", Label: tr.T("filters.sizeAll")},
								{Value: "small", Label: tr.T("filters.sizeSmall")},
								{Value: "medium", Label: tr.T("filters.sizeMedium")},
								{Value: "large", Label: tr.T("filters.sizeLarge")},
							},
							OnChange: func(v string) {
								ws.SetFilters(func(f *applogic.Filters) {
									f.SetSingleValue(applogic.FilterSize, v)
								})
							},
						}))

					case applogic.FilterURL:
						curVal := presenceValue(curFilters, "url")
						children = append(children, appui.FilterSelect(appui.SelectSpec[string]{
							TestID:      "filter-url",
							Label:       tr.T("filters.url"),
							Placeholder: tr.T("filters.url"),
							Value:       func() string { return curVal },
							Options: []ui.Option[string]{
								{Value: "", Label: tr.T("filters.urlAll")},
								{Value: "has", Label: tr.T("filters.urlHas")},
								{Value: "empty", Label: tr.T("filters.urlEmpty")},
							},
							OnChange: func(v string) {
								ws.SetFilters(func(f *applogic.Filters) {
									f.SetPresence("url", v)
								})
							},
						}))

					case applogic.FilterNotes:
						curVal := presenceValue(curFilters, "note")
						children = append(children, appui.FilterSelect(appui.SelectSpec[string]{
							TestID:      "filter-notes",
							Label:       tr.T("filters.notes"),
							Placeholder: tr.T("filters.notes"),
							Value:       func() string { return curVal },
							Options: []ui.Option[string]{
								{Value: "", Label: tr.T("filters.notesAll")},
								{Value: "has", Label: tr.T("filters.notesHas")},
								{Value: "empty", Label: tr.T("filters.notesEmpty")},
							},
							OnChange: func(v string) {
								ws.SetFilters(func(f *applogic.Filters) {
									f.SetPresence("note", v)
								})
							},
						}))

					case applogic.FilterRating:
						curVal := ""
						if curFilters.Unrated {
							curVal = "0"
						} else if len(curFilters.Ratings) > 0 {
							curVal = fmt.Sprintf("%d", curFilters.Ratings[0])
						}
						children = append(children, appui.FilterSelect(appui.SelectSpec[string]{
							TestID:      "filter-rating",
							Label:       tr.T("filters.rating"),
							Placeholder: tr.T("filters.rating"),
							Value:       func() string { return curVal },
							Options: []ui.Option[string]{
								{Value: "", Label: tr.T("filters.ratingAll")},
								{Value: "5", Label: "★★★★★ (5)"},
								{Value: "4", Label: "★★★★ (4)"},
								{Value: "3", Label: "★★★ (3)"},
								{Value: "2", Label: "★★ (2)"},
								{Value: "1", Label: "★ (1)"},
								{Value: "0", Label: tr.T("filters.ratingUnrated")},
							},
							OnChange: func(v string) {
								ws.SetFilters(func(f *applogic.Filters) {
									switch v {
									case "":
										f.SetRating(0, false)
									case "0":
										f.SetRating(0, true)
									default:
										stars := int(v[0] - '0')
										f.SetRating(stars, false)
									}
								})
							},
						}))
					}
				}

				children = append(children, renderManageFiltersPopover(cx, host, ws, tr, manageOpen))

				if applogic.HasActiveFilters(curFilters) || strings.TrimSpace(ws.searchQuery.Get()) != "" {
					children = append(children, appui.SmallButton(ui.ButtonGhost, "filter-reset", tr.T("filters.clearAll"), icons.X, ws.ClearFilters))
				}

				filterPadding := nsgocore.Edges{Left: 12, Right: 12, Top: 6, Bottom: 6}
				if host != nil && host.IsMobile() {
					safe := nsgocore.Insets(cx)
					filterPadding.Top = safe.Top + 56
				}

				return chromeBar(cx, host, ws, appui.ChromeBarSpec{
					TestID: "filter-bar",
					Style: nsgocore.Style{
						Direction:  nsgocore.Row,
						Wrap:       nsgocore.Wrap,
						AlignItems: nsgocore.AlignCenter,
						Gap:        6,
						Padding:    filterPadding,
					},
					GlassRadius:   12,
					GlassMargin:   nsgocore.Edges{Left: 10, Right: 10, Top: 4, Bottom: 4},
					StandardBg:    colors.Background,
					StandardEdges: nsgocore.Edges{Bottom: 1},
					Children:      children,
				})
			})
		},
	}
}

func renderColorFilterPopover(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle, open *nsgocore.Signal[bool], cur applogic.Filters, st *core.WorkspaceStats) nsgocore.Node {
	selectedColor := firstOrEmpty(cur.Colors)
	label := tr.T("filters.color")
	variant := ui.ButtonOutline
	if selectedColor != "" {
		label = selectedColor
		variant = ui.ButtonPrimary
	}

	swatches := make([]string, 0, len(applogic.PresetFilterColors)+8)
	seen := make(map[string]bool)
	if st != nil {
		for _, c := range st.TopColors {
			up := strings.ToUpper(strings.TrimSpace(c))
			if up != "" && !seen[up] {
				seen[up] = true
				swatches = append(swatches, c)
			}
		}
	}
	for _, c := range applogic.PresetFilterColors {
		up := strings.ToUpper(c)
		if !seen[up] {
			seen[up] = true
			swatches = append(swatches, c)
		}
	}

	popChildren := []nsgocore.Node{
		ui.Text(tr.T("filters.color"), 12, ui.Semibold, ui.ColorsOf(cx).Text),
		appui.ColorSwatchBar(cx, swatches, func() string {
			return firstOrEmpty(ws.filters.Get().Colors)
		}, func(hex string) {
			open.Set(false)
			ws.ToggleColorFilter(hex)
		}, "filter-color-swatches"),
	}
	if selectedColor != "" {
		popChildren = append(popChildren, appui.Button(appui.ButtonSpec{
			TestID:    "filter-color-clear",
			Text:      tr.T("filters.allColors"),
			Variant:   ui.ButtonGhost,
			Size:      ui.SizeSmall,
			FullWidth: true,
			OnPress: func() {
				open.Set(false)
				ws.SetFilters(func(f *applogic.Filters) {
					f.SetSingleValue(applogic.FilterColor, "")
				})
			},
		}))
	}

	return appPopover(cx, host, ws, appui.PopoverSpec{
		TestID:       "filter-color",
		Open:         open.Get,
		OnOpenChange: func(v bool, _ base.Reason) { open.Set(v) },
		Trigger:      appui.SmallButton(variant, "filter-color-btn", label, icons.Palette, nil),
		Width:        220,
		Gap:          8,
		Children:     popChildren,
	})
}

func renderManageFiltersPopover(cx *nsgocore.Scope, host *Host, ws *Workspace, tr *i18n.Bundle, open *nsgocore.Signal[bool]) nsgocore.Node {
	labels := map[string]string{
		applogic.FilterType:        tr.T("filters.type"),
		applogic.FilterColor:       tr.T("filters.color"),
		applogic.FilterFolder:      tr.T("filters.folder"),
		applogic.FilterOrientation: tr.T("filters.orientation"),
		applogic.FilterSize:        tr.T("filters.size"),
		applogic.FilterURL:         tr.T("filters.url"),
		applogic.FilterNotes:       tr.T("filters.notes"),
		applogic.FilterRating:      tr.T("filters.rating"),
	}
	rows := make([]nsgocore.Node, 0, len(applogic.AllFilterCriteria)+1)
	rows = append(rows, ui.Text(tr.T("filters.manageFilters"), 12, ui.Semibold, ui.ColorsOf(cx).Text))
	for _, crit := range applogic.AllFilterCriteria {
		c := crit
		rows = append(rows, appui.Checkbox(
			"filter-pin-"+c,
			labels[c],
			func() bool { return slices.Contains(ws.prefs.Get().PinnedFilters, c) },
			func(bool) {
				ws.SavePrefs(func(p *Prefs) {
					p.PinnedFilters = applogic.TogglePinnedFilter(p.PinnedFilters, c)
				})
			},
		))
	}
	return appPopover(cx, host, ws, appui.PopoverSpec{
		TestID:       "filter-manage",
		Open:         open.Get,
		OnOpenChange: func(v bool, _ base.Reason) { open.Set(v) },
		Trigger:      appui.SmallButton(ui.ButtonGhost, "filter-manage-btn", tr.T("filters.manageFilters"), icons.SlidersHorizontal, nil),
		Width:        190,
		Gap:          6,
		Children:     rows,
	})
}

func renderDesktopSearchFilterBar(cx *nsgocore.Scope, host *Host, ws *Workspace, open *nsgocore.Signal[bool]) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	filterButtonSlot := langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
		curFilters := ws.filters.Get()
		curSort := ws.sortOrder.Get()
		curNav := ws.nav.Get()
		folderIdx := ws.FolderIndex()
		_ = ws.folders.Get()
		st := ws.stats.Get()
		count := activeFilterCount(curFilters)

		swatches := make([]string, 0, len(applogic.PresetFilterColors)+8)
		seen := make(map[string]bool)
		if st != nil {
			for _, c := range st.TopColors {
				up := strings.ToUpper(strings.TrimSpace(c))
				if up != "" && !seen[up] {
					seen[up] = true
					swatches = append(swatches, c)
				}
			}
		}
		for _, c := range applogic.PresetFilterColors {
			up := strings.ToUpper(c)
			if !seen[up] {
				seen[up] = true
				swatches = append(swatches, c)
			}
		}

		folderOpts := make([]ui.Option[string], 0, len(folderIdx.Options)+2)
		folderOpts = append(folderOpts,
			ui.Option[string]{Value: "", Label: tr.T("filters.allFolders")},
			ui.Option[string]{Value: applogic.FilterFolderUncategorized, Label: tr.T("filters.uncategorized")},
		)
		for _, fOpt := range folderIdx.Options {
			folderOpts = append(folderOpts, ui.Option[string]{Value: fOpt.ID, Label: fOpt.Name})
		}

		ratingVal := ""
		if curFilters.Unrated {
			ratingVal = "0"
		} else if len(curFilters.Ratings) > 0 {
			ratingVal = fmt.Sprintf("%d", curFilters.Ratings[0])
		}

		fieldRow := func(label string, control nsgocore.Node) nsgocore.Node {
			return nsgocore.View{
				Style: nsgocore.Style{Gap: 4},
				Children: []nsgocore.Node{
					ui.Text(label, 11, ui.Medium, colors.Muted),
					control,
				},
			}
		}

		popChildren := make([]nsgocore.Node, 0, 12)
		popChildren = append(popChildren, fieldRow(tr.T("header.newest"), appui.FilterSelect(appui.SelectSpec[string]{
			TestID: "filter-sort",
			Label:  tr.T("header.newest"),
			Value:  func() string { return curSort },
			Options: []ui.Option[string]{
				{Value: "desc", Label: tr.T("header.newest")},
				{Value: "asc", Label: tr.T("header.oldest")},
				{Value: "name_asc", Label: tr.T("header.nameAsc")},
				{Value: "name_desc", Label: tr.T("header.nameDesc")},
			},
			OnChange: func(v string) {
				ws.SavePrefs(func(p *Prefs) { p.SortOrder = v })
			},
		})))

		if curNav == NavFolder {
			popChildren = append(popChildren, appui.Checkbox(
				"filter-include-subs",
				tr.T("workspace.includeSubfolders"),
				func() bool { return ws.prefs.Get().IncludeSubs },
				func(v bool) { ws.SavePrefs(func(p *Prefs) { p.IncludeSubs = v }) },
			))
		}

		popChildren = append(popChildren,
			fieldRow(tr.T("filters.type"), appui.FilterSelect(appui.SelectSpec[string]{
				TestID:      "filter-type",
				Label:       tr.T("filters.type"),
				Placeholder: tr.T("filters.allTypes"),
				Value:       func() string { return firstOrEmpty(curFilters.Types) },
				Options: []ui.Option[string]{
					{Value: "", Label: tr.T("filters.allTypes")},
					{Value: "image", Label: tr.T("filter.type.image")},
					{Value: "video", Label: tr.T("filter.type.video")},
					{Value: "audio", Label: tr.T("filter.type.audio")},
					{Value: "document", Label: tr.T("filter.type.document")},
				},
				OnChange: func(v string) {
					ws.SetFilters(func(f *applogic.Filters) { f.SetSingleValue(applogic.FilterType, v) })
				},
			})),
			fieldRow(tr.T("filters.color"), nsgocore.View{
				Style: nsgocore.Style{Gap: 6},
				Children: []nsgocore.Node{
					appui.ColorSwatchBar(cx, swatches, func() string {
						return firstOrEmpty(ws.filters.Get().Colors)
					}, func(hex string) {
						ws.ToggleColorFilter(hex)
					}, "filter-color-swatches"),
				},
			}),
			fieldRow(tr.T("filters.folder"), appui.FilterSelect(appui.SelectSpec[string]{
				TestID:            "filter-folder",
				Label:             tr.T("filters.folder"),
				Placeholder:       tr.T("filters.allFolders"),
				Searchable:        len(folderOpts) > 8,
				SearchPlaceholder: tr.T("contextMenu.searchFolderPlaceholder"),
				Empty:             tr.T("contextMenu.noResults"),
				Value:             func() string { return firstOrEmpty(curFilters.Folders) },
				Options:           folderOpts,
				OnChange: func(v string) {
					ws.SetFilters(func(f *applogic.Filters) { f.SetSingleValue(applogic.FilterFolder, v) })
				},
			})),
			nsgocore.View{
				Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 8},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
						Children: []nsgocore.Node{
							fieldRow(tr.T("filters.orientation"), appui.FilterSelect(appui.SelectSpec[string]{
								TestID:      "filter-orientation",
								Label:       tr.T("filters.orientation"),
								Placeholder: tr.T("filters.allOrientations"),
								Value:       func() string { return firstOrEmpty(curFilters.Orientations) },
								Options: []ui.Option[string]{
									{Value: "", Label: tr.T("filters.allOrientations")},
									{Value: "landscape", Label: tr.T("filter.orientation.landscape")},
									{Value: "portrait", Label: tr.T("filter.orientation.portrait")},
									{Value: "square", Label: tr.T("filter.orientation.square")},
								},
								OnChange: func(v string) {
									ws.SetFilters(func(f *applogic.Filters) { f.SetSingleValue(applogic.FilterOrientation, v) })
								},
							})),
						},
					},
					nsgocore.View{
						Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
						Children: []nsgocore.Node{
							fieldRow(tr.T("filters.size"), appui.FilterSelect(appui.SelectSpec[string]{
								TestID:      "filter-size",
								Label:       tr.T("filters.size"),
								Placeholder: tr.T("filters.sizeAll"),
								Value:       func() string { return firstOrEmpty(curFilters.Sizes) },
								Options: []ui.Option[string]{
									{Value: "", Label: tr.T("filters.sizeAll")},
									{Value: "small", Label: tr.T("filters.sizeSmall")},
									{Value: "medium", Label: tr.T("filters.sizeMedium")},
									{Value: "large", Label: tr.T("filters.sizeLarge")},
								},
								OnChange: func(v string) {
									ws.SetFilters(func(f *applogic.Filters) { f.SetSingleValue(applogic.FilterSize, v) })
								},
							})),
						},
					},
				},
			},
			fieldRow(tr.T("filters.rating"), appui.FilterSelect(appui.SelectSpec[string]{
				TestID:      "filter-rating",
				Label:       tr.T("filters.rating"),
				Placeholder: tr.T("filters.ratingAll"),
				Value:       func() string { return ratingVal },
				Options: []ui.Option[string]{
					{Value: "", Label: tr.T("filters.ratingAll")},
					{Value: "5", Label: "★★★★★ (5)"},
					{Value: "4", Label: "★★★★ (4)"},
					{Value: "3", Label: "★★★ (3)"},
					{Value: "2", Label: "★★ (2)"},
					{Value: "1", Label: "★ (1)"},
					{Value: "0", Label: tr.T("filters.ratingUnrated")},
				},
				OnChange: func(v string) {
					ws.SetFilters(func(f *applogic.Filters) {
						switch v {
						case "":
							f.SetRating(0, false)
						case "0":
							f.SetRating(0, true)
						default:
							f.SetRating(int(v[0]-'0'), false)
						}
					})
				},
			})),
			nsgocore.View{
				Style: nsgocore.Style{Direction: nsgocore.Row, Gap: 8},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
						Children: []nsgocore.Node{
							fieldRow(tr.T("filters.url"), appui.FilterSelect(appui.SelectSpec[string]{
								TestID:      "filter-url",
								Label:       tr.T("filters.url"),
								Placeholder: tr.T("filters.urlAll"),
								Value:       func() string { return presenceValue(curFilters, "url") },
								Options: []ui.Option[string]{
									{Value: "", Label: tr.T("filters.urlAll")},
									{Value: "has", Label: tr.T("filters.urlHas")},
									{Value: "empty", Label: tr.T("filters.urlEmpty")},
								},
								OnChange: func(v string) {
									ws.SetFilters(func(f *applogic.Filters) { f.SetPresence("url", v) })
								},
							})),
						},
					},
					nsgocore.View{
						Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
						Children: []nsgocore.Node{
							fieldRow(tr.T("filters.notes"), appui.FilterSelect(appui.SelectSpec[string]{
								TestID:      "filter-notes",
								Label:       tr.T("filters.notes"),
								Placeholder: tr.T("filters.notesAll"),
								Value:       func() string { return presenceValue(curFilters, "note") },
								Options: []ui.Option[string]{
									{Value: "", Label: tr.T("filters.notesAll")},
									{Value: "has", Label: tr.T("filters.notesHas")},
									{Value: "empty", Label: tr.T("filters.notesEmpty")},
								},
								OnChange: func(v string) {
									ws.SetFilters(func(f *applogic.Filters) { f.SetPresence("note", v) })
								},
							})),
						},
					},
				},
			},
		)

		popChildren = append(popChildren,
			nsgocore.Show{
				When: func() bool {
					return activeFilterCount(ws.filters.Get()) > 0 || strings.TrimSpace(ws.searchQuery.Get()) != ""
				},
				Then: func(*nsgocore.Scope) nsgocore.Node {
					return nsgocore.View{
						Style: nsgocore.Style{Gap: 8},
						Children: []nsgocore.Node{
							appui.HairlineDivider(cx, nsgocore.Symmetric(2, 0)),
							appui.Button(appui.ButtonSpec{
								TestID:    "filter-reset",
								Text:      tr.T("filters.clearAll"),
								Variant:   ui.ButtonGhost,
								Size:      ui.SizeSmall,
								Icon:      icons.X,
								FullWidth: true,
								OnPress: func() {
									open.Set(false)
									ws.ClearFilters()
								},
							}),
						},
					}
				},
			},
		)

		triggerChildren := []nsgocore.Node{
			ui.Icon(icons.SlidersHorizontal, 13, func() nsgocore.Color {
				if count > 0 || open.Get() {
					return colors.Text()
				}
				return colors.Muted()
			}),
			ui.Text(tr.T("header.filters"), 12, ui.Medium, func() nsgocore.Color {
				if count > 0 || open.Get() {
					return colors.Text()
				}
				return colors.Muted()
			}),
		}
		if count > 0 {
			triggerChildren = append(triggerChildren, nsgocore.View{
				Style: nsgocore.Style{
					MinWidth:       nsgocore.Pt(16),
					Height:         nsgocore.Pt(16),
					Padding:        nsgocore.Symmetric(0, 4),
					CornerRadius:   8,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
				},
				StyleFunc: ui.Filled(colors.Accent),
				Children: []nsgocore.Node{
					ui.Text(fmt.Sprintf("%d", count), 10, ui.Semibold, colors.OnAccent),
				},
			})
		}

		filterBtn := base.Popover{
			TestID:       "filter-manage",
			Open:         open.Get,
			Placement:    nsgocore.PlaceBottom,
			Align:        nsgocore.AlignEnd,
			Offset:       4,
			Margin:       8,
			OnOpenChange: func(v bool, _ base.Reason) { open.Set(v) },
			Style: nsgocore.Style{
				Height:         nsgocore.Pt(28),
				Padding:        nsgocore.Symmetric(0, 10),
				CornerRadius:   8,
				BorderWidth:    1,
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				Gap:            6,
				FlexShrink:     nsgocore.NoShrink,
			},
			StyleFunc: func() nsgocore.Style {
				if liquidGlassEnabled(cx, host, ws) {
					return appui.GlassCapsuleStyle(cx, 8, true)
				}
				if count > 0 || open.Get() {
					return nsgocore.Style{Background: colors.Inset(), BorderColor: colors.Border()}
				}
				return nsgocore.Style{
					Background:  nsgocore.Transparent,
					BorderColor: colors.Border(),
					Hover:       &nsgocore.Style{Background: colors.Hover()},
				}
			},
			PopupStyle: nsgocore.Style{
				Width:        nsgocore.Pt(280),
				Padding:      nsgocore.All(12),
				CornerRadius: 10,
				BorderWidth:  1,
				Gap:          10,
			},
			PopupStyleFunc: func() nsgocore.Style {
				if liquidGlassEnabled(cx, host, ws) {
					return appui.GlassPopoverStyle(cx, 12)
				}
				return ui.FinOf(cx).Menu().Over(nsgocore.Style{
					BorderColor: colors.Border(),
					Color:       colors.Text(),
				})
			},
			Trigger: nsgocore.View{
				TestID:   "filter-manage-btn",
				Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
				Children: triggerChildren,
			},
			Children: popChildren,
		}

		return filterBtn
	})

	searchSlot := nsgocore.View{
		Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0), Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
		Children: []nsgocore.Node{
			langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				return nsgocore.View{
					Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
					Children: []nsgocore.Node{
						glassSearchInput(cx, host, ws, appui.InputSpec{
							TestID:      "header-search",
							Ref:         ws.searchRef,
							Placeholder: tr.T("header.searchPlaceholder"),
							Value:       ws.searchQuery.Get,
							OnChange:    ws.SetSearch,
							OnSubmit:    ws.SetSearch,
							FullWidth:   true,
						}),
					},
				}
			}),
			nsgocore.Show{
				When: func() bool { return strings.TrimSpace(ws.searchQuery.Get()) != "" },
				Then: func(*nsgocore.Scope) nsgocore.Node {
					return langDynamic(host, func(_ *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
						return appui.GhostIconButton("header-clear-search", icons.X, tr.T("header.clearFilters"), 24, func() {
							ws.SetSearch("")
						})
					})
				},
			},
		},
	}

	return chromeBar(cx, host, ws, appui.ChromeBarSpec{
		TestID: "filter-bar",
		Style: nsgocore.Style{
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			Height:     nsgocore.Pt(appui.PanelHeaderHeight),
			Padding:    nsgocore.Symmetric(0, 12),
			Gap:        8,
			FlexShrink: nsgocore.NoShrink,
		},
		GlassRadius:   10,
		GlassMargin:   nsgocore.Edges{Left: 10, Right: 10, Top: 4, Bottom: 4},
		StandardBg:    colors.Background,
		StandardEdges: nsgocore.Edges{Bottom: 1},
		Children:      []nsgocore.Node{searchSlot, filterButtonSlot},
	})
}

func activeFilterCount(f applogic.Filters) int {
	n := 0
	if len(f.Types) > 0 {
		n++
	}
	if len(f.Colors) > 0 {
		n++
	}
	if len(f.Folders) > 0 {
		n++
	}
	if len(f.Orientations) > 0 {
		n++
	}
	if len(f.Sizes) > 0 {
		n++
	}
	if len(f.Ratings) > 0 || f.Unrated {
		n++
	}
	if slices.Contains(f.Has, "url") || slices.Contains(f.No, "url") {
		n++
	}
	if slices.Contains(f.Has, "note") || slices.Contains(f.No, "note") {
		n++
	}
	return n
}

func firstOrEmpty(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[0]
}

func presenceValue(f applogic.Filters, field string) string {
	if slices.Contains(f.Has, field) {
		return "has"
	}
	if slices.Contains(f.No, field) {
		return "empty"
	}
	return ""
}
