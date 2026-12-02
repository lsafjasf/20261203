package service

import (
	"encoding/json"
	"sort"
	"time"

	"prapproval/internal/domain"
	"prapproval/internal/mock"
	"prapproval/internal/store"
)

// Service 承载采购申请的全部业务用例，所有写操作经 store.Update 串行化。
type Service struct {
	store *store.Store
	now   func() time.Time
}

func New(st *store.Store) *Service {
	return &Service{store: st, now: time.Now}
}

// SetClock 替换时钟，仅供测试使用。
func (s *Service) SetClock(f func() time.Time) { s.now = f }

func (s *Service) timestamp() string {
	return s.now().UTC().Format(time.RFC3339)
}

// Bootstrap 返回前端初始化所需的预算（含占用）、目录与名册。
func (s *Service) Bootstrap() (*Bootstrap, error) {
	out := &Bootstrap{}
	err := s.store.View(func(d *store.Data) error {
		out.Catalog = cloneSlice(d.Catalog)
		out.Roster = cloneRoster(d.Roster)
		for _, bv := range d.BudgetVersions {
			occupied := occupiedForVersion(d, bv.ID)
			out.Budgets = append(out.Budgets, BudgetView{
				BudgetVersion:  cloneValue(bv),
				OccupiedCents:  occupied,
				AvailableCents: bv.TotalCents - occupied,
			})
		}
		sort.Slice(out.Budgets, func(i, j int) bool {
			if out.Budgets[i].BudgetID != out.Budgets[j].BudgetID {
				return out.Budgets[i].BudgetID < out.Budgets[j].BudgetID
			}
			return out.Budgets[i].Version > out.Budgets[j].Version
		})
		return nil
	})
	return out, err
}

// ListRequisitions 返回按提交时间倒序的申请单副本。
func (s *Service) ListRequisitions() ([]domain.Requisition, error) {
	var out []domain.Requisition
	err := s.store.View(func(d *store.Data) error {
		for _, r := range d.Requisitions {
			out = append(out, *cloneValue(r))
		}
		sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
		return nil
	})
	return out, err
}

// GetDetail 返回申请单、全部不可变意见与预留记录副本。
func (s *Service) GetDetail(id string) (*Detail, error) {
	var detail *Detail
	err := s.store.View(func(d *store.Data) error {
		req := findRequisition(d, id)
		if req == nil {
			return notFoundError("requisition_not_found", "采购申请 %s 不存在", id)
		}
		detail = &Detail{
			Requisition:  cloneValue(req),
			Opinions:     []domain.Opinion{},
			Reservations: []domain.Reservation{},
		}
		for _, op := range d.Opinions {
			if op.RequisitionID == id {
				detail.Opinions = append(detail.Opinions, cloneValue(op))
			}
		}
		for _, rs := range d.Reservations {
			if rs.RequisitionID == id {
				detail.Reservations = append(detail.Reservations, cloneValue(rs))
			}
		}
		sort.Slice(detail.Opinions, func(i, j int) bool {
			if detail.Opinions[i].Revision != detail.Opinions[j].Revision {
				return detail.Opinions[i].Revision < detail.Opinions[j].Revision
			}
			return detail.Opinions[i].Seq < detail.Opinions[j].Seq
		})
		return nil
	})
	return detail, err
}

// ListEvents 返回审计事件（倒序）。
func (s *Service) ListEvents(limit int) ([]domain.Event, error) {
	var out []domain.Event
	err := s.store.View(func(d *store.Data) error {
		out = cloneSlice(d.Events)
		sort.Slice(out, func(i, j int) bool { return out[i].At > out[j].At })
		if limit > 0 && len(out) > limit {
			out = out[:limit]
		}
		return nil
	})
	return out, err
}

// PreviewRisk 用目录当前价与 mock 参考价预览风险。
func (s *Service) PreviewRisk(items []ItemInput) (*RiskPreview, error) {
	preview := &RiskPreview{Flags: []domain.RiskFlag{}}
	err := s.store.View(func(d *store.Data) error {
		catalogBySKU := catalogMap(d)
		lines, total, err := buildSnapshotLines(items, catalogBySKU)
		if err != nil {
			return err
		}
		flags, top := mock.EvaluateRisks(lines, catalogBySKU)
		preview.Flags = flags
		preview.TotalCents = total
		preview.TopLevel = top
		return nil
	})
	return preview, err
}

// PathCandidates 依据目录行计算 mock 路径候选。
func (s *Service) PathCandidates(items []ItemInput) ([]mock.Candidate, mock.PathInput, error) {
	var candidates []mock.Candidate
	var input mock.PathInput
	err := s.store.View(func(d *store.Data) error {
		catalogBySKU := catalogMap(d)
		lines, total, err := buildSnapshotLines(items, catalogBySKU)
		if err != nil {
			return err
		}
		_, top := mock.EvaluateRisks(lines, catalogBySKU)
		categories := make([]string, 0, len(lines))
		for _, line := range lines {
			categories = append(categories, line.Category)
		}
		input = mock.PathInput{TotalCents: total, Categories: categories, HighRisk: top != domain.RiskLow}
		candidates = mock.PlanPath(input, d.Roster.Roles)
		return nil
	})
	return candidates, input, err
}

