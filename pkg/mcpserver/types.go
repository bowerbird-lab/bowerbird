package mcpserver

import (
	"context"
	"errors"
)

const (
	Version             = "1.3.0"
	DefaultMCPPort      = 41596
	MaxImageBytes       = 8 * 1024 * 1024
	MaxImportBytes      = 50 * 1024 * 1024
	DefaultPageLimit    = 50
	MaxPageLimit        = 200
	MaxRandomItems      = 20
	MaxBatchItemFetch   = 100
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
	VariantCount  int      `json:"variantCount,omitempty"`
	VariantOf     string   `json:"variantOf,omitempty"`
	InTrash       bool     `json:"inTrash,omitempty"`
	CreatedAt     int64    `json:"createdAt"`
	ImportedAt    int64    `json:"importedAt"`
	UpdatedAt     int64    `json:"updatedAt,omitempty"`
}

type ItemDetail struct {
	ID            string        `json:"id"`
	LibraryID     string        `json:"libraryId,omitempty"`
	QualifiedID   string        `json:"qualifiedId,omitempty"`
	Hex           string        `json:"hex,omitempty"`
	Name          string        `json:"name"`
	Filename      string        `json:"filename"`
	Extension     string        `json:"extension"`
	MimeType      string        `json:"mimeType"`
	Width         int           `json:"width"`
	Height        int           `json:"height"`
	Size          int64         `json:"size"`
	HasThumbnail  bool          `json:"hasThumbnail"`
	DominantColor string        `json:"dominantColor,omitempty"`
	Palette       []string      `json:"palette,omitempty"`
	Meta          *ImageMeta    `json:"meta,omitempty"`
	Rating        int           `json:"rating,omitempty"`
	Note          string        `json:"note,omitempty"`
	URL           string        `json:"url,omitempty"`
	Prompt        string        `json:"prompt,omitempty"`
	Tags          []string      `json:"tags"`
	Folders       []string      `json:"folders"`
	Versions      []ItemVersion `json:"versions,omitempty"`
	Variants      []string      `json:"variants,omitempty"`
	VariantOf     string        `json:"variantOf,omitempty"`
	InTrash       bool          `json:"inTrash,omitempty"`
	TrashedAt     int64         `json:"trashedAt,omitempty"`
	CreatedAt     int64         `json:"createdAt"`
	ImportedAt    int64         `json:"importedAt"`
	UpdatedAt     int64         `json:"updatedAt,omitempty"`
	FilePath      string        `json:"filePath,omitempty"`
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
	CanvasState      *CanvasState      `json:"canvasState,omitempty"`
}

type CanvasSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	SortOrder   int    `json:"sortOrder"`
	ItemCount   int    `json:"itemCount"`
	StrokeCount int    `json:"strokeCount"`
	CreatedAt   int64  `json:"createdAt"`
	UpdatedAt   int64  `json:"updatedAt"`
}

type CanvasStrokePoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	P float64 `json:"p,omitempty"`
}

type CanvasStroke struct {
	ID           string              `json:"id"`
	Tool         string              `json:"tool"`
	Color        string              `json:"color"`
	Width        float64             `json:"width"`
	Opacity      float64             `json:"opacity,omitempty"`
	TargetItemID string              `json:"targetItemId,omitempty"`
	Text         string              `json:"text,omitempty"`
	Index        int                 `json:"index,omitempty"`
	Points       []CanvasStrokePoint `json:"points"`
	CreatedAt    int64               `json:"createdAt,omitempty"`
}

type CanvasCamera struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Zoom float64 `json:"zoom"`
}

type CanvasRect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type CanvasBounds struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	MinX   float64 `json:"minX"`
	MinY   float64 `json:"minY"`
	MaxX   float64 `json:"maxX"`
	MaxY   float64 `json:"maxY"`
}

type CanvasViewport struct {
	X              float64 `json:"x"`
	Y              float64 `json:"y"`
	Width          float64 `json:"width"`
	Height         float64 `json:"height"`
	ViewportWidth  int     `json:"viewportWidth"`
	ViewportHeight int     `json:"viewportHeight"`
	Zoom           float64 `json:"zoom"`
	Dark           bool    `json:"dark"`
}

type CanvasGroupInfo struct {
	ID        string `json:"id"`
	Label     string `json:"label,omitempty"`
	Color     string `json:"color,omitempty"`
	CreatedAt int64  `json:"createdAt,omitempty"`
}

