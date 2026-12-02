package deepl

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// Size caps against a hostile, MITM'd, or buggy server.
const (
	// maxJSONBody caps a success (JSON) response buffered before decoding.
	maxJSONBody = 10 * 1024 * 1024
	// maxErrorBodyRead caps how much of a non-success body is read for the error.
	maxErrorBodyRead = 8 * 1024
	// maxErrorBodyDrain caps what is read from an error response before its body
	// is closed, so the connection can be kept alive.
	maxErrorBodyDrain = 64 * 1024
)

// apiRequest describes one DeepL API call; execute sends it once per attempt.
type apiRequest struct {
	method      string
	path        string // escaped path, see escapePath
	query       url.Values
	body        []byte
	contentType string
	// create marks the methods tagged as creates: retried only on 429 and on
	// failures before the first request byte was written.
	create bool
	// documentDownload maps a final 503 to ErrDocumentNotReady.
	documentDownload bool
	// storageURL is an absolute pre-signed storage URL that replaces the server
	// URL and path. It gets no Authorization and no caller headers, and a non-2xx
	// answer is an [*Error] without a kind.
	storageURL string
	// maxResponse caps a buffered success response; 0 means maxJSONBody.
	maxResponse int
}

// response is a successful (2xx) answer. For buffered calls body holds the
// whole response; for streamed calls stream is open and must be closed.
type response struct {
	status int
	body   []byte
	stream io.ReadCloser
}

// execute sends r with the retry policy and the per-attempt timeout. With
// stream set, the attempt timer stops once the headers arrive and then runs as
// an idle timer around each body read; the returned stream must be closed.
func (c *Client) execute(ctx context.Context, rc *requestConfig, r apiRequest, stream bool) (*response, error) {
	return c.executeWith(ctx, rc, r, stream, c.newRetryState())
}

// retryState is the retry budget and backoff of one call. A call that retries
// beyond execute (a cut-off download body) shares it across execute calls.
type retryState struct {
	attempt  int
	bo       *backoff
	deadline time.Time // earliest start of the next attempt
}

func (c *Client) newRetryState() *retryState {
	return &retryState{bo: newBackoff(c.backoffInitial, c.jitter)}
}

// retryLater reports whether the budget allows another attempt and, if so,
// sleeps until the backoff deadline.
func (c *Client) retryLater(ctx context.Context, rc *requestConfig, st *retryState) (bool, error) {
	if st.attempt >= rc.maxRetries {
		return false, nil
	}
	if err := c.sleep(ctx, time.Until(st.deadline)); err != nil {
		return false, err
	}
	st.bo.advance()
	st.attempt++
	return true, nil
}

