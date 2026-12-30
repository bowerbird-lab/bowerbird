package core

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func createTestPNGFile(t *testing.T, dir, name string, c color.RGBA) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, buf.Bytes(), 0644); err != nil {
		t.Fatalf("write png: %v", err)
	}
	return p
}

func setupCrossLibraryTestEnv(t *testing.T) (*LibraryManager, *LibraryInfo, *LibraryInfo, *LibraryInfo) {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", filepath.Join(tmp, "userdata"))
	t.Setenv("BOWERBIRD_API_PORT", "0")

	root := NewLibraryManager()
	t.Cleanup(func() {
		if root.mobileServer != nil {
			_ = root.mobileServer.Stop()
		}
		if root.assetServer != nil {
			_ = root.assetServer.Stop()
		}
		if root.Pool() != nil {
			root.Pool().CloseAll()
		}
	})

	libA, err := root.CreateLibrary(tmp, "LibA")
	if err != nil {
		t.Fatalf("create LibA: %v", err)
	}
	libB, err := root.CreateLibrary(tmp, "LibB")
	if err != nil {
		t.Fatalf("create LibB: %v", err)
	}
	libC, err := root.CreateLibrary(tmp, "LibC")
	if err != nil {
		t.Fatalf("create LibC: %v", err)
	}
	if _, err := root.OpenLibrary(libA.Path); err != nil {
		t.Fatalf("reopen LibA: %v", err)
	}
	root.Pool().RegisterInitial(root)
	return root, libA, libB, libC
}

func TestCrossLibraryCopyAndMoveToTrash(t *testing.T) {
	root, libA, libB, _ := setupCrossLibraryTestEnv(t)
	srcImg := createTestPNGFile(t, t.TempDir(), "hero.png", color.RGBA{R: 220, G: 40, B: 40, A: 255})

	importedList, err := root.ImportFiles([]string{srcImg})
	if err != nil || len(importedList) != 1 {
		t.Fatalf("import file: %v", err)
	}
	imported := &importedList[0]
	if err := root.AddTagToItem(imported.ID, "concept"); err != nil {
		t.Fatalf("add tag: %v", err)
	}
	if _, err := root.UpdateItemDetails(imported.ID, "hero note", "https://example.com", 4, "red square"); err != nil {
		t.Fatalf("update details: %v", err)
	}

	copyRes, err := root.TransferItemsBetweenLibraries(CrossLibraryTransferRequest{
		SourceLibraryPath: libA.Path,
		TargetLibraryPath: libB.Path,
		ItemIDs:           []string{imported.ID},
		Action:            CrossLibraryActionCopy,
	})
	if err != nil {
		t.Fatalf("copy transfer: %v", err)
	}
	if copyRes.Transferred != 1 || copyRes.Failed != 0 {
		t.Fatalf("unexpected copy result: %+v", copyRes)
	}
	copiedID := copyRes.Items[0].TargetItemID

	mgrB, err := root.Pool().Acquire(libB.Path)
	if err != nil {
		t.Fatalf("acquire LibB: %v", err)
	}
	defer root.Pool().Release(mgrB)

	copiedItem, err := mgrB.GetItem(copiedID)
	if err != nil {
		t.Fatalf("get copied item: %v", err)
	}
	if copiedItem.IsLinked {
		t.Fatalf("copied item must not be linked")
	}
	if copiedItem.Note != "hero note" || copiedItem.Rating != 4 || !slices.Contains(copiedItem.Tags, "concept") {
		t.Fatalf("copied metadata mismatch: %+v", copiedItem)
	}
	if _, err := os.Stat(copiedItem.FilePath); err != nil {
		t.Fatalf("copied file missing on disk: %v", err)
	}

	moveRes, err := root.TransferItemsBetweenLibraries(CrossLibraryTransferRequest{
		SourceLibraryPath: libA.Path,
		TargetLibraryPath: libB.Path,
		ItemIDs:           []string{imported.ID},
		Action:            CrossLibraryActionMove,
	})
	if err != nil {
		t.Fatalf("move transfer: %v", err)
	}
	if moveRes.Transferred != 1 || moveRes.Failed != 0 {
		t.Fatalf("unexpected move result: %+v", moveRes)
	}

	srcAfterMove, err := root.GetItem(imported.ID)
	if err != nil {
		t.Fatalf("get source item after move: %v", err)
	}
	if !srcAfterMove.InTrash {
		t.Fatalf("expected source item to be moved to trash by default")
	}
}

