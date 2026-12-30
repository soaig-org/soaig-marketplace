#!/bin/sh
# Tests the code of the plugins on soaig-core, whose commit is in tools/core.sh. Docker is
# the only requirement.
#
#   tests/plugins.sh [lua|waf|mapper|stack]    every part by default
set -eu
cd "$(dirname "$0")/.."

in_image() { # DOCKERFILE CONTEXT [OPTION OF DOCKER RUN...]
  image=$(docker build --quiet --file "$1" "$2")
  shift 2
  docker run --rm "$@" "$image"
}

lua() {
  echo "== Lua: linter and unit tests"
  tools/core.sh
  in_image .core/docker/test.Dockerfile .core --volume "$PWD:/src:ro" --entrypoint tests/lua.sh
}

waf() {
  echo "== Engine of the plugin waf: linter, unit tests and comparison with Coraza"
  in_image plugins/waf/source/test.Dockerfile .
}

mapper() {
  echo "== Engine of the plugin data-mapper: linter and unit tests"
  in_image plugins/data-mapper/source/test.Dockerfile .
}

stack() {
  echo "== The packages, on a running Soaig"
  tools/core.sh
  # shellcheck source=tests/stack.sh
  . tests/stack.sh
}

case ${1:-all} in
  all) lua; waf; mapper; stack ;;
  lua | waf | mapper | stack) "$1" ;;
  *) sed -n '2,5s/^# \{0,1\}//p' "$0" >&2; exit 2 ;;
esac
echo "Tests passed."
