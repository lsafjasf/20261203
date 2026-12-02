package main

import "fmt"

// ValidateExperiment 校验随机化、样本量与指标口径变化。
func ValidateExperiment(exp *Experiment) ValidationReport {
	rep := ValidationReport{Randomized: exp.Randomized, SampleSufficient: true}

	if !exp.Randomized {
		rep.RandomizationIssue = "实验未随机化分流，结论存在选择偏差风险"
	}

	for _, g := range exp.Groups {
		if g.SampleSize < exp.MinSampleSize {
			rep.SampleSufficient = false
			rep.SampleIssues = append(rep.SampleIssues,
				fmt.Sprintf("组「%s」样本量 %d 低于最低要求 %d", g.Name, g.SampleSize, exp.MinSampleSize))
		}
	}

	for _, m := range exp.Metrics {
		if want, ok := exp.MetricDefinition[m.MetricID]; ok && want != m.DefinitionVersion {
			rep.DefinitionChanges = append(rep.DefinitionChanges,
				fmt.Sprintf("指标「%s」口径由 %s 变更为 %s，前后数据不可直接比较",
					m.MetricName, want, m.DefinitionVersion))
		}
	}
	return rep
}
