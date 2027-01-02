#!/bin/sh
# build.sh : builds the board of this checkout for the page, as site/board/board.wasm.gz,
# and writes the licenses of what the site includes to site/licenses.txt.
#
# It is the real internal/board. An overlay, which go build alone sees, adds board.go.txt to it to
# drive it without a terminal, and takes out what a browser has no equal for: file locks,
# hangups, changes of size, the process groups of commands, which nothing on the page runs, and
# that a file without a name is not there, which Go calls an invalid argument in a browser. It also
# takes out the order of letters with accents, which no made-up category has: its tables are a sixth
# of what a visitor would download.
set -eu
cd "$(dirname "$0")/../.."
# The folder is made where TMPDIR says, which mktemp follows on a Mac only when it is told the place.
dir=${TMPDIR:-/tmp}
tmp=$(mktemp -d "${dir%/}/tmp.XXXXXXXX")
trap 'command -v trash >/dev/null && trash "$tmp" || echo "left behind: $tmp" >&2' EXIT
sed 's/syscall\.Flock(/flock(/; s/syscall\.LOCK_/lock/g' internal/lock/lock.go >"$tmp/lock.go"
printf 'package lock\n\nconst lockEX, lockNB, lockUN = 1, 2, 4\n\nfunc flock(int, int) error { return nil }\n' >"$tmp/flock.go"
for file in amp/amp codex/codex claude/limits; do
	sed -E 's/SysProcAttr\{Set[a-z]+: true\}/SysProcAttr{}/' "internal/integrations/agents/$file.go" >"$tmp/$(basename "$file").go"
done
sed 's/path := last\.path$/path := cmp.Or(last.path, "none")/' internal/integrations/agents/claude/activity.go >"$tmp/activity.go"
grep -q 'cmp.Or(last.path, "none")' "$tmp/activity.go" || { echo "build.sh: internal/integrations/agents/claude/activity.go has no line 'path := last.path' to replace" >&2; exit 1; }
sed '/"golang.org\/x\/text\/collate"$/d; /"golang.org\/x\/text\/language"$/d; s/collate\.New(language\.Und)/byBytes{}/' internal/project/project.go >"$tmp/project.go"
grep -q 'byBytes{}' "$tmp/project.go" || { echo "build.sh: internal/project/project.go has no 'collate.New(language.Und)' to replace" >&2; exit 1; }
printf '\ntype byBytes struct{}\n\nfunc (byBytes) CompareString(a, b string) int { return strings.Compare(a, b) }\n' >>"$tmp/project.go"
sed -E 's/syscall\.SIG(HUP|WINCH)/syscall.SIGTERM/' internal/board/board.go >"$tmp/board.go"
cat >"$tmp/overlay.json" <<JSON
{"Replace": {
  "$PWD/internal/lock/lock.go": "$tmp/lock.go",
  "$PWD/internal/lock/flock_js.go": "$tmp/flock.go",
  "$PWD/internal/integrations/agents/amp/amp.go": "$tmp/amp.go",
  "$PWD/internal/integrations/agents/codex/codex.go": "$tmp/codex.go",
  "$PWD/internal/integrations/agents/claude/limits.go": "$tmp/limits.go",
  "$PWD/internal/integrations/agents/claude/activity.go": "$tmp/activity.go",
  "$PWD/internal/project/project.go": "$tmp/project.go",
  "$PWD/internal/board/board.go": "$tmp/board.go",
  "$PWD/internal/board/play_js.go": "$PWD/site/play/board.go.txt"
}}
JSON
# Without the commit in it, the program is the same bytes for the same code: a rebuild that git shows
# as a change says that the one on the page was older than the code.
GOOS=js GOARCH=wasm go build -buildvcs=false -trimpath -ldflags='-s -w' -overlay "$tmp/overlay.json" -o "$tmp/board.wasm" ./site/play
gzip -9 -n -c "$tmp/board.wasm" >"$tmp/board.wasm.gz"
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$tmp/wasm_exec.js"
chmod 644 "$tmp/wasm_exec.js"
GOFLAGS="-overlay=$tmp/overlay.json" sh scripts/notices.sh "$tmp/licenses.txt" ./site/play js/wasm
{ printf '\n==== The icon of the ntfy app: LICENSE ====\n\n'; cat site/play/ntfy-LICENSE; } >>"$tmp/licenses.txt"
# The site gets the files once all are made, each whole, so that a build that stops leaves it as it was.
mkdir -p site/board
mv -f "$tmp/board.wasm.gz" "$tmp/wasm_exec.js" site/board/
mv -f "$tmp/licenses.txt" site/licenses.txt
ls -l "$tmp/board.wasm" site/board/board.wasm.gz
