package deepl

import (
	"context"
	"net/http"
)

// translateRequest is the wire body of POST /v2/translate. Optional fields are
// pointers or slices with omitempty so an unset option is omitted entirely
// (matching the pinned fixtures), while an explicitly-false bool is still sent.
type translateRequest struct {
	Text                       []string            `json:"text"`
	TargetLang                 string              `json:"target_lang"`
	SourceLang                 *string             `json:"source_lang,omitempty"`
	Context                    *string             `json:"context,omitempty"`
	Formality                  *Formality          `json:"formality,omitempty"`
	ModelType                  *ModelType          `json:"model_type,omitempty"`
	SplitSentences             *SplitSentences     `json:"split_sentences,omitempty"`
	PreserveFormatting         *bool               `json:"preserve_formatting,omitempty"`
	OutlineDetection           *bool               `json:"outline_detection,omitempty"`
	GlossaryID                 *string             `json:"glossary_id,omitempty"`
	GlossaryIDs                []string            `json:"glossary_ids,omitempty"`
	StyleID                    *string             `json:"style_id,omitempty"`
	TagHandling                *TagHandling        `json:"tag_handling,omitempty"`
	TagHandlingVersion         *TagHandlingVersion `json:"tag_handling_version,omitempty"`
	SplittingTags              []string            `json:"splitting_tags,omitempty"`
	NonSplittingTags           []string            `json:"non_splitting_tags,omitempty"`
	IgnoreTags                 []string            `json:"ignore_tags,omitempty"`
	TranslationMemoryID        *string             `json:"translation_memory_id,omitempty"`
	TranslationMemoryThreshold *uint8              `json:"translation_memory_threshold,omitempty"`
	CustomInstructions         []string            `json:"custom_instructions,omitempty"`
	ShowBilledCharacters       *bool               `json:"show_billed_characters,omitempty"`
}

// TranslateOption configures a [Client.TranslateText] call. New options can be
// added without breaking the method signature.
type TranslateOption func(*translateRequest)

// WithSourceLang sets the source language (otherwise DeepL auto-detects).
func WithSourceLang(lang string) TranslateOption {
	return func(r *translateRequest) { r.SourceLang = &lang }
}

// WithContext provides context that influences the translation but is not itself
// translated or billed.
func WithContext(context string) TranslateOption {
	return func(r *translateRequest) { r.Context = &context }
}

// WithFormality sets the target-language formality.
func WithFormality(f Formality) TranslateOption {
	return func(r *translateRequest) { r.Formality = &f }
}

// WithModelType selects the translation model.
func WithModelType(m ModelType) TranslateOption {
	return func(r *translateRequest) { r.ModelType = &m }
}

// WithSplitSentences controls how input is split into sentences.
func WithSplitSentences(s SplitSentences) TranslateOption {
	return func(r *translateRequest) { r.SplitSentences = &s }
}

// WithPreserveFormatting preserves source formatting instead of correcting it.
func WithPreserveFormatting(preserve bool) TranslateOption {
	return func(r *translateRequest) { r.PreserveFormatting = &preserve }
}

// WithOutlineDetection toggles automatic XML outline detection (meaningful only
// with [TagHandlingXML]; defaults to true server-side).
func WithOutlineDetection(detect bool) TranslateOption {
	return func(r *translateRequest) { r.OutlineDetection = &detect }
}

// WithGlossaryID uses a single glossary. Requires [WithSourceLang]; mutually
// exclusive with [WithGlossaryIDs].
func WithGlossaryID(id string) TranslateOption {
	return func(r *translateRequest) { r.GlossaryID = &id }
}

// WithGlossaryIDs uses up to five glossaries. Requires [WithSourceLang];
// mutually exclusive with [WithGlossaryID].
func WithGlossaryIDs(ids ...string) TranslateOption {
	return func(r *translateRequest) { r.GlossaryIDs = ids }
}

// WithStyleID applies a style rule list (the style_id parameter).
func WithStyleID(id string) TranslateOption {
	return func(r *translateRequest) { r.StyleID = &id }
}

// WithTagHandling enables tag handling for XML or HTML input.
func WithTagHandling(t TagHandling) TranslateOption {
	return func(r *translateRequest) { r.TagHandling = &t }
}

// WithTagHandlingVersion selects the tag-handling algorithm version.
func WithTagHandlingVersion(v TagHandlingVersion) TranslateOption {
	return func(r *translateRequest) { r.TagHandlingVersion = &v }
}

// WithSplittingTags sets XML tags that should always cause sentence splits.
func WithSplittingTags(tags ...string) TranslateOption {
	return func(r *translateRequest) { r.SplittingTags = tags }
}

// WithNonSplittingTags sets XML tags that should never cause sentence splits.
func WithNonSplittingTags(tags ...string) TranslateOption {
	return func(r *translateRequest) { r.NonSplittingTags = tags }
}

// WithIgnoreTags sets XML tags marking text that should not be translated.
func WithIgnoreTags(tags ...string) TranslateOption {
	return func(r *translateRequest) { r.IgnoreTags = tags }
}

// WithTranslationMemoryID uses a translation memory by ID.
func WithTranslationMemoryID(id string) TranslateOption {
	return func(r *translateRequest) { r.TranslationMemoryID = &id }
}

// WithTranslationMemoryThreshold sets the minimum match percentage (0–100) for a
// translation-memory segment to apply.
func WithTranslationMemoryThreshold(threshold uint8) TranslateOption {
	return func(r *translateRequest) { r.TranslationMemoryThreshold = &threshold }
}

// WithCustomInstructions sets natural-language instructions that customize the
// translation (next-gen models only).
func WithCustomInstructions(instructions ...string) TranslateOption {
	return func(r *translateRequest) { r.CustomInstructions = instructions }
}

// WithShowBilledCharacters requests billed_characters in each [TextResult].
func WithShowBilledCharacters(show bool) TranslateOption {
	return func(r *translateRequest) { r.ShowBilledCharacters = &show }
}

// TranslateText translates texts into targetLang, applying any options. It is
// retried on 429/5xx (translation is idempotent).
func (c *Client) TranslateText(ctx context.Context, texts []string, targetLang string, opts ...TranslateOption) ([]TextResult, error) {
	req := translateRequest{Text: texts, TargetLang: targetLang}
	for _, opt := range opts {
		opt(&req)
	}
	var resp translateResponse
	if err := c.sendJSON(ctx, http.MethodPost, "/v2/translate", req, &resp); err != nil {
		return nil, err
	}
	return resp.Translations, nil
}
