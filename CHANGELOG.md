# Changelog
All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [2.2.0] - 2026-12-23
### Added
- `TranslateDocumentOptions.TranslationMemoryIDs` and
  `TranslateDocumentOptions.CustomInstructions`: several translation memories and custom
  instructions for document translation. `TranslationMemoryThreshold` now also works
  with `TranslationMemoryIDs` alone.

## [2.1.0] - 2026-12-11
### Added
- `TranslateTextOptions.Customizations` (`TranslationCustomizations`): glossaries, a
  style rule list, custom instructions, translation memories
  (`TranslationMemoryCustomization`, each with an optional threshold), example documents
  (`ExampleDocumentID`) and `OnNoMatch` (`OnNoMatchFail`, `OnNoMatchSkip`), sent as one
  `customizations` object. Combining it with `GlossaryID`, `GlossaryIDs`, `StyleRuleID`,
  `StyleProfileID`, `TranslationMemoryID`, `TranslationMemoryThreshold` or
  `CustomInstructions` is an `*ArgumentError`.
- `TextResult.Customizations` (`TextResultCustomizations`, `SkippedTranslationMemory`):
  the glossaries applied to a text, the translation memories left out and whether the
  translation memory search was capped.
- `TranslateTextOptions.ShowTranslationMemoryMatches` and
  `TextResultCustomizations.TranslationMemoryMatches` (`TranslationMemoryMatch`,
  `TextRange`): the translation memory segments integrated into each translated text,
  with their match score and where they appear in the text (Unicode code point offsets).
- Example documents: `ListExampleDocuments`, `GetExampleDocument`,
  `DeleteExampleDocument`, `CreateExampleDocumentImport`,
  `UploadExampleDocumentImport`, `GetExampleDocumentJob`,
  `WaitForExampleDocumentJob`, and the `ImportExampleDocument` and
  `ImportExampleDocumentFile` helpers, with `ExampleDocumentJobID`,
  `ErrExampleDocumentJobFailed` and `ExampleDocumentJobError`.

### Deprecated
- The `TranslateTextOptions` fields `GlossaryID`, `GlossaryIDs`, `StyleRuleID`,
  `TranslationMemoryID`, `TranslationMemoryThreshold` and `CustomInstructions`. Use
  `Customizations` instead. They keep working until the next major version.

## [2.0.0] - 2026-12-10
### Added
- `DocumentHandle` implements `slog.LogValuer`, so `log/slog` output redacts the key.
- Per-request options: every network method ends in `...RequestOption`. `WithHeaders`,
  `WithRequestTimeout` and `WithMaxRetries` also work for one call, and
  `WithExtraBodyParameters` adds fields to one request body. The new types are
  `ClientOption` and `RequestOption`; `Option` is now an interface that satisfies both.
- `TranslateDocument` reads from an `io.Reader` and writes to an `io.Writer`;
  `TranslateDocumentFile` works on paths. `ImportTranslationMemory` and
  `ExportTranslationMemory` do the same for translation memories, and
  `UploadTranslationMemoryImport` takes an `io.Reader`.
- `StyleRulesPage`, `StyleProfilesPage` (with `TotalCount`), `TranslationMemoriesPage`
  (with `TotalCount`) and `TranslationMemorySegmentsPage`.
- Options structs for every list and body-sending method, including the ones that
  have no field yet, so the API can grow without changing a signature. The language
  lists take `Include` (`LanguageIncludeBeta`, `LanguageIncludeExternal`).
- `GlossaryDictionaryEntries.CSV` and `LanguagePair`.
- The enum types `LanguageStatus` and `TranslationMemoryJobOperation`.
- `ErrDocumentTranslationFailed` and `ErrTranslationMemoryJobFailed`.
- `DocumentID` and `TranslationMemorySegmentID`, the types of `DocumentHandle.ID`,
  `DocumentStatus.ID`, `TranslationMemorySegment.SourceSegmentID` and
  `TranslationMemoryTargetSegment.TargetSegmentID`.
- `DocumentStatus.TimeRemaining`, a `time.Duration` (0 when absent).
- `TranslationMemoryJob` has `RequiredAction`, `DownloadURL`, `ExpiresAt`,
  `ErrorMessage` and `SkippedSegmentCount`; `TranslationMemoryID` is the translation
  memory the job imports into or exports from, and is set once an import completed.
