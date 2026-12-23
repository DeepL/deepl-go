package deepl

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// DocumentStatusCode is the lifecycle state of a document translation. Open
// enum: unknown values are kept, and polling continues on them.
type DocumentStatusCode string

const (
	// DocumentStatusCodeQueued means the document waits to be translated.
	DocumentStatusCodeQueued DocumentStatusCode = "queued"
	// DocumentStatusCodeTranslating means the translation is running.
	DocumentStatusCodeTranslating DocumentStatusCode = "translating"
	// DocumentStatusCodeDone means the translated document can be downloaded.
	DocumentStatusCodeDone DocumentStatusCode = "done"
	// DocumentStatusCodeError means the translation failed.
	DocumentStatusCodeError DocumentStatusCode = "error"
)

// DocumentHandle identifies an in-progress document translation. Both fields are
// needed to poll status or download the result.
//
// Key is a bearer credential (it authorizes downloading the translated
// document), so the String and GoString methods redact it: it never appears via
// fmt verbs, even though it is retained (exported) for recovery. ID stays
// visible.
type DocumentHandle struct {
	// ID identifies the document.
	ID DocumentID `json:"document_id"`
	// Key authorizes status and download requests for the document.
	Key string `json:"document_key"`
}

// String returns the handle with Key redacted.
func (h DocumentHandle) String() string {
	return fmt.Sprintf("DocumentHandle{ID:%q, Key:<redacted>}", h.ID)
}

// GoString returns the same redacted form as [DocumentHandle.String].
func (h DocumentHandle) GoString() string { return h.String() }

// LogValue redacts Key for [log/slog].
func (h DocumentHandle) LogValue() slog.Value {
	return slog.GroupValue(slog.String("document_id", string(h.ID)), slog.String("document_key", "[redacted]"))
}

// DocumentStatus is the status of a document translation.
type DocumentStatus struct {
	// ID identifies the document.
	ID DocumentID `json:"document_id"`
	// Status is the lifecycle state.
	Status DocumentStatusCode `json:"status"`
	// TimeRemaining is the estimated time to completion while translating, 0
	// when not reported.
	TimeRemaining time.Duration `json:"time_remaining"`
	// BilledCharacters is reported once the translation is done, 0 before.
	BilledCharacters int64 `json:"billed_characters"`
	// ErrorMessage is set when Status is [DocumentStatusCodeError].
	ErrorMessage string `json:"error_message"`
}

type documentStatusWire struct {
	ID               DocumentID         `json:"document_id"`
	Status           DocumentStatusCode `json:"status"`
	SecondsRemaining int                `json:"seconds_remaining"`
	BilledCharacters int64              `json:"billed_characters"`
	ErrorMessage     string             `json:"error_message"`
}

func (w documentStatusWire) status() DocumentStatus {
	return DocumentStatus{
		ID: w.ID, Status: w.Status, TimeRemaining: time.Duration(w.SecondsRemaining) * time.Second,
		BilledCharacters: w.BilledCharacters, ErrorMessage: w.ErrorMessage,
	}
}

// OK reports whether the translation has not failed: it is true for every state
// except error, including queued and translating. Use [DocumentStatus.Done] to
// test for a finished translation.
func (s DocumentStatus) OK() bool { return s.Status != DocumentStatusCodeError }

// Done reports whether the translation succeeded (Status is done).
func (s DocumentStatus) Done() bool { return s.Status == DocumentStatusCodeDone }

const (
	// maxUploadBytes is the largest document size the API documents for any
	// format and plan (100 MB, capped here at 100 MiB). It only guards memory, as uploads are
	// buffered for retries; the API enforces the limit of the format and plan.
	maxUploadBytes = 100 * 1024 * 1024
	// pollInterval is the wait between two status requests of a waiting helper.
	pollInterval = 5 * time.Second
)

