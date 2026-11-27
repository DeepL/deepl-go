# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Initial standalone Go module (`github.com/DeepLcom/deepl-go`).
- `Client` with functional options (`New`): `WithServerURL`, `WithHeaders`,
  `WithMaxRetries`, `WithTimeout`, `WithProxy`, `WithSendPlatformInfo`,
  `WithAppInfo`, `WithHTTPClient` and `WithInsecureSkipVerify`. Free/Pro server
  auto-detection from the `:fx` key suffix (`IsFreeAccountAuthKey`), a trimmed
  and redacted auth key, and the User-Agent
  `deepl-go/<version> (<os>) go/<go version> [<appName>/<appVersion>]`.
- `New` returns an `*ArgumentError` for an empty auth key, a server or proxy URL
  that is not an absolute `http`/`https` URL with a host, and invalid option
  values.
- Errors: `*Error` (`Message` from the API's `message`/`detail`,
  `HTTPStatusCode`, `ShouldRetry`) matching the sentinels `ErrAuthorization`
  (401, 403), `ErrNotFound` (404), `ErrTooManyRequests` (429 after retries),
  `ErrQuotaExceeded` (456) and `ErrConnection` (no HTTP response);
  `*ArgumentError` for invalid arguments. A cancelled caller `ctx` is returned
  as `ctx.Err()`.
- Retries on 429, 5xx and network failures (5 retries by default), with backoff
  starting at 1 s, ×1.6 per retry up to 120 s, ±23 % jitter. TLS errors and a
  proxy's error answer to `CONNECT` are not retried. Calls that create a
  resource (document upload, glossary, style rule, custom instruction, style
  profile, translation memory import/export and developer key creation) retry
  only on 429 and on failures before the request was sent.
- Per-attempt timeout of 10 s by default, never shorter than the time until the
  next retry and not covering a streamed download's body.
- Resource ids are escaped in URL paths, and query strings encode a space as
  `%20`.
- `Ptr` helper for the optional pointer fields of the option structs.
- `TranslateText` (one text) and `TranslateTexts` (a list) with
  `TranslateTextOptions`: context, formality, model type, sentence splitting,
  formatting, tag handling and version, a glossary or up to five glossaries,
  style rule, translation memory and threshold, and custom instructions. Billed
  characters are always reported.
- Read endpoints: `GetSourceLanguages`, `GetTargetLanguages`, `GetUsage`, and
  `GetGlossaryLanguages`.
- `Usage.APIKeyCharacter`, `SpeechToTextMinutes` and `SpeechToSpeechMinutes`
  (`*UsageDetail`), `Products` (`[]UsageProduct`), and `StartTime` and
  `EndTime` (`*time.Time`); each is nil when absent. A start or end time
  that is not an RFC 3339 time reads as nil instead of failing the call.
- `GetLanguageResources` (resources with their features, keyed by feature name)
  and `GetLanguagesForResource` (languages of any resource, with
  `GetLanguagesForResourceOptions.Include` for beta and external ones), with the
  open enums `LanguageResourceName` and `LanguageInclude`. An empty resource
  returns an `*ArgumentError` without sending a request.
- Multilingual (v3) glossary management: `CreateMultilingualGlossary`,
  `ListMultilingualGlossaries`, `GetMultilingualGlossary`,
  `UpdateMultilingualGlossaryName`, `DeleteMultilingualGlossary`,
  `GetMultilingualGlossaryDictionaryEntries`,
  `ReplaceMultilingualGlossaryDictionary` and
  `DeleteMultilingualGlossaryDictionary`.
- `UpdateMultilingualGlossary` (name and dictionaries in one PATCH, with
  `UpdateMultilingualGlossaryOptions`), `UpdateMultilingualGlossaryDictionary`
  (merges entries into a dictionary), and the CSV variants
  `CreateMultilingualGlossaryFromCSV`,
  `UpdateMultilingualGlossaryDictionaryFromCSV` and
  `ReplaceMultilingualGlossaryDictionaryFromCSV`.
