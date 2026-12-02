package main

import (
	"fmt"
	"time"
)

func depKey(experimentID, metricID string) string {
	return experimentID + ":" + metricID
}

// buildConclusion 依据校验报告生成结论文本；样本不足时只能标低置信。
func buildConclusion(exp *Experiment, m MetricResult, rep ValidationReport, id string, version int) Conclusion {
	delta := 0.0
	if m.ControlValue != 0 {
		delta = (m.TreatmentValue - m.ControlValue) / m.ControlValue * 100
	}
	direction := "持平"
	switch {
	case delta > 0.05:
		direction = "提升"
	case delta < -0.05:
		direction = "下降"
	}
	confidence := "high"
	var warnings []string
	if !rep.SampleSufficient {
		confidence = "low" // 样本不足只能标低置信
		warnings = append(warnings, rep.SampleIssues...)
	}
	if !rep.Randomized {
		confidence = "low"
		warnings = append(warnings, rep.RandomizationIssue)
	}
	warnings = append(warnings, rep.DefinitionChanges...)
	signif := "统计显著"
	if m.PValue >= 0.05 {
		signif = "未达统计显著"
	}
	text := fmt.Sprintf("实验「%s」中，指标「%s」实验组为 %.4g%s，对照组为 %.4g%s，相对变化 %+.2f%%（%s，p=%.4g），整体呈%s趋势。",
		exp.Name, m.MetricName, m.TreatmentValue, m.Unit, m.ControlValue, m.Unit, delta, signif, m.PValue, direction)
	if confidence == "low" {
		text += " 当前证据不足，结论置信度低，仅供参考。"
	}
	return Conclusion{
		ID:           id,
		ExperimentID: exp.ID,
		MetricID:     m.MetricID,
		Text:         text,
		Confidence:   confidence,
		Warnings:     warnings,
		Evidence: []string{
			fmt.Sprintf("control=%.6g", m.ControlValue),
			fmt.Sprintf("treatment=%.6g", m.TreatmentValue),
			fmt.Sprintf("p_value=%.6g", m.PValue),
			"definition_version=" + m.DefinitionVersion,
		},
		DependsOn: []string{depKey(exp.ID, m.MetricID)},
		Version:   version,
		UpdatedAt: time.Now().UTC(),
	}
}

// backfill 数据回填：仅重算依赖变更指标且未被人工修改的结论；证据保持锁定。
func (s *Store) backfill(exp *Experiment, changedMetricIDs []string) (BackfillRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := map[string]bool{}
	for _, id := range changedMetricIDs {
		changed[id] = true
	}
	rec := BackfillRecord{
		ID:             fmt.Sprintf("bf-%d", time.Now().UnixNano()),
		ExperimentID:   exp.ID,
		ChangedMetrics: changedMetricIDs,
		CreatedAt:      time.Now().UTC(),
	}
	rep := ValidateExperiment(exp)
	for i := range s.Conclusions {
		c := &s.Conclusions[i]
		if c.ExperimentID != exp.ID || !changed[c.MetricID] {
			continue // 非依赖结论，不重算
		}
		rec.AffectedParagraphs = append(rec.AffectedParagraphs, c.ID)
		if c.ManuallyEdited {
			rec.SkippedLocked = append(rec.SkippedLocked, c.ID)
			continue // 人工修改锁定，跳过重算
		}
		var metric *MetricResult
		for j := range exp.Metrics {
			if exp.Metrics[j].MetricID == c.MetricID {
				metric = &exp.Metrics[j]
				break
			}
		}
		if metric == nil {
			continue
		}
		evidence := c.Evidence // 证据锁定，保留旧值
		fresh := buildConclusion(exp, *metric, rep, c.ID, c.Version+1)
		fresh.Evidence = evidence
		s.Conclusions[i] = fresh
		rec.Recomputed = append(rec.Recomputed, c.ID)
	}
	s.Backfills = append(s.Backfills, rec)
	if err := s.saveConclusions(); err != nil {
		return rec, err
	}
	if err := s.saveBackfills(); err != nil {
		return rec, err
	}
	return rec, nil
}
