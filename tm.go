package deepl

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// TranslationMemory describes a translation memory, without its segments.
type TranslationMemory struct {
	ID           TranslationMemoryID `json:"translation_memory_id"`
	Name         string              `json:"name"`
	SourceLang   string              `json:"source_language"`
	TargetLangs  []string            `json:"target_languages"`
	SegmentCount int                 `json:"segment_count"`
	// CreationTime is the zero time when absent.
	CreationTime time.Time `json:"creation_time"`
	// UpdatedTime is the zero time when absent.
	UpdatedTime time.Time `json:"updated_time"`
}

// TranslationMemoriesPage is one page of [Client.ListTranslationMemories].
type TranslationMemoriesPage struct {
	TranslationMemories []TranslationMemory `json:"translation_memories"`
	// TotalCount is the number of translation memories the account has, over
	// all pages.
	TotalCount int `json:"total_count"`
}

// ListTranslationMemoriesOptions are the optional parameters of
// [Client.ListTranslationMemories]. Unset fields are not sent.
type ListTranslationMemoriesOptions struct {
	// Page is the 0-based page; 0 is not sent and is the API default.
	Page int
	// PageSize is the number of translation memories per page; 0 is not sent
	// and the API defaults to 10 and caps it at 100.
	PageSize int
}

// TranslationMemoryTargetSegment is one translation of a
// [TranslationMemorySegment].
type TranslationMemoryTargetSegment struct {
	TargetSegmentID TranslationMemorySegmentID `json:"target_segment_id"`
	TargetLang      string                     `json:"target_language"`
	TargetText      string                     `json:"target_text"`
	// CreationTime is the zero time when absent.
	CreationTime time.Time `json:"creation_time"`
	// UpdatedTime is the zero time when absent.
	UpdatedTime time.Time `json:"updated_time"`
	// LastUsedTime is the zero time when absent.
	LastUsedTime time.Time `json:"last_used_time"`
}

// TranslationMemorySegment is a source segment of a translation memory with
// its translations.
type TranslationMemorySegment struct {
	SourceSegmentID TranslationMemorySegmentID       `json:"source_segment_id"`
	SourceText      string                           `json:"source_text"`
	Targets         []TranslationMemoryTargetSegment `json:"targets"`
	// CreationTime is the zero time when absent.
	CreationTime time.Time `json:"creation_time"`
	// UpdatedTime is the zero time when absent.
	UpdatedTime time.Time `json:"updated_time"`
	// LastUsedTime is the zero time when absent.
	LastUsedTime time.Time `json:"last_used_time"`
}

// TranslationMemorySegmentsPage is one page of
// [Client.ListTranslationMemorySegments].
type TranslationMemorySegmentsPage struct {
	Segments []TranslationMemorySegment `json:"segments"`
	// TotalCount is the total number of segments in the translation memory;
	// FilterText does not reduce it.
	TotalCount int `json:"segment_count"`
	// NextPageCursor is the [ListTranslationMemorySegmentsOptions.PageCursor]
	// of the next page; "" on the last page.
	NextPageCursor string `json:"next_page_cursor"`
}

// ListTranslationMemorySegmentsOptions are the optional parameters of
// [Client.ListTranslationMemorySegments]. Unset fields are not sent.
type ListTranslationMemorySegmentsOptions struct {
	// PageSize is the number of segments per page, 1..100; 0 is not sent and
	// the API defaults to 50.
	PageSize int
	// PageCursor is the NextPageCursor of the previous page; "" fetches the
	// first page.
	PageCursor string
	// FilterText returns only segments whose source or a translation contains
	// it; at least 2 characters.
	FilterText string
	// FilterCaseSensitive matches FilterText case-sensitively; false is not
	// sent and is the API default.
	FilterCaseSensitive bool
}

// TranslationMemoryImport is an import job created by
// [Client.CreateTranslationMemoryImport]. Upload the file to UploadURL, then
// poll the job with [Client.GetTranslationMemoryJob]; [Client.UploadTranslationMemoryImport]
// does the upload.
type TranslationMemoryImport struct {
	JobID TranslationMemoryJobID `json:"job_id"`
	// UploadURL is a pre-signed storage URL; no DeepL auth header is sent to it.
	UploadURL string `json:"upload_url"`
	// ExpiresAt is when UploadURL stops accepting uploads; the zero time when
	// absent.
	ExpiresAt time.Time `json:"expires_at"`
}

