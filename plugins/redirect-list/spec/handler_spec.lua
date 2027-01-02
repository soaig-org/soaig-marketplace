local plugin = require "plugins.redirect-list.handler"

describe("redirect-list", function()
  after_each(helpers.reset)

  -- Asks for a path, already normalized by the gateway, and returns the request.
  local function ask(redirects, path, query)
    local request = helpers.context({ path = path, uri = path .. (query or "") })
    plugin.access(plugin.prepare({ status = 302, redirects = redirects }))
    return request
  end

  local function location(to, query)
    return ask({ { from = "/old", to = to } }, "/old", query).header.Location
  end

  it("sends each address to its own, with its own status", function()
    local list = {
      { from = "/a", to = "/b" }, { from = "/c", to = "https://d.example/e", status = 301 }, { from = "/a", to = "/late" },
    }
    local request = ask(list, "/a")
    assert.equal(302, request.exited)
    assert.equal("/b", request.header.Location)
    request = ask(list, "/c")
    assert.equal(301, request.exited)
    assert.equal("https://d.example/e", request.header.Location)
  end)

  it("says that a page is gone", function()
    local request = ask({ { from = "/old", status = 410 } }, "/old")
    assert.equal(410, request.exited)
    assert.is_nil(request.header.Location)
  end)

  it("lets the other addresses go on", function()
    for _, path in ipairs({ "/", "/old/", "/Old", "/old/page" }) do
      assert.is_nil(ask({ { from = "/old", to = "/new" } }, path).exited)
    end
  end)

  it("knows an address however it is encoded", function()
    for _, from in ipairs({ "/café:1", "/caf%C3%A9:1", "/caf%c3%a9%3A1" }) do
      for _, path in ipairs({ "/café:1", "/caf%C3%A9:1", "/caf%C3%A9%3A1" }) do
        assert.equal("/th%C3%A9", ask({ { from = from, to = "/thé" } }, path).header.Location)
      end
    end
  end)

  it("keeps the query of the client, unless the new address has one", function()
    assert.equal("/new?a=1&b=%20", location("/new", "?a=1&b=%20"))
    assert.equal("/new?a=1#part", location("/new#part", "?a=1"))
    assert.equal("/new?page=2", location("/new?page=2", "?a=1"))
    assert.equal("/new", location("/new", "?"))
  end)

  it("never sends a client to where it is", function()
    for _, to in ipairs({ "/old", "/%6Fld", "/old?a=1", "/old#part" }) do
      assert.is_nil(location(to))
    end
  end)
end)
