package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"bowerbird/skills"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func boolPtr(v bool) *bool { return &v }

func readOnlyAnnotations(title string) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{
		Title:           title,
		ReadOnlyHint:    true,
		DestructiveHint: boolPtr(false),
		IdempotentHint:  true,
		OpenWorldHint:   boolPtr(false),
	}
}

func writeAnnotations(title string, destructive, idempotent bool) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{
		Title:           title,
		ReadOnlyHint:    false,
		DestructiveHint: boolPtr(destructive),
		IdempotentHint:  idempotent,
		OpenWorldHint:   boolPtr(false),
	}
}

func toolError(err error) *mcp.CallToolResult {
	res := &mcp.CallToolResult{}
	res.SetError(err)
	return res
}

func jsonToolResult(v any) (*mcp.CallToolResult, any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return toolError(err), nil, nil
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: string(b)},
		},
	}, nil, nil
}

type emptyInput struct{}

type libraryInput struct {
	Library string `json:"library,omitempty" jsonschema:"Optional target library ID or directory path. Defaults to the active library."`
}

type getSkillOutput struct {
	Name        string `json:"name"`
	URI         string `json:"uri"`
	Description string `json:"description"`
	Content     string `json:"content"`
}

type getWorkspaceContextInput struct {
	WindowKey    string `json:"window_key,omitempty" jsonschema:"Optional window key returned by list_windows (e.g. main, main-1). Defaults to the active/focused window."`
	IncludeItems bool   `json:"include_items,omitempty" jsonschema:"When true, include lightweight summaries for currently selected items."`
}

type listWindowsOutput struct {
	Windows []WindowInfo `json:"windows"`
}

type listLibrariesOutput struct {
	Libraries []LibraryInfo `json:"libraries"`
}

type listFoldersOutput struct {
	Folders []FolderInfo `json:"folders"`
}

type listTagsInput struct {
	Library string `json:"library,omitempty" jsonschema:"Optional target library ID or directory path. Defaults to the active library."`
	Query   string `json:"query,omitempty" jsonschema:"Optional case-insensitive substring filter for tag names."`
}

type listTagsOutput struct {
	Tags []TagInfo `json:"tags"`
}

type searchItemsInput struct {
	Library           string   `json:"library,omitempty" jsonschema:"Optional target library ID or directory path. Defaults to the active library."`
	Query             string   `json:"query,omitempty" jsonschema:"Optional raw Bowerbird search query (supports operators like tag:, folder:, type:, color:#RRGGBB, orientation:, size:, rating:, has:, no:, is:untagged, is:uncategorized)."`
	Text              string   `json:"text,omitempty" jsonschema:"Optional free-text search matching name, filename, note, URL, prompt, and tags."`
	Tags              []string `json:"tags,omitempty" jsonschema:"Filter items that have all specified tag names."`
	FolderID          string   `json:"folder_id,omitempty" jsonschema:"Filter items belonging to this folder ID."`
	IncludeSubfolders bool     `json:"include_subfolders,omitempty" jsonschema:"When folder_id is set, include items in descendant folders as well."`
	Types             []string `json:"types,omitempty" jsonschema:"Filter by media category (image, video, audio, document, archive) or file extension (png, jpg, mp4, pdf, ...)."`
	Color             string   `json:"color,omitempty" jsonschema:"Filter by perceptual color similarity using a #RRGGBB hex value."`
	Orientation       string   `json:"orientation,omitempty" jsonschema:"Filter by aspect orientation: landscape, portrait, or square."`
	Size              string   `json:"size,omitempty" jsonschema:"Filter by file size bucket: small (<1MB), medium (1-10MB), or large (>10MB)."`
	Rating            *int     `json:"rating,omitempty" jsonschema:"Filter by exact star rating (1 to 5)."`
	Unrated           bool     `json:"unrated,omitempty" jsonschema:"Filter items with no star rating (rating == 0)."`
	Untagged          bool     `json:"untagged,omitempty" jsonschema:"Filter items with no tags."`
	Uncategorized     bool     `json:"uncategorized,omitempty" jsonschema:"Filter items not in any folder."`
	Has               []string `json:"has,omitempty" jsonschema:"Require non-empty fields: url, note, prompt, tag, or folder."`
	No                []string `json:"no,omitempty" jsonschema:"Require empty fields: url, note, prompt, tag, or folder."`
	InTrash           bool     `json:"in_trash,omitempty" jsonschema:"When true, search inside Trash instead of active library items."`
	Sort              string   `json:"sort,omitempty" jsonschema:"Sort order: desc (newest first, default), asc (oldest first), name_asc, or name_desc."`
	Offset            int      `json:"offset,omitempty" jsonschema:"Pagination offset (default 0)."`
	Limit             int      `json:"limit,omitempty" jsonschema:"Maximum items to return (default 50, max 200)."`
}

type getRandomItemsInput struct {
	Library           string   `json:"library,omitempty" jsonschema:"Optional target library ID, name, or directory path. Defaults to the active library."`
	Count             int      `json:"count,omitempty" jsonschema:"Number of distinct random items to draw (default 1, max 20)."`
	Query             string   `json:"query,omitempty" jsonschema:"Optional raw Bowerbird search query (tag:, folder:, type:, color:#RRGGBB, orientation:, size:, rating:, has:, no:, is:untagged, is:uncategorized)."`
	Text              string   `json:"text,omitempty" jsonschema:"Optional free-text filter matching name, filename, note, URL, prompt, and tags."`
	Tags              []string `json:"tags,omitempty" jsonschema:"Filter items that have all specified tag names."`
	FolderID          string   `json:"folder_id,omitempty" jsonschema:"Filter items belonging to this folder ID."`
	IncludeSubfolders bool     `json:"include_subfolders,omitempty" jsonschema:"When folder_id is set, include items in descendant folders as well."`
	Types             []string `json:"types,omitempty" jsonschema:"Filter by media category (e.g. image, video, audio, document, archive) or file extension (png, jpg, webp, ...)."`
	Color             string   `json:"color,omitempty" jsonschema:"Filter by perceptual color similarity using a #RRGGBB hex value."`
	Orientation       string   `json:"orientation,omitempty" jsonschema:"Filter by aspect orientation: landscape, portrait, or square."`
	Size              string   `json:"size,omitempty" jsonschema:"Filter by file size bucket: small (<1MB), medium (1-10MB), or large (>10MB)."`
	Rating            *int     `json:"rating,omitempty" jsonschema:"Filter by exact star rating (1 to 5)."`
	Unrated           bool     `json:"unrated,omitempty" jsonschema:"Filter items with no star rating (rating == 0)."`
	Untagged          bool     `json:"untagged,omitempty" jsonschema:"Filter items with no tags."`
	Uncategorized     bool     `json:"uncategorized,omitempty" jsonschema:"Filter items not in any folder."`
	Has               []string `json:"has,omitempty" jsonschema:"Require non-empty fields: url, note, prompt, tag, or folder."`
	No                []string `json:"no,omitempty" jsonschema:"Require empty fields: url, note, prompt, tag, or folder."`
	InTrash           bool     `json:"in_trash,omitempty" jsonschema:"When true, draw from Trash instead of active library items."`
	ExcludeIDs        []string `json:"exclude_ids,omitempty" jsonschema:"Optional item IDs (raw or <libraryId>:<itemId>) to exclude so repeated draws do not duplicate."`
}

type getItemsInput struct {
	Library string   `json:"library,omitempty" jsonschema:"Optional target library ID or directory path. Defaults to the active library."`
	ItemIDs []string `json:"item_ids" jsonschema:"List of item IDs to fetch full metadata for (1 to 100)."`
}

type getItemsOutput struct {
	Items      []ItemDetail `json:"items"`
	MissingIDs []string     `json:"missingIds,omitempty"`
}

type getItemImageInput struct {
	Library string `json:"library,omitempty" jsonschema:"Optional target library ID or directory path. Defaults to the active library."`
	ItemID  string `json:"item_id" jsonschema:"Target item ID."`
	Kind    string `json:"kind,omitempty" jsonschema:"Image resolution to load: thumbnail (default, compact) or original."`
}