- Every response model has snake_case `json` tags. They describe the SDK's own form,
  for caching; a value survives `json.Marshal` and `json.Unmarshal` unchanged. Do
  not unmarshal raw API responses into them, and do not log the JSON form: it holds
  `DocumentHandle.Key` and `TranslationMemoryJob.DownloadURL`.

### Changed
- Breaking release: the module path is now `github.com/DeepL/deepl-go/v2`. Update your
  imports; see "Migrating from v1" in the README for the rules and a table of the
  renamed methods.
- `WithTimeout` is `WithRequestTimeout`. It bounds one attempt, not the call: `ctx`
  bounds the call. A translate or write request that timed out is sent again and may
  be billed again. For a streamed download (`DownloadDocument`,
  `DownloadTranslationMemoryExport`, …) the timeout is an idle timeout, so a stalled
  body ends with `ErrConnection` and `context.DeadlineExceeded` instead of hanging.
- `Option` is an interface accepted by `New` and by every method; `WithServerURL`,
  `WithProxy`, `WithHTTPClient`, `WithSendPlatformInfo`, `WithAppInfo` and
  `WithInsecureSkipVerify` are `ClientOption`s. A `[]deepl.Option` slice cannot be
  passed to `New` any more: use a `[]deepl.ClientOption`. Custom `Option` funcs are
  no longer possible.
- Repeated `WithHeaders` options are merged instead of replacing each other, and an
  invalid header name or value is an `*ArgumentError`.
- Optional values are fields of the options structs: the source language of
  `TranslateText`, `TranslateTexts` and the document methods, the target language of
  `RephraseText`, `RephraseTexts`, `CorrectText` and `CorrectTexts`, and the rules and
  custom instructions of `CreateStyleRule`.
- `GetSourceLanguages`, `GetTargetLanguages`, `GetGlossaryLanguages`,
  `GetLanguageResources` and `GetLanguagesForResource` are `ListSourceLanguages`,
  `ListTargetLanguages`, `ListGlossaryLanguages`, `ListLanguageResources` and
  `ListLanguagesForResource`, and take an options struct after `ctx`.
  `GetLanguagesForResourceOptions` is `ListLanguagesForResourceOptions`.
- The list methods without options (`ListGlossaries`, `ListSpokenTerms`,
  `ListDeveloperKeys`) and `CreateTranslationMemoryExport` take an options struct:
  `ListX(ctx)` is `ListX(ctx, nil)`.
- Resources are passed as typed ids instead of the `…Ref` interfaces, and the
  `Glossary`, `StyleRule`, `StyleProfile` and `TranslationMemory` options are now
  `GlossaryID`, `StyleRuleID`, `StyleProfileID` and `TranslationMemoryID`. The id field of
  a resource is `ID` (`DocumentHandle`, `DocumentStatus`, `DeveloperKey`, `StyleRule`,
  `TranslationMemoryJob`, …; v1: `DocumentID`, `DocumentKey`, `KeyID`, `StyleID`,
  `JobID`, …), and `StyleProfile` and its options hold typed id slices instead of
  `[]string`.
- The glossary methods and types drop "Multilingual" (`CreateGlossary`, `Glossary`,
  `GlossaryDictionaryEntries`, …). `StyleRuleInfo` and `TranslationMemoryInfo` are
  `StyleRule` and `TranslationMemory`, and `GlossaryLanguagePair` is `LanguagePair`.
  Glossary dictionary methods take a `LanguagePair`.
- Document methods are named verb-first: `UploadDocument`, `UploadDocumentFile`,
  `GetDocumentStatus`, `WaitForDocument`, `DownloadDocument`, `DownloadDocumentFile`.
  The path-based `TranslateDocument` is now `TranslateDocumentFile`.
- Translation memory methods follow the same pattern: `WaitForTranslationMemoryJob`,
  `DownloadTranslationMemoryExport` (writer) and `DownloadTranslationMemoryExportFile`
  (path), `ImportTranslationMemoryFile` and `ExportTranslationMemoryFile`.
- `TranslationMemoryJob` is flat: its `Results` are gone and `Status` is a value
  (v1: a pointer). `Operation` is a `TranslationMemoryJobOperation`.
- `GetAllStyleRules` is `ListStyleRules` and `GetAllStyleRulesOptions` is
  `ListStyleRulesOptions`; it returns a `StyleRulesPage`, which has no total count:
  stop at a page shorter than `PageSize`. `ListStyleProfiles` and
  `ListTranslationMemories` return pages; the segments cursor `NextPageCursor` is a
  `string`, empty on the last page.
