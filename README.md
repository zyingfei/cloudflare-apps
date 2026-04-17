# Upgrade Scope

> **Upgrade-impact analysis for your code.**
> Dependabot tells you a dep _can_ upgrade. Snyk tells you if it's a _security_ risk. Upgrade Scope tells you **which lines of your code** will break — with `file:line` precision, before you open the PR.
>
> **Naming note:** the product name in docs is now `Upgrade Scope`. Local filesystem paths, package IDs, and service identifiers now use `upgrade-scope`. The GitHub repository slug is still `context-index` until the remote rename succeeds.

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

That's the product. Everything below is how it's built.

---

## Why this exists

See [`docs/pitch.md`](docs/pitch.md) for the full problem statement. TL;DR: Dependabot generates upgrade PRs; Snyk flags security issues; nothing tells you which lines of your actual code will break before you merge. Release notes are prose, `grep` is the status quo, and LLM "upgrade assistants" hallucinate exactly when it matters. There's a clean, deterministic gap here — and tree-sitter + Postgres can fill it.

---

## Repo composition

This repository contains two separate apps:

- `apps/upgrade-scope/` is the current filesystem path for the Upgrade Scope app described in this README.
- `apps/hn-watcher/` is a separate Cloudflare Pages app that publishes a Hacker News watcher archive.

They share some operational tooling and Cloudflare edge auth helpers, but `hn-watcher` is not part of the Upgrade Scope dependency-analysis runtime, data model, or product scope.

---

## How it works

```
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
                                  │  api_changes    │  (removed, renamed, signature_change,
                                  │     table       │   deprecated — one row per changed symbol)
                                  └─────────────────┘
```

Two pipelines feed one JOIN:

## Auth boundary

Cloudflare Access is the intended auth layer for the Pages front door.

- `apps/upgrade-scope/functions/_middleware.ts` validates the Access JWT at the edge when `CF_ACCESS_TEAM_DOMAIN` and `CF_ACCESS_AUD` are configured.
- `apps/upgrade-scope/functions/api/[[path]].ts` strips spoofable auth headers from the browser request, then authenticates the BFF-to-origin hop with either an Access service token or a Pages BFF shared secret.
- The proxy forwards the authenticated user identity to origin as `X-Upgrade-Scope-User-Email`, `X-Upgrade-Scope-User-Subject`, and `X-Upgrade-Scope-Auth-Type` for audit/logging. When using the shared-secret path, the backend sees `auth_type=bff`.
- `REQUIRE_AUTH=true` on the backend makes repo ingest, impact, and fallback search reject unauthenticated requests; `/api/v1/session` still reports whether auth is required.
- If the Access env vars are unset, middleware bypasses user login so local development still works. The shared-secret path still protects the origin hop from direct browser access.

This follows Cloudflare's recommended split: user auth at Access, machine auth with service tokens.

### Pipeline A — Release-note → structured `api_changes`

Current implementation: the poller syncs a curated knowledge base for the demo path today. It fetches the Next.js and urllib3 release/migration material, stores it in Postgres, and writes deterministic `api_changes` rows with seeded extraction logic.

Planned target shape: release notes flow through a richer tree-sitter-markdown extractor plus per-project adapters, but that is not what is currently implemented in repo.

The output is one row per changed symbol: `(dep, version, symbol, change_type, detail, source_url)`. No LLM calls. Fully reproducible. `cat` the table and verify it by eye.

### Pipeline B — Repo source → flat `code_symbols`

The user pastes a GitHub URL. The backend:

1. Shallow-clones the repo (depth=1 with filtered clone when available)
2. Parses manifests and source files with a deterministic heuristic extractor
3. Extracts function calls, imports, type references, and JSX component usage as rows in `code_symbols`
4. Also parses dependency manifests to know which deps this repo actually uses

We do **not** do full TypeScript type resolution. We match on symbol name + import path. This is the known trade-off: false positives from symbol collisions are possible. The planned tree-sitter-based parser is documented in the implementation plan, but the current repo is still using the lighter-weight heuristic extractor.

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

