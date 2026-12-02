package engine_test

import (
	"errors"
	"testing"

	"campaignboard/internal/domain"
	"campaignboard/internal/engine"
	"campaignboard/internal/mock"
	"campaignboard/internal/store"
)

func newTestService(t *testing.T) *engine.Service {
	t.Helper()
	files, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	svc, err := engine.NewService(files, mock.NewGateway())
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return svc
}

func testInput(channels ...string) domain.CampaignInput {
	if len(channels) == 0 {
		channels = []string{"sms", "wechat"}
	}
	return domain.CampaignInput{
		Name: "测试活动", Goal: "acquisition", Channels: channels,
		StartDate: "2026-12-10", EndDate: "2026-12-25", Owner: "测试运营",
	}
}

func taskByID(c *domain.Campaign, id string) *domain.Task {
	for _, t := range c.Tasks {
		if t.ID == id {
			return t
		}
	}
	return nil
}

func TestCreateCampaignGeneratesDAGWithOwnersAndSuggestions(t *testing.T) {
	svc := newTestService(t)
	c, err := svc.CreateCampaign(testInput("sms", "wechat"))
	if err != nil {
		t.Fatalf("CreateCampaign: %v", err)
	}
	if len(c.Tasks) != 9 {
		t.Fatalf("任务数 = %d, 期望 9（1 人群 + 2 渠道 × 4）", len(c.Tasks))
	}
	wantDeps := map[string][]string{
		"audience":        nil,
		"creative-sms":    {"audience"},
		"approval-sms":    {"creative-sms"},
		"send-sms":        {"approval-sms"},
		"check-sms":       {"send-sms"},
		"creative-wechat": {"audience"},
	}
	for id, deps := range wantDeps {
		tt := taskByID(c, id)
		if tt == nil {
			t.Errorf("缺少任务 %s", id)
			continue
		}
		if len(tt.Deps) != len(deps) {
			t.Errorf("%s 依赖 = %v, 期望 %v", id, tt.Deps, deps)
		}
		if tt.Owner == "" || tt.Team == "" {
			t.Errorf("%s 缺少负责人/团队", id)
		}
		if tt.PlannedStart != tt.BaseStart || tt.PlannedEnd != tt.BaseEnd {
			t.Errorf("%s 初始计划日期应等于基线", id)
		}
	}
	for _, id := range []string{"creative-sms", "approval-sms", "send-sms"} {
		if taskByID(c, id).Suggestion == nil {
			t.Errorf("%s 缺少本地 mock 建议", id)
		}
	}
	if taskByID(c, "creative-sms").Suggestion.Copy == "" {
		t.Error("素材建议文案为空")
	}
	if taskByID(c, "approval-sms").Suggestion.Approver == "" {
		t.Error("审批建议缺少审批人")
	}
	if taskByID(c, "send-sms").Suggestion.BestTime == "" {
		t.Error("发送建议缺少最佳时间")
	}
	if c.StartDate != "2026-12-10" || c.EndDate != "2026-12-25" {
		t.Errorf("日期未回写: %s ~ %s", c.StartDate, c.EndDate)
	}
}

func TestInvalidInputRejected(t *testing.T) {
	svc := newTestService(t)
	badGoal := testInput()
	badGoal.Goal = "not-a-goal"
	if _, err := svc.CreateCampaign(badGoal); !errors.Is(err, engine.ErrInvalidInput) {
		t.Fatalf("非法目标应返回 ErrInvalidInput, got %v", err)
	}
	in := testInput("sms")
	in.Goal = "brand"
	in.EndDate = "2026-12-01"
	if _, err := svc.CreateCampaign(in); !errors.Is(err, engine.ErrInvalidInput) {
		t.Fatalf("结束早于开始应报错, got %v", err)
	}
	in2 := testInput("unknown-channel")
	if _, err := svc.CreateCampaign(in2); !errors.Is(err, engine.ErrInvalidInput) {
		t.Fatalf("无有效渠道应报错, got %v", err)
	}
}

