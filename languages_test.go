package deepl_test

import (
	"context"
	"testing"
)

func TestGetSourceLanguages(t *testing.T) {
	s := newStub(t, ok(`[{"language":"EN","name":"English"},{"language":"DE","name":"German"}]`))
	langs, err := s.client().GetSourceLanguages(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(langs) != 2 || langs[0].Code != "EN" || langs[0].Name != "English" {
		t.Fatalf("got %+v", langs)
	}
	assertRequest(t, s.only(), "GET", "/v2/languages", "type=source", "")
}

func TestGetTargetLanguages(t *testing.T) {
	s := newStub(t, ok(`[{"language":"DE","name":"German","supports_formality":true},{"language":"EN-GB","name":"English (British)","supports_formality":false}]`))
	langs, err := s.client().GetTargetLanguages(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(langs) != 2 || !langs[0].SupportsFormality || langs[1].SupportsFormality {
		t.Fatalf("got %+v", langs)
	}
	assertRequest(t, s.only(), "GET", "/v2/languages", "type=target", "")
}

func TestGetUsage(t *testing.T) {
	s := newStub(t, ok(`{"character_count":1250000,"character_limit":1250000,"document_count":3,"document_limit":1000}`))
	u, err := s.client().GetUsage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if u.Character == nil || !u.Character.LimitReached() || !u.AnyLimitReached() {
		t.Errorf("character usage = %+v, want limit reached", u.Character)
	}
	if u.Document == nil || u.Document.LimitReached() || u.TeamDocument != nil {
		t.Errorf("usage = %+v", u)
	}
	assertRequest(t, s.only(), "GET", "/v2/usage", "", "")
}

func TestGetGlossaryLanguagePairs(t *testing.T) {
	s := newStub(t, ok(`{"supported_languages":[{"source_lang":"en","target_lang":"de"},{"source_lang":"de","target_lang":"en"}]}`))
	pairs, err := s.client().GetGlossaryLanguagePairs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(pairs) != 2 || pairs[0].SourceLang != "en" || pairs[0].TargetLang != "de" {
		t.Fatalf("got %+v", pairs)
	}
	assertRequest(t, s.only(), "GET", "/v2/glossary-language-pairs", "", "")
}
