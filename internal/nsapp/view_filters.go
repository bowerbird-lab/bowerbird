package nsapp

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/pkg/aisearch"
	"bowerbird/pkg/applogic"
	"bowerbird/pkg/gallery"
	appui "bowerbird/pkg/ui"
	"github.com/owocc/bowerbird/shared/icons"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

var eyedropperSVG, _ = nsgocore.ParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2 22l1-1h3l9-9"/><path d="M3 21v-3l9-9"/><path d="M15 6l3.4-3.4a2.1 2.1 0 1 1 3 3L18 9l.4.4a2.1 2.1 0 1 1-3 3l-3.8-3.8a2.1 2.1 0 1 1 3-3l.4.4z"/></svg>`))

func eyedropperIcon() *nsgocore.SVG {
	return eyedropperSVG
}

func dedupeFilterColors(primary, presets []string) []string {
	type rgb struct{ r, g, b int }
	toRGB := func(c nsgocore.Color) rgb {
		return rgb{int((c >> 24) & 0xff), int((c >> 16) & 0xff), int((c >> 8) & 0xff)}
	}
	closeColor := func(a, b rgb) bool {
		dr := a.r - b.r
		if dr < 0 {
			dr = -dr
		}
		dg := a.g - b.g
		if dg < 0 {
			dg = -dg
		}
		db := a.b - b.b
		if db < 0 {
			db = -db
		}
		return dr+dg+db < 36
	}
	var out []string
	var kept []rgb
	add := func(raw string) {
		hex := strings.ToUpper(strings.TrimSpace(raw))
		if hex == "" {
			return
		}
		parsed, err := sharedtheme.ParseColor(hex)
		if err != nil {
			return
		}
		cur := toRGB(parsed)
		for _, prev := range kept {
			if closeColor(cur, prev) {
				return
			}
		}
		kept = append(kept, cur)
		out = append(out, hex)
	}
	for _, c := range presets {
		add(c)
	}
	for _, c := range primary {
		add(c)
	}
	return out
}

func formatRGBHex(c nsgocore.Color) string {
	return fmt.Sprintf("#%02X%02X%02X", (c>>24)&0xff, (c>>16)&0xff, (c>>8)&0xff)
}

