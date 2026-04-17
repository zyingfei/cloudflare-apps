# Upgrade Scope — Phased Implementation Plan (1–2 weeks)

> **This is the plan you follow.** It's a phased, re-sequenced version of [`implementation_plan_detailed.md`](implementation_plan_detailed.md) — nothing is cut, just ordered so that the product works by mid-Phase 1, the final free-tier edge/origin shape lands before Phase 1 closes, and Phase 2 is reserved for operability hardening.

> **Guardrail**: do not start a Phase 2 story until every Phase 1 checkpoint is green. The point of the phasing is to always have a runnable, demo-able system — infra migrations that break the demo are the failure mode this plan is designed to prevent.

## Locked decisions (2026-04-08)

- **Committed scope stays frozen at 17 working days.** Phase 1 is TypeScript/JavaScript + npm only, built around the Next 14.2.3 → 15.0.0 golden demo on `t3-oss/create-t3-app`, and now includes the Pages Functions BFF plus the OCI free-tier K3s deployment. Phase 2 is the operability hardening pass.
- **Committed adapter breadth is five TypeScript ecosystem adapters.** Phase 1 ships Next.js, React, Stripe, Vite, and Tailwind CSS so the "try your own repo" story is broad enough without expanding into new languages.
- **Stretch goals live outside the committed plan.** Rust-first, then Python, plus hybrid repos are roadmap items after Phase 2, not hidden work inside the 17-day delivery window.
- **No LLM on the current hot path.** Extraction, ingest, matching, fallback search, and the demo path remain deterministic. Future assistant features, if added later, sit on top of evidence rather than replacing it.

## Current implementation snapshot (2026-04-16)

- Implemented in code: API scaffold, migrations, repo ingest, impact query, release-note FTS fallback, dynamic dependency detection, target-version selection from indexed release data, the SPA report UI, and the Pages Functions BFF/Auth scaffolding.
- Still partial versus the PRD: the planned tree-sitter-backed release/source extractors are not landed; the current knowledge base is a curated sync/seed path centered on Next.js and urllib3, and the current source parser is heuristic/regex-based rather than tree-sitter-backed.
- Scope has deviated from the locked decisions in one important way: the repo already contains early Python dependency/symbol support (`requirements.txt`, `setup.py`, `urllib3`) even though the committed MVP was framed as TypeScript/JavaScript + npm only.
- The Cloudflare Pages / Access / K3s production footprint is represented in repo config and manifests, but the live deployment state was not re-verified in this audit.
- Phase 2 hardening remains pending: CI/CD, backups, metrics, load baseline, and rollback drills.
- Todo after the current demo path: incremental multi-hop upgrade analysis across intermediate releases (`1.9 -> 2.0 -> 2.1`), instead of only single-target `version_to = target` matching.

## Status audit (2026-04-16)

Use this section as the current progress tracker.

- `[x]` means repo evidence exists and was validated in this audit.
- `[ ]` means still pending or not verifiable from repo state alone.
- `Deviation:` means the shipped implementation does not match the original planned shape and the note below explains the difference.

- [x] **Checkpoint A — Schema + API scaffold**
  Status: `apps/upgrade-scope/backend/migrations/0001_initial.up.sql` defines the repo/release/api-change/code-symbol/impact-report schema; the Go API exposes `/healthz`, `/readyz`, `/api/v1/version`, `/api/v1/session`, `/api/v1/repos`, `/api/v1/impact`, and `/api/v1/search`; `go test ./...` passed in `apps/upgrade-scope/backend` during this audit.

- [ ] **Checkpoint B — Release extractor**
  Deviation: `cmd/poller` exists, but it currently syncs a curated knowledge base for Next.js and urllib3 using release-guide fetches and seeded extraction logic. The planned generic tree-sitter-markdown extractor plus five starter adapters is not present in the repo.

- [ ] **Checkpoint C — Repo ingest + tree-sitter symbols**
  Status: repo ingest, manifest parsing, symbol extraction, and snapshot persistence are implemented.
  Deviation: the implementation uses heuristic/regex parsing instead of tree-sitter, and it already recognizes Python manifests/symbols in addition to npm data.
  Deviation: the planned hard clone limits (10 MB source, 2000 files, 30s timeout) are not enforced in the current ingest path.

