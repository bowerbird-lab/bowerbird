---
name: bowerbird
description: Search, inspect, import, organize, and cross-library transfer assets in the user's local Bowerbird media libraries via unified batch-first MCP tools and dynamically aggregated plugin skills. Use whenever the user asks to save/import images, inspect one or multiple images, organize tags/folders/collections, move/copy/link items across libraries, repair broken cross-library links, or work with installed Bowerbird plugins.
---

# Bowerbird MCP Skill

Bowerbird is a local visual asset and media library. Its MCP server exposes **unified, batch-first atomic tools** — every item, image, tag, folder, variant, and cross-library tool natively accepts arrays (pass a single-element list when operating on one item). Installed and enabled plugins can also contribute dynamic MCP tools and skill reference docs under `references/`.

## Connection & Scope

- **Default Streamable HTTP endpoint**: `http://127.0.0.1:41596/mcp` (port configurable in **Bowerbird Settings → MCP** or via `BOWERBIRD_MCP_PORT`).
- **Stdio bridge**: `bowerbird --mcp-stdio` (optional flags: `--endpoint`, `--token`).
- **Multi-library & Multi-window**: Every library tool accepts an optional `library` parameter (library ID, name, or directory path). Omit it to target the currently focused/active library. Call `list_windows` to inspect every open window and its loaded library.
- **Library-Qualified Item IDs**: Multi-window IDs copied from Bowerbird use **`<libraryId>:<itemId>`** (e.g. `1766417992123_a1b2c3:k9m2p4q7r8s1`). Pass these qualified IDs directly to `get_items`, `get_item_images`, `update_items`, `update_item_tags`, `update_item_folders`, `trash_items`, `restore_items`, `transfer_items`, `import_items(parent_id=...)`, and variant group tools — Bowerbird automatically routes each reference to its library.
- **Safety & Permissions**:
  - Permanent deletion of library items and emptying Trash are **never** exposed.
  - Destructive actions (`trash_items`, `delete_tags`, `delete_folders`, `transfer_items(move_source_behavior="delete")`, `manage_library_links(action="remove_broken")`) require the **Move to Trash / Delete** permission enabled in **Bowerbird Settings → MCP**.

## Core Data Model

- **Item**: An asset in a library with `id`, `libraryId`, `qualifiedId`, `name`, `filename`, `extension`, `width`, `height`, `size`, `dominantColor`, `palette`, `rating` (0–5), `note`, `url`, `prompt`, `tags[]`, `folders[]`, `variants[]`, `variantOf`, `inTrash`, plus cross-library link fields (`isLinked`, `linkType`, `sourceLibraryId`, `sourceLibraryName`, `sourceItemId`, `linkSyncMode`, `linkStatus`).
- **Cross-Library Link**: A database-driven link (`linkType="library_link"`) pointing to `(sourceLibraryId, sourceItemId)` without copying physical files. Supports `bidirectional` (two-way metadata sync) or `local` (local override only) sync modes, zero-broken-link repointing on cross-library move, auto-repair, and materialization into a local copy.
- **Folder**: Hierarchical tree (`id`, `name`, `parentId`, `itemCount`, `children[]`). An item can belong to multiple folders at once.
- **Tag**: Flat tag name (`name`, `itemCount`). Favorites use the built-in tag `收藏` (also togglable via `favorite` in `update_items` or `import_items`).
- **Collection / Page Group (集合 / 页面组 / Variant Stack)**: A cover/primary item with ordered member pages linked in `variants[]`, managed via `get_variant_groups` and `update_variant_groups`.

## Unified Batch-First Tool Reference

### 1. Live Workspace, Windows & Discovery
- `list_windows` — List all open desktop windows with `windowKey`, focus/visibility state, loaded `library`, current view, folder, search query, and selected item IDs.
- `get_workspace_context` — Read the live view, active folder, search query, filters, preview state, and currently selected items (`window_key` optional, `include_items` optional). Always call this first when the user says "these", "selected", or "what I'm looking at".
- `list_libraries` — List all open, recent, and registered libraries (includes `windowKeys[]`).
- `get_library_stats` — Batch overview counts for one or more `libraries[]` (omit for the active library).
- `list_folders` — Full folder tree with IDs and item counts.
- `list_tags` — All tags with item counts (supports optional `query` substring filter).
- `get_skill` — Fetch this skill guide and list aggregated plugin skill references (`references[]`). Pass `reference` (filename, `references/<file>.md`, URI, or plugin ID) to read a specific plugin's full reference guide over MCP.

### 2. Search & Multimodal Inspection
- `search_items` — Search and filter items with pagination (`offset`, `limit`, `sort`: `desc` | `asc` | `name_asc` | `name_desc`). Supports Bowerbird's raw `query` syntax and/or structured filters (`text`, `tags`, `folder_id`, `include_subfolders`, `types`, `color`, `orientation`, `size`, `rating`, `unrated`, `untagged`, `uncategorized`, `has`, `no`, `in_trash`).
- `get_random_items` — Draw distinct random items (supports the same filters plus `exclude_ids`).
- `get_items` — Batch-fetch full metadata for one or more `item_ids` (pass `[id]` for a single item; supports `<libraryId>:<itemId>` across libraries).
- `get_item_images` — Batch-load 1–10 item images as multimodal `ImageContent` (pass `[id]` for a single image; defaults to `kind="thumbnail"`, pass `kind="original"` when fine detail is needed).
- `get_variant_groups` — Batch-inspect collections / page groups for one or more `item_ids`.