- `GlossaryEntries` (source to target term map) with `ToTSV` and
  `GlossaryEntriesFromTSV`. Terms are trimmed and checked before any request:
  empty or containing a control character is an `*ArgumentError`.
- Glossary options `CreateMultilingualGlossaryOptions`,
  `ReplaceMultilingualGlossaryDictionaryOptions` and `BaseRequestOptions`, each
  with `ExtraBodyParameters`.
- The multilingual glossary methods return an `*ArgumentError` without sending
  a request for a nil glossary or one without an id, an empty language or an
  invalid term; for an empty name (create and `UpdateMultilingualGlossaryName`),
  no dictionaries (`CreateMultilingualGlossary`), a dictionary without entries
  (`CreateMultilingualGlossary`, `UpdateMultilingualGlossaryDictionary`,
  `ReplaceMultilingualGlossaryDictionary`) and empty CSV content (update and
  replace from CSV).
- `RephraseText` and `RephraseTexts` (write/rephrase) with
  `RephraseTextOptions` (`WritingStyle`, `Tone`, `ExtraBodyParameters`).
- `CorrectText` and `CorrectTexts` (write/correct) with `CorrectTextOptions`
  (`ExtraBodyParameters`).
- The write methods return an `*ArgumentError` without sending a request for an
  empty text, and an `*Error` when the response has fewer results than texts
  sent.
- Style rule lists (v3): `CreateStyleRule`, `GetAllStyleRules`, `GetStyleRule`,
  `UpdateStyleRuleName`, `UpdateStyleRuleConfiguredRules`, `DeleteStyleRule`,
  and custom-instruction CRUD (`CreateStyleRuleCustomInstruction`,
  `GetStyleRuleCustomInstruction`, `UpdateStyleRuleCustomInstruction`,
  `DeleteStyleRuleCustomInstruction`).
- `GetAllStyleRulesOptions` (`Page`, `PageSize`, `Detailed`) and the style rule
  options `CreateStyleRuleOptions`, `UpdateStyleRuleNameOptions`,
  `UpdateStyleRuleConfiguredRulesOptions`,
  `CreateStyleRuleCustomInstructionOptions` and
  `UpdateStyleRuleCustomInstructionOptions`, each with `ExtraBodyParameters`.
- `CustomInstructionRef`, satisfied by `CustomInstructionID` and
  `CustomInstruction`.
- The style rule methods return an `*ArgumentError` without sending a request
  for a nil style rule or custom instruction or one without an id, an empty
  name or language (`CreateStyleRule`), an empty name (`UpdateStyleRuleName`),
  and an empty label or prompt (custom instruction create and update).
- Style profiles (v3): `ListStyleProfiles` (with `ListStyleProfilesOptions`:
  `Page`, `PageSize`), `CreateStyleProfile` (with `CreateStyleProfileOptions`),
  `GetStyleProfile`, `UpdateStyleProfile` (with `UpdateStyleProfileOptions`) and
  `DeleteStyleProfile`, returning `StyleProfile`. The options link glossaries,
  style rule lists and translation memories by id or object; `""` and empty
  lists are sent, so an update can clear a description or unlink components.
  `GetStyleProfile`, `UpdateStyleProfile` and `DeleteStyleProfile` return an
  `*ArgumentError` without sending a request for a nil style profile or one
  without an id.
- Spoken terms (v3): `CreateSpokenTerms` (with `CreateSpokenTermsOptions`),
  `ListSpokenTerms`, `GetSpokenTerms`, `UpdateSpokenTerms` (with
  `UpdateSpokenTermsOptions`: `Name`, `TermLists`), `DeleteSpokenTerms`,
  `GetSpokenTermsEntries`, `ReplaceSpokenTermsList` (with
  `ReplaceSpokenTermsListOptions`) and `DeleteSpokenTermsList`, returning
  `SpokenTerms`, `SpokenTermsList` and `SpokenTermsEntries`. Collections are
  passed as `SpokenTermsRef`, satisfied by `SpokenTermsID` and `SpokenTerms`.
  Terms are trimmed and sent newline-separated; the methods return an
  `*ArgumentError` without sending a request for a nil collection or one
  without an id, an empty language, or a term that is empty after trimming or
  contains a control character, U+2028 or U+2029.