- [x] **Checkpoint D — Impact query + FTS fallback**
  Status: `/api/v1/impact` and `/api/v1/search` are implemented; the search SQL uses `websearch_to_tsquery`, `ts_rank_cd`, and `ts_headline`; backend tests passed in this audit.

- [x] **Checkpoint E — SPA core flow**
  Status: the Vite/React frontend builds successfully and implements the paste-repo -> dependency picker -> target version -> impact report flow.
  Deviation: the current UI is a single-page flow, not the planned multi-route React Router/Tailwind surface with separate `/search` and `/sources` routes.

- [ ] **Checkpoint F — Golden demo on smallest working footprint**
  Status: the repo contains the app, deploy scripts, and Pages config needed for the demo path.
  Deviation: this audit did not verify a live deployed URL, pre-ingested golden-demo data, README GIF, or GitHub Actions-based Pages deployment.

- [ ] **Checkpoint G — Edge BFF + Access**
  Status: the Pages Functions BFF is implemented with a 2 MB body cap, header stripping, Access/service-token forwarding, and 60-second cache headers on impact/search responses; Access middleware is wired into the Pages app.
  Deviation: origin-side JWT validation is not implemented, and this audit did not verify the live Access application, service-token policy, or a completed Pages-front-door cutover.

- [ ] **Checkpoint H — K3s migration**
  Status: Kubernetes manifests for Postgres and `cloudflared` exist under `infra/k8s/`.
  Deviation: the live K3s state, StatefulSet cutover, multi-replica tunnel failover, and cutover evidence were not verified in this audit, so this checkpoint stays open.

- [ ] **Checkpoint I — CI/CD + backups**
  Status: not implemented in repo. The only `.github` automation present is Dependabot config; no backend CI workflow, GHCR push, rollout job, or backup automation is committed.

- [ ] **Checkpoint J — Observability + load baseline**
  Status: the backend emits basic structured request logs.
  Deviation: `/metrics`, load-baseline artifacts, restore-drill evidence, and operator runbooks are not committed, so this checkpoint remains open.

---

## The one test that matters

> A new visitor opens the deployed URL, pastes `https://github.com/t3-oss/create-t3-app` into the repo box, picks `next` → `15.0.0`, and within 20 seconds sees an impact report listing at least 10 real `file:line` locations that reference symbols which changed between Next 14.2.3 and 15.0.0 — grouped by file, clickable to GitHub, with a totals row at the top.

If that works, the product wedge is proven. If it doesn't, nothing else matters.

---

## Scope at a glance — every row ships, ordered by phase

| Area | Phase 1 (product path + final free-tier platform) | Phase 2 (ops hardening) |
|---|---|---|
| **Product core** | **Code-aware upgrade impact analysis (TS/JS + npm)** | Same product core, hardened and operated on production-shaped infra |
| Release extraction | tree-sitter-markdown + per-project adapters for 5 deps (Next, React, Stripe, Vite, Tailwind CSS) | Same 5 adapters carried forward; golden fixture stays the gate |
| Code symbol extraction | tree-sitter-typescript on `.ts/.tsx/.js/.jsx` | Same TS/JS extractor; no new languages in committed scope |
| Impact query | SQL JOIN with version range filtering | Same JOIN behind the BFF/cache/metrics path |
| Search fallback | Postgres FTS over raw release notes (`tsvector`, GIN, `ts_rank_cd`, `ts_headline`) | Same FTS fallback, now cached and observable |
| Ingress | Single Cloudflare Tunnel | Multi-replica `cloudflared` + verified failover |
| Edge BFF | Cloudflare Pages Functions BFF (validation, caching) | Same BFF, now observed and rollout-safe |
| Auth / origin security | Cloudflare Access + Service Token; optional origin JWT validation stretch | Same auth path, hardened and documented |
| Compute | K3s cluster (server on b3, agents on b1/b2), packaged components disabled | Same K3s footprint, now self-deploying and rollback-tested |
| Database | Postgres StatefulSet pinned to DB node with persistent volume | Same Postgres footprint, now backed up and restore-tested |
| Backend | Go API + poller binary | + Admin/jobs API, source management dashboard |
| Frontend | Paste-repo → upgrade report + FTS fallback | + Job dashboard, source detail, polish |
| CI | GH Actions: test + Pages deploy | + GHCR image push, K3s rolling deploy via Tailscale, tested rollback |
| Observability | Basic `slog`, `kubectl logs`, and Cloudflare dashboard sanity checks | Structured JSON logs with request IDs, `/metrics` endpoint, Cloudflare dashboard metrics |
| Backups | Manual `pg_dump` on demand | Nightly `pg_dump` → OCI Object Storage, 7-day retention, tested restore drill |
| Load testing | Smoke only | k6 baseline (p50/p95/p99, error rate) against BFF upgrade path |
| LLM on hot path | **Explicitly none — deterministic extraction only** | (Unchanged: deterministic is a product guarantee, not an MVP limitation) |

