package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPluginManifestCrossLanguageParity(t *testing.T) {
	fixturePath := filepath.Join("..", "packages", "plugin-sdk", "test", "manifest-cases.json")
	raw, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("read shared manifest fixture %s: %v", fixturePath, err)
	}
	var cases []struct {
		Name     string         `json:"name"`
		Valid    bool           `json:"valid"`
		Manifest PluginManifest `json:"manifest"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			m := tc.Manifest
			err := ValidatePluginManifest(&m)
			if tc.Valid && err != nil {
				t.Errorf("expected valid manifest, got error: %v", err)
			}
			if !tc.Valid && err == nil {
				t.Errorf("expected invalid manifest to fail validation, got nil")
			}
		})
	}
}
