# shellcheck shell=sh
# Calls the gateway through a load balancer that it trusts, from the addresses of several
# countries. Sourced by tests/stack.sh.

# from ADDRESS
from() {
  compose exec -T gateway wget -qO - --header "X-Forwarded-For: $1" --header 'X-Country-Code: forged' \
    --header 'X-API-Key: demo-key-do-not-use-in-production' http://127.0.0.1:8000/orders/1 2>&1 || true
}
# locates ADDRESS TEXT OF THE ANSWER
locates() { from "$1" | grep -q "$2"; }

with_plugin '  - { name: countries, plugin: geoip, route: orders, config: { deny: [US], header_name: X-Country-Code } }'
# The network of Free, of Google, and a private one.
wait_for 20 "an address of Free is not in France" locates 212.27.48.10 '"x-country-code":"FR"'
wait_for 20 "an address of Google is not in the United States" locates 8.8.8.8 '403 Forbidden'
wait_for 20 "a private address has a country" locates 10.0.0.1 '"x-country-code":"XX"'
echo "ok: the database of the package gives the country of the client"
