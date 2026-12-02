package deepl_test

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	deepl "github.com/DeepL/deepl-go/v2"
)

func discardLogger() *log.Logger { return log.New(io.Discard, "", 0) }

func TestErrorMappingOverHTTP(t *testing.T) {
	cases := []struct {
		status      int
		kind        error
		attempts    int
		shouldRetry bool
	}{
		{400, nil, 1, false},
		{401, deepl.ErrAuthorization, 1, false},
		{403, deepl.ErrAuthorization, 1, false},
		{404, deepl.ErrNotFound, 1, false},
		{429, deepl.ErrTooManyRequests, 3, true},
		{456, deepl.ErrQuotaExceeded, 1, false},
		{500, nil, 3, true},
		{529, nil, 3, true},
	}
	for _, tc := range cases {
		s := newStub(t, stubResponse{status: tc.status, body: `{"message":"API says no"}`})
		_, err := s.client(deepl.WithMaxRetries(2)).GetUsage(context.Background())
		var de *deepl.Error
		if !errors.As(err, &de) {
			t.Fatalf("status %d: got %v, want *Error", tc.status, err)
		}
		if de.StatusCode != tc.status || de.Message != "API says no" || de.ShouldRetry != tc.shouldRetry {
			t.Errorf("status %d: got %+v", tc.status, de)
		}
		if tc.kind != nil && !errors.Is(err, tc.kind) {
			t.Errorf("status %d: errors.Is(%v) = false", tc.status, tc.kind)
		}
		if s.count() != tc.attempts {
			t.Errorf("status %d: attempts = %d, want %d", tc.status, s.count(), tc.attempts)
		}
	}
}

func TestDefaultMaxRetries(t *testing.T) {
	s := newStub(t, stubResponse{status: 429})
	_, err := s.client().GetUsage(context.Background())
	if !errors.Is(err, deepl.ErrTooManyRequests) {
		t.Fatalf("got %v", err)
	}
	if s.count() != 6 {
		t.Errorf("attempts = %d, want 6 (5 retries after the first attempt)", s.count())
	}
}

func TestMaxRetriesZero(t *testing.T) {
	s := newStub(t, stubResponse{status: 503})
	if _, err := s.client(deepl.WithMaxRetries(0)).GetUsage(context.Background()); err == nil {
		t.Fatal("want an error")
	}
	if s.count() != 1 {
		t.Errorf("attempts = %d, want 1", s.count())
	}
}

func TestRetryThenSuccess(t *testing.T) {
	s := newStub(t, stubResponse{status: 429}, stubResponse{status: 503}, ok(translateOK))
	out, err := s.client().TranslateText(context.Background(), "Hello", "DE", nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.Text != "Hallo" || s.count() != 3 {
		t.Fatalf("got %+v after %d attempts", out, s.count())
	}
}

// createCalls are the methods that create a resource.
func createCalls() map[string]func(*deepl.Client) error {
	ctx := context.Background()
	return map[string]func(*deepl.Client) error{
		"CreateGlossary": func(c *deepl.Client) error {
			_, err := c.CreateGlossary(ctx, "g", []deepl.GlossaryDictionaryEntries{
				{SourceLang: "en", TargetLang: "de", Entries: deepl.GlossaryEntries{"a": "b"}},
			}, nil)
			return err
		},
		"CreateStyleRule": func(c *deepl.Client) error {
			_, err := c.CreateStyleRule(ctx, "s", "en", nil)
			return err
		},
		"CreateStyleProfile": func(c *deepl.Client) error {
			_, err := c.CreateStyleProfile(ctx, "p", nil)
			return err
		},
		"CreateTranslationMemoryImport": func(c *deepl.Client) error {
			_, err := c.CreateTranslationMemoryImport(ctx, "tm.tmx", 10, nil)
			return err
		},
		"CreateTranslationMemoryExport": func(c *deepl.Client) error {
			_, err := c.CreateTranslationMemoryExport(ctx, deepl.TranslationMemoryID("id"), nil)
			return err
		},
		"UploadDocument": func(c *deepl.Client) error {
			_, err := c.UploadDocument(ctx, strings.NewReader("hi"), "a.txt", "DE", nil)
			return err
		},
		"CreateStyleRuleCustomInstruction": func(c *deepl.Client) error {
			_, err := c.CreateStyleRuleCustomInstruction(ctx, deepl.StyleRuleID("id"), deepl.CustomInstructionInput{Label: "l", Prompt: "p"}, nil)
			return err
		},
	}
}

func TestCreatesRetryOnlyOn429(t *testing.T) {
	for name, call := range createCalls() {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, stubResponse{status: 503, body: `{"message":"busy"}`})
			err := call(s.client())
			var de *deepl.Error
			if !errors.As(err, &de) || de.StatusCode != 503 || de.ShouldRetry {
				t.Fatalf("got %#v, want status 503 with ShouldRetry false", err)
			}
			if s.count() != 1 {
				t.Errorf("attempts after 503 = %d, want 1", s.count())
			}

			s = newStub(t, stubResponse{status: 429}, ok(`{}`))
			if err := call(s.client()); err != nil {
				t.Fatal(err)
			}
			if s.count() != 2 {
				t.Errorf("attempts after 429 = %d, want 2", s.count())
			}
		})
	}
}

