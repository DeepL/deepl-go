package deepl_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	deepl "github.com/DeepL/deepl-go/v2"
)

const translateOK = `{"translations":[{"detected_source_language":"EN","text":"Hallo","billed_characters":5}]}`

func TestTranslateText(t *testing.T) {
	s := newStub(t, ok(translateOK))
	out, err := s.client().TranslateText(context.Background(), "Hello", "DE", nil)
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
	out, err := s.client().TranslateTexts(context.Background(), []string{"Hello", "World"}, "DE", &deepl.TranslateTextOptions{SourceLang: "EN"})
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
	out, err := s.client().TranslateTexts(context.Background(), []string{"Hello"}, "DE", nil)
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
	//nolint:staticcheck // SA1019: the deprecated options keep working until the next major version.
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
		{"glossary_id", deepl.TranslateTextOptions{GlossaryID: gid},
			`{` + base + `,"glossary_id":"` + gid + `"}`},
		{"glossary_ids", deepl.TranslateTextOptions{GlossaryIDs: []deepl.GlossaryID{gid, "a1b2"}},
			`{` + base + `,"glossary_ids":["` + gid + `","a1b2"]}`},
		{"style_rule_id", deepl.TranslateTextOptions{StyleRuleID: sid},
			`{` + base + `,"style_id":"` + sid + `"}`},
		{"style_profile", deepl.TranslateTextOptions{StyleProfileID: spid},
			`{` + base + `,"style_profile_id":"` + spid + `"}`},
		{"model_type", deepl.TranslateTextOptions{ModelType: deepl.ModelTypePreferQualityOptimized},
			`{` + base + `,"model_type":"prefer_quality_optimized"}`},
		{"tag_handling_xml", deepl.TranslateTextOptions{TagHandling: deepl.TagHandlingModeXML, OutlineDetection: deepl.Ptr(false),
			SplittingTags: []string{"p"}, NonSplittingTags: []string{"b"}, IgnoreTags: []string{"code"}},
			`{` + base + `,"tag_handling":"xml","outline_detection":false,"splitting_tags":["p"],"non_splitting_tags":["b"],"ignore_tags":["code"]}`},
		{"tag_handling_version", deepl.TranslateTextOptions{TagHandling: deepl.TagHandlingModeHTML, TagHandlingVersion: deepl.TagHandlingVersionV2},
			`{` + base + `,"tag_handling":"html","tag_handling_version":"v2"}`},
		{"translation_memory_id", deepl.TranslateTextOptions{TranslationMemoryID: tmid, TranslationMemoryThreshold: deepl.Ptr(80)},
			`{` + base + `,"translation_memory_id":"` + tmid + `","translation_memory_threshold":80}`},
		{"translation_memory_threshold_zero", deepl.TranslateTextOptions{TranslationMemoryID: tmid, TranslationMemoryThreshold: deepl.Ptr(0)},
			`{` + base + `,"translation_memory_id":"` + tmid + `","translation_memory_threshold":0}`},
		{"custom_instructions", deepl.TranslateTextOptions{CustomInstructions: []string{"Be friendly"}},
			`{` + base + `,"custom_instructions":["Be friendly"]}`},
		{"open_enums", deepl.TranslateTextOptions{Formality: deepl.Formality("future"), SplitSentences: deepl.SentenceSplittingMode("x"),
			TagHandling: deepl.TagHandlingMode("markdown"), ModelType: deepl.ModelType("next")},
			`{` + base + `,"formality":"future","split_sentences":"x","tag_handling":"markdown","model_type":"next"}`},
		{"source_lang", deepl.TranslateTextOptions{SourceLang: "EN"},
			`{` + base + `,"source_lang":"EN"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(translateOK))
			opts := tc.opts
			if _, err := s.client().TranslateText(context.Background(), "Hello", "DE", &opts); err != nil {
				t.Fatal(err)
			}
			assertRequest(t, s.only(), "POST", "/v2/translate", "", tc.body)
		})
	}
}

func TestTranslateTextArgumentErrors(t *testing.T) {
	ids := func(n int) []deepl.GlossaryID {
		out := make([]deepl.GlossaryID, n)
		for i := range out {
			out[i] = "g"
		}
		return out
	}
	tm := deepl.TranslationMemoryID("tm")
	//nolint:staticcheck // SA1019: the deprecated options keep their checks until the next major version.
	cases := []struct {
		name  string
		texts []string
		lang  string
		opts  *deepl.TranslateTextOptions
	}{
		{"empty_list", nil, "DE", nil},
		{"empty_text", []string{""}, "DE", nil},
		{"empty_text_in_list", []string{"Hello", ""}, "DE", nil},
		{"empty_target_lang", []string{"Hello"}, "", nil},
		{"glossary_and_glossary_ids", []string{"Hello"}, "DE",
			&deepl.TranslateTextOptions{GlossaryID: "g", GlossaryIDs: ids(1)}},
		{"six_glossary_ids", []string{"Hello"}, "DE", &deepl.TranslateTextOptions{GlossaryIDs: ids(6)}},
		{"threshold_without_translation_memory", []string{"Hello"}, "DE",
			&deepl.TranslateTextOptions{TranslationMemoryThreshold: deepl.Ptr(50)}},
		{"threshold_below_0", []string{"Hello"}, "DE",
			&deepl.TranslateTextOptions{TranslationMemoryID: tm, TranslationMemoryThreshold: deepl.Ptr(-1)}},
		{"threshold_above_100", []string{"Hello"}, "DE",
			&deepl.TranslateTextOptions{TranslationMemoryID: tm, TranslationMemoryThreshold: deepl.Ptr(101)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(translateOK))
			_, err := s.client().TranslateTexts(context.Background(), tc.texts, tc.lang, tc.opts)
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
	if _, err := s.client().TranslateText(context.Background(), "", "DE", nil); !errors.As(err, &ae) || s.count() != 0 {
		t.Fatalf("TranslateText with empty text: err = %v, requests = %d", err, s.count())
	}
}

// TestTranslateTextGlossaryIDsBoundary: five glossaries are allowed.
func TestTranslateTextGlossaryIDsBoundary(t *testing.T) {
	s := newStub(t, ok(translateOK))
	refs := []deepl.GlossaryID{"a", "b", "c", "d", "e"}
	//nolint:staticcheck // SA1019: the deprecated option keeps its check until the next major version.
	if _, err := s.client().TranslateText(context.Background(), "Hello", "DE", &deepl.TranslateTextOptions{GlossaryIDs: refs}); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "POST", "/v2/translate", "",
		`{"text":["Hello"],"target_lang":"DE","show_billed_characters":true,"glossary_ids":["a","b","c","d","e"]}`)
}

func TestTranslateTextOptionalResponseFields(t *testing.T) {
	s := newStub(t, ok(`{"translations":[{"detected_source_language":"EN","text":"Hallo","billed_characters":5,"model_type_used":"quality_optimized","tag_handling_version":"v2"}]}`))
	r, err := s.client().TranslateText(context.Background(), "Hello", "DE", nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.BilledCharacters != 5 {
		t.Errorf("billed_characters = %d, want 5", r.BilledCharacters)
	}
	if r.ModelTypeUsed != deepl.ModelTypeQualityOptimized {
		t.Errorf("model_type_used = %v", r.ModelTypeUsed)
	}
	if r.TagHandlingVersion != deepl.TagHandlingVersionV2 {
		t.Errorf("tag_handling_version = %v", r.TagHandlingVersion)
	}
}

func TestTranslateTextKeepsUnknownEnumValues(t *testing.T) {
	s := newStub(t, ok(`{"translations":[{"detected_source_language":"EN","text":"Hallo","billed_characters":5,"model_type_used":"future_model","tag_handling_version":"v9"}]}`))
	r, err := s.client().TranslateText(context.Background(), "Hello", "DE", nil)
	if err != nil {
		t.Fatalf("unknown enum values must not fail the call: %v", err)
	}
	if r.ModelTypeUsed != "future_model" {
		t.Errorf("model_type_used = %v, want future_model", r.ModelTypeUsed)
	}
	if r.TagHandlingVersion != "v9" {
		t.Errorf("tag_handling_version = %v, want v9", r.TagHandlingVersion)
	}
}

// TestTranslateTextParsing: absent optional fields read as empty, unknown fields
// are ignored.
func TestTranslateTextParsing(t *testing.T) {
	s := newStub(t, ok(`{"translations":[{"detected_source_language":"EN","text":"Hallo","billed_characters":5,"future_field":{"x":1}}],"future_top":true}`))
	r, err := s.client().TranslateText(context.Background(), "Hello", "DE", nil)
	if err != nil {
		t.Fatalf("unknown fields must be ignored: %v", err)
	}
	if r.Text != "Hallo" || r.BilledCharacters != 5 || r.ModelTypeUsed != "" || r.TagHandlingVersion != "" {
		t.Fatalf("got %+v, want absent optional fields empty", r)
	}
}

func TestTranslateTextsResultCount(t *testing.T) {
	s := newStub(t, ok(translateOK))
	_, err := s.client().TranslateTexts(context.Background(), []string{"Hello", "World"}, "DE", nil)
	var e *deepl.Error
	if !errors.As(err, &e) {
		t.Fatalf("err = %v, want *deepl.Error for a response with fewer results than texts", err)
	}
}

func TestWithExtraBodyParameters(t *testing.T) {
	s := newStub(t, ok(translateOK))
	_, err := s.client().TranslateText(context.Background(), "Hello", "DE",
		&deepl.TranslateTextOptions{Formality: deepl.FormalityLess},
		deepl.WithExtraBodyParameters(map[string]any{"formality": "more", "show_billed_characters": false, "beta": nil}))
	if err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "POST", "/v2/translate", "",
		`{"text":["Hello"],"target_lang":"DE","show_billed_characters":false,"formality":"more","beta":null}`)
}

func TestWithExtraBodyParametersOnBodylessMethod(t *testing.T) {
	s := newStub(t, ok(`[]`))
	_, err := s.client().ListSourceLanguages(context.Background(), nil, deepl.WithExtraBodyParameters(map[string]any{"x": 1}))
	var ae *deepl.ArgumentError
	if !errors.As(err, &ae) || s.count() != 0 {
		t.Fatalf("err = %v, requests = %d, want *ArgumentError without a request", err, s.count())
	}
}

func TestRequestOptionsOverrideClient(t *testing.T) {
	s := newStub(t, stubResponse{status: 500}, ok(translateOK))
	c := s.client(deepl.WithHeaders(map[string]string{"X-A": "client", "X-B": "client"}))
	_, err := c.TranslateText(context.Background(), "Hello", "DE", nil,
		deepl.WithHeaders(map[string]string{"x-b": "call"}), deepl.WithMaxRetries(0))
	if err == nil {
		t.Fatal("WithMaxRetries(0) on the call should leave the 500 unretried")
	}
	r := s.only()
	if r.Header.Get("X-A") != "client" || r.Header.Get("X-B") != "call" {
		t.Errorf("headers = %v, want the call's X-B merged over the client's X-A", r.Header)
	}
}

func TestTranslateTextsMoreResultsThanTexts(t *testing.T) {
	s := newStub(t, ok(`{"translations":[{"detected_source_language":"EN","text":"a","billed_characters":1},{"detected_source_language":"EN","text":"b","billed_characters":1}]}`))
	_, err := s.client().TranslateText(context.Background(), "Hello", "DE", nil)
	var e *deepl.Error
	if !errors.As(err, &e) || e.StatusCode != 200 || !strings.Contains(e.Message, "failed to decode") {
		t.Fatalf("err = %v, want a decode *deepl.Error with status 200", err)
	}
}

func TestPerCallHeadersDoNotLeak(t *testing.T) {
	s := newStub(t, ok(`[]`))
	c := s.client(deepl.WithHeaders(map[string]string{"X-Client": "1"}))
	if _, err := c.ListSourceLanguages(context.Background(), nil, deepl.WithHeaders(map[string]string{"X-Call": "1", "x-client": "call"})); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ListSourceLanguages(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	first, second := s.requests[0].Header, s.requests[1].Header
	if first.Get("X-Call") != "1" || first.Get("X-Client") != "call" {
		t.Errorf("first call headers = %v", first)
	}
	if second.Get("X-Call") != "" || second.Get("X-Client") != "1" {
		t.Errorf("second call headers = %v, want the client's only", second)
	}
}

func TestExtraBodyParametersNeedARequestBody(t *testing.T) {
	extra := deepl.WithExtraBodyParameters(map[string]any{"x": 1})
	ctx := context.Background()
	calls := map[string]func(*deepl.Client) error{
		"GET":    func(c *deepl.Client) error { _, err := c.GetTranslationMemory(ctx, "a", extra); return err },
		"DELETE": func(c *deepl.Client) error { return c.DeleteGlossary(ctx, "a", extra) },
		"storage PUT": func(c *deepl.Client) error {
			return c.UploadTranslationMemoryImport(ctx, deepl.TranslationMemoryImport{UploadURL: "http://example.invalid/x"}, strings.NewReader("x"), nil, extra)
		},
		"export": func(c *deepl.Client) error {
			_, err := c.ExportTranslationMemoryFile(ctx, "a", filepath.Join(os.TempDir(), "never-created.tmx"), nil, extra)
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(`{}`))
			var ae *deepl.ArgumentError
			if err := call(s.client()); !errors.As(err, &ae) || s.count() != 0 {
				t.Fatalf("err = %v, requests = %d, want *ArgumentError without a request", err, s.count())
			}
		})
	}
}

func TestTranslateTextCustomizations(t *testing.T) {
	const base = `"text":["Hello"],"target_lang":"DE","show_billed_characters":true`
	cases := []struct {
		name string
		c    *deepl.TranslationCustomizations
		body string
	}{
		{"all_fields", &deepl.TranslationCustomizations{
			GlossaryIDs:        []deepl.GlossaryID{"g1", "g2"},
			StyleRuleID:        "s1",
			CustomInstructions: []string{"Be friendly"},
			TranslationMemories: []deepl.TranslationMemoryCustomization{
				{TranslationMemoryID: "tm1", Threshold: deepl.Ptr(80)}, {TranslationMemoryID: "tm2"}},
			ExampleDocumentIDs: []deepl.ExampleDocumentID{"e1"},
			OnNoMatch:          deepl.OnNoMatchSkip,
		}, `{` + base + `,"customizations":{"glossary_ids":["g1","g2"],"style_rule_id":"s1","custom_instructions":["Be friendly"],` +
			`"translation_memories":[{"id":"tm1","threshold":80},{"id":"tm2"}],"example_document_ids":["e1"],"on_no_match":"skip"}}`},
		{"custom_instructions_only", &deepl.TranslationCustomizations{CustomInstructions: []string{"Be brief"}},
			`{` + base + `,"customizations":{"custom_instructions":["Be brief"]}}`},
		{"empty", &deepl.TranslationCustomizations{}, `{` + base + `,"customizations":{}}`},
		{"empty_non_nil_slice_sent", &deepl.TranslationCustomizations{GlossaryIDs: []deepl.GlossaryID{}, CustomInstructions: nil},
			`{` + base + `,"customizations":{"glossary_ids":[]}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(translateOK))
			if _, err := s.client().TranslateText(context.Background(), "Hello", "DE", &deepl.TranslateTextOptions{Customizations: tc.c}); err != nil {
				t.Fatal(err)
			}
			assertRequest(t, s.only(), "POST", "/v2/translate", "", tc.body)
		})
	}
}

