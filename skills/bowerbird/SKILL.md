---
name: bowerbird
description: Search, inspect, import, and organize assets in the user's local Bowerbird media library via atomic MCP tools. Use whenever the user asks to save/import images (including AI-generated images via file path, URL, or base64), find images or assets in Bowerbird, inspect what they currently have selected or open in Bowerbird, tag/categorize/rate/annotate items, organize folders or page collections (集合/页面组/variant groups), or clean up untagged/uncategorized assets.
---

# Bowerbird MCP Skill

Bowerbird is a local visual asset and media library. Its MCP server exposes **atomic, composable tools** — combine small read, vision, import, and batch-write calls instead of looking for a single monolithic command.

## Connection & Scope

- **Default Streamable HTTP endpoint**: `http://127.0.0.1:41596/mcp` (fixed dedicated port configurable in **Bowerbird Settings → MCP** or via `BOWERBIRD_MCP_PORT`).
- **Stdio bridge**: `bowerbird --mcp-stdio` (optional flags: `--endpoint`, `--token`).
- **Multi-library**: Every library tool accepts an optional `library` parameter (library ID or directory path). Omit it to target the currently focused/active library.
- **Safety & Permissions**:
  - Permanent deletion and emptying Trash are **never** exposed.
  - `trash_items` moves items to the Trash (recoverable via `restore_items`) and requires the special **Allow AI to Move Items to Trash** permission to be explicitly enabled in **Bowerbird Settings → MCP**.

## Core Data Model

- **Item**: An asset in a library (image, video, audio, document, archive, etc.) with `id`, `name`, `filename`, `extension`, `width`, `height`, `size`, `dominantColor`, `palette`, `rating` (0–5), `note`, `url`, `prompt`, `tags[]`, `folders[]` (folder IDs), `variants[]`, `variantOf`, `inTrash`.
- **Folder**: Hierarchical tree (`id`, `name`, `parentId`, `children[]`). An item can belong to **multiple folders** at once.
- **Tag**: Flat tag name (`name`, `itemCount`). Favorites use the built-in tag `收藏` (also togglable via `favorite` in `update_item_metadata` or `import_item`).
- **Collection / Page Group (集合 / 页面组 / Variant Stack)**: A cover/primary item (`parent`) with ordered member pages linked in `variants[]`. Use `set_variant_group`, `reorder_variants`, `link_variants`, `unlink_variant`, and `set_primary_variant`.
- **Workspace Context**: The live state of Bowerbird's desktop window — active library, current sidebar view (`all`, `recent`, `untagged`, `uncategorized`, `tags`, `trash`, `folder`), active folder, search query, filters, preview state, and **currently selected items**.

## Atomic Tool Reference

### 1. Live Workspace & Discovery
- `get_workspace_context` — Read the user's live view, active folder, search query, preview state, and **currently selected items** (with optional summary details). Always call this first when the user says "these", "selected", "current folder", or "what I'm looking at".
- `list_libraries` — List the active library and recent libraries.
- `get_library_stats` — Overview counts (`total`, `untaggedCount`, `uncategorizedCount`, `trashCount`, `totalSize`, `topColors`).
- `list_folders` — Full folder tree with IDs and item counts.
- `list_tags` — All tags with item counts (supports optional `query` substring filter).
- `get_skill` — Fetch this bundled usage guide on demand.

### 2. Search & Inspection
- `search_items` — Search and filter items with pagination (`offset`, `limit`, `sort`: `desc` | `asc` | `name_asc` | `name_desc`). Returns lightweight summaries to save tokens.
  - Supports Bowerbird's raw `query` syntax **and/or** structured filters: `text`, `tags`, `folder_id`, `include_subfolders`, `types`, `color`, `orientation`, `size`, `rating`, `unrated`, `untagged`, `uncategorized`, `has`, `no`, `in_trash`.
- `get_items` — Batch-fetch full metadata for 1–100 `item_ids` (including full `note`, `url`, `prompt`, `palette`, `meta`/EXIF, `filePath`, `versions`, `variants`).
- `get_item_image` — Return an item's image as multimodal `ImageContent`. Defaults to `kind="thumbnail"` (fast, compact); pass `kind="original"` only when you need fine text or pixel-level detail.
- `get_variant_group` — Inspect the primary item and all linked variants for an `item_id`.

### 3. Import, Organization & Mutations (Requires Write Mode Enabled)
- `import_item` — Save an image or media asset into the library from **one** of:
  - `file_path` (local file path on disk; always copied safely without removing the source file),
  - `url` (remote `http`/`https` URL or `data:` URI),
  - `base64` (raw base64 bytes or `data:<mime>;base64,...` URI — ideal for AI-generated images).
  - Supports `filename`, `name`, `prompt`, `note`, `source_url`, `rating` (0–5), `favorite`, `tags`, `folder_ids`, `headers`, and `parent_id` (to immediately attach as a page in an existing collection). Deduplicates automatically by SHA-256.
