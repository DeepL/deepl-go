package deepl_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	deepl "github.com/DeepLcom/deepl-go"
)

const (
	adminKeyID    = "ca7d5694-96eb-4263-a9a4-7f7e4211529e:20c2abcf-4c3c-4cd6-8ae8-8bd2a7d4da38"
	developerJSON = `{"key_id":"` + adminKeyID + `","label":"developer key prod","creation_time":"2025-07-08T08:15:29.362Z",` +
		`"deactivated_time":null,"is_deactivated":false,` +
		`"usage_limits":{"characters":5000,"speech_to_text_milliseconds":null,"speech_to_speech_milliseconds":60000}}`
	developerBareJSON = `{"key_id":"` + adminKeyID + `","is_deactivated":true}`
)

var wantDeveloperKey = deepl.DeveloperKey{
	KeyID:         adminKeyID,
	Label:         deepl.Ptr("developer key prod"),
	CreationTime:  deepl.Ptr(time.Date(2025, 7, 8, 8, 15, 29, 362_000_000, time.UTC)),
	IsDeactivated: false,
	UsageLimits: &deepl.DeveloperKeyUsageLimits{
		Characters: deepl.Ptr(int64(5000)), SpeechToSpeechMilliseconds: deepl.Ptr(int64(60000)),
	},
}

// adminFor returns an admin client pointed at s, with retry sleeps disabled.
func adminFor(t *testing.T, s *stub) *deepl.AdminClient {
	t.Helper()
	a, err := deepl.NewAdminClient("admin-key", deepl.WithServerURL(s.server.URL))
	if err != nil {
		t.Fatal(err)
	}
	a.DisableRetrySleepForTest()
	return a
}

func utcDay(y int, m time.Month, d int) *time.Time {
	t := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return &t
}

func TestNewAdminClientArgumentErrors(t *testing.T) {
	cases := map[string]struct {
		key  string
		opts []deepl.Option
	}{
		"empty key":           {"", nil},
		"blank key":           {" \t", nil},
		"relative server URL": {"k", []deepl.Option{deepl.WithServerURL("/v2")}},
		"invalid proxy":       {"k", []deepl.Option{deepl.WithProxy("proxy.local:3128")}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := deepl.NewAdminClient(tc.key, tc.opts...)
			var ae *deepl.ArgumentError
			if !errors.As(err, &ae) {
				t.Fatalf("got %v, want *ArgumentError", err)
			}
		})
	}
}

// TestNewAdminClientDefaultServer checks that the admin client uses the Pro
// server even for a key with the Free suffix (B1).
func TestNewAdminClientDefaultServer(t *testing.T) {
	var gotURL string
	hc := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		gotURL = r.URL.String()
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("[]")), Request: r}, nil
	})}
	a, err := deepl.NewAdminClient("  admin-key:fx ", deepl.WithHTTPClient(hc))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.ListDeveloperKeys(context.Background()); err != nil {
		t.Fatal(err)
	}
	if gotURL != "https://api.deepl.com/v2/admin/developer-keys" {
		t.Errorf("URL = %q", gotURL)
	}
}

