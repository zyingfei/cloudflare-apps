# Cloudflare Apps

> Monorepo for two separate Cloudflare-facing apps:
> `Upgrade Scope` and `HN Watcher`.
>
> Naming note: the GitHub repository slug is `cloudflare-apps`. The current public
> Upgrade Scope Pages URL is still `https://context-index.pages.dev/`.

![upgrade-scope-status](https://img.shields.io/badge/upgrade--scope-Phase%201%20in%20progress-orange)
![stack](https://img.shields.io/badge/stack-Go%20%C2%B7%20Postgres%20%C2%B7%20tree--sitter%20%C2%B7%20React%20%C2%B7%20Cloudflare-blue)
![llm](https://img.shields.io/badge/LLM%20on%20hot%20path-none-brightgreen)

## App Index

### 1. Upgrade Scope

- path: `apps/upgrade-scope/`
- purpose: deterministic upgrade-impact analysis for real repositories
- current public URL: `https://context-index.pages.dev/`
- current state: core repo ingest, impact report flow, and Pages Access front door are implemented
- start here:
  - `apps/upgrade-scope/backend/internal/`
  - `apps/upgrade-scope/functions/`
  - `apps/upgrade-scope/frontend/src/App.tsx`
  - `docs/pitch.md`
  - `docs/demo.md`
  - `implementation_plan_mvp.md`

### 2. HN Watcher

- path: `apps/hn-watcher/`
- purpose: publish the local Hacker News watcher archive as a static Pages app
- source of truth: `~/.codex/automations/hackernews-watchers`
- current mechanism: fingerprint archive content, rebuild static site, deploy to Cloudflare Pages
- start here:
  - `apps/hn-watcher/README.md`
  - `apps/hn-watcher/scripts/sync-content.mjs`
  - `scripts/publish-hn-watchers.sh`
  - `scripts/run-hn-publish-service.sh`

## App 1 - Upgrade Scope

> Upgrade-impact analysis for your code.
> Dependabot tells you a dep can upgrade. Snyk tells you if it is a security
> risk. Upgrade Scope tells you which lines of your code will break, with
> `file:line` precision, before you open the PR.

### Why it exists

See [`docs/pitch.md`](docs/pitch.md) for the full problem statement. TL;DR:
Dependabot generates upgrade PRs, Snyk flags security issues, and neither tells
you which lines of your application code are likely to break before you merge.
Release notes are prose, `grep` is the status quo, and LLM upgrade assistants
are weakest exactly where precision matters. The product wedge here is a
deterministic pipeline backed by source parsing and Postgres.

### The 15-second demo

```text
$ open the current public URL

┌─────────────────────────────────────────────────────────────┐
│  Paste a GitHub repo URL                                    │
│  https://github.com/t3-oss/create-t3-app                    │
│                                                             │
│  ✓ Cloned (shallow)                                         │
│  ✓ Parsed 147 files, 2,412 symbols (8.2s, deterministic)    │
│                                                             │
│  Dependency:  [ next ▾ ]        Target: [ 15.0.0 ▾ ]        │
│                                                             │
│  ▸ Analyze upgrade                                          │
└─────────────────────────────────────────────────────────────┘

  IMPACT REPORT — next 14.2.3 → 15.0.0

  ⚠ 12 files use  `getServerSideProps`      removed in 15.0.0
    → src/pages/dashboard/index.tsx:14
    → src/pages/team/[id].tsx:22
    → ... 10 more

  ⚠  3 files use  `unstable_cache`          changed in 14.2.0
    → src/lib/cache.ts:8
    → ... 2 more

  ✓  8 files use  `router.push`             unchanged
  ✓ 14 files use  `Link`                    unchanged

  Total effort: ~15 files to touch. Estimated: 2-3 hours.
```

### How it works

```text
  ┌────────────┐   paste repo URL   ┌──────────────┐    clone + parse    ┌──────────────────┐
  │  Browser   │───────────────────▶│  Cloudflare  │────────────────────▶│   OCI VM         │
  │ React SPA  │                    │  Pages + CF  │                     │ ─────────────── │
  │            │◀───────────────────│    Tunnel    │◀────────────────────│ Go API           │
  └────────────┘   impact report    └──────────────┘     JSON            │ repo parser      │
                                                                         │ Postgres FTS     │
                                                                         └────────┬─────────┘
                                                                                  │
                                  ┌─────────────────┐     github.com/vercel/next.js
                                  │ Knowledge-Base  │◀──── ... /facebook/react
                                  │ Sync + Seeds    │◀──── ... /stripe/stripe-node
                                  │                 │◀──── ... /vitejs/vite
                                  │                 │◀──── ... /tailwindlabs/tailwindcss
                                  │                 │◀──── (GitHub Releases API)
                                  └────────┬────────┘
                                           │  curated sync rules today,
                                           │  richer extractor planned
                                           ▼
                                  ┌─────────────────┐
                                  │  api_changes    │  removed, renamed,
                                  │     table       │  signature_change,
                                  │                 │  deprecated
                                  └─────────────────┘
```

Two deterministic pipelines feed one JOIN.

### Access boundary

Cloudflare Access is the auth layer for the Pages front door.

Current verification as of 2026-04-16:

- unauthenticated requests to `https://context-index.pages.dev/` redirect to
  `zyingfei.cloudflareaccess.com`
- unauthenticated requests to
  `https://context-index.pages.dev/api/v1/search` also redirect through Access
- `/.well-known/cloudflare-access-protected-resource/` reports `protected: true`
- this audit did not re-run a full post-login session through the Pages BFF

Repo-side auth contract:

- `apps/upgrade-scope/functions/_middleware.ts` validates the Access JWT at the
  edge when `CF_ACCESS_TEAM_DOMAIN` and `CF_ACCESS_AUD` are configured
- `apps/upgrade-scope/functions/api/[[path]].ts` strips spoofable auth headers
  from the browser request, then authenticates the BFF-to-origin hop with
  either an Access service token or a Pages BFF shared secret
- the proxy forwards the authenticated user identity to origin as
  `X-Upgrade-Scope-User-Email`, `X-Upgrade-Scope-User-Subject`, and
  `X-Upgrade-Scope-Auth-Type`
- `REQUIRE_AUTH=true` on the backend makes repo ingest, impact, and fallback
  search reject unauthenticated requests
- if the Access env vars are unset, middleware bypasses user login so local
  development still works

This follows Cloudflare's recommended split: user auth at Access, machine auth
with service tokens.

### Release-note pipeline

Current implementation:

- the poller syncs a curated knowledge base for the demo path today
- it fetches the Next.js and urllib3 release and migration material
- it stores that source material in Postgres
- it writes deterministic `api_changes` rows with seeded extraction logic

Planned target shape:

- release notes flow through a richer tree-sitter-markdown extractor
- per-project adapters replace today's narrower seeded logic

The current output is one row per changed symbol:
`(dep, version, symbol, change_type, detail, source_url)`.

### Repo-source pipeline

The user pastes a GitHub URL. The backend:

1. Shallow-clones the repo.
2. Parses manifests and source files with a deterministic heuristic extractor.
3. Extracts function calls, imports, type references, and JSX component usage
   as rows in `code_symbols`.
4. Parses dependency manifests to determine which deps the repo actually uses.

The current implementation does not do full TypeScript type resolution. Matching
is based on symbol name plus import path. That keeps the pipeline explainable,
but it can still produce false positives on symbol collisions. The planned
tree-sitter-based parser is documented in the implementation plan and is not
fully landed yet.

### The JOIN

```sql
SELECT cs.file, cs.line, ac.symbol, ac.change_type, ac.detail
FROM code_symbols cs
JOIN api_changes ac
  ON cs.symbol = ac.symbol
 AND cs.import_path LIKE ac.dep || '%'
WHERE cs.repo_id = $1
  AND ac.dep = $2
  AND ac.version > $3
  AND ac.version <= $4
ORDER BY ac.change_type, cs.file;
```

That is the core query: fast, inspectable, and explainable.

### The fallback

When the impact report is empty or low-confidence, the same page offers a
Postgres FTS search over raw release notes using `websearch_to_tsquery`,
`ts_rank_cd`, and `ts_headline`. It is still deterministic, but it falls back
to prose instead of structured symbol matches.

### Local quickstart

```bash
# 1. start postgres + run migrations
docker compose up -d postgres
make migrate

# 2. start the backend
cd apps/upgrade-scope/backend && go run ./cmd/api

# 3. sync the current knowledge base for the demo path
make poll

# 4. start the frontend
cd ../frontend && npm install && npm run dev

# 5. open and try the golden demo path
open http://localhost:5173
```

Try:

- repo: `https://github.com/t3-oss/create-t3-app`
- dependency: `next`
- target: `15.0.0`

See [`docs/demo.md`](docs/demo.md) for the 2-minute walkthrough.

### Current status

Current state:

- repo ingest, impact analysis, source-derived dependency and version selection,
  and the FTS fallback are implemented in the current codebase
- the live Pages front door at `https://context-index.pages.dev/` is verified
  as Cloudflare Access-protected
- the post-login Pages/BFF flow was not re-verified in this audit

Still open:

- tree-sitter-backed release-note poller and structured extractor pipeline
- tree-sitter-backed TS/JS symbol extraction
- authenticated end-to-end verification of the Pages plus Pages Functions BFF
  flow behind Cloudflare Access
- verified K3s, Postgres, and origin deployment evidence for the public demo
  path
- CI/CD, backups, metrics, and load baseline
- incremental multi-hop upgrade analysis across intermediate versions

### Plan and roadmap

Nothing in the research or detailed plan is dropped. The current phasing is:

- Phase 1: core product plus edge and platform baseline
- Phase 2: ops hardening
- later roadmap: Rust, Python, hybrid repos, async jobs, report history,
  broader adapter coverage, and PR/CI integrations

Primary planning docs:

- [`implementation_plan_mvp.md`](implementation_plan_mvp.md)
- [`implementation_plan_detailed.md`](implementation_plan_detailed.md)
- [`docs/roadmap.md`](docs/roadmap.md)

### Key files

- `apps/upgrade-scope/backend/internal/` — backend ingest, analysis, and API
- `apps/upgrade-scope/functions/` — Pages Functions BFF and Access front door
- `apps/upgrade-scope/frontend/src/App.tsx` — report UI
- `docs/pitch.md` — product framing
- `docs/demo.md` — interview walkthrough

## App 2 - HN Watcher

> Separate app for publishing the local Hacker News watcher archive as a static
> Cloudflare Pages site.

This app is intentionally separate from Upgrade Scope. It shares repo tooling
and the Cloudflare Pages Access helper package, but it is not part of the
dependency-ingest, release-extraction, or impact-query runtime.

### What it publishes

Source of truth:

- `~/.codex/automations/hackernews-watchers`

Published archive surfaces:

- latest day view
- daily archive
- thread notes
- raw run history
- `feed.xml`

Excluded from publish output:

- `memory.md`

### How it works

```text
  ┌──────────────────────────────────────────────┐
  │ Local watcher automation                     │
  │ ~/.codex/automations/hackernews-watchers    │
  │ writes: daily/, runs/, threads/, memory.md  │
  └───────────────────────┬──────────────────────┘
                          │
                          │ publish-hn-watchers.sh
                          ▼
                ┌───────────────────────┐
                │ fingerprint source    │  daily/*.md + runs/*.md + threads/*.md
                │ compare cached sha256 │  skip if unchanged
                └───────────┬───────────┘
                            │
                            │ npm run build
                            ▼
                ┌───────────────────────┐
                │ apps/hn-watcher       │
                │ sync-content.mjs      │
                │ builds static archive │
                │ excludes memory.md    │
                └───────────┬───────────┘
                            │
                            │ wrangler pages deploy
                            ▼
                ┌───────────────────────┐
                │ Cloudflare Pages      │
                │ project: hn-watchers  │
                │ Access at the edge    │
                └───────────────────────┘
```

Mechanism summary:

1. The watcher automation writes archive updates under
   `~/.codex/automations/hackernews-watchers`.
2. `scripts/publish-hn-watchers.sh` fingerprints `daily/`, `runs/`, and
   `threads/` by file name, mtime, and size.
3. If the fingerprint is unchanged, the publish pass exits immediately.
4. When enabled, the publish script runs `git pull --ff-only github main`, but
   only if the repo worktree is clean.
5. `apps/hn-watcher/package.json` runs `sync-content.mjs` during
   `npm run build`, so the static site is rebuilt from the archive source on
   each publish pass.
6. The deploy target is Cloudflare Pages project `hn-watchers`.
7. `scripts/run-hn-publish-service.sh` is the launchd-safe wrapper. It uses a
   lock directory to prevent concurrent runs and appends service logs to
   `~/Library/Logs/hn-watchers-publish.log`.

### Local usage

```bash
make hn-sync
make hn-web
make hn-build
make hn-watcher-deploy
```

Equivalent app-local usage:

```bash
cd apps/hn-watcher
npm install
npm run dev
```

You can override the watcher archive source for local builds:

```bash
HN_WATCHERS_SOURCE_DIR=/path/to/archive npm run build
```

### Scheduled publish path

Install the local macOS `launchd` agent:

```bash
make hn-watcher-agent-install
```

Current scheduled times:

- `01:22`
- `05:22`
- `09:22`
- `13:22`
- `17:22`
- `21:22`

Operational notes:

- the publish pass stays behind the writer and does not poll continuously
- unchanged archives skip immediately
- concurrent runs are locked out
- logs land in:
  - `~/Library/Logs/hn-watchers-publish.log`
  - `~/Library/Logs/hn-watchers-publish.error.log`

Uninstall:

```bash
make hn-watcher-agent-uninstall
```

### App-specific docs and code

- [`apps/hn-watcher/README.md`](apps/hn-watcher/README.md)
- `apps/hn-watcher/scripts/sync-content.mjs`
- `scripts/publish-hn-watchers.sh`
- `scripts/run-hn-publish-service.sh`

## Shared Repo Components

Shared building blocks:

- `packages/edge-auth/` — shared Cloudflare Pages Access helper
- `infra/tunnel/` — Cloudflare Tunnel configuration
- `docs/` — product pitch, demo script, and roadmap
- `PREREQUISITES.md` — machine and CLI setup notes

Repo map:

```text
cloudflare-apps/
├── README.md
├── apps/
│   ├── upgrade-scope/
│   └── hn-watcher/
├── packages/
│   └── edge-auth/
├── docs/
├── implementation_plan_mvp.md
├── implementation_plan_detailed.md
└── PREREQUISITES.md
```

Built as an interview project in public. PRs and issues welcome.
