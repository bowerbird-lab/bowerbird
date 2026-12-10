package ui

import (
	"testing"

	"github.com/owocc/bowerbird/shared/icons"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
	nsui "github.com/nsgo-dev/nsgo/ui"
)

func TestUIComponents_ButtonsSegmentedAndDialogs(t *testing.T) {
	var (
		clicked      bool
		iconClicked  bool
		segValue     *nsgocore.Signal[string]
		dialogOpen   *nsgocore.Signal[bool]
		draft        *nsgocore.Signal[string]
		submitted    string
		folderOpen   *nsgocore.Signal[bool]
		chosenFolder string
		variantHits  int
	)

	theme := sharedtheme.BuildCoreTheme(nil, nil, 0)
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		cx.SetTheme(theme)
		segValue = nsgocore.NewSignal(cx, "justified")
		dialogOpen = nsgocore.NewSignal(cx, false)
		draft = nsgocore.NewSignal(cx, "")
		folderOpen = nsgocore.NewSignal(cx, false)

		return nsgocore.View{
			Style: nsgocore.Style{Gap: 10, Padding: nsgocore.All(16)},
			Children: []nsgocore.Node{
				PrimaryButton("cmp-primary", "Primary", icons.Plus, func() { clicked = true }),
				GhostIconButton("cmp-icon", icons.RefreshCw, "Refresh", 24, func() { iconClicked = true }),
				SegmentedControl(cx, nil, "cmp-seg", []SegmentedOption{
					{Value: "justified", TestID: "cmp-seg-justified", Label: "Justified", Icon: icons.Columns3},
					{Value: "grid", TestID: "cmp-seg-grid", Label: "Grid", Icon: icons.LayoutGrid},
				}, segValue.Get, segValue.Set),
				OutlineButton("cmp-open-dialog", "Open Prompt", nil, func() { dialogOpen.Set(true) }),
				FolderPickerPopover(cx, nil, FolderPickerSpec{
					TestID:        "cmp-folder-picker",
					TriggerTestID: "cmp-folder-trigger",
					TriggerText:   "Add Folder",
					TriggerSize:   nsui.SizeSmall,
					Open:          folderOpen,
					Options: []FolderPickerOption{
						{ID: "f1", Name: "References"},
					},
					OnSelect: func(id string) { chosenFolder = id },
				}),
				SurfaceBox(cx, SurfaceBoxSpec{
					TestID:    "cmp-surface",
					Hoverable: true,
					Style:     nsgocore.Style{Padding: nsgocore.All(8), CornerRadius: 8},
					Children: []nsgocore.Node{
						ItemNamePill(cx, "i1", "Artwork", 12, nsui.Medium, nsgocore.Pct(100), func() bool { return true }),
						VariantTogglePill(cx, "i1", 3, "Expand", false, func() { variantHits++ }),
					},
				}),
				PromptDialog(cx, nil, PromptDialogSpec{
					TestID:       "cmp-prompt",
					InputTestID:  "cmp-prompt-input",
					SubmitTestID: "cmp-prompt-submit",
					Title:        "New Item",
					Placeholder:  "Name",
					CancelText:   "Cancel",
					SubmitText:   "Create",
					Open:         dialogOpen.Get,
					OnClose:      func() { dialogOpen.Set(false) },
					Value:        draft.Get,
					OnChange:     draft.Set,
					OnSubmit: func() {
						submitted = draft.Get()
						dialogOpen.Set(false)
					},
				}),
			},
		}
	}, nsgotest.Size(800, 600))

	app.Press("cmp-primary")
	if !clicked {
		t.Fatal("primaryButton did not invoke OnPress")
	}

	app.Press("cmp-icon")
	if !iconClicked {
		t.Fatal("ghostIconButton did not invoke OnPress")
	}

	app.Press("cmp-seg-grid")
	if segValue.Get() != "grid" {
		t.Fatalf("segmentedControl value = %q, want grid", segValue.Get())
	}

	app.Press("gallery-variant-toggle-i1")
	if variantHits != 1 {
		t.Fatalf("variantTogglePill hits = %d, want 1", variantHits)
	}

	app.Press("cmp-folder-picker")
	app.Press("text:References")
	if chosenFolder != "f1" {
		t.Fatalf("folderPickerPopover selected = %q, want f1", chosenFolder)
	}

	app.Press("cmp-open-dialog")
	app.Type("cmp-prompt-input", "My Folder")
	app.Press("cmp-prompt-submit")
	if submitted != "My Folder" {
		t.Fatalf("promptDialog submitted = %q, want %q", submitted, "My Folder")
	}
	if dialogOpen.Get() {
		t.Fatal("expected promptDialog to close after submit")
	}
}

