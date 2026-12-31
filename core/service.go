package core

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"bowerbird/pkg/mcpserver"
	"bowerbird/skills"
)

type Service struct {
	mgr          *LibraryManager
	rootMgr      *LibraryManager
	host         Host
	windowScoped bool
	acquired     bool

	settingsMu sync.Mutex
}

func NewService(mgr *LibraryManager) *Service {
	return &Service{mgr: mgr, rootMgr: mgr}
}

func NewWindowService(root *LibraryManager, host Host) *Service {
	return &Service{
		mgr:          root,
		rootMgr:      root,
		host:         host,
		windowScoped: true,
	}
}

func (s *Service) root() *LibraryManager {
	if s.rootMgr != nil {
		return s.rootMgr
	}
	return s.mgr
}

func (s *Service) OpenNewWindow(libraryPath string) error {
	if h := s.getHost(); h != nil {
		h.OpenNewMainWindow(libraryPath)
	}
	return nil
}

func (s *Service) ReleaseWindow() {
	if !s.windowScoped || !s.acquired {
		return
	}
	root := s.root()
	if root == nil || root.pool == nil || s.mgr == nil {
		return
	}
	root.pool.Release(s.mgr)
	s.mgr = nil
	s.acquired = false
}

func (s *Service) ReleaseActiveLibrary() {
	if s == nil {
		return
	}
	root := s.root()
	if root == nil || root.pool == nil || s.mgr == nil {
		return
	}
	oldMgr := s.mgr
	if released, _ := root.pool.release(oldMgr); released {
		s.acquired = false
		if s.windowScoped {
			s.mgr = nil
		} else {
			s.mgr = root
		}
	}
}

func (s *Service) SetManager(mgr *LibraryManager) {
	s.mgr = mgr
	if s.rootMgr == nil {
		s.rootMgr = mgr
	}
	if mgr != nil && s.host == nil {
		s.host = mgr.Host()
	}
}

func (s *Service) getHost() Host {
	if s.host != nil {
		return s.host
	}
	if s.mgr != nil {
		return s.mgr.Host()
	}
	return nil
}

func (s *Service) emit(name string, payload any) {
	if h := s.getHost(); h != nil {
		h.Emit(name, payload)
	}
}

func (s *Service) GetActiveLibrary() (*LibraryInfo, error) {
	if s.mgr == nil {
		return nil, nil
	}
	return s.mgr.GetActiveLibrary(), nil
}

func (s *Service) CreateLibrary(parentDir string, libName string) (*LibraryInfo, error) {
	root := s.root()
	if root == nil {
		return nil, ErrCoreNotInitialized
	}
	if root.pool != nil && (s.windowScoped || s.acquired || root.pool.RefCountOf(s.mgr) > 1) {
		tempMgr := root.newChildManager()
		info, err := tempMgr.CreateLibrary(parentDir, libName)
		if err != nil {
			return nil, WrapAppError(ErrCodeCreateLibDirFailed, err)
		}
		tempMgr.closeDBOnly()
		return s.OpenLibrary(info.Path)
	}
	info, err := s.mgr.CreateLibrary(parentDir, libName)
	if err != nil {
		return nil, WrapAppError(ErrCodeCreateLibDirFailed, err)
	}
	if root.pool != nil {
		root.pool.RegisterInitial(s.mgr)
	}
	s.emit(LibraryOpenedEvent, info)
	s.openMainWindow()
	_ = s.CloseSetupWindow()
	return info, nil
}

func (s *Service) OpenLibrary(libraryPath string) (*LibraryInfo, error) {
	return s.openLibrary(libraryPath, true)
}

func (s *Service) OpenLibraryWithoutPersist(libraryPath string) (*LibraryInfo, error) {
	return s.openLibrary(libraryPath, false)
}

func (s *Service) openLibrary(libraryPath string, persistUserData bool) (*LibraryInfo, error) {
	root := s.root()
	if root == nil {
		return nil, ErrCoreNotInitialized
	}
	if pool := root.pool; pool != nil {
		newMgr, err := pool.Acquire(libraryPath)
		if err != nil {
			return nil, WrapAppError(ErrCodeInvalidLibDir, err)
		}
		oldMgr := s.mgr
		wasAcquired := s.acquired
		s.mgr = newMgr
		s.acquired = true
		if wasAcquired && oldMgr != nil {
			pool.Release(oldMgr)
		} else if !s.windowScoped && oldMgr != nil {
			pool.Release(oldMgr)
		}
		if persistUserData && root.userData != nil {
			_ = root.userData.SetActiveLibraryPath(libraryPath)
		}
		info := newMgr.GetActiveLibrary()
		s.emit(LibraryOpenedEvent, info)
		if !s.windowScoped {
			s.openMainWindow()
			_ = s.CloseSetupWindow()
		}
		return info, nil
	}
	info, err := s.mgr.openLibraryInternal(libraryPath, persistUserData)
	if err != nil {
		return nil, WrapAppError(ErrCodeInvalidLibDir, err)
	}
	s.emit(LibraryOpenedEvent, info)
	if !s.windowScoped {
		s.openMainWindow()
		_ = s.CloseSetupWindow()
	}
	return info, nil
}

func (s *Service) UpdateLibraryDetails(name string, icon string) (*LibraryInfo, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	info, err := s.mgr.UpdateLibraryDetails(name, icon)
	if err != nil {
		return nil, WrapAppError(ErrCodeUpdateLibraryFailed, err)
	}
	s.emit(LibraryOpenedEvent, info)
	return info, nil
}

