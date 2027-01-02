package spec

import (
	"net/http"
	"strings"
	"testing"

	"github.com/soaig-org/soaig-marketplace/tests/stack"
)

const site = `
services: [{name: echo, host: echo, port: 8080}]
routes:
  - {name: tried, service: echo, hosts: [HOST], paths: [/tried]}
  - {name: applied, service: echo, hosts: [HOST], paths: [/applied]}
plugins:
  - {name: closed, plugin: key-auth, service: echo}
  - {name: tried, plugin: csp, route: tried, config: {policy: {default-src: [self]}}}
  - {name: applied, plugin: csp, route: applied, config: {mode: block, reports: false, policy: {default-src: [none]}}}
`

func TestContentSecurityPolicy(t *testing.T) {
	host := stack.Workspace(t, site)

	// The refusals of the gateway have the policy too.
	tried, _ := stack.Send(t, host, "GET", "/tried/page", "", nil)
	want := "default-src 'self'; report-uri /tried/csp-reports"
	if got := tried.Header.Get("Content-Security-Policy-Report-Only"); got != want {
		t.Errorf("got the policy %q, want %q", got, want)
	}
	applied, _ := stack.Send(t, host, "GET", "/applied/page", "", nil)
	if got := applied.Header.Get("Content-Security-Policy"); got != "default-src 'none'" {
		t.Errorf("got the policy %q", got)
	}

	// A browser has no key.
	report := `{"csp-report":{"effective-directive":"img-src","blocked-uri":"https://cdn.example/a.png","disposition":"report"}}`
	headers := map[string]string{"Content-Type": "application/csp-report"}
	for path, status := range map[string]int{
		"/tried/csp-reports":   http.StatusNoContent,
		"/tried/other":         http.StatusUnauthorized,
		"/applied/csp-reports": http.StatusUnauthorized,
	} {
		if response, _ := stack.Send(t, host, "POST", path, report, headers); response.StatusCode != status {
			t.Errorf("%s: got %d, want %d", path, response.StatusCode, status)
		}
	}
	line := `soaig_csp_reports_total{workspace="testcontentsecuritypolicy",route="tried",directive="img-src",disposition="report"} 1`
	stack.Eventually(t, "counted", func() string {
		_, metrics := stack.Call(t, "GET", stack.Status+"/metrics", "", nil)
		if strings.Contains(metrics, line) {
			return "counted"
		}
		return "missing"
	})
}

func TestRefusedPolicies(t *testing.T) {
	policy := func(directives string) string { return `"service":"s","config":{"policy":{` + directives + `}}` }
	stack.Refuses(t, "csp", map[string]string{
		`"service":"s","config":{}`:                  "policy",
		policy(`"script-source":["self"]`):           "script-source",
		policy(`"script-src":["unsafe-inlined"]`):    "script-src",
		policy(`"script-src":["nonce-abc"]`):         "script-src",
		policy(`"img-src":["unsafe-inline"]`):        "img-src",
		policy(`"img-src":["none","self"]`):          "img-src",
		policy(`"img-src":["https://a.example; x"]`): "img-src",
		policy(`"img-src":[]`):                       "img-src",
		policy(`"sandbox":["allow-everything"]`):     "sandbox",
	})
}
