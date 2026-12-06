package core_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"bowerbird/core"
	"bowerbird/pkg/ingest"
)

func TestCommitIngestFolderWithExtendedMetaAndNestedDirs(t *testing.T) {
	mgr := newRaceLibrary(t, "CommitIngestFolder")
	svc := core.NewService(mgr)

	folder, err := mgr.CreateFolder("Design", "")
	if err != nil {
		t.Fatal(err)
	}

	srcDir := t.TempDir()
	nested := filepath.Join(srcDir, "Refs")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	topFile := filepath.Join(srcDir, "hero.txt")
	nestedFile := filepath.Join(nested, "sub.txt")
	if err := os.WriteFile(topFile, []byte("top file payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nestedFile, []byte("nested file payload"), 0o644); err != nil {
		t.Fatal(err)
	}

	dest := ingest.FolderDestination(folder.ID).WithMeta(ingest.ItemMeta{
		Tags:   []string{"drop-tag"},
		Note:   "from-drop",
		Prompt: "studio lighting",
		Rating: 4,
	})
	out, err := ingest.NewPipeline().Parse(context.Background(), ingest.Input{
		URIs:        []string{topFile, nested},
		Destination: &dest,
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	res, err := svc.CommitIngest(context.Background(), out, core.CommitIngestOptions{EmitBatch: true})
	if err != nil {
		t.Fatalf("CommitIngest: %v", err)
	}
	if len(res.ImportedItems) != 2 || len(res.CreatedFolders) != 1 {
		t.Fatalf("CommitIngest result = %+v", res)
	}

	subFolderID := res.CreatedFolders[0].ID
	if res.CreatedFolders[0].ParentID != folder.ID || res.CreatedFolders[0].Name != "Refs" {
		t.Fatalf("created subfolder = %+v, want parent=%s name=Refs", res.CreatedFolders[0], folder.ID)
	}

	for _, it := range res.ImportedItems {
		fresh, gErr := mgr.GetItem(it.ID)
		if gErr != nil || fresh == nil {
			t.Fatalf("GetItem(%s): %v", it.ID, gErr)
		}
		if !slices.Contains(fresh.Tags, "drop-tag") {
			t.Fatalf("item %s tags = %v, want drop-tag", fresh.Name, fresh.Tags)
		}
		if fresh.Note != "from-drop" || fresh.Prompt != "studio lighting" || fresh.Rating != 4 {
			t.Fatalf("item %s extended meta not persisted: note=%q prompt=%q rating=%d", fresh.Name, fresh.Note, fresh.Prompt, fresh.Rating)
		}
		wantFolder := folder.ID
		if fresh.Name == "sub" {
			wantFolder = subFolderID
		}
		if !slices.Equal(fresh.Folders, []string{wantFolder}) {
			t.Fatalf("item %s folders = %v, want [%s]", fresh.Name, fresh.Folders, wantFolder)
		}
	}
}

func TestCommitIngestPagesFromFileURLAndInternal(t *testing.T) {
	mgr := newRaceLibrary(t, "CommitIngestPages")
	svc := core.NewService(mgr)

	srcDir := t.TempDir()
	primarySrc := filepath.Join(srcDir, "p1.txt")
	extraInternalSrc := filepath.Join(srcDir, "p2.txt")
	droppedPageSrc := filepath.Join(srcDir, "p3.txt")
	for path, body := range map[string]string{
		primarySrc:       "page-1",
		extraInternalSrc: "page-2",
		droppedPageSrc:   "page-3",
	} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	imported, err := mgr.ImportFiles([]string{primarySrc, extraInternalSrc})
	if err != nil || len(imported) != 2 {
		t.Fatalf("ImportFiles: %d, %v", len(imported), err)
	}
	primaryID := imported[0].ID
	internalPageID := imported[1].ID

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("remote page 4"))
	}))
	defer srv.Close()

	dest := ingest.PagesDestination(primaryID)
	out, err := ingest.NewPipeline().Parse(context.Background(), ingest.Input{
		URIs:            []string{droppedPageSrc, srv.URL + "/page4.txt"},
		InternalItemIDs: []string{internalPageID},
		Destination:     &dest,
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	res, err := svc.CommitIngest(context.Background(), out, core.CommitIngestOptions{})
	if err != nil {
		t.Fatalf("CommitIngest: %v", err)
	}
	if res.InternalHandled != 1 || len(res.ImportedItems) != 2 {
		t.Fatalf("CommitIngest pages result = %+v", res)
	}

	primary, variants, err := mgr.GetVariantGroup(primaryID)
	if err != nil || primary == nil {
		t.Fatalf("GetVariantGroup: %v", err)
	}
	if len(variants) != 3 {
		t.Fatalf("expected 3 linked variants/pages, got %d (%+v)", len(variants), variants)
	}
}
