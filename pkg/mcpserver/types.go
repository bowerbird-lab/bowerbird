package mcpserver

import (
	"context"
	"errors"
)

const (
	Version             = "2.0.0"
	DefaultMCPPort      = 41596
	MaxImageBytes       = 8 * 1024 * 1024
	MaxImportBytes      = 50 * 1024 * 1024
	DefaultPageLimit    = 50
	MaxPageLimit        = 200
	MaxRandomItems      = 20
	MaxBatchItemFetch   = 100
	MaxBatchImageFetch  = 10
	MaxBatchImportItems = 50
	MaxBatchUpdateItems = 200
)

var (
	ErrReadOnly          = errors.New("MCP write operations are disabled; enable write mode in Bowerbird Settings -> MCP")
	ErrTrashDisabled     = errors.New("MCP delete/trash operations are disabled by default; enable Move to Trash / Delete permission in Bowerbird Settings -> MCP")
	ErrNoActiveLibrary   = errors.New("no active library is open in Bowerbird")
	ErrLibraryNotFound   = errors.New("requested library was not found")
	ErrLibraryMismatch   = errors.New("item reference library does not match library parameter")
	ErrItemNotFound      = errors.New("item not found")
	ErrFolderNotFound    = errors.New("folder not found")
	ErrWindowNotFound            = errors.New("requested window was not found")
	ErrWorkspaceInactive         = errors.New("no active desktop workspace window is available")
	ErrCanvasViewportUnavailable = errors.New("canvas viewport is unavailable; open the canvas in a desktop window or use target=all, node, nodes, or region")
	ErrCanvasSelectionEmpty      = errors.New("no nodes are currently selected on the active canvas")
	ErrCanvasEmpty               = errors.New("canvas has no nodes or strokes to render")
)

type Settings struct {
	Enabled      bool   `json:"enabled"`
	AllowWrite   bool   `json:"allowWrite"`
	AllowTrash   bool   `json:"allowTrash"`
	Port         int    `json:"port,omitempty"`
	RequireToken bool   `json:"requireToken"`
	Token        string `json:"token,omitempty"`
}

func DefaultSettings() Settings {
	return Settings{
		Enabled:      true,
		AllowWrite:   true,
		AllowTrash:   false,
		Port:         DefaultMCPPort,
		RequireToken: false,
	}
}

func NormalizeSettings(s Settings) Settings {
	if s.Port < 1 || s.Port > 65535 {
		s.Port = DefaultMCPPort
	}
	return s
}

type LibraryInfo struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Path       string   `json:"path"`
	Icon       string   `json:"icon,omitempty"`
	ItemCount  int64    `json:"itemCount"`
	IsActive   bool     `json:"isActive"`
	WindowKeys []string `json:"windowKeys,omitempty"`
}

type FolderInfo struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	ParentID  string       `json:"parentId,omitempty"`
	SortOrder int          `json:"sortOrder"`
	ItemCount int          `json:"itemCount"`
	Children  []FolderInfo `json:"children,omitempty"`
}

type TagInfo struct {
	Name      string `json:"name"`
	CreatedAt int64  `json:"createdAt"`
	ItemCount int    `json:"itemCount"`
}

type ImageMeta struct {
	ColorModel  string `json:"colorModel,omitempty"`
	ColorSpace  string `json:"colorSpace,omitempty"`
	HasAlpha    bool   `json:"hasAlpha,omitempty"`
	AspectRatio string `json:"aspectRatio,omitempty"`
	Orientation string `json:"orientation,omitempty"`
	BitDepth    int    `json:"bitDepth,omitempty"`
	Animated    bool   `json:"animated,omitempty"`
	ExifMake    string `json:"exifMake,omitempty"`
	ExifModel   string `json:"exifModel,omitempty"`
	ExifDate    string `json:"exifDate,omitempty"`
	Megapixels  string `json:"megapixels,omitempty"`
}

type ItemVersion struct {
	ID        string `json:"id"`
	Filename  string `json:"filename"`
	Extension string `json:"extension"`
	MimeType  string `json:"mimeType,omitempty"`
	Size      int64  `json:"size"`
	Width     int    `json:"width,omitempty"`
	Height    int    `json:"height,omitempty"`
	CreatedAt int64  `json:"createdAt"`
	Note      string `json:"note,omitempty"`
	Prompt    string `json:"prompt,omitempty"`
	Source    string `json:"source,omitempty"`
}

