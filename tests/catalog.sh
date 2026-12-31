#!/bin/sh
# Publishes a plugin from a repository of its own with a throwaway key, then tries
# what catalog.py must refuse. Needs uv, openssl, docker, jq and soaigctl.
set -eu
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

openssl genpkey -algorithm ed25519 -out "$work/key.pem"
openssl pkey -in "$work/key.pem" -pubout -out "$work/key.pub"

drawing='<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M4 12h16"/></svg>'
plugin() { # VERSION: commits it, and prints the commit
  mkdir -p "$work/source/plugin"
  printf 'name: hello\nversion: %s\nauthor: Someone\nsummary: Greets.\ndescription: Greets at length.\nissues: %s\ncategory: traffic\nsoaig: ">=0.6.0"\n' \
    "$1" "${issues:-https://example.com/issues}" > "$work/source/plugin/plugin.yaml"
  echo "${logo:-$drawing}" > "$work/source/plugin/logo.svg"
  echo '{}' > "$work/source/plugin/schema.json"
  printf 'FROM scratch AS package\nCOPY plugin /\nCOPY program parts.cdx.json /bin/\n' > "$work/source/Dockerfile"
  echo 'a program' > "$work/source/program"
  chmod +x "$work/source/program"
  echo '{"bomFormat": "CycloneDX", "specVersion": "1.6", "components": [{"type": "library", "name": "part", "version": "1.2.3"}]}' \
    > "$work/source/parts.cdx.json"
  git -C "$work/source" add .
  git -C "$work/source" -c user.name=test -c user.email=test@example.com -c commit.gpgsign=false commit --quiet --message "$1"
  git -C "$work/source" rev-parse HEAD
}

list() { # VERSION COMMIT...
  printf 'plugins:\n  - name: hello\n    repository: %s\n    path: plugin\n    license: MIT\n    versions:\n' "$work/source"
  while [ $# -gt 0 ]; do
    printf '      - version: %s\n        commit: "%s"\n' "$1" "$2"
    shift 2
  done
}

build() {
  rm -rf "$work/new"
  tools/catalog.py build --compiled "$work/compiled" --owner "${owner:-}" --key "$work/key.pem" --plugins "$work/plugins.yaml" --catalog "$work/marketplace.json" --output "$work/new"
}

sbom() { # VERSION PLATFORM FILTER: what the filter of jq must find in the SBOM of a package
  release="$work/new/hello-$1/hello-$1-$2"
  tar -xOzf "$release.tar.gz" hello/sbom.spdx.json | cmp - "$release.spdx.json" ||
    { echo "FAILED: the package of $1 for $2 does not have the SBOM to download" >&2; exit 1; }
  jq -e "$3" "$release.spdx.json" > /dev/null || { echo "FAILED: the SBOM of $1 for $2 lacks $3" >&2; exit 1; }
}

refuses() { # TEXT COMMAND...
  text=$1
  shift
  if output=$("$@" 2>&1); then
    echo "FAILED: accepted instead of: $text" >&2
    exit 1
  fi
  case "$output" in
    *"$text"*) echo "ok: refused, $text" ;;
    *) echo "FAILED: '$output' instead of '$text'" >&2; exit 1 ;;
  esac
}

verify() {
  tools/catalog.py verify --key "$work/key.pub" --catalog "$1"
}

git init --quiet "$work/source"
first=$(plugin 0.1.0)
second=$(plugin 0.2.0)
cp tests/empty.json "$work/marketplace.json"

echo "plugins: []" > "$work/plugins.yaml"
build
[ "$(ls "$work/new")" = marketplace.json ] || { echo "FAILED: an empty list makes packages" >&2; exit 1; }
echo "ok: an empty list has no package"

list 0.1.0 "$first" > "$work/plugins.yaml"
build
# The packages are not on GitHub: verify reads them where build wrote them.
sed "s#https://github.com/soaig-org/soaig-marketplace/releases/download#file://$work/new#" "$work/new/marketplace.json" > "$work/local.json"
verify "$work/local.json"
for text in '"description": "Greets at length."' '"issues": "https://example.com/issues"' '"logo": "<svg '; do
  grep -qF "$text" "$work/new/marketplace.json" || { echo "FAILED: the catalog lacks $text" >&2; exit 1; }
done
echo "ok: the catalog presents the plugin"
sbom 0.1.0 any '.packages | length == 1 and .[0].versionInfo == "0.1.0" and .[0].licenseDeclared == "MIT"'
cp "$work/new/marketplace.json" "$work/again.json"
build
cmp "$work/again.json" "$work/new/marketplace.json" || { echo "FAILED: the same commit gives another package" >&2; exit 1; }
echo "ok: a package has its SBOM, and is always the same"
sed 's/"name": "hello"/"name": "other"/' "$work/local.json" > "$work/renamed.json"
refuses "the signature is not valid" verify "$work/renamed.json"
sed 's/"size": /"size": 1/' "$work/local.json" > "$work/resized.json"
refuses "not the one of the catalog" verify "$work/resized.json"
cp "$work/new/marketplace.json" "$work/marketplace.json"

