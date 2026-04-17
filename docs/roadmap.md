# Roadmap — After The Committed 17-Day Plan

This document is the future-facing companion to [`implementation_plan_mvp.md`](../implementation_plan_mvp.md).

The commitment stays the same:

- **Committed delivery**: Phase 1 + Phase 2, 17 working days total
- **Golden demo**: Next 14.2.3 → 15.0.0 on `t3-oss/create-t3-app`
- **Current hot path**: deterministic only, no LLM

Everything below is intentionally outside that commitment.

## Design principles

1. **No LLM on the hot path.** Release extraction, repo ingest, impact matching, and fallback search stay deterministic and inspectable.
2. **Additive schema, not redesign.** Multi-language support should land as additive columns and walkers, not a second system.
3. **Broaden only after the wedge is proven.** The first job is to make one unforgettable demo work. Breadth comes after that.
4. **Evidence before automation.** Any future summary, remediation, or PR assistant layer must sit on top of deterministic evidence.
5. **Reuse good parser architecture.** For multi-language code extraction, prefer a config-driven tree-sitter dispatch/walker shape over one bespoke subsystem per language. Graphify is useful prior art for that implementation style even though the product and data model here are different.

## Phase 3 — Multi-language and hybrid repos

Goal: expand the same product to real mixed-stack repos without changing the core query model.

- Add `language` to `code_symbols` and `ecosystem` to `repo_deps`.
- Walk all supported manifest files in a repo, not just `package.json`, so hybrid repos work naturally.
- Ship **Rust first**: `Cargo.toml`, tree-sitter-rust, 5 starter adapters, and ecosystem badges in the UI.
- Ship **Python second**: `pyproject.toml` plus `requirements.txt`, tree-sitter-python, 5 starter adapters, and the same report shape.
- Keep the impact query unified across languages and ecosystems.

Why this order:

- Rust is the cleaner second language operationally.
- Python is the more valuable full-stack story, but messier around manifests and release-note conventions.
- Hybrid repos are mostly an infra/schema increment once the individual languages exist.

## Phase 4 — Breadth and workflow

Goal: raise the hit rate when someone pastes a random repo, without changing the wedge.

- Expand adapter coverage from the starter 5 to the top ~20 npm packages by usage.
- Add the first 5 Rust adapters and first 5 Python adapters.
- Move repo ingest and analysis onto async jobs with progress states instead of synchronous request work.
- Save report history per repo so repeated upgrade checks are cheap and comparable.
- Add lightweight source management and job views in the UI.

## Phase 5 — Confidence and remediation surfaces

Goal: make the output more decision-ready for real teams.

- Add confidence scoring based on import-path strength, aliasing, and adapter certainty.
- Add better handling for re-exports, aliases, and common wrapper patterns.
- Add per-file effort heuristics and grouped migration suggestions.
- Link compatible codemods, official migration guides, and likely fix paths from each impact row.
- Optionally add a cold-path summary/explainer layer that only summarizes existing evidence and never invents impacts.

## Phase 6 — Team productization

Goal: turn the solo demo into something a team would actually keep running.

- Shared workspaces, saved repos, and auth/policy boundaries.
- CI and PR integration: comment on upgrade PRs with impacted files and evidence links.
- Scheduled dependency re-checks and upgrade watchlists.
- Org-level dashboards for "what breaks if we take this upgrade?" across many repos.
- Quotas, background workers, and queue-based ingest so throughput scales cleanly.

## Demo roadmap

The committed demo stays the same because it is the safest and most polished:

- **Committed**: Next 14.2.3 → 15.0.0 on `t3-oss/create-t3-app`

Future demo candidates after the core is working:

- **Rust + TS hybrid**: a Tauri app showing one report across both ecosystems
- **Python + TS hybrid**: a Django + React repo showing backend and frontend upgrade impact in one view

Those are stretch demos, not hidden scope inside the current plan.

## Explicit non-goals for now

- No autonomous fix generation on the core path
- No LLM-based release extraction
- No "AI safety score" that replaces source evidence
- No rewrite of the storage/query model just to add languages