- `TranslationMemorySegments` is `TranslationMemorySegmentsPage` and its
  `SegmentCount` is `TotalCount`; `TranslationMemorySegmentsOptions` is
  `ListTranslationMemorySegmentsOptions`, and `UploadTranslationMemoryFileOptions` is
  `UploadTranslationMemoryImportOptions`.
- Paging and flag options are plain `int` and `bool` (`Page`, `PageSize`, `Detailed`,
  `FilterCaseSensitive`) in `ListStyleRulesOptions`, `ListStyleProfilesOptions`,
  `ListTranslationMemoriesOptions` and `ListTranslationMemorySegmentsOptions`; zero
  and `false` are not sent. The admin `Page` options stay `*int`.
- Results hold plain values where zero is not a valid value of its own: optional
  strings, enums, numbers, times and nested structs (`TextResult.ModelTypeUsed`,
  `CustomInstruction.SourceLang`, `DocumentStatus.BilledCharacters`, `UsageProduct`
  fields, `Usage.StartTime`, `DeveloperKey.UsageLimits`, the admin reports), and
  `CreateStyleProfileOptions.Description` and `Industry` are `string`: drop the `*` and
  the `nil` check. `Usage` details, developer-key limits, `Language.SupportsFormality`
  and the `Page` and `NextPage` of the admin reports stay pointers.
