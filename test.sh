#!/bin/sh
# Checks the catalog, then the schema itself: it must accept the catalogs of
# tests/accepted and refuse the ones of tests/refused.
set -eu
cd "$(dirname "$0")"

valid() {
  uvx --quiet check-jsonschema@0.40.0 --schemafile marketplace.schema.json "$1"
}

valid marketplace.json
for catalog in tests/accepted/*.json; do
  valid "$catalog" > /dev/null || { echo "FAILED: $catalog is refused" >&2; exit 1; }
done
for catalog in tests/refused/*.json; do
  if valid "$catalog" > /dev/null; then
    echo "FAILED: $catalog is accepted" >&2
    exit 1
  fi
  echo "ok: $catalog is refused"
done
