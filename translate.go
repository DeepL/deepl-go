package deepl

import (
	"context"
	"fmt"
	"net/http"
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
	ModelTypeQualityOptimized ModelType = "quality_optimized"
	// ModelTypePreferQualityOptimized is a legacy value that currently behaves
	// like ModelTypeQualityOptimized.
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

// TextResult is a single translated text from POST /v2/translate.
type TextResult struct {
	// Text is the translated text.
	Text string `json:"text"`
	// DetectedSourceLang is the source language DeepL detected.
	DetectedSourceLang string `json:"detected_source_language"`
	// BilledCharacters is the number of characters billed for this text.
	BilledCharacters int64 `json:"billed_characters"`
	// ModelTypeUsed is the model that served the request; empty when the
	// request set no model type.
	ModelTypeUsed ModelType `json:"model_type_used"`
	// TagHandlingVersion is the tag-handling version used; empty when the
	// request set no tag handling.
	TagHandlingVersion TagHandlingVersion `json:"tag_handling_version"`
	// Customizations reports details about the customizations applied to this
	// text; nil when the response has none. The API returns it when the request
	// sets [TranslateTextOptions.ShowTranslationMemoryMatches], when a request
	// with several translation memories left one out or could not search all
	// of them, or when it sets [TranslationCustomizations.OnNoMatch] together
	// with a glossary.
	Customizations *TextResultCustomizations `json:"customizations"`
}

// TextResultCustomizations is the per-text customizations object of a
// translation response. Fields the response leaves out read as zero values.
type TextResultCustomizations struct {
	// GlossaryIDs are the glossaries applied to this text. nil when not
	// reported; empty (non-nil) when every glossary was skipped because none
	// has a dictionary for the text's language pair. Reported when the request
	// sets [TranslationCustomizations.OnNoMatch] together with a glossary.
	GlossaryIDs []GlossaryID `json:"glossary_ids"`
	// SkippedTranslationMemories are the translation memories of
	// [TranslationCustomizations.TranslationMemories] that could not be used
	// for this text.
	SkippedTranslationMemories []SkippedTranslationMemory `json:"skipped_translation_memories"`
	// TranslationMemorySearchCapped is true when the listed translation
	// memories were too large to search in full for this text.
	TranslationMemorySearchCapped bool `json:"translation_memory_search_capped"`
	// TranslationMemoryMatches are the translation memory segments integrated
	// into the translated text, in text order. nil when not reported; empty
	// (non-nil) when nothing from the translation memory reached the output.
	// Reported when the request sets
	// [TranslateTextOptions.ShowTranslationMemoryMatches].
	TranslationMemoryMatches []TranslationMemoryMatch `json:"translation_memory_matches"`
}

// TranslationMemoryMatch is a translation memory segment integrated into a
// translated text. Fields the response leaves out read as zero values.
type TranslationMemoryMatch struct {
	// TranslationMemoryID is the translation memory the segment came from.
	TranslationMemoryID TranslationMemoryID `json:"translation_memory_id"`
	// SegmentID identifies the matched segment inside the translation memory.
	SegmentID string `json:"segment_id"`
	// MatchScore is the similarity between the source text and the segment, up
	// to 100; 100 means identical.
	MatchScore float64 `json:"match_score"`
	// TextRanges are where the segment appears in [TextResult.Text]. nil when
	// the request sets [TranslateTextOptions.TagHandling].
	TextRanges []TextRange `json:"text_ranges"`
}

// TextRange is a half-open range in a translated text: Start is the index of
// the first character and End is one past the last. The offsets count Unicode
// code points (rune indices), not bytes, and are passed through from the API
// unchanged; index []rune(text), not text itself.
type TextRange struct {
	// Start is the code point index of the first character of the range.
	Start int `json:"start"`
	// End is the code point index one past the last character of the range.
	End int `json:"end"`
}

// SkippedTranslationMemory is a translation memory left out of a translation,
// with the reason.
type SkippedTranslationMemory struct {
	// TranslationMemoryID is the translation memory that was left out.
	TranslationMemoryID TranslationMemoryID `json:"translation_memory_id"`
	// Reason is why it was left out, for example "not_found" or
	// "language_pair_not_supported".
	Reason string `json:"reason"`
}

// OnNoMatch selects what the API does with a text when a glossary has no
// dictionary for its language pair (`on_no_match`). Open enum: any string is
// sent as given.
type OnNoMatch string

const (
	// OnNoMatchFail rejects the request; the API default.
	OnNoMatchFail OnNoMatch = "fail"
	// OnNoMatchSkip translates the text without that glossary.
	OnNoMatchSkip OnNoMatch = "skip"
)

// TranslationCustomizations are all customizations of a text translation, sent
// as the `customizations` object. Empty strings, nil slices and nil pointers
// are unset and not sent; a non-nil empty slice is sent as []. Limits and
// values are checked by the API.
type TranslationCustomizations struct {
	// GlossaryIDs are the glossaries to apply, in order.
	GlossaryIDs []GlossaryID
	// StyleRuleID is a style rule list.
	StyleRuleID StyleRuleID
	// CustomInstructions are natural-language instructions that customize the
	// translation.
	CustomInstructions []string
	// TranslationMemories are the translation memories to use, each with an
	// optional threshold.
	TranslationMemories []TranslationMemoryCustomization
	// ExampleDocumentIDs are example documents to use.
	ExampleDocumentIDs []ExampleDocumentID
	// OnNoMatch selects what happens when a glossary has no dictionary for
	// the language pair. Applies to glossaries only.
	OnNoMatch OnNoMatch
}

// TranslationMemoryCustomization is one entry of
// [TranslationCustomizations.TranslationMemories].
type TranslationMemoryCustomization struct {
	// TranslationMemoryID is the translation memory.
	TranslationMemoryID TranslationMemoryID
	// Threshold is the minimum match percentage for a segment to apply; nil
	// lets the API use its default. One threshold applies to all listed
	// translation memories.
	Threshold *int
}

type translateResponse struct {
	Translations []TextResult `json:"translations"`
}

// TranslateTextOptions are the optional parameters of [Client.TranslateText]
// and [Client.TranslateTexts]. Empty strings, nil slices and nil pointers are
// unset and not sent.
type TranslateTextOptions struct {
	// SourceLang is the language of the text; "" lets DeepL detect it.
	SourceLang string
	// GlossaryID is a single glossary. Mutually exclusive with GlossaryIDs. The
	// SDK does not require SourceLang with a glossary here (documents do); it
	// sends the request and the API decides.
	//
	// Deprecated: Use Customizations.GlossaryIDs instead. Will be removed in the next major version.
	GlossaryID GlossaryID
	// GlossaryIDs are up to five glossaries. Mutually exclusive with GlossaryID.
	//
	// Deprecated: Use Customizations.GlossaryIDs instead. Will be removed in the next major version.
	GlossaryIDs []GlossaryID
	// StyleRuleID is a style rule list.
	//
	// Deprecated: Use Customizations.StyleRuleID instead. Will be removed in the next major version.
	StyleRuleID StyleRuleID
	// StyleProfileID is a style profile. Cannot be combined with
	// Customizations.
	StyleProfileID StyleProfileID
	// TranslationMemoryID is a translation memory.
	//
	// Deprecated: Use Customizations.TranslationMemories instead. Will be removed in the next major version.
	TranslationMemoryID TranslationMemoryID
	// TranslationMemoryThreshold is the minimum match percentage (0..100) for a
	// translation-memory segment to apply. Requires TranslationMemoryID.
	//
	// Deprecated: Use Customizations.TranslationMemories instead. Will be removed in the next major version.
	TranslationMemoryThreshold *int
	// ShowTranslationMemoryMatches asks the API to report, in
	// [TextResultCustomizations.TranslationMemoryMatches], the translation
	// memory segments integrated into each translation. Sent only when true.
	// The request needs a translation memory (Customizations.TranslationMemories,
	// TranslationMemoryID or one linked through StyleProfileID); the API rejects
	// it otherwise. Can be combined with Customizations.
	ShowTranslationMemoryMatches bool
	// Formality is the target-language formality.
	Formality Formality
	// SplitSentences controls how input is split into sentences.
	SplitSentences SentenceSplittingMode
	// PreserveFormatting preserves source formatting instead of correcting it.
	PreserveFormatting *bool
	// Context influences the translation but is not itself translated or billed.
	Context string
	// TagHandling enables tag handling for XML or HTML input.
	TagHandling TagHandlingMode
	// TagHandlingVersion selects the tag-handling algorithm version.
	TagHandlingVersion TagHandlingVersion
	// OutlineDetection toggles automatic XML outline detection.
	OutlineDetection *bool
	// SplittingTags are XML tags that always cause sentence splits.
	SplittingTags []string
	// NonSplittingTags are XML tags that never cause sentence splits.
	NonSplittingTags []string
	// IgnoreTags are XML tags marking text that is not translated.
	IgnoreTags []string
	// ModelType selects the translation model.
	ModelType ModelType
	// CustomInstructions are natural-language instructions that customize the
	// translation.
	//
	// Deprecated: Use Customizations.CustomInstructions instead. Will be removed in the next major version.
	CustomInstructions []string
	// Customizations are all customizations in one object. nil is not sent; a
	// non-nil empty value is sent as {}. Cannot be combined with GlossaryID,
	// GlossaryIDs, StyleRuleID, StyleProfileID, TranslationMemoryID,
	// TranslationMemoryThreshold or CustomInstructions.
	Customizations *TranslationCustomizations
}

// translateRequest is the wire body of POST /v2/translate. Unset options are
// omitted; an explicitly-false bool or a zero threshold is still sent.
type translateRequest struct {
	Text                       []string              `json:"text"`
	TargetLang                 string                `json:"target_lang"`
	SourceLang                 string                `json:"source_lang,omitempty"`
	Context                    string                `json:"context,omitempty"`
	Formality                  Formality             `json:"formality,omitempty"`
	ModelType                  ModelType             `json:"model_type,omitempty"`
	SplitSentences             SentenceSplittingMode `json:"split_sentences,omitempty"`
	PreserveFormatting         *bool                 `json:"preserve_formatting,omitempty"`
	OutlineDetection           *bool                 `json:"outline_detection,omitempty"`
	GlossaryID                 GlossaryID            `json:"glossary_id,omitempty"`
	GlossaryIDs                []GlossaryID          `json:"glossary_ids,omitempty"`
	StyleID                    StyleRuleID           `json:"style_id,omitempty"`
	StyleProfileID             StyleProfileID        `json:"style_profile_id,omitempty"`
	TagHandling                TagHandlingMode       `json:"tag_handling,omitempty"`
	TagHandlingVersion         TagHandlingVersion    `json:"tag_handling_version,omitempty"`
	SplittingTags              []string              `json:"splitting_tags,omitempty"`
	NonSplittingTags           []string              `json:"non_splitting_tags,omitempty"`
	IgnoreTags                 []string              `json:"ignore_tags,omitempty"`
	TranslationMemoryID        TranslationMemoryID   `json:"translation_memory_id,omitempty"`
	TranslationMemoryThreshold *int                  `json:"translation_memory_threshold,omitempty"`
	ShowTMMatches              bool                  `json:"show_translation_memory_matches,omitempty"`
	CustomInstructions         []string              `json:"custom_instructions,omitempty"`
	Customizations             *customizationsWire   `json:"customizations,omitempty"`
	ShowBilledCharacters       bool                  `json:"show_billed_characters"`
}

// customizationsWire sends a non-nil empty slice as [] and leaves a nil one
// out: the slices are pointers, nil only for a nil slice.
type customizationsWire struct {
	GlossaryIDs         *[]GlossaryID            `json:"glossary_ids,omitempty"`
	StyleRuleID         StyleRuleID              `json:"style_rule_id,omitempty"`
	CustomInstructions  *[]string                `json:"custom_instructions,omitempty"`
	TranslationMemories *[]translationMemoryWire `json:"translation_memories,omitempty"`
	ExampleDocumentIDs  *[]ExampleDocumentID     `json:"example_document_ids,omitempty"`
	OnNoMatch           OnNoMatch                `json:"on_no_match,omitempty"`
}

type translationMemoryWire struct {
	ID        TranslationMemoryID `json:"id,omitempty"`
	Threshold *int                `json:"threshold,omitempty"`
}

// TranslateText translates text into targetLang. See [TranslateTextOptions];
// opts may be nil. It returns an [*ArgumentError] without sending a request for
// an empty text or targetLang, GlossaryID together with GlossaryIDs, more than
// five GlossaryIDs, a TranslationMemoryThreshold without TranslationMemoryID
// or outside 0..100, or Customizations together with one of the options it
// cannot be combined with.
func (c *Client) TranslateText(ctx context.Context, text, targetLang string, opts *TranslateTextOptions, reqOpts ...RequestOption) (TextResult, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return TextResult{}, err
	}
	results, err := c.translate(ctx, rc, []string{text}, targetLang, opts)
	if err != nil {
		return TextResult{}, err
	}
	return results[0], nil
}

