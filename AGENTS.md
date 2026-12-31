# BowerBird

Go modules: `.` (unified NSGo app + core), `shared/` (NSGo shared). JS/TS workspace: `packages/plugin-sdk`, `packages/ui`, `extension`.

Checks:
- `go test -run TestArch . && go test ./core ./internal/plugin ./internal/nsapp ./pkg/connect ./pkg/peerserver`
- `bun run --filter @bowerbird/plugin-sdk check`

Rules:
- Do not add comments to application code — code is the best comment. Keep only compiler/toolchain directives (e.g. `//go:build`, `//go:embed`, `//go:uintptrescapes`, `//export`, cgo preambles, `eslint-disable`) and cross-platform adaptation comments explaining genuine OS/platform quirks or ABI constraints.