// TestCreateRetriedBeforeRequestWritten fails the first dial: nothing was sent,
// so a create is retried.
func TestCreateRetriedBeforeRequestWritten(t *testing.T) {
	for name, call := range createCalls() {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(`{}`))
			var dials atomic.Int32
			transport := &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				if dials.Add(1) == 1 {
					return nil, &net.OpError{Op: "dial", Net: network, Err: syscall.ECONNREFUSED}
				}
				return (&net.Dialer{}).DialContext(ctx, network, addr)
			}}
			defer transport.CloseIdleConnections()
			if err := call(s.client(deepl.WithHTTPClient(&http.Client{Transport: transport}))); err != nil {
				t.Fatal(err)
			}
			if dials.Load() != 2 || s.count() != 1 {
				t.Errorf("dials = %d, requests = %d, want 2 and 1", dials.Load(), s.count())
			}
		})
	}
}

// closingServer reads each request, then drops the connection without answering.
func closingServer(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = io.ReadAll(r.Body)
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			_ = conn.Close()
		}
	}))
	t.Cleanup(server.Close)
	return server, &hits
}

func TestCreateNotRetriedAfterRequestWritten(t *testing.T) {
	for name, call := range createCalls() {
		t.Run(name, func(t *testing.T) {
			server, hits := closingServer(t)
			err := call(clientFor(t, server))
			var de *deepl.Error
			if !errors.Is(err, deepl.ErrConnection) || !errors.As(err, &de) || de.ShouldRetry {
				t.Fatalf("got %#v, want ErrConnection with ShouldRetry false", err)
			}
			if hits.Load() != 1 {
				t.Errorf("attempts = %d, want 1", hits.Load())
			}
		})
	}
}

func TestNonCreateRetriedAfterRequestWritten(t *testing.T) {
	server, hits := closingServer(t)
	_, err := clientFor(t, server, deepl.WithMaxRetries(2)).UpdateGlossaryName(context.Background(), deepl.GlossaryID("id"), "n", nil)
	var de *deepl.Error
	if !errors.Is(err, deepl.ErrConnection) || !errors.As(err, &de) || !de.ShouldRetry || de.StatusCode != 0 {
		t.Fatalf("got %#v, want ErrConnection with ShouldRetry true", err)
	}
	if hits.Load() != 3 {
		t.Errorf("attempts = %d, want 3", hits.Load())
	}
}

// cutOffServer announces a longer body than it sends.
func cutOffServer(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Length", "100")
		_, _ = io.WriteString(w, `{"glossary`)
	}))
	server.Config.ErrorLog = discardLogger()
	t.Cleanup(server.Close)
	return server, &hits
}

