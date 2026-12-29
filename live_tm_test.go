package deepl_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	deepl "github.com/DeepL/deepl-go/v2"
)

const liveTMX = `<?xml version="1.0" encoding="UTF-8"?>

<tmx version="1.4"><header creationtool="deepl-go-tests" creationtoolversion="1" segtype="sentence" o-tmf="plain" adminlang="en" srclang="en" datatype="plaintext"/><body><tu><tuv xml:lang="en"><seg>Segment number 1</seg></tuv><tuv xml:lang="de"><seg>Segment Nummer 1</seg></tuv></tu></body></tmx>
`

// TestLiveTranslationMemory imports a translation memory, then reads, lists,
// exports and deletes it. The file helpers chain the same calls and are
// covered offline; a download URL works only once, so one export is used.
func TestLiveTranslationMemory(t *testing.T) {
	c := liveClient(t)
	ctx := context.Background()
	name := runID + "-tm"
	imp, err := retryOnQuota(liveQuotaRetry, func() (deepl.TranslationMemoryImport, error) {
		return c.CreateTranslationMemoryImport(ctx, "example.tmx", int64(len(liveTMX)),
			&deepl.CreateTranslationMemoryImportOptions{DisplayName: name})
	}, func() { deleteStaleTranslationMemories(t, c) })
	if err != nil {
		t.Fatalf("create import: %v", err)
	}
	if imp.JobID == "" || imp.UploadURL == "" {
		t.Fatalf("create import: got %+v", imp)
	}
	var tmID deepl.TranslationMemoryID
	t.Cleanup(func() {
		if tmID == "" {
			// The test stopped before reading the job's result; the job may still
			// create the translation memory, so look it up (bounded) and delete it.
			cleanupCtx, cancel := context.WithTimeout(ctx, time.Minute)
			defer cancel()
			job, err := c.WaitForTranslationMemoryJob(cleanupCtx, imp.JobID)
			if err != nil {
				job, err = c.GetTranslationMemoryJob(ctx, imp.JobID)
			}
			if err != nil || job.TranslationMemoryID == "" {
				return
			}
			tmID = job.TranslationMemoryID
		}
		if err := c.DeleteTranslationMemory(ctx, tmID); err != nil && !errors.Is(err, deepl.ErrNotFound) {
			t.Errorf("cleanup: %v", err)
		}
	})

	pending, err := c.GetTranslationMemoryJob(ctx, imp.JobID)
	if err != nil || pending.ID != imp.JobID || pending.Operation != "import" || pending.Status == "" {
		t.Fatalf("get job: %+v, %v", pending, err)
	}

	if err := c.UploadTranslationMemoryImport(ctx, imp, strings.NewReader(liveTMX), nil); err != nil {
		t.Fatalf("upload: %v", err)
	}
	waitCtx, cancelWait := context.WithTimeout(ctx, 3*time.Minute)
	defer cancelWait()
	job, err := c.WaitForTranslationMemoryJob(waitCtx, pending.ID)
	if err != nil {
		t.Fatalf("wait for import: %v", err)
	}
	if !job.Done() || job.TranslationMemoryID == "" {
		t.Fatalf("import job: %+v", job)
	}
	tmID = job.TranslationMemoryID

	tm, err := c.GetTranslationMemory(ctx, tmID)
	if err != nil || tm.ID != tmID || tm.Name != name || tm.SourceLang == "" {
		t.Fatalf("get: %+v, %v", tm, err)
	}

	found := false
	for page := 0; !found && page < 20; page++ {
		list, err := c.ListTranslationMemories(ctx, &deepl.ListTranslationMemoriesOptions{Page: page, PageSize: 100})
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		if len(list.TranslationMemories) == 0 {
			break
		}
		for _, x := range list.TranslationMemories {
			found = found || x.ID == tmID
		}
	}
	if !found {
		t.Errorf("list does not contain %s", tmID)
	}

	segs, err := c.ListTranslationMemorySegments(ctx, tm.ID, &deepl.ListTranslationMemorySegmentsOptions{PageSize: 10})
	if err != nil || len(segs.Segments) == 0 || segs.Segments[0].SourceSegmentID == "" {
		t.Fatalf("segments: %+v, %v", segs, err)
	}

	exp, err := c.CreateTranslationMemoryExport(ctx, tm.ID, nil)
	if err != nil || exp.JobID == "" {
		t.Fatalf("create export: %+v, %v", exp, err)
	}
	exportJob, err := c.WaitForTranslationMemoryJob(waitCtx, exp.JobID)
	if err != nil || !exportJob.Done() || exportJob.Operation != "export" || exportJob.DownloadURL == "" {
		t.Fatalf("export job: %+v, %v", exportJob, err)
	}
	out := filepath.Join(t.TempDir(), "export.tmx")
	if err := c.DownloadTranslationMemoryExportFile(ctx, exportJob, out); err != nil {
		t.Fatalf("download: %v", err)
	}
	if b, err := os.ReadFile(out); err != nil || !strings.Contains(string(b), "<tmx") {
		t.Fatalf("exported file: %q, %v", b, err)
	}

	if err := c.DeleteTranslationMemory(ctx, tm.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
}
