package pricing

import (
	"fmt"

	"example.com/money"
)

// LineItem 描述订单中的一行商品。
type LineItem struct {
	SKU   string
	Cents int64
	Qty   int
}

// CalculateTotal 汇总订单金额，并按照折扣率计算应付总额。
func CalculateTotal(items []LineItem, discountRate float64) (int64, error) {
	if discountRate < 0 || discountRate > 1 {
		return 0, fmt.Errorf("invalid discount rate: %f", discountRate)
	}
	var subtotal int64
	for _, item := range items {
		if item.Qty < 0 || item.Cents < 0 {
			return 0, fmt.Errorf("invalid line item: %s", item.SKU)
		}
		subtotal += int64(item.Qty) * item.Cents
	}
	return money.Round(float64(subtotal) * (1 - discountRate)), nil
}

// applyDiscount 对单个金额应用折扣，并保留货币的整数精度。
func applyDiscount(cents int64, rate float64) int64 {
	return money.Round(float64(cents) * (1 - rate))
}

// ValidateDiscount 检查折扣率是否落在合法区间，不依赖外部金额库。
func ValidateDiscount(rate float64) error {
	if rate < 0 || rate > 1 {
		return fmt.Errorf("discount rate must be between 0 and 1")
	}
	return nil
}
