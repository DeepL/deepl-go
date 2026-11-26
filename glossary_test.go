package deepl_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	deepl "github.com/DeepLcom/deepl-go"
)

const (
	glossaryID   = "def3a26b-3e84-45b3-84ae-0c0aaf3525f7"
	glossaryJSON = `{"glossary_id":"def3a26b-3e84-45b3-84ae-0c0aaf3525f7","name":"My Glossary","dictionaries":[{"source_lang":"en","target_lang":"de","entry_count":2}],"creation_time":"2021-08-03T14:16:18.329Z"}`
	dictInfoJSON = `{"source_lang":"en","target_lang":"de","entry_count":2}`
)

var wantGlossary = deepl.MultilingualGlossaryInfo{
	GlossaryID:   glossaryID,
	Name:         "My Glossary",
	Dictionaries: []deepl.MultilingualGlossaryDictionaryInfo{{SourceLang: "en", TargetLang: "de", EntryCount: 2}},
	CreationTime: time.Date(2021, 8, 3, 14, 16, 18, 329_000_000, time.UTC),
}

func enDe(entries deepl.GlossaryEntries) deepl.MultilingualGlossaryDictionaryEntries {
	return deepl.MultilingualGlossaryDictionaryEntries{SourceLang: "en", TargetLang: "de", Entries: entries}
}

func assertGlossary(t *testing.T, got deepl.MultilingualGlossaryInfo) {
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

func TestCreateMultilingualGlossary(t *testing.T) {
	s := newStub(t, stubResponse{status: 201, body: glossaryJSON})
	g, err := s.client().CreateMultilingualGlossary(context.Background(), "My Glossary",
		[]deepl.MultilingualGlossaryDictionaryEntries{
			enDe(deepl.GlossaryEntries{"Hello": " Guten Tag ", "Bye": "Tschüss"}),
			{SourceLang: "de", TargetLang: "en", Entries: deepl.GlossaryEntries{"Hallo": "Hello"}},
		},
		&deepl.CreateMultilingualGlossaryOptions{ExtraBodyParameters: map[string]any{"x": 1}})
	if err != nil {
		t.Fatal(err)
	}
	assertGlossary(t, g)
	assertRequest(t, s.only(), "POST", "/v3/glossaries", "",
		`{"name":"My Glossary","dictionaries":[`+
			`{"source_lang":"en","target_lang":"de","entries":"Bye\tTschüss\nHello\tGuten Tag","entries_format":"tsv"},`+
			`{"source_lang":"de","target_lang":"en","entries":"Hallo\tHello","entries_format":"tsv"}],"x":1}`)
}

func TestCreateMultilingualGlossaryFromCSV(t *testing.T) {
	s := newStub(t, stubResponse{status: 201, body: glossaryJSON})
	g, err := s.client().CreateMultilingualGlossaryFromCSV(context.Background(), "My Glossary", "en", "de",
		"Hello,Hallo\nBye,Tschüss", &deepl.CreateMultilingualGlossaryOptions{ExtraBodyParameters: map[string]any{"x": nil}})
	if err != nil {
		t.Fatal(err)
	}
	assertGlossary(t, g)
	assertRequest(t, s.only(), "POST", "/v3/glossaries", "",
		`{"name":"My Glossary","dictionaries":[{"source_lang":"en","target_lang":"de","entries":"Hello,Hallo\nBye,Tschüss","entries_format":"csv"}],"x":null}`)
}

func TestListMultilingualGlossaries(t *testing.T) {
	s := newStub(t, ok(`{"glossaries":[`+glossaryJSON+`]}`))
	gs, err := s.client().ListMultilingualGlossaries(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(gs) != 1 {
		t.Fatalf("got %+v", gs)
	}
	assertGlossary(t, gs[0])
	assertRequest(t, s.only(), "GET", "/v3/glossaries", "", "")
}

func TestGetMultilingualGlossary(t *testing.T) {
	for name, ref := range map[string]deepl.MultilingualGlossaryRef{
		"id":      deepl.GlossaryID(glossaryID),
		"object":  wantGlossary,
		"pointer": &wantGlossary,
	} {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(glossaryJSON))
			g, err := s.client().GetMultilingualGlossary(context.Background(), ref)
			if err != nil {
				t.Fatal(err)
			}
			assertGlossary(t, g)
			assertRequest(t, s.only(), "GET", "/v3/glossaries/"+glossaryID, "", "")
		})
	}
}

