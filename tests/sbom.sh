#!/bin/sh
# Builds the plugins that have a program, a library or a database as catalog.py does, and
# fails when the SBOM lacks a part of one. Needs jq, and docker with a builder that writes
# attestations.
#
#   tests/sbom.sh
set -eu
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

lists() { # PLUGIN PART...
  plugin=$1
  shift
  docker buildx build --quiet --file docker/packages.Dockerfile --target "package-$plugin" --sbom=true --output "$work/$plugin" .
  jq -r '.predicate.packages[].name' "$work/$plugin/sbom.spdx.json" > "$work/names"
  for part; do
    grep -qFx "$part" "$work/names" || { echo "FAILED: the SBOM of $plugin lacks $part" >&2; exit 1; }
  done
  echo "ok: the SBOM of $plugin has its parts"
}

lists geoip ip-location-db
lists compression zlib-rs brotli-libs zstd-libs
lists data-mapper jaq-core
lists waf zentinel-modsec "OWASP Core Rule Set"
