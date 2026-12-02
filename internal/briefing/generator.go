package briefing

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"briefing/internal/models"
	"briefing/internal/store"
)

// Service owns the mock catalog and turns selections into briefing sections
// while keeping metric/conclusion/decision dependencies traceable.
type Service struct {
	store       *store.Store
	metrics     map[string]models.MetricCard
	conclusions map[string]models.AnalysisConclusion
	risks       []models.Risk
	decisions   map[string]models.DecisionItem
}

func NewService(st *store.Store) *Service {
	metrics, conclusions, risks, decisions := models.MockCatalog()
	svc := &Service{store: st, risks: risks}
	svc.metrics = make(map[string]models.MetricCard, len(metrics))
	for _, m := range metrics {
		svc.metrics[m.ID] = m
	}
	svc.conclusions = make(map[string]models.AnalysisConclusion, len(conclusions))
	for _, c := range conclusions {
		svc.conclusions[c.ID] = c
	}
	svc.decisions = make(map[string]models.DecisionItem, len(decisions))
	for _, d := range decisions {
		svc.decisions[d.ID] = d
	}
	return svc
}

// Catalog returns the selectable mock data for the UI.
func (s *Service) Catalog() ([]models.MetricCard, []models.AnalysisConclusion, []models.Risk, []models.DecisionItem) {
	metrics := make([]models.MetricCard, 0, len(s.metrics))
	for _, m := range s.metrics {
		metrics = append(metrics, m)
	}
	sort.Slice(metrics, func(i, j int) bool { return metrics[i].ID < metrics[j].ID })
	conclusions := make([]models.AnalysisConclusion, 0, len(s.conclusions))
	for _, c := range s.conclusions {
		conclusions = append(conclusions, c)
	}
	sort.Slice(conclusions, func(i, j int) bool { return conclusions[i].ID < conclusions[j].ID })
	decisions := make([]models.DecisionItem, 0, len(s.decisions))
	for _, d := range s.decisions {
		decisions = append(decisions, d)
	}
	sort.Slice(decisions, func(i, j int) bool { return decisions[i].ID < decisions[j].ID })
	return metrics, conclusions, s.risks, decisions
}

// Generate builds a fresh briefing from the selected cards and conclusions.
// Risk and decision candidates are derived locally through the dependency
// graph (metrics -> conclusions -> risks/decisions).
func (s *Service) Generate(req models.GenerateRequest) (*models.Briefing, error) {
	selected := s.resolve(req)

	sections := []models.Section{
		s.goalSection(selected),
		s.resultSection(selected),
		s.riskSection(selected),
		s.ownerSection(selected),
		s.decisionSection(selected),
	}
	for i := range sections {
		sections[i].Order = i
	}

	b := &models.Briefing{
		ID:        "briefing-current",
		Title:     "管理层简报",
		UpdatedAt: time.Now().Format(time.RFC3339),
		Sections:  sections,
	}
	if err := s.store.Save(b); err != nil {
		return nil, err
	}
	s.markStale(b)
	return b, nil
}

type selection struct {
	metrics     []models.MetricCard
	conclusions []models.AnalysisConclusion
	risks       []models.Risk
	decisions   []models.DecisionItem
}

func (s *Service) resolve(req models.GenerateRequest) selection {
	var out selection
	metricSet := map[string]bool{}
	for _, id := range req.MetricIDs {
		if m, ok := s.metrics[id]; ok {
			out.metrics = append(out.metrics, m)
			metricSet[id] = true
		}
	}
	conclusionSet := map[string]bool{}
	for _, id := range req.ConclusionIDs {
		if c, ok := s.conclusions[id]; ok {
			out.conclusions = append(out.conclusions, c)
			conclusionSet[id] = true
			for _, mid := range c.MetricIDs {
				metricSet[mid] = true
			}
		}
	}
	// Pull in every metric referenced transitively so dependency links stay
	// complete even when only a conclusion was selected.
	out.metrics = out.metrics[:0]
	for id := range metricSet {
		if m, ok := s.metrics[id]; ok {
			out.metrics = append(out.metrics, m)
		}
	}
	sort.Slice(out.metrics, func(i, j int) bool { return out.metrics[i].ID < out.metrics[j].ID })
	sort.Slice(out.conclusions, func(i, j int) bool { return out.conclusions[i].ID < out.conclusions[j].ID })

	for _, r := range s.risks {
		if touches(r.MetricIDs, metricSet) || touches(r.ConclusionIDs, conclusionSet) {
			out.risks = append(out.risks, r)
		}
	}
	for _, d := range s.decisions {
		if touches(d.MetricIDs, metricSet) || touches(d.ConclusionIDs, conclusionSet) {
			out.decisions = append(out.decisions, d)
		}
	}
	sort.Slice(out.risks, func(i, j int) bool { return out.risks[i].ID < out.risks[j].ID })
	sort.Slice(out.decisions, func(i, j int) bool { return out.decisions[i].ID < out.decisions[j].ID })
	return out
}

func touches(ids []string, set map[string]bool) bool {
	for _, id := range ids {
		if set[id] {
			return true
		}
	}
	return false
}

