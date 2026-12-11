package deepl_test

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	deepl "github.com/DeepL/deepl-go/v2"
)

const (
	exDocID      = "32f1815a-be0b-4ed8-9e73-d375f0131295"
	exDocJobID   = tmJobID // the job id tmServer creates
	exDocJSON    = `{"example_document_id":"32f1815a-be0b-4ed8-9e73-d375f0131295","name":"Member newsletter","source_language":"de","creation_time":"2026-11-19T09:38:46.107Z","unknown":1}`
	exDocContent = "Liebe Mitglieder, ..."
)

var wantExDoc = deepl.ExampleDocument{
	ID: exDocID, Name: "Member newsletter", SourceLang: "de",
	CreationTime: time.Date(2026, 11, 19, 9, 38, 46, 107_000_000, time.UTC),
}

func exDocJobJSON(result string) string {
	return `{"job_id":"` + exDocJobID + `","operation":"import","product":"example_document",` +
		`"creation_time":"2026-11-19T09:37:09.355Z","updated_time":"2026-11-19T09:38:46.107Z",` +
		`"source_file":{"content_type":"text/plain","content_length":1070},"parameters":{"display_name":"Member newsletter"},` +
		`"results":[` + result + `]}`
}

func TestListExampleDocuments(t *testing.T) {
	cases := []struct {
		name  string
		opts  *deepl.ListExampleDocumentsOptions
		query string
	}{
		{"nil options", nil, ""},
		{"page and page size", &deepl.ListExampleDocumentsOptions{Page: 1, PageSize: 25}, "page=1&page_size=25"},
		{"zero values are not sent", &deepl.ListExampleDocumentsOptions{}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(`{"example_documents":[`+exDocJSON+`,{"example_document_id":"b"}],"total_count":7}`))
			got, err := s.client().ListExampleDocuments(context.Background(), tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			assertEqual(t, got, deepl.ExampleDocumentsPage{ExampleDocuments: []deepl.ExampleDocument{wantExDoc, {ID: "b"}}, TotalCount: 7})
			assertRequest(t, s.only(), "GET", "/v3/example_documents", tc.query, "")
		})
	}
}

func TestGetExampleDocument(t *testing.T) {
	s := newStub(t, ok(exDocJSON))
	got, err := s.client().GetExampleDocument(context.Background(), exDocID)
	if err != nil {
		t.Fatal(err)
	}
	assertEqual(t, got, wantExDoc)
	assertRequest(t, s.only(), "GET", "/v3/example_documents/"+exDocID, "", "")
}

func TestDeleteExampleDocument(t *testing.T) {
	s := newStub(t)
	if err := s.client().DeleteExampleDocument(context.Background(), exDocID); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.only(), "DELETE", "/v3/example_documents/"+exDocID, "", "")
}

func TestExampleDocumentErrorKinds(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		call   func(*deepl.Client) error
		kind   error
	}{
		"get 404": {404, func(c *deepl.Client) error {
			_, err := c.GetExampleDocument(context.Background(), exDocID)
			return err
		}, deepl.ErrNotFound},
		"create 456": {456, func(c *deepl.Client) error {
			_, err := c.CreateExampleDocumentImport(context.Background(), "a.txt", 1, nil)
			return err
		}, deepl.ErrQuotaExceeded},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, stubResponse{status: tc.status, body: `{"message":"x"}`})
			if err := tc.call(s.client(deepl.WithMaxRetries(0))); !errors.Is(err, tc.kind) {
				t.Fatalf("got %#v, want %v", err, tc.kind)
			}
		})
	}
}

