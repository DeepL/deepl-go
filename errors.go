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
	// ErrNotFound matches HTTP 404, and a glossary entries response without
	// the requested dictionary.
	ErrNotFound = errors.New("deepl: not found")
	// ErrTooManyRequests matches HTTP 429 after all retries.
	ErrTooManyRequests = errors.New("deepl: too many requests")
	// ErrQuotaExceeded matches HTTP 456: the character or document quota is used up.
	ErrQuotaExceeded = errors.New("deepl: quota exceeded")
	// ErrConnection matches a failure without an HTTP response: DNS, connect,
	// timeout, reset, unreachable host or network, TLS, or a proxy error answer.
	ErrConnection = errors.New("deepl: connection failed")
	// ErrDocumentNotReady matches HTTP 503 on a document download after all
	// retries: the translation is not done yet.
	ErrDocumentNotReady = errors.New("deepl: document not ready")
	// ErrDocumentTranslationFailed matches a document translation that reached
	// the error state.
	ErrDocumentTranslationFailed = errors.New("deepl: document translation failed")
	// ErrTranslationMemoryJobFailed matches a translation memory job that
	// reached the failed or expired state.
	ErrTranslationMemoryJobFailed = errors.New("deepl: translation memory job failed")
	// ErrExampleDocumentJobFailed matches an example document import job that
	// reached the failed or expired state.
	ErrExampleDocumentJobFailed = errors.New("deepl: example document job failed")
)

// Error is any failure the DeepL API or the connection to it produced, including
// a success response that could not be parsed. Match its kind with [errors.Is]
// against the Err* sentinels and read its fields with [errors.As]. The sentinels
// are only for matching: no function returns one by value.
//
// StatusCode is 0 when no response arrived, and when a 2xx response reports a
// failed document translation or translation memory job, or lacks the requested
// glossary dictionary. A 2xx response that cannot be decoded or used otherwise
// (wrong number of results, no usable download or upload URL) keeps its status.
type Error struct {
	// Message is the API's error message (truncated), or a description of the
	// connection or parsing failure.
	Message string
	// StatusCode is the HTTP status of the failed response. The type doc says
	// when it is 0.
	StatusCode int
	// ShouldRetry reports whether repeating the call could succeed.
	ShouldRetry bool

	kind error
	err  error
	// storage marks an error of a pre-signed storage transfer, which never
	// takes a kind from its status.
	storage bool
}

// Error returns the kind, the message and the HTTP status of the failure.
func (e *Error) Error() string {
	prefix := "deepl: error"
	if k := e.kindOf(); k != nil {
		prefix = k.Error()
	}
	msg := prefix
	if e.Message != "" {
		msg += ": " + e.Message
	}
	if e.StatusCode != 0 {
		msg += " (HTTP " + strconv.Itoa(e.StatusCode) + ")"
	}
	return msg
}

// Is reports whether target is the error's kind sentinel.
func (e *Error) Is(target error) bool {
	k := e.kindOf()
	return k != nil && k == target
}

// kindOf is the error's kind sentinel. An error built without one takes it from
// its StatusCode, so an [*Error]{StatusCode: 456} matches [ErrQuotaExceeded].
func (e *Error) kindOf() error {
	if e.kind != nil || e.storage {
		return e.kind
	}
	return kindForStatus(e.StatusCode)
}

// kindForStatus maps an HTTP status to its kind sentinel; nil when it has none.
func kindForStatus(status int) error {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrAuthorization
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusTooManyRequests:
		return ErrTooManyRequests
	case 456:
		return ErrQuotaExceeded
	}
	return nil
}

// Unwrap returns the underlying cause, if any (for example a transport error).
func (e *Error) Unwrap() error { return e.err }

// ArgumentError is an invalid argument or client option, returned before any
// request is sent. It is not an [*Error].
type ArgumentError struct {
	Message string
}

