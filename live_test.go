package deepl_test

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	deepl "github.com/DeepLcom/deepl-go"
)

// runID prefixes every resource a real-API run creates, so runs never collide.
var runID = func() string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, 6)
	for i := range b {
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		b[i] = alphabet[n.Int64()]
	}
	return "sdktest-go-" + time.Now().UTC().Format("200601021504") + "-" + string(b)
}()

// liveKey returns DEEPL_AUTH_KEY, or skips the test when it is unset, so
// `go test ./...` stays offline without a key.
func liveKey(t *testing.T) string {
	t.Helper()
	key := os.Getenv("DEEPL_AUTH_KEY")
	if key == "" {
		t.Skip("DEEPL_AUTH_KEY not set; skipping real-API test")
	}
	return key
}

// liveClient returns a client for the real API. A non-empty DEEPL_SERVER_URL
// overrides the server URL.
func liveClient(t *testing.T, opts ...deepl.Option) *deepl.Client {
	t.Helper()
	key := liveKey(t)
	if u := os.Getenv("DEEPL_SERVER_URL"); u != "" {
		opts = append([]deepl.Option{deepl.WithServerURL(u)}, opts...)
	}
	c, err := deepl.New(key, opts...)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c
}

func TestLiveTranslateText(t *testing.T) {
	out, err := liveClient(t).TranslateText(context.Background(), "Hello, world!", "", "DE", nil)
	if err != nil {
		t.Fatalf("live translation: %v", err)
	}
	if out.Text == "" || out.DetectedSourceLang == "" || out.BilledCharacters <= 0 {
		t.Fatalf("got %+v", out)
	}
}

func TestLiveUsage(t *testing.T) {
	u, err := liveClient(t).GetUsage(context.Background())
	if err != nil {
		t.Fatalf("live usage: %v", err)
	}
	if u.Character == nil {
		t.Fatalf("got %+v, want character usage", u)
	}
}

func TestLiveLanguageResources(t *testing.T) {
	ctx := context.Background()
	c := liveClient(t)
	resources, err := c.GetLanguageResources(ctx)
	if err != nil {
		t.Fatalf("live language resources: %v", err)
	}
	found := false
	for _, r := range resources {
		found = found || r.Name == deepl.LanguageResourceNameTranslateText
	}
	if !found {
		t.Fatalf("got %+v, want translate_text", resources)
	}
	langs, err := c.GetLanguagesForResource(ctx, deepl.LanguageResourceNameTranslateText,
		&deepl.GetLanguagesForResourceOptions{Include: []deepl.LanguageInclude{deepl.LanguageIncludeBeta}})
	if err != nil {
		t.Fatalf("live languages for resource: %v", err)
	}
	if len(langs) == 0 || langs[0].Code == "" || langs[0].Name == "" || langs[0].Status == "" {
		t.Fatalf("got %+v", langs)
	}
}

func TestLiveRephrase(t *testing.T) {
	out, err := liveClient(t).RephraseText(context.Background(),
		"This is a sentence that could be written more clearly.", "", nil)
	if err != nil {
		t.Fatalf("live rephrase: %v", err)
	}
	if out.Text == "" || out.DetectedSourceLanguage == "" {
		t.Fatalf("got %+v", out)
	}
}

func TestLiveCorrect(t *testing.T) {
	out, err := liveClient(t).CorrectText(context.Background(),
		"this is a example sentence to imprve", "en-US", nil)
	if err != nil {
		t.Fatalf("live correct: %v", err)
	}
	if out.Text == "" || out.DetectedSourceLanguage == "" || out.TargetLanguage == "" {
		t.Fatalf("got %+v", out)
	}
}

func TestLiveErrors(t *testing.T) {
	ctx := context.Background()
	var opts []deepl.Option
	if u := os.Getenv("DEEPL_SERVER_URL"); u != "" {
		opts = append(opts, deepl.WithServerURL(u))
	}
	liveKey(t)
	bad, err := deepl.New("00000000-0000-0000-0000-000000000000:fx", opts...)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bad.GetUsage(ctx); !errors.Is(err, deepl.ErrAuthorization) {
		t.Errorf("invalid key → %v, want ErrAuthorization", err)
	}
	_, err = liveClient(t).GetMultilingualGlossary(ctx, deepl.GlossaryID("00000000-0000-0000-0000-000000000000"))
	var de *deepl.Error
	if !errors.Is(err, deepl.ErrNotFound) || !errors.As(err, &de) || de.HTTPStatusCode != 404 || de.Message == "" {
		t.Errorf("unknown glossary → %#v, want ErrNotFound with status 404 and the API message", err)
	}
}

