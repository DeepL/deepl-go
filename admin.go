package deepl

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// AdminClient is a client for the DeepL Admin API: it manages the developer
// keys of an organization and reads its usage analytics. It needs an admin key,
// which cannot be used for translation. It is safe for concurrent use; create
// one with [NewAdminClient] and share it. The zero AdminClient is not usable.
type AdminClient struct {
	client *Client
}

// NewAdminClient constructs an [AdminClient]. It takes the same options as
// [New]. Without [WithServerURL] it uses https://api.deepl.com, whatever the
// key. It returns an [*ArgumentError] for an empty admin key, an invalid server
// or proxy URL, or an invalid option value.
func NewAdminClient(adminKey string, opts ...ClientOption) (*AdminClient, error) {
	c, err := newClient(adminKey, "admin key", func(string) string { return proServerURL }, opts)
	if err != nil {
		return nil, err
	}
	return &AdminClient{client: c}, nil
}

// DeveloperKeyUsageLimits are the usage limits of a developer key. A nil limit
// means unlimited; 0 blocks that usage.
type DeveloperKeyUsageLimits struct {
	Characters                 *int64 `json:"characters"`
	SpeechToTextMilliseconds   *int64 `json:"speech_to_text_milliseconds"`
	SpeechToSpeechMilliseconds *int64 `json:"speech_to_speech_milliseconds"`
}

// DeveloperKey is a developer (API) key of the organization.
type DeveloperKey struct {
	ID DeveloperKeyID `json:"key_id"`
	// Label is "" when absent.
	Label string `json:"label"`
	// CreationTime is the zero time when absent. A time without a zone is read
	// as UTC.
	CreationTime time.Time `json:"creation_time"`
	// DeactivatedTime is the zero time while the key is active. A time without
	// a zone is read as UTC.
	DeactivatedTime time.Time `json:"deactivated_time"`
	IsDeactivated   bool      `json:"is_deactivated"`
	// UsageLimits are the key's limits; every limit is nil (unlimited) when
	// absent.
	UsageLimits DeveloperKeyUsageLimits `json:"usage_limits"`
}

// UsageLimitUpdate is one limit of a [DeveloperKeyUsageLimitsUpdate]. The zero
// value leaves the limit unchanged; set it with [UsageLimit] or [NoUsageLimit].
type UsageLimitUpdate struct {
	set       bool
	unlimited bool
	value     int64
}

// UsageLimit sets a usage limit to n; 0 blocks that usage.
func UsageLimit(n int64) UsageLimitUpdate { return UsageLimitUpdate{set: true, value: n} }

// NoUsageLimit removes a usage limit (sent as null).
func NoUsageLimit() UsageLimitUpdate { return UsageLimitUpdate{set: true, unlimited: true} }

// DeveloperKeyUsageLimitsUpdate are the limits [AdminClient.SetDeveloperKeyUsageLimits]
// changes. A zero [UsageLimitUpdate] is not sent and keeps its current value.
type DeveloperKeyUsageLimitsUpdate struct {
	// Characters limits the characters translated per period.
	Characters UsageLimitUpdate
	// SpeechToTextMilliseconds limits speech-to-text usage in milliseconds.
	SpeechToTextMilliseconds UsageLimitUpdate
	// SpeechToSpeechMilliseconds limits speech-to-speech usage in milliseconds.
	SpeechToSpeechMilliseconds UsageLimitUpdate
}

// AdminUsageGroupBy groups an [AdminUsageReport]. Any other string is sent as
// given.
type AdminUsageGroupBy string

const (
	AdminUsageGroupByKey       AdminUsageGroupBy = "key"
	AdminUsageGroupByKeyAndDay AdminUsageGroupBy = "key_and_day"
)

// UsageAggregateBy aggregates a [CustomTagUsageReport] or a
// [LanguagePairUsageReport] over the whole period (the API default) or by day.
// Any other string is sent as given.
type UsageAggregateBy string

const (
	UsageAggregateByPeriod UsageAggregateBy = "period"
	UsageAggregateByDay    UsageAggregateBy = "day"
)

// LanguagePairUsageGroupBy groups a [LanguagePairUsageReport]. Any other string
// is sent as given.
type LanguagePairUsageGroupBy string