Nothing in the right-hand column is dropped — each row maps back to a story in [`implementation_plan_detailed.md`](implementation_plan_detailed.md). The phasing only changes the order.

---

## The Phase 1 story list

Ordered as vertical slices — the system is runnable at every checkpoint. The first real demo-able moment is Checkpoint D (the JOIN works end-to-end via `curl`); the first polished moment is Checkpoint E (SPA).

### Checkpoint A — Schema + API scaffold (day 1, ~4 pts)

Everything downstream needs the tables and the HTTP shell.

| # | Story | Points | Source in detailed plan |
|---|---|---|---|
| A1 | **Postgres + migrations** via `docker-compose.yml`. `golang-migrate` integrated. Tables: `deps` (tracked dependencies), `releases` (raw release note bodies), `api_changes` (structured extractor output), `repos` (user-ingested repos), `code_symbols` (tree-sitter output), `impact_reports` (cached results). GIN index on `releases.body_tsv` for the FTS fallback. | 2 | Story 2.1 (expanded schema) |
| A2 | **Go API scaffold**: `chi` router, `slog`, `/healthz`, graceful shutdown, env config (`DATABASE_URL`, `GITHUB_TOKEN`, `CLONE_DIR`). Dockerfile (multi-stage, ARM64). | 2 | Story 3.1 |

**Definition of done for Checkpoint A**:
```bash
docker compose up -d postgres
make migrate
curl localhost:8080/healthz  # → {"status":"ok","db":"connected"}
psql $DATABASE_URL -c "\dt"  # → all 6 tables present
```

---

### Checkpoint B — Release extractor (days 2–3, ~8 pts)

**The hardest and most interesting piece in Phase 1.** Given a release-note markdown body, produce structured `api_changes` rows — deterministically, no LLM.

| # | Story | Points |
|---|---|---|
| B1 | **GitHub Releases poller** (`cmd/poller`). For each tracked dep, `GET /repos/{owner}/{repo}/releases?per_page=100`, upsert raw bodies into `releases` table. GH PAT from env. Upsert-on-id semantics; reruns are idempotent. | 2 |
| B2 | **Generic extractor**: tree-sitter-markdown pass over each release body. Walk the AST looking for sections whose heading matches the breaking-change rule set (`/break|remove|deprecat|incompatib/i`, emoji `💥⚠️🚨`, bold `**BREAKING**`, `BREAKING CHANGE:` prefix). Inside each flagged subtree, extract inline-code spans as candidate symbols. Keyword-classify prose into `change_type`. Write rows to `api_changes`. | 4 |
| B3 | **Per-project adapter interface** + 5 starter adapters: Next.js, React, Stripe, Vite, Tailwind CSS. Each adapter is a ~50-line Go file that implements `Extract(release) []ApiChange` and can override the generic rules. Register-by-name; poller dispatches by dep name, falls back to generic. | 2 |

**Definition of done for Checkpoint B**:
```bash
make seed-deps           # inserts next, react, stripe, vite, tailwindcss into deps
go run ./cmd/poller      # fetches releases and runs extractors
psql $DATABASE_URL -c "SELECT dep, version, symbol, change_type FROM api_changes
                       WHERE dep='next' AND version='15.0.0';"
# ↑ must include getServerSideProps / removed (the golden demo symbol)
```
**Commit `docs/extractor-golden.md`** — a hand-verified list of exactly which symbols Phase 1 must extract correctly for the Next 14.2.3 → 15.0.0 demo path. Every row in that file is a test case.

---

### Checkpoint C — Repo ingest + tree-sitter symbols (days 4–5, ~8 pts)

Given a GitHub URL, produce a flat `code_symbols` table.

