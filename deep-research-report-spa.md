# DIY Full‑Stack “Indexer + Search Portal” on OCI Free Tier with Cloudflare Edge

## Executive summary

This report designs a complete, DIY full‑stack project inspired by the provided diagram: an **edge‑served SPA + edge BFF** calling a **private origin** through **Cloudflare Tunnel**, backed by a lightweight **K3s** cluster and a **PostgreSQL** database, with background **poller/scraper/indexer** jobs. The project goal is a pragmatic v1 you can run on three small nodes, yet with a clear path to production hardening.

Key design decisions:

- **Edge entrypoint**: Static SPA on Cloudflare Pages; BFF implemented as Pages Functions (Workers runtime) for same‑domain API routes and edge middleware capability. Pages Functions runs on Workers. citeturn2search0turn2search4turn4search23  
- **Private origin with no inbound ports**: Backend API exposed via Cloudflare Tunnel, where `cloudflared` makes **outbound‑only** connections to Cloudflare’s network (no public origin IP required). citeturn10search2turn11search6  
- **Free‑tier constraints are real**: Workers Free has a **100,000 requests/day** cap and ~**10 ms CPU time** per invocation, so the edge BFF must remain lightweight (auth, validation, routing, caching headers), not heavy compute. citeturn0search1turn2search2turn2search6  
- **K3s on small nodes needs careful sizing**: K3s’ own guidance lists **2 cores / 2 GB RAM** as a baseline for a server node. If your “1 OCPU / 1 GB” assumption is strict, you’ll likely need to disable packaged components (Traefik/ServiceLB/metrics-server) and accept reduced reliability; if you can allocate more RAM (OCI A1 “Always Free” commonly allows more across instances), you can run a much healthier cluster. citeturn8view0turn9view0turn0search17turn12search0  
- **Database strategy**: Default recommendation is **self‑hosted PostgreSQL pinned to a “DB node”** (or run it outside Kubernetes on that node for stability). PostgreSQL full‑text search (FTS) provides “good enough” indexing/search at minimal resource cost. citeturn7search4turn7search8turn7search0  
- **Security posture**: Protect the origin with Cloudflare Access; use **Service Tokens** so only your edge BFF can call the API, and validate Access JWTs at the origin if you ever allow direct calls. citeturn11search0turn11search1turn5search12  
- **HA within free limits**: Run multiple `cloudflared` replicas (even on tiny nodes) because Cloudflare explicitly supports replicas and failover for a tunnel; this provides meaningful availability improvement even if your control plane isn’t HA. citeturn2search3turn2search19turn10search0turn10search1  

Referenced platforms: entity["company","Cloudflare","cdn and edge platform"], entity["company","Oracle","cloud provider"] (OCI), and entity["company","GitHub","code hosting platform"] for CI/CD.

## Project definition and requirements

### The DIY project

A complete, end‑to‑end “**Context Index**” application (inspired by the diagram’s “poller/scraper/indexer” + “context DB”):  

- A web UI where you add “sources” (RSS feeds, URLs, docs endpoints).
- Background jobs fetch content, extract text, and persist canonical “documents.”
- A searchable interface (FTS to start) returning ranked results, with document preview/highlighting.
- Admin endpoints for job status, source health, and basic metrics.

The architecture mirrors the inspiration diagram’s separation of concerns:

- **Cloudflare Edge**: SPA + BFF (gateway/middleware).
- **Compute**: API + indexing logic on a small cluster.
- **Workers**: Poller/Scraper jobs as K3s CronJobs.
- **Database**: PostgreSQL, ideally isolated to one node for predictable IO.

### Hard constraints and what they imply

- **Workers Free plan caps**: 100k requests/day; low CPU time budget per request. This pushes compute (scraping, parsing, indexing) to OCI, and keeps “edge” logic minimal. citeturn0search1turn2search2turn2search6  
- **Cloudflare Pages Functions quotas** share the Workers quota; you must budget all edge requests together. citeturn0search29turn2search0  
- **K3s server sizing**: Official baseline is higher than 1 GB RAM. If your nodes truly are 1 GB each, you should treat K3s as “best‑effort” and aggressively disable optional components. citeturn8view0turn9view0  
- **OCI Free Tier storage**: 200 GB combined boot+block volume and up to five always‑free volume backups; object storage has a small always‑free tier (and S3‑compatibility exists for tooling). citeturn6search2turn12search0turn6search1  