// TranslateTexts translates texts into targetLang and returns one result per
// text, in order. It works like [Client.TranslateText], and additionally returns
// an [*ArgumentError] for an empty list and an [*Error] if the response holds
// fewer or more results than texts.
func (c *Client) TranslateTexts(ctx context.Context, texts []string, targetLang string, opts *TranslateTextOptions, reqOpts ...RequestOption) ([]TextResult, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return nil, err
	}
	return c.translate(ctx, rc, texts, targetLang, opts)
}

func (c *Client) translate(ctx context.Context, rc *requestConfig, texts []string, targetLang string, opts *TranslateTextOptions) ([]TextResult, error) {
	if len(texts) == 0 {
		return nil, newArgumentError("texts must not be empty")
	}
	for _, t := range texts {
		if t == "" {
			return nil, newArgumentError("text must not be empty")
		}
	}
	if targetLang == "" {
		return nil, newArgumentError("targetLang must not be empty")
	}
	// show_billed_characters is always sent, so BilledCharacters is always set.
	req := translateRequest{Text: texts, TargetLang: targetLang, ShowBilledCharacters: true}
	if opts != nil {
		if err := setTranslateOptions(&req, opts); err != nil {
			return nil, err
		}
	}
	var resp translateResponse
	if err := c.sendJSON(ctx, rc, http.MethodPost, "/v2/translate", req, false, &resp); err != nil {
		return nil, err
	}
	if len(resp.Translations) != len(texts) {
		return nil, decodeError(http.StatusOK, fmt.Sprintf("expected %d translations, received %d",
			len(texts), len(resp.Translations)))
	}
	return resp.Translations, nil
}

