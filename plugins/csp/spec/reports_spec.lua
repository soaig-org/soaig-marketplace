local cjson = require "cjson.safe"
local reports = require "plugins.csp.reports"

describe("reports of csp", function()
  local function old(fields)
    return reports.read(cjson.encode({ ["csp-report"] = fields }))
  end

  local function new(...)
    local list = {}
    for i, body in ipairs({ ... }) do
      list[i] = { type = "csp-violation", body = body }
    end
    return reports.read(cjson.encode(list))
  end

  it("reads the two formats, without what may hold a secret", function()
    local expected = {
      directive = "script-src-elem", blocked = "https://evil.example:8443", page = "https://shop.example/cart",
      disposition = "report",
    }
    assert.same({ expected }, old({
      ["effective-directive"] = "script-src-elem", ["blocked-uri"] = "https://evil.example:8443/a.js?key=1",
      ["document-uri"] = "https://shop.example/cart?token=1", disposition = "report",
    }))
    assert.same({ expected, expected }, new({
      effectiveDirective = "script-src-elem", blockedURL = "https://evil.example:8443/a.js?key=1",
      documentURL = "https://shop.example/cart#token", disposition = "report",
    }, {
      effectiveDirective = "script-src-elem", blockedURL = "https://evil.example:8443",
      documentURL = "https://shop.example/cart", disposition = "report",
    }))
  end)

  it("reads the reports of older browsers", function()
    assert.same({ { directive = "img-src", blocked = "data:", page = "", disposition = "enforce" } },
      old({ ["violated-directive"] = "img-src 'self'", ["blocked-uri"] = "data:image/png;base64,AA" }))
  end)

  it("names a scheme as the policy does", function()
    for _, blocked in ipairs({ "data", "data:image/png;base64,AA" }) do
      assert.equal("data:", new({ effectiveDirective = "img-src", blockedURL = blocked })[1].blocked)
    end
  end)

  it("keeps the words in place of an address", function()
    assert.equal("inline", new({ effectiveDirective = "style-src-attr", blockedURL = "inline" })[1].blocked)
    assert.equal("", new({ effectiveDirective = "style-src-attr", blockedURL = "??" })[1].blocked)
  end)

  it("leaves out the extensions of the browser", function()
    assert.same({}, new({ effectiveDirective = "img-src", blockedURL = "chrome-extension://abc/a.png" }))
    assert.same({}, new({ effectiveDirective = "img-src", blockedURL = "data", sourceFile = "moz-extension" }))
  end)

  it("makes the texts short and printable", function()
    local found = old({ ["effective-directive"] = "img-src", ["document-uri"] = "/a\n\27b" .. ("x"):rep(1000) })[1]
    assert.equal("/a__b", found.page:sub(1, 5))
    assert.equal(200, #found.page)
  end)

  it("leaves out what is not a report of a policy", function()
    for _, body in ipairs({ "", "1", "{", "null" }) do
      assert.is_nil(reports.read(body))
    end
    for _, body in ipairs({ "{}", "[1]", '[{"type":"deprecation","body":{}}]', '[{"type":"csp-violation"}]',
      '{"csp-report":{}}', '{"csp-report":{"effective-directive":{}}}', '{"csp-report":{"effective-directive":"made-up"}}' }) do
      assert.same({}, reports.read(body))
    end
  end)

  it("reads 100 reports at most", function()
    local list = {}
    for i = 1, 150 do
      list[i] = { effectiveDirective = "img-src", blockedURL = "data" }
    end
    assert.equal(100, #new(unpack(list)))
  end)

  it("knows the types of the reports", function()
    assert.is_true(reports.is_report("application/csp-report"))
    assert.is_true(reports.is_report("Application/Reports+JSON; charset=utf-8"))
    assert.is_false(reports.is_report("application/json"))
    assert.is_false(reports.is_report(nil))
  end)
end)
