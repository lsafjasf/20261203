package gateway

import "time"

// defaultAttemptTimeout is the per-call upstream deadline unless overridden.
var defaultAttemptTimeout = 3 * time.Second

// Config controls gateway retry and timeout behavior.
type Config struct {
	// MaxAttempts includes the initial attempt. Two means one retry at most.
	MaxAttempts int
	// BaseBackoff is the first retry wait; waits grow exponentially from it.
	BaseBackoff time.Duration
	// MaxBackoff caps the exponential wait.
	MaxBackoff time.Duration
	// AttemptTimeout bounds each individual upstream call.
	AttemptTimeout time.Duration
	// OverallTimeout bounds the whole request including every retry.
	OverallTimeout time.Duration
}

// DefaultConfig returns conservative local-demo defaults.
func DefaultConfig() Config {
	return Config{
		MaxAttempts:    4,
		BaseBackoff:    120 * time.Millisecond,
		MaxBackoff:     2 * time.Second,
		AttemptTimeout: defaultAttemptTimeout,
		OverallTimeout: 15 * time.Second,
	}
}

// Validate normalizes the config and rejects unusable values.
func (c *Config) Validate() error {
	if c.MaxAttempts < 1 {
		c.MaxAttempts = 1
	}
	if c.BaseBackoff <= 0 {
		c.BaseBackoff = 100 * time.Millisecond
	}
	if c.MaxBackoff < c.BaseBackoff {
		c.MaxBackoff = c.BaseBackoff
	}
	if c.AttemptTimeout <= 0 {
		c.AttemptTimeout = defaultAttemptTimeout
	}
	if c.OverallTimeout <= 0 {
		c.OverallTimeout = 15 * time.Second
	}
	return nil
}
