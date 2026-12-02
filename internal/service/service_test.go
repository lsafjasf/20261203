package service_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"prapproval/internal/domain"
	"prapproval/internal/service"
	"prapproval/internal/store"
)

func newTestService(t *testing.T) (*service.Service, *store.Store, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	svc := service.New(st)
	clock := time.Date(2026, 12, 3, 2, 0, 0, 0, time.UTC)
	svc.SetClock(func() time.Time { return clock })
	return svc, st, dir
}

func submitPaper(t *testing.T, svc *service.Service, applicant, budget, candidate string, qty int) *domain.Requisition {
	t.Helper()
	req, err := svc.Submit(service.SubmitInput{
		Title: "测试采购 " + candidate, ApplicantID: applicant, BudgetVersionID: budget,
		CandidateID: candidate, Items: []service.ItemInput{{SKU: "SKU-PAPER-A4", Quantity: qty}},
	})
	if err != nil {
		t.Fatalf("Submit 返回错误: %v", err)
	}
	return req
}

func asBizError(t *testing.T, err error, code string, status int) *service.Error {
	t.Helper()
	var biz *service.Error
	if !errors.As(err, &biz) {
		t.Fatalf("期望 *service.Error，实际 %T: %v", err, err)
	}
	if biz.Code != code || biz.Status != status {
		t.Fatalf("期望错误 %s/%d，实际 %s/%d: %s", code, status, biz.Code, biz.Status, biz.Msg)
	}
	return biz
}

func TestSubmitWritesSnapshotRiskAndReservation(t *testing.T) {
	svc, _, _ := newTestService(t)
	req := submitPaper(t, svc, "u_wu", "BG-OFF-2026-v1", "path-fast", 100)

	if req.Snapshot.TotalCents != 250_000 {
		t.Fatalf("快照合计应为 250000 分，实际 %d", req.Snapshot.TotalCents)
	}
	if req.Snapshot.Items[0].UnitPriceCents != 2_500 {
		t.Fatalf("快照单价应锁定目录价 2500 分，实际 %d", req.Snapshot.Items[0].UnitPriceCents)
	}
	if len(req.RiskFlags) != 1 || req.RiskFlags[0].Level != domain.RiskLow {
		t.Fatalf("A4 纸风险应为 low，实际 %+v", req.RiskFlags)
	}
	if req.Status != domain.StatusPending || req.ActiveRevision != 1 {
		t.Fatalf("新申请应为 pending/第1轮，实际 %s rev=%d", req.Status, req.ActiveRevision)
	}
	if len(req.Paths[0].Steps) != 2 || req.Paths[0].Steps[0].ApproverID != "u_zhang" {
		t.Fatalf("快速路径应解析为 张敏->李伟: %+v", req.Paths[0].Steps)
	}

	detail, err := svc.GetDetail(req.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Reservations) != 1 || detail.Reservations[0].Status != domain.ReservationHeld {
		t.Fatalf("应有 1 笔 held 预留: %+v", detail.Reservations)
	}
	if detail.Reservations[0].AmountCents != 250_000 || detail.Reservations[0].BudgetVersionID != "BG-OFF-2026-v1" {
		t.Fatalf("预留金额/版本错误: %+v", detail.Reservations[0])
	}
	bs, err := svc.Bootstrap()
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bs.Budgets {
		if b.ID == "BG-OFF-2026-v1" {
			if b.OccupiedCents != 250_000 || b.AvailableCents != 12_000_000-250_000 {
				t.Fatalf("预算占用视图错误 occupied=%d avail=%d", b.OccupiedCents, b.AvailableCents)
			}
		}
	}
}