const LanguagePairUsageGroupByKey LanguagePairUsageGroupBy = "key"

// AdminUsageBreakdown is the usage of an organization, a key or a language
// pair.
type AdminUsageBreakdown struct {
	TotalCharacters               int64   `json:"total_characters"`
	TextTranslationCharacters     int64   `json:"text_translation_characters"`
	DocumentTranslationCharacters int64   `json:"document_translation_characters"`
	TextImprovementCharacters     int64   `json:"text_improvement_characters"`
	SpeechToTextMinutes           float64 `json:"speech_to_text_minutes"`
	// SpeechToSpeechMinutes is 0 when absent.
	SpeechToSpeechMinutes float64 `json:"speech_to_speech_minutes"`
}

// KeyUsage is the usage of one developer key in an [AdminUsageReport].
type KeyUsage struct {
	// APIKey is the masked key.
	APIKey string `json:"api_key"`
	// APIKeyLabel is "" when absent.
	APIKeyLabel string              `json:"api_key_label"`
	Usage       AdminUsageBreakdown `json:"usage"`
	// UsageDate is UTC midnight of the day; the zero time unless grouped by
	// key and day.
	UsageDate time.Time `json:"usage_date"`
}

// AdminUsageReport is the result of [AdminClient.GetUsageAnalytics].
type AdminUsageReport struct {
	// TotalUsage is the usage of the whole organization; zero when absent.
	TotalUsage AdminUsageBreakdown `json:"total_usage"`
	// StartDate and EndDate are UTC midnight of the first and last day; the
	// zero time when absent.
	StartDate time.Time `json:"start_date"`
	EndDate   time.Time `json:"end_date"`
	// GroupBy is the grouping the API applied, as it reports it; "" when
	// absent.
	GroupBy AdminUsageGroupBy `json:"group_by"`
	// KeyUsages is set when grouped by key.
	KeyUsages []KeyUsage `json:"key_usages"`
	// KeyAndDayUsages is set when grouped by key and day.
	KeyAndDayUsages []KeyUsage `json:"key_and_day_usages"`
}

// CustomTagUsageBreakdown is the usage of one custom tag.
type CustomTagUsageBreakdown struct {
	TotalCharacters           int64   `json:"total_characters"`
	TextTranslationCharacters int64   `json:"text_translation_characters"`
	TextImprovementCharacters int64   `json:"text_improvement_characters"`
	SpeechToTextMinutes       float64 `json:"speech_to_text_minutes"`
	// SpeechToSpeechMinutes is 0 when absent.
	SpeechToSpeechMinutes float64 `json:"speech_to_speech_minutes"`
}

// CustomTagUsage is the usage of one custom tag in a [CustomTagUsageReport].
type CustomTagUsage struct {
	CustomTag string                  `json:"custom_tag"`
	Breakdown CustomTagUsageBreakdown `json:"breakdown"`
	// UsageDate is UTC midnight of the day; the zero time unless aggregated by
	// day.
	UsageDate time.Time `json:"usage_date"`
}

// CustomTagUsageReport is one page of [AdminClient.GetCustomTagUsageAnalytics].
type CustomTagUsageReport struct {
	// AggregateBy is the aggregation the API applied; "" when absent.
	AggregateBy UsageAggregateBy `json:"aggregate_by"`
	// StartDate and EndDate are UTC midnight of the first and last day; the
	// zero time when absent.
	StartDate time.Time `json:"start_date"`
	EndDate   time.Time `json:"end_date"`
	// NextPage is the page to request next; nil on the last page.
	NextPage *int             `json:"next_page"`
	Usage    []CustomTagUsage `json:"usage"`
}

// LanguagePairUsage is the usage of one language pair in a
// [LanguagePairUsageReport].
type LanguagePairUsage struct {
	SourceLang string `json:"source_language"`
	TargetLang string `json:"target_language"`
	// APIKey is the masked key, "-" for a key no longer on the account; ""
	// unless grouped by key.
	APIKey string `json:"api_key"`
	// APIKeyLabel is "unknown" for a key no longer on the account; "" unless
	// grouped by key.
	APIKeyLabel string `json:"api_key_label"`
	// UsageDate is UTC midnight of the day; the zero time unless aggregated by
	// day.
	UsageDate time.Time           `json:"usage_date"`
	Usage     AdminUsageBreakdown `json:"usage"`
}

