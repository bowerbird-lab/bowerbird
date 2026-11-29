package nsapp

import (
	"fmt"
	"sort"
	"strings"

	"bowerbird/core"
	"github.com/owocc/bowerbird/shared/uikit"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// renderTagsView renders the full-page tag manager view when NavTags is active.
func renderTagsView(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	searchSig := nsgocore.NewSignal(cx, "")
	sortModeSig := nsgocore.NewSignal(cx, "alpha")

	filteredMemo := nsgocore.NewMemoFunc(cx, func() []core.Tag {
		all := ws.tags.Get()
		q := strings.ToLower(strings.TrimSpace(searchSig.Get()))
		out := make([]core.Tag, 0, len(all))
		for _, tag := range all {
			if q == "" || strings.Contains(strings.ToLower(tag.Name), q) {
				out = append(out, tag)
			}
		}
		if sortModeSig.Get() == "count" {
			sort.Slice(out, func(i, j int) bool {
				if out[i].ItemCount != out[j].ItemCount {
					return out[i].ItemCount > out[j].ItemCount
				}
				return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
			})
		} else {
			sort.Slice(out, func(i, j int) bool {
				return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
			})
		}
		return out
	}, nil)

	return nsgocore.View{
		TestID: "tags-view",
		Style:  ui.FillRest,
		Children: []nsgocore.Node{
			nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
				if host != nil && host.langVer != nil {
					_ = host.langVer.Get()
				}
				tr := host.Translator()
				colors := ui.ColorsOf(cx)
				allTags := ws.tags.Get()
				mode := sortModeSig.Get()

				alphaVariant := ui.ButtonOutline
				countVariant := ui.ButtonOutline
				if mode == "count" {
					countVariant = ui.ButtonPrimary
				} else {
					alphaVariant = ui.ButtonPrimary
				}

				return nsgocore.View{
					Style: nsgocore.Style{
						Direction:      nsgocore.Row,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifySpaceBetween,
						Wrap:           nsgocore.Wrap,
						Padding:        nsgocore.Symmetric(10, 14),
						Borders:        nsgocore.Edges{Bottom: 1},
						Gap:            10,
					},
					StyleFunc: func() nsgocore.Style {
						return nsgocore.Style{Background: colors.Surface(), BorderColor: colors.Border()}
					},
					Children: []nsgocore.Node{
						nsgocore.View{
							Style: nsgocore.Style{Gap: 2},
							Children: []nsgocore.Node{
								ui.Text(tr.T("tags.title"), 15, ui.Semibold, colors.Text),
								ui.Text(tr.Tf("tags.subtitle", map[string]any{"count": len(allTags)}), 11, ui.Regular, colors.Muted),
							},
						},
						nsgocore.View{
							Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 6},
							Children: []nsgocore.Node{
								ui.Input{
									TestID:      "tags-search",
									Placeholder: tr.T("tags.searchPlaceholder"),
									Value:       searchSig.Get,
									OnChange:    searchSig.Set,
									Style:       nsgocore.Style{Width: nsgocore.Pt(200)},
								},
								ui.Button{
									TestID:  "tags-sort-alpha",
									Text:    tr.T("tags.alpha"),
									Variant: alphaVariant,
									Size:    ui.SizeSmall,
									OnPress: func() { sortModeSig.Set("alpha") },
								},
								ui.Button{
									TestID:  "tags-sort-count",
									Text:    tr.T("tags.count"),
									Variant: countVariant,
									Size:    ui.SizeSmall,
									OnPress: func() { sortModeSig.Set("count") },
								},
								ui.Button{
									TestID:  "tags-new-btn",
									Text:    tr.T("tags.new"),
									Icon:    lucide.Plus,
									Variant: ui.ButtonPrimary,
									Size:    ui.SizeSmall,
									OnPress: func() {
										ws.tagNameDraft.Set("")
										ws.createTagOpen.Set(true)
									},
								},
							},
						},
					},
				}
			}),
			nsgocore.List{
				TestID:        "tags-list",
				Style:         ui.FillRest.Merge(nsgocore.Style{Padding: nsgocore.All(12)}),
				Gap:           6,
				EstimatedSize: 44,
				Count:         func() int { return len(filteredMemo.Get()) },
				Key: func(i int) any {
					list := filteredMemo.Get()
					if i >= 0 && i < len(list) {
						return list[i].Name
					}
					return i
				},
				Empty: nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
					if host != nil && host.langVer != nil {
						_ = host.langVer.Get()
					}
					tr := host.Translator()
					return uikit.EmptyState(
						cx,
						lucide.Tag,
						tr.T("tags.empty"),
						tr.T("tags.emptyHint"),
						tr.T("tags.new"),
						func() {
							ws.tagNameDraft.Set("")
							ws.createTagOpen.Set(true)
						},
						"tags-empty",
					)
				}),
				Row: func(cx *nsgocore.Scope, row nsgocore.ListRow) nsgocore.Node {
					return nsgocore.Dynamic(func(cx *nsgocore.Scope) nsgocore.Node {
						if host != nil && host.langVer != nil {
							_ = host.langVer.Get()
						}
						tr := host.Translator()
						colors := ui.ColorsOf(cx)
						list := filteredMemo.Get()
						idx := row.Index()
						if idx < 0 || idx >= len(list) {
							return nil
						}
						tag := list[idx]

						deleteTag := func() {
							if err := ws.svc.DeleteTag(tag.Name); err != nil {
								ws.Toast(ui.ToastError, err.Error())
								return
							}
							ws.RefreshAll()
						}

						return nsgocore.View{
							TestID:  "tag-row-" + tag.Name,
							Label:   tag.Name,
							OnPress: func(nsgocore.PressEvent) { ws.OpenTagFilter(tag.Name) },
							OnContextMenu: func(ev nsgocore.ContextMenuEvent) {
								ws.PopupMenu([]desktop.MenuItem{
									{
										Label:    tr.T("tags.open"),
										OnSelect: func() { ws.OpenTagFilter(tag.Name) },
									},
									{Separator: true},
									{
										Label:    tr.T("tags.deleteTag"),
										OnSelect: deleteTag,
									},
								}, ev.PagePosition)
							},
							Style: nsgocore.Style{
								Direction:      nsgocore.Row,
								AlignItems:     nsgocore.AlignCenter,
								JustifyContent: nsgocore.JustifySpaceBetween,
								Padding:        nsgocore.Symmetric(8, 12),
								CornerRadius:   8,
								BorderWidth:    1,
								Gap:            8,
							},
							StyleFunc: func() nsgocore.Style {
								return nsgocore.Style{
									Background:  colors.Surface(),
									BorderColor: colors.Border(),
									Hover:       &nsgocore.Style{Background: colors.Hover()},
								}
							},
							Children: []nsgocore.Node{
								nsgocore.View{
									Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8, FlexGrow: 1, FlexShrink: 1},
									Children: []nsgocore.Node{
										ui.Icon(lucide.Tag, 14, colors.Accent),
										ui.Text(tag.Name, 13, ui.Medium, colors.Text),
										ui.Badge{Text: fmt.Sprintf("%d", tag.ItemCount), Variant: ui.BadgeNeutral},
									},
								},
								nsgocore.View{
									Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
									Children: []nsgocore.Node{
										ui.Button{
											TestID:  "tag-open-" + tag.Name,
											Text:    tr.T("tags.open"),
											Variant: ui.ButtonGhost,
											Size:    ui.SizeSmall,
											OnPress: func() { ws.OpenTagFilter(tag.Name) },
										},
										ui.IconButton{
											TestID:  "tag-delete-" + tag.Name,
											Icon:    lucide.Trash,
											Label:   tr.T("tags.deleteTag"),
											Variant: ui.IconButtonGhost,
											Size:    24,
											OnPress: deleteTag,
										},
									},
								},
							},
						}
					})
				},
			},
		},
	}
}
