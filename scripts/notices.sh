#!/bin/sh
# notices.sh [OUT PACKAGE TARGET] : writes the licenses of Go and of every module compiled into rex-proj
# to THIRD_PARTY_NOTICES.txt. The website gives a file, a package and a target of its own.
# Fails when one of them has no license file, so that no release goes out without its notice.
set -eu
cd "$(dirname "$0")/.."
out=${1:-THIRD_PARTY_NOTICES.txt} package=${2:-./cmd/proj}

# add NAME FILE... appends the files that have text, and fails when none does.
add() {
  name=$1 found=
  shift
  for file; do
    [ -f "$file" ] && [ -s "$file" ] || continue
    found=1
    printf '\n==== %s: %s ====\n\n' "$name" "$(basename "$file")" >>"$out"
    cat "$file" >>"$out"
  done
  [ -n "$found" ] || { echo "notices: no license file for $name" >&2; exit 1; }
}

# Each processor of .goreleaser.yaml can compile in different modules.
modules=$(
  for target in ${3:-darwin/amd64 darwin/arm64}; do
    GOOS=${target%/*} GOARCH=${target#*/} CGO_ENABLED=0 go list -deps \
      -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}|{{.Dir}}{{end}}{{end}}' "$package" || exit 1
  done
)
modules=$(printf '%s\n' "$modules" | sort -u)

echo "rex-proj includes the software below, each part under its own license." >"$out"

# Homebrew keeps Go's license one folder above GOROOT.
license=$(go env GOROOT)/LICENSE
[ -f "$license" ] || license=$(go env GOROOT)/../LICENSE
add "Go $(go env GOVERSION)" "$license"

# Parts of asks.go and recap.go beside it follow rex-wip.
add rex-wip internal/integrations/agents/claude/LICENSE.rex-wip

while IFS='|' read -r name dir; do
  add "$name" "$dir"/LICEN[CS]E* "$dir"/COPYING* "$dir"/NOTICE* "$dir"/PATENTS*
done <<END
$modules
END
