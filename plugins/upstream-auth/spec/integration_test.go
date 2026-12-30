package spec

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/interop/grpc_testing"
	"google.golang.org/grpc/metadata"

	"github.com/soaig-org/soaig-marketplace/tests/stack"
)

const accounts = `
services:
  - {name: token, host: echo, port: 8080}
  - {name: query, host: echo, port: 8080}
  - {name: password, host: echo, port: 8080}
  - {name: oauth, host: echo, port: 8080}
  - {name: form, host: echo, port: 8080}
  - {name: refused, host: echo, port: 8080}
  - {name: calls, protocol: grpc, host: GRPC_NAME, port: GRPC_PORT}
routes:
  - {name: token, service: token, hosts: [HOST], paths: [/token]}
  - {name: query, service: query, hosts: [HOST], paths: [/query]}
  - {name: password, service: password, hosts: [HOST], paths: [/password]}
  - {name: oauth, service: oauth, hosts: [HOST], paths: [/oauth]}
  - {name: form, service: form, hosts: [HOST], paths: [/form]}
  - {name: refused, service: refused, hosts: [HOST], paths: [/refused]}
  - {name: calls, service: calls, hosts: [HOST], paths: [/grpc.testing.TestService]}
consumers: [{name: ann}]
plugins:
  - {name: key, plugin: key-auth}
  - {name: token, plugin: upstream-auth, service: token, config: {secret: saas, header_name: X-Token}}
  - {name: query, plugin: upstream-auth, service: query, config: {secret: saas, query_name: api_key, hide_client: false}}
  - {name: password, plugin: upstream-auth, service: password, config: {secret: saas, username: bot}}
  - name: oauth
    plugin: upstream-auth
    service: oauth
    config: {secret: saas, oauth2: {token_url: "http://echo:8080/oauth/token", client_id: "app:1", scopes: [read, write]}}
  - name: form
    plugin: upstream-auth
    service: form
    config: {secret: saas, oauth2: {token_url: "http://echo:8080/oauth/token", client_id: app2, client_authentication: body}}
  - name: refused
    plugin: upstream-auth
    service: refused
    config: {secret: saas, oauth2: {token_url: "http://echo:8080/status/401", client_id: app}}
  - {name: calls, plugin: upstream-auth, service: calls, config: {secret: saas}}
`

func TestUpstreamAuth(t *testing.T) {
	saas := stack.Secret(t, "testupstreamauth", "saas")
	name, port, _ := serveGRPC(t, &callee{canceled: make(chan struct{}, 1)})
	host := stack.Workspace(t, strings.NewReplacer("GRPC_NAME", name, "GRPC_PORT", port).Replace(accounts))
	key := stack.Manage(t, "POST", "/v1/workspaces/testupstreamauth/keys", `{"name":"ann","consumer":"ann"}`, 201)["key"].(string)
	stack.Settle(t)
	ask := func(path string) (*http.Response, string) {
		return stack.Send(t, host, "GET", path, "", map[string]string{"X-API-Key": key, "Authorization": "Bearer mine", "Cookie": "a=1"})
	}
	// The gateway reads its secrets again every 10 seconds.
	deadline := time.Now().Add(20 * time.Second)
	response, body := ask("/token/session")
	for response.StatusCode == http.StatusServiceUnavailable && time.Now().Before(deadline) {
		time.Sleep(250 * time.Millisecond)
		response, body = ask("/token/session")
	}

	received := stack.Decode(t, body)
	if received.Headers["x-token"] != saas || response.Header.Get("Set-Cookie") != "" {
		t.Errorf("got %v %s", response.Header, body)
	}
	for _, name := range []string{"authorization", "cookie", "x-api-key", "x-forwarded-for", "x-consumer-name"} {
		if value, found := received.Headers[name]; found {
			t.Errorf("the service received %s: %s", name, value)
		}
	}
	_, body = ask("/query/items?page=2&api_key=mine")
	if e := stack.Decode(t, body); !strings.Contains(e.URI, "api_key="+saas) || !strings.Contains(e.URI, "page=2") ||
		strings.Contains(e.URI, "mine") || e.Headers["x-consumer-name"] != "ann" {
		t.Errorf("got %s", body)
	}
	_, body = ask("/password/")
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, stack.Gateway, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.SetBasicAuth("bot", saas)
	if e := stack.Decode(t, body); e.Headers["authorization"] != request.Header.Get("Authorization") {
		t.Errorf("got %s", body)
	}
	for path, want := range map[string]string{"/oauth/": "Bearer app:1:" + saas + ":read+write:", "/form/": "Bearer app2:" + saas + "::"} {
		if _, body := ask(path); !strings.HasPrefix(stack.Decode(t, body).Headers["authorization"], want) {
			t.Errorf("got %s, want %s", body, want)
		}
	}
	if response, body := ask("/refused/"); response.StatusCode != http.StatusServiceUnavailable || !strings.Contains(body, "service_credentials_unavailable") {
		t.Errorf("got %d %s", response.StatusCode, body)
	}
	answer, err := dialGateway(t, host).UnaryCall(metadata.AppendToOutgoingContext(t.Context(), "x-api-key", key), &grpc_testing.SimpleRequest{})
	if err != nil || answer.GetOauthScope() != "Bearer "+saas || answer.GetUsername() != "" {
		t.Errorf("got %v, %v", answer, err)
	}
}

func TestRefusedSettings(t *testing.T) {
	stack.Refuses(t, "upstream-auth", map[string]string{
		`"service":"s","config":{"secret":"../other/key"}`:                                                        "config.secret",
		`"service":"s","config":{"secret":"s","header_name":"Host"}`:                                              "config.header_name",
		`"service":"s","config":{"secret":"s","username":"a","query_name":"b"}`:                                   "config.query_name",
		`"service":"s","config":{"secret":"s","query_name":"b","scheme":"c"}`:                                     "config.scheme",
		`"service":"s","config":{"secret":"s","username":"a","oauth2":{"token_url":"https://a","client_id":"b"}}`: "config.oauth2",
	})
}
