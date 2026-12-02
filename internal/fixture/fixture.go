// Package fixture builds deterministic, content-pinned manifests and local
// mock profiles used by the demo flow, the data generator and the tests.
package fixture

import (
	"fmt"

	"configregression/internal/manifest"
	"configregression/internal/mock"
)

// Scenario ids covered by the bundled demo data.
const (
	ScenarioSearch      = "search-quality"
	ScenarioAccuracy    = "answer-accuracy"
	ScenarioFluctuation = "ranking-fluctuation"
	ScenarioColdStart   = "cold-start"
	ScenarioThreshold   = "threshold-drift"
)

const (
	FullSampleCount = 240
	TinySampleCount = 40
)

// StandardThreshold is the v1 release gate shared by the demo scenarios.
func StandardThreshold() manifest.Threshold {
	return manifest.Threshold{
		MinSamples:     100,
		MaxDefectRate:  0.30,
		MaxDefectDelta: 0.05,
		SignificanceZ:  1.96,
		PassVersion:    1,
	}
}

// BuildSamples creates n deterministic, content-stable evaluation samples.
func BuildSamples(version string, n int) manifest.SampleSet {
	cases := make([]manifest.SampleCase, n)
	for index := range cases {
		cases[index] = manifest.SampleCase{
			ID:       fmt.Sprintf("%s-case-%03d", version, index+1),
			Input:    fmt.Sprintf("frozen input %d for %s", index+1, version),
			Expected: fmt.Sprintf("frozen expected output %d", index+1),
			Labels:   map[string]string{"cohort": "frozen"},
		}
	}
	return manifest.SampleSet{Version: version, Cases: cases}
}

func component(kind, version, body string) manifest.Component {
	return manifest.Component{
		Name:    kind,
		Version: version,
		Content: fmt.Sprintf("%s|%s|%s", kind, version, body),
	}
}

// Baseline builds the frozen baseline manifest for a scenario.
func Baseline(scenarioID string, sampleCount int) *manifest.Manifest {
	samples := BuildSamples("v1", sampleCount)
	return &manifest.Manifest{
		ScenarioID: scenarioID,
		Revision:   1,
		Prompt:     component("prompt", "p-1.0.0", "baseline prompt"),
		Model:      component("model", "m-2026-09", "baseline model weights"),
		Retrieval:  component("retrieval", "r-7.1.0", "baseline retrieval index"),
		Samples:    samples,
		Threshold:  StandardThreshold(),
	}
}

// Candidate applies scenario-specific component changes while keeping the
// same frozen sample set, mirroring a real candidate configuration.
func Candidate(base *manifest.Manifest, modelVersion, retrievalBody, promptBody string) *manifest.Manifest {
	candidate := *base
	candidate.Revision = base.Revision + 1
	candidate.Prompt = component("prompt", "p-1.1.0", promptBody)
	candidate.Model = component("model", modelVersion, "candidate model weights")
	candidate.Retrieval = component("retrieval", "r-7.2.0", retrievalBody)
	return &candidate
}

// Profiles returns the local mock profiles driving the demo outcomes.
func Profiles() []mock.Profile {
	return []mock.Profile{
		{
			ScenarioID:          ScenarioSearch,
			BaseDefectRate:      0.24,
			CandidateDefectRate: 0.08,
			NoiseSE:             0.04,
			FluctuationDrivers:  []string{"检索索引重排后长尾 query 命中率提升", "候选 prompt 收紧了输出约束"},
			RootCauseHints:      []string{"prompt 变更降低了发散回答比例", "新模型在长上下文上更稳定", "检索 r-7.2.0 召回更精准"},
		},
		{
			ScenarioID:          ScenarioAccuracy,
			BaseDefectRate:      0.08,
			CandidateDefectRate: 0.24,
			NoiseSE:             0.04,
			FluctuationDrivers:  []string{"新模型对歧义 query 的拒答率上升", "检索 top-k 截断导致证据缺失"},
			RootCauseHints:      []string{"prompt 新增的限制条款触发误拒答", "模型 m-2026-12 回归了指令遵循", "检索截断是次要因素"},
		},
		{
			ScenarioID:          ScenarioFluctuation,
			BaseDefectRate:      0.15,
			CandidateDefectRate: 0.15,
			NoiseSE:             0.05,
			LockDefectCount:     36,
			FluctuationDrivers:  []string{"日间流量分布漂移", "样本抽样随机性", "差异未达显著性水平"},
			RootCauseHints:      []string{"无显著组件效应", "无显著组件效应", "无显著组件效应"},
		},
		{
			ScenarioID:          ScenarioColdStart,
			BaseDefectRate:      0.10,
			CandidateDefectRate: 0.10,
			NoiseSE:             0.06,
			FluctuationDrivers:  []string{"冷启动场景样本积累不足"},
			RootCauseHints:      []string{"样本不足，无法归因", "样本不足，无法归因", "样本不足，无法归因"},
		},
		{
			ScenarioID:          ScenarioThreshold,
			BaseDefectRate:      0.12,
			CandidateDefectRate: 0.16,
			NoiseSE:             0.04,
			FluctuationDrivers:  []string{"阈值演练场景的受控波动"},
			RootCauseHints:      []string{"阈值演练", "阈值演练", "阈值演练"},
		},
	}
}

// DemoSets maps each scenario to its frozen sample count.
func DemoSets() map[string]int {
	return map[string]int{
		ScenarioSearch:      FullSampleCount,
		ScenarioAccuracy:    FullSampleCount,
		ScenarioFluctuation: FullSampleCount,
		ScenarioColdStart:   TinySampleCount,
		ScenarioThreshold:   FullSampleCount,
	}
}
