--- Reads what browsers send when a policy blocks something, or would block it. Anybody can
-- send such a report: nothing of it is trusted, and the result is short and printable.
local cjson = require "cjson.safe"

local _M = {}

-- Chromium groups its reports, up to 100.
local MAX_REPORTS = 100
local MAX_TEXT = 200

-- Directives that a browser names in a report. Another name would be a label of its own in
-- the metrics, for each text that a client makes up.
local DIRECTIVES = {}
for name in ([[default-src script-src script-src-elem script-src-attr style-src style-src-elem style-src-attr
  img-src font-src connect-src media-src frame-src worker-src child-src manifest-src object-src base-uri form-action
  frame-ancestors]]):gmatch("%S+") do
  DIRECTIVES[name] = true
end

local function text(value)
  return type(value) == "string" and value:sub(1, MAX_TEXT):gsub("[^\33-\126]", "_") or ""
end

-- What a report names when nothing was loaded from an address.
local WORDS = { inline = true, eval = true, ["wasm-eval"] = true }

--- What to add to the policy to allow this address: its scheme and host. The rest may hold
-- secrets. Browsers write "data" for an address in the page, and the policy "data:".
local function source_of(url)
  if WORDS[url] then
    return url
  end
  local scheme = url:match("^(%a[%w+.-]*):") or url:match("^%a+$")
  return url:match("^%a[%w+.-]*://[^/?#]*") or scheme and scheme .. ":" or ""
end

--- Address of a page without what may hold a secret.
local function page_of(url)
  return url:match("^[^?#]*")
end

--- Extensions of the browser add their own scripts to the pages: no policy has to allow them.
local function is_extension(url)
  return url:match("^[%a-]*"):find("%-extension$") ~= nil
end

--- `disposition` is "enforce" or "report". Some browsers leave it out.
local function describe(directive, blocked, page, file, disposition)
  blocked, file = text(blocked), text(file)
  -- Older browsers add the sources of the directive after its name.
  directive = text(directive):match("^[%a-]+")
  if not DIRECTIVES[directive] or is_extension(blocked) or is_extension(file) then
    return nil
  end
  return {
    directive = directive,
    blocked = source_of(blocked),
    page = page_of(text(page)),
    disposition = disposition == "report" and "report" or "enforce",
  }
end

--- A report of `report-uri`, the only one in older browsers.
local function read_old(report)
  return describe(report["effective-directive"] or report["violated-directive"], report["blocked-uri"],
    report["document-uri"], report["source-file"], report.disposition)
end

--- A report of `report-to`, see https://www.w3.org/TR/reporting-1/.
local function read_new(report)
  local body = type(report) == "table" and report.type == "csp-violation" and report.body
  return type(body) == "table"
    and describe(body.effectiveDirective, body.blockedURL, body.documentURL, body.sourceFile, body.disposition) or nil
end

--- Whether the type of a body is the one of the reports.
function _M.is_report(content_type)
  local media_type = (content_type or ""):lower():match("^[^;%s]*")
  return media_type == "application/csp-report" or media_type == "application/reports+json"
end

--- Returns what was blocked, as a list of { directive, blocked, page, disposition }, or nil when
-- the body is not a report.
function _M.read(body)
  local document = cjson.decode(body)
  if type(document) ~= "table" then
    return nil
  end
  if type(document["csp-report"]) == "table" then
    return { read_old(document["csp-report"]) }
  end
  local found = {}
  for i = 1, math.min(#document, MAX_REPORTS) do
    found[#found + 1] = read_new(document[i])
  end
  return found
end

return _M
