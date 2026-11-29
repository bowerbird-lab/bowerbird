package nsapp

import (
	"fmt"
	"slices"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/applogic"
	"bowerbird/internal/i18n"
	"github.com/owocc/bowerbird/shared/uikit"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// renderFilterBar renders sort order, pinned & active multi-facet filter controls,
// include-subfolders toggle, filter pin manager, and reset filters button.
func renderFilterBar(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	colorOpen := nsgocore.NewSignal(cx, false)
	manageOpen := nsgocore.NewSignal(cx, false)
	pinnedMemo := nsgocore.NewMemoFunc(cx, func() []string {
		return slices.Clone(ws.prefs.Get().PinnedFilters)
	}, slices.Equal)

	return nsgocore.Show{
		When: func() bool { return ws.nav.Get() != NavTags },
		Then: func(cx *nsgocore.Scope) nsgocore.Node {
			return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				if host != nil && host.langVer != nil {
					_ = host.langVer.Get()
				}
				tr := host.Translator()
				colors := ui.ColorsOf(cx)
				curNav := ws.nav.Get()
				pinnedFilters := pinnedMemo.Get()
				curFilters := ws.filters.Get()
				curSort := ws.sortOrder.Get()
				folderIdx := ws.FolderIndex()
				_ = ws.folders.Get()
				st := ws.stats.Get()

				pillStyle := nsgocore.Style{
					Width:    nsgocore.Pt(132),
					Height:   nsgocore.Pt(28),
					FontSize: 12,
				}

				children := make([]nsgocore.Node, 0, 12)

				// Sort dropdown
				children = append(children, ui.Select[string]{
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
					Style: pillStyle,
				})

				// Include subfolders toggle when browsing a folder
				if curNav == NavFolder {
					children = append(children, ui.Checkbox{
						TestID:  "filter-include-subs",
						Text:    tr.T("workspace.includeSubfolders"),
						Checked: func() bool { return ws.prefs.Get().IncludeSubs },
						OnChange: func(v bool) {
							ws.SavePrefs(func(p *Prefs) { p.IncludeSubs = v })
						},
					})
				}

				// Visible pinned / active filter facets
				visible := applogic.VisibleFilterCriteria(pinnedFilters, curFilters)
				for _, crit := range visible {
					switch crit {
					case applogic.FilterType:
						curVal := firstOrEmpty(curFilters.Types)
						children = append(children, ui.Select[string]{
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
							Style: pillStyle,
						})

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
						children = append(children, ui.Select[string]{
							TestID:            "filter-folder",
							Label:             tr.T("filters.folder"),
							Placeholder:       tr.T("filters.folder"),
							Searchable:        len(opts) > 8,
							SearchPlaceholder: tr.T("contextMenu.searchFolderPlaceholder"),
							Empty:             tr.T("contextMenu.noResults"),
							Value:             func() string { return curVal },
							Options:           opts,
							OnChange: func(v string) {
								ws.SetFilters(func(f *applogic.Filters) {
									f.SetSingleValue(applogic.FilterFolder, v)
								})
							},
							Style: pillStyle.Merge(nsgocore.Style{Width: nsgocore.Pt(156)}),
						})

					case applogic.FilterOrientation:
						curVal := firstOrEmpty(curFilters.Orientations)
						children = append(children, ui.Select[string]{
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
							Style: pillStyle,
						})

					case applogic.FilterSize:
						curVal := firstOrEmpty(curFilters.Sizes)
						children = append(children, ui.Select[string]{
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
							Style: pillStyle,
						})

					case applogic.FilterURL:
						curVal := presenceValue(curFilters, "url")
						children = append(children, ui.Select[string]{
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
							Style: pillStyle,
						})

					case applogic.FilterNotes:
						curVal := presenceValue(curFilters, "note")
						children = append(children, ui.Select[string]{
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
							Style: pillStyle,
						})

					case applogic.FilterRating:
						curVal := ""
						if curFilters.Unrated {
							curVal = "0"
						} else if len(curFilters.Ratings) > 0 {
							curVal = fmt.Sprintf("%d", curFilters.Ratings[0])
						}
						children = append(children, ui.Select[string]{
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
							Style: pillStyle,
						})
					}
				}

				// Manage pinned filters popover
				children = append(children, renderManageFiltersPopover(cx, host, ws, tr, manageOpen))

				// Reset all active filters / query button
				if applogic.HasActiveFilters(curFilters) || strings.TrimSpace(ws.searchQuery.Get()) != "" {
					children = append(children, ui.Button{
						TestID:  "filter-reset",
						Text:    tr.T("filters.clearAll"),
						Icon:    lucide.X,
						Variant: ui.ButtonGhost,
						Size:    ui.SizeSmall,
						OnPress: ws.ClearFilters,
					})
				}

				return nsgocore.View{
					TestID: "filter-bar",
					Style: nsgocore.Style{
						Direction:  nsgocore.Row,
						Wrap:       nsgocore.Wrap,
						AlignItems: nsgocore.AlignCenter,
						Gap:        6,
						Padding:    nsgocore.Edges{Left: 12, Right: 12, Top: 6, Bottom: 6},
					},
					StyleFunc: func() nsgocore.Style {
						if liquidGlassEnabled(cx, host, ws) {
							return glassPanelStyle(cx, 12).Merge(nsgocore.Style{
								Margin:      nsgocore.Edges{Left: 10, Right: 10, Top: 4, Bottom: 4},
								BorderColor: nsgocore.Transparent,
							})
						}
						return nsgocore.Style{
							Background:  colors.Background(),
							Borders:     nsgocore.Edges{Bottom: 1},
							BorderColor: colors.Border(),
						}
					},
					Children: children,
				}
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
		uikit.ColorSwatchBar(cx, swatches, func() string {
			return firstOrEmpty(ws.filters.Get().Colors)
		}, func(hex string) {
			open.Set(false)
			ws.ToggleColorFilter(hex)
		}, "filter-color-swatches"),
	}
	if selectedColor != "" {
		popChildren = append(popChildren, ui.Button{
			TestID:  "filter-color-clear",
			Text:    tr.T("filters.allColors"),
			Variant: ui.ButtonGhost,
			Size:    ui.SizeSmall,
			Style:   nsgocore.Style{Width: nsgocore.Pct(100)},
			OnPress: func() {
				open.Set(false)
				ws.SetFilters(func(f *applogic.Filters) {
					f.SetSingleValue(applogic.FilterColor, "")
				})
			},
		})
	}

	var popStyle nsgocore.Style
	if liquidGlassEnabled(cx, host, ws) {
		popStyle = glassPopoverStyle(cx, 14)
	}
	return ui.Popover{
		TestID:       "filter-color",
		Open:         open.Get,
		OnOpenChange: func(v bool, _ base.Reason) { open.Set(v) },
		Style:        popStyle,
		Trigger: ui.Button{
			TestID:  "filter-color-btn",
			Text:    label,
			Icon:    lucide.Palette,
			Variant: variant,
			Size:    ui.SizeSmall,
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style:    nsgocore.Style{Width: nsgocore.Pt(220), Gap: 8},
				Children: popChildren,
			},
		},
	}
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
		rows = append(rows, ui.Checkbox{
			TestID: "filter-pin-" + c,
			Text:   labels[c],
			Checked: func() bool {
				return slices.Contains(ws.prefs.Get().PinnedFilters, c)
			},
			OnChange: func(bool) {
				ws.SavePrefs(func(p *Prefs) {
					p.PinnedFilters = applogic.TogglePinnedFilter(p.PinnedFilters, c)
				})
			},
		})
	}
	var popStyle nsgocore.Style
	if liquidGlassEnabled(cx, host, ws) {
		popStyle = glassPopoverStyle(cx, 14)
	}
	return ui.Popover{
		TestID:       "filter-manage",
		Open:         open.Get,
		OnOpenChange: func(v bool, _ base.Reason) { open.Set(v) },
		Style:        popStyle,
		Trigger: ui.Button{
			TestID:  "filter-manage-btn",
			Text:    tr.T("filters.manageFilters"),
			Icon:    lucide.SlidersHorizontal,
			Variant: ui.ButtonGhost,
			Size:    ui.SizeSmall,
		},
		Children: []nsgocore.Node{
			nsgocore.View{
				Style:    nsgocore.Style{Width: nsgocore.Pt(190), Gap: 6},
				Children: rows,
			},
		},
	}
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