// TranslateDocumentOptions are the optional parameters of
// [Client.TranslateDocument], [Client.TranslateDocumentFile] and the upload
// methods. Empty strings, nil slices and nil pointers are unset and not sent.
type TranslateDocumentOptions struct {
	// SourceLang is the language of the document; "" lets DeepL detect it.
	SourceLang string
	// GlossaryID is a single glossary. Mutually exclusive with GlossaryIDs;
	// requires SourceLang.
	GlossaryID GlossaryID
	// GlossaryIDs are up to five glossaries. Mutually exclusive with
	// GlossaryID; requires SourceLang.
	GlossaryIDs []GlossaryID
	// StyleRuleID is a style rule list.
	StyleRuleID StyleRuleID
	// StyleProfileID is a style profile.
	StyleProfileID StyleProfileID
	// TranslationMemoryID is a translation memory.
	TranslationMemoryID TranslationMemoryID
	// TranslationMemoryIDs are up to five translation memories. Each segment is
	// compared against all of them and the best match applies; the order sets
	// no priority. The API leaves out translation memories it cannot use,
	// without an error. Cannot be combined with TranslationMemoryID or
	// StyleProfileID; the API rejects that. An empty list is not sent.
	TranslationMemoryIDs []TranslationMemoryID
	// TranslationMemoryThreshold is the minimum match percentage (0..100) for a
	// translation-memory segment to apply, to every translation memory used.
	// Requires TranslationMemoryID or TranslationMemoryIDs.
	TranslationMemoryThreshold *int
	// CustomInstructions are up to ten natural-language instructions, of at
	// most 300 characters each, that customize the translation. Cannot be
	// combined with StyleProfileID; the API rejects that. An empty list is not
	// sent.
	CustomInstructions []string
	// Formality is the target-language formality.
	Formality Formality
	// OutputFormat is the file extension of the output format, e.g. "docx".
	OutputFormat string
	// EnableWatermark adds a watermark to the translated document.
	EnableWatermark *bool
}

type documentKeyBody struct {
	DocumentKey string `json:"document_key"`
}

// TranslateDocument uploads the document read from r, waits until it is
// translated and streams the result to w. filename is sent with the upload and
// DeepL infers the format from its extension. targetLang is required; see
// [TranslateDocumentOptions] for the rest, opts may be nil. The deadline of ctx
// bounds the whole call.
//
// It returns an [*ArgumentError] without sending a request for a nil r or w, an
// empty filename or targetLang, or invalid options. Once the upload succeeded,
// every failure is a [*DocumentTranslationError], ctx errors included. Its
// Handle lets the caller resume with [Client.WaitForDocument] and
// [Client.DownloadDocument] without uploading (and paying) again. The last
// status read is returned with the error. After a failure w may hold part of
// the result: a body cut off after bytes reached w is not retried.
func (c *Client) TranslateDocument(ctx context.Context, r io.Reader, filename string, w io.Writer, targetLang string, opts *TranslateDocumentOptions, reqOpts ...RequestOption) (DocumentStatus, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return DocumentStatus{}, err
	}
	fields, err := documentUploadFields(rc, targetLang, opts)
	if err != nil {
		return DocumentStatus{}, err
	}
	if w == nil {
		return DocumentStatus{}, newArgumentError("writer must not be nil")
	}
	return c.translateDocument(ctx, rc, r, filename, fields, func(rc *requestConfig, h DocumentHandle) error {
		return c.downloadDocument(ctx, rc, h, w)
	})
}

// TranslateDocumentFile uploads the document at inputPath, waits until it is
// translated and downloads the result to outputPath, which must not exist. The
// upload's filename is the base name of inputPath. See [TranslateDocumentOptions];
// opts may be nil. The deadline of ctx bounds the whole call.
//
// An input file that cannot be opened (a missing one included), and an
// existing or uncreatable outputPath, is the [*fs.PathError] from os, all before
// any request. Once the upload succeeded, every failure is a
// [*DocumentTranslationError], ctx errors included, and the last status read is
// returned with it. Its Handle lets the caller resume with
// [Client.WaitForDocument] and [Client.DownloadDocumentFile] without uploading
// (and paying) again. On failure, the output file is removed.
func (c *Client) TranslateDocumentFile(ctx context.Context, inputPath, outputPath, targetLang string, opts *TranslateDocumentOptions, reqOpts ...RequestOption) (DocumentStatus, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return DocumentStatus{}, err
	}
	fields, err := documentUploadFields(rc, targetLang, opts)
	if err != nil {
		return DocumentStatus{}, err
	}
	in, err := os.Open(inputPath)
	if err != nil {
		return DocumentStatus{}, err
	}
	defer func() { _ = in.Close() }()
	out, err := createOutputFile(outputPath)
	if err != nil {
		return DocumentStatus{}, err
	}
	status, err := c.translateDocument(ctx, rc, in, filepath.Base(inputPath), fields, func(rc *requestConfig, h DocumentHandle) error {
		err := c.downloadDocumentToFile(ctx, rc, h, out)
		if closeErr := out.Close(); err == nil {
			err = closeErr
		}
		return err
	})
	if err != nil {
		_ = out.Close()
		_ = os.Remove(outputPath)
	}
	return status, err
}

