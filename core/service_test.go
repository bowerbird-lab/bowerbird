package core_test

import (
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"bowerbird/core"
)

func TestLibraryServiceEndToEnd(t *testing.T) {
	// Keep the manager's user data store out of the real user profile: this test
	// creates, remembers and un-remembers libraries.
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())

	tempDir, err := os.MkdirTemp("", "bowerbird_test_*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	mgr := core.NewLibraryManager()
	svc := core.NewService(mgr)

	// 1. Create Library
	libInfo, err := svc.CreateLibrary(tempDir, "TestAssets")
	if err != nil {
		t.Fatalf("CreateLibrary failed: %v", err)
	}

	if libInfo.Name != "TestAssets" {
		t.Errorf("Expected name TestAssets, got %s", libInfo.Name)
	}
	expectedLibPath := filepath.Join(tempDir, "TestAssets.library")
	if libInfo.Path != expectedLibPath {
		t.Errorf("Expected path %s, got %s", expectedLibPath, libInfo.Path)
	}

	// Verify UserDataStore remembered the active library
	if mgr.GetUserDataStore() != nil {
		savedPath := mgr.GetUserDataStore().GetActiveLibraryPath()
		if savedPath != expectedLibPath {
			t.Errorf("Expected UserDataStore to record active path %s, got %s", expectedLibPath, savedPath)
		}
		recents := svc.GetRecentLibraries()
		if len(recents) == 0 || recents[0] != expectedLibPath {
			t.Errorf("Expected recent libraries to contain %s, got %v", expectedLibPath, recents)
		}
	}

	// Verify files on disk
	if _, err := os.Stat(filepath.Join(expectedLibPath, "library.json")); err != nil {
		t.Errorf("library.json missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(expectedLibPath, "index.db")); err != nil {
		t.Errorf("index.db missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(expectedLibPath, "items")); err != nil {
		t.Errorf("items/ directory missing: %v", err)
	}

	// 2. Create a test image to import
	imgFile := filepath.Join(tempDir, "sample.png")
	img := image.NewRGBA(image.Rect(0, 0, 600, 400))
	for x := range 600 {
		for y := range 400 {
			img.Set(x, y, color.RGBA{R: 200, G: 100, B: 50, A: 255})
		}
	}
	f, err := os.Create(imgFile)
	if err != nil {
		t.Fatalf("Failed to create sample image: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("Failed to encode sample image: %v", err)
	}
	_ = f.Close()

	// 3. Import image file
	imported, err := svc.ImportFiles([]string{imgFile})
	if err != nil {
		t.Fatalf("ImportFiles failed: %v", err)
	}
	if len(imported) != 1 {
		t.Fatalf("Expected 1 imported item, got %d", len(imported))
	}

	item := imported[0]
	if item.Name != "sample" || item.Extension != "png" {
		t.Errorf("Unexpected item name/ext: %s.%s", item.Name, item.Extension)
	}
	if !item.HasThumbnail {
		t.Errorf("Expected HasThumbnail=true for image")
	}
	if item.Width != 600 || item.Height != 400 {
		t.Errorf("Expected 600x400, got %dx%d", item.Width, item.Height)
	}
	itemDir := filepath.Join(expectedLibPath, "items", item.ID)
	if item.Hex == "" || item.Hex != strings.ToUpper(item.Hex) || len(item.Hex) != 64 {
		t.Errorf("Expected 64-char uppercase hex, got %s", item.Hex)
	}
	if item.ID == "" || item.ID != strings.ToUpper(item.ID) || item.ID == item.Hex {
		t.Errorf("Expected uppercase random item.ID distinct from Hex, got ID=%s Hex=%s", item.ID, item.Hex)
	}
	if item.FilePath != filepath.Join(itemDir, "sample.png") {
		t.Errorf("Expected FilePath %s, got %s", filepath.Join(itemDir, "sample.png"), item.FilePath)
	}
	if !strings.HasPrefix(item.FileURL, "file://") {
		t.Errorf("Expected FileURL to have file:// scheme, got %s", item.FileURL)
	}

	// Verify physical isolation
	if _, err := os.Stat(filepath.Join(itemDir, "sample.png")); err != nil {
		t.Errorf("Isolated original file missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(itemDir, "metadata.json")); err != nil {
		t.Errorf("metadata.json missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(itemDir, "thumbnail.png")); err != nil {
		if _, errJpg := os.Stat(filepath.Join(itemDir, "thumbnail.jpg")); errJpg != nil {
			t.Errorf("thumbnail missing (checked thumbnail.png and thumbnail.jpg): %v", err)
		}
	}

	// 3b. Verify deduplication: importing same file content again should return existing item and not duplicate
	importedAgain, err := svc.ImportFiles([]string{imgFile})
	if err != nil {
		t.Fatalf("ImportFiles again failed: %v", err)
	}
	if len(importedAgain) != 1 || importedAgain[0].ID != item.ID {
		t.Errorf("Deduplication failed: expected existing item %s, got %s", item.ID, importedAgain[0].ID)
	}

	// Delete source file to prove isolation
	_ = os.Remove(imgFile)
	if _, err := os.Stat(filepath.Join(itemDir, "sample.png")); err != nil {
		t.Fatalf("Isolated file was corrupted after source deleted: %v", err)
	}

	// 4. Import a non-image file (document)
	docFile := filepath.Join(tempDir, "notes.txt")
	if err := os.WriteFile(docFile, []byte("Bowerbird test document content"), 0644); err != nil {
		t.Fatalf("Failed to create sample doc: %v", err)
	}
	importedDocs, err := svc.ImportFiles([]string{docFile})
	if err != nil {
		t.Fatalf("ImportFiles doc failed: %v", err)
	}
	if len(importedDocs) != 1 {
		t.Fatalf("Expected 1 imported doc, got %d", len(importedDocs))
	}
	docItem := importedDocs[0]
	if docItem.HasThumbnail {
		t.Errorf("Expected HasThumbnail=false for txt")
	}
	// 4b. Test handling of directories and filenames with spaces
	spaceDir := filepath.Join(tempDir, "Folder With Spaces")
	if err := os.MkdirAll(spaceDir, 0755); err != nil {
		t.Fatalf("Failed to create spaceDir: %v", err)
	}
	spaceDoc := filepath.Join(spaceDir, "My Special Notes.txt")
	if err := os.WriteFile(spaceDoc, []byte("Content with spaces in path"), 0644); err != nil {
		t.Fatalf("Failed to write spaceDoc: %v", err)
	}
	importedSpace, err := svc.ImportFiles([]string{spaceDoc})
	if err != nil {
		t.Fatalf("Failed to import spaceDoc: %v", err)
	}
	spaceItem := importedSpace[0]
	if !strings.Contains(spaceItem.FileURL, "%20") {
		t.Errorf("Expected FileURL to encode spaces as %%20, got: %s", spaceItem.FileURL)
	}
	if strings.Contains(spaceItem.FileURL, " ") {
		t.Errorf("FileURL must not contain raw unencoded spaces, got: %s", spaceItem.FileURL)
	}
	if !strings.Contains(spaceItem.ShellPath, `\ `) {
		t.Errorf("Expected ShellPath to contain backslash-escaped spaces, got: %s", spaceItem.ShellPath)
	}
	// ShellPath is the "copy as shell path" form (backslash-escaped spaces), so
	// the POSIX shell lookup only means anything on a POSIX platform.
	if runtime.GOOS != "windows" {
		cmd := exec.Command("sh", "-c", "test -f "+spaceItem.ShellPath)
		if err := cmd.Run(); err != nil {
			t.Errorf("Shell failed to find file using ShellPath %s: %v", spaceItem.ShellPath, err)
		}
	}
	// 5. Query items via SQLite
	allItems, err := svc.GetItems("", "desc")
	if err != nil {
		t.Fatalf("GetItems failed: %v", err)
	}
	if len(allItems) != 3 {
		t.Fatalf("Expected 3 items in SQLite, got %d", len(allItems))
	}

	// Test search query
	searchRes, err := svc.GetItems("sample", "desc")
	if err != nil {
		t.Fatalf("GetItems search failed: %v", err)
	}
	if len(searchRes) != 1 || searchRes[0].ID != item.ID {
		t.Errorf("Search failed, got %d results", len(searchRes))
	}

	// 6. Test HTTP Asset Server endpoints
	port := svc.GetAssetServerPort()
	if port == 0 {
		t.Fatalf("Asset server port is 0")
	}

	// Test thumbnail endpoint
	thumbResp, err := http.Get(item.ThumbnailURL)
	if err != nil {
		t.Fatalf("Failed to GET thumbnail: %v", err)
	}
	defer thumbResp.Body.Close()
	if thumbResp.StatusCode != http.StatusOK {
		t.Errorf("Expected 200 for thumbnail, got %d", thumbResp.StatusCode)
	}
	if ct := thumbResp.Header.Get("Content-Type"); ct != "image/png" && ct != "image/jpeg" {
		t.Errorf("Expected image/png or image/jpeg Content-Type, got %s", ct)
	}

	// Test download endpoint for Finder drag-out
	downResp, err := http.Get(item.DownloadURL)
	if err != nil {
		t.Fatalf("Failed to GET download URL: %v", err)
	}
	defer downResp.Body.Close()
	if downResp.StatusCode != http.StatusOK {
		t.Errorf("Expected 200 for download, got %d", downResp.StatusCode)
	}
	if downResp.Header.Get("Content-Disposition") != `attachment; filename="sample.png"` {
		t.Errorf("Unexpected Content-Disposition: %s", downResp.Header.Get("Content-Disposition"))
	}
	downloadedData, _ := io.ReadAll(downResp.Body)
	if len(downloadedData) == 0 {
		t.Errorf("Downloaded data is empty")
	}

	// 7. Test Delete
	if err := svc.DeleteItem(item.ID); err != nil {
		t.Fatalf("DeleteItem failed: %v", err)
	}
	if _, err := os.Stat(itemDir); !os.IsNotExist(err) {
		t.Errorf("Expected itemDir to be deleted, err: %v", err)
	}
	remaining, err := svc.GetItems("", "desc")
	if err != nil {
		t.Fatalf("GetItems after delete failed: %v", err)
	}
	if len(remaining) != 2 {
		t.Errorf("Expected 2 remaining items after delete, got %d", len(remaining))
	}
	// 8. Test ImportFromURL (remote network resources and data URLs)
	dataURL := "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
	importedDataURL, err := svc.ImportFromURL(dataURL)
	if err != nil {
		t.Fatalf("ImportFromURL data: failed: %v", err)
	}
	if importedDataURL == nil || importedDataURL.Hex == "" {
		t.Fatalf("Expected valid item from data URL")
	}

	testServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte("fake png binary data for remote test"))
	}))
	defer testServer.Close()

	importedRemote, err := svc.ImportFromURL(testServer.URL + "/remote-avatar.png")
	if err != nil {
		t.Fatalf("ImportFromURL remote failed: %v", err)
	}
	if importedRemote == nil || importedRemote.Filename != "remote-avatar.png" {
		t.Fatalf("Expected remote-avatar.png, got %v", importedRemote)
	}

	// 9. Test Folder Management & Virtual Multi-directory hierarchy
	rootFolder, err := svc.CreateFolder("Design", "")
	if err != nil {
		t.Fatalf("CreateFolder root failed: %v", err)
	}
	if rootFolder.Name != "Design" || rootFolder.ParentID != "" {
		t.Fatalf("Unexpected root folder: %+v", rootFolder)
	}

	subFolder, err := svc.CreateFolder("Icons", rootFolder.ID)
	if err != nil {
		t.Fatalf("CreateFolder sub failed: %v", err)
	}
	if subFolder.ParentID != rootFolder.ID {
		t.Fatalf("Expected subfolder parent %s, got %s", rootFolder.ID, subFolder.ParentID)
	}

	folders, err := svc.GetFolders()
	if err != nil {
		t.Fatalf("GetFolders failed: %v", err)
	}
	if len(folders) != 1 || len(folders[0].Children) != 1 {
		t.Fatalf("Expected 1 root folder with 1 child, got: %+v", folders)
	}

	// Add item to both root and subfolder (file exists once, appears in multiple folders)
	if err := svc.AddItemToFolder(importedRemote.ID, rootFolder.ID); err != nil {
		t.Fatalf("AddItemToFolder root failed: %v", err)
	}
	if err := svc.AddItemToFolder(importedRemote.ID, subFolder.ID); err != nil {
		t.Fatalf("AddItemToFolder sub failed: %v", err)
	}

	// Verify item has both folder IDs
	itemWithFolders, err := svc.GetItem(importedRemote.ID)
	if err != nil {
		t.Fatalf("GetItem failed: %v", err)
	}
	if len(itemWithFolders.Folders) != 2 {
		t.Fatalf("Expected 2 folders on item, got: %v", itemWithFolders.Folders)
	}

	// Rename folder
	if err := svc.RenameFolder(subFolder.ID, "SVG Icons"); err != nil {
		t.Fatalf("RenameFolder failed: %v", err)
	}

	// Delete subFolder - item must remain untouched in library!
	if err := svc.DeleteFolder(subFolder.ID); err != nil {
		t.Fatalf("DeleteFolder failed: %v", err)
	}

	itemAfterFolderDelete, err := svc.GetItem(importedRemote.ID)
	if err != nil {
		t.Fatalf("GetItem after folder delete failed: %v", err)
	}
	if itemAfterFolderDelete == nil {
		t.Fatalf("Item should not be deleted when folder is deleted")
	}
	if len(itemAfterFolderDelete.Folders) != 1 || itemAfterFolderDelete.Folders[0] != rootFolder.ID {
		t.Fatalf("Expected item to retain only rootFolder, got: %v", itemAfterFolderDelete.Folders)
	}
	_ = svc.CloseLibrary()
}

// TestRecentLibraryRefsKeepStableIdentity verifies that a library's ID comes
// from its own library.json and survives reopening, while the sidebar ordering
// key (that ID) stays independent of the folder's path.
func TestRecentLibraryRefsKeepStableIdentity(t *testing.T) {
	// Same isolation as the end-to-end test: never touch the real user profile.
	t.Setenv("BOWERBIRD_USER_DATA_DIR", t.TempDir())

	tempDir := t.TempDir()
	svc := core.NewService(core.NewLibraryManager())

	first, err := svc.CreateLibrary(tempDir, "StableIdentity")
	if err != nil {
		t.Fatalf("CreateLibrary failed: %v", err)
	}
	if first.ID == "" {
		t.Fatal("created library has an empty ID")
	}

	refs := svc.GetRecentLibraryRefs()
	if len(refs) != 1 {
		t.Fatalf("expected 1 recent library ref, got %d: %+v", len(refs), refs)
	}
	if refs[0].ID != first.ID {
		t.Errorf("ref ID %q does not match created ID %q", refs[0].ID, first.ID)
	}
	if refs[0].Path != first.Path {
		t.Errorf("ref Path %q does not match created Path %q", refs[0].Path, first.Path)
	}

	// Reopening by path must read the same ID back out of library.json, never
	// mint a new one — otherwise ordering could be attributed to another lib.
	reopened, err := svc.OpenLibrary(first.Path)
	if err != nil {
		t.Fatalf("OpenLibrary failed: %v", err)
	}
	if reopened.ID != first.ID {
		t.Errorf("ID changed on reopen: %q -> %q", first.ID, reopened.ID)
	}
}