func (s *Service) SaveLibraryIcon(png []byte) (*LibraryInfo, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	info, err := s.mgr.SaveLibraryIcon(png)
	if err != nil {
		return nil, WrapAppError(ErrCodeUpdateLibraryFailed, err)
	}
	s.emit(LibraryOpenedEvent, info)
	return info, nil
}

func (s *Service) GetLibraryIconPath() string {
	if s.mgr == nil {
		return ""
	}
	return s.mgr.LibraryIconPath()
}

func (s *Service) CloseLibrary() error {
	if s.mgr == nil {
		return nil
	}
	root := s.root()
	if root != nil && root.pool != nil {
		oldMgr := s.mgr
		if released, _ := root.pool.release(oldMgr); released {
			s.acquired = false
			if s.windowScoped {
				s.mgr = nil
			} else {
				s.mgr = root
				if root.userData != nil {
					_ = root.userData.ClearActiveLibraryPath()
				}
			}
			s.emit(LibraryClosedEvent, "")
			if !s.windowScoped {
				_ = s.OpenSetupWindow()
				if h := s.getHost(); h != nil {
					h.CloseMainWindow()
				}
			}
			return nil
		}
	}
	err := s.mgr.CloseLibrary()
	if err != nil {
		return WrapAppError(ErrCodeCloseLibraryFailed, err)
	}
	s.acquired = false
	s.emit(LibraryClosedEvent, "")
	if !s.windowScoped {
		_ = s.OpenSetupWindow()
		if h := s.getHost(); h != nil {
			h.CloseMainWindow()
		}
	}
	return nil
}

func (s *Service) RescanLibrary() (int, error) {
	if s.mgr == nil {
		return 0, ErrCoreNotInitialized
	}
	return s.mgr.RescanLibrary()
}

func (s *Service) openMainWindow() {
	if h := s.getHost(); h != nil {
		h.OpenMainWindow()
	}
}

func (s *Service) GetItems(query string, sortOrder string) ([]Item, error) {
	if s.mgr == nil {
		return []Item{}, nil
	}
	return s.mgr.GetItems(query, sortOrder)
}

func (s *Service) QueryWorkspace(query string, sortOrder string, offset int, limit int, folderScope []string, onlyUnrated bool) (*QueryPage, error) {
	if s.mgr == nil {
		return &QueryPage{Items: []Item{}}, nil
	}
	spec, err := ParseQuery(query)
	if err != nil {
		return nil, err
	}
	page, err := s.mgr.QueryPage(spec, sortOrder, offset, limit, folderScope, onlyUnrated)
	if err != nil {
		return nil, err
	}
	return &page, nil
}

func (s *Service) ListLibraryItems(query string, sortOrder string, offset int, limit int) ([]Item, int, error) {
	if s.mgr == nil {
		return []Item{}, 0, nil
	}
	spec, err := ParseQuery(query)
	if err != nil {
		return nil, 0, err
	}
	page, err := s.mgr.queryPage(spec, sortOrder, offset, limit, nil, false, false)
	if err != nil {
		return nil, 0, err
	}
	return page.Items, page.Total, nil
}

func (s *Service) QueryWorkspaceIndex(query, sortOrder string, folderScope []string, onlyUnrated, trash bool) (*QueryPage, error) {
	return s.QueryWorkspaceIndexContext(context.Background(), query, sortOrder, folderScope, onlyUnrated, trash)
}

func (s *Service) QueryWorkspaceIndexContext(ctx context.Context, query, sortOrder string, folderScope []string, onlyUnrated, trash bool) (*QueryPage, error) {
	if s.mgr == nil {
		return &QueryPage{}, nil
	}
	spec, err := ParseQuery(query)
	if err != nil {
		return nil, err
	}
	page, err := s.mgr.WorkspaceIndexContext(ctx, spec, sortOrder, folderScope, onlyUnrated, trash)
	return &page, err
}

func (s *Service) QueryWorkspaceCompactIndexContext(ctx context.Context, query, sortOrder string, folderScope []string, onlyUnrated, trash bool) (*CompactWorkspaceIndex, error) {
	if s.mgr == nil {
		return &CompactWorkspaceIndex{}, nil
	}
	spec, err := ParseQuery(query)
	if err != nil {
		return nil, err
	}
	return s.mgr.WorkspaceCompactIndexContext(ctx, spec, sortOrder, folderScope, onlyUnrated, trash)
}

func (s *Service) SearchQuickItems(query string, folderScope []string, trash bool, limit int) ([]Item, error) {
	if s.mgr == nil {
		return nil, nil
	}
	return s.mgr.SearchQuickItems(query, folderScope, trash, limit)
}

func (s *Service) GetWorkspaceItems(ids []string) ([]Item, error) {
	if s.mgr == nil {
		return []Item{}, nil
	}
	return s.mgr.WorkspaceItems(ids)
}

func (s *Service) GetWorkspaceCards(ids []string) ([]Item, error) {
	if s.mgr == nil {
		return []Item{}, nil
	}
	return s.mgr.workspaceItems(ids, true)
}

func (s *Service) GetWorkspaceStats(sortOrder string) (*WorkspaceStats, error) {
	if s.mgr == nil {
		return &WorkspaceStats{TopColors: []string{}}, nil
	}
	stats, err := s.mgr.WorkspaceStats(sortOrder)
	if err != nil {
		return nil, err
	}
	return &stats, nil
}

func (s *Service) GetFolderPreviews(folderGroups [][]string, sortOrder string) ([]FolderPreview, error) {
	if s.mgr == nil {
		return []FolderPreview{}, nil
	}
	return s.mgr.FolderPreviews(folderGroups, sortOrder)
}

func (s *Service) GetItem(id string) (*Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.GetItem(id)
}

