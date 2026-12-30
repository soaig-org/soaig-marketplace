--- Closes an API at given hours of the week, read on the clock of a time zone.
local soaig = require "soaig"
local week = require "plugins.scheduler.week"
local zones = require "plugins.scheduler.zones"

-- After the addresses that are refused, which learn nothing of the hours, and before the
-- redirections and the authentication: a refusal must cost little.
local _M = { name = "scheduler", version = "0.1.0", priority = 1870 }

function _M.prepare(config)
  local zone, err = zones.open(config.timezone)
  if not zone then
    return nil, err
  end
  return { zone = zone, closed = week.prepare(config.closed), message = config.message }
end

--- Seconds until the clock shows the end of the period. It may change on the way.
local function seconds_until(conf, now, closing_ends_in)
  local offset = zones.offset(conf.zone, now)
  return closing_ends_in + offset - zones.offset(conf.zone, now + closing_ends_in)
end

function _M.access(conf)
  local now = math.floor(ngx.now())
  local closed, closing_ends_in = week.closed(conf.closed, now + zones.offset(conf.zone, now))
  if not closed then
    return
  end
  local headers = closing_ends_in and { ["Retry-After"] = seconds_until(conf, now, closing_ends_in) }
  return soaig.response.error(503, "closed", conf.message, headers)
end

return _M