func TestTranslateTextCustomizationsConflict(t *testing.T) {
	c := &deepl.TranslationCustomizations{}
	//nolint:staticcheck // SA1019: the deprecated options must conflict with Customizations.
	cases := []struct {
		field string
		opts  deepl.TranslateTextOptions
	}{
		{"GlossaryID", deepl.TranslateTextOptions{GlossaryID: "g", Customizations: c}},
		{"GlossaryIDs", deepl.TranslateTextOptions{GlossaryIDs: []deepl.GlossaryID{}, Customizations: c}},
		{"StyleRuleID", deepl.TranslateTextOptions{StyleRuleID: "s", Customizations: c}},
		{"StyleProfileID", deepl.TranslateTextOptions{StyleProfileID: "p", Customizations: c}},
		{"TranslationMemoryID", deepl.TranslateTextOptions{TranslationMemoryID: "tm", Customizations: c}},
		{"TranslationMemoryThreshold", deepl.TranslateTextOptions{TranslationMemoryThreshold: deepl.Ptr(80), Customizations: c}},
		{"CustomInstructions", deepl.TranslateTextOptions{CustomInstructions: []string{}, Customizations: c}},
	}
	for _, tc := range cases {
		t.Run(tc.field, func(t *testing.T) {
			s := newStub(t, ok(translateOK))
			opts := tc.opts
			_, err := s.client().TranslateTexts(context.Background(), []string{"Hello"}, "DE", &opts)
			var ae *deepl.ArgumentError
			if !errors.As(err, &ae) {
				t.Fatalf("err = %v, want *ArgumentError", err)
			}
			if want := "specify either " + tc.field + " or Customizations, not both"; !strings.Contains(err.Error(), want) {
				t.Errorf("err = %q, want it to contain %q", err, want)
			}
			if s.count() != 0 {
				t.Errorf("requests = %d, want 0", s.count())
			}
		})
	}
}