- `create_tag` / `delete_tag` — Manage global tags.
- `update_item_tags` — Batch update tags for `item_ids` with `mode`: `"add"` | `"remove"` | `"set"`.
- `create_folder` / `rename_folder` / `move_folder` / `delete_folder` — Manage the folder hierarchy.
- `update_item_folders` — Batch update folder membership for `item_ids` with `mode`: `"add"` | `"remove"` | `"set"` | `"move"` (requires `from_folder_id` + `to_folder_id`).
- `rename_item` — Rename a single item.
- `update_item_metadata` — **Partial patch** for `note`, `url`, `rating` (0–5), `prompt`, and `favorite`. Omitted fields are preserved unchanged.
- `set_variant_group` — Create or configure a collection / page group (集合 / 页面组) in one call from `item_ids`, setting cover (`cover_id` or first item) and exact page order (`replace=true` removes unlisted members).
- `reorder_variants` — Set the exact page order of an existing collection (`ordered_ids`; first item becomes cover).
- `link_variants` / `unlink_variant` / `set_primary_variant` — Add pages, remove a page, or promote a page as cover (封面).
- `trash_items` / `restore_items` — Soft-delete items to Trash (requires special **Move to Trash** permission in Settings → MCP) or restore them. Permanent deletion / emptying Trash is never available.

### 4. Desktop UI Control
- `set_workspace_view` — Navigate the Bowerbird desktop window (to a `nav` view, `folder_id`, or `search_query`) and/or highlight `select_item_ids` so the user can visually inspect results.

## Search Query Syntax

Inside `search_items.query` (or `set_workspace_view.search_query`):
- Free text matches item name, filename, note, URL, prompt, and tags. Use `"double quotes"` for exact phrases.
- `type:image|video|audio|document|archive|png|jpg|webp|...`
- `tag:<name>` (quote if it contains spaces, e.g. `tag:"ui design"`)
- `folder:<folderId>` or `folder:none`
- `color:#RRGGBB` (perceptual color match against dominant color & palette)
- `orientation:landscape|portrait|square`
- `size:small|medium|large` (`<1MB`, `1–10MB`, `>10MB`)
- `rating:1` .. `rating:5`
- `has:url|note|prompt|tag|folder` / `no:url|note|prompt|tag|folder`
- `is:untagged` / `is:uncategorized`

## Composable Workflows

### Organize Currently Selected Items
1. Call `get_workspace_context(include_items=true)` to get the selected `item_ids` and current view.
2. Call `list_tags` and `list_folders` once to learn the user's existing taxonomy.
3. For items that need visual understanding, call `get_item_image(item_id=..., kind="thumbnail")`.
4. Group items that share the same tags/folders and apply batch calls: `update_item_tags`, `update_item_folders`, `update_item_metadata`.

### Triage Untagged or Uncategorized Assets
1. Call `get_library_stats` to see `untaggedCount` and `uncategorizedCount`.
2. Fetch a manageable batch with `search_items(untagged=true, limit=30)` or `search_items(uncategorized=true, limit=30)`.
3. Inspect existing `list_tags` and `list_folders`, then inspect metadata/thumbnails as needed.
4. For large batches (>20 items) or structural folder changes, summarize your proposed grouping to the user before mutating; for small explicit requests, execute and report a concise summary.

### Save AI-Generated Images & Form a Collection (集合)
1. Call `list_tags` and `list_folders` if the user wants the saved images filed into existing folders/tags.
2. Call `import_item` with `file_path`, `url`, or `base64`, passing `name`, `prompt`, `tags`, and `folder_ids`.
3. To group multiple imported (or existing) images into a collection / page group with a specific cover and page order:
   - Either pass `parent_id=<cover_id>` when importing subsequent pages, or
   - Call `set_variant_group(item_ids=[...], cover_id=...)` once all items are imported.
4. Use `reorder_variants(item_id=..., ordered_ids=[...])` or `set_primary_variant` whenever you need to adjust page order or change the cover.

### Stack Similar Assets as Collections / Page Groups
1. Locate candidate items via `get_workspace_context` or `search_items`.
2. Inspect with `get_items` / `get_item_image` to choose the best cover (highest resolution, cleanest composition, or user's preferred version) and page order.
3. Call `set_variant_group(item_ids=[cover, page2, page3], cover_id=cover)` or `link_variants(parent_id=..., variant_ids=[...])`.

### Show Findings in Bowerbird
- After answering a search or completing organization, optionally call `set_workspace_view` with `select_item_ids` or `folder_id` / `search_query` when the user wants to view or review the items directly in Bowerbird.

## Best Practices & Guardrails

1. **Reuse existing taxonomy first**: Always inspect `list_tags` and `list_folders` before creating new tags or folders so you match the user's language, naming style, and hierarchy.
2. **Batch over loops**: Group items by common tags/folders and call `update_item_tags` / `update_item_folders` with multiple `item_ids` at once.
3. **Preserve existing metadata**: `update_item_metadata` only changes fields you explicitly include; never pass empty strings unless you intend to clear a field.
4. **Stay token-efficient**: Start with `search_items` (summaries) and `kind="thumbnail"` images; only call `get_items` or `kind="original"` when needed.
5. **Confirm bulk trash or big reorganizations**: Before trashing many items or restructuring folders, present a short plan unless the user explicitly asked you to proceed immediately.
6. **Handle permission errors gracefully**: If a write tool returns a read-only error, tell the user to enable write access in **Bowerbird Settings → MCP**. If `trash_items` returns a trash-permission error, explain that Move to Trash is a separate special permission they can enable (after confirmation) in **Bowerbird Settings → MCP**.