- Translation memories (v3): `ListTranslationMemories` (with
  `ListTranslationMemoriesOptions`: `Page`, `PageSize`), `GetTranslationMemory`,
  `DeleteTranslationMemory`, `ListTranslationMemorySegments` (with
  `TranslationMemorySegmentsOptions`: `PageSize`, `PageCursor`, `FilterText`,
  `FilterCaseSensitive`; cursor-based pages as `TranslationMemorySegments`),
  `CreateTranslationMemoryImport` (with `CreateTranslationMemoryImportOptions`:
  `ContentType`, `DisplayName`, `ExtraBodyParameters`; returns the job id and
  pre-signed `UploadURL` as `TranslationMemoryImport`),
  `CreateTranslationMemoryExport` (returns `TranslationMemoryExport` with
  `ReusedExisting` set when the API reused a recent export) and
  `GetTranslationMemoryJob` (returns `TranslationMemoryJob` with the wire's
  nested objects flattened, `Result`, `Status`, `Done()` and `OK()`). Jobs are
  passed as `TranslationMemoryJobRef`, satisfied by `TranslationMemoryJobID` and
  `TranslationMemoryJob`; `TranslationMemoryJobStatus` is an open enum. Import
  and export creation retry only on 429 and on failures before the request was
  sent. The methods return an `*ArgumentError` without sending a request for a
  nil translation memory or job or one without an id, an empty file name or a
  content length that is not positive.
- Translation memory files: `UploadTranslationMemoryFile` (to an import's
  pre-signed upload URL, given as `TranslationMemoryImport` or
  `TranslationMemoryUploadURL`, with `UploadTranslationMemoryFileOptions`:
  `ContentType`), `WaitUntilTranslationMemoryJobDone` (polls
  every 5 s, with `WaitOptions`), `DownloadTranslationMemoryExport` and
  `DownloadTranslationMemoryExportToWriter`, and the file helpers
  `ImportTranslationMemoryFromFilepath` (with `ImportTranslationMemoryOptions`:
  `DisplayName`, `ContentType`, `Timeout`, `ExtraBodyParameters`) and
  `ExportTranslationMemoryToFilepath`. Storage requests carry neither the auth
  key nor the `WithHeaders` headers; their non-2xx answers are an `*Error`
  without a kind. The helpers wrap every failure but a missing input file in
  `*TranslationMemoryJobError` (with `JobID`, `Job`, `HTTPStatusCode`,
  `ShouldRetry`).
- Admin API: `AdminClient`, created with `NewAdminClient(adminKey, opts...)`
  (the client options of `New`; the server defaults to `https://api.deepl.com`
  for every key). Developer keys: `CreateDeveloperKey` (with
  `CreateDeveloperKeyOptions`: `Label`; retried only on 429 and on failures
  before the request was sent), `ListDeveloperKeys`, `DeactivateDeveloperKey`,
  `RenameDeveloperKey` and `SetDeveloperKeyUsageLimits`, returning
  `DeveloperKey` with `DeveloperKeyUsageLimits` (nil = unlimited). Keys are
  passed as `DeveloperKeyRef`, satisfied by `DeveloperKeyID` and
  `DeveloperKey`. `DeveloperKeyUsageLimitsUpdate` takes a `UsageLimitUpdate`
  per limit: zero value = unchanged, `Limit(n)` or `Unlimited()`. Usage
  analytics: `GetUsageAnalytics`, `GetCustomTagUsageAnalytics` and
  `GetLanguagePairUsageAnalytics` (with `Get…Options`: `GroupBy`,
  `AggregateBy`, `Page`), returning `AdminUsageReport`, `CustomTagUsageReport`
  and `LanguagePairUsageReport`, and the open enums `AdminUsageGroupBy`,
  `CustomTagUsageAggregateBy` and `LanguagePairUsageGroupBy`. Dates are
  `time.Time`, sent as the UTC day of that moment. Every method with its own
  options takes `ExtraBodyParameters`; the key actions return an
  `*ArgumentError` without sending a request for a nil key or one without an
  id.
