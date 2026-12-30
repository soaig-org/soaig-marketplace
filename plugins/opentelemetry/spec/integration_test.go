package spec

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/soaig-org/soaig-marketplace/tests/stack"
)

func TestLogsAndTraces(t *testing.T) {
	received := make(chan string, 100)
	receiver := stack.Serve(t, func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received <- r.URL.Path + " " + string(body)
	})
	host := stack.Workspace(t, `
services: [{name: echo, host: echo, port: 8080}]
routes: [{name: all, service: echo, hosts: [HOST]}]
plugins:
  - {name: logs, plugin: http-log, config: {url: "`+receiver+`/logs"}}
  - {name: traces, plugin: opentelemetry, config: {endpoint: "`+receiver+`/v1/traces"}}
`)
	const trace = "4bf92f3577b34da6a3ce929d0e0e4736"
	_, body := stack.Send(t, host, "GET", "/a?token=secret", "", map[string]string{"Traceparent": "00-" + trace + "-00f067aa0ba902b7-01"})
	if parent := stack.Decode(t, body).Headers["traceparent"]; !strings.HasPrefix(parent, "00-"+trace+"-") || strings.Contains(parent, "00f067aa0ba902b7") {
		t.Errorf("the upstream got traceparent %q", parent)
	}
	missing := map[string][]string{
		"/logs":      {`"path":"\/a"`, `"route":"all"`, `"status":200`, `"upstream":"`},
		"/v1/traces": {`"traceId":"` + trace + `"`, `"parentSpanId":"00f067aa0ba902b7"`, `"name":"GET all"`},
	}
	for len(missing) > 0 {
		select {
		case message := <-received:
			path, document, _ := strings.Cut(message, " ")
			for _, want := range missing[path] {
				if !strings.Contains(document, want) {
					t.Errorf("%s: %s is missing in %s", path, want, document)
				}
			}
			if strings.Contains(document, "secret") {
				t.Errorf("%s: the query must stay private: %s", path, document)
			}
			delete(missing, path)
		case <-time.After(10 * time.Second):
			t.Fatalf("nothing received on %v", missing)
		}
	}
}
