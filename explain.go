package main

import (
	"fmt"
	"hash/fnv"
	"sort"
	"strings"
	"time"
)

// explanationID 由规则与地域唯一确定一条说明，ID 保持 ASCII 以便放入 URL。
func explanationID(ruleID, region string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(ruleID + "::" + region))
	return fmt.Sprintf("%s-%08x", ruleID, h.Sum32())
}

// ComputeText 同时结合叠加优先级、地域与生效期生成说明正文。
func ComputeText(rule *Rule, region string, peers []*Rule) string {
	var b strings.Builder
	fmt.Fprintf(&b, "规则「%s」适用于 %s 地区，", rule.Name, region)
	fmt.Fprintf(&b, "生效期 %s 至 %s，",
		rule.Start.Format("2006-01-02"), rule.End.Format("2006-01-02"))
	if rule.Discount.Kind == "percent" {
		fmt.Fprintf(&b, "优惠为按 %.0f%% 结算。", rule.Discount.Value)
	} else {
		fmt.Fprintf(&b, "优惠为立减 ¥%.2f。", rule.Discount.Value)
	}
	fmt.Fprintf(&b, "叠加优先级 %d（数值越小越先结算）。", rule.Priority)

	var higher []string
	for _, p := range peers {
		if p.ID == rule.ID || !p.Active {
			continue
		}
		if !regionsOverlap(p.Regions, []string{region}) {
			continue
		}
		if periodsOverlap(p.Start, p.End, rule.Start, rule.End) && p.Priority < rule.Priority {
			higher = append(higher, fmt.Sprintf("「%s」(优先级 %d)", p.Name, p.Priority))
		}
	}
	if len(higher) > 0 {
		sort.Strings(higher)
		fmt.Fprintf(&b, "同地区同周期内 %s 先于本规则结算。", strings.Join(higher, "、"))
	} else {
		b.WriteString("同地区同周期内无更高优先级规则，本规则最先结算。")
	}
	return b.String()
}

func regionsOverlap(a, b []string) bool {
	set := map[string]bool{}
	for _, r := range a {
		set[r] = true
	}
	for _, r := range b {
		if set[r] {
			return true
		}
	}
	return false
}

func periodsOverlap(s1, e1, s2, e2 time.Time) bool {
	return s1.Before(e2) && s2.Before(e1)
}

// DetectConflicts 找出地域与生效期均重叠的启用规则，按地域分组并列展示。
func DetectConflicts(rules map[string]*Rule) []ConflictGroup {
	var active []*Rule
	for _, r := range rules {
		if r.Active {
			active = append(active, r)
		}
	}
	sort.Slice(active, func(i, j int) bool { return active[i].ID < active[j].ID })

	groups := map[string]*ConflictGroup{}
	for i := 0; i < len(active); i++ {
		for j := i + 1; j < len(active); j++ {
			a, b := active[i], active[j]
			if !periodsOverlap(a.Start, a.End, b.Start, b.End) {
				continue
			}
			for _, ra := range a.Regions {
				for _, rb := range b.Regions {
					if ra != rb {
						continue
					}
					g := groups[ra]
					if g == nil {
						g = &ConflictGroup{Region: ra}
						groups[ra] = g
					}
					g.addRule(a)
					g.addRule(b)
					g.extend(a, b)
				}
			}
		}
	}
	out := make([]ConflictGroup, 0, len(groups))
	for _, g := range groups {
		sort.Strings(g.RuleIDs)
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Region < out[j].Region })
	return out
}

func (g *ConflictGroup) addRule(r *Rule) {
	for _, id := range g.RuleIDs {
		if id == r.ID {
			return
		}
	}
	g.RuleIDs = append(g.RuleIDs, r.ID)
}

func (g *ConflictGroup) extend(a, b *Rule) {
	start := a.Start
	if b.Start.After(start) {
		start = b.Start
	}
	end := a.End
	if b.End.Before(end) {
		end = b.End
	}
	if g.OverlapStart.IsZero() || start.Before(g.OverlapStart) {
		g.OverlapStart = start
	}
	if g.OverlapEnd.IsZero() || end.After(g.OverlapEnd) {
		g.OverlapEnd = end
	}
}
