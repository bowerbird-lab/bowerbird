package peerserver

import "errors"

const Version = "1.2.0"

var ErrInvalidQuery = errors.New("invalid query")

const ShareSavedEvent = "mobile-share-saved"

type ShareSavedPayload struct {
	Count     int    `json:"count"`
	FirstName string `json:"firstName,omitempty"`
	FolderID  string `json:"folderId,omitempty"`
	Mode      string `json:"mode,omitempty"`
}

type PeerSettings struct {
	Enabled         bool     `json:"enabled"`
	Port            int      `json:"port"`
	PairingRequired bool     `json:"pairingRequired"`
	AllowedNetworks []string `json:"allowedNetworks"`
}

type TokenEntry struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Source     string `json:"source"`
	Token      string `json:"token"`
	Platform   string `json:"platform,omitempty"`
	DeviceID   string `json:"deviceId,omitempty"`
	CreatedAt  int64  `json:"createdAt"`
	LastUsedAt int64  `json:"lastUsedAt,omitempty"`
}

type LibraryInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	ItemCount int64  `json:"itemCount"`
	IsActive  bool   `json:"isActive"`
}

type ItemSummary struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Filename     string   `json:"filename"`
	Extension    string   `json:"extension"`
	Width        int      `json:"width"`
	Height       int      `json:"height"`
	Size         int64    `json:"size"`
	MimeType     string   `json:"mimeType"`
	ThumbnailURL string   `json:"thumbnailUrl"`
	OriginalURL  string   `json:"originalUrl"`
	CreatedAt    int64    `json:"createdAt"`
	ImportedAt   int64    `json:"importedAt"`
	Date         int64    `json:"date"`
	Orientation  string   `json:"orientation"`
	Tags         []string `json:"tags"`
	Folders      []string `json:"folders"`
	Variants     []string `json:"variants,omitempty"`
	VariantOf    string   `json:"variantOf,omitempty"`
}

type ItemsResponse struct {
	Total  int           `json:"total"`
	Limit  int           `json:"limit"`
	Offset int           `json:"offset"`
	Items  []ItemSummary `json:"items"`
}

type StatsResponse struct {
	Total              int      `json:"total"`
	UntaggedCount      int      `json:"untaggedCount"`
	UncategorizedCount int      `json:"uncategorizedCount"`
	TrashCount         int      `json:"trashCount"`
	TotalSize          int64    `json:"totalSize"`
	TopColors          []string `json:"topColors"`
}

type TagInfo struct {
	Name      string `json:"name"`
	CreatedAt int64  `json:"createdAt"`
	ItemCount int    `json:"itemCount"`
}

type FolderInfo struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	ParentID  string       `json:"parentId"`
	CreatedAt int64        `json:"createdAt"`
	SortOrder int          `json:"sortOrder"`
	Children  []FolderInfo `json:"children,omitempty"`
	ItemCount int          `json:"itemCount"`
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

type ItemDetail struct {
	ID            string     `json:"id"`
	Hex           string     `json:"hex"`
	Name          string     `json:"name"`
	Extension     string     `json:"extension"`
	Filename      string     `json:"filename"`
	Size          int64      `json:"size"`
	MimeType      string     `json:"mimeType"`
	Width         int        `json:"width"`
	Height        int        `json:"height"`
	HasThumbnail  bool       `json:"hasThumbnail"`
	DominantColor string     `json:"dominantColor"`
	Palette       []string   `json:"palette"`
	Meta          *ImageMeta `json:"meta,omitempty"`
	Note          string     `json:"note"`
	URL           string     `json:"url"`
	Rating        int        `json:"rating"`
	Prompt        string     `json:"prompt"`
	Tags          []string   `json:"tags"`
	Folders       []string   `json:"folders"`
	InTrash       bool       `json:"inTrash"`
	TrashedAt     int64      `json:"trashedAt"`
	CreatedAt     int64      `json:"createdAt"`
	ImportedAt    int64      `json:"importedAt"`
	UpdatedAt     int64      `json:"updatedAt"`
	ItemPath      string     `json:"itemPath"`
	FilePath      string     `json:"filePath"`
	OriginalURL   string     `json:"originalUrl"`
	ThumbnailURL  string     `json:"thumbnailUrl"`
	Variants      []string   `json:"variants,omitempty"`
	VariantOf     string     `json:"variantOf,omitempty"`
}