func TestSlider_MacOSNativeAndFallback(t *testing.T) {
	theme := sharedtheme.BuildCoreTheme(nil, nil, 0)

	var macVal *nsgocore.Signal[float64]
	macApp := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		cx.SetTheme(theme)
		macVal = nsgocore.NewSignal(cx, 190.0)
		return nsgocore.View{
			Style: nsgocore.Style{Width: nsgocore.Pt(92)},
			Children: []nsgocore.Node{
				Slider(SliderSpec{
					TestID:   "zoom",
					Label:    "Zoom",
					Min:      90,
					Max:      420,
					Value:    macVal.Get,
					OnChange: macVal.Set,
				}),
			},
		}
	}, nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSMacOS, Idiom: nsgocore.IdiomDesktop}))

	nativeView := macApp.FindMounted("id:zoom")
	if nativeView.Component != NativeSliderComponent {
		t.Fatalf("macOS slider Component = %q, want %q", nativeView.Component, NativeSliderComponent)
	}
	if nativeView.NativeProps["min"] != 90.0 || nativeView.NativeProps["max"] != 420.0 || nativeView.NativeProps["value"] != 190.0 {
		t.Fatalf("macOS slider NativeProps = %+v", nativeView.NativeProps)
	}
	macApp.Emit("id:zoom", "change", 280.0)
	if got := macVal.Get(); got != 280.0 {
		t.Fatalf("macOS slider value after Emit = %v, want 280", got)
	}

	var linuxVal *nsgocore.Signal[float64]
	linuxApp := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		cx.SetTheme(theme)
		linuxVal = nsgocore.NewSignal(cx, 190.0)
		return nsgocore.View{
			Style: nsgocore.Style{Width: nsgocore.Pt(92)},
			Children: []nsgocore.Node{
				Slider(SliderSpec{
					TestID:   "zoom",
					Label:    "Zoom",
					Min:      90,
					Max:      420,
					Value:    linuxVal.Get,
					OnChange: linuxVal.Set,
				}),
			},
		}
	}, nsgotest.Environment(nsgocore.Environment{OS: nsgocore.OSLinux, Idiom: nsgocore.IdiomDesktop}))

	fallbackView := linuxApp.Find("id:zoom")
	if fallbackView.Component != "" {
		t.Fatalf("non-macOS slider Component = %q, want empty fallback", fallbackView.Component)
	}
	if fallbackView.Bounds().Size.Height != 20 {
		t.Fatalf("fallback slider height = %v, want 20 (no bottom marks)", fallbackView.Bounds().Size.Height)
	}
	if len(fallbackView.Children) == 0 || len(fallbackView.Children[0].Children) == 0 || len(fallbackView.Children[0].Children[0].Children) != 2 {
		t.Fatalf("unexpected fallback slider hierarchy (expected no step marks): %+v", fallbackView.Children)
	}
}

func TestSidebarItemButton_CountInsideBackgroundAndHoverSelected(t *testing.T) {
	theme := sharedtheme.BuildCoreTheme(nil, nil, 0)
	var selectedNav *nsgocore.Signal[string]
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		cx.SetTheme(theme)
		selectedNav = nsgocore.NewSignal(cx, "all")
		return nsgocore.View{
			Style: nsgocore.Style{Width: nsgocore.Pt(220), Padding: nsgocore.All(8), Gap: 4},
			Children: []nsgocore.Node{
				SidebarNavButton(cx, "nav-all", "All", icons.LayoutGrid,
					func() bool { return selectedNav.Get() == "all" },
					func() int { return 42 },
					func() { selectedNav.Set("all") },
				),
				SidebarNavButton(cx, "nav-recent", "Recent", icons.Clock,
					func() bool { return selectedNav.Get() == "recent" },
					func() int { return 7 },
					func() { selectedNav.Set("recent") },
				),
			},
		}
	}, nsgotest.Size(400, 300))

	navAll := app.Find("id:nav-all")
	if navAll.Style.Background == nsgocore.Transparent || navAll.Style.Background == 0 {
		t.Fatalf("expected selected nav-all to have non-transparent background, got %+v", navAll.Style.Background)
	}
	countAll := app.Find("42")
	allBounds := navAll.Bounds()
	countAllBounds := countAll.Bounds()
	if countAllBounds.Origin.X < allBounds.Origin.X ||
		countAllBounds.Origin.X+countAllBounds.Size.Width > allBounds.Origin.X+allBounds.Size.Width ||
		countAllBounds.Origin.Y < allBounds.Origin.Y ||
		countAllBounds.Origin.Y+countAllBounds.Size.Height > allBounds.Origin.Y+allBounds.Size.Height {
		t.Fatalf("expected count 42 bounds %+v to be inside nav-all bounds %+v", countAllBounds, allBounds)
	}

	navRecentRest := app.Find("id:nav-recent")
	if navRecentRest.Style.Background != 0 && navRecentRest.Style.Background != nsgocore.Transparent {
		t.Fatalf("expected unselected resting nav-recent to have transparent background, got %+v", navRecentRest.Style.Background)
	}
	app.Hover("id:nav-recent")
	navRecentHover := app.Find("id:nav-recent")
	if navRecentHover.Style.Background == nsgocore.Transparent || navRecentHover.Style.Background == 0 {
		t.Fatalf("expected hovered nav-recent to have non-transparent background, got %+v", navRecentHover.Style.Background)
	}
	countRecent := app.Find("7")
	recentBounds := navRecentHover.Bounds()
	countRecentBounds := countRecent.Bounds()
	if countRecentBounds.Origin.X < recentBounds.Origin.X ||
		countRecentBounds.Origin.X+countRecentBounds.Size.Width > recentBounds.Origin.X+recentBounds.Size.Width {
		t.Fatalf("expected count 7 bounds %+v to be inside nav-recent bounds %+v", countRecentBounds, recentBounds)
	}
}

