package report

import (
	"fmt"
	"strings"

	"example.com/audit"
	"example.com/ledger/pricing"
)

// RenderSummary 生成文本对账单，并为每次生成写入审计记录。
func RenderSummary(items []pricing.LineItem, discount float64) (string, error) {
	total, err := pricing.CalculateTotal(items, discount)
	if err != nil {
		return "", err
	}
	audit.Record("report", fmt.Sprintf("total=%d", total))
	var builder strings.Builder
	builder.WriteString(formatTotal(total))
	builder.WriteString("\n")
	for _, item := range items {
		builder.WriteString(item.SKU)
		builder.WriteString("\n")
	}
	return builder.String(), nil
}

func auditReport(cents int64) {
	audit.Record("amount", fmt.Sprintf("%d", cents))
}

func formatTotal(cents int64) string {
	return fmt.Sprintf("TOTAL %.2f", float64(cents)/100)
}