// LanguagePairUsageReport is one page of
// [AdminClient.GetLanguagePairUsageAnalytics].
type LanguagePairUsageReport struct {
	// GroupBy is empty when the request had no grouping.
	GroupBy []LanguagePairUsageGroupBy `json:"group_by"`
	// AggregateBy is the aggregation the API applied; "" when absent.
	AggregateBy UsageAggregateBy `json:"aggregate_by"`
	// StartDate and EndDate are UTC midnight of the first and last day; the
	// zero time when absent.
	StartDate time.Time `json:"start_date"`
	EndDate   time.Time `json:"end_date"`
	// NextPage is the page to request next; nil on the last page.
	NextPage *int `json:"next_page"`
	// LanguagePairUsages is empty for accounts without language pair-level
	// data.
	LanguagePairUsages []LanguagePairUsage `json:"language_pair_usages"`
}

// The wire types read the API's timestamps, which may carry no zone and are
// then read as UTC. The exported models carry no UnmarshalJSON, so they
// round-trip through encoding/json.

type developerKeyWire struct {
	DeveloperKey
	CreationTime    adminTime `json:"creation_time"`
	DeactivatedTime adminTime `json:"deactivated_time"`
}

func (w developerKeyWire) value() DeveloperKey {
	k := w.DeveloperKey
	k.CreationTime, k.DeactivatedTime = w.CreationTime.t, w.DeactivatedTime.t
	return k
}

type keyUsageWire struct {
	KeyUsage
	UsageDate adminTime `json:"usage_date"`
}

func (w keyUsageWire) value() KeyUsage {
	u := w.KeyUsage
	u.UsageDate = w.UsageDate.t
	return u
}

type adminUsageReportWire struct {
	AdminUsageReport
	StartDate       adminTime      `json:"start_date"`
	EndDate         adminTime      `json:"end_date"`
	KeyUsages       []keyUsageWire `json:"key_usages"`
	KeyAndDayUsages []keyUsageWire `json:"key_and_day_usages"`
}

func (w adminUsageReportWire) value() AdminUsageReport {
	r := w.AdminUsageReport
	r.StartDate, r.EndDate = w.StartDate.t, w.EndDate.t
	r.KeyUsages = mapSlice(w.KeyUsages, keyUsageWire.value)
	r.KeyAndDayUsages = mapSlice(w.KeyAndDayUsages, keyUsageWire.value)
	return r
}

type customTagUsageWire struct {
	CustomTagUsage
	UsageDate adminTime `json:"usage_date"`
}

func (w customTagUsageWire) value() CustomTagUsage {
	u := w.CustomTagUsage
	u.UsageDate = w.UsageDate.t
	return u
}

type customTagUsageReportWire struct {
	CustomTagUsageReport
	StartDate adminTime            `json:"start_date"`
	EndDate   adminTime            `json:"end_date"`
	Usage     []customTagUsageWire `json:"usage"`
}

func (w customTagUsageReportWire) value() CustomTagUsageReport {
	r := w.CustomTagUsageReport
	r.StartDate, r.EndDate = w.StartDate.t, w.EndDate.t
	r.Usage = mapSlice(w.Usage, customTagUsageWire.value)
	return r
}

type languagePairUsageWire struct {
	LanguagePairUsage
	UsageDate adminTime `json:"usage_date"`
}

func (w languagePairUsageWire) value() LanguagePairUsage {
	u := w.LanguagePairUsage
	u.UsageDate = w.UsageDate.t
	return u
}

type languagePairUsageReportWire struct {
	LanguagePairUsageReport
	StartDate          adminTime               `json:"start_date"`
	EndDate            adminTime               `json:"end_date"`
	LanguagePairUsages []languagePairUsageWire `json:"language_pair_usages"`
}

