--- Writes a Content Security Policy, as in https://www.w3.org/TR/CSP3/. The schema has
-- already refused what browsers would not understand.
local _M = {}

-- Always in the same order: a proxy that compares two answers finds the same header.
local LISTS = {
  "default-src", "script-src", "script-src-elem", "script-src-attr", "style-src", "style-src-elem", "style-src-attr",
  "img-src", "font-src", "connect-src", "media-src", "frame-src", "worker-src", "child-src", "manifest-src", "object-src",
  "base-uri", "form-action", "frame-ancestors", "sandbox",
}

-- The words that the policy holds between quotes, and that people write without them.
local KEYWORDS = {
  ["none"] = true, ["self"] = true, ["unsafe-inline"] = true, ["unsafe-eval"] = true, ["wasm-unsafe-eval"] = true,
  ["unsafe-hashes"] = true, ["strict-dynamic"] = true, ["report-sample"] = true,
}

local function quoted(source)
  if KEYWORDS[source] or source:find("^sha%d+%-") then
    return "'" .. source .. "'"
  end
  return source
end

function _M.write(directives)
  local parts = {}
  for _, name in ipairs(LISTS) do
    local sources = directives[name]
    if sources then
      local words = { name }
      for _, source in ipairs(sources) do
        words[#words + 1] = quoted(source)
      end
      parts[#parts + 1] = table.concat(words, " ")
    end
  end
  if directives["upgrade-insecure-requests"] then
    parts[#parts + 1] = "upgrade-insecure-requests"
  end
  return table.concat(parts, "; ")
end

return _M
