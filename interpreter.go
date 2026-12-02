package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type mockInterpretation struct {
	Title       string
	Tree        *TreeNode
	Ambiguities []Ambiguity
	Summary     string
}

var (
	employeeGTE = regexp.MustCompile(`(?:员工|团队规模|规模)[^\d]{0,8}(\d+)\s*人?(?:以上|及以上|起)`)
	employeeGT  = regexp.MustCompile(`(?:员工|团队规模|规模)[^\d]{0,8}(?:超过|大于|多于|高于)\s*(\d+)`)
	employeeLT  = regexp.MustCompile(`(?:员工|团队规模|规模)[^\d]{0,8}(?:少于|低于|不足)\s*(\d+)`)
	revenueGT   = regexp.MustCompile(`(?:年度?收入|营收|ARR)[^\d]{0,10}(?:超过|大于|高于|至少|不少于)?\s*(\d+(?:\.\d+)?)`)
	healthGT    = regexp.MustCompile(`健康度[^\d]{0,8}(?:超过|大于|高于|至少|不少于)?\s*(\d+)`)
	healthLT    = regexp.MustCompile(`健康度[^\d]{0,8}(?:低于|少于|不足)\s*(\d+)`)
	inactive    = regexp.MustCompile(`(?:最近)?\s*(\d+)\s*天(?:未|没有|没)活跃`)
	ownerExpr   = regexp.MustCompile(`负责人(?:是|为)?\s*(周宁|林然|陈默|苏晴)`)
)

func mockInterpret(query string) mockInterpretation {
	query = strings.TrimSpace(query)
	normalized := strings.NewReplacer("，", " ", "。", " ", "、", " ", ",", " ").Replace(query)
	conds := []*TreeNode{}
	sequence := 0
	next := func() string {
		sequence++
		return fmt.Sprintf("cond-%d", sequence)
	}
	add := func(field, operator string, value any) *TreeNode {
		node := &TreeNode{
			ID: next(), Kind: nodeCondition, Field: field, Operator: operator, Value: value,
		}
		conds = append(conds, node)
		return node
	}

	industries := findAllOptions(normalized, []string{"SaaS", "制造", "医疗", "金融", "教育", "物流", "能源", "电商", "传媒", "咨询"})
	if len(industries) > 0 {
		if len(industries) == 1 {
			add("industry", "eq", industries[0])
		} else {
			children := make([]*TreeNode, 0, len(industries))
			for _, industry := range industries {
				children = append(children, &TreeNode{
					ID: next(), Kind: nodeCondition, Field: "industry", Operator: "eq", Value: industry,
				})
			}
			conds = append(conds, &TreeNode{
				ID: "group-industry", Kind: nodeGroup, Logic: "OR", Children: children,
			})
		}
	}

	regions := findAllOptions(normalized, []string{"华东", "华南", "华北", "西南", "华中", "海外"})
	for _, region := range regions {
		add("region", "eq", region)
	}

	if match := employeeGTE.FindStringSubmatch(normalized); len(match) > 0 {
		add("employees", "gte", parseNumber(match[1]))
	} else if match := employeeGT.FindStringSubmatch(normalized); len(match) > 0 {
		add("employees", "gt", parseNumber(match[1]))
	} else if match := employeeLT.FindStringSubmatch(normalized); len(match) > 0 {
		add("employees", "lt", parseNumber(match[1]))
	}

	ambiguities := []Ambiguity{}
	if strings.Contains(normalized, "高价值") {
		node := add("revenue", "gte", 500.0)
		node.ID = "cond-high-value"
		ambiguities = append(ambiguities, Ambiguity{
			ID: "amb-high-value", NodeID: node.ID, Phrase: "高价值", SelectedID: "revenue",
			Options: []AmbiguityOption{
				{
					ID: "revenue", Label: "年收入 ≥ 500 万", Field: "revenue", Operator: "gte", Value: 500.0,
					Description: "按商业价值口径，以年度收入作为高价值门槛。",
				},
				{
					ID: "health", Label: "健康度 ≥ 80 分", Field: "health", Operator: "gte", Value: 80.0,
					Description: "按客户质量口径，以账户健康度作为高价值门槛。",
				},
			},
			Explanation: "本地 mock 在“高价值”上存在两种常见口径，默认采用年收入 ≥ 500 万；条件树中可直接切换。",
		})
	}

	if match := revenueGT.FindStringSubmatch(normalized); len(match) > 0 {
		if !(len(ambiguities) > 0 && (strings.Contains(normalized, "高价值") && match[1] == "500")) {
			add("revenue", "gte", parseNumber(match[1]))
		}
	}

	if match := healthLT.FindStringSubmatch(normalized); len(match) > 0 {
		add("health", "lt", parseNumber(match[1]))
	} else if match := healthGT.FindStringSubmatch(normalized); len(match) > 0 {
		add("health", "gte", parseNumber(match[1]))
	}
	if match := inactive.FindStringSubmatch(normalized); len(match) > 0 {
		add("lastActiveDays", "gte", parseNumber(match[1]))
	}
	if match := ownerExpr.FindStringSubmatch(normalized); len(match) > 0 {
		add("owner", "eq", match[1])
	}

	statuses := findAllOptions(normalized, []string{"重点客户", "跟进中", "流失风险", "已成交", "潜客"})
	for _, status := range statuses {
		add("status", "eq", status)
	}

	if len(conds) == 0 {
		add("status", "eq", "重点客户")
	}
	tree := &TreeNode{ID: "root", Kind: nodeGroup, Logic: "AND", Children: conds}
	if len(conds) == 1 {
		tree.Children = conds
	}
	return mockInterpretation{
		Title: makeTitle(query, conds), Tree: tree, Ambiguities: ambiguities,
		Summary: fmt.Sprintf("本地 mock 识别出 %d 个条件，并保留了可编辑的分组结构。", len(collectConditions(tree))),
	}
}

func findAllOptions(text string, options []string) []string {
	result := []string{}
	for _, option := range options {
		if strings.Contains(text, option) {
			result = append(result, option)
		}
	}
	return result
}

func parseNumber(text string) float64 {
	value, _ := strconv.ParseFloat(text, 64)
	return value
}

func makeTitle(query string, conditions []*TreeNode) string {
	clean := strings.TrimSpace(query)
	clean = strings.TrimSuffix(clean, "。")
	runes := []rune(clean)
	if len(runes) > 18 {
		clean = string(runes[:18]) + "…"
	}
	if clean == "" {
		return "未命名筛选"
	}
	return clean
}
