package deepl

import (
	"errors"
	"net/url"
	"strconv"
)

// maxErrorBody bounds how much of an API error body is retained in an APIError,
// limiting leakage of user text or handles into error values.
const maxErrorBody = 200

// Sentinel errors for the status codes DeepL gives dedicated meaning. Match them
// with errors.Is.
var (
	// ErrAuth is returned on HTTP 403 — the auth key was rejected.
	ErrAuth = errors.New("deepl: authentication failed (check your DeepL auth key)")
	// ErrTooManyRequests is returned on HTTP 429 — rate limited. Retried
	// automatically with backoff before it surfaces.
	ErrTooManyRequests = errors.New("deepl: too many requests; retry after backoff")
	// ErrQuota is returned on HTTP 456 — the account's quota is exhausted.
	ErrQuota = errors.New("deepl: quota exceeded for the current billing period")
)

// APIError is any non-success HTTP status without a dedicated sentinel. The body
// is truncated to bound leakage. Match it with errors.As.
type APIError struct {
	// Status is the HTTP status code returned by the API.
	Status int
	// Body is the response body, truncated.
	Body string
}

func (e *APIError) Error() string {
	if e.Body == "" {
		return "deepl: API returned status " + strconv.Itoa(e.Status)
	}
	return "deepl: API returned status " + strconv.Itoa(e.Status) + ": " + e.Body
}

// NetworkError is a transport-level failure (no HTTP response). The request URL
// is stripped, since it may carry a document path/handle, so neither Error nor
// the wrapped value echoes it.
type NetworkError struct {
	err error
}

func (e *NetworkError) Error() string { return "deepl: network error: " + e.err.Error() }

// Unwrap exposes the underlying transport error (with the URL already stripped).
func (e *NetworkError) Unwrap() error { return e.err }

// newNetworkError strips the URL from a transport error before wrapping it: a
// *url.Error carries the full request URL (which may include a document path),
// so we keep only its inner error.
func newNetworkError(err error) *NetworkError {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return &NetworkError{err: err}
}

// DecodeError means the response status was success but the body could not be
// decoded into the expected type (malformed JSON, an unknown enum value, a
// negative unsigned counter, or an oversized body). Kept distinct from
// NetworkError so a malformed response is distinguishable from a dropped
// connection. Match it with errors.As.
type DecodeError struct {
	msg string
}

func (e *DecodeError) Error() string { return "deepl: failed to decode API response: " + e.msg }

func newDecodeError(msg string) *DecodeError { return &DecodeError{msg: msg} }

// DocumentError is a document translation that failed or timed out server-side.
// It carries the DocumentHandle so the caller can re-poll or re-download without
// re-uploading (which would re-bill). Match it with errors.As.
type DocumentError struct {
	// Handle identifies the (already-billed) translation, for recovery.
	Handle DocumentHandle
	// Message is the server-provided reason, when available.
	Message string
	// err is an optional underlying cause (e.g. a transport failure during
	// polling or download), exposed via Unwrap.
	err error
}

func (e *DocumentError) Error() string {
	return "deepl: document translation failed: " + e.Message
}

// Unwrap exposes the underlying cause, when the failure wrapped one.
func (e *DocumentError) Unwrap() error { return e.err }

// ConfigError is invalid client configuration (e.g. a non-https base URL to a
// remote host, or mutually exclusive request options). Match it with errors.As.
type ConfigError struct {
	msg string
}

func (e *ConfigError) Error() string { return "deepl: configuration error: " + e.msg }

func newConfigError(msg string) *ConfigError { return &ConfigError{msg: msg} }

// mapStatus maps a non-success HTTP status to a typed error, truncating the body.
func mapStatus(status int, body string) error {
	switch status {
	case 403:
		return ErrAuth
	case 429:
		return ErrTooManyRequests
	case 456:
		return ErrQuota
	default:
		return &APIError{Status: status, Body: truncateRunes(body, maxErrorBody)}
	}
}

// truncateRunes returns at most n runes of s (rune-safe, so it never splits a
// multi-byte character).
func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
