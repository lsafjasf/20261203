package ledger

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func loadSeedManifest(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("../../data/seed/manifest.json")
	if err != nil {
		t.Fatalf("读取种子清单失败: %v", err)
	}
	return b
}

func newSeedService(t *testing.T) (*Service, string) {
	t.Helper()
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	svc := NewService(store, NewMock())
	if _, err := svc.ImportManifest(loadSeedManifest(t), "seed"); err != nil {
		t.Fatalf("ImportManifest: %v", err)
	}
	return svc, dir
}

func findRow(t *testing.T, svc *Service, appID, depName string) ManifestRow {
	t.Helper()
	rows := svc.ListManifest(ManifestFilter{AppID: appID})
	for _, r := range rows {
		if r.DepName == depName {
			return r
		}
	}
	t.Fatalf("未找到映射行 %s/%s", appID, depName)
	return ManifestRow{}
}

func TestSeedImportBuildsApplicationMapping(t *testing.T) {
	svc, _ := newSeedService(t)

	if got := len(svc.Store().Apps); got != 4 {
		t.Fatalf("应用数 = %d, 期望 4", got)
	}

	rows := svc.ListManifest(ManifestFilter{})
	if len(rows) != 18 {
		t.Fatalf("映射行总数 = %d, 期望 18", len(rows))
	}
	direct, transitive := 0, 0
	for _, r := range rows {
		switch r.Relation {
		case RelationDirect:
			direct++
		case RelationTransitive:
			transitive++
		}
	}
	if direct != 9 || transitive != 9 {
		t.Fatalf("直接=%d 传递=%d, 期望 9/9", direct, transitive)
	}

	// 同一依赖在不同应用中关系不同：jsoncodec 在 pipeline 是直接，在 billing/portal 是传递。
	if r := findRow(t, svc, "app-pipeline", "github.com/acme/jsoncodec"); r.Relation != RelationDirect {
		t.Fatalf("pipeline/jsoncodec 应为直接依赖，实际 %s", r.Relation)
	}
	if r := findRow(t, svc, "app-billing", "github.com/acme/jsoncodec"); r.Relation != RelationTransitive {
		t.Fatalf("billing/jsoncodec 应为传递依赖，实际 %s", r.Relation)
	}

	// 传递路径完整：cli -> cli-framework -> config-yaml -> zipwrap（深度 2）。
	r := findRow(t, svc, "app-cli", "github.com/acme/zipwrap")
	wantPath := []string{
		"github.com/acme/cli-framework",
		"github.com/acme/config-yaml",
		"github.com/acme/zipwrap",
	}
	if r.Depth != 2 || len(r.Path) != 3 {
		t.Fatalf("cli/zipwrap depth=%d path=%v, 期望 depth=2 path=%v", r.Depth, r.Path, wantPath)
	}
	for i, p := range wantPath {
		if r.Path[i] != p {
			t.Fatalf("路径 = %v, 期望 %v", r.Path, wantPath)
		}
	}

	// 许可证快照与历史风险文件数据均已入库。
	if len(svc.Store().Snapshots) != 11 {
		t.Fatalf("许可证快照数 = %d, 期望 11（含缺失许可证快照）", len(svc.Store().Snapshots))
	}
	if len(svc.Store().Risks) != 3 {
		t.Fatalf("历史风险数 = %d, 期望 3", len(svc.Store().Risks))
	}
}

