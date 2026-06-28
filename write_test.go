package deepl_test

import (
	"context"
	"errors"
	"testing"

	deepl "github.com/DeepLcom/deepl-go"
)

func TestRephraseWritingStyle(t *testing.T) {
	c := stubClient(t, getFixture(t, "write_rephrase"))
	out, err := c.RephraseText(context.Background(), []string{"How are you?"},
		deepl.WithRephraseTargetLang("EN-US"), deepl.WithWritingStyle(deepl.WritingStyleBusiness))
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Text != "How are you doing today?" || out[0].TargetLanguage != "EN-US" {
		t.Fatalf("got %+v", out)
	}
}

func TestRephraseTone(t *testing.T) {
	c := stubClient(t, getFixture(t, "write_rephrase_tone"))
	out, err := c.RephraseText(context.Background(), []string{"How are you?"},
		deepl.WithRephraseTargetLang("EN-US"), deepl.WithTone(deepl.ToneConfident))
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Text == "" {
		t.Fatalf("got %+v", out)
	}
}

func TestRephraseStyleAndToneMutuallyExclusive(t *testing.T) {
	// Validation happens before any request; point at a closed port to prove no
	// HTTP call is made.
	c, err := deepl.New(testAuthKey, deepl.WithBaseURL("http://127.0.0.1:1"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.RephraseText(context.Background(), []string{"hi"},
		deepl.WithWritingStyle(deepl.WritingStyleBusiness), deepl.WithTone(deepl.ToneConfident))
	var ce *deepl.ConfigError
	if !errors.As(err, &ce) {
		t.Fatalf("got %v, want *ConfigError for writing_style XOR tone", err)
	}
}
