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
	// ModelTypePreferQualityOptimized uses the quality-optimized model if it is
	// available for the request, and falls back to the default model otherwise.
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
	GlossaryID GlossaryID
	// GlossaryIDs are up to five glossaries. Mutually exclusive with GlossaryID.
	GlossaryIDs []GlossaryID
	// StyleRuleID is a style rule list.
	StyleRuleID StyleRuleID
	// StyleProfileID is a style profile.
	StyleProfileID StyleProfileID
	// TranslationMemoryID is a translation memory.
	TranslationMemoryID TranslationMemoryID
	// TranslationMemoryThreshold is the minimum match percentage (0..100) for a
	// translation-memory segment to apply. Requires TranslationMemoryID.
	TranslationMemoryThreshold *int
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
	CustomInstructions []string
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
	CustomInstructions         []string              `json:"custom_instructions,omitempty"`
	ShowBilledCharacters       bool                  `json:"show_billed_characters"`
}

// TranslateText translates text into targetLang. See [TranslateTextOptions];
// opts may be nil. It returns an [*ArgumentError] without sending a request for
// an empty text or targetLang, GlossaryID together with GlossaryIDs, more than
// five GlossaryIDs, or a TranslationMemoryThreshold without TranslationMemoryID
// or outside 0..100.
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
	if err := checkResourceOptions(o.GlossaryID, o.GlossaryIDs, o.TranslationMemoryID, o.TranslationMemoryThreshold); err != nil {
		return err
	}
	req.SourceLang = o.SourceLang
	req.GlossaryID = o.GlossaryID
	req.GlossaryIDs = o.GlossaryIDs
	req.StyleID = o.StyleRuleID
	req.StyleProfileID = o.StyleProfileID
	req.TranslationMemoryID = o.TranslationMemoryID
	req.TranslationMemoryThreshold = o.TranslationMemoryThreshold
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

// checkResourceOptions applies the checks shared by text and document
// translation.
func checkResourceOptions(glossary GlossaryID, glossaryIDs []GlossaryID, tm TranslationMemoryID, threshold *int) error {
	if glossary != "" && len(glossaryIDs) > 0 {
		return newArgumentError("GlossaryID and GlossaryIDs cannot be used together")
	}
	if len(glossaryIDs) > 5 {
		return newArgumentError("GlossaryIDs supports at most 5 glossaries")
	}
	if threshold != nil {
		if tm == "" {
			return newArgumentError("TranslationMemoryThreshold requires TranslationMemoryID")
		}
		if t := *threshold; t < 0 || t > 100 {
			return newArgumentError("TranslationMemoryThreshold must be between 0 and 100")
		}
	}
	return nil
}
