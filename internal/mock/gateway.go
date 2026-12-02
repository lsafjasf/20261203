package mock

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"
)

// ChannelError 模拟外部渠道返回的可重试错误。
type ChannelError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
}

func (e *ChannelError) Error() string { return fmt.Sprintf("[%s] %s", e.Code, e.Message) }

// SendRequest 一次渠道发送请求。
type SendRequest struct {
	CampaignID string
	TaskID     string
	Channel    string
	Content    string
}

// SendResult 渠道发送成功回执。
type SendResult struct {
	MessageID        string    `json:"messageId"`
	Channel          string    `json:"channel"`
	ChannelName      string    `json:"channelName"`
	SentAt           time.Time `json:"sentAt"`
	DeliveredEst     int       `json:"deliveredEst"`
	GatewayLatencyMs int       `json:"gatewayLatencyMs"`
}

// CompensationReceipt 补偿动作回执。
type CompensationReceipt struct {
	CompensationID string         `json:"compensationId"`
	Type           string         `json:"type"`
	Target         string         `json:"target"`
	Detail         string         `json:"detail"`
	IssuedAt       time.Time      `json:"issuedAt"`
	Extra          map[string]any `json:"extra,omitempty"`
}

// Gateway 是本地 mock 的外部渠道网关。
// 故障注入为一次性：SetFault(channel, true) 后，该渠道下一次 Send 必失败并自动清除。
type Gateway struct {
	mu       sync.Mutex
	failNext map[string]bool
	counter  uint64
}

// NewGateway 创建网关。
func NewGateway() *Gateway {
	return &Gateway{failNext: map[string]bool{}}
}

// SetFault 开启 / 关闭故障注入。channel 为空或 "*" 表示所有渠道。
func (g *Gateway) SetFault(channel string, on bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	key := normalizeFaultKey(channel)
	if on {
		g.failNext[key] = true
	} else {
		delete(g.failNext, key)
	}
}

// FaultState 返回当前待触发的故障注入状态（副本）。
func (g *Gateway) FaultState() map[string]bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make(map[string]bool, len(g.failNext))
	for k, v := range g.failNext {
		out[k] = v
	}
	return out
}

// Send 模拟调用外部渠道。
func (g *Gateway) Send(req SendRequest) (*SendResult, error) {
	start := time.Now()
	// 模拟网络耗时，让执行过程可感知（测试中累计耗时仍很小）。
	time.Sleep(120 * time.Millisecond)

	g.mu.Lock()
	hit := g.failNext[req.Channel] || g.failNext["*"]
	if hit {
		delete(g.failNext, req.Channel)
		delete(g.failNext, "*")
	}
	g.counter++
	seq := g.counter
	g.mu.Unlock()

	ch, ok := ChannelByID(req.Channel)
	if !ok {
		return nil, &ChannelError{Code: "UNKNOWN_CHANNEL", Message: "未知渠道: " + req.Channel, Retryable: false}
	}
	if hit {
		return nil, &ChannelError{
			Code:      "CHANNEL_503",
			Message:   fmt.Sprintf("%s 网关暂时不可用（mock 故障注入）：上游返回 503，发送未受理，已完成的素材与审批步骤保留", ch.Name),
			Retryable: true,
		}
	}

	return &SendResult{
		MessageID:        fmt.Sprintf("MSG-%s-%06d", randHex(4), seq),
		Channel:          ch.ID,
		ChannelName:      ch.Name,
		SentAt:           time.Now(),
		DeliveredEst:     1000 + int(seq%9000),
		GatewayLatencyMs: int(time.Since(start).Milliseconds()),
	}, nil
}

// Compensate 模拟执行补偿交易（发放补偿券 / 发送致歉通知）。
func (g *Gateway) Compensate(kind, channel, target string) (*CompensationReceipt, error) {
	if kind == "" {
		kind = "coupon"
	}
	detail := map[string]string{
		"coupon": "已向受影响用户发放 5 元无门槛补偿券（mock）",
		"notice": "已通过站内信发送致歉与说明通知（mock）",
		"refund": "已为受影响订单发起差额退款（mock）",
	}[kind]
	if detail == "" {
		return nil, errors.New("未知补偿类型: " + kind)
	}
	chName := channel
	if ch, ok := ChannelByID(channel); ok {
		chName = ch.Name
	}
	return &CompensationReceipt{
		CompensationID: "CMP-" + randHex(6),
		Type:           kind,
		Target:         target,
		Detail:         detail + "；来源渠道：" + chName,
		IssuedAt:       time.Now(),
		Extra:          map[string]any{"channel": channel, "mock": true},
	}, nil
}

func normalizeFaultKey(channel string) string {
	if channel == "" {
		return "*"
	}
	return channel
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// NewID 生成带前缀的随机 ID。
func NewID(prefix string) string {
	return prefix + "_" + randHex(6)
}
