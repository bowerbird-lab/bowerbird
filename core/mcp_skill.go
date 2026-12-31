package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"bowerbird/skills"
)

const skillManagedManifestFile = ".bowerbird-managed.json"

var (
	pluginSkillRefsMu sync.RWMutex
	pluginSkillRefs   []skills.SkillReference
)

type SkillInstallTarget struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	Installed bool   `json:"installed"`
	Linked    bool   `json:"linked,omitempty"`
}

func BundledSkillDir() string {
	return filepath.Join(UserDataDir(), "skills", skills.DefaultSkillName)
}

func BundledSkillPath() string {
	return filepath.Join(BundledSkillDir(), "SKILL.md")
}

func BundledSkillReferencesDir() string {
	return filepath.Join(BundledSkillDir(), skills.DefaultSkillReferencesDir)
}

func GetSkillReferences() []skills.SkillReference {
	pluginSkillRefsMu.RLock()
	defer pluginSkillRefsMu.RUnlock()
	if len(pluginSkillRefs) == 0 {
		return nil
	}
	out := make([]skills.SkillReference, len(pluginSkillRefs))
	copy(out, pluginSkillRefs)
	return out
}

func BundledSkillMarkdown() string {
	return skills.ComposeSkillMarkdown(skills.DefaultSkillMarkdown, GetSkillReferences())
}

func SyncBundledSkill() (string, error) {
	return writeSkillBundle(BundledSkillPath(), GetSkillReferences())
}

