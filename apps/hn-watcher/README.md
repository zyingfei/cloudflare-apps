# HN Watchers Publish App

This app publishes the local Hacker News watcher archive at `~/.codex/automations/hackernews-watchers` as an Access-protected static site.

## Local usage

```bash
cd apps/hn-watcher
npm install
npm run dev
```

The sync step reads from:

- `daily/`
- `runs/`
- `threads/`

It does not publish `memory.md`.

Override the source path if needed:

```bash
HN_WATCHERS_SOURCE_DIR=/path/to/archive npm run build
```

## Pages deployment

Set these Pages env vars to enable Access at the edge:

- `CF_ACCESS_TEAM_DOMAIN`
- `CF_ACCESS_AUD`

The build output is `apps/hn-watcher/dist`.

## Automated publish hook

Use the root-level deploy script as the post-run hook from the watcher automation:

```bash
./scripts/publish-hn-watchers.sh
```

Behavior:

- computes a fingerprint of `daily/`, `runs/`, and `threads/`
- skips the publish if nothing changed
- optionally pulls the latest `fullstack` repo with `git pull --ff-only github main`
- rebuilds `apps/hn-watcher`
- deploys `hn-watchers` Pages

Useful flags:

```bash
./scripts/publish-hn-watchers.sh --skip-deploy
./scripts/publish-hn-watchers.sh --no-pull
./scripts/publish-hn-watchers.sh --force
```

## Scheduled service

Install the local macOS `launchd` agent:

```bash
cd <repo-root>
make hn-watcher-agent-install
```

It runs at:

- `01:22`
- `05:22`
- `09:22`
- `13:22`
- `17:22`
- `21:22`

That is 20 minutes after the watcher's effective local cadence, which is currently landing around `01:02, 05:02, 09:02, 13:02, 17:02, 21:02`. The publish pass stays behind the writer and does not poll continuously.

Service behavior:

- no general-purpose loop
- no flood-style polling
- each run still fingerprints watcher markdown metadata before building
- unchanged archives skip immediately
- concurrent runs are locked out

Logs:

- `~/Library/Logs/hn-watchers-publish.log`
- `~/Library/Logs/hn-watchers-publish.error.log`

Uninstall:

```bash
cd <repo-root>
make hn-watcher-agent-uninstall
```

## Sample watcher prompt tail

Append this to the watcher automation prompt:

```text
After you finish writing today's watcher updates:
1. verify that the new or updated files in `daily/`, `runs/`, and `threads/` are complete
2. run `<repo-root>/scripts/publish-hn-watchers.sh`
3. if the publish script reports success, mention that the Pages site was refreshed
4. if the publish script reports "No watcher source changes detected", do not retry
5. if the publish script fails, surface the exact error and stop

Do not edit the publish app code unless explicitly asked. Only update the watcher archive content, then invoke the publish script.
```
