package deepl_test

import (
	"context"
	"errors"
	"testing"

	deepl "github.com/DeepLcom/deepl-go"
)

func TestMalformedBodyIsErrorWithoutKind(t *testing.T) {
	s := newStub(t, ok("this is not json{"))
	_, err := s.client().TranslateText(context.Background(), []string{"Hello"}, "DE")
	var de *deepl.Error
	if !errors.As(err, &de) || de.HTTPStatusCode != 200 || de.ShouldRetry {
		t.Fatalf("malformed body → %#v, want *Error with status 200", err)
	}
	if errors.Is(err, deepl.ErrConnection) {
		t.Error("a malformed body must not be a connection error")
	}
	if s.count() != 1 {
		t.Errorf("requests = %d, want 1 (a parse failure is not retried)", s.count())
	}
}
