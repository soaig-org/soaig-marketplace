local freshness = require "plugins.response-cache.freshness"
local metrics = require "soaig.metrics"
local plugin = require "plugins.response-cache.handler"

describe("response-cache", function()
  local conf

  before_each(function()
    conf = {
      _id = "p1", ttl = 60, per_client = true, vary_headers = {}, max_bytes = 1000, generation = 1, rules = {},
      ignore_query_names = {}, not_found_ttl = 0, server_error_ttl = 0, options_ttl = 0,
    }
    plugin.prepare(conf)
  end)
  after_each(helpers.reset)

  --- Plays a whole request. The service answers `options.answer`, with `options.gives`
  -- as headers. Returns the body that the client receives, and the request.
  local function ask(options)
    options = options or {}
    options.var = { http_host = "api.com", http_content_length = options.content_length, args = options.query }
    local request = helpers.context(options)
    local ctx = request.ctx.soaig
    ctx.credential = options.credential
    plugin.access(conf)
    local body = request.body()
    local observer = not options.refused and (ctx.observers or {})[1]
    if observer then
      observer.head(options.gives_status or 200, options.gives or {})
    end
    plugin.header_filter(conf)
    if not request.exited then
      body = options.answer or "fresh"
      if observer then
        observer.chunk(body, true)
      end
    end
    plugin.log(conf)
    return body, request
  end

  local ANN = { id = "c1", groups = { "gold" } }

  it("answers in place of the service", function()
    local body, request = ask({ answer = "first" })
    assert.equal("first", body)
    assert.equal("Soaig; fwd=miss; stored", request.header["Cache-Status"])
    assert.equal("miss", request.ctx.soaig.annotations.cache)

    body, request = ask({ answer = "second" })
    assert.equal("first", body)
    assert.equal("Soaig; hit", request.header["Cache-Status"])
    assert.equal("hit", request.ctx.soaig.annotations.cache)
    metrics.flush()
    assert.matches('soaig_cache_requests_total{workspace="default",route="orders",result="hit"} 1', metrics.render(), 1, true)
  end)

  it("never gives a client the answer of another", function()
    local clients = {
      {}, { consumer = ANN }, { consumer = { id = "c2", groups = { "gold" } } }, { consumer = { id = "c1", groups = {} } },
      { headers = { Authorization = "Bearer a" } }, { headers = { Authorization = "Bearer b" } },
      { headers = { Cookie = "session=1" } }, { consumer = ANN, headers = { Authorization = "Bearer a" } },
      { credential = { proof = "a" } }, { credential = { proof = "b" } }, { consumer = ANN, credential = { proof = "a" } },
    }
    for round = 1, 2 do
      for i, client in ipairs(clients) do
        client.answer = round == 1 and "for " .. i or "wrong"
        local body = ask(client)
        assert.equal("for " .. i, body)
      end
    end
  end)

  it("shares the answers when it is told to", function()
    conf.per_client = false
    ask({ consumer = ANN, answer = "all" })
    assert.equal("all", (ask({ headers = { Authorization = "Bearer b" } })))
  end)

  it("separates the headers that it is given", function()
    conf.vary_headers = { "X-Tenant" }
    ask({ headers = { ["X-Tenant"] = "a" }, answer = "a" })
    assert.equal("a", (ask({ headers = { ["X-Tenant"] = "a" } })))
    assert.equal("fresh", (ask({ headers = { ["X-Tenant"] = "b" } })))
    assert.equal("fresh", (ask({ answer = "fresh" })))
  end)

  it("forgets everything with a new generation", function()
    ask({ answer = "old" })
    conf.generation = 2
    assert.equal("fresh", (ask()))
  end)

  it("forgets what a client changed", function()
    ask({ answer = "old" })
    ask({ method = "PUT", gives_status = 409 })
    assert.equal("old", (ask()))
    local _, request = ask({ method = "PUT", gives_status = 204 })
    assert.is_nil(request.header["Cache-Status"])
    assert.equal("fresh", (ask()))
  end)

  it("leaves the other requests alone", function()
    ask({ answer = "kept" })
    for _, options in ipairs({
      { method = "HEAD" }, { method = "OPTIONS" }, { content_length = "2", body = "{}" }, { headers = { Upgrade = "websocket" } },
    }) do
      local body, request = ask(options)
      assert.equal("fresh", body)
      assert.is_nil(request.header["Cache-Status"])
      assert.is_nil(request.ctx.soaig.annotations)
    end
  end)

  it("does not keep what another plugin refused", function()
    local _, request = ask({ refused = true })
    assert.is_nil(request.header["Cache-Status"])
    assert.equal("fresh", (ask()))
  end)

  it("says when an answer is not kept", function()
    local _, request = ask({ gives = { ["cache-control"] = "no-store" } })
    assert.equal("Soaig; fwd=miss", request.header["Cache-Status"])
    _, request = ask({ gives = { ["content-length"] = "1001" } })
    assert.equal("Soaig; fwd=miss", request.header["Cache-Status"])
  end)

  it("keeps an answer for the forced duration", function()
    local gives = { ["cache-control"] = "max-age=0" }
    ask({ gives = gives })
    assert.equal("not kept", (ask({ gives = gives, answer = "not kept" })))
    conf.force_ttl = true
    ask({ gives = gives, answer = "kept" })
    assert.equal("kept", (ask({ gives = gives })))
  end)

  local function rules(list)
    conf.rules = list
    plugin.prepare(conf)
  end

  local ACCOUNT = { { field = "REQUEST_FILENAME", operator = "starts_with", values = { "/account" } } }

  it("goes around the cache when a rule says so", function()
    ask({ path = "/account", answer = "kept before the rule" })
    rules({ { name = "private", conditions = ACCOUNT, cache = false } })
    for _ = 1, 2 do
      local body, request = ask({ path = "/account" })
      assert.equal("fresh", body)
      assert.equal("Soaig; fwd=bypass", request.header["Cache-Status"])
      assert.same({ cache_rule = "private" }, request.ctx.soaig.annotations)
    end
    ask({ path = "/other", answer = "first" })
    assert.equal("first", (ask({ path = "/other" })))
  end)

  it("still forgets what a client changed where a rule goes around the cache", function()
    ask({ path = "/account", answer = "old" })
    rules({ { name = "private", conditions = ACCOUNT, cache = false } })
    ask({ path = "/account", method = "PUT", gives_status = 204 })
    rules({})
    assert.equal("fresh", (ask({ path = "/account" })))
  end)

  it("follows the duration of the rule", function()
    rules({ { name = "never", conditions = ACCOUNT, cache = true, ttl = 0 }, { name = "rest", conditions = {}, cache = true } })
    local _, request = ask({ path = "/account" })
    assert.equal("Soaig; fwd=miss", request.header["Cache-Status"])
    _, request = ask({ path = "/other" })
    assert.equal("Soaig; fwd=miss; stored", request.header["Cache-Status"])
    assert.equal("rest", request.ctx.soaig.annotations.cache_rule)
  end)

  it("never keeps what the service forbids, whatever the rule", function()
    rules({ { name = "all", conditions = {}, cache = true, ttl = 600 } })
    ask({ gives = { ["cache-control"] = "private" } })
    assert.equal("fresh", (ask()))
  end)

  it("ignores the parameters that do not change the answer", function()
    conf.ignore_query_names = { "utm_*" }
    plugin.prepare(conf)
    ask({ query = "page=1&utm_source=a", answer = "page 1" })
    assert.equal("page 1", (ask({ query = "utm_campaign=b&page=1" })))
    assert.equal("page 1", (ask({ query = "page=1" })))
    assert.equal("fresh", (ask({ query = "page=2" })))
  end)

  it("keeps an error for its own duration, or less when the service says so", function()
    conf.not_found_ttl, conf.server_error_ttl = 10, 2
    local function seconds(status, headers, rule_ttl)
      return freshness.seconds(conf, "GET", { status = status, headers = headers or {} }, rule_ttl)
    end
    for status, want in pairs({ [404] = 10, [410] = 10, [500] = 2, [502] = 2, [503] = 2, [504] = 2, [401] = 0, [403] = 0, [429] = 0, [501] = 0 }) do
      assert.equal(want, seconds(status))
      assert.equal(want, seconds(status, {}, 600))
      assert.equal(want, seconds(status, { ["cache-control"] = "max-age=600" }))
    end
    assert.equal(4, seconds(404, { ["cache-control"] = "max-age=4" }))
    assert.equal(0, seconds(404, { ["cache-control"] = "no-cache" }))
    assert.equal(0, seconds(404, { ["set-cookie"] = "a=1" }))
    conf.force_ttl = true
    assert.equal(10, seconds(404, { ["cache-control"] = "max-age=4" }))
    assert.equal(0, seconds(404, { ["cache-control"] = "no-store" }))
  end)

  it("gives an error again with its status, until somebody creates the object", function()
    ask({ gives_status = 404 })
    assert.equal("found", (ask({ answer = "found" })))
    conf.generation = 2
    conf.not_found_ttl = 10
    ask({ gives_status = 404, answer = "missing" })
    local body, request = ask()
    assert.equal("missing", body)
    assert.equal(404, request.exited)
    ask({ method = "PUT", gives_status = 201 })
    assert.equal("found", (ask({ answer = "found" })))
  end)

  it("keeps the answers to OPTIONS apart, by site and by what it asks", function()
    conf.options_ttl = 30
    local function preflight(origin, method, headers)
      return { method = "OPTIONS", gives_status = 204, answer = "for " .. origin .. method .. (headers or ""), headers = {
        Origin = origin, ["Access-Control-Request-Method"] = method, ["Access-Control-Request-Headers"] = headers,
      } }
    end
    ask({ answer = "a page" })
    for _, asked in ipairs({ { "a", "PUT" }, { "b", "PUT" }, { "a", "DELETE" }, { "a", "PUT", "x-a" } }) do
      local first = preflight(unpack(asked))
      assert.equal(first.answer, (ask(first)))
      local again = preflight(unpack(asked))
      again.answer = "wrong"
      local body, request = ask(again)
      assert.equal(first.answer, body)
      assert.equal(204, request.exited)
    end
    assert.equal("a page", (ask()))
  end)

  it("gives its own duration to an answer to OPTIONS", function()
    conf.options_ttl = 30
    local function seconds(status, headers)
      return freshness.seconds(conf, "OPTIONS", { status = status, headers = headers or {} }, 600)
    end
    assert.equal(30, seconds(200))
    assert.equal(30, seconds(204))
    assert.equal(90, seconds(204, { ["cache-control"] = "max-age=90" }))
    assert.equal(0, seconds(301))
    assert.equal(0, seconds(404))
  end)

  it("forces the duration, never the right to keep", function()
    local function seconds(headers, status)
      return freshness.seconds({ ttl = 60, force_ttl = true }, "GET", { status = status or 200, headers = headers })
    end
    for _, value in ipairs({ "public", "max-age=5", "s-maxage=900", "no-cache", "max-age=0, must-revalidate" }) do
      assert.equal(60, seconds({ ["cache-control"] = value }))
    end
    assert.equal(60, seconds({ expires = "0" }))
    assert.equal(60, seconds({ ["cache-control"] = "max-age=5", age = "7" }))
    for _, value in ipairs({ "no-store", "no-cache, no-store, max-age=0", "private, max-age=60" }) do
      assert.equal(0, seconds({ ["cache-control"] = value }))
    end
    assert.equal(0, seconds({ ["set-cookie"] = "a=1" }))
    assert.equal(0, seconds({ ["content-type"] = "text/event-stream" }))
    assert.equal(0, seconds({}, 500))
  end)

  it("follows what the service says of its answers", function()
    local function seconds(headers, status)
      return freshness.seconds({ ttl = 60 }, "GET", { status = status or 200, headers = headers })
    end
    assert.equal(60, seconds({}))
    assert.equal(60, seconds({ ["cache-control"] = "public" }))
    assert.equal(60, seconds({}, 301))
    assert.equal(0, seconds({}, 404))
    assert.equal(5, seconds({ ["cache-control"] = "public, max-age=5" }))
    assert.equal(9, seconds({ ["cache-control"] = 'Max-Age=5, S-MaxAge="9"' }))
    assert.equal(9, seconds({ ["cache-control"] = { "max-age=5", "s-maxage=9" } }))
    assert.equal(3, seconds({ ["cache-control"] = "max-age=5", age = "2" }))
    assert.equal(0, seconds({ ["cache-control"] = "max-age=5", age = "7" }))
    assert.equal(0, seconds({ ["cache-control"] = "max-age=soon" }))
    assert.equal(30, seconds({ expires = ngx.http_time(ngx.time() + 30) }))
    assert.equal(0, seconds({ expires = "0" }))
    for _, value in ipairs({ "no-store", "no-cache", "private, max-age=60", 'private="x-a", max-age=60' }) do
      assert.equal(0, seconds({ ["cache-control"] = value }))
    end
    assert.equal(0, seconds({ ["set-cookie"] = "a=1", ["cache-control"] = "max-age=60" }))
    assert.equal(0, seconds({ ["content-type"] = "text/event-stream; charset=utf-8" }))
  end)
end)
