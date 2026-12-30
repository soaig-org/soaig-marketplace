#!/bin/sh
# Packs the folders of /market as catalog.py does, with a key that nobody trusts, and lists
# them in a catalog. Runs in the image of the gateway, which has soaigctl.
set -eu
cd /market

pack() { # FOLDER PLATFORM
  soaigctl plugin pack --key key.pem --output . --url https://example.com --platform "$2" "$1"
}

separator=
printf '{"format": "soaig-marketplace/v1", "plugins": ['
for folder in any/*; do
  name=${folder#any/}
  if [ -d "native/$name" ]; then
    # Another content for the other platform: the control plane finds a package by its hash.
    packages="$(pack "native/$name" linux/amd64), $(pack "other/$name" linux/arm64)"
  else
    packages=$(pack "$folder" any)
  fi
  version=$(sed -n 's/^version: //p' "$folder/plugin.yaml")
  # The version of a development stack comes before the one that a plugin may ask for.
  printf '%s{"name": "%s", "repository": "https://github.com/soaig-org/soaig-marketplace",\n  "versions": [{"version": "%s", "soaig": ">=0.6.0", "packages": [%s]}]}' \
    "$separator" "$name" "$version" "$packages"
  separator=', '
done
printf ']}\n'