// translateDocument uploads r, waits for the translation and calls download
// with the config of the follow-up requests. Every error after the upload is
// wrapped with the handle.
func (c *Client) translateDocument(ctx context.Context, rc *requestConfig, r io.Reader, filename string, fields []formField, download func(*requestConfig, DocumentHandle) error) (DocumentStatus, error) {
	h, err := c.uploadDocument(ctx, rc, r, filename, fields)
	if err != nil {
		return DocumentStatus{}, err
	}
	// The extra body parameters belong to the upload only.
	rc = rc.withoutExtra()
	status, err := c.waitForDocument(ctx, rc, h)
	if err == nil {
		err = download(rc, h)
	}
	if err != nil {
		return status, &DocumentTranslationError{Handle: h, Err: err}
	}
	return status, nil
}

// UploadDocument uploads the document read from r for translation into
// targetLang and returns the [DocumentHandle] used to poll and download.
// filename is sent with the upload and DeepL infers the format from its
// extension. See [TranslateDocumentOptions]; opts may be nil.
//
// It returns an [*ArgumentError] without sending a request for a nil r, an
// empty filename or targetLang, GlossaryID together with GlossaryIDs, more than
// five GlossaryIDs, a glossary without SourceLang, or a TranslationMemoryThreshold
// without TranslationMemoryID or TranslationMemoryIDs, or outside 0..100. The document is buffered in
// memory so the request can be retried, and one larger than 100 MiB, the largest
// size the API accepts for any format, is an [*ArgumentError] too.
//
// DeepL bills on acceptance, so the upload is retried only on 429 and on
// failures before the request was sent.
func (c *Client) UploadDocument(ctx context.Context, r io.Reader, filename, targetLang string, opts *TranslateDocumentOptions, reqOpts ...RequestOption) (DocumentHandle, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return DocumentHandle{}, err
	}
	fields, err := documentUploadFields(rc, targetLang, opts)
	if err != nil {
		return DocumentHandle{}, err
	}
	return c.uploadDocument(ctx, rc, r, filename, fields)
}

// UploadDocumentFile works like [Client.UploadDocument] but reads the document
// from inputPath and sends its base name as the filename. An input file that
// cannot be opened (a missing one included) is the [*fs.PathError] from os.
func (c *Client) UploadDocumentFile(ctx context.Context, inputPath, targetLang string, opts *TranslateDocumentOptions, reqOpts ...RequestOption) (DocumentHandle, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return DocumentHandle{}, err
	}
	fields, err := documentUploadFields(rc, targetLang, opts)
	if err != nil {
		return DocumentHandle{}, err
	}
	f, err := os.Open(inputPath)
	if err != nil {
		return DocumentHandle{}, err
	}
	defer func() { _ = f.Close() }()
	return c.uploadDocument(ctx, rc, f, filepath.Base(inputPath), fields)
}

// documentUploadFields checks the upload arguments and builds the multipart
// form fields, with the call's extra body parameters merged last.
func documentUploadFields(rc *requestConfig, targetLang string, o *TranslateDocumentOptions) ([]formField, error) {
	if targetLang == "" {
		return nil, newArgumentError("targetLang must not be empty")
	}
	if o == nil {
		o = &TranslateDocumentOptions{}
	}
	if err := checkResourceOptions(o.GlossaryID, o.GlossaryIDs, o.TranslationMemoryThreshold,
		o.TranslationMemoryID != "" || len(o.TranslationMemoryIDs) > 0, "TranslationMemoryID or TranslationMemoryIDs"); err != nil {
		return nil, err
	}
	if (o.GlossaryID != "" || len(o.GlossaryIDs) > 0) && o.SourceLang == "" {
		return nil, newArgumentError("SourceLang is required when using a glossary")
	}
	fields := []formField{{name: "target_lang", value: targetLang}}
	add := func(name, value string) {
		if value != "" {
			fields = append(fields, formField{name: name, value: value})
		}
	}
	add("source_lang", o.SourceLang)
	add("formality", string(o.Formality))
	add("glossary_id", string(o.GlossaryID))
	if len(o.GlossaryIDs) > 0 {
		ids := make([]string, len(o.GlossaryIDs))
		for i, g := range o.GlossaryIDs {
			ids[i] = string(g)
		}
		add("glossary_ids", strings.Join(ids, ","))
	}
	add("style_id", string(o.StyleRuleID))
	add("style_profile_id", string(o.StyleProfileID))
	add("translation_memory_id", string(o.TranslationMemoryID))
	if len(o.TranslationMemoryIDs) > 0 {
		ids := make([]string, len(o.TranslationMemoryIDs))
		for i, tm := range o.TranslationMemoryIDs {
			ids[i] = string(tm)
		}
		add("translation_memory_ids", strings.Join(ids, ","))
	}
	if len(o.CustomInstructions) > 0 {
		b, err := json.Marshal(o.CustomInstructions)
		if err != nil {
			return nil, err
		}
		add("custom_instructions", string(b))
	}
	if o.TranslationMemoryThreshold != nil {
		add("translation_memory_threshold", strconv.Itoa(*o.TranslationMemoryThreshold))
	}
	add("output_format", o.OutputFormat)
	if o.EnableWatermark != nil {
		add("enable_watermark", strconv.FormatBool(*o.EnableWatermark))
	}
	return rc.formFields(fields), nil
}

