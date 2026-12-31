package nsapp

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"bowerbird/core"
	"bowerbird/internal/i18n"
	"bowerbird/internal/plugin"
	"bowerbird/pkg/applogic"
	"bowerbird/pkg/connect"
	"bowerbird/pkg/gallery"
	"bowerbird/pkg/ingest"
	"bowerbird/pkg/mcpserver"
	"bowerbird/pkg/preview"
	appui "bowerbird/pkg/ui"

	"github.com/owocc/bowerbird/drag"

	nsgocore "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	NavAll           = "all"
	NavRecent        = "recent"
	NavUntagged      = "untagged"
	NavUncategorized = "uncategorized"
	NavTags          = "tags"
	NavTrash         = "trash"
	NavFolder        = "folder"
)

type PreviewExtension interface {
	ID() string
	CanRender(item core.Item) bool
	Render(cx *nsgocore.Scope, item core.Item) nsgocore.Node
}

type PreviewOverlayContext struct {
	Host       *Host
	Workspace  *Workspace
	Controller *preview.Controller
	Translator *i18n.Bundle
	Item       core.Item
	MediaKind  string
}

type PreviewOverlay interface {
	ID() string
	Visible(ctx PreviewOverlayContext) bool
	HeaderButton(cx *nsgocore.Scope, ctx PreviewOverlayContext) nsgocore.Node
	OverlayLayer(cx *nsgocore.Scope, ctx PreviewOverlayContext, vp func() preview.ViewportState) nsgocore.Node
}

const (
	workspaceRefreshDebounce = 120 * time.Millisecond
	workspaceRefreshMaxWait  = 450 * time.Millisecond
)

type Workspace struct {
	host *Host
	svc  *core.Service

	mu         sync.Mutex
	bound      bool
	secondary  bool
	syncLoad   bool
	extensions []PreviewExtension
	overlays   []PreviewOverlay
	ingestMW   []ingest.Middleware

	scope       *nsgocore.Scope
	searchRef   *nsgocore.Ref
	toaster     *ui.Toaster
	contextMenu *appui.ContextMenuController
	pageCache   *applogic.PageCache
	history     *applogic.HistoryStack
	folderIdx   *applogic.FolderIndex
	thumbQueue  *applogic.ThumbBackfillQueue

	loadCancel      context.CancelFunc
	loadSeq         int64
	restoring       bool
	shareMu         sync.Mutex
	shareInFlight   bool
	shareSeq        uint64
	shareCancel     context.CancelFunc
	refreshMu       sync.Mutex
	refreshDisposed bool
	refreshTimer    *time.Timer
	refreshFirstAt  time.Time
	refreshInFlight bool
	refreshDirty    bool
	refreshForceNow bool

	prefs                      *nsgocore.Signal[Prefs]
	mobileSidebarOpen          *nsgocore.Signal[bool]
	mobileInspectorOpen        *nsgocore.Signal[bool]
	mobileFiltersOpen          *nsgocore.Signal[bool]
	mobileLibrarySheetOpen     *nsgocore.Signal[bool]
	mobileSearchExpanded       *nsgocore.Signal[bool]
	mobileSelectMode           *nsgocore.Signal[bool]
	mobileBatchSheet           *nsgocore.Signal[string]
	mobilePreviewChromeVisible *nsgocore.Signal[bool]
	inspectorTab               *nsgocore.Signal[string]
	previewPluginUI            *nsgocore.Signal[*previewPluginInspectorSlot]
	pluginPageUI               *nsgocore.Signal[*previewPluginInspectorSlot]
	resourcePicker             *resourcePickerState
	rowHeight                  *nsgocore.Signal[float64]
	rowHeightSaveTimer         *time.Timer
	zoomAnimate                bool
	nav                        *nsgocore.Signal[string]
	folderID                   *nsgocore.Signal[string]
	searchQuery                *nsgocore.Signal[string]
	sortOrder                  *nsgocore.Signal[string]
	filters                    *nsgocore.Signal[applogic.Filters]
	expandedVariants           *nsgocore.Signal[map[string]bool]

	aiSearchEnabled *nsgocore.Signal[bool]
	aiRefItem       *nsgocore.Signal[*core.Item]
	aiRefImagePath  *nsgocore.Signal[string]
	aiStrictness    *nsgocore.Signal[string]
	aiScores        *nsgocore.Signal[map[string]float32]
	aiLastTopScore  *nsgocore.Signal[float32]
	aiLastMatched   *nsgocore.Signal[int]
	aiStatus        *nsgocore.Signal[core.AISearchStatus]
	aiSearchTimer   *time.Timer

	library             *nsgocore.Signal[*core.LibraryInfo]
	remoteClient        *connect.Client
	remotePeer          *connect.PeerRecord
	remoteActiveLibID   string
	remoteActiveLibPath string
	remoteQuery         remotePageQuery
	remoteLoadedCount   int
	remoteTotalCount    int
	remoteLoadingMore   bool
	remoteExhausted     bool
	remotePageSize      int
	remotePeerLibs      *nsgocore.Signal[map[string]remotePeerLibrariesState]
	recentLibs          *nsgocore.Signal[[]core.LibraryRef]
	stats          *nsgocore.Signal[*core.WorkspaceStats]
	folders        *nsgocore.Signal[[]core.Folder]
	folderPreviews *nsgocore.Signal[map[string]core.FolderPreview]
	tags           *nsgocore.Signal[[]core.Tag]
	trashCount     *nsgocore.Signal[int]
	recentCount    *nsgocore.Signal[int]

	store                 *nsgocore.Signal[*applogic.WorkspaceStore]
	storeSnap             atomic.Pointer[applogic.WorkspaceStore]
	totalCount            *nsgocore.Signal[int]
	totalSize             *nsgocore.Signal[int64]
	loading               *nsgocore.Signal[bool]
	itemsLoaded           *nsgocore.Signal[bool]
	importProgress        *nsgocore.Signal[ImportProgressState]
	importSeq             atomic.Uint64
	activeImportID        atomic.Uint64
	localImports          atomic.Int32
	progressProvidersMu   sync.RWMutex
	progressProviders     []BottomProgressProvider
	progressRev           *nsgocore.Signal[int]
	customProgress        *nsgocore.Signal[[]BottomProgressItem]
	switchingLib          atomic.Bool
	pageTick              *nsgocore.Signal[int]
	layoutRev             *nsgocore.Signal[int]
	canvasPosMu           sync.RWMutex
	canvasPosScope        string
	canvasPosLoadedScope  string
	canvasPosLoading      bool
	canvasPosGen          uint64
	canvasPos             map[string]core.CanvasItemPosition
	canvasPosScopeSig     *nsgocore.Signal[string]
	canvasPosRev          *nsgocore.Signal[int]
	freeformSearchTrigger *nsgocore.Signal[int]
	itemsCount            atomic.Int64
	navCached             atomic.Value
	monitor               *RuntimeMonitor
	historyVer            *nsgocore.Signal[int]
	thumbPathMu           sync.RWMutex
	thumbPathCache        map[string]string

	selectedIDs         *nsgocore.Signal[[]string]
	selectedFolderID    *nsgocore.Signal[string]
	selectedLookup      map[string]bool
	selectedAnchor      *nsgocore.Signal[int]
	activeItem          *nsgocore.Signal[*core.Item]
	variantPrimary      *nsgocore.Signal[*core.Item]
	variantItems        *nsgocore.Signal[[]core.Item]
	variantGroupID      string
	variantGroupSort    map[string]variantGroupSortState
	pagesOverlayCoverID    string
	pagesOverlayCoverIDSig *nsgocore.Signal[string]
	shortcutSettings       *nsgocore.Signal[core.ShortcutSettings]
	shortcuts              *ShortcutRegistry
	pluginShortcuts        *pluginShortcutStore
	pluginShortcutsRev     *nsgocore.Signal[uint64]

	previewOpen             *nsgocore.Signal[bool]
	previewIndex            *nsgocore.Signal[int]
	previewZoom             *nsgocore.Signal[float64]
	previewVariantID        *nsgocore.Signal[string]
	previewStandaloneItem   *nsgocore.Signal[*core.Item]
	previewCollectionScoped *nsgocore.Signal[bool]
	previewPluginOverride   *nsgocore.Signal[string]
	previewCtrl             *preview.Controller
	galleryCtrl             *gallery.Controller

	createFolderOpen       *nsgocore.Signal[bool]
	createFolderParent     *nsgocore.Signal[string]
	folderNameDraft        *nsgocore.Signal[string]
	renameFolderOpen       *nsgocore.Signal[bool]
	renameFolderID         *nsgocore.Signal[string]
	createTagOpen          *nsgocore.Signal[bool]
	tagNameDraft           *nsgocore.Signal[string]
	createLibOpen          *nsgocore.Signal[bool]
	newLibName             *nsgocore.Signal[string]
	newLibParentDir        *nsgocore.Signal[string]
	emptyTrashAlertOpen    *nsgocore.Signal[bool]
	peersOpen              *nsgocore.Signal[bool]
	mobilePage             *nsgocore.Signal[string]
	mobilePageStack        *nsgocore.Signal[[]string]
	mobileSubpageBack      func() bool
	mobileSubpageBackToken uint64
	welcomeDismissed       *nsgocore.Signal[bool]
	welcomeDismissedPre    bool
	peerRev                *nsgocore.Signal[int]
	folderDeletePending    *nsgocore.Signal[*applogic.PendingFolderDelete]
	crossLibPending        *nsgocore.Signal[*pendingCrossLibraryTransfer]
	brokenLinksOpen        *nsgocore.Signal[bool]
	linkScanResult         *nsgocore.Signal[*core.CrossLibraryLinkScanResult]
	expandedFolders        *nsgocore.Signal[map[string]bool]
	subfoldersCollapsed    *nsgocore.Signal[bool]

	dragPreviewCache *drag.PreviewCache
}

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
		monitor:   newRuntimeMonitor(),
		shortcuts: newShortcutRegistry(),
	}
}

func (w *Workspace) RegisterPreviewOverlay(ov PreviewOverlay) {
	if w == nil || ov == nil {
		return
	}
	w.mu.Lock()
	for i, existing := range w.overlays {
		if existing.ID() == ov.ID() && ov.ID() != "" {
			w.overlays[i] = ov
			w.mu.Unlock()
			return
		}
	}
	w.overlays = append(w.overlays, ov)
	w.mu.Unlock()
}

func (w *Workspace) PreviewOverlays() []PreviewOverlay {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.overlays)
}

func (w *Workspace) RegisterPreviewExtension(ext PreviewExtension) {
	if ext == nil {
		return
	}
	w.mu.Lock()
	w.extensions = append(w.extensions, ext)
	w.mu.Unlock()
}

func (w *Workspace) PreviewExtensions() []PreviewExtension {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.extensions)
}