type ItemSummary struct {
	ID            string   `json:"id"`
	LibraryID     string   `json:"libraryId,omitempty"`
	QualifiedID   string   `json:"qualifiedId,omitempty"`
	Name          string   `json:"name"`
	Filename      string   `json:"filename"`
	Extension     string   `json:"extension"`
	MimeType      string   `json:"mimeType"`
	Width         int      `json:"width"`
	Height        int      `json:"height"`
	Size          int64    `json:"size"`
	DominantColor string   `json:"dominantColor,omitempty"`
	Rating        int      `json:"rating,omitempty"`
	Note          string   `json:"note,omitempty"`
	URL           string   `json:"url,omitempty"`
	Prompt        string   `json:"prompt,omitempty"`
	Tags          []string `json:"tags"`
	Folders       []string `json:"folders"`
	VariantCount      int      `json:"variantCount,omitempty"`
	VariantOf         string   `json:"variantOf,omitempty"`
	InTrash           bool     `json:"inTrash,omitempty"`
	IsLinked          bool     `json:"isLinked,omitempty"`
	LinkType          string   `json:"linkType,omitempty"`
	SourceLibraryID   string   `json:"sourceLibraryId,omitempty"`
	SourceLibraryName string   `json:"sourceLibraryName,omitempty"`
	SourceItemID      string   `json:"sourceItemId,omitempty"`
	LinkSyncMode      string   `json:"linkSyncMode,omitempty"`
	LinkStatus        string   `json:"linkStatus,omitempty"`
	CreatedAt         int64    `json:"createdAt"`
	ImportedAt        int64    `json:"importedAt"`
	UpdatedAt         int64    `json:"updatedAt,omitempty"`
}

type ItemDetail struct {
	ID                string        `json:"id"`
	LibraryID         string        `json:"libraryId,omitempty"`
	QualifiedID       string        `json:"qualifiedId,omitempty"`
	Hex               string        `json:"hex,omitempty"`
	Name              string        `json:"name"`
	Filename          string        `json:"filename"`
	Extension         string        `json:"extension"`
	MimeType          string        `json:"mimeType"`
	Width             int           `json:"width"`
	Height            int           `json:"height"`
	Size              int64         `json:"size"`
	HasThumbnail      bool          `json:"hasThumbnail"`
	DominantColor     string        `json:"dominantColor,omitempty"`
	Palette           []string      `json:"palette,omitempty"`
	Meta              *ImageMeta    `json:"meta,omitempty"`
	Rating            int           `json:"rating,omitempty"`
	Note              string        `json:"note,omitempty"`
	URL               string        `json:"url,omitempty"`
	Prompt            string        `json:"prompt,omitempty"`
	Tags              []string      `json:"tags"`
	Folders           []string      `json:"folders"`
	Versions          []ItemVersion `json:"versions,omitempty"`
	Variants          []string      `json:"variants,omitempty"`
	VariantOf         string        `json:"variantOf,omitempty"`
	InTrash           bool          `json:"inTrash,omitempty"`
	TrashedAt         int64         `json:"trashedAt,omitempty"`
	IsLinked          bool          `json:"isLinked,omitempty"`
	LinkType          string        `json:"linkType,omitempty"`
	SourceLibraryID   string        `json:"sourceLibraryId,omitempty"`
	SourceLibraryName string        `json:"sourceLibraryName,omitempty"`
	SourceItemID      string        `json:"sourceItemId,omitempty"`
	LinkSyncMode      string        `json:"linkSyncMode,omitempty"`
	LinkStatus        string        `json:"linkStatus,omitempty"`
	CreatedAt         int64         `json:"createdAt"`
	ImportedAt        int64         `json:"importedAt"`
	UpdatedAt         int64         `json:"updatedAt,omitempty"`
	FilePath          string        `json:"filePath,omitempty"`
}

type LibraryStats struct {
	Library            *LibraryInfo `json:"library,omitempty"`
	Total              int          `json:"total"`
	UntaggedCount      int          `json:"untaggedCount"`
	UncategorizedCount int          `json:"uncategorizedCount"`
	TrashCount         int          `json:"trashCount"`
	TotalSize          int64        `json:"totalSize"`
	TopColors          []string     `json:"topColors"`
}

type SearchParams struct {
	Library           string
	Query             string
	Text              string
	Tags              []string
	FolderID          string
	IncludeSubfolders bool
	Types             []string
	Color             string
	Orientation       string
	Size              string
	Rating            *int
	Unrated           bool
	Untagged          bool
	Uncategorized     bool
	Has               []string
	No                []string
	InTrash           bool
	Sort              string
	Offset            int
	Limit             int
}