func (c *Client) uploadDocument(ctx context.Context, rc *requestConfig, content io.Reader, filename string, fields []formField) (DocumentHandle, error) {
	if content == nil {
		return DocumentHandle{}, newArgumentError("reader must not be nil")
	}
	if err := validateMultipartFilename(filename); err != nil {
		return DocumentHandle{}, err
	}
	body, contentType, err := encodeMultipart(fields, multipartFile{
		field: "file", filename: filename, content: content, maxBytes: maxUploadBytes,
	})
	if err != nil {
		return DocumentHandle{}, err
	}
	var h DocumentHandle
	if err := c.doJSON(ctx, rc, apiRequest{
		method: http.MethodPost, path: "/v2/document", body: body, contentType: contentType, create: true,
	}, &h); err != nil {
		return DocumentHandle{}, err
	}
	return h, nil
}

// checkHandle rejects a handle without an ID or a Key.
func checkHandle(h DocumentHandle) error {
	if h.ID == "" || h.Key == "" {
		return newArgumentError("document handle must have an ID and a Key")
	}
	return nil
}

// GetDocumentStatus fetches the current status of a document translation. It
// returns an [*ArgumentError] without sending a request for a handle without an
// ID or a Key.
func (c *Client) GetDocumentStatus(ctx context.Context, handle DocumentHandle, reqOpts ...RequestOption) (DocumentStatus, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return DocumentStatus{}, err
	}
	if err := checkHandle(handle); err != nil {
		return DocumentStatus{}, err
	}
	return c.documentStatus(ctx, rc, handle)
}

func (c *Client) documentStatus(ctx context.Context, rc *requestConfig, handle DocumentHandle) (DocumentStatus, error) {
	var w documentStatusWire
	if err := c.sendJSON(ctx, rc, http.MethodPost, "/v2/document/"+escapePath(string(handle.ID)),
		documentKeyBody{DocumentKey: handle.Key}, false, &w); err != nil {
		return DocumentStatus{}, err
	}
	st := w.status()
	if st.ID == "" {
		st.ID = handle.ID
	}
	return st, nil
}

// WaitForDocument polls the status every 5 seconds until the
// translation is done and returns that status. Only ctx bounds the wait.
//
// A translation that fails is an [*Error] matching
// [ErrDocumentTranslationFailed] with the API's error message; the last status
// is returned alongside it. Unknown statuses keep polling. A cancelled or
// expired ctx is returned as ctx.Err(). [WithExtraBodyParameters] is added to
// every status poll. It returns an [*ArgumentError] without sending a request
// for a handle without an ID or a Key.
func (c *Client) WaitForDocument(ctx context.Context, handle DocumentHandle, reqOpts ...RequestOption) (DocumentStatus, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return DocumentStatus{}, err
	}
	if err := checkHandle(handle); err != nil {
		return DocumentStatus{}, err
	}
	return c.waitForDocument(ctx, rc, handle)
}

func (c *Client) waitForDocument(ctx context.Context, rc *requestConfig, handle DocumentHandle) (DocumentStatus, error) {
	var last DocumentStatus
	for {
		st, err := c.documentStatus(ctx, rc, handle)
		if err != nil {
			return last, err
		}
		last = st
		if !st.OK() {
			msg := st.ErrorMessage
			if msg == "" {
				msg = "unknown error"
			}
			return st, &Error{Message: msg, kind: ErrDocumentTranslationFailed}
		}
		if st.Done() {
			return st, nil
		}
		if err := c.sleep(ctx, pollInterval); err != nil {
			return last, err
		}
	}
}

