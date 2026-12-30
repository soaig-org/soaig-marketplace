package spec

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/soaig-org/soaig-marketplace/tests/stack"
)

// An API described with OpenAPI becomes a server of tools for agents.
func TestMCP(t *testing.T) {
	const document = `
openapi: 3.0.3
paths:
  /orders/{id}:
    get:
      operationId: getOrder
      parameters:
      - {name: id, in: path, required: true, schema: {type: string}}
      - {name: tag, in: query, schema: {type: array, items: {type: string}}}
    delete: {operationId: deleteOrder}
  /status/{code}:
    get: {operationId: getStatus}
  /admin:
    get: {operationId: getAdmin}
`
	proposed := stack.Manage(t, "POST", "/v1/mcp/tools", document, 200)["tools"].([]any)
	proposed[0].(map[string]any)["view"] = "data"
	tools, err := json.Marshal(proposed)
	if err != nil {
		t.Fatal(err)
	}
	host := stack.Workspace(t, `
services: [{name: echo, host: echo, port: 8080}]
routes:
  - {name: api, service: echo, hosts: [HOST], paths: [/api]}
  - {name: admin, service: echo, hosts: [HOST], paths: [/api/admin]}
plugins:
  - {name: tools, plugin: mcp, route: api, config: {tools: `+string(tools)+`}}
`)
	ask := func(method, params string, headers map[string]string) string {
		t.Helper()
		body := `{"jsonrpc":"2.0","id":1,"method":"` + method + `","params":` + params + `}`
		response, answer := stack.Send(t, host, "POST", "/api/mcp", body, headers)
		if response.StatusCode != 200 {
			t.Errorf("%s: got %d: %s", method, response.StatusCode, answer)
		}
		return answer
	}
	result := func(answer string) (text string, failed bool) {
		t.Helper()
		var message struct {
			Result struct {
				Content []struct{ Text string }
				IsError bool
			}
		}
		if err := json.Unmarshal([]byte(answer), &message); err != nil || len(message.Result.Content) != 1 {
			t.Fatalf("%v: %s", err, answer)
		}
		return message.Result.Content[0].Text, message.Result.IsError
	}

	if got := ask("initialize", `{"protocolVersion":"2025-11-25"}`, nil); !strings.Contains(got, `"protocolVersion":"2025-11-25"`) {
		t.Errorf("got %s", got)
	}
	// Neither the tools that write, nor what belongs to another route.
	got := ask("tools/list", "{}", nil)
	if !strings.Contains(got, "getOrder") || strings.Contains(got, "deleteOrder") || strings.Contains(got, "getAdmin") {
		t.Errorf("got %s", got)
	}

	if got := ask("resources/read", `{"uri":"ui://soaig/data"}`, nil); !strings.Contains(got, "<!doctype html>") {
		t.Errorf("got %s", got)
	}

	modern := map[string]string{"MCP-Protocol-Version": "2026-07-28", "Mcp-Method": "tools/call", "Mcp-Name": "getOrder"}
	text, failed := result(ask("tools/call", `{"name":"getOrder","arguments":{"id":"a/b","tag":["x","y"]},"_meta":{
		"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}`, modern))
	if e := stack.Decode(t, text); failed || e.Method != "GET" || e.URI != "/orders/a%2Fb?tag=x&tag=y" || e.Body != "" {
		t.Errorf("got %s", text)
	}
	for _, code := range []string{"204", "404", "503"} {
		text, failed := result(ask("tools/call", `{"name":"getStatus","arguments":{"code":"`+code+`"}}`, nil))
		if !strings.Contains(text, code) || failed != (code != "204") {
			t.Errorf("%s: got %v %s", code, failed, text)
		}
	}
	if _, failed := result(ask("tools/call", `{"name":"getAdmin"}`, nil)); !failed {
		t.Error("a tool reached another route")
	}
}
