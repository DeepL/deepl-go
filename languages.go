package deepl

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"
)

// Language is a language usable for text translation, as returned by
// [Client.ListSourceLanguages] and [Client.ListTargetLanguages].
type Language struct {
	// Code is the language code (e.g. "EN", "DE", "PT-BR").
	Code string `json:"code"`
	// Name is the English name (e.g. "English").
	Name string `json:"name"`
	// SupportsFormality reports whether the target language honors `formality`.
	// Set on target languages only; nil on source languages.
	SupportsFormality *bool `json:"supports_formality"`
}

// LanguageResourceName is an API resource languages can be queried for (the
// `resource` query parameter). Open enum: any string is accepted.
type LanguageResourceName string

const (
	// LanguageResourceNameTranslateText and the constants below are the
	// resources the API reports; see [Client.ListLanguageResources].
	LanguageResourceNameTranslateText     LanguageResourceName = "translate_text"
	LanguageResourceNameTranslateDocument LanguageResourceName = "translate_document"
	LanguageResourceNameGlossary          LanguageResourceName = "glossary"
	LanguageResourceNameVoice             LanguageResourceName = "voice"
	LanguageResourceNameWrite             LanguageResourceName = "write"
	LanguageResourceNameStyleRules        LanguageResourceName = "style_rules"
	LanguageResourceNameTranslationMemory LanguageResourceName = "translation_memory"
)

// LanguageInclude adds languages or features to a
// [Client.ListLanguagesForResource] response. Open enum: any string is accepted.
type LanguageInclude string

const (
	// LanguageIncludeBeta includes beta languages and features;
	// LanguageIncludeExternal those that rely on external providers.
	LanguageIncludeBeta     LanguageInclude = "beta"
	LanguageIncludeExternal LanguageInclude = "external"
)

// ResourceFeature is a feature of a [LanguageResource]. An absent
// needs_*_support on the wire reads as false.
type ResourceFeature struct {
	// Name is the feature name, e.g. "formality".
	Name string `json:"name"`
	// NeedsSourceSupport reports whether the source language must support the
	// feature.
	NeedsSourceSupport bool `json:"needs_source_support"`
	// NeedsTargetSupport reports whether the target language must support the
	// feature.
	NeedsTargetSupport bool `json:"needs_target_support"`
}

// LanguageResource is an API resource with its features, keyed by feature
// name, as returned by [Client.ListLanguageResources].
type LanguageResource struct {
	// Name is the resource name.
	Name LanguageResourceName `json:"name"`
	// Features are the resource's features, keyed by feature name.
	Features map[string]ResourceFeature `json:"features"`
}

// LanguageStatus is the availability status of a language or of one of its
// features. Open enum: unknown values are kept.
type LanguageStatus string

const (
	LanguageStatusStable      LanguageStatus = "stable"
	LanguageStatusBeta        LanguageStatus = "beta"
	LanguageStatusEarlyAccess LanguageStatus = "early_access"
)

// LanguageFeature is the support of one feature for a [LanguageSupport].
type LanguageFeature struct {
	// Status is the availability status of the feature for the language.
	Status LanguageStatus `json:"status"`
}

// LanguageSupport is a language supported by a resource, as returned by
// [Client.ListLanguagesForResource].
type LanguageSupport struct {
	// Code is the language code as the API returns it (e.g. "en", "pt-BR").
	Code string `json:"lang"`
	// Name is the English name of the language.
	Name string `json:"name"`
	// Status is the availability status of the language.
	Status LanguageStatus `json:"status"`
	// UsableAsSource reports whether the language can be a source language.
	UsableAsSource bool `json:"usable_as_source"`
	// UsableAsTarget reports whether the language can be a target language.
	UsableAsTarget bool `json:"usable_as_target"`
	// Features are the language's features, keyed by feature name.
	Features map[string]LanguageFeature `json:"features"`
}

// UsageDetail is consumption against a single limit.
type UsageDetail struct {
	// Count is the amount used so far.
	Count int64 `json:"count"`
	// Limit is the allowed amount.
	Limit int64 `json:"limit"`
}

// LimitReached reports whether usage has reached or exceeded the limit
// (Count >= Limit). The API sends no flag for this; it is computed.
func (d UsageDetail) LimitReached() bool { return d.Count >= d.Limit }

// UsageProduct is the usage of one product in the current billing period.
// Every field is optional in the API and reads as its zero value when absent.
type UsageProduct struct {
	// ProductType is the product, e.g. "translate" or "write". Plain string:
	// the API may add values.
	ProductType string `json:"product_type"`
	// BillingUnit is the unit of the counts, e.g. "characters" or "minutes".
	BillingUnit string `json:"billing_unit"`
	// APIKeyUnitCount is the units used by this API key.
	APIKeyUnitCount int64 `json:"api_key_unit_count"`
	// AccountUnitCount is the units used by the whole account.
	AccountUnitCount int64 `json:"account_unit_count"`
}