## Proposed architecture

### Topology and network flows

```mermaid
flowchart LR
  U[User Browser] -->|HTTPS| CF_EDGE[Cloudflare Edge<br/>Pages (SPA) + Pages Functions (BFF)]
  CF_EDGE -->|BFF fetch() HTTPS| API_HOST[api.example.com<br/>Cloudflare DNS/Proxy]

  API_HOST -->|Cloudflare Tunnel| TUNNEL[cloudflared replicas<br/>outbound-only connections]
  TUNNEL -->|Cluster DNS| SVC_API[svc/api (ClusterIP)]

  subgraph OCI_VCN[OCI VCN / Private Subnet]
    subgraph K3S[K3s Cluster]
      N1[Node A (RN8G-equivalent)<br/>k3s server+agent<br/>API deployment<br/>Indexer worker]:::node
      N2[Node B (RN3G-equivalent)<br/>k3s agent<br/>Poller/Scraper CronJobs<br/>cloudflared replica]:::node
      N3[Node C (RN6G-equivalent)<br/>DB-focused node<br/>Postgres OR pinned StatefulSet<br/>optional: cloudflared replica]:::node

      SVC_API -->|SQL| PG[(PostgreSQL)]
      JOBS[Poller/Scraper CronJobs] -->|HTTP fetch| Internet[(External sites/APIs)]
      JOBS -->|write docs| PG
      N1 --- SVC_API
      N2 --- JOBS
      N3 --- PG
    end
  end

  CF_EDGE -->|Optional: Access login| AUTH[Cloudflare Access]
  AUTH -->|Service Token / JWT| API_HOST

  classDef node fill:#eef,stroke:#99f,stroke-width:1px;
```

Why these flows work:

- **No inbound exposure** on OCI nodes is required because Tunnel is outbound‑only from `cloudflared` to Cloudflare. citeturn10search2turn11search6  
- **Tunnel resiliency** is improved by running multiple `cloudflared` replicas; Cloudflare documents replicas as the primary HA/failover method for tunnel‑hostname routes. citeturn2search3turn2search19  
- **SPA routing** is handled cleanly on Pages: Pages defaults to SPA behavior unless you include a top‑level `404.html`, and you can also enforce rewrites via `_redirects` if you need custom behavior. citeturn2search1turn2search37  

## Concrete component choices and tradeoffs

### Frontend SPA framework options

Cloudflare Pages supports common SPA workflows; absent `404.html`, Pages assumes a SPA and routes unknown paths to `/`. citeturn2search37turn4search23  

| Option | Why it fits free-tier + Pages | Tradeoffs | Recommendation |
|---|---|---|---|
| React + Vite | Very common SPA stack; fast builds; easy static output for Pages | Slightly larger bundles vs some alternatives | **Best default** for broad OSS ecosystem |
| Vue + Vite | Strong DX; similar to React operationally | Smaller hiring pool in some teams | Great alternative if you prefer Vue |
| SvelteKit (SPA build) | Smaller runtime; pleasant DX | Must ensure pure SPA output, avoid SSR features | Good if you want minimal JS runtime |
| Astro (SPA islands) | Can keep most pages static while using islands | If you need a “pure SPA app shell,” Astro adds conceptual overhead | Good for content-heavy UI |

### BFF / edge worker pattern

Pages Functions executes code on the Cloudflare network using the Workers runtime. citeturn2search0  
Workers Free limits matter: **10 ms CPU** per request, 128 MB memory, and 100k requests/day. citeturn2search2turn0search1  

**Recommended BFF responsibilities (edge-safe):**
- Request validation, schema checks (fast).
- Session/auth enforcement, user identity propagation.
- Rate limiting (lightweight counters, or Cloudflare-side rules).
- Cache headers and conditional requests (ETags, `If-None-Match`).
- Proxying to origin API.

