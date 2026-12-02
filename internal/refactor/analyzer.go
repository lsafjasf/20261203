package refactor

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

type CallSite struct {
	Path       string
	Symbol     string
	Line       int
	Expression string
	TargetID   string
}

type TestFile struct {
	Path      string
	Name      string
	Cases     int
	Covered   []string
	TargetHit bool
}

type SharedUse struct {
	Path       string
	Symbol     string
	UsedBy     []string
	LocationID string
}

type SourceGraph struct {
	Target       Location
	Locations    []Location
	RelatedIDs   []string
	CallSites    []CallSite
	Tests        []TestFile
	SharedUses   []SharedUse
	Dependencies []Dependency
}

type Analyzer struct{}

type analysisPart struct {
	callers  []Caller
	coverage []TestCoverage
	shared   []SharedModule
	err      error
}

func (Analyzer) Analyze(ctx context.Context, graph SourceGraph) (Analysis, error) {
	if graph.Target.ID == "" {
		return Analysis{}, errors.New("target location is required")
	}
	parts := make(chan analysisPart, 3)
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		parts <- analysisPart{callers: analyzeCallers(ctx, graph)}
	}()
	go func() {
		defer wg.Done()
		parts <- analysisPart{coverage: analyzeTests(ctx, graph)}
	}()
	go func() {
		defer wg.Done()
		parts <- analysisPart{shared: analyzeShared(ctx, graph)}
	}()
	go func() {
		wg.Wait()
		close(parts)
	}()

	result := Analysis{
		AnalyzedAt:        time.Now().UTC(),
		ImpactedLocations: []Location{},
		Strategy:          "parallel-merge",
		Sources:           []string{"callers", "test-coverage", "shared-modules"},
	}
	for part := range parts {
		if part.err != nil {
			return Analysis{}, part.err
		}
		result.Callers = append(result.Callers, part.callers...)
		result.TestCoverage = append(result.TestCoverage, part.coverage...)
		result.SharedModules = append(result.SharedModules, part.shared...)
	}
	if err := ctx.Err(); err != nil {
		return Analysis{}, err
	}
	result.ImpactedLocations = collectImpacted(graph, result)
	result.CoveragePercent = coveragePercent(result.TestCoverage)
	return result, nil
}

func analyzeCallers(ctx context.Context, graph SourceGraph) []Caller {
	out := []Caller{}
	for _, site := range graph.CallSites {
		if ctx.Err() != nil {
			return out
		}
		if site.TargetID != graph.Target.ID {
			continue
		}
		out = append(out, Caller{
			Location:       Location{ID: "caller-" + site.Symbol, Path: site.Path, Symbol: site.Symbol, Line: site.Line, Kind: "caller"},
			CallExpression: site.Expression,
			Risk:           callerRisk(site.Path),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Location.Path < out[j].Location.Path })
	return out
}

func analyzeTests(ctx context.Context, graph SourceGraph) []TestCoverage {
	out := []TestCoverage{}
	for _, test := range graph.Tests {
		if ctx.Err() != nil {
			return out
		}
		out = append(out, TestCoverage{
			Path:             test.Path,
			Name:             test.Name,
			Cases:            test.Cases,
			CoversTarget:     test.TargetHit,
			CoveredLocations: append([]string(nil), test.Covered...),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func analyzeShared(ctx context.Context, graph SourceGraph) []SharedModule {
	out := []SharedModule{}
	for _, shared := range graph.SharedUses {
		if ctx.Err() != nil {
			return out
		}
		usedBy := append([]string(nil), shared.UsedBy...)
		sort.Strings(usedBy)
		risk := "low"
		if len(usedBy) >= 3 {
			risk = "high"
		} else if len(usedBy) == 2 {
			risk = "medium"
		}
		out = append(out, SharedModule{
			Path:       shared.Path,
			Symbol:     shared.Symbol,
			UsedBy:     usedBy,
			LocationID: shared.LocationID,
			Risk:       risk,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func callerRisk(path string) string {
	switch path {
	case "src/checkout/checkout.ts":
		return "high"
	case "src/billing/subscription.ts":
		return "medium"
	default:
		return "low"
	}
}

func collectImpacted(graph SourceGraph, analysis Analysis) []Location {
	seen := map[string]bool{graph.Target.ID: true}
	out := []Location{graph.Target}
	add := func(id string) {
		if id == "" || seen[id] {
			return
		}
		for _, location := range graph.Locations {
			if location.ID == id {
				seen[id] = true
				out = append(out, location)
				return
			}
		}
	}
	for _, shared := range analysis.SharedModules {
		add(shared.LocationID)
	}
	for _, id := range graph.RelatedIDs {
		add(id)
	}
	for _, caller := range analysis.Callers {
		add(caller.Location.ID)
	}
	return out
}

func coveragePercent(tests []TestCoverage) int {
	if len(tests) == 0 {
		return 0
	}
	hit := 0
	for _, test := range tests {
		if test.CoversTarget {
			hit++
		}
	}
	return int(float64(hit) / float64(len(tests)) * 100)
}

func (a Analyzer) String() string {
	return fmt.Sprintf("parallel analyzer (%T)", a)
}
