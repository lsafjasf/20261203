package engine

import (
	"log"

	"campaignboard/internal/domain"
	"campaignboard/internal/mock"
)

// SeedIfEmpty 在 JSON 中没有任何活动时写入一个演示活动，
// 一次性展示：任务 DAG 与负责人、跨团队延期传播、审批自动锁定、
// 外部渠道失败与待处理补偿点。所有状态都经由正式引擎路径产生并落盘。
func (s *Service) SeedIfEmpty() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.campaigns) > 0 {
		return nil
	}

	in := domain.CampaignInput{
		Name:      "双12 会员拉新冲刺",
		Goal:      "acquisition",
		Channels:  []string{"sms", "wechat", "douyin"},
		StartDate: "2026-12-05",
		EndDate:   "2026-12-16",
		Owner:     mock.OwnerOps,
	}
	c, err := BuildCampaign(in, s.now())
	if err != nil {
		return err
	}
	s.campaigns = append(s.campaigns, c)

	// 1) 数据团队人群圈选延期 2 天 → 沿跨团队依赖传播到全部下游任务。
	audience := mustTask(c, "audience")
	audience.OwnDelayDays += 2
	delta := RecomputeShifts(c)
	ev := BuildDelayEventWithDelta(c, audience, 2, "manual",
		"数据团队人群数据源接入延迟，人群包圈选延后 2 天", delta)
	c.DelayEvents = append(c.DelayEvents, ev)

	// 2) 完成人群圈选。
	if err := s.completeLocked(c, audience, mock.OwnerData); err != nil {
		return err
	}

	// 3) 短信链：完成素材 → 完成审批（审批通过自动锁定素材与审批任务）。
	smsCreative := mustTask(c, "creative-sms")
	if err := s.completeLocked(c, smsCreative, mock.OwnerDesign); err != nil {
		return err
	}
	smsApproval := mustTask(c, "approval-sms")
	if err := s.completeLocked(c, smsApproval, mock.OwnerCompliance); err != nil {
		return err
	}

	// 4) 注入一次性短信渠道故障并执行发送：保留已完成步骤，生成补偿点。
	s.gw.SetFault("sms", true)
	smsSend := mustTask(c, "send-sms")
	s.runSendLocked(c, smsSend, "")

	if err := s.persistLocked(); err != nil {
		return err
	}
	log.Printf("seed: 已写入演示活动 %s（含 1 个待处理补偿点），数据目录 %s", c.ID, s.files.Dir)
	return nil
}

func mustTask(c *domain.Campaign, id string) *domain.Task {
	t, err := FindTask(c, id)
	if err != nil {
		panic(err)
	}
	return t
}