// Usage is account usage for the current billing period, from GET /v2/usage.
// The API's flat count/limit pairs are grouped into details. A detail is nil
// when the account does not have it (the API sends only one of its count or
// limit, or neither); the other fields read as their zero value when absent.
type Usage struct {
	// Character is the account-wide character usage (translate and write).
	Character *UsageDetail `json:"character"`
	// APIKeyCharacter is the character usage of this API key (translate and
	// write).
	APIKeyCharacter *UsageDetail `json:"api_key_character"`
	// SpeechToTextMinutes is the speech-to-text usage in minutes.
	SpeechToTextMinutes *UsageDetail `json:"speech_to_text_minutes"`
	// SpeechToSpeechMinutes is the speech-to-speech usage in minutes.
	SpeechToSpeechMinutes *UsageDetail `json:"speech_to_speech_minutes"`
	// Products is the per-product usage; nil when absent.
	Products []UsageProduct `json:"products"`
	// StartTime is the start of the current billing period; the zero time
	// (check IsZero) when absent.
	StartTime time.Time `json:"start_time"`
	// EndTime is the end of the current billing period; the zero time (check
	// IsZero) when absent.
	EndTime time.Time `json:"end_time"`
}

// AnyCharacterLimitReached reports whether Character or APIKeyCharacter has
// reached its limit. Absent details and the speech minutes are not considered.
func (u Usage) AnyCharacterLimitReached() bool {
	return (u.Character != nil && u.Character.LimitReached()) ||
		(u.APIKeyCharacter != nil && u.APIKeyCharacter.LimitReached())
}

// usageWire is the flat wire shape of GET /v2/usage.
type usageWire struct {
	CharacterCount             *int64         `json:"character_count"`
	CharacterLimit             *int64         `json:"character_limit"`
	APIKeyCharacterCount       *int64         `json:"api_key_character_count"`
	APIKeyCharacterLimit       *int64         `json:"api_key_character_limit"`
	SpeechToTextMinutesCount   *int64         `json:"speech_to_text_minutes_count"`
	SpeechToTextMinutesLimit   *int64         `json:"speech_to_text_minutes_limit"`
	SpeechToSpeechMinutesCount *int64         `json:"speech_to_speech_minutes_count"`
	SpeechToSpeechMinutesLimit *int64         `json:"speech_to_speech_minutes_limit"`
	Products                   []UsageProduct `json:"products"`
	StartTime                  rfc3339Time    `json:"start_time"`
	EndTime                    rfc3339Time    `json:"end_time"`
}

// usage converts the flat wire object into the grouped fields.
func (w usageWire) usage() Usage {
	return Usage{
		Character:             usageDetail(w.CharacterCount, w.CharacterLimit),
		APIKeyCharacter:       usageDetail(w.APIKeyCharacterCount, w.APIKeyCharacterLimit),
		SpeechToTextMinutes:   usageDetail(w.SpeechToTextMinutesCount, w.SpeechToTextMinutesLimit),
		SpeechToSpeechMinutes: usageDetail(w.SpeechToSpeechMinutesCount, w.SpeechToSpeechMinutesLimit),
		Products:              w.Products,
		StartTime:             w.StartTime.t,
		EndTime:               w.EndTime.t,
	}
}

func usageDetail(count, limit *int64) *UsageDetail {
	if count == nil || limit == nil {
		return nil
	}
	return &UsageDetail{Count: *count, Limit: *limit}
}

// rfc3339Time reads an RFC 3339 time. A missing or null value reads as the
// zero time; any other value that is not an RFC 3339 string is an error.
type rfc3339Time struct{ t time.Time }

// UnmarshalJSON reads one timestamp.
func (r *rfc3339Time) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	r.t = t
	return err
}

// ListSourceLanguagesOptions are the optional parameters of
// [Client.ListSourceLanguages].
type ListSourceLanguagesOptions struct {
	// Include adds beta languages and features, or ones relying on external
	// providers; each value is sent as its own `include` query parameter.
	Include []LanguageInclude
}

// ListSourceLanguages returns the languages the API can translate text from,
// from GET /v3/languages?resource=translate_text. Codes are upper case
// ("EN", "PT-BR"), like [TextResult.DetectedSourceLang]. SupportsFormality is
// nil on source languages.
func (c *Client) ListSourceLanguages(ctx context.Context, opts *ListSourceLanguagesOptions, reqOpts ...RequestOption) ([]Language, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return nil, err
	}
	var include []LanguageInclude
	if opts != nil {
		include = opts.Include
	}
	langs, err := c.getLanguages(ctx, rc, languageQuery(LanguageResourceNameTranslateText, include))
	if err != nil {
		return nil, err
	}
	out := []Language{}
	for _, l := range langs {
		if l.UsableAsSource {
			out = append(out, Language{Code: strings.ToUpper(l.Code), Name: l.Name})
		}
	}
	return out, nil
}

// ListTargetLanguagesOptions are the optional parameters of
// [Client.ListTargetLanguages].
type ListTargetLanguagesOptions struct {
	// Include adds beta languages and features, or ones relying on external
	// providers; each value is sent as its own `include` query parameter.
	Include []LanguageInclude
}

