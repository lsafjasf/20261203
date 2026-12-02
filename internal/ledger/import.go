package ledger

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// ImportResult 汇总一次导入建立的映射与受保护人工说明。
type ImportResult struct {
	Source             string       `json:"source"`
	Apps               int          `json:"apps"`
	Dependencies       int          `json:"dependencies"`
	Mappings           int          `json:"mappings"`
	DirectMappings     int          `json:"directMappings"`
	TransitiveMappings int          `json:"transitiveMappings"`
	Snapshots          int          `json:"snapshots"`
	NotesTotal         int          `json:"notesTotal"`
	ProtectedNoteKeys  []string     `json:"protectedNoteKeys"`
	RecomputedAppIDs   []string     `json:"recomputedAppIds"`
	Event              UpgradeEvent `json:"event"`
}

// ImportManifest 解析清单 JSON，由 Go 服务建立“应用 -> 直接/传递依赖”映射，
// 并把许可证快照、用途说明落入 JSON 存储。批量导入不会覆盖人工说明。
func (svc *Service) ImportManifest(raw []byte, source string) (*ImportResult, error) {
	var manifest Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, ErrInvalidInput("清单 JSON 解析失败: " + err.Error())
	}
	if len(manifest.Apps) == 0 {
		return nil, ErrInvalidInput("清单中没有 apps，无法建立应用映射")
	}
	if source == "" {
		source = manifest.Source
	}
	now := nowUTC()

	svc.store.mu.Lock()
	defer svc.store.mu.Unlock()

	protected := []string{}
	incoming := map[string]*Dependency{}
	licenseByDep := map[string]*License{}
	versionByDep := map[string]string{}

	absorbRef := func(name, version string, lic *License) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		if version != "" {
			versionByDep[name] = version
		}
		if lic != nil && strings.TrimSpace(lic.SPDX) != "" {
			if _, ok := licenseByDep[name]; !ok {
				cp := *lic
				licenseByDep[name] = &cp
			}
		}
		if _, ok := incoming[name]; !ok {
			incoming[name] = &Dependency{Name: name}
		}
	}

	for _, lib := range manifest.Libraries {
		absorbRef(lib.Name, lib.Version, lib.License)
	}
	for _, app := range manifest.Apps {
		for _, d := range app.Direct {
			absorbRef(d.Name, d.Version, d.License)
		}
	}

	// 写入依赖目录（导入以本次清单为准）。
	for name, dep := range incoming {
		if v := versionByDep[name]; v != "" {
			dep.Version = v
		}
		if lic, ok := licenseByDep[name]; ok {
			dep.License = lic
		} else {
			dep.License = nil // 显式缺失：后续状态必须为 unknown
		}
		dep.UpdatedAt = now
		svc.store.Deps[name] = dep
	}

	// 写入许可证快照（缺失许可证也冻结一条空快照以便审计）。
	for name := range incoming {
		dep := svc.store.Deps[name]
		snap := &LicenseSnapshot{
			ID:         "snap-" + sanitizeID(name) + "-" + dep.Version,
			DepName:    name,
			DepVersion: dep.Version,
			License:    dep.License,
			Source:     "import:" + source,
			CapturedAt: now,
		}
		if dep.License != nil {
			canonical := dep.License.SPDX + "|" + dep.License.Name + "|" + dep.License.Version
			sum := sha256.Sum256([]byte(canonical))
			snap.LicenseTextSHA = hex.EncodeToString(sum[:])
		}
		svc.store.Snapshots[name] = snap
	}

	// 建立应用映射：直接依赖 + 沿 requires 图 BFS 得到传递依赖与路径。
	graph := map[string][]ManifestDepRef{}
	for _, lib := range manifest.Libraries {
		graph[lib.Name] = append(graph[lib.Name], lib.Requires...)
	}

	apps := map[string]*App{}
	mappings := []Mapping{}
	directCount, transitiveCount := 0, 0

	for _, ma := range manifest.Apps {
		app := &App{
			ID: ma.ID, Name: ma.Name, Owner: ma.Owner,
			Language: ma.Language, Distribution: ma.Distribution,
			DirectDeps: []string{}, CreatedAt: now, UpdatedAt: now,
		}
		if old, ok := svc.store.Apps[ma.ID]; ok && old.CreatedAt != "" {
			app.CreatedAt = old.CreatedAt
		}
		apps[ma.ID] = app

		mapped := map[string]bool{}
		addMapping := func(depName, relation string, path []string) {
			if mapped[depName] {
				return
			}
			mapped[depName] = true
			mappings = append(mappings, Mapping{
				AppID: ma.ID, DepName: depName, Relation: relation,
				Path: append([]string(nil), path...), Depth: len(path) - 1, ComputedAt: now,
			})
			if relation == RelationDirect {
				directCount++
				app.DirectDeps = append(app.DirectDeps, depName)
			} else {
				transitiveCount++
			}
		}

		for _, d := range ma.Direct {
			addMapping(d.Name, RelationDirect, []string{d.Name})
			svc.upsertNoteLocked(ma.ID, d.Name, d.Usage, NoteSourceImport, "manifest", &protected)
		}

		queue := append([]string(nil), app.DirectDeps...)
		visitedEdge := map[string]bool{}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, req := range graph[cur] {
				edgeKey := cur + "->" + req.Name
				if visitedEdge[edgeKey] {
					continue
				}
				visitedEdge[edgeKey] = true
				path := append(pathPrefix(mappings, ma.ID, cur), req.Name)
				if isDirectDep(app, req.Name) {
					continue
				}
				if !mapped[req.Name] {
					addMapping(req.Name, RelationTransitive, path)
				}
				queue = append(queue, req.Name)
			}
		}
	}

	// 清单声明的人工说明落库；已存在的人工说明受批量保护。
	for _, mn := range manifest.ManualNotes {
		if mn.AppID == "" || mn.DepName == "" || strings.TrimSpace(mn.Text) == "" {
			continue
		}
		svc.upsertNoteLocked(mn.AppID, mn.DepName, mn.Text, NoteSourceManual, mn.UpdatedBy, &protected)
	}

	// 清单携带的历史风险写入 historical_risks.json；未携带时保留既有记录。
	if len(manifest.Risks) > 0 {
		svc.store.Risks = append([]HistoricalRisk(nil), manifest.Risks...)
	}

	svc.store.Apps = apps
	svc.store.Mappings = mappings

	// 导入后全量重算应用报告。
	recomputed := []string{}
	reports := map[string]*AppReport{}
	for _, app := range apps {
		reports[app.ID] = buildReport(*app, mappings, svc.store.Deps, svc.store.Risks, svc.mock, now)
		app.ComputedAt = now
		recomputed = append(recomputed, app.ID)
	}
	svc.store.Reports = reports

	event := UpgradeEvent{
		ID: newID("evt"), Kind: "import", At: now, Source: "import:" + source,
		AffectedAppIDs: sortedKeys(apps), RecomputedAppIDs: recomputed, UntouchedAppIDs: []string{},
		ProtectedNoteKeys: dedupeSorted(protected),
		AfterStatus:       statusMap(reports),
		Summary: fmt.Sprintf("导入清单：%d 个应用、%d 个依赖、%d 条映射（直接 %d / 传递 %d）",
			len(apps), len(incoming), len(mappings), directCount, transitiveCount),
	}
	svc.store.Events = append(svc.store.Events, event)
	if err := svc.persistAllLocked(); err != nil {
		return nil, err
	}

	return &ImportResult{
		Source: source, Apps: len(apps), Dependencies: len(incoming), Mappings: len(mappings),
		DirectMappings: directCount, TransitiveMappings: transitiveCount,
		Snapshots: len(svc.store.Snapshots), NotesTotal: len(svc.store.Notes),
		ProtectedNoteKeys: event.ProtectedNoteKeys, RecomputedAppIDs: recomputed, Event: event,
	}, nil
}

func isDirectDep(app *App, name string) bool {
	for _, d := range app.DirectDeps {
		if d == name {
			return true
		}
	}
	return false
}

// pathPrefix 找回某应用下 cur 的路径，用于拼接传递路径。
func pathPrefix(mappings []Mapping, appID, cur string) []string {
	for _, m := range mappings {
		if m.AppID == appID && m.DepName == cur {
			return append([]string(nil), m.Path...)
		}
	}
	return []string{cur}
}

func (svc *Service) persistAllLocked() error {
	for _, fn := range []func() error{
		svc.store.persistApps, svc.store.persistDeps, svc.store.persistMappings,
		svc.store.persistSnapshots, svc.store.persistNotes, svc.store.persistRisks,
		svc.store.persistEvents, svc.store.persistReports,
	} {
		if err := fn(); err != nil {
			return err
		}
	}
	return nil
}
