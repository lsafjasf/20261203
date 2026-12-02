package ledger

import "sort"

// ManifestFilter 是清单页过滤条件。
type ManifestFilter struct {
	AppID    string
	Relation string
	Status   string
	Query    string
}

// ManifestRow 是清单页一行的完整视图（映射结论 + 许可证 + 说明 + 风险 + mock 异常建议）。
type ManifestRow struct {
	RowResult
	AppName        string           `json:"appName"`
	AppOwner       string           `json:"appOwner"`
	Distribution   string           `json:"distribution"`
	DepVersion     string           `json:"depVersion"`
	License        *License         `json:"license"`
	Note           *UsageNote       `json:"note,omitempty"`
	Risks          []HistoricalRisk `json:"risks"`
	Anomalies      []LicenseAnomaly `json:"anomalies"`
	Suggestions    []Suggestion     `json:"suggestions"`
	Snapshot       *LicenseSnapshot `json:"snapshot,omitempty"`
	UpgradeOptions []UpgradeOption  `json:"upgradeOptions"`
}

// Overview 是首页统计。
type Overview struct {
	Apps           int               `json:"apps"`
	Dependencies   int               `json:"dependencies"`
	Mappings       int               `json:"mappings"`
	DirectMappings int               `json:"directMappings"`
	TransitiveMap  int               `json:"transitiveMappings"`
	StatusCounts   StatusCounts      `json:"statusCounts"`
	AppStatus      map[string]string `json:"appStatus"`
	OpenRisks      int               `json:"openRisks"`
	TotalRisks     int               `json:"totalRisks"`
	AnomalyRules   int               `json:"anomalyRules"`
	ManualNotes    int               `json:"manualNotes"`
	ImportedNotes  int               `json:"importedNotes"`
	Events         int               `json:"events"`
	LastEventAt    string            `json:"lastEventAt,omitempty"`
	DataFiles      []string          `json:"dataFiles"`
}

// AppView 是应用列表项（应用 + 最近重算报告）。
type AppView struct {
	App    App        `json:"app"`
	Report *AppReport `json:"report"`
}

// Overview 汇总全局计数。
func (svc *Service) Overview() Overview {
	svc.store.mu.RLock()
	defer svc.store.mu.RUnlock()

	ov := Overview{
		Apps: len(svc.store.Apps), Dependencies: len(svc.store.Deps),
		Mappings: len(svc.store.Mappings), AnomalyRules: len(svc.mock.AnomalyCatalog()),
		AppStatus: map[string]string{}, DataFiles: svc.store.SnapshotFiles(),
	}
	for _, m := range svc.store.Mappings {
		if m.Relation == RelationDirect {
			ov.DirectMappings++
		} else {
			ov.TransitiveMap++
		}
	}
	for _, r := range svc.store.Reports {
		if r == nil {
			continue
		}
		ov.StatusCounts.Pass += r.Counts.Pass
		ov.StatusCounts.Unknown += r.Counts.Unknown
		ov.StatusCounts.Risk += r.Counts.Risk
		ov.StatusCounts.Direct += r.Counts.Direct
		ov.StatusCounts.Transitive += r.Counts.Transitive
		ov.AppStatus[r.AppID] = r.Status
	}
	for _, r := range svc.store.Risks {
		ov.TotalRisks++
		if r.Status == "open" {
			ov.OpenRisks++
		}
	}
	for _, n := range svc.store.Notes {
		if n.Source == NoteSourceManual {
			ov.ManualNotes++
		} else {
			ov.ImportedNotes++
		}
	}
	ov.Events = len(svc.store.Events)
	if len(svc.store.Events) > 0 {
		ov.LastEventAt = svc.store.Events[len(svc.store.Events)-1].At
	}
	return ov
}

// ListApps 返回全部应用及其报告，按 ID 排序。
func (svc *Service) ListApps() []AppView {
	svc.store.mu.RLock()
	defer svc.store.mu.RUnlock()
	ids := make([]string, 0, len(svc.store.Apps))
	for id := range svc.store.Apps {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]AppView, 0, len(ids))
	for _, id := range ids {
		out = append(out, AppView{App: *svc.store.Apps[id], Report: svc.store.Reports[id]})
	}
	return out
}

