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
// one with [NewAdminClient] and share it.
type AdminClient struct {
	client *Client
}

// NewAdminClient constructs an [AdminClient]. It takes the same options as
// [New]. Without [WithServerURL] it uses https://api.deepl.com, whatever the
// key. It returns an [*ArgumentError] for an empty admin key, an invalid server
// or proxy URL, or an invalid option value.
func NewAdminClient(adminKey string, opts ...Option) (*AdminClient, error) {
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
	KeyID string `json:"key_id"`
	// Label is nil when absent.
	Label *string `json:"label"`
	// CreationTime is nil when absent. A time without a zone is read as UTC.
	CreationTime *time.Time `json:"creation_time"`
	// DeactivatedTime is nil when absent or null (the key is active). A time
	// without a zone is read as UTC.
	DeactivatedTime *time.Time `json:"deactivated_time"`
	IsDeactivated   bool       `json:"is_deactivated"`
	// UsageLimits is nil when absent.
	UsageLimits *DeveloperKeyUsageLimits `json:"usage_limits"`
}

func (k *DeveloperKey) UnmarshalJSON(b []byte) error {
	type plain DeveloperKey
	w := struct {
		*plain
		CreationTime    adminTime `json:"creation_time"`
		DeactivatedTime adminTime `json:"deactivated_time"`
	}{plain: (*plain)(k)}
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	k.CreationTime, k.DeactivatedTime = w.CreationTime.t, w.DeactivatedTime.t
	return nil
}

// DeveloperKeyRef is a developer key: a [DeveloperKeyID] or a [DeveloperKey].
type DeveloperKeyRef interface{ developerKeyID() string }

// DeveloperKeyID is the id of a developer key, usable as a [DeveloperKeyRef].
type DeveloperKeyID string

func (id DeveloperKeyID) developerKeyID() string { return string(id) }
func (k DeveloperKey) developerKeyID() string    { return k.KeyID }

// UsageLimitUpdate is one limit of a [DeveloperKeyUsageLimitsUpdate]. The zero
// value leaves the limit unchanged; set it with [Limit] or [Unlimited].
type UsageLimitUpdate struct {
	set       bool
	unlimited bool
	value     int64
}

// Limit sets a usage limit to n; 0 blocks that usage.
func Limit(n int64) UsageLimitUpdate { return UsageLimitUpdate{set: true, value: n} }

// Unlimited removes a usage limit (sent as null).
func Unlimited() UsageLimitUpdate { return UsageLimitUpdate{set: true, unlimited: true} }

// DeveloperKeyUsageLimitsUpdate are the limits [AdminClient.SetDeveloperKeyUsageLimits]
// changes. A zero [UsageLimitUpdate] is not sent and keeps its current value.
type DeveloperKeyUsageLimitsUpdate struct {
	Characters                 UsageLimitUpdate
	SpeechToTextMilliseconds   UsageLimitUpdate
	SpeechToSpeechMilliseconds UsageLimitUpdate
}

// AdminUsageGroupBy groups an [AdminUsageReport]. Any other string is sent as
// given.
type AdminUsageGroupBy string

const (
	AdminUsageGroupByKey       AdminUsageGroupBy = "key"
	AdminUsageGroupByKeyAndDay AdminUsageGroupBy = "key_and_day"
)

// CustomTagUsageAggregateBy aggregates a [CustomTagUsageReport] or a
// [LanguagePairUsageReport] over the whole period (the API default) or by day.
// Any other string is sent as given.
type CustomTagUsageAggregateBy string

const (
	CustomTagUsageAggregateByPeriod CustomTagUsageAggregateBy = "period"
	CustomTagUsageAggregateByDay    CustomTagUsageAggregateBy = "day"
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
	// SpeechToSpeechMinutes is nil when absent.
	SpeechToSpeechMinutes *float64 `json:"speech_to_speech_minutes"`
}

