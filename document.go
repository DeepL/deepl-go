package deepl

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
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

// DocumentUpload is the input to [Client.UploadDocument]. Content is streamed,
// not buffered whole, and is rejected past maxUploadBytes.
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
// This is never retried: DeepL bills on acceptance, so a retried upload could
// double-bill. The request is issued with a single attempt.
func (c *Client) UploadDocument(ctx context.Context, up DocumentUpload) (DocumentHandle, error) {
	if err := validateMultipartFilename(up.Filename); err != nil {
		return DocumentHandle{}, err
	}
	if up.Content == nil {
		return DocumentHandle{}, newConfigError("document content reader must not be nil")
	}

	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		// Closing the pipe with the (possibly nil) error propagates both success
		// and failure to the reader side consumed by the HTTP client.
		pw.CloseWithError(writeUploadParts(mw, up))
	}()

	req, err := c.newRequest(ctx, http.MethodPost, c.baseURL+"/v2/document", pr)
	if err != nil {
		return DocumentHandle{}, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return DocumentHandle{}, newNetworkError(err)
	}
	defer drainAndClose(resp)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return DocumentHandle{}, mapStatus(resp.StatusCode, readErrorBody(resp.Body, maxErrorBodyRead))
	}
	b, err := readBytesCapped(resp.Body, maxJSONBody)
	if err != nil {
		return DocumentHandle{}, err
	}
	var h DocumentHandle
	if err := json.Unmarshal(b, &h); err != nil {
		return DocumentHandle{}, newDecodeError(err.Error())
	}
	return h, nil
}

// writeUploadParts streams the form fields and file into mw, bounding the file
// at maxUploadBytes so an unbounded source is rejected rather than streamed
// forever. It closes mw (writing the trailer) on success.
func writeUploadParts(mw *multipart.Writer, up DocumentUpload) error {
	if err := mw.WriteField("target_lang", up.TargetLang); err != nil {
		return err
	}
	if up.SourceLang != "" {
		if err := mw.WriteField("source_lang", up.SourceLang); err != nil {
			return err
		}
	}
	if up.Formality != "" {
		if err := mw.WriteField("formality", string(up.Formality)); err != nil {
			return err
		}
	}
	part, err := mw.CreateFormFile("file", up.Filename)
	if err != nil {
		return err
	}
	n, err := io.CopyN(part, up.Content, maxUploadBytes+1)
	if err != nil && err != io.EOF {
		return err
	}
	if n > maxUploadBytes {
		return newConfigError("document exceeds the upload size limit")
	}
	return mw.Close()
}

// GetDocumentStatus fetches the current status of a document translation. It is
// retried on 429/5xx (status polling is idempotent).
func (c *Client) GetDocumentStatus(ctx context.Context, handle DocumentHandle) (DocumentStatus, error) {
	var st DocumentStatus
	if err := c.sendJSON(ctx, http.MethodPost, "/v2/document/"+handle.DocumentID,
		documentKeyBody{DocumentKey: handle.DocumentKey}, &st); err != nil {
		return DocumentStatus{}, err
	}
	return st, nil
}

// DownloadDocument streams a finished translation to w, one chunk at a time so
// even large results download with bounded memory. The download is idempotent
// (it does not re-bill), so a transient 429/5xx is retried.
func (c *Client) DownloadDocument(ctx context.Context, handle DocumentHandle, w io.Writer) error {
	payload, err := json.Marshal(documentKeyBody{DocumentKey: handle.DocumentKey})
	if err != nil {
		return newConfigError(err.Error())
	}
	fullURL := c.baseURL + "/v2/document/" + handle.DocumentID + "/result"
	resp, err := c.execute(ctx, func() (*http.Request, error) {
		req, err := c.newRequest(ctx, http.MethodPost, fullURL, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		return req, nil
	}, true)
	if err != nil {
		return err
	}
	defer drainAndClose(resp)
	if _, err := io.Copy(w, resp.Body); err != nil {
		return newNetworkError(err)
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
		return DocumentStatus{}, newConfigError("document exceeds the upload size limit")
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
	pollCtx, cancel := context.WithTimeout(ctx, pollWallClock)
	defer cancel()

	var waited time.Duration
	for {
		st, err := c.GetDocumentStatus(pollCtx, handle)
		if err != nil {
			return DocumentStatus{}, &DocumentError{
				Handle:  handle,
				Message: "polling document status failed: " + err.Error(),
				err:     err,
			}
		}
		switch st.Status {
		case DocStatusDone:
			return st, nil
		case DocStatusError:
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
				return DocumentStatus{}, &DocumentError{
					Handle:  handle,
					Message: "polling interrupted: " + err.Error(),
					err:     err,
				}
			}
			waited += wait
		}
	}
}