type getVariantGroupInput struct {
	Library string `json:"library,omitempty" jsonschema:"Optional target library ID or directory path. Defaults to the active library."`
	ItemID  string `json:"item_id" jsonschema:"Any item ID belonging to a variant stack."`
}

type createTagInput struct {
	Library string `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
	Name    string `json:"name" jsonschema:"Tag name to create."`
}

type deleteTagInput struct {
	Library string `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
	Name    string `json:"name" jsonschema:"Tag name to delete globally from the library."`
}

type statusOutput struct {
	OK      bool   `json:"ok"`
	Updated int    `json:"updated,omitempty"`
	Message string `json:"message,omitempty"`
}

type updateItemTagsInput struct {
	Library string   `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
	ItemIDs []string `json:"item_ids" jsonschema:"One or more item IDs to update."`
	Mode    string   `json:"mode" jsonschema:"Operation mode: add, remove, or set (replaces all tags on each item)."`
	Tags    []string `json:"tags" jsonschema:"Tag names to add, remove, or set."`
}

type createFolderInput struct {
	Library  string `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
	Name     string `json:"name" jsonschema:"Name of the new folder."`
	ParentID string `json:"parent_id,omitempty" jsonschema:"Optional parent folder ID. Omit to create at the library root."`
}

type renameFolderInput struct {
	Library  string `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
	FolderID string `json:"folder_id" jsonschema:"ID of the folder to rename."`
	Name     string `json:"name" jsonschema:"New folder name."`
}

type moveFolderInput struct {
	Library  string `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
	FolderID string `json:"folder_id" jsonschema:"ID of the folder to move."`
	ParentID string `json:"parent_id,omitempty" jsonschema:"New parent folder ID. Leave empty to move to root."`
}

type deleteFolderInput struct {
	Library  string `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
	FolderID string `json:"folder_id" jsonschema:"ID of the folder to delete (items remain in the library)."`
}

type updateItemFoldersInput struct {
	Library      string   `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
	ItemIDs      []string `json:"item_ids" jsonschema:"One or more item IDs to update."`
	Mode         string   `json:"mode" jsonschema:"Operation mode: add, remove, set (replaces all folders), or move (from_folder_id to to_folder_id)."`
	FolderIDs    []string `json:"folder_ids,omitempty" jsonschema:"Target folder IDs for add, remove, or set modes."`
	FromFolderID string   `json:"from_folder_id,omitempty" jsonschema:"Source folder ID when mode is move."`
	ToFolderID   string   `json:"to_folder_id,omitempty" jsonschema:"Destination folder ID when mode is move."`
}

type renameItemInput struct {
	Library string `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
	ItemID  string `json:"item_id" jsonschema:"Item ID to rename."`
	Name    string `json:"name" jsonschema:"New display name for the item."`
}

type updateItemMetadataInput struct {
	Library  string  `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
	ItemID   string  `json:"item_id" jsonschema:"Item ID to update."`
	Note     *string `json:"note,omitempty" jsonschema:"Optional note text. Omit to keep existing note."`
	URL      *string `json:"url,omitempty" jsonschema:"Optional source URL. Omit to keep existing URL."`
	Rating   *int    `json:"rating,omitempty" jsonschema:"Optional star rating from 0 (unrated) to 5. Omit to keep existing rating."`
	Prompt   *string `json:"prompt,omitempty" jsonschema:"Optional AI generation prompt. Omit to keep existing prompt."`
	Favorite *bool   `json:"favorite,omitempty" jsonschema:"Optional favorite state (toggles the built-in favorite tag). Omit to leave unchanged."`
}

type importItemInput struct {
	Library   string            `json:"library,omitempty" jsonschema:"Optional target library ID or directory path. Defaults to the active library."`
	FilePath  string            `json:"file_path,omitempty" jsonschema:"Absolute path to a local image or media file to copy into the library. Provide exactly one of file_path, url, or base64."`
	URL       string            `json:"url,omitempty" jsonschema:"Remote http/https media URL (or data: URI) to download and save into the library. Provide exactly one of file_path, url, or base64."`
	Base64    string            `json:"base64,omitempty" jsonschema:"Base64-encoded image/media bytes or data:<mime>;base64,... URI (ideal for AI-generated images). Provide exactly one of file_path, url, or base64."`
	Filename  string            `json:"filename,omitempty" jsonschema:"Optional filename with extension (recommended when using base64, e.g. hero.png). Auto-detected from bytes/URL if omitted."`
	Name      string            `json:"name,omitempty" jsonschema:"Optional display name for the saved item."`
	Note      string            `json:"note,omitempty" jsonschema:"Optional note or description."`
	SourceURL string            `json:"source_url,omitempty" jsonschema:"Optional source webpage/reference URL to attach as metadata."`
	Prompt    string            `json:"prompt,omitempty" jsonschema:"Optional AI generation prompt used to create the image."`
	Rating    *int              `json:"rating,omitempty" jsonschema:"Optional star rating from 0 to 5."`
	Favorite  bool              `json:"favorite,omitempty" jsonschema:"When true, mark the imported item as favorite."`
	Tags      []string          `json:"tags,omitempty" jsonschema:"Optional tags to attach to the imported item."`
	FolderIDs []string          `json:"folder_ids,omitempty" jsonschema:"Optional folder IDs to place the imported item into."`
	Headers   map[string]string `json:"headers,omitempty" jsonschema:"Optional HTTP request headers when importing from url."`
	ParentID  string            `json:"parent_id,omitempty" jsonschema:"Optional existing item ID (raw or <libraryId>:<itemId>) to attach this imported item to as a page in its collection / page group."`
}

type importItemsInput struct {
	Library           string            `json:"library,omitempty" jsonschema:"Optional default target library ID or directory path for all items in the batch."`
	Tags              []string          `json:"tags,omitempty" jsonschema:"Optional default tags merged onto every imported item."`
	FolderIDs         []string          `json:"folder_ids,omitempty" jsonschema:"Optional default folder IDs merged onto every imported item."`
	SourceURL         string            `json:"source_url,omitempty" jsonschema:"Optional default source URL used when an item omits source_url."`
	Note              string            `json:"note,omitempty" jsonschema:"Optional default note used when an item omits note."`
	Prompt            string            `json:"prompt,omitempty" jsonschema:"Optional default AI generation prompt used when an item omits prompt."`
	Rating            *int              `json:"rating,omitempty" jsonschema:"Optional default star rating (0 to 5) used when an item omits rating."`
	Favorite          bool              `json:"favorite,omitempty" jsonschema:"When true, mark imported items as favorite unless overridden."`
	ParentID          string            `json:"parent_id,omitempty" jsonschema:"Optional existing item ID (raw or <libraryId>:<itemId>) to attach all imported items to as pages."`
	GroupAsCollection bool              `json:"group_as_collection,omitempty" jsonschema:"When true and at least 2 items succeed in the same library (with no parent_id), link them into a collection / page group with the first succeeded item as cover."`
	Items             []importItemInput `json:"items" jsonschema:"List of assets to import (1 to 50). Each item must specify exactly one of file_path, url, or base64."`
}

type batchUpdateItemEntry struct {
	ItemID          string   `json:"item_id" jsonschema:"Target item ID (raw or library-qualified <libraryId>:<itemId>)."`
	Name            *string  `json:"name,omitempty" jsonschema:"Optional new display name."`
	Note            *string  `json:"note,omitempty" jsonschema:"Optional note text. Omit to keep existing note."`
	URL             *string  `json:"url,omitempty" jsonschema:"Optional source URL. Omit to keep existing URL."`
	Rating          *int     `json:"rating,omitempty" jsonschema:"Optional star rating from 0 to 5. Omit to keep existing rating."`
	Prompt          *string  `json:"prompt,omitempty" jsonschema:"Optional AI generation prompt. Omit to keep existing prompt."`
	Favorite        *bool    `json:"favorite,omitempty" jsonschema:"Optional favorite state. Omit to leave unchanged."`
	AddTags         []string `json:"add_tags,omitempty" jsonschema:"Optional tags to add."`
	RemoveTags      []string `json:"remove_tags,omitempty" jsonschema:"Optional tags to remove."`
	SetTags         []string `json:"set_tags,omitempty" jsonschema:"Optional full replacement tag list (ignored if omitted)."`
	AddFolderIDs    []string `json:"add_folder_ids,omitempty" jsonschema:"Optional folder IDs to add."`
	RemoveFolderIDs []string `json:"remove_folder_ids,omitempty" jsonschema:"Optional folder IDs to remove."`
	SetFolderIDs    []string `json:"set_folder_ids,omitempty" jsonschema:"Optional full replacement folder ID list (ignored if omitted)."`
}