func TestCrossLibraryDatabaseLinkAndSafeDelete(t *testing.T) {
	root, libA, libB, libC := setupCrossLibraryTestEnv(t)
	srcImg := createTestPNGFile(t, t.TempDir(), "linked.png", color.RGBA{R: 30, G: 120, B: 220, A: 255})

	importedList, err := root.ImportFiles([]string{srcImg})
	if err != nil || len(importedList) != 1 {
		t.Fatalf("import file: %v", err)
	}
	imported := &importedList[0]

	linkRes, err := root.TransferItemsBetweenLibraries(CrossLibraryTransferRequest{
		SourceLibraryPath: libA.Path,
		TargetLibraryPath: libB.Path,
		ItemIDs:           []string{imported.ID},
		Action:            CrossLibraryActionLink,
		LinkSyncMode:      LinkSyncModeBidirectional,
	})
	if err != nil {
		t.Fatalf("link transfer: %v", err)
	}
	if linkRes.Transferred != 1 || linkRes.Skipped != 0 {
		t.Fatalf("unexpected link result: %+v", linkRes)
	}
	linkedID := linkRes.Items[0].TargetItemID

	dupRes, err := root.TransferItemsBetweenLibraries(CrossLibraryTransferRequest{
		SourceLibraryPath: libA.Path,
		TargetLibraryPath: libB.Path,
		ItemIDs:           []string{imported.ID},
		Action:            CrossLibraryActionLink,
	})
	if err != nil {
		t.Fatalf("duplicate link transfer: %v", err)
	}
	if dupRes.Skipped != 1 || dupRes.Transferred != 0 {
		t.Fatalf("expected duplicate link to be skipped, got %+v", dupRes)
	}

	mgrB, err := root.Pool().Acquire(libB.Path)
	if err != nil {
		t.Fatalf("acquire LibB: %v", err)
	}
	defer root.Pool().Release(mgrB)

	linkedItem, err := mgrB.GetItem(linkedID)
	if err != nil {
		t.Fatalf("get linked item: %v", err)
	}
	if !linkedItem.IsLinked || linkedItem.LinkType != LinkTypeLibrary {
		t.Fatalf("expected linked item flags, got %+v", linkedItem)
	}
	if linkedItem.SourceLibraryID != libA.ID || linkedItem.SourceItemID != imported.ID {
		t.Fatalf("unexpected link source pointer: %+v", linkedItem)
	}
	if linkedItem.LinkStatus != LinkStatusOK {
		t.Fatalf("expected LinkStatusOK, got %q", linkedItem.LinkStatus)
	}
	if _, err := os.Stat(filepath.Join(libB.Path, "items", linkedID)); !os.IsNotExist(err) {
		t.Fatalf("database-driven link must not create local item directory")
	}
	if linkedItem.FilePath != imported.FilePath {
		t.Fatalf("expected linked FilePath %q, got %q", imported.FilePath, linkedItem.FilePath)
	}

	resp, err := http.Get(linkedItem.OriginalURL)
	if err != nil {
		t.Fatalf("fetch linked asset via AssetServer: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 from AssetServer for linked item, got %d", resp.StatusCode)
	}

	chainRes, err := root.TransferItemsBetweenLibraries(CrossLibraryTransferRequest{
		SourceLibraryPath: libB.Path,
		TargetLibraryPath: libC.Path,
		ItemIDs:           []string{linkedID},
		Action:            CrossLibraryActionLink,
	})
	if err != nil {
		t.Fatalf("chained link transfer: %v", err)
	}
	mgrC, err := root.Pool().Acquire(libC.Path)
	if err != nil {
		t.Fatalf("acquire LibC: %v", err)
	}
	defer root.Pool().Release(mgrC)
	chainedItem, err := mgrC.GetItem(chainRes.Items[0].TargetItemID)
	if err != nil {
		t.Fatalf("get chained item: %v", err)
	}
	if chainedItem.SourceLibraryID != libA.ID || chainedItem.SourceItemID != imported.ID {
		t.Fatalf("chained link must canonicalize to original library A, got %+v", chainedItem)
	}

	if err := mgrB.DeleteItem(linkedID); err != nil {
		t.Fatalf("delete linked item: %v", err)
	}
	if _, err := os.Stat(imported.FilePath); err != nil {
		t.Fatalf("deleting linked item must never delete source physical file: %v", err)
	}
}

