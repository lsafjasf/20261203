package service

import (
	"errors"
	"testing"

	"readinglist/internal/domain"
	"readinglist/internal/store"
)

func TestAddResourceOnlyRecomputesAffectedItem(t *testing.T) {
	svc := newTestService(t)
	before := recMap(t, svc, "prj-alpha")

	resource, err := svc.AddResource(AddResourceRequest{
		Type: "article", Title: "新增目标拆解文章", Version: "1.0.0",
		Goals: []string{"目标拆解"}, Permissions: []string{"plan.read"}, Score: 95,
	})
	if err != nil {
		t.Fatalf("新增资料失败: %v", err)
	}

	changes := svc.Changes()
	alphaChange := changes[len(changes)-2]
	if alphaChange.Scope != "resource" || alphaChange.ResourceID != resource.ID {
		t.Fatalf("增量重算范围错误: %+v", alphaChange)
	}
	if len(alphaChange.Kept) != len(before) {
		t.Fatalf("既有条目应全部保留不动，保留 %d 实际 %d",
			len(before), len(alphaChange.Kept))
	}

	after := recMap(t, svc, "prj-alpha")
	rec, ok := after[resource.ID]
	if !ok || !rec.Active {
		t.Fatalf("新增资料应生成在架推荐: %+v", rec)
	}
}

func TestDismissRecordsReasonAndPinnedRejected(t *testing.T) {
	svc := newTestService(t)
	target := recMap(t, svc, "prj-alpha")["con-002"]

	if _, err := svc.Dismiss(target.ID, ""); err == nil {
		t.Error("空忽略理由应被拒绝")
	}
	dismissed, err := svc.Dismiss(target.ID, "已经联系过")
	if err != nil {
		t.Fatalf("忽略失败: %v", err)
	}
	if !dismissed.Dismissed || dismissed.Active ||
		dismissed.DismissReason != "已经联系过" || dismissed.RemovedReason != ReasonUserDismissed {
		t.Fatalf("忽略状态错误: %+v", dismissed)
	}

	pinned := recMap(t, svc, "prj-alpha")["art-001"]
	if _, err := svc.SetPinned(pinned.ID, true); err != nil {
		t.Fatalf("固定失败: %v", err)
	}
	if _, err := svc.Dismiss(pinned.ID, "尝试忽略"); err == nil {
		t.Error("固定项不能被忽略")
	}
}

func TestProjectSwitchAndStatusRecompute(t *testing.T) {
	svc := newTestService(t)

	if _, err := svc.AddResource(AddResourceRequest{
		Type: "article", Title: "面向 beta 的权限治理文章", Version: "2.0.0",
		Goals: []string{"权限治理"}, Permissions: []string{"doc.read"}, Score: 90,
	}); err != nil {
		t.Fatalf("新增资料失败: %v", err)
	}
	if _, err := svc.UpdateProjectStatus("prj-beta", string(domain.ProjectActive)); err != nil {
		t.Fatalf("恢复项目失败: %v", err)
	}
	beta := recMap(t, svc, "prj-beta")
	activeCount := 0
	for _, rec := range beta {
		if rec.Active {
			activeCount++
		}
	}
	if activeCount == 0 {
		t.Fatal("项目恢复进行中后应重新出现推荐")
	}

	if _, err := svc.SwitchProject("prj-alpha", "prj-beta"); err != nil {
		t.Fatalf("项目切换失败: %v", err)
	}
	changes := svc.Changes()
	if changes[len(changes)-1].ProjectID != "prj-beta" {
		t.Fatal("项目切换后最后一条变更应属于目标项目")
	}
}

func TestPersistenceAcrossRestart(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("打开库失败: %v", err)
	}
	svc := New(db)
	if err := svc.SeedIfEmpty(); err != nil {
		t.Fatalf("种子失败: %v", err)
	}
	target := recMap(t, svc, "prj-alpha")["art-001"]
	if _, err := svc.SetPinned(target.ID, true); err != nil {
		t.Fatalf("固定失败: %v", err)
	}
	if _, err := svc.Dismiss(recMap(t, svc, "prj-alpha")["con-002"].ID, "暂不需要"); err != nil {
		t.Fatalf("忽略失败: %v", err)
	}

	reopened, err := store.Open(db.Dir())
	if err != nil {
		t.Fatalf("重开库失败: %v", err)
	}
	state := reopened.Snapshot()
	if len(state.Resources) == 0 || len(state.Recommendations) == 0 {
		t.Fatal("重启后状态丢失")
	}
	foundPinned, foundDismissed := false, false
	for _, rec := range state.Recommendations {
		if rec.Pinned && rec.Evidence.ResourceVersion != "" {
			foundPinned = true
		}
		if rec.Dismissed && rec.DismissReason == "暂不需要" {
			foundDismissed = true
		}
	}
	if !foundPinned || !foundDismissed {
		t.Fatalf("固定项/忽略理由未从 JSON 恢复: pinned=%v dismissed=%v",
			foundPinned, foundDismissed)
	}
}

func TestAddResourceRejectsInvalidType(t *testing.T) {
	svc := newTestService(t)
	_, err := svc.AddResource(AddResourceRequest{Type: "video", Title: "x", Version: "1.0.0"})
	if err == nil || errors.Is(err, store.ErrNotFound) {
		t.Fatalf("非法资料类型应报错，实际 %v", err)
	}
}
