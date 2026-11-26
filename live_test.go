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
	_, err = liveClient(t).GetGlossary(ctx, "00000000-0000-0000-0000-000000000000")
	var de *deepl.Error
	if !errors.Is(err, deepl.ErrNotFound) || !errors.As(err, &de) || de.HTTPStatusCode != 404 || de.Message == "" {
		t.Errorf("unknown glossary → %#v, want ErrNotFound with status 404 and the API message", err)
	}
}

func TestLiveGlossaryCRUD(t *testing.T) {
	c := liveClient(t)
	ctx := context.Background()

	created, err := c.CreateGlossary(ctx, runID+"-glossary", []deepl.GlossaryDictionary{{
		SourceLang:    "en",
		TargetLang:    "de",
		Entries:       "Hello\tGuten Tag",
		EntriesFormat: deepl.EntriesFormatTSV,
	}})
	if err != nil {
		t.Fatalf("live glossary create: %v", err)
	}
	defer func() {
		if err := c.DeleteGlossary(ctx, created.GlossaryID); err != nil && !errors.Is(err, deepl.ErrNotFound) {
			t.Errorf("live glossary cleanup: %v", err)
		}
	}()

	fetched, err := c.GetGlossary(ctx, created.GlossaryID)
	if err != nil {
		t.Fatalf("live glossary get: %v", err)
	}
	if fetched.GlossaryID != created.GlossaryID {
		t.Errorf("get returned %s, want %s", fetched.GlossaryID, created.GlossaryID)
	}
}

func TestLiveDocumentRoundTrip(t *testing.T) {
	c := liveClient(t)
	ctx := context.Background()
	dir := t.TempDir()
	in := filepath.Join(dir, "in.txt")
	if err := os.WriteFile(in, []byte("Hello, world! This is a small document."), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("TranslateDocument", func(t *testing.T) {
		out := filepath.Join(dir, "out.txt")
		status, err := c.TranslateDocument(ctx, in, out, "", "DE", nil)
		if err != nil {
			t.Fatalf("live document round trip: %v", err)
		}
		if !status.Done() || status.DocumentID == "" {
			t.Fatalf("status = %+v, want done with an id", status)
		}
		if b, err := os.ReadFile(out); err != nil || len(b) == 0 {
			t.Fatalf("translated document empty: %v", err)
		}
	})

	t.Run("Steps", func(t *testing.T) {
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
		if !status.Done() || status.BilledCharacters == nil {
			t.Fatalf("status = %+v, want done with billed characters", status)
		}
		out := filepath.Join(dir, "out-steps.txt")
		if err := c.TranslateDocumentDownload(ctx, handle, out); err != nil {
			t.Fatalf("download: %v", err)
		}
		if b, err := os.ReadFile(out); err != nil || len(b) == 0 {
			t.Fatalf("translated document empty: %v", err)
		}
	})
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
