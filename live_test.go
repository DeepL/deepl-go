package deepl_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	deepl "github.com/DeepLcom/deepl-go"
)

// liveClient returns a client built from DEEPL_API_KEY, or skips the test when
// the key is unset — so `go test ./...` stays hermetic without a key. A
// non-empty DEEPL_SERVER_URL overrides the API base URL.
func liveClient(t *testing.T) *deepl.Client {
	t.Helper()
	key := os.Getenv("DEEPL_API_KEY")
	if key == "" {
		t.Skip("DEEPL_API_KEY not set; skipping live test")
	}
	var opts []deepl.Option
	if u := os.Getenv("DEEPL_SERVER_URL"); u != "" {
		opts = append(opts, deepl.WithBaseURL(u))
	}
	c, err := deepl.New(key, opts...)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c
}

func TestLiveTranslateText(t *testing.T) {
	c := liveClient(t)
	out, err := c.TranslateText(context.Background(), []string{"Hello, world!"}, "DE")
	if err != nil {
		t.Fatalf("live translation: %v", err)
	}
	if len(out) != 1 || out[0].Text == "" {
		t.Fatalf("got %+v", out)
	}
	t.Logf("live EN->DE: %q", out[0].Text)
}

func TestLiveUsage(t *testing.T) {
	c := liveClient(t)
	if _, err := c.GetUsage(context.Background()); err != nil {
		t.Fatalf("live usage: %v", err)
	}
}

func TestLiveRephrase(t *testing.T) {
	c := liveClient(t)
	out, err := c.RephraseText(context.Background(),
		[]string{"This is a sentence that could be written more clearly."})
	if err != nil {
		t.Fatalf("live rephrase: %v", err)
	}
	if len(out) != 1 || out[0].Text == "" {
		t.Fatalf("got %+v", out)
	}
}

func TestLiveGlossaryCRUD(t *testing.T) {
	c := liveClient(t)
	ctx := context.Background()

	created, err := c.CreateGlossary(ctx, "deepl-go live test glossary", []deepl.GlossaryDictionary{{
		SourceLang:    "en",
		TargetLang:    "de",
		Entries:       "Hello\tGuten Tag",
		EntriesFormat: deepl.EntriesFormatTSV,
	}})
	if err != nil {
		t.Fatalf("live glossary create: %v", err)
	}
	// Always clean up the remote resource.
	defer func() {
		if err := c.DeleteGlossary(ctx, created.GlossaryID); err != nil {
			t.Errorf("live glossary cleanup: %v", err)
		}
	}()

	fetched, err := c.GetGlossary(ctx, created.GlossaryID)
	if err != nil {
		t.Fatalf("live glossary get: %v", err)
	}
	if fetched.GlossaryID != created.GlossaryID {
		t.Errorf("get returned %s, want %s", fetched.GlossaryID, created.GlossaryID)
	}
}

func TestLiveDocumentRoundTrip(t *testing.T) {
	c := liveClient(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "in.txt")
	out := filepath.Join(dir, "out.txt")
	if err := os.WriteFile(in, []byte("Hello, world! This is a small document."), 0o644); err != nil {
		t.Fatal(err)
	}

	status, err := c.TranslateDocumentFromFile(context.Background(), in, out, "DE")
	if err != nil {
		t.Fatalf("live document round trip: %v", err)
	}
	if status.Status != deepl.DocStatusDone {
		t.Fatalf("status = %v, want done", status.Status)
	}
	b, err := os.ReadFile(out)
	if err != nil || len(b) == 0 {
		t.Fatalf("translated document empty: %v", err)
	}
}
