package gateway

import "time"

// timeNow is indirected so retry/backoff tests can use a deterministic clock.
var timeNow = time.Now

// sleep is indirected for the same reason as timeNow.
var sleep = time.Sleep