// createLiveGlossary creates a glossary named after the run, deletes it when
// the test ends, and waits until the API returns it.
func createLiveGlossary(t *testing.T, c *deepl.Client, label string,
	create func(name string) (deepl.MultilingualGlossaryInfo, error)) deepl.MultilingualGlossaryInfo {
	t.Helper()
	ctx := context.Background()
	g, err := create(runID + "-" + label)
	if err != nil {
		t.Fatalf("create %s: %v", label, err)
	}
	t.Cleanup(func() {
		if err := c.DeleteMultilingualGlossary(ctx, g); err != nil && !errors.Is(err, deepl.ErrNotFound) {
			t.Errorf("cleanup %s: %v", label, err)
		}
	})
	for i := 0; ; i++ {
		_, err := c.GetMultilingualGlossary(ctx, g)
		if err == nil {
			return g
		}
		if !errors.Is(err, deepl.ErrNotFound) || i == 10 {
			t.Fatalf("get %s: %v", label, err)
		}
		time.Sleep(time.Second)
	}
}

// TestLiveMultilingualGlossary runs one glossary flow: create, get, list, get
// entries, replace a dictionary, delete. The other methods send the same
// requests with other parameters and are covered offline.
func TestLiveMultilingualGlossary(t *testing.T) {
	c := liveClient(t)
	ctx := context.Background()
	enDe := func(e deepl.GlossaryEntries) deepl.MultilingualGlossaryDictionaryEntries {
		return deepl.MultilingualGlossaryDictionaryEntries{SourceLang: "en", TargetLang: "de", Entries: e}
	}

	g := createLiveGlossary(t, c, "glossary", func(name string) (deepl.MultilingualGlossaryInfo, error) {
		return c.CreateMultilingualGlossary(ctx, name,
			[]deepl.MultilingualGlossaryDictionaryEntries{enDe(deepl.GlossaryEntries{"Hello": "Guten Tag"})}, nil)
	})
	if g.CreationTime.IsZero() || len(g.Dictionaries) != 1 || g.Dictionaries[0].EntryCount != 1 {
		t.Fatalf("create: got %+v", g)
	}

	fetched, err := c.GetMultilingualGlossary(ctx, g)
	if err != nil || fetched.GlossaryID != g.GlossaryID || fetched.Name != g.Name {
		t.Fatalf("get: %+v, %v", fetched, err)
	}

	all, err := c.ListMultilingualGlossaries(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	found := false
	for _, x := range all {
		found = found || x.GlossaryID == g.GlossaryID
	}
	if !found {
		t.Errorf("list does not contain %s", g.GlossaryID)
	}

	d, err := c.GetMultilingualGlossaryDictionaryEntries(ctx, g, "en", "de")
	if err != nil || d.SourceLang != "en" || d.TargetLang != "de" || len(d.Entries) != 1 || d.Entries["Hello"] != "Guten Tag" {
		t.Fatalf("entries: %+v, %v", d, err)
	}

	info, err := c.ReplaceMultilingualGlossaryDictionary(ctx, g, enDe(deepl.GlossaryEntries{"one": "eins", "two": "zwei"}), nil)
	if err != nil || info.EntryCount != 2 {
		t.Fatalf("replace dictionary: %+v, %v", info, err)
	}

	if err := c.DeleteMultilingualGlossary(ctx, g); err != nil {
		t.Fatalf("delete: %v", err)
	}
}

// TestLiveStyleProfile runs one style profile flow: create, get, list, update,
// delete. Linking components is covered offline.
func TestLiveStyleProfile(t *testing.T) {
	c := liveClient(t)
	ctx := context.Background()
	name := runID + "-profile"
	sp, err := c.CreateStyleProfile(ctx, name, &deepl.CreateStyleProfileOptions{Description: deepl.Ptr("SDK test")})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		if err := c.DeleteStyleProfile(ctx, sp); err != nil && !errors.Is(err, deepl.ErrNotFound) {
			t.Errorf("cleanup: %v", err)
		}
	})
	if sp.StyleProfileID == "" || sp.Name != name || sp.Description == nil || *sp.Description != "SDK test" || sp.CreationTime.IsZero() {
		t.Fatalf("create: got %+v", sp)
	}

	fetched, err := c.GetStyleProfile(ctx, sp)
	if err != nil || fetched.StyleProfileID != sp.StyleProfileID || fetched.Name != name {
		t.Fatalf("get: %+v, %v", fetched, err)
	}

	all, err := c.ListStyleProfiles(ctx, &deepl.ListStyleProfilesOptions{PageSize: deepl.Ptr(100)})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	found := false
	for _, x := range all {
		found = found || x.StyleProfileID == sp.StyleProfileID
	}
	if !found {
		t.Errorf("list does not contain %s", sp.StyleProfileID)
	}

	updated, err := c.UpdateStyleProfile(ctx, deepl.StyleProfileID(sp.StyleProfileID),
		&deepl.UpdateStyleProfileOptions{Name: name + "-renamed", Description: deepl.Ptr("")})
	if err != nil || updated.Name != name+"-renamed" || updated.Description != nil {
		t.Fatalf("update: %+v, %v", updated, err)
	}

	if err := c.DeleteStyleProfile(ctx, sp); err != nil {
		t.Fatalf("delete: %v", err)
	}
}

