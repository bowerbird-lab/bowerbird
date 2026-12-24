package drag

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidatePaths(t *testing.T) {
	dir := t.TempDir()
	f1 := filepath.Join(dir, "a.png")
	if err := os.WriteFile(f1, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "subdir")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	got := ValidatePaths([]string{"", filepath.Join(dir, "missing.png"), sub, f1})
	if len(got) != 1 || got[0] != f1 {
		t.Fatalf("ValidatePaths = %v, want [%s]", got, f1)
	}
}

func TestSetTracer(t *testing.T) {
	defer SetTracer(nil)

	var gotPhase, gotDetail string
	SetTracer(func(phase, detail string) {
		gotPhase = phase
		gotDetail = detail
	})
	trace("test-phase", "hello")
	if gotPhase != "test-phase" || gotDetail != "hello" {
		t.Fatalf("trace = (%q, %q), want (test-phase, hello)", gotPhase, gotDetail)
	}
}

func TestStartFilesValidation(t *testing.T) {
	var ended bool
	if err := StartFiles(nil, Options{OnEnd: func() { ended = true }}); err == nil {
		t.Fatal("expected error for empty paths")
	}
	if !ended {
		t.Fatal("expected OnEnd to be called for empty paths")
	}

	ended = false
	missing := filepath.Join(t.TempDir(), "missing.png")
	if err := StartFiles([]string{missing}, Options{OnEnd: func() { ended = true }}); err == nil {
		t.Fatal("expected error for missing file")
	}
	if !ended {
		t.Fatal("expected OnEnd to be called for missing file")
	}
}

func TestCopyFilesValidation(t *testing.T) {
	if err := CopyFiles(nil); err == nil {
		t.Fatal("expected error for empty paths")
	}
	missing := filepath.Join(t.TempDir(), "missing.png")
	if err := CopyFiles([]string{missing}); err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestPendingOutboundFiles(t *testing.T) {
	ClearPendingOutboundFiles()
	dir := t.TempDir()
	f1 := filepath.Join(dir, "a.png")
	if err := os.WriteFile(f1, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "bundle.rtfd")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing.png")

	SetPendingOutboundFiles([]string{"", missing, f1, f1, sub})
	got := TakePendingOutboundFiles()
	if len(got) != 2 || got[0] != f1 || got[1] != sub {
		t.Fatalf("TakePendingOutboundFiles = %v, want [%s %s]", got, f1, sub)
	}
	if again := TakePendingOutboundFiles(); len(again) != 0 {
		t.Fatalf("second TakePendingOutboundFiles = %v, want empty", again)
	}

	SetPendingOutboundFiles([]string{f1})
	ClearPendingOutboundFiles()
	if cleared := TakePendingOutboundFiles(); len(cleared) != 0 {
		t.Fatalf("after ClearPendingOutboundFiles got %v, want empty", cleared)
	}
}
