// Package mocksvc 用本地内存 mock 提供交通/住宿/日程的可用性查询、
// 价格与时段变化能力。不依赖任何外部服务。
package mocksvc

import (
	"fmt"
	"sync"
	"time"

	"tripapp/internal/domain"
)

// Offer 是 mock 供应商返回的可预订报价。
type Offer struct {
	ID               string          `json:"id"`
	Kind             domain.ItemKind `json:"kind"`
	Title            string          `json:"title"`
	Currency         string          `json:"currency"`
	BasePrice        float64         `json:"basePrice"`
	Price            float64         `json:"price"`
	ValidityHours    int             `json:"validityHours"`
	CancellationRule domain.CancellationRule
	Slots            []domain.Slot `json:"slots"`
}

// Snapshot 返回报价的只读副本。
func (o Offer) Snapshot() Offer {
	cp := o
	cp.Slots = append([]domain.Slot(nil), o.Slots...)
	return cp
}

// MockService 是进程内 mock，带可控时钟，方便演示过期场景。
type MockService struct {
	mu     sync.RWMutex
	now    time.Time
	offers map[string]*Offer
}

// New 创建 mock 服务并注入确定性的初始报价。
func New(start time.Time) *MockService {
	m := &MockService{
		now:    start,
		offers: map[string]*Offer{},
	}
	m.seed()
	return m
}

func dayAt(base time.Time, day, hour, minute int) time.Time {
	y, m, d := base.Date()
	loc := base.Location()
	return time.Date(y, m, d+day, hour, minute, 0, 0, loc)
}

func (m *MockService) seed() {
	base := m.now
	mk := func(id string, kind domain.ItemKind, title string, price float64,
		validityHours int, rule domain.CancellationRule, slots []domain.Slot) {
		m.offers[id] = &Offer{
			ID:               id,
			Kind:             kind,
			Title:            title,
			Currency:         "CNY",
			BasePrice:        price,
			Price:            price,
			ValidityHours:    validityHours,
			CancellationRule: rule,
			Slots:            slots,
		}
	}

	trainRule := domain.CancellationRule{FreeBeforeHours: 48, FeeRate: 0.2, Description: "发车前48小时免费取消，否则收取20%手续费"}
	hotelRule := domain.CancellationRule{FreeBeforeHours: 24, FeeRate: 0.5, Description: "入住前24小时免费取消，否则收取首晚50%费用"}
	activityRule := domain.CancellationRule{FreeBeforeHours: 12, FeeRate: 1, Description: "开始前12小时免费取消，逾期不可取消"}

	mk("tr-train-01", domain.KindTransport, "高铁 G123 北京南→杭州东", 553, 24, trainRule, []domain.Slot{
		{ID: "tr-train-01-s1", Start: dayAt(base, 3, 8, 0), End: dayAt(base, 3, 13, 30), Available: true},
		{ID: "tr-train-01-s2", Start: dayAt(base, 3, 14, 0), End: dayAt(base, 3, 19, 40), Available: true},
	})
	mk("tr-flight-01", domain.KindTransport, "航班 CA1567 北京→杭州", 890, 12, trainRule, []domain.Slot{
		{ID: "tr-flight-01-s1", Start: dayAt(base, 4, 9, 15), End: dayAt(base, 4, 11, 25), Available: true},
		{ID: "tr-flight-01-s2", Start: dayAt(base, 4, 18, 0), End: dayAt(base, 4, 20, 10), Available: false},
	})
	mk("ld-hotel-01", domain.KindLodging, "杭州西湖湖滨酒店（大床/含早）", 680, 48, hotelRule, []domain.Slot{
		{ID: "ld-hotel-01-s1", Start: dayAt(base, 3, 15, 0), End: dayAt(base, 4, 12, 0), Available: true},
		{ID: "ld-hotel-01-s2", Start: dayAt(base, 4, 15, 0), End: dayAt(base, 6, 12, 0), Available: true},
	})
	mk("ac-boat-01", domain.KindActivity, "西湖游船门票", 120, 6, activityRule, []domain.Slot{
		{ID: "ac-boat-01-s1", Start: dayAt(base, 4, 16, 0), End: dayAt(base, 4, 17, 30), Available: true},
		{ID: "ac-boat-01-s2", Start: dayAt(base, 4, 19, 0), End: dayAt(base, 4, 20, 30), Available: true},
	})
	mk("ac-show-01", domain.KindActivity, "《最忆是杭州》演出票", 360, 6, activityRule, []domain.Slot{
		{ID: "ac-show-01-s1", Start: dayAt(base, 4, 21, 10), End: dayAt(base, 4, 22, 40), Available: true},
		{ID: "ac-show-01-s2", Start: dayAt(base, 5, 19, 30), End: dayAt(base, 5, 21, 0), Available: true},
	})
}

// Now 返回 mock 当前时间。
func (m *MockService) Now() time.Time {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.now
}

// AdvanceClock 推进 mock 时钟。
func (m *MockService) AdvanceClock(d time.Duration) time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.now = m.now.Add(d)
	return m.now
}

// Offers 返回全部报价快照。
func (m *MockService) Offers() []Offer {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Offer, 0, len(m.offers))
	for _, o := range m.offers {
		out = append(out, o.Snapshot())
	}
	return out
}

// Query 按 ID 查询报价（可用性查询）。
func (m *MockService) Query(offerID string) (Offer, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	o, ok := m.offers[offerID]
	if !ok {
		return Offer{}, false
	}
	return o.Snapshot(), true
}

// CheckSlot 查询某个时段当前是否可订。
func (m *MockService) CheckSlot(offerID, slotID string) (domain.Slot, bool) {
	o, ok := m.Query(offerID)
	if !ok {
		return domain.Slot{}, false
	}
	for _, s := range o.Slots {
		if s.ID == slotID {
			return s, true
		}
	}
	return domain.Slot{}, false
}

// ValidUntil 计算报价在当前 mock 时间下的有效期截止时间。
func (m *MockService) ValidUntil(offerID string) (time.Time, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	o, ok := m.offers[offerID]
	if !ok {
		return time.Time{}, false
	}
	return m.now.Add(time.Duration(o.ValidityHours) * time.Hour), true
}

// AdjustPrice 模拟价格变化，返回变化后的价格。
func (m *MockService) AdjustPrice(offerID string, delta float64) (float64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.offers[offerID]
	if !ok {
		return 0, fmt.Errorf("offer %s not found", offerID)
	}
	o.Price += delta
	if o.Price < 0 {
		o.Price = 0
	}
	return o.Price, nil
}

// SetAvailability 模拟可用性变化（售罄/放票）。
func (m *MockService) SetAvailability(offerID, slotID string, available bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.offers[offerID]
	if !ok {
		return fmt.Errorf("offer %s not found", offerID)
	}
	for i := range o.Slots {
		if o.Slots[i].ID == slotID {
			o.Slots[i].Available = available
			return nil
		}
	}
	return fmt.Errorf("slot %s not found", slotID)
}

// ShiftSlot 模拟时段变化，整体平移开始/结束时间。
func (m *MockService) ShiftSlot(offerID, slotID string, d time.Duration) (domain.Slot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.offers[offerID]
	if !ok {
		return domain.Slot{}, fmt.Errorf("offer %s not found", offerID)
	}
	for i := range o.Slots {
		if o.Slots[i].ID == slotID {
			o.Slots[i].Start = o.Slots[i].Start.Add(d)
			o.Slots[i].End = o.Slots[i].End.Add(d)
			return o.Slots[i], nil
		}
	}
	return domain.Slot{}, fmt.Errorf("slot %s not found", slotID)
}
