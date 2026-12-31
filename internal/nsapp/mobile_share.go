package nsapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/pkg/connect"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	shareExportDirName = "share-export"
	shareStageTTL      = 24 * time.Hour
	remoteShareTimeout = 2 * time.Minute
)

func (w *Workspace) ShareItems(itemIDs []string, tr *i18n.Bundle, anchor *nsgocore.Ref) {
	if w == nil || len(itemIDs) == 0 {
		return
	}
	if tr == nil && w.host != nil {
		tr = w.host.Translator()
	}

	ids := dedupeShareIDs(itemIDs)
	if len(ids) == 0 {
		return
	}

	w.mu.Lock()
	sc := w.scope
	w.mu.Unlock()
	if sc == nil || sc.Disposed() {
		return
	}

	w.shareMu.Lock()
	if w.shareInFlight {
		w.shareMu.Unlock()
		if tr != nil {
			w.Toast(ui.ToastInfo, tr.T("mobile.sharePreparing"))
		}
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), remoteShareTimeout)
	w.shareInFlight = true
	w.shareCancel = cancel
	w.shareSeq++
	shareSeq := w.shareSeq
	w.shareMu.Unlock()

	known := w.snapshotItemsByID(ids)
	client := w.remoteClient
	svc := w.svc
	dataDir := w.shareDataDir(sc)
	cacheDir := w.shareCacheDir(sc)
	stageRoot := w.shareExportRoot(sc)

	if client != nil && tr != nil && !w.syncLoad {
		w.Toast(ui.ToastInfo, tr.T("mobile.sharePreparing"))
	}

	finishShare := func() {
		w.shareMu.Lock()
		if w.shareSeq == shareSeq {
			w.shareInFlight = false
			w.shareCancel = nil
		}
		w.shareMu.Unlock()
		cancel()
	}

	deliver := func(files []nsgocore.SharedFile, prepErr error) {
		apply := func() {
			defer finishShare()
			w.shareMu.Lock()
			active := w.shareSeq == shareSeq
			w.shareMu.Unlock()
			if !active || w.isDisposed() || w.remoteClient != client {
				return
			}
			if errors.Is(ctx.Err(), context.Canceled) {
				return
			}
			w.mu.Lock()
			curScope := w.scope
			w.mu.Unlock()
			if curScope == nil || curScope.Disposed() {
				return
			}
			if len(files) == 0 {
				if prepErr != nil {
					log.Printf("[Share] prepare failed: %v", prepErr)
					if tr != nil {
						w.Toast(ui.ToastError, tr.T("mobile.shareFailed"))
					}
					return
				}
				if tr != nil {
					w.Toast(ui.ToastInfo, tr.T("mobile.shareNoFiles"))
				}
				return
			}
			curScope.Share(nsgocore.ShareOptions{
				Files:  files,
				Anchor: anchor,
			}, func(_ bool, err error) {
				if err == nil {
					return
				}
				log.Printf("[Share] system share failed: %v", err)
				if tr == nil {
					return
				}
				if nsgocore.ErrorCode(err) == nsgocore.CodeUnavailable || errors.Is(err, errors.ErrUnsupported) {
					w.Toast(ui.ToastError, tr.T("mobile.shareUnavailable"))
					return
				}
				w.Toast(ui.ToastError, tr.T("mobile.shareFailed"))
			})
		}
		if w.syncLoad {
			apply()
			return
		}
		w.postMain(apply)
	}

	run := func() {
		var (
			files []nsgocore.SharedFile
			err   error
		)
		if client != nil {
			files, err = prepareRemoteShareFiles(ctx, client, ids, known, stageRoot)
		} else {
			files, err = prepareLocalShareFiles(svc, ids, known, dataDir, cacheDir, stageRoot, runtime.GOOS == "android")
		}
		deliver(files, err)
	}

	if w.syncLoad {
		run()
		return
	}
	go run()
}

func (w *Workspace) cancelInFlightShare() {
	if w == nil {
		return
	}
	w.shareMu.Lock()
	cancel := w.shareCancel
	w.shareCancel = nil
	w.shareInFlight = false
	w.shareSeq++
	w.shareMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (w *Workspace) snapshotItemsByID(ids []string) map[string]core.Item {
	need := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		need[id] = struct{}{}
	}
	out := make(map[string]core.Item, len(ids))
	record := func(it core.Item) {
		if it.ID == "" {
			return
		}
		if _, ok := need[it.ID]; !ok {
			return
		}
		if prev, exists := out[it.ID]; exists && prev.Filename != "" && it.Filename == "" {
			return
		}
		out[it.ID] = it
	}
	if w.activeItem != nil {
		if act := w.activeItem.GetUntracked(); act != nil {
			record(*act)
		}
	}
	if w.variantPrimary != nil {
		if vp := w.variantPrimary.GetUntracked(); vp != nil {
			record(*vp)
		}
	}
	if w.variantItems != nil {
		for _, it := range w.variantItems.GetUntracked() {
			record(it)
		}
	}
	if w.store != nil {
		if st := w.store.GetUntracked(); st != nil {
			for _, id := range ids {
				if idx := st.IndexOf(id); idx >= 0 {
					record(st.ItemAt(idx))
				}
			}
		}
	}
	return out
}