type batchUpdateItemsInput struct {
	Library string                 `json:"library,omitempty" jsonschema:"Optional default library ID or directory path. Qualified item IDs (<libraryId>:<itemId>) automatically route to their library."`
	Updates []batchUpdateItemEntry `json:"updates" jsonschema:"List of per-item update patches (1 to 200)."`
}

type linkVariantsInput struct {
	Library    string   `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
	ParentID   string   `json:"parent_id" jsonschema:"Cover / primary item ID of the collection (page group / variant stack)."`
	VariantIDs []string `json:"variant_ids" jsonschema:"One or more item IDs to attach as pages/variants."`
}

type unlinkVariantInput struct {
	Library   string `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
	ParentID  string `json:"parent_id" jsonschema:"Cover / primary item ID of the collection (page group / variant stack)."`
	VariantID string `json:"variant_id" jsonschema:"Member item ID to remove from the collection."`
}

type setPrimaryVariantInput struct {
	Library      string `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
	ParentID     string `json:"parent_id" jsonschema:"Current cover / primary item ID of the collection (page group / variant stack)."`
	NewPrimaryID string `json:"new_primary_id" jsonschema:"Member item ID to promote as the new cover / primary item."`
}

type reorderVariantsInput struct {
	Library    string   `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
	ItemID     string   `json:"item_id" jsonschema:"Any item ID belonging to the collection (page group / variant stack)."`
	OrderedIDs []string `json:"ordered_ids" jsonschema:"Desired item IDs in order. The first ID becomes the cover (primary item); remaining members follow in order."`
}

type setVariantGroupInput struct {
	Library string   `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
	ItemIDs []string `json:"item_ids" jsonschema:"Two or more item IDs to form or update a collection (page group / variant stack), in desired page order."`
	CoverID string   `json:"cover_id,omitempty" jsonschema:"Optional item ID to set as the cover (primary item). Defaults to the first item in item_ids."`
	Replace bool     `json:"replace,omitempty" jsonschema:"When true, unlink any existing members of the cover's collection that are not in item_ids."`
}

type itemIDsInput struct {
	Library string   `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
	ItemIDs []string `json:"item_ids" jsonschema:"One or more item IDs."`
}

type setWorkspaceViewInput struct {
	WindowKey         string   `json:"window_key,omitempty" jsonschema:"Optional window key returned by list_windows (e.g. main, main-1). Defaults to the active/focused window."`
	Nav               string   `json:"nav,omitempty" jsonschema:"Sidebar view to navigate to: all, recent, untagged, uncategorized, tags, trash, or folder."`
	FolderID          string   `json:"folder_id,omitempty" jsonschema:"Folder ID to open (automatically navigates to folder view)."`
	SearchQuery       *string  `json:"search_query,omitempty" jsonschema:"Optional search bar query string to set. Pass empty string to clear search."`
	SelectItemIDs     []string `json:"select_item_ids,omitempty" jsonschema:"Optional item IDs (raw or <libraryId>:<itemId>) to select in the desktop window."`
	ClearSelection    bool     `json:"clear_selection,omitempty" jsonschema:"When true, clear the current selection."`
	OpenPreviewItemID string   `json:"open_preview_item_id,omitempty" jsonschema:"Optional item ID (raw or <libraryId>:<itemId>) to open in the preview viewer."`
	ClosePreview      bool     `json:"close_preview,omitempty" jsonschema:"When true, close the preview viewer."`
}

