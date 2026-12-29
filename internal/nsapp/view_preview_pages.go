package nsapp

import (
	"bowerbird/core"
	"bowerbird/internal/i18n"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/shared/icons"

	"github.com/nsgo-dev/nsgo/base"
	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderVariantSortControls(
	cx *nsgocore.Scope,
	host *Host,
	ws *Workspace,
	tr *i18n.Bundle,
	keyPrefix string,
	primaryID string,
	all []core.Item,
) nsgocore.Node {
	colors := ui.ColorsOf(cx)
	sortMenuOpen := nsgocore.NewSignal(cx, false)
	sortMode, isDesc := ws.VariantGroupSortStateFor(primaryID)

	menuRow := func(testID, label string, active bool, onSelect func()) nsgocore.Node {
		return nsgocore.View{
			TestID: testID,
			Label:  label,
			Role:   nsgocore.RoleButton,
			OnPress: func(nsgocore.PressEvent) {
				sortMenuOpen.Set(false)
				onSelect()
			},
			Style: nsgocore.Style{
				Direction:    nsgocore.Row,
				AlignItems:   nsgocore.AlignCenter,
				Height:       nsgocore.Pt(28),
				Padding:      nsgocore.Symmetric(0, 8),
				CornerRadius: 6,
				Gap:          8,
			},
			StyleFunc: func() nsgocore.Style {
				return nsgocore.Style{Hover: &nsgocore.Style{Background: colors.Hover()}}
			},
			Children: []nsgocore.Node{
				nsgocore.View{
					Style: nsgocore.Style{Width: nsgocore.Pt(14), AlignItems: nsgocore.AlignCenter},
					Children: func() []nsgocore.Node {
						if active {
							return []nsgocore.Node{icons.Node(icons.Check, 12, colors.Text)}
						}
						return nil
					}(),
				},
				nsgocore.Text{
					Content:   label,
					MaxLines:  1,
					Style:     nsgocore.Style{FontSize: 12, FlexGrow: 1},
					StyleFunc: appui.Colored(colors.Text),
				},
			},
		}
	}

	sortTrigger := nsgocore.View{
		TestID: keyPrefix + "-sort-menu-btn",
		Label:  tr.T("variants.sort"),
		Style: nsgocore.Style{
			Width:          nsgocore.Pt(24),
			Height:         nsgocore.Pt(24),
			CornerRadius:   6,
			AlignItems:     nsgocore.AlignCenter,
			JustifyContent: nsgocore.JustifyCenter,
		},
		StyleFunc: func() nsgocore.Style {
			if sortMenuOpen.Get() {
				return nsgocore.Style{Background: colors.Pressed()}
			}
			return nsgocore.Style{
				Background: nsgocore.Transparent,
				Hover:      &nsgocore.Style{Background: colors.Hover()},
			}
		},
		Children: []nsgocore.Node{icons.Node(icons.SlidersHorizontal, 13, colors.Muted)},
	}

	sortPopover := base.Popover{
		TestID:       keyPrefix + "-sort-menu",
		Open:         sortMenuOpen.Get,
		Placement:    nsgocore.PlaceBottom,
		Align:        nsgocore.AlignEnd,
		Offset:       4,
		Margin:       8,
		OnOpenChange: func(v bool, _ base.Reason) { sortMenuOpen.Set(v) },
		PopupStyle: nsgocore.Style{
			Width:           nsgocore.Pt(216),
			Padding:         nsgocore.All(6),
			CornerRadius:    10,
			BorderWidth:     1,
			Gap:             2,
			TransformOrigin: appui.PopupOrigin(nsgocore.PlaceBottom, nsgocore.AlignEnd),
		},
		PopupStyleFunc: func() nsgocore.Style {
			t, o, _, _ := overlayPopupMotion(cx, host, ws, nsgocore.PlaceBottom, nsgocore.AlignEnd)
			st := overlayPopupStyle(cx, host, ws, 10)
			st.TransformOrigin = o
			st.Transition = t
			return st
		},
		StartingStyle: func() nsgocore.Style {
			_, _, s, _ := overlayPopupMotion(cx, host, ws, nsgocore.PlaceBottom, nsgocore.AlignEnd)
			return s
		}(),
		EndingStyle: func() nsgocore.Style {
			_, _, _, e := overlayPopupMotion(cx, host, ws, nsgocore.PlaceBottom, nsgocore.AlignEnd)
			return e
		}(),
		Trigger: sortTrigger,
		Children: []nsgocore.Node{
			menuRow(keyPrefix+"-sort-manual", tr.T("variants.sortManual"), sortMode == "manual", func() {
				ws.SwitchVariantGroupToManual(primaryID)
			}),
			menuRow(keyPrefix+"-sort-name-asc", tr.T("variants.sortNameAsc"), sortMode == "name" && !isDesc, func() {
				ws.SortVariantGroupAlphanumeric(primaryID, false)
			}),
			menuRow(keyPrefix+"-sort-name-desc", tr.T("variants.sortNameDesc"), sortMode == "name" && isDesc, func() {
				ws.SortVariantGroupAlphanumeric(primaryID, true)
			}),
			appui.HairlineDivider(cx, nsgocore.Symmetric(4, 0)),
			menuRow(keyPrefix+"-sort-reverse", tr.T("variants.reverseOrder"), false, func() {
				ws.ReverseVariantGroupOrder(primaryID)
			}),
		},
	}

	return nsgocore.View{
		Style: nsgocore.Style{Direction: nsgocore.Row, AlignItems: nsgocore.AlignCenter, Gap: 2},
		Children: []nsgocore.Node{
			appui.GhostIconButton(keyPrefix+"-sort-dir", icons.ChevronsUpDown, tr.T("variants.toggleOrder"), 24, func() {
				ws.ToggleVariantGroupOrder(primaryID, all)
			}),
			sortPopover,
		},
	}
}

func pageItemContextMenu(ws *Workspace, tr *i18n.Bundle, primaryID string, all []core.Item, v core.Item, idx int) []desktop.MenuItem {
	isPrimary := idx == 0
	var items []desktop.MenuItem
	if !isPrimary {
		items = append(items, desktop.MenuItem{
			Label:    tr.T("variants.setPrimary"),
			OnSelect: func() { ws.SetPrimaryVariant(primaryID, v.ID) },
		})
	}
	if len(all) > 1 {
		if idx > 0 {
			items = append(items, desktop.MenuItem{
				Label:    tr.T("variants.moveUp"),
				OnSelect: func() { ws.MoveVariantPage(primaryID, all, v.ID, -1) },
			})
		}
		if idx < len(all)-1 {
			items = append(items, desktop.MenuItem{
				Label:    tr.T("variants.moveDown"),
				OnSelect: func() { ws.MoveVariantPage(primaryID, all, v.ID, 1) },
			})
		}
		if idx > 0 && !isPrimary {
			items = append(items, desktop.MenuItem{
				Label:    tr.T("variants.moveToTop"),
				OnSelect: func() { ws.MoveVariantPageToEdge(primaryID, all, v.ID, true) },
			})
		}
		if idx < len(all)-1 {
			items = append(items, desktop.MenuItem{
				Label:    tr.T("variants.moveToBottom"),
				OnSelect: func() { ws.MoveVariantPageToEdge(primaryID, all, v.ID, false) },
			})
		}
		sortMode, isDesc := ws.VariantGroupSortStateFor(primaryID)
		items = append(items,
			desktop.MenuItem{Separator: true},
			desktop.MenuItem{
				Label:    tr.T("variants.sortManual"),
				Radio:    true,
				Checked:  sortMode == "manual",
				OnSelect: func() { ws.SwitchVariantGroupToManual(primaryID) },
			},
			desktop.MenuItem{
				Label:    tr.T("variants.sortNameAsc"),
				Radio:    true,
				Checked:  sortMode == "name" && !isDesc,
				OnSelect: func() { ws.SortVariantGroupAlphanumeric(primaryID, false) },
			},
			desktop.MenuItem{
				Label:    tr.T("variants.sortNameDesc"),
				Radio:    true,
				Checked:  sortMode == "name" && isDesc,
				OnSelect: func() { ws.SortVariantGroupAlphanumeric(primaryID, true) },
			},
			desktop.MenuItem{
				Label:    tr.T("variants.reverseOrder"),
				OnSelect: func() { ws.ReverseVariantGroupOrder(primaryID) },
			},
		)
	}
	if !isPrimary {
		items = append(items,
			desktop.MenuItem{Separator: true},
			desktop.MenuItem{
				Label:    tr.T("variants.unlink"),
				OnSelect: func() { ws.UnlinkVariant(primaryID, v.ID) },
			},
		)
	}
	items = append(items,
		desktop.MenuItem{Separator: true},
		desktop.MenuItem{
			Label:    tr.T("contextMenu.copyId"),
			OnSelect: func() { ws.CopyItemIDs([]string{v.ID}, tr) },
		},
		desktop.MenuItem{
			Label:    tr.T("variants.addFile"),
			OnSelect: func() { ws.PickAndAddVariantFile(primaryID) },
		},
	)
	return items
}
