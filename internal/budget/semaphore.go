package budget

// Semaphore is a counting semaphore built only from the Go standard
// library. A buffered channel stores one token per available slot, so the
// channel length is the in-use count and the free capacity is cap-len.
type Semaphore struct {
	tokens chan struct{}
}

func NewSemaphore(capacity int) *Semaphore {
	if capacity < 1 {
		capacity = 1
	}
	return &Semaphore{tokens: make(chan struct{}, capacity)}
}

// TryAcquire takes a token without blocking. It reports false when the
// budget is exhausted, which is the rate-limit path for incoming requests.
func (s *Semaphore) TryAcquire() bool {
	select {
	case s.tokens <- struct{}{}:
		return true
	default:
		return false
	}
}

func (s *Semaphore) Release() {
	select {
	case <-s.tokens:
	default:
	}
}

func (s *Semaphore) InUse() int     { return len(s.tokens) }
func (s *Semaphore) Capacity() int  { return cap(s.tokens) }
func (s *Semaphore) Available() int { return cap(s.tokens) - len(s.tokens) }