func TestAdminClientAuthorizationHeader(t *testing.T) {
	s := newStub(t, ok(`[]`))
	a, err := deepl.NewAdminClient(" admin-key\n", deepl.WithServerURL(s.server.URL))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.ListDeveloperKeys(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := s.only().Header.Get("Authorization"); got != "DeepL-Auth-Key admin-key" {
		t.Errorf("Authorization = %q", got)
	}
}

func TestCreateDeveloperKey(t *testing.T) {
	cases := []struct {
		name string
		opts *deepl.CreateDeveloperKeyOptions
		body string
	}{
		{"no options", nil, `{}`},
		{"label", &deepl.CreateDeveloperKeyOptions{Label: "my key"}, `{"label":"my key"}`},
		{"extra parameters", &deepl.CreateDeveloperKeyOptions{Label: "my key", ExtraBodyParameters: map[string]any{"label": "other", "beta": nil}},
			`{"label":"other","beta":null}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, stubResponse{status: 201, body: developerJSON})
			key, err := adminFor(t, s).CreateDeveloperKey(context.Background(), tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			assertEqual(t, key, wantDeveloperKey)
			assertRequest(t, s.only(), "POST", "/v2/admin/developer-keys", "", tc.body)
		})
	}
}

// TestCreateDeveloperKeyRetriesOnlyBeforeSent checks the create phase (B4): a
// 500 after the request was sent is not retried, a 429 is.
func TestCreateDeveloperKeyRetriesOnlyBeforeSent(t *testing.T) {
	s := newStub(t, stubResponse{status: 500, body: `{"message":"boom"}`}, stubResponse{status: 201, body: developerJSON})
	_, err := adminFor(t, s).CreateDeveloperKey(context.Background(), nil)
	var de *deepl.Error
	if !errors.As(err, &de) || de.HTTPStatusCode != 500 || de.ShouldRetry {
		t.Fatalf("err = %v, want *Error with status 500 and ShouldRetry false", err)
	}
	if s.count() != 1 {
		t.Errorf("requests = %d, want 1", s.count())
	}

	s = newStub(t, stubResponse{status: 429, body: `{"message":"slow down"}`}, stubResponse{status: 201, body: developerJSON})
	if _, err := adminFor(t, s).CreateDeveloperKey(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if s.count() != 2 {
		t.Errorf("requests = %d, want 2", s.count())
	}
}

func TestListDeveloperKeys(t *testing.T) {
	s := newStub(t, ok(`[`+developerJSON+`,`+developerBareJSON+`]`))
	keys, err := adminFor(t, s).ListDeveloperKeys(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// The second key has every optional field missing.
	assertEqual(t, keys, []deepl.DeveloperKey{wantDeveloperKey, {KeyID: adminKeyID, IsDeactivated: true}})
	assertRequest(t, s.only(), "GET", "/v2/admin/developer-keys", "", "")
}

func TestDeveloperKeyTimesWithoutZoneAreUTC(t *testing.T) {
	s := newStub(t, ok(`[{"key_id":"k","creation_time":"2025-07-08T08:15:29","deactivated_time":"2025-07-09T10:00:00.5","is_deactivated":true}]`))
	keys, err := adminFor(t, s).ListDeveloperKeys(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	assertEqual(t, keys, []deepl.DeveloperKey{{
		KeyID:           "k",
		CreationTime:    deepl.Ptr(time.Date(2025, 7, 8, 8, 15, 29, 0, time.UTC)),
		DeactivatedTime: deepl.Ptr(time.Date(2025, 7, 9, 10, 0, 0, 500_000_000, time.UTC)),
		IsDeactivated:   true,
	}})
}

func TestDeveloperKeyActions(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		call func(*deepl.AdminClient) (deepl.DeveloperKey, error)
		path string
		body string
	}{
		{"deactivate by id", func(a *deepl.AdminClient) (deepl.DeveloperKey, error) {
			return a.DeactivateDeveloperKey(ctx, deepl.DeveloperKeyID(adminKeyID), nil)
		}, "/v2/admin/developer-keys/deactivate", `{"key_id":"` + adminKeyID + `"}`},
		{"deactivate by object, extra parameters", func(a *deepl.AdminClient) (deepl.DeveloperKey, error) {
			return a.DeactivateDeveloperKey(ctx, wantDeveloperKey, &deepl.DeactivateDeveloperKeyOptions{ExtraBodyParameters: map[string]any{"x": 1}})
		}, "/v2/admin/developer-keys/deactivate", `{"key_id":"` + adminKeyID + `","x":1}`},
		{"rename by pointer", func(a *deepl.AdminClient) (deepl.DeveloperKey, error) {
			return a.RenameDeveloperKey(ctx, &wantDeveloperKey, "new label", nil)
		}, "/v2/admin/developer-keys/label", `{"key_id":"` + adminKeyID + `","label":"new label"}`},
		{"rename, extra parameters", func(a *deepl.AdminClient) (deepl.DeveloperKey, error) {
			return a.RenameDeveloperKey(ctx, deepl.DeveloperKeyID(adminKeyID), "new label",
				&deepl.RenameDeveloperKeyOptions{ExtraBodyParameters: map[string]any{"label": "other"}})
		}, "/v2/admin/developer-keys/label", `{"key_id":"` + adminKeyID + `","label":"other"}`},
		{"limits: number, unlimited, unset", func(a *deepl.AdminClient) (deepl.DeveloperKey, error) {
			return a.SetDeveloperKeyUsageLimits(ctx, deepl.DeveloperKeyID(adminKeyID), deepl.DeveloperKeyUsageLimitsUpdate{
				Characters: deepl.Limit(5000), SpeechToTextMilliseconds: deepl.Unlimited(),
			}, nil)
		}, "/v2/admin/developer-keys/limits", `{"key_id":"` + adminKeyID + `","characters":5000,"speech_to_text_milliseconds":null}`},
		{"limits: zero blocks", func(a *deepl.AdminClient) (deepl.DeveloperKey, error) {
			return a.SetDeveloperKeyUsageLimits(ctx, deepl.DeveloperKeyID(adminKeyID), deepl.DeveloperKeyUsageLimitsUpdate{
				SpeechToSpeechMilliseconds: deepl.Limit(0),
			}, nil)
		}, "/v2/admin/developer-keys/limits", `{"key_id":"` + adminKeyID + `","speech_to_speech_milliseconds":0}`},
		{"limits: none set", func(a *deepl.AdminClient) (deepl.DeveloperKey, error) {
			return a.SetDeveloperKeyUsageLimits(ctx, deepl.DeveloperKeyID(adminKeyID), deepl.DeveloperKeyUsageLimitsUpdate{},
				&deepl.SetDeveloperKeyUsageLimitsOptions{ExtraBodyParameters: map[string]any{"characters": 7}})
		}, "/v2/admin/developer-keys/limits", `{"key_id":"` + adminKeyID + `","characters":7}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(developerJSON))
			key, err := tc.call(adminFor(t, s))
			if err != nil {
				t.Fatal(err)
			}
			assertEqual(t, key, wantDeveloperKey)
			assertRequest(t, s.only(), "PUT", tc.path, "", tc.body)
		})
	}
}