func TestCreateExampleDocumentImport(t *testing.T) {
	cases := []struct {
		name string
		opts *deepl.CreateExampleDocumentImportOptions
		body string
	}{
		{"required arguments only", nil, `{"source_file":{"file_name":"news.txt","content_length":1070}}`},
		{"all options", &deepl.CreateExampleDocumentImportOptions{ContentType: "text/plain", DisplayName: "Member newsletter"},
			`{"source_file":{"file_name":"news.txt","content_type":"text/plain","content_length":1070},"parameters":{"display_name":"Member newsletter"}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, stubResponse{status: http.StatusAccepted,
				body: `{"job_id":"` + exDocJobID + `","upload_url":"https://assets.example/upload/1","expires_at":"2026-11-19T09:52:09.410Z"}`})
			got, err := s.client().CreateExampleDocumentImport(context.Background(), "news.txt", 1070, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			assertEqual(t, got, deepl.ExampleDocumentImport{JobID: exDocJobID, UploadURL: "https://assets.example/upload/1",
				ExpiresAt: time.Date(2026, 11, 19, 9, 52, 9, 410_000_000, time.UTC)})
			assertRequest(t, s.only(), "POST", "/v3/example_documents/import", "", tc.body)
		})
	}
}

// TestCreateExampleDocumentImportRetriesOnlyAsCreate checks that a 5xx answer
// to the job creation is not retried.
func TestCreateExampleDocumentImportRetriesOnlyAsCreate(t *testing.T) {
	s := newStub(t, stubResponse{status: 503, body: `{"message":"x"}`}, ok(`{"job_id":"j","upload_url":"https://u"}`))
	c := s.client()
	c.FakeClockForTest()
	if _, err := c.CreateExampleDocumentImport(context.Background(), "a.txt", 1, nil); err == nil {
		t.Fatal("want the 503 error")
	}
	if s.count() != 1 {
		t.Errorf("requests = %d, want 1", s.count())
	}
}

func TestGetExampleDocumentJob(t *testing.T) {
	base := deepl.ExampleDocumentJob{
		ID: exDocJobID, Operation: "import", Product: "example_document",
		CreationTime:      time.Date(2026, 11, 19, 9, 37, 9, 355_000_000, time.UTC),
		UpdatedTime:       time.Date(2026, 11, 19, 9, 38, 46, 107_000_000, time.UTC),
		DisplayName:       "Member newsletter",
		SourceContentType: "text/plain", SourceContentLength: 1070,
	}
	with := func(f func(*deepl.ExampleDocumentJob)) deepl.ExampleDocumentJob {
		j := base
		f(&j)
		return j
	}
	cases := []struct {
		name   string
		result string
		want   deepl.ExampleDocumentJob
		done   bool
	}{
		{"awaiting upload", `{"status":"awaiting_input","status_metadata":{"required_action":"Waiting for upload"}}`,
			with(func(j *deepl.ExampleDocumentJob) {
				j.Status, j.RequiredAction = deepl.ExampleDocumentJobStatusAwaitingInput, "Waiting for upload"
			}), false},
		{"completed with skipped chunks", `{"status":"completed","example_document_id":"` + exDocID + `","skipped_chunk_count":3}`,
			with(func(j *deepl.ExampleDocumentJob) {
				j.Status, j.ExampleDocumentID, j.SkippedChunkCount = deepl.ExampleDocumentJobStatusCompleted, exDocID, 3
			}), true},
		{"failed", `{"status":"failed","error":{"message":"The uploaded document could not be read."}}`,
			with(func(j *deepl.ExampleDocumentJob) {
				j.Status, j.ErrorMessage = deepl.ExampleDocumentJobStatusFailed, "The uploaded document could not be read."
			}), false},
		{"unknown status is kept", `{"status":"paused"}`, with(func(j *deepl.ExampleDocumentJob) { j.Status = "paused" }), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(exDocJobJSON(tc.result)))
			got, err := s.client().GetExampleDocumentJob(context.Background(), exDocJobID)
			if err != nil {
				t.Fatal(err)
			}
			assertEqual(t, got, tc.want)
			if got.Done() != tc.done {
				t.Errorf("Done() = %v, want %v", got.Done(), tc.done)
			}
			assertRequest(t, s.only(), "GET", "/v3/example_documents/jobs/"+exDocJobID, "", "")
		})
	}
}

// TestExampleDocumentArgumentErrors has one case per argument error the
// example document methods return before any request.
func TestExampleDocumentArgumentErrors(t *testing.T) {
	ctx := context.Background()
	for name, call := range map[string]func(*deepl.Client) error{
		"get empty id": func(c *deepl.Client) error { _, err := c.GetExampleDocument(ctx, ""); return err },
		"get dot id":   func(c *deepl.Client) error { _, err := c.GetExampleDocument(ctx, "."); return err },
		"delete dot-dot id": func(c *deepl.Client) error {
			return c.DeleteExampleDocument(ctx, "..")
		},
		"job empty id": func(c *deepl.Client) error { _, err := c.GetExampleDocumentJob(ctx, ""); return err },
		"wait empty id": func(c *deepl.Client) error {
			_, err := c.WaitForExampleDocumentJob(ctx, "")
			return err
		},
		"create empty filename": func(c *deepl.Client) error {
			_, err := c.CreateExampleDocumentImport(ctx, "", 1, nil)
			return err
		},
		"create zero length": func(c *deepl.Client) error {
			_, err := c.CreateExampleDocumentImport(ctx, "a.txt", 0, nil)
			return err
		},
		"upload empty URL": func(c *deepl.Client) error {
			return c.UploadExampleDocumentImport(ctx, deepl.ExampleDocumentImport{}, strings.NewReader("x"), nil)
		},
		"upload empty content": func(c *deepl.Client) error {
			return c.UploadExampleDocumentImport(ctx, deepl.ExampleDocumentImport{UploadURL: "https://u"}, strings.NewReader(""), nil)
		},
		"import empty filename": func(c *deepl.Client) error {
			_, err := c.ImportExampleDocument(ctx, strings.NewReader("x"), "", nil)
			return err
		},
		"import nil reader": func(c *deepl.Client) error {
			_, err := c.ImportExampleDocument(ctx, nil, "a.txt", nil)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStub(t)
			err := call(s.client())
			var ae *deepl.ArgumentError
			if !errors.As(err, &ae) {
				t.Fatalf("err = %v, want *ArgumentError", err)
			}
			if s.count() != 0 {
				t.Errorf("requests = %d, want none", s.count())
			}
		})
	}
}

func TestUploadExampleDocumentImport(t *testing.T) {
	for name, tc := range map[string]struct {
		opts     *deepl.UploadExampleDocumentImportOptions
		wantType string
	}{
		"default type": {nil, "application/octet-stream"},
		"custom type":  {&deepl.UploadExampleDocumentImportOptions{ContentType: "text/plain"}, "text/plain"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(""))
			c := s.client(deepl.WithHeaders(map[string]string{"X-Trace": "1"}))
			imp := deepl.ExampleDocumentImport{JobID: exDocJobID, UploadURL: s.server.URL + "/upload?" + signedQuery}
			if err := c.UploadExampleDocumentImport(context.Background(), imp, strings.NewReader(exDocContent), tc.opts); err != nil {
				t.Fatal(err)
			}
			r := s.only()
			if r.Method != http.MethodPut || r.Path != "/upload" || r.RawQuery != signedQuery || string(r.Body) != exDocContent {
				t.Errorf("request = %s %s?%s %q", r.Method, r.Path, r.RawQuery, r.Body)
			}
			if ct := r.Header.Get("Content-Type"); ct != tc.wantType {
				t.Errorf("Content-Type = %q, want %q", ct, tc.wantType)
			}
			assertStorageHeaders(t, r, "")
		})
	}
}

func TestWaitForExampleDocumentJob(t *testing.T) {
	s := newStub(t,
		ok(exDocJobJSON(`{"status":"awaiting_input"}`)),
		ok(exDocJobJSON(`{"status":"future_status"}`)),
		ok(exDocJobJSON(`{"status":"completed","example_document_id":"`+exDocID+`"}`)))
	c := s.client()
	sleeps := c.FakeClockForTest()
	job, err := c.WaitForExampleDocumentJob(context.Background(), exDocJobID)
	if err != nil {
		t.Fatal(err)
	}
	if !job.Done() || job.ExampleDocumentID != exDocID {
		t.Fatalf("job = %+v", job)
	}
	if want := []time.Duration{5 * time.Second, 5 * time.Second}; !reflect.DeepEqual(*sleeps, want) {
		t.Errorf("sleeps = %v, want %v", *sleeps, want)
	}
}

func TestWaitForExampleDocumentJobFailureStatus(t *testing.T) {
	for name, tc := range map[string]struct{ result, want string }{
		"failed with message": {`{"status":"failed","error":{"message":"The uploaded document could not be read."}}`, "The uploaded document could not be read."},
		"expired":             {`{"status":"expired"}`, "job expired"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(exDocJobJSON(tc.result)))
			job, err := s.client().WaitForExampleDocumentJob(context.Background(), exDocJobID)
			var de *deepl.Error
			if !errors.Is(err, deepl.ErrExampleDocumentJobFailed) || !errors.As(err, &de) || de.Message != tc.want {
				t.Fatalf("got %#v, want *Error matching ErrExampleDocumentJobFailed with %q", err, tc.want)
			}
			if job.ID != exDocJobID {
				t.Errorf("job = %+v, want the last job", job)
			}
		})
	}
}

var exDocImportDone = exDocJobJSON(`{"status":"completed","example_document_id":"` + exDocID + `","skipped_chunk_count":0}`)

func TestImportExampleDocumentFile(t *testing.T) {
	s := &tmServer{base: "example_documents", jobs: []string{exDocJobJSON(`{"status":"processing"}`), exDocImportDone}}
	c := clientFor(t, s.start(t))
	sleeps := c.FakeClockForTest()
	in := writeTMX(t, "news.txt", exDocContent)
	job, err := c.ImportExampleDocumentFile(context.Background(), in, &deepl.ImportExampleDocumentOptions{
		DisplayName: "Member newsletter", ContentType: "text/plain",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !job.Done() || job.ExampleDocumentID != exDocID {
		t.Fatalf("job = %+v", job)
	}
	wantPaths := []string{
		"POST /v3/example_documents/import", "PUT /upload",
		"GET /v3/example_documents/jobs/" + exDocJobID, "GET /v3/example_documents/jobs/" + exDocJobID,
	}
	if got := s.paths(); !reflect.DeepEqual(got, wantPaths) {
		t.Fatalf("requests = %v, want %v", got, wantPaths)
	}
	assertRequest(t, s.requests[0], "POST", "/v3/example_documents/import", "",
		`{"source_file":{"file_name":"news.txt","content_type":"text/plain","content_length":`+
			strconv.Itoa(len(exDocContent))+`},"parameters":{"display_name":"Member newsletter"}}`)
	up := s.requests[1]
	if string(up.Body) != exDocContent || up.Header.Get("Content-Type") != "text/plain" {
		t.Errorf("upload = %q type %q", up.Body, up.Header.Get("Content-Type"))
	}
	assertStorageHeaders(t, up, "")
	if !reflect.DeepEqual(*sleeps, []time.Duration{5 * time.Second}) {
		t.Errorf("sleeps = %v, want one 5 s poll", *sleeps)
	}
}

func TestImportExampleDocumentDefaults(t *testing.T) {
	s := &tmServer{base: "example_documents", jobs: []string{exDocImportDone}}
	c := clientFor(t, s.start(t))
	if _, err := c.ImportExampleDocument(context.Background(), strings.NewReader(exDocContent), "news.txt", nil); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.requests[0], "POST", "/v3/example_documents/import", "",
		`{"source_file":{"file_name":"news.txt","content_length":`+strconv.Itoa(len(exDocContent))+`}}`)
	if ct := s.requests[1].Header.Get("Content-Type"); ct != "application/octet-stream" {
		t.Errorf("upload Content-Type = %q, want application/octet-stream", ct)
	}
}

func TestImportExampleDocumentFileWrapsFailuresAfterJobCreation(t *testing.T) {
	for name, tc := range map[string]struct {
		server  *tmServer
		hasJob  bool
		matches func(error) bool
	}{
		"upload error": {server: &tmServer{base: "example_documents", uploadStatus: 503, jobs: []string{exDocImportDone}},
			matches: func(err error) bool {
				var de *deepl.Error
				return errors.As(err, &de) && de.StatusCode == 503
			}},
		"failure status": {server: &tmServer{base: "example_documents", jobs: []string{exDocJobJSON(`{"status":"failed","error":{"message":"unreadable"}}`)}},
			hasJob: true, matches: func(err error) bool {
				return errors.Is(err, deepl.ErrExampleDocumentJobFailed) && strings.Contains(err.Error(), "unreadable")
			}},
		"cancelled": {server: &tmServer{base: "example_documents", jobs: []string{exDocJobJSON(`{"status":"processing"}`)}},
			matches: func(err error) bool { return errors.Is(err, context.Canceled) }},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if name == "cancelled" {
				tc.server.onPoll = cancel
			}
			c := clientFor(t, tc.server.start(t), deepl.WithMaxRetries(0))
			c.FakeClockForTest()
			_, err := c.ImportExampleDocumentFile(ctx, writeTMX(t, "a.txt", exDocContent), nil)
			var je *deepl.ExampleDocumentJobError
			if !errors.As(err, &je) {
				t.Fatalf("got %#v, want *ExampleDocumentJobError", err)
			}
			// When cancelled, the poll response may or may not arrive before the
			// request aborts, so Job is checked only for the other cases.
			if je.JobID != exDocJobID || (name != "cancelled" && (je.Job != nil) != tc.hasJob) {
				t.Errorf("JobID, Job = %q, %+v, want %q, set: %v", je.JobID, je.Job, exDocJobID, tc.hasJob)
			}
			if !tc.matches(err) {
				t.Errorf("cause not reachable: %v", err)
			}
		})
	}
}

func TestImportExampleDocumentFileErrorsBeforeJobCreationAreNotWrapped(t *testing.T) {
	s := &tmServer{base: "example_documents", createStatus: 456, jobs: []string{exDocImportDone}}
	c := clientFor(t, s.start(t), deepl.WithMaxRetries(0))
	_, err := c.ImportExampleDocumentFile(context.Background(), writeTMX(t, "a.txt", exDocContent), nil)
	var je *deepl.ExampleDocumentJobError
	if errors.As(err, &je) || !errors.Is(err, deepl.ErrQuotaExceeded) {
		t.Fatalf("got %#v, want the unwrapped quota error", err)
	}
	if _, err := c.ImportExampleDocumentFile(context.Background(), filepath.Join(t.TempDir(), "missing.txt"), nil); errors.As(err, &je) || err == nil {
		t.Fatalf("got %#v, want the unwrapped path error", err)
	}
}
