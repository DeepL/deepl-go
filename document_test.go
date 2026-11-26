package deepl_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	deepl "github.com/DeepLcom/deepl-go"
)

var docHandle = deepl.DocumentHandle{
	DocumentID:  "doc-1234567890",
	DocumentKey: "key-abcdef0123456789",
}

func TestUploadDocument(t *testing.T) {
	var fields map[string][]string
	var file string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v2/document" {
			t.Errorf("got %s %s", r.Method, r.URL.Path)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
			return
		}
		fields = r.MultipartForm.Value
		f, hdr, err := r.FormFile("file")
		if err != nil {
			t.Error(err)
			return
		}
		b, _ := io.ReadAll(f)
		file = hdr.Filename + ":" + string(b)
		_, _ = io.WriteString(w, `{"document_id":"doc-1234567890","document_key":"key-abcdef0123456789"}`)
	}))
	defer server.Close()

	h, err := clientFor(t, server).UploadDocument(context.Background(), deepl.DocumentUpload{
		Filename: "test.txt", Content: strings.NewReader("hello"), TargetLang: "DE", SourceLang: "EN", Formality: deepl.FormalityLess,
	})
	if err != nil {
		t.Fatal(err)
	}
	if h != docHandle {
		t.Fatalf("handle = %+v", h)
	}
	want := map[string][]string{"target_lang": {"DE"}, "source_lang": {"EN"}, "formality": {"less"}}
	if !reflect.DeepEqual(fields, want) {
		t.Errorf("fields = %v, want %v", fields, want)
	}
	if file != "test.txt:hello" {
		t.Errorf("file part = %q", file)
	}
}

func TestPollDocumentSequence(t *testing.T) {
	s := newStub(t,
		ok(`{"document_id":"doc-1234567890","status":"queued"}`),
		ok(`{"document_id":"doc-1234567890","status":"future_status"}`),
		ok(`{"document_id":"doc-1234567890","status":"done","billed_characters":11}`))
	st, err := s.client().PollDocumentForTest(context.Background(), docHandle)
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != deepl.DocumentStatusCodeDone || st.BilledCharacters == nil || *st.BilledCharacters != 11 {
		t.Fatalf("status = %+v", st)
	}
	if s.count() != 3 {
		t.Errorf("status requests = %d, want 3 (an unknown status keeps polling)", s.count())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	assertRequest(t, s.requests[0], "POST", "/v2/document/doc-1234567890", "", `{"document_key":"key-abcdef0123456789"}`)
}

func TestPollDocumentErrorCarriesHandle(t *testing.T) {
	s := newStub(t,
		ok(`{"document_id":"doc-1234567890","status":"translating","seconds_remaining":1}`),
		ok(`{"document_id":"doc-1234567890","status":"error","error_message":"Unsupported file type"}`))
	_, err := s.client().PollDocumentForTest(context.Background(), docHandle)
	var de *deepl.DocumentError
	if !errors.As(err, &de) {
		t.Fatalf("got %v, want *DocumentError", err)
	}
	if de.Handle != docHandle || de.Message != "Unsupported file type" {
		t.Errorf("got %+v", de)
	}
}

func TestDownloadDocument(t *testing.T) {
	const want = "Hallo, Welt! Dies ist das übersetzte Dokument."
	s := newStub(t, stubResponse{status: 200, body: want})
	var buf strings.Builder
	if err := s.client().DownloadDocument(context.Background(), docHandle, &buf); err != nil {
		t.Fatal(err)
	}
	if buf.String() != want {
		t.Fatalf("downloaded %q, want %q", buf.String(), want)
	}
	assertRequest(t, s.only(), "POST", "/v2/document/doc-1234567890/result", "", `{"document_key":"key-abcdef0123456789"}`)
}

func TestDownloadDocumentToFileAtomic(t *testing.T) {
	s := newStub(t, stubResponse{status: 200, body: "Hallo, Welt!"})
	out := filepath.Join(t.TempDir(), "out.txt")
	if err := s.client().DownloadDocumentToFile(context.Background(), docHandle, out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(out + ".part"); !os.IsNotExist(err) {
		t.Error("the .part temp file must be renamed away on success")
	}
	b, err := os.ReadFile(out)
	if err != nil || string(b) != "Hallo, Welt!" {
		t.Fatalf("output = %q, err %v", b, err)
	}
}

func TestUploadNeverRetriedOn5xx(t *testing.T) {
	var hits int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	_, err := clientFor(t, server).UploadDocument(context.Background(), deepl.DocumentUpload{
		Filename: "x.txt", Content: strings.NewReader("hi"), TargetLang: "DE",
	})
	var de *deepl.Error
	if !errors.As(err, &de) || de.HTTPStatusCode != 503 || de.ShouldRetry {
		t.Fatalf("got %#v, want *Error with status 503 and ShouldRetry false", err)
	}
	if n := atomic.LoadInt32(&hits); n != 1 {
		t.Errorf("upload was attempted %d times; a create must not be retried after a 5xx", n)
	}
}

func TestDownloadRetriesTransient5xx(t *testing.T) {
	var hits int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if atomic.AddInt32(&hits, 1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("hallo welt"))
	}))
	defer server.Close()

	var buf strings.Builder
	if err := clientFor(t, server).DownloadDocument(context.Background(), docHandle, &buf); err != nil {
		t.Fatal(err)
	}
	if n := atomic.LoadInt32(&hits); n != 2 {
		t.Errorf("download hits = %d, want 2 (one transient 503 retried)", n)
	}
	if buf.String() != "hallo welt" {
		t.Errorf("downloaded %q", buf.String())
	}
}

