package spec

import (
	"bufio"
	"net/http"
	"strings"
	"testing"

	"github.com/soaig-org/soaig-marketplace/tests/stack"
)

// A stream holds its place until it ends, even when the client leaves in the middle.
func TestConnectionLimiting(t *testing.T) {
	host := stack.Workspace(t, stack.Plain+`
plugins: [{name: connections, plugin: connection-limiting, config: {connections: 2, private_addresses: true}}]
`)
	open := func() *http.Response {
		request, _ := http.NewRequestWithContext(t.Context(), "GET", stack.Gateway+"/stream/50", nil)
		request.Host = host
		response, err := stack.Client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := bufio.NewReader(response.Body).ReadString('\n'); err != nil {
			t.Fatal(err)
		}
		return response
	}
	outcome := func() string {
		response, body := stack.Send(t, host, "GET", "/", "", nil)
		if response.StatusCode == http.StatusTooManyRequests && strings.Contains(body, `"too_many_connections"`) {
			return "refused"
		}
		return response.Status
	}
	first, second := open(), open()
	defer func() { _ = second.Body.Close() }()
	for range 3 {
		if got := outcome(); got != "refused" {
			t.Errorf("got %q with two streams open", got)
		}
	}
	_ = first.Body.Close()
	stack.Eventually(t, "200 OK", outcome)
	// What was refused or is over holds no place.
	for range 5 {
		if got := outcome(); got != "200 OK" {
			t.Errorf("got %q with one stream open", got)
		}
	}
}

func TestRefusedSettings(t *testing.T) {
	stack.Refuses(t, "connection-limiting", map[string]string{
		`"config":{"connections":0}`: "config.connections",
	})
}
