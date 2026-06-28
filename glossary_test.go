package deepl_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	deepl "github.com/DeepLcom/deepl-go"
)

const glossaryID = "def3a26b-3e84-45b3-84ae-0c0aaf3525f7"

func TestGlossaryCreate(t *testing.T) {
	c := stubClient(t, getFixture(t, "glossary_create"))
	g, err := c.CreateGlossary(context.Background(), "My Glossary", []deepl.GlossaryDictionary{{
		SourceLang:    "en",
		TargetLang:    "de",
		Entries:       "Hello\tGuten Tag",
		EntriesFormat: deepl.EntriesFormatTSV,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if g.GlossaryID != glossaryID || len(g.Dictionaries) != 1 || g.Dictionaries[0].EntryCount != 1 {
		t.Fatalf("got %+v", g)
	}
}

func TestGlossaryList(t *testing.T) {
	c := stubClient(t, getFixture(t, "glossary_list"))
	gs, err := c.ListGlossaries(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(gs) != 1 || gs[0].Name != "My Glossary" {
		t.Fatalf("got %+v", gs)
	}
}

func TestGlossaryGet(t *testing.T) {
	c := stubClient(t, getFixture(t, "glossary_get"))
	g, err := c.GetGlossary(context.Background(), glossaryID)
	if err != nil {
		t.Fatal(err)
	}
	if g.Name != "My Glossary" {
		t.Fatalf("got %+v", g)
	}
}

func TestGlossaryRename(t *testing.T) {
	c := stubClient(t, getFixture(t, "glossary_rename"))
	g, err := c.RenameGlossary(context.Background(), glossaryID, "Renamed Glossary")
	if err != nil {
		t.Fatal(err)
	}
	if g.Name != "Renamed Glossary" {
		t.Fatalf("got %+v", g)
	}
}

func TestGlossaryGetEntries(t *testing.T) {
	c := stubClient(t, getFixture(t, "glossary_get_entries"))
	d, err := c.GetGlossaryEntries(context.Background(), glossaryID, "en", "de")
	if err != nil {
		t.Fatal(err)
	}
	if d.Entries != "Hello\tGuten Tag" || d.EntriesFormat != deepl.EntriesFormatTSV {
		t.Fatalf("got %+v", d)
	}
}

func TestGlossaryReplaceDictionary(t *testing.T) {
	c := stubClient(t, getFixture(t, "glossary_replace_dictionary"))
	info, err := c.ReplaceGlossaryDictionary(context.Background(), glossaryID, deepl.GlossaryDictionary{
		SourceLang:    "en",
		TargetLang:    "de",
		Entries:       "Hello\tGuten Tag\nGoodbye\tTschüss",
		EntriesFormat: deepl.EntriesFormatTSV,
	})
	if err != nil {
		t.Fatal(err)
	}
	if info.EntryCount != 2 {
		t.Fatalf("got %+v", info)
	}
}

func TestGlossaryDeleteDictionary(t *testing.T) {
	c := stubClient(t, getFixture(t, "glossary_delete_dictionary"))
	if err := c.DeleteGlossaryDictionary(context.Background(), glossaryID, "en", "de"); err != nil {
		t.Fatal(err)
	}
}

func TestGlossaryDelete(t *testing.T) {
	c := stubClient(t, getFixture(t, "glossary_delete"))
	if err := c.DeleteGlossary(context.Background(), glossaryID); err != nil {
		t.Fatal(err)
	}
}

func TestGlossaryCreateNotRetriedOn5xx(t *testing.T) {
	var hits int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	_, err := clientFor(t, server).CreateGlossary(context.Background(), "g", nil)
	if err == nil {
		t.Fatal("expected an error from a 503 create")
	}
	if n := atomic.LoadInt32(&hits); n != 1 {
		t.Errorf("create attempted %d times; a non-idempotent create must not be retried", n)
	}
}
