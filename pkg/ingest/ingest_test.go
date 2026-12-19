package ingest

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

type stubURLResolver struct {
	matchFn   func(string) bool
	resolveFn func(context.Context, string) (*URLResolution, string, error)
}

func (s stubURLResolver) CanResolve(rawURL string) bool {
	if s.matchFn == nil {
		return false
	}
	return s.matchFn(rawURL)
}

func (s stubURLResolver) Resolve(ctx context.Context, rawURL string) (*URLResolution, string, error) {
	if s.resolveFn == nil {
		return nil, "", errors.New("no resolver")
	}
	return s.resolveFn(ctx, rawURL)
}

func TestPipelineParsesFilesDirsSelfDropAndBookkeeping(t *testing.T) {
	libDir := filepath.Join(t.TempDir(), "My.library")
	itemFile := filepath.Join(libDir, "items", "ITEM123", "photo.png")
	looseLibFile := filepath.Join(libDir, "library.json")
	if err := os.MkdirAll(filepath.Dir(itemFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(itemFile, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(looseLibFile, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	extDir := t.TempDir()
	extFile := filepath.Join(extDir, "hello.png")
	extMeta := filepath.Join(extDir, "metadata.json")
	subDir := filepath.Join(extDir, "Sub")
	subNested := filepath.Join(subDir, "Deep")
	if err := os.MkdirAll(subNested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(extFile, []byte("img"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(extMeta, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "clip.mp4"), []byte("vid"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subNested, "note.md"), []byte("# hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, ".hidden.png"), []byte("dot"), 0o644); err != nil {
		t.Fatal(err)
	}

	dest := FolderDestination("folder-target").WithTags("imported")
	p := NewPipeline()
	out, err := p.Parse(context.Background(), Input{
		URIs: []string{
			"file://" + itemFile,
			looseLibFile,
			extFile,
			extMeta,
			subDir,
		},
		ActiveLibraryPath: libDir,
		Destination:       &dest,
	})
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}

	if !slices.Equal(out.InternalIDs, []string{"ITEM123"}) {
		t.Fatalf("InternalIDs = %v, want [ITEM123]", out.InternalIDs)
	}
	if len(out.Skipped) != 2 {
		t.Fatalf("Skipped = %+v, want 2 bookkeeping skips", out.Skipped)
	}
	if len(out.Items) != 1 || out.Items[0].SourcePath != extFile {
		t.Fatalf("Items = %+v, want [%s]", out.Items, extFile)
	}
	it := out.Items[0]
	if it.Extension != "png" || it.MediaKind != "image" {
		t.Fatalf("item classification = (%q, %q), want (png, image)", it.Extension, it.MediaKind)
	}
	if !slices.Equal(it.Meta.FolderIDs, []string{"folder-target"}) {
		t.Fatalf("item FolderIDs = %v, want [folder-target]", it.Meta.FolderIDs)
	}
	if !slices.Equal(it.Meta.Tags, []string{"imported"}) {
		t.Fatalf("item Tags = %v, want [imported]", it.Meta.Tags)
	}

	if len(out.Folders) != 1 {
		t.Fatalf("Folders = %d, want 1", len(out.Folders))
	}
	rootFolder := out.Folders[0]
	if rootFolder.Name != "Sub" || rootFolder.ParentFolderID != "folder-target" {
		t.Fatalf("rootFolder = %+v", rootFolder)
	}
	if len(rootFolder.Items) != 1 || rootFolder.Items[0].MediaKind != "video" {
		t.Fatalf("rootFolder.Items = %+v (hidden file should be skipped)", rootFolder.Items)
	}
	if !slices.Equal(rootFolder.Items[0].Meta.Tags, []string{"imported"}) {
		t.Fatalf("nested item tags = %v, want [imported]", rootFolder.Items[0].Meta.Tags)
	}
	if len(rootFolder.Children) != 1 || rootFolder.Children[0].Name != "Deep" {
		t.Fatalf("rootFolder.Children = %+v", rootFolder.Children)
	}
	if len(rootFolder.Children[0].Items) != 1 || rootFolder.Children[0].Items[0].MediaKind != "document" {
		t.Fatalf("deep items = %+v", rootFolder.Children[0].Items)
	}
}

func TestPipelinePluginURLResolverAndHTMLFallback(t *testing.T) {
	resolver := stubURLResolver{
		matchFn: func(u string) bool {
			return u == "https://pin.example/pin/42"
		},
		resolveFn: func(_ context.Context, raw string) (*URLResolution, string, error) {
			return &URLResolution{
				Name:       "Pin Album",
				FolderName: "Pins",
				Tags:       []string{"ref"},
				Items: []URLResolveItem{
					{URL: "https://cdn.example/full1.jpg", Name: "Page 1"},
					{URL: "https://cdn.example/full2.png", Tags: []string{"sketch"}},
				},
			}, "official.pin", nil
		},
	}

	p := NewPipeline(
		WithURLResolver(resolver),
		WithPluginHeaders(func(pluginID string) map[string]string {
			if pluginID == "official.pin" {
				return map[string]string{"Cookie": "sid=abc"}
			}
			return nil
		}),
	)

	dest := FolderDestination("f1")
	out, err := p.Parse(context.Background(), Input{
		URIs:        []string{"https://pin.example/pin/42"},
		HTML:        []byte(`<a href="https://pin.example/pin/42"><img src="https://cdn.example/thumb.jpg"/></a>`),
		Destination: &dest,
	})
	if err != nil {
		t.Fatalf("Parse plugin URL: %v", err)
	}
	if len(out.Items) != 2 {
		t.Fatalf("got %d resolved items, want 2: %+v", len(out.Items), out.Items)
	}
	if out.Items[0].URL != "https://cdn.example/full1.jpg" || out.Items[0].ResolverID != "official.pin" {
		t.Fatalf("item[0] = %+v", out.Items[0])
	}
	if out.Items[0].Meta.Headers["Cookie"] != "sid=abc" || out.Items[0].Meta.Headers["Referer"] != "https://pin.example/pin/42" {
		t.Fatalf("item[0] headers = %+v", out.Items[0].Meta.Headers)
	}
	if out.Items[0].Meta.FolderName != "Pins" || !slices.Equal(out.Items[0].Meta.FolderIDs, []string{"f1"}) {
		t.Fatalf("item[0] folder meta = %+v", out.Items[0].Meta)
	}
	if !slices.Equal(out.Items[1].Meta.Tags, []string{"ref", "sketch"}) {
		t.Fatalf("item[1] tags = %v, want [ref sketch]", out.Items[1].Meta.Tags)
	}

	outHTML, err := p.Parse(context.Background(), Input{
		URIs: []string{"https://blog.example/post/99"},
		HTML: []byte(`<html><body><a href="https://blog.example/post/99"><img src="https://blog.example/hero.webp"/></a></body></html>`),
	})
	if err != nil {
		t.Fatalf("Parse HTML fallback: %v", err)
	}
	if len(outHTML.Items) != 1 || outHTML.Items[0].URL != "https://blog.example/hero.webp" {
		t.Fatalf("HTML fallback items = %+v", outHTML.Items)
	}
	if outHTML.Items[0].Meta.Headers["Referer"] != "https://blog.example/post/99" {
		t.Fatalf("HTML fallback Referer = %+v", outHTML.Items[0].Meta.Headers)
	}
}

func TestPipelineMiddlewareAndPagesDestination(t *testing.T) {
	dir := t.TempDir()
	nestedDir := filepath.Join(dir, "Frames")
	if err := os.MkdirAll(nestedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	f1 := filepath.Join(nestedDir, "page2.png")
	if err := os.WriteFile(f1, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}

	p := NewPipeline(
		WithMiddleware(NewItemMiddleware("auto-tagger", func(_ context.Context, it *ParsedItem) error {
			it.Meta.Tags = append(it.Meta.Tags, "kind:"+it.MediaKind)
			if it.Meta.Extra == nil {
				it.Meta.Extra = map[string]any{}
			}
			it.Meta.Extra["parsedBy"] = "auto-tagger"
			return nil
		})),
	)

	dest := PagesDestination("PRIMARY_1").WithTags("pages")
	out, err := p.Parse(context.Background(), Input{
		URIs:            []string{nestedDir},
		InternalItemIDs: []string{"INTERNAL_2"},
		Destination:     &dest,
	})
	if err != nil {
		t.Fatalf("Parse pages drop: %v", err)
	}
	if len(out.Folders) != 0 {
		t.Fatalf("PagesDestination should flatten Folders, got %+v", out.Folders)
	}
	if len(out.Items) != 1 {
		t.Fatalf("Items = %+v, want 1", out.Items)
	}
	if out.Items[0].Meta.VariantParentID != "PRIMARY_1" {
		t.Fatalf("VariantParentID = %q, want PRIMARY_1", out.Items[0].Meta.VariantParentID)
	}
	if !slices.Equal(out.Items[0].Meta.Tags, []string{"kind:image", "pages"}) {
		t.Fatalf("Tags = %v, want [kind:image pages]", out.Items[0].Meta.Tags)
	}
	if out.Items[0].Meta.Extra["parsedBy"] != "auto-tagger" {
		t.Fatalf("Extra = %+v", out.Items[0].Meta.Extra)
	}
	if !slices.Equal(out.InternalIDs, []string{"INTERNAL_2"}) {
		t.Fatalf("InternalIDs = %v", out.InternalIDs)
	}
}

func TestOutputTrashAndRejectDestinations(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "a.png")
	if err := os.WriteFile(f, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}

	p := NewPipeline()
	trashDest := TrashDestination()
	outTrash, err := p.Parse(context.Background(), Input{
		URIs:            []string{f},
		InternalItemIDs: []string{"ITEM_A"},
		Destination:     &trashDest,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(outTrash.InternalIDs, []string{"ITEM_A"}) {
		t.Fatalf("trash InternalIDs = %v", outTrash.InternalIDs)
	}
	if len(outTrash.Items) != 0 {
		t.Fatalf("trash should drop external items, got %+v", outTrash.Items)
	}

	rejectDest := RejectDestination()
	outReject, err := p.Parse(context.Background(), Input{
		URIs:            []string{f},
		InternalItemIDs: []string{"ITEM_A"},
		Destination:     &rejectDest,
	})
	if err != nil {
		t.Fatal(err)
	}
	if outReject.HasWork() {
		t.Fatalf("reject destination should leave no work: %+v", outReject)
	}
}

func TestNormalizeURLsPreservesProxyAndDataURI(t *testing.T) {
	proxyURL := "http://proxy.example.com/fetch/https://cdn.example.com/photo.jpg"
	dataURI := "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="

	urls, paths, skipped := SplitDroppedURIs([]string{proxyURL, dataURI})
	if len(paths) != 0 || len(skipped) != 0 {
		t.Fatalf("unexpected paths=%v skipped=%+v", paths, skipped)
	}
	if !slices.Equal(urls, []string{proxyURL, dataURI}) {
		t.Fatalf("SplitDroppedURIs urls = %v", urls)
	}

	norm := NormalizeURLs([]string{proxyURL, dataURI})
	if !slices.Equal(norm, []string{proxyURL, dataURI}) {
		t.Fatalf("NormalizeURLs = %v, want [%s %s]", norm, proxyURL, dataURI)
	}

	if !LooksLikeMediaURL("https://pbs.twimg.com/media/ABC123?format=jpg&name=large") {
		t.Fatal("expected query format=jpg URL to look like media URL")
	}
	if !LooksLikeMediaURL(dataURI) {
		t.Fatal("expected data:image URI to look like media URL")
	}
}

func TestPipelineExtractsWeblocAndHTMLDataURI(t *testing.T) {
	dir := t.TempDir()
	webloc := filepath.Join(dir, "pic.webloc")
	plist := `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>URL</key><string>https://cdn.example.com/shot.webp</string></dict></plist>`
	if err := os.WriteFile(webloc, []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}

	p := NewPipeline()
	out, err := p.Parse(context.Background(), Input{URIs: []string{webloc}})
	if err != nil {
		t.Fatalf("Parse webloc: %v", err)
	}
	if len(out.Items) != 1 || out.Items[0].Kind != KindURL || out.Items[0].URL != "https://cdn.example.com/shot.webp" {
		t.Fatalf("webloc Items = %+v, want KindURL https://cdn.example.com/shot.webp", out.Items)
	}

	dataURI := "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
	htmlOut, err := p.Parse(context.Background(), Input{
		HTML: []byte(`<img src="` + dataURI + `">`),
	})
	if err != nil {
		t.Fatalf("Parse html data URI: %v", err)
	}
	if len(htmlOut.Items) != 1 || htmlOut.Items[0].Kind != KindURL || htmlOut.Items[0].URL != dataURI {
		t.Fatalf("html data URI Items = %+v", htmlOut.Items)
	}
}

func TestPipelineEmitsProgressForPluginResolution(t *testing.T) {
	var events []ProgressEvent
	resolver := stubURLResolver{
		matchFn: func(u string) bool { return u == "https://art.example.com/post/7" },
		resolveFn: func(context.Context, string) (*URLResolution, string, error) {
			return &URLResolution{
				Items: []URLResolveItem{
					{URL: "https://cdn.example.com/1.png"},
					{URL: "https://cdn.example.com/2.png"},
				},
			}, "example.plugin", nil
		},
	}

	p := NewPipeline(
		WithURLResolver(resolver),
		WithProgress(func(ev ProgressEvent) { events = append(events, ev) }),
	)
	out, err := p.Parse(context.Background(), Input{
		URIs: []string{"https://art.example.com/post/7"},
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(out.Items) != 2 {
		t.Fatalf("Items = %d, want 2", len(out.Items))
	}
	if len(events) == 0 || events[0].Stage != "resolving" || events[0].Detail != "art.example.com" {
		t.Fatalf("progress events = %+v, want resolving event for art.example.com", events)
	}
}
