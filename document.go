package deepl

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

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
	// Glossary is a single glossary, by id ([GlossaryID]) or as a
	// [MultilingualGlossaryInfo]. Mutually exclusive with GlossaryIDs; requires
	// a source language.
	Glossary MultilingualGlossaryRef
	// GlossaryIDs are up to five glossaries, by id or object. Mutually
	// exclusive with Glossary; requires a source language.
	GlossaryIDs []MultilingualGlossaryRef
	// StyleRule is a style rule list, by id ([StyleRuleID]) or as a [StyleRuleInfo].
	StyleRule StyleRuleRef
	// StyleProfile is a style profile, by id ([StyleProfileID]) or as a
	// [StyleProfile].
	StyleProfile StyleProfileRef
	// TranslationMemory is a translation memory, by id ([TranslationMemoryID])
	// or as a [TranslationMemoryInfo].
	TranslationMemory TranslationMemoryRef
	// TranslationMemoryThreshold is the minimum match percentage (0..100) for a
	// translation-memory segment to apply. Requires TranslationMemory.
	TranslationMemoryThreshold *int
	// Timeout limits the wait between upload and download in
	// [Client.TranslateDocument]; nil waits without limit. It is not sent.
	Timeout *time.Duration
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
	// ExtraBodyParameters are added to the request body last and replace
	// fields with the same key. A nil value removes the field.
	ExtraBodyParameters map[string]any
}

// WaitOptions configure [Client.TranslateDocumentWaitUntilDone],
// [Client.WaitUntilTranslationMemoryJobDone] and
// [Client.ExportTranslationMemoryToFilepath].
type WaitOptions struct {
	// Timeout limits the wait; nil waits without limit. Zero or negative makes
	// one status request, then fails unless the document or job is done.
	Timeout *time.Duration
}

type documentKeyBody struct {
	DocumentKey string `json:"document_key"`
}