func TestCrossLibraryBidirectionalSyncAndMaterialize(t *testing.T) {
	root, libA, libB, libC := setupCrossLibraryTestEnv(t)
	srcImg := createTestPNGFile(t, t.TempDir(), "sync.png", color.RGBA{R: 40, G: 200, B: 90, A: 255})

	importedList, err := root.ImportFiles([]string{srcImg})
	if err != nil || len(importedList) != 1 {
		t.Fatalf("import file: %v", err)
	}
	imported := &importedList[0]

	mgrB, err := root.Pool().Acquire(libB.Path)
	if err != nil {
		t.Fatalf("acquire LibB: %v", err)
	}
	defer root.Pool().Release(mgrB)

	linkRes, err := root.TransferItemsBetweenLibraries(CrossLibraryTransferRequest{
		SourceLibraryPath: libA.Path,
		TargetLibraryPath: libB.Path,
		ItemIDs:           []string{imported.ID},
		Action:            CrossLibraryActionLink,
		LinkSyncMode:      LinkSyncModeBidirectional,
	})
	if err != nil {
		t.Fatalf("link transfer: %v", err)
	}
	linkedID := linkRes.Items[0].TargetItemID

	if _, err := mgrB.UpdateItemDetails(linkedID, "edited in B", "https://b.test", 5, "prompt B"); err != nil {
		t.Fatalf("update linked details in B: %v", err)
	}
	srcAfterBEdit, err := root.GetItem(imported.ID)
	if err != nil {
		t.Fatalf("get source item: %v", err)
	}
	if srcAfterBEdit.Note != "edited in B" || srcAfterBEdit.Rating != 5 {
		t.Fatalf("expected bidirectional sync B->A, got %+v", srcAfterBEdit)
	}

	if err := root.AddTagToItem(imported.ID, "fromA"); err != nil {
		t.Fatalf("add tag in A: %v", err)
	}
	linkedAfterAEdit, err := mgrB.GetItem(linkedID)
	if err != nil {
		t.Fatalf("get linked item in B: %v", err)
	}
	if !slices.Contains(linkedAfterAEdit.Tags, "fromA") {
		t.Fatalf("expected bidirectional sync A->B for tags, got %+v", linkedAfterAEdit.Tags)
	}

	if _, err := mgrB.SetItemLinkSyncMode(linkedID, LinkSyncModeLocal); err != nil {
		t.Fatalf("switch to local sync mode: %v", err)
	}
	if _, err := mgrB.UpdateItemDetails(linkedID, "local only note", "", 2, ""); err != nil {
		t.Fatalf("update local link details: %v", err)
	}
	srcAfterLocalEdit, err := root.GetItem(imported.ID)
	if err != nil {
		t.Fatalf("get source item after local edit: %v", err)
	}
	if srcAfterLocalEdit.Note != "edited in B" {
		t.Fatalf("local mode edit must not overwrite source note, got %q", srcAfterLocalEdit.Note)
	}

	mgrC, err := root.Pool().Acquire(libC.Path)
	if err != nil {
		t.Fatalf("acquire LibC: %v", err)
	}
	defer root.Pool().Release(mgrC)

	moveRes, err := root.TransferItemsBetweenLibraries(CrossLibraryTransferRequest{
		SourceLibraryPath: libA.Path,
		TargetLibraryPath: libC.Path,
		ItemIDs:           []string{imported.ID},
		Action:            CrossLibraryActionMove,
	})
	if err != nil {
		t.Fatalf("move A->C: %v", err)
	}
	movedIDInC := moveRes.Items[0].TargetItemID

	repointedInB, err := mgrB.GetItem(linkedID)
	if err != nil {
		t.Fatalf("get repointed link in B: %v", err)
	}
	if repointedInB.SourceLibraryID != libC.ID || repointedInB.SourceItemID != movedIDInC || repointedInB.LinkStatus != LinkStatusOK {
		t.Fatalf("expected link in B to repoint to LibC, got %+v", repointedInB)
	}

	materialized, err := mgrB.MaterializeLinkedItem(linkedID)
	if err != nil {
		t.Fatalf("materialize link: %v", err)
	}
	if materialized.IsLinked || materialized.LinkType != "" {
		t.Fatalf("materialized item must no longer be linked: %+v", materialized)
	}
	if _, err := os.Stat(filepath.Join(libB.Path, "items", linkedID, materialized.Filename)); err != nil {
		t.Fatalf("materialized physical file missing: %v", err)
	}
}

