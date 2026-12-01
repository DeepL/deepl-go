package deepl_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	deepl "github.com/DeepL/deepl-go/v2"
)

const (
	spokenID       = "def3a26b-3e84-45b3-84ae-0c0aaf3525f7"
	spokenJSON     = `{"spoken_terms_id":"def3a26b-3e84-45b3-84ae-0c0aaf3525f7","name":"Technical Terms","term_lists":[{"lang":"en","entry_count":3},{"lang":"de","entry_count":1}],"creation_time":"2025-08-03T14:16:18.329Z"}`
	spokenBareJSON = `{"spoken_terms_id":"def3a26b-3e84-45b3-84ae-0c0aaf3525f7","name":"Technical Terms","term_lists":[],"creation_time":"2025-08-03T14:16:18.329Z"}`
)

var (
	spokenTime = time.Date(2025, 8, 3, 14, 16, 18, 329_000_000, time.UTC)
	wantSpoken = deepl.SpokenTerms{
		ID:           spokenID,
		Name:         "Technical Terms",
		CreationTime: spokenTime,
		TermLists:    []deepl.SpokenTermsList{{Lang: "en", EntryCount: 3}, {Lang: "de", EntryCount: 1}},
	}
	wantSpokenBare = deepl.SpokenTerms{
		ID: spokenID, Name: "Technical Terms", CreationTime: spokenTime, TermLists: []deepl.SpokenTermsList{},
	}
)

func assertSpoken(t *testing.T, got, want deepl.SpokenTerms) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestCreateSpokenTerms(t *testing.T) {
	cases := []struct {
		name  string
		lists []deepl.SpokenTermsEntries
		opts  *deepl.CreateSpokenTermsOptions
		body  string
	}{
		{"terms are trimmed and joined", []deepl.SpokenTermsEntries{
			{Lang: "en", Entries: []string{" DeepL ", "API", "\twebhook"}},
			{Lang: "de", Entries: []string{"Schnittstelle"}},
		}, nil, `{"name":"Technical Terms","term_lists":[{"lang":"en","entries":"DeepL\nAPI\nwebhook"},{"lang":"de","entries":"Schnittstelle"}]}`},
		{"nil lists are sent as an empty list", nil, nil, `{"name":"Technical Terms","term_lists":[]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, stubResponse{status: 201, body: spokenJSON})
			st, err := s.client().CreateSpokenTerms(context.Background(), "Technical Terms", tc.lists, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			assertSpoken(t, st, wantSpoken)
			assertRequest(t, s.only(), "POST", "/v3/spoken-terms", "", tc.body)
		})
	}
}

// TestCreateSpokenTermsRetriesOnlyBeforeSent checks the create phase (B4): a
// 500 after the request was sent is not retried.
func TestCreateSpokenTermsRetriesOnlyBeforeSent(t *testing.T) {
	s := newStub(t, stubResponse{status: 500, body: `{"message":"boom"}`}, stubResponse{status: 201, body: spokenJSON})
	_, err := s.client().CreateSpokenTerms(context.Background(), "n", nil, nil)
	var de *deepl.Error
	if !errors.As(err, &de) || de.StatusCode != 500 {
		t.Fatalf("err = %v, want *Error with status 500", err)
	}
	if s.count() != 1 {
		t.Errorf("requests = %d, want 1", s.count())
	}
}

func TestListSpokenTerms(t *testing.T) {
	cases := map[string]struct {
		resp string
		want []deepl.SpokenTerms
	}{
		"collections": {`{"spoken_terms":[` + spokenJSON + `,` + spokenBareJSON + `]}`, []deepl.SpokenTerms{wantSpoken, wantSpokenBare}},
		"none":        {`{"spoken_terms":[]}`, []deepl.SpokenTerms{}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(tc.resp))
			got, err := s.client().ListSpokenTerms(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
			assertRequest(t, s.only(), "GET", "/v3/spoken-terms", "", "")
		})
	}
}

func TestGetSpokenTerms(t *testing.T) {
	s := newStub(t, ok(spokenJSON))
	st, err := s.client().GetSpokenTerms(context.Background(), spokenID)
	if err != nil {
		t.Fatal(err)
	}
	assertSpoken(t, st, wantSpoken)
	assertRequest(t, s.only(), "GET", "/v3/spoken-terms/"+spokenID, "", "")
}

func TestSpokenTermsIDIsEscaped(t *testing.T) {
	s := newStub(t, ok(spokenJSON))
	if _, err := s.client().GetSpokenTerms(context.Background(), deepl.SpokenTermsID("a b/c")); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "GET", "/v3/spoken-terms/a%20b%2Fc", "", "")
}

func TestUpdateSpokenTerms(t *testing.T) {
	cases := []struct {
		name string
		opts *deepl.UpdateSpokenTermsOptions
		body string
	}{
		{"nil options", nil, `{}`},
		{"name only", &deepl.UpdateSpokenTermsOptions{Name: "Renamed"}, `{"name":"Renamed"}`},
		{"term lists only", &deepl.UpdateSpokenTermsOptions{
			TermLists: []deepl.SpokenTermsEntries{{Lang: "en", Entries: []string{"authentication ", "endpoint"}}},
		}, `{"term_lists":[{"lang":"en","entries":"authentication\nendpoint"}]}`},
		{"empty term lists are sent", &deepl.UpdateSpokenTermsOptions{TermLists: []deepl.SpokenTermsEntries{}}, `{"term_lists":[]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(spokenJSON))
			st, err := s.client().UpdateSpokenTerms(context.Background(), spokenID, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			assertSpoken(t, st, wantSpoken)
			assertRequest(t, s.only(), "PATCH", "/v3/spoken-terms/"+spokenID, "", tc.body)
		})
	}
}