type StatusResponse struct {
	Name            string   `json:"name"`
	HostName        string   `json:"hostName,omitempty"`
	LibraryID       string   `json:"libraryId,omitempty"`
	LibraryPath     string   `json:"libraryPath,omitempty"`
	Version         string   `json:"version"`
	ItemCount       int64    `json:"itemCount"`
	PairingRequired bool     `json:"pairingRequired"`
	Capabilities    []string `json:"capabilities"`
	DeviceID        string   `json:"deviceId,omitempty"`
	Platform        string   `json:"platform,omitempty"`
	Addresses       []string `json:"addresses,omitempty"`
	Port            int      `json:"port,omitempty"`
}

type DeviceInfo struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Source     string `json:"source"`
	Platform   string `json:"platform,omitempty"`
	DeviceID   string `json:"deviceId,omitempty"`
	CreatedAt  int64  `json:"createdAt"`
	LastUsedAt int64  `json:"lastUsedAt,omitempty"`
	Connected  bool   `json:"connected"`
	TokenHint  string `json:"tokenHint,omitempty"`
}

type CreatedToken struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Source    string `json:"source"`
	Token     string `json:"token"`
	CreatedAt int64  `json:"createdAt"`
}

type NetworkInterfaceInfo struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	IPs      []string `json:"ips"`
	Selected bool     `json:"selected"`
}

type ServerStatus struct {
	Enabled           bool                   `json:"enabled"`
	Running           bool                   `json:"running"`
	Port              int                    `json:"port"`
	PairingCode       string                 `json:"pairingCode"`
	Addresses         []string               `json:"addresses"`
	PairedDevices     int                    `json:"pairedDevices"`
	ItemCount         int64                  `json:"itemCount"`
	PairingRequired   bool                   `json:"pairingRequired"`
	AllowedNetworks   []string               `json:"allowedNetworks"`
	AvailableNetworks []NetworkInterfaceInfo `json:"availableNetworks"`
	Devices           []DeviceInfo           `json:"devices"`
}

type LegacyListParams struct {
	Search      string
	Tag         string
	FolderID    string
	Color       string
	Orientation string
	Offset      int
	Limit       int
}

type Backend interface {
	HasSettings() bool
	GetPeerSettings() PeerSettings
	EnsureDeviceID() string
	ListTokens() []TokenEntry
	HasToken(token string) bool
	AddToken(entry TokenEntry) error
	TouchToken(token string)

	HasActiveLibrary() bool
	ActiveLibrarySummary() (name string, itemCount int64, ok bool)
	ListLibraries() []LibraryInfo
	SwitchLibrary(id, path string) error

	Query(queryString, sortOrder string, offset, limit int) (ItemsResponse, error)
	LegacyList(params LegacyListParams) (ItemsResponse, error)
	CollectionItems(name string, offset, limit int) (ItemsResponse, error)
	EmptyTrash() error
	Stats() (StatsResponse, error)
	Tags() ([]TagInfo, error)
	Folders() ([]FolderInfo, error)
	Colors() ([]string, error)

	ItemDetail(id string) (*ItemDetail, error)
	DeleteItem(id string) (status int, code string, msg string)
	RestoreItem(id string) (found bool, err error)
	AddItemTag(id, tag string) (found bool, err error)
	AddItemFolder(id, folderID string) (found bool, err error)

	ImportFiles(paths []string, folderID string) ([]ItemDetail, error)
	ThumbnailPath(id string) (string, bool)
	OriginalPath(id string) (filePath, filename string, ok bool)
	EmitEvent(name string, payload any)
}