func findRequisition(d *store.Data, id string) *domain.Requisition {
	for _, r := range d.Requisitions {
		if r.ID == id {
			return r
		}
	}
	return nil
}

func findBudgetVersion(d *store.Data, id string) *domain.BudgetVersion {
	for i := range d.BudgetVersions {
		if d.BudgetVersions[i].ID == id {
			return &d.BudgetVersions[i]
		}
	}
	return nil
}

func activeBudgetVersion(d *store.Data, budgetID string) *domain.BudgetVersion {
	var latest *domain.BudgetVersion
	for i := range d.BudgetVersions {
		bv := &d.BudgetVersions[i]
		if bv.BudgetID != budgetID {
			continue
		}
		if bv.Active || latest == nil || bv.Version > latest.Version {
			latest = bv
		}
	}
	return latest
}

func catalogMap(d *store.Data) map[string]domain.CatalogItem {
	m := make(map[string]domain.CatalogItem, len(d.Catalog))
	for _, item := range d.Catalog {
		m[item.SKU] = item
	}
	return m
}

func personByID(d *store.Data, id string) *domain.Person {
	for i := range d.Roster.People {
		if d.Roster.People[i].ID == id {
			return &d.Roster.People[i]
		}
	}
	return nil
}

func roleLabel(d *store.Data, role string) string {
	for _, r := range d.Roster.Roles {
		if r.Role == role {
			return r.Label
		}
	}
	return role
}

// occupiedForVersion 汇总某预算版本下仍占用额度的预留：
// 审批中 held 与审批通过 committed 均占用预算，released 不再占用。
func occupiedForVersion(d *store.Data, versionID string) domain.Cents {
	var sum domain.Cents
	for _, rs := range d.Reservations {
		if rs.BudgetVersionID == versionID &&
			(rs.Status == domain.ReservationHeld || rs.Status == domain.ReservationCommitted) {
			sum += rs.AmountCents
		}
	}
	return sum
}

func activePath(req *domain.Requisition) *domain.PathRevision {
	for i := range req.Paths {
		if req.Paths[i].Revision == req.ActiveRevision {
			return &req.Paths[i]
		}
	}
	return nil
}

// buildSnapshotLines 以目录当前价为权威价格构造快照行并汇总金额。
func buildSnapshotLines(items []ItemInput, catalogBySKU map[string]domain.CatalogItem) ([]domain.LineItem, domain.Cents, error) {
	if len(items) == 0 {
		return nil, 0, validationError("申请至少包含一个物品行")
	}
	lines := make([]domain.LineItem, 0, len(items))
	var total domain.Cents
	seen := map[string]int{}
	for idx, in := range items {
		if in.Quantity <= 0 {
			return nil, 0, validationError("第 %d 行数量必须为正整数", idx+1)
		}
		catalog, ok := catalogBySKU[in.SKU]
		if !ok || !catalog.Active {
			return nil, 0, validationError("目录物品 %q 不存在或已下架", in.SKU)
		}
		if seen[in.SKU] != 0 {
			return nil, 0, validationError("物品 %s 出现重复行，请合并数量", in.SKU)
		}
		seen[in.SKU] = 1
		lineTotal := catalog.PriceCents * domain.Cents(in.Quantity)
		total += lineTotal
		lines = append(lines, domain.LineItem{
			SKU: catalog.SKU, Name: catalog.Name, Category: catalog.Category, Unit: catalog.Unit,
			Quantity: in.Quantity, UnitPriceCents: catalog.PriceCents, LineTotalCents: lineTotal,
		})
	}
	return lines, total, nil
}

// resolveSteps 把 mock 角色环节按当前审批名册解析为具体审批人。
func resolveSteps(d *store.Data, specs []mock.StepSpec) ([]domain.PathStep, error) {
	steps := make([]domain.PathStep, 0, len(specs))
	for _, spec := range specs {
		approverID := d.Roster.Assignments[spec.Role]
		if approverID == "" {
			return nil, validationError("审批角色 %q（%s）尚未配置审批人，无法生成路径", spec.Role, spec.RoleLabel)
		}
		person := personByID(d, approverID)
		if person == nil || person.Kind != "approver" {
			return nil, validationError("角色 %q 配置的审批人 %q 不存在", spec.Role, approverID)
		}
		steps = append(steps, domain.PathStep{
			Seq: spec.Seq, Role: spec.Role, RoleLabel: spec.RoleLabel,
			ApproverID: person.ID, ApproverName: person.Name, Status: domain.StepPending,
		})
	}
	return steps, nil
}

func addEvent(d *store.Data, at time.Time, typ, reqID, message string) {
	d.Events = append(d.Events, domain.Event{
		ID: d.NextID("EVT", at), At: at.UTC().Format(time.RFC3339), Type: typ, RequisitionID: reqID, Message: message,
	})
}

func cloneValue[T any](v T) T {
	raw, _ := json.Marshal(v)
	var out T
	_ = json.Unmarshal(raw, &out)
	return out
}

func cloneSlice[T any](in []T) []T {
	if in == nil {
		return nil
	}
	out := make([]T, len(in))
	for i := range in {
		out[i] = cloneValue(in[i])
	}
	return out
}

func cloneRoster(r domain.RosterFile) domain.RosterFile {
	out := cloneValue(r)
	if out.Assignments == nil {
		out.Assignments = map[string]string{}
	}
	return out
}
