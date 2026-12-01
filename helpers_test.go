package deepl_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sync"
	"testing"

	deepl "github.com/DeepL/deepl-go/v2"
)

// testAuthKey is the key every offline client uses.
const testAuthKey = "test-key:fx"

// clientFor returns a client pointed at server, with retry sleeps disabled.
func clientFor(t *testing.T, server *httptest.Server, opts ...deepl.ClientOption) *deepl.Client {
	t.Helper()
	c, err := deepl.New(testAuthKey, append([]deepl.ClientOption{deepl.WithServerURL(server.URL)}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	c.DisableRetrySleepForTest()
	return c
}

// recordedRequest is one request a stub server received.
type recordedRequest struct {
	Method   string
	Path     string // escaped
	RawQuery string
	Header   http.Header
	Body     []byte
	// ContentLength is -1 for a chunked body; TransferEncoding lists its codings.
	ContentLength    int64
	TransferEncoding []string
}

type stubResponse struct {
	status int
	body   string
}

func ok(body string) stubResponse { return stubResponse{status: http.StatusOK, body: body} }

// stub is an httptest server that answers with responses in order (the last one
// repeats) and records every request.
type stub struct {
	t         *testing.T
	server    *httptest.Server
	mu        sync.Mutex
	requests  []recordedRequest
	responses []stubResponse
}

func newStub(t *testing.T, responses ...stubResponse) *stub {
	t.Helper()
	s := &stub{t: t, responses: responses}
	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		n := len(s.requests)
		s.requests = append(s.requests, recordedRequest{
			Method: r.Method, Path: r.URL.EscapedPath(), RawQuery: r.URL.RawQuery, Header: r.Header.Clone(), Body: body,
			ContentLength: r.ContentLength, TransferEncoding: r.TransferEncoding,
		})
		s.mu.Unlock()
		resp := stubResponse{status: http.StatusNoContent}
		if len(s.responses) > 0 {
			resp = s.responses[min(n, len(s.responses)-1)]
		}
		if resp.body != "" {
			w.Header().Set("Content-Type", "application/json")
		}
		w.WriteHeader(resp.status)
		_, _ = io.WriteString(w, resp.body)
	}))
	t.Cleanup(s.server.Close)
	return s
}

func (s *stub) client(opts ...deepl.ClientOption) *deepl.Client {
	s.t.Helper()
	return clientFor(s.t, s.server, opts...)
}

func (s *stub) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.requests)
}

// only returns the single request the server received.
func (s *stub) only() recordedRequest {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.requests) != 1 {
		s.t.Fatalf("server received %d requests, want 1", len(s.requests))
	}
	return s.requests[0]
}

// assertRequest checks method, path, query (as parsed values; "" = none) and
// JSON body ("" = no body).
func assertRequest(t *testing.T, r recordedRequest, method, path, query, body string) {
	t.Helper()
	if r.Method != method || r.Path != path {
		t.Errorf("request = %s %s, want %s %s", r.Method, r.Path, method, path)
	}
	gotQ, _ := url.ParseQuery(r.RawQuery)
	wantQ, _ := url.ParseQuery(query)
	if !reflect.DeepEqual(gotQ, wantQ) {
		t.Errorf("query = %q, want %q", r.RawQuery, query)
	}
	if body == "" {
		if len(r.Body) != 0 {
			t.Errorf("body = %s, want none", r.Body)
		}
		return
	}
	if ct := r.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	var got, want any
	if err := json.Unmarshal(r.Body, &got); err != nil {
		t.Fatalf("request body is not JSON: %s", r.Body)
	}
	if err := json.Unmarshal([]byte(body), &want); err != nil {
		t.Fatalf("bad expected body: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("body = %s, want %s", r.Body, body)
	}
}
