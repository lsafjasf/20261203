package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	srv, err := NewServer(t.TempDir())
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	return srv
}

func requestJSON[T any](t *testing.T, srv *Server, method, path string, body any) (int, T) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	var out T
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode %s %s response: %v\nbody: %s", method, path, err, rec.Body.String())
		}
	}
	return rec.Code, out
}

func validDraftInput() CreateDraftInput {
	return CreateDraftInput{
		Title:      "生产客户数据导出",
		Applicant:  "张三",
		Department: "数据分析部",
		Topic:      "data_export",
		Reason:     "月度经营分析需要明细数据",
		Scope:      "8 名分析师；客户ID与消费金额；单次导出",
	}
}

func TestJSONConfigFilesContainPolicyReferencesAndReviewConditions(t *testing.T) {
	for _, name := range []string{"data/policies.json", "data/review_conditions.json", "data/mock_alternatives.json"} {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("要求 JSON 配置文件存在: %s: %v", name, err)
		}
		if len(raw) < 50 {
			t.Fatalf("%s 内容过短", name)
		}
	}
	var policies PoliciesFile
	if raw, _ := os.ReadFile("data/policies.json"); json.Unmarshal(raw, &policies) != nil {
		t.Fatal("policies.json 无法解析")
	}
	if len(policies.Policies) < 2 || policies.Current.PolicyVersion == "" {
		t.Fatal("policies.json 必须包含制度版本与 current 指针")
	}
	var conditions ReviewConditionsFile
	if raw, _ := os.ReadFile("data/review_conditions.json"); json.Unmarshal(raw, &conditions) != nil {
		t.Fatal("review_conditions.json 无法解析")
	}
	triggers := map[string]bool{}
	for _, c := range conditions.Conditions {
		triggers[c.Trigger] = true
	}
	for _, want := range []string{"policy_version_changed", "approval_authority_changed", "risk_threshold"} {
		if !triggers[want] {
			t.Fatalf("review_conditions.json 缺少复审条件 %s", want)
		}
	}
}

func TestDraftInheritsPolicyVersionEffectivePeriodAndValidity(t *testing.T) {
	srv := newTestServer(t)
	code, draft := requestJSON[Draft](t, srv, "POST", "/api/drafts", validDraftInput())
	if code != http.StatusCreated {
		t.Fatalf("create draft status = %d", code)
	}
	ref := draft.OriginalRef
	if ref.PolicyVersion != "v1.0.0" {
		t.Fatalf("草稿应继承当前制度版本 v1.0.0，实际 %s", ref.PolicyVersion)
	}
	if ref.EffectiveFrom != "2026-01-01" || ref.EffectiveTo != "2026-12-31" {
		t.Fatalf("草稿必须继承制度生效期，实际 %s ~ %s", ref.EffectiveFrom, ref.EffectiveTo)
	}
	if ref.AuthorityID != "AUTH-DATA-LEAD" {
		t.Fatalf("草稿应继承当前审批权限，实际 %s", ref.AuthorityID)
	}
	if draft.ValidityDays != 90 || ref.ExceptionValidityDays != 90 {
		t.Fatalf("应继承审批有效期 90 天，实际 draft=%d ref=%d", draft.ValidityDays, ref.ExceptionValidityDays)
	}
	wantUntil := time.Now().AddDate(0, 0, 90).Format("2006-01-02")
	if draft.PlannedValidUntil != wantUntil {
		t.Fatalf("预计有效期至应为 %s，实际 %s", wantUntil, draft.PlannedValidUntil)
	}
	if len(draft.Alternatives) != 3 {
		t.Fatalf("mock 应返回 3 项替代方案，实际 %d", len(draft.Alternatives))
	}
	if !strings.Contains(draft.MockSource, "v1.0.0") {
		t.Fatalf("mock 来源应绑定 v1.0.0，实际 %s", draft.MockSource)
	}
}

func TestCreateDraftValidation(t *testing.T) {
	srv := newTestServer(t)
	in := validDraftInput()
	in.Applicant = ""
	code, resp := requestJSON[map[string]any](t, srv, "POST", "/api/drafts", in)
	if code != http.StatusBadRequest || resp["error"] == "" {
		t.Fatalf("缺少申请人应返回 400，实际 %d %v", code, resp)
	}
}

