package nsapp

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestInspectorAutoSavesWithoutSaveButton(t *testing.T) {
	mgr, svc, dataDir := setupIsolatedService(t)
	if _, err := mgr.CreateLibrary(filepath.Join(dataDir, "lib"), "AutoSave"); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	writeArt := func(name string) string {
		p := filepath.Join(dataDir, name)
		f, err := os.Create(p)
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
			_ = f.Close()
			t.Fatalf("encode %s: %v", name, err)
		}
		_ = f.Close()
		return p
	}

	imported, err := svc.ImportFiles([]string{writeArt("first.png"), writeArt("second.png")})
	if err != nil || len(imported) != 2 {
		t.Fatalf("ImportFiles: %v len=%d", err, len(imported))
	}
	first, second := imported[0], imported[1]

	host := NewTestHost(svc, dataDir)
	mgr.SetHost(host)
	ws := NewWorkspace(host, svc)
	ws.DismissWelcome()

	app := nsgotest.Start(t, MainView(host, ws), nsgotest.Size(1280, 800))
	app.Settle()

	app.Post(func() {
		ws.SelectItem(first.ID, false)
	})
	app.Settle()

	if app.Exists("id:inspector-save") {
		t.Fatal("expected inspector-save button to be removed")
	}

	app.Type("id:inspector-note", "hello note")
	app.Type("id:inspector-url", "https://example.com/art")
	app.Type("id:inspector-prompt", "cinematic lighting")
	app.Settle()

	loaded, err := svc.GetItem(first.ID)
	if err != nil || loaded == nil {
		t.Fatalf("GetItem: %v", err)
	}
	if loaded.Note != "hello note" || loaded.URL != "https://example.com/art" || loaded.Prompt != "cinematic lighting" {
		t.Fatalf("expected immediate autosave, got note=%q url=%q prompt=%q", loaded.Note, loaded.URL, loaded.Prompt)
	}

	app.Type("id:inspector-rename", "renamed-first")
	app.Post(func() {
		ws.SelectItem(second.ID, false)
	})
	app.Settle()

	loaded, err = svc.GetItem(first.ID)
	if err != nil || loaded == nil {
		t.Fatalf("GetItem after rename switch: %v", err)
	}
	if loaded.Name != first.Name+"renamed-first" {
		t.Fatalf("expected pending rename flushed on item switch, got %q, want %q", loaded.Name, first.Name+"renamed-first")
	}

	app.Type("id:inspector-rename", "debounced-second")
	time.Sleep(450 * time.Millisecond)
	app.Settle()

	loadedSecond, err := svc.GetItem(second.ID)
	if err != nil || loadedSecond == nil {
		t.Fatalf("GetItem second: %v", err)
	}
	if loadedSecond.Name != second.Name+"debounced-second" {
		t.Fatalf("expected debounced rename saved, got %q, want %q", loadedSecond.Name, second.Name+"debounced-second")
	}
}
