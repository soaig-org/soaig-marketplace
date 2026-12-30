package integration

import (
	"strings"
	"testing"
)

// The control plane checks the settings with the schema of the plugin, and says where the
// mistake is.
func TestRefusedSettings(t *testing.T) {
	host := workspace(t, "services: [{name: s, host: echo, port: 8080}]\n")
	plugins := admin + "/v1/workspaces/" + strings.TrimSuffix(host, ".test") + "/plugins"
	for _, test := range []struct{ document, want string }{
		{`{"name":"p","plugin":"geoip","config":{"deny":["UK"]}}`, "config.deny.0: 'UK' is not valid country: the code of this country is GB"},
		{`{"name":"p","plugin":"geoip","config":{"allow":["fr"]}}`, "config.allow.0: 'fr' is not valid country: the code of this country is FR"},
		{`{"name":"p","plugin":"geoip","config":{"allow":["FR","EU"]}}`, "config.allow.1: 'EU' is not valid country: two letters are expected"},
		{`{"name":"p","plugin":"geoip","config":{"allow":["?"]}}`, "config.allow.0"},
		{`{"name":"p","plugin":"geoip","config":{"allow":[1]}}`, "config.allow.0"},
		{`{"name":"p","plugin":"geoip","config":{"header_name":"X-Forwarded-For"}}`, "config.header_name"},
		{`{"name":"p","plugin":"waf","config":{"rules":[{"name":"r","field":"ARGS","pattern":"("}]}}`, "config.rules.0.pattern"},
		{`{"name":"p","plugin":"waf","config":{"rules":[{"name":"r","field":"ARGS","pattern":"\\w{0,999}"}]}}`, "config.rules.0.pattern"},
		{`{"name":"p","plugin":"waf","config":{"rules":[{"name":"r","field":"ARGS","pattern":1}]}}`, "config.rules.0.pattern"},
		{`{"name":"p","plugin":"waf","config":{"rules":[{"name":"r","field":"ARGS"}]}}`, "config.rules.0"},
		{`{"name":"p","plugin":"waf","config":{"rules":[{"name":"r","field":"ARGS","conditions":[{"field":"ARGS","operator":"equals","values":["a"]}]}]}}`, "config.rules.0.field"},
		{`{"name":"p","plugin":"waf","config":{"rules":[{"name":"r","conditions":[{"field":"OTHER","operator":"equals","values":["a"]}]}]}}`, "config.rules.0.conditions.0.field"},
		{`{"name":"p","plugin":"waf","config":{"rules":[{"name":"r","conditions":[{"field":"ARGS","operator":"is","values":["a"]}]}]}}`, "config.rules.0.conditions.0.operator"},
		{`{"name":"p","plugin":"waf","config":{"rules":[{"name":"r","conditions":[{"field":"ARGS","operator":"matches","values":["("]}]}]}}`, "config.rules.0.conditions.0.values.0"},
		{`{"name":"p","plugin":"waf","config":{"rules":[{"name":"r","conditions":[{"field":"ARGS","operator":"matches","values":["a","b"]}]}]}}`, "config.rules.0.conditions.0.values"},
		{`{"name":"p","plugin":"waf","config":{"rules":[{"name":"r","conditions":[{"field":"CLIENT_IP","operator":"in_range","values":["10.0.0.0/64"]}]}]}}`, "config.rules.0.conditions.0.values.0"},
		{`{"name":"p","plugin":"waf","config":{"rules":[{"name":"r","conditions":[{"field":"ARGS","operator":"in_range","values":["10.0.0.0/8"]}]}]}}`, "config.rules.0.conditions.0.field"},
		{`{"name":"p","plugin":"waf","config":{"rules":[{"name":"r","conditions":[{"field":"CLIENT_IP","operator":"equals","values":["10.0.0.1"]}]}]}}`, "config.rules.0.conditions.0.field"},
		{`{"name":"p","plugin":"ban","config":{"never":["10.0.0.0/40"]}}`, "config.never.0"},
		{`{"name":"p","plugin":"ban","config":{"abuseipdb":{"score":90}}}`, "config.abuseipdb"},
		{`{"name":"p","plugin":"ban","config":{"refusals":1}}`, "config.refusals"},
		{`{"name":"p","plugin":"connection-limiting","config":{"connections":0}}`, "config.connections"},
		{`{"name":"p","plugin":"request-validator","service":"s"}`, "config"},
		{`{"name":"p","plugin":"request-validator","service":"s","config":{"document":{"swagger":"2.0","paths":{"/":{}}}}}`, "config.document"},
		{`{"name":"p","plugin":"tool-acl","service":"s","config":{"rules":[{"tools":["*"]}]}}`, "config.rules.0"},
		{`{"name":"p","plugin":"tool-acl","service":"s","config":{"everyone":["*_order"]}}`, "config.everyone.0"},
		{`{"name":"p","plugin":"under-attack","config":{"ends_at":"tomorrow"}}`, "config.ends_at"},
		{`{"name":"p","plugin":"response-cache","service":"s","config":{}}`, "ttl"},
		{`{"name":"p","plugin":"response-cache","service":"s","config":{"ttl":60,"rules":[{"name":"r","conditions":[{"field":"REQUEST_BODY","operator":"equals","values":["a"]}]}]}}`, "config.rules.0.conditions.0.field"},
		{`{"name":"p","plugin":"response-cache","service":"s","config":{"ttl":60,"rules":[{"name":"r","conditions":[{"field":"ARGS:a","operator":"matches","values":["a"]}]}]}}`, "config.rules.0.conditions.0.operator"},
		{`{"name":"p","plugin":"llm-cache","service":"s","config":{}}`, "ttl"},
		{`{"name":"p","plugin":"secret-mask","service":"s","config":{"types":["phone"]}}`, "config.types"},
		{`{"name":"p","plugin":"semantic-cache","service":"s","config":{"ttl":60,"embeddings":{"provider":"ollama","model":"m"}}}`, "judge"},
		{`{"name":"p","plugin":"upstream-auth","service":"s","config":{"secret":"../other/key"}}`, "config.secret"},
		{`{"name":"p","plugin":"webhook-signature","service":"s","config":{"provider":"github"}}`, "secret"},
		{`{"name":"p","plugin":"upstream-auth","service":"s","config":{"secret":"s","header_name":"Host"}}`, "config.header_name"},
		{`{"name":"p","plugin":"upstream-auth","service":"s","config":{"secret":"s","username":"a","query_name":"b"}}`, "config.query_name"},
		{`{"name":"p","plugin":"upstream-auth","service":"s","config":{"secret":"s","query_name":"b","scheme":"c"}}`, "config.scheme"},
		{`{"name":"p","plugin":"upstream-auth","service":"s","config":{"secret":"s","username":"a","oauth2":{"token_url":"https://a","client_id":"b"}}}`, "config.oauth2"},
		{`{"name":"p","plugin":"compression","service":"s","config":{"encodings":["deflate"]}}`, "config.encodings"},
		{`{"name":"p","plugin":"compression","service":"s","config":{"types":["text/*"]}}`, "config.types"},
		{`{"name":"p","plugin":"pricing","config":{"price":-1}}`, "config.price"},
		{`{"name":"p","plugin":"pricing","config":{"token_prices":[{"model":"m","input":1}]}}`, "config.token_prices.0"},
		{`{"name":"p","plugin":"pricing","config":{"price":1,"currency":"euro"}}`, "config.currency"},
		{`{"name":"p","plugin":"pricing","config":{"price":1,"budget":0}}`, "config.budget"},
	} {
		response, body := call(t, "POST", plugins, test.document, map[string]string{"Authorization": "Bearer " + token})
		// The path and the message of a problem are two fields.
		path, message, _ := strings.Cut(test.want, ": ")
		if response.StatusCode != 422 || !strings.Contains(body, path) || !strings.Contains(body, message) {
			t.Errorf("%s: got %d %s, want %q", test.document, response.StatusCode, body, test.want)
		}
	}
}