func metricLinks(ms []models.MetricCard) []models.SourceLink {
	links := make([]models.SourceLink, 0, len(ms))
	for _, m := range ms {
		links = append(links, models.SourceLink{
			Kind: "metric", ID: m.ID, Title: m.Name, URL: m.URL, Version: m.Version,
		})
	}
	return links
}

func conclusionLinks(cs []models.AnalysisConclusion) []models.SourceLink {
	links := make([]models.SourceLink, 0, len(cs))
	for _, c := range cs {
		links = append(links, models.SourceLink{
			Kind: "conclusion", ID: c.ID, Title: c.Title, URL: c.URL, Version: c.Version,
		})
	}
	return links
}

func decisionLinks(ds []models.DecisionItem) []models.SourceLink {
	links := make([]models.SourceLink, 0, len(ds))
	for _, d := range ds {
		links = append(links, models.SourceLink{
			Kind: "decision", ID: d.ID, Title: d.Title, URL: d.URL, Version: d.Version,
		})
	}
	return links
}

func trendText(t string) string {
	switch t {
	case "up":
		return "上升"
	case "down":
		return "下降"
	case "flat":
		return "持平"
	default:
		return t
	}
}

func (s *Service) goalSection(sel selection) models.Section {
	var parts []string
	for _, m := range sel.metrics {
		parts = append(parts, fmt.Sprintf("%s达到 %.1f%s（目标 %.1f%s）", m.Name, m.Value, m.Unit, m.Target, m.Unit))
	}
	content := "下阶段目标："
	if len(parts) == 0 {
		content += "基于所选分析结论制定可量化的季度改进目标。"
	} else {
		content += strings.Join(parts, "；") + "。"
	}
	return models.Section{
		ID: "sec-goal", Type: models.SectionGoal, Title: "目标",
		Content: content, Sources: metricLinks(sel.metrics),
	}
}

func (s *Service) resultSection(sel selection) models.Section {
	var parts []string
	for _, m := range sel.metrics {
		gap := m.Value - m.Target
		parts = append(parts, fmt.Sprintf("%s %.1f%s，环比%s，与目标偏差 %.1f%s",
			m.Name, m.Value, m.Unit, trendText(m.Trend), gap, m.Unit))
	}
	for _, c := range sel.conclusions {
		parts = append(parts, c.Summary)
	}
	content := "关键结果："
	if len(parts) == 0 {
		content += "暂无可汇总的指标或结论数据。"
	} else {
		content += strings.Join(parts, "；") + "。"
	}
	return models.Section{
		ID: "sec-result", Type: models.SectionResult, Title: "结果",
		Content: content,
		Sources: append(metricLinks(sel.metrics), conclusionLinks(sel.conclusions)...),
	}
}

func (s *Service) riskSection(sel selection) models.Section {
	content := "风险提示："
	if len(sel.risks) == 0 {
		content += "当前选择未匹配到本地模拟风险项。"
	}
	links := append(metricLinks(sel.metrics), conclusionLinks(sel.conclusions)...)
	for i, r := range sel.risks {
		if i > 0 {
			content += "；"
		}
		level := map[string]string{"high": "高", "medium": "中", "low": "低"}[r.Level]
		content += fmt.Sprintf("【%s风险】%s——%s", level, r.Title, r.Description)
	}
	if len(sel.risks) > 0 {
		content += "。"
	}
	return models.Section{
		ID: "sec-risk", Type: models.SectionRisk, Title: "风险",
		Content: content, Sources: links,
	}
}

func (s *Service) ownerSection(sel selection) models.Section {
	owners := map[string]bool{}
	var ordered []string
	consider := func(owner string) {
		if owner != "" && !owners[owner] {
			owners[owner] = true
			ordered = append(ordered, owner)
		}
	}
	for _, m := range sel.metrics {
		consider(m.Owner)
	}
	for _, c := range sel.conclusions {
		consider(c.Owner)
	}
	for _, r := range sel.risks {
		consider(r.Owner)
	}
	content := "负责人分工："
	if len(ordered) == 0 {
		content += "尚未指定负责人。"
	} else {
		content += strings.Join(ordered, "、") + "分别牵头对应指标、结论与风险的跟进。"
	}
	return models.Section{
		ID: "sec-owner", Type: models.SectionOwner, Title: "负责人",
		Content: content,
		Sources: append(metricLinks(sel.metrics), conclusionLinks(sel.conclusions)...),
	}
}

func (s *Service) decisionSection(sel selection) models.Section {
	content := "待决策事项："
	if len(sel.decisions) == 0 {
		content += "当前选择未匹配到本地模拟决策候选。"
	}
	for i, d := range sel.decisions {
		if i > 0 {
			content += "；"
		}
		content += fmt.Sprintf("%s（%s，负责人：%s）", d.Title, d.Proposal, d.Owner)
	}
	if len(sel.decisions) > 0 {
		content += "。"
	}
	links := append(metricLinks(sel.metrics), conclusionLinks(sel.conclusions)...)
	links = append(links, decisionLinks(sel.decisions)...)
	return models.Section{
		ID: "sec-decision", Type: models.SectionDecision, Title: "待决策事项",
		Content: content, Sources: links,
	}
}
