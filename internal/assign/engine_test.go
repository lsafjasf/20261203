package assign

import (
	"path/filepath"
	"testing"
	"time"

	"contractdispatch/internal/domain"
	"contractdispatch/internal/store"
)

func testEngine(t *testing.T) (*Engine, *store.Store) {
	t.Helper()
	base := t.TempDir()
	st, err := store.New(filepath.Join(base, "data"))
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	fixed := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	engine := NewEngine(st, func() time.Time { return fixed })

	reviewers := []domain.Reviewer{
		{ID: "r1", Name: "R1", ClauseVersions: []string{"v1", "v2"}, Capacity: 2, Specialties: []string{"违约"}},
		{ID: "r2", Name: "R2", ClauseVersions: []string{"v2"}, Capacity: 1, Specialties: []string{"付款"}},
		{ID: "r3", Name: "R3", ClauseVersions: []string{"v3"}, Capacity: 5},
	}
	if err := st.SaveReviewers(reviewers); err != nil {
		t.Fatalf("save reviewers: %v", err)
	}
	return engine, st
}

func demoInput() ParseInput {
	return ParseInput{
		ContractID: "c1",
		Name:       "测试合同",
		Clauses: []ParseClause{
			{ID: "k1", Title: "付款方式", Text: "分期支付价款", Version: "v2"},
			{ID: "k2", Title: "违约责任", Text: "逾期赔偿与滞纳金", Version: "v2"},
			{ID: "k3", Title: "知识产权许可", Text: "专利著作权许可", Version: "v3"},
		},
	}
}

func TestDispatch_VersionCapacityAndRisk(t *testing.T) {
	engine, st := testEngine(t)

	if _, err := engine.ParseContract(demoInput()); err != nil {
		t.Fatalf("parse: %v", err)
	}

	assignments, err := st.LoadAssignments()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	byClause := map[string]domain.Assignment{}
	for _, a := range assignments {
		byClause[a.ClauseID] = a
	}

	// v3 条款只能分派给 r3。
	if got := byClause["k3"].ReviewerID; got != "r3" {
		t.Fatalf("k3 reviewer = %q, want r3 (版本匹配)", got)
	}
	// 两条 v2 条款在 r1/r2 间按容量与专长分配，且 r2 容量仅 1。
	if byClause["k1"].Status != domain.StatusAuto || byClause["k2"].Status != domain.StatusAuto {
		t.Fatalf("v2 clauses should be auto assigned: %+v", byClause)
	}
	if byClause["k1"].ReviewerID == byClause["k2"].ReviewerID && byClause["k1"].ReviewerID == "r2" {
		t.Fatalf("r2 capacity=1 cannot take both v2 clauses")
	}

	risks, err := st.LoadRisks()
	if err != nil || len(risks) != 3 {
		t.Fatalf("risks = %d, err=%v", len(risks), err)
	}
	for _, risk := range risks {
		if len(risk.Factors) == 0 || risk.Score < 0 || risk.Score > 100 {
			t.Fatalf("risk basis not explainable: %+v", risk)
		}
	}
}

func TestBlockedWhenNoCapacityOrVersion(t *testing.T) {
	engine, st := testEngine(t)
	in := demoInput()
	// 只支持 v9 的条款：无版本匹配 → blocked。
	in.Clauses = append(in.Clauses, ParseClause{ID: "k4", Title: "新条款", Text: "特殊安排", Version: "v9"})
	if _, err := engine.ParseContract(in); err != nil {
		t.Fatalf("parse: %v", err)
	}
	assignments, _ := st.LoadAssignments()
	for _, a := range assignments {
		if a.ClauseID == "k4" && a.Status != domain.StatusBlocked {
			t.Fatalf("k4 = %s, want blocked", a.Status)
		}
	}
}

func TestManualAndOpinionsSurviveReparse(t *testing.T) {
	engine, st := testEngine(t)
	if _, err := engine.ParseContract(demoInput()); err != nil {
		t.Fatalf("parse: %v", err)
	}

	// 人工改派 k1 → r1（即使后续解析也不可覆盖）。
	if _, err := engine.Reassign(ReassignInput{
		ContractID: "c1", ClauseID: "k1", ToUserID: "r1", Operator: "tester", Note: "需要专长",
	}); err != nil {
		t.Fatalf("reassign: %v", err)
	}

	// 提交一条已审意见。
	if _, err := engine.SubmitOpinion(OpinionInput{
		ContractID: "c1", ClauseID: "k2", ReviewerID: "r2", Content: "付款节奏需调整",
	}); err != nil {
		t.Fatalf("opinion: %v", err)
	}

	// 再次解析同一合同。
	if _, err := engine.ParseContract(demoInput()); err != nil {
		t.Fatalf("reparse: %v", err)
	}

	assignments, _ := st.LoadAssignments()
	for _, a := range assignments {
		if a.ClauseID == "k1" {
			if a.Status != domain.StatusManual || a.ReviewerID != "r1" {
				t.Fatalf("manual assignment overwritten: %+v", a)
			}
		}
	}
	opinions, _ := st.LoadOpinions()
	if len(opinions) != 1 || opinions[0].Content != "付款节奏需调整" {
		t.Fatalf("opinion lost or overwritten: %+v", opinions)
	}
	reassigns, _ := st.LoadReassignments()
	if len(reassigns) != 1 {
		t.Fatalf("reassignment audit missing: %d", len(reassigns))
	}
}

func TestCapacityChangeOnlyRecalcsUnconfirmed(t *testing.T) {
	engine, st := testEngine(t)
	if _, err := engine.ParseContract(demoInput()); err != nil {
		t.Fatalf("parse: %v", err)
	}

	// 确认 k2，确认路径在容量变化时保持不动。
	if _, err := engine.Confirm("c1", "k2"); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	// 人工锁定 k1。
	if _, err := engine.Reassign(ReassignInput{
		ContractID: "c1", ClauseID: "k1", ToUserID: "r1", Operator: "tester", Note: "锁定",
	}); err != nil {
		t.Fatalf("reassign: %v", err)
	}

	assignmentsBefore, _ := st.LoadAssignments()
	before := map[string]domain.Assignment{}
	for _, a := range assignmentsBefore {
		before[a.ClauseID] = a
	}

	if _, err := engine.UpdateCapacity("r3", 10); err != nil {
		t.Fatalf("capacity: %v", err)
	}

	assignmentsAfter, _ := st.LoadAssignments()
	for _, a := range assignmentsAfter {
		old := before[a.ClauseID]
		if (old.Status == domain.StatusConfirmed || old.Status == domain.StatusManual) &&
			(a.ReviewerID != old.ReviewerID || a.Status != old.Status) {
			t.Fatalf("pinned path %s changed: old=%+v new=%+v", a.ClauseID, old, a)
		}
	}

	snapshots, _ := st.LoadSnapshots()
	last := snapshots[len(snapshots)-1]
	if last.Reason != "capacity-change" {
		t.Fatalf("last snapshot reason = %q, want capacity-change", last.Reason)
	}
}