// Error returns the message of the invalid argument.
func (e *ArgumentError) Error() string { return "deepl: invalid argument: " + e.Message }

func newArgumentError(msg string) *ArgumentError { return &ArgumentError{Message: msg} }

// DocumentTranslationError is a failure of [Client.TranslateDocument] or
// [Client.TranslateDocumentFile] after the upload succeeded. Handle identifies the (already billed) document, so the
// caller can wait for and download the translation without uploading again.
// Every later failure is wrapped, a cancelled or expired ctx included;
// [errors.Is] and [errors.As] reach the cause through Unwrap.
type DocumentTranslationError struct {
	// Handle identifies the uploaded document.
	Handle DocumentHandle
	// Err is the cause.
	Err error
}

// Error returns the document id and the cause.
func (e *DocumentTranslationError) Error() string {
	return "deepl: document " + string(e.Handle.ID) + ": " + causeMessage(e.Err)
}

// Unwrap returns the cause.
func (e *DocumentTranslationError) Unwrap() error { return e.Err }

// TranslationMemoryJobError is a failure of
// [Client.ImportTranslationMemory], [Client.ImportTranslationMemoryFile],
// [Client.ExportTranslationMemory] and [Client.ExportTranslationMemoryFile]
// after the job was created. JobID
// identifies the job and Job is the last status fetched (nil before the first
// status request), so the caller can resume with
// [Client.WaitForTranslationMemoryJob] instead of starting over. Every
// later failure is wrapped, a cancelled or expired ctx included; [errors.Is]
// and [errors.As] reach the cause through Unwrap.
type TranslationMemoryJobError struct {
	// JobID identifies the job.
	JobID TranslationMemoryJobID
	// Job is the last status fetched, or nil before the first status request.
	Job *TranslationMemoryJob
	// Err is the cause.
	Err error
}

// Error returns the job id and the cause.
func (e *TranslationMemoryJobError) Error() string {
	return "deepl: translation memory job " + string(e.JobID) + ": " + causeMessage(e.Err)
}

// Unwrap returns the cause.
func (e *TranslationMemoryJobError) Unwrap() error { return e.Err }

// ExampleDocumentJobError is a failure of [Client.ImportExampleDocument] and
// [Client.ImportExampleDocumentFile] after the job was created. JobID
// identifies the job and Job is the last status fetched (nil before the first
// status request), so the caller can resume with
// [Client.WaitForExampleDocumentJob] instead of starting over. Every later
// failure is wrapped, a cancelled or expired ctx included; [errors.Is] and
// [errors.As] reach the cause through Unwrap.
type ExampleDocumentJobError struct {
	// JobID identifies the job.
	JobID ExampleDocumentJobID
	// Job is the last status fetched, or nil before the first status request.
	Job *ExampleDocumentJob
	// Err is the cause.
	Err error
}

// Error returns the job id and the cause.
func (e *ExampleDocumentJobError) Error() string {
	return "deepl: example document job " + string(e.JobID) + ": " + causeMessage(e.Err)
}

// Unwrap returns the cause.
func (e *ExampleDocumentJobError) Unwrap() error { return e.Err }

// causeMessage drops the cause's own "deepl: " prefix, which the wrapper's
// message already carries.
func causeMessage(err error) string {
	if err == nil {
		return "unknown error"
	}
	return strings.TrimPrefix(err.Error(), "deepl: ")
}

// statusError maps a non-success HTTP status to an [*Error]. shouldRetry is
// decided by the caller, since creates and other requests differ.
func statusError(status int, body []byte, shouldRetry bool) *Error {
	return &Error{
		Message:     errorMessage(status, body),
		StatusCode:  status,
		ShouldRetry: shouldRetry,
		kind:        kindForStatus(status),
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

// decodeError is a success response whose body could not be parsed.
func decodeError(status int, msg string) *Error {
	return &Error{Message: "failed to decode API response: " + msg, StatusCode: status}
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