### 3. Import, Editing & Organization (Requires Write Mode)
- `import_items` — Import 1–50 images or media assets in one call (pass 1 entry in `items[]` for single import) from `file_path`, `url`, or `base64`. Supports shared defaults (`library`, `tags`, `folder_ids`, `note`, `prompt`, `source_url`, `rating`, `favorite`, `parent_id`), SHA-256 deduplication, and `group_as_collection=true`.
- `update_items` — Unified single/batch item editor for 1–200 items (`updates[]`, pass 1 entry for a single item). Supports per-item `name` (rename), `note`, `url`, `rating`, `prompt`, `favorite`, `add_tags` / `remove_tags` / `set_tags`, `add_folder_ids` / `remove_folder_ids` / `set_folder_ids`, and `link_sync_mode` (`bidirectional` | `local`).
- `update_item_tags` — Apply the same tag change (`mode`: `add` | `remove` | `set`) to one or more `item_ids`.
- `update_item_folders` — Apply the same folder change (`mode`: `add` | `remove` | `set` | `move`) to one or more `item_ids`.
- `create_tags` / `delete_tags` — Batch-create or batch-delete global tags (`names[]`).
- `create_folders` / `update_folders` / `delete_folders` — Batch-create (`folders[]`), batch-rename/move (`updates[]` with `folder_id`, `name?`, `parent_id?`), or batch-delete (`folder_ids[]`) folders.
- `update_variant_groups` — Batch-manage collections (`operations[]`) supporting `action`: `"set"` (create/configure group with `item_ids`, `cover_id?`, `replace?`), `"link"` (`parent_id`, `variant_ids`), `"unlink"` (`parent_id`, `variant_ids`), `"set_primary"` (`parent_id`, `new_primary_id`), and `"reorder"` (`item_id`, `ordered_ids`).
- `trash_items` / `restore_items` — Batch move to Trash (requires Trash permission) or restore `item_ids[]`.

### 4. Cross-Library Transfer & Link Maintenance
- `transfer_items` — Batch cross-library transfer (`source_library?`, `target_library`, `item_ids[]`, `action`: `"move"` | `"copy"` | `"link"`, optional `target_folder_id`, `link_sync_mode`: `"bidirectional"` | `"local"`, `move_source_behavior`: `"trash"` | `"delete"`).
- `manage_library_links` — Batch cross-library link maintenance (`library?`, `action`: `"scan"` | `"repair"` | `"materialize"` | `"set_sync_mode"` | `"remove_broken"`, optional `item_ids[]`, `fallback_library_paths[]`, `sync_mode`).

### 5. Desktop UI Control
- `set_workspace_view` — Navigate a desktop window (`window_key` optional) to `nav`, `folder_id`, `search_query`, `select_item_ids`, or preview.

### 6. Dynamic Plugin Tools & Aggregated Skills
- Enabled plugins can dynamically register additional MCP tools, resources, and prompts — and their skill guides are automatically synced into `references/` alongside this `SKILL.md` (and exposed over MCP at `bowerbird://skill/references/<file>.md`).
- When a task matches an installed plugin listed under **Plugin References** below, read its reference file first to understand its tools, parameters, and workflows.
- If a plugin is installed or enabled later, re-reading `bowerbird://skill/SKILL.md` or calling `get_skill` reflects the latest aggregated plugin references.

## Search Query Syntax

Inside `search_items.query` (or `set_workspace_view.search_query`):
- Free text matches item name, filename, note, URL, prompt, and tags. Use `"double quotes"` for exact phrases.
- `type:image|video|audio|document|archive|png|jpg|webp|...`
- `tag:<name>` (quote if it contains spaces, e.g. `tag:"ui design"`)
- `folder:<folderId>` or `folder:none`
- `color:#RRGGBB`
- `orientation:landscape|portrait|square`
- `size:small|medium|large` (`<1MB`, `1–10MB`, `>10MB`)
- `rating:1` .. `rating:5`
- `has:url|note|prompt|tag|folder` / `no:url|note|prompt|tag|folder`
- `is:untagged` / `is:uncategorized`

## Best Practices & Guardrails

1. **Batch over loops**: Every tool natively handles both single (`[id]`) and multiple items. Group visual inspection with `get_item_images(item_ids=[...])`, per-item edits with `update_items(updates=[...])`, and imports with `import_items(items=[...])`.
2. **Reuse existing taxonomy first**: Inspect `list_tags` and `list_folders` before creating new tags or folders.
3. **Prefer `link` for cross-library references**: Use `transfer_items(action="link")` when referencing assets across libraries without duplicating disk files, and `manage_library_links(action="scan"|"repair")` to keep links healthy.
4. **Stay token-efficient**: Start with `search_items` (summaries) and `kind="thumbnail"` images; request `get_items` or `kind="original"` only when needed.
5. **Confirm bulk trash or destructive moves**: Before trashing many items or running `remove_broken` / `move_source_behavior="delete"`, confirm with the user unless explicitly instructed.
6. **Check plugin references before invoking plugin tools**: Prefer the synced `references/*.md` doc or `get_skill(reference=...)` so you use each plugin's exact parameters and constraints.
