package spec

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/soaig-org/soaig-marketplace/tests/stack"
)

const models = `
services: [{name: llm, host: echo, port: 8080, path: /llm/v1}]
routes:
  - {name: openai, service: llm, hosts: [HOST], paths: [/openai]}
  - {name: anthropic, service: llm, hosts: [HOST], paths: [/anthropic]}
consumers: [{name: ann}, {name: bob}]
plugins:
  - {name: key, plugin: key-auth, config: {header_names: [Authorization, X-API-Key]}}
  - {name: metrics, plugin: prometheus, config: {per_consumer: true}}
  - {name: openai, plugin: llm-proxy, route: openai, config: {format: openai, secret: provider, aliases: {fast: small-1}}}
  - {name: anthropic, plugin: llm-proxy, route: anthropic, config: {format: anthropic, secret: provider}}
  - name: budget
    plugin: token-budget
    service: llm
    config: {budgets: [{window: month, tokens: 250}], weights: {cached_input: 0.5}, expected_output: 0}
`

func TestModels(t *testing.T) {
	providerKey := stack.Secret(t, "testmodels", "provider")
	host := stack.Workspace(t, models)
	keys := map[string]string{}
	for _, consumer := range []string{"ann", "bob"} {
		created := stack.Manage(t, "POST", "/v1/workspaces/testmodels/keys", `{"name":"`+consumer+`","consumer":"`+consumer+`"}`, 201)
		keys[consumer] = created["key"].(string)
	}
	stack.Settle(t)
	ask := func(consumer, path, body string) (*http.Response, string) {
		return stack.Send(t, host, "POST", path, body, map[string]string{"Authorization": "Bearer " + keys[consumer]})
	}

	// The gateway reads its secrets again every 10 seconds.
	deadline := time.Now().Add(20 * time.Second)
	response, body := ask("ann", "/openai/chat/completions", `{"tools":[],"model":"fast","stream":true}`)
	for response.StatusCode == http.StatusServiceUnavailable && time.Now().Before(deadline) {
		time.Sleep(250 * time.Millisecond)
		response, body = ask("ann", "/openai/chat/completions", `{"tools":[],"model":"fast","stream":true}`)
	}
	headers, sent := stack.Received(t, body)
	if headers["Authorization"] != "Bearer "+providerKey {
		t.Errorf("the provider received %v", headers)
	}
	for _, name := range []string{"X-Forwarded-For", "X-Real-Ip", "X-Consumer-Id", "X-Consumer-Name"} {
		if value, found := headers[name]; found {
			t.Errorf("the provider received %s: %s", name, value)
		}
	}
	if want := `{"stream_options":{"include_usage":true},"tools":[],"model":"small-1","stream":true}`; sent != want {
		t.Errorf("the provider received %s", sent)
	}
	if strings.Contains(body, "prompt_tokens") || !strings.HasSuffix(body, "data: [DONE]\n\n") {
		t.Errorf("the client received %s", body)
	}

	// Each call counts 60 new tokens, 40 cached ones for half and 10 written: 90.
	for _, path := range []string{"/anthropic/messages", "/openai/chat/completions"} {
		if response, body := ask("ann", path, `{"model":"large-1","stream":true}`); response.StatusCode != http.StatusOK {
			t.Fatalf("%s: got %d %s", path, response.StatusCode, body)
		} else if headers, _ := stack.Received(t, body); path == "/anthropic/messages" && headers["X-Api-Key"] != providerKey {
			t.Errorf("the provider received %v", headers)
		}
	}
	response, body = ask("ann", "/anthropic/messages", `{"model":"large-1"}`)
	if response.StatusCode != http.StatusTooManyRequests || !strings.Contains(body, "token_budget_exceeded") || response.Header.Get("X-Should-Retry") != "false" {
		t.Errorf("got %d %s", response.StatusCode, body)
	}

	response, body = stack.Send(t, host, "GET", "/openai/token-budget", "", map[string]string{"Authorization": "Bearer " + keys["ann"]})
	if response.StatusCode != http.StatusOK || !strings.Contains(body, `"used":270`) || !strings.Contains(body, `"remaining":0`) {
		t.Errorf("got %d %s", response.StatusCode, body)
	}

	// The budget of ann is not the one of bob.
	if response, body := ask("bob", "/openai/chat/completions", `{"model":"large-1"}`); response.StatusCode != http.StatusOK {
		t.Errorf("got %d %s", response.StatusCode, body)
	}
	if response, body := stack.Send(t, host, "GET", "/openai/files", "", map[string]string{"X-API-Key": keys["bob"]}); response.StatusCode != http.StatusNotFound {
		t.Errorf("got %d %s", response.StatusCode, body)
	}

	stack.WaitForMetrics(t, `soaig_llm_tokens_total{workspace="testmodels",service="llm",route="anthropic",consumer="ann",model="large-1",type="cached_input"} 40`)
}

