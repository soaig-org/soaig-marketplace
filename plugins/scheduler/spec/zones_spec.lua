local zones = require "plugins.scheduler.zones"
local zone_file = dofile("plugins/scheduler/spec/zone_file.lua")

describe("zones", function()
  local folder = zones.FOLDER
  local name

  before_each(function()
    name = os.tmpname()
    zones.FOLDER = ""
  end)
  after_each(function()
    os.remove(name)
    zones.FOLDER = folder
  end)

  local function open(content)
    local file = assert(io.open(name, "wb"))
    file:write(content)
    file:close()
    return zones.open(name)
  end

  --- Checks that the clock goes from an offset to another at a time.
  local function changes(zone, time, before, after)
    assert.equal(before, zones.offset(zone, time - 1))
    assert.equal(after, zones.offset(zone, time))
  end

  it("reads the changes of the file, before and after 1970", function()
    local zone = assert(open(zone_file({ 561, 0, 3600 }, { { -1855958901, 2 }, { 1000000000, 3 } }, "CET-1")))
    changes(zone, -1855958901, 561, 0)
    changes(zone, 1000000000, 0, 3600)
    assert.equal(3600, zones.offset(zone, 4000000000))
  end)

  it("follows the rule after the last change of the file", function()
    -- The last Sundays of March and October 2026, at 01:00 UTC.
    local zone = assert(open(zone_file({ 3600, 7200 }, { { 1774746000, 2 } }, "CET-1CEST,M3.5.0,M10.5.0/3")))
    changes(zone, 1774746000, 3600, 7200)
    changes(zone, 1792890000, 7200, 3600)
    -- 2027-03-28 and 2027-10-31.
    changes(zone, 1806195600, 3600, 7200)
    changes(zone, 1824944400, 7200, 3600)
  end)

  it("follows a rule without any change in the file", function()
    -- 2026-03-08 at 10:00 UTC and 2026-11-01 at 09:00 UTC.
    local zone = assert(open(zone_file({ -28800 }, {}, "PST8PDT,M3.2.0,M11.1.0")))
    changes(zone, 1772964000, -28800, -25200)
    changes(zone, 1793523600, -25200, -28800)
  end)

  it("follows the rules of the south, and those with their own offsets", function()
    -- Lord Howe moves by half an hour: 2026-04-04 at 15:00 UTC and 2026-10-03 at 15:30 UTC.
    local zone = assert(open(zone_file({ 37800 }, {}, "<+1030>-10:30<+11>-11,M10.1.0,M4.1.0")))
    changes(zone, 1775314800, 39600, 37800)
    changes(zone, 1791041400, 37800, 39600)
    -- Greenland changes on the day before: 2026-03-29 at 01:00 UTC.
    zone = assert(open(zone_file({ -7200 }, {}, "<-02>2<-01>,M3.5.0/-1,M12.5.0/0")))
    changes(zone, 1774746000, -7200, -3600)
  end)

  it("refuses a file that is missing or that it does not understand", function()
    local zone, err = zones.open("/none")
    assert.is_nil(zone)
    assert.truthy(err:find("time zone not found: /none", 1, true))
    local whole = zone_file({ 0 }, {}, "UTC0")
    for _, content in ipairs({ "", "text", whole:sub(1, 60), zone_file({ 0 }, {}, ""),
      zone_file({ 0 }, {}, "IRST-3:30IRDT,J79/24,J263/24"), zone_file({ 0 }, {}, "CET-1CEST") }) do
      assert.same({ nil, "time zone not understood: " .. name }, { open(content) })
    end
    assert.is_table(open(whole))
  end)
end)