**Avoid in the BFF on Free:**
- Heavy HTML parsing, scraping, expensive crypto, or large JSON transformations (CPU budget). citeturn2search2turn2search6  

### Backend language/framework options

On small ARM nodes, prioritize a low-memory footprint and simple deployment.

| Backend option | Why it fits | Tradeoffs | Recommendation |
|---|---|---|---|
| Go (stdlib net/http + chi or gin) | Static binary; excellent performance per RAM; good for scrapers/indexers | Less “batteries included” than full MVC frameworks | **Best default** for constrained nodes |
| Node.js (Fastify) | Great DX, rich ecosystem for scraping/parsing | Higher baseline RAM than Go | Good if you want one language end-to-end |
| Python (FastAPI) | Excellent dev speed; great parsing libs | Memory overhead; slower cold performance on tiny nodes | Better once you have >2 GB/node |

### Database choice and placement

OCI Always Free commonly provides a pool of “free resources” (e.g., A1 Flex OCPU-hours and GB-hours) that can be distributed across instances; see Oracle’s Always Free documentation for the exact quotas and how they translate to “always-on” usage. citeturn0search17turn12search0turn0search3  

**Option A: Self-host PostgreSQL (recommended for OSS + control)**
- Place Postgres on Node C (DB-focused), either:
  - **Outside Kubernetes** (systemd or Docker) for the most stability on tiny nodes, or  
  - **Inside Kubernetes** as a StatefulSet pinned to Node C with a local PV.

Postgres full-text search uses `tsvector`/`tsquery` with ranking and controls; it’s a strong “free baseline” for search without additional services. citeturn7search4turn7search0turn7search8  

**Option B: “Managed alternative”**
- If you prefer a hosted Postgres, Cloudflare Hyperdrive supports Postgres and Postgres-compatible databases and is available even on the Workers Free plan with a query limit. citeturn4search8turn4search1turn4search20  
- However, “managed Postgres” on a free tier is often quota-limited and may not be truly production-grade; treat it as a staging/learning upgrade rather than a guaranteed no-cost production DB.

### Indexing/search service

Start with Postgres FTS; add a dedicated search engine later only if needed.

| Search/index option | Resource profile | Capabilities | Notes |
|---|---|---|---|
| PostgreSQL FTS (tsvector + GIN) | Lowest extra footprint | Ranking, stemming, web-like query parsing | Best v1 choice. citeturn7search4turn7search0 |
| Meilisearch | Moderate; RAM-to-disk ratio guidance suggests it can run with lower RAM but performance varies | Typo tolerance, instant search UX | Good when you outgrow Postgres FTS. citeturn7search2 |
| Typesense | Lightweight baseline process; RAM scales with indexed data | Faceting, instant search | Good “next step” if you want a dedicated engine. citeturn7search3turn7search19 |

### Secure connectivity between nodes

This diagram family often uses a private mesh (Tailscale-style) between compute and DB.

- **Tailscale** builds on WireGuard and adds NAT traversal plus additional controls; it can use DERP relays when direct links aren’t possible (usually slower than direct). citeturn3search6turn3search1turn3search0  
- **WireGuard** is a minimal VPN protocol and implementation designed for modern cryptography and simplicity. citeturn3search15turn3search2  

In OCI, you can also rely on the VCN private network for node-to-node traffic and use Tailscale/WireGuard primarily for **admin access** (SSH/kubectl) from your laptop.

| Option | Pros | Cons | Recommendation |
|---|---|---|---|
| OCI VCN private subnet | No extra software; lowest latency | You still need secure admin entry | Use by default for east-west |
| Tailscale | Easiest remote admin; strong NAT traversal | Relayed paths can be slower; third-party control plane | Best “it just works” admin mesh. citeturn3search1turn3search6 |
| Pure WireGuard | Full control; minimal moving parts | More manual key/config management | Good if you want maximum DIY. citeturn3search15turn3search8 |

## Deployment plan and order of operations

This section includes an **order of operations** and a **minimal reproducible v1**.

### High-level order of operations