type CanvasEdgeInfo struct {
	ID         string `json:"id"`
	FromNodeID string `json:"fromNodeId"`
	ToNodeID   string `json:"toNodeId"`
	Label      string `json:"label,omitempty"`
	CreatedAt  int64  `json:"createdAt,omitempty"`
}

type CanvasNodeInfo struct {
	ID              string         `json:"id"`
	Kind            string         `json:"kind"`
	MediaType       string         `json:"mediaType,omitempty"`
	Label           string         `json:"label,omitempty"`
	Text            string         `json:"text,omitempty"`
	ItemID          string         `json:"itemId,omitempty"`
	QualifiedID     string         `json:"qualifiedId,omitempty"`
	X               float64        `json:"x"`
	Y               float64        `json:"y"`
	W               float64        `json:"w"`
	H               float64        `json:"h"`
	ZOrder          int            `json:"zOrder,omitempty"`
	Prompt          string         `json:"prompt,omitempty"`
	Model           string         `json:"model,omitempty"`
	Status          string         `json:"status,omitempty"`
	HasStrokes      bool           `json:"hasStrokes,omitempty"`
	StrokeCount     int            `json:"strokeCount,omitempty"`
	Strokes         []CanvasStroke `json:"strokes,omitempty"`
	IncomingNodeIDs []string       `json:"incomingNodeIds,omitempty"`
	OutgoingNodeIDs []string       `json:"outgoingNodeIds,omitempty"`
	Item            *ItemSummary   `json:"item,omitempty"`
	VariantCount    int            `json:"variantCount,omitempty"`
	VariantOf       string         `json:"variantOf,omitempty"`
	FilePath        string         `json:"filePath,omitempty"`
}

type CanvasState struct {
	WindowKey       string            `json:"windowKey,omitempty"`
	LibraryID       string            `json:"libraryId,omitempty"`
	CanvasID        string            `json:"canvasId"`
	CanvasName      string            `json:"canvasName"`
	Camera          CanvasCamera      `json:"camera"`
	Viewport        *CanvasViewport   `json:"viewport,omitempty"`
	WorldBounds     *CanvasBounds     `json:"worldBounds,omitempty"`
	NodeCount       int               `json:"nodeCount"`
	EdgeCount       int               `json:"edgeCount"`
	StrokeCount     int               `json:"strokeCount"`
	SelectedEdgeID  string            `json:"selectedEdgeId,omitempty"`
	SelectedNodeIDs []string          `json:"selectedNodeIds"`
	SelectedNodes   []CanvasNodeInfo  `json:"selectedNodes,omitempty"`
	Nodes           []CanvasNodeInfo  `json:"nodes,omitempty"`
	Groups          []CanvasGroupInfo `json:"groups,omitempty"`
	Edges           []CanvasEdgeInfo  `json:"edges,omitempty"`
	WorldStrokes    []CanvasStroke    `json:"worldStrokes,omitempty"`
	Chains          [][]string        `json:"chains,omitempty"`
}

type RenderCanvasParams struct {
	Library        string
	WindowKey      string
	CanvasID       string
	Target         string
	NodeID         string
	NodeIDs        []string
	Region         *CanvasRect
	IncludeContext bool
	Padding        *float64
	MaxWidth       int
	MaxHeight      int
	Quality        string
	Format         string
	Theme          string
	ShowGrid       bool
	ShowSelection  bool
	ShowLabels     bool
	IncludeNodes   bool
	IncludeStrokes bool
}

type RenderedCanvasNode struct {
	LabelIndex   int            `json:"labelIndex"`
	ID           string         `json:"id"`
	Kind         string         `json:"kind"`
	MediaType    string         `json:"mediaType,omitempty"`
	Label        string         `json:"label,omitempty"`
	Text         string         `json:"text,omitempty"`
	Prompt       string         `json:"prompt,omitempty"`
	Status       string         `json:"status,omitempty"`
	ItemID       string         `json:"itemId,omitempty"`
	QualifiedID  string         `json:"qualifiedId,omitempty"`
	X            float64        `json:"x"`
	Y            float64        `json:"y"`
	Width        float64        `json:"width"`
	Height       float64        `json:"height"`
	RenderX      int            `json:"renderX"`
	RenderY      int            `json:"renderY"`
	RenderWidth  int            `json:"renderWidth"`
	RenderHeight int            `json:"renderHeight"`
	ZOrder       int            `json:"zOrder"`
	Selected     bool           `json:"selected,omitempty"`
	ImageLoaded  bool           `json:"imageLoaded"`
	StrokeCount  int            `json:"strokeCount,omitempty"`
	Strokes      []CanvasStroke `json:"strokes,omitempty"`
	IncomingIDs  []string       `json:"incomingNodeIds,omitempty"`
	OutgoingIDs  []string       `json:"outgoingNodeIds,omitempty"`
	Item         *ItemSummary   `json:"item,omitempty"`
	FilePath     string         `json:"filePath,omitempty"`
}