// KeyUsage is the usage of one developer key in an [AdminUsageReport].
type KeyUsage struct {
	// APIKey is the masked key.
	APIKey string `json:"api_key"`
	// APIKeyLabel is nil when absent.
	APIKeyLabel *string             `json:"api_key_label"`
	Usage       AdminUsageBreakdown `json:"usage"`
	// UsageDate is UTC midnight of the day; set only when grouped by key and day.
	UsageDate *time.Time `json:"usage_date"`
}

func (u *KeyUsage) UnmarshalJSON(b []byte) error {
	type plain KeyUsage
	w := struct {
		*plain
		UsageDate adminTime `json:"usage_date"`
	}{plain: (*plain)(u)}
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	u.UsageDate = w.UsageDate.t
	return nil
}

// AdminUsageReport is the result of [AdminClient.GetUsageAnalytics].
type AdminUsageReport struct {
	// TotalUsage is nil when absent.
	TotalUsage *AdminUsageBreakdown `json:"total_usage"`
	// StartDate and EndDate are UTC midnight of the first and last day; nil
	// when absent.
	StartDate *time.Time `json:"start_date"`
	EndDate   *time.Time `json:"end_date"`
	// GroupBy is the grouping the API applied, as it reports it; nil when
	// absent.
	GroupBy *AdminUsageGroupBy `json:"group_by"`
	// KeyUsages is set when grouped by key.
	KeyUsages []KeyUsage `json:"key_usages"`
	// KeyAndDayUsages is set when grouped by key and day.
	KeyAndDayUsages []KeyUsage `json:"key_and_day_usages"`
}

func (r *AdminUsageReport) UnmarshalJSON(b []byte) error {
	type plain AdminUsageReport
	w := struct {
		*plain
		StartDate adminTime `json:"start_date"`
		EndDate   adminTime `json:"end_date"`
	}{plain: (*plain)(r)}
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	r.StartDate, r.EndDate = w.StartDate.t, w.EndDate.t
	return nil
}

// CustomTagUsageBreakdown is the usage of one custom tag.
type CustomTagUsageBreakdown struct {
	TotalCharacters           int64   `json:"total_characters"`
	TextTranslationCharacters int64   `json:"text_translation_characters"`
	TextImprovementCharacters int64   `json:"text_improvement_characters"`
	SpeechToTextMinutes       float64 `json:"speech_to_text_minutes"`
	// SpeechToSpeechMinutes is nil when absent.
	SpeechToSpeechMinutes *float64 `json:"speech_to_speech_minutes"`
}

// CustomTagUsage is the usage of one custom tag in a [CustomTagUsageReport].
type CustomTagUsage struct {
	CustomTag string                  `json:"custom_tag"`
	Breakdown CustomTagUsageBreakdown `json:"breakdown"`
	// UsageDate is UTC midnight of the day; set only when aggregated by day.
	UsageDate *time.Time `json:"usage_date"`
}

func (u *CustomTagUsage) UnmarshalJSON(b []byte) error {
	type plain CustomTagUsage
	w := struct {
		*plain
		UsageDate adminTime `json:"usage_date"`
	}{plain: (*plain)(u)}
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	u.UsageDate = w.UsageDate.t
	return nil
}

// CustomTagUsageReport is one page of [AdminClient.GetCustomTagUsageAnalytics].
type CustomTagUsageReport struct {
	// AggregateBy is the aggregation the API applied; nil when absent.
	AggregateBy *CustomTagUsageAggregateBy `json:"aggregate_by"`
	// StartDate and EndDate are UTC midnight of the first and last day; nil
	// when absent.
	StartDate *time.Time `json:"start_date"`
	EndDate   *time.Time `json:"end_date"`
	// NextPage is the page to request next; nil on the last page.
	NextPage *int             `json:"next_page"`
	Usage    []CustomTagUsage `json:"usage"`
}

