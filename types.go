package deepl

import (
	"encoding/json"
	"fmt"
)

// Formality is the target-language formality preference (the `formality`
// option). Only honored by target languages that support it.
type Formality string

const (
	FormalityDefault    Formality = "default"
	FormalityMore       Formality = "more"
	FormalityLess       Formality = "less"
	FormalityPreferMore Formality = "prefer_more"
	FormalityPreferLess Formality = "prefer_less"
)

// SplitSentences controls how the engine splits input into sentences (the
// `split_sentences` option).
type SplitSentences string

const (
	// SplitSentencesNone treats the whole input as one sentence ("0").
	SplitSentencesNone SplitSentences = "0"
	// SplitSentencesAll splits on punctuation and newlines — the default ("1").
	SplitSentencesAll SplitSentences = "1"
	// SplitSentencesNoNewlines splits on punctuation only, ignoring newlines.
	SplitSentencesNoNewlines SplitSentences = "nonewlines"
)

// TagHandling selects which markup the engine handles (the `tag_handling`
// option).
type TagHandling string

const (
	TagHandlingXML  TagHandling = "xml"
	TagHandlingHTML TagHandling = "html"
)

// ModelType selects the translation model (`model_type`), and — in
// [TextResult.ModelTypeUsed] — reports which one served a response. Unknown
// values from the API fail closed (a decode error).
type ModelType string

const (
	ModelQualityOptimized       ModelType = "quality_optimized"
	ModelPreferQualityOptimized ModelType = "prefer_quality_optimized"
	ModelLatencyOptimized       ModelType = "latency_optimized"
)

func (m *ModelType) UnmarshalJSON(b []byte) error {
	s, err := unmarshalEnum(b, "model_type",
		string(ModelQualityOptimized), string(ModelPreferQualityOptimized), string(ModelLatencyOptimized))
	if err != nil {
		return err
	}
	*m = ModelType(s)
	return nil
}

// TagHandlingVersion is the tag-handling algorithm version
// (`tag_handling_version`), set on a request and echoed in
// [TextResult.TagHandlingVersion]. Unknown values fail closed.
type TagHandlingVersion string

const (
	TagHandlingV1 TagHandlingVersion = "v1"
	TagHandlingV2 TagHandlingVersion = "v2"
)

func (v *TagHandlingVersion) UnmarshalJSON(b []byte) error {
	s, err := unmarshalEnum(b, "tag_handling_version", string(TagHandlingV1), string(TagHandlingV2))
	if err != nil {
		return err
	}
	*v = TagHandlingVersion(s)
	return nil
}

// WritingStyle is the desired register of a rephrased text (the `writing_style`
// rephrase option). Mutually exclusive with [Tone].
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

// Tone is the desired tone of a rephrased text (the `tone` rephrase option).
// Mutually exclusive with [WritingStyle].
type Tone string

const (
	ToneDefault            Tone = "default"
	ToneEnthusiastic       Tone = "enthusiastic"
	ToneFriendly           Tone = "friendly"
	ToneConfident          Tone = "confident"
	ToneDiplomatic         Tone = "diplomatic"
	TonePreferEnthusiastic Tone = "prefer_enthusiastic"
	TonePreferFriendly     Tone = "prefer_friendly"
	TonePreferConfident    Tone = "prefer_confident"
	TonePreferDiplomatic   Tone = "prefer_diplomatic"
)

// EntriesFormat is the encoding of a glossary dictionary's entries string (the
// `entries_format` field). Unknown values fail closed.
type EntriesFormat string

const (
	EntriesFormatTSV EntriesFormat = "tsv"
	EntriesFormatCSV EntriesFormat = "csv"
)

func (f *EntriesFormat) UnmarshalJSON(b []byte) error {
	s, err := unmarshalEnum(b, "entries_format", string(EntriesFormatTSV), string(EntriesFormatCSV))
	if err != nil {
		return err
	}
	*f = EntriesFormat(s)
	return nil
}

// DocStatus is the lifecycle state of a document translation. Unknown values
// fail closed.
type DocStatus string

const (
	DocStatusQueued      DocStatus = "queued"
	DocStatusTranslating DocStatus = "translating"
	DocStatusDone        DocStatus = "done"
	DocStatusError       DocStatus = "error"
)

func (s *DocStatus) UnmarshalJSON(b []byte) error {
	v, err := unmarshalEnum(b, "document status",
		string(DocStatusQueued), string(DocStatusTranslating), string(DocStatusDone), string(DocStatusError))
	if err != nil {
		return err
	}
	*s = DocStatus(v)
	return nil
}

// unmarshalEnum decodes a JSON string and validates it against a closed set,
// returning an error (which surfaces as a DecodeError) on an unknown value —
// encoding/json would otherwise silently accept any string into a string-typed
// enum.
func unmarshalEnum(b []byte, name string, allowed ...string) (string, error) {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return "", err
	}
	for _, a := range allowed {
		if s == a {
			return s, nil
		}
	}
	return "", fmt.Errorf("unknown %s value %q", name, s)
}

