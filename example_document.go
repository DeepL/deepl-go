package deepl

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"time"
)

// ExampleDocument describes an example document. Only fully imported example
// documents exist; their content cannot be retrieved.
type ExampleDocument struct {
	ID   ExampleDocumentID `json:"example_document_id"`
	Name string            `json:"name"`
	// SourceLang is the language the example document is written in, detected
	// during the import; the example document applies to translations into
	// this language.
	SourceLang string `json:"source_language"`
	// CreationTime is the zero time when absent.
	CreationTime time.Time `json:"creation_time"`
}

// ExampleDocumentsPage is one page of [Client.ListExampleDocuments].
type ExampleDocumentsPage struct {
	ExampleDocuments []ExampleDocument `json:"example_documents"`
	// TotalCount is the number of example documents the account has, over all
	// pages.
	TotalCount int `json:"total_count"`
}

// ListExampleDocumentsOptions are the optional parameters of
// [Client.ListExampleDocuments]. Unset fields are not sent.
type ListExampleDocumentsOptions struct {
	// Page is the 0-based page; 0 is not sent and is the API default.
	Page int
	// PageSize is the number of example documents per page; 0 is not sent and
	// the API defaults to 10 and caps it at 100.
	PageSize int
}

// ExampleDocumentImport is an import job created by
// [Client.CreateExampleDocumentImport]. Upload the file to UploadURL, then
// poll the job with [Client.GetExampleDocumentJob];
// [Client.UploadExampleDocumentImport] does the upload.
type ExampleDocumentImport struct {
	JobID ExampleDocumentJobID `json:"job_id"`
	// UploadURL is a pre-signed storage URL; no DeepL auth header is sent to it.
	UploadURL string `json:"upload_url"`
	// ExpiresAt is when UploadURL stops accepting uploads; the zero time when
	// absent.
	ExpiresAt time.Time `json:"expires_at"`
}

// CreateExampleDocumentImportOptions are the optional parameters of
// [Client.CreateExampleDocumentImport]. Unset fields are not sent.
type CreateExampleDocumentImportOptions struct {
	// ContentType is the file's content type; "" is not sent. The extension of
	// the filename decides how the file is read.
	ContentType string
	// DisplayName is the name of the new example document; "" is not sent and
	// the API names it after the file.
	DisplayName string
}

// ExampleDocumentJobStatus is the status of an [ExampleDocumentJob]. Open
// enum: other values are kept as returned.
type ExampleDocumentJobStatus string

const (
	ExampleDocumentJobStatusAwaitingInput ExampleDocumentJobStatus = "awaiting_input"
	ExampleDocumentJobStatusProcessing    ExampleDocumentJobStatus = "processing"
	ExampleDocumentJobStatusCompleted     ExampleDocumentJobStatus = "completed"
	ExampleDocumentJobStatusFailed        ExampleDocumentJobStatus = "failed"
	ExampleDocumentJobStatusExpired       ExampleDocumentJobStatus = "expired"
)

// ExampleDocumentJob is an example document import job, from
// [Client.GetExampleDocumentJob]. The API reports the outcome in a one-entry
// results array and the parameters, source_file, status_metadata and error in
// nested objects; all of it is flattened into the job. Absent optional fields
// are zero.
type ExampleDocumentJob struct {
	ID ExampleDocumentJobID `json:"job_id"`
	// Operation is "import".
	Operation string `json:"operation"`
	// Product is "example_document".
	Product      string    `json:"product"`
	CreationTime time.Time `json:"creation_time"`
	UpdatedTime  time.Time `json:"updated_time"`
	// Status is the state of the job; see [ExampleDocumentJob.Done].
	Status ExampleDocumentJobStatus `json:"status"`
	// ExampleDocumentID is the new example document once the job is
	// completed; "" before.
	ExampleDocumentID ExampleDocumentID `json:"example_document_id"`
	// DisplayName is the name the import gives the new example document.
	DisplayName string `json:"display_name"`
	// SourceContentType is the declared content type of the imported file.
	SourceContentType string `json:"source_content_type"`
	// SourceContentLength is the declared size of the imported file.
	SourceContentLength int64 `json:"source_content_length"`
	// RequiredAction tells what the job waits for, e.g. the upload.
	RequiredAction string `json:"required_action"`
	// ErrorMessage is the reason of a failed job.
	ErrorMessage string `json:"error_message"`
	// SkippedChunkCount is the number of chunks the import skipped. A
	// non-zero count does not mean the import failed.
	SkippedChunkCount int64 `json:"skipped_chunk_count"`
}

