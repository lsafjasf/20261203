package web

import (
	"strconv"
	"time"
)

func nowUTC() string { return time.Now().UTC().Format(time.RFC3339) }

func parsePositive(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, strconv.ErrSyntax
	}
	return n, nil
}
