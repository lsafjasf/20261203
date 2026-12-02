package runbook

import (
	"errors"
	"fmt"
	"time"
)

// ErrNotBlocked 表示目标步骤不在失效列表中。
var ErrNotBlocked = errors.New("步骤不在失效列表中")

// ApplyReplacement 记录人工替换：校验新命令在权限与当前版本下有效，
// 追加替换记录并把对应失效步骤标记为已解决；全部解决后解除阻断。
func (e *Engine) ApplyReplacement(rep Replacement) (*BlockState, error) {
	svc, err := e.store.LoadService()
	if err != nil {
		return nil, err
	}
	perms, err := e.mock.AllowedPermissions()
	if err != nil {
		return nil, err
	}
	if !perms[rep.NewCommand.RequiredPermission] {
		return nil, fmt.Errorf("新命令需要未授权权限 %q", rep.NewCommand.RequiredPermission)
	}
	if reasons := commandInvalidReasons(rep.NewCommand, svc.Version); len(reasons) > 0 {
		return nil, fmt.Errorf("新命令在当前版本仍失效: %v", reasons)
	}

	st, err := e.store.LoadBlockState()
	if err != nil {
		return nil, err
	}
	found := false
	for i := range st.InvalidSteps {
		if st.InvalidSteps[i].StepID == rep.StepID {
			st.InvalidSteps[i].Resolved = true
			found = true
		}
	}
	if !found {
		return nil, fmt.Errorf("%w: %s", ErrNotBlocked, rep.StepID)
	}

	rep.CreatedAt = time.Now().UTC()
	st.Replacements = append(st.Replacements, rep)
	st.Blocked = false
	for _, inv := range st.InvalidSteps {
		if !inv.Resolved {
			st.Blocked = true
			break
		}
	}
	st.UpdatedAt = time.Now().UTC()
	if err := e.store.SaveBlockState(st); err != nil {
		return nil, err
	}
	return st, nil
}

// ReleaseAllowed 发布门禁：存在未解决的失效步骤时阻断发布。
func (e *Engine) ReleaseAllowed() (bool, []string, error) {
	st, err := e.store.LoadBlockState()
	if err != nil {
		return false, nil, err
	}
	var reasons []string
	for _, inv := range st.InvalidSteps {
		if !inv.Resolved {
			reasons = append(reasons, fmt.Sprintf("步骤 %s 失效: %v", inv.StepID, inv.Reasons))
		}
	}
	return !st.Blocked && len(reasons) == 0, reasons, nil
}
