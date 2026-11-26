package deepl_test

import (
	"context"
	"testing"

	deepl "github.com/DeepLcom/deepl-go"
)

const translateOK = `{"translations":[{"detected_source_language":"EN","text":"Hallo"}]}`

func TestTranslateText(t *testing.T) {
	s := newStub(t, ok(`{"translations":[{"detected_source_language":"EN","text":"Hallo"},{"detected_source_language":"EN","text":"Welt"}]}`))
	out, err := s.client().TranslateText(context.Background(), []string{"Hello", "World"}, "DE")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].Text != "Hallo" || out[0].DetectedSourceLang != "EN" || out[1].Text != "Welt" {
		t.Fatalf("got %+v", out)
	}
	assertRequest(t, s.only(), "POST", "/v2/translate", "", `{"text":["Hello","World"],"target_lang":"DE"}`)
}

func TestTranslateTextOptions(t *testing.T) {
	const gid, sid, tmid = "def3a26b-3e84-45b3-84ae-0c0aaf3525f7", "7ff9bfd6-cd85-4190-8503-d6215a321519", "a74d88fb-ed2a-4943-a664-a4512398b994"
	cases := []struct {
		name string
		opts []deepl.TranslateOption
		body string
	}{
		{"source_lang", []deepl.TranslateOption{deepl.WithSourceLang("EN")},
			`{"text":["Hello"],"target_lang":"DE","source_lang":"EN"}`},
		{"formality", []deepl.TranslateOption{deepl.WithFormality(deepl.FormalityMore)},
			`{"text":["Hello"],"target_lang":"DE","formality":"more"}`},
		{"split_sentences", []deepl.TranslateOption{deepl.WithSplitSentences(deepl.SplitSentencesNoNewlines)},
			`{"text":["Hello"],"target_lang":"DE","split_sentences":"nonewlines"}`},
		{"preserve_formatting_and_context", []deepl.TranslateOption{deepl.WithPreserveFormatting(true), deepl.WithContext("greeting")},
			`{"text":["Hello"],"target_lang":"DE","preserve_formatting":true,"context":"greeting"}`},
		{"glossary_and_style", []deepl.TranslateOption{deepl.WithSourceLang("EN"), deepl.WithGlossaryID(gid), deepl.WithStyleID(sid)},
			`{"text":["Hello"],"target_lang":"DE","source_lang":"EN","glossary_id":"` + gid + `","style_id":"` + sid + `"}`},
		{"glossary_ids", []deepl.TranslateOption{deepl.WithSourceLang("EN"), deepl.WithGlossaryIDs(gid, "a1b2")},
			`{"text":["Hello"],"target_lang":"DE","source_lang":"EN","glossary_ids":["` + gid + `","a1b2"]}`},
		{"model_type_billed", []deepl.TranslateOption{deepl.WithModelType(deepl.ModelTypePreferQualityOptimized), deepl.WithShowBilledCharacters(true)},
			`{"text":["Hello"],"target_lang":"DE","model_type":"prefer_quality_optimized","show_billed_characters":true}`},
		{"tag_handling_xml", []deepl.TranslateOption{deepl.WithTagHandling(deepl.TagHandlingXML), deepl.WithOutlineDetection(false),
			deepl.WithSplittingTags("p"), deepl.WithNonSplittingTags("b"), deepl.WithIgnoreTags("code")},
			`{"text":["Hello"],"target_lang":"DE","tag_handling":"xml","outline_detection":false,"splitting_tags":["p"],"non_splitting_tags":["b"],"ignore_tags":["code"]}`},
		{"tag_handling_version", []deepl.TranslateOption{deepl.WithTagHandling(deepl.TagHandlingHTML), deepl.WithTagHandlingVersion(deepl.TagHandlingVersionV2)},
			`{"text":["Hello"],"target_lang":"DE","tag_handling":"html","tag_handling_version":"v2"}`},
		{"translation_memory", []deepl.TranslateOption{deepl.WithTranslationMemoryID(tmid), deepl.WithTranslationMemoryThreshold(80)},
			`{"text":["Hello"],"target_lang":"DE","translation_memory_id":"` + tmid + `","translation_memory_threshold":80}`},
		{"custom_instructions", []deepl.TranslateOption{deepl.WithCustomInstructions("Be friendly")},
			`{"text":["Hello"],"target_lang":"DE","custom_instructions":["Be friendly"]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(translateOK))
			if _, err := s.client().TranslateText(context.Background(), []string{"Hello"}, "DE", tc.opts...); err != nil {
				t.Fatal(err)
			}
			assertRequest(t, s.only(), "POST", "/v2/translate", "", tc.body)
		})
	}
}

func TestTranslateTextOptionalResponseFields(t *testing.T) {
	s := newStub(t, ok(`{"translations":[{"detected_source_language":"EN","text":"Hallo","billed_characters":5,"model_type_used":"quality_optimized","tag_handling_version":"v2"}]}`))
	out, err := s.client().TranslateText(context.Background(), []string{"Hello"}, "DE")
	if err != nil {
		t.Fatal(err)
	}
	r := out[0]
	if r.BilledCharacters == nil || *r.BilledCharacters != 5 {
		t.Errorf("billed_characters = %v, want 5", r.BilledCharacters)
	}
	if r.ModelTypeUsed == nil || *r.ModelTypeUsed != deepl.ModelTypeQualityOptimized {
		t.Errorf("model_type_used = %v", r.ModelTypeUsed)
	}
	if r.TagHandlingVersion == nil || *r.TagHandlingVersion != deepl.TagHandlingVersionV2 {
		t.Errorf("tag_handling_version = %v", r.TagHandlingVersion)
	}
}

func TestTranslateTextKeepsUnknownEnumValues(t *testing.T) {
	s := newStub(t, ok(`{"translations":[{"detected_source_language":"EN","text":"Hallo","model_type_used":"future_model","tag_handling_version":"v9"}]}`))
	out, err := s.client().TranslateText(context.Background(), []string{"Hello"}, "DE")
	if err != nil {
		t.Fatalf("unknown enum values must not fail the call: %v", err)
	}
	if out[0].ModelTypeUsed == nil || *out[0].ModelTypeUsed != "future_model" {
		t.Errorf("model_type_used = %v, want future_model", out[0].ModelTypeUsed)
	}
	if out[0].TagHandlingVersion == nil || *out[0].TagHandlingVersion != "v9" {
		t.Errorf("tag_handling_version = %v, want v9", out[0].TagHandlingVersion)
	}
}

// TestTranslateTextParsing: absent optional fields read as nil, unknown fields
// are ignored (B8).
func TestTranslateTextParsing(t *testing.T) {
	s := newStub(t, ok(`{"translations":[{"detected_source_language":"EN","text":"Hallo","future_field":{"x":1}}],"future_top":true}`))
	out, err := s.client().TranslateText(context.Background(), []string{"Hello"}, "DE")
	if err != nil {
		t.Fatalf("unknown fields must be ignored: %v", err)
	}
	r := out[0]
	if r.Text != "Hallo" || r.BilledCharacters != nil || r.ModelTypeUsed != nil || r.TagHandlingVersion != nil {
		t.Fatalf("got %+v, want absent optional fields as nil", r)
	}
}
