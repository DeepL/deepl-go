package deepl

import (
	"errors"
	"math"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// retryPolicy holds the canonical retry constants shared across the DeepL SDKs.
// The values mirror fixtures/index.json → retry_policy (full-jitter exponential
// backoff, base 500 ms, ×2, max 5 attempts, each delay capped at 30 s — a
// per-delay cap, not a total-time budget).
type retryPolicy struct {
	baseMS        int64
	multiplier    float64
	maxAttempts   int
	perDelayCapMS int64
}

func defaultRetryPolicy() retryPolicy {
	return retryPolicy{
		baseMS:        500,
		multiplier:    2.0,
		maxAttempts:   5,
		perDelayCapMS: 30_000,
	}
}

// isRetryable reports whether a status warrants a retry: 429 and 5xx only.
// 403/456 and other 4xx are terminal.
func isRetryable(status int) bool {
	return status == http.StatusTooManyRequests || (status >= 500 && status <= 599)
}

// computeDelay is full-jitter exponential backoff: rand(0, min(cap, base·mult^n)).
// A present Retry-After takes precedence (capped at perDelayCapMS).
func (p retryPolicy) computeDelay(attempt int, retryAfter time.Duration, hasRetryAfter bool) time.Duration {
	capDelay := time.Duration(p.perDelayCapMS) * time.Millisecond
	if hasRetryAfter {
		if retryAfter > capDelay {
			return capDelay
		}
		return retryAfter
	}
	exp := float64(p.baseMS) * math.Pow(p.multiplier, float64(attempt))
	if exp > float64(p.perDelayCapMS) {
		exp = float64(p.perDelayCapMS)
	}
	expMS := int64(exp)
	if expMS <= 0 {
		return 0
	}
	return time.Duration(rand.Int64N(expMS+1)) * time.Millisecond
}

// parseRetryAfter parses a Retry-After value (delay-seconds or HTTP-date)
// relative to now. Negative or past values are treated as absent; the
// delay-seconds path is bounded so secs×time.Second cannot overflow.
func parseRetryAfter(raw string, now time.Time) (time.Duration, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	// A week — far above any real cap, and small enough that secs×time.Second
	// cannot overflow int64 and wrap to a negative (which would silently clamp
	// to a 0 ms backoff).
	const maxSecs = int64(7 * 24 * 60 * 60)
	if secs, err := strconv.ParseInt(raw, 10, 64); err == nil {
		if secs < 0 {
			return 0, false
		}
		if secs > maxSecs {
			secs = maxSecs
		}
		return time.Duration(secs) * time.Second, true
	} else if errors.Is(err, strconv.ErrRange) && raw[0] != '-' {
		// A positive value too large for int64 — clamp rather than fall through.
		return time.Duration(maxSecs) * time.Second, true
	}
	if when, err := http.ParseTime(raw); err == nil {
		if d := when.Sub(now); d > 0 {
			return d, true
		}
	}
	return 0, false
}

// retryAfterFromResponse extracts and parses a response's Retry-After header.
func retryAfterFromResponse(resp *http.Response, now time.Time) (time.Duration, bool) {
	raw := resp.Header.Get("Retry-After")
	if raw == "" {
		return 0, false
	}
	return parseRetryAfter(raw, now)
}
