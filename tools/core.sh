#!/bin/sh
# Copies soaig-core in .core, at the commit on which the plugins are tested. To follow a
# new version of Soaig, change the commit and run tests/plugins.sh.
set -eu
commit=f1afc6031f834b6b3070eec22b21e4b89554ee8a
cd "$(dirname "$0")/.."

[ -d .core/.git ] || git init --quiet .core
if [ "$(git -C .core rev-parse --quiet --verify HEAD || true)" != "$commit" ]; then
  git -C .core fetch --quiet --depth=1 https://github.com/soaig-org/soaig-core "$commit"
  git -C .core checkout --quiet --force FETCH_HEAD
fi