func (r *CustomTagUsageReport) UnmarshalJSON(b []byte) error {
	type plain CustomTagUsageReport
	w := struct {
		*plain
		StartDate adminTime `json:"start_date"`
		EndDate   adminTime `json:"end_date"`
	}{plain: (*plain)(r)}
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	r.StartDate, r.EndDate = w.StartDate.t, w.EndDate.t
	return nil
}

// LanguagePairUsage is the usage of one language pair in a
// [LanguagePairUsageReport].
type LanguagePairUsage struct {
	SourceLanguage string `json:"source_language"`
	TargetLanguage string `json:"target_language"`
	// APIKey is the masked key, "-" for a key no longer on the account; set
	// only when grouped by key.
	APIKey *string `json:"api_key"`
	// APIKeyLabel is "unknown" for a key no longer on the account; set only
	// when grouped by key.
	APIKeyLabel *string `json:"api_key_label"`
	// UsageDate is UTC midnight of the day; set only when aggregated by day.
	UsageDate *time.Time          `json:"usage_date"`
	Usage     AdminUsageBreakdown `json:"usage"`
}

func (u *LanguagePairUsage) UnmarshalJSON(b []byte) error {
	type plain LanguagePairUsage
	w := struct {
		*plain
		UsageDate adminTime `json:"usage_date"`
	}{plain: (*plain)(u)}
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	u.UsageDate = w.UsageDate.t
	return nil
}

// LanguagePairUsageReport is one page of
// [AdminClient.GetLanguagePairUsageAnalytics].
type LanguagePairUsageReport struct {
	// GroupBy is empty when the request had no grouping.
	GroupBy []LanguagePairUsageGroupBy `json:"group_by"`
	// AggregateBy is the aggregation the API applied; nil when absent.
	AggregateBy *CustomTagUsageAggregateBy `json:"aggregate_by"`
	// StartDate and EndDate are UTC midnight of the first and last day; nil
	// when absent.
	StartDate *time.Time `json:"start_date"`
	EndDate   *time.Time `json:"end_date"`
	// NextPage is the page to request next; nil on the last page.
	NextPage *int `json:"next_page"`
	// LanguagePairUsages is empty for accounts without language pair-level
	// data.
	LanguagePairUsages []LanguagePairUsage `json:"language_pair_usages"`
}

func (r *LanguagePairUsageReport) UnmarshalJSON(b []byte) error {
	type plain LanguagePairUsageReport
	w := struct {
		*plain
		StartDate adminTime `json:"start_date"`
		EndDate   adminTime `json:"end_date"`
	}{plain: (*plain)(r)}
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	r.StartDate, r.EndDate = w.StartDate.t, w.EndDate.t
	return nil
}

// adminTime reads an Admin API timestamp: RFC 3339, or without a zone (read
// as UTC). A missing, null or unparseable value reads as nil.
type adminTime struct{ t *time.Time }

func (a *adminTime) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) != nil {
		return nil
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999"} {
		if t, err := time.Parse(layout, s); err == nil {
			a.t = &t
			return nil
		}
	}
	return nil
}

// CreateDeveloperKeyOptions are the optional parameters of
// [AdminClient.CreateDeveloperKey].
type CreateDeveloperKeyOptions struct {
	// Label is the key's label; "" lets the API choose one ("DeepL API Key").
	Label string
	// ExtraBodyParameters are added to the request body last and replace
	// fields the SDK sets with the same key; a nil value is sent as null.
	ExtraBodyParameters map[string]any
}

// DeactivateDeveloperKeyOptions are the optional parameters of
// [AdminClient.DeactivateDeveloperKey].
type DeactivateDeveloperKeyOptions struct {
	// ExtraBodyParameters are added to the request body last and replace
	// fields the SDK sets with the same key; a nil value is sent as null.
	ExtraBodyParameters map[string]any
}

// RenameDeveloperKeyOptions are the optional parameters of
// [AdminClient.RenameDeveloperKey].
type RenameDeveloperKeyOptions struct {
	// ExtraBodyParameters are added to the request body last and replace
	// fields the SDK sets with the same key; a nil value is sent as null.
	ExtraBodyParameters map[string]any
}