func TestLiveSpokenTerms(t *testing.T) {
	c := liveClient(t)
	ctx := context.Background()
	name := runID + "-spoken"
	st, err := c.CreateSpokenTerms(ctx, name,
		[]deepl.SpokenTermsEntries{{Lang: "en", Entries: []string{"DeepL", " webhook "}}}, nil)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		if err := c.DeleteSpokenTerms(ctx, st); err != nil && !errors.Is(err, deepl.ErrNotFound) {
			t.Errorf("cleanup: %v", err)
		}
	})
	if st.SpokenTermsID == "" || st.Name != name || st.CreationTime.IsZero() ||
		len(st.TermLists) != 1 || st.TermLists[0] != (deepl.SpokenTermsList{Lang: "en", EntryCount: 2}) {
		t.Fatalf("create: got %+v", st)
	}

	fetched, err := c.GetSpokenTerms(ctx, deepl.SpokenTermsID(st.SpokenTermsID))
	if err != nil || fetched.SpokenTermsID != st.SpokenTermsID || fetched.Name != name {
		t.Fatalf("get: %+v, %v", fetched, err)
	}

	all, err := c.ListSpokenTerms(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	found := false
	for _, x := range all {
		found = found || x.SpokenTermsID == st.SpokenTermsID
	}
	if !found {
		t.Errorf("list does not contain %s", st.SpokenTermsID)
	}

	entries, err := c.GetSpokenTermsEntries(ctx, st, "en")
	if err != nil || entries.Lang != "en" || len(entries.Entries) != 2 {
		t.Fatalf("entries: %+v, %v", entries, err)
	}

	updated, err := c.UpdateSpokenTerms(ctx, st, &deepl.UpdateSpokenTermsOptions{
		Name:      name + "-renamed",
		TermLists: []deepl.SpokenTermsEntries{{Lang: "en", Entries: []string{"endpoint"}}},
	})
	if err != nil || updated.Name != name+"-renamed" || len(updated.TermLists) != 1 || updated.TermLists[0].EntryCount != 3 {
		t.Fatalf("update: %+v, %v", updated, err)
	}

	list, err := c.ReplaceSpokenTermsList(ctx, st, deepl.SpokenTermsEntries{Lang: "de", Entries: []string{"Schnittstelle"}}, nil)
	if err != nil || list != (deepl.SpokenTermsList{Lang: "de", EntryCount: 1}) {
		t.Fatalf("replace list: %+v, %v", list, err)
	}

	if err := c.DeleteSpokenTermsList(ctx, st, "de"); err != nil {
		t.Fatalf("delete list: %v", err)
	}
	if err := c.DeleteSpokenTerms(ctx, st); err != nil {
		t.Fatalf("delete: %v", err)
	}
}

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
	imp, err := c.CreateTranslationMemoryImport(ctx, "example.tmx", int64(len(liveTMX)),
		&deepl.CreateTranslationMemoryImportOptions{DisplayName: name})
	if err != nil {
		t.Fatalf("create import: %v", err)
	}
	if imp.JobID == "" || imp.UploadURL == "" {
		t.Fatalf("create import: got %+v", imp)
	}
	var tmID string
	t.Cleanup(func() {
		if tmID == "" {
			// The test stopped before reading the job's result; the job may still
			// create the translation memory, so look it up (bounded) and delete it.
			job, err := c.WaitUntilTranslationMemoryJobDone(ctx, deepl.TranslationMemoryJobID(imp.JobID),
				&deepl.WaitOptions{Timeout: deepl.Ptr(time.Minute)})
			if err != nil {
				job, err = c.GetTranslationMemoryJob(ctx, deepl.TranslationMemoryJobID(imp.JobID))
			}
			if err != nil || job.Result == nil || job.Result.TranslationMemoryID == nil {
				return
			}
			tmID = *job.Result.TranslationMemoryID
		}
		if err := c.DeleteTranslationMemory(ctx, deepl.TranslationMemoryID(tmID)); err != nil && !errors.Is(err, deepl.ErrNotFound) {
			t.Errorf("cleanup: %v", err)
		}
	})

	pending, err := c.GetTranslationMemoryJob(ctx, deepl.TranslationMemoryJobID(imp.JobID))
	if err != nil || pending.JobID != imp.JobID || pending.Operation != "import" || pending.Status == nil {
		t.Fatalf("get job: %+v, %v", pending, err)
	}

	if err := c.UploadTranslationMemoryFile(ctx, imp, []byte(liveTMX), nil); err != nil {
		t.Fatalf("upload: %v", err)
	}
	wait := &deepl.WaitOptions{Timeout: deepl.Ptr(3 * time.Minute)}
	job, err := c.WaitUntilTranslationMemoryJobDone(ctx, pending, wait)
	if err != nil {
		t.Fatalf("wait for import: %v", err)
	}
	if !job.Done() || job.Result == nil || job.Result.TranslationMemoryID == nil {
		t.Fatalf("import job: %+v", job)
	}
	tmID = *job.Result.TranslationMemoryID

	tm, err := c.GetTranslationMemory(ctx, deepl.TranslationMemoryID(tmID))
	if err != nil || tm.TranslationMemoryID != tmID || tm.Name != name || tm.SourceLanguage == "" {
		t.Fatalf("get: %+v, %v", tm, err)
	}

	found := false
	for page := 0; !found && page < 20; page++ {
		tms, err := c.ListTranslationMemories(ctx, &deepl.ListTranslationMemoriesOptions{Page: deepl.Ptr(page), PageSize: deepl.Ptr(100)})
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		if len(tms) == 0 {
			break
		}
		for _, x := range tms {
			found = found || x.TranslationMemoryID == tmID
		}
	}
	if !found {
		t.Errorf("list does not contain %s", tmID)
	}

	segs, err := c.ListTranslationMemorySegments(ctx, tm, &deepl.TranslationMemorySegmentsOptions{PageSize: deepl.Ptr(10)})
	if err != nil || len(segs.Segments) == 0 || segs.Segments[0].SourceSegmentID == "" {
		t.Fatalf("segments: %+v, %v", segs, err)
	}

	exp, err := c.CreateTranslationMemoryExport(ctx, tm)
	if err != nil || exp.JobID == "" {
		t.Fatalf("create export: %+v, %v", exp, err)
	}
	exportJob, err := c.WaitUntilTranslationMemoryJobDone(ctx, deepl.TranslationMemoryJobID(exp.JobID), wait)
	if err != nil || !exportJob.Done() || exportJob.Operation != "export" || exportJob.Result.DownloadURL == nil {
		t.Fatalf("export job: %+v, %v", exportJob, err)
	}
	out := filepath.Join(t.TempDir(), "export.tmx")
	if err := c.DownloadTranslationMemoryExport(ctx, exportJob, out); err != nil {
		t.Fatalf("download: %v", err)
	}
	if b, err := os.ReadFile(out); err != nil || !strings.Contains(string(b), "<tmx") {
		t.Fatalf("exported file: %q, %v", b, err)
	}

	if err := c.DeleteTranslationMemory(ctx, tm); err != nil {
		t.Fatalf("delete: %v", err)
	}
}

