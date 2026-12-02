package service

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"defectreview/internal/model"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	svc, err := New(t.TempDir(), false)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return svc
}

func mustIntake(t *testing.T, svc *Service, input IntakeInput) IntakeResult {
	t.Helper()
	result, err := svc.Intake(input)
	if err != nil {
		t.Fatalf("Intake: %v", err)
	}
	return result
}

func TestIntakeDeduplicatesAndMockEnriches(t *testing.T) {
	svc := newTestService(t)
	first := mustIntake(t, svc, IntakeInput{
		From:    "a@example.com",
		Subject: "导出报表一直转圈",
		Body:    "选择日期后点击导出，进度条卡住并超时。",
		Fields:  map[string]string{"component": "报表中心"},
	})
	if !first.Created || first.Duplicate {
		t.Fatalf("expected new report, got %#v", first)
	}
	detail, err := svc.Get(first.ReportID)
	if err != nil {
		t.Fatal(err)
	}
	severity := detail.Report.Fields[model.FieldSeverity]
	if severity == nil || severity.Suggestion == nil || severity.Suggestion.Status != model.SuggestionPending {
		t.Fatalf("expected pending mock severity suggestion, got %#v", severity)
	}
	second := mustIntake(t, svc, IntakeInput{
		From:    "b@example.com",
		Subject: "Re: 导出报表一直转圈",
		Body:    "补充环境信息。",
		Fields:  map[string]string{"environment": "Chrome 131 / Windows 11"},
	})
	if !second.Duplicate || second.ReportID != first.ReportID {
		t.Fatalf("expected duplicate merged into %s, got %#v", first.ReportID, second)
	}
	if len(second.MergedFields) != 1 || second.MergedFields[0] != model.FieldEnvironment {
		t.Fatalf("expected environment merged, got %#v", second.MergedFields)
	}
	detail, err = svc.Get(first.ReportID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Report.Sources) != 2 || detail.Report.ActiveSources() != 2 {
		t.Fatalf("expected two active sources, got %d", len(detail.Report.Sources))
	}
}

func TestLockedFieldSurvivesLaterEmail(t *testing.T) {
	svc := newTestService(t)
	first := mustIntake(t, svc, IntakeInput{
		From:    "a@example.com",
		Subject: "导出报表一直转圈",
		Body:    "导出超时。",
		Fields:  map[string]string{"component": "报表中心", "severity": "高"},
	})
	if _, err := svc.Review(first.ReportID, ReviewInput{
		Actor:     "alice",
		Decisions: []Decision{{Field: model.FieldSeverity, Action: "lock"}},
	}); err != nil {
		t.Fatalf("Review lock: %v", err)
	}
	second := mustIntake(t, svc, IntakeInput{
		From:    "b@example.com",
		Subject: "Re: 导出报表一直转圈",
		Body:    "我认为更严重。",
		Fields:  map[string]string{"severity": "严重"},
	})
	if len(second.Conflicts) != 1 || second.Conflicts[0].Kind != model.ConflictLocked {
		t.Fatalf("expected locked-field conflict, got %#v", second.Conflicts)
	}
	detail, err := svc.Get(first.ReportID)
	if err != nil {
		t.Fatal(err)
	}
	severity := detail.Report.Fields[model.FieldSeverity]
	if severity.Value != "高" || !severity.Locked {
		t.Fatalf("locked severity was overwritten: %#v", severity)
	}
	if detail.Report.OpenConflicts() != 1 {
		t.Fatalf("expected one open conflict, got %d", detail.Report.OpenConflicts())
	}
}

func TestConcurrentSupplementsMergeOnlyMissingFields(t *testing.T) {
	svc := newTestService(t)
	first := mustIntake(t, svc, IntakeInput{
		From:    "a@example.com",
		Subject: "搜索结果偶发为空",
		Body:    "搜索后结果区偶尔为空。",
		Fields:  map[string]string{"component": "搜索与筛选"},
	})
	type outcome struct {
		result *SupplementResult
		err    error
	}
	outcomes := make(chan outcome, 2)
	var wg sync.WaitGroup
	for _, item := range []struct{ actor, value string }{
		{"alice@example.com", "高"},
		{"bob@example.com", "低"},
	} {
		wg.Add(1)
		go func(actor, value string) {
			defer wg.Done()
			result, err := svc.Supplement(first.ReportID, SupplementInput{
				Actor:   actor,
				From:    actor,
				Subject: "补充严重程度",
				Fields:  map[string]string{model.FieldSeverity: value},
			})
			outcomes <- outcome{result: result, err: err}
		}(item.actor, item.value)
	}
	wg.Wait()
	close(outcomes)
	merged, conflicted := 0, 0
	for item := range outcomes {
		if item.err != nil {
			t.Fatalf("Supplement: %v", item.err)
		}
		merged += len(item.result.MergedFields)
		conflicted += len(item.result.Conflicts)
	}
	if merged != 1 || conflicted != 1 {
		t.Fatalf("expected exactly one merge and one conflict, got merged=%d conflicts=%d", merged, conflicted)
	}
	detail, err := svc.Get(first.ReportID)
	if err != nil {
		t.Fatal(err)
	}
	value := detail.Report.FieldValue(model.FieldSeverity)
	if value != "高" && value != "低" {
		t.Fatalf("unexpected severity %q", value)
	}
	if detail.Report.OpenConflicts() != 1 {
		t.Fatalf("expected one open conflict, got %d", detail.Report.OpenConflicts())
	}
}

