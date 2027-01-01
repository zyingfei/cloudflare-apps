# Contributing

## Scope

- Keep changes narrowly scoped.
- Do not commit secrets, local environment files, or generated watcher output.
- Prefer incremental commits with passing checks.

## Local Setup

1. Install root dependencies with `npm install`.
2. Install frontend dependencies in `apps/upgrade-scope/frontend` and `apps/hn-watcher`.
3. For backend work, use Go `1.24.x` and run commands from `apps/upgrade-scope/backend`.

## Validation

- Upgrade Scope frontend: `npm run build` in `apps/upgrade-scope/frontend`
- HN watcher: `npm run build` in `apps/hn-watcher`
- Backend: `GOCACHE=/tmp/go-build-cache go test ./...` in `apps/upgrade-scope/backend`
- Build locally first. Pull requests start no build on GitHub: CodeQL runs once after a merge to `main`, on its weekly schedule, or by hand.

## Cloudflare and Secrets

- Keep runtime secrets out of git. Use local `.dev.vars` files or dashboard-managed secrets.
- Treat `infra/k8s/cloudflared-quick.yaml` as local-only scratch config, not committed infrastructure.

## Pull Requests

- Describe what changed and why.
- Include the validation commands you ran.
- Flag any follow-up work or known limitations explicitly.