func TestDelayPropagatesAcrossTeams(t *testing.T) {
	svc := newTestService(t)
	c, err := svc.CreateCampaign(testInput("sms", "wechat"))
	if err != nil {
		t.Fatal(err)
	}
	c, err = svc.ApplyDelay(c.ID, engine.DelayRequest{TaskID: "audience", Days: 2, Reason: "数据延迟", By: "方舟"})
	if err != nil {
		t.Fatalf("ApplyDelay: %v", err)
	}
	if got := taskByID(c, "audience").ShiftDays; got != 2 {
		t.Errorf("audience shift = %d, 期望 2", got)
	}
	for _, id := range []string{"creative-sms", "approval-sms", "send-sms", "check-sms", "creative-wechat", "check-wechat"} {
		if got := taskByID(c, id).ShiftDays; got != 2 {
			t.Errorf("%s shift = %d, 期望沿 DAG 传播 2 天", id, got)
		}
	}
	cr := taskByID(c, "creative-sms")
	if cr.PlannedStart != "2026-12-13" { // 基线 12-11 + 2（audience 12-10，creative 基线 12-11）
		t.Errorf("creative 计划开始 = %s, 期望 2026-12-13", cr.PlannedStart)
	}
	if len(c.DelayEvents) != 1 || !c.DelayEvents[0].CrossTeam {
		t.Fatalf("应记录 1 条跨团队传播事件, events=%+v", c.DelayEvents)
	}
	foundCross := false
	for _, p := range c.DelayEvents[0].Propagated {
		if p.TaskID == "creative-sms" && p.Days == 2 && p.CrossTeam {
			foundCross = true
		}
	}
	if !foundCross {
		t.Error("传播记录中缺少 creative-sms 的跨团队 +2 天")
	}

	// 渠道延期：只影响 sms 链，wechat 链保持 +2。
	c, err = svc.ApplyChannelDelay(c.ID, "sms", 1, "抖音? 不，sms 渠道排期延后", "周婷")
	if err != nil {
		t.Fatalf("ApplyChannelDelay: %v", err)
	}
	if got := taskByID(c, "send-sms").ShiftDays; got != 3 { // 自身 1 + 上游传播 2
		t.Errorf("send-sms shift = %d, 期望 3", got)
	}
	if got := taskByID(c, "check-sms").ShiftDays; got != 3 {
		t.Errorf("check-sms shift = %d, 期望 3", got)
	}
	if got := taskByID(c, "check-wechat").ShiftDays; got != 2 {
		t.Errorf("check-wechat shift = %d, 期望仍为 2（渠道延期不跨渠道）", got)
	}
	if c.DelayEvents[1].Source != "channel" {
		t.Errorf("第二条事件来源 = %s, 期望 channel", c.DelayEvents[1].Source)
	}
}

func TestCompletionGateAutoLockAndMoveRules(t *testing.T) {
	svc := newTestService(t)
	c, err := svc.CreateCampaign(testInput("sms"))
	if err != nil {
		t.Fatal(err)
	}
	cid := c.ID

	if _, err := svc.CompleteTask(cid, "send-sms", "郑凯"); !errors.Is(err, engine.ErrDependency) {
		t.Fatalf("依赖未完成时应拒绝完成, got %v", err)
	}
	if _, err := svc.CompleteTask(cid, "audience", "方舟"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CompleteTask(cid, "creative-sms", "林晓"); err != nil {
		t.Fatal(err)
	}
	c, err = svc.CompleteTask(cid, "approval-sms", "王敏")
	if err != nil {
		t.Fatalf("审批完成: %v", err)
	}
	if !taskByID(c, "approval-sms").Locked || !taskByID(c, "creative-sms").Locked {
		t.Fatal("审批通过后应自动锁定审批与素材任务")
	}
	if taskByID(c, "creative-sms").LockInfo.Reason == "" {
		t.Error("锁定原因缺失")
	}
	locks := svc.ListLocks()
	if len(locks) != 2 {
		t.Fatalf("锁定台账应有 2 条记录, got %d", len(locks))
	}

	if _, err := svc.MoveTask(cid, "creative-sms", "up", "林晓"); !errors.Is(err, engine.ErrLocked) {
		t.Fatalf("锁定任务调整顺序应返回 ErrLocked, got %v", err)
	}
	if _, err := svc.MoveTask(cid, "check-sms", "up", "郑凯"); !errors.Is(err, engine.ErrOrderViolation) {
		t.Fatalf("把检查移到发送之前应违反依赖, got %v", err)
	}
}

func TestMoveReordersIndependentTasks(t *testing.T) {
	svc := newTestService(t)
	c, err := svc.CreateCampaign(testInput("sms", "wechat"))
	if err != nil {
		t.Fatal(err)
	}
	checkSMS := taskByID(c, "check-sms")
	creativeWX := taskByID(c, "creative-wechat")
	before := creativeWX.Seq
	c, err = svc.MoveTask(c.ID, "creative-wechat", "up", "孙悦")
	if err != nil {
		t.Fatalf("跨链相邻交换应允许: %v", err)
	}
	if taskByID(c, "creative-wechat").Seq != checkSMS.Seq || taskByID(c, "check-sms").Seq != before {
		t.Errorf("交换后顺序异常: wx=%d checkSms=%d (before wx=%d)",
			taskByID(c, "creative-wechat").Seq, taskByID(c, "check-sms").Seq, before)
	}
}
