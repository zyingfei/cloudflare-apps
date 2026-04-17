# Upgrade Scope — Agile Implementation Plan

> **Source status**: this plan is self-contained; the earlier deep-research draft is no longer kept in the public repo.
> **Status audit (2026-04-16)**: this file is a historical pre-pivot backlog for the earlier crawler/search product shape. The current repo progress tracker is [`implementation_plan_mvp.md`](implementation_plan_mvp.md). Unless a checkbox is explicitly re-scoped there, treat unchecked items in this file as superseded/deviated rather than active current TODOs.
> **Methodology**: Scrum-style sprints (2-week cadence), TDD-first, vertical slices
> **Tech stack**: React+Vite SPA · Cloudflare Pages/Functions BFF · Go backend API · PostgreSQL FTS · K3s on OCI · Cloudflare Tunnel

---

## Sprint Overview

| Sprint | Duration | Theme | Deliverable |
|--------|----------|-------|-------------|
| 0 | 1 week | **Foundation & Infra** | OCI nodes provisioned, K3s cluster formed, Postgres running, dev toolchain ready |
| 1 | 2 weeks | **Core Data Path** | Backend API + DB schema + FTS + first poller job — end-to-end data path working locally |
| 2 | 2 weeks | **Edge & Connectivity** | SPA on Pages, BFF proxy, Tunnel connectivity, Access protection — user can search from browser |
| 3 | 2 weeks | **Hardening & Ops** | CI/CD, backups, observability, load testing, documentation — production-ready v1 |

---

## Epic 1 — Infrastructure Provisioning (Sprint 0)

### Story 1.1 — OCI Compute Provisioning

**As** a platform engineer
**I want** three OCI Always Free ARM64 VMs in a private subnet
**So that** I have the compute foundation for K3s

**Acceptance Criteria**:
- [ ] Three A1 Flex instances provisioned (Node A ≥2 OCPU/4GB, Node B 1 OCPU/4GB, Node C 1 OCPU/8GB)
- [ ] All instances in the same VCN private subnet
- [ ] Security list allows TCP/6443, UDP/8472, TCP/10250 **intra-subnet only**
- [ ] **No** public ingress rules (all external traffic will come via Tunnel)
- [ ] SSH access works via Tailscale or bastion
- [ ] Block volume (≥20 GB) attached to Node C for Postgres data

**TDD**: Infrastructure-as-Code validation
```
TEST: "Security list denies public ingress on K3s ports"
  → oci network security-list get → assert no 0.0.0.0/0 rules for 6443/8472/10250

TEST: "All nodes are reachable intra-VCN"
  → From Node A, ping Node B and Node C private IPs → assert success

TEST: "Block volume attached to Node C"
  → ssh Node C → lsblk → assert data volume present and mounted
```

**Points**: 5  
**Definition of Done**: All three nodes SSH-accessible, security rules verified, block volume mounted.

---

### Story 1.2 — K3s Cluster Formation

**As** a platform engineer
**I want** a K3s cluster with one server (Node A) and two agents (Node B, C)
**So that** I can schedule Kubernetes workloads

**Acceptance Criteria**:
- [ ] K3s server installed on Node A with `--disable traefik,servicelb,metrics-server`
- [ ] Node B and Node C joined as agents via `K3S_URL` + `K3S_TOKEN`
- [ ] `kubectl get nodes` shows 3 nodes in `Ready` state
- [ ] Labels applied: Node B → `node-role=worker-jobs`, Node C → `node-role=db`
- [ ] Taint applied: Node C → `dedicated=db:NoSchedule`
- [ ] `app` and `infra` namespaces created

**TDD**: Cluster health checks
```
TEST: "Three nodes are Ready"
  → kubectl get nodes -o json → assert .items | length == 3, all .status.conditions[Ready] == True

TEST: "Packaged components disabled"
  → kubectl get pods -n kube-system → assert no traefik, no svclb, no metrics-server pods

TEST: "Node labels correct"
  → kubectl get node <node-b> -o jsonpath='{.metadata.labels.node-role}' → assert "worker-jobs"
  → kubectl get node <node-c> -o jsonpath='{.metadata.labels.node-role}' → assert "db"

TEST: "Node C taint applied"
  → kubectl get node <node-c> -o json → assert taints include dedicated=db:NoSchedule
```

**Points**: 3  
**Definition of Done**: `kubectl get nodes` returns three healthy, labeled nodes from a local workstation.

---

### Story 1.3 — PostgreSQL Deployment

