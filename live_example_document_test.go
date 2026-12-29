package deepl_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	deepl "github.com/DeepL/deepl-go/v2"
)

const liveExampleDocument = "Dear members,\n\nour annual meeting takes place on 12 March. We look forward to seeing you there.\n"

// TestLiveExampleDocument imports an example document, then reads, lists and
// deletes it. The import helpers chain the same calls and are covered offline.
func TestLiveExampleDocument(t *testing.T) {
	c := liveClient(t)
	ctx := context.Background()
	name := runID + "-exampleDoc"
	imp, err := retryOnQuota(liveQuotaRetry, func() (deepl.ExampleDocumentImport, error) {
		return c.CreateExampleDocumentImport(ctx, "newsletter.txt", int64(len(liveExampleDocument)),
			&deepl.CreateExampleDocumentImportOptions{DisplayName: name})
	}, func() { deleteStaleExampleDocuments(t, c) })
	if err != nil {
		t.Fatalf("create import: %v", err)
	}
	if imp.JobID == "" || imp.UploadURL == "" {
		t.Fatalf("create import: got %+v", imp)
	}
	var docID deepl.ExampleDocumentID
	t.Cleanup(func() {
		if docID == "" {
			// The test stopped before reading the job's result; the job may still
			// create the example document, so look it up (bounded) and delete it.
			cleanupCtx, cancel := context.WithTimeout(ctx, time.Minute)
			defer cancel()
			job, err := c.WaitForExampleDocumentJob(cleanupCtx, imp.JobID)
			if err != nil {
				job, err = c.GetExampleDocumentJob(ctx, imp.JobID)
			}
			if err != nil || job.ExampleDocumentID == "" {
				return
			}
			docID = job.ExampleDocumentID
		}
		if err := c.DeleteExampleDocument(ctx, docID); err != nil && !errors.Is(err, deepl.ErrNotFound) {
			t.Errorf("cleanup: %v", err)
		}
	})

	pending, err := c.GetExampleDocumentJob(ctx, imp.JobID)
	if err != nil || pending.ID != imp.JobID || pending.Operation != "import" || pending.Status == "" {
		t.Fatalf("get job: %+v, %v", pending, err)
	}

	if err := c.UploadExampleDocumentImport(ctx, imp, strings.NewReader(liveExampleDocument), nil); err != nil {
		t.Fatalf("upload: %v", err)
	}
	waitCtx, cancelWait := context.WithTimeout(ctx, 3*time.Minute)
	defer cancelWait()
	job, err := c.WaitForExampleDocumentJob(waitCtx, pending.ID)
	if err != nil {
		t.Fatalf("wait for import: %v", err)
	}
	if !job.Done() || job.ExampleDocumentID == "" {
		t.Fatalf("import job: %+v", job)
	}
	docID = job.ExampleDocumentID

	doc, err := c.GetExampleDocument(ctx, docID)
	if err != nil || doc.ID != docID || doc.Name != name || doc.SourceLang == "" || doc.CreationTime.IsZero() {
		t.Fatalf("get: %+v, %v", doc, err)
	}

	found := false
	for page := 0; !found; page++ {
		p, err := c.ListExampleDocuments(ctx, &deepl.ListExampleDocumentsOptions{Page: page, PageSize: 100})
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		for _, d := range p.ExampleDocuments {
			found = found || d.ID == docID
		}
		if len(p.ExampleDocuments) < 100 {
			break
		}
	}
	if !found {
		t.Errorf("list: %s not found", docID)
	}

	if err := c.DeleteExampleDocument(ctx, docID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := c.GetExampleDocument(ctx, docID); !errors.Is(err, deepl.ErrNotFound) {
		t.Errorf("get after delete: got %v, want ErrNotFound", err)
	}
}
