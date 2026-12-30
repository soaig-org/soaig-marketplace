package spec

import (
	"testing"
	"time"

	"github.com/soaig-org/soaig-marketplace/tests/stack"
)

// The gateways tell the control plane where the requests come from.
func TestTrafficByCountry(t *testing.T) {
	host := stack.Workspace(t, `
services: [{name: echo, host: echo, port: 8080}]
routes:
  - {name: open, service: echo, hosts: [HOST], paths: [/open]}
  - {name: french, service: echo, hosts: [HOST], paths: [/french]}
  - {name: silent, service: echo, hosts: [HOST], paths: [/silent]}
plugins:
  - {name: open, plugin: geoip, route: open}
  - {name: french, plugin: geoip, route: french, config: {allow: [FR]}}
`)
	for _, path := range []string{"/open", "/french", "/silent"} {
		stack.Send(t, host, "GET", path, "", nil)
	}
	var got []any
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
		for _, item := range stack.Manage(t, "GET", "/v1/traffic/countries", "", 200)["items"].([]any) {
			traffic := item.(map[string]any)
			if traffic["workspace"] != "testtrafficbycountry" {
				continue
			}
			got = append(got, traffic)
			// The private network of the tests has no country.
			if traffic["country"] == "XX" && traffic["requests"] == 2.0 {
				return
			}
		}
	}
	t.Errorf("got %v", got)
}

func TestCountries(t *testing.T) {
	host := stack.Workspace(t, `
services: [{name: echo, host: echo, port: 8080}]
routes:
  - {name: private, service: echo, hosts: [HOST], paths: [/private]}
  - {name: french, service: echo, hosts: [HOST], paths: [/french]}
  - {name: partner, service: echo, hosts: [HOST], paths: [/partner]}
plugins:
  # The tests run on a private network: stack.sh tries real countries.
  - {name: private, plugin: geoip, route: private, config: {allow: [XX], header_name: X-Country}}
  - {name: french, plugin: geoip, route: french, config: {allow: [FR]}}
  - {name: partner, plugin: geoip, route: partner, config: {allow: [FR], never: [0.0.0.0/0]}}
`)
	for path, want := range map[string]int{"/french": 403, "/partner": 200} {
		if response, body := stack.Send(t, host, "GET", path, "", nil); response.StatusCode != want {
			t.Errorf("%s: got %d, %s", path, response.StatusCode, body)
		}
	}
	_, private := stack.Send(t, host, "GET", "/private", "", map[string]string{"X-Country": "FR"})
	if country := stack.Decode(t, private).Headers["x-country"]; country != "XX" {
		t.Errorf("got the country %q", country)
	}
}

func TestRefusedSettings(t *testing.T) {
	stack.Refuses(t, "geoip", map[string]string{
		`"config":{"deny":["UK"]}`:                   "config.deny.0: 'UK' is not valid country: the code of this country is GB",
		`"config":{"allow":["fr"]}`:                  "config.allow.0: 'fr' is not valid country: the code of this country is FR",
		`"config":{"allow":["FR","EU"]}`:             "config.allow.1: 'EU' is not valid country: two letters are expected",
		`"config":{"allow":["?"]}`:                   "config.allow.0",
		`"config":{"allow":[1]}`:                     "config.allow.0",
		`"config":{"header_name":"X-Forwarded-For"}`: "config.header_name",
	})
}