type RenderCanvasManifest struct {
	Target            string               `json:"target"`
	LibraryID         string               `json:"libraryId,omitempty"`
	WindowKey         string               `json:"windowKey,omitempty"`
	CanvasID          string               `json:"canvasId"`
	CanvasName        string               `json:"canvasName,omitempty"`
	ImageWidth        int                  `json:"imageWidth"`
	ImageHeight       int                  `json:"imageHeight"`
	MimeType          string               `json:"mimeType"`
	Bytes             int                  `json:"bytes"`
	Scale             float64              `json:"scale"`
	WorldRect         CanvasRect           `json:"worldRect"`
	Viewport          *CanvasViewport      `json:"viewport,omitempty"`
	TotalNodes        int                  `json:"totalNodes"`
	RenderedNodeCount int                  `json:"renderedNodeCount"`
	WorldStrokeCount  int                  `json:"worldStrokeCount"`
	SelectedEdgeID    string               `json:"selectedEdgeId,omitempty"`
	Nodes             []RenderedCanvasNode `json:"nodes,omitempty"`
	Edges             []CanvasEdgeInfo     `json:"edges,omitempty"`
	Groups            []CanvasGroupInfo    `json:"groups,omitempty"`
	WorldStrokes      []CanvasStroke       `json:"worldStrokes,omitempty"`
}

type RenderCanvasResult struct {
	Data     []byte
	MimeType string
	Manifest RenderCanvasManifest
}

type CreateCollageParams struct {
	Library        string
	WindowKey      string
	CanvasID       string
	ItemIDs        []string
	NodeIDs        []string
	UseSelection   bool
	Layout         string
	Columns        int
	Gap            *int
	Padding        *int
	Background     string
	MaxWidth       int
	MaxHeight      int
	Format         string
	ShowLabels     bool
	IncludeStrokes bool
	SaveToLibrary  bool
	AddToCanvas    bool
	Name           string
	FolderID       string
	Tags           []string
}

