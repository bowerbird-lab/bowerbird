package nsapp

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"bowerbird/core"
	"bowerbird/pkg/applogic"
	"bowerbird/pkg/connect"

	"github.com/nsgo-dev/nsgo/ui"
)

const (
	defaultRemotePageSize        = 120
	remotePrefetchRemainingItems = 40
)

type remotePageQuery struct {
	seq      int64
	client   *connect.Client
	peerURL  string
	nav      string
	query    string
	sort     string
	search   string
	folderID string
	filters  applogic.Filters
}

type remotePeerLibrariesState struct {
	PeerID    string
	HostName  string
	Libraries []connect.Library
	Loading   bool
	Online    bool
	Err       string
	FetchedAt time.Time
}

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

func (w *Workspace) ActiveRemoteLibraryID() string {
	if w == nil {
		return ""
	}
	return w.remoteActiveLibID
}

func (w *Workspace) ActiveRemoteLibraryPath() string {
	if w == nil {
		return ""
	}
	return w.remoteActiveLibPath
}

func (w *Workspace) remotePageLimit() int {
	if w != nil && w.remotePageSize > 0 {
		return w.remotePageSize
	}
	return defaultRemotePageSize
}

func (w *Workspace) resetRemotePagination() {
	if w == nil {
		return
	}
	w.remoteQuery = remotePageQuery{}
	w.remoteLoadedCount = 0
	w.remoteTotalCount = 0
	w.remoteLoadingMore = false
	w.remoteExhausted = false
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

func remoteLibraryInfo(peer connect.PeerRecord, status *connect.Status, activeLibID, activeLibPath string) *core.LibraryInfo {
	libName := ""
	var itemCount int64
	deviceID := strings.TrimSpace(peer.ID)
	libKey := strings.TrimSpace(activeLibID)
	libPath := strings.TrimSpace(activeLibPath)
	if status != nil {
		libName = strings.TrimSpace(status.Name)
		itemCount = status.ItemCount
		if id := strings.TrimSpace(status.DeviceID); id != "" {
			deviceID = id
		}
		if id := strings.TrimSpace(status.LibraryID); id != "" {
			libKey = id
		}
		if p := strings.TrimSpace(status.LibraryPath); p != "" {
			libPath = p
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
	if libKey == "" {
		libKey = libPath
	}
	if libKey == "" {
		libKey = libName
	}
	baseKey := strings.TrimSpace(peer.BaseURL)
	if deviceID != "" {
		baseKey = deviceID
	}
	libID := "remote:" + baseKey
	if libKey != "" {
		libID += ":" + libKey
	}
	pathVal := peer.BaseURL
	if libPath != "" {
		pathVal = peer.BaseURL + "#" + libPath
	}
	return &core.LibraryInfo{
		ID:        libID,
		Name:      libName,
		Path:      pathVal,
		ItemCount: itemCount,
	}
}

func peerKeyForRecord(rec connect.PeerRecord) string {
	if id := strings.TrimSpace(rec.ID); id != "" {
		return id
	}
	return strings.TrimSpace(rec.BaseURL)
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
	w.remoteActiveLibID = ""
	w.remoteActiveLibPath = ""
	w.clearLibraryState()
	w.activateRemotePeer(rec)
	w.RefreshAll()
	w.RefreshAllPeerLibraries()
	w.bumpPeerRev()
}

func (w *Workspace) SwitchRemoteLibrary(rec connect.PeerRecord, lib connect.Library) {
	if w == nil {
		return
	}
	if rec.ID == "" {
		rec.ID = rec.BaseURL
	}
	rec.LastUsedAt = time.Now().UnixMilli()
	if strings.TrimSpace(lib.Name) != "" {
		rec.LibraryName = strings.TrimSpace(lib.Name)
	}
	if w.host != nil && w.host.PeerStore() != nil {
		_ = w.host.PeerStore().Upsert(rec)
		if rec.ID != "" {
			_ = w.host.PeerStore().SetActive(rec.ID)
		}
	}

	w.nav.Set(NavAll)
	w.folderID.Set("")
	w.remoteActiveLibID = strings.TrimSpace(lib.ID)
	w.remoteActiveLibPath = strings.TrimSpace(lib.Path)
	w.clearLibraryState()
	w.activateRemotePeer(rec)
	if w.library != nil {
		w.library.Set(remoteLibraryInfo(rec, nil, w.remoteActiveLibID, w.remoteActiveLibPath))
	}
	w.markPeerLibraryActiveLocal(peerKeyForRecord(rec), lib)
	w.CloseMobileSidebar()
	w.bumpPeerRev()

	client := w.remoteClient
	if client == nil {
		return
	}
	run := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		err := client.SwitchLibrary(ctx, connect.SwitchLibraryRequest{
			ID:   lib.ID,
			Path: lib.Path,
		})
		w.postUI(func() {
			if err != nil {
				log.Printf("[RemotePeer] switch library failed (%s, %s): %v", rec.BaseURL, lib.Name, err)
				w.Toast(ui.ToastError, err.Error())
				return
			}
			w.RefreshAll()
			w.RefreshAllPeerLibraries()
		})
	}
	if w.syncLoad {
		run()
		return
	}
	go run()
}

func (w *Workspace) markPeerLibraryActiveLocal(peerKey string, active connect.Library) {
	if w == nil || w.remotePeerLibs == nil || peerKey == "" {
		return
	}
	cur := w.remotePeerLibs.GetUntracked()
	st, ok := cur[peerKey]
	if !ok || len(st.Libraries) == 0 {
		return
	}
	nextLibs := make([]connect.Library, len(st.Libraries))
	copy(nextLibs, st.Libraries)
	for i := range nextLibs {
		nextLibs[i].IsActive = sameRemoteLibrary(nextLibs[i], active.ID, active.Path)
	}
	st.Libraries = nextLibs
	next := make(map[string]remotePeerLibrariesState, len(cur))
	for k, v := range cur {
		next[k] = v
	}
	next[peerKey] = st
	w.remotePeerLibs.Set(next)
}

func sameRemoteLibrary(lib connect.Library, id, path string) bool {
	if path != "" && strings.TrimSpace(lib.Path) != "" && strings.TrimSpace(lib.Path) == strings.TrimSpace(path) {
		return true
	}
	if id != "" && strings.TrimSpace(lib.ID) != "" && strings.TrimSpace(lib.ID) == strings.TrimSpace(id) {
		return true
	}
	return false
}

func (w *Workspace) PeerLibrariesSnapshot() map[string]remotePeerLibrariesState {
	if w == nil || w.remotePeerLibs == nil {
		return nil
	}
	return w.remotePeerLibs.Get()
}

func (w *Workspace) RefreshAllPeerLibraries() {
	if w == nil {
		return
	}
	peers := w.collectKnownPeers()
	if len(peers) == 0 {
		return
	}
	if w.remotePeerLibs != nil {
		cur := w.remotePeerLibs.GetUntracked()
		next := make(map[string]remotePeerLibrariesState, len(cur)+len(peers))
		for k, v := range cur {
			next[k] = v
		}
		for _, rec := range peers {
			key := peerKeyForRecord(rec)
			st := next[key]
			st.PeerID = key
			if st.HostName == "" {
				st.HostName = rec.Name
			}
			st.Loading = true
			st.Err = ""
			next[key] = st
		}
		w.remotePeerLibs.Set(next)
	}

	devName := "Bowerbird"
	if w.host != nil && w.host.PeerEnv().Device.Name != "" {
		devName = w.host.PeerEnv().Device.Name
	}

	run := func() {
		var wg sync.WaitGroup
		results := make([]remotePeerLibrariesState, len(peers))
		updatedPeers := make([]*connect.PeerRecord, len(peers))
		for i, rec := range peers {
			wg.Add(1)
			go func(idx int, p connect.PeerRecord) {
				defer wg.Done()
				key := peerKeyForRecord(p)
				client := connect.New(connect.Config{
					BaseURL:    p.BaseURL,
					Token:      p.Token,
					DeviceName: devName,
				})
				ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
				defer cancel()
				st := remotePeerLibrariesState{
					PeerID:    key,
					HostName:  p.Name,
					FetchedAt: time.Now(),
				}
				status, statusErr := client.Status(ctx)
				if statusErr != nil {
					st.Online = false
					st.Err = statusErr.Error()
					results[idx] = st
					return
				}
				st.Online = true
				if hn := strings.TrimSpace(status.HostName); hn != "" {
					st.HostName = hn
					if p.Name != hn {
						cp := p
						cp.Name = hn
						if strings.TrimSpace(status.Name) != "" {
							cp.LibraryName = strings.TrimSpace(status.Name)
						}
						updatedPeers[idx] = &cp
					}
				}
				libs, libErr := client.Libraries(ctx)
				if libErr != nil {
					if strings.TrimSpace(status.Name) != "" {
						libs = []connect.Library{{
							ID:        status.LibraryID,
							Name:      status.Name,
							Path:      status.LibraryPath,
							ItemCount: status.ItemCount,
							IsActive:  true,
						}}
					} else {
						st.Err = libErr.Error()
					}
				}
				st.Libraries = libs
				results[idx] = st
			}(i, rec)
		}
		wg.Wait()

		w.postUI(func() {
			if w.isDisposed() {
				return
			}
			for _, up := range updatedPeers {
				if up == nil {
					continue
				}
				if w.host != nil && w.host.PeerStore() != nil {
					_ = w.host.PeerStore().Upsert(*up)
				}
				if w.remotePeer != nil && peerKeyForRecord(*w.remotePeer) == peerKeyForRecord(*up) {
					cp := *w.remotePeer
					cp.Name = up.Name
					if up.LibraryName != "" {
						cp.LibraryName = up.LibraryName
					}
					w.remotePeer = &cp
				}
			}
			if w.remotePeerLibs != nil {
				cur := w.remotePeerLibs.GetUntracked()
				next := make(map[string]remotePeerLibrariesState, len(cur)+len(results))
				for k, v := range cur {
					next[k] = v
				}
				for _, res := range results {
					if !res.Online {
						if prev, ok := cur[res.PeerID]; ok && len(prev.Libraries) > 0 && len(res.Libraries) == 0 {
							res.Libraries = prev.Libraries
						}
					}
					next[res.PeerID] = res
				}
				w.remotePeerLibs.Set(next)
			}
		})
	}

	if w.syncLoad {
		run()
		return
	}
	go run()
}

func (w *Workspace) collectKnownPeers() []connect.PeerRecord {
	var out []connect.PeerRecord
	seen := make(map[string]bool)
	add := func(rec connect.PeerRecord) {
		key := peerKeyForRecord(rec)
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, rec)
	}
	if w.remotePeer != nil {
		add(*w.remotePeer)
	}
	if w.host != nil && w.host.PeerStore() != nil {
		for _, rec := range w.host.PeerStore().List() {
			add(rec)
		}
	}
	return out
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
		w.library.Set(remoteLibraryInfo(rec, nil, w.remoteActiveLibID, w.remoteActiveLibPath))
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
	w.remoteActiveLibID = ""
	w.remoteActiveLibPath = ""
	w.resetRemotePagination()
	if w.host != nil && w.host.PeerStore() != nil {
		_ = w.host.PeerStore().SetActive("")
	}
	w.clearLibraryState()
	w.RefreshAll()
	w.bumpPeerRev()
}

func fetchRemotePage(ctx context.Context, q remotePageQuery, offset, limit int) (connect.ItemsPage, error) {
	if q.client == nil {
		return connect.ItemsPage{}, nil
	}
	switch q.nav {
	case NavTrash:
		return q.client.Collection(ctx, "trash", offset, limit)
	case NavRecent:
		return q.client.Collection(ctx, "recent", offset, limit)
	case NavUntagged:
		return q.client.Collection(ctx, "untagged", offset, limit)
	case NavUncategorized:
		return q.client.Collection(ctx, "uncategorized", offset, limit)
	default:
		if strings.TrimSpace(q.query) != "" && q.client.QuerySupported() {
			return q.client.Query(ctx, q.query, q.sort, offset, limit)
		}
		spec := connect.QuerySpec{
			Search:   q.search,
			FolderID: q.folderID,
		}
		if len(q.filters.Types) > 0 {
			spec.Type = q.filters.Types[0]
		}
		if len(q.filters.Colors) > 0 {
			spec.Color = q.filters.Colors[0]
		}
		if len(q.filters.Orientations) > 0 {
			spec.Orientation = q.filters.Orientations[0]
		}
		return q.client.List(ctx, spec, q.sort, offset, limit)
	}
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

	pageSize := w.remotePageLimit()
	rq := remotePageQuery{
		seq:      seq,
		client:   client,
		peerURL:  peer.BaseURL,
		nav:      curNav,
		query:    req.Query,
		sort:     req.Sort,
		search:   search,
		folderID: curFolder,
		filters:  filters,
	}
	activeLibID := w.remoteActiveLibID
	activeLibPath := w.remoteActiveLibPath
	peerSnap := *peer

	run := func() {
		status, statusErr := client.Status(ctx)
		if statusErr != nil {
			log.Printf("[RemotePeer] status failed (%s): %v", peerSnap.BaseURL, statusErr)
		}
		if hn := strings.TrimSpace(status.HostName); hn != "" {
			peerSnap.Name = hn
		}
		if ln := strings.TrimSpace(status.Name); ln != "" {
			peerSnap.LibraryName = ln
		}
		lib := remoteLibraryInfo(peerSnap, &status, activeLibID, activeLibPath)

		remoteFolders, foldersErr := client.Folders(ctx)
		if foldersErr != nil {
			log.Printf("[RemotePeer] folders failed (%s): %v", peerSnap.BaseURL, foldersErr)
		}
		folders := mapConnectFolders(remoteFolders)
		folderIdx := applogic.NewFolderIndex(folders)

		remoteTags, tagsErr := client.Tags(ctx)
		if tagsErr != nil {
			log.Printf("[RemotePeer] tags failed (%s): %v", peerSnap.BaseURL, tagsErr)
		}
		tags := mapConnectTags(remoteTags)

		remoteStats, statsErr := client.Stats(ctx)
		if statsErr != nil {
			log.Printf("[RemotePeer] stats failed (%s): %v", peerSnap.BaseURL, statsErr)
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
			page, fetchErr = fetchRemotePage(ctx, rq, 0, pageSize)
			if fetchErr != nil {
				log.Printf("[RemotePeer] items failed (%s, nav=%s): %v", peerSnap.BaseURL, curNav, fetchErr)
			}
		}

		items := mapConnectItems(client, page.Items)
		total := page.Total
		if total < len(items) {
			total = len(items)
		}
		var totalSize int64
		for _, it := range items {
			totalSize += it.Size
		}

		apply := func() {
			if seq != w.loadSeq || w.isDisposed() {
				return
			}
			if statusErr == nil {
				if id := strings.TrimSpace(status.LibraryID); id != "" {
					w.remoteActiveLibID = id
				}
				if p := strings.TrimSpace(status.LibraryPath); p != "" {
					w.remoteActiveLibPath = p
				}
				if w.remotePeer != nil {
					cp := *w.remotePeer
					if peerSnap.Name != "" {
						cp.Name = peerSnap.Name
					}
					if peerSnap.LibraryName != "" {
						cp.LibraryName = peerSnap.LibraryName
					}
					w.remotePeer = &cp
					if w.host != nil && w.host.PeerStore() != nil {
						_ = w.host.PeerStore().Upsert(cp)
					}
				}
			}
			libChanged := (prevLib == nil) != (lib == nil) || (prevLib != nil && lib != nil && prevLib.ID != lib.ID)
			if libChanged {
				w.clearLibraryState()
			}
			w.remoteQuery = rq
			w.remoteLoadedCount = len(items)
			w.remoteTotalCount = total
			w.remoteLoadingMore = false
			w.remoteExhausted = fetchErr != nil || len(items) == 0 || (total > 0 && len(items) >= total)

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

func (w *Workspace) prefetchRemotePage(index int) {
	if w == nil || w.remoteClient == nil || w.remoteLoadingMore || w.remoteExhausted {
		return
	}
	loaded := w.remoteLoadedCount
	if loaded <= 0 {
		return
	}
	if w.remoteTotalCount > 0 && loaded >= w.remoteTotalCount {
		w.remoteExhausted = true
		return
	}
	pageSize := w.remotePageLimit()
	prefetchLead := min(remotePrefetchRemainingItems, max(4, pageSize/2))
	threshold := max(0, loaded-prefetchLead)
	if index < threshold {
		return
	}
	rq := w.remoteQuery
	if rq.client == nil || rq.seq != w.loadSeq {
		return
	}
	w.remoteLoadingMore = true
	offset := loaded

	run := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		page, err := fetchRemotePage(ctx, rq, offset, pageSize)
		nextItems := mapConnectItems(rq.client, page.Items)
		apply := func() {
			w.remoteLoadingMore = false
			if w.isDisposed() || rq.seq != w.loadSeq || w.remoteClient != rq.client {
				return
			}
			if err != nil {
				log.Printf("[RemotePeer] load more failed (%s, offset=%d): %v", rq.peerURL, offset, err)
				return
			}
			if len(nextItems) == 0 {
				w.remoteExhausted = true
				return
			}
			curItems := w.items.Get()
			seen := make(map[string]struct{}, len(curItems))
			for _, it := range curItems {
				seen[it.ID] = struct{}{}
			}
			merged := make([]core.Item, len(curItems), len(curItems)+len(nextItems))
			copy(merged, curItems)
			added := 0
			var addedSize int64
			for _, it := range nextItems {
				if _, dup := seen[it.ID]; dup {
					continue
				}
				seen[it.ID] = struct{}{}
				merged = append(merged, it)
				added++
				addedSize += it.Size
			}
			total := page.Total
			if total < len(merged) {
				total = len(merged)
			}
			if w.remoteTotalCount > total {
				total = w.remoteTotalCount
			}
			w.remoteLoadedCount = len(merged)
			w.remoteTotalCount = total
			if added == 0 || len(nextItems) < pageSize || (total > 0 && len(merged) >= total) {
				w.remoteExhausted = true
			}
			if added == 0 {
				return
			}
			w.itemIndexMu.Lock()
			w.itemIndexByID = nil
			w.itemIndexMu.Unlock()
			w.itemsCount.Store(int64(len(merged)))
			w.items.Set(merged)
			w.totalCount.Set(total)
			w.totalSize.Set(w.totalSize.Get() + addedSize)
			if w.pageTick != nil {
				w.pageTick.Set(w.pageTick.Get() + 1)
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

func (w *Workspace) hydrateRemoteItemDetail(base core.Item) {
	if w == nil || w.remoteClient == nil || base.ID == "" {
		return
	}
	client := w.remoteClient
	seq := w.loadSeq
	id := base.ID
	run := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		detail, err := client.Item(ctx, id)
		if err != nil {
			return
		}
		mapped := mapConnectItemDetail(client, detail, base)
		w.postUI(func() {
			if w.isDisposed() || seq != w.loadSeq || w.remoteClient != client {
				return
			}
			if cur := w.activeItem.Get(); cur == nil || cur.ID != id {
				return
			}
			cp := mapped
			w.activeItem.Set(&cp)
		})
	}
	if w.syncLoad {
		run()
		return
	}
	go run()
}

func mapConnectItemDetail(client *connect.Client, d connect.ItemDetail, fallback core.Item) core.Item {
	ext := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(d.Extension)), ".")
	if ext == "" {
		ext = fallback.Extension
	}
	out := core.Item{
		ID:            d.ID,
		Name:          d.Name,
		Filename:      d.Filename,
		Extension:     ext,
		Size:          d.Size,
		MimeType:      d.MimeType,
		Width:         d.Width,
		Height:        d.Height,
		DominantColor: d.DominantColor,
		Palette:       append([]string(nil), d.Palette...),
		Note:          d.Note,
		URL:           d.URL,
		Rating:        d.Rating,
		Prompt:        d.Prompt,
		Tags:          append([]string(nil), d.Tags...),
		Folders:       append([]string(nil), d.Folders...),
		Variants:      append([]string(nil), d.Variants...),
		VariantOf:     d.VariantOf,
		InTrash:       d.InTrash,
		TrashedAt:     d.TrashedAt,
		CreatedAt:     d.CreatedAt,
		ImportedAt:    d.ImportedAt,
		UpdatedAt:     d.UpdatedAt,
		HasThumbnail:  true,
		ItemPath:      d.ID,
		FilePath:      client.OriginalURL(d.ID),
	}
	if out.Name == "" {
		out.Name = fallback.Name
	}
	if out.Filename == "" {
		out.Filename = fallback.Filename
	}
	if out.Width == 0 {
		out.Width = fallback.Width
	}
	if out.Height == 0 {
		out.Height = fallback.Height
	}
	return out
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
