#!/bin/sh
# Builds the docs of every version into a new folder: docs/hugo/build.sh [FOLDER [SITE]]
# FOLDER is site/docs when left out, and must not exist. SITE is the address of the page.
#
#   FOLDER         the latest release
#   FOLDER/main    docs/guide as it is in this working tree
#   FOLDER/v0.3    the newest release of v0.3, and so on for each minor version
#
# A release has docs here from its own tag when that has docs/guide. Before the first one does,
# FOLDER has those of main too. Needs Go and the tags of the repository, and no Hugo.
set -eu
cd "$(dirname "$0")/../.."
out=${1:-site/docs} site=${2:-https://rex-proj.grokkingtech.io}
hugo=github.com/gohugoio/hugo@v0.173.0
[ ! -e "$out" ] || { echo "docs/hugo/build.sh: $out is there already: take it away first" >&2; exit 1; }
# Left behind, in the folder that the system empties by itself.
tmp=$(mktemp -d)

# The newest tag of each minor version, newest first, without pre-releases: "v0.3 v0.3.2".
git tag --list 'v*' --sort=-v:refname |
  awk -F. '/^v[0-9]+\.[0-9]+\.[0-9]+$/ && !seen[$1 "." $2]++ { print $1 "." $2, $0 }' >"$tmp/tags"
: >"$tmp/versions"
: >"$tmp/readmes"
while read -r minor tag; do
  if git cat-file -e "$tag:docs/guide/_index.md" 2>/dev/null; then
    mkdir -p "$tmp/guide/$minor"
    git archive -o "$tmp/$minor.tar" "$tag" docs/guide
    tar -xf "$tmp/$minor.tar" -C "$tmp/guide/$minor" --strip-components=2
    echo "$minor" >>"$tmp/versions"
  else
    echo "$minor $tag" >>"$tmp/readmes"
  fi
done <"$tmp/tags"
latest=$(head -n 1 "$tmp/versions")
mkdir -p "$tmp/guide/main"
cp -R docs/guide/. "$tmp/guide/main"

# menu LABEL prints the menu, with LABEL as the name of the one that lists the versions.
menu() {
  n=2
  printf 'menu:\n  main:\n    - {name: Docs, pageRef: /, weight: -1}\n'
  printf '    - {identifier: version, name: "%s", weight: 1}\n' "$1"
  printf '    - {identifier: main, name: main (unreleased), url: "%s/docs/main/", parent: version, weight: 1}\n' "$site"
  while read -r v; do
    if [ "$v" = "$latest" ]; then name="$v (latest)" url=$site/docs/; else name=$v url=$site/docs/$v/; fi
    printf '    - {identifier: "%s", name: "%s", url: "%s", parent: version, weight: %s}\n' "$v" "$name" "$url" "$n"
    n=$((n + 1))
  done <"$tmp/versions"
  while read -r v tag; do
    printf '    - {identifier: "%s", name: "%s (README)", url: "https://github.com/carlisia/rex-proj/tree/%s#readme", parent: version, weight: %s}\n' "$v" "$v" "$tag" "$n"
    n=$((n + 1))
  done <"$tmp/readmes"
  printf '    - {name: Search, weight: 2, params: {type: search}}\n'
  printf '    - {name: Theme, weight: 3, params: {type: theme-toggle}}\n'
  printf '    - {name: GitHub, weight: 4, url: "https://github.com/carlisia/rex-proj", params: {icon: github}}\n'
}

# page VERSION PATH LABEL NOTE builds one version at PATH, such as "main/".
page() {
  work=$tmp/hugo-$(echo "$1-$2" | tr / -)
  cp -R docs/hugo "$work"
  {
    menu "$3"
    printf 'cascade:\n  type: docs\n'
    [ -z "$2" ] || printf '  params:\n    noindex: true\n'
    printf 'params:\n  versions: [/docs/, /docs/main/%s]\n' "$(sed 's|.*|, /docs/&/|' "$tmp/versions" | tr -d '\n')"
    [ -z "$4" ] || printf '  banner:\n    key: "%s"\n    message: "%s"\n' "$1" "$4"
  } >"$work/version.yaml"
  (cd "$work" && go run "$hugo" --quiet --minify --panicOnWarning --config hugo.yaml,version.yaml \
    --baseURL "$site/docs/$2" --contentDir "$tmp/guide/$1" --destination "$tmp/out/$2")
}

[ -z "$latest" ] || page "$latest" "" "$latest (latest)" ""
while read -r v; do
  if [ "$v" = "$latest" ]; then page "$v" "$v/" "$v (latest)" ""; else
    page "$v" "$v/" "$v" "This is $v, an older version. [Read the latest release.]($site/docs/)"
  fi
done <"$tmp/versions"
if [ -n "$latest" ]; then
  page main main/ "main (unreleased)" "This describes changes that are not released yet. [Read the latest release.]($site/docs/)"
else
  note="This describes changes that are not released yet."
  page main "" "main (unreleased)" "$note"
  page main main/ "main (unreleased)" "$note"
fi
mkdir -p "$(dirname "$out")"
mv "$tmp/out" "$out"
