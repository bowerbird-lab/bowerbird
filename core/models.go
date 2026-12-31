package core

import "bowerbird/pkg/peerserver"

type LibraryInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	Icon      string `json:"icon,omitempty"`
	CreatedAt int64  `json:"createdAt"`
	ItemCount int64  `json:"itemCount"`
}

type Folder struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	ParentID  string   `json:"parentId"`
	CreatedAt int64    `json:"createdAt"`
	SortOrder int      `json:"sortOrder"`
	Children  []Folder `json:"children,omitempty"`
	ItemCount int      `json:"itemCount"`
}

type Tag struct {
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
	Hex       string `json:"hex,omitempty"`
	CreatedAt int64  `json:"createdAt"`
	Note      string `json:"note,omitempty"`
	Prompt    string `json:"prompt,omitempty"`
	Source    string `json:"source,omitempty"`
}

type ReplaceItemOptions struct {
	Extension string `json:"extension,omitempty"`
	Prompt    string `json:"prompt,omitempty"`
	Note      string `json:"note,omitempty"`
	Source    string `json:"source,omitempty"`
}

type Item struct {
	ID            string        `json:"id"`
	Hex           string        `json:"hex"`
	Name          string        `json:"name"`
	Extension     string        `json:"extension"`
	Filename      string        `json:"filename"`
	Size          int64         `json:"size"`
	MimeType      string        `json:"mimeType"`
	Width         int           `json:"width"`
	Height        int           `json:"height"`
	HasThumbnail  bool          `json:"hasThumbnail"`
	DominantColor string        `json:"dominantColor"`
	Palette       []string      `json:"palette"`
	Meta          *ImageMeta    `json:"meta,omitempty"`
	Note          string        `json:"note"`
	URL           string        `json:"url"`
	Rating        int           `json:"rating"`
	Prompt        string        `json:"prompt"`
	Tags          []string      `json:"tags"`
	Folders       []string      `json:"folders"`
	Versions      []ItemVersion `json:"versions,omitempty"`
	Variants      []string      `json:"variants,omitempty"`
	VariantOf     string        `json:"variantOf,omitempty"`
	InTrash       bool          `json:"inTrash"`
	TrashedAt     int64         `json:"trashedAt"`
	CreatedAt     int64         `json:"createdAt"`
	ImportedAt    int64         `json:"importedAt"`
	UpdatedAt     int64         `json:"updatedAt"`
	ItemPath      string        `json:"itemPath"`
	FilePath      string        `json:"filePath"`
	ShellPath     string        `json:"shellPath"`
	FileURL           string        `json:"fileUrl"`
	OriginalURL       string        `json:"originalUrl"`
	ThumbnailURL      string        `json:"thumbnailUrl"`
	DownloadURL       string        `json:"downloadUrl"`
	IsLinked          bool          `json:"isLinked,omitempty"`
	LinkType          string        `json:"linkType,omitempty"`
	SourceLibraryID   string        `json:"sourceLibraryId,omitempty"`
	SourceLibraryName string        `json:"sourceLibraryName,omitempty"`
	SourceItemID      string        `json:"sourceItemId,omitempty"`
	LinkSyncMode      string        `json:"linkSyncMode,omitempty"`
	LinkStatus        string        `json:"linkStatus,omitempty"`
}

type ItemMetadata struct {
	ID             string        `json:"id"`
	Hex            string        `json:"hex"`
	Name           string        `json:"name"`
	Extension      string        `json:"extension"`
	Filename       string        `json:"filename"`
	Size           int64         `json:"size"`
	MimeType       string        `json:"mimeType"`
	Width          int           `json:"width"`
	Height         int           `json:"height"`
	HasThumbnail   bool          `json:"hasThumbnail"`
	DominantColor  string        `json:"dominantColor,omitempty"`
	Palette        []string      `json:"palette,omitempty"`
	Meta           *ImageMeta    `json:"meta,omitempty"`
	Note           string        `json:"note,omitempty"`
	URL            string        `json:"url,omitempty"`
	Rating         int           `json:"rating,omitempty"`
	Prompt         string        `json:"prompt,omitempty"`
	Tags           []string      `json:"tags"`
	Folders        []string      `json:"folders"`
	Versions       []ItemVersion `json:"versions,omitempty"`
	Variants       []string      `json:"variants,omitempty"`
	InTrash        bool          `json:"inTrash,omitempty"`
	TrashedAt      int64         `json:"trashedAt,omitempty"`
	TrashedFolders []string      `json:"trashedFolders,omitempty"`
	CreatedAt      int64         `json:"createdAt"`
	ImportedAt     int64         `json:"importedAt"`
	UpdatedAt      int64         `json:"updatedAt,omitempty"`
}

