package service

import (
	"testing"

	"readinglist/internal/domain"
	"readinglist/internal/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("打开临时库失败: %v", err)
	}
	svc := New(db)
	if err := svc.SeedIfEmpty(); err != nil {
		t.Fatalf("种子数据失败: %v", err)
	}
	return svc
}

func recMap(t *testing.T, svc *Service, projectID string) map[string]domain.Recommendation {
	t.Helper()
	recs, err := svc.Recommendations(projectID, false)
	if err != nil {
		t.Fatalf("读取推荐失败: %v", err)
	}
	out := make(map[string]domain.Recommendation, len(recs))
	for _, rec := range recs {
		out[rec.Resource.ID] = rec
	}
	return out
}

func TestSeedFiltersByFourConstraints(t *testing.T) {
	svc := newTestService(t)
	alpha := recMap(t, svc, "prj-alpha")

	inactive := map[string]string{
		"art-003": ReasonResourceInvalid,
		"tpl-003": ReasonResourceInvalid,
		"art-002": ReasonNoGoalMatch,
		"tpl-001": ReasonVersionTooNew,
	}
	for resourceID, reason := range inactive {
		rec, ok := alpha[resourceID]
		if !ok {
			t.Fatalf("失效/不匹配资料 %s 也应保留撤下记录", resourceID)
		}
		if rec.Active || rec.RemovedReason != reason {
			t.Errorf("%s 应为撤下且原因 %s，实际 active=%v reason=%s",
				resourceID, reason, rec.Active, rec.RemovedReason)
		}
	}

	activeIDs := []string{"art-001", "tpl-002", "con-001", "con-002"}
	for _, resourceID := range activeIDs {
		if !alpha[resourceID].Active {
			t.Errorf("%s 应在架", resourceID)
		}
	}

	beta := recMap(t, svc, "prj-beta")
	for id, rec := range beta {
		if rec.Active {
			t.Errorf("暂停项目 beta 的 %s 不应在架", id)
		}
	}
}

func TestEvidenceSnapshotFrozen(t *testing.T) {
	svc := newTestService(t)
	alpha := recMap(t, svc, "prj-alpha")
	rec := alpha["art-001"]

	if rec.Evidence.ResourceVersion != "2.1.0" || rec.Evidence.ContextVersion != "4.0.0" {
		t.Fatalf("依据快照版本信息错误: %+v", rec.Evidence)
	}
	if rec.Evidence.FrozenAt.IsZero() || len(rec.Evidence.Reasons) == 0 {
		t.Fatal("依据快照必须包含冻结时间与判定理由")
	}

	// 撤销权限后重算，固定项的依据快照不被改写。
	if _, err := svc.SetPinned(rec.ID, true); err != nil {
		t.Fatalf("固定失败: %v", err)
	}
	frozen := rec.Evidence.FrozenAt
	if _, err := svc.RevokePermission("prj-alpha", "member", "doc.read"); err != nil {
		t.Fatalf("撤销权限失败: %v", err)
	}
	if _, err := svc.RevokePermission("prj-alpha", "auditor", "doc.read"); err != nil {
		t.Fatalf("撤销权限失败: %v", err)
	}
	after := recMap(t, svc, "prj-alpha")["art-001"]
	if !after.Pinned || !after.Active || after.RemovedReason != ReasonPermissionDenied {
		t.Fatalf("固定项应保留并标注权限原因，实际 %+v", after)
	}
	if !after.Evidence.FrozenAt.Equal(frozen) {
		t.Error("固定项依据快照被改写")
	}
}

func TestPermissionRevokeWithdrawsImmediately(t *testing.T) {
	svc := newTestService(t)

	if _, err := svc.RevokePermission("prj-alpha", "member", "contact.view"); err != nil {
		t.Fatalf("撤销权限失败: %v", err)
	}
	alpha := recMap(t, svc, "prj-alpha")
	rec := alpha["con-001"]
	if rec.Active || rec.RemovedReason != ReasonPermissionDenied {
		t.Fatalf("权限撤销后应立即撤下，实际 active=%v reason=%s",
			rec.Active, rec.RemovedReason)
	}

	last := svc.Changes()[len(svc.Changes())-1]
	if last.Trigger != "permission_revoked" {
		t.Fatalf("变更触发器应为 permission_revoked，实际 %s", last.Trigger)
	}
}
