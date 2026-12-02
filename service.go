package main

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

var ErrNotFound = errors.New("not found")

type Service struct {
	store *Store
	mock  mockAnalyzer
}

func NewService(store *Store) *Service {
	return &Service{store: store, mock: mockAnalyzer{}}
}

// buildRisksLocked 根据计划与遗漏条件生成风险项。
func (s *Service) buildRisksLocked(reviewID string, plan Plan, missing []string, rows int64) []Risk {
	var risks []Risk
	add := func(code, title, severity, explanation string) {
		risks = append(risks, Risk{
			ID: s.store.genIDLocked("risk"), ReviewID: reviewID,
			Code: code, Title: title, Severity: severity, Explanation: explanation,
		})
	}
	for _, step := range plan.Steps {
		if step.Access == "ALL" {
			add("FULL_SCAN", "全表扫描: "+step.Table, "high", s.mock.ExplainRisk("FULL_SCAN", step.Table, step.Rows))
		}
	}
	for _, m := range missing {
		switch m {
		case "缺少 WHERE 过滤条件":
			add("MISSING_WHERE", "缺少 WHERE 条件", "high", s.mock.ExplainRisk("MISSING_WHERE", "", rows))
		case "缺少 LIMIT 限制返回行数":
			add("MISSING_LIMIT", "缺少 LIMIT", "medium", s.mock.ExplainRisk("MISSING_LIMIT", "", rows))
		default:
			add("MISSING_CONDITION", m, "medium", s.mock.ExplainRisk(m, "", rows))
		}
	}
	if rows > 500000 {
		add("LARGE_ROWS", "影响行规模过大", "high", s.mock.ExplainRisk("LARGE_ROWS", "", rows))
	}
	return risks
}

// CreateReview 拍摄查询快照并创建评审，绑定当前表结构与索引版本。
func (s *Service) CreateReview(sql string) (Review, error) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()

	tables := s.mock.ExtractTables(sql)
	schemaV := map[string]int{}
	indexV := map[string]int{}
	for _, t := range tables {
		schemaV[t] = versionOr(s.store.data.Schema.SchemaVersion, t, 1)
		indexV[t] = versionOr(s.store.data.Schema.IndexVersion, t, 1)
	}
	rows := s.mock.EstimateRows(sql, tables)
	now := time.Now().UTC()

	snap := QuerySnapshot{
		ID: s.store.genIDLocked("snap"), SQL: sql, Tables: tables,
		SchemaVersion: schemaV, IndexVersion: indexV,
		AffectedRows: rows, CapturedAt: now,
	}
	review := Review{
		ID: s.store.genIDLocked("rev"), SnapshotID: snap.ID, SQL: sql, Tables: tables,
		Status: StatusOpen, Version: 1,
		SchemaVersion: schemaV, IndexVersion: indexV, AffectedRows: rows,
		CreatedAt: now, UpdatedAt: now,
	}
	review.Plan = s.mock.EvaluatePlan(sql, tables, indexV, rows)
	review.MissingConditions = s.mock.MissingConditions(sql)
	review.Risks = s.buildRisksLocked(review.ID, review.Plan, review.MissingConditions, rows)

	s.store.data.Snapshots = append(s.store.data.Snapshots, snap)
	s.store.data.Reviews = append(s.store.data.Reviews, review)
	return review, s.store.saveLocked()
}

func versionOr(m map[string]int, table string, def int) int {
	if v, ok := m[table]; ok {
		return v
	}
	return def
}