func TestCrossLibrarySettingsPersistence(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("BOWERBIRD_USER_DATA_DIR", filepath.Join(tmp, "userdata"))

	store, err := NewUserDataStore()
	if err != nil {
		t.Fatalf("new user data store: %v", err)
	}
	def := store.GetCrossLibrarySettings()
	if def.DefaultLinkSync != LinkSyncModeBidirectional || def.MoveSourceBehavior != MoveSourceBehaviorTrash {
		t.Fatalf("unexpected defaults: %+v", def)
	}

	prompt := false
	err = store.SetCrossLibrarySettings(CrossLibrarySettings{
		DefaultAction:      CrossLibraryActionLink,
		DefaultLinkSync:    LinkSyncModeLocal,
		MoveSourceBehavior: MoveSourceBehaviorDelete,
		AlwaysPrompt:       &prompt,
	})
	if err != nil {
		t.Fatalf("save settings: %v", err)
	}

	reloaded, err := NewUserDataStore()
	if err != nil {
		t.Fatalf("reload user data store: %v", err)
	}
	got := reloaded.GetCrossLibrarySettings()
	if got.DefaultAction != CrossLibraryActionLink || got.DefaultLinkSync != LinkSyncModeLocal || got.MoveSourceBehavior != MoveSourceBehaviorDelete || got.AlwaysPrompt == nil || *got.AlwaysPrompt {
		t.Fatalf("unexpected reloaded settings: %+v", got)
	}
}

func TestCrossLibraryScanRepairAndRemoveBrokenLinks(t *testing.T) {
	root, libA, libB, libC := setupCrossLibraryTestEnv(t)
	srcImg := createTestPNGFile(t, t.TempDir(), "repair.png", color.RGBA{R: 120, G: 60, B: 210, A: 255})

	importedList, err := root.ImportFiles([]string{srcImg})
	if err != nil || len(importedList) != 1 {
		t.Fatalf("import file: %v", err)
	}
	imported := &importedList[0]

	if _, err := root.TransferItemsBetweenLibraries(CrossLibraryTransferRequest{
		SourceLibraryPath: libA.Path,
		TargetLibraryPath: libC.Path,
		ItemIDs:           []string{imported.ID},
		Action:            CrossLibraryActionCopy,
	}); err != nil {
		t.Fatalf("copy A->C: %v", err)
	}

	linkRes, err := root.TransferItemsBetweenLibraries(CrossLibraryTransferRequest{
		SourceLibraryPath: libA.Path,
		TargetLibraryPath: libB.Path,
		ItemIDs:           []string{imported.ID},
		Action:            CrossLibraryActionLink,
	})
	if err != nil || linkRes.Transferred != 1 {
		t.Fatalf("link A->B: %+v err=%v", linkRes, err)
	}
	linkedID := linkRes.Items[0].TargetItemID

	if err := root.DeleteItem(imported.ID); err != nil {
		t.Fatalf("delete item in A: %v", err)
	}

	mgrB, err := root.Pool().Acquire(libB.Path)
	if err != nil {
		t.Fatalf("acquire LibB: %v", err)
	}
	defer root.Pool().Release(mgrB)

	scan1, err := mgrB.ScanCrossLibraryLinks()
	if err != nil {
		t.Fatalf("scan broken links: %v", err)
	}
	if scan1.TotalLinks != 1 || scan1.Broken != 1 || scan1.Healthy != 0 {
		t.Fatalf("expected 1 broken link, got %+v", scan1)
	}

	repairRes, err := mgrB.RepairCrossLibraryLinks(nil, []string{libC.Path})
	if err != nil {
		t.Fatalf("repair links: %v", err)
	}
	if repairRes.Repaired != 1 || repairRes.Unresolved != 0 {
		t.Fatalf("expected link repaired via content hash in LibC, got %+v", repairRes)
	}
	repairedItem, err := mgrB.GetItem(linkedID)
	if err != nil || repairedItem.SourceLibraryID != libC.ID || repairedItem.LinkStatus != LinkStatusOK {
		t.Fatalf("unexpected repaired item: %+v err=%v", repairedItem, err)
	}

	mgrC, err := root.Pool().Acquire(libC.Path)
	if err != nil {
		t.Fatalf("acquire LibC: %v", err)
	}
	defer root.Pool().Release(mgrC)
	if err := mgrC.DeleteItem(repairedItem.SourceItemID); err != nil {
		t.Fatalf("delete item in C: %v", err)
	}

	removed, err := mgrB.RemoveBrokenLibraryLinks(nil)
	if err != nil || removed != 1 {
		t.Fatalf("expected 1 broken link removed, got removed=%d err=%v", removed, err)
	}
	scanAfter, err := mgrB.ScanCrossLibraryLinks()
	if err != nil || scanAfter.TotalLinks != 0 {
		t.Fatalf("expected 0 links after removal, got %+v err=%v", scanAfter, err)
	}
}
