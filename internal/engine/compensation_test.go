package engine_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"campaignboard/internal/domain"
)

func TestChannelFailurePreservesStepsAndCreatesCompensation(t *testing.T) {
	svc := newTestService(t)
	c, err := svc.CreateCampaign(testInput("sms"))
	if err != nil {
		t.Fatal(err)
	}
	cid := c.ID
	for _, id := range []string{"audience", "creative-sms", "approval-sms"} {
		if _, err := svc.CompleteTask(cid, id, "tester"); err != nil {
			t.Fatalf("完成 %s: %v", id, err)
		}
	}

	svc.Gateway().SetFault("sms", true)
	c, err = svc.RunTask(cid, "send-sms", "周婷")
	if err != nil {
		t.Fatalf("RunTask 不应把渠道失败作为 error 返回: %v", err)
	}
	send := taskByID(c, "send-sms")
	if send.Status != domain.StatusFailed {
		t.Fatalf("发送任务状态 = %s, 期望 failed", send.Status)
	}
	if send.Attempts != 1 || len(send.RouteHistory) != 1 || send.RouteHistory[0].OK {
		t.Fatalf("发送痕迹异常: attempts=%d hops=%+v", send.Attempts, send.RouteHistory)
	}
	if send.LastError == "" {
		t.Error("应记录渠道错误信息")
	}
	// 已完成步骤必须保留。
	for _, id := range []string{"audience", "creative-sms", "approval-sms"} {
		if got := taskByID(c, id).Status; got != domain.StatusDone {
			t.Errorf("已完成步骤 %s 状态被破坏: %s", id, got)
		}
	}
	if !taskByID(c, "creative-sms").Locked {
		t.Error("审批通过的素材锁定状态应保留")
	}

	points := svc.ListCompensations()
	if len(points) != 1 {
		t.Fatalf("补偿点数量 = %d, 期望 1", len(points))
	}
	cp := points[0]
	if cp.Status != domain.CompPending || cp.TaskID != "send-sms" || cp.Channel != "sms" {
		t.Fatalf("补偿点内容异常: %+v", cp)
	}
	if len(cp.Actions) != 3 {
		t.Fatalf("补偿动作数 = %d, 期望 3", len(cp.Actions))
	}

	// JSON 文件确实落盘且可解析。
	dir := svc.DataDir()
	for _, name := range []string{"campaigns.json", "locks.json", "compensations.json"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("JSON 文件 %s 不存在: %v", name, err)
		}
	}
	var persisted []domain.CompensationPoint
	b, _ := os.ReadFile(filepath.Join(dir, "compensations.json"))
	if err := json.Unmarshal(b, &persisted); err != nil {
		t.Fatalf("compensations.json 解析失败: %v", err)
	}
	if len(persisted) != 1 || persisted[0].ID != cp.ID {
		t.Fatal("compensations.json 内容与内存不一致")
	}

	// 执行「切换备用渠道（短信 → 站内推送）」补偿。
	cpSnap, cSnap, msg, err := svc.ExecuteCompensation(cp.ID, domain.ActionReroute, "周婷")
	if err != nil || msg != "" {
		t.Fatalf("改道补偿失败: err=%v msg=%q", err, msg)
	}
	if cpSnap.Status != domain.CompResolved {
		t.Error("补偿点应闭环")
	}
	rerouteAction := cpSnap.Actions[1]
	if rerouteAction.Type != domain.ActionReroute || rerouteAction.Status != "executed" {
		t.Errorf("改道动作状态异常: %+v", rerouteAction)
	}
	send = taskByID(cSnap, "send-sms")
	if send.Status != domain.StatusDone {
		t.Errorf("改道成功后发送任务应完成, got %s", send.Status)
	}
	if send.Result["reroutedTo"] != "push" {
		t.Errorf("应改道到 push, result=%+v", send.Result)
	}
	if len(send.RouteHistory) != 2 || send.RouteHistory[1].Channel != "push" || !send.RouteHistory[1].OK {
		t.Errorf("改道痕迹异常: %+v", send.RouteHistory)
	}
}

