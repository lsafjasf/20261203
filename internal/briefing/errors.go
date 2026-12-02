package briefing

import "errors"

// ErrUnknownSource is returned when a refresh request names a source that
// does not exist in the mock catalog.
var ErrUnknownSource = errors.New("unknown source")