func setTranslateOptions(req *translateRequest, o *TranslateTextOptions) error {
	if o.Customizations != nil {
		if name := conflictingCustomizationOption(o); name != "" {
			return newArgumentError("specify either " + name + " or Customizations, not both")
		}
		req.Customizations = customizationsToWire(o.Customizations)
	}
	if err := checkResourceOptions(o.GlossaryID, o.GlossaryIDs, o.TranslationMemoryThreshold,
		o.TranslationMemoryID != "", "TranslationMemoryID"); err != nil {
		return err
	}
	req.SourceLang = o.SourceLang
	req.GlossaryID = o.GlossaryID
	req.GlossaryIDs = o.GlossaryIDs
	req.StyleID = o.StyleRuleID
	req.StyleProfileID = o.StyleProfileID
	req.TranslationMemoryID = o.TranslationMemoryID
	req.TranslationMemoryThreshold = o.TranslationMemoryThreshold
	req.ShowTMMatches = o.ShowTranslationMemoryMatches
	req.Formality = o.Formality
	req.SplitSentences = o.SplitSentences
	req.PreserveFormatting = o.PreserveFormatting
	req.Context = o.Context
	req.TagHandling = o.TagHandling
	req.TagHandlingVersion = o.TagHandlingVersion
	req.OutlineDetection = o.OutlineDetection
	req.SplittingTags = o.SplittingTags
	req.NonSplittingTags = o.NonSplittingTags
	req.IgnoreTags = o.IgnoreTags
	req.ModelType = o.ModelType
	req.CustomInstructions = o.CustomInstructions
	return nil
}