- `TranslateTextOptions` fields `StyleProfile` (a style profile, sent as
  `style_profile_id`) and `ExtraBodyParameters` (added to the request body
  last).
- Resource references: `MultilingualGlossaryRef`, `StyleRuleRef`,
  `StyleProfileRef` and `TranslationMemoryRef`, satisfied by the id types
  `GlossaryID`, `StyleRuleID`, `StyleProfileID` and `TranslationMemoryID` and by
  `MultilingualGlossaryInfo`, `StyleRuleInfo`, `StyleProfile` and
  `TranslationMemoryInfo`.
- `TranslateText` and `TranslateTexts` return an `*ArgumentError` without
  sending a request for an empty text or target language, `Glossary` together
  with `GlossaryIDs`, more than five `GlossaryIDs`, or a
  `TranslationMemoryThreshold` without `TranslationMemory` or outside 0..100.
- Document translation: `TranslateDocument` (upload, wait, download),
  `TranslateDocumentUpload` and `TranslateDocumentUploadFromReader`,
  `TranslateDocumentGetStatus`, `TranslateDocumentWaitUntilDone` and
  `TranslateDocumentDownload` and `TranslateDocumentDownloadToWriter`, with
  `TranslateDocumentOptions` (formality, glossaries, style rule, style profile,
  translation memory and threshold, `OutputFormat`, `EnableWatermark`,
  `Filename`, `Timeout`, `ExtraBodyParameters`) and `WaitOptions`.
- `DocumentStatus.DocumentID` and the methods `OK()` and `Done()`.
- `ErrDocumentNotReady` for a 503 on a document download, and
  `*DocumentTranslationError` (with `Handle`, `HTTPStatusCode`, `ShouldRetry`)
  for any failure of `TranslateDocument`.
- Document uploads return an `*ArgumentError` without sending a request for a
  missing input file, an empty target language, `Glossary` together with
  `GlossaryIDs`, more than five `GlossaryIDs`, a glossary without a source
  language, or a `TranslationMemoryThreshold` without `TranslationMemory` or
  outside 0..100.
- Examples for text translation, rephrasing, glossaries and document
  translation in `examples/`. They read the key from `DEEPL_AUTH_KEY` and, if
  set, the server URL from `DEEPL_SERVER_URL`.

### Changed

- **Breaking:** document waits poll every 5 s and stop only at
  `WaitOptions.Timeout` (or `TranslateDocumentOptions.Timeout`); without it they
  wait without limit. The fixed poll budget, the 10-minute limit and the
  `seconds_remaining`-based interval are gone.
- **Breaking:** `TranslateDocument` and `TranslateDocumentDownload` fail before
  any request when the output path exists, instead of replacing it.
- **Breaking:** `DocumentStatus.SecondsRemaining` is an `*int` and
  `BilledCharacters` an `*int64` (were `*uint64`).
- The per-attempt timeout restarts with every chunk of a request body being
  sent, so it no longer cuts a slow document upload.
- A document download whose body is cut off is requested again within the
  retry budget; `TranslateDocumentDownloadToWriter` only while nothing has been
  written to the writer.
