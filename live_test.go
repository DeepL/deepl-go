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

func TestLiveRephrase(t *testing.T) {
	out, err := liveClient(t).RephraseText(context.Background(),
		[]string{"This is a sentence that could be written more clearly."})
	if err != nil {
		t.Fatalf("live rephrase: %v", err)
	}
	if len(out) != 1 || out[0].Text == "" {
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

// TestLiveMultilingualGlossary calls each multilingual glossary operation once.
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
	csv := createLiveGlossary(t, c, "glossary-csv", func(name string) (deepl.MultilingualGlossaryInfo, error) {
		return c.CreateMultilingualGlossaryFromCSV(ctx, name, "en", "fr", "Hello,Bonjour", nil)
	})
	if len(csv.Dictionaries) != 1 || csv.Dictionaries[0].EntryCount != 1 {
		t.Fatalf("create from CSV: got %+v", csv)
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

	if g, err = c.UpdateMultilingualGlossaryName(ctx, g, runID+"-glossary-renamed", nil); err != nil || g.Name != runID+"-glossary-renamed" {
		t.Fatalf("update name: %+v, %v", g, err)
	}
	if g, err = c.UpdateMultilingualGlossaryDictionary(ctx, g, enDe(deepl.GlossaryEntries{"Bye": "Tschüss"}), nil); err != nil {
		t.Fatalf("update dictionary: %v", err)
	}
	if g, err = c.UpdateMultilingualGlossaryDictionaryFromCSV(ctx, g, "en", "de", "cat,Katze", nil); err != nil {
		t.Fatalf("update dictionary from CSV: %v", err)
	}
	g, err = c.UpdateMultilingualGlossary(ctx, g, &deepl.UpdateMultilingualGlossaryOptions{
		Name: runID + "-glossary-updated",
		Dictionaries: []deepl.MultilingualGlossaryDictionaryEntries{
			{SourceLang: "de", TargetLang: "en", Entries: deepl.GlossaryEntries{"Hallo": "Hello"}},
		},
	})
	if err != nil || g.Name != runID+"-glossary-updated" || len(g.Dictionaries) != 2 {
		t.Fatalf("update: %+v, %v", g, err)
	}

	d, err := c.GetMultilingualGlossaryDictionaryEntries(ctx, g, "en", "de")
	want := deepl.GlossaryEntries{"Hello": "Guten Tag", "Bye": "Tschüss", "cat": "Katze"}
	if err != nil || d.SourceLang != "en" || d.TargetLang != "de" || len(d.Entries) != len(want) {
		t.Fatalf("entries: %+v, %v; want %v", d, err, want)
	}
	for k, v := range want {
		if d.Entries[k] != v {
			t.Errorf("entries[%q] = %q, want %q", k, d.Entries[k], v)
		}
	}

	info, err := c.ReplaceMultilingualGlossaryDictionary(ctx, g, enDe(deepl.GlossaryEntries{"one": "eins"}), nil)
	if err != nil || info.EntryCount != 1 {
		t.Fatalf("replace dictionary: %+v, %v", info, err)
	}
	info, err = c.ReplaceMultilingualGlossaryDictionaryFromCSV(ctx, g, "en", "de", "one,eins\ntwo,zwei", nil)
	if err != nil || info.EntryCount != 2 {
		t.Fatalf("replace dictionary from CSV: %+v, %v", info, err)
	}

	if err := c.DeleteMultilingualGlossaryDictionary(ctx, g, "de", "en"); err != nil {
		t.Fatalf("delete dictionary: %v", err)
	}
	if g, err = c.GetMultilingualGlossary(ctx, g); err != nil || len(g.Dictionaries) != 1 {
		t.Fatalf("get after dictionary delete: %+v, %v", g, err)
	}
	if err := c.DeleteMultilingualGlossary(ctx, g); err != nil {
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