func TestCutOffBody(t *testing.T) {
	server, hits := cutOffServer(t)
	_, err := clientFor(t, server, deepl.WithMaxRetries(2)).GetGlossary(context.Background(), deepl.GlossaryID("id"))
	var de *deepl.Error
	if !errors.Is(err, deepl.ErrConnection) || !errors.As(err, &de) || !de.ShouldRetry {
		t.Fatalf("read: got %#v, want ErrConnection with ShouldRetry true", err)
	}
	if hits.Load() != 3 {
		t.Errorf("read attempts = %d, want 3", hits.Load())
	}

	server, hits = cutOffServer(t)
	_, err = clientFor(t, server, deepl.WithMaxRetries(2)).CreateGlossary(context.Background(), "g", []deepl.GlossaryDictionaryEntries{{SourceLang: "en", TargetLang: "de", CSV: "a,b"}}, nil)
	if !errors.Is(err, deepl.ErrConnection) || !errors.As(err, &de) || !de.ShouldRetry {
		t.Fatalf("create: got %#v, want ErrConnection with ShouldRetry true", err)
	}
	if hits.Load() != 1 {
		t.Errorf("create attempts = %d, want 1", hits.Load())
	}
}

// slowServer delays the first `slow` responses by delay.
func slowServer(t *testing.T, slow int32, delay time.Duration, body string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) <= slow {
			select {
			case <-time.After(delay):
			case <-r.Context().Done():
				return
			}
		}
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	return server, &hits
}

func TestPerAttemptTimeout(t *testing.T) {
	const usage = `{"character_count":1,"character_limit":2}`
	server, hits := slowServer(t, 1, time.Second, usage)
	c := clientFor(t, server, deepl.WithRequestTimeout(50*time.Millisecond))
	c.SetInitialBackoffForTest(10 * time.Millisecond)
	if _, err := c.GetUsage(context.Background()); err != nil {
		t.Fatalf("timed-out attempt should be retried: %v", err)
	}
	if hits.Load() != 2 {
		t.Errorf("attempts = %d, want 2", hits.Load())
	}

	server, hits = slowServer(t, 100, time.Second, usage)
	c = clientFor(t, server, deepl.WithRequestTimeout(50*time.Millisecond), deepl.WithMaxRetries(1))
	c.SetInitialBackoffForTest(10 * time.Millisecond)
	_, err := c.GetUsage(context.Background())
	var de *deepl.Error
	if !errors.Is(err, deepl.ErrConnection) || !errors.As(err, &de) || !de.ShouldRetry {
		t.Fatalf("got %#v, want ErrConnection with ShouldRetry true", err)
	}
	if hits.Load() != 2 {
		t.Errorf("attempts = %d, want 2", hits.Load())
	}
}

// TestSDKTimeoutIsDeadlineNotCancellation: a timed-out attempt matches
// context.DeadlineExceeded and never context.Canceled, which means the caller
// cancelled.
func TestSDKTimeoutIsDeadlineNotCancellation(t *testing.T) {
	server, _ := slowServer(t, 100, time.Second, `{}`)
	c := clientFor(t, server, deepl.WithRequestTimeout(50*time.Millisecond), deepl.WithMaxRetries(0))
	_, err := c.GetUsage(context.Background())
	if !errors.Is(err, deepl.ErrConnection) || !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		t.Fatalf("got %#v, want ErrConnection and DeadlineExceeded, not Canceled", err)
	}
}

// TestNoTimeoutFloorWithoutRetry: the 1 s backoff wait only extends the timeout
// of an attempt that a retry follows.
func TestNoTimeoutFloorWithoutRetry(t *testing.T) {
	server, _ := slowServer(t, 100, 5*time.Second, `{}`)
	c := clientFor(t, server, deepl.WithRequestTimeout(50*time.Millisecond), deepl.WithMaxRetries(0))
	start := time.Now()
	if _, err := c.GetUsage(context.Background()); err == nil {
		t.Fatal("want a timeout")
	}
	if d := time.Since(start); d > 800*time.Millisecond {
		t.Errorf("timed out after %v, want about 50 ms", d)
	}
}

// TestTimeoutExtendsToBackoffDeadline: the effective timeout is
// max(timeout, time until the backoff deadline).
func TestTimeoutExtendsToBackoffDeadline(t *testing.T) {
	server, hits := slowServer(t, 1, 150*time.Millisecond, `{"character_count":1,"character_limit":2}`)
	c := clientFor(t, server, deepl.WithRequestTimeout(50*time.Millisecond))
	c.SetInitialBackoffForTest(500 * time.Millisecond)
	if _, err := c.GetUsage(context.Background()); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 1 {
		t.Errorf("attempts = %d, want 1", hits.Load())
	}
}

