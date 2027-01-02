package spec

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/soaig-org/soaig-marketplace/tests/stack"
)

const site = `
services: [{name: echo, host: echo, port: 8080}]
routes: [{name: website, service: echo, hosts: [HOST], paths: [/blog]}]
plugins:
  - {name: closed, plugin: key-auth, service: echo}
  - name: former
    plugin: redirect-list
    route: website
    config:
      redirects:
        - {from: /blog/old, to: /blog/new}
        - {from: "/blog/café", to: "https://www.example.com/thé", status: 301}
        - {from: /blog/gone, status: 410}
`

func TestRedirects(t *testing.T) {
	// As many as the schema accepts.
	var file strings.Builder
	file.WriteString(site)
	for i := 3; i < 5000; i++ {
		fmt.Fprintf(&file, "        - {from: /blog/page-%d, to: /blog/%d, status: 308}\n", i, i)
	}
	host := stack.Workspace(t, file.String())

	for path, want := range map[string]struct {
		status   int
		location string
	}{
		// The gateway writes a path as it is: it does not know the port that the client sees.
		"/blog/old?a=1":    {http.StatusFound, "/blog/new?a=1"},
		"/blog/x/../old":   {http.StatusFound, "/blog/new"},
		"/blog/caf%c3%a9":  {http.StatusMovedPermanently, "https://www.example.com/th%C3%A9"},
		"/blog/gone":       {http.StatusGone, ""},
		"/blog/page-4999":  {http.StatusPermanentRedirect, "/blog/4999"},
		"/blog/page-49999": {http.StatusUnauthorized, ""},
	} {
		status, location := ask(t, host, path)
		if status != want.status || location != want.location {
			t.Errorf("%s: got %d to %q, want %d to %q", path, status, location, want.status, want.location)
		}
	}
}

// ask returns the status and the address of an answer, without going there.
func ask(t *testing.T, host, path string) (status int, location string) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, stack.Gateway+path, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	request.Host = host
	browser := *stack.Client
	browser.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := browser.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	return response.StatusCode, response.Header.Get("Location")
}

func TestRefusedRedirects(t *testing.T) {
	redirect := func(fields string) string { return `"config":{"redirects":[{` + fields + `}]}` }
	stack.Refuses(t, "redirect-list", map[string]string{
		`"config":{}`:               "redirects",
		`"config":{"redirects":[]}`: "redirects",
		`"config":{"status":410,"redirects":[{"from":"/a","to":"/b"}]}`: "status",
		redirect(`"from":"/a"`):                              "redirects",
		redirect(`"from":"/a","to":"/b","status":410`):       "redirects",
		redirect(`"from":"/a","to":"/b","status":200`):       "redirects",
		redirect(`"from":"a","to":"/b"`):                     "redirects",
		redirect(`"from":"/a?b=1","to":"/b"`):                "redirects",
		redirect(`"from":"/a//b","to":"/b"`):                 "redirects",
		redirect(`"from":"/a/../b","to":"/b"`):               "redirects",
		redirect(`"from":"/a","to":"//b.example"`):           "redirects",
		redirect(`"from":"/a","to":"/\\b.example"`):          "redirects",
		redirect(`"from":"/a","to":"javascript:alert(1)"`):   "redirects",
		redirect(`"from":"/a","to":"/b\r\nSet-Cookie: c=1"`): "redirects",
	})
}
