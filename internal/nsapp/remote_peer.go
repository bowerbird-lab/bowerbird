package nsapp

import (
	"context"
	"strings"
	"time"

	"bowerbird/core"
	"bowerbird/pkg/applogic"
	"bowerbird/pkg/connect"

	"github.com/nsgo-dev/nsgo/ui"
)

// IsRemote reports whether the workspace is currently browsing a paired remote peer.
func (w *Workspace) IsRemote() bool {
	return w != nil && w.remoteClient != nil
}

// RemotePeer returns the active remote peer record when connected to a peer, or nil.
func (w *Workspace) RemotePeer() *connect.PeerRecord {
	if w == nil || w.remotePeer == nil {
		return nil
	}
	cp := *w.remotePeer
	return &cp
}

// ConnectRemotePeer switches the workspace to browse the given paired peer's library
// and persists it as the active remembered device in PeerStore.
func (w *Workspace) ConnectRemotePeer(rec connect.PeerRecord) {
	if w == nil {
		return
	}
	w.activateRemotePeer(rec)
	if w.host != nil && w.host.PeerStore() != nil {
		rec.LastUsedAt = time.Now().UnixMilli()
		if rec.ID == "" {
			rec.ID = rec.BaseURL
		}
		_ = w.host.PeerStore().Upsert(rec)
		if rec.ID != "" {
			_ = w.host.PeerStore().SetActive(rec.ID)
		}
	}
	w.nav.Set(NavAll)
	w.folderID.Set("")
	w.clearLibraryState()
	w.RefreshAll()
	w.bumpPeerRev()
}

func (w *Workspace) activateRemotePeer(rec connect.PeerRecord) {
	devName := "Bowerbird"
	if w.host != nil && w.host.PeerEnv().Device.Name != "" {
		devName = w.host.PeerEnv().Device.Name
	}
	w.remoteClient = connect.New(connect.Config{
		BaseURL:    rec.BaseURL,
		Token:      rec.Token,
		DeviceName: devName,
	})
	cp := rec
	w.remotePeer = &cp
}

// restoreActiveRemotePeer restores the last active remote peer from PeerStore on
// startup before RefreshAll runs, so previously connected devices stay connected.
func (w *Workspace) restoreActiveRemotePeer() {
	if w == nil || w.remoteClient != nil || w.host == nil || w.host.PeerStore() == nil {
		return
	}
	store := w.host.PeerStore()
	activeID := store.ActiveID()
	if activeID == "" {
		return
	}
	for _, p := range store.List() {
		if p.ID == activeID || p.BaseURL == activeID {
			w.activateRemotePeer(p)
			return
		}
	}
}

// bumpPeerRev notifies views that depend on paired-peer state (the mobile
// welcome screen) that it may have changed.
func (w *Workspace) bumpPeerRev() {
	if w == nil || w.peerRev == nil {
		return
	}
	w.peerRev.Set(w.peerRev.Get() + 1)
}

// DismissWelcome leaves the mobile connect onboarding screen without pairing a
// peer, so the workspace falls back to the local library. Safe to call before
// Bind: the request is remembered and applied once the signal exists.
func (w *Workspace) DismissWelcome() {
	if w == nil {
		return
	}
	if w.welcomeDismissed == nil {
		w.welcomeDismissedPre = true
		return
	}
	w.welcomeDismissed.Set(true)
}

// DisconnectRemotePeer clears any active remote peer session, resets the
// persisted active peer selection, and reloads local state.
func (w *Workspace) DisconnectRemotePeer() {
	if w == nil {
		return
	}
	w.remoteClient = nil
	w.remotePeer = nil
	if w.host != nil && w.host.PeerStore() != nil {
		_ = w.host.PeerStore().SetActive("")
	}
	w.clearLibraryState()
	w.RefreshAll()
	w.bumpPeerRev()
}