// TestDeveloperKeyActionsRetry checks that the PUT actions get the full retry
// set (B4), unlike the create.
func TestDeveloperKeyActionsRetry(t *testing.T) {
	s := newStub(t, stubResponse{status: 500, body: `{"message":"boom"}`}, ok(developerJSON))
	if _, err := adminFor(t, s).DeactivateDeveloperKey(context.Background(), deepl.DeveloperKeyID(adminKeyID), nil); err != nil {
		t.Fatal(err)
	}
	if s.count() != 2 {
		t.Errorf("requests = %d, want 2", s.count())
	}
}

// TestDeveloperKeyArgumentErrors covers the key argument cases of the spec;
// none sends a request.
func TestDeveloperKeyArgumentErrors(t *testing.T) {
	ctx := context.Background()
	noID := deepl.DeveloperKey{Label: deepl.Ptr("no id")}
	type call func(*deepl.AdminClient) error
	deactivate := func(k deepl.DeveloperKeyRef) call {
		return func(a *deepl.AdminClient) error { _, err := a.DeactivateDeveloperKey(ctx, k, nil); return err }
	}
	rename := func(k deepl.DeveloperKeyRef) call {
		return func(a *deepl.AdminClient) error { _, err := a.RenameDeveloperKey(ctx, k, "l", nil); return err }
	}
	limits := func(k deepl.DeveloperKeyRef) call {
		return func(a *deepl.AdminClient) error {
			_, err := a.SetDeveloperKeyUsageLimits(ctx, k, deepl.DeveloperKeyUsageLimitsUpdate{Characters: deepl.Limit(1)}, nil)
			return err
		}
	}
	cases := map[string]call{
		"Deactivate: nil key":           deactivate(nil),
		"Deactivate: empty id":          deactivate(deepl.DeveloperKeyID("")),
		"Deactivate: object without id": deactivate(noID),
		"Deactivate: nil pointer":       deactivate((*deepl.DeveloperKey)(nil)),
		"Rename: empty id":              rename(deepl.DeveloperKeyID("")),
		"Rename: object without id":     rename(&noID),
		"SetLimits: empty id":           limits(deepl.DeveloperKeyID("")),
		"SetLimits: object without id":  limits(noID),
	}
	for name, fn := range cases {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(developerJSON))
			var ae *deepl.ArgumentError
			if err := fn(adminFor(t, s)); !errors.As(err, &ae) {
				t.Fatalf("err = %v, want *ArgumentError", err)
			}
			if s.count() != 0 {
				t.Errorf("requests = %d, want 0", s.count())
			}
		})
	}
}

const usageBreakdownJSON = `{"total_characters":9619,"text_translation_characters":4892,"document_translation_characters":1,` +
	`"text_improvement_characters":4727,"speech_to_text_minutes":107.46,"speech_to_speech_minutes":3.5}`