type SearchResult struct {
	Total     int           `json:"total"`
	TotalSize int64         `json:"totalSize"`
	Offset    int           `json:"offset"`
	Limit     int           `json:"limit"`
	Items     []ItemSummary `json:"items"`
}

type RandomItemsParams struct {
	Library           string
	Count             int
	Query             string
	Text              string
	Tags              []string
	FolderID          string
	IncludeSubfolders bool
	Types             []string
	Color             string
	Orientation       string
	Size              string
	Rating            *int
	Unrated           bool
	Untagged          bool
	Uncategorized     bool
	Has               []string
	No                []string
	InTrash           bool
	ExcludeIDs        []string
}

type RandomItemsResult struct {
	LibraryID       string       `json:"libraryId,omitempty"`
	TotalCandidates int          `json:"totalCandidates"`
	Items           []ItemDetail `json:"items"`
}

type ItemImage struct {
	Data     []byte
	MimeType string
	Kind     string
	Width    int
	Height   int
	Filename string
}

type ItemImageEntry struct {
	ItemID string
	Image  *ItemImage
	Error  string
}

type VariantGroupEntry struct {
	ItemID string        `json:"itemId"`
	Group  *VariantGroup `json:"group,omitempty"`
	Error  string        `json:"error,omitempty"`
}

type TagBatchItemResult struct {
	Name  string   `json:"name"`
	OK    bool     `json:"ok"`
	Tag   *TagInfo `json:"tag,omitempty"`
	Error string   `json:"error,omitempty"`
}

type TagBatchResult struct {
	Total   int                  `json:"total"`
	Success int                  `json:"success"`
	Failed  int                  `json:"failed"`
	Results []TagBatchItemResult `json:"results"`
}

type CreateFolderSpec struct {
	Name     string
	ParentID string
}

type UpdateFolderSpec struct {
	FolderID    string
	Name        *string
	ParentID    *string
	HasParentID bool
}

type FolderBatchItemResult struct {
	Index    int         `json:"index"`
	FolderID string      `json:"folderId,omitempty"`
	Name     string      `json:"name,omitempty"`
	OK       bool        `json:"ok"`
	Folder   *FolderInfo `json:"folder,omitempty"`
	Error    string      `json:"error,omitempty"`
}

type FolderBatchResult struct {
	Total   int                     `json:"total"`
	Success int                     `json:"success"`
	Failed  int                     `json:"failed"`
	Results []FolderBatchItemResult `json:"results"`
}

type VariantOperation struct {
	Action       string
	ParentID     string
	ItemID       string
	CoverID      string
	NewPrimaryID string
	ItemIDs      []string
	VariantIDs   []string
	OrderedIDs   []string
	Replace      bool
}

type VariantOperationResult struct {
	Index  int           `json:"index"`
	Action string        `json:"action"`
	OK     bool          `json:"ok"`
	Group  *VariantGroup `json:"group,omitempty"`
	Item   *ItemDetail   `json:"item,omitempty"`
	Error  string        `json:"error,omitempty"`
}

type BatchVariantResult struct {
	Total   int                      `json:"total"`
	Success int                      `json:"success"`
	Failed  int                      `json:"failed"`
	Results []VariantOperationResult `json:"results"`
}

type CrossLibraryTransferParams struct {
	SourceLibrary      string
	TargetLibrary      string
	ItemIDs            []string
	Action             string
	TargetFolderID     string
	LinkSyncMode       string
	MoveSourceBehavior string
}

type CrossLibraryTransferItemResult struct {
	SourceItemID string `json:"sourceItemId"`
	TargetItemID string `json:"targetItemId,omitempty"`
	Skipped      bool   `json:"skipped,omitempty"`
	Error        string `json:"error,omitempty"`
}

type CrossLibraryTransferResult struct {
	Action      string                           `json:"action"`
	Transferred int                              `json:"transferred"`
	Skipped     int                              `json:"skipped"`
	Failed      int                              `json:"failed"`
	Items       []CrossLibraryTransferItemResult `json:"items"`
}

type ManageLibraryLinksParams struct {
	Library              string
	Action               string
	ItemIDs              []string
	FallbackLibraryPaths []string
	SyncMode             string
}

