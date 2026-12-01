package deepl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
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
	DocumentStatusCodeQueued      DocumentStatusCode = "queued"
	DocumentStatusCodeTranslating DocumentStatusCode = "translating"
	DocumentStatusCodeDone        DocumentStatusCode = "done"
	DocumentStatusCodeError       DocumentStatusCode = "error"
)

// DocumentHandle identifies an in-progress document translation. Both fields are
// needed to poll status or download the result.
//
// Key is a bearer credential (it authorizes downloading the translated
// document), so the String and GoString methods redact it: it never appears via
// fmt verbs, even though it is retained (exported) for recovery. ID stays
// visible.
type DocumentHandle struct {
	ID  string `json:"document_id"`
	Key string `json:"document_key"`
}

func (h DocumentHandle) String() string {
	return fmt.Sprintf("DocumentHandle{ID:%q, Key:<redacted>}", h.ID)
}

func (h DocumentHandle) GoString() string { return h.String() }

// DocumentStatus is the status of a document translation.
type DocumentStatus struct {
	// ID identifies the document.
	ID     string             `json:"document_id"`
	Status DocumentStatusCode `json:"status"`
	// SecondsRemaining is the estimated time to completion, when translating.
	SecondsRemaining *int `json:"seconds_remaining"`
	// BilledCharacters is present once done.
	BilledCharacters *int64 `json:"billed_characters"`
	// ErrorMessage is present when Status is DocumentStatusCodeError.
	ErrorMessage *string `json:"error_message"`
}

// OK reports whether the translation has not failed (Status is not error); it
// is also true while queued or translating.
func (s DocumentStatus) OK() bool { return s.Status != DocumentStatusCodeError }

// Done reports whether the translation succeeded (Status is done).
func (s DocumentStatus) Done() bool { return s.Status == DocumentStatusCodeDone }

const (
	// maxUploadBytes guards against exhausting memory on a huge or unbounded
	// input (e.g. /dev/zero): an upload larger than this is rejected.
	maxUploadBytes = 30 * 1024 * 1024
	// pollInterval is the wait between two status requests of a waiting helper.
	pollInterval = 5 * time.Second
)

// TranslateDocumentOptions are the optional parameters of
// [Client.TranslateDocument] and the upload methods. Empty strings, nil slices
// and nil pointers are unset and not sent.
type TranslateDocumentOptions struct {
	// GlossaryID is a single glossary. Mutually exclusive with GlossaryIDs;
	// requires a source language.
	GlossaryID GlossaryID
	// GlossaryIDs are up to five glossaries. Mutually exclusive with
	// GlossaryID; requires a source language.
	GlossaryIDs []GlossaryID
	// StyleRuleID is a style rule list.
	StyleRuleID StyleRuleID
	// StyleProfileID is a style profile.
	StyleProfileID StyleProfileID
	// TranslationMemoryID is a translation memory.
	TranslationMemoryID TranslationMemoryID
	// TranslationMemoryThreshold is the minimum match percentage (0..100) for a
	// translation-memory segment to apply. Requires TranslationMemoryID.
	TranslationMemoryThreshold *int
	// Formality is the target-language formality.
	Formality Formality
	// Filename is sent with the upload; DeepL infers the format from its
	// extension. It defaults to the input path's base name and is required by
	// [Client.TranslateDocumentUploadFromReader].
	Filename string
	// OutputFormat is the file extension of the output format, e.g. "docx".
	OutputFormat string
	// EnableWatermark adds a watermark to the translated document.
	EnableWatermark *bool
}

type documentKeyBody struct {
	DocumentKey string `json:"document_key"`
}

