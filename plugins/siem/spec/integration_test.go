package spec

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/soaig-org/soaig-marketplace/tests/stack"
)

func TestSecurityEvents(t *testing.T) {
	type event struct {
		Class    int `json:"class_uid"`
		Action   int `json:"action_id"`
		Metadata struct {
			Code string `json:"event_code"`
		} `json:"metadata"`
	}
	received := make(chan event, 100)
	receiver := stack.Serve(t, func(_ http.ResponseWriter, r *http.Request) {
		var events []event
		if err := json.NewDecoder(r.Body).Decode(&events); err != nil {
			t.Errorf("not a JSON array: %v", err)
		}
		for _, e := range events {
			received <- e
		}
	})
	host := stack.Workspace(t, `
services: [{name: api, host: echo, port: 8080}]
routes:
  - {name: detect, service: api, hosts: [HOST], paths: [/detect]}
  - {name: key, service: api, hosts: [HOST], paths: [/key]}
plugins:
  - {name: waf, plugin: waf, route: detect}
  - {name: key, plugin: key-auth, route: key}
  - {name: siem, plugin: siem, config: {url: "`+receiver+`", batch_size: 1}}
`)
	const observed, denied = 3, 2
	for _, test := range []struct {
		path, code string
		action     int
	}{
		{"/detect?id=1%27%20OR%20%271%27=%271", "attack", observed},
		{"/key", "unauthorized", denied},
	} {
		// Nothing is sent for this one.
		stack.Send(t, host, "GET", "/detect", "", nil)
		stack.Send(t, host, "GET", test.path, "", nil)
		select {
		case got := <-received:
			if got.Class != 4002 || got.Metadata.Code != test.code || got.Action != test.action {
				t.Errorf("%s: got %+v", test.path, got)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: no event came", test.path)
		}
	}
}
