#!/bin/sh

set -eu

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
APP_DIR="$ROOT_DIR/apps/hn-watcher"
SOURCE_DIR="${HN_WATCHERS_SOURCE_DIR:-$HOME/.codex/automations/hackernews-watchers}"
STATE_DIR="$APP_DIR/.cache"
STATE_FILE="$STATE_DIR/publish-state.sha256"
GIT_REMOTE="${HN_PUBLISH_GIT_REMOTE:-github}"
GIT_BRANCH="${HN_PUBLISH_GIT_BRANCH:-main}"
PAGES_PROJECT="${HN_PUBLISH_PAGES_PROJECT:-hn-watchers}"
PULL_MODE=1
DEPLOY_MODE=1
FORCE_MODE=0

usage() {
  cat <<'EOF'
Usage: publish-hn-watchers.sh [--pull|--no-pull] [--deploy|--skip-deploy] [--force]

Options:
  --pull         Pull latest fullstack repo changes before build (default)
  --no-pull      Skip git pull
  --deploy       Deploy to Cloudflare Pages after build (default)
  --skip-deploy  Build only, do not deploy
  --force        Ignore unchanged source fingerprint and rebuild anyway
EOF
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --pull)
      PULL_MODE=1
      ;;
    --no-pull)
      PULL_MODE=0
      ;;
    --deploy)
      DEPLOY_MODE=1
      ;;
    --skip-deploy)
      DEPLOY_MODE=0
      ;;
    --force)
      FORCE_MODE=1
      ;;
    --help|-h)
      usage
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
  shift
done

if [ ! -d "$SOURCE_DIR" ]; then
  echo "HN watcher source directory not found: $SOURCE_DIR" >&2
  exit 1
fi

mkdir -p "$STATE_DIR"

fingerprint_source() {
  (
    cd "$SOURCE_DIR"
    find daily runs threads -type f -name '*.md' -print0 \
      | sort -z \
      | xargs -0 stat -f '%N:%m:%z'
  ) | shasum -a 256 | awk '{print $1}'
}

SOURCE_FINGERPRINT="$(fingerprint_source)"
PREVIOUS_FINGERPRINT=""
if [ -f "$STATE_FILE" ]; then
  PREVIOUS_FINGERPRINT="$(cat "$STATE_FILE")"
fi

if [ "$FORCE_MODE" -ne 1 ] && [ "$SOURCE_FINGERPRINT" = "$PREVIOUS_FINGERPRINT" ]; then
  echo "No watcher source changes detected. Skipping publish."
  exit 0
fi

if [ "$PULL_MODE" -eq 1 ]; then
  if ! git -C "$ROOT_DIR" diff --quiet --ignore-submodules HEAD --; then
    echo "Repository has local changes. Refusing automatic git pull." >&2
    exit 1
  fi

  if git -C "$ROOT_DIR" remote get-url "$GIT_REMOTE" >/dev/null 2>&1; then
    git -C "$ROOT_DIR" pull --ff-only "$GIT_REMOTE" "$GIT_BRANCH"
  else
    echo "Git remote '$GIT_REMOTE' not found. Skipping pull." >&2
  fi
fi

cd "$APP_DIR"

if [ ! -d node_modules ]; then
  npm install
fi

npm run build

if [ "$DEPLOY_MODE" -eq 1 ]; then
  npx wrangler pages deploy dist --project-name "$PAGES_PROJECT" --commit-dirty=true
fi

printf '%s\n' "$SOURCE_FINGERPRINT" > "$STATE_FILE"
echo "HN watcher publish complete."