func (w *Workspace) shareDataDir(sc *nsgocore.Scope) string {
	if sc != nil {
		if dir := strings.TrimSpace(sc.DataDir()); dir != "" {
			return dir
		}
	}
	if w != nil && w.host != nil {
		if dir := strings.TrimSpace(w.host.PeerEnv().DataDir); dir != "" {
			return dir
		}
		if dir := strings.TrimSpace(w.host.userDataDir); dir != "" {
			return dir
		}
	}
	return ""
}

func (w *Workspace) shareCacheDir(sc *nsgocore.Scope) string {
	if sc != nil {
		if dir := strings.TrimSpace(sc.CacheDir()); dir != "" {
			return dir
		}
	}
	if w != nil && w.host != nil {
		if dir := strings.TrimSpace(w.host.PeerEnv().CacheDir); dir != "" {
			return dir
		}
	}
	return ""
}

func (w *Workspace) shareExportRoot(sc *nsgocore.Scope) string {
	if cacheDir := w.shareCacheDir(sc); cacheDir != "" {
		return filepath.Join(cacheDir, shareExportDirName)
	}
	if dataDir := w.shareDataDir(sc); dataDir != "" {
		return filepath.Join(dataDir, shareExportDirName)
	}
	return filepath.Join(os.TempDir(), "bowerbird-"+shareExportDirName)
}

func dedupeShareIDs(ids []string) []string {
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func prepareLocalShareFiles(
	svc *core.Service,
	ids []string,
	known map[string]core.Item,
	dataDir string,
	cacheDir string,
	stageRoot string,
	requireSandbox bool,
) ([]nsgocore.SharedFile, error) {
	var (
		files    []nsgocore.SharedFile
		firstErr error
		batchDir string
	)
	usedNames := make(map[string]int, len(ids))

	for _, id := range ids {
		var item core.Item
		var found bool
		if svc != nil {
			if loaded, err := svc.GetItem(id); err == nil && loaded != nil {
				item = *loaded
				found = true
			}
		}
		if !found {
			item, found = known[id]
		}
		if !found {
			if firstErr == nil {
				firstErr = fmt.Errorf("item %s not found", id)
			}
			continue
		}

		srcPath := resolveLocalItemDiskPath(item)
		if srcPath == "" {
			if firstErr == nil {
				firstErr = fmt.Errorf("item %s has no local file path", id)
			}
			continue
		}
		info, err := os.Stat(srcPath)
		if err != nil || !info.Mode().IsRegular() {
			if firstErr == nil {
				if err != nil {
					firstErr = err
				} else {
					firstErr = fmt.Errorf("%s is not a regular file", srcPath)
				}
			}
			continue
		}

		displayName := uniqueShareFileName(shareDisplayName(item, srcPath), usedNames)
		mimeType := shareMIMEType(item, displayName)
		sharePath := srcPath

		// Android's NSGo FileProvider only serves files under the app's own data/cache directories.
		if requireSandbox && !isPathWithinAppStorage(srcPath, dataDir, cacheDir) {
			if batchDir == "" {
				var dirErr error
				batchDir, dirErr = createShareBatchDir(stageRoot)
				if dirErr != nil {
					if firstErr == nil {
						firstErr = dirErr
					}
					continue
				}
			}
			stagedPath := filepath.Join(batchDir, displayName)
			if copyErr := copyFileForShare(srcPath, stagedPath); copyErr != nil {
				if firstErr == nil {
					firstErr = copyErr
				}
				continue
			}
			sharePath = stagedPath
		}

		files = append(files, nsgocore.SharedFile{
			Path: sharePath,
			Name: displayName,
			MIME: mimeType,
		})
	}

	if len(files) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return files, nil
}

func prepareRemoteShareFiles(
	ctx context.Context,
	client *connect.Client,
	ids []string,
	known map[string]core.Item,
	stageRoot string,
) ([]nsgocore.SharedFile, error) {
	if client == nil {
		return nil, errors.New("remote client unavailable")
	}
	batchDir, err := createShareBatchDir(stageRoot)
	if err != nil {
		return nil, err
	}

	var (
		files    []nsgocore.SharedFile
		firstErr error
	)
	usedNames := make(map[string]int, len(ids))

	for _, id := range ids {
		if ctx.Err() != nil {
			if firstErr == nil {
				firstErr = ctx.Err()
			}
			break
		}
		item, ok := known[id]
		if !ok || (strings.TrimSpace(item.Filename) == "" && strings.TrimSpace(item.Extension) == "") {
			if detail, derr := client.Item(ctx, id); derr == nil {
				item = mapConnectItemDetail(client, detail, item)
			} else if !ok {
				item = core.Item{ID: id}
			}
		}

		displayName := uniqueShareFileName(shareDisplayName(item, ""), usedNames)
		destPath := filepath.Join(batchDir, displayName)
		if _, dlErr := client.Download(ctx, id, destPath, nil); dlErr != nil {
			if firstErr == nil {
				firstErr = dlErr
			}
			continue
		}

		mimeType := shareMIMEType(item, displayName)
		files = append(files, nsgocore.SharedFile{
			Path: destPath,
			Name: displayName,
			MIME: mimeType,
		})
	}

	if len(files) == 0 {
		_ = os.RemoveAll(batchDir)
		if firstErr != nil {
			return nil, firstErr
		}
		return nil, nil
	}
	return files, nil
}

func resolveLocalItemDiskPath(item core.Item) string {
	if fp := strings.TrimSpace(item.FilePath); fp != "" && !isRemoteAssetURL(fp) {
		return fp
	}
	if strings.TrimSpace(item.ItemPath) != "" && strings.TrimSpace(item.Filename) != "" {
		return filepath.Join(item.ItemPath, item.Filename)
	}
	return ""
}

func shareDisplayName(item core.Item, localPath string) string {
	ext := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(item.Extension), "."))
	raw := strings.TrimSpace(item.Filename)
	if raw == "" {
		raw = strings.TrimSpace(item.Name)
	}
	if raw == "" && localPath != "" {
		raw = filepath.Base(localPath)
	}
	if raw == "" {
		raw = strings.TrimSpace(item.ID)
	}
	if ext == "" && localPath != "" {
		ext = strings.ToLower(strings.TrimPrefix(filepath.Ext(localPath), "."))
	}
	clean := sanitizeShareFileName(raw)
	if clean == "" {
		clean = "file"
	}
	if ext != "" && !strings.HasSuffix(strings.ToLower(clean), "."+ext) {
		clean = clean + "." + ext
	}
	return clean
}

