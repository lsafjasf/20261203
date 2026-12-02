package main

import "time"

// Rule 是一条促销规则，解释计算需要同时考虑叠加优先级、地域与生效期。
type Rule struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Priority  int       `json:"priority"` // 数值越小叠加优先级越高
	Regions   []string  `json:"regions"`
	Start     time.Time `json:"start"`
	End       time.Time `json:"end"`
	Discount  Discount  `json:"discount"`
	Active    bool      `json:"active"`
	Prev      *Snapshot `json:"prev,omitempty"` // 最近一次停用/生效期变化前的快照，用于撤销恢复
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Snapshot 记录规则被停用或生效期变化之前的状态。
type Snapshot struct {
	Active bool      `json:"active"`
	Start  time.Time `json:"start"`
	End    time.Time `json:"end"`
}

type Discount struct {
	Kind  string  `json:"kind"` // percent 或 fixed
	Value float64 `json:"value"`
}

// Explanation 是某条规则在某个地域下计算出的员工说明。
type Explanation struct {
	ID         string    `json:"id"`
	RuleID     string    `json:"ruleId"`
	Region     string    `json:"region"`
	Text       string    `json:"text"`
	Example    string    `json:"example"` // 本地 mock 生成的优惠示例
	Version    int       `json:"version"`
	Affected   bool      `json:"affected"`   // 规则停用或生效期变化时被标记
	ManualEdit bool      `json:"manualEdit"` // 员工人工修改后重算不得覆盖
	UpdatedAt  time.Time `json:"updatedAt"`
}

// HistoryEntry 记录说明的每一个历史版本。
type HistoryEntry struct {
	RuleID    string    `json:"ruleId"`
	Region    string    `json:"region"`
	Version   int       `json:"version"`
	Text      string    `json:"text"`
	Example   string    `json:"example"`
	Reason    string    `json:"reason"` // recompute / manual-edit / deactivate / period-change / revoke
	CreatedAt time.Time `json:"createdAt"`
}

// Exception 是促销例外，解释文案由本地 mock 生成。
type Exception struct {
	ID          string    `json:"id"`
	RuleID      string    `json:"ruleId"`
	Region      string    `json:"region"`
	Subject     string    `json:"subject"` // 例外对象，如类目或商品
	Explanation string    `json:"explanation"`
	CreatedAt   time.Time `json:"createdAt"`
}

// ConflictGroup 是一组地域与生效期重叠的冲突规则，需并列展示。
type ConflictGroup struct {
	Region       string    `json:"region"`
	RuleIDs      []string  `json:"ruleIds"`
	OverlapStart time.Time `json:"overlapStart"`
	OverlapEnd   time.Time `json:"overlapEnd"`
}
