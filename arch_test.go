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
	allowed := map[string]bool{
		"github.com/nsgo-dev/nsgo":                   true,
		"github.com/kubai087/kubai-icons/packages/nsgo": true,
	}
	for _, req := range directRequires {
		if !allowed[req] {
			t.Fatalf("shared/go.mod direct requires = %v, unexpected %q", directRequires, req)
		}
	}
	if len(directRequires) == 0 {
		t.Fatalf("shared/go.mod direct requires is empty")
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

func TestArchHeadless2DDecoupled(t *testing.T) {
	forbidden := []string{
		"bowerbird/core",
		"bowerbird/internal",
		"modernc.org/sqlite",
	}
	pkgs := listGoPackages(t, ".", "./pkg/headless2d/...")
	for _, pkg := range pkgs {
		for _, imp := range pkg.Imports {
			for _, bad := range forbidden {
				if imp == bad || strings.HasPrefix(imp, bad+"/") {
					t.Errorf("pkg/headless2d package %s must stay decoupled and not import %s", pkg.ImportPath, imp)
				}
			}
		}
	}
}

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

func TestArchNoHardcodedExternalPlugins(t *testing.T) {
	forbiddenTokens := []string{
		"mage.space",
		"official.",
		"builtin.",
		"mage ai",
		"ai-image-edit",
		"aisearchpluginid",
		"openlayereddocument",
		"scene3dloadcurrentasset",
		"nativecanvasapi",
		"canvassurface",
		"readpsd",
		"readgltf",
		"readhsj",
		"readipv",
		"readpntr",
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

func TestArchMicrokernelBoundaries(t *testing.T) {
	forbiddenPaths := []string{
		filepath.Join("core", "canvas.go"),
		filepath.Join("core", "collage.go"),
		filepath.Join("core", "mcp_canvas.go"),
		filepath.Join("core", "psd.go"),
		filepath.Join("core", "psd_layers.go"),
		filepath.Join("core", "gltf.go"),
		filepath.Join("core", "hsj.go"),
		filepath.Join("core", "ipv.go"),
		filepath.Join("core", "pntr.go"),
		filepath.Join("pkg", "canvas"),
		filepath.Join("pkg", "mcpserver", "tools_canvas.go"),
		filepath.Join("internal", "nsapp", "ai_search_ui.go"),
		filepath.Join("internal", "nsapp", "view_canvas.go"),
		filepath.Join("internal", "nsapp", "canvas_engine.go"),
		filepath.Join("internal", "nsapp", "canvas_renderer.go"),
		filepath.Join("internal", "nsapp", "plugin_canvas_api.go"),
	}
	for _, p := range forbiddenPaths {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("forbidden built-in feature path %s must remain outside host microkernel", p)
		}
	}
}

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

func TestArchMCPServerDecoupled(t *testing.T) {
	forbidden := []string{
		"bowerbird/core",
		"bowerbird/internal",
		"github.com/nsgo-dev/nsgo",
		"modernc.org/sqlite",
	}
	pkgs := listGoPackages(t, ".", "./pkg/mcpserver/...")
	for _, pkg := range pkgs {
		for _, imp := range pkg.Imports {
			for _, bad := range forbidden {
				if imp == bad || strings.HasPrefix(imp, bad+"/") {
					t.Errorf("pkg/mcpserver package %s must stay decoupled and not import %s", pkg.ImportPath, imp)
				}
			}
		}
	}
}