**As** a backend developer
**I want** PostgreSQL 17 running on Node C with persistent storage
**So that** the API has a reliable data store

**Acceptance Criteria**:
- [ ] Postgres 17 running (either systemd/docker on Node C, or StatefulSet pinned to Node C with toleration)
- [ ] Data directory on the attached block volume
- [ ] `postgres-secret` Kubernetes Secret created with password
- [ ] Internal DNS or ClusterIP service reachable from other pods (`postgres.app.svc.cluster.local:5432`)
- [ ] Can connect from Node A (`psql -h <addr> -U app -d upgradescope`)
- [ ] WAL archiving configured for future backup support

**TDD**: Database connectivity and persistence tests
```
TEST: "Postgres is accepting connections"
  → kubectl run pg-test --image=postgres:17 --rm -it -- psql -h postgres.app -U app -c 'SELECT 1' → assert returns 1

TEST: "Data survives pod restart"
  → Insert row → kubectl delete pod postgres-0 → Wait for restart → SELECT row → assert exists

TEST: "Postgres runs on Node C"
  → kubectl get pod postgres-0 -o jsonpath='{.spec.nodeName}' → assert matches Node C name
```

**Points**: 5  
**Definition of Done**: Postgres accessible from within the cluster, data persists across restarts.

---

## Epic 2 — Database Schema & Search (Sprint 1)

### Story 2.1 — Core Schema & Migrations

**As** a backend developer
**I want** a versioned database schema with `sources`, `documents`, and `jobs` tables
**So that** the application data model is well-defined and evolvable

**Acceptance Criteria**:
- [ ] Migration tool chosen and integrated (e.g., `golang-migrate` or `goose`)
- [ ] `sources` table: `id UUID PK`, `name TEXT`, `url TEXT UNIQUE`, `type ENUM('rss','url','api')`, `config JSONB`, `created_at TIMESTAMPTZ`, `updated_at TIMESTAMPTZ`
- [ ] `documents` table: `id UUID PK`, `source_id UUID FK→sources`, `url TEXT`, `title TEXT`, `content TEXT`, `content_tsv TSVECTOR` (GIN-indexed), `fetched_at TIMESTAMPTZ`, `created_at TIMESTAMPTZ`
- [ ] `jobs` table: `id UUID PK`, `source_id UUID FK→sources`, `status ENUM('pending','running','completed','failed')`, `started_at TIMESTAMPTZ`, `completed_at TIMESTAMPTZ`, `error TEXT`, `docs_processed INT`
- [ ] Trigger to auto-update `content_tsv` on INSERT/UPDATE of `documents.content`
- [ ] `migrate up` and `migrate down` both work cleanly
- [ ] All migrations are idempotent

**TDD**: Migration and schema tests (test-first)
```go
// schema_test.go — run against a test Postgres container
func TestMigrateUp(t *testing.T)
  → Run all migrations → assert no error
  → Query information_schema.tables → assert sources, documents, jobs exist

func TestMigrateDown(t *testing.T)
  → Migrate up → Migrate down → assert tables dropped

func TestMigrateIdempotent(t *testing.T)
  → Migrate up twice → assert no error

func TestTsvectorTrigger(t *testing.T)
  → INSERT document with content "Kubernetes cluster management"
  → SELECT content_tsv → assert tsvector is populated
  → UPDATE content → assert tsvector updated
```

**Points**: 5  
**Definition of Done**: Migrations run in CI; schema matches spec; trigger verified.

---

### Story 2.2 — Full-Text Search Implementation

**As** a user
**I want** to search indexed documents using natural language queries
**So that** I can find relevant content quickly

**Acceptance Criteria**:
- [ ] Search endpoint uses `websearch_to_tsquery` for user-friendly query parsing
- [ ] Results ranked by `ts_rank_cd` with headline snippets via `ts_headline`
- [ ] Pagination support (offset/limit or cursor-based)
- [ ] Empty query returns 400; no-results returns empty array (not 404)
- [ ] Search completes in < 100ms for 10k documents (benchmark)
- [ ] GIN index on `content_tsv` is used (verified via `EXPLAIN ANALYZE`)

