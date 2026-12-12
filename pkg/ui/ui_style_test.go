package ui

import (
	"testing"

	"github.com/owocc/bowerbird/shared/icons"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

func desktopEnv() nsgocore.Environment {
	return nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}
}

func TestUIStyle_ButtonsTogglesAndSelect(t *testing.T) {
	theme := sharedtheme.BuildCoreTheme(nil, nil, 0)
	var (
		style     *nsgocore.Signal[UIStyle]
		buttonHit int
		iconHit   int
		switchOn  *nsgocore.Signal[bool]
		checkOn   *nsgocore.Signal[bool]
		selected  *nsgocore.Signal[string]
	)

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		cx.SetTheme(theme)
		style = nsgocore.NewSignal(cx, UIStyleDefault)
		switchOn = nsgocore.NewSignal(cx, false)
		checkOn = nsgocore.NewSignal(cx, false)
		selected = nsgocore.NewSignal(cx, "one")
		return nsgocore.View{
			Style: nsgocore.Style{Gap: 10, Padding: nsgocore.All(16)},
			Children: []nsgocore.Node{
				ButtonNode(ButtonSpec{
					TestID: "ui-btn", Text: "Save", Variant: nsui.ButtonPrimary,
					UIStyle: style.Get, OnPress: func() { buttonHit++ },
				}),
				IconButtonNode(IconButtonSpec{
					TestID: "ui-icon", Icon: icons.Plus, Label: "Add",
					UIStyle: style.Get, OnPress: func() { iconHit++ },
				}),
				SwitchNode(cx, SwitchSpec{
					TestID: "ui-switch", Checked: switchOn.Get, OnChange: switchOn.Set,
					UIStyle: style.Get,
				}),
				CheckboxNode(cx, CheckboxSpec{
					TestID: "ui-check", Text: "Accept", Checked: checkOn.Get, OnChange: checkOn.Set,
					UIStyle: style.Get,
				}),
				SelectNode(cx, SelectSpec[string]{
					TestID: "ui-select", Placeholder: "Pick", Value: selected.Get,
					Options: []nsui.Option[string]{
						{Value: "one", Label: "One", TestID: "ui-opt-one"},
						{Value: "two", Label: "Two", TestID: "ui-opt-two"},
					},
					OnChange: selected.Set, UIStyle: style.Get,
				}),
			},
		}
	}, nsgotest.Size(640, 480), nsgotest.Environment(desktopEnv()))

	// Default styled mode.
	app.Press("ui-btn")
	app.Press("ui-icon")
	app.Press("ui-switch")
	app.Press("ui-check")
	if buttonHit != 1 || iconHit != 1 {
		t.Fatalf("default button hits = %d/%d, want 1/1", buttonHit, iconHit)
	}
	if !switchOn.Get() || !checkOn.Get() {
		t.Fatalf("default toggles = %v/%v, want true/true", switchOn.Get(), checkOn.Get())
	}
	app.Press("ui-select")
	app.Press("ui-opt-two")
	app.Settle()
	if selected.Get() != "two" {
		t.Fatalf("default select = %q, want two", selected.Get())
	}

	// Native platform mode. The same callbacks must still fire through the
	// native controls.
	style.Set(UIStyleNative)
	app.Settle()
	app.Press("ui-btn")
	app.Press("ui-icon")
	app.Press("ui-switch")
	app.Press("ui-check")
	if buttonHit != 2 || iconHit != 2 {
		t.Fatalf("native button hits = %d/%d, want 2/2", buttonHit, iconHit)
	}
	if switchOn.Get() || checkOn.Get() {
		t.Fatalf("native toggles = %v/%v, want false/false", switchOn.Get(), checkOn.Get())
	}
	app.Press("ui-select")
	app.ChoosePopup("One")
	if selected.Get() != "one" {
		t.Fatalf("native select = %q, want one", selected.Get())
	}
}