func (w languagePairUsageReportWire) value() LanguagePairUsageReport {
	r := w.LanguagePairUsageReport
	r.StartDate, r.EndDate = w.StartDate.t, w.EndDate.t
	r.LanguagePairUsages = mapSlice(w.LanguagePairUsages, languagePairUsageWire.value)
	return r
}

// mapSlice converts a decoded slice, keeping nil (absent or null) apart from
// empty.
func mapSlice[W, T any](in []W, f func(W) T) []T {
	if in == nil {
		return nil
	}
	out := make([]T, len(in))
	for i, w := range in {
		out[i] = f(w)
	}
	return out
}

// adminTime reads an Admin API timestamp: RFC 3339, without a zone (read as
// UTC), or a date only (UTC midnight). A missing or null value reads as the
// zero time; any other value that is not such a timestamp is an error.
type adminTime struct{ t time.Time }

// UnmarshalJSON reads one timestamp.
func (a *adminTime) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	var last error
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999", "2006-01-02"} {
		t, err := time.Parse(layout, s)
		if err == nil {
			a.t = t
			return nil
		}
		last = err
	}
	return last
}

// CreateDeveloperKeyOptions are the optional parameters of
// [AdminClient.CreateDeveloperKey].
type CreateDeveloperKeyOptions struct {
	// Label is the key's label; "" lets the API choose one ("DeepL API Key").
	Label string
}

// DeactivateDeveloperKeyOptions are the optional parameters of
// [AdminClient.DeactivateDeveloperKey].
type DeactivateDeveloperKeyOptions struct{}

// RenameDeveloperKeyOptions are the optional parameters of
// [AdminClient.RenameDeveloperKey].
type RenameDeveloperKeyOptions struct{}

// SetDeveloperKeyUsageLimitsOptions are the optional parameters of
// [AdminClient.SetDeveloperKeyUsageLimits].
type SetDeveloperKeyUsageLimitsOptions struct{}

// GetUsageAnalyticsOptions are the optional parameters of
// [AdminClient.GetUsageAnalytics].
type GetUsageAnalyticsOptions struct {
	// GroupBy groups the usage by key or by key and day; "" is not sent.
	GroupBy AdminUsageGroupBy
}

// GetCustomTagUsageAnalyticsOptions are the optional parameters of
// [AdminClient.GetCustomTagUsageAnalytics].
type GetCustomTagUsageAnalyticsOptions struct {
	// AggregateBy aggregates over the whole period or by day; "" is not sent.
	AggregateBy UsageAggregateBy
	// Page is the page to fetch, from a previous report's NextPage; nil is
	// not sent.
	Page *int
}

// GetLanguagePairUsageAnalyticsOptions are the optional parameters of
// [AdminClient.GetLanguagePairUsageAnalytics].
type GetLanguagePairUsageAnalyticsOptions struct {
	// GroupBy groups the usage by key; "" is not sent.
	GroupBy LanguagePairUsageGroupBy
	// AggregateBy aggregates over the whole period or by day; "" is not sent.
	AggregateBy UsageAggregateBy
	// Page is the page to fetch, from a previous report's NextPage; nil is
	// not sent.
	Page *int
}

// developerKeyID checks the key id: an empty one is an [*ArgumentError].
func developerKeyID(id DeveloperKeyID) (string, error) {
	if id == "" {
		return "", newArgumentError("key id must not be empty")
	}
	return string(id), nil
}

// CreateDeveloperKey creates a developer key in the organization. As a create,
// it is retried only on 429 and on failures before the request was sent, so a
// retry never creates a second key.
func (a *AdminClient) CreateDeveloperKey(ctx context.Context, opts *CreateDeveloperKeyOptions, reqOpts ...RequestOption) (DeveloperKey, error) {
	rc, err := a.client.newRequestConfig(reqOpts)
	if err != nil {
		return DeveloperKey{}, err
	}
	var body struct {
		Label string `json:"label,omitempty"`
	}
	if opts != nil {
		body.Label = opts.Label
	}
	var key developerKeyWire
	if err := a.client.sendJSON(ctx, rc, http.MethodPost, "/v2/admin/developer-keys", body, true, &key); err != nil {
		return DeveloperKey{}, err
	}
	return key.value(), nil
}