func TestFormatBytes(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0 B"},
		{512, "512 B"},
		{1536, "1.5 KB"},
		{2 * 1024 * 1024, "2.0 MB"},
		{3 * 1024 * 1024 * 1024, "3.0 GB"},
	}
	for _, tc := range cases {
		if got := FormatBytes(tc.in); got != tc.want {
			t.Fatalf("FormatBytes(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestWidgets_RenderAndInteract(t *testing.T) {
	var (
		rating       *nsgocore.Signal[int]
		selectedHex  *nsgocore.Signal[string]
		tagPressed   *nsgocore.Signal[bool]
		removedTag   *nsgocore.Signal[bool]
		folderHit    *nsgocore.Signal[bool]
		emptyClicked *nsgocore.Signal[bool]
	)
	theme := sharedtheme.BuildCoreTheme(nil, nil, 0)
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		cx.SetTheme(theme)
		rating = nsgocore.NewSignal(cx, 2)
		selectedHex = nsgocore.NewSignal(cx, "")
		tagPressed = nsgocore.NewSignal(cx, false)
		removedTag = nsgocore.NewSignal(cx, false)
		folderHit = nsgocore.NewSignal(cx, false)
		emptyClicked = nsgocore.NewSignal(cx, false)

		return nsgocore.View{
			Style: nsgocore.Style{Gap: 12, Padding: nsgocore.All(16)},
			Children: []nsgocore.Node{
				SectionHeader(cx, "Metadata", nil),
				RatingStars(cx, rating.Get, rating.Set, 5, "test-rating"),
				ColorSwatchBar(cx, []string{"#ef4444", "#3b82f6"}, selectedHex.Get, selectedHex.Set, "test-swatches"),
				TagChip(cx, "illustration", tagPressed.Get, func() { tagPressed.Set(!tagPressed.Get()) }, func() { removedTag.Set(true) }, "test-tag"),
				FolderChip(cx, "Design", folderHit.Get, func() { folderHit.Set(true) }, nil, "test-folder"),
				EmptyState(cx, icons.Inbox, "Nothing here", "Import files to start", "Import", func() { emptyClicked.Set(true) }, "test-empty"),
			},
		}
	}, nsgotest.Size(800, 700))

	app.Find("text:Metadata")
	app.Find("text:Nothing here")

	app.Press("test-rating-4")
	if rating.Get() != 4 {
		t.Fatalf("rating = %d, want 4", rating.Get())
	}

	app.Press("test-swatches-1")
	if selectedHex.Get() != "#3b82f6" {
		t.Fatalf("selectedHex = %q, want #3b82f6", selectedHex.Get())
	}

	app.Press("test-tag")
	if !tagPressed.Get() {
		t.Fatal("expected tag chip press to toggle state")
	}

	app.Press("test-tag-remove")
	if !removedTag.Get() {
		t.Fatal("expected tag chip remove callback to fire")
	}

	app.Press("test-folder")
	if !folderHit.Get() {
		t.Fatal("expected folder chip press to fire")
	}

	app.Press("test-empty-action")
	if !emptyClicked.Get() {
		t.Fatal("expected empty state CTA button press to fire")
	}
}

