local week = require "plugins.scheduler.week"

local HOUR = 3600
-- 2026-12-28 is a Monday.
local MONDAY = 1798416000

describe("week", function()
  local function periods(list)
    for _, period in ipairs(list) do
      period.from, period.to = period.from or "00:00", period.to or "24:00"
    end
    return week.prepare(list)
  end

  --- Hours until the opening, "never", or "open", at an hour since Monday 00:00.
  local function at(closed, hour)
    local is_closed, seconds = week.closed(closed, MONDAY + hour * HOUR)
    return not is_closed and "open" or seconds and seconds / HOUR or "never"
  end

  it("closes between two hours of a day", function()
    local closed = periods({ { days = { "tuesday" }, from = "12:30", to = "14:00" } })
    assert.equal("open", at(closed, 24 + 12.49))
    assert.equal(1.5, at(closed, 24 + 12.5))
    assert.equal(1 / HOUR, at(closed, 24 + 14 - 1 / HOUR))
    assert.equal("open", at(closed, 24 + 14))
    assert.equal("open", at(closed, 13))
    -- The next week too.
    assert.equal(1.5, at(closed, 8 * 24 + 12.5))
  end)

  it("goes on after midnight", function()
    local closed = periods({ { days = { "monday", "sunday" }, from = "20:00", to = "08:00" } })
    assert.equal("open", at(closed, 19))
    assert.equal(10, at(closed, 22))
    assert.equal(1, at(closed, 24 + 7))
    assert.equal("open", at(closed, 24 + 8))
    -- From Sunday to Monday.
    assert.equal(12, at(closed, 6 * 24 + 20))
    assert.equal(8, at(closed, 0))
  end)

  it("tells when the last of several periods ends", function()
    local closed = periods({
      { days = { "saturday", "sunday" } },
      { days = { "monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday" }, from = "20:00", to = "08:00" },
    })
    assert.equal("open", at(closed, 4 * 24 + 19))
    assert.equal(60, at(closed, 4 * 24 + 20))
    assert.equal("open", at(closed, 8))
  end)

  it("closes a whole day when a period ends at the hour of its start", function()
    local closed = periods({ { days = { "monday" }, from = "08:00", to = "08:00" } })
    assert.equal("open", at(closed, 7))
    assert.equal(24, at(closed, 8))
    assert.equal("open", at(closed, 32))
  end)

  it("knows when it never opens", function()
    local all = { "sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday" }
    assert.equal("never", at(periods({ { days = all } }), 100))
    assert.equal("never", at(periods({ { days = all, from = "10:00", to = "10:00" } }), 100))
  end)
end)
