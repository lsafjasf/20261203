package gen

import (
	"fmt"
	"strings"
)

// Candidate is a raw test-case candidate supplied by the local mock.
type Candidate struct {
	Source        string
	Title         string
	Assertions    []string
	FieldsCovered []string
}

// MockProvider builds normal / exception / boundary candidates locally from
// the contract's boundary definitions. It never invents fields: candidates
// only cover fields declared in the contract.
type MockProvider struct{}

func (MockProvider) Candidates(c *Contract) []Candidate {
	var out []Candidate

	// Normal candidate: happy path covering every required field.
	var required []string
	for _, f := range c.Fields {
		if f.Required {
			required = append(required, f.Name)
		}
	}
	if len(required) > 0 {
		out = append(out, Candidate{
			Source:        SourceNormal,
			Title:         fmt.Sprintf("%s %s 正常请求", c.Method, c.Path),
			Assertions:    []string{"status == 200", "body.error == null"},
			FieldsCovered: required,
		})
	}

	// Exception candidates: one per required field (missing-field rejection).
	for _, f := range c.Fields {
		if !f.Required {
			continue
		}
		out = append(out, Candidate{
			Source: SourceException,
			Title:  fmt.Sprintf("缺少必填字段 %s 应被拒绝", f.Name),
			Assertions: []string{
				"status == 400",
				fmt.Sprintf("body.error contains %q", f.Name),
			},
			FieldsCovered: []string{f.Name},
		})
	}

	// Boundary candidates: derived from boundary definitions (min/max/enum).
	for _, f := range c.Fields {
		if f.Bound.Min != nil {
			out = append(out, Candidate{
				Source: SourceBoundary,
				Title:  fmt.Sprintf("字段 %s 下边界 %v", f.Name, *f.Bound.Min),
				Assertions: []string{
					fmt.Sprintf("%s >= %v accepted", f.Name, *f.Bound.Min),
					fmt.Sprintf("%s < %v rejected", f.Name, *f.Bound.Min),
				},
				FieldsCovered: []string{f.Name},
			})
		}
		if f.Bound.Max != nil {
			out = append(out, Candidate{
				Source: SourceBoundary,
				Title:  fmt.Sprintf("字段 %s 上边界 %v", f.Name, *f.Bound.Max),
				Assertions: []string{
					fmt.Sprintf("%s <= %v accepted", f.Name, *f.Bound.Max),
					fmt.Sprintf("%s > %v rejected", f.Name, *f.Bound.Max),
				},
				FieldsCovered: []string{f.Name},
			})
		}
		if len(f.Bound.Enum) > 0 {
			out = append(out, Candidate{
				Source: SourceBoundary,
				Title:  fmt.Sprintf("字段 %s 枚举取值 [%s]", f.Name, strings.Join(f.Bound.Enum, ", ")),
				Assertions: []string{
					fmt.Sprintf("%s in [%s] accepted", f.Name, strings.Join(f.Bound.Enum, ",")),
					fmt.Sprintf("%s not in enum rejected", f.Name),
				},
				FieldsCovered: []string{f.Name},
			})
		}
	}
	return out
}