// TestLiveDocumentRoundTrip calls each document operation once in one flow;
// TranslateDocument chains the same calls and is covered offline.
func TestLiveDocumentRoundTrip(t *testing.T) {
	c := liveClient(t)
	ctx := context.Background()
	dir := t.TempDir()
	in := filepath.Join(dir, "in.txt")
	if err := os.WriteFile(in, []byte("Hello, world! This is a small document."), 0o644); err != nil {
		t.Fatal(err)
	}
	handle, err := c.TranslateDocumentUpload(ctx, in, "EN", "DE", nil)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if _, err := c.TranslateDocumentGetStatus(ctx, handle); err != nil {
		t.Fatalf("get status: %v", err)
	}
	status, err := c.TranslateDocumentWaitUntilDone(ctx, handle, &deepl.WaitOptions{Timeout: deepl.Ptr(5 * time.Minute)})
	if err != nil {
		t.Fatalf("wait: %v", err)
	}
	if !status.Done() || status.DocumentID == "" {
		t.Fatalf("status = %+v, want done with an id", status)
	}
	out := filepath.Join(dir, "out.txt")
	if err := c.TranslateDocumentDownload(ctx, handle, out); err != nil {
		t.Fatalf("download: %v", err)
	}
	if b, err := os.ReadFile(out); err != nil || len(b) == 0 {
		t.Fatalf("translated document empty: %v", err)
	}
}