// CreateTranslationMemoryImportOptions are the optional parameters of
// [Client.CreateTranslationMemoryImport]. Unset fields are not sent.
type CreateTranslationMemoryImportOptions struct {
	// ContentType is the file's content type; "" is not sent and the API
	// uses application/xml.
	ContentType string
	// DisplayName is the name of the new translation memory.
	DisplayName string
}

// TranslationMemoryExport is an export job created by
// [Client.CreateTranslationMemoryExport].
type TranslationMemoryExport struct {
	JobID TranslationMemoryJobID `json:"job_id"`
	// TranslationMemoryID is the exported translation memory; "" when absent.
	TranslationMemoryID TranslationMemoryID `json:"translation_memory_id"`
	// ReusedExisting reports that the API reused a recent export (200) instead
	// of starting a new one (202).
	ReusedExisting bool `json:"reused_existing"`
}

// TranslationMemoryJobOperation is the kind of a [TranslationMemoryJob]. Open
// enum: other values are kept as returned.
type TranslationMemoryJobOperation string

const (
	TranslationMemoryJobOperationImport TranslationMemoryJobOperation = "import"
	TranslationMemoryJobOperationExport TranslationMemoryJobOperation = "export"
)

// TranslationMemoryJobStatus is the status of a [TranslationMemoryJob]. Open
// enum: other values are kept as returned.
type TranslationMemoryJobStatus string

const (
	TranslationMemoryJobStatusAwaitingInput TranslationMemoryJobStatus = "awaiting_input"
	TranslationMemoryJobStatusProcessing    TranslationMemoryJobStatus = "processing"
	TranslationMemoryJobStatusCompleted     TranslationMemoryJobStatus = "completed"
	TranslationMemoryJobStatusFailed        TranslationMemoryJobStatus = "failed"
	TranslationMemoryJobStatusExpired       TranslationMemoryJobStatus = "expired"
)

// TranslationMemoryJob is a translation memory import or export job, from
// [Client.GetTranslationMemoryJob]. The API reports the outcome in a one-entry
// results array and the parameters, source_file, status_metadata and error in
// nested objects; all of it is flattened into the job. Absent optional fields
// are zero.
type TranslationMemoryJob struct {
	ID TranslationMemoryJobID `json:"job_id"`
	// Operation tells whether this is an import or an export job.
	Operation TranslationMemoryJobOperation `json:"operation"`
	// Product is "translation_memory".
	Product      string    `json:"product"`
	CreationTime time.Time `json:"creation_time"`
	UpdatedTime  time.Time `json:"updated_time"`
	// Status is the state of the job; see [TranslationMemoryJob.Done].
	Status TranslationMemoryJobStatus `json:"status"`
	// TranslationMemoryID is the translation memory the job imports into or
	// exports from. An import job reports it once the translation memory
	// exists; "" before.
	TranslationMemoryID TranslationMemoryID `json:"translation_memory_id"`
	// DisplayName is the name an import gives the new translation memory.
	DisplayName string `json:"display_name"`
	// SourceContentType is the declared content type of an imported file.
	SourceContentType string `json:"source_content_type"`
	// SourceContentLength is the declared size of an imported file.
	SourceContentLength int64 `json:"source_content_length"`
	// RequiredAction tells what the job waits for, e.g. the upload.
	RequiredAction string `json:"required_action"`
	// DownloadURL is the pre-signed URL of a completed export.
	DownloadURL string `json:"download_url"`
	// ExpiresAt is when DownloadURL stops working.
	ExpiresAt time.Time `json:"expires_at"`
	// ErrorMessage is the reason of a failed job.
	ErrorMessage string `json:"error_message"`
	// SkippedSegmentCount is the number of segments an import skipped.
	SkippedSegmentCount int64 `json:"skipped_segment_count"`
}

// Done reports whether the job succeeded (its status is completed).
func (j TranslationMemoryJob) Done() bool {
	return j.Status == TranslationMemoryJobStatusCompleted
}

