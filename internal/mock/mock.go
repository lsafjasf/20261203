// Package mock provides local tool results containing sensitive samples.
package mock

import "encoding/json"

// Tool is a mocked tool whose raw output contains sensitive fields.
type Tool struct {
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Kind    string          `json:"kind"` // log | config | user_data
	Payload json.RawMessage `json:"payload"`
}

// Tools returns the local mock set. All data is fictional.
func Tools() []Tool {
	return []Tool{
		{
			ID:   "tool-log-auth",
			Name: "auth-service log tail",
			Kind: "log",
			Payload: json.RawMessage(`{
  "tool": "log_tail",
  "service": "auth-service",
  "lines": [
    {"ts": "2026-12-03T09:14:02Z", "level": "INFO", "msg": "login ok", "user": {"id": "u-1024", "email": "li.wei@example.com", "phone": "13812345678"}},
    {"ts": "2026-12-03T09:14:11Z", "level": "WARN", "msg": "token refresh", "api_key": "sk-live-9f27ab41cd", "client_ip": "203.0.113.77"}
  ]
}`),
		},
		{
			ID:   "tool-config-db",
			Name: "database config dump",
			Kind: "config",
			Payload: json.RawMessage(`{
  "tool": "config_get",
  "service": "billing",
  "config": {
    "dsn": "postgres://billing:s3cretP%40ss@db.internal:5432/billing",
    "password": "s3cretP@ss",
    "tls": {"enabled": true, "client_cert_path": "/etc/pki/billing.pem"}
  }
}`),
		},
		{
			ID:   "tool-user-profile",
			Name: "user profile lookup",
			Kind: "user_data",
			Payload: json.RawMessage(`{
  "tool": "user_lookup",
  "user": {
    "id": "u-2048",
    "name": "Zhang Min",
    "email": "zhang.min@example.org",
    "id_card": "110101199003077777",
    "address": "Building 5, 88 Century Ave, Shanghai",
    "tags": ["vip", "beta-tester"]
  }
}`),
		},
	}
}

// Get returns one mock tool by ID.
func Get(id string) (Tool, bool) {
	for _, t := range Tools() {
		if t.ID == id {
			return t, true
		}
	}
	return Tool{}, false
}
