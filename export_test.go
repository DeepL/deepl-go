package deepl

import (
	"context"
	"time"
)

// Test-only seams, compiled only into the test binary.

// DisableRetrySleepForTest replaces the backoff sleep with a no-op so retry
// tests run without waiting.
func (c *Client) DisableRetrySleepForTest() {
	c.sleep = func(ctx context.Context, _ time.Duration) error { return ctx.Err() }
}

// SetInitialBackoffForTest shortens the first backoff wait. The per-attempt
// timeout is at least this wait (B5), so timeout tests need it small.
func (c *Client) SetInitialBackoffForTest(d time.Duration) {
	c.backoffInitial = d
}

// RecordSleepsForTest makes the backoff sleep a no-op that records each
// requested duration, and pins the jitter source to r.
func (c *Client) RecordSleepsForTest(r float64) *[]time.Duration {
	var sleeps []time.Duration
	c.sleep = func(ctx context.Context, d time.Duration) error {
		sleeps = append(sleeps, d)
		return ctx.Err()
	}
	c.jitter = func() float64 { return r }
	return &sleeps
}

// FakeClockForTest makes sleeps advance a fake clock instead of waiting, and
// records each requested duration.
func (c *Client) FakeClockForTest() *[]time.Duration {
	var sleeps []time.Duration
	now := time.Unix(0, 0)
	c.now = func() time.Time { return now }
	c.sleep = func(ctx context.Context, d time.Duration) error {
		sleeps = append(sleeps, d)
		now = now.Add(d)
		return ctx.Err()
	}
	return &sleeps
}

// DisableRetrySleepForTest replaces the backoff sleep with a no-op so retry
// tests run without waiting.
func (a *AdminClient) DisableRetrySleepForTest() { a.client.DisableRetrySleepForTest() }