func TestTimeoutDoesNotCutStreamedDownloadWithProgress(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for _, chunk := range []string{"first ", "second ", "third"} {
			_, _ = io.WriteString(w, chunk)
			w.(http.Flusher).Flush()
			time.Sleep(80 * time.Millisecond)
		}
	}))
	defer server.Close()
	c := clientFor(t, server, deepl.WithRequestTimeout(200*time.Millisecond), deepl.WithMaxRetries(0))
	var buf safeBuffer
	if err := c.DownloadDocument(context.Background(), docHandle, &buf); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "first second third" {
		t.Errorf("downloaded %q", buf.String())
	}
}

func TestStalledDownloadBodyTimesOut(t *testing.T) {
	done := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "first ")
		w.(http.Flusher).Flush()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
		}
	}))
	defer server.Close()
	defer close(done)
	c := clientFor(t, server, deepl.WithRequestTimeout(200*time.Millisecond), deepl.WithMaxRetries(0))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	start := time.Now()
	var buf safeBuffer
	err := c.DownloadDocument(ctx, docHandle, &buf)
	if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, deepl.ErrConnection) {
		t.Fatalf("got %v, want ErrConnection and DeadlineExceeded", err)
	}
	if ctx.Err() != nil || time.Since(start) > time.Second {
		t.Errorf("returned after %v, want about the attempt timeout", time.Since(start))
	}
}

type safeBuffer struct{ b []byte }

func (s *safeBuffer) Write(p []byte) (int, error) { s.b = append(s.b, p...); return len(p), nil }
func (s *safeBuffer) String() string              { return string(s.b) }

// TestRetryFollowsBackoffSchedule records the waits between attempts. Each wait
// runs from the start of the failed attempt, so the recorded sleep is the
// schedule minus the attempt's duration.
func TestRetryFollowsBackoffSchedule(t *testing.T) {
	for r, factor := range map[float64]float64{0.5: 1, 0: 0.77, 1: 1.23} {
		s := newStub(t, stubResponse{status: 503})
		c := s.client()
		sleeps := c.RecordSleepsForTest(r)
		if _, err := c.GetUsage(context.Background()); err == nil {
			t.Fatal("want an error")
		}
		base := float64(time.Second)
		want := []time.Duration{time.Second}
		for len(want) < 5 {
			base = min(base*1.6, float64(120*time.Second))
			want = append(want, time.Duration(base*factor))
		}
		if len(*sleeps) != len(want) {
			t.Fatalf("rand %v: sleeps = %v, want %v", r, *sleeps, want)
		}
		for i, got := range *sleeps {
			if got > want[i] || got < want[i]-500*time.Millisecond {
				t.Errorf("rand %v: sleep %d = %v, want just under %v", r, i+1, got, want[i])
			}
		}
	}
}

// TestBodyReadTimeoutIsDeadline: a response whose headers arrive but whose body
// stalls past the timeout reports a deadline, not the cancellation behind it.
func TestBodyReadTimeoutIsDeadline(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(server.Close)
	c := clientFor(t, server, deepl.WithRequestTimeout(50*time.Millisecond), deepl.WithMaxRetries(0))
	_, err := c.GetUsage(context.Background())
	if !errors.Is(err, deepl.ErrConnection) || !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		t.Fatalf("got %#v, want ErrConnection and DeadlineExceeded, not Canceled", err)
	}
}

// TestPerCallTimeoutReplacesClientTimeout checks the call's WithRequestTimeout in both
// directions.
func TestPerCallTimeoutReplacesClientTimeout(t *testing.T) {
	const usage = `{"character_count":1,"character_limit":2}`
	server, _ := slowServer(t, 100, 300*time.Millisecond, usage)

	short := clientFor(t, server, deepl.WithMaxRetries(0))
	if _, err := short.GetUsage(context.Background(), deepl.WithRequestTimeout(30*time.Millisecond)); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a shorter per-call timeout: got %v, want a timeout", err)
	}
	long := clientFor(t, server, deepl.WithRequestTimeout(30*time.Millisecond), deepl.WithMaxRetries(0))
	if _, err := long.GetUsage(context.Background(), deepl.WithRequestTimeout(5*time.Second)); err != nil {
		t.Fatalf("a longer per-call timeout: %v", err)
	}
}

