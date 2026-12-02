package catalog

import "errors"

type Candidate struct {
	ChartType          string   `json:"chartType"`
	Name               string   `json:"name"`
	Goals              []string `json:"goals"`
	Aggregations       []string `json:"aggregations"`
	DimensionKinds     []string `json:"dimensionKinds"`
	MinSamples         int      `json:"minSamples"`
	MinGroups          int      `json:"minGroups"`
	MaxGroups          int      `json:"maxGroups"`
	MinNumericMeasures int      `json:"minNumericMeasures"`
	BaseScore          int      `json:"baseScore"`
	BestAggregations   []string `json:"bestAggregations"`
	Conditions         []string `json:"conditions"`
	Why                string   `json:"why"`
}

type Response struct {
	Source     string      `json:"source"`
	Candidates []Candidate `json:"candidates"`
	Note       string      `json:"note"`
}

type Mock struct {
	candidates []Candidate
}

func NewMock() *Mock {
	return &Mock{candidates: defaultCandidates()}
}

func (m *Mock) List() []Candidate {
	out := make([]Candidate, len(m.candidates))
	copy(out, m.candidates)
	return out
}

func (m *Mock) Response() Response {
	return Response{
		Source:     "local-mock-catalog/v1",
		Candidates: m.List(),
		Note:       "候选图型与适用条件由本地 mock 目录返回，不调用外部推荐服务。",
	}
}

func (m *Mock) ByType(chartType string) (Candidate, error) {
	for _, c := range m.candidates {
		if c.ChartType == chartType {
			return c, nil
		}
	}
	return Candidate{}, errors.New("unknown chart type")
}

func defaultCandidates() []Candidate {
	return []Candidate{
		{
			ChartType: "line", Name: "趋势折线图",
			Goals: []string{"trend"}, Aggregations: []string{"sum", "avg", "count"},
			DimensionKinds: []string{"time"},
			MinSamples:     12, MinGroups: 3, MaxGroups: 60, MinNumericMeasures: 1,
			BaseScore: 88, BestAggregations: []string{"avg"},
			Conditions: []string{"时间维度，且当前层级形成连续时间序列", "样本至少 12 条", "时间分组 3–60 个", "聚合方式为 sum、avg 或 count"},
			Why:        "时间顺序展开指标，连续变化的趋势最容易读出拐点与节奏。",
		},
		{
			ChartType: "area", Name: "累计面积图",
			Goals: []string{"trend"}, Aggregations: []string{"sum", "avg"},
			DimensionKinds: []string{"time"},
			MinSamples:     20, MinGroups: 4, MaxGroups: 60, MinNumericMeasures: 1,
			BaseScore: 79, BestAggregations: []string{"sum"},
			Conditions: []string{"时间维度，连续时间段", "样本至少 20 条", "时间分组 4–60 个", "聚合方式为 sum 或 avg", "关注累计量级时优先"},
			Why:        "面积填充强化“累计/总量”感受，适合连续区间而非精确点位比较。",
		},
		{
			ChartType: "bar", Name: "分组柱状图",
			Goals: []string{"comparison"}, Aggregations: []string{"sum", "avg", "count", "max", "min"},
			DimensionKinds: []string{"categorical", "time"},
			MinSamples:     8, MinGroups: 2, MaxGroups: 24, MinNumericMeasures: 1,
			BaseScore: 89, BestAggregations: []string{"avg", "sum"},
			Conditions: []string{"类别型维度（时间维度也可离散比较）", "样本至少 8 条", "分组 2–24 个", "支持 sum、avg、count、max、min"},
			Why:        "离散类别并排比较，长度差异直观，且不依赖连续顺序。",
		},
		{
			ChartType: "stacked", Name: "构成堆叠柱图",
			Goals: []string{"composition"}, Aggregations: []string{"sum", "count"},
			DimensionKinds: []string{"categorical"},
			MinSamples:     15, MinGroups: 3, MaxGroups: 10, MinNumericMeasures: 1,
			BaseScore: 84, BestAggregations: []string{"sum"},
			Conditions: []string{"类别型维度", "样本至少 15 条", "主要分组 3–10 个", "聚合方式为 sum 或 count", "需要观察组内构成占比"},
			Why:        "同一柱体内拆分构成，能同时保留总量和内部结构。",
		},
		{
			ChartType: "pie", Name: "占比环形图",
			Goals: []string{"composition"}, Aggregations: []string{"sum", "count"},
			DimensionKinds: []string{"categorical"},
			MinSamples:     10, MinGroups: 2, MaxGroups: 6, MinNumericMeasures: 1,
			BaseScore: 86, BestAggregations: []string{"sum"},
			Conditions: []string{"类别型维度", "样本至少 10 条", "分组 2–6 个", "聚合方式为 sum 或 count", "类别间为同一整体下的部分"},
			Why:        "类别少时占比关系最直观；类别过多会牺牲可读性。",
		},
		{
			ChartType: "histogram", Name: "分布直方图",
			Goals: []string{"distribution"}, Aggregations: []string{"count"},
			DimensionKinds: []string{"time", "categorical", "any"},
			MinSamples:     30, MinGroups: 1, MaxGroups: 100, MinNumericMeasures: 1,
			BaseScore: 90, BestAggregations: []string{"count"},
			Conditions: []string{"数值型指标", "样本至少 30 条", "聚合方式为 count", "关注取值区间与集中程度"},
			Why:        "把连续数值分箱，集中区、长尾和极端值一眼可见。",
		},
		{
			ChartType: "scatter", Name: "散点关系图",
			Goals: []string{"relationship"}, Aggregations: []string{"avg", "sum"},
			DimensionKinds: []string{"categorical", "time"},
			MinSamples:     30, MinGroups: 5, MaxGroups: 40, MinNumericMeasures: 2,
			BaseScore: 88, BestAggregations: []string{"avg"},
			Conditions: []string{"至少两个数值型指标", "样本至少 30 条", "有效分组 5–40 个", "聚合方式为 avg 或 sum", "关注两个量之间的关系"},
			Why:        "两个数值轴同时展开，适合发现相关性与异常点。",
		},
		{
			ChartType: "table", Name: "明细对比表",
			Goals:          []string{"trend", "comparison", "composition", "distribution", "relationship"},
			Aggregations:   []string{"sum", "avg", "count", "max", "min"},
			DimensionKinds: []string{"time", "categorical", "any"},
			MinSamples:     10, MinGroups: 2, MaxGroups: 40, MinNumericMeasures: 1,
			BaseScore: 48, BestAggregations: []string{},
			Conditions: []string{"样本至少 10 条", "分组 2–40 个", "作为无法图形化时的核对视图"},
			Why:        "保留精确数值，适合核对与二次分析，但不提供图形趋势。",
		},
	}
}