type translationMemoryJobWire struct {
	JobID        TranslationMemoryJobID        `json:"job_id"`
	Operation    TranslationMemoryJobOperation `json:"operation"`
	Product      string                        `json:"product"`
	CreationTime time.Time                     `json:"creation_time"`
	UpdatedTime  time.Time                     `json:"updated_time"`
	SourceFile   *struct {
		ContentType   string `json:"content_type"`
		ContentLength int64  `json:"content_length"`
	} `json:"source_file"`
	Parameters *struct {
		TranslationMemoryID TranslationMemoryID `json:"translation_memory_id"`
		DisplayName         string              `json:"display_name"`
	} `json:"parameters"`
	Results []struct {
		Status         TranslationMemoryJobStatus `json:"status"`
		StatusMetadata *struct {
			RequiredAction string `json:"required_action"`
		} `json:"status_metadata"`
		DownloadURL string    `json:"download_url"`
		ExpiresAt   time.Time `json:"expires_at"`
		Error       *struct {
			Message string `json:"message"`
		} `json:"error"`
		TranslationMemoryID TranslationMemoryID `json:"translation_memory_id"`
		SkippedSegmentCount int64               `json:"skipped_segment_count"`
	} `json:"results"`
}

// job flattens the API's nested job object.
func (w translationMemoryJobWire) job() TranslationMemoryJob {
	j := TranslationMemoryJob{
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
		j.TranslationMemoryID = w.Parameters.TranslationMemoryID
		j.DisplayName = w.Parameters.DisplayName
	}
	if len(w.Results) > 0 {
		r := w.Results[0]
		j.Status = r.Status
		j.DownloadURL = r.DownloadURL
		j.ExpiresAt = r.ExpiresAt
		j.SkippedSegmentCount = r.SkippedSegmentCount
		if r.TranslationMemoryID != "" {
			j.TranslationMemoryID = r.TranslationMemoryID
		}
		if r.StatusMetadata != nil {
			j.RequiredAction = r.StatusMetadata.RequiredAction
		}
		if r.Error != nil {
			j.ErrorMessage = r.Error.Message
		}
	}
	return j
}

// translationMemoryPath returns the translation memory's URL path, or an
// [*ArgumentError] for an empty id.
func translationMemoryPath(id TranslationMemoryID) (string, error) {
	if id == "" {
		return "", newArgumentError("translation memory id must not be empty")
	}
	return "/v3/translation_memories/" + escapePath(string(id)), nil
}

// ListTranslationMemories returns one page of the account's translation
// memories (see [ListTranslationMemoriesOptions]; nil for the API's defaults).
func (c *Client) ListTranslationMemories(ctx context.Context, opts *ListTranslationMemoriesOptions, reqOpts ...RequestOption) (TranslationMemoriesPage, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return TranslationMemoriesPage{}, err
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
	var page TranslationMemoriesPage
	if err := c.get(ctx, rc, "/v3/translation_memories", q, &page); err != nil {
		return TranslationMemoriesPage{}, err
	}
	return page, nil
}

// GetTranslationMemory fetches a translation memory. It returns an
// [*ArgumentError] without sending a request for an empty id.
func (c *Client) GetTranslationMemory(ctx context.Context, id TranslationMemoryID, reqOpts ...RequestOption) (TranslationMemory, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return TranslationMemory{}, err
	}
	path, err := translationMemoryPath(id)
	if err != nil {
		return TranslationMemory{}, err
	}
	var tm TranslationMemory
	if err := c.get(ctx, rc, path, nil, &tm); err != nil {
		return TranslationMemory{}, err
	}
	return tm, nil
}

// DeleteTranslationMemory deletes a translation memory and its segments. It
// returns an [*ArgumentError] without sending a request for an empty id.
func (c *Client) DeleteTranslationMemory(ctx context.Context, id TranslationMemoryID, reqOpts ...RequestOption) error {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return err
	}
	path, err := translationMemoryPath(id)
	if err != nil {
		return err
	}
	return c.del(ctx, rc, path, nil)
}

// ListTranslationMemorySegments returns one page of a translation memory's
// segments (see [ListTranslationMemorySegmentsOptions]; nil for the first page
// with the API's defaults). Pass the page's NextPageCursor as PageCursor to
// fetch the next one; it is "" on the last page. It returns an
// [*ArgumentError] without sending a request for an empty id.
func (c *Client) ListTranslationMemorySegments(ctx context.Context, id TranslationMemoryID, opts *ListTranslationMemorySegmentsOptions, reqOpts ...RequestOption) (TranslationMemorySegmentsPage, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return TranslationMemorySegmentsPage{}, err
	}
	path, err := translationMemoryPath(id)
	if err != nil {
		return TranslationMemorySegmentsPage{}, err
	}
	q := url.Values{}
	if opts != nil {
		if opts.PageSize != 0 {
			q.Set("page_size", strconv.Itoa(opts.PageSize))
		}
		if opts.PageCursor != "" {
			q.Set("page_cursor", opts.PageCursor)
		}
		if opts.FilterText != "" {
			q.Set("filter_text", opts.FilterText)
		}
		if opts.FilterCaseSensitive {
			q.Set("filter_case_sensitive", "true")
		}
	}
	var page TranslationMemorySegmentsPage
	if err := c.get(ctx, rc, path+"/segments", q, &page); err != nil {
		return TranslationMemorySegmentsPage{}, err
	}
	return page, nil
}

