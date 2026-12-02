package service

import (
	"errors"
	"os"
	"testing"

	"github.com/lsafjasf/auditserver/internal/seed"
	"github.com/lsafjasf/auditserver/internal/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	svc, err := New(store.New(testDataDir(t)), true)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return svc
}

func testDataDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("AUDIT_TEST_DIR", dir)
	return dir
}

func TestSupplementSkipsConfirmedField(t *testing.T) {
	svc := newTestService(t)
	app, _ := svc.GetApplication("APP-0004")

	_, err := svc.Supplement(SupplementRequest{
		ApplicationID: app.ApplicationID,
		Title:         "新单位证明", Category: "employment", UploadedBy: "赵敏",
		Version: app.Version,
		Updates: []FieldUpdate{{Field: "company", Value: "另一家单位"}},
	})
	if !errors.Is(err, ErrFieldConfirmed) {
		t.Fatalf("已确认字段应拒绝补充，实际 err=%v", err)
	}
}

func TestSupplementUpdatesUnconfirmedAndVersionBumps(t *testing.T) {
	svc := newTestService(t)
	app, _ := svc.GetApplication("APP-0001")
	before := app.Version

	out, err := svc.Supplement(SupplementRequest{
		ApplicationID: app.ApplicationID,
		Title:         "在职证明补件", Category: "employment", UploadedBy: "张伟",
		Version: before,
		Updates: []FieldUpdate{{Field: "company", Value: "星河科技股份有限公司（更新）"}},
	})
	if err != nil {
		t.Fatalf("Supplement: %v", err)
	}
	if out.Version != before+1 {
		t.Fatalf("版本号应递增: %d -> %d", before, out.Version)
	}
	var companyConfirmed bool
	for _, f := range out.Fields {
		if f.Key == "company" {
			companyConfirmed = f.Confirmed
			if len(f.Evidence) == 0 {
				t.Fatal("补充字段应记录材料引用")
			}
		}
	}
	if companyConfirmed {
		t.Fatal("补充材料不应直接确认字段")
	}

	// 状态已持久化：重新加载后版本号保持一致。
	reloaded := newTestServiceFrom(t, svc)
	got, _ := reloaded.GetApplication(app.ApplicationID)
	if got.Version != out.Version {
		t.Fatalf("持久化版本不一致: %d vs %d", got.Version, out.Version)
	}
}

func TestVersionConflict(t *testing.T) {
	svc := newTestService(t)
	app, _ := svc.GetApplication("APP-0001")

	_, err := svc.ConfirmField(ConfirmRequest{
		ApplicationID: app.ApplicationID, Field: "company",
		Value: "星河科技", Reviewer: "r1", Version: app.Version,
		Evidence: []string{"MAT-001"},
	})
	if err != nil {
		t.Fatalf("首次确认失败: %v", err)
	}

	// 用旧版本号再次提交，应触发并发冲突。
	_, err = svc.ConfirmField(ConfirmRequest{
		ApplicationID: app.ApplicationID, Field: "address",
		Value: "上海", Reviewer: "r2", Version: app.Version,
	})
	if !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("应返回版本冲突，实际 %v", err)
	}
}

func TestWithdrawOnlyAffectsReferencingConclusions(t *testing.T) {
	svc := newTestService(t)
	app, _ := svc.GetApplication("APP-0004")

	state, err := svc.Withdraw(WithdrawRequest{
		MaterialID: "MAT-006", Actor: "admin", Note: "单位要求撤回",
	})
	if err != nil {
		t.Fatalf("Withdraw: %v", err)
	}

	var found bool
	for _, a := range state.Applications {
		if a.ApplicationID != app.ApplicationID {
			continue
		}
		found = true
		for _, c := range a.Conclusions {
			if !c.Stale {
				t.Fatal("引用撤回材料的结论应标记失效")
			}
		}
		for _, f := range a.Fields {
			if f.Key == "company" && (f.Confirmed || len(f.Evidence) != 0) {
				t.Fatal("失去唯一证据的字段应回到待确认")
			}
		}
	}
	if !found {
		t.Fatal("未找到受影响申请")
	}

	// 未引用该材料的其他申请版本号不应变化。
	other, _ := svc.GetApplication("APP-0001")
	if other.Version != 1 {
		t.Fatalf("撤回不应影响无关申请，版本号=%d", other.Version)
	}
}

func TestMultiRoundReview(t *testing.T) {
	svc := newTestService(t)
	app, _ := svc.GetApplication("APP-0001")

	out, err := svc.SubmitDecision(DecisionRequest{
		ApplicationID: app.ApplicationID, Decision: "need_material",
		Reviewer: "r1", Version: app.Version,
	})
	if err != nil {
		t.Fatalf("SubmitDecision: %v", err)
	}
	if out.CurrentRound != 2 || out.Status != "awaiting_material" {
		t.Fatalf("need_material 应开启新一轮，实际 round=%d status=%s",
			out.CurrentRound, out.Status)
	}

	latest, _ := svc.GetApplication(app.ApplicationID)
	if _, err = svc.SubmitDecision(DecisionRequest{
		ApplicationID: latest.ApplicationID, Decision: "approved",
		Reviewer: "r1", Version: latest.Version,
	}); err != nil {
		t.Fatalf("第二轮通过失败: %v", err)
	}
	final, _ := svc.GetApplication(app.ApplicationID)
	if final.Status != "approved" || len(final.Rounds) != 2 {
		t.Fatalf("多轮审核结果不正确: %+v", final)
	}
}

// newTestServiceFrom 复用同一数据目录重新加载，验证 JSON 持久化。
func newTestServiceFrom(t *testing.T, old *Service) *Service {
	t.Helper()
	st := store.New(os.Getenv("AUDIT_TEST_DIR"))
	svc, err := New(st, false)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	return svc
}

func TestSeedLoads(t *testing.T) {
	state := seed.Build()
	if len(state.Applications) != 4 {
		t.Fatalf("种子数据应归并出 4 个申请，实际 %d", len(state.Applications))
	}
}