var wantUsageBreakdown = deepl.AdminUsageBreakdown{
	TotalCharacters: 9619, TextTranslationCharacters: 4892, DocumentTranslationCharacters: 1,
	TextImprovementCharacters: 4727, SpeechToTextMinutes: 107.46, SpeechToSpeechMinutes: deepl.Ptr(3.5),
}

// The dates go out as the UTC day of the moment: local midnight in UTC+2 is
// the previous UTC day.
var (
	utcPlus2  = time.FixedZone("UTC+2", 2*60*60)
	startDate = time.Date(2025, 9, 30, 0, 0, 0, 0, utcPlus2)
	endDate   = time.Date(2025, 10, 1, 23, 0, 0, 0, time.UTC)
)

func TestGetUsageAnalytics(t *testing.T) {
	resp := `{"usage_report":{"total_usage":` + usageBreakdownJSON + `,"group_by":"key_and_day",` +
		`"start_date":"2025-09-29T00:00:00","end_date":"2025-10-01T00:00:00Z","key_usages":[],` +
		`"key_and_day_usages":[{"api_key":"dc88****3a2c","api_key_label":"Staging API Key","usage_date":"2025-09-29T00:00:00Z","usage":` + usageBreakdownJSON + `},` +
		`{"api_key":"ab12****cd34","usage":{"total_characters":1,"text_translation_characters":1,"document_translation_characters":0,"text_improvement_characters":0,"speech_to_text_minutes":0}}]}}`
	s := newStub(t, ok(resp))
	report, err := adminFor(t, s).GetUsageAnalytics(context.Background(), startDate, endDate,
		&deepl.GetUsageAnalyticsOptions{GroupBy: deepl.AdminUsageGroupByKeyAndDay})
	if err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "GET", "/v2/admin/analytics", "start_date=2025-09-29&end_date=2025-10-01&group_by=key_and_day", "")
	groupBy := deepl.AdminUsageGroupByKeyAndDay
	assertEqual(t, report, deepl.AdminUsageReport{
		TotalUsage: &wantUsageBreakdown,
		StartDate:  utcDay(2025, 9, 29),
		EndDate:    utcDay(2025, 10, 1),
		GroupBy:    &groupBy,
		KeyUsages:  []deepl.KeyUsage{},
		KeyAndDayUsages: []deepl.KeyUsage{
			{APIKey: "dc88****3a2c", APIKeyLabel: deepl.Ptr("Staging API Key"), UsageDate: utcDay(2025, 9, 29), Usage: wantUsageBreakdown},
			{APIKey: "ab12****cd34", Usage: deepl.AdminUsageBreakdown{TotalCharacters: 1, TextTranslationCharacters: 1}},
		},
	})
}

func TestGetUsageAnalyticsMinimal(t *testing.T) {
	s := newStub(t, ok(`{"usage_report":{}}`))
	report, err := adminFor(t, s).GetUsageAnalytics(context.Background(), startDate, endDate, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "GET", "/v2/admin/analytics", "start_date=2025-09-29&end_date=2025-10-01", "")
	assertEqual(t, report, deepl.AdminUsageReport{})
}

func TestGetCustomTagUsageAnalytics(t *testing.T) {
	resp := `{"custom_tag_usage_report":{"aggregate_by":"day","start_date":"2026-05-03T00:00:00","end_date":"2026-05-15T00:00:00","next_page":2,"usage":[` +
		`{"custom_tag":"tag-1","usage_date":"2026-05-04T00:00:00Z","breakdown":{"total_characters":380,"text_translation_characters":380,"text_improvement_characters":0,"speech_to_text_minutes":12.5,"speech_to_speech_minutes":4.2}},` +
		`{"custom_tag":"tag-2","breakdown":{"total_characters":5,"text_translation_characters":5,"text_improvement_characters":0,"speech_to_text_minutes":0}}]}}`
	s := newStub(t, ok(resp))
	report, err := adminFor(t, s).GetCustomTagUsageAnalytics(context.Background(), startDate, endDate,
		&deepl.GetCustomTagUsageAnalyticsOptions{AggregateBy: deepl.CustomTagUsageAggregateByDay, Page: deepl.Ptr(1)})
	if err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "GET", "/v2/admin/analytics/custom-tags", "start_date=2025-09-29&end_date=2025-10-01&aggregate_by=day&page=1", "")
	day := deepl.CustomTagUsageAggregateByDay
	assertEqual(t, report, deepl.CustomTagUsageReport{
		AggregateBy: &day,
		StartDate:   utcDay(2026, 5, 3),
		EndDate:     utcDay(2026, 5, 15),
		NextPage:    deepl.Ptr(2),
		Usage: []deepl.CustomTagUsage{
			{CustomTag: "tag-1", UsageDate: utcDay(2026, 5, 4), Breakdown: deepl.CustomTagUsageBreakdown{
				TotalCharacters: 380, TextTranslationCharacters: 380, SpeechToTextMinutes: 12.5, SpeechToSpeechMinutes: deepl.Ptr(4.2),
			}},
			{CustomTag: "tag-2", Breakdown: deepl.CustomTagUsageBreakdown{TotalCharacters: 5, TextTranslationCharacters: 5}},
		},
	})
}

