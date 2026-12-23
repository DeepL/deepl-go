package deepl_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	deepl "github.com/DeepL/deepl-go/v2"
)

var docHandle = deepl.DocumentHandle{
	ID:  "doc-1234567890",
	Key: "key-abcdef0123456789",
}

const handleJSON = `{"document_id":"doc-1234567890","document_key":"key-abcdef0123456789"}`

// multipartUpload is a parsed document upload: form fields plus the file part.
type multipartUpload struct {
	fields   map[string][]string
	filename string
	content  string
}

func parseUpload(t *testing.T, r recordedRequest) multipartUpload {
	t.Helper()
	_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		t.Fatalf("Content-Type: %v", err)
	}
	form, err := multipart.NewReader(bytes.NewReader(r.Body), params["boundary"]).ReadForm(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	up := multipartUpload{fields: form.Value}
	if files := form.File["file"]; len(files) == 1 {
		f, err := files[0].Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(f)
		up.filename, up.content = files[0].Filename, string(b)
	}
	return up
}

func writeInput(t *testing.T, content string) string {
	t.Helper()
	in := filepath.Join(t.TempDir(), "in.txt")
	if err := os.WriteFile(in, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return in
}

func TestTranslateDocumentUploadSendsOptions(t *testing.T) {
	s := newStub(t, ok(handleJSON))
	in := writeInput(t, "hello")
	h, err := s.client().UploadDocumentFile(context.Background(), in, "DE", &deepl.TranslateDocumentOptions{
		SourceLang:                 "EN",
		GlossaryIDs:                []deepl.GlossaryID{"g1", "g2"},
		StyleRuleID:                "s1",
		StyleProfileID:             "p1",
		TranslationMemoryID:        "tm1",
		TranslationMemoryThreshold: deepl.Ptr(0),
		Formality:                  deepl.FormalityLess,
		OutputFormat:               "pdf",
		EnableWatermark:            deepl.Ptr(false),
	}, deepl.WithExtraBodyParameters(map[string]any{"extra": "x", "formality": "more", "output_format": nil}))
	if err != nil {
		t.Fatal(err)
	}
	if h != docHandle {
		t.Fatalf("handle = %+v", h)
	}
	r := s.only()
	if r.Method != http.MethodPost || r.Path != "/v2/document" {
		t.Errorf("request = %s %s", r.Method, r.Path)
	}
	up := parseUpload(t, r)
	want := map[string][]string{
		"target_lang": {"DE"}, "source_lang": {"EN"}, "formality": {"more"}, "glossary_ids": {"g1,g2"},
		"style_id": {"s1"}, "style_profile_id": {"p1"}, "translation_memory_id": {"tm1"},
		"translation_memory_threshold": {"0"}, "enable_watermark": {"false"}, "extra": {"x"},
	}
	if !reflect.DeepEqual(up.fields, want) {
		t.Errorf("fields = %v, want %v", up.fields, want)
	}
	if up.filename != "in.txt" || up.content != "hello" {
		t.Errorf("file part = %q: %q", up.filename, up.content)
	}
}

func TestTranslateDocumentUploadMinimal(t *testing.T) {
	s := newStub(t, ok(handleJSON))
	in := writeInput(t, "hello")
	if _, err := s.client().UploadDocumentFile(context.Background(), in, "DE", nil); err != nil {
		t.Fatal(err)
	}
	up := parseUpload(t, s.only())
	if want := map[string][]string{"target_lang": {"DE"}}; !reflect.DeepEqual(up.fields, want) {
		t.Errorf("fields = %v, want %v", up.fields, want)
	}
	if up.filename != "in.txt" {
		t.Errorf("filename = %q, want the input's base name", up.filename)
	}
}

func TestTranslateDocumentUploadSingleGlossaryAndWatermark(t *testing.T) {
	s := newStub(t, ok(handleJSON))
	_, err := s.client().UploadDocument(context.Background(), strings.NewReader("hi"), "a.txt", "DE",
		&deepl.TranslateDocumentOptions{SourceLang: "EN", GlossaryID: "g1", EnableWatermark: deepl.Ptr(true)})
	if err != nil {
		t.Fatal(err)
	}
	up := parseUpload(t, s.only())
	want := map[string][]string{"target_lang": {"DE"}, "source_lang": {"EN"}, "glossary_id": {"g1"}, "enable_watermark": {"true"}}
	if !reflect.DeepEqual(up.fields, want) {
		t.Errorf("fields = %v, want %v", up.fields, want)
	}
	if up.filename != "a.txt" || up.content != "hi" {
		t.Errorf("file part = %q: %q", up.filename, up.content)
	}
}

func TestTranslateDocumentUploadSendsTranslationMemoryIDsAndCustomInstructions(t *testing.T) {
	s := newStub(t, ok(handleJSON))
	instructions := []string{"Use a friendly, \"diplomatic\" tone – très poli", "Be brief"}
	_, err := s.client().UploadDocument(context.Background(), strings.NewReader("hi"), "a.txt", "DE",
		&deepl.TranslateDocumentOptions{
			TranslationMemoryIDs: []deepl.TranslationMemoryID{"tm1", "tm2"},
			CustomInstructions:   instructions,
		})
	if err != nil {
		t.Fatal(err)
	}
	up := parseUpload(t, s.only())
	if got := up.fields["translation_memory_ids"]; !reflect.DeepEqual(got, []string{"tm1,tm2"}) {
		t.Errorf("translation_memory_ids = %q, want one field \"tm1,tm2\"", got)
	}
	got := up.fields["custom_instructions"]
	if len(got) != 1 {
		t.Fatalf("custom_instructions = %q, want one field", got)
	}
	var decoded []string
	if err := json.Unmarshal([]byte(got[0]), &decoded); err != nil {
		t.Fatalf("custom_instructions %q is not a JSON array: %v", got[0], err)
	}
	if !reflect.DeepEqual(decoded, instructions) {
		t.Errorf("custom_instructions = %q, want %q", decoded, instructions)
	}
}

func TestTranslateDocumentUploadThresholdWithOnlyTranslationMemoryIDs(t *testing.T) {
	s := newStub(t, ok(handleJSON))
	_, err := s.client().UploadDocument(context.Background(), strings.NewReader("hi"), "a.txt", "DE",
		&deepl.TranslateDocumentOptions{
			TranslationMemoryIDs:       []deepl.TranslationMemoryID{"tm1"},
			TranslationMemoryThreshold: deepl.Ptr(90),
		})
	if err != nil {
		t.Fatal(err)
	}
	up := parseUpload(t, s.only())
	want := map[string][]string{"target_lang": {"DE"}, "translation_memory_ids": {"tm1"}, "translation_memory_threshold": {"90"}}
	if !reflect.DeepEqual(up.fields, want) {
		t.Errorf("fields = %v, want %v", up.fields, want)
	}
}

func TestTranslateDocumentUploadOmitsEmptyTranslationMemoryIDsAndCustomInstructions(t *testing.T) {
	s := newStub(t, ok(handleJSON))
	_, err := s.client().UploadDocument(context.Background(), strings.NewReader("hi"), "a.txt", "DE",
		&deepl.TranslateDocumentOptions{
			TranslationMemoryIDs: []deepl.TranslationMemoryID{},
			CustomInstructions:   []string{},
		})
	if err != nil {
		t.Fatal(err)
	}
	up := parseUpload(t, s.only())
	if want := map[string][]string{"target_lang": {"DE"}}; !reflect.DeepEqual(up.fields, want) {
		t.Errorf("fields = %v, want %v", up.fields, want)
	}
}

func TestTranslateDocumentUploadArgumentErrors(t *testing.T) {
	ids := make([]deepl.GlossaryID, 6)
	for i := range ids {
		ids[i] = deepl.GlossaryID(fmt.Sprint("g", i))
	}
	cases := map[string]struct {
		target string
		opts   *deepl.TranslateDocumentOptions
	}{
		"empty targetLang":           {"", nil},
		"Glossary and GlossaryIDs":   {"DE", &deepl.TranslateDocumentOptions{SourceLang: "EN", GlossaryID: "a", GlossaryIDs: ids[:1]}},
		"more than five GlossaryIDs": {"DE", &deepl.TranslateDocumentOptions{SourceLang: "EN", GlossaryIDs: ids}},
		"Glossary without source":    {"DE", &deepl.TranslateDocumentOptions{GlossaryID: "a"}},
		"GlossaryIDs without source": {"DE", &deepl.TranslateDocumentOptions{GlossaryIDs: ids[:1]}},
		"threshold without TM":       {"DE", &deepl.TranslateDocumentOptions{SourceLang: "EN", TranslationMemoryThreshold: deepl.Ptr(50)}},
		"threshold with empty TranslationMemoryIDs": {"DE", &deepl.TranslateDocumentOptions{
			TranslationMemoryIDs: []deepl.TranslationMemoryID{}, TranslationMemoryThreshold: deepl.Ptr(50)}},
		"threshold below 0": {"DE", &deepl.TranslateDocumentOptions{
			SourceLang: "EN", TranslationMemoryID: "tm", TranslationMemoryThreshold: deepl.Ptr(-1)}},
		"threshold above 100": {"DE", &deepl.TranslateDocumentOptions{
			SourceLang: "EN", TranslationMemoryID: "tm", TranslationMemoryThreshold: deepl.Ptr(101)}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(handleJSON))
			_, err := s.client().UploadDocumentFile(context.Background(), writeInput(t, "hi"), tc.target, tc.opts)
			var ae *deepl.ArgumentError
			if !errors.As(err, &ae) {
				t.Fatalf("got %v, want *ArgumentError", err)
			}
			if s.count() != 0 {
				t.Errorf("%d requests sent, want none", s.count())
			}
		})
	}
}

