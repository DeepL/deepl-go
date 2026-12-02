package deepl

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/url"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestBackoffSchedule(t *testing.T) {
	b := newBackoff(backoffInitial, nil)
	if got := b.current(); got != time.Second {
		t.Fatalf("first wait = %v, want 1s without jitter", got)
	}
	base := float64(time.Second)
	for i := 0; i < 20; i++ {
		b.advance()
		base = min(base*1.6, float64(120*time.Second))
		lo, hi := time.Duration(base*0.77), time.Duration(base*1.23)
		if got := b.current(); got < lo || got > hi {
			t.Fatalf("wait %d = %v, want within [%v, %v]", i+2, got, lo, hi)
		}
	}
	// The jitter is ±23 % of the base: pin the random source to both ends.
	for r, factor := range map[float64]float64{0: 0.77, 1: 1.23} {
		b = newBackoff(time.Second, func() float64 { return r })
		b.advance()
		if got, want := b.current(), time.Duration(1.6*factor*float64(time.Second)); got != want {
			t.Errorf("rand %v: wait = %v, want %v", r, got, want)
		}
	}
}

func TestStatusErrorMapping(t *testing.T) {
	cases := []struct {
		status int
		kind   error
	}{
		{400, nil}, {401, ErrAuthorization}, {403, ErrAuthorization}, {404, ErrNotFound},
		{429, ErrTooManyRequests}, {456, ErrQuotaExceeded}, {500, nil}, {529, nil},
	}
	sentinels := []error{ErrAuthorization, ErrNotFound, ErrTooManyRequests, ErrQuotaExceeded, ErrConnection}
	for _, tc := range cases {
		err := statusError(tc.status, []byte(`{"message":"msg"}`), false)
		for _, s := range sentinels {
			if got := errors.Is(err, s); got != (s == tc.kind) {
				t.Errorf("status %d: errors.Is(%v) = %v", tc.status, s, got)
			}
		}
		if err.StatusCode != tc.status || err.Message != "msg" {
			t.Errorf("status %d: got %+v", tc.status, err)
		}
	}
}

func TestErrorMessage(t *testing.T) {
	cases := map[string]string{
		`{"message":"Bad request","detail":"Value for 'target_lang' not supported."}`: "Bad request: Value for 'target_lang' not supported.",
		`{"detail":"only detail"}`: "only detail",
		`plain text body`:          "plain text body",
		``:                         "Bad Request",
		`{}`:                       "Bad Request",
	}
	for body, want := range cases {
		if got := errorMessage(400, []byte(body)); got != want {
			t.Errorf("errorMessage(%q) = %q, want %q", body, got, want)
		}
	}
	long := `{"message":"` + strings.Repeat("ä", maxErrorMessage+10) + `"}`
	if got := []rune(errorMessage(400, []byte(long))); len(got) != maxErrorMessage {
		t.Errorf("message length = %d runes, want %d", len(got), maxErrorMessage)
	}
}

func TestEncodeQuerySpaceAsPercent20(t *testing.T) {
	got := encodeQuery(url.Values{"a": {"x y+z"}, "b": {"1"}})
	if got != "a=x%20y%2Bz&b=1" {
		t.Errorf("encodeQuery = %q", got)
	}
}

func TestEncodeJSONBodyMergesExtras(t *testing.T) {
	body := struct {
		Text   []string `json:"text"`
		Target string   `json:"target_lang"`
	}{[]string{"Hi"}, "DE"}
	b, err := encodeJSONBody(body, map[string]any{"target_lang": "FR", "new": nil, "flag": true})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	_ = json.Unmarshal(b, &got)
	want := map[string]any{"text": []any{"Hi"}, "target_lang": "FR", "new": nil, "flag": true}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("body = %s", b)
	}
}

func TestMergeFormFields(t *testing.T) {
	fields := []formField{{"target_lang", "DE"}, {"formality", "more"}}
	got := mergeFormFields(fields, map[string]any{"formality": nil, "target_lang": "FR", "flag": false, "n": 3})
	want := []formField{{"flag", "false"}, {"n", "3"}, {"target_lang", "FR"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("fields = %v, want %v", got, want)
	}
}

func TestUserAgent(t *testing.T) {
	goVersion := strings.TrimPrefix(runtime.Version(), "go")
	cases := []struct {
		platform  bool
		app, ver  string
		wantRegex string
	}{
		{true, "", "", `^deepl-go/` + Version + ` \(` + runtime.GOOS + `\) go/` + regexp.QuoteMeta(goVersion) + `$`},
		{false, "", "", `^deepl-go/` + Version + `$`},
		{true, "my-app", "1.2.0", `^deepl-go/` + Version + ` \(` + runtime.GOOS + `\) go/\S+ my-app/1\.2\.0$`},
		{false, "my-app", "1.2.0", `^deepl-go/` + Version + ` my-app/1\.2\.0$`},
	}
	for _, tc := range cases {
		if got := userAgent(tc.platform, tc.app, tc.ver); !regexp.MustCompile(tc.wantRegex).MatchString(got) {
			t.Errorf("userAgent(%v, %q, %q) = %q", tc.platform, tc.app, tc.ver, got)
		}
	}
}

func TestDefaultServerURL(t *testing.T) {
	cases := map[string]string{"key:fx": freeServerURL, " key:fx\n": freeServerURL, "key": proServerURL}
	for key, want := range cases {
		c, err := New(key)
		if err != nil {
			t.Fatal(err)
		}
		if c.serverURL != want {
			t.Errorf("key %q → %q, want %q", key, c.serverURL, want)
		}
	}
}

func TestValidateMultipartFilename(t *testing.T) {
	for _, name := range []string{"doc.txt", "résumé.docx", "a b.pdf", `my "report".txt`, `a\b.txt`} {
		if err := validateMultipartFilename(name); err != nil {
			t.Errorf("validateMultipartFilename(%q) = %v, want nil", name, err)
		}
	}
	for _, name := range []string{"", "a\r.txt", "a\n.txt", "a\x00.txt"} {
		if err := validateMultipartFilename(name); err == nil {
			t.Errorf("validateMultipartFilename(%q) = nil, want error", name)
		}
	}
}

func TestIsTransient(t *testing.T) {
	cases := map[string]struct {
		err  error
		want bool
	}{
		"h2 stream error":  {errors.New("stream error: stream ID 1; INTERNAL_ERROR; received from peer"), true},
		"h2 conn lost":     {errors.New("http2: client connection lost"), true},
		"eof":              {io.EOF, true},
		"nxdomain":         {&net.DNSError{Err: "no such host", IsNotFound: true}, false},
		"dns timeout":      {&net.DNSError{Err: "timeout", IsTimeout: true}, true},
		"dns temporary":    {&net.DNSError{Err: "try again", IsTemporary: true, IsNotFound: true}, true},
		"plain errors.New": {errors.New("boom"), false},
	}
	for name, c := range cases {
		if got := isTransient(c.err, false); got != c.want {
			t.Errorf("%s: isTransient = %v, want %v", name, got, c.want)
		}
	}
}
