package deepl_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	deepl "github.com/DeepL/deepl-go/v2"
)

func TestGetUsage(t *testing.T) {
	s := newStub(t, ok(`{"character_count":1250000,"character_limit":1250000,
"api_key_character_count":900,"api_key_character_limit":0,
"speech_to_text_minutes_count":12,"speech_to_text_minutes_limit":600,
"speech_to_speech_minutes_count":3,"speech_to_speech_minutes_limit":60,
"document_count":3,"document_limit":1000,"team_document_count":1,"team_document_limit":5,
"products":[{"product_type":"translate","billing_unit":"characters","api_key_unit_count":900,"account_unit_count":5000,"character_count":5000},
{"product_type":"speech_to_text"}],
"start_time":"2026-11-01T00:00:00Z","end_time":"2026-12-01T00:00:00Z"}`))
	u, err := s.client().GetUsage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	want := deepl.Usage{
		Character:             &deepl.UsageDetail{Count: 1250000, Limit: 1250000},
		APIKeyCharacter:       &deepl.UsageDetail{Count: 900, Limit: 0},
		SpeechToTextMinutes:   &deepl.UsageDetail{Count: 12, Limit: 600},
		SpeechToSpeechMinutes: &deepl.UsageDetail{Count: 3, Limit: 60},
		Products: []deepl.UsageProduct{
			{ProductType: "translate", BillingUnit: "characters", APIKeyUnitCount: 900, AccountUnitCount: 5000},
			{ProductType: "speech_to_text"},
		},
	}
	if !u.StartTime.Equal(start) || !u.EndTime.Equal(end) {
		t.Errorf("start/end = %v/%v, want %v/%v", u.StartTime, u.EndTime, start, end)
	}
	u.StartTime, u.EndTime = time.Time{}, time.Time{}
	if !reflect.DeepEqual(u, want) {
		t.Errorf("got %#v\nwant %#v", u, want)
	}
	assertRequest(t, s.only(), "GET", "/v2/usage", "", "")
}

func TestGetUsageAbsentFields(t *testing.T) {
	// A detail needs both its count and its limit; the rest is absent.
	s := newStub(t, ok(`{"character_count":10,"character_limit":100,"api_key_character_count":5,"speech_to_text_minutes_limit":60}`))
	u, err := s.client().GetUsage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := deepl.Usage{Character: &deepl.UsageDetail{Count: 10, Limit: 100}}
	if !reflect.DeepEqual(u, want) {
		t.Errorf("got %#v\nwant %#v", u, want)
	}
}

func TestGetUsageUnparseableTime(t *testing.T) {
	// A value that is not an RFC 3339 time fails the call with the decode error.
	for _, start := range []string{`"November 2026"`, `12345`} {
		s := newStub(t, ok(`{"character_count":10,"character_limit":100,"start_time":`+start+`}`))
		_, err := s.client().GetUsage(context.Background())
		var de *deepl.Error
		if !errors.As(err, &de) || de.StatusCode != 200 || !strings.Contains(de.Message, "decode") {
			t.Errorf("start_time %s: got %#v, want the decode error", start, err)
		}
	}
}

func TestUsageAnyCharacterLimitReached(t *testing.T) {
	tests := []struct {
		name string
		body string
		want bool
	}{
		{"character reached", `{"character_count":100,"character_limit":100}`, true},
		{"api key character reached", `{"character_count":1,"character_limit":100,"api_key_character_count":7,"api_key_character_limit":5}`, true},
		{"neither reached", `{"character_count":1,"character_limit":100,"api_key_character_count":1,"api_key_character_limit":5}`, false},
		{"only speech minutes reached", `{"character_count":1,"character_limit":100,"speech_to_text_minutes_count":60,"speech_to_text_minutes_limit":60,"speech_to_speech_minutes_count":9,"speech_to_speech_minutes_limit":9}`, false},
		{"only documents reached", `{"character_count":1,"character_limit":100,"document_count":5,"document_limit":5,"team_document_count":5,"team_document_limit":5}`, false},
		{"no details", `{}`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, err := newStub(t, ok(tt.body)).client().GetUsage(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if got := u.AnyCharacterLimitReached(); got != tt.want {
				t.Errorf("AnyCharacterLimitReached() = %v, want %v", got, tt.want)
			}
		})
	}
}

// translateTextLanguages is a /v3/languages?resource=translate_text response:
// "ja" is source-only, "en-GB" target-only, "de" both, with formality.
const translateTextLanguages = `[
{"lang":"de","name":"German","status":"stable","usable_as_source":true,"usable_as_target":true,"features":{"formality":{"status":"stable"}}},
{"lang":"ja","name":"Japanese","status":"stable","usable_as_source":true,"usable_as_target":false,"features":{}},
{"lang":"en-GB","name":"English (British)","status":"stable","usable_as_source":false,"usable_as_target":true}]`