// conflictingCustomizationOption returns the first option set that cannot be
// combined with Customizations, or "". An empty non-nil slice counts as set.
func conflictingCustomizationOption(o *TranslateTextOptions) string {
	switch {
	case o.GlossaryID != "":
		return "GlossaryID"
	case o.GlossaryIDs != nil:
		return "GlossaryIDs"
	case o.StyleRuleID != "":
		return "StyleRuleID"
	case o.StyleProfileID != "":
		return "StyleProfileID"
	case o.TranslationMemoryID != "":
		return "TranslationMemoryID"
	case o.TranslationMemoryThreshold != nil:
		return "TranslationMemoryThreshold"
	case o.CustomInstructions != nil:
		return "CustomInstructions"
	}
	return ""
}

func customizationsToWire(c *TranslationCustomizations) *customizationsWire {
	w := &customizationsWire{
		GlossaryIDs:        sliceRef(c.GlossaryIDs),
		StyleRuleID:        c.StyleRuleID,
		CustomInstructions: sliceRef(c.CustomInstructions),
		ExampleDocumentIDs: sliceRef(c.ExampleDocumentIDs),
		OnNoMatch:          c.OnNoMatch,
	}
	if c.TranslationMemories != nil {
		tms := make([]translationMemoryWire, len(c.TranslationMemories))
		for i, tm := range c.TranslationMemories {
			tms[i] = translationMemoryWire{ID: tm.TranslationMemoryID, Threshold: tm.Threshold}
		}
		w.TranslationMemories = &tms
	}
	return w
}

func sliceRef[T any](s []T) *[]T {
	if s == nil {
		return nil
	}
	return &s
}

// checkResourceOptions applies the checks shared by text and document
// translation.
func checkResourceOptions(glossary GlossaryID, glossaryIDs []GlossaryID, threshold *int, hasTM bool, tmOptions string) error {
	if glossary != "" && len(glossaryIDs) > 0 {
		return newArgumentError("GlossaryID and GlossaryIDs cannot be used together")
	}
	if len(glossaryIDs) > 5 {
		return newArgumentError("GlossaryIDs supports at most 5 glossaries")
	}
	if threshold != nil {
		if !hasTM {
			return newArgumentError("TranslationMemoryThreshold requires " + tmOptions)
		}
		if t := *threshold; t < 0 || t > 100 {
			return newArgumentError("TranslationMemoryThreshold must be between 0 and 100")
		}
	}
	return nil
}
