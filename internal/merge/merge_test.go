package merge

import (
	"testing"
	"time"

	"github.com/lsafjasf/auditserver/internal/domain"
)

func TestNormalizeIdentity(t *testing.T) {
	cases := map[string][2]string{
		"id_card:310101199003071234X": {"id_card", " 310101199003071234x "},
		"phone:13800138000":           {"phone", "138-0013 8000"},
	}
	for want, in := range cases {
		if got := NormalizeIdentity(in[0], in[1]); got != want {
			t.Fatalf("NormalizeIdentity(%q,%q)=%q, want %q", in[0], in[1], got, want)
		}
	}
}

func TestMergeGroupsAndDetectsConflict(t *testing.T) {
	key := NormalizeIdentity("phone", "13800138000")
	subs := []domain.RawSubmission{
		{
			SubmissionID: "S1", IdentityKey: key, SubmittedAt: time.Now().Add(time.Hour),
			Fields: map[string]string{"company": "甲公司", "name": "王强"},
		},
		{
			SubmissionID: "S2", IdentityKey: key, SubmittedAt: time.Now(),
			Fields: map[string]string{"company": "乙公司", "name": "王强"},
		},
	}
	apps := Merge(subs)
	if len(apps) != 1 {
		t.Fatalf("应归并为 1 个申请，实际 %d", len(apps))
	}
	app := apps[0]
	if len(app.SubmissionIDs) != 2 || app.SubmissionIDs[0] != "S2" {
		t.Fatalf("提交应按时间排序，实际 %v", app.SubmissionIDs)
	}
	var company domain.FieldState
	for _, f := range app.Fields {
		if f.Key == "company" {
			company = f
		}
	}
	if !company.Conflicting || len(company.Values) != 2 {
		t.Fatalf("company 字段应识别为冲突，实际 %+v", company)
	}
	if company.Value != "甲公司" {
		t.Fatalf("冲突字段候选值应取最新提交，实际 %q", company.Value)
	}
	if !HasConflict(app) || len(ConflictFields(app)) != 1 {
		t.Fatal("冲突筛选结果不正确")
	}
}
