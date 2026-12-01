package deepl

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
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
	// CreationTime is nil when absent.
	CreationTime *time.Time `json:"creation_time"`
	// UpdatedTime is nil when absent.
	UpdatedTime *time.Time `json:"updated_time"`
}

type translationMemoryList struct {
	TranslationMemories []TranslationMemory `json:"translation_memories"`
}

// ListTranslationMemoriesOptions are the optional parameters of
// [Client.ListTranslationMemories]. Unset fields are not sent.
type ListTranslationMemoriesOptions struct {
	// Page is the 0-based page; the API defaults to 0.
	Page *int
	// PageSize is the number of translation memories per page; the API
	// defaults to 10 and caps it at 100.
	PageSize *int
}

// TranslationMemoryTargetSegment is one translation of a
// [TranslationMemorySegment].
type TranslationMemoryTargetSegment struct {
	TargetSegmentID string `json:"target_segment_id"`
	TargetLang      string `json:"target_language"`
	TargetText      string `json:"target_text"`
	// CreationTime is nil when absent.
	CreationTime *time.Time `json:"creation_time"`
	// UpdatedTime is nil when absent.
	UpdatedTime *time.Time `json:"updated_time"`
	// LastUsedTime is nil when absent.
	LastUsedTime *time.Time `json:"last_used_time"`
}

// TranslationMemorySegment is a source segment of a translation memory with
// its translations.
type TranslationMemorySegment struct {
	SourceSegmentID string                           `json:"source_segment_id"`
	SourceText      string                           `json:"source_text"`
	Targets         []TranslationMemoryTargetSegment `json:"targets"`
	// CreationTime is nil when absent.
	CreationTime *time.Time `json:"creation_time"`
	// UpdatedTime is nil when absent.
	UpdatedTime *time.Time `json:"updated_time"`
	// LastUsedTime is nil when absent.
	LastUsedTime *time.Time `json:"last_used_time"`
}

// TranslationMemorySegments is one page of [Client.ListTranslationMemorySegments].
type TranslationMemorySegments struct {
	Segments []TranslationMemorySegment `json:"segments"`
	// SegmentCount is the total number of segments in the translation memory;
	// FilterText does not reduce it.
	SegmentCount int `json:"segment_count"`
	// NextPageCursor is the [TranslationMemorySegmentsOptions.PageCursor] of
	// the next page; nil on the last page.
	NextPageCursor *string `json:"next_page_cursor"`
}

// TranslationMemorySegmentsOptions are the optional parameters of
// [Client.ListTranslationMemorySegments]. Unset fields are not sent.
type TranslationMemorySegmentsOptions struct {
	// PageSize is the number of segments per page, 1..100; the API defaults
	// to 50.
	PageSize *int
	// PageCursor is the NextPageCursor of the previous page; "" fetches the
	// first page.
	PageCursor string
	// FilterText returns only segments whose source or a translation contains
	// it; at least 2 characters.
	FilterText string
	// FilterCaseSensitive matches FilterText case-sensitively; the API
	// defaults to false.
	FilterCaseSensitive *bool
}

// TranslationMemoryImport is an import job created by
// [Client.CreateTranslationMemoryImport]. Upload the file to UploadURL, then
// poll the job with [Client.GetTranslationMemoryJob].
type TranslationMemoryImport struct {
	JobID TranslationMemoryJobID `json:"job_id"`
	// UploadURL is a pre-signed storage URL; no DeepL auth header is sent to it.
	UploadURL string `json:"upload_url"`
	// ExpiresAt is when UploadURL stops accepting uploads; nil when absent.
	ExpiresAt *time.Time `json:"expires_at"`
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
	JobID TranslationMemoryJobID
	// TranslationMemoryID is the exported translation memory; nil when absent.
	TranslationMemoryID *TranslationMemoryID
	// ReusedExisting reports that the API reused a recent export (200) instead
	// of starting a new one (202).
	ReusedExisting bool
}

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

