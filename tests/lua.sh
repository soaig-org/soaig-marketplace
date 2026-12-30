#!/bin/sh
# Lints and tests the Lua code of the plugins, with the minimum coverage. Run it through
# "tests/plugins.sh lua".
set -eu
minimum=99

# The tools below use the Lua of the distribution, not the one of OpenResty.
distribution() {
  env -u LUA_CPATH LUA_PATH="/opt/luacov/src/?.lua;;" "$@"
}

distribution luacheck --quiet plugins tests

rm -f /tmp/luacov.*.out
# The memory zones that the gateway declares.
set --
for zone in activity bans budgets cache control costs counters findings findings_details health metrics plugins; do
  set -- "$@" --shdict "soaig_$zone 6m"
done
resty "$@" -I /usr/share/lua/5.1 -I . -I /opt/luacov/src --errlog-level crit tests/run.lua
distribution lua5.1 /opt/luacov/src/bin/luacov

awk '
  /^Summary/ { summary = 1 }
  summary
  summary && /^Total/ { sub("%", "", $NF); total = $NF }
  END { if (total + 0 < minimum) { print "coverage is below " minimum "%"; exit 1 } }
' minimum="$minimum" /tmp/luacov.report.out
