#!/bin/sh
# Writes THIRD_PARTY_NOTICES.txt: the licenses of Go and of every module compiled into proj.
# Fails when one of them has no license file, so that no release goes out without its notice.
set -eu
cd "$(dirname "$0")/.."
out=THIRD_PARTY_NOTICES.txt

# add NAME FILE... appends the files that exist, and fails when none does.
add() {
  name=$1 found=
  shift
  for file; do
    [ -f "$file" ] || continue
    found=1
    printf '\n==== %s: %s ====\n\n' "$name" "$(basename "$file")" >>"$out"
    cat "$file" >>"$out"
  done
  [ -n "$found" ] || { echo "notices: no license file for $name" >&2; exit 1; }
}

# The two systems compile in different modules.
modules=$(
  for os in darwin linux; do
    GOOS=$os CGO_ENABLED=0 go list -deps \
      -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}|{{.Dir}}{{end}}{{end}}' ./cmd/proj || exit 1
  done
)
modules=$(printf '%s\n' "$modules" | sort -u)

echo "proj includes the software below, each part under its own license." >"$out"

# Homebrew keeps Go's license one folder above GOROOT.
license=$(go env GOROOT)/LICENSE
[ -f "$license" ] || license=$(go env GOROOT)/../LICENSE
add "Go $(go env GOVERSION)" "$license"

while IFS='|' read -r name dir; do
  add "$name" "$dir"/LICEN[CS]E* "$dir"/COPYING* "$dir"/NOTICE* "$dir"/PATENTS*
done <<END
$modules
END