func TestUIStyle_FormsAndFeedback(t *testing.T) {
	theme := sharedtheme.BuildCoreTheme(nil, nil, 0)
	var (
		style       *nsgocore.Signal[UIStyle]
		radioValue  *nsgocore.Signal[string]
		tabValue    *nsgocore.Signal[string]
		accordion   *nsgocore.Signal[int]
		alertHit    int
		emptyHit    int
		settingsHit *nsgocore.Signal[string]
	)

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		cx.SetTheme(theme)
		style = nsgocore.NewSignal(cx, UIStyleDefault)
		radioValue = nsgocore.NewSignal(cx, "a")
		tabValue = nsgocore.NewSignal(cx, "list")
		accordion = nsgocore.NewSignal(cx, -1)
		settingsHit = nsgocore.NewSignal(cx, "general")
		return nsgocore.View{
			Style: nsgocore.Style{Gap: 12, Padding: nsgocore.All(16)},
			Children: []nsgocore.Node{
				Field(cx, FieldSpec{
					TestID: "ui-field", Label: "Name", Description: "Shown in the library",
					Control: InputNode(cx, InputSpec{TestID: "ui-field-input", Placeholder: "Name"}),
					UIStyle: style.Get,
				}),
				RadioGroupNode(cx, RadioGroupSpec[string]{
					TestID: "ui-radio", Value: radioValue.Get, OnChange: radioValue.Set,
					Options: []nsui.Option[string]{
						{Value: "a", Label: "Alpha", TestID: "ui-radio-a"},
						{Value: "b", Label: "Beta", TestID: "ui-radio-b"},
					},
					UIStyle: style.Get,
				}),
				Tabs(cx, TabsSpec[string]{
					TestID: "ui-tabs", Value: tabValue.Get, OnChange: tabValue.Set,
					Options: []nsui.Option[string]{
						{Value: "list", Label: "List", TestID: "ui-tab-list"},
						{Value: "grid", Label: "Grid", TestID: "ui-tab-grid"},
					},
					UIStyle: style.Get,
				}),
				Accordion(cx, AccordionSpec{
					TestID: "ui-accordion",
					Entries: []AccordionEntry{
						{TestID: "ui-acc-one", Title: "Advanced", Content: nsui.Text("Body", 12, nsui.Regular, nsui.ColorsOf(cx).Text)},
					},
					Open:         func(i int) bool { return accordion.Get() == i },
					OnOpenChange: func(i int, open bool) { accordion.Set(i) },
					UIStyle:      style.Get,
				}),
				Alert(cx, AlertSpec{
					TestID: "ui-alert", Title: "Import failed", Description: "Try again",
					ActionLabel: "Retry", OnAction: func() { alertHit++ },
					UIStyle: style.Get,
				}),
				Kbd(cx, KbdSpec{TestID: "ui-kbd", Text: "⌘K", UIStyle: style.Get}),
				Empty(cx, EmptySpec{
					TestID: "ui-empty", Icon: icons.Inbox, Title: "Nothing here",
					Description: "Import files", ActionLabel: "Import",
					OnAction: func() { emptyHit++ }, UIStyle: style.Get,
				}),
				Progress(cx, ProgressSpec{
					TestID: "ui-progress", Value: func() float32 { return 40 }, UIStyle: style.Get,
				}),
				Skeleton(cx, SkeletonSpec{TestID: "ui-skeleton", Label: "Loading", Lines: 2, UIStyle: style.Get}),
				Avatar(cx, AvatarSpec{TestID: "ui-avatar", Name: "Ada Lovelace", UIStyle: style.Get}),
				SettingsLayout(cx, SettingsLayoutSpec{
					TestID: "ui-settings",
					Groups: []SettingsNavGroup{{Title: "General", Items: []SettingsNavItem{
						{ID: "general", Label: "General", Icon: icons.Settings},
						{ID: "about", Label: "About", Icon: icons.Info},
					}}},
					Active:   settingsHit.Get,
					OnSelect: settingsHit.Set,
					Content:  []nsgocore.Node{SettingsSection(cx, SettingsSectionSpec{TestID: "ui-settings-section", Title: "General"})},
					UIStyle:  style.Get,
				}),
			},
		}
	}, nsgotest.Size(900, 900), nsgotest.Environment(desktopEnv()))

	app.Find("id:ui-field")
	app.Find("text:Shown in the library")
	app.Press("ui-radio-b")
	if radioValue.Get() != "b" {
		t.Fatalf("default radio = %q, want b", radioValue.Get())
	}
	app.Press("ui-tab-grid")
	if tabValue.Get() != "grid" {
		t.Fatalf("default tabs = %q, want grid", tabValue.Get())
	}
	app.Press("ui-acc-one")
	app.Settle()
	if accordion.Get() != 0 {
		t.Fatalf("default accordion open = %d, want 0", accordion.Get())
	}
	app.Press("text:Retry")
	app.Press("ui-empty-action")
	if alertHit != 1 || emptyHit != 1 {
		t.Fatalf("default alert/empty hits = %d/%d, want 1/1", alertHit, emptyHit)
	}
	app.Press("ui-settings-nav-about")
	if settingsHit.Get() != "about" {
		t.Fatalf("default settings nav = %q, want about", settingsHit.Get())
	}
	app.Find("id:ui-kbd")
	app.Find("id:ui-progress")
	app.Find("id:ui-skeleton")
	app.Find("id:ui-avatar")

	// Native platform mode.
	style.Set(UIStyleNative)
	app.Settle()
	app.Find("id:ui-field")
	app.Press("ui-radio-b")
	app.Press("ui-tab-list")
	if radioValue.Get() != "b" || tabValue.Get() != "list" {
		t.Fatalf("native radio/tabs = %q/%q, want b/list", radioValue.Get(), tabValue.Get())
	}
	app.Press("ui-settings-nav-about")
	if settingsHit.Get() != "about" {
		t.Fatalf("native settings nav = %q, want about", settingsHit.Get())
	}
	app.Find("id:ui-alert")
	app.Find("id:ui-kbd")
	app.Find("id:ui-empty")
	app.Find("id:ui-progress")
	app.Find("id:ui-skeleton")
	app.Find("id:ui-avatar")
}

