package spec

import (
	"net/http"
	"strings"
	"testing"

	"github.com/soaig-org/soaig-marketplace/tests/stack"
)

func TestAgentGuard(t *testing.T) {
	host := stack.Workspace(t, `
services: [{name: llm, host: echo, port: 8080, path: /llm/v1}]
routes: [{name: all, service: llm, hosts: [HOST]}]
plugins:
  - {name: llm, plugin: llm-proxy, service: llm, config: {format: anthropic}}
  - {name: guard, plugin: agent-guard, service: llm, config: {max_repeats: 2, max_calls: 1}}
`)
	ask := func(messages, session string) (*http.Response, string) {
		return stack.Send(t, host, "POST", "/messages", `{"model":"large-1","messages":[`+messages+`]}`, map[string]string{"X-Session-ID": session})
	}
	for _, want := range []int{http.StatusOK, http.StatusTooManyRequests} {
		if response, body := ask("", "s1"); response.StatusCode != want {
			t.Errorf("got %d %s, want %d", response.StatusCode, body, want)
		}
	}
	toolCall := `{"role":"assistant","content":[{"type":"tool_use","id":"1","name":"search","input":{"q":"x"}}]}`
	if response, body := ask(toolCall+","+toolCall, ""); response.StatusCode != http.StatusBadRequest || !strings.Contains(body, "agent_loop_detected") {
		t.Errorf("got %d %s", response.StatusCode, body)
	}
}
