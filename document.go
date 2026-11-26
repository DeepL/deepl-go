package deepl

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Document polling and upload bounds.
const (
	// maxUploadBytes guards against exhausting memory on a huge or unbounded
	// input (e.g. /dev/zero): an upload larger than this is rejected.
	maxUploadBytes = 30 * 1024 * 1024
	// pollMinInterval and pollMaxInterval clamp the inter-poll wait; the API's
	// seconds_remaining hint is honored within these bounds.
	pollMinInterval = 5 * time.Second
	pollMaxInterval = 30 * time.Second
	// pollSleepBudget bounds the accumulated inter-poll sleep.
	pollSleepBudget = 5 * time.Minute
	// pollWallClock is a real wall-clock ceiling over the whole poll loop,
	// independent of the sleep budget — it includes network latency and per-call
	// retry sleeps, so a slow or adversarial server cannot hold the caller open.
	pollWallClock = 10 * time.Minute
)

// DocumentUpload is the input to [Client.UploadDocument]. Content is buffered so
// the upload can be re-sent, and is rejected past the 30 MiB upload limit.
type DocumentUpload struct {
	// Filename is sent in the multipart file part; DeepL infers the format from
	// its extension. It must not contain CR, LF, NUL, or a double-quote.
	Filename string
	// Content is the document bytes, read as a stream.
	Content io.Reader
	// TargetLang is the target language (e.g. "DE").
	TargetLang string
	// SourceLang is the optional source language (otherwise auto-detected).
	SourceLang string
	// Formality is the optional formality.
	Formality Formality
}

// DocumentOption configures [Client.TranslateDocumentFromFile].
type DocumentOption func(*DocumentUpload)

// WithDocumentSourceLang sets the source language for a document translation.
func WithDocumentSourceLang(lang string) DocumentOption {
	return func(u *DocumentUpload) { u.SourceLang = lang }
}

// WithDocumentFormality sets the formality for a document translation.
func WithDocumentFormality(f Formality) DocumentOption {
	return func(u *DocumentUpload) { u.Formality = f }
}

type documentKeyBody struct {
	DocumentKey string `json:"document_key"`
}