**OCI prerequisites**
1. Provision three VMs in a private subnet; ensure unique hostnames for K3s nodes. citeturn8view0  
2. Configure security rules: K3s server must be reachable on TCP 6443 from all nodes; Flannel VXLAN uses UDP 8472; metrics-server needs TCP 10250 between nodes (if enabled). Do **not** expose VXLAN ports publicly. citeturn8view0  
3. Decide your “DB node” persistent storage layout. OCI Always Free includes 200GB combined boot+block storage and allows multiple always-free volume backups. citeturn6search2turn6search0  
4. (Optional but recommended) Provision Object Storage for backups; Oracle documents Always Free Object/Archive Storage and monthly API request limits; Object Storage supports an S3 compatibility API. citeturn12search0turn6search1  

**K3s cluster**
5. Install K3s server on Node A; join Node B and Node C as agents. Basic install uses the `get.k3s.io` script; agents join using `K3S_URL` + `K3S_TOKEN`. citeturn1search0turn1search4  
6. If resource constrained, disable packaged components you don’t need (Traefik, metrics-server, ServiceLB) using `--disable`. citeturn9view0  
7. Label nodes and apply taints so Postgres stays on Node C and background jobs stay on Node B.

**Cloudflare edge**
8. Create a Pages project connected to your Git repo (auto deploy on push). citeturn4search3turn4search7  
9. Implement BFF endpoints using Pages Functions routing (`/functions` directory structure controls the routes). citeturn2search4turn2search0  

**Tunnel + origin**
10. Create a Cloudflare Tunnel and publish a hostname route mapping `api.example.com` to your in-cluster service. Tunnel setup is done in the dashboard under Tunnels, then publish routes by hostname → service URL. citeturn0search2turn0search6  
11. Deploy `cloudflared` into K3s as a separate deployment and run **2 replicas** for failover. Cloudflare recommends `cloudflared` as an adjacent deployment and explicitly supports multiple replicas on the same tunnel. citeturn10search0turn2search19turn2search3  

**Access + CI/CD**
12. Protect the origin with Cloudflare Access; create **Service Tokens** for machine-to-machine calls from your BFF to the origin. citeturn5search12turn11search0turn11search3  
13. Set up CI/CD:
   - Pages uses built-in Git integration (automatic deploy on pushes). citeturn4search3turn4search7  
   - Worker deployments (if you use a standalone Worker) can use Cloudflare’s official Wrangler GitHub Action. citeturn4search10turn4search2  
   - Backend container build + push + `kubectl apply`/Helm upgrade via GitHub Actions.

### Minimal reproducible setup (v1)

The following assumes Ubuntu-like hosts and ARM64 instances. Adjust paths/versions as needed.

#### K3s install and join commands

**Node A (control plane, “RN8G-equivalent”)**

```bash
# On Node A
curl -sfL https://get.k3s.io | sh -s - server \
  --write-kubeconfig-mode 644 \
  --disable traefik \
  --disable servicelb \
  --disable metrics-server
# Disabling packaged components is supported via --disable. (Docs cited in report text.)
```

The `--disable` approach is documented for packaged components (Traefik/metrics-server/etc.). citeturn9view0  

Get the node token:

```bash
sudo cat /var/lib/rancher/k3s/server/node-token
```

Agents join with `K3S_URL` and `K3S_TOKEN`. citeturn1search4  

**Node B and Node C (agents)**

```bash
# On Node B and Node C
export K3S_URL="https://<NODE_A_PRIVATE_IP>:6443"
export K3S_TOKEN="<paste node-token>"
curl -sfL https://get.k3s.io | sh -s - agent
```

Ensure network rules allow required intra-cluster ports (especially 6443/TCP and 8472/UDP if using Flannel VXLAN). citeturn8view0  

Label and taint nodes (example):

```bash
# On Node A
kubectl label node <node-b-name> node-role=worker-jobs
kubectl label node <node-c-name> node-role=db

# Prefer to keep most workloads off DB node
kubectl taint node <node-c-name> dedicated=db:NoSchedule
```

#### PostgreSQL deployment

**Lowest-risk on tiny nodes**: run Postgres on Node C outside Kubernetes (systemd or docker) and point the API at it.  
If you *must* run in Kubernetes, pin it to Node C and tolerate the taint:

```yaml
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: postgres
  namespace: app
spec:
  serviceName: postgres
  replicas: 1
  selector:
    matchLabels: {app: postgres}
  template:
    metadata:
      labels: {app: postgres}
    spec:
      nodeSelector:
        node-role: db
      tolerations:
        - key: "dedicated"
          operator: "Equal"
          value: "db"
          effect: "NoSchedule"
      containers:
        - name: postgres
          image: postgres:17
          ports:
            - containerPort: 5432
          env:
            - name: POSTGRES_PASSWORD
              valueFrom:
                secretKeyRef:
                  name: postgres-secret
                  key: password
          volumeMounts:
            - name: pgdata
              mountPath: /var/lib/postgresql/data
  volumeClaimTemplates:
    - metadata:
        name: pgdata
      spec:
        accessModes: ["ReadWriteOnce"]
        resources:
          requests:
            storage: 20Gi
```

For search, implement Postgres FTS using `to_tsvector`, `websearch_to_tsquery`, and rank functions; those are standard documented capabilities. citeturn7search0turn7search8  

#### Backend API deployment (Go example)

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: api
  namespace: app
spec:
  replicas: 2
  selector:
    matchLabels: {app: api}
  template:
    metadata:
      labels: {app: api}
    spec:
      containers:
        - name: api
          image: ghcr.io/<org>/<repo>/api:latest
          ports:
            - containerPort: 8080
          env:
            - name: DATABASE_URL
              valueFrom:
                secretKeyRef:
                  name: app-secrets
                  key: database_url
---
apiVersion: v1
kind: Service
metadata:
  name: api
  namespace: app
spec:
  selector: {app: api}
  ports:
    - name: http
      port: 8080
      targetPort: 8080
  type: ClusterIP
```

#### Poller/scraper/indexer as CronJobs

```yaml
apiVersion: batch/v1
kind: CronJob
metadata:
  name: poller
  namespace: app
spec:
  schedule: "*/15 * * * *"
  jobTemplate:
    spec:
      template:
        spec:
          nodeSelector:
            node-role: worker-jobs
          containers:
            - name: poller
              image: ghcr.io/<org>/<repo>/poller:latest
              env:
                - name: DATABASE_URL
                  valueFrom:
                    secretKeyRef:
                      name: app-secrets
                      key: database_url
          restartPolicy: OnFailure
```

#### Cloudflare Tunnel in Kubernetes (cloudflared)

Cloudflare’s Tunnel model is explicitly designed for **outbound-only** connectivity, avoiding a publicly routable origin IP. citeturn10search2turn11search6  
Ingress rules must include a catch-all rule. citeturn0search9turn0search34  

**Create a tunnel and token** in the dashboard (Networking → Tunnels) and add a hostname route mapping `api.example.com` → `http://api.app.svc.cluster.local:8080`. citeturn0search2turn0search6  

Then deploy `cloudflared`:

```yaml
apiVersion: v1
kind: Namespace
metadata:
  name: infra
---
apiVersion: v1
kind: Secret
metadata:
  name: cloudflared-token
  namespace: infra
type: Opaque
stringData:
  token: "<YOUR_TUNNEL_TOKEN>"
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: cloudflared
  namespace: infra
spec:
  replicas: 2
  selector:
    matchLabels: {app: cloudflared}
  template:
    metadata:
      labels: {app: cloudflared}
    spec:
      containers:
        - name: cloudflared
          image: cloudflare/cloudflared:latest
          args: ["tunnel", "--no-autoupdate", "run", "--token", "$(TUNNEL_TOKEN)"]
          env:
            - name: TUNNEL_TOKEN
              valueFrom:
                secretKeyRef:
                  name: cloudflared-token
                  key: token
```

Cloudflare documents that you should run `cloudflared` as an adjacent deployment and can scale replicas, without creating a new tunnel per replica. citeturn10search0turn10search1turn2search19  
Cloudflare also documents tunnel HA behavior and replica-based failover. citeturn2search3turn2search19  

#### Pages + Functions BFF (minimal pattern)

- Pages Functions runs on Workers and provides dynamic “BFF” endpoints. citeturn2search0turn2search4  
- Requests count against Workers Free limits. citeturn0search29turn0search1  