// SetDeveloperKeyUsageLimitsOptions are the optional parameters of
// [AdminClient.SetDeveloperKeyUsageLimits].
type SetDeveloperKeyUsageLimitsOptions struct {
	// ExtraBodyParameters are added to the request body last and replace
	// fields the SDK sets with the same key; a nil value is sent as null.
	ExtraBodyParameters map[string]any
}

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
	AggregateBy CustomTagUsageAggregateBy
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
	AggregateBy CustomTagUsageAggregateBy
	// Page is the page to fetch, from a previous report's NextPage; nil is
	// not sent.
	Page *int
}

// developerKeyID returns the key's id, or an [*ArgumentError] for a nil key
// (also a nil *DeveloperKey) or one without an id.
func developerKeyID(key DeveloperKeyRef) (string, error) {
	if p, isPtr := key.(*DeveloperKey); isPtr && p == nil {
		key = nil
	}
	if key == nil || key.developerKeyID() == "" {
		return "", newArgumentError("key must not be empty")
	}
	return key.developerKeyID(), nil
}

// CreateDeveloperKey creates a developer key in the organization. As a create,
// it is retried only on 429 and on failures before the request was sent, so a
// retry never creates a second key.
func (a *AdminClient) CreateDeveloperKey(ctx context.Context, opts *CreateDeveloperKeyOptions) (DeveloperKey, error) {
	var body struct {
		Label string `json:"label,omitempty"`
	}
	var extra map[string]any
	if opts != nil {
		body.Label = opts.Label
		extra = opts.ExtraBodyParameters
	}
	var key DeveloperKey
	if err := a.client.sendJSON(ctx, http.MethodPost, "/v2/admin/developer-keys", body, extra, true, &key); err != nil {
		return DeveloperKey{}, err
	}
	return key, nil
}

// ListDeveloperKeys returns every developer key of the organization,
// deactivated ones included.
func (a *AdminClient) ListDeveloperKeys(ctx context.Context) ([]DeveloperKey, error) {
	var keys []DeveloperKey
	if err := a.client.get(ctx, "/v2/admin/developer-keys", nil, &keys); err != nil {
		return nil, err
	}
	return keys, nil
}

// DeactivateDeveloperKey deactivates a developer key, permanently. It returns
// an [*ArgumentError] without sending a request for a nil key or one without
// an id.
func (a *AdminClient) DeactivateDeveloperKey(ctx context.Context, key DeveloperKeyRef, opts *DeactivateDeveloperKeyOptions) (DeveloperKey, error) {
	var extra map[string]any
	if opts != nil {
		extra = opts.ExtraBodyParameters
	}
	return a.putDeveloperKey(ctx, "deactivate", key, nil, extra)
}

// RenameDeveloperKey changes the label of a developer key. It returns an
// [*ArgumentError] without sending a request for a nil key or one without an
// id.
func (a *AdminClient) RenameDeveloperKey(ctx context.Context, key DeveloperKeyRef, label string, opts *RenameDeveloperKeyOptions) (DeveloperKey, error) {
	var extra map[string]any
	if opts != nil {
		extra = opts.ExtraBodyParameters
	}
	return a.putDeveloperKey(ctx, "label", key, map[string]any{"label": label}, extra)
}

// SetDeveloperKeyUsageLimits changes the usage limits of a developer key. Only
// the limits set in limits are sent; the others keep their value. It returns an
// [*ArgumentError] without sending a request for a nil key or one without an
// id.
func (a *AdminClient) SetDeveloperKeyUsageLimits(ctx context.Context, key DeveloperKeyRef, limits DeveloperKeyUsageLimitsUpdate, opts *SetDeveloperKeyUsageLimitsOptions) (DeveloperKey, error) {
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
	var extra map[string]any
	if opts != nil {
		extra = opts.ExtraBodyParameters
	}
	return a.putDeveloperKey(ctx, "limits", key, fields, extra)
}