// An agent often sends more than the 16 KB that nginx keeps in memory by default.
func TestLargePrompt(t *testing.T) {
	host := stack.Workspace(t, `
services: [{name: llm, host: echo, port: 8080, path: /llm/v1}]
routes: [{name: all, service: llm, hosts: [HOST]}]
plugins: [{name: llm, plugin: llm-proxy, service: llm, config: {format: openai, aliases: {fast: small-1}}}]
`)
	for _, size := range []int{100, 100 << 10, 3 << 20} {
		text := strings.Repeat("a", size)
		response, body := stack.Send(t, host, "POST", "/chat/completions", `{"messages":["`+text+`"],"model":"fast"}`, nil)
		if response.StatusCode != http.StatusOK {
			t.Fatalf("%d bytes: got %d %.200s", size, response.StatusCode, body)
		}
		if _, sent := stack.Received(t, body); sent != `{"messages":["`+text+`"],"model":"small-1"}` {
			t.Errorf("%d bytes: the provider received %.200s", size, sent)
		}
	}
}

const providers = `
services:
  - {name: overloaded, host: echo, port: 8080, path: /status/529}
  - {name: refusing, host: echo, port: 8080, path: /status/401}
  - {name: closed, host: echo, port: 1}
  - {name: slow, host: echo, port: 8080, path: /delay/3000, read_timeout: 200, write_timeout: 200}
  - {name: strict, host: echo, port: 8080, path: /status/400}
  - {name: down, host: echo, port: 8080, path: /status/503}
  - {name: unknown, host: does-not-exist.invalid}
  - {name: "off", host: echo, port: 8080, path: /status/400, enabled: false}
  - {name: works, host: echo, port: 8080, path: /llm/v1}
routes:
  - {name: chain, service: overloaded, hosts: [HOST], paths: [/chain]}
  - {name: unknown, service: unknown, hosts: [HOST], paths: [/unknown]}
  - {name: strict, service: strict, hosts: [HOST], paths: [/strict]}
  - {name: broken, service: closed, hosts: [HOST], paths: [/broken]}
plugins:
  - {name: metrics, plugin: prometheus}
  - {name: account, plugin: upstream-auth, route: chain, config: {secret: account, header_name: X-Account}}
  - name: chain
    plugin: llm-proxy
    route: chain
    config:
      format: openai
      fallbacks: [{service: refusing}, {service: closed}, {service: slow}, {service: works, models: {large-1: small-2}}]
  - {name: unknown, plugin: llm-proxy, route: unknown, config: {format: anthropic, fallbacks: [{service: "off"}, {service: works}]}}
  - {name: strict, plugin: llm-proxy, route: strict, config: {format: openai, fallbacks: [{service: works}]}}
  - {name: broken, plugin: llm-proxy, route: broken, config: {format: openai, fallbacks: [{service: down}]}}
  - {name: budget, plugin: token-budget, route: chain, config: {budgets: [{window: day, tokens: 100000}], expected_output: 0}}
`

func TestFallbacks(t *testing.T) {
	stack.Secret(t, "testfallbacks", "account")
	host := stack.Workspace(t, providers)
	stack.Settle(t)
	// The gateway reads its secrets again every 10 seconds.
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(250 * time.Millisecond) {
		if response, _ := stack.Send(t, host, "GET", "/chain/models", "", nil); response.StatusCode != http.StatusServiceUnavailable {
			break
		}
	}

	// Four providers fail, each in its way, before the last one answers.
	for _, size := range []int{10, 3 << 20} {
		text := strings.Repeat("a", size)
		response, body := stack.Send(t, host, "POST", "/chain/chat/completions?a=b", `{"messages":["`+text+`"],"model":"large-1","stream":true}`, nil)
		if response.StatusCode != http.StatusOK || !strings.HasSuffix(body, "data: [DONE]\n\n") || strings.Contains(body, "prompt_tokens") {
			t.Fatalf("got %d %.300s", response.StatusCode, body)
		}
		if name := response.Header.Get("WWW-Authenticate"); name != "" {
			t.Errorf("the client received the challenge %s", name)
		}
		headers, sent := stack.Received(t, body)
		if want := `{"stream_options":{"include_usage":true},"messages":["` + text + `"],"model":"small-2","stream":true}`; sent != want {
			t.Errorf("the last provider received %.200s", sent)
		}
		for _, name := range []string{"X-Forwarded-For", "X-Account"} {
			if value, found := headers[name]; found {
				t.Errorf("the last provider received %s: %s", name, value)
			}
		}
	}
	if _, body := stack.Send(t, host, "GET", "/chain/token-budget", "", nil); !strings.Contains(body, `"used":220`) {
		t.Errorf("got %s", body)
	}

	for path, want := range map[string]int{
		"/unknown/messages":        http.StatusOK,                 // the first has no address
		"/strict/chat/completions": http.StatusBadRequest,         // the request is wrong for every provider
		"/broken/chat/completions": http.StatusServiceUnavailable, // the answer of the last one
	} {
		response, body := stack.Send(t, host, "POST", path, `{"model":"large-1"}`, nil)
		if response.StatusCode != want || want == http.StatusServiceUnavailable && !strings.Contains(body, `"uri":"/status/503/chat/completions"`) {
			t.Errorf("%s: got %d %s", path, response.StatusCode, body)
		}
	}

	stack.WaitForMetrics(t,
		`soaig_http_fallbacks_total{workspace="testfallbacks",service="overloaded",route="chain",status="529"} 2`,
		`soaig_http_fallbacks_total{workspace="testfallbacks",service="refusing",route="chain",status="401"} 2`,
		`soaig_http_fallbacks_total{workspace="testfallbacks",service="closed",route="chain",status="502"} 2`,
		`soaig_http_fallbacks_total{workspace="testfallbacks",service="slow",route="chain",status="504"} 2`,
		`soaig_llm_tokens_total{workspace="testfallbacks",service="works",route="chain",model="small-2",type="output"} 20`)
}

