package deepl_test

import (
	"context"
	"errors"
	"testing"

	deepl "github.com/DeepL/deepl-go/v2"
)

func TestLiveSpokenTerms(t *testing.T) {
	c := liveClient(t)
	ctx := context.Background()
	name := runID + "-spoken"
	st, err := c.CreateSpokenTerms(ctx, name,
		[]deepl.SpokenTermsEntries{{Lang: "en", Entries: []string{"DeepL", " webhook "}}}, nil)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		if err := c.DeleteSpokenTerms(ctx, st.ID); err != nil && !errors.Is(err, deepl.ErrNotFound) {
			t.Errorf("cleanup: %v", err)
		}
	})
	if st.ID == "" || st.Name != name || st.CreationTime.IsZero() ||
		len(st.TermLists) != 1 || st.TermLists[0] != (deepl.SpokenTermsList{Lang: "en", EntryCount: 2}) {
		t.Fatalf("create: got %+v", st)
	}

	fetched, err := c.GetSpokenTerms(ctx, deepl.SpokenTermsID(st.ID))
	if err != nil || fetched.ID != st.ID || fetched.Name != name {
		t.Fatalf("get: %+v, %v", fetched, err)
	}

	all, err := c.ListSpokenTerms(ctx, nil)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	found := false
	for _, x := range all {
		found = found || x.ID == st.ID
	}
	if !found {
		t.Errorf("list does not contain %s", st.ID)
	}

	entries, err := c.GetSpokenTermsEntries(ctx, st.ID, "en")
	if err != nil || entries.Lang != "en" || len(entries.Entries) != 2 {
		t.Fatalf("entries: %+v, %v", entries, err)
	}

	updated, err := c.UpdateSpokenTerms(ctx, st.ID, &deepl.UpdateSpokenTermsOptions{
		Name:      name + "-renamed",
		TermLists: []deepl.SpokenTermsEntries{{Lang: "en", Entries: []string{"endpoint"}}},
	})
	if err != nil || updated.Name != name+"-renamed" || len(updated.TermLists) != 1 || updated.TermLists[0].EntryCount != 3 {
		t.Fatalf("update: %+v, %v", updated, err)
	}

	list, err := c.ReplaceSpokenTermsList(ctx, st.ID, deepl.SpokenTermsEntries{Lang: "de", Entries: []string{"Schnittstelle"}}, nil)
	if err != nil || list != (deepl.SpokenTermsList{Lang: "de", EntryCount: 1}) {
		t.Fatalf("replace list: %+v, %v", list, err)
	}

	if err := c.DeleteSpokenTermsList(ctx, st.ID, "de"); err != nil {
		t.Fatalf("delete list: %v", err)
	}
	if err := c.DeleteSpokenTerms(ctx, st.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
}
