package core

import (
	"os"
	"path/filepath"
	"strings"

	"bowerbird/skills"
)

type SkillInstallTarget struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	Installed bool   `json:"installed"`
}

func BundledSkillDir() string {
	return filepath.Join(UserDataDir(), "skills", skills.DefaultSkillName)
}

func BundledSkillPath() string {
	return filepath.Join(BundledSkillDir(), "SKILL.md")
}

func BundledSkillMarkdown() string {
	return skills.DefaultSkillMarkdown
}

func SyncBundledSkill() (string, error) {
	return writeSkillFile(BundledSkillPath())
}

func writeSkillFile(targetFile string) (string, error) {
	dir := filepath.Dir(targetFile)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	want := skills.DefaultSkillMarkdown
	if existing, err := os.ReadFile(targetFile); err == nil && string(existing) == want {
		return targetFile, nil
	}
	tmp := targetFile + ".tmp"
	if err := os.WriteFile(tmp, []byte(want), 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, targetFile); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return targetFile, nil
}

func ListSkillInstallTargets() []SkillInstallTarget {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return nil
	}
	specs := []struct {
		id   string
		name string
		rel  []string
	}{
		{id: "claude", name: "Claude Code (~/.claude/skills)", rel: []string{".claude", "skills", skills.DefaultSkillName, "SKILL.md"}},
		{id: "agents", name: "Codex / OpenCode (~/.agents/skills)", rel: []string{".agents", "skills", skills.DefaultSkillName, "SKILL.md"}},
		{id: "gemini", name: "Gemini / Antigravity (~/.gemini/skills)", rel: []string{".gemini", "skills", skills.DefaultSkillName, "SKILL.md"}},
		{id: "cursor", name: "Cursor (~/.cursor/skills)", rel: []string{".cursor", "skills", skills.DefaultSkillName, "SKILL.md"}},
	}
	out := make([]SkillInstallTarget, 0, len(specs))
	for _, sp := range specs {
		parts := append([]string{home}, sp.rel...)
		fullPath := filepath.Join(parts...)
		_, statErr := os.Stat(fullPath)
		out = append(out, SkillInstallTarget{
			ID:        sp.id,
			Name:      sp.name,
			Path:      fullPath,
			Installed: statErr == nil,
		})
	}
	return out
}

func InstallSkillToTarget(targetID string) (string, error) {
	targetID = strings.TrimSpace(strings.ToLower(targetID))
	for _, t := range ListSkillInstallTargets() {
		if t.ID == targetID {
			return writeSkillFile(t.Path)
		}
	}
	return "", os.ErrNotExist
}
