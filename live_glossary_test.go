package deepl_test

import (
	"context"
	"errors"
	"testing"
	"time"

	deepl "github.com/DeepL/deepl-go/v2"
)

// createLiveGlossary creates a glossary named after the run, deletes it when
// the test ends, and waits until the API returns it.
func createLiveGlossary(t *testing.T, c *deepl.Client, label string,
	create func(name string) (deepl.Glossary, error)) deepl.Glossary {
	t.Helper()
	ctx := context.Background()
	g, err := create(runID + "-" + label)
	if err != nil {
		t.Fatalf("create %s: %v", label, err)
	}
	t.Cleanup(func() {
		if err := c.DeleteMultilingualGlossary(ctx, g.ID); err != nil && !errors.Is(err, deepl.ErrNotFound) {
			t.Errorf("cleanup %s: %v", label, err)
		}
	})
	for i := 0; ; i++ {
		_, err := c.GetMultilingualGlossary(ctx, g.ID)
		if err == nil {
			return g
		}
		if !errors.Is(err, deepl.ErrNotFound) || i == 10 {
			t.Fatalf("get %s: %v", label, err)
		}
		time.Sleep(time.Second)
	}
}

// TestLiveMultilingualGlossary runs one glossary flow: create, get, list, get
// entries, replace a dictionary, delete. The other methods send the same
// requests with other parameters and are covered offline.
func TestLiveMultilingualGlossary(t *testing.T) {
	c := liveClient(t)
	ctx := context.Background()
	enDe := func(e deepl.GlossaryEntries) deepl.GlossaryDictionaryEntries {
		return deepl.GlossaryDictionaryEntries{SourceLang: "en", TargetLang: "de", Entries: e}
	}

	g := createLiveGlossary(t, c, "glossary", func(name string) (deepl.Glossary, error) {
		return c.CreateMultilingualGlossary(ctx, name,
			[]deepl.GlossaryDictionaryEntries{enDe(deepl.GlossaryEntries{"Hello": "Guten Tag"})}, nil)
	})
	if g.CreationTime.IsZero() || len(g.Dictionaries) != 1 || g.Dictionaries[0].EntryCount != 1 {
		t.Fatalf("create: got %+v", g)
	}

	fetched, err := c.GetMultilingualGlossary(ctx, g.ID)
	if err != nil || fetched.ID != g.ID || fetched.Name != g.Name {
		t.Fatalf("get: %+v, %v", fetched, err)
	}

	all, err := c.ListMultilingualGlossaries(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	found := false
	for _, x := range all {
		found = found || x.ID == g.ID
	}
	if !found {
		t.Errorf("list does not contain %s", g.ID)
	}

	d, err := c.GetMultilingualGlossaryDictionaryEntries(ctx, g.ID, "en", "de")
	if err != nil || d.SourceLang != "en" || d.TargetLang != "de" || len(d.Entries) != 1 || d.Entries["Hello"] != "Guten Tag" {
		t.Fatalf("entries: %+v, %v", d, err)
	}

	info, err := c.ReplaceMultilingualGlossaryDictionary(ctx, g.ID, enDe(deepl.GlossaryEntries{"one": "eins", "two": "zwei"}), nil)
	if err != nil || info.EntryCount != 2 {
		t.Fatalf("replace dictionary: %+v, %v", info, err)
	}

	if err := c.DeleteMultilingualGlossary(ctx, g.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
}