func (w *Workspace) FolderIndex() *applogic.FolderIndex {
	if w.folderIdx == nil {
		return applogic.NewFolderIndex(nil)
	}
	return w.folderIdx
}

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
		if !w.secondary {
			w.host.mu.Lock()
			if w.host.mainWS == nil {
				w.host.mainWS = w
			}
			if w.host.workspaces == nil {
				w.host.workspaces = make(map[string]*Workspace)
			}
			if _, exists := w.host.workspaces["main"]; !exists {
				w.host.workspaces["main"] = w.host.mainWS
			}
			if w.host.activeWSKey == "" {
				w.host.activeWSKey = "main"
			}
			w.host.mu.Unlock()
		}
	}
	p := DefaultPrefs()
	if w.host != nil {
		p = w.host.PrefsSnapshot()
		if w.host.IsMobile() {
			p.InspectorOpen = false
			p.SidebarOpen = false
		}
	}

	w.toaster = ui.NewToaster(cx)
	w.contextMenu = appui.NewContextMenuController(cx)
	w.prefs = nsgocore.NewSignalFunc(cx, p, nil)
	w.mobileSidebarOpen = nsgocore.NewSignal(cx, false)
	w.mobileInspectorOpen = nsgocore.NewSignal(cx, false)
	w.mobileFiltersOpen = nsgocore.NewSignal(cx, false)
	w.inspectorTab = nsgocore.NewSignal(cx, "details")
	w.previewPluginUI = nsgocore.NewSignalFunc[*previewPluginInspectorSlot](cx, nil, nil)
	w.pluginPageUI = nsgocore.NewSignalFunc[*previewPluginInspectorSlot](cx, nil, nil)
	w.resourcePicker = newResourcePickerState(cx, w)
	w.rowHeight = nsgocore.NewSignal(cx, p.RowHeight)
	w.nav = nsgocore.NewSignal(cx, NavAll)
	w.navCached.Store(NavAll)
	w.folderID = nsgocore.NewSignal(cx, "")
	w.searchQuery = nsgocore.NewSignal(cx, "")
	w.sortOrder = nsgocore.NewSignal(cx, p.SortOrder)
	w.filters = nsgocore.NewSignalFunc(cx, applogic.Filters{}, nil)
	w.expandedVariants = nsgocore.NewSignalFunc(cx, map[string]bool{}, nil)

	w.aiSearchEnabled = nsgocore.NewSignal(cx, false)
	w.aiRefItem = nsgocore.NewSignalFunc[*core.Item](cx, nil, nil)
	w.aiRefImagePath = nsgocore.NewSignal(cx, "")
	w.aiStrictness = nsgocore.NewSignal(cx, core.AISearchStrictnessBalanced)
	w.aiScores = nsgocore.NewSignalFunc[map[string]float32](cx, nil, nil)
	w.aiLastTopScore = nsgocore.NewSignal(cx, float32(0))
	w.aiLastMatched = nsgocore.NewSignal(cx, -1)
	initialAI := core.AISearchStatus{}
	if w.svc != nil {
		initialAI = w.svc.GetAISearchStatus()
	}
	w.aiStatus = nsgocore.NewSignalFunc(cx, initialAI, nil)
	if w.host != nil {
		unsubAI := w.host.Subscribe(func(name string, payload any) {
			if name == core.AISearchStatusChangedEvent {
				if st, ok := payload.(core.AISearchStatus); ok {
					w.postUI(func() { w.aiStatus.Set(st) })
					return
				}
				if w.svc != nil {
					w.postUI(func() { w.aiStatus.Set(w.svc.GetAISearchStatus()) })
				}
			}
		})
		cx.Cleanup(unsubAI)
	}
	cx.Cleanup(func() {
		if w.aiSearchTimer != nil {
			w.aiSearchTimer.Stop()
			w.aiSearchTimer = nil
		}
	})

	var initialLib *core.LibraryInfo
	if w.svc != nil {
		initialLib, _ = w.svc.GetActiveLibrary()
	}
	w.library = nsgocore.NewSignal[*core.LibraryInfo](cx, initialLib)
	w.remotePeerLibs = nsgocore.NewSignalFunc[map[string]remotePeerLibrariesState](cx, map[string]remotePeerLibrariesState{}, nil)
	w.recentLibs = nsgocore.NewSignalFunc[[]core.LibraryRef](cx, nil, nil)
	w.stats = nsgocore.NewSignal[*core.WorkspaceStats](cx, &core.WorkspaceStats{})
	w.folders = nsgocore.NewSignalFunc[[]core.Folder](cx, nil, nil)
	w.folderPreviews = nsgocore.NewSignalFunc[map[string]core.FolderPreview](cx, nil, nil)
	w.tags = nsgocore.NewSignalFunc[[]core.Tag](cx, nil, nil)
	w.trashCount = nsgocore.NewSignal(cx, 0)
	w.recentCount = nsgocore.NewSignal(cx, 0)

	emptyStore := &applogic.WorkspaceStore{}
	w.store = nsgocore.NewSignalFunc[*applogic.WorkspaceStore](cx, emptyStore, nil)
	w.storeSnap.Store(emptyStore)
	w.totalCount = nsgocore.NewSignal(cx, 0)
	w.totalSize = nsgocore.NewSignal(cx, int64(0))
	w.loading = nsgocore.NewSignal(cx, false)
	w.itemsLoaded = nsgocore.NewSignal(cx, false)
	w.importProgress = nsgocore.NewSignal(cx, ImportProgressState{})
	w.progressRev = nsgocore.NewSignal(cx, 0)
	w.customProgress = nsgocore.NewSignalFunc[[]BottomProgressItem](cx, nil, nil)
	w.RegisterBottomProgressProvider(importBottomProgressProvider)
	w.RegisterBottomProgressProvider(aiSearchBottomProgressProvider)
	w.pageTick = nsgocore.NewSignal(cx, 0)
	w.layoutRev = nsgocore.NewSignal(cx, 0)
	w.canvasPosScopeSig = nsgocore.NewSignal(cx, NavAll)
	w.canvasPosRev = nsgocore.NewSignal(cx, 0)
	w.freeformSearchTrigger = nsgocore.NewSignal(cx, 0)
	if !w.syncLoad && w.monitor != nil {
		monCtx, monCancel := context.WithCancel(context.Background())
		w.monitor.Start(monCtx, w, 15*time.Second)
		cx.Cleanup(monCancel)
	}
	w.historyVer = nsgocore.NewSignal(cx, 0)

	w.selectedIDs = nsgocore.NewSignalFunc[[]string](cx, nil, slices.Equal[[]string])
	w.selectedFolderID = nsgocore.NewSignal(cx, "")
	w.selectedAnchor = nsgocore.NewSignal(cx, -1)
	w.activeItem = nsgocore.NewSignal[*core.Item](cx, nil)
	w.variantPrimary = nsgocore.NewSignal[*core.Item](cx, nil)
	w.variantItems = nsgocore.NewSignalFunc[[]core.Item](cx, nil, nil)
	w.pagesOverlayCoverIDSig = nsgocore.NewSignal(cx, w.pagesOverlayCoverID)
	initialShortcuts := core.DefaultShortcutSettings()
	if w.svc != nil {
		initialShortcuts = w.svc.GetShortcutSettings()
	}
	w.shortcutSettings = nsgocore.NewSignalFunc(cx, initialShortcuts, nil)

	w.previewOpen = nsgocore.NewSignal(cx, false)
	w.previewIndex = nsgocore.NewSignal(cx, 0)
	w.previewZoom = nsgocore.NewSignal(cx, 1.0)
	w.previewVariantID = nsgocore.NewSignal(cx, "")
	w.previewStandaloneItem = nsgocore.NewSignal[*core.Item](cx, nil)
	w.previewCollectionScoped = nsgocore.NewSignal(cx, false)
	w.previewPluginOverride = nsgocore.NewSignal(cx, "")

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
	w.peersOpen = nsgocore.NewSignal(cx, false)
	w.mobilePage = nsgocore.NewSignal(cx, "")
	w.mobilePageStack = nsgocore.NewSignalFunc[[]string](cx, nil, nil)
	w.mobileLibrarySheetOpen = nsgocore.NewSignal(cx, false)
	w.mobileSearchExpanded = nsgocore.NewSignal(cx, false)
	w.mobileSelectMode = nsgocore.NewSignal(cx, false)
	w.mobileBatchSheet = nsgocore.NewSignal(cx, "")
	w.mobilePreviewChromeVisible = nsgocore.NewSignal(cx, true)
	w.welcomeDismissed = nsgocore.NewSignal(cx, w.welcomeDismissedPre)
	w.peerRev = nsgocore.NewSignal(cx, 1)
	w.folderDeletePending = nsgocore.NewSignal[*applogic.PendingFolderDelete](cx, nil)
	w.crossLibPending = nsgocore.NewSignal[*pendingCrossLibraryTransfer](cx, nil)
	w.brokenLinksOpen = nsgocore.NewSignal(cx, false)
	w.linkScanResult = nsgocore.NewSignal[*core.CrossLibraryLinkScanResult](cx, nil)
	w.expandedFolders = nsgocore.NewSignalFunc(cx, map[string]bool{}, nil)
	w.subfoldersCollapsed = nsgocore.NewSignal(cx, false)
	w.pluginShortcutsRev = nsgocore.NewSignal(cx, uint64(0))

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
		unsub := w.host.Subscribe(func(name string, payload any) {
			switch name {
			case core.LibraryOpenedEvent:
				if w.shouldRefreshForLibraryOpened() {
					w.RefreshAll()
				} else if w.svc != nil && w.recentLibs != nil && !w.isDisposed() {
					recent := w.svc.GetRecentLibraryRefs()
					w.recentLibs.Set(recent)
					w.syncLibraryOrder(recent, w.library.Get())
				}
			case core.LibraryClosedEvent:
				w.RefreshAll()
			case core.ShortcutsChangedEvent:
				if w.svc != nil && w.shortcutSettings != nil && !w.isDisposed() {
					next := w.svc.GetShortcutSettings()
					w.postUI(func() {
						if !w.isDisposed() && w.shortcutSettings != nil {
							w.shortcutSettings.Set(next)
						}
					})
				}
			case "library-updated", "items-updated", "folders-updated", "tags-updated",
				"library-item-imported", "library-items-updated", "library-items-trashed":
				w.ScheduleRefreshAll()
			case "import-started", "import-progress", "import-completed", "import-error":
				w.handleHostImportEvent(name, payload)
			}
		})
		cx.Cleanup(unsub)
	}

	cx.Cleanup(func() {
		w.Dispose()
	})

	w.history.Record(applogic.HistoryEntry{
		Nav:       NavAll,
		SortOrder: p.SortOrder,
	})
	w.RegisterMobileURLImporter()
	w.restoreActiveRemotePeer()
	w.RefreshAll()
}

func (w *Workspace) isDisposed() bool {
	if w == nil {
		return true
	}
	w.refreshMu.Lock()
	disposed := w.refreshDisposed
	w.refreshMu.Unlock()
	return disposed
}

func (w *Workspace) shouldRefreshForLibraryOpened() bool {
	if w == nil || w.svc == nil || w.isDisposed() || w.switchingLib.Load() {
		return false
	}
	cur := w.library.Get()
	if cur == nil {
		return true
	}
	active, err := w.svc.GetActiveLibrary()
	if err != nil || active == nil {
		return true
	}
	return cur.ID != active.ID || cur.Path != active.Path || cur.Name != active.Name || cur.Icon != active.Icon
}

func (w *Workspace) setStore(st *applogic.WorkspaceStore) {
	if st == nil {
		st = &applogic.WorkspaceStore{}
	}
	w.storeSnap.Store(st)
	if w.store != nil {
		w.store.Set(st)
	}
}

func (w *Workspace) Store() *applogic.WorkspaceStore {
	if w == nil || w.store == nil {
		return nil
	}
	return w.store.Get()
}

func (w *Workspace) ItemCount() int {
	if st := w.Store(); st != nil {
		return st.Len()
	}
	return 0
}

func (w *Workspace) ItemIDAt(idx int) string {
	if st := w.Store(); st != nil {
		return st.IDAt(idx)
	}
	return ""
}

func (w *Workspace) ItemDimsAt(idx int) (int, int) {
	if st := w.Store(); st != nil {
		return st.DimsAt(idx)
	}
	return 0, 0
}

func (w *Workspace) ItemDominantColorAt(idx int) string {
	if st := w.Store(); st != nil {
		return st.DominantColorAt(idx)
	}
	return ""
}

func (w *Workspace) ItemIndexOf(id string) int {
	if st := w.Store(); st != nil {
		return st.IndexOf(id)
	}
	return -1
}

func (w *Workspace) ItemsSnapshot() []core.Item {
	if st := w.Store(); st != nil {
		return st.RawItems()
	}
	return nil
}

func (w *Workspace) ClearEphemeralCaches() {
	if w == nil {
		return
	}
	w.thumbPathMu.Lock()
	w.thumbPathCache = nil
	w.thumbPathMu.Unlock()
	if st := w.storeSnap.Load(); st != nil {
		st.TrimEphemeral()
	}
	w.mu.Lock()
	w.dragPreviewCache = nil
	w.mu.Unlock()
}

func (w *Workspace) TrimIdleCaches(keep int) {
	if w == nil {
		return
	}
	if keep < 0 {
		keep = 0
	}
	if ctrl := w.galleryController(); ctrl != nil {
		keepLo := max(keep*4, 128)
		ctrl.TrimIdleCache(keep, keepLo)
	}
	w.thumbPathMu.Lock()
	if len(w.thumbPathCache) > max(128, keep*2) {
		w.thumbPathCache = nil
	}
	w.thumbPathMu.Unlock()
	if st := w.storeSnap.Load(); st != nil {
		st.TrimEphemeral()
	}
	w.mu.Lock()
	w.dragPreviewCache = nil
	w.mu.Unlock()
}