// CreateTranslationMemoryImport creates an import job for a new translation
// memory from a TMX file of contentLength bytes. The file itself is uploaded
// to the returned UploadURL, see [Client.UploadTranslationMemoryImport]; the
// job then processes it, and [Client.GetTranslationMemoryJob] reports the
// outcome. As a create, it is retried only on 429 and on failures before the
// request was sent.
//
// It returns an [*ArgumentError] without sending a request for an empty
// filename or a contentLength that is not positive.
func (c *Client) CreateTranslationMemoryImport(ctx context.Context, filename string, contentLength int64, opts *CreateTranslationMemoryImportOptions, reqOpts ...RequestOption) (TranslationMemoryImport, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return TranslationMemoryImport{}, err
	}
	return c.createTranslationMemoryImport(ctx, rc, filename, contentLength, opts)
}

func (c *Client) createTranslationMemoryImport(ctx context.Context, rc *requestConfig, filename string, contentLength int64, opts *CreateTranslationMemoryImportOptions) (TranslationMemoryImport, error) {
	if filename == "" {
		return TranslationMemoryImport{}, newArgumentError("filename must not be empty")
	}
	if contentLength <= 0 {
		return TranslationMemoryImport{}, newArgumentError("contentLength must be greater than 0")
	}
	var o CreateTranslationMemoryImportOptions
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
	var imp TranslationMemoryImport
	if err := c.sendJSON(ctx, rc, http.MethodPost, "/v3/translation_memories/import", body, true, &imp); err != nil {
		return TranslationMemoryImport{}, err
	}
	return imp, nil
}

// CreateTranslationMemoryExportOptions are the optional parameters of
// [Client.CreateTranslationMemoryExport]. The API has none yet.
type CreateTranslationMemoryExportOptions struct{}

// CreateTranslationMemoryExport creates an export job for a translation
// memory; [Client.GetTranslationMemoryJob] reports the download URL once it is
// completed. If a recent export is still available, the API returns that job
// and ReusedExisting is true. As a create, it is retried only on 429 and on
// failures before the request was sent. opts may be nil.
//
// It returns an [*ArgumentError] without sending a request for an empty id.
func (c *Client) CreateTranslationMemoryExport(ctx context.Context, id TranslationMemoryID, opts *CreateTranslationMemoryExportOptions, reqOpts ...RequestOption) (TranslationMemoryExport, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return TranslationMemoryExport{}, err
	}
	return c.createTranslationMemoryExport(ctx, rc, id)
}

func (c *Client) createTranslationMemoryExport(ctx context.Context, rc *requestConfig, id TranslationMemoryID) (TranslationMemoryExport, error) {
	path, err := translationMemoryPath(id)
	if err != nil {
		return TranslationMemoryExport{}, err
	}
	resp, err := c.execute(ctx, rc, apiRequest{method: http.MethodPost, path: path + "/export", create: true}, false)
	if err != nil {
		return TranslationMemoryExport{}, err
	}
	var w struct {
		JobID      TranslationMemoryJobID `json:"job_id"`
		Parameters *struct {
			TranslationMemoryID TranslationMemoryID `json:"translation_memory_id"`
		} `json:"parameters"`
	}
	if err := json.Unmarshal(resp.body, &w); err != nil {
		return TranslationMemoryExport{}, decodeError(resp.status, err.Error())
	}
	exp := TranslationMemoryExport{JobID: w.JobID, ReusedExisting: resp.status == http.StatusOK}
	if w.Parameters != nil {
		exp.TranslationMemoryID = w.Parameters.TranslationMemoryID
	}
	return exp, nil
}