// ListDeveloperKeysOptions are the optional parameters of
// [AdminClient.ListDeveloperKeys].
type ListDeveloperKeysOptions struct{}

// ListDeveloperKeys returns every developer key of the organization,
// deactivated ones included.
func (a *AdminClient) ListDeveloperKeys(ctx context.Context, opts *ListDeveloperKeysOptions, reqOpts ...RequestOption) ([]DeveloperKey, error) {
	rc, err := a.client.newRequestConfig(reqOpts)
	if err != nil {
		return nil, err
	}
	var keys []developerKeyWire
	if err := a.client.get(ctx, rc, "/v2/admin/developer-keys", nil, &keys); err != nil {
		return nil, err
	}
	return mapSlice(keys, developerKeyWire.value), nil
}

// DeactivateDeveloperKey deactivates a developer key, permanently. It returns
// an [*ArgumentError] without sending a request for an empty id.
func (a *AdminClient) DeactivateDeveloperKey(ctx context.Context, id DeveloperKeyID, opts *DeactivateDeveloperKeyOptions, reqOpts ...RequestOption) (DeveloperKey, error) {
	rc, err := a.client.newRequestConfig(reqOpts)
	if err != nil {
		return DeveloperKey{}, err
	}
	return a.putDeveloperKey(ctx, rc, "deactivate", id, nil)
}

// RenameDeveloperKey changes the label of a developer key. It returns an
// [*ArgumentError] without sending a request for an empty id or label.
func (a *AdminClient) RenameDeveloperKey(ctx context.Context, id DeveloperKeyID, label string, opts *RenameDeveloperKeyOptions, reqOpts ...RequestOption) (DeveloperKey, error) {
	rc, err := a.client.newRequestConfig(reqOpts)
	if err != nil {
		return DeveloperKey{}, err
	}
	if label == "" {
		return DeveloperKey{}, newArgumentError("label must not be empty")
	}
	return a.putDeveloperKey(ctx, rc, "label", id, map[string]any{"label": label})
}

// SetDeveloperKeyUsageLimits changes the usage limits of a developer key. Only
// the limits set in limits are sent; the others keep their value. It returns an
// [*ArgumentError] without sending a request for an empty id.
func (a *AdminClient) SetDeveloperKeyUsageLimits(ctx context.Context, id DeveloperKeyID, limits DeveloperKeyUsageLimitsUpdate, opts *SetDeveloperKeyUsageLimitsOptions, reqOpts ...RequestOption) (DeveloperKey, error) {
	rc, err := a.client.newRequestConfig(reqOpts)
	if err != nil {
		return DeveloperKey{}, err
	}
	fields := map[string]any{}
	for name, l := range map[string]UsageLimitUpdate{
		"characters":                    limits.Characters,
		"speech_to_text_milliseconds":   limits.SpeechToTextMilliseconds,
		"speech_to_speech_milliseconds": limits.SpeechToSpeechMilliseconds,
	} {
		switch {
		case !l.set:
		case l.unlimited:
			fields[name] = nil
		default:
			fields[name] = l.value
		}
	}
	return a.putDeveloperKey(ctx, rc, "limits", id, fields)
}

// putDeveloperKey sends one of the developer key actions: key_id plus fields.
func (a *AdminClient) putDeveloperKey(ctx context.Context, rc *requestConfig, action string, keyID DeveloperKeyID, fields map[string]any) (DeveloperKey, error) {
	id, err := developerKeyID(keyID)
	if err != nil {
		return DeveloperKey{}, err
	}
	body := map[string]any{"key_id": id}
	for k, v := range fields {
		body[k] = v
	}
	var out developerKeyWire
	if err := a.client.sendJSON(ctx, rc, http.MethodPut, "/v2/admin/developer-keys/"+action, body, false, &out); err != nil {
		return DeveloperKey{}, err
	}
	return out.value(), nil
}

// adminDate formats t as the UTC calendar day of that moment.
func adminDate(t time.Time) string { return t.UTC().Format("2006-01-02") }

