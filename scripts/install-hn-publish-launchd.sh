#!/bin/sh

set -eu

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
LABEL="io.upgradescope.hn-watcher.publish"
PLIST_PATH="$HOME/Library/LaunchAgents/$LABEL.plist"
LOG_DIR="$HOME/Library/Logs"
STDOUT_PATH="$LOG_DIR/hn-watchers-publish.log"
STDERR_PATH="$LOG_DIR/hn-watchers-publish.error.log"
UID_VALUE="$(id -u)"

mkdir -p "$HOME/Library/LaunchAgents" "$LOG_DIR"
chmod +x "$ROOT_DIR/scripts/run-hn-publish-service.sh" "$ROOT_DIR/scripts/publish-hn-watchers.sh"

cat > "$PLIST_PATH" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>$LABEL</string>

  <key>ProgramArguments</key>
  <array>
    <string>$ROOT_DIR/scripts/run-hn-publish-service.sh</string>
  </array>

  <key>WorkingDirectory</key>
  <string>$ROOT_DIR</string>

  <key>EnvironmentVariables</key>
  <dict>
    <key>HOME</key>
    <string>$HOME</string>
    <key>PATH</key>
    <string>/opt/homebrew/bin:/opt/homebrew/sbin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin</string>
    <key>HN_PUBLISH_GIT_REMOTE</key>
    <string>github</string>
    <key>HN_PUBLISH_GIT_BRANCH</key>
    <string>main</string>
    <key>HN_PUBLISH_PAGES_PROJECT</key>
    <string>hn-watchers</string>
  </dict>

  <key>StartCalendarInterval</key>
  <array>
    <dict><key>Hour</key><integer>1</integer><key>Minute</key><integer>22</integer></dict>
    <dict><key>Hour</key><integer>5</integer><key>Minute</key><integer>22</integer></dict>
    <dict><key>Hour</key><integer>9</integer><key>Minute</key><integer>22</integer></dict>
    <dict><key>Hour</key><integer>13</integer><key>Minute</key><integer>22</integer></dict>
    <dict><key>Hour</key><integer>17</integer><key>Minute</key><integer>22</integer></dict>
    <dict><key>Hour</key><integer>21</integer><key>Minute</key><integer>22</integer></dict>
  </array>

  <key>StandardOutPath</key>
  <string>$STDOUT_PATH</string>

  <key>StandardErrorPath</key>
  <string>$STDERR_PATH</string>

  <key>ProcessType</key>
  <string>Background</string>

  <key>AbandonProcessGroup</key>
  <true/>
</dict>
</plist>
EOF

launchctl bootout "gui/$UID_VALUE" "$PLIST_PATH" >/dev/null 2>&1 || true
launchctl bootstrap "gui/$UID_VALUE" "$PLIST_PATH"

echo "Installed $LABEL at $PLIST_PATH"
echo "Schedule: 01:22, 05:22, 09:22, 13:22, 17:22, 21:22 local time"
echo "Logs: $STDOUT_PATH and $STDERR_PATH"
