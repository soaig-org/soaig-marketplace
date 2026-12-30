# shellcheck shell=sh
# Starts the development stack of soaig-core, installs every plugin of this repository from
# a folder that plays the marketplace, and runs the tests that each one has in its folder
# spec: the ones in Go, then stack.sh. Sourced by tests/plugins.sh.

export MARKET="$PWD/.core/deploy/dev/market"
export REPOSITORY="$PWD"
stack=$PWD/.core
plugins=$(cd plugins && echo *)

compose() {
  docker compose --env-file "$stack/deploy/dev/.env" -f "$stack/deploy/docker-compose.dev.yml" -f "$stack/deploy/dev/compose.override.yml" "$@"
}

fail() {
  echo "FAILED: $*" >&2
  compose logs --tail 40 gateway control-plane >&2
  exit 1
}

# wait_for ATTEMPTS WHAT COMMAND...: one attempt each second.
wait_for() {
  attempts=$1 what=$2
  shift 2
  until "$@"; do
    attempts=$((attempts - 1))
    [ "$attempts" -gt 0 ] || fail "$what"
    sleep 1
  done
}

soaigctl() {
  compose exec -T -e SOAIG_ADMIN_URL=http://control-plane:8001 -e SOAIG_ADMIN_TOKEN gateway soaigctl "$@"
}

# with_plugin LINE: the example of soaig-core, with one more plugin. No line removes it.
with_plugin() {
  { cat "$stack/examples/orders.yaml"; printf '%s\n' "$@"; } | soaigctl apply - > /dev/null
}

request() {
  compose exec -T gateway wget -qO /dev/null --header 'X-API-Key: demo-key-do-not-use-in-production' http://127.0.0.1:8000/orders/1
}
running() { compose exec -T gateway pgrep -x "$1" > /dev/null; }
stopped() { ! running "$1"; }

# engine PROGRAM PLUGIN CONFIG: the gateway only runs the engine of a plugin that a route
# uses, and starts it again when it breaks.
engine() {
  wait_for 60 "$1 runs without its plugin" stopped "$1"
  with_plugin "  - { name: engine, plugin: $2, route: orders, config: $3 }"
  wait_for 20 "$1 does not start" running "$1"
  compose exec -T gateway sh -c "kill -9 \$(pgrep -x $1)"
  wait_for 20 "$1 does not start again" running "$1"
  wait_for 20 "the gateway does not serve once $1 is back" request
  with_plugin
  echo "ok: $1 starts with its first route, and again after a crash"
}

packages() {
  rm -rf "$MARKET"
  mkdir -p "$MARKET/native" "$MARKET/other"
  cp -R plugins "$MARKET/any"
  for name in waf data-mapper geoip compression; do
    docker build --quiet --file docker/packages.Dockerfile --target "package-$name" --output "$MARKET/native/$name" .
    [ ! -e "$MARKET/native/$name/source" ] || fail "the package of $name holds the source of its engine"
    cp -R "$MARKET/native/$name" "$MARKET/other/$name"
    echo "another platform" > "$MARKET/other/$name/licenses.txt"
  done
  openssl genpkey -algorithm ed25519 -out "$MARKET/key.pem"
  openssl pkey -in "$MARKET/key.pem" -pubout -out "$MARKET/key.pub"
  chmod -R a+rwX "$MARKET"
}

runs() { # NAME: the gateway runs the version of this repository
  version=$(sed -n 's/^version: //p' "plugins/$1/plugin.yaml")
  compose exec -T gateway wget -qO - http://127.0.0.1:8100/status 2> /dev/null | grep -q "\"$1\":\"$version\""
}

install_plugins() {
  docker run --rm --volume "$MARKET:/market" --volume "$PWD/tests/pack.sh:/pack.sh:ro" --entrypoint sh soaig-gateway:dev /pack.sh > "$MARKET/catalog"
  mv "$MARKET/catalog" "$MARKET/marketplace.json"
  for name in $plugins; do
    curl -sS --fail-with-body -X PUT -H "Authorization: Bearer $SOAIG_ADMIN_TOKEN" -d '{}' \
      "http://127.0.0.1:8001/v1/installed-plugins/$name" > "$MARKET/answer" || fail "$name is not installed: $(cat "$MARKET/answer")"
  done
  for name in $plugins; do wait_for 60 "the gateway does not run $name" runs "$name"; done
  echo "ok: the gateway runs every plugin of the marketplace"
}

mkdir -p "$stack/deploy/dev"
cp tests/compose.yml "$stack/deploy/dev/compose.override.yml"
packages
"$stack/start.sh" > /dev/null
SOAIG_ADMIN_TOKEN=$(sed -n 's/^SOAIG_ADMIN_TOKEN=//p' "$stack/deploy/dev/.env")
export SOAIG_ADMIN_TOKEN
install_plugins

compose run --rm --use-aliases test-plugins
for script in plugins/*/spec/stack.sh; do
  # shellcheck source=/dev/null
  . "$script"
  with_plugin
done