// GetTranslationMemoryJob fetches the status of a translation memory import or
// export job. It returns an [*ArgumentError] without sending a request for an
// empty id.
func (c *Client) GetTranslationMemoryJob(ctx context.Context, id TranslationMemoryJobID, reqOpts ...RequestOption) (TranslationMemoryJob, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return TranslationMemoryJob{}, err
	}
	return c.translationMemoryJob(ctx, rc, id)
}

func (c *Client) translationMemoryJob(ctx context.Context, rc *requestConfig, id TranslationMemoryJobID) (TranslationMemoryJob, error) {
	if id == "" {
		return TranslationMemoryJob{}, newArgumentError("job id must not be empty")
	}
	var w translationMemoryJobWire
	if err := c.get(ctx, rc, "/v3/translation_memories/jobs/"+escapePath(string(id)), nil, &w); err != nil {
		return TranslationMemoryJob{}, err
	}
	return w.job(), nil
}

const (
	// defaultTMContentType is the content type of a TMX file unless the caller
	// sets another.
	defaultTMContentType = "application/xml"
	// maxImportBytes is the API's documented limit for an import file (1 GB),
	// for translation memories and example documents alike. The content is
	// buffered in memory so a retry can re-send it.
	maxImportBytes = 1_000_000_000
)

// readUploadContent reads an import file into memory: it is buffered so the upload
// can be retried. An empty or oversize file is an [*ArgumentError]; a read
// error is returned as it is.
func readUploadContent(r io.Reader) ([]byte, error) {
	if r == nil {
		return nil, newArgumentError("reader must not be nil")
	}
	content, err := io.ReadAll(io.LimitReader(r, maxImportBytes+1))
	if err != nil {
		return nil, err
	}
	if len(content) == 0 {
		return nil, newArgumentError("content must not be empty")
	}
	if len(content) > maxImportBytes {
		return nil, newArgumentError("content exceeds the upload size limit of " + strconv.Itoa(maxImportBytes) + " bytes")
	}
	return content, nil
}

// readUploadFile reads the import file at path into memory, see
// [readUploadContent]. A file that cannot be opened is the [*fs.PathError]
// from os; an oversize regular file is rejected before it is read.
func readUploadFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	if fi, err := f.Stat(); err == nil && fi.Mode().IsRegular() && fi.Size() > maxImportBytes {
		return nil, newArgumentError("content exceeds the upload size limit of " + strconv.Itoa(maxImportBytes) + " bytes")
	}
	return readUploadContent(f)
}

// uploadToStorage PUTs content to a pre-signed storage URL, as described on
// [Client.UploadTranslationMemoryImport].
func (c *Client) uploadToStorage(ctx context.Context, rc *requestConfig, uploadURL string, content []byte, contentType string) error {
	if uploadURL == "" {
		return newArgumentError("upload URL must not be empty")
	}
	_, err := c.execute(ctx, rc, apiRequest{
		method:      http.MethodPut,
		storageURL:  uploadURL,
		body:        content,
		contentType: contentType,
	}, false)
	return err
}

// jobFailure builds the error of an import or export job that reached a
// failure status: the job's error message, or "job <status>" without one.
func jobFailure(status, message string, kind error) error {
	if message == "" {
		message = "job " + status
	}
	return &Error{Message: message, kind: kind}
}

// pollJob fetches a job every pollInterval until check reports it finished:
// done for success, or a non-nil error for a failure status. onStatus, if not
// nil, receives every job fetched. A fetch error or the end of ctx stops the
// loop; the last job fetched is returned with the error.
func pollJob[J any](ctx context.Context, c *Client, fetch func() (J, error), check func(J) (done bool, err error), onStatus func(J)) (J, error) {
	var last J
	for {
		current, err := fetch()
		if err != nil {
			return last, err
		}
		last = current
		if onStatus != nil {
			onStatus(current)
		}
		done, err := check(current)
		if done || err != nil {
			return current, err
		}
		if err := c.sleep(ctx, pollInterval); err != nil {
			return last, err
		}
	}
}

// ImportTranslationMemoryOptions are the optional parameters of
// [Client.ImportTranslationMemory] and [Client.ImportTranslationMemoryFile].
// Unset fields are not sent.
type ImportTranslationMemoryOptions struct {
	// ContentType is the file's content type, declared on the job and sent
	// with the upload; "" means application/xml.
	ContentType string
	// DisplayName is the name of the new translation memory.
	DisplayName string
}