func TestPolicyChangeInvalidatesRecomputesAndPreservesOriginalReference(t *testing.T) {
	srv := newTestServer(t)
	_, draft := requestJSON[Draft](t, srv, "POST", "/api/drafts", validDraftInput())

	code, result := requestJSON[ControlResult](t, srv, "POST", "/api/control/events",
		ControlEventInput{Type: "policy_version_changed"})
	if code != http.StatusOK {
		t.Fatalf("policy change status = %d", code)
	}
	if len(result.Invalidated) != 1 || result.Invalidated[0] != draft.ID {
		t.Fatalf("应失效 1 个草稿，实际 %v", result.Invalidated)
	}
	if result.NewRegistry.PolicyVersion != "v2.0.0" {
		t.Fatalf("注册表应切换到 v2.0.0，实际 %s", result.NewRegistry.PolicyVersion)
	}

	code, stale := requestJSON[Draft](t, srv, "GET", "/api/drafts/"+draft.ID, nil)
	if code != http.StatusOK {
		t.Fatalf("get draft status = %d", code)
	}
	if stale.Status != "stale" || len(stale.StaleReasons) == 0 {
		t.Fatalf("草稿应为 stale 且带原因，实际 status=%s reasons=%v", stale.Status, stale.StaleReasons)
	}
	if stale.OriginalRef.PolicyVersion != "v1.0.0" {
		t.Fatalf("原引用必须保留 v1.0.0，实际被改为 %s", stale.OriginalRef.PolicyVersion)
	}
	if stale.Ref.PolicyVersion != "v1.0.0" {
		t.Fatalf("失效后当前引用不应自动改写，仍应为 v1.0.0，实际 %s", stale.Ref.PolicyVersion)
	}
	if stale.SuggestedRef == nil || stale.SuggestedRef.PolicyVersion != "v2.0.0" {
		t.Fatal("应给出 v2.0.0 建议引用")
	}
	if !strings.Contains(stale.MockSource, "v2.0.0") {
		t.Fatalf("替代方案应按 v2.0.0 重算，来源 %s", stale.MockSource)
	}
	for _, alt := range stale.Alternatives {
		if !strings.HasPrefix(alt.ID, "ALT-V2") {
			t.Fatalf("重算后的方案应来自 v2 mock 集，发现 %s", alt.ID)
		}
	}
	if stale.RecomputedAt == "" {
		t.Fatal("重算时间戳应被记录")
	}

	code, errResp := requestJSON[map[string]any](t, srv, "POST", "/api/drafts/"+draft.ID+"/submit", map[string]any{})
	if code != http.StatusConflict {
		t.Fatalf("失效草稿提交应返回 409，实际 %d", code)
	}
	if errResp["error"] == nil {
		t.Fatal("409 应携带中文错误说明")
	}

	code, rebased := requestJSON[Draft](t, srv, "POST", "/api/drafts/"+draft.ID+"/rebase",
		map[string]any{"actor": "张三"})
	if code != http.StatusOK {
		t.Fatalf("rebase status = %d", code)
	}
	if rebased.Status != "rebased" || rebased.Ref.PolicyVersion != "v2.0.0" {
		t.Fatalf("重定基后应使用 v2.0.0，实际 status=%s version=%s", rebased.Status, rebased.Ref.PolicyVersion)
	}
	if rebased.OriginalRef.PolicyVersion != "v1.0.0" {
		t.Fatal("重定基后原引用仍须保留 v1.0.0")
	}
	if rebased.SuggestedRef != nil {
		t.Fatal("重定基后建议引用应清空")
	}

	code, app := requestJSON[Application](t, srv, "POST", "/api/drafts/"+draft.ID+"/submit", map[string]any{})
	if code != http.StatusCreated {
		t.Fatalf("submit status = %d", code)
	}
	if app.PolicyReference.PolicyVersion != "v2.0.0" {
		t.Fatal("申请必须引用重定基后的制度版本")
	}
	if app.PolicyReference.EffectiveFrom != "2027-01-01" || app.PolicyReference.EffectiveTo != "2027-12-31" {
		t.Fatalf("申请必须携带生效期，实际 %s~%s", app.PolicyReference.EffectiveFrom, app.PolicyReference.EffectiveTo)
	}
}

type decideResponse struct {
	Application Application `json:"application"`
	Exception   *Exception  `json:"exception"`
}