type ImportItemOptions struct {
	Name               string                    `json:"name,omitempty"`
	URL                string                    `json:"url,omitempty"`
	Note               string                    `json:"note,omitempty"`
	Rating             int                       `json:"rating,omitempty"`
	Prompt             string                    `json:"prompt,omitempty"`
	Tags               []string                  `json:"tags,omitempty"`
	FolderIDs          []string                  `json:"folderIds,omitempty"`
	Headers            map[string]string         `json:"headers,omitempty"`
	SkipURL            bool                      `json:"skipUrl,omitempty"`
	OnDownloadProgress func(received, total int64) `json:"-"`
}

type NetworkInterfaceInfo = peerserver.NetworkInterfaceInfo

type MobileLibraryEntry struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	ItemCount int64  `json:"itemCount"`
	IsActive  bool   `json:"isActive"`
}

const LibraryIndexProgressEvent = "library-index-progress"

type LibraryIndexProgress struct {
	Active  bool `json:"active"`
	Current int  `json:"current"`
	Total   int  `json:"total"`
}

const (
	LinkTypeLibrary = "library_link"

	LinkStatusOK              = "ok"
	LinkStatusMissingLibrary  = "missing_library"
	LinkStatusMissingItem     = "missing_item"
	LinkStatusTrashedInSource = "trashed_in_source"

	CrossLibraryActionMove = "move"
	CrossLibraryActionCopy = "copy"
	CrossLibraryActionLink = "link"

	LinkSyncModeBidirectional = "bidirectional"
	LinkSyncModeLocal         = "local"

	MoveSourceBehaviorTrash  = "trash"
	MoveSourceBehaviorDelete = "delete"
)

type LibraryRegistryEntry struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	LastSeenAt int64  `json:"lastSeenAt"`
}

type CrossLibrarySettings struct {
	DefaultAction      string `json:"defaultAction,omitempty"`
	DefaultLinkSync    string `json:"defaultLinkSync,omitempty"`
	MoveSourceBehavior string `json:"moveSourceBehavior,omitempty"`
	AlwaysPrompt       *bool  `json:"alwaysPrompt,omitempty"`
}

func DefaultCrossLibrarySettings() CrossLibrarySettings {
	prompt := true
	return CrossLibrarySettings{
		DefaultAction:      CrossLibraryActionCopy,
		DefaultLinkSync:    LinkSyncModeBidirectional,
		MoveSourceBehavior: MoveSourceBehaviorTrash,
		AlwaysPrompt:       &prompt,
	}
}

func NormalizeCrossLibrarySettings(s CrossLibrarySettings) CrossLibrarySettings {
	out := s
	switch out.DefaultAction {
	case CrossLibraryActionMove, CrossLibraryActionCopy, CrossLibraryActionLink:
	default:
		out.DefaultAction = CrossLibraryActionCopy
	}
	switch out.DefaultLinkSync {
	case LinkSyncModeBidirectional, LinkSyncModeLocal:
	default:
		out.DefaultLinkSync = LinkSyncModeBidirectional
	}
	switch out.MoveSourceBehavior {
	case MoveSourceBehaviorTrash, MoveSourceBehaviorDelete:
	default:
		out.MoveSourceBehavior = MoveSourceBehaviorTrash
	}
	if out.AlwaysPrompt == nil {
		prompt := true
		out.AlwaysPrompt = &prompt
	}
	return out
}

type CrossLibraryTransferRequest struct {
	SourceLibraryPath  string   `json:"sourceLibraryPath"`
	TargetLibraryPath  string   `json:"targetLibraryPath"`
	ItemIDs            []string `json:"itemIds"`
	Action             string   `json:"action"`
	TargetFolderID     string   `json:"targetFolderId,omitempty"`
	LinkSyncMode       string   `json:"linkSyncMode,omitempty"`
	MoveSourceBehavior string   `json:"moveSourceBehavior,omitempty"`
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

type CrossLibraryLinkIssue struct {
	ItemID            string `json:"itemId"`
	ItemName          string `json:"itemName"`
	SourceLibraryID   string `json:"sourceLibraryId"`
	SourceLibraryName string `json:"sourceLibraryName,omitempty"`
	SourceItemID      string `json:"sourceItemId"`
	Status            string `json:"status"`
	Repaired          bool   `json:"repaired,omitempty"`
	Detail            string `json:"detail,omitempty"`
}

type CrossLibraryLinkScanResult struct {
	TotalLinks int                     `json:"totalLinks"`
	Healthy    int                     `json:"healthy"`
	Broken     int                     `json:"broken"`
	Issues     []CrossLibraryLinkIssue `json:"issues"`
}

type CrossLibraryLinkRepairResult struct {
	Scanned    int                     `json:"scanned"`
	Repaired   int                     `json:"repaired"`
	Unresolved int                     `json:"unresolved"`
	Removed    int                     `json:"removed,omitempty"`
	Issues     []CrossLibraryLinkIssue `json:"issues"`
}
