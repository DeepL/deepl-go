package deepl

import (
	"context"
	"net/http"
)

// TranslateTextOptions are the optional parameters of [Client.TranslateText]
// and [Client.TranslateTexts]. Empty strings, nil slices and nil pointers are
// unset and not sent.
type TranslateTextOptions struct {
	// Glossary is a single glossary, by id ([GlossaryID]) or as a
	// [MultilingualGlossaryInfo]. Mutually exclusive with GlossaryIDs.
	Glossary MultilingualGlossaryRef
	// GlossaryIDs are up to five glossaries, by id or object. Mutually
	// exclusive with Glossary.
	GlossaryIDs []MultilingualGlossaryRef
	// StyleRule is a style rule list, by id ([StyleRuleID]) or as a [StyleRuleInfo].
	StyleRule StyleRuleRef
	// StyleProfile is a style profile, by id ([StyleProfileID]) or as a
	// [StyleProfile].
	StyleProfile StyleProfileRef
	// TranslationMemory is a translation memory, by id ([TranslationMemoryID])
	// or as a [TranslationMemoryInfo].
	TranslationMemory TranslationMemoryRef
	// TranslationMemoryThreshold is the minimum match percentage (0..100) for a
	// translation-memory segment to apply. Requires TranslationMemory.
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
	// ExtraBodyParameters are added to the request body last and replace
	// fields with the same key. A nil value is sent as JSON null.
	ExtraBodyParameters map[string]any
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
	GlossaryID                 *string               `json:"glossary_id,omitempty"`
	GlossaryIDs                []string              `json:"glossary_ids,omitempty"`
	StyleID                    *string               `json:"style_id,omitempty"`
	StyleProfileID             *string               `json:"style_profile_id,omitempty"`
	TagHandling                TagHandlingMode       `json:"tag_handling,omitempty"`
	TagHandlingVersion         TagHandlingVersion    `json:"tag_handling_version,omitempty"`
	SplittingTags              []string              `json:"splitting_tags,omitempty"`
	NonSplittingTags           []string              `json:"non_splitting_tags,omitempty"`
	IgnoreTags                 []string              `json:"ignore_tags,omitempty"`
	TranslationMemoryID        *string               `json:"translation_memory_id,omitempty"`
	TranslationMemoryThreshold *int                  `json:"translation_memory_threshold,omitempty"`
	CustomInstructions         []string              `json:"custom_instructions,omitempty"`
	ShowBilledCharacters       bool                  `json:"show_billed_characters"`
}

// TranslateText translates text into targetLang. sourceLang "" lets DeepL
// detect the source language. See [TranslateTextOptions]; opts may be nil.
// It returns an [*ArgumentError] without sending a request for an empty text
// or targetLang, Glossary together with GlossaryIDs, more than five
// GlossaryIDs, or a TranslationMemoryThreshold without TranslationMemory or
// outside 0..100.
func (c *Client) TranslateText(ctx context.Context, text string, sourceLang, targetLang string, opts *TranslateTextOptions) (TextResult, error) {
	results, err := c.translate(ctx, []string{text}, sourceLang, targetLang, opts)
	if err != nil {
		return TextResult{}, err
	}
	if len(results) == 0 {
		return TextResult{}, decodeError(http.StatusOK, "no translation in response")
	}
	return results[0], nil
}

// TranslateTexts translates texts into targetLang and returns one result per
// text, in order. It works like [Client.TranslateText].
func (c *Client) TranslateTexts(ctx context.Context, texts []string, sourceLang, targetLang string, opts *TranslateTextOptions) ([]TextResult, error) {
	return c.translate(ctx, texts, sourceLang, targetLang, opts)
}

func (c *Client) translate(ctx context.Context, texts []string, sourceLang, targetLang string, opts *TranslateTextOptions) ([]TextResult, error) {
	for _, t := range texts {
		if t == "" {
			return nil, newArgumentError("text must not be empty")
		}
	}
	if targetLang == "" {
		return nil, newArgumentError("targetLang must not be empty")
	}
	// show_billed_characters is always sent, so BilledCharacters is always set.
	req := translateRequest{Text: texts, SourceLang: sourceLang, TargetLang: targetLang, ShowBilledCharacters: true}
	var extra map[string]any
	if opts != nil {
		if err := setTranslateOptions(&req, opts); err != nil {
			return nil, err
		}
		extra = opts.ExtraBodyParameters
	}
	var resp translateResponse
	if err := c.sendJSON(ctx, http.MethodPost, "/v2/translate", req, extra, false, &resp); err != nil {
		return nil, err
	}
	return resp.Translations, nil
}

func setTranslateOptions(req *translateRequest, o *TranslateTextOptions) error {
	if err := checkResourceOptions(o.Glossary, o.GlossaryIDs, o.TranslationMemory, o.TranslationMemoryThreshold); err != nil {
		return err
	}
	if o.Glossary != nil {
		req.GlossaryID = Ptr(o.Glossary.multilingualGlossaryID())
	}
	for _, g := range o.GlossaryIDs {
		req.GlossaryIDs = append(req.GlossaryIDs, g.multilingualGlossaryID())
	}
	if o.StyleRule != nil {
		req.StyleID = Ptr(o.StyleRule.styleRuleID())
	}
	if o.StyleProfile != nil {
		req.StyleProfileID = Ptr(o.StyleProfile.styleProfileID())
	}
	if o.TranslationMemory != nil {
		req.TranslationMemoryID = Ptr(o.TranslationMemory.translationMemoryID())
	}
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

// checkResourceOptions applies the B17 checks shared by text and document
// translation.
func checkResourceOptions(glossary MultilingualGlossaryRef, glossaryIDs []MultilingualGlossaryRef, tm TranslationMemoryRef, threshold *int) error {
	if glossary != nil && len(glossaryIDs) > 0 {
		return newArgumentError("Glossary and GlossaryIDs cannot be used together")
	}
	if len(glossaryIDs) > 5 {
		return newArgumentError("GlossaryIDs supports at most 5 glossaries")
	}
	if threshold != nil {
		if tm == nil {
			return newArgumentError("TranslationMemoryThreshold requires TranslationMemory")
		}
		if t := *threshold; t < 0 || t > 100 {
			return newArgumentError("TranslationMemoryThreshold must be between 0 and 100")
		}
	}
	return nil
}
