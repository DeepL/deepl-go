package deepl_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	deepl "github.com/DeepL/deepl-go/v2"
)

const (
	glossaryID   = "def3a26b-3e84-45b3-84ae-0c0aaf3525f7"
	glossaryJSON = `{"glossary_id":"def3a26b-3e84-45b3-84ae-0c0aaf3525f7","name":"My Glossary","dictionaries":[{"source_lang":"en","target_lang":"de","entry_count":2}],"creation_time":"2021-08-03T14:16:18.329Z"}`
	dictInfoJSON = `{"source_lang":"en","target_lang":"de","entry_count":2}`
)

var wantGlossary = deepl.Glossary{
	ID:           glossaryID,
	Name:         "My Glossary",
	Dictionaries: []deepl.GlossaryDictionary{{SourceLang: "en", TargetLang: "de", EntryCount: 2}},
	CreationTime: time.Date(2021, 8, 3, 14, 16, 18, 329_000_000, time.UTC),
}

var enDePair = deepl.LanguagePair{SourceLang: "en", TargetLang: "de"}

func enDe(entries deepl.GlossaryEntries) deepl.GlossaryDictionaryEntries {
	return deepl.GlossaryDictionaryEntries{SourceLang: "en", TargetLang: "de", Entries: entries}
}

func assertGlossary(t *testing.T, got deepl.Glossary) {
	t.Helper()
	if !reflect.DeepEqual(got, wantGlossary) || got.CreationTime.Location() != time.UTC {
		t.Fatalf("got %+v, want %+v", got, wantGlossary)
	}
}

