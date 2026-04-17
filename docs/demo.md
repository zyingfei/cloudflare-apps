# Demo script — 2 minutes

> The literal click path for the interview walkthrough. Practice it once before the interview. Screen-share the browser, nothing else. Don't show your editor unless asked.
> **Status semantics (2026-04-16)**: the checkboxes in this file are per-demo run prep, not a repository completion tracker. Tick them only for a specific live rehearsal or interview after you've verified the environment that day.

---

## Before you start (prep, not in the clock)

- [ ] Live URL loads (test 10 min before the call)
- [ ] Poller has run recently so `api_changes` is fresh; verify the Next 14.2.3 → 15.0.0 golden row set is present in `docs/extractor-golden.md`
- [ ] `t3-oss/create-t3-app` is **pre-ingested** so the golden demo is instant (no 8-second clone delay on stage)
- [ ] A second repo ready to paste live if the interviewer asks — pick something TypeScript-heavy with 200-500 files, not a monorepo
- [ ] Browser tabs: (1) the live app, (2) the GitHub repo, (3) `docs/pitch.md` on GitHub for the problem framing if needed. Nothing else.
- [ ] Close Slack, email, notifications

---

## The 2 minutes

### Beat 1 — The problem, not the product (0:00–0:20)

> "Every Friday I merge a stack of Dependabot PRs. Most of them are fine. A few months ago one of them wasn't — the release notes mentioned a breaking change in `getServerSideProps`, but I had 12 PRs to get through and I missed it. CI went red on Monday. I started thinking: why do I still `grep` through release notes as prose when release notes are basically structured data if you squint at them? So I built this."

