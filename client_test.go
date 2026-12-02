package deepl_test

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	deepl "github.com/DeepL/deepl-go/v2"
)

func TestNewArgumentErrors(t *testing.T) {
	cases := map[string]struct {
		key  string
		opts []deepl.ClientOption
	}{
		"empty key":            {"", nil},
		"blank key":            {" \t\n", nil},
		"relative server URL":  {"k", []deepl.ClientOption{deepl.WithServerURL("/v2")}},
		"server URL no host":   {"k", []deepl.ClientOption{deepl.WithServerURL("https://")}},
		"server URL ftp":       {"k", []deepl.ClientOption{deepl.WithServerURL("ftp://example.com")}},
		"server URL query":     {"k", []deepl.ClientOption{deepl.WithServerURL("https://example.com/v2?x=1")}},
		"server URL fragment":  {"k", []deepl.ClientOption{deepl.WithServerURL("https://example.com/#x")}},
		"server URL userinfo":  {"k", []deepl.ClientOption{deepl.WithServerURL("https://user:pw@example.com")}},
		"server URL malformed": {"k", []deepl.ClientOption{deepl.WithServerURL("http://[::1")}},
		"proxy no scheme":      {"k", []deepl.ClientOption{deepl.WithProxy("proxy.local:3128")}},
		"proxy malformed":      {"k", []deepl.ClientOption{deepl.WithProxy("http://[::1")}},
		"negative retries":     {"k", []deepl.ClientOption{deepl.WithMaxRetries(-1)}},
		"zero timeout":         {"k", []deepl.ClientOption{deepl.WithRequestTimeout(0)}},
		"nil HTTP client":      {"k", []deepl.ClientOption{deepl.WithHTTPClient(nil)}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := deepl.New(tc.key, tc.opts...)
			var ae *deepl.ArgumentError
			if !errors.As(err, &ae) {
				t.Fatalf("got %v, want *ArgumentError", err)
			}
		})
	}
}

func TestNewAcceptsAnyAbsoluteServerURL(t *testing.T) {
	for _, u := range []string{"http://api.example.com", "https://api.example.com:8443/prefix", "http://10.0.0.1"} {
		if _, err := deepl.New("k", deepl.WithServerURL(u)); err != nil {
			t.Errorf("WithServerURL(%q): %v", u, err)
		}
	}
}

func TestIsFreeAccountAuthKey(t *testing.T) {
	cases := map[string]bool{"abc:fx": true, "abc:fx \n": true, "abc": false, "fx": false, "": false}
	for key, want := range cases {
		if got := deepl.IsFreeAccountAuthKey(key); got != want {
			t.Errorf("IsFreeAccountAuthKey(%q) = %v, want %v", key, got, want)
		}
	}
}

