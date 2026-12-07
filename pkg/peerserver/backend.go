// Package peerserver implements the multi-client LAN/Tailscale HTTP,
// WebSocket, and mDNS server for Bowerbird peer-to-peer connections.
package peerserver

import "errors"

// Version is the peer API contract version.
const Version = "1.2.0"

// ErrInvalidQuery indicates a malformed query string in /api/v1/query.
var ErrInvalidQuery = errors.New("invalid query")

// ShareSavedEvent is emitted to the host after peer shares are saved.
const ShareSavedEvent = "mobile-share-saved"

// ShareSavedPayload describes items saved from a peer share.
type ShareSavedPayload struct {
	Count     int    `json:"count"`
	FirstName string `json:"firstName,omitempty"`
	FolderID  string `json:"folderId,omitempty"`
	Mode      string `json:"mode,omitempty"` // "file", "url", "text"
}

// PeerSettings configures the LAN peer server.
type PeerSettings struct {
	Enabled         bool     `json:"enabled"`
	Port            int      `json:"port"`
	PairingRequired bool     `json:"pairingRequired"`
	AllowedNetworks []string `json:"allowedNetworks"`
}

// TokenEntry is a persisted pairing or API token.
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

// LibraryInfo describes a library exposed to connected peers.
type LibraryInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	ItemCount int64  `json:"itemCount"`
	IsActive  bool   `json:"isActive"`
}

// ItemSummary represents an item in paginated peer responses.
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

// ItemsResponse wraps paginated item results.
type ItemsResponse struct {
	Total  int           `json:"total"`
	Limit  int           `json:"limit"`
	Offset int           `json:"offset"`
	Items  []ItemSummary `json:"items"`
}

// StatsResponse mirrors sidebar aggregates plus trash count.
type StatsResponse struct {
	Total              int      `json:"total"`
	UntaggedCount      int      `json:"untaggedCount"`
	UncategorizedCount int      `json:"uncategorizedCount"`
	TrashCount         int      `json:"trashCount"`
	TotalSize          int64    `json:"totalSize"`
	TopColors          []string `json:"topColors"`
}

// TagInfo represents a tag and its item count.
type TagInfo struct {
	Name      string `json:"name"`
	CreatedAt int64  `json:"createdAt"`
	ItemCount int    `json:"itemCount"`
}

// FolderInfo represents a folder node.
type FolderInfo struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	ParentID  string       `json:"parentId"`
	CreatedAt int64        `json:"createdAt"`
	SortOrder int          `json:"sortOrder"`
	Children  []FolderInfo `json:"children,omitempty"`
	ItemCount int          `json:"itemCount"`
}

// ImageMeta holds optional image metadata.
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

// ItemDetail represents full item metadata returned by /api/v1/items/{id}.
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

// StatusResponse represents the unauthenticated /api/v1/status response.
type StatusResponse struct {
	Name            string   `json:"name"`
	Version         string   `json:"version"`
	ItemCount       int64    `json:"itemCount"`
	PairingRequired bool     `json:"pairingRequired"`
	Capabilities    []string `json:"capabilities"`
	DeviceID        string   `json:"deviceId,omitempty"`
	Platform        string   `json:"platform,omitempty"`
	Addresses       []string `json:"addresses,omitempty"`
	Port            int      `json:"port,omitempty"`
}

// DeviceInfo is a persisted token shown in connection settings.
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

// CreatedToken is returned once when creating an API token.
type CreatedToken struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Source    string `json:"source"`
	Token     string `json:"token"`
	CreatedAt int64  `json:"createdAt"`
}

// NetworkInterfaceInfo describes a host network interface for discovery filtering.
type NetworkInterfaceInfo struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Type     string   `json:"type"` // "lan" | "tailscale" | "vpn" | "other"
	IPs      []string `json:"ips"`
	Selected bool     `json:"selected"`
}

// ServerStatus contains host-facing diagnostics and pairing details.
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

// LegacyListParams holds parameters for GET /api/v1/items.
type LegacyListParams struct {
	Search      string
	Tag         string
	FolderID    string
	Color       string
	Orientation string
	Offset      int
	Limit       int
}

// Backend abstracts library, settings, and token operations needed by Server.
// Keeping this interface decoupled allows peerserver to stay independent of core.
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
