package spec

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/soaig-org/soaig-marketplace/tests/stack"
)

const banning = `
services: [{name: api, host: echo, port: 8080}]
routes:
  - {name: open, service: api, hosts: [HOST], paths: [/open]}
  - {name: private, service: api, hosts: [HOST], paths: [/private]}
plugins:
  - {name: key, plugin: key-auth, route: private}
  - {name: firewall, plugin: waf, route: open, config: {mode: block}}
  - {name: ban, plugin: ban, config: {attacks: 2, private_addresses: true}}
`

func TestBan(t *testing.T) {
	host := stack.Workspace(t, banning)
	outcome := func(path string) string {
		_, body := stack.Send(t, host, "GET", path, "", nil)
		for _, code := range []string{"address_banned", "request_blocked", "unauthorized"} {
			if strings.Contains(body, `"`+code+`"`) {
				return code
			}
		}
		return ""
	}
	for range 2 {
		if got := outcome("/open?id=1%27%20OR%20%271%27=%271"); got != "request_blocked" {
			t.Fatalf("got %q", got)
		}
	}
	// On every route of the workspace, before the authentication.
	for _, path := range []string{"/open", "/private"} {
		if got := outcome(path); got != "address_banned" {
			t.Errorf("%s: got %q", path, got)
		}
	}

	var address string
	list := func() string {
		address = ""
		for _, item := range stack.Manage(t, "GET", "/v1/bans?workspace=testban", "", http.StatusOK)["items"].([]any) {
			address = item.(map[string]any)["address"].(string)
		}
		if address == "" {
			return "empty"
		}
		return "banned"
	}
	stack.Eventually(t, "banned", list)
	stack.Manage(t, "DELETE", "/v1/workspaces/testban/bans/"+url.PathEscape(address), "", http.StatusNoContent)
	if got := list(); got != "empty" {
		t.Errorf("the ban is still in the list")
	}
	stack.Eventually(t, "", func() string { return outcome("/open") })
	if got := outcome("/private"); got != "unauthorized" {
		t.Errorf("got %q", got)
	}
}

func TestBanOverTheLimit(t *testing.T) {
	host := stack.Workspace(t, stack.Plain+`
plugins:
  - {name: speed, plugin: rate-limiting, config: {by: ip, limits: [{window: day, limit: 1}]}}
  - {name: ban, plugin: ban, config: {refusals: 10, private_addresses: true}}
`)
	codes := map[int]int{}
	for range 15 {
		response, _ := stack.Send(t, host, "GET", "/", "", nil)
		codes[response.StatusCode]++
	}
	if codes[200] != 1 || codes[429] != 10 || codes[403] != 4 {
		t.Errorf("got %v, want 1 answer, 10 refusals, then a ban", codes)
	}
	stack.Eventually(t, "0 attacks, 10 refusals", func() string {
		for _, item := range stack.Manage(t, "GET", "/v1/bans?workspace=testbanoverthelimit", "", http.StatusOK)["items"].([]any) {
			ban := item.(map[string]any)
			return fmt.Sprintf("%v attacks, %v refusals", ban["attacks"], ban["refusals"])
		}
		return ""
	})
}

func TestRefusedSettings(t *testing.T) {
	stack.Refuses(t, "ban", map[string]string{
		`"config":{"never":["10.0.0.0/40"]}`:  "config.never.0",
		`"config":{"abuseipdb":{"score":90}}`: "config.abuseipdb",
		`"config":{"refusals":1}`:             "config.refusals",
	})
}