func TestListSourceLanguages(t *testing.T) {
	s := newStub(t, ok(translateTextLanguages))
	langs, err := s.client().ListSourceLanguages(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []deepl.Language{{Code: "DE", Name: "German"}, {Code: "JA", Name: "Japanese"}}
	if !reflect.DeepEqual(langs, want) {
		t.Fatalf("got %+v, want %+v", langs, want)
	}
	assertRequest(t, s.only(), "GET", "/v3/languages", "resource=translate_text", "")
}

func TestListTargetLanguages(t *testing.T) {
	s := newStub(t, ok(translateTextLanguages))
	langs, err := s.client().ListTargetLanguages(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []deepl.Language{
		{Code: "DE", Name: "German", SupportsFormality: deepl.Ptr(true)},
		{Code: "EN-GB", Name: "English (British)", SupportsFormality: deepl.Ptr(false)},
	}
	if !reflect.DeepEqual(langs, want) {
		t.Fatalf("got %+v, want %+v", langs, want)
	}
	assertRequest(t, s.only(), "GET", "/v3/languages", "resource=translate_text", "")
}

func TestListGlossaryLanguages(t *testing.T) {
	s := newStub(t, ok(`[
{"lang":"de","name":"German","status":"stable","usable_as_source":true,"usable_as_target":true,"features":{}},
{"lang":"en","name":"English","status":"stable","usable_as_source":true,"usable_as_target":true,"features":{}},
{"lang":"ja","name":"Japanese","status":"stable","usable_as_source":false,"usable_as_target":true,"features":{}}]`))
	pairs, err := s.client().ListGlossaryLanguages(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []deepl.LanguagePair{
		{SourceLang: "de", TargetLang: "en"}, {SourceLang: "de", TargetLang: "ja"},
		{SourceLang: "en", TargetLang: "de"}, {SourceLang: "en", TargetLang: "ja"},
	}
	if !reflect.DeepEqual(pairs, want) {
		t.Fatalf("got %+v, want %+v", pairs, want)
	}
	assertRequest(t, s.only(), "GET", "/v3/languages", "resource=glossary", "")
}

func TestListLanguageResources(t *testing.T) {
	s := newStub(t, ok(`[
{"name":"translate_text","features":[{"name":"formality","needs_target_support":true},{"name":"glossary","needs_source_support":true,"needs_target_support":true}]},
{"name":"glossary","features":[]},
{"name":"new_resource","features":[{"name":"auto_detection"}]}]`))
	res, err := s.client().ListLanguageResources(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []deepl.LanguageResource{
		{Name: deepl.LanguageResourceNameTranslateText, Features: map[string]deepl.ResourceFeature{
			"formality": {Name: "formality", NeedsTargetSupport: true},
			"glossary":  {Name: "glossary", NeedsSourceSupport: true, NeedsTargetSupport: true},
		}},
		{Name: deepl.LanguageResourceNameGlossary, Features: map[string]deepl.ResourceFeature{}},
		{Name: "new_resource", Features: map[string]deepl.ResourceFeature{"auto_detection": {Name: "auto_detection"}}},
	}
	if !reflect.DeepEqual(res, want) {
		t.Fatalf("got %+v, want %+v", res, want)
	}
	assertRequest(t, s.only(), "GET", "/v3/languages/resources", "", "")
}

func TestListLanguagesForResource(t *testing.T) {
	body := `[
{"lang":"pt-BR","name":"Portuguese (Brazilian)","status":"beta","usable_as_source":false,"usable_as_target":true,"features":{"formality":{"status":"stable"}}},
{"lang":"de","name":"German","status":"stable","usable_as_source":true,"usable_as_target":true}]`
	want := []deepl.LanguageSupport{
		{Code: "pt-BR", Name: "Portuguese (Brazilian)", Status: "beta", UsableAsTarget: true,
			Features: map[string]deepl.LanguageFeature{"formality": {Status: "stable"}}},
		{Code: "de", Name: "German", Status: "stable", UsableAsSource: true, UsableAsTarget: true},
	}
	cases := []struct {
		name     string
		resource deepl.LanguageResourceName
		opts     *deepl.ListLanguagesForResourceOptions
		query    string
	}{
		{"no options", deepl.LanguageResourceNameWrite, nil, "resource=write"},
		{"include", deepl.LanguageResourceNameTranslateDocument,
			&deepl.ListLanguagesForResourceOptions{Include: []deepl.LanguageInclude{deepl.LanguageIncludeBeta, deepl.LanguageIncludeExternal}},
			"resource=translate_document&include=beta&include=external"},
		{"open enum", "new resource", nil, "resource=new%20resource"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(body))
			langs, err := s.client().ListLanguagesForResource(context.Background(), tc.resource, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(langs, want) {
				t.Fatalf("got %+v, want %+v", langs, want)
			}
			assertRequest(t, s.only(), "GET", "/v3/languages", tc.query, "")
		})
	}
}

func TestListLanguagesForResourceEmptyResource(t *testing.T) {
	s := newStub(t, ok(`[]`))
	_, err := s.client().ListLanguagesForResource(context.Background(), "", nil)
	var ae *deepl.ArgumentError
	if !errors.As(err, &ae) {
		t.Fatalf("err = %v, want *ArgumentError", err)
	}
	if s.count() != 0 {
		t.Errorf("requests = %d, want 0", s.count())
	}
}

func TestListLanguagesIncludeIsSent(t *testing.T) {
	inc := []deepl.LanguageInclude{deepl.LanguageIncludeBeta}
	calls := map[string]func(*deepl.Client) error{
		"source": func(c *deepl.Client) error {
			_, err := c.ListSourceLanguages(context.Background(), &deepl.ListSourceLanguagesOptions{Include: inc})
			return err
		},
		"target": func(c *deepl.Client) error {
			_, err := c.ListTargetLanguages(context.Background(), &deepl.ListTargetLanguagesOptions{Include: inc})
			return err
		},
		"glossary": func(c *deepl.Client) error {
			_, err := c.ListGlossaryLanguages(context.Background(), &deepl.ListGlossaryLanguagesOptions{Include: inc})
			return err
		},
	}
	queries := map[string]string{"source": "resource=translate_text&include=beta", "target": "resource=translate_text&include=beta", "glossary": "resource=glossary&include=beta"}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(`[]`))
			if err := call(s.client()); err != nil {
				t.Fatal(err)
			}
			assertRequest(t, s.only(), "GET", "/v3/languages", queries[name], "")
		})
	}
}
