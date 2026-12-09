package main

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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

// TestArchThumbDecoupled enforces that pkg/thumb stays domain-agnostic and
// does not depend on bowerbird/core or internal packages.
func TestArchThumbDecoupled(t *testing.T) {
	forbidden := []string{
		"bowerbird/core",
		"bowerbird/internal",
		"modernc.org/sqlite",
	}
	pkgs := listGoPackages(t, ".", "./pkg/thumb/...")
	for _, pkg := range pkgs {
		for _, imp := range pkg.Imports {
			for _, bad := range forbidden {
				if imp == bad || strings.HasPrefix(imp, bad+"/") {
					t.Errorf("pkg/thumb package %s must stay decoupled and not import %s", pkg.ImportPath, imp)
				}
			}
		}
	}
}

// TestArchGalleryDecoupled enforces that pkg/gallery stays domain-agnostic and
// does not depend on bowerbird/core or internal packages.
func TestArchGalleryDecoupled(t *testing.T) {
	forbidden := []string{
		"bowerbird/core",
		"bowerbird/internal",
		"modernc.org/sqlite",
	}
	pkgs := listGoPackages(t, ".", "./pkg/gallery/...")
	for _, pkg := range pkgs {
		for _, imp := range pkg.Imports {
			for _, bad := range forbidden {
				if imp == bad || strings.HasPrefix(imp, bad+"/") {
					t.Errorf("pkg/gallery package %s must stay decoupled and not import %s", pkg.ImportPath, imp)
				}
			}
		}
	}
}

// TestArchPreviewDecoupled enforces that pkg/preview stays domain-agnostic and
// does not depend on bowerbird/core or internal packages.
func TestArchPreviewDecoupled(t *testing.T) {
	forbidden := []string{
		"bowerbird/core",
		"bowerbird/internal",
		"modernc.org/sqlite",
	}
	pkgs := listGoPackages(t, ".", "./pkg/preview/...")
	for _, pkg := range pkgs {
		for _, imp := range pkg.Imports {
			for _, bad := range forbidden {
				if imp == bad || strings.HasPrefix(imp, bad+"/") {
					t.Errorf("pkg/preview package %s must stay decoupled and not import %s", pkg.ImportPath, imp)
				}
			}
		}
	}
}

// TestArchIngestDecoupled enforces that pkg/ingest stays domain-agnostic and
// does not depend on bowerbird/core or internal packages.
func TestArchIngestDecoupled(t *testing.T) {
	forbidden := []string{
		"bowerbird/core",
		"bowerbird/internal",
		"modernc.org/sqlite",
	}
	pkgs := listGoPackages(t, ".", "./pkg/ingest/...")
	for _, pkg := range pkgs {
		for _, imp := range pkg.Imports {
			for _, bad := range forbidden {
				if imp == bad || strings.HasPrefix(imp, bad+"/") {
					t.Errorf("pkg/ingest package %s must stay decoupled and not import %s", pkg.ImportPath, imp)
				}
			}
		}
	}
}

// TestArchNSAppNoLegacyMyGo enforces that the NSGo desktop shell does not reintroduce legacy mygo/internal/app imports.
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

// TestArchNoHardcodedExternalPlugins enforces that host code and i18n bundles
// do not embed external plugin business logic (e.g., Mage-specific endpoints,
// IDs, or UI strings).
func TestArchNoHardcodedExternalPlugins(t *testing.T) {
	forbiddenTokens := []string{
		"mage.space",
		"official.mage",
		"mage ai",
		"ai-image-edit",
		"official.psd-preview",
		"official.hsj-preview",
		"official.ipv-preview",
		"official.pntr-preview",
	}
	dirs := []string{
		"core",
		filepath.Join("internal", "nsapp"),
		filepath.Join("internal", "plugin"),
		"pkg",
		filepath.Join("internal", "i18n"),
	}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			isGoSource := strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go")
			isI18nJSON := filepath.Dir(path) == filepath.Join("internal", "i18n") && strings.HasSuffix(path, ".json")
			if !isGoSource && !isI18nJSON {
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

// TestArchMarkdownLinks verifies that relative local links in tracked top-level/package READMEs resolve to existing files.
func TestArchMarkdownLinks(t *testing.T) {
	mdFiles := []string{
		"README.md",
		"README.zh-CN.md",
		"AGENTS.md",
		filepath.Join("extension", "README.md"),
		filepath.Join("packages", "plugin-sdk", "README.md"),
	}
	linkRe := regexp.MustCompile(`\]\(([^)#\s]+)(?:#[^)\s]*)?\)`)
	for _, md := range mdFiles {
		data, err := os.ReadFile(md)
		if err != nil {
			t.Fatalf("read %s: %v", md, err)
		}
		dir := filepath.Dir(md)
		for _, m := range linkRe.FindAllStringSubmatch(string(data), -1) {
			target := m[1]
			if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "mailto:") {
				continue
			}
			resolved := filepath.Join(dir, target)
			if _, err := os.Stat(resolved); err != nil {
				t.Errorf("%s contains broken relative link %q (resolved %s): %v", md, target, resolved, err)
			}
		}
	}
}

// TestArchUnifiedSVGIcons enforces that NSGo desktop, shared, and mobile UI
// packages source their icons from shared/icons rather than importing upstream
// icon packs directly.
func TestArchUnifiedSVGIcons(t *testing.T) {
	forbidden := "github.com/nsgo-dev/nsgo/icons/"
	targets := []struct {
		dir     string
		pattern string
	}{
		{".", "./internal/nsapp/..."},
		{".", "./pkg/ui/..."},
		{".", "./pkg/thumb/..."},
		{".", "./pkg/gallery/..."},
		{".", "./pkg/preview/..."},
		{"shared", "./..."},
	}
	for _, target := range targets {
		pkgs := listGoPackages(t, target.dir, target.pattern)
		for _, pkg := range pkgs {
			for _, imp := range pkg.Imports {
				if strings.HasPrefix(imp, forbidden) {
					t.Errorf("package %s must use github.com/owocc/bowerbird/shared/icons instead of %s", pkg.ImportPath, imp)
				}
			}
		}
	}
}

// TestArchConnectDecoupled enforces that pkg/connect stays domain-agnostic and
// does not depend on bowerbird/core, internal packages, or sqlite.
func TestArchConnectDecoupled(t *testing.T) {
	forbidden := []string{
		"bowerbird/core",
		"bowerbird/internal",
		"modernc.org/sqlite",
	}
	pkgs := listGoPackages(t, ".", "./pkg/connect/...")
	for _, pkg := range pkgs {
		for _, imp := range pkg.Imports {
			for _, bad := range forbidden {
				if imp == bad || strings.HasPrefix(imp, bad+"/") {
					t.Errorf("pkg/connect package %s must stay decoupled and not import %s", pkg.ImportPath, imp)
				}
			}
		}
	}
}

// TestArchPeerServerDecoupled enforces that pkg/peerserver stays independent of
// bowerbird/core, internal packages, nsgo, and sqlite.
func TestArchPeerServerDecoupled(t *testing.T) {
	forbidden := []string{
		"bowerbird/core",
		"bowerbird/internal",
		"github.com/nsgo-dev/nsgo",
		"modernc.org/sqlite",
	}
	pkgs := listGoPackages(t, ".", "./pkg/peerserver/...")
	for _, pkg := range pkgs {
		for _, imp := range pkg.Imports {
			for _, bad := range forbidden {
				if imp == bad || strings.HasPrefix(imp, bad+"/") {
					t.Errorf("pkg/peerserver package %s must stay decoupled and not import %s", pkg.ImportPath, imp)
				}
			}
		}
	}
}
