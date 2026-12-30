// Package stack is what the tests of the plugins share. They call a running Soaig from the
// outside: the Admin API on one side, the gateway on the other.
package stack

import (
	"bufio"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Addresses of the stack, and the token of its Admin API.
var (
	Admin   = os.Getenv("SOAIG_ADMIN_URL")
	Token   = os.Getenv("SOAIG_ADMIN_TOKEN")
	Gateway = os.Getenv("SOAIG_GATEWAY_URL")
	Status  = os.Getenv("SOAIG_STATUS_URL")
)

// Client calls the stack.
var Client = &http.Client{Timeout: 20 * time.Second}

// Call sends a request, and returns the answer with its body.
func Call(t *testing.T, method, url, body string, headers map[string]string) (*http.Response, string) {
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
	response, err := Client.Do(request)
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

// Manage calls the Admin API, which must answer with a status.
func Manage(t *testing.T, method, path, body string, want int) map[string]any {
	t.Helper()
	response, content := Call(t, method, Admin+path, body, map[string]string{"Authorization": "Bearer " + Token})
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

// Settle waits until every live data plane runs the latest snapshot.
func Settle(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		healthy := 0
		for _, item := range Manage(t, "GET", "/v1/data-planes", "", 200)["items"].([]any) {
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

// Workspace applies a configuration in a workspace of its own. Its routes must
// use the host "<name>.test".
func Workspace(t *testing.T, file string) string {
	t.Helper()
	name := strings.ToLower(t.Name())
	Manage(t, "POST", "/v1/workspaces", `{"name":"`+name+`"}`, 201)
	t.Cleanup(func() {
		empty := "format: soaig/v1\nworkspace: " + name + "\nupstreams:\nservices:\nroutes:\nconsumers:\nkeys:\nplugins:\n"
		Manage(t, "PUT", "/v1/workspaces/"+name+"/config", empty, 200)
		Manage(t, "DELETE", "/v1/workspaces/"+name, "", 204)
	})
	Apply(t, name, file)
	return name + ".test"
}

// Apply replaces the configuration of a workspace.
func Apply(t *testing.T, name, file string) {
	t.Helper()
	file = "format: soaig/v1\nworkspace: " + name + "\n" + strings.ReplaceAll(file, "HOST", name+".test")
	Manage(t, "PUT", "/v1/workspaces/"+name+"/config", file, 200)
	Settle(t)
}

// Send calls a host of the gateway.
func Send(t *testing.T, host, method, path, body string, headers map[string]string) (*http.Response, string) {
	t.Helper()
	all := map[string]string{"Host": host}
	for name, value := range headers {
		all[name] = value
	}
	return Call(t, method, Gateway+path, body, all)
}

// Decode reads an answer of the service echo.
func Decode(t *testing.T, body string) Echo {
	t.Helper()
	var e Echo
	if err := json.Unmarshal([]byte(body), &e); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	return e
}

// Echo is what the service echo received.
type Echo struct {
	Method, URI, Host, Body string
	Headers                 map[string]string
}

// Eventually waits until check gives the expected answer.
func Eventually(t *testing.T, want string, check func() string) {
	t.Helper()
	got := check()
	for deadline := time.Now().Add(20 * time.Second); got != want; got = check() {
		if time.Now().After(deadline) {
			t.Fatalf("got %q, want %q", got, want)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// Serve starts a server that the gateway can call, and returns its address.
func Serve(t *testing.T, handler http.HandlerFunc) string {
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

// Redis sends a command and returns the integer of the answer.
func Redis(t *testing.T, command string) int {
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

// Plain is a workspace whose only route goes to a service that answers what it receives.
const Plain = `
services: [{name: echo, host: echo, port: 8080}]
routes: [{name: all, service: echo, hosts: [HOST]}]
`

// Secret gives a random secret to a workspace of the gateway, and returns it.
func Secret(t *testing.T, workspace, name string) string {
	t.Helper()
	folder := filepath.Join(os.Getenv("SOAIG_SECRETS_DIR"), workspace)
	if err := os.MkdirAll(folder, 0o755); err != nil { // #nosec G301 -- the gateway is another user
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(folder) })
	value := rand.Text()
	if err := os.WriteFile(filepath.Join(folder, name), []byte(value+"\n"), 0o644); err != nil { // #nosec G306 -- the same
		t.Fatal(err)
	}
	return value
}

// Received finds the request that a false model puts in the text of its answer.
func Received(t *testing.T, answer string) (headers map[string]string, body string) {
	t.Helper()
	text := regexp.MustCompile(`"(?:content|text)":("\{(?:[^"\\]|\\.)*")`).FindStringSubmatch(answer)
	if text == nil {
		t.Fatalf("no text in %s", answer)
	}
	var document string
	var request struct {
		Headers map[string]string
		Body    string
	}
	if err := json.Unmarshal([]byte(text[1]), &document); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(document), &request); err != nil {
		t.Fatal(err)
	}
	return request.Headers, request.Body
}

// WaitForMetrics waits until the gateway has counted what the test sent.
func WaitForMetrics(t *testing.T, lines ...string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for _, want := range lines {
		for {
			_, body := Call(t, "GET", Status+"/metrics", "", nil)
			if strings.Contains(body, want) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("missing %s in:\n%s", want, body)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
}

// TokenIssuer starts an identity provider. It returns its address, and what signs a token.
func TokenIssuer(t *testing.T) (string, func(subject string, expires time.Time) string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	address := Serve(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"keys":[{"kty":"RSA","kid":"k1","use":"sig","n":%q,"e":"AQAB"}]}`, encode(key.N.Bytes()))
	})
	return address, func(subject string, expires time.Time) string {
		signed := encode([]byte(`{"alg":"RS256","kid":"k1"}`)) + "." +
			encode(fmt.Appendf(nil, `{"iss":"test","aud":"api","sub":%q,"exp":%d}`, subject, expires.Unix()))
		digest := sha256.Sum256([]byte(signed))
		signature, err := rsa.SignPKCS1v15(nil, key, crypto.SHA256, digest[:])
		if err != nil {
			t.Fatal(err)
		}
		return "Bearer " + signed + "." + encode(signature)
	}
}

// Refuses checks that the control plane refuses settings with the schema of the plugin. It
// takes the fields of the plugin, and the problem that the answer must hold.
func Refuses(t *testing.T, plugin string, mistakes map[string]string) {
	t.Helper()
	host := Workspace(t, "services: [{name: s, host: echo, port: 8080}]\n")
	url := Admin + "/v1/workspaces/" + strings.TrimSuffix(host, ".test") + "/plugins"
	for fields, want := range mistakes {
		document := `{"name":"p","plugin":"` + plugin + `",` + fields + `}`
		response, body := Call(t, "POST", url, document, map[string]string{"Authorization": "Bearer " + Token})
		// The path and the message of a problem are two fields.
		path, message, _ := strings.Cut(want, ": ")
		if response.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, path) || !strings.Contains(body, message) {
			t.Errorf("%s: got %d %s, want %q", document, response.StatusCode, body, want)
		}
	}
}
