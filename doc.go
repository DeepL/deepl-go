// Package deepl is the official Go client library for the [DeepL API].
//
// Create a [Client] with [New]; it auto-detects the Free vs Pro endpoint from
// the auth key (a ":fx" suffix denotes a Free-tier key). Every network method
// takes a [context.Context] and returns a typed value and an error.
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
// # Conventions
//
// Optional arguments are fields of a per-method options struct, passed as a
// trailing pointer (nil for none). Unset fields are not sent: empty strings, nil
// slices and nil pointers; set pointer fields with [Ptr]. Every network method
// also takes trailing [RequestOption] values for one call: [WithHeaders],
// [WithTimeout] and [WithMaxRetries] override the client's settings, and
// [WithExtraBodyParameters] adds fields to the request body.
// Methods that accept one text or a list come in pairs: [Client.TranslateText]
// and [Client.TranslateTexts], [Client.RephraseText] and [Client.RephraseTexts],
// [Client.CorrectText] and [Client.CorrectTexts]. A resource argument is its
// id type, such as [GlossaryID], also held by the resource's ID field. Enum
// types are named strings: any other value is sent as given, and unknown values
// in responses are kept.
//
// # Errors
//
// API and connection failures are an [*Error] carrying the API's message, the
// HTTP status and whether a retry could succeed. Match its kind with [errors.Is]
// against [ErrAuthorization], [ErrNotFound], [ErrTooManyRequests],
// [ErrQuotaExceeded], [ErrConnection], [ErrDocumentNotReady],
// [ErrDocumentTranslationFailed] and [ErrTranslationMemoryJobFailed]. Invalid
// arguments are an [*ArgumentError], returned before any request. A cancelled
// or expired ctx is returned as ctx.Err(). The methods that upload a document or
// create a translation memory job and then wait ([Client.TranslateDocument],
// [Client.ImportTranslationMemory], [Client.ExportTranslationMemory] and their
// File variants) wrap every failure after that point in a
// [*DocumentTranslationError] or a [*TranslationMemoryJobError], which keep the
// document handle or the job id so the caller can resume.
//
// # Retries and timeouts
//
// Requests are retried on 429, 5xx and network failures (not on TLS errors or a
// proxy's error answer), up to [WithMaxRetries] times (default 5), with
// exponential backoff from 1 s to 120 s. Calls that create a resource retry only
// on 429 and on failures before the request was sent. Each attempt has a timeout
// ([WithTimeout], default 10 s).
//
// In scope: text translation, languages, usage, glossary language pairs,
// document translation, glossaries v3, write (rephrase and correct), style
// rules v3 (with custom instructions), style profiles, spoken terms, and
// translation memories (management, segments, import and export of TMX files).
// [AdminClient], created with [NewAdminClient] and an admin key, manages
// developer keys and reads usage analytics.
//
// [DeepL API]: https://developers.deepl.com
package deepl