func TestGlossaryEntriesFromTSV(t *testing.T) {
	got, err := deepl.GlossaryEntriesFromTSV("Hello\tHallo\r\n\nBye\tTschüss\rcat \t Katze\n")
	if err != nil {
		t.Fatal(err)
	}
	want := deepl.GlossaryEntries{"Hello": "Hallo", "Bye": "Tschüss", "cat ": " Katze"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for name, tsv := range map[string]string{
		"missing tab":    "Hello Hallo",
		"two tabs":       "Hello\tHallo\tx",
		"duplicate term": "Hello\tHallo\nHello\tServus",
	} {
		t.Run(name, func(t *testing.T) {
			var ae *deepl.ArgumentError
			if _, err := deepl.GlossaryEntriesFromTSV(tsv); !errors.As(err, &ae) {
				t.Fatalf("err = %v, want *ArgumentError", err)
			}
		})
	}
}

func TestGlossaryEntriesToTSV(t *testing.T) {
	got, err := deepl.GlossaryEntries{"b  ": "\u00a0B\t", "a": "A"}.ToTSV()
	if err != nil {
		t.Fatal(err)
	}
	if got != "a\tA\nb\tB" {
		t.Fatalf("got %q, want sorted and trimmed entries", got)
	}
	for name, e := range map[string]deepl.GlossaryEntries{
		"empty source":     {" ": "x"},
		"empty target":     {"x": ""},
		"C0 control":       {"a\x01b": "x"},
		"tab inside":       {"a\tb": "x"},
		"newline inside":   {"x": "a\nb"},
		"C1 control":       {"a\u0085b": "x"},
		"line separator":   {"a\u2028b": "x"},
		"paragraph separ.": {"x": "a\u2029b"},
	} {
		t.Run(name, func(t *testing.T) {
			var ae *deepl.ArgumentError
			if _, err := e.ToTSV(); !errors.As(err, &ae) {
				t.Fatalf("err = %v, want *ArgumentError", err)
			}
		})
	}
}

func TestCreateGlossary(t *testing.T) {
	s := newStub(t, stubResponse{status: 201, body: glossaryJSON})
	g, err := s.client().CreateGlossary(context.Background(), "My Glossary",
		[]deepl.GlossaryDictionaryEntries{
			enDe(deepl.GlossaryEntries{"Hello": " Guten Tag ", "Bye": "Tschüss"}),
			{SourceLang: "de", TargetLang: "en", Entries: deepl.GlossaryEntries{"Hallo": "Hello"}},
		},
		nil, deepl.WithExtraBodyParameters(map[string]any{"x": 1}))
	if err != nil {
		t.Fatal(err)
	}
	assertGlossary(t, g)
	assertRequest(t, s.only(), "POST", "/v3/glossaries", "",
		`{"name":"My Glossary","dictionaries":[`+
			`{"source_lang":"en","target_lang":"de","entries":"Bye\tTschüss\nHello\tGuten Tag","entries_format":"tsv"},`+
			`{"source_lang":"de","target_lang":"en","entries":"Hallo\tHello","entries_format":"tsv"}],"x":1}`)
}

func TestGlossaryDictionaryCSV(t *testing.T) {
	csv := deepl.GlossaryDictionaryEntries{SourceLang: "en", TargetLang: "de", CSV: "Hello,Hallo\nBye,Tschüss"}
	const csvBody = `{"source_lang":"en","target_lang":"de","entries":"Hello,Hallo\nBye,Tschüss","entries_format":"csv"}`
	ctx := context.Background()

	t.Run("create", func(t *testing.T) {
		s := newStub(t, stubResponse{status: 201, body: glossaryJSON})
		if _, err := s.client().CreateGlossary(ctx, "My Glossary", []deepl.GlossaryDictionaryEntries{csv}, nil); err != nil {
			t.Fatal(err)
		}
		assertRequest(t, s.only(), "POST", "/v3/glossaries", "", `{"name":"My Glossary","dictionaries":[`+csvBody+`]}`)
	})
	t.Run("update", func(t *testing.T) {
		s := newStub(t, ok(glossaryJSON))
		if _, err := s.client().UpdateGlossaryDictionary(ctx, glossaryID, csv, nil); err != nil {
			t.Fatal(err)
		}
		assertRequest(t, s.only(), "PATCH", "/v3/glossaries/"+glossaryID, "", `{"dictionaries":[`+csvBody+`]}`)
	})
	t.Run("replace", func(t *testing.T) {
		s := newStub(t, ok(dictInfoJSON))
		if _, err := s.client().ReplaceGlossaryDictionary(ctx, glossaryID, csv, nil); err != nil {
			t.Fatal(err)
		}
		assertRequest(t, s.only(), "PUT", "/v3/glossaries/"+glossaryID+"/dictionaries", "", csvBody)
	})
}

func TestListGlossaries(t *testing.T) {
	s := newStub(t, ok(`{"glossaries":[`+glossaryJSON+`]}`))
	gs, err := s.client().ListGlossaries(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(gs) != 1 {
		t.Fatalf("got %+v", gs)
	}
	assertGlossary(t, gs[0])
	assertRequest(t, s.only(), "GET", "/v3/glossaries", "", "")
}

func TestGetGlossary(t *testing.T) {
	s := newStub(t, ok(glossaryJSON))
	g, err := s.client().GetGlossary(context.Background(), glossaryID)
	if err != nil {
		t.Fatal(err)
	}
	assertGlossary(t, g)
	assertRequest(t, s.only(), "GET", "/v3/glossaries/"+glossaryID, "", "")
}

func TestUpdateGlossary(t *testing.T) {
	cases := []struct {
		name string
		opts *deepl.UpdateGlossaryOptions
		body string
	}{
		{"nil options", nil, `{}`},
		{"empty options", &deepl.UpdateGlossaryOptions{}, `{}`},
		{"name", &deepl.UpdateGlossaryOptions{Name: "New"}, `{"name":"New"}`},
		{"dictionaries", &deepl.UpdateGlossaryOptions{
			Dictionaries: []deepl.GlossaryDictionaryEntries{enDe(deepl.GlossaryEntries{"Hi": "Hallo"})},
		}, `{"dictionaries":[{"source_lang":"en","target_lang":"de","entries":"Hi\tHallo","entries_format":"tsv"}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(glossaryJSON))
			g, err := s.client().UpdateGlossary(context.Background(), glossaryID, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			assertGlossary(t, g)
			assertRequest(t, s.only(), "PATCH", "/v3/glossaries/"+glossaryID, "", tc.body)
		})
	}
}

func TestUpdateGlossaryName(t *testing.T) {
	s := newStub(t, ok(glossaryJSON))
	g, err := s.client().UpdateGlossaryName(context.Background(), glossaryID, "Renamed", nil)
	if err != nil {
		t.Fatal(err)
	}
	assertGlossary(t, g)
	assertRequest(t, s.only(), "PATCH", "/v3/glossaries/"+glossaryID, "", `{"name":"Renamed"}`)
}

func TestUpdateGlossaryDictionary(t *testing.T) {
	s := newStub(t, ok(glossaryJSON))
	g, err := s.client().UpdateGlossaryDictionary(context.Background(), glossaryID,
		enDe(deepl.GlossaryEntries{"Hi": "Hallo"}), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertGlossary(t, g)
	assertRequest(t, s.only(), "PATCH", "/v3/glossaries/"+glossaryID, "",
		`{"dictionaries":[{"source_lang":"en","target_lang":"de","entries":"Hi\tHallo","entries_format":"tsv"}]}`)
}

func TestReplaceGlossaryDictionary(t *testing.T) {
	s := newStub(t, ok(dictInfoJSON))
	info, err := s.client().ReplaceGlossaryDictionary(context.Background(), glossaryID,
		enDe(deepl.GlossaryEntries{"Hello": "Guten Tag", "Goodbye": "Tschüss"}),
		nil)
	if err != nil {
		t.Fatal(err)
	}
	if info != (deepl.GlossaryDictionary{SourceLang: "en", TargetLang: "de", EntryCount: 2}) {
		t.Fatalf("got %+v", info)
	}
	assertRequest(t, s.only(), "PUT", "/v3/glossaries/"+glossaryID+"/dictionaries", "",
		`{"source_lang":"en","target_lang":"de","entries":"Goodbye\tTschüss\nHello\tGuten Tag","entries_format":"tsv"}`)
}

func TestGetGlossaryDictionaryEntries(t *testing.T) {
	s := newStub(t, ok(`{"dictionaries":[{"source_lang":"en","target_lang":"de","entries":"Hello\tGuten Tag\nBye\tTschüss","entries_format":"tsv"}]}`))
	d, err := s.client().GetGlossaryDictionaryEntries(context.Background(), glossaryID, enDePair)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d, enDe(deepl.GlossaryEntries{"Hello": "Guten Tag", "Bye": "Tschüss"})) {
		t.Fatalf("got %+v", d)
	}
	assertRequest(t, s.only(), "GET", "/v3/glossaries/"+glossaryID+"/entries", "source_lang=en&target_lang=de", "")
}

func TestGetGlossaryDictionaryEntriesNoDictionary(t *testing.T) {
	s := newStub(t, ok(`{"dictionaries":[]}`))
	_, err := s.client().GetGlossaryDictionaryEntries(context.Background(), glossaryID, enDePair)
	var de *deepl.Error
	if !errors.Is(err, deepl.ErrNotFound) || !errors.As(err, &de) || de.ShouldRetry || de.StatusCode != 0 {
		t.Fatalf("got %#v, want ErrNotFound without a status", err)
	}
	if strings.Contains(err.Error(), "HTTP") {
		t.Errorf("message %q names an HTTP status", err)
	}
}

func TestGetGlossaryDictionaryEntriesBadTSV(t *testing.T) {
	s := newStub(t, ok(`{"dictionaries":[{"source_lang":"en","target_lang":"de","entries":"no tab","entries_format":"tsv"}]}`))
	_, err := s.client().GetGlossaryDictionaryEntries(context.Background(), glossaryID, enDePair)
	var de *deepl.Error
	if !errors.As(err, &de) || de.StatusCode != 200 {
		t.Fatalf("got %#v, want a *deepl.Error for the unparsable response", err)
	}
}

func TestDeleteGlossaryDictionary(t *testing.T) {
	s := newStub(t)
	if err := s.client().DeleteGlossaryDictionary(context.Background(), glossaryID, enDePair); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "DELETE", "/v3/glossaries/"+glossaryID+"/dictionaries", "source_lang=en&target_lang=de", "")
}

func TestDeleteGlossary(t *testing.T) {
	s := newStub(t)
	if err := s.client().DeleteGlossary(context.Background(), glossaryID); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "DELETE", "/v3/glossaries/"+glossaryID, "", "")
}

// TestGlossaryArgumentErrors has one case per argument error the
// methods return; none sends a request.
func TestGlossaryArgumentErrors(t *testing.T) {
	ctx := context.Background()
	id := deepl.GlossaryID(glossaryID)
	good := enDe(deepl.GlossaryEntries{"a": "b"})
	bad := enDe(deepl.GlossaryEntries{"a": " "})
	noEntries := enDe(nil)
	both := deepl.GlossaryDictionaryEntries{SourceLang: "en", TargetLang: "de", Entries: deepl.GlossaryEntries{"a": "b"}, CSV: "a,b"}
	noSource := deepl.GlossaryDictionaryEntries{TargetLang: "de", Entries: deepl.GlossaryEntries{"a": "b"}}
	noTarget := deepl.GlossaryDictionaryEntries{SourceLang: "en", Entries: deepl.GlossaryEntries{"a": "b"}}
	dicts := func(d ...deepl.GlossaryDictionaryEntries) []deepl.GlossaryDictionaryEntries {
		return d
	}
	type call func(*deepl.Client) error
	create := func(name string, d []deepl.GlossaryDictionaryEntries) call {
		return func(c *deepl.Client) error { _, err := c.CreateGlossary(ctx, name, d, nil); return err }
	}
	get := func(g deepl.GlossaryID) call {
		return func(c *deepl.Client) error { _, err := c.GetGlossary(ctx, g); return err }
	}
	update := func(g deepl.GlossaryID, d ...deepl.GlossaryDictionaryEntries) call {
		return func(c *deepl.Client) error {
			_, err := c.UpdateGlossary(ctx, g, &deepl.UpdateGlossaryOptions{Dictionaries: d})
			return err
		}
	}
	rename := func(g deepl.GlossaryID, name string) call {
		return func(c *deepl.Client) error { _, err := c.UpdateGlossaryName(ctx, g, name, nil); return err }
	}
	updateDict := func(g deepl.GlossaryID, d deepl.GlossaryDictionaryEntries) call {
		return func(c *deepl.Client) error {
			_, err := c.UpdateGlossaryDictionary(ctx, g, d, nil)
			return err
		}
	}
	replace := func(g deepl.GlossaryID, d deepl.GlossaryDictionaryEntries) call {
		return func(c *deepl.Client) error {
			_, err := c.ReplaceGlossaryDictionary(ctx, g, d, nil)
			return err
		}
	}
	entries := func(g deepl.GlossaryID, src, tgt string) call {
		return func(c *deepl.Client) error {
			_, err := c.GetGlossaryDictionaryEntries(ctx, g, deepl.LanguagePair{SourceLang: src, TargetLang: tgt})
			return err
		}
	}
	delDict := func(g deepl.GlossaryID, src, tgt string) call {
		return func(c *deepl.Client) error {
			return c.DeleteGlossaryDictionary(ctx, g, deepl.LanguagePair{SourceLang: src, TargetLang: tgt})
		}
	}
	del := func(g deepl.GlossaryID) call {
		return func(c *deepl.Client) error { return c.DeleteGlossary(ctx, g) }
	}

	cases := map[string]call{
		"Create: empty name":            create("", dicts(good)),
		"Create: no dictionaries":       create("g", nil),
		"Create: dictionary no entries": create("g", dicts(good, noEntries)),
		"Create: both Entries and CSV":  create("g", dicts(both)),
		"Create: invalid term":          create("g", dicts(bad)),
		"Create: empty sourceLang":      create("g", dicts(noSource)),
		"Create: empty targetLang":      create("g", dicts(noTarget)),
		"Get: empty id":                 get(""),
		"Update: empty id":              update(""),
		"Update: both Entries and CSV":  update(id, both),
		"Update: invalid term":          update(id, bad),
		"Update: empty sourceLang":      update(id, noSource),
		"Update: empty targetLang":      update(id, noTarget),
		"UpdateName: empty id":          rename("", "n"),
		"UpdateName: empty name":        rename(id, ""),
		"UpdateDict: empty id":          updateDict("", good),
		"UpdateDict: no entries":        updateDict(id, noEntries),
		"UpdateDict: invalid term":      updateDict(id, bad),
		"UpdateDict: empty sourceLang":  updateDict(id, noSource),
		"UpdateDict: empty targetLang":  updateDict(id, noTarget),
		"Replace: empty id":             replace("", good),
		"Replace: no entries":           replace(id, noEntries),
		"Replace: both Entries and CSV": replace(id, both),
		"Replace: invalid term":         replace(id, bad),
		"Replace: empty sourceLang":     replace(id, noSource),
		"Replace: empty targetLang":     replace(id, noTarget),
		"Entries: empty id":             entries("", "en", "de"),
		"Entries: empty sourceLang":     entries(id, "", "de"),
		"Entries: empty targetLang":     entries(id, "en", ""),
		"DeleteDict: empty id":          delDict("", "en", "de"),
		"DeleteDict: empty sourceLang":  delDict(id, "", "de"),
		"DeleteDict: empty targetLang":  delDict(id, "en", ""),
		"Delete: empty id":              del(""),
	}
	for name, fn := range cases {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(glossaryJSON))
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

func TestUpdateGlossarySendsADictionaryWithoutEntries(t *testing.T) {
	s := newStub(t, ok(glossaryJSON))
	_, err := s.client().UpdateGlossary(context.Background(), glossaryID, &deepl.UpdateGlossaryOptions{
		Dictionaries: []deepl.GlossaryDictionaryEntries{enDe(nil)},
	})
	if err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "PATCH", "/v3/glossaries/"+glossaryID, "",
		`{"dictionaries":[{"source_lang":"en","target_lang":"de","entries":"","entries_format":"tsv"}]}`)
}

func TestGlossaryEntriesBeyondTheDefaultResponseCap(t *testing.T) {
	var tsv strings.Builder
	for i := 0; tsv.Len() < 9<<20; i++ {
		fmt.Fprintf(&tsv, "k%07d\tv\n", i)
	}
	body, err := json.Marshal(map[string]any{"dictionaries": []map[string]string{
		{"source_lang": "en", "target_lang": "de", "entries": strings.TrimSuffix(tsv.String(), "\n"), "entries_format": "tsv"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(body) <= 10<<20 {
		t.Fatalf("test body is %d bytes, want more than 10 MiB", len(body))
	}
	s := newStub(t, ok(string(body)))
	d, err := s.client().GetGlossaryDictionaryEntries(context.Background(), glossaryID, deepl.LanguagePair{SourceLang: "en", TargetLang: "de"})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Entries) < 500_000 {
		t.Errorf("entries = %d", len(d.Entries))
	}
}
