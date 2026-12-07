# BowerBird

Go modules: `.` (unified NSGo app + core), `shared/` (NSGo shared). JS/TS workspace: `packages/plugin-sdk`, `packages/ui`, `extension`.

Checks:
- `go test -run TestArch . && go test ./core ./internal/plugin ./internal/nsapp ./pkg/connect ./pkg/peerserver`
- `pnpm --filter @bowerbird/plugin-sdk check`