func (s *Server) registerTools() {
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_skill",
		Description: "Return the bundled Bowerbird MCP skill markdown guide explaining atomic tool composition, search query syntax, and best practices.",
		Annotations: readOnlyAnnotations("Get Bowerbird Skill"),
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, getSkillOutput, error) {
		return nil, getSkillOutput{
			Name:        skills.DefaultSkillName,
			URI:         skills.DefaultSkillURI,
			Description: skills.DefaultSkillDescription,
			Content:     skills.DefaultSkillMarkdown,
		}, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "list_windows",
		Description: "List all open Bowerbird desktop windows along with each window's key, focus/visibility state, loaded library, current view, folder, search query, and selected item IDs.",
		Annotations: readOnlyAnnotations("List Windows"),
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, listWindowsOutput, error) {
		if s.backend == nil || s.backend.WorkspaceBridge() == nil {
			return toolError(ErrWorkspaceInactive), listWindowsOutput{}, nil
		}
		wins, err := s.backend.WorkspaceBridge().ListWindows()
		if err != nil {
			return toolError(err), listWindowsOutput{}, nil
		}
		if wins == nil {
			wins = []WindowInfo{}
		}
		return nil, listWindowsOutput{Windows: wins}, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_workspace_context",
		Description: "Read the live state of a Bowerbird desktop window (active/focused window by default, or pass window_key from list_windows): active library, current sidebar view, folder, search query, filters, preview state, and currently selected items.",
		Annotations: readOnlyAnnotations("Get Workspace Context"),
	}, func(_ context.Context, _ *mcp.CallToolRequest, in getWorkspaceContextInput) (*mcp.CallToolResult, *WorkspaceContext, error) {
		if s.backend == nil || s.backend.WorkspaceBridge() == nil {
			return toolError(ErrWorkspaceInactive), nil, nil
		}
		winKey := strings.TrimSpace(in.WindowKey)
		var (
			ctxSnap *WorkspaceContext
			err     error
		)
		if winKey != "" {
			ctxSnap, err = s.backend.WorkspaceBridge().GetWindowContext(winKey, in.IncludeItems)
		} else {
			ctxSnap, err = s.backend.WorkspaceBridge().GetWorkspaceContext(in.IncludeItems)
		}
		if err != nil {
			return toolError(err), nil, nil
		}
		return nil, ctxSnap, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "list_libraries",
		Description: "List the active Bowerbird library and recent libraries available on this computer.",
		Annotations: readOnlyAnnotations("List Libraries"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, listLibrariesOutput, error) {
		libs, err := s.backend.ListLibraries(ctx)
		if err != nil {
			return toolError(err), listLibrariesOutput{}, nil
		}
		if libs == nil {
			libs = []LibraryInfo{}
		}
		return nil, listLibrariesOutput{Libraries: libs}, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_library_stats",
		Description: "Get overview statistics for a library: total items, untagged count, uncategorized count, trash count, total byte size, and top dominant colors.",
		Annotations: readOnlyAnnotations("Get Library Stats"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in libraryInput) (*mcp.CallToolResult, *LibraryStats, error) {
		stats, err := s.backend.GetLibraryStats(ctx, in.Library)
		if err != nil {
			return toolError(err), nil, nil
		}
		return nil, stats, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "list_folders",
		Description: "Return the full folder hierarchy tree (IDs, names, parent IDs, item counts, children) for a library.",
		Annotations: readOnlyAnnotations("List Folders"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in libraryInput) (*mcp.CallToolResult, any, error) {
		folders, err := s.backend.ListFolders(ctx, in.Library)
		if err != nil {
			return toolError(err), nil, nil
		}
		if folders == nil {
			folders = []FolderInfo{}
		}
		return jsonToolResult(listFoldersOutput{Folders: folders})
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "list_tags",
		Description: "List all tags with item counts in a library, optionally filtered by a substring.",
		Annotations: readOnlyAnnotations("List Tags"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listTagsInput) (*mcp.CallToolResult, listTagsOutput, error) {
		tags, err := s.backend.ListTags(ctx, in.Library, in.Query)
		if err != nil {
			return toolError(err), listTagsOutput{}, nil
		}
		if tags == nil {
			tags = []TagInfo{}
		}
		return nil, listTagsOutput{Tags: tags}, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "search_items",
		Description: "Search and filter library items using Bowerbird query syntax and/or structured filters. Returns paginated lightweight summaries.",
		Annotations: readOnlyAnnotations("Search Items"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in searchItemsInput) (*mcp.CallToolResult, *SearchResult, error) {
		limit := in.Limit
		if limit <= 0 {
			limit = DefaultPageLimit
		}
		if limit > MaxPageLimit {
			limit = MaxPageLimit
		}
		offset := in.Offset
		if offset < 0 {
			offset = 0
		}
		res, err := s.backend.SearchItems(ctx, SearchParams{
			Library:           in.Library,
			Query:             in.Query,
			Text:              in.Text,
			Tags:              in.Tags,
			FolderID:          in.FolderID,
			IncludeSubfolders: in.IncludeSubfolders,
			Types:             in.Types,
			Color:             in.Color,
			Orientation:       in.Orientation,
			Size:              in.Size,
			Rating:            in.Rating,
			Unrated:           in.Unrated,
			Untagged:          in.Untagged,
			Uncategorized:     in.Uncategorized,
			Has:               in.Has,
			No:                in.No,
			InTrash:           in.InTrash,
			Sort:              in.Sort,
			Offset:            offset,
			Limit:             limit,
		})
		if err != nil {
			return toolError(err), nil, nil
		}
		if res.Items == nil {
			res.Items = []ItemSummary{}
		}
		return nil, res, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_random_items",
		Description: "Draw one or more distinct random items from a library (optionally filtered by query, tags, folder, types, color, orientation, size, or rating) and return their full metadata. Pass library to pick from a specific library; call get_item_image on a returned ID to view the image.",
		Annotations: &mcp.ToolAnnotations{
			Title:           "Get Random Items",
			ReadOnlyHint:    true,
			DestructiveHint: boolPtr(false),
			IdempotentHint:  false,
			OpenWorldHint:   boolPtr(false),
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getRandomItemsInput) (*mcp.CallToolResult, *RandomItemsResult, error) {
		count := in.Count
		if count <= 0 {
			count = 1
		}
		if count > MaxRandomItems {
			count = MaxRandomItems
		}
		res, err := s.backend.GetRandomItems(ctx, RandomItemsParams{
			Library:           in.Library,
			Count:             count,
			Query:             in.Query,
			Text:              in.Text,
			Tags:              in.Tags,
			FolderID:          in.FolderID,
			IncludeSubfolders: in.IncludeSubfolders,
			Types:             in.Types,
			Color:             in.Color,
			Orientation:       in.Orientation,
			Size:              in.Size,
			Rating:            in.Rating,
			Unrated:           in.Unrated,
			Untagged:          in.Untagged,
			Uncategorized:     in.Uncategorized,
			Has:               in.Has,
			No:                in.No,
			InTrash:           in.InTrash,
			ExcludeIDs:        cleanNonEmpty(in.ExcludeIDs),
		})
		if err != nil {
			return toolError(err), nil, nil
		}
		if res.Items == nil {
			res.Items = []ItemDetail{}
		}
		return nil, res, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_items",
		Description: "Batch-fetch full metadata (note, URL, prompt, palette, EXIF, versions, variants, file path, libraryId, qualifiedId) for one or more item IDs. Supports raw IDs and library-qualified <libraryId>:<itemId> references (even across libraries).",
		Annotations: readOnlyAnnotations("Get Item Details"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getItemsInput) (*mcp.CallToolResult, getItemsOutput, error) {
		ids := cleanNonEmpty(in.ItemIDs)
		if len(ids) == 0 {
			return toolError(errors.New("item_ids must contain at least one ID")), getItemsOutput{}, nil
		}
		if len(ids) > MaxBatchItemFetch {
			return toolError(fmt.Errorf("item_ids exceeds maximum batch size of %d", MaxBatchItemFetch)), getItemsOutput{}, nil
		}
		items, missing, err := s.backend.GetItems(ctx, in.Library, ids)
		if err != nil {
			return toolError(err), getItemsOutput{}, nil
		}
		if items == nil {
			items = []ItemDetail{}
		}
		return nil, getItemsOutput{Items: items, MissingIDs: missing}, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_item_image",
		Description: "Load an item's thumbnail (default) or original image as multimodal ImageContent for visual inspection.",
		Annotations: readOnlyAnnotations("Get Item Image"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getItemImageInput) (*mcp.CallToolResult, any, error) {
		id := strings.TrimSpace(in.ItemID)
		if id == "" {
			return toolError(errors.New("item_id is required")), nil, nil
		}
		kind := strings.ToLower(strings.TrimSpace(in.Kind))
		if kind == "" {
			kind = "thumbnail"
		}
		if kind != "thumbnail" && kind != "original" {
			return toolError(errors.New("kind must be thumbnail or original")), nil, nil
		}
		img, err := s.backend.GetItemImage(ctx, in.Library, id, kind)
		if err != nil {
			return toolError(err), nil, nil
		}
		if len(img.Data) > MaxImageBytes {
			return toolError(fmt.Errorf("image size %d bytes exceeds limit of %d bytes; try kind=\"thumbnail\"", len(img.Data), MaxImageBytes)), nil, nil
		}
		metaText := fmt.Sprintf("item_id=%s kind=%s filename=%s mime=%s dimensions=%dx%d bytes=%d",
			id, img.Kind, img.Filename, img.MimeType, img.Width, img.Height, len(img.Data))
		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{Text: metaText},
				&mcp.ImageContent{Data: img.Data, MIMEType: img.MimeType},
			},
		}, nil, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_variant_group",
		Description: "Inspect a collection / page group (variant stack): returns the cover (primary) item and all ordered member pages.",
		Annotations: readOnlyAnnotations("Get Variant Group"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getVariantGroupInput) (*mcp.CallToolResult, *VariantGroup, error) {
		id := strings.TrimSpace(in.ItemID)
		if id == "" {
			return toolError(errors.New("item_id is required")), nil, nil
		}
		group, err := s.backend.GetVariantGroup(ctx, in.Library, id)
		if err != nil {
			return toolError(err), nil, nil
		}
		if group.Variants == nil {
			group.Variants = []ItemSummary{}
		}
		return nil, group, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "create_tag",
		Description: "Create a tag in the library if it does not already exist.",
		Annotations: writeAnnotations("Create Tag", false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createTagInput) (*mcp.CallToolResult, *TagInfo, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), nil, nil
		}
		name := strings.TrimSpace(in.Name)
		if name == "" {
			return toolError(errors.New("name is required")), nil, nil
		}
		tag, err := s.backend.CreateTag(ctx, in.Library, name)
		if err != nil {
			return toolError(err), nil, nil
		}
		return nil, tag, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "delete_tag",
		Description: "Delete a tag globally from the library and unlink it from all items. Disabled by default; requires enabling delete/trash permission in Bowerbird Settings -> MCP.",
		Annotations: writeAnnotations("Delete Tag", true, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in deleteTagInput) (*mcp.CallToolResult, statusOutput, error) {
		if err := s.requireTrash(); err != nil {
			return toolError(err), statusOutput{}, nil
		}
		name := strings.TrimSpace(in.Name)
		if name == "" {
			return toolError(errors.New("name is required")), statusOutput{}, nil
		}
		if err := s.backend.DeleteTag(ctx, in.Library, name); err != nil {
			return toolError(err), statusOutput{}, nil
		}
		return nil, statusOutput{OK: true, Message: "tag deleted"}, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "update_item_tags",
		Description: "Batch-update tags for one or more items. Supports add, remove, or set modes.",
		Annotations: writeAnnotations("Update Item Tags", false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateItemTagsInput) (*mcp.CallToolResult, statusOutput, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), statusOutput{}, nil
		}
		ids := cleanNonEmpty(in.ItemIDs)
		if len(ids) == 0 {
			return toolError(errors.New("item_ids is required")), statusOutput{}, nil
		}
		mode := strings.ToLower(strings.TrimSpace(in.Mode))
		if mode != "add" && mode != "remove" && mode != "set" {
			return toolError(errors.New("mode must be add, remove, or set")), statusOutput{}, nil
		}
		tags := cleanNonEmpty(in.Tags)
		if mode != "set" && len(tags) == 0 {
			return toolError(errors.New("tags must not be empty for add or remove mode")), statusOutput{}, nil
		}
		n, err := s.backend.UpdateItemTags(ctx, in.Library, ids, mode, tags)
		if err != nil {
			return toolError(err), statusOutput{}, nil
		}
		return nil, statusOutput{OK: true, Updated: n}, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "create_folder",
		Description: "Create a new folder at the library root or under a parent folder.",
		Annotations: writeAnnotations("Create Folder", false, false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createFolderInput) (*mcp.CallToolResult, any, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), nil, nil
		}
		name := strings.TrimSpace(in.Name)
		if name == "" {
			return toolError(errors.New("name is required")), nil, nil
		}
		folder, err := s.backend.CreateFolder(ctx, in.Library, name, strings.TrimSpace(in.ParentID))
		if err != nil {
			return toolError(err), nil, nil
		}
		return jsonToolResult(folder)
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "rename_folder",
		Description: "Rename an existing folder.",
		Annotations: writeAnnotations("Rename Folder", false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in renameFolderInput) (*mcp.CallToolResult, statusOutput, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), statusOutput{}, nil
		}
		if strings.TrimSpace(in.FolderID) == "" || strings.TrimSpace(in.Name) == "" {
			return toolError(errors.New("folder_id and name are required")), statusOutput{}, nil
		}
		if err := s.backend.RenameFolder(ctx, in.Library, strings.TrimSpace(in.FolderID), strings.TrimSpace(in.Name)); err != nil {
			return toolError(err), statusOutput{}, nil
		}
		return nil, statusOutput{OK: true, Updated: 1}, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "move_folder",
		Description: "Move a folder under another parent folder, or to the root when parent_id is empty.",
		Annotations: writeAnnotations("Move Folder", false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in moveFolderInput) (*mcp.CallToolResult, statusOutput, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), statusOutput{}, nil
		}
		if strings.TrimSpace(in.FolderID) == "" {
			return toolError(errors.New("folder_id is required")), statusOutput{}, nil
		}
		if err := s.backend.MoveFolder(ctx, in.Library, strings.TrimSpace(in.FolderID), strings.TrimSpace(in.ParentID)); err != nil {
			return toolError(err), statusOutput{}, nil
		}
		return nil, statusOutput{OK: true, Updated: 1}, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "delete_folder",
		Description: "Delete a folder from the hierarchy. Items inside are not deleted from the library. Disabled by default; requires enabling delete/trash permission in Bowerbird Settings -> MCP.",
		Annotations: writeAnnotations("Delete Folder", true, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in deleteFolderInput) (*mcp.CallToolResult, statusOutput, error) {
		if err := s.requireTrash(); err != nil {
			return toolError(err), statusOutput{}, nil
		}
		if strings.TrimSpace(in.FolderID) == "" {
			return toolError(errors.New("folder_id is required")), statusOutput{}, nil
		}
		if err := s.backend.DeleteFolder(ctx, in.Library, strings.TrimSpace(in.FolderID)); err != nil {
			return toolError(err), statusOutput{}, nil
		}
		return nil, statusOutput{OK: true, Updated: 1}, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "update_item_folders",
		Description: "Batch-update folder memberships for one or more items. Supports add, remove, set, and move modes.",
		Annotations: writeAnnotations("Update Item Folders", false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateItemFoldersInput) (*mcp.CallToolResult, statusOutput, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), statusOutput{}, nil
		}
		ids := cleanNonEmpty(in.ItemIDs)
		if len(ids) == 0 {
			return toolError(errors.New("item_ids is required")), statusOutput{}, nil
		}
		mode := strings.ToLower(strings.TrimSpace(in.Mode))
		folderIDs := cleanNonEmpty(in.FolderIDs)
		fromID := strings.TrimSpace(in.FromFolderID)
		toID := strings.TrimSpace(in.ToFolderID)
		switch mode {
		case "add", "remove":
			if len(folderIDs) == 0 {
				return toolError(errors.New("folder_ids must not be empty for add or remove mode")), statusOutput{}, nil
			}
		case "set":
		case "move":
			if fromID == "" || toID == "" {
				return toolError(errors.New("from_folder_id and to_folder_id are required for move mode")), statusOutput{}, nil
			}
		default:
			return toolError(errors.New("mode must be add, remove, set, or move")), statusOutput{}, nil
		}
		n, err := s.backend.UpdateItemFolders(ctx, in.Library, ids, mode, folderIDs, fromID, toID)
		if err != nil {
			return toolError(err), statusOutput{}, nil
		}
		return nil, statusOutput{OK: true, Updated: n}, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "rename_item",
		Description: "Rename an item's display name.",
		Annotations: writeAnnotations("Rename Item", false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in renameItemInput) (*mcp.CallToolResult, *ItemSummary, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), nil, nil
		}
		if strings.TrimSpace(in.ItemID) == "" || strings.TrimSpace(in.Name) == "" {
			return toolError(errors.New("item_id and name are required")), nil, nil
		}
		updated, err := s.backend.RenameItem(ctx, in.Library, strings.TrimSpace(in.ItemID), strings.TrimSpace(in.Name))
		if err != nil {
			return toolError(err), nil, nil
		}
		return nil, updated, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "update_item_metadata",
		Description: "Partially update an item's note, URL, rating (0-5), prompt, or favorite state. Omitted fields remain unchanged.",
		Annotations: writeAnnotations("Update Item Metadata", false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateItemMetadataInput) (*mcp.CallToolResult, *ItemDetail, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), nil, nil
		}
		id := strings.TrimSpace(in.ItemID)
		if id == "" {
			return toolError(errors.New("item_id is required")), nil, nil
		}
		if in.Rating != nil && (*in.Rating < 0 || *in.Rating > 5) {
			return toolError(errors.New("rating must be between 0 and 5")), nil, nil
		}
		if in.Note == nil && in.URL == nil && in.Rating == nil && in.Prompt == nil && in.Favorite == nil {
			return toolError(errors.New("at least one metadata field must be provided")), nil, nil
		}
		updated, err := s.backend.UpdateItemMetadata(ctx, in.Library, id, MetadataPatch{
			Note:     in.Note,
			URL:      in.URL,
			Rating:   in.Rating,
			Prompt:   in.Prompt,
			Favorite: in.Favorite,
		})
		if err != nil {
			return toolError(err), nil, nil
		}
		return nil, updated, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "import_item",
		Description: "Import and save an image or media asset into the library from a local file_path, a remote url, or base64/data URI (e.g. AI-generated images). Supports setting name, prompt, note, source_url, rating, favorite, tags, folders, and optionally attaching to an existing collection (parent_id). Automatically deduplicates by SHA-256.",
		Annotations: writeAnnotations("Import Item", false, false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in importItemInput) (*mcp.CallToolResult, *ItemDetail, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), nil, nil
		}
		filePath := strings.TrimSpace(in.FilePath)
		rawURL := strings.TrimSpace(in.URL)
		b64 := strings.TrimSpace(in.Base64)
		sourceCount := 0
		if filePath != "" {
			sourceCount++
		}
		if rawURL != "" {
			sourceCount++
		}
		if b64 != "" {
			sourceCount++
		}
		if sourceCount == 0 {
			return toolError(errors.New("exactly one of file_path, url, or base64 is required")), nil, nil
		}
		if sourceCount > 1 {
			return toolError(errors.New("provide only one source: file_path, url, or base64")), nil, nil
		}
		rating := 0
		if in.Rating != nil {
			if *in.Rating < 0 || *in.Rating > 5 {
				return toolError(errors.New("rating must be between 0 and 5")), nil, nil
			}
			rating = *in.Rating
		}
		params := ImportItemParams{
			Library:   in.Library,
			FilePath:  filePath,
			URL:       rawURL,
			Base64:    b64,
			Filename:  strings.TrimSpace(in.Filename),
			Name:      strings.TrimSpace(in.Name),
			Note:      in.Note,
			SourceURL: strings.TrimSpace(in.SourceURL),
			Prompt:    in.Prompt,
			Rating:    rating,
			Favorite:  in.Favorite,
			Tags:      cleanNonEmpty(in.Tags),
			FolderIDs: cleanNonEmpty(in.FolderIDs),
			Headers:   in.Headers,
			ParentID:  strings.TrimSpace(in.ParentID),
		}
		in.Base64 = ""
		b64 = ""
		imported, err := s.backend.ImportItem(ctx, params)
		params.Base64 = ""
		if err != nil {
			return toolError(err), nil, nil
		}
		return nil, imported, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "import_items",
		Description: "Batch-import up to 50 images or media assets into Bowerbird in one call (bounded concurrency, partial success with per-item results). Supports shared defaults (library, tags, folder_ids, note, prompt, rating, favorite, parent_id) and optional group_as_collection=true to link imported items into a collection / page group. Prefer file_path or url for large batches.",
		Annotations: writeAnnotations("Batch Import Items", false, false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in importItemsInput) (*mcp.CallToolResult, *BatchImportResult, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), nil, nil
		}
		if len(in.Items) == 0 {
			return toolError(errors.New("items must contain at least one entry")), nil, nil
		}
		if len(in.Items) > MaxBatchImportItems {
			return toolError(fmt.Errorf("items exceeds maximum batch size of %d", MaxBatchImportItems)), nil, nil
		}
		defaultRating := 0
		if in.Rating != nil {
			if *in.Rating < 0 || *in.Rating > 5 {
				return toolError(errors.New("rating must be between 0 and 5")), nil, nil
			}
			defaultRating = *in.Rating
		}
		items := make([]ImportItemParams, len(in.Items))
		for i := range in.Items {
			it := &in.Items[i]
			rating := defaultRating
			if it.Rating != nil {
				if *it.Rating < 0 || *it.Rating > 5 {
					return toolError(fmt.Errorf("item[%d]: rating must be between 0 and 5", i)), nil, nil
				}
				rating = *it.Rating
			}
			items[i] = ImportItemParams{
				Library:   strings.TrimSpace(it.Library),
				FilePath:  strings.TrimSpace(it.FilePath),
				URL:       strings.TrimSpace(it.URL),
				Base64:    strings.TrimSpace(it.Base64),
				Filename:  strings.TrimSpace(it.Filename),
				Name:      strings.TrimSpace(it.Name),
				Note:      it.Note,
				SourceURL: strings.TrimSpace(it.SourceURL),
				Prompt:    it.Prompt,
				Rating:    rating,
				Favorite:  it.Favorite,
				Tags:      cleanNonEmpty(it.Tags),
				FolderIDs: cleanNonEmpty(it.FolderIDs),
				Headers:   it.Headers,
				ParentID:  strings.TrimSpace(it.ParentID),
			}
			it.Base64 = ""
		}
		res, err := s.backend.ImportItems(ctx, BatchImportParams{
			Defaults: BatchImportDefaults{
				Library:   strings.TrimSpace(in.Library),
				Note:      in.Note,
				SourceURL: strings.TrimSpace(in.SourceURL),
				Prompt:    in.Prompt,
				Rating:    defaultRating,
				Favorite:  in.Favorite,
				Tags:      cleanNonEmpty(in.Tags),
				FolderIDs: cleanNonEmpty(in.FolderIDs),
				ParentID:  strings.TrimSpace(in.ParentID),
			},
			Items:             items,
			GroupAsCollection: in.GroupAsCollection,
		})
		for i := range items {
			items[i].Base64 = ""
		}
		if err != nil {
			return toolError(err), nil, nil
		}
		return nil, res, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "batch_update_items",
		Description: "Batch-update up to 200 items with distinct per-item patches (name, note, url, rating, prompt, favorite, add/remove/set tags, add/remove/set folder_ids) in a single call. Supports raw IDs and library-qualified <libraryId>:<itemId> references (even across libraries).",
		Annotations: writeAnnotations("Batch Update Items", false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in batchUpdateItemsInput) (*mcp.CallToolResult, *BatchUpdateItemsResult, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), nil, nil
		}
		if len(in.Updates) == 0 {
			return toolError(errors.New("updates must contain at least one entry")), nil, nil
		}
		if len(in.Updates) > MaxBatchUpdateItems {
			return toolError(fmt.Errorf("updates exceeds maximum batch size of %d", MaxBatchUpdateItems)), nil, nil
		}
		patches := make([]BatchUpdateItemPatch, len(in.Updates))
		for i, u := range in.Updates {
			id := strings.TrimSpace(u.ItemID)
			if id == "" {
				return toolError(fmt.Errorf("updates[%d]: item_id is required", i)), nil, nil
			}
			if u.Rating != nil && (*u.Rating < 0 || *u.Rating > 5) {
				return toolError(fmt.Errorf("updates[%d]: rating must be between 0 and 5", i)), nil, nil
			}
			patches[i] = BatchUpdateItemPatch{
				ItemID:         id,
				Name:           u.Name,
				Note:           u.Note,
				URL:            u.URL,
				Rating:         u.Rating,
				Prompt:         u.Prompt,
				Favorite:       u.Favorite,
				AddTags:        cleanNonEmpty(u.AddTags),
				RemoveTags:     cleanNonEmpty(u.RemoveTags),
				SetTags:        cleanNonEmpty(u.SetTags),
				HasSetTags:     u.SetTags != nil,
				AddFolderIDs:   cleanNonEmpty(u.AddFolderIDs),
				RemoveFolderID: cleanNonEmpty(u.RemoveFolderIDs),
				SetFolderIDs:   cleanNonEmpty(u.SetFolderIDs),
				HasSetFolders:  u.SetFolderIDs != nil,
			}
		}
		res, err := s.backend.BatchUpdateItems(ctx, BatchUpdateItemsParams{
			Library: strings.TrimSpace(in.Library),
			Updates: patches,
		})
		if err != nil {
			return toolError(err), nil, nil
		}
		return nil, res, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "link_variants",
		Description: "Attach one or more items as pages/members of a collection (page group / variant stack) under a cover primary item.",
		Annotations: writeAnnotations("Link Variants", false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in linkVariantsInput) (*mcp.CallToolResult, *ItemDetail, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), nil, nil
		}
		parentID := strings.TrimSpace(in.ParentID)
		variantIDs := cleanNonEmpty(in.VariantIDs)
		if parentID == "" || len(variantIDs) == 0 {
			return toolError(errors.New("parent_id and variant_ids are required")), nil, nil
		}
		updated, err := s.backend.LinkVariants(ctx, in.Library, parentID, variantIDs)
		if err != nil {
			return toolError(err), nil, nil
		}
		return nil, updated, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "unlink_variant",
		Description: "Remove a page/member item from its collection (page group / variant stack) without deleting the item.",
		Annotations: writeAnnotations("Unlink Variant", false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in unlinkVariantInput) (*mcp.CallToolResult, *ItemDetail, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), nil, nil
		}
		parentID := strings.TrimSpace(in.ParentID)
		variantID := strings.TrimSpace(in.VariantID)
		if parentID == "" || variantID == "" {
			return toolError(errors.New("parent_id and variant_id are required")), nil, nil
		}
		updated, err := s.backend.UnlinkVariant(ctx, in.Library, parentID, variantID)
		if err != nil {
			return toolError(err), nil, nil
		}
		return nil, updated, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "set_primary_variant",
		Description: "Promote a member item to become the cover (primary item) of its collection (page group / variant stack).",
		Annotations: writeAnnotations("Set Primary Variant", false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in setPrimaryVariantInput) (*mcp.CallToolResult, *ItemDetail, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), nil, nil
		}
		parentID := strings.TrimSpace(in.ParentID)
		newPrimaryID := strings.TrimSpace(in.NewPrimaryID)
		if parentID == "" || newPrimaryID == "" {
			return toolError(errors.New("parent_id and new_primary_id are required")), nil, nil
		}
		updated, err := s.backend.SetPrimaryVariant(ctx, in.Library, parentID, newPrimaryID)
		if err != nil {
			return toolError(err), nil, nil
		}
		return nil, updated, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "reorder_variants",
		Description: "Set the exact page order of an existing collection (page group / variant stack). The first item in ordered_ids becomes the cover (primary item).",
		Annotations: writeAnnotations("Reorder Variants", false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in reorderVariantsInput) (*mcp.CallToolResult, *VariantGroup, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), nil, nil
		}
		itemID := strings.TrimSpace(in.ItemID)
		orderedIDs := cleanNonEmpty(in.OrderedIDs)
		if itemID == "" || len(orderedIDs) == 0 {
			return toolError(errors.New("item_id and ordered_ids are required")), nil, nil
		}
		group, err := s.backend.ReorderVariants(ctx, in.Library, itemID, orderedIDs)
		if err != nil {
			return toolError(err), nil, nil
		}
		if group.Variants == nil {
			group.Variants = []ItemSummary{}
		}
		return nil, group, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "set_variant_group",
		Description: "Create or configure a collection (page group / variant stack) from item_ids in a single call, setting its cover (cover_id or first item) and exact page order. Set replace=true to remove other members not listed.",
		Annotations: writeAnnotations("Set Variant Group", false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in setVariantGroupInput) (*mcp.CallToolResult, *VariantGroup, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), nil, nil
		}
		itemIDs := cleanNonEmpty(in.ItemIDs)
		if len(itemIDs) < 2 {
			return toolError(errors.New("item_ids must contain at least 2 distinct item IDs")), nil, nil
		}
		group, err := s.backend.SetVariantGroup(ctx, in.Library, itemIDs, strings.TrimSpace(in.CoverID), in.Replace)
		if err != nil {
			return toolError(err), nil, nil
		}
		if group.Variants == nil {
			group.Variants = []ItemSummary{}
		}
		return nil, group, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "trash_items",
		Description: "Move one or more items to the Trash (recoverable via restore_items; permanent deletion and emptying Trash are never exposed). Requires the special Move to Trash permission in Bowerbird Settings -> MCP.",
		Annotations: writeAnnotations("Trash Items", true, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in itemIDsInput) (*mcp.CallToolResult, statusOutput, error) {
		if err := s.requireTrash(); err != nil {
			return toolError(err), statusOutput{}, nil
		}
		ids := cleanNonEmpty(in.ItemIDs)
		if len(ids) == 0 {
			return toolError(errors.New("item_ids is required")), statusOutput{}, nil
		}
		n, err := s.backend.TrashItems(ctx, in.Library, ids)
		if err != nil {
			return toolError(err), statusOutput{}, nil
		}
		return nil, statusOutput{OK: true, Updated: n}, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "restore_items",
		Description: "Restore one or more trashed items back into the library.",
		Annotations: writeAnnotations("Restore Items", false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in itemIDsInput) (*mcp.CallToolResult, statusOutput, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), statusOutput{}, nil
		}
		ids := cleanNonEmpty(in.ItemIDs)
		if len(ids) == 0 {
			return toolError(errors.New("item_ids is required")), statusOutput{}, nil
		}
		n, err := s.backend.RestoreItems(ctx, in.Library, ids)
		if err != nil {
			return toolError(err), statusOutput{}, nil
		}
		return nil, statusOutput{OK: true, Updated: n}, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "set_workspace_view",
		Description: "Navigate a Bowerbird desktop window (active window by default, or pass window_key from list_windows) to a view, folder, search query, selection, or preview so the user can visually inspect items.",
		Annotations: writeAnnotations("Set Workspace View", false, true),
	}, func(_ context.Context, _ *mcp.CallToolRequest, in setWorkspaceViewInput) (*mcp.CallToolResult, *WorkspaceContext, error) {
		if s.backend == nil || s.backend.WorkspaceBridge() == nil {
			return toolError(ErrWorkspaceInactive), nil, nil
		}
		selectIDs := make([]string, 0, len(in.SelectItemIDs))
		for _, raw := range cleanNonEmpty(in.SelectItemIDs) {
			_, id := ParseItemRef(raw)
			if id != "" {
				selectIDs = append(selectIDs, id)
			}
		}
		previewID := strings.TrimSpace(in.OpenPreviewItemID)
		if previewID != "" {
			_, previewID = ParseItemRef(previewID)
		}
		ctxSnap, err := s.backend.WorkspaceBridge().SetWorkspaceView(WorkspaceViewUpdate{
			WindowKey:         strings.TrimSpace(in.WindowKey),
			Nav:               strings.TrimSpace(in.Nav),
			FolderID:          strings.TrimSpace(in.FolderID),
			SearchQuery:       in.SearchQuery,
			SelectItemIDs:     selectIDs,
			ClearSelection:    in.ClearSelection,
			OpenPreviewItemID: previewID,
			ClosePreview:      in.ClosePreview,
		})
		if err != nil {
			return toolError(err), nil, nil
		}
		return nil, ctxSnap, nil
	})

	type listCanvasesOutput struct {
		Canvases []CanvasSummary `json:"canvases"`
	}
	type getCanvasStateInput struct {
		Library               string `json:"library,omitempty" jsonschema:"Optional target library ID or directory path. Defaults to the active library."`
		WindowKey             string `json:"window_key,omitempty" jsonschema:"Optional window key returned by list_windows. Defaults to the active window."`
		CanvasID              string `json:"canvas_id,omitempty" jsonschema:"Optional canvas ID. Omit to inspect the canvas currently open in the desktop workspace."`
		IncludeAnnotatedImage bool   `json:"include_annotated_image,omitempty" jsonschema:"When true, also return a PNG image of the currently selected canvas node with its brush annotations composited on top."`
	}
	type createCanvasInput struct {
		Library string   `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
		Name    string   `json:"name" jsonschema:"Name of the new infinite canvas."`
		ItemIDs []string `json:"item_ids,omitempty" jsonschema:"Optional existing library item IDs to place onto the new canvas immediately."`
	}
	type addToCanvasInput struct {
		Library  string   `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
		CanvasID string   `json:"canvas_id,omitempty" jsonschema:"Optional canvas ID. Omit to add to the currently open canvas."`
		ItemIDs  []string `json:"item_ids" jsonschema:"One or more existing library item IDs to place onto the canvas."`
	}
	type importToCanvasInput struct {
		Library    string   `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
		CanvasID   string   `json:"canvas_id,omitempty" jsonschema:"Optional canvas ID. Omit to add to the currently open canvas (or create one if none is open)."`
		FilePath   string   `json:"file_path,omitempty" jsonschema:"Absolute path to a local image file. Provide exactly one of file_path, url, or base64."`
		URL        string   `json:"url,omitempty" jsonschema:"Remote http/https media URL to download and import."`
		Base64     string   `json:"base64,omitempty" jsonschema:"Base64-encoded image bytes or data URI."`
		Filename   string   `json:"filename,omitempty" jsonschema:"Optional filename with extension (recommended for base64)."`
		Name       string   `json:"name,omitempty" jsonschema:"Optional display name for the imported item."`
		Note       string   `json:"note,omitempty" jsonschema:"Optional note or description."`
		Prompt     string   `json:"prompt,omitempty" jsonschema:"Optional generation prompt."`
		Tags       []string `json:"tags,omitempty" jsonschema:"Optional tags to attach."`
		FolderIDs  []string `json:"folder_ids,omitempty" jsonschema:"Optional folder IDs."`
		X          *float64 `json:"x,omitempty" jsonschema:"Optional X world coordinate on the canvas."`
		Y          *float64 `json:"y,omitempty" jsonschema:"Optional Y world coordinate on the canvas."`
		PlaceRight string   `json:"place_right_of,omitempty" jsonschema:"Optional canvas node ID or item ID to place the new item neatly to the right of."`
	}
	type createCanvasVersionInput struct {
		Library      string   `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
		CanvasID     string   `json:"canvas_id,omitempty" jsonschema:"Optional canvas ID. Omit to use the currently open canvas."`
		TargetItemID string   `json:"target_item_id,omitempty" jsonschema:"Target item ID to bind the new version to. Omit to use the currently selected canvas node's item."`
		NewItemID    string   `json:"new_item_id,omitempty" jsonschema:"Optional existing library item ID to bind as a new version (instead of importing a new file)."`
		FilePath     string   `json:"file_path,omitempty" jsonschema:"Absolute path to the new version image file."`
		URL          string   `json:"url,omitempty" jsonschema:"Remote http/https URL of the new version image."`
		Base64       string   `json:"base64,omitempty" jsonschema:"Base64-encoded image bytes or data URI of the new version."`
		Filename     string   `json:"filename,omitempty" jsonschema:"Optional filename with extension."`
		Name         string   `json:"name,omitempty" jsonschema:"Optional display name for the new version."`
		Note         string   `json:"note,omitempty" jsonschema:"Optional note describing this version."`
		Prompt       string   `json:"prompt,omitempty" jsonschema:"Optional prompt used to generate this version."`
		Tags         []string `json:"tags,omitempty" jsonschema:"Optional tags for the new version."`
		FolderIDs    []string `json:"folder_ids,omitempty" jsonschema:"Optional folder IDs."`
		AddToCanvas  *bool    `json:"add_to_canvas,omitempty" jsonschema:"When true (default), place the new version node onto the canvas next to the target node."`
		PlaceNearID  string   `json:"place_near_id,omitempty" jsonschema:"Optional canvas node ID or item ID to place the new version next to."`
	}

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "list_canvases",
		Description: "List all infinite canvases stored in the active (or specified) Bowerbird library SQLite database.",
		Annotations: readOnlyAnnotations("List Canvases"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in libraryInput) (*mcp.CallToolResult, listCanvasesOutput, error) {
		list, err := s.backend.ListCanvases(ctx, in.Library)
		if err != nil {
			return toolError(err), listCanvasesOutput{}, nil
		}
		return nil, listCanvasesOutput{Canvases: list}, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_canvas_state",
		Description: "Read the currently open (or specified) infinite canvas, including the exact currently selected node(s), their library item metadata, variant counts, and any brush strokes painted on them. Set include_annotated_image=true to also receive a PNG with the user's brush annotations composited onto the selected image.",
		Annotations: readOnlyAnnotations("Get Canvas State"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getCanvasStateInput) (*mcp.CallToolResult, any, error) {
		var state *CanvasState
		var err error
		if strings.TrimSpace(in.CanvasID) == "" && s.backend.WorkspaceBridge() != nil {
			state, err = s.backend.WorkspaceBridge().GetCanvasState(strings.TrimSpace(in.WindowKey))
			if err != nil {
				return toolError(err), nil, nil
			}
			if state != nil && state.CanvasID != "" {
				if full, fErr := s.backend.GetCanvas(ctx, in.Library, state.CanvasID); fErr == nil && full != nil {
					full.WindowKey = state.WindowKey
					full.Camera = state.Camera
					full.Viewport = state.Viewport
					full.SelectedEdgeID = state.SelectedEdgeID
					full.SelectedNodeIDs = state.SelectedNodeIDs
					selSet := make(map[string]bool, len(state.SelectedNodeIDs))
					for _, id := range state.SelectedNodeIDs {
						selSet[id] = true
					}
					full.SelectedNodes = nil
					for _, n := range full.Nodes {
						if selSet[n.ID] {
							full.SelectedNodes = append(full.SelectedNodes, n)
						}
					}
					state = full
				}
			}
		} else {
			state, err = s.backend.GetCanvas(ctx, in.Library, strings.TrimSpace(in.CanvasID))
			if err != nil {
				return toolError(err), nil, nil
			}
		}
		if state == nil {
			return toolError(errors.New("no canvas is currently open in the workspace")), nil, nil
		}
		b, err := json.Marshal(state)
		if err != nil {
			return toolError(err), nil, nil
		}
		contents := []mcp.Content{&mcp.TextContent{Text: string(b)}}
		if in.IncludeAnnotatedImage && len(state.SelectedNodeIDs) > 0 {
			if img, imgErr := s.backend.GetAnnotatedNodeImage(ctx, in.Library, state.CanvasID, state.SelectedNodeIDs[0]); imgErr == nil && img != nil && len(img.Data) > 0 {
				contents = append(contents, &mcp.ImageContent{
					Data:     img.Data,
					MIMEType: img.MimeType,
				})
			}
		}
		return &mcp.CallToolResult{Content: contents}, nil, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "create_canvas",
		Description: "Create a new pure-data infinite canvas in SQLite, optionally pre-populated with existing library items. Never modifies or deletes files.",
		Annotations: writeAnnotations("Create Canvas", false, false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createCanvasInput) (*mcp.CallToolResult, *CanvasState, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), nil, nil
		}
		state, err := s.backend.CreateCanvas(ctx, in.Library, strings.TrimSpace(in.Name), cleanNonEmpty(in.ItemIDs))
		if err != nil {
			return toolError(err), nil, nil
		}
		return nil, state, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "add_to_canvas",
		Description: "Place existing library item(s) onto the active (or specified) infinite canvas without deleting or moving files.",
		Annotations: writeAnnotations("Add Items to Canvas", false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in addToCanvasInput) (*mcp.CallToolResult, *CanvasAddResult, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), nil, nil
		}
		ids := cleanNonEmpty(in.ItemIDs)
		if len(ids) == 0 {
			return toolError(errors.New("item_ids is required")), nil, nil
		}
		res, err := s.backend.AddItemsToCanvas(ctx, in.Library, strings.TrimSpace(in.CanvasID), ids)
		if err != nil {
			return toolError(err), nil, nil
		}
		return nil, res, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "import_to_canvas",
		Description: "Import a new image/media asset into the Bowerbird library and immediately display it on the active (or specified) infinite canvas. Purely additive: never deletes any file.",
		Annotations: writeAnnotations("Import to Canvas", false, false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in importToCanvasInput) (*mcp.CallToolResult, *CanvasAddResult, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), nil, nil
		}
		res, err := s.backend.ImportItemToCanvas(ctx, CanvasImportParams{
			Library:    in.Library,
			CanvasID:   strings.TrimSpace(in.CanvasID),
			FilePath:   strings.TrimSpace(in.FilePath),
			URL:        strings.TrimSpace(in.URL),
			Base64:     in.Base64,
			Filename:   strings.TrimSpace(in.Filename),
			Name:       strings.TrimSpace(in.Name),
			Note:       in.Note,
			Prompt:     in.Prompt,
			Tags:       in.Tags,
			FolderIDs:  in.FolderIDs,
			X:          in.X,
			Y:          in.Y,
			PlaceRight: strings.TrimSpace(in.PlaceRight),
		})
		if err != nil {
			return toolError(err), nil, nil
		}
		return nil, res, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "create_canvas_item_version",
		Description: "Save a new version image into the library (or use an existing new_item_id), bind it together with the selected/target canvas item as a variant group without deleting any existing file, and optionally place it right next to the target node on the infinite canvas.",
		Annotations: writeAnnotations("Create Canvas Item Version", false, false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createCanvasVersionInput) (*mcp.CallToolResult, *CanvasVersionResult, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), nil, nil
		}
		addToCanvas := true
		if in.AddToCanvas != nil {
			addToCanvas = *in.AddToCanvas
		}
		res, err := s.backend.CreateCanvasItemVersion(ctx, CanvasVersionParams{
			Library:     in.Library,
			CanvasID:    strings.TrimSpace(in.CanvasID),
			TargetID:    strings.TrimSpace(in.TargetItemID),
			NewItemID:   strings.TrimSpace(in.NewItemID),
			FilePath:    strings.TrimSpace(in.FilePath),
			URL:         strings.TrimSpace(in.URL),
			Base64:      in.Base64,
			Filename:    strings.TrimSpace(in.Filename),
			Name:        strings.TrimSpace(in.Name),
			Note:        in.Note,
			Prompt:      in.Prompt,
			Tags:        in.Tags,
			FolderIDs:   in.FolderIDs,
			AddToCanvas: addToCanvas,
			PlaceNearID: strings.TrimSpace(in.PlaceNearID),
		})
		if err != nil {
			return toolError(err), nil, nil
		}
		return nil, res, nil
	})

	s.registerCanvasRenderTool()
	s.registerCollageTool()
}

func cleanNonEmpty(values []string) []string {
	out := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, raw := range values {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}
