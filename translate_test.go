package deepl_test

import (
	"context"
	"errors"
	"testing"

	deepl "github.com/DeepLcom/deepl-go"
)

const translateOK = `{"translations":[{"detected_source_language":"EN","text":"Hallo","billed_characters":5}]}`

func TestTranslateText(t *testing.T) {
	s := newStub(t, ok(translateOK))
	out, err := s.client().TranslateText(context.Background(), "Hello", "", "DE", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := deepl.TextResult{Text: "Hallo", DetectedSourceLang: "EN", BilledCharacters: 5}
	if out != want {
		t.Fatalf("got %+v, want %+v", out, want)
	}
	assertRequest(t, s.only(), "POST", "/v2/translate", "",
		`{"text":["Hello"],"target_lang":"DE","show_billed_characters":true}`)
}

func TestTranslateTexts(t *testing.T) {
	s := newStub(t, ok(`{"translations":[{"detected_source_language":"EN","text":"Hallo","billed_characters":5},{"detected_source_language":"EN","text":"Welt","billed_characters":5}]}`))
	out, err := s.client().TranslateTexts(context.Background(), []string{"Hello", "World"}, "EN", "DE", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].Text != "Hallo" || out[0].DetectedSourceLang != "EN" || out[0].BilledCharacters != 5 || out[1].Text != "Welt" {
		t.Fatalf("got %+v", out)
	}
	assertRequest(t, s.only(), "POST", "/v2/translate", "",
		`{"text":["Hello","World"],"source_lang":"EN","target_lang":"DE","show_billed_characters":true}`)
}

// TestTranslateTextsOneElement: a one-element list still returns a list.
func TestTranslateTextsOneElement(t *testing.T) {
	s := newStub(t, ok(translateOK))
	out, err := s.client().TranslateTexts(context.Background(), []string{"Hello"}, "", "DE", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Text != "Hallo" {
		t.Fatalf("got %+v", out)
	}
}

func TestTranslateTextOptions(t *testing.T) {
	const gid, sid, spid, tmid = "def3a26b-3e84-45b3-84ae-0c0aaf3525f7", "7ff9bfd6-cd85-4190-8503-d6215a321519",
		"bd2f6e0c-3d39-4b56-9a1c-2b6b1d6b7c11", "a74d88fb-ed2a-4943-a664-a4512398b994"
	const base = `"text":["Hello"],"target_lang":"DE","show_billed_characters":true`
	cases := []struct {
		name string
		opts deepl.TranslateTextOptions
		body string
	}{
		{"formality", deepl.TranslateTextOptions{Formality: deepl.FormalityMore},
			`{` + base + `,"formality":"more"}`},
		{"split_sentences", deepl.TranslateTextOptions{SplitSentences: deepl.SentenceSplittingModeOff},
			`{` + base + `,"split_sentences":"0"}`},
		{"preserve_formatting_and_context", deepl.TranslateTextOptions{PreserveFormatting: deepl.Ptr(false), Context: "greeting"},
			`{` + base + `,"preserve_formatting":false,"context":"greeting"}`},
		{"glossary_id", deepl.TranslateTextOptions{Glossary: deepl.GlossaryID(gid)},
			`{` + base + `,"glossary_id":"` + gid + `"}`},
		{"glossary_object", deepl.TranslateTextOptions{Glossary: deepl.MultilingualGlossaryInfo{GlossaryID: gid, Name: "g"}},
			`{` + base + `,"glossary_id":"` + gid + `"}`},
		{"glossary_ids", deepl.TranslateTextOptions{GlossaryIDs: []deepl.MultilingualGlossaryRef{deepl.GlossaryID(gid), &deepl.MultilingualGlossaryInfo{GlossaryID: "a1b2"}}},
			`{` + base + `,"glossary_ids":["` + gid + `","a1b2"]}`},
		{"style_rule_id", deepl.TranslateTextOptions{StyleRule: deepl.StyleRuleID(sid)},
			`{` + base + `,"style_id":"` + sid + `"}`},
		{"style_rule_object", deepl.TranslateTextOptions{StyleRule: deepl.StyleRuleInfo{StyleID: sid}},
			`{` + base + `,"style_id":"` + sid + `"}`},
		{"style_profile", deepl.TranslateTextOptions{StyleProfile: deepl.StyleProfileID(spid)},
			`{` + base + `,"style_profile_id":"` + spid + `"}`},
		{"style_profile_object", deepl.TranslateTextOptions{StyleProfile: &deepl.StyleProfile{StyleProfileID: spid, Name: "p"}},
			`{` + base + `,"style_profile_id":"` + spid + `"}`},
		{"model_type", deepl.TranslateTextOptions{ModelType: deepl.ModelTypePreferQualityOptimized},
			`{` + base + `,"model_type":"prefer_quality_optimized"}`},
		{"tag_handling_xml", deepl.TranslateTextOptions{TagHandling: deepl.TagHandlingModeXML, OutlineDetection: deepl.Ptr(false),
			SplittingTags: []string{"p"}, NonSplittingTags: []string{"b"}, IgnoreTags: []string{"code"}},
			`{` + base + `,"tag_handling":"xml","outline_detection":false,"splitting_tags":["p"],"non_splitting_tags":["b"],"ignore_tags":["code"]}`},
		{"tag_handling_version", deepl.TranslateTextOptions{TagHandling: deepl.TagHandlingModeHTML, TagHandlingVersion: deepl.TagHandlingVersionV2},
			`{` + base + `,"tag_handling":"html","tag_handling_version":"v2"}`},
		{"translation_memory_id", deepl.TranslateTextOptions{TranslationMemory: deepl.TranslationMemoryID(tmid), TranslationMemoryThreshold: deepl.Ptr(80)},
			`{` + base + `,"translation_memory_id":"` + tmid + `","translation_memory_threshold":80}`},
		{"translation_memory_object_threshold_zero", deepl.TranslateTextOptions{TranslationMemory: deepl.TranslationMemoryInfo{TranslationMemoryID: tmid}, TranslationMemoryThreshold: deepl.Ptr(0)},
			`{` + base + `,"translation_memory_id":"` + tmid + `","translation_memory_threshold":0}`},
		{"custom_instructions", deepl.TranslateTextOptions{CustomInstructions: []string{"Be friendly"}},
			`{` + base + `,"custom_instructions":["Be friendly"]}`},
		{"open_enums", deepl.TranslateTextOptions{Formality: deepl.Formality("future"), SplitSentences: deepl.SentenceSplittingMode("x"),
			TagHandling: deepl.TagHandlingMode("markdown"), ModelType: deepl.ModelType("next")},
			`{` + base + `,"formality":"future","split_sentences":"x","tag_handling":"markdown","model_type":"next"}`},
		{"extra_body_parameters", deepl.TranslateTextOptions{Formality: deepl.FormalityLess,
			ExtraBodyParameters: map[string]any{"formality": "more", "show_billed_characters": false, "beta": nil}},
			`{"text":["Hello"],"target_lang":"DE","show_billed_characters":false,"formality":"more","beta":null}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(translateOK))
			opts := tc.opts
			if _, err := s.client().TranslateText(context.Background(), "Hello", "", "DE", &opts); err != nil {
				t.Fatal(err)
			}
			assertRequest(t, s.only(), "POST", "/v2/translate", "", tc.body)
		})
	}
}

func TestTranslateTextArgumentErrors(t *testing.T) {
	ids := func(n int) []deepl.MultilingualGlossaryRef {
		out := make([]deepl.MultilingualGlossaryRef, n)
		for i := range out {
			out[i] = deepl.GlossaryID("g")
		}
		return out
	}
	tm := deepl.TranslationMemoryID("tm")
	cases := []struct {
		name  string
		texts []string
		lang  string
		opts  *deepl.TranslateTextOptions
	}{
		{"empty_text", []string{""}, "DE", nil},
		{"empty_text_in_list", []string{"Hello", ""}, "DE", nil},
		{"empty_target_lang", []string{"Hello"}, "", nil},
		{"glossary_and_glossary_ids", []string{"Hello"}, "DE",
			&deepl.TranslateTextOptions{Glossary: deepl.GlossaryID("g"), GlossaryIDs: ids(1)}},
		{"six_glossary_ids", []string{"Hello"}, "DE", &deepl.TranslateTextOptions{GlossaryIDs: ids(6)}},
		{"threshold_without_translation_memory", []string{"Hello"}, "DE",
			&deepl.TranslateTextOptions{TranslationMemoryThreshold: deepl.Ptr(50)}},
		{"threshold_below_0", []string{"Hello"}, "DE",
			&deepl.TranslateTextOptions{TranslationMemory: tm, TranslationMemoryThreshold: deepl.Ptr(-1)}},
		{"threshold_above_100", []string{"Hello"}, "DE",
			&deepl.TranslateTextOptions{TranslationMemory: tm, TranslationMemoryThreshold: deepl.Ptr(101)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(translateOK))
			_, err := s.client().TranslateTexts(context.Background(), tc.texts, "", tc.lang, tc.opts)
			var ae *deepl.ArgumentError
			if !errors.As(err, &ae) {
				t.Fatalf("err = %v, want *ArgumentError", err)
			}
			if s.count() != 0 {
				t.Errorf("requests = %d, want 0", s.count())
			}
		})
	}
	// The single-text method runs the same checks.
	s := newStub(t, ok(translateOK))
	var ae *deepl.ArgumentError
	if _, err := s.client().TranslateText(context.Background(), "", "", "DE", nil); !errors.As(err, &ae) || s.count() != 0 {
		t.Fatalf("TranslateText with empty text: err = %v, requests = %d", err, s.count())
	}
}

// TestTranslateTextGlossaryIDsBoundary: five glossaries are allowed.
func TestTranslateTextGlossaryIDsBoundary(t *testing.T) {
	s := newStub(t, ok(translateOK))
	refs := []deepl.MultilingualGlossaryRef{deepl.GlossaryID("a"), deepl.GlossaryID("b"), deepl.GlossaryID("c"), deepl.GlossaryID("d"), deepl.GlossaryID("e")}
	if _, err := s.client().TranslateText(context.Background(), "Hello", "", "DE", &deepl.TranslateTextOptions{GlossaryIDs: refs}); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "POST", "/v2/translate", "",
		`{"text":["Hello"],"target_lang":"DE","show_billed_characters":true,"glossary_ids":["a","b","c","d","e"]}`)
}

func TestTranslateTextOptionalResponseFields(t *testing.T) {
	s := newStub(t, ok(`{"translations":[{"detected_source_language":"EN","text":"Hallo","billed_characters":5,"model_type_used":"quality_optimized","tag_handling_version":"v2"}]}`))
	r, err := s.client().TranslateText(context.Background(), "Hello", "", "DE", nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.BilledCharacters != 5 {
		t.Errorf("billed_characters = %d, want 5", r.BilledCharacters)
	}
	if r.ModelTypeUsed == nil || *r.ModelTypeUsed != deepl.ModelTypeQualityOptimized {
		t.Errorf("model_type_used = %v", r.ModelTypeUsed)
	}
	if r.TagHandlingVersion == nil || *r.TagHandlingVersion != deepl.TagHandlingVersionV2 {
		t.Errorf("tag_handling_version = %v", r.TagHandlingVersion)
	}
}

func TestTranslateTextKeepsUnknownEnumValues(t *testing.T) {
	s := newStub(t, ok(`{"translations":[{"detected_source_language":"EN","text":"Hallo","billed_characters":5,"model_type_used":"future_model","tag_handling_version":"v9"}]}`))
	r, err := s.client().TranslateText(context.Background(), "Hello", "", "DE", nil)
	if err != nil {
		t.Fatalf("unknown enum values must not fail the call: %v", err)
	}
	if r.ModelTypeUsed == nil || *r.ModelTypeUsed != "future_model" {
		t.Errorf("model_type_used = %v, want future_model", r.ModelTypeUsed)
	}
	if r.TagHandlingVersion == nil || *r.TagHandlingVersion != "v9" {
		t.Errorf("tag_handling_version = %v, want v9", r.TagHandlingVersion)
	}
}

// TestTranslateTextParsing: absent optional fields read as nil, unknown fields
// are ignored (B8).
func TestTranslateTextParsing(t *testing.T) {
	s := newStub(t, ok(`{"translations":[{"detected_source_language":"EN","text":"Hallo","billed_characters":5,"future_field":{"x":1}}],"future_top":true}`))
	r, err := s.client().TranslateText(context.Background(), "Hello", "", "DE", nil)
	if err != nil {
		t.Fatalf("unknown fields must be ignored: %v", err)
	}
	if r.Text != "Hallo" || r.BilledCharacters != 5 || r.ModelTypeUsed != nil || r.TagHandlingVersion != nil {
		t.Fatalf("got %+v, want absent optional fields as nil", r)
	}
}