// TranslateDocument uploads the document at inputPath, waits until it is
// translated and downloads the result to outputPath, which must not exist.
// sourceLang "" lets DeepL detect the source language. See
// [TranslateDocumentOptions]; opts may be nil. The deadline of ctx bounds the
// whole call.
//
// A missing input file is an [*ArgumentError], and an existing or uncreatable
// outputPath is the [*fs.PathError] from os, both before any request. Once the
// upload succeeded, every failure is a [*DocumentTranslationError], ctx errors
// included. Its Handle lets the caller resume with
// [Client.TranslateDocumentWaitUntilDone] and [Client.TranslateDocumentDownload]
// without uploading (and paying) again. On failure, the output file is removed.
func (c *Client) TranslateDocument(ctx context.Context, inputPath, outputPath, sourceLang, targetLang string, opts *TranslateDocumentOptions, reqOpts ...RequestOption) (DocumentStatus, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return DocumentStatus{}, err
	}
	if _, err := os.Stat(inputPath); errors.Is(err, fs.ErrNotExist) {
		return DocumentStatus{}, newArgumentError("input file does not exist: " + inputPath)
	}
	fields, err := documentUploadFields(rc, sourceLang, targetLang, opts)
	if err != nil {
		return DocumentStatus{}, err
	}
	out, err := createOutputFile(outputPath)
	if err != nil {
		return DocumentStatus{}, err
	}
	remove := func() {
		_ = out.Close()
		_ = os.Remove(outputPath)
	}

	h, err := c.uploadDocumentFile(ctx, rc, inputPath, fields, opts)
	if err != nil {
		remove()
		return DocumentStatus{}, err
	}
	// The extra body parameters belong to the upload only.
	rc = rc.withoutExtra()
	fail := func(status DocumentStatus, err error) (DocumentStatus, error) {
		remove()
		return status, &DocumentTranslationError{Handle: h, Err: err}
	}
	status, err := c.waitForDocument(ctx, rc, h)
	if err != nil {
		return fail(status, err)
	}
	if err := c.downloadDocumentToFile(ctx, rc, h, out); err != nil {
		return fail(status, err)
	}
	if err := out.Close(); err != nil {
		return fail(status, err)
	}
	return status, nil
}

// TranslateDocumentUpload uploads the document at inputPath for translation
// into targetLang and returns the [DocumentHandle] used to poll and download.
// sourceLang "" lets DeepL detect the source language. See
// [TranslateDocumentOptions]; opts may be nil.
//
// It returns an [*ArgumentError] without sending a request for a missing input
// file, an empty targetLang, Glossary together with GlossaryIDs, more than five
// GlossaryIDs, a glossary without sourceLang, or a TranslationMemoryThreshold
// without TranslationMemory or outside 0..100. An input file that cannot be
// read is the [*fs.PathError] from os. Uploads are limited to 30 MiB.
//
// DeepL bills on acceptance, so the upload is retried only on 429 and on
// failures before the request was sent.
func (c *Client) TranslateDocumentUpload(ctx context.Context, inputPath, sourceLang, targetLang string, opts *TranslateDocumentOptions, reqOpts ...RequestOption) (DocumentHandle, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return DocumentHandle{}, err
	}
	fields, err := documentUploadFields(rc, sourceLang, targetLang, opts)
	if err != nil {
		return DocumentHandle{}, err
	}
	return c.uploadDocumentFile(ctx, rc, inputPath, fields, opts)
}

// uploadDocumentFile uploads the file at inputPath with the checked form fields.
func (c *Client) uploadDocumentFile(ctx context.Context, rc *requestConfig, inputPath string, fields []formField, opts *TranslateDocumentOptions) (DocumentHandle, error) {
	f, err := os.Open(inputPath)
	if errors.Is(err, fs.ErrNotExist) {
		return DocumentHandle{}, newArgumentError("input file does not exist: " + inputPath)
	}
	if err != nil {
		return DocumentHandle{}, err
	}
	defer func() { _ = f.Close() }()
	filename := filepath.Base(inputPath)
	if opts != nil && opts.Filename != "" {
		filename = opts.Filename
	}
	return c.uploadDocument(ctx, rc, f, filename, fields)
}

// TranslateDocumentUploadFromReader works like [Client.TranslateDocumentUpload]
// but reads the document from r. opts.Filename is required.
func (c *Client) TranslateDocumentUploadFromReader(ctx context.Context, r io.Reader, sourceLang, targetLang string, opts *TranslateDocumentOptions, reqOpts ...RequestOption) (DocumentHandle, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return DocumentHandle{}, err
	}
	fields, err := documentUploadFields(rc, sourceLang, targetLang, opts)
	if err != nil {
		return DocumentHandle{}, err
	}
	if r == nil {
		return DocumentHandle{}, newArgumentError("document reader must not be nil")
	}
	if opts == nil || opts.Filename == "" {
		return DocumentHandle{}, newArgumentError("Filename must be set when uploading from a reader")
	}
	return c.uploadDocument(ctx, rc, r, opts.Filename, fields)
}

