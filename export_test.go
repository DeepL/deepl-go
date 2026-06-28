package deepl

import (
	"context"
	"time"
)

// Test-only seams. This file is compiled only into the test binary (it ends in
// _test.go), so these helpers never reach consumers — the canonical Go way to
// expose internals to a black-box (deepl_test) test package.

// DisableRetrySleepForTest replaces the backoff sleep with a no-op so retry
// fixtures run without waiting.
func (c *Client) DisableRetrySleepForTest() {
	c.sleep = func(context.Context, time.Duration) error { return nil }
}

// SetClockForTest pins the client's clock, making Retry-After HTTP-date handling
// deterministic.
func (c *Client) SetClockForTest(now time.Time) {
	c.clock = func() time.Time { return now }
}

// PollDocumentForTest drives the internal poll loop directly.
func (c *Client) PollDocumentForTest(ctx context.Context, h DocumentHandle) (DocumentStatus, error) {
	return c.pollDocument(ctx, h)
}