func TestInvalidPerCallOptionsAreArgumentErrors(t *testing.T) {
	for name, opt := range map[string]deepl.RequestOption{
		"negative retries": deepl.WithMaxRetries(-1),
		"zero timeout":     deepl.WithRequestTimeout(0),
	} {
		t.Run(name, func(t *testing.T) {
			s := newStub(t, ok(`{}`))
			_, err := s.client().GetUsage(context.Background(), opt)
			var ae *deepl.ArgumentError
			if !errors.As(err, &ae) || s.count() != 0 {
				t.Fatalf("err = %v, requests = %d, want *ArgumentError without a request", err, s.count())
			}
		})
	}
}

func TestErrorKindFollowsStatusCode(t *testing.T) {
	for status, want := range map[int]error{
		401: deepl.ErrAuthorization, 403: deepl.ErrAuthorization, 404: deepl.ErrNotFound,
		429: deepl.ErrTooManyRequests, 456: deepl.ErrQuotaExceeded,
	} {
		err := error(&deepl.Error{StatusCode: status})
		if !errors.Is(err, want) {
			t.Errorf("status %d: errors.Is(%v) = false", status, want)
		}
	}
	if err := error(&deepl.Error{StatusCode: 500}); errors.Is(err, deepl.ErrQuotaExceeded) || errors.Is(err, deepl.ErrNotFound) {
		t.Errorf("status 500 matches a kind")
	}
	if err := error(&deepl.Error{}); errors.Is(err, deepl.ErrNotFound) {
		t.Errorf("an error without a status matches a kind")
	}
}

func TestNonTransientTransportErrorIsNotRetried(t *testing.T) {
	var calls atomic.Int32
	rt := roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return nil, errors.New("boom")
	})
	c, err := deepl.New(testAuthKey, deepl.WithHTTPClient(&http.Client{Transport: rt}))
	if err != nil {
		t.Fatal(err)
	}
	c.DisableRetrySleepForTest()
	_, err = c.GetUsage(context.Background())
	var de *deepl.Error
	if !errors.As(err, &de) || !errors.Is(err, deepl.ErrConnection) || de.ShouldRetry {
		t.Fatalf("got %#v, want a connection error with ShouldRetry false", err)
	}
	if calls.Load() != 1 {
		t.Errorf("attempts = %d, want 1", calls.Load())
	}
}

func TestInvalidHeaderIsRejectedBeforeAnyRequest(t *testing.T) {
	s := newStub(t, ok(`{}`))
	var ae *deepl.ArgumentError
	if _, err := s.client().GetUsage(context.Background(), deepl.WithHeaders(map[string]string{"X-Trace": "a\nb"})); !errors.As(err, &ae) {
		t.Errorf("per call: got %v, want *ArgumentError", err)
	}
	if _, err := deepl.New(testAuthKey, deepl.WithHeaders(map[string]string{"Bad Name": "v"})); !errors.As(err, &ae) {
		t.Errorf("client: got %v, want *ArgumentError", err)
	}
	if s.count() != 0 {
		t.Errorf("requests = %d, want 0", s.count())
	}
}

func TestDotSegmentIDIsRejectedBeforeAnyRequest(t *testing.T) {
	s := newStub(t, ok(`{}`))
	for _, id := range []string{".", ".."} {
		var ae *deepl.ArgumentError
		if err := s.client().DeleteGlossary(context.Background(), deepl.GlossaryID(id)); !errors.As(err, &ae) {
			t.Errorf("id %q: got %v, want *ArgumentError", id, err)
		}
	}
	if s.count() != 0 {
		t.Errorf("requests = %d, want 0", s.count())
	}
}

func TestHTTP2StreamResetIsRetried(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			panic(http.ErrAbortHandler)
		}
		_, _ = w.Write([]byte(`{"character_count":1,"character_limit":2}`))
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	c := clientFor(t, srv, deepl.WithHTTPClient(srv.Client()))
	if _, err := c.GetUsage(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Errorf("attempts = %d, want 2", calls.Load())
	}
}
