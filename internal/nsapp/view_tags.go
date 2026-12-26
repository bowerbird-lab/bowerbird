package nsapp

import (
	"fmt"
	"sort"
	"strings"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"
	"github.com/owocc/bowerbird/shared/icons"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderTagsView(cx *nsgocore.Scope, host *Host, ws *Workspace) nsgocore.Node {
	searchSig := nsgocore.NewSignal(cx, "")

	filteredMemo := nsgocore.NewMemoFunc(cx, func() []core.Tag {
		all := ws.tags.Get()
		q := strings.ToLower(strings.TrimSpace(searchSig.Get()))
		out := make([]core.Tag, 0, len(all))
		for _, tag := range all {
			if q == "" || strings.Contains(strings.ToLower(tag.Name), q) {
				out = append(out, tag)
			}
		}
		sort.Slice(out, func(i, j int) bool {
			return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		})
		return out
	}, nil)

	return nsgocore.View{
		TestID: "tags-view",
		Style:  ui.FillRest,
		Children: []nsgocore.Node{
			langDynamic(host, func(cx *nsgocore.Scope, tr *i18n.Bundle) nsgocore.Node {
				colors := ui.ColorsOf(cx)
				isMobile := host != nil && host.IsMobile()

				headerStyle := nsgocore.Style{
					Direction:  nsgocore.Row,
					AlignItems: nsgocore.AlignCenter,
					Height:     nsgocore.Pt(appui.PanelHeaderHeight),
					Padding:    nsgocore.Symmetric(0, 12),
					FlexShrink: nsgocore.NoShrink,
					Gap:        8,
				}
				if isMobile {
					safe := nsgocore.Insets(cx)
					headerStyle = nsgocore.Style{
						Direction:  nsgocore.Row,
						AlignItems: nsgocore.AlignCenter,
						Padding:    nsgocore.Edges{Top: safe.Top + 56, Right: 14, Bottom: 8, Left: 14},
						FlexShrink: nsgocore.NoShrink,
						Gap:        8,
					}
				}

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
						nsgocore.View{
							Style:    nsgocore.Style{FlexShrink: nsgocore.NoShrink},
							Children: []nsgocore.Node{icons.Node(icons.Search, 15, colors.Muted)},
						},
						nsgocore.View{
							Style: nsgocore.Style{FlexGrow: 1, MinWidth: nsgocore.Pt(0), Height: nsgocore.Pct(100), JustifyContent: nsgocore.JustifyCenter},
							Children: []nsgocore.Node{
								base.Input{
									TestID:      "tags-search",
									Placeholder: tr.T("tags.searchPlaceholder"),
									Value:       searchSig.Get,
									OnChange:    searchSig.Set,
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
						},
						nsgocore.Show{
							When: func() bool { return strings.TrimSpace(searchSig.Get()) != "" },
							Then: func(*nsgocore.Scope) nsgocore.Node {
								return appui.GhostIconButton("tags-clear-search", icons.X, tr.T("header.clearFilters"), 24, func() {
									searchSig.Set("")
								})
							},
						},
					},
				}

				return nsgocore.View{
					TestID: "tags-header",
					Style:  headerStyle,
					StyleFunc: func() nsgocore.Style {
						if !isMobile && isInsetShell(ws) {
							return nsgocore.Style{}
						}
						st := nsgocore.Style{
							Borders:      nsgocore.Edges{Bottom: 1},
							BorderColors: nsgocore.EdgeColors{Bottom: colors.Border()},
						}
						if isMobile {
							st.Background = colors.Surface()
						}
						return st
					},
					Children: []nsgocore.Node{
						searchSlot,
						appui.GhostIconButton("tags-new-btn", icons.Plus, tr.T("tags.new"), 28, func() {
							ws.tagNameDraft.Set("")
							ws.createTagOpen.Set(true)
						}),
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
									Style: nsgocore.Style{
										Direction:  nsgocore.Row,
										AlignItems: nsgocore.AlignCenter,
										Gap:        8,
										FlexGrow:   1,
										MinWidth:   nsgocore.Pt(0),
									},
									Children: []nsgocore.Node{
										icons.Node(icons.Tag, 14, colors.Accent),
										nsgocore.Text{
											Content:   tag.Name,
											MaxLines:  1,
											Style:     nsgocore.Style{FontSize: 13, FontWeight: ui.Medium, FlexShrink: nsgocore.Shrink(1), MinWidth: nsgocore.Pt(0)},
											StyleFunc: ui.Colored(colors.Text),
										},
										appui.Badge(fmt.Sprintf("%d", tag.ItemCount), ui.BadgeNeutral),
									},
								},
								nsgocore.View{
									Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 4, FlexShrink: nsgocore.NoShrink},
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
