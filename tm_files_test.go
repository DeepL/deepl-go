package deepl_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	deepl "github.com/DeepL/deepl-go/v2"
)

const (
	liveLikeTMX = `<?xml version="1.0" encoding="UTF-8"?><tmx version="1.4"><body/></tmx>`
	// signedQuery stands for a pre-signed URL's signature; it must reach
	// storage unchanged.
	signedQuery = "X-Amz-Signature=ab%2Bcd&X-Amz-Expires=3600"
)

func tmJobJSON(operation, result string) string {
	return `{"job_id":"` + tmJobID + `","operation":"` + operation + `","product":"translation_memory",` +
		`"creation_time":"2026-08-06T15:04:25Z","updated_time":"2026-08-06T15:04:25Z","results":[` + result + `]}`
}

// assertStorageHeaders checks that a storage request carries neither the auth
// key nor the caller's headers.
func assertStorageHeaders(t *testing.T, r recordedRequest, userAgent string) {
	t.Helper()
	if h := r.Header.Get("Authorization"); h != "" {
		t.Errorf("Authorization = %q, want none", h)
	}
	if h := r.Header.Get("X-Trace"); h != "" {
		t.Errorf("caller header X-Trace = %q, want none", h)
	}
	ua := r.Header.Get("User-Agent")
	if sdkDefault := userAgent == "" && strings.HasPrefix(ua, "deepl-go/"); ua != userAgent && !sdkDefault {
		t.Errorf("User-Agent = %q, want %q (\"\" = the SDK's)", ua, userAgent)
	}
}

func TestUploadTranslationMemoryImport(t *testing.T) {
	cases := []struct {
		name     string
		opts     *deepl.UploadTranslationMemoryImportOptions
		wantType string
	}{
		{"default type", nil, "application/xml"},
		{"empty options", &deepl.UploadTranslationMemoryImportOptions{}, "application/xml"},
		{"custom type", &deepl.UploadTranslationMemoryImportOptions{ContentType: "application/x-tmx+xml"}, "application/x-tmx+xml"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(""))
			c := s.client(deepl.WithHeaders(map[string]string{"X-Trace": "1"}))
			imp := deepl.TranslationMemoryImport{JobID: tmJobID, UploadURL: s.server.URL + "/upload/a%2Fb?" + signedQuery}
			err := c.UploadTranslationMemoryImport(context.Background(), imp, strings.NewReader(liveLikeTMX), tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			r := s.only()
			if r.Method != http.MethodPut || r.Path != "/upload/a%2Fb" || r.RawQuery != signedQuery {
				t.Errorf("request = %s %s?%s, want PUT /upload/a%%2Fb?%s", r.Method, r.Path, r.RawQuery, signedQuery)
			}
			if string(r.Body) != liveLikeTMX {
				t.Errorf("body = %q, want the file", r.Body)
			}
			// Pre-signed PUTs reject a chunked body.
			if r.ContentLength != int64(len(liveLikeTMX)) || len(r.TransferEncoding) != 0 {
				t.Errorf("Content-Length = %d, Transfer-Encoding = %v, want %d and none", r.ContentLength, r.TransferEncoding, len(liveLikeTMX))
			}
			if ct := r.Header.Get("Content-Type"); ct != tc.wantType {
				t.Errorf("Content-Type = %q, want %q", ct, tc.wantType)
			}
			assertStorageHeaders(t, r, "")
		})
	}
}

func TestUploadTranslationMemoryImportSendsCallersUserAgent(t *testing.T) {
	s := newStub(t, ok(""))
	c := s.client(deepl.WithHeaders(map[string]string{"user-agent": "my-app/1.0", "X-Trace": "1"}))
	if err := c.UploadTranslationMemoryImport(context.Background(), deepl.TranslationMemoryImport{UploadURL: s.server.URL + "/upload"}, strings.NewReader("x"), nil); err != nil {
		t.Fatal(err)
	}
	assertStorageHeaders(t, s.only(), "my-app/1.0")
}

