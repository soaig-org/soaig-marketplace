--- Only lets Cloudflare in, and takes what it says of the visitor.
local ranges = require "plugins.cloudflare.ranges"
local soaig = require "soaig"

-- Before every plugin that reads the address or the country of the client.
local _M = { name = "cloudflare", version = "0.1.0", priority = 2200 }

function _M.prepare(config)
  local cloudflare, err = soaig.addresses.ranges(config.ranges or ranges)
  if not cloudflare then
    return nil, err
  end
  local never
  never, err = soaig.addresses.ranges(config.never or {})
  if not never then
    return nil, err
  end
  return { cloudflare = cloudflare, never = never }
end

local function is_within(list, text)
  local address = soaig.addresses.parse(text)
  return address ~= nil and soaig.addresses.within(list, address)
end

--- Tells whether Cloudflare sent the request. SOAIG_TRUSTED_PROXIES may have put the visitor
-- in place of Cloudflare, or Cloudflare in place of a load balancer.
local function is_from_cloudflare(conf)
  return is_within(conf.cloudflare, soaig.request.peer_ip()) or is_within(conf.cloudflare, soaig.request.ip())
end

--- Removes the headers that only Cloudflare may write.
local function forget_visitor()
  for name in pairs(soaig.request.headers()) do
    if name:find("^cf%-") or name == "true-client-ip" then
      soaig.request.clear_header(name)
    end
  end
end

local function learn_visitor()
  local address = soaig.request.header("cf-connecting-ip")
  if address then
    soaig.request.set_ip(address)
  end
  local country = soaig.request.header("cf-ipcountry")
  if country then
    -- T1 stands for Tor, which is not a country.
    soaig.request.annotate("country", country:match("^%u%u$") or "XX")
  end
  -- The number under which Cloudflare knows this request.
  soaig.request.annotate("cf_ray", soaig.request.header("cf-ray"))
end

function _M.access(conf)
  if is_from_cloudflare(conf) then
    return learn_visitor()
  end
  forget_visitor()
  if not is_within(conf.never, soaig.request.ip()) then
    return soaig.response.error(403, "forbidden", "This route is only available through Cloudflare.")
  end
end

return _M
