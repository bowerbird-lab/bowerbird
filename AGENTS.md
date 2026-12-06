# BowerBird

Go modules: `.` (desktop/core), `shared/` (NSGo shared), `mobile-nsgo/` (Android). JS/TS workspace: `packages/plugin-sdk`, `packages/ui`, `extension`.

Checks:
- `go test -run TestArch . && go test ./core ./internal/plugin ./internal/nsapp`
- `pnpm --filter @bowerbird/plugin-sdk check`