func TestCompensationRetryAndCompensate(t *testing.T) {
	svc := newTestService(t)
	c, err := svc.CreateCampaign(testInput("sms"))
	if err != nil {
		t.Fatal(err)
	}
	cid := c.ID
	for _, id := range []string{"audience", "creative-sms", "approval-sms"} {
		if _, err := svc.CompleteTask(cid, id, "tester"); err != nil {
			t.Fatal(err)
		}
	}
	svc.Gateway().SetFault("sms", true)
	if _, err := svc.RunTask(cid, "send-sms", "tester"); err != nil {
		t.Fatal(err)
	}
	cp := svc.ListCompensations()[0]

	// 故障为一次性注入，已被失败尝试消费；直接重试应成功并闭环。
	cpSnap, _, msg, err := svc.ExecuteCompensation(cp.ID, domain.ActionRetry, "周婷")
	if err != nil || msg != "" {
		t.Fatalf("重试失败: err=%v msg=%q", err, msg)
	}
	if cpSnap.Status != domain.CompResolved || cpSnap.Actions[0].Status != "executed" {
		t.Fatalf("重试后补偿点应通过 retry 动作闭环: %+v", cpSnap)
	}

	// 已闭环的补偿点不能重复执行。
	if _, _, _, err := svc.ExecuteCompensation(cp.ID, domain.ActionCompensate, "tester"); err == nil {
		t.Fatal("已闭环补偿点应拒绝再次操作")
	}

	// 另起一次失败，走「执行补偿」动作：原发送任务保留 failed，补偿交易成功。
	svc.Gateway().SetFault("sms", true)
	if _, err := svc.RunTask(cid, "send-sms", "tester"); err != nil {
		t.Fatal(err)
	}
	// 同一任务已有一个 resolved 补偿点，失败会新建 pending 补偿点。
	pending := svc.ListCompensations()
	var newCP *domain.CompensationPoint
	for i := range pending {
		if pending[i].Status == domain.CompPending {
			newCP = &pending[i]
		}
	}
	if newCP == nil {
		t.Fatal("第二次失败应生成新的待处理补偿点")
	}
	cp2, c2, msg, err := svc.ExecuteCompensation(newCP.ID, domain.ActionCompensate, "运营")
	if err != nil || msg != "" {
		t.Fatalf("补偿动作失败: err=%v msg=%q", err, msg)
	}
	if cp2.Status != domain.CompResolved || cp2.Actions[2].Status != "executed" {
		t.Fatalf("补偿动作应执行并闭环: %+v", cp2)
	}
	if taskByID(c2, "send-sms").Status != domain.StatusFailed {
		t.Error("执行补偿不应改变原始失败发送任务的保留状态")
	}
	if taskByID(c2, "send-sms").Result["compensation"] == nil {
		t.Error("任务结果应记录补偿回执")
	}
}

func TestSeedDemoIsIdempotentAndPersisted(t *testing.T) {
	svc := newTestService(t)
	if err := svc.SeedIfEmpty(); err != nil {
		t.Fatalf("SeedIfEmpty: %v", err)
	}
	campaigns := svc.ListCampaigns()
	if len(campaigns) != 1 {
		t.Fatalf("种子活动数 = %d", len(campaigns))
	}
	c := campaigns[0]
	if taskByID(c, "send-sms").Status != domain.StatusFailed {
		t.Error("种子应包含一个短信发送失败场景")
	}
	if len(svc.ListCompensations()) != 1 || svc.ListCompensations()[0].Status != domain.CompPending {
		t.Error("种子应包含 1 个待处理补偿点")
	}
	if len(svc.ListLocks()) < 2 {
		t.Errorf("种子应包含自动锁定台账, got %d", len(svc.ListLocks()))
	}
	if len(c.DelayEvents) != 1 || !c.DelayEvents[0].CrossTeam {
		t.Error("种子应包含跨团队延期传播事件")
	}
	if err := svc.SeedIfEmpty(); err != nil {
		t.Fatal(err)
	}
	if len(svc.ListCampaigns()) != 1 {
		t.Error("重复种子不应产生第二个活动")
	}
}