| # | Story | Points |
|---|---|---|
| C1 | **Repo ingest endpoint** `POST /api/v1/repos` with `{git_url}` body. Shallow clone (`git clone --depth=1 --filter=blob:none`) into a working dir. Hard caps: 10 MB total source, 2000 files, 30s timeout. Reject anything bigger with a clear error. | 2 |
| C2 | **tree-sitter-typescript pass**. Walk `.ts/.tsx/.js/.jsx` files. Extract: function call expressions, imports, JSX identifiers, type references. For each, emit `(repo_id, file, line, col, symbol, kind, import_path)` and bulk-insert into `code_symbols`. | 4 |
| C3 | **`package.json` parser**: read the repo's `package.json`, write detected deps + versions into a `repo_deps` join table. This is how the UI populates its "which dep to check" dropdown. | 2 |

**Definition of done for Checkpoint C**:
```bash
curl -XPOST localhost:8080/api/v1/repos \
  -d '{"git_url":"https://github.com/t3-oss/create-t3-app"}' \
  | jq .
# → { "repo_id": "...", "symbols_count": 2412, "files_parsed": 147, "deps_detected": [...] }

psql $DATABASE_URL -c "SELECT file, line, symbol FROM code_symbols
                       WHERE repo_id='...' AND symbol='getServerSideProps';"
# ↑ must return at least 10 rows for the t3-app golden demo
```

---

### Checkpoint D — Impact query + FTS fallback (day 6, ~5 pts)

The JOIN that makes the whole product work, plus the FTS safety net.

| # | Story | Points |
|---|---|---|
| D1 | **Impact query endpoint**: `GET /api/v1/impact?repo_id=&dep=&from=&to=`. Executes the JOIN, groups by `(change_type, file)`, returns shape: `{ summary: {files_affected, symbols_touched, effort_estimate}, groups: [{change_type, rows: [{file, line, symbol, detail, github_url}]}] }`. | 3 |
| D2 | **FTS fallback endpoint**: `GET /api/v1/search?q=&dep=` over `releases.body` using `websearch_to_tsquery` + `ts_rank_cd` + `ts_headline`. GIN index verified with `EXPLAIN ANALYZE`. This is the safety net when impact analysis is empty or confidence is low. | 2 |

**Definition of done for Checkpoint D**:
```bash
curl 'localhost:8080/api/v1/impact?repo_id=<t3>&dep=next&from=14.2.3&to=15.0.0' | jq .
# → { "summary": {"files_affected": 15, ...},
#     "groups": [{"change_type":"removed", "rows":[{"symbol":"getServerSideProps", ...}]}] }
```
**This is the first real demo-able moment.** The whole product works via `curl` now. Everything after this is putting a UI on it and shipping it.

---

### Checkpoint E — SPA (days 7–8, ~8 pts)

The paste-repo → upgrade-report flow.

| # | Story | Points |
|---|---|---|
| E1 | **Vite + React + TS scaffold**, React Router, Tailwind defaults, three routes: `/` (upgrade flow), `/search` (FTS fallback page), `/sources` (tracked deps list — stays lightweight for Phase 1). | 2 |
| E2 | **Upgrade flow page (`/`)**: paste-repo input → POST to `/api/v1/repos` with a live progress panel ("Cloning... Parsing... 2412 symbols extracted"). Then a dep-picker dropdown populated from `repo_deps`, a target-version picker populated from `api_changes`, an Analyze button. | 3 |
| E3 | **Impact report view**: grouped by change_type (Removed → Changed → Deprecated), then by file. Each row is a clickable link to the GitHub line (`github.com/.../blob/<sha>/<file>#L<line>`). Summary card at top. When the report is empty, auto-surface the FTS search for that dep with the change_type keywords prefilled ("breaking security deprecated"). | 3 |

**Definition of done for Checkpoint E**:
> Open `localhost:5173`. Paste `https://github.com/t3-oss/create-t3-app`. Pick `next` → `15.0.0`. Click Analyze. See the report with ~10+ real `file:line` rows. Click one — it opens the correct line on GitHub.

---

### Checkpoint F — Golden demo on the smallest working footprint (day 9, ~4 pts)

Ship it.

