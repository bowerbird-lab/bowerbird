# Shared Icons (`shared/icons`)

This directory is the single source of truth for icons used across Bowerbird's NSGo desktop (`internal/nsapp`, `pkg/ui`, `pkg/gallery`, `pkg/preview`, `pkg/thumb`), shared (`shared/uikit`), and mobile clients.

All built-in icons are sourced from [`github.com/kubai087/kubai-icons/packages/nsgo/line`](https://icons.kubai.design/docs/nsgo/) using the `line.Outline` variant (default stroke width `2`). No standalone SVG icon files are maintained in this repository.

## Usage

- `icons.Node(fn, size, tint)` — renders a reactive icon node that follows color and icon signal changes (including opacity via `Style.Opacity`).
- `icons.Static(ic, size, color)` — renders a static icon node in a fixed color.
- `icons.SVG(fn, color)` — returns a cached `*core.SVG` rendered in the given color (for `nsgo/ui` slots that require `func() *core.SVG`).
- `icons.FromSVG(svg)` — wraps a custom third-party plugin `.svg` file so its `currentColor` tinting continues to work.
- `icons.Load(name)` — resolves icons by kebab-case name (including legacy aliases) for plugin `formatIcons` overrides.

## Adding an Icon

1. Add a `lazyIcon` cache and PascalCase accessor in `icons.go` referencing `line.<IconName>`.
2. Register its kebab-case name in `registry`.
3. Run `go test ./...` inside `shared/` to verify loading, caching, and color rasterization.
