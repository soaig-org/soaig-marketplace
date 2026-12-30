package spec

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/soaig-org/soaig-marketplace/tests/stack"
)

// The clients with a key pass, even on a route that asks for none, and the others come
// back at the time of the configuration.
func TestUnderAttack(t *testing.T) {
	const key = "under-attack-client-with-a-key"
	ends := time.Now().Add(10 * time.Second).UTC().Format(time.RFC3339)
	host := stack.Workspace(t, stack.Plain+fmt.Sprintf(`
consumers: [{name: app}]
keys: [{name: app, consumer: app, sha256: %q}]
plugins: [{name: attack, plugin: under-attack, config: {refuse: true, ends_at: %q}}]
`, fmt.Sprintf("%x", sha256.Sum256([]byte(key))), ends))
	outcome := func(key string) int {
		response, _ := stack.Send(t, host, "GET", "/", "", map[string]string{"X-API-Key": key})
		return response.StatusCode
	}
	if got := outcome("unknown"); got != http.StatusServiceUnavailable {
		t.Errorf("got %d without a valid key", got)
	}
	if got := outcome(key); got != http.StatusOK {
		t.Errorf("got %d with a key", got)
	}
	stack.Eventually(t, "under_attack", func() string {
		for _, item := range stack.Manage(t, "GET", "/v1/findings", "", http.StatusOK)["counts"].([]any) {
			if count := item.(map[string]any); count["workspace"] == "testunderattack" {
				return count["finding"].(string)
			}
		}
		return ""
	})
	stack.Eventually(t, "200", func() string { return fmt.Sprint(outcome("unknown")) })
}

// An API open to the users of an identity provider: they have a token, and no consumer.
func TestUnderAttackWithTokens(t *testing.T) {
	issuer, bearer := stack.TokenIssuer(t)
	host := stack.Workspace(t, stack.Plain+fmt.Sprintf(`
plugins:
  - {name: jwt, plugin: jwt, config: {issuer: test, jwks_uri: "%s/keys", consumer_required: false}}
  - {name: attack, plugin: under-attack, config: {refuse: true}}
`, issuer))
	token := bearer("somebody", time.Now().Add(time.Hour))
	if response, body := stack.Send(t, host, "GET", "/", "", map[string]string{"Authorization": token}); response.StatusCode != http.StatusOK {
		t.Errorf("got %d with a token: %s", response.StatusCode, body)
	}
}

func TestRefusedSettings(t *testing.T) {
	stack.Refuses(t, "under-attack", map[string]string{
		`"config":{"ends_at":"tomorrow"}`: "config.ends_at",
	})
}
