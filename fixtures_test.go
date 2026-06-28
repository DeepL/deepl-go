package deepl_test

import (
	_ "embed"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"

	deepl "github.com/DeepLcom/deepl-go"
)

// The vendored contract corpus, embedded into the test binary only (a test-file
// embed never ships in the library).
//
//go:embed fixtures/index.json
var fixturesJSON []byte

// testAuthKey is the key every stubbed client uses; the stub asserts the
// Authorization header carries exactly this value.
const testAuthKey = "test-key:fx"

type fixtureIndex struct {
	RetryPolicy struct {
		BaseMS        int64   `json:"base_ms"`
		Multiplier    float64 `json:"multiplier"`
		MaxAttempts   int     `json:"max_attempts"`
		PerDelayCapMS int64   `json:"per_delay_cap_ms"`
	} `json:"retry_policy"`
	Fixtures []fixture `json:"fixtures"`
}

type fixture struct {
	Name           string     `json:"name"`
	Kind           string     `json:"kind"`
	ExpectCategory string     `json:"expect_category"`
	Request        reqSpec    `json:"request"`
	Response       *respSpec  `json:"response"`
	Responses      []respSpec `json:"responses"`
}

type reqSpec struct {
	Method    string            `json:"method"`
	Path      string            `json:"path"`
	Query     map[string]string `json:"query"`
	Body      json.RawMessage   `json:"body"`
	Multipart *struct {
		Fields    map[string]string `json:"fields"`
		FileField string            `json:"file_field"`
	} `json:"multipart"`
}

type respSpec struct {
	Status   int               `json:"status"`
	Headers  map[string]string `json:"headers"`
	Body     json.RawMessage   `json:"body"`
	BodyText string            `json:"body_text"`
}

func loadIndex(t *testing.T) fixtureIndex {
	t.Helper()
	var idx fixtureIndex
	if err := json.Unmarshal(fixturesJSON, &idx); err != nil {
		t.Fatalf("parse fixtures/index.json: %v", err)
	}
	return idx
}

func getFixture(t *testing.T, name string) fixture {
	t.Helper()
	for _, f := range loadIndex(t).Fixtures {
		if f.Name == name {
			return f
		}
	}
	t.Fatalf("fixture %q not found", name)
	return fixture{}
}

// jsonEqual compares two JSON documents semantically (key order independent).
func jsonEqual(t *testing.T, want, got []byte) bool {
	t.Helper()
	var a, b any
	if err := json.Unmarshal(want, &a); err != nil {
		t.Fatalf("unmarshal expected body: %v", err)
	}
	if err := json.Unmarshal(got, &b); err != nil {
		t.Errorf("request body is not valid JSON: %s", got)
		return false
	}
	return reflect.DeepEqual(a, b)
}

// assertCommon checks the method, path, query, and Authorization header that
// every stubbed request must satisfy. Failures are reported on t and the handler
// answers 400 so the client call surfaces the mismatch too.
func assertCommon(t *testing.T, w http.ResponseWriter, r *http.Request, fx fixture) bool {
	t.Helper()
	ok := true
	if r.Method != fx.Request.Method {
		t.Errorf("%s: method = %s, want %s", fx.Name, r.Method, fx.Request.Method)
		ok = false
	}
	if r.URL.Path != fx.Request.Path {
		t.Errorf("%s: path = %s, want %s", fx.Name, r.URL.Path, fx.Request.Path)
		ok = false
	}
	if got := r.Header.Get("Authorization"); got != "DeepL-Auth-Key "+testAuthKey {
		t.Errorf("%s: Authorization = %q, want %q", fx.Name, got, "DeepL-Auth-Key "+testAuthKey)
		ok = false
	}
	for k, want := range fx.Request.Query {
		if got := r.URL.Query().Get(k); got != want {
			t.Errorf("%s: query %s = %q, want %q", fx.Name, k, got, want)
			ok = false
		}
	}
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
	}
	return ok
}

// writeResp writes a fixture response (JSON body, raw binary body_text, or empty).
func writeResp(w http.ResponseWriter, rs respSpec) {
	for k, v := range rs.Headers {
		w.Header().Set(k, v)
	}
	status := rs.Status
	if status == 0 {
		status = http.StatusInternalServerError
	}
	if len(rs.Body) > 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write(rs.Body)
		return
	}
	if rs.BodyText != "" {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, rs.BodyText)
		return
	}
	w.WriteHeader(status)
}

// stubClient starts an httptest server that serves fx and returns a client
// pointed at it (with retry backoff disabled so retry fixtures don't wait).
func stubClient(t *testing.T, fx fixture) *deepl.Client {
	t.Helper()
	handler := stubHandler(t, fx)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	c, err := deepl.New(testAuthKey, deepl.WithBaseURL(server.URL))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	c.DisableRetrySleepForTest()
	return c
}

func stubHandler(t *testing.T, fx fixture) http.Handler {
	t.Helper()
	switch fx.Kind {
	case "sequence":
		var i int32
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !assertCommon(t, w, r, fx) {
				return
			}
			assertBody(t, r, fx)
			n := atomic.AddInt32(&i, 1) - 1
			if int(n) < len(fx.Responses) {
				writeResp(w, fx.Responses[n])
			} else {
				w.WriteHeader(http.StatusInternalServerError)
			}
		})
	case "multipart":
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !assertCommon(t, w, r, fx) {
				return
			}
			assertMultipart(t, r, fx)
			writeResp(w, *fx.Response)
		})
	default: // json, binary
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !assertCommon(t, w, r, fx) {
				return
			}
			assertBody(t, r, fx)
			writeResp(w, *fx.Response)
		})
	}
}

// assertBody verifies the SDK serialized exactly the fixture's request body
// (semantic JSON equality). Skipped when the fixture pins no body.
func assertBody(t *testing.T, r *http.Request, fx fixture) {
	t.Helper()
	if len(fx.Request.Body) == 0 {
		return
	}
	got, err := io.ReadAll(r.Body)
	if err != nil {
		t.Errorf("%s: read request body: %v", fx.Name, err)
		return
	}
	if !jsonEqual(t, fx.Request.Body, got) {
		t.Errorf("%s: request body mismatch\n want %s\n  got %s", fx.Name, fx.Request.Body, got)
	}
}

// assertMultipart verifies the documented form fields and file part are present
// (the body itself is not byte-compared, per the fixture contract).
func assertMultipart(t *testing.T, r *http.Request, fx fixture) {
	t.Helper()
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		t.Errorf("%s: parse multipart: %v", fx.Name, err)
		return
	}
	for k, want := range fx.Request.Multipart.Fields {
		if got := r.FormValue(k); got != want {
			t.Errorf("%s: multipart field %s = %q, want %q", fx.Name, k, got, want)
		}
	}
	if fx.Request.Multipart.FileField != "" {
		if _, _, err := r.FormFile(fx.Request.Multipart.FileField); err != nil {
			t.Errorf("%s: missing file part %q: %v", fx.Name, fx.Request.Multipart.FileField, err)
		}
	}
}
