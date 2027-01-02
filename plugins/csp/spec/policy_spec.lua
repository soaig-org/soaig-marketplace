local policy = require "plugins.csp.policy"

describe("policy of csp", function()
  it("writes the directives in the same order each time", function()
    assert.equal("default-src 'self'; img-src 'self' data: https://cdn.example.com; frame-ancestors 'none'", policy.write({
      ["frame-ancestors"] = { "none" }, ["img-src"] = { "self", "data:", "https://cdn.example.com" },
      ["default-src"] = { "self" },
    }))
  end)

  it("puts the words between quotes, unless they have some", function()
    assert.equal("script-src 'strict-dynamic' 'sha256-AbC+/=' 'self' *.example.com", policy.write({
      ["script-src"] = { "strict-dynamic", "sha256-AbC+/=", "'self'", "*.example.com" },
    }))
  end)

  it("writes what has no source", function()
    assert.equal("sandbox allow-forms; upgrade-insecure-requests", policy.write({
      sandbox = { "allow-forms" }, ["upgrade-insecure-requests"] = true,
    }))
    assert.equal("sandbox allow-forms", policy.write({ sandbox = { "allow-forms" }, ["upgrade-insecure-requests"] = false }))
  end)

  it("writes every directive of the schema", function()
    local file = assert(io.open("plugins/csp/schema.json"))
    local schema = require("cjson.safe").decode(file:read("*a"))
    file:close()
    for name, option in pairs(schema.properties.policy.properties) do
      local value = option.type == "array" and { "x" } or true
      assert.equal(name .. (option.type == "array" and " x" or ""), policy.write({ [name] = value }))
    end
  end)
end)