// documentLifecycleServer serves a full upload→poll→download lifecycle. resultStatus
// lets a test force the result endpoint to fail.
func documentLifecycleServer(t *testing.T, resultStatus int) *httptest.Server {
	t.Helper()
	var statusCalls int32
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/document", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"document_id":"doc-1","document_key":"key-1"}`)
	})
	mux.HandleFunc("/v2/document/doc-1", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if atomic.AddInt32(&statusCalls, 1) == 1 {
			_, _ = fmt.Fprint(w, `{"document_id":"doc-1","status":"queued"}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"document_id":"doc-1","status":"done","billed_characters":5}`)
	})
	mux.HandleFunc("/v2/document/doc-1/result", func(w http.ResponseWriter, _ *http.Request) {
		if resultStatus != http.StatusOK {
			w.WriteHeader(resultStatus)
			return
		}
		_, _ = w.Write([]byte("Hallo, Welt!"))
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func TestTranslateDocumentFromFileEndToEnd(t *testing.T) {
	server := documentLifecycleServer(t, http.StatusOK)
	c := clientFor(t, server)

	dir := t.TempDir()
	in := filepath.Join(dir, "in.txt")
	out := filepath.Join(dir, "out.txt")
	if err := os.WriteFile(in, []byte("Hello, world!"), 0o644); err != nil {
		t.Fatal(err)
	}

	st, err := c.TranslateDocumentFromFile(context.Background(), in, out, "DE")
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != deepl.DocumentStatusCodeDone {
		t.Errorf("status = %v, want done", st.Status)
	}
	b, err := os.ReadFile(out)
	if err != nil || string(b) != "Hallo, Welt!" {
		t.Fatalf("output = %q, err %v", b, err)
	}
}

func TestTranslateDocumentDownloadFailureCarriesHandleNoPartial(t *testing.T) {
	server := documentLifecycleServer(t, http.StatusServiceUnavailable)
	c := clientFor(t, server)

	dir := t.TempDir()
	in := filepath.Join(dir, "in.txt")
	out := filepath.Join(dir, "out.txt")
	if err := os.WriteFile(in, []byte("Hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := c.TranslateDocumentFromFile(context.Background(), in, out, "DE")
	var de *deepl.DocumentError
	if !errors.As(err, &de) {
		t.Fatalf("got %v, want *DocumentError", err)
	}
	if de.Handle.DocumentID != "doc-1" {
		t.Errorf("billed handle must be recoverable, got %+v", de.Handle)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Error("no output file may be left behind on download failure")
	}
	if _, err := os.Stat(out + ".part"); !os.IsNotExist(err) {
		t.Error("no partial .part file may be left behind")
	}
}

func TestDocumentHandleRedaction(t *testing.T) {
	h := deepl.DocumentHandle{DocumentID: "doc-visible", DocumentKey: "key-super-secret"}
	for _, s := range []string{
		fmt.Sprintf("h=%s", h),
		fmt.Sprintf("h=%v", h),
		fmt.Sprintf("h=%#v", h),
		fmt.Sprintf("h=%+v", h),
	} {
		if strings.Contains(s, "key-super-secret") {
			t.Errorf("document handle leaked the key: %q", s)
		}
		if !strings.Contains(s, "doc-visible") {
			t.Errorf("document id should stay visible: %q", s)
		}
	}
}

// cancellingDocumentServer runs the document lifecycle; the handler for
// cancelPath cancels the caller's context before answering.
func cancellingDocumentServer(t *testing.T, cancelPath string, cancel context.CancelFunc) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	maybeCancel := func(r *http.Request) {
		if r.URL.Path == cancelPath {
			cancel()
			time.Sleep(50 * time.Millisecond)
		}
	}
	mux.HandleFunc("/v2/document", func(w http.ResponseWriter, r *http.Request) {
		maybeCancel(r)
		_, _ = io.WriteString(w, `{"document_id":"doc-1","document_key":"key-1"}`)
	})
	mux.HandleFunc("/v2/document/doc-1", func(w http.ResponseWriter, r *http.Request) {
		maybeCancel(r)
		_, _ = io.WriteString(w, `{"document_id":"doc-1","status":"done"}`)
	})
	mux.HandleFunc("/v2/document/doc-1/result", func(w http.ResponseWriter, r *http.Request) {
		maybeCancel(r)
		_, _ = io.WriteString(w, "Hallo")
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func TestTranslateDocumentFromFileReturnsCallerCancellation(t *testing.T) {
	for _, path := range []string{"/v2/document/doc-1", "/v2/document/doc-1/result"} {
		t.Run(path, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			c := clientFor(t, cancellingDocumentServer(t, path, cancel))
			dir := t.TempDir()
			in := filepath.Join(dir, "in.txt")
			if err := os.WriteFile(in, []byte("Hello"), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := c.TranslateDocumentFromFile(ctx, in, filepath.Join(dir, "out.txt"), "DE")
			if err != context.Canceled { //nolint:errorlint // the error must be ctx.Err() itself
				t.Fatalf("got %#v, want context.Canceled unwrapped", err)
			}
		})
	}
}

func TestPollTimeLimitIsNotDeadlineExceeded(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(200 * time.Millisecond):
		case <-r.Context().Done():
			return
		}
		_, _ = io.WriteString(w, `{"document_id":"doc-1","status":"translating"}`)
	}))
	defer server.Close()
	c := clientFor(t, server)
	c.SetPollTimeLimitForTest(20 * time.Millisecond)
	_, err := c.PollDocumentForTest(context.Background(), docHandle)
	var de *deepl.DocumentError
	if !errors.As(err, &de) || de.Handle != docHandle {
		t.Fatalf("got %#v, want *DocumentError with the handle", err)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("the internal poll limit must not surface as context.DeadlineExceeded: %v", err)
	}
}
