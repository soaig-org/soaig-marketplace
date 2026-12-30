--- Writes the file of a time zone, as RFC 9636 describes it.
local bit = require "bit"

local function number(value)
  return string.char(bit.band(bit.rshift(value, 24), 255), bit.band(bit.rshift(value, 16), 255),
    bit.band(bit.rshift(value, 8), 255), bit.band(value, 255))
end

local function long(value)
  return number(math.floor(value / 0x100000000)) .. number(value % 0x100000000)
end

local function header(changes, types)
  return "TZif2" .. ("\0"):rep(15) .. number(0) .. number(0) .. number(0) .. number(changes) .. number(types) .. number(4)
end

--- `offsets` holds the types, `changes` pairs of a time and the position of its type.
return function(offsets, changes, rule)
  local times, indexes, types = {}, {}, {}
  for i, change in ipairs(changes) do
    times[i], indexes[i] = long(change[1]), string.char(change[2] - 1)
  end
  for i, offset in ipairs(offsets) do
    types[i] = number(offset) .. "\0\0"
  end
  return header(0, 1) .. ("\0"):rep(6) .. "XXX\0"
    .. header(#changes, #offsets) .. table.concat(times) .. table.concat(indexes) .. table.concat(types) .. "XXX\0"
    .. "\n" .. rule .. "\n"
end