func TestConcurrentReservationsNeverOversell(t *testing.T) {
	svc, st, dir := newTestService(t)
	if err := st.Update(func(d *store.Data) error {
		d.BudgetVersions = append(d.BudgetVersions, domain.BudgetVersion{
			ID: "BG-T-v1", BudgetID: "BG-T", Name: "并发测试预算", Period: "2026",
			Version: 1, TotalCents: 100_000, Currency: "CNY", Active: true, CreatedAt: "2026-12-01T00:00:00Z",
		})
		d.Catalog = append(d.Catalog, domain.CatalogItem{
			SKU: "SKU-T", Name: "并发测试物", Category: "office_supply", Unit: "个",
			PriceCents: 30_000, MarketRefCents: 30_000, Active: true,
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	const n = 10
	var wg sync.WaitGroup
	var mu sync.Mutex
	success, failed := 0, 0
	errCh := make(chan error, n)
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			_, err := svc.Submit(service.SubmitInput{
				Title: "并发单", ApplicantID: "u_wu", BudgetVersionID: "BG-T-v1",
				CandidateID: "path-fast", Items: []service.ItemInput{{SKU: "SKU-T", Quantity: 1}},
			})
			mu.Lock()
			if err == nil {
				success++
			} else {
				failed++
				var biz *service.Error
				if !errors.As(err, &biz) || biz.Code != "budget_exceeded" {
					errCh <- err
				}
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("非预期错误: %v", err)
	}
	if success != 3 || failed != 7 {
		t.Fatalf("10 笔各 30000 分、预算 100000：应 3 成功 7 预算拒绝，实际 success=%d failed=%d", success, failed)
	}
	bs, _ := svc.Bootstrap()
	for _, b := range bs.Budgets {
		if b.ID == "BG-T-v1" && b.OccupiedCents != 90_000 {
			t.Fatalf("并发后占用应为 90000，实际 %d", b.OccupiedCents)
		}
	}
	// 重新打开存储，确认 JSON 文件中的状态一致。
	reopened, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	var reqCount, heldCount int
	if err := reopened.View(func(d *store.Data) error {
		for _, r := range d.Requisitions {
			if r.BudgetVersionID == "BG-T-v1" {
				reqCount++
			}
		}
		for _, r := range d.Reservations {
			if r.BudgetVersionID == "BG-T-v1" && r.Status == domain.ReservationHeld {
				heldCount++
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if reqCount != 3 || heldCount != 3 {
		t.Fatalf("落盘后应有 3 申请 3 held 预留，实际 req=%d held=%d", reqCount, heldCount)
	}
}

func TestApprovalGuardAndDuplicateCannotTakeEffect(t *testing.T) {
	svc, _, _ := newTestService(t)
	req := submitPaper(t, svc, "u_wu", "BG-OFF-2026-v1", "path-fast", 10)

	// 非当前环节审批人不能审批。
	_, err := svc.Approve(req.ID, service.ApprovalInput{ApproverID: "u_wang", Decision: "approve", Comment: "x"})
	asBizError(t, err, "not_current_approver", 403)

	// 驳回意见必填。
	_, err = svc.Approve(req.ID, service.ApprovalInput{ApproverID: "u_zhang", Decision: "reject"})
	asBizError(t, err, "validation_failed", 400)

	// 部门经理同意，进入财务环节。
	detail, err := svc.Approve(req.ID, service.ApprovalInput{ApproverID: "u_zhang", Decision: "approve", Comment: "部门同意"})
	if err != nil {
		t.Fatal(err)
	}
	if detail.Status != domain.StatusPending {
		t.Fatalf("第一步后仍应审批中，实际 %s", detail.Status)
	}

	// 张敏重复提交同一环节：当前环节已是财务，拒绝且不产生第二条意见。
	_, err = svc.Approve(req.ID, service.ApprovalInput{ApproverID: "u_zhang", Decision: "approve", Comment: "重复"})
	asBizError(t, err, "not_current_approver", 403)

	// 财务终审通过。
	detail, err = svc.Approve(req.ID, service.ApprovalInput{ApproverID: "u_li", Decision: "approve", Comment: "预算无误"})
	if err != nil {
		t.Fatal(err)
	}
	if detail.Status != domain.StatusApproved {
		t.Fatalf("全部通过后应为 approved，实际 %s", detail.Status)
	}
	if len(detail.Opinions) != 2 {
		t.Fatalf("应只有 2 条意见，实际 %d", len(detail.Opinions))
	}
	if detail.Reservations[0].Status != domain.ReservationCommitted {
		t.Fatalf("通过后预留应 committed，实际 %s", detail.Reservations[0].Status)
	}

	// 终态后重复审批必须失败。
	_, err = svc.Approve(req.ID, service.ApprovalInput{ApproverID: "u_li", Decision: "approve", Comment: "再来一次"})
	asBizError(t, err, "duplicate_approval", 409)

	detail, _ = svc.GetDetail(req.ID)
	if len(detail.Opinions) != 2 {
		t.Fatalf("重复审批后意见数仍应为 2，实际 %d", len(detail.Opinions))
	}
	if detail.Opinions[0].Comment != "部门同意" || detail.Opinions[0].ApproverID != "u_zhang" {
		t.Fatalf("已办意见内容被改写: %+v", detail.Opinions[0])
	}
}

func TestRejectReleasesReservation(t *testing.T) {
	svc, _, _ := newTestService(t)
	req := submitPaper(t, svc, "u_wu", "BG-OFF-2026-v1", "path-fast", 5)
	detail, err := svc.Approve(req.ID, service.ApprovalInput{ApproverID: "u_zhang", Decision: "reject", Comment: "本季度不需要"})
	if err != nil {
		t.Fatal(err)
	}
	if detail.Status != domain.StatusRejected || detail.StatusReason != "本季度不需要" {
		t.Fatalf("驳回状态/原因错误: %s %s", detail.Status, detail.StatusReason)
	}
	if detail.Reservations[0].Status != domain.ReservationReleased || detail.Reservations[0].ReleasedAt == "" {
		t.Fatalf("驳回后预留应 released: %+v", detail.Reservations[0])
	}
	bs, _ := svc.Bootstrap()
	for _, b := range bs.Budgets {
		if b.ID == "BG-OFF-2026-v1" && b.OccupiedCents != 0 {
			t.Fatalf("驳回释放后占用应为 0，实际 %d", b.OccupiedCents)
		}
	}
}

func TestWithdrawReleasesQuotaAndGuards(t *testing.T) {
	svc, _, _ := newTestService(t)
	req := submitPaper(t, svc, "u_wu", "BG-OFF-2026-v1", "path-fast", 8)

	// 非申请人不能撤回。
	_, err := svc.Withdraw(req.ID, "u_chen")
	asBizError(t, err, "not_applicant", 403)

	detail, err := svc.Withdraw(req.ID, "u_wu")
	if err != nil {
		t.Fatal(err)
	}
	if detail.Status != domain.StatusWithdrawn {
		t.Fatalf("撤回后状态应为 withdrawn，实际 %s", detail.Status)
	}
	if detail.Reservations[0].Status != domain.ReservationReleased {
		t.Fatalf("撤回必须释放额度: %+v", detail.Reservations[0])
	}
	// 重复撤回不生效。
	_, err = svc.Withdraw(req.ID, "u_wu")
	asBizError(t, err, "withdraw_conflict", 409)
}

func TestBudgetAdjustmentInvalidatesRecomputesKeepsOpinions(t *testing.T) {
	svc, _, _ := newTestService(t)
	req := submitPaper(t, svc, "u_wu", "BG-OFF-2026-v1", "path-fast", 20)
	if _, err := svc.Approve(req.ID, service.ApprovalInput{ApproverID: "u_zhang", Decision: "approve", Comment: "第一轮部门意见"}); err != nil {
		t.Fatal(err)
	}

	result, err := svc.AdjustBudgetVersion("BG-OFF-2026-v1", service.AdjustBudgetInput{TotalCents: 10_000_000, Note: "季度调整"})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Recomputed) != 1 || result.Recomputed[0] != req.ID {
		t.Fatalf("应有 1 单重算，实际 %+v", result)
	}

	detail, err := svc.GetDetail(req.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Status != domain.StatusPending || detail.ActiveRevision != 2 {
		t.Fatalf("重算后应 pending/第2轮，实际 %s rev=%d", detail.Status, detail.ActiveRevision)
	}
	if len(detail.Paths) != 2 {
		t.Fatalf("应有两轮路径，实际 %d", len(detail.Paths))
	}
	if detail.Paths[0].Status != domain.PathInvalidated || detail.Paths[0].InvalidateReason == "" {
		t.Fatalf("旧轮次应失效并记录原因: %+v", detail.Paths[0])
	}
	active := detail.Paths[1]
	if active.Status != domain.PathActive || len(active.Steps) != 2 {
		t.Fatalf("新轮次应活跃且含 2 环节: %+v", active)
	}
	if len(detail.Opinions) != 1 || detail.Opinions[0].Revision != 1 || detail.Opinions[0].Comment != "第一轮部门意见" {
		t.Fatalf("已办意见必须原样保留在旧轮次: %+v", detail.Opinions)
	}
	var held, released int
	for _, r := range detail.Reservations {
		switch r.Status {
		case domain.ReservationHeld:
			held++
		case domain.ReservationReleased:
			released++
		}
	}
	if held != 1 || released != 1 {
		t.Fatalf("重算应旧预留释放+新预留持有，实际 held=%d released=%d", held, released)
	}

	// 新轮次重新审批到底；旧意见仍不可改写。
	if _, err := svc.Approve(req.ID, service.ApprovalInput{ApproverID: "u_zhang", Decision: "approve", Comment: "第二轮部门意见"}); err != nil {
		t.Fatal(err)
	}
	detail, err = svc.Approve(req.ID, service.ApprovalInput{ApproverID: "u_li", Decision: "approve", Comment: "第二轮财务通过"})
	if err != nil {
		t.Fatal(err)
	}
	if detail.Status != domain.StatusApproved {
		t.Fatalf("第二轮审批后应通过，实际 %s", detail.Status)
	}
	if len(detail.Opinions) != 3 {
		t.Fatalf("应有 3 条意见（旧1+新2），实际 %d", len(detail.Opinions))
	}
	if detail.Opinions[0].Comment != "第一轮部门意见" || detail.Opinions[0].Revision != 1 {
		t.Fatalf("旧意见被改写: %+v", detail.Opinions[0])
	}
}

func TestPublishBudgetVersionRebindsReservation(t *testing.T) {
	svc, _, _ := newTestService(t)
	req, err := svc.Submit(service.SubmitInput{
		Title: "IT 显示器批量", ApplicantID: "u_chen", BudgetVersionID: "BG-IT-2026-v1",
		CandidateID: "path-standard",
		Items:       []service.ItemInput{{SKU: "SKU-MON-27", Quantity: 10}},
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := svc.PublishBudgetVersion(service.PublishBudgetInput{
		BudgetID: "BG-IT-2026", TotalCents: 20_000_000, Note: "Q4 追加",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.BudgetVersionID != "BG-IT-2026-v2" || len(result.Recomputed) != 1 {
		t.Fatalf("发布结果异常: %+v", result)
	}
	detail, err := svc.GetDetail(req.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.BudgetVersionID != "BG-IT-2026-v2" || detail.ActiveRevision != 2 {
		t.Fatalf("申请应切换到 v2 第2轮: bv=%s rev=%d", detail.BudgetVersionID, detail.ActiveRevision)
	}
	var onV2Held, onV1Released bool
	for _, r := range detail.Reservations {
		if r.BudgetVersionID == "BG-IT-2026-v2" && r.Status == domain.ReservationHeld {
			onV2Held = true
		}
		if r.BudgetVersionID == "BG-IT-2026-v1" && r.Status == domain.ReservationReleased {
			onV1Released = true
		}
	}
	if !onV2Held || !onV1Released {
		t.Fatalf("应在 v2 持有新预留、v1 旧预留释放: %+v", detail.Reservations)
	}
	// 旧版本已停用，不能再用于新提交。
	_, err = svc.Submit(service.SubmitInput{
		Title: "旧版本提交", ApplicantID: "u_chen", BudgetVersionID: "BG-IT-2026-v1",
		CandidateID: "path-fast", Items: []service.ItemInput{{SKU: "SKU-MOUSE-WL", Quantity: 1}},
	})
	asBizError(t, err, "budget_version_inactive", 409)
}

func TestApproverChangeRecomputesWithNewApprover(t *testing.T) {
	svc, _, _ := newTestService(t)
	req, err := svc.Submit(service.SubmitInput{
		Title: "服务器采购", ApplicantID: "u_chen", BudgetVersionID: "BG-IT-2026-v1",
		CandidateID: "path-standard",
		Items:       []service.ItemInput{{SKU: "SKU-SRV-R7", Quantity: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// 金额 49,999 元：触发 IT 负责人但未触发 CFO。
	if len(req.Paths[0].Steps) != 3 {
		t.Fatalf("服务器路径应为 张敏->赵磊->李伟，实际 %+v", req.Paths[0].Steps)
	}

	result, err := svc.AssignApprover("it_director", service.AssignApproverInput{ApproverID: "u_sun"})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Recomputed) != 1 || result.ApproverName != "孙杰" {
		t.Fatalf("审批人变更结果异常: %+v", result)
	}
	detail, _ := svc.GetDetail(req.ID)
	active := detail.Paths[len(detail.Paths)-1]
	var itStep *domain.PathStep
	for i := range active.Steps {
		if active.Steps[i].Role == "it_director" {
			itStep = &active.Steps[i]
		}
	}
	if itStep == nil || itStep.ApproverID != "u_sun" || itStep.ApproverName != "孙杰" {
		t.Fatalf("重算后 IT 环节应解析为孙杰: %+v", itStep)
	}
	// 审批人变更不涉及预算，原预留保持 held 且只有一笔。
	if len(detail.Reservations) != 1 || detail.Reservations[0].Status != domain.ReservationHeld {
		t.Fatalf("审批人变更不应重置预留: %+v", detail.Reservations)
	}

	// 用新名册走完审批。
	if _, err := svc.Approve(req.ID, service.ApprovalInput{ApproverID: "u_zhang", Decision: "approve", Comment: "部门同意"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Approve(req.ID, service.ApprovalInput{ApproverID: "u_sun", Decision: "approve", Comment: "技术方案可行"}); err != nil {
		t.Fatalf("新 IT 负责人孙杰应能审批: %v", err)
	}
	final, err := svc.Approve(req.ID, service.ApprovalInput{ApproverID: "u_li", Decision: "approve", Comment: "财务通过"})
	if err != nil {
		t.Fatal(err)
	}
	if final.Status != domain.StatusApproved {
		t.Fatalf("新路径审批后应通过: %s", final.Status)
	}
	var foundSun bool
	for _, op := range final.Opinions {
		if op.ApproverID == "u_sun" && op.Comment == "技术方案可行" && op.Revision == 2 {
			foundSun = true
		}
	}
	if !foundSun {
		t.Fatalf("应记录孙杰在第2轮的意见: %+v", final.Opinions)
	}

	// 非法审批人/角色变更被拒绝。
	_, err = svc.AssignApprover("it_director", service.AssignApproverInput{ApproverID: "u_wu"})
	asBizError(t, err, "validation_failed", 400)
	_, err = svc.AssignApprover("nonexistent_role", service.AssignApproverInput{ApproverID: "u_sun"})
	asBizError(t, err, "role_not_found", 404)
}

func TestPathValidationRejectsTamperedCandidates(t *testing.T) {
	svc, _, _ := newTestService(t)
	// 2 台服务器 = 99,998 元，触发 CFO；简易路径不可选。
	_, err := svc.Submit(service.SubmitInput{
		Title: "超额走快路", ApplicantID: "u_chen", BudgetVersionID: "BG-IT-2026-v1",
		CandidateID: "path-fast", Items: []service.ItemInput{{SKU: "SKU-SRV-R7", Quantity: 2}},
	})
	asBizError(t, err, "invalid_path", 409)

	_, err = svc.Submit(service.SubmitInput{
		Title: "伪造路径", ApplicantID: "u_chen", BudgetVersionID: "BG-IT-2026-v1",
		CandidateID: "path-hack", Items: []service.ItemInput{{SKU: "SKU-PAPER-A4", Quantity: 1}},
	})
	asBizError(t, err, "invalid_path", 409)

	// 单台高风险服务器同样不能走简易路径。
	_, err = svc.Submit(service.SubmitInput{
		Title: "高风险快路", ApplicantID: "u_chen", BudgetVersionID: "BG-IT-2026-v1",
		CandidateID: "path-fast", Items: []service.ItemInput{{SKU: "SKU-SRV-R7", Quantity: 1}},
	})
	asBizError(t, err, "invalid_path", 409)
}

func TestSubmitBudgetExceededCreatesNothing(t *testing.T) {
	svc, _, _ := newTestService(t)
	// 100 把人体工学椅 = 189,900 元，超过行政预算 120,000 元。
	_, err := svc.Submit(service.SubmitInput{
		Title: "超预算采购", ApplicantID: "u_wu", BudgetVersionID: "BG-OFF-2026-v1",
		CandidateID: "path-standard", Items: []service.ItemInput{{SKU: "SKU-CHAIR-ERG", Quantity: 100}},
	})
	asBizError(t, err, "budget_exceeded", 409)
	list, err := svc.ListRequisitions()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Fatalf("预算拒绝后不应创建申请，实际 %d 张", len(list))
	}
}

func TestMockCandidatesEndpointRules(t *testing.T) {
	svc, _, _ := newTestService(t)
	candidates, input, err := svc.PathCandidates([]service.ItemInput{{SKU: "SKU-PAPER-A4", Quantity: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if input.TotalCents != 2_500 || input.HighRisk {
		t.Fatalf("纸张输入摘要异常: %+v", input)
	}
	var fast, standard bool
	for _, c := range candidates {
		if c.ID == "path-fast" && c.Eligible {
			fast = true
		}
		if c.ID == "path-standard" && c.Recommended && len(c.Steps) == 2 {
			standard = true
		}
	}
	if !fast || !standard {
		t.Fatalf("小额纸张应返回可选 fast 与标准路径: %+v", candidates)
	}
}
