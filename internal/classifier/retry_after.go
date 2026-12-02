package classifier

import (
	"time"
)

// httpDateLayouts are the timestamp formats permitted by RFC 9110 for the
// Retry-After header. Only the first is required, the other two remain valid
// for historical clients.
var httpDateLayouts = []string{
	time.RFC1123,
	time.RFC850,
	time.ANSIC,
}

func parseHTTPDate(value string) (time.Time, error) {
	var lastErr error
	for _, layout := range httpDateLayouts {
		if t, err := time.Parse(layout, value); err == nil {
			return t, nil
		} else {
			lastErr = err
		}
	}
	return time.Time{}, lastErr
}

func timeUntil(t time.Time) time.Duration {
	return time.Until(t)
}
