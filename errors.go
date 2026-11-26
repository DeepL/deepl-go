package deepl

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

// maxErrorMessage bounds the API error text kept in an [Error], limiting leakage
// of user text or handles into error values.
const maxErrorMessage = 200

// Kind sentinels. A [*Error] matches at most one of them with [errors.Is].
var (
	// ErrAuthorization matches HTTP 401 and 403: the auth key is invalid or not
	// authorized for the request.
	ErrAuthorization = errors.New("deepl: authorization failed")
	// ErrNotFound matches HTTP 404.
	ErrNotFound = errors.New("deepl: not found")
	// ErrTooManyRequests matches HTTP 429 after all retries.
	ErrTooManyRequests = errors.New("deepl: too many requests")
	// ErrQuotaExceeded matches HTTP 456: the character or document quota is used up.
	ErrQuotaExceeded = errors.New("deepl: quota exceeded")
	// ErrConnection matches a failure without an HTTP response: DNS, connect,
	// timeout, reset, unreachable host or network, TLS, or a proxy error answer.
	ErrConnection = errors.New("deepl: connection failed")
)

// Error is any failure the DeepL API or the connection to it produced, including
// a success response that could not be parsed. Match its kind with [errors.Is]
// against the Err* sentinels and read its fields with [errors.As].
type Error struct {
	// Message is the API's error message (truncated), or a description of the
	// connection or parsing failure.
	Message string
	// HTTPStatusCode is the status of the failed response, or 0 when no response
	// arrived.
	HTTPStatusCode int
	// ShouldRetry reports whether repeating the call could succeed.
	ShouldRetry bool

	kind error
	err  error
}

func (e *Error) Error() string {
	prefix := "deepl: error"
	if e.kind != nil {
		prefix = e.kind.Error()
	}
	msg := prefix
	if e.Message != "" {
		msg += ": " + e.Message
	}
	if e.HTTPStatusCode != 0 {
		msg += " (HTTP " + strconv.Itoa(e.HTTPStatusCode) + ")"
	}
	return msg
}

// Is reports whether target is the error's kind sentinel.
func (e *Error) Is(target error) bool { return e.kind != nil && e.kind == target }

// Unwrap returns the underlying cause, if any (for example a transport error).
func (e *Error) Unwrap() error { return e.err }

// ArgumentError is an invalid argument or client option, returned before any
// request is sent. It is not an [*Error].
type ArgumentError struct {
	Message string
}

func (e *ArgumentError) Error() string { return "deepl: invalid argument: " + e.Message }

func newArgumentError(msg string) *ArgumentError { return &ArgumentError{Message: msg} }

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

// statusError maps a non-success HTTP status to an [*Error] (B7). shouldRetry is
// decided by the caller, since creates and other requests differ (B4).
func statusError(status int, body []byte, shouldRetry bool) *Error {
	var kind error
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		kind = ErrAuthorization
	case http.StatusNotFound:
		kind = ErrNotFound
	case http.StatusTooManyRequests:
		kind = ErrTooManyRequests
	case 456:
		kind = ErrQuotaExceeded
	}
	return &Error{
		Message:        errorMessage(status, body),
		HTTPStatusCode: status,
		ShouldRetry:    shouldRetry,
		kind:           kind,
	}
}

// errorMessage extracts the API's message and detail from a JSON error body,
// falling back to the raw body, then to the status text.
func errorMessage(status int, body []byte) string {
	var parsed struct {
		Message *string `json:"message"`
		Detail  *string `json:"detail"`
	}
	var msg string
	if err := json.Unmarshal(body, &parsed); err == nil {
		var parts []string
		if parsed.Message != nil && *parsed.Message != "" {
			parts = append(parts, *parsed.Message)
		}
		if parsed.Detail != nil && *parsed.Detail != "" {
			parts = append(parts, *parsed.Detail)
		}
		msg = strings.Join(parts, ": ")
	} else {
		msg = strings.TrimSpace(string(body))
	}
	if msg == "" {
		msg = http.StatusText(status)
	}
	return truncateRunes(msg, maxErrorMessage)
}

func connectionError(msg string, shouldRetry bool, cause error) *Error {
	return &Error{Message: msg, ShouldRetry: shouldRetry, kind: ErrConnection, err: cause}
}

// decodeError is a success response whose body could not be parsed (B8).
func decodeError(status int, msg string) *Error {
	return &Error{Message: "failed to decode API response: " + msg, HTTPStatusCode: status}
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