// reevaluateLocked 用当前版本重新评估评审：归档旧风险、迁移仍命中的确认、
// 生成计划差异。已确认项只迁移或标记 stale，绝不删除。
func (s *Service) reevaluateLocked(r *Review, reason string) PlanDiff {
	schemaV := map[string]int{}
	indexV := map[string]int{}
	for _, t := range r.Tables {
		schemaV[t] = versionOr(s.store.data.Schema.SchemaVersion, t, 1)
		indexV[t] = versionOr(s.store.data.Schema.IndexVersion, t, 1)
	}
	rows := s.mock.EstimateRows(r.SQL, r.Tables)
	newPlan := s.mock.EvaluatePlan(r.SQL, r.Tables, indexV, rows)
	diff := PlanDiff{ReviewID: r.ID, Changes: s.mock.DiffPlans(r.Plan, newPlan)}

	oldRisks := r.Risks
	newRisks := s.buildRisksLocked(r.ID, newPlan, s.mock.MissingConditions(r.SQL), rows)
	newVersion := r.Version + 1

	// 按风险 code+title 迁移确认：相同风险在新一轮仍存在时，
	// 旧确认跟随到新风险并保持有效（基线推进到新版本，不被静默清除）；
	// 风险消失则确认留在归档风险上并标记 stale。
	riskKey := func(code, title string) string { return code + "|" + title }
	newByKey := map[string][]int{}
	for i, nr := range newRisks {
		key := riskKey(nr.Code, nr.Title)
		newByKey[key] = append(newByKey[key], i)
	}
	for ci, c := range s.store.data.Confirmations {
		if c.ReviewID != r.ID {
			continue
		}
		oldKey := ""
		for _, or := range oldRisks {
			if or.ID == c.RiskID {
				oldKey = riskKey(or.Code, or.Title)
				break
			}
		}
		if oldKey == "" {
			continue
		}
		if idxs, ok := newByKey[oldKey]; ok && len(idxs) > 0 {
			s.store.data.Confirmations[ci].RiskID = newRisks[idxs[0]].ID
			s.store.data.Confirmations[ci].BaseVersion = newVersion
			newByKey[oldKey] = idxs[1:]
		} else {
			s.store.data.Confirmations[ci].Stale = true
		}
	}

	// 旧风险归档保留，写入 risks_archive.json。
	for i := range oldRisks {
		oldRisks[i].Archived = true
		s.store.data.RisksArchive = append(s.store.data.RisksArchive, oldRisks[i])
	}

	r.Plan = newPlan
	r.MissingConditions = s.mock.MissingConditions(r.SQL)
	r.Risks = newRisks
	r.SchemaVersion = schemaV
	r.IndexVersion = indexV
	r.AffectedRows = rows
	r.Version = newVersion
	r.Status = StatusReopened
	r.ReopenReason = reason
	r.UpdatedAt = time.Now().UTC()
	return diff
}

// Reevaluate 手动重新评估执行计划与遗漏条件。
func (s *Service) Reevaluate(reviewID string) (PlanDiff, error) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	for i := range s.store.data.Reviews {
		if s.store.data.Reviews[i].ID == reviewID {
			diff := s.reevaluateLocked(&s.store.data.Reviews[i], "手动重新评估")
			return diff, s.store.saveLocked()
		}
	}
	return PlanDiff{}, ErrNotFound
}

