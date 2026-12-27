---
name: bowerbird
description: Search, inspect, import, and organize assets in the user's local Bowerbird media library via atomic MCP tools. Use whenever the user asks to save/import images (including AI-generated images via file path, URL, or base64), find images or assets in Bowerbird, inspect what they currently have selected or open in Bowerbird, tag/categorize/rate/annotate items, organize folders or page collections (集合/页面组/variant groups), or clean up untagged/uncategorized assets.
---

# Bowerbird MCP Skill

Bowerbird is a local visual asset and media library. Its MCP server exposes **atomic, composable tools** — combine small read, vision, import, and batch-write calls instead of looking for a single monolithic command.

## Connection & Scope

- **Default Streamable HTTP endpoint**: `http://127.0.0.1:41596/mcp` (fixed dedicated port configurable in **Bowerbird Settings → MCP** or via `BOWERBIRD_MCP_PORT`).
- **Stdio bridge**: `bowerbird --mcp-stdio` (optional flags: `--endpoint`, `--token`).
- **Multi-library & Multi-window**: Every library tool accepts an optional `library` parameter (library ID, name, or directory path). Omit it to target the currently focused/active library. Call `list_windows` to inspect every open window and the library loaded in each one.
- **Library-Qualified Item IDs**: When copying IDs in Bowerbird with multiple windows open, IDs include the library prefix as **`<libraryId>:<itemId>`** (e.g. `1766417992123_a1b2c3:k9m2p4q7r8s1`). Pass these qualified IDs directly to `get_items`, `get_item_image`, `update_item_metadata`, `rename_item`, `batch_update_items`, `update_item_tags`, `update_item_folders`, `trash_items`, `restore_items`, `import_item(parent_id=...)`, and variant group tools — Bowerbird automatically routes each reference to its library. Tool responses also include `libraryId` and `qualifiedId` on item summaries and details.
- **Safety & Permissions**:
  - Permanent deletion and emptying Trash are **never** exposed.
  - `trash_items` moves items to the Trash (recoverable via `restore_items`) and requires the special **Allow AI to Move Items to Trash** permission to be explicitly enabled in **Bowerbird Settings → MCP**.

## Core Data Model

- **Item**: An asset in a library (image, video, audio, document, archive, etc.) with `id`, `name`, `filename`, `extension`, `width`, `height`, `size`, `dominantColor`, `palette`, `rating` (0–5), `note`, `url`, `prompt`, `tags[]`, `folders[]` (folder IDs), `variants[]`, `variantOf`, `inTrash`.
- **Folder**: Hierarchical tree (`id`, `name`, `parentId`, `children[]`). An item can belong to **multiple folders** at once.
- **Tag**: Flat tag name (`name`, `itemCount`). Favorites use the built-in tag `收藏` (also togglable via `favorite` in `update_item_metadata` or `import_item`).
- **Collection / Page Group (集合 / 页面组 / Variant Stack)**: A cover/primary item (`parent`) with ordered member pages linked in `variants[]`. Use `set_variant_group`, `reorder_variants`, `link_variants`, `unlink_variant`, and `set_primary_variant`.
- **Workspace Context**: The live state of Bowerbird's desktop window — active library, current sidebar view (`all`, `recent`, `untagged`, `uncategorized`, `tags`, `trash`, `folder`, `canvases`), active folder, search query, filters, preview state, active canvas state, and **currently selected items**.
- **Infinite Canvas (无限画布)**: Standalone boards stored in SQLite (`list_canvases`, `get_canvas_state`, `render_canvas`) containing positioned nodes (`item`, `ai_gen`, `board` sketchboards, `text` notes), `groups[]`, directed `edges[]`, node-bound `[0,1]` brush strokes, and world-space freehand brush strokes (`worldStrokes[]`), plus live desktop `camera` and `viewport` bounds.

## Atomic Tool Reference

### 1. Live Workspace, Windows & Discovery
- `list_windows` — List all open Bowerbird desktop windows with each window's `windowKey`, focus/visibility state, loaded `library`, current view, folder, search query, and selected item IDs.
- `get_workspace_context` — Read the live view, active folder, search query, preview state, and **currently selected items** (with optional summary details) for the active window, or pass `window_key` from `list_windows` to inspect a specific window. Always call this first when the user says "these", "selected", "current folder", or "what I'm looking at".
- `list_libraries` — List all open and recent libraries (includes `windowKeys[]` showing which open windows have each library loaded).
- `get_library_stats` — Overview counts (`total`, `untaggedCount`, `uncategorizedCount`, `trashCount`, `totalSize`, `topColors`).
- `list_folders` — Full folder tree with IDs and item counts.
- `list_tags` — All tags with item counts (supports optional `query` substring filter).
- `get_skill` — Fetch this bundled usage guide on demand.

