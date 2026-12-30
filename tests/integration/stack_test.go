// Package integration tests the plugins on a running Soaig, from the outside: the Admin API on
// one side, the gateway on the other.
package integration

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

var (
	admin   = os.Getenv("SOAIG_ADMIN_URL")
	token   = os.Getenv("SOAIG_ADMIN_TOKEN")
	gateway = os.Getenv("SOAIG_GATEWAY_URL")
	status  = os.Getenv("SOAIG_STATUS_URL")
)

var client = &http.Client{Timeout: 20 * time.Second}

func call(t *testing.T, method, url, body string, headers map[string]string) (*http.Response, string) {
	t.Helper()
	// Not t.Context(), which is over when the cleanup runs.
	request, err := http.NewRequestWithContext(context.Background(), method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range headers {
		if name == "Host" {
			request.Host = value
		}
		request.Header.Set(name, value)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response, string(content)
}

func manage(t *testing.T, method, path, body string, want int) map[string]any {
	t.Helper()
	response, content := call(t, method, admin+path, body, map[string]string{"Authorization": "Bearer " + token})
	if response.StatusCode != want {
		t.Fatalf("%s %s: got %d, want %d: %s", method, path, response.StatusCode, want, content)
	}
	document := map[string]any{}
	if content != "" {
		if err := json.Unmarshal([]byte(content), &document); err != nil {
			t.Fatal(err)
		}
	}
	return document
}

// settle waits until every live data plane runs the latest snapshot.
func settle(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		healthy := 0
		for _, item := range manage(t, "GET", "/v1/data-planes", "", 200)["items"].([]any) {
			switch item.(map[string]any)["state"] {
			case "healthy":
				healthy++
			case "outdated":
				healthy = -1000
			}
		}
		if healthy > 0 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the data planes do not follow the configuration")
}

// workspace applies a configuration in a workspace of its own. Its routes must
// use the host "<name>.test".
func workspace(t *testing.T, file string) string {
	t.Helper()
	name := strings.ToLower(t.Name())
	manage(t, "POST", "/v1/workspaces", `{"name":"`+name+`"}`, 201)
	t.Cleanup(func() {
		empty := "format: soaig/v1\nworkspace: " + name + "\nupstreams:\nservices:\nroutes:\nconsumers:\nkeys:\nplugins:\n"
		manage(t, "PUT", "/v1/workspaces/"+name+"/config", empty, 200)
		manage(t, "DELETE", "/v1/workspaces/"+name, "", 204)
	})
	apply(t, name, file)
	return name + ".test"
}

func apply(t *testing.T, name, file string) {
	t.Helper()
	file = "format: soaig/v1\nworkspace: " + name + "\n" + strings.ReplaceAll(file, "HOST", name+".test")
	manage(t, "PUT", "/v1/workspaces/"+name+"/config", file, 200)
	settle(t)
}

func send(t *testing.T, host, method, path, body string, headers map[string]string) (*http.Response, string) {
	t.Helper()
	all := map[string]string{"Host": host}
	for name, value := range headers {
		all[name] = value
	}
	return call(t, method, gateway+path, body, all)
}

func decode(t *testing.T, body string) echo {
	t.Helper()
	var e echo
	if err := json.Unmarshal([]byte(body), &e); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	return e
}

type echo struct {
	Method, URI, Host, Body string
	Headers                 map[string]string
}

// eventually waits until check gives the expected answer.
func eventually(t *testing.T, want string, check func() string) {
	t.Helper()
	got := check()
	for deadline := time.Now().Add(20 * time.Second); got != want; got = check() {
		if time.Now().After(deadline) {
			t.Fatalf("got %q, want %q", got, want)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// serve starts a server that the gateway can call, and returns its address.
func serve(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return "http://" + net.JoinHostPort(host, port)
}

// redis sends a command and returns the integer of the answer.
func redis(t *testing.T, command string) int {
	t.Helper()
	conn, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(t.Context(), "tcp", os.Getenv("SOAIG_REDIS_ADDRESS"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := fmt.Fprintf(conn, "%s\r\n", command); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	number, err := strconv.Atoi(strings.TrimSpace(strings.TrimLeft(line, ":")))
	if err != nil {
		t.Fatalf("%s: %q", command, line)
	}
	return number
}

const plain = `
services: [{name: echo, host: echo, port: 8080}]
routes: [{name: all, service: echo, hosts: [HOST]}]
`