Example `/functions/api/search.ts` (TypeScript-style pseudocode):

```ts
export async function onRequestGet(ctx) {
  const url = new URL(ctx.request.url);
  const q = url.searchParams.get("q") ?? "";

  // Validate quickly; keep CPU usage low on Free tier.
  if (q.length < 2) return new Response("Query too short", { status: 400 });

  // Forward to origin API through tunnel hostname.
  // If origin is protected by Access Service Tokens, include headers here.
  const resp = await fetch(`https://api.example.com/search?q=${encodeURIComponent(q)}`, {
    headers: {
      "CF-Access-Client-Id": ctx.env.CF_ACCESS_CLIENT_ID,
      "CF-Access-Client-Secret": ctx.env.CF_ACCESS_CLIENT_SECRET,
    },
  });

  return new Response(resp.body, resp);
}
```

Service Tokens consist of a Client ID and Client Secret, and Cloudflare documents the headers for automated systems. citeturn11search0turn11search3  

#### CI/CD skeleton

- Pages Git integration: Cloudflare can auto deploy on every push. citeturn4search3turn4search7  
- For Workers (if used separately), Cloudflare provides an official GitHub Action using Wrangler. citeturn4search10turn4search2  

Example backend GitHub Actions flow (conceptual):

```yaml
name: Deploy backend
on:
  push:
    branches: [ main ]
jobs:
  build-and-deploy:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - name: Build and push image
        run: |
          docker buildx build --platform linux/arm64 -t ghcr.io/<org>/<repo>/api:${{ github.sha }} --push ./backend
      - name: Deploy to k3s via SSH
        run: |
          # ssh into Node A via your chosen method (Tailscale/WireGuard/SSH allowlist)
          # then kubectl set image / kubectl apply
          echo "deploy steps..."