| # | Story | Points |
|---|---|---|
| F1 | **Backend deploy to a single OCI VM** via `docker-compose.yml`: postgres + api + poller cron. SSH deploy script as the first live environment. This is the rollback target before the K3s cutover. | 1 |
| F2 | **Cloudflare Tunnel** (single connector) → API VM. SPA deployed to Cloudflare Pages via `wrangler pages deploy`. CORS allowed on the Go API for the Pages origin. `VITE_API_URL` bound in Pages project settings. | 1 |
| F3 | **Golden demo freeze**: run the poller against Next/React/Stripe/Vite/Tailwind CSS, hand-verify `api_changes` for the Next 14.2.3 → 15.0.0 path against `docs/extractor-golden.md`. Pre-ingest `t3-oss/create-t3-app` so the live demo is instant. Record the 15-second screen capture as a GIF embedded in the README. | 1 |
| F4 | **GitHub Actions CI**: `go test ./...` + `npm run build` + `wrangler pages deploy` on merge to main. Gate merges on CI green. | 1 |

**Definition of done for Checkpoint F**:
> The live URL works. Opening it and running the golden demo takes under 20 seconds from landing page to impact report. A stranger can paste their own repo URL and get a best-effort report. The README GIF tells the whole story in 15 seconds.

---

### Checkpoint G — Edge BFF + Access (days 10–11, ~8 pts)

The SPA stops calling the origin directly. All traffic goes through a Pages Functions BFF that carries Access credentials. The origin refuses anything that doesn't come from the BFF.

| # | Story | Points | Source |
|---|---|---|---|
| G1 | **Pages Functions BFF** (`functions/api/[[path]].ts`): catch-all proxy to the Tunnel hostname. Validates method + body size (reject `POST /repos` > 2 MB). Strips `Origin`/`Cookie`. Stays under 10ms CPU / request. `Cache-Control: public, max-age=60` on `/api/v1/impact` and `/api/v1/search` responses. | 5 | Story 5.2 |
| G2 | **Cloudflare Access** application on `api.<domain>`. Service Token created, Client ID/Secret bound to the Pages project env. Access policy: Service Token OR authenticated user. Unauthenticated requests to the origin hostname get redirected to Access. | 3 | Story 5.4 |
| G3 | **Origin-side JWT validation** (stretch): backend validates `Cf-Access-Jwt-Assertion` against Cloudflare's JWKS. Defense-in-depth — the origin stops trusting "anything from the Tunnel" and starts trusting "anything signed by Access". | +2 | Story 5.4 hardening |

**Definition of done for Checkpoint G**:
```bash
curl https://api.<domain>/healthz                 # → 302 / 403 (blocked by Access)
curl -H "CF-Access-Client-Id: $ID" \
     -H "CF-Access-Client-Secret: $SECRET" \
     https://api.<domain>/healthz                 # → 200
open https://<current-pages-host>                 # → golden demo still works (BFF handles auth)
```

---

### Checkpoint H — K3s migration (days 12–14, ~11 pts)

Replace docker-compose with K3s. The live URL must keep working throughout.

| # | Story | Points | Source |
|---|---|---|---|
| H1 | **K3s server on b3** with `--disable traefik,servicelb,metrics-server`. Agents on b1/b2 joined via `K3S_URL` + `K3S_TOKEN`. Labels: b3 `node-role=core`, b1/b2 `node-role=edge`. Namespaces `app` and `infra` created. | 3 | Stories 1.1, 1.2 |
| H2 | **Postgres StatefulSet** pinned to b3 with a local persistent volume on the free partition. Secret for password. `postgres.app.svc.cluster.local:5432` reachable from `app` namespace. Data migrated from the docker-compose volume (`pg_dump` → restore) in a scripted cutover. | 4 | Story 1.3 |
| H3 | **API + poller Deployments** in the `app` namespace. Readiness/liveness probes on `/healthz` and `/readyz`. Image pulled from GHCR. Poller as a `CronJob`, not a loop. Repo-clone workspace on a dedicated `emptyDir` with a size limit. | 2 | Stories 3.1, 4.1 productionization |
| H4 | **Multi-replica `cloudflared`** Deployment in `infra`, 2 replicas, token as a Secret, `--no-autoupdate`. Tunnel hostname repointed at `svc/api.app:8080`. Failover verified: `kubectl delete pod` one replica → traffic keeps flowing. | 2 | Story 5.3 |

**Definition of done for Checkpoint H**:
> `kubectl get pods -A` shows API, poller (as a CronJob), Postgres, and 2 healthy `cloudflared` pods. The live URL returns the same golden-demo result it did before the migration. Killing one `cloudflared` pod does not drop traffic.