func TestTranslateTextCustomizationsResponse(t *testing.T) {
	s := newStub(t, ok(`{"translations":[`+
		`{"detected_source_language":"EN","text":"Hallo","billed_characters":5,"customizations":{"glossary_ids":["g1"],`+
		`"skipped_translation_memories":[{"translation_memory_id":"tm2","reason":"not_found"}],"translation_memory_search_capped":true}},`+
		`{"detected_source_language":"EN","text":"Welt","billed_characters":5,"customizations":{"glossary_ids":[]}}]}`))
	out, err := s.client().TranslateTexts(context.Background(), []string{"Hello", "World"}, "DE", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []*deepl.TextResultCustomizations{
		{GlossaryIDs: []deepl.GlossaryID{"g1"},
			SkippedTranslationMemories:    []deepl.SkippedTranslationMemory{{TranslationMemoryID: "tm2", Reason: "not_found"}},
			TranslationMemorySearchCapped: true},
		{GlossaryIDs: []deepl.GlossaryID{}},
	}
	for i, w := range want {
		if !reflect.DeepEqual(out[i].Customizations, w) {
			t.Errorf("translations[%d].customizations = %+v, want %+v", i, out[i].Customizations, w)
		}
	}
	if out[1].Customizations.GlossaryIDs == nil {
		t.Error("glossary_ids: [] must decode to an empty non-nil slice")
	}
}

func TestTranslateTextCustomizationsResponseMissingFields(t *testing.T) {
	s := newStub(t, ok(`{"translations":[`+
		`{"detected_source_language":"EN","text":"a","billed_characters":1},`+
		`{"detected_source_language":"EN","text":"b","billed_characters":2,"customizations":{}},`+
		`{"detected_source_language":"EN","text":"c","billed_characters":3,"customizations":{"skipped_translation_memories":[{}]}}]}`))
	out, err := s.client().TranslateTexts(context.Background(), []string{"a", "b", "c"}, "DE", nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, text := range []string{"a", "b", "c"} {
		if out[i].Text != text || out[i].DetectedSourceLang != "EN" || out[i].BilledCharacters != int64(i+1) {
			t.Errorf("translations[%d] = %+v, want the existing fields intact", i, out[i])
		}
	}
	if out[0].Customizations != nil {
		t.Errorf("absent customizations = %+v, want nil", out[0].Customizations)
	}
	if c := out[1].Customizations; c == nil || !reflect.DeepEqual(*c, deepl.TextResultCustomizations{}) || c.GlossaryIDs != nil {
		t.Errorf("empty customizations = %+v, want non-nil with zero fields", c)
	}
	if c := out[2].Customizations; c == nil || !reflect.DeepEqual(c.SkippedTranslationMemories, []deepl.SkippedTranslationMemory{{}}) {
		t.Errorf("customizations = %+v, want one zero skipped entry", c)
	}
}

func TestTranslateTextShowTranslationMemoryMatches(t *testing.T) {
	const base = `"text":["Hello"],"target_lang":"DE","show_billed_characters":true`
	cases := []struct {
		name string
		opts deepl.TranslateTextOptions
		body string
	}{
		{"true", deepl.TranslateTextOptions{ShowTranslationMemoryMatches: true},
			`{` + base + `,"show_translation_memory_matches":true}`},
		{"zero_value_not_sent", deepl.TranslateTextOptions{}, `{` + base + `}`},
		{"with_customizations", deepl.TranslateTextOptions{ShowTranslationMemoryMatches: true,
			Customizations: &deepl.TranslationCustomizations{
				TranslationMemories: []deepl.TranslationMemoryCustomization{{TranslationMemoryID: "tm1"}}}},
			`{` + base + `,"show_translation_memory_matches":true,"customizations":{"translation_memories":[{"id":"tm1"}]}}`},
		{"with_style_profile", deepl.TranslateTextOptions{ShowTranslationMemoryMatches: true, StyleProfileID: "p1"},
			`{` + base + `,"style_profile_id":"p1","show_translation_memory_matches":true}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(translateOK))
			opts := tc.opts
			if _, err := s.client().TranslateText(context.Background(), "Hello", "DE", &opts); err != nil {
				t.Fatal(err)
			}
			assertRequest(t, s.only(), "POST", "/v2/translate", "", tc.body)
		})
	}
}

func TestTranslateTextTranslationMemoryMatchesResponse(t *testing.T) {
	s := newStub(t, ok(`{"translations":[`+
		`{"detected_source_language":"EN","text":"Hallo Welt","billed_characters":5,"customizations":{"translation_memory_matches":[`+
		`{"translation_memory_id":"tm1","segment_id":"seg1","match_score":87.5,"text_ranges":[{"start":0,"end":5},{"start":5,"end":10}]}]}},`+
		`{"detected_source_language":"EN","text":"b","billed_characters":1,"customizations":{"translation_memory_matches":[`+
		`{"translation_memory_id":"tm1","segment_id":"seg2","match_score":100}]}},`+
		`{"detected_source_language":"EN","text":"c","billed_characters":1,"customizations":{"translation_memory_matches":[]}},`+
		`{"detected_source_language":"EN","text":"d","billed_characters":1,"customizations":{}}]}`))
	out, err := s.client().TranslateTexts(context.Background(), []string{"a", "b", "c", "d"}, "DE", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []deepl.TranslationMemoryMatch{{TranslationMemoryID: "tm1", SegmentID: "seg1", MatchScore: 87.5,
		TextRanges: []deepl.TextRange{{Start: 0, End: 5}, {Start: 5, End: 10}}}}
	if got := out[0].Customizations.TranslationMemoryMatches; !reflect.DeepEqual(got, want) {
		t.Errorf("matches = %+v, want %+v", got, want)
	}
	if m := out[1].Customizations.TranslationMemoryMatches; len(m) != 1 || m[0].SegmentID != "seg2" || m[0].TextRanges != nil {
		t.Errorf("match without text_ranges = %+v, want one match with nil TextRanges", m)
	}
	if m := out[2].Customizations.TranslationMemoryMatches; m == nil || len(m) != 0 {
		t.Errorf("translation_memory_matches: [] = %#v, want an empty non-nil slice", m)
	}
	if m := out[3].Customizations.TranslationMemoryMatches; m != nil {
		t.Errorf("absent translation_memory_matches = %#v, want nil", m)
	}
}