// ListManifest 按过滤条件返回清单行，按应用 ID、关系、依赖名稳定排序。
func (svc *Service) ListManifest(f ManifestFilter) []ManifestRow {
	svc.store.mu.RLock()
	defer svc.store.mu.RUnlock()

	mappings := SortedMappings(svc.store.Mappings)
	reportRow := map[string]RowResult{}
	for _, rep := range svc.store.Reports {
		if rep == nil {
			continue
		}
		for _, r := range rep.Rows {
			reportRow[r.AppID+"|"+r.DepName] = r
		}
	}

	q := ""
	if f.Query != "" {
		q = toLower(f.Query)
	}
	rows := []ManifestRow{}
	for _, m := range mappings {
		app := svc.store.Apps[m.AppID]
		if app == nil {
			continue
		}
		if f.AppID != "" && m.AppID != f.AppID {
			continue
		}
		if f.Relation != "" && m.Relation != f.Relation {
			continue
		}
		dep := svc.store.Deps[m.DepName]
		base, ok := reportRow[m.AppID+"|"+m.DepName]
		if !ok {
			base = evaluateRow(*app, m, dep, svc.store.Risks, svc.mock)
		}
		if f.Status != "" && base.Status != f.Status {
			continue
		}
		note := svc.store.Notes[noteKey(m.AppID, m.DepName)]
		if q != "" && !rowMatchesQuery(q, *app, m.DepName, note) {
			continue
		}

		var license *License
		var version string
		var snap *LicenseSnapshot
		if dep != nil {
			version = dep.Version
			license = dep.License
		}
		snap = svc.store.Snapshots[m.DepName]

		risks := []HistoricalRisk{}
		for _, r := range svc.store.Risks {
			if r.DepName == m.DepName {
				risks = append(risks, r)
			}
		}
		sort.Slice(risks, func(i, j int) bool { return risks[i].ID < risks[j].ID })

		anomalies := []LicenseAnomaly{}
		if dep != nil {
			anomalies = svc.mock.MatchAnomalies(*app, *dep)
		}
		suggestions := svc.mock.SuggestionsForRow(*app, derefDep(dep), anomalies)
		options := svc.mock.UpgradeOptions(m.DepName)

		rows = append(rows, ManifestRow{
			RowResult: base, AppName: app.Name, AppOwner: app.Owner, Distribution: app.Distribution,
			DepVersion: version, License: license, Note: note, Risks: risks,
			Anomalies: anomalies, Suggestions: suggestions, Snapshot: snap, UpgradeOptions: options,
		})
	}
	return rows
}

func derefDep(dep *Dependency) Dependency {
	if dep == nil {
		return Dependency{}
	}
	return *dep
}

func rowMatchesQuery(q string, app App, depName string, note *UsageNote) bool {
	if containsFold(depName, q) || containsFold(app.Name, q) || containsFold(app.ID, q) {
		return true
	}
	if note != nil && containsFold(note.Text, q) {
		return true
	}
	return false
}

// ListDependencies 返回依赖目录（按名称排序）。
func (svc *Service) ListDependencies() []Dependency {
	svc.store.mu.RLock()
	defer svc.store.mu.RUnlock()
	names := make([]string, 0, len(svc.store.Deps))
	for n := range svc.store.Deps {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]Dependency, 0, len(names))
	for _, n := range names {
		out = append(out, *svc.store.Deps[n])
	}
	return out
}

// ListSnapshots 返回许可证快照（按捕获时间倒序的名称排序）。
func (svc *Service) ListSnapshots() []LicenseSnapshot {
	svc.store.mu.RLock()
	defer svc.store.mu.RUnlock()
	out := make([]LicenseSnapshot, 0, len(svc.store.Snapshots))
	for _, s := range svc.store.Snapshots {
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DepName < out[j].DepName })
	return out
}

// ListRisks 返回历史风险记录。
func (svc *Service) ListRisks() []HistoricalRisk {
	svc.store.mu.RLock()
	defer svc.store.mu.RUnlock()
	out := append([]HistoricalRisk(nil), svc.store.Risks...)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ListNotes 返回全部用途说明。
func (svc *Service) ListNotes() []UsageNote {
	svc.store.mu.RLock()
	defer svc.store.mu.RUnlock()
	out := make([]UsageNote, 0, len(svc.store.Notes))
	for _, n := range svc.store.Notes {
		out = append(out, *n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// ListEvents 返回升级/导入事件（按时间顺序）。
func (svc *Service) ListEvents() []UpgradeEvent {
	svc.store.mu.RLock()
	defer svc.store.mu.RUnlock()
	return append([]UpgradeEvent(nil), svc.store.Events...)
}

// AnomalyCatalog 返回 mock 异常目录。
func (svc *Service) AnomalyCatalog() []LicenseAnomaly { return svc.mock.AnomalyCatalog() }

// SuggestionsFor 返回指定行的 mock 兼容建议。
func (svc *Service) SuggestionsFor(appID, depName, targetVersion string) []Suggestion {
	svc.store.mu.RLock()
	defer svc.store.mu.RUnlock()
	app := svc.store.Apps[appID]
	dep := svc.store.Deps[depName]
	if targetVersion != "" {
		from := ""
		if dep != nil {
			from = dep.Version
		}
		return svc.mock.CompatSuggestions(depName, from, targetVersion)
	}
	if app == nil || dep == nil {
		return svc.mock.CompatSuggestions(depName, "", "")
	}
	anomalies := svc.mock.MatchAnomalies(*app, *dep)
	return svc.mock.SuggestionsForRow(*app, *dep, anomalies)
}

func toLower(s string) string {
	out := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		out[i] = c
	}
	return string(out)
}

func containsFold(s, substr string) bool {
	return indexFold(s, substr) >= 0
}

func indexFold(s, substr string) int {
	if substr == "" {
		return 0
	}
	ls, lsub := len(s), len(substr)
	if lsub > ls {
		return -1
	}
	for i := 0; i+lsub <= ls; i++ {
		match := true
		for j := 0; j < lsub; j++ {
			a, b := s[i+j], substr[j]
			if a >= 'A' && a <= 'Z' {
				a += 'a' - 'A'
			}
			if b >= 'A' && b <= 'Z' {
				b += 'a' - 'A'
			}
			if a != b {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}