**TDD**: Search query tests (test-first)
```go
func TestSearch_BasicQuery(t *testing.T)
  → Seed 3 documents about "kubernetes", "docker", "terraform"
  → Search "kubernetes cluster" → assert first result title contains "kubernetes"

func TestSearch_Ranking(t *testing.T)
  → Seed doc A (mentions "kubernetes" 5 times) and doc B (mentions once)
  → Search "kubernetes" → assert A ranks above B

func TestSearch_Headline(t *testing.T)
  → Seed doc with known content → Search → assert response includes highlighted snippet

func TestSearch_Pagination(t *testing.T)
  → Seed 25 docs → Search with limit=10, offset=0 → assert 10 results
  → Search with limit=10, offset=10 → assert 10 different results

func TestSearch_EmptyQuery(t *testing.T)
  → Search "" → assert 400

func TestSearch_NoResults(t *testing.T)
  → Search "xyznonexistent" → assert 200, empty array

func BenchmarkSearch_10kDocs(b *testing.B)
  → Seed 10k docs → search random terms → assert p95 < 100ms
```

**Points**: 8  
**Definition of Done**: Search returns ranked, highlighted results with pagination; benchmark passes.

---

## Epic 3 — Backend API (Sprint 1)

### Story 3.1 — API Scaffold & Health Endpoint

**As** a backend developer
**I want** a Go HTTP server with structured routing, middleware, and health checks
**So that** I have a solid foundation for all API endpoints

**Acceptance Criteria**:
- [ ] Go project initialized with `chi` router (or stdlib `http.ServeMux` in Go 1.22+)
- [ ] Structured JSON logging (e.g., `slog`)
- [ ] Middleware stack: request ID, structured logging, recovery, CORS, request timing
- [ ] `GET /healthz` → `{"status":"ok","db":"connected"}` (checks Postgres connectivity)
- [ ] `GET /readyz` → 200 only when DB is connected and migrations are current
- [ ] Graceful shutdown on SIGTERM
- [ ] Dockerfile (multi-stage, `linux/arm64` target)
- [ ] Configuration via environment variables (`DATABASE_URL`, `PORT`, `LOG_LEVEL`)

**TDD**: API framework tests
```go
func TestHealthz_DBUp(t *testing.T)
  → Start server with valid DB → GET /healthz → assert 200, body.db == "connected"

func TestHealthz_DBDown(t *testing.T)
  → Start server with invalid DB URL → GET /healthz → assert 503, body.db == "disconnected"

func TestReadyz_MigrationsCurrent(t *testing.T)
  → Run migrations → GET /readyz → assert 200

func TestRequestID_Middleware(t *testing.T)
  → GET /healthz → assert X-Request-Id header present and is UUID

func TestGracefulShutdown(t *testing.T)
  → Start server → send SIGTERM → assert server stops accepting new connections
  → assert in-flight request completes
```

**Points**: 5  
**Definition of Done**: Health endpoints work; middleware stack verified; Docker image builds for ARM64.

---

### Story 3.2 — Sources CRUD API

**As** a user
**I want** to add, list, update, and delete content sources via REST API
**So that** I can manage what gets indexed