list 0.2.0 "$second" 0.1.0 "$first" > "$work/plugins.yaml"
build
[ "$(ls "$work/new")" = "hello-0.2.0
marketplace.json" ] || { echo "FAILED: a published version is built again" >&2; exit 1; }
echo "ok: only the new version is built"

# The plugin moves to another repository, and its versions stay where they are.
git clone --quiet "$work/source" "$work/moved"
moved_from() { # REPOSITORY of the versions
  list 0.2.0 "$second" 0.1.0 "$first" | sed -e "s#repository: .*#repository: $work/moved#" -e "s#^        commit: .*#&\n        repository: $1#"
}
rm -r "$work/moved/plugin"
moved_from "$work/source" > "$work/plugins.yaml"
build
[ "$(grep -c "\"repository\": \"$work/source\"" "$work/new/marketplace.json")" = 2 ] ||
  { echo "FAILED: the versions do not say where their commit is" >&2; exit 1; }
owner=$work/moved
refuses "this key does not sign the plugins of others: hello" build
owner=
echo "ok: a version names the repository that it was built from"

with_program() {
  list "$@" | sed 's/^    path: plugin$/&\n    build: { file: Dockerfile, target: package }/'
}
compile() {
  tools/catalog.py compile --platform "$1" --plugins "$work/plugins.yaml" --catalog "$work/marketplace.json" --output "$work/compiled" 2> "$work/compile.log" ||
    { cat "$work/compile.log" >&2; exit 1; }
}
with_program 0.2.0 "$second" 0.1.0 "$first" > "$work/plugins.yaml"
compile linux/amd64
refuses "hello-0.2.0: not compiled for linux/arm64" build
compile linux/arm64
[ "$(ls "$work/compiled")" = "hello-0.2.0-linux-amd64.tar
hello-0.2.0-linux-arm64.tar" ] || { echo "FAILED: a published version is compiled again" >&2; exit 1; }
build
for platform in amd64 arm64; do
  tar -tvzf "$work/new/hello-0.2.0/hello-0.2.0-linux-$platform.tar.gz" | grep -q '^-rwxr-xr-x.* hello/bin/program$' ||
    { echo "FAILED: the package for $platform has no program" >&2; exit 1; }
done
echo "ok: a plugin with a program has a package for each platform"
for platform in amd64 arm64; do
  sbom 0.2.0 "linux-$platform" 'any(.packages[]; .name == "part" and .versionInfo == "1.2.3")'
  # Each relationship is between two parts that the SBOM has.
  sbom 0.2.0 "linux-$platform" '[.relationships[].relatedSpdxElement] - [.packages[].SPDXID] == []'
done
echo "ok: its SBOM has what the build put in the package"
with_program 0.3.0 "$second" 0.1.0 "$first" > "$work/plugins.yaml"
refuses "plugin.yaml has the version 0.2.0" build

owner=https://github.com/soaig-org/
refuses "this key does not sign the plugins of others: hello" build
owner=

list 0.2.0 "$second" > "$work/plugins.yaml"
refuses "a published version never leaves the list" build
list 0.1.0 "$second" > "$work/plugins.yaml"
refuses "a published version never changes" build
list 0.3.0 "$second" 0.1.0 "$first" > "$work/plugins.yaml"
refuses "plugin.yaml has the version 0.2.0" build
echo "plugins: []" > "$work/plugins.yaml"
refuses "a published plugin never leaves the list" build
list 0.1.0 "$first" > "$work/plugins.yaml"
list 0.1.0 "$first" | sed 1d >> "$work/plugins.yaml"
refuses "listed twice: hello" build

presents() { # TEXT: what the version of the last commit is refused for
  list 0.4.0 "$(git -C "$work/source" rev-parse HEAD)" 0.1.0 "$first" > "$work/plugins.yaml"
  refuses "$1" build
}
issues=javascript:alert plugin 0.4.0 > /dev/null
presents "issues of plugin.yaml must start with https://"
logo='<html/>' plugin 0.4.0 > /dev/null
presents "logo.svg is not an SVG image"
logo='not XML' plugin 0.4.0 > /dev/null
presents "logo.svg is not an SVG image"
logo=$(printf '%017000d' 0) plugin 0.4.0 > /dev/null
presents "logo.svg is larger than 16 KiB"
git -C "$work/source" rm --quiet plugin/logo.svg
git -C "$work/source" -c user.name=test -c user.email=test@example.com -c commit.gpgsign=false commit --quiet --message "no logo"
presents "no logo.svg"