func TestSettingsRowsAndTooltip(t *testing.T) {
	theme := sharedtheme.BuildCoreTheme(nil, nil, 0)
	var (
		style   *nsgocore.Signal[UIStyle]
		rowHit  int
		rowOpen *nsgocore.Signal[bool]
	)
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		cx.SetTheme(theme)
		style = nsgocore.NewSignal(cx, UIStyleDefault)
		rowOpen = nsgocore.NewSignal(cx, false)
		return nsgocore.View{
			Style: nsgocore.Style{Gap: 12, Padding: nsgocore.All(16)},
			Children: []nsgocore.Node{
				SettingsGroup(cx, SettingsGroupSpec{
					TestID: "ui-sgroup", Title: "General", UIStyle: style.Get,
					Children: []nsgocore.Node{
						SettingsRow(cx, SettingsRowSpec{
							TestID: "ui-srow", Title: "Launch at login", Description: "Open on startup",
							Control: SwitchNode(cx, SwitchSpec{
								TestID: "ui-srow-switch", Checked: rowOpen.Get, OnChange: rowOpen.Set, UIStyle: style.Get,
							}),
							OnPress: func() { rowHit++ }, UIStyle: style.Get,
						}),
					},
				}),
				Tooltip(cx, TooltipSpec{
					TestID: "ui-tooltip", Text: "Refresh", UIStyle: style.Get,
					Trigger: ButtonNode(ButtonSpec{TestID: "ui-tooltip-trigger", Text: "Refresh"}),
				}),
			},
		}
	}, nsgotest.Size(640, 480), nsgotest.Environment(desktopEnv()))

	app.Find("id:ui-sgroup")
	app.Press("ui-srow")
	if rowHit != 1 {
		t.Fatalf("default settings row hits = %d, want 1", rowHit)
	}
	app.Press("ui-srow-switch")
	if !rowOpen.Get() {
		t.Fatal("default settings row switch did not toggle")
	}
	app.Find("id:ui-tooltip-trigger")

	style.Set(UIStyleNative)
	app.Settle()
	app.Press("ui-srow")
	if rowHit != 2 {
		t.Fatalf("native settings row hits = %d, want 2", rowHit)
	}
	app.Press("ui-srow-switch")
	if rowOpen.Get() {
		t.Fatal("native settings row switch did not toggle")
	}
	app.Find("id:ui-tooltip-trigger")
}
