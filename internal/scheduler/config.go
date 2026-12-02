package scheduler

import "time"

type Config struct {
	GlobalCapacity    int
	TickInterval      time.Duration
	SaveInterval      time.Duration
	AgingPerSecond    int
	StarvationAfter   time.Duration
	DefaultDuration   time.Duration
	MaxQueuePerTenant int
	MaxHistory        int
}

func DefaultConfig() Config {
	return Config{
		GlobalCapacity:    8,
		TickInterval:      100 * time.Millisecond,
		SaveInterval:      time.Second,
		AgingPerSecond:    2,
		StarvationAfter:   30 * time.Second,
		DefaultDuration:   2 * time.Second,
		MaxQueuePerTenant: 200,
		MaxHistory:        100,
	}
}
