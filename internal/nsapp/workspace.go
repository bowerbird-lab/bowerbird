package nsapp

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"bowerbird/core"
	"bowerbird/internal/applogic"
	"bowerbird/internal/plugin"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

// Nav scopes understood by Workspace.nav.
const (
	NavAll           = "all"
	NavRecent        = "recent"
	NavUntagged      = "untagged"
	NavUncategorized = "uncategorized"
	NavTags          = "tags"
	NavTrash         = "trash"
	NavFolder        = "folder"
)

// PreviewExtension is the native component extension seam reserved for future
// nsgo/tsx plugin UI rendering inside Bowerbird's preview modal.
type PreviewExtension interface {
	ID() string
	CanRender(item core.Item) bool
	Render(cx *nsgocore.Scope, item core.Item) nsgocore.Node
}

// Workspace holds the reactive UI state, lazy page cache, history stack,
// thumbnail backfill scheduler, and core.Service coordinator for one window.
type Workspace struct {
	host *Host
	svc  *core.Service

	mu         sync.Mutex
	bound      bool
	syncLoad   bool
	extensions []PreviewExtension

	scope      *nsgocore.Scope
	searchRef  *nsgocore.Ref
	toaster    *ui.Toaster
	pageCache  *applogic.PageCache
	history    *applogic.HistoryStack
	folderIdx  *applogic.FolderIndex
	thumbQueue *applogic.ThumbBackfillQueue

	loadCancel context.CancelFunc
	loadSeq    int64
	restoring  bool

	prefs            *nsgocore.Signal[Prefs]
	nav              *nsgocore.Signal[string]
	folderID         *nsgocore.Signal[string]
	searchQuery      *nsgocore.Signal[string]
	sortOrder        *nsgocore.Signal[string]
	filters          *nsgocore.Signal[applogic.Filters]
	expandedVariants *nsgocore.Signal[map[string]bool]

	library        *nsgocore.Signal[*core.LibraryInfo]
	recentLibs     *nsgocore.Signal[[]core.LibraryRef]
	stats          *nsgocore.Signal[*core.WorkspaceStats]
	folders        *nsgocore.Signal[[]core.Folder]
	folderPreviews *nsgocore.Signal[map[string]core.FolderPreview]
	tags           *nsgocore.Signal[[]core.Tag]
	trashCount     *nsgocore.Signal[int]
	recentCount    *nsgocore.Signal[int]

	items      *nsgocore.Signal[[]core.Item]
	totalCount *nsgocore.Signal[int]
	totalSize  *nsgocore.Signal[int64]
	loading    *nsgocore.Signal[bool]
	pageTick   *nsgocore.Signal[int]
	historyVer *nsgocore.Signal[int]

	selectedIDs    *nsgocore.Signal[[]string]
	selectedAnchor *nsgocore.Signal[int]
	activeItem     *nsgocore.Signal[*core.Item]
	variantPrimary *nsgocore.Signal[*core.Item]
	variantItems   *nsgocore.Signal[[]core.Item]
	variantGroupID string

	previewOpen  *nsgocore.Signal[bool]
	previewIndex *nsgocore.Signal[int]
	previewZoom  *nsgocore.Signal[float64]

	createFolderOpen    *nsgocore.Signal[bool]
	createFolderParent  *nsgocore.Signal[string]
	folderNameDraft     *nsgocore.Signal[string]
	renameFolderOpen    *nsgocore.Signal[bool]
	renameFolderID      *nsgocore.Signal[string]
	createTagOpen       *nsgocore.Signal[bool]
	tagNameDraft        *nsgocore.Signal[string]
	createLibOpen       *nsgocore.Signal[bool]
	newLibName          *nsgocore.Signal[string]
	newLibParentDir     *nsgocore.Signal[string]
	emptyTrashAlertOpen *nsgocore.Signal[bool]
	folderDeletePending *nsgocore.Signal[*applogic.PendingFolderDelete]
	expandedFolders     *nsgocore.Signal[map[string]bool]

	draggingItemIDs  []string
	dragPreviews     map[string]*dragPreview
	dragPreviewOrder []string
}

// NewWorkspace constructs a Workspace bound to host and svc. Signals are
// lazily created when Bind(cx) runs during the first render pass.
func NewWorkspace(host *Host, svc *core.Service) *Workspace {
	syncMode := host == nil || host.syncLoad
	return &Workspace{
		host:      host,
		svc:       svc,
		syncLoad:  syncMode,
		searchRef: &nsgocore.Ref{},
		pageCache: applogic.NewPageCache(),
		history:   applogic.NewHistoryStack(),
		folderIdx: applogic.NewFolderIndex(nil),
	}
}

// RegisterPreviewExtension registers a native preview renderer extension.
func (w *Workspace) RegisterPreviewExtension(ext PreviewExtension) {
	if ext == nil {
		return
	}
	w.mu.Lock()
	w.extensions = append(w.extensions, ext)
	w.mu.Unlock()
}

// PreviewExtensions returns a snapshot of registered preview extensions.
func (w *Workspace) PreviewExtensions() []PreviewExtension {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.extensions)
}

// FolderIndex returns the cached hierarchical folder lookup index.
func (w *Workspace) FolderIndex() *applogic.FolderIndex {
	if w.folderIdx == nil {
		return applogic.NewFolderIndex(nil)
	}
	return w.folderIdx
}

