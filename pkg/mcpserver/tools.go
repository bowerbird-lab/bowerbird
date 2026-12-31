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
	Library string `json:"library,omitempty" jsonschema:"Optional target library ID, name, or directory path. Defaults to the active library."`
}

type getLibraryStatsInput struct {
	Libraries []string `json:"libraries,omitempty" jsonschema:"Optional list of library IDs, names, or directory paths to inspect in one call. Omit to inspect the active library."`
}

type getLibraryStatsOutput struct {
	Stats []LibraryStats `json:"stats"`
}

type getSkillInput struct {
	Reference string `json:"reference,omitempty" jsonschema:"Optional plugin reference filename, relative path (references/<file>.md), MCP resource URI, or plugin ID to read a specific aggregated plugin skill."`
}

type skillReferenceSummary struct {
	PluginID    string   `json:"pluginId"`
	PluginName  string   `json:"pluginName,omitempty"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Path        string   `json:"path"`
	URI         string   `json:"uri"`
	Tools       []string `json:"tools,omitempty"`
}

type getSkillOutput struct {
	Name        string                  `json:"name"`
	URI         string                  `json:"uri"`
	Description string                  `json:"description"`
	Content     string                  `json:"content"`
	References  []skillReferenceSummary `json:"references,omitempty"`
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
	Library string `json:"library,omitempty" jsonschema:"Optional target library ID, name, or directory path. Defaults to the active library."`
	Query   string `json:"query,omitempty" jsonschema:"Optional case-insensitive substring filter for tag names."`
}

type listTagsOutput struct {
	Tags []TagInfo `json:"tags"`
}

type searchItemsInput struct {
	Library           string   `json:"library,omitempty" jsonschema:"Optional target library ID, name, or directory path. Defaults to the active library."`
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
	Query             string   `json:"query,omitempty" jsonschema:"Optional raw Bowerbird search query."`
	Text              string   `json:"text,omitempty" jsonschema:"Optional free-text filter matching name, filename, note, URL, prompt, and tags."`
	Tags              []string `json:"tags,omitempty" jsonschema:"Filter items that have all specified tag names."`
	FolderID          string   `json:"folder_id,omitempty" jsonschema:"Filter items belonging to this folder ID."`
	IncludeSubfolders bool     `json:"include_subfolders,omitempty" jsonschema:"When folder_id is set, include items in descendant folders as well."`
	Types             []string `json:"types,omitempty" jsonschema:"Filter by media category or file extension."`
	Color             string   `json:"color,omitempty" jsonschema:"Filter by perceptual color similarity using a #RRGGBB hex value."`
	Orientation       string   `json:"orientation,omitempty" jsonschema:"Filter by aspect orientation: landscape, portrait, or square."`
	Size              string   `json:"size,omitempty" jsonschema:"Filter by file size bucket: small, medium, or large."`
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
	Library string   `json:"library,omitempty" jsonschema:"Optional default library ID, name, or directory path. Qualified IDs (<libraryId>:<itemId>) route automatically."`
	ItemIDs []string `json:"item_ids" jsonschema:"List of item IDs to fetch full metadata for (1 to 100). Pass a single-element list for one item."`
}

type getItemsOutput struct {
	Items      []ItemDetail `json:"items"`
	MissingIDs []string     `json:"missingIds,omitempty"`
}

type getItemImagesInput struct {
	Library string   `json:"library,omitempty" jsonschema:"Optional default library ID, name, or directory path. Qualified IDs (<libraryId>:<itemId>) route automatically."`
	ItemIDs []string `json:"item_ids" jsonschema:"One or more item IDs to load images for (1 to 10). Pass a single-element list for one image."`
	Kind    string   `json:"kind,omitempty" jsonschema:"Image resolution to load: thumbnail (default, compact) or original."`
}

type getVariantGroupsInput struct {
	Library string   `json:"library,omitempty" jsonschema:"Optional default library ID, name, or directory path."`
	ItemIDs []string `json:"item_ids" jsonschema:"One or more item IDs (raw or <libraryId>:<itemId>) belonging to collections / variant stacks. Pass a single-element list for one group."`
}

type getVariantGroupsOutput struct {
	Groups []VariantGroupEntry `json:"groups"`
}

type tagNamesInput struct {
	Library string   `json:"library,omitempty" jsonschema:"Optional target library ID, name, or directory path."`
	Names   []string `json:"names" jsonschema:"One or more tag names. Pass a single-element list for one tag."`
}

type statusOutput struct {
	OK      bool   `json:"ok"`
	Updated int    `json:"updated,omitempty"`
	Message string `json:"message,omitempty"`
}

type updateItemTagsInput struct {
	Library string   `json:"library,omitempty" jsonschema:"Optional default library ID, name, or directory path."`
	ItemIDs []string `json:"item_ids" jsonschema:"One or more item IDs (raw or <libraryId>:<itemId>) to update."`
	Mode    string   `json:"mode" jsonschema:"Operation mode: add, remove, or set (replaces all tags on each item)."`
	Tags    []string `json:"tags" jsonschema:"Tag names to add, remove, or set."`
}

type createFolderEntry struct {
	Name     string `json:"name" jsonschema:"Name of the new folder."`
	ParentID string `json:"parent_id,omitempty" jsonschema:"Optional parent folder ID. Omit to create at the library root."`
}

type createFoldersInput struct {
	Library string              `json:"library,omitempty" jsonschema:"Optional target library ID, name, or directory path."`
	Folders []createFolderEntry `json:"folders" jsonschema:"One or more folders to create. Pass a single-element list for one folder."`
}

type updateFolderEntry struct {
	FolderID string  `json:"folder_id" jsonschema:"ID of the folder to rename and/or move."`
	Name     *string `json:"name,omitempty" jsonschema:"Optional new folder name."`
	ParentID *string `json:"parent_id,omitempty" jsonschema:"Optional new parent folder ID. Pass empty string to move to library root."`
}

type updateFoldersInput struct {
	Library string              `json:"library,omitempty" jsonschema:"Optional target library ID, name, or directory path."`
	Updates []updateFolderEntry `json:"updates" jsonschema:"One or more folder rename/move updates. Pass a single-element list for one folder."`
}

type deleteFoldersInput struct {
	Library   string   `json:"library,omitempty" jsonschema:"Optional target library ID, name, or directory path."`
	FolderIDs []string `json:"folder_ids" jsonschema:"One or more folder IDs to delete (items remain in the library). Pass a single-element list for one folder."`
}

type updateItemFoldersInput struct {
	Library      string   `json:"library,omitempty" jsonschema:"Optional default library ID, name, or directory path."`
	ItemIDs      []string `json:"item_ids" jsonschema:"One or more item IDs (raw or <libraryId>:<itemId>) to update."`
	Mode         string   `json:"mode" jsonschema:"Operation mode: add, remove, set (replaces all folders), or move (from_folder_id to to_folder_id)."`
	FolderIDs    []string `json:"folder_ids,omitempty" jsonschema:"Target folder IDs for add, remove, or set modes."`
	FromFolderID string   `json:"from_folder_id,omitempty" jsonschema:"Source folder ID when mode is move."`
	ToFolderID   string   `json:"to_folder_id,omitempty" jsonschema:"Destination folder ID when mode is move."`
}

type importItemInput struct {
	Library   string            `json:"library,omitempty" jsonschema:"Optional target library ID, name, or directory path. Defaults to top-level library or active library."`
	FilePath  string            `json:"file_path,omitempty" jsonschema:"Absolute path to a local image or media file to copy into the library. Provide exactly one of file_path, url, or base64."`
	URL       string            `json:"url,omitempty" jsonschema:"Remote http/https media URL (or data: URI) to download and save into the library. Provide exactly one of file_path, url, or base64."`
	Base64    string            `json:"base64,omitempty" jsonschema:"Base64-encoded image/media bytes or data:<mime>;base64,... URI. Provide exactly one of file_path, url, or base64."`
	Filename  string            `json:"filename,omitempty" jsonschema:"Optional filename with extension (recommended when using base64, e.g. hero.png)."`
	Name      string            `json:"name,omitempty" jsonschema:"Optional display name for the saved item."`
	Note      string            `json:"note,omitempty" jsonschema:"Optional note or description."`
	SourceURL string            `json:"source_url,omitempty" jsonschema:"Optional source webpage/reference URL to attach as metadata."`
	Prompt    string            `json:"prompt,omitempty" jsonschema:"Optional AI generation prompt used to create the image."`
	Rating    *int              `json:"rating,omitempty" jsonschema:"Optional star rating from 0 to 5."`
	Favorite  bool              `json:"favorite,omitempty" jsonschema:"When true, mark the imported item as favorite."`
	Tags      []string          `json:"tags,omitempty" jsonschema:"Optional tags to attach to the imported item."`
	FolderIDs []string          `json:"folder_ids,omitempty" jsonschema:"Optional folder IDs to place the imported item into."`
	Headers   map[string]string `json:"headers,omitempty" jsonschema:"Optional HTTP request headers when importing from url."`
	ParentID  string            `json:"parent_id,omitempty" jsonschema:"Optional existing item ID (raw or <libraryId>:<itemId>) to attach this imported item to as a page in its collection."`
}

type importItemsInput struct {
	Library           string            `json:"library,omitempty" jsonschema:"Optional default target library ID, name, or directory path for all items in the batch."`
	Tags              []string          `json:"tags,omitempty" jsonschema:"Optional default tags merged onto every imported item."`
	FolderIDs         []string          `json:"folder_ids,omitempty" jsonschema:"Optional default folder IDs merged onto every imported item."`
	SourceURL         string            `json:"source_url,omitempty" jsonschema:"Optional default source URL used when an item omits source_url."`
	Note              string            `json:"note,omitempty" jsonschema:"Optional default note used when an item omits note."`
	Prompt            string            `json:"prompt,omitempty" jsonschema:"Optional default AI generation prompt used when an item omits prompt."`
	Rating            *int              `json:"rating,omitempty" jsonschema:"Optional default star rating (0 to 5) used when an item omits rating."`
	Favorite          bool              `json:"favorite,omitempty" jsonschema:"When true, mark imported items as favorite unless overridden."`
	ParentID          string            `json:"parent_id,omitempty" jsonschema:"Optional existing item ID (raw or <libraryId>:<itemId>) to attach all imported items to as pages."`
	GroupAsCollection bool              `json:"group_as_collection,omitempty" jsonschema:"When true and at least 2 items succeed in the same library (with no parent_id), link them into a collection / page group with the first succeeded item as cover."`
	Items             []importItemInput `json:"items" jsonschema:"List of assets to import (1 to 50). Pass a single-element list to import one item."`
}

type updateItemEntry struct {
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
	LinkSyncMode    *string  `json:"link_sync_mode,omitempty" jsonschema:"For cross-library linked items only: bidirectional or local."`
}

type updateItemsInput struct {
	Library string            `json:"library,omitempty" jsonschema:"Optional default library ID, name, or directory path. Qualified item IDs (<libraryId>:<itemId>) automatically route to their library."`
	Updates []updateItemEntry `json:"updates" jsonschema:"List of per-item update patches (1 to 200). Pass a single-element list to update one item."`
}

type variantOperationEntry struct {
	Action       string   `json:"action" jsonschema:"Operation type: set (create/configure group from item_ids), link (attach variant_ids to parent_id), unlink (detach variant_ids from parent_id), set_primary (promote new_primary_id under parent_id), or reorder (set exact ordered_ids for item_id)."`
	ParentID     string   `json:"parent_id,omitempty" jsonschema:"Cover / primary item ID (for link, unlink, set_primary)."`
	ItemID       string   `json:"item_id,omitempty" jsonschema:"Any member item ID of the collection (for reorder)."`
	CoverID      string   `json:"cover_id,omitempty" jsonschema:"Optional cover item ID (for set; defaults to first in item_ids)."`
	NewPrimaryID string   `json:"new_primary_id,omitempty" jsonschema:"Member item ID to promote as cover (for set_primary)."`
	ItemIDs      []string `json:"item_ids,omitempty" jsonschema:"Two or more item IDs in desired page order (for set)."`
	VariantIDs   []string `json:"variant_ids,omitempty" jsonschema:"One or more member item IDs (for link or unlink)."`
	OrderedIDs   []string `json:"ordered_ids,omitempty" jsonschema:"Desired item IDs in order; first becomes cover (for reorder)."`
	Replace      bool     `json:"replace,omitempty" jsonschema:"When true with action=set, unlink existing members not listed in item_ids."`
}

type updateVariantGroupsInput struct {
	Library    string                  `json:"library,omitempty" jsonschema:"Optional default library ID, name, or directory path."`
	Operations []variantOperationEntry `json:"operations" jsonschema:"One or more collection / variant stack operations. Pass a single-element list for one operation."`
}

type transferItemsInput struct {
	SourceLibrary      string   `json:"source_library,omitempty" jsonschema:"Optional source library ID, name, or path. Defaults to active library or library embedded in qualified item_ids."`
	TargetLibrary      string   `json:"target_library" jsonschema:"Target library ID, name, or directory path."`
	ItemIDs            []string `json:"item_ids" jsonschema:"One or more item IDs (raw or <libraryId>:<itemId>) to transfer. Pass a single-element list for one item."`
	Action             string   `json:"action" jsonschema:"Transfer action: move, copy, or link (database-driven cross-library link without copying files)."`
	TargetFolderID     string   `json:"target_folder_id,omitempty" jsonschema:"Optional folder ID in the target library."`
	LinkSyncMode       string   `json:"link_sync_mode,omitempty" jsonschema:"Optional metadata sync mode for link action: bidirectional (default) or local."`
	MoveSourceBehavior string   `json:"move_source_behavior,omitempty" jsonschema:"Optional source handling for move action: trash (default, recoverable) or delete."`
}

type manageLibraryLinksInput struct {
	Library              string   `json:"library,omitempty" jsonschema:"Optional target library ID, name, or directory path. Defaults to the active library."`
	Action               string   `json:"action" jsonschema:"Link management action: scan (check all links), repair (auto-repair broken links), materialize (convert links to local copies), set_sync_mode (update link sync mode), or remove_broken (delete broken link records only)."`
	ItemIDs              []string `json:"item_ids,omitempty" jsonschema:"Optional linked item IDs (required for materialize and set_sync_mode; optional filter for repair and remove_broken)."`
	FallbackLibraryPaths []string `json:"fallback_library_paths,omitempty" jsonschema:"Optional library directories to search when action=repair."`
	SyncMode             string   `json:"sync_mode,omitempty" jsonschema:"Target sync mode when action=set_sync_mode: bidirectional or local."`
}

type itemIDsInput struct {
	Library string   `json:"library,omitempty" jsonschema:"Optional default library ID, name, or directory path."`
	ItemIDs []string `json:"item_ids" jsonschema:"One or more item IDs (raw or <libraryId>:<itemId>). Pass a single-element list for one item."`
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
		Description: "Return the bundled Bowerbird MCP skill markdown guide (including links to aggregated plugin skill references) or fetch a specific plugin reference via the optional reference parameter.",
		Annotations: readOnlyAnnotations("Get Bowerbird Skill"),
	}, func(_ context.Context, _ *mcp.CallToolRequest, in getSkillInput) (*mcp.CallToolResult, getSkillOutput, error) {
		refs := s.currentSkillRefs()
		reqRef := strings.TrimSpace(in.Reference)
		if reqRef != "" {
			needle := strings.ToLower(reqRef)
			for _, r := range refs {
				if strings.EqualFold(r.Filename, reqRef) ||
					strings.EqualFold(r.RelativePath(), reqRef) ||
					strings.EqualFold(r.URI(), reqRef) ||
					strings.EqualFold(r.PluginID, reqRef) ||
					strings.Contains(strings.ToLower(r.Filename), needle) {
					return nil, getSkillOutput{
						Name:        r.Name,
						URI:         r.URI(),
						Description: r.Description,
						Content:     r.Content,
					}, nil
				}
			}
			return toolError(fmt.Errorf("skill reference %q not found", reqRef)), getSkillOutput{}, nil
		}
		summaries := make([]skillReferenceSummary, 0, len(refs))
		for _, r := range refs {
			summaries = append(summaries, skillReferenceSummary{
				PluginID:    r.PluginID,
				PluginName:  r.PluginName,
				Name:        r.Name,
				Description: r.Description,
				Path:        r.RelativePath(),
				URI:         r.URI(),
				Tools:       r.Tools,
			})
		}
		return nil, getSkillOutput{
			Name:        skills.DefaultSkillName,
			URI:         skills.DefaultSkillURI,
			Description: skills.DefaultSkillDescription,
			Content:     s.currentSkillMarkdown(),
			References:  summaries,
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
		Description: "List the active Bowerbird library and recent/registered libraries available on this computer.",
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
		Description: "Get overview statistics for one or more libraries (omit libraries for the active library): total items, untagged count, uncategorized count, trash count, total byte size, and top dominant colors.",
		Annotations: readOnlyAnnotations("Get Library Stats"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getLibraryStatsInput) (*mcp.CallToolResult, getLibraryStatsOutput, error) {
		stats, err := s.backend.GetLibraryStats(ctx, cleanNonEmpty(in.Libraries))
		if err != nil {
			return toolError(err), getLibraryStatsOutput{}, nil
		}
		if stats == nil {
			stats = []LibraryStats{}
		}
		return nil, getLibraryStatsOutput{Stats: stats}, nil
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
		Description: "Search and filter library items using Bowerbird query syntax and/or structured filters. Returns paginated lightweight summaries including cross-library link status.",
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
		Description: "Draw one or more distinct random items from a library (optionally filtered) and return their full metadata. Call get_item_images with returned IDs to visually inspect them.",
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
		Description: "Batch-fetch full metadata (note, URL, prompt, palette, EXIF, versions, variants, cross-library link fields, file path, libraryId, qualifiedId) for one or more item IDs (pass 1 ID for a single item). Supports raw IDs and <libraryId>:<itemId> across libraries.",
		Annotations: readOnlyAnnotations("Get Items"),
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
		Name:        "get_item_images",
		Description: "Load thumbnails (default) or original images as multimodal ImageContent for one or more items (1 to 10; pass a single ID for one image). Supports raw IDs and <libraryId>:<itemId> across libraries.",
		Annotations: readOnlyAnnotations("Get Item Images"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getItemImagesInput) (*mcp.CallToolResult, any, error) {
		ids := cleanNonEmpty(in.ItemIDs)
		if len(ids) == 0 {
			return toolError(errors.New("item_ids must contain at least one ID")), nil, nil
		}
		if len(ids) > MaxBatchImageFetch {
			return toolError(fmt.Errorf("item_ids exceeds maximum batch size of %d", MaxBatchImageFetch)), nil, nil
		}
		kind := strings.ToLower(strings.TrimSpace(in.Kind))
		if kind == "" {
			kind = "thumbnail"
		}
		if kind != "thumbnail" && kind != "original" {
			return toolError(errors.New("kind must be thumbnail or original")), nil, nil
		}
		entries, err := s.backend.GetItemImages(ctx, in.Library, ids, kind)
		if err != nil {
			return toolError(err), nil, nil
		}
		content := make([]mcp.Content, 0, len(entries)*2)
		loaded := 0
		var totalBytes int
		for _, entry := range entries {
			if entry.Error != "" || entry.Image == nil {
				errMsg := entry.Error
				if errMsg == "" {
					errMsg = "image unavailable"
				}
				content = append(content, &mcp.TextContent{Text: fmt.Sprintf("item_id=%s error=%s", entry.ItemID, errMsg)})
				continue
			}
			img := entry.Image
			if len(img.Data) > MaxImageBytes {
				content = append(content, &mcp.TextContent{Text: fmt.Sprintf("item_id=%s error=image size %d bytes exceeds limit of %d bytes; try kind=\"thumbnail\"", entry.ItemID, len(img.Data), MaxImageBytes)})
				continue
			}
			totalBytes += len(img.Data)
			if totalBytes > MaxImageBytes*4 {
				content = append(content, &mcp.TextContent{Text: fmt.Sprintf("item_id=%s error=batch payload size limit exceeded; request fewer original images or use kind=\"thumbnail\"", entry.ItemID)})
				continue
			}
			metaText := fmt.Sprintf("item_id=%s kind=%s filename=%s mime=%s dimensions=%dx%d bytes=%d",
				entry.ItemID, img.Kind, img.Filename, img.MimeType, img.Width, img.Height, len(img.Data))
			content = append(content,
				&mcp.TextContent{Text: metaText},
				&mcp.ImageContent{Data: img.Data, MIMEType: img.MimeType},
			)
			loaded++
		}
		if loaded == 0 && len(entries) == 1 && entries[0].Error != "" {
			return toolError(errors.New(entries[0].Error)), nil, nil
		}
		return &mcp.CallToolResult{Content: content}, nil, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_variant_groups",
		Description: "Batch-inspect one or more collections / page groups (variant stacks): returns cover (primary) and ordered member pages for each requested item_id.",
		Annotations: readOnlyAnnotations("Get Variant Groups"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getVariantGroupsInput) (*mcp.CallToolResult, getVariantGroupsOutput, error) {
		ids := cleanNonEmpty(in.ItemIDs)
		if len(ids) == 0 {
			return toolError(errors.New("item_ids must contain at least one ID")), getVariantGroupsOutput{}, nil
		}
		if len(ids) > MaxBatchItemFetch {
			return toolError(fmt.Errorf("item_ids exceeds maximum batch size of %d", MaxBatchItemFetch)), getVariantGroupsOutput{}, nil
		}
		groups, err := s.backend.GetVariantGroups(ctx, in.Library, ids)
		if err != nil {
			return toolError(err), getVariantGroupsOutput{}, nil
		}
		if groups == nil {
			groups = []VariantGroupEntry{}
		}
		return nil, getVariantGroupsOutput{Groups: groups}, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "create_tags",
		Description: "Create one or more tags in the library if they do not already exist (pass 1 name for a single tag).",
		Annotations: writeAnnotations("Create Tags", false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in tagNamesInput) (*mcp.CallToolResult, *TagBatchResult, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), nil, nil
		}
		names := cleanNonEmpty(in.Names)
		if len(names) == 0 {
			return toolError(errors.New("names must contain at least one tag name")), nil, nil
		}
		res, err := s.backend.CreateTags(ctx, in.Library, names)
		if err != nil {
			return toolError(err), nil, nil
		}
		return nil, res, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "delete_tags",
		Description: "Delete one or more tags globally from the library and unlink them from all items. Requires enabling delete/trash permission in Bowerbird Settings -> MCP.",
		Annotations: writeAnnotations("Delete Tags", true, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in tagNamesInput) (*mcp.CallToolResult, *TagBatchResult, error) {
		if err := s.requireTrash(); err != nil {
			return toolError(err), nil, nil
		}
		names := cleanNonEmpty(in.Names)
		if len(names) == 0 {
			return toolError(errors.New("names must contain at least one tag name")), nil, nil
		}
		res, err := s.backend.DeleteTags(ctx, in.Library, names)
		if err != nil {
			return toolError(err), nil, nil
		}
		return nil, res, nil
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
		Name:        "create_folders",
		Description: "Create one or more folders at the library root or under parent folders (pass 1 entry for a single folder).",
		Annotations: writeAnnotations("Create Folders", false, false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createFoldersInput) (*mcp.CallToolResult, any, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), nil, nil
		}
		if len(in.Folders) == 0 {
			return toolError(errors.New("folders must contain at least one entry")), nil, nil
		}
		specs := make([]CreateFolderSpec, len(in.Folders))
		for i, f := range in.Folders {
			specs[i] = CreateFolderSpec{
				Name:     strings.TrimSpace(f.Name),
				ParentID: strings.TrimSpace(f.ParentID),
			}
		}
		res, err := s.backend.CreateFolders(ctx, in.Library, specs)
		if err != nil {
			return toolError(err), nil, nil
		}
		return jsonToolResult(res)
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "update_folders",
		Description: "Batch-rename and/or move one or more folders (pass 1 entry for a single folder; set parent_id=\"\" to move to root).",
		Annotations: writeAnnotations("Update Folders", false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateFoldersInput) (*mcp.CallToolResult, any, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), nil, nil
		}
		if len(in.Updates) == 0 {
			return toolError(errors.New("updates must contain at least one entry")), nil, nil
		}
		specs := make([]UpdateFolderSpec, len(in.Updates))
		for i, u := range in.Updates {
			specs[i] = UpdateFolderSpec{
				FolderID:    strings.TrimSpace(u.FolderID),
				Name:        u.Name,
				ParentID:    u.ParentID,
				HasParentID: u.ParentID != nil,
			}
		}
		res, err := s.backend.UpdateFolders(ctx, in.Library, specs)
		if err != nil {
			return toolError(err), nil, nil
		}
		return jsonToolResult(res)
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "delete_folders",
		Description: "Delete one or more folders from the hierarchy without deleting items inside. Requires enabling delete/trash permission in Bowerbird Settings -> MCP.",
		Annotations: writeAnnotations("Delete Folders", true, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in deleteFoldersInput) (*mcp.CallToolResult, any, error) {
		if err := s.requireTrash(); err != nil {
			return toolError(err), nil, nil
		}
		ids := cleanNonEmpty(in.FolderIDs)
		if len(ids) == 0 {
			return toolError(errors.New("folder_ids must contain at least one ID")), nil, nil
		}
		res, err := s.backend.DeleteFolders(ctx, in.Library, ids)
		if err != nil {
			return toolError(err), nil, nil
		}
		return jsonToolResult(res)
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
		Name:        "import_items",
		Description: "Import one or up to 50 images/media assets into Bowerbird in one call (pass 1 item for single import; bounded concurrency, SHA-256 dedup, partial success). Supports file_path, url, or base64, shared defaults (library, tags, folder_ids, note, prompt, rating, favorite, parent_id), and group_as_collection=true.",
		Annotations: writeAnnotations("Import Items", false, false),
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
		Name:        "update_items",
		Description: "Update one or up to 200 items with per-item patches (name, note, url, rating, prompt, favorite, add/remove/set tags, add/remove/set folder_ids, link_sync_mode) in a single call. Pass 1 entry to rename or edit a single item. Supports raw IDs and <libraryId>:<itemId> across libraries.",
		Annotations: writeAnnotations("Update Items", false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateItemsInput) (*mcp.CallToolResult, *BatchUpdateItemsResult, error) {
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
				LinkSyncMode:   u.LinkSyncMode,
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
		Name:        "update_variant_groups",
		Description: "Batch-manage collections / page groups (variant stacks) with one or more operations: set (create/configure group), link (add variant_ids), unlink (remove variant_ids), set_primary (promote cover), or reorder (set exact page order).",
		Annotations: writeAnnotations("Update Variant Groups", false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateVariantGroupsInput) (*mcp.CallToolResult, *BatchVariantResult, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), nil, nil
		}
		if len(in.Operations) == 0 {
			return toolError(errors.New("operations must contain at least one entry")), nil, nil
		}
		ops := make([]VariantOperation, len(in.Operations))
		for i, op := range in.Operations {
			ops[i] = VariantOperation{
				Action:       strings.ToLower(strings.TrimSpace(op.Action)),
				ParentID:     strings.TrimSpace(op.ParentID),
				ItemID:       strings.TrimSpace(op.ItemID),
				CoverID:      strings.TrimSpace(op.CoverID),
				NewPrimaryID: strings.TrimSpace(op.NewPrimaryID),
				ItemIDs:      cleanNonEmpty(op.ItemIDs),
				VariantIDs:   cleanNonEmpty(op.VariantIDs),
				OrderedIDs:   cleanNonEmpty(op.OrderedIDs),
				Replace:      op.Replace,
			}
		}
		res, err := s.backend.UpdateVariantGroups(ctx, in.Library, ops)
		if err != nil {
			return toolError(err), nil, nil
		}
		return nil, res, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "transfer_items",
		Description: "Cross-library batch transfer: move, copy, or create database-driven links for one or more items from source_library to target_library (pass 1 ID for a single item). Move defaults to moving originals to source trash; link creates zero-copy database links with bidirectional or local metadata sync.",
		Annotations: writeAnnotations("Transfer Items Between Libraries", false, false),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in transferItemsInput) (*mcp.CallToolResult, *CrossLibraryTransferResult, error) {
		if err := s.requireWrite(); err != nil {
			return toolError(err), nil, nil
		}
		ids := cleanNonEmpty(in.ItemIDs)
		if len(ids) == 0 {
			return toolError(errors.New("item_ids must contain at least one ID")), nil, nil
		}
		targetLib := strings.TrimSpace(in.TargetLibrary)
		if targetLib == "" {
			return toolError(errors.New("target_library is required")), nil, nil
		}
		action := strings.ToLower(strings.TrimSpace(in.Action))
		if action != "move" && action != "copy" && action != "link" {
			return toolError(errors.New("action must be move, copy, or link")), nil, nil
		}
		moveBehavior := strings.ToLower(strings.TrimSpace(in.MoveSourceBehavior))
		if action == "move" && moveBehavior == "delete" {
			if err := s.requireTrash(); err != nil {
				return toolError(err), nil, nil
			}
		}
		res, err := s.backend.TransferItems(ctx, CrossLibraryTransferParams{
			SourceLibrary:      strings.TrimSpace(in.SourceLibrary),
			TargetLibrary:      targetLib,
			ItemIDs:            ids,
			Action:             action,
			TargetFolderID:     strings.TrimSpace(in.TargetFolderID),
			LinkSyncMode:       strings.ToLower(strings.TrimSpace(in.LinkSyncMode)),
			MoveSourceBehavior: moveBehavior,
		})
		if err != nil {
			return toolError(err), nil, nil
		}
		return nil, res, nil
	})

	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "manage_library_links",
		Description: "Scan, auto-repair, materialize (convert to local copy), update sync mode, or remove broken cross-library links in batch.",
		Annotations: writeAnnotations("Manage Library Links", false, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in manageLibraryLinksInput) (*mcp.CallToolResult, *ManageLibraryLinksResult, error) {
		action := strings.ToLower(strings.TrimSpace(in.Action))
		switch action {
		case "scan":
		case "repair", "materialize", "set_sync_mode":
			if err := s.requireWrite(); err != nil {
				return toolError(err), nil, nil
			}
		case "remove_broken":
			if err := s.requireTrash(); err != nil {
				return toolError(err), nil, nil
			}
		default:
			return toolError(errors.New("action must be scan, repair, materialize, set_sync_mode, or remove_broken")), nil, nil
		}
		res, err := s.backend.ManageLibraryLinks(ctx, ManageLibraryLinksParams{
			Library:              strings.TrimSpace(in.Library),
			Action:               action,
			ItemIDs:              cleanNonEmpty(in.ItemIDs),
			FallbackLibraryPaths: cleanNonEmpty(in.FallbackLibraryPaths),
			SyncMode:             strings.ToLower(strings.TrimSpace(in.SyncMode)),
		})
		if err != nil {
			return toolError(err), nil, nil
		}
		return nil, res, nil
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