func (w *Workspace) refreshRemote(ctx context.Context, seq int64, req applogic.WorkspaceRequest, curNav, curFolder string, prevLib *core.LibraryInfo) {
	client := w.remoteClient
	peer := w.remotePeer
	if client == nil || peer == nil {
		return
	}

	run := func() {
		status, statusErr := client.Status(ctx)
		libName := strings.TrimSpace(status.Name)
		if libName == "" {
			libName = strings.TrimSpace(peer.LibraryName)
		}
		if libName == "" {
			libName = strings.TrimSpace(peer.Name)
		}
		if libName == "" {
			libName = peer.BaseURL
		}
		libID := "remote:" + peer.BaseURL
		if status.DeviceID != "" {
			libID = "remote:" + status.DeviceID
		}
		lib := &core.LibraryInfo{
			ID:        libID,
			Name:      libName,
			Path:      peer.BaseURL,
			ItemCount: int64(status.ItemCount),
		}

		remoteFolders, _ := client.Folders(ctx)
		folders := mapConnectFolders(remoteFolders)
		folderIdx := applogic.NewFolderIndex(folders)

		remoteTags, _ := client.Tags(ctx)
		tags := mapConnectTags(remoteTags)

		remoteStats, _ := client.Stats(ctx)
		stats := core.WorkspaceStats{
			Total:              remoteStats.Total,
			UntaggedCount:      remoteStats.UntaggedCount,
			UncategorizedCount: remoteStats.UncategorizedCount,
			TotalSize:          remoteStats.TotalSize,
			TopColors:          append([]string(nil), remoteStats.TopColors...),
		}
		if stats.TopColors == nil {
			stats.TopColors = []string{}
		}

		var page connect.ItemsPage
		var fetchErr error
		if statusErr != nil {
			fetchErr = statusErr
		} else {
			switch curNav {
			case NavTrash:
				page, fetchErr = client.Collection(ctx, "trash", 0, 200)
			case NavRecent:
				page, fetchErr = client.Collection(ctx, "recent", 0, 200)
			case NavUntagged:
				page, fetchErr = client.Collection(ctx, "untagged", 0, 200)
			case NavUncategorized:
				page, fetchErr = client.Collection(ctx, "uncategorized", 0, 200)
			default:
				if strings.TrimSpace(req.Query) != "" && client.QuerySupported() {
					page, fetchErr = client.Query(ctx, req.Query, req.Sort, 0, 200)
				} else {
					spec := connect.QuerySpec{
						Search:   strings.TrimSpace(w.searchQuery.Get()),
						FolderID: curFolder,
					}
					filters := w.filters.Get()
					if len(filters.Types) > 0 {
						spec.Type = filters.Types[0]
					}
					if len(filters.Colors) > 0 {
						spec.Color = filters.Colors[0]
					}
					if len(filters.Orientations) > 0 {
						spec.Orientation = filters.Orientations[0]
					}
					page, fetchErr = client.List(ctx, spec, req.Sort, 0, 200)
				}
			}
		}

		items := mapConnectItems(client, page.Items)
		total := page.Total
		if total == 0 && len(items) > 0 {
			total = len(items)
		}
		var totalSize int64
		for _, it := range items {
			totalSize += it.Size
		}

		apply := func() {
			if seq != w.loadSeq {
				return
			}
			libChanged := (prevLib == nil) != (lib == nil) || (prevLib != nil && lib != nil && prevLib.ID != lib.ID)
			if libChanged {
				w.clearLibraryState()
			}
			w.library.Set(lib)
			w.folders.Set(folders)
			w.folderIdx = folderIdx
			w.tags.Set(tags)
			stCopy := stats
			w.stats.Set(&stCopy)
			w.trashCount.Set(remoteStats.TrashCount)
			w.setItemsResult(items, total, totalSize)
			w.loading.Set(false)
			if fetchErr != nil {
				w.Toast(ui.ToastError, fetchErr.Error())
			}
		}
		w.postUI(apply)
	}

	if w.syncLoad {
		run()
		return
	}
	go run()
}

func mapConnectFolders(in []connect.Folder) []core.Folder {
	out := make([]core.Folder, 0, len(in))
	for _, f := range in {
		out = append(out, core.Folder{
			ID:        f.ID,
			Name:      f.Name,
			ParentID:  f.ParentID,
			CreatedAt: f.CreatedAt,
			SortOrder: f.SortOrder,
			Children:  mapConnectFolders(f.Children),
			ItemCount: f.ItemCount,
		})
	}
	return out
}

func mapConnectTags(in []connect.Tag) []core.Tag {
	out := make([]core.Tag, 0, len(in))
	for _, t := range in {
		out = append(out, core.Tag{
			Name:      t.Name,
			CreatedAt: t.CreatedAt,
			ItemCount: t.ItemCount,
		})
	}
	return out
}

func mapConnectItems(client *connect.Client, in []connect.ItemSummary) []core.Item {
	out := make([]core.Item, 0, len(in))
	for _, it := range in {
		ext := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(it.Extension)), ".")
		if ext == "" && strings.Contains(it.Name, ".") {
			parts := strings.Split(it.Name, ".")
			ext = strings.ToLower(parts[len(parts)-1])
		}
		out = append(out, core.Item{
			ID:           it.ID,
			Name:         it.Name,
			Filename:     it.Filename,
			Extension:    ext,
			Size:         it.Size,
			MimeType:     it.MimeType,
			Width:        it.Width,
			Height:       it.Height,
			Tags:         append([]string(nil), it.Tags...),
			Folders:      append([]string(nil), it.Folders...),
			Variants:     append([]string(nil), it.Variants...),
			VariantOf:    it.VariantOf,
			CreatedAt:    it.CreatedAt,
			ImportedAt:   it.ImportedAt,
			HasThumbnail: true,
			ItemPath:     it.ID,
			FilePath:     client.OriginalURL(it.ID),
		})
	}
	return out
}