type CollagePlacementInfo struct {
	Index  int    `json:"index"`
	ID     string `json:"id,omitempty"`
	Label  string `json:"label,omitempty"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type CreateCollageManifest struct {
	LibraryID   string                 `json:"libraryId,omitempty"`
	CanvasID    string                 `json:"canvasId,omitempty"`
	NodeID      string                 `json:"nodeId,omitempty"`
	Layout      string                 `json:"layout"`
	ImageWidth  int                    `json:"imageWidth"`
	ImageHeight int                    `json:"imageHeight"`
	MimeType    string                 `json:"mimeType"`
	Bytes       int                    `json:"bytes"`
	Saved       bool                   `json:"saved"`
	Item        *ItemDetail            `json:"item,omitempty"`
	Placements  []CollagePlacementInfo `json:"placements,omitempty"`
}

type CreateCollageResult struct {
	Data     []byte
	MimeType string
	Manifest CreateCollageManifest
}

type CanvasAddResult struct {
	Canvas     *CanvasState `json:"canvas"`
	AddedItems []ItemDetail `json:"addedItems,omitempty"`
}

type CanvasImportParams struct {
	Library    string
	CanvasID   string
	FilePath   string
	URL        string
	Base64     string
	Filename   string
	Name       string
	Note       string
	Prompt     string
	Tags       []string
	FolderIDs  []string
	X          *float64
	Y          *float64
	PlaceRight string
}

type CanvasVersionParams struct {
	Library     string
	CanvasID    string
	TargetID    string
	NewItemID   string
	FilePath    string
	URL         string
	Base64      string
	Filename    string
	Name        string
	Note        string
	Prompt      string
	Tags        []string
	FolderIDs   []string
	AddToCanvas bool
	PlaceNearID string
}

type CanvasVersionResult struct {
	PrimaryItem  *ItemDetail   `json:"primaryItem"`
	NewItem      *ItemDetail   `json:"newItem"`
	VariantGroup *VariantGroup `json:"variantGroup"`
	Canvas       *CanvasState  `json:"canvas,omitempty"`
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
	GetCanvasState(windowKey string) (*CanvasState, error)
	RefreshActiveCanvas(canvasID string)
}

type Backend interface {
	GetSettings() Settings
	ListLibraries(ctx context.Context) ([]LibraryInfo, error)
	GetLibraryStats(ctx context.Context, library string) (*LibraryStats, error)
	ListFolders(ctx context.Context, library string) ([]FolderInfo, error)
	ListTags(ctx context.Context, library string, query string) ([]TagInfo, error)
	SearchItems(ctx context.Context, params SearchParams) (*SearchResult, error)
	GetRandomItems(ctx context.Context, params RandomItemsParams) (*RandomItemsResult, error)
	GetItems(ctx context.Context, library string, itemIDs []string) ([]ItemDetail, []string, error)
	GetItemImage(ctx context.Context, library string, itemID string, kind string) (*ItemImage, error)
	GetVariantGroup(ctx context.Context, library string, itemID string) (*VariantGroup, error)

	CreateTag(ctx context.Context, library string, name string) (*TagInfo, error)
	DeleteTag(ctx context.Context, library string, name string) error
	UpdateItemTags(ctx context.Context, library string, itemIDs []string, mode string, tags []string) (int, error)

	CreateFolder(ctx context.Context, library string, name string, parentID string) (*FolderInfo, error)
	RenameFolder(ctx context.Context, library string, folderID string, name string) error
	MoveFolder(ctx context.Context, library string, folderID string, parentID string) error
	DeleteFolder(ctx context.Context, library string, folderID string) error
	UpdateItemFolders(ctx context.Context, library string, itemIDs []string, mode string, folderIDs []string, fromFolderID string, toFolderID string) (int, error)

	RenameItem(ctx context.Context, library string, itemID string, newName string) (*ItemSummary, error)
	UpdateItemMetadata(ctx context.Context, library string, itemID string, patch MetadataPatch) (*ItemDetail, error)
	BatchUpdateItems(ctx context.Context, params BatchUpdateItemsParams) (*BatchUpdateItemsResult, error)
	ImportItem(ctx context.Context, params ImportItemParams) (*ItemDetail, error)
	ImportItems(ctx context.Context, params BatchImportParams) (*BatchImportResult, error)

	LinkVariants(ctx context.Context, library string, parentID string, variantIDs []string) (*ItemDetail, error)
	UnlinkVariant(ctx context.Context, library string, parentID string, variantID string) (*ItemDetail, error)
	SetPrimaryVariant(ctx context.Context, library string, parentID string, newPrimaryID string) (*ItemDetail, error)
	ReorderVariants(ctx context.Context, library string, itemID string, orderedIDs []string) (*VariantGroup, error)
	SetVariantGroup(ctx context.Context, library string, itemIDs []string, coverID string, replace bool) (*VariantGroup, error)

	TrashItems(ctx context.Context, library string, itemIDs []string) (int, error)
	RestoreItems(ctx context.Context, library string, itemIDs []string) (int, error)

	ListCanvases(ctx context.Context, library string) ([]CanvasSummary, error)
	CreateCanvas(ctx context.Context, library string, name string, itemIDs []string) (*CanvasState, error)
	GetCanvas(ctx context.Context, library string, canvasID string) (*CanvasState, error)
	AddItemsToCanvas(ctx context.Context, library string, canvasID string, itemIDs []string) (*CanvasAddResult, error)
	ImportItemToCanvas(ctx context.Context, params CanvasImportParams) (*CanvasAddResult, error)
	CreateCanvasItemVersion(ctx context.Context, params CanvasVersionParams) (*CanvasVersionResult, error)
	GetAnnotatedNodeImage(ctx context.Context, library string, canvasID string, nodeID string) (*ItemImage, error)
	RenderCanvas(ctx context.Context, params RenderCanvasParams) (*RenderCanvasResult, error)
	CreateCollage(ctx context.Context, params CreateCollageParams) (*CreateCollageResult, error)

	WorkspaceBridge() WorkspaceBridge
}
