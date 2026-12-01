package deepl_test

import (
	"context"
	"testing"

	deepl "github.com/DeepL/deepl-go/v2"
)

func TestLiveRephrase(t *testing.T) {
	out, err := liveClient(t).RephraseText(context.Background(),
		"This is a sentence that could be written more clearly.", nil)
	if err != nil {
		t.Fatalf("live rephrase: %v", err)
	}
	if out.Text == "" || out.DetectedSourceLang == "" {
		t.Fatalf("got %+v", out)
	}
}

func TestLiveCorrect(t *testing.T) {
	out, err := liveClient(t).CorrectText(context.Background(),
		"this is a example sentence to imprve",
		&deepl.CorrectTextOptions{TargetLang: "en-US"})
	if err != nil {
		t.Fatalf("live correct: %v", err)
	}
	if out.Text == "" || out.DetectedSourceLang == "" || out.TargetLang == "" {
		t.Fatalf("got %+v", out)
	}
}
