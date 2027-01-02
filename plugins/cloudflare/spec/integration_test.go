package spec

import (
	"strings"
	"testing"

	"github.com/soaig-org/soaig-marketplace/tests/stack"
)

// The tests call from a private network, which plays Cloudflare when `ranges` holds it.
const routes = `
services: [{name: echo, host: echo, port: 8080}]
routes:
  - {name: closed, service: echo, hosts: [HOST], paths: [/closed]}
  - {name: office, service: echo, hosts: [HOST], paths: [/office]}
  - {name: open, service: echo, hosts: [HOST], paths: [/open]}
  - {name: french, service: echo, hosts: [HOST], paths: [/french]}
  - {name: blocked, service: echo, hosts: [HOST], paths: [/blocked]}
plugins:
  - {name: closed, plugin: cloudflare, route: closed}
  - {name: office, plugin: cloudflare, route: office, config: {never: [0.0.0.0/0, "::/0"]}}
  - {name: open, plugin: cloudflare, route: open, config: {ranges: [0.0.0.0/0, "::/0"]}}
  - {name: french, plugin: cloudflare, route: french, config: {ranges: [0.0.0.0/0, "::/0"]}}
  - {name: countries, plugin: geoip, route: french, config: {allow: [FR], header_name: X-Country}}
  - {name: blocked, plugin: cloudflare, route: blocked, config: {ranges: [0.0.0.0/0, "::/0"]}}
  - {name: addresses, plugin: ip-restriction, route: blocked, config: {deny: [203.0.113.9]}}
`

func TestCloudflare(t *testing.T) {
	host := stack.Workspace(t, routes)
	visitor := func(address, country string) map[string]string {
		return map[string]string{"CF-Connecting-IP": address, "CF-IPCountry": country}
	}

	if response, body := stack.Send(t, host, "GET", "/closed", "", visitor("203.0.113.9", "FR")); response.StatusCode != 403 {
		t.Errorf("without Cloudflare: got %d, %s", response.StatusCode, body)
	}

	_, body := stack.Send(t, host, "GET", "/office", "", visitor("203.0.113.9", "FR"))
	received := stack.Decode(t, body).Headers
	if received["x-real-ip"] == "203.0.113.9" || received["cf-connecting-ip"] != "" || received["cf-ipcountry"] != "" {
		t.Errorf("an address that never goes through Cloudflare forged its headers: %v", received)
	}

	_, body = stack.Send(t, host, "GET", "/open", "", visitor("2001:db8::7", "FR"))
	received = stack.Decode(t, body).Headers
	if received["x-real-ip"] != "2001:db8::7" || received["cf-ipcountry"] != "FR" {
		t.Errorf("the service does not know the visitor: %v", received)
	}
	if strings.Contains(received["x-forwarded-for"], "2001:db8::7") {
		t.Errorf("X-Forwarded-For holds another address than the one that connected: %v", received)
	}

	if response, _ := stack.Send(t, host, "GET", "/blocked", "", visitor("203.0.113.9", "FR")); response.StatusCode != 403 {
		t.Errorf("ip-restriction does not see the visitor: got %d", response.StatusCode)
	}
}

// The country of Cloudflare comes first, then the one of the address of the visitor.
func TestCountryOfTheVisitor(t *testing.T) {
	host := stack.Workspace(t, routes)
	for _, test := range []struct {
		address, country string
		want             int
	}{
		{"8.8.8.8", "FR", 200},
		{"203.0.113.9", "US", 403},
		{"8.8.8.8", "XX", 403},
	} {
		response, body := stack.Send(t, host, "GET", "/french", "",
			map[string]string{"CF-Connecting-IP": test.address, "CF-IPCountry": test.country})
		if response.StatusCode != test.want {
			t.Errorf("%v: got %d, %s", test, response.StatusCode, body)
		}
	}
}

func TestRefusedSettings(t *testing.T) {
	stack.Refuses(t, "cloudflare", map[string]string{
		`"config":{"never":["office"]}`: "config.never.0",
		`"config":{"ranges":[]}`:        "config.ranges",
		`"config":{"allow":["FR"]}`:     "allow",
	})
}