---

## Phase 2 — Operability hardening (days 15–17)

With the Pages SPA, Pages Functions BFF, Access, Tunnel, and OCI free-tier K3s footprint already live, Phase 2 is now about making that final architecture repeatable, restorable, and operable by someone who is not you.

> **Order matters.** First make deploys and backups trustworthy (I), then make the system observable and measurable (J). That way every later change has a rollback story and proof.

### Checkpoint I — CI/CD + backups (days 15–16, ~9 pts)

The system becomes self-deploying and self-restoring.

| # | Story | Points | Source |
|---|---|---|---|
| I1 | **Backend CI** (`.github/workflows/backend.yml`): `golangci-lint`, `go test ./...` with `testcontainers-go` Postgres, multi-stage Dockerfile targeting `linux/arm64`, push to GHCR on `main` merge, tagged with SHA + `latest`. Golden-demo fixture test is part of CI (`TestExtractor_Next_14_2_3_to_15_0_0`). | 3 | Story 6.1 |
| I2 | **CD to K3s**: GH Actions job triggered after image push, SSHes over Tailscale, runs `kubectl set image` (or `helm upgrade`), waits for rollout, reports status. Rollback via `kubectl rollout undo` is documented and dry-run tested. Zero-downtime verified with a continuous health check during rollout. | 3 | Story 6.3 |
| I3 | **Nightly backups**: K3s `CronJob` runs `pg_dump` → `gzip` → upload to OCI Object Storage (S3-compatible API) as `upgradescope-YYYY-MM-DD.sql.gz`. Retention job deletes anything older than 7 days. **Restore drill** performed and recorded: drop a throwaway DB, restore from the latest backup, assert row counts match. | 3 | Story 6.4 |

**Definition of done for Checkpoint I**:
> Merge a no-op PR → image builds → image pushes to GHCR → K3s rolls out → golden demo never 5xxs. Run the restore drill once and commit the output log to `docs/restore-drill.md`.

---

### Checkpoint J — Observability + load baseline (day 17, ~6 pts)

The system becomes operable by someone who isn't you.

| # | Story | Points | Source |
|---|---|---|---|
| J1 | **Structured logging** across API and poller: `slog` JSON, request ID, method, path, status, duration. Poller logs include `dep`, `version`, `symbols_extracted`, `errors`. Repo-ingest logs include `repo_id`, `files_parsed`, `symbols_written`, `duration`. `kubectl logs` volume sanity-checked. | 2 | Story 6.5 |
| J2 | **Metrics endpoint** (`/metrics`, Prometheus format) on the API: `go_goroutines`, `http_requests_total{route,status}`, `http_request_duration_seconds`, `extractor_api_changes_total{dep}`, `ingest_symbols_total`, `impact_query_duration_seconds`. Scrape target documented even if no scraper is running. | 2 | Story 6.5 stretch |
| J3 | **k6 load test** against the impact path: 50 VUs, 60s, re-running the pre-ingested golden demo query. Assert p95 < 500ms and error rate < 1%. Baseline committed to `docs/load-baseline.md`. Workers Free 100k/day budget sanity-checked. | 2 | Story 6.6 |

**Definition of done for Checkpoint J**:
> A new operator can open `docs/operations.md`, find the metrics endpoint, the log format, the load baseline, and the restore drill record. Nothing is tribal knowledge.

---

## Totals

| Phase | Checkpoint | Days | Points |
|---|---|---|---|
| **1 — Product path** | A — Schema + API scaffold | 1 | 4 |
| | B — Release extractor (tree-sitter-md + adapters) | 2–3 | 8 |
| | C — Repo ingest + tree-sitter-ts | 4–5 | 8 |
| | D — Impact query + FTS fallback | 6 | 5 |
| | E — SPA (paste-repo → impact report) | 7–8 | 8 |
| | F — Golden demo on smallest working footprint | 9 | 4 |
| | G — BFF + Access | 10–11 | 8 (+2 stretch) |
| | H — K3s migration | 12–14 | 11 |
| **Phase 1 subtotal** | | **~14 days** | **56 (+2)** |
| **2 — Ops hardening** | I — CI/CD + backups | 15–16 | 9 |
| | J — Observability + load | 17 | 6 |
| **Phase 2 subtotal** | | **~3 days** | **15** |
| **Total** | | **~17 working days** | **71 (+2)** |