func TestApprovalThenConditionChangeTriggersRereview(t *testing.T) {
	srv := newTestServer(t)
	_, draft := requestJSON[Draft](t, srv, "POST", "/api/drafts", validDraftInput())
	_, app := requestJSON[Application](t, srv, "POST", "/api/drafts/"+draft.ID+"/submit", map[string]any{})

	code, decided := requestJSON[decideResponse](t, srv, "POST",
		"/api/applications/"+app.ID+"/decide",
		DecisionInput{Approver: "李安全", Decision: "approve", Comment: "同意，限定范围"})
	if code != http.StatusOK || decided.Exception == nil {
		t.Fatalf("approve status=%d resp=%+v", code, decided)
	}
	ex := decided.Exception
	if ex.Status != "active" {
		t.Fatalf("批准后例外应为 active，实际 %s", ex.Status)
	}
	wantUntil := time.Now().AddDate(0, 0, 90).Format("2006-01-02")
	if ex.ValidUntil != wantUntil {
		t.Fatalf("审批有效期应为 %s，实际 %s", wantUntil, ex.ValidUntil)
	}

	code, result := requestJSON[ControlResult](t, srv, "POST", "/api/control/events",
		ControlEventInput{Type: "risk_threshold", ExceptionID: ex.ID, Metric: "monthly_abnormal_access", Value: ptr(5.0)})
	if code != http.StatusOK || len(result.ReviewsOpened) != 1 {
		t.Fatalf("风险事件应开立 1 个复审，code=%d result=%+v", code, result)
	}
	_, excAfter := requestJSON[map[string][]Exception](t, srv, "GET", "/api/exceptions", nil)
	var got *Exception
	for i := range excAfter["exceptions"] {
		if excAfter["exceptions"][i].ID == ex.ID {
			got = &excAfter["exceptions"][i]
		}
	}
	if got == nil || got.Status != "re_review" {
		t.Fatalf("条件变化后例外必须进入 re_review 而非继续有效，实际 %+v", got)
	}

	code, reviewsResp := requestJSON[map[string][]ReviewCase](t, srv, "GET", "/api/reviews", nil)
	if code != 200 || len(reviewsResp["reviews"]) != 1 {
		t.Fatalf("应有 1 个复审任务，code=%d", code)
	}
	rv := reviewsResp["reviews"][0]
	if rv.Trigger != "risk_threshold" || rv.ConditionID != "RC-RISK-THRESHOLD" || rv.Status != "open" {
		t.Fatalf("复审任务字段不符：%+v", rv)
	}

	code, resolved := requestJSON[decideResponse](t, srv, "POST", "/api/reviews/"+rv.ID+"/resolve",
		DecisionInput{Approver: "王合规", Decision: "reject", Comment: "风险越限且控制失效"})
	if code != 200 || resolved.Exception == nil || resolved.Exception.Status != "revoked" {
		t.Fatalf("复审驳回应撤销例外，code=%d resolved=%+v", code, resolved)
	}
}

func TestAuthorityChangeOpensReviewAndReapproveResetsValidity(t *testing.T) {
	srv := newTestServer(t)
	_, draft := requestJSON[Draft](t, srv, "POST", "/api/drafts", validDraftInput())
	_, app := requestJSON[Application](t, srv, "POST", "/api/drafts/"+draft.ID+"/submit", map[string]any{})
	_, decided := requestJSON[decideResponse](t, srv, "POST", "/api/applications/"+app.ID+"/decide",
		DecisionInput{Approver: "李安全", Decision: "approve"})
	exID := decided.Exception.ID

	code, result := requestJSON[ControlResult](t, srv, "POST", "/api/control/events",
		ControlEventInput{Type: "approval_authority_changed"})
	if code != 200 {
		t.Fatalf("authority change code=%d", code)
	}
	if result.NewRegistry.ApprovalAuthorityID != "AUTH-COMPLIANCE-COMMITTEE" {
		t.Fatalf("权限应切换到合规委员会，实际 %s", result.NewRegistry.ApprovalAuthorityID)
	}
	if len(result.ReviewsOpened) != 1 {
		t.Fatalf("权限变化应为该例外开立复审，实际 %v", result.ReviewsOpened)
	}

	_, reviewsResp := requestJSON[map[string][]ReviewCase](t, srv, "GET", "/api/reviews", nil)
	rv := reviewsResp["reviews"][0]
	code, resolved := requestJSON[decideResponse](t, srv, "POST", "/api/reviews/"+rv.ID+"/resolve",
		DecisionInput{Approver: "委员会", Decision: "approve", Comment: "确认新权限链"})
	if code != 200 || resolved.Exception.Status != "active" {
		t.Fatalf("复审通过应恢复 active，code=%d", code)
	}
	if resolved.Exception.PolicyReference.AuthorityID != "AUTH-COMPLIANCE-COMMITTEE" {
		t.Fatal("复审通过后引用应刷新为当前审批权限")
	}
	wantUntil := time.Now().AddDate(0, 0, 90).Format("2006-01-02") // 制度仍为 v1，有效期 90 天
	if resolved.Exception.ValidUntil != wantUntil {
		t.Fatalf("有效期应按当前制度 90 天重置为 %s，实际 %s", wantUntil, resolved.Exception.ValidUntil)
	}
	if exID != resolved.Exception.ID {
		t.Fatal("应是同一例外记录")
	}
}

