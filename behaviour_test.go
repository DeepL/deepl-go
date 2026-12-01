package deepl_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"testing"

	deepl "github.com/DeepL/deepl-go/v2"
)

func TestDownloadTranslationMemoryExportRejectsNilWriter(t *testing.T) {
	s := newStub(t, ok(liveLikeTMX))
	err := s.client().DownloadTranslationMemoryExport(context.Background(), completedExport(s.server.URL+"/dl"), nil)
	var ae *deepl.ArgumentError
	if !errors.As(err, &ae) || s.count() != 0 {
		t.Fatalf("err = %v, requests = %d, want *ArgumentError without a request", err, s.count())
	}
}

func TestEmptyDocumentHandleIsArgumentError(t *testing.T) {
	ctx := context.Background()
	for _, h := range []deepl.DocumentHandle{{}, {ID: "doc"}, {Key: "key"}} {
		calls := map[string]func(*deepl.Client) error{
			"status": func(c *deepl.Client) error { _, err := c.GetDocumentStatus(ctx, h); return err },
			"wait":   func(c *deepl.Client) error { _, err := c.WaitForDocument(ctx, h); return err },
			"file": func(c *deepl.Client) error {
				return c.DownloadDocumentFile(ctx, h, filepath.Join(t.TempDir(), "out.txt"))
			},
			"writer": func(c *deepl.Client) error { return c.DownloadDocument(ctx, h, io.Discard) },
		}
		for name, call := range calls {
			t.Run(fmt.Sprintf("%s %+v", name, h), func(t *testing.T) {
				s := newStub(t, ok(`{}`))
				var ae *deepl.ArgumentError
				if err := call(s.client()); !errors.As(err, &ae) || s.count() != 0 {
					t.Fatalf("err = %v, requests = %d, want *ArgumentError without a request", err, s.count())
				}
			})
		}
	}
}

func TestEmptyNamesAreArgumentErrors(t *testing.T) {
	ctx := context.Background()
	calls := map[string]func(*stub) error{
		"spoken terms": func(s *stub) error {
			_, err := s.client().CreateSpokenTerms(ctx, "", []deepl.SpokenTermsEntries{{Lang: "en", Entries: []string{"a"}}}, nil)
			return err
		},
		"style profile": func(s *stub) error { _, err := s.client().CreateStyleProfile(ctx, "", nil); return err },
		"developer key label": func(s *stub) error {
			_, err := adminFor(t, s).RenameDeveloperKey(ctx, "k", "", nil)
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(`{}`))
			var ae *deepl.ArgumentError
			if err := call(s); !errors.As(err, &ae) || s.count() != 0 {
				t.Fatalf("err = %v, requests = %d, want *ArgumentError without a request", err, s.count())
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

func TestWrappedTranslationMemoryOperationsReturnTheLastJob(t *testing.T) {
	failed := tmJobJSON("import", `{"status":"failed","error":{"message":"not TMX"}}`)
	s := &tmServer{jobs: []string{failed}}
	c := clientFor(t, s.start(t), deepl.WithMaxRetries(0))
	job, err := c.ImportTranslationMemoryFile(context.Background(), writeTMX(t, "a.tmx", liveLikeTMX), nil)
	var je *deepl.TranslationMemoryJobError
	if !errors.As(err, &je) || job.Status() != deepl.TranslationMemoryJobStatusFailed {
		t.Fatalf("import: job = %+v, err = %v, want the failed job with the error", job, err)
	}

	s = &tmServer{downloadStatus: 403, jobs: []string{exportDone}}
	c = clientFor(t, s.start(t), deepl.WithMaxRetries(0))
	job, err = c.ExportTranslationMemory(context.Background(), tmID, io.Discard, nil)
	if !errors.As(err, &je) || job.Status() != deepl.TranslationMemoryJobStatusCompleted {
		t.Fatalf("export to writer: job = %+v, err = %v, want the completed job with the error", job, err)
	}
	job, err = c.ExportTranslationMemoryFile(context.Background(), tmID, filepath.Join(t.TempDir(), "out.tmx"), nil)
	if !errors.As(err, &je) || job.Status() != deepl.TranslationMemoryJobStatusCompleted {
		t.Fatalf("export to file: job = %+v, err = %v, want the completed job with the error", job, err)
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

func TestWaitForDocumentRejectsExtraBodyParameters(t *testing.T) {
	s := newStub(t, ok(`{"status":"done"}`))
	_, err := s.client().WaitForDocument(context.Background(), docHandle, deepl.WithExtraBodyParameters(map[string]any{"x": 1}))
	var ae *deepl.ArgumentError
	if !errors.As(err, &ae) || s.count() != 0 {
		t.Fatalf("err = %v, requests = %d, want *ArgumentError without a request", err, s.count())
	}
}

// TestGlossaryEntriesBeyondTheDefaultResponseCap: a 9 MiB glossary grows past
// 10 MiB as JSON, because tabs and newlines are escaped.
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

func TestAdminTimesAreStrict(t *testing.T) {
	s := newStub(t, ok(`[{"key_id":"k","creation_time":"yesterday"}]`))
	_, err := adminFor(t, s).ListDeveloperKeys(context.Background(), nil)
	var de *deepl.Error
	if !errors.As(err, &de) || !strings.Contains(de.Message, "decode") {
		t.Fatalf("got %#v, want the decode error", err)
	}
	s = newStub(t, ok(`[{"key_id":"k","creation_time":null}]`))
	keys, err := adminFor(t, s).ListDeveloperKeys(context.Background(), nil)
	if err != nil || len(keys) != 1 || !keys[0].CreationTime.IsZero() {
		t.Fatalf("keys = %+v, err = %v, want a null time to read as zero", keys, err)
	}
}

func TestErrorKindFollowsStatusCode(t *testing.T) {
	for status, want := range map[int]error{
		401: deepl.ErrAuthorization, 403: deepl.ErrAuthorization, 404: deepl.ErrNotFound,
		429: deepl.ErrTooManyRequests, 456: deepl.ErrQuotaExceeded,
	} {
		err := error(&deepl.Error{StatusCode: status})
		if !errors.Is(err, want) {
			t.Errorf("status %d: errors.Is(%v) = false", status, want)
		}
	}
	if err := error(&deepl.Error{StatusCode: 500}); errors.Is(err, deepl.ErrQuotaExceeded) || errors.Is(err, deepl.ErrNotFound) {
		t.Errorf("status 500 matches a kind")
	}
	if err := error(&deepl.Error{}); errors.Is(err, deepl.ErrNotFound) {
		t.Errorf("an error without a status matches a kind")
	}
}
