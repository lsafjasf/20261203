package graph

import "errors"

// ErrCycle indicates the branch graph contains a cycle, which must never
// happen for fork/merge operations but is guarded against defensively.
var ErrCycle = errors.New("branch graph contains a cycle")