func SyncPluginSkills(refs []skills.SkillReference) error {
	cleanRefs := skills.NormalizeSkillReferences(refs)
	pluginSkillRefsMu.Lock()
	pluginSkillRefs = cleanRefs
	pluginSkillRefsMu.Unlock()

	var firstErr error
	if _, err := writeSkillBundle(BundledSkillPath(), cleanRefs); err != nil {
		firstErr = err
	}
	bundledDir := BundledSkillDir()
	for _, target := range ListSkillInstallTargets() {
		if !target.Installed {
			continue
		}
		if target.Linked || isSkillDirLinkedTo(filepath.Dir(target.Path), bundledDir) {
			continue
		}
		if _, err := writeSkillBundle(target.Path, cleanRefs); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func writeSkillFileIfChanged(targetFile string, data []byte) error {
	if existing, err := os.ReadFile(targetFile); err == nil && string(existing) == string(data) {
		return nil
	}
	return writeFileAtomic(targetFile, data)
}

func writeSkillBundle(targetFile string, refs []skills.SkillReference) (string, error) {
	dir := filepath.Dir(targetFile)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	cleanRefs := skills.NormalizeSkillReferences(refs)
	want := skills.ComposeSkillMarkdown(skills.DefaultSkillMarkdown, cleanRefs)
	if err := writeSkillFileIfChanged(targetFile, []byte(want)); err != nil {
		return "", err
	}
	if err := syncSkillReferencesDir(filepath.Join(dir, skills.DefaultSkillReferencesDir), cleanRefs); err != nil {
		return targetFile, err
	}
	return targetFile, nil
}

func syncSkillReferencesDir(refsDir string, refs []skills.SkillReference) error {
	manifestPath := filepath.Join(refsDir, skillManagedManifestFile)
	var prevManaged []string
	if raw, err := os.ReadFile(manifestPath); err == nil {
		_ = json.Unmarshal(raw, &prevManaged)
	}

	nextSet := make(map[string]struct{}, len(refs))
	nextList := make([]string, 0, len(refs))

	if len(refs) > 0 {
		if err := os.MkdirAll(refsDir, 0o755); err != nil {
			return err
		}
		for _, r := range refs {
			fileName := filepath.Base(r.Filename)
			nextSet[fileName] = struct{}{}
			nextList = append(nextList, fileName)
			if err := writeSkillFileIfChanged(filepath.Join(refsDir, fileName), []byte(r.Content)); err != nil {
				return err
			}
		}
		rawManifest, err := json.MarshalIndent(nextList, "", "  ")
		if err == nil {
			_ = writeSkillFileIfChanged(manifestPath, append(rawManifest, '\n'))
		}
	}

	for _, oldName := range prevManaged {
		oldBase := filepath.Base(oldName)
		if _, keep := nextSet[oldBase]; keep {
			continue
		}
		_ = os.Remove(filepath.Join(refsDir, oldBase))
	}

	if len(refs) == 0 {
		_ = os.Remove(manifestPath)
		entries, err := os.ReadDir(refsDir)
		if err == nil && len(entries) == 0 {
			_ = os.Remove(refsDir)
		}
	}
	return nil
}

func isSkillDirLinkedTo(linkDir, targetDir string) bool {
	info, err := os.Lstat(linkDir)
	if err != nil || !isDirectoryLink(info) {
		return false
	}
	resolvedTarget, err := filepath.EvalSymlinks(targetDir)
	if err != nil {
		resolvedTarget, err = filepath.Abs(targetDir)
		if err != nil {
			return false
		}
	}
	resolvedLink, err := filepath.EvalSymlinks(linkDir)
	if err == nil {
		return filepath.Clean(resolvedLink) == filepath.Clean(resolvedTarget)
	}
	dest, rErr := os.Readlink(linkDir)
	if rErr != nil {
		return false
	}
	if !filepath.IsAbs(dest) {
		dest = filepath.Join(filepath.Dir(linkDir), dest)
	}
	absDest, err := filepath.Abs(dest)
	if err != nil {
		return false
	}
	return filepath.Clean(absDest) == filepath.Clean(resolvedTarget)
}

func removeExistingSkillLinkOrLegacy(linkDir string) (removed bool, hasCustomFiles bool, err error) {
	info, statErr := os.Lstat(linkDir)
	if statErr != nil {
		if os.IsNotExist(statErr) {
			return true, false, nil
		}
		return false, false, statErr
	}
	if isDirectoryLink(info) {
		if err := os.Remove(linkDir); err != nil {
			return false, false, err
		}
		return true, false, nil
	}
	if !info.IsDir() {
		return false, true, nil
	}
	refsDir := filepath.Join(linkDir, skills.DefaultSkillReferencesDir)
	manifestPath := filepath.Join(refsDir, skillManagedManifestFile)
	if raw, rErr := os.ReadFile(manifestPath); rErr == nil {
		var managed []string
		if json.Unmarshal(raw, &managed) == nil {
			for _, name := range managed {
				_ = os.Remove(filepath.Join(refsDir, filepath.Base(name)))
			}
		}
		_ = os.Remove(manifestPath)
	}
	if entries, rErr := os.ReadDir(refsDir); rErr == nil && len(entries) == 0 {
		_ = os.Remove(refsDir)
	}
	_ = os.Remove(filepath.Join(linkDir, "SKILL.md"))
	entries, rErr := os.ReadDir(linkDir)
	if rErr != nil {
		return false, false, rErr
	}
	if len(entries) > 0 {
		return false, true, nil
	}
	if err := os.Remove(linkDir); err != nil {
		return false, false, err
	}
	return true, false, nil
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
	}
	bundledDir := BundledSkillDir()
	out := make([]SkillInstallTarget, 0, len(specs))
	for _, sp := range specs {
		parts := append([]string{home}, sp.rel...)
		fullPath := filepath.Join(parts...)
		_, statErr := os.Stat(fullPath)
		linked := statErr == nil && isSkillDirLinkedTo(filepath.Dir(fullPath), bundledDir)
		out = append(out, SkillInstallTarget{
			ID:        sp.id,
			Name:      sp.name,
			Path:      fullPath,
			Installed: statErr == nil,
			Linked:    linked,
		})
	}
	return out
}

func InstallSkillToTarget(targetID string) (string, error) {
	targetID = strings.TrimSpace(strings.ToLower(targetID))
	refs := GetSkillReferences()
	for _, t := range ListSkillInstallTargets() {
		if t.ID != targetID {
			continue
		}
		if _, err := writeSkillBundle(BundledSkillPath(), refs); err != nil {
			return "", err
		}
		targetDir, err := filepath.Abs(BundledSkillDir())
		if err != nil {
			return "", err
		}
		linkDir := filepath.Dir(t.Path)
		if isSkillDirLinkedTo(linkDir, targetDir) {
			return t.Path, nil
		}
		if err := os.MkdirAll(filepath.Dir(linkDir), 0o755); err != nil {
			return "", err
		}
		removed, hasCustom, err := removeExistingSkillLinkOrLegacy(linkDir)
		if err != nil {
			return "", err
		}
		if !removed || hasCustom {
			return writeSkillBundle(t.Path, refs)
		}
		if err := linkSkillDir(targetDir, linkDir); err != nil {
			return writeSkillBundle(t.Path, refs)
		}
		return t.Path, nil
	}
	return "", os.ErrNotExist
}