// putDeveloperKey sends one of the developer key actions: key_id plus fields.
func (a *AdminClient) putDeveloperKey(ctx context.Context, action string, key DeveloperKeyRef, fields, extra map[string]any) (DeveloperKey, error) {
	id, err := developerKeyID(key)
	if err != nil {
		return DeveloperKey{}, err
	}
	body := map[string]any{"key_id": id}
	for k, v := range fields {
		body[k] = v
	}
	var out DeveloperKey
	if err := a.client.sendJSON(ctx, http.MethodPut, "/v2/admin/developer-keys/"+action, body, extra, false, &out); err != nil {
		return DeveloperKey{}, err
	}
	return out, nil
}

// adminDate formats t as the UTC calendar day of that moment.
func adminDate(t time.Time) string { return t.UTC().Format("2006-01-02") }

func dateRange(startDate, endDate time.Time) url.Values {
	return url.Values{"start_date": {adminDate(startDate)}, "end_date": {adminDate(endDate)}}
}

// GetUsageAnalytics returns the organization's usage from startDate to endDate,
// both included. Each date is sent as the UTC calendar day of that moment, so
// local midnight in UTC+2 (2026-10-20T00:00+02:00) is sent as 2026-10-19; use
// UTC midnight (time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)) for a calendar
// day. The API requires endDate after startDate and at most 366 days later.
func (a *AdminClient) GetUsageAnalytics(ctx context.Context, startDate, endDate time.Time, opts *GetUsageAnalyticsOptions) (AdminUsageReport, error) {
	q := dateRange(startDate, endDate)
	if opts != nil && opts.GroupBy != "" {
		q.Set("group_by", string(opts.GroupBy))
	}
	var w struct {
		UsageReport AdminUsageReport `json:"usage_report"`
	}
	if err := a.client.get(ctx, "/v2/admin/analytics", q, &w); err != nil {
		return AdminUsageReport{}, err
	}
	return w.UsageReport, nil
}

// GetCustomTagUsageAnalytics returns one page of the usage per custom tag from
// startDate to endDate, both included; pass a report's NextPage as Page for
// the following page. Dates are sent as in [AdminClient.GetUsageAnalytics].
func (a *AdminClient) GetCustomTagUsageAnalytics(ctx context.Context, startDate, endDate time.Time, opts *GetCustomTagUsageAnalyticsOptions) (CustomTagUsageReport, error) {
	q := dateRange(startDate, endDate)
	if opts != nil {
		if opts.AggregateBy != "" {
			q.Set("aggregate_by", string(opts.AggregateBy))
		}
		if opts.Page != nil {
			q.Set("page", strconv.Itoa(*opts.Page))
		}
	}
	var w struct {
		Report CustomTagUsageReport `json:"custom_tag_usage_report"`
	}
	if err := a.client.get(ctx, "/v2/admin/analytics/custom-tags", q, &w); err != nil {
		return CustomTagUsageReport{}, err
	}
	return w.Report, nil
}

// GetLanguagePairUsageAnalytics returns one page of the usage per source and
// target language pair from startDate to endDate, both included; pass a
// report's NextPage as Page for the following page. Dates are sent as in
// [AdminClient.GetUsageAnalytics]. Accounts without language pair-level data
// get an empty report.
func (a *AdminClient) GetLanguagePairUsageAnalytics(ctx context.Context, startDate, endDate time.Time, opts *GetLanguagePairUsageAnalyticsOptions) (LanguagePairUsageReport, error) {
	q := dateRange(startDate, endDate)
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
		Report LanguagePairUsageReport `json:"language_pair_usage_report"`
	}
	if err := a.client.get(ctx, "/v2/admin/analytics/language-pairs", q, &w); err != nil {
		return LanguagePairUsageReport{}, err
	}
	return w.Report, nil
}