// TestLiveProxy sends one real request through a local forward proxy and checks
// the CONNECT target.
func TestLiveProxy(t *testing.T) {
	liveKey(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	var mu sync.Mutex
	var targets []string
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = conn.Close() }()
				req, err := http.ReadRequest(bufio.NewReader(conn))
				if err != nil || req.Method != http.MethodConnect {
					return
				}
				mu.Lock()
				targets = append(targets, req.Host)
				mu.Unlock()
				upstream, err := net.Dial("tcp", req.Host)
				if err != nil {
					_, _ = io.WriteString(conn, "HTTP/1.1 502 Bad Gateway\r\n\r\n")
					return
				}
				defer func() { _ = upstream.Close() }()
				_, _ = io.WriteString(conn, "HTTP/1.1 200 Connection established\r\n\r\n")
				go func() { _, _ = io.Copy(upstream, conn) }()
				_, _ = io.Copy(conn, upstream)
			}()
		}
	}()

	c := liveClient(t, deepl.WithProxy("http://"+ln.Addr().String()))
	if _, err := c.GetUsage(context.Background()); err != nil {
		t.Fatalf("usage through proxy: %v", err)
	}
	want := "api-free.deepl.com:443"
	if u := os.Getenv("DEEPL_SERVER_URL"); u != "" {
		want = hostPort(t, u)
	} else if !deepl.IsFreeAccountAuthKey(os.Getenv("DEEPL_AUTH_KEY")) {
		want = "api.deepl.com:443"
	}
	mu.Lock()
	defer mu.Unlock()
	if len(targets) == 0 || targets[0] != want {
		t.Errorf("CONNECT targets = %v, want %s", targets, want)
	}
}

func hostPort(t *testing.T, rawURL string) string {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if req.URL.Port() != "" {
		return req.URL.Host
	}
	return fmt.Sprintf("%s:443", req.URL.Hostname())
}

// liveAdminClient returns an admin client for the real API from DEEPL_ADMIN_KEY,
// or skips the test when it is unset. A non-empty DEEPL_SERVER_URL overrides
// the server URL.
func liveAdminClient(t *testing.T) *deepl.AdminClient {
	t.Helper()
	key := os.Getenv("DEEPL_ADMIN_KEY")
	if key == "" {
		t.Skip("DEEPL_ADMIN_KEY not set; skipping real-API admin test")
	}
	var opts []deepl.Option
	if u := os.Getenv("DEEPL_SERVER_URL"); u != "" {
		opts = append(opts, deepl.WithServerURL(u))
	}
	a, err := deepl.NewAdminClient(key, opts...)
	if err != nil {
		t.Fatalf("NewAdminClient: %v", err)
	}
	return a
}

