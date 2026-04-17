#!/bin/sh

set -eu

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
CACHE_DIR="$ROOT_DIR/apps/hn-watcher/.cache"
LOCK_DIR="$CACHE_DIR/publish.lock"
USER_HOME="${HOME:-$(eval echo "~$(id -un)")}"
LOG_DIR="$USER_HOME/Library/Logs"
LOG_FILE="$LOG_DIR/hn-watchers-publish.log"

export PATH="/opt/homebrew/bin:/opt/homebrew/sbin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"
export HOME="$USER_HOME"

mkdir -p "$CACHE_DIR" "$LOG_DIR"

timestamp() {
  date '+%Y-%m-%d %H:%M:%S %Z'
}

if ! mkdir "$LOCK_DIR" 2>/dev/null; then
  printf '%s service skip: publish already running\n' "$(timestamp)" >> "$LOG_FILE"
  exit 0
fi

cleanup() {
  rmdir "$LOCK_DIR" 2>/dev/null || true
}

trap cleanup EXIT INT TERM

printf '%s service start\n' "$(timestamp)" >> "$LOG_FILE"
if "$ROOT_DIR/scripts/publish-hn-watchers.sh" >> "$LOG_FILE" 2>&1; then
  printf '%s service success\n' "$(timestamp)" >> "$LOG_FILE"
else
  status=$?
  printf '%s service failure exit=%s\n' "$(timestamp)" "$status" >> "$LOG_FILE"
  exit "$status"
fi
