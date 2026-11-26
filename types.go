package deepl

import (
	"encoding/json"
	"fmt"
	"time"
)

// Ptr returns a pointer to v, for optional *bool and *int option fields.
func Ptr[T any](v T) *T { return &v }

// Formality is the target-language formality preference (the `formality`
// option). Only honored by target languages that support it. Open enum: any
// string is sent as given.
type Formality string

const (
	FormalityDefault    Formality = "default"
	FormalityMore       Formality = "more"
	FormalityLess       Formality = "less"
	FormalityPreferMore Formality = "prefer_more"
	FormalityPreferLess Formality = "prefer_less"
)

// SentenceSplittingMode controls how the engine splits input into sentences
// (the `split_sentences` option). Open enum: any string is sent as given.
type SentenceSplittingMode string

const (
	// SentenceSplittingModeAll splits on punctuation and newlines — the default ("1").
	SentenceSplittingModeAll SentenceSplittingMode = "1"
	// SentenceSplittingModeOff treats the whole input as one sentence ("0").
	SentenceSplittingModeOff SentenceSplittingMode = "0"
	// SentenceSplittingModeNoNewlines splits on punctuation only, ignoring newlines.
	SentenceSplittingModeNoNewlines SentenceSplittingMode = "nonewlines"
)

// TagHandlingMode selects which markup the engine handles (the `tag_handling`
// option). Open enum: any string is sent as given.
type TagHandlingMode string

const (
	TagHandlingModeHTML TagHandlingMode = "html"
	TagHandlingModeXML  TagHandlingMode = "xml"
)

// ModelType selects the translation model (`model_type`), and — in
// [TextResult.ModelTypeUsed] — reports which one served a response. Open enum:
// any string is sent as given and unknown response values are kept.
type ModelType string

const (
	ModelTypeQualityOptimized       ModelType = "quality_optimized"
	ModelTypePreferQualityOptimized ModelType = "prefer_quality_optimized"
	ModelTypeLatencyOptimized       ModelType = "latency_optimized"
)

// TagHandlingVersion is the tag-handling algorithm version
// (`tag_handling_version`), set on a request and echoed in
// [TextResult.TagHandlingVersion]. Open enum: unknown response values are kept.
type TagHandlingVersion string

const (
	TagHandlingVersionV1 TagHandlingVersion = "v1"
	TagHandlingVersionV2 TagHandlingVersion = "v2"
)

// WritingStyle is the desired register of a rephrased text (the `writing_style`
// rephrase option).
type WritingStyle string

const (
	WritingStyleDefault        WritingStyle = "default"
	WritingStyleSimple         WritingStyle = "simple"
	WritingStyleBusiness       WritingStyle = "business"
	WritingStyleAcademic       WritingStyle = "academic"
	WritingStyleCasual         WritingStyle = "casual"
	WritingStylePreferSimple   WritingStyle = "prefer_simple"
	WritingStylePreferBusiness WritingStyle = "prefer_business"
	WritingStylePreferAcademic WritingStyle = "prefer_academic"
	WritingStylePreferCasual   WritingStyle = "prefer_casual"
)

// WritingTone is the desired tone of a rephrased text (the `tone` rephrase
// option).
type WritingTone string

const (
	WritingToneDefault            WritingTone = "default"
	WritingToneEnthusiastic       WritingTone = "enthusiastic"
	WritingToneFriendly           WritingTone = "friendly"
	WritingToneConfident          WritingTone = "confident"
	WritingToneDiplomatic         WritingTone = "diplomatic"
	WritingTonePreferEnthusiastic WritingTone = "prefer_enthusiastic"
	WritingTonePreferFriendly     WritingTone = "prefer_friendly"
	WritingTonePreferConfident    WritingTone = "prefer_confident"
	WritingTonePreferDiplomatic   WritingTone = "prefer_diplomatic"
)

// DocumentStatusCode is the lifecycle state of a document translation. Open
// enum: unknown values are kept, and polling continues on them.
type DocumentStatusCode string

const (
	DocumentStatusCodeQueued      DocumentStatusCode = "queued"
	DocumentStatusCodeTranslating DocumentStatusCode = "translating"
	DocumentStatusCodeDone        DocumentStatusCode = "done"
	DocumentStatusCodeError       DocumentStatusCode = "error"
)

