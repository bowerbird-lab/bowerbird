package ui

import (
	"testing"

	"github.com/owocc/bowerbird/shared/icons"
	sharedtheme "github.com/owocc/bowerbird/shared/theme"

	nsgocore "github.com/nsgo-dev/nsgo/core"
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