func TestMissingLicenseIsUnknownNeverPass(t *testing.T) {
	svc, _ := newSeedService(t)

	// 不变量：任何许可证缺失的行，状态必须是 unknown，绝不能是 pass。
	for _, r := range svc.ListManifest(ManifestFilter{}) {
		if r.License == nil || r.License.SPDX == "" {
			if r.Status != StatusUnknown {
				t.Fatalf("缺许可证行 %s/%s 状态=%s，期望 unknown", r.AppID, r.DepName, r.Status)
			}
		}
	}

	authx := findRow(t, svc, "app-billing", "github.com/acme/authx")
	if authx.Status != StatusUnknown {
		t.Fatalf("authx 状态 = %s，期望 unknown", authx.Status)
	}
	if authx.License != nil {
		t.Fatalf("authx 许可证应为 nil，实际 %+v", authx.License)
	}

	// 状态过滤接口：unknown 过滤能查到 authx；pass 过滤查不到。
	unknownRows := svc.ListManifest(ManifestFilter{Status: StatusUnknown})
	found := false
	for _, r := range unknownRows {
		if r.AppID == "app-billing" && r.DepName == "github.com/acme/authx" {
			found = true
		}
	}
	if !found {
		t.Fatal("status=unknown 过滤未包含 billing/authx")
	}
	passRows := svc.ListManifest(ManifestFilter{Status: StatusPass})
	for _, r := range passRows {
		if r.DepName == "github.com/acme/authx" {
			t.Fatal("缺失许可证的 authx 出现在 pass 列表中")
		}
	}

	// 应用聚合状态：billing 含 unknown 行，不能聚合为 pass。
	rep := svc.Store().Reports["app-billing"]
	if rep == nil || rep.Status == StatusPass {
		t.Fatalf("app-billing 聚合状态 = %v，不应为 pass", rep)
	}
}

func TestUpgradeRecomputesOnlyAffectedApps(t *testing.T) {
	svc, dir := newSeedService(t)

	beforeCLIReport := svc.Store().Reports["app-cli"]
	beforeBillingReport := svc.Store().Reports["app-billing"]
	cliComputedBefore := svc.Store().Apps["app-cli"].ComputedAt

	res, err := svc.UpgradeDep("github.com/acme/jsoncodec", "v1.2.0")
	if err != nil {
		t.Fatalf("升级失败: %v", err)
	}
	wantAffected := []string{"app-billing", "app-pipeline", "app-portal"}
	if got := sortedStrings(res.AffectedAppIDs); !equalStrings(got, wantAffected) {
		t.Fatalf("受影响应用 = %v, 期望 %v", res.AffectedAppIDs, wantAffected)
	}
	if got := sortedStrings(res.UntouchedAppIDs); !equalStrings(got, []string{"app-cli"}) {
		t.Fatalf("未影响应用 = %v, 期望 [app-cli]", res.UntouchedAppIDs)
	}

	// 未受影响应用的报告对象与计算时间保持不变。
	if svc.Store().Reports["app-cli"] != beforeCLIReport {
		t.Fatal("app-cli 报告被重新计算/替换，违反增量重算")
	}
	if svc.Store().Apps["app-cli"].ComputedAt != cliComputedBefore {
		t.Fatal("app-cli ComputedAt 被更新")
	}
	// 受影响应用报告被重建。
	if svc.Store().Reports["app-billing"] == beforeBillingReport {
		t.Fatal("app-billing 报告未重建")
	}

	// 升级后 jsoncodec 的 CVE 被修复，三个受影响应用中的该行均转为 pass。
	if len(res.UpdatedRows) != 3 {
		t.Fatalf("UpdatedRows = %d, 期望 3", len(res.UpdatedRows))
	}
	for _, row := range res.UpdatedRows {
		if row.DepName != "github.com/acme/jsoncodec" || row.Status != StatusPass {
			t.Fatalf("升级后重算行异常: %+v", row)
		}
	}
	for _, appID := range wantAffected {
		r := findRow(t, svc, appID, "github.com/acme/jsoncodec")
		if r.Status != StatusPass {
			t.Fatalf("%s/jsoncodec 升级后状态 = %s, 期望 pass", appID, r.Status)
		}
		if r.DepVersion != "v1.2.0" {
			t.Fatalf("%s/jsoncodec 版本 = %s", appID, r.DepVersion)
		}
	}

	// 事件记录包含重算范围。
	events := svc.ListEvents()
	last := events[len(events)-1]
	if last.Kind != "upgrade" || last.ToVersion != "v1.2.0" {
		t.Fatalf("末尾事件异常: %+v", last)
	}
	if len(last.RecomputedAppIDs) != 3 || len(last.UntouchedAppIDs) != 1 {
		t.Fatalf("事件重算范围错误: recomputed=%v untouched=%v", last.RecomputedAppIDs, last.UntouchedAppIDs)
	}

	// 数据已落盘：重新打开存储后版本与事件仍在。
	reopened, err := NewStore(dir)
	if err != nil {
		t.Fatalf("重新打开存储: %v", err)
	}
	if reopened.Deps["github.com/acme/jsoncodec"].Version != "v1.2.0" {
		t.Fatal("升级版本未持久化")
	}
	if len(reopened.Events) != len(events) {
		t.Fatal("事件未持久化")
	}
}

