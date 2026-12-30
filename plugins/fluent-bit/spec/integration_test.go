package spec

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/soaig-org/soaig-marketplace/tests/stack"
)

func TestExchangesToFluentBit(t *testing.T) {
	type message struct {
		Headers   map[string]any `json:"headers"`
		Query     map[string]any `json:"query"`
		Body      string         `json:"body"`
		Encoding  string         `json:"body_encoding"`
		Truncated bool           `json:"body_truncated"`
	}
	type exchange struct {
		Path     string  `json:"path"`
		Status   int     `json:"status"`
		Request  message `json:"request"`
		Response message `json:"response"`
	}
	received := make(chan exchange, 100)
	receiver := stack.Serve(t, func(w http.ResponseWriter, r *http.Request) {
		var exchanges []exchange
		if err := json.NewDecoder(r.Body).Decode(&exchanges); err != nil {
			t.Errorf("not a JSON array: %v", err)
		}
		for _, e := range exchanges {
			received <- e
		}
		w.WriteHeader(http.StatusCreated)
	})
	answer := stack.Serve(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Set-Cookie", "session=secret")
		_, _ = w.Write([]byte("first,"))
		w.(http.Flusher).Flush()
		_, _ = w.Write([]byte("last"))
	})
	target, err := url.Parse(answer)
	if err != nil {
		t.Fatal(err)
	}
	host := stack.Workspace(t, `
services: [{name: answer, host: `+target.Hostname()+`, port: `+target.Port()+`, max_body_size: 200000}]
routes: [{name: all, service: answer, hosts: [HOST]}]
plugins:
  - {name: exchanges, plugin: fluent-bit, config: {url: "`+receiver+`/soaig", max_body_bytes: 50000}}
`)
	exchangeOf := func(path, body string) exchange {
		t.Helper()
		stack.Send(t, host, "POST", path, body, map[string]string{"Authorization": "Bearer secret", "X-Trace": "visible"})
		select {
		case e := <-received:
			return e
		case <-time.After(10 * time.Second):
			t.Fatal("nothing received")
			return exchange{}
		}
	}

	got := exchangeOf("/a?token=secret&page=2", `{"id":1}`)
	if got.Path != "/a" || got.Status != 200 || got.Request.Body != `{"id":1}` || got.Response.Body != "first,last" {
		t.Errorf("got %+v", got)
	}
	if got.Request.Headers["x-trace"] != "visible" || got.Request.Query["page"] != "2" {
		t.Errorf("the request is incomplete: %+v", got.Request)
	}
	for name, value := range map[string]any{
		"authorization": got.Request.Headers["authorization"],
		"token":         got.Request.Query["token"],
		"set-cookie":    got.Response.Headers["set-cookie"],
	} {
		if value != "[hidden]" {
			t.Errorf("%s must be hidden, got %v", name, value)
		}
	}

	// nginx writes a body of this size to a file.
	got = exchangeOf("/large", strings.Repeat("x", 100000))
	if len(got.Request.Body) != 50000 || !got.Request.Truncated {
		t.Errorf("got %d bytes, truncated: %v", len(got.Request.Body), got.Request.Truncated)
	}
	got = exchangeOf("/refused", strings.Repeat("x", 200001))
	if got.Status != 413 || got.Request.Body != "" {
		t.Errorf("got status %d and %d bytes", got.Status, len(got.Request.Body))
	}
	got = exchangeOf("/binary", "\xff\x00")
	if got.Request.Body != "/wA=" || got.Request.Encoding != "base64" {
		t.Errorf("got %+v", got.Request)
	}
}
