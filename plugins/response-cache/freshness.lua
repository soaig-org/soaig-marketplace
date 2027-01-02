--- How long an answer may be given again, by the rules of RFC 9111 for a cache that
-- several clients share.
local _M = {}

-- Options that hold the duration of an answer, by status. The other answers are not kept.
local READS = { [200] = "ttl", [301] = "ttl", [308] = "ttl" }
local PREFLIGHTS = { [200] = "options_ttl", [204] = "options_ttl" }
local ERRORS = {
  [404] = "not_found_ttl", [410] = "not_found_ttl",
  [500] = "server_error_ttl", [502] = "server_error_ttl", [503] = "server_error_ttl", [504] = "server_error_ttl",
}

local function joined(value)
  return type(value) == "table" and table.concat(value, ",") or value or ""
end

--- Reads "max-age=60, public" as { ["max-age"] = "60", public = "" }.
local function directives(header)
  local found = {}
  for name, value in joined(header):lower():gmatch('([%w-]+)%s*=?%s*"?([^",]*)') do
    found[name] = value
  end
  return found
end

--- Seconds that the service gives to its answer, or nil when it says nothing. What
-- cannot be read counts as already over.
local function announced(control, expires)
  local age = control["s-maxage"] or control["max-age"]
  if age then
    return tonumber(age) or 0
  end
  if expires then
    return (ngx.parse_http_time(joined(expires)) or 0) - ngx.time()
  end
end

--- True when the service forbids to store the answer, or when it is for one client or
-- one moment: a cookie, a stream of events.
local function is_forbidden(headers, control)
  return control["no-store"] or control.private or headers["set-cookie"]
    or joined(headers["content-type"]):lower():find("^text/event%-stream")
end

--- Seconds that `conf` gives to an answer, or nil for one that is never kept.
-- `rule_ttl` takes the place of `ttl`.
local function configured(conf, method, status, rule_ttl)
  local option = ERRORS[status] or (method == "OPTIONS" and PREFLIGHTS or READS)[status]
  return option == "ttl" and rule_ttl or conf[option]
end

--- Seconds left to an answer, by what its service says or else by `ttl`.
local function left(headers, control, ttl, is_error)
  -- It asks to check the answer again each time, which this cache cannot do.
  if control["no-cache"] then
    return 0
  end
  local seconds = announced(control, headers.expires) or ttl
  -- Many services give every answer the same duration, which is too long for an error.
  if is_error then
    seconds = math.min(seconds, ttl)
  end
  -- Another cache may already have kept it for a while.
  return math.max(0, seconds - (tonumber(headers.age) or 0))
end

--- Seconds to keep an answer, 0 when it must not be kept. The durations of `conf` are for
-- the services that say nothing. With `force_ttl`, they replace what the services say.
function _M.seconds(conf, method, answer, rule_ttl)
  local headers = answer.headers
  local control = directives(headers["cache-control"])
  local ttl = configured(conf, method, answer.status, rule_ttl)
  if not ttl or is_forbidden(headers, control) then
    return 0
  end
  return conf.force_ttl and ttl or left(headers, control, ttl, ERRORS[answer.status])
end

return _M