type LibraryLinkIssue struct {
	ItemID            string `json:"itemId"`
	ItemName          string `json:"itemName"`
	SourceLibraryID   string `json:"sourceLibraryId"`
	SourceLibraryName string `json:"sourceLibraryName,omitempty"`
	SourceItemID      string `json:"sourceItemId"`
	Status            string `json:"status"`
	Repaired          bool   `json:"repaired,omitempty"`
	Detail            string `json:"detail,omitempty"`
}

type ManageLibraryLinksResult struct {
	Action     string             `json:"action"`
	TotalLinks int                `json:"totalLinks,omitempty"`
	Healthy    int                `json:"healthy,omitempty"`
	Broken     int                `json:"broken,omitempty"`
	Updated    int                `json:"updated,omitempty"`
	Repaired   int                `json:"repaired,omitempty"`
	Unresolved int                `json:"unresolved,omitempty"`
	Removed    int                `json:"removed,omitempty"`
	Issues     []LibraryLinkIssue `json:"issues,omitempty"`
}

type MetadataPatch struct {
	Note     *string
	URL      *string
	Rating   *int
	Prompt   *string
	Favorite *bool
}

type ImportItemParams struct {
	Library   string
	FilePath  string
	URL       string
	Base64    string
	Filename  string
	Name      string
	Note      string
	SourceURL string
	Prompt    string
	Rating    int
	Favorite  bool
	Tags      []string
	FolderIDs []string
	Headers   map[string]string
	ParentID  string
}

type BatchImportDefaults struct {
	Library   string
	Note      string
	SourceURL string
	Prompt    string
	Rating    int
	Favorite  bool
	Tags      []string
	FolderIDs []string
	ParentID  string
}

type BatchImportParams struct {
	Defaults          BatchImportDefaults
	Items             []ImportItemParams
	GroupAsCollection bool
}

type BatchImportItemResult struct {
	Index int         `json:"index"`
	OK    bool        `json:"ok"`
	Item  *ItemDetail `json:"item,omitempty"`
	Error string      `json:"error,omitempty"`
}

type BatchImportResult struct {
	Total   int                     `json:"total"`
	Success int                     `json:"success"`
	Failed  int                     `json:"failed"`
	Results []BatchImportItemResult `json:"results"`
}

type BatchUpdateItemPatch struct {
	ItemID         string
	Name           *string
	Note           *string
	URL            *string
	Rating         *int
	Prompt         *string
	Favorite       *bool
	AddTags        []string
	RemoveTags     []string
	SetTags        []string
	HasSetTags     bool
	AddFolderIDs   []string
	RemoveFolderID []string
	SetFolderIDs   []string
	HasSetFolders  bool
	LinkSyncMode   *string
}

type BatchUpdateItemsParams struct {
	Library string
	Updates []BatchUpdateItemPatch
}

type BatchUpdateItemResult struct {
	Index  int         `json:"index"`
	ItemID string      `json:"itemId"`
	OK     bool        `json:"ok"`
	Item   *ItemDetail `json:"item,omitempty"`
	Error  string      `json:"error,omitempty"`
}

type BatchUpdateItemsResult struct {
	Total   int                     `json:"total"`
	Success int                     `json:"success"`
	Failed  int                     `json:"failed"`
	Results []BatchUpdateItemResult `json:"results"`
}

type WindowInfo struct {
	WindowKey     string       `json:"windowKey"`
	Title         string       `json:"title,omitempty"`
	Focused       bool         `json:"focused"`
	Visible       bool         `json:"visible"`
	Library       *LibraryInfo `json:"library,omitempty"`
	Nav           string       `json:"nav,omitempty"`
	FolderID      string       `json:"folderId,omitempty"`
	FolderName    string       `json:"folderName,omitempty"`
	SearchQuery   string       `json:"searchQuery,omitempty"`
	TotalVisible  int          `json:"totalVisible,omitempty"`
	SelectedCount int          `json:"selectedCount"`
	SelectedIDs   []string     `json:"selectedIds,omitempty"`
	PreviewOpen   bool         `json:"previewOpen"`
	PreviewItemID string       `json:"previewItemId,omitempty"`
}

type VariantGroup struct {
	Primary  *ItemSummary  `json:"primary"`
	Variants []ItemSummary `json:"variants"`
}

type WorkspaceFilters struct {
	Types        []string `json:"types,omitempty"`
	Folders      []string `json:"folders,omitempty"`
	Colors       []string `json:"colors,omitempty"`
	Orientations []string `json:"orientations,omitempty"`
	Sizes        []string `json:"sizes,omitempty"`
	Ratings      []int    `json:"ratings,omitempty"`
	Has          []string `json:"has,omitempty"`
	No           []string `json:"no,omitempty"`
	Unrated      bool     `json:"unrated,omitempty"`
}

