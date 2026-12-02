// Package mock simulates tool impact-scope resolution and execution entirely
// locally. No external service is contacted: the "impact" of a tool action is
// derived deterministically from the tool name and its parameters.
package mock

import (
	"fmt"
	"sort"
	"strings"

	"toolconfirm/internal/plan"
)

// Impact is the locally simulated blast radius of a tool action.
type Impact struct {
	Tool      string   `json:"tool"`
	Summary   string   `json:"summary"`
	Resources []string `json:"resources"`
	Actions   []string `json:"actions"`
}

// ResolveImpact returns the simulated impact scope for the given tool and
// parameters. The result is deterministic: identical inputs always produce
// the same resources and permission actions.
func ResolveImpact(tool string, params map[string]any) Impact {
	resource := stringParam(params, "path")
	if resource == "" {
		resource = stringParam(params, "target")
	}

	switch tool {
	case "delete_file":
		return Impact{
			Tool:      tool,
			Summary:   fmt.Sprintf("simulated: permanently delete %q", resource),
			Resources: []string{resource},
			Actions:   []string{"file:delete"},
		}
	case "write_file":
		return Impact{
			Tool:      tool,
			Summary:   fmt.Sprintf("simulated: overwrite/create %q", resource),
			Resources: []string{resource},
			Actions:   []string{"file:write"},
		}
	case "send_message":
		channel := stringParam(params, "channel")
		return Impact{
			Tool:      tool,
			Summary:   fmt.Sprintf("simulated: publish a message to %q", channel),
			Resources: []string{channel},
			Actions:   []string{"message:send"},
		}
	default:
		keys := sortedKeys(params)
		return Impact{
			Tool:      tool,
			Summary:   fmt.Sprintf("simulated: run %q with params %s", tool, strings.Join(keys, ",")),
			Resources: []string{"local:mock-resource"},
			Actions:   []string{tool + ":run"},
		}
	}
}

// ScopeFor converts a simulated impact into the permission scope bound to a
// plan. Slices are copied and sorted so equal impacts yield equal scopes.
func ScopeFor(impact Impact) plan.Scope {
	actions := append([]string(nil), impact.Actions...)
	resources := append([]string(nil), impact.Resources...)
	sort.Strings(actions)
	sort.Strings(resources)
	return plan.Scope{Actions: actions, Resources: resources}
}

// Execute simulates running the tool and returns a fake execution result.
// It performs no real side effects; the returned payload is deterministic.
func Execute(p plan.Plan) map[string]any {
	impact := ResolveImpact(p.Tool, p.Params)
	return map[string]any{
		"tool":    p.Tool,
		"status":  "simulated-ok",
		"summary": impact.Summary,
		"touched": impact.Resources,
	}
}

func stringParam(params map[string]any, key string) string {
	if params == nil {
		return ""
	}
	if value, ok := params[key].(string); ok {
		return value
	}
	return ""
}

func sortedKeys(params map[string]any) []string {
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
