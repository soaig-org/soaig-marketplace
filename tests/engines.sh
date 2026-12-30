# shellcheck shell=sh
# Checks that the gateway only runs the engine of a plugin that a route uses, and starts it
# again when it breaks. Sourced by tests/stack.sh.

request() {
  compose exec -T gateway wget -qO /dev/null --header 'X-API-Key: demo-key-do-not-use-in-production' http://127.0.0.1:8000/orders/1
}
running() { compose exec -T gateway pgrep -x "$1" > /dev/null; }
stopped() { ! running "$1"; }

# engine PROGRAM PLUGIN CONFIG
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

engine soaig-waf waf '{}'
engine soaig-mapper data-mapper '{ response: { filter: . } }'
