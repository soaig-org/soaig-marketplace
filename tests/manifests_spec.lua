-- What the control plane reads of a plugin and what the gateway runs are the same.
local cjson = require "cjson.safe"
cjson.decode_array_with_array_mt(true)

local PHASES = { rewrite = true, access = true, header_filter = true, body_filter = true, log = true }

local function read(path)
  local file = assert(io.open(path))
  local text = file:read("*a")
  file:close()
  return text
end

local function folders()
  local list = {}
  for name in io.popen("ls plugins"):lines() do
    list[#list + 1] = name
  end
  return list
end

local function field(manifest, name)
  return ("\n" .. manifest):match("\n" .. name .. ": ([^\n]+)")
end

--- Calls visit with each option of a schema, and its path.
local function each_option(schema, path, visit)
  for name, option in pairs(type(schema.properties) == "table" and schema.properties or {}) do
    visit(option, path .. "." .. name)
    each_option(option, path .. "." .. name, visit)
  end
  if type(schema.items) == "table" then
    each_option(schema.items, path .. "[]", visit)
  end
end

describe("the files of a plugin", function()
  for _, name in ipairs(folders()) do
    local folder = "plugins/" .. name .. "/"
    local manifest = read(folder .. "plugin.yaml")

    it("agree: " .. name, function()
      local handler = require("plugins." .. name .. ".handler")
      assert.equal(name, field(manifest, "name"))
      assert.equal(name, handler.name)
      assert.equal(field(manifest, "version"), handler.version)
      assert.equal(tonumber(field(manifest, "priority")), handler.priority)
      local declared = {}
      for phase in field(manifest, "phases"):gmatch("[%w_]+") do
        declared[phase] = true
      end
      for phase in pairs(PHASES) do
        assert.equal(declared[phase] or false, type(handler[phase]) == "function", phase)
      end
    end)

    it("explain: " .. name, function()
      assert.equal("# " .. name, read(folder .. "README.md"):match("^[^\n]+"))
      assert.equal("Soaig", field(manifest, "author"))
      assert.truthy(field(manifest, "description"), "no description")
      assert.truthy((field(manifest, "issues") or ""):find("^https://"), "no page for the issues")
      assert.truthy(read(folder .. "logo.svg"):find('<svg xmlns="http://www.w3.org/2000/svg"', 1, true))
      each_option(assert(cjson.decode(read(folder .. "schema.json"))), name, function(option, path)
        -- A constant leaves nothing to choose.
        assert.is_true(option.const ~= nil or type(option.description) == "string", path .. " has no description")
        local choices = option["x-soaig-choices"]
        for i, choice in ipairs(choices or {}) do
          assert.is_string(choice.label, path)
          assert.is_true(not option.enum or option.enum[i] == choice.value, path .. ": x-soaig-choices does not follow enum")
        end
        assert.is_true(not (choices and option.enum) or #choices == #option.enum, path .. ": a choice is missing")
      end)
    end)
  end
end)