func (s *Service) GetCanvasPositions(scopeKey string) (map[string]CanvasItemPosition, error) {
	if s.mgr == nil {
		return map[string]CanvasItemPosition{}, nil
	}
	return s.mgr.GetCanvasPositions(scopeKey)
}

func (s *Service) SaveCanvasPositions(scopeKey string, moves map[string]CanvasItemPosition) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.SaveCanvasPositions(scopeKey, moves)
}

func (s *Service) ClearCanvasPositions(scopeKey string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.ClearCanvasPositions(scopeKey)
}

func (s *Service) ShrinkDBMemory() {
	if s == nil {
		return
	}
	if root := s.root(); root != nil && root.pool != nil {
		root.pool.ShrinkMemory()
	}
	if s.mgr != nil {
		s.mgr.ShrinkDBMemory()
	}
}

func (s *Service) ImportFiles(sourcePaths []string) ([]Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	if len(sourcePaths) > 0 {
		s.emit("import-started", map[string]any{"total": len(sourcePaths)})
	}
	items, err := s.mgr.ImportFilesWithProgress(sourcePaths, func(current, total int, filename string) {
		s.emit("import-progress", map[string]any{
			"current":  current,
			"total":    total,
			"filename": filename,
		})
	})
	if err != nil {
		s.emit("import-error", err.Error())
	} else {
		s.emit("import-completed", map[string]any{"count": len(items), "items": items})
	}
	return items, err
}

func (s *Service) ImportFromBase64(filename string, base64Data string) (*Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.ImportFromBase64(filename, base64Data)
}

func (s *Service) ImportFromURL(rawURL string) (*Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.ImportFromURL(rawURL)
}

func (s *Service) ImportFromBase64WithOptions(filename string, base64Data string, opts ImportItemOptions) (*Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.ImportFromBase64WithOptions(filename, base64Data, opts)
}

func (s *Service) ImportFromBytesWithOptions(filename string, data []byte, opts ImportItemOptions) (*Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.ImportFromBytesWithOptions(filename, data, opts)
}

func (s *Service) ImportFromURLWithOptions(rawURL string, opts ImportItemOptions) (*Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.ImportFromURLWithOptions(rawURL, opts)
}

func (s *Service) DeleteItem(id string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.DeleteItem(id)
}

func (s *Service) RevealInFinder(id string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.RevealInFinder(id)
}

func (s *Service) StartDragItems(ids []string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.StartDragItems(ids)
}

func (s *Service) CopyItemsToClipboard(ids []string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.CopyItemsToClipboard(ids)
}

func (s *Service) LogDragTrace(phase string, detail string) error {
	LogDragTrace(phase, detail)
	return nil
}

func (s *Service) GetAssetServerPort() int {
	if s.mgr == nil {
		return 0
	}
	return s.mgr.GetAssetServerPort()
}

func (s *Service) GetAPIServerPort() int {
	if s.mgr == nil {
		return 0
	}
	return s.mgr.GetAssetServerPort()
}

func (s *Service) SelectDirectory() (string, error) {
	host := s.getHost()
	if host == nil {
		return "", ErrAppNotInitialized
	}
	return host.OpenDirectory("Choose a directory for the Library")
}

func (s *Service) SelectLibraryDialog() (string, error) {
	host := s.getHost()
	if host == nil {
		return "", ErrAppNotInitialized
	}
	return host.OpenDirectory("Choose an existing .library folder")
}

func (s *Service) GetRecentLibraries() []string {
	if s.mgr == nil || s.mgr.GetUserDataStore() == nil {
		return []string{}
	}
	return s.mgr.GetUserDataStore().GetRecentLibraries()
}

type LibraryRef struct {
	ID   string `json:"id"`
	Path string `json:"path"`
	Name string `json:"name,omitempty"`
	Icon string `json:"icon,omitempty"`
}

func (s *Service) RemoveRecentLibrary(path string) error {
	if s.mgr == nil || s.mgr.GetUserDataStore() == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.GetUserDataStore().RemoveRecentLibrary(path)
}

func (s *Service) GetRecentLibraryRefs() []LibraryRef {
	if s.mgr == nil || s.mgr.GetUserDataStore() == nil {
		return []LibraryRef{}
	}

	paths := s.mgr.GetUserDataStore().GetRecentLibraries()
	refs := make([]LibraryRef, 0, len(paths))
	for _, p := range paths {
		data, err := os.ReadFile(filepath.Join(p, "library.json"))
		if err != nil {
			continue
		}
		var meta struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Icon string `json:"icon"`
		}
		if err := json.Unmarshal(data, &meta); err != nil || meta.ID == "" {
			continue
		}
		refs = append(refs, LibraryRef{ID: meta.ID, Path: p, Name: meta.Name, Icon: meta.Icon})
	}
	return refs
}

func (s *Service) GetFolders() ([]Folder, error) {
	if s.mgr == nil {
		return []Folder{}, nil
	}
	return s.mgr.GetFolders()
}

func (s *Service) CreateFolder(name string, parentID string) (*Folder, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.CreateFolder(name, parentID)
}

func (s *Service) SetFolderOrder(parentID string, orderedIDs []string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.SetFolderOrder(parentID, orderedIDs)
}

func (s *Service) MoveFolder(folderID string, parentID string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.MoveFolder(folderID, parentID)
}

func (s *Service) RenameFolder(id string, name string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.RenameFolder(id, name)
}

func (s *Service) DeleteFolder(id string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.DeleteFolder(id)
}

func (s *Service) AddItemToFolder(itemID string, folderID string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.AddItemToFolder(itemID, folderID)
}

func (s *Service) RemoveItemFromFolder(itemID string, folderID string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.RemoveItemFromFolder(itemID, folderID)
}