- Upload file names may contain `"` and `\`; only CR, LF and NUL are rejected.
- **Breaking:** `TranslateText(ctx, text, sourceLang, targetLang, opts)` and
  `TranslateTexts(ctx, texts, sourceLang, targetLang, opts)` take the source
  language as a positional argument (`""` to auto-detect) and options as a
  `*TranslateTextOptions` struct (`nil` for none) instead of functional options.
- **Breaking:** the glossary, style rule and translation memory options are
  `Glossary`, `GlossaryIDs`, `StyleRule` and `TranslationMemory`, and accept an
  id or the resource object. `TranslationMemoryThreshold` is an `*int`.
- **Breaking:** `show_billed_characters` is always sent, and
  `TextResult.BilledCharacters` is an `int64` (was `*uint64`).
- **Breaking:** `TagHandling` is renamed `TagHandlingMode`
  (`TagHandlingModeHTML`, `TagHandlingModeXML`), and `SplitSentences` is renamed
  `SentenceSplittingMode` (`SentenceSplittingModeAll`,
  `SentenceSplittingModeOff`, `SentenceSplittingModeNoNewlines`).
- **Breaking:** `GetSourceLanguages`, `GetTargetLanguages` and
  `GetGlossaryLanguages` (renamed from `GetGlossaryLanguagePairs`) read
  `/v3/languages` instead of `/v2/languages` and
  `/v2/glossary-language-pairs`. Source and target codes stay upper case;
  glossary pairs are every glossary source with every other glossary target, in
  the API's casing.
- **Breaking:** `Language.SupportsFormality` is a `*bool`: set on target
  languages, `nil` on source languages (was `false`).
- **Breaking:** multilingual glossary methods are renamed to the
  `*MultilingualGlossary*` names (`CreateGlossary` →
  `CreateMultilingualGlossary`, `ListGlossaries` → `ListMultilingualGlossaries`,
  `GetGlossary` → `GetMultilingualGlossary`, `RenameGlossary` →
  `UpdateMultilingualGlossaryName`, `DeleteGlossary` →
  `DeleteMultilingualGlossary`, `GetGlossaryEntries` →
  `GetMultilingualGlossaryDictionaryEntries`, `ReplaceGlossaryDictionary` →
  `ReplaceMultilingualGlossaryDictionary`, `DeleteGlossaryDictionary` →
  `DeleteMultilingualGlossaryDictionary`), take the glossary as a
  `MultilingualGlossaryRef` (id or object) and a trailing options pointer.
- **Breaking:** `Glossary` is renamed `MultilingualGlossaryInfo` and
  `GlossaryDictionaryInfo` `MultilingualGlossaryDictionaryInfo`;
  `CreationTime` is a `time.Time` (was a string) and `EntryCount` an `int`
  (was `uint64`).
- **Breaking:** dictionary entries are a `GlossaryEntries` map in
  `MultilingualGlossaryDictionaryEntries`, sent as TSV, instead of a raw string
  with an `EntriesFormat` in `GlossaryDictionary`.
- **Breaking:** an entries response without the requested dictionary is an
  `*Error` matching `ErrNotFound` (was an `*Error` without a kind).
- **Breaking:** `Usage.AnyLimitReached` is renamed `AnyCharacterLimitReached`
  and considers only `Character` and `APIKeyCharacter` (documents no longer
  count). `UsageDetail.Count` and `Limit` are `int64` (were `uint64`).
- **Breaking:** `RephraseText(ctx, text, targetLang, opts)` takes one text and
  returns one `WriteResult`; `RephraseTexts(ctx, texts, targetLang, opts)`
  takes a list. The target language is a positional argument (`""` keeps the
  language of the input text) and options are a `*RephraseTextOptions` struct
  (`nil` for none) instead of functional options.
- **Breaking:** setting both writing style and tone is no longer rejected by the
  SDK; the API decides.
- **Breaking:** `Tone` is renamed `WritingTone` (constants `WritingToneDefault`,
  `WritingToneConfident`, …) and `WriteResult.DetectedSourceLang`
  `DetectedSourceLanguage`.
- **Breaking:** style rule methods are renamed to the spec names
  (`ListStyleRules` → `GetAllStyleRules`, `RenameStyleRule` →
  `UpdateStyleRuleName`, `ReplaceConfiguredRules` →
  `UpdateStyleRuleConfiguredRules`, `AddCustomInstruction` →
  `CreateStyleRuleCustomInstruction`, `GetCustomInstruction` →
  `GetStyleRuleCustomInstruction`, `ReplaceCustomInstruction` →
  `UpdateStyleRuleCustomInstruction`, `DeleteCustomInstruction` →
  `DeleteStyleRuleCustomInstruction`), take the style rule as a `StyleRuleRef`
  and the custom instruction as a `CustomInstructionRef` (id or object), and
  take a trailing options pointer. `GetAllStyleRules` takes
  `*GetAllStyleRulesOptions` instead of a `detailed` bool.
- **Breaking:** `CreateStyleRule(ctx, name, language, configuredRules,
  customInstructions, opts)` takes the configured rules and custom
  instructions as arguments instead of functional options; custom instructions
  are `CustomInstructionInput` values. The custom instruction create and
  update methods take label, prompt and source language as arguments.
- **Breaking:** `StyleRule` is renamed `StyleRuleInfo`; `Version` is an `int`
  (was `uint64`), `CreationTime` and `UpdatedTime` are `time.Time` (were
  strings), and `ConfiguredRules` is a `ConfiguredRules` map (was
  `json.RawMessage`).
- **Breaking:** `CreateStyleRuleCustomInstruction` returns the created
  `CustomInstruction` (`AddCustomInstruction` returned a `StyleRule`).
- `UpdateStyleRuleConfiguredRules` sends the configured-rules map itself as the
  request body; `ReplaceConfiguredRules` wrapped it in a `configured_rules` key.
- **Breaking:** `ListTranslationMemories(ctx, opts)` takes a
  `*ListTranslationMemoriesOptions` (`nil` for the API's first page of 10).
  `TranslationMemory` is renamed `TranslationMemoryInfo`; `SegmentCount` is an
  `int` (was `uint64`), and it has `CreationTime` and `UpdatedTime`
  (`*time.Time`, `nil` when absent).
- Response enums are open: `ModelType`, `TagHandlingVersion` and
  `DocumentStatusCode` (renamed from `DocStatus`) keep unknown API values
  instead of failing the call. Constants follow the type name
  (`ModelTypeQualityOptimized`, `TagHandlingVersionV2`,
  `DocumentStatusCodeDone`).
- Real-API tests read `DEEPL_AUTH_KEY` (was `DEEPL_API_KEY`); so do the examples.

### Removed

- `WithBaseURL` (now `WithServerURL`), `WithUserAgent` (set `User-Agent` with
  `WithHeaders`), and the rule that rejected plain `http` server URLs to
  non-loopback hosts.
- `ErrAuth`, `ErrQuota`, `APIError`, `NetworkError`, `DecodeError` and
  `ConfigError`, replaced by `*Error`, its sentinels and `*ArgumentError`.
- Honouring `Retry-After`, and the stderr warning of `WithInsecureSkipVerify`.
- The vendored contract fixture suite.
- `GlossaryDictionary` and `EntriesFormat`, replaced by
  `MultilingualGlossaryDictionaryEntries` and `GlossaryEntries`; use the
  `*FromCSV` methods for CSV entries.
- `RephraseOption`, `WithRephraseTargetLang`, `WithWritingStyle` and `WithTone`;
  use the `targetLang` argument and `RephraseTextOptions`.
- `TranslateOption` and its `With*` functions (`WithSourceLang`,
  `WithGlossaryID`, `WithStyleID`, `WithTranslationMemoryID`,
  `WithShowBilledCharacters`, …); use `TranslateTextOptions`.
- `UploadDocument`, `DocumentUpload`, `GetDocumentStatus`, `DownloadDocument`,
  `DownloadDocumentToFile` and `TranslateDocumentFromFile`, replaced by the
  `TranslateDocument*` methods; `DocumentOption`, `WithDocumentSourceLang` and
  `WithDocumentFormality`, replaced by `TranslateDocumentOptions`; and
  `DocumentError`, replaced by `*DocumentTranslationError` and `*Error`.
- `Usage.Document` and `Usage.TeamDocument`: the API returns these counts for
  no current account.
- `StyleRuleOption`, `WithConfiguredRules`, `WithStyleCustomInstructions` and
  `NewCustomInstruction`; use the `CreateStyleRule` arguments,
  `CustomInstructionInput` and the custom instruction method arguments.