// liveReportRange is the last week, as UTC days.
func liveReportRange() (time.Time, time.Time) {
	end := time.Now().UTC()
	return end.AddDate(0, 0, -7), end
}

func TestLiveAdminDeveloperKey(t *testing.T) {
	a := liveAdminClient(t)
	ctx := context.Background()
	key, err := a.CreateDeveloperKey(ctx, &deepl.CreateDeveloperKeyOptions{Label: runID + "-devkey"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	// Deactivation is the only way to remove a key; it is permanent.
	deactivated := false
	t.Cleanup(func() {
		if deactivated {
			return
		}
		if _, err := a.DeactivateDeveloperKey(ctx, key, nil); err != nil && !errors.Is(err, deepl.ErrNotFound) {
			t.Errorf("cleanup: %v", err)
		}
	})
	if key.KeyID == "" || key.IsDeactivated || key.Label == nil || *key.Label != runID+"-devkey" {
		t.Fatalf("create: got %+v", key)
	}

	// A new key can be briefly invisible in the list.
	found := false
	for attempt := 0; attempt < 5 && !found; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Second)
		}
		keys, err := a.ListDeveloperKeys(ctx)
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		for _, k := range keys {
			found = found || k.KeyID == key.KeyID
		}
	}
	if !found {
		t.Errorf("list does not contain %s", key.KeyID)
	}

	renamed, err := a.RenameDeveloperKey(ctx, key, runID+"-devkey-renamed", nil)
	if err != nil || renamed.Label == nil || *renamed.Label != runID+"-devkey-renamed" {
		t.Fatalf("rename: %+v, %v", renamed, err)
	}

	limited, err := a.SetDeveloperKeyUsageLimits(ctx, deepl.DeveloperKeyID(key.KeyID), deepl.DeveloperKeyUsageLimitsUpdate{
		Characters: deepl.Limit(5000), SpeechToTextMilliseconds: deepl.Unlimited(),
	}, nil)
	if err != nil || limited.UsageLimits == nil || limited.UsageLimits.Characters == nil ||
		*limited.UsageLimits.Characters != 5000 || limited.UsageLimits.SpeechToTextMilliseconds != nil {
		t.Fatalf("set limits: %+v, %v", limited, err)
	}

	gone, err := a.DeactivateDeveloperKey(ctx, key, nil)
	if err != nil || !gone.IsDeactivated {
		t.Fatalf("deactivate: %+v, %v", gone, err)
	}
	deactivated = true
}

func TestLiveAdminUsageAnalytics(t *testing.T) {
	start, end := liveReportRange()
	report, err := liveAdminClient(t).GetUsageAnalytics(context.Background(), start, end,
		&deepl.GetUsageAnalyticsOptions{GroupBy: deepl.AdminUsageGroupByKeyAndDay})
	if err != nil {
		t.Fatalf("usage analytics: %v", err)
	}
	if report.TotalUsage == nil || report.StartDate == nil || report.EndDate == nil || report.GroupBy == nil {
		t.Fatalf("got %+v", report)
	}
}

func TestLiveAdminCustomTagUsageAnalytics(t *testing.T) {
	start, end := liveReportRange()
	report, err := liveAdminClient(t).GetCustomTagUsageAnalytics(context.Background(), start, end,
		&deepl.GetCustomTagUsageAnalyticsOptions{AggregateBy: deepl.CustomTagUsageAggregateByDay})
	if err != nil {
		t.Fatalf("custom tag analytics: %v", err)
	}
	if report.StartDate == nil || report.EndDate == nil || report.AggregateBy == nil || *report.AggregateBy != deepl.CustomTagUsageAggregateByDay {
		t.Fatalf("got %+v", report)
	}
}

func TestLiveAdminLanguagePairUsageAnalytics(t *testing.T) {
	start, end := liveReportRange()
	report, err := liveAdminClient(t).GetLanguagePairUsageAnalytics(context.Background(), start, end,
		&deepl.GetLanguagePairUsageAnalyticsOptions{GroupBy: deepl.LanguagePairUsageGroupByKey, AggregateBy: deepl.CustomTagUsageAggregateByDay})
	if err != nil {
		t.Fatalf("language pair analytics: %v", err)
	}
	if report.StartDate == nil || report.EndDate == nil {
		t.Fatalf("got %+v", report)
	}
}
