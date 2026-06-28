package deepl

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestMapStatus(t *testing.T) {
	if err := mapStatus(403, "x"); !errors.Is(err, ErrAuth) {
		t.Errorf("403 → %v, want ErrAuth", err)
	}
	if err := mapStatus(429, ""); !errors.Is(err, ErrTooManyRequests) {
		t.Errorf("429 → %v, want ErrTooManyRequests", err)
	}
	if err := mapStatus(456, "x"); !errors.Is(err, ErrQuota) {
		t.Errorf("456 → %v, want ErrQuota", err)
	}
	err := mapStatus(400, "bad request")
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("400 → %v, want *APIError", err)
	}
	if apiErr.Status != 400 || apiErr.Body != "bad request" {
		t.Errorf("APIError = %+v", apiErr)
	}
}

func TestAPIErrorBodyTruncated(t *testing.T) {
	long := strings.Repeat("a", maxErrorBody+50)
	err := mapStatus(400, long).(*APIError)
	if len([]rune(err.Body)) != maxErrorBody {
		t.Errorf("body length = %d, want %d", len([]rune(err.Body)), maxErrorBody)
	}
}

func TestNetworkErrorStripsURL(t *testing.T) {
	// A *url.Error carrying a document path must not leak the URL.
	inner := errors.New("connection refused")
	ue := &url.Error{Op: "Post", URL: "https://api.deepl.com/v2/document/doc-secret/result", Err: inner}
	ne := newNetworkError(ue)
	if strings.Contains(ne.Error(), "doc-secret") || strings.Contains(ne.Error(), "api.deepl.com") {
		t.Errorf("network error leaked URL: %q", ne.Error())
	}
	if !errors.Is(ne, inner) {
		t.Errorf("network error lost its inner cause via Unwrap: %q", ne.Error())
	}
}

func TestIsRetryable(t *testing.T) {
	for _, s := range []int{429, 500, 503, 599} {
		if !isRetryable(s) {
			t.Errorf("isRetryable(%d) = false, want true", s)
		}
	}
	for _, s := range []int{200, 400, 403, 404, 456} {
		if isRetryable(s) {
			t.Errorf("isRetryable(%d) = true, want false", s)
		}
	}
}

func TestComputeDelayRetryAfterPrecedenceAndCap(t *testing.T) {
	p := defaultRetryPolicy()
	if d := p.computeDelay(0, 5*time.Second, true); d != 5*time.Second {
		t.Errorf("Retry-After 5s → %v, want 5s", d)
	}
	if d := p.computeDelay(0, 120*time.Second, true); d != 30*time.Second {
		t.Errorf("Retry-After 120s → %v, want 30s cap", d)
	}
}

