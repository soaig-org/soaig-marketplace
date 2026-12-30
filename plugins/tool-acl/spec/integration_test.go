package spec

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/soaig-org/soaig-marketplace/tests/stack"
)

// Each consumer sees and calls its own tools, and nobody goes around them.
func TestToolsByConsumer(t *testing.T) {
	digest := func(key string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(key))) }
	host := stack.Workspace(t, `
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
		_, answer := stack.Send(t, host, "POST", "/api/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, headers)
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
		_, answer = stack.Send(t, host, "POST", "/api/mcp",
			`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"delete_order","arguments":{"id":"42"}}}`, headers)
		if got := strings.Contains(answer, `\"DELETE\"`); got != want.deletes || !got && !strings.Contains(answer, "Unknown tool: delete_order") {
			t.Errorf("%s: got %s", key, answer)
		}
		if response, _ := stack.Send(t, host, "DELETE", "/api/orders/42", "", headers); response.StatusCode != http.StatusForbidden {
			t.Errorf("%s: a direct call got %d", key, response.StatusCode)
		}
	}
}

func TestRefusedSettings(t *testing.T) {
	stack.Refuses(t, "tool-acl", map[string]string{
		`"service":"s","config":{"rules":[{"tools":["*"]}]}`: "config.rules.0",
		`"service":"s","config":{"everyone":["*_order"]}`:    "config.everyone.0",
	})
}