// dateRange encodes the range, rejecting an end day before the start day.
func dateRange(startDate, endDate time.Time) (url.Values, error) {
	start, end := adminDate(startDate), adminDate(endDate)
	if end < start {
		return nil, newArgumentError("end date must not be before start date")
	}
	return url.Values{"start_date": {start}, "end_date": {end}}, nil
}

// GetUsageAnalytics returns the organization's usage from startDate to endDate,
// both included. An end day before the start day is an [*ArgumentError]. Each date is sent as the UTC calendar day of that moment, so
// local midnight in UTC+2 (2026-10-20T00:00+02:00) is sent as 2026-10-19; use
// UTC midnight (time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)) for a calendar
// day. The API requires endDate after startDate and at most 366 days later.
func (a *AdminClient) GetUsageAnalytics(ctx context.Context, startDate, endDate time.Time, opts *GetUsageAnalyticsOptions, reqOpts ...RequestOption) (AdminUsageReport, error) {
	rc, err := a.client.newRequestConfig(reqOpts)
	if err != nil {
		return AdminUsageReport{}, err
	}
	q, err := dateRange(startDate, endDate)
	if err != nil {
		return AdminUsageReport{}, err
	}
	if opts != nil && opts.GroupBy != "" {
		q.Set("group_by", string(opts.GroupBy))
	}
	var w struct {
		UsageReport adminUsageReportWire `json:"usage_report"`
	}
	if err := a.client.get(ctx, rc, "/v2/admin/analytics", q, &w); err != nil {
		return AdminUsageReport{}, err
	}
	return w.UsageReport.value(), nil
}

// GetCustomTagUsageAnalytics returns one page of the usage per custom tag from
// startDate to endDate, both included; pass a report's NextPage as Page for
// the following page. Dates are sent as in [AdminClient.GetUsageAnalytics].
func (a *AdminClient) GetCustomTagUsageAnalytics(ctx context.Context, startDate, endDate time.Time, opts *GetCustomTagUsageAnalyticsOptions, reqOpts ...RequestOption) (CustomTagUsageReport, error) {
	rc, err := a.client.newRequestConfig(reqOpts)
	if err != nil {
		return CustomTagUsageReport{}, err
	}
	q, err := dateRange(startDate, endDate)
	if err != nil {
		return CustomTagUsageReport{}, err
	}
	if opts != nil {
		if opts.AggregateBy != "" {
			q.Set("aggregate_by", string(opts.AggregateBy))
		}
		if opts.Page != nil {
			q.Set("page", strconv.Itoa(*opts.Page))
		}
	}
	var w struct {
		Report customTagUsageReportWire `json:"custom_tag_usage_report"`
	}
	if err := a.client.get(ctx, rc, "/v2/admin/analytics/custom-tags", q, &w); err != nil {
		return CustomTagUsageReport{}, err
	}
	return w.Report.value(), nil
}

// GetLanguagePairUsageAnalytics returns one page of the usage per source and
// target language pair from startDate to endDate, both included; pass a
// report's NextPage as Page for the following page. Dates are sent as in
// [AdminClient.GetUsageAnalytics]. Accounts without language pair-level data
// get an empty report.
func (a *AdminClient) GetLanguagePairUsageAnalytics(ctx context.Context, startDate, endDate time.Time, opts *GetLanguagePairUsageAnalyticsOptions, reqOpts ...RequestOption) (LanguagePairUsageReport, error) {
	rc, err := a.client.newRequestConfig(reqOpts)
	if err != nil {
		return LanguagePairUsageReport{}, err
	}
	q, err := dateRange(startDate, endDate)
	if err != nil {
		return LanguagePairUsageReport{}, err
	}
	if opts != nil {
		if opts.GroupBy != "" {
			q.Set("group_by", string(opts.GroupBy))
		}
		if opts.AggregateBy != "" {
			q.Set("aggregate_by", string(opts.AggregateBy))
		}
		if opts.Page != nil {
			q.Set("page", strconv.Itoa(*opts.Page))
		}
	}
	var w struct {
		Report languagePairUsageReportWire `json:"language_pair_usage_report"`
	}
	if err := a.client.get(ctx, rc, "/v2/admin/analytics/language-pairs", q, &w); err != nil {
		return LanguagePairUsageReport{}, err
	}
	return w.Report.value(), nil
}