- `DocumentStatus.SecondsRemaining` is `TimeRemaining`.
- `LanguageSupport.Status` and `LanguageFeature.Status` are a `LanguageStatus`.
- `…Language` fields are `…Lang` (`DetectedSourceLanguage`, `StyleRule.Lang`,
  `TranslationMemory.SourceLang` and `TargetLangs`, `WriteResult.TargetLang`,
  `CustomInstruction.SourceLang`, `CustomInstructionInput.SourceLang`,
  `LanguagePairUsage.SourceLang` and `TargetLang`, the target segment's `TargetLang`).
- `CustomTagUsageAggregateBy` and its constants are `UsageAggregateBy`,
  `UsageAggregateByDay` and `UsageAggregateByPeriod`; `Limit` and `Unlimited` are
  `UsageLimit` and `NoUsageLimit`.
- Waiting is bounded by the deadline of `ctx` alone: `WaitOptions` and the `Timeout`
  fields are gone.
- `DocumentTranslationError` and `TranslationMemoryJobError` are `{Handle, Err}` and
  `{JobID, Job, Err}`, with `Handle` a value; their `Message`, `ShouldRetry` and
  `HTTPStatusCode` are gone, use `errors.As` to reach the `*Error`. After the upload or
  job creation every failure is wrapped, ctx errors included. `Error.HTTPStatusCode`
  is `StatusCode`.
- Failures before an upload or job exist are returned as they are: a missing input
  file or an existing output path is a `*fs.PathError` (v1: an `*ArgumentError` and a
  `*DocumentTranslationError` without a handle). Only later failures are wrapped.
- Transport failures are retried only if they are plausibly transient (timeouts, net
  errors, EOF, connection reset or refused, HTTP/2 stream resets, a connection cut during
  the TLS handshake). An unknown host is not retried. Others, such as too many redirects or a
  plain error from a custom `RoundTripper`, are returned at once as `ErrConnection`.
- `WithServerURL` with a query, fragment or user information is an `*ArgumentError`.
- An id of `.` or `..` is an `*ArgumentError` before any request.
- A bad upload or download URL returned by the API in a translation memory flow is an
  `*Error`, not an `*ArgumentError`.

### Removed
- The `…Ref` interfaces, `BaseRequestOptions` and every `ExtraBodyParameters` field:
  use the typed ids and `WithExtraBodyParameters`.
- `WaitOptions`, the `Timeout` fields, `TranslationMemoryUploadURL` and
  `TranslationMemoryImportRef`: `UploadTranslationMemoryImport` takes the
  `TranslationMemoryImport`.
- The `UnmarshalJSON` methods of `Usage`, `TranslationMemoryJob`, `DeveloperKey`,
  `KeyUsage` and the admin reports.
- `TranslateDocumentOptions.Filename`: pass `filename` to `UploadDocument` or
  `TranslateDocument`.
- The `…FromCSV` glossary methods: set `GlossaryDictionaryEntries.CSV`.
- `TranslationMemoryJob.Result`, `TranslationMemoryJobResult` and
  `TranslationMemoryJob.OK()`: read the job's fields; check for
  `TranslationMemoryJobStatusFailed` and `…Expired` yourself.

### Fixed
- A timeout of one attempt matches `context.DeadlineExceeded`, never
  `context.Canceled`, and `WithRequestTimeout` has no 1 s floor when no retry follows.
- A request with an invalid header no longer fails and is retried for about 16 s.
- `New` no longer panics when `http.DefaultTransport` is not an `*http.Transport`.
- `TranslateTexts`, `RephraseTexts` and `CorrectTexts` return an error when the
  response holds fewer or more results than texts.
- An empty text list is an `*ArgumentError`, as are an empty handle, id, name, a nil
  writer and `WithExtraBodyParameters` on a call without a request body.
- `WithHTTPClient` together with `WithProxy` or `WithInsecureSkipVerify` is an
  `*ArgumentError` instead of silently ignoring one of them.
- The admin analytics methods reject an end date before the start date.
- A malformed time in a response is a decode error instead of being read as absent;
  date-only admin times are accepted.
- `WaitForDocument` adds `WithExtraBodyParameters` to every status poll.
- Glossary dictionary entries up to the API's size limit can be read, and documents up
  to the API's 100 MiB limit can be uploaded (the cap was 30 MiB).
- The kind of an `*Error` follows its status code, so `errors.Is(err, ErrNotFound)`
  also holds for an `*Error` built from a status.

## [1.0.1] - 2026-12-01
### Changed
- The README introduction and the package documentation say that this is the
  official DeepL client library for Go.

## [1.0.0] - 2026-11-27
### Added
- First release of the DeepL Go client library, module `github.com/DeepL/deepl-go`, Go 1.23+.
  The README lists every method and option.
- Clients: `New` (`*Client`) and `NewAdminClient` (`*AdminClient`) with the options
  `WithServerURL`, `WithHeaders`, `WithMaxRetries`, `WithTimeout`, `WithProxy`,
  `WithSendPlatformInfo`, `WithAppInfo`, `WithHTTPClient`, `WithInsecureSkipVerify`.
- Text translation: `TranslateText`, `TranslateTexts` with `TranslateTextOptions`.
- Document translation: `TranslateDocument`, or `TranslateDocumentUpload`,
  `TranslateDocumentWaitUntilDone` and `TranslateDocumentDownload`.
- Multilingual glossaries: `CreateMultilingualGlossary`, `ListMultilingualGlossaries`.
- Languages: `GetSourceLanguages`, `GetTargetLanguages`, `GetLanguagesForResource`.
- Usage: `GetUsage`. Write: `RephraseText`, `CorrectText` and their list variants.
- Style rules: `CreateStyleRule`, `GetAllStyleRules`; style profiles: `CreateStyleProfile`.
- Spoken terms: `CreateSpokenTerms`. Translation memories: `ListTranslationMemories`,
  `ImportTranslationMemoryFromFilepath`, `ExportTranslationMemoryToFilepath`.
- Admin API: developer keys (`CreateDeveloperKey`, `ListDeveloperKeys`) and usage
  analytics (`GetUsageAnalytics`).
- Retries with exponential backoff (5 by default, 1 s to 120 s, with jitter) on 429, 5xx
  and connection failures other than TLS errors; calls that create a resource retry only on
  429 or before the request was sent. Each attempt times out after 10 s by default.
- API and connection failures are a `*deepl.Error`; `errors.Is` matches it against
  `ErrAuthorization`, `ErrNotFound`, `ErrTooManyRequests`, `ErrQuotaExceeded`,
  `ErrConnection` or `ErrDocumentNotReady`, and other statuses have no kind.
  `TranslateDocument` and the translation memory file helpers wrap their failures in
  `*DocumentTranslationError` and `*TranslationMemoryJobError`. Invalid arguments return an
  `*ArgumentError` before any request is sent.

[Unreleased]: https://github.com/DeepL/deepl-go/compare/v2.2.0...HEAD
[2.2.0]: https://github.com/DeepL/deepl-go/compare/v2.1.0...v2.2.0
[2.1.0]: https://github.com/DeepL/deepl-go/compare/v2.0.0...v2.1.0
[2.0.0]: https://github.com/DeepL/deepl-go/compare/v1.0.1...v2.0.0
[1.0.1]: https://github.com/DeepL/deepl-go/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/DeepL/deepl-go/releases/tag/v1.0.0
