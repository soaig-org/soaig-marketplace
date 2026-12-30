#!/bin/sh
# Stops when an engine holds a crate whose license is not in licenses/allowed.txt.
set -eu
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

for engine in plugins/*/source; do
  for target in x86_64 aarch64; do
    (cd "$engine" && cargo tree --quiet --locked --edges normal --target "$target-unknown-linux-musl" --prefix none --format '{p} | {l}') || exit 1
  done
done | sed -e 's/ (\*)$//' -e 's/ v[0-9][^|]*|/ |/' | grep -v '^soaig-' | sort -u > "$work/crates"

[ -s "$work/crates" ] || { echo "The list of the crates is empty" >&2; exit 1; }
sed 's/.* | //' "$work/crates" | sort -u | grep -Fxv -f licenses/allowed.txt > "$work/refused" || exit 0
echo "Not in licenses/allowed.txt, see if Soaig can distribute it under Apache 2.0:" >&2
grep -F -f "$work/refused" "$work/crates" >&2
exit 1
