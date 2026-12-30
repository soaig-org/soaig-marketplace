package integration

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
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
	proposed := manage(t, "POST", "/v1/mcp/tools", document, 200)["tools"].([]any)
	proposed[0].(map[string]any)["view"] = "data"
	tools, err := json.Marshal(proposed)
	if err != nil {
		t.Fatal(err)
	}
	host := workspace(t, `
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
		response, answer := send(t, host, "POST", "/api/mcp", body, headers)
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
	if e := decode(t, text); failed || e.Method != "GET" || e.URI != "/orders/a%2Fb?tag=x&tag=y" || e.Body != "" {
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

// Each consumer sees and calls its own tools, and nobody goes around them.
func TestToolsByConsumer(t *testing.T) {
	digest := func(key string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(key))) }
	host := workspace(t, `
services: [{name: echo, host: echo, port: 8080}]
routes: [{name: api, service: echo, hosts: [HOST], paths: [/api]}]
consumers: [{name: reader}, {name: boss, groups: [admins]}]
keys:
  - {name: reader, consumer: reader, sha256: `+digest("tool-acl-reader")+`}
  - {name: boss, consumer: boss, sha256: `+digest("tool-acl-boss")+`}
plugins:
  - {name: key, plugin: key-auth, route: api}
  - name: rights
    plugin: tool-acl
    route: api
    config: {everyone: [get_*], rules: [{groups: [admins], tools: [delete_order]}]}
  - name: tools
    plugin: mcp
    route: api
    config:
      tools:
        - {name: get_order, description: Reads an order., path: "/orders/{id}"}
        - {name: delete_order, description: Deletes an order., method: DELETE, path: "/orders/{id}"}
        - {name: export_orders, description: Exports the orders., path: /export}
`)
	for key, want := range map[string]struct {
		tools   string
		deletes bool
	}{
		"tool-acl-reader": {"[get_order]", false},
		"tool-acl-boss":   {"[get_order delete_order]", true},
	} {
		headers := map[string]string{"X-API-Key": key}
		_, answer := send(t, host, "POST", "/api/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, headers)
		var list struct {
			Result struct{ Tools []struct{ Name string } }
		}
		if err := json.Unmarshal([]byte(answer), &list); err != nil {
			t.Fatalf("%v: %s", err, answer)
		}
		var names []string
		for _, tool := range list.Result.Tools {
			names = append(names, tool.Name)
		}
		if got := fmt.Sprint(names); got != want.tools {
			t.Errorf("%s: got %s", key, got)
		}
		_, answer = send(t, host, "POST", "/api/mcp",
			`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"delete_order","arguments":{"id":"42"}}}`, headers)
		if got := strings.Contains(answer, `\"DELETE\"`); got != want.deletes || !got && !strings.Contains(answer, "Unknown tool: delete_order") {
			t.Errorf("%s: got %s", key, answer)
		}
		if response, _ := send(t, host, "DELETE", "/api/orders/42", "", headers); response.StatusCode != http.StatusForbidden {
			t.Errorf("%s: a direct call got %d", key, response.StatusCode)
		}
	}
}