func sanitizeShareFileName(raw string) string {
	name := strings.TrimSpace(raw)
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		switch {
		case r < 0x20 || r == 0x7f:
			b.WriteByte('_')
		case strings.ContainsRune(`<>:"/\|?*`, r):
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	clean := strings.Trim(strings.TrimSpace(b.String()), ".")
	if clean == "" || clean == "." || clean == ".." {
		return ""
	}
	return clean
}

func uniqueShareFileName(name string, used map[string]int) string {
	key := strings.ToLower(name)
	count := used[key]
	if count == 0 {
		used[key] = 1
		return name
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	if stem == "" {
		stem = "file"
	}
	for n := count + 1; ; n++ {
		candidate := fmt.Sprintf("%s (%d)%s", stem, n, ext)
		ck := strings.ToLower(candidate)
		if used[ck] == 0 {
			used[key] = n
			used[ck] = 1
			return candidate
		}
	}
}

func shareMIMEType(item core.Item, filename string) string {
	raw := strings.TrimSpace(item.MimeType)
	if semi := strings.IndexByte(raw, ';'); semi >= 0 {
		raw = strings.TrimSpace(raw[:semi])
	}
	if raw != "" && !strings.EqualFold(raw, "application/octet-stream") {
		return raw
	}
	ext := filepath.Ext(filename)
	if ext == "" && strings.TrimSpace(item.Extension) != "" {
		ext = "." + strings.TrimPrefix(strings.ToLower(strings.TrimSpace(item.Extension)), ".")
	}
	if ext != "" {
		if detected := mime.TypeByExtension(strings.ToLower(ext)); detected != "" {
			if semi := strings.IndexByte(detected, ';'); semi >= 0 {
				detected = strings.TrimSpace(detected[:semi])
			}
			if detected != "" {
				return detected
			}
		}
	}
	return raw
}

func createShareBatchDir(root string) (string, error) {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", err
	}
	pruneShareExportDir(root, shareStageTTL)
	return os.MkdirTemp(root, "share-*")
}

func pruneShareExportDir(root string, maxAge time.Duration) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	now := time.Now()
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if now.Sub(info.ModTime()) > maxAge {
			_ = os.RemoveAll(filepath.Join(root, entry.Name()))
		}
	}
}

func isPathWithinAppStorage(filePath, dataDir, cacheDir string) bool {
	target := canonicalSharePath(filePath)
	if target == "" {
		return false
	}
	roots := make([]string, 0, 3)
	if d := canonicalSharePath(dataDir); d != "" {
		roots = append(roots, d)
	}
	if c := canonicalSharePath(cacheDir); c != "" {
		roots = append(roots, c)
	}
	if len(roots) == 2 && filepath.Dir(roots[0]) == filepath.Dir(roots[1]) {
		if parent := filepath.Dir(roots[0]); parent != "" && parent != string(filepath.Separator) {
			roots = append(roots, parent)
		}
	}
	for _, root := range roots {
		rel, err := filepath.Rel(root, target)
		if err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func canonicalSharePath(p string) string {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		return ""
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return filepath.Clean(abs)
}

func copyFileForShare(srcPath, dstPath string) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()

	if err := os.MkdirAll(filepath.Dir(dstPath), 0o700); err != nil {
		return err
	}
	tmp := dstPath + ".part"
	dst, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		_ = dst.Close()
		if cleanup {
			_ = os.Remove(tmp)
		}
	}()
	if _, err := io.Copy(dst, src); err != nil {
		return err
	}
	if err := dst.Sync(); err != nil {
		return err
	}
	if err := dst.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, dstPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}