// Bind initializes workspace signals on cx and performs the initial load.
func (w *Workspace) Bind(cx *nsgocore.Scope) {
	w.mu.Lock()
	if w.bound {
		w.mu.Unlock()
		return
	}
	w.bound = true
	w.scope = cx
	w.mu.Unlock()

	if w.host != nil {
		w.host.BindScope(cx)
	}
	p := DefaultPrefs()
	if w.host != nil {
		p = w.host.PrefsSnapshot()
	}

	w.toaster = ui.NewToaster(cx)
	w.prefs = nsgocore.NewSignalFunc(cx, p, nil)
	w.nav = nsgocore.NewSignal(cx, NavAll)
	w.folderID = nsgocore.NewSignal(cx, "")
	w.searchQuery = nsgocore.NewSignal(cx, "")
	w.sortOrder = nsgocore.NewSignal(cx, p.SortOrder)
	w.filters = nsgocore.NewSignalFunc(cx, applogic.Filters{}, nil)
	w.expandedVariants = nsgocore.NewSignalFunc(cx, map[string]bool{}, nil)

	w.library = nsgocore.NewSignal[*core.LibraryInfo](cx, nil)
	w.recentLibs = nsgocore.NewSignalFunc[[]core.LibraryRef](cx, nil, nil)
	w.stats = nsgocore.NewSignal[*core.WorkspaceStats](cx, &core.WorkspaceStats{})
	w.folders = nsgocore.NewSignalFunc[[]core.Folder](cx, nil, nil)
	w.folderPreviews = nsgocore.NewSignalFunc[map[string]core.FolderPreview](cx, nil, nil)
	w.tags = nsgocore.NewSignalFunc[[]core.Tag](cx, nil, nil)
	w.trashCount = nsgocore.NewSignal(cx, 0)
	w.recentCount = nsgocore.NewSignal(cx, 0)

	w.items = nsgocore.NewSignalFunc[[]core.Item](cx, nil, nil)
	w.totalCount = nsgocore.NewSignal(cx, 0)
	w.totalSize = nsgocore.NewSignal(cx, int64(0))
	w.loading = nsgocore.NewSignal(cx, false)
	w.pageTick = nsgocore.NewSignal(cx, 0)
	w.historyVer = nsgocore.NewSignal(cx, 0)

	w.selectedIDs = nsgocore.NewSignalFunc[[]string](cx, nil, nil)
	w.selectedAnchor = nsgocore.NewSignal(cx, -1)
	w.activeItem = nsgocore.NewSignal[*core.Item](cx, nil)
	w.variantPrimary = nsgocore.NewSignal[*core.Item](cx, nil)
	w.variantItems = nsgocore.NewSignalFunc[[]core.Item](cx, nil, nil)

	w.previewOpen = nsgocore.NewSignal(cx, false)
	w.previewIndex = nsgocore.NewSignal(cx, 0)
	w.previewZoom = nsgocore.NewSignal(cx, 1.0)

	w.createFolderOpen = nsgocore.NewSignal(cx, false)
	w.createFolderParent = nsgocore.NewSignal(cx, "")
	w.folderNameDraft = nsgocore.NewSignal(cx, "")
	w.renameFolderOpen = nsgocore.NewSignal(cx, false)
	w.renameFolderID = nsgocore.NewSignal(cx, "")
	w.createTagOpen = nsgocore.NewSignal(cx, false)
	w.tagNameDraft = nsgocore.NewSignal(cx, "")
	w.createLibOpen = nsgocore.NewSignal(cx, false)
	w.newLibName = nsgocore.NewSignal(cx, "My Library")
	w.newLibParentDir = nsgocore.NewSignal(cx, "")
	w.emptyTrashAlertOpen = nsgocore.NewSignal(cx, false)
	w.folderDeletePending = nsgocore.NewSignal[*applogic.PendingFolderDelete](cx, nil)
	w.expandedFolders = nsgocore.NewSignalFunc(cx, map[string]bool{}, nil)

	var pluginHost *plugin.Host
	if w.host != nil {
		pluginHost = w.host.pluginHost
	}
	w.thumbQueue = applogic.NewThumbBackfillQueue(applogic.ThumbBackfillConfig{
		Service:    w.svc,
		PluginHost: pluginHost,
		Post:       w.postUI,
		OnUpdated:  w.applyThumbnailUpdate,
	})

	if w.host != nil {
		unsub := w.host.Subscribe(func(name string, _ any) {
			switch name {
			case core.LibraryOpenedEvent, core.LibraryClosedEvent, "library-updated", "items-updated", "folders-updated", "tags-updated":
				w.RefreshAll()
			}
		})
		cx.Cleanup(unsub)
	}

	cx.Cleanup(func() {
		if w.loadCancel != nil {
			w.loadCancel()
		}
		if w.thumbQueue != nil {
			w.thumbQueue.Reset()
		}
	})

	w.history.Record(applogic.HistoryEntry{
		Nav:       NavAll,
		SortOrder: p.SortOrder,
	})
	w.RefreshAll()
}

func (w *Workspace) postUI(fn func()) {
	if fn == nil {
		return
	}
	if w.syncLoad || w.host == nil {
		fn()
		return
	}
	w.host.Post(fn)
}

// PopupMenu presents a native context menu owned by Workspace's persistent scope
// so menu callbacks stay alive across reactive Dynamic rebuilds.
func (w *Workspace) PopupMenu(items []desktop.MenuItem, at nsgocore.Point) {
	if w == nil || w.scope == nil || len(items) == 0 {
		return
	}
	desktop.PopupMenu(w.scope, items, at, nil)
}

// Toast displays an in-window toast notification.
func (w *Workspace) Toast(kind ui.ToastType, title string) {
	if w.toaster == nil || title == "" {
		return
	}
	content := ui.ToastContent{Type: kind, Title: title}
	if liquidGlassEnabled(w.scope, w.host, w) {
		content.StyleFunc = func() nsgocore.Style { return glassPopoverStyle(w.scope, 14) }
	}
	w.toaster.Show(content)
}

// Navigate switches the workspace scope, records history, clears stale
// selection, and refreshes the gallery without re-querying folder trees.
func (w *Workspace) Navigate(nav, folderID string) {
	if nav == "" {
		nav = NavAll
	}
	if nav == NavFolder && folderID == "" {
		return
	}
	w.nav.Set(nav)
	w.folderID.Set(folderID)
	w.selectedIDs.Set(nil)
	w.selectedAnchor.Set(-1)
	w.activeItem.Set(nil)
	w.variantPrimary.Set(nil)
	w.variantItems.Set(nil)
	w.variantGroupID = ""
	w.previewOpen.Set(false)
	if !w.restoring {
		w.recordHistory()
	}
	if nav == NavTags {
		w.folderPreviews.Set(nil)
		w.RefreshTags()
		return
	}
	w.RefreshWorkspace()
}

// OpenTagFilter navigates to All filtered by tag name.
func (w *Workspace) OpenTagFilter(tagName string) {
	w.restoring = true
	w.nav.Set(NavAll)
	w.folderID.Set("")
	w.searchQuery.Set(quoteFilterToken("tag", tagName))
	w.selectedIDs.Set(nil)
	w.selectedAnchor.Set(-1)
	w.activeItem.Set(nil)
	w.previewOpen.Set(false)
	w.restoring = false
	w.recordHistory()
	w.RefreshWorkspace()
}

// SetNav switches top-level sidebar destinations cleanly (backwards-compatible helper).
func (w *Workspace) SetNav(target string) {
	switch {
	case strings.HasPrefix(target, "folder:"):
		w.Navigate(NavFolder, strings.TrimPrefix(target, "folder:"))
	case strings.HasPrefix(target, "tag:"):
		w.OpenTagFilter(strings.TrimPrefix(target, "tag:"))
	default:
		w.Navigate(target, "")
	}
}

