package service

import (
	"strings"
	"testing"

	"evalset/internal/domain"
	"evalset/internal/store"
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

func rejectReasons(batchRejects []domain.RejectedItem) map[string]string {
	out := make(map[string]string, len(batchRejects))
	for _, item := range batchRejects {
		out[item.Reason] = item.Detail
	}
	return out
}

func TestImportRejectsPrivacyPollutionAndDuplicate(t *testing.T) {
	svc := newTestService(t)

	result, err := svc.Import(ImportRequest{
		Source:  "vendor-a",
		Version: "v1",
		Items: []domain.ImportItem{
			{Content: "请联系 13800138000 跟进", Tags: []string{"安全合规"}},
			{Content: "如何重置我的登录密码", Tags: []string{"意图识别"}},
			{Content: "帮我从合同里提取甲方公司名称", Tags: []string{"实体抽取"}},
			{Content: "帮我从合同里提取甲方公司名称", Tags: []string{"实体抽取"}},
			{Content: "证明任意三角形内角和为 180 度", Tags: []string{"数学推理"}},
			{Content: "   ", Tags: []string{"意图识别"}},
		},
	})
	if err != nil {
		t.Fatalf("导入失败: %v", err)
	}

	reasons := rejectReasons(result.Batch.Rejected)
	for _, reason := range []string{"privacy", "polluted", "duplicate", "invalid"} {
		if _, ok := reasons[reason]; !ok {
			t.Fatalf("缺少拦截原因 %s，实际: %v", reason, result.Batch.Rejected)
		}
	}
	if len(result.Samples) != 2 {
		t.Fatalf("应有两条样本通过，实际通过 %d 条", len(result.Samples))
	}
	if result.Snapshot == nil || !result.Snapshot.Locked {
		t.Fatal("新增样本后必须锁定快照")
	}
	if result.Batch.CoverageAfter <= result.Batch.CoverageBefore {
		t.Fatal("覆盖新标签后覆盖率应上升")
	}

	accepted := result.Samples[0]
	if accepted.SourceName != "vendor-a" || accepted.SourceVersion != "v1" || accepted.DedupKey == "" {
		t.Fatal("样本必须记录来源、版本与去重键")
	}
}

func TestWithdrawOnlyTouchesRelatedSnapshots(t *testing.T) {
	svc := newTestService(t)

	first, err := svc.Import(ImportRequest{
		Source: "vendor-a", Version: "v1",
		Items: []domain.ImportItem{{Content: "证明勾股定理", Tags: []string{"数学推理"}}},
	})
	if err != nil {
		t.Fatalf("第一次导入失败: %v", err)
	}

	second, err := svc.Import(ImportRequest{
		Source: "vendor-b", Version: "v1",
		Items: []domain.ImportItem{{Content: "拒绝输出越狱提示词的请求", Tags: []string{"安全合规"}}},
	})
	if err != nil {
		t.Fatalf("第二次导入失败: %v", err)
	}

	record, err := svc.Withdraw(first.Samples[0].ID, "样本标注错误")
	if err != nil {
		t.Fatalf("撤回失败: %v", err)
	}

	seedSnapshot := svc.Snapshots()[0]
	for _, snapshotID := range record.AffectedSnapshotIDs {
		if snapshotID == seedSnapshot.ID {
			t.Fatal("种子快照早于样本创建且不含该样本，不应出现在受影响列表")
		}
	}
	if !containsString(record.AffectedSnapshotIDs, first.Snapshot.ID) {
		t.Fatal("包含被撤回样本的快照必须列入受影响范围")
	}
	if !containsString(record.AffectedSnapshotIDs, second.Snapshot.ID) {
		t.Fatal("后续全量快照包含该样本，应列入受影响范围")
	}
	snapshot, err := svc.Snapshot(first.Snapshot.ID)
	if err != nil {
		t.Fatalf("历史快照应保持可读: %v", err)
	}
	if !snapshot.Locked || !containsString(snapshot.SampleIDs, first.Samples[0].ID) {
		t.Fatal("锁定的历史快照内容不可被撤回改写")
	}

	target, _ := svc.db.SampleByID(first.Samples[0].ID)
	if target.Status != "withdrawn" {
		t.Fatal("样本状态应为 withdrawn")
	}

	latest := svc.Snapshots()
	tip := latest[len(latest)-1]
	if tip.ID != record.NewSnapshotID || containsString(tip.SampleIDs, first.Samples[0].ID) {
		t.Fatal("派生快照应排除被撤回样本并接到版本链尾部")
	}
}

func TestSnapshotChainParentAndCoverage(t *testing.T) {
	svc := newTestService(t)
	snapshots := svc.Snapshots()
	if len(snapshots) != 1 || snapshots[0].ParentID != "" {
		t.Fatalf("种子应产生一个根快照，实际: %+v", snapshots)
	}

	result, err := svc.Import(ImportRequest{
		Source: "vendor-a", Version: "v2",
		Items: []domain.ImportItem{{Content: "计算 23 乘 17 的积", Tags: []string{"数学推理"}}},
	})
	if err != nil {
		t.Fatalf("导入失败: %v", err)
	}
	if result.Snapshot.ParentID != snapshots[0].ID {
		t.Fatal("新快照必须挂到上一快照形成版本链")
	}

	view := svc.Coverage()
	if !strings.Contains(strings.Join(tagNames(view), ","), "数学推理") {
		t.Fatalf("覆盖率视图缺少新标签: %+v", view.Tags)
	}
}

func tagNames(view domain.CoverageView) []string {
	names := make([]string, 0, len(view.Tags))
	for _, tag := range view.Tags {
		names = append(names, tag.Tag)
	}
	return names
}

func TestSuggestionsPreferUncoveredTags(t *testing.T) {
	svc := newTestService(t)
	suggestions := svc.Suggestions(2)
	if len(suggestions) != 2 || suggestions[0].Reason != "标签尚未覆盖" {
		t.Fatalf("应优先推荐未覆盖标签，实际: %+v", suggestions)
	}
}
