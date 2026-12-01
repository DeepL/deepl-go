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
	tmID       = "a74d88fb-ed2a-4943-a664-a4512398b994"
	tmJobID    = "0f8b6c1e-4d2a-4c77-9a3e-1b5d8c9e2f40"
	tmJSON     = `{"translation_memory_id":"a74d88fb-ed2a-4943-a664-a4512398b994","name":"Legal","source_language":"en","target_languages":["es","de"],"segment_count":3542,"creation_time":"2026-04-01T16:34:25.223Z","updated_time":"2026-08-06T09:12:44.108Z"}`
	tmBareJSON = `{"translation_memory_id":"a74d88fb-ed2a-4943-a664-a4512398b994","name":"Legal","source_language":"en","target_languages":["es","de"],"segment_count":3542}`
)

var (
	tmCreated = time.Date(2026, 4, 1, 16, 34, 25, 223_000_000, time.UTC)
	tmUpdated = time.Date(2026, 8, 6, 9, 12, 44, 108_000_000, time.UTC)
	tmUsed    = time.Date(2026, 8, 5, 11, 2, 18, 771_000_000, time.UTC)
	wantTM    = deepl.TranslationMemory{
		ID: tmID, Name: "Legal", SourceLang: "en", TargetLangs: []string{"es", "de"},
		SegmentCount: 3542, CreationTime: &tmCreated, UpdatedTime: &tmUpdated,
	}
	wantTMBare = deepl.TranslationMemory{
		ID: tmID, Name: "Legal", SourceLang: "en", TargetLangs: []string{"es", "de"}, SegmentCount: 3542,
	}
)

func assertEqual[T any](t *testing.T, got, want T) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestListTranslationMemories(t *testing.T) {
	cases := []struct {
		name  string
		opts  *deepl.ListTranslationMemoriesOptions
		query string
	}{
		{"nil options", nil, ""},
		{"page and page size", &deepl.ListTranslationMemoriesOptions{Page: deepl.Ptr(0), PageSize: deepl.Ptr(25)}, "page=0&page_size=25"},
		{"page size only", &deepl.ListTranslationMemoriesOptions{PageSize: deepl.Ptr(100)}, "page_size=100"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(`{"translation_memories":[`+tmJSON+`,`+tmBareJSON+`],"total_count":2}`))
			got, err := s.client().ListTranslationMemories(context.Background(), tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			assertEqual(t, got, []deepl.TranslationMemory{wantTM, wantTMBare})
			assertRequest(t, s.only(), "GET", "/v3/translation_memories", tc.query, "")
		})
	}
}

func TestGetTranslationMemory(t *testing.T) {
	s := newStub(t, ok(tmJSON))
	got, err := s.client().GetTranslationMemory(context.Background(), tmID)
	if err != nil {
		t.Fatal(err)
	}
	assertEqual(t, got, wantTM)
	assertRequest(t, s.only(), "GET", "/v3/translation_memories/"+tmID, "", "")
}

// TestGetTranslationMemoryWithoutTimes checks that absent optional times read
// as nil (B8).
func TestGetTranslationMemoryWithoutTimes(t *testing.T) {
	s := newStub(t, ok(tmBareJSON))
	got, err := s.client().GetTranslationMemory(context.Background(), deepl.TranslationMemoryID(tmID))
	if err != nil {
		t.Fatal(err)
	}
	assertEqual(t, got, wantTMBare)
}

func TestTranslationMemoryIDIsEscaped(t *testing.T) {
	s := newStub(t, ok(tmJSON))
	if _, err := s.client().GetTranslationMemory(context.Background(), deepl.TranslationMemoryID("a b/c")); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "GET", "/v3/translation_memories/a%20b%2Fc", "", "")
}

func TestDeleteTranslationMemory(t *testing.T) {
	s := newStub(t, stubResponse{status: 204})
	if err := s.client().DeleteTranslationMemory(context.Background(), tmID); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "DELETE", "/v3/translation_memories/"+tmID, "", "")
}

