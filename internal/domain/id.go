package domain

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync/atomic"
	"time"
)

var seqCounter uint64

// NewID builds a collision-resistant identifier with the given prefix.
func NewID(prefix string) string {
	seq := atomic.AddUint64(&seqCounter, 1)
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%s_%d_%d", prefix, time.Now().UnixNano(), seq)
	}
	return fmt.Sprintf("%s_%d_%s_%d", prefix, time.Now().UnixMilli(), hex.EncodeToString(buf), seq%1000)
}