// A plugin that has its own paths needs no route, and no service for the providers
// that it knows. Here, services of the workspace stand for them.
func TestProvidersWithoutRoute(t *testing.T) {
	providerKey := stack.Secret(t, "testproviderswithoutroute", "mistral")
	host := stack.Workspace(t, `
services:
  - {name: openai, host: echo, port: 8080, path: /status/503}
  - {name: mistral, host: echo, port: 8080, path: /llm/v1}
  - {name: claude, host: echo, port: 8080, path: /llm/v1}
consumers: [{name: ann}]
plugins:
  - name: llm
    plugin: llm-proxy
    paths: [/llm]
    hosts: [HOST]
    config:
      providers:
        - {provider: claude, models: {large: claude-1}}
        - {provider: openai, secret: mistral, models: {fast: gpt-1}}
        - {provider: anthropic, models: {fast: no-key}}
        - {provider: mistral, models: {fast: small-1}}
  - {name: budget, plugin: token-budget, route: llm, config: {budgets: [{window: day, tokens: 100000}], expected_output: 0}}
`)
	if response, body := stack.Send(t, host, "POST", "/llm/chat/completions", `{"model":"fast"}`, nil); response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("the path is open: got %d %s", response.StatusCode, body)
	}
	created := stack.Manage(t, "POST", "/v1/workspaces/testproviderswithoutroute/keys", `{"name":"ann","consumer":"ann"}`, 201)
	stack.Settle(t)
	ask := func(method, path, body string) (*http.Response, string) {
		return stack.Send(t, host, method, path, body, map[string]string{"Authorization": "Bearer " + created["key"].(string)})
	}

	// The gateway reads its secrets again every 10 seconds. Until then, no provider has a key.
	response, body := ask("POST", "/llm/v1/chat/completions", `{"model":"fast"}`)
	for deadline := time.Now().Add(20 * time.Second); response.StatusCode == http.StatusServiceUnavailable && time.Now().Before(deadline); {
		time.Sleep(250 * time.Millisecond)
		response, body = ask("POST", "/llm/v1/chat/completions", `{"model":"fast"}`)
	}
	if headers, sent := stack.Received(t, body); headers["Authorization"] != "Bearer "+providerKey || sent != `{"model":"small-1"}` {
		t.Errorf("the provider received %v %s", headers, sent)
	}

	// The model chooses the provider, and the address the format.
	response, body = ask("POST", "/llm/v1/messages", `{"model":"large"}`)
	if _, sent := stack.Received(t, body); response.StatusCode != http.StatusOK || sent != `{"model":"claude-1"}` {
		t.Errorf("got %d %s", response.StatusCode, body)
	}
	for request, want := range map[string]string{
		"POST /llm/chat/completions": "model_not_allowed",
		"GET /llm/models":            `"id":"fast"`,
		"GET /llm/token-budget":      `"used":220`,
		"GET /llm/files":             "unknown_endpoint",
	} {
		method, path, _ := strings.Cut(request, " ")
		if _, body := ask(method, path, `{"model":"none"}`); !strings.Contains(body, want) {
			t.Errorf("%s: got %s", request, body)
		}
	}

	// The control plane learns which key is missing.
	const missing = `"name":"anthropic","workspace":"testproviderswithoutroute"`
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(500 * time.Millisecond) {
		answer, err := json.Marshal(stack.Manage(t, "GET", "/v1/activity", "", 200)["missing_secrets"])
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(answer), missing) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("got %s", answer)
		}
	}
}