// TextResult is a single translated text from POST /v2/translate.
type TextResult struct {
	// Text is the translated text.
	Text string `json:"text"`
	// DetectedSourceLang is the source language DeepL detected.
	DetectedSourceLang string `json:"detected_source_language"`
	// BilledCharacters is the number of characters billed for this text.
	BilledCharacters int64 `json:"billed_characters"`
	// ModelTypeUsed is set only when the request set a model type.
	ModelTypeUsed *ModelType `json:"model_type_used,omitempty"`
	// TagHandlingVersion is set only when the request set tag handling.
	TagHandlingVersion *TagHandlingVersion `json:"tag_handling_version,omitempty"`
}

type translateResponse struct {
	Translations []TextResult `json:"translations"`
}

// MultilingualGlossaryRef addresses a glossary by id ([GlossaryID]) or as a
// [MultilingualGlossaryInfo].
type MultilingualGlossaryRef interface{ multilingualGlossaryID() string }

// GlossaryID is a glossary id, usable wherever a [MultilingualGlossaryRef] is
// accepted.
type GlossaryID string

func (id GlossaryID) multilingualGlossaryID() string              { return string(id) }
func (g MultilingualGlossaryInfo) multilingualGlossaryID() string { return g.GlossaryID }

// StyleRuleRef addresses a style rule list by id ([StyleRuleID]) or as a
// [StyleRule].
type StyleRuleRef interface{ styleRuleID() string }

// StyleRuleID is a style rule list id (the API's `style_id`), usable wherever a
// [StyleRuleRef] is accepted.
type StyleRuleID string

func (id StyleRuleID) styleRuleID() string { return string(id) }
func (r StyleRule) styleRuleID() string    { return r.StyleID }

// StyleProfileRef addresses a style profile by id ([StyleProfileID]).
type StyleProfileRef interface{ styleProfileID() string }

// StyleProfileID is a style profile id, usable wherever a [StyleProfileRef] is
// accepted.
type StyleProfileID string

func (id StyleProfileID) styleProfileID() string { return string(id) }

// TranslationMemoryRef addresses a translation memory by id
// ([TranslationMemoryID]) or as a [TranslationMemory].
type TranslationMemoryRef interface{ translationMemoryID() string }

// TranslationMemoryID is a translation memory id, usable wherever a
// [TranslationMemoryRef] is accepted.
type TranslationMemoryID string

func (id TranslationMemoryID) translationMemoryID() string { return string(id) }
func (m TranslationMemory) translationMemoryID() string    { return m.TranslationMemoryID }

// Language is a language usable for text translation, as returned by
// [Client.GetSourceLanguages] and [Client.GetTargetLanguages].
type Language struct {
	// Code is the language code (e.g. "EN", "DE", "PT-BR").
	Code string
	// Name is the English name (e.g. "English").
	Name string
	// SupportsFormality reports whether the target language honors `formality`.
	// Set on target languages only; nil on source languages.
	SupportsFormality *bool
}

// GlossaryLanguagePair is one source/target pair supported for glossaries.
type GlossaryLanguagePair struct {
	SourceLang string
	TargetLang string
}

// LanguageResourceName is an API resource languages can be queried for (the
// `resource` query parameter). Open enum: any string is accepted.
type LanguageResourceName string

const (
	LanguageResourceNameTranslateText     LanguageResourceName = "translate_text"
	LanguageResourceNameTranslateDocument LanguageResourceName = "translate_document"
	LanguageResourceNameGlossary          LanguageResourceName = "glossary"
	LanguageResourceNameVoice             LanguageResourceName = "voice"
	LanguageResourceNameWrite             LanguageResourceName = "write"
	LanguageResourceNameStyleRules        LanguageResourceName = "style_rules"
	LanguageResourceNameTranslationMemory LanguageResourceName = "translation_memory"
)

// LanguageInclude adds languages or features to a
// [Client.GetLanguagesForResource] response. Open enum: any string is accepted.
type LanguageInclude string

const (
	LanguageIncludeBeta     LanguageInclude = "beta"
	LanguageIncludeExternal LanguageInclude = "external"
)

// ResourceFeature is a feature of a [LanguageResource]. An absent
// needs_*_support on the wire reads as false.
type ResourceFeature struct {
	Name               string `json:"name"`
	NeedsSourceSupport bool   `json:"needs_source_support"`
	NeedsTargetSupport bool   `json:"needs_target_support"`
}

