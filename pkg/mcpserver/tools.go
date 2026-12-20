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
	IncludeItems bool `json:"include_items,omitempty" jsonschema:"When true, include lightweight summaries for currently selected items."`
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

type linkVariantsInput struct {
	Library    string   `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
	ParentID   string   `json:"parent_id" jsonschema:"Primary item ID of the variant stack."`
	VariantIDs []string `json:"variant_ids" jsonschema:"One or more item IDs to attach as variants."`
}

type unlinkVariantInput struct {
	Library   string `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
	ParentID  string `json:"parent_id" jsonschema:"Primary item ID of the variant stack."`
	VariantID string `json:"variant_id" jsonschema:"Variant item ID to unlink."`
}

type setPrimaryVariantInput struct {
	Library      string `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
	ParentID     string `json:"parent_id" jsonschema:"Current primary item ID of the variant stack."`
	NewPrimaryID string `json:"new_primary_id" jsonschema:"Variant item ID to promote as the new primary item."`
}

type itemIDsInput struct {
	Library string   `json:"library,omitempty" jsonschema:"Optional target library ID or directory path."`
	ItemIDs []string `json:"item_ids" jsonschema:"One or more item IDs."`
}

type setWorkspaceViewInput struct {
	Nav               string   `json:"nav,omitempty" jsonschema:"Sidebar view to navigate to: all, recent, untagged, uncategorized, tags, trash, or folder."`
	FolderID          string   `json:"folder_id,omitempty" jsonschema:"Folder ID to open (automatically navigates to folder view)."`
	SearchQuery       *string  `json:"search_query,omitempty" jsonschema:"Optional search bar query string to set. Pass empty string to clear search."`
	SelectItemIDs     []string `json:"select_item_ids,omitempty" jsonschema:"Optional item IDs to select in the active desktop window."`
	ClearSelection    bool     `json:"clear_selection,omitempty" jsonschema:"When true, clear the current selection."`
	OpenPreviewItemID string   `json:"open_preview_item_id,omitempty" jsonschema:"Optional item ID to open in the preview viewer."`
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
		Name:        "get_workspace_context",
		Description: "Read the live state of the focused Bowerbird desktop window: active library, current sidebar view, folder, search query, filters, preview state, and currently selected items.",
		Annotations: readOnlyAnnotations("Get Workspace Context"),
	}, func(_ context.Context, _ *mcp.CallToolRequest, in getWorkspaceContextInput) (*mcp.CallToolResult, *WorkspaceContext, error) {
		if s.backend == nil || s.backend.WorkspaceBridge() == nil {
			return toolError(ErrWorkspaceInactive), nil, nil
		}
		ctxSnap, err := s.backend.WorkspaceBridge().GetWorkspaceContext(in.IncludeItems)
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
		Name:        "get_items",
		Description: "Batch-fetch full metadata (note, URL, prompt, palette, EXIF, versions, variants, file path) for one or more item IDs.",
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
		Description: "Inspect a variant stack: returns the primary item and all linked variant items.",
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
		Description: "Delete a tag globally from the library and unlink it from all items.",
		Annotations: writeAnnotations("Delete Tag", true, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in deleteTagInput) (*mcp.CallToolResult, statusOutput, error) {
		if err := s.requireWrite(); err != nil {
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
		Description: "Delete a folder from the hierarchy. Items inside are not deleted from the library.",
		Annotations: writeAnnotations("Delete Folder", true, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in deleteFolderInput) (*mcp.CallToolResult, statusOutput, error) {
		if err := s.requireWrite(); err != nil {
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
		Name:        "link_variants",
		Description: "Attach one or more items as variants of a primary parent item.",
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
		Description: "Remove a variant item from its parent's variant stack without deleting the item.",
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
		Description: "Promote a variant item to become the primary item of its variant stack.",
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
		Name:        "trash_items",
		Description: "Move one or more items to the Trash (recoverable via restore_items; never permanently deletes).",
		Annotations: writeAnnotations("Trash Items", true, true),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in itemIDsInput) (*mcp.CallToolResult, statusOutput, error) {
		if err := s.requireWrite(); err != nil {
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
		Description: "Navigate the active Bowerbird desktop window (view, folder, search query, selection, or preview) so the user can visually inspect items.",
		Annotations: writeAnnotations("Set Workspace View", false, true),
	}, func(_ context.Context, _ *mcp.CallToolRequest, in setWorkspaceViewInput) (*mcp.CallToolResult, *WorkspaceContext, error) {
		if s.backend == nil || s.backend.WorkspaceBridge() == nil {
			return toolError(ErrWorkspaceInactive), nil, nil
		}
		ctxSnap, err := s.backend.WorkspaceBridge().SetWorkspaceView(WorkspaceViewUpdate{
			Nav:               strings.TrimSpace(in.Nav),
			FolderID:          strings.TrimSpace(in.FolderID),
			SearchQuery:       in.SearchQuery,
			SelectItemIDs:     cleanNonEmpty(in.SelectItemIDs),
			ClearSelection:    in.ClearSelection,
			OpenPreviewItemID: strings.TrimSpace(in.OpenPreviewItemID),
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
