#!/bin/sh
# build.sh : builds the board of this checkout for the page, as site/board/board.wasm.gz,
# and writes the licenses of what the site includes to site/licenses.txt.
#
# It is the real internal/board. An overlay, which go build alone sees, adds board.go.txt to it to
# drive it without a terminal, and takes out what a browser has no equal for: file locks,
# hangups, changes of size, the process groups of commands, which nothing on the page runs, and
# that a file without a name is not there, which Go calls an invalid argument in a browser.
set -eu
cd "$(dirname "$0")/../.."
tmp=$(mktemp -d)
trap '! command -v trash >/dev/null || trash "$tmp"' EXIT
sed 's/syscall\.Flock(/flock(/; s/syscall\.LOCK_/lock/g' internal/lock/lock.go >"$tmp/lock.go"
printf 'package lock\n\nconst lockEX, lockNB = 1, 2\n\nfunc flock(int, int) error { return nil }\n' >"$tmp/flock.go"
for file in amp/amp codex/codex claude/limits; do
	sed -E 's/SysProcAttr\{Set[a-z]+: true\}/SysProcAttr{}/' "internal/integrations/agents/$file.go" >"$tmp/$(basename "$file").go"
done
sed 's/path := last\.path$/path := cmp.Or(last.path, "none")/' internal/integrations/agents/claude/activity.go >"$tmp/activity.go"
grep -q 'cmp.Or(last.path, "none")' "$tmp/activity.go"
sed -E 's/syscall\.SIG(HUP|WINCH)/syscall.SIGTERM/' internal/board/board.go >"$tmp/board.go"
cat >"$tmp/overlay.json" <<JSON
{"Replace": {
  "$PWD/internal/lock/lock.go": "$tmp/lock.go",
  "$PWD/internal/lock/flock_js.go": "$tmp/flock.go",
  "$PWD/internal/integrations/agents/amp/amp.go": "$tmp/amp.go",
  "$PWD/internal/integrations/agents/codex/codex.go": "$tmp/codex.go",
  "$PWD/internal/integrations/agents/claude/limits.go": "$tmp/limits.go",
  "$PWD/internal/integrations/agents/claude/activity.go": "$tmp/activity.go",
  "$PWD/internal/board/board.go": "$tmp/board.go",
  "$PWD/internal/board/play_js.go": "$PWD/site/play/board.go.txt"
}}
JSON
GOOS=js GOARCH=wasm go build -trimpath -ldflags='-s -w' -overlay "$tmp/overlay.json" -o "$tmp/board.wasm" ./site/play
mkdir -p site/board
gzip -9 -n -c "$tmp/board.wasm" >site/board/board.wasm.gz
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" site/board/wasm_exec.js
chmod 644 site/board/wasm_exec.js
GOFLAGS="-overlay=$tmp/overlay.json" sh scripts/notices.sh site/licenses.txt ./site/play js/wasm
{ printf '\n==== The icon of the ntfy app: LICENSE ====\n\n'; cat site/play/ntfy-LICENSE; } >>site/licenses.txt
ls -l "$tmp/board.wasm" site/board/board.wasm.gz