func TestComputeDelayFullJitterBoundsAndClamp(t *testing.T) {
	p := defaultRetryPolicy()
	lo, hi := time.Hour, time.Duration(0)
	for i := 0; i < 2000; i++ {
		d := p.computeDelay(0, 0, false)
		if d < 0 || d > 500*time.Millisecond {
			t.Fatalf("attempt-0 delay %v out of [0,500ms]", d)
		}
		if d < lo {
			lo = d
		}
		if d > hi {
			hi = d
		}
	}
	if lo >= hi {
		t.Errorf("full jitter should vary: lo=%v hi=%v", lo, hi)
	}
	// attempt 6: 500·2^6 = 32000ms, clamped to the 30s per-delay cap.
	if d := p.computeDelay(6, 0, false); d > 30*time.Second {
		t.Errorf("attempt-6 delay %v exceeds 30s cap", d)
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	if d, ok := parseRetryAfter("5", now); !ok || d != 5*time.Second {
		t.Errorf(`parseRetryAfter("5") = %v,%v`, d, ok)
	}
	if d, ok := parseRetryAfter("  7 ", now); !ok || d != 7*time.Second {
		t.Errorf(`parseRetryAfter("  7 ") = %v,%v`, d, ok)
	}
	if _, ok := parseRetryAfter("-5", now); ok {
		t.Error("negative seconds must be treated as absent")
	}
	// Huge value must not overflow into a negative/zero delay.
	if d, ok := parseRetryAfter("99999999999999999999", now); !ok || d <= 0 {
		t.Errorf("huge Retry-After must be bounded positive, got %v,%v", d, ok)
	}
	date := now.Add(60 * time.Second).UTC().Format(http.TimeFormat)
	if d, ok := parseRetryAfter(date, now); !ok || d < 59*time.Second || d > 61*time.Second {
		t.Errorf("HTTP-date Retry-After = %v,%v", d, ok)
	}
	// A past date is treated as absent.
	past := now.Add(-60 * time.Second).UTC().Format(http.TimeFormat)
	if _, ok := parseRetryAfter(past, now); ok {
		t.Error("past HTTP-date must be treated as absent")
	}
}

func TestValidateBaseURL(t *testing.T) {
	ok := []string{"https://api.deepl.com", "https://api-free.deepl.com", "http://localhost:8080", "http://127.0.0.1:3000", "http://[::1]:9000"}
	for _, u := range ok {
		if err := validateBaseURL(u); err != nil {
			t.Errorf("validateBaseURL(%q) = %v, want nil", u, err)
		}
	}
	bad := []string{"http://api.example.com", "http://10.0.0.1", "ftp://x", "https://"}
	for _, u := range bad {
		err := validateBaseURL(u)
		var ce *ConfigError
		if !errors.As(err, &ce) {
			t.Errorf("validateBaseURL(%q) = %v, want *ConfigError", u, err)
		}
	}
}

func TestValidateMultipartFilename(t *testing.T) {
	for _, name := range []string{"doc.txt", "résumé.docx", "a b.pdf"} {
		if err := validateMultipartFilename(name); err != nil {
			t.Errorf("validateMultipartFilename(%q) = %v, want nil", name, err)
		}
	}
	for _, name := range []string{"", "a\r.txt", "a\n.txt", "a\x00.txt", `a".txt`} {
		if err := validateMultipartFilename(name); err == nil {
			t.Errorf("validateMultipartFilename(%q) = nil, want error", name)
		}
	}
}

func TestDefaultUserAgent(t *testing.T) {
	ua := defaultUserAgent(true)
	if !strings.HasPrefix(ua, "deepl-go/"+Version) {
		t.Errorf("user agent %q missing version prefix", ua)
	}
	if !strings.Contains(ua, "(") {
		t.Errorf("user agent %q should include platform info", ua)
	}
	if strings.Contains(defaultUserAgent(false), "(") {
		t.Error("send-platform-info=false should drop the platform suffix")
	}
}

func TestFreeProDetection(t *testing.T) {
	free, err := New("key:fx")
	if err != nil {
		t.Fatal(err)
	}
	if free.baseURL != freeAPIURL {
		t.Errorf("free key → %q, want %q", free.baseURL, freeAPIURL)
	}
	pro, err := New("key")
	if err != nil {
		t.Fatal(err)
	}
	if pro.baseURL != proAPIURL {
		t.Errorf("pro key → %q, want %q", pro.baseURL, proAPIURL)
	}
}

func TestNewRejectsRemoteHTTPBaseURL(t *testing.T) {
	_, err := New("key:fx", WithBaseURL("http://api.example.com"))
	var ce *ConfigError
	if !errors.As(err, &ce) {
		t.Errorf("remote http base URL → %v, want *ConfigError", err)
	}
}

func TestReadBytesCappedRejectsOversized(t *testing.T) {
	// A body larger than the cap is rejected as a DecodeError, not buffered whole.
	r := strings.NewReader(strings.Repeat("x", 100))
	if _, err := readBytesCapped(r, 10); !errors.As(err, new(*DecodeError)) {
		t.Errorf("oversized body → %v, want *DecodeError", err)
	}
	// A body within the cap reads fine.
	if b, err := readBytesCapped(strings.NewReader("hello"), 10); err != nil || string(b) != "hello" {
		t.Errorf("under-cap read = %q, %v", b, err)
	}
}

func TestUnknownEnumDecodeFailsClosed(t *testing.T) {
	// A response enum outside the known set must error, not silently zero-value.
	var m ModelType
	if err := m.UnmarshalJSON([]byte(`"bogus_model"`)); err == nil {
		t.Error("unknown ModelType must fail closed")
	}
	var d DocStatus
	if err := d.UnmarshalJSON([]byte(`"bogus_status"`)); err == nil {
		t.Error("unknown DocStatus must fail closed")
	}
	var f EntriesFormat
	if err := f.UnmarshalJSON([]byte(`"xml"`)); err == nil {
		t.Error("unknown EntriesFormat must fail closed")
	}
	// A known value still decodes.
	if err := m.UnmarshalJSON([]byte(`"quality_optimized"`)); err != nil || m != ModelQualityOptimized {
		t.Errorf("known ModelType failed: %v", err)
	}
}