func TestListTranslationMemorySegments(t *testing.T) {
	const page = `{"segments":[{"source_segment_id":"s1","source_text":"Hello","creation_time":"2026-04-01T16:34:25.223Z","updated_time":"2026-08-06T09:12:44.108Z","last_used_time":"2026-08-05T11:02:18.771Z",` +
		`"targets":[{"target_segment_id":"t1","target_language":"de","target_text":"Hallo","creation_time":"2026-04-01T16:34:25.223Z","updated_time":"2026-08-06T09:12:44.108Z","last_used_time":"2026-08-05T11:02:18.771Z"}]}],` +
		`"segment_count":3542,"next_page_cursor":"eyJvZmZzZXQiOjUwfQ"}`
	want := deepl.TranslationMemorySegments{
		Segments: []deepl.TranslationMemorySegment{{
			SourceSegmentID: "s1", SourceText: "Hello", CreationTime: &tmCreated, UpdatedTime: &tmUpdated, LastUsedTime: &tmUsed,
			Targets: []deepl.TranslationMemoryTargetSegment{{
				TargetSegmentID: "t1", TargetLang: "de", TargetText: "Hallo",
				CreationTime: &tmCreated, UpdatedTime: &tmUpdated, LastUsedTime: &tmUsed,
			}},
		}},
		SegmentCount:   3542,
		NextPageCursor: deepl.Ptr("eyJvZmZzZXQiOjUwfQ"),
	}
	cases := []struct {
		name  string
		opts  *deepl.TranslationMemorySegmentsOptions
		query string
		raw   string // the exact query string, where its encoding matters
	}{
		{"nil options", nil, "", ""},
		{"all options", &deepl.TranslationMemorySegmentsOptions{
			PageSize: deepl.Ptr(20), PageCursor: "abc+/=", FilterText: "governed by", FilterCaseSensitive: deepl.Ptr(false),
		}, "page_size=20&page_cursor=abc%2B%2F%3D&filter_text=governed%20by&filter_case_sensitive=false",
			"filter_case_sensitive=false&filter_text=governed%20by&page_cursor=abc%2B%2F%3D&page_size=20"},
		{"case sensitive", &deepl.TranslationMemorySegmentsOptions{FilterText: "Hi", FilterCaseSensitive: deepl.Ptr(true)},
			"filter_text=Hi&filter_case_sensitive=true", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(page))
			got, err := s.client().ListTranslationMemorySegments(context.Background(), deepl.TranslationMemoryID(tmID), tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			assertEqual(t, got, want)
			assertRequest(t, s.only(), "GET", "/v3/translation_memories/"+tmID+"/segments", tc.query, "")
			if tc.raw != "" && s.only().RawQuery != tc.raw {
				t.Errorf("raw query = %q, want %q", s.only().RawQuery, tc.raw)
			}
		})
	}
}

// TestListTranslationMemorySegmentsLastPage checks that the absent cursor and
// absent optional times read as nil (B8).
func TestListTranslationMemorySegmentsLastPage(t *testing.T) {
	s := newStub(t, ok(`{"segments":[{"source_segment_id":"s1","source_text":"Hello","targets":[{"target_segment_id":"t1","target_language":"de","target_text":"Hallo"}]}],"segment_count":1}`))
	got, err := s.client().ListTranslationMemorySegments(context.Background(), deepl.TranslationMemoryID(tmID), nil)
	if err != nil {
		t.Fatal(err)
	}
	assertEqual(t, got, deepl.TranslationMemorySegments{
		Segments: []deepl.TranslationMemorySegment{{SourceSegmentID: "s1", SourceText: "Hello",
			Targets: []deepl.TranslationMemoryTargetSegment{{TargetSegmentID: "t1", TargetLang: "de", TargetText: "Hallo"}}}},
		SegmentCount: 1,
	})
}

