package engine

import (
	"fmt"
	"strings"

	"campaignboard/internal/domain"
	"campaignboard/internal/mock"
)

// ApplyDelay 登记任务延期并把延期沿跨团队 DAG 传播，返回更新后的活动快照。
func (s *Service) ApplyDelay(campaignID string, req DelayRequest) (*domain.Campaign, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.findCampaignLocked(campaignID)
	if err != nil {
		return nil, err
	}
	t, err := FindTask(c, req.TaskID)
	if err != nil {
		return nil, err
	}
	if req.Days <= 0 || req.Days > 60 {
		return nil, fmt.Errorf("%w: 延期天数需在 1-60 之间", ErrInvalidInput)
	}
	if t.Status == domain.StatusDone {
		return nil, fmt.Errorf("%w: %s 已完成，不能登记延期", ErrState, t.Title)
	}
	source := req.Source
	if source != "channel" {
		source = "manual"
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = fmt.Sprintf("%s 负责人登记延期 %d 天", req.By, req.Days)
	}

	t.OwnDelayDays += req.Days
	delta := RecomputeShifts(c)
	ev := BuildDelayEventWithDelta(c, t, req.Days, source, reason, delta)
	if req.By != "" {
		// 事件本身不存操作人字段，原因中保留来源即可。
		_ = req.By
	}
	c.DelayEvents = append(c.DelayEvents, ev)
	c.UpdatedAt = s.now()
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneViaJSON(c), nil
}

// ApplyChannelDelay 渠道延期：定位该渠道的发送任务并按渠道延期传播。
func (s *Service) ApplyChannelDelay(campaignID, channelID string, days int, reason, by string) (*domain.Campaign, error) {
	ch, ok := mock.ChannelByID(channelID)
	if !ok {
		return nil, fmt.Errorf("%w: 未知渠道 %s", ErrInvalidInput, channelID)
	}
	if days <= 0 || days > 60 {
		return nil, fmt.Errorf("%w: 延期天数需在 1-60 之间", ErrInvalidInput)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.findCampaignLocked(campaignID)
	if err != nil {
		return nil, err
	}
	var sendTask *domain.Task
	for _, t := range c.Tasks {
		if t.Kind == domain.KindSend && t.Channel == channelID {
			sendTask = t
			break
		}
	}
	if sendTask == nil {
		return nil, fmt.Errorf("%w: 活动中没有 %s 的发送任务", ErrNotFound, ch.Name)
	}
	if strings.TrimSpace(reason) == "" {
		reason = fmt.Sprintf("渠道方通知排期延期 %d 天（本地 mock：%s）", days, ch.Name)
	}
	sendTask.OwnDelayDays += days
	delta := RecomputeShifts(c)
	ev := BuildDelayEventWithDelta(c, sendTask, days, "channel", reason, delta)
	c.DelayEvents = append(c.DelayEvents, ev)
	c.UpdatedAt = s.now()
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneViaJSON(c), nil
}