func TestTranslateDocumentUploadMissingInputFile(t *testing.T) {
	s := newStub(t, ok(handleJSON))
	_, err := s.client().UploadDocumentFile(context.Background(), filepath.Join(t.TempDir(), "missing.txt"), "DE", nil)
	var pe *fs.PathError
	if !errors.As(err, &pe) || !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want the untouched *fs.PathError", err)
	}
	if s.count() != 0 {
		t.Errorf("%d requests sent, want none", s.count())
	}
}

func TestTranslateDocumentUploadUnreadableInput(t *testing.T) {
	s := newStub(t, ok(handleJSON))
	_, err := s.client().UploadDocumentFile(context.Background(), t.TempDir(), "DE", nil) // a directory
	var pe *fs.PathError
	if !errors.As(err, &pe) {
		t.Fatalf("got %#v, want *fs.PathError", err)
	}
	if s.count() != 0 {
		t.Errorf("%d requests sent, want none", s.count())
	}
}

func TestUploadDocumentRejectsEmptyFilenameAndNilReader(t *testing.T) {
	s := newStub(t, ok(handleJSON))
	for name, r := range map[string]io.Reader{"filename": strings.NewReader("hi"), "reader": nil} {
		filename := "a.txt"
		if name == "filename" {
			filename = ""
		}
		_, err := s.client().UploadDocument(context.Background(), r, filename, "DE", nil)
		var ae *deepl.ArgumentError
		if !errors.As(err, &ae) {
			t.Fatalf("%s: got %v, want *ArgumentError", name, err)
		}
	}
	if s.count() != 0 {
		t.Errorf("%d requests sent, want none", s.count())
	}
}