func TestServerURLPathPrefixAndTrailingSlash(t *testing.T) {
	s := newStub(t, ok(`{"character_count":1,"character_limit":2}`))
	for _, suffix := range []string{"/prefix", "/prefix/"} {
		c, err := deepl.New(testAuthKey, deepl.WithServerURL(s.server.URL+suffix))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.GetUsage(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.requests {
		if r.Path != "/prefix/v2/usage" {
			t.Errorf("path = %q, want /prefix/v2/usage", r.Path)
		}
	}
}

func TestAuthorizationHeaderTrimsKey(t *testing.T) {
	s := newStub(t, ok(`{"character_count":1,"character_limit":2}`))
	c, err := deepl.New("  my-key:fx\n", deepl.WithServerURL(s.server.URL))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetUsage(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := s.only().Header.Get("Authorization"); got != "DeepL-Auth-Key my-key:fx" {
		t.Errorf("Authorization = %q", got)
	}
}

func TestDefaultHeaders(t *testing.T) {
	s := newStub(t, ok(translateOK))
	if _, err := s.client(deepl.WithAppInfo("my-app", "1.2.0")).TranslateText(context.Background(), "Hi", "DE", nil); err != nil {
		t.Fatal(err)
	}
	h := s.only().Header
	if got := h.Get("Authorization"); got != "DeepL-Auth-Key "+testAuthKey {
		t.Errorf("Authorization = %q", got)
	}
	if ua := h.Get("User-Agent"); !strings.HasPrefix(ua, "deepl-go/"+deepl.Version+" (") || !strings.HasSuffix(ua, " my-app/1.2.0") {
		t.Errorf("User-Agent = %q", ua)
	}
}

func TestCallerHeaders(t *testing.T) {
	s := newStub(t, ok(translateOK))
	c := s.client(deepl.WithHeaders(map[string]string{
		"X-Trace":        "1",
		"authorization":  "Custom auth",
		"User-Agent":     "my-agent",
		"content-type":   "text/plain",
		"Content-Length": "1",
	}))
	if _, err := c.TranslateText(context.Background(), "Hi", "DE", nil); err != nil {
		t.Fatal(err)
	}
	r := s.only()
	want := map[string]string{
		"X-Trace":       "1",
		"Authorization": "Custom auth",
		"User-Agent":    "my-agent",
		"Content-Type":  "application/json",
	}
	for k, v := range want {
		if got := r.Header.Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	assertRequest(t, r, "POST", "/v2/translate", "", `{"text":["Hi"],"target_lang":"DE","show_billed_characters":true}`)
}

func TestPathAndQueryEncoding(t *testing.T) {
	s := newStub(t)
	if err := s.client().DeleteGlossaryDictionary(context.Background(), deepl.GlossaryID("a/b c?"), deepl.LanguagePair{SourceLang: "en us", TargetLang: "de+x"}); err != nil {
		t.Fatal(err)
	}
	r := s.only()
	if r.Path != "/v3/glossaries/a%2Fb%20c%3F/dictionaries" {
		t.Errorf("path = %q", r.Path)
	}
	if r.RawQuery != "source_lang=en%20us&target_lang=de%2Bx" {
		t.Errorf("query = %q, want a space as %%20", r.RawQuery)
	}
}

// TestProxyConnectErrorNotRetried checks that a proxy's error answer to CONNECT
// is a connection error that is not retried.
func TestProxyConnectErrorNotRetried(t *testing.T) {
	var connects atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodConnect {
			connects.Add(1)
		}
		w.WriteHeader(http.StatusProxyAuthRequired)
	}))
	defer proxy.Close()

	c, err := deepl.New(testAuthKey, deepl.WithServerURL("https://api.example.invalid"), deepl.WithProxy(proxy.URL))
	if err != nil {
		t.Fatal(err)
	}
	c.DisableRetrySleepForTest()
	_, err = c.GetUsage(context.Background())
	var de *deepl.Error
	if !errors.Is(err, deepl.ErrConnection) || !errors.As(err, &de) || de.ShouldRetry {
		t.Fatalf("got %#v, want ErrConnection with ShouldRetry false", err)
	}
	if n := connects.Load(); n != 1 {
		t.Errorf("CONNECT attempts = %d, want 1", n)
	}
}

func TestTLSErrorNotRetried(t *testing.T) {
	var conns atomic.Int32
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	server.Config.ConnState = func(_ net.Conn, st http.ConnState) {
		if st == http.StateNew {
			conns.Add(1)
		}
	}
	server.Config.ErrorLog = discardLogger()
	server.StartTLS()
	defer server.Close()

	_, err := clientFor(t, server).GetUsage(context.Background())
	var de *deepl.Error
	if !errors.Is(err, deepl.ErrConnection) || !errors.As(err, &de) || de.ShouldRetry {
		t.Fatalf("got %#v, want ErrConnection with ShouldRetry false", err)
	}
	if n := conns.Load(); n != 1 {
		t.Errorf("connections = %d, want 1 (TLS errors are not retried)", n)
	}
}

func TestInsecureSkipVerify(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"character_count":1,"character_limit":2}`)
	}))
	defer server.Close()
	if _, err := clientFor(t, server, deepl.WithInsecureSkipVerify(true)).GetUsage(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestWithHTTPClientIsUsed(t *testing.T) {
	s := newStub(t, ok(`{"character_count":1,"character_limit":2}`))
	var used atomic.Bool
	hc := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		used.Store(true)
		return http.DefaultTransport.RoundTrip(r)
	})}
	if _, err := s.client(deepl.WithHTTPClient(hc)).GetUsage(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !used.Load() {
		t.Error("the caller's HTTP client was not used")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestContextCancellationIsNotWrapped(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		cancel()
		time.Sleep(50 * time.Millisecond)
	}))
	defer server.Close()
	_, err := clientFor(t, server, deepl.WithMaxRetries(0)).GetUsage(ctx)
	if err != context.Canceled { //nolint:errorlint // the error must be ctx.Err() itself
		t.Fatalf("got %#v, want context.Canceled unwrapped", err)
	}
}

// tlsServer starts a TLS server with cfg applied and counts connections.
func tlsServer(t *testing.T, cfg func(*tls.Config)) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var conns atomic.Int32
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	server.Config.ConnState = func(_ net.Conn, st http.ConnState) {
		if st == http.StateNew {
			conns.Add(1)
		}
	}
	server.Config.ErrorLog = discardLogger()
	server.TLS = &tls.Config{}
	cfg(server.TLS)
	server.StartTLS()
	t.Cleanup(server.Close)
	return server, &conns
}

func assertTLSErrorNotRetried(t *testing.T, err error, conns int32) {
	t.Helper()
	var de *deepl.Error
	if !errors.Is(err, deepl.ErrConnection) || !errors.As(err, &de) || de.ShouldRetry {
		t.Fatalf("got %#v, want ErrConnection with ShouldRetry false", err)
	}
	if conns != 1 {
		t.Errorf("connections = %d, want 1 (TLS errors are not retried)", conns)
	}
}

func TestTLSHandshakeFailuresNotRetried(t *testing.T) {
	t.Run("server alert: protocol version", func(t *testing.T) {
		server, conns := tlsServer(t, func(c *tls.Config) { c.MaxVersion = tls.VersionTLS11 })
		_, err := clientFor(t, server, deepl.WithInsecureSkipVerify(true)).GetUsage(context.Background())
		assertTLSErrorNotRetried(t, err, conns.Load())
	})
	t.Run("client rejects server version", func(t *testing.T) {
		server, conns := tlsServer(t, func(c *tls.Config) { c.MinVersion = tls.VersionTLS13 })
		hc := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{
			MaxVersion: tls.VersionTLS12, InsecureSkipVerify: true, //nolint:gosec // test server
		}}}
		_, err := clientFor(t, server, deepl.WithHTTPClient(hc)).GetUsage(context.Background())
		assertTLSErrorNotRetried(t, err, conns.Load())
	})
	t.Run("https to a plain HTTP server", func(t *testing.T) {
		var conns atomic.Int32
		server := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		server.Config.ConnState = func(_ net.Conn, st http.ConnState) {
			if st == http.StateNew {
				conns.Add(1)
			}
		}
		server.Config.ErrorLog = discardLogger()
		server.Start()
		defer server.Close()
		c, err := deepl.New(testAuthKey, deepl.WithServerURL(strings.Replace(server.URL, "http://", "https://", 1)))
		if err != nil {
			t.Fatal(err)
		}
		c.DisableRetrySleepForTest()
		_, err = c.GetUsage(context.Background())
		assertTLSErrorNotRetried(t, err, conns.Load())
	})
}

// TestTLSHandshakeTimeoutRetried: a handshake that hangs until the handshake
// timeout counts as a connect timeout (B4).
func TestTLSHandshakeTimeoutRetried(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	var accepts atomic.Int32
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			accepts.Add(1)
			defer func() { _ = conn.Close() }() // hold the connection open, never answer
		}
	}()
	hc := &http.Client{Transport: &http.Transport{TLSHandshakeTimeout: 50 * time.Millisecond}}
	c, err := deepl.New(testAuthKey, deepl.WithServerURL("https://"+ln.Addr().String()),
		deepl.WithHTTPClient(hc), deepl.WithMaxRetries(1))
	if err != nil {
		t.Fatal(err)
	}
	c.DisableRetrySleepForTest()
	_, err = c.GetUsage(context.Background())
	var de *deepl.Error
	if !errors.Is(err, deepl.ErrConnection) || !errors.As(err, &de) || !de.ShouldRetry {
		t.Fatalf("got %#v, want ErrConnection with ShouldRetry true", err)
	}
	if n := accepts.Load(); n != 2 {
		t.Errorf("connections = %d, want 2 (a handshake timeout is retried)", n)
	}
}

func TestNewRejectsHTTPClientWithIgnoredOptions(t *testing.T) {
	for name, opts := range map[string][]deepl.ClientOption{
		"proxy":       {deepl.WithHTTPClient(&http.Client{}), deepl.WithProxy("http://proxy.local:3128")},
		"invalid":     {deepl.WithHTTPClient(&http.Client{}), deepl.WithProxy("not a url")},
		"insecure":    {deepl.WithInsecureSkipVerify(true), deepl.WithHTTPClient(&http.Client{})},
		"both orders": {deepl.WithProxy("http://proxy.local:3128"), deepl.WithHTTPClient(&http.Client{})},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := deepl.New("k", opts...)
			var ae *deepl.ArgumentError
			if !errors.As(err, &ae) {
				t.Fatalf("got %v, want *ArgumentError", err)
			}
		})
	}
}

// TestProxyFailureBeforeAnswerRetried: a proxy that drops the connection before
// answering CONNECT is a normal network failure, retried (B4).
func TestProxyFailureBeforeAnswerRetried(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	var accepts atomic.Int32
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			accepts.Add(1)
			_ = conn.Close()
		}
	}()
	c, err := deepl.New(testAuthKey, deepl.WithServerURL("https://api.example.invalid"),
		deepl.WithProxy("http://"+ln.Addr().String()), deepl.WithMaxRetries(2))
	if err != nil {
		t.Fatal(err)
	}
	c.DisableRetrySleepForTest()
	_, err = c.GetUsage(context.Background())
	var de *deepl.Error
	if !errors.Is(err, deepl.ErrConnection) || !errors.As(err, &de) || !de.ShouldRetry {
		t.Fatalf("got %#v, want ErrConnection with ShouldRetry true", err)
	}
	if n := accepts.Load(); n != 3 {
		t.Errorf("proxy connections = %d, want 3", n)
	}
}

func TestClientHeadersFromSeveralOptionsMerge(t *testing.T) {
	s := newStub(t, ok(translateOK))
	c := s.client(deepl.WithHeaders(map[string]string{"X-A": "a", "X-B": "old"}), deepl.WithHeaders(map[string]string{"x-b": "b"}))
	if _, err := c.TranslateText(context.Background(), "Hi", "DE", nil); err != nil {
		t.Fatal(err)
	}
	h := s.only().Header
	if h.Get("X-A") != "a" || h.Get("X-B") != "b" {
		t.Errorf("headers = %v, want X-A from the first option and X-B from the second", h)
	}
}

func TestWithSendPlatformInfoFalse(t *testing.T) {
	s := newStub(t, ok(translateOK))
	if _, err := s.client(deepl.WithSendPlatformInfo(false)).TranslateText(context.Background(), "Hi", "DE", nil); err != nil {
		t.Fatal(err)
	}
	if ua := s.only().Header.Get("User-Agent"); ua != "deepl-go/"+deepl.Version {
		t.Errorf("User-Agent = %q, want only the SDK name and version", ua)
	}
}

type plainRoundTripper struct{}

func (plainRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("not used")
}

func TestNewWithReplacedDefaultTransport(t *testing.T) {
	orig := http.DefaultTransport
	http.DefaultTransport = plainRoundTripper{}
	t.Cleanup(func() { http.DefaultTransport = orig })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"character_count":1,"character_limit":2}`))
	}))
	defer server.Close()
	c := clientFor(t, server)
	if _, err := c.GetUsage(context.Background()); err != nil {
		t.Fatal(err)
	}
}