// UploadDocument uploads a document for translation, returning the
// [DocumentHandle] used to poll and download.
//
// DeepL bills on acceptance, so as a create the upload is retried only on 429 and
// on failures before the request was sent. The content is buffered (up to the
// upload size limit) so such a retry can re-send it.
func (c *Client) UploadDocument(ctx context.Context, up DocumentUpload) (DocumentHandle, error) {
	if err := validateMultipartFilename(up.Filename); err != nil {
		return DocumentHandle{}, err
	}
	if up.Content == nil {
		return DocumentHandle{}, newArgumentError("document content reader must not be nil")
	}
	fields := []formField{{name: "target_lang", value: up.TargetLang}}
	if up.SourceLang != "" {
		fields = append(fields, formField{name: "source_lang", value: up.SourceLang})
	}
	if up.Formality != "" {
		fields = append(fields, formField{name: "formality", value: string(up.Formality)})
	}
	body, contentType, err := encodeMultipart(mergeFormFields(fields, nil), multipartFile{
		field: "file", filename: up.Filename, content: up.Content, maxBytes: maxUploadBytes,
	})
	if err != nil {
		var ae *ArgumentError
		if errors.As(err, &ae) {
			return DocumentHandle{}, ae
		}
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

// GetDocumentStatus fetches the current status of a document translation.
func (c *Client) GetDocumentStatus(ctx context.Context, handle DocumentHandle) (DocumentStatus, error) {
	var st DocumentStatus
	if err := c.sendJSON(ctx, http.MethodPost, "/v2/document/"+escapePath(handle.DocumentID),
		documentKeyBody{DocumentKey: handle.DocumentKey}, nil, false, &st); err != nil {
		return DocumentStatus{}, err
	}
	return st, nil
}

// DownloadDocument streams a finished translation to w, one chunk at a time so
// even large results download with bounded memory. Failures before the body
// starts are retried; the timeout does not cover the body copy.
func (c *Client) DownloadDocument(ctx context.Context, handle DocumentHandle, w io.Writer) error {
	payload, err := encodeJSONBody(documentKeyBody{DocumentKey: handle.DocumentKey}, nil)
	if err != nil {
		return newArgumentError(err.Error())
	}
	resp, err := c.execute(ctx, apiRequest{
		method:      http.MethodPost,
		path:        "/v2/document/" + escapePath(handle.DocumentID) + "/result",
		body:        payload,
		contentType: "application/json",
	}, true)
	if err != nil {
		return err
	}
	defer func() { _ = resp.stream.Close() }()
	if _, err := io.Copy(w, resp.stream); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		return connectionError("document download interrupted: "+stripURL(err).Error(), true, stripURL(err))
	}
	return nil
}

// DownloadDocumentToFile downloads a finished translation to path. Bytes are
// streamed to a temporary "<path>.part" file and atomically renamed on success;
// on any failure the partial file is removed, so path is never left truncated.
func (c *Client) DownloadDocumentToFile(ctx context.Context, handle DocumentHandle, path string) error {
	tmp := path + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	streamErr := c.DownloadDocument(ctx, handle, f)
	closeErr := f.Close()
	if streamErr != nil || closeErr != nil {
		_ = os.Remove(tmp)
		if streamErr != nil {
			return streamErr
		}
		return closeErr
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// TranslateDocumentFromFile reads inputPath, uploads it, polls to completion, and
// streams the result to outputPath. On a download failure the returned
// [*DocumentError] carries the handle, so a caller can re-poll/re-download
// without re-uploading (re-billing).
func (c *Client) TranslateDocumentFromFile(ctx context.Context, inputPath, outputPath, targetLang string, opts ...DocumentOption) (DocumentStatus, error) {
	fi, err := os.Stat(inputPath)
	if err != nil {
		return DocumentStatus{}, err
	}
	if fi.Size() > maxUploadBytes {
		return DocumentStatus{}, newArgumentError("document exceeds the upload size limit")
	}
	f, err := os.Open(inputPath)
	if err != nil {
		return DocumentStatus{}, err
	}
	defer func() { _ = f.Close() }()

	up := DocumentUpload{Filename: filepath.Base(inputPath), Content: f, TargetLang: targetLang}
	for _, opt := range opts {
		opt(&up)
	}

	handle, err := c.UploadDocument(ctx, up)
	if err != nil {
		return DocumentStatus{}, err
	}
	status, err := c.pollDocument(ctx, handle)
	if err != nil {
		return DocumentStatus{}, err
	}
	// The translation is billed now; if the download fails, carry the handle so
	// the caller can re-download without re-uploading.
	if err := c.DownloadDocumentToFile(ctx, handle, outputPath); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return DocumentStatus{}, ctxErr
		}
		return DocumentStatus{}, &DocumentError{
			Handle:  handle,
			Message: "translation completed but result download failed: " + err.Error(),
			err:     err,
		}
	}
	return status, nil
}

// pollDocument polls until the translation is done or errors. It is bounded two
// ways: an accumulated inter-poll sleep budget and a real wall-clock deadline
// over the whole loop. Failures carry the handle for recovery.
func (c *Client) pollDocument(ctx context.Context, handle DocumentHandle) (DocumentStatus, error) {
	pollCtx, cancel := context.WithTimeout(ctx, c.pollTimeLimit)
	defer cancel()
	// fail returns the caller's ctx error unwrapped, and the internal time limit
	// as its own error rather than as context.DeadlineExceeded.
	fail := func(msg string, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if pollCtx.Err() != nil {
			return &DocumentError{Handle: handle, Message: "document translation did not finish within the poll time limit"}
		}
		return &DocumentError{Handle: handle, Message: msg + err.Error(), err: err}
	}

	var waited time.Duration
	for {
		st, err := c.GetDocumentStatus(pollCtx, handle)
		if err != nil {
			return DocumentStatus{}, fail("polling document status failed: ", err)
		}
		switch st.Status {
		case DocumentStatusCodeDone:
			return st, nil
		case DocumentStatusCodeError:
			msg := "document translation failed"
			if st.ErrorMessage != nil {
				msg = *st.ErrorMessage
			}
			return DocumentStatus{}, &DocumentError{Handle: handle, Message: msg}
		default:
			wait := pollMinInterval
			if st.SecondsRemaining != nil {
				wait = time.Duration(*st.SecondsRemaining) * time.Second
			}
			if wait < pollMinInterval {
				wait = pollMinInterval
			}
			if wait > pollMaxInterval {
				wait = pollMaxInterval
			}
			if waited+wait > pollSleepBudget {
				return DocumentStatus{}, &DocumentError{
					Handle:  handle,
					Message: "document translation did not finish within the poll budget",
				}
			}
			if err := c.sleep(pollCtx, wait); err != nil {
				return DocumentStatus{}, fail("polling interrupted: ", err)
			}
			waited += wait
		}
	}
}
