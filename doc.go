// Package deepl is the official Go client library for the [DeepL API].
//
// Create a [Client] with [New]; it auto-detects the Free vs Pro endpoint from
// the auth key (a ":fx" suffix denotes a Free-tier key). Every network method
// takes a [context.Context] and returns an error, with a typed value where the call
// has a result.
//
//	client, err := deepl.New("your-key:fx")
//	if err != nil {
//		log.Fatal(err)
//	}
//	result, err := client.TranslateText(ctx, "Hello, world!", "DE", nil)
//	if err != nil {
//		log.Fatal(err)
//	}
//	fmt.Println(result.Text) // "Hallo, Welt!"
//
// The library covers text translation, languages, usage, document translation,
// glossaries v3, write (rephrase and correct), style rules with custom
// instructions, style profiles, spoken terms and translation memories
// (management, segments, import and export of TMX files). [AdminClient], created
// with [NewAdminClient] and an admin key, manages developer keys and reads usage
// analytics.
//
// # Conventions
//
// Required values are positional. Optional values are fields of a per-method
// options struct, passed as a trailing pointer (nil for none). Unset fields are
// not sent: empty strings, zero numbers, false, nil slices and nil pointers.
// Pointer fields are used only where zero or false is a valid value of its own;
// set them with [Ptr].
//
// Methods that accept one text or a list come in pairs: [Client.TranslateText]
// and [Client.TranslateTexts], [Client.RephraseText] and [Client.RephraseTexts],
// [Client.CorrectText] and [Client.CorrectTexts]. A resource argument is its id
// type, such as [GlossaryID], which the resource's ID field also holds. Enum
// types are named strings: any other value is sent as given, and unknown values
// in responses are kept. Absent response values are zero values; pointers are
// used only where zero is a valid value of its own. The json tags of
// the response models describe the SDK's own form, for caching: a value
// survives json.Marshal and json.Unmarshal unchanged. Do not unmarshal raw API
// responses into them, and do not log the JSON form: it holds secrets such as
// [DocumentHandle.Key] and [TranslationMemoryJob.DownloadURL].
//
// An id is checked before any request: an empty id, "." and ".." are an
// [*ArgumentError]. [WithServerURL] must be an absolute http or https URL
// without query, fragment or user information, and [WithHeaders] names and
// values must be valid HTTP header fields.
//
// # Per-request options
//
// Every network method ends in trailing [RequestOption] values, which apply to
// one call: [WithRequestTimeout] and [WithMaxRetries] override the client's
// settings, [WithHeaders] is merged over the client's headers, and
// [WithExtraBodyParameters] adds fields to the request body.
//
//	result, err := client.TranslateText(ctx, "Hello", "DE", nil,
//		deepl.WithRequestTimeout(30*time.Second), deepl.WithMaxRetries(0))
//
// # Errors
//
// API and connection failures are an [*Error] carrying the API's message, the
// HTTP status and whether a retry could succeed. Match its kind with [errors.Is]
// against [ErrAuthorization], [ErrNotFound], [ErrTooManyRequests],
// [ErrQuotaExceeded], [ErrConnection], [ErrDocumentNotReady],
// [ErrDocumentTranslationFailed] and [ErrTranslationMemoryJobFailed]. Invalid
// arguments are an [*ArgumentError], returned before any request. A cancelled or
// expired ctx is returned as ctx.Err(), except by the wrapping helpers below. An
// attempt that timed out also matches [context.DeadlineExceeded]: check
// ctx.Err() to tell it from an expired ctx.
//
// # Retries and timeouts
//
// Requests are retried on 429, 5xx and transient network failures (timeouts,
// resets, refused connections, EOF, HTTP/2 stream resets; not an unknown host,
// TLS errors, a proxy's error answer or other transport errors), up to [WithMaxRetries] times (default 5), with
// exponential backoff from 1 s to 120 s. Calls that create a resource retry only
// on 429 and on failures before the request was sent. Each attempt has a timeout
// ([WithRequestTimeout], default 10 s); an attempt that times out matches
// [ErrConnection] and [context.DeadlineExceeded], and a timed-out translate or
// write request is sent again and may be billed again. For a streamed download
// the timeout is an idle timeout between body reads. The deadline of ctx bounds
// the whole call.
//
// # Waiting
//
// [Client.TranslateDocument], [Client.TranslateDocumentFile],
// [Client.ImportTranslationMemory], [Client.ExportTranslationMemory],
// [Client.ImportExampleDocument] and their File variants upload or create a
// job, wait for it and download the result where there is one;
// [Client.WaitForDocument], [Client.WaitForTranslationMemoryJob] and
// [Client.WaitForExampleDocumentJob] only wait. They poll every 5 s and have no
// timeout of their own: only ctx bounds the wait, so pass one with a deadline.
// Once the upload or job creation succeeded, every failure of the helpers that
// create and wait, a ctx error included, is a [*DocumentTranslationError], a
// [*TranslationMemoryJobError] or an [*ExampleDocumentJobError]. It keeps the
// document handle or the job id so the caller can resume with the wait and
// download methods without uploading (and paying) again.
//
// [DeepL API]: https://developers.deepl.com
package deepl