func TestMobileAdaptation_TouchTargetsAndControls(t *testing.T) {
	restore := SetMobileOverrideForTest(true)
	defer restore()

	btn := PrimaryButton("m-btn", "Continue", nil, func() {})
	if btn.Style.MinHeight != nsgocore.Pt(MobileButtonMinHeight) {
		t.Fatalf("mobile PrimaryButton MinHeight = %+v, want %+v", btn.Style.MinHeight, nsgocore.Pt(MobileButtonMinHeight))
	}

	sbtn := SmallButton(nsui.ButtonOutline, "m-sbtn", "Small", nil, func() {})
	if sbtn.Style.MinHeight != nsgocore.Pt(MobileSmallButtonHeight) {
		t.Fatalf("mobile SmallButton MinHeight = %+v, want %+v", sbtn.Style.MinHeight, nsgocore.Pt(MobileSmallButtonHeight))
	}

	ibtn := GhostIconButton("m-ibtn", icons.Plus, "Add", 24, func() {})
	if ibtn.Size < MobileIconButtonMinSize {
		t.Fatalf("mobile GhostIconButton Size = %v, want >= %v", ibtn.Size, MobileIconButtonMinSize)
	}

	inp := Input(InputSpec{TestID: "m-inp", Placeholder: "Address"})
	if inp.Style.MinHeight != nsgocore.Pt(MobileInputMinHeight) {
		t.Fatalf("mobile Input MinHeight = %+v, want %+v", inp.Style.MinHeight, nsgocore.Pt(MobileInputMinHeight))
	}

	sel := FilterSelect(SelectSpec[string]{TestID: "m-sel"})
	if sel.Style.Height != nsgocore.Pt(36) {
		t.Fatalf("mobile FilterSelect Height = %+v, want %+v", sel.Style.Height, nsgocore.Pt(36))
	}

	sw := Switch("m-sw", func() bool { return false }, func(bool) {})
	if sw.Size != nsui.SizeLarge {
		t.Fatalf("mobile Switch Size = %v, want SizeLarge", sw.Size)
	}

	cb := Checkbox("m-cb", "Accept", func() bool { return false }, func(bool) {})
	if cb.Style.MinHeight != nsgocore.Pt(MobileTouchTarget) {
		t.Fatalf("mobile Checkbox MinHeight = %+v, want %+v", cb.Style.MinHeight, nsgocore.Pt(MobileTouchTarget))
	}

	theme := sharedtheme.BuildCoreTheme(nil, nil, 0)
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		cx.SetTheme(theme)
		return nsgocore.View{
			Style: nsgocore.Style{Gap: 8, Padding: nsgocore.All(12)},
			Children: []nsgocore.Node{
				MenuActionRow(cx, "m-menu-row", "Open", icons.Folder, func() {}),
				SidebarItemButton(cx, "m-side-row", "Library", icons.Library, func() bool { return false }, nil, func() {}),
				SegmentedControl(cx, nil, "m-seg", []SegmentedOption{
					{Value: "a", TestID: "m-seg-a", Label: "A", Icon: icons.Columns3},
					{Value: "b", TestID: "m-seg-b", Label: "B", Icon: icons.LayoutGrid},
				}, func() string { return "a" }, func(string) {}),
				ColorSwatchBar(cx, []string{"#ef4444"}, func() string { return "" }, func(string) {}, "m-swatch"),
				TagChip(cx, "mobile-tag", func() bool { return false }, func() {}, nil, "m-tag"),
			},
		}
	}, nsgotest.Size(390, 844))

	if b := app.Find("id:m-menu-row").Bounds(); b.Size.Height < MobileRowMinHeight {
		t.Fatalf("mobile MenuActionRow height = %v, want >= %v", b.Size.Height, MobileRowMinHeight)
	}
	if b := app.Find("id:m-side-row").Bounds(); b.Size.Height < MobileRowMinHeight {
		t.Fatalf("mobile SidebarItemButton height = %v, want >= %v", b.Size.Height, MobileRowMinHeight)
	}
	if b := app.Find("id:m-seg-a").Bounds(); b.Size.Width < MobileSegmentedSize {
		t.Fatalf("mobile SegmentedControl button width = %v, want >= %v", b.Size.Width, MobileSegmentedSize)
	}
	if b := app.Find("id:m-swatch-0").Bounds(); b.Size.Width < MobileSwatchSize {
		t.Fatalf("mobile ColorSwatchBar swatch width = %v, want >= %v", b.Size.Width, MobileSwatchSize)
	}
	if b := app.Find("id:m-tag").Bounds(); b.Size.Height < MobileChipMinHeight {
		t.Fatalf("mobile TagChip height = %v, want >= %v", b.Size.Height, MobileChipMinHeight)
	}
}

func TestDesktopWindowLayout_InsetAndPlain(t *testing.T) {
	theme := sharedtheme.BuildCoreTheme(nil, nil, 0)

	insetApp := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		cx.SetTheme(theme)
		open := nsgocore.NewSignal(cx, true)
		return DesktopWindowLayout(cx, DesktopShellSpec{
			TestID:              "test-desktop-shell",
			InsetUI:             true,
			Sidebar:             []nsgocore.Node{nsui.Text("Nav", 13, nsui.Medium, nsui.ColorsOf(cx).Text)},
			Header:              HeaderSlot{Content: []nsgocore.Node{nsui.Text("Header", 13, nsui.Semibold, nsui.ColorsOf(cx).Text)}},
			Content:             []nsgocore.Node{nsui.Text("Body", 13, nsui.Regular, nsui.ColorsOf(cx).Text)},
			SidebarOpen:         open.Get,
			OnToggleSidebar:     func() { open.Set(!open.Get()) },
			DefaultSidebarWidth: 220,
			ToggleLabel:         "Toggle",
		})
	}, nsgotest.Size(960, 640), nsgotest.Environment(nsgocore.Environment{
		OS:    nsgocore.OSMacOS,
		Idiom: nsgocore.IdiomDesktop,
	}))

	insetApp.Find("id:test-desktop-shell")
	insetApp.Find("id:sidebar-toggle")
	if radius := insetApp.Find("id:content").Style.CornerRadius; radius <= 0 {
		t.Fatalf("expected inset content card CornerRadius > 0, got %v", radius)
	}

	plainApp := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		cx.SetTheme(theme)
		return DesktopWindowLayout(cx, DesktopShellSpec{
			TestID:              "test-plain-shell",
			InsetUI:             false,
			FixedSidebar:        true,
			Sidebar:             []nsgocore.Node{nsui.Text("Nav", 13, nsui.Medium, nsui.ColorsOf(cx).Text)},
			Header:              HeaderSlot{Content: []nsgocore.Node{nsui.Text("Header", 13, nsui.Semibold, nsui.ColorsOf(cx).Text)}},
			Content:             []nsgocore.Node{nsui.Text("Body", 13, nsui.Regular, nsui.ColorsOf(cx).Text)},
			DefaultSidebarWidth: 220,
		})
	}, nsgotest.Size(960, 640), nsgotest.Environment(nsgocore.Environment{
		OS:    nsgocore.OSMacOS,
		Idiom: nsgocore.IdiomDesktop,
	}))

	plainApp.Find("id:test-plain-shell")
	if plainApp.Exists("id:sidebar-toggle") {
		t.Fatal("expected no sidebar-toggle when OnToggleSidebar is nil")
	}
	if radius := plainApp.Find("id:content").Style.CornerRadius; radius != 0 {
		t.Fatalf("expected plain content CornerRadius == 0, got %v", radius)
	}
}

