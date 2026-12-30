package spec

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/soaig-org/soaig-marketplace/tests/stack"
)

const chained = `
services:
  - {name: first, protocol: https, host: NAME, port: PORT, path: /fail/1, client_certificate: first, authorities: ROOT}
  - {name: second, protocol: https, host: NAME, port: PORT, path: /fail/2, authorities: ROOT}
  - {name: last, protocol: https, host: NAME, port: PORT, path: /last, client_certificate: last, authorities: ROOT}
routes:
  - {name: chain, service: first, hosts: [HOST]}
  - {name: kept, service: last, hosts: [HOST], paths: [/kept]}
plugins:
  - {name: kept, plugin: data-mapper, route: kept, config: {response: {filter: "{ kept: . }"}}}
  - name: chain
    plugin: llm-proxy
    route: chain
    config: {format: openai, fallbacks: [{service: second}, {service: last}]}
`

// newPair returns a certificate that signs itself, and its key.
func newPair(t *testing.T, name string) (certificate, key []byte) {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &private.PublicKey, private)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := x509.MarshalECPrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: secret})
}

// failingTLS starts a server that fails under /fail, and writes each path with the name of
// the client in calls.
func failingTLS(t *testing.T, calls chan<- string) (name, port, authority string) {
	t.Helper()
	name, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	certificate, key := newPair(t, name)
	pair, err := tls.X509KeyPair(certificate, key)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := tls.Listen("tcp", ":0", &tls.Config{Certificates: []tls.Certificate{pair}, ClientAuth: tls.RequestClientCert, MinVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var client string
		if shown := r.TLS.PeerCertificates; len(shown) > 0 {
			client = shown[0].Subject.CommonName
		}
		calls <- r.URL.Path + " " + client
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/fail") {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		_, _ = w.Write([]byte("{}"))
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	_, port, err = net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	document, err := json.Marshal(string(certificate))
	if err != nil {
		t.Fatal(err)
	}
	return name, port, string(document)
}

// Each provider of a chain sees its own certificate, whatever the previous one has seen.
func TestCertificatesOfAChain(t *testing.T) {
	calls := make(chan string, 100)
	name, port, authority := failingTLS(t, calls)
	host := stack.Workspace(t, strings.NewReplacer("NAME", name, "PORT", port, "ROOT", authority).Replace(chained))
	workspace := strings.TrimSuffix(host, ".test")

	stack.Secret(t, workspace, "unused") // creates the folder, and removes it at the end
	for _, client := range []string{"first", "last"} {
		certificate, key := newPair(t, client)
		file := filepath.Join(os.Getenv("SOAIG_SECRETS_DIR"), workspace, client)
		if err := os.WriteFile(file, append(certificate, key...), 0o644); err != nil { // #nosec G306 -- the gateway is another user
			t.Fatal(err)
		}
	}
	chain := func() string {
		response, _ := stack.Send(t, host, "POST", "/chat/completions", `{"model":"a","messages":[]}`, map[string]string{"Content-Type": "application/json"})
		return response.Status[:3]
	}
	// The gateway reads the files again every 10 seconds.
	stack.Eventually(t, "200", chain)
	for len(calls) > 0 {
		<-calls
	}
	if got := chain(); got != "200" {
		t.Fatalf("got %s", got)
	}
	// The gateway keeps this answer before it gives it: the service still sees the certificate.
	if _, body := stack.Send(t, host, "GET", "/kept/it", "", nil); body != `{"kept":{}}` {
		t.Errorf("got %s", body)
	}
	close(calls)
	var got []string
	for call := range calls {
		got = append(got, call)
	}
	want := []string{"/fail/1/chat/completions first", "/fail/2/chat/completions ", "/last/chat/completions last", "/last/it last"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}