func TestUpgradeAuthxFillsMissingLicense(t *testing.T) {
	svc, _ := newSeedService(t)
	res, err := svc.UpgradeDep("github.com/acme/authx", "v1.0.0")
	if err != nil {
		t.Fatalf("authx 升级失败: %v", err)
	}
	if !equalStrings(res.AffectedAppIDs, []string{"app-billing"}) {
		t.Fatalf("authx 仅影响 billing，实际 %v", res.AffectedAppIDs)
	}
	r := findRow(t, svc, "app-billing", "github.com/acme/authx")
	if r.Status != StatusPass || r.License == nil || r.License.SPDX != "MIT" {
		t.Fatalf("authx 升级后应为 MIT/pass，实际 status=%s license=%+v", r.Status, r.License)
	}
}

func TestManualNotesProtectedFromBatchAndReimport(t *testing.T) {
	svc, _ := newSeedService(t)
	key := "app-billing/github.com/acme/authx"
	original := svc.Store().Notes[key].Text
	if svc.Store().Notes[key].Source != NoteSourceManual {
		t.Fatal("种子 manualNotes 应落为 manual 来源")
	}

	// 用户显式编辑人工说明。
	custom := "人工复核后的说明：许可证已收到 MIT 邮件确认（测试）。"
	if _, err := svc.SaveManualNote("app-billing", "github.com/acme/authx", custom, "测试用户"); err != nil {
		t.Fatalf("保存人工说明失败: %v", err)
	}

	// 重新导入同一份种子清单（批量路径）不得覆盖人工说明。
	res, err := svc.ImportManifest(loadSeedManifest(t), "seed")
	if err != nil {
		t.Fatalf("重新导入失败: %v", err)
	}
	if !containsString(res.ProtectedNoteKeys, key) {
		t.Fatalf("受保护键 %v 应包含 %s", res.ProtectedNoteKeys, key)
	}
	if got := svc.Store().Notes[key].Text; got != custom {
		t.Fatalf("人工说明被批量导入覆盖：\n got=%q\nwant=%q", got, custom)
	}
	if svc.Store().Notes[key].Source != NoteSourceManual {
		t.Fatal("说明来源应仍为 manual")
	}

	// 批量说明接口同样不得覆盖人工说明。
	batch, err := svc.BatchUpsertNotes([]NoteInput{{
		AppID: "app-billing", DepName: "github.com/acme/authx", Text: "批量同步试图覆盖",
	}})
	if err != nil {
		t.Fatalf("批量写入失败: %v", err)
	}
	if batch.Protected != 1 || !containsString(batch.ProtectedKeys, key) {
		t.Fatalf("批量保护结果异常: %+v", batch)
	}
	if got := svc.Store().Notes[key].Text; got != custom {
		t.Fatalf("人工说明被批量接口覆盖: %q", got)
	}

	// 非人工（导入来源）说明允许批量更新。
	importKey := "app-billing/github.com/acme/httpkit"
	if svc.Store().Notes[importKey] == nil || svc.Store().Notes[importKey].Source != NoteSourceImport {
		t.Fatalf("httpkit 用途说明应为 import 来源: %+v", svc.Store().Notes[importKey])
	}
	batch2, err := svc.BatchUpsertNotes([]NoteInput{{
		AppID: "app-billing", DepName: "github.com/acme/httpkit", Text: "批量更新后的用途",
	}})
	if err != nil || batch2.Applied != 1 {
		t.Fatalf("导入来源说明应可批量更新: %+v err=%v", batch2, err)
	}
	if svc.Store().Notes[importKey].Text != "批量更新后的用途" {
		t.Fatal("批量更新未生效")
	}

	// 显式编辑是唯一允许改写人工说明的路径。
	if _, err := svc.SaveManualNote("app-billing", "github.com/acme/authx", "再次人工修改", "测试用户"); err != nil {
		t.Fatalf("显式编辑失败: %v", err)
	}
	if svc.Store().Notes[key].Text != "再次人工修改" {
		t.Fatal("显式编辑未生效")
	}
	if original == custom {
		t.Fatal("测试前置数据异常：原始说明与自定义文本相同")
	}
}

