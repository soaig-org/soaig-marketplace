--- Periods of the week, in minutes since Monday 00:00.
local _M = {}

local DAY = 1440
local WEEK = 7 * DAY
local DAYS = { monday = 0, tuesday = 1, wednesday = 2, thursday = 3, friday = 4, saturday = 5, sunday = 6 }
-- 1970-01-01 was a Thursday.
local EPOCH = DAYS.thursday * DAY * 60

local function minute_of(time)
  return tonumber(time:sub(1, 2)) * 60 + tonumber(time:sub(4, 5))
end

--- Adds a period. What passes the end of Sunday goes at the start of the week.
local function add(periods, first, last)
  periods[#periods + 1] = { first, math.min(last, WEEK) }
  if last > WEEK then
    periods[#periods + 1] = { 0, last - WEEK }
  end
end

--- Joins the periods that touch each other, so that the end of one is an opening.
local function join(periods)
  table.sort(periods, function(a, b) return a[1] < b[1] end)
  local joined = {}
  for _, period in ipairs(periods) do
    local previous = joined[#joined]
    if previous and period[1] <= previous[2] then
      previous[2] = math.max(previous[2], period[2])
    else
      joined[#joined + 1] = period
    end
  end
  return joined
end

--- Prepares the periods of the settings. One that does not end after its start ends on the
-- next day.
function _M.prepare(closed)
  local periods = {}
  for _, period in ipairs(closed) do
    local from, to = minute_of(period.from), minute_of(period.to)
    if to <= from then
      to = to + DAY
    end
    for _, day in ipairs(period.days) do
      add(periods, DAYS[day] * DAY + from, DAYS[day] * DAY + to)
    end
  end
  return join(periods)
end

--- Tells whether the periods hold a time, in seconds since 1970 on the local clock, and in
-- how many seconds this ends. No number means never.
function _M.closed(periods, time)
  local second = (time + EPOCH) % (WEEK * 60)
  for _, period in ipairs(periods) do
    if second >= period[1] * 60 and second < period[2] * 60 then
      local last = period[2]
      if last == WEEK and periods[1][1] == 0 then
        last = WEEK + periods[1][2]
      end
      return true, last < 2 * WEEK and last * 60 - second or nil
    end
  end
  return false
end

return _M