func (c *Client) executeWith(ctx context.Context, rc *requestConfig, r apiRequest, stream bool, st *retryState) (*response, error) {
	if err := rc.checkExtraUsed(); err != nil {
		return nil, err
	}
	if err := checkPathSegments(r.path); err != nil {
		return nil, err
	}
	fullURL := c.serverURL + r.path
	if r.storageURL != "" {
		if err := checkStorageURL(r.storageURL); err != nil {
			return nil, err
		}
		fullURL = r.storageURL
	}
	if len(r.query) > 0 {
		fullURL += "?" + encodeQuery(r.query)
	}
	for {
		wait := st.bo.current()
		st.deadline = time.Now().Add(wait)
		// While retries are left the attempt may run until the backoff
		// deadline; the last one gets the timeout itself.
		timeout := rc.timeout
		if st.attempt < rc.maxRetries {
			timeout = max(timeout, wait)
		}
		resp, err := c.attempt(ctx, rc, r, fullURL, timeout, stream)
		if err == nil {
			return resp, nil
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		var ae *attemptError
		if !errors.As(err, &ae) {
			return nil, err
		}
		if !ae.retry {
			return nil, ae.err
		}
		again, sleepErr := c.retryLater(ctx, rc, st)
		if sleepErr != nil {
			return nil, sleepErr
		}
		if !again {
			return nil, ae.err
		}
	}
}

// attemptError carries the final error of an attempt plus whether execute may
// try again (which differs from ShouldRetry for creates).
type attemptError struct {
	err   *Error
	retry bool
}

func (e *attemptError) Error() string { return e.err.Error() }
func (e *attemptError) Unwrap() error { return e.err }

func (c *Client) attempt(ctx context.Context, rc *requestConfig, r apiRequest, fullURL string, timeout time.Duration, stream bool) (*response, error) {
	actx, cancel := context.WithCancel(ctx)
	var timedOut atomic.Bool
	timer := time.AfterFunc(timeout, func() {
		timedOut.Store(true)
		cancel()
	})
	// restart re-arms the timer until the response headers stop it for good.
	var timerMu sync.Mutex
	timerStopped := false
	restart := func() {
		timerMu.Lock()
		defer timerMu.Unlock()
		if !timerStopped {
			timer.Reset(timeout)
		}
	}
	// stopTimer disarms the timer and reports whether it fired. Stop returns
	// false when the timer ran or is running, so the flag is not read before the
	// timer function stored it.
	stopTimer := func() bool {
		timerMu.Lock()
		defer timerMu.Unlock()
		if !timerStopped {
			timerStopped = true
			if !timer.Stop() {
				timedOut.Store(true)
			}
		}
		return timedOut.Load()
	}
	release := func() bool {
		fired := stopTimer()
		cancel()
		return fired
	}

	var wrote, handshakeFailed atomic.Bool
	trace := &httptrace.ClientTrace{
		WroteHeaders: func() { wrote.Store(true) },
		// The full timeout applies to waiting for the response after the body.
		WroteRequest: func(httptrace.WroteRequestInfo) { restart() },
		TLSHandshakeDone: func(_ tls.ConnectionState, err error) {
			if err != nil {
				handshakeFailed.Store(true)
			}
		},
	}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(actx, trace), r.method, fullURL, nil)
	if err != nil {
		release()
		// Without the URL: a pre-signed one carries its signature.
		return nil, newArgumentError("cannot build request: " + stripURL(err).Error())
	}
	if len(r.body) > 0 {
		// Each chunk the transport takes restarts the timer, so the timeout never
		// cuts a large upload that is still being sent.
		newBody := func() io.ReadCloser {
			return io.NopCloser(&progressReader{r: bytes.NewReader(r.body), onRead: restart})
		}
		req.Body = newBody()
		req.ContentLength = int64(len(r.body))
		req.GetBody = func() (io.ReadCloser, error) { return newBody(), nil } // for transport-level re-sends
	}
	if r.storageURL != "" {
		c.setStorageHeaders(req, rc, r.contentType)
	} else {
		c.setHeaders(req, rc, r.contentType)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		fired := release()
		return nil, c.transportError(err, r.create, wrote.Load(), handshakeFailed.Load(), fired)
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyRead))
		// Draining a small remainder lets the connection be reused.
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxErrorBodyDrain-maxErrorBodyRead))
		_ = resp.Body.Close()
		release()
		retry := isRetryableStatus(resp.StatusCode)
		if r.create {
			retry = resp.StatusCode == http.StatusTooManyRequests
		}
		e := statusError(resp.StatusCode, b, retry)
		if r.storageURL != "" {
			// Not a DeepL API answer: the API's status mapping does not apply.
			e.kind = nil
			e.storage = true
			e.Message = "pre-signed storage URL returned an error: " + e.Message
		}
		if r.documentDownload && resp.StatusCode == http.StatusServiceUnavailable {
			e.kind = ErrDocumentNotReady
		}
		return nil, &attemptError{err: e, retry: retry}
	}

	if stream {
		if stopTimer() {
			// The timer fired between the headers arriving and stopTimer: the
			// body is already cancelled.
			_ = resp.Body.Close()
			cancel()
			return nil, c.transportError(context.Canceled, r.create, wrote.Load(), false, true)
		}
		body := &idleReader{body: resp.Body, timer: timer, timeout: timeout, timedOut: &timedOut, cancel: cancel}
		return &response{status: resp.StatusCode, stream: body}, nil
	}
	limit := maxJSONBody
	if r.maxResponse > 0 {
		limit = r.maxResponse
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit)+1))
	_ = resp.Body.Close()
	fired := release()
	if err != nil {
		// A body cut off mid-read: the request was processed, so creates stop here,
		// but a retry could still succeed.
		cause := stripURL(err)
		msg := "response body cut off: " + err.Error()
		if fired {
			msg = "request timed out while reading the response"
			cause = context.DeadlineExceeded
		}
		return nil, &attemptError{err: connectionError(msg, true, cause), retry: !r.create}
	}
	if len(b) > limit {
		return nil, decodeError(resp.StatusCode, "response body exceeded the maximum of "+strconv.Itoa(limit)+" bytes")
	}
	return &response{status: resp.StatusCode, body: b}, nil
}