func TestDesktopWindowLayout_RightInspectorInsetPadding(t *testing.T) {
	theme := sharedtheme.BuildCoreTheme(nil, nil, 0)
	var sidebarOpen *nsgocore.Signal[bool]
	var inspectorOpen *nsgocore.Signal[bool]

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		cx.SetTheme(theme)
		sidebarOpen = nsgocore.NewSignal(cx, false)
		inspectorOpen = nsgocore.NewSignal(cx, false)
		return DesktopWindowLayout(cx, DesktopShellSpec{
			TestID:              "test-inspector-inset",
			InsetUI:             true,
			Sidebar:             []nsgocore.Node{nsui.Text("Nav", 13, nsui.Medium, nsui.ColorsOf(cx).Text)},
			Header:              HeaderSlot{Content: []nsgocore.Node{nsui.Text("Header", 13, nsui.Semibold, nsui.ColorsOf(cx).Text)}},
			Content:             []nsgocore.Node{nsui.Text("Body", 13, nsui.Regular, nsui.ColorsOf(cx).Text)},
			Right:               []nsgocore.Node{nsui.Text("Detail", 13, nsui.Regular, nsui.ColorsOf(cx).Text)},
			SidebarOpen:         sidebarOpen.Get,
			OnToggleSidebar:     func() { sidebarOpen.Set(!sidebarOpen.Get()) },
			DefaultSidebarWidth: 220,
			ToggleLabel:         "Toggle",
			RightLabel:          "Inspector",
			InspectorOpen:       inspectorOpen.Get,
			OnToggleInspector:   func() { inspectorOpen.Set(!inspectorOpen.Get()) },
			InspectorWidth:      func() nsgocore.Points { return 280 },
		})
	}, nsgotest.Size(1100, 700), nsgotest.Environment(nsgocore.Environment{
		OS:           nsgocore.OSMacOS,
		Idiom:        nsgocore.IdiomDesktop,
		ReduceMotion: true,
	}))

	// Both closed: no inset padding on shell or right-slot.
	if b := app.Find("id:test-inspector-inset").Bounds(); b.Origin.X != 0 || b.Origin.Y != 0 || b.Size.Width != 1100 || b.Size.Height != 700 {
		t.Fatalf("both closed shell Bounds = %+v, want 0,0 1100x700", b)
	}
	if app.Exists("id:right-slot") {
		t.Fatal("expected right-slot not to be visible when closed")
	}

	// Open right inspector while left sidebar stays closed: layout padding expands to 5pt.
	app.Press("id:inspector-toggle")
	app.Settle()
	if b := app.Find("id:test-inspector-inset").Bounds(); b.Origin.X != 5 || b.Origin.Y != 5 || b.Size.Width != 805 || b.Size.Height != 690 {
		t.Fatalf("inspector open shell Bounds = %+v, want 5,5 805x690", b)
	}
	if b := app.Find("id:right-slot").Bounds(); b.Size.Width != 285 || b.Size.Height != 700 {
		t.Fatalf("inspector open right-slot Bounds = %+v, want width 285 height 700", b)
	}
	if b := app.Find("id:right-panel").Bounds(); b.Origin.Y != 5 || b.Size.Width != 280 || b.Size.Height != 690 {
		t.Fatalf("inspector open right-panel Bounds = %+v, want Y=5 280x690", b)
	}

	// Open left sidebar too: extra wrap padding returns to 0 (no double padding), right-panel keeps 5pt inset.
	app.Press("id:sidebar-toggle")
	app.Settle()
	if b := app.Find("id:test-inspector-inset").Bounds(); b.Origin.X != 0 || b.Origin.Y != 0 || b.Size.Width != 815 || b.Size.Height != 700 {
		t.Fatalf("both open shell Bounds = %+v, want 0,0 815x700", b)
	}
	if b := app.Find("id:right-panel").Bounds(); b.Origin.Y != 5 || b.Size.Width != 280 || b.Size.Height != 690 {
		t.Fatalf("both open right-panel Bounds = %+v, want Y=5 280x690", b)
	}
}

