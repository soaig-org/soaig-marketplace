--- Time zones, read from the files that the image of the gateway has. RFC 9636 gives their
-- format: the changes of the clock, then a rule for the ones after the last.
local bit = require "bit"

local _M = { FOLDER = "/usr/share/zoneinfo/" }

local HEADER = 44
local DAY = 86400
-- Until when the changes are computed from the rule.
local LAST_YEAR = 2100

local function signed(text, position)
  local a, b, c, d = text:byte(position, position + 3)
  return bit.tobit(a * 0x1000000 + b * 0x10000 + c * 0x100 + d)
end

local function signed_64(text, position)
  return signed(text, position) * 0x100000000 + signed(text, position + 4) % 0x100000000
end

--- Reads the counts of the header at a position, and the size of what follows it, where a
-- time has the given number of bytes.
local function read_header(text, position, bytes)
  if text:sub(position, position + 3) ~= "TZif" or #text < position + HEADER - 1 then
    return nil
  end
  local count = {}
  for i, name in ipairs({ "ut", "standard", "leaps", "changes", "types", "letters" }) do
    count[name] = signed(text, position + 16 + i * 4)
  end
  return count, count.changes * (bytes + 1) + count.types * 6 + count.letters + count.leaps * (bytes + 4)
    + count.standard + count.ut
end

-- rule ------------------------------------------------------------------------

--- Days from 1970-01-01 to the first day of a month.
local function days_before(year, month)
  -- March comes first, so that the 29th of February is the last day of a year.
  if month < 3 then
    year, month = year - 1, month + 12
  end
  return 365 * year + math.floor(year / 4) - math.floor(year / 100) + math.floor(year / 400)
    + math.floor((153 * (month - 3) + 2) / 5) - 719468
end

--- Reads "[+-]hh[:mm[:ss]]" as seconds.
local function seconds_of(text)
  local sign, hours, minutes, seconds = text:match("^([+-]?)(%d+):?(%d*):?(%d*)$")
  local total = tonumber(hours) * 3600 + (tonumber(minutes) or 0) * 60 + (tonumber(seconds) or 0)
  return sign == "-" and -total or total
end

--- Reads "M3.5.0/3": the fifth, or last, Sunday of March, at 3.
local function read_day(text)
  local month, rank, weekday, time = text:match("^M(%d+)%.(%d)%.(%d)/?([%d:+-]*)$")
  if not month then
    return nil
  end
  return { month = tonumber(month), rank = tonumber(rank), weekday = tonumber(weekday),
    time = time == "" and 7200 or seconds_of(time) }
end

--- Time of a change in a year, on the clock that it changes.
local function time_of(day, year)
  local first = days_before(year, day.month)
  -- 1970-01-01 was a Thursday, the fourth day after Sunday.
  local date = first + (day.weekday - first - 4) % 7 + (day.rank - 1) * 7
  local next_month = day.month == 12 and days_before(year + 1, 1) or days_before(year, day.month + 1)
  if date >= next_month then
    date = date - 7
  end
  return date * DAY + day.time
end

--- Reads a rule of POSIX, such as "CET-1CEST,M3.5.0,M10.5.0/3". Its offsets are the ones
-- to add to the local time, the opposite of ours.
local function read_rule(text)
  text = text:gsub("<[^>]*>", "zone")
  local standard, rest = text:match("^%a+([%d:+-]+)(.*)$")
  if not standard then
    return nil
  end
  local rule = { standard = -seconds_of(standard) }
  if rest == "" then
    return rule
  end
  local summer, first, last = rest:match("^%a+([%d:+-]*),([^,]+),([^,]+)$")
  rule.first, rule.last = read_day(first or ""), read_day(last or "")
  if not (rule.first and rule.last) then
    return nil
  end
  rule.summer = summer == "" and rule.standard + 3600 or -seconds_of(summer)
  return rule
end

-- zone ------------------------------------------------------------------------

local function add(zone, time, offset)
  zone.times[#zone.times + 1], zone.offsets[#zone.offsets + 1] = time, offset
end

--- Adds the changes that the rule gives after the last one of the file.
local function follow(zone, rule)
  local last = zone.times[#zone.times]
  if not rule.summer then
    return
  end
  local year = last < 0 and 1970 or math.floor(last / DAY / 365.2425) + 1970
  for y = year, LAST_YEAR do
    local changes = {
      { time_of(rule.first, y) - rule.standard, rule.summer },
      { time_of(rule.last, y) - rule.summer, rule.standard },
    }
    table.sort(changes, function(a, b) return a[1] < b[1] end)
    for _, change in ipairs(changes) do
      if change[1] > last then
        add(zone, change[1], change[2])
      end
    end
  end
end

--- Reads the content of a file. Returns nil when it is not one of a time zone.
local function read(text)
  local _, size = read_header(text, 1, 4)
  -- The same content comes a second time, with times of 8 bytes.
  local start = size and 1 + HEADER + size
  local count
  if start then
    count, size = read_header(text, start, 8)
  end
  local rule = count and read_rule(text:match("^\n([^\n]*)\n", start + HEADER + size) or "")
  if not rule then
    return nil
  end
  local times = start + HEADER
  local indexes = times + count.changes * 8
  local types = indexes + count.changes
  -- The first type holds before the first change.
  local zone = { times = { -math.huge }, offsets = { signed(text, types) } }
  for i = 0, count.changes - 1 do
    add(zone, signed_64(text, times + i * 8), signed(text, types + text:byte(indexes + i) * 6))
  end
  follow(zone, rule)
  return zone
end

--- Opens a time zone by its name, such as "Europe/Paris". Returns nil and a message on
-- failure.
function _M.open(name)
  local file, err = io.open(_M.FOLDER .. name, "rb")
  if not file then
    return nil, "time zone not found: " .. err
  end
  local text = file:read("*a")
  file:close()
  local zone = read(text)
  if not zone then
    return nil, "time zone not understood: " .. name
  end
  return zone
end

--- Seconds to add to a time, in seconds since 1970, to read it on the local clock.
function _M.offset(zone, time)
  local low, high = 1, #zone.times
  while low < high do
    local middle = math.ceil((low + high) / 2)
    if zone.times[middle] <= time then
      low = middle
    else
      high = middle - 1
    end
  end
  return zone.offsets[low]
end

return _M