// transportError classifies a failure without an HTTP response.
func (c *Client) transportError(err error, create, wrote, handshakeFailed, timedOut bool) error {
	cause := stripURL(err)
	var pe *proxyConnectError
	if errors.As(err, &pe) {
		e := connectionError(pe.Error(), false, cause)
		return &attemptError{err: e}
	}
	// A handshake cut off by EOF or a reset is transient; certificate and
	// protocol failures are not.
	if !isTimeout(err, timedOut) && (isTLSError(err) || (handshakeFailed && !isConnCut(cause))) {
		e := connectionError("TLS error: "+cause.Error(), false, cause)
		return &attemptError{err: e}
	}
	retry := (!create || !wrote) && isTransient(cause, timedOut)
	msg := cause.Error()
	if timedOut {
		// The timer cancelled the attempt's context: report a deadline, not the
		// cancellation it caused.
		msg = "request timed out"
		cause = context.DeadlineExceeded
	}
	return &attemptError{err: connectionError(msg, retry, cause), retry: retry}
}

// isTimeout reports a timeout; during the TLS handshake it counts as a connect
// timeout and is retried.
func isTimeout(err error, timedOut bool) bool {
	var ne net.Error
	return timedOut || errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout())
}

// isTransient reports whether a transport failure is plausibly temporary and
// worth another attempt: timeouts, network errors, a connection that was cut or
// refused. Anything else (an invalid header, too many redirects, a custom
// RoundTripper's own error) would fail the same way again. err has no
// *url.Error wrapper, which would match net.Error for every failure.
func isTransient(err error, timedOut bool) bool {
	if isTimeout(err, timedOut) {
		return true
	}
	if isConnCut(err) || errors.Is(err, syscall.ECONNREFUSED) {
		return true
	}
	var (
		addrErr *net.AddrError
		invAddr net.InvalidAddrError
		unkNet  net.UnknownNetworkError
	)
	if errors.As(err, &addrErr) || errors.As(err, &invAddr) || errors.As(err, &unkNet) {
		return false
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) && dnsErr.IsNotFound && !dnsErr.IsTimeout && !dnsErr.IsTemporary {
		return false
	}
	var ne net.Error
	if errors.As(err, &ne) {
		return true
	}
	// net/http and its HTTP/2 stack report these without an exported type.
	msg := err.Error()
	for _, s := range []string{
		"server closed idle connection", "GOAWAY", "stream error:", "http2: client connection lost",
		"http2: client conn not usable", "http2: client conn could not be established",
	} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

// isConnCut reports a connection that ended early: EOF, reset, abort, broken pipe.
func isConnCut(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ECONNABORTED) || errors.Is(err, syscall.EPIPE)
}

// isTLSError reports certificate and TLS protocol failures, which are never
// retried. Failures during the handshake are caught by the handshake trace; this
// covers errors that carry their TLS type, and an HTTP answer on an HTTPS URL.
func isTLSError(err error) bool {
	var (
		certErr    *tls.CertificateVerificationError
		authErr    x509.UnknownAuthorityError
		hostErr    x509.HostnameError
		invalidErr x509.CertificateInvalidError
		recordErr  tls.RecordHeaderError
		alertErr   tls.AlertError
	)
	return errors.Is(err, http.ErrSchemeMismatch) || errors.As(err, &certErr) || errors.As(err, &authErr) || errors.As(err, &hostErr) ||
		errors.As(err, &invalidErr) || errors.As(err, &recordErr) || errors.As(err, &alertErr)
}

// proxyConnectError is a proxy's non-2xx answer to CONNECT, 407 included. Never
// retried.
type proxyConnectError struct {
	status string
}

func (e *proxyConnectError) Error() string { return "proxy refused CONNECT: " + e.status }

func onProxyConnectResponse(_ context.Context, _ *url.URL, _ *http.Request, resp *http.Response) error {
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return &proxyConnectError{status: resp.Status}
	}
	return nil
}