// LanguageResource is an API resource with its features, keyed by feature
// name, as returned by [Client.GetLanguageResources].
type LanguageResource struct {
	Name     LanguageResourceName
	Features map[string]ResourceFeature
}

// LanguageFeature is the support of one feature for a [LanguageSupport].
type LanguageFeature struct {
	Status string `json:"status"`
}

// LanguageSupport is a language supported by a resource, as returned by
// [Client.GetLanguagesForResource].
type LanguageSupport struct {
	// Code is the language code as the API returns it (e.g. "en", "pt-BR").
	Code           string                     `json:"lang"`
	Name           string                     `json:"name"`
	Status         string                     `json:"status"`
	UsableAsSource bool                       `json:"usable_as_source"`
	UsableAsTarget bool                       `json:"usable_as_target"`
	Features       map[string]LanguageFeature `json:"features"`
}

// WriteResult is a single improved text from POST /v2/write/rephrase or
// POST /v2/write/correct.
type WriteResult struct {
	Text                   string `json:"text"`
	DetectedSourceLanguage string `json:"detected_source_language"`
	TargetLanguage         string `json:"target_language"`
}

type writeResponse struct {
	Improvements []WriteResult `json:"improvements"`
}

// CustomInstruction is a free-text directive within a style rule list.
type CustomInstruction struct {
	ID             string  `json:"id"`
	Label          string  `json:"label"`
	Prompt         string  `json:"prompt"`
	SourceLanguage *string `json:"source_language,omitempty"`
}

// StyleRule is a style rule list (/v3/style_rules): named per-language
// formatting/spelling conventions plus optional custom instructions.
// ConfiguredRules is an open, server-defined vocabulary kept as opaque JSON.
type StyleRule struct {
	StyleID            string              `json:"style_id"`
	Name               string              `json:"name"`
	Language           string              `json:"language"`
	Version            uint64              `json:"version"`
	CreationTime       string              `json:"creation_time"`
	UpdatedTime        string              `json:"updated_time"`
	ConfiguredRules    json.RawMessage     `json:"configured_rules,omitempty"`
	CustomInstructions []CustomInstruction `json:"custom_instructions,omitempty"`
}

type styleRuleList struct {
	StyleRules []StyleRule `json:"style_rules"`
}

// TranslationMemory is a translation memory from GET /v3/translation_memories.
type TranslationMemory struct {
	TranslationMemoryID string   `json:"translation_memory_id"`
	Name                string   `json:"name"`
	SourceLanguage      string   `json:"source_language"`
	TargetLanguages     []string `json:"target_languages"`
	SegmentCount        uint64   `json:"segment_count"`
}

type translationMemoryList struct {
	TranslationMemories []TranslationMemory `json:"translation_memories"`
}

// DocumentHandle identifies an in-progress document translation. Both fields are
// needed to poll status or download the result.
//
// DocumentKey is a bearer credential (it authorizes downloading the translated
// document), so the String and GoString methods redact it — it never appears via
// fmt verbs, even though it is retained (exported) for recovery. DocumentID stays
// visible.
type DocumentHandle struct {
	DocumentID  string `json:"document_id"`
	DocumentKey string `json:"document_key"`
}

func (h DocumentHandle) String() string {
	return fmt.Sprintf("DocumentHandle{DocumentID:%q, DocumentKey:<redacted>}", h.DocumentID)
}

func (h DocumentHandle) GoString() string { return h.String() }

// DocumentStatus is the status of a document translation.
type DocumentStatus struct {
	// DocumentID identifies the document.
	DocumentID string             `json:"document_id"`
	Status     DocumentStatusCode `json:"status"`
	// SecondsRemaining is the estimated time to completion, when translating.
	SecondsRemaining *int `json:"seconds_remaining,omitempty"`
	// BilledCharacters is present once done.
	BilledCharacters *int64 `json:"billed_characters,omitempty"`
	// ErrorMessage is present when Status is DocumentStatusCodeError.
	ErrorMessage *string `json:"error_message,omitempty"`
}

// OK reports whether the translation has not failed (Status is not error); it
// is also true while queued or translating.
func (s DocumentStatus) OK() bool { return s.Status != DocumentStatusCodeError }

// Done reports whether the translation succeeded (Status is done).
func (s DocumentStatus) Done() bool { return s.Status == DocumentStatusCodeDone }

// UsageDetail is consumption against a single limit.
type UsageDetail struct {
	Count int64
	Limit int64
}

