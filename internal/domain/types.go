package domain

import "time"

// ItemKind 区分交通、住宿、日程三类方案。
type ItemKind string

const (
	KindTransport ItemKind = "transport"
	KindLodging   ItemKind = "lodging"
	KindActivity  ItemKind = "activity"
)

// ItemStatus 表示方案项状态。已确认项即使过期也保留订单，仅打标记。
type ItemStatus string

const (
	StatusDraft     ItemStatus = "draft"
	StatusConfirmed ItemStatus = "confirmed"
	StatusExpired   ItemStatus = "expired"
)

// Slot 是 mock 提供的可预订时段。
type Slot struct {
	ID        string    `json:"id"`
	Start     time.Time `json:"start"`
	End       time.Time `json:"end"`
	Available bool      `json:"available"`
}

// CancellationRule 描述供应商的取消规则。
type CancellationRule struct {
	FreeBeforeHours int     `json:"freeBeforeHours"` // 距开始时间不少于该小时数可免费取消
	FeeRate         float64 `json:"feeRate"`         // 否则按价格比例收取取消费
	Description     string  `json:"description"`
}

// PlanItem 是行程方案中的一个可选项（交通/住宿/日程）。
type PlanItem struct {
	ID               string           `json:"id"`
	Kind             ItemKind         `json:"kind"`
	Title            string           `json:"title"`
	OfferID          string           `json:"offerId"`
	Slot             Slot             `json:"slot"`
	Price            float64          `json:"price"`
	Currency         string           `json:"currency"`
	ValidUntil       time.Time        `json:"validUntil"` // 报价有效期
	Status           ItemStatus       `json:"status"`
	OrderID          string           `json:"orderId,omitempty"`
	DependsOn        []string         `json:"dependsOn"`
	CancellationRule CancellationRule `json:"cancellationRule"`
	ExpiredReasons   []string         `json:"expiredReasons,omitempty"`
}

// Plan 是一次完整行程方案。
type Plan struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Destination string     `json:"destination"`
	Budget      float64    `json:"budget"`
	Currency    string     `json:"currency"`
	Items       []PlanItem `json:"items"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// TotalPrice 汇总方案当前价格。
func (p Plan) TotalPrice() float64 {
	total := 0.0
	for _, item := range p.Items {
		total += item.Price
	}
	return total
}

// Order 记录已确认的订单；过期订单仍保留。
type Order struct {
	ID               string           `json:"id"`
	PlanID           string           `json:"planId"`
	ItemID           string           `json:"itemId"`
	OfferID          string           `json:"offerId"`
	Title            string           `json:"title"`
	Kind             ItemKind         `json:"kind"`
	Price            float64          `json:"price"`
	Currency         string           `json:"currency"`
	Slot             Slot             `json:"slot"`
	ValidUntil       time.Time        `json:"validUntil"`
	CreatedAt        time.Time        `json:"createdAt"`
	Cancelled        bool             `json:"cancelled"`
	CancelFee        float64          `json:"cancelFee,omitempty"`
	CancelledAt      *time.Time       `json:"cancelledAt,omitempty"`
	Expired          bool             `json:"expired"`
	CancellationRule CancellationRule `json:"cancellationRule"`
}

// ExpiredEntry 是过期项快照，写入 expired.json 留痕。
type ExpiredEntry struct {
	ID         string    `json:"id"`
	PlanID     string    `json:"planId"`
	ItemID     string    `json:"itemId"`
	OfferID    string    `json:"offerId"`
	Title      string    `json:"title"`
	Kind       ItemKind  `json:"kind"`
	Reasons    []string  `json:"reasons"`
	RecordedAt time.Time `json:"recordedAt"`
	OrderKept  bool      `json:"orderKept"`
}

// Conflict 描述改期重算后发现的冲突。
type Conflict struct {
	ItemID  string `json:"itemId"`
	Reason  string `json:"reason"`
	Against string `json:"against,omitempty"`
}

// Violation 是预算/可用性/取消规则校验结果。
type Violation struct {
	ItemID   string `json:"itemId,omitempty"`
	Code     string `json:"code"`
	Severity string `json:"severity"` // error | warning
	Message  string `json:"message"`
}

// ValidationReport 聚合一次校验的全部结果。
type ValidationReport struct {
	TotalPrice float64     `json:"totalPrice"`
	Budget     float64     `json:"budget"`
	Currency   string      `json:"currency"`
	Violations []Violation `json:"violations"`
	Conflicts  []Conflict  `json:"conflicts"`
}

// HasError 判断是否存在阻断性错误。
func (r ValidationReport) HasError() bool {
	for _, v := range r.Violations {
		if v.Severity == "error" {
			return true
		}
	}
	return len(r.Conflicts) > 0
}
