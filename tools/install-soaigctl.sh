#!/bin/sh
# Installs the soaigctl that makes the packages, in the folder given.
set -eu

version=0.5.0
sha256=30206fb8f1e806b372ca90609120adf0f9e059d7942c83aba37c57c91ae5ac62

curl -fsSL -o "$1/soaigctl" "https://github.com/soaig-org/soaig-core/releases/download/v$version/soaigctl-linux-amd64"
echo "$sha256  $1/soaigctl" | sha256sum --check --quiet
chmod +x "$1/soaigctl"