// TranslationMemoryJobResult is the outcome of a [TranslationMemoryJob]. The
// optional fields are nil when absent.
type TranslationMemoryJobResult struct {
	Status TranslationMemoryJobStatus
	// RequiredAction tells what the job waits for, e.g. the upload.
	RequiredAction *string
	// DownloadURL is the pre-signed URL of a completed export.
	DownloadURL *string
	// ExpiresAt is when DownloadURL stops working.
	ExpiresAt *time.Time
	// ErrorMessage is the reason of a failed job.
	ErrorMessage *string
	// TranslationMemoryID is the translation memory a completed import
	// created.
	TranslationMemoryID *TranslationMemoryID
	// SkippedSegmentCount is the number of segments an import skipped.
	SkippedSegmentCount *int64
}

// TranslationMemoryJob is a translation memory import or export job, from
// [Client.GetTranslationMemoryJob]. The wire's nested objects (parameters,
// source_file, a result's status_metadata and error) are flattened. The
// optional fields are nil when absent.
type TranslationMemoryJob struct {
	ID TranslationMemoryJobID
	// Operation is "import" or "export".
	Operation string
	// Product is "translation_memory".
	Product      string
	Results      []TranslationMemoryJobResult
	CreationTime time.Time
	UpdatedTime  time.Time
	// TranslationMemoryID is the exported translation memory.
	TranslationMemoryID *TranslationMemoryID
	// DisplayName is the name an import gives the new translation memory.
	DisplayName *string
	// SourceContentType is the declared content type of an imported file.
	SourceContentType *string
	// SourceContentLength is the declared size of an imported file.
	SourceContentLength *int64
	// Result is the first entry of Results (the API returns exactly one).
	Result *TranslationMemoryJobResult
	// Status is Result's status.
	Status *TranslationMemoryJobStatus
}

// Done reports whether the job succeeded (Status is completed).
func (j TranslationMemoryJob) Done() bool {
	return j.Status != nil && *j.Status == TranslationMemoryJobStatusCompleted
}

// OK reports whether the job has not failed (Status is not failed or
// expired); it is also true while the job is pending.
func (j TranslationMemoryJob) OK() bool {
	return j.Status == nil ||
		(*j.Status != TranslationMemoryJobStatusFailed && *j.Status != TranslationMemoryJobStatusExpired)
}

type translationMemoryJobWire struct {
	JobID        TranslationMemoryJobID `json:"job_id"`
	Operation    string                 `json:"operation"`
	Product      string                 `json:"product"`
	CreationTime time.Time              `json:"creation_time"`
	UpdatedTime  time.Time              `json:"updated_time"`
	SourceFile   *struct {
		ContentType   *string `json:"content_type"`
		ContentLength *int64  `json:"content_length"`
	} `json:"source_file"`
	Parameters *struct {
		TranslationMemoryID *TranslationMemoryID `json:"translation_memory_id"`
		DisplayName         *string              `json:"display_name"`
	} `json:"parameters"`
	Results []struct {
		Status         TranslationMemoryJobStatus `json:"status"`
		StatusMetadata *struct {
			RequiredAction *string `json:"required_action"`
		} `json:"status_metadata"`
		DownloadURL *string    `json:"download_url"`
		ExpiresAt   *time.Time `json:"expires_at"`
		Error       *struct {
			Message *string `json:"message"`
		} `json:"error"`
		TranslationMemoryID *TranslationMemoryID `json:"translation_memory_id"`
		SkippedSegmentCount *int64               `json:"skipped_segment_count"`
	} `json:"results"`
}

