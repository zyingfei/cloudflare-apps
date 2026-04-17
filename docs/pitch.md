# Upgrade Scope — Pitch

> Upgrade-impact analysis for your code. Point it at your repo, pick a dependency, get back the exact lines that will break — before you open the PR.

## The one-liner

**Dependabot tells you a dep _can_ upgrade. Snyk tells you if it's a _security_ risk. Upgrade Scope tells you _which lines of your code_ will break — grouped by file, ranked by effort, with `file:line` precision — before you open the PR.**

## The user

A working TypeScript/JavaScript engineer on a real team with a real codebase and 30–80 moving npm dependencies. They hit "Merge" on a Dependabot PR every few days. They read the release notes "quickly" (meaning: they skim). Every month or two, something gets through and blows up in prod.

## The pain

1. **Release notes are prose, not data.** "Removed the `getServerSideProps` function in favor of the App Router" is fine for a human who reads it carefully. It's useless for a human who has 12 Dependabot PRs queued on a Friday afternoon.
2. **"Is this breaking change in *my* codebase?" is a manual `grep` every time.** Across a 50k-line monorepo with re-exports and wrapper types, `grep getServerSideProps` is the best most engineers can do. It's a joke and everyone knows it.
3. **LLM summarizers hallucinate exactly at the moment it matters most.** "Claude, is this upgrade safe?" gives you a confidently wrong answer that a senior engineer has to double-check anyway.
4. **Codemods exist but they're ecosystem-specific, fix-focused, and opt-in.** Next's codemods apply fixes; they don't tell you what to look at before you run them. OpenRewrite does AST-level transformations but it's a Java-world tool and it's a hammer. Nobody has a clean pre-upgrade *analysis* tool.

## The wedge

> Given your GitHub repo and a target dependency version, return a deterministic list of exact `file:line` locations in your code that reference an API which was removed, renamed, or changed between your current version and the target — with zero LLM calls on the demo path, so the answer is reproducible and inspectable.

Three things make this a real wedge, not a feature idea:

1. **Deterministic extraction, not LLM slop.** Release notes are parsed by tree-sitter-markdown into an AST, then walked by per-project adapters that understand each project's release-note conventions (Next.js, React, Stripe, Vite, Tailwind CSS). Inline-code spans become candidate symbols; section headings become change-type classifiers. No API key, no hallucinations, no non-determinism. You can `cat` the extracted `api_changes` table and verify it by hand.
2. **tree-sitter-typescript on the caller side.** Your repo gets cloned, parsed, and turned into a flat `code_symbols` table of every function call, import, type reference, and JSX component usage. No full type resolution (that's compiler-level and out of scope) — just symbol-level matching, which is good enough for the 90% case that bites you.
3. **The match is a SQL JOIN.** `code_symbols × api_changes ON symbol` with a version range filter. That's the whole impact query. It's fast (<100ms for 10k symbols over 1k api_changes), correct by construction, and explainable to any engineer in 30 seconds.

## Why now

- **tree-sitter is production-grade** for TypeScript/JavaScript in 2026. The grammar is maintained, the Go/Rust bindings are solid, and parsing 10k-LOC projects takes single-digit seconds.
- **GitHub Releases API is free and stable** — every serious npm package publishes release notes there, and most of them have converged on recognizable conventions (`## Breaking Changes`, `BREAKING CHANGE:`, 💥 emoji, etc.) that a structured parser can reliably detect.
- **Dependabot and Renovate won.** Every serious team is drowning in auto-generated upgrade PRs. The problem has shifted from "how do I know an upgrade exists" to "how do I triage a backlog of upgrades without reading 50 release notes." That's the gap.
- **LLM fatigue is real.** A 2026 engineer does not want another "AI assistant" that confidently hallucinates about their codebase. A deterministic analysis tool that says "here are the 12 file:line locations; go look" is the exact opposite energy.

## Who it's NOT for (yet)

- **Python / Rust / hybrid codebases** — TypeScript/JavaScript + npm only in the committed plan. Adding a new language = one new tree-sitter grammar + one new package-manifest parser. That's roadmap work, not hidden MVP scope.
- **Full type-aware resolution** — we match on symbol name + import path, not full TypeScript type resolution. Known limitation, documented in the README, falls back to FTS search over the raw release notes when confidence is low.
- **Teams who want shared workspaces / multi-user** — single-user for the committed plan; team workflows come later on the roadmap.
- **Anyone who wants the tool to *apply* fixes automatically** — Upgrade Scope tells you what will break. Codemods fix what's broken. Different tools, complementary.

## The demo moment

> Engineer pastes `https://github.com/t3-oss/create-t3-app` into Upgrade Scope. The repo gets cloned (shallow, source only), tree-sitter-typescript runs over every `.ts/.tsx`, and ~2,400 symbol references land in the `code_symbols` table in about 8 seconds. Engineer picks `next` from the dependency dropdown, sets target version to `15.0.0`. Three seconds later: **"12 files use `getServerSideProps`, removed in 15.0.0. 3 files use the old App Router cache API, changed in 14.2.0. 8 `router.push` calls — these are fine."** Each file is a clickable link that jumps to the exact line on GitHub. Engineer knows exactly what their Monday looks like, in under 15 seconds, without reading a single release note.

That's the product. The rest of this repo is the machinery to deliver that 15-second experience reliably, and the full-stack + infra story to run it on $0/mo of public cloud.

## Naming

- **Recommended product name:** `Upgrade Scope`
- **Why it fits:** the product tells you the scope of a dependency upgrade in your codebase: which files, which lines, and roughly how much work it creates.
- **What still lags behind:** the local mechanical rename is done, but the GitHub repository slug is still `context-index` until the remote rename succeeds.
- **Recommended public slug/host when you do rename:** `upgrade-scope`
