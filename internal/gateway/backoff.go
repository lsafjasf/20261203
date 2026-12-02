package gateway

import (
	"context"
	"strconv"
	"time"

	"modelgateway/internal/model"
)

// backoff computes the wait before attempt seq+1. Exponential growth is
// capped by MaxBackoff; an explicit Retry-After from a rate-limited upstream
// takes precedence when it is shorter than the cap.
func (e *Engine) backoff(seq int, c model.Classification) time.Duration {
	wait := e.cfg.BaseBackoff << (seq - 1)
	if wait <= 0 || wait > e.cfg.MaxBackoff {
		wait = e.cfg.MaxBackoff
	}
	if c.Category == model.CategoryRateLimit && c.RetryAfter != "" {
		if ms, err := strconv.Atoi(trimMS(c.RetryAfter)); err == nil {
			retryAfter := time.Duration(ms) * time.Millisecond
			if retryAfter > 0 && retryAfter < wait {
				wait = retryAfter
			}
		}
	}
	return wait
}

// wait sleeps but returns early (false) when the request context ends.
func (e *Engine) wait(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func trimMS(value string) string {
	const suffix = "ms"
	if len(value) > len(suffix) && value[len(value)-len(suffix):] == suffix {
		return value[:len(value)-len(suffix)]
	}
	return value
}