// documentUploadFields checks the upload arguments and builds the multipart
// form fields, with the call's extra body parameters merged last.
func documentUploadFields(rc *requestConfig, sourceLang, targetLang string, o *TranslateDocumentOptions) ([]formField, error) {
	if targetLang == "" {
		return nil, newArgumentError("targetLang must not be empty")
	}
	if o == nil {
		o = &TranslateDocumentOptions{}
	}
	if err := checkResourceOptions(o.GlossaryID, o.GlossaryIDs, o.TranslationMemoryID, o.TranslationMemoryThreshold); err != nil {
		return nil, err
	}
	if (o.GlossaryID != "" || len(o.GlossaryIDs) > 0) && sourceLang == "" {
		return nil, newArgumentError("sourceLang is required when using a glossary")
	}
	fields := []formField{{name: "target_lang", value: targetLang}}
	add := func(name, value string) {
		if value != "" {
			fields = append(fields, formField{name: name, value: value})
		}
	}
	add("source_lang", sourceLang)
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

// TranslateDocumentGetStatus fetches the current status of a document
// translation.
func (c *Client) TranslateDocumentGetStatus(ctx context.Context, handle DocumentHandle, reqOpts ...RequestOption) (DocumentStatus, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return DocumentStatus{}, err
	}
	return c.documentStatus(ctx, rc, handle)
}

func (c *Client) documentStatus(ctx context.Context, rc *requestConfig, handle DocumentHandle) (DocumentStatus, error) {
	var st DocumentStatus
	if err := c.sendJSON(ctx, rc, http.MethodPost, "/v2/document/"+escapePath(handle.ID),
		documentKeyBody{DocumentKey: handle.Key}, false, &st); err != nil {
		return DocumentStatus{}, err
	}
	if st.ID == "" {
		st.ID = handle.ID
	}
	return st, nil
}

// TranslateDocumentWaitUntilDone polls the status every 5 seconds until the
// translation is done and returns that status. Only ctx bounds the wait.
//
// A translation that fails is an [*Error] matching
// [ErrDocumentTranslationFailed] with the API's error message; the last status
// is returned alongside it. Unknown statuses keep polling. A cancelled or
// expired ctx is returned as ctx.Err().
func (c *Client) TranslateDocumentWaitUntilDone(ctx context.Context, handle DocumentHandle, reqOpts ...RequestOption) (DocumentStatus, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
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
			msg := "unknown error"
			if st.ErrorMessage != nil && *st.ErrorMessage != "" {
				msg = *st.ErrorMessage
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

// TranslateDocumentDownload downloads a finished translation to outputPath,
// which must not exist. The file is created before any request; an existing or
// uncreatable path is the [*fs.PathError] from os. On failure the file is
// removed. A translation that is not done yet (HTTP 503, after retries) is an
// [*Error] matching [ErrDocumentNotReady]. A body cut off mid-download is
// retried from the start, within the retry budget.
func (c *Client) TranslateDocumentDownload(ctx context.Context, handle DocumentHandle, outputPath string, reqOpts ...RequestOption) error {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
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

// TranslateDocumentDownloadToWriter works like [Client.TranslateDocumentDownload]
// but streams the result to w with bounded memory. The per-attempt timeout
// covers the time until the response starts, not the body copy. A body cut off
// before anything was written to w is retried within the retry budget; once
// bytes reached w, the cut is returned as an [*Error] matching [ErrConnection].
func (c *Client) TranslateDocumentDownloadToWriter(ctx context.Context, handle DocumentHandle, w io.Writer, reqOpts ...RequestOption) error {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return err
	}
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
		path:             "/v2/document/" + escapePath(handle.ID) + "/result",
		body:             payload,
		contentType:      "application/json",
		documentDownload: true,
	}, nil
}

// download streams the response of req to w. After a cut-off body it
// re-requests (B4) if reset is set (and succeeds) or nothing was written yet.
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
