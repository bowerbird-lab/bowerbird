package nsapp

import (
	"os"
	"path/filepath"
	"testing"

	"bowerbird/internal/plugin"
	appui "bowerbird/pkg/ui"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

func TestHostResolveFileIconWithPluginOverrides(t *testing.T) {
	dir := t.TempDir()
	host := NewTestHost(nil, dir)

	pluginDir := filepath.Join(dir, "plugins", "custom-formats")
	if err := os.MkdirAll(filepath.Join(pluginDir, "icons"), 0o755); err != nil {
		t.Fatalf("mkdir plugin: %v", err)
	}
	svgData := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="9" fill="currentColor"/></svg>`
	if err := os.WriteFile(filepath.Join(pluginDir, "icons", "cad.svg"), []byte(svgData), 0o600); err != nil {
		t.Fatalf("write svg: %v", err)
	}
	manifest := `{
		"id": "test.format-icons",
		"name": "Format Icons",
		"version": "1.0.0",
		"kind": "preview",
		"extensions": ["dwg", "dxf", "xlsx"],
		"preview": { "entry": "view.html" },
		"formatIcons": {
			"xlsx": { "color": "#112233", "icon": "sparkles" },
			"dwg": { "color": "#AA5500", "icon": "icons/cad.svg" },
			"*": { "color": "#445566", "icon": "layers" }
		}
	}`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifest), 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "view.html"), []byte("<html></html>"), 0o600); err != nil {
		t.Fatalf("write view.html: %v", err)
	}
	host.pluginHost.Scan()

	xlsxStyle := host.ResolveFileIcon("xlsx", "other")
	if xlsxStyle.Color != nsgocore.RGB(0x112233) || xlsxStyle.Icon == nil || xlsxStyle.Icon() == nil {
		t.Fatalf("expected plugin override for xlsx, got %+v", xlsxStyle)
	}

	dwgStyle := host.ResolveFileIcon(".DWG", "other")
	if dwgStyle.Color != nsgocore.RGB(0xAA5500) || dwgStyle.Icon == nil || dwgStyle.Icon() == nil {
		t.Fatalf("expected plugin svg override for dwg, got %+v", dwgStyle)
	}

	dxfStyle := host.ResolveFileIcon("dxf", "other")
	if dxfStyle.Color != nsgocore.RGB(0x445566) || dxfStyle.Icon == nil || dxfStyle.Icon() == nil {
		t.Fatalf("expected plugin wildcard override for dxf, got %+v", dxfStyle)
	}

	// Unmatched extension falls back to default style.
	pdfStyle := host.ResolveFileIcon("pdf", "other")
	defPDF := appui.DefaultFileIconStyle("pdf", "other")
	if pdfStyle.Color != defPDF.Color {
		t.Fatalf("expected default pdf color %#x, got %#x", defPDF.Color, pdfStyle.Color)
	}

	// Disabling the plugin restores default styles.
	host.pluginHost.SetEnabled("test.format-icons", false)
	xlsxDisabled := host.ResolveFileIcon("xlsx", "other")
	defXLSX := appui.DefaultFileIconStyle("xlsx", "other")
	if xlsxDisabled.Color != defXLSX.Color {
		t.Fatalf("expected default xlsx color after disable %#x, got %#x", defXLSX.Color, xlsxDisabled.Color)
	}
	_ = plugin.FormatIconConfig{}
}
