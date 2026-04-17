# Contributing

## Scope

- Keep changes narrowly scoped.
- Do not commit secrets, local environment files, or generated watcher output.
- Prefer incremental commits with passing checks.

## Local Setup

1. Install root dependencies with `npm install`.
2. Install frontend dependencies in `apps/context-index/frontend` and `apps/hn-watcher`.
3. For backend work, use Go `1.24.x` and run commands from `apps/context-index/backend`.

## Validation

- Context Index frontend: `npm run build` in `apps/context-index/frontend`
- HN watcher: `npm run build` in `apps/hn-watcher`
- Backend: `GOCACHE=/tmp/go-build-cache go test ./...` in `apps/context-index/backend`

## Cloudflare and Secrets

- Keep runtime secrets out of git. Use local `.dev.vars` files or dashboard-managed secrets.
- Treat `infra/k8s/cloudflared-quick.yaml` as local-only scratch config, not committed infrastructure.

## Pull Requests

- Describe what changed and why.
- Include the validation commands you ran.
- Flag any follow-up work or known limitations explicitly.