// ApplySchemaChange 表结构或索引版本变化：只重开绑定了该表的评审，
// 其余评审不受影响。kind 为 "schema" 或 "index"。
func (s *Service) ApplySchemaChange(table, kind string) ([]PlanDiff, error) {
	if kind != "schema" && kind != "index" {
		return nil, fmt.Errorf("kind 必须是 schema 或 index")
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()

	versions := s.store.data.Schema.SchemaVersion
	if kind == "index" {
		versions = s.store.data.Schema.IndexVersion
	}
	versions[table] = versionOr(versions, table, 1) + 1
	newV := versions[table]

	var diffs []PlanDiff
	for i := range s.store.data.Reviews {
		r := &s.store.data.Reviews[i]
		bound := r.SchemaVersion
		if kind == "index" {
			bound = r.IndexVersion
		}
		v, ok := bound[table]
		if !ok || v >= newV {
			continue // 未绑定该表或已是最新版本，不重开
		}
		reason := fmt.Sprintf("表 %s 的%s版本 %d -> %d", table, map[string]string{"schema": "表结构", "index": "索引"}[kind], v, newV)
		diffs = append(diffs, s.reevaluateLocked(r, reason))
	}
	return diffs, s.store.saveLocked()
}

// Confirm 提交人工确认。所有确认都追加保留（含并发提交），
// 不同操作者对同一风险决策不一致时双方均标记冲突，不覆盖、不删除。
func (s *Service) Confirm(riskID, operator, decision, note string, baseVersion int) (Confirmation, error) {
	if operator == "" {
		return Confirmation{}, fmt.Errorf("operator 不能为空")
	}
	if decision != DecisionAccept && decision != DecisionDismiss {
		return Confirmation{}, fmt.Errorf("decision 必须是 accept 或 dismiss")
	}
	s.store.mu.Lock()
	defer s.store.mu.Unlock()

	ri, risk := s.findRiskLocked(riskID)
	if risk == nil {
		return Confirmation{}, ErrNotFound
	}
	review := &s.store.data.Reviews[ri]

	conf := Confirmation{
		ID: s.store.genIDLocked("conf"), RiskID: riskID, ReviewID: review.ID,
		Operator: operator, Decision: decision, Note: note,
		BaseVersion: baseVersion, Stale: baseVersion != review.Version,
		CreatedAt: time.Now().UTC(),
	}
	// 并发/分歧检测：同一风险上已有其他操作者的不同决策，则新旧确认都标记冲突。
	for i := range s.store.data.Confirmations {
		c := &s.store.data.Confirmations[i]
		if c.RiskID == riskID && c.Operator != operator && c.Decision != decision {
			c.Conflict = true
			conf.Conflict = true
		}
	}
	s.store.data.Confirmations = append(s.store.data.Confirmations, conf)
	s.refreshStatusLocked(review)
	return conf, s.store.saveLocked()
}

// refreshStatusLocked 全部活跃风险都有当前版本且无冲突的确认时，评审置为 confirmed。
func (s *Service) refreshStatusLocked(r *Review) {
	if len(r.Risks) == 0 {
		return
	}
	for _, risk := range r.Risks {
		ok := false
		for _, c := range s.store.data.Confirmations {
			if c.RiskID == risk.ID && !c.Stale && !c.Conflict && c.BaseVersion == r.Version {
				ok = true
				break
			}
		}
		if !ok {
			if r.Status == StatusConfirmed {
				r.Status = StatusOpen // 防御：确认被标记冲突后回退
			}
			return
		}
	}
	r.Status = StatusConfirmed
	r.ReopenReason = ""
	r.UpdatedAt = time.Now().UTC()
}

func (s *Service) findRiskLocked(riskID string) (int, *Risk) {
	for ri := range s.store.data.Reviews {
		for i := range s.store.data.Reviews[ri].Risks {
			if s.store.data.Reviews[ri].Risks[i].ID == riskID {
				return ri, &s.store.data.Reviews[ri].Risks[i]
			}
		}
	}
	return -1, nil
}

// ListReviews 返回评审列表及每个风险的确认情况（含操作者与冲突）。
func (s *Service) ListReviews() []ReviewView {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	views := make([]ReviewView, 0, len(s.store.data.Reviews))
	for _, r := range s.store.data.Reviews {
		views = append(views, s.buildViewLocked(r))
	}
	sort.Slice(views, func(i, j int) bool { return views[i].ID < views[j].ID })
	return views
}

func (s *Service) buildViewLocked(r Review) ReviewView {
	v := ReviewView{Review: r}
	for _, risk := range r.Risks {
		rv := RiskView{Risk: risk}
		for _, c := range s.store.data.Confirmations {
			if c.RiskID == risk.ID {
				rv.Confirmations = append(rv.Confirmations, c)
			}
		}
		v.RiskViews = append(v.RiskViews, rv)
	}
	return v
}

// ArchivedRisks 返回旧风险及其确认（已确认项随归档保留，可审计）。
func (s *Service) ArchivedRisks() []RiskView {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	var views []RiskView
	for _, risk := range s.store.data.RisksArchive {
		rv := RiskView{Risk: risk}
		for _, c := range s.store.data.Confirmations {
			if c.RiskID == risk.ID {
				rv.Confirmations = append(rv.Confirmations, c)
			}
		}
		views = append(views, rv)
	}
	return views
}

func (s *Service) Snapshots() []QuerySnapshot {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	out := make([]QuerySnapshot, len(s.store.data.Snapshots))
	copy(out, s.store.data.Snapshots)
	return out
}

func (s *Service) Schema() SchemaState {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	return s.store.data.Schema
}

// ReviewView 评审视图：附带每个风险的确认记录。
type ReviewView struct {
	Review
	RiskViews []RiskView `json:"riskViews"`
}

type RiskView struct {
	Risk
	Confirmations []Confirmation `json:"confirmations,omitempty"`
}
