package nsapp

import (
	"context"
	"log"
	"strings"
	"time"

	"bowerbird/core"
	"bowerbird/pkg/applogic"
	"bowerbird/pkg/connect"

	"github.com/nsgo-dev/nsgo/ui"
)

func (w *Workspace) IsRemote() bool {
	return w != nil && w.remoteClient != nil
}

func (w *Workspace) RemotePeer() *connect.PeerRecord {
	if w == nil || w.remotePeer == nil {
		return nil
	}
	cp := *w.remotePeer
	return &cp
}

func (w *Workspace) postMain(fn func()) {
	if fn == nil || w == nil {
		return
	}
	w.mu.Lock()
	sc := w.scope
	w.mu.Unlock()
	if sc != nil && !sc.Disposed() {
		sc.Post(fn)
		return
	}
	w.postUI(fn)
}

func remoteLibraryInfo(peer connect.PeerRecord, status *connect.Status) *core.LibraryInfo {
	libName := ""
	var itemCount int64
	deviceID := strings.TrimSpace(peer.ID)
	if status != nil {
		libName = strings.TrimSpace(status.Name)
		itemCount = int64(status.ItemCount)
		if id := strings.TrimSpace(status.DeviceID); id != "" {
			deviceID = id
		}
	}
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
	if deviceID != "" {
		libID = "remote:" + deviceID
	}
	return &core.LibraryInfo{
		ID:        libID,
		Name:      libName,
		Path:      peer.BaseURL,
		ItemCount: itemCount,
	}
}

func (w *Workspace) ConnectRemotePeer(rec connect.PeerRecord) {
	if w == nil {
		return
	}
	if rec.ID == "" {
		rec.ID = rec.BaseURL
	}
	rec.LastUsedAt = time.Now().UnixMilli()
	if w.host != nil && w.host.PeerStore() != nil {
		_ = w.host.PeerStore().Upsert(rec)
		if rec.ID != "" {
			_ = w.host.PeerStore().SetActive(rec.ID)
		}
	}
	w.nav.Set(NavAll)
	w.folderID.Set("")
	w.clearLibraryState()
	w.activateRemotePeer(rec)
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
	if w.library != nil {
		w.library.Set(remoteLibraryInfo(rec, nil))
	}
}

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

func (w *Workspace) bumpPeerRev() {
	if w == nil || w.peerRev == nil {
		return
	}
	w.peerRev.Set(w.peerRev.Get() + 1)
}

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

	search := ""
	if w.searchQuery != nil {
		search = strings.TrimSpace(w.searchQuery.Get())
	}
	var filters applogic.Filters
	if w.filters != nil {
		filters = w.filters.Get()
	}

	run := func() {
		status, statusErr := client.Status(ctx)
		if statusErr != nil {
			log.Printf("[RemotePeer] status failed (%s): %v", peer.BaseURL, statusErr)
		}
		lib := remoteLibraryInfo(*peer, &status)

		remoteFolders, foldersErr := client.Folders(ctx)
		if foldersErr != nil {
			log.Printf("[RemotePeer] folders failed (%s): %v", peer.BaseURL, foldersErr)
		}
		folders := mapConnectFolders(remoteFolders)
		folderIdx := applogic.NewFolderIndex(folders)

		remoteTags, tagsErr := client.Tags(ctx)
		if tagsErr != nil {
			log.Printf("[RemotePeer] tags failed (%s): %v", peer.BaseURL, tagsErr)
		}
		tags := mapConnectTags(remoteTags)

		remoteStats, statsErr := client.Stats(ctx)
		if statsErr != nil {
			log.Printf("[RemotePeer] stats failed (%s): %v", peer.BaseURL, statsErr)
		}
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
						Search:   search,
						FolderID: curFolder,
					}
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
			if fetchErr != nil {
				log.Printf("[RemotePeer] items failed (%s, nav=%s): %v", peer.BaseURL, curNav, fetchErr)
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