// SetSearch updates free-text search and triggers a workspace query.
func (w *Workspace) SetSearch(q string) {
	w.searchQuery.Set(q)
	w.RefreshWorkspace()
}

// SetFilters mutates the multi-facet filters signal, records history, and queries.
func (w *Workspace) SetFilters(fn func(*applogic.Filters)) {
	cur := applogic.CloneFilters(w.filters.Get())
	fn(&cur)
	w.filters.Set(cur)
	if !w.restoring {
		w.recordHistory()
	}
	w.RefreshWorkspace()
}

// ClearFilters resets search query and all facet filters.
func (w *Workspace) ClearFilters() {
	w.searchQuery.Set("")
	w.filters.Set(applogic.Filters{})
	w.recordHistory()
	w.RefreshWorkspace()
}

// ToggleColorFilter toggles a color swatch filter inside Filters.Colors.
func (w *Workspace) ToggleColorFilter(hex string) {
	hex = strings.TrimSpace(hex)
	w.SetFilters(func(f *applogic.Filters) {
		if len(f.Colors) > 0 && strings.EqualFold(f.Colors[0], hex) {
			f.SetSingleValue(applogic.FilterColor, "")
		} else {
			f.SetSingleValue(applogic.FilterColor, hex)
		}
	})
}

// CanGoBack reports whether the history stack has a previous entry.
func (w *Workspace) CanGoBack() bool {
	if w.historyVer != nil {
		_ = w.historyVer.Get()
	}
	return w.history != nil && w.history.CanBack()
}

// CanGoForward reports whether the history stack has a forward entry.
func (w *Workspace) CanGoForward() bool {
	if w.historyVer != nil {
		_ = w.historyVer.Get()
	}
	return w.history != nil && w.history.CanForward()
}

// GoHistory moves backward (-1) or forward (+1) in navigation history.
func (w *Workspace) GoHistory(delta int) {
	if w.history == nil {
		return
	}
	entry, ok := w.history.Step(delta)
	if !ok {
		return
	}
	w.restoring = true
	w.nav.Set(entry.Nav)
	w.folderID.Set(entry.FolderID)
	w.searchQuery.Set(entry.Query)
	w.filters.Set(applogic.CloneFilters(entry.Filters))
	if entry.SortOrder != "" && entry.SortOrder != w.sortOrder.Get() {
		w.sortOrder.Set(entry.SortOrder)
	}
	w.selectedIDs.Set(nil)
	w.activeItem.Set(nil)
	w.previewOpen.Set(false)
	w.restoring = false
	if w.historyVer != nil {
		w.historyVer.Set(w.historyVer.Get() + 1)
	}
	if entry.Nav == NavTags {
		w.RefreshTags()
	} else {
		w.RefreshWorkspace()
	}
}

func (w *Workspace) recordHistory() {
	if w.history == nil {
		return
	}
	activeID := ""
	if active := w.activeItem.Get(); active != nil {
		activeID = active.ID
	}
	w.history.Record(applogic.HistoryEntry{
		Nav:        w.nav.Get(),
		FolderID:   w.folderID.Get(),
		Query:      w.searchQuery.Get(),
		Filters:    w.filters.Get(),
		SortOrder:  w.sortOrder.Get(),
		SelectedID: activeID,
	})
	if w.historyVer != nil {
		w.historyVer.Set(w.historyVer.Get() + 1)
	}
}

// BuildQuery compiles nav, search query, and multi-facet Filters into core.ParseQuery syntax.
func (w *Workspace) BuildQuery() string {
	return applogic.BuildQueryString(w.nav.Get(), w.searchQuery.Get(), w.filters.Get())
}

// FolderScopeIDs returns recursive folder IDs when viewing NavFolder.
func (w *Workspace) FolderScopeIDs() []string {
	if w.nav.Get() != NavFolder || w.folderID.Get() == "" {
		return nil
	}
	return w.FolderIndex().ScopeIDs(w.folderID.Get(), w.prefs.Get().IncludeSubs)
}

func (w *Workspace) buildRequest(ctx context.Context) applogic.WorkspaceRequest {
	activeID := ""
	if active := w.activeItem.Get(); active != nil {
		activeID = active.ID
	}
	return applogic.WorkspaceRequest{
		Context:     ctx,
		Query:       w.BuildQuery(),
		Sort:        w.sortOrder.Get(),
		Scope:       w.FolderScopeIDs(),
		Unrated:     w.filters.Get().Unrated,
		Trash:       w.nav.Get() == NavTrash,
		Recent:      w.nav.Get() == NavRecent,
		ActiveID:    activeID,
		Expanded:    w.snapshotExpandedVariants(),
		VariantMode: w.prefs.Get().VariantDisplayMode,
	}
}

func (w *Workspace) snapshotExpandedVariants() map[string]bool {
	cur := w.expandedVariants.Get()
	if len(cur) == 0 {
		return nil
	}
	out := make(map[string]bool, len(cur))
	for k, v := range cur {
		if v {
			out[k] = true
		}
	}
	return out
}

// Refresh is kept as an alias for RefreshAll for compatibility.
func (w *Workspace) Refresh() {
	w.RefreshAll()
}

// RefreshTags reloads only tags metadata from core.Service.
func (w *Workspace) RefreshTags() {
	if w.svc == nil || !w.bound {
		return
	}
	if w.syncLoad {
		if tags, err := w.svc.GetTags(); err == nil {
			w.tags.Set(tags)
		}
		return
	}
	go func() {
		tags, err := w.svc.GetTags()
		if err == nil {
			w.postUI(func() { w.tags.Set(tags) })
		}
	}()
}