func (j *TranslationMemoryJob) UnmarshalJSON(b []byte) error {
	var w translationMemoryJobWire
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	*j = TranslationMemoryJob{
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
	if w.Results != nil {
		j.Results = make([]TranslationMemoryJobResult, len(w.Results))
	}
	for i, r := range w.Results {
		res := TranslationMemoryJobResult{
			Status:              r.Status,
			DownloadURL:         r.DownloadURL,
			ExpiresAt:           r.ExpiresAt,
			TranslationMemoryID: r.TranslationMemoryID,
			SkippedSegmentCount: r.SkippedSegmentCount,
		}
		if r.StatusMetadata != nil {
			res.RequiredAction = r.StatusMetadata.RequiredAction
		}
		if r.Error != nil {
			res.ErrorMessage = r.Error.Message
		}
		j.Results[i] = res
	}
	if len(j.Results) > 0 {
		result := j.Results[0]
		j.Result = &result
		j.Status = &result.Status
	}
	return nil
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
// memories (see [ListTranslationMemoriesOptions]; nil for the API's
// defaults). The total count is not returned.
func (c *Client) ListTranslationMemories(ctx context.Context, opts *ListTranslationMemoriesOptions, reqOpts ...RequestOption) ([]TranslationMemory, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	if opts != nil {
		if opts.Page != nil {
			q.Set("page", strconv.Itoa(*opts.Page))
		}
		if opts.PageSize != nil {
			q.Set("page_size", strconv.Itoa(*opts.PageSize))
		}
	}
	var w translationMemoryList
	if err := c.get(ctx, rc, "/v3/translation_memories", q, &w); err != nil {
		return nil, err
	}
	return w.TranslationMemories, nil
}

// GetTranslationMemory fetches a translation memory. It returns an
// [*ArgumentError] without sending a request for a nil translation memory or
// one without an id.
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
// returns an [*ArgumentError] without sending a request for a nil translation
// memory or one without an id.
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
// segments (see [TranslationMemorySegmentsOptions]; nil for the first page
// with the API's defaults). Pass the page's NextPageCursor as PageCursor to
// fetch the next one; it is nil on the last page. It returns an
// [*ArgumentError] without sending a request for a nil translation memory or
// one without an id.
func (c *Client) ListTranslationMemorySegments(ctx context.Context, id TranslationMemoryID, opts *TranslationMemorySegmentsOptions, reqOpts ...RequestOption) (TranslationMemorySegments, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return TranslationMemorySegments{}, err
	}
	path, err := translationMemoryPath(id)
	if err != nil {
		return TranslationMemorySegments{}, err
	}
	q := url.Values{}
	if opts != nil {
		if opts.PageSize != nil {
			q.Set("page_size", strconv.Itoa(*opts.PageSize))
		}
		if opts.PageCursor != "" {
			q.Set("page_cursor", opts.PageCursor)
		}
		if opts.FilterText != "" {
			q.Set("filter_text", opts.FilterText)
		}
		if opts.FilterCaseSensitive != nil {
			q.Set("filter_case_sensitive", strconv.FormatBool(*opts.FilterCaseSensitive))
		}
	}
	var segs TranslationMemorySegments
	if err := c.get(ctx, rc, path+"/segments", q, &segs); err != nil {
		return TranslationMemorySegments{}, err
	}
	return segs, nil
}

// CreateTranslationMemoryImport creates an import job for a new translation
// memory from a TMX file of contentLength bytes. The file itself is uploaded
// to the returned UploadURL; the job then processes it, and
// [Client.GetTranslationMemoryJob] reports the outcome. As a create, it is
// retried only on 429 and on failures before the request was sent.
//
// It returns an [*ArgumentError] without sending a request for an empty
// fileName or a contentLength that is not positive.
func (c *Client) CreateTranslationMemoryImport(ctx context.Context, fileName string, contentLength int64, opts *CreateTranslationMemoryImportOptions, reqOpts ...RequestOption) (TranslationMemoryImport, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return TranslationMemoryImport{}, err
	}
	return c.createTranslationMemoryImport(ctx, rc, fileName, contentLength, opts)
}

