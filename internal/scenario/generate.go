// Package scenario turns acceptance criteria into verification scenarios.
package scenario

import (
	"strings"

	"storycards/internal/domain"
)

// FromAcceptance deterministically builds a scenario for one criterion.
// version increments whenever the criterion text changed, so callers can
// tell recomputed scenarios apart from untouched ones.
func FromAcceptance(ac domain.AcceptanceCriteria, version int) domain.Scenario {
	text := strings.TrimSpace(ac.Text)
	return domain.Scenario{
		ID:         "sc_" + ac.ID,
		ACID:       ac.ID,
		Name:       "验证：" + text,
		Given:      "前置条件：与「" + text + "」相关的数据与环境已准备就绪",
		When:       "触发动作：按验收条件「" + text + "」执行操作",
		Then:       "预期结果：" + text + "（优先级：" + fallback(ac.Priority, "P2") + "）",
		Steps:      []string{"准备前置数据", "执行触发动作", "核对预期结果"},
		Recomputed: version > 1,
		Version:    version,
	}
}

// RebuildChanged is the precise variant: it keeps scenario versions stable
// when the criterion text is unchanged and increments them only on change.
func RebuildChanged(existing []domain.Scenario, acs []domain.AcceptanceCriteria) []domain.Scenario {
	type snapshot struct {
		version int
		text    string
	}
	prev := map[string]snapshot{}
	for _, sc := range existing {
		prev[sc.ACID] = snapshot{version: sc.Version, text: scenarioText(sc)}
	}
	out := make([]domain.Scenario, 0, len(acs))
	for _, ac := range acs {
		old, ok := prev[ac.ID]
		version := 1
		recomputed := false
		if ok {
			if old.text == ac.Text {
				version = old.version
			} else {
				version = old.version + 1
				recomputed = true
			}
		}
		sc := FromAcceptance(ac, version)
		sc.Recomputed = recomputed
		out = append(out, sc)
	}
	return out
}

func scenarioText(sc domain.Scenario) string {
	return strings.TrimPrefix(strings.TrimPrefix(sc.Name, "验证："), "")
}

func fallback(value, def string) string {
	if strings.TrimSpace(value) == "" {
		return def
	}
	return value
}
