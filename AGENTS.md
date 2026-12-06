# BowerBird

Go modules: `.` (desktop/core), `shared/` (NSGo shared), `mobile-nsgo/` (Android). JS/TS workspace: `packages/plugin-sdk`, `apps/docs`, `apps/marketplace`, `extension`.

Checks:
- `go test -run TestArch . && go test ./core ./internal/plugin ./internal/nsapp`
- `pnpm --filter @bowerbird/plugin-sdk check`
- `pnpm --filter bowerbird-docs check`
