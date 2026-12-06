package nsapp

import (
	"context"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"bowerbird/core"
	"bowerbird/pkg/ingest"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestWorkspace_DropIntoOpenFolderAndSubfolders(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "FolderDropLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	parentFolder, err := svc.CreateFolder("Parent", "")
	if err != nil {
		t.Fatalf("CreateFolder Parent: %v", err)
	}
	subFolder, err := svc.CreateFolder("Child", parentFolder.ID)
	if err != nil {
		t.Fatalf("CreateFolder Child: %v", err)
	}

	ws.RegisterIngestMiddleware(ingest.NewItemMiddleware("test-tagger", func(_ context.Context, it *ingest.ParsedItem) error {
		it.Meta.Tags = append(it.Meta.Tags, "auto-parsed")
		return nil
	}))

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1100, 740))

	imgDir := t.TempDir()
	pInOpenFolder := writeTestPNG(t, imgDir, "in-open-folder.png", 24, 24, color.RGBA{220, 80, 60, 255})
	pInSidebar := writeTestPNG(t, imgDir, "in-sidebar.png", 24, 24, color.RGBA{60, 180, 90, 255})
	pInSubCard := writeTestPNG(t, imgDir, "in-subcard.png", 24, 24, color.RGBA{80, 120, 230, 255})
	pInTrash := writeTestPNG(t, imgDir, "ignored-trash.png", 24, 24, color.RGBA{90, 90, 90, 255})

	// 1. Enter Parent folder via sidebar and drop directly onto the main workspace content pane.
	app.Press("id:nav-folder-" + parentFolder.ID)
	app.DropFiles("id:workspace-content", "file://"+pInOpenFolder)

	items := ws.items.Get()
	if len(items) != 1 {
		t.Fatalf("open folder items after drop = %d, want 1", len(items))
	}
	full, err := svc.GetItem(items[0].ID)
	if err != nil || full == nil {
		t.Fatalf("GetItem(%s): %v", items[0].ID, err)
	}
	if !slices.Contains(full.Folders, parentFolder.ID) {
		t.Fatalf("dropped item folders = %v, want to include %s", full.Folders, parentFolder.ID)
	}
	if !slices.Contains(full.Tags, "auto-parsed") {
		t.Fatalf("dropped item tags = %v, want middleware tag auto-parsed", full.Tags)
	}

	// 2. Drop onto the subfolder card inside Parent's subfolder strip.
	app.DropFiles("id:subfolder-card-"+subFolder.ID, pInSubCard)
	app.Press("id:subfolder-card-" + subFolder.ID)
	subItems := ws.items.Get()
	if len(subItems) != 1 || subItems[0].Name != "in-subcard" {
		t.Fatalf("subfolder card drop items = %+v, want [in-subcard]", subItems)
	}

	// 3. Drop onto the Parent folder row in the sidebar.
	app.DropFiles("id:folder-"+parentFolder.ID, pInSidebar)
	app.Press("id:nav-folder-" + parentFolder.ID)
	parentItems := ws.items.Get()
	if len(parentItems) != 2 {
		t.Fatalf("parent folder items after sidebar drop = %d, want 2", len(parentItems))
	}

	// 4. Dropping external file while viewing Trash must be rejected cleanly.
	app.Press("id:nav-trash")
	app.DropFiles("id:workspace-content", pInTrash)
	app.Press("id:nav-all")
	allItems := ws.items.Get()
	if len(allItems) != 3 {
		t.Fatalf("all items = %d, want 3 (trash drop must not import)", len(allItems))
	}

	// 5. Dropping an internal item onto sidebar Trash moves it to Trash.
	ws.draggingItemIDs = []string{allItems[0].ID}
	app.DropFiles("id:nav-trash")
	if got := ws.trashCount.Get(); got != 1 {
		t.Fatalf("trashCount after dropping onto nav-trash = %d, want 1", got)
	}
}

func TestWorkspace_DropIntoPagesTargets(t *testing.T) {
	_, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()
	if _, err := svc.CreateLibrary(libParent, "PagesDropLab"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	imgDir := t.TempDir()
	p1 := writeTestPNG(t, imgDir, "cover.png", 32, 32, color.RGBA{200, 60, 60, 255})
	p2 := writeTestPNG(t, imgDir, "page2.png", 32, 32, color.RGBA{60, 200, 60, 255})
	p3 := writeTestPNG(t, imgDir, "page3.png", 32, 32, color.RGBA{60, 60, 200, 255})
	p4Dir := filepath.Join(imgDir, "MorePages")
	if err := os.MkdirAll(p4Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestPNG(t, p4Dir, "page4.png", 32, 32, color.RGBA{200, 200, 60, 255})

	imported, err := svc.ImportFiles([]string{p1})
	if err != nil || len(imported) != 1 {
		t.Fatalf("ImportFiles: %v", err)
	}
	primaryID := imported[0].ID

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1180, 760))
	app.Press("id:gallery-item-" + primaryID)
	app.Find("id:inspector-detail")

	// 1. Drop onto Inspector hero before any variants exist -> creates first variant page.
	app.DropFiles("id:inspector-hero", p2)
	_, variants, err := svc.GetVariantGroup(primaryID)
	if err != nil || len(variants) != 1 {
		t.Fatalf("after inspector-hero drop variants = %d, err=%v", len(variants), err)
	}

	// 2. Now inspector-pages-drop is visible -> drop onto it to add another page.
	app.Find("id:inspector-pages-drop")
	app.DropFiles("id:inspector-pages-drop", p3)
	_, variants, err = svc.GetVariantGroup(primaryID)
	if err != nil || len(variants) != 2 {
		t.Fatalf("after inspector-pages-drop variants = %d, err=%v", len(variants), err)
	}

	// 3. Open Preview (which opens preview-pages-panel) and drop a directory onto preview-pages-panel.
	app.Press("id:inspector-preview-btn")
	app.Find("id:preview-pages-panel")
	app.DropFiles("id:preview-pages-panel", p4Dir)

	_, variants, err = svc.GetVariantGroup(primaryID)
	if err != nil || len(variants) != 3 {
		t.Fatalf("after preview-pages-panel drop variants = %d, err=%v (want 3, dir flattened)", len(variants), err)
	}
}