func (w *Workspace) Dispose() {
	if w == nil {
		return
	}
	w.mu.Lock()
	if w.rowHeightSaveTimer != nil {
		w.rowHeightSaveTimer.Stop()
		w.rowHeightSaveTimer = nil
	}
	if w.aiSearchTimer != nil {
		w.aiSearchTimer.Stop()
		w.aiSearchTimer = nil
	}
	w.dragPreviewCache = nil
	w.previewCtrl = nil
	w.galleryCtrl = nil
	w.extensions = nil
	w.overlays = nil
	w.ingestMW = nil
	w.bound = false
	w.scope = nil
	w.mu.Unlock()

	w.refreshMu.Lock()
	w.refreshDisposed = true
	if w.refreshTimer != nil {
		w.refreshTimer.Stop()
		w.refreshTimer = nil
	}
	w.refreshInFlight = false
	w.refreshDirty = false
	w.refreshForceNow = false
	w.refreshMu.Unlock()

	if w.loadCancel != nil {
		w.loadCancel()
		w.loadCancel = nil
	}
	w.cancelInFlightShare()
	w.loadSeq++
	if w.thumbQueue != nil {
		w.thumbQueue.Reset()
	}
	if w.pageCache != nil {
		w.pageCache.Reset(false)
	}
	if w.history != nil {
		w.history.Clear()
	}
	w.folderIdx = applogic.NewFolderIndex(nil)
	w.selectedLookup = nil
	w.variantGroupID = ""
	w.variantGroupSort = nil
	w.setPagesOverlayCoverID("")

	w.thumbPathMu.Lock()
	w.thumbPathCache = nil
	w.thumbPathMu.Unlock()
	w.canvasPosMu.Lock()
	w.canvasPosScope = ""
	w.canvasPosLoadedScope = ""
	w.canvasPosLoading = false
	w.canvasPosGen++
	w.canvasPos = nil
	w.canvasPosMu.Unlock()
	w.itemsCount.Store(0)
	w.storeSnap.Store(nil)
	w.shortcuts = nil

	if w.host == nil || w.host.onEngineGoroutine() {
		if w.store != nil {
			w.setStore(&applogic.WorkspaceStore{})
		}
		if w.folders != nil {
			w.folders.Set(nil)
		}
		if w.folderPreviews != nil {
			w.folderPreviews.Set(nil)
		}
		if w.tags != nil {
			w.tags.Set(nil)
		}
		if w.recentLibs != nil {
			w.recentLibs.Set(nil)
		}
		if w.selectedIDs != nil {
			w.selectedIDs.Set(nil)
		}
		if w.activeItem != nil {
			w.activeItem.Set(nil)
		}
		if w.variantPrimary != nil {
			w.variantPrimary.Set(nil)
		}
		if w.variantItems != nil {
			w.variantItems.Set(nil)
		}
		if w.aiRefItem != nil {
			w.aiRefItem.Set(nil)
		}
		if w.aiScores != nil {
			w.aiScores.Set(nil)
		}
		if w.library != nil {
			w.library.Set(nil)
		}
	}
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

func (w *Workspace) UIStyle() appui.UIStyle {
	if w != nil && w.prefs != nil && w.prefs.Get().UIStyleMode == UIStyleNative {
		return appui.UIStyleNative
	}
	return appui.UIStyleDefault
}

func (w *Workspace) MotionMode() appui.MotionMode {
	if w == nil || w.prefs == nil {
		return appui.MotionDefault
	}
	return appui.MotionMode(w.prefs.Get().MotionMode)
}

func (w *Workspace) ReducedMotion() bool {
	return w.MotionMode() == appui.MotionReduced
}

func (w *Workspace) ItemCopyID(itemID string) string {
	id := strings.TrimSpace(itemID)
	if id == "" {
		return ""
	}
	if w != nil && w.host != nil && w.host.MainWindowCount() > 1 {
		if lib := w.library.Get(); lib != nil && strings.TrimSpace(lib.ID) != "" {
			return mcpserver.FormatQualifiedID(lib.ID, id)
		}
	}
	return id
}

func (w *Workspace) CopyItemIDs(itemIDs []string, tr *i18n.Bundle) {
	if w == nil || len(itemIDs) == 0 {
		return
	}
	formatted := make([]string, 0, len(itemIDs))
	for _, raw := range itemIDs {
		if id := w.ItemCopyID(raw); id != "" {
			formatted = append(formatted, id)
		}
	}
	if len(formatted) == 0 {
		return
	}
	text := strings.Join(formatted, "\n")
	if w.svc != nil {
		_ = w.svc.WriteClipboardText(text)
	} else if w.host != nil {
		_ = w.host.WriteTextToClipboard(text)
	}
	if tr == nil && w.host != nil {
		tr = w.host.Translator()
	}
	if tr != nil {
		if len(formatted) > 1 {
			w.Toast(ui.ToastInfo, tr.Tf("inspector.idsCopied", map[string]any{"count": len(formatted)}))
		} else {
			w.Toast(ui.ToastInfo, tr.T("inspector.idCopied"))
		}
	}
}

func (w *Workspace) PopupMenu(items []desktop.MenuItem, at nsgocore.Point) {
	if w == nil || w.scope == nil || len(items) == 0 {
		return
	}
	style := w.UIStyle()
	if w.contextMenu != nil {
		w.contextMenu.Show(w.scope, items, at, style)
		return
	}
	if style == appui.UIStyleNative && w.scope.Env().Desktop() {
		desktop.PopupMenu(w.scope, items, at, nil)
	}
}

func (w *Workspace) Toast(kind ui.ToastType, title string) {
	if w.toaster == nil || title == "" {
		return
	}
	content := ui.ToastContent{Type: kind, Title: title}
	if liquidGlassEnabled(w.scope, w.host, w) {
		content.StyleFunc = func() nsgocore.Style { return appui.GlassPopoverStyle(w.scope, 14) }
	}
	w.toaster.Show(content)
}

func (w *Workspace) Navigate(nav, folderID string) {
	if nav == "" {
		nav = NavAll
	}
	if nav == NavFolder && folderID == "" {
		return
	}
	w.setNav(nav)
	w.folderID.Set(folderID)
	w.selectedFolderID.Set("")
	w.setSelectedIDs(nil)
	w.selectedAnchor.Set(-1)
	w.activeItem.Set(nil)
	w.variantPrimary.Set(nil)
	w.variantItems.Set(nil)
	w.variantGroupID = ""
	w.variantGroupSort = nil
	w.setPagesOverlayCoverID("")
	w.resetRemotePagination()
	w.previewOpen.Set(false)
	if w.previewVariantID != nil {
		w.previewVariantID.Set("")
	}
	if w.previewStandaloneItem != nil {
		w.previewStandaloneItem.Set(nil)
	}
	if w.previewCollectionScoped != nil {
		w.previewCollectionScoped.Set(false)
	}
	if w.previewPluginOverride != nil {
		w.previewPluginOverride.Set("")
	}
	if !w.restoring {
		w.recordHistory()
	}
	w.CloseMobileSidebar()
	if nav == NavTags {
		w.folderPreviews.Set(nil)
		w.ReleaseCanvasPositions()
		w.ClearEphemeralCaches()
		if w.host != nil {
			w.host.MarkActivity()
			w.host.ScheduleMemoryReclaimAfter(idleSwitchReclaimDelay, w.host.PrefsSnapshot().PerfIdleCacheTrim)
		}
		w.RefreshTags()
		return
	}
	if w.host != nil {
		w.host.MarkActivity()
	}
	w.RefreshWorkspace()
}

func (w *Workspace) OpenTagFilter(tagName string) {
	w.restoring = true
	w.setNav(NavAll)
	w.folderID.Set("")
	w.searchQuery.Set(quoteFilterToken("tag", tagName))
	w.setSelectedIDs(nil)
	w.selectedAnchor.Set(-1)
	w.activeItem.Set(nil)
	w.previewOpen.Set(false)
	w.restoring = false
	w.recordHistory()
	w.CloseMobileSidebar()
	if w.host != nil {
		w.host.MarkActivity()
	}
	w.RefreshWorkspace()
}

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

func (w *Workspace) AISearchAvailable() bool {
	if w == nil || w.remoteClient != nil || w.host == nil || w.host.pluginHost == nil {
		return false
	}
	_ = w.host.PluginVersion()
	return w.host.pluginHost.SearchProviderID() != ""
}

func (w *Workspace) AISearchActive() bool {
	return w != nil && w.aiSearchEnabled != nil && w.aiSearchEnabled.Get() && w.AISearchAvailable()
}

func (w *Workspace) RefreshAIStatus() {
	if w == nil || w.svc == nil || w.aiStatus == nil {
		return
	}
	w.aiStatus.Set(w.svc.GetAISearchStatus())
}

func (w *Workspace) ToggleAISearchMode() {
	if w == nil || w.aiSearchEnabled == nil {
		return
	}
	next := !w.aiSearchEnabled.Get()
	w.aiSearchEnabled.Set(next)
	if !next {
		if w.aiRefItem != nil {
			w.aiRefItem.Set(nil)
		}
		if w.aiRefImagePath != nil {
			w.aiRefImagePath.Set("")
		}
		if w.aiScores != nil {
			w.aiScores.Set(nil)
		}
		w.RefreshWorkspace()
		return
	}
	w.RefreshAIStatus()
	if w.searchRef != nil {
		w.searchRef.Focus()
	}
	if strings.TrimSpace(w.searchQuery.Get()) != "" || w.hasAIRef() {
		w.RefreshWorkspace()
	}
}

func (w *Workspace) StartAIComposedSearch(item core.Item) {
	if w == nil || w.aiSearchEnabled == nil {
		return
	}
	if item.FilePath == "" && w.svc != nil {
		if full, err := w.svc.GetItem(item.ID); err == nil && full != nil {
			item = *full
		}
	}
	itCopy := item
	w.aiSearchEnabled.Set(true)
	w.aiRefItem.Set(&itCopy)
	w.aiRefImagePath.Set("")
	w.RefreshAIStatus()
	if w.searchRef != nil {
		w.searchRef.Focus()
	}
	w.RefreshWorkspace()
}

func (w *Workspace) SetAIRefImagePath(path string) {
	if w == nil || w.aiSearchEnabled == nil {
		return
	}
	w.aiSearchEnabled.Set(true)
	w.aiRefItem.Set(nil)
	w.aiRefImagePath.Set(strings.TrimSpace(path))
	w.RefreshAIStatus()
	if w.searchRef != nil {
		w.searchRef.Focus()
	}
	w.RefreshWorkspace()
}

func (w *Workspace) ClearAIRef() {
	if w == nil {
		return
	}
	if w.aiRefItem != nil {
		w.aiRefItem.Set(nil)
	}
	if w.aiRefImagePath != nil {
		w.aiRefImagePath.Set("")
	}
	if w.aiScores != nil {
		w.aiScores.Set(nil)
	}
	w.RefreshWorkspace()
}

func (w *Workspace) hasAIRef() bool {
	if w == nil {
		return false
	}
	if w.aiRefItem != nil && w.aiRefItem.Get() != nil {
		return true
	}
	return w.aiRefImagePath != nil && strings.TrimSpace(w.aiRefImagePath.Get()) != ""
}

func (w *Workspace) shouldRunAISearch() bool {
	if !w.AISearchActive() || w.nav.Get() == NavTrash || w.remoteClient != nil {
		return false
	}
	return strings.TrimSpace(w.searchQuery.Get()) != "" || w.hasAIRef()
}

func (w *Workspace) SetAIStrictness(strictness string) {
	if w == nil || w.aiStrictness == nil {
		return
	}
	w.aiStrictness.Set(strictness)
	if w.shouldRunAISearch() {
		w.RefreshWorkspace()
	}
}

func (w *Workspace) AIStrictness() string {
	if w == nil || w.aiStrictness == nil {
		return core.AISearchStrictnessBalanced
	}
	return w.aiStrictness.Get()
}

func (w *Workspace) buildAISearchRequest() core.AISearchRequest {
	req := core.AISearchRequest{
		Text:        strings.TrimSpace(w.searchQuery.Get()),
		FilterQuery: applogic.BuildQueryString(w.nav.Get(), "", w.filters.Get()),
		FolderScope: w.FolderScopeIDs(),
		OnlyUnrated: w.filters.Get().Unrated,
		Limit:       200,
		Strictness:  w.AIStrictness(),
	}
	if w.aiRefItem != nil {
		if ref := w.aiRefItem.Get(); ref != nil {
			req.ReferenceItemID = ref.ID
		}
	}
	if w.aiRefImagePath != nil {
		req.ReferenceImagePath = strings.TrimSpace(w.aiRefImagePath.Get())
	}
	return req
}

func (w *Workspace) SetSearch(q string) {
	w.searchQuery.Set(q)
	if w.aiSearchTimer != nil {
		w.aiSearchTimer.Stop()
		w.aiSearchTimer = nil
	}
	if w.AISearchActive() && !w.syncLoad {
		w.aiSearchTimer = time.AfterFunc(260*time.Millisecond, func() {
			w.postUI(func() {
				w.aiSearchTimer = nil
				w.RefreshWorkspace()
			})
		})
		return
	}
	w.RefreshWorkspace()
}

func (w *Workspace) SubmitSearch(q string) {
	w.searchQuery.Set(q)
	if w.aiSearchTimer != nil {
		w.aiSearchTimer.Stop()
		w.aiSearchTimer = nil
	}
	w.RefreshWorkspace()
}

func (w *Workspace) SetFilters(fn func(*applogic.Filters)) {
	cur := applogic.CloneFilters(w.filters.Get())
	fn(&cur)
	w.filters.Set(cur)
	if !w.restoring {
		w.recordHistory()
	}
	w.RefreshWorkspace()
}

func (w *Workspace) ClearFilters() {
	w.searchQuery.Set("")
	w.filters.Set(applogic.Filters{})
	if w.aiRefItem != nil {
		w.aiRefItem.Set(nil)
	}
	if w.aiRefImagePath != nil {
		w.aiRefImagePath.Set("")
	}
	if w.aiScores != nil {
		w.aiScores.Set(nil)
	}
	w.recordHistory()
	w.RefreshWorkspace()
}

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

func (w *Workspace) CanGoBack() bool {
	if w.historyVer != nil {
		_ = w.historyVer.Get()
	}
	return w.history != nil && w.history.CanBack()
}

func (w *Workspace) CanGoForward() bool {
	if w.historyVer != nil {
		_ = w.historyVer.Get()
	}
	return w.history != nil && w.history.CanForward()
}

func (w *Workspace) GoHistory(delta int) {
	if w.history == nil {
		return
	}
	entry, ok := w.history.Step(delta)
	if !ok {
		return
	}
	w.restoring = true
	w.setNav(entry.Nav)
	w.folderID.Set(entry.FolderID)
	w.searchQuery.Set(entry.Query)
	w.filters.Set(applogic.CloneFilters(entry.Filters))
	if entry.SortOrder != "" && entry.SortOrder != w.sortOrder.Get() {
		w.sortOrder.Set(entry.SortOrder)
	}
	w.setSelectedIDs(nil)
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

func (w *Workspace) BuildQuery() string {
	return applogic.BuildQueryString(w.nav.Get(), w.searchQuery.Get(), w.filters.Get())
}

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

func (w *Workspace) Refresh() {
	w.RefreshAll()
}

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
			w.postUI(func() {
				if w.isDisposed() {
					return
				}
				w.tags.Set(tags)
			})
		}
	}()
}

func (w *Workspace) ScheduleRefreshAll() {
	if w == nil || w.svc == nil || !w.bound {
		return
	}
	if w.syncLoad {
		w.RefreshAll()
		return
	}
	w.refreshMu.Lock()
	if w.refreshDisposed {
		w.refreshMu.Unlock()
		return
	}
	if w.refreshInFlight {
		w.refreshDirty = true
		w.refreshMu.Unlock()
		return
	}
	now := time.Now()
	if w.refreshFirstAt.IsZero() {
		w.refreshFirstAt = now
	}
	elapsed := now.Sub(w.refreshFirstAt)
	if elapsed >= workspaceRefreshMaxWait {
		if w.refreshTimer != nil {
			w.refreshTimer.Stop()
			w.refreshTimer = nil
		}
		w.refreshFirstAt = time.Time{}
		w.refreshMu.Unlock()
		w.RefreshAll()
		return
	}
	delay := workspaceRefreshDebounce
	if remaining := workspaceRefreshMaxWait - elapsed; remaining < delay {
		delay = remaining
	}
	if w.refreshTimer != nil {
		w.refreshTimer.Stop()
	}
	w.refreshTimer = time.AfterFunc(delay, func() {
		w.postUI(func() {
			w.refreshMu.Lock()
			if w.refreshDisposed {
				w.refreshMu.Unlock()
				return
			}
			w.refreshTimer = nil
			w.refreshFirstAt = time.Time{}
			w.refreshMu.Unlock()
			w.RefreshAll()
		})
	})
	w.refreshMu.Unlock()
}

func (w *Workspace) completeRefreshInFlight() {
	w.refreshMu.Lock()
	w.refreshInFlight = false
	disposed := w.refreshDisposed
	dirty := w.refreshDirty
	forceNow := w.refreshForceNow
	w.refreshDirty = false
	w.refreshForceNow = false
	w.refreshMu.Unlock()
	if disposed || !dirty {
		return
	}
	if forceNow {
		w.RefreshAll()
	} else {
		w.ScheduleRefreshAll()
	}
}

