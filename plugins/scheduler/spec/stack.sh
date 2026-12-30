# shellcheck shell=sh
# The gateway has every time zone that the settings offer. Sourced by tests/stack.sh.
sed -n '/"enum": \[$/,/\]/p' plugins/scheduler/schema.json | grep -o '"[A-Z][^"]*"' | tr -d '"' > "$MARKET/zones"
[ "$(wc -l < "$MARKET/zones")" -gt 400 ] || fail "the time zones of scheduler are not found in its schema"
compose exec -T gateway sh -c 'cd /usr/share/zoneinfo && while read -r zone; do [ -f "$zone" ] || { echo "no $zone"; exit 1; }; done' \
  < "$MARKET/zones" || fail "a time zone of scheduler is not on the gateway"
rm "$MARKET/zones"
echo "ok: the gateway has every time zone of scheduler"