func TestGetDocumentStatus(t *testing.T) {
	s := newStub(t, ok(`{"document_id":"doc-1234567890","status":"translating","seconds_remaining":7}`))
	st, err := s.client().GetDocumentStatus(context.Background(), docHandle)
	if err != nil {
		t.Fatal(err)
	}
	want := deepl.DocumentStatus{ID: "doc-1234567890", Status: deepl.DocumentStatusCodeTranslating, TimeRemaining: 7 * time.Second}
	if !reflect.DeepEqual(st, want) {
		t.Errorf("status = %+v, want %+v (absent fields nil)", st, want)
	}
	assertRequest(t, s.only(), "POST", "/v2/document/doc-1234567890", "", `{"document_key":"key-abcdef0123456789"}`)
}

func TestDocumentStatusOKAndDone(t *testing.T) {
	for _, tc := range []struct {
		status   deepl.DocumentStatusCode
		ok, done bool
	}{
		{deepl.DocumentStatusCodeQueued, true, false},
		{deepl.DocumentStatusCodeTranslating, true, false},
		{deepl.DocumentStatusCodeDone, true, true},
		{deepl.DocumentStatusCodeError, false, false},
		{"future_status", true, false},
	} {
		st := deepl.DocumentStatus{Status: tc.status}
		if st.OK() != tc.ok || st.Done() != tc.done {
			t.Errorf("%s: OK() = %v, Done() = %v, want %v, %v", tc.status, st.OK(), st.Done(), tc.ok, tc.done)
		}
	}
}

func TestWaitForDocumentPollsEvery5s(t *testing.T) {
	s := newStub(t,
		ok(`{"document_id":"doc-1234567890","status":"queued"}`),
		ok(`{"document_id":"doc-1234567890","status":"translating","seconds_remaining":60}`),
		ok(`{"document_id":"doc-1234567890","status":"future_status"}`),
		ok(`{"document_id":"doc-1234567890","status":"done","billed_characters":11}`))
	c := s.client()
	sleeps := c.FakeClockForTest()
	st, err := c.WaitForDocument(context.Background(), docHandle)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Done() || st.BilledCharacters != 11 {
		t.Fatalf("status = %+v", st)
	}
	if want := []time.Duration{5 * time.Second, 5 * time.Second, 5 * time.Second}; !reflect.DeepEqual(*sleeps, want) {
		t.Errorf("sleeps = %v, want %v", *sleeps, want)
	}
}

func TestWaitForDocumentFailureStatus(t *testing.T) {
	s := newStub(t,
		ok(`{"document_id":"doc-1234567890","status":"translating"}`),
		ok(`{"document_id":"doc-1234567890","status":"error","error_message":"Unsupported file type"}`))
	c := s.client()
	c.FakeClockForTest()
	_, err := c.WaitForDocument(context.Background(), docHandle)
	var de *deepl.Error
	if !errors.Is(err, deepl.ErrDocumentTranslationFailed) || !errors.As(err, &de) || !strings.Contains(de.Message, "Unsupported file type") {
		t.Fatalf("got %#v, want *Error matching ErrDocumentTranslationFailed with the API's message", err)
	}
}

func TestWaitForDocumentReturnsCallerCancellation(t *testing.T) {
	s := newStub(t, ok(`{"document_id":"doc-1234567890","status":"translating"}`))
	ctx, cancel := context.WithCancel(context.Background())
	c := s.client()
	c.FakeClockForTest()
	cancel()
	_, err := c.WaitForDocument(ctx, docHandle)
	if err != context.Canceled { //nolint:errorlint // the error must be ctx.Err() itself
		t.Fatalf("got %#v, want context.Canceled unwrapped", err)
	}
}

func TestDownloadDocumentFile(t *testing.T) {
	const want = "Hallo, Welt! Dies ist das übersetzte Dokument."
	s := newStub(t, stubResponse{status: 200, body: want})
	out := filepath.Join(t.TempDir(), "out.txt")
	if err := s.client().DownloadDocumentFile(context.Background(), docHandle, out); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil || string(b) != want {
		t.Fatalf("output = %q, err %v", b, err)
	}
	assertRequest(t, s.only(), "POST", "/v2/document/doc-1234567890/result", "", `{"document_key":"key-abcdef0123456789"}`)
}

