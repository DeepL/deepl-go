package deepl_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	deepl "github.com/DeepLcom/deepl-go"
)

var docHandle = deepl.DocumentHandle{
	DocumentID:  "doc-1234567890",
	DocumentKey: "key-abcdef0123456789",
}

func clientFor(t *testing.T, server *httptest.Server) *deepl.Client {
	t.Helper()
	c, err := deepl.New(testAuthKey, deepl.WithBaseURL(server.URL))
	if err != nil {
		t.Fatal(err)
	}
	c.DisableRetrySleepForTest()
	return c
}

func TestUploadDocument(t *testing.T) {
	c := stubClient(t, getFixture(t, "document_upload"))
	h, err := c.UploadDocument(context.Background(), deepl.DocumentUpload{
		Filename:   "test.txt",
		Content:    strings.NewReader("hello"),
		TargetLang: "DE",
	})
	if err != nil {
		t.Fatal(err)
	}
	if h.DocumentID != docHandle.DocumentID || h.DocumentKey != docHandle.DocumentKey {
		t.Fatalf("handle = %+v", h)
	}
}

func TestPollDocumentSequence(t *testing.T) {
	c := stubClient(t, getFixture(t, "document_status_sequence"))
	st, err := c.PollDocumentForTest(context.Background(), docHandle)
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != deepl.DocStatusDone {
		t.Fatalf("status = %v, want done", st.Status)
	}
	if st.BilledCharacters == nil || *st.BilledCharacters != 11 {
		t.Errorf("billed = %v, want 11", st.BilledCharacters)
	}
}

func TestPollDocumentErrorCarriesHandle(t *testing.T) {
	c := stubClient(t, getFixture(t, "document_status_error_sequence"))
	_, err := c.PollDocumentForTest(context.Background(), docHandle)
	var de *deepl.DocumentError
	if !errors.As(err, &de) {
		t.Fatalf("got %v, want *DocumentError", err)
	}
	if de.Handle.DocumentID != docHandle.DocumentID {
		t.Errorf("handle not preserved: %+v", de.Handle)
	}
	if de.Message != "Unsupported file type" {
		t.Errorf("message = %q", de.Message)
	}
}

func TestDownloadDocument(t *testing.T) {
	c := stubClient(t, getFixture(t, "document_result"))
	var buf strings.Builder
	if err := c.DownloadDocument(context.Background(), docHandle, &buf); err != nil {
		t.Fatal(err)
	}
	const want = "Hallo, Welt! Dies ist das übersetzte Dokument."
	if buf.String() != want {
		t.Fatalf("downloaded %q, want %q", buf.String(), want)
	}
}

func TestDownloadDocumentToFileAtomic(t *testing.T) {
	c := stubClient(t, getFixture(t, "document_result"))
	out := filepath.Join(t.TempDir(), "out.txt")
	if err := c.DownloadDocumentToFile(context.Background(), docHandle, out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(out + ".part"); !os.IsNotExist(err) {
		t.Error("the .part temp file must be renamed away on success")
	}
	b, err := os.ReadFile(out)
	if err != nil || !strings.HasPrefix(string(b), "Hallo, Welt!") {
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
	if err == nil {
		t.Fatal("expected an error from a 503 upload")
	}
	if n := atomic.LoadInt32(&hits); n != 1 {
		t.Errorf("upload was attempted %d times; a billed upload must never be retried", n)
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
	if st.Status != deepl.DocStatusDone {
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
