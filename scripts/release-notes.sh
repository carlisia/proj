#!/bin/sh
# Prints the section of CHANGELOG.md for a version, such as v0.2.0, without its heading.
# A pre-release, such as v0.2.0-rc.1, gets the Unreleased section. Fails when there is no text.
set -eu
[ $# -eq 1 ] || { echo "usage: $0 VERSION" >&2; exit 64; }
cd "$(dirname "$0")/.."
case $1 in
  *-*) section=Unreleased ;;
  *) section=$1 ;;
esac
notes=$(awk -v section="$section" '/^## / { on = ($2 == section); next } on' CHANGELOG.md)
[ -n "$notes" ] || { echo "release-notes: nothing under \"## $section\" in CHANGELOG.md" >&2; exit 1; }
# The command substitution dropped the blank lines at the end; sed drops those at the start.
printf '%s\n' "$notes" | sed '/./,$!d'