func TestDownloadDocument(t *testing.T) {
	s := newStub(t, stubResponse{status: 200, body: "Hallo"})
	var buf strings.Builder
	if err := s.client().DownloadDocument(context.Background(), docHandle, &buf); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "Hallo" {
		t.Fatalf("downloaded %q", buf.String())
	}
	assertRequest(t, s.only(), "POST", "/v2/document/doc-1234567890/result", "", `{"document_key":"key-abcdef0123456789"}`)
}

func TestTranslateDocumentDownloadExistingOutput(t *testing.T) {
	s := newStub(t, stubResponse{status: 200, body: "Hallo"})
	out := filepath.Join(t.TempDir(), "out.txt")
	if err := os.WriteFile(out, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := s.client().DownloadDocumentFile(context.Background(), docHandle, out)
	var pe *fs.PathError
	if !errors.As(err, &pe) || !errors.Is(err, fs.ErrExist) {
		t.Fatalf("got %#v, want *fs.PathError for an existing file", err)
	}
	if s.count() != 0 {
		t.Errorf("%d requests sent, want none", s.count())
	}
	if b, _ := os.ReadFile(out); string(b) != "keep" {
		t.Errorf("existing file overwritten: %q", b)
	}
}

func TestTranslateDocumentDownloadNotReady(t *testing.T) {
	s := newStub(t, stubResponse{status: http.StatusServiceUnavailable, body: `{"message":"Document not ready"}`})
	out := filepath.Join(t.TempDir(), "out.txt")
	err := s.client(deepl.WithMaxRetries(1)).DownloadDocumentFile(context.Background(), docHandle, out)
	var de *deepl.Error
	if !errors.Is(err, deepl.ErrDocumentNotReady) || !errors.As(err, &de) || de.StatusCode != 503 || !de.ShouldRetry {
		t.Fatalf("got %#v, want *Error matching ErrDocumentNotReady", err)
	}
	if s.count() != 2 {
		t.Errorf("requests = %d, want 2 (503 is retried first)", s.count())
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Error("the output file must be removed on failure")
	}
}

func TestNon503IsNotDocumentNotReady(t *testing.T) {
	s := newStub(t, stubResponse{status: http.StatusServiceUnavailable})
	_, err := s.client(deepl.WithMaxRetries(0)).GetDocumentStatus(context.Background(), docHandle)
	if err == nil || errors.Is(err, deepl.ErrDocumentNotReady) {
		t.Fatalf("got %v: a 503 outside the download is not ErrDocumentNotReady", err)
	}
}

func TestUploadNeverRetriedOn5xx(t *testing.T) {
	s := newStub(t, stubResponse{status: http.StatusServiceUnavailable})
	_, err := s.client().UploadDocument(context.Background(), strings.NewReader("hi"), "x.txt", "DE", nil)
	var de *deepl.Error
	if !errors.As(err, &de) || de.StatusCode != 503 || de.ShouldRetry {
		t.Fatalf("got %#v, want *Error with status 503 and ShouldRetry false", err)
	}
	if s.count() != 1 {
		t.Errorf("upload was attempted %d times; a create must not be retried after a 5xx", s.count())
	}
}

// smallBufListener shrinks the receive buffer of accepted connections, so the
// kernel does not hide the slow reader behind megabytes of buffering.
type smallBufListener struct{ net.Listener }

func (l smallBufListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.SetReadBuffer(64 << 10)
	}
	return conn, err
}

