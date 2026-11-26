package deepl_test

import (
	"context"
	"errors"
	"testing"

	deepl "github.com/DeepLcom/deepl-go"
)

const rephraseOK = `{"improvements":[{"detected_source_language":"EN","target_language":"EN-US","text":"How are you doing today?"}]}`

func TestRephraseText(t *testing.T) {
	cases := []struct {
		name string
		opt  deepl.RephraseOption
		body string
	}{
		{"writing_style", deepl.WithWritingStyle(deepl.WritingStyleBusiness),
			`{"text":["How are you?"],"target_lang":"EN-US","writing_style":"business"}`},
		{"tone", deepl.WithTone(deepl.ToneConfident),
			`{"text":["How are you?"],"target_lang":"EN-US","tone":"confident"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(rephraseOK))
			out, err := s.client().RephraseText(context.Background(), []string{"How are you?"},
				deepl.WithRephraseTargetLang("EN-US"), tc.opt)
			if err != nil {
				t.Fatal(err)
			}
			if len(out) != 1 || out[0].Text != "How are you doing today?" || out[0].TargetLanguage != "EN-US" {
				t.Fatalf("got %+v", out)
			}
			assertRequest(t, s.only(), "POST", "/v2/write/rephrase", "", tc.body)
		})
	}
}

func TestRephraseStyleAndToneMutuallyExclusive(t *testing.T) {
	s := newStub(t, ok(rephraseOK))
	_, err := s.client().RephraseText(context.Background(), []string{"hi"},
		deepl.WithWritingStyle(deepl.WritingStyleBusiness), deepl.WithTone(deepl.ToneConfident))
	var ae *deepl.ArgumentError
	if !errors.As(err, &ae) {
		t.Fatalf("got %v, want *ArgumentError", err)
	}
	if s.count() != 0 {
		t.Errorf("an argument error must come before any request, got %d", s.count())
	}
}
