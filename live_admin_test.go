package deepl_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	deepl "github.com/DeepL/deepl-go/v2"
)

// liveAdminClient returns an admin client for the real API from DEEPL_ADMIN_KEY,
// or skips the test when it is unset. A non-empty DEEPL_SERVER_URL overrides
// the server URL.
func liveAdminClient(t *testing.T) *deepl.AdminClient {
	t.Helper()
	key := os.Getenv("DEEPL_ADMIN_KEY")
	if key == "" {
		t.Skip("DEEPL_ADMIN_KEY not set; skipping real-API admin test")
	}
	var opts []deepl.ClientOption
	if u := os.Getenv("DEEPL_SERVER_URL"); u != "" {
		opts = append(opts, deepl.WithServerURL(u))
	}
	a, err := deepl.NewAdminClient(key, opts...)
	if err != nil {
		t.Fatalf("NewAdminClient: %v", err)
	}
	return a
}

// liveReportRange is the last week, as UTC days.
func liveReportRange() (time.Time, time.Time) {
	end := time.Now().UTC()
	return end.AddDate(0, 0, -7), end
}

func TestLiveAdminDeveloperKey(t *testing.T) {
	a := liveAdminClient(t)
	ctx := context.Background()
	key, err := a.CreateDeveloperKey(ctx, &deepl.CreateDeveloperKeyOptions{Label: runID + "-devkey"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	// Deactivation is the only way to remove a key; it is permanent.
	deactivated := false
	t.Cleanup(func() {
		if deactivated {
			return
		}
		if _, err := a.DeactivateDeveloperKey(ctx, key.ID, nil); err != nil && !errors.Is(err, deepl.ErrNotFound) {
			t.Errorf("cleanup: %v", err)
		}
	})
	if key.ID == "" || key.IsDeactivated || key.Label == nil || *key.Label != runID+"-devkey" {
		t.Fatalf("create: got %+v", key)
	}

	// A new key can be briefly invisible in the list.
	found := false
	for attempt := 0; attempt < 5 && !found; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Second)
		}
		keys, err := a.ListDeveloperKeys(ctx, nil)
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		for _, k := range keys {
			found = found || k.ID == key.ID
		}
	}
	if !found {
		t.Errorf("list does not contain %s", key.ID)
	}

	renamed, err := a.RenameDeveloperKey(ctx, key.ID, runID+"-devkey-renamed", nil)
	if err != nil || renamed.Label == nil || *renamed.Label != runID+"-devkey-renamed" {
		t.Fatalf("rename: %+v, %v", renamed, err)
	}

	limited, err := a.SetDeveloperKeyUsageLimits(ctx, deepl.DeveloperKeyID(key.ID), deepl.DeveloperKeyUsageLimitsUpdate{
		Characters: deepl.UsageLimit(5000), SpeechToTextMilliseconds: deepl.NoUsageLimit(),
	}, nil)
	if err != nil || limited.UsageLimits == nil || limited.UsageLimits.Characters == nil ||
		*limited.UsageLimits.Characters != 5000 || limited.UsageLimits.SpeechToTextMilliseconds != nil {
		t.Fatalf("set limits: %+v, %v", limited, err)
	}

	gone, err := a.DeactivateDeveloperKey(ctx, key.ID, nil)
	if err != nil || !gone.IsDeactivated {
		t.Fatalf("deactivate: %+v, %v", gone, err)
	}
	deactivated = true
}

func TestLiveAdminUsageAnalytics(t *testing.T) {
	start, end := liveReportRange()
	report, err := liveAdminClient(t).GetUsageAnalytics(context.Background(), start, end,
		&deepl.GetUsageAnalyticsOptions{GroupBy: deepl.AdminUsageGroupByKeyAndDay})
	if err != nil {
		t.Fatalf("usage analytics: %v", err)
	}
	if report.TotalUsage == nil || report.StartDate == nil || report.EndDate == nil || report.GroupBy == nil {
		t.Fatalf("got %+v", report)
	}
}

func TestLiveAdminCustomTagUsageAnalytics(t *testing.T) {
	start, end := liveReportRange()
	report, err := liveAdminClient(t).GetCustomTagUsageAnalytics(context.Background(), start, end,
		&deepl.GetCustomTagUsageAnalyticsOptions{AggregateBy: deepl.UsageAggregateByDay})
	if err != nil {
		t.Fatalf("custom tag analytics: %v", err)
	}
	if report.StartDate == nil || report.EndDate == nil || report.AggregateBy == nil || *report.AggregateBy != deepl.UsageAggregateByDay {
		t.Fatalf("got %+v", report)
	}
}

func TestLiveAdminLanguagePairUsageAnalytics(t *testing.T) {
	start, end := liveReportRange()
	report, err := liveAdminClient(t).GetLanguagePairUsageAnalytics(context.Background(), start, end,
		&deepl.GetLanguagePairUsageAnalyticsOptions{GroupBy: deepl.LanguagePairUsageGroupByKey, AggregateBy: deepl.UsageAggregateByDay})
	if err != nil {
		t.Fatalf("language pair analytics: %v", err)
	}
	if report.StartDate == nil || report.EndDate == nil {
		t.Fatalf("got %+v", report)
	}
}
