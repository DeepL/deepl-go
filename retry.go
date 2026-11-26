package deepl

import (
	"math/rand/v2"
	"time"
)

// Backoff constants (B4): gRPC connection backoff.
const (
	backoffInitial    = 1 * time.Second
	backoffMax        = 120 * time.Second
	backoffMultiplier = 1.6
	backoffJitter     = 0.23
)

// backoff yields the waits between attempts. The first wait is the initial value
// without jitter; each next base wait is min(previous × 1.6, max), jittered ±23 %.
type backoff struct {
	base time.Duration
	wait time.Duration
	rand func() float64
}

func newBackoff(initial time.Duration, random func() float64) *backoff {
	if random == nil {
		random = rand.Float64
	}
	return &backoff{base: initial, wait: initial, rand: random}
}

// current is the wait that follows the attempt now running.
func (b *backoff) current() time.Duration { return b.wait }

// advance moves to the wait after the next attempt.
func (b *backoff) advance() {
	next := time.Duration(float64(b.base) * backoffMultiplier)
	if next > backoffMax {
		next = backoffMax
	}
	b.base = next
	b.wait = time.Duration(float64(next) * (1 + backoffJitter*(2*b.rand()-1)))
}

// isRetryableStatus reports whether a status is in the B4 retry set: 429 and 5xx.
func isRetryableStatus(status int) bool {
	return status == 429 || (status >= 500 && status <= 599)
}