func (s *Service) BatchRemoveItemsFromFolders(itemIDs []string, folderIDs []string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.BatchRemoveItemsFromFolders(itemIDs, folderIDs)
}

func (s *Service) SetItemFolders(itemID string, folderIDs []string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.SetItemFolders(itemID, folderIDs)
}

func (s *Service) PermanentDeleteItem(id string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.PermanentDeleteItem(id)
}

func (s *Service) MoveToTrash(id string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.MoveToTrash(id)
}

func (s *Service) BatchMoveToTrash(ids []string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.BatchMoveToTrash(ids)
}

func (s *Service) RestoreFromTrash(id string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.RestoreFromTrash(id)
}

func (s *Service) BatchRestoreFromTrash(ids []string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.BatchRestoreFromTrash(ids)
}

func (s *Service) EmptyTrash() error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.EmptyTrash()
}

func (s *Service) GetTrashItems(query string, sortOrder string) ([]Item, error) {
	if s.mgr == nil {
		return []Item{}, ErrCoreNotInitialized
	}
	return s.mgr.GetTrashItems(query, sortOrder)
}

func (s *Service) GetTrashCount() (int, error) {
	if s.mgr == nil {
		return 0, ErrCoreNotInitialized
	}
	return s.mgr.GetTrashCount()
}

func (s *Service) MoveItemToFolder(itemID string, fromFolderID string, toFolderID string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.MoveItemToFolder(itemID, fromFolderID, toFolderID)
}

func (s *Service) ImportFolderRecursively(dirPath string, parentFolderID string) (*Folder, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	s.emit("import-started", map[string]any{"total": 1})
	folder, err := s.mgr.ImportFolderRecursivelyWithProgress(dirPath, parentFolderID, func(current, total int, filename string) {
		s.emit("import-progress", map[string]any{
			"current":  current,
			"total":    total,
			"filename": filename,
		})
	})
	if err != nil {
		s.emit("import-error", err.Error())
	} else {
		s.emit("import-completed", map[string]any{"count": 1})
	}
	return folder, err
}

func (s *Service) ImportFoldersRecursively(dirPaths []string, parentFolderID string) ([]Folder, error) {
	if s.mgr == nil {
		return []Folder{}, ErrCoreNotInitialized
	}
	if len(dirPaths) > 0 {
		s.emit("import-started", map[string]any{"total": len(dirPaths)})
	}
	folders, err := s.mgr.ImportFoldersRecursivelyWithProgress(dirPaths, parentFolderID, func(current, total int, filename string) {
		s.emit("import-progress", map[string]any{
			"current":  current,
			"total":    total,
			"filename": filename,
		})
	})
	if err != nil {
		s.emit("import-error", err.Error())
	} else {
		s.emit("import-completed", map[string]any{"count": len(folders)})
	}
	return folders, err
}

func (s *Service) GetTags() ([]Tag, error) {
	if s.mgr == nil {
		return []Tag{}, ErrCoreNotInitialized
	}
	return s.mgr.GetTags()
}

func (s *Service) CreateTag(name string) (*Tag, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.CreateTag(name)
}

func (s *Service) DeleteTag(name string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.DeleteTag(name)
}

func (s *Service) AddTagToItem(itemID string, tag string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.AddTagToItem(itemID, tag)
}

func (s *Service) RemoveTagFromItem(itemID string, tag string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.RemoveTagFromItem(itemID, tag)
}

func (s *Service) SetItemTags(itemID string, tags []string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.SetItemTags(itemID, tags)
}

func (s *Service) ToggleFavorite(itemID string) (bool, error) {
	if s.mgr == nil {
		return false, ErrCoreNotInitialized
	}
	return s.mgr.ToggleFavorite(itemID)
}

func (s *Service) RenameItem(id string, newName string) (*Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.RenameItem(id, newName)
}

func (s *Service) OpenWithDefaultApp(id string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.OpenWithDefaultApp(id)
}

func (s *Service) SaveItemThumbnail(itemID string, base64Data string, videoWidth int, videoHeight int) (*Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.SaveItemThumbnail(itemID, base64Data, videoWidth, videoHeight)
}

func (s *Service) SaveItemThumbnailImage(itemID string, img image.Image, width, height int) (*Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.SaveItemThumbnailImage(itemID, img, width, height)
}

func (s *Service) UpdateItemDetails(id string, note string, rawURL string, rating int, prompt string) (*Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.UpdateItemDetails(id, note, rawURL, rating, prompt)
}

func (s *Service) GetItemVersions(itemID string) ([]ItemVersion, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.GetItemVersions(itemID)
}

func (s *Service) SaveNewItemFromBytes(data []byte, filename string, opts ImportItemOptions) (*Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.SaveNewItemFromBytes(data, filename, opts)
}

func (s *Service) ReplaceItemWithBackup(itemID string, newData []byte, opts ReplaceItemOptions) (*Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.ReplaceItemWithBackup(itemID, newData, opts)
}

func (s *Service) RestoreItemVersion(itemID string, versionID string) (*Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.RestoreItemVersion(itemID, versionID)
}

func (s *Service) DeleteItemVersion(itemID string, versionID string) (*Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.DeleteItemVersion(itemID, versionID)
}

func (s *Service) LinkVariants(parentID string, variantIDs []string) (*Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.LinkVariants(parentID, variantIDs)
}

func (s *Service) UnlinkVariant(parentID string, variantID string) (*Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.UnlinkVariant(parentID, variantID)
}

func (s *Service) SetPrimaryVariant(parentID string, newPrimaryID string) (*Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.SetPrimaryVariant(parentID, newPrimaryID)
}

func (s *Service) ReorderVariants(parentID string, orderedIDs []string) (*Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.ReorderVariants(parentID, orderedIDs)
}