```

## Resource sizing and mapping to RN3G/RN6G/RN8G equivalents

### Reality check on OCI free-tier sizing

Oracle’s Always Free documentation for Ampere A1 is based on monthly “OCPU hours” and “GB hours,” which can translate into a larger always-on allocation than “1 OCPU / 1 GB” depending on how you distribute resources across instances. citeturn0search17turn0search3turn12search0  

K3s’ official requirements list a **server baseline** of 2 cores / 2 GB RAM. If your “Node A” is truly 1 core / 1 GB, expect instability unless you heavily pare down K3s components and place minimal workload on the control plane. citeturn8view0turn9view0  

### Suggested node role mapping

| Diagram label | OCI node role | What runs there | Why |
|---|---|---|---|
| RN8G | Node A (control plane) | K3s server+agent, API pods (2 replicas), indexer worker | Central coordination; keep API close to in-cluster services |
| RN3G | Node B (worker) | K3s agent; CronJobs: poller/scraper; optional cloudflared replica | CPU-bursty background tasks belong on a worker |
| RN6G | Node C (DB node) | PostgreSQL (preferably isolated); optional K3s agent; optional cloudflared replica | Isolate storage IO and memory usage for DB |

### Two sizing profiles

**Profile “Strict tiny nodes” (if you truly only have ~1 GB RAM each)**
- Node A: K3s server with **Traefik/ServiceLB/metrics-server disabled**; run only API + minimal core. citeturn9view0turn8view0  
- Node B: one CronJob at a time; serial execution; enforce Kubernetes resource requests/limits aggressively.
- Node C: Postgres outside K8s strongly preferred; tune Postgres memory down (e.g., low shared_buffers, conservative work_mem).  
Tradeoff: fragile control plane; less observability; fewer replicas.

**Profile “Healthy Always Free A1 distribution” (recommended if you can reconfigure)**
- Node A: ≥2 GB RAM, ideally 2 OCPU / 4–8 GB.
- Node B: 1 OCPU / 4–8 GB (jobs + cloudflared).
- Node C: 1 OCPU / 8 GB (DB + backups).  
Tradeoff: still free, but dramatically more stable; opens the door to enabling metrics-server and basic monitoring. citeturn0search17turn12search0turn8view0  

## Security, backup, and HA recommendations within free-tier constraints

### Network exposure and firewalling

- Cloudflare Tunnel is explicitly designed so you can **block all ingress** and allow only egress from `cloudflared`, implementing a “positive security model.” citeturn0search6turn0search27  
- Ensure K3s internal ports (6443/TCP, 8472/UDP, etc.) are only reachable within your VCN, and never exposed publicly—K3s warns against exposing VXLAN. citeturn8view0  

### Origin protection with Cloudflare Access

Cloudflare Access acts as an identity-aware proxy in front of your application, checking each request against Access policies. citeturn5search12turn5search2  

Recommended pattern for this architecture:
- Protect `api.example.com` with Access.
- Create a **Service Token** for your Pages Functions BFF (machine-to-machine). Service tokens provide a Client ID/Secret pair; Cloudflare documents the exact headers. citeturn11search0turn11search3  
- In Pages Functions, include those headers when calling the origin.
- Optionally, validate Access JWTs at the origin (`Cf-Access-Jwt-Assertion`) if you ever allow direct client calls to the API. citeturn11search1turn11search2  

### Tunnel availability

Cloudflare describes how `cloudflared` establishes multiple outbound connections and recommends replica deployment for availability and failover; replicas all attach to the same tunnel. citeturn2search3turn2search19  

Practical recommendation:
- Run **2 replicas** (Node A + Node B).  
- If Node A is overloaded, run replicas on Node B + Node C instead.

### Backups

**Postgres backups**
- Nightly logical dumps (`pg_dump`) are simplest for v1.
- Store dumps in OCI Object Storage; Always Free includes a limited amount of Object/Archive storage and monthly API request limits. citeturn12search0turn12search0  
- OCI documents an S3 compatibility API for Object Storage, which makes it easier to use standard backup tools that speak S3. citeturn6search1  

**Node/volume backups**
- OCI Always Free includes a limited number of volume backups (boot+block volume backups). citeturn6search2turn6search0  

### HA expectations (what you can and cannot do for free)

- **Tunnel HA**: feasible and recommended (replicas). citeturn2search3turn2search19  
- **Stateless app HA**: feasible (2 replicas of API across Node A/B).  
- **K3s control plane HA**: true HA with embedded etcd requires **three or more server nodes**. That’s hard on 1 GB nodes and often not worth it until you can allocate >2–4 GB per server node. citeturn1search1turn8view0  
- **Database HA**: not realistic on strict tiny nodes. Production-grade HA would use streaming replication or a managed DB; treat this as a roadmap item.

## Testing, observability, cost/limitations, and roadmap

### Testing strategy

- **Contract tests for BFF ↔ API**: schema validation on both sides; keep payloads stable and versioned.
- **Integration tests in CI**: bring up Postgres + API in containers, run migrations, seed fixtures, test `/search`, `/sources`, `/jobs`.
- **E2E**: Playwright against the deployed Pages site; include SPA routing and auth flow tests.
- **Load testing**: k6 or vegeta hitting BFF endpoints; keep an eye on Workers quotas.

### Observability suggestions for constrained nodes

On strict small nodes, avoid “kube-prometheus-stack” (too heavy). Instead:

- **Start with “logs first”**: structured JSON logs from API and jobs; ship via lightweight agents only if needed.
- **Enable metrics-server only when you have headroom** (K3s packages it by default, but you can disable/enable via packaged components). citeturn9view0  
- **Leverage Cloudflare’s built-in visibility**:
  - Pages/Functions provides request success/error visibility in the dashboard; Cloudflare has historically highlighted this Functions metrics view. citeturn2search12  
- **Add a lightweight metrics stack later**:
  - Single Prometheus + Grafana with strict resource limits, or a lighter TSDB like VictoriaMetrics (single binary) if you can spare RAM.

### Cost and limitations summary

**Cloudflare (Free plan constraints you must design around)**
- Workers Free: **100,000 requests/day**, ~**10 ms CPU time** per invocation, 128 MB memory, limited subrequests. citeturn0search1turn2search2turn2search6  
- Pages Functions requests count against Workers Free quotas. citeturn0search29turn2search0  
- Pages Free has platform limits (for example, a file count limit per site). citeturn0search8  
- Tunnel is outbound-only connectivity with `cloudflared`; replica support exists for HA. citeturn0search6turn2search3  
- Turnstile is positioned as free to use (useful for protecting public forms/endpoints if you don’t put the whole site behind Access). citeturn5search7turn5search10turn5search31  

**OCI (Always Free constraints that shape your design)**
- Compute and memory are limited by monthly free quotas (OCPU hours and GB hours), and storage is capped (notably 200 GB combined boot+block). citeturn0search17turn6search2turn0search3  
- Object/Archive storage in Always Free is limited and has API request caps; plan backups accordingly. citeturn12search0turn6search1  

### Roadmap from v1 to production

**Stage v1 (reproducible and stable enough)**
- SPA + Pages Functions BFF + Tunnel to a single API deployment.
- Postgres on a DB node with nightly dumps to Object Storage.
- Two `cloudflared` replicas.

**Stage v2 (operational hardening)**
- Add Cloudflare Access in front of `api.example.com`, using Service Tokens for BFF-to-origin calls. citeturn11search0turn5search12  
- Add job queueing semantics (at-least-once) using either Kubernetes-native patterns or a lightweight broker; optionally experiment with Cloudflare Queues free tier (if you want to push some async triggers to the edge). citeturn0search25  
- Add minimal monitoring (metrics-server + a lightweight TSDB).

**Stage v3 (availability and scalability)**
- Move to a properly sized control plane, or accept that K3s HA is only worth it with adequate RAM and three server nodes. citeturn1search1turn8view0  
- Add a dedicated search engine (Typesense/Meilisearch) once Postgres FTS becomes limiting. citeturn7search3turn7search2  
- Consider DB replication or a managed Postgres if uptime matters more than “all free.”

### Checklist of deliverables

- Cloudflare DNS zone + Pages project connected to Git repo (auto deploy on push). citeturn4search3turn4search7  
- SPA deployed and SPA routing verified (no unexpected 404 behavior). citeturn2search37turn2search1  
- Pages Functions BFF routes implemented via `/functions/*`. citeturn2search4turn2search0  
- K3s cluster formed; node labels/taints applied; packaged components disabled/enabled intentionally. citeturn9view0turn1search4  
- PostgreSQL running with persistent storage; schema + FTS index created. citeturn7search4turn7search8  
- Poller/scraper/indexer jobs scheduled and writing documents.  
- Cloudflare Tunnel created; hostname route configured; `cloudflared` deployed with ≥2 replicas. citeturn0search2turn2search19  
- Access policy + Service Token configured (if you choose the “BFF-only API access” model). citeturn11search0turn5search12  
- Backups: nightly DB dump to OCI Object Storage; restore drill documented. citeturn12search0turn6search1  
- CI/CD: backend image build and deploy pipeline; Pages auto deploy confirmed. citeturn4search10turn4search7  

### Key official documentation links (for quick reference)

```text
Cloudflare Workers limits: https://developers.cloudflare.com/workers/platform/limits/
Cloudflare Pages Functions: https://developers.cloudflare.com/pages/functions/
Cloudflare Tunnel setup: https://developers.cloudflare.com/tunnel/setup/
Cloudflare Tunnel on Kubernetes: https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/deployment-guides/kubernetes/
Cloudflare Tunnel availability (replicas): https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/configure-tunnels/tunnel-availability/
Cloudflare Access Service Tokens: https://developers.cloudflare.com/cloudflare-one/access-controls/service-credentials/service-tokens/
K3s requirements: https://docs.k3s.io/installation/requirements
K3s packaged components / --disable: https://docs.k3s.io/installation/packaged-components
Oracle Always Free resources: https://docs.oracle.com/iaas/Content/FreeTier/freetier_topic-Always_Free_Resources.htm
OCI Object Storage S3 compatibility API: https://docs.oracle.com/en-us/iaas/Content/Object/Tasks/s3compatibleapi_topic-Amazon_S3_Compatibility_API_Support.htm
PostgreSQL text search types/functions: https://www.postgresql.org/docs/current/datatype-textsearch.html
```