// TextResult is a single translated text from POST /v2/translate.
type TextResult struct {
	// Text is the translated text.
	Text string `json:"text"`
	// DetectedSourceLang is the source language DeepL detected.
	DetectedSourceLang string `json:"detected_source_language"`
	// BilledCharacters is set only when the request set ShowBilledCharacters.
	BilledCharacters *uint64 `json:"billed_characters,omitempty"`
	// ModelTypeUsed is set only when the request set a model type.
	ModelTypeUsed *ModelType `json:"model_type_used,omitempty"`
	// TagHandlingVersion is set only when the request set tag handling.
	TagHandlingVersion *TagHandlingVersion `json:"tag_handling_version,omitempty"`
}

type translateResponse struct {
	Translations []TextResult `json:"translations"`
}

// Language is a language supported by the API, from GET /v2/languages.
// SupportsFormality is only meaningful for target languages.
type Language struct {
	// Code is the language code (e.g. "EN", "DE", "PT-BR").
	Code string `json:"language"`
	// Name is the human-readable name (e.g. "English").
	Name string `json:"name"`
	// SupportsFormality reports whether the target language honors `formality`.
	SupportsFormality bool `json:"supports_formality"`
}

// GlossaryLanguagePair is one source/target pair supported for glossaries.
type GlossaryLanguagePair struct {
	SourceLang string `json:"source_lang"`
	TargetLang string `json:"target_lang"`
}

type glossaryLanguagePairs struct {
	SupportedLanguages []GlossaryLanguagePair `json:"supported_languages"`
}

// GlossaryDictionary is one translation direction of a glossary, carrying its
// entries. Used both as request input and as the entries response body.
type GlossaryDictionary struct {
	SourceLang    string        `json:"source_lang"`
	TargetLang    string        `json:"target_lang"`
	Entries       string        `json:"entries"`
	EntriesFormat EntriesFormat `json:"entries_format"`
}

// GlossaryDictionaryInfo is per-direction dictionary metadata (no entries).
type GlossaryDictionaryInfo struct {
	SourceLang string `json:"source_lang"`
	TargetLang string `json:"target_lang"`
	EntryCount uint64 `json:"entry_count"`
}

// Glossary is a multilingual (v3) glossary's metadata. Entries are fetched
// separately via [Client.GlossaryEntries].
type Glossary struct {
	GlossaryID   string                   `json:"glossary_id"`
	Name         string                   `json:"name"`
	Dictionaries []GlossaryDictionaryInfo `json:"dictionaries"`
	CreationTime string                   `json:"creation_time"`
}

type glossaryList struct {
	Glossaries []Glossary `json:"glossaries"`
}

type glossaryEntriesResponse struct {
	Dictionaries []GlossaryDictionary `json:"dictionaries"`
}

// WriteResult is a single improved text from POST /v2/write/rephrase.
type WriteResult struct {
	Text               string `json:"text"`
	DetectedSourceLang string `json:"detected_source_language"`
	TargetLanguage     string `json:"target_language"`
}

type rephraseResponse struct {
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

// DocumentStatus is a document-status response from POST /v2/document/{id}.
type DocumentStatus struct {
	Status DocStatus `json:"status"`
	// SecondsRemaining is the estimated time to completion, when translating.
	SecondsRemaining *uint64 `json:"seconds_remaining,omitempty"`
	// BilledCharacters is present once done.
	BilledCharacters *uint64 `json:"billed_characters,omitempty"`
	// ErrorMessage is present when Status is DocStatusError.
	ErrorMessage *string `json:"error_message,omitempty"`
}

// UsageDetail is consumption against a single limit (characters or documents).
type UsageDetail struct {
	Count uint64
	Limit uint64
}

// LimitReached reports whether usage has reached or exceeded the limit. DeepL
// sends no flag for this; it is derived, matching the official SDKs.
func (d UsageDetail) LimitReached() bool { return d.Count >= d.Limit }

// Usage is account usage for the current billing period, from GET /v2/usage.
// Which subtypes are present depends on the account: Character is always
// returned; Document and TeamDocument only for accounts that meter them.
type Usage struct {
	Character    *UsageDetail
	Document     *UsageDetail
	TeamDocument *UsageDetail
}

// AnyLimitReached reports whether any present usage subtype has reached its limit.
func (u Usage) AnyLimitReached() bool {
	for _, d := range []*UsageDetail{u.Character, u.Document, u.TeamDocument} {
		if d != nil && d.LimitReached() {
			return true
		}
	}
	return false
}

// usageWire is the flat wire shape of GET /v2/usage; the counters are unsigned so
// a negative server value is rejected (a decode error) rather than propagated.
type usageWire struct {
	CharacterCount    *uint64 `json:"character_count"`
	CharacterLimit    *uint64 `json:"character_limit"`
	DocumentCount     *uint64 `json:"document_count"`
	DocumentLimit     *uint64 `json:"document_limit"`
	TeamDocumentCount *uint64 `json:"team_document_count"`
	TeamDocumentLimit *uint64 `json:"team_document_limit"`
}

func (u *Usage) UnmarshalJSON(b []byte) error {
	var w usageWire
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	u.Character = usageDetail(w.CharacterCount, w.CharacterLimit)
	u.Document = usageDetail(w.DocumentCount, w.DocumentLimit)
	u.TeamDocument = usageDetail(w.TeamDocumentCount, w.TeamDocumentLimit)
	return nil
}

func usageDetail(count, limit *uint64) *UsageDetail {
	if count == nil || limit == nil {
		return nil
	}
	return &UsageDetail{Count: *count, Limit: *limit}
}