type WorkspaceContext struct {
	WindowKey        string            `json:"windowKey,omitempty"`
	Library          *LibraryInfo      `json:"library,omitempty"`
	Nav              string            `json:"nav"`
	FolderID         string            `json:"folderId,omitempty"`
	FolderName       string            `json:"folderName,omitempty"`
	SearchQuery      string            `json:"searchQuery,omitempty"`
	EffectiveQuery   string            `json:"effectiveQuery,omitempty"`
	Filters          *WorkspaceFilters `json:"filters,omitempty"`
	SortOrder        string            `json:"sortOrder,omitempty"`
	TotalVisible     int               `json:"totalVisible"`
	PreviewOpen      bool              `json:"previewOpen"`
	PreviewItemID    string            `json:"previewItemId,omitempty"`
	PreviewVariantID string            `json:"previewVariantId,omitempty"`
	SelectedIDs      []string          `json:"selectedIds"`
	ActiveItemID     string            `json:"activeItemId,omitempty"`
	SelectedItems    []ItemSummary     `json:"selectedItems,omitempty"`
}

type WorkspaceViewUpdate struct {
	WindowKey         string
	Nav               string
	FolderID          string
	SearchQuery       *string
	SelectItemIDs     []string
	ClearSelection    bool
	OpenPreviewItemID string
	ClosePreview      bool
}

type WorkspaceBridge interface {
	ListWindows() ([]WindowInfo, error)
	GetWorkspaceContext(includeItems bool) (*WorkspaceContext, error)
	GetWindowContext(windowKey string, includeItems bool) (*WorkspaceContext, error)
	SetWorkspaceView(update WorkspaceViewUpdate) (*WorkspaceContext, error)
}

type Backend interface {
	GetSettings() Settings
	ListLibraries(ctx context.Context) ([]LibraryInfo, error)
	GetLibraryStats(ctx context.Context, libraries []string) ([]LibraryStats, error)
	ListFolders(ctx context.Context, library string) ([]FolderInfo, error)
	ListTags(ctx context.Context, library string, query string) ([]TagInfo, error)
	SearchItems(ctx context.Context, params SearchParams) (*SearchResult, error)
	GetRandomItems(ctx context.Context, params RandomItemsParams) (*RandomItemsResult, error)
	GetItems(ctx context.Context, library string, itemIDs []string) ([]ItemDetail, []string, error)
	GetItemImages(ctx context.Context, library string, itemIDs []string, kind string) ([]ItemImageEntry, error)
	GetVariantGroups(ctx context.Context, library string, itemIDs []string) ([]VariantGroupEntry, error)

	CreateTags(ctx context.Context, library string, names []string) (*TagBatchResult, error)
	DeleteTags(ctx context.Context, library string, names []string) (*TagBatchResult, error)
	UpdateItemTags(ctx context.Context, library string, itemIDs []string, mode string, tags []string) (int, error)

	CreateFolders(ctx context.Context, library string, folders []CreateFolderSpec) (*FolderBatchResult, error)
	UpdateFolders(ctx context.Context, library string, updates []UpdateFolderSpec) (*FolderBatchResult, error)
	DeleteFolders(ctx context.Context, library string, folderIDs []string) (*FolderBatchResult, error)
	UpdateItemFolders(ctx context.Context, library string, itemIDs []string, mode string, folderIDs []string, fromFolderID string, toFolderID string) (int, error)

	BatchUpdateItems(ctx context.Context, params BatchUpdateItemsParams) (*BatchUpdateItemsResult, error)
	ImportItems(ctx context.Context, params BatchImportParams) (*BatchImportResult, error)
	UpdateVariantGroups(ctx context.Context, library string, ops []VariantOperation) (*BatchVariantResult, error)

	TransferItems(ctx context.Context, params CrossLibraryTransferParams) (*CrossLibraryTransferResult, error)
	ManageLibraryLinks(ctx context.Context, params ManageLibraryLinksParams) (*ManageLibraryLinksResult, error)

	TrashItems(ctx context.Context, library string, itemIDs []string) (int, error)
	RestoreItems(ctx context.Context, library string, itemIDs []string) (int, error)

	WorkspaceBridge() WorkspaceBridge
}