func TestUpdateMultilingualGlossary(t *testing.T) {
	cases := []struct {
		name string
		opts *deepl.UpdateMultilingualGlossaryOptions
		body string
	}{
		{"nil options", nil, `{}`},
		{"empty options", &deepl.UpdateMultilingualGlossaryOptions{}, `{}`},
		{"name", &deepl.UpdateMultilingualGlossaryOptions{Name: "New"}, `{"name":"New"}`},
		{"dictionaries", &deepl.UpdateMultilingualGlossaryOptions{
			Dictionaries:        []deepl.MultilingualGlossaryDictionaryEntries{enDe(deepl.GlossaryEntries{"Hi": "Hallo"})},
			ExtraBodyParameters: map[string]any{"name": "Extra"},
		}, `{"name":"Extra","dictionaries":[{"source_lang":"en","target_lang":"de","entries":"Hi\tHallo","entries_format":"tsv"}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(glossaryJSON))
			g, err := s.client().UpdateMultilingualGlossary(context.Background(), deepl.GlossaryID(glossaryID), tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			assertGlossary(t, g)
			assertRequest(t, s.only(), "PATCH", "/v3/glossaries/"+glossaryID, "", tc.body)
		})
	}
}

func TestUpdateMultilingualGlossaryName(t *testing.T) {
	s := newStub(t, ok(glossaryJSON))
	g, err := s.client().UpdateMultilingualGlossaryName(context.Background(), wantGlossary, "Renamed",
		&deepl.BaseRequestOptions{ExtraBodyParameters: map[string]any{"x": true}})
	if err != nil {
		t.Fatal(err)
	}
	assertGlossary(t, g)
	assertRequest(t, s.only(), "PATCH", "/v3/glossaries/"+glossaryID, "", `{"name":"Renamed","x":true}`)
}

func TestUpdateMultilingualGlossaryDictionary(t *testing.T) {
	s := newStub(t, ok(glossaryJSON))
	g, err := s.client().UpdateMultilingualGlossaryDictionary(context.Background(), deepl.GlossaryID(glossaryID),
		enDe(deepl.GlossaryEntries{"Hi": "Hallo"}), nil)
	if err != nil {
		t.Fatal(err)
	}
	assertGlossary(t, g)
	assertRequest(t, s.only(), "PATCH", "/v3/glossaries/"+glossaryID, "",
		`{"dictionaries":[{"source_lang":"en","target_lang":"de","entries":"Hi\tHallo","entries_format":"tsv"}]}`)
}

func TestUpdateMultilingualGlossaryDictionaryFromCSV(t *testing.T) {
	s := newStub(t, ok(glossaryJSON))
	g, err := s.client().UpdateMultilingualGlossaryDictionaryFromCSV(context.Background(), deepl.GlossaryID(glossaryID),
		"en", "de", "Hi,Hallo", &deepl.BaseRequestOptions{ExtraBodyParameters: map[string]any{"x": "y"}})
	if err != nil {
		t.Fatal(err)
	}
	assertGlossary(t, g)
	assertRequest(t, s.only(), "PATCH", "/v3/glossaries/"+glossaryID, "",
		`{"dictionaries":[{"source_lang":"en","target_lang":"de","entries":"Hi,Hallo","entries_format":"csv"}],"x":"y"}`)
}

func TestReplaceMultilingualGlossaryDictionary(t *testing.T) {
	s := newStub(t, ok(dictInfoJSON))
	info, err := s.client().ReplaceMultilingualGlossaryDictionary(context.Background(), deepl.GlossaryID(glossaryID),
		enDe(deepl.GlossaryEntries{"Hello": "Guten Tag", "Goodbye": "Tschüss"}),
		&deepl.ReplaceMultilingualGlossaryDictionaryOptions{ExtraBodyParameters: map[string]any{"x": 1}})
	if err != nil {
		t.Fatal(err)
	}
	if info != (deepl.MultilingualGlossaryDictionaryInfo{SourceLang: "en", TargetLang: "de", EntryCount: 2}) {
		t.Fatalf("got %+v", info)
	}
	assertRequest(t, s.only(), "PUT", "/v3/glossaries/"+glossaryID+"/dictionaries", "",
		`{"source_lang":"en","target_lang":"de","entries":"Goodbye\tTschüss\nHello\tGuten Tag","entries_format":"tsv","x":1}`)
}

func TestReplaceMultilingualGlossaryDictionaryFromCSV(t *testing.T) {
	s := newStub(t, ok(dictInfoJSON))
	info, err := s.client().ReplaceMultilingualGlossaryDictionaryFromCSV(context.Background(), deepl.GlossaryID(glossaryID),
		"en", "de", "Hello,Hallo\nBye,Tschüss", nil)
	if err != nil {
		t.Fatal(err)
	}
	if info.EntryCount != 2 {
		t.Fatalf("got %+v", info)
	}
	assertRequest(t, s.only(), "PUT", "/v3/glossaries/"+glossaryID+"/dictionaries", "",
		`{"source_lang":"en","target_lang":"de","entries":"Hello,Hallo\nBye,Tschüss","entries_format":"csv"}`)
}

func TestGetMultilingualGlossaryDictionaryEntries(t *testing.T) {
	s := newStub(t, ok(`{"dictionaries":[{"source_lang":"en","target_lang":"de","entries":"Hello\tGuten Tag\nBye\tTschüss","entries_format":"tsv"}]}`))
	d, err := s.client().GetMultilingualGlossaryDictionaryEntries(context.Background(), deepl.GlossaryID(glossaryID), "en", "de")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d, enDe(deepl.GlossaryEntries{"Hello": "Guten Tag", "Bye": "Tschüss"})) {
		t.Fatalf("got %+v", d)
	}
	assertRequest(t, s.only(), "GET", "/v3/glossaries/"+glossaryID+"/entries", "source_lang=en&target_lang=de", "")
}

func TestGetMultilingualGlossaryDictionaryEntriesNoDictionary(t *testing.T) {
	s := newStub(t, ok(`{"dictionaries":[]}`))
	_, err := s.client().GetMultilingualGlossaryDictionaryEntries(context.Background(), deepl.GlossaryID(glossaryID), "en", "de")
	var de *deepl.Error
	if !errors.Is(err, deepl.ErrNotFound) || !errors.As(err, &de) || de.ShouldRetry || de.HTTPStatusCode != 0 {
		t.Fatalf("got %#v, want ErrNotFound without a status", err)
	}
	if strings.Contains(err.Error(), "HTTP") {
		t.Errorf("message %q names an HTTP status", err)
	}
}

func TestGetMultilingualGlossaryDictionaryEntriesBadTSV(t *testing.T) {
	s := newStub(t, ok(`{"dictionaries":[{"source_lang":"en","target_lang":"de","entries":"no tab","entries_format":"tsv"}]}`))
	_, err := s.client().GetMultilingualGlossaryDictionaryEntries(context.Background(), deepl.GlossaryID(glossaryID), "en", "de")
	var de *deepl.Error
	if !errors.As(err, &de) || de.HTTPStatusCode != 200 {
		t.Fatalf("got %#v, want a *deepl.Error for the unparsable response", err)
	}
}

func TestDeleteMultilingualGlossaryDictionary(t *testing.T) {
	s := newStub(t)
	if err := s.client().DeleteMultilingualGlossaryDictionary(context.Background(), deepl.GlossaryID(glossaryID), "en", "de"); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "DELETE", "/v3/glossaries/"+glossaryID+"/dictionaries", "source_lang=en&target_lang=de", "")
}

func TestDeleteMultilingualGlossary(t *testing.T) {
	s := newStub(t)
	if err := s.client().DeleteMultilingualGlossary(context.Background(), wantGlossary); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "DELETE", "/v3/glossaries/"+glossaryID, "", "")
}

// TestMultilingualGlossaryArgumentErrors has one case per argument error the
// methods return; none sends a request.
func TestMultilingualGlossaryArgumentErrors(t *testing.T) {
	ctx := context.Background()
	id := deepl.GlossaryID(glossaryID)
	good := enDe(deepl.GlossaryEntries{"a": "b"})
	bad := enDe(deepl.GlossaryEntries{"a": " "})
	noEntries := enDe(nil)
	noSource := deepl.MultilingualGlossaryDictionaryEntries{TargetLang: "de", Entries: deepl.GlossaryEntries{"a": "b"}}
	noTarget := deepl.MultilingualGlossaryDictionaryEntries{SourceLang: "en", Entries: deepl.GlossaryEntries{"a": "b"}}
	dicts := func(d ...deepl.MultilingualGlossaryDictionaryEntries) []deepl.MultilingualGlossaryDictionaryEntries {
		return d
	}
	type call func(*deepl.Client) error
	create := func(name string, d []deepl.MultilingualGlossaryDictionaryEntries) call {
		return func(c *deepl.Client) error { _, err := c.CreateMultilingualGlossary(ctx, name, d, nil); return err }
	}
	createCSV := func(name, src, tgt string) call {
		return func(c *deepl.Client) error {
			_, err := c.CreateMultilingualGlossaryFromCSV(ctx, name, src, tgt, "a,b", nil)
			return err
		}
	}
	get := func(g deepl.MultilingualGlossaryRef) call {
		return func(c *deepl.Client) error { _, err := c.GetMultilingualGlossary(ctx, g); return err }
	}
	update := func(g deepl.MultilingualGlossaryRef, d ...deepl.MultilingualGlossaryDictionaryEntries) call {
		return func(c *deepl.Client) error {
			_, err := c.UpdateMultilingualGlossary(ctx, g, &deepl.UpdateMultilingualGlossaryOptions{Dictionaries: d})
			return err
		}
	}
	rename := func(g deepl.MultilingualGlossaryRef, name string) call {
		return func(c *deepl.Client) error { _, err := c.UpdateMultilingualGlossaryName(ctx, g, name, nil); return err }
	}
	updateDict := func(g deepl.MultilingualGlossaryRef, d deepl.MultilingualGlossaryDictionaryEntries) call {
		return func(c *deepl.Client) error {
			_, err := c.UpdateMultilingualGlossaryDictionary(ctx, g, d, nil)
			return err
		}
	}
	updateCSV := func(g deepl.MultilingualGlossaryRef, src, tgt, csv string) call {
		return func(c *deepl.Client) error {
			_, err := c.UpdateMultilingualGlossaryDictionaryFromCSV(ctx, g, src, tgt, csv, nil)
			return err
		}
	}
	replace := func(g deepl.MultilingualGlossaryRef, d deepl.MultilingualGlossaryDictionaryEntries) call {
		return func(c *deepl.Client) error {
			_, err := c.ReplaceMultilingualGlossaryDictionary(ctx, g, d, nil)
			return err
		}
	}
	replaceCSV := func(g deepl.MultilingualGlossaryRef, src, tgt, csv string) call {
		return func(c *deepl.Client) error {
			_, err := c.ReplaceMultilingualGlossaryDictionaryFromCSV(ctx, g, src, tgt, csv, nil)
			return err
		}
	}
	entries := func(g deepl.MultilingualGlossaryRef, src, tgt string) call {
		return func(c *deepl.Client) error {
			_, err := c.GetMultilingualGlossaryDictionaryEntries(ctx, g, src, tgt)
			return err
		}
	}
	delDict := func(g deepl.MultilingualGlossaryRef, src, tgt string) call {
		return func(c *deepl.Client) error { return c.DeleteMultilingualGlossaryDictionary(ctx, g, src, tgt) }
	}
	del := func(g deepl.MultilingualGlossaryRef) call {
		return func(c *deepl.Client) error { return c.DeleteMultilingualGlossary(ctx, g) }
	}
	noID := deepl.MultilingualGlossaryInfo{Name: "no id"}

	cases := map[string]call{
		"Create: empty name":              create("", dicts(good)),
		"Create: no dictionaries":         create("g", nil),
		"Create: dictionary no entries":   create("g", dicts(good, noEntries)),
		"Create: invalid term":            create("g", dicts(bad)),
		"Create: empty sourceLang":        create("g", dicts(noSource)),
		"Create: empty targetLang":        create("g", dicts(noTarget)),
		"CreateFromCSV: empty name":       createCSV("", "en", "de"),
		"CreateFromCSV: empty sourceLang": createCSV("g", "", "de"),
		"CreateFromCSV: empty targetLang": createCSV("g", "en", ""),
		"Get: nil glossary":               get(nil),
		"Get: empty id":                   get(deepl.GlossaryID("")),
		"Get: object without id":          get(noID),
		"Get: nil object pointer":         get((*deepl.MultilingualGlossaryInfo)(nil)),
		"Update: empty id":                update(deepl.GlossaryID("")),
		"Update: object without id":       update(noID),
		"Update: invalid term":            update(id, bad),
		"Update: empty sourceLang":        update(id, noSource),
		"Update: empty targetLang":        update(id, noTarget),
		"UpdateName: empty id":            rename(deepl.GlossaryID(""), "n"),
		"UpdateName: empty name":          rename(id, ""),
		"UpdateDict: empty id":            updateDict(deepl.GlossaryID(""), good),
		"UpdateDict: no entries":          updateDict(id, noEntries),
		"UpdateDict: invalid term":        updateDict(id, bad),
		"UpdateDict: empty sourceLang":    updateDict(id, noSource),
		"UpdateDict: empty targetLang":    updateDict(id, noTarget),
		"UpdateCSV: empty id":             updateCSV(deepl.GlossaryID(""), "en", "de", "a,b"),
		"UpdateCSV: empty CSV":            updateCSV(id, "en", "de", ""),
		"UpdateCSV: empty sourceLang":     updateCSV(id, "", "de", "a,b"),
		"UpdateCSV: empty targetLang":     updateCSV(id, "en", "", "a,b"),
		"Replace: empty id":               replace(deepl.GlossaryID(""), good),
		"Replace: no entries":             replace(id, noEntries),
		"Replace: invalid term":           replace(id, bad),
		"Replace: empty sourceLang":       replace(id, noSource),
		"Replace: empty targetLang":       replace(id, noTarget),
		"ReplaceCSV: empty id":            replaceCSV(deepl.GlossaryID(""), "en", "de", "a,b"),
		"ReplaceCSV: empty CSV":           replaceCSV(id, "en", "de", ""),
		"ReplaceCSV: empty sourceLang":    replaceCSV(id, "", "de", "a,b"),
		"ReplaceCSV: empty targetLang":    replaceCSV(id, "en", "", "a,b"),
		"Entries: empty id":               entries(deepl.GlossaryID(""), "en", "de"),
		"Entries: empty sourceLang":       entries(id, "", "de"),
		"Entries: empty targetLang":       entries(id, "en", ""),
		"DeleteDict: empty id":            delDict(deepl.GlossaryID(""), "en", "de"),
		"DeleteDict: empty sourceLang":    delDict(id, "", "de"),
		"DeleteDict: empty targetLang":    delDict(id, "en", ""),
		"Delete: nil glossary":            del(nil),
		"Delete: object without id":       del(noID),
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