func TestMockAnomaliesAndSuggestions(t *testing.T) {
	svc, _ := newSeedService(t)
	catalog := svc.AnomalyCatalog()
	if len(catalog) < 5 {
		t.Fatalf("mock 异常规则数 = %d, 期望至少 5", len(catalog))
	}

	billingGPL := findRow(t, svc, "app-billing", "github.com/acme/gpl-widget")
	if billingGPL.Status != StatusRisk {
		t.Fatalf("billing/gpl-widget 状态 = %s, 期望 risk", billingGPL.Status)
	}
	if !hasAnomalyCode(billingGPL.Anomalies, "COPYLEFT-COMMERCIAL-GPL3") {
		t.Fatalf("billing/gpl-widget 未命中商业 GPL 异常: %+v", billingGPL.Anomalies)
	}

	portalGPL := findRow(t, svc, "app-portal", "github.com/acme/gpl-widget")
	if !hasAnomalyCode(portalGPL.Anomalies, "COPYLEFT-INTERNAL-GPL3") {
		t.Fatalf("portal/gpl-widget 应命中内部 GPL 异常: %+v", portalGPL.Anomalies)
	}

	pipelineAGPL := findRow(t, svc, "app-pipeline", "github.com/acme/agpl-queue")
	if !hasAnomalyCode(pipelineAGPL.Anomalies, "AGPL-NETWORK-COPYLEFT") {
		t.Fatalf("pipeline/agpl-queue 未命中 AGPL 异常: %+v", pipelineAGPL.Anomalies)
	}

	// 开源 CLI 使用 MIT 框架，无 copyleft 异常。
	cliFW := findRow(t, svc, "app-cli", "github.com/acme/cli-framework")
	if len(cliFW.Anomalies) != 0 || cliFW.Status != StatusPass {
		t.Fatalf("cli/cli-framework 应无异常且 pass: anomalies=%+v status=%s", cliFW.Anomalies, cliFW.Status)
	}

	// 升级兼容建议由 mock 提供。
	sug := svc.SuggestionsFor("app-billing", "github.com/acme/jsoncodec", "v1.2.0")
	if len(sug) == 0 {
		t.Fatal("jsoncodec v1.2.0 应返回 mock 兼容建议")
	}
	foundSec := false
	for _, s := range sug {
		if s.Code == "SEC-FIX-CVE-2025-10086" {
			foundSec = true
		}
	}
	if !foundSec {
		t.Fatalf("建议中缺少安全修复项: %+v", sug)
	}

	// 升级选项包含目标版本与许可证版本。
	opts := svc.Mock().UpgradeOptions("github.com/acme/authx")
	if len(opts) != 1 || opts[0].Version != "v1.0.0" || opts[0].License.SPDX != "MIT" {
		t.Fatalf("authx mock 升级目录异常: %+v", opts)
	}
}

