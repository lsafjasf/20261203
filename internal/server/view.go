package server

import (
	"sort"

	"apidiff/internal/diff"
	"apidiff/internal/registry"
	"apidiff/mock"
)

type ImpactView struct {
	registry.Impact
	CallerName     string   `json:"callerName"`
	CallerTeam     string   `json:"callerTeam"`
	FalsePositive  bool     `json:"falsePositive"`
	ResidualRisk   string   `json:"residualRisk"`
	ReviewedBy     string   `json:"reviewedBy"`
	ReviewedNote   string   `json:"reviewedNote"`
	Lifecycle      string   `json:"lifecycle"`
	MigrationSteps []string `json:"migrationSteps"`
}

type ChangeView struct {
	registry.ChangeMeta
	Fingerprint    string             `json:"fingerprint"`
	Title          string             `json:"title"`
	Method         string             `json:"method"`
	Kind           string             `json:"kind"`
	Field          string             `json:"field"`
	Severity       string             `json:"severity"`
	Detail         string             `json:"detail"`
	Direction      diff.Direction     `json:"direction"`
	AffectedFields []string           `json:"affectedFields"`
	MigrationSteps []string           `json:"migrationSteps"`
	Lifecycle      string             `json:"lifecycle"`
	Judgment       *registry.Judgment `json:"judgment,omitempty"`
	OpenImpacts    int                `json:"openImpacts"`
}

type View struct {
	Revision      int64                   `json:"revision"`
	KnownVersions []string                `json:"knownVersions"`
	VersionStatus map[string]string       `json:"versionStatus"`
	Callers       []*registry.Caller      `json:"callers"`
	Impacts       []ImpactView            `json:"impacts"`
	Changes       []ChangeView            `json:"changes"`
	Summary       map[string]int          `json:"summary"`
	Upgrade       *registry.UpgradeResult `json:"upgrade,omitempty"`
}

// BuildView 组装原生影响页所需数据。迁移步骤与受影响字段来自 mock 提炼的
// 差异报告；人工判断从独立的 Judgment 区读取，扫描过程不会改写它。
func BuildView(reg *registry.Registry, interfaces []mock.Interface) View {
	stepsByFP := map[string][]string{}
	detailByFP := changeDetails(interfaces, stepsByFP)

	view := View{
		Revision:      reg.Revision,
		KnownVersions: versionList(interfaces),
		VersionStatus: map[string]string{},
		Summary:       map[string]int{},
	}
	for _, it := range interfaces {
		view.VersionStatus[it.Version] = it.Status
	}

	for _, c := range reg.Callers {
		view.Callers = append(view.Callers, c)
	}
	sort.Slice(view.Callers, func(i, j int) bool { return view.Callers[i].ID < view.Callers[j].ID })

	for _, imp := range reg.Impacts {
		iv := ImpactView{Impact: *imp, MigrationSteps: stepsByFP[imp.Fingerprint]}
		if caller := reg.Callers[imp.CallerID]; caller != nil {
			iv.CallerName, iv.CallerTeam = caller.Name, caller.Team
		}
		if jd, ok := reg.Judgments[imp.Fingerprint]; ok {
			iv.FalsePositive = jd.FalsePositive
			iv.ResidualRisk = jd.ResidualRisk
			iv.ReviewedBy = jd.ReviewedBy
			iv.ReviewedNote = jd.Note
		}
		if lc, ok := reg.ChangeLifecycle[imp.Fingerprint]; ok {
			iv.Lifecycle = lc.Lifecycle
		}
		view.Impacts = append(view.Impacts, iv)
		view.Summary["impacts_"+imp.Status]++
	}
	sort.Slice(view.Impacts, func(i, j int) bool {
		if view.Impacts[i].CallerID != view.Impacts[j].CallerID {
			return view.Impacts[i].CallerID < view.Impacts[j].CallerID
		}
		return view.Impacts[i].Fingerprint < view.Impacts[j].Fingerprint
	})

	openCount := map[string]int{}
	for _, imp := range reg.Impacts {
		if imp.Status == registry.StatusOpen {
			openCount[imp.Fingerprint]++
		}
	}
	for fp, meta := range reg.ChangeIndex {
		cv := ChangeView{
			ChangeMeta:     meta,
			Fingerprint:    fp,
			OpenImpacts:    openCount[fp],
			MigrationSteps: stepsByFP[fp],
		}
		if d, ok := detailByFP[fp]; ok {
			cv.Title, cv.Method, cv.Kind, cv.Field = d.Title, d.Method, string(d.Kind), d.Field
			cv.Severity, cv.Detail, cv.Direction = d.Severity, d.Detail, d.Direction
			cv.AffectedFields = d.AffectedFields
		}
		if lc, ok := reg.ChangeLifecycle[fp]; ok {
			cv.Lifecycle = lc.Lifecycle
		}
		if jd, ok := reg.Judgments[fp]; ok {
			cv.Judgment = jd
		}
		view.Changes = append(view.Changes, cv)
		view.Summary["changes"]++
		if cv.Lifecycle != "" {
			view.Summary["lifecycle_"+cv.Lifecycle]++
		}
	}
	sort.Slice(view.Changes, func(i, j int) bool {
		return view.Changes[i].ChangeID < view.Changes[j].ChangeID
	})
	view.Summary["callers"] = len(reg.Callers)
	view.Summary["manualJudgments"] = len(reg.Judgments)
	return view
}

type changeDetail struct {
	Title          string
	Method         string
	Kind           diff.ChangeKind
	Field          string
	Severity       string
	Detail         string
	Direction      diff.Direction
	AffectedFields []string
}

func changeDetails(interfaces []mock.Interface, stepsByFP map[string][]string) map[string]changeDetail {
	out := map[string]changeDetail{}
	for i := 0; i+1 < len(interfaces); i++ {
		rep := diff.Compare(interfaces[i], interfaces[i+1])
		for _, bc := range rep.Breaking {
			out[bc.Fingerprint] = changeDetail{
				Title: bc.Title, Method: bc.Method, Kind: bc.Kind, Field: bc.Field,
				Severity: bc.Severity, Detail: bc.Detail, Direction: bc.Direction,
				AffectedFields: bc.AffectedFields,
			}
			stepsByFP[bc.Fingerprint] = bc.MigrationSteps
		}
	}
	return out
}

func versionList(interfaces []mock.Interface) []string {
	out := make([]string, 0, len(interfaces))
	for _, it := range interfaces {
		out = append(out, it.Version)
	}
	return out
}