func TestDesktopWindowLayout_InsetBorderAndShadow(t *testing.T) {
	theme := sharedtheme.BuildCoreTheme(nil, nil, 0)
	var sidebarOpen *nsgocore.Signal[bool]
	var inspectorOpen *nsgocore.Signal[bool]

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		cx.SetTheme(theme)
		sidebarOpen = nsgocore.NewSignal(cx, true)
		inspectorOpen = nsgocore.NewSignal(cx, true)
		return DesktopWindowLayout(cx, DesktopShellSpec{
			TestID:              "test-inset-chrome",
			InsetUI:             true,
			Sidebar:             []nsgocore.Node{nsui.Text("Nav", 13, nsui.Medium, nsui.ColorsOf(cx).Text)},
			Header:              HeaderSlot{Content: []nsgocore.Node{nsui.Text("Header", 13, nsui.Semibold, nsui.ColorsOf(cx).Text)}},
			Content:             []nsgocore.Node{nsui.Text("Body", 13, nsui.Regular, nsui.ColorsOf(cx).Text)},
			Right:               []nsgocore.Node{nsui.Text("Detail", 13, nsui.Regular, nsui.ColorsOf(cx).Text)},
			SidebarOpen:         sidebarOpen.Get,
			OnToggleSidebar:     func() { sidebarOpen.Set(!sidebarOpen.Get()) },
			DefaultSidebarWidth: 220,
			ToggleLabel:         "Toggle",
			RightLabel:          "Inspector",
			InspectorOpen:       inspectorOpen.Get,
			OnToggleInspector:   func() { inspectorOpen.Set(!inspectorOpen.Get()) },
			InspectorWidth:      func() nsgocore.Points { return 280 },
		})
	}, nsgotest.Size(1100, 700), nsgotest.Environment(nsgocore.Environment{
		OS:    nsgocore.OSMacOS,
		Idiom: nsgocore.IdiomDesktop,
	}))

	hasChrome := func(label string) bool {
		card := app.Find("id:content")
		hasOutline := card.Style.Outline.Width == 1 && card.Style.Outline.Color != 0
		hasShadows := card.Style.Effects != nil && len(card.Style.Effects.Shadows) > 0
		if hasOutline != hasShadows {
			t.Fatalf("%s: mismatched outline (%v) and shadows (%v)", label, hasOutline, hasShadows)
		}
		return hasOutline
	}

	// Both open: border and shadow visible.
	if !hasChrome("both open") {
		t.Fatal("expected content border and shadow when both panels are open")
	}

	// Collapse left sidebar while right inspector stays open: border and shadow must stay visible.
	app.Press("id:sidebar-toggle")
	app.Advance(PanelSlideDuration / 2)
	if !hasChrome("left collapsing, right open") {
		t.Fatal("expected content border and shadow to stay visible while left collapses with right open")
	}
	app.Advance(PanelSlideDuration)
	app.Settle()
	if !hasChrome("left closed, right open") {
		t.Fatal("expected content border and shadow to stay visible when left is closed and right is open")
	}

	// Collapse right inspector as well: border and shadow hide once both sides are closed.
	app.Press("id:inspector-toggle")
	app.Advance(PanelSlideDuration)
	app.Settle()
	if hasChrome("both closed") {
		t.Fatal("expected content border and shadow to hide when both left and right are closed")
	}

	// Re-open right inspector while left stays closed: border and shadow return.
	app.Press("id:inspector-toggle")
	app.Advance(PanelSlideDuration)
	app.Settle()
	if !hasChrome("left closed, right reopened") {
		t.Fatal("expected content border and shadow to appear when right inspector reopens")
	}
}