func TestRiskVersionApplicability(t *testing.T) {
	cases := []struct {
		current string
		r       HistoricalRisk
		want    bool
	}{
		{"v1.1.0", HistoricalRisk{Status: "open", FixedIn: "v1.2.0"}, true},
		{"v1.2.0", HistoricalRisk{Status: "open", FixedIn: "v1.2.0"}, false},
		{"v1.3.0", HistoricalRisk{Status: "open", FixedIn: "v1.2.0"}, false},
		{"v0.3.1", HistoricalRisk{Status: "open", AffectedUpTo: "v0.3.0"}, false},
		{"v0.3.0", HistoricalRisk{Status: "open", AffectedUpTo: "v0.3.0"}, true},
		{"v9.9.9", HistoricalRisk{Status: "open"}, true},
		{"v1.1.0", HistoricalRisk{Status: "resolved", FixedIn: "v1.2.0"}, false},
	}
	for _, c := range cases {
		if got := riskApplies(c.r, c.current); got != c.want {
			t.Errorf("riskApplies(%s, %+v) = %v, 期望 %v", c.current, c.r, got, c.want)
		}
	}
}

func TestJSONFilesWrittenAndReopen(t *testing.T) {
	svc, dir := newSeedService(t)
	required := []string{
		"apps.json", "dependencies.json", "mappings.json",
		"license_snapshots.json", "usage_notes.json", "historical_risks.json",
		"events.json", "app_reports.json",
	}
	for _, name := range required {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err != nil {
			t.Errorf("数据文件未写入 %s: %v", name, err)
		}
	}
	if _, err := svc.SaveManualNote("app-cli", "github.com/acme/config-yaml", "给 config-yaml 的人工说明", "tester"); err != nil {
		t.Fatalf("保存说明: %v", err)
	}
	reopened, err := NewStore(dir)
	if err != nil {
		t.Fatalf("重开存储: %v", err)
	}
	if len(reopened.Apps) != 4 || len(reopened.Notes) != len(svc.Store().Notes) {
		t.Fatalf("重开数据计数异常 apps=%d notes=%d", len(reopened.Apps), len(reopened.Notes))
	}
	if reopened.Notes["app-cli/github.com/acme/config-yaml"] == nil ||
		reopened.Notes["app-cli/github.com/acme/config-yaml"].Text != "给 config-yaml 的人工说明" {
		t.Fatal("人工说明未持久化")
	}
}

func TestSemverCompare(t *testing.T) {
	pairs := [][2]string{
		{"v1.1.0", "v1.2.0"}, {"v1.2.0", "v1.2.1"}, {"v1.9.9", "v2.0.0"},
		{"v0.9.4", "v1.0.0"}, {"v1.2", "v1.2.1"}, {"v1.2.0", "v1.3.0"},
	}
	for _, p := range pairs {
		if compareSemver(p[0], p[1]) >= 0 {
			t.Errorf("compareSemver(%s,%s) 应为负", p[0], p[1])
		}
		if compareSemver(p[1], p[0]) <= 0 {
			t.Errorf("compareSemver(%s,%s) 应为正", p[1], p[0])
		}
	}
	if compareSemver("v1.2.0", "v1.2.0") != 0 {
		t.Error("相同版本比较应为 0")
	}
	if compareSemver("1.2", "1.2.0") != 0 {
		t.Error("短版本号 1.2 与 1.2.0 应相等（缺失段按 0 补齐）")
	}
}

func sortedStrings(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func containsString(in []string, want string) bool {
	for _, s := range in {
		if s == want {
			return true
		}
	}
	return false
}

func hasAnomalyCode(hits []LicenseAnomaly, code string) bool {
	for _, a := range hits {
		if a.Code == code {
			return true
		}
	}
	return false
}