func TestUploadTimeoutDoesNotCutBodyStillSending(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Reading the whole body takes far longer than the timeout, every chunk
		// much less.
		buf := make([]byte, 256<<10)
		for {
			if _, err := io.ReadFull(r.Body, buf); err != nil {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		_, _ = io.WriteString(w, handleJSON)
	}))
	server.Listener = smallBufListener{server.Listener}
	server.Start()
	defer server.Close()
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
		if tc, ok := conn.(*net.TCPConn); ok {
			_ = tc.SetWriteBuffer(64 << 10)
		}
		return conn, err
	}
	c := clientFor(t, server, deepl.WithHTTPClient(&http.Client{Transport: transport}),
		deepl.WithRequestTimeout(200*time.Millisecond), deepl.WithMaxRetries(0))
	c.SetInitialBackoffForTest(time.Millisecond)
	start := time.Now()
	_, err := c.UploadDocument(context.Background(), bytes.NewReader(make([]byte, 8<<20)), "big.txt", "DE", nil)
	if err != nil {
		t.Fatalf("upload cut after %v: %v", time.Since(start), err)
	}
	if d := time.Since(start); d < 400*time.Millisecond {
		t.Errorf("upload took %v; the test needs it to outlast the timeout", d)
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

// documentServer serves upload→status→download; each handler status can be set.
type documentServer struct {
	uploadStatus, docStatus, resultStatus int
	docBody                               string
	hits                                  atomic.Int32
	// followUps records the bodies of the status and result requests.
	mu        sync.Mutex
	followUps []string
}

func (d *documentServer) record(r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.followUps = append(d.followUps, string(b))
}

func (d *documentServer) start(t *testing.T) *httptest.Server {
	t.Helper()
	reply := func(w http.ResponseWriter, status int, body string) {
		d.hits.Add(1)
		if status != 0 && status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		_, _ = io.WriteString(w, body)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/document", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, d.uploadStatus, `{"document_id":"doc-1","document_key":"key-1"}`)
	})
	mux.HandleFunc("/v2/document/doc-1", func(w http.ResponseWriter, r *http.Request) {
		d.record(r)
		body := d.docBody
		if body == "" {
			body = `{"document_id":"doc-1","status":"done","billed_characters":5}`
		}
		reply(w, d.docStatus, body)
	})
	mux.HandleFunc("/v2/document/doc-1/result", func(w http.ResponseWriter, r *http.Request) {
		d.record(r)
		reply(w, d.resultStatus, "Hallo, Welt!")
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func TestTranslateDocumentEndToEnd(t *testing.T) {
	d := &documentServer{}
	c := clientFor(t, d.start(t))
	in := writeInput(t, "Hello, world!")
	out := filepath.Join(t.TempDir(), "out.txt")
	st, err := c.TranslateDocumentFile(context.Background(), in, out, "DE", &deepl.TranslateDocumentOptions{SourceLang: "EN"})
	if err != nil {
		t.Fatal(err)
	}
	want := deepl.DocumentStatus{ID: "doc-1", Status: deepl.DocumentStatusCodeDone, BilledCharacters: 5}
	if !reflect.DeepEqual(st, want) {
		t.Errorf("status = %+v, want %+v", st, want)
	}
	b, err := os.ReadFile(out)
	if err != nil || string(b) != "Hallo, Welt!" {
		t.Fatalf("output = %q, err %v", b, err)
	}
}

func TestTranslateDocumentReaderToWriter(t *testing.T) {
	d := &documentServer{}
	c := clientFor(t, d.start(t))
	var buf bytes.Buffer
	st, err := c.TranslateDocument(context.Background(), strings.NewReader("Hello, world!"), "in.txt", &buf, "DE", nil)
	if err != nil || !st.Done() {
		t.Fatalf("status = %+v, err = %v", st, err)
	}
	if buf.String() != "Hallo, Welt!" {
		t.Errorf("output = %q", buf.String())
	}
}

func TestTranslateDocumentSendsExtraBodyParametersWithTheUploadOnly(t *testing.T) {
	extra := deepl.WithExtraBodyParameters(map[string]any{"x": 1})
	for name, call := range map[string]func(c *deepl.Client) error{
		"writer": func(c *deepl.Client) error {
			_, err := c.TranslateDocument(context.Background(), strings.NewReader("Hello"), "in.txt", io.Discard, "DE", nil, extra)
			return err
		},
		"file": func(c *deepl.Client) error {
			_, err := c.TranslateDocumentFile(context.Background(), writeInput(t, "Hello"), filepath.Join(t.TempDir(), "out.txt"), "DE", nil, extra)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			d := &documentServer{}
			if err := call(clientFor(t, d.start(t))); err != nil {
				t.Fatal(err)
			}
			want := []string{`{"document_key":"key-1"}`, `{"document_key":"key-1"}`}
			if !reflect.DeepEqual(d.followUps, want) {
				t.Errorf("status and result bodies = %q, want %q", d.followUps, want)
			}
		})
	}
}

func TestTranslateDocumentWrapsFailureAfterUploadForWriter(t *testing.T) {
	d := &documentServer{docBody: `{"document_id":"doc-1","status":"error","error_message":"bad file"}`}
	c := clientFor(t, d.start(t))
	st, err := c.TranslateDocument(context.Background(), strings.NewReader("Hello"), "in.txt", io.Discard, "DE", nil)
	var dte *deepl.DocumentTranslationError
	if !errors.As(err, &dte) || dte.Handle.ID != "doc-1" || !errors.Is(err, deepl.ErrDocumentTranslationFailed) {
		t.Fatalf("got %#v, want a wrapped failure with the handle", err)
	}
	if st.ErrorMessage != "bad file" {
		t.Errorf("status = %+v, want the failed status", st)
	}
}

func TestTranslateDocumentMissingInputIsPathError(t *testing.T) {
	d := &documentServer{}
	c := clientFor(t, d.start(t))
	out := filepath.Join(t.TempDir(), "out.txt")
	_, err := c.TranslateDocumentFile(context.Background(), filepath.Join(t.TempDir(), "missing"), out, "DE", nil)
	var pe *fs.PathError
	var dte *deepl.DocumentTranslationError
	if !errors.As(err, &pe) || errors.As(err, &dte) {
		t.Fatalf("got %#v, want an unwrapped *fs.PathError", err)
	}
	if d.hits.Load() != 0 {
		t.Errorf("%d requests sent, want none", d.hits.Load())
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Error("no output file may be created")
	}
}

func TestTranslateDocumentExistingOutput(t *testing.T) {
	d := &documentServer{}
	c := clientFor(t, d.start(t))
	out := filepath.Join(t.TempDir(), "out.txt")
	if err := os.WriteFile(out, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := c.TranslateDocumentFile(context.Background(), writeInput(t, "Hello"), out, "DE", nil)
	var dte *deepl.DocumentTranslationError
	if errors.As(err, &dte) || !errors.Is(err, fs.ErrExist) {
		t.Fatalf("got %#v, want the unwrapped path error", err)
	}
	if d.hits.Load() != 0 {
		t.Errorf("%d requests sent, want none", d.hits.Load())
	}
	if b, _ := os.ReadFile(out); string(b) != "keep" {
		t.Errorf("existing file changed: %q", b)
	}
}

func TestTranslateDocumentWrapsFailuresAfterUpload(t *testing.T) {
	for name, tc := range map[string]struct {
		server *documentServer
		check  func(error) bool
	}{
		"failure status": {server: &documentServer{docBody: `{"document_id":"doc-1","status":"error","error_message":"bad file"}`},
			check: func(err error) bool {
				return errors.Is(err, deepl.ErrDocumentTranslationFailed) && strings.Contains(err.Error(), "bad file")
			}},
		"download not ready": {server: &documentServer{resultStatus: 503},
			check: func(err error) bool { return errors.Is(err, deepl.ErrDocumentNotReady) }},
	} {
		t.Run(name, func(t *testing.T) {
			c := clientFor(t, tc.server.start(t), deepl.WithMaxRetries(0))
			out := filepath.Join(t.TempDir(), "out.txt")
			_, err := c.TranslateDocumentFile(context.Background(), writeInput(t, "Hello"), out, "DE", nil)
			var dte *deepl.DocumentTranslationError
			if !errors.As(err, &dte) {
				t.Fatalf("got %#v, want *DocumentTranslationError", err)
			}
			if dte.Handle.ID != "doc-1" || dte.Handle.Key != "key-1" {
				t.Errorf("Handle = %v, want the uploaded document", dte.Handle)
			}
			if !tc.check(err) {
				t.Errorf("cause not reachable: %v", err)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Error("the output file must be removed on failure")
			}
		})
	}
}

func TestTranslateDocumentErrorsBeforeUploadAreNotWrapped(t *testing.T) {
	for name, tc := range map[string]struct {
		server *documentServer
		target string
		check  func(error) bool
	}{
		"argument error": {server: &documentServer{}, target: "", check: func(err error) bool {
			var ae *deepl.ArgumentError
			return errors.As(err, &ae)
		}},
		"upload API error": {server: &documentServer{uploadStatus: 456}, target: "DE",
			check: func(err error) bool { return errors.Is(err, deepl.ErrQuotaExceeded) }},
	} {
		t.Run(name, func(t *testing.T) {
			c := clientFor(t, tc.server.start(t), deepl.WithMaxRetries(0))
			out := filepath.Join(t.TempDir(), "out.txt")
			_, err := c.TranslateDocumentFile(context.Background(), writeInput(t, "Hello"), out, tc.target, nil)
			var dte *deepl.DocumentTranslationError
			if errors.As(err, &dte) || !tc.check(err) {
				t.Fatalf("got %#v, want the unwrapped error", err)
			}
		})
	}
}

func TestDocumentHandleRedaction(t *testing.T) {
	h := deepl.DocumentHandle{ID: "doc-visible", Key: "key-super-secret"}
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

func TestTranslateDocumentReturnsCallerCancellation(t *testing.T) {
	for _, path := range []string{"/v2/document", "/v2/document/doc-1", "/v2/document/doc-1/result"} {
		t.Run(path, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			c := clientFor(t, cancellingDocumentServer(t, path, cancel))
			out := filepath.Join(t.TempDir(), "out.txt")
			_, err := c.TranslateDocumentFile(ctx, writeInput(t, "Hello"), out, "DE", nil)
			var dte *deepl.DocumentTranslationError
			wrapped := errors.As(err, &dte)
			// Before the upload succeeded there is no handle to keep.
			if !errors.Is(err, context.Canceled) || wrapped != (path != "/v2/document") {
				t.Fatalf("got %#v, want context.Canceled, wrapped with the handle once the upload succeeded", err)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Error("the output file must be removed on cancellation")
			}
		})
	}
}

// cutBodyServer answers the first `cuts` downloads with Content-Length 100 and
// only `prefix` bytes before closing, then with the full body.
func cutBodyServer(t *testing.T, cuts int32, prefix string, full string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if hits.Add(1) <= cuts {
			w.Header().Set("Content-Length", "100")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, prefix)
			w.(http.Flusher).Flush()
			return // the server closes the connection after a short body
		}
		_, _ = io.WriteString(w, full)
	}))
	t.Cleanup(server.Close)
	return server, &hits
}

