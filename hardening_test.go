package deepl_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	deepl "github.com/DeepLcom/deepl-go"
)

// serveJSON starts a server that answers every request with status 200 and the
// given body, and returns a client pointed at it.
func serveJSON(t *testing.T, body string) *deepl.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return clientFor(t, server)
}

func TestMalformedBodyIsDecodeErrorNotNetwork(t *testing.T) {
	c := serveJSON(t, "this is not json{")
	_, err := c.TranslateText(context.Background(), []string{"Hello"}, "DE")
	if !errors.As(err, new(*deepl.DecodeError)) {
		t.Fatalf("malformed body → %v, want *DecodeError", err)
	}
	if errors.As(err, new(*deepl.NetworkError)) {
		t.Error("a malformed body must not be classified as a NetworkError")
	}
}

func TestUnknownEnumOverWireFailsClosed(t *testing.T) {
	c := serveJSON(t, `{"translations":[{"detected_source_language":"EN","text":"Hallo","model_type_used":"bogus"}]}`)
	_, err := c.TranslateText(context.Background(), []string{"Hello"}, "DE")
	if !errors.As(err, new(*deepl.DecodeError)) {
		t.Fatalf("unknown enum over the wire → %v, want *DecodeError", err)
	}
}

func TestNegativeUnsignedCounterFailsClosed(t *testing.T) {
	c := serveJSON(t, `{"character_count":-5,"character_limit":100}`)
	_, err := c.GetUsage(context.Background())
	if !errors.As(err, new(*deepl.DecodeError)) {
		t.Fatalf("negative counter → %v, want *DecodeError", err)
	}
}