**[Open the live URL. Don't explain the UI yet.]**

### Beat 2 — The golden demo moment (0:20–0:50)

> "I'll show you with a real repo — the `t3-oss/create-t3-app` starter, 20k stars, TypeScript. I've pre-ingested it so we don't wait on the clone."

**[Select the pre-ingested repo from the recent list, or paste the URL. Show the "147 files parsed, 2,412 symbols" panel if visible.]**

> "I pick `next` from the dependency dropdown — that dropdown is populated from the repo's actual `package.json`. I pick `15.0.0` as the target. And I click Analyze."

**[Click. Wait for the report to render — should be under 3 seconds.]**

> "Here's what Upgrade Scope found. **12 files use `getServerSideProps`** — that was removed in Next 15.0.0. **Three files use the old App Router cache API** — changed in 14.2.0. **Eight `router.push` calls** — those are fine, unchanged. I get a total effort line at the top: 15 files to touch, a few hours of work. I know exactly what my Monday looks like, in 15 seconds, without reading a single release note."

**[Click one of the `file:line` rows. It opens the real GitHub line in a new tab.]**

> "Each row is a clickable jump to the exact line on GitHub. That's the product."

### Beat 3 — Why this isn't LLM magic (0:50–1:20)

> "Two things make this different from 'ask ChatGPT if my upgrade is safe'."

**[Back to the app. Show the architecture diagram or gesture at it if you've memorized it.]**

> "**One: there's no LLM on the hot path, at all.** The release note extraction is deterministic. Each release note goes through tree-sitter-markdown — same tree-sitter that IDEs use to highlight your code — and a per-project adapter I wrote in about 50 lines of Go. The adapter walks the markdown AST, detects breaking-change sections by heading text and emoji, and extracts inline-code spans as candidate symbols. The output is one row per changed symbol in a Postgres table. I can `cat` it and verify it by hand. No hallucinations, no API key, reproducible."

> "**Two: the caller side is tree-sitter-typescript.** When you paste a repo, it gets shallow-cloned and parsed — every function call, every import, every JSX component. That goes into a flat `code_symbols` table. And then the entire impact query is a SQL JOIN: `code_symbols × api_changes ON symbol`, filtered by version range. Under 100ms. Fast, inspectable, explainable."

**[Optional, if asked about the fallback:]**

> "If the structured analysis is empty — which happens for release notes I haven't written an adapter for — the page falls back to plain Postgres full-text search over the raw release note bodies. `tsvector`, GIN index, `ts_rank_cd`, `ts_headline`. Well-trodden and sub-100ms. That's the safety net."

### Beat 4 — The infra flex (1:20–1:50)

**[If the interviewer is clearly product-focused, skip to Beat 5. If they're curious about infra, this is where you drop the full stack story.]**

> "The infra side: the final deployed shape is still free-tier. The frontend is a static React SPA on Cloudflare Pages, a Pages Functions BFF runs at the edge, and the backend runs on K3s across OCI free-tier ARM nodes with **zero public ports open**. All incoming traffic goes through a Cloudflare Tunnel — `cloudflared` dials out to Cloudflare, Cloudflare routes browser requests back through the same connection. Total hosting cost: effectively $0."

> "By the end of Phase 1, the app already runs on the final free-tier shape: static React on Cloudflare Pages, a Pages Functions BFF at the edge, Cloudflare Access in front of the origin, and K3s on three OCI free-tier nodes with Postgres as a StatefulSet and multi-replica `cloudflared`. Phase 2 is the operability pass: GHCR + `kubectl rollout` over Tailscale, nightly `pg_dump` to OCI Object Storage with a tested restore drill, `slog` + `/metrics`, and a k6 load baseline."

### Beat 5 — The phased delivery (1:50–2:00)

> "The thing I'm proudest of isn't any one piece — it's the sequencing. The `implementation_plan_mvp.md` in the repo is phased so the live URL is always demo-able, but it still lands the real free-tier architecture in the committed scope. Phase 1 gets all the way to Pages + BFF + Access + K3s; Phase 2 hardens deploys, restores, logs, metrics, and load evidence. Nothing in the detailed plan is dropped; it's ordered so each migration has a rollback path. Happy to walk through whichever layer you want to poke at — the extractor, the tree-sitter pass, the JOIN, the tunnel, any of it."

**[If asked where you are on the checkpoint list, be honest. The phasing is the story, not the completion percentage.]**

---

## Questions interviewers will probably ask

**"Why not just use an LLM for the extraction? It would be more flexible."**
Three reasons. (1) **Determinism.** The core product promise is that the answer is reproducible — the same release note should always extract to the same `api_changes`. An LLM breaks that by construction. (2) **No API dependency.** The demo path doesn't wait on a third-party rate limit or bill. (3) **Inspectability.** Every row in `api_changes` has a source URL and was produced by code I can show you. "The LLM said so" isn't a debugging story — "the adapter matched the `## Breaking Changes` heading and extracted the backtick-quoted symbol" is. For release notes from projects I haven't written an adapter for, the generic tree-sitter-markdown pass handles the common conventions; for everything else, the FTS fallback is still better than nothing.

**"How robust is this across random repos?"**
Honest answer: scoped to TypeScript/JavaScript + npm, it's good enough for the common case. The pipeline is real — you can paste any TS repo and it will parse and produce a report. But the *quality* of the report depends on two things: (1) whether I've written a per-project adapter for the dep you picked, and (2) whether the repo uses symbols in the shapes tree-sitter can match statically (direct imports and calls, not dynamic `require()` or highly-abstracted wrappers). The golden demo path (Next 14.2.3 → 15.0.0 on t3-app) is hand-verified; I can show you `docs/extractor-golden.md` which is the fixture I'm testing against. Everything else is best-effort and I'd say so on a production landing page.

**"What about full TypeScript type resolution?"**
Out of scope for Phase 1. I match on symbol name + import path, not resolved types. Which means I get false positives when two deps both export the same symbol name, and false negatives on re-export chains. It's a conscious trade: the alternative is essentially running `tsc` over every ingested repo, which is slow, memory-heavy, and a completely different project. I documented the limitation in the README and the FTS fallback catches most of what structured analysis misses.

**"Why tree-sitter over an AST from ts-morph or the TypeScript compiler API?"**
Three things. (1) **Speed** — tree-sitter is an order of magnitude faster on large codebases and parses even broken code. (2) **Language agnosticism** — the roadmap adds Rust first, then Python, and eventually hybrid repos; tree-sitter gives me the same core parsing model across all of them. (3) **Simpler deps** — the Go bindings are self-contained C, no Node runtime required on the server. The trade is I lose type information, which I've already said I'm fine with.

**"Why Go for the backend?"**
Small static binaries on an ARM VM, excellent `net/http` stdlib, `chi` for routing, tree-sitter has first-class Go bindings, `testcontainers-go` gives me real Postgres in CI. The poller, extractor, and API all share one codebase. TypeScript on the backend would have worked; Go was faster for me here and composes better with tree-sitter's C bindings.

**"Why keep K3s in the committed plan instead of punting it?"**
Two reasons. **One:** the final free-tier shape matters to the story. I didn't want to claim "this is the architecture" and then quietly demo something else. **Two:** K3s is buying concrete things here: multi-replica `cloudflared` failover, the StatefulSet + PV story for Postgres, and a real rollout target for the backend. I still land it in stages — single VM first, K3s second — so the migration has a rollback path.

**"Walk me through the tunnel + Access story."**
`cloudflared` dials out from the origin to Cloudflare — there's no inbound port on the cluster, no public IP advertised, no TLS cert to rotate. The Pages Functions BFF carries `CF-Access-Client-Id` and `CF-Access-Client-Secret` on every proxied request, and Cloudflare Access sits in front of the origin hostname. The origin can optionally validate the `Cf-Access-Jwt-Assertion` header against Cloudflare's JWKS as defense-in-depth, so even if someone pointed their own tunnel at the same backend they couldn't forge a signed Access token.

**"Why both the BFF and Access? Isn't that double auth?"**
Different jobs. Access authenticates callers ("this request came from my BFF or a logged-in human, not a random bot"). The BFF does things Access can't: request validation, body-size limits on the repo-ingest path (reject >2 MB), search-result caching with `Cache-Control: public, max-age=60`, header rewriting. The BFF is also where I budget the Workers Free plan — 100k requests/day, 10ms CPU per invocation — so I keep it lightweight and do the heavy work on the origin.

**"How do you handle rollback?"**
Three layers. **Application rollback** is `kubectl rollout undo` — the CD pipeline verifies readiness probes before marking a rollout successful. **Platform rollback** is coarser: before the K3s cutover I tag the single-VM state, so if the migration goes sideways I can `git checkout` that tag and `docker-compose up` and be back to the pre-cutover demo state. **Data rollback** is the backup/restore drill — `docs/restore-drill.md` has the output from the last time I did it.

**"How would you scale this to 10,000 users?"**
At 10k users the shape of the product is different — shared workspaces, team auth, quotas, probably a queue in front of the repo-ingest path instead of inline cloning. I'd rewrite the data model before I rewrote the infrastructure. The current architecture handles probably 100 concurrent users fine as-is; the bottleneck isn't K3s, it's the repo-ingest path doing synchronous work on the API thread. The fix is a background worker pool and a "your report is ready" polling endpoint, not more nodes.

**"What's the first thing you'd build next?"**
Three things, in order. **(1) Adapter coverage.** The starter set is Next/React/Stripe/Vite/Tailwind CSS — five adapters. Adding the top 20 npm packages by usage would massively raise the "try your own repo" hit rate. Each adapter is ~50 lines of Go and a fixture file. **(2) Rust, then Python.** Rust is the cleaner second language; Python is messier but makes the strongest full-stack story. Both fit the same schema once I add language/ecosystem columns. **(3) Async workflow.** Repo ingest should become a job with progress states and saved reports before I try to make this team-ready. The roadmap is in `docs/roadmap.md`.

**"What would you do differently?"**
I spent too long on the architecture research report before writing a line of product code, and my first product framing was too generic ("a search engine for release notes") — I almost shipped a CRUD-plus-FTS project that wouldn't have stood out. I pivoted to code-aware impact analysis only after stepping back and asking "what does this do that didn't exist 12 months ago." That question should have been the first one.

---

## Things to NOT say

- ❌ "I also used an LLM to..." — no you didn't, and the determinism story is a feature not a limitation
- ❌ "I ran out of time to..." — say "I deferred X to Phase 2/3 because..."
- ❌ Walk through the code file-by-file unless asked
- ❌ Apologize for anything
- ❌ "It's kind of like [$bigger_product]" — you're pitching the wedge, not the category