// TestStorageErrors checks that a storage answer is never mapped like a DeepL
// API answer, and that 429 and 5xx are retried and flagged ShouldRetry.
func TestStorageErrors(t *testing.T) {
	cases := []struct {
		status   int
		requests int
		retry    bool
	}{
		{http.StatusForbidden, 1, false},
		{http.StatusNotFound, 1, false},
		{http.StatusTooManyRequests, 2, true},
		{http.StatusServiceUnavailable, 2, true},
	}
	exportJob := func(u string) deepl.TranslationMemoryJob {
		return deepl.TranslationMemoryJob{ID: tmJobID, Results: []deepl.TranslationMemoryJobResult{{
			Status: deepl.TranslationMemoryJobStatusCompleted, DownloadURL: u,
		}}}
	}
	calls := map[string]func(*deepl.Client, string) error{
		"upload": func(c *deepl.Client, u string) error {
			return c.UploadTranslationMemoryImport(context.Background(), deepl.TranslationMemoryImport{UploadURL: u}, strings.NewReader("x"), nil)
		},
		"download": func(c *deepl.Client, u string) error {
			return c.DownloadTranslationMemoryExport(context.Background(), exportJob(u), io.Discard)
		},
	}
	for name, call := range calls {
		for _, tc := range cases {
			t.Run(name+" "+http.StatusText(tc.status), func(t *testing.T) {
				s := newStub(t, stubResponse{status: tc.status, body: `<Error><Code>AccessDenied</Code></Error>`})
				err := call(s.client(deepl.WithMaxRetries(1)), s.server.URL+"/storage?"+signedQuery)
				var de *deepl.Error
				if !errors.As(err, &de) {
					t.Fatalf("got %#v, want *Error", err)
				}
				for _, kind := range []error{deepl.ErrAuthorization, deepl.ErrNotFound, deepl.ErrTooManyRequests, deepl.ErrConnection} {
					if errors.Is(err, kind) {
						t.Errorf("storage error matches %v, want no kind", kind)
					}
				}
				if de.StatusCode != tc.status || de.ShouldRetry != tc.retry {
					t.Errorf("StatusCode, ShouldRetry = %d, %v, want %d, %v", de.StatusCode, de.ShouldRetry, tc.status, tc.retry)
				}
				if !strings.Contains(de.Message, "AccessDenied") || strings.Contains(err.Error(), "X-Amz-Signature") {
					t.Errorf("message = %q, want the storage body and no URL", de.Message)
				}
				if s.count() != tc.requests {
					t.Errorf("requests = %d, want %d", s.count(), tc.requests)
				}
			})
		}
	}
}

func TestStorageConnectionErrorHidesURL(t *testing.T) {
	s := newStub(t)
	s.server.Close()
	err := s.client(deepl.WithMaxRetries(0)).UploadTranslationMemoryImport(context.Background(),
		deepl.TranslationMemoryImport{UploadURL: s.server.URL + "/upload?" + signedQuery}, strings.NewReader("x"), nil)
	if !errors.Is(err, deepl.ErrConnection) || strings.Contains(err.Error(), "X-Amz-Signature") {
		t.Fatalf("got %v, want ErrConnection without the pre-signed URL", err)
	}
}

func TestWaitForTranslationMemoryJobPollsEvery5s(t *testing.T) {
	for name, ref := range map[string]deepl.TranslationMemoryJobID{"id": tmJobID} {
		t.Run(name, func(t *testing.T) {
			s := newStub(t,
				ok(tmJobJSON("import", `{"status":"awaiting_input"}`)),
				ok(tmJobJSON("import", `{"status":"processing"}`)),
				ok(tmJobJSON("import", `{"status":"future_status"}`)),
				ok(tmJobJSON("import", `{"status":"completed","translation_memory_id":"`+tmID+`"}`)))
			c := s.client()
			sleeps := c.FakeClockForTest()
			job, err := c.WaitForTranslationMemoryJob(context.Background(), ref)
			if err != nil {
				t.Fatal(err)
			}
			if !job.Done() || job.Results[0].TranslationMemoryID != tmID {
				t.Fatalf("job = %+v", job)
			}
			if want := []time.Duration{5 * time.Second, 5 * time.Second, 5 * time.Second}; !reflect.DeepEqual(*sleeps, want) {
				t.Errorf("sleeps = %v, want %v", *sleeps, want)
			}
			if s.count() != 4 {
				t.Errorf("requests = %d, want 4", s.count())
			}
			for _, r := range s.requests {
				assertRequest(t, r, "GET", "/v3/translation_memories/jobs/"+tmJobID, "", "")
			}
		})
	}
}

func TestWaitForTranslationMemoryJobFailureStatus(t *testing.T) {
	for name, tc := range map[string]struct{ result, want string }{
		"failed with message": {`{"status":"failed","error":{"message":"The uploaded file is not valid TMX."}}`, "The uploaded file is not valid TMX."},
		"expired":             {`{"status":"expired"}`, "job expired"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(tmJobJSON("import", `{"status":"processing"}`)), ok(tmJobJSON("import", tc.result)))
			c := s.client()
			c.FakeClockForTest()
			_, err := c.WaitForTranslationMemoryJob(context.Background(), tmJobID)
			var de *deepl.Error
			if !errors.Is(err, deepl.ErrTranslationMemoryJobFailed) || !errors.As(err, &de) || !strings.Contains(de.Message, tc.want) || de.StatusCode != 0 {
				t.Fatalf("got %#v, want *Error matching ErrTranslationMemoryJobFailed with %q", err, tc.want)
			}
			if s.count() != 2 {
				t.Errorf("requests = %d, want 2", s.count())
			}
		})
	}
}