**Acceptance Criteria**:
- [ ] `POST /api/v1/sources` — create source (validate URL, name, type)
- [ ] `GET /api/v1/sources` — list all sources (with count of documents per source)
- [ ] `GET /api/v1/sources/:id` — get single source with latest job status
- [ ] `PUT /api/v1/sources/:id` — update source config
- [ ] `DELETE /api/v1/sources/:id` — soft-delete source (marks inactive, doesn't delete docs)
- [ ] Input validation: URL must be valid, name non-empty, type in allowed enum
- [ ] Proper HTTP status codes: 201, 200, 400, 404, 409 (duplicate URL)
- [ ] JSON response envelope: `{ "data": {...}, "error": null }`

**TDD**: CRUD tests (test-first, against test DB)
```go
func TestCreateSource_Valid(t *testing.T)
  → POST valid source → assert 201, response has id and created_at

func TestCreateSource_DuplicateURL(t *testing.T)
  → POST source → POST same URL again → assert 409

func TestCreateSource_InvalidURL(t *testing.T)
  → POST with url="" → assert 400, error message mentions URL

func TestListSources_WithDocCount(t *testing.T)
  → Create 2 sources, add 3 docs to source A → GET /sources → assert 2 items, source A has doc_count=3

func TestGetSource_WithLatestJob(t *testing.T)
  → Create source, create job → GET /sources/:id → assert latest_job field present

func TestDeleteSource_SoftDelete(t *testing.T)
  → Create source → DELETE → GET /sources → assert not in list
  → Query DB directly → assert row still exists with deleted_at set
```

**Points**: 5  
**Definition of Done**: All CRUD operations pass; validation enforced; idempotent deletes.

---

### Story 3.3 — Search API Endpoint

**As** a user
**I want** a `GET /api/v1/search?q=...` endpoint
**So that** I can search indexed documents from the SPA

**Acceptance Criteria**:
- [ ] `GET /api/v1/search?q=<query>&limit=<n>&offset=<n>` returns ranked results
- [ ] Response shape: `{ "data": [{ "id", "title", "url", "snippet", "score", "source_name", "fetched_at" }], "total": N, "query": "..." }`
- [ ] `q` is required, min 2 characters
- [ ] Default limit=20, max limit=100
- [ ] Response includes `total` count for pagination UI
- [ ] CORS headers allow Pages origin

**TDD**: Search API tests (test-first)
```go
func TestSearchAPI_ValidQuery(t *testing.T)
  → Seed docs → GET /api/v1/search?q=kubernetes → assert 200, data is array, total > 0

func TestSearchAPI_MissingQuery(t *testing.T)
  → GET /api/v1/search → assert 400

func TestSearchAPI_ShortQuery(t *testing.T)
  → GET /api/v1/search?q=a → assert 400

func TestSearchAPI_Pagination(t *testing.T)
  → Seed 30 matching docs → GET ?q=test&limit=10&offset=0 → assert len(data)==10
  → GET ?q=test&limit=10&offset=10 → assert different 10 results

func TestSearchAPI_LimitCap(t *testing.T)
  → GET ?q=test&limit=500 → assert limit capped to 100

func TestSearchAPI_ResponseShape(t *testing.T)
  → Search → assert each result has: id, title, url, snippet, score, source_name, fetched_at
```

**Points**: 3  
**Definition of Done**: Search API returns correct shape with pagination; validation enforced.

---

### Story 3.4 — Admin / Jobs API

**As** an admin
**I want** endpoints to view job status and trigger manual fetches
**So that** I can monitor and control the indexing pipeline

**Acceptance Criteria**:
- [ ] `GET /api/v1/jobs` — list recent jobs (paginated, filterable by status/source)
- [ ] `GET /api/v1/jobs/:id` — single job detail with error info
- [ ] `POST /api/v1/sources/:id/fetch` — trigger an immediate fetch for a source (creates a `pending` job)
- [ ] `GET /api/v1/stats` — aggregate stats: total sources, total docs, jobs last 24h (success/fail), DB size

**TDD**: Admin API tests
```go
func TestListJobs_FilterByStatus(t *testing.T)
  → Create 2 completed jobs, 1 failed → GET /jobs?status=failed → assert 1 result

func TestTriggerFetch_CreatesJob(t *testing.T)
  → POST /sources/:id/fetch → assert 202
  → GET /jobs → assert new job with status "pending" for that source

func TestTriggerFetch_InvalidSource(t *testing.T)
  → POST /sources/nonexistent/fetch → assert 404

func TestStats_Aggregates(t *testing.T)
  → Seed data → GET /stats → assert total_sources, total_documents, jobs_24h fields present
```

**Points**: 5  
**Definition of Done**: Admin can view job history, trigger fetches, and see system stats.

---

## Epic 4 — Poller / Scraper / Indexer (Sprint 1–2)

### Story 4.1 — Poller Job (RSS/URL Fetcher)

**As** the system
**I want** a background job that fetches content from registered sources
**So that** new content is continuously indexed

**Acceptance Criteria**:
- [ ] Poller runs as a Go CLI binary (`cmd/poller`)
- [ ] On each run: queries `sources` for active sources, fetches content, extracts text
- [ ] Supports source types: `rss` (parse feed, extract entries), `url` (fetch page, extract text)
- [ ] Creates/updates `documents` rows (upsert by URL)
- [ ] Creates a `jobs` row per source processed (status, duration, docs_processed, error)
- [ ] Respects `robots.txt` and implements polite crawling (1 req/sec per domain)
- [ ] Timeout per source: 30s
- [ ] K3s CronJob manifest: runs every 15 min, pinned to Node B (`node-role=worker-jobs`)

**TDD**: Poller tests (test-first, with HTTP mocks)
```go
func TestPoller_FetchRSS(t *testing.T)
  → Mock RSS server returning 3 entries → Run poller → assert 3 documents in DB

func TestPoller_FetchURL(t *testing.T)
  → Mock HTTP server returning HTML page → Run poller → assert document created with extracted text

func TestPoller_UpsertExisting(t *testing.T)
  → Seed doc from URL X → Mock updated content at URL X → Run poller → assert doc updated, not duplicated

func TestPoller_CreatesJobRecord(t *testing.T)
  → Run poller for source → assert jobs row created with status=completed, docs_processed > 0

func TestPoller_HandlesTimeout(t *testing.T)
  → Mock server with 60s delay → Run poller with 30s timeout → assert job status=failed, error contains "timeout"

func TestPoller_HandlesSourceError(t *testing.T)
  → Mock server returning 500 → Run poller → assert job status=failed, error logged, other sources still processed

func TestPoller_RespectsConcurrency(t *testing.T)
  → Configure 2 sources on same domain → Run poller → assert requests spaced ≥1s apart
```

**Points**: 8  
**Definition of Done**: Poller fetches RSS and URL sources, creates docs and job records, handles errors gracefully.

---

### Story 4.2 — Text Extraction & Indexing Pipeline

**As** the system
**I want** fetched content to be cleaned, normalized, and indexed for search
**So that** search quality is high

**Acceptance Criteria**:
- [ ] HTML → plain text extraction (strip tags, decode entities, normalize whitespace)
- [ ] Title extraction from `<title>` or `<h1>` or RSS `<title>`
- [ ] `content_tsv` populated via Postgres trigger (or explicit `to_tsvector('english', content)`)
- [ ] Documents over 100KB content truncated with a warning in the job log
- [ ] Duplicate content detection: skip documents with same content hash

**TDD**: Text extraction tests
```go
func TestExtractText_HTML(t *testing.T)
  → Input: "<html><body><h1>Title</h1><p>Paragraph text</p></body></html>"
  → assert extracted text == "Title\nParagraph text"

func TestExtractText_StripScriptsAndStyles(t *testing.T)
  → Input: HTML with <script> and <style> blocks → assert those are stripped

func TestExtractText_DecodeEntities(t *testing.T)
  → Input: "&amp; &lt; &gt;" → assert "& < >"

func TestExtractTitle_FromH1(t *testing.T)
  → HTML with <h1>My Title</h1> → assert title == "My Title"

func TestExtractTitle_FromTitleTag(t *testing.T)
  → HTML with <title>Page Title</title> and no h1 → assert title == "Page Title"

func TestIndexing_TruncateLargeContent(t *testing.T)
  → Document with 200KB content → assert stored content <= 100KB, job log warns

func TestIndexing_DeduplicateByHash(t *testing.T)
  → Insert doc → try inserting same content from different URL → assert skipped
```

**Points**: 5  
**Definition of Done**: Clean text extracted, indexed, deduplicated; edge cases handled.

---

## Epic 5 — Cloudflare Edge Layer (Sprint 2)

### Story 5.1 — SPA Scaffold (React + Vite)

**As** a user
**I want** a modern, responsive web UI for searching and managing sources
**So that** I can interact with Upgrade Scope

**Acceptance Criteria**:
- [ ] Vite + React + TypeScript project initialized
- [ ] Pages: Search (home), Source Management, Job Dashboard, Source Detail
- [ ] Client-side routing (React Router) — SPA mode compatible with Cloudflare Pages
- [ ] Responsive layout (mobile-first)
- [ ] Dark mode with modern design (glassmorphism cards, smooth transitions)
- [ ] Loading states, error boundaries, empty states for all views
- [ ] Search page: input field, results list with highlighted snippets, pagination
- [ ] Source management: add/edit/delete sources, status indicators
- [ ] Job dashboard: recent jobs table with status badges, filterable

**TDD**: Component tests (Vitest + Testing Library)
```tsx
// SearchPage.test.tsx
test("renders search input and submits query", ...)
test("displays loading state while fetching", ...)
test("renders results with highlighted snippets", ...)
test("shows empty state when no results", ...)
test("shows error state on API failure", ...)
test("pagination controls appear when total > limit", ...)

// SourceList.test.tsx
test("renders list of sources with doc counts", ...)
test("add source form validates URL", ...)
test("delete source shows confirmation", ...)

// JobDashboard.test.tsx
test("renders jobs table with status badges", ...)
test("filter by status works", ...)
```

**Points**: 13  
**Definition of Done**: SPA deploys to Cloudflare Pages; all pages render correctly; routing works (no 404s on refresh).

---

### Story 5.2 — Pages Functions BFF

**As** the SPA
**I want** a BFF layer on Cloudflare Pages Functions
**So that** API calls are proxied through the edge with auth and validation

**Acceptance Criteria**:
- [ ] `/functions/api/[[path]].ts` catch-all route proxies to origin API
- [ ] Request validation: reject oversized bodies (>1 MB), reject unknown methods
- [ ] Adds `CF-Access-Client-Id` and `CF-Access-Client-Secret` headers (from env bindings)
- [ ] Strips/rewrites sensitive headers before forwarding
- [ ] Adds cache headers for search results (`Cache-Control: public, max-age=60` for identical queries)
- [ ] Error responses from origin are passed through with proper status codes
- [ ] CPU usage stays within 10ms budget per request (no heavy transforms)
- [ ] Environment variables configured in Pages project settings

**TDD**: BFF tests (Miniflare / Vitest with Workers environment)
```ts
// bff.test.ts (using Miniflare)
test("proxies GET /api/v1/search to origin", ...)
test("adds Access headers to proxied requests", ...)
test("rejects body > 1MB", ...)
test("strips Origin and Cookie from forwarded request", ...)
test("caches identical search queries for 60s", ...)
test("passes through 4xx/5xx from origin", ...)
test("returns 405 for unsupported methods", ...)
```

**Points**: 5  
**Definition of Done**: BFF proxies correctly; auth headers injected; caching verified.

---

### Story 5.3 — Cloudflare Tunnel Deployment

**As** a platform engineer
**I want** `cloudflared` running in K3s with 2 replicas
**So that** the edge BFF can reach the origin API without public ingress

**Acceptance Criteria**:
- [ ] Tunnel created in Cloudflare dashboard with hostname route: `api.example.com` → `http://api.app.svc.cluster.local:8080`
- [ ] `cloudflared` Deployment in `infra` namespace with 2 replicas
- [ ] Token stored as K8s Secret
- [ ] `--no-autoupdate` flag set
- [ ] Tunnel shows "Healthy" in Cloudflare dashboard with 2 connectors
- [ ] Failover works: kill one replica → traffic still flows → replacement pod starts

**TDD**: Tunnel connectivity tests
```
TEST: "Tunnel is healthy"
  → kubectl get pods -n infra -l app=cloudflared → assert 2 running pods
  → Cloudflare API: GET /tunnels/<id> → assert status healthy, 2 connections

TEST: "Traffic flows through tunnel"
  → curl https://api.example.com/healthz → assert 200, body.status == "ok"

TEST: "Failover on replica loss"
  → kubectl delete pod <one-cloudflared-pod> → sleep 5s
  → curl https://api.example.com/healthz → assert still 200
  → kubectl get pods → assert replacement pod starting
```

**Points**: 5  
**Definition of Done**: Tunnel healthy with 2 connectors; failover verified.

---

### Story 5.4 — Cloudflare Access Protection

**As** a platform engineer
**I want** the origin API protected by Cloudflare Access
**So that** only the BFF (and authorized users) can reach the API

**Acceptance Criteria**:
- [ ] Access application created for `api.example.com`
- [ ] Service Token created; Client ID + Secret stored in Pages Function env vars
- [ ] Access policy: allow Service Token OR authenticated user (for direct admin access)
- [ ] Unauthenticated requests to `api.example.com` get redirected to Access login
- [ ] Origin validates `Cf-Access-Jwt-Assertion` header (optional hardening)
- [ ] BFF includes Service Token headers and gets 200

**TDD**: Access tests
```
TEST: "Unauthenticated request blocked"
  → curl https://api.example.com/healthz (no headers) → assert 302 or 403

TEST: "Service Token grants access"
  → curl with CF-Access-Client-Id + CF-Access-Client-Secret headers → assert 200

TEST: "BFF can reach origin"
  → From SPA, perform search → assert results returned (end-to-end through BFF → Access → Tunnel → API)
```

**Points**: 3  
**Definition of Done**: Unauthorized requests blocked; BFF authorized via Service Token.

---

## Epic 6 — CI/CD, Backups & Observability (Sprint 3)

### Story 6.1 — CI Pipeline (Backend)

**As** a developer
**I want** automated testing and image building on every push
**So that** I catch regressions early and deploy reliably

**Acceptance Criteria**:
- [ ] GitHub Actions workflow: `.github/workflows/backend.yml`
- [ ] Steps: lint (`golangci-lint`), unit tests, integration tests (with Postgres container), build Docker image
- [ ] Integration tests use `testcontainers-go` for Postgres
- [ ] Image pushed to GHCR on main branch merges, tagged with `git sha` + `latest`
- [ ] Build targets `linux/arm64`
- [ ] Pipeline completes in < 5 minutes
- [ ] Failed tests block merge (branch protection)

**TDD**: CI validation
```
TEST: "CI runs all tests"
  → Push branch with failing test → assert CI fails
  → Fix test → push → assert CI passes

TEST: "Image is pushed on main merge"
  → Merge PR → assert ghcr.io/<org>/<repo>/api:<sha> exists

TEST: "Image runs on ARM64"
  → docker manifest inspect <image> → assert linux/arm64 platform
```

**Points**: 5  
**Definition of Done**: CI pipeline green; image pushed on merge; ARM64 verified.

---

### Story 6.2 — CI Pipeline (Frontend + BFF)

**As** a developer
**I want** automated testing and deployment of the SPA and BFF
**So that** frontend changes are validated and deployed automatically

**Acceptance Criteria**:
- [ ] Cloudflare Pages Git integration: auto-deploy on push to `main`
- [ ] Preview deployments on PRs
- [ ] Pre-deploy: lint (ESLint), type-check (tsc), unit tests (Vitest)
- [ ] Build output verified: SPA routes work, no 404 on refresh
- [ ] BFF functions included in Pages deployment

**TDD**: Frontend CI validation
```
TEST: "Preview deploy on PR"
  → Open PR → assert Cloudflare Pages creates preview URL
  → Visit preview URL → assert SPA loads

TEST: "Type errors block deploy"
  → Push branch with TS error → assert build fails
```

**Points**: 3  
**Definition of Done**: Auto-deploy on main; preview on PR; tests gate merges.

---

### Story 6.3 — CD Pipeline (K3s Deployment)

**As** a platform engineer
**I want** automated deployment of backend images to K3s
**So that** merges to main result in automatic rollouts

**Acceptance Criteria**:
- [ ] GitHub Actions workflow triggered after image push
- [ ] Deploys via SSH (through Tailscale) + `kubectl set image` or Helm upgrade
- [ ] Rolling update strategy with health checks
- [ ] Rollback mechanism: `kubectl rollout undo` documented and tested
- [ ] Deployment notification (GitHub Actions summary or webhook)

**TDD**: CD validation
```
TEST: "Deployment updates running pods"
  → Trigger deploy → kubectl get pods -l app=api → assert new image tag matches SHA

TEST: "Rollback works"
  → Deploy broken image → assert readiness probe fails → kubectl rollout undo → assert previous version restored

TEST: "Zero-downtime during rolling update"
  → Start continuous health check → trigger deploy → assert no 5xx during rollout
```

**Points**: 5  
**Definition of Done**: Push-to-deploy working; rollback tested; zero-downtime verified.

---

### Story 6.4 — Database Backups

**As** a platform engineer
**I want** automated nightly PostgreSQL backups to OCI Object Storage
**So that** I can recover from data loss

**Acceptance Criteria**:
- [ ] K3s CronJob: nightly `pg_dump` → compress → upload to OCI Object Storage (S3-compatible API)
- [ ] Backups named with timestamp: `upgradescope-YYYY-MM-DD.sql.gz`
- [ ] Retention: keep last 7 daily backups, delete older
- [ ] Restore procedure documented and tested
- [ ] Backup job reports success/failure (logs or notification)
- [ ] OCI Object Storage bucket created with appropriate policies

**TDD**: Backup and restore tests
```
TEST: "Backup file created and uploaded"
  → Trigger backup job → assert file exists in Object Storage bucket

TEST: "Restore from backup"
  → Take backup → DROP database → Restore from backup → assert data intact

TEST: "Retention cleanup"
  → Create 10 backups → run cleanup → assert only latest 7 remain
```

**Points**: 5  
**Definition of Done**: Automated nightly backups; restore drill successful; retention working.

---

### Story 6.5 — Observability (Logs + Basic Metrics)

**As** a platform engineer
**I want** structured logging and basic metrics visibility
**So that** I can debug issues and understand system health

**Acceptance Criteria**:
- [ ] Backend API: structured JSON logs with `slog` (request method, path, status, duration, request_id)
- [ ] Poller: structured logs for each source processed (source_id, docs_found, docs_indexed, duration, errors)
- [ ] Cloudflare dashboard: Pages Functions request metrics visible
- [ ] `kubectl logs` works for all pods with reasonable log volume
- [ ] (Stretch) Lightweight metrics endpoint `/metrics` (Prometheus format) on backend API
- [ ] (Stretch) Single-binary VictoriaMetrics + Grafana if Node A has headroom

**TDD**: Observability tests
```go
func TestStructuredLogs_ContainRequestID(t *testing.T)
  → Make request → capture log output → assert JSON with request_id field

func TestStructuredLogs_ContainDuration(t *testing.T)
  → Make request → capture log output → assert duration_ms field present

func TestMetricsEndpoint(t *testing.T) // stretch
  → GET /metrics → assert 200, body contains go_goroutines
```

**Points**: 3  
**Definition of Done**: Structured logs from all components; Cloudflare metrics accessible.

---

### Story 6.6 — Load Testing & Documentation

**As** a developer
**I want** load test results and operational documentation
**So that** I know the system's limits and how to operate it

**Acceptance Criteria**:
- [ ] k6 or vegeta load test script targeting BFF search endpoint
- [ ] Baseline benchmark: requests/sec, p50/p95/p99 latency, error rate
- [ ] Verify Workers 100k/day budget isn't blown by test
- [ ] `README.md`: project overview, architecture diagram, setup instructions
- [ ] `docs/operations.md`: runbook for common tasks (deploy, rollback, backup, restore, scaling)
- [ ] `docs/architecture.md`: component diagram, data flow, security model

**TDD**: Load test assertions
```
TEST: "Search API handles 50 concurrent users"
  → k6 run with 50 VUs, 60s duration → assert p95 < 500ms, error_rate < 1%

TEST: "System recovers after load spike"
  → Run load test → wait 30s → health check → assert 200
```

**Points**: 5  
**Definition of Done**: Load test baseline established; documentation complete.

---

## Cross-Cutting Concerns

### TDD Workflow (All Stories)

```mermaid
flowchart LR
  A["🔴 Write failing test"] --> B["🟢 Write minimal code to pass"]
  B --> C["🔵 Refactor"]
  C --> A
```

1. **Red**: Write the test first. It must fail (or not compile).
2. **Green**: Write the minimum code to make the test pass.
3. **Refactor**: Clean up code and tests without changing behavior.
4. **Commit**: Each Red→Green→Refactor cycle gets its own commit with a descriptive message.

### Test Infrastructure

| Layer | Tool | Environment |
|-------|------|-------------|
| Go unit tests | `go test` + `testify` | In-memory / mocks |
| Go integration tests | `testcontainers-go` + Postgres | Docker |
| Frontend unit tests | Vitest + Testing Library | JSDOM |
| BFF tests | Vitest + Miniflare | Workers simulation |
| E2E tests | Playwright | Deployed Pages + live API |
| Load tests | k6 | Against BFF endpoint |
| Infra tests | Shell scripts + assertions | SSH to nodes |

### Definition of Done (Global)

Every story is done when:
- [ ] All acceptance criteria met
- [ ] All tests written **before** implementation (TDD)
- [ ] Tests pass in CI
- [ ] Code reviewed (PR)
- [ ] Documentation updated if applicable
- [ ] No regressions in existing tests

---

## Velocity & Capacity Planning

| Sprint | Stories | Total Points | Assumption |
|--------|---------|--------------|------------|
| 0 | 1.1, 1.2, 1.3 | 13 | Infra provisioning may have OCI wait times |
| 1 | 2.1, 2.2, 3.1, 3.2, 3.3, 3.4, 4.1, 4.2 | 44 | Core data path — heaviest sprint |
| 2 | 5.1, 5.2, 5.3, 5.4 | 26 | Frontend + edge — parallel work possible |
| 3 | 6.1, 6.2, 6.3, 6.4, 6.5, 6.6 | 26 | Ops hardening — can shed stretch items |

> [!IMPORTANT]
> Sprint 1 is the heaviest at 44 points. Consider splitting it across 3 weeks or re-prioritizing Stories 3.4 (Admin API) and 4.2 (Text Extraction) to Sprint 2 if velocity is lower than expected.

---

## Open Questions

> [!IMPORTANT]
> **Q1**: Do you want to use the "Healthy Always Free A1" sizing profile (recommended: Node A 2 OCPU/4GB, Node C 1 OCPU/8GB) or the "Strict tiny nodes" profile (1 OCPU/1GB each)?

> [!IMPORTANT]
> **Q2**: For the backend, the report recommends **Go** as the best default for constrained ARM nodes. Are you happy with Go, or do you prefer Node.js (Fastify) for a single-language stack?

> [!WARNING]
> **Q3**: Sprint 1 is loaded at 44 points. Should we split it into Sprint 1a / 1b, or deprioritize the Admin API (Story 3.4) to Sprint 2?

> [!NOTE]
> **Q4**: Do you already have a domain name and Cloudflare account set up, or should Story 5.3 (Tunnel) include account/domain setup steps?

> [!NOTE]
> **Q5**: The report suggests PostgreSQL outside K3s on Node C for stability. Do you have a preference (systemd/docker on Node C vs. K8s StatefulSet)?
