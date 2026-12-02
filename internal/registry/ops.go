package registry

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var (
	ErrAlreadyRegistered = errors.New("caller already registered")
	ErrUnknownCaller     = errors.New("unknown caller")
	ErrUnknownChange     = errors.New("unknown change fingerprint")
	ErrBadVersion        = errors.New("invalid version")
	ErrDowngrade         = errors.New("new version must not be lower than current version")
)

type RegisterInput struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Team             string `json:"team"`
	CurrentVersion   string `json:"currentVersion"`
	ExpectedRevision int64  `json:"expectedRevision"`
}

type UpgradeInput struct {
	CallerID         string `json:"callerId"`
	NewVersion       string `json:"newVersion"`
	ExpectedRevision int64  `json:"expectedRevision"`
}

type JudgmentInput struct {
	Fingerprint   string `json:"fingerprint"`
	FalsePositive bool   `json:"falsePositive"`
	ResidualRisk  string `json:"residualRisk"`
	Note          string `json:"note"`
	ReviewedBy    string `json:"reviewedBy"`
}

type ScanChange struct {
	Fingerprint  string
	ChangeID     string
	Method       string
	Kind         string
	Field        string
	Severity     string
	Title        string
	Detail       string
	IntroducedIn string
	FixedIn      string
}

type UpgradeResult struct {
	CallerID      string `json:"callerId"`
	FromVersion   string `json:"fromVersion"`
	ToVersion     string `json:"toVersion"`
	Revoked       int    `json:"revoked"`
	SkippedManual int    `json:"skippedManual"`
}

// CompareVersion 比较 vMAJOR.MINOR.PATCH 形式版本号，返回 -1/0/1。
func CompareVersion(a, b string) (int, error) {
	pa, err := parseVersion(a)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", ErrBadVersion, a)
	}
	pb, err := parseVersion(b)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", ErrBadVersion, b)
	}
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			if pa[i] < pb[i] {
				return -1, nil
			}
			return 1, nil
		}
	}
	return 0, nil
}

func parseVersion(v string) ([3]int, error) {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, fmt.Errorf("需要 vMAJOR.MINOR.PATCH 形式")
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, fmt.Errorf("非法版本段 %q", p)
		}
		out[i] = n
	}
	return out, nil
}

func impactKey(callerID, fingerprint string) string {
	return callerID + "|" + fingerprint
}

func (s *Store) RegisterCaller(in RegisterInput, knownVersions []string) (*Registry, error) {
	if strings.TrimSpace(in.ID) == "" || strings.TrimSpace(in.CurrentVersion) == "" {
		return nil, errors.New("id 与 currentVersion 必填")
	}
	if !contains(knownVersions, in.CurrentVersion) {
		return nil, fmt.Errorf("%w: %q 不在已知版本 %v 中", ErrBadVersion, in.CurrentVersion, knownVersions)
	}
	return s.mutate(in.ExpectedRevision, func(reg *Registry) error {
		if existing, ok := reg.Callers[in.ID]; ok {
			// 并发/重复登记保留旧值，不允许注册接口悄悄覆盖既有登记。
			return fmt.Errorf("%w: %s 已登记版本 %s", ErrAlreadyRegistered, in.ID, existing.CurrentVersion)
		}
		now := time.Now().UTC()
		reg.Callers[in.ID] = &Caller{
			ID:             in.ID,
			Name:           in.Name,
			Team:           in.Team,
			CurrentVersion: in.CurrentVersion,
			RegisteredAt:   now,
			UpdatedAt:      now,
		}
		for fp, meta := range reg.ChangeIndex {
			cmp, err := CompareVersion(in.CurrentVersion, meta.IntroducedIn)
			if err != nil || cmp >= 0 {
				continue // 调用方版本已包含该变更，不受影响
			}
			reg.Impacts[impactKey(in.ID, fp)] = newImpact(in.ID, fp, reg, now)
		}
		reg.UpdatedAt = now
		return nil
	})
}

func newImpact(callerID, fingerprint string, reg *Registry, now time.Time) *Impact {
	meta := reg.ChangeIndex[fingerprint]
	short := fingerprint
	if len(short) > 10 {
		short = short[:10]
	}
	return &Impact{
		ID:           "imp-" + short,
		CallerID:     callerID,
		Fingerprint:  fingerprint,
		ChangeID:     meta.ChangeID,
		IntroducedIn: meta.IntroducedIn,
		FixedIn:      meta.FixedIn,
		Status:       StatusOpen,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
}

// RecordScan 合并一次重新扫描：新指纹建影响、消失指纹标记过期、
// 既有影响保留人工/升级状态。Judgments 全程不被触碰。
func (s *Store) RecordScan(changes []ScanChange) (*Registry, error) {
	return s.mutate(-1, func(reg *Registry) error {
		now := time.Now().UTC()
		nextIndex := make(map[string]ChangeMeta, len(changes))
		changeByFP := make(map[string]ScanChange, len(changes))
		for _, ch := range changes {
			nextIndex[ch.Fingerprint] = ChangeMeta{
				ChangeID: ch.ChangeID, IntroducedIn: ch.IntroducedIn, FixedIn: ch.FixedIn,
			}
			changeByFP[ch.Fingerprint] = ch
			if _, ok := reg.ChangeLifecycle[ch.Fingerprint]; !ok {
				reg.ChangeLifecycle[ch.Fingerprint] = &LifecycleState{
					Fingerprint: ch.Fingerprint, Lifecycle: LifecycleOpen, UpdatedAt: now,
				}
			}
		}

		// 已存在的影响：保留状态，仅刷新变更快照字段。
		for key, imp := range reg.Impacts {
			ch, ok := changeByFP[imp.Fingerprint]
			if !ok {
				if imp.Status == StatusOpen {
					imp.Status = StatusStale
					imp.UpdatedAt = now
				}
				continue
			}
			imp.ChangeID = ch.ChangeID
			imp.Method = ch.Method
			imp.Kind = ch.Kind
			imp.Field = ch.Field
			imp.Severity = ch.Severity
			imp.Title = ch.Title
			imp.Detail = ch.Detail
			imp.IntroducedIn = ch.IntroducedIn
			imp.FixedIn = ch.FixedIn
			reg.Impacts[key] = imp
		}

		// 新出现的指纹：为受影响的存量调用方建立 open 影响。
		for fp, ch := range changeByFP {
			if _, known := reg.ChangeIndex[fp]; known {
				continue
			}
			for _, caller := range reg.Callers {
				cmp, err := CompareVersion(caller.CurrentVersion, ch.IntroducedIn)
				if err != nil || cmp >= 0 {
					continue
				}
				key := impactKey(caller.ID, fp)
				if _, exists := reg.Impacts[key]; exists {
					continue
				}
				imp := newImpact(caller.ID, fp, reg, now)
				imp.Method, imp.Kind, imp.Field = ch.Method, ch.Kind, ch.Field
				imp.Severity, imp.Title, imp.Detail = ch.Severity, ch.Title, ch.Detail
				reg.Impacts[key] = imp
			}
		}

		reg.ChangeIndex = nextIndex
		reg.UpdatedAt = now
		return nil
	})
}
