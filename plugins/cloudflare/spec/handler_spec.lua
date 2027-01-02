local soaig = require "soaig"
local plugin = require "plugins.cloudflare.handler"

describe("cloudflare", function()
  after_each(helpers.reset)

  local VISITOR = { ["CF-Connecting-IP"] = "203.0.113.9", ["CF-IPCountry"] = "FR", ["CF-Ray"] = "230b030023ae2822-CDG" }

  --- A request from `address`. `peer` is the one that really connected, when nginx knows another client.
  local function call(config, address, headers, peer)
    local copy = {}
    for name, value in pairs(headers or VISITOR) do
      copy[name] = value
    end
    local request = helpers.context({ headers = copy, var = { remote_addr = address, realip_remote_addr = peer or address } })
    plugin.access(assert(plugin.prepare(config)))
    return request
  end

  it("takes the visitor from the headers of Cloudflare", function()
    for _, address in ipairs({ "104.16.0.1", "104.27.255.255", "173.245.48.1", "2606:4700::1", "2a06:98c7:ffff::1" }) do
      local request = call({}, address)
      assert.is_nil(request.exited)
      assert.equal("203.0.113.9", soaig.request.ip())
      assert.equal("FR", soaig.request.country())
      assert.equal("230b030023ae2822-CDG", soaig.request.summary().cf_ray)
      assert.same(VISITOR, request.request_headers)
    end
  end)

  it("refuses the others, whatever they announce", function()
    for _, address in ipairs({ "203.0.113.1", "104.28.0.1", "10.0.0.1", "2001:db8::1", "unix:" }) do
      assert.equal(403, call({}, address).exited)
      assert.equal(address, soaig.request.ip())
      assert.is_nil(soaig.request.country())
    end
  end)

  it("lets the listed addresses pass, without the headers that they forged", function()
    local headers = { ["CF-Connecting-IP"] = "203.0.113.9", ["cf-ipcountry"] = "FR", ["True-Client-IP"] = "203.0.113.9", Accept = "*/*" }
    local config = { never = { "192.0.2.0/24", "2001:db8::/32" } }
    for _, address in ipairs({ "192.0.2.7", "2001:db8::1" }) do
      local request = call(config, address, headers)
      assert.is_nil(request.exited)
      assert.same({ Accept = "*/*" }, request.request_headers)
      assert.equal(address, soaig.request.ip())
      assert.is_nil(soaig.request.country())
    end
    assert.equal(403, call(config, "198.51.100.1", headers).exited)
  end)

  it("knows Cloudflare behind a load balancer, and when nginx already knows the visitor", function()
    assert.is_nil(call({}, "104.16.0.1", VISITOR, "10.0.0.1").exited)
    assert.is_nil(call({}, "203.0.113.9", VISITOR, "104.16.0.1").exited)
    assert.equal(403, call({}, "203.0.113.9", VISITOR, "10.0.0.1").exited)
  end)

  it("keeps the address of Cloudflare when it does not tell the one of the visitor", function()
    for _, headers in ipairs({ {}, { ["CF-Connecting-IP"] = "nobody" } }) do
      local request = call({}, "104.16.0.1", headers)
      assert.is_nil(request.exited)
      assert.equal("104.16.0.1", soaig.request.ip())
      assert.is_nil(request.ctx.soaig.annotations.country)
    end
  end)

  it("gives no country to Tor and to what Cloudflare does not know", function()
    for _, code in ipairs({ "T1", "XX" }) do
      local request = call({}, "104.16.0.1", { ["CF-IPCountry"] = code })
      assert.equal("XX", request.ctx.soaig.annotations.country)
      assert.is_nil(soaig.request.country())
    end
  end)

  it("uses other ranges when Cloudflare changes them", function()
    local config = { ranges = { "198.51.100.0/24" } }
    assert.is_nil(call(config, "198.51.100.1").exited)
    assert.equal(403, call(config, "104.16.0.1").exited)
  end)

  it("refuses a configuration with a broken address", function()
    for _, name in ipairs({ "never", "ranges" }) do
      local conf, err = plugin.prepare({ [name] = { "300.0.0.1" } })
      assert.is_nil(conf)
      assert.is_string(err)
    end
  end)
end)
