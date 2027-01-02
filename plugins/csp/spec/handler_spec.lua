local metrics = require "soaig.metrics"
local plugin = require "plugins.csp.handler"

describe("csp", function()
  before_each(function() helpers.reset() end)
  after_each(function() helpers.reset() end)

  local ENFORCED, REPORTED = "Content-Security-Policy", "Content-Security-Policy-Report-Only"

  local function prepare(changes)
    local config = { mode = "report", policy = { ["default-src"] = { "self" } }, replace = false, reports = true }
    for name, value in pairs(changes or {}) do
      config[name] = value
    end
    local conf = plugin.prepare(config)
    conf._id = "p1"
    return conf
  end

  describe("policy", function()
    local function answer(conf, options)
      options = options or {}
      options.var = { soaig_client_scheme = options.scheme or "https" }
      local request = helpers.context(options)
      for name, value in pairs(options.sent or {}) do
        request.header[name] = value
      end
      if options.without_route then
        request.ctx.soaig.route = nil
      end
      plugin.header_filter(conf)
      return request.header
    end

    it("only asks for reports by default", function()
      local header = answer(prepare(), { path = "/shop/cart", prefix_length = 5 })
      assert.equal("default-src 'self'; report-uri /shop/csp-reports; report-to soaig-csp", header[REPORTED])
      assert.equal('soaig-csp="/shop/csp-reports"', header["Reporting-Endpoints"])
      assert.is_nil(header[ENFORCED])
    end)

    it("asks for the reports in the old way over HTTP", function()
      local header = answer(prepare(), { scheme = "http" })
      assert.equal("default-src 'self'; report-uri /csp-reports", header[REPORTED])
      assert.is_nil(header["Reporting-Endpoints"])
    end)

    it("blocks when asked to", function()
      local header = answer(prepare({ mode = "block", reports = false }))
      assert.equal("default-src 'self'", header[ENFORCED])
      assert.is_nil(header[REPORTED])
      assert.is_nil(header["Reporting-Endpoints"])
    end)

    it("finds the path of the reports on any route", function()
      for _, case in ipairs({ { "/", 0, "" }, { "/a/b", 0, "" }, { "/shop", 5, "/shop" }, { "/shop/", 5, "/shop" },
        { "/a;b,c/d", 6, "/a%3Bb%2Cc" } }) do
        local header = answer(prepare(), { path = case[1], prefix_length = case[2] })
        assert.equal('soaig-csp="' .. case[3] .. '/csp-reports"', header["Reporting-Endpoints"])
      end
    end)

    it("keeps the policy of the service, or replaces it", function()
      local sent = { [ENFORCED] = "img-src *" }
      assert.same({ "img-src *", "default-src 'self'" },
        answer(prepare({ mode = "block", reports = false }), { sent = sent })[ENFORCED])
      assert.equal("default-src 'self'",
        answer(prepare({ mode = "block", reports = false, replace = true }), { sent = sent })[ENFORCED])
      -- A trial never takes a protection away.
      assert.equal("img-src *", answer(prepare({ replace = true }), { sent = sent })[ENFORCED])
    end)

    it("sends nothing for an empty policy", function()
      assert.same({}, answer(prepare({ policy = { ["upgrade-insecure-requests"] = false } })))
    end)

    it("asks for no report without a route", function()
      assert.equal("default-src 'self'", answer(prepare(), { without_route = true })[REPORTED])
    end)
  end)

  describe("reports", function()
    local function send(conf, blocked, changes)
      local options = {
        method = "POST", path = "/shop/csp-reports", prefix_length = 5, max_body_size = 1e6,
        headers = { ["Content-Type"] = "application/csp-report" },
        body = '{"csp-report":{"effective-directive":"img-src","disposition":"report","document-uri":"https://a.example/p?q","blocked-uri":"'
          .. blocked .. '"}}',
      }
      for name, value in pairs(changes or {}) do
        options[name] = value
      end
      options.var = { http_content_length = tostring(options.size or #options.body) }
      local request = helpers.context(options)
      plugin.access(conf)
      return request
    end

    it("counts them, and writes each source once an hour", function()
      local conf = prepare()
      local request = send(conf, "https://cdn.example/a.png")
      assert.equal(204, request.exited)
      assert.equal(1, #request.logs)
      assert.equal("csp: img-src would block https://cdn.example on https://a.example/p", request.logs[1].message)
      assert.same({ { directive = "img-src", blocked = "https://cdn.example", page = "https://a.example/p",
        disposition = "report" } }, request.ctx.soaig.annotations.csp)
      assert.equal(0, #send(conf, "https://cdn.example/b.png").logs)
      metrics.flush()
      assert.truthy(metrics.render():find(
        'soaig_csp_reports_total{workspace="default",route="orders",directive="img-src",disposition="report"} 2', 1, true))
    end)

    it("does not let a client fill the logs", function()
      local conf, lines = prepare(), 0
      for i = 1, 120 do
        lines = lines + #send(conf, "https://" .. i .. ".example").logs
      end
      assert.equal(100, lines)
    end)

    it("refuses what is not a report, or is too large", function()
      assert.equal(400, send(prepare(), "", { body = "{" }).exited)
      assert.equal(413, send(prepare(), "", { size = 300000 }).exited)
    end)

    it("leaves the other requests alone", function()
      assert.is_nil(send(prepare({ reports = false }), "data").exited)
      assert.is_nil(send(prepare(), "data", { method = "GET" }).exited)
      assert.is_nil(send(prepare(), "data", { path = "/shop/cart" }).exited)
      assert.is_nil(send(prepare(), "data", { headers = { ["Content-Type"] = "application/json" } }).exited)
    end)
  end)
end)