func TestWaitForTranslationMemoryJobReturnsCallerCancellation(t *testing.T) {
	s := newStub(t, ok(tmJobJSON("import", `{"status":"processing"}`)))
	ctx, cancel := context.WithCancel(context.Background())
	c := s.client()
	c.FakeClockForTest()
	cancel()
	_, err := c.WaitForTranslationMemoryJob(ctx, tmJobID)
	if err != context.Canceled { //nolint:errorlint // the error must be ctx.Err() itself
		t.Fatalf("got %#v, want context.Canceled unwrapped", err)
	}
}

func completedExport(url string) deepl.TranslationMemoryJob {
	return deepl.TranslationMemoryJob{ID: tmJobID, Operation: "export", Results: []deepl.TranslationMemoryJobResult{{
		Status: deepl.TranslationMemoryJobStatusCompleted, DownloadURL: url,
	}}}
}

func TestDownloadTranslationMemoryExportFile(t *testing.T) {
	s := newStub(t, stubResponse{status: http.StatusOK, body: liveLikeTMX})
	c := s.client(deepl.WithHeaders(map[string]string{"X-Trace": "1"}))
	out := filepath.Join(t.TempDir(), "export.tmx")
	if err := c.DownloadTranslationMemoryExportFile(context.Background(), completedExport(s.server.URL+"/dl/1?"+signedQuery), out); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(out); string(b) != liveLikeTMX {
		t.Errorf("output = %q", b)
	}
	r := s.only()
	if r.Method != http.MethodGet || r.Path != "/dl/1" || r.RawQuery != signedQuery || len(r.Body) != 0 {
		t.Errorf("request = %s %s?%s, want GET /dl/1?%s without body", r.Method, r.Path, r.RawQuery, signedQuery)
	}
	assertStorageHeaders(t, r, "")
}

func TestDownloadTranslationMemoryExport(t *testing.T) {
	s := newStub(t, stubResponse{status: http.StatusOK, body: liveLikeTMX})
	var buf bytes.Buffer
	if err := s.client().DownloadTranslationMemoryExport(context.Background(), completedExport(s.server.URL+"/dl/1"), &buf); err != nil {
		t.Fatal(err)
	}
	if buf.String() != liveLikeTMX {
		t.Errorf("output = %q", buf.String())
	}
	assertStorageHeaders(t, s.only(), "")
}

func TestDownloadTranslationMemoryExportRetriesCutBody(t *testing.T) {
	server, hits := cutBodyServer(t, 1, "<?xml", liveLikeTMX)
	out := filepath.Join(t.TempDir(), "export.tmx")
	if err := clientFor(t, server).DownloadTranslationMemoryExportFile(context.Background(), completedExport(server.URL+"/dl"), out); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(out); string(b) != liveLikeTMX || hits.Load() != 2 {
		t.Errorf("output = %q after %d requests, want the full file after 2", b, hits.Load())
	}
}

func TestDownloadTranslationMemoryExportWithoutURL(t *testing.T) {
	jobs := map[string]deepl.TranslationMemoryJob{
		"no results":  {ID: tmJobID},
		"pending":     {ID: tmJobID, Results: []deepl.TranslationMemoryJobResult{{Status: deepl.TranslationMemoryJobStatusProcessing}}},
		"empty URL":   completedExport(""),
		"import done": {ID: tmJobID, Operation: "import", Results: []deepl.TranslationMemoryJobResult{{Status: deepl.TranslationMemoryJobStatusCompleted}}},
	}
	for name, job := range jobs {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(liveLikeTMX))
			out := filepath.Join(t.TempDir(), "export.tmx")
			err := s.client().DownloadTranslationMemoryExportFile(context.Background(), job, out)
			var ae *deepl.ArgumentError
			if !errors.As(err, &ae) || !strings.Contains(ae.Message, "no download URL") {
				t.Fatalf("got %#v, want *ArgumentError", err)
			}
			if s.count() != 0 {
				t.Errorf("requests = %d, want 0", s.count())
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Error("no output file may be created")
			}
		})
	}
}

func TestDownloadTranslationMemoryExportOutputPath(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "existing.tmx")
	if err := os.WriteFile(existing, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		path string
		want error
	}{
		"existing":          {existing, fs.ErrExist},
		"missing directory": {filepath.Join(dir, "missing", "out.tmx"), fs.ErrNotExist},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(liveLikeTMX))
			err := s.client().DownloadTranslationMemoryExportFile(context.Background(), completedExport(s.server.URL+"/dl"), tc.path)
			var pe *fs.PathError
			if !errors.As(err, &pe) || !errors.Is(err, tc.want) {
				t.Fatalf("got %#v, want *fs.PathError (%v)", err, tc.want)
			}
			if s.count() != 0 {
				t.Errorf("requests = %d, want 0", s.count())
			}
		})
	}
	if b, _ := os.ReadFile(existing); string(b) != "keep" {
		t.Errorf("existing file changed: %q", b)
	}
}