// stripURL drops the *url.Error wrapper: its URL may carry a document id.
func stripURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// progressReader calls onRead after every read that returned data.
type progressReader struct {
	r      io.Reader
	onRead func()
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.onRead()
	}
	return n, err
}

// idleReader is a streamed response body with an idle timeout: the attempt's
// timer runs while a Read waits for data, so a server that stalls mid-body ends
// the attempt, and time the caller spends between reads does not count. Closing
// the body ends the attempt's context.
type idleReader struct {
	body     io.ReadCloser
	timer    *time.Timer
	timeout  time.Duration
	timedOut *atomic.Bool
	cancel   context.CancelFunc
	once     sync.Once
}

func (r *idleReader) Read(p []byte) (int, error) {
	r.timer.Reset(r.timeout)
	n, err := r.body.Read(p)
	if !r.timer.Stop() {
		// The timer ran or is running; it cancels the attempt's context.
		r.timedOut.Store(true)
	}
	if err != nil && err != io.EOF && r.timedOut.Load() {
		return n, &bodyTimeoutError{}
	}
	return n, err
}

func (r *idleReader) Close() error {
	err := r.body.Close()
	r.once.Do(func() {
		r.timer.Stop()
		r.cancel()
	})
	return err
}

// bodyTimeoutError ends a streamed body read that made no progress for the
// attempt timeout. It matches [context.DeadlineExceeded].
type bodyTimeoutError struct{}

func (*bodyTimeoutError) Error() string { return "request timed out while reading the response" }

func (*bodyTimeoutError) Is(target error) bool { return target == context.DeadlineExceeded }

// setHeaders sets the SDK's Authorization and User-Agent, then the
// caller's headers (which win), then the headers describing the body.
func (c *Client) setHeaders(req *http.Request, rc *requestConfig, contentType string) {
	req.Header.Set("Authorization", c.authKey.headerValue())
	req.Header.Set("User-Agent", c.userAgent)
	for k, v := range rc.headers {
		switch http.CanonicalHeaderKey(k) {
		case "Content-Type", "Content-Length", "Transfer-Encoding", "Host":
			continue
		}
		req.Header.Set(k, v)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
}

// checkStorageURL rejects a storage URL that is not an absolute http or https
// URL with a host: no retry could make it work. The message leaves out the URL,
// which carries its signature.
func checkStorageURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return newArgumentError("pre-signed storage URL is not an absolute http or https URL")
	}
	return nil
}