func (c *Client) createTranslationMemoryImport(ctx context.Context, rc *requestConfig, fileName string, contentLength int64, opts *CreateTranslationMemoryImportOptions) (TranslationMemoryImport, error) {
	if fileName == "" {
		return TranslationMemoryImport{}, newArgumentError("fileName must not be empty")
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
	}{SourceFile: sourceFile{FileName: fileName, ContentType: o.ContentType, ContentLength: contentLength}}
	if o.DisplayName != "" {
		body.Parameters = &parameters{DisplayName: o.DisplayName}
	}
	var imp TranslationMemoryImport
	if err := c.sendJSON(ctx, rc, http.MethodPost, "/v3/translation_memories/import", body, true, &imp); err != nil {
		return TranslationMemoryImport{}, err
	}
	return imp, nil
}

// CreateTranslationMemoryExport creates an export job for a translation
// memory; [Client.GetTranslationMemoryJob] reports the download URL once it is
// completed. If a recent export is still available, the API returns that job
// and ReusedExisting is true. As a create, it is retried only on 429 and on
// failures before the request was sent.
//
// It returns an [*ArgumentError] without sending a request for an empty id.
func (c *Client) CreateTranslationMemoryExport(ctx context.Context, id TranslationMemoryID, reqOpts ...RequestOption) (TranslationMemoryExport, error) {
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
			TranslationMemoryID *TranslationMemoryID `json:"translation_memory_id"`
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
	var j TranslationMemoryJob
	if err := c.get(ctx, rc, "/v3/translation_memories/jobs/"+escapePath(string(id)), nil, &j); err != nil {
		return TranslationMemoryJob{}, err
	}
	return j, nil
}

// defaultTMContentType is the content type of a TMX file unless the caller
// sets another.
const defaultTMContentType = "application/xml"

// ImportTranslationMemoryOptions are the optional parameters of
// [Client.ImportTranslationMemoryFromFilepath]. Unset fields are not sent.
type ImportTranslationMemoryOptions struct {
	// DisplayName is the name of the new translation memory.
	DisplayName string
	// ContentType is the file's content type, declared on the job and sent
	// with the upload; "" means application/xml.
	ContentType string
}

// UploadTranslationMemoryFileOptions are the optional parameters of
// [Client.UploadTranslationMemoryFile].
type UploadTranslationMemoryFileOptions struct {
	// ContentType is the file's content type; "" means application/xml. It must
	// match the one declared on the job.
	ContentType string
}

// UploadTranslationMemoryFile PUTs content to the pre-signed upload URL of an
// import job created by [Client.CreateTranslationMemoryImport]. See
// [UploadTranslationMemoryFileOptions]; opts may be nil. The URL
// is storage outside the DeepL API: the request carries no auth key and none
// of the [WithHeaders] headers, only the User-Agent (the one set with
// WithHeaders, if any). The API notices the upload asynchronously, so the job
// keeps reporting awaiting_input for a while.
//
// A non-2xx answer is an [*Error] without a kind (a 403 does not match
// [ErrAuthorization]) with StatusCode set; ShouldRetry is true for 429 and
// 5xx, which are retried like any other request. An upload URL that is not an
// absolute http or https URL is such an [*Error] too, returned without a
// request or retry. It returns an [*ArgumentError] without sending a request
// for an empty upload URL.
func (c *Client) UploadTranslationMemoryFile(ctx context.Context, imp TranslationMemoryImport, content []byte, opts *UploadTranslationMemoryFileOptions, reqOpts ...RequestOption) error {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return err
	}
	var contentType string
	if opts != nil {
		contentType = opts.ContentType
	}
	return c.uploadTranslationMemoryFile(ctx, rc, imp, content, contentType)
}

func (c *Client) uploadTranslationMemoryFile(ctx context.Context, rc *requestConfig, imp TranslationMemoryImport, content []byte, contentType string) error {
	if imp.UploadURL == "" {
		return newArgumentError("the upload URL must not be empty")
	}
	if contentType == "" {
		contentType = defaultTMContentType
	}
	_, err := c.execute(ctx, rc, apiRequest{
		method:      http.MethodPut,
		storageURL:  imp.UploadURL,
		body:        content,
		contentType: contentType,
	}, false)
	return err
}

