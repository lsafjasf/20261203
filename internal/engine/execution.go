package engine

import (
	"fmt"
	"time"

	"campaignboard/internal/domain"
	"campaignboard/internal/mock"
)

// RunTask 执行任务承载的自动化动作。
//   - send：调用本地 mock 外部渠道网关；失败时保留全部已完成步骤并生成补偿点。
//   - creative：按 mock 建议生成素材草稿结果。
//   - approval / check：产出 mock 审批 / 检查结果并走完成校验与锁定副作用。
//
// 渠道失败属于可展示的业务结果（任务置 failed、补偿点 pending），不作为 Go error 返回。
func (s *Service) RunTask(campaignID, taskID, _ string) (*domain.Campaign, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.findCampaignLocked(campaignID)
	if err != nil {
		return nil, err
	}
	t, err := FindTask(c, taskID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	switch t.Kind {
	case domain.KindSend:
		s.runSendLocked(c, t, "")
	case domain.KindCreative:
		if t.Status == domain.StatusTodo {
			t.Status = domain.StatusDoing
		}
		t.Result = map[string]any{
			"artifact": "素材草稿已按本地 mock 建议生成，待负责人确认后标记完成",
			"title":    suggestionTitle(t),
			"copy":     suggestionCopy(t),
			"at":       now.Format("2006-01-02 15:04:05"),
		}
		t.UpdatedAt = now
	case domain.KindApproval:
		if t.Status == domain.StatusTodo {
			t.Status = domain.StatusDoing
		}
		t.Result = map[string]any{
			"decision":  "approved",
			"approver":  t.Suggestion.Approver,
			"checklist": t.Suggestion.Checklist,
			"at":        now.Format("2006-01-02 15:04:05"),
			"note":      "本地 mock 审批：清单全部通过，建议批准",
		}
		if err := s.completeLocked(c, t, t.Owner); err != nil {
			return nil, err
		}
	case domain.KindCheck:
		if t.Status == domain.StatusTodo {
			t.Status = domain.StatusDoing
		}
		t.Result = map[string]any{
			"deliverRate": "98.6%",
			"clickRate":   "4.2%",
			"conversion":  "312 单（mock）",
			"checklist":   t.Suggestion.Checklist,
			"conclusion":  "检查通过，指标正常",
			"at":          now.Format("2006-01-02 15:04:05"),
		}
		if err := s.completeLocked(c, t, t.Owner); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("%w: 任务类型 %s 无可执行动作", ErrInvalidInput, t.Kind)
	}
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneViaJSON(c), nil
}

// ExecuteCompensation 执行补偿点上的动作，返回最新补偿点与活动快照。
// actionMsg 非空表示动作已处理但渠道再次失败，前端据此提示并刷新状态。
func (s *Service) ExecuteCompensation(cpID, actionType, _ string) (*domain.CompensationPoint, *domain.Campaign, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var cp *domain.CompensationPoint
	for i := range s.comps {
		if s.comps[i].ID == cpID {
			cp = &s.comps[i]
			break
		}
	}
	if cp == nil {
		return nil, nil, "", fmt.Errorf("%w: 补偿点 %s", ErrNotFound, cpID)
	}
	if cp.Status == domain.CompResolved {
		snap := cloneViaJSON(*cp)
		return &snap, nil, "", fmt.Errorf("%w: %s", ErrCompResolved, cp.ID)
	}
	c, err := s.findCampaignLocked(cp.CampaignID)
	if err != nil {
		return nil, nil, "", err
	}
	t, err := FindTask(c, cp.TaskID)
	if err != nil {
		return nil, nil, "", err
	}
	actionIdx := -1
	for i := range cp.Actions {
		if cp.Actions[i].Type == actionType {
			actionIdx = i
			break
		}
	}
	if actionIdx < 0 {
		return nil, nil, "", fmt.Errorf("%w: 未知补偿动作 %s", ErrInvalidInput, actionType)
	}
	now := s.now()
	actionMsg := ""

	switch actionType {
	case domain.ActionRetry:
		if sendErr := s.runSendLocked(c, t, ""); sendErr != nil {
			cp.Actions[actionIdx].Status = "failed"
			cp.Actions[actionIdx].Detail = "重试仍失败：" + sendErr.Error()
			cp.UpdatedAt = now
			_ = s.persistLocked()
			cpSnap := cloneViaJSON(*cp)
			cSnap := cloneViaJSON(c)
			return &cpSnap, cSnap, sendErr.Error(), nil
		}
	case domain.ActionReroute:
		ch, _ := mock.ChannelByID(t.Channel)
		backup := ch.Backup
		if _, ok := mock.ChannelByID(backup); !ok {
			return nil, nil, "", fmt.Errorf("%w: 渠道 %s 未配置备用渠道", ErrInvalidInput, t.Channel)
		}
		if sendErr := s.runSendLocked(c, t, backup); sendErr != nil {
			cp.Actions[actionIdx].Status = "failed"
			cp.Actions[actionIdx].Detail = "备用渠道发送失败：" + sendErr.Error()
			cp.UpdatedAt = now
			_ = s.persistLocked()
			cpSnap := cloneViaJSON(*cp)
			cSnap := cloneViaJSON(c)
			return &cpSnap, cSnap, sendErr.Error(), nil
		}
	case domain.ActionCompensate:
		receipt, err := s.gw.Compensate("coupon", t.Channel, "受 "+t.ChannelName+" 发送失败影响的用户")
		if err != nil {
			return nil, nil, "", err
		}
		execAt := now
		cp.Actions[actionIdx].Status = "executed"
		cp.Actions[actionIdx].ExecutedAt = &execAt
		cp.Actions[actionIdx].Detail = receipt.Detail
		cp.Actions[actionIdx].Result = map[string]any{
			"compensationId": receipt.CompensationID,
			"type":           receipt.Type,
		}
		cp.Status = domain.CompResolved
		cp.UpdatedAt = now
		if t.Result == nil {
			t.Result = map[string]any{}
		}
		t.Result["compensation"] = map[string]any{
			"id":     receipt.CompensationID,
			"detail": receipt.Detail,
		}
		c.UpdatedAt = now
	default:
		return nil, nil, "", fmt.Errorf("%w: 不支持的补偿动作 %s", ErrInvalidInput, actionType)
	}

	if err := s.persistLocked(); err != nil {
		return nil, nil, "", err
	}
	cpSnap := cloneViaJSON(*cp)
	cSnap := cloneViaJSON(c)
	return &cpSnap, cSnap, actionMsg, nil
}

// runSendLocked 执行一次渠道发送并记录完整尝试痕迹；失败时生成补偿点。
func (s *Service) runSendLocked(c *domain.Campaign, t *domain.Task, overrideChannel string) error {
	channelID := t.Channel
	if overrideChannel != "" {
		channelID = overrideChannel
	}
	ch, _ := mock.ChannelByID(channelID)
	t.Attempts++
	attempt := t.Attempts

	res, sendErr := s.gw.Send(mock.SendRequest{
		CampaignID: c.ID,
		TaskID:     t.ID,
		Channel:    channelID,
		Content:    suggestionCopy(t),
	})
	now := s.now()
	hop := domain.RouteHop{
		Channel: channelID, ChannelName: ch.Name,
		Attempt: attempt, At: now,
	}
	if sendErr != nil {
		hop.OK = false
		hop.Error = sendErr.Error()
		t.RouteHistory = append(t.RouteHistory, hop)
		t.Status = domain.StatusFailed
		t.LastError = sendErr.Error()
		t.UpdatedAt = now
		s.ensureCompensationPointLocked(c, t, sendErr.Error())
		return sendErr
	}

	hop.OK = true
	hop.MessageID = res.MessageID
	t.RouteHistory = append(t.RouteHistory, hop)
	t.Status = domain.StatusDone
	t.LastError = ""
	t.CompletedAt = &now
	t.Result = map[string]any{
		"messageId":        res.MessageID,
		"channel":          res.Channel,
		"channelName":      res.ChannelName,
		"sentAt":           res.SentAt.Format("2006-01-02 15:04:05"),
		"deliveredEst":     res.DeliveredEst,
		"gatewayLatencyMs": res.GatewayLatencyMs,
	}
	if overrideChannel != "" {
		t.Result["reroutedFrom"] = t.Channel
		t.Result["reroutedFromName"] = t.ChannelName
		t.Result["reroutedTo"] = channelID
		t.Result["reroutedToName"] = ch.Name
	}
	t.UpdatedAt = now
	s.resolveCompensationAfterSendLocked(t, channelID, res.MessageID, now)
	s.refreshCampaignStatusLocked(c)
	return nil
}

func (s *Service) ensureCompensationPointLocked(c *domain.Campaign, t *domain.Task, reason string) {
	for i := range s.comps {
		if s.comps[i].TaskID == t.ID && s.comps[i].Status == domain.CompPending {
			return
		}
	}
	ch, _ := mock.ChannelByID(t.Channel)
	rerouteLabel := "切换备用渠道并发送"
	if backup, ok := mock.ChannelByID(ch.Backup); ok {
		rerouteLabel = "切换备用渠道（" + backup.Name + "）并发送"
	}
	now := s.now()
	s.comps = append(s.comps, domain.CompensationPoint{
		ID:          mock.NewID("cp"),
		CampaignID:  c.ID,
		TaskID:      t.ID,
		TaskTitle:   t.Title,
		Channel:     t.Channel,
		ChannelName: t.ChannelName,
		Stage:       "channel_send",
		Trigger:     "external_channel_failed",
		Reason:      reason,
		Status:      domain.CompPending,
		CreatedAt:   now,
		UpdatedAt:   now,
		Actions: []domain.CompAction{
			{Type: domain.ActionRetry, Label: "重试原渠道（" + ch.Name + "）", Status: "available"},
			{Type: domain.ActionReroute, Label: rerouteLabel, Status: "available"},
			{Type: domain.ActionCompensate, Label: "执行补偿：发放补偿券 / 致歉通知", Status: "available"},
		},
	})
}

// resolveCompensationAfterSendLocked 发送成功后闭环对应补偿点，并标记命中的动作。
func (s *Service) resolveCompensationAfterSendLocked(t *domain.Task, usedChannel, messageID string, now time.Time) {
	for i := range s.comps {
		cp := &s.comps[i]
		if cp.TaskID != t.ID || cp.Status != domain.CompPending {
			continue
		}
		actionType := domain.ActionRetry
		if usedChannel != t.Channel {
			actionType = domain.ActionReroute
		}
		for j := range cp.Actions {
			if cp.Actions[j].Type == actionType {
				cp.Actions[j].Status = "executed"
				execAt := now
				cp.Actions[j].ExecutedAt = &execAt
				cp.Actions[j].Detail = "发送成功，回执 " + messageID
				cp.Actions[j].Result = map[string]any{"messageId": messageID}
				break
			}
		}
		cp.Status = domain.CompResolved
		cp.UpdatedAt = now
	}
}

func (s *Service) refreshCampaignStatusLocked(c *domain.Campaign) {
	for _, t := range c.Tasks {
		if t.Status != domain.StatusDone {
			return
		}
	}
	c.Status = "completed"
}

func suggestionTitle(t *domain.Task) string {
	if t.Suggestion != nil && t.Suggestion.Title != "" {
		return t.Suggestion.Title
	}
	return t.Title
}

func suggestionCopy(t *domain.Task) string {
	if t.Suggestion != nil && t.Suggestion.Copy != "" {
		return t.Suggestion.Copy
	}
	return t.Title
}