// UploadTranslationMemoryImportOptions are the optional parameters of
// [Client.UploadTranslationMemoryImport].
type UploadTranslationMemoryImportOptions struct {
	// ContentType is the file's content type; "" means application/xml. It must
	// match the one declared on the job.
	ContentType string
}

// UploadTranslationMemoryImport PUTs the content of r to the pre-signed upload
// URL of an import job created by [Client.CreateTranslationMemoryImport]. See
// [UploadTranslationMemoryImportOptions]; opts may be nil. r is read to the end
// into memory before the request, so that a retry can send it again; the
// content must be non-empty and at most 1 GB, matching the API's limit. The
// URL is storage outside the DeepL API: the request carries no auth key and
// none of the [WithHeaders] headers, only the User-Agent (the one set with
// WithHeaders, if any). The API notices the upload asynchronously, so the job
// keeps reporting awaiting_input for a while.
//
// A non-2xx answer is an [*Error] without a kind (a 403 does not match
// [ErrAuthorization]) with StatusCode set; ShouldRetry is true for 429 and
// 5xx, which are retried like any other request. It returns an
// [*ArgumentError] without sending a request for an upload URL that is empty
// or not an absolute http or https URL, a nil r, or empty or oversize content;
// an error from r is returned as it is.
func (c *Client) UploadTranslationMemoryImport(ctx context.Context, imp TranslationMemoryImport, r io.Reader, opts *UploadTranslationMemoryImportOptions, reqOpts ...RequestOption) error {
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
	return c.uploadTranslationMemoryImport(ctx, rc, imp, content, contentType)
}

func (c *Client) uploadTranslationMemoryImport(ctx context.Context, rc *requestConfig, imp TranslationMemoryImport, content []byte, contentType string) error {
	if contentType == "" {
		contentType = defaultTMContentType
	}
	return c.uploadToStorage(ctx, rc, imp.UploadURL, content, contentType)
}

// WaitForTranslationMemoryJob polls the job every 5 seconds until it is
// completed and returns it. Only ctx bounds the wait, so an import job whose
// file is never uploaded runs until ctx ends.
//
// A job that fails or expires is an [*Error] matching
// [ErrTranslationMemoryJobFailed] with the job's error message; the last job
// is returned alongside it. Unknown statuses keep polling. A cancelled or
// expired ctx is returned as ctx.Err(). It returns an [*ArgumentError] without
// sending a request for an empty id.
func (c *Client) WaitForTranslationMemoryJob(ctx context.Context, id TranslationMemoryJobID, reqOpts ...RequestOption) (TranslationMemoryJob, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return TranslationMemoryJob{}, err
	}
	return c.waitForTranslationMemoryJob(ctx, rc, id, nil)
}

// waitForTranslationMemoryJob implements WaitForTranslationMemoryJob;
// onStatus receives every status fetched.
func (c *Client) waitForTranslationMemoryJob(ctx context.Context, rc *requestConfig, id TranslationMemoryJobID, onStatus func(TranslationMemoryJob)) (TranslationMemoryJob, error) {
	return pollJob(ctx, c,
		func() (TranslationMemoryJob, error) { return c.translationMemoryJob(ctx, rc, id) },
		func(j TranslationMemoryJob) (bool, error) {
			switch j.Status {
			case TranslationMemoryJobStatusCompleted:
				return true, nil
			case TranslationMemoryJobStatusFailed, TranslationMemoryJobStatusExpired:
				return false, jobFailure(string(j.Status), j.ErrorMessage, ErrTranslationMemoryJobFailed)
			}
			return false, nil
		}, onStatus)
}

// DownloadTranslationMemoryExportFile downloads the TMX file of a completed
// export job to outputPath, which must not exist. The file is created before
// any request; an existing or uncreatable path is the [*fs.PathError] from os.
// On failure the file is removed. A body cut off mid-download is retried from
// the start, within the retry budget.
//
// The download URL is storage outside the DeepL API; requests and errors are
// as for [Client.UploadTranslationMemoryImport]. A job without a download URL
// (not completed, or not an export) is an [*ArgumentError], returned before the
// file is created.
func (c *Client) DownloadTranslationMemoryExportFile(ctx context.Context, job TranslationMemoryJob, outputPath string, reqOpts ...RequestOption) error {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return err
	}
	req, err := tmDownloadRequest(job)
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

