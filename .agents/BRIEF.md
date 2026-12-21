# Brief: lumen

Zero-config, single-binary self-hosted streaming dashboard: movies, series, anime, free-to-air live TV and torrent
streaming in the browser. Go backend with an embedded Vite/React 19 SPA; v1.0.0 released; served at `/lumen/` on the Macmini.

## Map
```text
lumen/
├── cmd/lumen/              Go entry point
├── internal/               server, scrapers, metadata, live (TV), streaming, state, personalization, netguard
├── src/                    React SPA: app/, components/, lib/, types/, main.tsx
├── src/vendor/design-system  ASDLC design-system atoms vendored at a pinned commit
├── web/embed.go            embeds the built SPA from web/dist/
├── tests/                  Node tests for the SPA logic (*.test.ts); e2e/ browser suite (npm run test:e2e)
├── .specs/records/         spec records: the source of truth
├── TECH_STACK.md           stack, design-system binding, deploy
├── deploy/                 CasaOS and Unraid templates
└── Dockerfile              container build (compose.yaml)
```

## Check
`([ -d node_modules ] || npm ci --silent) && npm test && npm run lint && python3 ~/Repos/asdlc-meta-specs/tools/spec.py --root . check --strict && go test ./...`

`.agents/observe` prints how the live server does and which claims real use contradicts: look there first.

## Do not edit
1. `web/dist/`: built by `npm run build`; only `.gitkeep` is committed.
2. `src/vendor/design-system/`: re-vendor from asdlc-meta-designsystem at a pinned commit.
3. `specs/`: rendered from `.specs/records/`.

## Rules
1. Change a record in `.specs/records/` before the code; records stay stack-agnostic.
2. Tests need Node with TypeScript stripping (Node 22 from `~/.local/opt/node`).
3. Stay zero-config: no mandatory accounts or API keys; optional keys come from the environment (`.env.example`).