func TestDeleteSpokenTerms(t *testing.T) {
	s := newStub(t, stubResponse{status: 204})
	if err := s.client().DeleteSpokenTerms(context.Background(), deepl.SpokenTermsID(spokenID)); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "DELETE", "/v3/spoken-terms/"+spokenID, "", "")
}

func TestGetSpokenTermsEntries(t *testing.T) {
	cases := map[string]struct {
		resp string
		want deepl.SpokenTermsEntries
	}{
		"terms":      {`{"lang":"en","entries":"DeepL\nAPI\n\nwebhook\n"}`, deepl.SpokenTermsEntries{Lang: "en", Entries: []string{"DeepL", "API", "webhook"}}},
		"empty list": {`{"lang":"en","entries":""}`, deepl.SpokenTermsEntries{Lang: "en", Entries: []string{}}},
		"no entries": {`{"lang":"en"}`, deepl.SpokenTermsEntries{Lang: "en", Entries: []string{}}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(tc.resp))
			got, err := s.client().GetSpokenTermsEntries(context.Background(), deepl.SpokenTermsID(spokenID), "en")
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %#v, want %#v", got, tc.want)
			}
			assertRequest(t, s.only(), "GET", "/v3/spoken-terms/"+spokenID+"/entries", "lang=en", "")
		})
	}
}

