package deepl_test

import (
	"context"
	"testing"

	deepl "github.com/DeepLcom/deepl-go"
)

const (
	glossaryID   = "def3a26b-3e84-45b3-84ae-0c0aaf3525f7"
	glossaryJSON = `{"glossary_id":"def3a26b-3e84-45b3-84ae-0c0aaf3525f7","name":"My Glossary","dictionaries":[{"source_lang":"en","target_lang":"de","entry_count":1}],"creation_time":"2021-08-03T14:16:18.329Z"}`
)

func TestCreateGlossary(t *testing.T) {
	s := newStub(t, stubResponse{status: 201, body: glossaryJSON})
	g, err := s.client().CreateGlossary(context.Background(), "My Glossary", []deepl.GlossaryDictionary{{
		SourceLang: "en", TargetLang: "de", Entries: "Hello\tGuten Tag", EntriesFormat: deepl.EntriesFormatTSV,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if g.GlossaryID != glossaryID || len(g.Dictionaries) != 1 || g.Dictionaries[0].EntryCount != 1 {
		t.Fatalf("got %+v", g)
	}
	assertRequest(t, s.only(), "POST", "/v3/glossaries", "",
		`{"name":"My Glossary","dictionaries":[{"source_lang":"en","target_lang":"de","entries":"Hello\tGuten Tag","entries_format":"tsv"}]}`)
}

func TestListGlossaries(t *testing.T) {
	s := newStub(t, ok(`{"glossaries":[`+glossaryJSON+`]}`))
	gs, err := s.client().ListGlossaries(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(gs) != 1 || gs[0].Name != "My Glossary" {
		t.Fatalf("got %+v", gs)
	}
	assertRequest(t, s.only(), "GET", "/v3/glossaries", "", "")
}

func TestGetGlossary(t *testing.T) {
	s := newStub(t, ok(glossaryJSON))
	g, err := s.client().GetGlossary(context.Background(), glossaryID)
	if err != nil {
		t.Fatal(err)
	}
	if g.Name != "My Glossary" {
		t.Fatalf("got %+v", g)
	}
	assertRequest(t, s.only(), "GET", "/v3/glossaries/"+glossaryID, "", "")
}

func TestRenameGlossary(t *testing.T) {
	s := newStub(t, ok(glossaryJSON))
	if _, err := s.client().RenameGlossary(context.Background(), glossaryID, "Renamed"); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "PATCH", "/v3/glossaries/"+glossaryID, "", `{"name":"Renamed"}`)
}

func TestGetGlossaryEntries(t *testing.T) {
	s := newStub(t, ok(`{"dictionaries":[{"source_lang":"en","target_lang":"de","entries":"Hello\tGuten Tag","entries_format":"tsv"}]}`))
	d, err := s.client().GetGlossaryEntries(context.Background(), glossaryID, "en", "de")
	if err != nil {
		t.Fatal(err)
	}
	if d.Entries != "Hello\tGuten Tag" || d.EntriesFormat != deepl.EntriesFormatTSV {
		t.Fatalf("got %+v", d)
	}
	assertRequest(t, s.only(), "GET", "/v3/glossaries/"+glossaryID+"/entries", "source_lang=en&target_lang=de", "")
}

func TestReplaceGlossaryDictionary(t *testing.T) {
	s := newStub(t, ok(`{"source_lang":"en","target_lang":"de","entry_count":2}`))
	info, err := s.client().ReplaceGlossaryDictionary(context.Background(), glossaryID, deepl.GlossaryDictionary{
		SourceLang: "en", TargetLang: "de", Entries: "Hello\tGuten Tag\nGoodbye\tTschüss", EntriesFormat: deepl.EntriesFormatTSV,
	})
	if err != nil {
		t.Fatal(err)
	}
	if info.EntryCount != 2 {
		t.Fatalf("got %+v", info)
	}
	assertRequest(t, s.only(), "PUT", "/v3/glossaries/"+glossaryID+"/dictionaries", "",
		`{"source_lang":"en","target_lang":"de","entries":"Hello\tGuten Tag\nGoodbye\tTschüss","entries_format":"tsv"}`)
}

func TestDeleteGlossaryDictionary(t *testing.T) {
	s := newStub(t)
	if err := s.client().DeleteGlossaryDictionary(context.Background(), glossaryID, "en", "de"); err != nil {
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
