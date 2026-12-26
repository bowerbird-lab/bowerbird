package nsapp

import (
	"fmt"
	"sort"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"
	"github.com/owocc/bowerbird/shared/icons"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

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
			langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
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

				headerPad := nsgocore.Symmetric(10, 14)
				if host != nil && host.IsMobile() {
					safe := nsgocore.Insets(cx)
					headerPad = nsgocore.Edges{Top: safe.Top + 56, Right: 14, Bottom: 10, Left: 14}
				}
				return nsgocore.View{
					Style: nsgocore.Style{
						Direction:      nsgocore.Row,
						AlignItems:     nsgocore.AlignCenter,
						JustifyContent: nsgocore.JustifySpaceBetween,
						Wrap:           nsgocore.Wrap,
						Padding:        headerPad,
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
							Style: nsgocore.Style{Direction: nsgocore.Row, Wrap: nsgocore.Wrap, AlignItems: nsgocore.AlignCenter, Gap: 6},
							Children: []nsgocore.Node{
								appui.Input(appui.InputSpec{
									TestID:      "tags-search",
									Placeholder: tr.T("tags.searchPlaceholder"),
									Value:       searchSig.Get,
									OnChange:    searchSig.Set,
									Width:       160,
									FlexShrink:  nsgocore.Shrink(1),
								}),
								appui.SmallButton(alphaVariant, "tags-sort-alpha", tr.T("tags.alpha"), nil, func() { sortModeSig.Set("alpha") }),
								appui.SmallButton(countVariant, "tags-sort-count", tr.T("tags.count"), nil, func() { sortModeSig.Set("count") }),
								appui.SmallButton(ui.ButtonPrimary, "tags-new-btn", tr.T("tags.new"), icons.Plus, func() {
									ws.tagNameDraft.Set("")
									ws.createTagOpen.Set(true)
								}),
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
				Empty: langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
					return appui.EmptyState(
						cx,
						icons.Tag,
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
					return langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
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

						return appui.SurfaceBox(cx, appui.SurfaceBoxSpec{
							TestID:    "tag-row-" + tag.Name,
							Label:     tag.Name,
							Hoverable: true,
							OnPress:   func(nsgocore.PressEvent) { ws.OpenTagFilter(tag.Name) },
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
								Gap:            8,
							},
							Children: []nsgocore.Node{
								nsgocore.View{
									Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 8, FlexGrow: 1},
									Children: []nsgocore.Node{
										icons.Node(icons.Tag, 14, colors.Accent),
										ui.Text(tag.Name, 13, ui.Medium, colors.Text),
										appui.Badge(fmt.Sprintf("%d", tag.ItemCount), ui.BadgeNeutral),
									},
								},
								nsgocore.View{
									Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4},
									Children: []nsgocore.Node{
										appui.SmallButton(ui.ButtonGhost, "tag-open-"+tag.Name, tr.T("tags.open"), nil, func() { ws.OpenTagFilter(tag.Name) }),
										appui.GhostIconButton("tag-delete-"+tag.Name, icons.Trash, tr.T("tags.deleteTag"), 24, deleteTag),
									},
								},
							},
						})
					})
				},
			},
		},
	}
}
