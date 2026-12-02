// Package impact computes startup, permission and compatibility risks by
// walking the configuration dependency graph.
package impact

import (
	"fmt"

	"configservice/internal/domain"
	"configservice/internal/graph"
	"configservice/internal/mock"
)

// ItemImpact is the analyzed risk for one affected configuration item.
type ItemImpact struct {
	ItemKey         string               `json:"itemKey"`
	DirectlyChanged bool                 `json:"directlyChanged"`
	ChangedFields   []string             `json:"changedFields,omitempty"`
	DependencyPaths [][]string           `json:"dependencyPaths"`
	Risks           domain.RiskSummary   `json:"risks"`
	Reasons         map[string][]string  `json:"reasons"`
	DefaultImpacts  []mock.DefaultImpact `json:"defaultImpacts,omitempty"`
}

// Report is the full recomputed impact for one analysis run.
type Report struct {
	ID          string                 `json:"id"`
	RootKeys    []string               `json:"rootKeys"`
	Trigger     string                 `json:"trigger"`
	ComputedAt  string                 `json:"computedAt"`
	Affected    []string               `json:"affected"`
	HighestRisk domain.RiskLevel       `json:"highestRisk"`
	Items       map[string]*ItemImpact `json:"items"`
}

// Analyzer evaluates risks on top of a dependency graph.
type Analyzer struct {
	sim *mock.Simulator
}

// NewAnalyzer builds an Analyzer with the local mock simulator.
func NewAnalyzer(sim *mock.Simulator) *Analyzer {
	return &Analyzer{sim: sim}
}

// Analyze recomputes impacts for the given changed root items. changedFields
// and candidateDefaults describe what changed on each root.
type RootChange struct {
	Key              string
	ChangedFields    []string
	CandidateDefault string
}

// Analyze walks downstream of every root and annotates startup, permission
// and compatibility risks along the dependency paths.
func (a *Analyzer) Analyze(g *graph.Graph, changes []RootChange, trigger string) *Report {
	rootSet := map[string]bool{}
	roots := make([]string, 0, len(changes))
	changedFields := map[string][]string{}
	candidateDefaults := map[string]string{}
	for _, change := range changes {
		if !rootSet[change.Key] {
			rootSet[change.Key] = true
			roots = append(roots, change.Key)
		}
		changedFields[change.Key] = append(changedFields[change.Key], change.ChangedFields...)
		candidateDefaults[change.Key] = change.CandidateDefault
	}

	affected := g.Affected(roots...)
	report := &Report{
		ID:          fmt.Sprintf("imp-%d", domain.NowUTCNano()),
		RootKeys:    roots,
		Trigger:     trigger,
		ComputedAt:  domain.NowUTC(),
		Affected:    affected,
		HighestRisk: domain.RiskNone,
		Items:       map[string]*ItemImpact{},
	}

	for _, key := range affected {
		item := g.Items[key]
		entry := &ItemImpact{
			ItemKey:         key,
			DirectlyChanged: rootSet[key],
			ChangedFields:   changedFields[key],
			Reasons:         map[string][]string{},
		}
		for _, root := range roots {
			entry.DependencyPaths = append(entry.DependencyPaths, g.PathsTo(root, key)...)
		}
		entry.Risks = a.evaluate(g, item, entry, candidateDefaults)
		if rootSet[key] {
			if candidate, ok := candidateDefaults[key]; ok && candidate != "" {
				entry.DefaultImpacts = a.sim.Simulate(item, candidate)
			}
		}
		report.Items[key] = entry
		report.HighestRisk = domain.MaxRisk(report.HighestRisk, highest(entry.Risks))
	}
	return report
}

func highest(r domain.RiskSummary) domain.RiskLevel {
	return domain.MaxRisk(domain.MaxRisk(r.Startup, r.Permission), r.Compatibility)
}

func (a *Analyzer) evaluate(g *graph.Graph, item *domain.ConfigItem, entry *ItemImpact,
	candidateDefaults map[string]string) domain.RiskSummary {

	startup := domain.RiskNone
	permission := domain.RiskNone
	compatibility := domain.RiskNone

	if item.StartupImpact {
		if entry.DirectlyChanged {
			startup = domain.RiskHigh
			entry.Reasons["startup"] = append(entry.Reasons["startup"],
				fmt.Sprintf("%s is read during process startup and is directly changed", item.Key))
		} else {
			startup = domain.RiskMedium
			entry.Reasons["startup"] = append(entry.Reasons["startup"],
				fmt.Sprintf("%s participates in startup sequencing and is reached via a changed dependency", item.Key))
		}
	}

	if level := permissionRisk(item.PermissionScope); level != domain.RiskNone {
		permission = level
		entry.Reasons["permission"] = append(entry.Reasons["permission"],
			fmt.Sprintf("%s requests %q permission scope", item.Key, item.PermissionScope))
	}

	if level := compatibilityRisk(item.Compatibility); level != domain.RiskNone {
		compatibility = level
		entry.Reasons["compatibility"] = append(entry.Reasons["compatibility"],
			fmt.Sprintf("%s declares %q compatibility behavior", item.Key, item.Compatibility))
	}

	for _, path := range entry.DependencyPaths {
		for idx, nodeKey := range path {
			if nodeKey == item.Key {
				continue
			}
			node := g.Items[nodeKey]
			if node == nil {
				continue
			}
			if node.StartupImpact && startup == domain.RiskNone {
				startup = domain.RiskMedium
			}
			if node.StartupImpact {
				entry.Reasons["startup"] = append(entry.Reasons["startup"],
					fmt.Sprintf("path %v crosses startup-critical item %q (step %d)", path, nodeKey, idx+1))
			}
			if level := permissionRisk(node.PermissionScope); level != domain.RiskNone {
				inherited := domain.RiskLow
				if level == domain.RiskHigh {
					inherited = domain.RiskMedium
				}
				if inherited.Severity() > permission.Severity() {
					permission = inherited
				}
				entry.Reasons["permission"] = append(entry.Reasons["permission"],
					fmt.Sprintf("path %v inherits scope %q from %q (step %d)", path, node.PermissionScope, nodeKey, idx+1))
			}
			if level := compatibilityRisk(node.Compatibility); level != domain.RiskNone {
				inherited := domain.RiskLow
				if level == domain.RiskHigh {
					inherited = domain.RiskMedium
				}
				if inherited.Severity() > compatibility.Severity() {
					compatibility = inherited
				}
				entry.Reasons["compatibility"] = append(entry.Reasons["compatibility"],
					fmt.Sprintf("path %v inherits %q compatibility from %q (step %d)", path, node.Compatibility, nodeKey, idx+1))
			}
		}
	}

	return domain.RiskSummary{Startup: startup, Permission: permission, Compatibility: compatibility}
}

func permissionRisk(scope string) domain.RiskLevel {
	switch scope {
	case "":
		return domain.RiskNone
	case "system", "admin":
		return domain.RiskHigh
	case "network", "filesystem":
		return domain.RiskMedium
	default:
		return domain.RiskLow
	}
}

func compatibilityRisk(behavior string) domain.RiskLevel {
	switch behavior {
	case "", "none":
		return domain.RiskNone
	case "breaking":
		return domain.RiskHigh
	case "guarded", "partial":
		return domain.RiskMedium
	default:
		return domain.RiskLow
	}
}
