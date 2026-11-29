<div align="center">
  <img src="assets/branding/banner.jpg" alt="BowerBird — a local-first asset and design library manager" width="100%">
</div>

<h1 align="center">BowerBird</h1>

<p align="center">
  <strong>Your design library, on your own disk.</strong><br>
  A local-first asset manager for people who have too many files and too little patience.
</p>

<p align="center">
  <a href="README.md">English</a> · <a href="README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="https://awesomensgo.dev/apps/bowerbird"><img src="https://awesomensgo.dev/badge.svg" alt="Listed on Awesome NSGo" height="22"></a>
  <a href="https://awesomemygo.dev/apps/bowerbird"><img src="https://awesomemygo.dev/badge.svg" alt="Listed on Awesome MyGo" height="22"></a>
</p>

---

Point BowerBird at a folder of images and video and it becomes a portable `.library` package: every file is SHA-256 hashed, thumbnailed, palette-extracted, and indexed locally with SQLite. No upload, no account, no cloud.

BowerBird is built on a unified **Go + [NSGo](https://github.com/nsgo-dev/nsgo) (`v0.4.0`)** native UI architecture across desktop (`cmd/bowerbird`, `internal/nsapp`) and Android (`mobile-nsgo`), sharing themes and UI primitives via `shared/`. The same monorepo also houses the browser clipper extension, plugin marketplace, plugin SDK, and developer docs site.

> **Transition note:** The legacy `mygo` desktop entry (`main_mygo.go` / `internal/app`) and its `mygo` release pipeline remain in-tree during the NSGo cutover.

## Features

- **Deduplicated, portable libraries** — Each item lives in its own directory (`items/<id>/<filename>`) with a unique random ID, paired with `index.db` (pure-Go SQLite via `modernc.org/sqlite`, with SHA-256 `hex` deduplication) and per-item `metadata.json`. App preferences and installed plugins stay separate in your OS user data directory.
- **Visual search & filtering** — Automatic dominant color & 6-color palette extraction, perceptual ΔE color matching, EXIF metadata, virtual folders, tags, multi-page collections, and orientation/type filters.
- **Native desktop experience** — Justified & grid virtualized gallery, multi-window mode, inset sidebar & macOS 26+ Liquid Glass appearance, inline preview (image, native video/audio, Spacebar QuickLook), and native OS drag-out to external apps (pure-Go `purego` on macOS, OLE `CF_HDROP` on Windows).
- **Extensible plugin system** — Built-in core media playback (`audio`, `video`) plus external zero-build plugins combining isolated `bowerplugin://` WebView pages (`preview.entry`, `ui.windows`, `ui.panels`) and in-process `moejs` sandbox hooks (`resolveUrl`, `inspect`, `actions`, `runAction`, `thumbnail`).
- **Companion ecosystem** — NSGo Android app syncing over LAN (`/api/v1` HTTP + WebSocket + mDNS), WXT/React multi-browser web clipper (`extension/`), TanStack Start plugin marketplace (`apps/marketplace/`), and Astro docs site (`apps/docs/`).

## Development & Build

All root scripts are defined in `package.json` (requires Go `1.27+` and `pnpm`).

### Run in Development

```bash
pnpm dev:nsgo            # NSGo v0.4.0 native desktop app (cmd/bowerbird)
pnpm check:nsgo          # Validate NSGo desktop app configuration & build
pnpm dev                 # Legacy mygo desktop app (via scripts/mygo.mjs, CGO_ENABLED=1)

pnpm dev:marketplace     # Plugin marketplace (apps/marketplace)
pnpm dev:docs            # Developer docs site (apps/docs)
pnpm dev:extension       # Browser extension (Chrome; :firefox also available)
```

### Build

```bash
# Desktop (NSGo)
pnpm build:nsgo          # Build NSGo desktop app (output: dist/nsgo)

# Desktop (legacy mygo packaging & CI release targets)
pnpm build               # Current platform
pnpm build:app:macos     # macOS (darwin/arm64 + darwin/amd64)
pnpm build:app:windows   # Windows amd64 (portable exe + NSIS installer)
pnpm build:app:linux     # Linux amd64

# Mobile (NSGo Android — see mobile-nsgo/README.md)
# cd mobile-nsgo && ./scripts/build-aar.sh android_arm64 && cd android && ./gradlew assembleDebug

# JS/TS Workspace Targets
pnpm build:packages      # Shared TypeScript packages (@bowerbird/plugin-sdk, @workspace/ui)
pnpm build:extension     # Browser extension (Chrome; :firefox / :edge / :safari)
pnpm build:marketplace   # Plugin marketplace
pnpm build:docs          # Developer docs site
```

### Test & Clean

```bash
pnpm test                # go test ./...
pnpm test:nsgo           # go test -v ./internal/nsapp/... ./shared/...
pnpm test:watch          # go test -count=1 -v ./...
pnpm typecheck           # Typecheck all JS/TS packages
pnpm clean               # Remove build outputs
```

## Documentation

- [Technical Architecture](docs/ARCHITECTURE.md) — Multi-module NSGo architecture, project layout, native drag & drop, plugin host, storage specification, and build internals.
- [Plugin System Specification](docs/PLUGIN_SYSTEM.md) — Single source of truth for `plugin.json`, `bowerplugin://` WebView bridge (`/_api/*`), and `moejs` sandbox hooks.
- [Mobile Client (NSGo)](mobile-nsgo/README.md) — Android NSGo + Kotlin host architecture and build instructions.
- [Browser Extension](extension/README.md) — WXT web clipper features and local desktop REST API.
- [Changelog](CHANGELOG.md) — Release history.