// DownloadTranslationMemoryExport works like
// [Client.DownloadTranslationMemoryExportFile] but streams the file to w. A
// body cut off before anything was written to w is retried within the retry
// budget; once bytes reached w, the cut is returned as an [*Error] matching
// [ErrConnection].
func (c *Client) DownloadTranslationMemoryExport(ctx context.Context, job TranslationMemoryJob, w io.Writer, reqOpts ...RequestOption) error {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return err
	}
	if w == nil {
		return newArgumentError("writer must not be nil")
	}
	req, err := tmDownloadRequest(job)
	if err != nil {
		return err
	}
	return c.download(ctx, rc, req, w, nil)
}

// exportDownloadRequest builds the download request of an export job the API
// returned. A missing or malformed download URL is an API failure, not an
// argument error.
func exportDownloadRequest(job TranslationMemoryJob) (apiRequest, error) {
	if job.DownloadURL == "" {
		return apiRequest{}, decodeError(http.StatusOK, "export job has no download_url; it may not have completed yet")
	}
	if checkStorageURL(job.DownloadURL) != nil {
		return apiRequest{}, decodeError(http.StatusOK, "download_url is not an absolute http or https URL")
	}
	return apiRequest{method: http.MethodGet, storageURL: job.DownloadURL}, nil
}

// tmDownloadRequest builds the download request of a job the caller passed in.
func tmDownloadRequest(job TranslationMemoryJob) (apiRequest, error) {
	if job.DownloadURL == "" {
		return apiRequest{}, newArgumentError("translation memory export job has no download URL; it may not have completed yet")
	}
	return apiRequest{method: http.MethodGet, storageURL: job.DownloadURL}, nil
}

// ImportTranslationMemory imports the TMX file read from r as a new
// translation memory: it creates the import job for filename, uploads the
// content and waits until the job is completed, which it returns; its
// TranslationMemoryID is the new translation memory. See
// [ImportTranslationMemoryOptions]; opts may be nil. The deadline of ctx bounds
// the whole call. r is buffered in memory, see
// [Client.UploadTranslationMemoryImport].
//
// An empty filename, a nil r, or empty or oversize content is an
// [*ArgumentError], and an error from r is returned as it is, all before any
// request. Once the job was created, every failure is a
// [*TranslationMemoryJobError], ctx errors included: JobID is set, and Job
// after the first status request; the last job read is returned with the error.
// The job creation is retried like every create, only on 429 and on failures
// before the request was sent.
func (c *Client) ImportTranslationMemory(ctx context.Context, r io.Reader, filename string, opts *ImportTranslationMemoryOptions, reqOpts ...RequestOption) (TranslationMemoryJob, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return TranslationMemoryJob{}, err
	}
	if filename == "" {
		return TranslationMemoryJob{}, newArgumentError("filename must not be empty")
	}
	content, err := readUploadContent(r)
	if err != nil {
		return TranslationMemoryJob{}, err
	}
	return c.importTranslationMemory(ctx, rc, content, filename, opts)
}

// ImportTranslationMemoryFile works like [Client.ImportTranslationMemory] for
// the file at inputPath, named after the file. A file that cannot be opened is
// the [*fs.PathError] from os.
func (c *Client) ImportTranslationMemoryFile(ctx context.Context, inputPath string, opts *ImportTranslationMemoryOptions, reqOpts ...RequestOption) (TranslationMemoryJob, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return TranslationMemoryJob{}, err
	}
	content, err := readUploadFile(inputPath)
	if err != nil {
		return TranslationMemoryJob{}, err
	}
	return c.importTranslationMemory(ctx, rc, content, filepath.Base(inputPath), opts)
}

func (c *Client) importTranslationMemory(ctx context.Context, rc *requestConfig, content []byte, filename string, opts *ImportTranslationMemoryOptions) (TranslationMemoryJob, error) {
	var o ImportTranslationMemoryOptions
	if opts != nil {
		o = *opts
	}
	imp, err := c.createTranslationMemoryImport(ctx, rc, filename, int64(len(content)),
		&CreateTranslationMemoryImportOptions{ContentType: o.ContentType, DisplayName: o.DisplayName})
	if err != nil {
		return TranslationMemoryJob{}, err
	}
	var last *TranslationMemoryJob
	fail := func(job TranslationMemoryJob, err error) (TranslationMemoryJob, error) {
		return job, &TranslationMemoryJobError{JobID: imp.JobID, Job: last, Err: err}
	}
	// The extra body parameters belong to the job creation only.
	rc = rc.withoutExtra()
	if checkStorageURL(imp.UploadURL) != nil {
		return fail(TranslationMemoryJob{}, decodeError(http.StatusOK, "upload_url is not an absolute http or https URL"))
	}
	if err := c.uploadTranslationMemoryImport(ctx, rc, imp, content, o.ContentType); err != nil {
		return fail(TranslationMemoryJob{}, err)
	}
	job, err := c.waitForTranslationMemoryJob(ctx, rc, imp.JobID, func(j TranslationMemoryJob) { last = &j })
	if err != nil {
		return fail(job, err)
	}
	return job, nil
}