// WaitUntilTranslationMemoryJobDone polls the job every 5 seconds until it is
// completed and returns it. Only ctx bounds the wait, so an import job whose
// file is never uploaded runs until ctx ends.
//
// A job that fails or expires is an [*Error] matching
// [ErrTranslationMemoryJobFailed] with the job's error message; the last job
// is returned alongside it. Unknown statuses keep polling. A cancelled or
// expired ctx is returned as ctx.Err(). It returns an [*ArgumentError] without
// sending a request for an empty id.
func (c *Client) WaitUntilTranslationMemoryJobDone(ctx context.Context, id TranslationMemoryJobID, reqOpts ...RequestOption) (TranslationMemoryJob, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return TranslationMemoryJob{}, err
	}
	return c.waitForTranslationMemoryJob(ctx, rc, id, nil)
}

// waitForTranslationMemoryJob implements WaitUntilTranslationMemoryJobDone;
// onStatus receives every status fetched.
func (c *Client) waitForTranslationMemoryJob(ctx context.Context, rc *requestConfig, id TranslationMemoryJobID, onStatus func(TranslationMemoryJob)) (TranslationMemoryJob, error) {
	var last TranslationMemoryJob
	for {
		current, err := c.translationMemoryJob(ctx, rc, id)
		if err != nil {
			return last, err
		}
		last = current
		if onStatus != nil {
			onStatus(current)
		}
		if !current.OK() {
			msg := "job " + string(*current.Status)
			if current.Result.ErrorMessage != nil && *current.Result.ErrorMessage != "" {
				msg = *current.Result.ErrorMessage
			}
			return current, &Error{Message: msg, kind: ErrTranslationMemoryJobFailed}
		}
		if current.Done() {
			return current, nil
		}
		if err := c.sleep(ctx, pollInterval); err != nil {
			return last, err
		}
	}
}

// DownloadTranslationMemoryExport downloads the TMX file of a completed export
// job to outputPath, which must not exist. The file is created before any
// request; an existing or uncreatable path is the [*fs.PathError] from os. On
// failure the file is removed. A body cut off mid-download is retried from the
// start, within the retry budget.
//
// The download URL is storage outside the DeepL API; requests and errors are
// as for [Client.UploadTranslationMemoryFile]. A job without a download URL
// (not completed, or not an export) is an [*Error], returned before the file is
// created.
func (c *Client) DownloadTranslationMemoryExport(ctx context.Context, job TranslationMemoryJob, outputPath string, reqOpts ...RequestOption) error {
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

// DownloadTranslationMemoryExportToWriter works like
// [Client.DownloadTranslationMemoryExport] but streams the file to w. A body
// cut off before anything was written to w is retried within the retry budget;
// once bytes reached w, the cut is returned as an [*Error] matching
// [ErrConnection].
func (c *Client) DownloadTranslationMemoryExportToWriter(ctx context.Context, job TranslationMemoryJob, w io.Writer, reqOpts ...RequestOption) error {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return err
	}
	req, err := tmDownloadRequest(job)
	if err != nil {
		return err
	}
	return c.download(ctx, rc, req, w, nil)
}

func tmDownloadRequest(job TranslationMemoryJob) (apiRequest, error) {
	if len(job.Results) == 0 || job.Results[0].DownloadURL == nil || *job.Results[0].DownloadURL == "" {
		return apiRequest{}, &Error{Message: "translation memory export job has no download URL; it may not have completed yet"}
	}
	return apiRequest{method: http.MethodGet, storageURL: *job.Results[0].DownloadURL}, nil
}

