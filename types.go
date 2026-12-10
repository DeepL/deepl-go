package deepl

// Ptr returns a pointer to v, for the optional pointer fields of the option
// structs (*bool, *int and *string): deepl.Ptr(true), deepl.Ptr(80),
// deepl.Ptr("").
func Ptr[T any](v T) *T { return &v }

// Resource ids. Each resource has its own id type, used in parameters, options
// and models alike.
type (
	// GlossaryID is the id of a glossary.
	GlossaryID string
	// StyleRuleID is the id of a style rule list (the API's `style_id`).
	StyleRuleID string
	// CustomInstructionID is the id of a custom instruction of a style rule list.
	CustomInstructionID string
	// StyleProfileID is the id of a style profile.
	StyleProfileID string
	// TranslationMemoryID is the id of a translation memory.
	TranslationMemoryID string
	// TranslationMemoryJobID is the id of a translation memory import or export
	// job.
	TranslationMemoryJobID string
	// SpokenTermsID is the id of a spoken terms collection.
	SpokenTermsID string
	// DeveloperKeyID is the id of a developer key.
	DeveloperKeyID string
	// DocumentID is the id of a document translation.
	DocumentID string
	// TranslationMemorySegmentID is the id of a translation memory segment,
	// source or target.
	TranslationMemorySegmentID string
	// ExampleDocumentID is the id of an example document.
	ExampleDocumentID string
	// ExampleDocumentJobID is the id of an example document import job.
	ExampleDocumentJobID string
)

// Formality is the target-language formality preference (the `formality`
// option). Only honored by target languages that support it. Open enum: any
// string is sent as given.
type Formality string

const (
	FormalityDefault Formality = "default"
	FormalityMore    Formality = "more"
	FormalityLess    Formality = "less"
	// FormalityPreferMore is like FormalityMore, but uses the default
	// formality for target languages without formality support instead of
	// failing.
	FormalityPreferMore Formality = "prefer_more"
	// FormalityPreferLess is like FormalityLess, with the same fallback.
	FormalityPreferLess Formality = "prefer_less"
)

// LanguagePair is a source/target language pair, for example one supported for
// glossaries.
type LanguagePair struct {
	// SourceLang is the source language code, as the API sends it (for
	// example "en").
	SourceLang string `json:"source_lang"`
	// TargetLang is the target language code, as the API sends it.
	TargetLang string `json:"target_lang"`
}