func TestTranslateDocumentDownloadRetriesCutBody(t *testing.T) {
	server, hits := cutBodyServer(t, 1, "Hallo, ", "Hallo, Welt!")
	out := filepath.Join(t.TempDir(), "out.txt")
	if err := clientFor(t, server).DownloadDocumentFile(context.Background(), docHandle, out); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(out); string(b) != "Hallo, Welt!" {
		t.Errorf("output = %q, want the full body once", b)
	}
	if hits.Load() != 2 {
		t.Errorf("requests = %d, want 2", hits.Load())
	}
}

func TestTranslateDocumentRetriesCutBody(t *testing.T) {
	var cut atomic.Bool
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/document", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"document_id":"doc-1","document_key":"key-1"}`)
	})
	mux.HandleFunc("/v2/document/doc-1", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"document_id":"doc-1","status":"done"}`)
	})
	mux.HandleFunc("/v2/document/doc-1/result", func(w http.ResponseWriter, _ *http.Request) {
		if cut.CompareAndSwap(false, true) {
			w.Header().Set("Content-Length", "100")
			_, _ = io.WriteString(w, "Hallo, ")
			return
		}
		_, _ = io.WriteString(w, "Hallo, Welt!")
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	out := filepath.Join(t.TempDir(), "out.txt")
	if _, err := clientFor(t, server).TranslateDocumentFile(context.Background(), writeInput(t, "Hello"), out, "DE", nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(out); string(b) != "Hallo, Welt!" {
		t.Errorf("output = %q, want the full body once", b)
	}
}

func TestTranslateDocumentDownloadCutBodyWithinRetryBudget(t *testing.T) {
	server, hits := cutBodyServer(t, 10, "Hallo, ", "Hallo, Welt!")
	out := filepath.Join(t.TempDir(), "out.txt")
	err := clientFor(t, server, deepl.WithMaxRetries(2)).DownloadDocumentFile(context.Background(), docHandle, out)
	var de *deepl.Error
	if !errors.Is(err, deepl.ErrConnection) || !errors.As(err, &de) || !de.ShouldRetry {
		t.Fatalf("got %#v, want *Error matching ErrConnection", err)
	}
	if hits.Load() != 3 {
		t.Errorf("requests = %d, want 3 (2 retries)", hits.Load())
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Error("the output file must be removed on failure")
	}
}

func TestDownloadDocumentCutBody(t *testing.T) {
	t.Run("before any write: retried", func(t *testing.T) {
		server, hits := cutBodyServer(t, 1, "", "Hallo, Welt!")
		var buf strings.Builder
		if err := clientFor(t, server).DownloadDocument(context.Background(), docHandle, &buf); err != nil {
			t.Fatal(err)
		}
		if buf.String() != "Hallo, Welt!" || hits.Load() != 2 {
			t.Errorf("got %q after %d requests, want the full body after 2", buf.String(), hits.Load())
		}
	})
	t.Run("after a write: returned", func(t *testing.T) {
		server, hits := cutBodyServer(t, 1, "Hallo, ", "Hallo, Welt!")
		var buf strings.Builder
		err := clientFor(t, server).DownloadDocument(context.Background(), docHandle, &buf)
		if !errors.Is(err, deepl.ErrConnection) {
			t.Fatalf("got %v, want ErrConnection", err)
		}
		if hits.Load() != 1 || buf.String() != "Hallo, " {
			t.Errorf("got %q after %d requests, want no retry once bytes reached the writer", buf.String(), hits.Load())
		}
	})
}

func TestUploadDocumentFilenameWithQuotes(t *testing.T) {
	s := newStub(t, ok(handleJSON))
	_, err := s.client().UploadDocument(context.Background(), strings.NewReader("hi"), `my "report".txt`, "DE", nil)
	if err != nil {
		t.Fatal(err)
	}
	if up := parseUpload(t, s.only()); up.filename != `my "report".txt` {
		t.Errorf("filename = %q", up.filename)
	}
	_, err = s.client().UploadDocument(context.Background(), strings.NewReader("hi"), "a\r\nb.txt", "DE", nil)
	var ae *deepl.ArgumentError
	if !errors.As(err, &ae) {
		t.Errorf("got %v, want *ArgumentError for CR/LF", err)
	}
}

func TestUploadTimeoutCutsMissingResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done() // never answers
	}))
	defer server.Close()
	c := clientFor(t, server, deepl.WithRequestTimeout(100*time.Millisecond), deepl.WithMaxRetries(0))
	c.SetInitialBackoffForTest(time.Millisecond)
	_, err := c.UploadDocument(context.Background(), strings.NewReader("hi"), "a.txt", "DE", nil)
	if !errors.Is(err, deepl.ErrConnection) {
		t.Fatalf("got %v, want a timeout (ErrConnection)", err)
	}
}

// traceTransport is a fake RoundTripper that fires the request's trace hooks
// itself, so tests control when the request counts as written.
type traceTransport func(req *http.Request, trace *httptrace.ClientTrace) (*http.Response, error)

func (f traceTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req, httptrace.ContextClientTrace(req.Context()))
}

// waitOrDone sleeps d unless ctx ends first.
func waitOrDone(ctx context.Context, d time.Duration) error {
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func fakeClient(t *testing.T, rt traceTransport) *deepl.Client {
	t.Helper()
	c, err := deepl.New(testAuthKey, deepl.WithServerURL("http://deepl.invalid"),
		deepl.WithHTTPClient(&http.Client{Transport: rt}), deepl.WithRequestTimeout(200*time.Millisecond), deepl.WithMaxRetries(0))
	if err != nil {
		t.Fatal(err)
	}
	c.SetInitialBackoffForTest(time.Millisecond)
	return c
}

func TestTimeoutRestartsWhenRequestWritten(t *testing.T) {
	// 140 ms between the last body chunk and the written request, 140 ms until
	// the answer: within 200 ms of each restart, not of the last chunk.
	c := fakeClient(t, func(req *http.Request, trace *httptrace.ClientTrace) (*http.Response, error) {
		_, _ = io.Copy(io.Discard, req.Body)
		if err := waitOrDone(req.Context(), 140*time.Millisecond); err != nil {
			return nil, err
		}
		trace.WroteRequest(httptrace.WroteRequestInfo{})
		if err := waitOrDone(req.Context(), 140*time.Millisecond); err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(handleJSON)), Header: http.Header{}}, nil
	})
	_, err := c.UploadDocument(context.Background(), strings.NewReader("hi"), "a.txt", "DE", nil)
	if err != nil {
		t.Fatalf("cut although every phase was within the timeout: %v", err)
	}
}

func TestTimeoutNotReArmedAfterStreamedHeaders(t *testing.T) {
	// The request counts as written only after the headers arrived; the body
	// is cut only after the full timeout without progress, not by total time.
	c := fakeClient(t, func(req *http.Request, trace *httptrace.ClientTrace) (*http.Response, error) {
		pr, pw := io.Pipe()
		go func() {
			time.Sleep(30 * time.Millisecond) // after execute has seen the headers
			trace.WroteRequest(httptrace.WroteRequestInfo{})
			_, _ = io.WriteString(pw, "first ")
			for _, chunk := range []string{"second", " third"} {
				if err := waitOrDone(req.Context(), 150*time.Millisecond); err != nil {
					pw.CloseWithError(err)
					return
				}
				_, _ = io.WriteString(pw, chunk)
			}
			_ = pw.Close()
		}()
		return &http.Response{StatusCode: 200, Body: pr, Header: http.Header{}}, nil
	})
	var buf safeBuffer
	if err := c.DownloadDocument(context.Background(), docHandle, &buf); err != nil {
		t.Fatalf("streamed body cut: %v", err)
	}
	if buf.String() != "first second third" {
		t.Errorf("downloaded %q", buf.String())
	}
}

func TestDocumentTranslationErrorMessageOnce(t *testing.T) {
	d := &documentServer{docBody: `{"document_id":"doc-1","status":"error","error_message":"bad file"}`}
	out := filepath.Join(t.TempDir(), "out.txt")
	_, err := clientFor(t, d.start(t)).TranslateDocumentFile(context.Background(), writeInput(t, "Hello"), out, "DE", nil)
	if err == nil {
		t.Fatal("want an error")
	}
	msg := err.Error()
	if strings.Count(msg, "deepl:") != 1 || strings.Count(msg, "document translation failed") != 1 || !strings.Contains(msg, "bad file") {
		t.Errorf("message = %q, want each prefix once", msg)
	}
}

func TestTranslateDocumentReturnsTheFailedStatus(t *testing.T) {
	d := &documentServer{docBody: `{"document_id":"doc-1","status":"error","error_message":"bad file"}`}
	out := filepath.Join(t.TempDir(), "out.txt")
	st, err := clientFor(t, d.start(t)).TranslateDocumentFile(context.Background(), writeInput(t, "Hello"), out, "DE", nil)
	if err == nil || st.ErrorMessage != "bad file" {
		t.Fatalf("status = %+v, err = %v, want the failed status with its error message", st, err)
	}
}

func TestWrapperErrorsWithoutCauseDoNotPanic(t *testing.T) {
	_ = (&deepl.DocumentTranslationError{}).Error()
	_ = (&deepl.TranslationMemoryJobError{}).Error()
}

// TestTranslateDocumentChecksOptionsBeforeCreatingTheOutput: an invalid option
// returns before the output file exists.
func TestTranslateDocumentChecksOptionsBeforeCreatingTheOutput(t *testing.T) {
	d := &documentServer{}
	out := filepath.Join(t.TempDir(), "out.txt")
	_, err := clientFor(t, d.start(t)).TranslateDocumentFile(context.Background(), writeInput(t, "Hello"), out, "", nil)
	var ae *deepl.ArgumentError
	if !errors.As(err, &ae) {
		t.Fatalf("got %v, want *ArgumentError", err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Error("the output file must not be created")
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

func TestWaitForDocumentSendsExtraBodyParametersOnEveryPoll(t *testing.T) {
	s := newStub(t, ok(`{"status":"translating"}`), ok(`{"status":"done"}`))
	c := s.client()
	c.FakeClockForTest()
	if _, err := c.WaitForDocument(context.Background(), docHandle, deepl.WithExtraBodyParameters(map[string]any{"x": 1})); err != nil {
		t.Fatal(err)
	}
	if s.count() != 2 {
		t.Fatalf("requests = %d, want 2", s.count())
	}
	for _, r := range s.requests {
		assertRequest(t, r, "POST", "/v2/document/doc-1234567890", "", `{"document_key":"key-abcdef0123456789","x":1}`)
	}
}

func TestDocumentHandleLogValueRedactsKey(t *testing.T) {
	var buf bytes.Buffer
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("x", "handle", deepl.DocumentHandle{ID: "id1", Key: "secret-key"})
	out := buf.String()
	if strings.Contains(out, "secret-key") || !strings.Contains(out, "id1") {
		t.Errorf("log line %s", out)
	}
}
