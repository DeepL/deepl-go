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

// TranslationMemoryInfo describes a translation memory, without its segments.
type TranslationMemoryInfo struct {
	TranslationMemoryID string   `json:"translation_memory_id"`
	Name                string   `json:"name"`
	SourceLanguage      string   `json:"source_language"`
	TargetLanguages     []string `json:"target_languages"`
	SegmentCount        int      `json:"segment_count"`
	// CreationTime is nil when absent.
	CreationTime *time.Time `json:"creation_time,omitempty"`
	// UpdatedTime is nil when absent.
	UpdatedTime *time.Time `json:"updated_time,omitempty"`
}

type translationMemoryList struct {
	TranslationMemories []TranslationMemoryInfo `json:"translation_memories"`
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
	TargetLanguage  string `json:"target_language"`
	TargetText      string `json:"target_text"`
	// CreationTime is nil when absent.
	CreationTime *time.Time `json:"creation_time,omitempty"`
	// UpdatedTime is nil when absent.
	UpdatedTime *time.Time `json:"updated_time,omitempty"`
	// LastUsedTime is nil when absent.
	LastUsedTime *time.Time `json:"last_used_time,omitempty"`
}

// TranslationMemorySegment is a source segment of a translation memory with
// its translations.
type TranslationMemorySegment struct {
	SourceSegmentID string                           `json:"source_segment_id"`
	SourceText      string                           `json:"source_text"`
	Targets         []TranslationMemoryTargetSegment `json:"targets"`
	// CreationTime is nil when absent.
	CreationTime *time.Time `json:"creation_time,omitempty"`
	// UpdatedTime is nil when absent.
	UpdatedTime *time.Time `json:"updated_time,omitempty"`
	// LastUsedTime is nil when absent.
	LastUsedTime *time.Time `json:"last_used_time,omitempty"`
}