func TestResetRestoresInitialRegistryAndClearsData(t *testing.T) {
	srv := newTestServer(t)
	requestJSON[Draft](t, srv, "POST", "/api/drafts", validDraftInput())
	requestJSON[ControlResult](t, srv, "POST", "/api/control/events", ControlEventInput{Type: "policy_version_changed"})
	if code, _ := requestJSON[map[string]any](t, srv, "POST", "/api/control/reset", nil); code != 200 {
		t.Fatalf("reset code=%d", code)
	}
	code, boot := requestJSON[map[string]any](t, srv, "GET", "/api/bootstrap", nil)
	if code != 200 {
		t.Fatalf("bootstrap code=%d", code)
	}
	reg := boot["registry"].(map[string]any)
	if reg["policyVersion"] != "v1.0.0" || reg["approvalAuthorityId"] != "AUTH-DATA-LEAD" {
		t.Fatalf("重置后注册表应回到初始值，实际 %v", reg)
	}
	_, drafts := requestJSON[map[string][]Draft](t, srv, "GET", "/api/drafts", nil)
	if len(drafts["drafts"]) != 0 {
		t.Fatal("重置后草稿应为空")
	}
}

func TestStaticPageServedWithVanillaAssets(t *testing.T) {
	srv := newTestServer(t)
	req := httptest.NewRequest("GET", "/", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "例外申请与复审工作台") {
		t.Fatalf("首页应返回原生 HTML 工作台，code=%d", rec.Code)
	}
	for _, asset := range []string{"/app.js", "/styles.css", "/views-drafts.js", "/views-flow.js", "/app-init.js"} {
		req := httptest.NewRequest("GET", asset, nil)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s 应可访问，code=%d", asset, rec.Code)
		}
	}
}

func TestValidatePolicyReference(t *testing.T) {
	if err := validatePolicyReference(RefSnapshot{PolicyVersion: "", EffectiveFrom: "2026-01-01", EffectiveTo: "2026-12-31", ExceptionValidityDays: 90}); err == nil {
		t.Fatal("缺少制度版本应校验失败")
	}
	if err := validatePolicyReference(RefSnapshot{PolicyVersion: "v1", EffectiveFrom: "bad", EffectiveTo: "2026-12-31", ExceptionValidityDays: 90}); err == nil {
		t.Fatal("非法生效期格式应校验失败")
	}
	if err := validatePolicyReference(RefSnapshot{PolicyVersion: "v1", EffectiveFrom: "2026-01-01", EffectiveTo: "2026-12-31", ExceptionValidityDays: 0}); err == nil {
		t.Fatal("缺少审批有效期应校验失败")
	}
	if err := validatePolicyReference(RefSnapshot{PolicyVersion: "v1", EffectiveFrom: "2026-01-01", EffectiveTo: "2026-12-31", ExceptionValidityDays: 90}); err != nil {
		t.Fatalf("合法引用不应报错：%v", err)
	}
}

func TestPendingApplicationMarkedStaleOnPolicyAndAuthorityChange(t *testing.T) {
	srv := newTestServer(t)
	_, draft := requestJSON[Draft](t, srv, "POST", "/api/drafts", validDraftInput())
	_, app := requestJSON[Application](t, srv, "POST", "/api/drafts/"+draft.ID+"/submit", map[string]any{})

	if code, _ := requestJSON[ControlResult](t, srv, "POST", "/api/control/events",
		ControlEventInput{Type: "policy_version_changed"}); code != http.StatusOK {
		t.Fatalf("policy event code=%d", code)
	}
	_, apps := requestJSON[map[string][]Application](t, srv, "GET", "/api/applications", nil)
	var got *Application
	for i := range apps["applications"] {
		if apps["applications"][i].ID == app.ID {
			got = &apps["applications"][i]
		}
	}
	if got == nil || !got.ReferenceStale || len(got.StaleReasons) == 0 {
		t.Fatalf("换版后待审批申请应标记 referenceStale：%+v", got)
	}
	if got.PolicyReference.PolicyVersion != "v1.0.0" {
		t.Fatal("申请冻结的引用快照不得被变化改写")
	}

	if code, _ := requestJSON[ControlResult](t, srv, "POST", "/api/control/events",
		ControlEventInput{Type: "approval_authority_changed"}); code != http.StatusOK {
		t.Fatalf("authority event code=%d", code)
	}
	_, apps2 := requestJSON[map[string][]Application](t, srv, "GET", "/api/applications", nil)
	for i := range apps2["applications"] {
		if apps2["applications"][i].ID == app.ID {
			if !apps2["applications"][i].ReferenceStale || len(apps2["applications"][i].StaleReasons) < 2 {
				t.Fatalf("权限变化应追加过时原因：%+v", apps2["applications"][i].StaleReasons)
			}
		}
	}
}

func ptr[T any](v T) *T { return &v }
