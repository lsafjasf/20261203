package scan

import (
	"apidiff/internal/diff"
	"apidiff/internal/registry"
	"apidiff/mock"
)

type PairResult struct {
	FromVersion string      `json:"fromVersion"`
	ToVersion   string      `json:"toVersion"`
	Report      diff.Report `json:"report"`
}

type Result struct {
	Pairs      []PairResult          `json:"pairs"`
	AllChanges []diff.BreakingChange `json:"allChanges"`
	Revision   int64                 `json:"revision"`
}

// Run 对比本地 mock 中每一对相邻版本，计算受影响字段，
// 再以稳定指纹合并进 JSON 登记。重复扫描不会重置人工判断与既有影响状态。
func Run(interfaces []mock.Interface, store *registry.Store) (*Result, error) {
	res := &Result{}
	var scanChanges []registry.ScanChange

	for i := 0; i+1 < len(interfaces); i++ {
		oldV := interfaces[i]
		newV := interfaces[i+1]
		rep := diff.Compare(oldV, newV)
		res.Pairs = append(res.Pairs, PairResult{
			FromVersion: oldV.Version,
			ToVersion:   newV.Version,
			Report:      rep,
		})
		for _, bc := range rep.Breaking {
			res.AllChanges = append(res.AllChanges, bc)
			scanChanges = append(scanChanges, registry.ScanChange{
				Fingerprint:  bc.Fingerprint,
				ChangeID:     bc.ID,
				Method:       bc.Method,
				Kind:         string(bc.Kind),
				Field:        bc.Field,
				Severity:     bc.Severity,
				Title:        bc.Title,
				Detail:       bc.Detail,
				IntroducedIn: bc.IntroducedIn,
				FixedIn:      bc.FixedIn,
			})
		}
	}

	reg, err := store.RecordScan(scanChanges)
	if err != nil {
		return nil, err
	}
	res.Revision = reg.Revision
	return res, nil
}

// KnownVersions 返回 mock 中全部版本号，供登记时校验。
func KnownVersions(interfaces []mock.Interface) []string {
	out := make([]string, 0, len(interfaces))
	for _, it := range interfaces {
		out = append(out, it.Version)
	}
	return out
}
