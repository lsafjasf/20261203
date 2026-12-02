// Package mock 提供本地确定性的口径解释与重算占位实现，不访问任何外部系统。
package mock

import (
	"fmt"
	"sort"
	"strings"

	"metricqa/internal/domain"
)

// ExplainCaliber 对比同一指标的多个版本，解释口径差异；版本必须来自同一租户的同一快照。
func ExplainCaliber(metric *domain.Metric) string {
	versions := append([]*domain.MetricVersion(nil), metric.Versions...)
	sort.Slice(versions, func(i, j int) bool { return versions[i].EffectiveFrom < versions[j].EffectiveFrom })

	var b strings.Builder
	fmt.Fprintf(&b, "【本地 mock 解释】指标 %s（租户 %s）共 %d 个版本，按生效时间并列对比如下：\n",
		metric.ID, metric.TenantID, len(versions))
	for i, v := range versions {
		fmt.Fprintf(&b, "%d. %s（%s，%s 起生效，负责人=%s）：%s；公式：%s\n",
			i+1, v.ID, v.Status, v.EffectiveFrom, v.Owner, v.Definition, v.Formula)
	}

	if len(versions) >= 2 {
		first, last := versions[0], versions[len(versions)-1]
		fmt.Fprintf(&b, "口径差异要点：定义从「%s」演进为「%s」；公式从「%s」演进为「%s」。",
			first.Definition, last.Definition, first.Formula, last.Formula)
		if first.Owner != last.Owner {
			fmt.Fprintf(&b, "负责人由 %s 变更为 %s，答案需以最新负责人来源为准。", first.Owner, last.Owner)
		}
		b.WriteString("\n所有版本均来自同一租户快照，未进行跨租户拼接。")
	}
	return b.String()
}

// StaleNotice 为过期答案生成统一的本地提示语。
func StaleNotice(reason string) string {
	return "【本地 mock 提示】该答案基于旧快照生成：" + reason
}