func (w *Workspace) RefreshAll() {
	if w.svc == nil || !w.bound {
		return
	}
	w.refreshMu.Lock()
	if w.refreshDisposed {
		w.refreshMu.Unlock()
		return
	}
	if w.refreshTimer != nil {
		w.refreshTimer.Stop()
		w.refreshTimer = nil
	}
	w.refreshFirstAt = time.Time{}
	if !w.syncLoad && w.remoteClient == nil && w.refreshInFlight {
		w.refreshDirty = true
		w.refreshForceNow = true
		w.refreshMu.Unlock()
		if w.loadCancel != nil {
			w.loadCancel()
		}
		return
	}
	if !w.syncLoad && w.remoteClient == nil {
		w.refreshInFlight = true
	}
	w.refreshMu.Unlock()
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
	scopeKey := canvasScopeKeyFor(curNav, curFolder)
	wantCanvasPos := w.needsCanvasPositions(curNav)
	prevLib := w.library.Get()
	if w.host != nil {
		w.host.MarkActivity()
	}
	if w.remoteClient != nil {
		w.refreshRemote(ctx, seq, req, curNav, curFolder, prevLib)
		return
	}

	run := func() {
		finishCancelled := func() {
			w.postUI(w.completeRefreshInFlight)
		}

		if ctx.Err() != nil {
			finishCancelled()
			return
		}
		lib, _ := w.svc.GetActiveLibrary()
		recentLibs := w.svc.GetRecentLibraryRefs()
		var (
			folders   []core.Folder
			folderIdx = applogic.NewFolderIndex(nil)
			tags      []core.Tag
			stats     = core.WorkspaceStats{TopColors: []string{}}
			trashCnt  int
			recentCnt int
			previews  map[string]core.FolderPreview
			store     *applogic.WorkspaceStore
			total     int
			totalSize int64
			active    *core.Item
			canvasPos map[string]core.CanvasItemPosition
			fetchErr  error
		)
		if lib != nil {
			if ctx.Err() != nil {
				finishCancelled()
				return
			}
			if !w.syncLoad {
				var metaWG sync.WaitGroup
				metaWG.Add(1)
				go func() {
					defer metaWG.Done()
					if ctx.Err() != nil {
						return
					}
					folders, _ = w.svc.GetFolders()
					folderIdx = applogic.NewFolderIndex(folders)
					if ctx.Err() != nil {
						return
					}
					tags, _ = w.svc.GetTags()
					if ctx.Err() != nil {
						return
					}
					if st, err := w.svc.GetWorkspaceStats(req.Sort); err == nil && st != nil {
						stats = *st
					}
					if ctx.Err() != nil {
						return
					}
					trashCnt, _ = w.svc.GetTrashCount()
					if rids, err := w.svc.GetRecentlyUsedIDs(); err == nil {
						recentCnt = len(rids)
					}
					if ctx.Err() != nil {
						return
					}
					previews = fetchFolderPreviews(w.svc, folderIdx, curNav, curFolder, req.Sort)
				}()
				store, total, totalSize, active, fetchErr = applogic.FetchWorkspaceStore(w.svc, req)
				if ctx.Err() == nil && wantCanvasPos {
					canvasPos, _ = w.svc.GetCanvasPositions(scopeKey)
				}
				metaWG.Wait()
				if ctx.Err() != nil {
					finishCancelled()
					return
				}
			} else {
				folders, _ = w.svc.GetFolders()
				folderIdx = applogic.NewFolderIndex(folders)
				if ctx.Err() != nil {
					finishCancelled()
					return
				}
				tags, _ = w.svc.GetTags()
				if ctx.Err() != nil {
					finishCancelled()
					return
				}
				if st, err := w.svc.GetWorkspaceStats(req.Sort); err == nil && st != nil {
					stats = *st
				}
				if ctx.Err() != nil {
					finishCancelled()
					return
				}
				trashCnt, _ = w.svc.GetTrashCount()
				if rids, err := w.svc.GetRecentlyUsedIDs(); err == nil {
					recentCnt = len(rids)
				}
				if ctx.Err() != nil {
					finishCancelled()
					return
				}
				previews = fetchFolderPreviews(w.svc, folderIdx, curNav, curFolder, req.Sort)
				if ctx.Err() != nil {
					finishCancelled()
					return
				}
				store, total, totalSize, active, fetchErr = applogic.FetchWorkspaceStore(w.svc, req)
				if ctx.Err() != nil {
					finishCancelled()
					return
				}
				if wantCanvasPos {
					canvasPos, _ = w.svc.GetCanvasPositions(scopeKey)
				}
			}
		}

		apply := func() {
			w.refreshMu.Lock()
			disposed := w.refreshDisposed
			w.refreshMu.Unlock()
			if disposed {
				return
			}
			if seq != w.loadSeq || ctx.Err() != nil {
				w.completeRefreshInFlight()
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
			if wantCanvasPos {
				w.setCanvasPositions(scopeKey, canvasPos)
			} else {
				w.setCanvasPositions(scopeKey, nil)
			}
			w.setStoreResult(store, total, totalSize)
			if w.itemsLoaded != nil {
				w.itemsLoaded.Set(true)
			}
			w.loading.Set(false)
			if !libChanged {
				curActive := w.activeItem.Get()
				switch {
				case curActive != nil && curActive.ID != req.ActiveID:
					w.syncPreviewIndexForItem(curActive, store)
				case active != nil:
					w.activeItem.Set(active)
					w.LoadVariantGroup(active.ID)
					w.syncPreviewIndexForItem(active, store)
				}
			}
			if libChanged && w.host != nil {
				w.host.ScheduleMemoryReclaim(true)
			} else if lib != nil && w.host != nil {
				w.host.refreshMemoryLimit()
			}
			if fetchErr != nil {
				w.Toast(ui.ToastError, fetchErr.Error())
			}
			w.completeRefreshInFlight()
		}
		w.postUI(apply)
	}

	if w.syncLoad {
		run()
		return
	}
	go run()
}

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
	runAI := w.shouldRunAISearch()
	var aiReq core.AISearchRequest
	if runAI {
		aiReq = w.buildAISearchRequest()
	}
	curNav := w.nav.Get()
	curFolder := w.folderID.Get()
	scopeKey := canvasScopeKeyFor(curNav, curFolder)
	wantCanvasPos := w.needsCanvasPositions(curNav)
	prevItemsCount := int(w.itemsCount.Load())
	if w.host != nil {
		w.host.MarkActivity()
	}
	if w.remoteClient != nil {
		w.refreshRemote(ctx, seq, req, curNav, curFolder, w.library.Get())
		return
	}
	idx := w.FolderIndex()

	run := func() {
		if !w.syncLoad && curNav == NavFolder && curFolder != "" && idx != nil {
			go func() {
				previews := fetchFolderPreviews(w.svc, idx, curNav, curFolder, req.Sort)
				w.postUI(func() {
					if w.isDisposed() || seq != w.loadSeq {
						return
					}
					w.folderPreviews.Set(previews)
				})
			}()
		} else if w.syncLoad {
			previews := fetchFolderPreviews(w.svc, idx, curNav, curFolder, req.Sort)
			w.postUI(func() {
				if w.isDisposed() || seq != w.loadSeq {
					return
				}
				w.folderPreviews.Set(previews)
			})
		} else {
			w.postUI(func() {
				if w.isDisposed() || seq != w.loadSeq {
					return
				}
				w.folderPreviews.Set(nil)
			})
		}
		var canvasPos map[string]core.CanvasItemPosition
		if wantCanvasPos {
			canvasPos, _ = w.svc.GetCanvasPositions(scopeKey)
		}
		if runAI {
			var aiRes *core.AISearchResult
			var aiErr error
			if w.host != nil && w.host.pluginHost != nil && w.host.pluginHost.SearchProviderID() != "" {
				searchArgs := map[string]any{
					"text":       aiReq.Text,
					"strictness": aiReq.Strictness,
					"limit":      200,
				}
				if aiReq.ReferenceItemID != "" {
					searchArgs["referenceItemId"] = aiReq.ReferenceItemID
				}
				if aiReq.ReferenceImagePath != "" {
					searchArgs["referenceImagePath"] = aiReq.ReferenceImagePath
				}
				rawOut, err := w.host.pluginHost.RunSearch(context.Background(), searchArgs)
				if err != nil {
					aiErr = err
				} else if errMsg, _ := rawOut["error"].(string); errMsg != "" {
					aiErr = errors.New(errMsg)
				} else {
					res := &core.AISearchResult{
						Scores: make(map[string]float32),
					}
					if ts, ok := rawOut["topScore"].(float64); ok {
						res.TopScore = float32(ts)
					}
					if rawItems, ok := rawOut["items"].([]any); ok {
						for _, entry := range rawItems {
							m, ok := entry.(map[string]any)
							if !ok {
								continue
							}
							id, _ := m["id"].(string)
							if id == "" {
								id, _ = m["itemId"].(string)
							}
							if id == "" {
								continue
							}
							it, err := w.svc.GetItem(id)
							if err != nil || it == nil || it.InTrash {
								continue
							}
							res.Items = append(res.Items, *it)
							if sc, ok := m["score"].(float64); ok {
								res.Scores[id] = float32(sc)
							}
						}
					}
					aiRes = res
				}
			} else {
				aiErr = errors.New("no enabled search provider plugin")
			}
			st := w.svc.GetAISearchStatus()
			apply := func() {
				if w.isDisposed() || seq != w.loadSeq {
					return
				}
				w.aiStatus.Set(st)
				if aiErr != nil {
					w.loading.Set(false)
					w.Toast(ui.ToastError, aiErr.Error())
					return
				}
				grouped, totalSize := applogic.ApplyVariantGrouping(aiRes.Items, req.Expanded, req.VariantMode)
				w.aiScores.Set(aiRes.Scores)
				if w.aiLastTopScore != nil {
					w.aiLastTopScore.Set(aiRes.TopScore)
				}
				if w.aiLastMatched != nil {
					w.aiLastMatched.Set(len(grouped))
				}
				if wantCanvasPos {
					w.setCanvasPositions(scopeKey, canvasPos)
				} else {
					w.setCanvasPositions(scopeKey, nil)
				}
				w.setItemsResult(grouped, len(grouped), totalSize)
				if w.itemsLoaded != nil {
					w.itemsLoaded.Set(true)
				}
				w.loading.Set(false)
				if prevItemsCount > 1000 && len(grouped)*4 < prevItemsCount && w.host != nil {
					w.ClearEphemeralCaches()
					w.host.ScheduleMemoryReclaimAfter(idleSwitchReclaimDelay, w.host.PrefsSnapshot().PerfIdleCacheTrim)
				}
			}
			w.postUI(apply)
			return
		}
		store, total, totalSize, active, fetchErr := applogic.FetchWorkspaceStore(w.svc, req)
		apply := func() {
			if w.isDisposed() || seq != w.loadSeq {
				return
			}
			if w.aiScores != nil {
				w.aiScores.Set(nil)
			}
			if w.aiLastMatched != nil {
				w.aiLastMatched.Set(-1)
			}
			if wantCanvasPos {
				w.setCanvasPositions(scopeKey, canvasPos)
			} else {
				w.setCanvasPositions(scopeKey, nil)
			}
			w.setStoreResult(store, total, totalSize)
			if w.itemsLoaded != nil {
				w.itemsLoaded.Set(true)
			}
			w.loading.Set(false)
			if prevItemsCount > 1000 && store.Len()*4 < prevItemsCount && w.host != nil {
				w.ClearEphemeralCaches()
				w.host.ScheduleMemoryReclaimAfter(idleSwitchReclaimDelay, w.host.PrefsSnapshot().PerfIdleCacheTrim)
			}
			if active != nil {
				w.activeItem.Set(active)
				w.LoadVariantGroup(active.ID)
				w.syncPreviewIndexForItem(active, store)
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
	w.cancelInFlightShare()
	w.setSelectedIDs(nil)
	w.selectedAnchor.Set(-1)
	w.activeItem.Set(nil)
	w.variantPrimary.Set(nil)
	w.variantItems.Set(nil)
	w.variantGroupID = ""
	w.variantGroupSort = nil
	w.setPagesOverlayCoverID("")
	w.resetRemotePagination()
	w.previewOpen.Set(false)
	if w.previewVariantID != nil {
		w.previewVariantID.Set("")
	}
	if w.previewStandaloneItem != nil {
		w.previewStandaloneItem.Set(nil)
	}
	if w.previewCollectionScoped != nil {
		w.previewCollectionScoped.Set(false)
	}
	if w.previewPluginOverride != nil {
		w.previewPluginOverride.Set("")
	}
	w.filters.Set(applogic.Filters{})
	w.searchQuery.Set("")
	if w.aiSearchEnabled != nil {
		w.aiSearchEnabled.Set(false)
	}
	if w.aiRefItem != nil {
		w.aiRefItem.Set(nil)
	}
	if w.aiRefImagePath != nil {
		w.aiRefImagePath.Set("")
	}
	if w.aiScores != nil {
		w.aiScores.Set(nil)
	}
	w.setNav(NavAll)
	w.folderID.Set("")
	w.history.Clear()
	w.history.Record(applogic.HistoryEntry{Nav: NavAll, SortOrder: w.sortOrder.Get()})
	if w.historyVer != nil {
		w.historyVer.Set(w.historyVer.Get() + 1)
	}
	if w.thumbQueue != nil {
		w.thumbQueue.Reset()
	}
	w.thumbPathMu.Lock()
	w.thumbPathCache = nil
	w.thumbPathMu.Unlock()
	w.canvasPosMu.Lock()
	w.canvasPosScope = ""
	w.canvasPosLoadedScope = ""
	w.canvasPosLoading = false
	w.canvasPosGen++
	w.canvasPos = nil
	w.canvasPosMu.Unlock()
	w.itemsCount.Store(0)
	w.storeSnap.Store(nil)
	w.folderIdx = applogic.NewFolderIndex(nil)
	if w.host == nil || w.host.onEngineGoroutine() {
		if w.store != nil {
			w.setStore(&applogic.WorkspaceStore{})
		}
		if w.folders != nil {
			w.folders.Set(nil)
		}
		if w.folderPreviews != nil {
			w.folderPreviews.Set(nil)
		}
		if w.tags != nil {
			w.tags.Set(nil)
		}
		if w.totalCount != nil {
			w.totalCount.Set(0)
		}
		if w.totalSize != nil {
			w.totalSize.Set(0)
		}
	}
}

func canvasScopeKeyFor(nav, folderID string) string {
	if nav == NavFolder && folderID != "" {
		return "folder:" + folderID
	}
	if nav == "" {
		return NavAll
	}
	return nav
}

func (w *Workspace) CanvasScopeKey() string {
	if w == nil || w.nav == nil {
		return NavAll
	}
	fid := ""
	if w.folderID != nil {
		fid = w.folderID.Get()
	}
	return canvasScopeKeyFor(w.nav.Get(), fid)
}

func (w *Workspace) LoadedCanvasScopeKey() string {
	if w == nil {
		return NavAll
	}
	if w.canvasPosScopeSig != nil {
		if s := w.canvasPosScopeSig.Get(); s != "" {
			return s
		}
	}
	w.canvasPosMu.RLock()
	s := w.canvasPosScope
	w.canvasPosMu.RUnlock()
	if s != "" {
		return s
	}
	return w.CanvasScopeKey()
}

func (w *Workspace) CanvasPositions() map[string]core.CanvasItemPosition {
	if w == nil {
		return nil
	}
	w.canvasPosMu.RLock()
	defer w.canvasPosMu.RUnlock()
	if len(w.canvasPos) == 0 {
		return nil
	}
	out := make(map[string]core.CanvasItemPosition, len(w.canvasPos))
	for k, v := range w.canvasPos {
		out[k] = v
	}
	return out
}

func (w *Workspace) needsCanvasPositions(curNav string) bool {
	if w == nil || curNav == NavTags || isPluginPageNav(curNav) {
		return false
	}
	if w.host != nil {
		return w.host.PrefsSnapshot().LayoutMode == gallery.ModeFreeform
	}
	if w.prefs == nil {
		return false
	}
	return w.prefs.Get().LayoutMode == gallery.ModeFreeform
}

func (w *Workspace) ReleaseCanvasPositions() {
	if w == nil {
		return
	}
	w.canvasPosMu.Lock()
	w.canvasPos = nil
	w.canvasPosLoadedScope = ""
	w.canvasPosLoading = false
	w.canvasPosGen++
	w.canvasPosMu.Unlock()
}

func (w *Workspace) EnsureCanvasPositionsLoaded() {
	if w == nil || w.svc == nil || w.remoteClient != nil || w.isDisposed() {
		return
	}
	curNav := w.nav.Get()
	if !w.needsCanvasPositions(curNav) {
		return
	}
	scopeKey := canvasScopeKeyFor(curNav, w.folderID.Get())
	w.canvasPosMu.Lock()
	if w.canvasPosLoadedScope == scopeKey || w.canvasPosLoading {
		w.canvasPosMu.Unlock()
		return
	}
	w.canvasPosLoading = true
	w.canvasPosGen++
	gen := w.canvasPosGen
	w.canvasPosMu.Unlock()

	load := func() {
		pos, _ := w.svc.GetCanvasPositions(scopeKey)
		apply := func() {
			if w.isDisposed() {
				return
			}
			w.canvasPosMu.Lock()
			if w.canvasPosGen != gen {
				w.canvasPosMu.Unlock()
				return
			}
			w.canvasPosLoading = false
			w.canvasPosScope = scopeKey
			w.canvasPosLoadedScope = scopeKey
			if len(pos) > 0 {
				w.canvasPos = pos
			} else {
				w.canvasPos = nil
			}
			w.canvasPosMu.Unlock()
			if w.canvasPosScopeSig != nil {
				w.canvasPosScopeSig.Set(scopeKey)
			}
			if w.canvasPosRev != nil {
				w.canvasPosRev.Set(w.canvasPosRev.Get() + 1)
			}
		}
		w.postUI(apply)
	}
	if w.syncLoad {
		load()
		return
	}
	go load()
}

func (w *Workspace) CopyFreeformPositions() map[string]gallery.CanvasPoint {
	if w == nil {
		return nil
	}
	if w.canvasPosRev != nil {
		_ = w.canvasPosRev.Get()
	}
	w.canvasPosMu.RLock()
	defer w.canvasPosMu.RUnlock()
	if len(w.canvasPos) == 0 {
		return nil
	}
	out := make(map[string]gallery.CanvasPoint, len(w.canvasPos))
	for id, pos := range w.canvasPos {
		out[id] = gallery.CanvasPoint{X: pos.X, Y: pos.Y, ZOrder: pos.ZOrder}
	}
	return out
}

func (w *Workspace) setCanvasPositions(scopeKey string, pos map[string]core.CanvasItemPosition) {
	if w == nil {
		return
	}
	var cp map[string]core.CanvasItemPosition
	if len(pos) > 0 {
		cp = pos
	}
	w.canvasPosMu.Lock()
	w.canvasPosScope = scopeKey
	w.canvasPosLoadedScope = scopeKey
	if cp == nil && (w.nav == nil || !w.needsCanvasPositions(w.nav.Get())) {
		w.canvasPosLoadedScope = ""
	}
	w.canvasPosLoading = false
	w.canvasPosGen++
	w.canvasPos = cp
	w.canvasPosMu.Unlock()
	if w.canvasPosScopeSig != nil {
		w.canvasPosScopeSig.Set(scopeKey)
	}
}

func (w *Workspace) ClearCanvasPositions() {
	if w == nil || w.svc == nil || w.remoteClient != nil {
		return
	}
	scopeKey := w.LoadedCanvasScopeKey()
	w.canvasPosMu.Lock()
	w.canvasPosScope = scopeKey
	w.canvasPos = nil
	w.canvasPosMu.Unlock()
	if w.syncLoad {
		_ = w.svc.ClearCanvasPositions(scopeKey)
		return
	}
	go func() {
		_ = w.svc.ClearCanvasPositions(scopeKey)
	}()
}

func (w *Workspace) RecordCanvasMonitor(snap gallery.CanvasMonitorSnapshot) {
	if w == nil || w.monitor == nil {
		return
	}
	w.monitor.RecordCanvasSnapshot(w, snap)
}

func (w *Workspace) setNav(nav string) {
	if w == nil {
		return
	}
	w.navCached.Store(nav)
	if w.nav != nil {
		w.nav.Set(nav)
	}
}

func (w *Workspace) cachedNav() string {
	if w == nil {
		return ""
	}
	if v, ok := w.navCached.Load().(string); ok {
		return v
	}
	return ""
}

func (w *Workspace) monitorWorkspaceCounts() (items, thumbCache, canvasPos int, nav, scope, mode string) {
	if w == nil {
		return 0, 0, 0, "", "", ""
	}
	items = int(w.itemsCount.Load())
	w.thumbPathMu.RLock()
	thumbCache = len(w.thumbPathCache)
	w.thumbPathMu.RUnlock()

	w.canvasPosMu.RLock()
	canvasPos = len(w.canvasPos)
	scope = w.canvasPosScope
	w.canvasPosMu.RUnlock()
	return items, thumbCache, canvasPos, nav, scope, mode
}

func (w *Workspace) TriggerFreeformSearch() {
	if w == nil || w.freeformSearchTrigger == nil {
		return
	}
	w.freeformSearchTrigger.Set(w.freeformSearchTrigger.Get() + 1)
}

func (w *Workspace) SearchCanvasItems(query string, limit int) []gallery.FreeformSearchHit {
	if w == nil || w.store == nil {
		return nil
	}
	tokens := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	if len(tokens) == 0 {
		return nil
	}
	if limit <= 0 {
		limit = 24
	}
	var combined []core.Item
	if w.remoteClient == nil && w.svc != nil {
		if hits, err := w.svc.SearchQuickItems(query, w.FolderScopeIDs(), w.nav.Get() == NavTrash, limit); err == nil {
			combined = hits
		}
	} else {
		items := w.Store().RawItems()
		var prefixHits []core.Item
		var otherHits []core.Item
		for _, it := range items {
			name := it.Name
			if name == "" {
				name = it.Filename
			}
			ext := strings.TrimPrefix(it.Extension, ".")
			if ext == "" {
				ext = strings.TrimPrefix(filepath.Ext(it.Filename), ".")
			}
			lName := strings.ToLower(name)
			lFile := strings.ToLower(it.Filename)
			lExt := strings.ToLower(ext)
			lID := strings.ToLower(it.ID)
			matched := true
			for _, tok := range tokens {
				if !strings.Contains(lName, tok) && !strings.Contains(lFile, tok) && !strings.Contains(lExt, tok) && !strings.Contains(lID, tok) {
					matched = false
					break
				}
			}
			if !matched {
				continue
			}
			if strings.HasPrefix(lName, tokens[0]) || strings.HasPrefix(lFile, tokens[0]) {
				prefixHits = append(prefixHits, it)
				if len(prefixHits) >= limit {
					break
				}
			} else if len(otherHits) < limit {
				otherHits = append(otherHits, it)
			}
		}
		combined = make([]core.Item, 0, min(limit, len(prefixHits)+len(otherHits)))
		combined = append(combined, prefixHits...)
		if rem := limit - len(combined); rem > 0 && len(otherHits) > 0 {
			if len(otherHits) > rem {
				otherHits = otherHits[:rem]
			}
			combined = append(combined, otherHits...)
		}
	}
	out := make([]gallery.FreeformSearchHit, 0, len(combined))
	for _, it := range combined {
		name := it.Name
		if name == "" {
			name = it.Filename
		}
		ext := strings.TrimPrefix(it.Extension, ".")
		if ext == "" {
			ext = strings.TrimPrefix(filepath.Ext(it.Filename), ".")
		}
		out = append(out, gallery.FreeformSearchHit{
			ID:        it.ID,
			Name:      name,
			Extension: ext,
			Width:     it.Width,
			Height:    it.Height,
			ImagePath: w.ItemImagePathCached(it),
		})
	}
	return out
}

func (w *Workspace) SaveCanvasMoves(moves map[string]core.CanvasItemPosition) {
	if w == nil || len(moves) == 0 || w.svc == nil || w.remoteClient != nil {
		return
	}
	scopeKey := w.LoadedCanvasScopeKey()
	cloned := make(map[string]core.CanvasItemPosition, len(moves))
	w.canvasPosMu.Lock()
	if w.canvasPosScope != scopeKey || w.canvasPos == nil {
		w.canvasPosScope = scopeKey
		w.canvasPos = make(map[string]core.CanvasItemPosition, len(moves))
	}
	for k, v := range moves {
		w.canvasPos[k] = v
		cloned[k] = v
	}
	w.canvasPosMu.Unlock()
	if w.syncLoad {
		_ = w.svc.SaveCanvasPositions(scopeKey, cloned)
		return
	}
	go func() {
		_ = w.svc.SaveCanvasPositions(scopeKey, cloned)
	}()
}

func (w *Workspace) setStoreResult(store *applogic.WorkspaceStore, total int, totalSize int64) {
	if store == nil {
		store = &applogic.WorkspaceStore{}
	}
	firstHydrated := store.Len() > 0 && store.HasHydratedAt(0)
	w.pageCache.Reset(firstHydrated)
	w.itemsCount.Store(int64(store.Len()))
	w.setStore(store)
	w.totalCount.Set(total)
	w.totalSize.Set(totalSize)
	if w.layoutRev != nil {
		w.layoutRev.Set(w.layoutRev.Get() + 1)
	}
	if w.pageTick != nil {
		w.pageTick.Set(w.pageTick.Get() + 1)
	}
	if !w.syncLoad && w.thumbQueue != nil && store.Len() > 0 {
		end := min(store.Len(), applogic.WorkspacePageSize)
		w.thumbQueue.Backfill(store.Slice(0, end))
	}
}

func (w *Workspace) setItemsResult(items []core.Item, total int, totalSize int64) {
	w.setStoreResult(applogic.NewWorkspaceStoreFromItems(items), total, totalSize)
}

func (w *Workspace) ItemAt(index int) core.Item {
	st := w.Store()
	if st == nil || index < 0 || index >= st.Len() {
		return core.Item{}
	}
	item := st.ItemAt(index)
	if w.remoteClient == nil && w.svc != nil && w.pageCache != nil {
		page := index / applogic.WorkspacePageSize
		if !w.pageCache.HasPage(page) && w.pageCache.CanRequest(page) {
			w.requestItemPage(page, st)
		}
	}
	return item
}

func (w *Workspace) ItemByIndexOrID(index int, id string) core.Item {
	st := w.Store()
	if st == nil || st.Len() == 0 {
		return core.Item{}
	}
	if index >= 0 && index < st.Len() && st.IDAt(index) == id {
		return w.ItemAt(index)
	}
	if id == "" {
		return core.Item{}
	}
	if found := st.IndexOf(id); found >= 0 {
		return w.ItemAt(found)
	}
	return core.Item{}
}

func (w *Workspace) GalleryItemByIndexOrID(index int, id string) core.Item {
	st := w.Store()
	if st == nil || st.Len() == 0 {
		return core.Item{}
	}
	found := -1
	if index >= 0 && index < st.Len() && st.IDAt(index) == id {
		found = index
	} else if id != "" {
		found = st.IndexOf(id)
	}
	if found < 0 || found >= st.Len() {
		return core.Item{}
	}
	item := st.ItemAt(found)
	needsHydrate := item.FilePath == "" && ((!item.HasThumbnail && MediaKind(item) == "image") || (item.Name == "" && item.Filename == ""))
	if needsHydrate && w.remoteClient == nil && w.svc != nil && w.pageCache != nil {
		page := found / applogic.WorkspacePageSize
		if !w.pageCache.HasPage(page) && w.pageCache.CanRequest(page) {
			w.requestItemPage(page, st)
		}
	}
	return item
}

func (w *Workspace) PrefetchPage(index int) {
	if w.remoteClient != nil {
		w.prefetchRemotePage(index)
		return
	}
	if w.svc == nil || w.pageCache == nil {
		return
	}
	st := w.Store()
	if st == nil || index < 0 || index >= st.Len() {
		return
	}
	page := index / applogic.WorkspacePageSize
	if !w.pageCache.HasPage(page) && w.pageCache.CanRequest(page) {
		w.requestItemPage(page, st)
	}
}

func (w *Workspace) requestItemPage(page int, store *applogic.WorkspaceStore) {
	ids := store.PageIDs(page)
	if len(ids) == 0 {
		return
	}
	w.pageCache.MarkPending(page)
	seq := w.loadSeq

	run := func() {
		cards, err := w.svc.GetWorkspaceCards(ids)
		apply := func() {
			stillCurrent := !w.isDisposed() && seq == w.loadSeq
			w.pageCache.CompletePending(page, stillCurrent)
			if !stillCurrent || err != nil {
				return
			}
			curStore := w.Store()
			w.pageCache.StorePageInStore(page, curStore, cards)
			if w.pageTick != nil {
				w.pageTick.Set(w.pageTick.Get() + 1)
			}
			if !w.syncLoad && w.thumbQueue != nil && !w.thumbQueue.IsPaused() {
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

func (w *Workspace) ApplyItemMetadataUpdate(updated *core.Item) {
	if updated == nil || w.isDisposed() {
		return
	}
	if st := w.Store(); st != nil {
		st.ApplyItemUpdate(*updated)
	}
	if w.pageTick != nil {
		w.pageTick.Set(w.pageTick.Get() + 1)
	}
}

func (w *Workspace) applyThumbnailUpdate(updated *core.Item) {
	if updated == nil || w.isDisposed() {
		return
	}
	if updated.ItemPath != "" {
		w.thumbPathMu.Lock()
		delete(w.thumbPathCache, updated.ItemPath)
		w.thumbPathMu.Unlock()
	}
	st := w.Store()
	if st == nil || st.ApplyItemUpdate(*updated) < 0 {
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

func (w *Workspace) clearVariantState() {
	if w.variantPrimary != nil && w.variantPrimary.GetUntracked() != nil {
		w.variantPrimary.Set(nil)
	}
	if w.variantItems != nil && len(w.variantItems.GetUntracked()) > 0 {
		w.variantItems.Set(nil)
	}
	w.variantGroupID = ""
}

func (w *Workspace) SelectedTotalSize(ids []string) int64 {
	if len(ids) == 0 {
		return 0
	}
	st := w.Store()
	if st == nil || st.Len() == 0 {
		return 0
	}
	var total int64
	for _, id := range ids {
		if idx := st.IndexOf(id); idx >= 0 {
			total += st.SizeAt(idx)
		}
	}
	return total
}

func (w *Workspace) setSelectedIDs(ids []string) {
	if len(ids) == 0 {
		w.selectedLookup = nil
		if w.selectedIDs != nil {
			w.selectedIDs.Set(nil)
		}
		return
	}
	if w.selectedFolderID != nil && w.selectedFolderID.GetUntracked() != "" {
		w.selectedFolderID.Set("")
	}
	if w.selectedIDs != nil && slices.Equal(w.selectedIDs.GetUntracked(), ids) && len(w.selectedLookup) == len(ids) {
		return
	}
	lookup := make(map[string]bool, len(ids))
	for _, id := range ids {
		lookup[id] = true
	}
	w.selectedLookup = lookup
	if w.selectedIDs != nil {
		w.selectedIDs.Set(ids)
	}
}

func (w *Workspace) SelectItem(id string, additive bool, rangeSelect ...bool) {
	if id == "" {
		w.ClearSelection()
		return
	}
	isRange := len(rangeSelect) > 0 && rangeSelect[0]
	st := w.Store()
	clickedIdx := st.IndexOf(id)

	var next []string
	switch {
	case isRange && clickedIdx >= 0 && w.selectedAnchor.Get() >= 0 && w.selectedAnchor.Get() < st.Len():
		lo, hi := w.selectedAnchor.Get(), clickedIdx
		if lo > hi {
			lo, hi = hi, lo
		}
		next = make([]string, 0, hi-lo+1)
		for i := lo; i <= hi; i++ {
			next = append(next, st.IDAt(i))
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

	w.setSelectedIDs(next)
	if len(next) == 1 {
		if w.remoteClient != nil {
			if idx := st.IndexOf(next[0]); idx >= 0 {
				cp := st.ItemAt(idx)
				w.activeItem.Set(&cp)
				w.hydrateRemoteItemDetail(cp)
				return
			}
			w.activeItem.Set(nil)
			return
		}
		if w.svc != nil {
			if item, err := w.svc.GetItem(next[0]); err == nil && item != nil {
				w.activeItem.Set(item)
				w.LoadVariantGroup(item.ID)
				return
			}
			if idx := st.IndexOf(next[0]); idx >= 0 {
				cp := st.ItemAt(idx)
				w.activeItem.Set(&cp)
				w.LoadVariantGroup(cp.ID)
				return
			}
		}
	} else {
		w.activeItem.Set(nil)
		w.clearVariantState()
	}
}

func (w *Workspace) SelectAll() {
	st := w.Store()
	if st == nil || st.Len() == 0 {
		return
	}
	ids := st.IDsSlice()
	w.setSelectedIDs(ids)
	if len(ids) == 1 {
		w.SelectItem(ids[0], false)
	} else {
		w.activeItem.Set(nil)
	}
}

func (w *Workspace) SelectFolder(id string) {
	w.ClearSelection()
	w.selectedFolderID.Set(id)
}

func (w *Workspace) IsFolderSelected(id string) bool {
	return id != "" && w.selectedFolderID != nil && w.selectedFolderID.Get() == id
}

func (w *Workspace) ClearSelection() {
	if w.selectedFolderID != nil {
		w.selectedFolderID.Set("")
	}
	w.setSelectedIDs(nil)
	w.selectedAnchor.Set(-1)
	w.activeItem.Set(nil)
	w.clearVariantState()
}

func (w *Workspace) IsSelected(id string) bool {
	if w == nil || id == "" {
		return false
	}
	if w.selectedIDs != nil {
		_ = w.selectedIDs.Get()
	}
	return w.selectedLookup[id]
}

func (w *Workspace) SetSelection(ids []string) {
	if len(ids) == 0 {
		w.ClearSelection()
		return
	}
	w.setSelectedIDs(ids)
	if len(ids) == 1 && w.svc != nil {
		if item, err := w.svc.GetItem(ids[0]); err == nil && item != nil {
			w.activeItem.Set(item)
			w.LoadVariantGroup(item.ID)
			return
		}
		st := w.Store()
		if idx := st.IndexOf(ids[0]); idx >= 0 {
			cp := st.ItemAt(idx)
			w.activeItem.Set(&cp)
			w.LoadVariantGroup(cp.ID)
			return
		}
	} else {
		w.activeItem.Set(nil)
		w.clearVariantState()
	}
}

func (w *Workspace) variantPagesForCover(coverID string) []core.Item {
	if w == nil || w.svc == nil || coverID == "" {
		return nil
	}
	primary, variants, err := w.svc.GetVariantGroup(coverID)
	if err != nil || primary == nil || len(variants) == 0 {
		return nil
	}
	out := make([]core.Item, 0, 1+len(variants))
	out = append(out, *primary)
	out = append(out, variants...)
	return out
}

func (w *Workspace) StepPagesOverlaySelection(coverID string, delta int) bool {
	pages := w.variantPagesForCover(coverID)
	if len(pages) <= 1 {
		return false
	}
	sel := w.selectedIDs.Get()
	curIdx := -1
	for i := range pages {
		if slices.Contains(sel, pages[i].ID) {
			curIdx = i
			break
		}
	}
	next := 0
	if curIdx >= 0 {
		next = (curIdx + delta) % len(pages)
		if next < 0 {
			next += len(pages)
		}
	}
	w.SelectItem(pages[next].ID, false)
	return true
}

func (w *Workspace) DragItemIDs(anchorID string) []string {
	if w.pagesOverlayCoverID != "" {
		if pages := w.variantPagesForCover(w.pagesOverlayCoverID); len(pages) > 0 {
			for _, p := range pages {
				if p.ID == anchorID {
					return applogic.DragItemIDs(anchorID, w.selectedIDs.Get(), pages)
				}
			}
		}
	}
	return applogic.DragItemIDsFromStore(anchorID, w.selectedIDs.Get(), w.Store())
}

func (w *Workspace) StartSingleItemDrag(cx *nsgocore.Scope, item core.Item, onEnd func()) bool {
	if w == nil || w.svc == nil || item.ID == "" {
		return false
	}
	if cx == nil {
		cx = w.scope
	}
	if cx == nil || !desktop.CanStartDrag(cx) {
		return false
	}
	ids := []string{item.ID}
	var paths []string
	if item.FilePath != "" {
		paths = append(paths, item.FilePath)
	}
	if len(paths) > 0 {
		core.PrepareOutboundDragFiles(paths)
	} else {
		core.ClearOutboundDragFiles()
	}
	preview := w.dragPreviewFor([]core.Item{item}, false)
	imgSrc, hotspot := dragPreviewImageSource(preview)
	libID, libPath, libName := w.activeLibraryDragMeta()
	payload := appui.ItemDragPayload{
		ItemIDs:           ids,
		SourceLibraryID:   libID,
		SourceLibraryPath: libPath,
		SourceLibraryName: libName,
	}
	encoded := appui.EncodeItemDragPayloadWithLibrary(ids, libID, libPath, libName)
	return w.dispatchItemDrag(cx, paths, preview, imgSrc, hotspot, payload, encoded, onEnd)
}

func (w *Workspace) dispatchItemDrag(
	cx *nsgocore.Scope,
	paths []string,
	preview *drag.Preview,
	imgSrc nsgocore.ImageSource,
	hotspot nsgocore.Point,
	payload appui.ItemDragPayload,
	encoded []byte,
	onEnd func(),
) bool {
	if runtime.GOOS == "linux" && len(paths) > 0 && core.CanStartNativeFilesDrag() {
		var previewPNG []byte
		if preview != nil {
			previewPNG = preview.PNG
		}
		valueMIME := "application/x-nsgo-value." + hex.EncodeToString([]byte(appui.DragTypeItems))
		err := core.StartNativeFilesDragWithValue(
			paths,
			previewPNG,
			float64(hotspot.X),
			float64(hotspot.Y),
			valueMIME,
			encoded,
			func() {
				core.ClearOutboundDragFiles()
				if onEnd != nil {
					onEnd()
				}
			},
		)
		if err == nil {
			return true
		}
		core.LogDragTrace("nsapp-linux-native-drag-err", err.Error())
	}
	_, err := desktop.StartDrag(cx, desktop.DragOptions{
		Type:    appui.DragTypeItems,
		Data:    encoded,
		Value:   payload,
		Actions: desktop.DragActionCopy,
		Image:   imgSrc,
		Hotspot: hotspot,
		OnEnd: func(desktop.DragResult) {
			core.ClearOutboundDragFiles()
			if onEnd != nil {
				onEnd()
			}
		},
	})
	if err != nil {
		core.ClearOutboundDragFiles()
		core.LogDragTrace("nsapp-start-drag-err", err.Error())
		return false
	}
	return true
}

func (w *Workspace) StartItemDrag(cx *nsgocore.Scope, anchorID string, onEnd func()) bool {
	if w == nil || w.svc == nil || anchorID == "" {
		return false
	}
	if cx == nil {
		cx = w.scope
	}
	if cx == nil || !desktop.CanStartDrag(cx) {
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

	copied := slices.Clone(ids)
	go func() {
		if err := w.svc.RecordRecentlyUsed(copied); err == nil {
			if recentIDs, err := w.svc.GetRecentlyUsedIDs(); err == nil {
				w.postUI(func() { w.recentCount.Set(len(recentIDs)) })
			}
		}
	}()

	paths := make([]string, 0, len(dragItems))
	for _, it := range dragItems {
		if it.FilePath != "" {
			paths = append(paths, it.FilePath)
		}
	}
	if len(paths) > 0 {
		core.PrepareOutboundDragFiles(paths)
	} else {
		core.ClearOutboundDragFiles()
	}

	showCountBadge := len(dragItems) > 1 && (runtime.GOOS != "darwin" || len(paths) == 0)
	preview := w.dragPreviewFor(dragItems, showCountBadge)
	imgSrc, hotspot := dragPreviewImageSource(preview)
	core.LogDragTrace("nsapp-start-drag", fmt.Sprintf("ids=%v paths=%d hasImage=%t size=%vx%v", copied, len(paths), !imgSrc.Empty(), imgSrc.Size.Width, imgSrc.Size.Height))
	libID, libPath, libName := w.activeLibraryDragMeta()
	payload := appui.ItemDragPayload{
		ItemIDs:           copied,
		SourceLibraryID:   libID,
		SourceLibraryPath: libPath,
		SourceLibraryName: libName,
	}
	encoded := appui.EncodeItemDragPayloadWithLibrary(copied, libID, libPath, libName)
	return w.dispatchItemDrag(cx, paths, preview, imgSrc, hotspot, payload, encoded, onEnd)
}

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

func (w *Workspace) AddVariantFiles(parentID string, paths []string) {
	if w == nil || w.svc == nil || parentID == "" || len(paths) == 0 {
		return
	}
	w.HandleDrop(paths, nil, ingest.PagesDestination(parentID), func(core.CommitIngestResult) {
		w.LoadVariantGroup(parentID)
	})
}

func (w *Workspace) ImportPathsToFolder(paths []string, folderID string) {
	if w == nil || w.svc == nil || len(paths) == 0 {
		return
	}
	w.HandleDrop(paths, nil, ingest.FolderDestination(folderID))
}

func (w *Workspace) FolderCanNest(folderID, parentID string) bool {
	return w.FolderIndex().CanNest(folderID, parentID)
}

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

func (w *Workspace) BuildPluginItemContext(itemIDs []string, primary *core.Item) plugin.ItemContext {
	folder := ""
	if w != nil && w.nav != nil && w.nav.Get() == NavFolder {
		folder = strings.TrimSpace(w.folderID.Get())
	}
	items := make([]map[string]any, 0, len(itemIDs))
	for _, id := range itemIDs {
		if w != nil && w.svc != nil {
			if it, err := w.svc.GetItem(id); err == nil && it != nil {
				items = append(items, map[string]any{
					"id":        it.ID,
					"name":      it.Name,
					"filename":  it.Filename,
					"extension": it.Extension,
					"mimeType":  it.MimeType,
					"filePath":  it.FilePath,
					"width":     it.Width,
					"height":    it.Height,
				})
			}
		}
	}
	var primaryMap map[string]any
	if primary != nil {
		primaryMap = map[string]any{
			"id":        primary.ID,
			"name":      primary.Name,
			"filename":  primary.Filename,
			"extension": primary.Extension,
			"mimeType":  primary.MimeType,
			"filePath":  primary.FilePath,
			"width":     primary.Width,
			"height":    primary.Height,
		}
	} else if len(items) > 0 {
		primaryMap = items[0]
	}
	return plugin.ItemContext{
		Item:   primaryMap,
		Items:  items,
		Folder: folder,
	}
}

func (w *Workspace) ExecutePluginAction(actionID string, ctx plugin.ItemContext) {
	if w == nil || w.host == nil || w.host.pluginHost == nil || strings.TrimSpace(actionID) == "" {
		return
	}
	run := func() {
		res, err := w.host.pluginHost.RunActionWithResult(actionID, ctx)
		w.postUI(func() {
			if w.isDisposed() {
				return
			}
			if err != nil {
				w.Toast(ui.ToastError, err.Error())
				return
			}
			if res == nil {
				return
			}
			if res.Refresh {
				w.RefreshAll()
			}
			if len(res.SelectItems) > 0 {
				w.SelectItem(res.SelectItems[0], false)
			}
			if res.Navigate != "" {
				w.Navigate(res.Navigate, "")
			}
			if res.ReferenceItemID != "" && w.svc != nil {
				if it, gErr := w.svc.GetItem(res.ReferenceItemID); gErr == nil && it != nil {
					w.StartAIComposedSearch(*it)
				}
			}
			if res.Toast != "" {
				w.Toast(ui.ToastSuccess, res.Toast)
			}
		})
	}
	if w.syncLoad {
		run()
		return
	}
	go run()
}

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

func (w *Workspace) RegenerateThumbnails(ids []string) {
	if w.thumbQueue == nil || len(ids) == 0 {
		return
	}
	queued := w.thumbQueue.RegenerateFromStore(w.Store(), ids)
	if queued > 0 && w.host != nil {
		w.Toast(ui.ToastInfo, w.host.Translator().T("contextMenu.generateThumbnails"))
	}
}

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

func (w *Workspace) PreviewStandaloneItem() *core.Item {
	if w == nil || w.previewStandaloneItem == nil {
		return nil
	}
	return w.previewStandaloneItem.Get()
}

func (w *Workspace) PreviewPluginOverride() string {
	if w == nil || w.previewPluginOverride == nil {
		return ""
	}
	return w.previewPluginOverride.Get()
}

func (w *Workspace) SetPreviewPluginOverride(pluginID string) {
	if w == nil || w.previewPluginOverride == nil {
		return
	}
	w.previewPluginOverride.Set(strings.TrimSpace(pluginID))
}

func (w *Workspace) OpenPreviewWithPlugin(itemID, pluginID string) {
	if w == nil {
		return
	}
	w.SetPreviewPluginOverride(pluginID)
	if !w.IsPreviewOpen() {
		w.OpenPreview(itemID)
	}
}

func (w *Workspace) TogglePreviewPlugin(itemID, pluginID string) {
	if w == nil {
		return
	}
	pid := strings.TrimSpace(pluginID)
	if pid == "" {
		return
	}
	if w.IsPreviewOpen() && w.previewPluginOverride != nil && w.previewPluginOverride.GetUntracked() == pid {
		w.previewPluginOverride.Set("")
		return
	}
	w.OpenPreviewWithPlugin(itemID, pid)
}

func (w *Workspace) OpenPreview(id string) {
	start := time.Now()
	if w.monitor != nil {
		w.monitor.MarkPreviewOpenStart()
	}
	st := w.Store()
	findStart := time.Now()
	idx := -1
	if st != nil && st.Len() > 0 {
		idx = st.IndexOf(id)
	}
	variantID := ""
	var standalone *core.Item
	if idx < 0 && id != "" {
		var loaded *core.Item
		if w.remoteClient == nil && w.svc != nil {
			if it, err := w.svc.GetItem(id); err == nil && it != nil {
				loaded = it
			}
		}
		if loaded == nil && w.activeItem != nil {
			if cur := w.activeItem.GetUntracked(); cur != nil && cur.ID == id {
				cp := *cur
				loaded = &cp
			}
		}
		if loaded != nil {
			if loaded.VariantOf != "" && st != nil {
				if pIdx := st.IndexOf(loaded.VariantOf); pIdx >= 0 {
					idx = pIdx
					variantID = id
					cp := *loaded
					w.activeItem.Set(&cp)
				}
			}
			if idx < 0 {
				cp := *loaded
				standalone = &cp
			}
		}
	}
	if idx < 0 && standalone == nil {
		if id != "" || st == nil || st.Len() == 0 {
			return
		}
		idx = 0
	}
	findDur := time.Since(findStart)
	targetID := ""
	if standalone != nil {
		targetID = standalone.ID
	} else {
		targetID = st.IDAt(idx)
	}
	selectStart := time.Now()
	if standalone != nil {
		cp := *standalone
		w.setSelectedIDs([]string{cp.ID})
		w.activeItem.Set(&cp)
		if cp.VariantOf != "" || len(cp.Variants) > 0 {
			variantID = cp.ID
			w.LoadVariantGroup(cp.ID)
		} else {
			w.clearVariantState()
		}
	} else if variantID == "" {
		if sel := w.selectedIDs.Get(); len(sel) != 1 || sel[0] != targetID {
			w.SelectItem(targetID, false)
		}
	} else {
		w.LoadVariantGroup(variantID)
	}
	selectDur := time.Since(selectStart)
	if w.previewStandaloneItem != nil {
		w.previewStandaloneItem.Set(standalone)
	}
	if w.previewVariantID != nil {
		w.previewVariantID.Set(variantID)
	}
	if w.previewCollectionScoped != nil {
		scoped := variantID != "" || (standalone == nil && w.pagesOverlayCoverID != "" && w.pagesOverlayCoverID == targetID)
		w.previewCollectionScoped.Set(scoped)
	}
	w.previewIndex.Set(idx)
	w.previewZoom.Set(1.0)
	if w.mobilePreviewChromeVisible != nil {
		w.mobilePreviewChromeVisible.Set(true)
	}
	if ctrl := w.previewController(); ctrl != nil {
		ctrl.Reset()
	}
	openSetStart := time.Now()
	w.previewOpen.Set(true)
	if w.host != nil {
		w.host.MarkActivity()
	}
	openSetDur := time.Since(openSetStart)
	if w.monitor != nil {
		total := 0
		if st != nil {
			total = st.Len()
		}
		w.monitor.LogPreviewTiming(w, "open", time.Since(start), fmt.Sprintf(
			"id=%s idx=%d/%d findMs=%.2f selectMs=%.2f setOpenMs=%.2f",
			targetID, idx, total,
			float64(findDur.Microseconds())/1000.0,
			float64(selectDur.Microseconds())/1000.0,
			float64(openSetDur.Microseconds())/1000.0,
		))
	}
	if variantID != "" {
		w.RecordUsed(variantID)
	} else {
		w.RecordUsed(targetID)
	}
}

func (w *Workspace) ClosePreview() {
	if w == nil {
		return
	}
	start := time.Now()
	if w.previewOpen != nil {
		w.previewOpen.Set(false)
	}
	if w.previewVariantID != nil {
		w.previewVariantID.Set("")
	}
	if w.previewStandaloneItem != nil {
		w.previewStandaloneItem.Set(nil)
	}
	if w.previewCollectionScoped != nil {
		w.previewCollectionScoped.Set(false)
	}
	if w.previewPluginOverride != nil {
		w.previewPluginOverride.Set("")
	}
	if w.monitor != nil {
		w.monitor.LogPreviewTiming(w, "close", time.Since(start), fmt.Sprintf("items=%d", w.itemsCount.Load()))
	}
	if w.host != nil {
		w.host.MarkActivity()
		w.host.ScheduleMemoryReclaimAfter(idlePreviewReclaimDelay, w.host.PrefsSnapshot().PerfIdleCacheTrim)
	}
}

func (w *Workspace) StepPreview(delta int) {
	if len(w.CurrentPreviewCollectionPages()) > 1 && w.StepPreviewPage(delta) {
		return
	}
	if w.PreviewStandaloneItem() != nil {
		return
	}
	n := w.ItemCount()
	if n == 0 {
		return
	}
	next := w.previewIndex.Get() + delta
	if next < 0 {
		next = n - 1
	} else if next >= n {
		next = 0
	}
	w.JumpPreview(next)
}

func (w *Workspace) JumpPreview(index int) {
	n := w.ItemCount()
	if index < 0 || index >= n {
		return
	}
	it := w.ItemAt(index)
	if w.previewVariantID != nil {
		w.previewVariantID.Set("")
	}
	if w.previewStandaloneItem != nil {
		w.previewStandaloneItem.Set(nil)
	}
	if w.previewCollectionScoped != nil {
		w.previewCollectionScoped.Set(false)
	}
	w.previewIndex.Set(index)
	w.previewZoom.Set(1.0)
	if ctrl := w.previewController(); ctrl != nil {
		ctrl.Reset()
	}
	w.SelectItem(it.ID, false)
	w.RecordUsed(it.ID)
}

func (w *Workspace) setPreviewController(ctrl *preview.Controller) {
	w.mu.Lock()
	w.previewCtrl = ctrl
	w.mu.Unlock()
}

func (w *Workspace) clearPreviewController(ctrl *preview.Controller) {
	w.mu.Lock()
	if w.previewCtrl == ctrl {
		w.previewCtrl = nil
	}
	w.mu.Unlock()
}

func (w *Workspace) previewController() *preview.Controller {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.previewCtrl
}

func (w *Workspace) setGalleryController(ctrl *gallery.Controller) {
	w.mu.Lock()
	w.galleryCtrl = ctrl
	w.mu.Unlock()
}

func (w *Workspace) clearGalleryController(ctrl *gallery.Controller) {
	w.mu.Lock()
	if w.galleryCtrl == ctrl {
		w.galleryCtrl = nil
	}
	w.mu.Unlock()
}

func (w *Workspace) galleryController() *gallery.Controller {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.galleryCtrl
}

func (w *Workspace) PreviewZoomIn() {
	if ctrl := w.previewController(); ctrl != nil {
		ctrl.ZoomIn()
	}
}

func (w *Workspace) PreviewZoomOut() {
	if ctrl := w.previewController(); ctrl != nil {
		ctrl.ZoomOut()
	}
}

func (w *Workspace) PreviewResetZoom() {
	if ctrl := w.previewController(); ctrl != nil {
		ctrl.Reset()
	}
}

func (w *Workspace) PreviewSetZoom(zoom float64) {
	if ctrl := w.previewController(); ctrl != nil {
		ctrl.SetZoom(zoom)
	}
}

func (w *Workspace) MoveSelectionDir(dir gallery.Direction) {
	if w.nav != nil {
		if w.nav.Get() == NavTags || isPluginPageNav(w.nav.Get()) {
			return
		}
	}
	if ctrl := w.galleryController(); ctrl != nil && ctrl.MoveSelection(dir) {
		return
	}
	switch dir {
	case gallery.DirLeft, gallery.DirUp:
		w.MoveSelection(-1)
	case gallery.DirRight, gallery.DirDown:
		w.MoveSelection(1)
	}
}

func (w *Workspace) MoveSelection(delta int) {
	if w.pagesOverlayCoverID != "" && (w.previewOpen == nil || !w.previewOpen.Get()) {
		if w.StepPagesOverlaySelection(w.pagesOverlayCoverID, delta) {
			return
		}
	}
	st := w.Store()
	n := st.Len()
	if n == 0 {
		return
	}
	sel := w.selectedIDs.Get()
	if len(sel) == 0 {
		w.SelectItem(st.IDAt(0), false)
		return
	}
	curIdx := st.IndexOf(sel[0])
	if curIdx < 0 {
		curIdx = 0
	}
	next := max(0, min(n-1, curIdx+delta))
	w.SelectItem(st.IDAt(next), false)
	if w.previewOpen.Get() {
		w.JumpPreview(next)
	}
}

func (w *Workspace) ImportPaths(paths []string) {
	if w == nil || w.svc == nil || len(paths) == 0 {
		return
	}
	w.HandleDrop(paths, nil, ingest.RootDestination())
}

func (w *Workspace) PickAndImportFiles() {
	if w == nil || w.scope == nil {
		return
	}
	dest := w.CurrentDropDestination()
	if dest.Kind == ingest.DestReject {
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
		w.HandleDrop(paths, nil, dest)
	})
}

func (w *Workspace) PickAndAddVariantFile(primaryID string) {
	if w == nil || w.scope == nil || w.svc == nil || primaryID == "" {
		return
	}
	title := "Add Page File..."
	if w.host != nil {
		title = w.host.Translator().T("variants.addFile")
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
		if len(paths) == 0 {
			return
		}
		w.HandleDrop(paths, nil, ingest.PagesDestination(primaryID), func(core.CommitIngestResult) {
			w.LoadVariantGroup(primaryID)
		})
	})
}

func (w *Workspace) RowHeight() float64 {
	if w == nil {
		return defaultRowHeight
	}
	if w.rowHeight != nil {
		return w.rowHeight.Get()
	}
	if w.prefs != nil {
		return w.prefs.Get().RowHeight
	}
	return defaultRowHeight
}

func (w *Workspace) SetRowHeight(v float64, animate bool) {
	if w == nil {
		return
	}
	clamped := clampFloat(v, minGalleryRowHeight, maxGalleryRowHeight, defaultRowHeight)
	w.mu.Lock()
	if animate {
		w.zoomAnimate = true
	}
	w.mu.Unlock()

	if w.rowHeight != nil {
		w.rowHeight.Set(clamped)
	}
	if w.syncLoad || w.host == nil || w.prefs == nil {
		w.SavePrefs(func(p *Prefs) { p.RowHeight = clamped })
		return
	}
	w.mu.Lock()
	if w.rowHeightSaveTimer != nil {
		w.rowHeightSaveTimer.Stop()
	}
	w.rowHeightSaveTimer = time.AfterFunc(180*time.Millisecond, func() {
		w.postUI(func() {
			w.FlushRowHeightPrefs()
		})
	})
	w.mu.Unlock()
}

func (w *Workspace) ConsumeZoomAnimate() bool {
	if w == nil {
		return false
	}
	w.mu.Lock()
	v := w.zoomAnimate
	w.zoomAnimate = false
	w.mu.Unlock()
	return v
}

func (w *Workspace) FlushRowHeightPrefs() {
	if w == nil || !w.bound || w.rowHeight == nil || w.prefs == nil {
		return
	}
	target := clampFloat(w.rowHeight.Get(), minGalleryRowHeight, maxGalleryRowHeight, defaultRowHeight)
	if w.prefs.Get().RowHeight != target {
		w.SavePrefs(func(p *Prefs) { p.RowHeight = target })
	}
}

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
	if w.rowHeight != nil && w.rowHeight.Get() != cur.RowHeight {
		w.rowHeight.Set(cur.RowHeight)
	}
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

func (w *Workspace) SwitchLibrary(path string) {
	if w == nil || w.svc == nil || path == "" {
		return
	}
	if !w.IsRemote() {
		if cur := w.library.Get(); cur != nil && cur.Path == path {
			return
		}
	}
	w.remoteClient = nil
	w.remotePeer = nil
	w.remoteActiveLibID = ""
	w.remoteActiveLibPath = ""
	w.resetRemotePagination()
	if w.host != nil && w.host.PeerStore() != nil {
		_ = w.host.PeerStore().SetActive("")
	}
	w.switchingLib.Store(true)
	_, err := w.svc.OpenLibrary(path)
	w.switchingLib.Store(false)
	if err != nil {
		w.Toast(ui.ToastError, err.Error())
		return
	}
	w.clearLibraryState()
	w.CloseMobileSidebar()
	w.RefreshAll()
	w.bumpPeerRev()
}

func (w *Workspace) IsSidebarOpen() bool {
	if w == nil {
		return false
	}
	if w.host != nil && w.host.IsMobile() {
		return w.mobileSidebarOpen != nil && w.mobileSidebarOpen.Get()
	}
	if w.nav != nil && isPluginPageNav(w.nav.Get()) && !hasActivePluginLeftSidebar(w.host, w) {
		return false
	}
	return w.prefs != nil && w.prefs.Get().SidebarOpen
}

func (w *Workspace) ToggleSidebar() {
	if w == nil {
		return
	}
	if w.host != nil && w.host.IsMobile() {
		if w.mobileSidebarOpen != nil {
			w.mobileSidebarOpen.Set(!w.mobileSidebarOpen.Get())
		}
		return
	}
	if w.nav != nil && isPluginPageNav(w.nav.Get()) && !hasActivePluginLeftSidebar(w.host, w) {
		return
	}
	w.SavePrefs(func(p *Prefs) { p.SidebarOpen = !p.SidebarOpen })
}

func (w *Workspace) IsInspectorOpen() bool {
	if w == nil {
		return false
	}
	if w.host != nil && w.host.IsMobile() {
		return w.mobileInspectorOpen != nil && w.mobileInspectorOpen.Get()
	}
	if w.prefs == nil {
		return false
	}
	if w.nav != nil && isPluginPageNav(w.nav.Get()) {
		return w.prefs.Get().PluginInspectorOpen
	}
	return w.prefs.Get().InspectorOpen
}

func (w *Workspace) ToggleInspector() {
	if w == nil {
		return
	}
	if w.host != nil && w.host.IsMobile() {
		if w.mobileInspectorOpen != nil {
			w.mobileInspectorOpen.Set(!w.mobileInspectorOpen.Get())
		}
		return
	}
	if w.nav != nil && isPluginPageNav(w.nav.Get()) {
		w.SavePrefs(func(p *Prefs) { p.PluginInspectorOpen = !p.PluginInspectorOpen })
		return
	}
	w.SavePrefs(func(p *Prefs) { p.InspectorOpen = !p.InspectorOpen })
}

func (w *Workspace) IsPluginPanelsFloating() bool {
	if w == nil {
		return false
	}
	if w.prefs != nil {
		if pref := w.prefs.Get().PluginPanelsFloating; pref != nil {
			return *pref
		}
	}
	return isActivePluginPageFloating(w.host, w)
}

func (w *Workspace) TogglePluginPanelsFloating() {
	if w == nil {
		return
	}
	next := !w.IsPluginPanelsFloating()
	w.SavePrefs(func(p *Prefs) {
		v := next
		p.PluginPanelsFloating = &v
	})
}

func (w *Workspace) InspectorTab() string {
	if w == nil || w.inspectorTab == nil {
		return "details"
	}
	if tab := w.inspectorTab.Get(); tab != "" {
		return tab
	}
	return "details"
}

func (w *Workspace) SetInspectorTab(tab string) {
	if w == nil || w.inspectorTab == nil {
		return
	}
	if tab != "pages" && tab != "plugin" {
		tab = "details"
	}
	w.inspectorTab.Set(tab)
}

type previewPluginInspectorSlot struct {
	FallbackTitle string
	Host          *pluginUIHost
}

func (s *previewPluginInspectorSlot) TabTitle() string {
	if s == nil {
		return ""
	}
	if s.Host != nil {
		if t := s.Host.Title(s.FallbackTitle); t != "" {
			return t
		}
	}
	if s.FallbackTitle != "" {
		return s.FallbackTitle
	}
	return "Plugin"
}

func (w *Workspace) IsPreviewOpen() bool {
	if w == nil || w.previewOpen == nil {
		return false
	}
	return w.previewOpen.Get()
}

func (w *Workspace) PreviewPluginUI() *previewPluginInspectorSlot {
	if w == nil || w.previewPluginUI == nil {
		return nil
	}
	return w.previewPluginUI.Get()
}

func (w *Workspace) SetPreviewPluginUI(slot *previewPluginInspectorSlot) {
	if w == nil || w.previewPluginUI == nil {
		return
	}
	w.previewPluginUI.Set(slot)
}

func (w *Workspace) ClearPreviewPluginUI(host *pluginUIHost) {
	if w == nil || w.previewPluginUI == nil {
		return
	}
	cur := w.previewPluginUI.Get()
	if cur != nil && (host == nil || cur.Host == host) {
		w.previewPluginUI.Set(nil)
		if w.InspectorTab() == "plugin" {
			w.SetInspectorTab("details")
		}
	}
}

func (w *Workspace) PluginPageUI() *previewPluginInspectorSlot {
	if w == nil || w.pluginPageUI == nil {
		return nil
	}
	return w.pluginPageUI.Get()
}

func (w *Workspace) SetPluginPageUI(slot *previewPluginInspectorSlot) {
	if w == nil || w.pluginPageUI == nil {
		return
	}
	w.pluginPageUI.Set(slot)
}

func (w *Workspace) ClearPluginPageUI(host *pluginUIHost) {
	if w == nil || w.pluginPageUI == nil {
		return
	}
	cur := w.pluginPageUI.Get()
	if cur != nil && (host == nil || cur.Host == host) {
		w.pluginPageUI.Set(nil)
	}
}

func (w *Workspace) OpenInspectorPages(itemID string) {
	if w == nil || itemID == "" {
		return
	}
	w.SelectItem(itemID, false)
	w.SetInspectorTab("pages")
	if !w.IsInspectorOpen() {
		w.ToggleInspector()
	}
}

func (w *Workspace) CloseMobileSidebar() {
	if w == nil || w.host == nil || !w.host.IsMobile() {
		return
	}
	if w.mobileSidebarOpen != nil && w.mobileSidebarOpen.Get() {
		w.mobileSidebarOpen.Set(false)
	}
}

func (w *Workspace) IsMobileFiltersOpen() bool {
	return w != nil && w.mobileFiltersOpen != nil && w.mobileFiltersOpen.Get()
}

func (w *Workspace) ToggleMobileFilters() {
	if w == nil || w.mobileFiltersOpen == nil {
		return
	}
	w.mobileFiltersOpen.Set(!w.mobileFiltersOpen.Get())
}

func (w *Workspace) SetGalleryScrollMotion(throttled bool, visibleIndices []int) {
	if w == nil || w.syncLoad || w.thumbQueue == nil {
		return
	}
	if throttled {
		w.thumbQueue.SetScrollPaused(true)
		return
	}
	st := w.Store()
	if st == nil {
		return
	}
	n := st.Len()
	visible := make([]core.Item, 0, len(visibleIndices))
	for _, idx := range visibleIndices {
		if idx >= 0 && idx < n {
			visible = append(visible, st.ItemAt(idx))
		}
	}
	w.thumbQueue.SubmitViewport(visible)
}

func (w *Workspace) ItemImagePathAt(idx int) string {
	st := w.Store()
	if st == nil || idx < 0 || idx >= st.Len() {
		return ""
	}
	if w != nil && w.remoteClient != nil {
		if id := st.IDAt(idx); id != "" {
			return w.remoteClient.ThumbURL(id)
		}
		return ""
	}
	if st.HasThumbnailAt(idx) && !st.HasHydratedAt(idx) {
		if id := st.IDAt(idx); id != "" && w != nil && w.library != nil {
			if lib := w.library.Get(); lib != nil && lib.Path != "" {
				itemDir := filepath.Join(lib.Path, "items", id)
				w.thumbPathMu.RLock()
				if cached, ok := w.thumbPathCache[itemDir]; ok {
					w.thumbPathMu.RUnlock()
					return cached
				}
				w.thumbPathMu.RUnlock()
				resolved := core.ResolveThumbnailPath(itemDir)
				if resolved != "" {
					w.thumbPathMu.Lock()
					if w.thumbPathCache == nil {
						w.thumbPathCache = make(map[string]string, 256)
					}
					if len(w.thumbPathCache) > 2048 {
						clear(w.thumbPathCache)
					}
					w.thumbPathCache[itemDir] = resolved
					w.thumbPathMu.Unlock()
				}
				return resolved
			}
		}
	}
	return w.ItemImagePathCached(st.ItemAt(idx))
}

func (w *Workspace) ItemImagePathMemCachedAt(idx int) string {
	st := w.Store()
	if st == nil || idx < 0 || idx >= st.Len() {
		return ""
	}
	if w != nil && w.remoteClient != nil {
		if id := st.IDAt(idx); id != "" {
			return w.remoteClient.ThumbURL(id)
		}
		return ""
	}
	if st.HasThumbnailAt(idx) && !st.HasHydratedAt(idx) {
		if id := st.IDAt(idx); id != "" && w != nil && w.library != nil {
			if lib := w.library.Get(); lib != nil && lib.Path != "" {
				itemDir := filepath.Join(lib.Path, "items", id)
				w.thumbPathMu.RLock()
				cached, ok := w.thumbPathCache[itemDir]
				w.thumbPathMu.RUnlock()
				if ok {
					return cached
				}
				return ""
			}
		}
	}
	return w.ItemImagePathMemCached(st.ItemAt(idx))
}

func (w *Workspace) ItemImagePathMemCached(item core.Item) string {
	if w != nil && w.remoteClient != nil && item.ID != "" {
		return w.remoteClient.ThumbURL(item.ID)
	}
	if item.HasThumbnail {
		itemDir := item.ItemPath
		if itemDir == "" && item.ID != "" && w != nil && w.library != nil {
			if lib := w.library.Get(); lib != nil && lib.Path != "" {
				itemDir = filepath.Join(lib.Path, "items", item.ID)
			}
		}
		if itemDir != "" && w != nil {
			w.thumbPathMu.RLock()
			cached, ok := w.thumbPathCache[itemDir]
			w.thumbPathMu.RUnlock()
			if ok {
				return cached
			}
		}
		return ""
	}
	if MediaKind(item) == "image" && item.FilePath != "" {
		return item.FilePath
	}
	return ""
}

func (w *Workspace) ItemImagePathCached(item core.Item) string {
	if w != nil && w.remoteClient != nil && item.ID != "" {
		return w.remoteClient.ThumbURL(item.ID)
	}
	if item.HasThumbnail {
		itemDir := item.ItemPath
		if itemDir == "" && item.ID != "" && w != nil && w.library != nil {
			if lib := w.library.Get(); lib != nil && lib.Path != "" {
				itemDir = filepath.Join(lib.Path, "items", item.ID)
			}
		}
		if itemDir != "" {
			if w != nil {
				w.thumbPathMu.RLock()
				if cached, ok := w.thumbPathCache[itemDir]; ok {
					w.thumbPathMu.RUnlock()
					return cached
				}
				w.thumbPathMu.RUnlock()
			}
			resolved := core.ResolveThumbnailPath(itemDir)
			if w != nil && resolved != "" {
				w.thumbPathMu.Lock()
				if w.thumbPathCache == nil {
					w.thumbPathCache = make(map[string]string, 256)
				}
				if len(w.thumbPathCache) > 2048 {
					clear(w.thumbPathCache)
				}
				w.thumbPathCache[itemDir] = resolved
				w.thumbPathMu.Unlock()
			}
			return resolved
		}
	}
	if MediaKind(item) == "image" && item.FilePath != "" {
		return item.FilePath
	}
	return ""
}

func ItemImagePath(item core.Item) string {
	if item.HasThumbnail && item.ItemPath != "" {
		return core.ResolveThumbnailPath(item.ItemPath)
	}
	if MediaKind(item) == "image" && item.FilePath != "" {
		return item.FilePath
	}
	return ""
}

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
