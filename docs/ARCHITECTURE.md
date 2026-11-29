<p align="center">
  <a href="ARCHITECTURE.md">English</a> · <a href="ARCHITECTURE.zh-CN.md">简体中文</a>
</p>

# BowerBird Technical Architecture

This document covers the multi-module repository layout, the unified NSGo `v0.4.0` architecture across desktop and mobile, the plugin system, native drag-and-drop, data & storage specification, and build internals. For quick start commands, see [README.md](../README.md).

## Architecture Overview

BowerBird is organized as a **3-module Go workspace** paired with a **pnpm JS/TS monorepo**:

- **Desktop application (`bowerbird` root module, Go `1.27`)**
  - **Primary UI shell — NSGo `v0.4.0`**: `cmd/bowerbird/` + `internal/nsapp/`. Uses NSGo's native widget tree, fine-grained signals, `ui.SidebarShell` / `SidebarShellInset`, macOS 26+ Liquid Glass appearance, multi-window support (`desktop.OpenWindow`), native `core.Video` + `nsgo/audio`, QuickLook, and `nsgocore.WebSchemeRequest` for isolated plugin previews.
  - **Shared core (`core/`)**: Pure-Go backend decoupled from any UI runtime via the `core.Host` interface (`core/host.go`). Handles `.library` SQLite indexing (`modernc.org/sqlite`), SHA-256 deduplication, unified workspace query engine (`QueryWorkspaceIndexContext`), perceptual color extraction & EXIF parsing, local asset HTTP streaming (`asset_server.go`), browser-extension REST API (`api_server.go` on `127.0.0.1:41595`), LAN mobile HTTP + WebSocket API (`mobile_api.go` + mDNS `zeroconf`), and platform-native drag/clipboard bridges.
  - **Legacy desktop shell (transition period)**: `main_mygo.go` + `internal/app/` + `internal/player/` + `mygo.json` (`github.com/egoist/mygo v0.10.0`). Retained temporarily while release packaging completes cutover to NSGo.
- **Cross-platform shared module (`shared/`, `github.com/owocc/bowerbird/shared`)**
  - Depends **only** on `github.com/nsgo-dev/nsgo v0.4.0` (zero SQLite, zero `moejs`, zero cgo) so mobile builds stay lean.
  - Provides the single source of truth for themes (`shared/theme/`) and shared headless layout calculators & native widgets (`shared/uikit/`).
- **Mobile application (`mobile-nsgo/`, `github.com/owocc/bowerbird/mobile-nsgo`)**
  - NSGo `v0.4.0` Go app embedded in a lightweight Kotlin Android host (`mobile-nsgo/android/`, Android SDK 36, `minSdk` 28, Keystore, NSD discovery, share intake, deep links).
  - Reuses `shared/theme` and `shared/uikit`, talking to the desktop's `/api/v1` HTTP + WebSocket LAN API.
- **Companion JS/TS apps & packages (`pnpm-workspace.yaml`)**
  - `extension/`: Multi-browser web clipper built with **WXT** (MV3/MV2), **React 19**, and **Tailwind CSS 4**.
  - `apps/marketplace/`: Plugin marketplace built with **TanStack Start / Router**, **React 19**, **Vite 8**, **Tailwind CSS 4**, deployed on **Cloudflare Workers**.
  - `apps/docs/`: Developer documentation site built with **Astro 7**, **`@cloudflare/nimbus-docs`**, **Pagefind**, deployed on **Cloudflare Workers**.
  - `packages/plugin-sdk/`: TypeScript types and manifest validator (`@bowerbird/plugin-sdk`).
  - `packages/ui/`: Shared React UI kit (`@workspace/ui`) consumed by the browser extension.

## Project Structure