func TestCreateTranslationMemoryImport(t *testing.T) {
	const resp = `{"job_id":"0f8b6c1e-4d2a-4c77-9a3e-1b5d8c9e2f40","upload_url":"https://assets.example/upload/1","expires_at":"2026-08-06T15:34:25.223Z"}`
	expires := time.Date(2026, 8, 6, 15, 34, 25, 223_000_000, time.UTC)
	cases := []struct {
		name string
		opts *deepl.CreateTranslationMemoryImportOptions
		body string
	}{
		{"nil options", nil, `{"source_file":{"file_name":"legal.tmx","content_length":1024}}`},
		{"all options", &deepl.CreateTranslationMemoryImportOptions{ContentType: "application/xml", DisplayName: "Legal"},
			`{"source_file":{"file_name":"legal.tmx","content_type":"application/xml","content_length":1024},"parameters":{"display_name":"Legal"}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, stubResponse{status: 202, body: resp})
			got, err := s.client().CreateTranslationMemoryImport(context.Background(), "legal.tmx", 1024, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			assertEqual(t, got, deepl.TranslationMemoryImport{JobID: tmJobID, UploadURL: "https://assets.example/upload/1", ExpiresAt: &expires})
			assertRequest(t, s.only(), "POST", "/v3/translation_memories/import", "", tc.body)
		})
	}
}

// TestCreateTranslationMemoryImportWithoutExpiry checks that an absent
// expires_at reads as nil (B8).
func TestCreateTranslationMemoryImportWithoutExpiry(t *testing.T) {
	s := newStub(t, stubResponse{status: 202, body: `{"job_id":"j","upload_url":"https://u"}`})
	got, err := s.client().CreateTranslationMemoryImport(context.Background(), "a.tmx", 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertEqual(t, got, deepl.TranslationMemoryImport{JobID: "j", UploadURL: "https://u"})
}

func TestCreateTranslationMemoryExport(t *testing.T) {
	const resp = `{"job_id":"7c2e5a91","parameters":{"translation_memory_id":"a74d88fb-ed2a-4943-a664-a4512398b994"}}`
	cases := []struct {
		name   string
		status int
		body   string
		want   deepl.TranslationMemoryExport
	}{
		{"new export", 202, resp, deepl.TranslationMemoryExport{JobID: "7c2e5a91", TranslationMemoryID: deepl.Ptr(deepl.TranslationMemoryID(tmID))}},
		{"reused export", 200, resp, deepl.TranslationMemoryExport{JobID: "7c2e5a91", TranslationMemoryID: deepl.Ptr(deepl.TranslationMemoryID(tmID)), ReusedExisting: true}},
		{"without parameters", 202, `{"job_id":"7c2e5a91"}`, deepl.TranslationMemoryExport{JobID: "7c2e5a91"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, stubResponse{status: tc.status, body: tc.body})
			got, err := s.client().CreateTranslationMemoryExport(context.Background(), tmID)
			if err != nil {
				t.Fatal(err)
			}
			assertEqual(t, got, tc.want)
			assertRequest(t, s.only(), "POST", "/v3/translation_memories/"+tmID+"/export", "", "")
		})
	}
}

func TestGetTranslationMemoryJob(t *testing.T) {
	jobCreated := time.Date(2026, 8, 6, 15, 4, 25, 223_000_000, time.UTC)
	jobUpdated := time.Date(2026, 8, 6, 15, 5, 2, 771_000_000, time.UTC)
	expires := time.Date(2026, 8, 6, 16, 5, 2, 771_000_000, time.UTC)
	status := func(s deepl.TranslationMemoryJobStatus) *deepl.TranslationMemoryJobStatus { return &s }
	result := func(r deepl.TranslationMemoryJobResult) *deepl.TranslationMemoryJobResult { return &r }

	awaiting := deepl.TranslationMemoryJobResult{Status: deepl.TranslationMemoryJobStatusAwaitingInput, RequiredAction: deepl.Ptr("Waiting for upload")}
	imported := deepl.TranslationMemoryJobResult{Status: deepl.TranslationMemoryJobStatusCompleted, TranslationMemoryID: deepl.Ptr(deepl.TranslationMemoryID(tmID)), SkippedSegmentCount: deepl.Ptr(int64(12))}
	exported := deepl.TranslationMemoryJobResult{Status: deepl.TranslationMemoryJobStatusCompleted, DownloadURL: deepl.Ptr("https://assets.example/download/1"), ExpiresAt: &expires}
	failed := deepl.TranslationMemoryJobResult{Status: deepl.TranslationMemoryJobStatusFailed, ErrorMessage: deepl.Ptr("The uploaded file is not valid TMX.")}
	unknown := deepl.TranslationMemoryJobResult{Status: "paused"}
	importJob := func(r deepl.TranslationMemoryJobResult) deepl.TranslationMemoryJob {
		return deepl.TranslationMemoryJob{
			ID: tmJobID, Operation: "import", Product: "translation_memory", Results: []deepl.TranslationMemoryJobResult{r},
			CreationTime: jobCreated, UpdatedTime: jobUpdated, DisplayName: deepl.Ptr("Legal"),
			SourceContentType: deepl.Ptr("application/xml"), SourceContentLength: deepl.Ptr(int64(1024)),
			Result: result(r), Status: status(r.Status),
		}
	}
	const head = `{"job_id":"0f8b6c1e-4d2a-4c77-9a3e-1b5d8c9e2f40","product":"translation_memory","creation_time":"2026-08-06T15:04:25.223Z","updated_time":"2026-08-06T15:05:02.771Z",`
	const importHead = head + `"operation":"import","source_file":{"content_type":"application/xml","content_length":1024},"parameters":{"display_name":"Legal"},`

	cases := []struct {
		name     string
		resp     string
		want     deepl.TranslationMemoryJob
		done, ok bool
	}{
		{"import awaiting upload", importHead + `"results":[{"status":"awaiting_input","status_metadata":{"required_action":"Waiting for upload"}}]}`,
			importJob(awaiting), false, true},
		{"import completed", importHead + `"results":[{"status":"completed","translation_memory_id":"a74d88fb-ed2a-4943-a664-a4512398b994","skipped_segment_count":12}]}`,
			importJob(imported), true, true},
		{"import failed", importHead + `"results":[{"status":"failed","error":{"message":"The uploaded file is not valid TMX."}}]}`,
			importJob(failed), false, false},
		{"expired", importHead + `"results":[{"status":"expired"}]}`,
			importJob(deepl.TranslationMemoryJobResult{Status: deepl.TranslationMemoryJobStatusExpired}), false, false},
		{"unknown status is kept", importHead + `"results":[{"status":"paused"}]}`, importJob(unknown), false, true},
		{"export completed", head + `"operation":"export","parameters":{"translation_memory_id":"a74d88fb-ed2a-4943-a664-a4512398b994"},"results":[{"status":"completed","download_url":"https://assets.example/download/1","expires_at":"2026-08-06T16:05:02.771Z"}]}`,
			deepl.TranslationMemoryJob{
				ID: tmJobID, Operation: "export", Product: "translation_memory", Results: []deepl.TranslationMemoryJobResult{exported},
				CreationTime: jobCreated, UpdatedTime: jobUpdated, TranslationMemoryID: deepl.Ptr(deepl.TranslationMemoryID(tmID)),
				Result: result(exported), Status: status(exported.Status),
			}, true, true},
		// B8: every optional field and nested object absent.
		{"optional fields absent", head + `"operation":"import","results":[{"status":"processing"}]}`,
			deepl.TranslationMemoryJob{
				ID: tmJobID, Operation: "import", Product: "translation_memory",
				Results:      []deepl.TranslationMemoryJobResult{{Status: deepl.TranslationMemoryJobStatusProcessing}},
				CreationTime: jobCreated, UpdatedTime: jobUpdated,
				Result: result(deepl.TranslationMemoryJobResult{Status: deepl.TranslationMemoryJobStatusProcessing}),
				Status: status(deepl.TranslationMemoryJobStatusProcessing),
			}, false, true},
		{"no results", head + `"operation":"import","results":[]}`,
			deepl.TranslationMemoryJob{
				ID: tmJobID, Operation: "import", Product: "translation_memory", Results: []deepl.TranslationMemoryJobResult{},
				CreationTime: jobCreated, UpdatedTime: jobUpdated,
			}, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(tc.resp))
			got, err := s.client().GetTranslationMemoryJob(context.Background(), deepl.TranslationMemoryJobID(tmJobID))
			if err != nil {
				t.Fatal(err)
			}
			assertEqual(t, got, tc.want)
			if got.Done() != tc.done || got.OK() != tc.ok {
				t.Errorf("Done() = %v, OK() = %v, want %v, %v", got.Done(), got.OK(), tc.done, tc.ok)
			}
			assertRequest(t, s.only(), "GET", "/v3/translation_memories/jobs/"+tmJobID, "", "")
		})
	}
}

func TestTranslationMemoryJobIDIsEscaped(t *testing.T) {
	s := newStub(t, ok(`{"job_id":"a b/c","operation":"export","product":"translation_memory","creation_time":"2026-08-06T15:04:25Z","updated_time":"2026-08-06T15:04:25Z","results":[]}`))
	if _, err := s.client().GetTranslationMemoryJob(context.Background(), "a b/c"); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "GET", "/v3/translation_memories/jobs/a%20b%2Fc", "", "")
}

// TestTranslationMemoryArgumentErrors has one case per argument error the
// methods return; none sends a request.
func TestTranslationMemoryArgumentErrors(t *testing.T) {
	ctx := context.Background()
	type call func(*deepl.Client) error
	cases := map[string]call{
		"get empty id":      func(c *deepl.Client) error { _, err := c.GetTranslationMemory(ctx, ""); return err },
		"delete empty id":   func(c *deepl.Client) error { return c.DeleteTranslationMemory(ctx, "") },
		"segments empty id": func(c *deepl.Client) error { _, err := c.ListTranslationMemorySegments(ctx, "", nil); return err },
		"export empty id":   func(c *deepl.Client) error { _, err := c.CreateTranslationMemoryExport(ctx, ""); return err },
		"job empty id":      func(c *deepl.Client) error { _, err := c.GetTranslationMemoryJob(ctx, ""); return err },
		"wait empty id":     func(c *deepl.Client) error { _, err := c.WaitUntilTranslationMemoryJobDone(ctx, ""); return err },
		"import empty file name": func(c *deepl.Client) error {
			_, err := c.CreateTranslationMemoryImport(ctx, "", 10, nil)
			return err
		},
		"import zero length": func(c *deepl.Client) error {
			_, err := c.CreateTranslationMemoryImport(ctx, "a.tmx", 0, nil)
			return err
		},
		"import negative length": func(c *deepl.Client) error {
			_, err := c.CreateTranslationMemoryImport(ctx, "a.tmx", -1, nil)
			return err
		},
		"upload import without URL": func(c *deepl.Client) error {
			return c.UploadTranslationMemoryFile(ctx, deepl.TranslationMemoryImport{JobID: tmJobID}, []byte("x"), nil)
		},
	}
	for name, fn := range cases {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(tmJSON))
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