func TestDesktopWindowLayout_ReducedMotionSetting(t *testing.T) {
	theme := sharedtheme.BuildCoreTheme(nil, nil, 0)
	var inspectorOpen *nsgocore.Signal[bool]
	var reducedMotion *nsgocore.Signal[bool]

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		cx.SetTheme(theme)
		sidebarOpen := nsgocore.NewSignal(cx, false)
		inspectorOpen = nsgocore.NewSignal(cx, false)
		reducedMotion = nsgocore.NewSignal(cx, true)
		return DesktopWindowLayout(cx, DesktopShellSpec{
			TestID:              "test-motion-setting",
			InsetUI:             true,
			Sidebar:             []nsgocore.Node{nsui.Text("Nav", 13, nsui.Medium, nsui.ColorsOf(cx).Text)},
			Header:              HeaderSlot{Content: []nsgocore.Node{nsui.Text("Header", 13, nsui.Semibold, nsui.ColorsOf(cx).Text)}},
			Content:             []nsgocore.Node{nsui.Text("Body", 13, nsui.Regular, nsui.ColorsOf(cx).Text)},
			Right:               []nsgocore.Node{nsui.Text("Detail", 13, nsui.Regular, nsui.ColorsOf(cx).Text)},
			SidebarOpen:         sidebarOpen.Get,
			OnToggleSidebar:     func() { sidebarOpen.Set(!sidebarOpen.Get()) },
			DefaultSidebarWidth: 220,
			ToggleLabel:         "Toggle",
			RightLabel:          "Inspector",
			InspectorOpen:       inspectorOpen.Get,
			OnToggleInspector:   func() { inspectorOpen.Set(!inspectorOpen.Get()) },
			InspectorWidth:      func() nsgocore.Points { return 280 },
			ReducedMotion:       reducedMotion.Get,
		})
	}, nsgotest.Size(1100, 700), nsgotest.Environment(nsgocore.Environment{
		OS:           nsgocore.OSMacOS,
		Idiom:        nsgocore.IdiomDesktop,
		ReduceMotion: false,
	}))

	// With app ReducedMotion=true (even when OS ReduceMotion=false), opening snaps immediately
	// for both the left sidebar and the right inspector.
	app.Press("id:sidebar-toggle")
	app.Settle()
	if w := app.Find("id:sidebar-slot").Bounds().Size.Width; w != 220 {
		t.Fatalf("reduced motion open sidebar-slot width = %v, want 220 immediately", w)
	}
	if card := app.Find("id:content"); card.Style.Outline.Width != 1 {
		t.Fatalf("reduced motion sidebar open content outline width = %v, want 1 immediately", card.Style.Outline.Width)
	}
	app.Press("id:sidebar-toggle")
	app.Settle()
	if app.Exists("id:sidebar-slot") {
		t.Fatal("expected sidebar-slot to snap closed immediately when ReducedMotion=true")
	}

	app.Press("id:inspector-toggle")
	app.Settle()
	if b := app.Find("id:right-slot").Bounds(); b.Size.Width != 285 {
		t.Fatalf("reduced motion open right-slot width = %v, want 285 immediately", b.Size.Width)
	}
	if card := app.Find("id:content"); card.Style.Outline.Width != 1 {
		t.Fatalf("reduced motion open content outline width = %v, want 1 immediately", card.Style.Outline.Width)
	}

	// Closing also snaps immediately when ReducedMotion=true.
	app.Press("id:inspector-toggle")
	app.Settle()
	if app.Exists("id:right-slot") {
		t.Fatal("expected right-slot to snap closed immediately when ReducedMotion=true")
	}

	// With ReducedMotion=false, opening animates progressively over PanelSlideDuration.
	reducedMotion.Set(false)
	app.Press("id:sidebar-toggle")
	app.Advance(PanelSlideDuration / 2)
	if w := app.Find("id:sidebar-slot").Bounds().Size.Width; w <= 0 || w >= 220 {
		t.Fatalf("expected animated sidebar-slot width between 0 and 220 mid-slide, got %v", w)
	}
	app.Advance(PanelSlideDuration)
	app.Settle()
	if w := app.Find("id:sidebar-slot").Bounds().Size.Width; w != 220 {
		t.Fatalf("expected sidebar-slot width 220 after animation completes, got %v", w)
	}

	app.Press("id:inspector-toggle")
	app.Advance(PanelSlideDuration / 2)
	if w := app.Find("id:right-slot").Bounds().Size.Width; w <= 0 || w >= 285 {
		t.Fatalf("expected animated right-slot width between 0 and 285 mid-slide, got %v", w)
	}
	app.Advance(PanelSlideDuration)
	app.Settle()
	if w := app.Find("id:right-slot").Bounds().Size.Width; w != 285 {
		t.Fatalf("expected right-slot width 285 after animation completes, got %v", w)
	}
}

func TestDesktopWindowLayout_MotionModeFollowsSystemAndOverrides(t *testing.T) {
	theme := sharedtheme.BuildCoreTheme(nil, nil, 0)
	var motionMode *nsgocore.Signal[MotionMode]

	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		cx.SetTheme(theme)
		sidebarOpen := nsgocore.NewSignal(cx, false)
		inspectorOpen := nsgocore.NewSignal(cx, false)
		motionMode = nsgocore.NewSignal(cx, MotionDefault)
		return DesktopWindowLayout(cx, DesktopShellSpec{
			TestID:              "test-motion-mode",
			InsetUI:             true,
			Sidebar:             []nsgocore.Node{nsui.Text("Nav", 13, nsui.Medium, nsui.ColorsOf(cx).Text)},
			Header:              HeaderSlot{Content: []nsgocore.Node{nsui.Text("Header", 13, nsui.Semibold, nsui.ColorsOf(cx).Text)}},
			Content:             []nsgocore.Node{nsui.Text("Body", 13, nsui.Regular, nsui.ColorsOf(cx).Text)},
			Right:               []nsgocore.Node{nsui.Text("Detail", 13, nsui.Regular, nsui.ColorsOf(cx).Text)},
			SidebarOpen:         sidebarOpen.Get,
			OnToggleSidebar:     func() { sidebarOpen.Set(!sidebarOpen.Get()) },
			DefaultSidebarWidth: 220,
			ToggleLabel:         "Toggle",
			RightLabel:          "Inspector",
			InspectorOpen:       inspectorOpen.Get,
			OnToggleInspector:   func() { inspectorOpen.Set(!inspectorOpen.Get()) },
			InspectorWidth:      func() nsgocore.Points { return 280 },
			MotionMode:          motionMode.Get,
		})
	}, nsgotest.Size(1100, 700), nsgotest.Environment(nsgocore.Environment{
		OS:           nsgocore.OSMacOS,
		Idiom:        nsgocore.IdiomDesktop,
		ReduceMotion: true,
	}))

	// MotionDefault with OS ReduceMotion=true: snaps immediately.
	app.Press("id:sidebar-toggle")
	app.Settle()
	if w := app.Find("id:sidebar-slot").Bounds().Size.Width; w != 220 {
		t.Fatalf("MotionDefault + OS ReduceMotion=true sidebar width = %v, want 220 immediately", w)
	}
	app.Press("id:sidebar-toggle")
	app.Settle()

	// MotionEnabled overrides OS ReduceMotion=true and animates progressively.
	motionMode.Set(MotionEnabled)
	app.Press("id:sidebar-toggle")
	app.Advance(PanelSlideDuration / 2)
	if w := app.Find("id:sidebar-slot").Bounds().Size.Width; w <= 0 || w >= 220 {
		t.Fatalf("MotionEnabled + OS ReduceMotion=true mid-slide width = %v, want between 0 and 220", w)
	}
	app.Advance(PanelSlideDuration)
	app.Settle()

	// MotionDefault with OS ReduceMotion=false: animates progressively.
	app.SetEnvironment(nsgocore.Environment{
		OS:           nsgocore.OSMacOS,
		Idiom:        nsgocore.IdiomDesktop,
		ReduceMotion: false,
	})
	motionMode.Set(MotionDefault)
	app.Press("id:inspector-toggle")
	app.Advance(PanelSlideDuration / 2)
	if w := app.Find("id:right-slot").Bounds().Size.Width; w <= 0 || w >= 285 {
		t.Fatalf("MotionDefault + OS ReduceMotion=false mid-slide width = %v, want between 0 and 285", w)
	}
	app.Advance(PanelSlideDuration)
	app.Settle()

	// MotionReduced overrides OS ReduceMotion=false and snaps immediately.
	motionMode.Set(MotionReduced)
	app.Press("id:inspector-toggle")
	app.Settle()
	if app.Exists("id:right-slot") {
		t.Fatal("MotionReduced + OS ReduceMotion=false expected right-slot to snap closed immediately")
	}
}

