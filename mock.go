package main

import (
	"fmt"
	"hash/fnv"
	"regexp"
	"strings"
)

// mockAnalyzer 本地 mock：不连接真实数据库，确定性地生成
// 执行计划、风险说明、遗漏条件与计划差异。
type mockAnalyzer struct{}

var (
	fromRe  = regexp.MustCompile(`(?i)\bfrom\s+([a-zA-Z_][a-zA-Z0-9_]*)`)
	joinRe  = regexp.MustCompile(`(?i)\bjoin\s+([a-zA-Z_][a-zA-Z0-9_]*)`)
	whereRe = regexp.MustCompile(`(?i)\bwhere\b`)
	limitRe = regexp.MustCompile(`(?i)\blimit\s+\d+`)
)

// ExtractTables 从 SQL 中粗略提取涉及的表名。
func (mockAnalyzer) ExtractTables(sql string) []string {
	seen := map[string]bool{}
	var tables []string
	for _, re := range []*regexp.Regexp{fromRe, joinRe} {
		for _, m := range re.FindAllStringSubmatch(sql, -1) {
			t := strings.ToLower(m[1])
			if !seen[t] {
				seen[t] = true
				tables = append(tables, t)
			}
		}
	}
	if len(tables) == 0 {
		tables = []string{"orders"} // mock 默认表
	}
	return tables
}

// EstimateRows 估算影响行规模：基于 SQL 与表集合的确定性哈希。
func (mockAnalyzer) EstimateRows(sql string, tables []string) int64 {
	h := fnv.New64a()
	h.Write([]byte(strings.ToLower(strings.TrimSpace(sql))))
	base := int64(h.Sum64()%900000) + 10000
	if whereRe.MatchString(sql) {
		base /= 10
	}
	if limitRe.MatchString(sql) {
		base /= 5
	}
	if base < 1 {
		base = 1
	}
	return base * int64(len(tables))
}

// EvaluatePlan 依据当前索引版本生成执行计划。
// 索引版本越高，mock 假设可用索引越完善（模拟索引演进）。
func (a mockAnalyzer) EvaluatePlan(sql string, tables []string, indexVersion map[string]int, rows int64) Plan {
	hasWhere := whereRe.MatchString(sql)
	var steps []PlanStep
	fullScans := 0
	for _, t := range tables {
		step := PlanStep{Table: t, Rows: rows / int64(len(tables))}
		switch {
		case !hasWhere:
			step.Access = "ALL"
			step.Comment = "无 WHERE 条件，全表扫描"
			fullScans++
		case indexVersion[t] >= 2:
			step.Access = "ref"
			step.Key = fmt.Sprintf("idx_%s_v%d", t, indexVersion[t])
			step.Rows /= 100
			step.Comment = "命中索引（mock）"
		default:
			step.Access = "ALL"
			step.Comment = "有 WHERE 但无可用索引，全表扫描"
			fullScans++
		}
		if step.Rows < 1 {
			step.Rows = 1
		}
		steps = append(steps, step)
	}
	summary := fmt.Sprintf("%d 张表，%d 个全表扫描，预计扫描 %d 行", len(tables), fullScans, rows)
	return Plan{Steps: steps, Summary: summary}
}

// MissingConditions 检查遗漏条件。
func (mockAnalyzer) MissingConditions(sql string) []string {
	var missing []string
	lower := strings.ToLower(sql)
	if !whereRe.MatchString(sql) {
		missing = append(missing, "缺少 WHERE 过滤条件")
	}
	if strings.Contains(lower, "select") && !limitRe.MatchString(sql) {
		missing = append(missing, "缺少 LIMIT 限制返回行数")
	}
	if strings.Contains(lower, "delete") || strings.Contains(lower, "update") {
		if !strings.Contains(lower, "tenant_id") && !strings.Contains(lower, "id =") && !strings.Contains(lower, "id=") {
			missing = append(missing, "写操作缺少主键/租户隔离条件")
		}
	}
	if strings.Contains(lower, " like '%") {
		missing = append(missing, "LIKE 以通配符开头，索引失效")
	}
	return missing
}

// ExplainRisk 风险说明（mock 文案）。
func (mockAnalyzer) ExplainRisk(code, table string, rows int64) string {
	switch code {
	case "FULL_SCAN":
		return fmt.Sprintf("mock 分析：表 %s 发生全表扫描，预计扫描约 %d 行；数据量增长后耗时会线性上升，建议补充索引或过滤条件。", table, rows)
	case "MISSING_WHERE":
		return fmt.Sprintf("mock 分析：语句缺少 WHERE 条件，影响行规模约 %d 行，存在误操作全表的风险。", rows)
	case "MISSING_LIMIT":
		return fmt.Sprintf("mock 分析：查询未限制返回行数，可能一次拉取约 %d 行，建议增加 LIMIT 或分页。", rows)
	case "LARGE_ROWS":
		return fmt.Sprintf("mock 分析：影响行规模达到 %d 行，超过 500000 阈值，建议拆分批次执行并评估锁占用。", rows)
	default:
		return fmt.Sprintf("mock 分析：%s（影响行约 %d）。", code, rows)
	}
}

// DiffPlans 生成两次计划的差异说明（mock）。
func (mockAnalyzer) DiffPlans(oldPlan, newPlan Plan) []string {
	var changes []string
	oldSteps := map[string]PlanStep{}
	for _, st := range oldPlan.Steps {
		oldSteps[st.Table] = st
	}
	for _, st := range newPlan.Steps {
		prev, ok := oldSteps[st.Table]
		if !ok {
			changes = append(changes, fmt.Sprintf("表 %s：新增计划步骤 access=%s", st.Table, st.Access))
			continue
		}
		if prev.Access != st.Access || prev.Key != st.Key {
			changes = append(changes, fmt.Sprintf("表 %s：访问方式 %s -> %s（key: %s -> %s）", st.Table, prev.Access, st.Access, prev.Key, st.Key))
		}
		if prev.Rows != st.Rows {
			changes = append(changes, fmt.Sprintf("表 %s：预计扫描行数 %d -> %d", st.Table, prev.Rows, st.Rows))
		}
	}
	if len(changes) == 0 {
		changes = append(changes, "计划无变化（mock）")
	}
	return changes
}