// Done reports whether the job succeeded (its status is completed).
func (j ExampleDocumentJob) Done() bool {
	return j.Status == ExampleDocumentJobStatusCompleted
}

type exampleDocumentJobWire struct {
	JobID        ExampleDocumentJobID `json:"job_id"`
	Operation    string               `json:"operation"`
	Product      string               `json:"product"`
	CreationTime time.Time            `json:"creation_time"`
	UpdatedTime  time.Time            `json:"updated_time"`
	SourceFile   *struct {
		ContentType   string `json:"content_type"`
		ContentLength int64  `json:"content_length"`
	} `json:"source_file"`
	Parameters *struct {
		DisplayName string `json:"display_name"`
	} `json:"parameters"`
	Results []struct {
		Status         ExampleDocumentJobStatus `json:"status"`
		StatusMetadata *struct {
			RequiredAction string `json:"required_action"`
		} `json:"status_metadata"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
		ExampleDocumentID ExampleDocumentID `json:"example_document_id"`
		SkippedChunkCount int64             `json:"skipped_chunk_count"`
	} `json:"results"`
}

// job flattens the API's nested job object.
func (w exampleDocumentJobWire) job() ExampleDocumentJob {
	j := ExampleDocumentJob{
		ID:           w.JobID,
		Operation:    w.Operation,
		Product:      w.Product,
		CreationTime: w.CreationTime,
		UpdatedTime:  w.UpdatedTime,
	}
	if w.SourceFile != nil {
		j.SourceContentType = w.SourceFile.ContentType
		j.SourceContentLength = w.SourceFile.ContentLength
	}
	if w.Parameters != nil {
		j.DisplayName = w.Parameters.DisplayName
	}
	if len(w.Results) > 0 {
		r := w.Results[0]
		j.Status = r.Status
		j.ExampleDocumentID = r.ExampleDocumentID
		j.SkippedChunkCount = r.SkippedChunkCount
		if r.StatusMetadata != nil {
			j.RequiredAction = r.StatusMetadata.RequiredAction
		}
		if r.Error != nil {
			j.ErrorMessage = r.Error.Message
		}
	}
	return j
}

// exampleDocumentPath returns the example document's URL path, or an
// [*ArgumentError] for an empty id.
func exampleDocumentPath(id ExampleDocumentID) (string, error) {
	if id == "" {
		return "", newArgumentError("example document id must not be empty")
	}
	return "/v3/example_documents/" + escapePath(string(id)), nil
}

// ListExampleDocuments returns one page of the account's example documents,
// newest first (see [ListExampleDocumentsOptions]; nil for the API's
// defaults).
func (c *Client) ListExampleDocuments(ctx context.Context, opts *ListExampleDocumentsOptions, reqOpts ...RequestOption) (ExampleDocumentsPage, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return ExampleDocumentsPage{}, err
	}
	q := url.Values{}
	if opts != nil {
		if opts.Page != 0 {
			q.Set("page", strconv.Itoa(opts.Page))
		}
		if opts.PageSize != 0 {
			q.Set("page_size", strconv.Itoa(opts.PageSize))
		}
	}
	var page ExampleDocumentsPage
	if err := c.get(ctx, rc, "/v3/example_documents", q, &page); err != nil {
		return ExampleDocumentsPage{}, err
	}
	return page, nil
}

// GetExampleDocument fetches an example document. A missing one matches
// [ErrNotFound]. It returns an [*ArgumentError] without sending a request for
// an empty, "." or ".." id.
func (c *Client) GetExampleDocument(ctx context.Context, id ExampleDocumentID, reqOpts ...RequestOption) (ExampleDocument, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return ExampleDocument{}, err
	}
	path, err := exampleDocumentPath(id)
	if err != nil {
		return ExampleDocument{}, err
	}
	var doc ExampleDocument
	if err := c.get(ctx, rc, path, nil, &doc); err != nil {
		return ExampleDocument{}, err
	}
	return doc, nil
}

// DeleteExampleDocument deletes an example document; deleting an already
// deleted one succeeds. It returns an [*ArgumentError] without sending a
// request for an empty, "." or ".." id.
func (c *Client) DeleteExampleDocument(ctx context.Context, id ExampleDocumentID, reqOpts ...RequestOption) error {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return err
	}
	path, err := exampleDocumentPath(id)
	if err != nil {
		return err
	}
	return c.del(ctx, rc, path, nil)
}

// CreateExampleDocumentImport creates an import job for a new example
// document from a file of contentLength bytes; the extension of filename
// selects how the file is read. The file itself is uploaded to the returned
// UploadURL, see [Client.UploadExampleDocumentImport]; the job then processes
// it, and [Client.GetExampleDocumentJob] reports the outcome. An account at
// its example document limit gets an error matching [ErrQuotaExceeded]. As a
// create, it is retried only on 429 and on failures before the request was
// sent.
//
// It returns an [*ArgumentError] without sending a request for an empty
// filename or a contentLength that is not positive.
func (c *Client) CreateExampleDocumentImport(ctx context.Context, filename string, contentLength int64, opts *CreateExampleDocumentImportOptions, reqOpts ...RequestOption) (ExampleDocumentImport, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return ExampleDocumentImport{}, err
	}
	return c.createExampleDocumentImport(ctx, rc, filename, contentLength, opts)
}

func (c *Client) createExampleDocumentImport(ctx context.Context, rc *requestConfig, filename string, contentLength int64, opts *CreateExampleDocumentImportOptions) (ExampleDocumentImport, error) {
	if filename == "" {
		return ExampleDocumentImport{}, newArgumentError("filename must not be empty")
	}
	if contentLength <= 0 {
		return ExampleDocumentImport{}, newArgumentError("contentLength must be greater than 0")
	}
	var o CreateExampleDocumentImportOptions
	if opts != nil {
		o = *opts
	}
	type sourceFile struct {
		FileName      string `json:"file_name"`
		ContentType   string `json:"content_type,omitempty"`
		ContentLength int64  `json:"content_length"`
	}
	type parameters struct {
		DisplayName string `json:"display_name"`
	}
	body := struct {
		SourceFile sourceFile  `json:"source_file"`
		Parameters *parameters `json:"parameters,omitempty"`
	}{SourceFile: sourceFile{FileName: filename, ContentType: o.ContentType, ContentLength: contentLength}}
	if o.DisplayName != "" {
		body.Parameters = &parameters{DisplayName: o.DisplayName}
	}
	var imp ExampleDocumentImport
	if err := c.sendJSON(ctx, rc, http.MethodPost, "/v3/example_documents/import", body, true, &imp); err != nil {
		return ExampleDocumentImport{}, err
	}
	return imp, nil
}

// GetExampleDocumentJob fetches the status of an example document import job.
// It returns an [*ArgumentError] without sending a request for an empty, "."
// or ".." id.
func (c *Client) GetExampleDocumentJob(ctx context.Context, id ExampleDocumentJobID, reqOpts ...RequestOption) (ExampleDocumentJob, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return ExampleDocumentJob{}, err
	}
	return c.exampleDocumentJob(ctx, rc, id)
}

func (c *Client) exampleDocumentJob(ctx context.Context, rc *requestConfig, id ExampleDocumentJobID) (ExampleDocumentJob, error) {
	if id == "" {
		return ExampleDocumentJob{}, newArgumentError("job id must not be empty")
	}
	var w exampleDocumentJobWire
	if err := c.get(ctx, rc, "/v3/example_documents/jobs/"+escapePath(string(id)), nil, &w); err != nil {
		return ExampleDocumentJob{}, err
	}
	return w.job(), nil
}

// defaultExampleDocumentContentType is the content type of an example document
// upload unless the caller sets another.
const defaultExampleDocumentContentType = "application/octet-stream"

// UploadExampleDocumentImportOptions are the optional parameters of
// [Client.UploadExampleDocumentImport].
type UploadExampleDocumentImportOptions struct {
	// ContentType is the file's content type; "" means
	// application/octet-stream. It must match the one declared on the job, if
	// any.
	ContentType string
}

// UploadExampleDocumentImport PUTs the content of r to the pre-signed upload
// URL of an import job created by [Client.CreateExampleDocumentImport]. See
// [UploadExampleDocumentImportOptions]; opts may be nil. r is read to the end
// into memory before the request, so that a retry can send it again; the
// content must be non-empty and at most 1 GB, matching the API's limit. The
// request headers and errors are as for [Client.UploadTranslationMemoryImport]:
// no auth key, and a non-2xx answer is an [*Error] without a kind. The API
// notices the upload asynchronously, so the job keeps reporting awaiting_input
// for a while.
//
// It returns an [*ArgumentError] without sending a request for an upload URL
// that is empty or not an absolute http or https URL, a nil r, or empty or
// oversize content; an error from r is returned as it is.
func (c *Client) UploadExampleDocumentImport(ctx context.Context, imp ExampleDocumentImport, r io.Reader, opts *UploadExampleDocumentImportOptions, reqOpts ...RequestOption) error {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return err
	}
	if imp.UploadURL == "" {
		return newArgumentError("upload URL must not be empty")
	}
	content, err := readUploadContent(r)
	if err != nil {
		return err
	}
	var contentType string
	if opts != nil {
		contentType = opts.ContentType
	}
	return c.uploadExampleDocumentImport(ctx, rc, imp, content, contentType)
}

func (c *Client) uploadExampleDocumentImport(ctx context.Context, rc *requestConfig, imp ExampleDocumentImport, content []byte, contentType string) error {
	if contentType == "" {
		contentType = defaultExampleDocumentContentType
	}
	return c.uploadToStorage(ctx, rc, imp.UploadURL, content, contentType)
}

// WaitForExampleDocumentJob polls the job every 5 seconds until it is
// completed and returns it. Only ctx bounds the wait, so a job whose file is
// never uploaded runs until ctx ends.
//
// A job that fails or expires is an [*Error] matching
// [ErrExampleDocumentJobFailed] with the job's error message; the last job is
// returned alongside it. Unknown statuses keep polling. A cancelled or expired
// ctx is returned as ctx.Err(). It returns an [*ArgumentError] without sending
// a request for an empty id.
func (c *Client) WaitForExampleDocumentJob(ctx context.Context, id ExampleDocumentJobID, reqOpts ...RequestOption) (ExampleDocumentJob, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return ExampleDocumentJob{}, err
	}
	return c.waitForExampleDocumentJob(ctx, rc, id, nil)
}

func (c *Client) waitForExampleDocumentJob(ctx context.Context, rc *requestConfig, id ExampleDocumentJobID, onStatus func(ExampleDocumentJob)) (ExampleDocumentJob, error) {
	return pollJob(ctx, c,
		func() (ExampleDocumentJob, error) { return c.exampleDocumentJob(ctx, rc, id) },
		func(j ExampleDocumentJob) (bool, error) {
			switch j.Status {
			case ExampleDocumentJobStatusCompleted:
				return true, nil
			case ExampleDocumentJobStatusFailed, ExampleDocumentJobStatusExpired:
				return false, jobFailure(string(j.Status), j.ErrorMessage, ErrExampleDocumentJobFailed)
			}
			return false, nil
		}, onStatus)
}

// ImportExampleDocumentOptions are the optional parameters of
// [Client.ImportExampleDocument] and [Client.ImportExampleDocumentFile].
// Unset fields are not sent.
type ImportExampleDocumentOptions struct {
	// ContentType is the file's content type, declared on the job and sent
	// with the upload; "" is not declared and uploads as
	// application/octet-stream.
	ContentType string
	// DisplayName is the name of the new example document; "" names it after
	// the file.
	DisplayName string
}

// ImportExampleDocument imports the file read from r as a new example
// document: it creates the import job for filename, uploads the content and
// waits until the job is completed, which it returns; its ExampleDocumentID
// is the new example document. See [ImportExampleDocumentOptions]; opts may be
// nil. The deadline of ctx bounds the whole call. r is buffered in memory, see
// [Client.UploadExampleDocumentImport].
//
// An empty filename, a nil r, or empty or oversize content is an
// [*ArgumentError], and an error from r is returned as it is, all before any
// request. Once the job was created, every failure is an
// [*ExampleDocumentJobError], ctx errors included: JobID is set, and Job after
// the first status request; the last job read is returned with the error. The
// job creation is retried like every create, only on 429 and on failures
// before the request was sent.
func (c *Client) ImportExampleDocument(ctx context.Context, r io.Reader, filename string, opts *ImportExampleDocumentOptions, reqOpts ...RequestOption) (ExampleDocumentJob, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return ExampleDocumentJob{}, err
	}
	if filename == "" {
		return ExampleDocumentJob{}, newArgumentError("filename must not be empty")
	}
	content, err := readUploadContent(r)
	if err != nil {
		return ExampleDocumentJob{}, err
	}
	return c.importExampleDocument(ctx, rc, content, filename, opts)
}

// ImportExampleDocumentFile works like [Client.ImportExampleDocument] for the
// file at inputPath, named after the file. A file that cannot be opened is the
// [*fs.PathError] from os.
func (c *Client) ImportExampleDocumentFile(ctx context.Context, inputPath string, opts *ImportExampleDocumentOptions, reqOpts ...RequestOption) (ExampleDocumentJob, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return ExampleDocumentJob{}, err
	}
	content, err := readUploadFile(inputPath)
	if err != nil {
		return ExampleDocumentJob{}, err
	}
	return c.importExampleDocument(ctx, rc, content, filepath.Base(inputPath), opts)
}

func (c *Client) importExampleDocument(ctx context.Context, rc *requestConfig, content []byte, filename string, opts *ImportExampleDocumentOptions) (ExampleDocumentJob, error) {
	var o ImportExampleDocumentOptions
	if opts != nil {
		o = *opts
	}
	imp, err := c.createExampleDocumentImport(ctx, rc, filename, int64(len(content)),
		&CreateExampleDocumentImportOptions{ContentType: o.ContentType, DisplayName: o.DisplayName})
	if err != nil {
		return ExampleDocumentJob{}, err
	}
	var last *ExampleDocumentJob
	fail := func(job ExampleDocumentJob, err error) (ExampleDocumentJob, error) {
		return job, &ExampleDocumentJobError{JobID: imp.JobID, Job: last, Err: err}
	}
	// The extra body parameters belong to the job creation only.
	rc = rc.withoutExtra()
	if checkStorageURL(imp.UploadURL) != nil {
		return fail(ExampleDocumentJob{}, decodeError(http.StatusOK, "upload_url is not an absolute http or https URL"))
	}
	if err := c.uploadExampleDocumentImport(ctx, rc, imp, content, o.ContentType); err != nil {
		return fail(ExampleDocumentJob{}, err)
	}
	job, err := c.waitForExampleDocumentJob(ctx, rc, imp.JobID, func(j ExampleDocumentJob) { last = &j })
	if err != nil {
		return fail(job, err)
	}
	return job, nil
}