func (s *Service) GetVariantGroup(itemID string) (*Item, []Item, error) {
	if s.mgr == nil {
		return nil, nil, ErrCoreNotInitialized
	}
	return s.mgr.GetVariantGroup(itemID)
}

func (s *Service) AddVariantFromFile(parentID string, sourcePath string) (*Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.AddVariantFromFile(parentID, sourcePath)
}

func (s *Service) SaveVariantFromBytes(parentID string, data []byte, filename string, opts ImportItemOptions) (*Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.SaveVariantFromBytes(parentID, data, filename, opts)
}

func (s *Service) OpenExternalURL(rawURL string) error {
	return OpenExternalURL(rawURL)
}

func (s *Service) ListInstalledPlugins() ([]InstalledPlugin, error) {
	if s.mgr == nil || s.mgr.GetPluginManager() == nil {
		return []InstalledPlugin{}, nil
	}
	return s.mgr.GetPluginManager().ListInstalledPlugins()
}

func (s *Service) ScanLocalPlugins() ([]InstalledPlugin, error) {
	if s.mgr == nil || s.mgr.GetPluginManager() == nil {
		return []InstalledPlugin{}, nil
	}
	return s.mgr.GetPluginManager().ScanLocalPlugins()
}

func (s *Service) GetPendingPluginInstall() *PluginInstallRequest {
	if s.mgr == nil || s.mgr.GetPluginManager() == nil {
		return nil
	}
	return s.mgr.GetPluginManager().GetPendingInstall()
}

func (s *Service) ClearPendingPluginInstall() error {
	if s.mgr == nil || s.mgr.GetPluginManager() == nil {
		return nil
	}
	s.mgr.GetPluginManager().ClearPendingInstall()
	return nil
}

func (s *Service) InstallPluginFromURL(pluginURL string) (*InstalledPlugin, error) {
	if s.mgr == nil || s.mgr.GetPluginManager() == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.GetPluginManager().InstallPluginFromURL(pluginURL)
}

func (s *Service) InstallPlugin(manifestURL string) (*InstalledPlugin, error) {
	return s.InstallPluginFromURL(manifestURL)
}

func (s *Service) InstallPluginFromDir(dir string) (*InstalledPlugin, error) {
	if s.mgr == nil || s.mgr.GetPluginManager() == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.GetPluginManager().InstallPluginFromDir(dir)
}

func (s *Service) UninstallPlugin(id string) error {
	if s.mgr == nil || s.mgr.GetPluginManager() == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.GetPluginManager().UninstallPlugin(id)
}

func (s *Service) SetPluginEnabled(id string, enabled bool) error {
	if s.mgr == nil || s.mgr.GetPluginManager() == nil {
		return ErrCoreNotInitialized
	}
	return s.mgr.GetPluginManager().SetPluginEnabled(id, enabled)
}

func (s *Service) CheckPluginUpdates() ([]PluginUpdateInfo, error) {
	if s.mgr == nil || s.mgr.GetPluginManager() == nil {
		return []PluginUpdateInfo{}, nil
	}
	return s.mgr.GetPluginManager().CheckPluginUpdates()
}

func (s *Service) UpgradePlugin(id string) (*InstalledPlugin, error) {
	if s.mgr == nil || s.mgr.GetPluginManager() == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.GetPluginManager().UpgradePlugin(id)
}

const defaultMarketplaceURL = "https://bowerbird-marketplace.owocc.workers.dev"

func marketplaceBaseURL() string {
	targetURL := strings.TrimSpace(os.Getenv("BOWERBIRD_MARKETPLACE_URL"))
	if targetURL == "" {
		targetURL = defaultMarketplaceURL
	}
	return strings.TrimRight(targetURL, "/")
}

func (s *Service) OpenMarketplace() error {
	return OpenExternalURL(marketplaceBaseURL())
}

func (s *Service) OpenPluginMarketplace(id string) error {
	base := marketplaceBaseURL()
	id = strings.TrimSpace(id)
	if id == "" {
		return OpenExternalURL(base)
	}
	return OpenExternalURL(base + "/plugins/" + url.PathEscape(id))
}

func (s *Service) GetUserDataDir() string {
	return UserDataDir()
}

func (s *Service) GetPluginsDir() string {
	if s.mgr != nil && s.mgr.GetPluginManager() != nil {
		return s.mgr.GetPluginManager().GetBaseDir()
	}
	return filepath.Join(UserDataDir(), "plugins")
}

func (s *Service) OpenFolder(targetPath string) error {
	trimmed := strings.TrimSpace(targetPath)
	if trimmed == "" {
		return errors.New("path cannot be empty")
	}
	_ = os.MkdirAll(trimmed, 0755)
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", trimmed).Start()
	case "windows":
		return exec.Command("explorer.exe", trimmed).Start()
	default:
		return exec.Command("xdg-open", trimmed).Start()
	}
}

func (s *Service) OpenUserDataFolder() error {
	return s.OpenFolder(s.GetUserDataDir())
}

func (s *Service) OpenPluginsFolder() error {
	return s.OpenFolder(s.GetPluginsDir())
}

func (s *Service) GetNetworkSettings() NetworkSettings {
	if s.mgr == nil {
		return NetworkSettings{ProxyMode: ProxyModeSystem}
	}
	return s.mgr.GetNetworkSettings()
}

