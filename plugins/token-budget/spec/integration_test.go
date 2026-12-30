package spec

import (
	"net/http"
	"testing"
	"time"

	"github.com/soaig-org/soaig-marketplace/tests/stack"
)

// The gateways tell the control plane what each consumer used.
func TestTokenBudgets(t *testing.T) {
	host := stack.Workspace(t, `
services: [{name: llm, host: echo, port: 8080, path: /llm/v1}]
routes: [{name: all, service: llm, hosts: [HOST]}]
consumers: [{name: ann}]
plugins:
  - {name: key, plugin: key-auth, config: {header_names: [Authorization]}}
  - {name: llm, plugin: llm-proxy, service: llm, config: {format: openai}}
  - {name: budget, plugin: token-budget, service: llm, config: {budgets: [{window: day, tokens: 1000}], shared: true}}
`)
	created := stack.Manage(t, "POST", "/v1/workspaces/testtokenbudgets/keys", `{"name":"ann","consumer":"ann"}`, 201)
	stack.Settle(t)
	response, body := stack.Send(t, host, "POST", "/chat/completions", `{"model":"small-1"}`, map[string]string{"Authorization": "Bearer " + created["key"].(string)})
	if response.StatusCode != http.StatusOK {
		t.Fatalf("got %d %s", response.StatusCode, body)
	}
	var got []any
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
		got = stack.Manage(t, "GET", "/v1/token-budgets?workspace=testtokenbudgets&consumer=ann", "", 200)["items"].([]any)
		if len(got) != 1 {
			continue
		}
		budget := got[0].(map[string]any)
		used, remaining := budget["used"].(float64), budget["remaining"].(float64)
		if used > 0 && used+remaining == 1000 && budget["shared"] == true {
			return
		}
	}
	t.Errorf("got %v", got)
}
