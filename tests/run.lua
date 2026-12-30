-- Runs busted inside OpenResty, with coverage, on the SDK of soaig-core.
package.path = package.path .. ";.core/dataplane/?.lua;.core/dataplane/?/init.lua;/usr/share/lua/5.1/?/init.lua"
package.cpath = package.cpath .. ";/usr/lib/x86_64-linux-gnu/lua/5.1/?.so;/usr/lib/aarch64-linux-gnu/lua/5.1/?.so"

-- Line hooks do not fire in compiled traces.
require("jit").off()
require("luacov.runner").init(".luacov")

_G.helpers = dofile(".core/dataplane/spec/helpers.lua")
_G.arg = { [0] = "busted", "--output=plainTerminal", "tests/manifests_spec.lua", "plugins" }
require "busted.runner"({ standalone = false })