// RefreshAll reloads library metadata, folders (rebuilding FolderIndex), tags,
// workspace stats, counts, and the filtered workspace items.
func (w *Workspace) RefreshAll() {
	if w.svc == nil || !w.bound {
		return
	}
	if w.loadCancel != nil {
		w.loadCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.loadCancel = cancel
	w.loadSeq++
	seq := w.loadSeq
	w.loading.Set(true)

	req := w.buildRequest(ctx)
	curNav := w.nav.Get()
	curFolder := w.folderID.Get()
	prevLib := w.library.Get()

	run := func() {
		lib, _ := w.svc.GetActiveLibrary()
		recentLibs := w.svc.GetRecentLibraryRefs()
		var (
			folders     []core.Folder
			folderIdx   = applogic.NewFolderIndex(nil)
			tags        []core.Tag
			stats       = core.WorkspaceStats{TopColors: []string{}}
			trashCnt    int
			recentCnt   int
			previews    map[string]core.FolderPreview
			items       []core.Item
			total       int
			totalSize   int64
			active      *core.Item
			fetchErr    error
		)
		if lib != nil {
			folders, _ = w.svc.GetFolders()
			folderIdx = applogic.NewFolderIndex(folders)
			tags, _ = w.svc.GetTags()
			if st, err := w.svc.GetWorkspaceStats(req.Sort); err == nil && st != nil {
				stats = *st
			}
			trashCnt, _ = w.svc.GetTrashCount()
			if rids, err := w.svc.GetRecentlyUsedIDs(); err == nil {
				recentCnt = len(rids)
			}
			previews = fetchFolderPreviews(w.svc, folderIdx, curNav, curFolder, req.Sort)
			items, total, totalSize, active, fetchErr = applogic.FetchWorkspace(w.svc, req)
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
			w.recentLibs.Set(recentLibs)
			w.syncLibraryOrder(recentLibs, lib)
			w.folders.Set(folders)
			w.folderIdx = folderIdx
			w.tags.Set(tags)
			stCopy := stats
			w.stats.Set(&stCopy)
			w.trashCount.Set(trashCnt)
			w.recentCount.Set(recentCnt)
			w.folderPreviews.Set(previews)
			w.setItemsResult(items, total, totalSize)
			w.loading.Set(false)
			if !libChanged && active != nil {
				w.activeItem.Set(active)
			}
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

// RefreshWorkspace reloads ONLY workspace items and subfolder previews while
// reusing cached FolderIndex and sidebar aggregates for snappy 47k-item filtering.
func (w *Workspace) RefreshWorkspace() {
	if w.svc == nil || !w.bound {
		return
	}
	if w.library.Get() == nil {
		w.RefreshAll()
		return
	}
	if w.loadCancel != nil {
		w.loadCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.loadCancel = cancel
	w.loadSeq++
	seq := w.loadSeq
	w.loading.Set(true)

	req := w.buildRequest(ctx)
	curNav := w.nav.Get()
	curFolder := w.folderID.Get()
	idx := w.FolderIndex()

	run := func() {
		previews := fetchFolderPreviews(w.svc, idx, curNav, curFolder, req.Sort)
		items, total, totalSize, active, fetchErr := applogic.FetchWorkspace(w.svc, req)
		apply := func() {
			if seq != w.loadSeq {
				return
			}
			w.folderPreviews.Set(previews)
			w.setItemsResult(items, total, totalSize)
			w.loading.Set(false)
			if active != nil {
				w.activeItem.Set(active)
			}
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

func (w *Workspace) clearLibraryState() {
	w.selectedIDs.Set(nil)
	w.selectedAnchor.Set(-1)
	w.activeItem.Set(nil)
	w.variantPrimary.Set(nil)
	w.variantItems.Set(nil)
	w.variantGroupID = ""
	w.previewOpen.Set(false)
	w.filters.Set(applogic.Filters{})
	w.searchQuery.Set("")
	w.nav.Set(NavAll)
	w.folderID.Set("")
	w.history.Clear()
	w.history.Record(applogic.HistoryEntry{Nav: NavAll, SortOrder: w.sortOrder.Get()})
	if w.historyVer != nil {
		w.historyVer.Set(w.historyVer.Get() + 1)
	}
	if w.thumbQueue != nil {
		w.thumbQueue.Reset()
	}
}

func (w *Workspace) setItemsResult(items []core.Item, total int, totalSize int64) {
	firstHydrated := len(items) > 0 && items[0].FilePath != ""
	w.pageCache.Reset(firstHydrated)
	w.items.Set(items)
	w.totalCount.Set(total)
	w.totalSize.Set(totalSize)
	if w.pageTick != nil {
		w.pageTick.Set(w.pageTick.Get() + 1)
	}
	if !w.syncLoad && w.thumbQueue != nil && len(items) > 0 {
		end := min(len(items), applogic.WorkspacePageSize)
		w.thumbQueue.Backfill(items[:end])
	}
}

// ItemAt returns items[index] and triggers lazy page hydration when scrolled past
// the currently hydrated WorkspacePageSize pages.
func (w *Workspace) ItemAt(index int) core.Item {
	items := w.items.Get()
	if index < 0 || index >= len(items) {
		return core.Item{}
	}
	item := items[index]
	if w.svc != nil && w.pageCache != nil {
		page := index / applogic.WorkspacePageSize
		if !w.pageCache.HasPage(page) && w.pageCache.CanRequest(page) {
			w.requestItemPage(page, items)
		}
	}
	return item
}

func (w *Workspace) requestItemPage(page int, items []core.Item) {
	start := page * applogic.WorkspacePageSize
	if start >= len(items) {
		return
	}
	end := min(start+applogic.WorkspacePageSize, len(items))
	ids := make([]string, end-start)
	for i := range ids {
		ids[i] = items[start+i].ID
	}
	w.pageCache.MarkPending(page)
	seq := w.loadSeq

	run := func() {
		cards, err := w.svc.GetWorkspaceCards(ids)
		apply := func() {
			stillCurrent := seq == w.loadSeq
			w.pageCache.CompletePending(page, stillCurrent)
			if !stillCurrent || err != nil {
				return
			}
			curItems := w.items.Get()
			w.pageCache.StorePage(page, curItems, cards)
			if w.pageTick != nil {
				w.pageTick.Set(w.pageTick.Get() + 1)
			}
			if !w.syncLoad && w.thumbQueue != nil {
				w.thumbQueue.Backfill(cards)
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

func (w *Workspace) applyThumbnailUpdate(updated *core.Item) {
	if updated == nil {
		return
	}
	items := w.items.Get()
	changed := false
	for i := range items {
		if items[i].ID == updated.ID {
			items[i] = *updated
			changed = true
			break
		}
	}
	if !changed {
		return
	}
	if active := w.activeItem.Get(); active != nil && active.ID == updated.ID {
		cp := *updated
		w.activeItem.Set(&cp)
	}
	if w.pageTick != nil {
		w.pageTick.Set(w.pageTick.Get() + 1)
	}
}

func fetchFolderPreviews(svc *core.Service, idx *applogic.FolderIndex, nav, folderID, sortOrder string) map[string]core.FolderPreview {
	if svc == nil || nav != NavFolder || folderID == "" || idx == nil {
		return nil
	}
	children := idx.Children[folderID]
	if len(children) == 0 {
		return nil
	}
	previews, err := svc.GetFolderPreviews(idx.PreviewGroups(folderID), sortOrder)
	if err != nil {
		return nil
	}
	out := make(map[string]core.FolderPreview, len(children))
	for i, child := range children {
		if i < len(previews) {
			out[child.ID] = previews[i]
		}
	}
	return out
}

// SelectItem updates selection state with single, additive (Cmd/Ctrl), or range
// (Shift) semantics and hydrates single selection into activeItem.
func (w *Workspace) SelectItem(id string, additive bool, rangeSelect ...bool) {
	if id == "" {
		w.ClearSelection()
		return
	}
	isRange := len(rangeSelect) > 0 && rangeSelect[0]
	items := w.items.Get()
	clickedIdx := -1
	for i, it := range items {
		if it.ID == id {
			clickedIdx = i
			break
		}
	}

	var next []string
	switch {
	case isRange && clickedIdx >= 0 && w.selectedAnchor.Get() >= 0 && w.selectedAnchor.Get() < len(items):
		lo, hi := w.selectedAnchor.Get(), clickedIdx
		if lo > hi {
			lo, hi = hi, lo
		}
		next = make([]string, 0, hi-lo+1)
		for i := lo; i <= hi; i++ {
			next = append(next, items[i].ID)
		}
	case additive:
		cur := slices.Clone(w.selectedIDs.Get())
		if idx := slices.Index(cur, id); idx >= 0 {
			next = slices.Delete(cur, idx, idx+1)
		} else {
			next = append(cur, id)
		}
		if clickedIdx >= 0 {
			w.selectedAnchor.Set(clickedIdx)
		}
	default:
		next = []string{id}
		if clickedIdx >= 0 {
			w.selectedAnchor.Set(clickedIdx)
		}
	}

	w.selectedIDs.Set(next)
	if len(next) == 1 && w.svc != nil {
		if item, err := w.svc.GetItem(next[0]); err == nil && item != nil {
			w.activeItem.Set(item)
			w.LoadVariantGroup(item.ID)
			return
		}
		for _, it := range items {
			if it.ID == next[0] {
				cp := it
				w.activeItem.Set(&cp)
				w.LoadVariantGroup(cp.ID)
				return
			}
		}
	} else {
		w.activeItem.Set(nil)
		w.variantPrimary.Set(nil)
		w.variantItems.Set(nil)
		w.variantGroupID = ""
	}
}

// SelectAll selects all currently loaded workspace items.
func (w *Workspace) SelectAll() {
	items := w.items.Get()
	if len(items) == 0 {
		return
	}
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.ID
	}
	w.selectedIDs.Set(ids)
	if len(ids) == 1 {
		w.SelectItem(ids[0], false)
	} else {
		w.activeItem.Set(nil)
	}
}

// ClearSelection deselects all items.
func (w *Workspace) ClearSelection() {
	w.selectedIDs.Set(nil)
	w.selectedAnchor.Set(-1)
	w.activeItem.Set(nil)
	w.variantPrimary.Set(nil)
	w.variantItems.Set(nil)
	w.variantGroupID = ""
}

// IsSelected reports whether id is currently selected.
func (w *Workspace) IsSelected(id string) bool {
	return slices.Contains(w.selectedIDs.Get(), id)
}

// SetSelection replaces the current selection with ids (in order) and updates
// activeItem when exactly one item is selected.
func (w *Workspace) SetSelection(ids []string) {
	if len(ids) == 0 {
		w.ClearSelection()
		return
	}
	w.selectedIDs.Set(ids)
	if len(ids) == 1 && w.svc != nil {
		if item, err := w.svc.GetItem(ids[0]); err == nil && item != nil {
			w.activeItem.Set(item)
			w.LoadVariantGroup(item.ID)
			return
		}
		for _, it := range w.items.Get() {
			if it.ID == ids[0] {
				cp := it
				w.activeItem.Set(&cp)
				w.LoadVariantGroup(cp.ID)
				return
			}
		}
	} else {
		w.activeItem.Set(nil)
		w.variantPrimary.Set(nil)
		w.variantItems.Set(nil)
		w.variantGroupID = ""
	}
}

// DragItemIDs returns the item IDs a drag anchored at anchorID carries: the
// whole selection in gallery order when anchorID is part of a multi-selection,
// otherwise just anchorID.
func (w *Workspace) DragItemIDs(anchorID string) []string {
	if anchorID == "" {
		return nil
	}
	sel := w.selectedIDs.Get()
	if len(sel) <= 1 || !slices.Contains(sel, anchorID) {
		return []string{anchorID}
	}
	selectedSet := make(map[string]bool, len(sel))
	for _, id := range sel {
		selectedSet[id] = true
	}
	items := w.items.Get()
	ids := make([]string, 0, len(sel))
	for _, it := range items {
		if selectedSet[it.ID] {
			ids = append(ids, it.ID)
		}
	}
	if len(ids) == 0 {
		return []string{anchorID}
	}
	return ids
}

// StartItemDrag starts a native OS file drag session for the item(s) anchored
// at anchorID, carrying all selected files when anchorID is in a multi-selection.
func (w *Workspace) StartItemDrag(anchorID string) bool {
	if w == nil || w.svc == nil || anchorID == "" {
		return false
	}
	ids := w.DragItemIDs(anchorID)
	if len(ids) == 0 {
		return false
	}
	var dragItems []core.Item
	if loaded, err := w.svc.GetWorkspaceItems(ids); err == nil && len(loaded) > 0 {
		byID := make(map[string]core.Item, len(loaded))
		for _, it := range loaded {
			byID[it.ID] = it
		}
		for _, id := range ids {
			if it, ok := byID[id]; ok {
				dragItems = append(dragItems, it)
			}
		}
	}
	if len(dragItems) == 0 {
		for _, id := range ids {
			if it, err := w.svc.GetItem(id); err == nil && it != nil {
				dragItems = append(dragItems, *it)
			}
		}
	}
	paths := make([]string, 0, len(dragItems))
	for _, it := range dragItems {
		if it.FilePath != "" {
			paths = append(paths, it.FilePath)
		}
	}
	if len(paths) == 0 {
		return false
	}

	copied := slices.Clone(ids)
	go func() {
		if err := w.svc.RecordRecentlyUsed(copied); err == nil {
			if recentIDs, err := w.svc.GetRecentlyUsedIDs(); err == nil {
				w.postUI(func() { w.recentCount.Set(len(recentIDs)) })
			}
		}
	}()

	var previewPNG []byte
	var hx, hy float64
	if p := w.dragPreviewFor(dragItems); p != nil {
		previewPNG = p.png
		hx = float64(p.hotspot.X)
		hy = float64(p.hotspot.Y)
	}

	w.draggingItemIDs = copied
	core.LogDragTrace("nsapp-start-drag", fmt.Sprintf("ids=%v paths=%v previewBytes=%d", copied, paths, len(previewPNG)))
	err := core.StartNativeFilesDrag(paths, previewPNG, hx, hy, func() {
		w.postUI(func() {
			w.draggingItemIDs = nil
		})
	})
	if err != nil {
		core.LogDragTrace("nsapp-start-drag-err", err.Error())
		w.draggingItemIDs = nil
		return false
	}
	return true
}

// CopySelected copies the selected items' files to the system clipboard.
func (w *Workspace) CopySelected() {
	if w == nil || w.svc == nil {
		return
	}
	sel := w.selectedIDs.Get()
	if len(sel) == 0 {
		if active := w.activeItem.Get(); active != nil {
			sel = []string{active.ID}
		}
	}
	if len(sel) == 0 {
		return
	}
	if err := w.svc.CopyItemsToClipboard(sel); err != nil {
		w.Toast(ui.ToastError, err.Error())
		return
	}
	if w.host != nil {
		w.Toast(ui.ToastInfo, w.host.Translator().T("common.copied"))
	}
}

// TakeInternalItemDrag returns and clears the active in-app dragged item IDs
// if a drag started from inside Bowerbird.
func (w *Workspace) TakeInternalItemDrag() []string {
	if len(w.draggingItemIDs) == 0 {
		return nil
	}
	ids := slices.Clone(w.draggingItemIDs)
	w.draggingItemIDs = nil
	return ids
}

// MoveItemsToFolder moves items into targetFolderID, removing them from the
// currently viewed folder when dragging out of a folder view.
func (w *Workspace) MoveItemsToFolder(ids []string, targetFolderID string) {
	if w.svc == nil || targetFolderID == "" || len(ids) == 0 {
		return
	}
	fromFolderID := ""
	if w.nav.Get() == NavFolder {
		fromFolderID = w.folderID.Get()
	}
	for _, id := range ids {
		_ = w.svc.MoveItemToFolder(id, fromFolderID, targetFolderID)
	}
	w.RefreshAll()
}

// LinkItemsAsVariants links draggedIDs as variants of targetID.
func (w *Workspace) LinkItemsAsVariants(targetID string, draggedIDs []string) {
	if w.svc == nil || targetID == "" || len(draggedIDs) == 0 {
		return
	}
	variants := make([]string, 0, len(draggedIDs))
	for _, id := range draggedIDs {
		if id != "" && id != targetID {
			variants = append(variants, id)
		}
	}
	if len(variants) == 0 {
		return
	}
	updated, err := w.svc.LinkVariants(targetID, variants)
	if err != nil {
		w.Toast(ui.ToastError, err.Error())
		return
	}
	if updated != nil {
		w.SelectItem(updated.ID, false)
	}
	if w.host != nil {
		w.Toast(ui.ToastSuccess, w.host.Translator().T("variants.grouped"))
	}
	w.RefreshAll()
}

// AddVariantFiles attaches dropped local files as variants of parentID.
func (w *Workspace) AddVariantFiles(parentID string, paths []string) {
	if w.svc == nil || parentID == "" || len(paths) == 0 {
		return
	}
	var lastErr error
	added := 0
	for _, p := range paths {
		if _, err := w.svc.AddVariantFromFile(parentID, p); err != nil {
			lastErr = err
		} else {
			added++
		}
	}
	if lastErr != nil && added == 0 {
		w.Toast(ui.ToastError, lastErr.Error())
		return
	}
	if w.host != nil {
		w.Toast(ui.ToastSuccess, w.host.Translator().T("variants.added"))
	}
	w.RefreshAll()
}

// ImportPathsToFolder imports external files and assigns them to folderID.
func (w *Workspace) ImportPathsToFolder(paths []string, folderID string) {
	if w.svc == nil || len(paths) == 0 {
		return
	}
	imported, err := w.svc.ImportFiles(paths)
	if err != nil {
		w.Toast(ui.ToastError, err.Error())
		return
	}
	if folderID != "" {
		for _, it := range imported {
			_ = w.svc.AddItemToFolder(it.ID, folderID)
		}
	}
	w.RefreshAll()
	if w.host != nil {
		tr := w.host.Translator()
		if len(imported) == 1 {
			w.Toast(ui.ToastSuccess, tr.Tf("importing.importedAssets_one", map[string]any{"count": 1}))
		} else {
			w.Toast(ui.ToastSuccess, tr.Tf("importing.importedAssets_other", map[string]any{"count": len(imported)}))
		}
	}
}

// FolderCanNest reports whether parentID is outside folderID's subtree.
func (w *Workspace) FolderCanNest(folderID, parentID string) bool {
	return w.FolderIndex().CanNest(folderID, parentID)
}

// ReorderFolder moves draggedID before or after targetID among their shared siblings.
func (w *Workspace) ReorderFolder(draggedID, targetID string, after bool) {
	if w.svc == nil || draggedID == "" || targetID == "" || draggedID == targetID {
		return
	}
	idx := w.FolderIndex()
	dragged, ok := idx.ByID[draggedID]
	if !ok {
		return
	}
	siblings := idx.Children[dragged.ParentID]
	next := make([]string, 0, len(siblings))
	found := false
	for _, s := range siblings {
		if s.ID == draggedID {
			found = true
			continue
		}
		next = append(next, s.ID)
	}
	if !found {
		return
	}
	at := -1
	for i, id := range next {
		if id == targetID {
			at = i
			break
		}
	}
	if at < 0 {
		return
	}
	if after {
		at++
	}
	next = append(next, "")
	copy(next[at+1:], next[at:])
	next[at] = draggedID
	if err := w.svc.SetFolderOrder(dragged.ParentID, next); err != nil {
		w.Toast(ui.ToastError, err.Error())
		return
	}
	w.RefreshAll()
}

// MoveFolderToParent reparents folderID under parentID (or root when parentID == "").
func (w *Workspace) MoveFolderToParent(folderID, parentID string) {
	if w.svc == nil || folderID == "" || folderID == parentID || !w.FolderCanNest(folderID, parentID) {
		return
	}
	if err := w.svc.MoveFolder(folderID, parentID); err != nil {
		w.Toast(ui.ToastError, err.Error())
		return
	}
	if parentID != "" {
		cur := w.expandedFolders.Get()
		next := make(map[string]bool, len(cur)+1)
		for k, v := range cur {
			next[k] = v
		}
		next[parentID] = true
		w.expandedFolders.Set(next)
	}
	w.RefreshAll()
}

// ToggleVariantExpanded expands/collapses stacked variants under cover itemID.
func (w *Workspace) ToggleVariantExpanded(itemID string) {
	cur := w.expandedVariants.Get()
	next := make(map[string]bool, len(cur)+1)
	for k, v := range cur {
		next[k] = v
	}
	if next[itemID] {
		delete(next, itemID)
	} else {
		next[itemID] = true
	}
	w.expandedVariants.Set(next)
	w.RefreshWorkspace()
}

// LoadVariantGroup fetches primary + variant items for itemID.
func (w *Workspace) LoadVariantGroup(itemID string) {
	if w.svc == nil || itemID == "" {
		w.variantPrimary.Set(nil)
		w.variantItems.Set(nil)
		w.variantGroupID = ""
		return
	}
	primary, variants, err := w.svc.GetVariantGroup(itemID)
	if err != nil || primary == nil {
		w.variantPrimary.Set(nil)
		w.variantItems.Set(nil)
		w.variantGroupID = ""
		return
	}
	w.variantGroupID = itemID
	w.variantPrimary.Set(primary)
	w.variantItems.Set(variants)
}

// GroupSelectedAsVariants merges currently selected items into a stacked variant group.
func (w *Workspace) GroupSelectedAsVariants(primaryID string) {
	if w.svc == nil || primaryID == "" {
		return
	}
	var variants []string
	for _, id := range w.selectedIDs.Get() {
		if id != "" && id != primaryID {
			variants = append(variants, id)
		}
	}
	if len(variants) == 0 {
		return
	}
	if _, err := w.svc.LinkVariants(primaryID, variants); err != nil {
		w.Toast(ui.ToastError, err.Error())
		return
	}
	w.SelectItem(primaryID, false)
	w.RefreshAll()
}

// RequestDeleteSelected executes folder-aware deletion or moves selection to trash.
func (w *Workspace) RequestDeleteSelected() {
	if w.svc == nil {
		return
	}
	sel := w.selectedIDs.Get()
	if len(sel) == 0 {
		return
	}
	if w.nav.Get() == NavTrash {
		for _, id := range sel {
			_ = w.svc.DeleteItem(id)
		}
		w.ClearSelection()
		w.RefreshAll()
		return
	}
	if w.nav.Get() == NavFolder && w.folderID.Get() != "" {
		scope := w.FolderScopeIDs()
		// Fetch full item folder links so multi-folder planning is exact even on unhydrated pages.
		selectedItems, err := w.svc.GetWorkspaceItems(sel)
		if err != nil {
			w.Toast(ui.ToastError, err.Error())
			return
		}
		plan := applogic.PlanFolderDelete(selectedItems, scope)
		if len(plan.TrashIDs) > 0 {
			w.folderDeletePending.Set(&applogic.PendingFolderDelete{Plan: plan, Scope: scope})
			return
		}
		if len(plan.UnlinkIDs) > 0 {
			w.ExecuteFolderDelete(&applogic.PendingFolderDelete{Plan: plan, Scope: scope}, false)
			return
		}
	}
	if err := w.svc.BatchMoveToTrash(sel); err != nil {
		w.Toast(ui.ToastError, err.Error())
		return
	}
	w.ClearSelection()
	w.RefreshAll()
}

// ExecuteFolderDelete unlinks multi-folder items and optionally moves last-folder
// items to the trash.
func (w *Workspace) ExecuteFolderDelete(pending *applogic.PendingFolderDelete, includeTrash bool) {
	if w.svc == nil || pending == nil {
		return
	}
	for _, id := range pending.Plan.UnlinkIDs {
		for _, fid := range pending.Scope {
			_ = w.svc.RemoveItemFromFolder(id, fid)
		}
	}
	if includeTrash && len(pending.Plan.TrashIDs) > 0 {
		_ = w.svc.BatchMoveToTrash(pending.Plan.TrashIDs)
	}
	w.folderDeletePending.Set(nil)
	w.ClearSelection()
	w.RefreshAll()
}

// RegenerateThumbnails queues explicit cover regeneration for ids.
func (w *Workspace) RegenerateThumbnails(ids []string) {
	if w.thumbQueue == nil || len(ids) == 0 {
		return
	}
	queued := w.thumbQueue.Regenerate(w.items.Get(), ids)
	if queued > 0 && w.host != nil {
		w.Toast(ui.ToastInfo, w.host.Translator().T("contextMenu.generateThumbnails"))
	}
}

// RecordUsed records recent interaction asynchronously without blocking UI.
func (w *Workspace) RecordUsed(id string) {
	if w.svc == nil || id == "" {
		return
	}
	if w.syncLoad {
		_ = w.svc.RecordRecentlyUsed([]string{id})
		return
	}
	go func() { _ = w.svc.RecordRecentlyUsed([]string{id}) }()
}

// OpenPreview opens the in-app media preview overlay on item id.
func (w *Workspace) OpenPreview(id string) {
	items := w.items.Get()
	idx := 0
	for i, it := range items {
		if it.ID == id {
			idx = i
			break
		}
	}
	if len(items) == 0 {
		return
	}
	w.SelectItem(items[idx].ID, false)
	w.previewIndex.Set(idx)
	w.previewZoom.Set(1.0)
	w.previewOpen.Set(true)
	w.RecordUsed(items[idx].ID)
}

// StepPreview moves the preview overlay by delta items (+1 next, -1 prev).
func (w *Workspace) StepPreview(delta int) {
	items := w.items.Get()
	if len(items) == 0 {
		return
	}
	next := w.previewIndex.Get() + delta
	if next < 0 {
		next = len(items) - 1
	} else if next >= len(items) {
		next = 0
	}
	w.JumpPreview(next)
}

// JumpPreview opens preview on index.
func (w *Workspace) JumpPreview(index int) {
	items := w.items.Get()
	if index < 0 || index >= len(items) {
		return
	}
	it := w.ItemAt(index)
	w.previewIndex.Set(index)
	w.previewZoom.Set(1.0)
	w.SelectItem(it.ID, false)
	w.RecordUsed(it.ID)
}

// MoveSelection moves selection horizontally/vertically across current items.
func (w *Workspace) MoveSelection(delta int) {
	items := w.items.Get()
	if len(items) == 0 {
		return
	}
	sel := w.selectedIDs.Get()
	if len(sel) == 0 {
		w.SelectItem(items[0].ID, false)
		return
	}
	curIdx := 0
	for i, it := range items {
		if it.ID == sel[0] {
			curIdx = i
			break
		}
	}
	next := max(0, min(len(items)-1, curIdx+delta))
	w.SelectItem(items[next].ID, false)
	if w.previewOpen.Get() {
		w.JumpPreview(next)
	}
}

// ImportPaths imports local files into the active library and refreshes.
func (w *Workspace) ImportPaths(paths []string) {
	if w.svc == nil || len(paths) == 0 {
		return
	}
	imported, err := w.svc.ImportFiles(paths)
	if err != nil {
		w.Toast(ui.ToastError, err.Error())
		return
	}
	w.RefreshAll()
	if w.host != nil {
		tr := w.host.Translator()
		if len(imported) == 1 {
			w.Toast(ui.ToastSuccess, tr.Tf("importing.importedAssets_one", map[string]any{"count": 1}))
		} else {
			w.Toast(ui.ToastSuccess, tr.Tf("importing.importedAssets_other", map[string]any{"count": len(imported)}))
		}
	}
}

// PickAndImportFiles opens the native file picker and imports selected assets.
func (w *Workspace) PickAndImportFiles() {
	if w == nil || w.scope == nil {
		return
	}
	title := "Choose files to import"
	if w.host != nil {
		title = w.host.Translator().T("workspace.chooseFiles")
	}
	w.scope.PickFiles(nsgocore.PickFilesOptions{Title: title, Multiple: true}, func(files []nsgocore.File, err error) {
		if err != nil || len(files) == 0 {
			return
		}
		paths := make([]string, 0, len(files))
		for _, f := range files {
			if f.Path != "" {
				paths = append(paths, f.Path)
			}
		}
		w.ImportPaths(paths)
	})
}

// PickAndAddVariantFile picks a single file and attaches it to primaryID as a variant page.
func (w *Workspace) PickAndAddVariantFile(primaryID string) {
	if w == nil || w.scope == nil || w.svc == nil || primaryID == "" {
		return
	}
	title := "Add Page File..."
	if w.host != nil {
		title = w.host.Translator().T("variants.addFile")
	}
	w.scope.PickFiles(nsgocore.PickFilesOptions{Title: title, Multiple: false}, func(files []nsgocore.File, err error) {
		if err != nil || len(files) == 0 || files[0].Path == "" {
			return
		}
		if _, addErr := w.svc.AddVariantFromFile(primaryID, files[0].Path); addErr != nil {
			w.Toast(ui.ToastError, addErr.Error())
			return
		}
		w.RefreshAll()
		if w.host != nil {
			w.Toast(ui.ToastSuccess, w.host.Translator().T("variants.added"))
		}
	})
}

// SavePrefs updates host preferences and keeps local workspace signal synced.
func (w *Workspace) SavePrefs(fn func(*Prefs)) {
	if w == nil || !w.bound || w.prefs == nil {
		if w != nil && w.host != nil {
			w.host.UpdatePrefs(fn)
		}
		return
	}
	cur := w.prefs.Get()
	prevVariantMode := cur.VariantDisplayMode
	prevSubs := cur.IncludeSubs
	fn(&cur)
	cur = NormalizePrefs(cur)
	w.prefs.Set(cur)
	sortChanged := cur.SortOrder != w.sortOrder.Get()
	if sortChanged {
		w.sortOrder.Set(cur.SortOrder)
	}
	if w.host != nil {
		w.host.UpdatePrefs(func(hp *Prefs) { *hp = cur })
	}
	if sortChanged || cur.VariantDisplayMode != prevVariantMode || cur.IncludeSubs != prevSubs {
		w.RefreshWorkspace()
	}
}

// OrderedLibraryRefs returns recent and active libraries arranged in the user's
// persisted order so switching libraries never reshuffles the switcher list.
func (w *Workspace) OrderedLibraryRefs() []core.LibraryRef {
	if w == nil {
		return nil
	}
	refs, _ := applogic.OrderLibraryRefs(w.recentLibs.Get(), w.library.Get(), w.prefs.Get().LibraryOrder)
	return refs
}

func (w *Workspace) syncLibraryOrder(recent []core.LibraryRef, active *core.LibraryInfo) {
	if w == nil {
		return
	}
	curOrder := w.prefs.Get().LibraryOrder
	_, nextOrder := applogic.OrderLibraryRefs(recent, active, curOrder)
	if !slices.Equal(curOrder, nextOrder) {
		w.SavePrefs(func(p *Prefs) { p.LibraryOrder = nextOrder })
	}
}

// ReorderLibrary moves the library at fromIdx to insertion slot to and persists
// the updated LibraryOrder preference.
func (w *Workspace) ReorderLibrary(fromIdx, to int) {
	if w == nil {
		return
	}
	all := w.OrderedLibraryRefs()
	if len(all) <= 1 || fromIdx < 0 || fromIdx >= len(all) {
		return
	}
	ids := make([]string, len(all))
	for i, ref := range all {
		ids[i] = ref.ID
	}
	next := applogic.ReorderLibraryIDs(ids, []int{fromIdx}, to)
	if !slices.Equal(ids, next) {
		w.SavePrefs(func(p *Prefs) { p.LibraryOrder = next })
	}
}

// SwitchLibrary opens the library at path (if not already active), resets view
// scope/history, and reloads workspace state.
func (w *Workspace) SwitchLibrary(path string) {
	if w == nil || w.svc == nil || path == "" {
		return
	}
	if cur := w.library.Get(); cur != nil && cur.Path == path {
		return
	}
	if _, err := w.svc.OpenLibrary(path); err != nil {
		w.Toast(ui.ToastError, err.Error())
		return
	}
	w.clearLibraryState()
	w.RefreshAll()
}

// ItemImagePath returns the best local filesystem path to render for an item card.
func ItemImagePath(item core.Item) string {
	if item.HasThumbnail && item.ItemPath != "" {
		return core.ResolveThumbnailPath(item.ItemPath)
	}
	if MediaKind(item) == "image" && item.FilePath != "" {
		return item.FilePath
	}
	return ""
}

// MediaKind classifies an item into "image", "video", "audio", or "other".
func MediaKind(item core.Item) string {
	return applogic.MediaCategory(item)
}

func quoteFilterToken(key, val string) string {
	if strings.ContainsAny(val, " \t\"") {
		escaped := strings.ReplaceAll(val, `"`, `\"`)
		return fmt.Sprintf(`%s:"%s"`, key, escaped)
	}
	return key + ":" + val
}