func renderFilterBar(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	colorOpen := nsgocore.NewSignal(cx, false)
	manageOpen := nsgocore.NewSignal(cx, false)
	pinnedMemo := nsgocore.NewMemoFunc(cx, func() []string {
		return slices.Clone(ws.prefs.Get().PinnedFilters)
	}, slices.Equal)

	return nsgocore.Show{
		When: func() bool {
			return ws.nav.Get() != NavTags && ws.prefs.Get().LayoutMode != gallery.ModeFreeform && layoutFor(host).ShowFilterBar(ws)
		},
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

				children = append(children, appui.StyledFilterSelect(cx, appui.SelectSpec[string]{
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
						children = append(children, appui.StyledFilterSelect(cx, appui.SelectSpec[string]{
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
						if host == nil || !host.IsMobile() {
							children = append(children, renderColorFilterPopover(cx, host, ws, tr, colorOpen, curFilters, st))
						}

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
						children = append(children, appui.StyledFilterSelect(cx, appui.SelectSpec[string]{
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
						children = append(children, appui.StyledFilterSelect(cx, appui.SelectSpec[string]{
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
						children = append(children, appui.StyledFilterSelect(cx, appui.SelectSpec[string]{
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
						children = append(children, appui.StyledFilterSelect(cx, appui.SelectSpec[string]{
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
						children = append(children, appui.StyledFilterSelect(cx, appui.SelectSpec[string]{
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
						children = append(children, appui.StyledFilterSelect(cx, appui.SelectSpec[string]{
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

				if host == nil || !host.IsMobile() {
					children = append(children, renderManageFiltersPopover(cx, host, ws, tr, manageOpen))

					if applogic.HasActiveFilters(curFilters) || strings.TrimSpace(ws.searchQuery.Get()) != "" {
						children = append(children, appui.SmallButton(ui.ButtonGhost, "filter-reset", tr.T("filters.clearAll"), icons.X, ws.ClearFilters))
					}
				}

				filterPadding := nsgocore.Edges{Left: 12, Right: 12, Top: 6, Bottom: 6}
				if host != nil && host.IsMobile() {
					p := resolveMobilePalette(colors)
					safe := nsgocore.Insets(cx)
					filterCount := activeFilterCount(curFilters)
					q := strings.TrimSpace(ws.searchQuery.Get())

					var summaryParts []string
					if q != "" {
						summaryParts = append(summaryParts, tr.Tf("mobile.filterKeyword", map[string]any{"query": q}))
					}
					if filterCount > 0 {
						summaryParts = append(summaryParts, tr.Tf("mobile.filterSummary", map[string]any{"count": filterCount}))
					}

					var topColors []string
					if st != nil {
						topColors = st.TopColors
					}
					swatches := dedupeFilterColors(topColors, applogic.PresetFilterColors)
					if len(swatches) > 7 {
						swatches = swatches[:7]
					}
					selectedColor := firstOrEmpty(curFilters.Colors)

					swatchRowKids := make([]nsgocore.Node, 0, len(swatches)+1)
					for _, hex := range swatches {
						swHex := hex
						swColor, err := sharedtheme.ParseColor(swHex)
						if err != nil {
							continue
						}
						isOn := strings.EqualFold(selectedColor, swHex)
						ring := []nsgocore.BoxShadow{{Blur: 0, Spread: 0.5, Color: p.borderStrong}}
						if isOn {
							ring = []nsgocore.BoxShadow{
								{Blur: 0, Spread: 2, Color: p.bg},
								{Blur: 0, Spread: 3.5, Color: p.accent},
							}
						}
						swatchRowKids = append(swatchRowKids, nsgocore.View{
							TestID: "mobile-filter-color-" + strings.TrimPrefix(swHex, "#"),
							Role:   nsgocore.RoleButton,
							Style: nsgocore.Style{
								Width:        nsgocore.Pt(20),
								Height:       nsgocore.Pt(20),
								CornerRadius: 999,
								Background:   swColor,
								Shadows:      ring,
								FlexShrink:   nsgocore.NoShrink,
							},
							OnPress: func(nsgocore.PressEvent) {
								ws.ToggleColorFilter(swHex)
							},
						})
					}
					if filterCount > 0 || q != "" {
						swatchRowKids = append(swatchRowKids, nsgocore.View{Style: nsgocore.Style{FlexGrow: 1}})
						swatchRowKids = append(swatchRowKids, nsgocore.View{
							TestID: "filter-reset",
							Role:   nsgocore.RoleButton,
							Style: nsgocore.Style{
								Direction:    nsgocore.Row,
								AlignItems:   nsgocore.AlignCenter,
								Gap:          4,
								Height:       nsgocore.Pt(26),
								Padding:      nsgocore.Symmetric(0, 8),
								CornerRadius: 6,
								Pressed:      &nsgocore.Style{Background: p.surf2},
							},
							OnPress: func(nsgocore.PressEvent) { ws.ClearFilters() },
							Children: []nsgocore.Node{
								nsgocore.Icon{SVG: icons.X(), Style: nsgocore.Style{Width: nsgocore.Pt(12), Height: nsgocore.Pt(12), Color: p.fg3}},
								nsgocore.Text{Content: tr.T("mobile.reset"), Style: nsgocore.Style{FontSize: 11.5, FontWeight: ui.Medium, Color: p.fg3}},
							},
						})
					}

					wrapKids := []nsgocore.Node{
						nsgocore.View{
							TestID: "filter-bar",
							Style: nsgocore.Style{
								Margin:       nsgocore.Edges{Left: 12, Right: 12},
								Padding:      nsgocore.Symmetric(10, 11),
								CornerRadius: 12,
								Background:   p.cardBg,
								BorderWidth:  0.5,
								BorderColor:  p.borderSubtle,
								Gap:          9,
							},
							Children: []nsgocore.Node{
								nsgocore.View{
									Style:    nsgocore.Style{Direction: nsgocore.Row, Wrap: nsgocore.Wrap, AlignItems: nsgocore.AlignCenter, Gap: 6},
									Children: children,
								},
								nsgocore.View{
									Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8},
									Children: swatchRowKids,
								},
							},
						},
					}
					if len(summaryParts) > 0 {
						wrapKids = append(wrapKids, nsgocore.View{
							TestID: "mobile-filter-summary",
							Style: nsgocore.Style{
								Direction:      nsgocore.Row,
								AlignItems:     nsgocore.AlignCenter,
								JustifyContent: nsgocore.JustifySpaceBetween,
								Padding:        nsgocore.Edges{Top: 10, Left: 14, Right: 14, Bottom: 4},
							},
							Children: []nsgocore.Node{
								nsgocore.Text{
									Content: strings.Join(summaryParts, " · "),
									Style:   nsgocore.Style{FontSize: 11.5, Color: p.fg3},
								},
								nsgocore.Text{
									Content: tr.Tf("mobile.resultsCount", map[string]any{"count": formatMobileCount(mobileNavCount(ws))}),
									Style:   nsgocore.Style{FontSize: 11.5, Color: p.fg3},
								},
							},
						})
					}
					return nsgocore.View{
						Style: nsgocore.Style{
							Padding:    nsgocore.Edges{Top: safe.Top + 56, Bottom: 4},
							Background: p.bg,
							FlexShrink: nsgocore.NoShrink,
						},
						Children: wrapKids,
					}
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
	pickerOpen := nsgocore.NewSignal(cx, false)
	hexDraft := nsgocore.NewSignal(cx, firstOrEmpty(ws.filters.Get().Colors))
	filterButtonSlot := langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
		curFilters := ws.filters.Get()
		curSort := ws.sortOrder.Get()
		curNav := ws.nav.Get()
		folderIdx := ws.FolderIndex()
		_ = ws.folders.Get()
		st := ws.stats.Get()
		count := activeFilterCount(curFilters)
		selectedColor := firstOrEmpty(curFilters.Colors)

		var topColors []string
		if st != nil {
			topColors = st.TopColors
		}
		swatches := dedupeFilterColors(topColors, applogic.PresetFilterColors)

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

		fullSelectStyle := nsgocore.Style{Width: nsgocore.Pct(100)}

		applyCustomHex := func(raw string) {
			trimmed := strings.TrimSpace(raw)
			if trimmed == "" {
				hexDraft.Set("")
				ws.SetFilters(func(f *applogic.Filters) {
					f.SetSingleValue(applogic.FilterColor, "")
				})
				return
			}
			if !strings.HasPrefix(trimmed, "#") {
				trimmed = "#" + trimmed
			}
			parsed, err := sharedtheme.ParseColor(trimmed)
			if err != nil {
				return
			}
			normalized := formatRGBHex(parsed)
			hexDraft.Set(normalized)
			ws.SetFilters(func(f *applogic.Filters) {
				f.SetSingleValue(applogic.FilterColor, normalized)
			})
		}

		currentColorValue := func() nsgocore.Color {
			if c, err := sharedtheme.ParseColor(strings.TrimSpace(selectedColor)); err == nil {
				return c
			}
			return colors.Accent()
		}

		pickerTr, pickerOrigin, pickerStart, pickerEnd := overlayPopupMotion(cx, host, ws, nsgocore.PlaceLeft, nsgocore.AlignStart)
		customColorRow := nsgocore.View{
			Style: nsgocore.Style{
				Direction:  nsgocore.Row,
				AlignItems: nsgocore.AlignCenter,
				Gap:        6,
				Margin:     nsgocore.Edges{Top: 2},
			},
			Children: []nsgocore.Node{
				base.Popover{
					TestID:       "filter-color-picker",
					Open:         pickerOpen.Get,
					Placement:    nsgocore.PlaceLeft,
					Align:        nsgocore.AlignStart,
					Offset:       6,
					Margin:       8,
					OnOpenChange: func(v bool, _ base.Reason) { pickerOpen.Set(v) },
					Style: nsgocore.Style{
						Width:          nsgocore.Pt(28),
						Height:         nsgocore.Pt(28),
						CornerRadius:   8,
						BorderWidth:    1,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
						FlexShrink:     nsgocore.NoShrink,
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{
							Background:  colors.Inset(),
							BorderColor: colors.Border(),
							Hover:       &nsgocore.Style{Background: colors.Hover()},
						}
					},
					PopupStyle: nsgocore.Style{
						Padding:         nsgocore.All(10),
						CornerRadius:    10,
						BorderWidth:     1,
						TransformOrigin: pickerOrigin,
						Transition:      pickerTr,
					},
					PopupStyleFunc: func() nsgocore.Style {
						t, o, _, _ := overlayPopupMotion(cx, host, ws, nsgocore.PlaceLeft, nsgocore.AlignStart)
						st := overlayPopupStyle(cx, host, ws, 10)
						st.TransformOrigin = o
						st.Transition = t
						return st
					},
					StartingStyle: pickerStart,
					EndingStyle:   pickerEnd,
					Trigger: nsgocore.View{
						TestID: "filter-color-picker-btn",
						Label:  tr.T("filters.color"),
						Style:  nsgocore.Style{Width: nsgocore.Pt(28), Height: nsgocore.Pt(28), AlignItems: nsgocore.AlignCenter, JustifyContent: nsgocore.JustifyCenter},
						Children: []nsgocore.Node{
							nsgocore.View{
								Style: nsgocore.Style{Width: nsgocore.Pt(14), Height: nsgocore.Pt(14), CornerRadius: 7, BorderWidth: 1},
								StyleFunc: func() nsgocore.Style {
									if selectedColor != "" {
										if p, err := sharedtheme.ParseColor(selectedColor); err == nil {
											return nsgocore.Style{Background: p, BorderColor: colors.Border()}
										}
									}
									return nsgocore.Style{Background: nsgocore.Transparent, BorderColor: nsgocore.Transparent}
								},
								Children: func() []nsgocore.Node {
									if selectedColor == "" {
										return []nsgocore.Node{ui.Icon(icons.Palette, 13, colors.Muted)}
									}
									return nil
								}(),
							},
						},
					},
					Children: []nsgocore.Node{
						ui.ColorPicker{
							Value:   currentColorValue,
							NoAlpha: true,
							OnChange: func(c nsgocore.Color, _ string) {
								normalized := formatRGBHex(c)
								hexDraft.Set(normalized)
								ws.SetFilters(func(f *applogic.Filters) {
									f.SetSingleValue(applogic.FilterColor, normalized)
								})
							},
						},
					},
				},
				nsgocore.View{
					Style: nsgocore.Style{
						FlexGrow:     1,
						MinWidth:     nsgocore.Pt(0),
						Direction:    nsgocore.Row,
						AlignItems:   nsgocore.AlignCenter,
						Height:       nsgocore.Pt(28),
						CornerRadius: 8,
						BorderWidth:  1,
						Padding:      nsgocore.Edges{Left: 8, Right: 4},
						Gap:          6,
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{
							Background:  sharedtheme.RoleColor(cx, "inputBg"),
							BorderColor: colors.Border(),
						}
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							Style: nsgocore.Style{
								Width:        nsgocore.Pt(12),
								Height:       nsgocore.Pt(12),
								CornerRadius: 6,
								BorderWidth:  1,
								FlexShrink:   nsgocore.NoShrink,
							},
							StyleFunc: func() nsgocore.Style {
								raw := strings.TrimSpace(hexDraft.Get())
								if raw == "" {
									raw = selectedColor
								}
								if raw != "" && !strings.HasPrefix(raw, "#") {
									raw = "#" + raw
								}
								if p, err := sharedtheme.ParseColor(raw); err == nil {
									return nsgocore.Style{Background: p, BorderColor: colors.Border()}
								}
								return nsgocore.Style{Background: nsgocore.Transparent, BorderColor: colors.Border()}
							},
						},
						nsgocore.View{
							Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0)},
							Children: []nsgocore.Node{
								base.Input{
									TestID:      "filter-color-hex",
									Placeholder: "#RRGGBB",
									Value:       hexDraft.Get,
									OnChange:    hexDraft.Set,
									OnSubmit:    applyCustomHex,
									Style: nsgocore.Style{
										Width:       nsgocore.Pct(100),
										Height:      nsgocore.Pt(24),
										BorderWidth: 0,
										Background:  nsgocore.Transparent,
										Padding:     nsgocore.All(0),
										FontSize:    11.5,
									},
									StyleFunc: func() nsgocore.Style {
										return nsgocore.Style{
											Color:            colors.Text(),
											Background:       nsgocore.Transparent,
											BorderColor:      nsgocore.Transparent,
											PlaceholderColor: colors.Faint(),
										}
									},
								},
							},
						},
						nsgocore.Show{
							When: func() bool { return strings.TrimSpace(selectedColor) != "" || strings.TrimSpace(hexDraft.Get()) != "" },
							Then: func(*nsgocore.Scope) nsgocore.Node {
								return appui.GhostIconButton("filter-color-clear", icons.X, tr.T("filters.allColors"), 20, func() {
									applyCustomHex("")
								})
							},
						},
					},
				},
				base.ColorEyeDropper{
					TestID: "filter-color-eyedropper",
					Label:  tr.T("filters.color"),
					OnPick: func(c nsgocore.Color) {
						normalized := formatRGBHex(c)
						hexDraft.Set(normalized)
						ws.SetFilters(func(f *applogic.Filters) {
							f.SetSingleValue(applogic.FilterColor, normalized)
						})
					},
					Style: nsgocore.Style{
						Width:          nsgocore.Pt(28),
						Height:         nsgocore.Pt(28),
						CornerRadius:   8,
						BorderWidth:    1,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
						FlexShrink:     nsgocore.NoShrink,
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{
							Background:  colors.Background(),
							BorderColor: colors.Border(),
							Hover:       &nsgocore.Style{Background: colors.Hover()},
						}
					},
					Children: []nsgocore.Node{ui.Icon(eyedropperIcon, 13, colors.Muted)},
				},
			},
		}

		fieldRow := func(label string, control nsgocore.Node) nsgocore.Node {
			return nsgocore.View{
				Style: nsgocore.Style{Width: nsgocore.Pct(100), Gap: 4},
				Children: []nsgocore.Node{
					ui.Text(label, 11, ui.Medium, colors.Muted),
					control,
				},
			}
		}

		popChildren := make([]nsgocore.Node, 0, 12)
		popChildren = append(popChildren, fieldRow(tr.T("header.newest"), appui.StyledFilterSelect(cx, appui.SelectSpec[string]{
			TestID: "filter-sort",
			Label:  tr.T("header.newest"),
			Style:      fullSelectStyle,
			MotionMode: ws.MotionMode,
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
			fieldRow(tr.T("filters.type"), appui.StyledFilterSelect(cx, appui.SelectSpec[string]{
				TestID:      "filter-type",
				Label:       tr.T("filters.type"),
				Placeholder: tr.T("filters.allTypes"),
				Style:       fullSelectStyle,
				MotionMode:  ws.MotionMode,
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
						if strings.EqualFold(firstOrEmpty(ws.filters.Get().Colors), hex) {
							hexDraft.Set("")
						} else {
							hexDraft.Set(strings.ToUpper(strings.TrimSpace(hex)))
						}
						ws.ToggleColorFilter(hex)
					}, "filter-color-swatches"),
					customColorRow,
				},
			}),
			fieldRow(tr.T("filters.folder"), appui.StyledFilterSelect(cx, appui.SelectSpec[string]{
				TestID:            "filter-folder",
				Label:             tr.T("filters.folder"),
				Placeholder:       tr.T("filters.allFolders"),
				Style:             fullSelectStyle,
				MotionMode:        ws.MotionMode,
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
							fieldRow(tr.T("filters.orientation"), appui.StyledFilterSelect(cx, appui.SelectSpec[string]{
								TestID:      "filter-orientation",
								Label:       tr.T("filters.orientation"),
								Placeholder: tr.T("filters.allOrientations"),
								Style:       fullSelectStyle,
				MotionMode:  ws.MotionMode,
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
							fieldRow(tr.T("filters.size"), appui.StyledFilterSelect(cx, appui.SelectSpec[string]{
								TestID:      "filter-size",
								Label:       tr.T("filters.size"),
								Placeholder: tr.T("filters.sizeAll"),
								Style:       fullSelectStyle,
				MotionMode:  ws.MotionMode,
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
			fieldRow(tr.T("filters.rating"), appui.StyledFilterSelect(cx, appui.SelectSpec[string]{
				TestID:      "filter-rating",
				Label:       tr.T("filters.rating"),
				Placeholder: tr.T("filters.ratingAll"),
				Style:       fullSelectStyle,
				MotionMode:  ws.MotionMode,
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
							fieldRow(tr.T("filters.url"), appui.StyledFilterSelect(cx, appui.SelectSpec[string]{
								TestID:      "filter-url",
								Label:       tr.T("filters.url"),
								Placeholder: tr.T("filters.urlAll"),
								Style:       fullSelectStyle,
				MotionMode:  ws.MotionMode,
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
							fieldRow(tr.T("filters.notes"), appui.StyledFilterSelect(cx, appui.SelectSpec[string]{
								TestID:      "filter-notes",
								Label:       tr.T("filters.notes"),
								Placeholder: tr.T("filters.notesAll"),
								Style:       fullSelectStyle,
				MotionMode:  ws.MotionMode,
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
									hexDraft.Set("")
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
			ui.Icon(icons.SlidersHorizontal, 14, func() nsgocore.Color {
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

		triggerPad := nsgocore.Edges{}
		if count > 0 {
			triggerPad = nsgocore.Symmetric(0, 8)
		}

		filterTr, filterOrigin, filterStart, filterEnd := overlayPopupMotion(cx, host, ws, nsgocore.PlaceBottom, nsgocore.AlignEnd)
		filterBtn := base.Popover{
			TestID:       "filter-manage",
			Open:         open.Get,
			Placement:    nsgocore.PlaceBottom,
			Align:        nsgocore.AlignEnd,
			Offset:       6,
			Margin:       8,
			OnOpenChange: func(v bool, _ base.Reason) { open.Set(v) },
			Style: nsgocore.Style{
				MinWidth:       nsgocore.Pt(30),
				Height:         nsgocore.Pt(30),
				Padding:        triggerPad,
				CornerRadius:   8,
				BorderWidth:    1,
				Direction:      nsgocore.Row,
				AlignItems:     nsgocore.AlignCenter,
				JustifyContent: nsgocore.JustifyCenter,
				Gap:            5,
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
				Width:           nsgocore.Pt(292),
				Padding:         nsgocore.All(12),
				CornerRadius:    10,
				BorderWidth:     1,
				Gap:             10,
				TransformOrigin: filterOrigin,
				Transition:      filterTr,
			},
			PopupStyleFunc: func() nsgocore.Style {
				t, o, _, _ := overlayPopupMotion(cx, host, ws, nsgocore.PlaceBottom, nsgocore.AlignEnd)
				st := overlayPopupStyle(cx, host, ws, 10)
				st.TransformOrigin = o
				st.Transition = t
				return st
			},
			StartingStyle: filterStart,
			EndingStyle:   filterEnd,
			Trigger: nsgocore.View{
				TestID:   "filter-manage-btn",
				Label:    tr.T("header.filters"),
				Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, JustifyContent: nsgocore.JustifyCenter, Gap: 5},
				Children: triggerChildren,
			},
			Children: popChildren,
		}

		return filterBtn
	})

	aiRefChip := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if !ws.AISearchActive() {
			return nil
		}
		var label, thumbPath string
		if ws.aiRefItem != nil {
			if ref := ws.aiRefItem.Get(); ref != nil {
				label = ref.Name
				if label == "" {
					label = ref.Filename
				}
				thumbPath = ws.ItemImagePathCached(*ref)
			}
		}
		if label == "" && ws.aiRefImagePath != nil {
			if p := strings.TrimSpace(ws.aiRefImagePath.Get()); p != "" {
				label = filepath.Base(p)
				thumbPath = p
			}
		}
		if label == "" {
			return nil
		}
		var previewNode nsgocore.Node
		if thumbPath != "" {
			previewNode = nsgocore.Image{
				Source:     nsgocore.Src(thumbPath),
				ResizeMode: nsgocore.Cover,
				Style: nsgocore.Style{
					Width:        nsgocore.Pt(18),
					Height:       nsgocore.Pt(18),
					CornerRadius: 4,
					FlexShrink:   nsgocore.NoShrink,
				},
			}
		} else {
			previewNode = ui.Icon(icons.Image, 13, colors.Accent)
		}
		return nsgocore.View{
			TestID: "header-ai-ref-chip",
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Height:       nsgocore.Pt(24),
				MaxWidth:     nsgocore.Pt(180),
				Padding:      nsgocore.Edges{Left: 4, Right: 4},
				CornerRadius: 6,
				BorderWidth:  1,
				Gap:          5,
				FlexShrink:   nsgocore.NoShrink,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{
					Background:  colors.Accent().Faded(0.12),
					BorderColor: colors.Accent().Faded(0.32),
				}
			},
			Children: []nsgocore.Node{
				previewNode,
				nsgocore.Text{
					Content:   label,
					MaxLines:  1,
					Style:     nsgocore.Style{FontSize: 11.5, FontWeight: ui.Medium, FlexShrink: nsgocore.Shrink(1), MinWidth: nsgocore.Pt(0)},
					StyleFunc: ui.Colored(colors.Text),
				},
				nsgocore.View{
					TestID:  "header-ai-ref-clear",
					Role:    nsgocore.RoleButton,
					OnPress: func(nsgocore.PressEvent) { ws.ClearAIRef() },
					Style: nsgocore.Style{
						Width:          nsgocore.Pt(16),
						Height:         nsgocore.Pt(16),
						CornerRadius:   8,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifyCenter,
						FlexShrink:     nsgocore.NoShrink,
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{Hover: &nsgocore.Style{Background: colors.Hover()}}
					},
					Children: []nsgocore.Node{
						ui.Icon(icons.X, 11, colors.Muted),
					},
				},
			},
		}
	})

	aiControls := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if !ws.AISearchAvailable() {
			return nil
		}
		return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
			active := ws.AISearchActive()
			nodes := make([]nsgocore.Node, 0, 3)
			if active {
				nodes = append(nodes,
					appui.StyledSelect(cx, appui.SelectSpec[string]{
						TestID: "header-ai-strictness",
						Value:  ws.AIStrictness,
						Options: []ui.Option[string]{
							{Value: core.AISearchStrictnessRelaxed, Label: tr.T("aiSearch.strictnessRelaxed")},
							{Value: core.AISearchStrictnessBalanced, Label: tr.T("aiSearch.strictnessBalanced")},
							{Value: core.AISearchStrictnessStrict, Label: tr.T("aiSearch.strictnessStrict")},
						},
						Width: 82,
						Style: nsgocore.Style{Height: nsgocore.Pt(26), CornerRadius: 7},
						OnChange: func(v string) {
							ws.SetAIStrictness(v)
						},
					}),
					appui.GhostIconButton(
						"header-ai-pick-image",
						icons.ImagePlus,
						tr.T("aiSearch.attachRefImage"),
						26,
						func() {
							cx.PickFiles(nsgocore.PickFilesOptions{
								Title:    tr.T("aiSearch.attachRefImage"),
								Multiple: false,
							}, func(files []nsgocore.File, err error) {
								if err != nil || len(files) == 0 {
									return
								}
								if p := strings.TrimSpace(files[0].Path); p != "" {
									ws.SetAIRefImagePath(p)
								}
							})
						},
					),
				)
			}
			nodes = append(nodes, nsgocore.View{
				TestID:  "header-ai-search-toggle",
				Label:   tr.T("aiSearch.toggleTooltip"),
				Role:    nsgocore.RoleButton,
				OnPress: func(nsgocore.PressEvent) { ws.ToggleAISearchMode() },
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifyCenter,
					Height:         nsgocore.Pt(26),
					Padding:        nsgocore.Symmetric(0, 8),
					CornerRadius:   7,
					BorderWidth:    1,
					Gap:            4,
					FlexShrink:     nsgocore.NoShrink,
					Cursor:         nsgocore.CursorPointer,
				},
				StyleFunc: func() nsgocore.Style {
					if active {
						return nsgocore.Style{
							Background:  colors.Accent().Faded(0.16),
							BorderColor: colors.Accent().Faded(0.45),
						}
					}
					return nsgocore.Style{
						Background:  nsgocore.Transparent,
						BorderColor: colors.Border(),
						Hover:       &nsgocore.Style{Background: colors.Hover()},
					}
				},
				Children: []nsgocore.Node{
					ui.Icon(icons.Sparkles, 13, func() nsgocore.Color {
						if active {
							return colors.Accent()
						}
						return colors.Muted()
					}),
					nsgocore.Text{
						Content:  "AI",
						MaxLines: 1,
						Style:    nsgocore.Style{FontSize: 11.5, FontWeight: ui.Semibold},
						StyleFunc: func() nsgocore.Style {
							if active {
								return nsgocore.Style{Color: colors.Accent()}
							}
							return nsgocore.Style{Color: colors.Muted()}
						},
					},
				},
			})
			return nsgocore.View{
				Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4, FlexShrink: nsgocore.NoShrink},
				Children: nodes,
			}
		})
	})

	searchSlot := nsgocore.View{
		Style: nsgocore.Style{
			FlexGrow:   1,
			MinWidth:   nsgocore.Pt(0),
			Height:     nsgocore.Pt(appui.PanelHeaderHeight - 1),
			Direction:  nsgocore.Row,
			AlignItems: nsgocore.AlignCenter,
			Gap:        8,
		},
		Children: []nsgocore.Node{
			nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				iconFn := icons.Search
				colFn := colors.Muted
				if ws.AISearchActive() {
					iconFn = icons.Sparkles
					colFn = colors.Accent
				}
				return nsgocore.View{
					Style:    nsgocore.Style{FlexShrink: nsgocore.NoShrink},
					Children: []nsgocore.Node{ui.Icon(iconFn, 15, colFn)},
				}
			}),
			aiRefChip,
			langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				placeholder := tr.T("header.searchPlaceholder")
				if ws.AISearchActive() {
					if ws.hasAIRef() {
						placeholder = tr.T("aiSearch.composedPlaceholder")
					} else {
						placeholder = tr.T("aiSearch.searchPlaceholder")
					}
				}
				return nsgocore.View{
					Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0), Height: nsgocore.Pct(100), JustifyContent: nsgocore.JustifyCenter},
					Children: []nsgocore.Node{
						base.Input{
							TestID:      "header-search",
							Ref:         ws.searchRef,
							Placeholder: placeholder,
							Value:       ws.searchQuery.Get,
							OnChange:    ws.SetSearch,
							OnSubmit:    ws.SubmitSearch,
							Style: nsgocore.Style{
								Width:       nsgocore.Pct(100),
								Height:      nsgocore.Pt(appui.PanelHeaderHeight - 1),
								BorderWidth: 0,
								Background:  nsgocore.Transparent,
								Padding:     nsgocore.All(0),
								FontSize:    13,
							},
							StyleFunc: func() nsgocore.Style {
								if liquidGlassEnabled(cx, host, ws) {
									return appui.GlassCapsuleStyle(cx, 14, false)
								}
								return nsgocore.Style{
									Color:            colors.Text(),
									Background:       nsgocore.Transparent,
									BorderColor:      nsgocore.Transparent,
									PlaceholderColor: colors.Faint(),
								}
							},
						},
					},
				}
			}),
			nsgocore.Show{
				When: func() bool { return strings.TrimSpace(ws.searchQuery.Get()) != "" },
				Then: func(*nsgocore.Scope) nsgocore.Node {
					return langDynamic(host, func(_ *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
						return appui.GhostIconButton("header-clear-search", icons.X, tr.T("header.clearFilters"), 24, func() {
							ws.SubmitSearch("")
						})
					})
				},
			},
			aiControls,
		},
	}

	bar := chromeBar(cx, host, ws, appui.ChromeBarSpec{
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

	aiStatusStrip := nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
		if !ws.AISearchActive() || ws.svc == nil || ws.aiStatus == nil {
			return nil
		}
		st := ws.aiStatus.Get()
		noMatch := ws.shouldRunAISearch() && st.Loaded && st.IndexedCount > 0 && !st.IndexModelMismatch && ws.aiLastMatched != nil && ws.aiLastMatched.Get() == 0
		needsStrip := !st.Loaded || st.Downloading || st.Loading || st.Indexing || st.IndexModelMismatch || (st.TotalImages > 0 && st.IndexedCount < st.TotalImages) || st.LastError != "" || noMatch
		if !needsStrip {
			return nil
		}
		return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
			var msg string
			var actions []nsgocore.Node
			switch {
			case st.Downloading:
				msg = tr.Tf("aiSearch.bannerDownloading", map[string]any{
					"percent": int(st.DownloadProgress * 100),
					"done":    formatAISizeMB(st.DownloadBytes),
					"total":   formatAISizeMB(st.DownloadTotal),
				})
				actions = append(actions, appui.SmallButton(ui.ButtonOutline, "ai-strip-cancel-dl", tr.T("common.cancel"), icons.X, func() {
					ws.svc.CancelAIModelDownload()
				}))
			case !st.Downloaded:
				msg = tr.Tf("aiSearch.bannerNotDownloaded", map[string]any{"size": formatAISizeMB(st.ExpectedBytes)})
				actions = append(actions, appui.SmallButton(ui.ButtonPrimary, "ai-strip-download", tr.T("aiSearch.downloadShortBtn"), icons.Download, func() {
					mirror := aisearch.DefaultMirrorBaseURL
					if host != nil && host.pluginHost != nil {
						if saved := host.pluginHost.GetSetting(core.AISearchPluginID, "mirror"); saved != "" {
							mirror = saved
						}
					}
					_ = ws.svc.DownloadAIModel(mirror)
				}))
			case st.Loading:
				msg = tr.T("aiSearch.statusLoading")
			case !st.Loaded:
				msg = tr.T("aiSearch.bannerNeedLoad")
				actions = append(actions, appui.SmallButton(ui.ButtonPrimary, "ai-strip-load", tr.T("aiSearch.loadModelBtn"), icons.Sparkles, func() {
					go func() {
						_ = ws.svc.LoadAIModel()
					}()
				}))
			case st.Indexing:
				msg = tr.Tf("aiSearch.indexingProgress", map[string]any{
					"done":  st.IndexProcessed,
					"total": st.IndexTotal,
				})
				actions = append(actions, appui.SmallButton(ui.ButtonOutline, "ai-strip-stop-idx", tr.T("aiSearch.stopIndexBtn"), icons.X, func() {
					ws.svc.CancelLibraryAIIndex()
				}))
			case st.IndexModelMismatch:
				msg = tr.Tf("aiSearch.bannerModelMismatch", map[string]any{
					"indexModel":  st.IndexModelID,
					"activeModel": st.ModelID,
				})
				actions = append(actions, appui.SmallButton(ui.ButtonPrimary, "ai-strip-rebuild", tr.T("aiSearch.rebuildIndexBtn"), icons.RefreshCw, func() {
					_ = ws.svc.RebuildLibraryAIIndex()
				}))
			case st.TotalImages > 0 && st.IndexedCount < st.TotalImages:
				msg = tr.Tf("aiSearch.indexedCount", map[string]any{
					"indexed": st.IndexedCount,
					"total":   st.TotalImages,
				})
				actions = append(actions, appui.SmallButton(ui.ButtonOutline, "ai-strip-index", tr.T("aiSearch.buildIndexBtn"), icons.RefreshCw, func() {
					_ = ws.svc.StartLibraryAIIndex()
				}))
			case noMatch:
				topPct := 0
				if ws.aiLastTopScore != nil {
					topPct = int(ws.aiLastTopScore.Get() * 100)
				}
				msg = tr.Tf("aiSearch.noMatchAboveThreshold", map[string]any{"top": topPct})
				if ws.AIStrictness() != core.AISearchStrictnessRelaxed {
					actions = append(actions, appui.SmallButton(ui.ButtonOutline, "ai-strip-relax", tr.T("aiSearch.switchRelaxedBtn"), icons.SlidersHorizontal, func() {
						ws.SetAIStrictness(core.AISearchStrictnessRelaxed)
					}))
				}
			default:
				msg = st.LastError
			}
			if host != nil {
				actions = append(actions, appui.SmallButton(ui.ButtonGhost, "ai-strip-settings", tr.T("aiSearch.managePluginBtn"), icons.Settings, func() {
					host.OpenPluginSettings(core.AISearchPluginID)
				}))
			}
			return nsgocore.View{
				TestID: "ai-search-status-strip",
				Style: nsgocore.Style{
					Direction:      nsgocore.Row,
					AlignItems:     nsgocore.AlignCenter,
					JustifyContent: nsgocore.JustifySpaceBetween,
					Padding:        nsgocore.Symmetric(6, 12),
					Borders:        nsgocore.Edges{Bottom: 1},
					Gap:            8,
					FlexShrink:     nsgocore.NoShrink,
				},
				StyleFunc: func() nsgocore.Style {
					return nsgocore.Style{
						Background:   colors.Inset(),
						BorderColors: nsgocore.EdgeColors{Bottom: colors.Border()},
					}
				},
				Children: []nsgocore.Node{
					nsgocore.View{
						Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6, FlexGrow: 1, FlexShrink: nsgocore.Shrink(1), MinWidth: nsgocore.Pt(0)},
						Children: []nsgocore.Node{
							ui.Icon(icons.Sparkles, 13, colors.Accent),
							nsgocore.Text{
								Content:   msg,
								MaxLines:  1,
								Style:     nsgocore.Style{FontSize: 12, FlexShrink: nsgocore.Shrink(1)},
								StyleFunc: ui.Colored(colors.Muted),
							},
						},
					},
					nsgocore.View{
						Style:    nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6, FlexShrink: nsgocore.NoShrink},
						Children: actions,
					},
				},
			}
		})
	})

	return nsgocore.View{
		Style:    nsgocore.Style{Direction: nsgocore.Column, FlexShrink: nsgocore.NoShrink},
		Children: []nsgocore.Node{bar, aiStatusStrip},
	}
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