// ListTargetLanguages returns the languages the API can translate text into,
// from GET /v3/languages?resource=translate_text, with SupportsFormality set
// on each. Codes are upper case, as on [Client.ListSourceLanguages].
func (c *Client) ListTargetLanguages(ctx context.Context, opts *ListTargetLanguagesOptions, reqOpts ...RequestOption) ([]Language, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return nil, err
	}
	var include []LanguageInclude
	if opts != nil {
		include = opts.Include
	}
	langs, err := c.getLanguages(ctx, rc, languageQuery(LanguageResourceNameTranslateText, include))
	if err != nil {
		return nil, err
	}
	out := []Language{}
	for _, l := range langs {
		if l.UsableAsTarget {
			_, formality := l.Features["formality"]
			out = append(out, Language{Code: strings.ToUpper(l.Code), Name: l.Name, SupportsFormality: Ptr(formality)})
		}
	}
	return out, nil
}

// ListGlossaryLanguagesOptions are the optional parameters of
// [Client.ListGlossaryLanguages].
type ListGlossaryLanguagesOptions struct {
	// Include adds beta languages and features, or ones relying on external
	// providers; each value is sent as its own `include` query parameter.
	Include []LanguageInclude
}

// ListGlossaryLanguages returns the source/target language pairs usable in
// glossaries, from GET /v3/languages?resource=glossary: every language usable
// as a source paired with every other language usable as a target. Codes are
// kept as the API returns them (lower case, like glossary dictionaries).
func (c *Client) ListGlossaryLanguages(ctx context.Context, opts *ListGlossaryLanguagesOptions, reqOpts ...RequestOption) ([]LanguagePair, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return nil, err
	}
	var include []LanguageInclude
	if opts != nil {
		include = opts.Include
	}
	langs, err := c.getLanguages(ctx, rc, languageQuery(LanguageResourceNameGlossary, include))
	if err != nil {
		return nil, err
	}
	out := []LanguagePair{}
	for _, src := range langs {
		if !src.UsableAsSource {
			continue
		}
		for _, tgt := range langs {
			if tgt.UsableAsTarget && tgt.Code != src.Code {
				out = append(out, LanguagePair{SourceLang: src.Code, TargetLang: tgt.Code})
			}
		}
	}
	return out, nil
}

// ListLanguageResourcesOptions are the optional parameters of
// [Client.ListLanguageResources]. The endpoint takes none.
type ListLanguageResourcesOptions struct{}

// ListLanguageResources returns the API resources languages can be queried for
// (GET /v3/languages/resources), with their features and whether each feature
// needs support from the source and/or target language.
func (c *Client) ListLanguageResources(ctx context.Context, opts *ListLanguageResourcesOptions, reqOpts ...RequestOption) ([]LanguageResource, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return nil, err
	}
	var wire []struct {
		Name     LanguageResourceName `json:"name"`
		Features []ResourceFeature    `json:"features"`
	}
	if err := c.get(ctx, rc, "/v3/languages/resources", nil, &wire); err != nil {
		return nil, err
	}
	out := make([]LanguageResource, len(wire))
	for i, r := range wire {
		features := make(map[string]ResourceFeature, len(r.Features))
		for _, f := range r.Features {
			features[f.Name] = f
		}
		out[i] = LanguageResource{Name: r.Name, Features: features}
	}
	return out, nil
}

// ListLanguagesForResourceOptions are the optional parameters of
// [Client.ListLanguagesForResource].
type ListLanguagesForResourceOptions struct {
	// Include adds beta languages and features, or ones relying on external
	// providers; each value is sent as its own `include` query parameter.
	Include []LanguageInclude
}

// ListLanguagesForResource returns the languages supported by resource
// (GET /v3/languages), with codes as the API returns them. An empty resource
// returns an [*ArgumentError] without sending a request.
func (c *Client) ListLanguagesForResource(ctx context.Context, resource LanguageResourceName, opts *ListLanguagesForResourceOptions, reqOpts ...RequestOption) ([]LanguageSupport, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return nil, err
	}
	if resource == "" {
		return nil, newArgumentError("resource must not be empty")
	}
	var include []LanguageInclude
	if opts != nil {
		include = opts.Include
	}
	return c.getLanguages(ctx, rc, languageQuery(resource, include))
}

// languageQuery builds the query of GET /v3/languages.
func languageQuery(resource LanguageResourceName, include []LanguageInclude) url.Values {
	q := url.Values{"resource": {string(resource)}}
	for _, inc := range include {
		q.Add("include", string(inc))
	}
	return q
}

func (c *Client) getLanguages(ctx context.Context, rc *requestConfig, q url.Values) ([]LanguageSupport, error) {
	var out []LanguageSupport
	if err := c.get(ctx, rc, "/v3/languages", q, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// GetUsage returns account usage and limits for the current billing period.
func (c *Client) GetUsage(ctx context.Context, reqOpts ...RequestOption) (Usage, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return Usage{}, err
	}
	var w usageWire
	if err := c.get(ctx, rc, "/v2/usage", nil, &w); err != nil {
		return Usage{}, err
	}
	return w.usage(), nil
}
