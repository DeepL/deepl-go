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
	"sync"
	"testing"
	"time"

	deepl "github.com/DeepL/deepl-go/v2"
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
func liveClient(t *testing.T, opts ...deepl.ClientOption) *deepl.Client {
	t.Helper()
	key := liveKey(t)
	if u := os.Getenv("DEEPL_SERVER_URL"); u != "" {
		opts = append([]deepl.ClientOption{deepl.WithServerURL(u)}, opts...)
	}
	c, err := deepl.New(key, opts...)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c
}

func TestLiveErrors(t *testing.T) {
	ctx := context.Background()
	var opts []deepl.ClientOption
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
	if !errors.Is(err, deepl.ErrNotFound) || !errors.As(err, &de) || de.StatusCode != 404 || de.Message == "" {
		t.Errorf("unknown glossary → %#v, want ErrNotFound with status 404 and the API message", err)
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
