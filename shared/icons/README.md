# Shared SVG Icons (`shared/icons`)

This directory is the single source of truth for SVG icons used across Bowerbird's NSGo desktop (`internal/nsapp`, `pkg/ui`), shared (`shared/uikit`), and mobile (`mobile-nsgo`) clients.

## Directory Layout

- `svg/outline/*.svg` — Standalone SVG icon files (24×24 `viewBox="0 0 24 24"`, using `currentColor` so NSGo theme colors apply automatically).
- `icons.go` — Embeds `svg/outline/*.svg` via `//go:embed svg/outline/*.svg`, provides lazy-parsed `func() *core.SVG` accessors, dynamic lookup (`Load`, `Raw`, `Names`), and unified library icon helpers (`LibraryChoices`, `LibraryIcon`).

## Updating or Adding an Icon

1. Edit or replace an existing `.svg` file under `svg/outline/` (keep `viewBox="0 0 24 24"` and `currentColor` for theme-aware tinting). Both desktop and mobile pick up the change on rebuild.
2. To add a new icon:
   - Place `<kebab-name>.svg` under `svg/outline/`.
   - Add its `lazyIcon` cache and PascalCase accessor in `icons.go` (or load dynamically via `icons.Load("<kebab-name>")`).
   - Run `go test ./...` inside `shared/` to verify the SVG parses cleanly.
