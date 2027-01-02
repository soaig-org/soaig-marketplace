--- Writes the Content Security Policy of a website, and receives what browsers say of it.
local policy = require "plugins.csp.policy"
local reports = require "plugins.csp.reports"
local soaig = require "soaig"

-- Browsers send their reports without the key of a client: before the authentication, and
-- after the plugins that refuse an address.
local _M = { name = "csp", version = "0.1.0", priority = 1860 }

local HEADERS = { block = "Content-Security-Policy", report = "Content-Security-Policy-Report-Only" }
local REPORTS_PATH = "/csp-reports"
local MAX_REPORT_SIZE = 256 * 1024
local HOUR = 3600
-- Anybody can send reports: they must not fill the logs.
local MAX_LINES = 100

local REPORTS = "soaig_csp_reports_total"
soaig.metrics.define(REPORTS, "counter", "What browsers blocked, or would block, because of a Content Security Policy.")
local logged = soaig.memory("csp")

function _M.prepare(config)
  return {
    header = HEADERS[config.mode],
    policy = policy.write(config.policy),
    replace = config.replace,
    reports = config.reports,
  }
end

-- access --------------------------------------------------------------------

local function count(report)
  local route = soaig.route.get()
  soaig.metrics.inc(REPORTS, soaig.metrics.labels({
    { "workspace", route.workspace }, { "route", route.name }, { "directive", report.directive },
    { "disposition", report.disposition },
  }))
end

--- Writes each blocked source once an hour, with one of the pages that ask for it.
local function write(conf, report)
  local lines = conf._id .. ":lines"
  if (logged.get(lines) or 0) >= MAX_LINES then
    return
  end
  local key = table.concat({ conf._id, report.directive, report.disposition, report.blocked }, ":")
  if logged.add(key, 1, HOUR) ~= 1 then
    return
  end
  logged.add(lines, 1, HOUR)
  soaig.log.warn("csp: ", report.directive, report.disposition == "enforce" and " blocks " or " would block ",
    report.blocked, " on ", report.page)
end

--- Receives the reports of a browser. The service never sees them.
function _M.access(conf)
  if not conf.reports or soaig.request.method() ~= "POST" or soaig.request.route_path() ~= REPORTS_PATH
    or not reports.is_report(soaig.request.header("content-type")) then
    return
  end
  local size = soaig.request.body_size()
  if not size or size > MAX_REPORT_SIZE then
    return soaig.response.error(413, "request_too_large", "The report is too large.")
  end
  local found = reports.read(soaig.request.body() or "")
  if not found then
    return soaig.response.error(400, "invalid_report", "The body is not a report of a browser.")
  end
  for _, report in ipairs(found) do
    count(report)
    write(conf, report)
  end
  soaig.request.annotate("csp", found)
  return soaig.response.exit(204)
end

-- header_filter -------------------------------------------------------------

--- Path where the browser sends its reports: the one of the route comes first, or the
-- request would go to another one. A policy ends at a ";" or a ",".
local function reports_path()
  local path, rest = soaig.request.path(), soaig.request.route_path()
  local route = path:sub(-#rest) == rest and path:sub(1, -#rest - 1) or path
  return (route:gsub("[;,]", { [";"] = "%3B", [","] = "%2C" })) .. REPORTS_PATH
end

function _M.header_filter(conf)
  -- Nothing but an option that is turned off.
  if conf.policy == "" then
    return
  end
  if conf.replace then
    soaig.response.set_header(conf.header, nil)
  end
  -- A request without route has nowhere to send its reports.
  if not conf.reports or not soaig.route.get() then
    return soaig.response.add_header(conf.header, conf.policy)
  end
  local path = reports_path()
  local value = conf.policy .. "; report-uri " .. path
  -- Browsers that know `report-to` ignore `report-uri`, even over HTTP, where they also
  -- ignore Reporting-Endpoints: no report would come.
  if soaig.request.scheme() == "https" then
    soaig.response.add_header("Reporting-Endpoints", 'soaig-csp="' .. path .. '"')
    value = value .. "; report-to soaig-csp"
  end
  soaig.response.add_header(conf.header, value)
end

return _M