func (s *Service) SetNetworkSettings(settings NetworkSettings) error {
	mode := strings.ToLower(strings.TrimSpace(settings.ProxyMode))
	if mode == "" {
		mode = ProxyModeSystem
	}
	if !IsValidProxyMode(mode) {
		return fmt.Errorf("invalid proxy mode: %s", settings.ProxyMode)
	}
	settings.ProxyMode = mode

	if mode == ProxyModeCustom {
		norm, err := NormalizeProxyURL(settings.CustomProxy)
		if err != nil {
			return err
		}
		settings.CustomProxy = norm
	}

	if s.mgr != nil {
		if err := s.mgr.SetNetworkSettings(settings); err != nil {
			return err
		}
	}

	RecordLog("info", "network", fmt.Sprintf("Network settings updated: mode=%s, customProxy=%s", settings.ProxyMode, settings.CustomProxy), "", 0)

	s.emit(NetworkSettingsChangedEvent, settings)
	return nil
}

func (s *Service) GetShortcutSettings() ShortcutSettings {
	if s.mgr == nil {
		return DefaultShortcutSettings()
	}
	return s.mgr.GetShortcutSettings()
}

func (s *Service) SetShortcutSettings(settings ShortcutSettings) error {
	norm := NormalizeShortcutSettings(settings)
	if err := ValidateShortcutSettings(norm); err != nil {
		return err
	}
	if s.mgr != nil {
		if err := s.mgr.SetShortcutSettings(norm); err != nil {
			return err
		}
	}
	s.emit(ShortcutsChangedEvent, norm)
	return nil
}

func (s *Service) GetScreenshotSettings() ScreenshotSettings {
	if s.mgr == nil {
		return DefaultScreenshotSettings()
	}
	return s.mgr.GetScreenshotSettings()
}

func (s *Service) SetScreenshotSettings(settings ScreenshotSettings) error {
	norm := NormalizeScreenshotSettings(settings)
	if s.mgr != nil {
		if err := s.mgr.SetScreenshotSettings(norm); err != nil {
			return err
		}
	}
	s.emit(ScreenshotSettingsChangedEvent, norm)
	return nil
}

func (s *Service) TestNetworkConnection(targetURL string) (*NetworkTestResult, error) {
	settings := s.GetNetworkSettings()
	result := TestNetworkConnectivity(settings, targetURL, 10*time.Second)
	return &result, nil
}

func (s *Service) GetMobileServerStatus() (*MobileServerStatus, error) {
	if s.mgr == nil || s.mgr.GetMobileServer() == nil {
		return &MobileServerStatus{Enabled: false, Running: false}, nil
	}
	status := s.mgr.GetMobileServer().GetStatus()
	return &status, nil
}

func (s *Service) SetMobileServerEnabled(enabled bool) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	ms := s.mgr.userData.GetMobileSettings()
	ms.Enabled = enabled
	if err := s.mgr.userData.SetMobileSettings(ms); err != nil {
		return err
	}

	server := s.mgr.GetMobileServer()
	if server != nil {
		if enabled && !server.IsRunning() {
			return server.Start()
		} else if !enabled && server.IsRunning() {
			return server.Stop()
		}
	}
	return nil
}

func (s *Service) SetMobileServerPort(port int) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	if port < 1 || port > 65535 {
		return fmt.Errorf("invalid mobile server port %d", port)
	}
	ms := s.mgr.userData.GetMobileSettings()
	if ms.Port == port {
		return nil
	}
	oldPort := ms.Port
	ms.Port = port
	if err := s.mgr.userData.SetMobileSettings(ms); err != nil {
		return err
	}

	server := s.mgr.GetMobileServer()
	if server == nil || !server.IsRunning() {
		return nil
	}
	if err := server.Stop(); err != nil {
		return err
	}
	if err := server.Start(); err != nil || server.GetPort() != port {
		_ = server.Stop()
		ms.Port = oldPort
		_ = s.mgr.userData.SetMobileSettings(ms)
		_ = server.Start()
		if err != nil {
			return err
		}
		return fmt.Errorf("mobile server port %d is unavailable", port)
	}
	return nil
}

func (s *Service) RegenerateMobilePairingCode() (string, error) {
	if s.mgr == nil || s.mgr.GetMobileServer() == nil {
		return "", ErrCoreNotInitialized
	}
	return s.mgr.GetMobileServer().RegeneratePairingCode(), nil
}

func (s *Service) GetMobilePairingCode() (string, error) {
	if s.mgr == nil || s.mgr.GetMobileServer() == nil {
		return "", ErrCoreNotInitialized
	}
	return s.mgr.GetMobileServer().GetPairingCode(), nil
}

func (s *Service) GetMobilePairingURL() (string, error) {
	if s.mgr == nil || s.mgr.GetMobileServer() == nil {
		return "", ErrCoreNotInitialized
	}
	return s.mgr.GetMobileServer().GetPairingURL(), nil
}

func (s *Service) SetMobileAllowedNetworks(networks []string) error {
	if s.mgr == nil {
		return ErrCoreNotInitialized
	}
	ms := s.mgr.userData.GetMobileSettings()
	ms.AllowedNetworks = normalizeAllowedNetworks(networks)
	if err := s.mgr.userData.SetMobileSettings(ms); err != nil {
		return err
	}
	if server := s.mgr.GetMobileServer(); server != nil && server.IsRunning() {
		server.RestartMDNS()
	}
	return nil
}

func (s *Service) ListMobileDevices() ([]MobileDeviceInfo, error) {
	if s.mgr == nil || s.mgr.GetMobileServer() == nil {
		return []MobileDeviceInfo{}, nil
	}
	return s.mgr.GetMobileServer().listDevices(), nil
}