- `apps/upgrade-scope/backend/internal/` — backend ingest, analysis, and serving logic
- `apps/upgrade-scope/functions/` — the Pages Functions BFF and Access front door
- `apps/upgrade-scope/frontend/src/App.tsx` — the upgrade-report UI
- `packages/edge-auth/` — shared Cloudflare Pages Access middleware helper
- `infra/tunnel/` — Cloudflare Tunnel config (no inbound ports)

---

## Quickstart (local)

```bash
# 1. start postgres + run migrations
docker compose up -d postgres
make migrate

# 2. start the backend
cd apps/upgrade-scope/backend && go run ./cmd/api

# 3. sync the current knowledge base for the demo path
make poll           # syncs current release-note knowledge into release_notes/api_changes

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

- ✅ **Schema + API scaffold**: migrations, backend endpoints, and health/session/report surfaces are implemented
- ✅ **Impact query + FTS fallback**: the JOIN and Postgres search path are implemented
- ✅ **SPA core flow**: paste-repo, dependency picker, target version, and grouped impact report are implemented
- ⚠ **Current extractor path**: curated knowledge-base sync plus deterministic seeded extraction rules for the demo path
- ⚠ **Current ingest path**: deterministic heuristic parser today; tree-sitter-based parser still planned
- ⚠ **Deploy status**: repo config/manifests exist for Cloudflare Pages, Access, Tunnel, and K3s, but the live production footprint was not re-verified in the latest doc audit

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
│   ├── upgrade-scope/               ← main app: Pages front door + frontend + backend
│   └── hn-watcher/                  ← separate Pages app for HN watcher publishing
├── packages/
│   └── edge-auth/                   ← shared Cloudflare Pages Access helper
├── docs/
│   ├── pitch.md                     ← problem + wedge + who it's for
│   ├── demo.md                      ← 2-minute walkthrough script
│   └── roadmap.md                   ← post-Phase-2 product roadmap
├── implementation_plan_mvp.md       ← phased plan (Phase 1 + Phase 2)  ← FOLLOW THIS
├── implementation_plan_detailed.md  ← the detailed execution backlog
└── PREREQUISITES.md                 ← sprint 0 infra setup (done)
```

## HN publishing

`apps/hn-watcher/` is intentionally separate from Upgrade Scope. It publishes the local Hacker News watcher archive and only shares repo tooling plus the Cloudflare Pages Access helper package.

- source archive: `~/.codex/automations/hackernews-watchers`
- published surfaces: latest day, daily archive, thread notes, raw runs, and `feed.xml`
- auth model: Cloudflare Access at the Pages edge

Local commands:

```bash
make hn-sync
make hn-web
make hn-build
```

Nothing in `apps/hn-watcher/` participates in the dependency-ingest, release-extraction, or impact-query paths for Upgrade Scope.

See [`apps/hn-watcher/README.md`](apps/hn-watcher/README.md) for the app-specific details.

---

## Status

Current state: the core demo path is implemented locally in repo. Repo ingest, impact analysis, source-derived dependency/version selection, and the FTS fallback all work in the current codebase. Remaining work against the PRD is the richer tree-sitter-backed release/source extraction plan, verified production cutover to the Pages/Access front door, and the Phase 2 hardening pass.

Done:
- Backend API scaffold, migrations, ingest, and impact join.
- Live SPA/report UI for the upgrade flow.
- Source-derived dependency detection and analyzable target version selection.
- Release-note FTS fallback/search endpoint.
- Cloudflare Pages BFF and Access middleware scaffolding.

Partial / todo:
- Tree-sitter-backed release-note poller and structured extractor pipeline.
- Tree-sitter-backed TS/JS symbol extraction.
- Verified Cloudflare Pages + Pages Functions BFF + Access production front door cutover.
- Verified K3s/Postgres/origin deployment evidence for the public demo path.
- CI/CD, backups, metrics, and load baseline.
- Incremental multi-hop upgrade analysis across intermediate versions, not just single-target matching.
- Rust/Python/hybrid roadmap items.

Built as an interview project in public. PRs and issues welcome.
