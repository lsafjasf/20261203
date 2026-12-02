package registry

import (
	"errors"
	"time"
)

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

// ApplyJudgment 写入或替换人工判断，并同步同指纹影响的状态。
// 该数据独立存放，RecordScan 从不修改它，因此重扫不会覆盖人工结论。
func (s *Store) ApplyJudgment(in JudgmentInput) (*Registry, error) {
	if in.Fingerprint == "" {
		return nil, errors.New("fingerprint 必填")
	}
	return s.mutate(-1, func(reg *Registry) error {
		if _, ok := reg.ChangeIndex[in.Fingerprint]; !ok {
			return ErrUnknownChange
		}
		now := time.Now().UTC()
		reg.Judgments[in.Fingerprint] = &Judgment{
			Fingerprint:   in.Fingerprint,
			FalsePositive: in.FalsePositive,
			ResidualRisk:  in.ResidualRisk,
			Note:          in.Note,
			ReviewedBy:    in.ReviewedBy,
			ReviewedAt:    now,
		}
		for key, imp := range reg.Impacts {
			if imp.Fingerprint != in.Fingerprint {
				continue
			}
			if in.FalsePositive {
				imp.Status = StatusFalsePositive
			} else if imp.Status == StatusFalsePositive {
				imp.Status = StatusOpen
			}
			imp.UpdatedAt = now
			reg.Impacts[key] = imp
		}
		reg.UpdatedAt = now
		return nil
	})
}

// UpgradeCaller 登记调用方新版本，只撤销新版本已修复（FixedIn <= 新版本）
// 的对应 open 影响；误报标记属于人工判断，不在此自动撤销，保留剩余风险可见性。
func (s *Store) UpgradeCaller(in UpgradeInput) (*Registry, *UpgradeResult, error) {
	if in.CallerID == "" || in.NewVersion == "" {
		return nil, nil, errors.New("callerId 与 newVersion 必填")
	}
	var result *UpgradeResult
	reg, err := s.mutate(in.ExpectedRevision, func(reg *Registry) error {
		caller, ok := reg.Callers[in.CallerID]
		if !ok {
			return ErrUnknownCaller
		}
		cmp, err := CompareVersion(in.NewVersion, caller.CurrentVersion)
		if err != nil {
			return err
		}
		if cmp < 0 {
			return ErrDowngrade
		}
		if cmp == 0 {
			return errors.New("新版本与当前版本相同，无需升级")
		}

		now := time.Now().UTC()
		from := caller.CurrentVersion
		res := &UpgradeResult{CallerID: in.CallerID, FromVersion: from, ToVersion: in.NewVersion}
		for key, imp := range reg.Impacts {
			if imp.CallerID != in.CallerID || imp.Status != StatusOpen {
				if imp.CallerID == in.CallerID && imp.Status == StatusFalsePositive {
					res.SkippedManual++
				}
				continue
			}
			fixed, err := CompareVersion(in.NewVersion, imp.FixedIn)
			if err != nil || fixed < 0 {
				continue // 新版本尚未包含修复，影响保留
			}
			resolvedAt := now
			imp.Status = StatusResolved
			imp.ResolvedAt = &resolvedAt
			imp.ResolveReason = "caller_upgraded_to_" + in.NewVersion
			imp.UpdatedAt = now
			reg.Impacts[key] = imp
			res.Revoked++
		}
		caller.CurrentVersion = in.NewVersion
		caller.UpdatedAt = now
		reg.UpdatedAt = now
		result = res
		return nil
	})
	return reg, result, err
}

var validLifecycle = map[string]bool{
	LifecycleOpen: true, LifecycleAnnounced: true,
	LifecycleDeprecated: true, LifecycleSunset: true,
}

// UpdateLifecycle 推进破坏性变更的版本生命周期。
func (s *Store) UpdateLifecycle(fingerprint, lifecycle string) (*Registry, error) {
	if !validLifecycle[lifecycle] {
		return nil, errors.New("非法生命周期: " + lifecycle)
	}
	return s.mutate(-1, func(reg *Registry) error {
		if _, ok := reg.ChangeIndex[fingerprint]; !ok {
			return ErrUnknownChange
		}
		reg.ChangeLifecycle[fingerprint] = &LifecycleState{
			Fingerprint: fingerprint, Lifecycle: lifecycle, UpdatedAt: time.Now().UTC(),
		}
		reg.UpdatedAt = time.Now().UTC()
		return nil
	})
}
