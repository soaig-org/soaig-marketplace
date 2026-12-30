# shellcheck shell=sh
# The gateway has every time zone that the settings offer. Sourced by tests/stack.sh.
sed -n '/"enum": \[$/,/\]/p' plugins/scheduler/schema.json | grep -o '"[A-Z][^"]*"' | tr -d '"' > "$MARKET/zones"
[ "$(wc -l < "$MARKET/zones")" -gt 400 ] || fail "the time zones of scheduler are not found in its schema"
compose exec -T --workdir /usr/share/zoneinfo gateway xargs ls -d < "$MARKET/zones" > /dev/null \
  || fail "a time zone of scheduler is not on the gateway"
rm "$MARKET/zones"
echo "ok: the gateway has every time zone of scheduler"
