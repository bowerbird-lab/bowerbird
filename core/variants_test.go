package core

import (
	"context"
	"encoding/json"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"testing"
)

func TestItemVariantsLifecycle(t *testing.T) {
	tmp := t.TempDir()
	mgr := &LibraryManager{}
	if _, err := mgr.CreateLibrary(tmp, "VariantTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	defer mgr.CloseLibrary()

	origPath := filepath.Join(tmp, "original.png")
	if err := os.WriteFile(origPath, makeSolidPNG(t, 32, 24, color.RGBA{R: 180, G: 60, B: 60, A: 255}), 0o644); err != nil {
		t.Fatalf("write orig: %v", err)
	}
	mdPath := filepath.Join(tmp, "notes.md")
	if err := os.WriteFile(mdPath, []byte("# AI Prompt Notes\nMake it cinematic"), 0o644); err != nil {
		t.Fatalf("write md: %v", err)
	}
	binPath := filepath.Join(tmp, "gen-video.mp4")
	if err := os.WriteFile(binPath, []byte("fake-mp4-stream-data-123456"), 0o644); err != nil {
		t.Fatalf("write mp4: %v", err)
	}

	imported, err := mgr.ImportFiles([]string{origPath, mdPath, binPath})
	if err != nil || len(imported) != 3 {
		t.Fatalf("ImportFiles = %d, %v", len(imported), err)
	}
	origID := imported[0].ID
	mdID := imported[1].ID
	mp4ID := imported[2].ID

	parent, err := mgr.LinkVariants(origID, []string{mdID, mp4ID})
	if err != nil {
		t.Fatalf("LinkVariants: %v", err)
	}
	if len(parent.Variants) != 2 || parent.Variants[0] != mdID || parent.Variants[1] != mp4ID {
		t.Fatalf("parent.Variants = %v, want [%s %s]", parent.Variants, mdID, mp4ID)
	}

	metaBytes, err := os.ReadFile(filepath.Join(parent.ItemPath, itemMetadataName))
	if err != nil {
		t.Fatalf("read metadata.json: %v", err)
	}
	var meta ItemMetadata
	if err := json.Unmarshal(metaBytes, &meta); err != nil {
		t.Fatalf("unmarshal metadata.json: %v", err)
	}
	if len(meta.Variants) != 2 {
		t.Fatalf("metadata.json variants = %v, want 2", meta.Variants)
	}

	page, err := mgr.WorkspaceIndexContext(context.Background(), QuerySpec{}, "desc", nil, false, false)
	if err != nil {
		t.Fatalf("WorkspaceIndexContext: %v", err)
	}
	byID := map[string]Item{}
	for _, it := range page.Items {
		byID[it.ID] = it
	}
	if len(byID[origID].Variants) != 2 {
		t.Fatalf("workspace item variants = %v, want 2", byID[origID].Variants)
	}
	if byID[mdID].VariantOf != origID || byID[mp4ID].VariantOf != origID {
		t.Fatalf("workspace VariantOf = (%q, %q), want %q", byID[mdID].VariantOf, byID[mp4ID].VariantOf, origID)
	}

	p, vars, err := mgr.GetVariantGroup(mp4ID)
	if err != nil {
		t.Fatalf("GetVariantGroup: %v", err)
	}
	if p.ID != origID || len(vars) != 2 {
		t.Fatalf("GetVariantGroup = (%s, %d), want (%s, 2)", p.ID, len(vars), origID)
	}

	vBytesItem, err := mgr.SaveVariantFromBytes(origID, []byte("{\"step\":1}"), "params.json", ImportItemOptions{Prompt: "seed 42"})
	if err != nil {
		t.Fatalf("SaveVariantFromBytes: %v", err)
	}
	if vBytesItem.Extension != "json" || vBytesItem.VariantOf != origID {
		t.Fatalf("SaveVariantFromBytes = ext:%q variantOf:%q, want json / %s", vBytesItem.Extension, vBytesItem.VariantOf, origID)
	}

	newPrimary, err := mgr.SetPrimaryVariant(origID, mp4ID)
	if err != nil {
		t.Fatalf("SetPrimaryVariant: %v", err)
	}
	if newPrimary.ID != mp4ID || newPrimary.VariantOf != "" || len(newPrimary.Variants) != 3 {
		t.Fatalf("newPrimary = id:%s variantOf:%q variants:%v", newPrimary.ID, newPrimary.VariantOf, newPrimary.Variants)
	}
	oldPrimary, err := mgr.GetItem(origID)
	if err != nil || oldPrimary.VariantOf != mp4ID || len(oldPrimary.Variants) != 0 {
		t.Fatalf("oldPrimary after promote = variantOf:%q variants:%v err:%v", oldPrimary.VariantOf, oldPrimary.Variants, err)
	}

	afterUnlink, err := mgr.UnlinkVariant(mp4ID, mdID)
	if err != nil {
		t.Fatalf("UnlinkVariant: %v", err)
	}
	if len(afterUnlink.Variants) != 2 {
		t.Fatalf("afterUnlink.Variants = %v, want 2", afterUnlink.Variants)
	}
	unlinked, _ := mgr.GetItem(mdID)
	if unlinked.VariantOf != "" {
		t.Fatalf("unlinked.VariantOf = %q, want empty", unlinked.VariantOf)
	}

	if err := mgr.DeleteItem(vBytesItem.ID); err != nil {
		t.Fatalf("DeleteItem: %v", err)
	}
	afterDel, _ := mgr.GetItem(mp4ID)
	if len(afterDel.Variants) != 1 || afterDel.Variants[0] != origID {
		t.Fatalf("afterDel.Variants = %v, want [%s]", afterDel.Variants, origID)
	}
}

func TestAddVariantFromInternalItemFile(t *testing.T) {
	tmp := t.TempDir()
	mgr := &LibraryManager{}
	if _, err := mgr.CreateLibrary(tmp, "VariantInternalTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	defer mgr.CloseLibrary()

	p1 := filepath.Join(tmp, "one.png")
	p2 := filepath.Join(tmp, "two.png")
	if err := os.WriteFile(p1, makeSolidPNG(t, 16, 16, color.RGBA{R: 200, G: 20, B: 20, A: 255}), 0o644); err != nil {
		t.Fatalf("write p1: %v", err)
	}
	if err := os.WriteFile(p2, makeSolidPNG(t, 16, 16, color.RGBA{R: 20, G: 20, B: 200, A: 255}), 0o644); err != nil {
		t.Fatalf("write p2: %v", err)
	}

	imported, err := mgr.ImportFiles([]string{p1, p2})
	if err != nil || len(imported) != 2 {
		t.Fatalf("ImportFiles = %d, %v", len(imported), err)
	}
	target := imported[0]
	dragged := imported[1]

	linked, err := mgr.AddVariantFromFile(target.ID, dragged.FilePath)
	if err != nil {
		t.Fatalf("AddVariantFromFile on internal item path: %v", err)
	}
	if linked == nil || linked.ID != dragged.ID || linked.VariantOf != target.ID {
		t.Fatalf("linked = %+v, want ID=%s VariantOf=%s", linked, dragged.ID, target.ID)
	}

	parent, err := mgr.GetItem(target.ID)
	if err != nil {
		t.Fatalf("GetItem(target): %v", err)
	}
	if len(parent.Variants) != 1 || parent.Variants[0] != dragged.ID {
		t.Fatalf("parent.Variants = %v, want [%s]", parent.Variants, dragged.ID)
	}
}

func TestNaturalLess(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"1", "2", true},
		{"2", "10", true},
		{"10", "2", false},
		{"page1.png", "page2.png", true},
		{"page2.png", "page10.png", true},
		{"page10.png", "page2.png", false},
		{"第1页", "第2页", true},
		{"第2页", "第10页", true},
		{"第10页", "第2页", false},
		{"01.jpg", "2.jpg", true},
		{"fileA", "fileb", true},
		{"fileB", "fileA", false},
		{"same", "same", false},
	}
	for _, tc := range cases {
		if got := NaturalLess(tc.a, tc.b); got != tc.want {
			t.Errorf("NaturalLess(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestReorderVariants(t *testing.T) {
	tmp := t.TempDir()
	mgr := &LibraryManager{}
	if _, err := mgr.CreateLibrary(tmp, "ReorderTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	defer mgr.CloseLibrary()

	paths := make([]string, 4)
	for i := 1; i <= 4; i++ {
		p := filepath.Join(tmp, fmt.Sprintf("page%d.png", i))
		if err := os.WriteFile(p, makeSolidPNG(t, 10, 10, color.RGBA{R: uint8(i * 40), A: 255}), 0o644); err != nil {
			t.Fatalf("write p%d: %v", i, err)
		}
		paths[i-1] = p
	}

	imported, err := mgr.ImportFiles(paths)
	if err != nil || len(imported) != 4 {
		t.Fatalf("ImportFiles: %v", err)
	}

	p1 := imported[0].ID
	p2 := imported[1].ID
	p3 := imported[2].ID
	p4 := imported[3].ID

	root, err := mgr.LinkVariants(p1, []string{p2, p3, p4})
	if err != nil {
		t.Fatalf("LinkVariants: %v", err)
	}
	if len(root.Variants) != 3 {
		t.Fatalf("initial root.Variants = %v, want 3 items", root.Variants)
	}

	reordered, err := mgr.ReorderVariants(p1, []string{p1, p4, p2, p3})
	if err != nil {
		t.Fatalf("ReorderVariants: %v", err)
	}
	if reordered.ID != p1 {
		t.Fatalf("reordered.ID = %s, want %s", reordered.ID, p1)
	}
	if len(reordered.Variants) != 3 || reordered.Variants[0] != p4 || reordered.Variants[1] != p2 || reordered.Variants[2] != p3 {
		t.Fatalf("reordered.Variants = %v, want [%s, %s, %s]", reordered.Variants, p4, p2, p3)
	}

	newRoot, err := mgr.ReorderVariants(p2, []string{p3, p1, p4, p2})
	if err != nil {
		t.Fatalf("ReorderVariants with new primary: %v", err)
	}
	if newRoot.ID != p3 || newRoot.VariantOf != "" {
		t.Fatalf("newRoot = id:%s variantOf:%q, want %s / empty", newRoot.ID, newRoot.VariantOf, p3)
	}
	if len(newRoot.Variants) != 3 || newRoot.Variants[0] != p1 || newRoot.Variants[1] != p4 || newRoot.Variants[2] != p2 {
		t.Fatalf("newRoot.Variants = %v, want [%s, %s, %s]", newRoot.Variants, p1, p4, p2)
	}

	oldP1, _ := mgr.GetItem(p1)
	if oldP1.VariantOf != p3 || len(oldP1.Variants) != 0 {
		t.Fatalf("oldP1: variantOf=%s variants=%v", oldP1.VariantOf, oldP1.Variants)
	}

	omitted, err := mgr.ReorderVariants(p3, []string{p4, p3})
	if err != nil {
		t.Fatalf("ReorderVariants with omitted: %v", err)
	}
	if omitted.ID != p4 {
		t.Fatalf("omitted.ID = %s, want %s", omitted.ID, p4)
	}
	if len(omitted.Variants) != 3 || omitted.Variants[0] != p3 || omitted.Variants[1] != p1 || omitted.Variants[2] != p2 {
		t.Fatalf("omitted.Variants = %v, want [%s, %s, %s]", omitted.Variants, p3, p1, p2)
	}
}

func TestVariantFolderSync(t *testing.T) {
	tmp := t.TempDir()
	mgr := &LibraryManager{}
	if _, err := mgr.CreateLibrary(tmp, "VariantFolderSync"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	defer mgr.CloseLibrary()

	f1, err := mgr.CreateFolder("FolderA", "")
	if err != nil {
		t.Fatalf("CreateFolder A: %v", err)
	}
	f2, err := mgr.CreateFolder("FolderB", "")
	if err != nil {
		t.Fatalf("CreateFolder B: %v", err)
	}

	p1 := filepath.Join(tmp, "a.png")
	p2 := filepath.Join(tmp, "b.png")
	p3 := filepath.Join(tmp, "c.png")
	for _, p := range []string{p1, p2, p3} {
		if err := os.WriteFile(p, makeSolidPNG(t, 16, 16, color.RGBA{R: 100, G: 120, B: 140, A: 255}), 0o644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
	}

	items, err := mgr.ImportFiles([]string{p1, p2})
	if err != nil || len(items) != 2 {
		t.Fatalf("ImportFiles: %v", err)
	}
	primary, page := items[0].ID, items[1].ID

	if err := mgr.AddItemToFolder(primary, f1.ID); err != nil {
		t.Fatalf("AddItemToFolder: %v", err)
	}
	if _, err := mgr.LinkVariants(primary, []string{page}); err != nil {
		t.Fatalf("LinkVariants: %v", err)
	}
	gotPage, _ := mgr.GetItem(page)
	if len(gotPage.Folders) != 1 || gotPage.Folders[0] != f1.ID {
		t.Fatalf("page folders after LinkVariants = %v, want [%s]", gotPage.Folders, f1.ID)
	}

	if err := mgr.MoveItemToFolder(primary, f1.ID, f2.ID); err != nil {
		t.Fatalf("MoveItemToFolder: %v", err)
	}
	gotPrimary, _ := mgr.GetItem(primary)
	gotPage, _ = mgr.GetItem(page)
	if len(gotPrimary.Folders) != 1 || gotPrimary.Folders[0] != f2.ID {
		t.Fatalf("primary folders after move = %v, want [%s]", gotPrimary.Folders, f2.ID)
	}
	if len(gotPage.Folders) != 1 || gotPage.Folders[0] != f2.ID {
		t.Fatalf("page folders after move = %v, want [%s]", gotPage.Folders, f2.ID)
	}

	added, err := mgr.AddVariantFromFile(primary, p3)
	if err != nil {
		t.Fatalf("AddVariantFromFile: %v", err)
	}
	if len(added.Folders) != 1 || added.Folders[0] != f2.ID {
		t.Fatalf("added page folders = %v, want [%s]", added.Folders, f2.ID)
	}
}

func TestVariantTrashExcludesFromCountsAndRestores(t *testing.T) {
	tmp := t.TempDir()
	mgr := &LibraryManager{}
	if _, err := mgr.CreateLibrary(tmp, "VariantTrashTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	defer mgr.CloseLibrary()

	p1 := filepath.Join(tmp, "p1.png")
	p2 := filepath.Join(tmp, "p2.png")
	p3 := filepath.Join(tmp, "p3.png")
	for i, p := range []string{p1, p2, p3} {
		if err := os.WriteFile(p, makeSolidPNG(t, 16, 16, color.RGBA{R: uint8(60 + i*50), G: 80, B: 120, A: 255}), 0o644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
	}

	imported, err := mgr.ImportFiles([]string{p1, p2, p3})
	if err != nil || len(imported) != 3 {
		t.Fatalf("ImportFiles = %d, %v", len(imported), err)
	}
	aID, bID, cID := imported[0].ID, imported[1].ID, imported[2].ID

	if _, err := mgr.LinkVariants(aID, []string{bID, cID}); err != nil {
		t.Fatalf("LinkVariants: %v", err)
	}

	indexByID := func(trash bool) map[string]Item {
		t.Helper()
		page, err := mgr.WorkspaceIndexContext(context.Background(), QuerySpec{}, "desc", nil, false, trash)
		if err != nil {
			t.Fatalf("WorkspaceIndexContext(trash=%v): %v", trash, err)
		}
		m := make(map[string]Item, len(page.Items))
		for _, it := range page.Items {
			m[it.ID] = it
		}
		return m
	}

	queryByID := func() map[string]Item {
		t.Helper()
		page, err := mgr.QueryPage(QuerySpec{}, "desc", 0, 100, nil, false)
		if err != nil {
			t.Fatalf("QueryPage: %v", err)
		}
		m := make(map[string]Item, len(page.Items))
		for _, it := range page.Items {
			m[it.ID] = it
		}
		return m
	}

	cardsByID := func(ids ...string) map[string]Item {
		t.Helper()
		items, err := mgr.WorkspaceItems(ids)
		if err != nil {
			t.Fatalf("WorkspaceItems: %v", err)
		}
		m := make(map[string]Item, len(items))
		for _, it := range items {
			m[it.ID] = it
		}
		return m
	}

	assertVariants := func(label string, it Item, wantVariants []string, wantOf string) {
		t.Helper()
		if it.VariantOf != wantOf {
			t.Fatalf("%s: VariantOf = %q, want %q", label, it.VariantOf, wantOf)
		}
		if len(it.Variants) != len(wantVariants) {
			t.Fatalf("%s: Variants = %v, want %v", label, it.Variants, wantVariants)
		}
		for i := range wantVariants {
			if it.Variants[i] != wantVariants[i] {
				t.Fatalf("%s: Variants = %v, want %v", label, it.Variants, wantVariants)
			}
		}
	}

	active := indexByID(false)
	assertVariants("initial active index A", active[aID], []string{bID, cID}, "")
	assertVariants("initial active index B", active[bID], nil, aID)
	assertVariants("initial active index C", active[cID], nil, aID)

	if err := mgr.MoveToTrash(cID); err != nil {
		t.Fatalf("MoveToTrash C: %v", err)
	}
	assertVariants("after trash C index A", indexByID(false)[aID], []string{bID}, "")
	assertVariants("after trash C cards A", cardsByID(aID)[aID], []string{bID}, "")
	assertVariants("after trash C query A", queryByID()[aID], []string{bID}, "")
	assertVariants("after trash C trash index C", indexByID(true)[cID], nil, "")
	if gp, gvars, err := mgr.GetVariantGroup(aID); err != nil || len(gvars) != 1 || gvars[0].ID != bID || len(gp.Variants) != 1 {
		t.Fatalf("after trash C GetVariantGroup(A) = (%+v, %+v, %v)", gp, gvars, err)
	}
	if gp, gvars, err := mgr.GetVariantGroup(cID); err != nil || len(gvars) != 0 || len(gp.Variants) != 0 || gp.VariantOf != "" {
		t.Fatalf("after trash C GetVariantGroup(C) = (%+v, %+v, %v)", gp, gvars, err)
	}

	if err := mgr.MoveToTrash(bID); err != nil {
		t.Fatalf("MoveToTrash B: %v", err)
	}
	assertVariants("after trash B+C index A", indexByID(false)[aID], nil, "")
	assertVariants("after trash B+C cards A", cardsByID(aID)[aID], nil, "")
	assertVariants("after trash B+C query A", queryByID()[aID], nil, "")
	if gp, gvars, err := mgr.GetVariantGroup(aID); err != nil || len(gvars) != 0 || len(gp.Variants) != 0 {
		t.Fatalf("after trash B+C GetVariantGroup(A) = (%+v, %+v, %v)", gp, gvars, err)
	}

	if err := mgr.MoveToTrash(aID); err != nil {
		t.Fatalf("MoveToTrash A: %v", err)
	}
	trashAll := indexByID(true)
	assertVariants("all trashed A", trashAll[aID], nil, "")
	assertVariants("all trashed B", trashAll[bID], nil, "")
	assertVariants("all trashed C", trashAll[cID], nil, "")
	cardsAll := cardsByID(aID, bID, cID)
	assertVariants("all trashed card A", cardsAll[aID], nil, "")
	assertVariants("all trashed card B", cardsAll[bID], nil, "")
	assertVariants("all trashed card C", cardsAll[cID], nil, "")
	for _, id := range []string{aID, bID, cID} {
		if gp, gvars, err := mgr.GetVariantGroup(id); err != nil || len(gvars) != 0 || len(gp.Variants) != 0 || gp.VariantOf != "" {
			t.Fatalf("all trashed GetVariantGroup(%s) = (%+v, %+v, %v)", id, gp, gvars, err)
		}
	}

	if err := mgr.RestoreFromTrash(aID); err != nil {
		t.Fatalf("RestoreFromTrash A: %v", err)
	}
	assertVariants("restore A only index A", indexByID(false)[aID], nil, "")
	if err := mgr.RestoreFromTrash(bID); err != nil {
		t.Fatalf("RestoreFromTrash B: %v", err)
	}
	assertVariants("restore A+B index A", indexByID(false)[aID], []string{bID}, "")
	if err := mgr.RestoreFromTrash(cID); err != nil {
		t.Fatalf("RestoreFromTrash C: %v", err)
	}
	assertVariants("restore all index A", indexByID(false)[aID], []string{bID, cID}, "")

	if err := mgr.MoveToTrash(aID); err != nil {
		t.Fatalf("MoveToTrash cover A: %v", err)
	}
	assertVariants("cover trashed trash index A", indexByID(true)[aID], nil, "")
	activeAfterCoverTrash := indexByID(false)
	assertVariants("cover trashed active B", activeAfterCoverTrash[bID], nil, "")
	assertVariants("cover trashed active C", activeAfterCoverTrash[cID], nil, "")
	queryAfterCoverTrash := queryByID()
	assertVariants("cover trashed query B", queryAfterCoverTrash[bID], nil, "")
	assertVariants("cover trashed query C", queryAfterCoverTrash[cID], nil, "")
	if gp, gvars, err := mgr.GetVariantGroup(aID); err != nil || len(gvars) != 0 || len(gp.Variants) != 0 {
		t.Fatalf("cover trashed GetVariantGroup(A) = (%+v, %+v, %v)", gp, gvars, err)
	}
	if gp, gvars, err := mgr.GetVariantGroup(bID); err != nil || len(gvars) != 0 || gp.VariantOf != "" {
		t.Fatalf("cover trashed GetVariantGroup(B) = (%+v, %+v, %v)", gp, gvars, err)
	}

	if err := mgr.RestoreFromTrash(aID); err != nil {
		t.Fatalf("RestoreFromTrash cover A: %v", err)
	}
	assertVariants("cover restored index A", indexByID(false)[aID], []string{bID, cID}, "")
	if gp, gvars, err := mgr.GetVariantGroup(aID); err != nil || len(gvars) != 2 || len(gp.Variants) != 2 {
		t.Fatalf("cover restored GetVariantGroup(A) = (%+v, %+v, %v)", gp, gvars, err)
	}
}

func TestVariantReorderPreservesTrashedMember(t *testing.T) {
	tmp := t.TempDir()
	mgr := &LibraryManager{}
	if _, err := mgr.CreateLibrary(tmp, "VariantReorderTrashTest"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	defer mgr.CloseLibrary()

	paths := make([]string, 3)
	for i := range 3 {
		p := filepath.Join(tmp, fmt.Sprintf("r%d.png", i+1))
		if err := os.WriteFile(p, makeSolidPNG(t, 16, 16, color.RGBA{R: uint8(40 + i*60), G: 90, B: 140, A: 255}), 0o644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
		paths[i] = p
	}
	imported, err := mgr.ImportFiles(paths)
	if err != nil || len(imported) != 3 {
		t.Fatalf("ImportFiles: %v", err)
	}
	aID, bID, cID := imported[0].ID, imported[1].ID, imported[2].ID
	if _, err := mgr.LinkVariants(aID, []string{bID, cID}); err != nil {
		t.Fatalf("LinkVariants: %v", err)
	}
	if err := mgr.MoveToTrash(bID); err != nil {
		t.Fatalf("MoveToTrash B: %v", err)
	}
	if _, err := mgr.ReorderVariants(aID, []string{cID, aID}); err != nil {
		t.Fatalf("ReorderVariants: %v", err)
	}
	gp, gvars, err := mgr.GetVariantGroup(cID)
	if err != nil || gp.ID != cID || len(gvars) != 1 || gvars[0].ID != aID {
		t.Fatalf("before restore B: GetVariantGroup(C) = (%+v, %+v, %v)", gp, gvars, err)
	}
	if err := mgr.RestoreFromTrash(bID); err != nil {
		t.Fatalf("RestoreFromTrash B: %v", err)
	}
	gp, gvars, err = mgr.GetVariantGroup(cID)
	if err != nil || gp.ID != cID || len(gvars) != 2 || gvars[0].ID != aID || gvars[1].ID != bID {
		t.Fatalf("after restore B: GetVariantGroup(C) = (%+v, %+v, %v)", gp, gvars, err)
	}
}
