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
  <a href="https://github.com/bowerbird-lab/bowerbird/actions/workflows/ci.yml"><img src="https://github.com/bowerbird-lab/bowerbird/actions/workflows/ci.yml/badge.svg" alt="CI" height="22"></a>
  <a href="https://awesomensgo.dev/apps/bowerbird"><img src="https://awesomensgo.dev/badge.svg" alt="Listed on Awesome NSGo" height="22"></a>
</p>

---

Point BowerBird at a folder of images and video and it becomes a portable `.library` package: every file is SHA-256 hashed, thumbnailed, palette-extracted, and indexed locally with SQLite. No upload, no account, no cloud.

BowerBird is built on a unified **Go + [NSGo](https://github.com/nsgo-dev/nsgo)** native UI architecture at the repository root (`main.go`, `internal/nsapp`, `android/`), sharing themes and UI primitives via `shared/` and peer-to-peer connectivity via `pkg/connect` and `pkg/peerserver`. The repository also houses the browser clipper extension (`extension/`) and plugin SDK (`packages/plugin-sdk`).

## Features

- **Deduplicated, portable libraries** — Each item lives in its own directory (`items/<id>/<filename>`) with a unique random ID, paired with `index.db` (pure-Go SQLite via `modernc.org/sqlite`, with SHA-256 `hex` deduplication) and per-item `metadata.json`. App preferences and installed plugins stay separate in your OS user data directory.
- **Visual search & filtering** — Automatic dominant color & 6-color palette extraction, perceptual ΔE color matching, EXIF metadata, virtual folders, tags, multi-page collections, and orientation/type filters.
- **Native desktop experience** — Justified & grid virtualized gallery, multi-window mode, inset sidebar & macOS 26+ Liquid Glass appearance, inline preview (image, native video/audio, Spacebar QuickLook), and native OS drag-out to external apps (pure-Go `purego` on macOS, OLE `CF_HDROP` on Windows).
- **Extensible plugin system** — Built-in core media playback (`audio`, `video`) plus external zero-build plugins combining isolated `bowerplugin://` WebView pages (`preview.entry`, `ui.windows`, `ui.panels`) and in-process `moejs` sandbox hooks (`resolveUrl`, `inspect`, `actions`, `runAction`, `thumbnail`).
- **Companion ecosystem** — NSGo Android app syncing over LAN (`/api/v1` HTTP + WebSocket + mDNS), WXT/React multi-browser web clipper (`extension/`), standalone [plugin marketplace](https://github.com/bowerbird-lab/marketplace), and [developer docs site](https://github.com/bowerbird-lab/docs).

## Development & Build

All root scripts are defined in `package.json` (requires Go `1.27+` and `bun`).

### Run in Development

```bash
bun dev                  # NSGo native app (root)
bun run check:nsgo       # Validate NSGo desktop app configuration & build

bun run dev:extension    # Browser extension (Chrome; :firefox also available)
```

### Build

```bash
# Desktop (NSGo)
bun run build               # Current platform (output: dist/nsgo)
bun run build:app:macos     # macOS (macos_arm64 + macos_x64)
bun run build:app:windows   # Windows (windows_x64)
bun run build:app:linux     # Linux (linux_x64)

# Mobile (NSGo Android — unified root app)
# go tool nsgo build -embed -target android_arm64 . && cd android && ./gradlew assembleDebug

# JS/TS Workspace Targets
bun run build:packages      # Shared TypeScript packages (@bowerbird/plugin-sdk, @workspace/ui)
bun run build:extension     # Browser extension (Chrome; :firefox / :edge / :safari)
```

### Test & Clean

```bash
bun run test             # go test ./...
bun run test:nsgo        # go test -v ./internal/nsapp/... ./shared/...
bun run test:watch       # go test -count=1 -v ./...
bun run typecheck        # Typecheck all JS/TS packages
bun run clean            # Remove build outputs
```

## Documentation

- [Plugin SDK](packages/plugin-sdk/README.md) — TypeScript types, manifest validator (`core/plugin_manifest.go` / `packages/plugin-sdk/src/manifest.ts`), and plugin authoring guide.
- [Android Host](android/) — Android NSGo + Kotlin host for QR scanning, mDNS discovery, and share intake.
- [Browser Extension](extension/README.md) — WXT web clipper features and local desktop REST API.
- [Changelog](CHANGELOG.md) — Release history.
