--- Sends former addresses to their new ones, from one list.
local soaig = require "soaig"

-- Before the authentication, as a visitor with an old link has no key, and after the plugin
-- redirect: the next address is then already asked for in HTTPS.
local _M = { name = "redirect-list", version = "0.1.0", priority = 1845 }

local GONE = 410

--- The same text whatever the client encoded: "/caf%C3%A9" and "/café" are one address.
local function decode(path)
  return (path:gsub("%%(%x%x)", function(hex) return string.char(tonumber(hex, 16)) end))
end

--- A header only holds ASCII.
local function encode(address)
  return (address:gsub("[\128-\255]", function(byte) return ("%%%02X"):format(byte:byte()) end))
end

--- Answer for one former address, or nil when it would send the client to where it is.
local function answer(redirect, default_status)
  if redirect.status == GONE then
    return { status = GONE }
  end
  local address, fragment = encode(redirect.to):match("^([^#]*)(.*)$")
  if decode(address:match("^[^?]*")) == decode(redirect.from) then
    return nil
  end
  return {
    status = redirect.status or default_status,
    address = address,
    fragment = fragment,
    has_query = address:find("?", 1, true) ~= nil,
  }
end

function _M.prepare(config)
  local answers = {}
  for _, redirect in ipairs(config.redirects) do
    local from = decode(redirect.from)
    answers[from] = answers[from] or answer(redirect, config.status)
  end
  return { answers = answers }
end

function _M.access(conf)
  local found = conf.answers[decode(soaig.request.path())]
  if not found then
    return
  end
  if found.status == GONE then
    return soaig.response.error(GONE, "gone", "This page no longer exists.")
  end
  local query = not found.has_query and soaig.request.uri():match("%?[^#]+") or ""
  return soaig.response.exit(found.status, nil, { Location = found.address .. query .. found.fragment })
end

return _M
