package main

import (
	"fmt"
	"hash/fnv"
	"strings"
)

// riskSummary is a deterministic local mock: it derives a stable summary from
// the supplier's normalized profile, no external calls.
func riskSummary(st State, res SupplierResult) string {
	var sup *Supplier
	for i := range st.Suppliers {
		if st.Suppliers[i].ID == res.SupplierID {
			sup = &st.Suppliers[i]
			break
		}
	}
	if sup == nil {
		return "无供应商数据"
	}
	var parts []string
	if !res.Qualified {
		parts = append(parts, fmt.Sprintf("资质缺失:%s", strings.Join(res.MissingQuals, "、")))
	}
	if res.HasMissing {
		parts = append(parts, "存在不可比指标,评估依据不完整")
	}
	if sup.Quote.Currency != st.BaseCurrency {
		parts = append(parts, fmt.Sprintf("外币报价(%s),存在汇率波动风险", sup.Quote.Currency))
	}
	if sup.Quote.TaxPeriod != "year" {
		parts = append(parts, "报价税期非年度,已按年化口径折算")
	}
	h := fnv.New32a()
	h.Write([]byte(res.SupplierID))
	if h.Sum32()%3 == 0 {
		parts = append(parts, "历史交付记录建议复核(mock)")
	}
	if len(parts) == 0 {
		return "未发现显著风险(mock)"
	}
	return strings.Join(parts, ";")
}
