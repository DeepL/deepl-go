package deepl_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	deepl "github.com/DeepL/deepl-go/v2"
)

// TestLiveDocumentRoundTrip calls each document operation once in one flow;
// TranslateDocument and TranslateDocumentFile chain the same calls and are
// covered offline.
func TestLiveDocumentRoundTrip(t *testing.T) {
	c := liveClient(t)
	ctx := context.Background()
	dir := t.TempDir()
	in := filepath.Join(dir, "in.txt")
	if err := os.WriteFile(in, []byte("Hello, world! This is a small document."), 0o644); err != nil {
		t.Fatal(err)
	}
	handle, err := c.UploadDocumentFile(ctx, in, "DE", &deepl.TranslateDocumentOptions{SourceLang: "EN"})
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if _, err := c.GetDocumentStatus(ctx, handle); err != nil {
		t.Fatalf("get status: %v", err)
	}
	waitCtx, cancelWait := context.WithTimeout(ctx, 5*time.Minute)
	defer cancelWait()
	status, err := c.WaitForDocument(waitCtx, handle)
	if err != nil {
		t.Fatalf("wait: %v", err)
	}
	if !status.Done() || status.ID == "" {
		t.Fatalf("status = %+v, want done with an id", status)
	}
	out := filepath.Join(dir, "out.txt")
	if err := c.DownloadDocumentFile(ctx, handle, out); err != nil {
		t.Fatalf("download: %v", err)
	}
	if b, err := os.ReadFile(out); err != nil || len(b) == 0 {
		t.Fatalf("translated document empty: %v", err)
	}
}
