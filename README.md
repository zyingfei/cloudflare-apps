# Context Index

> **Upgrade-impact analysis for your code.**
> Dependabot tells you a dep _can_ upgrade. Snyk tells you if it's a _security_ risk. Context Index tells you **which lines of your code** will break — with `file:line` precision, before you open the PR.

![status](https://img.shields.io/badge/status-Phase%201%20in%20progress-orange)
![stack](https://img.shields.io/badge/stack-Go%20%C2%B7%20Postgres%20%C2%B7%20tree--sitter%20%C2%B7%20React%20%C2%B7%20Cloudflare-blue)
![llm](https://img.shields.io/badge/LLM%20on%20hot%20path-none-brightgreen)

---

## The 15-second demo

```
$ open the current public URL

┌─────────────────────────────────────────────────────────────┐
│  Paste a GitHub repo URL                                    │
│  https://github.com/t3-oss/create-t3-app                    │
│                                                             │
│  ✓ Cloned (shallow)                                         │
│  ✓ Parsed 147 files, 2,412 symbols (8.2s, tree-sitter)      │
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

That's the product. Everything below is how it's built.

---

## Why this exists

See [`docs/pitch.md`](docs/pitch.md) for the full problem statement. TL;DR: Dependabot generates upgrade PRs; Snyk flags security issues; nothing tells you which lines of your actual code will break before you merge. Release notes are prose, `grep` is the status quo, and LLM "upgrade assistants" hallucinate exactly when it matters. There's a clean, deterministic gap here — and tree-sitter + Postgres can fill it.

---

## How it works

```
  ┌────────────┐   paste repo URL   ┌──────────────┐    clone + parse    ┌──────────────────┐
  │  Browser   │───────────────────▶│  Cloudflare  │────────────────────▶│   OCI VM         │
  │ React SPA  │                    │  Pages + CF  │                     │ ─────────────── │
  │            │◀───────────────────│    Tunnel    │◀────────────────────│ Go API           │
  └────────────┘   impact report    └──────────────┘     JSON            │ tree-sitter-ts   │
                                                                         │ Postgres FTS     │
                                                                         └────────┬─────────┘
                                                                                  │
                                  ┌─────────────────┐     github.com/vercel/next.js
                                  │  Release Poller │◀──── ... /facebook/react
                                  │  + Extractor    │◀──── ... /stripe/stripe-node
                                  │                 │◀──── ... /vitejs/vite
                                  │                 │◀──── ... /tailwindlabs/tailwindcss
                                  │                 │◀──── (GitHub Releases API)
                                  └────────┬────────┘
                                           │  tree-sitter-markdown +
                                           │  per-project adapters
                                           ▼
                                  ┌─────────────────┐
                                  │  api_changes    │  (removed, renamed, signature_change,
                                  │     table       │   deprecated — one row per changed symbol)
                                  └─────────────────┘
```

Two pipelines feed one JOIN:

## Auth boundary

Cloudflare Access is the intended auth layer for the Pages front door.

- `apps/context-index/functions/_middleware.ts` validates the Access JWT at the edge when `CF_ACCESS_TEAM_DOMAIN` and `CF_ACCESS_AUD` are configured.
- `apps/context-index/functions/api/[[path]].ts` strips spoofable auth headers from the browser request, then authenticates the BFF-to-origin hop with either an Access service token or a Pages BFF shared secret.
- The proxy forwards the authenticated user identity to origin as `X-Context-Index-User-Email`, `X-Context-Index-User-Subject`, and `X-Context-Index-Auth-Type` for audit/logging. When using the shared-secret path, the backend sees `auth_type=bff`.
- `REQUIRE_AUTH=true` on the backend makes repo ingest, impact, and fallback search reject unauthenticated requests; `/api/v1/session` still reports whether auth is required.
- If the Access env vars are unset, middleware bypasses user login so local development still works. The shared-secret path still protects the origin hop from direct browser access.

This follows Cloudflare's recommended split: user auth at Access, machine auth with service tokens.

### Pipeline A — Release-note → structured `api_changes`

For each tracked dependency, the poller hits GitHub Releases API, pulls the markdown `body` of each release, and runs it through a **deterministic extractor**:

1. **tree-sitter-markdown** parses the release note into an AST
2. Section headings are matched against a set of rules (`## Breaking Changes`, `BREAKING CHANGE:`, 💥 emoji, bold `**Breaking**`, etc.) to identify which subtrees contain breaking changes
3. Inside each flagged subtree, inline-code spans (``` `getServerSideProps` ```) become candidate symbols
4. Surrounding prose is keyword-classified into `change_type`: `removed` / `renamed` / `signature_change` / `deprecated`
5. A **per-project adapter** (one small Go file per dep) can override the generic rules for projects with unusual conventions

The output is one row per changed symbol: `(dep, version, symbol, change_type, detail, source_url)`. No LLM calls. Fully reproducible. `cat` the table and verify it by eye.

### Pipeline B — Repo source → flat `code_symbols`

The user pastes a GitHub URL. The backend:

1. Shallow-clones the repo (depth=1, source only, skip `node_modules` and `.git`, hard cap at 10 MB of TS/JS)
2. Runs **tree-sitter-typescript** over every `.ts/.tsx/.js/.jsx` file
3. Extracts every function call, import, type reference, and JSX component usage as a row: `(repo_id, file, line, col, symbol, kind, import_path)`
4. Also parses `package.json` to know which deps this repo actually uses

We do **not** do full TypeScript type resolution. We match on symbol name + import path. This is the known trade-off: false positives from symbol collisions are possible, but the hit rate on real breaking changes is high enough that the signal is clearly useful.

### The JOIN

```sql
SELECT cs.file, cs.line, ac.symbol, ac.change_type, ac.detail
FROM code_symbols cs
JOIN api_changes ac
  ON cs.symbol = ac.symbol
 AND cs.import_path LIKE ac.dep || '%'
WHERE cs.repo_id = $1
  AND ac.dep = $2
  AND ac.version > $3  -- current version
  AND ac.version <= $4  -- target version
ORDER BY ac.change_type, cs.file;
```

That's the whole query. Fast, inspectable, explainable.

### The fallback

When the impact report is empty (or the confidence is low), the same page offers a **Postgres FTS search** over the raw release notes — `websearch_to_tsquery` + `ts_rank_cd` + `ts_headline`. Deterministic search over prose, as a safety net under the structured analysis.

---

## The parts worth reading in the code

- `apps/context-index/backend/internal/` — backend ingest, analysis, and serving logic
- `apps/context-index/functions/` — the Pages Functions BFF and Access front door
- `apps/context-index/frontend/src/App.tsx` — the upgrade-report UI
- `apps/hn-watcher/src/App.tsx` — the published watcher archive UI
- `packages/edge-auth/` — shared Cloudflare Pages Access middleware helper
- `infra/tunnel/` — Cloudflare Tunnel config (no inbound ports)

---

## Quickstart (local)

```bash
# 1. start postgres + run migrations
docker compose up -d postgres
make migrate

# 2. start the backend
cd apps/context-index/backend && go run ./cmd/api

# 3. seed a few tracked dependencies and run the extractor
make seed-deps      # adds next, react, stripe, vite, tailwindcss
make poll           # fetches releases and extracts api_changes

# 4. start the frontend
cd ../frontend && npm install && npm run dev

# 5. open and try the golden demo path
open http://localhost:5173
# paste: https://github.com/t3-oss/create-t3-app
# pick:  next  →  15.0.0
# click: Analyze upgrade
```

See [`docs/demo.md`](docs/demo.md) for the 2-minute interview walkthrough.

---

## Scope — phased, not cut

Nothing in the research + detailed plan is dropped. Phase 1 now ships the core demo end-to-end on the live origin/tunnel footprint; Phase 2 is the operability pass and final front-door hardening on top of that footprint.

The scope lock is explicit:

- **Committed plan**: Phase 1 + Phase 2 only, 17 working days total
- **Committed product**: TypeScript/JavaScript + npm only
- **Committed demo**: Next 14.2.3 → 15.0.0 on `t3-oss/create-t3-app`
- **Committed hot path**: deterministic only, no LLM

> Status note: the public demo currently runs on the origin container behind Cloudflare Tunnel. The Cloudflare Pages / Pages Functions / Access front door is scaffolded in-repo, but it is not yet the default live path.

### Phase 1 — Product + edge + platform baseline (days 1–14)

- ✅ **Release extractor**: tree-sitter-markdown + adapters for Next, React, Stripe, Vite, Tailwind CSS (generic fallback for the rest)
- ✅ **Repo ingest**: shallow clone + tree-sitter-typescript → `code_symbols` table
- ✅ **Impact query**: the JOIN, with version-range filtering and result grouping
- ✅ **SPA**: paste-repo flow, dependency picker, upgrade report grouped by file, + FTS fallback search
- ✅ **Deploy**: Cloudflare Pages SPA + Pages Functions BFF + Tunnel + Access + OCI free-tier K3s
- ✅ **Golden scenario**: Next 14.2.3 → 15.0.0 on `t3-oss/create-t3-app`, hand-verified, reproducible
- ✅ **"Try your own repo"**: live paste-URL flow; best-effort with graceful degradation when extraction isn't confident
- ✅ **Final free-tier shape**: Postgres StatefulSet on K3s, multi-replica `cloudflared`, edge auth and caching on Cloudflare

### Phase 2 — Ops hardening (days 15–17)

- 🔜 **CD pipeline**: GHCR image push on merge → `kubectl rollout` via Tailscale → zero-downtime + tested rollback
- 🔜 **Nightly `pg_dump`** → OCI Object Storage with 7-day retention + tested restore drill
- 🔜 **Structured `slog` + `/metrics`** endpoint, k6 load baseline
- 🔜 **Admin/jobs API + source management dashboard**
- 🔜 **Adapter coverage expansion** beyond the initial 5 after the infra cutover

Phase 2 items map row-for-row to the remaining hardening stories in [`implementation_plan_detailed.md`](implementation_plan_detailed.md). The phasing is about order, not scope.

### Roadmap — after the committed plan

- Phase 3: Rust first, then Python, plus hybrid repos on one schema and one report surface
- Phase 4: async jobs, report history, and broader adapter coverage
- Phase 5: confidence scoring, codemod handoff, and PR/CI integrations

The long-form version lives in [`docs/roadmap.md`](docs/roadmap.md). Any future assistant layer stays off the current hot path and summarizes evidence rather than replacing it.

Whatever's finished by the interview is the delivered state. Whatever isn't is on the roadmap, reasoned, and I can walk through it.

---

## Repo map

```
fullstack/
├── README.md                        ← you are here
├── apps/
│   ├── context-index/               ← main app: Pages front door + frontend + backend
│   └── hn-watcher/                  ← separate Pages app for HN watcher publishing
├── packages/
│   └── edge-auth/                   ← shared Cloudflare Pages Access helper
├── docs/
│   ├── pitch.md                     ← problem + wedge + who it's for
│   ├── demo.md                      ← 2-minute walkthrough script
│   └── roadmap.md                   ← post-Phase-2 product roadmap
├── implementation_plan_mvp.md       ← phased plan (Phase 1 + Phase 2)  ← FOLLOW THIS
├── implementation_plan_detailed.md  ← the "production v1" source stories
├── deep-research-report-spa.md      ← architecture research
└── PREREQUISITES.md                 ← sprint 0 infra setup (done)
```

## HN publishing

This repo also contains a separate Pages app for publishing the local Hacker News watcher archive under `apps/hn-watcher/`.

- source archive: `~/.codex/automations/hackernews-watchers`
- published surfaces: latest day, daily archive, thread notes, raw runs, and `feed.xml`
- auth model: Cloudflare Access at the Pages edge

Local commands:

```bash
make hn-sync
make hn-web
make hn-build
```

See [`apps/hn-watcher/README.md`](apps/hn-watcher/README.md) for the app-specific details.

---

## Status

Current state: the core demo is live and usable. Repo ingest, impact analysis, and source-derived dependency/version selection work on the golden Next demo path. The origin/K3s/Postgres/tunnel stack is up. Remaining work against the PRD is the tree-sitter-backed release-note and source extractors, the FTS fallback/search surface, the first-class Cloudflare Pages + Pages Functions BFF + Access front door, and the Phase 2 hardening pass.

Done:
- Backend API scaffold, migrations, ingest, and impact join.
- Live SPA/report UI for the upgrade flow.
- Source-derived dependency detection and analyzable target version selection.
- K3s/Postgres/origin deployment for the demo path.

Partial / todo:
- Tree-sitter-backed release-note poller and structured extractor pipeline.
- Tree-sitter-backed TS/JS symbol extraction.
- FTS fallback/search endpoint.
- Cloudflare Pages + Pages Functions BFF + Access production front door.
- CI/CD, backups, metrics, and load baseline.
- Incremental multi-hop upgrade analysis across intermediate versions, not just single-target matching.
- Rust/Python/hybrid roadmap items.

Built as an interview project in public. PRs and issues welcome.