```text
├── cmd/bowerbird/                    # Primary NSGo v0.4.0 desktop entry
│   ├── main.go                       # nsgo.Run(...) bootstrap & service wiring
│   ├── nsgo.yaml                     # NSGo app manifest (id, icons, url_schemes, build output)
│   └── assets/                       # Embedded app & tray icons
├── core/                             # UI-agnostic Go backend
│   ├── models.go                     # Domain models (Item, ImageMeta, Folder, Tag, LibraryInfo)
│   ├── library.go                    # SQLite indexing, import pipeline, folder/tag/trash CRUD
│   ├── query_engine.go               # Unified workspace query, filtering & sorting engine
│   ├── color_extractor.go            # Perceptual color palette quantizer & EXIF/image metadata parser
│   ├── asset_server.go               # Local HTTP streaming server for originals, thumbnails & icons
│   ├── api_server.go                 # Local REST API for browser extension (127.0.0.1:41595)
│   ├── mobile_api.go                 # LAN /api/v1 HTTP + WebSocket API for mobile-nsgo
│   ├── service.go                    # Application service facade
│   ├── host.go                       # Desktop runtime abstraction (windows, events, dialogs, drag)
│   └── drag_*.go                     # Native OS drag-out & clipboard (purego Darwin, cgo Darwin, OLE Windows)
├── internal/
│   ├── nsapp/                        # Primary NSGo v0.4.0 desktop UI & core.Host implementation
│   │   ├── host.go                   # Multi-window, tray, menus, global hotkeys, lite mode
│   │   ├── workspace.go              # Fine-grained Signal state & async query scheduling
│   │   ├── view_main.go              # ui.SidebarShell / SidebarShellInset shell, drop & shortcuts
│   │   ├── view_sidebar.go           # Library switcher, smart views, recursive folder tree
│   │   ├── view_header.go            # Search, sort, layout switch, zoom slider, import actions
│   │   ├── view_gallery.go           # Virtualized justified/grid gallery, selection & native drag
│   │   ├── view_inspector.go         # Single/multi-select inspector & plugin sections
│   │   ├── view_preview.go           # Native image/video/audio preview, QuickLook & WebView plugins
│   │   ├── view_secondary.go         # Setup, Settings, Logs & secondary windows
│   │   ├── glass.go                  # macOS 26+ Liquid Glass appearance styles
│   │   ├── drag_preview.go           # Composite drag preview PNG renderer
│   │   ├── plugin_preview_api.go     # bowerplugin:// scheme handler & /_api/* bridge for NSGo
│   │   └── ui_*.go                   # Reusable desktop chrome, forms, dialogs & gallery parts
│   ├── applogic/                     # Shared pure-Go desktop domain helpers (filters, history, delete plan)
│   ├── plugin/                       # Plugin host (manifest, moejs sandbox, built-ins, UI grants/sessions)
│   ├── i18n/                         # zh-CN / en dictionaries & OS language detection
│   ├── win32/                        # Windows COM / OLE IDataObject helpers
│   ├── app/                          # [Legacy] mygo/ui desktop views (retained during transition)
│   ├── player/                       # [Legacy] mygo audio/ffmpeg playback kernel
│   └── theme/                        # [Legacy] desktop theme wrapper
├── shared/                           # Independent Go module shared by desktop & mobile (NSGo v0.4.0 only)
│   ├── theme/                        # Single source of truth for JSON theme presets & token builder
│   └── uikit/                        # Shared justified/grid layout math & cross-platform NSGo widgets
├── mobile-nsgo/                      # Android NSGo v0.4.0 app + Kotlin host
├── extension/                        # WXT + React 19 multi-browser web clipper
├── apps/
│   ├── marketplace/                  # TanStack Start + Cloudflare Workers plugin marketplace
│   └── docs/                         # Astro 7 + Nimbus Docs developer documentation site
├── packages/
│   ├── plugin-sdk/                   # @bowerbird/plugin-sdk TypeScript definitions & validator
│   └── ui/                           # @workspace/ui React components for the browser extension
├── main_mygo.go                      # [Legacy] mygo desktop entry
└── mygo.json                         # [Legacy] mygo build & packaging configuration
```

---

## Plugin Architecture

The host application handles core media natively (built-in image preview plus two compiled-in playback plugins registered in `internal/plugin/official.go`: `official.audio-player` and `builtin.video`). All other format previews, metadata inspectors, tool windows, and URL resolvers (such as Markdown, PSD, AI prompt metadata, or Pinterest) are **external, zero-build plugins** distributed via `bowerbird-lab/plugins`.

Plugins extend BowerBird through two sandboxed runtimes (see [PLUGIN_SYSTEM.md](PLUGIN_SYSTEM.md) for the authoritative contract):

1. **Isolated WebView pages** (`preview.entry`, `ui.windows`, `ui.panels`):
   - Local plugin HTML/JS/CSS/WASM assets are served under `bowerplugin://localhost/<entry>` in an untrusted, isolated session (handled by `servePluginSchemeRequest` in `internal/nsapp/plugin_preview_api.go` on NSGo, and `mygo.WebView` on the legacy host).
   - Supports transparent backgrounds and controlled `/_api/*` bridge endpoints (`/_api/theme`, `/_api/settings/{key}`, `/_api/network`, `/_api/asset`, `/_api/asset/raw`, `/_api/asset/save`) gated by `permissions` and explicit user consent (`UIGranted` SHA-256 fingerprint).
2. **`moejs` in-process sandbox hooks** (`main` + `hooks`):
   - Zero-build `.js` / `.ts` modules executed inside the embedded `github.com/MoeForge/moejs` runtime (no DOM, no Node process, 256 MB heap cap, 60s timeout).
   - Standard hooks: `resolveUrl`, `inspect` (returns declarative JSON rendered natively by the host), `actions`, `runAction`, and `thumbnail`.

---

## Native Drag & Drop Out of the Window

Dragging assets from the native gallery to external applications (Finder, Explorer, Figma, Photoshop, browsers, etc.) is initiated directly from Go via `core.StartNativeFilesDrag` / `LibraryManager.StartDragItems`:

- **macOS — pure Go (`core/drag_darwin_nocgo.go`, `!cgo`)**: Used by cgo-free NSGo builds. Calls AppKit (`NSDraggingSession`, `NSDraggingItem`, `NSURL`, `NSPasteboard`) directly through `github.com/ebitengine/purego/objc`, attaching composite drag preview PNGs (`internal/nsapp/drag_preview.go`) and publishing `public.file-url` + `NSFilenamesPboardType`.
- **macOS — cgo (`core/drag_darwin.go`, `cgo`)**: Objective-C / AppKit implementation used when building with `CGO_ENABLED=1` (e.g., legacy `mygo` builds).
- **Windows (`core/drag_windows.go` + `internal/win32/`)**: Builds a shell `IDataObject` via `SHCreateDataObject` (`CF_HDROP`, `FileGroupDescriptorW`, `FileContents`) and runs OLE `DoDragDrop` with `DROPEFFECT_COPY` so external drop targets can never move or delete library files.

### Drag & Drop Tracing

Every step of the drag-and-drop pipeline is logged to `drag-debug.log` in the user data directory (`%APPDATA%\bowerbird\drag-debug.log` on Windows, `~/Library/Application Support/bowerbird/drag-debug.log` on macOS). Set `BOWERBIRD_USER_DATA_DIR` to override the directory during tests.

---

## Data & Storage Architecture Specification

BowerBird enforces a strict physical separation between **User Libraries** and **Application State Data**:

```text
┌────────────────────────────────────────────────────────┐
│ 1. User Asset Library (Portable Container Package)     │
│    e.g. ~/Pictures/Designs.library/                    │
│    ├── items/<id>/<filename>   (random uppercase ID)   │
│    ├── items/<id>/thumbnail.jpg                        │
│    ├── items/<id>/metadata.json                        │
│    └── index.db (SQLite cache + SHA-256 hex index)     │
└────────────────────────────────────────────────────────┘

┌────────────────────────────────────────────────────────┐
│ 2. Application User Data Directory (<UserDataDir>)     │
│    macOS:   ~/Library/Application Support/bowerbird/   │
│    Windows: %APPDATA%\bowerbird\                       │
│    Linux:   ~/.config/bowerbird/                       │
│    ├── user_data.json       # Core library & app state │
│    ├── native-ui.json       # Desktop UI preferences   │
│    ├── native-plugins.json  # Plugin enable & settings │
│    ├── themes/              # User JSON theme overrides│
│    ├── app.log              # Diagnostics runtime logs │
│    ├── drag-debug.log       # Drag & Drop trace logs   │
│    └── plugins/             # Installed remote plugins │
│        └── <plugin-id>/     # Extracted plugin bundle  │
│            ├── plugin.json                             │
│            ├── index.js     # Optional moejs hooks     │
│            └── view.html    # Optional WebView UI      │
└────────────────────────────────────────────────────────┘
```

### Plugin Ecosystem & Distribution

1. **Source repository (`bowerbird-lab/plugins` `main` branch)**: Official and community zero-build plugins (`plugin.json`, optional `index.js` / `view.html` / `ui/`).
2. **Dual-channel distribution**: Automated publishing to the `repo` orphan branch (`index.min.json`, `registry.json`, `repo/<id>/plugin.json`) and GitHub Releases (`<plugin-id>-v<version>.zip`).
3. **Marketplace resolution**: `apps/marketplace` reads `PLUGIN_REPO_INDEX_URL` and serves direct release downloads from `PLUGIN_RELEASE_BASE_URL` without proxying.

---

## Build & Packaging Internals

### NSGo Desktop & Mobile Builds

- **Desktop (`cmd/bowerbird`)**: Built with `go tool nsgo build cmd/bowerbird` (configured in `cmd/bowerbird/nsgo.yaml`, output to `dist/nsgo`). On macOS, native file drag-out works without cgo thanks to `core/drag_darwin_nocgo.go` (`purego`).
- **Android (`mobile-nsgo`)**: Built via `mobile-nsgo/scripts/build-aar.sh android_arm64` followed by `cd mobile-nsgo/android && ./gradlew assembleDebug` (see `.github/workflows/android.yml` and [mobile-nsgo/README.md](../mobile-nsgo/README.md)).

### Legacy `mygo` Packaging & cgo Requirement

The current desktop release workflow (`.github/workflows/release-app.yml`) and `pnpm build:app:*` scripts still build via `go tool mygo build` (routed through `scripts/mygo.mjs`, which sets `CGO_ENABLED=1` for cgo macOS bindings such as `core/sysicon_darwin.go`, `core/videothumb_darwin.go`, and `core/drag_darwin.go`).

On Windows, `go tool mygo build -platform windows/amd64` outputs both the portable executable and an NSIS installer under `build/mygo/windows-amd64/` (requires `makensis` on `PATH` for local builds). CI publishes `bowerbird-windows-x64-portable.exe` and `bowerbird-windows-x64-installer.exe`, macOS `.dmg` + `.app.tar.gz` (`arm64` / `x64`), and Linux `.deb` + `.tar.gz`.

### Workspace Package Resolution (JS/TS)

`@bowerbird/plugin-sdk` and `@workspace/ui` are consumed directly from TypeScript sources inside the workspace (`workspace:*`), while `pnpm --filter @bowerbird/plugin-sdk build` generates `dist/` for npm publishing (`.github/workflows/publish-sdk.yml`).