// DownloadDocumentFile downloads a finished translation to outputPath,
// which must not exist. The file is created before any request; an existing or
// uncreatable path is the [*fs.PathError] from os. On failure the file is
// removed. A translation that is not done yet (HTTP 503, after retries) is an
// [*Error] matching [ErrDocumentNotReady]. A body cut off mid-download is
// retried from the start, within the retry budget.
func (c *Client) DownloadDocumentFile(ctx context.Context, handle DocumentHandle, outputPath string, reqOpts ...RequestOption) error {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return err
	}
	if err := checkHandle(handle); err != nil {
		return err
	}
	req, err := documentResultRequest(handle, rc)
	if err != nil {
		return err
	}
	f, err := createOutputFile(outputPath)
	if err != nil {
		return err
	}
	err = c.downloadToFile(ctx, rc, req, f)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(outputPath)
	}
	return err
}

// downloadDocumentToFile downloads the translated document into f.
func (c *Client) downloadDocumentToFile(ctx context.Context, rc *requestConfig, handle DocumentHandle, f *os.File) error {
	req, err := documentResultRequest(handle, rc)
	if err != nil {
		return err
	}
	return c.downloadToFile(ctx, rc, req, f)
}

// downloadToFile downloads into f, truncating it before each retry of a cut-off
// body.
func (c *Client) downloadToFile(ctx context.Context, rc *requestConfig, req apiRequest, f *os.File) error {
	return c.download(ctx, rc, req, f, func() error {
		if err := f.Truncate(0); err != nil {
			return err
		}
		_, err := f.Seek(0, io.SeekStart)
		return err
	})
}

// DownloadDocument works like [Client.DownloadDocumentFile] but streams the
// result to w with bounded memory. The per-attempt timeout is an idle timeout
// covering the wait for the response and each wait for more body data. A body cut off before anything was
// written to w is retried within the retry budget; once bytes reached w, the cut
// is returned as an [*Error] matching [ErrConnection].
func (c *Client) DownloadDocument(ctx context.Context, handle DocumentHandle, w io.Writer, reqOpts ...RequestOption) error {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return err
	}
	if err := checkHandle(handle); err != nil {
		return err
	}
	if w == nil {
		return newArgumentError("writer must not be nil")
	}
	return c.downloadDocument(ctx, rc, handle, w)
}

func (c *Client) downloadDocument(ctx context.Context, rc *requestConfig, handle DocumentHandle, w io.Writer) error {
	req, err := documentResultRequest(handle, rc)
	if err != nil {
		return err
	}
	return c.download(ctx, rc, req, w, nil)
}

func documentResultRequest(handle DocumentHandle, rc *requestConfig) (apiRequest, error) {
	payload, err := rc.jsonBody(documentKeyBody{DocumentKey: handle.Key})
	if err != nil {
		return apiRequest{}, newArgumentError("cannot encode request body: " + err.Error())
	}
	return apiRequest{
		method:           http.MethodPost,
		path:             "/v2/document/" + escapePath(string(handle.ID)) + "/result",
		body:             payload,
		contentType:      "application/json",
		documentDownload: true,
	}, nil
}

// download streams the response of req to w. After a cut-off body it
// re-requests if reset is set (and succeeds) or nothing was written yet.
func (c *Client) download(ctx context.Context, rc *requestConfig, req apiRequest, w io.Writer, reset func() error) error {
	st := c.newRetryState()
	for {
		resp, err := c.executeWith(ctx, rc, req, true, st)
		if err != nil {
			return err
		}
		ew := &errWriter{w: w}
		_, err = io.Copy(ew, resp.stream)
		_ = resp.stream.Close()
		if err == nil {
			return nil
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if ew.err != nil {
			return ew.err // the caller's writer failed, not the connection
		}
		cut := connectionError("download interrupted: "+stripURL(err).Error(), true, stripURL(err))
		if reset == nil && ew.written > 0 {
			return cut
		}
		again, sleepErr := c.retryLater(ctx, rc, st)
		if sleepErr != nil {
			return sleepErr
		}
		if !again {
			return cut
		}
		if reset != nil {
			if err := reset(); err != nil {
				return err
			}
		}
	}
}

// createOutputFile creates path, failing if it exists.
func createOutputFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
}

// errWriter records the error of the wrapped writer.
type errWriter struct {
	w       io.Writer
	err     error
	written int64
}

func (e *errWriter) Write(p []byte) (int, error) {
	n, err := e.w.Write(p)
	e.written += int64(n)
	if err != nil {
		e.err = err
	}
	return n, err
}
