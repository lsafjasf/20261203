package store

import (
	"errors"
	"fmt"
	"strings"
)

type Order struct {
	ID       string
	Customer string
}

// LoadOrder 读取订单元数据；订单不存在时返回可识别的错误。
func LoadOrder(id string) (Order, error) {
	if err := validateID(id); err != nil {
		return Order{}, err
	}
	if id == "missing" {
		return Order{}, fmt.Errorf("order %s not found", id)
	}
	return Order{ID: normalizeKey(id), Customer: "local-demo"}, nil
}

func validateID(id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("order id is required")
	}
	return nil
}

func normalizeKey(id string) string {
	return strings.ToUpper(strings.TrimSpace(id))
}