func TestContextMenu_DefaultAndNative(t *testing.T) {
	var (
		style         *nsgocore.Signal[UIStyle]
		reducedMotion *nsgocore.Signal[bool]
		picked        string
		nativeHit     string
		animatedDur   int64
		reducedDur    int64
	)
	theme := sharedtheme.BuildCoreTheme(nil, nil, 0)
	app := nsgotest.Start(t, func(cx *nsgocore.Scope) nsgocore.Node {
		cx.SetTheme(theme)
		style = nsgocore.NewSignal(cx, UIStyleDefault)
		reducedMotion = nsgocore.NewSignal(cx, false)
		animatedDur = contextMenuSurfaceStyle(cx, false, nil, func() bool { return false })().Transition.Duration.Milliseconds()
		reducedDur = contextMenuSurfaceStyle(cx, false, nil, func() bool { return true })().Transition.Duration.Milliseconds()
		return nsgocore.View{
			Style: nsgocore.Style{Width: nsgocore.Pt(400), Height: nsgocore.Pt(300)},
			Children: []nsgocore.Node{
				ContextMenu(cx, ContextMenuSpec{
					TestID:        "ctx-target",
					Style:         style.Get,
					ReducedMotion: reducedMotion.Get,
					ViewStyle: nsgocore.Style{
						Width:  nsgocore.Pt(200),
						Height: nsgocore.Pt(100),
					},
					Trigger: nsgocore.Text{Content: "Right click me"},
					Items: func() []desktop.MenuItem {
						return []desktop.MenuItem{
							{Label: "Custom Action", OnSelect: func() { picked = "custom" }},
							{Separator: true},
							{Label: "Native Action", OnSelect: func() { nativeHit = "native" }},
						}
					},
				}),
			},
		}
	}, nsgotest.Size(400, 300), nsgotest.Environment(nsgocore.Environment{
		OS:           nsgocore.OSMacOS,
		Idiom:        nsgocore.IdiomDesktop,
		ReduceMotion: false,
	}))

	// Default mode with motion enabled opens the animated custom NSGo menu overlay.
	app.RightClick("id:ctx-target")
	app.Settle()
	app.Find("role:menu")
	app.Press("Custom Action")
	app.Settle()
	if picked != "custom" {
		t.Fatalf("picked = %q, want custom", picked)
	}

	// Reduced motion still opens and closes cleanly without transition.
	picked = ""
	reducedMotion.Set(true)
	app.Settle()
	app.RightClick("id:ctx-target")
	app.Settle()
	app.Find("role:menu")
	app.Press("Custom Action")
	app.Settle()
	if picked != "custom" {
		t.Fatalf("picked under reduced motion = %q, want custom", picked)
	}

	if animatedDur <= 0 {
		t.Fatalf("expected non-zero Transition duration when motion is enabled, got %d ms", animatedDur)
	}
	if reducedDur != 0 {
		t.Fatalf("expected zero Transition duration under reduced motion, got %d ms", reducedDur)
	}

	// Native mode delegates to desktop.PopupMenu.
	style.Set(UIStyleNative)
	app.Settle()
	app.RightClick("id:ctx-target")
	app.ChoosePopup("Native Action")
	if nativeHit != "native" {
		t.Fatalf("nativeHit = %q, want native", nativeHit)
	}
}