// LimitReached reports whether usage has reached or exceeded the limit
// (Count >= Limit). The API sends no flag for this; it is computed.
func (d UsageDetail) LimitReached() bool { return d.Count >= d.Limit }

// UsageProduct is the usage of one product in the current billing period.
// Every field is optional in the API and nil when absent.
type UsageProduct struct {
	// ProductType is the product, e.g. "translate" or "write". Plain string:
	// the API may add values.
	ProductType *string `json:"product_type"`
	// BillingUnit is the unit of the counts, e.g. "characters" or "minutes".
	BillingUnit *string `json:"billing_unit"`
	// APIKeyUnitCount is the units used by this API key.
	APIKeyUnitCount *int64 `json:"api_key_unit_count"`
	// AccountUnitCount is the units used by the whole account.
	AccountUnitCount *int64 `json:"account_unit_count"`
}

// Usage is account usage for the current billing period, from GET /v2/usage.
// The API's flat count/limit pairs are grouped into details. A detail is nil
// when the account does not have it (the API sends only one of its count or
// limit, or neither); the other fields are nil when absent.
type Usage struct {
	// Character is the account-wide character usage (translate and write).
	Character *UsageDetail
	// APIKeyCharacter is the character usage of this API key (translate and
	// write).
	APIKeyCharacter *UsageDetail
	// SpeechToTextMinutes is the speech-to-text usage in minutes.
	SpeechToTextMinutes *UsageDetail
	// SpeechToSpeechMinutes is the speech-to-speech usage in minutes.
	SpeechToSpeechMinutes *UsageDetail
	// Products is the per-product usage; nil when absent.
	Products []UsageProduct
	// StartTime is the start of the current billing period; nil when absent
	// or not an RFC 3339 time.
	StartTime *time.Time
	// EndTime is the end of the current billing period; nil when absent or
	// not an RFC 3339 time.
	EndTime *time.Time
}

// AnyCharacterLimitReached reports whether Character or APIKeyCharacter has
// reached its limit. Absent details and the speech minutes are not considered.
func (u Usage) AnyCharacterLimitReached() bool {
	return (u.Character != nil && u.Character.LimitReached()) ||
		(u.APIKeyCharacter != nil && u.APIKeyCharacter.LimitReached())
}

// usageWire is the flat wire shape of GET /v2/usage.
type usageWire struct {
	CharacterCount             *int64          `json:"character_count"`
	CharacterLimit             *int64          `json:"character_limit"`
	APIKeyCharacterCount       *int64          `json:"api_key_character_count"`
	APIKeyCharacterLimit       *int64          `json:"api_key_character_limit"`
	SpeechToTextMinutesCount   *int64          `json:"speech_to_text_minutes_count"`
	SpeechToTextMinutesLimit   *int64          `json:"speech_to_text_minutes_limit"`
	SpeechToSpeechMinutesCount *int64          `json:"speech_to_speech_minutes_count"`
	SpeechToSpeechMinutesLimit *int64          `json:"speech_to_speech_minutes_limit"`
	Products                   []UsageProduct  `json:"products"`
	StartTime                  json.RawMessage `json:"start_time"`
	EndTime                    json.RawMessage `json:"end_time"`
}

func (u *Usage) UnmarshalJSON(b []byte) error {
	var w usageWire
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	*u = Usage{
		Character:             usageDetail(w.CharacterCount, w.CharacterLimit),
		APIKeyCharacter:       usageDetail(w.APIKeyCharacterCount, w.APIKeyCharacterLimit),
		SpeechToTextMinutes:   usageDetail(w.SpeechToTextMinutesCount, w.SpeechToTextMinutesLimit),
		SpeechToSpeechMinutes: usageDetail(w.SpeechToSpeechMinutesCount, w.SpeechToSpeechMinutesLimit),
		Products:              w.Products,
		StartTime:             optionalTime(w.StartTime),
		EndTime:               optionalTime(w.EndTime),
	}
	return nil
}

func usageDetail(count, limit *int64) *UsageDetail {
	if count == nil || limit == nil {
		return nil
	}
	return &UsageDetail{Count: *count, Limit: *limit}
}

// optionalTime parses an RFC 3339 time tolerantly: a missing, null,
// non-string or unparseable value reads as nil.
func optionalTime(raw json.RawMessage) *time.Time {
	var str string
	if len(raw) == 0 || json.Unmarshal(raw, &str) != nil {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, str)
	if err != nil {
		return nil
	}
	return &t
}