func TestWithdrawalClearsUnlockedSourceFieldsAndKeepsLockedOnes(t *testing.T) {
	svc := newTestService(t)
	first := mustIntake(t, svc, IntakeInput{
		From:    "a@example.com",
		Subject: "支付后订单状态未更新",
		Body:    "支付完成但订单仍显示待支付。",
		Fields:  map[string]string{"component": "支付与订单"},
	})
	if _, err := svc.Review(first.ReportID, ReviewInput{
		Actor:     "alice",
		Decisions: []Decision{{Field: model.FieldTitle, Action: "lock"}},
	}); err != nil {
		t.Fatal(err)
	}
	withdrawal, report, err := svc.WithdrawSource(first.ReportID, first.SourceID, WithdrawInput{
		Actor:  "alice",
		Reason: "来源方要求撤回",
	})
	if err != nil {
		t.Fatalf("WithdrawSource: %v", err)
	}
	if report.FieldValue(model.FieldTitle) != "支付后订单状态未更新" {
		t.Fatalf("locked title should be kept, got %q", report.FieldValue(model.FieldTitle))
	}
	if report.FieldValue(model.FieldDescription) != "" {
		t.Fatalf("description should be cleared, got %q", report.FieldValue(model.FieldDescription))
	}
	if report.FieldValue(model.FieldComponent) != "" {
		t.Fatalf("component should be cleared, got %q", report.FieldValue(model.FieldComponent))
	}
	if !contains(withdrawal.ProtectedFields, model.FieldTitle) {
		t.Fatalf("expected title in protected fields: %#v", withdrawal.ProtectedFields)
	}
	if !contains(withdrawal.ClearedFields, model.FieldDescription) {
		t.Fatalf("expected description in cleared fields: %#v", withdrawal.ClearedFields)
	}
	if report.Status != StatusWithdrawn {
		t.Fatalf("expected withdrawn status, got %q", report.Status)
	}
	detail, err := svc.Get(first.ReportID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Withdrawals) != 1 || len(detail.Report.Sources) != 1 || !detail.Report.Sources[0].Withdrawn {
		t.Fatalf("withdrawal was not persisted: %#v", detail.Withdrawals)
	}
}

func TestEvidenceAndVersionsPersistToJSON(t *testing.T) {
	dir := t.TempDir()
	svc, err := New(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	first := mustIntake(t, svc, IntakeInput{
		From:    "a@example.com",
		Subject: "附件上传失败",
		Body:    "上传大于 5MB 的文件失败。",
	})
	evidence, err := svc.AddEvidence(first.ReportID, EvidenceInput{
		Name:    "console.log",
		Note:    "上传返回 413",
		Data:    base64.StdEncoding.EncodeToString([]byte("request failed with 413")),
		AddedBy: "alice",
	})
	if err != nil {
		t.Fatal(err)
	}
	if evidence.StoredPath == "" || evidence.SHA256 == "" || evidence.Size == 0 {
		t.Fatalf("expected stored evidence metadata, got %#v", evidence)
	}
	path := filepath.Join(dir, filepath.FromSlash(evidence.StoredPath))
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read stored attachment: %v", err)
	}
	if string(payload) != "request failed with 413" {
		t.Fatalf("unexpected attachment contents %q", payload)
	}
	for _, name := range []string{"reports.json", "versions.json", "evidence.json"} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if !strings.Contains(string(raw), "schema") {
			t.Fatalf("%s is not a JSON store document", name)
		}
	}
	reloaded, err := New(dir, false)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	detail, err := reloaded.Get(first.ReportID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Evidence) != 1 || detail.Evidence[0].Note != "上传返回 413" {
		t.Fatalf("evidence did not reload: %#v", detail.Evidence)
	}
	if len(detail.Versions) < 2 {
		t.Fatalf("expected intake and evidence versions, got %d", len(detail.Versions))
	}
}

func TestResolveConflictExplicitlyUsesIncomingValue(t *testing.T) {
	svc := newTestService(t)
	first := mustIntake(t, svc, IntakeInput{
		From:    "a@example.com",
		Subject: "搜索结果偶发为空",
		Body:    "结果区偶发为空。",
		Fields:  map[string]string{"severity": "高"},
	})
	if _, err := svc.Review(first.ReportID, ReviewInput{
		Actor:     "alice",
		Decisions: []Decision{{Field: model.FieldSeverity, Action: "lock"}},
	}); err != nil {
		t.Fatal(err)
	}
	second := mustIntake(t, svc, IntakeInput{
		From:    "b@example.com",
		Subject: "Re: 搜索结果偶发为空",
		Body:    "希望降级。",
		Fields:  map[string]string{"severity": "低"},
	})
	if len(second.Conflicts) != 1 {
		t.Fatalf("expected conflict, got %#v", second.Conflicts)
	}
	report, err := svc.ResolveConflict(first.ReportID, second.Conflicts[0].ID, ConflictResolutionInput{
		Actor:  "alice",
		Action: "use_incoming",
	})
	if err != nil {
		t.Fatalf("ResolveConflict: %v", err)
	}
	if got := report.FieldValue(model.FieldSeverity); got != "低" {
		t.Fatalf("expected incoming value, got %q", got)
	}
	if report.OpenConflicts() != 0 {
		t.Fatalf("expected conflict resolved, got %d open", report.OpenConflicts())
	}
}

func contains(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}