// ExportTranslationMemoryOptions are the optional parameters of
// [Client.ExportTranslationMemory] and [Client.ExportTranslationMemoryFile].
// The API has none yet.
type ExportTranslationMemoryOptions struct{}

// ExportTranslationMemory exports a translation memory as TMX to w: it creates
// the export job, waits until it is completed and downloads the file. It
// returns the completed job. The deadline of ctx bounds the whole call.
//
// An empty id is an [*ArgumentError], returned before the job exists. Once the
// job was created, every failure is a [*TranslationMemoryJobError], ctx errors
// included: JobID is set, and Job after the first status request; the last job
// read is returned with the error. A failed download may have written part of
// the file to w.
func (c *Client) ExportTranslationMemory(ctx context.Context, id TranslationMemoryID, w io.Writer, opts *ExportTranslationMemoryOptions, reqOpts ...RequestOption) (TranslationMemoryJob, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return TranslationMemoryJob{}, err
	}
	if w == nil {
		return TranslationMemoryJob{}, newArgumentError("writer must not be nil")
	}
	return c.exportTranslationMemory(ctx, rc, id, func(req apiRequest) error {
		return c.download(ctx, rc, req, w, nil)
	})
}

// ExportTranslationMemoryFile works like [Client.ExportTranslationMemory] but
// writes to the file at outputPath, which must not exist. An existing or
// uncreatable outputPath is the [*fs.PathError] from os, returned before the
// job exists. On failure the output file is removed.
func (c *Client) ExportTranslationMemoryFile(ctx context.Context, id TranslationMemoryID, outputPath string, opts *ExportTranslationMemoryOptions, reqOpts ...RequestOption) (TranslationMemoryJob, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return TranslationMemoryJob{}, err
	}
	// The export has no request body, so extra parameters would be ignored;
	// reject them before the output file exists.
	if err := rc.checkExtraUsed(); err != nil {
		return TranslationMemoryJob{}, err
	}
	if _, err := translationMemoryPath(id); err != nil {
		return TranslationMemoryJob{}, err
	}
	out, err := createOutputFile(outputPath)
	if err != nil {
		return TranslationMemoryJob{}, err
	}
	job, err := c.exportTranslationMemory(ctx, rc, id, func(req apiRequest) error {
		err := c.downloadToFile(ctx, rc, req, out)
		if closeErr := out.Close(); err == nil {
			err = closeErr
		}
		return err
	})
	if err != nil {
		_ = out.Close()
		_ = os.Remove(outputPath)
		return job, err
	}
	return job, nil
}

// exportTranslationMemory creates the export job, waits for it and runs
// download with its download request. Every error after the job exists is a
// [*TranslationMemoryJobError].
func (c *Client) exportTranslationMemory(ctx context.Context, rc *requestConfig, id TranslationMemoryID, download func(apiRequest) error) (TranslationMemoryJob, error) {
	if err := rc.checkExtraUsed(); err != nil {
		return TranslationMemoryJob{}, err
	}
	exp, err := c.createTranslationMemoryExport(ctx, rc, id)
	if err != nil {
		return TranslationMemoryJob{}, err
	}
	var last *TranslationMemoryJob
	fail := func(job TranslationMemoryJob, err error) (TranslationMemoryJob, error) {
		return job, &TranslationMemoryJobError{JobID: exp.JobID, Job: last, Err: err}
	}
	job, err := c.waitForTranslationMemoryJob(ctx, rc, exp.JobID, func(j TranslationMemoryJob) { last = &j })
	if err != nil {
		return fail(job, err)
	}
	req, err := exportDownloadRequest(job)
	if err != nil {
		return fail(job, err)
	}
	if err := download(req); err != nil {
		return fail(job, err)
	}
	return job, nil
}
