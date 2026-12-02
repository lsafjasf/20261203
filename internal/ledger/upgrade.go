package ledger

import "fmt"

// UpgradeResult 描述一次升级的影响面与重算范围。
type UpgradeResult struct {
	Event            UpgradeEvent      `json:"event"`
	DepName          string            `json:"depName"`
	FromVersion      string            `json:"fromVersion"`
	ToVersion        string            `json:"toVersion"`
	AffectedAppIDs   []string          `json:"affectedAppIds"`
	RecomputedAppIDs []string          `json:"recomputedAppIds"`
	UntouchedAppIDs  []string          `json:"untouchedAppIds"`
	BeforeStatus     map[string]string `json:"beforeStatus"`
	AfterStatus      map[string]string `json:"afterStatus"`
	Suggestions      []Suggestion      `json:"suggestions"`
	UpdatedRows      []RowResult       `json:"updatedRows"`
}

// UpgradeDep 将依赖升级到 mock 注册表中的目标版本，并且只重算受影响应用。
// 未受影响应用的报告与 ComputedAt 保持不变。
func (svc *Service) UpgradeDep(depName, targetVersion string) (*UpgradeResult, error) {
	depName = trimSpace(depName)
	targetVersion = trimSpace(targetVersion)
	if depName == "" || targetVersion == "" {
		return nil, ErrInvalidInput("depName 与 targetVersion 不能为空")
	}
	options := svc.mock.UpgradeOptions(depName)
	var option *UpgradeOption
	for i := range options {
		if options[i].Version == targetVersion {
			option = &options[i]
			break
		}
	}
	if option == nil {
		available := []string{}
		for _, o := range options {
			available = append(available, o.Version)
		}
		return nil, ErrNotFound(fmt.Sprintf("本地 mock 未收录 %s 的目标版本 %s（可选：%v）", depName, targetVersion, available))
	}

	svc.store.mu.Lock()
	defer svc.store.mu.Unlock()

	dep, ok := svc.store.Deps[depName]
	if !ok || dep == nil {
		return nil, ErrNotFound("依赖不存在: " + depName)
	}
	if dep.Version == targetVersion {
		return nil, ErrInvalidInput(fmt.Sprintf("%s 当前已是 %s，无需升级", depName, targetVersion))
	}

	affected := affectedAppsForDep(svc.store.Mappings, depName)
	allAppIDs := sortedKeys(svc.store.Apps)
	affectedSet := map[string]bool{}
	for _, id := range affected {
		affectedSet[id] = true
	}
	untouched := []string{}
	for _, id := range allAppIDs {
		if !affectedSet[id] {
			untouched = append(untouched, id)
		}
	}

	before := map[string]string{}
	for _, id := range affected {
		if r := svc.store.Reports[id]; r != nil {
			before[id] = r.Status
		}
	}

	fromVersion := dep.Version
	now := nowUTC()

	// 更新依赖版本与许可证（新版本许可证来自本地 mock）。
	dep.Version = targetVersion
	if option.License != nil {
		cp := *option.License
		dep.License = &cp
	}
	dep.UpdatedAt = now

	// 写入新的许可证快照（历史快照以 DepName 最新一条保存，事件中保留版本轨迹）。
	svc.store.Snapshots[depName] = &LicenseSnapshot{
		ID:         "snap-" + sanitizeID(depName) + "-" + targetVersion,
		DepName:    depName,
		DepVersion: targetVersion,
		License:    dep.License,
		Source:     "mock-upgrade",
		CapturedAt: now,
	}

	// 仅重算受影响应用；未受影响应用的报告与 ComputedAt 不动。
	updatedRows := []RowResult{}
	for _, appID := range affected {
		app := svc.store.Apps[appID]
		if app == nil {
			continue
		}
		report := buildReport(*app, svc.store.Mappings, svc.store.Deps, svc.store.Risks, svc.mock, now)
		svc.store.Reports[appID] = report
		app.ComputedAt = now
		for _, row := range report.Rows {
			if row.DepName == depName {
				updatedRows = append(updatedRows, row)
			}
		}
	}

	after := map[string]string{}
	for _, id := range affected {
		if r := svc.store.Reports[id]; r != nil {
			after[id] = r.Status
		}
	}

	suggestions := option.Suggestions
	if len(suggestions) == 0 {
		suggestions = svc.mock.CompatSuggestions(depName, fromVersion, targetVersion)
	}

	event := UpgradeEvent{
		ID: newID("evt"), Kind: "upgrade", DepName: depName,
		FromVersion: fromVersion, ToVersion: targetVersion, At: now,
		Source:           "local-mock-upgrade",
		AffectedAppIDs:   affected,
		RecomputedAppIDs: affected,
		UntouchedAppIDs:  untouched,
		BeforeStatus:     before,
		AfterStatus:      after,
		Suggestions:      suggestions,
		Summary: fmt.Sprintf("升级 %s %s -> %s：仅重算 %d 个受影响应用 %v；未影响 %d 个应用 %v",
			depName, fromVersion, targetVersion, len(affected), affected, len(untouched), untouched),
	}
	svc.store.Events = append(svc.store.Events, event)
	if err := svc.persistAllLocked(); err != nil {
		return nil, err
	}

	return &UpgradeResult{
		Event: event, DepName: depName, FromVersion: fromVersion, ToVersion: targetVersion,
		AffectedAppIDs: affected, RecomputedAppIDs: affected, UntouchedAppIDs: untouched,
		BeforeStatus: before, AfterStatus: after, Suggestions: suggestions, UpdatedRows: updatedRows,
	}, nil
}

func trimSpace(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t' || s[0] == '\n' || s[0] == '\r') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t' || s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}
