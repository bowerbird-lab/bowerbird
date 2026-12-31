package nsapp

import (
	"image/color"
	"testing"
	"time"

	"bowerbird/core"
	appui "bowerbird/pkg/ui"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestWorkspace_CrossLibraryDropModalLinkAndMaterialize(t *testing.T) {
	mgr, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()

	srcLib, err := svc.CreateLibrary(libParent, "SourceLib")
	if err != nil {
		t.Fatalf("CreateLibrary SourceLib: %v", err)
	}
	imgPath := writeTestPNG(t, t.TempDir(), "cross-asset.png", 32, 32, color.RGBA{R: 180, G: 90, B: 220, A: 255})
	imported, err := mgr.ImportFiles([]string{imgPath})
	if err != nil || len(imported) != 1 {
		t.Fatalf("ImportFiles: %v", err)
	}
	srcItemID := imported[0].ID

	dstLib, err := svc.CreateLibrary(libParent, "TargetLib")
	if err != nil {
		t.Fatalf("CreateLibrary TargetLib: %v", err)
	}
	if _, err := svc.OpenLibrary(dstLib.Path); err != nil {
		t.Fatalf("OpenLibrary TargetLib: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1200, 760))

	payload := appui.EncodeItemDragPayloadWithLibrary([]string{srcItemID}, srcLib.ID, srcLib.Path, srcLib.Name)
	app.DropValue("id:workspace-content", appui.DragTypeItems, payload)

	if ws.crossLibPending.Get() == nil {
		t.Fatalf("expected cross-library transfer modal to open after cross-library drop")
	}

	app.Press("id:cross-lib-action-link")
	app.Press("id:cross-lib-confirm")

	deadline := time.Now().Add(4 * time.Second)
	var linked core.Item
	for time.Now().Before(deadline) {
		app.Settle()
		items := ws.ItemsSnapshot()
		if len(items) == 1 && items[0].IsLinked {
			linked = items[0]
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !linked.IsLinked || linked.SourceLibraryID != srcLib.ID || linked.SourceItemID != srcItemID {
		t.Fatalf("expected linked item in TargetLib, got %+v", linked)
	}

	if !app.Exists("id:gallery-item-link-badge-" + linked.ID) {
		t.Fatalf("expected gallery link badge for linked item %s", linked.ID)
	}

	app.Press("id:gallery-item-" + linked.ID)
	app.Settle()

	if !app.Exists("id:inspector-cross-library-card") {
		t.Fatalf("expected inspector-cross-library-card for linked item")
	}

	app.Press("id:inspector-link-materialize")
	app.Settle()

	after, err := svc.GetItem(linked.ID)
	if err != nil || after == nil {
		t.Fatalf("GetItem after materialize: %v", err)
	}
	if after.IsLinked {
		t.Fatalf("expected item to be materialized into local copy, got %+v", after)
	}
}

func TestWorkspace_ContextMenuSendToLibraryAndBrokenLinksModal(t *testing.T) {
	mgr, svc, dataDir := setupIsolatedService(t)
	libParent := t.TempDir()

	srcLib, err := svc.CreateLibrary(libParent, "MenuSrcLib")
	if err != nil {
		t.Fatalf("CreateLibrary MenuSrcLib: %v", err)
	}
	imgPath := writeTestPNG(t, t.TempDir(), "menu-asset.png", 24, 24, color.RGBA{R: 50, G: 160, B: 220, A: 255})
	imported, err := mgr.ImportFiles([]string{imgPath})
	if err != nil || len(imported) != 1 {
		t.Fatalf("ImportFiles: %v", err)
	}
	dstLib, err := svc.CreateLibrary(libParent, "MenuDstLib")
	if err != nil {
		t.Fatalf("CreateLibrary MenuDstLib: %v", err)
	}
	if _, err := svc.OpenLibrary(srcLib.Path); err != nil {
		t.Fatalf("OpenLibrary MenuSrcLib: %v", err)
	}

	host := NewTestHost(svc, dataDir)
	core.AttachHost(svc, host)
	ws := NewWorkspace(host, svc)
	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1200, 760))

	tr := host.Translator()
	menu := itemContextMenu(ws, tr, imported[0])
	foundSend := false
	for _, m := range menu {
		if m.Label == tr.T("crossLibrary.sendToLibrary") && len(m.Items) > 0 {
			foundSend = true
			for _, sub := range m.Items {
				if sub.Label == dstLib.Name && sub.OnSelect != nil {
					app.Post(sub.OnSelect)
				}
			}
		}
	}
	app.Settle()
	if !foundSend {
		t.Fatalf("expected crossLibrary.sendToLibrary submenu in itemContextMenu")
	}
	if ws.crossLibPending.Get() == nil || ws.crossLibPending.Get().TargetLibraryPath != dstLib.Path {
		t.Fatalf("expected Send to Library action to open cross-library modal for %s, got %+v", dstLib.Path, ws.crossLibPending.Get())
	}

	app.Press("id:cross-lib-cancel")
	app.Post(func() { ws.OpenBrokenLinksModal() })
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		app.Settle()
		if ws.linkScanResult.Get() != nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !ws.brokenLinksOpen.Get() || ws.linkScanResult.Get() == nil || ws.linkScanResult.Get().Broken != 0 {
		t.Fatalf("expected broken links modal open with 0 broken links, got open=%v scan=%+v", ws.brokenLinksOpen.Get(), ws.linkScanResult.Get())
	}
}
