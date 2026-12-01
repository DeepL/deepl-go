package deepl_test

import (
	"context"
	"testing"
)

func TestLiveTranslateText(t *testing.T) {
	out, err := liveClient(t).TranslateText(context.Background(), "Hello, world!", "DE", nil)
	if err != nil {
		t.Fatalf("live translation: %v", err)
	}
	if out.Text == "" || out.DetectedSourceLang == "" || out.BilledCharacters <= 0 {
		t.Fatalf("got %+v", out)
	}
}
