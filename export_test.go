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

// PollDocumentForTest drives the internal poll loop directly.
func (c *Client) PollDocumentForTest(ctx context.Context, h DocumentHandle) (DocumentStatus, error) {
	return c.pollDocument(ctx, h)
}