func (s *Service) CreateMobileAPIToken(name string) (*CreatedMobileToken, error) {
	if s.mgr == nil || s.mgr.userData == nil {
		return nil, ErrCoreNotInitialized
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "API Token"
	}
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, err
	}
	token := hex.EncodeToString(tokenBytes)
	now := time.Now().Unix()
	entry := MobileTokenEntry{
		DeviceName: name,
		Token:      token,
		Source:     MobileTokenSourceAPI,
		CreatedAt:  now,
		LastUsedAt: now,
	}
	if err := s.mgr.userData.AddMobileToken(entry); err != nil {
		return nil, err
	}
	stored := s.mgr.userData.ListMobileTokens()
	id := ""
	for _, t := range stored {
		if t.Token == token {
			id = t.ID
			break
		}
	}
	RecordLog("info", "mobile", fmt.Sprintf("Created API token %s", name), "", 0)
	return &CreatedMobileToken{
		ID:        id,
		Name:      name,
		Source:    MobileTokenSourceAPI,
		Token:     token,
		CreatedAt: now,
	}, nil
}

func (s *Service) RevokeMobileDevice(id string) error {
	if s.mgr == nil || s.mgr.userData == nil {
		return ErrCoreNotInitialized
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("device id is required")
	}
	entry, ok := s.mgr.userData.GetMobileTokenByID(id)
	if !ok {
		for _, t := range s.mgr.userData.ListMobileTokens() {
			if t.Token == id {
				entry = t
				ok = true
				break
			}
		}
	}
	if !ok {
		return fmt.Errorf("device not found")
	}
	if err := s.mgr.userData.RemoveMobileToken(entry.Token); err != nil {
		return err
	}
	if server := s.mgr.GetMobileServer(); server != nil {
		server.closeClientsWithToken(entry.Token)
	}
	RecordLog("info", "mobile", fmt.Sprintf("Revoked token %s", entry.DeviceName), "", 0)
	return nil
}

func (s *Service) IsMobileShareNotifyEnabled() bool {
	if s.mgr == nil || s.mgr.userData == nil {
		return true
	}
	return !s.mgr.userData.GetMobileSettings().ShareNotifyDisabled
}

func (s *Service) SetMobileShareNotifyEnabled(enabled bool) error {
	if s.mgr == nil || s.mgr.userData == nil {
		return ErrCoreNotInitialized
	}
	ms := s.mgr.userData.GetMobileSettings()
	ms.ShareNotifyDisabled = !enabled
	return s.mgr.userData.SetMobileSettings(ms)
}

func (s *Service) SetMobileURLImporter(fn func(rawURL, folderID string) ([]Item, error)) {
	if s.mgr == nil {
		return
	}
	if server := s.mgr.GetMobileServer(); server != nil {
		server.SetURLImporter(fn)
	}
}

func (s *Service) GetMCPSettings() MCPSettings {
	root := s.root()
	if root == nil || root.userData == nil {
		return mcpserver.DefaultSettings()
	}
	return root.userData.GetMCPSettings()
}

func (s *Service) SetMCPSettings(settings MCPSettings) error {
	root := s.root()
	if root == nil || root.userData == nil {
		return ErrCoreNotInitialized
	}
	norm := mcpserver.NormalizeSettings(settings)
	if err := root.userData.SetMCPSettings(norm); err != nil {
		return err
	}
	var syncErr error
	if root.assetServer != nil {
		syncErr = root.assetServer.SyncMCPListener(norm)
	}
	s.emit(MCPSettingsChangedEvent, norm)
	return syncErr
}

func (s *Service) SetMCPPort(port int) error {
	root := s.root()
	if root == nil || root.userData == nil {
		return ErrCoreNotInitialized
	}
	if port < 1 || port > 65535 {
		return fmt.Errorf("invalid MCP server port %d", port)
	}
	settings := root.userData.GetMCPSettings()
	oldPort := settings.Port
	if oldPort == port {
		if settings.Enabled && root.assetServer != nil {
			if err := root.assetServer.SyncMCPListener(settings); err != nil {
				return fmt.Errorf("MCP server port %d is unavailable: %w", port, err)
			}
			s.emit(MCPSettingsChangedEvent, settings)
		}
		return nil
	}
	settings.Port = port
	if err := root.userData.SetMCPSettings(settings); err != nil {
		return err
	}
	if settings.Enabled && root.assetServer != nil {
		if err := root.assetServer.SyncMCPListener(settings); err != nil {
			settings.Port = oldPort
			_ = root.userData.SetMCPSettings(settings)
			_ = root.assetServer.SyncMCPListener(settings)
			s.emit(MCPSettingsChangedEvent, settings)
			return fmt.Errorf("MCP server port %d is unavailable: %w", port, err)
		}
	}
	s.emit(MCPSettingsChangedEvent, settings)
	return nil
}

