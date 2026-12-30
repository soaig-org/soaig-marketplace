local cjson = require "cjson.safe"
local plugin = require "plugins.scheduler.handler"
local zones = require "plugins.scheduler.zones"
local zone_file = dofile("plugins/scheduler/spec/zone_file.lua")

describe("scheduler", function()
  local folder = zones.FOLDER
  local name

  before_each(function()
    helpers.reset()
    name = os.tmpname()
    local file = assert(io.open(name, "wb"))
    file:write(zone_file({ 3600 }, {}, "CET-1CEST,M3.5.0,M10.5.0/3"))
    file:close()
    zones.FOLDER = ""
  end)
  after_each(function()
    os.remove(name)
    zones.FOLDER = folder
    helpers.reset()
  end)

  local function call(time, days, from, to)
    local conf = assert(plugin.prepare({
      timezone = name, closed = { { days = days, from = from, to = to } }, message = "Come back later.",
    }))
    local request = helpers.context({ now = function() return time end })
    plugin.access(conf)
    return request
  end

  it("refuses the requests during a period, and says when to come back", function()
    -- Wednesday 2026-12-30, 19:59:59 then 20:00:00.5 in Paris.
    assert.is_nil(call(1798657199, { "wednesday" }, "20:00", "08:00").exited)
    local refused = call(1798657200.5, { "wednesday" }, "20:00", "08:00")
    assert.equal(503, refused.exited)
    assert.equal(12 * 3600, refused.header["Retry-After"])
    assert.same({ error = { code = "closed", message = "Come back later." } }, cjson.decode(refused.body()))
  end)

  it("follows summer time", function()
    -- Wednesday 2026-07-01, 20:00 in Paris is 18:00 UTC.
    assert.is_nil(call(1782928799, { "wednesday" }, "20:00", "08:00").exited)
    assert.equal(503, call(1782928800, { "wednesday" }, "20:00", "08:00").exited)
  end)

  it("counts the hour that a change of the clock adds or removes", function()
    -- Saturday 2026-03-28 and 2026-10-24, 20:00 in Paris.
    assert.equal(11 * 3600, call(1774724400, { "saturday" }, "20:00", "08:00").header["Retry-After"])
    assert.equal(13 * 3600, call(1792864800, { "saturday" }, "20:00", "08:00").header["Retry-After"])
  end)

  it("does not say when to come back if it never opens", function()
    local all = { "monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday" }
    local refused = call(1782928800, all, "00:00", "24:00")
    assert.equal(503, refused.exited)
    assert.is_nil(refused.header["Retry-After"])
  end)

  it("refuses a time zone that the gateway does not have", function()
    local conf, err = plugin.prepare({ timezone = "/none", closed = {} })
    assert.is_nil(conf)
    assert.truthy(err:find("time zone not found", 1, true))
  end)
end)