### 2. Search & Inspection
- `search_items` — Search and filter items with pagination (`offset`, `limit`, `sort`: `desc` | `asc` | `name_asc` | `name_desc`). Returns lightweight summaries to save tokens.
  - Supports Bowerbird's raw `query` syntax **and/or** structured filters: `text`, `tags`, `folder_id`, `include_subfolders`, `types`, `color`, `orientation`, `size`, `rating`, `unrated`, `untagged`, `uncategorized`, `has`, `no`, `in_trash`.
- `get_random_items` — Draw 1–20 distinct random items from a library (optional `library`, `count`, `exclude_ids`, plus the same query/structured filters as `search_items`). Returns full `ItemDetail[]` and `totalCandidates`; call `get_item_image` to visually inspect any drawn item.
- `get_items` — Batch-fetch full metadata for 1–100 `item_ids` (supports raw IDs or `<libraryId>:<itemId>` even across libraries; returns full `note`, `url`, `prompt`, `palette`, `meta`/EXIF, `filePath`, `libraryId`, `qualifiedId`, `versions`, `variants`).
- `get_item_image` — Return an item's image as multimodal `ImageContent`. Defaults to `kind="thumbnail"` (fast, compact); pass `kind="original"` only when you need fine text or pixel-level detail.
- `get_variant_group` — Inspect the primary item and all linked variants for an `item_id`.

### 3. Import, Organization & Mutations (Requires Write Mode Enabled)
- `import_item` — Save a single image or media asset into the library from **one** of:
  - `file_path` (local file path on disk; always copied safely without removing the source file),
  - `url` (remote `http`/`https` URL or `data:` URI),
  - `base64` (raw base64 bytes or `data:<mime>;base64,...` URI — ideal for AI-generated images).
  - Supports `filename`, `name`, `prompt`, `note`, `source_url`, `rating` (0–5), `favorite`, `tags`, `folder_ids`, `headers`, and `parent_id` (raw or `<libraryId>:<itemId>` to attach as a page in an existing collection). Deduplicates automatically by SHA-256.
- `import_items` — **Batch import** 1–50 assets in one call with bounded concurrency and partial success (`results[]` with per-item `index`, `ok`, `item`, `error`). Supports shared defaults (`library`, `tags`, `folder_ids`, `note`, `prompt`, `source_url`, `rating`, `favorite`, `parent_id`) and `group_as_collection=true` to automatically stack imported items into a collection (first succeeded item as cover). Prefer `file_path` or `url` for large batches so request bodies stay compact.
- `create_tag` / `delete_tag` — Manage global tags.
- `update_item_tags` — Batch update tags for `item_ids` (supports `<libraryId>:<itemId>`) with `mode`: `"add"` | `"remove"` | `"set"`.
- `create_folder` / `rename_folder` / `move_folder` / `delete_folder` — Manage the folder hierarchy.
- `update_item_folders` — Batch update folder membership for `item_ids` (supports `<libraryId>:<itemId>`) with `mode`: `"add"` | `"remove"` | `"set"` | `"move"` (requires `from_folder_id` + `to_folder_id`).
- `rename_item` — Rename a single item.
- `update_item_metadata` — **Partial patch** for `note`, `url`, `rating` (0–5), `prompt`, and `favorite`. Omitted fields are preserved unchanged.
- `batch_update_items` — **Batch per-item update** for 1–200 items in a single call! Each entry in `updates[]` takes `item_id` (raw or `<libraryId>:<itemId>`) plus any combination of `name`, `note`, `url`, `rating`, `prompt`, `favorite`, `add_tags`, `remove_tags`, `set_tags`, `add_folder_ids`, `remove_folder_ids`, `set_folder_ids`. Use this whenever different items need different names, notes, prompts, ratings, tags, or folders.
- `set_variant_group` — Create or configure a collection / page group (集合 / 页面组) in one call from `item_ids`, setting cover (`cover_id` or first item) and exact page order (`replace=true` removes unlisted members).
- `reorder_variants` — Set the exact page order of an existing collection (`ordered_ids`; first item becomes cover).
- `link_variants` / `unlink_variant` / `set_primary_variant` — Add pages, remove a page, or promote a page as cover (封面).
- `trash_items` / `restore_items` — Soft-delete items to Trash (requires special **Move to Trash** permission in Settings → MCP) or restore them. Permanent deletion / emptying Trash is never available.