func (s *Service) InspectMCPPort(port int) MCPPortConflictInfo {
	if port <= 0 {
		port = s.GetMCPStatus().Port
	}
	if port < 1 || port > 65535 {
		port = mcpserver.DefaultMCPPort
	}
	if root := s.root(); root != nil && root.assetServer != nil {
		listenPort, running, _ := root.assetServer.GetMCPListenerStatus()
		if running && listenPort == port {
			return MCPPortConflictInfo{
				Port:      port,
				Available: true,
			}
		}
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err == nil {
		_ = ln.Close()
		return MCPPortConflictInfo{
			Port:      port,
			Available: true,
		}
	}
	return MCPPortConflictInfo{
		Port:          port,
		Available:     false,
		Error:         err.Error(),
		Occupant:      inspectPortOccupant(port),
		SuggestedPort: SuggestAvailableMCPPort(port),
	}
}

func (s *Service) GetMCPStatus() MCPStatus {
	settings := s.GetMCPSettings()
	var (
		listenPort int
		running    bool
		listenErr  string
	)
	if root := s.root(); root != nil && root.assetServer != nil {
		listenPort, running, listenErr = root.assetServer.GetMCPListenerStatus()
	}
	port := listenPort
	if port <= 0 {
		port = settings.Port
	}
	if port <= 0 {
		port = mcpserver.DefaultMCPPort
	}
	return MCPStatus{
		Enabled:      settings.Enabled,
		AllowWrite:   settings.AllowWrite,
		AllowTrash:   settings.AllowTrash,
		Running:      settings.Enabled && running,
		Error:        listenErr,
		RequireToken: settings.RequireToken,
		HasToken:     strings.TrimSpace(settings.Token) != "",
		Token:        settings.Token,
		Port:         port,
		EndpointURL:  fmt.Sprintf("http://127.0.0.1:%d/mcp", port),
		SkillPath:    BundledSkillPath(),
		SkillURI:     skills.DefaultSkillURI,
	}
}

func (s *Service) GetMCPActivity() mcpserver.ActivitySnapshot {
	if root := s.root(); root != nil && root.assetServer != nil {
		return root.assetServer.GetMCPActivity()
	}
	return mcpserver.ActivitySnapshot{}
}

func (s *Service) MCPServer() *mcpserver.Server {
	if root := s.root(); root != nil && root.assetServer != nil {
		return root.assetServer.MCPServer()
	}
	return nil
}

func (s *Service) GenerateMCPToken() (string, error) {
	root := s.root()
	if root == nil || root.userData == nil {
		return "", ErrCoreNotInitialized
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	token := "bb_mcp_" + hex.EncodeToString(buf)
	settings := root.userData.GetMCPSettings()
	settings.Token = token
	settings.RequireToken = true
	if err := root.userData.SetMCPSettings(settings); err != nil {
		return "", err
	}
	s.emit(MCPSettingsChangedEvent, settings)
	return token, nil
}

func (s *Service) ClearMCPToken() error {
	root := s.root()
	if root == nil || root.userData == nil {
		return ErrCoreNotInitialized
	}
	settings := root.userData.GetMCPSettings()
	settings.Token = ""
	settings.RequireToken = false
	if err := root.userData.SetMCPSettings(settings); err != nil {
		return err
	}
	s.emit(MCPSettingsChangedEvent, settings)
	return nil
}

func (s *Service) GetBundledSkillPath() string {
	path, err := SyncBundledSkill()
	if err != nil {
		return BundledSkillPath()
	}
	return path
}

func (s *Service) GetBundledSkillMarkdown() string {
	return BundledSkillMarkdown()
}

func (s *Service) GetSkillReferences() []skills.SkillReference {
	return GetSkillReferences()
}

func (s *Service) SyncPluginSkills(refs []skills.SkillReference) error {
	return SyncPluginSkills(refs)
}

func (s *Service) ListSkillInstallTargets() []SkillInstallTarget {
	return ListSkillInstallTargets()
}

func (s *Service) InstallSkillToTarget(targetID string) (string, error) {
	return InstallSkillToTarget(targetID)
}

func (s *Service) OpenSkillsFolder() error {
	_, _ = SyncBundledSkill()
	return s.OpenFolder(BundledSkillDir())
}

func (s *Service) GetCrossLibrarySettings() CrossLibrarySettings {
	root := s.root()
	if root == nil || root.userData == nil {
		return DefaultCrossLibrarySettings()
	}
	return root.userData.GetCrossLibrarySettings()
}

func (s *Service) SetCrossLibrarySettings(settings CrossLibrarySettings) error {
	root := s.root()
	if root == nil || root.userData == nil {
		return ErrCoreNotInitialized
	}
	return root.userData.SetCrossLibrarySettings(settings)
}

func (s *Service) GetLibraryRegistry() map[string]LibraryRegistryEntry {
	root := s.root()
	if root == nil || root.userData == nil {
		return map[string]LibraryRegistryEntry{}
	}
	return root.userData.GetLibraryRegistry()
}

func (s *Service) TransferItemsBetweenLibraries(req CrossLibraryTransferRequest) (*CrossLibraryTransferResult, error) {
	mgr := s.mgr
	if mgr == nil {
		mgr = s.root()
	}
	if mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return mgr.TransferItemsBetweenLibraries(req)
}

func (s *Service) MaterializeLinkedItem(id string) (*Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.MaterializeLinkedItem(id)
}

func (s *Service) SetItemLinkSyncMode(id string, mode string) (*Item, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.SetItemLinkSyncMode(id, mode)
}

func (s *Service) BatchMaterializeLinkedItems(ids []string) (int, error) {
	if s.mgr == nil {
		return 0, ErrCoreNotInitialized
	}
	return s.mgr.BatchMaterializeLinkedItems(ids)
}

func (s *Service) BatchSetItemLinkSyncMode(ids []string, mode string) (int, error) {
	if s.mgr == nil {
		return 0, ErrCoreNotInitialized
	}
	return s.mgr.BatchSetItemLinkSyncMode(ids, mode)
}

func (s *Service) ScanCrossLibraryLinks() (*CrossLibraryLinkScanResult, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.ScanCrossLibraryLinks()
}

func (s *Service) RepairCrossLibraryLinks(itemIDs []string, fallbackLibraryPaths []string) (*CrossLibraryLinkRepairResult, error) {
	if s.mgr == nil {
		return nil, ErrCoreNotInitialized
	}
	return s.mgr.RepairCrossLibraryLinks(itemIDs, fallbackLibraryPaths)
}

func (s *Service) RemoveBrokenLibraryLinks(itemIDs []string) (int, error) {
	if s.mgr == nil {
		return 0, ErrCoreNotInitialized
	}
	return s.mgr.RemoveBrokenLibraryLinks(itemIDs)
}
