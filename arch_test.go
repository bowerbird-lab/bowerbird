package main

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type goListPackage struct {
	ImportPath string   `json:"ImportPath"`
	Imports    []string `json:"Imports"`
	Deps       []string `json:"Deps"`
}

func listGoPackages(t *testing.T, dir string, pattern string) []goListPackage {
	t.Helper()
	cmd := exec.Command("go", "list", "-json", pattern)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list %s in %s failed: %v\n%s", pattern, dir, err, string(out))
	}
	var pkgs []goListPackage
	dec := json.NewDecoder(strings.NewReader(string(out)))
	for dec.More() {
		var p goListPackage
		if err := dec.Decode(&p); err != nil {
			t.Fatalf("decode go list output: %v", err)
		}
		pkgs = append(pkgs, p)
	}
	return pkgs
}

// TestArchSharedModuleIsolation enforces that shared/ depends only on nsgo
// (no SQLite, no moejs, no mygo, no cgo) so mobile builds stay lean.
func TestArchSharedModuleIsolation(t *testing.T) {
	goModPath := filepath.Join("shared", "go.mod")
	data, err := os.ReadFile(goModPath)
	if err != nil {
		t.Fatalf("read %s: %v", goModPath, err)
	}
	var directRequires []string
	inBlock := false
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		if strings.HasPrefix(line, "require (") {
			inBlock = true
			continue
		}
		if inBlock && line == ")" {
			inBlock = false
			continue
		}
		if strings.HasPrefix(line, "require ") && !inBlock {
			if strings.Contains(line, "// indirect") {
				continue
			}
			fields := strings.Fields(strings.TrimPrefix(line, "require "))
			if len(fields) > 0 {
				directRequires = append(directRequires, fields[0])
			}
			continue
		}
		if inBlock && !strings.Contains(line, "// indirect") {
			fields := strings.Fields(line)
			if len(fields) > 0 {
				directRequires = append(directRequires, fields[0])
			}
		}
	}
	if len(directRequires) != 1 || directRequires[0] != "github.com/nsgo-dev/nsgo" {
		t.Fatalf("shared/go.mod direct requires = %v, want only [github.com/nsgo-dev/nsgo]", directRequires)
	}

	forbiddenSubstrings := []string{
		"modernc.org/sqlite",
		"github.com/MoeForge/moejs",
		"github.com/egoist/mygo",
	}
	pkgs := listGoPackages(t, "shared", "./...")
	for _, pkg := range pkgs {
		for _, dep := range append(pkg.Imports, pkg.Deps...) {
			if dep == "C" {
				t.Errorf("shared package %s must not use cgo (imports C)", pkg.ImportPath)
			}
			for _, bad := range forbiddenSubstrings {
				if strings.Contains(dep, bad) {
					t.Errorf("shared package %s must not depend on %s (found %s)", pkg.ImportPath, bad, dep)
				}
			}
		}
	}
}

// TestArchCoreUIAgnostic enforces that core/ stays decoupled from UI runtimes.
func TestArchCoreUIAgnostic(t *testing.T) {
	forbidden := []string{
		"bowerbird/internal/nsapp",
		"bowerbird/internal/app",
		"github.com/nsgo-dev/nsgo",
		"github.com/egoist/mygo",
	}
	pkgs := listGoPackages(t, ".", "./core")
	for _, pkg := range pkgs {
		for _, imp := range pkg.Imports {
			for _, bad := range forbidden {
				if imp == bad || strings.HasPrefix(imp, bad+"/") {
					t.Errorf("core package %s must remain UI-agnostic and not import %s", pkg.ImportPath, imp)
				}
			}
		}
	}
}

// TestArchNSAppNoLegacyMyGo enforces that the NSGo desktop shell does not import legacy mygo/internal/app.
func TestArchNSAppNoLegacyMyGo(t *testing.T) {
	forbidden := []string{
		"bowerbird/internal/app",
		"github.com/egoist/mygo",
	}
	pkgs := listGoPackages(t, ".", "./internal/nsapp/...")
	for _, pkg := range pkgs {
		for _, imp := range pkg.Imports {
			for _, bad := range forbidden {
				if imp == bad || strings.HasPrefix(imp, bad+"/") {
					t.Errorf("nsapp package %s must not import legacy %s", pkg.ImportPath, imp)
				}
			}
		}
	}
}

// TestArchNoHardcodedExternalPlugins enforces that host code does not embed
// external plugin business logic (e.g., Mage-specific endpoints or IDs).
func TestArchNoHardcodedExternalPlugins(t *testing.T) {
	forbiddenTokens := []string{
		"mage.space",
		"official.mage",
	}
	dirs := []string{"core", filepath.Join("internal", "nsapp")}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			lower := strings.ToLower(string(data))
			for _, tok := range forbiddenTokens {
				if strings.Contains(lower, tok) {
					t.Errorf("host source %s contains hardcoded external plugin token %q", path, tok)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
}
