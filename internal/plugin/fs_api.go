package plugin

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/MoeForge/moejs"
)

func hasFSPermission(m Manifest, perm string) bool {
	for _, p := range m.Permissions.FS {
		if strings.EqualFold(strings.TrimSpace(p), perm) {
			return true
		}
	}
	return false
}

func (h *Host) pluginDataDir(pluginID string) string {
	return filepath.Join(filepath.Dir(h.baseDir), "plugin-data", pluginID)
}

func (h *Host) pluginLibraryDataDir(pluginID string) string {
	libPath := h.activeLibraryPath()
	if libPath == "" {
		return ""
	}
	return filepath.Join(libPath, ".bowerbird", "plugins", pluginID)
}

func isPathWithinRoot(path, root string) bool {
	if strings.TrimSpace(root) == "" {
		return false
	}
	cleanRoot, err := filepath.Abs(filepath.Clean(root))
	if err != nil {
		return false
	}
	cleanPath, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(cleanRoot, cleanPath)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)))
}

func (h *Host) resolvePluginFSPath(pl *Plugin, rawPath string, write bool) (string, error) {
	if pl == nil {
		return "", errors.New("invalid plugin")
	}
	if write && !hasFSPermission(pl.Manifest, "write") {
		return "", errors.New("fs write permission denied")
	}
	if !write && !hasFSPermission(pl.Manifest, "read") {
		return "", errors.New("fs read permission denied")
	}
	target := strings.TrimSpace(rawPath)
	if target == "" {
		return "", errors.New("path is required")
	}
	dataDir := h.pluginDataDir(pl.Manifest.ID)
	libDataDir := h.pluginLibraryDataDir(pl.Manifest.ID)
	if !filepath.IsAbs(target) {
		target = filepath.Join(dataDir, filepath.FromSlash(target))
	}
	clean, err := filepath.Abs(filepath.Clean(target))
	if err != nil {
		return "", err
	}
	if isPathWithinRoot(clean, dataDir) || isPathWithinRoot(clean, libDataDir) {
		return clean, nil
	}
	if !write {
		if isPathWithinRoot(clean, pl.Dir) {
			return clean, nil
		}
		if hasAssetPermission(pl.Manifest, "read") {
			if libPath := h.activeLibraryPath(); libPath != "" && isPathWithinRoot(clean, libPath) {
				return clean, nil
			}
		}
	}
	return "", fmt.Errorf("fs access denied for path %q", rawPath)
}

