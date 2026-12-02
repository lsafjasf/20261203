package runbook

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Engine 运行手册校验引擎，仅依赖标准库。
type Engine struct {
	store *Store
	mock  *Mock
}

func NewEngine(store *Store, mock *Mock) *Engine {
	return &Engine{store: store, mock: mock}
}

// Validate 校验前置检查、命令权限与回滚顺序，返回完整报告。
func (e *Engine) Validate(rb *Runbook, version string) (*ValidationReport, error) {
	checks, err := e.mock.Checks()
	if err != nil {
		return nil, err
	}
	perms, err := e.mock.AllowedPermissions()
	if err != nil {
		return nil, err
	}

	rep := &ValidationReport{
		Version:          version,
		PrecheckIssues:   map[string]string{},
		PermissionIssues: map[string]string{},
	}

	for _, st := range rb.Steps {
		if len(st.Preconditions) == 0 {
			rep.PrecheckIssues[st.ID] = "缺少前置检查"
			continue
		}
		for _, pc := range st.Preconditions {
			if _, ok := checks[pc.ID]; !ok {
				rep.PrecheckIssues[st.ID] = fmt.Sprintf("前置检查 %q 不在本地 mock 中", pc.ID)
			}
		}
		if !perms[st.Command.RequiredPermission] {
			rep.PermissionIssues[st.ID] = fmt.Sprintf("命令 %q 需要未授权权限 %q",
				st.Command.Name, st.Command.RequiredPermission)
		}
	}

	rep.RollbackIssues = checkRollbackOrder(rb)
	return rep, nil
}

// checkRollbackOrder 要求回滚顺序为步骤的严格逆序。
func checkRollbackOrder(rb *Runbook) []string {
	var issues []string
	n := len(rb.Steps)
	if len(rb.RollbackOrder) != n {
		return []string{fmt.Sprintf("回滚步骤数 %d 与手册步骤数 %d 不一致", len(rb.RollbackOrder), n)}
	}
	for i, st := range rb.Steps {
		want := rb.Steps[n-1-i].ID
		if rb.RollbackOrder[i] != want {
			issues = append(issues, fmt.Sprintf(
				"回滚第 %d 步应为 %q（步骤 %q 的逆序），实际为 %q", i+1, want, st.ID, rb.RollbackOrder[i]))
		}
	}
	return issues
}

// RevalidateForVersion 服务版本变化后重新验证步骤有效性，
// 失效步骤写入阻断状态并阻断发布；已有人工替换的步骤视为已解决。
func (e *Engine) RevalidateForVersion(rb *Runbook, version string) (*BlockState, error) {
	prev, err := e.store.LoadBlockState()
	if err != nil {
		return nil, err
	}
	replaced := map[string]bool{}
	for _, r := range prev.Replacements {
		replaced[r.StepID] = true
	}

	st := &BlockState{Version: version, UpdatedAt: time.Now().UTC()}
	st.Replacements = prev.Replacements
	for _, step := range rb.Steps {
		reasons := commandInvalidReasons(step.Command, version)
		if len(reasons) == 0 {
			continue
		}
		st.InvalidSteps = append(st.InvalidSteps, InvalidStep{
			StepID:     step.ID,
			Reasons:    reasons,
			DetectedAt: time.Now().UTC(),
			Resolved:   replaced[step.ID],
		})
	}
	for _, inv := range st.InvalidSteps {
		if !inv.Resolved {
			st.Blocked = true
			break
		}
	}
	if err := e.store.SaveBlockState(st); err != nil {
		return nil, err
	}
	return st, nil
}

// commandInvalidReasons 判断命令在给定服务版本下是否失效。
func commandInvalidReasons(c Command, version string) []string {
	var reasons []string
	if c.MinVersion != "" && compareVersion(version, c.MinVersion) < 0 {
		reasons = append(reasons, fmt.Sprintf(
			"命令 %q 要求最低版本 %s，当前 %s", c.Name, c.MinVersion, version))
	}
	if c.MaxVersion != "" && compareVersion(version, c.MaxVersion) > 0 {
		reasons = append(reasons, fmt.Sprintf(
			"命令 %q 仅支持到版本 %s，当前 %s", c.Name, c.MaxVersion, version))
	}
	return reasons
}

// compareVersion 比较 "vX.Y.Z" 形式的版本号，仅使用标准库。
func compareVersion(a, b string) int {
	pa, pb := parseVersion(a), parseVersion(b)
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			if pa[i] < pb[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

func parseVersion(v string) [3]int {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	parts := strings.Split(v, ".")
	for i := 0; i < len(parts) && i < 3; i++ {
		n, err := strconv.Atoi(strings.TrimSpace(parts[i]))
		if err != nil {
			return out
		}
		out[i] = n
	}
	return out
}