// ImportTranslationMemoryFromFilepath imports the TMX file at inputPath as a
// new translation memory: it creates the import job (named after the file),
// uploads the file and waits until the job is completed, which it returns; its
// Result carries the new translation memory's id. See
// [ImportTranslationMemoryOptions]; opts may be nil. The deadline of ctx bounds
// the whole call.
//
// A missing input file is an [*ArgumentError], and an input file that is empty
// or cannot be read is returned as is, both before any request. Once the job
// was created, every failure is a [*TranslationMemoryJobError], ctx errors
// included: JobID is set, and Job after the first status request. The job
// creation is retried like every create, only on 429 and on failures before the
// request was sent.
func (c *Client) ImportTranslationMemoryFromFilepath(ctx context.Context, inputPath string, opts *ImportTranslationMemoryOptions, reqOpts ...RequestOption) (TranslationMemoryJob, error) {
	rc, err := c.newRequestConfig(reqOpts)
	if err != nil {
		return TranslationMemoryJob{}, err
	}
	content, err := os.ReadFile(inputPath)
	if errors.Is(err, fs.ErrNotExist) {
		return TranslationMemoryJob{}, newArgumentError("input file does not exist: " + inputPath)
	}
	if err == nil && len(content) == 0 {
		err = errors.New("input file is empty: " + inputPath)
	}
	if err != nil {
		return TranslationMemoryJob{}, err
	}
	var o ImportTranslationMemoryOptions
	if opts != nil {
		o = *opts
	}

	imp, err := c.createTranslationMemoryImport(ctx, rc, filepath.Base(inputPath), int64(len(content)),
		&CreateTranslationMemoryImportOptions{ContentType: o.ContentType, DisplayName: o.DisplayName})
	if err != nil {
		return TranslationMemoryJob{}, err
	}
	var last *TranslationMemoryJob
	fail := func(err error) (TranslationMemoryJob, error) {
		return TranslationMemoryJob{}, &TranslationMemoryJobError{JobID: imp.JobID, Job: last, Err: err}
	}
	// The extra body parameters belong to the job creation only.
	rc = rc.withoutExtra()
	if err := c.uploadTranslationMemoryFile(ctx, rc, imp, content, o.ContentType); err != nil {
		return fail(err)
	}
	job, err := c.waitForTranslationMemoryJob(ctx, rc, imp.JobID, func(j TranslationMemoryJob) { last = &j })
	if err != nil {
		return fail(err)
	}
	return job, nil
}

// ExportTranslationMemoryToFilepath exports a translation memory to a TMX file
// at outputPath, which must not exist: it creates the export job, waits until
// it is completed and downloads the file. It returns the completed job. The
// deadline of ctx bounds the whole call.
//
// An existing or uncreatable outputPath is the [*fs.PathError] from os, and the
// job creation's argument errors are returned as they are, all before the job
// exists. Once the job was created, every failure is a
// [*TranslationMemoryJobError], ctx errors included: JobID is set, and Job after
// the first status request. On failure the output file is removed.
func (c *Client) ExportTranslationMemoryToFilepath(ctx context.Context, id TranslationMemoryID, outputPath string, reqOpts ...RequestOption) (TranslationMemoryJob, error) {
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
	remove := func() {
		_ = out.Close()
		_ = os.Remove(outputPath)
	}

	exp, err := c.createTranslationMemoryExport(ctx, rc, id)
	if err != nil {
		remove()
		return TranslationMemoryJob{}, err
	}
	var last *TranslationMemoryJob
	fail := func(err error) (TranslationMemoryJob, error) {
		remove()
		return TranslationMemoryJob{}, &TranslationMemoryJobError{JobID: exp.JobID, Job: last, Err: err}
	}
	job, err := c.waitForTranslationMemoryJob(ctx, rc, exp.JobID, func(j TranslationMemoryJob) { last = &j })
	if err != nil {
		return fail(err)
	}
	req, err := tmDownloadRequest(job)
	if err != nil {
		return fail(err)
	}
	if err := c.downloadToFile(ctx, rc, req, out); err != nil {
		return fail(err)
	}
	if err := out.Close(); err != nil {
		return fail(err)
	}
	return job, nil
}
