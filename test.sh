#!/bin/sh
# Checks the two catalogs, then their schemas: they must accept the files of
# tests/accepted and refuse the ones of tests/refused.
set -eu
cd "$(dirname "$0")"

# People write YAML, the publication writes JSON: each has its schema.
valid() {
  case "$1" in
    *.yaml) schema=plugins.schema.json ;;
    *) schema=marketplace.schema.json ;;
  esac
  uvx --quiet check-jsonschema@0.40.0 --schemafile "$schema" "$1"
}

valid plugins.yaml
valid marketplace.json
for catalog in tests/accepted/*; do
  valid "$catalog" > /dev/null || { echo "FAILED: $catalog is refused" >&2; exit 1; }
done
for catalog in tests/refused/*; do
  if valid "$catalog" > /dev/null; then
    echo "FAILED: $catalog is accepted" >&2
    exit 1
  fi
  echo "ok: $catalog is refused"
done