// TranslateDocument uploads the document at inputPath, waits until it is
// translated and downloads the result to outputPath, which must not exist.
// sourceLang "" lets DeepL detect the source language. See
// [TranslateDocumentOptions]; opts may be nil.
//
// A missing input file is an [*ArgumentError]. Every other failure is a
// [*DocumentTranslationError]: an existing or uncreatable outputPath (before
// any request), and any failure of the upload, the wait or the download. Its
// Handle is set once the upload succeeded, so the caller can resume with
// [Client.TranslateDocumentWaitUntilDone] and [Client.TranslateDocumentDownload]
// without uploading (and paying) again. A cancelled ctx is returned as
// ctx.Err(). On failure, the output file is removed.
func (c *Client) TranslateDocument(ctx context.Context, inputPath, outputPath, sourceLang, targetLang string, opts *TranslateDocumentOptions) (DocumentStatus, error) {
	if _, err := os.Stat(inputPath); errors.Is(err, fs.ErrNotExist) {
		return DocumentStatus{}, newArgumentError("input file does not exist: " + inputPath)
	}
	out, err := createOutputFile(outputPath)
	if err != nil {
		return DocumentStatus{}, newDocumentTranslationError(nil, err)
	}
	var handle *DocumentHandle
	fail := func(err error) (DocumentStatus, error) {
		_ = out.Close()
		_ = os.Remove(outputPath)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return DocumentStatus{}, ctxErr
		}
		return DocumentStatus{}, newDocumentTranslationError(handle, err)
	}

	h, err := c.TranslateDocumentUpload(ctx, inputPath, sourceLang, targetLang, opts)
	if err != nil {
		return fail(err)
	}
	handle = &h
	var wait *WaitOptions
	if opts != nil {
		wait = &WaitOptions{Timeout: opts.Timeout}
	}
	status, err := c.TranslateDocumentWaitUntilDone(ctx, h, wait)
	if err != nil {
		return fail(err)
	}
	if err := c.downloadToFile(ctx, documentResultRequest(h), out); err != nil {
		return fail(err)
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(outputPath)
		return DocumentStatus{}, newDocumentTranslationError(handle, err)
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
func (c *Client) TranslateDocumentUpload(ctx context.Context, inputPath, sourceLang, targetLang string, opts *TranslateDocumentOptions) (DocumentHandle, error) {
	fields, err := documentUploadFields(sourceLang, targetLang, opts)
	if err != nil {
		return DocumentHandle{}, err
	}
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
	return c.uploadDocument(ctx, f, filename, fields)
}

// TranslateDocumentUploadFromReader works like [Client.TranslateDocumentUpload]
// but reads the document from r. opts.Filename is required.
func (c *Client) TranslateDocumentUploadFromReader(ctx context.Context, r io.Reader, sourceLang, targetLang string, opts *TranslateDocumentOptions) (DocumentHandle, error) {
	fields, err := documentUploadFields(sourceLang, targetLang, opts)
	if err != nil {
		return DocumentHandle{}, err
	}
	if r == nil {
		return DocumentHandle{}, newArgumentError("document reader must not be nil")
	}
	if opts == nil || opts.Filename == "" {
		return DocumentHandle{}, newArgumentError("Filename must be set when uploading from a reader")
	}
	return c.uploadDocument(ctx, r, opts.Filename, fields)
}

// documentUploadFields checks the upload arguments (B17) and builds the
// multipart form fields, extras merged last (B9).
func documentUploadFields(sourceLang, targetLang string, o *TranslateDocumentOptions) ([]formField, error) {
	if targetLang == "" {
		return nil, newArgumentError("targetLang must not be empty")
	}
	if o == nil {
		o = &TranslateDocumentOptions{}
	}
	if err := checkResourceOptions(o.Glossary, o.GlossaryIDs, o.TranslationMemory, o.TranslationMemoryThreshold); err != nil {
		return nil, err
	}
	if (o.Glossary != nil || len(o.GlossaryIDs) > 0) && sourceLang == "" {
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
	if o.Glossary != nil {
		add("glossary_id", o.Glossary.multilingualGlossaryID())
	}
	if len(o.GlossaryIDs) > 0 {
		ids := make([]string, len(o.GlossaryIDs))
		for i, g := range o.GlossaryIDs {
			ids[i] = g.multilingualGlossaryID()
		}
		add("glossary_ids", strings.Join(ids, ","))
	}
	if o.StyleRule != nil {
		add("style_id", o.StyleRule.styleRuleID())
	}
	if o.StyleProfile != nil {
		add("style_profile_id", o.StyleProfile.styleProfileID())
	}
	if o.TranslationMemory != nil {
		add("translation_memory_id", o.TranslationMemory.translationMemoryID())
	}
	if o.TranslationMemoryThreshold != nil {
		add("translation_memory_threshold", strconv.Itoa(*o.TranslationMemoryThreshold))
	}
	add("output_format", o.OutputFormat)
	if o.EnableWatermark != nil {
		add("enable_watermark", strconv.FormatBool(*o.EnableWatermark))
	}
	return mergeFormFields(fields, o.ExtraBodyParameters), nil
}

func (c *Client) uploadDocument(ctx context.Context, content io.Reader, filename string, fields []formField) (DocumentHandle, error) {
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
	if err := c.doJSON(ctx, apiRequest{
		method: http.MethodPost, path: "/v2/document", body: body, contentType: contentType, create: true,
	}, &h); err != nil {
		return DocumentHandle{}, err
	}
	return h, nil
}

// TranslateDocumentGetStatus fetches the current status of a document
// translation.
func (c *Client) TranslateDocumentGetStatus(ctx context.Context, handle DocumentHandle) (DocumentStatus, error) {
	var st DocumentStatus
	if err := c.sendJSON(ctx, http.MethodPost, "/v2/document/"+escapePath(handle.DocumentID),
		documentKeyBody{DocumentKey: handle.DocumentKey}, nil, false, &st); err != nil {
		return DocumentStatus{}, err
	}
	if st.DocumentID == "" {
		st.DocumentID = handle.DocumentID
	}
	return st, nil
}

// TranslateDocumentWaitUntilDone polls the status every 5 seconds until the
// translation is done and returns that status. opts may be nil (no time limit).
//
// An [*Error] is returned when the translation fails (with the API's error
// message) or the timeout expires; the last sleep is cut so the wait never runs
// past the timeout. Unknown statuses keep polling. A cancelled ctx is returned
// as ctx.Err().
func (c *Client) TranslateDocumentWaitUntilDone(ctx context.Context, handle DocumentHandle, opts *WaitOptions) (DocumentStatus, error) {
	var deadline time.Time
	var timeout time.Duration
	limited := opts != nil && opts.Timeout != nil
	if limited {
		timeout = *opts.Timeout
		deadline = c.now().Add(timeout)
	}
	for {
		st, err := c.TranslateDocumentGetStatus(ctx, handle)
		if err != nil {
			return DocumentStatus{}, err
		}
		if !st.OK() {
			msg := "unknown error"
			if st.ErrorMessage != nil && *st.ErrorMessage != "" {
				msg = *st.ErrorMessage
			}
			return DocumentStatus{}, &Error{Message: "status error: " + msg}
		}
		if st.Done() {
			return st, nil
		}
		wait := pollInterval
		if limited {
			remaining := deadline.Sub(c.now())
			if remaining <= 0 {
				return DocumentStatus{}, &Error{Message: "document translation did not finish within " + timeout.String()}
			}
			wait = min(wait, remaining)
		}
		if err := c.sleep(ctx, wait); err != nil {
			return DocumentStatus{}, err
		}
	}
}

// TranslateDocumentDownload downloads a finished translation to outputPath,
// which must not exist. The file is created before any request; an existing or
// uncreatable path is the [*fs.PathError] from os. On failure the file is
// removed. A translation that is not done yet (HTTP 503, after retries) is an
// [*Error] matching [ErrDocumentNotReady]. A body cut off mid-download is
// retried from the start, within the retry budget.
func (c *Client) TranslateDocumentDownload(ctx context.Context, handle DocumentHandle, outputPath string) error {
	f, err := createOutputFile(outputPath)
	if err != nil {
		return err
	}
	err = c.downloadToFile(ctx, documentResultRequest(handle), f)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(outputPath)
	}
	return err
}

// downloadToFile downloads into f, truncating it before each retry of a cut-off
// body.
func (c *Client) downloadToFile(ctx context.Context, req apiRequest, f *os.File) error {
	return c.download(ctx, req, f, func() error {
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
func (c *Client) TranslateDocumentDownloadToWriter(ctx context.Context, handle DocumentHandle, w io.Writer) error {
	return c.download(ctx, documentResultRequest(handle), w, nil)
}

func documentResultRequest(handle DocumentHandle) apiRequest {
	payload, _ := encodeJSONBody(documentKeyBody{DocumentKey: handle.DocumentKey}, nil) // a string field cannot fail
	return apiRequest{
		method:           http.MethodPost,
		path:             "/v2/document/" + escapePath(handle.DocumentID) + "/result",
		body:             payload,
		contentType:      "application/json",
		documentDownload: true,
	}
}

// download streams the response of req to w. After a cut-off body it
// re-requests (B4) if reset is set (and succeeds) or nothing was written yet.
func (c *Client) download(ctx context.Context, req apiRequest, w io.Writer, reset func() error) error {
	st := c.newRetryState()
	for {
		resp, err := c.executeWith(ctx, req, true, st)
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
		again, sleepErr := c.retryLater(ctx, st)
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