// setStorageHeaders sets the headers of a pre-signed storage request: only the
// User-Agent of API requests (the caller's, if set) and the body's type. The
// auth key and the caller's other headers never reach storage.
func (c *Client) setStorageHeaders(req *http.Request, rc *requestConfig, contentType string) {
	req.Header.Set("User-Agent", c.userAgent)
	for k, v := range rc.headers {
		if http.CanonicalHeaderKey(k) == "User-Agent" {
			req.Header.Set("User-Agent", v)
		}
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
}

// escapePath escapes one path segment.
func escapePath(id string) string { return url.PathEscape(id) }

// checkPathSegments rejects an empty, "." or ".." segment in an escaped path,
// which escaping leaves unchanged and which would address another resource.
func checkPathSegments(path string) error {
	if path == "" {
		return nil
	}
	for _, seg := range strings.Split(path[1:], "/") {
		if seg == "" || seg == "." || seg == ".." {
			return newArgumentError("id must not be empty, \".\" or \"..\"")
		}
	}
	return nil
}

// encodeQuery encodes a query with a space as %20, never '+'. Encode
// already turns a literal '+' into %2B.
func encodeQuery(q url.Values) string {
	return strings.ReplaceAll(q.Encode(), "+", "%20")
}

// encodeJSONBody marshals body and merges extra over its top-level keys: an
// extra key replaces the SDK's field, and a nil value is sent as null.
func encodeJSONBody(body any, extra map[string]any) ([]byte, error) {
	b, err := json.Marshal(body)
	if err != nil || len(extra) == 0 {
		return b, err
	}
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(b, &fields); err != nil {
		return nil, err
	}
	for k, v := range extra {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		fields[k] = raw
	}
	return json.Marshal(fields)
}

// formField is one field of a form or multipart body.
type formField struct {
	name  string
	value string
}

// mergeFormFields applies extra to fields: an extra key replaces the SDK's
// field, and a nil value removes it. New keys are appended in sorted order.
func mergeFormFields(fields []formField, extra map[string]any) []formField {
	if len(extra) == 0 {
		return fields
	}
	out := make([]formField, 0, len(fields)+len(extra))
	for _, f := range fields {
		if _, ok := extra[f.name]; !ok {
			out = append(out, f)
		}
	}
	keys := make([]string, 0, len(extra))
	for k := range extra {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if extra[k] != nil {
			out = append(out, formField{name: k, value: formValue(extra[k])})
		}
	}
	return out
}

// formValue renders an extra value for a form body: strings as-is, booleans as
// true/false, anything else as JSON.
func formValue(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case bool:
		return strconv.FormatBool(v)
	case fmt.Stringer:
		return v.String()
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

// multipartFile is the file part of a multipart body.
type multipartFile struct {
	field    string
	filename string
	content  io.Reader
	maxBytes int64
}

// encodeMultipart buffers a multipart body, so a retry can re-send it. The file
// part is bounded by maxBytes.
func encodeMultipart(fields []formField, file multipartFile) ([]byte, string, error) {
	var buf bytes.Buffer
	if n := knownSize(file.content); n > 0 {
		// Room for the file plus the multipart framing, so the buffer is not
		// regrown while it fills.
		buf.Grow(int(min(n, file.maxBytes)) + 1024)
	}
	mw := multipart.NewWriter(&buf)
	for _, f := range fields {
		if err := mw.WriteField(f.name, f.value); err != nil {
			return nil, "", err
		}
	}
	part, err := mw.CreateFormFile(file.field, file.filename)
	if err != nil {
		return nil, "", err
	}
	n, err := io.CopyN(part, file.content, file.maxBytes+1)
	if err != nil && err != io.EOF {
		return nil, "", err
	}
	if n > file.maxBytes {
		return nil, "", newArgumentError("file exceeds the upload size limit of " + strconv.FormatInt(file.maxBytes, 10) + " bytes")
	}
	if err := mw.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), mw.FormDataContentType(), nil
}

// knownSize returns the number of bytes r will deliver when it says so (a file
// or a reader with Len), else 0.
func knownSize(r io.Reader) int64 {
	switch v := r.(type) {
	case interface{ Len() int }:
		return int64(v.Len())
	case *os.File:
		if fi, err := v.Stat(); err == nil && fi.Mode().IsRegular() {
			return fi.Size()
		}
	}
	return 0
}

// validateMultipartFilename rejects characters that could break out of the
// Content-Disposition header (CR, LF, NUL); quotes and backslashes are escaped.
func validateMultipartFilename(name string) error {
	if name == "" {
		return newArgumentError("filename must not be empty")
	}
	if strings.ContainsAny(name, "\r\n\x00") {
		return newArgumentError("filename contains an illegal character (CR, LF or NUL)")
	}
	return nil
}

// doJSON sends r (buffered) and decodes a JSON response into out; out may be nil.
func (c *Client) doJSON(ctx context.Context, rc *requestConfig, r apiRequest, out any) error {
	resp, err := c.execute(ctx, rc, r, false)
	if err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(resp.body, out); err != nil {
		return decodeError(resp.status, err.Error())
	}
	return nil
}

func (c *Client) get(ctx context.Context, rc *requestConfig, path string, query url.Values, out any) error {
	return c.doJSON(ctx, rc, apiRequest{method: http.MethodGet, path: path, query: query}, out)
}

func (c *Client) del(ctx context.Context, rc *requestConfig, path string, query url.Values) error {
	return c.doJSON(ctx, rc, apiRequest{method: http.MethodDelete, path: path, query: query}, nil)
}

// sendJSON sends body as JSON with the call's extra body parameters merged in
// and decodes the response.
func (c *Client) sendJSON(ctx context.Context, rc *requestConfig, method, path string, body any, create bool, out any) error {
	payload, err := rc.jsonBody(body)
	if err != nil {
		return newArgumentError("cannot encode request body: " + err.Error())
	}
	return c.doJSON(ctx, rc, apiRequest{
		method: method, path: path, body: payload, contentType: "application/json", create: create,
	}, out)
}