// TranslationMemorySegments is one page of [Client.ListTranslationMemorySegments].
type TranslationMemorySegments struct {
	Segments []TranslationMemorySegment `json:"segments"`
	// SegmentCount is the total number of segments in the translation memory;
	// FilterText does not reduce it.
	SegmentCount int `json:"segment_count"`
	// NextPageCursor is the [TranslationMemorySegmentsOptions.PageCursor] of
	// the next page; nil on the last page.
	NextPageCursor *string `json:"next_page_cursor,omitempty"`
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
	JobID string `json:"job_id"`
	// UploadURL is a pre-signed storage URL; no DeepL auth header is sent to it.
	UploadURL string `json:"upload_url"`
	// ExpiresAt is when UploadURL stops accepting uploads; nil when absent.
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// CreateTranslationMemoryImportOptions are the optional parameters of
// [Client.CreateTranslationMemoryImport]. Unset fields are not sent.
type CreateTranslationMemoryImportOptions struct {
	// ContentType is the file's content type; "" is not sent and the API
	// uses application/xml.
	ContentType string
	// DisplayName is the name of the new translation memory.
	DisplayName string
	// ExtraBodyParameters are added to the request body last and replace
	// fields the SDK sets with the same key; a nil value is sent as null.
	ExtraBodyParameters map[string]any
}

// TranslationMemoryExport is an export job created by
// [Client.CreateTranslationMemoryExport].
type TranslationMemoryExport struct {
	JobID string
	// TranslationMemoryID is the exported translation memory; nil when absent.
	TranslationMemoryID *string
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
	TranslationMemoryID *string
	// SkippedSegmentCount is the number of segments an import skipped.
	SkippedSegmentCount *int64
}

// TranslationMemoryJob is a translation memory import or export job, from
// [Client.GetTranslationMemoryJob]. The wire's nested objects (parameters,
// source_file, a result's status_metadata and error) are flattened. The
// optional fields are nil when absent.
type TranslationMemoryJob struct {
	JobID string
	// Operation is "import" or "export".
	Operation string
	// Product is "translation_memory".
	Product      string
	Results      []TranslationMemoryJobResult
	CreationTime time.Time
	UpdatedTime  time.Time
	// TranslationMemoryID is the exported translation memory.
	TranslationMemoryID *string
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
	JobID        string    `json:"job_id"`
	Operation    string    `json:"operation"`
	Product      string    `json:"product"`
	CreationTime time.Time `json:"creation_time"`
	UpdatedTime  time.Time `json:"updated_time"`
	SourceFile   *struct {
		ContentType   *string `json:"content_type"`
		ContentLength *int64  `json:"content_length"`
	} `json:"source_file"`
	Parameters *struct {
		TranslationMemoryID *string `json:"translation_memory_id"`
		DisplayName         *string `json:"display_name"`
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
		TranslationMemoryID *string `json:"translation_memory_id"`
		SkippedSegmentCount *int64  `json:"skipped_segment_count"`
	} `json:"results"`
}

func (j *TranslationMemoryJob) UnmarshalJSON(b []byte) error {
	var w translationMemoryJobWire
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	*j = TranslationMemoryJob{
		JobID:        w.JobID,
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

// TranslationMemoryJobRef addresses a translation memory job by id
// ([TranslationMemoryJobID]) or as a [TranslationMemoryJob].
type TranslationMemoryJobRef interface{ translationMemoryJobID() string }

// TranslationMemoryJobID is a translation memory job id, usable wherever a
// [TranslationMemoryJobRef] is accepted.
type TranslationMemoryJobID string

func (id TranslationMemoryJobID) translationMemoryJobID() string { return string(id) }
func (j TranslationMemoryJob) translationMemoryJobID() string    { return j.JobID }

// translationMemoryPath returns the translation memory's URL path, or an
// [*ArgumentError] for a nil translation memory (also a nil
// *TranslationMemoryInfo) or one without an id.
func translationMemoryPath(translationMemory TranslationMemoryRef) (string, error) {
	if p, isPtr := translationMemory.(*TranslationMemoryInfo); isPtr && p == nil {
		translationMemory = nil
	}
	if translationMemory == nil || translationMemory.translationMemoryID() == "" {
		return "", newArgumentError("translationMemory must not be empty")
	}
	return "/v3/translation_memories/" + escapePath(translationMemory.translationMemoryID()), nil
}

// ListTranslationMemories returns one page of the account's translation
// memories (see [ListTranslationMemoriesOptions]; nil for the API's
// defaults). The total count is not returned.
func (c *Client) ListTranslationMemories(ctx context.Context, opts *ListTranslationMemoriesOptions) ([]TranslationMemoryInfo, error) {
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
	if err := c.get(ctx, "/v3/translation_memories", q, &w); err != nil {
		return nil, err
	}
	return w.TranslationMemories, nil
}

// GetTranslationMemory fetches a translation memory. It returns an
// [*ArgumentError] without sending a request for a nil translation memory or
// one without an id.
func (c *Client) GetTranslationMemory(ctx context.Context, translationMemory TranslationMemoryRef) (TranslationMemoryInfo, error) {
	path, err := translationMemoryPath(translationMemory)
	if err != nil {
		return TranslationMemoryInfo{}, err
	}
	var tm TranslationMemoryInfo
	if err := c.get(ctx, path, nil, &tm); err != nil {
		return TranslationMemoryInfo{}, err
	}
	return tm, nil
}

// DeleteTranslationMemory deletes a translation memory and its segments. It
// returns an [*ArgumentError] without sending a request for a nil translation
// memory or one without an id.
func (c *Client) DeleteTranslationMemory(ctx context.Context, translationMemory TranslationMemoryRef) error {
	path, err := translationMemoryPath(translationMemory)
	if err != nil {
		return err
	}
	return c.del(ctx, path, nil)
}

// ListTranslationMemorySegments returns one page of a translation memory's
// segments (see [TranslationMemorySegmentsOptions]; nil for the first page
// with the API's defaults). Pass the page's NextPageCursor as PageCursor to
// fetch the next one; it is nil on the last page. It returns an
// [*ArgumentError] without sending a request for a nil translation memory or
// one without an id.
func (c *Client) ListTranslationMemorySegments(ctx context.Context, translationMemory TranslationMemoryRef, opts *TranslationMemorySegmentsOptions) (TranslationMemorySegments, error) {
	path, err := translationMemoryPath(translationMemory)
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
	if err := c.get(ctx, path+"/segments", q, &segs); err != nil {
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
func (c *Client) CreateTranslationMemoryImport(ctx context.Context, fileName string, contentLength int64, opts *CreateTranslationMemoryImportOptions) (TranslationMemoryImport, error) {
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
	if err := c.sendJSON(ctx, http.MethodPost, "/v3/translation_memories/import", body, o.ExtraBodyParameters, true, &imp); err != nil {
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
// It returns an [*ArgumentError] without sending a request for a nil
// translation memory or one without an id.
func (c *Client) CreateTranslationMemoryExport(ctx context.Context, translationMemory TranslationMemoryRef) (TranslationMemoryExport, error) {
	path, err := translationMemoryPath(translationMemory)
	if err != nil {
		return TranslationMemoryExport{}, err
	}
	resp, err := c.execute(ctx, apiRequest{method: http.MethodPost, path: path + "/export", create: true}, false)
	if err != nil {
		return TranslationMemoryExport{}, err
	}
	var w struct {
		JobID      string `json:"job_id"`
		Parameters *struct {
			TranslationMemoryID *string `json:"translation_memory_id"`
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
// export job. It returns an [*ArgumentError] without sending a request for a
// nil job or one without an id.
func (c *Client) GetTranslationMemoryJob(ctx context.Context, job TranslationMemoryJobRef) (TranslationMemoryJob, error) {
	if p, isPtr := job.(*TranslationMemoryJob); isPtr && p == nil {
		job = nil
	}
	if job == nil || job.translationMemoryJobID() == "" {
		return TranslationMemoryJob{}, newArgumentError("job must not be empty")
	}
	var j TranslationMemoryJob
	if err := c.get(ctx, "/v3/translation_memories/jobs/"+escapePath(job.translationMemoryJobID()), nil, &j); err != nil {
		return TranslationMemoryJob{}, err
	}
	return j, nil
}

// TranslationMemoryImportRef is the target of
// [Client.UploadTranslationMemoryFile]: a [TranslationMemoryImport] or its
// upload URL as a [TranslationMemoryUploadURL].
type TranslationMemoryImportRef interface{ translationMemoryUploadURL() string }

// TranslationMemoryUploadURL is the pre-signed upload URL of a
// [TranslationMemoryImport], usable wherever a [TranslationMemoryImportRef] is
// accepted.
type TranslationMemoryUploadURL string

func (u TranslationMemoryUploadURL) translationMemoryUploadURL() string { return string(u) }
func (i TranslationMemoryImport) translationMemoryUploadURL() string    { return i.UploadURL }

// defaultTMContentType is the content type of a TMX file unless the caller
// sets another.
const defaultTMContentType = "application/xml"

// ImportTranslationMemoryOptions are the optional parameters of
// [Client.ImportTranslationMemoryFromFilepath]. Unset fields are not sent.
type ImportTranslationMemoryOptions struct {
	// Timeout limits the wait for the job to finish; nil waits without limit.
	// Zero or negative makes one status request, then fails if the job is not
	// completed. It is not sent.
	Timeout *time.Duration
	// DisplayName is the name of the new translation memory.
	DisplayName string
	// ContentType is the file's content type, declared on the job and sent
	// with the upload; "" means application/xml.
	ContentType string
	// ExtraBodyParameters are added to the job creation's request body last and
	// replace fields the SDK sets with the same key; a nil value is sent as
	// null.
	ExtraBodyParameters map[string]any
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
// [ErrAuthorization]) with HTTPStatusCode set; ShouldRetry is true for 429 and
// 5xx, which are retried like any other request. An upload URL that is not an
// absolute http or https URL is such an [*Error] too, returned without a
// request or retry. It returns an
// [*ArgumentError] without sending a request for an empty upload URL.
func (c *Client) UploadTranslationMemoryFile(ctx context.Context, translationMemoryImport TranslationMemoryImportRef, content []byte, opts *UploadTranslationMemoryFileOptions) error {
	if p, isPtr := translationMemoryImport.(*TranslationMemoryImport); isPtr && p == nil {
		translationMemoryImport = nil
	}
	if translationMemoryImport == nil || translationMemoryImport.translationMemoryUploadURL() == "" {
		return newArgumentError("the upload URL must not be empty")
	}
	contentType := defaultTMContentType
	if opts != nil && opts.ContentType != "" {
		contentType = opts.ContentType
	}
	_, err := c.execute(ctx, apiRequest{
		method:      http.MethodPut,
		storageURL:  translationMemoryImport.translationMemoryUploadURL(),
		body:        content,
		contentType: contentType,
	}, false)
	return err
}

// WaitUntilTranslationMemoryJobDone polls the job every 5 seconds until it is
// completed and returns it. opts may be nil (no time limit). An import job
// whose file is never uploaded does not finish on its own, so set a timeout
// when that can happen.
//
// An [*Error] is returned when the job fails or expires (with the job's error
// message) or the timeout expires; the last sleep is cut so the wait never runs
// past the timeout. Unknown statuses keep polling. A cancelled ctx is returned
// as ctx.Err(). It returns an [*ArgumentError] without sending a request for a
// nil job or one without an id.
func (c *Client) WaitUntilTranslationMemoryJobDone(ctx context.Context, job TranslationMemoryJobRef, opts *WaitOptions) (TranslationMemoryJob, error) {
	return c.waitForTranslationMemoryJob(ctx, job, opts, nil)
}

// waitForTranslationMemoryJob implements WaitUntilTranslationMemoryJobDone;
// onStatus receives every status fetched.
func (c *Client) waitForTranslationMemoryJob(ctx context.Context, job TranslationMemoryJobRef, opts *WaitOptions, onStatus func(TranslationMemoryJob)) (TranslationMemoryJob, error) {
	var deadline time.Time
	var timeout time.Duration
	limited := opts != nil && opts.Timeout != nil
	if limited {
		timeout = *opts.Timeout
		deadline = c.now().Add(timeout)
	}
	for {
		current, err := c.GetTranslationMemoryJob(ctx, job)
		if err != nil {
			return TranslationMemoryJob{}, err
		}
		if onStatus != nil {
			onStatus(current)
		}
		if !current.OK() {
			msg := "job " + string(*current.Status)
			if current.Result.ErrorMessage != nil && *current.Result.ErrorMessage != "" {
				msg = *current.Result.ErrorMessage
			}
			return TranslationMemoryJob{}, &Error{Message: "status error: " + msg}
		}
		if current.Done() {
			return current, nil
		}
		wait := pollInterval
		if limited {
			remaining := deadline.Sub(c.now())
			if remaining <= 0 {
				return TranslationMemoryJob{}, &Error{Message: "translation memory job did not finish within " + timeout.String()}
			}
			wait = min(wait, remaining)
		}
		if err := c.sleep(ctx, wait); err != nil {
			return TranslationMemoryJob{}, err
		}
		job = TranslationMemoryJobID(current.JobID)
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
func (c *Client) DownloadTranslationMemoryExport(ctx context.Context, job TranslationMemoryJob, outputPath string) error {
	req, err := tmDownloadRequest(job)
	if err != nil {
		return err
	}
	f, err := createOutputFile(outputPath)
	if err != nil {
		return err
	}
	err = c.downloadToFile(ctx, req, f)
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
func (c *Client) DownloadTranslationMemoryExportToWriter(ctx context.Context, job TranslationMemoryJob, w io.Writer) error {
	req, err := tmDownloadRequest(job)
	if err != nil {
		return err
	}
	return c.download(ctx, req, w, nil)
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
// [ImportTranslationMemoryOptions]; opts may be nil.
//
// A missing input file is an [*ArgumentError]. Every other failure is a
// [*TranslationMemoryJobError]: an input file that is empty or cannot be read
// (before any request), and any failure of the job creation (its argument
// errors included), the upload or the wait. Its JobID is set once the job was
// created and Job after the first status request. A cancelled ctx is returned
// as ctx.Err(). Like every create, the job creation is retried only on 429 and
// on failures before the request was sent.
func (c *Client) ImportTranslationMemoryFromFilepath(ctx context.Context, inputPath string, opts *ImportTranslationMemoryOptions) (TranslationMemoryJob, error) {
	content, err := os.ReadFile(inputPath)
	if errors.Is(err, fs.ErrNotExist) {
		return TranslationMemoryJob{}, newArgumentError("input file does not exist: " + inputPath)
	}
	if err == nil && len(content) == 0 {
		err = errors.New("input file is empty: " + inputPath)
	}
	if err != nil {
		return TranslationMemoryJob{}, newTranslationMemoryJobError("", nil, err)
	}
	var o ImportTranslationMemoryOptions
	if opts != nil {
		o = *opts
	}
	var jobID string
	var last *TranslationMemoryJob
	fail := func(err error) (TranslationMemoryJob, error) {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return TranslationMemoryJob{}, ctxErr
		}
		return TranslationMemoryJob{}, newTranslationMemoryJobError(jobID, last, err)
	}

	imp, err := c.CreateTranslationMemoryImport(ctx, filepath.Base(inputPath), int64(len(content)),
		&CreateTranslationMemoryImportOptions{ContentType: o.ContentType, DisplayName: o.DisplayName, ExtraBodyParameters: o.ExtraBodyParameters})
	if err != nil {
		return fail(err)
	}
	jobID = imp.JobID
	if err := c.UploadTranslationMemoryFile(ctx, imp, content, &UploadTranslationMemoryFileOptions{ContentType: o.ContentType}); err != nil {
		return fail(err)
	}
	job, err := c.waitForTranslationMemoryJob(ctx, TranslationMemoryJobID(imp.JobID), &WaitOptions{Timeout: o.Timeout},
		func(j TranslationMemoryJob) { last = &j })
	if err != nil {
		return fail(err)
	}
	return job, nil
}

// ExportTranslationMemoryToFilepath exports a translation memory to a TMX file
// at outputPath, which must not exist: it creates the export job, waits until
// it is completed and downloads the file. It returns the completed job. opts
// may be nil (no time limit).
//
// Every failure is a [*TranslationMemoryJobError]: an existing or uncreatable
// outputPath (before any request, wrapping the [*fs.PathError] from os), and
// any failure of the job creation (its argument errors included), the wait,
// the download or writing the file. Its JobID is set once the job was created
// and Job after the first status request. On failure the output file is
// removed. A cancelled ctx is returned as ctx.Err().
func (c *Client) ExportTranslationMemoryToFilepath(ctx context.Context, translationMemory TranslationMemoryRef, outputPath string, opts *WaitOptions) (TranslationMemoryJob, error) {
	out, err := createOutputFile(outputPath)
	if err != nil {
		return TranslationMemoryJob{}, newTranslationMemoryJobError("", nil, err)
	}
	var jobID string
	var last *TranslationMemoryJob
	fail := func(err error) (TranslationMemoryJob, error) {
		_ = out.Close()
		_ = os.Remove(outputPath)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return TranslationMemoryJob{}, ctxErr
		}
		return TranslationMemoryJob{}, newTranslationMemoryJobError(jobID, last, err)
	}

	exp, err := c.CreateTranslationMemoryExport(ctx, translationMemory)
	if err != nil {
		return fail(err)
	}
	jobID = exp.JobID
	job, err := c.waitForTranslationMemoryJob(ctx, TranslationMemoryJobID(exp.JobID), opts,
		func(j TranslationMemoryJob) { last = &j })
	if err != nil {
		return fail(err)
	}
	req, err := tmDownloadRequest(job)
	if err != nil {
		return fail(err)
	}
	if err := c.downloadToFile(ctx, req, out); err != nil {
		return fail(err)
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(outputPath)
		return TranslationMemoryJob{}, newTranslationMemoryJobError(jobID, last, err)
	}
	return job, nil
}