func TestDownloadTranslationMemoryExportRemovesFileOnFailure(t *testing.T) {
	s := newStub(t, stubResponse{status: http.StatusForbidden, body: "expired"})
	out := filepath.Join(t.TempDir(), "export.tmx")
	if err := s.client().DownloadTranslationMemoryExportFile(context.Background(), completedExport(s.server.URL+"/dl"), out); err == nil {
		t.Fatal("want an error")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Error("the output file must be removed on failure")
	}
}

// tmServer serves the translation memory import and export flow: job creation,
// storage upload and download, and a job status sequence.
type tmServer struct {
	createStatus, uploadStatus, downloadStatus int
	// jobs are the job status responses in order; the last one repeats.
	jobs []string
	// onPoll, if set, runs before each job status response.
	onPoll func()

	mu       sync.Mutex
	server   *httptest.Server
	requests []recordedRequest
	polls    int
}

func (s *tmServer) start(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, status int, body string) {
		if status != 0 {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"message":"stub error"}`)
			return
		}
		_, _ = io.WriteString(w, body)
	}
	mux.HandleFunc("POST /v3/translation_memories/import", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, s.createStatus, `{"job_id":"`+tmJobID+`","upload_url":"`+s.server.URL+`/upload?`+signedQuery+`"}`)
	})
	mux.HandleFunc("POST /v3/translation_memories/{id}/export", func(w http.ResponseWriter, _ *http.Request) {
		if s.createStatus != 0 {
			reply(w, s.createStatus, "")
			return
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, `{"job_id":"`+tmJobID+`","parameters":{"translation_memory_id":"`+tmID+`"}}`)
	})
	mux.HandleFunc("PUT /upload", func(w http.ResponseWriter, _ *http.Request) { reply(w, s.uploadStatus, "") })
	mux.HandleFunc("GET /download", func(w http.ResponseWriter, _ *http.Request) { reply(w, s.downloadStatus, liveLikeTMX) })
	mux.HandleFunc("GET /v3/translation_memories/jobs/{id}", func(w http.ResponseWriter, _ *http.Request) {
		if s.onPoll != nil {
			s.onPoll()
		}
		s.mu.Lock()
		body := s.jobs[min(s.polls, len(s.jobs)-1)]
		s.polls++
		s.mu.Unlock()
		_, _ = io.WriteString(w, strings.ReplaceAll(body, "{server}", s.server.URL))
	})
	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.requests = append(s.requests, recordedRequest{
			Method: r.Method, Path: r.URL.EscapedPath(), RawQuery: r.URL.RawQuery, Header: r.Header.Clone(), Body: body,
		})
		s.mu.Unlock()
		r.Body = io.NopCloser(bytes.NewReader(body))
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(s.server.Close)
	return s.server
}

// paths lists the requests as "METHOD path".
func (s *tmServer) paths() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, r := range s.requests {
		out = append(out, r.Method+" "+r.Path)
	}
	return out
}

var (
	importDone = tmJobJSON("import", `{"status":"completed","translation_memory_id":"`+tmID+`","skipped_segment_count":0}`)
	exportDone = tmJobJSON("export", `{"status":"completed","download_url":"{server}/download?`+signedQuery+`"}`)
)

func writeTMX(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestImportTranslationMemoryFile(t *testing.T) {
	s := &tmServer{jobs: []string{tmJobJSON("import", `{"status":"awaiting_input"}`), importDone}}
	c := clientFor(t, s.start(t), deepl.WithHeaders(map[string]string{"X-Trace": "1"}))
	sleeps := c.FakeClockForTest()
	in := writeTMX(t, "legal.tmx", liveLikeTMX)
	job, err := c.ImportTranslationMemoryFile(context.Background(), in, &deepl.ImportTranslationMemoryOptions{
		DisplayName: "Legal", ContentType: "application/x-tmx+xml",
	}, deepl.WithExtraBodyParameters(map[string]any{"extra": true}))
	if err != nil {
		t.Fatal(err)
	}
	if !job.Done() || job.Results[0].TranslationMemoryID != tmID {
		t.Fatalf("job = %+v", job)
	}
	wantPaths := []string{
		"POST /v3/translation_memories/import", "PUT /upload",
		"GET /v3/translation_memories/jobs/" + tmJobID, "GET /v3/translation_memories/jobs/" + tmJobID,
	}
	if got := s.paths(); !reflect.DeepEqual(got, wantPaths) {
		t.Fatalf("requests = %v, want %v", got, wantPaths)
	}
	assertRequest(t, s.requests[0], "POST", "/v3/translation_memories/import", "",
		`{"source_file":{"file_name":"legal.tmx","content_type":"application/x-tmx+xml","content_length":`+
			strconv.Itoa(len(liveLikeTMX))+`},"parameters":{"display_name":"Legal"},"extra":true}`)
	up := s.requests[1]
	if string(up.Body) != liveLikeTMX || up.RawQuery != signedQuery || up.Header.Get("Content-Type") != "application/x-tmx+xml" {
		t.Errorf("upload = %q?%s type %q", up.Body, up.RawQuery, up.Header.Get("Content-Type"))
	}
	assertStorageHeaders(t, up, "")
	if !reflect.DeepEqual(*sleeps, []time.Duration{5 * time.Second}) {
		t.Errorf("sleeps = %v, want one 5 s poll", *sleeps)
	}
}

func TestImportTranslationMemoryFileDefaults(t *testing.T) {
	s := &tmServer{jobs: []string{importDone}}
	c := clientFor(t, s.start(t))
	if _, err := c.ImportTranslationMemoryFile(context.Background(), writeTMX(t, "a.tmx", liveLikeTMX), nil); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.requests[0], "POST", "/v3/translation_memories/import", "",
		`{"source_file":{"file_name":"a.tmx","content_length":`+strconv.Itoa(len(liveLikeTMX))+`}}`)
	if ct := s.requests[1].Header.Get("Content-Type"); ct != "application/xml" {
		t.Errorf("upload Content-Type = %q, want application/xml", ct)
	}
}

func TestImportTranslationMemoryFileMissingInput(t *testing.T) {
	s := &tmServer{jobs: []string{importDone}}
	c := clientFor(t, s.start(t))
	_, err := c.ImportTranslationMemoryFile(context.Background(), filepath.Join(t.TempDir(), "missing.tmx"), nil)
	var pe *fs.PathError
	var je *deepl.TranslationMemoryJobError
	if !errors.As(err, &pe) || !errors.Is(err, fs.ErrNotExist) || errors.As(err, &je) {
		t.Fatalf("got %#v, want an unwrapped *fs.PathError", err)
	}
	if len(s.paths()) != 0 {
		t.Errorf("requests = %v, want none", s.paths())
	}
}

func TestImportTranslationMemoryReader(t *testing.T) {
	s := &tmServer{jobs: []string{importDone}}
	c := clientFor(t, s.start(t))
	job, err := c.ImportTranslationMemory(context.Background(), strings.NewReader(liveLikeTMX), "r.tmx", &deepl.ImportTranslationMemoryOptions{DisplayName: "R"})
	if err != nil {
		t.Fatal(err)
	}
	if !job.Done() || job.Results[0].TranslationMemoryID != tmID {
		t.Fatalf("job = %+v", job)
	}
	assertRequest(t, s.requests[0], "POST", "/v3/translation_memories/import", "",
		`{"source_file":{"file_name":"r.tmx","content_length":`+strconv.Itoa(len(liveLikeTMX))+`},"parameters":{"display_name":"R"}}`)
	if string(s.requests[1].Body) != liveLikeTMX {
		t.Errorf("upload body = %q", s.requests[1].Body)
	}
}

func TestImportTranslationMemoryReaderArgumentErrors(t *testing.T) {
	boom := errors.New("boom")
	for name, tc := range map[string]struct {
		r    io.Reader
		file string
		is   error
	}{
		"nil reader": {nil, "a.tmx", nil},
		"empty":      {strings.NewReader(""), "a.tmx", nil},
		"empty name": {strings.NewReader("x"), "", nil},
		"read error": {io.MultiReader(strings.NewReader("x"), iotestErrReader{boom}), "a.tmx", boom},
	} {
		t.Run(name, func(t *testing.T) {
			s := &tmServer{jobs: []string{importDone}}
			c := clientFor(t, s.start(t))
			_, err := c.ImportTranslationMemory(context.Background(), tc.r, tc.file, nil)
			var ae *deepl.ArgumentError
			if tc.is != nil && !errors.Is(err, tc.is) || tc.is == nil && !errors.As(err, &ae) {
				t.Fatalf("got %#v", err)
			}
			if len(s.paths()) != 0 {
				t.Errorf("requests = %v, want none", s.paths())
			}
		})
	}
}

type iotestErrReader struct{ err error }

func (r iotestErrReader) Read([]byte) (int, error) { return 0, r.err }

func TestImportTranslationMemoryFileUnusableInput(t *testing.T) {
	for name, path := range map[string]string{
		"empty":     writeTMX(t, "empty.tmx", ""),
		"directory": t.TempDir(),
	} {
		t.Run(name, func(t *testing.T) {
			s := &tmServer{jobs: []string{importDone}}
			c := clientFor(t, s.start(t))
			_, err := c.ImportTranslationMemoryFile(context.Background(), path, nil)
			var je *deepl.TranslationMemoryJobError
			if err == nil || errors.As(err, &je) {
				t.Fatalf("got %#v, want the unwrapped input error", err)
			}
			if len(s.paths()) != 0 {
				t.Errorf("requests = %v, want none", s.paths())
			}
		})
	}
}

func TestImportTranslationMemoryFileWrapsFailuresAfterJobCreation(t *testing.T) {
	for name, tc := range map[string]struct {
		server  *tmServer
		hasJob  bool
		matches func(error) bool
	}{
		"upload error": {server: &tmServer{uploadStatus: 503, jobs: []string{importDone}},
			matches: func(err error) bool {
				var de *deepl.Error
				return errors.As(err, &de) && de.StatusCode == 503 && de.ShouldRetry
			}},
		"failure status": {server: &tmServer{jobs: []string{tmJobJSON("import", `{"status":"failed","error":{"message":"not TMX"}}`)}},
			hasJob: true, matches: func(err error) bool {
				return errors.Is(err, deepl.ErrTranslationMemoryJobFailed) && strings.Contains(err.Error(), "not TMX")
			}},
	} {
		t.Run(name, func(t *testing.T) {
			c := clientFor(t, tc.server.start(t), deepl.WithMaxRetries(0))
			c.FakeClockForTest()
			_, err := c.ImportTranslationMemoryFile(context.Background(), writeTMX(t, "a.tmx", liveLikeTMX), nil)
			var je *deepl.TranslationMemoryJobError
			if !errors.As(err, &je) {
				t.Fatalf("got %#v, want *TranslationMemoryJobError", err)
			}
			if je.JobID != tmJobID || (je.Job != nil) != tc.hasJob || (tc.hasJob && je.Job.ID != tmJobID) {
				t.Errorf("JobID, Job = %q, %+v, want %q, set: %v", je.JobID, je.Job, tmJobID, tc.hasJob)
			}
			if !tc.matches(err) {
				t.Errorf("cause not reachable: %v", err)
			}
		})
	}
}

func TestImportTranslationMemoryFileErrorsBeforeJobCreationAreNotWrapped(t *testing.T) {
	s := &tmServer{createStatus: 456, jobs: []string{importDone}}
	c := clientFor(t, s.start(t), deepl.WithMaxRetries(0))
	_, err := c.ImportTranslationMemoryFile(context.Background(), writeTMX(t, "a.tmx", liveLikeTMX), nil)
	var je *deepl.TranslationMemoryJobError
	if errors.As(err, &je) || !errors.Is(err, deepl.ErrQuotaExceeded) {
		t.Fatalf("got %#v, want the unwrapped quota error", err)
	}
}

func TestTranslationMemoryFileHelpersWrapCallerCancellationWithJobID(t *testing.T) {
	calls := map[string]func(context.Context, *deepl.Client) error{
		"import": func(ctx context.Context, c *deepl.Client) error {
			_, err := c.ImportTranslationMemoryFile(ctx, writeTMX(t, "a.tmx", liveLikeTMX), nil)
			return err
		},
		"export": func(ctx context.Context, c *deepl.Client) error {
			_, err := c.ExportTranslationMemoryFile(ctx, tmID, filepath.Join(t.TempDir(), "out.tmx"), nil)
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			s := &tmServer{jobs: []string{tmJobJSON(name, `{"status":"processing"}`)}, onPoll: cancel}
			c := clientFor(t, s.start(t))
			c.FakeClockForTest()
			err := call(ctx, c)
			var je *deepl.TranslationMemoryJobError
			if !errors.Is(err, context.Canceled) || !errors.As(err, &je) || je.JobID != tmJobID {
				t.Fatalf("got %#v, want context.Canceled wrapped with the job id", err)
			}
		})
	}
}

func TestExportTranslationMemoryFile(t *testing.T) {
	s := &tmServer{jobs: []string{tmJobJSON("export", `{"status":"processing"}`), exportDone}}
	c := clientFor(t, s.start(t), deepl.WithHeaders(map[string]string{"X-Trace": "1"}))
	sleeps := c.FakeClockForTest()
	out := filepath.Join(t.TempDir(), "export.tmx")
	job, err := c.ExportTranslationMemoryFile(context.Background(), tmID, out, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !job.Done() || job.Operation != "export" {
		t.Fatalf("job = %+v", job)
	}
	if b, _ := os.ReadFile(out); string(b) != liveLikeTMX {
		t.Errorf("output = %q", b)
	}
	wantPaths := []string{
		"POST /v3/translation_memories/" + tmID + "/export",
		"GET /v3/translation_memories/jobs/" + tmJobID, "GET /v3/translation_memories/jobs/" + tmJobID, "GET /download",
	}
	if got := s.paths(); !reflect.DeepEqual(got, wantPaths) {
		t.Fatalf("requests = %v, want %v", got, wantPaths)
	}
	assertStorageHeaders(t, s.requests[3], "")
	if s.requests[3].RawQuery != signedQuery {
		t.Errorf("download query = %q, want %q", s.requests[3].RawQuery, signedQuery)
	}
	if !reflect.DeepEqual(*sleeps, []time.Duration{5 * time.Second}) {
		t.Errorf("sleeps = %v, want one 5 s poll", *sleeps)
	}
}

func TestExportTranslationMemoryWriter(t *testing.T) {
	s := &tmServer{jobs: []string{exportDone}}
	c := clientFor(t, s.start(t))
	var buf bytes.Buffer
	job, err := c.ExportTranslationMemory(context.Background(), tmID, &buf, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !job.Done() || buf.String() != liveLikeTMX {
		t.Fatalf("job = %+v, written %q", job, buf.String())
	}

	s = &tmServer{downloadStatus: 403, jobs: []string{exportDone}}
	c = clientFor(t, s.start(t), deepl.WithMaxRetries(0))
	_, err = c.ExportTranslationMemory(context.Background(), tmID, io.Discard, nil)
	var je *deepl.TranslationMemoryJobError
	if !errors.As(err, &je) || je.JobID != tmJobID || je.Job == nil {
		t.Fatalf("got %#v, want *TranslationMemoryJobError with the job", err)
	}
}

func TestExportTranslationMemoryFileOutputPath(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "existing.tmx")
	if err := os.WriteFile(existing, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		path string
		want error
	}{
		"existing":          {existing, fs.ErrExist},
		"missing directory": {filepath.Join(dir, "missing", "out.tmx"), fs.ErrNotExist},
	} {
		t.Run(name, func(t *testing.T) {
			s := &tmServer{jobs: []string{exportDone}}
			c := clientFor(t, s.start(t))
			_, err := c.ExportTranslationMemoryFile(context.Background(), tmID, tc.path, nil)
			var je *deepl.TranslationMemoryJobError
			if errors.As(err, &je) || !errors.Is(err, tc.want) {
				t.Fatalf("got %#v, want the unwrapped path error %v", err, tc.want)
			}
			if len(s.paths()) != 0 {
				t.Errorf("requests = %v, want none", s.paths())
			}
		})
	}
	if b, _ := os.ReadFile(existing); string(b) != "keep" {
		t.Errorf("existing file changed: %q", b)
	}
}

func TestExportTranslationMemoryFileWrapsFailuresAfterJobCreation(t *testing.T) {
	for name, tc := range map[string]struct {
		server  *tmServer
		hasJob  bool
		matches func(error) bool
	}{
		"failure status": {server: &tmServer{jobs: []string{tmJobJSON("export", `{"status":"expired"}`)}}, hasJob: true,
			matches: func(err error) bool {
				return errors.Is(err, deepl.ErrTranslationMemoryJobFailed) && strings.Contains(err.Error(), "job expired")
			}},
		"download error": {server: &tmServer{downloadStatus: 403, jobs: []string{exportDone}}, hasJob: true,
			matches: func(err error) bool {
				var de *deepl.Error
				return errors.As(err, &de) && de.StatusCode == 403 && !errors.Is(err, deepl.ErrAuthorization)
			}},
	} {
		t.Run(name, func(t *testing.T) {
			c := clientFor(t, tc.server.start(t), deepl.WithMaxRetries(0))
			c.FakeClockForTest()
			out := filepath.Join(t.TempDir(), "export.tmx")
			_, err := c.ExportTranslationMemoryFile(context.Background(), tmID, out, nil)
			var je *deepl.TranslationMemoryJobError
			if !errors.As(err, &je) {
				t.Fatalf("got %#v, want *TranslationMemoryJobError", err)
			}
			if je.JobID != tmJobID || (je.Job != nil) != tc.hasJob {
				t.Errorf("JobID, Job = %q, %+v, want %q, set: %v", je.JobID, je.Job, tmJobID, tc.hasJob)
			}
			if !tc.matches(err) {
				t.Errorf("cause not reachable: %v", err)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Error("the output file must be removed on failure")
			}
		})
	}
}

func TestExportTranslationMemoryFileErrorsBeforeJobCreationAreNotWrapped(t *testing.T) {
	s := &tmServer{createStatus: 404, jobs: []string{exportDone}}
	c := clientFor(t, s.start(t), deepl.WithMaxRetries(0))
	_, err := c.ExportTranslationMemoryFile(context.Background(), tmID, filepath.Join(t.TempDir(), "out.tmx"), nil)
	var je *deepl.TranslationMemoryJobError
	if errors.As(err, &je) || !errors.Is(err, deepl.ErrNotFound) {
		t.Fatalf("got %#v, want the unwrapped not found error", err)
	}
}

func TestTranslationMemoryJobErrorMessageOnce(t *testing.T) {
	s := &tmServer{uploadStatus: 403, jobs: []string{importDone}}
	c := clientFor(t, s.start(t), deepl.WithMaxRetries(0))
	_, err := c.ImportTranslationMemoryFile(context.Background(), writeTMX(t, "a.tmx", liveLikeTMX), nil)
	if msg := err.Error(); strings.Count(msg, "deepl:") != 1 || !strings.Contains(msg, "stub error") {
		t.Errorf("Error() = %q, want one prefix and the cause's message", msg)
	}
}

// TestStorageURLNotHTTP checks that a storage URL that can never work fails on
// the first attempt, not retried and without the URL in the message.
func TestStorageURLNotHTTP(t *testing.T) {
	for _, u := range []string{"not-a-url", "ftp://x/y?" + signedQuery, "http://%zz?" + signedQuery} {
		calls := map[string]func(*deepl.Client) error{
			"upload": func(c *deepl.Client) error {
				return c.UploadTranslationMemoryImport(context.Background(), deepl.TranslationMemoryImport{UploadURL: u}, strings.NewReader("x"), nil)
			},
			"download": func(c *deepl.Client) error {
				return c.DownloadTranslationMemoryExport(context.Background(), completedExport(u), io.Discard)
			},
		}
		for name, call := range calls {
			t.Run(name+" "+u, func(t *testing.T) {
				c, err := deepl.New(testAuthKey)
				if err != nil {
					t.Fatal(err)
				}
				sleeps := c.RecordSleepsForTest(0.5)
				err = call(c)
				var ae *deepl.ArgumentError
				if !errors.As(err, &ae) {
					t.Fatalf("got %#v, want *ArgumentError", err)
				}
				if errors.Is(err, deepl.ErrConnection) || strings.Contains(err.Error(), "X-Amz-Signature") {
					t.Errorf("err = %v, want no kind and no URL", err)
				}
				if len(*sleeps) != 0 {
					t.Errorf("sleeps = %v, want one attempt", *sleeps)
				}
			})
		}
	}
}

func TestDownloadTranslationMemoryExportRejectsNilWriter(t *testing.T) {
	s := newStub(t, ok(liveLikeTMX))
	err := s.client().DownloadTranslationMemoryExport(context.Background(), completedExport(s.server.URL+"/dl"), nil)
	var ae *deepl.ArgumentError
	if !errors.As(err, &ae) || s.count() != 0 {
		t.Fatalf("err = %v, requests = %d, want *ArgumentError without a request", err, s.count())
	}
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

func TestWrappedTranslationMemoryOperationsReportBadAPIURLsAsAPIErrors(t *testing.T) {
	var je *deepl.TranslationMemoryJobError
	var de *deepl.Error
	var ae *deepl.ArgumentError

	// An export job without a download_url.
	s := &tmServer{jobs: []string{tmJobJSON("export", `{"status":"completed"}`)}}
	c := clientFor(t, s.start(t), deepl.WithMaxRetries(0))
	for name, call := range map[string]func() error{
		"writer": func() error {
			_, err := c.ExportTranslationMemory(context.Background(), tmID, io.Discard, nil)
			return err
		},
		"file": func() error {
			_, err := c.ExportTranslationMemoryFile(context.Background(), tmID, filepath.Join(t.TempDir(), "o.tmx"), nil)
			return err
		},
	} {
		err := call()
		if !errors.As(err, &je) || !errors.As(err, &de) || errors.As(err, &ae) || je.JobID != tmJobID {
			t.Errorf("export to %s: got %#v, want a *TranslationMemoryJobError wrapping an *Error", name, err)
		}
	}

	// An import job whose upload_url is not a URL.
	st := newStub(t, stubResponse{status: 202, body: `{"job_id":"` + tmJobID + `","upload_url":"not-a-url"}`})
	_, err := st.client().ImportTranslationMemory(context.Background(), strings.NewReader(liveLikeTMX), "a.tmx", nil)
	if !errors.As(err, &je) || !errors.As(err, &de) || errors.As(err, &ae) || je.JobID != tmJobID {
		t.Errorf("import: got %#v, want a *TranslationMemoryJobError wrapping an *Error", err)
	}
	if st.count() != 1 {
		t.Errorf("requests = %d, want only the job creation", st.count())
	}
}