func TestGetCustomTagUsageAnalyticsMinimal(t *testing.T) {
	s := newStub(t, ok(`{"custom_tag_usage_report":{"next_page":null,"usage":[]}}`))
	report, err := adminFor(t, s).GetCustomTagUsageAnalytics(context.Background(), startDate, endDate, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "GET", "/v2/admin/analytics/custom-tags", "start_date=2025-09-29&end_date=2025-10-01", "")
	assertEqual(t, report, deepl.CustomTagUsageReport{Usage: []deepl.CustomTagUsage{}})
}

func TestGetLanguagePairUsageAnalytics(t *testing.T) {
	resp := `{"language_pair_usage_report":{"group_by":["key"],"aggregate_by":"day","start_date":"2026-10-01T00:00:00","end_date":"2026-10-14T00:00:00","next_page":3,` +
		`"language_pair_usages":[{"source_language":"en","target_language":"ja","api_key":"-","api_key_label":"unknown","usage_date":"2026-10-02T00:00:00Z","usage":` + usageBreakdownJSON + `},` +
		`{"source_language":"de","target_language":"fr","usage":{"total_characters":2,"text_translation_characters":2,"document_translation_characters":0,"text_improvement_characters":0,"speech_to_text_minutes":0}}]}}`
	s := newStub(t, ok(resp))
	report, err := adminFor(t, s).GetLanguagePairUsageAnalytics(context.Background(), startDate, endDate,
		&deepl.GetLanguagePairUsageAnalyticsOptions{GroupBy: deepl.LanguagePairUsageGroupByKey, AggregateBy: deepl.CustomTagUsageAggregateByDay, Page: deepl.Ptr(2)})
	if err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "GET", "/v2/admin/analytics/language-pairs",
		"start_date=2025-09-29&end_date=2025-10-01&group_by=key&aggregate_by=day&page=2", "")
	day := deepl.CustomTagUsageAggregateByDay
	assertEqual(t, report, deepl.LanguagePairUsageReport{
		GroupBy:     []deepl.LanguagePairUsageGroupBy{deepl.LanguagePairUsageGroupByKey},
		AggregateBy: &day,
		StartDate:   utcDay(2026, 10, 1),
		EndDate:     utcDay(2026, 10, 14),
		NextPage:    deepl.Ptr(3),
		LanguagePairUsages: []deepl.LanguagePairUsage{
			{SourceLanguage: "en", TargetLanguage: "ja", APIKey: deepl.Ptr("-"), APIKeyLabel: deepl.Ptr("unknown"),
				UsageDate: utcDay(2026, 10, 2), Usage: wantUsageBreakdown},
			{SourceLanguage: "de", TargetLanguage: "fr", Usage: deepl.AdminUsageBreakdown{TotalCharacters: 2, TextTranslationCharacters: 2}},
		},
	})
}

func TestGetLanguagePairUsageAnalyticsMinimal(t *testing.T) {
	s := newStub(t, ok(`{"language_pair_usage_report":{"next_page":null,"language_pair_usages":[]}}`))
	report, err := adminFor(t, s).GetLanguagePairUsageAnalytics(context.Background(), startDate, endDate, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "GET", "/v2/admin/analytics/language-pairs", "start_date=2025-09-29&end_date=2025-10-01", "")
	assertEqual(t, report, deepl.LanguagePairUsageReport{LanguagePairUsages: []deepl.LanguagePairUsage{}})
}
