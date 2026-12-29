package deepl_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	deepl "github.com/DeepL/deepl-go/v2"
)

// suitePrefix starts the name of every resource this suite creates.
const suitePrefix = "sdktest-go-"

// staleAge is the age after which no running test still uses a resource.
const staleAge = time.Hour

// quotaRetry is how retryOnQuota waits; the offline tests replace sleep.
type quotaRetry struct {
	limit time.Duration
	sleep func(time.Duration)
}

var liveQuotaRetry = quotaRetry{limit: 3 * time.Minute, sleep: time.Sleep}

// retryOnQuota calls create until it does not fail with HTTP 456. The SDK
// pipelines share one test account with a limit on the number of stored example
// documents and translation memories, which overlapping runs reach briefly. It
// waits a random 10–30 s between attempts, for at most r.limit in total, and
// runs cleanup once before the first retry. create must not have created
// anything when it fails with HTTP 456.
func retryOnQuota[T any](r quotaRetry, create func() (T, error), cleanup func()) (T, error) {
	var waited time.Duration
	for attempt := 1; ; attempt++ {
		v, err := create()
		if !errors.Is(err, deepl.ErrQuotaExceeded) {
			return v, err
		}
		next := 10*time.Second + rand.N(20*time.Second)
		if waited+next > r.limit {
			return v, fmt.Errorf("quota still exceeded after %d attempts and %s of waiting: %w",
				attempt, waited.Round(time.Second), err)
		}
		if attempt == 1 && cleanup != nil {
			cleanup()
		}
		r.sleep(next)
		waited += next
	}
}

// isStale reports whether this suite left the resource behind.
func isStale(name string, created, now time.Time) bool {
	return strings.HasPrefix(name, suitePrefix) && !created.IsZero() && now.Sub(created) > staleAge
}

// deleteStaleExampleDocuments deletes, best effort, this suite's example
// documents that isStale selects.
func deleteStaleExampleDocuments(t *testing.T, c *deepl.Client) {
	ctx := context.Background()
	var stale []deepl.ExampleDocumentID
	for page := 0; page < 20; page++ {
		p, err := c.ListExampleDocuments(ctx, &deepl.ListExampleDocumentsOptions{Page: page, PageSize: 100})
		if err != nil {
			t.Logf("list stale example documents: %v", err)
			break
		}
		for _, d := range p.ExampleDocuments {
			if isStale(d.Name, d.CreationTime, time.Now()) {
				stale = append(stale, d.ID)
			}
		}
		if len(p.ExampleDocuments) < 100 {
			break
		}
	}
	for _, id := range stale {
		if err := c.DeleteExampleDocument(ctx, id); err != nil && !errors.Is(err, deepl.ErrNotFound) {
			t.Logf("delete stale example document %s: %v", id, err)
		}
	}
}

// deleteStaleTranslationMemories deletes, best effort, this suite's
// translation memories that isStale selects.
func deleteStaleTranslationMemories(t *testing.T, c *deepl.Client) {
	ctx := context.Background()
	var stale []deepl.TranslationMemoryID
	for page := 0; page < 20; page++ {
		p, err := c.ListTranslationMemories(ctx, &deepl.ListTranslationMemoriesOptions{Page: page, PageSize: 100})
		if err != nil {
			t.Logf("list stale translation memories: %v", err)
			break
		}
		for _, m := range p.TranslationMemories {
			if isStale(m.Name, m.CreationTime, time.Now()) {
				stale = append(stale, m.ID)
			}
		}
		if len(p.TranslationMemories) < 100 {
			break
		}
	}
	for _, id := range stale {
		if err := c.DeleteTranslationMemory(ctx, id); err != nil && !errors.Is(err, deepl.ErrNotFound) {
			t.Logf("delete stale translation memory %s: %v", id, err)
		}
	}
}

func TestRetryOnQuota(t *testing.T) {
	quota := &deepl.Error{StatusCode: 456, Message: "Quota exceeded"}
	var delays []time.Duration
	r := quotaRetry{limit: 3 * time.Minute, sleep: func(d time.Duration) { delays = append(delays, d) }}

	t.Run("retries then succeeds", func(t *testing.T) {
		delays = nil
		calls, cleanups := 0, 0
		v, err := retryOnQuota(r, func() (string, error) {
			calls++
			if calls < 3 {
				return "", quota
			}
			return "created", nil
		}, func() { cleanups++ })
		if v != "created" || err != nil || calls != 3 || cleanups != 1 || len(delays) != 2 {
			t.Fatalf("got %q, %v after %d calls, %d cleanups, delays %v", v, err, calls, cleanups, delays)
		}
		for _, d := range delays {
			if d < 10*time.Second || d > 30*time.Second {
				t.Errorf("delay %s outside 10–30 s", d)
			}
		}
	})

	t.Run("gives up", func(t *testing.T) {
		delays = nil
		calls := 0
		_, err := retryOnQuota(r, func() (int, error) { calls++; return 0, quota }, nil)
		var de *deepl.Error
		if !errors.As(err, &de) || de != quota || !strings.Contains(err.Error(), "quota still exceeded") {
			t.Fatalf("got %v, want the wrapped quota error", err)
		}
		var waited time.Duration
		for _, d := range delays {
			waited += d
		}
		if calls != len(delays)+1 || waited > r.limit || waited < r.limit-30*time.Second {
			t.Errorf("%d calls, waited %s", calls, waited)
		}
	})

	t.Run("does not retry other errors", func(t *testing.T) {
		delays = nil
		calls := 0
		other := &deepl.Error{StatusCode: 403}
		_, err := retryOnQuota(r, func() (int, error) { calls++; return 0, other }, nil)
		if err != other || calls != 1 || len(delays) != 0 {
			t.Fatalf("got %v after %d calls, delays %v", err, calls, delays)
		}
	})
}

func TestIsStale(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name    string
		created time.Time
		want    bool
	}{
		{"sdktest-go-202612281054-abc123-tm", now.Add(-61 * time.Minute), true},
		{"sdktest-go-202612281054-abc123-tm", now.Add(-59 * time.Minute), false},
		{"sdktest-go-202612281054-abc123-tm", time.Time{}, false},
		{"sdktest-java-202612281054-abc123-tm", now.Add(-10 * time.Hour), false},
		{"customer document", now.Add(-10 * time.Hour), false},
	} {
		if got := isStale(tc.name, tc.created, now); got != tc.want {
			t.Errorf("isStale(%q, %s) = %v, want %v", tc.name, tc.created, got, tc.want)
		}
	}
}