### 4. Infinite Canvas & Headless Rendering
- `list_canvases` — List all infinite canvases in the active (or specified) library.
- `get_canvas_state` — Read full structured state for the active desktop canvas (or specified `canvas_id`), including `camera`, live desktop `viewport`, `worldBounds`, `selectedNodeIds`, `selectedEdgeId`, `nodes[]` (with item metadata, prompts, text, node-bound strokes, incoming/outgoing edges), `groups[]`, `edges[]`, `worldStrokes[]`, and `chains[][]`.
- `render_canvas` — **Headless canvas renderer** (no OS screen capture or visible window required). Renders nodes (assets, sketch boards, text notes), groups, solid directional edges, **both node-bound and world-space freehand brush drawings**, selection highlights, and `#1`, `#2`... index badges into a PNG/JPEG `ImageContent` plus a JSON manifest mapping each badge to exact pixel/world bounds and node content.
  - `target`: `"node"` (single `node_id` / `item_id`), `"selection"` (live multi-selection), `"nodes"` (explicit `node_ids`), `"all"` (entire canvas including world brush strokes), `"viewport"` (exact current desktop display area), or `"region"` (arbitrary world rect `{x, y, width, height}`).
  - Options: `include_context` (show neighbors inside the framed bounds), `padding`, `max_width` / `max_height` (128–4096), `quality` (`"thumbnail"` | `"original"`), `format` (`"png"` | `"jpeg"`), `theme` (`"auto"` | `"light"` | `"dark"`), `show_grid`, `show_selection`, `show_labels`, `include_nodes`, `include_strokes`.
- `create_canvas` / `add_to_canvas` / `import_to_canvas` / `create_canvas_item_version` — Create canvases, place library items, import new images directly onto a canvas, or create linked version nodes (write-gated).

### 5. Desktop UI Control
- `set_workspace_view` — Navigate a Bowerbird desktop window (pass `window_key` from `list_windows` to target a specific window) to a `nav` view, `folder_id`, or `search_query` and/or highlight `select_item_ids` (accepts raw or `<libraryId>:<itemId>`) so the user can visually inspect results.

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

### Work Across Multiple Windows & Pasted IDs
1. When the user pastes an ID like `<libraryId>:<itemId>` (copied from Bowerbird's right-click menu or inspector), pass it directly to `get_items`, `get_item_image`, `batch_update_items`, or `import_item(parent_id=...)` — no need to manually strip the prefix or look up the library first.
2. When the user mentions another window or library ("the other window", "my reference library"), call `list_windows` to see every open window and its library, then pass `window_key` to `get_workspace_context` / `set_workspace_view` or `library` to library tools.

### Save AI-Generated Images & Form a Collection (集合)
1. Call `list_tags` and `list_folders` if the user wants the saved images filed into existing folders/tags.
2. For a single image, call `import_item`. For multiple images, prefer `import_items` with shared `tags`/`folder_ids`/`prompt` defaults and `group_as_collection=true` (to automatically stack them in input order with the first image as cover), or pass `parent_id=<cover_id>` to attach new pages to an existing item.
3. For large batches of local images or remote URLs, pass `file_path` or `url` inside `import_items` instead of large `base64` payloads (chunk base64 imports if total size exceeds ~50MB).
4. Use `reorder_variants(item_id=..., ordered_ids=[...])` or `set_primary_variant` whenever you need to adjust page order or change the cover.

### Bulk Per-Item Metadata Editing
- When tagging, renaming, rating, or annotating many items with **different** values per item, build one `batch_update_items` call with `updates[]` instead of looping `rename_item` / `update_item_metadata` one by one.
- Check `results[]` for any per-item errors; valid items succeed even if another entry fails.

### Stack Similar Assets as Collections / Page Groups
1. Locate candidate items via `get_workspace_context` or `search_items`.
2. Inspect with `get_items` / `get_item_image` to choose the best cover (highest resolution, cleanest composition, or user's preferred version) and page order.
3. Call `set_variant_group(item_ids=[cover, page2, page3], cover_id=cover)` or `link_variants(parent_id=..., variant_ids=[...])`.

### Show Findings in Bowerbird
- After answering a search or completing organization, optionally call `set_workspace_view` with `select_item_ids` or `folder_id` / `search_query` when the user wants to view or review the items directly in Bowerbird.

## Best Practices & Guardrails

1. **Reuse existing taxonomy first**: Always inspect `list_tags` and `list_folders` before creating new tags or folders so you match the user's language, naming style, and hierarchy.
2. **Batch over loops**: Group items with identical tags/folders via `update_item_tags` / `update_item_folders`. When items need distinct names, notes, prompts, ratings, tags, or folders, use `batch_update_items`. When importing multiple assets, use `import_items`.
3. **Preserve existing metadata**: `update_item_metadata` only changes fields you explicitly include; never pass empty strings unless you intend to clear a field.
4. **Stay token-efficient**: Start with `search_items` (summaries) and `kind="thumbnail"` images; only call `get_items` or `kind="original"` when needed.
5. **Confirm bulk trash or big reorganizations**: Before trashing many items or restructuring folders, present a short plan unless the user explicitly asked you to proceed immediately.
6. **Handle permission errors gracefully**: If a write tool returns a read-only error, tell the user to enable write access in **Bowerbird Settings → MCP**. If `trash_items` returns a trash-permission error, explain that Move to Trash is a separate special permission they can enable (after confirmation) in **Bowerbird Settings → MCP**.
