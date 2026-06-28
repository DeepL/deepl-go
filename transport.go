package deepl

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Body-size guards against a hostile, MITM'd, or buggy server.
const (
	// maxJSONBody caps a success (JSON) response buffered before decoding.
	maxJSONBody = 10 * 1024 * 1024
	// maxErrorBodyRead caps how much of a non-success body is read for the error.
	maxErrorBodyRead = 8 * 1024
)

// validateBaseURL rejects a base URL that would send the auth key in cleartext.
// https to any host is allowed; plain http is allowed only to a loopback host
// (localhost / 127.0.0.0/8 / ::1), the local-testing path. Anything else is a
// configuration error — unconditionally, never a warning.
func validateBaseURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return newConfigError("invalid base URL: " + err.Error())
	}
	switch u.Scheme {
	case "https":
		if u.Host == "" {
			return newConfigError("base URL has no host")
		}
		return nil
	case "http":
		host := u.Hostname()
		if host == "localhost" {
			return nil
		}
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			return nil
		}
		return newConfigError("refusing a plain-http base URL to a non-loopback host (" +
			host + "): the auth key would be sent in cleartext — use https")
	default:
		return newConfigError("base URL must use the https scheme (or http to a loopback host for testing)")
	}
}

// validateMultipartFilename rejects characters that could break out of the
// Content-Disposition header (CR/LF/NUL/double-quote) before they reach it — the
// SDK does not assume the HTTP library escapes them.
func validateMultipartFilename(name string) error {
	if name == "" {
		return newConfigError("document filename must not be empty")
	}
	if strings.ContainsAny(name, "\r\n\x00\"") {
		return newConfigError("document filename contains an illegal character (CR, LF, NUL, or double-quote)")
	}
	return nil
}

// readBytesCapped buffers up to max bytes, returning a DecodeError if the body
// is larger — so an oversized body is rejected, not fully allocated.
func readBytesCapped(r io.Reader, max int) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, int64(max)+1))
	if err != nil {
		return nil, newNetworkError(err)
	}
	if len(b) > max {
		return nil, newDecodeError("response body exceeded the maximum of " + strconv.Itoa(max) + " bytes")
	}
	return b, nil
}

// readErrorBody is a best-effort read of up to max bytes of an error body. A
// read failure yields what was collected rather than masking the original status.
func readErrorBody(r io.Reader, max int) string {
	b, _ := io.ReadAll(io.LimitReader(r, int64(max)))
	return string(b)
}

// drainAndClose drains and closes a response body so the connection can be
// reused before a retry.
func drainAndClose(resp *http.Response) {
	if resp == nil || resp.Body == nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxErrorBodyRead))
	_ = resp.Body.Close()
}

// execute runs build() and returns the first successful response, applying the
// retry policy when retryable is true. When retryable is false the request is
// attempted exactly once (for non-idempotent calls like document upload and
// create-POSTs, where a retried, already-committed request would duplicate a
// billed/created resource). The caller owns closing the returned response body.
func (c *Client) execute(ctx context.Context, build func() (*http.Request, error), retryable bool) (*http.Response, error) {
	var lastErr error
	for attempt := 0; attempt < c.policy.maxAttempts; attempt++ {
		req, err := build()
		if err != nil {
			return nil, err
		}
		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = newNetworkError(err)
			if !retryable || attempt == c.policy.maxAttempts-1 {
				return nil, lastErr
			}
			if serr := c.sleep(ctx, c.policy.computeDelay(attempt, 0, false)); serr != nil {
				return nil, serr
			}
			continue
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return resp, nil
		}
		if !retryable || !isRetryable(resp.StatusCode) || attempt == c.policy.maxAttempts-1 {
			body := readErrorBody(resp.Body, maxErrorBodyRead)
			_ = resp.Body.Close()
			return nil, mapStatus(resp.StatusCode, body)
		}
		delay, has := retryAfterFromResponse(resp, c.now())
		d := c.policy.computeDelay(attempt, delay, has)
		drainAndClose(resp)
		if serr := c.sleep(ctx, d); serr != nil {
			return nil, serr
		}
	}
	return nil, lastErr
}

// newRequest builds an authenticated request with the standard headers.
func (c *Client) newRequest(ctx context.Context, method, fullURL string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, fullURL, body)
	if err != nil {
		return nil, newConfigError(err.Error())
	}
	req.Header.Set("Authorization", c.authKey.headerValue())
	req.Header.Set("User-Agent", c.userAgent)
	return req, nil
}

// getJSON issues an authenticated GET through the retry core and decodes the
// JSON body into out. Reads are idempotent, so 429/5xx is retried.
func (c *Client) getJSON(ctx context.Context, path string, query url.Values, out any) error {
	fullURL := c.baseURL + path
	if len(query) > 0 {
		fullURL += "?" + query.Encode()
	}
	resp, err := c.execute(ctx, func() (*http.Request, error) {
		return c.newRequest(ctx, http.MethodGet, fullURL, nil)
	}, true)
	if err != nil {
		return err
	}
	return decodeJSON(resp, out)
}

// sendJSON sends an authenticated request with a JSON body through the retry
// core and decodes the JSON response. Routed here only for idempotent mutations
// (rename/replace/delete by stable ID), where retrying on 429/5xx is safe.
func (c *Client) sendJSON(ctx context.Context, method, path string, body, out any) error {
	return c.sendJSONImpl(ctx, method, path, body, out, true)
}

// sendJSONOnce sends an authenticated JSON request with a single attempt — no
// retry — for non-idempotent create POSTs (server-assigned IDs). Retrying after
// a committed-but-5xx response would duplicate the resource.
func (c *Client) sendJSONOnce(ctx context.Context, method, path string, body, out any) error {
	return c.sendJSONImpl(ctx, method, path, body, out, false)
}

func (c *Client) sendJSONImpl(ctx context.Context, method, path string, body, out any, retryable bool) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return newConfigError("failed to encode request body: " + err.Error())
	}
	fullURL := c.baseURL + path
	resp, err := c.execute(ctx, func() (*http.Request, error) {
		req, err := c.newRequest(ctx, method, fullURL, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		return req, nil
	}, retryable)
	if err != nil {
		return err
	}
	if out == nil {
		drainAndClose(resp)
		return nil
	}
	return decodeJSON(resp, out)
}

// sendNoContent issues a request that returns no body (a 204), discarding the
// response. Routed through the retry core (callers are idempotent).
func (c *Client) sendNoContent(ctx context.Context, method, path string, query url.Values) error {
	fullURL := c.baseURL + path
	if len(query) > 0 {
		fullURL += "?" + query.Encode()
	}
	resp, err := c.execute(ctx, func() (*http.Request, error) {
		return c.newRequest(ctx, method, fullURL, nil)
	}, true)
	if err != nil {
		return err
	}
	drainAndClose(resp)
	return nil
}

// decodeJSON buffers a success body (bounded by maxJSONBody) and unmarshals it,
// mapping any parse failure (malformed JSON, unknown enum, negative unsigned) to
// a DecodeError — distinct from a transport NetworkError.
func decodeJSON(resp *http.Response, out any) error {
	defer drainAndClose(resp)
	b, err := readBytesCapped(resp.Body, maxJSONBody)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, out); err != nil {
		return newDecodeError(err.Error())
	}
	return nil
}

// now returns the current time through the client's clock seam (overridable in
// tests for deterministic Retry-After HTTP-date handling).
func (c *Client) now() time.Time { return c.clock() }