func (h *Host) buildFSBinding(rt *moejs.Runtime, pl *Plugin) map[string]any {
	if pl == nil || (!hasFSPermission(pl.Manifest, "read") && !hasFSPermission(pl.Manifest, "write")) {
		return nil
	}
	dataDirFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		dir := h.pluginDataDir(pl.Manifest.ID)
		_ = os.MkdirAll(dir, 0o755)
		return moejs.String(dir), nil
	})
	libraryDataDirFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, _ []moejs.Value) (moejs.Value, error) {
		dir := h.pluginLibraryDataDir(pl.Manifest.ID)
		if dir != "" {
			_ = os.MkdirAll(dir, 0o755)
		}
		return moejs.String(dir), nil
	})
	readFileFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		p, err := h.resolvePluginFSPath(pl, moejs.Arg(args, 0).String(), false)
		if err != nil {
			return moejs.Undefined(), err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return moejs.Undefined(), err
		}
		return rt.FromGo(data)
	})
	readRangeFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		p, err := h.resolvePluginFSPath(pl, moejs.Arg(args, 0).String(), false)
		if err != nil {
			return moejs.Undefined(), err
		}
		var offset int64
		var length int64 = 64 << 10
		if len(args) > 1 && args[1].IsNumber() {
			if raw, err := rt.ToGo(args[1]); err == nil {
				offset = toInt64(raw)
			}
		}
		if len(args) > 2 && args[2].IsNumber() {
			if raw, err := rt.ToGo(args[2]); err == nil {
				length = toInt64(raw)
			}
		}
		if offset < 0 {
			offset = 0
		}
		if length <= 0 {
			return rt.FromGo([]byte{})
		}
		if length > maxStreamTextureBytes {
			length = maxStreamTextureBytes
		}
		f, err := os.Open(p)
		if err != nil {
			return moejs.Undefined(), err
		}
		defer f.Close()
		buf := make([]byte, length)
		n, err := f.ReadAt(buf, offset)
		if err != nil && n == 0 {
			return rt.FromGo([]byte{})
		}
		return rt.FromGo(buf[:n])
	})
	readTextFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		p, err := h.resolvePluginFSPath(pl, moejs.Arg(args, 0).String(), false)
		if err != nil {
			return moejs.Undefined(), err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return moejs.Undefined(), err
		}
		return moejs.String(string(data)), nil
	})
	writeFileFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		p, err := h.resolvePluginFSPath(pl, moejs.Arg(args, 0).String(), true)
		if err != nil {
			return moejs.Undefined(), err
		}
		data, err := extractJSBytesGeneric(rt, moejs.Arg(args, 1))
		if err != nil {
			return moejs.Undefined(), err
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return moejs.Undefined(), err
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			return moejs.Undefined(), err
		}
		return moejs.Undefined(), nil
	})
	writeTextFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		p, err := h.resolvePluginFSPath(pl, moejs.Arg(args, 0).String(), true)
		if err != nil {
			return moejs.Undefined(), err
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return moejs.Undefined(), err
		}
		if err := os.WriteFile(p, []byte(moejs.Arg(args, 1).String()), 0o644); err != nil {
			return moejs.Undefined(), err
		}
		return moejs.Undefined(), nil
	})
	existsFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		p, err := h.resolvePluginFSPath(pl, moejs.Arg(args, 0).String(), false)
		if err != nil {
			return moejs.Bool(false), nil
		}
		_, statErr := os.Stat(p)
		return moejs.Bool(statErr == nil), nil
	})
	statFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		p, err := h.resolvePluginFSPath(pl, moejs.Arg(args, 0).String(), false)
		if err != nil {
			return moejs.Undefined(), err
		}
		info, err := os.Stat(p)
		if err != nil {
			return moejs.Undefined(), err
		}
		return rt.FromGo(map[string]any{
			"size":    info.Size(),
			"isDir":   info.IsDir(),
			"modTime": info.ModTime().UnixMilli(),
		})
	})
	mkdirFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		p, err := h.resolvePluginFSPath(pl, moejs.Arg(args, 0).String(), true)
		if err != nil {
			return moejs.Undefined(), err
		}
		if err := os.MkdirAll(p, 0o755); err != nil {
			return moejs.Undefined(), err
		}
		return moejs.Undefined(), nil
	})
	readdirFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		p, err := h.resolvePluginFSPath(pl, moejs.Arg(args, 0).String(), false)
		if err != nil {
			return moejs.Undefined(), err
		}
		entries, err := os.ReadDir(p)
		if err != nil {
			return moejs.Undefined(), err
		}
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		return rt.FromGo(names)
	})
	removeFn := moejs.NativeFunc(func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		p, err := h.resolvePluginFSPath(pl, moejs.Arg(args, 0).String(), true)
		if err != nil {
			return moejs.Undefined(), err
		}
		if err := os.RemoveAll(p); err != nil {
			return moejs.Undefined(), err
		}
		return moejs.Undefined(), nil
	})

	return map[string]any{
		"dataDir":        dataDirFn,
		"libraryDataDir": libraryDataDirFn,
		"readFile":       readFileFn,
		"readRange":      readRangeFn,
		"readText":       readTextFn,
		"writeFile":      writeFileFn,
		"writeText":      writeTextFn,
		"exists":         existsFn,
		"stat":           statFn,
		"mkdir":          mkdirFn,
		"readdir":        readdirFn,
		"remove":         removeFn,
	}
}