Phase 1 is harder than the old "search box" plan by design — the product pivot to code-aware impact analysis shifts real work into the extractor and symbol pipelines, and the final free-tier architecture now lands before Phase 1 closes. Phase 2 is intentionally smaller: it hardens deploys, restores, logs, metrics, and load evidence on top of that final footprint.

What's NOT on this plan but stays visible in the roadmap: additional languages (Rust first, then Python), hybrid repos, full type-aware resolution, confidence scoring, CI/PR integrations, and any optional summary/copilot layer. Those are post-Phase-2 product surface area — they scale the wedge rather than prove it. See [`docs/roadmap.md`](docs/roadmap.md).

---

## Rules of the road

1. **Vertical slices through the final architecture in Phase 1.** Phase 1 is structured so each checkpoint (A → B → C → D → E → F → G → H) keeps the system runnable end-to-end at every step. By the end of D the product works via `curl`; E puts a UI on it; F ships the first live version; G/H land the final free-tier edge/origin shape before Phase 1 closes.
2. **Phase 1 must be green before any Phase 2 work begins.** The whole point of the phasing is that the live URL is always demo-able on the actual target architecture. A broken K3s migration is worse than no K3s migration — the running system is what proves you can land it.
3. **Phase 2 hardening must be reversible.** Before starting Checkpoint H (K3s), tag `main` as `phase-1-vm-green` so you can roll back with `git checkout` + `docker-compose up`. Before starting I (CD), verify the manual deploy path still works. Before J (observability), don't add anything that the API needs in order to start.
4. **Deterministic extractor is a hard constraint, not a nice-to-have.** If at any point in Phase 1 you're tempted to call an LLM to make an extraction "just work", stop. The product's core differentiation is that the answer is reproducible and inspectable. An LLM on the extraction path breaks that promise. Write another adapter instead.
5. **Golden data is a commitment.** `docs/extractor-golden.md` is the test fixture for the product. Every row in it is a test case that must keep passing through the BFF cutover, the K3s migration, and the Phase 2 ops pass. When the CI suite runs in Checkpoint I, the golden fixture test (`TestExtractor_Next_14_2_3_to_15_0_0`) is the gate.
6. **Test budget: grow with the system.** Phase 1 gets 5 critical tests: (1) golden extractor fixture for Next 14.2.3 → 15.0.0, (2) tree-sitter-typescript pass finds `getServerSideProps` in the t3-app sample, (3) impact JOIN returns ≥10 rows for the golden path, (4) FTS fallback returns ranked results, (5) API fails loudly on missing config. Phase 2 earns the full TDD suite from the detailed plan — CI is in place, integration tests have real Postgres via `testcontainers-go`, and the cost of a test suite becomes lower than the cost of a silent regression.
7. **The cut that isn't a cut.** Nothing in `implementation_plan_detailed.md` is dropped. Phase 2 maps row-for-row to the detailed stories; what's missing from the committed 17-day plan (Rust/Python support, hybrid repos, confidence scoring, PR/CI integrations, adapter expansion beyond the starter 5) is roadmap product work, not hidden infra work. Say it that way in the interview.
8. **Record the migrations.** When Checkpoint H lands, commit the `kubectl get all -A` output to `docs/phase-2-cutover.md`. When I lands, commit a successful rollout log. When J lands, commit the k6 baseline and the restore drill. These artifacts are the evidence that the infra work actually happened — they're what make "I built a K3s cluster" credible instead of "I read about one".

---

## Remaining operational questions (scope already locked)

- [ ] **Domain**: still unresolved in repo state. The committed config intentionally does not carry a stable public tunnel hostname, and `infra/k8s/cloudflared-quick.yaml` is treated as local-only scratch.
- [ ] **GitHub PAT**: still an operator-managed secret. The code supports `GITHUB_TOKEN`, but this audit cannot verify whether the live environment has it configured.
- [ ] **Single-user security model**: partially addressed by the BFF shared-secret and Access middleware scaffolding, but the fully enforced public front-door model is not verified as the default live path.
- [ ] **Repo clone hard limits**: not implemented yet. Current clone behavior is shallow and filtered, but it does not enforce the planned source-size, file-count, or explicit ingest-time limits.
- [ ] **Scope discipline**: decide whether to keep the early Python support now in the repo or remove it so the implementation matches the locked TS/JS + npm-only MVP.