func TestReplaceSpokenTermsList(t *testing.T) {
	cases := []struct {
		name string
		opts *deepl.ReplaceSpokenTermsListOptions
		body string
	}{
		{"nil options", nil, `{"lang":"en","entries":"DeepL\nAPI"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(`{"lang":"en","entry_count":2}`))
			l, err := s.client().ReplaceSpokenTermsList(context.Background(), spokenID,
				deepl.SpokenTermsEntries{Lang: "en", Entries: []string{"DeepL", " API "}}, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			if l != (deepl.SpokenTermsList{Lang: "en", EntryCount: 2}) {
				t.Fatalf("got %+v", l)
			}
			assertRequest(t, s.only(), "PUT", "/v3/spoken-terms/"+spokenID+"/term-lists", "", tc.body)
		})
	}
}

func TestDeleteSpokenTermsList(t *testing.T) {
	s := newStub(t, stubResponse{status: 204})
	if err := s.client().DeleteSpokenTermsList(context.Background(), spokenID, "de"); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "DELETE", "/v3/spoken-terms/"+spokenID+"/term-lists", "lang=de", "")
}

// TestSpokenTermsArgumentErrors has one case per argument error the methods
// return; none sends a request.
func TestSpokenTermsArgumentErrors(t *testing.T) {
	ctx := context.Background()
	id := deepl.SpokenTermsID(spokenID)
	good := deepl.SpokenTermsEntries{Lang: "en", Entries: []string{"DeepL"}}
	type call func(*deepl.Client) error
	create := func(lists ...deepl.SpokenTermsEntries) call {
		return func(c *deepl.Client) error { _, err := c.CreateSpokenTerms(ctx, "n", lists, nil); return err }
	}
	get := func(r deepl.SpokenTermsID) call {
		return func(c *deepl.Client) error { _, err := c.GetSpokenTerms(ctx, r); return err }
	}
	update := func(r deepl.SpokenTermsID, lists ...deepl.SpokenTermsEntries) call {
		return func(c *deepl.Client) error {
			_, err := c.UpdateSpokenTerms(ctx, r, &deepl.UpdateSpokenTermsOptions{Name: "n", TermLists: lists})
			return err
		}
	}
	del := func(r deepl.SpokenTermsID) call {
		return func(c *deepl.Client) error { return c.DeleteSpokenTerms(ctx, r) }
	}
	entries := func(r deepl.SpokenTermsID, lang string) call {
		return func(c *deepl.Client) error { _, err := c.GetSpokenTermsEntries(ctx, r, lang); return err }
	}
	replace := func(r deepl.SpokenTermsID, e deepl.SpokenTermsEntries) call {
		return func(c *deepl.Client) error { _, err := c.ReplaceSpokenTermsList(ctx, r, e, nil); return err }
	}
	delList := func(r deepl.SpokenTermsID, lang string) call {
		return func(c *deepl.Client) error { return c.DeleteSpokenTermsList(ctx, r, lang) }
	}
	cases := map[string]call{
		"Create: term empty after trimming": create(good, deepl.SpokenTermsEntries{Lang: "de", Entries: []string{"ok", "  "}}),
		"Create: term with a newline":       create(deepl.SpokenTermsEntries{Lang: "en", Entries: []string{"a\nb"}}),
		"Create: term with a C1 character":  create(deepl.SpokenTermsEntries{Lang: "en", Entries: []string{"a\u0085b"}}),
		"Create: term with U+2028":          create(deepl.SpokenTermsEntries{Lang: "en", Entries: []string{"a\u2028b"}}),
		"Create: empty lang":                create(deepl.SpokenTermsEntries{Entries: []string{"DeepL"}}),
		"Get: empty id":                     get(""),
		"Update: empty id":                  update(""),
		"Update: invalid term":              update(id, deepl.SpokenTermsEntries{Lang: "en", Entries: []string{""}}),
		"Update: empty lang":                update(id, deepl.SpokenTermsEntries{Entries: []string{"DeepL"}}),
		"Delete: empty id":                  del(""),
		"GetEntries: empty id":              entries("", "en"),
		"GetEntries: empty lang":            entries(id, ""),
		"ReplaceList: empty id":             replace("", good),
		"ReplaceList: invalid term":         replace(id, deepl.SpokenTermsEntries{Lang: "en", Entries: []string{"a\tb"}}),
		"ReplaceList: empty lang":           replace(id, deepl.SpokenTermsEntries{Entries: []string{"DeepL"}}),
		"DeleteList: empty id":              delList("", "en"),
		"DeleteList: empty lang":            delList(id, ""),
	}
	for name, fn := range cases {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(spokenJSON))
			var ae *deepl.ArgumentError
			if err := fn(s.client()); !errors.As(err, &ae) {
				t.Fatalf("err = %v, want *ArgumentError", err)
			}
			if s.count() != 0 {
				t.Errorf("requests = %d, want 0", s.count())
			}
		})
	}
}

func TestCreateSpokenTermsWithoutTermListsSendsAnEmptyList(t *testing.T) {
	s := newStub(t, stubResponse{status: 201, body: spokenJSON})
	if _, err := s.client().CreateSpokenTerms(context.Background(), "n", nil, nil); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "POST", "/v3/spoken-terms", "", `{"name":"n","term_lists":[]}`)
}

func TestCreateSpokenTermsRejectsAnEmptyName(t *testing.T) {
	s := newStub(t, ok(`{}`))
	_, err := s.client().CreateSpokenTerms(context.Background(), "", []deepl.SpokenTermsEntries{{Lang: "en", Entries: []string{"a"}}}, nil)
	var ae *deepl.ArgumentError
	if !errors.As(err, &ae) || s.count() != 0 {
		t.Fatalf("err = %v, requests = %d, want *ArgumentError without a request", err, s.count())
	}
}
