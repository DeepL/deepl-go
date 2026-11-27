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

	deepl "github.com/DeepLcom/deepl-go"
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

func TestUploadTranslationMemoryFile(t *testing.T) {
	cases := []struct {
		name     string
		ref      func(url string) deepl.TranslationMemoryImportRef
		opts     *deepl.UploadTranslationMemoryFileOptions
		wantType string
	}{
		{"import object, default type", func(u string) deepl.TranslationMemoryImportRef {
			return deepl.TranslationMemoryImport{JobID: tmJobID, UploadURL: u}
		}, nil, "application/xml"},
		{"import pointer", func(u string) deepl.TranslationMemoryImportRef {
			return &deepl.TranslationMemoryImport{JobID: tmJobID, UploadURL: u}
		}, &deepl.UploadTranslationMemoryFileOptions{}, "application/xml"},
		{"URL, custom type", func(u string) deepl.TranslationMemoryImportRef {
			return deepl.TranslationMemoryUploadURL(u)
		}, &deepl.UploadTranslationMemoryFileOptions{ContentType: "application/x-tmx+xml"}, "application/x-tmx+xml"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newStub(t, ok(""))
			c := s.client(deepl.WithHeaders(map[string]string{"X-Trace": "1"}))
			err := c.UploadTranslationMemoryFile(context.Background(), tc.ref(s.server.URL+"/upload/a%2Fb?"+signedQuery), []byte(liveLikeTMX), tc.opts)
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

func TestUploadTranslationMemoryFileSendsCallersUserAgent(t *testing.T) {
	s := newStub(t, ok(""))
	c := s.client(deepl.WithHeaders(map[string]string{"user-agent": "my-app/1.0", "X-Trace": "1"}))
	if err := c.UploadTranslationMemoryFile(context.Background(), deepl.TranslationMemoryUploadURL(s.server.URL+"/upload"), []byte("x"), nil); err != nil {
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
		return deepl.TranslationMemoryJob{JobID: tmJobID, Results: []deepl.TranslationMemoryJobResult{{
			Status: deepl.TranslationMemoryJobStatusCompleted, DownloadURL: &u,
		}}}
	}
	calls := map[string]func(*deepl.Client, string) error{
		"upload": func(c *deepl.Client, u string) error {
			return c.UploadTranslationMemoryFile(context.Background(), deepl.TranslationMemoryUploadURL(u), []byte("x"), nil)
		},
		"download": func(c *deepl.Client, u string) error {
			return c.DownloadTranslationMemoryExportToWriter(context.Background(), exportJob(u), io.Discard)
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
				if de.HTTPStatusCode != tc.status || de.ShouldRetry != tc.retry {
					t.Errorf("HTTPStatusCode, ShouldRetry = %d, %v, want %d, %v", de.HTTPStatusCode, de.ShouldRetry, tc.status, tc.retry)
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
	err := s.client(deepl.WithMaxRetries(0)).UploadTranslationMemoryFile(context.Background(),
		deepl.TranslationMemoryUploadURL(s.server.URL+"/upload?"+signedQuery), []byte("x"), nil)
	if !errors.Is(err, deepl.ErrConnection) || strings.Contains(err.Error(), "X-Amz-Signature") {
		t.Fatalf("got %v, want ErrConnection without the pre-signed URL", err)
	}
}

func TestWaitUntilTranslationMemoryJobDonePollsEvery5s(t *testing.T) {
	for name, ref := range map[string]deepl.TranslationMemoryJobRef{
		"id": deepl.TranslationMemoryJobID(tmJobID), "object": deepl.TranslationMemoryJob{JobID: tmJobID},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStub(t,
				ok(tmJobJSON("import", `{"status":"awaiting_input"}`)),
				ok(tmJobJSON("import", `{"status":"processing"}`)),
				ok(tmJobJSON("import", `{"status":"future_status"}`)),
				ok(tmJobJSON("import", `{"status":"completed","translation_memory_id":"`+tmID+`"}`)))
			c := s.client()
			sleeps := c.FakeClockForTest()
			job, err := c.WaitUntilTranslationMemoryJobDone(context.Background(), ref, nil)
			if err != nil {
				t.Fatal(err)
			}
			if !job.Done() || job.Result.TranslationMemoryID == nil || *job.Result.TranslationMemoryID != tmID {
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

func TestWaitUntilTranslationMemoryJobDoneFailureStatus(t *testing.T) {
	for name, tc := range map[string]struct{ result, want string }{
		"failed with message": {`{"status":"failed","error":{"message":"The uploaded file is not valid TMX."}}`, "The uploaded file is not valid TMX."},
		"expired":             {`{"status":"expired"}`, "job expired"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(tmJobJSON("import", `{"status":"processing"}`)), ok(tmJobJSON("import", tc.result)))
			c := s.client()
			c.FakeClockForTest()
			_, err := c.WaitUntilTranslationMemoryJobDone(context.Background(), deepl.TranslationMemoryJobID(tmJobID), nil)
			var de *deepl.Error
			if !errors.As(err, &de) || !strings.Contains(de.Message, tc.want) || de.HTTPStatusCode != 0 {
				t.Fatalf("got %#v, want *Error with %q", err, tc.want)
			}
			if s.count() != 2 {
				t.Errorf("requests = %d, want 2", s.count())
			}
		})
	}
}

func TestWaitUntilTranslationMemoryJobDoneTimeout(t *testing.T) {
	for _, tc := range []struct {
		timeout  time.Duration
		requests int
		sleeps   []time.Duration
	}{
		{12 * time.Second, 4, []time.Duration{5 * time.Second, 5 * time.Second, 2 * time.Second}},
		{0, 1, nil},
		{-time.Second, 1, nil},
	} {
		t.Run(tc.timeout.String(), func(t *testing.T) {
			s := newStub(t, ok(tmJobJSON("import", `{"status":"awaiting_input"}`)))
			c := s.client()
			sleeps := c.FakeClockForTest()
			_, err := c.WaitUntilTranslationMemoryJobDone(context.Background(), deepl.TranslationMemoryJobID(tmJobID), &deepl.WaitOptions{Timeout: deepl.Ptr(tc.timeout)})
			var de *deepl.Error
			if !errors.As(err, &de) || !strings.Contains(de.Message, "did not finish") {
				t.Fatalf("got %#v, want the timeout *Error", err)
			}
			if s.count() != tc.requests {
				t.Errorf("status requests = %d, want %d", s.count(), tc.requests)
			}
			if len(*sleeps)+len(tc.sleeps) > 0 && !reflect.DeepEqual(*sleeps, tc.sleeps) {
				t.Errorf("sleeps = %v, want %v (the last one cut to the deadline)", *sleeps, tc.sleeps)
			}
		})
	}
}

func TestWaitUntilTranslationMemoryJobDoneReturnsCallerCancellation(t *testing.T) {
	s := newStub(t, ok(tmJobJSON("import", `{"status":"processing"}`)))
	ctx, cancel := context.WithCancel(context.Background())
	c := s.client()
	c.FakeClockForTest()
	cancel()
	_, err := c.WaitUntilTranslationMemoryJobDone(ctx, deepl.TranslationMemoryJobID(tmJobID), nil)
	if err != context.Canceled { //nolint:errorlint // the error must be ctx.Err() itself
		t.Fatalf("got %#v, want context.Canceled unwrapped", err)
	}
}

func completedExport(url string) deepl.TranslationMemoryJob {
	return deepl.TranslationMemoryJob{JobID: tmJobID, Operation: "export", Results: []deepl.TranslationMemoryJobResult{{
		Status: deepl.TranslationMemoryJobStatusCompleted, DownloadURL: &url,
	}}}
}

func TestDownloadTranslationMemoryExport(t *testing.T) {
	s := newStub(t, stubResponse{status: http.StatusOK, body: liveLikeTMX})
	c := s.client(deepl.WithHeaders(map[string]string{"X-Trace": "1"}))
	out := filepath.Join(t.TempDir(), "export.tmx")
	if err := c.DownloadTranslationMemoryExport(context.Background(), completedExport(s.server.URL+"/dl/1?"+signedQuery), out); err != nil {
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

func TestDownloadTranslationMemoryExportToWriter(t *testing.T) {
	s := newStub(t, stubResponse{status: http.StatusOK, body: liveLikeTMX})
	var buf bytes.Buffer
	if err := s.client().DownloadTranslationMemoryExportToWriter(context.Background(), completedExport(s.server.URL+"/dl/1"), &buf); err != nil {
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
	if err := clientFor(t, server).DownloadTranslationMemoryExport(context.Background(), completedExport(server.URL+"/dl"), out); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(out); string(b) != liveLikeTMX || hits.Load() != 2 {
		t.Errorf("output = %q after %d requests, want the full file after 2", b, hits.Load())
	}
}

func TestDownloadTranslationMemoryExportWithoutURL(t *testing.T) {
	jobs := map[string]deepl.TranslationMemoryJob{
		"no results":  {JobID: tmJobID},
		"pending":     {JobID: tmJobID, Results: []deepl.TranslationMemoryJobResult{{Status: deepl.TranslationMemoryJobStatusProcessing}}},
		"empty URL":   completedExport(""),
		"import done": {JobID: tmJobID, Operation: "import", Results: []deepl.TranslationMemoryJobResult{{Status: deepl.TranslationMemoryJobStatusCompleted}}},
	}
	for name, job := range jobs {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(liveLikeTMX))
			out := filepath.Join(t.TempDir(), "export.tmx")
			err := s.client().DownloadTranslationMemoryExport(context.Background(), job, out)
			var de *deepl.Error
			if !errors.As(err, &de) || !strings.Contains(de.Message, "no download URL") {
				t.Fatalf("got %#v, want *Error", err)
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
			err := s.client().DownloadTranslationMemoryExport(context.Background(), completedExport(s.server.URL+"/dl"), tc.path)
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
	if err := s.client().DownloadTranslationMemoryExport(context.Background(), completedExport(s.server.URL+"/dl"), out); err == nil {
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

func TestImportTranslationMemoryFromFilepath(t *testing.T) {
	s := &tmServer{jobs: []string{tmJobJSON("import", `{"status":"awaiting_input"}`), importDone}}
	c := clientFor(t, s.start(t), deepl.WithHeaders(map[string]string{"X-Trace": "1"}))
	sleeps := c.FakeClockForTest()
	in := writeTMX(t, "legal.tmx", liveLikeTMX)
	job, err := c.ImportTranslationMemoryFromFilepath(context.Background(), in, &deepl.ImportTranslationMemoryOptions{
		DisplayName: "Legal", ContentType: "application/x-tmx+xml", Timeout: deepl.Ptr(time.Minute),
		ExtraBodyParameters: map[string]any{"extra": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !job.Done() || job.Result.TranslationMemoryID == nil || *job.Result.TranslationMemoryID != tmID {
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

func TestImportTranslationMemoryFromFilepathDefaults(t *testing.T) {
	s := &tmServer{jobs: []string{importDone}}
	c := clientFor(t, s.start(t))
	if _, err := c.ImportTranslationMemoryFromFilepath(context.Background(), writeTMX(t, "a.tmx", liveLikeTMX), nil); err != nil {
		t.Fatal(err)
	}
	assertRequest(t, s.requests[0], "POST", "/v3/translation_memories/import", "",
		`{"source_file":{"file_name":"a.tmx","content_length":`+strconv.Itoa(len(liveLikeTMX))+`}}`)
	if ct := s.requests[1].Header.Get("Content-Type"); ct != "application/xml" {
		t.Errorf("upload Content-Type = %q, want application/xml", ct)
	}
}

func TestImportTranslationMemoryFromFilepathMissingInput(t *testing.T) {
	s := &tmServer{jobs: []string{importDone}}
	c := clientFor(t, s.start(t))
	_, err := c.ImportTranslationMemoryFromFilepath(context.Background(), filepath.Join(t.TempDir(), "missing.tmx"), nil)
	var ae *deepl.ArgumentError
	var je *deepl.TranslationMemoryJobError
	if !errors.As(err, &ae) || errors.As(err, &je) {
		t.Fatalf("got %#v, want an unwrapped *ArgumentError", err)
	}
	if len(s.paths()) != 0 {
		t.Errorf("requests = %v, want none", s.paths())
	}
}

func TestImportTranslationMemoryFromFilepathUnusableInput(t *testing.T) {
	for name, path := range map[string]string{
		"empty":     writeTMX(t, "empty.tmx", ""),
		"directory": t.TempDir(),
	} {
		t.Run(name, func(t *testing.T) {
			s := &tmServer{jobs: []string{importDone}}
			c := clientFor(t, s.start(t))
			_, err := c.ImportTranslationMemoryFromFilepath(context.Background(), path, nil)
			var je *deepl.TranslationMemoryJobError
			if !errors.As(err, &je) || je.JobID != "" || je.Job != nil {
				t.Fatalf("got %#v, want *TranslationMemoryJobError without job", err)
			}
			if len(s.paths()) != 0 {
				t.Errorf("requests = %v, want none", s.paths())
			}
		})
	}
}

func TestImportTranslationMemoryFromFilepathWrapsFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		server  *tmServer
		opts    *deepl.ImportTranslationMemoryOptions
		jobID   string
		hasJob  bool
		status  int
		retry   bool
		matches func(error) bool
	}{
		"create API error": {server: &tmServer{createStatus: 456, jobs: []string{importDone}}, status: 456,
			matches: func(err error) bool { return errors.Is(err, deepl.ErrQuotaExceeded) }},
		"create argument error": {server: &tmServer{jobs: []string{importDone}},
			opts: &deepl.ImportTranslationMemoryOptions{ExtraBodyParameters: map[string]any{"bad": func() {}}},
			matches: func(err error) bool {
				var ae *deepl.ArgumentError
				return errors.As(err, &ae)
			}},
		"upload error": {server: &tmServer{uploadStatus: 503, jobs: []string{importDone}}, jobID: tmJobID, status: 503, retry: true,
			matches: func(err error) bool { return !errors.Is(err, deepl.ErrNotFound) }},
		"failure status": {server: &tmServer{jobs: []string{tmJobJSON("import", `{"status":"failed","error":{"message":"not TMX"}}`)}},
			jobID: tmJobID, hasJob: true, matches: func(err error) bool { return strings.Contains(err.Error(), "not TMX") }},
		"timeout": {server: &tmServer{jobs: []string{tmJobJSON("import", `{"status":"awaiting_input"}`)}},
			opts: &deepl.ImportTranslationMemoryOptions{Timeout: deepl.Ptr(time.Duration(0))}, jobID: tmJobID, hasJob: true,
			matches: func(err error) bool { return strings.Contains(err.Error(), "did not finish") }},
	} {
		t.Run(name, func(t *testing.T) {
			c := clientFor(t, tc.server.start(t), deepl.WithMaxRetries(0))
			c.FakeClockForTest()
			_, err := c.ImportTranslationMemoryFromFilepath(context.Background(), writeTMX(t, "a.tmx", liveLikeTMX), tc.opts)
			var je *deepl.TranslationMemoryJobError
			if !errors.As(err, &je) {
				t.Fatalf("got %#v, want *TranslationMemoryJobError", err)
			}
			if je.JobID != tc.jobID || (je.Job != nil) != tc.hasJob || (tc.hasJob && je.Job.JobID != tmJobID) {
				t.Errorf("JobID, Job = %q, %+v, want %q, set: %v", je.JobID, je.Job, tc.jobID, tc.hasJob)
			}
			if je.HTTPStatusCode != tc.status || je.ShouldRetry != tc.retry {
				t.Errorf("HTTPStatusCode, ShouldRetry = %d, %v, want %d, %v", je.HTTPStatusCode, je.ShouldRetry, tc.status, tc.retry)
			}
			if !tc.matches(err) {
				t.Errorf("cause not reachable: %v", err)
			}
		})
	}
}

func TestTranslationMemoryFileHelpersReturnCallerCancellation(t *testing.T) {
	calls := map[string]func(context.Context, *deepl.Client) error{
		"import": func(ctx context.Context, c *deepl.Client) error {
			_, err := c.ImportTranslationMemoryFromFilepath(ctx, writeTMX(t, "a.tmx", liveLikeTMX), nil)
			return err
		},
		"export": func(ctx context.Context, c *deepl.Client) error {
			_, err := c.ExportTranslationMemoryToFilepath(ctx, deepl.TranslationMemoryID(tmID), filepath.Join(t.TempDir(), "out.tmx"), nil)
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
			if err := call(ctx, c); err != context.Canceled { //nolint:errorlint // the error must be ctx.Err() itself
				t.Fatalf("got %#v, want context.Canceled unwrapped", err)
			}
		})
	}
}

func TestExportTranslationMemoryToFilepath(t *testing.T) {
	s := &tmServer{jobs: []string{tmJobJSON("export", `{"status":"processing"}`), exportDone}}
	c := clientFor(t, s.start(t), deepl.WithHeaders(map[string]string{"X-Trace": "1"}))
	sleeps := c.FakeClockForTest()
	out := filepath.Join(t.TempDir(), "export.tmx")
	job, err := c.ExportTranslationMemoryToFilepath(context.Background(), deepl.TranslationMemoryID(tmID), out,
		&deepl.WaitOptions{Timeout: deepl.Ptr(time.Minute)})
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

func TestExportTranslationMemoryToFilepathOutputPath(t *testing.T) {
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
			_, err := c.ExportTranslationMemoryToFilepath(context.Background(), deepl.TranslationMemoryID(tmID), tc.path, nil)
			var je *deepl.TranslationMemoryJobError
			if !errors.As(err, &je) || je.JobID != "" || je.Job != nil || !errors.Is(err, tc.want) {
				t.Fatalf("got %#v, want *TranslationMemoryJobError without job wrapping %v", err, tc.want)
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

func TestExportTranslationMemoryToFilepathWrapsFailures(t *testing.T) {
	for name, tc := range map[string]struct {
		server  *tmServer
		tm      deepl.TranslationMemoryRef
		opts    *deepl.WaitOptions
		jobID   string
		hasJob  bool
		status  int
		matches func(error) bool
	}{
		"create argument error": {server: &tmServer{jobs: []string{exportDone}}, tm: deepl.TranslationMemoryID(""),
			matches: func(err error) bool {
				var ae *deepl.ArgumentError
				return errors.As(err, &ae)
			}},
		"create API error": {server: &tmServer{createStatus: 404, jobs: []string{exportDone}}, status: 404,
			matches: func(err error) bool { return errors.Is(err, deepl.ErrNotFound) }},
		"failure status": {server: &tmServer{jobs: []string{tmJobJSON("export", `{"status":"expired"}`)}}, jobID: tmJobID, hasJob: true,
			matches: func(err error) bool { return strings.Contains(err.Error(), "job expired") }},
		"timeout": {server: &tmServer{jobs: []string{tmJobJSON("export", `{"status":"processing"}`)}},
			opts: &deepl.WaitOptions{Timeout: deepl.Ptr(time.Duration(0))}, jobID: tmJobID, hasJob: true,
			matches: func(err error) bool { return strings.Contains(err.Error(), "did not finish") }},
		"download error": {server: &tmServer{downloadStatus: 403, jobs: []string{exportDone}}, jobID: tmJobID, hasJob: true, status: 403,
			matches: func(err error) bool { return !errors.Is(err, deepl.ErrAuthorization) }},
	} {
		t.Run(name, func(t *testing.T) {
			c := clientFor(t, tc.server.start(t), deepl.WithMaxRetries(0))
			c.FakeClockForTest()
			tm := tc.tm
			if tm == nil {
				tm = deepl.TranslationMemoryID(tmID)
			}
			out := filepath.Join(t.TempDir(), "export.tmx")
			_, err := c.ExportTranslationMemoryToFilepath(context.Background(), tm, out, tc.opts)
			var je *deepl.TranslationMemoryJobError
			if !errors.As(err, &je) {
				t.Fatalf("got %#v, want *TranslationMemoryJobError", err)
			}
			if je.JobID != tc.jobID || (je.Job != nil) != tc.hasJob {
				t.Errorf("JobID, Job = %q, %+v, want %q, set: %v", je.JobID, je.Job, tc.jobID, tc.hasJob)
			}
			if je.HTTPStatusCode != tc.status {
				t.Errorf("HTTPStatusCode = %d, want %d", je.HTTPStatusCode, tc.status)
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

func TestTranslationMemoryJobErrorMessageOnce(t *testing.T) {
	s := &tmServer{createStatus: 456, jobs: []string{importDone}}
	c := clientFor(t, s.start(t), deepl.WithMaxRetries(0))
	_, err := c.ImportTranslationMemoryFromFilepath(context.Background(), writeTMX(t, "a.tmx", liveLikeTMX), nil)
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
				return c.UploadTranslationMemoryFile(context.Background(), deepl.TranslationMemoryUploadURL(u), []byte("x"), nil)
			},
			"download": func(c *deepl.Client) error {
				return c.DownloadTranslationMemoryExportToWriter(context.Background(), completedExport(u), io.Discard)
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
				var de *deepl.Error
				if !errors.As(err, &de) || de.ShouldRetry || de.HTTPStatusCode != 0 {
					t.Fatalf("got %#v, want a non-retryable *Error", err)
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
